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

const ALPHA: ProjectRecord = {
  id: "proj_alpha",
  name: "alpha",
  path: "/home/dev/alpha",
};

const BETA: ProjectRecord = {
  id: "proj_beta",
  name: "beta",
  path: "/home/dev/beta",
  vcs_type: "git",
};

const PERMISSION_SESSION: SessionRecord = {
  id: "sess_perm",
  project_id: PROJECT.id,
  agent_id: "claude-code",
  model_id: "claude-sonnet",
  status: "running",
};

const RESUME_SESSION: SessionRecord = {
  id: "sess_resume",
  project_id: PROJECT.id,
  agent_id: "claude-code",
  model_id: "claude-sonnet",
  status: "paused_resumable",
};

const HANDOFF_SESSION: SessionRecord = {
  id: "sess_handoff",
  project_id: PROJECT.id,
  agent_id: "claude-code",
  model_id: "claude-opus",
  status: "paused_resumable",
};

const DIFF_SESSION: SessionRecord = {
  id: "sess_diff",
  project_id: BETA.id,
  agent_id: "claude-code",
  model_id: "claude-sonnet",
  status: "running",
};

const SAVED_PERMISSION_ID = "perm_saved";
const SAVED_TOOL = "Edit file";
const LIVE_PERMISSION_ID = "perm_live";
const LIVE_TOOL = "Bash";
const LIVE_PROMPT = "Delete the temporary directory?";
const RESUME_SUMMARY = "Paused before continuing the parser.";
const HANDOFF_SUMMARY = "Paused before switching models.";
const DIFF_FILE = "src/main.ts";

const CAPABILITIES: CapabilitiesResponse = {
  agents: [
    {
      id: "claude-code",
      supports_audio: true,
      models: ["claude-sonnet", "claude-opus"],
    },
    {
      id: "codex-cli",
      supports_audio: false,
      models: ["gpt-5"],
    },
  ],
  providers: [
    {
      id: "ollama",
      models: ["llama3"],
    },
  ],
  workspace_roots: ["/home/dev"],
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

interface RecordedCall {
  readonly url: URL;
  readonly method: string;
  readonly body: string | null;
}

function jsonResponse(body: unknown, status = 200): Response {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json" },
  });
}

function problemResponse(detail: string): Response {
  return new Response(
    JSON.stringify({
      type: "about:blank",
      title: "Not Found",
      status: 404,
      detail,
      code: "HTTP_404",
      request_id: "",
    }),
    {
      status: 404,
      headers: { "Content-Type": "application/problem+json" },
    },
  );
}

function requestUrl(input: RequestInfo | URL): URL {
  if (typeof input === "string") {
    return new URL(input, "http://roam.local");
  }
  if (input instanceof URL) {
    return input;
  }
  return new URL(input.url, "http://roam.local");
}

function requestMethod(init: RequestInit | undefined): string {
  return (init?.method ?? "GET").toUpperCase();
}

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === "object" && value !== null && !Array.isArray(value);
}

function readJsonObject(body: BodyInit | null | undefined): Record<string, unknown> {
  if (typeof body !== "string") {
    throw new Error("expected a JSON string body");
  }
  const parsed: unknown = JSON.parse(body);
  if (!isRecord(parsed)) {
    throw new Error("expected a JSON object body");
  }
  return parsed;
}

function installFetch(
  calls: RecordedCall[],
  handle: (call: RecordedCall) => Response | Promise<Response>,
): void {
  vi.spyOn(globalThis, "fetch").mockImplementation((input, init) => {
    const call: RecordedCall = {
      url: requestUrl(input),
      method: requestMethod(init),
      body: typeof init?.body === "string" ? init.body : null,
    };
    calls.push(call);
    return Promise.resolve(handle(call));
  });
}

function postsTo(
  calls: readonly RecordedCall[],
  pathname: string,
): readonly RecordedCall[] {
  return calls.filter((call) => call.method === "POST" && call.url.pathname === pathname);
}

function requireOne(calls: readonly RecordedCall[], label: string): RecordedCall {
  const call = calls[0];
  if (calls.length !== 1 || call === undefined) {
    throw new Error(`${label} expected 1 fetch, saw ${calls.length}`);
  }
  return call;
}

