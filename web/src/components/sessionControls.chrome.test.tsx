import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { DiffDrawer } from "./DiffDrawer";
import {
  HandoffModal,
  type AgentOption,
  type HandoffModalProps,
  type ModelOption,
} from "./HandoffModal";
import { PermissionCard } from "./PermissionCard";
import { VoiceInputBar, type VoiceModel } from "./VoiceInputBar";

const SESSION_ID = "sess_alpha";
const PERMISSION_ID = "perm_bash";
const PROJECT_ID = "proj_alpha";
const DIFF_ERROR = "Could not read the project diff.";

const WASH = [
  "bg-accent",
  "text-accent",
  "bg-danger-bg",
  "text-danger",
  "bg-success-bg",
  "text-success",
  "rounded-2xl",
] as const;

const PRIMARY = [
  "min-h-11",
  "rounded",
  "rounded-lg",
  "border",
  "bg-fg",
  "text-canvas",
  "bg-accent",
] as const;

const QUIET = ["bg-danger-bg", "text-danger"] as const;

const INK_BUTTON = {
  "min-h-11": true,
  rounded: true,
  "rounded-lg": false,
  border: true,
  "bg-fg": true,
  "text-canvas": true,
  "bg-accent": false,
} as const;

const QUIET_BUTTON = {
  "bg-danger-bg": false,
  "text-danger": false,
} as const;

const NO_WASH = {
  "bg-accent": false,
  "text-accent": false,
  "bg-danger-bg": false,
  "text-danger": false,
  "bg-success-bg": false,
  "text-success": false,
  "rounded-2xl": false,
} as const;

const claudeModel: ModelOption = {
  id: "claude-sonnet",
  label: "claude-sonnet",
};
const gptModel: ModelOption = { id: "gpt-5", label: "gpt-5" };
const claudeAgent: AgentOption = {
  id: "claude",
  label: "Claude",
  models: [claudeModel],
};
const codexAgent: AgentOption = {
  id: "codex",
  label: "Codex",
  models: [gptModel],
};
const agents: readonly AgentOption[] = [claudeAgent, codexAgent];

const TEXT_MODEL: VoiceModel = {
  id: "claude-sonnet",
  supports_audio: false,
};

function problemResponse(detail: string): Response {
  return new Response(
    JSON.stringify({
      type: "about:blank",
      title: "Diff unavailable",
      status: 503,
      detail,
      code: "diff_unavailable",
      request_id: "req_diff",
    }),
    {
      status: 503,
      headers: { "Content-Type": "application/problem+json" },
    },
  );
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
    throw new Error("Control did not render");
  }
  return root;
}

function buttonFacts(name: string | RegExp): {
  readonly name: string;
  readonly classes: Record<string, boolean>;
} {
  const button = screen.getByRole("button", { name });
  return {
    name: visibleText(button),
    classes: tokenFlags(button, PRIMARY),
  };
}

function quietFacts(name: string | RegExp): {
  readonly name: string;
  readonly classes: Record<string, boolean>;
} {
  const button = screen.getByRole("button", { name });
  return {
    name: visibleText(button),
    classes: tokenFlags(button, QUIET),
  };
}

function pausedProps(): HandoffModalProps {
  return {
    status: "paused_resumable",
    sessionId: SESSION_ID,
    checkpointSummary:
      "Token limit at step 4. Goal: add permission cards. Changed web/src/components/SessionStream.tsx.",
    activeAgent: claudeAgent,
    activeModel: claudeModel,
    agents,
  };
}

function runningProps(): HandoffModalProps {
  return {
    status: "running",
    sessionId: SESSION_ID,
    activeAgent: claudeAgent,
    activeModel: claudeModel,
    agents,
  };
}

