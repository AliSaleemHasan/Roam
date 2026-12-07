import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { CreateProjectRequest } from "../api/client";
import type { PairResponse } from "../types/device";
import type { ProjectRecord } from "../types/workspace";
import { HomePage } from "./HomePage";
import { PairPage } from "./PairPage";
import { ProjectsPanel } from "./ProjectsPanel";

const PAIR_ALERT = [
  "Missing pairing code",
  "This address has no pairing token. Scan the QR code from roam up to open a /pair/<token> link, or paste the code or link below.",
] as const;

const EMPTY_PROJECTS =
  "No projects yet. Add a project inside your configured workspace roots below.";

const INVALID_PATH = "Path must be inside one of the roots shown above.";

const ROOT = "/home/dev/code";

const DEVICE: PairResponse = {
  device_id: "dev_phone_42",
  tailscale_user: "alice@example.com",
};

const PAIRED_AT = "2026-11-27T09:00:00Z";

const ALERT_WASH = [
  "bg-danger-bg",
  "bg-success-bg",
  "text-danger",
  "text-success",
] as const;

const BUTTON_CHROME = [
  "min-h-11",
  "rounded",
  "rounded-lg",
  "rounded-2xl",
  "border",
  "bg-fg",
  "text-canvas",
  "bg-accent",
] as const;

const PAIR_MARKUP = [
  "rounded-2xl",
  "shadow-sm",
  "uppercase",
  "bg-accent",
  "text-accent",
] as const;

const PROJECT_MARKUP = [
  "rounded-2xl",
  "uppercase",
  "bg-accent",
  "text-accent",
  "bg-danger-bg",
  "bg-success-bg",
  "text-danger",
  "text-success",
  "shadow-sm",
] as const;

const DEVICE_MARKUP = [
  "uppercase",
  "bg-success",
  "bg-success-bg",
  "text-success",
] as const;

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

function collectedTokens(root: Element): ReadonlySet<string> {
  const tokens = new Set<string>();
  const elements: Element[] = [root];
  root.querySelectorAll("*").forEach((element) => {
    elements.push(element);
  });
  for (const element of elements) {
    for (const token of classTokens(element)) {
      tokens.add(token);
    }
  }
  return tokens;
}

function tokenFlags(
  root: Element,
  names: readonly string[],
): Record<string, boolean> {
  const tokens = collectedTokens(root);
  return Object.fromEntries(names.map((name) => [name, tokens.has(name)]));
}

function visibleText(element: Element): string {
  return (element.textContent ?? "").replace(/\s+/g, " ").trim();
}

function screenRoot(container: HTMLElement): HTMLElement {
  const root = container.firstElementChild;
  if (!(root instanceof HTMLElement)) {
    throw new Error("Screen did not render");
  }
  return root;
}

function hasHairline(root: Element): boolean {
  const tokens = collectedTokens(root);
  return (
    tokens.has("border-border") ||
    tokens.has("border-b") ||
    tokens.has("border-t")
  );
}

function buttonFacts(name: string): {
  readonly name: string;
  readonly classes: Record<string, boolean>;
} {
  const button = screen.getByRole("button", { name });
  const tokens = new Set(classTokens(button));
  return {
    name: visibleText(button),
    classes: Object.fromEntries(
      BUTTON_CHROME.map((token) => [token, tokens.has(token)]),
    ),
  };
}

function alertFacts(): {
  readonly role: string | null;
  readonly text: readonly string[];
  readonly classes: Record<string, boolean>;
} {
  const alert = screen.getByRole("alert");
  const paragraphs = Array.from(alert.querySelectorAll("p"), (element) =>
    visibleText(element),
  );
  return {
    role: alert.getAttribute("role"),
    text: paragraphs.length > 0 ? paragraphs : [visibleText(alert)],
    classes: tokenFlags(alert, ALERT_WASH),
  };
}

function stubWorkspaceFetch(): void {
  vi.spyOn(globalThis, "fetch").mockImplementation((input) => {
    const url = requestUrl(input);
    if (url === "/api/v1/capabilities") {
      return Promise.resolve(
        jsonResponse({
          agents: [],
          providers: [],
          workspace_roots: [],
        }),
      );
    }
    if (url === "/api/v1/projects" || url === "/api/v1/sessions") {
      return Promise.resolve(jsonResponse({ items: [] }));
    }
    return Promise.reject(new Error(`Unexpected fetch: ${url}`));
  });
}

