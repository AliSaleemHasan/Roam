import type { ReactElement } from "react";

export interface VoiceModel {
  readonly id: string;
  readonly supports_audio: boolean;
}

export interface VoiceInputBarProps {
  readonly sessionId: string;
  readonly model: VoiceModel;
}

export function VoiceInputBar({
  sessionId,
  model,
}: VoiceInputBarProps): ReactElement {
  return (
    <p>
      Voice input is not implemented for session {sessionId} on model {model.id}.
    </p>
  );
}
