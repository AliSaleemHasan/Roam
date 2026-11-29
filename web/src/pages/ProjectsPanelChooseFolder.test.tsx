import { cleanup, render } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { CreateProjectRequest } from "../api/client";
import type { ProjectRecord } from "../types/workspace";
import { ProjectsPanel } from "./ProjectsPanel";

describe("ProjectsPanel empty workspace roots", () => {
  afterEach(() => {
    cleanup();
  });

  it("says to run roam init and choose the folder, not the current directory", () => {
    render(
      <ProjectsPanel
        workspaceRoots={[]}
        projects={[]}
        loading={false}
        error={null}
        onAddProject={vi.fn<
          (request: CreateProjectRequest) => Promise<ProjectRecord>
        >()}
      />,
    );

    const text = document.body.textContent ?? "";
    expect(text).toContain("roam init");
    expect(text).toContain("choose");
    expect(text).not.toContain("current directory");
  });
});
