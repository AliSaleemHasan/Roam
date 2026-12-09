import {
  useCallback,
  useEffect,
  useRef,
  useState,
  type ReactElement,
} from "react";
import { ConnectProviderCard } from "../components/ConnectProviderCard";
import { DiffDrawer } from "../components/DiffDrawer";
import { PermissionCard } from "../components/PermissionCard";
import type { ProjectOption } from "../components/ProjectSwitcher";
import {
  SessionList,
  statusLabel,
  type SessionStatus,
  type SessionThread,
} from "../components/SessionList";
import { SessionStream } from "../components/SessionStream";
import { VoiceInputBar, type VoiceModel } from "../components/VoiceInputBar";
import {
  RoamWSClient,
  type AppliedServerEvent,
} from "../realtime/wsClient";
import type {
  CapabilitiesResponse,
  ConnectProviderRequest,
  ConnectProviderResponse,
  CreateSessionRequest,
  ProjectRecord,
  SessionRecord,
  StopSessionResponse,
} from "../types/workspace";
import {
  DeleteSessionDialog,
  type DeleteSessionDialogApi,
} from "./DeleteSessionDialog";
import { NewSessionForm } from "./NewSessionForm";
import { PausedSessionHandoff } from "./PausedSessionHandoff";
import { SessionsMenu, type SessionsMenuSection } from "./SessionsMenu";
import { useActiveSession } from "./useActiveSession";
import { useSessionList } from "./useSessionList";

export interface SessionsPanelProps {
  readonly capabilities: CapabilitiesResponse | null;
  readonly projects: readonly ProjectRecord[];
  readonly sessions: readonly SessionRecord[];
  readonly loading: boolean;
  readonly error: string | null;
  readonly onStartSession: (
    request: CreateSessionRequest,
  ) => Promise<SessionRecord>;
  readonly onEndSession: (sessionId: string) => Promise<StopSessionResponse>;
  readonly onDeleteSession?: (sessionId: string) => Promise<void>;
  readonly onSessionsChanged?: (sessions: readonly SessionRecord[]) => void;
  readonly onRescan: () => Promise<CapabilitiesResponse>;
  readonly onConnectProvider: (
    request: ConnectProviderRequest,
  ) => Promise<ConnectProviderResponse>;
  readonly onConversationChange?: (open: boolean) => void;
  readonly onSelectSection?: (section: SessionsMenuSection) => void;
  readonly onOpenSessions?: () => void;
  readonly surface?: "page" | "menu";
}

function isSessionStatus(status: string): status is SessionStatus {
  switch (status) {
    case "running":
    case "waiting_permission":
    case "paused_resumable":
    case "completed":
    case "failed":
      return true;
    default:
      return false;
  }
}

function toSessionStatus(status: string): SessionStatus {
  if (isSessionStatus(status)) {
    return status;
  }
  return "paused_resumable";
}

function sessionCanStop(status: SessionStatus): boolean {
  return status === "running" || status === "waiting_permission";
}

const stopFailure = "Could not stop this session.";
const deleteFailure = "Could not delete this session.";

// A missing updated_at is older than any timestamp. Equal timestamps use the greater id.
function isNewerSession(candidate: SessionRecord, current: SessionRecord): boolean {
  const candidateAt = candidate.updated_at;
  const currentAt = current.updated_at;
  if (candidateAt !== currentAt) {
    if (candidateAt === undefined) {
      return false;
    }
    if (currentAt === undefined) {
      return true;
    }
    return candidateAt > currentAt;
  }
  return candidate.id > current.id;
}

function newestSession(sessions: readonly SessionRecord[]): SessionRecord | null {
  let best: SessionRecord | null = null;
  for (const session of sessions) {
    if (best === null || isNewerSession(session, best)) {
      best = session;
    }
  }
  return best;
}

interface LiveSessionStatus {
  readonly status: SessionStatus;
  readonly base: string;
}

function resolveVoiceModel(
  session: SessionRecord,
  capabilities: CapabilitiesResponse | null,
): VoiceModel {
  const matchedAgent = capabilities?.agents.find(
    (agent) => agent.id === session.agent_id,
  );
  return {
    id: session.model_id,
    supports_audio: matchedAgent?.supports_audio ?? false,
  };
}

