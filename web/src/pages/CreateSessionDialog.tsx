import {
  useCallback,
  useEffect,
  useRef,
  useState,
  type ReactElement,
  type RefObject,
} from "react";
import { ConnectProviderCard } from "../components/ConnectProviderCard";
import type {
  CapabilitiesResponse,
  ConnectProviderRequest,
  ConnectProviderResponse,
  CreateSessionRequest,
  ProjectRecord,
  SessionRecord,
} from "../types/workspace";
import { NewSessionForm } from "./NewSessionForm";
import { PausedSessionHandoff } from "./PausedSessionHandoff";

const CONTROL_CLASS =
  "inline-flex min-h-11 min-w-11 items-center justify-center rounded border border-border bg-canvas px-4 py-2 text-sm font-medium text-fg motion-safe:active:scale-[0.97] focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-fg";

const CONNECT_CLASS =
  "inline-flex min-h-11 items-center justify-center rounded border border-border bg-surface px-3.5 py-2 text-sm font-medium text-fg motion-safe:active:scale-[0.97] hover:bg-surface-subtle focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-fg";

export interface CreateSessionDialogApi {
  readonly open: () => void;
  readonly close: () => void;
}

export interface PausedSessionSwitch {
  readonly session: SessionRecord;
  readonly checkpointSummary: string;
}

export interface CreateSessionDialogProps {
  readonly apiRef: RefObject<CreateSessionDialogApi | null>;
  readonly projects: readonly ProjectRecord[];
  readonly capabilities: CapabilitiesResponse | null;
  readonly onStartSession: (
    request: CreateSessionRequest,
  ) => Promise<SessionRecord>;
  readonly onRescan: () => Promise<CapabilitiesResponse>;
  readonly onConnectProvider: (
    request: ConnectProviderRequest,
  ) => Promise<ConnectProviderResponse>;
  readonly pausedSession: PausedSessionSwitch | null;
  readonly onSessionUpdated: () => void;
}

export function CreateSessionDialog({
  apiRef,
  projects,
  capabilities,
  onStartSession,
  onRescan,
  onConnectProvider,
  pausedSession,
  onSessionUpdated,
}: CreateSessionDialogProps): ReactElement {
  const dialogRef = useRef<HTMLDialogElement>(null);
  const [shown, setShown] = useState(false);
  const [setupOpen, setSetupOpen] = useState(false);
  const hasConfiguredTarget =
    capabilities !== null &&
    (capabilities.agents.length > 0 || capabilities.providers.length > 0);
  const showSetupCard =
    capabilities !== null && (!hasConfiguredTarget || setupOpen);

  const markAutofocus = useCallback((node: HTMLButtonElement | null): void => {
    if (node !== null) {
      node.autofocus = true;
    }
  }, []);

  function close(): void {
    const dialog = dialogRef.current;
    if (dialog !== null && dialog.open) {
      dialog.close();
    }
    setShown(false);
  }

  apiRef.current = {
    open(): void {
      setShown(true);
    },
    close,
  };

  useEffect(() => {
    const dialog = dialogRef.current;
    if (!shown || dialog === null || dialog.open) {
      return;
    }
    dialog.showModal();
  }, [shown]);

  return (
    <dialog
      ref={dialogRef}
      aria-label="Create or update session"
      className="max-h-[100dvh] w-full max-w-2xl overflow-auto rounded border border-border bg-surface p-4 text-fg"
      closedby="closerequest"
      onClose={() => {
        setShown(false);
        setSetupOpen(false);
      }}
    >
      {shown ? (
        <>
          <div className="mb-4 flex items-center justify-between gap-3">
            <h2 className="text-base font-semibold text-fg">
              Create or update session
            </h2>
            <button
              type="button"
              ref={markAutofocus}
              onClick={close}
              className={CONTROL_CLASS}
            >
              Close
            </button>
          </div>
          {hasConfiguredTarget ? (
            <div className="flex justify-end">
              <button
                type="button"
                aria-expanded={setupOpen}
                onClick={() => {
                  setSetupOpen((current) => !current);
                }}
                className={CONNECT_CLASS}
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
          <NewSessionForm
            projects={projects}
            capabilities={capabilities}
            onStartSession={onStartSession}
          />
          {pausedSession !== null ? (
            <div className="py-5">
              <PausedSessionHandoff
                session={pausedSession.session}
                capabilities={capabilities}
                checkpointSummary={pausedSession.checkpointSummary}
                modelSwitch
                onSessionUpdated={onSessionUpdated}
              />
            </div>
          ) : null}
        </>
      ) : null}
    </dialog>
  );
}
