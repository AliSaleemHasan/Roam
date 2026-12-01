/// <reference types="vite/client" />
import { afterEach, describe, expect, it, vi } from "vitest";
import { listProjects } from "./client";

function jsonResponse(body: unknown, status = 200): Response {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json" },
  });
}

describe("no stale forge fields in web/src", () => {
  afterEach(() => {
    vi.restoreAllMocks();
  });

  it("listProjects() omits forge_type and forge_remote even when present in payload", async () => {
    vi.spyOn(globalThis, "fetch").mockResolvedValueOnce(
      jsonResponse({
        items: [
          {
            id: "proj-clean",
            name: "roam",
            path: "/home/ash/code/roam",
            updated_at: 1732784400,
          },
          {
            id: "proj-legacy",
            name: "legacy",
            path: "/home/ash/code/legacy",
            vcs_type: "git",
            forge_type: "github",
            forge_remote: "roam-dev/roam",
            updated_at: 1732784500,
          },
        ],
        next_cursor: "",
      }),
    );

    const listed = await listProjects();
    expect(listed.items).toHaveLength(2);

    for (const project of listed.items) {
      expect("forge_type" in project).toBe(false);
      expect("forge_remote" in project).toBe(false);
    }

    expect(listed.items[0]).toEqual({
      id: "proj-clean",
      name: "roam",
      path: "/home/ash/code/roam",
      updated_at: 1732784400,
    });
    expect(listed.items[1]).toEqual({
      id: "proj-legacy",
      name: "legacy",
      path: "/home/ash/code/legacy",
      vcs_type: "git",
      updated_at: 1732784500,
    });
  });

  it("no non-test source file under web/src/ references forge_type, forge_remote, or forges", () => {
    const sourceFiles = import.meta.glob<string>(
      [
        "../**/*.ts",
        "../**/*.tsx",
        "!../**/*.test.ts",
        "!../**/*.test.tsx",
      ],
      { query: "?raw", import: "default", eager: true },
    );

    const paths = Object.keys(sourceFiles);
    expect(paths.length).toBeGreaterThan(0);

    const forbidden = /\b(forge_type|forge_remote|forges)\b/;
    const offenders: string[] = [];

    for (const [filePath, contents] of Object.entries(sourceFiles)) {
      if (forbidden.test(contents)) {
        offenders.push(filePath);
      }
    }

    expect(offenders).toEqual([]);
  });
});
