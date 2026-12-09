import { useEffect, useMemo, useRef, useState, type ReactElement } from "react";
import { useVirtualizer } from "@tanstack/react-virtual";
import type { AppliedServerEvent, RoamWSClient } from "../realtime/wsClient";
import { MarkdownContent } from "./MarkdownContent";
import { RichBlockCard } from "./RichBlockCard";
import type { SessionStatus } from "./SessionList";
import { TerminalView } from "./TerminalView";
import { useKeyboardOverlap } from "./keyboardInset";
import "./SessionStream.css";

export { DiffDrawer } from "./DiffDrawer";
export type { DiffDrawerProps } from "./DiffDrawer";

export interface SessionStreamProps {
  readonly events: readonly AppliedServerEvent[];
  readonly className?: string;
  readonly sendFrame?: RoamWSClient["sendFrame"];
  readonly pty?: boolean;
  readonly status?: SessionStatus;
}

const ESTIMATED_ROW_PX = 48;
const QUIET_MS = 400;
const THINKING_BAND_PX = 48;

type SessionDisplayRow =
  | { readonly kind: "event"; readonly event: AppliedServerEvent }
  | {
      readonly kind: "assistant";
      readonly event: AppliedServerEvent;
      readonly text: string;
    };

function isAssistantChunk(event: AppliedServerEvent): boolean {
  return (
    event.type === "event.chunk" &&
    (event.stream === "assistant" || event.stream === "agent")
  );
}

function isTerminalChunk(event: AppliedServerEvent): boolean {
  return event.stream === "terminal";
}

function isThoughtChunk(event: AppliedServerEvent): boolean {
  return event.type === "event.chunk" && event.stream === "thought";
}

function isSettleChunk(event: AppliedServerEvent): boolean {
  return isAssistantChunk(event) || isTerminalChunk(event) || isThoughtChunk(event);
}

interface ResponseTurn {
  readonly inputId: number | null;
  readonly settleId: number | null;
}

function responseTurn(events: readonly AppliedServerEvent[]): ResponseTurn {
  let inputId: number | null = null;
  let settleId: number | null = null;
  for (const event of events) {
    if (event.type === "event.input") {
      inputId = event.id;
      settleId = null;
      continue;
    }
    if (inputId !== null && isSettleChunk(event)) {
      settleId = event.id;
    }
  }
  return { inputId, settleId };
}

function allowsMotion(): boolean {
  if (typeof window === "undefined" || typeof window.matchMedia !== "function") {
    return true;
  }
  return window.matchMedia("(prefers-reduced-motion: no-preference)").matches;
}

function sessionDisplayRows(
  events: readonly AppliedServerEvent[],
): readonly SessionDisplayRow[] {
  const rows: SessionDisplayRow[] = [];
  let assistantHead: AppliedServerEvent | null = null;
  let assistantText = "";

  const flushAssistant = (): void => {
    if (assistantHead === null) {
      return;
    }
    rows.push({
      kind: "assistant",
      event: assistantHead,
      text: assistantText,
    });
    assistantHead = null;
    assistantText = "";
  };

  for (const event of events) {
    if (isAssistantChunk(event)) {
      if (assistantHead === null) {
        assistantHead = event;
        assistantText = event.text;
      } else {
        assistantText += event.text;
      }
      continue;
    }
    if (isThoughtChunk(event)) {
      flushAssistant();
      continue;
    }
    flushAssistant();
    rows.push({ kind: "event", event });
  }
  flushAssistant();
  return rows;
}

function displayItemKey(
  rows: readonly SessionDisplayRow[],
  index: number,
): string | number {
  const row = rows[index];
  if (row === undefined) {
    return `missing-${index}`;
  }
  if (row.kind === "assistant") {
    return row.event.id;
  }
  return String(row.event.id);
}

function StreamRowBody({
  row,
  isTailStreaming,
}: {
  readonly row: SessionDisplayRow;
  readonly isTailStreaming: boolean;
}): ReactElement {
  switch (row.kind) {
    case "assistant":
      return <MarkdownContent text={row.text} streaming={isTailStreaming} />;
    case "event":
      return <StreamEventBody event={row.event} />;
    default: {
      const _exhaustive: never = row;
      return _exhaustive;
    }
  }
}

function ResponseMark(): ReactElement {
  const wordClass = allowsMotion()
    ? "response-pulse mt-1 block text-sm text-fg"
    : "mt-1 block text-sm text-fg";
  return (
    <div className="px-3 py-2">
      <progress
        aria-label="Responding"
        max={1}
        value={1}
        className="block h-px w-full appearance-none border-0 bg-transparent text-fg accent-fg [&::-moz-progress-bar]:bg-current [&::-webkit-progress-bar]:bg-transparent [&::-webkit-progress-value]:bg-current"
      />
      <span className={wordClass}>Responding</span>
    </div>
  );
}

