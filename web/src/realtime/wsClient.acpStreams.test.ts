import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { RoamWSClient, type AppliedServerEvent } from "./wsClient";

const SESSION_ID = "sess_acp";

interface AcpChunkFrame {
  readonly type: "event.chunk";
  readonly id: number;
  readonly session_id: string;
  readonly chunk: {
    readonly stream: "agent" | "thought";
    readonly text: string;
  };
}

interface VisibleChunk {
  readonly id: number;
  readonly sessionId: string;
  readonly type: AppliedServerEvent["type"];
  readonly text: string;
  readonly stream: string | null;
}

interface SocketTarget {
  readonly sessionId: string | null;
  readonly after: string | null;
}

function acpFrame(
  id: number,
  stream: "agent" | "thought",
  text: string,
): AcpChunkFrame {
  return {
    type: "event.chunk",
    id,
    session_id: SESSION_ID,
    chunk: { stream, text },
  };
}

function visibleChunk(event: AppliedServerEvent): VisibleChunk {
  return {
    id: event.id,
    sessionId: event.sessionId,
    type: event.type,
    text: event.text,
    stream: event.stream ?? null,
  };
}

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

  receive(payload: AcpChunkFrame): void {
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
        `expected ${expectedCount} WebSocket connections, received ${FakeWebSocket.sockets.length}`,
      );
    }
    await vi.advanceTimersByTimeAsync(250);
  }
  throw new Error(
    `timed out with ${FakeWebSocket.sockets.length} WebSocket connections, expected ${expectedCount}`,
  );
}

describe("RoamWSClient ACP streams", () => {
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

  it("preserves agent and thought chunk streams on live frames and on replay", async () => {
    const applied: AppliedServerEvent[] = [];
    const client = new RoamWSClient({
      sessionId: SESSION_ID,
      onEvent: (event) => {
        applied.push(event);
      },
    });
    client.connect();

    const live = FakeWebSocket.sockets[0];
    if (live === undefined) {
      throw new Error("connect() did not open a WebSocket");
    }
    expect(readSocketTarget(live.url)).toEqual({
      sessionId: SESSION_ID,
      after: null,
    });

    live.open();
    live.receive(acpFrame(10, "agent", "listing the files"));
    live.receive(acpFrame(11, "thought", "checking the path"));

    live.drop();
    const replay = await waitForOpenedSocket(1);
    expect(readSocketTarget(replay.url)).toEqual({
      sessionId: SESSION_ID,
      after: "11",
    });

    replay.open();
    replay.receive(acpFrame(12, "agent", "opening the diff"));
    replay.receive(acpFrame(13, "thought", "comparing the diff"));

    expect(applied.map(visibleChunk)).toEqual([
      {
        id: 10,
        sessionId: SESSION_ID,
        type: "event.chunk",
        text: "listing the files",
        stream: "agent",
      },
      {
        id: 11,
        sessionId: SESSION_ID,
        type: "event.chunk",
        text: "checking the path",
        stream: "thought",
      },
      {
        id: 12,
        sessionId: SESSION_ID,
        type: "event.chunk",
        text: "opening the diff",
        stream: "agent",
      },
      {
        id: 13,
        sessionId: SESSION_ID,
        type: "event.chunk",
        text: "comparing the diff",
        stream: "thought",
      },
    ]);
  });
});
