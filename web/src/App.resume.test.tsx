import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { App } from "./App";
import type { ProjectRecord, SessionRecord } from "./types/workspace";

const SENTENCE = "Open the menu to start or continue a session.";

const OLDER_PROJECT: ProjectRecord = {
  id: "proj_older",
  name: "archive",
  path: "/home/dev/archive",
};

const NEWER_PROJECT: ProjectRecord = {
  id: "proj_newer",
  name: "roam",
  path: "/home/dev/roam",
};

const ONLY_PROJECT: ProjectRecord = {
  id: "proj_only",
  name: "roam",
  path: "/home/dev/roam",
};

const OLDER_SESSION: SessionRecord = {
  id: "sess_older",
  project_id: OLDER_PROJECT.id,
  agent_id: "codex-cli",
  model_id: "gpt-5",
  status: "running",
  updated_at: 1_700_000_000,
};

const NEWER_SESSION: SessionRecord = {
  id: "sess_newer",
  project_id: NEWER_PROJECT.id,
  agent_id: "claude-code",
  model_id: "claude-sonnet",
  status: "running",
  updated_at: 1_800_000_000,
};

const ONLY_SESSION: SessionRecord = {
  id: "sess_only",
  project_id: ONLY_PROJECT.id,
  agent_id: "claude-code",
  model_id: "claude-sonnet",
  status: "running",
  updated_at: 1_800_000_000,
};

interface WorkspaceFixture {
  readonly projects: readonly ProjectRecord[];
  readonly sessions: readonly SessionRecord[];
}

class FakeWebSocket extends EventTarget {
  static readonly CONNECTING = 0;
  static readonly OPEN = 1;
  static readonly CLOSING = 2;
  static readonly CLOSED = 3;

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

  constructor(url: string | URL) {
    super();
    this.url = String(url);
  }

  send(data: string | ArrayBufferLike | Blob | ArrayBufferView): void {
    void data;
  }

  close(): void {
    this.readyState = FakeWebSocket.CLOSED;
  }
}

function jsonResponse(body: unknown, status = 200): Response {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json" },
  });
}

function requestPath(input: RequestInfo | URL): string {
  const raw =
    typeof input === "string"
      ? input
      : input instanceof URL
        ? input.toString()
        : input.url;
  return new URL(raw, "http://localhost").pathname;
}

let workspaceLoads = 0;

