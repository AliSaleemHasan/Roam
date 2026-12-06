import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { AppliedServerEvent } from "../realtime/wsClient";
import { SessionStream } from "./SessionStream";

const SESSION_ID = "sess_stream";
const VIEW_WIDTH_PX = 390;
const VIEW_HEIGHT_PX = 640;
const RESIZE_MIN = 1;
const RESIZE_MAX = 500;
const FIRST_CHUNK = "pty-chunk-alpha";
const SECOND_CHUNK = "pty-chunk-beta";
const USER_PROMPT = "fix the parser";
const BLOCK_TITLE = "main.go";
const BLOCK_BODY = "package main";
const ERROR_TEXT = "context full";

function restoreDescriptor(
  target: object,
  key: string,
  descriptor: PropertyDescriptor | undefined,
): void {
  if (descriptor === undefined) {
    Reflect.deleteProperty(target, key);
    return;
  }
  Object.defineProperty(target, key, descriptor);
}

function installViewport(): () => void {
  const elementProto = Element.prototype;
  const htmlProto = HTMLElement.prototype;
  const previousRect = Object.getOwnPropertyDescriptor(
    elementProto,
    "getBoundingClientRect",
  );
  const previousClientHeight = Object.getOwnPropertyDescriptor(
    elementProto,
    "clientHeight",
  );
  const previousClientWidth = Object.getOwnPropertyDescriptor(
    elementProto,
    "clientWidth",
  );
  const previousOffsetHeight = Object.getOwnPropertyDescriptor(
    htmlProto,
    "offsetHeight",
  );
  const previousOffsetWidth = Object.getOwnPropertyDescriptor(
    htmlProto,
    "offsetWidth",
  );

  elementProto.getBoundingClientRect = function getBoundingClientRect(): DOMRect {
    return new DOMRect(0, 0, VIEW_WIDTH_PX, VIEW_HEIGHT_PX);
  };
  Object.defineProperty(elementProto, "clientHeight", {
    configurable: true,
    enumerable: true,
    get(): number {
      return VIEW_HEIGHT_PX;
    },
  });
  Object.defineProperty(elementProto, "clientWidth", {
    configurable: true,
    enumerable: true,
    get(): number {
      return VIEW_WIDTH_PX;
    },
  });
  Object.defineProperty(htmlProto, "offsetHeight", {
    configurable: true,
    enumerable: true,
    get(): number {
      return VIEW_HEIGHT_PX;
    },
  });
  Object.defineProperty(htmlProto, "offsetWidth", {
    configurable: true,
    enumerable: true,
    get(): number {
      return VIEW_WIDTH_PX;
    },
  });

  return () => {
    restoreDescriptor(elementProto, "getBoundingClientRect", previousRect);
    restoreDescriptor(elementProto, "clientHeight", previousClientHeight);
    restoreDescriptor(elementProto, "clientWidth", previousClientWidth);
    restoreDescriptor(htmlProto, "offsetHeight", previousOffsetHeight);
    restoreDescriptor(htmlProto, "offsetWidth", previousOffsetWidth);
  };
}

function isReportedSize(value: unknown): value is number {
  return (
    typeof value === "number" &&
    Number.isInteger(value) &&
    value >= RESIZE_MIN &&
    value <= RESIZE_MAX
  );
}

function isResizeFrame(frame: Record<string, unknown>): boolean {
  return (
    frame["type"] === "terminal.resize" &&
    isReportedSize(frame["rows"]) &&
    isReportedSize(frame["cols"])
  );
}

function sentFrames(
  sendFrame: { readonly mock: { readonly calls: ReadonlyArray<readonly [Record<string, unknown>]> } },
): readonly Record<string, unknown>[] {
  return sendFrame.mock.calls.map((call) => call[0]);
}

function expectChunksInOrder(terminal: HTMLElement, chunks: readonly string[]): void {
  const text = terminal.textContent ?? "";
  let previous = -1;
  for (const chunk of chunks) {
    const index = text.indexOf(chunk, previous + 1);
    if (index < 0) {
      throw new Error(`terminal view is missing chunk ${chunk} in order`);
    }
    previous = index;
  }
}

