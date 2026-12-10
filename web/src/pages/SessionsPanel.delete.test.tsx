import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { PairResponse } from "../types/device";
import type { ProjectRecord, SessionRecord } from "../types/workspace";
import { HomePage } from "./HomePage";

const DEVICE: PairResponse = {
  device_id: "dev_1",
  tailscale_user: "owner@example.com",
};

const PROJECT: ProjectRecord = {
  id: "proj_1",
  name: "roam",
  path: "/home/dev/roam",
};

const CLAUDE: SessionRecord = {
  id: "sess_claude",
  project_id: PROJECT.id,
  agent_id: "claude-code",
  model_id: "claude-sonnet",
  status: "running",
};

const CODEX: SessionRecord = {
  id: "sess_codex",
  project_id: PROJECT.id,
  agent_id: "codex-cli",
  model_id: "gpt-5",
  status: "running",
};

const OPEN_SESSION = /claude-code · claude-sonnet/;
const OTHER_SESSION = /codex-cli · gpt-5/;
const DELETE_FAILURE = "Could not delete this session.";

interface FetchCall {
  readonly pathname: string;
  readonly method: string;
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

function problemResponse(detail: string, status = 500): Response {
  return new Response(
    JSON.stringify({
      type: "about:blank",
      title: status === 404 ? "Not Found" : "Internal Server Error",
      status,
      detail,
      code: status === 404 ? "HTTP_404" : "INTERNAL_ERROR",
      request_id: "req_delete",
    }),
    {
      status,
      headers: { "Content-Type": "application/problem+json" },
    },
  );
}

function fetchCall(input: RequestInfo | URL, init?: RequestInit): FetchCall {
  const raw =
    typeof input === "string"
      ? input
      : input instanceof URL
        ? input.toString()
        : input.url;
  const method = (
    init?.method ??
    (typeof Request !== "undefined" && input instanceof Request ? input.method : "GET")
  ).toUpperCase();
  return {
    pathname: new URL(raw, "http://localhost").pathname,
    method,
  };
}

function sessionIdFrom(pathname: string): string | null {
  const prefix = "/api/v1/sessions/";
  if (!pathname.startsWith(prefix)) {
    return null;
  }
  const id = pathname.slice(prefix.length);
  if (id.length === 0 || id.includes("/")) {
    return null;
  }
  return decodeURIComponent(id);
}

function detailFor(session: SessionRecord): unknown {
  return {
    session,
    latest_checkpoint: null,
    pending_permissions: [],
  };
}

// jsdom has no HTMLDialogElement.showModal. This supplies the modal contract:
// showModal opens the dialog, and Escape cancels the topmost modal.
function installModalDialog(): () => void {
  const proto = HTMLDialogElement.prototype;
  const previousShowModal = proto.showModal;
  const previousClose = proto.close;
  const openedByModal = new WeakMap<HTMLDialogElement, HTMLElement | null>();

  proto.showModal = function showModal(this: HTMLDialogElement): void {
    const opener = document.activeElement instanceof HTMLElement ? document.activeElement : null;
    openedByModal.set(this, opener);
    this.open = true;
  };

  proto.close = function close(this: HTMLDialogElement): void {
    const tracked = openedByModal.has(this);
    const opener = openedByModal.get(this) ?? null;
    openedByModal.delete(this);
    this.open = false;
    if (!tracked) {
      return;
    }
    this.dispatchEvent(new Event("close"));
    opener?.focus();
  };

  function onKeyDown(event: KeyboardEvent): void {
    if (event.key !== "Escape") {
      return;
    }
    const dialogs = document.querySelectorAll("dialog[open]");
    for (let index = dialogs.length - 1; index >= 0; index -= 1) {
      const candidate = dialogs.item(index);
      if (!(candidate instanceof HTMLDialogElement) || !openedByModal.has(candidate)) {
        continue;
      }
      const cancel = new Event("cancel", { cancelable: true });
      if (!candidate.dispatchEvent(cancel)) {
        return;
      }
      candidate.close();
      return;
    }
  }

  document.addEventListener("keydown", onKeyDown);
  return () => {
    document.removeEventListener("keydown", onKeyDown);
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

function sessionRow(scope: HTMLElement, name: RegExp): HTMLElement {
  const list = within(scope).getByRole("list", { name: "Sessions" });
  const row = within(list)
    .getAllByRole("listitem")
    .find((item) => within(item).queryByRole("button", { name }) !== null);
  expect(row, "session row").toBeTruthy();
  if (row === undefined) {
    throw new Error("session row");
  }
  return row;
}

function confirmDialog(): HTMLElement | undefined {
  const matches = screen.queryAllByRole("dialog").filter((dialog) =>
    dialog.getAttribute("aria-label") !== "Sessions" &&
    /project folder/i.test(dialog.textContent ?? ""),
  );
  return matches.length === 0 ? undefined : matches[matches.length - 1];
}

function requireConfirm(): HTMLElement {
  const match = confirmDialog();
  expect(match, "dialog containing project folder").toBeTruthy();
  if (match === undefined) {
    throw new Error("dialog containing project folder");
  }
  expect(match.tagName).toBe("DIALOG");
  return match;
}

function deleteCalls(calls: readonly FetchCall[]): readonly FetchCall[] {
  return calls.filter((call) => call.method === "DELETE");
}

describe("SessionsPanel delete session", () => {
  const calls: FetchCall[] = [];
  const removed = new Set<string>();
  let deleteResult: "ok" | "fail" = "ok";
  let restoreModalDialog: (() => void) | null = null;

  beforeEach(() => {
    calls.length = 0;
    removed.clear();
    deleteResult = "ok";
    vi.stubGlobal("WebSocket", FakeWebSocket);
    restoreModalDialog = installModalDialog();
    vi.spyOn(globalThis, "fetch").mockImplementation((input, init) => {
      const call = fetchCall(input, init);
      calls.push(call);
      if (call.method === "GET" && call.pathname === "/api/v1/capabilities") {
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
      if (call.method === "GET" && call.pathname === "/api/v1/projects") {
        return Promise.resolve(jsonResponse({ items: [PROJECT], next_cursor: "" }));
      }
      if (call.method === "GET" && call.pathname === "/api/v1/sessions") {
        const items = [CLAUDE, CODEX].filter((session) => !removed.has(session.id));
        return Promise.resolve(jsonResponse({ items, next_cursor: "" }));
      }
      const sessionId = sessionIdFrom(call.pathname);
      if (sessionId !== null && call.method === "GET") {
        const session = [CLAUDE, CODEX].find((item) => item.id === sessionId);
        if (session === undefined || removed.has(sessionId)) {
          return Promise.resolve(problemResponse("Session not found.", 404));
        }
        return Promise.resolve(jsonResponse(detailFor(session)));
      }
      if (sessionId !== null && call.method === "DELETE") {
        if (deleteResult === "fail") {
          return Promise.resolve(problemResponse(DELETE_FAILURE));
        }
        removed.add(sessionId);
        return Promise.resolve(new Response(null, { status: 204 }));
      }
      return Promise.resolve(problemResponse(call.pathname, 404));
    });
  });

  afterEach(() => {
    cleanup();
    restoreModalDialog?.();
    restoreModalDialog = null;
    vi.unstubAllGlobals();
    vi.restoreAllMocks();
  });

  async function openCatalog(): Promise<HTMLElement> {
    await screen.findByRole("textbox", { name: "Message" });
    fireEvent.click(await screen.findByRole("button", { name: "Menu" }));
    const dialog = await screen.findByRole("dialog", { name: "Sessions" });
    await within(dialog).findByRole("button", { name: OPEN_SESSION });
    expect({
      heading: within(dialog).getByRole("heading", { level: 1 }).textContent,
      projectField: within(dialog).queryByRole("combobox", { name: "Project" }) !== null,
      projectTabs: within(dialog).queryByRole("tablist", { name: "Projects" }) !== null,
      projectTab: within(dialog).queryByRole("tab", { name: PROJECT.name }) !== null,
    }).toEqual({
      heading: "Welcome",
      projectField: false,
      projectTabs: false,
      projectTab: false,
    });
    return dialog;
  }

  async function openSessionMenu(): Promise<HTMLElement> {
    render(<HomePage section="sessions" device={DEVICE} />);
    const catalog = await openCatalog();
    fireEvent.click(await within(catalog).findByRole("button", { name: OPEN_SESSION }));
    fireEvent.click(screen.getByRole("button", { name: "Menu" }));
    return screen.getByRole("dialog", { name: "Sessions" });
  }

  function openDeleteConfirm(menu: HTMLElement): HTMLElement {
    const row = sessionRow(menu, OPEN_SESSION);
    fireEvent.click(within(row).getByRole("button", { name: "Delete session" }));
    return requireConfirm();
  }

  it("shows Delete session on the open session row and a confirm that names the project folder", async () => {
    const menu = await openSessionMenu();
    const row = sessionRow(menu, OPEN_SESSION);
    expect(within(row).getByRole("button", { name: "Delete session" })).toBeVisible();

    fireEvent.click(within(row).getByRole("button", { name: "Delete session" }));
    const confirm = requireConfirm();
    expect(confirm).toHaveTextContent(/project folder/i);
    expect(within(confirm).getByRole("button", { name: "Delete session" })).toBeVisible();
    expect(within(confirm).getByRole("button", { name: "Cancel" })).toBeVisible();
    expect(deleteCalls(calls)).toHaveLength(0);
  });

  it("sends DELETE for the open session and drops that row and the conversation while keeping the project row", async () => {
    const view = render(<HomePage section="sessions" device={DEVICE} />);
    const catalog = await openCatalog();
    fireEvent.click(await within(catalog).findByRole("button", { name: OPEN_SESSION }));
    fireEvent.click(screen.getByRole("button", { name: "Menu" }));
    const menu = screen.getByRole("dialog", { name: "Sessions" });
    const confirm = openDeleteConfirm(menu);

    fireEvent.click(within(confirm).getByRole("button", { name: "Delete session" }));

    await waitFor(() => {
      expect(deleteCalls(calls).map((call) => call.pathname)).toEqual([
        `/api/v1/sessions/${CLAUDE.id}`,
      ]);
    });
    await waitFor(() => {
      expect(screen.queryByRole("list", { name: "Session stream" })).not.toBeInTheDocument();
    });
    expect(screen.queryByRole("heading", { level: 2, name: "claude-code · claude-sonnet" })).not.toBeInTheDocument();
    expect(screen.getByRole("heading", { level: 1, name: "Sessions" })).toBeVisible();
    fireEvent.click(screen.getByRole("button", { name: "Menu" }));
    const after = screen.getByRole("dialog", { name: "Sessions" });
    await waitFor(() => {
      expect(within(after).queryByRole("button", { name: OPEN_SESSION })).not.toBeInTheDocument();
    });
    expect(within(after).getByRole("button", { name: OTHER_SESSION })).toBeVisible();
    expect(within(after).queryByRole("tab", { name: PROJECT.name })).not.toBeInTheDocument();
    expect(within(after).queryByRole("tablist", { name: "Projects" })).not.toBeInTheDocument();
    expect(within(after).getByRole("heading", { level: 1, name: "Welcome" })).toBeVisible();
    fireEvent.click(within(after).getByRole("button", { name: "Close" }));

    view.rerender(<HomePage section="projects" device={DEVICE} />);
    const projectList = screen.getByRole("list", { name: "Projects" });
    const projectRow = within(projectList).getByRole("listitem");
    expect(projectRow).toHaveTextContent(PROJECT.name);
    expect(projectRow).toHaveTextContent(PROJECT.path);
    expect(screen.queryByRole("button", { name: "Delete session" })).not.toBeInTheDocument();
    expect(deleteCalls(calls).map((call) => call.pathname)).toEqual([
      `/api/v1/sessions/${CLAUDE.id}`,
    ]);
  });

  it("leaves the session row in place when Delete is cancelled or dismissed with Escape", async () => {
    const menu = await openSessionMenu();
    const confirm = openDeleteConfirm(menu);

    fireEvent.click(within(confirm).getByRole("button", { name: "Cancel" }));
    await waitFor(() => {
      expect(confirmDialog()).toBeUndefined();
    });
    expect(deleteCalls(calls)).toHaveLength(0);
    expect(screen.getByRole("dialog", { name: "Sessions" })).toBeVisible();
    expect(
      within(sessionRow(screen.getByRole("dialog", { name: "Sessions" }), OPEN_SESSION)).getByRole(
        "button",
        { name: OPEN_SESSION },
      ),
    ).toBeVisible();
    expect(screen.getByRole("textbox", { name: "Message" })).toBeVisible();
    expect(
      screen.queryByRole("heading", { level: 2, name: "claude-code · claude-sonnet" }),
    ).not.toBeInTheDocument();

    const again = openDeleteConfirm(screen.getByRole("dialog", { name: "Sessions" }));
    fireEvent.keyDown(again, { key: "Escape" });
    await waitFor(() => {
      expect(confirmDialog()).toBeUndefined();
    });
    expect(deleteCalls(calls)).toHaveLength(0);
    expect(screen.getByRole("dialog", { name: "Sessions" })).toBeVisible();
    expect(
      within(sessionRow(screen.getByRole("dialog", { name: "Sessions" }), OPEN_SESSION)).getByRole(
        "button",
        { name: OPEN_SESSION },
      ),
    ).toBeVisible();
    expect(screen.getByRole("list", { name: "Session stream" })).toBeVisible();
  });

  it("shows one short alert when DELETE fails and leaves the session open", async () => {
    deleteResult = "fail";
    const menu = await openSessionMenu();
    const confirm = openDeleteConfirm(menu);

    fireEvent.click(within(confirm).getByRole("button", { name: "Delete session" }));

    await waitFor(() => {
      expect(screen.getByRole("alert")).toHaveTextContent(/^Could not delete this session\.$/);
    });
    expect(screen.getAllByRole("alert")).toHaveLength(1);
    expect(deleteCalls(calls).map((call) => call.pathname)).toEqual([
      `/api/v1/sessions/${CLAUDE.id}`,
    ]);
    expect(screen.getByRole("textbox", { name: "Message" })).toBeVisible();
    expect(
      screen.queryByRole("heading", { level: 2, name: "claude-code · claude-sonnet" }),
    ).not.toBeInTheDocument();
    expect(screen.queryByRole("heading", { level: 1, name: "Sessions" })).not.toBeInTheDocument();
    expect(screen.getByRole("list", { name: "Session stream" })).toBeVisible();

    const sessionsButton = screen.getByRole("button", { name: "Menu" });
    if (sessionsButton.getAttribute("aria-expanded") !== "true") {
      fireEvent.click(sessionsButton);
    }
    const reopened = screen.getByRole("dialog", { name: "Sessions" });
    expect(
      within(sessionRow(reopened, OPEN_SESSION)).getByRole("button", { name: OPEN_SESSION }),
    ).toBeVisible();
    expect(within(reopened).queryByRole("tab", { name: PROJECT.name })).not.toBeInTheDocument();
    expect(within(reopened).queryByRole("combobox", { name: "Project" })).not.toBeInTheDocument();
    expect(within(reopened).getByRole("heading", { level: 1, name: "Welcome" })).toBeVisible();
  });
});
