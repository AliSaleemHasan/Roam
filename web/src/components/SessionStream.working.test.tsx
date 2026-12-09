import { act, cleanup, render, screen, within } from "@testing-library/react";
import type { ReactElement } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { AppliedServerEvent } from "../realtime/wsClient";
import type { SessionStatus } from "./SessionList";
import { SessionStream, type SessionStreamProps } from "./SessionStream";

const SESSION_ID = "sess_stream";
const VIEW_WIDTH_PX = 390;
const VIEW_HEIGHT_PX = 640;
const PROMPT = "fix the parser";
const THOUGHT_TEXT = "pondering-the-file-layout";
const REPLY_TEXT = "The parser is fixed.";
const ERROR_TEXT = "context full";
const QUIET_BEFORE_MS = 399;
const QUIET_REST_MS = 1;
const NOT_RUNNING: SessionStatus = "paused_resumable";

const userInput: AppliedServerEvent = {
  id: 1,
  sessionId: SESSION_ID,
  type: "event.input",
  text: PROMPT,
};

const thoughtChunk: AppliedServerEvent = {
  id: 2,
  sessionId: SESSION_ID,
  type: "event.chunk",
  stream: "thought",
  text: THOUGHT_TEXT,
};

const replyChunk: AppliedServerEvent = {
  id: 3,
  sessionId: SESSION_ID,
  type: "event.chunk",
  stream: "assistant",
  text: REPLY_TEXT,
};

const errorEvent: AppliedServerEvent = {
  id: 4,
  sessionId: SESSION_ID,
  type: "event.error",
  text: ERROR_TEXT,
};

type StreamViewProps = SessionStreamProps & {
  readonly pendingSend: boolean;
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

function streamView({
  events,
  status,
  pendingSend,
}: StreamViewProps): ReactElement {
  const props: StreamViewProps = { events, status, pendingSend };
  return <SessionStream {...props} />;
}

function advanceQuiet(ms: number): void {
  act(() => {
    vi.advanceTimersByTime(ms);
  });
}

function expectVisibleStatus(name: RegExp): HTMLElement {
  const status = screen.getByRole("status", { name });
  expect(status).toBeVisible();
  return status;
}

function expectActivityStatusGone(): void {
  expect(screen.queryByRole("status", { name: /Working/ })).not.toBeInTheDocument();
  expect(screen.queryByRole("status", { name: /Thinking/ })).not.toBeInTheDocument();
}

function expectThoughtNotATranscriptRow(thought: string): void {
  const list = screen.getByRole("list", { name: "Session stream" });
  const rows = within(list).queryAllByRole("listitem");
  for (const row of rows) {
    expect(row).not.toHaveTextContent(thought);
  }
  expect(list).not.toHaveTextContent(thought);
}

describe("SessionStream working indicator", () => {
  let restoreViewport: (() => void) | null = null;

  beforeEach(() => {
    vi.useFakeTimers({
      toFake: ["setTimeout", "clearTimeout", "setInterval", "clearInterval", "Date"],
    });
    restoreViewport = installViewport();
  });

  afterEach(() => {
    cleanup();
    if (restoreViewport !== null) {
      restoreViewport();
      restoreViewport = null;
    }
    vi.useRealTimers();
  });

  it("shows Working on pendingSend before input, Thinking while thought is on the turn, and clears that status on settle or error", () => {
    const { rerender } = render(
      streamView({
        status: NOT_RUNNING,
        events: [],
        pendingSend: true,
      }),
    );

    expectVisibleStatus(/Working/);
    expect(screen.queryByRole("group", { name: "User prompt" })).not.toBeInTheDocument();

    rerender(
      streamView({
        status: "running",
        events: [userInput, thoughtChunk],
        pendingSend: false,
      }),
    );

    const thinking = expectVisibleStatus(/Thinking/);
    expect(thinking).not.toHaveAccessibleName(new RegExp(THOUGHT_TEXT));
    expect(screen.getByRole("group", { name: "User prompt" })).toHaveTextContent(PROMPT);
    expectThoughtNotATranscriptRow(THOUGHT_TEXT);

    advanceQuiet(QUIET_BEFORE_MS + QUIET_REST_MS);
    expectVisibleStatus(/Thinking/);
    expectThoughtNotATranscriptRow(THOUGHT_TEXT);

    rerender(
      streamView({
        status: "running",
        events: [userInput, thoughtChunk, replyChunk],
        pendingSend: false,
      }),
    );
    advanceQuiet(QUIET_BEFORE_MS + QUIET_REST_MS);
    expect(screen.getByRole("list", { name: "Session stream" })).toHaveTextContent(REPLY_TEXT);
    expectThoughtNotATranscriptRow(THOUGHT_TEXT);
    expectActivityStatusGone();

    rerender(
      streamView({
        status: "running",
        events: [userInput, thoughtChunk],
        pendingSend: false,
      }),
    );
    expectVisibleStatus(/Thinking/);

    rerender(
      streamView({
        status: "running",
        events: [userInput, thoughtChunk, errorEvent],
        pendingSend: true,
      }),
    );
    expect(screen.getByRole("alert")).toHaveTextContent(ERROR_TEXT);
    expectActivityStatusGone();
  });
});
