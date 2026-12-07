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

export interface SessionsMenuApi {
  readonly close: () => void;
}

export interface SessionsMenuProps {
  readonly children: (menu: SessionsMenuApi) => ReactNode;
  readonly closedTargets?: ReactNode;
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
  }

  function onDialogClick(event: MouseEvent<HTMLDialogElement>): void {
    if (event.target !== event.currentTarget) {
      return;
    }
    dismiss();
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
        aria-expanded={expanded}
        aria-controls={menuId}
        onClick={openMenu}
        className={CONTROL_CLASS}
      >
        Sessions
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
          {children({ close: dismiss })}
        </div>
      </dialog>
    </>
  );
}
