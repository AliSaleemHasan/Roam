import { useCallback, useEffect, useRef, useState } from "react";
import { formatApiError, listSessions } from "../api/client";
import type { SessionRecord } from "../types/workspace";

export interface SessionListState {
  readonly sessions: readonly SessionRecord[];
  readonly reloadError: string | null;
  readonly reload: () => Promise<void>;
}

export function useSessionList(
  sessions: readonly SessionRecord[],
  onSessionsChanged?: (sessions: readonly SessionRecord[]) => void,
): SessionListState {
  const [override, setOverride] = useState<readonly SessionRecord[] | null>(null);
  const [reloadError, setReloadError] = useState<string | null>(null);
  const sessionsRef = useRef(sessions);
  const onChangedRef = useRef(onSessionsChanged);
  onChangedRef.current = onSessionsChanged;

  useEffect(() => {
    if (sessionsRef.current === sessions) {
      return;
    }
    sessionsRef.current = sessions;
    setOverride(null);
  }, [sessions]);

  const reload = useCallback(async (): Promise<void> => {
    try {
      const listed = await listSessions();
      setOverride(listed.items);
      setReloadError(null);
      onChangedRef.current?.(listed.items);
    } catch (error: unknown) {
      setReloadError(formatApiError(error, "Could not refresh sessions."));
    }
  }, []);

  return { sessions: override ?? sessions, reloadError, reload };
}
