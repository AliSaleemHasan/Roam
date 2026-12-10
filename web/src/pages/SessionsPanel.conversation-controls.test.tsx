import { cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi, type Mock } from "vitest";
import type {
  CapabilitiesResponse,
  ConnectProviderRequest,
  ConnectProviderResponse,
  CreateSessionRequest,
  ProjectRecord,
  SessionRecord,
  StopSessionResponse,
} from "../types/workspace";
import { SessionsPanel } from "./SessionsPanel";

const GIT_PROJECT: ProjectRecord = {
  id: "proj_git",
  name: "roam",
  path: "/home/dev/roam",
  vcs_type: "git",
};

const PLAIN_PROJECT: ProjectRecord = {
  id: "proj_plain",
  name: "notes",
  path: "/home/dev/notes",
};

const GIT_SESSION: SessionRecord = {
  id: "sess_git",
  project_id: GIT_PROJECT.id,
  agent_id: "claude-code",
  model_id: "claude-sonnet",
  status: "running",
};

const STOP_SESSION: SessionRecord = {
  id: "sess_stop",
  project_id: PLAIN_PROJECT.id,
  agent_id: "claude-code",
  model_id: "claude-sonnet",
  status: "running",
};

const DIFF_FILE = "src/main.ts";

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

function problemResponse(detail: string): Response {
  return new Response(
    JSON.stringify({
      type: "about:blank",
      title: "Not Found",
      status: 404,
      detail,
      code: "HTTP_404",
      request_id: "",
    }),
    {
      status: 404,
      headers: { "Content-Type": "application/problem+json" },
    },
  );
}

function requestUrl(input: RequestInfo | URL): URL {
  if (typeof input === "string") {
    return new URL(input, "http://roam.local");
  }
  if (input instanceof URL) {
    return input;
  }
  return new URL(input.url, "http://roam.local");
}

function detailBody(session: SessionRecord): unknown {
  return {
    session,
    latest_checkpoint: null,
    pending_permissions: [],
  };
}

function installFetch(): void {
  vi.spyOn(globalThis, "fetch").mockImplementation((input: RequestInfo | URL) => {
    const url = requestUrl(input);
    if (url.pathname === `/api/v1/sessions/${GIT_SESSION.id}`) {
      return Promise.resolve(jsonResponse(detailBody(GIT_SESSION)));
    }
    if (url.pathname === `/api/v1/sessions/${STOP_SESSION.id}`) {
      return Promise.resolve(jsonResponse(detailBody(STOP_SESSION)));
    }
    if (
      url.pathname === `/api/v1/projects/${GIT_PROJECT.id}/diff` &&
      url.searchParams.get("stat") === "1"
    ) {
      return Promise.resolve(
        jsonResponse({
          files: [{ path: DIFF_FILE, additions: 4, deletions: 1 }],
        }),
      );
    }
    return Promise.resolve(problemResponse(`${url.pathname}${url.search}`));
  });
}

function renderPanel(
  projects: readonly ProjectRecord[],
  sessions: readonly SessionRecord[],
): {
  readonly onEndSession: Mock<(sessionId: string) => Promise<StopSessionResponse>>;
} {
  const onEndSession = vi.fn<(sessionId: string) => Promise<StopSessionResponse>>();
  render(
    <SessionsPanel
      capabilities={null}
      projects={projects}
      sessions={sessions}
      loading={false}
      error={null}
      onStartSession={vi.fn<(request: CreateSessionRequest) => Promise<SessionRecord>>()}
      onEndSession={onEndSession}
      onRescan={vi.fn<() => Promise<CapabilitiesResponse>>()}
      onConnectProvider={vi.fn<
        (request: ConnectProviderRequest) => Promise<ConnectProviderResponse>
      >()}
    />,
  );
  return { onEndSession };
}

// jsdom leaves a closed dialog's accessible name empty, so Sessions is the aria-label.
function sessionsDialog(): HTMLElement {
  const dialog = screen.getAllByRole("dialog", { hidden: true }).find((node) => {
    return node.getAttribute("aria-label") === "Sessions";
  });
  if (dialog === undefined) {
    throw new Error("Sessions dialog is missing");
  }
  return dialog;
}

// A closed dialog is display:none, so only a control outside it is visible.
function controlPlace(name: string): {
  readonly insideDialog: boolean;
  readonly outsideDialog: boolean;
} {
  const dialog = sessionsDialog();
  return {
    insideDialog: within(dialog).queryByRole("button", { name, hidden: true }) !== null,
    outsideDialog: screen
      .queryAllByRole("button", { name })
      .some((button) => !dialog.contains(button)),
  };
}

describe("SessionsPanel conversation controls", () => {
  beforeEach(() => {
    vi.stubGlobal("WebSocket", FakeWebSocket);
    installFetch();
  });

  afterEach(() => {
    cleanup();
    vi.unstubAllGlobals();
    vi.restoreAllMocks();
  });

  it("keeps Diff outside the Sessions dialog and still reveals the project diff", async () => {
    renderPanel([GIT_PROJECT], [GIT_SESSION]);
    await screen.findByRole("textbox", { name: "Message" });

    expect(controlPlace("Diff")).toEqual({
      insideDialog: false,
      outsideDialog: true,
    });

    fireEvent.click(screen.getByRole("button", { name: "Diff" }));

    const drawer = await screen.findByRole("region", { name: "Project diff" });
    const fileButton = await within(drawer).findByRole("button", {
      name: new RegExp(DIFF_FILE.replace(/[.*+?^${}()|[\]\\]/g, "\\$&")),
    });
    expect(fileButton).toHaveTextContent("4 additions, 1 deletions");
    expect(sessionsDialog().contains(drawer)).toBe(false);
  });

  it("keeps Stop outside the Sessions dialog while the session can be stopped", async () => {
    const { onEndSession } = renderPanel([PLAIN_PROJECT], [STOP_SESSION]);
    await screen.findByRole("textbox", { name: "Message" });

    expect(controlPlace("Stop")).toEqual({
      insideDialog: false,
      outsideDialog: true,
    });

    const dialog = sessionsDialog();
    const stop = screen
      .getAllByRole("button", { name: "Stop" })
      .find((button) => !dialog.contains(button));
    if (stop === undefined) {
      throw new Error("Stop button outside the Sessions dialog is missing");
    }
    fireEvent.click(stop);
    expect(onEndSession).toHaveBeenCalledTimes(1);
    expect(onEndSession).toHaveBeenCalledWith("sess_stop");
  });
});
