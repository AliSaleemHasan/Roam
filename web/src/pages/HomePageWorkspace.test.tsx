import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { PairResponse } from "../types/device";
import type {
  CapabilitiesResponse,
  CapabilityAgent,
  ProjectRecord,
  SessionRecord,
} from "../types/workspace";
import { HomePage } from "./HomePage";

const DEVICE: PairResponse = {
  device_id: "dev_1",
  tailscale_user: "owner@example.com",
};

const CAPABILITIES: CapabilitiesResponse = {
  agents: [
    {
      id: "claude-code",
      protocol: "acp",
      supports_audio: false,
      models: ["claude-sonnet-4-5"],
    } as CapabilityAgent,
  ],
  providers: [
    {
      id: "anthropic",
      models: ["claude-sonnet-4-5"],
    },
  ],
  workspace_roots: ["/home/dev/code"],
};

function jsonResponse(body: unknown, status = 200): Response {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json" },
  });
}

function readRequestUrl(input: RequestInfo | URL): string {
  if (typeof input === "string") {
    return input;
  }
  if (input instanceof URL) {
    return input.toString();
  }
  return input.url;
}

function parseJsonBody(init?: RequestInit): Record<string, unknown> {
  if (typeof init?.body !== "string") {
    throw new Error("Expected JSON string request body");
  }
  const parsed: unknown = JSON.parse(init.body);
  if (typeof parsed !== "object" || parsed === null || Array.isArray(parsed)) {
    throw new Error("Expected JSON object request body");
  }
  return parsed as Record<string, unknown>;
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
  closeCount = 0;
  readonly url: string;
  onopen: ((event: Event) => void) | null = null;
  onmessage: ((event: MessageEvent) => void) | null = null;
  onclose: ((event: CloseEvent) => void) | null = null;
  onerror: ((event: Event) => void) | null = null;

  constructor(url: string | URL) {
    super();
    this.url = String(url);
    FakeWebSocket.sockets.push(this);
  }

  send(_data: string | ArrayBufferLike | Blob | ArrayBufferView): void {
    // No-op in test stub.
  }

  open(): void {
    if (this.readyState !== FakeWebSocket.CONNECTING) {
      return;
    }
    this.readyState = FakeWebSocket.OPEN;
    const event = new Event("open");
    this.dispatchEvent(event);
    this.onopen?.(event);
  }

  close(code = 1000, reason = ""): void {
    if (this.readyState === FakeWebSocket.CLOSED) {
      return;
    }
    this.closeCount += 1;
    this.readyState = FakeWebSocket.CLOSED;
    const event = new CloseEvent("close", {
      code,
      reason,
      wasClean: code === 1000,
    });
    this.dispatchEvent(event);
    this.onclose?.(event);
  }
}

interface WorkspaceApiStubOptions {
  readonly initialProjects?: readonly ProjectRecord[];
  readonly initialSessions?: readonly SessionRecord[];
}

interface RecordedCalls {
  readonly createProjectBodies: Record<string, unknown>[];
  readonly createSessionBodies: Record<string, unknown>[];
  readonly stoppedSessionIds: string[];
}

