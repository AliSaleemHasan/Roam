import { useState } from "react";
import { apiPost } from "../api/client";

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

interface AcceptedInput {
  readonly acceptedEventId: number;
}

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === "object" && value !== null && !Array.isArray(value);
}

function parseAcceptedInput(data: unknown): AcceptedInput {
  if (!isRecord(data)) {
    throw new Error("Invalid response payload: expected object");
  }
  const eventId = data["accepted_event_id"];
  if (typeof eventId !== "number" || !Number.isInteger(eventId)) {
    throw new Error(
      'Invalid response payload: expected integer for "accepted_event_id"',
    );
  }
  return { acceptedEventId: eventId };
}

function acceptOldestPending(
  prompts: readonly OptimisticPrompt[],
  input: SendPromptInput,
  eventId: number,
): readonly OptimisticPrompt[] {
  const index = prompts.findIndex(
    (prompt) =>
      prompt.state === "pending" &&
      prompt.sessionId === input.sessionId &&
      prompt.text === input.text,
  );
  if (index < 0) {
    return prompts;
  }
  const next = prompts.slice();
  const accepted: OptimisticPrompt = {
    state: "accepted",
    sessionId: input.sessionId,
    text: input.text,
    eventId,
  };
  next[index] = accepted;
  return next;
}

export function useRoamStore(): RoamStoreApi {
  const [prompts, setPrompts] = useState<readonly OptimisticPrompt[]>([]);

  async function sendPrompt(input: SendPromptInput): Promise<void> {
    const pending: OptimisticPrompt = {
      state: "pending",
      sessionId: input.sessionId,
      text: input.text,
    };
    setPrompts((current) => [...current, pending]);
    const accepted = await apiPost(
      `/api/v1/sessions/${input.sessionId}/input`,
      { text: input.text },
      parseAcceptedInput,
    );
    setPrompts((current) =>
      acceptOldestPending(current, input, accepted.acceptedEventId),
    );
  }

  return { prompts, sendPrompt };
}
