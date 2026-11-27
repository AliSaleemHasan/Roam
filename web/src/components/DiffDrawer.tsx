import { useEffect, useRef, useState, type ReactElement } from "react";
import { ApiError, apiGet } from "../api/client";

export interface DiffDrawerProps {
  readonly projectId: string;
}

interface DiffFileStat {
  readonly path: string;
  readonly additions: number;
  readonly deletions: number;
}

interface DiffHunk {
  readonly path: string;
  readonly hunk: string;
  readonly truncated: boolean;
}

type FilesState =
  | { readonly kind: "loading" }
  | { readonly kind: "error"; readonly message: string }
  | { readonly kind: "ready"; readonly files: readonly DiffFileStat[] };

type HunkState =
  | { readonly kind: "loading" }
  | { readonly kind: "error"; readonly message: string }
  | { readonly kind: "ready"; readonly hunk: DiffHunk };

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === "object" && value !== null && !Array.isArray(value);
}

function readString(
  record: Record<string, unknown>,
  field: string,
): string | null {
  const value = record[field];
  return typeof value === "string" ? value : null;
}

function readCount(
  record: Record<string, unknown>,
  field: string,
): number | null {
  const value = record[field];
  return typeof value === "number" && Number.isFinite(value) ? value : null;
}

function parseDiffStat(data: unknown): readonly DiffFileStat[] {
  if (!isRecord(data) || !Array.isArray(data["files"])) {
    throw new Error("Invalid diff stat");
  }
  return data["files"].map((entry): DiffFileStat => {
    if (!isRecord(entry)) {
      throw new Error("Invalid diff file");
    }
    const path = readString(entry, "path");
    const additions = readCount(entry, "additions");
    const deletions = readCount(entry, "deletions");
    if (
      path === null ||
      path.length === 0 ||
      additions === null ||
      deletions === null
    ) {
      throw new Error("Invalid diff file");
    }
    return { path, additions, deletions };
  });
}

function parseDiffHunk(data: unknown): DiffHunk {
  if (!isRecord(data)) {
    throw new Error("Invalid diff hunk");
  }
  const path = readString(data, "path");
  const hunk = readString(data, "hunk");
  const truncated = data["truncated"];
  if (path === null || hunk === null || typeof truncated !== "boolean") {
    throw new Error("Invalid diff hunk");
  }
  return { path, hunk, truncated };
}

const PROJECT_PATH_ID = /^[A-Za-z0-9_-]+$/;

function projectDiffPath(
  projectId: string,
  query: Readonly<Record<string, string>>,
): string {
  if (!PROJECT_PATH_ID.test(projectId)) {
    throw new Error("Invalid project id");
  }
  const search = new URLSearchParams();
  for (const [key, value] of Object.entries(query)) {
    search.set(key, value);
  }
  return `/api/v1/projects/${encodeURIComponent(projectId)}/diff?${search.toString()}`;
}

function errorMessage(error: unknown): string {
  if (error instanceof ApiError) {
    return error.problem.detail.length > 0
      ? error.problem.detail
      : error.problem.title;
  }
  if (error instanceof Error && error.message.length > 0) {
    return error.message;
  }
  return "Could not load the diff.";
}

function HunkPanel({ state }: { readonly state: HunkState | undefined }): ReactElement {
  if (state === undefined || state.kind === "loading") {
    return (
      <p role="status" className="px-3 py-2 text-sm text-fg-muted">
        Loading hunk
      </p>
    );
  }
  if (state.kind === "error") {
    return (
      <p role="alert" className="px-3 py-2 text-sm text-danger">
        {state.message}
      </p>
    );
  }
  return (
    <div className="min-w-0 max-w-full">
      <pre className="max-w-full overflow-x-auto">
        <code className="block w-max min-w-full px-3 py-2 font-mono text-sm whitespace-pre text-fg">
          {state.hunk.hunk}
        </code>
      </pre>
      {state.hunk.truncated ? (
        <p className="px-3 py-2 text-sm text-fg-muted">Truncated</p>
      ) : null}
    </div>
  );
}

