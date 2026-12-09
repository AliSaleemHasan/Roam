import { readFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";
import { describe, expect, it } from "vitest";

const tokensPath = join(dirname(fileURLToPath(import.meta.url)), "tokens.css");

const terminalTokens = [
  "--color-accent-code",
  "--color-status-working",
  "--color-status-thinking",
] as const;

const retiredWashes = ["#0284c7", "#38bdf8", "#0f172a", "#f8fafc", "#047857", "#b91c1c"];

type VarMap = Record<string, string>;

function stripComments(css: string): string {
  return css.replace(/\/\*[\s\S]*?\*\//g, "");
}

function extractBraceBody(source: string, openBraceIndex: number): string {
  let depth = 0;
  for (let i = openBraceIndex; i < source.length; i += 1) {
    if (source[i] === "{") depth += 1;
    else if (source[i] === "}") {
      depth -= 1;
      if (depth === 0) {
        return source.slice(openBraceIndex + 1, i);
      }
    }
  }
  return "";
}

function extractBlock(css: string, headerPattern: RegExp): string {
  const match = headerPattern.exec(css);
  if (!match) return "";
  const openBrace = css.indexOf("{", match.index + match[0].length - 1);
  if (openBrace === -1) return "";
  return extractBraceBody(css, openBrace);
}

function parseCustomProperties(block: string): VarMap {
  const vars: VarMap = {};
  const propRe = /(--[a-z0-9-]+)\s*:\s*([^;]+);/gi;
  for (const match of block.matchAll(propRe)) {
    const name = match[1];
    const value = match[2];
    if (name && value) {
      vars[name.toLowerCase()] = value.trim().toLowerCase();
    }
  }
  return vars;
}

function splitLightDarkArgs(expr: string): [string, string] | null {
  const prefix = "light-dark(";
  const start = expr.indexOf(prefix);
  if (start === -1) return null;

  let depth = 0;
  let commaIndex = -1;
  let endIndex = -1;
  for (let i = start + prefix.length; i < expr.length; i += 1) {
    const ch = expr[i];
    if (ch === "(") depth += 1;
    else if (ch === ")") {
      if (depth === 0) {
        endIndex = i;
        break;
      }
      depth -= 1;
    } else if (ch === "," && depth === 0 && commaIndex === -1) {
      commaIndex = i;
    }
  }
  if (commaIndex === -1 || endIndex === -1) return null;

  return [
    expr.slice(start + prefix.length, commaIndex).trim(),
    expr.slice(commaIndex + 1, endIndex).trim(),
  ];
}

function resolveValue(
  value: string | undefined,
  vars: VarMap,
  mode: "light" | "dark",
  depth = 0,
): string | undefined {
  if (!value || depth > 12) return value;
  const trimmed = value.trim();

  if (trimmed.startsWith("light-dark(")) {
    const args = splitLightDarkArgs(trimmed);
    if (!args) return trimmed;
    const branch = mode === "light" ? args[0] : args[1];
    return resolveValue(branch, vars, mode, depth + 1);
  }

  const varMatch = /^var\(\s*(--[a-z0-9-]+)\s*\)$/i.exec(trimmed);
  if (varMatch?.[1]) {
    return resolveValue(vars[varMatch[1].toLowerCase()], vars, mode, depth + 1);
  }

  return trimmed;
}

function usesLightDark(
  token: string,
  supportsVars: VarMap,
  baseVars: VarMap,
  depth = 0,
): boolean {
  if (depth > 12) return false;
  const direct = supportsVars[token];
  if (direct?.includes("light-dark(")) return true;

  const ref = direct ?? baseVars[token];
  const varMatch = ref ? /^var\(\s*(--[a-z0-9-]+)\s*\)$/i.exec(ref) : null;
  if (!varMatch?.[1]) return false;
  return usesLightDark(varMatch[1].toLowerCase(), supportsVars, baseVars, depth + 1);
}

function loadTokenMaps() {
  const css = stripComments(readFileSync(tokensPath, "utf8"));
  const rootVars = parseCustomProperties(extractBlock(css, /:root\s*\{/));
  const darkMediaBlock = extractBlock(
    css,
    /@media\s*\(\s*prefers-color-scheme\s*:\s*dark\s*\)\s*\{/,
  );
  const darkMediaVars = parseCustomProperties(darkMediaBlock);
  const supportsBlock = extractBlock(
    css,
    /@supports\s*\(\s*color\s*:\s*light-dark\([^)]*\)\s*\)\s*\{/,
  );
  const supportsVars = parseCustomProperties(supportsBlock);
  const themeVars = parseCustomProperties(extractBlock(css, /@theme\s+inline\s*\{/));

  return {
    rootVars,
    supportsVars,
    themeVars,
    darkMerged: { ...rootVars, ...darkMediaVars },
    supportsMerged: { ...rootVars, ...supportsVars },
  };
}

describe("web theme terminal accent tokens", () => {
  it("defines accent-code, status-working, and status-thinking for light, dark, and the theme inline map", () => {
    const { rootVars, supportsVars, darkMerged, supportsMerged, themeVars } = loadTokenMaps();

    for (const token of terminalTokens) {
      const lightVal = resolveValue(rootVars[token], rootVars, "light");
      const mediaDarkVal = resolveValue(darkMerged[token], darkMerged, "dark");
      const supportsLightVal = resolveValue(supportsMerged[token], supportsMerged, "light");
      const supportsDarkVal = resolveValue(supportsMerged[token], supportsMerged, "dark");

      expect(lightVal, `${token} missing light value`).toBeTruthy();
      expect(mediaDarkVal, `${token} missing dark @media value`).toBeTruthy();
      expect(supportsLightVal, `${token} light-dark() light mismatch`).toBe(lightVal);
      expect(supportsDarkVal, `${token} light-dark() dark mismatch`).toBe(mediaDarkVal);
      expect(
        usesLightDark(token, supportsVars, rootVars),
        `${token} must use light-dark() in @supports`,
      ).toBe(true);
      expect(themeVars[token], `${token} missing in @theme inline`).toBe(`var(${token})`);
      expect(retiredWashes, `${token} light uses a retired wash`).not.toContain(lightVal);
      expect(retiredWashes, `${token} dark uses a retired wash`).not.toContain(mediaDarkVal);
    }
  });
});
