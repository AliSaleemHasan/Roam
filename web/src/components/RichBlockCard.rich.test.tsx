import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { RichBlockCard, type RichBlock } from "./RichBlockCard";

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

function installClipboard(
  writeText: (text: string) => Promise<void>,
): () => void {
  const previous = Object.getOwnPropertyDescriptor(navigator, "clipboard");
  Object.defineProperty(navigator, "clipboard", {
    configurable: true,
    value: { writeText },
  });
  return () => {
    restoreDescriptor(navigator, "clipboard", previous);
  };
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

function expectHorizontalScroller(
  card: HTMLElement,
  content: HTMLElement,
): void {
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
    "wide content is not inside an internal horizontal scroller (overflow-x-auto)",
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

function longTypeScriptCode(): string {
  const header = `export function parseToken(input: string): string { return "${"x".repeat(220)}" + input; }`;
  const rest = Array.from(
    { length: 24 },
    (_, index) => `export const step_${index + 1}: number = ${index + 1};`,
  );
  return [header, ...rest].join("\n");
}

describe("RichBlockCard rich rendering", () => {
  let restoreClipboard: (() => void) | null = null;

  afterEach(() => {
    cleanup();
    vi.restoreAllMocks();
    if (restoreClipboard !== null) {
      restoreClipboard();
      restoreClipboard = null;
    }
  });

  it("renders markdown blocks with formatted lists, safe external links, and inline code instead of raw text", () => {
    const block: RichBlock = {
      kind: "markdown",
      title: "Release notes",
      content: [
        "See [Roam Docs](https://example.com/docs) and run `go test ./...`.",
        "",
        "- First item",
        "- Second item",
      ].join("\n"),
    };

    render(<RichBlockCard block={block} />);

    const card = screen.getByRole("article", { name: "Release notes" });

    const list = card.querySelector("ul");
    expect(list).not.toBeNull();
    const items = within(card).getAllByRole("listitem");
    expect(items.map((item) => item.textContent?.trim())).toEqual([
      "First item",
      "Second item",
    ]);

    const link = within(card).getByRole("link", { name: "Roam Docs" });
    expect(link).toHaveAttribute("href", "https://example.com/docs");
    const relTokens = new Set((link.getAttribute("rel") ?? "").split(/\s+/));
    expect(relTokens.has("noopener")).toBe(true);
    expect(relTokens.has("noreferrer")).toBe(true);

    const inlineCode = card.querySelector("code");
    expect(inlineCode).not.toBeNull();
    expect(inlineCode?.textContent).toBe("go test ./...");

    expect(card.textContent).not.toContain("[Roam Docs](https://example.com/docs)");
  });

  it("renders diff_hunk lines with distinct semantic styling for +, -, and @@ inside an internal horizontal scroller", () => {
    const hunk = [
      "@@ -10,3 +10,3 @@",
      " const keep = true;",
      `-const oldValue = "${"o".repeat(180)}";`,
      `+const newValue = "${"n".repeat(180)}";`,
    ].join("\n");

    const block: RichBlock = {
      kind: "diff_hunk",
      title: "config.ts diff",
      language: "diff",
      content: hunk,
    };

    render(<RichBlockCard block={block} />);

    const card = screen.getByRole("article", { name: "config.ts diff" });

    const hunkLine = deepestByText(card, /@@ -10,3 \+10,3 @@/);
    const delLine = deepestByText(card, /-const oldValue =/);
    const addLine = deepestByText(card, /\+const newValue =/);
    const contextLine = deepestByText(card, /const keep = true;/);

    expect(hunkLine).not.toBe(delLine);
    expect(hunkLine).not.toBe(addLine);
    expect(delLine).not.toBe(addLine);
    expect(addLine).not.toBe(contextLine);
    expect(delLine).not.toBe(contextLine);

    const addClass = addLine.getAttribute("class") ?? "";
    const delClass = delLine.getAttribute("class") ?? "";
    const hunkClass = hunkLine.getAttribute("class") ?? "";

    expect(
      addLine.getAttribute("data-diff-line") === "add" ||
        /diff-add/i.test(addClass),
    ).toBe(true);
    expect(
      delLine.getAttribute("data-diff-line") === "del" ||
        /diff-del/i.test(delClass),
    ).toBe(true);
    expect(
      hunkLine.getAttribute("data-diff-line") === "hunk" ||
        /diff-hunk|fg-muted|quiet/i.test(hunkClass),
    ).toBe(true);

    expectHorizontalScroller(card, addLine);
    expectHorizontalScroller(card, delLine);
  });

  it("asynchronously highlights code_blob with hljs spans while preserving aria-label, Copy, horizontal scroll, and truncation cue", async () => {
    const code = longTypeScriptCode();
    const writeText = vi.fn<(text: string) => Promise<void>>(async () => {});
    restoreClipboard = installClipboard(writeText);

    const block: RichBlock = {
      kind: "code_blob",
      title: "parser.ts",
      language: "typescript",
      content: code,
    };

    render(<RichBlockCard block={block} />);

    const card = screen.getByRole("article", { name: "parser.ts" });

    const codeElement = card.querySelector("code");
    expect(codeElement).not.toBeNull();
    if (codeElement === null) {
      throw new Error("expected <code> element inside code_blob card");
    }

    expectHorizontalScroller(card, codeElement);
    expect(
      /truncat/i.test(card.textContent ?? "") ||
        within(card).queryByLabelText(/truncat/i) !== null,
    ).toBe(true);

    const copyButton = within(card).getByRole("button", { name: "Copy" });
    fireEvent.click(copyButton);
    await waitFor(() => {
      expect(writeText).toHaveBeenCalledWith(code);
      expect(
        within(card).getByRole("button", { name: "Copied" }),
      ).toBeInTheDocument();
    });

    await waitFor(() => {
      const highlightedSpans = card.querySelectorAll(
        'code span[class*="hljs-"]',
      );
      expect(highlightedSpans.length).toBeGreaterThan(0);
    });
  });
});
