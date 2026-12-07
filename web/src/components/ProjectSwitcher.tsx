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
            className={`inline-flex min-h-11 min-w-11 shrink-0 items-center justify-center px-3 py-2 text-sm motion-safe:active:scale-[0.97] focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-fg ${
              selected
                ? "font-[650] text-fg underline decoration-2 underline-offset-[0.28rem]"
                : "text-fg-muted hover:text-fg hover:underline hover:decoration-2 hover:underline-offset-[0.28rem]"
            }`}
          >
            {project.name}
          </button>
        );
      })}
    </div>
  );
}
