import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import {
  RoamWSClient,
  type AppliedServerEvent,
} from "./wsClient";

const SESSION_ID = "sess_alpha";

interface ChunkFrame {
  readonly type: "event.chunk";
  readonly id: number;
  readonly session_id: string;
  readonly chunk: {
    readonly stream: "assistant";
    readonly text: string;
  };
}

interface ResyncFrame {
  readonly type: "resync.required";
}

interface SocketTarget {
  readonly sessionId: string | null;
  readonly after: string | null;
}

function assistantChunk(id: number, text: string): ChunkFrame {
  return {
    type: "event.chunk",
    id,
    session_id: SESSION_ID,
    chunk: { stream: "assistant", text },
  };
}

function appliedChunk(id: number, text: string): AppliedServerEvent {
  return {
    id,
    sessionId: SESSION_ID,
    type: "event.chunk",
    text,
    stream: "assistant",
  };
}

const RESYNC_REQUIRED: ResyncFrame = { type: "resync.required" };

function readSocketTarget(rawUrl: string): SocketTarget {
  const url = new URL(rawUrl);
  if (url.protocol !== "ws:" && url.protocol !== "wss:") {
    throw new Error(`expected a ws(s) URL, received ${rawUrl}`);
  }
  if (url.pathname !== "/ws") {
    throw new Error(`expected pathname /ws, received ${url.pathname}`);
  }
  return {
    sessionId: url.searchParams.get("session_id"),
    after: url.searchParams.get("after"),
  };
}

class FakeWebSocket extends EventTarget {
  static readonly CONNECTING = 0;
  static readonly OPEN = 1;
  static readonly CLOSING = 2;
  static readonly CLOSED = 3;
  static sockets: FakeWebSocket[] = [];

  readonly CONNECTING = FakeWebSocket.CONNECTING;
  readonly OPEN = FakeWebSocket.OPEN;
  readonly CLOSING = FakeWebSocket.CLOSING;
  readonly CLOSED = FakeWebSocket.CLOSED;

  readyState = FakeWebSocket.CONNECTING;
  readonly url: string;
  onopen: ((event: Event) => void) | null = null;
  onmessage: ((event: MessageEvent) => void) | null = null;
  onclose: ((event: CloseEvent) => void) | null = null;
  onerror: ((event: Event) => void) | null = null;

  constructor(url: string | URL, protocols?: string | string[]) {
    super();
    void protocols;
    this.url = String(url);
    FakeWebSocket.sockets.push(this);
  }

  send(data: string | ArrayBufferLike | Blob | ArrayBufferView): void {
    void data;
  }

  close(code?: number, reason?: string): void {
    const resolved = code ?? 1000;
    this.finish(resolved, reason ?? "", resolved === 1000);
  }

  open(): void {
    if (this.readyState !== FakeWebSocket.CONNECTING) {
      return;
    }
    this.readyState = FakeWebSocket.OPEN;
    this.emit(new Event("open"));
  }

  receive(payload: ChunkFrame | ResyncFrame): void {
    this.emit(
      new MessageEvent("message", { data: JSON.stringify(payload) }),
    );
  }

  drop(): void {
    this.finish(1006, "", false);
  }

  private finish(code: number, reason: string, wasClean: boolean): void {
    if (this.readyState === FakeWebSocket.CLOSED) {
      return;
    }
    this.readyState = FakeWebSocket.CLOSED;
    this.emit(new CloseEvent("close", { code, reason, wasClean }));
  }

  private emit(event: Event): void {
    this.dispatchEvent(event);
    if (event.type === "message" && event instanceof MessageEvent) {
      this.onmessage?.(event);
      return;
    }
    if (event.type === "close" && event instanceof CloseEvent) {
      this.onclose?.(event);
      return;
    }
    if (event.type === "open") {
      this.onopen?.(event);
      return;
    }
    this.onerror?.(event);
  }
}

async function waitForOpenedSocket(index: number): Promise<FakeWebSocket> {
  const expectedCount = index + 1;
  for (let step = 0; step < 120; step += 1) {
    if (FakeWebSocket.sockets.length === expectedCount) {
      const socket = FakeWebSocket.sockets[index];
      if (socket === undefined) {
        throw new Error(`missing socket at index ${index}`);
      }
      return socket;
    }
    if (FakeWebSocket.sockets.length > expectedCount) {
      throw new Error(
        `expected ${expectedCount} WebSocket connections, received ${FakeWebSocket.sockets.length}: ${FakeWebSocket.sockets
          .map((socket) => socket.url)
          .join(", ")}`,
      );
    }
    await vi.advanceTimersByTimeAsync(250);
  }
  throw new Error(
    `timed out with ${FakeWebSocket.sockets.length} WebSocket connections, expected ${expectedCount}`,
  );
}

describe("RoamWSClient", () => {
  beforeEach(() => {
    FakeWebSocket.sockets = [];
    vi.useFakeTimers({
      toFake: ["setTimeout", "clearTimeout", "setInterval", "clearInterval"],
    });
    vi.stubGlobal("WebSocket", FakeWebSocket);
  });

  afterEach(() => {
    vi.unstubAllGlobals();
    vi.useRealTimers();
    vi.restoreAllMocks();
  });

  it("reconnects after a drop with after=<last event id>, applies each event once, and replays on resync.required", async () => {
    const applied: AppliedServerEvent[] = [];
    const client = new RoamWSClient({
      sessionId: SESSION_ID,
      onEvent: (event) => {
        applied.push(event);
      },
    });
    client.connect();

    expect(
      FakeWebSocket.sockets,
      "expected connect() to open a WebSocket",
    ).toHaveLength(1);
    const first = FakeWebSocket.sockets[0];
    if (first === undefined) {
      throw new Error("missing initial socket");
    }
    expect(readSocketTarget(first.url)).toEqual({
      sessionId: SESSION_ID,
      after: null,
    });

    first.open();
    first.receive(assistantChunk(10, "kept"));
    first.receive(assistantChunk(11, "next"));
    first.receive(assistantChunk(11, "next"));

    expect(applied).toEqual([
      appliedChunk(10, "kept"),
      appliedChunk(11, "next"),
    ]);

    first.drop();
    const replay = await waitForOpenedSocket(1);
    expect(readSocketTarget(replay.url)).toEqual({
      sessionId: SESSION_ID,
      after: "11",
    });

    replay.open();
    replay.receive(assistantChunk(11, "next"));
    replay.receive(assistantChunk(12, "missed"));

    expect(applied).toEqual([
      appliedChunk(10, "kept"),
      appliedChunk(11, "next"),
      appliedChunk(12, "missed"),
    ]);

    replay.receive(RESYNC_REQUIRED);
    const resync = await waitForOpenedSocket(2);
    expect(readSocketTarget(resync.url)).toEqual({
      sessionId: SESSION_ID,
      after: "12",
    });

    resync.open();
    resync.receive(assistantChunk(12, "missed"));
    resync.receive(assistantChunk(13, "after-resync"));

    expect(applied).toEqual([
      appliedChunk(10, "kept"),
      appliedChunk(11, "next"),
      appliedChunk(12, "missed"),
      appliedChunk(13, "after-resync"),
    ]);
  });
});