export function DiffDrawer({ projectId }: DiffDrawerProps): ReactElement {
  const [files, setFiles] = useState<FilesState>({ kind: "loading" });
  const [selectedPath, setSelectedPath] = useState<string | null>(null);
  const [hunks, setHunks] = useState<Readonly<Record<string, HunkState>>>({});
  const hunksRef = useRef(hunks);
  const projectRef = useRef(projectId);
  projectRef.current = projectId;

  useEffect(() => {
    let cancelled = false;
    setSelectedPath(null);
    hunksRef.current = {};
    setHunks({});

    let statPath: string;
    try {
      statPath = projectDiffPath(projectId, { stat: "1" });
    } catch (error: unknown) {
      setFiles({ kind: "error", message: errorMessage(error) });
      return;
    }

    setFiles({ kind: "loading" });
    void apiGet(statPath, parseDiffStat)
      .then((nextFiles) => {
        if (!cancelled) {
          setFiles({ kind: "ready", files: nextFiles });
        }
      })
      .catch((error: unknown) => {
        if (!cancelled) {
          setFiles({ kind: "error", message: errorMessage(error) });
        }
      });

    return () => {
      cancelled = true;
    };
  }, [projectId]);

  function loadFile(path: string): void {
    setSelectedPath(path);
    const existing = hunksRef.current[path];
    if (existing !== undefined && existing.kind !== "error") {
      return;
    }
    let hunkPath: string;
    try {
      hunkPath = projectDiffPath(projectId, { file: path });
    } catch (error: unknown) {
      hunksRef.current = {
        ...hunksRef.current,
        [path]: { kind: "error", message: errorMessage(error) },
      };
      setHunks(hunksRef.current);
      return;
    }
    const requestedProject = projectId;
    hunksRef.current = { ...hunksRef.current, [path]: { kind: "loading" } };
    setHunks(hunksRef.current);
    void apiGet(hunkPath, parseDiffHunk)
      .then((hunk) => {
        if (projectRef.current !== requestedProject) {
          return;
        }
        hunksRef.current = {
          ...hunksRef.current,
          [path]: { kind: "ready", hunk },
        };
        setHunks(hunksRef.current);
      })
      .catch((error: unknown) => {
        if (projectRef.current !== requestedProject) {
          return;
        }
        hunksRef.current = {
          ...hunksRef.current,
          [path]: { kind: "error", message: errorMessage(error) },
        };
        setHunks(hunksRef.current);
      });
  }

  return (
    <section aria-label="Project diff" className="flex flex-col gap-2 text-fg">
      <FilesBody files={files} selectedPath={selectedPath} hunks={hunks} onOpen={loadFile} />
    </section>
  );
}

function FilesBody({
  files,
  selectedPath,
  hunks,
  onOpen,
}: {
  readonly files: FilesState;
  readonly selectedPath: string | null;
  readonly hunks: Readonly<Record<string, HunkState>>;
  readonly onOpen: (path: string) => void;
}): ReactElement {
  switch (files.kind) {
    case "loading":
      return (
        <p role="status" className="text-sm text-fg-muted">
          Loading diff
        </p>
      );
    case "error":
      return (
        <p
          role="alert"
          className="rounded-xl border border-danger-border bg-danger-bg p-3 text-sm text-danger"
        >
          {files.message}
        </p>
      );
    case "ready":
      if (files.files.length === 0) {
        return <p className="text-sm text-fg-muted">No changed files</p>;
      }
      return (
        <ul className="m-0 flex list-none flex-col gap-2 p-0">
          {files.files.map((file) => {
            const open = file.path === selectedPath;
            return (
              <li key={file.path}>
                <button
                  type="button"
                  aria-expanded={open}
                  onClick={() => {
                    onOpen(file.path);
                  }}
                  className="flex min-h-11 w-full items-center justify-between gap-3 rounded-xl border border-border bg-surface px-3 py-2 text-left focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-accent"
                >
                  <span className="min-w-0 truncate text-sm font-medium text-fg">
                    {file.path}
                  </span>
                  <span className="shrink-0 text-sm text-fg-muted">
                    {file.additions} additions, {file.deletions} deletions
                  </span>
                </button>
                {open ? <HunkPanel state={hunks[file.path]} /> : null}
              </li>
            );
          })}
        </ul>
      );
    default: {
      const _exhaustive: never = files;
      return _exhaustive;
    }
  }
}
