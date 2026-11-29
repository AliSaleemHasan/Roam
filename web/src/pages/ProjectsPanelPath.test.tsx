import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
} from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { ApiError, type CreateProjectRequest } from "../api/client";
import type { ProjectRecord } from "../types/workspace";
import { ProjectsPanel } from "./ProjectsPanel";

const ROOT = "/home/dev/code";
const SERVER_DETAIL =
  'workspace path outside allowed roots: "/home/dev/code/roam-demo"';

function mockAddProject() {
  return vi
    .fn<(request: CreateProjectRequest) => Promise<ProjectRecord>>()
    .mockResolvedValue({
      id: "proj_1",
      name: "roam-demo",
      path: "/home/dev/code/roam-demo",
    });
}

function renderPanel(
  workspaceRoots: readonly string[],
  onAddProject = mockAddProject(),
) {
  render(
    <ProjectsPanel
      workspaceRoots={workspaceRoots}
      projects={[]}
      loading={false}
      error={null}
      onAddProject={onAddProject}
    />,
  );
  return onAddProject;
}

function typeProject(name: string, path: string): void {
  fireEvent.change(screen.getByLabelText(/name/i), {
    target: { value: name },
  });
  fireEvent.change(screen.getByLabelText(/path/i), {
    target: { value: path },
  });
}

function enableInitGit(): void {
  const initGit = screen.getByLabelText<HTMLInputElement>(/git/i);
  if (!initGit.checked) {
    fireEvent.click(initGit);
  }
}

function clickAddProject(): void {
  fireEvent.click(screen.getByRole("button", { name: /add project/i }));
}

describe("ProjectsPanel project path", () => {
  afterEach(() => {
    cleanup();
  });

  it("shows roam init and does not submit when workspace roots are empty", () => {
    const onAddProject = renderPanel([]);

    typeProject("notes", "/tmp/notes");
    clickAddProject();

    expect(onAddProject).not.toHaveBeenCalled();
    expect(document.body.textContent ?? "").toContain("roam init");
  });

  it("does not submit a path outside the shown roots and names that constraint", () => {
    const onAddProject = renderPanel([ROOT]);

    expect(screen.getByText(ROOT)).toBeInTheDocument();
    typeProject("notes", "/tmp/notes");
    clickAddProject();

    expect(onAddProject).not.toHaveBeenCalled();
    expect(screen.getByRole("alert")).toHaveTextContent(
      /must be inside one of the roots shown/i,
    );
  });

  it("does not submit a path that only shares a text prefix with a root", () => {
    const onAddProject = renderPanel([ROOT]);

    typeProject("code-extra", "/home/dev/code-extra");
    clickAddProject();

    expect(onAddProject).not.toHaveBeenCalled();
  });

  it("submits name, path, and init_git when the path is inside a shown root", async () => {
    const onAddProject = renderPanel([ROOT]);

    typeProject("roam-demo", "/home/dev/code/roam-demo");
    enableInitGit();
    clickAddProject();

    await waitFor(() => {
      expect(onAddProject).toHaveBeenCalledWith({
        name: "roam-demo",
        path: "/home/dev/code/roam-demo",
        init_git: true,
      });
    });
  });

  it("shows the ApiError detail when the server rejects a path the form accepted", async () => {
    const onAddProject = vi
      .fn<(request: CreateProjectRequest) => Promise<ProjectRecord>>()
      .mockRejectedValue(
        new ApiError({
          type: "https://roam.dev/problems/forbidden",
          title: "Forbidden",
          status: 403,
          detail: SERVER_DETAIL,
          code: "FORBIDDEN",
          request_id: "req_workspace_path",
        }),
      );
    renderPanel([ROOT], onAddProject);

    typeProject("roam-demo", "/home/dev/code/roam-demo");
    enableInitGit();
    clickAddProject();

    expect(await screen.findByRole("alert")).toHaveTextContent(SERVER_DETAIL);
    expect(onAddProject).toHaveBeenCalledWith({
      name: "roam-demo",
      path: "/home/dev/code/roam-demo",
      init_git: true,
    });
  });
});
