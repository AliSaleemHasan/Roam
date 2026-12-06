import type { ReactElement } from "react";
import { HandoffModal } from "../components/HandoffModal";
import type { CapabilitiesResponse, SessionRecord } from "../types/workspace";
import { activeHandoffTarget, handoffAgents } from "./handoffAgents";

interface PausedSessionHandoffProps {
  readonly session: SessionRecord;
  readonly capabilities: CapabilitiesResponse | null;
  readonly checkpointSummary: string;
  readonly onSessionUpdated: () => void;
}

export function PausedSessionHandoff({
  session,
  capabilities,
  checkpointSummary,
  onSessionUpdated,
}: PausedSessionHandoffProps): ReactElement {
  const agents = handoffAgents(capabilities);
  const target = activeHandoffTarget(agents, session);
  return (
    <HandoffModal
      status="paused_resumable"
      sessionId={session.id}
      checkpointSummary={checkpointSummary}
      agents={agents}
      activeAgent={target.agent}
      activeModel={target.model}
      onSessionUpdated={onSessionUpdated}
    />
  );
}
