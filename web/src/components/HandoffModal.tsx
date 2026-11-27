import { useRef, useState, type ReactElement } from "react";
import { ApiError, apiPost } from "../api/client";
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

interface EmptyPost {
  readonly pending: boolean;
  readonly failure: string | null;
  readonly submit: () => Promise<void>;
}

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === "object" && value !== null && !Array.isArray(value);
}

function readRequiredString(
  record: Record<string, unknown>,
  field: string,
): string {
  const value = record[field];
  if (typeof value !== "string" || value.length === 0) {
    throw new Error(
      `Invalid response payload: expected non-empty string for "${field}"`,
    );
  }
  return value;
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

function sessionActionPath(sessionId: string, action: SessionAction): string {
  rejectUnsafePathId(sessionId, () => new Error("Invalid session id"));
  return `/api/v1/sessions/${sessionId}/${action}`;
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
    <p role="alert" className="text-danger">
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
  "inline-flex min-h-11 min-w-11 flex-1 items-center justify-center rounded-lg px-4 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-accent disabled:opacity-60";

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
        className={`${controlClass} border border-danger-border bg-danger-bg text-danger`}
      >
        Stop
      </button>
    </div>
  );
}

function PausedControls({
  sessionId,
  checkpointSummary,
}: {
  readonly sessionId: string;
  readonly checkpointSummary: string;
}): ReactElement {
  const resume = useEmptyPost(sessionId, "resume", parseResumeReply);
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
          className={`${controlClass} bg-accent text-accent-fg hover:bg-accent-hover`}
        >
          Resume
        </button>
        <button
          type="button"
          className={`${controlClass} border border-border bg-surface-subtle text-fg`}
        >
          Switch Model
        </button>
      </div>
    </div>
  );
}

function SessionActions(props: HandoffModalProps): ReactElement {
  switch (props.status) {
    case "running":
      return <StopControl sessionId={props.sessionId} />;
    case "paused_resumable":
      return (
        <PausedControls
          sessionId={props.sessionId}
          checkpointSummary={props.checkpointSummary}
        />
      );
    default: {
      const _exhaustive: never = props;
      return _exhaustive;
    }
  }
}

export function HandoffModal(props: HandoffModalProps): ReactElement {
  return (
    <section className="flex flex-col gap-3 rounded-xl border border-border bg-surface p-3 text-fg">
      <ActiveBadges agent={props.activeAgent} model={props.activeModel} />
      <SessionActions {...props} />
    </section>
  );
}
