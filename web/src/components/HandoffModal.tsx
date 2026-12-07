import { useId, useRef, useState, type ReactElement } from "react";
import { ApiError, apiPost, isRecord, readRequiredString } from "../api/client";
import { rejectUnsafePathId } from "../api/pathId";

export interface ModelOption {
  readonly id: string;
  readonly label: string;
}

export interface AgentOption {
  readonly id: string;
  readonly label: string;
  readonly models: readonly ModelOption[];
}

interface SessionControls {
  readonly sessionId: string;
  readonly activeAgent: AgentOption;
  readonly activeModel: ModelOption;
  readonly agents: readonly AgentOption[];
  readonly onSessionUpdated?: () => void;
}

export type HandoffModalProps =
  | (SessionControls & {
      readonly status: "running";
    })
  | (SessionControls & {
      readonly status: "paused_resumable";
      readonly checkpointSummary: string;
    });

type SessionAction = "resume" | "stop";

interface StopReply {
  readonly sessionId: string;
  readonly status: string;
  readonly checkpointId: string;
}

interface ResumeReply {
  readonly resumedFromCheckpointId: string;
}

interface HandoffReply {
  readonly agentId: string;
  readonly modelId: string;
}

interface ActiveSelection {
  readonly agent: AgentOption;
  readonly model: ModelOption;
}

interface EmptyPost {
  readonly pending: boolean;
  readonly failure: string | null;
  readonly submit: () => Promise<void>;
}

function parseStopReply(data: unknown): StopReply {
  if (!isRecord(data)) {
    throw new Error("Invalid response payload: expected object");
  }
  return {
    sessionId: readRequiredString(data, "session_id"),
    status: readRequiredString(data, "status"),
    checkpointId: readRequiredString(data, "checkpoint_id"),
  };
}

function parseResumeReply(data: unknown): ResumeReply {
  if (!isRecord(data)) {
    throw new Error("Invalid response payload: expected object");
  }
  return {
    resumedFromCheckpointId: readRequiredString(
      data,
      "resumed_from_checkpoint_id",
    ),
  };
}

function parseHandoffReply(data: unknown): HandoffReply {
  if (!isRecord(data)) {
    throw new Error("Invalid response payload: expected object");
  }
  const session = data["session"];
  if (!isRecord(session)) {
    throw new Error('Invalid response payload: expected object for "session"');
  }
  return {
    agentId: readRequiredString(session, "agent_id"),
    modelId: readRequiredString(session, "model_id"),
  };
}

function sessionActionPath(sessionId: string, action: SessionAction): string {
  rejectUnsafePathId(sessionId, () => new Error("Invalid session id"));
  return `/api/v1/sessions/${sessionId}/${action}`;
}

function handoffPath(sessionId: string): string {
  rejectUnsafePathId(sessionId, () => new Error("Invalid session id"));
  return `/api/v1/sessions/${sessionId}/handoff`;
}

function modelsFor(
  agents: readonly AgentOption[],
  agentId: string,
): readonly ModelOption[] {
  return agents.find((agent) => agent.id === agentId)?.models ?? [];
}

function selectionFromReply(
  agents: readonly AgentOption[],
  reply: HandoffReply,
): ActiveSelection {
  const agent = agents.find((item) => item.id === reply.agentId);
  const model = agent?.models.find((item) => item.id === reply.modelId);
  if (agent === undefined || model === undefined) {
    throw new Error("Handoff response did not match a known agent and model.");
  }
  return { agent, model };
}

function closeDialog(dialog: HTMLDialogElement | null): void {
  if (dialog === null || !dialog.open) {
    return;
  }
  if (typeof dialog.close === "function") {
    dialog.close();
    return;
  }
  dialog.open = false;
}

function openDialog(dialog: HTMLDialogElement): void {
  if (typeof dialog.showModal === "function") {
    try {
      if (!dialog.open) {
        dialog.showModal();
      }
      return;
    } catch {
      if (dialog.open) {
        return;
      }
    }
  }
  dialog.open = true;
}

function errorMessage(error: unknown): string {
  if (error instanceof ApiError) {
    return error.problem.detail.length > 0
      ? error.problem.detail
      : error.problem.title;
  }
  if (error instanceof Error && error.message.length > 0) {
    return error.message;
  }
  return "Could not update the session.";
}

