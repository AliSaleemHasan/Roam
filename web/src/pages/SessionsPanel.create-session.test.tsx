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

const PROJECT: ProjectRecord = {
  id: "proj_1",
  name: "roam",
  path: "/home/dev/roam",
};

const RUNNING: SessionRecord = {
  id: "sess_running",
  project_id: PROJECT.id,
  agent_id: "claude-code",
  model_id: "claude-sonnet",
  status: "running",
  updated_at: 1_800_000_000,
};

const PAUSED: SessionRecord = {
  id: "sess_paused",
  project_id: PROJECT.id,
  agent_id: "claude-code",
  model_id: "claude-sonnet",
  status: "paused_resumable",
  updated_at: 1_800_000_000,
};

const PAUSED_SUMMARY = "Paused before the model switch.";

const CREATED: SessionRecord = {
  id: "sess_created",
  project_id: PROJECT.id,
  agent_id: "claude-code",
  model_id: "claude-sonnet",
  status: "running",
  updated_at: 1_900_000_000,
};

interface WorkspaceFixture {
  readonly sessions: readonly SessionRecord[];
  readonly summaryFor: (session: SessionRecord) => string | null;
}

const createBodies: Record<string, unknown>[] = [];
const createdSessions: SessionRecord[] = [];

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

function requestMethod(input: RequestInfo | URL, init?: RequestInit): string {
  if (typeof init?.method === "string" && init.method.length > 0) {
    return init.method.toUpperCase();
  }
  if (typeof Request !== "undefined" && input instanceof Request) {
    return input.method.toUpperCase();
  }
  return "GET";
}

function readJsonBody(init?: RequestInit): Record<string, unknown> {
  if (typeof init?.body !== "string") {
    throw new Error("Expected JSON string request body");
  }
  const parsed: unknown = JSON.parse(init.body);
  if (typeof parsed !== "object" || parsed === null || Array.isArray(parsed)) {
    throw new Error("Expected JSON object request body");
  }
  return parsed as Record<string, unknown>;
}

