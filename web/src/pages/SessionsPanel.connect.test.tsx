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

const SESSION: SessionRecord = {
  id: "sess_claude",
  project_id: PROJECT.id,
  agent_id: "claude-code",
  model_id: "claude-sonnet",
  status: "running",
};

const CAPABILITIES = {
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
};

interface FetchCall {
  readonly method: string;
  readonly path: string;
}

const fetchCalls: FetchCall[] = [];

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

function installWorkspaceFetch(): void {
  vi.spyOn(globalThis, "fetch").mockImplementation((input, init) => {
    const path = requestPath(input);
    const method = requestMethod(input, init);
    fetchCalls.push({ method, path });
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
      return Promise.resolve(jsonResponse(CAPABILITIES));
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

function openSessionsDialog(node: HTMLElement): HTMLDialogElement | null {
  const dialog = node.closest("dialog");
  if (
    dialog instanceof HTMLDialogElement &&
    dialog.open &&
    dialog.getAttribute("aria-label") === "Sessions"
  ) {
    return dialog;
  }
  return null;
}

// queryByRole skips a closed dialog (display:none). A hit is on the page.
function connectScanOutsideSessionsDialog(): HTMLElement | null {
  return (
    screen
      .queryAllByRole("button", { name: "Connect / Scan" })
      .find((button) => openSessionsDialog(button) === null) ?? null
  );
}

let restoreModalDialog: (() => void) | null = null;

beforeEach(() => {
  fetchCalls.length = 0;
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

it("keeps Connect / Scan inside the Sessions menu and rescans from there", async () => {
  render(<App />);

  await screen.findByRole("textbox", { name: "Message" });
  fireEvent.click(screen.getByRole("button", { name: "Menu" }));
  const preload = await screen.findByRole("dialog", { name: "Sessions" });
  await within(preload).findByRole("button", { name: /claude-code/ });
  fireEvent.click(within(preload).getByRole("button", { name: "Close" }));

  expect(screen.queryByRole("button", { name: "Connect / Scan" })).toBeNull();
  expect(connectScanOutsideSessionsDialog()).toBeNull();

  fireEvent.click(screen.getByRole("button", { name: "Menu" }));
  const dialog = screen.getByRole("dialog", { name: "Sessions" });
  const connectButtons = screen.queryAllByRole("button", { name: "Connect / Scan" });
  expect(connectButtons.map((button) => dialog.contains(button))).toEqual([true]);
  expect(
    within(dialog).getByRole("button", { name: "Connect / Scan" }),
  ).toBeVisible();

  if (within(dialog).queryByRole("button", { name: "Scan again" }) === null) {
    fireEvent.click(within(dialog).getByRole("button", { name: "Connect / Scan" }));
  }
  fireEvent.click(within(dialog).getByRole("button", { name: "Scan again" }));

  await waitFor(() => {
    expect(
      fetchCalls.some(
        (call) =>
          call.method === "POST" && call.path === "/api/v1/capabilities/rescan",
      ),
    ).toBe(true);
  });

  const sessionButtons = screen.getAllByRole("button", { name: /claude-code/ });
  const sessionButton =
    sessionButtons.find((button) => button.closest("dialog") === null) ??
    sessionButtons[0];
  if (sessionButton === undefined) {
    throw new Error("expected a claude-code session button");
  }
  fireEvent.click(sessionButton);

  expect(await screen.findByRole("textbox", { name: "Message" })).toBeVisible();
  expect(
    screen.queryByRole("heading", { level: 2, name: /claude-code/ }),
  ).not.toBeInTheDocument();
  expect(connectScanOutsideSessionsDialog()).toBeNull();

  fireEvent.click(screen.getByRole("button", { name: "Menu" }));
  const menuAgain = screen.getByRole("dialog", { name: "Sessions" });
  expect(
    within(menuAgain).getByRole("button", { name: "Connect / Scan" }),
  ).toBeVisible();
  expect(connectScanOutsideSessionsDialog()).toBeNull();
});
