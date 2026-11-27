import {
  act,
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import {
  HandoffModal,
  type AgentOption,
  type HandoffModalProps,
  type ModelOption,
} from "./HandoffModal";

const ACCEPT = "application/json, application/problem+json";
const UUID_V4 =
  /^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/i;
const SESSION_ID = "sess_alpha";
const CHECKPOINT_SUMMARY =
  "Token limit at step 4. Goal: add permission cards. Changed web/src/components/SessionStream.tsx.";
const NOTE = "continue from the token limit";

const claudeModel: ModelOption = {
  id: "claude-sonnet",
  label: "claude-sonnet",
};
const gptModel: ModelOption = { id: "gpt-5", label: "gpt-5" };
const claudeAgent: AgentOption = {
  id: "claude",
  label: "Claude",
  models: [claudeModel],
};
const codexAgent: AgentOption = {
  id: "codex",
  label: "Codex",
  models: [gptModel],
};
const agents: readonly AgentOption[] = [claudeAgent, codexAgent];

function pausedProps(): HandoffModalProps {
  return {
    status: "paused_resumable",
    sessionId: SESSION_ID,
    checkpointSummary: CHECKPOINT_SUMMARY,
    activeAgent: claudeAgent,
    activeModel: claudeModel,
    agents,
  };
}

function runningProps(): HandoffModalProps {
  return {
    status: "running",
    sessionId: SESSION_ID,
    activeAgent: claudeAgent,
    activeModel: claudeModel,
    agents,
  };
}

function jsonResponse(body: unknown, status = 200): Response {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json" },
  });
}

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === "object" && value !== null && !Array.isArray(value);
}

function readJsonObject(
  body: BodyInit | null | undefined,
): Record<string, unknown> {
  if (typeof body !== "string") {
    throw new Error("expected a JSON string body");
  }
  const parsed: unknown = JSON.parse(body);
  if (!isRecord(parsed)) {
    throw new Error("expected a JSON object body");
  }
  return parsed;
}

function expectEmptyJsonBody(body: BodyInit | null | undefined): void {
  if (body == null || body === "") {
    return;
  }
  expect(typeof body).toBe("string");
  if (typeof body !== "string") {
    return;
  }
  const parsed: unknown = JSON.parse(body);
  if (parsed === null) {
    return;
  }
  expect(parsed).toEqual({});
}

function expectSameOriginPost(
  url: unknown,
  init: RequestInit | undefined,
  path: string,
): void {
  expect(url).toBe(path);
  expect(init?.method).toBe("POST");
  expect(init?.credentials).toBe("same-origin");
  const headers = new Headers(init?.headers);
  expect(headers.get("Accept")).toBe(ACCEPT);
  expect(headers.get("Content-Type")).toBe("application/json");
  expect(headers.get("Idempotency-Key")).toMatch(UUID_V4);
}

