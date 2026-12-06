import type { AgentOption, ModelOption } from "../components/HandoffModal";
import type { CapabilitiesResponse, SessionRecord } from "../types/workspace";

function modelOption(id: string): ModelOption {
  return { id, label: id };
}

export function handoffAgents(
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

export function activeHandoffTarget(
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
