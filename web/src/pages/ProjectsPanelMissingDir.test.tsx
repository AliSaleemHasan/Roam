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
const MISSING_PATH = "/home/dev/code/new-folder";
const MISSING_DETAIL = `Folder "${MISSING_PATH}" does not exist.`;

function makeDirectoryNotFoundError(): ApiError {
  return new ApiError({
    type: "https://roam.dev/problems/directory-not-found",
    title: "Directory Not Found",
    status: 404,
    detail: MISSING_DETAIL,
    code: "DIRECTORY_NOT_FOUND",
    request_id: "req_missing_dir",
  });
}

function renderPanel(
  onAddProject: (request: CreateProjectRequest) => Promise<ProjectRecord>,
): void {
  render(
    <ProjectsPanel
      workspaceRoots={[ROOT]}
      projects={[]}
      loading={false}
      error={null}
      onAddProject={onAddProject}
    />,
  );
}

function fillForm(name: string, path: string, initGit: boolean): void {
  fireEvent.change(screen.getByLabelText(/name/i), {
    target: { value: name },
  });
  fireEvent.change(screen.getByLabelText(/path/i), {
    target: { value: path },
  });
  const checkbox = screen.getByLabelText<HTMLInputElement>(/git/i);
  if (checkbox.checked !== initGit) {
    fireEvent.click(checkbox);
  }
}

function clickAddProject(): void {
  fireEvent.click(screen.getByRole("button", { name: /^add project$/i }));
}

describe("ProjectsPanel missing-directory flow", () => {
  afterEach(() => {
    cleanup();
  });

  it("shows missing-folder alert with create and cancel buttons without clearing the form", async () => {
    const onAddProject = vi
      .fn<(request: CreateProjectRequest) => Promise<ProjectRecord>>()
      .mockRejectedValueOnce(makeDirectoryNotFoundError());
    renderPanel(onAddProject);

    fillForm("new-folder", MISSING_PATH, true);
    clickAddProject();

    expect(await screen.findByRole("alert")).toHaveTextContent(MISSING_DETAIL);
    expect(
      screen.getByRole("button", { name: /create folder & add project/i }),
    ).toBeInTheDocument();
    expect(screen.getByRole("button", { name: /cancel/i })).toBeInTheDocument();

    expect(screen.getByLabelText<HTMLInputElement>(/name/i).value).toBe(
      "new-folder",
    );
    expect(screen.getByLabelText<HTMLInputElement>(/path/i).value).toBe(
      MISSING_PATH,
    );
    expect(screen.getByLabelText<HTMLInputElement>(/git/i).checked).toBe(true);
  });

  it("dismisses the prompt on Cancel without calling onAddProject again", async () => {
    const onAddProject = vi
      .fn<(request: CreateProjectRequest) => Promise<ProjectRecord>>()
      .mockRejectedValueOnce(makeDirectoryNotFoundError());
    renderPanel(onAddProject);

    fillForm("new-folder", MISSING_PATH, false);
    clickAddProject();

    const cancelButton = await screen.findByRole("button", {
      name: /cancel/i,
    });
    fireEvent.click(cancelButton);

    await waitFor(() => {
      expect(
        screen.queryByRole("button", { name: /create folder & add project/i }),
      ).not.toBeInTheDocument();
    });
    expect(
      screen.queryByRole("button", { name: /cancel/i }),
    ).not.toBeInTheDocument();
    expect(screen.queryByRole("alert")).not.toBeInTheDocument();
    expect(onAddProject).toHaveBeenCalledTimes(1);
  });

  it("retries with create_dir: true on confirmation and clears the form on success", async () => {
    const onAddProject = vi
      .fn<(request: CreateProjectRequest) => Promise<ProjectRecord>>()
      .mockRejectedValueOnce(makeDirectoryNotFoundError())
      .mockResolvedValueOnce({
        id: "proj_new",
        name: "new-folder",
        path: MISSING_PATH,
      });
    renderPanel(onAddProject);

    fillForm("new-folder", MISSING_PATH, true);
    clickAddProject();

    const confirmButton = await screen.findByRole("button", {
      name: /create folder & add project/i,
    });
    fireEvent.click(confirmButton);

    await waitFor(() => {
      expect(onAddProject).toHaveBeenCalledTimes(2);
    });
    expect(onAddProject).toHaveBeenNthCalledWith(1, {
      name: "new-folder",
      path: MISSING_PATH,
      init_git: true,
    });
    expect(onAddProject).toHaveBeenNthCalledWith(2, {
      name: "new-folder",
      path: MISSING_PATH,
      init_git: true,
      create_dir: true,
    });

    await waitFor(() => {
      expect(screen.getByLabelText<HTMLInputElement>(/name/i).value).toBe("");
      expect(screen.getByLabelText<HTMLInputElement>(/path/i).value).toBe("");
      expect(screen.getByLabelText<HTMLInputElement>(/git/i).checked).toBe(
        false,
      );
    });
    expect(
      screen.queryByRole("button", { name: /create folder & add project/i }),
    ).not.toBeInTheDocument();
  });
});
