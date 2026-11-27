import {
  useId,
  useLayoutEffect,
  useRef,
  useState,
  type ChangeEvent,
  type FormEvent,
  type ReactElement,
} from "react";
import { ApiError, apiPost, isRecord } from "../api/client";
import { rejectUnsafePathId } from "../api/pathId";

export interface VoiceModel {
  readonly id: string;
  readonly supports_audio: boolean;
}

export interface VoiceInputBarProps {
  readonly sessionId: string;
  readonly model: VoiceModel;
}

interface AcceptedInput {
  readonly acceptedEventId: number;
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

function sessionInputPath(sessionId: string): string {
  rejectUnsafePathId(sessionId, () => new Error("Invalid session id"));
  return `/api/v1/sessions/${sessionId}/input`;
}

function errorMessage(error: unknown): string {
  if (error instanceof ApiError) {
    return error.problem.detail.length > 0
      ? error.problem.detail
      : error.problem.title;
  }
  if (error instanceof Error && error.message.length > 0) {
    return error.message;
  }
  return "Could not send the prompt.";
}

function fitComposer(element: HTMLTextAreaElement): void {
  element.style.height = "auto";
  const next = element.scrollHeight;
  if (next > 0) {
    element.style.height = `${next}px`;
  }
}

const controlClass =
  "inline-flex min-h-11 min-w-11 items-center justify-center rounded-lg px-4 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-accent disabled:opacity-60";

export function VoiceInputBar({
  sessionId,
  model,
}: VoiceInputBarProps): ReactElement {
  const promptId = useId();
  const promptRef = useRef<HTMLTextAreaElement | null>(null);
  const sendingRef = useRef(false);
  const [text, setText] = useState("");
  const [failure, setFailure] = useState<string | null>(null);

  useLayoutEffect(() => {
    const element = promptRef.current;
    if (element === null) {
      return;
    }
    fitComposer(element);
  }, [text]);

  function onTextChange(event: ChangeEvent<HTMLTextAreaElement>): void {
    setText(event.currentTarget.value);
  }

  async function sendPrompt(): Promise<void> {
    if (sendingRef.current || text.length === 0) {
      return;
    }
    sendingRef.current = true;
    setFailure(null);
    try {
      await apiPost(sessionInputPath(sessionId), { text }, parseAcceptedInput);
    } catch (error: unknown) {
      setFailure(errorMessage(error));
    } finally {
      sendingRef.current = false;
    }
  }

  function onSubmit(event: FormEvent<HTMLFormElement>): void {
    event.preventDefault();
    void sendPrompt();
  }

  function beginPress(): void {
    if (model.supports_audio) {
      return;
    }
  }

  return (
    <form
      onSubmit={onSubmit}
      className="flex flex-col gap-2 rounded-xl border border-border bg-surface p-3 text-fg"
    >
      <label htmlFor={promptId} className="sr-only">
        Prompt
      </label>
      <textarea
        id={promptId}
        ref={promptRef}
        rows={1}
        value={text}
        onChange={onTextChange}
        className="max-h-40 min-h-11 w-full resize-none overflow-y-auto rounded-lg border border-border bg-surface px-3 py-2 text-fg"
      />
      {failure !== null ? (
        <p role="alert" className="text-danger">
          {failure}
        </p>
      ) : null}
      <div className="flex gap-2">
        <button
          type="button"
          onPointerDown={beginPress}
          className={`${controlClass} border border-border bg-surface-subtle text-fg`}
        >
          Press to speak
        </button>
        <button
          type="submit"
          className={`${controlClass} bg-accent text-accent-fg hover:bg-accent-hover`}
        >
          Send
        </button>
      </div>
    </form>
  );
}
