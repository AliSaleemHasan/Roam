import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import {
  VoiceInputBar,
  type VoiceModel,
} from "./VoiceInputBar";

const ACCEPT = "application/json, application/problem+json";
const UUID_V4 =
  /^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/i;
const SESSION_ID = "sess_alpha";
const TRANSCRIPT = "rename the flaky helper";
const TYPED_WITHOUT_SPEECH = "ship the parser fix";
const TYPED_AFTER_DENIAL = "type the prompt instead";
const DENIAL_MESSAGE = "Microphone permission denied";
const RECORDED_BYTES = new Uint8Array([
  0x1a, 0x45, 0xdf, 0xa3, 0x01, 0x02, 0x03, 0x04,
]);

const AUDIO_MODEL: VoiceModel = {
  id: "gpt-4o-audio",
  supports_audio: true,
};
const TEXT_MODEL: VoiceModel = {
  id: "claude-sonnet",
  supports_audio: false,
};

interface RecognitionAlternative {
  readonly transcript: string;
  readonly confidence: number;
}

interface RecognitionResult {
  readonly isFinal: boolean;
  readonly length: number;
  readonly 0: RecognitionAlternative;
  item(index: number): RecognitionAlternative;
  [Symbol.iterator](): ArrayIterator<RecognitionAlternative>;
}

interface RecognitionResultList {
  readonly length: number;
  readonly 0: RecognitionResult;
  item(index: number): RecognitionResult;
  [Symbol.iterator](): ArrayIterator<RecognitionResult>;
}

class RecordedChunkEvent extends Event {
  readonly data: Blob;
  readonly timecode: number;

  constructor(data: Blob) {
    super("dataavailable");
    this.data = data;
    this.timecode = 0;
  }
}

class FakeSpeechRecognitionEvent extends Event {
  readonly resultIndex = 0;
  readonly results: RecognitionResultList;

  constructor(transcript: string) {
    super("result");
    this.results = recognitionResults(transcript);
  }
}

class FakeMediaStream {
  getTracks(): readonly MediaStreamTrack[] {
    return [];
  }

  getAudioTracks(): readonly MediaStreamTrack[] {
    return [];
  }
}

class FakeMediaRecorder extends EventTarget {
  readonly mimeType: string;
  readonly stream: unknown;
  ondataavailable: ((event: RecordedChunkEvent) => void) | null = null;
  onerror: ((event: Event) => void) | null = null;
  onpause: ((event: Event) => void) | null = null;
  onresume: ((event: Event) => void) | null = null;
  onstart: ((event: Event) => void) | null = null;
  onstop: ((event: Event) => void) | null = null;
  private phase: RecordingState = "inactive";
  private buffered: Blob | null = null;

  constructor(stream: unknown, options?: MediaRecorderOptions) {
    super();
    this.stream = stream;
    const requested = options?.mimeType;
    this.mimeType =
      requested !== undefined && requested.length > 0
        ? requested
        : "audio/webm";
    recorders.push(this);
  }

  static isTypeSupported(type: string): boolean {
    return type.toLowerCase().startsWith("audio/");
  }

  get state(): RecordingState {
    return this.phase;
  }

  start(timeslice?: number): void {
    if (timeslice !== undefined && timeslice < 0) {
      throw new Error("invalid MediaRecorder timeslice");
    }
    this.phase = "recording";
    this.buffered = new Blob([RECORDED_BYTES], { type: this.mimeType });
    this.emit("start");
  }

  stop(): void {
    if (this.phase === "inactive") {
      return;
    }
    this.phase = "inactive";
    this.flush();
    this.emit("stop");
  }

  pause(): void {
    this.phase = "paused";
    this.emit("pause");
  }

  resume(): void {
    this.phase = "recording";
    this.emit("resume");
  }

  requestData(): void {
    this.flush();
  }

  private flush(): void {
    const data =
      this.buffered ?? new Blob([], { type: this.mimeType });
    this.buffered = new Blob([], { type: this.mimeType });
    const chunk = new RecordedChunkEvent(data);
    this.ondataavailable?.(chunk);
    this.dispatchEvent(chunk);
  }

