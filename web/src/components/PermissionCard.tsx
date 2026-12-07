import { useRef, useState, type ReactElement } from "react";
import { ApiError, apiPost, isRecord, readRequiredString } from "../api/client";
import { rejectUnsafePathId } from "../api/pathId";

export interface PermissionCardProps {
  readonly sessionId: string;
  readonly permissionId: string;
  readonly toolName: string;
  readonly detail: string;
  readonly onResolved?: () => void;
}

type PermissionDecision = "allow" | "deny";

interface PermissionReply {
  readonly permissionId: string;
  readonly status: string;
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
  onResolved,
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
      onResolved?.();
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
        <p role="alert" className="border-t border-border pt-3 text-sm text-fg">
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
          className="inline-flex min-h-11 min-w-11 flex-1 items-center justify-center rounded border border-fg bg-fg px-4 py-2 text-sm font-medium text-canvas motion-safe:active:scale-[0.97] focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-fg disabled:opacity-60"
        >
          Allow
        </button>
        <button
          type="button"
          disabled={pending}
          onClick={() => {
            void decide("deny");
          }}
          className="inline-flex min-h-11 min-w-11 flex-1 items-center justify-center rounded border border-border bg-canvas px-4 py-2 text-sm font-medium text-fg motion-safe:active:scale-[0.97] focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-fg disabled:opacity-60"
        >
          Deny
        </button>
      </div>
    </article>
  );
}
