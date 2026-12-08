import { useState, type ReactElement } from "react";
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

const SKIP_LINK_CLASS =
  "sr-only focus:not-sr-only focus:fixed focus:top-3 focus:left-3 focus:z-50 focus:rounded-lg focus:px-3 focus:py-2 focus:text-sm focus:font-medium focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-fg";

export function App(): ReactElement {
  const { session, section, selectSection, completePairing } = useAppSession();
  const [conversationOpen, setConversationOpen] = useState(false);
  const [sectionStamp, setSectionStamp] = useState(section);
  if (sectionStamp !== section) {
    setSectionStamp(section);
    setConversationOpen(false);
  }
  const showPrimaryNav = section !== "sessions" || !conversationOpen;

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

      {showPrimaryNav ? (
        <nav
          aria-label="Primary"
          className="fixed inset-x-0 bottom-0 z-20 flex items-center justify-around border-t border-border bg-surface px-2 pt-2 pb-[env(safe-area-inset-bottom)] md:top-0 md:bottom-auto md:justify-start md:gap-6 md:border-b md:border-t-0 md:px-6 md:py-2"
        >
          <p className="hidden font-[650] tracking-[-0.02em] text-fg md:mr-auto md:inline-flex md:min-h-11 md:items-center">
            Roam
          </p>
          {NAV_ITEMS.map((item) => {
            const isCurrent = section === item.id;
            return (
              <button
                key={item.id}
                type="button"
                aria-current={isCurrent ? "page" : undefined}
                onClick={() => selectSection(item.id)}
                className={`inline-flex min-h-11 min-w-11 shrink-0 items-center justify-center px-3 py-2 text-sm motion-safe:active:scale-[0.97] focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-fg ${
                  isCurrent
                    ? "font-[650] text-fg underline decoration-2 underline-offset-[0.28rem]"
                    : "text-fg-muted hover:text-fg hover:underline hover:decoration-2 hover:underline-offset-[0.28rem]"
                }`}
              >
                {item.label}
              </button>
            );
          })}
        </nav>
      ) : null}

      <main
        id="main-content"
        className={
          showPrimaryNav
            ? "mx-auto w-full max-w-3xl px-4 pt-6 pb-24 md:px-8 md:pt-24 md:pb-8"
            : "mx-auto w-full max-w-3xl px-4 pt-6 md:px-8 md:pb-8"
        }
      >
        <HomePage
          section={section}
          device={session.device}
          pairedAt={session.pairedAt}
          onConversationChange={setConversationOpen}
          onSelectSection={selectSection}
        />
      </main>
    </div>
  );
}