function ancestorHasClass(element: HTMLElement, token: string): boolean {
  let node: HTMLElement | null = element;
  while (node !== null) {
    const className = node.getAttribute("class") ?? "";
    if (className.split(/\s+/).includes(token)) {
      return true;
    }
    node = node.parentElement;
  }
  return false;
}

function expectDangerStyling(alert: HTMLElement): void {
  const tokens = ["text-danger", "bg-danger-bg", "border-danger-border"] as const;
  for (const token of tokens) {
    if (!ancestorHasClass(alert, token)) {
      throw new Error(`event.error is missing visible danger style ${token}`);
    }
  }
}

describe("SessionStream terminal and structured events", () => {
  let restoreViewport: (() => void) | null = null;

  afterEach(() => {
    cleanup();
    vi.restoreAllMocks();
    if (restoreViewport !== null) {
      restoreViewport();
      restoreViewport = null;
    }
  });

  it("shows terminal chunks in a terminal view, reports resize, and sends keystrokes", async () => {
    restoreViewport = installViewport();
    const sendFrame = vi.fn<(payload: Record<string, unknown>) => boolean>(
      () => true,
    );
    const events: readonly AppliedServerEvent[] = [
      {
        id: 1,
        sessionId: SESSION_ID,
        type: "event.chunk",
        text: FIRST_CHUNK,
        stream: "terminal",
      },
      {
        id: 2,
        sessionId: SESSION_ID,
        type: "event.chunk",
        text: SECOND_CHUNK,
        stream: "terminal",
      },
    ];

    render(<SessionStream events={events} sendFrame={sendFrame} />);

    const terminal = screen.getByRole("region", { name: "Terminal" });
    expectChunksInOrder(terminal, [FIRST_CHUNK, SECOND_CHUNK]);
    expect(
      screen.queryByRole("list", { name: "Session stream" }),
    ).not.toBeInTheDocument();

    await waitFor(() => {
      const reported = sentFrames(sendFrame).filter(isResizeFrame);
      if (reported.length === 0) {
        throw new Error(
          "terminal view did not report terminal.resize with integer rows and cols",
        );
      }
    });

    const input = within(terminal).getByRole("textbox", { name: "Terminal input" });
    fireEvent.keyDown(input, { key: "q", code: "KeyQ", keyCode: 81 });

    expect(
      sentFrames(sendFrame).filter((frame) => frame["type"] === "terminal.input"),
    ).toEqual([{ type: "terminal.input", data: "q" }]);
  });

  it("renders blocks as cards, user prompts, and styled errors", () => {
    restoreViewport = installViewport();
    const events: readonly AppliedServerEvent[] = [
      {
        id: 1,
        sessionId: SESSION_ID,
        type: "event.input",
        text: USER_PROMPT,
      },
      {
        id: 2,
        sessionId: SESSION_ID,
        type: "event.block",
        text: `${BLOCK_BODY}\n`,
        block: {
          kind: "code_blob",
          title: BLOCK_TITLE,
          language: "go",
          content: `${BLOCK_BODY}\n`,
        },
      },
      {
        id: 3,
        sessionId: SESSION_ID,
        type: "event.error",
        text: ERROR_TEXT,
      },
    ];

    render(<SessionStream events={events} />);

    expect(screen.getByText(USER_PROMPT)).toBeInTheDocument();
    expect(screen.getByText(BLOCK_BODY)).toBeInTheDocument();
    expect(screen.getByText(ERROR_TEXT)).toBeInTheDocument();

    const card = screen.getByRole("article", { name: BLOCK_TITLE });
    expect(card).toHaveTextContent(BLOCK_BODY);
    expect(within(card).getByRole("button", { name: "Copy" })).toBeInTheDocument();
    expect(card).not.toHaveTextContent(USER_PROMPT);
    expect(card).not.toHaveTextContent(ERROR_TEXT);

    const prompt = screen.getByRole("group", { name: "User prompt" });
    expect(prompt).toHaveTextContent(USER_PROMPT);
    expect(prompt).not.toHaveTextContent(BLOCK_BODY);
    expect(prompt).not.toHaveTextContent(ERROR_TEXT);

    const alert = screen.getByRole("alert");
    expect(alert).toHaveTextContent(ERROR_TEXT);
    expect(alert).not.toHaveTextContent(BLOCK_BODY);
    expect(alert).not.toHaveTextContent(USER_PROMPT);
    expectDangerStyling(alert);
  });
});
