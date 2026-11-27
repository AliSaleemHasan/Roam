import { useRef, useState, type ReactElement } from "react";
import { ApiError, apiPost } from "../api/client";
import { rejectUnsafePathId } from "../api/pathId";

export interface PermissionCardProps {
  readonly sessionId: string;
  readonly permissionId: string;
  readonly toolName: string;
  readonly detail: string;
}

type PermissionDecision = "allow" | "deny";

interface PermissionReply {
  readonly permissionId: string;
  readonly status: string;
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

function parsePermissionReply(data: unknown): PermissionReply {
  if (!isRecord(data)) {
    throw new Error("Invalid response payload: expected object");
  }
  return {
    permissionId: readRequiredString(data, "permission_id"),
    status: readRequiredString(data, "status"),
  };
}

function permissionPath(sessionId: string, permissionId: string): string {
  rejectUnsafePathId(sessionId, () => new Error("Invalid session id"));
  rejectUnsafePathId(permissionId, () => new Error("Invalid permission id"));
  return `/api/v1/sessions/${sessionId}/permission/${permissionId}`;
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
  return "Could not send the permission decision.";
}

export function PermissionCard({
  sessionId,
  permissionId,
  toolName,
  detail,
}: PermissionCardProps): ReactElement {
  const [pending, setPending] = useState(false);
  const [failure, setFailure] = useState<string | null>(null);
  const pendingRef = useRef(false);

  async function decide(decision: PermissionDecision): Promise<void> {
    if (pendingRef.current) {
      return;
    }
    pendingRef.current = true;
    setPending(true);
    setFailure(null);
    try {
      await apiPost(
        permissionPath(sessionId, permissionId),
        { decision },
        parsePermissionReply,
      );
    } catch (error: unknown) {
      pendingRef.current = false;
      setPending(false);
      setFailure(errorMessage(error));
    }
  }

  return (
    <article className="flex flex-col gap-3 rounded-xl border border-border bg-surface p-3 text-fg">
      <div className="min-w-0">
        <p className="break-words text-fg">{toolName}</p>
        <p className="break-words whitespace-pre-wrap text-fg-muted">{detail}</p>
      </div>
      {failure !== null ? (
        <p role="alert" className="text-danger">
          {failure}
        </p>
      ) : null}
      <div className="flex gap-2">
        <button
          type="button"
          disabled={pending}
          onClick={() => {
            void decide("allow");
          }}
          className="inline-flex min-h-11 min-w-11 flex-1 items-center justify-center rounded-lg bg-accent px-4 text-accent-fg hover:bg-accent-hover focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-accent disabled:opacity-60"
        >
          Allow
        </button>
        <button
          type="button"
          disabled={pending}
          onClick={() => {
            void decide("deny");
          }}
          className="inline-flex min-h-11 min-w-11 flex-1 items-center justify-center rounded-lg border border-danger-border bg-danger-bg px-4 text-danger focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-accent disabled:opacity-60"
        >
          Deny
        </button>
      </div>
    </article>
  );
}
