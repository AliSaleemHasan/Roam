import { useId, useState, type FormEvent, type ReactElement } from "react";
import { ApiError } from "../api/client";
import type {
  CapabilitiesResponse,
  ConnectProviderRequest,
  ConnectProviderResponse,
} from "../types/workspace";

export interface ConnectProviderCardProps {
  readonly onRescan: () => Promise<CapabilitiesResponse>;
  readonly onConnectProvider: (
    request: ConnectProviderRequest,
  ) => Promise<ConnectProviderResponse>;
  readonly onSuccess?: () => void;
}

type ProviderPresetId = "ollama" | "lm-studio" | "custom";

interface ProviderPreset {
  readonly key: ProviderPresetId;
  readonly label: string;
  readonly defaultId: string;
  readonly defaultBaseUrl: string;
  readonly instructions: string;
}

const PROVIDER_PRESETS: readonly ProviderPreset[] = [
  {
    key: "ollama",
    label: "Ollama",
    defaultId: "ollama",
    defaultBaseUrl: "http://127.0.0.1:11434/v1",
    instructions:
      "Start Ollama on this computer, then connect to its local OpenAI-compatible server.",
  },
  {
    key: "lm-studio",
    label: "LM Studio",
    defaultId: "lm-studio",
    defaultBaseUrl: "http://127.0.0.1:1234/v1",
    instructions:
      "Enable the local server in LM Studio, then connect to port 1234 to load its models.",
  },
  {
    key: "custom",
    label: "Custom URL",
    defaultId: "",
    defaultBaseUrl: "",
    instructions:
      "Enter a short provider name and the OpenAI-compatible /v1 URL for your model server.",
  },
];

function formatConnectError(error: unknown, fallback: string): string {
  if (error instanceof ApiError) {
    return error.problem.detail.length > 0
      ? error.problem.detail
      : error.problem.title;
  }
  if (error instanceof Error && error.message.length > 0) {
    return error.message;
  }
  return fallback;
}

