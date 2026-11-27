import { cleanup, render, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { ProblemDetails } from "../api/client";
import { PairPage } from "./PairPage";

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

describe("PairPage", () => {
  afterEach(() => {
    cleanup();
    vi.restoreAllMocks();
    window.history.pushState({}, "", "/");
  });

  it("posts ?code= from /pair URL to /api/v1/pair and transitions on 200", async () => {
    window.history.pushState({}, "", "/pair?code=qr-token-xyz");
    const onPaired = vi.fn();

    const fetchMock = vi.spyOn(globalThis, "fetch").mockResolvedValueOnce(
      jsonResponse({
        device_id: "dev_phone_42",
        tailscale_user: "alice@example.com",
      }),
    );

    render(<PairPage onPaired={onPaired} />);

    await waitFor(() => {
      expect(onPaired).toHaveBeenCalledWith({
        device_id: "dev_phone_42",
        tailscale_user: "alice@example.com",
      });
    });

    expect(fetchMock).toHaveBeenCalledTimes(1);
    const [url, init] = fetchMock.mock.calls[0] ?? [];
    expect(url).toBe("/api/v1/pair");
    expect(init?.method).toBe("POST");
    const parsedBody: unknown =
      typeof init?.body === "string" ? JSON.parse(init.body) : null;
    expect(parsedBody).toMatchObject({
      code: "qr-token-xyz",
      device_name: expect.any(String),
    });
  });

  it("shows an actionable RFC 9457 error on 401 without transitioning", async () => {
    window.history.pushState({}, "", "/pair?code=expired-token");
    const onPaired = vi.fn();

    vi.spyOn(globalThis, "fetch").mockResolvedValueOnce(
      problemResponse({
        type: "https://roam.local/errors/pairing-expired",
        title: "Pairing code expired",
        status: 401,
        detail: "Scan a fresh QR code from `roam up` to pair this device.",
        code: "PAIRING_CODE_EXPIRED",
        request_id: "req_401",
      }),
    );

    render(<PairPage onPaired={onPaired} />);

    const alert = await screen.findByRole("alert");
    expect(alert).toHaveTextContent(/Pairing code expired/i);
    expect(alert).toHaveTextContent(/Scan a fresh QR code/i);
    expect(onPaired).not.toHaveBeenCalled();
  });

  it("shows an actionable RFC 9457 error on 429 rate limit without transitioning", async () => {
    window.history.pushState({}, "", "/pair?code=rate-limited-token");
    const onPaired = vi.fn();

    vi.spyOn(globalThis, "fetch").mockResolvedValueOnce(
      problemResponse({
        type: "https://roam.local/errors/rate-limited",
        title: "Too many pairing attempts",
        status: 429,
        detail: "Wait one minute before retrying pairing.",
        code: "RATE_LIMITED",
        request_id: "req_429",
      }),
    );

    render(<PairPage onPaired={onPaired} />);

    const alert = await screen.findByRole("alert");
    expect(alert).toHaveTextContent(/Too many pairing attempts/i);
    expect(alert).toHaveTextContent(/Wait one minute/i);
    expect(onPaired).not.toHaveBeenCalled();
  });

  it("shows an actionable error without calling fetch when ?code= is missing", async () => {
    window.history.pushState({}, "", "/pair");
    const onPaired = vi.fn();
    const fetchMock = vi.spyOn(globalThis, "fetch");

    render(<PairPage onPaired={onPaired} />);

    const alert = await screen.findByRole("alert");
    expect(alert).toHaveTextContent(/QR|code/i);
    expect(fetchMock).not.toHaveBeenCalled();
    expect(onPaired).not.toHaveBeenCalled();
  });
});
