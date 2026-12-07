import { act, cleanup, render, screen } from "@testing-library/react";
import type { ReactElement } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { AppliedServerEvent } from "../realtime/wsClient";
import type { SessionStatus } from "./SessionList";
import { SessionStream } from "./SessionStream";

const SESSION_ID = "sess_stream";
const VIEW_WIDTH_PX = 390;
const VIEW_HEIGHT_PX = 640;
const HELLO_CHUNK = "Hello";
const ERROR_TEXT = "context full";
const TERMINAL_CHUNK = "pty-chunk";
const QUIET_BEFORE_MS = 399;
const QUIET_REST_MS = 1;

const helloChunk: AppliedServerEvent = {
  id: 1,
  sessionId: SESSION_ID,
  type: "event.chunk",
  stream: "assistant",
  text: HELLO_CHUNK,
};

const errorEvent: AppliedServerEvent = {
  id: 2,
  sessionId: SESSION_ID,
  type: "event.error",
  text: ERROR_TEXT,
};

const terminalChunk: AppliedServerEvent = {
  id: 3,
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
    this.matches = query.includes("prefers-reduced-motion") && query.includes("reduce");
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

describe("SessionStream thinking progress", () => {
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

  it("shows Thinking on a progress element while running with no events", () => {
    render(streamView("running", []));

    const progress = screen.getByRole("progressbar", { name: "Thinking" });
    expect(progress).not.toHaveAttribute("aria-live");
    const word = screen.getByText("Thinking");
    expect(word.tagName).not.toBe("PROGRESS");
    expect(progress.contains(word)).toBe(false);
  });

  it("hides Thinking while an assistant chunk is younger than 400ms and shows it after 400ms", () => {
    const { rerender } = render(streamView("running", []));
    expect(screen.getByRole("progressbar", { name: "Thinking" })).toBeInTheDocument();

    rerender(streamView("running", [helloChunk]));
    expect(screen.queryByRole("progressbar", { name: "Thinking" })).not.toBeInTheDocument();

    advanceQuiet(QUIET_BEFORE_MS);
    expect(screen.queryByRole("progressbar", { name: "Thinking" })).not.toBeInTheDocument();

    advanceQuiet(QUIET_REST_MS);
    expect(screen.getByRole("progressbar", { name: "Thinking" })).toBeInTheDocument();
  });

  it("hides Thinking immediately when status leaves running", () => {
    const { rerender } = render(streamView("running", []));
    expect(screen.getByRole("progressbar", { name: "Thinking" })).toBeInTheDocument();

    rerender(streamView("waiting_permission", []));
    expect(screen.queryByRole("progressbar", { name: "Thinking" })).not.toBeInTheDocument();

    rerender(streamView("running", [errorEvent]));
    expect(screen.getByRole("progressbar", { name: "Thinking" })).toBeInTheDocument();
    expect(screen.getByRole("alert")).toHaveTextContent(ERROR_TEXT);

    rerender(streamView("failed", [errorEvent]));
    expect(screen.queryByRole("progressbar", { name: "Thinking" })).not.toBeInTheDocument();
    expect(screen.getByRole("alert")).toHaveTextContent(ERROR_TEXT);
  });

  it("keeps Thinking outside the terminal and does not animate it", () => {
    restoreMotion = installReducedMotion();
    render(streamView("running", [terminalChunk], true));

    const terminal = screen.getByRole("region", { name: "Terminal" });
    const progress = screen.getByRole("progressbar", { name: "Thinking" });
    expect(terminal.contains(progress)).toBe(false);
    expect(animateTokens(progress)).toEqual([]);
  });
});
