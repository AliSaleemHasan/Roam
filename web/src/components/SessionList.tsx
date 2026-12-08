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

export interface SessionProjectSelection {
  readonly id: string | null;
  readonly onSelect: (projectId: string) => void;
}

export interface SessionListProps {
  readonly projects: readonly ProjectOption[];
  readonly sessions: readonly SessionThread[];
  readonly activeSessionId?: string | null;
  readonly onSelectSession?: (sessionId: string) => void;
  readonly onDeleteSession?: (sessionId: string) => void;
  readonly projectSelection?: SessionProjectSelection;
}

export function statusLabel(status: SessionStatus): string {
  switch (status) {
    case "running":
      return "Thinking";
    case "waiting_permission":
      return "Waiting for you";
    case "paused_resumable":
      return "Paused";
    case "completed":
      return "Done";
    case "failed":
      return "Failed";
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
  onDeleteSession,
  projectSelection,
}: SessionListProps): ReactElement {
  const [storedProjectId, setStoredProjectId] = useState<string | null>(
    () => projects[0]?.id ?? null,
  );
  const [selectedByProject, setSelectedByProject] = useState<
    Readonly<Record<string, string>>
  >({});
  const activeProjectId =
    projectSelection !== undefined ? projectSelection.id : storedProjectId;
  function selectProject(projectId: string): void {
    if (projectSelection !== undefined) {
      projectSelection.onSelect(projectId);
      return;
    }
    setStoredProjectId(projectId);
  }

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
        onSelectProject={selectProject}
      />
      <ul aria-label="Sessions" className="flex list-none flex-col p-0">
        {visibleSessions.map((session) => {
          const current = session.id === currentSessionId;
          const showDelete =
            onDeleteSession !== undefined && session.id === activeSessionId;
          return (
            <li key={session.id} className="flex items-center border-b border-border">
              <button
                type="button"
                aria-current={current ? "true" : undefined}
                onClick={() => {
                  selectSession(session.id);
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
        })}
      </ul>
    </div>
  );
}
