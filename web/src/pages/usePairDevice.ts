import { useCallback, useEffect, useRef, useState } from "react";
import { ApiError, pairDevice } from "../api/client";
import type { PairResponse } from "../types/device";
import { extractPairCode, readPairPath } from "./pairPath";

export interface PairErrorDisplay {
  readonly title: string;
  readonly detail: string;
  readonly code?: string;
  readonly requestId?: string;
  readonly canRetry: boolean;
}

export type PairState =
  | { readonly kind: "missing-code" }
  | { readonly kind: "pairing" }
  | { readonly kind: "paired"; readonly device: PairResponse }
  | { readonly kind: "error"; readonly error: PairErrorDisplay };

export interface UsePairDeviceParams {
  readonly code?: string;
  readonly onPaired: (result: PairResponse) => void;
}

export interface UsePairDeviceResult {
  readonly state: PairState;
  readonly retry: () => void;
  readonly submitCode: (rawInput: string) => boolean;
}

function readCodeFromLocation(): string {
  if (typeof window === "undefined") {
    return "";
  }
  const fromPath = readPairPath(window.location.pathname);
  if (fromPath !== null && fromPath.token !== "") {
    return fromPath.token;
  }
  return new URLSearchParams(window.location.search).get("code")?.trim() ?? "";
}

function resolveDeviceName(): string {
  if (typeof navigator === "undefined" || !navigator.userAgent) {
    return "Roam Web Client";
  }
  const ua = navigator.userAgent;
  if (/iPhone/i.test(ua)) {
    return "iPhone";
  }
  if (/iPad/i.test(ua)) {
    return "iPad";
  }
  if (/Android/i.test(ua)) {
    return "Android";
  }
  if (/Macintosh/i.test(ua)) {
    return "Mac browser";
  }
  if (/Windows/i.test(ua)) {
    return "Windows browser";
  }
  if (/Linux/i.test(ua)) {
    return "Linux browser";
  }
  return "Roam Web Client";
}

function formatPairError(error: unknown): PairErrorDisplay {
  if (error instanceof ApiError) {
    return {
      title: error.problem.title || "Pairing failed",
      detail:
        error.problem.detail ||
        "Scan a fresh QR code from `roam up` to pair this device.",
      code: error.code || undefined,
      requestId: error.requestId || undefined,
      canRetry: error.status === 429 || error.status >= 500,
    };
  }

  return {
    title: "Unable to reach Roam daemon",
    detail:
      "Confirm Tailscale is connected on this device and that `roam up` is running, then try again.",
    canRetry: true,
  };
}

export function usePairDevice({
  code,
  onPaired,
}: UsePairDeviceParams): UsePairDeviceResult {
  const [manualCode, setManualCode] = useState("");
  const effectiveCode = manualCode || (code ?? readCodeFromLocation()).trim();
  const [attempt, setAttempt] = useState(0);
  const [state, setState] = useState<PairState>(() =>
    effectiveCode ? { kind: "pairing" } : { kind: "missing-code" },
  );

  const onPairedRef = useRef(onPaired);
  onPairedRef.current = onPaired;

  const mountedRef = useRef(true);
  const lastAttemptKeyRef = useRef<string | null>(null);

  const retry = useCallback(() => {
    if (!effectiveCode) {
      return;
    }
    setState({ kind: "pairing" });
    setAttempt((current) => current + 1);
  }, [effectiveCode]);

  const submitCode = useCallback((rawInput: string): boolean => {
    const extracted = extractPairCode(rawInput);
    if (!extracted) {
      return false;
    }
    setManualCode(extracted);
    setState({ kind: "pairing" });
    setAttempt((current) => current + 1);
    return true;
  }, []);

  useEffect(() => {
    mountedRef.current = true;
    return () => {
      mountedRef.current = false;
    };
  }, []);

  useEffect(() => {
    if (!effectiveCode) {
      setState({ kind: "missing-code" });
      return;
    }

    const attemptKey = `${effectiveCode}:${attempt}`;
    if (lastAttemptKeyRef.current === attemptKey) {
      return;
    }
    lastAttemptKeyRef.current = attemptKey;
    setState({ kind: "pairing" });

    void pairDevice({
      code: effectiveCode,
      device_name: resolveDeviceName(),
    })
      .then((result) => {
        if (!mountedRef.current) {
          return;
        }
        setState({ kind: "paired", device: result });
        onPairedRef.current(result);
      })
      .catch((error: unknown) => {
        if (!mountedRef.current) {
          return;
        }
        setState({ kind: "error", error: formatPairError(error) });
      });
  }, [effectiveCode, attempt]);

  return { state, retry, submitCode };
}
