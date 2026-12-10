import {
  useCallback,
  useId,
  useRef,
  useState,
  type ReactElement,
  type ReactNode,
} from "react";
import "./sessions-menu.css";

const CONTROL_CLASS =
  "inline-flex min-h-11 min-w-11 items-center justify-center rounded border border-border bg-canvas px-4 py-2 text-sm font-medium text-fg motion-safe:active:scale-[0.97] focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-fg";

const MENU_TRIGGER_CLASS =
  "sessions-menu-trigger inline-flex min-h-11 min-w-11 shrink-0 items-center justify-center rounded text-fg motion-safe:active:scale-[0.97] hover:bg-surface focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-fg";

const DESTINATION_CLASS =
  "inline-flex min-h-11 w-full items-center justify-start rounded border border-border bg-canvas px-4 py-2 text-left text-sm font-medium text-fg motion-safe:active:scale-[0.97] hover:underline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-fg";

export type SessionsMenuSection = "sessions" | "projects" | "device";

export interface SessionsMenuApi {
  readonly close: () => void;
}

export interface SessionsMenuProps {
  readonly children: (menu: SessionsMenuApi) => ReactNode;
  readonly closedTargets?: ReactNode;
  readonly onSelectSection?: (section: SessionsMenuSection) => void;
  readonly onExpandedChange?: (expanded: boolean) => void;
  readonly onCreateSession?: () => void;
}

export function SessionsMenu({
  children,
  closedTargets,
  onSelectSection,
  onExpandedChange,
  onCreateSession,
}: SessionsMenuProps): ReactElement {
  const dialogRef = useRef<HTMLDialogElement>(null);
  const menuId = useId();
  const [expanded, setExpanded] = useState(false);

  function dismiss(): void {
    const dialog = dialogRef.current;
    if (dialog !== null && dialog.open) {
      dialog.close();
    }
    setExpanded(false);
    onExpandedChange?.(false);
  }

  function openMenu(): void {
    const dialog = dialogRef.current;
    if (dialog === null) {
      return;
    }
    if (!dialog.open) {
      dialog.showModal();
    }
    setExpanded(true);
    onExpandedChange?.(true);
  }

  function chooseSection(section: SessionsMenuSection): void {
    dismiss();
    onSelectSection?.(section);
  }

  const markAutofocus = useCallback((node: HTMLButtonElement | null): void => {
    if (node !== null) {
      node.autofocus = true;
    }
  }, []);

  return (
    <>
      <button
        type="button"
        aria-label="Menu"
        aria-expanded={expanded}
        aria-controls={menuId}
        onClick={openMenu}
        className={MENU_TRIGGER_CLASS}
      >
        <svg
          aria-hidden="true"
          viewBox="0 0 24 24"
          width="20"
          height="20"
          className="h-5 w-5"
          fill="none"
          stroke="currentColor"
          strokeWidth="2"
          strokeLinecap="round"
        >
          <path d="M4 7h16" />
          <path d="M4 12h16" />
          <path d="M4 17h16" />
        </svg>
      </button>
      {expanded ? null : closedTargets}
      <dialog
        key="sessions-dialog"
        id={menuId}
        ref={dialogRef}
        aria-label="Sessions"
        className="sessions-menu"
        closedby="closerequest"
        onClose={() => {
          setExpanded(false);
          onExpandedChange?.(false);
        }}
      >
        <div className="sessions-menu-column">
          <div className="sessions-menu-header">
            <h1 className="text-base font-semibold text-fg">Welcome</h1>
            <button
              type="button"
              ref={markAutofocus}
              onClick={dismiss}
              className={CONTROL_CLASS}
            >
              Close
            </button>
          </div>
          <div className="sessions-menu-scroll">
            {children({ close: dismiss })}
          </div>
          <div className="sessions-menu-footer">
            <button
              type="button"
              onClick={() => {
                if (onCreateSession === undefined) {
                  return;
                }
                dismiss();
                onCreateSession();
              }}
              className={DESTINATION_CLASS}
            >
              Create or update session
            </button>
            <button
              type="button"
              onClick={() => {
                chooseSection("projects");
              }}
              className={DESTINATION_CLASS}
            >
              Create project
            </button>
            <button
              type="button"
              onClick={() => {
                chooseSection("device");
              }}
              className={DESTINATION_CLASS}
            >
              Device
            </button>
          </div>
        </div>
      </dialog>
    </>
  );
}
