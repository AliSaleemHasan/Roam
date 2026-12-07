import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { DiffDrawer } from "./DiffDrawer";

const PROJECT_ID = "proj_notes";
const DIFF_ERROR = "Could not read the project diff.";
const GIT_STDERR =
  "command failed: git diff: exit status 129: fatal: not a git repository (or any of the parent directories): .git";

function problemResponse(detail: string): Response {
  return new Response(
    JSON.stringify({
      type: "about:blank",
      title: "Internal Server Error",
      status: 500,
      detail,
      code: "INTERNAL_ERROR",
      request_id: "req_diff_long",
    }),
    {
      status: 500,
      headers: { "Content-Type": "application/problem+json" },
    },
  );
}

function visibleText(element: Element): string {
  return (element.textContent ?? "").replace(/\s+/g, " ").trim();
}

describe("DiffDrawer failure", () => {
  afterEach(() => {
    cleanup();
    vi.restoreAllMocks();
  });

  it("shows one sentence when the diff problem detail is git stderr", async () => {
    vi.spyOn(globalThis, "fetch").mockImplementation(() =>
      Promise.resolve(problemResponse(GIT_STDERR)),
    );

    render(<DiffDrawer projectId={PROJECT_ID} />);
    const alert = await screen.findByRole("alert");

    expect({
      region: screen.getByRole("region", { name: "Project diff" }).getAttribute("aria-label"),
      alert: visibleText(alert),
    }).toEqual({
      region: "Project diff",
      alert: DIFF_ERROR,
    });
  });
});
