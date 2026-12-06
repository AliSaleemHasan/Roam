import {
  useEffect,
  useId,
  useRef,
  useState,
  type KeyboardEvent,
  type ReactElement,
} from "react";
import type { FitAddon } from "@xterm/addon-fit";
import type { IDisposable, ITerminalOptions, ITheme, Terminal } from "@xterm/xterm";
import type { RoamWSClient } from "../realtime/wsClient";

export interface TerminalViewProps {
  readonly chunks: readonly string[];
  readonly sendFrame?: RoamWSClient["sendFrame"];
}

type InputSurface = "pending" | "xterm" | "plain";

interface Grid {
  readonly cols: number;
  readonly rows: number;
}

interface MountedTerminal {
  readonly terminal: Terminal;
  readonly fit: FitAddon;
}

const MIN_COLS = 2;
const MIN_ROWS = 1;
const MAX_DIMENSION = 500;
const FALLBACK_CELL_WIDTH_PX = 9;
const FALLBACK_CELL_HEIGHT_PX = 17;
const RESIZE_RETRY_MS = 100;

function clampDimension(value: number, min: number): number {
  return Math.min(MAX_DIMENSION, Math.max(min, value));
}

function readToken(style: CSSStyleDeclaration, name: string): string | null {
  const value = style.getPropertyValue(name).trim();
  return value.length > 0 ? value : null;
}

function prefersReducedMotion(): boolean {
  if (typeof window.matchMedia !== "function") {
    return false;
  }
  return window.matchMedia("(prefers-reduced-motion: reduce)").matches;
}

function terminalOptions(): ITerminalOptions {
  const style = getComputedStyle(document.documentElement);
  const foreground = readToken(style, "--color-fg");
  const background = readToken(style, "--color-surface");
  const cursor = readToken(style, "--color-accent");
  const fontFamily = readToken(style, "--font-mono");
  const theme: ITheme = {
    ...(foreground !== null ? { foreground } : {}),
    ...(background !== null ? { background } : {}),
    ...(cursor !== null ? { cursor } : {}),
  };
  const hasTheme =
    foreground !== null || background !== null || cursor !== null;
  return {
    cursorBlink: !prefersReducedMotion(),
    screenReaderMode: true,
    ...(fontFamily !== null ? { fontFamily } : {}),
    ...(hasTheme ? { theme } : {}),
  };
}

function measureGrid(host: HTMLElement): Grid | null {
  const width = host.clientWidth;
  const height = host.clientHeight;
  if (width <= 0 || height <= 0) {
    return null;
  }
  return {
    cols: clampDimension(Math.floor(width / FALLBACK_CELL_WIDTH_PX), MIN_COLS),
    rows: clampDimension(Math.floor(height / FALLBACK_CELL_HEIGHT_PX), MIN_ROWS),
  };
}

function gridFromFit(fit: FitAddon): Grid | null {
  const proposed = fit.proposeDimensions();
  if (proposed === undefined) {
    return null;
  }
  if (!Number.isInteger(proposed.cols) || !Number.isInteger(proposed.rows)) {
    return null;
  }
  if (
    proposed.cols < MIN_COLS ||
    proposed.rows < MIN_ROWS ||
    proposed.cols > MAX_DIMENSION ||
    proposed.rows > MAX_DIMENSION
  ) {
    return null;
  }
  return { cols: proposed.cols, rows: proposed.rows };
}

function sameSequence(left: readonly string[], right: readonly string[]): boolean {
  if (left.length !== right.length) {
    return false;
  }
  for (let index = 0; index < left.length; index += 1) {
    if (left[index] !== right[index]) {
      return false;
    }
  }
  return true;
}

function isAppend(previous: readonly string[], next: readonly string[]): boolean {
  if (next.length < previous.length) {
    return false;
  }
  for (let index = 0; index < previous.length; index += 1) {
    if (previous[index] !== next[index]) {
      return false;
    }
  }
  return true;
}

function syncChunks(
  terminal: Terminal,
  chunks: readonly string[],
  written: readonly string[],
): readonly string[] {
  if (sameSequence(written, chunks)) {
    return written;
  }
  const appending = isAppend(written, chunks);
  if (!appending) {
    terminal.reset();
  }
  const start = appending ? written.length : 0;
  for (let index = start; index < chunks.length; index += 1) {
    const chunk = chunks[index];
    if (chunk === undefined) {
      continue;
    }
    terminal.write(chunk);
  }
  return chunks.slice();
}

function inputData(event: KeyboardEvent<HTMLTextAreaElement>): string | null {
  if (event.altKey || event.ctrlKey || event.metaKey) {
    return null;
  }
  switch (event.key) {
    case "Enter":
      return "\r";
    case "Backspace":
      return "\x7f";
    case "Tab":
      return "\t";
    case "Escape":
      return "\x1b";
    case "ArrowUp":
      return "\x1b[A";
    case "ArrowDown":
      return "\x1b[B";
    case "ArrowRight":
      return "\x1b[C";
    case "ArrowLeft":
      return "\x1b[D";
    default:
      return event.key.length === 1 ? event.key : null;
  }
}

async function openTerminal(
  host: HTMLElement,
  isCancelled: () => boolean,
): Promise<MountedTerminal | null> {
  let terminalModule: typeof import("@xterm/xterm");
  let fitModule: typeof import("@xterm/addon-fit");
  try {
    [terminalModule, fitModule] = await Promise.all([
      import("@xterm/xterm"),
      import("@xterm/addon-fit"),
    ]);
    await import("@xterm/xterm/css/xterm.css");
  } catch {
    return null;
  }
  if (isCancelled()) {
    return null;
  }
  let terminal: Terminal;
  try {
    terminal = new terminalModule.Terminal(terminalOptions());
  } catch {
    return null;
  }
  const fit = new fitModule.FitAddon();
  try {
    terminal.loadAddon(fit);
    terminal.open(host);
  } catch {
    terminal.dispose();
    host.replaceChildren();
    return null;
  }
  return { terminal, fit };
}

