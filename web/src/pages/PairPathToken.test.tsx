import { act, cleanup, render, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { ProblemDetails } from "../api/client";
import { App } from "../App";

const PATH_TOKEN = "Ab3_x-Yz9";

const pendingFetches: Array<(response: Response) => void> = [];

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

function requestUrl(input: RequestInfo | URL): string {
  if (typeof input === "string") {
    return input;
  }
  if (input instanceof URL) {
    return input.href;
  }
  return input.url;
}

function unpairedProblem(): ProblemDetails {
  return {
    type: "https://roam.local/errors/unauthorized",
    title: "Not paired",
    status: 401,
    detail: "Pair this device before opening the workspace.",
    code: "UNAUTHORIZED",
    request_id: "req_unpaired",
  };
}

async function settlePendingFetches(): Promise<void> {
  const waiting = pendingFetches.splice(0);
  if (waiting.length === 0) {
    return;
  }
  await act(async () => {
    for (const resolve of waiting) {
      resolve(problemResponse(unpairedProblem()));
    }
    await Promise.resolve();
  });
}

describe("pair path token", () => {
  afterEach(async () => {
    await settlePendingFetches();
    cleanup();
    vi.restoreAllMocks();
    window.history.pushState({}, "", "/");
  });

  it("posts /pair/<token> with an empty query to /api/v1/pair and does not show a missing code", async () => {
    window.history.pushState({}, "", `/pair/${PATH_TOKEN}`);
    expect(window.location.pathname).toBe(`/pair/${PATH_TOKEN}`);
    expect(window.location.search).toBe("");

    const fetchMock = vi.spyOn(globalThis, "fetch").mockImplementation((input, init) => {
      const url = requestUrl(input);
      if (url === "/api/v1/pair" && init?.method === "POST") {
        return Promise.resolve(
          jsonResponse({
            device_id: "dev_phone_42",
            tailscale_user: "alice@example.com",
          }),
        );
      }
      return Promise.resolve(problemResponse(unpairedProblem()));
    });

    render(<App />);

    await waitFor(() => {
      expect(screen.queryByText("Missing pairing code")).not.toBeInTheDocument();
      const posts = fetchMock.mock.calls.filter((call) => {
        const [url, init] = call;
        return requestUrl(url) === "/api/v1/pair" && init?.method === "POST";
      });
      expect(posts).toHaveLength(1);
    });

    const pairPost = fetchMock.mock.calls.find((call) => {
      const [url, init] = call;
      return requestUrl(url) === "/api/v1/pair" && init?.method === "POST";
    });
    const init = pairPost?.[1];
    expect(init?.method).toBe("POST");
    const parsedBody: unknown =
      typeof init?.body === "string" ? JSON.parse(init.body) : null;
    expect(parsedBody).toMatchObject({
      code: PATH_TOKEN,
      device_name: expect.any(String),
    });
    expect(window.location.search).toBe("");
  });

  it("shows the pair screen first for /pair/<token>, not a session check", () => {
    window.history.pushState({}, "", `/pair/${PATH_TOKEN}`);
    expect(window.location.search).toBe("");

    vi.spyOn(globalThis, "fetch").mockImplementation(
      () =>
        new Promise((resolve) => {
          pendingFetches.push(resolve);
        }),
    );

    render(<App />);

    expect(screen.queryByText(/Checking session/)).not.toBeInTheDocument();
    expect(
      screen.getByRole("heading", { name: "Pair this device" }),
    ).toBeInTheDocument();
  });
});
