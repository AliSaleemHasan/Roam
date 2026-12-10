import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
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

function switchModelDialog(menu: HTMLElement): HTMLElement {
  fireEvent.click(within(menu).getByRole("button", { name: "Switch Model" }));
  const handoff = screen.getAllByRole("dialog").find((dialog) => {
    return (
      dialog.getAttribute("aria-label") !== "Sessions" &&
      within(dialog).queryByRole("textbox", { name: "Note" }) !== null
    );
  });
  if (handoff === undefined) {
    throw new Error("Switch Model did not open its dialog");
  }
  return handoff;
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

it("keeps Resume and Switch Model in the Sessions menu once the session is paused", async () => {
  renderWorkspace({
    projects: [GIT_PROJECT],
    sessions: [PAUSED],
    summaryFor: () => PAUSED_SUMMARY,
  });
  await openListedSession();
  openMenu();

  const placed = {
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
      switchModel: true,
    },
  };
  await waitFor(() => {
    const menu = screen.getByRole("dialog", { name: "Sessions" });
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
    }).toEqual(placed);
  });

  const menu = screen.getByRole("dialog", { name: "Sessions" });
  const handoff = switchModelDialog(menu);
  expect({
    agent: within(handoff).queryByRole("combobox", { name: "Agent" }) !== null,
    model: within(handoff).queryByRole("combobox", { name: "Model" }) !== null,
    note: within(handoff).queryByRole("textbox", { name: "Note" }) !== null,
  }).toEqual({
    agent: true,
    model: true,
    note: true,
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
  const plainTabSelected = (await within(listed).findByRole("tab", { name: "notes" }))
    .getAttribute("aria-selected");
  fireEvent.click(await within(listed).findByRole("button", { name: SESSION_BUTTON }));
  await screen.findByRole("textbox", { name: "Message" });

  const plainMenu = openMenu();
  const plain = {
    inMenu: inMenu(plainMenu, "Diff"),
    onPage: onPage("button", "Diff"),
  };

  fireEvent.click(within(plainMenu).getByRole("tab", { name: "roam" }));
  fireEvent.click(within(plainMenu).getByRole("button", { name: SESSION_BUTTON }));

  const gitMenu = openMenu();
  const git = {
    inMenu: inMenu(gitMenu, "Diff"),
    onPage: onPage("button", "Diff"),
  };
  const gitTabSelected = within(gitMenu)
    .getByRole("tab", { name: "roam" })
    .getAttribute("aria-selected");

  expect({ plainTabSelected, plain, gitTabSelected, git }).toEqual({
    plainTabSelected: "true",
    plain: { inMenu: false, onPage: false },
    gitTabSelected: "true",
    git: { inMenu: false, onPage: true },
  });
});
