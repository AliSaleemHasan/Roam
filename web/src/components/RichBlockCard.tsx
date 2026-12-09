import { useEffect, useState, type ReactElement } from "react";
import { useHighlightedCode } from "./CodeBlock";
import { MarkdownContent } from "./MarkdownContent";

export type BlockKind = "markdown" | "code_blob" | "diff_hunk" | "terminal";

export interface RichBlock {
  readonly kind: BlockKind;
  readonly title?: string;
  readonly language?: string;
  readonly content: string;
}

export interface RichBlockCardProps {
  readonly block: RichBlock;
}

const PREVIEW_LINE_LIMIT = 16;
const COPY_FEEDBACK_MS = 2000;

type CopyStatus = "idle" | "copied" | "failed";

interface ContentPreview {
  readonly text: string;
  readonly truncated: boolean;
}

function previewContent(content: string): ContentPreview {
  const lines = content.split("\n");
  if (lines.length <= PREVIEW_LINE_LIMIT) {
    return { text: content, truncated: false };
  }
  return {
    text: lines.slice(0, PREVIEW_LINE_LIMIT).join("\n"),
    truncated: true,
  };
}

function copyStatusLabel(status: CopyStatus): string {
  switch (status) {
    case "idle":
      return "Copy";
    case "copied":
      return "Copied";
    case "failed":
      return "Copy failed";
    default: {
      const _exhaustive: never = status;
      return _exhaustive;
    }
  }
}

function CopyButton({ content }: { readonly content: string }): ReactElement {
  const [status, setStatus] = useState<CopyStatus>("idle");

  useEffect(() => {
    if (status === "idle") {
      return;
    }
    const timeoutId = window.setTimeout(() => {
      setStatus("idle");
    }, COPY_FEEDBACK_MS);
    return () => {
      window.clearTimeout(timeoutId);
    };
  }, [status]);

  async function copyContent(): Promise<void> {
    const clipboard = navigator.clipboard;
    if (typeof clipboard?.writeText !== "function") {
      setStatus("failed");
      return;
    }
    try {
      await clipboard.writeText(content);
      setStatus("copied");
    } catch {
      setStatus("failed");
    }
  }

  return (
    <button
      type="button"
      onClick={() => {
        void copyContent();
      }}
      className="inline-flex min-h-11 min-w-11 shrink-0 items-center justify-center rounded-lg border border-border bg-surface-subtle px-3 text-sm font-medium text-fg focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-accent"
    >
      {copyStatusLabel(status)}
    </button>
  );
}

type DiffLineKind = "add" | "del" | "hunk" | "context";

function classifyDiffLine(line: string): DiffLineKind {
  if (line.startsWith("@@")) {
    return "hunk";
  }
  if (line.startsWith("+") && !line.startsWith("+++")) {
    return "add";
  }
  if (line.startsWith("-") && !line.startsWith("---")) {
    return "del";
  }
  return "context";
}

function diffLineClassName(kind: DiffLineKind): string {
  switch (kind) {
    case "add":
      return "block px-3 bg-diff-add-bg text-diff-add";
    case "del":
      return "block px-3 bg-diff-del-bg text-diff-del";
    case "hunk":
      return "block px-3 bg-surface-subtle text-fg-muted";
    case "context":
      return "block px-3 text-fg";
    default: {
      const _exhaustive: never = kind;
      return _exhaustive;
    }
  }
}

function MarkdownBody({ content }: { readonly content: string }): ReactElement {
  return (
    <div className="px-3 py-2 text-sm text-fg">
      <MarkdownContent text={content} />
    </div>
  );
}

function CodeBlobBody({
  content,
  language,
}: {
  readonly content: string;
  readonly language?: string;
}): ReactElement {
  const { normalizedLanguage, nodes } = useHighlightedCode(content, language);
  const displayLanguage = normalizedLanguage ?? (language?.trim() || undefined);

  return (
    <pre className="max-w-full overflow-x-auto bg-[var(--surface-code)]">
      <code
        className="block w-max min-w-full px-3 py-2 font-mono text-sm leading-relaxed whitespace-pre text-fg"
        data-language={displayLanguage}
      >
        {nodes ?? content}
      </code>
    </pre>
  );
}

function DiffHunkBody({
  content,
}: {
  readonly content: string;
}): ReactElement {
  const lines = content.split("\n");
  return (
    <pre className="max-w-full overflow-x-auto">
      <code className="block w-max min-w-full py-2 font-mono text-sm whitespace-pre text-fg">
        {lines.map((line, index) => {
          const lineKind = classifyDiffLine(line);
          return (
            <span
              key={index}
              data-diff-line={lineKind}
              className={diffLineClassName(lineKind)}
            >
              {line.length > 0 ? line : " "}
            </span>
          );
        })}
      </code>
    </pre>
  );
}

function PreformattedBody({
  content,
}: {
  readonly content: string;
}): ReactElement {
  return (
    <pre className="max-w-full overflow-x-auto">
      <code className="block w-max min-w-full px-3 py-2 font-mono text-sm whitespace-pre text-fg">
        {content}
      </code>
    </pre>
  );
}

function BlockBody({
  kind,
  content,
  language,
}: {
  readonly kind: BlockKind;
  readonly content: string;
  readonly language?: string;
}): ReactElement {
  switch (kind) {
    case "markdown":
      return <MarkdownBody content={content} />;
    case "code_blob":
      return <CodeBlobBody content={content} language={language} />;
    case "diff_hunk":
      return <DiffHunkBody content={content} />;
    case "terminal":
      return <PreformattedBody content={content} />;
    default: {
      const _exhaustive: never = kind;
      return _exhaustive;
    }
  }
}

export function RichBlockCard({ block }: RichBlockCardProps): ReactElement {
  const label = block.title ?? block.kind;
  const preview = previewContent(block.content);

  return (
    <article
      aria-label={label}
      className="min-w-0 max-w-full overflow-hidden rounded-xl border border-border bg-surface text-fg"
    >
      <div className="flex items-center justify-between gap-3 border-b border-border px-3 py-2">
        <div className="min-w-0">
          <p className="truncate text-sm font-medium text-fg">{label}</p>
          {block.language !== undefined && block.language.length > 0 ? (
            <p className="text-xs text-fg-muted">{block.language}</p>
          ) : null}
        </div>
        <CopyButton content={block.content} />
      </div>
      <BlockBody
        kind={block.kind}
        content={preview.text}
        language={block.language}
      />
      {preview.truncated ? (
        <p className="px-3 py-2 text-sm text-fg-muted">Truncated</p>
      ) : null}
    </article>
  );
}
