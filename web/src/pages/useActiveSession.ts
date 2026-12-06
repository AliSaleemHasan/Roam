import { useCallback, useEffect, useRef, useState } from "react";
import { formatApiError, getSession } from "../api/client";
import type { AppliedServerEvent } from "../realtime/wsClient";
import type {
  PendingPermission,
  SessionDetailResponse,
} from "../types/workspace";

export interface SessionPermissionPrompt {
  readonly id: string;
  readonly toolName: string;
  readonly detail: string;
}

interface PromptState {
  readonly sessionId: string;
  readonly prompts: readonly SessionPermissionPrompt[];
}

interface LoadedDetail {
  readonly sessionId: string;
  readonly detail: SessionDetailResponse;
}

interface DetailFailure {
  readonly sessionId: string;
  readonly message: string;
}

const EMPTY_PROMPTS: PromptState = { sessionId: "", prompts: [] };

const DETAIL_STALE_MS = 15_000;
const DETAIL_GC_MS = 5 * 60_000;

interface CachedDetail {
  readonly at: number;
  readonly value: SessionDetailResponse;
}

const sessionDetailCache = new Map<string, CachedDetail>();

function readFreshDetail(sessionId: string): SessionDetailResponse | null {
  const cached = sessionDetailCache.get(sessionId);
  if (cached === undefined || Date.now() - cached.at > DETAIL_STALE_MS) {
    return null;
  }
  return cached.value;
}

function writeDetail(sessionId: string, value: SessionDetailResponse): void {
  const now = Date.now();
  sessionDetailCache.set(sessionId, { at: now, value });
  for (const [key, entry] of sessionDetailCache) {
    if (now - entry.at > DETAIL_GC_MS) {
      sessionDetailCache.delete(key);
    }
  }
}

function dropCachedPermission(sessionId: string, permissionId: string): void {
  const cached = sessionDetailCache.get(sessionId);
  if (cached === undefined) {
    return;
  }
  sessionDetailCache.set(sessionId, {
    at: cached.at,
    value: {
      ...cached.value,
      pending_permissions: cached.value.pending_permissions.filter(
        (permission) => permission.id !== permissionId,
      ),
    },
  });
}

function promptFromPermission(
  permission: PendingPermission,
): SessionPermissionPrompt | null {
  if (permission.status !== "pending") {
    return null;
  }
  const toolName = permission.tool_name;
  return {
    id: permission.id,
    toolName: toolName !== undefined && toolName.length > 0 ? toolName : "Permission",
    detail: "",
  };
}

function promptsFromDetail(
  detail: SessionDetailResponse,
): readonly SessionPermissionPrompt[] {
  const prompts: SessionPermissionPrompt[] = [];
  for (const permission of detail.pending_permissions) {
    const prompt = promptFromPermission(permission);
    if (prompt !== null) {
      prompts.push(prompt);
    }
  }
  return prompts;
}

function promptFromEvent(
  event: AppliedServerEvent,
): SessionPermissionPrompt | null {
  if (event.type !== "event.permission" || event.permission === undefined) {
    return null;
  }
  const permission = event.permission;
  const toolName = permission.toolName;
  return {
    id: permission.id,
    toolName: toolName !== undefined && toolName.length > 0 ? toolName : "Permission",
    detail: permission.prompt,
  };
}

export interface ActiveSessionPermissions {
  readonly prompts: readonly SessionPermissionPrompt[];
  readonly checkpointSummary: string | null;
  readonly loadError: string | null;
  readonly retry: () => void;
  readonly noteEvent: (event: AppliedServerEvent) => void;
  readonly dismiss: (permissionId: string) => void;
}

export function useActiveSession(sessionId: string | null): ActiveSessionPermissions {
  const [promptState, setPromptState] = useState<PromptState>(EMPTY_PROMPTS);
  const [loaded, setLoaded] = useState<LoadedDetail | null>(null);
  const [failure, setFailure] = useState<DetailFailure | null>(null);
  const [attempt, setAttempt] = useState(0);
  const sessionRef = useRef(sessionId);
  sessionRef.current = sessionId;
  const dismissedRef = useRef(new Set<string>());
  const previousIdRef = useRef<string | null>(null);

  useEffect(() => {
    if (sessionId === null) {
      previousIdRef.current = null;
      return;
    }
    const requestedId = sessionId;
    const sessionChanged = previousIdRef.current !== requestedId;
    previousIdRef.current = requestedId;
    let cancelled = false;
    if (sessionChanged) {
      dismissedRef.current = new Set();
      const cached = readFreshDetail(requestedId);
      setLoaded(cached === null ? null : { sessionId: requestedId, detail: cached });
      setPromptState({
        sessionId: requestedId,
        prompts: cached === null ? [] : promptsFromDetail(cached),
      });
    }
    setFailure(null);

    void getSession(requestedId)
      .then((next) => {
        if (cancelled) {
          return;
        }
        writeDetail(requestedId, next);
        setLoaded({ sessionId: requestedId, detail: next });
        setFailure(null);
        setPromptState((current) => {
          const fromServer = promptsFromDetail(next).filter(
            (prompt) => !dismissedRef.current.has(prompt.id),
          );
          const serverIds = new Set(fromServer.map((prompt) => prompt.id));
          const extras =
            current.sessionId === requestedId
              ? current.prompts.filter(
                  (prompt) =>
                    !serverIds.has(prompt.id) &&
                    !dismissedRef.current.has(prompt.id),
                )
              : [];
          return {
            sessionId: requestedId,
            prompts: [...fromServer, ...extras],
          };
        });
      })
      .catch((error: unknown) => {
        if (cancelled) {
          return;
        }
        setFailure({
          sessionId: requestedId,
          message: formatApiError(error, "Could not load the session."),
        });
      });

    return () => {
      cancelled = true;
    };
  }, [sessionId, attempt]);

  const retry = useCallback((): void => {
    setAttempt((current) => current + 1);
  }, []);

  const noteEvent = useCallback((event: AppliedServerEvent): void => {
    const prompt = promptFromEvent(event);
    if (prompt === null || event.sessionId !== sessionRef.current) {
      return;
    }
    if (dismissedRef.current.has(prompt.id)) {
      return;
    }
    setPromptState((current) => {
      const base = current.sessionId === event.sessionId ? current.prompts : [];
      if (base.some((item) => item.id === prompt.id)) {
        return current.sessionId === event.sessionId
          ? current
          : { sessionId: event.sessionId, prompts: base };
      }
      return { sessionId: event.sessionId, prompts: [...base, prompt] };
    });
  }, []);

  const dismiss = useCallback((permissionId: string): void => {
    dismissedRef.current.add(permissionId);
    const currentSessionId = sessionRef.current;
    if (currentSessionId !== null) {
      dropCachedPermission(currentSessionId, permissionId);
    }
    setPromptState((current) => ({
      sessionId: current.sessionId,
      prompts: current.prompts.filter((prompt) => prompt.id !== permissionId),
    }));
  }, []);

  const prompts =
    sessionId !== null && promptState.sessionId === sessionId
      ? promptState.prompts
      : EMPTY_PROMPTS.prompts;
  const checkpointSummary =
    sessionId !== null && loaded !== null && loaded.sessionId === sessionId
      ? (loaded.detail.latest_checkpoint?.summary_brief ?? "")
      : null;
  const loadError =
    sessionId !== null && failure !== null && failure.sessionId === sessionId
      ? failure.message
      : null;

  return { prompts, checkpointSummary, loadError, retry, noteEvent, dismiss };
}
