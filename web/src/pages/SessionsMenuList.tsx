import type { ReactElement } from "react";
import { statusLabel, type SessionStatus } from "../components/SessionList";

export interface SessionsMenuRow {
  readonly id: string;
  readonly title: string;
  readonly status: SessionStatus;
  readonly projectName: string;
}

export interface SessionsMenuListProps {
  readonly rows: readonly SessionsMenuRow[];
  readonly activeSessionId: string | null;
  readonly loading: boolean;
  readonly reloadError: string | null;
  readonly onSelectSession: (sessionId: string) => void;
  readonly onDeleteSession?: (sessionId: string) => void;
}

export function SessionsMenuList({
  rows,
  activeSessionId,
  loading,
  reloadError,
  onSelectSession,
  onDeleteSession,
}: SessionsMenuListProps): ReactElement {
  const showEmpty = !loading && rows.length === 0;
  return (
    <div className="flex flex-col gap-3">
      {reloadError !== null ? (
        <p
          role="alert"
          className="rounded border border-border bg-surface px-3 py-2 text-sm text-fg"
        >
          {reloadError}
        </p>
      ) : null}
      {loading && rows.length === 0 ? (
        <div
          role="status"
          aria-live="polite"
          className="border-b border-border py-5 text-sm text-fg-muted"
        >
          Loading workspace…
        </div>
      ) : (
        <ul aria-label="Sessions" className="m-0 flex list-none flex-col p-0">
          {showEmpty ? (
            <li className="px-1 py-2 text-sm text-fg">No open sessions</li>
          ) : (
            rows.map((session) => {
              const current = session.id === activeSessionId;
              const showDelete =
                onDeleteSession !== undefined && session.id === activeSessionId;
              return (
                <li
                  key={session.id}
                  className="flex items-center border-b border-border"
                >
                  <button
                    type="button"
                    aria-current={current ? "true" : undefined}
                    onClick={() => {
                      onSelectSession(session.id);
                    }}
                    className={`flex min-h-11 ${showDelete ? "min-w-0 flex-1" : "w-full"} items-center justify-between gap-3 px-1 py-2 text-left focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-fg ${
                      current
                        ? "font-[650] text-fg underline decoration-2 underline-offset-[0.28rem]"
                        : "text-fg"
                    }`}
                  >
                    <span className="min-w-0 truncate text-sm">
                      {session.title}
                    </span>
                    <span className="shrink-0 text-sm">{session.projectName}</span>
                    <span className="shrink-0 text-sm">
                      {statusLabel(session.status)}
                    </span>
                  </button>
                  {showDelete ? (
                    <button
                      type="button"
                      onClick={() => {
                        onDeleteSession(session.id);
                      }}
                      className="inline-flex min-h-11 shrink-0 items-center justify-center px-3 py-2 text-sm font-medium text-fg focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-fg"
                    >
                      Delete session
                    </button>
                  ) : null}
                </li>
              );
            })
          )}
        </ul>
      )}
    </div>
  );
}
