import {
  useCallback,
  useId,
  useRef,
  type MouseEvent,
  type ReactElement,
  type RefObject,
} from "react";

const CONTROL_CLASS =
  "inline-flex min-h-11 min-w-11 items-center justify-center rounded border border-border bg-canvas px-4 py-2 text-sm font-medium text-fg motion-safe:active:scale-[0.97] focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-fg";

export interface DeleteSessionDialogApi {
  readonly open: () => void;
}

export interface DeleteSessionDialogProps {
  readonly apiRef: RefObject<DeleteSessionDialogApi | null>;
  readonly onConfirm: () => void;
}

export function DeleteSessionDialog({
  apiRef,
  onConfirm,
}: DeleteSessionDialogProps): ReactElement {
  const dialogRef = useRef<HTMLDialogElement>(null);
  const titleId = useId();

  const markAutofocus = useCallback((node: HTMLButtonElement | null): void => {
    if (node !== null) {
      node.autofocus = true;
    }
  }, []);

  function close(): void {
    const dialog = dialogRef.current;
    if (dialog !== null && dialog.open) {
      dialog.close();
    }
  }

  // Delete runs from the confirm button only. Escape and Cancel close with no request.
  apiRef.current = {
    open(): void {
      const dialog = dialogRef.current;
      if (dialog !== null && !dialog.open) {
        dialog.showModal();
      }
    },
  };

  function cancel(event: MouseEvent<HTMLButtonElement>): void {
    event.preventDefault();
    close();
  }

  function confirm(event: MouseEvent<HTMLButtonElement>): void {
    event.preventDefault();
    close();
    onConfirm();
  }

  return (
    <dialog
      ref={dialogRef}
      aria-labelledby={titleId}
      className="max-w-md border border-border bg-surface p-4 text-fg"
    >
      <h1 id={titleId} className="text-base font-semibold text-fg">
        This session will be removed. The project folder stays.
      </h1>
      <form method="dialog" className="mt-4 flex flex-wrap justify-end gap-2">
        <button
          type="submit"
          value="cancel"
          ref={markAutofocus}
          onClick={cancel}
          className={CONTROL_CLASS}
        >
          Cancel
        </button>
        <button
          type="submit"
          value="delete"
          onClick={confirm}
          className={CONTROL_CLASS}
        >
          Delete session
        </button>
      </form>
    </dialog>
  );
}
