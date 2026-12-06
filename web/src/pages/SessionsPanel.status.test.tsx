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

const SESSION: SessionRecord = {
  id: "sess_live",
  project_id: PROJECT.id,
  agent_id: "claude-code",
  model_id: "claude-sonnet",
  branch: "main",
  status: "running",
};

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

function sessionButton(): HTMLElement {
  return within(screen.getByRole("list", { name: "Sessions" })).getByRole("button", {
    name: /claude-code \(main\)/,
  });
}

describe("SessionsPanel live status", () => {
  beforeEach(() => {
    FakeWebSocket.sockets = [];
    vi.stubGlobal("WebSocket", FakeWebSocket);
  });

  afterEach(() => {
    cleanup();
    vi.unstubAllGlobals();
    vi.restoreAllMocks();
  });

  it("updates the visible session status badge when event.status arrives", async () => {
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
        sessions={[SESSION]}
        loading={false}
        error={null}
        onStartSession={onStartSession}
        onEndSession={onEndSession}
        onRescan={onRescan}
        onConnectProvider={onConnectProvider}
      />,
    );

    fireEvent.click(sessionButton());

    expect(sessionButton()).toHaveTextContent("running");
    expect(screen.getByText("sess_live · running")).toBeInTheDocument();

    const socket = FakeWebSocket.sockets[0];
    if (socket === undefined) {
      throw new Error("selecting a session did not open a WebSocket");
    }
    socket.open();
    socket.receive({
      type: "event.status",
      id: 1,
      session_id: SESSION.id,
      status: { state: "waiting_permission", message: "approve the tool" },
    });

    await waitFor(() => {
      expect(sessionButton()).toHaveTextContent("waiting_permission");
      expect(screen.getByText("sess_live · waiting_permission")).toBeInTheDocument();
    });
    expect(sessionButton()).not.toHaveTextContent("running");
    expect(screen.queryByText("sess_live · running")).not.toBeInTheDocument();
  });
});
