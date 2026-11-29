import { useId, useState, type FormEvent, type ReactElement } from "react";
import { ApiError } from "../api/client";
import type {
  CapabilitiesResponse,
  CreateSessionRequest,
  ProjectRecord,
  SessionRecord,
} from "../types/workspace";

export interface NewSessionFormProps {
  readonly projects: readonly ProjectRecord[];
  readonly capabilities: CapabilitiesResponse | null;
  readonly onStartSession: (
    request: CreateSessionRequest,
  ) => Promise<SessionRecord>;
}

interface AgentOption {
  readonly id: string;
  readonly label: string;
  readonly models: readonly string[];
}

function agentModels(models: readonly string[] | undefined): readonly string[] {
  return Array.isArray(models) ? models : [];
}

function buildAgentOptions(
  capabilities: CapabilitiesResponse | null,
): readonly AgentOption[] {
  if (capabilities === null) {
    return [];
  }
  const seen = new Set<string>();
  const options: AgentOption[] = [];

  for (const agent of capabilities.agents) {
    if (!seen.has(agent.id)) {
      seen.add(agent.id);
      options.push({
        id: agent.id,
        label:
          agent.protocol !== undefined && agent.protocol.length > 0
            ? `${agent.id} (${agent.protocol})`
            : agent.id,
        models: agentModels(agent.models),
      });
    }
  }

  for (const provider of capabilities.providers) {
    if (!seen.has(provider.id)) {
      seen.add(provider.id);
      options.push({
        id: provider.id,
        label: provider.id,
        models: agentModels(provider.models),
      });
    }
  }

  return options;
}

function formatSubmitError(error: unknown): string {
  if (error instanceof ApiError) {
    return error.problem.detail.length > 0
      ? error.problem.detail
      : error.problem.title;
  }
  if (error instanceof Error && error.message.length > 0) {
    return error.message;
  }
  return "Could not start session.";
}

