import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { RoamWSClient, type AppliedServerEvent } from "./wsClient";

const SESSION_ID = "sess_alpha";

interface ObservedEvent {
  readonly id: unknown;
  readonly sessionId: unknown;
  readonly type: unknown;
  readonly text: unknown;
  readonly stream: unknown;
  readonly block: unknown;
  readonly permission: unknown;
  readonly statusState: unknown;
}

interface ObservedBlock {
  readonly kind: unknown;
  readonly title: unknown;
  readonly language: unknown;
  readonly content: unknown;
}

interface ObservedPermission {
  readonly id: unknown;
  readonly toolName: unknown;
  readonly prompt: unknown;
}

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === "object" && value !== null && !Array.isArray(value);
}

function parseJson(text: string): unknown {
  return JSON.parse(text);
}

function eventRecord(event: AppliedServerEvent): Record<string, unknown> {
  const parsed = parseJson(JSON.stringify(event));
  if (!isRecord(parsed)) {
    throw new Error("RoamWSClient emitted a non-object event");
  }
  return parsed;
}

function observeBlock(value: unknown): ObservedBlock | null {
  if (!isRecord(value)) {
    return null;
  }
  return {
    kind: value["kind"] ?? null,
    title: value["title"] ?? null,
    language: value["language"] ?? null,
    content: value["content"] ?? null,
  };
}

function observePermission(value: unknown): ObservedPermission | null {
  if (!isRecord(value)) {
    return null;
  }
  return {
    id: value["id"] ?? null,
    toolName: value["toolName"] ?? null,
    prompt: value["prompt"] ?? null,
  };
}

function observe(event: AppliedServerEvent): ObservedEvent {
  const record = eventRecord(event);
  return {
    id: record["id"] ?? null,
    sessionId: record["sessionId"] ?? null,
    type: record["type"] ?? null,
    text: record["text"] ?? null,
    stream: record["stream"] ?? null,
    block: observeBlock(record["block"]),
    permission: observePermission(record["permission"]),
    statusState: record["statusState"] ?? null,
  };
}

function prototypeOf(value: object): object | null {
  const next: unknown = Object.getPrototypeOf(value);
  if (typeof next !== "object" || next === null) {
    return null;
  }
  return next;
}

function propertyValue(value: object, key: string): unknown {
  const descriptor = Object.getOwnPropertyDescriptor(value, key);
  if (descriptor === undefined) {
    return undefined;
  }
  if ("value" in descriptor) {
    const stored: unknown = descriptor.value;
    return stored;
  }
  const getter = descriptor.get;
  if (typeof getter !== "function") {
    return undefined;
  }
  const got: unknown = getter.call(value);
  return got;
}

function readProperty(value: object, key: string): unknown {
  let current: object | null = value;
  const seen = new Set<object>();
  while (current !== null && !seen.has(current)) {
    seen.add(current);
    if (Object.hasOwn(current, key)) {
      return propertyValue(current, key);
    }
    current = prototypeOf(current);
  }
  return undefined;
}