function useEmptyPost<T>(
  sessionId: string,
  action: SessionAction,
  parse: (data: unknown) => T,
  onSuccess?: () => void,
): EmptyPost {
  const [pending, setPending] = useState(false);
  const [failure, setFailure] = useState<string | null>(null);
  const pendingRef = useRef(false);

  async function submit(): Promise<void> {
    if (pendingRef.current) {
      return;
    }
    pendingRef.current = true;
    setPending(true);
    setFailure(null);
    try {
      await apiPost(sessionActionPath(sessionId, action), {}, parse);
      onSuccess?.();
    } catch (error: unknown) {
      pendingRef.current = false;
      setPending(false);
      setFailure(errorMessage(error));
    }
  }

  return { pending, failure, submit };
}

function Failure({ message }: { readonly message: string | null }): ReactElement | null {
  if (message === null) {
    return null;
  }
  return (
    <p role="alert" className="border-t border-border pt-3 text-sm text-fg">
      {message}
    </p>
  );
}

function ActiveBadges({
  agent,
  model,
}: {
  readonly agent: AgentOption;
  readonly model: ModelOption;
}): ReactElement {
  const agentName = `Active agent ${agent.label}`;
  const modelName = `Active model ${model.label}`;
  return (
    <div className="flex flex-wrap gap-2">
      <p
        role="status"
        aria-label={agentName}
        className="inline-flex min-h-6 items-center rounded-full border border-border bg-surface-subtle px-3 text-fg"
      >
        {agentName}
      </p>
      <p
        role="status"
        aria-label={modelName}
        className="inline-flex min-h-6 items-center rounded-full border border-border bg-surface-subtle px-3 text-fg"
      >
        {modelName}
      </p>
    </div>
  );
}

const controlClass =
  "inline-flex min-h-11 min-w-11 flex-1 items-center justify-center rounded px-4 py-2 text-sm font-medium motion-safe:active:scale-[0.97] focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-fg disabled:opacity-60";

function StopControl({
  sessionId,
}: {
  readonly sessionId: string;
}): ReactElement {
  const stop = useEmptyPost(sessionId, "stop", parseStopReply);
  return (
    <div className="flex flex-col gap-2">
      <Failure message={stop.failure} />
      <button
        type="button"
        disabled={stop.pending}
        onClick={() => {
          void stop.submit();
        }}
        className={`${controlClass} border border-border bg-canvas text-fg`}
      >
        Stop
      </button>
    </div>
  );
}

const fieldClass =
  "min-h-11 w-full rounded border border-border bg-surface px-3 text-fg focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-fg";

function HandoffDialog({
  sessionId,
  agents,
  activeAgent,
  activeModel,
  onHandedOff,
  onSessionUpdated,
}: {
  readonly sessionId: string;
  readonly agents: readonly AgentOption[];
  readonly activeAgent: AgentOption;
  readonly activeModel: ModelOption;
  readonly onHandedOff: (selection: ActiveSelection) => void;
  readonly onSessionUpdated?: () => void;
}): ReactElement {
  const dialogRef = useRef<HTMLDialogElement>(null);
  const titleId = useId();
  const agentFieldId = useId();
  const modelFieldId = useId();
  const noteFieldId = useId();
  const [agentId, setAgentId] = useState(activeAgent.id);
  const [modelId, setModelId] = useState(activeModel.id);
  const [note, setNote] = useState("");
  const [pending, setPending] = useState(false);
  const [failure, setFailure] = useState<string | null>(null);
  const pendingRef = useRef(false);
  const models = modelsFor(agents, agentId);

  function selectAgent(nextAgentId: string): void {
    setAgentId(nextAgentId);
    const nextModels = modelsFor(agents, nextAgentId);
    if (nextModels.some((model) => model.id === modelId)) {
      return;
    }
    const first = nextModels[0];
    if (first !== undefined) {
      setModelId(first.id);
    }
  }

  async function submitHandoff(): Promise<void> {
    if (pendingRef.current) {
      return;
    }
    const agent = agents.find((item) => item.id === agentId);
    const model = agent?.models.find((item) => item.id === modelId);
    if (agent === undefined || model === undefined) {
      setFailure("Choose an agent and model.");
      return;
    }
    pendingRef.current = true;
    setPending(true);
    setFailure(null);
    try {
      const reply = await apiPost(
        handoffPath(sessionId),
        {
          target_agent_id: agent.id,
          target_model_id: model.id,
          note,
        },
        parseHandoffReply,
      );
      const selection = selectionFromReply(agents, reply);
      onHandedOff(selection);
      onSessionUpdated?.();
      closeDialog(dialogRef.current);
    } catch (error: unknown) {
      pendingRef.current = false;
      setPending(false);
      setFailure(errorMessage(error));
    }
  }

  return (
    <>
      <button
        type="button"
        onClick={() => {
          const dialog = dialogRef.current;
          if (dialog !== null) {
            openDialog(dialog);
          }
        }}
        className={`${controlClass} border border-border bg-canvas text-fg`}
      >
        Switch Model
      </button>
      <dialog
        ref={dialogRef}
        aria-labelledby={titleId}
        className="w-full max-w-md rounded border border-border bg-surface p-4 text-fg"
      >
        <form
          className="flex flex-col gap-3"
          onSubmit={(event) => {
            event.preventDefault();
            void submitHandoff();
          }}
        >
          <h2 id={titleId}>Switch model</h2>
          <div className="flex flex-col gap-1">
            <label htmlFor={agentFieldId}>Agent</label>
            <select
              id={agentFieldId}
              aria-label="Agent"
              value={agentId}
              onChange={(event) => {
                selectAgent(event.currentTarget.value);
              }}
              className={fieldClass}
            >
              {agents.map((agent) => (
                <option key={agent.id} value={agent.id}>
                  {agent.label}
                </option>
              ))}
            </select>
          </div>
          <div className="flex flex-col gap-1">
            <label htmlFor={modelFieldId}>Model</label>
            <select
              id={modelFieldId}
              aria-label="Model"
              value={modelId}
              onChange={(event) => {
                setModelId(event.currentTarget.value);
              }}
              className={fieldClass}
            >
              {models.map((model) => (
                <option key={model.id} value={model.id}>
                  {model.label}
                </option>
              ))}
            </select>
          </div>
          <div className="flex flex-col gap-1">
            <label htmlFor={noteFieldId}>Note</label>
            <textarea
              id={noteFieldId}
              aria-label="Note"
              value={note}
              onChange={(event) => {
                setNote(event.currentTarget.value);
              }}
              className={fieldClass}
            />
          </div>
          <Failure message={failure} />
          <button
            type="submit"
            disabled={pending}
            onClick={() => {
              void submitHandoff();
            }}
            className={`${controlClass} border border-fg bg-fg text-canvas`}
          >
            Handoff
          </button>
        </form>
      </dialog>
    </>
  );
}

