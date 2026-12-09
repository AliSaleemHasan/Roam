import {
  cleanup,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import type { AppliedServerEvent } from "../realtime/wsClient";
import { SessionStream } from "./SessionStream";

const SESSION_ID = "sess_markdown";
const VIEW_WIDTH_PX = 390;
const VIEW_HEIGHT_PX = 640;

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

function streamRows(list: HTMLElement): HTMLLIElement[] {
  return Array.from(list.children).filter(
    (child): child is HTMLLIElement => child.tagName === "LI",
  );
}

describe("SessionStream streaming Markdown", () => {
  let restoreViewport: (() => void) | null = null;

  afterEach(() => {
    cleanup();
    if (restoreViewport !== null) {
      restoreViewport();
      restoreViewport = null;
    }
  });

  it("merges consecutive assistant chunks into one turn and renders Markdown lists, links, inline code, and fenced code blocks", () => {
    restoreViewport = installViewport();
    const events: readonly AppliedServerEvent[] = [
      {
        id: 1,
        sessionId: SESSION_ID,
        type: "event.input",
        text: "Show the setup links and example",
      },
      {
        id: 2,
        sessionId: SESSION_ID,
        type: "event.chunk",
        stream: "assistant",
        text: "- Read [Roam Docs](https://roam.example/docs) and run `roam start`\n",
      },
      {
        id: 3,
        sessionId: SESSION_ID,
        type: "event.chunk",
        stream: "assistant",
        text: "- Check [API Guide](https://roam.example/api)\n\n```ts\n",
      },
      {
        id: 4,
        sessionId: SESSION_ID,
        type: "event.chunk",
        stream: "assistant",
        text: "const count: number = 42;\nexport default count;\n```",
      },
    ];

    render(<SessionStream events={events} status="completed" />);

    const list = screen.getByRole("list", { name: "Session stream" });
    const rows = streamRows(list);
    expect(rows).toHaveLength(2);

    const assistantRow = rows[1];
    expect(assistantRow).toBeDefined();
    if (assistantRow === undefined) {
      throw new Error("expected merged assistant row");
    }

    const nestedList = assistantRow.querySelector("ul");
    expect(nestedList).not.toBeNull();
    const nestedItems = nestedList?.querySelectorAll("li") ?? [];
    expect(nestedItems).toHaveLength(2);

    const docsLink = within(assistantRow).getByRole("link", {
      name: "Roam Docs",
    });
    expect(docsLink).toHaveAttribute("href", "https://roam.example/docs");
    expect(docsLink).toHaveAttribute("rel", "noopener noreferrer");

    const apiLink = within(assistantRow).getByRole("link", {
      name: "API Guide",
    });
    expect(apiLink).toHaveAttribute("href", "https://roam.example/api");
    expect(apiLink).toHaveAttribute("rel", "noopener noreferrer");

    const inlineCodes = Array.from(assistantRow.querySelectorAll("code")).filter(
      (code) => code.closest("pre") === null,
    );
    expect(inlineCodes.map((code) => code.textContent)).toContain("roam start");

    const fencedCode = assistantRow.querySelector("pre code");
    expect(fencedCode).not.toBeNull();
    expect(fencedCode?.textContent).toContain("const count: number = 42;");
    expect(assistantRow.textContent).toMatch(/typescript/i);
    expect(
      within(assistantRow).getByRole("button", { name: "Copy" }),
    ).toBeInTheDocument();

    expect(assistantRow.textContent).not.toContain(
      "[Roam Docs](https://roam.example/docs)",
    );
    expect(assistantRow.textContent).not.toContain("```ts");
  });

  it("keeps fenced code in the active streaming tail plain monospace while running and highlights asynchronously once settled", async () => {
    restoreViewport = installViewport();
    const events: readonly AppliedServerEvent[] = [
      {
        id: 1,
        sessionId: SESSION_ID,
        type: "event.input",
        text: "Write a counter helper",
      },
      {
        id: 2,
        sessionId: SESSION_ID,
        type: "event.chunk",
        stream: "assistant",
        text: "Here is the helper:\n\n```ts\nconst answer: number = 42;\nexport default answer;\n```",
      },
    ];

    const { rerender } = render(
      <SessionStream events={events} status="running" />,
    );

    const list = screen.getByRole("list", { name: "Session stream" });
    const rows = streamRows(list);
    expect(rows).toHaveLength(2);

    const tailRow = rows[1];
    expect(tailRow).toBeDefined();
    if (tailRow === undefined) {
      throw new Error("expected tail assistant row");
    }

    const codeElement = tailRow.querySelector("pre code");
    expect(codeElement).not.toBeNull();
    expect(codeElement?.textContent).toContain("const answer: number = 42;");
    expect(tailRow.querySelectorAll('[class*="hljs-"]')).toHaveLength(0);

    rerender(<SessionStream events={events} status="completed" />);

    await waitFor(() => {
      expect(
        tailRow.querySelectorAll('[class*="hljs-"]').length,
      ).toBeGreaterThan(0);
    });
    expect(tailRow.querySelector("pre code")?.textContent).toContain(
      "const answer: number = 42;",
    );
  });

  it("renders non-assistant chunks, user inputs, and errors as plain text without Markdown execution", () => {
    restoreViewport = installViewport();
    const inputText =
      "Check [Prompt Link](https://example.com/input) with **bold** and `cli`";
    const systemText =
      "- [System Link](https://example.com/system) and `sys_flag`";
    const errorText = "[Error Link](https://example.com/error) **failed**";

    const events: readonly AppliedServerEvent[] = [
      {
        id: 1,
        sessionId: SESSION_ID,
        type: "event.input",
        text: inputText,
      },
      {
        id: 2,
        sessionId: SESSION_ID,
        type: "event.chunk",
        text: systemText,
      },
      {
        id: 3,
        sessionId: SESSION_ID,
        type: "event.error",
        text: errorText,
      },
    ];

    render(<SessionStream events={events} status="completed" />);

    const list = screen.getByRole("list", { name: "Session stream" });
    const rows = streamRows(list);
    expect(rows).toHaveLength(3);

    expect(list.querySelectorAll("a")).toHaveLength(0);
    expect(list.querySelectorAll("strong")).toHaveLength(0);
    expect(list.querySelectorAll("code")).toHaveLength(0);
    expect(list.querySelectorAll("ul")).toHaveLength(0);

    expect(rows.map((row) => (row.textContent ?? "").trim())).toEqual([
      inputText,
      systemText,
      errorText,
    ]);
  });
});
