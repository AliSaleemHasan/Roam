import type { ReactElement } from "react";
import type { AppliedServerEvent } from "../realtime/wsClient";

export interface SessionStreamProps {
  readonly events: readonly AppliedServerEvent[];
}

export function SessionStream({ events }: SessionStreamProps): ReactElement {
  return (
    <ul aria-label="Session stream">
      {events.map((event) => (
        <li key={event.id}>{event.text}</li>
      ))}
    </ul>
  );
}

export interface DiffDrawerProps {
  readonly projectId: string;
}

export function DiffDrawer({ projectId }: DiffDrawerProps): ReactElement {
  return <p>Diff drawer is not implemented for {projectId}.</p>;
}
