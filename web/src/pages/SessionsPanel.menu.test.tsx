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

function installWorkspaceFetch(): void {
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
      jsonResponse(
        { title: "Not Found", status: 404, detail: path },
        404,
      ),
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

function borderUtilities(className: string): readonly string[] {
  return className.split(/\s+/).filter((token) => {
    const utility = token.slice(token.lastIndexOf(":") + 1);
    return utility === "border" || utility.startsWith("border-");
  });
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

it("hides the Primary nav behind a borderless Menu while a session is open", async () => {
  render(<App />);

  await screen.findByRole("textbox", { name: "Message" });
  fireEvent.click(await screen.findByRole("button", { name: "Menu" }));
  const listed = await screen.findByRole("dialog", { name: "Sessions" });
  fireEvent.click(
    await within(listed).findByRole("button", {
      name: /claude-code · claude-sonnet/,
    }),
  );
  expect(await screen.findByRole("textbox", { name: "Message" })).toBeVisible();
  expect(
    screen.queryByRole("heading", { level: 2, name: /claude-code · claude-sonnet/ }),
  ).not.toBeInTheDocument();

  expect({
    primaryNav: screen.queryByRole("navigation", { name: "Primary" }) !== null,
    sessionsButton:
      screen.queryAllByRole("button", { name: "Sessions" }).length > 0,
    menuButton: screen.queryByRole("button", { name: "Menu" }) !== null,
  }).toEqual({
    primaryNav: false,
    sessionsButton: false,
    menuButton: true,
  });

  const menu = screen.getByRole("button", { name: "Menu" });
  expect(borderUtilities(menu.className)).toEqual([]);
  expect(menu.querySelector("[aria-hidden='true']")).not.toBeNull();
  expect(screen.queryByRole("button", { name: "Projects" })).not.toBeInTheDocument();
  expect(screen.queryByRole("button", { name: "Device" })).not.toBeInTheDocument();

  fireEvent.click(menu);
  const dialog = screen.getByRole("dialog", { name: "Sessions" });
  expect({
    heading: within(dialog).getByRole("heading", { level: 1 }).textContent,
    create:
      within(dialog).queryByRole("button", { name: "Create or update session" }) !==
      null,
    project: within(dialog).queryByRole("button", { name: "Create project" }) !== null,
    device: within(dialog).queryByRole("button", { name: "Device" }) !== null,
    settings: within(dialog).queryByRole("button", { name: "Settings" }) !== null,
    sessions: within(dialog).queryByRole("button", { name: "Sessions" }) !== null,
    projects: within(dialog).queryByRole("button", { name: "Projects" }) !== null,
  }).toEqual({
    heading: "Welcome",
    create: true,
    project: true,
    device: true,
    settings: false,
    sessions: false,
    projects: false,
  });
});
