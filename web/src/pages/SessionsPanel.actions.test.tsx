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

const AGENT_ID = "claude-code";
const MODEL_ID = "claude-sonnet";
const HEADING = `${AGENT_ID} · ${MODEL_ID}`;
const SESSION_BUTTON = /claude-code · claude-sonnet/;
const PAUSED_SUMMARY = "Paused before switching models.";

const GIT_PROJECT: ProjectRecord = {
  id: "proj_actions_git",
  name: "roam",
  path: "/home/dev/roam",
  vcs_type: "git",
};

const PLAIN_PROJECT: ProjectRecord = {
  id: "proj_actions_plain",
  name: "notes",
  path: "/home/dev/notes",
  vcs_type: "none",
};

const RUNNING: SessionRecord = {
  id: "sess_actions_run",
  project_id: GIT_PROJECT.id,
  agent_id: AGENT_ID,
  model_id: MODEL_ID,
  status: "running",
};

const PAUSED: SessionRecord = {
  id: "sess_actions_pause",
  project_id: GIT_PROJECT.id,
  agent_id: AGENT_ID,
  model_id: MODEL_ID,
  status: "paused_resumable",
};

const PLAIN_SESSION: SessionRecord = {
  id: "sess_actions_plain",
  project_id: PLAIN_PROJECT.id,
  agent_id: AGENT_ID,
  model_id: MODEL_ID,
  status: "running",
};

const GIT_SESSION: SessionRecord = {
  id: "sess_actions_gitlist",
  project_id: GIT_PROJECT.id,
  agent_id: AGENT_ID,
  model_id: MODEL_ID,
  status: "running",
};

const CAPABILITIES = {
  agents: [
    {
      id: AGENT_ID,
      protocol: "acp",
      supports_audio: false,
      models: [MODEL_ID, "claude-opus"],
    },
  ],
  providers: [],
  workspace_roots: ["/home/dev"],
};

type ActionName = "Diff" | "Stop" | "Resume" | "Switch Model";

interface ActionPlace {
  readonly diff: boolean;
  readonly stop: boolean;
  readonly resume: boolean;
  readonly switchModel: boolean;
}

interface WorkspaceFixture {
  readonly projects: readonly ProjectRecord[];
  readonly sessions: readonly SessionRecord[];
  readonly summaryFor: (session: SessionRecord) => string | null;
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

function detailBody(session: SessionRecord, summary: string | null): unknown {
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
    pending_permissions: [],
  };
}

