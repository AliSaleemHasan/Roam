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
  readonly pendingSend?: boolean;
}

const ESTIMATED_ROW_PX = 48;
const QUIET_MS = 400;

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

interface ResponseTurn {
  readonly inputId: number | null;
  readonly settleId: number | null;
  readonly thoughtActive: boolean;
  readonly errored: boolean;
}

function responseTurn(events: readonly AppliedServerEvent[]): ResponseTurn {
  let inputId: number | null = null;
  let settleId: number | null = null;
  let thoughtActive = false;
  let errored = false;
  for (const event of events) {
    switch (event.type) {
      case "event.input":
        inputId = event.id;
        settleId = null;
        thoughtActive = false;
        errored = false;
        break;
      case "event.error":
        errored = true;
        thoughtActive = false;
        break;
      case "event.chunk":
        if (inputId === null) {
          break;
        }
        if (isThoughtChunk(event)) {
          thoughtActive = true;
          break;
        }
        if (isAssistantChunk(event) || isTerminalChunk(event)) {
          settleId = event.id;
          thoughtActive = false;
        }
        break;
      case "event.block":
      case "event.permission":
      case "event.checkpoint":
      case "event.status":
        break;
      default: {
        const _exhaustive: never = event.type;
        return _exhaustive;
      }
    }
  }
  return { inputId, settleId, thoughtActive, errored };
}

const ACTIVITY_LABEL = {
  working: "Working…",
  thinking: "Thinking…",
  responding: "Responding",
} as const;

type ActivityKind = keyof typeof ACTIVITY_LABEL;

const ACTIVITY_TONE: Record<
  ActivityKind,
  { readonly text: string; readonly dot: string; readonly accent: string }
> = {
  working: {
    text: "text-status-working",
    dot: "bg-status-working",
    accent: "accent-status-working",
  },
  thinking: {
    text: "text-status-thinking",
    dot: "bg-status-thinking",
    accent: "accent-status-thinking",
  },
  responding: {
    text: "text-status-working",
    dot: "bg-status-working",
    accent: "accent-status-working",
  },
};

function visibleActivity(
  pendingSend: boolean,
  status: SessionStatus | undefined,
  turn: ResponseTurn,
  quietSettleId: number | null,
): ActivityKind | null {
  if (turn.errored) {
    return null;
  }
  const running = status === "running";
  if (running && turn.thoughtActive) {
    return "thinking";
  }
  const turnOpen =
    running &&
    turn.inputId !== null &&
    (turn.settleId === null || quietSettleId !== turn.settleId);
  if (turnOpen) {
    return "responding";
  }
  if (pendingSend) {
    return "working";
  }
  return null;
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
  const tone = ACTIVITY_TONE.responding;
  const wordClass = allowsMotion()
    ? `response-pulse mt-1 block text-sm ${tone.text}`
    : `mt-1 block text-sm ${tone.text}`;
  return (
    <div
      role="status"
      aria-live="polite"
      aria-label={ACTIVITY_LABEL.responding}
      className="px-3 py-2"
    >
      <span
        aria-hidden="true"
        className={`response-pulse mb-1 inline-block h-2 w-2 rounded-full ${tone.dot}`}
      />
      <progress
        aria-label="Responding"
        max={1}
        value={1}
        className={`block h-px w-full appearance-none border-0 bg-transparent ${tone.text} ${tone.accent} [&::-moz-progress-bar]:bg-current [&::-webkit-progress-bar]:bg-transparent [&::-webkit-progress-value]:bg-current`}
      />
      <span className={wordClass}>Responding</span>
    </div>
  );
}

function PresenceMark({
  kind,
}: {
  readonly kind: Exclude<ActivityKind, "responding">;
}): ReactElement {
  const tone = ACTIVITY_TONE[kind];
  return (
    <div
      role="status"
      aria-live="polite"
      aria-label={ACTIVITY_LABEL[kind]}
      className={`flex items-center gap-2 px-3 py-2 text-sm ${tone.text}`}
    >
      <span
        aria-hidden="true"
        className={`response-pulse inline-block h-2 w-2 shrink-0 rounded-full ${tone.dot}`}
      />
      {ACTIVITY_LABEL[kind]}
    </div>
  );
}

function ActivityMark({ kind }: { readonly kind: ActivityKind }): ReactElement {
  if (kind === "responding") {
    return <ResponseMark />;
  }
  return <PresenceMark kind={kind} />;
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
  activity,
  status,
}: {
  readonly events: readonly AppliedServerEvent[];
  readonly className: string;
  readonly activity: ReactElement | null;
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
    getItemKey: (index) => displayItemKey(rows, index),
  });
  const items = virtualizer.getVirtualItems();

  return (
    <div className={`${className} flex min-h-0 flex-col`}>
      <div
        ref={parentRef}
        className="min-h-0 flex-1 overflow-y-auto"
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
        </div>
      </div>
      {activity}
    </div>
  );
}

export function SessionStream({
  events,
  className = "h-dvh",
  sendFrame,
  pty = false,
  status,
  pendingSend = false,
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

  const kind = visibleActivity(pendingSend, status, turn, quietSettleId);
  const activity = kind === null ? null : <ActivityMark kind={kind} />;

  if (pty || chunks.length > 0) {
    const terminal = <TerminalView chunks={chunks} sendFrame={sendFrame} />;
    if (activity === null) {
      return <div className={`${className} min-h-0`}>{terminal}</div>;
    }
    return (
      <div className={`${className} flex min-h-0 flex-col [&>:first-child]:h-auto! [&>:first-child]:min-h-0 [&>:first-child]:flex-1`}>
        {terminal}
        {activity}
      </div>
    );
  }
  return (
    <StructuredSessionStream
      events={events}
      className={className}
      activity={activity}
      status={status}
    />
  );
}
