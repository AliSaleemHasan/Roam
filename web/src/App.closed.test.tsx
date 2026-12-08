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

const PROJECT: ProjectRecord = {
  id: "proj_1",
  name: "roam",
  path: "/home/dev/roam",
};

const SESSION: SessionRecord = {
  id: "sess_claude",
  project_id: PROJECT.id,
  agent_id: "claude-code",
  model_id: "claude-sonnet",
  status: "running",
};

const SESSION_ROW = /claude-code · claude-sonnet/;
const SENTENCE = "Open the menu to start or continue a session.";

interface PageChrome {
  readonly primaryNav: boolean;
  readonly sessionsButton: boolean;
  readonly projectsButton: boolean;
  readonly deviceButton: boolean;
  readonly menuButton: boolean;
  readonly skipLink: boolean;
}

const MENU_PAGE: PageChrome = {
  primaryNav: false,
  sessionsButton: false,
  projectsButton: false,
  deviceButton: false,
  menuButton: true,
  skipLink: true,
};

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

function installWorkspaceFetch(): void {
  workspaceLoads = 0;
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
          ],
          providers: [],
          workspace_roots: ["/home/dev"],
        }),
      );
    }
    if (path === "/api/v1/projects") {
      return Promise.resolve(
        jsonResponse({ items: [PROJECT], next_cursor: "" }),
      );
    }
    if (path === "/api/v1/sessions") {
      return Promise.resolve(
        jsonResponse({ items: [SESSION], next_cursor: "" }),
      );
    }
    if (path === `/api/v1/sessions/${SESSION.id}`) {
      return Promise.resolve(
        jsonResponse({
          session: SESSION,
          latest_checkpoint: null,
          pending_permissions: [],
        }),
      );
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

function controlOutsideDialog(
  role: "button" | "textbox",
  name: string | RegExp,
): boolean {
  return screen
    .queryAllByRole(role, { name })
    .some((element) => element.closest("dialog") === null);
}

function pageChrome(): PageChrome {
  return {
    primaryNav: screen.queryByRole("navigation", { name: "Primary" }) !== null,
    sessionsButton: controlOutsideDialog("button", "Sessions"),
    projectsButton: controlOutsideDialog("button", "Projects"),
    deviceButton: controlOutsideDialog("button", "Device"),
    menuButton: screen.queryByRole("button", { name: "Menu" }) !== null,
    skipLink:
      screen.queryByRole("link", { name: "Skip to main content" }) !== null,
  };
}

function sentenceOnPage(): boolean {
  return screen
    .queryAllByText(SENTENCE)
    .some((element) => element.closest("dialog") === null);
}

function promptOutsideSessionsDialog(): boolean {
  return screen
    .queryAllByRole("textbox", { name: "Prompt" })
    .some((element) => {
      const dialog = element.closest("dialog");
      return (
        !(dialog instanceof HTMLDialogElement) ||
        dialog.getAttribute("aria-label") !== "Sessions"
      );
    });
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
  installWorkspaceFetch();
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

it("opens the paired session and keeps the menu chrome", async () => {
  await renderPairedSessions();
  expect(await screen.findByRole("textbox", { name: "Message" })).toBeVisible();

  expect({
    ...pageChrome(),
    sentence: sentenceOnPage(),
    promptOutsideDialog: promptOutsideSessionsDialog(),
    sessionListOnPage: screen.queryByRole("list", { name: "Sessions" }) !== null,
  }).toEqual({
    ...MENU_PAGE,
    sentence: false,
    promptOutsideDialog: false,
    sessionListOnPage: false,
  });
});

it("opens Projects, Device, and a session from the menu", async () => {
  await renderPairedSessions();

  const dialog = await openSessionsMenu();
  expect(within(dialog).getByRole("button", { name: "Projects" })).toBeVisible();
  expect(within(dialog).getByRole("button", { name: "Device" })).toBeVisible();
  expect(
    within(dialog).getByRole("button", { name: SESSION_ROW }),
  ).toBeVisible();
  expect(within(dialog).getByRole("textbox", { name: "Prompt" })).toBeVisible();

  fireEvent.click(within(dialog).getByRole("button", { name: "Projects" }));
  expect(
    await screen.findByRole("heading", { name: "Configured projects" }),
  ).toBeVisible();
  expect(screen.getByRole("list", { name: "Projects" })).toHaveTextContent(
    "roam",
  );
  expect(pageChrome()).toEqual(MENU_PAGE);

  const fromProjects = await openSessionsMenu();
  fireEvent.click(within(fromProjects).getByRole("button", { name: "Device" }));
  expect(
    await screen.findByRole("heading", { level: 1, name: "Device" }),
  ).toBeVisible();
  expect(screen.getByText("dev_1")).toBeVisible();
  expect(pageChrome()).toEqual(MENU_PAGE);

  const fromDevice = await openSessionsMenu();
  fireEvent.click(
    within(fromDevice).getByRole("button", { name: SESSION_ROW }),
  );
  expect(await screen.findByRole("textbox", { name: "Message" })).toBeVisible();
  expect(pageChrome()).toEqual(MENU_PAGE);
});

it("leaves the pair page without a menu or primary nav", async () => {
  window.history.pushState({}, "", "/pair");
  render(<App />);

  expect(
    await screen.findByRole("heading", { name: "Pair this device" }),
  ).toBeVisible();
  expect({
    menuButton: screen.queryByRole("button", { name: "Menu" }) !== null,
    primaryNav: screen.queryByRole("navigation", { name: "Primary" }) !== null,
  }).toEqual({
    menuButton: false,
    primaryNav: false,
  });
});
