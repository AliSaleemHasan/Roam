import { afterEach, describe, expect, it, vi } from "vitest";
import {
  ApiError,
  createProject,
  getMe,
  pairDevice,
  type ProblemDetails,
} from "./client";

const UUID_V4_PATTERN =
  /^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/i;

function jsonResponse(body: unknown, status = 200): Response {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json" },
  });
}

function problemResponse(problem: ProblemDetails): Response {
  return new Response(JSON.stringify(problem), {
    status: problem.status,
    headers: { "Content-Type": "application/problem+json" },
  });
}

describe("API client", () => {
  afterEach(() => {
    vi.restoreAllMocks();
  });

  it("parses typed GET /api/v1/me payloads without attaching Idempotency-Key", async () => {
    const fetchMock = vi.spyOn(globalThis, "fetch").mockResolvedValueOnce(
      jsonResponse({
        device_id: "dev_01",
        tailscale_user: "alice@example.com",
        paired_at: "2026-11-27T09:00:00Z",
      }),
    );

    const me = await getMe();

    expect(me).toEqual({
      device_id: "dev_01",
      tailscale_user: "alice@example.com",
      paired_at: "2026-11-27T09:00:00Z",
    });

    expect(fetchMock).toHaveBeenCalledTimes(1);
    const [url, init] = fetchMock.mock.calls[0] ?? [];
    expect(url).toBe("/api/v1/me");
    expect(init?.method ?? "GET").toBe("GET");
    expect(init?.credentials).toBe("same-origin");
    const headers = new Headers(init?.headers);
    expect(headers.get("Idempotency-Key")).toBeNull();
  });

  it("automatically attaches a unique UUID Idempotency-Key header on each mutating POST", async () => {
    const fetchMock = vi
      .spyOn(globalThis, "fetch")
      .mockResolvedValueOnce(
        jsonResponse(
          {
            project: {
              id: "proj_1",
              name: "alpha",
              path: "/work/alpha",
              root_id: "root_1",
            },
          },
          201,
        ),
      )
      .mockResolvedValueOnce(
        jsonResponse(
          {
            project: {
              id: "proj_2",
              name: "beta",
              path: "/work/beta",
              root_id: "root_1",
            },
          },
          201,
        ),
      );

    const first = await createProject({
      name: "alpha",
      root_id: "root_1",
      init_git: true,
    });
    const second = await createProject({
      name: "beta",
      root_id: "root_1",
      init_git: false,
    });

    expect(first.project.id).toBe("proj_1");
    expect(second.project.id).toBe("proj_2");
    expect(fetchMock).toHaveBeenCalledTimes(2);

    const [firstUrl, firstInit] = fetchMock.mock.calls[0] ?? [];
    const [secondUrl, secondInit] = fetchMock.mock.calls[1] ?? [];
    expect(firstUrl).toBe("/api/v1/projects");
    expect(secondUrl).toBe("/api/v1/projects");
    expect(firstInit?.method).toBe("POST");
    expect(secondInit?.method).toBe("POST");

    const firstHeaders = new Headers(firstInit?.headers);
    const secondHeaders = new Headers(secondInit?.headers);
    const firstKey = firstHeaders.get("Idempotency-Key");
    const secondKey = secondHeaders.get("Idempotency-Key");

    expect(firstHeaders.get("Content-Type")).toContain("application/json");
    expect(firstKey).toMatch(UUID_V4_PATTERN);
    expect(secondKey).toMatch(UUID_V4_PATTERN);
    expect(firstKey).not.toBe(secondKey);
  });

  it("decodes RFC 9457 application/problem+json errors into a typed ApiError", async () => {
    const problem: ProblemDetails = {
      type: "https://roam.local/errors/pairing-expired",
      title: "Pairing code expired",
      status: 401,
      detail: "This QR pairing code has expired. Run `roam up` to generate a new one.",
      code: "PAIRING_CODE_EXPIRED",
      request_id: "req_abc123",
    };

    vi.spyOn(globalThis, "fetch").mockResolvedValueOnce(problemResponse(problem));

    let caught: unknown;
    try {
      await pairDevice({ code: "expired-token", device_name: "Pixel 9" });
    } catch (error) {
      caught = error;
    }

    expect(caught).toBeInstanceOf(ApiError);
    if (caught instanceof ApiError) {
      expect(caught.status).toBe(401);
      expect(caught.code).toBe("PAIRING_CODE_EXPIRED");
      expect(caught.requestId).toBe("req_abc123");
      expect(caught.problem).toEqual(problem);
      expect(caught.message).toContain("expired");
    }
  });

  it("rejects malformed /api/v1/* payloads at the client boundary", async () => {
    const fetchMock = vi
      .spyOn(globalThis, "fetch")
      .mockResolvedValueOnce(jsonResponse({ unexpected: true }, 200));

    await expect(getMe()).rejects.toThrow(/invalid|malformed|payload|response/i);
    expect(fetchMock).toHaveBeenCalledTimes(1);
  });
});