function callSendFrame(
  method: Function,
  client: RoamWSClient,
  payload: Record<string, unknown>,
): unknown {
  const result: unknown = method.apply(client, [payload]);
  return result;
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
  readonly sent: string[] = [];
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
    if (typeof data !== "string") {
      throw new Error("RoamWSClient sent a non-JSON WebSocket frame");
    }
    this.sent.push(data);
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

  receive(payload: object): void {
    this.emit(new MessageEvent("message", { data: JSON.stringify(payload) }));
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

function sentFrames(): readonly Record<string, unknown>[] {
  const frames: Record<string, unknown>[] = [];
  for (const socket of FakeWebSocket.sockets) {
    for (const payload of socket.sent) {
      const parsed = parseJson(payload);
      if (!isRecord(parsed)) {
        throw new Error(`expected a JSON object frame, received ${payload}`);
      }
      frames.push(parsed);
    }
  }
  return frames;
}

function openClient(): { readonly client: RoamWSClient; readonly applied: AppliedServerEvent[] } {
  const applied: AppliedServerEvent[] = [];
  const client = new RoamWSClient({
    sessionId: SESSION_ID,
    onEvent: (event) => {
      applied.push(event);
    },
  });
  client.connect();
  const socket = FakeWebSocket.sockets[0];
  if (socket === undefined) {
    throw new Error("connect() did not open a WebSocket");
  }
  socket.open();
  return { client, applied };
}

describe("RoamWSClient structured frames", () => {
  beforeEach(() => {
    FakeWebSocket.sockets = [];
    vi.stubGlobal("WebSocket", FakeWebSocket);
  });

  afterEach(() => {
    vi.unstubAllGlobals();
    vi.restoreAllMocks();
  });

  it("emits input, error, stream, block, permission, checkpoint, and status fields", () => {
    const { applied } = openClient();
    const socket = FakeWebSocket.sockets[0];
    if (socket === undefined) {
      throw new Error("missing socket");
    }

    socket.receive({
      type: "event.input",
      id: 1,
      session_id: SESSION_ID,
      input: { text: "fix the parser" },
    });
    socket.receive({
      type: "event.error",
      id: 2,
      session_id: SESSION_ID,
      error: { kind: "TOKEN_LIMIT", message: "context full" },
    });
    socket.receive({
      type: "event.chunk",
      id: 3,
      session_id: SESSION_ID,
      chunk: { stream: "terminal", text: "$ ls\n" },
    });
    socket.receive({
      type: "event.block",
      id: 4,
      session_id: SESSION_ID,
      block: {
        kind: "code_blob",
        title: "main.go",
        language: "go",
        content: "package main\n",
      },
    });
    socket.receive({
      type: "event.permission",
      id: 5,
      session_id: SESSION_ID,
      permission: {
        id: "perm_bash",
        prompt: "Run the test suite?",
        tool_name: "bash",
        title: "Execute command",
      },
    });
    socket.receive({
      type: "event.checkpoint",
      id: 6,
      session_id: SESSION_ID,
      checkpoint: { checkpoint_id: "cp-9", git_head_sha: "abc123" },
    });
    socket.receive({
      type: "event.status",
      id: 7,
      session_id: SESSION_ID,
      status: { state: "waiting_permission", message: "needs approval" },
    });

    const absent = {
      stream: null,
      block: null,
      permission: null,
      statusState: null,
    };
    expect(applied.map(observe)).toEqual([
      {
        id: 1,
        sessionId: SESSION_ID,
        type: "event.input",
        text: "fix the parser",
        ...absent,
      },
      {
        id: 2,
        sessionId: SESSION_ID,
        type: "event.error",
        text: "context full",
        ...absent,
      },
      {
        id: 3,
        sessionId: SESSION_ID,
        type: "event.chunk",
        text: "$ ls\n",
        ...absent,
        stream: "terminal",
      },
      {
        id: 4,
        sessionId: SESSION_ID,
        type: "event.block",
        text: "package main\n",
        ...absent,
        block: {
          kind: "code_blob",
          title: "main.go",
          language: "go",
          content: "package main\n",
        },
      },
      {
        id: 5,
        sessionId: SESSION_ID,
        type: "event.permission",
        text: "Run the test suite?",
        ...absent,
        permission: {
          id: "perm_bash",
          toolName: "bash",
          prompt: "Run the test suite?",
        },
      },
      {
        id: 6,
        sessionId: SESSION_ID,
        type: "event.checkpoint",
        text: "cp-9",
        ...absent,
      },
      {
        id: 7,
        sessionId: SESSION_ID,
        type: "event.status",
        text: "needs approval",
        ...absent,
        statusState: "waiting_permission",
      },
    ]);
  });

  it("sends JSON frames when the socket is open and returns false when disconnected", () => {
    const client = new RoamWSClient({
      sessionId: SESSION_ID,
      onEvent: () => {
        return undefined;
      },
    });

    const method = readProperty(client, "sendFrame");
    expect(typeof method, "RoamWSClient.sendFrame is missing").toBe("function");
    if (typeof method !== "function") {
      return;
    }

    const inputFrame: Record<string, unknown> = {
      type: "terminal.input",
      data: "ls\r",
    };
    const resizeFrame: Record<string, unknown> = {
      type: "terminal.resize",
      rows: 40,
      cols: 120,
    };

    expect(callSendFrame(method, client, inputFrame)).toBe(false);
    expect(sentFrames()).toEqual([]);

    client.connect();
    const socket = FakeWebSocket.sockets[0];
    if (socket === undefined) {
      throw new Error("connect() did not open a WebSocket");
    }
    socket.open();

    expect(callSendFrame(method, client, inputFrame)).toBe(true);
    expect(callSendFrame(method, client, resizeFrame)).toBe(true);
    expect(sentFrames()).toEqual([inputFrame, resizeFrame]);

    client.disconnect();
    expect(callSendFrame(method, client, inputFrame)).toBe(false);
    expect(sentFrames()).toEqual([inputFrame, resizeFrame]);
  });
});
