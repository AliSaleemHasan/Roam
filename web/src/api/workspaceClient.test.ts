import { afterEach, describe, expect, it, vi } from "vitest";
import {
  createProject,
  createSession,
  getCapabilities,
  getSession,
  listProjects,
  listSessions,
  stopSession,
} from "./client";
import { RoamWSClient } from "../realtime/wsClient";

function jsonResponse(body: unknown, status = 200): Response {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json" },
  });
}

class FakeWebSocket extends EventTarget {
  static readonly CONNECTING = 0;
  static readonly OPEN = 1;
  static readonly CLOSING = 2;
  static readonly CLOSED = 3;
  static sockets: FakeWebSocket[] = [];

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
    FakeWebSocket.sockets.push(this);
  }

  send(_data: string | ArrayBufferLike | Blob | ArrayBufferView): void {}

  close(code = 1000, reason = ""): void {
    this.finish(code, reason, code === 1000);
  }

  open(): void {
    if (this.readyState !== FakeWebSocket.CONNECTING) {
      return;
    }
    this.readyState = FakeWebSocket.OPEN;
    const event = new Event("open");
    this.dispatchEvent(event);
    this.onopen?.(event);
  }

  drop(): void {
    this.finish(1006, "", false);
  }

  private finish(code: number, reason: string, wasClean: boolean): void {
    if (this.readyState === FakeWebSocket.CLOSED) {
      return;
    }
    this.readyState = FakeWebSocket.CLOSED;
    const event = new CloseEvent("close", { code, reason, wasClean });
    this.dispatchEvent(event);
    this.onclose?.(event);
  }
}

