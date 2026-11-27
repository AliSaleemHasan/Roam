import type { ReactElement } from "react";

export interface ProjectOption {
  readonly id: string;
  readonly name: string;
}

export interface ProjectSwitcherProps {
  readonly projects: readonly ProjectOption[];
  readonly activeProjectId: string | null;
  readonly onSelectProject: (projectId: string) => void;
}

export function ProjectSwitcher(props: ProjectSwitcherProps): ReactElement {
  void props;
  return <></>;
}