function installWorkspaceFetch(fixture: WorkspaceFixture): void {
  workspaceLoads = 0;
  const sessionsById = new Map(
    fixture.sessions.map((session) => [session.id, session]),
  );
  vi.spyOn(globalThis, "fetch").mockImplementation((input) => {
    const path = requestPath(input);
    if (
      path === "/api/v1/capabilities" ||
      path === "/api/v1/projects" ||
      path === "/api/v1/sessions"
    ) {
      workspaceLoads += 1;
    }
    if (path === "/api/v1/me") {
      return Promise.resolve(
        jsonResponse({
          device_id: "dev_1",
          tailscale_user: "owner@example.com",
          paired_at: "2026-11-27T09:00:00Z",
        }),
      );
    }
    if (path === "/api/v1/capabilities") {
      return Promise.resolve(
        jsonResponse({
          agents: [
            {
              id: "claude-code",
              protocol: "acp",
              supports_audio: false,
              models: ["claude-sonnet"],
            },
            {
              id: "codex-cli",
              protocol: "acp",
              supports_audio: false,
              models: ["gpt-5"],
            },
          ],
          providers: [],
          workspace_roots: ["/home/dev"],
        }),
      );
    }
    if (path === "/api/v1/projects") {
      return Promise.resolve(
        jsonResponse({ items: fixture.projects, next_cursor: "" }),
      );
    }
    if (path === "/api/v1/sessions") {
      return Promise.resolve(
        jsonResponse({ items: fixture.sessions, next_cursor: "" }),
      );
    }
    if (path.startsWith("/api/v1/sessions/")) {
      const id = path.slice("/api/v1/sessions/".length);
      const session = id.includes("/") ? undefined : sessionsById.get(id);
      if (session !== undefined) {
        return Promise.resolve(
          jsonResponse({
            session,
            latest_checkpoint: null,
            pending_permissions: [],
          }),
        );
      }
    }
    return Promise.resolve(
      jsonResponse({ title: "Not Found", status: 404, detail: path }, 404),
    );
  });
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

function outsideDialog(role: "button" | "list", name: string): boolean {
  return screen
    .queryAllByRole(role, { name })
    .some((element) => element.closest("dialog") === null);
}

async function renderPairedSessions(): Promise<void> {
  render(<App />);
  await screen.findByRole("button", { name: "Menu" });
  await waitFor(() => {
    expect(workspaceLoads).toBeGreaterThanOrEqual(3);
  });
  await waitFor(() => {
    expect(screen.queryByText("Loading workspace…")).not.toBeInTheDocument();
  });
}

async function openSessionsMenu(): Promise<HTMLElement> {
  fireEvent.click(screen.getByRole("button", { name: "Menu" }));
  return screen.findByRole("dialog", { name: "Sessions" });
}

let restoreModalDialog: (() => void) | null = null;

beforeEach(() => {
  window.history.pushState({}, "", "/");
  vi.stubGlobal("WebSocket", FakeWebSocket);
  restoreModalDialog = installModalDialog();
});

afterEach(() => {
  cleanup();
  restoreModalDialog?.();
  restoreModalDialog = null;
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
  window.history.pushState({}, "", "/");
});

it("opens the newer session on its project without focusing Message", async () => {
  installWorkspaceFetch({
    projects: [OLDER_PROJECT, NEWER_PROJECT],
    sessions: [OLDER_SESSION, NEWER_SESSION],
  });
  await renderPairedSessions();

  await waitFor(() => {
    expect({
      message: screen.queryByRole("textbox", { name: "Message" }) !== null,
      sentence: screen.queryByText(SENTENCE) !== null,
    }).toEqual({
      message: true,
      sentence: false,
    });
  });

  const message = screen.getByRole("textbox", { name: "Message" });
  expect(message).toBeVisible();
  expect(document.activeElement).not.toBe(message);

  const dialog = await openSessionsMenu();
  expect(
    within(dialog).queryByRole("tablist", { name: "Projects" }),
  ).not.toBeInTheDocument();
  const rows = within(dialog).getAllByRole("button", {
    name: /codex-cli · gpt-5|claude-code · claude-sonnet/,
  });
  expect(rows.map((row) => (row.textContent ?? "").replace(/\s+/g, " ").trim())).toEqual([
    expect.stringContaining("codex-cli · gpt-5"),
    expect.stringContaining("claude-code · claude-sonnet"),
  ]);
  const older = rows[0];
  const newer = rows[1];
  if (older === undefined || newer === undefined) {
    throw new Error("expected both loaded sessions");
  }
  expect(older).toHaveTextContent(OLDER_PROJECT.name);
  expect(newer).toHaveTextContent(NEWER_PROJECT.name);
  expect(newer).toHaveAttribute("aria-current", "true");
  expect(screen.queryByText(SENTENCE)).not.toBeInTheDocument();
});

it("shows the session list and New session when there are no sessions", async () => {
  installWorkspaceFetch({
    projects: [ONLY_PROJECT],
    sessions: [],
  });
  await renderPairedSessions();

  await waitFor(() => {
    expect({
      message: screen.queryByRole("textbox", { name: "Message" }) !== null,
      sentence: screen.queryByText(SENTENCE) !== null,
      newSession: outsideDialog("button", "New session"),
      sessions: outsideDialog("list", "Sessions"),
    }).toEqual({
      message: false,
      sentence: false,
      newSession: true,
      sessions: true,
    });
  });

  const dialog = await openSessionsMenu();
  expect(within(dialog).getByText("No open sessions")).toBeVisible();
  expect(within(dialog).queryAllByRole("textbox")).toHaveLength(0);
  expect(within(dialog).queryAllByRole("combobox")).toHaveLength(0);
  fireEvent.click(within(dialog).getByRole("button", { name: "Close" }));

  const newSession = screen
    .getAllByRole("button", { name: "New session" })
    .find((element) => element.closest("dialog") === null);
  if (newSession === undefined) {
    throw new Error("New session is not outside the Sessions dialog");
  }
  fireEvent.click(newSession);
  expect(await screen.findByRole("combobox", { name: "Project" })).toBeVisible();
});

it("keeps the open conversation when the menu closes", async () => {
  installWorkspaceFetch({
    projects: [ONLY_PROJECT],
    sessions: [ONLY_SESSION],
  });
  await renderPairedSessions();

  const dialog = await openSessionsMenu();
  expect(within(dialog).getByRole("heading", { level: 1, name: "Welcome" })).toBeVisible();
  expect(within(dialog).queryByRole("button", { name: "Sessions" })).not.toBeInTheDocument();
  expect(within(dialog).queryByRole("button", { name: "Projects" })).not.toBeInTheDocument();
  fireEvent.click(within(dialog).getByRole("button", { name: "Close" }));

  expect(screen.queryByRole("dialog", { name: "Sessions" })).not.toBeInTheDocument();
  expect(screen.getByRole("textbox", { name: "Message" })).toBeVisible();
  expect(screen.queryByText(SENTENCE)).not.toBeInTheDocument();
});
