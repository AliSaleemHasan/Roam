import { useRef, type ReactElement } from "react";
import { useVirtualizer } from "@tanstack/react-virtual";
import type { AppliedServerEvent, RoamWSClient } from "../realtime/wsClient";

export { DiffDrawer } from "./DiffDrawer";
export type { DiffDrawerProps } from "./DiffDrawer";

export interface SessionStreamProps {
  readonly events: readonly AppliedServerEvent[];
  readonly className?: string;
  readonly sendFrame?: RoamWSClient["sendFrame"];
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

export function SessionStream({
  events,
  className = "h-dvh",
}: SessionStreamProps): ReactElement {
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
                {event.text}
              </li>
            );
          })}
        </ul>
      </div>
    </div>
  );
}
