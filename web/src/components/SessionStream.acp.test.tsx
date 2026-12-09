import { cleanup, render, screen, within } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import type { AppliedServerEvent } from "../realtime/wsClient";
import { SessionStream } from "./SessionStream";

const SESSION_ID = "sess_acp";
const VIEW_WIDTH_PX = 390;
const VIEW_HEIGHT_PX = 640;
const THOUGHT_TEXT = "pondering-the-file-layout";
const GUIDE_HREF = "https://roam.example/guide";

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

function acpChunk(
  id: number,
  stream: "agent" | "thought",
  text: string,
): AppliedServerEvent {
  const event: AppliedServerEvent = {
    id,
    sessionId: SESSION_ID,
    type: "event.chunk",
    text,
  };
  Object.assign(event, { stream });
  return event;
}

describe("SessionStream ACP turns", () => {
  let restoreViewport: (() => void) | null = null;

  afterEach(() => {
    cleanup();
    if (restoreViewport !== null) {
      restoreViewport();
      restoreViewport = null;
    }
  });

  it("merges consecutive agent chunks into one Markdown turn and keeps thought text out of the transcript", () => {
    restoreViewport = installViewport();
    const events: readonly AppliedServerEvent[] = [
      acpChunk(1, "thought", THOUGHT_TEXT),
      acpChunk(2, "agent", `- See [Guide](${GUIDE_HREF})\n`),
      acpChunk(
        3,
        "agent",
        "- Ship it\n\n```ts\nconst ready = true;\n```",
      ),
    ];

    render(<SessionStream events={events} status="completed" />);

    const list = screen.getByRole("list", { name: "Session stream" });
    const rows = streamRows(list);
    expect(rows.map((row) => (row.textContent ?? "").trim())).toEqual([
      expect.stringContaining("Guide"),
    ]);
    expect(list.textContent ?? "").not.toContain(THOUGHT_TEXT);

    const assistantRow = rows[0];
    if (assistantRow === undefined) {
      throw new Error("expected one merged agent turn");
    }

    const nestedList = assistantRow.querySelector("ul");
    expect(nestedList).not.toBeNull();
    const nestedItems = nestedList?.querySelectorAll(":scope > li") ?? [];
    expect(nestedItems).toHaveLength(2);
    expect(nestedItems[0]?.textContent).toContain("Guide");
    expect(nestedItems[1]?.textContent).toContain("Ship it");

    const guide = within(assistantRow).getByRole("link", { name: "Guide" });
    expect(guide).toHaveAttribute("href", GUIDE_HREF);
    expect(guide).toHaveAttribute("rel", "noopener noreferrer");

    const fencedCode = assistantRow.querySelector("pre code");
    expect(fencedCode).not.toBeNull();
    expect(fencedCode?.textContent).toContain("const ready = true;");
    expect(assistantRow.textContent).toMatch(/typescript/i);
    expect(
      within(assistantRow).getByRole("button", { name: "Copy" }),
    ).toBeInTheDocument();

    expect(assistantRow.textContent ?? "").not.toContain(`](${GUIDE_HREF})`);
    expect(assistantRow.textContent ?? "").not.toContain("```");
    expect(assistantRow.textContent ?? "").not.toContain(THOUGHT_TEXT);
  });
});
