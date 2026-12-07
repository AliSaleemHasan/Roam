import { act, cleanup, render, screen } from "@testing-library/react";
import type { ReactElement } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { AppliedServerEvent } from "../realtime/wsClient";
import type { SessionStatus } from "./SessionList";
import { SessionStream } from "./SessionStream";

const SESSION_ID = "sess_stream";
const VIEW_WIDTH_PX = 390;
const VIEW_HEIGHT_PX = 640;
const FIRST_PROMPT = "fix the parser";
const SECOND_PROMPT = "ship the mark";
const HELLO_CHUNK = "Hello";
const TAIL_CHUNK = "tail";
const TERMINAL_CHUNK = "pty-chunk";
const QUIET_BEFORE_MS = 399;
const QUIET_REST_MS = 1;
const HIDDEN_STATUSES: readonly SessionStatus[] = [
  "waiting_permission",
  "paused_resumable",
  "completed",
  "failed",
];

const firstInput: AppliedServerEvent = {
  id: 1,
  sessionId: SESSION_ID,
  type: "event.input",
  text: FIRST_PROMPT,
};

const helloChunk: AppliedServerEvent = {
  id: 2,
  sessionId: SESSION_ID,
  type: "event.chunk",
  stream: "assistant",
  text: HELLO_CHUNK,
};

const tailChunk: AppliedServerEvent = {
  id: 3,
  sessionId: SESSION_ID,
  type: "event.chunk",
  stream: "assistant",
  text: TAIL_CHUNK,
};

const secondInput: AppliedServerEvent = {
  id: 4,
  sessionId: SESSION_ID,
  type: "event.input",
  text: SECOND_PROMPT,
};

const terminalChunk: AppliedServerEvent = {
  id: 5,
  sessionId: SESSION_ID,
  type: "event.chunk",
  stream: "terminal",
  text: TERMINAL_CHUNK,
};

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

class ReducedMotionQuery extends EventTarget implements MediaQueryList {
  readonly matches: boolean;
  readonly media: string;
  onchange: MediaQueryList["onchange"] = null;

  constructor(query: string) {
    super();
    this.media = query;
    this.matches = /\bprefers-reduced-motion:\s*reduce\b/.test(query);
  }

  addListener(): void {}

  removeListener(): void {}
}

function installReducedMotion(): () => void {
  const previous = Object.getOwnPropertyDescriptor(window, "matchMedia");
  const matchMedia = (query: string): MediaQueryList => new ReducedMotionQuery(query);
  Object.defineProperty(window, "matchMedia", {
    configurable: true,
    writable: true,
    value: matchMedia,
  });
  return () => {
    restoreDescriptor(window, "matchMedia", previous);
  };
}

function streamView(
  status: SessionStatus,
  events: readonly AppliedServerEvent[],
  pty = false,
): ReactElement {
  return <SessionStream events={events} pty={pty} status={status} />;
}

function animateTokens(element: HTMLElement): readonly string[] {
  return (element.getAttribute("class") ?? "")
    .split(/\s+/)
    .filter((token) => token.includes("animate"));
}

function advanceQuiet(ms: number): void {
  act(() => {
    vi.advanceTimersByTime(ms);
  });
}

function expectNoResponseMark(): void {
  expect(screen.queryByRole("progressbar", { name: "Responding" })).not.toBeInTheDocument();
  expect(screen.queryByRole("progressbar", { name: "Thinking" })).not.toBeInTheDocument();
}

function expectResponding(): HTMLElement {
  const progress = screen.getByRole("progressbar", { name: "Responding" });
  expect(progress.tagName).toBe("PROGRESS");
  expect(progress).not.toHaveAttribute("aria-live");
  const word = screen.getByText("Responding");
  expect(word.tagName).not.toBe("PROGRESS");
  expect(progress.contains(word)).toBe(false);
  expect(word.parentElement).toBe(progress.parentElement);
  expect(screen.queryByRole("progressbar", { name: "Thinking" })).not.toBeInTheDocument();
  return progress;
}

function expectRespondingOutsideTerminal(): void {
  const progress = expectResponding();
  const word = screen.getByText("Responding");
  const terminal = screen.getByRole("region", { name: "Terminal" });
  expect(terminal.contains(progress)).toBe(false);
  expect(terminal.contains(word)).toBe(false);
}

describe("SessionStream response mark", () => {
  let restoreViewport: (() => void) | null = null;
  let restoreMotion: (() => void) | null = null;

  beforeEach(() => {
    vi.useFakeTimers({
      toFake: ["setTimeout", "clearTimeout", "setInterval", "clearInterval", "Date"],
    });
    restoreViewport = installViewport();
  });

  afterEach(() => {
    cleanup();
    if (restoreMotion !== null) {
      restoreMotion();
      restoreMotion = null;
    }
    if (restoreViewport !== null) {
      restoreViewport();
      restoreViewport = null;
    }
    vi.useRealTimers();
  });

  it("hides the response mark while running with no input", () => {
    const { rerender } = render(streamView("running", []));

    expectNoResponseMark();

    rerender(streamView("running", [helloChunk]));
    advanceQuiet(QUIET_BEFORE_MS);
    expectNoResponseMark();
    advanceQuiet(QUIET_REST_MS);
    expectNoResponseMark();
  });

  it("shows Responding after an input until an assistant chunk stays quiet for 400ms", () => {
    const { rerender } = render(streamView("running", [firstInput]));
    expectResponding();

    rerender(streamView("running", [firstInput, helloChunk]));
    expectResponding();
    advanceQuiet(QUIET_BEFORE_MS);
    expectResponding();

    rerender(streamView("running", [firstInput, helloChunk, tailChunk]));
    expectResponding();
    advanceQuiet(QUIET_BEFORE_MS);
    expectResponding();
    advanceQuiet(QUIET_REST_MS);
    expectNoResponseMark();

    rerender(
      streamView("running", [firstInput, helloChunk, tailChunk, secondInput]),
    );
    expectResponding();
  });

  it("hides Responding 400ms after a terminal chunk and keeps it outside the terminal", () => {
    const { rerender } = render(streamView("running", [firstInput], true));
    expectRespondingOutsideTerminal();

    rerender(streamView("running", [firstInput, terminalChunk], true));
    expectRespondingOutsideTerminal();
    advanceQuiet(QUIET_BEFORE_MS);
    expectRespondingOutsideTerminal();
    advanceQuiet(QUIET_REST_MS);
    expectNoResponseMark();

    rerender(streamView("running", [firstInput, terminalChunk, secondInput], true));
    expectRespondingOutsideTerminal();
  });

  it("hides Responding immediately when status is not running", () => {
    const { rerender } = render(streamView("running", [firstInput]));
    expectResponding();

    for (const status of HIDDEN_STATUSES) {
      rerender(streamView("running", [firstInput]));
      expectResponding();
      rerender(streamView(status, [firstInput]));
      expectNoResponseMark();
      advanceQuiet(QUIET_BEFORE_MS + QUIET_REST_MS);
      expectNoResponseMark();
    }
  });

  it("does not animate the response progress under reduced motion", () => {
    restoreMotion = installReducedMotion();
    render(streamView("running", [firstInput]));

    const progress = expectResponding();
    expect(animateTokens(progress)).toEqual([]);
  });
});
