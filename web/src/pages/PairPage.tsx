import { useEffect, useState, type FormEvent, type ReactElement } from "react";
import type { PairResponse } from "../types/device";
import { usePairDevice, type PairState } from "./usePairDevice";

export interface PairPageProps {
  readonly code?: string;
  readonly onPaired: (result: PairResponse) => void;
}

interface MissingCodeControls {
  readonly codeInput: string;
  readonly inputError: string | null;
  readonly onCodeInputChange: (value: string) => void;
  readonly onManualSubmit: (event: FormEvent<HTMLFormElement>) => void;
}

function renderStatusContent(
  state: PairState,
  onRetry: () => void,
  manualControls: MissingCodeControls,
): ReactElement {
  switch (state.kind) {
    case "pairing":
      return (
        <div
          role="status"
          aria-live="polite"
          className="flex items-start gap-3 text-fg"
        >
          <span
            aria-hidden="true"
            className="mt-1 h-5 w-5 shrink-0 animate-spin rounded-full border-2 border-border border-t-fg motion-reduce:animate-none"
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
          className="space-y-2 border-t border-border pt-4 text-fg"
        >
          <p className="text-base font-semibold">Device paired</p>
          <p className="text-sm">
            Connected as{" "}
            <span className="font-mono">{state.device.tailscale_user}</span>.
            Opening workspace…
          </p>
        </div>
      );

    case "missing-code":
      return (
        <div className="space-y-4">
          <div
            role="alert"
            className="space-y-3 border-t border-border pt-4 text-fg"
          >
            <p className="text-base font-semibold">Missing pairing code</p>
            <p className="text-sm">
              This address has no pairing token. Scan the QR code from{" "}
              <code className="font-mono">roam up</code> to open a{" "}
              <code className="font-mono">/pair/&lt;token&gt;</code> link, or
              paste the code or link below.
            </p>
          </div>

          <form
            onSubmit={manualControls.onManualSubmit}
            className="space-y-3"
            noValidate
          >
            <div className="space-y-1.5">
              <label
                htmlFor="pair-code-input"
                className="block text-sm font-medium text-fg"
              >
                Pairing code or link
              </label>
              <input
                id="pair-code-input"
                type="text"
                value={manualControls.codeInput}
                onChange={(event) =>
                  manualControls.onCodeInputChange(event.target.value)
                }
                placeholder="Paste token or /pair/<token> URL"
                autoComplete="off"
                spellCheck={false}
                aria-invalid={manualControls.inputError ? true : undefined}
                aria-describedby={
                  manualControls.inputError ? "pair-code-error" : undefined
                }
                className="min-h-11 w-full rounded border border-border bg-canvas px-3 py-2 font-mono text-sm text-fg placeholder:font-sans placeholder:text-fg-muted focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-fg"
              />
              {manualControls.inputError && (
                <p id="pair-code-error" className="text-xs text-fg">
                  {manualControls.inputError}
                </p>
              )}
            </div>

            <button
              type="submit"
              className="inline-flex min-h-11 w-full items-center justify-center rounded border border-fg bg-fg px-4 py-2 text-sm font-semibold text-canvas motion-safe:active:scale-[0.97] focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-fg"
            >
              Pair device
            </button>
          </form>
        </div>
      );

    case "error":
      return (
        <div
          role="alert"
          className="space-y-4 border-t border-border pt-4 text-fg"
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
              className="inline-flex min-h-11 items-center justify-center rounded border border-fg bg-fg px-4 py-2 text-sm font-semibold text-canvas motion-safe:active:scale-[0.97] focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-fg"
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
  const { state, retry, submitCode } = usePairDevice({ code, onPaired });
  const [codeInput, setCodeInput] = useState("");
  const [inputError, setInputError] = useState<string | null>(null);

  useEffect(() => {
    document.title = "Pair device — Roam";
  }, []);

  const handleCodeInputChange = (value: string): void => {
    setCodeInput(value);
    if (inputError) {
      setInputError(null);
    }
  };

  const handleManualSubmit = (event: FormEvent<HTMLFormElement>): void => {
    event.preventDefault();
    if (!submitCode(codeInput)) {
      setInputError(
        "Enter a pairing token or a /pair/<token> link from `roam up`.",
      );
    }
  };

  return (
    <section
      aria-labelledby="pair-heading"
      className="mx-auto flex min-h-dvh w-full max-w-md flex-col justify-center px-4 py-8"
    >
      <div className="space-y-6">
        <header className="space-y-1 border-b border-border pb-6">
          <p className="font-[650] tracking-[-0.02em] text-fg">Roam</p>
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

        {renderStatusContent(state, retry, {
          codeInput,
          inputError,
          onCodeInputChange: handleCodeInputChange,
          onManualSubmit: handleManualSubmit,
        })}
      </div>
    </section>
  );
}
