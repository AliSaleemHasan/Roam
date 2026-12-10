import {
  cleanup,
  fireEvent,
  render,
  screen,
  within,
} from "@testing-library/react";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { App } from "../App";
import type { ProjectRecord, SessionRecord } from "../types/workspace";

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

const ARCHIVE: ProjectRecord = {
  id: "proj_archive",
  name: "archive",
  path: "/home/dev/archive",
};

const ROAM: ProjectRecord = {
  id: "proj_roam",
  name: "roam",
  path: "/home/dev/roam",
};

const OLDER: SessionRecord = {
  id: "sess_older",
  project_id: ARCHIVE.id,
  agent_id: "codex-cli",
  model_id: "gpt-5",
  status: "waiting_permission",
  updated_at: 1_700_000_000,
};

const NEWER: SessionRecord = {
  id: "sess_newer",
  project_id: ROAM.id,
  agent_id: "claude-code",
  model_id: "claude-sonnet",
  status: "running",
  updated_at: 1_800_000_000,
};

interface WorkspaceFixture {
  readonly projects: readonly ProjectRecord[];
  readonly sessions: readonly SessionRecord[];
}

const ONE_SESSION: WorkspaceFixture = {
  projects: [PROJECT],
  sessions: [SESSION],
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

function installWorkspaceFetch(fixture: WorkspaceFixture): void {
  const sessionsById = new Map(
    fixture.sessions.map((session) => [session.id, session]),
  );
  vi.spyOn(globalThis, "fetch").mockImplementation((input) => {
    const path = requestPath(input);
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

function rowText(row: HTMLElement): string {
  return (row.textContent ?? "").replace(/\s+/g, " ").trim();
}

async function openSessionsMenu(): Promise<HTMLElement> {
  await screen.findByRole("textbox", { name: "Message" });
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

it("names the open menu Welcome and offers the three footer keys", async () => {
  installWorkspaceFetch(ONE_SESSION);
  render(<App />);

  const dialog = await openSessionsMenu();
  expect({
    label: dialog.getAttribute("aria-label"),
    heading: within(dialog).getByRole("heading", { level: 1 }).textContent,
    create:
      within(dialog).queryByRole("button", { name: "Create or update session" }) !==
      null,
    project:
      within(dialog).queryByRole("button", { name: "Create project" }) !== null,
    device: within(dialog).queryByRole("button", { name: "Device" }) !== null,
    settings: within(dialog).queryByRole("button", { name: "Settings" }) !== null,
    sessions: within(dialog).queryByRole("button", { name: "Sessions" }) !== null,
    projects: within(dialog).queryByRole("button", { name: "Projects" }) !== null,
  }).toEqual({
    label: "Sessions",
    heading: "Welcome",
    create: true,
    project: true,
    device: true,
    settings: false,
    sessions: false,
    projects: false,
  });

  fireEvent.click(within(dialog).getByRole("button", { name: "Close" }));
  expect(screen.queryByRole("dialog", { name: "Sessions" })).not.toBeInTheDocument();
});

it("lists loaded sessions in order and opens the clicked row", async () => {
  installWorkspaceFetch({
    projects: [ARCHIVE, ROAM],
    sessions: [OLDER, NEWER],
  });
  render(<App />);

  const dialog = await openSessionsMenu();
  const rows = within(dialog).getAllByRole("button", {
    name: /codex-cli · gpt-5|claude-code · claude-sonnet/,
  });
  expect(rows.map(rowText)).toEqual([
    expect.stringContaining("codex-cli · gpt-5"),
    expect.stringContaining("claude-code · claude-sonnet"),
  ]);
  const older = rows[0];
  const newer = rows[1];
  if (older === undefined || newer === undefined) {
    throw new Error("expected both loaded sessions");
  }
  expect(older).toHaveTextContent("Waiting for you");
  expect(older).toHaveTextContent("archive");
  expect(newer).toHaveTextContent("Thinking");
  expect(newer).toHaveTextContent("roam");

  fireEvent.click(older);
  expect(screen.queryByRole("dialog", { name: "Sessions" })).not.toBeInTheDocument();
  expect(await screen.findByRole("textbox", { name: "Message" })).toBeVisible();

  fireEvent.click(screen.getByRole("button", { name: "Menu" }));
  const reopened = await screen.findByRole("dialog", { name: "Sessions" });
  expect(
    within(reopened).getByRole("button", { name: /codex-cli · gpt-5/ }),
  ).toHaveAttribute("aria-current", "true");
});

it("keeps fields, the project switcher, and Connect / Scan out of the menu", async () => {
  installWorkspaceFetch(ONE_SESSION);
  render(<App />);

  const dialog = await openSessionsMenu();
  expect({
    textbox: within(dialog).queryAllByRole("textbox").length > 0,
    combobox: within(dialog).queryAllByRole("combobox").length > 0,
    projectSwitcher:
      within(dialog).queryByRole("tablist", { name: "Projects" }) !== null,
    connect:
      within(dialog).queryByRole("button", { name: "Connect / Scan" }) !== null,
    start: within(dialog).queryByRole("button", { name: "Start session" }) !== null,
    switchModel:
      within(dialog).queryByRole("button", { name: "Switch Model" }) !== null,
  }).toEqual({
    textbox: false,
    combobox: false,
    projectSwitcher: false,
    connect: false,
    start: false,
    switchModel: false,
  });
});
