import { useState, type ReactElement } from "react";
import { ProjectSwitcher, type ProjectOption } from "./ProjectSwitcher";

export type SessionStatus =
  | "running"
  | "waiting_permission"
  | "paused_resumable"
  | "completed"
  | "failed";

export interface SessionThread {
  readonly id: string;
  readonly projectId: string;
  readonly title: string;
  readonly status: SessionStatus;
}

export interface SessionListProps {
  readonly projects: readonly ProjectOption[];
  readonly sessions: readonly SessionThread[];
  readonly activeSessionId?: string | null;
  readonly onSelectSession?: (sessionId: string) => void;
}

function statusClass(status: SessionStatus): string {
  switch (status) {
    case "running":
    case "completed":
      return "border-success-border bg-success-bg text-success";
    case "waiting_permission":
      return "border-accent bg-surface-subtle text-accent";
    case "paused_resumable":
      return "border-border bg-surface-subtle text-fg";
    case "failed":
      return "border-danger-border bg-danger-bg text-danger";
    default: {
      const _exhaustive: never = status;
      return _exhaustive;
    }
  }
}

export function SessionList({
  projects,
  sessions,
  activeSessionId,
  onSelectSession,
}: SessionListProps): ReactElement {
  const [activeProjectId, setActiveProjectId] = useState<string | null>(
    () => projects[0]?.id ?? null,
  );
  const [selectedByProject, setSelectedByProject] = useState<
    Readonly<Record<string, string>>
  >({});

  const effectiveProjectId =
    activeProjectId !== null &&
    projects.some((project) => project.id === activeProjectId)
      ? activeProjectId
      : (projects[0]?.id ?? null);

  const visibleSessions = sessions.filter(
    (session) => session.projectId === effectiveProjectId,
  );
  const remembered =
    effectiveProjectId === null
      ? undefined
      : selectedByProject[effectiveProjectId];
  const controlled =
    activeSessionId !== undefined && activeSessionId !== null
      ? visibleSessions.find((session) => session.id === activeSessionId)?.id
      : undefined;
  const currentSessionId =
    controlled ??
    visibleSessions.find((session) => session.id === remembered)?.id ??
    visibleSessions[0]?.id ??
    null;

  function selectSession(sessionId: string): void {
    if (effectiveProjectId !== null) {
      setSelectedByProject((current) => ({
        ...current,
        [effectiveProjectId]: sessionId,
      }));
    }
    onSelectSession?.(sessionId);
  }

  return (
    <div className="flex flex-col gap-3">
      <ProjectSwitcher
        projects={projects}
        activeProjectId={effectiveProjectId}
        onSelectProject={setActiveProjectId}
      />
      <ul aria-label="Sessions" className="flex list-none flex-col gap-2 p-0">
        {visibleSessions.map((session) => {
          const current = session.id === currentSessionId;
          return (
            <li key={session.id}>
              <button
                type="button"
                aria-current={current ? "true" : undefined}
                onClick={() => {
                  selectSession(session.id);
                }}
                className={`flex min-h-11 w-full items-center justify-between gap-3 rounded-xl border px-3 py-2 text-left focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-accent ${
                  current
                    ? "border-accent bg-surface-subtle"
                    : "border-border bg-surface"
                }`}
              >
                <span className="min-w-0 truncate text-sm font-medium text-fg">
                  {session.title}
                </span>
                <span
                  className={`shrink-0 rounded-full border px-2 py-1 text-xs font-medium ${statusClass(session.status)}`}
                >
                  {session.status}
                </span>
              </button>
            </li>
          );
        })}
      </ul>
    </div>
  );
}
