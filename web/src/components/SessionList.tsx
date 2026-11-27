import type { ReactElement } from "react";
import {
  ProjectSwitcher,
  type ProjectOption,
} from "./ProjectSwitcher";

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
}

export function SessionList(props: SessionListProps): ReactElement {
  void props.sessions;
  return (
    <ProjectSwitcher
      projects={props.projects}
      activeProjectId={null}
      onSelectProject={(projectId) => {
        void projectId;
      }}
    />
  );
}
