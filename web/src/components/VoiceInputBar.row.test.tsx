import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { VoiceInputBar, type VoiceModel } from "./VoiceInputBar";

const SESSION_ID = "sess_alpha";
const PROMPT = "ship the parser fix";
const INPUT_PATH = `/api/v1/sessions/${SESSION_ID}/input`;

const TEXT_MODEL: VoiceModel = {
  id: "claude-sonnet",
  supports_audio: false,
};

const SEND_INK = ["min-h-11", "rounded", "border", "bg-fg", "text-canvas"] as const;
const DANGER_WASH = ["bg-danger-bg", "text-danger"] as const;

function classTokens(element: Element): readonly string[] {
  return (element.getAttribute("class") ?? "")
    .split(/\s+/)
    .filter((token) => token.length > 0);
}

function hasToken(element: Element, token: string): boolean {
  return classTokens(element).includes(token);
}

function tokenFlags(
  element: Element,
  names: readonly string[],
): Record<string, boolean> {
  return Object.fromEntries(names.map((name) => [name, hasToken(element, name)]));
}

function acceptedResponse(): Response {
  return new Response(JSON.stringify({ accepted_event_id: 17 }), {
    status: 202,
    headers: { "Content-Type": "application/json" },
  });
}

function installFetch() {
  return vi.spyOn(globalThis, "fetch").mockImplementation(() =>
    Promise.resolve(acceptedResponse()),
  );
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

function postedPrompt(fetchMock: FetchMock, index: number): {
  url: string;
  method: string;
  text: string;
} {
  const call = fetchMock.mock.calls[index];
  if (call === undefined) {
    throw new Error(`expected fetch call ${index}`);
  }
  const [input, init] = call;
  const body = init?.body;
  if (typeof body !== "string") {
    throw new Error("expected a JSON string body");
  }
  const parsed: unknown = JSON.parse(body);
  if (!isRecord(parsed) || typeof parsed.text !== "string") {
    throw new Error("expected a text field");
  }
  const method = init?.method;
  if (typeof method !== "string") {
    throw new Error("expected a request method");
  }
  return { url: requestUrl(input), method, text: parsed.text };
}

function rowFacts(
  speak: HTMLElement,
  prompt: HTMLElement,
  send: HTMLElement,
): { flexRow: boolean; order: readonly string[] } {
  const names = new Map<HTMLElement, string>([
    [speak, "Press to speak"],
    [prompt, "Message"],
    [send, "Send"],
  ]);
  const order = [speak, prompt, send]
    .slice()
    .sort((left, right) => {
      if (left === right) {
        return 0;
      }
      const position = left.compareDocumentPosition(right);
      if ((position & Node.DOCUMENT_POSITION_FOLLOWING) !== 0) {
        return -1;
      }
      if ((position & Node.DOCUMENT_POSITION_PRECEDING) !== 0) {
        return 1;
      }
      return 0;
    })
    .map((element) => names.get(element) ?? "");
  const row = send.parentElement;
  const flexRow =
    row !== null &&
    row.contains(speak) &&
    row.contains(prompt) &&
    (hasToken(row, "flex") || hasToken(row, "inline-flex")) &&
    !hasToken(row, "flex-col");
  return { flexRow, order };
}

function setNativeValue(element: HTMLTextAreaElement, value: string): void {
  const prototype = Object.getPrototypeOf(element);
  const setter = Object.getOwnPropertyDescriptor(prototype, "value")?.set;
  if (setter === undefined) {
    throw new Error("textarea value setter missing");
  }
  setter.call(element, value);
}

function insertLineBreak(textarea: HTMLTextAreaElement): void {
  const start = textarea.selectionStart ?? textarea.value.length;
  const end = textarea.selectionEnd ?? start;
  const next = `${textarea.value.slice(0, start)}\n${textarea.value.slice(end)}`;
  setNativeValue(textarea, next);
  textarea.setSelectionRange(start + 1, start + 1);
  textarea.dispatchEvent(
    new InputEvent("input", { bubbles: true, inputType: "insertLineBreak" }),
  );
}

// jsdom never applies a textarea's default Enter action. Apply the line break
// only when the keydown was not cancelled, which is what a browser would do.
function installBrowserEnter(): () => void {
  const onKeyDown = (event: KeyboardEvent): void => {
    if (event.key !== "Enter" || event.defaultPrevented) {
      return;
    }
    const target = event.target;
    if (!(target instanceof HTMLTextAreaElement)) {
      return;
    }
    insertLineBreak(target);
  };
  window.addEventListener("keydown", onKeyDown);
  return () => {
    window.removeEventListener("keydown", onKeyDown);
  };
}

function composer(): HTMLTextAreaElement {
  const field = screen.getByRole("textbox", { name: "Message" });
  if (!(field instanceof HTMLTextAreaElement)) {
    throw new Error("Message is not a textarea");
  }
  return field;
}

function typePrompt(value: string): HTMLTextAreaElement {
  const field = composer();
  fireEvent.change(field, { target: { value } });
  field.setSelectionRange(value.length, value.length);
  return field;
}

describe("VoiceInputBar row", () => {
  afterEach(() => {
    cleanup();
    vi.restoreAllMocks();
  });

  it("places Press to speak, Message, and Send on one row", () => {
    render(<VoiceInputBar sessionId={SESSION_ID} model={TEXT_MODEL} />);

    const speak = screen.getByRole("button", { name: "Press to speak" });
    const prompt = screen.getByRole("textbox", { name: "Message" });
    const send = screen.getByRole("button", { name: "Send" });
    const form = prompt.closest("form");

    expect({
      promptTag: prompt.tagName,
      sendType: send.getAttribute("type"),
      sendInk: tokenFlags(send, SEND_INK),
      speakDanger: tokenFlags(speak, DANGER_WASH),
      inOneForm: form !== null && form.contains(speak) && form.contains(send),
      ...rowFacts(speak, prompt, send),
    }).toEqual({
      promptTag: "TEXTAREA",
      sendType: "submit",
      sendInk: {
        "min-h-11": true,
        rounded: true,
        border: true,
        "bg-fg": true,
        "text-canvas": true,
      },
      speakDanger: {
        "bg-danger-bg": false,
        "text-danger": false,
      },
      inOneForm: true,
      flexRow: true,
      order: ["Press to speak", "Message", "Send"],
    });
  });

  it("sends on Enter without a newline, breaks the line on Shift+Enter, and ignores a composing Enter", async () => {
    const fetchMock = installFetch();
    const restoreEnter = installBrowserEnter();
    try {
      render(<VoiceInputBar sessionId={SESSION_ID} model={TEXT_MODEL} />);

      const composing = typePrompt(PROMPT);
      fireEvent.keyDown(composing, { key: "Enter", isComposing: true });
      const ime = typePrompt(PROMPT);
      fireEvent.keyDown(ime, { key: "Enter", keyCode: 229 });
      expect(fetchMock).not.toHaveBeenCalled();

      const plain = typePrompt(PROMPT);
      fireEvent.keyDown(plain, { key: "Enter" });
      await waitFor(() => {
        expect(fetchMock).toHaveBeenCalledTimes(1);
      });
      expect({
        ...postedPrompt(fetchMock, 0),
        valueHasNewline: plain.value.includes("\n"),
      }).toEqual({
        url: INPUT_PATH,
        method: "POST",
        text: PROMPT,
        valueHasNewline: false,
      });

      fetchMock.mockClear();
      const shifted = typePrompt(PROMPT);
      fireEvent.keyDown(shifted, { key: "Enter", shiftKey: true });
      expect({
        calls: fetchMock.mock.calls.length,
        value: shifted.value,
      }).toEqual({
        calls: 0,
        value: `${PROMPT}\n`,
      });
    } finally {
      restoreEnter();
    }
  });
});
