import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { AppliedServerEvent } from "../realtime/wsClient";
import { RichBlockCard, type RichBlock } from "./RichBlockCard";
import { DiffDrawer, SessionStream } from "./SessionStream";

const ACCEPT = "application/json, application/problem+json";
const PROJECT_ID = "proj_alpha";
const FIRST_FILE = "web/src/main.tsx";
const SECOND_FILE = "internal/vcs/git.go";
const FIRST_HUNK = "@@ -1 +1,2 @@\n+phone viewport shell";
const SECOND_HUNK = "@@ -10 +10,2 @@\n+diff reader";
const PHONE_WIDTH_PX = 390;
const PHONE_HEIGHT_PX = 640;
const ROW_HEIGHT_PX = 48;
const VISIBLE_WINDOW_LIMIT = 50;

function longCode(): string {
  const wideLine = `const wideToken = "${"w".repeat(360)}";`;
  const rest = Array.from(
    { length: 47 },
    (_, index) => `const line_${index + 1} = ${index + 1};`,
  );
  return [wideLine, ...rest].join("\n");
}

function scrollsHorizontally(node: HTMLElement): boolean {
  const overflowX = getComputedStyle(node).overflowX;
  if (overflowX === "auto" || overflowX === "scroll") {
    return true;
  }
  const classes = new Set((node.getAttribute("class") ?? "").split(/\s+/));
  return (
    classes.has("overflow-x-auto") ||
    classes.has("overflow-x-scroll") ||
    classes.has("overflow-auto") ||
    classes.has("overflow-scroll")
  );
}

function expectHorizontalScroller(card: HTMLElement, content: HTMLElement): void {
  let node: HTMLElement | null = content;
  while (node !== null) {
    if (scrollsHorizontally(node)) {
      expect(card.contains(node)).toBe(true);
      expect(node).not.toBe(document.body);
      expect(node).not.toBe(document.documentElement);
      return;
    }
    if (node === card) {
      break;
    }
    node = node.parentElement;
  }
  throw new Error(
    "wide content is not inside a horizontal scroller, so the page would grow",
  );
}

function deepestByText(container: HTMLElement, pattern: RegExp): HTMLElement {
  const matches = within(container).getAllByText(pattern);
  const deepest = matches.find(
    (element) =>
      !matches.some((other) => other !== element && element.contains(other)),
  );
  if (deepest === undefined) {
    throw new Error(`missing text ${String(pattern)}`);
  }
  return deepest;
}

function expectTruncationCue(card: HTMLElement): void {
  const text = card.textContent ?? "";
  const labelled = within(card).queryByLabelText(/truncat/i);
  if (/truncat/i.test(text) || labelled !== null) {
    return;
  }
  throw new Error(
    "long code blob is missing a truncation cue (text or accessible name matching /truncat/i)",
  );
}

function jsonResponse(body: unknown, status = 200): Response {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json" },
  });
}

function requestUrl(input: RequestInfo | URL): URL {
  if (typeof input === "string") {
    return new URL(input, "http://roam.local");
  }
  if (input instanceof URL) {
    return input;
  }
  return new URL(input.url, "http://roam.local");
}

function isProjectDiff(url: URL, projectId: string): boolean {
  return url.pathname === `/api/v1/projects/${projectId}/diff`;
}

function fileParams(url: URL): readonly string[] {
  return url.searchParams.getAll("file");
}

function expectClientGet(init: RequestInit | undefined): void {
  expect(init?.method ?? "GET").toBe("GET");
  expect(init?.credentials).toBe("same-origin");
  const headers = new Headers(init?.headers);
  expect(headers.get("Accept")).toBe(ACCEPT);
}

interface ObservedRequest {
  readonly url: URL;
  readonly init: RequestInit | undefined;
}

function observedRequests(
  calls: ReadonlyArray<readonly [RequestInfo | URL, RequestInit?]>,
): ObservedRequest[] {
  return calls.map((call) => ({
    url: requestUrl(call[0]),
    init: call[1],
  }));
}

function layoutHeight(element: Element): number {
  if (!(element instanceof HTMLElement)) {
    return PHONE_HEIGHT_PX;
  }
  const role = element.getAttribute("role");
  if (element.tagName === "LI" || role === "listitem") {
    return ROW_HEIGHT_PX;
  }
  return PHONE_HEIGHT_PX;
}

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

