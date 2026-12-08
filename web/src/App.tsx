import type { ReactElement } from "react";
import { HomePage } from "./pages/HomePage";
import { PairPage } from "./pages/PairPage";
import { useAppSession } from "./useAppSession";

const SKIP_LINK_CLASS =
  "sr-only focus:not-sr-only focus:fixed focus:top-3 focus:left-3 focus:z-50 focus:rounded-lg focus:px-3 focus:py-2 focus:text-sm focus:font-medium focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-fg";

export function App(): ReactElement {
  const { session, section, selectSection, completePairing } = useAppSession();

  if (session.kind === "pair") {
    return (
      <div className="min-h-dvh bg-canvas text-fg">
        <a href="#main-content" className={SKIP_LINK_CLASS}>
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
    <div className="min-h-dvh bg-canvas text-fg">
      <a href="#main-content" className={SKIP_LINK_CLASS}>
        Skip to main content
      </a>

      <main
        id="main-content"
        className="mx-auto w-full max-w-3xl px-4 pt-6 md:px-8"
      >
        <HomePage
          section={section}
          device={session.device}
          pairedAt={session.pairedAt}
          onSelectSection={selectSection}
        />
      </main>
    </div>
  );
}
