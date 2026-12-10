import { cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { PairResponse } from "../types/device";
import type { ProjectRecord, SessionRecord } from "../types/workspace";
import { HomePage } from "./HomePage";

const DEVICE: PairResponse = {
  device_id: "dev_1",
  tailscale_user: "owner@example.com",
};

const PROJECT: ProjectRecord = {
  id: "proj_1",
  name: "roam",
  path: "/home/dev/roam",
};

const CLAUDE: SessionRecord = {
  id: "sess_claude",
  project_id: PROJECT.id,
  agent_id: "claude-code",
  model_id: "claude-sonnet",
  status: "running",
  updated_at: 1_800_000_000,
};

const CODEX: SessionRecord = {
  id: "sess_codex",
  project_id: PROJECT.id,
  agent_id: "codex-cli",
  model_id: "gpt-5",
  status: "running",
  updated_at: 1_700_000_000,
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
  const raw = typeof input === "string" ? input : input instanceof URL ? input.toString() : input.url;
  return new URL(raw, "http://localhost").pathname;
}

function detailFor(session: SessionRecord): unknown {
  return {
    session,
    latest_checkpoint: null,
    pending_permissions: [],
  };
}

function installWorkspaceFetch(): void {
  vi.spyOn(globalThis, "fetch").mockImplementation((input) => {
    const path = requestPath(input);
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
      return Promise.resolve(jsonResponse({ items: [PROJECT], next_cursor: "" }));
    }
    if (path === "/api/v1/sessions") {
      return Promise.resolve(jsonResponse({ items: [CLAUDE, CODEX], next_cursor: "" }));
    }
    if (path === `/api/v1/sessions/${CLAUDE.id}`) {
      return Promise.resolve(jsonResponse(detailFor(CLAUDE)));
    }
    if (path === `/api/v1/sessions/${CODEX.id}`) {
      return Promise.resolve(jsonResponse(detailFor(CODEX)));
    }
    return Promise.resolve(jsonResponse({ title: "Not Found", status: 404, detail: path }, 404));
  });
}

