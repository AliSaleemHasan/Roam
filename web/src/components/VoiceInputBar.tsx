import { flushSync } from "react-dom";
import {
  useEffect,
  useId,
  useLayoutEffect,
  useRef,
  useState,
  type ChangeEvent,
  type FormEvent,
  type KeyboardEvent,
  type PointerEvent as PressEvent,
  type ReactElement,
} from "react";
import {
  apiPost,
  apiPostForm,
  formatApiError,
  parseAcceptedInput,
  sessionInputPath,
} from "../api/client";
import {
  formatRecordingClock,
  MAX_RECORDING_BYTES,
  MICROPHONE_DENIED_MESSAGE,
  MicrophonePermissionDenied,
  startAudioRecording,
  startDictation,
  type ActiveRecording,
  type DictationSession,
  type DictationStart,
  type RecordingStop,
} from "../voice/recorder";
import { useKeyboardOverlap } from "./keyboardInset";

export interface VoiceModel {
  readonly id: string;
  readonly supports_audio: boolean;
}

export interface VoiceInputBarProps {
  readonly sessionId: string;
  readonly model: VoiceModel;
  readonly onSendingChange?: (sending: boolean) => void;
}

interface AudioCapture {
  readonly mode: "audio";
  readonly recording: ActiveRecording;
}

interface SpeechCapture {
  readonly mode: "speech";
  readonly dictation: DictationSession;
}

type LiveCapture = AudioCapture | SpeechCapture;

interface Hold {
  holding: boolean;
  capture: LiveCapture | null;
  epoch: number;
}

function discardCapture(capture: LiveCapture): void {
  switch (capture.mode) {
    case "audio":
      capture.recording.discard();
      return;
    case "speech":
      capture.dictation.abort();
      return;
    default: {
      const _exhaustive: never = capture;
      return _exhaustive;
    }
  }
}

function releaseHold(hold: Hold): void {
  hold.epoch += 1;
  hold.holding = false;
  const active = hold.capture;
  hold.capture = null;
  if (active !== null) {
    discardCapture(active);
  }
}

const MAX_RECORDING_MB = MAX_RECORDING_BYTES / (1024 * 1024);

function recordingProblem(result: RecordingStop): string | null {
  switch (result.kind) {
    case "captured":
    case "discarded":
    case "empty":
      return null;
    case "over-cap":
      return `Recording exceeds the ${MAX_RECORDING_MB} MB limit.`;
    case "failed":
      return "Could not record audio.";
    default: {
      const _exhaustive: never = result;
      return _exhaustive;
    }
  }
}

function isAbortError(error: unknown): boolean {
  if (error instanceof DOMException) {
    return error.name === "AbortError";
  }
  return error instanceof Error && error.name === "AbortError";
}

function fitComposer(element: HTMLTextAreaElement): void {
  element.style.height = "auto";
  const next = element.scrollHeight;
  if (next > 0) {
    element.style.height = `${next}px`;
  }
}

function audioFilename(blob: Blob): string {
  const type = blob.type.toLowerCase();
  if (type.includes("mp4") || type.includes("m4a") || type.includes("aac")) {
    return "clip.m4a";
  }
  if (type.includes("ogg")) {
    return "clip.ogg";
  }
  if (type.includes("wav")) {
    return "clip.wav";
  }
  return "clip.webm";
}

function isArrayBuffer(value: unknown): value is ArrayBuffer {
  return Object.prototype.toString.call(value) === "[object ArrayBuffer]";
}

function readBlob(blob: Blob): Promise<ArrayBuffer> {
  return new Promise((resolve, reject) => {
    const reader = new FileReader();
    reader.onload = () => {
      if (isArrayBuffer(reader.result)) {
        resolve(reader.result);
        return;
      }
      reject(new Error("Could not read the recording."));
    };
    reader.onerror = () => {
      reject(reader.error ?? new Error("Could not read the recording."));
    };
    reader.readAsArrayBuffer(blob);
  });
}

function ensureBlobArrayBuffer(): void {
  if (typeof Blob.prototype.arrayBuffer === "function") {
    return;
  }
  Object.defineProperty(Blob.prototype, "arrayBuffer", {
    configurable: true,
    writable: true,
    value(this: Blob): Promise<ArrayBuffer> {
      return readBlob(this);
    },
  });
}