function installWorkspaceFetch(fixture: WorkspaceFixture): void {
  vi.spyOn(globalThis, "fetch").mockImplementation((input: RequestInfo | URL) => {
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
      return Promise.resolve(jsonResponse(CAPABILITIES));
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
    const session = fixture.sessions.find(
      (item) => path === `/api/v1/sessions/${item.id}`,
    );
    if (session !== undefined) {
      return Promise.resolve(
        jsonResponse(detailBody(session, fixture.summaryFor(session))),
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

function sessionsDialog(node: HTMLElement): HTMLElement | null {
  const dialog = node.closest("dialog");
  if (
    dialog instanceof HTMLDialogElement &&
    dialog.getAttribute("aria-label") === "Sessions"
  ) {
    return dialog;
  }
  return null;
}

function visibleText(element: HTMLElement): string {
  const parts: string[] = [];
  const walker = document.createTreeWalker(element, NodeFilter.SHOW_TEXT);
  let current = walker.nextNode();
  while (current !== null) {
    const hidden = current.parentElement?.closest("[aria-hidden='true']");
    if (hidden === null || hidden === undefined) {
      parts.push(current.textContent ?? "");
    }
    current = walker.nextNode();
  }
  return parts.join("").replace(/\s+/g, " ").trim();
}

function escapeRegExp(value: string): string {
  return value.replace(/[.*+?^${}()|[\]\\]/g, "\\$&");
}

function onPage(role: "button" | "heading" | "textbox", name: string): boolean {
  return screen
    .queryAllByRole(role, { name })
    .some((element) => sessionsDialog(element) === null);
}

function inMenu(dialog: HTMLElement, name: ActionName): boolean {
  return within(dialog).queryByRole("button", { name }) !== null;
}

function placeFrom(present: (name: ActionName) => boolean): ActionPlace {
  return {
    diff: present("Diff"),
    stop: present("Stop"),
    resume: present("Resume"),
    switchModel: present("Switch Model"),
  };
}

function pageActions(): ActionPlace {
  return placeFrom((name) => onPage("button", name));
}

function menuActions(dialog: HTMLElement): ActionPlace {
  return placeFrom((name) => inMenu(dialog, name));
}

function idLineOnPage(sessionId: string): boolean {
  const pattern = new RegExp(`^${escapeRegExp(sessionId)} · \\S`);
  return screen
    .queryAllByText(pattern)
    .some((node) => sessionsDialog(node) === null);
}

function renderWorkspace(fixture: WorkspaceFixture): void {
  installWorkspaceFetch(fixture);
  render(<App />);
}

async function openListedSession(): Promise<void> {
  await screen.findByRole("textbox", { name: "Message" });
  fireEvent.click(await screen.findByRole("button", { name: "Menu" }));
  const dialog = await screen.findByRole("dialog", { name: "Sessions" });
  fireEvent.click(
    await within(dialog).findByRole("button", { name: SESSION_BUTTON }),
  );
  await screen.findByRole("textbox", { name: "Message" });
}

function openMenu(): HTMLElement {
  const button = screen.getByRole("button", { name: "Menu" });
  if (button.getAttribute("aria-expanded") !== "true") {
    fireEvent.click(button);
  }
  return screen.getByRole("dialog", { name: "Sessions" });
}

function speakOnPage(): HTMLElement | null {
  return (
    screen
      .queryAllByRole("button", { name: "Press to speak" })
      .find((button) => sessionsDialog(button) === null) ?? null
  );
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

it("shows Diff and Stop on the open conversation while a git session is running", async () => {
  renderWorkspace({
    projects: [GIT_PROJECT],
    sessions: [RUNNING],
    summaryFor: () => null,
  });
  await openListedSession();
  const menu = openMenu();
  const speak = speakOnPage();

  expect({
    outside: pageActions(),
    heading: onPage("heading", HEADING),
    idLine: idLineOnPage(RUNNING.id),
    menu: menuActions(menu),
    message: onPage("textbox", "Message"),
    speakText: speak === null ? null : visibleText(speak),
  }).toEqual({
    outside: {
      diff: true,
      stop: true,
      resume: false,
      switchModel: false,
    },
    heading: false,
    idLine: false,
    menu: {
      diff: false,
      stop: false,
      resume: false,
      switchModel: false,
    },
    message: true,
    speakText: "",
  });
});

it("keeps Resume in the Sessions menu once the session is paused and leaves Switch Model off the menu and the page", async () => {
  renderWorkspace({
    projects: [GIT_PROJECT],
    sessions: [PAUSED],
    summaryFor: () => PAUSED_SUMMARY,
  });
  await openListedSession();
  const menu = openMenu();
  await within(menu).findByRole("button", { name: "Resume" });

  expect({
    outside: {
      diff: onPage("button", "Diff"),
      stop: onPage("button", "Stop"),
      resume: onPage("button", "Resume"),
      switchModel: onPage("button", "Switch Model"),
    },
    menu: {
      diff: inMenu(menu, "Diff"),
      stop: inMenu(menu, "Stop"),
      resume: inMenu(menu, "Resume"),
      switchModel: inMenu(menu, "Switch Model"),
    },
  }).toEqual({
    outside: {
      diff: true,
      stop: false,
      resume: false,
      switchModel: false,
    },
    menu: {
      diff: false,
      stop: false,
      resume: true,
      switchModel: false,
    },
  });
});

it("shows Diff on the open conversation only for a git project", async () => {
  renderWorkspace({
    projects: [PLAIN_PROJECT, GIT_PROJECT],
    sessions: [PLAIN_SESSION, GIT_SESSION],
    summaryFor: () => null,
  });

  await screen.findByRole("textbox", { name: "Message" });
  fireEvent.click(await screen.findByRole("button", { name: "Menu" }));
  const listed = await screen.findByRole("dialog", { name: "Sessions" });
  const rows = within(listed).queryAllByRole("button", { name: SESSION_BUTTON });
  expect({
    projectTabs: within(listed).queryByRole("tablist", { name: "Projects" }) !== null,
    notesTab: within(listed).queryByRole("tab", { name: "notes" }) !== null,
    roamTab: within(listed).queryByRole("tab", { name: "roam" }) !== null,
    plainRow: rows.some((button) => (button.textContent ?? "").includes(PLAIN_PROJECT.name)),
    gitRow: rows.some((button) => (button.textContent ?? "").includes(GIT_PROJECT.name)),
  }).toEqual({
    projectTabs: false,
    notesTab: false,
    roamTab: false,
    plainRow: true,
    gitRow: true,
  });

  function rowFor(scope: HTMLElement, projectName: string): HTMLElement {
    const row = within(scope)
      .getAllByRole("button", { name: SESSION_BUTTON })
      .find((button) => (button.textContent ?? "").includes(projectName));
    if (row === undefined) {
      throw new Error(`missing session row for ${projectName}`);
    }
    return row;
  }

  fireEvent.click(rowFor(listed, PLAIN_PROJECT.name));
  await screen.findByRole("textbox", { name: "Message" });

  const plainMenu = openMenu();
  const plain = {
    inMenu: inMenu(plainMenu, "Diff"),
    onPage: onPage("button", "Diff"),
  };

  fireEvent.click(rowFor(plainMenu, GIT_PROJECT.name));
  await screen.findByRole("textbox", { name: "Message" });

  const gitMenu = openMenu();
  const git = {
    inMenu: inMenu(gitMenu, "Diff"),
    onPage: onPage("button", "Diff"),
  };

  expect({ plain, git }).toEqual({
    plain: { inMenu: false, onPage: false },
    git: { inMenu: false, onPage: true },
  });
});