describe("pair, projects, and device chrome", () => {
  afterEach(() => {
    cleanup();
    vi.restoreAllMocks();
    window.history.pushState({}, "", "/");
  });

  it("restyles pair without changing the missing-code alert", () => {
    window.history.pushState({}, "", "/pair");
    const { container } = render(<PairPage onPaired={vi.fn()} />);
    const root = screenRoot(container);

    const observed = {
      label: visibleText(screen.getByText("Roam")),
      alert: alertFacts(),
      button: buttonFacts("Pair device"),
      markup: tokenFlags(root, PAIR_MARKUP),
      hairline: hasHairline(root),
    };

    expect(observed).toEqual({
      label: "Roam",
      alert: {
        role: "alert",
        text: PAIR_ALERT,
        classes: {
          "bg-danger-bg": false,
          "bg-success-bg": false,
          "text-danger": false,
          "text-success": false,
        },
      },
      button: {
        name: "Pair device",
        classes: {
          "min-h-11": true,
          rounded: true,
          "rounded-lg": false,
          "rounded-2xl": false,
          border: true,
          "bg-fg": true,
          "text-canvas": true,
          "bg-accent": false,
        },
      },
      markup: {
        "rounded-2xl": false,
        "shadow-sm": false,
        uppercase: false,
        "bg-accent": false,
        "text-accent": false,
      },
      hairline: true,
    });
  });

  it("restyles projects without changing the empty copy or the invalid-path alert", () => {
    const onAddProject = vi.fn<
      (request: CreateProjectRequest) => Promise<ProjectRecord>
    >();
    const { container } = render(
      <ProjectsPanel
        workspaceRoots={[ROOT]}
        projects={[]}
        loading={false}
        error={null}
        onAddProject={onAddProject}
      />,
    );

    fireEvent.change(screen.getByLabelText(/^name$/i), {
      target: { value: "notes" },
    });
    fireEvent.change(screen.getByLabelText(/^path$/i), {
      target: { value: "/tmp/notes" },
    });
    fireEvent.click(screen.getByRole("button", { name: "Add project" }));

    const root = screenRoot(container);
    const observed = {
      root: visibleText(screen.getByText(ROOT)),
      rootsLabel: visibleText(
        screen.getByRole("heading", { name: "Workspace roots" }),
      ),
      empty: visibleText(screen.getByText(/No projects yet/)),
      newProject: visibleText(
        screen.getByRole("heading", { name: "New project" }),
      ),
      alert: alertFacts(),
      buttons: [buttonFacts("Add project")],
      markup: tokenFlags(root, PROJECT_MARKUP),
      hairline: hasHairline(root),
    };

    expect(observed).toEqual({
      root: ROOT,
      rootsLabel: "Workspace roots",
      empty: EMPTY_PROJECTS,
      newProject: "New project",
      alert: {
        role: "alert",
        text: [INVALID_PATH],
        classes: {
          "bg-danger-bg": false,
          "bg-success-bg": false,
          "text-danger": false,
          "text-success": false,
        },
      },
      buttons: [
        {
          name: "Add project",
          classes: {
            "min-h-11": true,
            rounded: true,
            "rounded-lg": false,
            "rounded-2xl": false,
            border: true,
            "bg-fg": true,
            "text-canvas": true,
            "bg-accent": false,
          },
        },
      ],
      markup: {
        "rounded-2xl": false,
        uppercase: false,
        "bg-accent": false,
        "text-accent": false,
        "bg-danger-bg": false,
        "bg-success-bg": false,
        "text-danger": false,
        "text-success": false,
        "shadow-sm": false,
      },
      hairline: true,
    });
  });

  it("restyles the device section without dropping the paired identity", async () => {
    stubWorkspaceFetch();
    const { container } = render(
      <HomePage section="device" device={DEVICE} pairedAt={PAIRED_AT} />,
    );

    await screen.findByText(DEVICE.tailscale_user);
    await screen.findByText(DEVICE.device_id);

    const root = screenRoot(container);
    const observed = {
      tailscaleUser: visibleText(screen.getByText(DEVICE.tailscale_user)),
      deviceId: visibleText(screen.getByText(DEVICE.device_id)),
      pairedAt: visibleText(screen.getByText(PAIRED_AT)),
      markup: tokenFlags(root, DEVICE_MARKUP),
      hairline: hasHairline(root),
    };

    expect(observed).toEqual({
      tailscaleUser: DEVICE.tailscale_user,
      deviceId: DEVICE.device_id,
      pairedAt: PAIRED_AT,
      markup: {
        uppercase: false,
        "bg-success": false,
        "bg-success-bg": false,
        "text-success": false,
      },
      hairline: true,
    });
  });
});
