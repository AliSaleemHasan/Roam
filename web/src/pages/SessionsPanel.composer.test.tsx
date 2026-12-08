import { cleanup, fireEvent, render, screen, within } from "@testing-library/react";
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

const PHONE_ROW_PX = 390;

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

// Absence is false. A rounded card returns the utilities so the failure names them.
function roundedCard(className: string): false | readonly string[] {
  const utilities = className.split(/\s+/).filter((token) => {
    const utility = token.slice(token.lastIndexOf(":") + 1);
    return utility === "rounded" || utility.startsWith("rounded-");
  });
  return utilities.length > 0 ? utilities : false;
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

function accessibleName(element: HTMLElement): string {
  const labelledBy = element.getAttribute("aria-labelledby");
  if (labelledBy !== null && labelledBy.length > 0) {
    const text = labelledBy
      .split(/\s+/)
      .map((id) => document.getElementById(id)?.textContent ?? "")
      .join(" ")
      .replace(/\s+/g, " ")
      .trim();
    if (text.length > 0) {
      return text;
    }
  }
  const aria = element.getAttribute("aria-label")?.replace(/\s+/g, " ").trim();
  if (aria !== undefined && aria.length > 0) {
    return aria;
  }
  const id = element.getAttribute("id");
  if (id === null) {
    return "";
  }
  const label = document.querySelector(`label[for="${CSS.escape(id)}"]`);
  return (label?.textContent ?? "").replace(/\s+/g, " ").trim();
}

function classTokens(element: HTMLElement): readonly string[] {
  return element.className.split(/\s+/).filter((token) => token.length > 0);
}

function contentWidth(element: HTMLElement): number {
  const tokens = classTokens(element);
  const min = tokens.includes("min-w-11") ? 44 : 0;
  const padding = tokens.includes("px-4")
    ? 32
    : tokens.includes("px-3")
      ? 24
      : tokens.includes("px-2")
        ? 16
        : 0;
  return Math.max(min, visibleText(element).length * 8 + padding);
}

function grows(element: HTMLElement): boolean {
  const tokens = classTokens(element);
  return tokens.includes("flex-1") || tokens.includes("grow");
}

// jsdom reports 0-size boxes. A zero rect uses the flex row on a phone width.
function boxWidth(element: HTMLElement): number {
  const measured = element.getBoundingClientRect().width;
  const parentWidth = element.parentElement?.getBoundingClientRect().width ?? 0;
  if (measured > 0 && parentWidth > measured) {
    return measured;
  }
  const parent = element.parentElement;
  if (parent === null) {
    return contentWidth(element);
  }
  const kids = Array.from(parent.children).filter(
    (child): child is HTMLElement => child instanceof HTMLElement,
  );
  const fixed = kids
    .filter((child) => !grows(child))
    .reduce((sum, child) => sum + contentWidth(child), 0);
  const growing = kids.filter((child) => grows(child));
  if (grows(element)) {
    return Math.max((PHONE_ROW_PX - fixed) / Math.max(growing.length, 1), 0);
  }
  return contentWidth(element);
}

function voiceGraphic(button: HTMLElement): {
  svg: boolean;
  ariaHidden: string | null;
} {
  const children = Array.from(button.children);
  const only = children.length === 1 ? (children[0] ?? null) : null;
  if (only === null || only.tagName.toLowerCase() !== "svg") {
    return { svg: false, ariaHidden: null };
  }
  return { svg: true, ariaHidden: only.getAttribute("aria-hidden") };
}

function transcriptFrame(list: HTMLElement): HTMLElement {
  let node: HTMLElement | null = list;
  while (node !== null) {
    const parent: HTMLElement | null = node.parentElement;
    if (parent === null) {
      return node;
    }
    if (
      parent.classList.contains("flex-col") &&
      parent.classList.contains("flex-1")
    ) {
      return node;
    }
    node = parent;
  }
  return list;
}

function messageField(voice: HTMLElement): HTMLTextAreaElement {
  const field = voice.closest("form")?.querySelector("textarea");
  if (!(field instanceof HTMLTextAreaElement)) {
    throw new Error("open session has no message field");
  }
  return field;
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

it("pins a borderless Message field and a microphone under the transcript", async () => {
  render(<App />);

  await screen.findByRole("textbox", { name: "Message" });
  fireEvent.click(await screen.findByRole("button", { name: "Menu" }));
  const dialog = await screen.findByRole("dialog", { name: "Sessions" });
  fireEvent.click(
    await within(dialog).findByRole("button", {
      name: /claude-code · claude-sonnet/,
    }),
  );
  expect(await screen.findByRole("textbox", { name: "Message" })).toBeVisible();
  expect(
    screen.queryByRole("heading", { level: 2, name: /claude-code · claude-sonnet/ }),
  ).not.toBeInTheDocument();

  const voice = screen.getByRole("button", { name: "Press to speak" });
  const field = messageField(voice);
  const form = voice.closest("form");
  if (!(form instanceof HTMLFormElement)) {
    throw new Error("open session voice control is not in a form");
  }
  const stream = screen.getByRole("list", { name: "Session stream" });
  const region = stream.parentElement ?? stream;
  const frame = transcriptFrame(region);

  expect({
    fieldName: accessibleName(field),
    fieldBorders: borderUtilities(field.className),
    fieldFocused: document.activeElement === field,
    voiceText: visibleText(voice),
    voiceGraphic: voiceGraphic(voice),
    voiceBorders: borderUtilities(voice.className),
    fieldWider: boxWidth(field) > boxWidth(voice),
    transcriptBorders: borderUtilities(frame.className),
    composerBorders: borderUtilities(form.className),
    composerRounded: roundedCard(form.className),
  }).toEqual({
    fieldName: "Message",
    fieldBorders: [],
    fieldFocused: false,
    voiceText: "",
    voiceGraphic: { svg: true, ariaHidden: "true" },
    voiceBorders: [],
    fieldWider: true,
    transcriptBorders: [],
    composerBorders: [],
    composerRounded: false,
  });
});