  private emit(type: "start" | "stop" | "pause" | "resume"): void {
    const event = new Event(type);
    if (type === "start") {
      this.onstart?.(event);
    } else if (type === "stop") {
      this.onstop?.(event);
    } else if (type === "pause") {
      this.onpause?.(event);
    } else {
      this.onresume?.(event);
    }
    this.dispatchEvent(event);
  }
}

const recorders: FakeMediaRecorder[] = [];

function recognitionResults(transcript: string): RecognitionResultList {
  const alternative: RecognitionAlternative = {
    transcript,
    confidence: 1,
  };
  const result: RecognitionResult = {
    isFinal: true,
    length: 1,
    0: alternative,
    item(index: number): RecognitionAlternative {
      if (index !== 0) {
        throw new Error(`missing speech alternative ${index}`);
      }
      return alternative;
    },
    [Symbol.iterator](): ArrayIterator<RecognitionAlternative> {
      return [alternative][Symbol.iterator]();
    },
  };
  return {
    length: 1,
    0: result,
    item(index: number): RecognitionResult {
      if (index !== 0) {
        throw new Error(`missing speech result ${index}`);
      }
      return result;
    },
    [Symbol.iterator](): ArrayIterator<RecognitionResult> {
      return [result][Symbol.iterator]();
    },
  };
}

function defineGlobal(name: string, value: unknown): void {
  Object.defineProperty(globalThis, name, {
    configurable: true,
    writable: true,
    value,
  });
}

function deleteGlobal(name: string): void {
  Reflect.deleteProperty(globalThis, name);
}

function installMediaRecorder(): void {
  recorders.length = 0;
  defineGlobal("MediaRecorder", FakeMediaRecorder);
  defineGlobal("MediaStream", FakeMediaStream);
}

function installMicrophone(mode: "allow" | "deny"): void {
  const getUserMedia = (
    _constraints: MediaStreamConstraints,
  ): Promise<FakeMediaStream> => {
    if (mode === "deny") {
      return Promise.reject(
        new DOMException(
          "The request is not allowed by the user agent or the platform in the current context.",
          "NotAllowedError",
        ),
      );
    }
    return Promise.resolve(new FakeMediaStream());
  };
  Object.defineProperty(navigator, "mediaDevices", {
    configurable: true,
    value: { getUserMedia },
  });
}

function installSpeechRecognition(transcript: string): void {
  class FakeSpeechRecognition extends EventTarget {
    continuous = false;
    interimResults = false;
    lang = "";
    onresult: ((event: FakeSpeechRecognitionEvent) => void) | null = null;
    onerror: ((event: Event) => void) | null = null;
    onend: ((event: Event) => void) | null = null;
    onstart: ((event: Event) => void) | null = null;
    private listening = false;

    start(): void {
      this.listening = true;
      const started = new Event("start");
      this.onstart?.(started);
      this.dispatchEvent(started);
    }

    stop(): void {
      if (!this.listening) {
        return;
      }
      this.listening = false;
      const result = new FakeSpeechRecognitionEvent(transcript);
      this.onresult?.(result);
      this.dispatchEvent(result);
      const ended = new Event("end");
      this.onend?.(ended);
      this.dispatchEvent(ended);
    }

    abort(): void {
      this.listening = false;
      const ended = new Event("end");
      this.onend?.(ended);
      this.dispatchEvent(ended);
    }
  }

  defineGlobal("SpeechRecognition", FakeSpeechRecognition);
  defineGlobal("webkitSpeechRecognition", FakeSpeechRecognition);
}

function removeSpeechRecognition(): void {
  deleteGlobal("SpeechRecognition");
  deleteGlobal("webkitSpeechRecognition");
}

function removeRecorderGlobals(): void {
  recorders.length = 0;
  deleteGlobal("MediaRecorder");
  deleteGlobal("MediaStream");
  Reflect.deleteProperty(navigator, "mediaDevices");
}

function inputPath(sessionId: string): string {
  return `/api/v1/sessions/${sessionId}/input`;
}

function acceptedResponse(): Response {
  return new Response(JSON.stringify({ accepted_event_id: 17 }), {
    status: 202,
    headers: { "Content-Type": "application/json" },
  });
}

