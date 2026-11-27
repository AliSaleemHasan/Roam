export const MAX_RECORDING_BYTES = 15 * 1024 * 1024;

const AUDIO_MIME_CANDIDATES: readonly string[] = [
  "audio/webm;codecs=opus",
  "audio/webm",
  "audio/mp4",
  "audio/ogg;codecs=opus",
];

export class MicrophonePermissionDenied extends Error {
  readonly kind: "microphone-permission-denied" = "microphone-permission-denied";

  constructor() {
    super("Microphone permission denied");
    this.name = "MicrophonePermissionDenied";
  }
}

export interface CapturedAudio {
  readonly blob: Blob;
}

export interface ActiveRecording {
  stop(): Promise<CapturedAudio | null>;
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
  let finished = false;
  let resolveDone: (audio: CapturedAudio | null) => void = () => undefined;
  const done = new Promise<CapturedAudio | null>((resolve) => {
    resolveDone = resolve;
  });

  function finish(): void {
    if (finished) {
      return;
    }
    finished = true;
    releaseStream(stream);
    if (discarded || overCap || parts.length === 0) {
      resolveDone(null);
      return;
    }
    resolveDone({
      blob: new Blob(parts, { type: audioBlobType(recorder.mimeType) }),
    });
  }

  recorder.addEventListener("dataavailable", (event) => {
    if (discarded) {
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
    discarded = true;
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