describe("workspace REST client helpers", () => {
  afterEach(() => {
    vi.restoreAllMocks();
  });

  it("getCapabilities() parses agents, providers (with models), and workspace_roots", async () => {
    const fetchMock = vi.spyOn(globalThis, "fetch").mockResolvedValueOnce(
      jsonResponse({
        agents: [
          {
            id: "claude-local",
            protocol: "claude-stream-json",
            command: "claude",
            supports_audio: true,
          },
          {
            id: "codex-cli",
            protocol: "codex-app-server",
          },
        ],
        providers: [
          {
            id: "anthropic",
            base_url: "https://api.anthropic.com",
            models: ["claude-sonnet-4-5", "claude-opus-4"],
          },
          {
            id: "ollama",
          },
        ],
        workspace_roots: ["/home/ash/code", "/tmp/work"],
        skills: [],
        forges: [],
      }),
    );

    const capabilities = await getCapabilities();

    expect(fetchMock).toHaveBeenCalledTimes(1);
    const [url, init] = fetchMock.mock.calls[0] ?? [];
    expect(url).toBe("/api/v1/capabilities");
    expect(init?.method ?? "GET").toBe("GET");

    expect(capabilities.workspace_roots).toEqual([
      "/home/ash/code",
      "/tmp/work",
    ]);
    expect(capabilities.agents).toHaveLength(2);
    expect(capabilities.agents[0]).toMatchObject({
      id: "claude-local",
      protocol: "claude-stream-json",
      command: "claude",
      supports_audio: true,
    });
    expect(capabilities.agents[1]?.id).toBe("codex-cli");
    expect(capabilities.agents[1]?.supports_audio ?? false).toBe(false);

    expect(capabilities.providers).toHaveLength(2);
    expect(capabilities.providers[0]).toMatchObject({
      id: "anthropic",
      base_url: "https://api.anthropic.com",
      models: ["claude-sonnet-4-5", "claude-opus-4"],
    });
    expect(capabilities.providers[1]?.id).toBe("ollama");
    expect(capabilities.providers[1]?.models ?? []).toEqual([]);
  });

  it("listProjects() parses { items, next_cursor } and createProject() sends path and parses { project }", async () => {
    const fetchMock = vi
      .spyOn(globalThis, "fetch")
      .mockResolvedValueOnce(
        jsonResponse({
          items: [
            {
              id: "proj-01",
              name: "roam",
              path: "/home/ash/code/roam",
              vcs_type: "git",
              forge_type: "github",
              forge_remote: "AliSaleemHasan/roam",
              updated_at: 1732784400,
            },
          ],
          next_cursor: "cur_next_1",
        }),
      )
      .mockResolvedValueOnce(
        jsonResponse(
          {
            project: {
              id: "proj-02",
              name: "demo",
              path: "/home/ash/code/demo",
              vcs_type: "git",
              updated_at: 1732784500,
            },
          },
          201,
        ),
      );

    const listed = await listProjects();
    expect(listed.next_cursor).toBe("cur_next_1");
    expect(listed.items).toHaveLength(1);
    expect(listed.items[0]).toMatchObject({
      id: "proj-01",
      name: "roam",
      path: "/home/ash/code/roam",
      vcs_type: "git",
      updated_at: 1732784400,
    });

    const created = await createProject({
      name: "demo",
      path: "/home/ash/code/demo",
      init_git: true,
    });
    expect(created.project).toMatchObject({
      id: "proj-02",
      name: "demo",
      path: "/home/ash/code/demo",
    });

    expect(fetchMock).toHaveBeenCalledTimes(2);
    const [listUrl, listInit] = fetchMock.mock.calls[0] ?? [];
    expect(listUrl).toBe("/api/v1/projects");
    expect(listInit?.method ?? "GET").toBe("GET");

    const [createUrl, createInit] = fetchMock.mock.calls[1] ?? [];
    expect(createUrl).toBe("/api/v1/projects");
    expect(createInit?.method).toBe("POST");
    expect(JSON.parse(String(createInit?.body ?? "{}"))).toEqual({
      name: "demo",
      path: "/home/ash/code/demo",
      init_git: true,
    });
  });

  it("listSessions(), createSession(), getSession(), and stopSession() use Go handler routes and JSON shapes", async () => {
    const fetchMock = vi
      .spyOn(globalThis, "fetch")
      .mockResolvedValueOnce(
        jsonResponse({
          items: [
            {
              id: "sess-01",
              project_id: "proj-01",
              agent_id: "claude-local",
              model_id: "claude-sonnet-4-5",
              worktree_path: "/tmp/wt/sess-01",
              branch: "roam/sess-01",
              status: "running",
              native_session_id: "native-1",
              updated_at: 1732784600,
            },
          ],
          next_cursor: "",
        }),
      )
      .mockResolvedValueOnce(
        jsonResponse({
          items: [],
          next_cursor: "",
        }),
      )
      .mockResolvedValueOnce(
        jsonResponse(
          {
            session: {
              id: "sess-02",
              project_id: "proj-01",
              agent_id: "claude-local",
              model_id: "claude-sonnet-4-5",
              status: "running",
              updated_at: 1732784700,
            },
          },
          201,
        ),
      )
      .mockResolvedValueOnce(
        jsonResponse({
          session: {
            id: "sess-02",
            project_id: "proj-01",
            agent_id: "claude-local",
            model_id: "claude-sonnet-4-5",
            status: "running",
            updated_at: 1732784700,
          },
          latest_checkpoint: {
            id: "cp-01",
            session_id: "sess-02",
            step_index: 3,
            summary_brief: "Updated parser",
            git_head_sha: "abc1234",
            created_at: 1732784690,
          },
          pending_permissions: [
            {
              id: "perm-01",
              tool_name: "bash",
              status: "pending",
            },
          ],
        }),
      )
      .mockResolvedValueOnce(
        jsonResponse({
          session_id: "sess-02",
          status: "stopped",
          checkpoint_id: "cp-02",
        }),
      );

    const filtered = await listSessions("proj-01");
    expect(filtered.next_cursor).toBe("");
    expect(filtered.items).toHaveLength(1);
    expect(filtered.items[0]).toMatchObject({
      id: "sess-01",
      project_id: "proj-01",
      agent_id: "claude-local",
      model_id: "claude-sonnet-4-5",
      status: "running",
    });

    const allSessions = await listSessions();
    expect(allSessions.items).toEqual([]);

    const created = await createSession({
      project_id: "proj-01",
      agent_id: "claude-local",
      model_id: "claude-sonnet-4-5",
      initial_prompt: "Fix the failing test",
    });
    expect(created.session).toMatchObject({
      id: "sess-02",
      project_id: "proj-01",
      agent_id: "claude-local",
      model_id: "claude-sonnet-4-5",
      status: "running",
    });

    const detail = await getSession("sess-02");
    expect(detail.session.id).toBe("sess-02");
    expect(detail.latest_checkpoint).toMatchObject({
      id: "cp-01",
      step_index: 3,
      summary_brief: "Updated parser",
    });
    expect(detail.pending_permissions).toEqual([
      {
        id: "perm-01",
        tool_name: "bash",
        status: "pending",
      },
    ]);

    const stopped = await stopSession("sess-02");
    expect(stopped).toEqual({
      session_id: "sess-02",
      status: "stopped",
      checkpoint_id: "cp-02",
    });

    expect(fetchMock).toHaveBeenCalledTimes(5);
    const [filteredUrl, filteredInit] = fetchMock.mock.calls[0] ?? [];
    expect(filteredUrl).toBe("/api/v1/sessions?project_id=proj-01");
    expect(filteredInit?.method ?? "GET").toBe("GET");

    const [allUrl, allInit] = fetchMock.mock.calls[1] ?? [];
    expect(allUrl).toBe("/api/v1/sessions");
    expect(allInit?.method ?? "GET").toBe("GET");

    const [createUrl, createInit] = fetchMock.mock.calls[2] ?? [];
    expect(createUrl).toBe("/api/v1/sessions");
    expect(createInit?.method).toBe("POST");
    expect(JSON.parse(String(createInit?.body ?? "{}"))).toEqual({
      project_id: "proj-01",
      agent_id: "claude-local",
      model_id: "claude-sonnet-4-5",
      initial_prompt: "Fix the failing test",
    });

    const [getUrl, getInit] = fetchMock.mock.calls[3] ?? [];
    expect(getUrl).toBe("/api/v1/sessions/sess-02");
    expect(getInit?.method ?? "GET").toBe("GET");

    const [stopUrl, stopInit] = fetchMock.mock.calls[4] ?? [];
    expect(stopUrl).toBe("/api/v1/sessions/sess-02/stop");
    expect(stopInit?.method).toBe("POST");
  });
});