function installAcceptedFetch() {
  return vi.spyOn(globalThis, "fetch").mockImplementation(() =>
    Promise.resolve(acceptedResponse()),
  );
}

function installPendingFetch() {
  return vi.spyOn(globalThis, "fetch").mockImplementation(
    () => new Promise<Response>(() => undefined),
  );
}

type FetchMock = ReturnType<typeof installAcceptedFetch>;

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === "object" && value !== null && !Array.isArray(value);
}

function readJsonObject(
  body: BodyInit | null | undefined,
): Record<string, unknown> {
  if (typeof body !== "string") {
    throw new Error("expected a JSON string body");
  }
  const parsed: unknown = JSON.parse(body);
  if (!isRecord(parsed)) {
    throw new Error("expected a JSON object body");
  }
  return parsed;
}

function expectCommonPost(init: RequestInit | undefined): Headers {
  expect(init?.method).toBe("POST");
  expect(init?.credentials).toBe("same-origin");
  const headers = new Headers(init?.headers);
  expect(headers.get("Accept")).toBe(ACCEPT);
  expect(headers.get("Idempotency-Key")).toMatch(UUID_V4);
  return headers;
}

function expectMultipartForm(init: RequestInit | undefined): FormData {
  const headers = expectCommonPost(init);
  const contentType = headers.get("Content-Type");
  if (contentType !== null) {
    expect(contentType).toMatch(/^multipart\/form-data;\s*boundary=/i);
  }
  expect(init?.body).toBeInstanceOf(FormData);
  if (!(init?.body instanceof FormData)) {
    throw new Error("expected multipart FormData body");
  }
  return init.body;
}

function readAudioBlob(form: FormData): Blob {
  const audio = form.get("audio");
  if (!(audio instanceof Blob)) {
    throw new Error('expected an "audio" file field');
  }
  return audio;
}

function readAbortSignal(init: RequestInit | undefined): AbortSignal {
  const signal = init?.signal;
  if (signal == null) {
    throw new Error("expected the upload to be abortable");
  }
  return signal;
}

async function blobBytes(blob: Blob): Promise<readonly number[]> {
  return Array.from(new Uint8Array(await blob.arrayBuffer()));
}

function postedCall(fetchMock: FetchMock) {
  const call = fetchMock.mock.calls[0];
  if (call === undefined) {
    throw new Error("expected a POST to session input");
  }
  return call;
}

function press(element: HTMLElement): void {
  fireEvent.pointerDown(element, { button: 0, pointerId: 1 });
}

function release(element: HTMLElement): void {
  fireEvent.pointerUp(element, { button: 0, pointerId: 1 });
}

