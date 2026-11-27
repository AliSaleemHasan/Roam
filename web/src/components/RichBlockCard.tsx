import type { ReactElement } from "react";

export type BlockKind = "markdown" | "code_blob" | "diff_hunk" | "terminal";

/** Wire shape of internal/agent.Block JSON (`kind`, `title`, `language`, `content`). */
export interface RichBlock {
  readonly kind: BlockKind;
  readonly title?: string;
  readonly language?: string;
  readonly content: string;
}

export interface RichBlockCardProps {
  readonly block: RichBlock;
}

export function RichBlockCard({ block }: RichBlockCardProps): ReactElement {
  const label = block.title ?? block.kind;
  return <article aria-label={label}>{block.content}</article>;
}
