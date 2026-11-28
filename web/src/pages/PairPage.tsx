import { useEffect, type ReactElement } from "react";
import type { PairResponse } from "../types/device";
import { usePairDevice, type PairState } from "./usePairDevice";

export interface PairPageProps {
  readonly code?: string;
  readonly onPaired: (result: PairResponse) => void;
}

function renderStatusContent(
  state: PairState,
  onRetry: () => void,
): ReactElement {
  switch (state.kind) {
    case "pairing":
      return (
        <div
          role="status"
          aria-live="polite"
          className="flex flex-col items-center gap-4 py-6 text-center"
        >
          <span
            aria-hidden="true"
            className="h-9 w-9 animate-spin rounded-full border-2 border-border border-t-accent motion-reduce:animate-none"
          />
          <div className="space-y-1">
            <p className="text-base font-medium text-fg">
              Pairing this device…
            </p>
            <p className="text-sm text-fg-muted">
              Verifying your one-time QR token over Tailscale.
            </p>
          </div>
        </div>
      );

    case "paired":
      return (
        <div
          role="status"
          aria-live="polite"
          className="space-y-2 rounded-xl border border-success-border bg-success-bg p-4 text-success"
        >
          <p className="text-base font-semibold">Device paired</p>
          <p className="text-sm">
            Connected as <span className="font-mono">{state.device.tailscale_user}</span>.
            Opening workspace…
          </p>
        </div>
      );

    case "missing-code":
      return (
        <div
          role="alert"
          className="space-y-3 rounded-xl border border-danger-border bg-danger-bg p-4 text-danger"
        >
          <p className="text-base font-semibold">Missing pairing code</p>
          <p className="text-sm">
            This address has no <code className="font-mono">?code=</code>. The
            QR from <code className="font-mono">roam up</code> must open a link
            ending in <code className="font-mono">/pair?code=</code>. Run{" "}
            <code className="font-mono">roam up</code> again and scan that QR.
            Opening the site name by itself does not pair the phone.
          </p>
        </div>
      );

    case "error":
      return (
        <div
          role="alert"
          className="space-y-4 rounded-xl border border-danger-border bg-danger-bg p-4 text-danger"
        >
          <div className="space-y-1">
            <p className="text-base font-semibold">{state.error.title}</p>
            <p className="text-sm">{state.error.detail}</p>
          </div>
          {(state.error.code || state.error.requestId) && (
            <dl className="flex flex-wrap gap-x-4 gap-y-1 text-xs opacity-90">
              {state.error.code && (
                <div className="flex gap-1">
                  <dt className="font-medium">Code:</dt>
                  <dd className="font-mono">{state.error.code}</dd>
                </div>
              )}
              {state.error.requestId && (
                <div className="flex gap-1">
                  <dt className="font-medium">Request:</dt>
                  <dd className="font-mono">{state.error.requestId}</dd>
                </div>
              )}
            </dl>
          )}
          {state.error.canRetry && (
            <button
              type="button"
              onClick={onRetry}
              className="inline-flex min-h-11 items-center justify-center rounded-lg bg-accent px-4 py-2 text-sm font-medium text-accent-fg transition-colors hover:bg-accent-hover focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-accent"
            >
              Retry pairing
            </button>
          )}
        </div>
      );

    default: {
      const _exhaustive: never = state;
      return _exhaustive;
    }
  }
}

export function PairPage({ code, onPaired }: PairPageProps): ReactElement {
  const { state, retry } = usePairDevice({ code, onPaired });

  useEffect(() => {
    document.title = "Pair device — Roam";
  }, []);

  return (
    <section
      aria-labelledby="pair-heading"
      className="mx-auto flex min-h-dvh w-full max-w-md flex-col justify-center px-4 py-8"
    >
      <div className="space-y-6 rounded-2xl border border-border bg-surface p-6 shadow-sm">
        <header className="space-y-1">
          <p className="text-xs font-semibold tracking-wide uppercase text-accent">
            Roam
          </p>
          <h1
            id="pair-heading"
            tabIndex={-1}
            className="text-2xl font-semibold tracking-tight text-fg focus:outline-none"
          >
            Pair this device
          </h1>
          <p className="text-sm text-fg-muted">
            Private access to your local coding agents over Tailscale.
          </p>
        </header>

        {renderStatusContent(state, retry)}
      </div>
    </section>
  );
}