describe("RoamWSClient.disconnect()", () => {
  afterEach(() => {
    vi.unstubAllGlobals();
    vi.useRealTimers();
    vi.restoreAllMocks();
  });

  it("closes the active WebSocket and cancels scheduled reconnect timers", async () => {
    FakeWebSocket.sockets = [];
    vi.useFakeTimers({
      toFake: ["setTimeout", "clearTimeout", "setInterval", "clearInterval"],
    });
    vi.stubGlobal("WebSocket", FakeWebSocket);

    const activeClient = new RoamWSClient({
      sessionId: "sess-active",
      onEvent: () => {},
    });
    activeClient.connect();
    expect(FakeWebSocket.sockets).toHaveLength(1);
    const activeSocket = FakeWebSocket.sockets[0];
    if (activeSocket === undefined) {
      throw new Error("missing active socket");
    }
    activeSocket.open();

    activeClient.disconnect();
    expect(activeSocket.readyState).toBe(FakeWebSocket.CLOSED);

    await vi.advanceTimersByTimeAsync(10_000);
    expect(FakeWebSocket.sockets).toHaveLength(1);

    const reconnectingClient = new RoamWSClient({
      sessionId: "sess-reconnecting",
      onEvent: () => {},
    });
    reconnectingClient.connect();
    expect(FakeWebSocket.sockets).toHaveLength(2);
    const droppedSocket = FakeWebSocket.sockets[1];
    if (droppedSocket === undefined) {
      throw new Error("missing reconnecting socket");
    }
    droppedSocket.open();
    droppedSocket.drop();

    reconnectingClient.disconnect();
    await vi.advanceTimersByTimeAsync(10_000);
    expect(FakeWebSocket.sockets).toHaveLength(2);
  });
});
