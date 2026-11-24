export interface ClipboardWriter {
  writeText(value: string): Promise<void>;
}

export interface CopyFeedbackOptions {
  readonly resetDelayMs?: number;
  readonly copiedLabel?: string;
  readonly failedLabel?: string;
  readonly liveRegionSelector?: string;
}

export type CopyOutcome = 'copied' | 'failed';