export function ConnectProviderCard({
  onRescan,
  onConnectProvider,
  onSuccess,
}: ConnectProviderCardProps): ReactElement {
  const providerIdField = useId();
  const baseUrlField = useId();

  const initialPreset = PROVIDER_PRESETS[0];
  const [selectedPreset, setSelectedPreset] =
    useState<ProviderPresetId>("ollama");
  const [providerId, setProviderId] = useState<string>(
    initialPreset?.defaultId ?? "ollama",
  );
  const [baseUrl, setBaseUrl] = useState<string>(
    initialPreset?.defaultBaseUrl ?? "http://127.0.0.1:11434/v1",
  );
  const [scanning, setScanning] = useState(false);
  const [connecting, setConnecting] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const activePreset =
    PROVIDER_PRESETS.find((preset) => preset.key === selectedPreset) ??
    PROVIDER_PRESETS[0];
  const busy = scanning || connecting;

  function applyPreset(preset: ProviderPreset): void {
    setSelectedPreset(preset.key);
    setProviderId(preset.defaultId);
    setBaseUrl(preset.defaultBaseUrl);
    setError(null);
  }

  async function handleRescan(): Promise<void> {
    setScanning(true);
    setError(null);
    try {
      await onRescan();
      onSuccess?.();
    } catch (err: unknown) {
      setError(
        formatConnectError(
          err,
          "Could not scan for local agents and model servers.",
        ),
      );
    } finally {
      setScanning(false);
    }
  }

  async function handleSubmit(
    event: FormEvent<HTMLFormElement>,
  ): Promise<void> {
    event.preventDefault();
    const trimmedId = providerId.trim();
    const trimmedUrl = baseUrl.trim();
    if (trimmedId.length === 0 || trimmedUrl.length === 0) {
      setError("Enter both a provider ID and a server URL.");
      return;
    }

    setConnecting(true);
    setError(null);
    try {
      await onConnectProvider({
        id: trimmedId,
        base_url: trimmedUrl,
      });
      onSuccess?.();
    } catch (err: unknown) {
      setError(
        formatConnectError(
          err,
          "Could not connect to the model server. Check that it is running and try again.",
        ),
      );
    } finally {
      setConnecting(false);
    }
  }

  return (
    <section
      aria-label="Connect model server or scan for agents"
      className="space-y-4 rounded-2xl border border-border bg-surface p-5"
    >
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div className="space-y-1">
          <h2 className="text-base font-semibold text-fg">
            Connect a model server
          </h2>
          <p className="text-sm text-fg-muted">
            Scan for installed coding agents and local servers, or connect an
            OpenAI-compatible model server below.
          </p>
        </div>

        <button
          type="button"
          disabled={busy}
          onClick={() => {
            void handleRescan();
          }}
          className="inline-flex min-h-11 min-w-11 items-center justify-center rounded-lg border border-border bg-canvas px-4 py-2 text-sm font-medium text-fg transition-colors hover:bg-surface-subtle focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-accent disabled:opacity-60"
        >
          {scanning ? "Scanning…" : "Scan again"}
        </button>
      </div>

      {error !== null ? (
        <p
          role="alert"
          className="rounded-lg border border-danger-border bg-danger-bg px-3 py-2 text-sm text-danger"
        >
          {error}
        </p>
      ) : null}

      <div
        role="group"
        aria-label="Model server presets"
        className="flex flex-wrap gap-2"
      >
        {PROVIDER_PRESETS.map((preset) => {
          const isSelected = preset.key === selectedPreset;
          return (
            <button
              key={preset.key}
              type="button"
              disabled={busy}
              aria-pressed={isSelected}
              onClick={() => {
                applyPreset(preset);
              }}
              className={
                isSelected
                  ? "inline-flex min-h-11 items-center justify-center rounded-lg border border-accent bg-accent px-3.5 py-2 text-sm font-medium text-accent-fg transition-colors focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-accent disabled:opacity-60"
                  : "inline-flex min-h-11 items-center justify-center rounded-lg border border-border bg-canvas px-3.5 py-2 text-sm font-medium text-fg transition-colors hover:bg-surface-subtle focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-accent disabled:opacity-60"
              }
            >
              {preset.label}
            </button>
          );
        })}
      </div>

      {activePreset !== undefined ? (
        <p className="text-sm text-fg-muted">{activePreset.instructions}</p>
      ) : null}

      <form
        onSubmit={(event) => {
          void handleSubmit(event);
        }}
        className="space-y-4"
      >
        <div className="grid gap-4 sm:grid-cols-2">
          <div className="space-y-1.5">
            <label
              htmlFor={providerIdField}
              className="block text-sm font-medium text-fg"
            >
              Provider ID
            </label>
            <input
              id={providerIdField}
              type="text"
              value={providerId}
              disabled={busy}
              onChange={(event) => {
                setProviderId(event.currentTarget.value);
              }}
              placeholder="ollama"
              className="min-h-11 w-full rounded-lg border border-border bg-canvas px-3 py-2 text-sm text-fg placeholder:text-fg-muted focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-accent disabled:opacity-60"
            />
          </div>

          <div className="space-y-1.5">
            <label
              htmlFor={baseUrlField}
              className="block text-sm font-medium text-fg"
            >
              Server URL
            </label>
            <input
              id={baseUrlField}
              type="url"
              value={baseUrl}
              disabled={busy}
              onChange={(event) => {
                setBaseUrl(event.currentTarget.value);
              }}
              placeholder="http://127.0.0.1:11434/v1"
              className="min-h-11 w-full rounded-lg border border-border bg-canvas px-3 py-2 text-sm text-fg placeholder:text-fg-muted focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-accent disabled:opacity-60"
            />
          </div>
        </div>

        <div>
          <button
            type="submit"
            disabled={
              busy ||
              providerId.trim().length === 0 ||
              baseUrl.trim().length === 0
            }
            className="inline-flex min-h-11 w-full items-center justify-center rounded-lg bg-accent px-4 py-2 text-sm font-medium text-accent-fg transition-colors hover:bg-accent-hover focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-accent disabled:opacity-60 sm:w-auto"
          >
            {connecting ? "Connecting…" : "Connect server"}
          </button>
        </div>
      </form>
    </section>
  );
}
