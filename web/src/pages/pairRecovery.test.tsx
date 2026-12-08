import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { getMe, type ProblemDetails } from "../api/client";
import { App } from "../App";
import { PairPage } from "./PairPage";

const UNIX_PAIRED_AT_SECONDS = 1795898510;
const EXPECTED_ISO_PAIRED_AT = new Date(
  UNIX_PAIRED_AT_SECONDS * 1000,
).toISOString();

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

// jsdom has no HTMLDialogElement.showModal. Opening the menu calls it.
function installModalDialog(): () => void {
  const proto = HTMLDialogElement.prototype;
  const previousShowModal = proto.showModal;
  const previousClose = proto.close;
  proto.showModal = function showModal(this: HTMLDialogElement): void {
    this.open = true;
  };
  proto.close = function close(this: HTMLDialogElement): void {
    this.open = false;
    this.dispatchEvent(new Event("close"));
  };
  return () => {
    if (typeof previousShowModal === "function") {
      proto.showModal = previousShowModal;
    } else {
      Reflect.deleteProperty(proto, "showModal");
    }
    if (typeof previousClose === "function") {
      proto.close = previousClose;
    } else {
      Reflect.deleteProperty(proto, "close");
    }
  };
}

function chooseDevice(): void {
  fireEvent.click(screen.getByRole("button", { name: "Menu" }));
  fireEvent.click(
    within(screen.getByRole("dialog", { name: "Sessions" })).getByRole("button", {
      name: "Device",
    }),
  );
}

