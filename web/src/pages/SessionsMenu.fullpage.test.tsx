import { readFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";
import { cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { afterEach, beforeEach, expect, it } from "vitest";
import { SessionsMenu } from "./SessionsMenu";

const menuStylesheet = join(
  dirname(fileURLToPath(import.meta.url)),
  "sessions-menu.css",
);

// jsdom has no HTMLDialogElement.showModal. Opening the menu calls it.
function installModalDialog(): () => void {
  const proto = HTMLDialogElement.prototype;
  const previousShowModal = proto.showModal;
  const previousClose = proto.close;

  proto.showModal = function showModal(this: HTMLDialogElement): void {
    this.open = true;
  };

  proto.close = function close(this: HTMLDialogElement): void {
    this.open = false;
    this.dispatchEvent(new Event("close"));
  };

  return () => {
    if (typeof previousShowModal === "function") {
      proto.showModal = previousShowModal;
    } else {
      Reflect.deleteProperty(proto, "showModal");
    }
    if (typeof previousClose === "function") {
      proto.close = previousClose;
    } else {
      Reflect.deleteProperty(proto, "close");
    }
  };
}

let restoreModalDialog: (() => void) | null = null;

beforeEach(() => {
  restoreModalDialog = installModalDialog();
});

afterEach(() => {
  cleanup();
  restoreModalDialog?.();
  restoreModalDialog = null;
});

it("sizes the Sessions dialog stylesheet to the viewport", () => {
  const css = readFileSync(menuStylesheet, "utf8");

  expect({
    width: css.includes("width: 100dvw"),
    height: css.includes("height: 100dvh"),
    drawerWidth: css.includes("min(20rem"),
    borderRight: css.includes("border-right"),
  }).toEqual({
    width: true,
    height: true,
    drawerWidth: false,
    borderRight: false,
  });
});

it("shows Welcome and the three keys, stays open on the surface, and closes from Close", () => {
  render(<SessionsMenu>{() => null}</SessionsMenu>);

  fireEvent.click(screen.getByRole("button", { name: "Menu" }));
  const found = screen.getByRole("dialog", { name: "Sessions" });
  if (!(found instanceof HTMLDialogElement)) {
    throw new Error("Sessions is not a dialog element");
  }
  const dialog: HTMLDialogElement = found;

  expect({
    label: dialog.getAttribute("aria-label"),
    heading: within(dialog).getByRole("heading", { level: 1 }).textContent,
    buttons: within(dialog)
      .getAllByRole("button")
      .map((button) => (button.textContent ?? "").replace(/\s+/g, " ").trim()),
  }).toEqual({
    label: "Sessions",
    heading: "Welcome",
    buttons: ["Close", "Create or update session", "Create project", "Device"],
  });

  fireEvent.click(dialog);
  expect({
    open: dialog.open,
    stillTheSessionsDialog:
      screen.queryByRole("dialog", { name: "Sessions" }) === dialog,
  }).toEqual({
    open: true,
    stillTheSessionsDialog: true,
  });

  fireEvent.click(screen.getByRole("button", { name: "Close" }));
  expect({
    open: dialog.open,
    sessionsDialog: screen.queryByRole("dialog", { name: "Sessions" }),
  }).toEqual({
    open: false,
    sessionsDialog: null,
  });
});