describe("VoiceInputBar", () => {
  afterEach(() => {
    cleanup();
    vi.restoreAllMocks();
    vi.unstubAllGlobals();
    removeSpeechRecognition();
    removeRecorderGlobals();
  });

  it("uploads a recorded blob as multipart audio when the model supports audio, shows a timer, and lets Cancel stop the upload", async () => {
    installMediaRecorder();
    installMicrophone("allow");
    const fetchMock = installPendingFetch();

    render(<VoiceInputBar sessionId={SESSION_ID} model={AUDIO_MODEL} />);

    const speak = screen.getByRole("button", { name: "Press to speak" });
    press(speak);

    const timer = await screen.findByRole("timer");
    expect(timer).toBeVisible();
    expect(timer).toHaveTextContent(/\d+:\d{2}/);
    expect(recorders).toHaveLength(1);
    expect(recorders[0]?.state).toBe("recording");
    expect(fetchMock).not.toHaveBeenCalled();

    release(speak);

    await waitFor(() => {
      expect(fetchMock).toHaveBeenCalledTimes(1);
    });

    const [url, init] = postedCall(fetchMock);
    expect(url).toBe(inputPath(SESSION_ID));
    const audio = readAudioBlob(expectMultipartForm(init));
    expect(audio.type).toMatch(/^audio\//);
    expect(await blobBytes(audio)).toEqual(Array.from(RECORDED_BYTES));

    const signal = readAbortSignal(init);
    expect(signal.aborted).toBe(false);
    const cancel = screen.getByRole("button", { name: "Cancel" });
    expect(cancel).toBeVisible();
    fireEvent.click(cancel);
    expect(signal.aborted).toBe(true);
    expect(fetchMock).toHaveBeenCalledTimes(1);
  });

  it("places a speech transcript in the composer for a text-only model and still sends typed text when SpeechRecognition is missing", async () => {
    installSpeechRecognition(TRANSCRIPT);
    const fetchMock = installAcceptedFetch();

    const spoken = render(
      <VoiceInputBar sessionId={SESSION_ID} model={TEXT_MODEL} />,
    );
    const speak = screen.getByRole("button", { name: "Press to speak" });
    press(speak);
    release(speak);

    await waitFor(() => {
      expect(screen.getByRole("textbox", { name: "Message" })).toHaveValue(
        TRANSCRIPT,
      );
    });
    expect(fetchMock).not.toHaveBeenCalled();

    fireEvent.click(screen.getByRole("button", { name: "Send" }));
    await waitFor(() => {
      expect(fetchMock).toHaveBeenCalledTimes(1);
    });
    const [spokenUrl, spokenInit] = postedCall(fetchMock);
    expect(spokenUrl).toBe(inputPath(SESSION_ID));
    const spokenHeaders = expectCommonPost(spokenInit);
    expect(spokenHeaders.get("Content-Type")).toBe("application/json");
    expect(readJsonObject(spokenInit?.body)).toEqual({ text: TRANSCRIPT });

    spoken.unmount();
    removeSpeechRecognition();
    fetchMock.mockClear();

    render(<VoiceInputBar sessionId={SESSION_ID} model={TEXT_MODEL} />);
    const composer = screen.getByRole("textbox", { name: "Message" });
    fireEvent.change(composer, { target: { value: TYPED_WITHOUT_SPEECH } });
    expect(composer).toHaveValue(TYPED_WITHOUT_SPEECH);
    fireEvent.click(screen.getByRole("button", { name: "Send" }));

    await waitFor(() => {
      expect(fetchMock).toHaveBeenCalledTimes(1);
    });
    const [typedUrl, typedInit] = postedCall(fetchMock);
    expect(typedUrl).toBe(inputPath(SESSION_ID));
    const typedHeaders = expectCommonPost(typedInit);
    expect(typedHeaders.get("Content-Type")).toBe("application/json");
    expect(readJsonObject(typedInit?.body)).toEqual({
      text: TYPED_WITHOUT_SPEECH,
    });
  });

  it("shows a clear message when microphone permission is denied and still sends typed text", async () => {
    installMediaRecorder();
    installMicrophone("deny");
    const fetchMock = installAcceptedFetch();

    render(<VoiceInputBar sessionId={SESSION_ID} model={AUDIO_MODEL} />);

    expect(screen.queryByText(DENIAL_MESSAGE)).not.toBeInTheDocument();
    press(screen.getByRole("button", { name: "Press to speak" }));

    const message = await screen.findByText(DENIAL_MESSAGE);
    expect(message).toBeVisible();
    expect(fetchMock).not.toHaveBeenCalled();

    const composer = screen.getByRole("textbox", { name: "Message" });
    expect(composer).toBeEnabled();
    fireEvent.change(composer, { target: { value: TYPED_AFTER_DENIAL } });
    expect(composer).toHaveValue(TYPED_AFTER_DENIAL);
    expect(screen.getByText(DENIAL_MESSAGE)).toBeVisible();

    fireEvent.click(screen.getByRole("button", { name: "Send" }));
    await waitFor(() => {
      expect(fetchMock).toHaveBeenCalledTimes(1);
    });
    const [url, init] = postedCall(fetchMock);
    expect(url).toBe(inputPath(SESSION_ID));
    const headers = expectCommonPost(init);
    expect(headers.get("Content-Type")).toBe("application/json");
    expect(readJsonObject(init?.body)).toEqual({ text: TYPED_AFTER_DENIAL });
    expect(screen.getByText(DENIAL_MESSAGE)).toBeVisible();
    expect(screen.getByRole("textbox", { name: "Message" })).toBeEnabled();
  });
});
