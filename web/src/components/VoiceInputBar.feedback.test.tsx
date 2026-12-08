import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { VoiceInputBar, type VoiceModel } from "./VoiceInputBar";

const SESSION_ID = "sess_alpha";
const PROMPT = "ship the parser fix";
const FOLLOW_UP = "rename the flaky helper";
const FAILED_PROMPT = "keep this draft";
const TRANSCRIPT = "open the pairing screen";
const SEND_ERROR = "The session is not accepting input.";
const AUDIO_ERROR = "selected model does not support audio input";
const SPEECH_UNAVAILABLE = "Speech recognition is unavailable.";
const INPUT_PATH = `/api/v1/sessions/${SESSION_ID}/input`;
const RECORDED_BYTES = new Uint8Array([0x1a, 0x45, 0xdf, 0xa3, 0x01, 0x02]);

const TEXT_MODEL: VoiceModel = {
  id: "claude-sonnet",
  supports_audio: false,
};
const AUDIO_MODEL: VoiceModel = {
  id: "gpt-4o-audio",
  supports_audio: true,
};

interface RecognitionAlternative {
  readonly transcript: string;
}

interface RecognitionResult {
  readonly length: number;
  item(index: number): RecognitionAlternative;
}

interface RecognitionResultList {
  readonly length: number;
  item(index: number): RecognitionResult;
}

class RecordedChunkEvent extends Event {
  readonly data: Blob;
  readonly timecode = 0;

  constructor(data: Blob) {
    super("dataavailable");
    this.data = data;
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
}

class FakeMediaRecorder extends EventTarget {
  readonly stream: unknown;
  readonly mimeType: string;
  state: RecordingState = "inactive";

  constructor(stream: unknown, options?: MediaRecorderOptions) {
    super();
    this.stream = stream;
    const requested = options?.mimeType;
    this.mimeType =
      requested !== undefined && requested.length > 0
        ? requested
        : "audio/webm";
  }

  static isTypeSupported(type: string): boolean {
    return type.toLowerCase().startsWith("audio/");
  }

  start(timeslice?: number): void {
    if (timeslice !== undefined && timeslice < 0) {
      throw new Error("invalid MediaRecorder timeslice");
    }
    this.state = "recording";
  }