function detailFor(session: SessionRecord, summary: string | null): unknown {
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
  vi.spyOn(globalThis, "fetch").mockImplementation((input, init) => {
    const path = requestPath(input);
    const method = requestMethod(input, init);
    if (path === "/api/v1/me") {
      return Promise.resolve(
        jsonResponse({
          device_id: "dev_1",
          tailscale_user: "owner@example.com",
          paired_at: "2026-11-27T09:00:00Z",
        }),
      );
    }
    if (path === "/api/v1/capabilities" || path === "/api/v1/capabilities/rescan") {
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
      return Promise.resolve(jsonResponse({ items: [PROJECT], next_cursor: "" }));
    }
    if (path === "/api/v1/sessions" && method === "GET") {
      return Promise.resolve(
        jsonResponse({
          items: [...fixture.sessions, ...createdSessions],
          next_cursor: "",
        }),
      );
    }
    if (path === "/api/v1/sessions" && method === "POST") {
      const body = readJsonBody(init);
      createBodies.push(body);
      createdSessions.push(CREATED);
      return Promise.resolve(jsonResponse({ session: CREATED }, 201));
    }
    if (path.startsWith("/api/v1/sessions/")) {
      const id = path.slice("/api/v1/sessions/".length);
      const session = [...fixture.sessions, ...createdSessions].find(
        (item) => item.id === id,
      );
      if (session !== undefined && !id.includes("/")) {
        return Promise.resolve(
          jsonResponse(detailFor(session, fixture.summaryFor(session))),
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

async function openSessionsMenu(): Promise<HTMLElement> {
  fireEvent.click(await screen.findByRole("button", { name: "Menu" }));
  return screen.findByRole("dialog", { name: "Sessions" });
}

async function openCreateDialog(menu: HTMLElement): Promise<HTMLElement> {
  fireEvent.click(
    within(menu).getByRole("button", { name: "Create or update session" }),
  );
  const create = await screen.findByRole("dialog", {
    name: "Create or update session",
  });
  expect(screen.queryByRole("dialog", { name: "Sessions" })).not.toBeInTheDocument();
  return create;
}

let restoreModalDialog: (() => void) | null = null;

beforeEach(() => {
  createBodies.length = 0;
  createdSessions.length = 0;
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

it("opens the create dialog from the menu key and a successful create opens the session", async () => {
  installWorkspaceFetch({
    sessions: [],
    summaryFor: () => null,
  });
  render(<App />);

  const menu = await openSessionsMenu();
  expect(await within(menu).findByText("No open sessions")).toBeVisible();
  const create = await openCreateDialog(menu);
  expect(within(create).getByRole("combobox", { name: "Project" })).toBeVisible();
  expect(within(create).getByRole("combobox", { name: "Agent" })).toBeVisible();
  expect(within(create).getByRole("combobox", { name: "Model" })).toBeVisible();
  expect(within(create).getByRole("textbox", { name: "Prompt" })).toBeVisible();
  expect(
    within(create).queryByRole("button", { name: "Switch Model" }),
  ).not.toBeInTheDocument();

  fireEvent.change(within(create).getByRole("combobox", { name: "Project" }), {
    target: { value: PROJECT.id },
  });
  fireEvent.change(within(create).getByRole("combobox", { name: "Agent" }), {
    target: { value: "claude-code" },
  });
  fireEvent.change(within(create).getByRole("combobox", { name: "Model" }), {
    target: { value: "claude-sonnet" },
  });
  fireEvent.change(within(create).getByRole("textbox", { name: "Prompt" }), {
    target: { value: "Summarize the repo" },
  });
  fireEvent.click(within(create).getByRole("button", { name: "Start session" }));

  await waitFor(() => {
    expect(createBodies).toEqual([
      {
        project_id: PROJECT.id,
        agent_id: "claude-code",
        model_id: "claude-sonnet",
        initial_prompt: "Summarize the repo",
      },
    ]);
  });
  expect(
    screen.queryByRole("dialog", { name: "Create or update session" }),
  ).not.toBeInTheDocument();
  expect(screen.queryByRole("dialog", { name: "Sessions" })).not.toBeInTheDocument();
  expect(await screen.findByRole("textbox", { name: "Message" })).toBeVisible();
});

it("shows Switch Model in the create dialog when the open session is paused with a checkpoint", async () => {
  installWorkspaceFetch({
    sessions: [PAUSED],
    summaryFor: (session) =>
      session.id === PAUSED.id ? PAUSED_SUMMARY : null,
  });
  render(<App />);

  expect(await screen.findByRole("textbox", { name: "Message" })).toBeVisible();
  const menu = await openSessionsMenu();
  expect(await within(menu).findByText(PAUSED_SUMMARY)).toBeVisible();
  expect(
    within(menu).queryByRole("button", { name: "Switch Model" }),
  ).not.toBeInTheDocument();

  const create = await openCreateDialog(menu);
  fireEvent.click(within(create).getByRole("button", { name: "Switch Model" }));
  expect(await screen.findByRole("dialog", { name: "Switch model" })).toBeVisible();
  expect(screen.queryByRole("dialog", { name: "Sessions" })).not.toBeInTheDocument();
});

it("puts Connect / Scan in the create dialog and keeps it out of the menu", async () => {
  installWorkspaceFetch({
    sessions: [RUNNING],
    summaryFor: () => null,
  });
  render(<App />);

  expect(await screen.findByRole("textbox", { name: "Message" })).toBeVisible();
  const menu = await openSessionsMenu();
  await within(menu).findByRole("button", { name: /claude-code · claude-sonnet/ });
  expect(
    within(menu).queryByRole("button", { name: "Connect / Scan" }),
  ).not.toBeInTheDocument();
  expect(
    within(menu).queryByRole("button", { name: "Scan again" }),
  ).not.toBeInTheDocument();

  const create = await openCreateDialog(menu);
  expect(
    within(create).getByRole("button", { name: "Connect / Scan" }),
  ).toBeVisible();
  expect(
    within(create).queryByRole("button", { name: "Scan again" }),
  ).not.toBeInTheDocument();
});
