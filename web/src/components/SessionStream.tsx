import { useMemo, useRef, type ReactElement } from "react";
import { useVirtualizer } from "@tanstack/react-virtual";
import type { AppliedServerEvent, RoamWSClient } from "../realtime/wsClient";
import { RichBlockCard } from "./RichBlockCard";
import { TerminalView } from "./TerminalView";

export { DiffDrawer } from "./DiffDrawer";
export type { DiffDrawerProps } from "./DiffDrawer";

export interface SessionStreamProps {
  readonly events: readonly AppliedServerEvent[];
  readonly className?: string;
  readonly sendFrame?: RoamWSClient["sendFrame"];
  readonly pty?: boolean;
}

const ESTIMATED_ROW_PX = 48;

type SessionDisplayRow =
  | { readonly kind: "event"; readonly event: AppliedServerEvent }
  | {
      readonly kind: "assistant";
      readonly event: AppliedServerEvent;
      readonly text: string;
    };

function isAssistantChunk(event: AppliedServerEvent): boolean {
  return event.type === "event.chunk" && event.stream === "assistant";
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

function displayEvent(row: SessionDisplayRow): AppliedServerEvent {
  switch (row.kind) {
    case "assistant":
      return { ...row.event, text: row.text };
    case "event":
      return row.event;
    default: {
      const _exhaustive: never = row;
      return _exhaustive;
    }
  }
}

function terminalChunks(events: readonly AppliedServerEvent[]): readonly string[] {
  const chunks: string[] = [];
  for (const event of events) {
    if (event.stream === "terminal") {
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
          className="ml-auto w-fit max-w-full rounded-xl border border-border bg-surface-subtle px-3 py-2 text-sm text-fg"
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
}: {
  readonly events: readonly AppliedServerEvent[];
  readonly className: string;
}): ReactElement {
  const parentRef = useRef<HTMLDivElement>(null);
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
    <div ref={parentRef} className={`${className} overflow-y-auto`}>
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
            return (
              <li
                key={row.event.id}
                data-index={item.index}
                ref={virtualizer.measureElement}
                className="absolute top-0 left-0 w-full px-3 py-2 text-sm text-fg"
                style={{ transform: `translateY(${item.start}px)` }}
              >
                <StreamEventBody event={displayEvent(row)} />
              </li>
            );
          })}
        </ul>
      </div>
    </div>
  );
}

export function SessionStream({
  events,
  className = "h-dvh",
  sendFrame,
  pty = false,
}: SessionStreamProps): ReactElement {
  const chunks = useMemo(() => terminalChunks(events), [events]);
  if (pty || chunks.length > 0) {
    return (
      <div className={`${className} min-h-0`}>
        <TerminalView chunks={chunks} sendFrame={sendFrame} />
      </div>
    );
  }
  return <StructuredSessionStream events={events} className={className} />;
}
