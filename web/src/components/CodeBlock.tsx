import {
  useEffect,
  useMemo,
  useState,
  type ReactElement,
  type ReactNode,
} from "react";
import hljs from "highlight.js/lib/core";
import type { LanguageFn } from "highlight.js";
import "./CodeBlock.css";

export interface CodeBlockProps {
  readonly code: string;
  readonly language?: string;
  readonly title?: string;
  readonly streaming?: boolean;
  readonly collapsible?: boolean;
}

export type SupportedLanguage =
  | "typescript"
  | "javascript"
  | "go"
  | "python"
  | "bash"
  | "json"
  | "yaml"
  | "css"
  | "xml"
  | "sql"
  | "rust"
  | "diff";

export interface HighlightedCodeResult {
  readonly normalizedLanguage: SupportedLanguage | null;
  readonly nodes: readonly ReactNode[] | null;
}

type CopyStatus = "idle" | "copied" | "failed";

interface LanguageModule {
  readonly default: LanguageFn;
}

interface HighlightState {
  readonly key: string;
  readonly nodes: readonly ReactNode[];
}

const COLLAPSE_LINE_LIMIT = 16;
const COPY_FEEDBACK_MS = 2000;

const LANGUAGE_ALIASES: ReadonlyMap<string, SupportedLanguage> = new Map<
  string,
  SupportedLanguage
>([
  ["typescript", "typescript"],
  ["ts", "typescript"],
  ["tsx", "typescript"],
  ["javascript", "javascript"],
  ["js", "javascript"],
  ["jsx", "javascript"],
  ["mjs", "javascript"],
  ["cjs", "javascript"],
  ["go", "go"],
  ["golang", "go"],
  ["python", "python"],
  ["py", "python"],
  ["bash", "bash"],
  ["sh", "bash"],
  ["shell", "bash"],
  ["zsh", "bash"],
  ["json", "json"],
  ["jsonc", "json"],
  ["yaml", "yaml"],
  ["yml", "yaml"],
  ["css", "css"],
  ["xml", "xml"],
  ["html", "xml"],
  ["htm", "xml"],
  ["svg", "xml"],
  ["sql", "sql"],
  ["rust", "rust"],
  ["rs", "rust"],
  ["diff", "diff"],
  ["patch", "diff"],
]);

const LANGUAGE_LOADERS: Readonly<
  Record<SupportedLanguage, () => Promise<LanguageModule>>
> = {
  typescript: () => import("highlight.js/lib/languages/typescript"),
  javascript: () => import("highlight.js/lib/languages/javascript"),
  go: () => import("highlight.js/lib/languages/go"),
  python: () => import("highlight.js/lib/languages/python"),
  bash: () => import("highlight.js/lib/languages/bash"),
  json: () => import("highlight.js/lib/languages/json"),
  yaml: () => import("highlight.js/lib/languages/yaml"),
  css: () => import("highlight.js/lib/languages/css"),
  xml: () => import("highlight.js/lib/languages/xml"),
  sql: () => import("highlight.js/lib/languages/sql"),
  rust: () => import("highlight.js/lib/languages/rust"),
  diff: () => import("highlight.js/lib/languages/diff"),
};

const languageLoadCache = new Map<SupportedLanguage, Promise<boolean>>();

function normalizeLanguage(language?: string): SupportedLanguage | null {
  if (language === undefined) {
    return null;
  }
  const token = language.trim().toLowerCase().split(/\s+/)[0] ?? "";
  if (token.length === 0) {
    return null;
  }
  return LANGUAGE_ALIASES.get(token) ?? null;
}

function ensureLanguageLoaded(language: SupportedLanguage): Promise<boolean> {
  if (hljs.getLanguage(language) !== undefined) {
    return Promise.resolve(true);
  }
  const cached = languageLoadCache.get(language);
  if (cached !== undefined) {
    return cached;
  }
  const promise = LANGUAGE_LOADERS[language]()
    .then((module) => {
      if (hljs.getLanguage(language) === undefined) {
        hljs.registerLanguage(language, module.default);
      }
      return true;
    })
    .catch(() => {
      languageLoadCache.delete(language);
      return false;
    });
  languageLoadCache.set(language, promise);
  return promise;
}

