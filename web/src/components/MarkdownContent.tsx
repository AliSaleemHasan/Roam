import {
  Fragment,
  memo,
  useMemo,
  type ReactElement,
  type ReactNode,
} from "react";
import { marked, type MarkedToken, type Token, type Tokens } from "marked";
import { CodeBlock } from "./CodeBlock";

export interface MarkdownContentProps {
  readonly text: string;
  readonly streaming?: boolean;
  readonly className?: string;
  readonly onBlockRender?: (index: number) => void;
}

const MARKED_TOKEN_TYPES: ReadonlySet<string> = new Set([
  "blockquote",
  "br",
  "checkbox",
  "code",
  "codespan",
  "def",
  "del",
  "em",
  "escape",
  "heading",
  "hr",
  "html",
  "image",
  "link",
  "list",
  "list_item",
  "paragraph",
  "space",
  "strong",
  "table",
  "text",
]);

const ALLOWED_LINK_PROTOCOLS: ReadonlySet<string> = new Set([
  "http:",
  "https:",
  "mailto:",
]);

const FILE_CHIP_CLASS =
  "rounded bg-surface-subtle px-1.5 py-0.5 font-mono text-[0.875em] text-accent-code";

type SanitizedHref =
  | { readonly kind: "anchor"; readonly href: string }
  | { readonly kind: "file"; readonly path: string }
  | { readonly kind: "plain" };

function isMarkedToken(token: Token): token is MarkedToken {
  return MARKED_TOKEN_TYPES.has(token.type);
}