describe("pair recovery", () => {
  let restoreModalDialog: (() => void) | null = null;

  beforeEach(() => {
    restoreModalDialog = installModalDialog();
  });

  afterEach(() => {
    cleanup();
    restoreModalDialog?.();
    restoreModalDialog = null;
    vi.restoreAllMocks();
    window.history.pushState({}, "", "/");
  });

  it("normalizes numeric Unix-second paired_at from /api/v1/me to ISO string and still accepts ISO strings", async () => {
    vi.spyOn(globalThis, "fetch")
      .mockResolvedValueOnce(
        jsonResponse({
          device_id: "dev_num_1",
          tailscale_user: "alice@example.com",
          paired_at: UNIX_PAIRED_AT_SECONDS,
        }),
      )
      .mockResolvedValueOnce(
        jsonResponse({
          device_id: "dev_str_2",
          tailscale_user: "alice@example.com",
          paired_at: "2026-11-27T09:00:00Z",
        }),
      );

    const fromNumber = await getMe();
    expect(fromNumber).toEqual({
      device_id: "dev_num_1",
      tailscale_user: "alice@example.com",
      paired_at: EXPECTED_ISO_PAIRED_AT,
    });

    const fromString = await getMe();
    expect(fromString).toEqual({
      device_id: "dev_str_2",
      tailscale_user: "alice@example.com",
      paired_at: "2026-11-27T09:00:00Z",
    });
  });

  it("stays paired in the workspace after POST /api/v1/pair when GET /api/v1/me returns numeric paired_at", async () => {
    window.history.pushState({}, "", "/pair/tok_numeric_me");

    vi.spyOn(globalThis, "fetch").mockImplementation((input, init) => {
      const url = requestUrl(input);
      if (url === "/api/v1/pair" && init?.method === "POST") {
        return Promise.resolve(
          jsonResponse({
            device_id: "dev_phone_1",
            tailscale_user: "alice@example.com",
          }),
        );
      }
      if (url === "/api/v1/me") {
        return Promise.resolve(
          jsonResponse({
            device_id: "dev_phone_1",
            tailscale_user: "alice@example.com",
            paired_at: UNIX_PAIRED_AT_SECONDS,
          }),
        );
      }
      return Promise.reject(new Error(`Unexpected fetch: ${url}`));
    });

    render(<App />);

    expect(
      await screen.findByRole("heading", { name: "Sessions" }),
    ).toBeInTheDocument();
    expect(screen.getByText("alice@example.com")).toBeInTheDocument();
    expect(screen.queryByText("Missing pairing code")).not.toBeInTheDocument();

    chooseDevice();

    expect(
      await screen.findByRole("heading", { name: "Device" }),
    ).toBeInTheDocument();
    expect(
      await screen.findByText(EXPECTED_ISO_PAIRED_AT),
    ).toBeInTheDocument();
    expect(screen.queryByText("Missing pairing code")).not.toBeInTheDocument();
  });

  it("does not bounce a paired session back to PairPage when GET /api/v1/me fails with a non-401 error", async () => {
    window.history.pushState({}, "", "/pair/tok_non_401");

    const fetchMock = vi
      .spyOn(globalThis, "fetch")
      .mockImplementation((input, init) => {
        const url = requestUrl(input);
        if (url === "/api/v1/pair" && init?.method === "POST") {
          return Promise.resolve(
            jsonResponse({
              device_id: "dev_phone_2",
              tailscale_user: "bob@example.com",
            }),
          );
        }
        if (url === "/api/v1/me") {
          return Promise.resolve(
            problemResponse({
              type: "https://roam.local/errors/internal",
              title: "Internal server error",
              status: 500,
              detail: "Temporary backend error.",
              code: "INTERNAL_ERROR",
              request_id: "req_500",
            }),
          );
        }
        return Promise.reject(new Error(`Unexpected fetch: ${url}`));
      });

    render(<App />);

    expect(
      await screen.findByRole("heading", { name: "Sessions" }),
    ).toBeInTheDocument();

    chooseDevice();

    await waitFor(() => {
      const meCalls = fetchMock.mock.calls.filter(
        ([url]) => requestUrl(url) === "/api/v1/me",
      );
      expect(meCalls.length).toBeGreaterThanOrEqual(1);
    });

    expect(
      screen.getByRole("heading", { name: "Device" }),
    ).toBeInTheDocument();
    expect(screen.getByText("bob@example.com")).toBeInTheDocument();
    expect(screen.queryByText("Missing pairing code")).not.toBeInTheDocument();
    expect(
      screen.queryByRole("heading", { name: "Pair this device" }),
    ).not.toBeInTheDocument();
  });

  it("shows /pair/ guidance and lets users submit a raw token or full /pair/<token> URL when no code is in the URL", async () => {
    window.history.pushState({}, "", "/pair");
    const onPairedRaw = vi.fn();

    const fetchMock = vi
      .spyOn(globalThis, "fetch")
      .mockResolvedValueOnce(
        jsonResponse({
          device_id: "dev_manual_1",
          tailscale_user: "alice@example.com",
        }),
      )
      .mockResolvedValueOnce(
        jsonResponse({
          device_id: "dev_manual_2",
          tailscale_user: "alice@example.com",
        }),
      );

    render(<PairPage onPaired={onPairedRaw} />);

    const alert = await screen.findByRole("alert");
    expect(alert).toHaveTextContent(/\/pair\//);

    const rawInput = screen.getByRole("textbox");
    const rawSubmit = screen.getByRole("button", {
      name: /pair|submit|connect/i,
    });
    fireEvent.change(rawInput, { target: { value: "manual-token-123" } });
    fireEvent.click(rawSubmit);

    await waitFor(() => {
      expect(onPairedRaw).toHaveBeenCalledWith({
        device_id: "dev_manual_1",
        tailscale_user: "alice@example.com",
      });
    });

    const firstInit = fetchMock.mock.calls[0]?.[1];
    expect(fetchMock.mock.calls[0]?.[0]).toBe("/api/v1/pair");
    expect(firstInit?.method).toBe("POST");
    expect(
      typeof firstInit?.body === "string" ? JSON.parse(firstInit.body) : null,
    ).toMatchObject({
      code: "manual-token-123",
      device_name: expect.any(String),
    });

    cleanup();
    window.history.pushState({}, "", "/pair");
    const onPairedUrl = vi.fn();
    render(<PairPage onPaired={onPairedUrl} />);

    const urlInput = screen.getByRole("textbox");
    const urlSubmit = screen.getByRole("button", {
      name: /pair|submit|connect/i,
    });
    fireEvent.change(urlInput, {
      target: { value: "https://roam.tailnet.ts.net/pair/url-token-456" },
    });
    fireEvent.click(urlSubmit);

    await waitFor(() => {
      expect(onPairedUrl).toHaveBeenCalledWith({
        device_id: "dev_manual_2",
        tailscale_user: "alice@example.com",
      });
    });

    const secondInit = fetchMock.mock.calls[1]?.[1];
    expect(fetchMock.mock.calls[1]?.[0]).toBe("/api/v1/pair");
    expect(secondInit?.method).toBe("POST");
    expect(
      typeof secondInit?.body === "string" ? JSON.parse(secondInit.body) : null,
    ).toMatchObject({
      code: "url-token-456",
      device_name: expect.any(String),
    });
  });
});
