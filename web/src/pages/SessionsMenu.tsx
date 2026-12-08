import {
  useCallback,
  useEffect,
  useId,
  useRef,
  useState,
  type MouseEvent,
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

const SECTIONS = [
  { id: "sessions", label: "Sessions" },
  { id: "projects", label: "Projects" },
  { id: "device", label: "Device" },
] as const;

export type SessionsMenuSection = (typeof SECTIONS)[number]["id"];

export interface SessionsMenuApi {
  readonly close: () => void;
}

export interface SessionsMenuProps {
  readonly children: (menu: SessionsMenuApi) => ReactNode;
  readonly closedTargets?: ReactNode;
  readonly onSelectSection?: (section: SessionsMenuSection) => void;
  readonly onExpandedChange?: (expanded: boolean) => void;
}

function pointerOutside(dialog: HTMLDialogElement, event: PointerEvent): boolean {
  const rect = dialog.getBoundingClientRect();
  return (
    event.clientX < rect.left ||
    event.clientX > rect.right ||
    event.clientY < rect.top ||
    event.clientY > rect.bottom
  );
}

export function SessionsMenu({
  children,
  closedTargets,
  onSelectSection,
  onExpandedChange,
}: SessionsMenuProps): ReactElement {
  const dialogRef = useRef<HTMLDialogElement>(null);
  const menuId = useId();
  const [expanded, setExpanded] = useState(false);
  const dismissRef = useRef<() => void>(() => {});

  function dismiss(): void {
    const dialog = dialogRef.current;
    if (dialog !== null && dialog.open) {
      dialog.close();
    }
    setExpanded(false);
    onExpandedChange?.(false);
  }
  dismissRef.current = dismiss;

  useEffect(() => {
    const dialog = dialogRef.current;
    if (dialog === null || "closedBy" in HTMLDialogElement.prototype) {
      return;
    }
    let pressedOutside = false;
    const onPointerDown = (event: PointerEvent): void => {
      pressedOutside = pointerOutside(dialog, event);
    };
    const onPointerUp = (event: PointerEvent): void => {
      if (pressedOutside && pointerOutside(dialog, event) && dialog.open) {
        dismissRef.current();
      }
    };
    dialog.addEventListener("pointerdown", onPointerDown);
    dialog.addEventListener("pointerup", onPointerUp);
    return () => {
      dialog.removeEventListener("pointerdown", onPointerDown);
      dialog.removeEventListener("pointerup", onPointerUp);
    };
  }, []);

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

  function onDialogClick(event: MouseEvent<HTMLDialogElement>): void {
    if (event.target !== event.currentTarget) {
      return;
    }
    dismiss();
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
        closedby="any"
        onClose={() => {
          setExpanded(false);
          onExpandedChange?.(false);
        }}
        onClick={onDialogClick}
      >
        <div className="flex flex-col gap-4 p-4">
          <div className="flex items-center justify-between gap-3">
            <h1 className="text-base font-semibold text-fg">Sessions</h1>
            <button
              type="button"
              ref={markAutofocus}
              onClick={dismiss}
              className={CONTROL_CLASS}
            >
              Close
            </button>
          </div>
          <div className="flex flex-col gap-2">
            {SECTIONS.map((section) => (
              <button
                key={section.id}
                type="button"
                onClick={() => {
                  chooseSection(section.id);
                }}
                className={DESTINATION_CLASS}
              >
                {section.label}
              </button>
            ))}
          </div>
          {children({ close: dismiss })}
        </div>
      </dialog>
    </>
  );
}