export function TerminalView({
  chunks,
  sendFrame,
}: TerminalViewProps): ReactElement {
  const inputId = useId();
  const hostRef = useRef<HTMLDivElement>(null);
  const terminalRef = useRef<Terminal | null>(null);
  const writtenRef = useRef<readonly string[]>([]);
  const chunksRef = useRef(chunks);
  const sendFrameRef = useRef(sendFrame);
  chunksRef.current = chunks;
  sendFrameRef.current = sendFrame;
  const [inputSurface, setInputSurface] = useState<InputSurface>("pending");

  useEffect(() => {
    const host = hostRef.current;
    if (host === null) {
      return;
    }

    let cancelled = false;
    let terminal: Terminal | null = null;
    let fit: FitAddon | null = null;
    let resizeObserver: ResizeObserver | null = null;
    let dataSubscription: IDisposable | null = null;
    const lastGrid: { current: Grid | null } = { current: null };
    let resizeTimer: number | null = null;
    let resizeSent = false;

    const clearResizeTimer = (): void => {
      if (resizeTimer !== null) {
        window.clearTimeout(resizeTimer);
        resizeTimer = null;
      }
    };

    const deliverResize = (grid: Grid): void => {
      const send = sendFrameRef.current;
      if (send === undefined || resizeTimer !== null) {
        return;
      }
      const delivered = send({
        type: "terminal.resize",
        cols: grid.cols,
        rows: grid.rows,
      });
      if (delivered) {
        resizeSent = true;
        return;
      }
      resizeSent = false;
      resizeTimer = window.setTimeout(() => {
        resizeTimer = null;
        if (cancelled) {
          return;
        }
        const latest = lastGrid.current;
        if (latest === null) {
          return;
        }
        deliverResize(latest);
      }, RESIZE_RETRY_MS);
    };

    const reportSize = (): void => {
      const grid =
        fit === null ? measureGrid(host) : (gridFromFit(fit) ?? measureGrid(host));
      if (grid === null) {
        return;
      }
      const previous = lastGrid.current;
      const changed =
        previous === null ||
        previous.cols !== grid.cols ||
        previous.rows !== grid.rows;
      if (!changed && resizeSent) {
        return;
      }
      if (changed) {
        if (terminal !== null && fit !== null && gridFromFit(fit) !== null) {
          fit.fit();
        } else if (
          terminal !== null &&
          (terminal.cols !== grid.cols || terminal.rows !== grid.rows)
        ) {
          terminal.resize(grid.cols, grid.rows);
        }
        lastGrid.current = grid;
        resizeSent = false;
      }
      deliverResize(grid);
    };

    const onWindowResize = (): void => {
      reportSize();
    };

    void openTerminal(host, () => cancelled).then((mounted) => {
      if (cancelled) {
        mounted?.terminal.dispose();
        return;
      }
      terminal = mounted?.terminal ?? null;
      fit = mounted?.fit ?? null;
      terminalRef.current = terminal;
      setInputSurface(terminal === null ? "plain" : "xterm");
      if (terminal !== null) {
        dataSubscription = terminal.onData((data) => {
          sendFrameRef.current?.({ type: "terminal.input", data });
        });
        writtenRef.current = syncChunks(terminal, chunksRef.current, []);
      }
      reportSize();
      if (typeof ResizeObserver !== "undefined") {
        resizeObserver = new ResizeObserver(() => {
          reportSize();
        });
        resizeObserver.observe(host);
      }
      window.addEventListener("resize", onWindowResize);
    });

    return () => {
      cancelled = true;
      clearResizeTimer();
      resizeObserver?.disconnect();
      window.removeEventListener("resize", onWindowResize);
      dataSubscription?.dispose();
      terminal?.dispose();
      terminalRef.current = null;
      writtenRef.current = [];
    };
  }, []);

  useEffect(() => {
    const terminal = terminalRef.current;
    if (terminal === null) {
      return;
    }
    writtenRef.current = syncChunks(terminal, chunks, writtenRef.current);
  }, [chunks]);

  function onPlainKeyDown(event: KeyboardEvent<HTMLTextAreaElement>): void {
    const data = inputData(event);
    if (data === null || sendFrame === undefined) {
      return;
    }
    event.preventDefault();
    sendFrame({ type: "terminal.input", data });
  }

  return (
    <section
      aria-label="Terminal"
      className="relative h-full min-h-0 w-full overflow-hidden bg-surface font-mono text-fg focus-within:outline-2 focus-within:outline-offset-2 focus-within:outline-accent"
    >
      <pre
        aria-hidden={inputSurface === "xterm"}
        className={
          inputSurface === "xterm"
            ? "sr-only"
            : "m-0 max-h-full overflow-auto p-2 text-sm whitespace-pre-wrap text-fg"
        }
      >
        {chunks.join("")}
      </pre>
      <div ref={hostRef} className="h-full min-h-0 w-full" />
      {inputSurface === "plain" ? (
        <>
          <label htmlFor={inputId} className="sr-only">
            Terminal input
          </label>
          <textarea
            id={inputId}
            autoCapitalize="off"
            autoComplete="off"
            autoCorrect="off"
            spellCheck={false}
            onKeyDown={onPlainKeyDown}
            className="absolute inset-0 min-h-11 w-full resize-none bg-transparent p-2 font-mono text-sm text-transparent caret-fg focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-accent"
          />
        </>
      ) : null}
    </section>
  );
}