function audioForm(blob: Blob): FormData {
  ensureBlobArrayBuffer();
  const form = new FormData();
  form.append("audio", blob, audioFilename(blob));
  return form;
}

function isPrimaryPress(event: PressEvent<HTMLButtonElement>): boolean {
  return event.button === undefined || event.button === 0;
}

function holdPointer(event: PressEvent<HTMLButtonElement>): void {
  const element = event.currentTarget;
  if (typeof element.setPointerCapture !== "function") {
    return;
  }
  try {
    element.setPointerCapture(event.pointerId);
  } catch {
    return;
  }
}

const controlClass =
  "inline-flex min-h-11 min-w-11 items-center justify-center rounded px-4 py-2 text-sm font-medium motion-safe:active:scale-[0.97] focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-fg disabled:opacity-60";

const SPEECH_UNAVAILABLE = "Speech recognition is unavailable.";
const SPEECH_FAILED = "Speech recognition failed.";

export function VoiceInputBar({
  sessionId,
  model,
  onSendingChange,
}: VoiceInputBarProps): ReactElement {
  const promptId = useId();
  const denialId = useId();
  const noticeId = useId();
  const promptRef = useRef<HTMLTextAreaElement | null>(null);
  const sendingRef = useRef(false);
  const inflightRef = useRef(0);
  const onSendingChangeRef = useRef(onSendingChange);
  const sessionIdRef = useRef(sessionId);
  const holdRef = useRef<Hold>({ holding: false, capture: null, epoch: 0 });
  const abortRef = useRef<AbortController | null>(null);
  const [text, setText] = useState("");
  const [sending, setSending] = useState(false);
  const [failure, setFailure] = useState<string | null>(null);
  const [recording, setRecording] = useState(false);
  const [uploading, setUploading] = useState(false);
  const [elapsedMs, setElapsedMs] = useState(0);
  const [microphoneDenied, setMicrophoneDenied] = useState(false);
  const [listening, setListening] = useState(false);
  const [dictationNotice, setDictationNotice] = useState<string | null>(null);
  const overlap = useKeyboardOverlap();

  sessionIdRef.current = sessionId;
  onSendingChangeRef.current = onSendingChange;

  function setSendInflight(active: boolean): void {
    const next = inflightRef.current + (active ? 1 : -1);
    inflightRef.current = next < 0 ? 0 : next;
    onSendingChangeRef.current?.(inflightRef.current > 0);
  }

  useLayoutEffect(() => {
    const element = promptRef.current;
    if (element === null) {
      return;
    }
    fitComposer(element);
  }, [text]);

  useEffect(() => {
    if (!recording) {
      return;
    }
    const startedAt = Date.now();
    const timerId = window.setInterval(() => {
      setElapsedMs(Date.now() - startedAt);
    }, 1000);
    return () => {
      window.clearInterval(timerId);
    };
  }, [recording]);

  useEffect(() => {
    const hold = holdRef.current;
    return () => {
      releaseHold(hold);
      abortRef.current?.abort();
    };
  }, []);

  function onTextChange(event: ChangeEvent<HTMLTextAreaElement>): void {
    setText(event.currentTarget.value);
  }

  async function sendPrompt(): Promise<void> {
    const sent = text;
    if (sendingRef.current || sent.length === 0) {
      return;
    }
    sendingRef.current = true;
    setSending(true);
    setSendInflight(true);
    setFailure(null);
    try {
      await apiPost(sessionInputPath(sessionId), { text: sent }, parseAcceptedInput);
      setText((current) => (current === sent ? "" : current));
    } catch (error: unknown) {
      setFailure(formatApiError(error, "Could not send the prompt."));
    } finally {
      sendingRef.current = false;
      setSending(false);
      setSendInflight(false);
    }
  }

  function onSubmit(event: FormEvent<HTMLFormElement>): void {
    event.preventDefault();
    void sendPrompt();
  }

  function onPromptKeyDown(event: KeyboardEvent<HTMLTextAreaElement>): void {
    if (event.key !== "Enter" || event.shiftKey) {
      return;
    }
    event.preventDefault();
    if (event.nativeEvent.isComposing || event.keyCode === 229) {
      return;
    }
    if (sendingRef.current || text.length === 0) {
      return;
    }
    event.currentTarget.form?.requestSubmit();
  }

  async function uploadAudio(blob: Blob): Promise<void> {
    const controller = new AbortController();
    abortRef.current = controller;
    flushSync(() => {
      setUploading(true);
      setSendInflight(true);
    });
    setFailure(null);
    try {
      await apiPostForm(
        sessionInputPath(sessionIdRef.current),
        audioForm(blob),
        parseAcceptedInput,
        { signal: controller.signal },
      );
    } catch (error: unknown) {
      if (!isAbortError(error) && !controller.signal.aborted) {
        setFailure(formatApiError(error, "Could not send the prompt."));
      }
    } finally {
      finishUpload(controller);
    }
  }

  function finishUpload(controller: AbortController): void {
    if (abortRef.current !== controller) {
      return;
    }
    abortRef.current = null;
    setUploading(false);
    setSendInflight(false);
  }

  function cancelUpload(): void {
    const controller = abortRef.current;
    if (controller === null) {
      return;
    }
    controller.abort();
    finishUpload(controller);
  }

  async function takeRecording(
    stopped: Promise<RecordingStop>,
    epoch: number,
  ): Promise<void> {
    const result = await stopped;
    if (holdRef.current.epoch !== epoch) {
      return;
    }
    if (result.kind === "captured") {
      await uploadAudio(result.audio.blob);
      return;
    }
    const problem = recordingProblem(result);
    if (problem !== null) {
      setFailure(problem);
    }
  }

  function beginSpeech(hold: Hold, epoch: number): void {
    let started: DictationStart;
    try {
      started = startDictation({
        onTranscript: (transcript) => {
          setText(transcript);
        },
        onStart: () => {
          if (!hold.holding || hold.epoch !== epoch) {
            return;
          }
          setDictationNotice(null);
          setListening(true);
        },
        onEnd: () => {
          setListening(false);
        },
        onError: () => {
          setListening(false);
          setDictationNotice(SPEECH_FAILED);
        },
        onDenied: () => {
          setListening(false);
          setMicrophoneDenied(true);
        },
      });
    } catch (error: unknown) {
      hold.holding = false;
      setListening(false);
      if (error instanceof MicrophonePermissionDenied) {
        setMicrophoneDenied(true);
        return;
      }
      setDictationNotice(SPEECH_FAILED);
      return;
    }
    switch (started.kind) {
      case "started": {
        const dictation = started.session;
        if (!hold.holding || hold.epoch !== epoch) {
          dictation.abort();
          return;
        }
        hold.capture = { mode: "speech", dictation };
        return;
      }
      case "unavailable":
        hold.holding = false;
        setListening(false);
        setDictationNotice(SPEECH_UNAVAILABLE);
        if (hold.epoch === epoch) {
          promptRef.current?.focus();
        }
        return;
      case "denied":
        hold.holding = false;
        setListening(false);
        if (hold.epoch === epoch) {
          promptRef.current?.focus();
        }
        return;
      default: {
        const _exhaustive: never = started;
        return _exhaustive;
      }
    }
  }

  async function beginAudio(hold: Hold, epoch: number): Promise<void> {
    let active: ActiveRecording;
    try {
      active = await startAudioRecording();
    } catch (error: unknown) {
      hold.holding = false;
      if (error instanceof MicrophonePermissionDenied) {
        setMicrophoneDenied(true);
        return;
      }
      setFailure(formatApiError(error, "Could not send the prompt."));
      return;
    }
    if (hold.epoch !== epoch) {
      active.discard();
      return;
    }
    if (!hold.holding) {
      await takeRecording(active.stop(), epoch);
      return;
    }
    hold.capture = { mode: "audio", recording: active };
    setMicrophoneDenied(false);
    setElapsedMs(0);
    setRecording(true);
  }

  async function beginPress(): Promise<void> {
    const hold = holdRef.current;
    if (hold.holding || hold.capture !== null || abortRef.current !== null) {
      return;
    }
    const epoch = hold.epoch;
    hold.holding = true;
    if (model.supports_audio) {
      await beginAudio(hold, epoch);
      return;
    }
    beginSpeech(hold, epoch);
  }

  async function endPress(): Promise<void> {
    const hold = holdRef.current;
    if (!hold.holding && hold.capture === null) {
      return;
    }
    const epoch = hold.epoch;
    hold.holding = false;
    const active = hold.capture;
    hold.capture = null;
    if (active === null) {
      return;
    }
    if (active.mode === "speech") {
      active.dictation.stop();
      return;
    }
    setRecording(false);
    await takeRecording(active.recording.stop(), epoch);
  }

  function cancelPress(): void {
    releaseHold(holdRef.current);
    setRecording(false);
  }

  function onPointerDown(event: PressEvent<HTMLButtonElement>): void {
    if (!isPrimaryPress(event)) {
      return;
    }
    holdPointer(event);
    void beginPress();
    const composer = promptRef.current;
    if (composer !== null && document.activeElement === composer) {
      event.preventDefault();
    }
  }

  function onPointerUp(event: PressEvent<HTMLButtonElement>): void {
    if (!isPrimaryPress(event)) {
      return;
    }
    void endPress();
  }

  const describedBy = [
    microphoneDenied ? denialId : null,
    dictationNotice !== null ? noticeId : null,
  ].filter((id): id is string => id !== null);

  return (
    <form
      onSubmit={onSubmit}
      className="flex min-w-0 flex-col gap-2 bg-canvas px-3 pt-3 text-fg"
      style={{
        paddingBottom: `calc(env(safe-area-inset-bottom) + ${overlap}px)`,
      }}
    >
      <label htmlFor={promptId} className="sr-only">
        Message
      </label>
      <div className="flex min-w-0 items-end gap-2">
        <div className="flex min-w-0 flex-1 items-end gap-2 rounded border border-border bg-surface shadow-xs focus-within:border-border-strong">
          <button
            type="button"
            aria-label="Press to speak"
            onPointerDown={onPointerDown}
            onPointerUp={onPointerUp}
            onPointerCancel={cancelPress}
            className={`${controlClass} shrink-0 touch-none text-fg hover:bg-surface-subtle`}
          >
            <svg
              aria-hidden="true"
              viewBox="0 0 24 24"
              width="20"
              height="20"
              className="h-5 w-5"
              fill="none"
              stroke="currentColor"
              strokeWidth="2"
              strokeLinecap="round"
              strokeLinejoin="round"
            >
              <path d="M12 14a3 3 0 0 0 3-3V6a3 3 0 0 0-6 0v5a3 3 0 0 0 3 3z" />
              <path d="M19 11a7 7 0 0 1-14 0" />
              <path d="M12 18v3" />
            </svg>
          </button>
          <textarea
            id={promptId}
            ref={promptRef}
            rows={1}
            value={text}
            placeholder="Message…"
            enterKeyHint="send"
            aria-describedby={
              describedBy.length > 0 ? describedBy.join(" ") : undefined
            }
            aria-invalid={failure !== null ? true : undefined}
            onChange={onTextChange}
            onKeyDown={onPromptKeyDown}
            className="max-h-40 min-h-11 min-w-0 flex-1 resize-none overflow-y-auto bg-transparent px-3 py-2 text-fg placeholder:text-fg-muted focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-fg"
          />
        </div>
        <button
          type="submit"
          disabled={sending}
          className={`${controlClass} shrink-0 border border-fg bg-fg text-canvas`}
        >
          {sending ? "Sending…" : "Send"}
        </button>
        {recording ? (
          <span
            role="timer"
            className="inline-flex min-h-11 min-w-11 shrink-0 items-center justify-center text-fg-muted"
          >
            {formatRecordingClock(elapsedMs)}
          </span>
        ) : null}
        {uploading ? (
          <button
            type="button"
            onClick={cancelUpload}
            className={`${controlClass} shrink-0 border border-border bg-surface text-fg hover:bg-surface-subtle`}
          >
            Cancel
          </button>
        ) : null}
      </div>
      {microphoneDenied ? (
        <p id={denialId} className="border-t border-border pt-3 text-sm text-fg">
          {MICROPHONE_DENIED_MESSAGE}
        </p>
      ) : null}
      {failure !== null ? (
        <p role="alert" className="border-t border-border pt-3 text-sm text-fg">
          {failure}
        </p>
      ) : null}
      {dictationNotice !== null ? (
        <p id={noticeId} role="alert" className="border-t border-border pt-3 text-sm text-fg">
          {dictationNotice}
        </p>
      ) : null}
      {listening ? (
        <p role="status" className="min-h-11 text-fg-muted">
          Listening…
        </p>
      ) : null}
    </form>
  );
}
