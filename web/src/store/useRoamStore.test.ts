import { cleanup, renderHook, act } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import {
  useRoamStore,
  type OptimisticPrompt,
} from "./useRoamStore";

const SESSION_ID = "sess_alpha";
const PROMPT_TEXT = "rename the flaky helper";
const ACCEPTED_EVENT_ID = 9042;

function jsonResponse(body: unknown, status = 200): Response {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json" },
  });
}

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === "object" && value !== null && !Array.isArray(value);
}

function readPromptText(body: BodyInit | null | undefined): string {
  if (typeof body !== "string") {
    throw new Error("expected a JSON string body");
  }
  const parsed: unknown = JSON.parse(body);
  if (!isRecord(parsed) || typeof parsed["text"] !== "string") {
    throw new Error("expected request body { text }");
  }
  return parsed["text"];
}

describe("useRoamStore", () => {
  afterEach(() => {
    cleanup();
    vi.restoreAllMocks();
  });

  it("shows a sent prompt immediately and reconciles it to the server accepted_event_id", async () => {
    let releaseResponse: ((response: Response) => void) | undefined;
    const fetchMock = vi.spyOn(globalThis, "fetch").mockImplementation(
      () =>
        new Promise((resolve) => {
          releaseResponse = resolve;
        }),
    );

    const { result } = renderHook(() => useRoamStore());
    let pending: Promise<void> = Promise.resolve();
    act(() => {
      pending = result.current.sendPrompt({
        sessionId: SESSION_ID,
        text: PROMPT_TEXT,
      });
    });

    const shownImmediately: OptimisticPrompt = {
      state: "pending",
      sessionId: SESSION_ID,
      text: PROMPT_TEXT,
    };
    expect(result.current.prompts).toEqual([shownImmediately]);

    if (releaseResponse === undefined) {
      throw new Error("sendPrompt did not call fetch");
    }
    releaseResponse(
      jsonResponse({ accepted_event_id: ACCEPTED_EVENT_ID }, 202),
    );

    await act(async () => {
      await pending;
    });

    const reconciled: OptimisticPrompt = {
      state: "accepted",
      sessionId: SESSION_ID,
      text: PROMPT_TEXT,
      eventId: ACCEPTED_EVENT_ID,
    };
    expect(result.current.prompts).toEqual([reconciled]);
    expect(fetchMock).toHaveBeenCalledTimes(1);
    const [url, init] = fetchMock.mock.calls[0] ?? [];
    expect(url).toBe(`/api/v1/sessions/${SESSION_ID}/input`);
    expect(init?.method).toBe("POST");
    expect(init?.credentials).toBe("same-origin");
    const headers = new Headers(init?.headers);
    expect(headers.get("Content-Type")).toContain("application/json");
    expect(readPromptText(init?.body)).toBe(PROMPT_TEXT);
  });
});