// jsdom has no HTMLDialogElement.showModal. Opening sets the open attribute.
function installModalDialog(): () => void {
  const proto = HTMLDialogElement.prototype;
  const previousShowModal = proto.showModal;
  const previousClose = proto.close;
  proto.showModal = function showModal(this: HTMLDialogElement): void {
    this.open = true;
  };
  proto.close = function close(this: HTMLDialogElement): void {
    this.open = false;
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

// Stop is absent once a session is paused, so the menu button is the open-session signal.
function sessionIsOpen(): boolean {
  return screen.queryByRole("button", { name: "Menu" }) !== null;
}

function openSessionMenu(): HTMLElement {
  const button = screen.getByRole("button", { name: "Menu" });
  if (button.getAttribute("aria-expanded") !== "true") {
    fireEvent.click(button);
  }
  return screen.getByRole("dialog", { name: "Sessions" });
}

function sessionsDialog(): HTMLElement {
  const dialog = screen.getAllByRole("dialog", { hidden: true }).find((node) => {
    return node.getAttribute("aria-label") === "Sessions";
  });
  if (dialog === undefined) {
    throw new Error("Sessions dialog is missing");
  }
  return dialog;
}

function buttonPlace(name: string): {
  readonly inDialog: boolean;
  readonly onPage: boolean;
} {
  const dialog = sessionsDialog();
  return {
    inDialog: within(dialog).queryByRole("button", { name, hidden: true }) !== null,
    onPage: screen
      .queryAllByRole("button", { name })
      .some((button) => !dialog.contains(button)),
  };
}

function pageButton(name: string): HTMLElement {
  const dialog = sessionsDialog();
  const button = screen
    .queryAllByRole("button", { name })
    .find((candidate) => !dialog.contains(candidate));
  if (button === undefined) {
    throw new Error(`${name} is not on the open conversation`);
  }
  return button;
}

function switchModelDialog(): HTMLElement {
  const dialog = screen.getAllByRole("dialog").find((node) => {
    return (
      node.getAttribute("aria-label") !== "Sessions" &&
      within(node).queryByRole("textbox", { name: "Note" }) !== null
    );
  });
  if (dialog === undefined) {
    throw new Error("Switch Model did not open its dialog");
  }
  return dialog;
}

function sessionList(): HTMLElement {
  if (sessionIsOpen()) {
    return within(openSessionMenu()).getByRole("list", { name: "Sessions" });
  }
  return screen.getByRole("list", { name: "Sessions" });
}

function sessionRow(agentId: string, modelId: string): HTMLElement {
  return within(sessionList()).getByRole("button", {
    name: new RegExp(`${agentId} · ${modelId}`),
  });
}

function detailBody(
  session: SessionRecord,
  pending: readonly { readonly id: string; readonly tool_name: string; readonly status: string }[],
  summary: string | null,
): unknown {
  return {
    session,
    latest_checkpoint:
      summary === null
        ? null
        : {
            id: `ckpt_${session.id}`,
            session_id: session.id,
            step_index: 4,
            summary_brief: summary,
          },
    pending_permissions: pending,
  };
}

function listBody(sessions: readonly SessionRecord[]): unknown {
  return { items: sessions, next_cursor: "" };
}

function renderPanel(
  capabilities: CapabilitiesResponse | null,
  projects: readonly ProjectRecord[],
  sessions: readonly SessionRecord[],
): void {
  const onStartSession = vi.fn<
    (request: CreateSessionRequest) => Promise<SessionRecord>
  >();
  const onEndSession = vi.fn<(sessionId: string) => Promise<StopSessionResponse>>();
  const onRescan = vi.fn<() => Promise<CapabilitiesResponse>>();
  const onConnectProvider = vi.fn<
    (request: ConnectProviderRequest) => Promise<ConnectProviderResponse>
  >();
  render(
    <SessionsPanel
      capabilities={capabilities}
      projects={projects}
      sessions={sessions}
      loading={false}
      error={null}
      onStartSession={onStartSession}
      onEndSession={onEndSession}
      onRescan={onRescan}
      onConnectProvider={onConnectProvider}
    />,
  );
}

function openSelectedSocket(): FakeWebSocket {
  const socket = FakeWebSocket.sockets[0];
  if (socket === undefined) {
    throw new Error("selecting a session did not open a WebSocket");
  }
  socket.open();
  return socket;
}

describe("SessionsPanel mounted controls", () => {
  let restoreModalDialog: (() => void) | null = null;

  beforeEach(() => {
    FakeWebSocket.sockets = [];
    vi.stubGlobal("WebSocket", FakeWebSocket);
    restoreModalDialog = installModalDialog();
  });

  afterEach(() => {
    cleanup();
    restoreModalDialog?.();
    restoreModalDialog = null;
    vi.unstubAllGlobals();
    vi.restoreAllMocks();
  });

  it("shows a permission card for a saved or live prompt and dismisses it after allow or deny", async () => {
    let pending = [
      {
        id: SAVED_PERMISSION_ID,
        tool_name: SAVED_TOOL,
        status: "pending",
      },
    ];
    const calls: RecordedCall[] = [];
    installFetch(calls, (call) => {
      if (call.method === "GET" && call.url.pathname === "/api/v1/sessions") {
        return jsonResponse(listBody([PERMISSION_SESSION]));
      }
      if (
        call.method === "GET" &&
        call.url.pathname === `/api/v1/sessions/${PERMISSION_SESSION.id}`
      ) {
        return jsonResponse(detailBody(PERMISSION_SESSION, pending, null));
      }
      if (
        call.method === "POST" &&
        call.url.pathname ===
          `/api/v1/sessions/${PERMISSION_SESSION.id}/permission/${SAVED_PERMISSION_ID}`
      ) {
        pending = [];
        return jsonResponse({
          permission_id: SAVED_PERMISSION_ID,
          status: "allow",
        });
      }
      if (
        call.method === "POST" &&
        call.url.pathname ===
          `/api/v1/sessions/${PERMISSION_SESSION.id}/permission/${LIVE_PERMISSION_ID}`
      ) {
        return jsonResponse({
          permission_id: LIVE_PERMISSION_ID,
          status: "deny",
        });
      }
      return problemResponse(`${call.method} ${call.url.pathname}`);
    });

    renderPanel(null, [PROJECT], [PERMISSION_SESSION]);

    expect(screen.queryByRole("button", { name: "Allow" })).not.toBeInTheDocument();
    fireEvent.click(sessionRow("claude-code", "claude-sonnet"));

    expect(await screen.findByRole("button", { name: "Allow" })).toBeVisible();
    expect(screen.getByRole("button", { name: "Deny" })).toBeVisible();
    expect(screen.getByText(SAVED_TOOL)).toBeVisible();

    fireEvent.click(screen.getByRole("button", { name: "Allow" }));

    await waitFor(() => {
      const allowCall = requireOne(
        postsTo(
          calls,
          `/api/v1/sessions/${PERMISSION_SESSION.id}/permission/${SAVED_PERMISSION_ID}`,
        ),
        "allow",
      );
      expect(readJsonObject(allowCall.body)).toEqual({ decision: "allow" });
    });
    await waitFor(() => {
      expect(screen.queryByText(SAVED_TOOL)).not.toBeInTheDocument();
      expect(screen.queryByRole("button", { name: "Allow" })).not.toBeInTheDocument();
    });

    openSelectedSocket().receive({
      type: "event.permission",
      id: 4,
      session_id: PERMISSION_SESSION.id,
      permission: {
        id: LIVE_PERMISSION_ID,
        prompt: LIVE_PROMPT,
        tool_name: LIVE_TOOL,
      },
    });

    expect(await screen.findByText(LIVE_TOOL)).toBeVisible();
    expect(screen.getByText(LIVE_PROMPT)).toBeVisible();
    fireEvent.click(screen.getByRole("button", { name: "Deny" }));

    await waitFor(() => {
      const denyCall = requireOne(
        postsTo(
          calls,
          `/api/v1/sessions/${PERMISSION_SESSION.id}/permission/${LIVE_PERMISSION_ID}`,
        ),
        "deny",
      );
      expect(readJsonObject(denyCall.body)).toEqual({ decision: "deny" });
    });
    await waitFor(() => {
      expect(screen.queryByText(LIVE_TOOL)).not.toBeInTheDocument();
      expect(screen.queryByRole("button", { name: "Deny" })).not.toBeInTheDocument();
    });
  });

  it("resumes or hands off a paused session with discovered agents and refreshes the session list", async () => {
    const serverSessions: SessionRecord[] = [
      { ...RESUME_SESSION },
      { ...HANDOFF_SESSION },
    ];

    function replaceSession(next: SessionRecord): void {
      const index = serverSessions.findIndex((item) => item.id === next.id);
      if (index < 0) {
        throw new Error(`missing session ${next.id}`);
      }
      serverSessions[index] = next;
    }

    function sessionById(id: string): SessionRecord {
      const session = serverSessions.find((item) => item.id === id);
      if (session === undefined) {
        throw new Error(`missing session ${id}`);
      }
      return session;
    }

    const calls: RecordedCall[] = [];
    installFetch(calls, (call) => {
      if (call.method === "GET" && call.url.pathname === "/api/v1/sessions") {
        return jsonResponse(listBody(serverSessions));
      }
      if (call.method === "GET" && call.url.pathname === `/api/v1/sessions/${RESUME_SESSION.id}`) {
        return jsonResponse(detailBody(sessionById(RESUME_SESSION.id), [], RESUME_SUMMARY));
      }
      if (
        call.method === "GET" &&
        call.url.pathname === `/api/v1/sessions/${HANDOFF_SESSION.id}`
      ) {
        return jsonResponse(
          detailBody(sessionById(HANDOFF_SESSION.id), [], HANDOFF_SUMMARY),
        );
      }
      if (
        call.method === "POST" &&
        call.url.pathname === `/api/v1/sessions/${HANDOFF_SESSION.id}/handoff`
      ) {
        const next: SessionRecord = {
          ...sessionById(HANDOFF_SESSION.id),
          agent_id: "codex-cli",
          model_id: "gpt-5",
        };
        replaceSession(next);
        return jsonResponse(
          {
            session: next,
            handoff_checkpoint_id: `ckpt_${HANDOFF_SESSION.id}`,
          },
          202,
        );
      }
      if (
        call.method === "POST" &&
        call.url.pathname === `/api/v1/sessions/${RESUME_SESSION.id}/resume`
      ) {
        const next: SessionRecord = {
          ...sessionById(RESUME_SESSION.id),
          status: "running",
        };
        replaceSession(next);
        return jsonResponse(
          {
            session: next,
            resumed_from_checkpoint_id: `ckpt_${RESUME_SESSION.id}`,
          },
          202,
        );
      }
      return problemResponse(`${call.method} ${call.url.pathname}`);
    });

    renderPanel(CAPABILITIES, [PROJECT], [RESUME_SESSION, HANDOFF_SESSION]);

    expect(screen.queryByRole("button", { name: /^Resume\b/i })).not.toBeInTheDocument();
    fireEvent.click(sessionRow("claude-code", "claude-opus"));

    const handoffMenu = openSessionMenu();
    expect(await within(handoffMenu).findByRole("button", { name: /^Resume\b/i })).toBeVisible();
    expect(within(handoffMenu).getByRole("button", { name: /^Switch Model\b/i })).toBeVisible();
    expect(within(handoffMenu).getByText(HANDOFF_SUMMARY)).toBeVisible();
    expect(screen.queryByText(RESUME_SUMMARY)).not.toBeInTheDocument();
    expect(within(handoffMenu).getByRole("status", { name: "Active agent claude-code" })).toBeVisible();
    expect(within(handoffMenu).getByRole("status", { name: "Active model claude-opus" })).toBeVisible();

    fireEvent.click(within(handoffMenu).getByRole("button", { name: /^Switch Model\b/i }));
    const dialog = switchModelDialog();
    const agentSelect = within(dialog).getByRole("combobox", { name: "Agent" });
    expect(within(agentSelect).getByRole("option", { name: "claude-code" })).toHaveProperty(
      "value",
      "claude-code",
    );
    expect(within(agentSelect).getByRole("option", { name: "codex-cli" })).toHaveProperty(
      "value",
      "codex-cli",
    );
    expect(within(agentSelect).getByRole("option", { name: "ollama" })).toHaveProperty(
      "value",
      "ollama",
    );
    expect(within(dialog).getByRole("option", { name: "claude-sonnet" })).toBeInTheDocument();
    expect(within(dialog).getByRole("option", { name: "claude-opus" })).toBeInTheDocument();

    fireEvent.change(agentSelect, { target: { value: "ollama" } });
    expect(within(dialog).getByRole("option", { name: "llama3" })).toBeInTheDocument();
    expect(within(dialog).queryByRole("option", { name: "claude-opus" })).not.toBeInTheDocument();
    expect(within(dialog).queryByRole("option", { name: "gpt-5" })).not.toBeInTheDocument();

    fireEvent.change(agentSelect, { target: { value: "codex-cli" } });
    const modelSelect = within(dialog).getByRole("combobox", { name: "Model" });
    expect(within(modelSelect).getByRole("option", { name: "gpt-5" })).toHaveProperty(
      "value",
      "gpt-5",
    );
    fireEvent.change(modelSelect, { target: { value: "gpt-5" } });
    fireEvent.click(within(dialog).getByRole("button", { name: /^Handoff$/ }));

    await waitFor(() => {
      const handoffCall = requireOne(
        postsTo(calls, `/api/v1/sessions/${HANDOFF_SESSION.id}/handoff`),
        "handoff",
      );
      expect(readJsonObject(handoffCall.body)).toEqual({
        target_agent_id: "codex-cli",
        target_model_id: "gpt-5",
        note: "",
      });
    });
    await waitFor(() => {
      expect(sessionRow("codex-cli", "gpt-5")).toBeInTheDocument();
    });
    expect(
      within(sessionList()).queryByRole("button", {
        name: /claude-code · claude-opus/,
      }),
    ).not.toBeInTheDocument();
    expect(sessionRow("claude-code", "claude-sonnet")).toHaveTextContent("Paused");

    fireEvent.click(sessionRow("claude-code", "claude-sonnet"));
    const resumeMenu = openSessionMenu();
    expect(await within(resumeMenu).findByText(RESUME_SUMMARY)).toBeVisible();
    fireEvent.click(within(resumeMenu).getByRole("button", { name: /^Resume\b/i }));

    await waitFor(() => {
      const resumeCall = requireOne(
        postsTo(calls, `/api/v1/sessions/${RESUME_SESSION.id}/resume`),
        "resume",
      );
      expect(readJsonObject(resumeCall.body)).toEqual({});
    });
    await waitFor(() => {
      expect(sessionRow("claude-code", "claude-sonnet")).toHaveTextContent("Thinking");
      expect(sessionRow("claude-code", "claude-sonnet")).not.toHaveTextContent(
        "Paused",
      );
    });
    expect(screen.queryByRole("button", { name: /^Resume\b/i })).not.toBeInTheDocument();
  });

  it("opens the project diff from the conversation for a git session", async () => {
    const calls: RecordedCall[] = [];
    installFetch(calls, (call) => {
      if (call.method === "GET" && call.url.pathname === "/api/v1/sessions") {
        return jsonResponse(listBody([DIFF_SESSION]));
      }
      if (call.method === "GET" && call.url.pathname === `/api/v1/sessions/${DIFF_SESSION.id}`) {
        return jsonResponse(detailBody(DIFF_SESSION, [], null));
      }
      if (
        call.method === "GET" &&
        call.url.pathname === `/api/v1/projects/${BETA.id}/diff` &&
        call.url.searchParams.get("stat") === "1"
      ) {
        return jsonResponse({
          files: [{ path: DIFF_FILE, additions: 4, deletions: 1 }],
        });
      }
      return problemResponse(`${call.method} ${call.url.pathname}`);
    });

    renderPanel(null, [ALPHA, BETA], [DIFF_SESSION]);

    const catalog = openSessionMenu();
    fireEvent.click(within(catalog).getByRole("tab", { name: "beta" }));
    fireEvent.click(sessionRow("claude-code", "claude-sonnet"));

    const diffMenu = openSessionMenu();
    expect(buttonPlace("Diff")).toEqual({ inDialog: false, onPage: true });
    expect(screen.getByRole("textbox", { name: "Message" })).toBeVisible();
    expect(screen.queryByText(`${DIFF_SESSION.id} · Thinking`)).not.toBeInTheDocument();
    fireEvent.click(within(diffMenu).getByRole("tab", { name: "alpha" }));

    expect(buttonPlace("Diff")).toEqual({ inDialog: false, onPage: true });
    expect(screen.queryByRole("region", { name: "Project diff" })).not.toBeInTheDocument();
    expect(calls.some((call) => call.url.pathname.endsWith("/diff"))).toBe(false);

    fireEvent.click(pageButton("Diff"));

    const drawer = await screen.findByRole("region", { name: "Project diff" });
    const fileButton = await within(drawer).findByRole("button", {
      name: new RegExp(DIFF_FILE.replace(/[.*+?^${}()|[\]\\]/g, "\\$&")),
    });
    expect(fileButton).toHaveTextContent("4 additions, 1 deletions");

    const diffCalls = calls.filter((call) => call.url.pathname.endsWith("/diff"));
    expect(diffCalls.map((call) => call.url.pathname)).toEqual([
      `/api/v1/projects/${BETA.id}/diff`,
    ]);
    expect(diffCalls[0]?.url.searchParams.get("stat")).toBe("1");
  });

  it("hides Diff unless the active session's project is a git repo", async () => {
    const notes: ProjectRecord = {
      id: "proj_notes",
      name: "notes",
      path: "/home/dev/notes",
    };
    const blank: ProjectRecord = {
      id: "proj_blank",
      name: "blank",
      path: "/home/dev/blank",
      vcs_type: "",
    };
    const loose: ProjectRecord = {
      id: "proj_loose",
      name: "loose",
      path: "/home/dev/loose",
      vcs_type: "none",
    };
    const localGit: ProjectRecord = {
      id: "proj_local",
      name: "local-git",
      path: "/home/dev/local-git",
      vcs_type: "git",
    };
    const sessions: readonly SessionRecord[] = [
      {
        id: "sess_notes",
        project_id: notes.id,
        agent_id: "claude-code",
        model_id: "claude-sonnet",
        status: "running",
      },
      {
        id: "sess_blank",
        project_id: blank.id,
        agent_id: "claude-code",
        model_id: "claude-sonnet",
        status: "running",
      },
      {
        id: "sess_loose",
        project_id: loose.id,
        agent_id: "claude-code",
        model_id: "claude-sonnet",
        status: "running",
      },
      {
        id: "sess_local",
        project_id: localGit.id,
        agent_id: "claude-code",
        model_id: "claude-sonnet",
        status: "running",
      },
    ];
    const calls: RecordedCall[] = [];
    installFetch(calls, (call) => {
      if (call.method === "GET" && call.url.pathname === "/api/v1/sessions") {
        return jsonResponse(listBody(sessions));
      }
      for (const session of sessions) {
        if (call.method === "GET" && call.url.pathname === `/api/v1/sessions/${session.id}`) {
          return jsonResponse(detailBody(session, [], null));
        }
      }
      return problemResponse(`${call.method} ${call.url.pathname}`);
    });

    renderPanel(null, [notes, blank, loose, localGit], sessions);

    const seen: Record<string, { readonly inDialog: boolean; readonly onPage: boolean }> = {};
    for (const item of [
      { key: "missing", project: "notes", sessionId: "sess_notes" },
      { key: "empty", project: "blank", sessionId: "sess_blank" },
      { key: "none", project: "loose", sessionId: "sess_loose" },
      { key: "git", project: "local-git", sessionId: "sess_local" },
    ]) {
      if (screen.queryByRole("button", { name: "Menu" }) !== null) {
        const menu = openSessionMenu();
        fireEvent.click(within(menu).getByRole("tab", { name: item.project }));
        fireEvent.click(
          within(menu).getByRole("button", { name: /claude-code · claude-sonnet/ }),
        );
      } else {
        fireEvent.click(screen.getByRole("tab", { name: item.project }));
        fireEvent.click(sessionRow("claude-code", "claude-sonnet"));
      }
      await screen.findByRole("textbox", { name: "Message" });
      openSessionMenu();
      seen[item.key] = buttonPlace("Diff");
    }

    expect(seen).toEqual({
      missing: { inDialog: false, onPage: false },
      empty: { inDialog: false, onPage: false },
      none: { inDialog: false, onPage: false },
      git: { inDialog: false, onPage: true },
    });
  });

  it("shows one Stop on the open conversation only while the session is running or waiting, and keeps resume in the menu on a paused session", async () => {
    const project: ProjectRecord = {
      id: "proj_stop_gate",
      name: "stop-lab",
      path: "/home/dev/stop-lab",
      vcs_type: "git",
    };
    const running: SessionRecord = {
      id: "sess_run",
      project_id: project.id,
      agent_id: "claude-code",
      model_id: "claude-sonnet",
      status: "running",
    };
    const waiting: SessionRecord = {
      id: "sess_wait",
      project_id: project.id,
      agent_id: "claude-code",
      model_id: "claude-opus",
      status: "waiting_permission",
    };
    const paused: SessionRecord = {
      id: "sess_pause",
      project_id: project.id,
      agent_id: "codex-cli",
      model_id: "gpt-5",
      status: "paused_resumable",
    };
    const completed: SessionRecord = {
      id: "sess_done",
      project_id: project.id,
      agent_id: "ollama",
      model_id: "llama3",
      status: "completed",
    };
    const failed: SessionRecord = {
      id: "sess_fail",
      project_id: project.id,
      agent_id: "claude-code",
      model_id: "claude-haiku",
      status: "failed",
    };
    const sessions = [running, waiting, paused, completed, failed];
    const calls: RecordedCall[] = [];
    installFetch(calls, (call) => {
      if (call.method === "GET" && call.url.pathname === "/api/v1/sessions") {
        return jsonResponse(listBody(sessions));
      }
      for (const session of sessions) {
        if (call.method === "GET" && call.url.pathname === `/api/v1/sessions/${session.id}`) {
          return jsonResponse(
            detailBody(session, [], session.id === paused.id ? "Paused before the next edit." : null),
          );
        }
      }
      return problemResponse(`${call.method} ${call.url.pathname}`);
    });

    renderPanel(CAPABILITIES, [project], sessions);

    async function openStatus(session: SessionRecord, label: string): Promise<HTMLElement> {
      const name = new RegExp(`${session.agent_id} · ${session.model_id}`);
      if (screen.queryByRole("button", { name: "Menu" }) !== null) {
        const menu = openSessionMenu();
        fireEvent.click(within(menu).getByRole("button", { name }));
      } else {
        fireEvent.click(sessionRow(session.agent_id, session.model_id));
      }
      await screen.findByRole("textbox", { name: "Message" });
      const menu = openSessionMenu();
      expect(within(menu).getByRole("button", { name })).toHaveTextContent(label);
      return menu;
    }

    function controls(menu: HTMLElement): {
      readonly page: {
        readonly stop: number;
        readonly resume: boolean;
        readonly switchModel: boolean;
      };
      readonly menu: {
        readonly stop: number;
        readonly resume: boolean;
        readonly switchModel: boolean;
      };
    } {
      const dialog = sessionsDialog();
      const onPage = (name: string | RegExp): HTMLElement[] => {
        return screen
          .queryAllByRole("button", { name })
          .filter((button) => !dialog.contains(button));
      };
      return {
        page: {
          stop: onPage("Stop").length,
          resume: onPage(/^Resume\b/i).length > 0,
          switchModel: onPage(/^Switch Model\b/i).length > 0,
        },
        menu: {
          stop: within(menu).queryAllByRole("button", { name: "Stop", hidden: true }).length,
          resume: within(menu).queryByRole("button", { name: /^Resume\b/i, hidden: true }) !== null,
          switchModel:
            within(menu).queryByRole("button", { name: /^Switch Model\b/i, hidden: true }) !== null,
        },
      };
    }

    const runningMenu = await openStatus(running, "Thinking");
    const runningControls = controls(runningMenu);
    const waitingMenu = await openStatus(waiting, "Waiting for you");
    const waitingControls = controls(waitingMenu);
    const pausedMenu = await openStatus(paused, "Paused");
    await within(pausedMenu).findByRole("button", { name: /^Resume\b/i });
    await within(pausedMenu).findByRole("button", { name: /^Switch Model\b/i });
    const pausedControls = controls(pausedMenu);
    const completedMenu = await openStatus(completed, "Done");
    const completedControls = controls(completedMenu);
    const failedMenu = await openStatus(failed, "Failed");
    const failedControls = controls(failedMenu);

    const absent = {
      page: { stop: 0, resume: false, switchModel: false },
      menu: { stop: 0, resume: false, switchModel: false },
    };
    expect({
      running: runningControls,
      waiting: waitingControls,
      paused: pausedControls,
      completed: completedControls,
      failed: failedControls,
    }).toEqual({
      running: {
        page: { stop: 1, resume: false, switchModel: false },
        menu: { stop: 0, resume: false, switchModel: false },
      },
      waiting: {
        page: { stop: 1, resume: false, switchModel: false },
        menu: { stop: 0, resume: false, switchModel: false },
      },
      paused: {
        page: { stop: 0, resume: false, switchModel: false },
        menu: { stop: 0, resume: true, switchModel: true },
      },
      completed: absent,
      failed: absent,
    });
  });
});
