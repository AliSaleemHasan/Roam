import type { ReactElement } from "react";
import { HomePage, type ShellSection } from "./pages/HomePage";
import { PairPage } from "./pages/PairPage";
import { useAppSession } from "./useAppSession";

const NAV_ITEMS: readonly {
  readonly id: ShellSection;
  readonly label: string;
}[] = [
  { id: "sessions", label: "Sessions" },
  { id: "projects", label: "Projects" },
  { id: "device", label: "Device" },
];

export function App(): ReactElement {
  const { session, section, selectSection, completePairing } = useAppSession();

  if (session.kind === "pair") {
    return (
      <div className="min-h-dvh bg-canvas text-fg">
        <a
          href="#main-content"
          className="sr-only focus:not-sr-only focus:fixed focus:top-3 focus:left-3 focus:z-50 focus:rounded-lg focus:bg-accent focus:px-3 focus:py-2 focus:text-sm focus:font-medium focus:text-accent-fg"
        >
          Skip to main content
        </a>
        <main id="main-content">
          <PairPage onPaired={completePairing} />
        </main>
      </div>
    );
  }

  if (session.kind === "checking") {
    return (
      <div className="flex min-h-dvh items-center justify-center bg-canvas px-4 text-fg">
        <div
          role="status"
          aria-live="polite"
          className="flex items-center gap-3 text-sm text-fg-muted"
        >
          <span
            aria-hidden="true"
            className="h-5 w-5 animate-spin rounded-full border-2 border-border border-t-accent motion-reduce:animate-none"
          />
          <span>Checking session…</span>
        </div>
      </div>
    );
  }

  return (
    <div className="min-h-dvh bg-canvas text-fg md:grid md:grid-cols-[14rem_1fr]">
      <a
        href="#main-content"
        className="sr-only focus:not-sr-only focus:fixed focus:top-3 focus:left-3 focus:z-50 focus:rounded-lg focus:bg-accent focus:px-3 focus:py-2 focus:text-sm focus:font-medium focus:text-accent-fg"
      >
        Skip to main content
      </a>

      <nav
        aria-label="Primary"
        className="fixed inset-x-0 bottom-0 z-20 flex items-center justify-around border-t border-border bg-surface px-2 py-2 md:static md:flex-col md:items-stretch md:justify-start md:gap-1 md:border-t-0 md:border-r md:p-4"
      >
        <div className="hidden px-3 pb-4 md:block">
          <p className="text-xs font-semibold tracking-wide uppercase text-accent">
            Roam
          </p>
        </div>
        {NAV_ITEMS.map((item) => {
          const isCurrent = section === item.id;
          return (
            <button
              key={item.id}
              type="button"
              aria-current={isCurrent ? "page" : undefined}
              onClick={() => selectSection(item.id)}
              className={`inline-flex min-h-11 min-w-11 items-center justify-center rounded-xl px-3 py-2 text-sm font-medium transition-colors focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-accent md:justify-start ${
                isCurrent
                  ? "bg-surface-subtle text-accent"
                  : "text-fg-muted hover:bg-surface-subtle hover:text-fg"
              }`}
            >
              {item.label}
            </button>
          );
        })}
      </nav>

      <main
        id="main-content"
        className="mx-auto w-full max-w-3xl px-4 pt-6 pb-24 md:px-8 md:py-8"
      >
        <HomePage
          section={section}
          device={session.device}
          pairedAt={session.pairedAt}
        />
      </main>
    </div>
  );
}
