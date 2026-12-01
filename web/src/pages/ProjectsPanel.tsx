import { useId, useState, type FormEvent, type ReactElement } from "react";
import { ApiError, type CreateProjectRequest } from "../api/client";
import type { ProjectRecord } from "../types/workspace";

export interface ProjectsPanelProps {
  readonly workspaceRoots: readonly string[];
  readonly projects: readonly ProjectRecord[];
  readonly loading: boolean;
  readonly error: string | null;
  readonly onAddProject: (
    request: CreateProjectRequest,
  ) => Promise<ProjectRecord>;
}

function formatSubmitError(error: unknown): string {
  if (error instanceof ApiError) {
    return error.problem.detail.length > 0
      ? error.problem.detail
      : error.problem.title;
  }
  if (error instanceof Error && error.message.length > 0) {
    return error.message;
  }
  return "Could not create project.";
}

function isPathInsideShownRoot(path: string, root: string): boolean {
  return path === root || path.startsWith(`${root}/`);
}

interface MissingDirPrompt {
  readonly detail: string;
  readonly request: CreateProjectRequest;
}

export function ProjectsPanel({
  workspaceRoots,
  projects,
  loading,
  error,
  onAddProject,
}: ProjectsPanelProps): ReactElement {
  const nameId = useId();
  const pathId = useId();
  const initGitId = useId();

  const [name, setName] = useState("");
  const [path, setPath] = useState("");
  const [initGit, setInitGit] = useState(false);
  const [submitting, setSubmitting] = useState(false);
  const [submitError, setSubmitError] = useState<string | null>(null);
  const [missingDirPrompt, setMissingDirPrompt] =
    useState<MissingDirPrompt | null>(null);

  async function handleSubmit(
    event: FormEvent<HTMLFormElement>,
  ): Promise<void> {
    event.preventDefault();
    const trimmedName = name.trim();
    const trimmedPath = path.trim();
    if (trimmedName.length === 0 || trimmedPath.length === 0) {
      setMissingDirPrompt(null);
      setSubmitError("Enter both a project name and path.");
      return;
    }
    if (workspaceRoots.length === 0) {
      setMissingDirPrompt(null);
      setSubmitError(null);
      return;
    }
    const pathInsideRoot = workspaceRoots.some((root) =>
      isPathInsideShownRoot(trimmedPath, root),
    );
    if (!pathInsideRoot) {
      setMissingDirPrompt(null);
      setSubmitError("Path must be inside one of the roots shown above.");
      return;
    }

    const request: CreateProjectRequest = {
      name: trimmedName,
      path: trimmedPath,
      init_git: initGit,
    };

    setSubmitting(true);
    setSubmitError(null);
    setMissingDirPrompt(null);
    try {
      await onAddProject(request);
      setName("");
      setPath("");
      setInitGit(false);
    } catch (err: unknown) {
      if (err instanceof ApiError && err.problem.code === "DIRECTORY_NOT_FOUND") {
        setMissingDirPrompt({
          detail: formatSubmitError(err),
          request,
        });
      } else {
        setSubmitError(formatSubmitError(err));
      }
    } finally {
      setSubmitting(false);
    }
  }

  async function handleCreateMissingDir(): Promise<void> {
    if (missingDirPrompt === null) {
      return;
    }
    setSubmitting(true);
    setSubmitError(null);
    try {
      await onAddProject({
        ...missingDirPrompt.request,
        create_dir: true,
      });
      setMissingDirPrompt(null);
      setName("");
      setPath("");
      setInitGit(false);
    } catch (err: unknown) {
      setMissingDirPrompt(null);
      setSubmitError(formatSubmitError(err));
    } finally {
      setSubmitting(false);
    }
  }

  function handleCancelMissingDir(): void {
    setMissingDirPrompt(null);
    setSubmitError(null);
  }

  const pathPlaceholder =
    workspaceRoots[0] !== undefined
      ? `${workspaceRoots[0]}/my-project`
      : "/path/to/project";

  return (
    <div className="space-y-6">
      {error !== null ? (
        <div
          role="alert"
          className="rounded-xl border border-danger-border bg-danger-bg p-4 text-sm text-danger"
        >
          {error}
        </div>
      ) : null}

      {workspaceRoots.length > 0 ? (
        <div className="rounded-2xl border border-border bg-surface p-4">
          <h2 className="text-xs font-semibold tracking-wide uppercase text-fg-muted">
            Workspace roots
          </h2>
          <ul className="mt-2 flex flex-wrap gap-2 p-0 list-none">
            {workspaceRoots.map((root) => (
              <li
                key={root}
                className="rounded-lg border border-border bg-surface-subtle px-2.5 py-1 font-mono text-xs text-fg"
              >
                {root}
              </li>
            ))}
          </ul>
        </div>
      ) : null}

      <div className="rounded-2xl border border-border bg-surface p-5">
        <h2 className="text-base font-semibold text-fg">Configured projects</h2>
        {loading && projects.length === 0 ? (
          <p
            role="status"
            aria-live="polite"
            className="mt-3 text-sm text-fg-muted"
          >
            Loading projects…
          </p>
        ) : projects.length === 0 ? (
          <p className="mt-3 text-sm text-fg-muted">
            No projects yet. Add a project inside your configured workspace
            roots below.
          </p>
        ) : (
          <ul
            aria-label="Projects"
            className="mt-3 flex list-none flex-col gap-2 p-0"
          >
            {projects.map((project) => (
              <li
                key={project.id}
                className="flex flex-wrap items-center justify-between gap-2 rounded-xl border border-border bg-surface-subtle px-3 py-2.5"
              >
                <div className="min-w-0">
                  <p className="truncate text-sm font-medium text-fg">
                    {project.name}
                  </p>
                  <p className="truncate font-mono text-xs text-fg-muted">
                    {project.path}
                  </p>
                </div>
                {project.vcs_type !== undefined &&
                project.vcs_type.length > 0 ? (
                  <span className="shrink-0 rounded-full border border-border bg-surface px-2 py-0.5 text-xs font-medium text-fg-muted">
                    {project.vcs_type}
                  </span>
                ) : null}
              </li>
            ))}
          </ul>
        )}
      </div>

      <form
        onSubmit={(event) => {
          void handleSubmit(event);
        }}
        className="space-y-4 rounded-2xl border border-border bg-surface p-5"
      >
        <h2 className="text-base font-semibold text-fg">New project</h2>

        {workspaceRoots.length === 0 ? (
          <p className="text-sm text-fg-muted">
            Run <code className="font-mono">roam init</code> and choose the
            folder that should hold projects.
          </p>
        ) : null}

        {submitError !== null ? (
          <p
            role="alert"
            className="rounded-lg border border-danger-border bg-danger-bg px-3 py-2 text-sm text-danger"
          >
            {submitError}
          </p>
        ) : null}

        {missingDirPrompt !== null ? (
          <div
            role="alert"
            className="space-y-3 rounded-xl border border-danger-border bg-danger-bg p-3.5 text-sm text-danger"
          >
            <p>{missingDirPrompt.detail}</p>
            <div className="flex flex-wrap gap-2">
              <button
                type="button"
                disabled={submitting}
                onClick={() => {
                  void handleCreateMissingDir();
                }}
                className="inline-flex min-h-11 items-center justify-center rounded-lg bg-accent px-4 py-2 text-sm font-medium text-accent-fg transition-colors hover:bg-accent-hover focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-accent disabled:opacity-60"
              >
                {submitting
                  ? "Creating folder…"
                  : "Create folder & add project"}
              </button>
              <button
                type="button"
                disabled={submitting}
                onClick={handleCancelMissingDir}
                className="inline-flex min-h-11 items-center justify-center rounded-lg border border-border bg-surface px-4 py-2 text-sm font-medium text-fg transition-colors hover:bg-surface-subtle focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-accent disabled:opacity-60"
              >
                Cancel
              </button>
            </div>
          </div>
        ) : null}

        <div className="space-y-1.5">
          <label htmlFor={nameId} className="block text-sm font-medium text-fg">
            Name
          </label>
          <input
            id={nameId}
            type="text"
            value={name}
            onChange={(event) => {
              setName(event.currentTarget.value);
            }}
            placeholder="my-project"
            required
            className="min-h-11 w-full rounded-lg border border-border bg-canvas px-3 py-2 text-sm text-fg placeholder:text-fg-muted focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-accent"
          />
        </div>

        <div className="space-y-1.5">
          <label htmlFor={pathId} className="block text-sm font-medium text-fg">
            Path
          </label>
          <input
            id={pathId}
            type="text"
            value={path}
            onChange={(event) => {
              setPath(event.currentTarget.value);
              if (missingDirPrompt !== null) {
                setMissingDirPrompt(null);
              }
            }}
            placeholder={pathPlaceholder}
            required
            spellCheck={false}
            className="min-h-11 w-full rounded-lg border border-border bg-canvas px-3 py-2 font-mono text-sm text-fg placeholder:font-sans placeholder:text-fg-muted focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-accent"
          />
        </div>

        <label
          htmlFor={initGitId}
          className="inline-flex min-h-11 cursor-pointer items-center gap-2.5 text-sm text-fg"
        >
          <input
            id={initGitId}
            type="checkbox"
            checked={initGit}
            onChange={(event) => {
              setInitGit(event.currentTarget.checked);
            }}
            className="h-4 w-4 rounded border-border accent-accent focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-accent"
          />
          <span>Initialize Git repository</span>
        </label>

        <div>
          <button
            type="submit"
            disabled={submitting}
            className="inline-flex min-h-11 w-full items-center justify-center rounded-lg bg-accent px-4 py-2 text-sm font-medium text-accent-fg transition-colors hover:bg-accent-hover focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-accent disabled:opacity-60 sm:w-auto"
          >
            {submitting ? "Adding project…" : "Add project"}
          </button>
        </div>
      </form>
    </div>
  );
}