describe("session control chrome", () => {
  afterEach(() => {
    cleanup();
    vi.restoreAllMocks();
  });

  it("restyles permission allow and deny without an accent fill or danger wash", () => {
    const { container } = render(
      <PermissionCard
        sessionId={SESSION_ID}
        permissionId={PERMISSION_ID}
        toolName="Bash"
        detail="rm -rf ./tmp"
      />,
    );

    const observed = {
      allow: buttonFacts("Allow"),
      deny: quietFacts("Deny"),
      markup: tokenFlags(screenRoot(container), WASH),
    };

    expect(observed).toEqual({
      allow: {
        name: "Allow",
        classes: INK_BUTTON,
      },
      deny: {
        name: "Deny",
        classes: QUIET_BUTTON,
      },
      markup: NO_WASH,
    });
  });

  it("restyles the diff error without a danger wash", async () => {
    vi.spyOn(globalThis, "fetch").mockImplementation(() =>
      Promise.resolve(problemResponse(DIFF_ERROR)),
    );

    const { container } = render(<DiffDrawer projectId={PROJECT_ID} />);
    const alert = await screen.findByRole("alert");
    const root = screenRoot(container);

    const observed = {
      region: root.getAttribute("aria-label"),
      alert: {
        role: alert.getAttribute("role"),
        text: visibleText(alert),
      },
      markup: tokenFlags(root, WASH),
    };

    expect(observed).toEqual({
      region: "Project diff",
      alert: {
        role: "alert",
        text: DIFF_ERROR,
      },
      markup: NO_WASH,
    });
  });

  it("restyles handoff submit to an ink button and keeps the dialog", () => {
    const pausedView = render(<HandoffModal {...pausedProps()} />);
    fireEvent.click(screen.getByRole("button", { name: "Switch Model" }));
    const dialog = screen.getByRole("dialog");
    const paused = {
      dialog: dialog.tagName,
      resume: visibleText(screen.getByRole("button", { name: "Resume" })),
      switchModel: quietFacts("Switch Model"),
      agent: screen.getByRole("combobox", { name: "Agent" }).getAttribute("aria-label"),
      model: screen.getByRole("combobox", { name: "Model" }).getAttribute("aria-label"),
      note: screen.getByRole("textbox", { name: "Note" }).getAttribute("aria-label"),
      activeAgent: visibleText(
        screen.getByRole("status", { name: "Active agent Claude" }),
      ),
      activeModel: visibleText(
        screen.getByRole("status", { name: "Active model claude-sonnet" }),
      ),
      submit: buttonFacts("Handoff"),
      markup: tokenFlags(screenRoot(pausedView.container), WASH),
    };
    pausedView.unmount();

    const runningView = render(<HandoffModal {...runningProps()} />);
    const running = {
      stop: quietFacts("Stop"),
      markup: tokenFlags(screenRoot(runningView.container), WASH),
    };

    expect({ paused, running }).toEqual({
      paused: {
        dialog: "DIALOG",
        resume: "Resume",
        switchModel: {
          name: "Switch Model",
          classes: QUIET_BUTTON,
        },
        agent: "Agent",
        model: "Model",
        note: "Note",
        activeAgent: "Active agent Claude",
        activeModel: "Active model claude-sonnet",
        submit: {
          name: "Handoff",
          classes: INK_BUTTON,
        },
        markup: NO_WASH,
      },
      running: {
        stop: {
          name: "Stop",
          classes: QUIET_BUTTON,
        },
        markup: NO_WASH,
      },
    });
  });

  it("restyles voice send to an ink button and keeps press-to-speak as the voice name", () => {
    const { container } = render(
      <VoiceInputBar sessionId={SESSION_ID} model={TEXT_MODEL} />,
    );

    const observed = {
      prompt: visibleText(screen.getByText("Message")),
      speak: quietFacts("Press to speak"),
      send: buttonFacts("Send"),
      markup: tokenFlags(screenRoot(container), WASH),
    };

    expect(observed).toEqual({
      prompt: "Message",
      speak: {
        name: "",
        classes: QUIET_BUTTON,
      },
      send: {
        name: "Send",
        classes: INK_BUTTON,
      },
      markup: NO_WASH,
    });
  });
});
