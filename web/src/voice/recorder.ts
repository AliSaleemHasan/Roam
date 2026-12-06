export const MAX_RECORDING_BYTES = 15 * 1024 * 1024;

export const MICROPHONE_DENIED_MESSAGE = "Microphone permission denied";

const AUDIO_MIME_CANDIDATES: readonly string[] = [
  "audio/webm;codecs=opus",
  "audio/webm",
  "audio/mp4",
  "audio/ogg;codecs=opus",
];

export class MicrophonePermissionDenied extends Error {
  readonly kind: "microphone-permission-denied" = "microphone-permission-denied";

  constructor() {
    super(MICROPHONE_DENIED_MESSAGE);
    this.name = "MicrophonePermissionDenied";
  }
}

export interface CapturedAudio {
  readonly blob: Blob;
}

export type RecordingStop =
  | {
      readonly kind: "captured";
      readonly audio: CapturedAudio;
    }
  | {
      readonly kind: "discarded";
    }
  | {
      readonly kind: "empty";
    }
  | {
      readonly kind: "over-cap";
    }
  | {
      readonly kind: "failed";
    };

export interface ActiveRecording {
  stop(): Promise<RecordingStop>;
  discard(): void;
}

export function formatRecordingClock(elapsedMs: number): string {
  const safe =
    Number.isFinite(elapsedMs) && elapsedMs > 0 ? Math.floor(elapsedMs) : 0;
  const totalSeconds = Math.floor(safe / 1000);
  const minutes = Math.floor(totalSeconds / 60);
  const seconds = totalSeconds % 60;
  return `${minutes}:${seconds.toString().padStart(2, "0")}`;
}

function isDenied(error: unknown): boolean {
  if (typeof error !== "object" || error === null || !("name" in error)) {
    return false;
  }
  const name: unknown = error.name;
  return name === "NotAllowedError" || name === "PermissionDeniedError";
}

function readMediaDevices(): MediaDevices | null {
  if (typeof navigator === "undefined" || navigator.mediaDevices == null) {
    return null;
  }
  if (typeof navigator.mediaDevices.getUserMedia !== "function") {
    return null;
  }
  return navigator.mediaDevices;
}

function preferredAudioMime(): string | undefined {
  if (typeof MediaRecorder.isTypeSupported !== "function") {
    return undefined;
  }
  for (const candidate of AUDIO_MIME_CANDIDATES) {
    if (MediaRecorder.isTypeSupported(candidate)) {
      return candidate;
    }
  }
  return undefined;
}

function audioBlobType(mimeType: string): string {
  const trimmed = mimeType.trim();
  if (trimmed.toLowerCase().startsWith("audio/")) {
    return trimmed;
  }
  return "audio/webm";
}

function releaseStream(stream: MediaStream): void {
  for (const track of stream.getTracks()) {
    track.stop();
  }
}

function recordStream(stream: MediaStream): ActiveRecording {
  const mimeType = preferredAudioMime();
  const recorder =
    mimeType === undefined
      ? new MediaRecorder(stream)
      : new MediaRecorder(stream, { mimeType });
  const parts: Blob[] = [];
  let totalBytes = 0;
  let overCap = false;
  let discarded = false;
  let failed = false;
  let finished = false;
  let resolveDone: (result: RecordingStop) => void = () => undefined;
  const done = new Promise<RecordingStop>((resolve) => {
    resolveDone = resolve;
  });

  function finish(): void {
    if (finished) {
      return;
    }
    finished = true;
    releaseStream(stream);
    if (discarded) {
      resolveDone({ kind: "discarded" });
      return;
    }
    if (failed) {
      resolveDone({ kind: "failed" });
      return;
    }
    if (overCap) {
      resolveDone({ kind: "over-cap" });
      return;
    }
    if (parts.length === 0) {
      resolveDone({ kind: "empty" });
      return;
    }
    resolveDone({
      kind: "captured",
      audio: {
        blob: new Blob(parts, { type: audioBlobType(recorder.mimeType) }),
      },
    });
  }

  recorder.addEventListener("dataavailable", (event) => {
    if (discarded || failed || overCap) {
      return;
    }
    const data = event.data;
    if (data.size === 0) {
      return;
    }
    if (totalBytes + data.size > MAX_RECORDING_BYTES) {
      overCap = true;
      if (recorder.state === "recording") {
        recorder.stop();
      }
      return;
    }
    totalBytes += data.size;
    parts.push(data);
  });

  recorder.addEventListener("stop", () => {
    finish();
  });

  recorder.addEventListener("error", () => {
    failed = true;
    if (recorder.state !== "inactive") {
      recorder.stop();
      return;
    }
    finish();
  });

  try {
    recorder.start(250);
  } catch (error: unknown) {
    discarded = true;
    finish();
    throw error;
  }

  return {
    stop() {
      if (recorder.state !== "inactive") {
        recorder.stop();
      } else {
        finish();
      }
      return done;
    },
    discard() {
      discarded = true;
      if (recorder.state !== "inactive") {
        recorder.stop();
        return;
      }
      finish();
    },
  };
}

