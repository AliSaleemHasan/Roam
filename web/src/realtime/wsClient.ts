export type ServerEventType =
  | "event.chunk"
  | "event.block"
  | "event.permission"
  | "event.checkpoint"
  | "event.status";

export interface AppliedServerEvent {
  readonly id: number;
  readonly sessionId: string;
  readonly type: ServerEventType;
  readonly text: string;
}

export interface RoamWSClientOptions {
  readonly sessionId: string;
  readonly onEvent: (event: AppliedServerEvent) => void;
}

const RECONNECT_BASE_MS = 250;
const RECONNECT_MAX_SHIFT = 5;

type IncomingFrame =
  | { readonly kind: "resync" }
  | { readonly kind: "event"; readonly event: AppliedServerEvent };

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === "object" && value !== null && !Array.isArray(value);
}

function isServerEventType(value: unknown): value is ServerEventType {
  switch (value) {
    case "event.chunk":
    case "event.block":
    case "event.permission":
    case "event.checkpoint":
    case "event.status":
      return true;
    default:
      return false;
  }
}

function readString(record: Record<string, unknown>, field: string): string | null {
  const value = record[field];
  return typeof value === "string" ? value : null;
}

function readEventText(
  type: ServerEventType,
  record: Record<string, unknown>,
): string | null {
  switch (type) {
    case "event.chunk": {
      const chunk = record["chunk"];
      return isRecord(chunk) ? readString(chunk, "text") : null;
    }
    case "event.block": {
      const block = record["block"];
      return isRecord(block) ? readString(block, "content") : null;
    }
    case "event.permission": {
      const permission = record["permission"];
      if (!isRecord(permission)) {
        return null;
      }
      return readString(permission, "prompt") ?? readString(permission, "title");
    }
    case "event.checkpoint": {
      const checkpoint = record["checkpoint"];
      if (isRecord(checkpoint)) {
        return (
          readString(checkpoint, "summary") ??
          readString(checkpoint, "checkpoint_id")
        );
      }
      return readString(record, "summary");
    }
    case "event.status": {
      const status = record["status"];
      if (!isRecord(status)) {
        return null;
      }
      const message = readString(status, "message");
      if (message !== null && message.length > 0) {
        return message;
      }
      return readString(status, "state");
    }
    default: {
      const _exhaustive: never = type;
      return _exhaustive;
    }
  }
}

function parseJson(text: string): unknown {
  return JSON.parse(text);
}

function parseIncomingFrame(data: unknown, sessionId: string): IncomingFrame | null {
  if (typeof data !== "string") {
    return null;
  }
  let payload: unknown;
  try {
    payload = parseJson(data);
  } catch {
    return null;
  }
  if (!isRecord(payload)) {
    return null;
  }
  if (payload["type"] === "resync.required") {
    return { kind: "resync" };
  }
  const type = payload["type"];
  if (!isServerEventType(type)) {
    return null;
  }
  const id = payload["id"];
  const frameSessionId = payload["session_id"];
  if (typeof id !== "number" || !Number.isInteger(id)) {
    return null;
  }
  if (frameSessionId !== sessionId) {
    return null;
  }
  const text = readEventText(type, payload);
  if (text === null) {
    return null;
  }
  return {
    kind: "event",
    event: {
      id,
      sessionId,
      type,
      text,
    },
  };
}

function roamSocketUrl(sessionId: string, after: number | null): string {
  const page = new URL(globalThis.location.href);
  const protocol = page.protocol === "https:" ? "wss:" : "ws:";
  const url = new URL(`${protocol}//${page.host}/ws`);
  url.searchParams.set("session_id", sessionId);
  if (after !== null) {
    url.searchParams.set("after", String(after));
  }
  return url.toString();
}

export class RoamWSClient {
  private readonly sessionId: string;
  private readonly onEvent: (event: AppliedServerEvent) => void;
  private socket: WebSocket | null = null;
  private lastEventId: number | null = null;
  private readonly appliedIds = new Set<number>();
  private reconnectAttempt = 0;
  private reconnectTimer: ReturnType<typeof setTimeout> | null = null;
  private disconnected = false;

  constructor(options: RoamWSClientOptions) {
    this.sessionId = options.sessionId;
    this.onEvent = options.onEvent;
  }

  connect(): void {
    this.disconnected = false;
    this.clearReconnectTimer();
    if (this.socket !== null && this.socket.readyState !== WebSocket.CLOSED) {
      return;
    }
    this.openSocket();
  }

  disconnect(): void {
    this.disconnected = true;
    this.clearReconnectTimer();
    const current = this.socket;
    this.socket = null;
    if (current !== null && current.readyState !== WebSocket.CLOSED) {
      current.close();
    }
  }

  private openSocket(): void {
    if (this.socket !== null && this.socket.readyState !== WebSocket.CLOSED) {
      return;
    }
    const socket = new WebSocket(
      roamSocketUrl(this.sessionId, this.lastEventId),
    );
    this.socket = socket;
    socket.onopen = () => {
      if (this.socket !== socket) {
        return;
      }
      this.reconnectAttempt = 0;
    };
    socket.onmessage = (event) => {
      this.handleMessage(socket, event);
    };
    socket.onclose = () => {
      this.handleClose(socket);
    };
  }

  private handleMessage(socket: WebSocket, event: MessageEvent): void {
    if (this.socket !== socket) {
      return;
    }
    const data: unknown = event.data;
    const frame = parseIncomingFrame(data, this.sessionId);
    if (frame === null) {
      return;
    }
    switch (frame.kind) {
      case "resync":
        this.reconnectForResync();
        return;
      case "event":
        this.apply(frame.event);
        return;
      default: {
        const _exhaustive: never = frame;
        return _exhaustive;
      }
    }
  }

  private apply(event: AppliedServerEvent): void {
    if (this.appliedIds.has(event.id)) {
      return;
    }
    this.appliedIds.add(event.id);
    if (this.lastEventId === null || event.id > this.lastEventId) {
      this.lastEventId = event.id;
    }
    this.onEvent(event);
  }

  private handleClose(socket: WebSocket): void {
    if (this.socket !== socket) {
      return;
    }
    this.socket = null;
    if (this.disconnected) {
      return;
    }
    this.scheduleReconnect();
  }

  private reconnectForResync(): void {
    const current = this.socket;
    if (current !== null && current.readyState !== WebSocket.CLOSED) {
      current.close();
      return;
    }
    this.scheduleReconnect();
  }

  private scheduleReconnect(): void {
    if (this.disconnected || this.reconnectTimer !== null) {
      return;
    }
    const shift = Math.min(this.reconnectAttempt, RECONNECT_MAX_SHIFT);
    const delayMs = RECONNECT_BASE_MS * 2 ** shift;
    this.reconnectAttempt += 1;
    this.reconnectTimer = setTimeout(() => {
      this.reconnectTimer = null;
      if (this.disconnected) {
        return;
      }
      this.openSocket();
    }, delayMs);
  }

  private clearReconnectTimer(): void {
    if (this.reconnectTimer === null) {
      return;
    }
    clearTimeout(this.reconnectTimer);
    this.reconnectTimer = null;
  }
}
