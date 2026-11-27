import { cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import type { ProjectOption } from "./ProjectSwitcher";
import { SessionList, type SessionThread } from "./SessionList";

const projects: readonly ProjectOption[] = [
  { id: "proj_alpha", name: "alpha" },
  { id: "proj_beta", name: "beta" },
];

const sessions: readonly SessionThread[] = [
  {
    id: "sess_a1",
    projectId: "proj_alpha",
    title: "Fix parser",
    status: "running",
  },
  {
    id: "sess_a2",
    projectId: "proj_alpha",
    title: "Add coverage",
    status: "paused_resumable",
  },
  {
    id: "sess_b1",
    projectId: "proj_beta",
    title: "Ship switcher",
    status: "running",
  },
  {
    id: "sess_b2",
    projectId: "proj_beta",
    title: "Review diff",
    status: "waiting_permission",
  },
];

function sessionList(): HTMLElement {
  return screen.getByRole("list", { name: "Sessions" });
}

function sessionButton(name: RegExp): HTMLElement {
  return within(sessionList()).getByRole("button", { name });
}

function querySessionButton(name: RegExp): HTMLElement | null {
  return within(sessionList()).queryByRole("button", { name });
}

describe("SessionList", () => {
  afterEach(() => {
    cleanup();
  });

  it("switches among multiple projects and their concurrent sessions", () => {
    render(<SessionList projects={projects} sessions={sessions} />);

    expect(screen.getByRole("tablist", { name: "Projects" })).toBeInTheDocument();
    expect(screen.getByRole("tab", { name: /^alpha$/ })).toHaveAttribute(
      "aria-selected",
      "true",
    );
    expect(screen.getByRole("tab", { name: /^beta$/ })).toHaveAttribute(
      "aria-selected",
      "false",
    );

    expect(sessionButton(/Fix parser/)).toHaveAttribute("aria-current", "true");
    expect(sessionButton(/Fix parser/)).toHaveTextContent("running");
    expect(sessionButton(/Add coverage/)).toHaveTextContent("paused_resumable");
    expect(sessionButton(/Add coverage/)).not.toHaveAttribute(
      "aria-current",
      "true",
    );
    expect(querySessionButton(/Ship switcher/)).not.toBeInTheDocument();
    expect(querySessionButton(/Review diff/)).not.toBeInTheDocument();

    fireEvent.click(screen.getByRole("tab", { name: /^beta$/ }));

    expect(screen.getByRole("tab", { name: /^beta$/ })).toHaveAttribute(
      "aria-selected",
      "true",
    );
    expect(screen.getByRole("tab", { name: /^alpha$/ })).toHaveAttribute(
      "aria-selected",
      "false",
    );
    expect(querySessionButton(/Fix parser/)).not.toBeInTheDocument();
    expect(querySessionButton(/Add coverage/)).not.toBeInTheDocument();
    expect(sessionButton(/Ship switcher/)).toHaveAttribute("aria-current", "true");
    expect(sessionButton(/Ship switcher/)).toHaveTextContent("running");
    expect(sessionButton(/Review diff/)).toHaveTextContent("waiting_permission");
    expect(sessionButton(/Review diff/)).not.toHaveAttribute(
      "aria-current",
      "true",
    );

    fireEvent.click(sessionButton(/Review diff/));

    expect(sessionButton(/Review diff/)).toHaveAttribute("aria-current", "true");
    expect(sessionButton(/Ship switcher/)).not.toHaveAttribute(
      "aria-current",
      "true",
    );
    expect(sessionButton(/Ship switcher/)).toBeInTheDocument();

    fireEvent.click(screen.getByRole("tab", { name: /^alpha$/ }));

    expect(screen.getByRole("tab", { name: /^alpha$/ })).toHaveAttribute(
      "aria-selected",
      "true",
    );
    expect(sessionButton(/Fix parser/)).toHaveAttribute("aria-current", "true");
    expect(sessionButton(/Add coverage/)).toBeInTheDocument();
    expect(querySessionButton(/Review diff/)).not.toBeInTheDocument();
    expect(querySessionButton(/Ship switcher/)).not.toBeInTheDocument();
  });
});