function decodeHtmlEntities(text: string): string {
  return text.replace(
    /&(#x[0-9a-fA-F]+|#\d+|amp|lt|gt|quot|apos);/g,
    (match, entity: string) => {
      switch (entity) {
        case "amp":
          return "&";
        case "lt":
          return "<";
        case "gt":
          return ">";
        case "quot":
          return '"';
        case "apos":
          return "'";
        default: {
          if (entity.startsWith("#x") || entity.startsWith("#X")) {
            const codePoint = Number.parseInt(entity.slice(2), 16);
            return Number.isNaN(codePoint)
              ? match
              : String.fromCodePoint(codePoint);
          }
          if (entity.startsWith("#")) {
            const codePoint = Number.parseInt(entity.slice(1), 10);
            return Number.isNaN(codePoint)
              ? match
              : String.fromCodePoint(codePoint);
          }
          return match;
        }
      }
    },
  );
}

interface SpanFrame {
  readonly className: string;
  readonly children: ReactNode[];
}

function parseHighlightedHtml(html: string): readonly ReactNode[] {
  const tagPattern = /<(\/?)span(?:\s+class="([^"]*)")?>/g;
  const root: SpanFrame = { className: "", children: [] };
  const stack: SpanFrame[] = [root];
  let lastIndex = 0;
  let keyCounter = 0;

  let match = tagPattern.exec(html);
  while (match !== null) {
    if (match.index > lastIndex) {
      const textSegment = decodeHtmlEntities(html.slice(lastIndex, match.index));
      const current = stack[stack.length - 1];
      current?.children.push(textSegment);
    }

    const isClosing = match[1] === "/";
    if (isClosing) {
      if (stack.length > 1) {
        const closed = stack.pop();
        const parent = stack[stack.length - 1];
        if (closed !== undefined && parent !== undefined) {
          parent.children.push(
            <span key={keyCounter++} className={closed.className}>
              {closed.children}
            </span>,
          );
        }
      }
    } else {
      const rawClass = match[2] ?? "";
      const safeClass = rawClass
        .split(/\s+/)
        .filter((token) => /^[a-zA-Z0-9_-]+$/.test(token))
        .join(" ");
      stack.push({ className: safeClass, children: [] });
    }

    lastIndex = match.index + match[0].length;
    match = tagPattern.exec(html);
  }

  if (lastIndex < html.length) {
    const trailing = decodeHtmlEntities(html.slice(lastIndex));
    const current = stack[stack.length - 1];
    current?.children.push(trailing);
  }

  while (stack.length > 1) {
    const unclosed = stack.pop();
    const parent = stack[stack.length - 1];
    if (unclosed !== undefined && parent !== undefined) {
      parent.children.push(
        <span key={keyCounter++} className={unclosed.className}>
          {unclosed.children}
        </span>,
      );
    }
  }

  return root.children;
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

export function useHighlightedCode(
  code: string,
  language?: string,
  streaming = false,
): HighlightedCodeResult {
  const [highlightState, setHighlightState] = useState<HighlightState | null>(
    null,
  );

  const normalizedLanguage = useMemo(
    () => normalizeLanguage(language),
    [language],
  );

  const highlightKey =
    normalizedLanguage !== null ? `${normalizedLanguage}\0${code}` : null;

  useEffect(() => {
    if (streaming || normalizedLanguage === null || highlightKey === null) {
      return;
    }

    let cancelled = false;

    void ensureLanguageLoaded(normalizedLanguage).then((loaded) => {
      if (cancelled || !loaded) {
        return;
      }
      try {
        const result = hljs.highlight(code, {
          language: normalizedLanguage,
          ignoreIllegals: true,
        });
        const nodes = parseHighlightedHtml(result.value);
        if (!cancelled) {
          setHighlightState({ key: highlightKey, nodes });
        }
      } catch {
        return;
      }
    });

    return () => {
      cancelled = true;
    };
  }, [code, highlightKey, normalizedLanguage, streaming]);

  const nodes =
    !streaming &&
    highlightKey !== null &&
    highlightState !== null &&
    highlightState.key === highlightKey
      ? highlightState.nodes
      : null;

  return { normalizedLanguage, nodes };
}

export function CodeBlock({
  code,
  language,
  title,
  streaming = false,
  collapsible = true,
}: CodeBlockProps): ReactElement {
  const [expanded, setExpanded] = useState(false);
  const [copyStatus, setCopyStatus] = useState<CopyStatus>("idle");

  const lines = useMemo(() => code.split("\n"), [code]);
  const isCollapsible = collapsible && lines.length > COLLAPSE_LINE_LIMIT;
  const isCollapsed = isCollapsible && !expanded;

  const displayedCode = useMemo(
    () =>
      isCollapsed ? lines.slice(0, COLLAPSE_LINE_LIMIT).join("\n") : code,
    [code, isCollapsed, lines],
  );

  const { normalizedLanguage, nodes: highlightedNodes } = useHighlightedCode(
    displayedCode,
    language,
    streaming,
  );

  useEffect(() => {
    if (copyStatus === "idle") {
      return;
    }
    const timeoutId = window.setTimeout(() => {
      setCopyStatus("idle");
    }, COPY_FEEDBACK_MS);
    return () => {
      window.clearTimeout(timeoutId);
    };
  }, [copyStatus]);

  async function handleCopy(): Promise<void> {
    const clipboard = navigator.clipboard;
    if (typeof clipboard?.writeText !== "function") {
      setCopyStatus("failed");
      return;
    }
    try {
      await clipboard.writeText(code);
      setCopyStatus("copied");
    } catch {
      setCopyStatus("failed");
    }
  }

  const displayLanguage = normalizedLanguage ?? (language?.trim() || undefined);
  const headerPrimary = title?.trim() || displayLanguage || "text";
  const showSecondaryLanguage =
    Boolean(title?.trim()) &&
    displayLanguage !== undefined &&
    displayLanguage.toLowerCase() !== title?.trim().toLowerCase();

  return (
    <div className="min-w-0 max-w-full overflow-hidden rounded-xl border border-border bg-[var(--surface-code)] text-fg">
      <div className="flex items-center justify-between gap-3 border-b border-border px-3 py-1.5">
        <div className="flex min-w-0 items-baseline gap-2">
          <span className="truncate font-mono text-xs font-medium text-fg-muted">
            {headerPrimary}
          </span>
          {showSecondaryLanguage ? (
            <span className="shrink-0 font-mono text-xs text-fg-muted">
              {displayLanguage}
            </span>
          ) : null}
        </div>
        <button
          type="button"
          onClick={() => {
            void handleCopy();
          }}
          className="inline-flex min-h-8 shrink-0 items-center justify-center rounded-md border border-border bg-surface px-2.5 text-xs font-medium text-fg hover:bg-surface-subtle focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-accent"
        >
          {copyStatusLabel(copyStatus)}
        </button>
      </div>

      <pre className="max-w-full overflow-x-auto">
        <code
          className="block w-max min-w-full px-3 py-2.5 font-mono text-sm leading-relaxed whitespace-pre text-fg"
          data-language={normalizedLanguage ?? displayLanguage}
        >
          {highlightedNodes ?? displayedCode}
        </code>
      </pre>

      {isCollapsible ? (
        <div className="flex items-center justify-between gap-3 border-t border-border px-3 py-1.5">
          <span className="text-xs text-fg-muted">
            {isCollapsed
              ? `Showing ${COLLAPSE_LINE_LIMIT} of ${lines.length} lines`
              : `${lines.length} lines`}
          </span>
          <button
            type="button"
            onClick={() => {
              setExpanded((prev) => !prev);
            }}
            className="inline-flex min-h-8 shrink-0 items-center justify-center rounded-md px-2 text-xs font-medium text-link hover:underline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-accent"
          >
            {isCollapsed ? `Show all ${lines.length} lines` : "Collapse"}
          </button>
        </div>
      ) : null}
    </div>
  );
}
