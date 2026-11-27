export type ServerEventType =
  | "event.chunk"
  | "event.block"
  | "event.permission"
  | "event.checkpoint"
  | "event.status";

export interface AppliedServerEvent {
  readonly id: number;
  readonly sessionId: string;
  readonly type: ServerEventType;
  readonly text: string;
}

export interface RoamWSClientOptions {
  readonly sessionId: string;
  readonly onEvent: (event: AppliedServerEvent) => void;
}

export class RoamWSClient {
  private readonly sessionId: string;
  private readonly onEvent: (event: AppliedServerEvent) => void;

  constructor(options: RoamWSClientOptions) {
    this.sessionId = options.sessionId;
    this.onEvent = options.onEvent;
  }

  connect(): void {
    void this.sessionId;
    void this.onEvent;
  }
}
