import { act, cleanup, renderHook, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { getMe, stopSession } from "../api/client";
import type { SessionRecord, StopSessionResponse } from "../types/workspace";
import { useWorkspaceData } from "./useWorkspaceData";

const STOP_SESSION_ID = "sess-stop";
const KEEP_SESSION_ID = "sess-keep";

function jsonResponse(body: unknown, status = 200): Response {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json" },
  });
}

function problemResponse(detail: string): Response {
  return new Response(
    JSON.stringify({
      type: "https://roam.dev/problems/internal-error",
      title: "Internal Server Error",
      status: 500,
      detail,
      code: "INTERNAL_ERROR",
      request_id: "req-stop",
    }),
    {
      status: 500,
      headers: { "Content-Type": "application/problem+json" },
    },
  );
}

function runningSession(id: string): SessionRecord {
  return {
    id,
    project_id: "proj-1",
    agent_id: "agt",
    model_id: "m1",
    status: "running",
  };
}

function statusOf(sessions: readonly SessionRecord[], id: string): string {
  const match = sessions.find((session) => session.id === id);
  if (match === undefined) {
    throw new Error(`missing session ${id}`);
  }
  return match.status;
}

describe("stop session without a checkpoint", () => {
  afterEach(() => {
    cleanup();
    vi.restoreAllMocks();
  });

  it("parses a stop response with an empty checkpoint_id and still rejects other empty fields", async () => {
    const fetchMock = vi.spyOn(globalThis, "fetch");

    fetchMock.mockResolvedValueOnce(
      jsonResponse({
        session_id: "",
        status: "paused_resumable",
        checkpoint_id: "cp-1",
      }),
    );
    await expect(stopSession("sess-empty-id")).rejects.toThrow(/session_id/);

    fetchMock.mockResolvedValueOnce(
      jsonResponse({
        session_id: "sess-empty-status",
        status: "",
        checkpoint_id: "cp-1",
      }),
    );
    await expect(stopSession("sess-empty-status")).rejects.toThrow(/status/);

    fetchMock.mockResolvedValueOnce(
      jsonResponse({
        device_id: "",
        tailscale_user: "alice@example.com",
        paired_at: "2026-11-27T09:00:00Z",
      }),
    );
    await expect(getMe()).rejects.toThrow(/device_id/);

    fetchMock.mockResolvedValueOnce(
      jsonResponse({
        session_id: "sess-empty-cp",
        status: "paused_resumable",
        checkpoint_id: "",
      }),
    );
    await expect(stopSession("sess-empty-cp")).resolves.toEqual({
      session_id: "sess-empty-cp",
      status: "paused_resumable",
      checkpoint_id: "",
    });
  });

  it("stores the stopped status from an empty checkpoint_id and leaves the previous status when stop throws", async () => {
    vi.spyOn(globalThis, "fetch").mockImplementation((input, init) => {
      const url =
        typeof input === "string"
          ? input
          : input instanceof URL
            ? input.toString()
            : input.url;
      const method = init?.method ?? "GET";
      if (method === "GET" && url.endsWith("/api/v1/capabilities")) {
        return Promise.resolve(
          jsonResponse({ agents: [], providers: [], workspace_roots: [] }),
        );
      }
      if (method === "GET" && url.endsWith("/api/v1/projects")) {
        return Promise.resolve(jsonResponse({ items: [], next_cursor: "" }));
      }
      if (method === "GET" && url.endsWith("/api/v1/sessions")) {
        return Promise.resolve(
          jsonResponse({
            items: [
              runningSession(STOP_SESSION_ID),
              runningSession(KEEP_SESSION_ID),
            ],
            next_cursor: "",
          }),
        );
      }
      if (
        method === "POST" &&
        url.endsWith(`/api/v1/sessions/${KEEP_SESSION_ID}/stop`)
      ) {
        return Promise.resolve(
          problemResponse("Could not stop this session."),
        );
      }
      if (
        method === "POST" &&
        url.endsWith(`/api/v1/sessions/${STOP_SESSION_ID}/stop`)
      ) {
        return Promise.resolve(
          jsonResponse({
            session_id: STOP_SESSION_ID,
            status: "paused_resumable",
            checkpoint_id: "",
          }),
        );
      }
      return Promise.reject(new Error(`unexpected fetch ${method} ${url}`));
    });

    const { result } = renderHook(() => useWorkspaceData());
    await waitFor(() => {
      expect(result.current.loading).toBe(false);
      expect(result.current.error).toBeNull();
      expect(result.current.sessions.map((session) => session.id)).toEqual([
        STOP_SESSION_ID,
        KEEP_SESSION_ID,
      ]);
    });

    let thrown: unknown;
    await act(async () => {
      try {
        await result.current.endSession(KEEP_SESSION_ID);
      } catch (error: unknown) {
        thrown = error;
      }
    });
    expect(thrown).toBeInstanceOf(Error);
    expect((thrown as Error).message).toContain("Could not stop this session.");
    expect(statusOf(result.current.sessions, KEEP_SESSION_ID)).toBe("running");
    expect(statusOf(result.current.sessions, STOP_SESSION_ID)).toBe("running");

    let stopped: StopSessionResponse | undefined;
    await act(async () => {
      stopped = await result.current.endSession(STOP_SESSION_ID);
    });
    expect(stopped).toEqual({
      session_id: STOP_SESSION_ID,
      status: "paused_resumable",
      checkpoint_id: "",
    });
    expect(statusOf(result.current.sessions, STOP_SESSION_ID)).toBe(
      "paused_resumable",
    );
    expect(statusOf(result.current.sessions, KEEP_SESSION_ID)).toBe("running");
  });
});