export function NewSessionForm({
  projects,
  capabilities,
  onStartSession,
}: NewSessionFormProps): ReactElement {
  const projectIdField = useId();
  const agentIdField = useId();
  const modelIdField = useId();
  const promptField = useId();

  const agentOptions = buildAgentOptions(capabilities);
  const noticeField = useId();

  const [projectId, setProjectId] = useState<string>(
    () => projects[0]?.id ?? "",
  );
  const [agentId, setAgentId] = useState<string>(
    () => agentOptions[0]?.id ?? "",
  );
  const [modelId, setModelId] = useState<string>(
    () => agentOptions[0]?.models[0] ?? "",
  );
  const [prompt, setPrompt] = useState<string>("");
  const [submitting, setSubmitting] = useState(false);
  const [submitError, setSubmitError] = useState<string | null>(null);

  const effectiveProjectId = projects.some((item) => item.id === projectId)
    ? projectId
    : (projects[0]?.id ?? "");

  const effectiveAgentId =
    agentOptions.length === 0
      ? ""
      : agentOptions.some((item) => item.id === agentId)
        ? agentId
        : (agentOptions[0]?.id ?? "");

  const selectedAgent =
    agentOptions.find((option) => option.id === effectiveAgentId) ?? null;
  const modelOptions = selectedAgent?.models ?? [];
  const effectiveModelId =
    modelOptions.length === 0
      ? ""
      : modelOptions.includes(modelId)
        ? modelId
        : (modelOptions[0] ?? "");

  const notice =
    capabilities === null
      ? null
      : agentOptions.length === 0
        ? "No agents configured."
        : modelOptions.length === 0
          ? "This agent has no models."
          : null;

  function selectAgent(nextAgentId: string): void {
    setAgentId(nextAgentId);
    const nextModels =
      agentOptions.find((option) => option.id === nextAgentId)?.models ?? [];
    setModelId(nextModels[0] ?? "");
  }

  async function handleSubmit(
    event: FormEvent<HTMLFormElement>,
  ): Promise<void> {
    event.preventDefault();
    if (
      capabilities === null ||
      effectiveAgentId.length === 0 ||
      effectiveModelId.length === 0
    ) {
      return;
    }
    if (effectiveProjectId.length === 0) {
      setSubmitError("Select a project, agent, and model.");
      return;
    }

    setSubmitting(true);
    setSubmitError(null);
    const trimmedPrompt = prompt.trim();
    try {
      await onStartSession({
        project_id: effectiveProjectId,
        agent_id: effectiveAgentId,
        model_id: effectiveModelId,
        ...(trimmedPrompt.length > 0 ? { initial_prompt: trimmedPrompt } : {}),
      });
      setPrompt("");
    } catch (err: unknown) {
      setSubmitError(formatSubmitError(err));
    } finally {
      setSubmitting(false);
    }
  }

  return (
    <form
      onSubmit={(event) => {
        void handleSubmit(event);
      }}
      className="space-y-4 rounded-2xl border border-border bg-surface p-5"
    >
      <h2 className="text-base font-semibold text-fg">Start a session</h2>

      {submitError !== null ? (
        <p
          role="alert"
          className="rounded-lg border border-danger-border bg-danger-bg px-3 py-2 text-sm text-danger"
        >
          {submitError}
        </p>
      ) : null}

      <div className="grid gap-4 sm:grid-cols-3">
        <div className="space-y-1.5">
          <label
            htmlFor={projectIdField}
            className="block text-sm font-medium text-fg"
          >
            Project
          </label>
          <select
            id={projectIdField}
            value={effectiveProjectId}
            onChange={(event) => {
              setProjectId(event.currentTarget.value);
            }}
            className="min-h-11 w-full rounded-lg border border-border bg-canvas px-3 py-2 text-sm text-fg focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-accent"
          >
            {projects.map((project) => (
              <option key={project.id} value={project.id}>
                {project.name}
              </option>
            ))}
          </select>
        </div>

        <div className="space-y-1.5">
          <label
            htmlFor={agentIdField}
            className="block text-sm font-medium text-fg"
          >
            Agent
          </label>
          <select
            id={agentIdField}
            value={effectiveAgentId}
            disabled={agentOptions.length === 0}
            onChange={(event) => {
              selectAgent(event.currentTarget.value);
            }}
            aria-describedby={
              notice === "No agents configured." ? noticeField : undefined
            }
            className="min-h-11 w-full rounded-lg border border-border bg-canvas px-3 py-2 text-sm text-fg focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-accent disabled:opacity-60"
          >
            {agentOptions.length === 0 ? <option value="" /> : null}
            {agentOptions.map((option) => (
              <option key={option.id} value={option.id}>
                {option.label}
              </option>
            ))}
          </select>
        </div>

        <div className="space-y-1.5">
          <label
            htmlFor={modelIdField}
            className="block text-sm font-medium text-fg"
          >
            Model
          </label>
          <select
            id={modelIdField}
            value={effectiveModelId}
            disabled={modelOptions.length === 0}
            onChange={(event) => {
              setModelId(event.currentTarget.value);
            }}
            aria-describedby={notice !== null ? noticeField : undefined}
            className="min-h-11 w-full rounded-lg border border-border bg-canvas px-3 py-2 text-sm text-fg focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-accent disabled:opacity-60"
          >
            {modelOptions.length === 0 ? <option value="" /> : null}
            {modelOptions.map((model) => (
              <option key={model} value={model}>
                {model}
              </option>
            ))}
          </select>
        </div>
      </div>

      {notice !== null ? (
        <p id={noticeField} className="text-sm text-fg-muted">
          {notice}
        </p>
      ) : null}

      <div className="space-y-1.5">
        <label
          htmlFor={promptField}
          className="block text-sm font-medium text-fg"
        >
          Prompt
        </label>
        <textarea
          id={promptField}
          rows={2}
          value={prompt}
          onChange={(event) => {
            setPrompt(event.currentTarget.value);
          }}
          placeholder="Describe what the agent should work on…"
          className="min-h-11 w-full rounded-lg border border-border bg-canvas px-3 py-2 text-sm text-fg placeholder:text-fg-muted focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-accent"
        />
      </div>

      <div>
        <button
          type="submit"
          disabled={
            submitting ||
            capabilities === null ||
            effectiveProjectId.length === 0 ||
            effectiveAgentId.length === 0 ||
            effectiveModelId.length === 0
          }
          className="inline-flex min-h-11 w-full items-center justify-center rounded-lg bg-accent px-4 py-2 text-sm font-medium text-accent-fg transition-colors hover:bg-accent-hover focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-accent disabled:opacity-60 sm:w-auto"
        >
          {submitting ? "Starting session…" : "Start session"}
        </button>
      </div>
    </form>
  );
}
