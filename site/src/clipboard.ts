import type { ClipboardWriter, CopyFeedbackOptions, CopyOutcome } from './types/clipboard';

const DEFAULT_RESET_DELAY_MS = 2000;
const DEFAULT_COPIED_LABEL = 'Copied';
const DEFAULT_FAILED_LABEL = 'Failed';
const DEFAULT_LIVE_REGION_SELECTOR = '[aria-live]';

interface TextElement {
  textContent: string | null;
}

interface CopyButtonElement extends TextElement {
  getAttribute(name: string): string | null;
  setAttribute(name: string, value: string): void;
  removeAttribute(name: string): void;
  querySelector(selector: string): TextElement | null;
  addEventListener(type: string, listener: (event: { preventDefault(): void }) => void): void;
}

interface CopyDocument {
  querySelector(selector: string): TextElement | null;
  querySelectorAll(selector: string): Iterable<CopyButtonElement>;
}

async function copyText(
  clipboard: ClipboardWriter | undefined,
  command: string,
): Promise<CopyOutcome> {
  if (!clipboard || typeof clipboard.writeText !== 'function') {
    return 'failed';
  }
  try {
    await clipboard.writeText(command);
    return 'copied';
  } catch {
    return 'failed';
  }
}

function applyCopyOutcome(
  outcome: CopyOutcome,
  button: CopyButtonElement,
  labelTarget: TextElement,
  liveRegion: TextElement | null,
  copiedLabel: string,
  failedLabel: string,
): void {
  switch (outcome) {
    case 'copied':
      labelTarget.textContent = copiedLabel;
      button.setAttribute('data-copied', 'true');
      if (liveRegion) {
        liveRegion.textContent = 'Copied command to clipboard.';
      }
      return;
    case 'failed':
      labelTarget.textContent = failedLabel;
      button.removeAttribute('data-copied');
      if (liveRegion) {
        liveRegion.textContent = 'Could not copy command to clipboard.';
      }
      return;
    default: {
      const exhaustive: never = outcome;
      return exhaustive;
    }
  }
}

export function mountCopyButtons(
  doc: CopyDocument,
  clipboard: ClipboardWriter | undefined,
  options: CopyFeedbackOptions = {},
): void {
  const resetDelayMs = options.resetDelayMs ?? DEFAULT_RESET_DELAY_MS;
  const copiedLabel = options.copiedLabel ?? DEFAULT_COPIED_LABEL;
  const failedLabel = options.failedLabel ?? DEFAULT_FAILED_LABEL;
  const liveRegion = doc.querySelector(options.liveRegionSelector ?? DEFAULT_LIVE_REGION_SELECTOR);

  let activeLiveToken = 0;

  for (const button of doc.querySelectorAll('button[data-copy]')) {
    const command = button.getAttribute('data-copy');
    if (!command) continue;

    const labelTarget = button.querySelector('[data-copy-label]') ?? button;
    const initialLabel = (labelTarget.textContent ?? 'Copy').trim() || 'Copy';
    let resetTimerId: ReturnType<typeof setTimeout> | undefined;

    button.addEventListener('click', (event) => {
      event.preventDefault();
      if (resetTimerId !== undefined) {
        clearTimeout(resetTimerId);
      }

      const token = ++activeLiveToken;

      void copyText(clipboard, command).then((outcome) => {
        applyCopyOutcome(outcome, button, labelTarget, liveRegion, copiedLabel, failedLabel);
        resetTimerId = setTimeout(() => {
          labelTarget.textContent = initialLabel;
          button.removeAttribute('data-copied');
          if (liveRegion && activeLiveToken === token) {
            liveRegion.textContent = '';
          }
          resetTimerId = undefined;
        }, resetDelayMs);
      });
    });
  }
}
