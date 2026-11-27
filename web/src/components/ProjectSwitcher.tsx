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

export function ProjectSwitcher({
  projects,
  activeProjectId,
  onSelectProject,
}: ProjectSwitcherProps): ReactElement {
  return (
    <div
      role="tablist"
      aria-label="Projects"
      className="flex gap-2 overflow-x-auto"
    >
      {projects.map((project) => {
        const selected = project.id === activeProjectId;
        return (
          <button
            key={project.id}
            type="button"
            role="tab"
            aria-selected={selected}
            onClick={() => {
              onSelectProject(project.id);
            }}
            className={`inline-flex min-h-11 min-w-11 shrink-0 items-center justify-center rounded-full px-4 text-sm font-medium focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-accent ${
              selected
                ? "bg-accent text-accent-fg"
                : "bg-surface-subtle text-fg"
            }`}
          >
            {project.name}
          </button>
        );
      })}
    </div>
  );
}
