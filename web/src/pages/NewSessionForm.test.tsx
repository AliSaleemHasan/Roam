import { cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import type {
  CapabilitiesResponse,
  CapabilityAgent,
  CreateSessionRequest,
  ProjectRecord,
  SessionRecord,
} from "../types/workspace";
import { NewSessionForm } from "./NewSessionForm";

const PROJECT: ProjectRecord = {
  id: "proj_1",
  name: "roam",
  path: "/home/dev/roam",
};

function startSessionMock(): (
  request: CreateSessionRequest,
) => Promise<SessionRecord> {
  return vi.fn<(request: CreateSessionRequest) => Promise<SessionRecord>>();
}

function renderForm(
  capabilities: CapabilitiesResponse | null,
  onStartSession: (request: CreateSessionRequest) => Promise<SessionRecord>,
): void {
  render(
    <NewSessionForm
      projects={[PROJECT]}
      capabilities={capabilities}
      onStartSession={onStartSession}
    />,
  );
}

describe("NewSessionForm", () => {
  afterEach(() => {
    cleanup();
  });

  it("uses disabled agent and model selects when capabilities are null", () => {
    const onStartSession = startSessionMock();
    renderForm(null, onStartSession);

    expect(screen.queryByRole("textbox", { name: "Agent" })).not.toBeInTheDocument();
    expect(screen.queryByRole("textbox", { name: "Model" })).not.toBeInTheDocument();
    expect(screen.getByRole("combobox", { name: "Agent" })).toBeDisabled();
    expect(screen.getByRole("combobox", { name: "Model" })).toBeDisabled();
    expect(screen.getByRole("textbox", { name: "Prompt" })).toBeInTheDocument();

    fireEvent.click(screen.getByRole("button", { name: "Start session" }));
    expect(onStartSession).not.toHaveBeenCalled();
  });

  it("does not start a session when no agents are configured", () => {
    const onStartSession = startSessionMock();
    renderForm(
      { agents: [], providers: [], workspace_roots: [] },
      onStartSession,
    );

    expect(screen.queryByRole("textbox", { name: "Agent" })).not.toBeInTheDocument();
    expect(screen.queryByRole("textbox", { name: "Model" })).not.toBeInTheDocument();
    expect(screen.getByRole("combobox", { name: "Agent" })).toBeDisabled();
    expect(screen.getByRole("combobox", { name: "Model" })).toBeDisabled();
    expect(screen.getByText("No agents configured.")).toBeInTheDocument();
    expect(screen.getByRole("textbox", { name: "Prompt" })).toBeInTheDocument();

    fireEvent.click(screen.getByRole("button", { name: "Start session" }));
    expect(onStartSession).not.toHaveBeenCalled();
  });

  it("does not offer another provider's models when the agent has none", () => {
    const onStartSession = startSessionMock();
    const agent = {
      id: "claude-code",
      protocol: "acp",
      supports_audio: false,
      models: [],
    } as CapabilityAgent;
    renderForm(
      {
        agents: [agent],
        providers: [{ id: "anthropic", models: ["claude-sonnet-4-5"] }],
        workspace_roots: [],
      },
      onStartSession,
    );

    expect(screen.queryByRole("textbox", { name: "Model" })).not.toBeInTheDocument();
    const model = screen.getByRole("combobox", { name: "Model" });
    expect(
      within(model).queryByRole("option", { name: "claude-sonnet-4-5" }),
    ).not.toBeInTheDocument();
    expect(model).toBeDisabled();
    expect(screen.getByText("This agent has no models.")).toBeInTheDocument();
    expect(screen.getByRole("textbox", { name: "Prompt" })).toBeInTheDocument();

    fireEvent.click(screen.getByRole("button", { name: "Start session" }));
    expect(onStartSession).not.toHaveBeenCalled();
  });

  it("offers a provider that is not an agent and only that provider's models", () => {
    const onStartSession = startSessionMock();
    renderForm(
      {
        agents: [
          {
            id: "claude-code",
            protocol: "acp",
            supports_audio: false,
          },
        ],
        providers: [
          { id: "ollama", models: ["qwen", "llama"] },
          { id: "anthropic", models: ["claude-sonnet-4-5"] },
        ],
        workspace_roots: [],
      },
      onStartSession,
    );

    const agent = screen.getByRole("combobox", { name: "Agent" });
    expect(within(agent).getByRole("option", { name: "ollama" })).toHaveProperty(
      "value",
      "ollama",
    );
    fireEvent.change(agent, { target: { value: "ollama" } });

    const model = screen.getByRole("combobox", { name: "Model" });
    expect(within(model).getByRole("option", { name: "qwen" })).toBeInTheDocument();
    expect(within(model).getByRole("option", { name: "llama" })).toBeInTheDocument();
    expect(
      within(model).queryByRole("option", { name: "claude-sonnet-4-5" }),
    ).not.toBeInTheDocument();
    expect(model).toHaveValue("qwen");
    expect(screen.getByRole("textbox", { name: "Prompt" })).toBeInTheDocument();
  });

  it("changes the model options to the models the selected agent provides", () => {
    const onStartSession = startSessionMock();
    const claude = {
      id: "claude-code",
      protocol: "acp",
      supports_audio: false,
      models: ["owned-model"],
    } as CapabilityAgent;
    const codex = {
      id: "codex",
      protocol: "acp",
      supports_audio: false,
      models: ["codex-model"],
    } as CapabilityAgent;
    renderForm(
      {
        agents: [claude, codex],
        providers: [{ id: "anthropic", models: ["other-provider-model"] }],
        workspace_roots: [],
      },
      onStartSession,
    );

    const agent = screen.getByRole("combobox", { name: "Agent" });
    const model = screen.getByRole("combobox", { name: "Model" });
    expect(screen.getByRole("textbox", { name: "Prompt" })).toBeInTheDocument();
    expect(
      within(model).getByRole("option", { name: "owned-model" }),
    ).toBeInTheDocument();
    expect(
      within(model).queryByRole("option", { name: "other-provider-model" }),
    ).not.toBeInTheDocument();
    expect(model).toHaveValue("owned-model");

    fireEvent.change(agent, { target: { value: "codex" } });

    const nextModel = screen.getByRole("combobox", { name: "Model" });
    expect(
      within(nextModel).getByRole("option", { name: "codex-model" }),
    ).toBeInTheDocument();
    expect(
      within(nextModel).queryByRole("option", { name: "owned-model" }),
    ).not.toBeInTheDocument();
    expect(
      within(nextModel).queryByRole("option", { name: "other-provider-model" }),
    ).not.toBeInTheDocument();
    expect(nextModel).toHaveValue("codex-model");
  });
});
