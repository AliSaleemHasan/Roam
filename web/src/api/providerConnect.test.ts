import { afterEach, describe, expect, it, vi } from "vitest";
import { ApiError, connectProvider, rescanCapabilities } from "./client";

function jsonResponse(body: unknown, status = 200): Response {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json" },
  });
}

function problemResponse(
  problem: {
    readonly type?: string;
    readonly title: string;
    readonly status: number;
    readonly detail: string;
    readonly code?: string;
    readonly request_id?: string;
  },
): Response {
  return new Response(JSON.stringify(problem), {
    status: problem.status,
    headers: { "Content-Type": "application/problem+json" },
  });
}

describe("provider connect & capabilities rescan client helpers", () => {
  afterEach(() => {
    vi.restoreAllMocks();
  });

  it("rescanCapabilities() sends POST /api/v1/capabilities/rescan and parses discovered agents and providers", async () => {
    const fetchMock = vi.spyOn(globalThis, "fetch").mockResolvedValueOnce(
      jsonResponse({
        agents: [
          {
            id: "claude-code",
            protocol: "acp",
            command: "claude",
            supports_audio: false,
            models: ["claude-sonnet-4-5"],
          },
        ],
        providers: [
          {
            id: "ollama",
            base_url: "http://127.0.0.1:11434/v1",
            models: ["qwen2.5-coder:7b", "llama3.2:3b"],
          },
        ],
        skills: [],
        workspace_roots: ["/home/dev/code"],
      }),
    );

    const capabilities = await rescanCapabilities();

    expect(fetchMock).toHaveBeenCalledTimes(1);
    const [url, init] = fetchMock.mock.calls[0] ?? [];
    expect(url).toBe("/api/v1/capabilities/rescan");
    expect(init?.method).toBe("POST");

    expect(capabilities.agents).toEqual([
      {
        id: "claude-code",
        protocol: "acp",
        command: "claude",
        supports_audio: false,
        models: ["claude-sonnet-4-5"],
      },
    ]);
    expect(capabilities.providers).toEqual([
      {
        id: "ollama",
        base_url: "http://127.0.0.1:11434/v1",
        models: ["qwen2.5-coder:7b", "llama3.2:3b"],
      },
    ]);
    expect(capabilities.workspace_roots).toEqual(["/home/dev/code"]);
  });

  it("connectProvider() sends POST /api/v1/providers with JSON body and returns { provider, capabilities }", async () => {
    const fetchMock = vi.spyOn(globalThis, "fetch").mockResolvedValueOnce(
      jsonResponse({
        provider: {
          id: "ollama",
          base_url: "http://127.0.0.1:11434/v1",
          models: ["qwen2.5-coder:7b", "deepseek-r1:8b"],
        },
        capabilities: {
          agents: [],
          providers: [
            {
              id: "ollama",
              base_url: "http://127.0.0.1:11434/v1",
              models: ["qwen2.5-coder:7b", "deepseek-r1:8b"],
            },
          ],
          skills: [],
          workspace_roots: ["/home/dev/code"],
        },
      }),
    );

    const result = await connectProvider({
      id: "ollama",
      base_url: "http://127.0.0.1:11434/v1",
      api_key_env: "OLLAMA_API_KEY",
      supports_audio: false,
    });

    expect(fetchMock).toHaveBeenCalledTimes(1);
    const [url, init] = fetchMock.mock.calls[0] ?? [];
    expect(url).toBe("/api/v1/providers");
    expect(init?.method).toBe("POST");
    expect(JSON.parse(String(init?.body ?? "{}"))).toEqual({
      id: "ollama",
      base_url: "http://127.0.0.1:11434/v1",
      api_key_env: "OLLAMA_API_KEY",
      supports_audio: false,
    });

    expect(result.provider).toEqual({
      id: "ollama",
      base_url: "http://127.0.0.1:11434/v1",
      models: ["qwen2.5-coder:7b", "deepseek-r1:8b"],
    });
    expect(result.capabilities.providers).toHaveLength(1);
    expect(result.capabilities.providers[0]?.models).toEqual([
      "qwen2.5-coder:7b",
      "deepseek-r1:8b",
    ]);
  });

  it("connectProvider() surfaces RFC 9457 problem+json detail in ApiError on failure", async () => {
    vi.spyOn(globalThis, "fetch").mockResolvedValueOnce(
      problemResponse({
        title: "Provider unreachable",
        detail:
          "Could not connect to http://127.0.0.1:11434/v1. Start Ollama and try again.",
        status: 502,
      }),
    );

    let caught: unknown;
    try {
      await connectProvider({
        id: "ollama",
        base_url: "http://127.0.0.1:11434/v1",
      });
    } catch (error) {
      caught = error;
    }

    expect(caught).toBeInstanceOf(ApiError);
    if (caught instanceof ApiError) {
      expect(caught.status).toBe(502);
      expect(caught.problem.title).toBe("Provider unreachable");
      expect(caught.problem.detail).toBe(
        "Could not connect to http://127.0.0.1:11434/v1. Start Ollama and try again.",
      );
      expect(caught.message).toContain("Start Ollama and try again.");
    }
  });
});
