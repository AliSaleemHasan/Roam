import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type {
  CapabilitiesResponse,
  ConnectProviderRequest,
  ConnectProviderResponse,
  CreateSessionRequest,
  ProjectRecord,
  SessionRecord,
  StopSessionResponse,
} from "../types/workspace";
import { SessionsPanel } from "./SessionsPanel";

const PROJECT: ProjectRecord = {
  id: "proj_1",
  name: "roam",
  path: "/home/dev/roam",
};

const GROK: SessionRecord = {
  id: "sess_grok",
  project_id: PROJECT.id,
  agent_id: "grok",
  model_id: "grok-4",
  branch: "main",
  status: "running",
};

const CLAUDE: SessionRecord = {
  id: "sess_claude",
  project_id: PROJECT.id,
  agent_id: "claude",
  model_id: "claude-sonnet",
  branch: "feat",
  status: "running",
};

const GROK_BUFFER = "grok-pty-buffer";
const CLAUDE_BUFFER = "claude-pty-buffer";
const VIEW_WIDTH_PX = 390;
const VIEW_HEIGHT_PX = 640;

function restoreDescriptor(
  target: object,
  key: string,
  descriptor: PropertyDescriptor | undefined,
): void {
  if (descriptor === undefined) {
    Reflect.deleteProperty(target, key);
    return;
  }
  Object.defineProperty(target, key, descriptor);
}

function installViewport(): () => void {
  const elementProto = Element.prototype;
  const htmlProto = HTMLElement.prototype;
  const previousRect = Object.getOwnPropertyDescriptor(
    elementProto,
    "getBoundingClientRect",
  );
  const previousClientHeight = Object.getOwnPropertyDescriptor(
    elementProto,
    "clientHeight",
  );
  const previousClientWidth = Object.getOwnPropertyDescriptor(
    elementProto,
    "clientWidth",
  );
  const previousOffsetHeight = Object.getOwnPropertyDescriptor(
    htmlProto,
    "offsetHeight",
  );
  const previousOffsetWidth = Object.getOwnPropertyDescriptor(
    htmlProto,
    "offsetWidth",
  );

  elementProto.getBoundingClientRect = function getBoundingClientRect(): DOMRect {
    return new DOMRect(0, 0, VIEW_WIDTH_PX, VIEW_HEIGHT_PX);
  };
  Object.defineProperty(elementProto, "clientHeight", {
    configurable: true,
    enumerable: true,
    get(): number {
      return VIEW_HEIGHT_PX;
    },
  });
  Object.defineProperty(elementProto, "clientWidth", {
    configurable: true,
    enumerable: true,
    get(): number {
      return VIEW_WIDTH_PX;
    },
  });
  Object.defineProperty(htmlProto, "offsetHeight", {
    configurable: true,
    enumerable: true,
    get(): number {
      return VIEW_HEIGHT_PX;
    },
  });
  Object.defineProperty(htmlProto, "offsetWidth", {
    configurable: true,
    enumerable: true,
    get(): number {
      return VIEW_WIDTH_PX;
    },
  });

  return () => {
    restoreDescriptor(elementProto, "getBoundingClientRect", previousRect);
    restoreDescriptor(elementProto, "clientHeight", previousClientHeight);
    restoreDescriptor(elementProto, "clientWidth", previousClientWidth);
    restoreDescriptor(htmlProto, "offsetHeight", previousOffsetHeight);
    restoreDescriptor(htmlProto, "offsetWidth", previousOffsetWidth);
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

// jsdom has no HTMLDialogElement.showModal. Opening the menu calls it.
function installModalDialog(): () => void {
  const proto = HTMLDialogElement.prototype;
  const previousShowModal = proto.showModal;
  const previousClose = proto.close;
  proto.showModal = function showModal(this: HTMLDialogElement): void {
    this.open = true;
  };
  proto.close = function close(this: HTMLDialogElement): void {
    this.open = false;
    this.dispatchEvent(new Event("close"));
  };
  return () => {
    if (typeof previousShowModal === "function") {
      proto.showModal = previousShowModal;
    } else {
      Reflect.deleteProperty(proto, "showModal");
    }
    if (typeof previousClose === "function") {
      proto.close = previousClose;
    } else {
      Reflect.deleteProperty(proto, "close");
    }
  };
}

function sessionButton(name: RegExp): HTMLElement {
  const menu = screen.getByRole("button", { name: "Menu" });
  if (menu.getAttribute("aria-expanded") !== "true") {
    fireEvent.click(menu);
  }
  return within(screen.getByRole("dialog", { name: "Sessions" })).getByRole("button", {
    name,
  });
}

function socketFor(sessionId: string): FakeWebSocket {
  const matches = FakeWebSocket.sockets.filter((socket) =>
    socket.url.includes(`session_id=${sessionId}`),
  );
  const socket = matches[matches.length - 1];
  if (socket === undefined) {
    throw new Error(`selecting ${sessionId} did not open a WebSocket`);
  }
  return socket;
}

function emitTerminalChunk(session: SessionRecord, text: string): void {
  const socket = socketFor(session.id);
  socket.open();
  socket.receive({
    type: "event.chunk",
    id: 1,
    session_id: session.id,
    chunk: { stream: "terminal", text },
  });
}

describe("SessionsPanel terminal session switch", () => {
  let restoreViewport: (() => void) | null = null;
  let restoreModalDialog: (() => void) | null = null;

  beforeEach(() => {
    FakeWebSocket.sockets = [];
    vi.stubGlobal("WebSocket", FakeWebSocket);
    restoreViewport = installViewport();
    restoreModalDialog = installModalDialog();
  });

  afterEach(() => {
    cleanup();
    restoreModalDialog?.();
    restoreModalDialog = null;
    if (restoreViewport !== null) {
      restoreViewport();
      restoreViewport = null;
    }
    vi.unstubAllGlobals();
    vi.restoreAllMocks();
  });

  it("clears the previous terminal buffer and shows only the selected session", async () => {
    const onStartSession = vi.fn<
      (request: CreateSessionRequest) => Promise<SessionRecord>
    >();
    const onEndSession = vi.fn<
      (sessionId: string) => Promise<StopSessionResponse>
    >();
    const onRescan = vi.fn<() => Promise<CapabilitiesResponse>>();
    const onConnectProvider = vi.fn<
      (request: ConnectProviderRequest) => Promise<ConnectProviderResponse>
    >();

    render(
      <SessionsPanel
        capabilities={null}
        projects={[PROJECT]}
        sessions={[GROK, CLAUDE]}
        loading={false}
        error={null}
        onStartSession={onStartSession}
        onEndSession={onEndSession}
        onRescan={onRescan}
        onConnectProvider={onConnectProvider}
      />,
    );

    fireEvent.click(sessionButton(/grok \(main\)/));
    emitTerminalChunk(GROK, GROK_BUFFER);

    await waitFor(() => {
      expect(screen.getByRole("region", { name: "Terminal" })).toHaveTextContent(
        GROK_BUFFER,
      );
    });

    fireEvent.click(sessionButton(/claude \(feat\)/));
    emitTerminalChunk(CLAUDE, CLAUDE_BUFFER);

    await waitFor(() => {
      const terminal = screen.getByRole("region", { name: "Terminal" });
      expect(terminal).toHaveTextContent(CLAUDE_BUFFER);
      expect(terminal).not.toHaveTextContent(GROK_BUFFER);
    });
    expect(screen.queryByText(GROK_BUFFER)).not.toBeInTheDocument();
  });
});
