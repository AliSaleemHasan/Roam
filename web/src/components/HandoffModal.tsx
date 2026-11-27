import type { ReactElement } from "react";

export interface ModelOption {
  readonly id: string;
  readonly label: string;
}

export interface AgentOption {
  readonly id: string;
  readonly label: string;
  readonly models: readonly ModelOption[];
}

interface SessionControls {
  readonly sessionId: string;
  readonly activeAgent: AgentOption;
  readonly activeModel: ModelOption;
  readonly agents: readonly AgentOption[];
}

export type HandoffModalProps =
  | (SessionControls & {
      readonly status: "running";
    })
  | (SessionControls & {
      readonly status: "paused_resumable";
      readonly checkpointSummary: string;
    });

export function HandoffModal(props: HandoffModalProps): ReactElement {
  void props;
  return <p>Handoff modal is not implemented.</p>;
}