function stubWorkspaceApi(options: WorkspaceApiStubOptions = {}): RecordedCalls {
  const projects: ProjectRecord[] = [...(options.initialProjects ?? [])];
  const sessions: SessionRecord[] = [...(options.initialSessions ?? [])];
  const recorded: RecordedCalls = {
    createProjectBodies: [],
    createSessionBodies: [],
    stoppedSessionIds: [],
  };

  vi.spyOn(globalThis, "fetch").mockImplementation(async (input, init) => {
    const rawUrl = readRequestUrl(input);
    const url = new URL(rawUrl, "http://localhost");
    const method = (init?.method ?? "GET").toUpperCase();

    if (method === "GET" && url.pathname === "/api/v1/capabilities") {
      return jsonResponse(CAPABILITIES);
    }

    if (method === "GET" && url.pathname === "/api/v1/projects") {
      return jsonResponse({ items: projects, next_cursor: "" });
    }

    if (method === "POST" && url.pathname === "/api/v1/projects") {
      const body = parseJsonBody(init);
      recorded.createProjectBodies.push(body);
      const created: ProjectRecord = {
        id: `proj_${projects.length + 1}`,
        name: String(body["name"] ?? ""),
        path: String(body["path"] ?? ""),
        vcs_type: body["init_git"] === true ? "git" : undefined,
      };
      projects.push(created);
      return jsonResponse({ project: created }, 201);
    }

    if (method === "GET" && url.pathname === "/api/v1/sessions") {
      const projectId = url.searchParams.get("project_id");
      const items =
        projectId !== null && projectId.length > 0
          ? sessions.filter((session) => session.project_id === projectId)
          : sessions;
      return jsonResponse({ items, next_cursor: "" });
    }

    if (method === "POST" && url.pathname === "/api/v1/sessions") {
      const body = parseJsonBody(init);
      recorded.createSessionBodies.push(body);
      const created: SessionRecord = {
        id: `sess_${sessions.length + 1}`,
        project_id: String(body["project_id"] ?? ""),
        agent_id: String(body["agent_id"] ?? ""),
        model_id: String(body["model_id"] ?? ""),
        status: "running",
      };
      sessions.push(created);
      return jsonResponse({ session: created }, 201);
    }

    const stopMatch = /^\/api\/v1\/sessions\/([^/]+)\/stop$/.exec(url.pathname);
    if (method === "POST" && stopMatch !== null) {
      const sessionId = stopMatch[1] ?? "";
      recorded.stoppedSessionIds.push(sessionId);
      const existingIndex = sessions.findIndex(
        (session) => session.id === sessionId,
      );
      if (existingIndex >= 0) {
        const existing = sessions[existingIndex];
        if (existing !== undefined) {
          sessions[existingIndex] = { ...existing, status: "paused_resumable" };
        }
      }
      return jsonResponse({
        session_id: sessionId,
        status: "paused_resumable",
        checkpoint_id: "chk_1",
      });
    }

    throw new Error(`Unexpected fetch request: ${method} ${url.pathname}`);
  });

  return recorded;
}

function outsideDialog(
  role: "button" | "combobox" | "textbox",
  name: string | RegExp,
): HTMLElement {
  const found = screen
    .getAllByRole(role, { name })
    .find((element) => element.closest("dialog") === null);
  if (found === undefined) {
    throw new Error(`${String(name)} is not outside the Sessions dialog`);
  }
  return found;
}

