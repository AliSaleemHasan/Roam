import type { ReactElement } from "react";
import { HandoffModal, type AgentOption, type ModelOption } from "../components/HandoffModal";
import type { CapabilitiesResponse, SessionRecord } from "../types/workspace";

interface PausedSessionHandoffProps {
  readonly session: SessionRecord;
  readonly capabilities: CapabilitiesResponse | null;
  readonly checkpointSummary: string;
  readonly onSessionUpdated: () => void;
  readonly modelSwitch?: boolean;
}

function modelOption(id: string): ModelOption {
  return { id, label: id };
}

function handoffAgents(
  capabilities: CapabilitiesResponse | null,
): readonly AgentOption[] {
  if (capabilities === null) {
    return [];
  }
  const seen = new Set<string>();
  const options: AgentOption[] = [];
  for (const agent of capabilities.agents) {
    if (seen.has(agent.id)) {
      continue;
    }
    seen.add(agent.id);
    options.push({
      id: agent.id,
      label: agent.id,
      models: (agent.models ?? []).map(modelOption),
    });
  }
  for (const provider of capabilities.providers) {
    if (seen.has(provider.id)) {
      continue;
    }
    seen.add(provider.id);
    options.push({
      id: provider.id,
      label: provider.id,
      models: provider.models.map(modelOption),
    });
  }
  return options;
}

function activeHandoffTarget(
  agents: readonly AgentOption[],
  session: SessionRecord,
): { readonly agent: AgentOption; readonly model: ModelOption } {
  const model = modelOption(session.model_id);
  const found = agents.find((agent) => agent.id === session.agent_id);
  if (found === undefined) {
    return {
      agent: { id: session.agent_id, label: session.agent_id, models: [model] },
      model,
    };
  }
  if (found.models.some((item) => item.id === model.id)) {
    return { agent: found, model };
  }
  return { agent: { ...found, models: [...found.models, model] }, model };
}

export function PausedSessionHandoff({
  session,
  capabilities,
  checkpointSummary,
  onSessionUpdated,
  modelSwitch,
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
      modelSwitch={modelSwitch}
    />
  );
}