export async function startAudioRecording(): Promise<ActiveRecording> {
  if (typeof MediaRecorder === "undefined") {
    throw new Error("MediaRecorder is unavailable");
  }
  const devices = readMediaDevices();
  if (devices === null) {
    throw new MicrophonePermissionDenied();
  }
  let stream: MediaStream;
  try {
    stream = await devices.getUserMedia({ audio: true });
  } catch (error: unknown) {
    if (isDenied(error)) {
      throw new MicrophonePermissionDenied();
    }
    throw error;
  }
  try {
    return recordStream(stream);
  } catch (error: unknown) {
    releaseStream(stream);
    throw error;
  }
}

export interface DictationSession {
  stop(): void;
  abort(): void;
}

export type DictationStart =
  | {
      readonly kind: "started";
      readonly session: DictationSession;
    }
  | {
      readonly kind: "unavailable";
    }
  | {
      readonly kind: "denied";
    };

export interface DictationHandlers {
  readonly onTranscript: (transcript: string) => void;
  readonly onStart: () => void;
  readonly onEnd: () => void;
  readonly onError: () => void;
  readonly onDenied: () => void;
}

interface SpeechRecognitionLike extends EventTarget {
  continuous: boolean;
  interimResults: boolean;
  start(): void;
  stop(): void;
  abort(): void;
  onresult: ((event: Event) => void) | null;
  onerror: ((event: Event) => void) | null;
  onstart: ((event: Event) => void) | null;
  onend: ((event: Event) => void) | null;
}

interface SpeechRecognitionConstructor {
  new (): SpeechRecognitionLike;
}

function readGlobal(name: string): unknown {
  return Reflect.get(globalThis, name);
}

function isSpeechConstructor(
  value: unknown,
): value is SpeechRecognitionConstructor {
  return typeof value === "function";
}

function speechConstructor(): SpeechRecognitionConstructor | null {
  const standard = readGlobal("SpeechRecognition");
  if (isSpeechConstructor(standard)) {
    return standard;
  }
  const webkit = readGlobal("webkitSpeechRecognition");
  if (isSpeechConstructor(webkit)) {
    return webkit;
  }
  return null;
}

function readField(value: object, key: string): unknown {
  return Reflect.get(value, key);
}

function isResultList(value: unknown): value is SpeechRecognitionResultList {
  if (typeof value !== "object" || value === null) {
    return false;
  }
  if (!("length" in value) || typeof value.length !== "number") {
    return false;
  }
  if (!("item" in value) || typeof value.item !== "function") {
    return false;
  }
  return true;
}

function transcriptFrom(event: Event): string {
  const results = readField(event, "results");
  if (!isResultList(results)) {
    return "";
  }
  let text = "";
  for (let index = 0; index < results.length; index += 1) {
    const result = results.item(index);
    if (result.length < 1) {
      continue;
    }
    const piece = result.item(0).transcript;
    if (typeof piece !== "string" || piece.length === 0) {
      continue;
    }
    text = text.length === 0 ? piece : `${text}${piece}`;
  }
  return text;
}

function speechErrorCode(event: Event): string {
  const code = readField(event, "error");
  return typeof code === "string" ? code : "";
}

function isSpeechDenied(event: Event): boolean {
  const code = speechErrorCode(event);
  return code === "not-allowed" || code === "service-not-allowed";
}

function isSpeechAborted(event: Event): boolean {
  return speechErrorCode(event) === "aborted";
}

function isSpeechSilence(event: Event): boolean {
  return speechErrorCode(event) === "no-speech";
}

export function startDictation(handlers: DictationHandlers): DictationStart {
  const Recognition = speechConstructor();
  if (Recognition === null) {
    return { kind: "unavailable" };
  }
  const recognition = new Recognition();
  recognition.continuous = false;
  recognition.interimResults = true;
  let announcedStart = false;
  function announceStart(): void {
    if (announcedStart) {
      return;
    }
    announcedStart = true;
    handlers.onStart();
  }
  recognition.onstart = () => {
    announceStart();
  };
  recognition.onresult = (event) => {
    const transcript = transcriptFrom(event);
    if (transcript.length > 0) {
      handlers.onTranscript(transcript);
    }
  };
  recognition.onerror = (event) => {
    if (isSpeechDenied(event)) {
      handlers.onDenied();
      return;
    }
    if (isSpeechAborted(event) || isSpeechSilence(event)) {
      return;
    }
    handlers.onError();
  };
  recognition.onend = () => {
    handlers.onEnd();
  };
  try {
    recognition.start();
  } catch (error: unknown) {
    if (isDenied(error)) {
      handlers.onDenied();
      return { kind: "denied" };
    }
    throw error;
  }
  announceStart();
  return {
    kind: "started",
    session: {
      stop() {
        recognition.stop();
      },
      abort() {
        recognition.abort();
      },
    },
  };
}
