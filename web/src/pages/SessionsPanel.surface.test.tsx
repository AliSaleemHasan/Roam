import { cleanup, render, screen } from "@testing-library/react";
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

function classTokens(element: HTMLElement): readonly string[] {
  return element.className.split(/\s+/).filter((token) => token.length > 0);
}

// Smallest ancestor of the microphone that also holds Message.
// The row that also holds Send is not a surface.
function surfaceOutsideSend(
  voice: HTMLElement,
  message: HTMLElement,
  send: HTMLElement,
): HTMLElement | null {
  let node: Element | null = voice;
  while (node !== null) {
    if (node.contains(message)) {
      if (!(node instanceof HTMLElement) || node.contains(send)) {
        return null;
      }
      return node;
    }
    node = node.parentElement;
  }
  return null;
}

function insideBorder(element: HTMLElement): boolean {
  let node: Element | null = element.parentElement;
  while (node !== null) {
    if (node instanceof HTMLElement && node.className.includes("border-border")) {
      return true;
    }
    node = node.parentElement;
  }
  return false;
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

it("puts Press to speak and Message on one surface and leaves Send outside it", async () => {
  render(<App />);

  const message = await screen.findByRole("textbox", { name: "Message" });
  expect(message).toBeVisible();

  const voice = screen.getByRole("button", { name: "Press to speak" });
  const send = screen.getByRole("button", { name: "Send" });
  const surface = surfaceOutsideSend(voice, message, send);
  expect({
    microphoneAndMessageSurface: surface === null ? "missing" : "present",
  }).toEqual({
    microphoneAndMessageSurface: "present",
  });
  if (!(surface instanceof HTMLElement)) {
    return;
  }

  expect(classTokens(surface)).toEqual(
    expect.arrayContaining(["bg-surface", "border-border", "rounded"]),
  );
  expect(classTokens(send)).toEqual(
    expect.arrayContaining(["bg-fg", "text-canvas"]),
  );
  expect(surface.contains(send)).toBe(false);

  const graphic = voice.querySelector("svg");
  expect((voice.textContent ?? "").trim()).toBe("");
  expect(graphic).toBeInstanceOf(SVGElement);
  if (graphic instanceof SVGElement) {
    expect(graphic.getAttribute("aria-hidden")).toBe("true");
  }
  expect(classTokens(voice)).toEqual(
    expect.arrayContaining(["min-h-11", "min-w-11"]),
  );

  expect(document.activeElement).not.toBe(message);

  const stream = screen.getByRole("list", { name: "Session stream" });
  expect(insideBorder(stream)).toBe(false);
});