function terminalChunks(events: readonly AppliedServerEvent[]): readonly string[] {
  const chunks: string[] = [];
  for (const event of events) {
    if (isTerminalChunk(event)) {
      chunks.push(event.text);
    }
  }
  return chunks;
}

function StreamEventBody({
  event,
}: {
  readonly event: AppliedServerEvent;
}): ReactElement {
  switch (event.type) {
    case "event.block":
      if (event.block !== undefined) {
        return <RichBlockCard block={event.block} />;
      }
      return <span>{event.text}</span>;
    case "event.input":
      return (
        <div
          role="group"
          aria-label="User prompt"
          className="ml-auto w-fit max-w-full rounded-2xl border border-border/80 bg-surface-subtle px-3.5 py-2.5 text-sm text-fg shadow-xs"
        >
          {event.text}
        </div>
      );
    case "event.error":
      return (
        <p
          role="alert"
          className="rounded-lg border border-danger-border bg-danger-bg px-3 py-2 text-sm text-danger"
        >
          {event.text}
        </p>
      );
    case "event.chunk":
    case "event.permission":
    case "event.checkpoint":
    case "event.status":
      return <span>{event.text}</span>;
    default: {
      const _exhaustive: never = event.type;
      return _exhaustive;
    }
  }
}

function StructuredSessionStream({
  events,
  className,
  responding,
  status,
}: {
  readonly events: readonly AppliedServerEvent[];
  readonly className: string;
  readonly responding: ReactElement | null;
  readonly status?: SessionStatus;
}): ReactElement {
  const parentRef = useRef<HTMLDivElement>(null);
  const overlap = useKeyboardOverlap();
  const rows = useMemo(() => sessionDisplayRows(events), [events]);
  const virtualizer = useVirtualizer({
    count: rows.length,
    getScrollElement: () => parentRef.current,
    estimateSize: () => ESTIMATED_ROW_PX,
    overscan: 4,
    anchorTo: "end",
    followOnAppend: true,
    paddingEnd: responding === null ? 0 : THINKING_BAND_PX,
    getItemKey: (index) => displayItemKey(rows, index),
  });
  const items = virtualizer.getVirtualItems();

  return (
    <div
      ref={parentRef}
      className={`${className} overflow-y-auto`}
      style={{ scrollPaddingBottom: overlap }}
    >
      <div
        className="relative w-full"
        style={{ height: `${virtualizer.getTotalSize()}px` }}
      >
        <ul aria-label="Session stream" className="m-0 list-none p-0">
          {items.map((item) => {
            const row = rows[item.index];
            if (row === undefined) {
              return null;
            }
            const isTailStreaming =
              status === "running" && item.index === rows.length - 1;
            return (
              <li
                key={row.event.id}
                data-index={item.index}
                ref={virtualizer.measureElement}
                className="absolute top-0 left-0 w-full px-3 py-2 text-sm text-fg"
                style={{ transform: `translateY(${item.start}px)` }}
              >
                <StreamRowBody row={row} isTailStreaming={isTailStreaming} />
              </li>
            );
          })}
        </ul>
        {responding === null ? null : (
          <div className="absolute inset-x-0 bottom-0">{responding}</div>
        )}
      </div>
    </div>
  );
}

export function SessionStream({
  events,
  className = "h-dvh",
  sendFrame,
  pty = false,
  status,
}: SessionStreamProps): ReactElement {
  const chunks = useMemo(() => terminalChunks(events), [events]);
  const turn = useMemo(() => responseTurn(events), [events]);
  const [quietSettleId, setQuietSettleId] = useState<number | null>(null);

  useEffect(() => {
    if (status !== "running" || turn.inputId === null || turn.settleId === null) {
      return;
    }
    const settleId = turn.settleId;
    const timer = window.setTimeout(() => {
      setQuietSettleId(settleId);
    }, QUIET_MS);
    return () => {
      window.clearTimeout(timer);
    };
  }, [status, turn.inputId, turn.settleId]);

  const showResponding =
    status === "running" &&
    turn.inputId !== null &&
    (turn.settleId === null || quietSettleId !== turn.settleId);
  const responding = showResponding ? <ResponseMark /> : null;

  if (pty || chunks.length > 0) {
    const terminal = <TerminalView chunks={chunks} sendFrame={sendFrame} />;
    if (responding === null) {
      return <div className={`${className} min-h-0`}>{terminal}</div>;
    }
    return (
      <div className={`${className} flex min-h-0 flex-col [&>:first-child]:h-auto! [&>:first-child]:min-h-0 [&>:first-child]:flex-1`}>
        {terminal}
        {responding}
      </div>
    );
  }
  return (
    <StructuredSessionStream
      events={events}
      className={className}
      responding={responding}
      status={status}
    />
  );
}