  stop(): void {
    if (this.state === "inactive") {
      return;
    }
    this.state = "inactive";
    this.dispatchEvent(
      new RecordedChunkEvent(new Blob([RECORDED_BYTES], { type: this.mimeType })),
    );
    this.dispatchEvent(new Event("stop"));
  }
}

function recognitionResults(transcript: string): RecognitionResultList {
  const alternative: RecognitionAlternative = { transcript };
  const result: RecognitionResult = {
    length: 1,
    item(index: number): RecognitionAlternative {
      if (index !== 0) {
        throw new Error(`missing speech alternative ${index}`);
      }
      return alternative;
    },
  };
  return {
    length: 1,
    item(index: number): RecognitionResult {
      if (index !== 0) {
        throw new Error(`missing speech result ${index}`);
      }
      return result;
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

function installMicrophone(): void {
  defineGlobal("MediaRecorder", FakeMediaRecorder);
  defineGlobal("MediaStream", FakeMediaStream);
  Object.defineProperty(navigator, "mediaDevices", {
    configurable: true,
    value: {
      getUserMedia(): Promise<FakeMediaStream> {
        return Promise.resolve(new FakeMediaStream());
      },
    },
  });
}

function removeMicrophone(): void {
  deleteGlobal("MediaRecorder");
  deleteGlobal("MediaStream");
  Reflect.deleteProperty(navigator, "mediaDevices");
}

function installSpeechRecognition(transcript: string): void {
  class FakeSpeechRecognition extends EventTarget {
    continuous = false;
    interimResults = false;
    onresult: ((event: Event) => void) | null = null;
    onerror: ((event: Event) => void) | null = null;
    onend: ((event: Event) => void) | null = null;
    private listening = false;

    start(): void {
      this.listening = true;
    }

    stop(): void {
      if (!this.listening) {
        return;
      }
      this.listening = false;
      this.onresult?.(new FakeSpeechRecognitionEvent(transcript));
      this.onend?.(new Event("end"));
    }

    abort(): void {
      this.listening = false;
      this.onend?.(new Event("end"));
    }
  }

  defineGlobal("SpeechRecognition", FakeSpeechRecognition);
  defineGlobal("webkitSpeechRecognition", FakeSpeechRecognition);
}

function removeSpeechRecognition(): void {
  deleteGlobal("SpeechRecognition");
  deleteGlobal("webkitSpeechRecognition");
}

function acceptedResponse(): Response {
  return new Response(JSON.stringify({ accepted_event_id: 17 }), {
    status: 202,
    headers: { "Content-Type": "application/json" },
  });
}

function problemResponse(detail: string): Response {
  return new Response(
    JSON.stringify({
      type: "https://roam.dev/problems/bad-request",
      title: "Bad Request",
      status: 400,
      detail,
      code: "BAD_REQUEST",
      request_id: "req_voice_bar",
    }),
    {
      status: 400,
      headers: { "Content-Type": "application/problem+json" },
    },
  );
}

function installFetch(responses: readonly Response[]) {
  let index = 0;
  return vi.spyOn(globalThis, "fetch").mockImplementation(() => {
    const response = responses[index];
    index += 1;
    if (response === undefined) {
      return Promise.reject(new Error("unexpected fetch"));
    }
    return Promise.resolve(response);
  });
}

type FetchMock = ReturnType<typeof installFetch>;

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === "object" && value !== null && !Array.isArray(value);
}

function requestUrl(input: RequestInfo | URL): string {
  if (typeof input === "string") {
    return input;
  }
  if (input instanceof URL) {
    return input.toString();
  }
  return input.url;
}

function postedCall(fetchMock: FetchMock, index: number): {
  url: string;
  init: RequestInit | undefined;
} {
  const call = fetchMock.mock.calls[index];
  if (call === undefined) {
    throw new Error(`expected fetch call ${index}`);
  }
  const [input, init] = call;
  return { url: requestUrl(input), init };
}

function readJsonObject(body: BodyInit | null | undefined): Record<string, unknown> {
  if (typeof body !== "string") {
    throw new Error("expected a JSON string body");
  }
  const parsed: unknown = JSON.parse(body);
  if (!isRecord(parsed)) {
    throw new Error("expected a JSON object body");
  }
  return parsed;
}

function readAudioBlob(body: BodyInit | null | undefined): Blob {
  if (!(body instanceof FormData)) {
    throw new Error("expected multipart FormData body");
  }
  const audio = body.get("audio");
  if (!(audio instanceof Blob)) {
    throw new Error('expected an "audio" file field');
  }
  return audio;
}

async function blobBytes(blob: Blob): Promise<readonly number[]> {
  return Array.from(new Uint8Array(await blob.arrayBuffer()));
}

function press(element: HTMLElement): void {
  fireEvent.pointerDown(element, { button: 0, pointerId: 1 });
}

function release(element: HTMLElement): void {
  fireEvent.pointerUp(element, { button: 0, pointerId: 1 });
}

function typePrompt(value: string): HTMLElement {
  const composer = screen.getByRole("textbox", { name: "Message" });
  fireEvent.change(composer, { target: { value } });
  return composer;
}

describe("VoiceInputBar feedback", () => {
  afterEach(() => {
    cleanup();
    vi.restoreAllMocks();
    removeSpeechRecognition();
    removeMicrophone();
  });

  it("posts a text prompt from Send or Enter, clears it on success, and shows the server error inline", async () => {
    const fetchMock = installFetch([
      acceptedResponse(),
      acceptedResponse(),
      problemResponse(SEND_ERROR),
    ]);

    render(<VoiceInputBar sessionId={SESSION_ID} model={TEXT_MODEL} />);
    const composer = typePrompt(PROMPT);

    fireEvent.keyDown(composer, { key: "Enter", shiftKey: true });
    expect(fetchMock).not.toHaveBeenCalled();
    expect(composer).toHaveValue(PROMPT);

    fireEvent.click(screen.getByRole("button", { name: "Send" }));
    await waitFor(() => {
      expect(fetchMock).toHaveBeenCalledTimes(1);
    });
    const sent = postedCall(fetchMock, 0);
    expect(sent.url).toBe(INPUT_PATH);
    expect(sent.init?.method).toBe("POST");
    expect(readJsonObject(sent.init?.body)).toEqual({ text: PROMPT });
    expect(composer).toHaveValue("");

    typePrompt(FOLLOW_UP);
    fireEvent.keyDown(composer, { key: "Enter" });
    await waitFor(() => {
      expect(fetchMock).toHaveBeenCalledTimes(2);
    });
    const entered = postedCall(fetchMock, 1);
    expect(entered.url).toBe(INPUT_PATH);
    expect(entered.init?.method).toBe("POST");
    expect(readJsonObject(entered.init?.body)).toEqual({ text: FOLLOW_UP });
    expect(composer).toHaveValue("");

    typePrompt(FAILED_PROMPT);
    fireEvent.click(screen.getByRole("button", { name: "Send" }));
    const alert = await screen.findByRole("alert");
    expect(alert).toBeVisible();
    expect(alert).toHaveTextContent(SEND_ERROR);
    expect(composer).toHaveValue(FAILED_PROMPT);
    expect(postedCall(fetchMock, 2).url).toBe(INPUT_PATH);
  });

  it("shows Listening… while dictating into the composer and explains when speech recognition is missing", async () => {
    installSpeechRecognition(TRANSCRIPT);
    const fetchMock = installFetch([]);

    const spoken = render(
      <VoiceInputBar sessionId={SESSION_ID} model={TEXT_MODEL} />,
    );
    const speak = screen.getByRole("button", { name: "Press to speak" });
    expect(screen.queryByText("Listening…")).not.toBeInTheDocument();

    press(speak);
    expect(await screen.findByText("Listening…")).toBeVisible();
    expect(screen.getByRole("textbox", { name: "Message" })).toHaveValue("");
    expect(fetchMock).not.toHaveBeenCalled();

    release(speak);
    await waitFor(() => {
      expect(screen.getByRole("textbox", { name: "Message" })).toHaveValue(
        TRANSCRIPT,
      );
    });
    expect(screen.queryByText("Listening…")).not.toBeInTheDocument();
    expect(fetchMock).not.toHaveBeenCalled();

    spoken.unmount();
    removeSpeechRecognition();

    render(<VoiceInputBar sessionId={SESSION_ID} model={TEXT_MODEL} />);
    const composer = screen.getByRole("textbox", { name: "Message" });
    press(screen.getByRole("button", { name: "Press to speak" }));

    const notice = await screen.findByText(SPEECH_UNAVAILABLE);
    expect(notice).toBeVisible();
    expect(composer).toHaveFocus();
    expect(composer).toBeEnabled();
    expect(fetchMock).not.toHaveBeenCalled();
    expect(screen.queryByText("Listening…")).not.toBeInTheDocument();
  });

  it("uploads a press-to-speak clip and shows a server 400 inline", async () => {
    installMicrophone();
    const fetchMock = installFetch([problemResponse(AUDIO_ERROR)]);

    render(<VoiceInputBar sessionId={SESSION_ID} model={AUDIO_MODEL} />);
    const speak = screen.getByRole("button", { name: "Press to speak" });
    press(speak);
    await screen.findByRole("timer");
    release(speak);

    await waitFor(() => {
      expect(fetchMock).toHaveBeenCalledTimes(1);
    });
    const posted = postedCall(fetchMock, 0);
    expect(posted.url).toBe(INPUT_PATH);
    expect(posted.init?.method).toBe("POST");
    const audio = readAudioBlob(posted.init?.body);
    expect(audio.type).toMatch(/^audio\//);
    expect(await blobBytes(audio)).toEqual(Array.from(RECORDED_BYTES));

    const alert = await screen.findByRole("alert");
    expect(alert).toBeVisible();
    expect(alert).toHaveTextContent(AUDIO_ERROR);
    expect(screen.queryByRole("button", { name: "Cancel" })).not.toBeInTheDocument();
  });
});