async function startSessionViaForm(): Promise<void> {
  const newSession = await screen.findByRole("button", { name: "New session" });
  expect(newSession.closest("dialog")).toBeNull();

  fireEvent.click(screen.getByRole("button", { name: "Menu" }));
  const dialog = await screen.findByRole("dialog", { name: "Sessions" });
  expect({
    prompt: within(dialog).queryByRole("textbox", { name: /prompt/i }) !== null,
    project: within(dialog).queryByRole("combobox", { name: /project/i }) !== null,
    agent: within(dialog).queryByRole("combobox", { name: /agent|provider/i }) !== null,
    model: within(dialog).queryByRole("combobox", { name: /model/i }) !== null,
    heading: within(dialog).getByRole("heading", { level: 1 }).textContent,
  }).toEqual({
    prompt: false,
    project: false,
    agent: false,
    model: false,
    heading: "Welcome",
  });
  fireEvent.click(within(dialog).getByRole("button", { name: "Close" }));

  fireEvent.click(outsideDialog("button", "New session"));

  const projectControl = await screen.findByRole("combobox", { name: "Project" });
  expect(projectControl.closest("dialog")).toBeNull();
  fireEvent.change(projectControl, { target: { value: "proj_1" } });

  fireEvent.change(outsideDialog("combobox", /agent|provider/i), {
    target: { value: "claude-code" },
  });
  fireEvent.change(outsideDialog("combobox", /model/i), {
    target: { value: "claude-sonnet-4-5" },
  });
  fireEvent.change(outsideDialog("textbox", /prompt/i), {
    target: { value: "Summarize the repo" },
  });
  fireEvent.click(outsideDialog("button", /^Start session$/i));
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

describe("HomePage workspace", () => {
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

  it("shows workspace_roots on the Projects tab and creates a project via POST /api/v1/projects", async () => {
    const recorded = stubWorkspaceApi({ initialProjects: [] });

    render(<HomePage section="projects" device={DEVICE} />);

    expect(await screen.findByText(/\/home\/dev\/code/)).toBeInTheDocument();

    fireEvent.change(screen.getByLabelText(/name/i), {
      target: { value: "roam-demo" },
    });
    fireEvent.change(screen.getByLabelText(/path/i), {
      target: { value: "/home/dev/code/roam-demo" },
    });

    const initGitCheckbox = screen.getByLabelText<HTMLInputElement>(/git/i);
    if (!initGitCheckbox.checked) {
      fireEvent.click(initGitCheckbox);
    }

    fireEvent.click(
      screen.getByRole("button", { name: /create|add|save|new project/i }),
    );

    await waitFor(() => {
      expect(recorded.createProjectBodies).toHaveLength(1);
    });
    expect(recorded.createProjectBodies[0]).toMatchObject({
      name: "roam-demo",
      path: "/home/dev/code/roam-demo",
      init_git: true,
    });

    expect(await screen.findByText("roam-demo")).toBeInTheDocument();
  });

  it("starts a session on the Sessions tab, connects its WebSocket stream, renders VoiceInputBar, and stops the session", async () => {
    const recorded = stubWorkspaceApi({
      initialProjects: [
        {
          id: "proj_1",
          name: "roam-demo",
          path: "/home/dev/code/roam-demo",
        },
      ],
      initialSessions: [],
    });

    render(<HomePage section="sessions" device={DEVICE} />);

    await startSessionViaForm();

    await waitFor(() => {
      expect(recorded.createSessionBodies).toHaveLength(1);
    });
    expect(recorded.createSessionBodies[0]).toMatchObject({
      project_id: "proj_1",
      agent_id: "claude-code",
      model_id: "claude-sonnet-4-5",
      initial_prompt: "Summarize the repo",
    });

    await waitFor(() => {
      expect(FakeWebSocket.sockets).toHaveLength(1);
    });
    const socket = FakeWebSocket.sockets[0];
    expect(socket).toBeDefined();
    const wsUrl = new URL(socket!.url);
    expect(wsUrl.pathname).toBe("/ws");
    expect(wsUrl.searchParams.get("session_id")).toBe("sess_1");

    expect(
      await screen.findByRole("list", { name: /session stream/i }),
    ).toBeInTheDocument();
    expect(screen.getByRole("button", { name: /^send$/i })).toBeInTheDocument();

    const stopButton = screen.getByRole("button", { name: /^stop$/i });
    const sessionsDialog = screen.queryByRole("dialog", { name: "Sessions" });
    if (sessionsDialog) {
      expect(sessionsDialog).not.toContainElement(stopButton);
    }
    fireEvent.click(stopButton);

    await waitFor(() => {
      expect(recorded.stoppedSessionIds).toEqual(["sess_1"]);
    });
  });

  it("closes the active session WebSocket when HomePage unmounts", async () => {
    stubWorkspaceApi({
      initialProjects: [
        {
          id: "proj_1",
          name: "roam-demo",
          path: "/home/dev/code/roam-demo",
        },
      ],
      initialSessions: [],
    });

    const { unmount } = render(<HomePage section="sessions" device={DEVICE} />);

    await startSessionViaForm();

    await waitFor(() => {
      expect(FakeWebSocket.sockets).toHaveLength(1);
    });
    const socket = FakeWebSocket.sockets[0];
    expect(socket).toBeDefined();
    socket!.open();
    expect(socket!.readyState).toBe(FakeWebSocket.OPEN);

    unmount();

    expect(socket!.readyState).toBe(FakeWebSocket.CLOSED);
    expect(socket!.closeCount).toBe(1);
  });
});
