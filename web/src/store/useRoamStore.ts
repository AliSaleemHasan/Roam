export type OptimisticPrompt =
  | {
      readonly state: "pending";
      readonly sessionId: string;
      readonly text: string;
    }
  | {
      readonly state: "accepted";
      readonly sessionId: string;
      readonly text: string;
      readonly eventId: number;
    };

export interface SendPromptInput {
  readonly sessionId: string;
  readonly text: string;
}

export interface RoamStoreApi {
  readonly prompts: readonly OptimisticPrompt[];
  sendPrompt(input: SendPromptInput): Promise<void>;
}

export function useRoamStore(): RoamStoreApi {
  return {
    prompts: [],
    sendPrompt(input: SendPromptInput): Promise<void> {
      void input;
      return Promise.resolve();
    },
  };
}