export function SessionsPanel({
  capabilities,
  projects,
  sessions,
  loading,
  error,
  onStartSession,
  onEndSession,
  onDeleteSession,
  onSessionsChanged,
  onRescan,
  onConnectProvider,
  onConversationChange,
  onSelectSection,
  onOpenSessions,
  surface = "page",
}: SessionsPanelProps): ReactElement {
  const [activeSessionId, setActiveSessionId] = useState<string | null>(null);
  const [events, setEvents] = useState<readonly AppliedServerEvent[]>([]);
  const [liveStatus, setLiveStatus] = useState<
    Readonly<Record<string, LiveSessionStatus>>
  >({});
  const [stopping, setStopping] = useState(false);
  const [stopError, setStopError] = useState<string | null>(null);
  const [deleteError, setDeleteError] = useState<string | null>(null);
  const [setupOpen, setSetupOpen] = useState(false);
  const [menuExpanded, setMenuExpanded] = useState(false);
  const [catalogProjectId, setCatalogProjectId] = useState<string | null>(null);
  const [resumedVisit, setResumedVisit] = useState(false);
  const [pendingSend, setPendingSend] = useState(false);
  const [stayOnList, setStayOnList] = useState(false);
  const [startOpen, setStartOpen] = useState(false);
  const [diffOpen, setDiffOpen] = useState(false);
  const { prompts, checkpointSummary, loadError, retry, noteEvent, dismiss } =
    useActiveSession(activeSessionId);
  const noteEventRef = useRef(noteEvent);
  noteEventRef.current = noteEvent;
  const listed = useSessionList(sessions, onSessionsChanged);
  const sessionsRef = useRef(listed.sessions);
  sessionsRef.current = listed.sessions;
  const clientRef = useRef<RoamWSClient | null>(null);
  const conversationRef = useRef<HTMLDivElement>(null);
  const deleteDialogRef = useRef<DeleteSessionDialogApi | null>(null);
  const menuCloseRef = useRef<(() => void) | null>(null);
  const deleteTargetRef = useRef<string | null>(null);
  const deletingRef = useRef(false);
  const sendFrame = useCallback((payload: Record<string, unknown>): boolean => {
    const client = clientRef.current;
    if (client === null) {
      return false;
    }
    return client.sendFrame(payload);
  }, []);

  const hasConfiguredTarget =
    capabilities !== null &&
    (capabilities.agents.length > 0 || capabilities.providers.length > 0);
  const showSetupCard =
    capabilities !== null && (!hasConfiguredTarget || setupOpen);

  const activeSession =
    activeSessionId === null
      ? null
      : (listed.sessions.find((session) => session.id === activeSessionId) ??
        null);

  if (
    surface === "page" &&
    !loading &&
    error === null &&
    !stayOnList &&
    !resumedVisit
  ) {
    const newest = newestSession(listed.sessions);
    if (newest !== null) {
      setResumedVisit(true);
      if (activeSessionId === null) {
        setCatalogProjectId(newest.project_id);
        setActiveSessionId(newest.id);
      }
    }
  }

  useEffect(() => {
    setDiffOpen(false);
    setPendingSend(false);
  }, [activeSessionId]);

  useEffect(() => {
    onConversationChange?.(activeSession !== null);
  }, [activeSession, onConversationChange]);

  useEffect(() => {
    if (activeSessionId === null) {
      return;
    }
    conversationRef.current?.focus();
  }, [activeSessionId]);

  const activeProtocol =
    activeSession === null
      ? undefined
      : capabilities?.agents.find((agent) => agent.id === activeSession.agent_id)
          ?.protocol;

  useEffect(() => {
    if (activeSessionId === null) {
      setEvents([]);
      clientRef.current = null;
      return;
    }

    setEvents([]);
    const client = new RoamWSClient({
      sessionId: activeSessionId,
      onEvent: (event) => {
        setEvents((current) => [...current, event]);
        noteEventRef.current(event);
        if (event.type !== "event.status" || event.statusState === undefined) {
          return;
        }
        if (!isSessionStatus(event.statusState)) {
          return;
        }
        const nextStatus = event.statusState;
        const base =
          sessionsRef.current.find((session) => session.id === event.sessionId)
            ?.status ?? "";
        setLiveStatus((current) => {
          const previous = current[event.sessionId];
          if (
            previous !== undefined &&
            previous.status === nextStatus &&
            previous.base === base
          ) {
            return current;
          }
          return {
            ...current,
            [event.sessionId]: { status: nextStatus, base },
          };
        });
      },
    });
    clientRef.current = client;
    client.connect();

    return () => {
      client.disconnect();
      if (clientRef.current === client) {
        clientRef.current = null;
      }
    };
  }, [activeSessionId]);

  function displayedStatus(session: SessionRecord): SessionStatus {
    const live = liveStatus[session.id];
    if (live !== undefined && live.base === session.status) {
      return live.status;
    }
    return toSessionStatus(session.status);
  }

  function showSession(sessionId: string): void {
    setStopError(null);
    if (sessionId !== activeSessionId) {
      setEvents([]);
    }
    const opened = sessionsRef.current.find((session) => session.id === sessionId);
    if (opened !== undefined) {
      setCatalogProjectId(opened.project_id);
    }
    setActiveSessionId(sessionId);
    setStartOpen(false);
    onOpenSessions?.();
  }

  function leaveForSection(section: SessionsMenuSection): void {
    setActiveSessionId(null);
    if (section === "sessions") {
      setStayOnList(true);
    }
    onSelectSection?.(section);
  }

  async function handleStartSession(
    request: CreateSessionRequest,
  ): Promise<SessionRecord> {
    const created = await onStartSession(request);
    showSession(created.id);
    return created;
  }

  async function handleStopSession(sessionId: string): Promise<void> {
    setStopping(true);
    setStopError(null);
    try {
      await onEndSession(sessionId);
    } catch {
      setStopError(stopFailure);
    } finally {
      setStopping(false);
    }
  }

  function openDeleteConfirm(sessionId: string): void {
    deleteTargetRef.current = sessionId;
    setDeleteError(null);
    deleteDialogRef.current?.open();
  }

  async function handleDeleteSession(): Promise<void> {
    const sessionId = deleteTargetRef.current;
    if (
      sessionId === null ||
      onDeleteSession === undefined ||
      deletingRef.current
    ) {
      return;
    }
    deletingRef.current = true;
    menuCloseRef.current?.();
    setDeleteError(null);
    try {
      await onDeleteSession(sessionId);
      onConversationChange?.(false);
      setActiveSessionId((current) => (current === sessionId ? null : current));
    } catch {
      setDeleteError(deleteFailure);
    } finally {
      deletingRef.current = false;
    }
  }

  const projectOptions: readonly ProjectOption[] = projects.map((project) => ({
    id: project.id,
    name: project.name,
  }));

  const sessionThreads: readonly SessionThread[] = listed.sessions.map((session) => ({
    id: session.id,
    projectId: session.project_id,
    title:
      session.branch !== undefined && session.branch.length > 0
        ? `${session.agent_id} (${session.branch})`
        : `${session.agent_id} · ${session.model_id}`,
    status: displayedStatus(session),
  }));

  const sessionOpen = activeSession !== null;
  const showConversation = sessionOpen && surface !== "menu";
  const activeProject =
    activeSession === null
      ? undefined
      : projects.find((project) => project.id === activeSession.project_id);
  const showDiff = activeProject?.vcs_type === "git";
  const showStop =
    activeSession !== null && sessionCanStop(displayedStatus(activeSession));
  const openCatalogProjectId =
    catalogProjectId ?? activeSession?.project_id ?? null;
  const showPageCatalog =
    surface === "page" &&
    !showConversation &&
    !loading &&
    error === null &&
    (stayOnList || resumedVisit || listed.sessions.length === 0);

  function sessionCatalog(close: (() => void) | null): ReactElement {
    menuCloseRef.current = close;
    return (
      <>
        {loading && projects.length === 0 ? (
          <div
            role="status"
            aria-live="polite"
            className="border-b border-border py-5 text-sm text-fg-muted"
          >
            Loading workspace…
          </div>
        ) : projects.length === 0 ? (
          <div className="border-b border-border py-6">
            <p className="text-base font-medium text-fg">No projects yet</p>
            <p className="mt-1 text-sm text-fg-muted">
              Add a project in the Projects tab before starting a coding agent
              session.
            </p>
          </div>
        ) : (
          <NewSessionForm
            projects={projects}
            capabilities={capabilities}
            onStartSession={async (request) => {
              const created = await handleStartSession(request);
              close?.();
              return created;
            }}
          />
        )}

        {projects.length > 0 && listed.sessions.length > 0 ? (
          <div className="border-b border-border py-5">
            <h2 className="mb-3 text-base font-semibold text-fg">
              Active and recent sessions
            </h2>
            {listed.reloadError !== null ? (
              <p
                role="alert"
                className="mb-3 rounded border border-border bg-surface px-3 py-2 text-sm text-fg"
              >
                {listed.reloadError}
              </p>
            ) : null}
            <SessionList
              projects={projectOptions}
              sessions={sessionThreads}
              activeSessionId={activeSessionId}
              projectSelection={{
                id: openCatalogProjectId,
                onSelect: setCatalogProjectId,
              }}
              onSelectSession={(sessionId) => {
                showSession(sessionId);
                close?.();
              }}
              onDeleteSession={
                close !== null && onDeleteSession !== undefined
                  ? openDeleteConfirm
                  : undefined
              }
            />
          </div>
        ) : null}
        {activeSession !== null &&
        (showDiff ||
          showStop ||
          (displayedStatus(activeSession) === "paused_resumable" &&
            checkpointSummary !== null)) ? (
          <div className="flex flex-col gap-3 border-b border-border py-5">
            {showDiff || showStop ? (
              <div className="flex flex-wrap items-center gap-2">
                {showDiff ? (
                  <button
                    type="button"
                    aria-expanded={diffOpen}
                    onClick={() => {
                      setDiffOpen((open) => !open);
                    }}
                    className="inline-flex min-h-11 min-w-11 items-center justify-center rounded border border-border bg-surface px-4 py-2 text-sm font-medium text-fg motion-safe:active:scale-[0.97] hover:bg-surface-subtle focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-fg"
                  >
                    Diff
                  </button>
                ) : null}
                {showStop ? (
                  <button
                    type="button"
                    disabled={stopping}
                    onClick={() => {
                      void handleStopSession(activeSession.id);
                    }}
                    className="inline-flex min-h-11 min-w-11 items-center justify-center rounded border border-border bg-surface px-4 py-2 text-sm font-medium text-fg motion-safe:active:scale-[0.97] hover:bg-surface-subtle focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-fg disabled:opacity-60"
                  >
                    {stopping ? "Stopping…" : "Stop"}
                  </button>
                ) : null}
              </div>
            ) : null}
            {diffOpen && showDiff ? (
              <DiffDrawer projectId={activeSession.project_id} />
            ) : null}
            {displayedStatus(activeSession) === "paused_resumable" &&
            checkpointSummary !== null ? (
              <PausedSessionHandoff
                session={activeSession}
                capabilities={capabilities}
                checkpointSummary={checkpointSummary}
                onSessionUpdated={() => {
                  void listed.reload();
                }}
              />
            ) : null}
          </div>
        ) : null}
      </>
    );
  }

  function menuBody(close: () => void): ReactElement {
    return (
      <>
        {hasConfiguredTarget ? (
          <div className="flex justify-end">
            <button
              type="button"
              aria-expanded={setupOpen}
              onClick={() => {
                setSetupOpen((current) => !current);
              }}
              className="inline-flex min-h-11 items-center justify-center rounded border border-border bg-surface px-3.5 py-2 text-sm font-medium text-fg motion-safe:active:scale-[0.97] hover:bg-surface-subtle focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-fg"
            >
              Connect / Scan
            </button>
          </div>
        ) : null}
        {showSetupCard ? (
          <ConnectProviderCard
            onRescan={onRescan}
            onConnectProvider={onConnectProvider}
            onSuccess={() => {
              setSetupOpen(false);
            }}
          />
        ) : null}
        {sessionOpen || menuExpanded ? sessionCatalog(close) : null}
      </>
    );
  }

  // A closed dialog is display:none, so these targets stay mounted for
  // in-page session switches without exposing a list named Sessions.
  const closedTargets = (
    <div className="sr-only" inert>
      {sessionThreads.map((session) => (
        <button
          key={session.id}
          type="button"
          onClick={() => {
            showSession(session.id);
          }}
        >
          <span>{session.title}</span>
          <span>{statusLabel(session.status)}</span>
        </button>
      ))}
    </div>
  );

  return (
    <div
      className={
        showConversation
          ? "flex min-h-0 flex-1 flex-col gap-4"
          : surface === "menu"
            ? "flex justify-end"
            : "space-y-6"
      }
    >
      {error !== null && surface !== "menu" ? (
        <div
          role="alert"
          className="rounded border border-border bg-surface px-3 py-2 text-sm text-fg"
        >
          {error}
        </div>
      ) : null}

      {showConversation ? null : (
        <div className="flex justify-end">
          <SessionsMenu
            onSelectSection={leaveForSection}
            onExpandedChange={setMenuExpanded}
          >
            {(menu) => menuBody(menu.close)}
          </SessionsMenu>
        </div>
      )}

      {showPageCatalog ? (
        <div className="space-y-6">
          {listed.sessions.length === 0 && projects.length > 0 ? (
            <button
              type="button"
              onClick={() => {
                setStartOpen(true);
              }}
              className="inline-flex min-h-11 min-w-11 items-center justify-center rounded border border-border bg-surface px-4 py-2 text-sm font-medium text-fg motion-safe:active:scale-[0.97] hover:bg-surface-subtle focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-fg"
            >
              New session
            </button>
          ) : null}
          {startOpen &&
          !menuExpanded &&
          listed.sessions.length === 0 &&
          projects.length > 0 ? (
            <NewSessionForm
              projects={projects}
              capabilities={capabilities}
              onStartSession={handleStartSession}
            />
          ) : null}
          <SessionList
            projects={projectOptions}
            sessions={sessionThreads}
            activeSessionId={activeSessionId}
            projectSelection={{
              id: openCatalogProjectId,
              onSelect: setCatalogProjectId,
            }}
            onSelectSession={(sessionId) => {
              showSession(sessionId);
            }}
          />
        </div>
      ) : null}

      {showConversation ? (
        <div className="flex min-h-0 flex-1 flex-col gap-4">
          <div className="flex justify-end">
            <SessionsMenu
              closedTargets={closedTargets}
              onSelectSection={leaveForSection}
              onExpandedChange={setMenuExpanded}
            >
              {(menu) => menuBody(menu.close)}
            </SessionsMenu>
          </div>

          {stopError !== null ? (
            <p
              role="alert"
              className="rounded border border-border bg-surface px-3 py-2 text-sm text-fg"
            >
              {stopError}
            </p>
          ) : null}

          {deleteError !== null ? (
            <p
              role="alert"
              className="rounded border border-border bg-surface px-3 py-2 text-sm text-fg"
            >
              {deleteError}
            </p>
          ) : null}

          {loadError !== null ? (
            <div
              role="alert"
              className="flex flex-wrap items-center justify-between gap-3 rounded border border-border bg-surface px-3 py-2 text-sm text-fg"
            >
              <p>{loadError}</p>
              <button
                type="button"
                onClick={retry}
                className="inline-flex min-h-11 min-w-11 items-center justify-center rounded border border-border bg-surface-subtle px-3 py-2 text-sm font-medium text-fg motion-safe:active:scale-[0.97] focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-fg"
              >
                Try again
              </button>
            </div>
          ) : null}

          {prompts.length > 0 ? (
            <ul className="m-0 flex list-none flex-col gap-3 p-0">
              {prompts.map((prompt) => (
                <li key={prompt.id}>
                  <PermissionCard
                    sessionId={activeSession.id}
                    permissionId={prompt.id}
                    toolName={prompt.toolName}
                    detail={prompt.detail}
                    onResolved={() => {
                      dismiss(prompt.id);
                    }}
                  />
                </li>
              ))}
            </ul>
          ) : null}

          <div
            ref={conversationRef}
            tabIndex={-1}
            className="min-h-0 flex-1 focus:outline-none"
          >
            <SessionStream
              key={activeSession.id}
              events={events}
              sendFrame={sendFrame}
              pty={activeProtocol === "pty"}
              status={displayedStatus(activeSession)}
              pendingSend={pendingSend}
              className="h-full min-h-0"
            />
          </div>

          <VoiceInputBar
            sessionId={activeSession.id}
            model={resolveVoiceModel(activeSession, capabilities)}
            onSendingChange={setPendingSend}
          />
          <DeleteSessionDialog
            apiRef={deleteDialogRef}
            onConfirm={() => {
              void handleDeleteSession();
            }}
          />
        </div>
      ) : null}
    </div>
  );
}
