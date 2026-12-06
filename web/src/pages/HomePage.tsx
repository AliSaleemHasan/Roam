import { useEffect, useRef, type ReactElement } from "react";
import type { PairResponse } from "../types/device";
import { ProjectsPanel } from "./ProjectsPanel";
import { SessionsPanel } from "./SessionsPanel";
import { useWorkspaceData } from "./useWorkspaceData";

export type ShellSection = "sessions" | "projects" | "device";

export interface HomePageProps {
  readonly section: ShellSection;
  readonly device: PairResponse;
  readonly pairedAt?: string;
}

const SECTION_META: Record<
  ShellSection,
  { readonly title: string; readonly subtitle: string }
> = {
  sessions: {
    title: "Sessions",
    subtitle: "Active and paused local coding agent threads appear here.",
  },
  projects: {
    title: "Projects",
    subtitle: "Repositories inside your configured workspace roots.",
  },
  device: {
    title: "Device",
    subtitle: "Current paired browser session and Tailscale identity.",
  },
};

export function HomePage({
  section,
  device,
  pairedAt,
}: HomePageProps): ReactElement {
  const headingRef = useRef<HTMLHeadingElement>(null);
  const meta = SECTION_META[section];
  const workspace = useWorkspaceData();

  useEffect(() => {
    document.title = `${meta.title} — Roam`;
    headingRef.current?.focus();
  }, [meta.title]);

  return (
    <section aria-labelledby="section-heading" className="space-y-6">
      <header className="space-y-1">
        <div className="flex items-center justify-between gap-3">
          <h1
            id="section-heading"
            ref={headingRef}
            tabIndex={-1}
            className="text-2xl font-semibold tracking-tight text-fg focus:outline-none"
          >
            {meta.title}
          </h1>
          <span className="inline-flex items-center gap-1.5 rounded-full border border-success-border bg-success-bg px-2.5 py-1 text-xs font-medium text-success">
            <span
              aria-hidden="true"
              className="h-2 w-2 rounded-full bg-success"
            />
            Paired
          </span>
        </div>
        <p className="text-sm text-fg-muted">{meta.subtitle}</p>
        {section !== "device" ? (
          <p className="text-xs text-fg-muted">
            Connected as{" "}
            <span className="font-mono text-fg">{device.tailscale_user}</span>.
          </p>
        ) : null}
      </header>

      {section === "device" ? (
        <div className="rounded-2xl border border-border bg-surface p-5">
          <dl className="grid gap-4 sm:grid-cols-2">
            <div>
              <dt className="text-xs font-medium uppercase tracking-wide text-fg-muted">
                Tailscale user
              </dt>
              <dd className="mt-1 font-mono text-sm text-fg">
                {device.tailscale_user}
              </dd>
            </div>
            <div>
              <dt className="text-xs font-medium uppercase tracking-wide text-fg-muted">
                Device ID
              </dt>
              <dd className="mt-1 font-mono text-sm text-fg">
                {device.device_id}
              </dd>
            </div>
            {pairedAt && (
              <div>
                <dt className="text-xs font-medium uppercase tracking-wide text-fg-muted">
                  Paired at
                </dt>
                <dd className="mt-1 font-mono text-sm text-fg">{pairedAt}</dd>
              </div>
            )}
          </dl>
        </div>
      ) : section === "projects" ? (
        <ProjectsPanel
          workspaceRoots={workspace.capabilities?.workspace_roots ?? []}
          projects={workspace.projects}
          loading={workspace.loading}
          error={workspace.error}
          onAddProject={workspace.addProject}
        />
      ) : (
        <SessionsPanel
          capabilities={workspace.capabilities}
          projects={workspace.projects}
          sessions={workspace.sessions}
          loading={workspace.loading}
          error={workspace.error}
          onStartSession={workspace.startSession}
          onEndSession={workspace.endSession}
          onSessionsChanged={workspace.replaceSessions}
          onRescan={workspace.rescan}
          onConnectProvider={workspace.connectProvider}
        />
      )}
    </section>
  );
}