function installPhoneViewport(): () => void {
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

  elementProto.getBoundingClientRect = function getBoundingClientRect(
    this: Element,
  ): DOMRect {
    return new DOMRect(0, 0, PHONE_WIDTH_PX, layoutHeight(this));
  };
  Object.defineProperty(elementProto, "clientHeight", {
    configurable: true,
    enumerable: true,
    get(this: Element): number {
      return layoutHeight(this);
    },
  });
  Object.defineProperty(elementProto, "clientWidth", {
    configurable: true,
    enumerable: true,
    get(): number {
      return PHONE_WIDTH_PX;
    },
  });
  Object.defineProperty(htmlProto, "offsetHeight", {
    configurable: true,
    enumerable: true,
    get(this: HTMLElement): number {
      return layoutHeight(this);
    },
  });
  Object.defineProperty(htmlProto, "offsetWidth", {
    configurable: true,
    enumerable: true,
    get(): number {
      return PHONE_WIDTH_PX;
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

describe("Rich blocks and session stream", () => {
  let restoreClipboard: (() => void) | null = null;

  afterEach(() => {
    cleanup();
    vi.restoreAllMocks();
    if (restoreClipboard !== null) {
      restoreClipboard();
      restoreClipboard = null;
    }
  });

  it("renders all four block kinds, including an empty markdown block, with a truncation cue, Copy, and a horizontal scroller", async () => {
    const code = longCode();
    const blocks: readonly RichBlock[] = [
      { kind: "markdown", title: "Empty note", content: "" },
      {
        kind: "markdown",
        title: "Answer",
        content: "The parser accepts an empty document.",
      },
      { kind: "code_blob", title: "parser.ts", language: "ts", content: code },
      {
        kind: "diff_hunk",
        title: "parser.ts diff",
        language: "diff",
        content: "@@ -1,2 +1,2 @@\n+added line",
      },
      {
        kind: "terminal",
        title: "Build log",
        content: "$ go test\nok roam",
      },
    ];

    const writeText = vi.fn<(text: string) => Promise<void>>(async () => {});
    const previousClipboard = Object.getOwnPropertyDescriptor(
      navigator,
      "clipboard",
    );
    Object.defineProperty(navigator, "clipboard", {
      configurable: true,
      value: { writeText },
    });
    restoreClipboard = () => {
      restoreDescriptor(navigator, "clipboard", previousClipboard);
    };

    render(
      <div style={{ width: `${PHONE_WIDTH_PX}px` }}>
        {blocks.map((block) => (
          <RichBlockCard key={block.title ?? block.kind} block={block} />
        ))}
      </div>,
    );

    expect(screen.getByRole("article", { name: "Empty note" })).toBeInTheDocument();
    expect(screen.getByRole("article", { name: "Answer" })).toHaveTextContent(
      "The parser accepts an empty document.",
    );
    const codeCard = screen.getByRole("article", { name: "parser.ts" });
    expect(codeCard).toHaveTextContent("const wideToken");
    expect(screen.getByRole("article", { name: "parser.ts diff" })).toHaveTextContent(
      "+added line",
    );
    expect(screen.getByRole("article", { name: "Build log" })).toHaveTextContent(
      "$ go test",
    );
    expect(screen.getByRole("article", { name: "Build log" })).toHaveTextContent(
      "ok roam",
    );

    expectTruncationCue(codeCard);

    const copy = within(codeCard).getByRole("button", { name: "Copy" });
    fireEvent.click(copy);
    await waitFor(() => {
      expect(writeText).toHaveBeenCalledWith(code);
    });

    const wide = deepestByText(codeCard, /const wideToken/);
    expectHorizontalScroller(codeCard, wide);
  });

  it("mounts only the visible window for 1000 session events", () => {
    // jsdom reports 0-size boxes. Pin a 390×640 phone viewport and 48px rows
    // so a virtualizer has a real visible window. The stub still mounts every row.
    const restoreViewport = installPhoneViewport();
    try {
      const events: readonly AppliedServerEvent[] = Array.from(
        { length: 1000 },
        (_, index) => ({
          id: index + 1,
          sessionId: "sess_stream",
          type: "event.chunk",
          text: `stream-line-${index + 1}`,
        }),
      );

      render(<SessionStream events={events} />);

      const list = screen.getByRole("list", { name: "Session stream" });
      const rows = within(list).getAllByRole("listitem");
      expect(rows.length).toBeGreaterThan(0);
      expect(rows.length).toBeLessThan(VISIBLE_WINDOW_LIMIT);
      expect(within(list).getByText("stream-line-1")).toBeInTheDocument();
      expect(within(list).queryByText("stream-line-1000")).not.toBeInTheDocument();
    } finally {
      restoreViewport();
    }
  });

  it("fetches only the tapped file hunk from the project diff endpoint", async () => {
    const fetchMock = vi.spyOn(globalThis, "fetch").mockImplementation((input) => {
      const url = requestUrl(input);
      if (isProjectDiff(url, PROJECT_ID) && url.searchParams.get("stat") === "1") {
        return Promise.resolve(
          jsonResponse({
            files: [
              { path: FIRST_FILE, additions: 3, deletions: 1 },
              { path: SECOND_FILE, additions: 8, deletions: 0 },
            ],
          }),
        );
      }
      const file = url.searchParams.get("file");
      if (isProjectDiff(url, PROJECT_ID) && file === FIRST_FILE) {
        return Promise.resolve(
          jsonResponse({
            path: FIRST_FILE,
            hunk: FIRST_HUNK,
            truncated: false,
          }),
        );
      }
      if (isProjectDiff(url, PROJECT_ID) && file === SECOND_FILE) {
        return Promise.resolve(
          jsonResponse({
            path: SECOND_FILE,
            hunk: SECOND_HUNK,
            truncated: false,
          }),
        );
      }
      return Promise.resolve(
        new Response(JSON.stringify({ title: "not found" }), {
          status: 404,
          headers: { "Content-Type": "application/problem+json" },
        }),
      );
    });

    render(<DiffDrawer projectId={PROJECT_ID} />);

    await waitFor(() => {
      const calls = observedRequests(fetchMock.mock.calls);
      const statCalls = calls.filter(
        (call) =>
          isProjectDiff(call.url, PROJECT_ID) &&
          call.url.searchParams.get("stat") === "1" &&
          fileParams(call.url).length === 0,
      );
      expect(statCalls).toHaveLength(1);
      const statCall = statCalls[0];
      if (statCall === undefined) {
        throw new Error("expected stat request");
      }
      expectClientGet(statCall.init);
      expect(calls.flatMap((call) => fileParams(call.url))).toEqual([]);
    });

    const firstFile = await screen.findByRole("button", {
      name: new RegExp(FIRST_FILE.replace(/[.*+?^${}()|[\]\\]/g, "\\$&")),
    });
    const secondFile = screen.getByRole("button", {
      name: new RegExp(SECOND_FILE.replace(/[.*+?^${}()|[\]\\]/g, "\\$&")),
    });
    expect(observedRequests(fetchMock.mock.calls).flatMap((call) => fileParams(call.url))).toEqual(
      [],
    );

    fireEvent.click(firstFile);

    await waitFor(() => {
      expect(
        observedRequests(fetchMock.mock.calls).flatMap((call) => fileParams(call.url)),
      ).toEqual([FIRST_FILE]);
    });

    const fileCall = observedRequests(fetchMock.mock.calls).find((call) =>
      fileParams(call.url).includes(FIRST_FILE),
    );
    if (fileCall === undefined) {
      throw new Error("expected file hunk request");
    }
    expect(isProjectDiff(fileCall.url, PROJECT_ID)).toBe(true);
    expect(fileCall.url.searchParams.get("stat")).toBeNull();
    expectClientGet(fileCall.init);
    expect(screen.getByText(/phone viewport shell/)).toBeInTheDocument();
    expect(screen.queryByText(/diff reader/)).not.toBeInTheDocument();

    fireEvent.click(secondFile);

    await waitFor(() => {
      expect(
        observedRequests(fetchMock.mock.calls).flatMap((call) => fileParams(call.url)),
      ).toEqual([FIRST_FILE, SECOND_FILE]);
    });
    expect(await screen.findByText(/diff reader/)).toBeInTheDocument();
  });
});
