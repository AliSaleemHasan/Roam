import { cleanup, render, screen, within } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import type { AppliedServerEvent } from "../realtime/wsClient";
import { SessionStream } from "./SessionStream";

const SESSION_ID = "sess_stream";
const VIEW_WIDTH_PX = 390;
const VIEW_HEIGHT_PX = 640;
const USER_PROMPT = "fix the parser";
const HELLO_CHUNK = "Hello ";
const ROAM_CHUNK = "roam";
const JOINED_TURN = "Hello roam";
const ERROR_TEXT = "context full";
const TAIL_CHUNK = "tail";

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

function rowText(row: HTMLElement): string {
  return (row.textContent ?? "").trim();
}

function rowContaining(rows: readonly HTMLElement[], text: string): HTMLElement {
  const row = rows.find((candidate) => rowText(candidate) === text);
  if (row === undefined) {
    throw new Error(`session stream is missing a row whose text is exactly ${JSON.stringify(text)}`);
  }
  return row;
}

describe("SessionStream assistant turns", () => {
  let restoreViewport: (() => void) | null = null;

  afterEach(() => {
    cleanup();
    if (restoreViewport !== null) {
      restoreViewport();
      restoreViewport = null;
    }
  });

  it("joins consecutive assistant chunks into one row until a non-chunk event", () => {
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
        type: "event.chunk",
        stream: "assistant",
        text: HELLO_CHUNK,
      },
      {
        id: 3,
        sessionId: SESSION_ID,
        type: "event.chunk",
        stream: "assistant",
        text: ROAM_CHUNK,
      },
      {
        id: 4,
        sessionId: SESSION_ID,
        type: "event.error",
        text: ERROR_TEXT,
      },
      {
        id: 5,
        sessionId: SESSION_ID,
        type: "event.chunk",
        stream: "assistant",
        text: TAIL_CHUNK,
      },
    ];

    render(<SessionStream events={events} />);

    const list = screen.getByRole("list", { name: "Session stream" });
    const rows = within(list).getAllByRole("listitem");
    const texts = rows.map(rowText);

    expect(texts).toEqual([USER_PROMPT, JOINED_TURN, ERROR_TEXT, TAIL_CHUNK]);

    const prompt = within(list).getByRole("group", { name: "User prompt" });
    const promptRow = prompt.closest("li");
    if (!(promptRow instanceof HTMLElement)) {
      throw new Error("user prompt is not inside a session stream row");
    }
    expect(rowText(promptRow)).toBe(USER_PROMPT);
    expect(promptRow.textContent ?? "").not.toContain("Hello");
    expect(promptRow.textContent ?? "").not.toContain("roam");
    expect(promptRow.textContent ?? "").not.toContain(TAIL_CHUNK);

    const joined = rowContaining(rows, JOINED_TURN);
    expect(rowText(joined)).toBe(JOINED_TURN);

    const alert = within(list).getByRole("alert");
    expect(rowText(alert)).toBe(ERROR_TEXT);
    expect(joined.contains(alert)).toBe(false);

    const tail = rowContaining(rows, TAIL_CHUNK);
    expect(rowText(tail)).toBe(TAIL_CHUNK);
    expect(tail.textContent ?? "").not.toContain("Hello");
  });
});
