import { useCallback, useEffect, useRef, useState, type ReactElement } from "react";
import type { PairResponse } from "../types/device";
import { ProjectsPanel } from "./ProjectsPanel";
import type { SessionsMenuSection } from "./SessionsMenu";
import { SessionsPanel } from "./SessionsPanel";
import { useWorkspaceData } from "./useWorkspaceData";

export type ShellSection = SessionsMenuSection;

export interface HomePageProps {
  readonly section: ShellSection;
  readonly device: PairResponse;
  readonly pairedAt?: string;
  readonly onConversationChange?: (open: boolean) => void;
  readonly onSelectSection?: (section: ShellSection) => void;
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
  onConversationChange,
  onSelectSection,
}: HomePageProps): ReactElement {
  const headingRef = useRef<HTMLHeadingElement>(null);
  const meta = SECTION_META[section];
  const workspace = useWorkspaceData();
  const [sessionOpen, setSessionOpen] = useState(false);
  const [sectionStamp, setSectionStamp] = useState(section);
  if (sectionStamp !== section) {
    setSectionStamp(section);
    setSessionOpen(false);
  }
  const conversation = section === "sessions" && sessionOpen;
  const reportConversation = useCallback(
    (open: boolean): void => {
      setSessionOpen(open);
      onConversationChange?.(open);
    },
    [onConversationChange],
  );

  useEffect(() => {
    document.title = `${meta.title} — Roam`;
    headingRef.current?.focus();
  }, [meta.title]);

  return (
    <section
      aria-labelledby={conversation ? undefined : "section-heading"}
      className={
        conversation
          ? "flex h-[calc(100dvh-1.5rem)] min-h-0 flex-col"
          : "space-y-6"
      }
    >
      {conversation ? null : (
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
            {section === "device" ? (
              <span className="text-sm text-fg">Paired</span>
            ) : (
              <span className="inline-flex items-center gap-1.5 rounded-full border border-success-border bg-success-bg px-2.5 py-1 text-xs font-medium text-success">
                <span
                  aria-hidden="true"
                  className="h-2 w-2 rounded-full bg-success"
                />
                Paired
              </span>
            )}
          </div>
          <p className="text-sm text-fg-muted">{meta.subtitle}</p>
          {section !== "device" ? (
            <p className="text-xs text-fg-muted">
              Connected as{" "}
              <span className="font-mono text-fg">{device.tailscale_user}</span>.
            </p>
          ) : null}
        </header>
      )}

      <SessionsPanel
        capabilities={workspace.capabilities}
        projects={workspace.projects}
        sessions={workspace.sessions}
        loading={workspace.loading}
        error={workspace.error}
        onStartSession={workspace.startSession}
        onEndSession={workspace.endSession}
        onDeleteSession={workspace.deleteSession}
        onSessionsChanged={workspace.replaceSessions}
        onRescan={workspace.rescan}
        onConnectProvider={workspace.connectProvider}
        onConversationChange={reportConversation}
        onSelectSection={onSelectSection}
        onOpenSessions={() => {
          onSelectSection?.("sessions");
        }}
        surface={section === "sessions" ? "page" : "menu"}
      />
      {section === "device" ? (
        <dl className="grid gap-4 border-t border-border pt-4 sm:grid-cols-2">
          <div>
            <dt className="text-sm font-medium text-fg-muted">
              Tailscale user
            </dt>
            <dd className="mt-1 font-mono text-sm text-fg">
              {device.tailscale_user}
            </dd>
          </div>
          <div>
            <dt className="text-sm font-medium text-fg-muted">Device ID</dt>
            <dd className="mt-1 font-mono text-sm text-fg">
              {device.device_id}
            </dd>
          </div>
          {pairedAt && (
            <div>
              <dt className="text-sm font-medium text-fg-muted">Paired at</dt>
              <dd className="mt-1 font-mono text-sm text-fg">{pairedAt}</dd>
            </div>
          )}
        </dl>
      ) : section === "projects" ? (
        <ProjectsPanel
          workspaceRoots={workspace.capabilities?.workspace_roots ?? []}
          projects={workspace.projects}
          loading={workspace.loading}
          error={workspace.error}
          onAddProject={workspace.addProject}
        />
      ) : null}
    </section>
  );
}
