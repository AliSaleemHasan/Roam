import { act, cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { PermissionCard } from "./PermissionCard";

const ACCEPT = "application/json, application/problem+json";
const UUID_V4 =
  /^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/i;
const SESSION_ID = "sess_alpha";
const PERM_ID = "perm_bash";
const TOOL_NAME = "Bash";
const DETAIL = "rm -rf ./tmp";

function jsonResponse(body: unknown, status = 200): Response {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json" },
  });
}

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === "object" && value !== null && !Array.isArray(value);
}

function readJsonObject(
  body: BodyInit | null | undefined,
): Record<string, unknown> {
  if (typeof body !== "string") {
    throw new Error("expected a JSON string body");
  }
  const parsed: unknown = JSON.parse(body);
  if (!isRecord(parsed)) {
    throw new Error("expected a JSON object body");
  }
  return parsed;
}

async function postDecision(decision: "allow" | "deny"): Promise<void> {
  let release: ((response: Response) => void) | undefined;
  const fetchMock = vi.spyOn(globalThis, "fetch").mockImplementation(
    () =>
      new Promise((resolve) => {
        release = resolve;
      }),
  );

  render(
    <PermissionCard
      sessionId={SESSION_ID}
      permissionId={PERM_ID}
      toolName={TOOL_NAME}
      detail={DETAIL}
    />,
  );

  expect(screen.getByText(TOOL_NAME)).toBeVisible();
  expect(screen.getByText(DETAIL)).toBeVisible();

  const allow = screen.getByRole("button", { name: /^Allow$/ });
  const deny = screen.getByRole("button", { name: /^Deny$/ });
  fireEvent.click(decision === "allow" ? allow : deny);

  expect(fetchMock).toHaveBeenCalledTimes(1);
  expect(allow).toBeDisabled();
  expect(deny).toBeDisabled();

  fireEvent.click(allow);
  fireEvent.click(deny);
  expect(fetchMock).toHaveBeenCalledTimes(1);

  const [url, init] = fetchMock.mock.calls[0] ?? [];
  expect(url).toBe(`/api/v1/sessions/${SESSION_ID}/permission/${PERM_ID}`);
  expect(init?.method).toBe("POST");
  expect(init?.credentials).toBe("same-origin");
  const headers = new Headers(init?.headers);
  expect(headers.get("Accept")).toBe(ACCEPT);
  expect(headers.get("Content-Type")).toBe("application/json");
  expect(headers.get("Idempotency-Key")).toMatch(UUID_V4);
  expect(readJsonObject(init?.body)).toEqual({ decision });

  if (release === undefined) {
    throw new Error("permission reply did not call fetch");
  }
  const finish = release;
  await act(async () => {
    finish(
      jsonResponse({
        permission_id: PERM_ID,
        status: decision,
      }),
    );
  });
}

describe("PermissionCard", () => {
  afterEach(() => {
    cleanup();
    vi.restoreAllMocks();
  });

  it("shows the tool name and detail, and posts one allow or deny while both buttons stay disabled in flight", async () => {
    await postDecision("allow");
    cleanup();
    vi.restoreAllMocks();
    await postDecision("deny");
  });
});
