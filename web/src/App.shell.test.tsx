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

const SKIP_CHROME = [
  "focus:bg-accent",
  "focus:text-accent-fg",
  "focus-visible:outline-2",
  "focus-visible:outline-offset-2",
] as const;

const SENTENCE = "Open the menu to start or continue a session.";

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

function classTokens(element: Element): readonly string[] {
  return (element.getAttribute("class") ?? "")
    .split(/\s+/)
    .filter((token) => token.length > 0);
}

function classFlags(
  element: Element,
  tokens: readonly string[],
): Record<string, boolean> {
  return Object.fromEntries(
    tokens.map((token) => [token, classTokens(element).includes(token)]),
  );
}

function visibleText(element: Element): string {
  return (element.textContent ?? "").replace(/\s+/g, " ").trim();
}

function installWorkspaceFetch(): void {
  vi.spyOn(globalThis, "fetch").mockImplementation((input) => {
    const path = requestPath(input);
    if (path === "/api/v1/me") {
      return Promise.resolve(
        jsonResponse({
          device_id: "dev_shell_1",
          tailscale_user: "alice@example.com",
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

function controlOutsideDialog(name: string): boolean {
  return screen
    .queryAllByRole("button", { name })
    .some((element) => element.closest("dialog") === null);
}

async function openMenu(): Promise<HTMLElement> {
  const button = screen.getByRole("button", { name: "Menu" });
  if (button.getAttribute("aria-expanded") !== "true") {
    fireEvent.click(button);
  }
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

it("renders paired site chrome from the menu", async () => {
  const { container } = render(<App />);
  await screen.findByRole("button", { name: "Menu" });
  expect(await screen.findByRole("textbox", { name: "Message" })).toBeVisible();

  const skip = screen.getByRole("link", { name: "Skip to main content" });

  expect({
    nav: screen.queryByRole("navigation", { name: "Primary" }) !== null,
    navCount: container.querySelectorAll("nav").length,
    mainCount: container.querySelectorAll("main#main-content").length,
    menuCount: screen.getAllByRole("button", { name: "Menu" }).length,
    sessions: controlOutsideDialog("Sessions"),
    projects: controlOutsideDialog("Projects"),
    device: controlOutsideDialog("Device"),
    sentence: screen.queryByText(SENTENCE) !== null,
    skip: {
      text: visibleText(skip),
      ...classFlags(skip, SKIP_CHROME),
    },
  }).toEqual({
    nav: false,
    navCount: 0,
    mainCount: 1,
    menuCount: 1,
    sessions: false,
    projects: false,
    device: false,
    sentence: false,
    skip: {
      text: "Skip to main content",
      "focus:bg-accent": false,
      "focus:text-accent-fg": false,
      "focus-visible:outline-2": true,
      "focus-visible:outline-offset-2": true,
    },
  });

  const menu = await openMenu();
  expect({
    heading: within(menu).getByRole("heading", { level: 1 }).textContent,
    create:
      within(menu).queryByRole("button", { name: "Create or update session" }) !==
      null,
    project: within(menu).queryByRole("button", { name: "Create project" }) !== null,
    device: within(menu).queryByRole("button", { name: "Device" }) !== null,
    settings: within(menu).queryByRole("button", { name: "Settings" }) !== null,
    sessions: within(menu).queryByRole("button", { name: "Sessions" }) !== null,
    projects: within(menu).queryByRole("button", { name: "Projects" }) !== null,
  }).toEqual({
    heading: "Welcome",
    create: true,
    project: true,
    device: true,
    settings: false,
    sessions: false,
    projects: false,
  });

  fireEvent.click(
    await within(menu).findByRole("button", {
      name: /claude-code · claude-sonnet/,
    }),
  );
  expect(await screen.findByRole("textbox", { name: "Message" })).toBeVisible();
  expect(screen.queryByRole("navigation", { name: "Primary" })).toBeNull();
  expect(screen.getAllByRole("button", { name: "Menu" })).toHaveLength(1);
  expect(screen.getByRole("button", { name: "Press to speak" })).toBeVisible();
});

it("opens the Projects page from Create project", async () => {
  render(<App />);
  await screen.findByRole("textbox", { name: "Message" });
  const menu = await openMenu();
  fireEvent.click(within(menu).getByRole("button", { name: "Create project" }));

  await waitFor(() => {
    const projects = screen.queryByRole("heading", { name: "Projects" });
    expect({
      sessions: screen.queryByRole("dialog", { name: "Sessions" }) !== null,
      projects: projects !== null,
      newProject: screen.queryByRole("heading", { name: "New project" }) !== null,
      focused: document.activeElement === projects,
    }).toEqual({
      sessions: false,
      projects: true,
      newProject: true,
      focused: true,
    });
  });
});

it("opens the Device page from Device", async () => {
  render(<App />);
  await screen.findByRole("textbox", { name: "Message" });
  const menu = await openMenu();
  fireEvent.click(within(menu).getByRole("button", { name: "Device" }));

  await waitFor(() => {
    const device = screen.queryByRole("heading", { name: "Device" });
    expect({
      sessions: screen.queryByRole("dialog", { name: "Sessions" }) !== null,
      device: device !== null,
      focused: document.activeElement === device,
    }).toEqual({
      sessions: false,
      device: true,
      focused: true,
    });
  });
});