// jsdom has no HTMLDialogElement.showModal. This supplies the modal contract:
// showModal opens the dialog, and Escape cancels it and restores focus.
function installModalDialog(): () => void {
  const proto = HTMLDialogElement.prototype;
  const previousShowModal = proto.showModal;
  const previousClose = proto.close;
  const openedByModal = new WeakMap<HTMLDialogElement, HTMLElement | null>();

  proto.showModal = function showModal(this: HTMLDialogElement): void {
    const opener = document.activeElement instanceof HTMLElement ? document.activeElement : null;
    openedByModal.set(this, opener);
    this.open = true;
  };

  proto.close = function close(this: HTMLDialogElement): void {
    const tracked = openedByModal.has(this);
    const opener = openedByModal.get(this) ?? null;
    openedByModal.delete(this);
    this.open = false;
    if (!tracked) {
      return;
    }
    this.dispatchEvent(new Event("close"));
    opener?.focus();
  };

  function onKeyDown(event: KeyboardEvent): void {
    if (event.key !== "Escape") {
      return;
    }
    const dialogs = document.querySelectorAll("dialog[open]");
    for (let index = dialogs.length - 1; index >= 0; index -= 1) {
      const candidate = dialogs.item(index);
      if (!(candidate instanceof HTMLDialogElement) || !openedByModal.has(candidate)) {
        continue;
      }
      const cancel = new Event("cancel", { cancelable: true });
      if (!candidate.dispatchEvent(cancel)) {
        return;
      }
      candidate.close();
      return;
    }
  }

  document.addEventListener("keydown", onKeyDown);
  return () => {
    document.removeEventListener("keydown", onKeyDown);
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

function transcriptHasFixedHeight(stream: HTMLElement): boolean {
  let current: HTMLElement | null = stream;
  while (current !== null) {
    if (current.classList.contains("h-96")) {
      return true;
    }
    current = current.parentElement;
  }
  return false;
}

describe("SessionsPanel open session menu", () => {
  let restoreModalDialog: (() => void) | null = null;

  beforeEach(() => {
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
  });

  it("opens the newest session and keeps its list inside the Sessions dialog", async () => {
    render(<HomePage section="sessions" device={DEVICE} />);

    expect(await screen.findByRole("textbox", { name: "Message" })).toBeVisible();
    expect(screen.queryByRole("list", { name: "Sessions" })).not.toBeInTheDocument();
    expect(screen.queryByRole("combobox", { name: "Project" })).not.toBeInTheDocument();
    expect(
      screen.queryByRole("heading", { level: 2, name: /claude-code/ }),
    ).not.toBeInTheDocument();

    const sessionsButton = screen.getByRole("button", { name: "Menu" });
    sessionsButton.focus();
    fireEvent.click(sessionsButton);
    expect(sessionsButton).toHaveAttribute("aria-expanded", "true");
    const dialog = screen.getByRole("dialog", { name: "Sessions" });
    expect(dialog.tagName).toBe("DIALOG");
    expect(within(dialog).getByRole("list", { name: "Sessions" })).toBeVisible();
    expect(
      within(dialog).getByRole("button", { name: /claude-code · claude-sonnet/ }),
    ).toHaveAttribute("aria-current", "true");
    expect(within(dialog).getByRole("button", { name: /codex-cli · gpt-5/ })).toBeVisible();
    expect(within(dialog).getByRole("heading", { level: 1, name: "Welcome" })).toBeVisible();
    expect(
      within(dialog).getByRole("button", { name: /claude-code · claude-sonnet/ }),
    ).toHaveTextContent("roam");
    expect(
      within(dialog).getByRole("button", { name: /claude-code · claude-sonnet/ }),
    ).toHaveTextContent("Thinking");
    expect(
      within(dialog).getByRole("button", { name: /codex-cli · gpt-5/ }),
    ).toHaveTextContent("roam");
    expect(
      within(dialog).getByRole("button", { name: /codex-cli · gpt-5/ }),
    ).toHaveTextContent("Thinking");
    expect(within(dialog).queryAllByRole("combobox")).toHaveLength(0);
    expect(within(dialog).queryAllByRole("textbox")).toHaveLength(0);
    expect(
      within(dialog).queryByRole("button", { name: "Start session" }),
    ).not.toBeInTheDocument();
    expect(
      within(dialog).queryByRole("tablist", { name: "Projects" }),
    ).not.toBeInTheDocument();

    fireEvent.click(within(dialog).getByRole("button", { name: /codex-cli · gpt-5/ }));
    expect(screen.queryByRole("dialog", { name: "Sessions" })).not.toBeInTheDocument();
    expect(sessionsButton).toHaveAttribute("aria-expanded", "false");
    expect(screen.getByRole("textbox", { name: "Message" })).toBeVisible();
    expect(
      screen.queryByRole("heading", { level: 2, name: /codex-cli|claude-code/ }),
    ).not.toBeInTheDocument();

    sessionsButton.focus();
    fireEvent.click(sessionsButton);
    const reopened = screen.getByRole("dialog", { name: "Sessions" });
    expect(
      within(reopened).getByRole("button", { name: /codex-cli · gpt-5/ }),
    ).toHaveAttribute("aria-current", "true");
    expect(
      within(reopened).getByRole("button", { name: /claude-code · claude-sonnet/ }),
    ).not.toHaveAttribute("aria-current");
    fireEvent.keyDown(reopened, { key: "Escape" });
    expect(screen.queryByRole("dialog", { name: "Sessions" })).not.toBeInTheDocument();
    expect(sessionsButton).toHaveAttribute("aria-expanded", "false");
    expect(sessionsButton).toHaveFocus();

    const stream = screen.getByRole("list", { name: "Session stream" });
    expect(transcriptHasFixedHeight(stream)).toBe(false);

    sessionsButton.focus();
    fireEvent.click(sessionsButton);
    const menuForCreate = screen.getByRole("dialog", { name: "Sessions" });
    fireEvent.click(
      within(menuForCreate).getByRole("button", { name: "Create or update session" }),
    );
    const createDialog = await screen.findByRole("dialog", {
      name: "Create or update session",
    });
    expect(screen.queryByRole("dialog", { name: "Sessions" })).not.toBeInTheDocument();
    expect(sessionsButton).toHaveAttribute("aria-expanded", "false");
    expect(within(createDialog).getByRole("combobox", { name: "Project" })).toBeVisible();
    expect(within(createDialog).getByRole("combobox", { name: "Agent" })).toBeVisible();
    expect(within(createDialog).getByRole("combobox", { name: "Model" })).toBeVisible();
    expect(within(createDialog).getByRole("textbox", { name: "Prompt" })).toBeVisible();
    expect(
      within(createDialog).getByRole("button", { name: "Start session" }),
    ).toBeVisible();

    fireEvent.keyDown(createDialog, { key: "Escape" });
    expect(
      screen.queryByRole("dialog", { name: "Create or update session" }),
    ).not.toBeInTheDocument();
    expect(screen.queryByRole("dialog", { name: "Sessions" })).not.toBeInTheDocument();
    expect(sessionsButton).toHaveAttribute("aria-expanded", "false");

    fireEvent.click(sessionsButton);
    const menuAgain = screen.getByRole("dialog", { name: "Sessions" });
    fireEvent.click(
      within(menuAgain).getByRole("button", { name: "Create or update session" }),
    );
    const reopenedCreate = await screen.findByRole("dialog", {
      name: "Create or update session",
    });
    fireEvent.click(within(reopenedCreate).getByRole("button", { name: "Close" }));
    expect(
      screen.queryByRole("dialog", { name: "Create or update session" }),
    ).not.toBeInTheDocument();
    expect(screen.queryByRole("dialog", { name: "Sessions" })).not.toBeInTheDocument();
    expect(sessionsButton).toHaveAttribute("aria-expanded", "false");
  });
});