function PausedControls({
  sessionId,
  checkpointSummary,
  agents,
  activeAgent,
  activeModel,
  onHandedOff,
  onSessionUpdated,
}: {
  readonly sessionId: string;
  readonly checkpointSummary: string;
  readonly agents: readonly AgentOption[];
  readonly activeAgent: AgentOption;
  readonly activeModel: ModelOption;
  readonly onHandedOff: (selection: ActiveSelection) => void;
  readonly onSessionUpdated?: () => void;
}): ReactElement {
  const resume = useEmptyPost(
    sessionId,
    "resume",
    parseResumeReply,
    onSessionUpdated,
  );
  return (
    <div className="flex flex-col gap-3">
      <p className="break-words whitespace-pre-wrap text-fg">
        {checkpointSummary}
      </p>
      <Failure message={resume.failure} />
      <div className="flex gap-2">
        <button
          type="button"
          disabled={resume.pending}
          onClick={() => {
            void resume.submit();
          }}
          className={`${controlClass} border border-fg bg-fg text-canvas`}
        >
          Resume
        </button>
        <HandoffDialog
          sessionId={sessionId}
          agents={agents}
          activeAgent={activeAgent}
          activeModel={activeModel}
          onHandedOff={onHandedOff}
          onSessionUpdated={onSessionUpdated}
        />
      </div>
    </div>
  );
}

function SessionActions({
  session,
  onHandedOff,
}: {
  readonly session: HandoffModalProps;
  readonly onHandedOff: (selection: ActiveSelection) => void;
}): ReactElement {
  switch (session.status) {
    case "running":
      return <StopControl sessionId={session.sessionId} />;
    case "paused_resumable":
      return (
        <PausedControls
          sessionId={session.sessionId}
          checkpointSummary={session.checkpointSummary}
          agents={session.agents}
          activeAgent={session.activeAgent}
          activeModel={session.activeModel}
          onHandedOff={onHandedOff}
          onSessionUpdated={session.onSessionUpdated}
        />
      );
    default: {
      const _exhaustive: never = session;
      return _exhaustive;
    }
  }
}

export function HandoffModal(props: HandoffModalProps): ReactElement {
  const [selection, setSelection] = useState<ActiveSelection | null>(null);
  const agent = selection?.agent ?? props.activeAgent;
  const model = selection?.model ?? props.activeModel;
  return (
    <section className="flex flex-col gap-3 rounded-xl border border-border bg-surface p-3 text-fg">
      <ActiveBadges agent={agent} model={model} />
      <SessionActions session={props} onHandedOff={setSelection} />
    </section>
  );
}