describe("HandoffModal", () => {
  afterEach(() => {
    cleanup();
    vi.restoreAllMocks();
  });

  it("shows Resume and Switch Model with the checkpoint summary as soon as the session is paused_resumable", () => {
    render(<HandoffModal {...pausedProps()} />);

    expect(screen.getByRole("button", { name: /^Resume\b/i })).toBeVisible();
    expect(
      screen.getByRole("button", { name: /^Switch Model\b/i }),
    ).toBeVisible();
    expect(screen.getByText(CHECKPOINT_SUMMARY)).toBeVisible();
    expect(screen.queryByRole("button", { name: /^Stop$/ })).not.toBeInTheDocument();
  });

  it("shows a Stop button on a running session that posts once to stop", async () => {
    let release: ((response: Response) => void) | undefined;
    const fetchMock = vi.spyOn(globalThis, "fetch").mockImplementation(
      () =>
        new Promise((resolve) => {
          release = resolve;
        }),
    );

    render(<HandoffModal {...runningProps()} />);

    expect(
      screen.queryByRole("button", { name: /^Resume\b/i }),
    ).not.toBeInTheDocument();
    expect(
      screen.queryByRole("button", { name: /^Switch Model\b/i }),
    ).not.toBeInTheDocument();

    fireEvent.click(screen.getByRole("button", { name: /^Stop$/ }));

    expect(fetchMock).toHaveBeenCalledTimes(1);
    const [url, init] = fetchMock.mock.calls[0] ?? [];
    expectSameOriginPost(url, init, `/api/v1/sessions/${SESSION_ID}/stop`);
    expectEmptyJsonBody(init?.body);

    if (release === undefined) {
      throw new Error("stop did not call fetch");
    }
    const finish = release;
    await act(async () => {
      finish(
        jsonResponse({
          session_id: SESSION_ID,
          status: "paused_resumable",
          checkpoint_id: "ckpt_stop",
        }),
      );
    });
  });

  it("submits the handoff dialog with the chosen agent, model, and note, then updates the active badges", async () => {
    let release: ((response: Response) => void) | undefined;
    const fetchMock = vi.spyOn(globalThis, "fetch").mockImplementation(
      () =>
        new Promise((resolve) => {
          release = resolve;
        }),
    );

    render(<HandoffModal {...pausedProps()} />);

    expect(
      screen.getByRole("status", { name: "Active agent Claude" }),
    ).toBeVisible();
    expect(
      screen.getByRole("status", { name: "Active model claude-sonnet" }),
    ).toBeVisible();
    expect(screen.queryByRole("dialog")).not.toBeInTheDocument();

    fireEvent.click(screen.getByRole("button", { name: /^Switch Model\b/i }));

    const dialog = screen.getByRole("dialog");
    expect(dialog.tagName).toBe("DIALOG");

    const agentSelect = within(dialog).getByRole("combobox", { name: "Agent" });
    expect(within(agentSelect).getByRole("option", { name: "Codex" })).toHaveProperty(
      "value",
      "codex",
    );
    fireEvent.change(agentSelect, { target: { value: "codex" } });

    const modelSelect = within(dialog).getByRole("combobox", { name: "Model" });
    expect(within(modelSelect).getByRole("option", { name: "gpt-5" })).toHaveProperty(
      "value",
      "gpt-5",
    );
    fireEvent.change(modelSelect, { target: { value: "gpt-5" } });
    fireEvent.change(within(dialog).getByRole("textbox", { name: "Note" }), {
      target: { value: NOTE },
    });
    fireEvent.click(within(dialog).getByRole("button", { name: /^Handoff$/ }));

    expect(fetchMock).toHaveBeenCalledTimes(1);
    const [url, init] = fetchMock.mock.calls[0] ?? [];
    expectSameOriginPost(url, init, `/api/v1/sessions/${SESSION_ID}/handoff`);
    expect(readJsonObject(init?.body)).toEqual({
      target_agent_id: "codex",
      target_model_id: "gpt-5",
      note: NOTE,
    });

    if (release === undefined) {
      throw new Error("handoff did not call fetch");
    }
    const finish = release;
    await act(async () => {
      finish(
        jsonResponse(
          {
            session: {
              id: SESSION_ID,
              project_id: "proj_alpha",
              agent_id: "codex",
              model_id: "gpt-5",
              status: "running",
            },
            handoff_checkpoint_id: "ckpt_9",
          },
          202,
        ),
      );
    });

    await waitFor(() => {
      expect(
        screen.getByRole("status", { name: "Active agent Codex" }),
      ).toBeVisible();
      expect(
        screen.getByRole("status", { name: "Active model gpt-5" }),
      ).toBeVisible();
    });
    expect(
      screen.queryByRole("status", { name: "Active agent Claude" }),
    ).not.toBeInTheDocument();
    expect(
      screen.queryByRole("status", { name: "Active model claude-sonnet" }),
    ).not.toBeInTheDocument();
  });
});
