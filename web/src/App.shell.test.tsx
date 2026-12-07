import {
  cleanup,
  fireEvent,
  render,
  screen,
  within,
} from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { App } from "./App";

const NAV_PLACEMENT = [
  "md:flex-col",
  "md:border-r",
  "md:top-0",
  "fixed",
  "bottom-0",
  "pb-[env(safe-area-inset-bottom)]",
] as const;

const ITEM_CHROME = [
  "text-accent",
  "bg-surface-subtle",
  "underline",
  "decoration-2",
  "font-[650]",
  "motion-safe:active:scale-[0.97]",
  "active:scale-95",
  "active:scale-97",
  "active:scale-[0.97]",
] as const;

const SKIP_CHROME = [
  "focus:bg-accent",
  "focus:text-accent-fg",
  "focus-visible:outline-2",
  "focus-visible:outline-offset-2",
] as const;

const WORDMARK_CHROME = ["uppercase", "font-[650]", "tracking-[-0.02em]"] as const;

function jsonResponse(body: unknown, status = 200): Response {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json" },
  });
}

function requestUrl(input: RequestInfo | URL): string {
  if (typeof input === "string") {
    return input;
  }
  if (input instanceof URL) {
    return input.href;
  }
  return input.url;
}

function classTokens(element: Element): readonly string[] {
  return (element.getAttribute("class") ?? "")
    .split(/\s+/)
    .filter((token) => token.length > 0);
}

function hasClass(element: Element, token: string): boolean {
  return classTokens(element).includes(token);
}

function classFlags(
  element: Element,
  tokens: readonly string[],
): Record<string, boolean> {
  return Object.fromEntries(
    tokens.map((token) => [token, hasClass(element, token)]),
  );
}

function visibleText(element: Element): string {
  return (element.textContent ?? "").replace(/\s+/g, " ").trim();
}

function wordmarkIn(nav: HTMLElement): HTMLElement {
  const matches = within(nav).getAllByText("Roam");
  const leaf = matches.find(
    (element) =>
      !matches.some((other) => other !== element && element.contains(other)),
  );
  if (leaf === undefined) {
    throw new Error("Primary nav has no Roam wordmark");
  }
  return leaf;
}

function soleCurrentLabel(nav: HTMLElement): string | null {
  const current = within(nav)
    .getAllByRole("button")
    .filter((button) => button.getAttribute("aria-current") === "page");
  if (current.length !== 1) {
    return null;
  }
  const only = current[0];
  if (only === undefined) {
    return null;
  }
  return visibleText(only);
}

function itemFacts(button: HTMLElement): {
  readonly ariaCurrent: string | null;
  readonly classes: Record<string, boolean>;
} {
  return {
    ariaCurrent: button.getAttribute("aria-current"),
    classes: classFlags(button, ITEM_CHROME),
  };
}

function visit(label: string): { current: string | null; heading: string } {
  const nav = screen.getByRole("navigation", { name: "Primary" });
  fireEvent.click(within(nav).getByRole("button", { name: label }));
  return {
    current: soleCurrentLabel(
      screen.getByRole("navigation", { name: "Primary" }),
    ),
    heading: visibleText(screen.getByRole("heading", { level: 1 })),
  };
}

afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
  window.history.pushState({}, "", "/");
});

it("renders paired site chrome on the primary nav", async () => {
  window.history.pushState({}, "", "/");
  vi.spyOn(globalThis, "fetch").mockImplementation((input, init) => {
    const url = requestUrl(input);
    const method = (init?.method ?? "GET").toUpperCase();
    if (url === "/api/v1/me" && method === "GET") {
      return Promise.resolve(
        jsonResponse({
          device_id: "dev_shell_1",
          tailscale_user: "alice@example.com",
          paired_at: "2026-11-27T09:00:00Z",
        }),
      );
    }
    return Promise.reject(new Error(`Unexpected fetch: ${url}`));
  });

  const { container } = render(<App />);
  await screen.findByRole("heading", { name: "Sessions" });

  const nav = screen.getByRole("navigation", { name: "Primary" });
  const shell = nav.parentElement;
  if (shell === null) {
    throw new Error("Primary nav has no shell root");
  }
  const wordmark = wordmarkIn(nav);
  const skip = screen.getByRole("link", { name: "Skip to main content" });
  const sessions = within(nav).getByRole("button", { name: "Sessions" });
  const projects = within(nav).getByRole("button", { name: "Projects" });
  const device = within(nav).getByRole("button", { name: "Device" });

  const observed = {
    navCount: container.querySelectorAll("nav").length,
    mainCount: container.querySelectorAll("main#main-content").length,
    current: soleCurrentLabel(nav),
    nav: classFlags(nav, NAV_PLACEMENT),
    shell: classFlags(shell, ["md:grid-cols-[14rem_1fr]"]),
    wordmark: {
      text: visibleText(wordmark),
      ...classFlags(wordmark, WORDMARK_CHROME),
    },
    sessions: itemFacts(sessions),
    projects: itemFacts(projects),
    device: itemFacts(device),
    skip: {
      text: visibleText(skip),
      ...classFlags(skip, SKIP_CHROME),
    },
    route: [visit("Projects"), visit("Device"), visit("Sessions")],
  };

  expect(observed).toEqual({
    navCount: 1,
    mainCount: 1,
    current: "Sessions",
    nav: {
      "md:flex-col": false,
      "md:border-r": false,
      "md:top-0": true,
      fixed: true,
      "bottom-0": true,
      "pb-[env(safe-area-inset-bottom)]": true,
    },
    shell: {
      "md:grid-cols-[14rem_1fr]": false,
    },
    wordmark: {
      text: "Roam",
      uppercase: false,
      "font-[650]": true,
      "tracking-[-0.02em]": true,
    },
    sessions: {
      ariaCurrent: "page",
      classes: {
        "text-accent": false,
        "bg-surface-subtle": false,
        underline: true,
        "decoration-2": true,
        "font-[650]": true,
        "motion-safe:active:scale-[0.97]": true,
        "active:scale-95": false,
        "active:scale-97": false,
        "active:scale-[0.97]": false,
      },
    },
    projects: {
      ariaCurrent: null,
      classes: {
        "text-accent": false,
        "bg-surface-subtle": false,
        underline: false,
        "decoration-2": false,
        "font-[650]": false,
        "motion-safe:active:scale-[0.97]": true,
        "active:scale-95": false,
        "active:scale-97": false,
        "active:scale-[0.97]": false,
      },
    },
    device: {
      ariaCurrent: null,
      classes: {
        "text-accent": false,
        "bg-surface-subtle": false,
        underline: false,
        "decoration-2": false,
        "font-[650]": false,
        "motion-safe:active:scale-[0.97]": true,
        "active:scale-95": false,
        "active:scale-97": false,
        "active:scale-[0.97]": false,
      },
    },
    skip: {
      text: "Skip to main content",
      "focus:bg-accent": false,
      "focus:text-accent-fg": false,
      "focus-visible:outline-2": true,
      "focus-visible:outline-offset-2": true,
    },
    route: [
      { current: "Projects", heading: "Projects" },
      { current: "Device", heading: "Device" },
      { current: "Sessions", heading: "Sessions" },
    ],
  });
});
