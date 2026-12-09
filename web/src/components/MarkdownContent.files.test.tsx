import { cleanup, render } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { MarkdownContent } from "./MarkdownContent";

const FILE_HREF = "file:///path/App.tsx";
const RELATIVE_HREF = "web/src/App.tsx#L10";

function paragraphWith(container: HTMLElement, text: string): HTMLElement {
  const paragraph = Array.from(container.querySelectorAll("p")).find((node) =>
    (node.textContent ?? "").includes(text),
  );
  if (paragraph === undefined) {
    throw new Error(`missing paragraph containing ${JSON.stringify(text)}`);
  }
  return paragraph;
}

function expectInertFileChip(container: HTMLElement, path: string): HTMLElement {
  const matches = Array.from(container.querySelectorAll("code")).filter(
    (element) => element.getAttribute("title") === path,
  );
  expect(matches).toHaveLength(1);
  const chip = matches[0];
  if (chip === undefined) {
    throw new Error(`file chip for ${path} is missing`);
  }
  expect(chip.textContent).toBe("App.tsx");
  expect(chip).toHaveClass("font-mono");
  expect(chip.className).toMatch(/bg-surface/);
  expect(chip.closest("a")).toBeNull();
  expect(chip.getAttribute("href")).toBeNull();
  return chip;
}

describe("MarkdownContent file links", () => {
  afterEach(() => {
    cleanup();
  });

  it("renders file and relative paths as inert monospace chips while keeping safe links clickable and unsafe links plain", () => {
    const markdown = [
      `Touched [App.tsx](${FILE_HREF}) and [App.tsx](${RELATIVE_HREF}).`,
      "",
      "Safe links: [HTTPS](https://example.com/guide), [HTTP](http://example.com/status), [Email](mailto:team@example.com).",
      "",
      "Unsafe links: [Run JS](javascript:alert(1)) and [Data URI](data:text/html,alert(1)).",
    ].join("\n");

    const { container } = render(<MarkdownContent text={markdown} />);

    expectInertFileChip(container, FILE_HREF);
    expectInertFileChip(container, RELATIVE_HREF);

    const files = paragraphWith(container, "Touched");
    expect(files.querySelectorAll("a")).toHaveLength(0);
    expect(files.querySelectorAll("code")).toHaveLength(2);
    expect(container.querySelector('a[href^="file:"]')).toBeNull();
    expect(container.querySelector(`a[href="${RELATIVE_HREF}"]`)).toBeNull();
    expect(container.textContent).not.toContain("](");

    const anchors = Array.from(container.querySelectorAll("a"));
    expect(anchors).toHaveLength(3);
    const byText = new Map(anchors.map((anchor) => [anchor.textContent, anchor]));
    expect(byText.get("HTTPS")).toHaveAttribute("href", "https://example.com/guide");
    expect(byText.get("HTTP")).toHaveAttribute("href", "http://example.com/status");
    expect(byText.get("Email")).toHaveAttribute("href", "mailto:team@example.com");
    for (const anchor of anchors) {
      expect(anchor).toHaveAttribute("target", "_blank");
      expect(anchor).toHaveAttribute("rel", "noopener noreferrer");
    }

    const unsafe = paragraphWith(container, "Run JS");
    expect(unsafe.textContent).toContain("Run JS");
    expect(unsafe.textContent).toContain("Data URI");
    expect(unsafe.querySelector("a")).toBeNull();
    expect(unsafe.querySelector("code")).toBeNull();
    expect(container.querySelector('a[href^="javascript:"]')).toBeNull();
    expect(container.querySelector('a[href^="data:"]')).toBeNull();
  });
});
