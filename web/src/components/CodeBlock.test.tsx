import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
} from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { CodeBlock } from "./CodeBlock";
import { MarkdownContent } from "./MarkdownContent";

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
  root: HTMLElement,
  content: HTMLElement,
): void {
  let node: HTMLElement | null = content;
  while (node !== null) {
    if (scrollsHorizontally(node)) {
      expect(root.contains(node)).toBe(true);
      expect(node).not.toBe(document.body);
      expect(node).not.toBe(document.documentElement);
      return;
    }
    if (node === root) {
      break;
    }
    node = node.parentElement;
  }
  throw new Error(
    "wide code content is not inside a horizontal scroller (overflow-x-auto)",
  );
}

describe("CodeBlock", () => {
  let restoreClipboard: (() => void) | null = null;

  afterEach(() => {
    cleanup();
    vi.restoreAllMocks();
    if (restoreClipboard !== null) {
      restoreClipboard();
      restoreClipboard = null;
    }
  });

  it("renders language label, working Copy button with success and failure states, and internal horizontal scroll on wide lines", async () => {
    const wideCode = `const wideToken = "${"w".repeat(240)}";`;
    const writeText = vi
      .fn<(text: string) => Promise<void>>()
      .mockResolvedValueOnce(undefined)
      .mockRejectedValueOnce(new Error("clipboard denied"));
    restoreClipboard = installClipboard(writeText);

    const { container } = render(
      <CodeBlock code={wideCode} language="typescript" title="wide.ts" />,
    );

    expect(container.textContent).toMatch(/typescript|wide\.ts/i);

    const codeElement = container.querySelector("code");
    expect(codeElement).not.toBeNull();
    if (codeElement === null) {
      throw new Error("expected <code> element");
    }
    expect(codeElement.textContent).toContain("const wideToken");
    expectHorizontalScroller(container, codeElement);

    const copyButton = screen.getByRole("button", { name: "Copy" });
    fireEvent.click(copyButton);

    await waitFor(() => {
      expect(writeText).toHaveBeenCalledWith(wideCode);
      expect(
        screen.getByRole("button", { name: "Copied" }),
      ).toBeInTheDocument();
    });

    cleanup();

    const { container: retryContainer } = render(
      <CodeBlock code={wideCode} language="typescript" />,
    );
    expect(retryContainer.textContent).toMatch(/typescript/i);
    fireEvent.click(screen.getByRole("button", { name: "Copy" }));

    await waitFor(() => {
      expect(
        screen.getByRole("button", { name: "Copy failed" }),
      ).toBeInTheDocument();
    });
  });

  it("truncates blocks over 16 lines and toggles between preview and full content via Show all and Collapse", () => {
    const longCode = Array.from(
      { length: 22 },
      (_, index) => `const line_${index + 1} = ${index + 1};`,
    ).join("\n");

    const { container } = render(
      <CodeBlock code={longCode} language="typescript" streaming />,
    );

    const codeElement = container.querySelector("code");
    expect(codeElement).not.toBeNull();
    expect(codeElement?.textContent).toContain("line_1 = 1;");
    expect(codeElement?.textContent).toContain("line_16 = 16;");
    expect(codeElement?.textContent).not.toContain("line_17 = 17;");
    expect(codeElement?.textContent).not.toContain("line_22 = 22;");

    const expandButton = screen.getByRole("button", { name: /show all/i });
    fireEvent.click(expandButton);

    expect(container.querySelector("code")?.textContent).toContain(
      "line_17 = 17;",
    );
    expect(container.querySelector("code")?.textContent).toContain(
      "line_22 = 22;",
    );

    const collapseButton = screen.getByRole("button", { name: /collapse/i });
    fireEvent.click(collapseButton);

    expect(container.querySelector("code")?.textContent).toContain(
      "line_16 = 16;",
    );
    expect(container.querySelector("code")?.textContent).not.toContain(
      "line_17 = 17;",
    );
    expect(
      screen.getByRole("button", { name: /show all/i }),
    ).toBeInTheDocument();
  });

  it("renders plain monospace while streaming, highlights asynchronously once settled, and falls back cleanly for unknown languages", async () => {
    const sample = "const count: number = 42;\nexport default count;";
    const { container, rerender } = render(
      <CodeBlock code={sample} language="typescript" streaming />,
    );

    expect(container.querySelector("code")?.textContent).toContain(
      "const count: number = 42;",
    );
    expect(container.querySelectorAll('[class*="hljs-"]')).toHaveLength(0);

    rerender(
      <CodeBlock code={sample} language="typescript" streaming={false} />,
    );

    await waitFor(() => {
      expect(
        container.querySelectorAll('[class*="hljs-"]').length,
      ).toBeGreaterThan(0);
    });
    expect(container.querySelector("code")?.textContent).toContain(
      "const count: number = 42;",
    );

    const errorSpy = vi.spyOn(console, "error").mockImplementation(() => {});
    rerender(
      <CodeBlock
        code="plain unknown payload"
        language="not-a-real-language-xyz"
        streaming={false}
      />,
    );

    await waitFor(() => {
      expect(container.querySelector("code")?.textContent).toContain(
        "plain unknown payload",
      );
      expect(container.querySelectorAll('[class*="hljs-"]')).toHaveLength(0);
    });
    expect(errorSpy).not.toHaveBeenCalled();
  });

  it("renders fenced code blocks inside MarkdownContent with CodeBlock header and Copy button", async () => {
    const writeText = vi.fn<(text: string) => Promise<void>>(async () => {});
    restoreClipboard = installClipboard(writeText);

    const { container } = render(
      <MarkdownContent text={"```ts\nconst x = 1;\n```"} />,
    );

    expect(container.textContent).toMatch(/\bts\b|typescript/i);
    expect(container.querySelector("code")?.textContent).toContain(
      "const x = 1;",
    );

    const copyButton = screen.getByRole("button", { name: "Copy" });
    fireEvent.click(copyButton);

    await waitFor(() => {
      expect(writeText).toHaveBeenCalledWith("const x = 1;");
      expect(
        screen.getByRole("button", { name: "Copied" }),
      ).toBeInTheDocument();
    });
  });
});
