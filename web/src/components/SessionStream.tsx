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

function eventKey(
  events: readonly AppliedServerEvent[],
  index: number,
): string {
  const event = events[index];
  if (event === undefined) {
    return `missing-${index}`;
  }
  return String(event.id);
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
  const virtualizer = useVirtualizer({
    count: events.length,
    getScrollElement: () => parentRef.current,
    estimateSize: () => ESTIMATED_ROW_PX,
    overscan: 4,
    anchorTo: "end",
    followOnAppend: true,
    getItemKey: (index) => eventKey(events, index),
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
            const event = events[item.index];
            if (event === undefined) {
              return null;
            }
            return (
              <li
                key={event.id}
                data-index={item.index}
                ref={virtualizer.measureElement}
                className="absolute top-0 left-0 w-full px-3 py-2 text-sm text-fg"
                style={{ transform: `translateY(${item.start}px)` }}
              >
                <StreamEventBody event={event} />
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
