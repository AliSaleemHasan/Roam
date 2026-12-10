import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import { type ReactElement } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { HomePage } from "../pages/HomePage";
import { NewSessionForm } from "../pages/NewSessionForm";
import { useWorkspaceData } from "../pages/useWorkspaceData";
import type { PairResponse } from "../types/device";
import type { CapabilitiesResponse, ProjectRecord } from "../types/workspace";
import { ConnectProviderCard } from "./ConnectProviderCard";

const DEVICE: PairResponse = {
  device_id: "dev_1",
  tailscale_user: "owner@example.com",
};

const PROJECT: ProjectRecord = {
  id: "proj_1",
  name: "roam",
  path: "/home/dev/code/roam",
};

const EMPTY_CAPABILITIES: CapabilitiesResponse = {
  agents: [],
  providers: [],
  workspace_roots: ["/home/dev/code"],
};

function jsonResponse(body: unknown, status = 200): Response {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json" },
  });
}

function problemResponse(
  status: number,
  title: string,
  detail: string,
): Response {
  return new Response(JSON.stringify({ title, detail, status }), {
    status,
    headers: { "Content-Type": "application/problem+json" },
  });
}

function readRequestUrl(input: RequestInfo | URL): string {
  if (typeof input === "string") {
    return input;
  }
  if (input instanceof URL) {
    return input.toString();
  }
  return input.url;
}

function parseJsonBody(init?: RequestInit): Record<string, unknown> {
  if (typeof init?.body !== "string") {
    throw new Error("Expected JSON string request body");
  }
  const parsed: unknown = JSON.parse(init.body);
  if (typeof parsed !== "object" || parsed === null || Array.isArray(parsed)) {
    throw new Error("Expected JSON object request body");
  }
  return parsed as Record<string, unknown>;
}

function optionTexts(select: HTMLElement): string[] {
  return within(select)
    .queryAllByRole("option")
    .map((option) => option.textContent ?? "")
    .filter((text) => text.length > 0);
}

interface StubOptions {
  readonly initialCapabilities: CapabilitiesResponse;
  readonly onRescan?: () => Response;
  readonly onConnectProvider?: (body: Record<string, unknown>) => Response;
}

