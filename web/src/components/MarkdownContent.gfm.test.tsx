import { cleanup, render } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { MarkdownContent } from "./MarkdownContent";

describe("MarkdownContent GFM and streaming memoization", () => {
  afterEach(() => {
    cleanup();
  });

  it("renders unordered, ordered, nested, and GFM task lists with single disabled checkboxes and clickable links", () => {
    const markdown = [
      "- Alpha item with [Roam Docs](https://roam.dev/docs)",
      "- Parent item",
      "  - Nested child item",
      "",
      "1. First step",
      "2. Second step",
      "",
      "- [x] Done task",
      "- [ ] Todo task",
    ].join("\n");

    const { container } = render(<MarkdownContent text={markdown} />);

    const unorderedLists = container.querySelectorAll("ul");
    expect(unorderedLists.length).toBeGreaterThanOrEqual(3);

    const nestedList = container.querySelector("li > ul");
    expect(nestedList).not.toBeNull();
    expect(nestedList?.textContent).toContain("Nested child item");

    const orderedList = container.querySelector("ol");
    expect(orderedList).not.toBeNull();
    const orderedItems = orderedList?.querySelectorAll(":scope > li") ?? [];
    expect(orderedItems).toHaveLength(2);
    expect(orderedItems[0]?.textContent).toContain("First step");
    expect(orderedItems[1]?.textContent).toContain("Second step");

    const listLink = container.querySelector("li a");
    expect(listLink).not.toBeNull();
    expect(listLink?.textContent).toBe("Roam Docs");
    expect(listLink?.getAttribute("href")).toBe("https://roam.dev/docs");
    expect(container.textContent).not.toContain("[Roam Docs](https://roam.dev/docs)");

    const checkboxes = Array.from(
      container.querySelectorAll<HTMLInputElement>('input[type="checkbox"]'),
    );
    expect(checkboxes).toHaveLength(2);
    expect(checkboxes[0]?.disabled).toBe(true);
    expect(checkboxes[0]?.checked).toBe(true);
    expect(checkboxes[1]?.disabled).toBe(true);
    expect(checkboxes[1]?.checked).toBe(false);
    expect(container.textContent).toContain("Done task");
    expect(container.textContent).toContain("Todo task");
  });

  it("sanitizes unsafe javascript: and data: links to plain text while rendering safe links with noopener noreferrer", () => {
    const markdown = [
      "Safe links: [HTTPS](https://example.com/guide), [HTTP](http://example.com/status), [Email](mailto:team@example.com).",
      "",
      "Unsafe links: [Run JS](javascript:alert(1)) and [Data URI](data:text/html,<script>alert(1)</script>).",
    ].join("\n");

    const { container } = render(<MarkdownContent text={markdown} />);

    const anchors = Array.from(container.querySelectorAll("a"));
    expect(anchors).toHaveLength(3);

    const byText = new Map(anchors.map((a) => [a.textContent, a]));
    expect(byText.get("HTTPS")?.getAttribute("href")).toBe("https://example.com/guide");
    expect(byText.get("HTTP")?.getAttribute("href")).toBe("http://example.com/status");
    expect(byText.get("Email")?.getAttribute("href")).toBe("mailto:team@example.com");

    for (const anchor of anchors) {
      expect(anchor.getAttribute("target")).toBe("_blank");
      expect(anchor.getAttribute("rel")).toBe("noopener noreferrer");
    }

    expect(container.textContent).toContain("Run JS");
    expect(container.textContent).toContain("Data URI");
    expect(container.querySelector('a[href^="javascript:"]')).toBeNull();
    expect(container.querySelector('a[href^="data:"]')).toBeNull();
  });

  it("renders GFM tables with semantic elements inside an overflow-x-auto scroll container", () => {
    const markdown = [
      "| Package | Status | Notes |",
      "| :--- | :---: | ---: |",
      "| markdown | **ready** | [Spec](https://example.com/spec) |",
      "| tables | `scrollable` | Wide content column |",
    ].join("\n");

    const { container } = render(<MarkdownContent text={markdown} />);

    const table = container.querySelector("table");
    expect(table).not.toBeNull();
    expect(table?.closest(".overflow-x-auto")).not.toBeNull();

    const headers = Array.from(table?.querySelectorAll("thead th") ?? []).map(
      (th) => th.textContent?.trim(),
    );
    expect(headers).toEqual(["Package", "Status", "Notes"]);

    const rows = Array.from(table?.querySelectorAll("tbody tr") ?? []);
    expect(rows).toHaveLength(2);
    expect(rows[0]?.querySelector("td strong")?.textContent).toBe("ready");
    expect(rows[0]?.querySelector("td a")?.getAttribute("href")).toBe(
      "https://example.com/spec",
    );
    expect(rows[1]?.querySelector("td code")?.textContent).toBe("scrollable");
  });

  it("memoizes settled earlier blocks when streaming chunks append to the trailing block", () => {
    const renderedBlockIndices: number[] = [];
    const onBlockRender = (blockIndex: number): void => {
      renderedBlockIndices.push(blockIndex);
    };

    const chunk1 = "First settled paragraph.\n\nSecond streaming";
    const chunk2 = "First settled paragraph.\n\nSecond streaming paragraph extended.";

    const { container, rerender } = render(
      <MarkdownContent
        text={chunk1}
        streaming
        onBlockRender={onBlockRender}
      />,
    );

    const initialParagraphs = container.querySelectorAll("p");
    expect(initialParagraphs).toHaveLength(2);
    const settledParagraphNode = initialParagraphs[0];

    expect(renderedBlockIndices.filter((i) => i === 0)).toHaveLength(1);
    const tailIndex = Math.max(...renderedBlockIndices);
    expect(tailIndex).toBeGreaterThan(0);

    rerender(
      <MarkdownContent
        text={chunk2}
        streaming
        onBlockRender={onBlockRender}
      />,
    );

    const updatedParagraphs = container.querySelectorAll("p");
    expect(updatedParagraphs).toHaveLength(2);
    expect(updatedParagraphs[0]).toBe(settledParagraphNode);
    expect(updatedParagraphs[1]?.textContent).toBe(
      "Second streaming paragraph extended.",
    );

    expect(renderedBlockIndices.filter((i) => i === 0)).toHaveLength(1);
    expect(renderedBlockIndices.filter((i) => i === tailIndex)).toHaveLength(2);
  });
});
