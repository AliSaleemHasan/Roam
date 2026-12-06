import {
  useCallback,
  useEffect,
  useRef,
  useState,
  type ReactElement,
} from "react";
import { formatApiError } from "../api/client";
import { ConnectProviderCard } from "../components/ConnectProviderCard";
import { DiffDrawer } from "../components/DiffDrawer";
import { PermissionCard } from "../components/PermissionCard";
import type { ProjectOption } from "../components/ProjectSwitcher";
import {
  SessionList,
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
import { NewSessionForm } from "./NewSessionForm";
import { PausedSessionHandoff } from "./PausedSessionHandoff";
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
  readonly onSessionsChanged?: (sessions: readonly SessionRecord[]) => void;
  readonly onRescan: () => Promise<CapabilitiesResponse>;
  readonly onConnectProvider: (
    request: ConnectProviderRequest,
  ) => Promise<ConnectProviderResponse>;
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
  onSessionsChanged,
  onRescan,
  onConnectProvider,
}: SessionsPanelProps): ReactElement {
  const [activeSessionId, setActiveSessionId] = useState<string | null>(null);
  const [events, setEvents] = useState<readonly AppliedServerEvent[]>([]);
  const [liveStatus, setLiveStatus] = useState<
    Readonly<Record<string, LiveSessionStatus>>
  >({});
  const [stopping, setStopping] = useState(false);
  const [stopError, setStopError] = useState<string | null>(null);
  const [setupOpen, setSetupOpen] = useState(false);
  const [diffOpen, setDiffOpen] = useState(false);
  const { prompts, checkpointSummary, loadError, retry, noteEvent, dismiss } =
    useActiveSession(activeSessionId);
  const noteEventRef = useRef(noteEvent);
  noteEventRef.current = noteEvent;
  const listed = useSessionList(sessions, onSessionsChanged);
  const sessionsRef = useRef(listed.sessions);
  sessionsRef.current = listed.sessions;
  const clientRef = useRef<RoamWSClient | null>(null);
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

  useEffect(() => {
    setDiffOpen(false);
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
    setActiveSessionId(sessionId);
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
    } catch (err: unknown) {
      setStopError(formatApiError(err, "Could not stop session."));
    } finally {
      setStopping(false);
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

      {hasConfiguredTarget ? (
        <div className="flex justify-end">
          <button
            type="button"
            aria-expanded={setupOpen}
            onClick={() => {
              setSetupOpen((current) => !current);
            }}
            className="inline-flex min-h-11 items-center justify-center rounded-lg border border-border bg-surface px-3.5 py-2 text-sm font-medium text-fg transition-colors hover:bg-surface-subtle focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-accent"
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

      {loading && projects.length === 0 ? (
        <div
          role="status"
          aria-live="polite"
          className="rounded-2xl border border-border bg-surface p-5 text-sm text-fg-muted"
        >
          Loading workspace…
        </div>
      ) : projects.length === 0 ? (
        <div className="rounded-2xl border border-border bg-surface p-6 text-center">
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
          onStartSession={handleStartSession}
        />
      )}

      {projects.length > 0 && listed.sessions.length > 0 ? (
        <div className="rounded-2xl border border-border bg-surface p-5">
          <h2 className="mb-3 text-base font-semibold text-fg">
            Active and recent sessions
          </h2>
          {listed.reloadError !== null ? (
            <p
              role="alert"
              className="mb-3 rounded-lg border border-danger-border bg-danger-bg px-3 py-2 text-sm text-danger"
            >
              {listed.reloadError}
            </p>
          ) : null}
          <SessionList
            projects={projectOptions}
            sessions={sessionThreads}
            activeSessionId={activeSessionId}
            onSelectSession={(sessionId) => {
              showSession(sessionId);
            }}
          />
        </div>
      ) : null}

      {activeSession !== null ? (
        <div className="space-y-4 rounded-2xl border border-border bg-surface p-5">
          <div className="flex flex-wrap items-center justify-between gap-3">
            <div className="min-w-0">
              <h2 className="truncate text-base font-semibold text-fg">
                {activeSession.agent_id} · {activeSession.model_id}
              </h2>
              <p className="font-mono text-xs text-fg-muted" aria-live="polite">
                {activeSession.id} · {displayedStatus(activeSession)}
              </p>
            </div>
            <div className="flex flex-wrap items-center gap-2">
              <button
                type="button"
                aria-expanded={diffOpen}
                onClick={() => {
                  setDiffOpen((open) => !open);
                }}
                className="inline-flex min-h-11 min-w-11 items-center justify-center rounded-lg border border-border bg-surface px-4 py-2 text-sm font-medium text-fg transition-colors hover:bg-surface-subtle focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-accent"
              >
                Diff
              </button>
              <button
                type="button"
                disabled={stopping}
                onClick={() => {
                  void handleStopSession(activeSession.id);
                }}
                className="inline-flex min-h-11 min-w-11 items-center justify-center rounded-lg border border-danger-border bg-danger-bg px-4 py-2 text-sm font-medium text-danger transition-colors focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-accent disabled:opacity-60"
              >
                {stopping ? "Stopping…" : "Stop"}
              </button>
            </div>
          </div>

          {diffOpen ? <DiffDrawer projectId={activeSession.project_id} /> : null}

          {stopError !== null ? (
            <p
              role="alert"
              className="rounded-lg border border-danger-border bg-danger-bg px-3 py-2 text-sm text-danger"
            >
              {stopError}
            </p>
          ) : null}

          {loadError !== null ? (
            <div
              role="alert"
              className="flex flex-wrap items-center justify-between gap-3 rounded-lg border border-danger-border bg-danger-bg px-3 py-2 text-sm text-danger"
            >
              <p>{loadError}</p>
              <button
                type="button"
                onClick={retry}
                className="inline-flex min-h-11 min-w-11 items-center justify-center rounded-lg border border-danger-border bg-surface px-3 py-2 text-sm font-medium text-danger focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-accent"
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

          <div className="rounded-xl border border-border bg-surface-subtle">
            <SessionStream
              key={activeSession.id}
              events={events}
              sendFrame={sendFrame}
              pty={activeProtocol === "pty"}
              className="h-96"
            />
          </div>

          <VoiceInputBar
            sessionId={activeSession.id}
            model={resolveVoiceModel(activeSession, capabilities)}
          />
        </div>
      ) : null}
    </div>
  );
}