function stubWorkspaceApi(options: StubOptions): {
  readonly rescanCount: () => number;
  readonly connectBodies: Record<string, unknown>[];
} {
  let scans = 0;
  const connectBodies: Record<string, unknown>[] = [];

  vi.spyOn(globalThis, "fetch").mockImplementation(async (input, init) => {
    const url = new URL(readRequestUrl(input), "http://localhost");
    const method = (init?.method ?? "GET").toUpperCase();

    if (method === "GET" && url.pathname === "/api/v1/capabilities") {
      return jsonResponse(options.initialCapabilities);
    }
    if (method === "GET" && url.pathname === "/api/v1/projects") {
      return jsonResponse({ items: [PROJECT], next_cursor: "" });
    }
    if (method === "GET" && url.pathname === "/api/v1/sessions") {
      return jsonResponse({ items: [], next_cursor: "" });
    }
    if (method === "POST" && url.pathname === "/api/v1/capabilities/rescan") {
      scans += 1;
      if (options.onRescan !== undefined) {
        return options.onRescan();
      }
      return jsonResponse(options.initialCapabilities);
    }
    if (method === "POST" && url.pathname === "/api/v1/providers") {
      const body = parseJsonBody(init);
      connectBodies.push(body);
      if (options.onConnectProvider !== undefined) {
        return options.onConnectProvider(body);
      }
      return problemResponse(502, "Not configured", "No connect handler stub.");
    }

    throw new Error(`Unexpected fetch request: ${method} ${url.pathname}`);
  });

  return {
    rescanCount: () => scans,
    connectBodies,
  };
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

function WorkspaceSetup(): ReactElement {
  const workspace = useWorkspaceData();
  if (workspace.loading || workspace.capabilities === null) {
    return <p>Loading workspace…</p>;
  }
  return (
    <>
      <ConnectProviderCard
        onRescan={workspace.rescan}
        onConnectProvider={workspace.connectProvider}
      />
      <NewSessionForm
        projects={workspace.projects}
        capabilities={workspace.capabilities}
        onStartSession={workspace.startSession}
      />
    </>
  );
}

describe("ConnectProviderCard in SessionsPanel", () => {
  let restoreModalDialog: (() => void) | null = null;

  beforeEach(() => {
    restoreModalDialog = installModalDialog();
  });

  afterEach(() => {
    cleanup();
    restoreModalDialog?.();
    restoreModalDialog = null;
    vi.restoreAllMocks();
  });

  it("shows the guided setup card when no agents or providers exist, and Scan again enables selects with exact discovered models", async () => {
    const discovered: CapabilitiesResponse = {
      agents: [
        {
          id: "claude-code",
          protocol: "acp",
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
      workspace_roots: ["/home/dev/code"],
    };

    const api = stubWorkspaceApi({
      initialCapabilities: EMPTY_CAPABILITIES,
      onRescan: () => jsonResponse(discovered),
    });

    render(<WorkspaceSetup />);

    const scanButton = await screen.findByRole("button", {
      name: /scan again/i,
    });
    expect(
      screen.getByRole("button", { name: /ollama/i }),
    ).toBeInTheDocument();
    expect(
      screen.getByRole("button", { name: /lm studio/i }),
    ).toBeInTheDocument();
    expect(
      screen.getByRole("button", { name: /custom/i }),
    ).toBeInTheDocument();

    expect(screen.getByRole("combobox", { name: "Agent" })).toBeDisabled();
    expect(screen.getByRole("combobox", { name: "Model" })).toBeDisabled();

    fireEvent.click(scanButton);

    await waitFor(() => {
      expect(api.rescanCount()).toBe(1);
    });

    const agentSelect = screen.getByRole("combobox", { name: "Agent" });
    const modelSelect = screen.getByRole("combobox", { name: "Model" });
    await waitFor(() => {
      expect(agentSelect).toBeEnabled();
      expect(modelSelect).toBeEnabled();
    });

    expect(optionTexts(modelSelect)).toEqual(["claude-sonnet-4-5"]);
    expect(optionTexts(modelSelect)).not.toContain("default");

    fireEvent.change(agentSelect, { target: { value: "ollama" } });
    expect(optionTexts(modelSelect)).toEqual([
      "qwen2.5-coder:7b",
      "llama3.2:3b",
    ]);
    expect(optionTexts(modelSelect)).not.toContain("default");
  });

  it("submits Ollama and LM Studio presets to POST /api/v1/providers, displays RFC 9457 error detail on failure, and populates exact models on success", async () => {
    const api = stubWorkspaceApi({
      initialCapabilities: EMPTY_CAPABILITIES,
      onConnectProvider: (body) => {
        if (body["base_url"] === "http://127.0.0.1:11434/v1") {
          return problemResponse(
            502,
            "Provider unreachable",
            "Could not reach Ollama at http://127.0.0.1:11434/v1. Make sure Ollama is running.",
          );
        }
        return jsonResponse({
          provider: {
            id: String(body["id"] ?? "lm-studio"),
            base_url: String(body["base_url"] ?? ""),
            models: ["qwen2.5-14b-instruct", "mistral-small-3.1"],
          },
          capabilities: {
            agents: [],
            providers: [
              {
                id: String(body["id"] ?? "lm-studio"),
                base_url: String(body["base_url"] ?? ""),
                models: ["qwen2.5-14b-instruct", "mistral-small-3.1"],
              },
            ],
            workspace_roots: ["/home/dev/code"],
          },
        });
      },
    });

    render(<WorkspaceSetup />);

    fireEvent.click(await screen.findByRole("button", { name: /ollama/i }));
    const urlInput = screen.getByLabelText<HTMLInputElement>(/url/i);
    expect(urlInput.value).toBe("http://127.0.0.1:11434/v1");

    const submitButton = screen.getByRole("button", {
      name: /^connect(\s+(server|provider|model server))?$/i,
    });
    fireEvent.click(submitButton);

    await waitFor(() => {
      expect(api.connectBodies).toHaveLength(1);
    });
    expect(api.connectBodies[0]).toMatchObject({
      base_url: "http://127.0.0.1:11434/v1",
    });

    const alert = await screen.findByRole("alert");
    expect(alert).toHaveTextContent(
      "Could not reach Ollama at http://127.0.0.1:11434/v1. Make sure Ollama is running.",
    );

    fireEvent.click(screen.getByRole("button", { name: /lm studio/i }));
    expect(urlInput.value).toBe("http://127.0.0.1:1234/v1");

    fireEvent.click(submitButton);

    await waitFor(() => {
      expect(api.connectBodies).toHaveLength(2);
    });
    expect(api.connectBodies[1]).toMatchObject({
      base_url: "http://127.0.0.1:1234/v1",
    });

    const agentSelect = screen.getByRole("combobox", { name: "Agent" });
    const modelSelect = screen.getByRole("combobox", { name: "Model" });
    await waitFor(() => {
      expect(agentSelect).toBeEnabled();
      expect(modelSelect).toBeEnabled();
    });
    expect(optionTexts(modelSelect)).toEqual([
      "qwen2.5-14b-instruct",
      "mistral-small-3.1",
    ]);
    expect(optionTexts(modelSelect)).not.toContain("default");
  });

  it("submits a Custom OpenAI-compatible URL and populates the selects with returned models", async () => {
    const api = stubWorkspaceApi({
      initialCapabilities: EMPTY_CAPABILITIES,
      onConnectProvider: (body) =>
        jsonResponse({
          provider: {
            id: String(body["id"] ?? "vllm"),
            base_url: String(body["base_url"] ?? ""),
            models: ["deepseek-r1:14b"],
          },
          capabilities: {
            agents: [],
            providers: [
              {
                id: String(body["id"] ?? "vllm"),
                base_url: String(body["base_url"] ?? ""),
                models: ["deepseek-r1:14b"],
              },
            ],
            workspace_roots: ["/home/dev/code"],
          },
        }),
    });

    render(<WorkspaceSetup />);

    fireEvent.click(await screen.findByRole("button", { name: /custom/i }));

    fireEvent.change(screen.getByLabelText(/provider id|provider name|^id$/i), {
      target: { value: "vllm" },
    });
    fireEvent.change(screen.getByLabelText(/url/i), {
      target: { value: "http://127.0.0.1:8000/v1" },
    });

    fireEvent.click(
      screen.getByRole("button", {
        name: /^connect(\s+(server|provider|model server))?$/i,
      }),
    );

    await waitFor(() => {
      expect(api.connectBodies).toHaveLength(1);
    });
    expect(api.connectBodies[0]).toMatchObject({
      id: "vllm",
      base_url: "http://127.0.0.1:8000/v1",
    });

    const modelSelect = screen.getByRole("combobox", { name: "Model" });
    await waitFor(() => {
      expect(modelSelect).toBeEnabled();
    });
    expect(optionTexts(modelSelect)).toEqual(["deepseek-r1:14b"]);
  });

  it("keeps Connect / Scan out of the Welcome menu", async () => {
    stubWorkspaceApi({
      initialCapabilities: {
        agents: [
          {
            id: "claude-code",
            protocol: "acp",
            supports_audio: false,
            models: ["claude-sonnet-4-5"],
          },
        ],
        providers: [],
        workspace_roots: ["/home/dev/code"],
      },
    });

    render(<HomePage section="sessions" device={DEVICE} />);
    fireEvent.click(await screen.findByRole("button", { name: "Menu" }));
    const dialog = await screen.findByRole("dialog", { name: "Sessions" });

    expect(
      within(dialog).queryByRole("button", { name: /connect\s*\/\s*scan/i }),
    ).not.toBeInTheDocument();
    expect(
      within(dialog).queryByRole("button", { name: /scan again/i }),
    ).not.toBeInTheDocument();
  });
});
