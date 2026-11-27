import { useRef, useState } from "react";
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

const SESSION_PATH_ID = /^[A-Za-z0-9_-]+$/;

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

function sessionInputPath(sessionId: string): string {
  if (!SESSION_PATH_ID.test(sessionId)) {
    throw new Error("Invalid session id");
  }
  return `/api/v1/sessions/${sessionId}/input`;
}

interface TrackedPrompt {
  readonly requestId: number;
  readonly prompt: OptimisticPrompt;
}

function publicPrompts(
  tracked: readonly TrackedPrompt[],
): readonly OptimisticPrompt[] {
  return tracked.map((item) => item.prompt);
}

export function useRoamStore(): RoamStoreApi {
  const [tracked, setTracked] = useState<readonly TrackedPrompt[]>([]);
  const nextRequestId = useRef(0);

  async function sendPrompt(input: SendPromptInput): Promise<void> {
    const path = sessionInputPath(input.sessionId);
    const requestId = nextRequestId.current;
    nextRequestId.current += 1;
    const pending: OptimisticPrompt = {
      state: "pending",
      sessionId: input.sessionId,
      text: input.text,
    };
    setTracked((current) => [...current, { requestId, prompt: pending }]);
    try {
      const accepted = await apiPost(
        path,
        { text: input.text },
        parseAcceptedInput,
      );
      const prompt: OptimisticPrompt = {
        state: "accepted",
        sessionId: input.sessionId,
        text: input.text,
        eventId: accepted.acceptedEventId,
      };
      setTracked((current) =>
        current.map((item) =>
          item.requestId === requestId ? { requestId, prompt } : item,
        ),
      );
    } catch (error: unknown) {
      setTracked((current) =>
        current.filter((item) => item.requestId !== requestId),
      );
      throw error;
    }
  }

  return { prompts: publicPrompts(tracked), sendPrompt };
}