function isRelativeRepoPath(href: string): boolean {
  if (
    href.length === 0 ||
    href.startsWith("#") ||
    href.startsWith("?") ||
    href.startsWith("//") ||
    href.startsWith("/")
  ) {
    return false;
  }
  if (/^[a-z][a-z0-9+.-]*:/i.test(href)) {
    return false;
  }
  const pathEnd = href.search(/[?#]/);
  const path = pathEnd === -1 ? href : href.slice(0, pathEnd);
  if (path.length === 0) {
    return false;
  }
  return path.includes("/") || /\.[A-Za-z0-9]+$/.test(path);
}

function sanitizeHref(href: string): SanitizedHref {
  try {
    const parsed = new URL(href);
    if (parsed.protocol === "file:") {
      return { kind: "file", path: href };
    }
    if (ALLOWED_LINK_PROTOCOLS.has(parsed.protocol)) {
      return { kind: "anchor", href: parsed.href };
    }
    return { kind: "plain" };
  } catch {
    if (isRelativeRepoPath(href)) {
      return { kind: "file", path: href };
    }
    return { kind: "plain" };
  }
}

function headingClassName(depth: number): string {
  switch (depth) {
    case 1:
      return "text-xl font-semibold tracking-tight text-fg";
    case 2:
      return "text-lg font-semibold tracking-tight text-fg";
    case 3:
      return "text-base font-semibold text-fg";
    default:
      return "text-sm font-semibold text-fg";
  }
}

function renderHeading(token: Tokens.Heading, key: string): ReactElement {
  const children = renderTokens(token.tokens, `${key}-h`);
  const className = headingClassName(token.depth);

  switch (token.depth) {
    case 1:
      return (
        <h1 key={key} className={className}>
          {children}
        </h1>
      );
    case 2:
      return (
        <h2 key={key} className={className}>
          {children}
        </h2>
      );
    case 3:
      return (
        <h3 key={key} className={className}>
          {children}
        </h3>
      );
    case 4:
      return (
        <h4 key={key} className={className}>
          {children}
        </h4>
      );
    case 5:
      return (
        <h5 key={key} className={className}>
          {children}
        </h5>
      );
    default:
      return (
        <h6 key={key} className={className}>
          {children}
        </h6>
      );
  }
}

function hasLeadingCheckboxToken(tokens: readonly Token[]): boolean {
  const first = tokens[0];
  if (!first) {
    return false;
  }
  if (first.type === "checkbox") {
    return true;
  }
  if (first.type === "paragraph" && Array.isArray(first.tokens)) {
    return first.tokens.some((child) => child.type === "checkbox");
  }
  return false;
}

function renderListItem(item: Tokens.ListItem, key: string): ReactElement {
  const needsFallbackCheckbox =
    Boolean(item.task) && !hasLeadingCheckboxToken(item.tokens);

  return (
    <li
      key={key}
      className={
        item.task
          ? "list-none leading-relaxed text-fg"
          : "leading-relaxed text-fg"
      }
    >
      {needsFallbackCheckbox ? (
        <input
          type="checkbox"
          checked={Boolean(item.checked)}
          readOnly
          disabled
          className="mr-2 align-middle"
        />
      ) : null}
      {renderTokens(item.tokens, `${key}-li`)}
    </li>
  );
}

function renderList(token: Tokens.List, key: string): ReactElement {
  const items = token.items.map((item, index) =>
    renderListItem(item, `${key}-item-${index}`),
  );

  if (token.ordered) {
    const start = typeof token.start === "number" ? token.start : undefined;
    return (
      <ol
        key={key}
        start={start}
        className="list-decimal space-y-1 pl-5 text-fg"
      >
        {items}
      </ol>
    );
  }

  return (
    <ul key={key} className="list-disc space-y-1 pl-5 text-fg">
      {items}
    </ul>
  );
}

function tableCellAlignClass(
  align: "center" | "left" | "right" | null | undefined,
): string {
  switch (align) {
    case "center":
      return "text-center";
    case "right":
      return "text-right";
    default:
      return "text-left";
  }
}

function renderTable(token: Tokens.Table, key: string): ReactElement {
  return (
    <div
      key={key}
      className="max-w-full overflow-x-auto rounded-lg border border-border"
    >
      <table className="w-full border-collapse text-sm text-fg">
        <thead>
          <tr className="border-b border-border bg-surface-subtle">
            {token.header.map((cell, index) => (
              <th
                key={`${key}-th-${index}`}
                className={`px-3 py-2 font-semibold ${tableCellAlignClass(token.align[index] ?? cell.align)}`}
              >
                {renderTokens(cell.tokens, `${key}-th-${index}`)}
              </th>
            ))}
          </tr>
        </thead>
        <tbody>
          {token.rows.map((row, rowIndex) => (
            <tr
              key={`${key}-tr-${rowIndex}`}
              className="border-b border-border last:border-b-0"
            >
              {row.map((cell, cellIndex) => (
                <td
                  key={`${key}-td-${rowIndex}-${cellIndex}`}
                  className={`px-3 py-2 ${tableCellAlignClass(token.align[cellIndex] ?? cell.align)}`}
                >
                  {renderTokens(
                    cell.tokens,
                    `${key}-td-${rowIndex}-${cellIndex}`,
                  )}
                </td>
              ))}
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}

function renderMarkedToken(
  token: MarkedToken,
  key: string,
  isStreamingTail: boolean,
): ReactNode {
  switch (token.type) {
    case "space":
    case "def":
      return null;
    case "heading":
      return renderHeading(token, key);
    case "paragraph":
      return (
        <p key={key} className="leading-relaxed break-words text-fg">
          {renderTokens(token.tokens, `${key}-p`)}
        </p>
      );
    case "strong":
      return (
        <strong key={key} className="font-semibold text-fg">
          {renderTokens(token.tokens, `${key}-strong`)}
        </strong>
      );
    case "em":
      return (
        <em key={key} className="italic">
          {renderTokens(token.tokens, `${key}-em`)}
        </em>
      );
    case "del":
      return (
        <del key={key} className="line-through text-fg-muted">
          {renderTokens(token.tokens, `${key}-del`)}
        </del>
      );
    case "codespan":
      return (
        <code
          key={key}
          className="rounded bg-surface-subtle px-1.5 py-0.5 font-mono text-[0.875em] text-accent-code"
        >
          {token.text}
        </code>
      );
    case "blockquote":
      return (
        <blockquote
          key={key}
          className="space-y-2 border-l-2 border-accent-code pl-3 text-fg-muted"
        >
          {renderTokens(token.tokens, `${key}-bq`, isStreamingTail)}
        </blockquote>
      );
    case "hr":
      return <hr key={key} className="my-3 border-t border-border" />;
    case "code":
      return (
        <CodeBlock
          key={key}
          code={token.text}
          language={token.lang || undefined}
          streaming={isStreamingTail}
        />
      );
    case "html":
      return token.block ? (
        <p key={key} className="leading-relaxed break-words text-fg">
          {token.text.trim()}
        </p>
      ) : (
        <Fragment key={key}>{token.text}</Fragment>
      );
    case "br":
      return <br key={key} />;
    case "escape":
      return <Fragment key={key}>{token.text}</Fragment>;
    case "text":
      if (token.tokens && token.tokens.length > 0) {
        return (
          <Fragment key={key}>
            {renderTokens(token.tokens, `${key}-text`)}
          </Fragment>
        );
      }
      return <Fragment key={key}>{token.text}</Fragment>;
    case "checkbox":
      return (
        <input
          key={key}
          type="checkbox"
          checked={token.checked}
          readOnly
          disabled
          className="mr-2 align-middle"
        />
      );
    case "list":
      return renderList(token, key);
    case "list_item":
      return renderListItem(token, key);
    case "link": {
      const safeHref = sanitizeHref(token.href);
      const children =
        token.tokens.length > 0
          ? renderTokens(token.tokens, `${key}-link`)
          : token.text;
      switch (safeHref.kind) {
        case "anchor":
          return (
            <a
              key={key}
              href={safeHref.href}
              title={token.title ?? undefined}
              target="_blank"
              rel="noopener noreferrer"
              className="text-accent underline underline-offset-2 hover:text-accent-hover"
            >
              {children}
            </a>
          );
        case "file":
          return (
            <code key={key} title={safeHref.path} className={FILE_CHIP_CLASS}>
              {children}
            </code>
          );
        case "plain":
          return <Fragment key={key}>{children}</Fragment>;
        default: {
          const _exhaustive: never = safeHref;
          return _exhaustive;
        }
      }
    }
    case "image":
      return <Fragment key={key}>{token.text || token.raw}</Fragment>;
    case "table":
      return renderTable(token, key);
    default: {
      const _exhaustive: never = token;
      return _exhaustive;
    }
  }
}

function renderToken(
  token: Token,
  key: string,
  isStreamingTail = false,
): ReactNode {
  if (isMarkedToken(token)) {
    return renderMarkedToken(token, key, isStreamingTail);
  }
  if (token.tokens && token.tokens.length > 0) {
    return (
      <Fragment key={key}>
        {renderTokens(token.tokens, `${key}-generic`, isStreamingTail)}
      </Fragment>
    );
  }
  return <Fragment key={key}>{token.raw}</Fragment>;
}

function renderTokens(
  tokens: readonly Token[],
  keyPrefix: string,
  isStreamingTail = false,
): ReactNode[] {
  return tokens.map((token, index) =>
    renderToken(token, `${keyPrefix}-${index}`, isStreamingTail),
  );
}

function tokenizeMarkdown(text: string): readonly Token[] {
  try {
    return marked.lexer(text, { gfm: true, breaks: false });
  } catch {
    return [
      {
        type: "paragraph",
        raw: text,
        text,
        tokens: [{ type: "text", raw: text, text }],
      },
    ];
  }
}

interface MarkdownBlockProps {
  readonly index: number;
  readonly token: Token;
  readonly raw: string;
  readonly blockKey: string;
  readonly isStreamingTail: boolean;
  readonly onBlockRender?: (index: number) => void;
}

const MarkdownBlock = memo(
  function MarkdownBlock({
    index,
    token,
    blockKey,
    isStreamingTail,
    onBlockRender,
  }: MarkdownBlockProps): ReactNode {
    onBlockRender?.(index);
    return renderToken(token, blockKey, isStreamingTail);
  },
  (prev, next) =>
    prev.index === next.index &&
    prev.raw === next.raw &&
    prev.blockKey === next.blockKey &&
    prev.isStreamingTail === next.isStreamingTail,
);

export function MarkdownContent({
  text,
  streaming = false,
  className,
  onBlockRender,
}: MarkdownContentProps): ReactElement {
  const tokens = useMemo(() => tokenizeMarkdown(text), [text]);
  const rootClassName = className ? `space-y-3 ${className}` : "space-y-3";

  return (
    <div className={rootClassName} data-streaming={streaming ? "true" : undefined}>
      {tokens.map((token, index) => (
        <MarkdownBlock
          key={index}
          index={index}
          token={token}
          raw={token.raw}
          blockKey={`block-${index}`}
          isStreamingTail={streaming && index === tokens.length - 1}
          onBlockRender={onBlockRender}
        />
      ))}
    </div>
  );
}
