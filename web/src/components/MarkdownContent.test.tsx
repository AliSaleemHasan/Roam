import { cleanup, render } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { MarkdownContent } from "./MarkdownContent";

describe("MarkdownContent", () => {
  afterEach(() => {
    cleanup();
  });

  it("renders headings, paragraphs, inline formatting, blockquotes, and horizontal rules as semantic HTML elements", () => {
    const markdown = [
      "# Heading 1",
      "",
      "## Heading 2",
      "",
      "### Heading 3",
      "",
      "#### Heading 4",
      "",
      "Body with **bold text**, *italic text*, ~~struck text~~, and `inline_code`.",
      "",
      "> Quoted note",
      "",
      "---",
    ].join("\n");

    const { container } = render(<MarkdownContent text={markdown} />);

    expect(container.querySelector("h1")?.textContent).toBe("Heading 1");
    expect(container.querySelector("h2")?.textContent).toBe("Heading 2");
    expect(container.querySelector("h3")?.textContent).toBe("Heading 3");
    expect(container.querySelector("h4")?.textContent).toBe("Heading 4");

    const paragraph = container.querySelector("p");
    expect(paragraph).not.toBeNull();
    expect(paragraph?.querySelector("strong")?.textContent).toBe("bold text");
    expect(paragraph?.querySelector("em")?.textContent).toBe("italic text");
    expect(paragraph?.querySelector("del")?.textContent).toBe("struck text");
    expect(paragraph?.querySelector("code")?.textContent).toBe("inline_code");

    const blockquote = container.querySelector("blockquote");
    expect(blockquote).not.toBeNull();
    expect(blockquote?.textContent).toContain("Quoted note");

    expect(container.querySelector("hr")).not.toBeNull();
  });

  it("renders raw HTML tokens as escaped literal text with zero injected script or img elements", () => {
    const markdown = [
      "<script>alert(1)</script>",
      "",
      "Inline payload: <img src=x onerror=alert(1)>",
    ].join("\n");

    const { container } = render(<MarkdownContent text={markdown} />);

    expect(container.querySelectorAll("script")).toHaveLength(0);
    expect(container.querySelectorAll("img")).toHaveLength(0);
    expect(container.textContent).toContain("<script>alert(1)</script>");
    expect(container.textContent).toContain("<img src=x onerror=alert(1)>");
  });

  it("renders incomplete mid-stream Markdown without throwing and displays readable content", () => {
    const partialMarkdown = [
      "Working on **bold heading",
      "",
      "```ts",
      "const answer = 42;",
    ].join("\n");

    const { container } = render(
      <MarkdownContent text={partialMarkdown} streaming />,
    );

    expect(container.textContent).toContain("Working on");
    expect(container.textContent).toContain("bold heading");
    expect(container.textContent).toContain("const answer = 42;");
  });
});
