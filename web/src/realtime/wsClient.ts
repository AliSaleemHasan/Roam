import type { BlockKind, RichBlock } from "../components/RichBlockCard";

export type ServerEventType =
  | "event.chunk"
  | "event.block"
  | "event.permission"
  | "event.checkpoint"
  | "event.status"
  | "event.input"
  | "event.error";

export type ChunkStream = "terminal" | "assistant" | "agent" | "thought";

export interface AppliedEventPermission {
  readonly id: string;
  readonly toolName?: string;
  readonly prompt: string;
}

export interface AppliedServerEvent {
  readonly id: number;
  readonly sessionId: string;
  readonly type: ServerEventType;
  readonly text: string;
  readonly stream?: ChunkStream;
  readonly block?: RichBlock;
  readonly permission?: AppliedEventPermission;
  readonly statusState?: string;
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
    case "event.input":
    case "event.error":
      return true;
    default:
      return false;
  }
}

function isBlockKind(value: string): value is BlockKind {
  switch (value) {
    case "markdown":
    case "code_blob":
    case "diff_hunk":
    case "terminal":
      return true;
    default:
      return false;
  }
}

function readChunkStream(value: string): ChunkStream | null {
  switch (value) {
    case "terminal":
    case "assistant":
    case "agent":
    case "thought":
      return value;
    default:
      return null;
  }
}

function readString(record: Record<string, unknown>, field: string): string | null {
  const value = record[field];
  return typeof value === "string" ? value : null;
}

interface ParsedEventBody {
  readonly text: string;
  readonly stream?: ChunkStream;
  readonly block?: RichBlock;
  readonly permission?: AppliedEventPermission;
  readonly statusState?: string;
}

function readRecord(
  record: Record<string, unknown>,
  field: string,
): Record<string, unknown> | null {
  const value = record[field];
  return isRecord(value) ? value : null;
}

function parseInput(record: Record<string, unknown>): ParsedEventBody | null {
  const input = readRecord(record, "input");
  if (input === null) {
    return null;
  }
  const text = readString(input, "text");
  if (text === null) {
    return null;
  }
  return { text };
}

function parseError(record: Record<string, unknown>): ParsedEventBody | null {
  const error = readRecord(record, "error");
  if (error === null) {
    return null;
  }
  const text = readString(error, "message");
  if (text === null) {
    return null;
  }
  return { text };
}

function parseChunk(record: Record<string, unknown>): ParsedEventBody | null {
  const chunk = readRecord(record, "chunk");
  if (chunk === null) {
    return null;
  }
  const text = readString(chunk, "text");
  if (text === null) {
    return null;
  }
  const rawStream = readString(chunk, "stream");
  const stream = rawStream === null ? null : readChunkStream(rawStream);
  if (stream === null) {
    return { text };
  }
  return { text, stream };
}

function parseBlock(record: Record<string, unknown>): ParsedEventBody | null {
  const raw = readRecord(record, "block");
  if (raw === null) {
    return null;
  }
  const content = readString(raw, "content");
  if (content === null) {
    return null;
  }
  const kind = readString(raw, "kind");
  if (kind === null || !isBlockKind(kind)) {
    return { text: content };
  }
  const title = readString(raw, "title");
  const language = readString(raw, "language");
  return {
    text: content,
    block: {
      kind,
      content,
      ...(title !== null ? { title } : {}),
      ...(language !== null ? { language } : {}),
    },
  };
}

function parsePermission(record: Record<string, unknown>): ParsedEventBody | null {
  const raw = readRecord(record, "permission");
  if (raw === null) {
    return null;
  }
  const prompt = readString(raw, "prompt") ?? readString(raw, "title");
  if (prompt === null) {
    return null;
  }
  const id = readString(raw, "id");
  if (id === null) {
    return { text: prompt };
  }
  const toolName = readString(raw, "tool_name");
  return {
    text: prompt,
    permission: {
      id,
      prompt,
      ...(toolName !== null ? { toolName } : {}),
    },
  };
}

function parseCheckpoint(record: Record<string, unknown>): ParsedEventBody | null {
  const checkpoint = readRecord(record, "checkpoint");
  if (checkpoint !== null) {
    const text =
      readString(checkpoint, "summary") ??
      readString(checkpoint, "checkpoint_id");
    if (text === null) {
      return null;
    }
    return { text };
  }
  const summary = readString(record, "summary");
  if (summary === null) {
    return null;
  }
  return { text: summary };
}

function parseStatus(record: Record<string, unknown>): ParsedEventBody | null {
  const status = readRecord(record, "status");
  if (status === null) {
    return null;
  }
  const message = readString(status, "message");
  const state = readString(status, "state");
  const text = message !== null && message.length > 0 ? message : state;
  if (text === null) {
    return null;
  }
  if (state === null) {
    return { text };
  }
  return { text, statusState: state };
}

function parseEventBody(
  type: ServerEventType,
  record: Record<string, unknown>,
): ParsedEventBody | null {
  switch (type) {
    case "event.input":
      return parseInput(record);
    case "event.error":
      return parseError(record);
    case "event.chunk":
      return parseChunk(record);
    case "event.block":
      return parseBlock(record);
    case "event.permission":
      return parsePermission(record);
    case "event.checkpoint":
      return parseCheckpoint(record);
    case "event.status":
      return parseStatus(record);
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
  const body = parseEventBody(type, payload);
  if (body === null) {
    return null;
  }
  return {
    kind: "event",
    event: {
      id,
      sessionId,
      type,
      text: body.text,
      ...(body.stream !== undefined ? { stream: body.stream } : {}),
      ...(body.block !== undefined ? { block: body.block } : {}),
      ...(body.permission !== undefined ? { permission: body.permission } : {}),
      ...(body.statusState !== undefined ? { statusState: body.statusState } : {}),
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

  sendFrame(payload: Record<string, unknown>): boolean {
    const socket = this.socket;
    if (socket === null || socket.readyState !== WebSocket.OPEN) {
      return false;
    }
    socket.send(JSON.stringify(payload));
    return true;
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
