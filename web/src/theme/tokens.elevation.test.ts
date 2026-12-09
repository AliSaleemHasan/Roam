import { readFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";
import { describe, expect, it } from "vitest";

const tokensPath = join(dirname(fileURLToPath(import.meta.url)), "tokens.css");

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
    darkMediaVars,
    supportsVars,
    themeVars,
    darkMerged: { ...rootVars, ...darkMediaVars },
    supportsMerged: { ...rootVars, ...supportsVars },
  };
}

describe("web theme tokens tonal elevation and semantics", () => {
  it("defines distinct 3-step dark charcoal elevation, code well, and soft hairline border with light parity", () => {
    const { rootVars, darkMerged, supportsMerged } = loadTokenMaps();

    expect(rootVars["--ground-dark"]).toBe("#111113");
    expect(rootVars["--ground-dark"]).not.toBe("#000000");
    expect(rootVars["--surface-dark"]).toBe("#18181b");
    expect(rootVars["--stage-dark"]).toBe("#202024");
    expect(rootVars["--rule-dark"]).toBe("#2c2c32");

    const expectedDark = {
      bg: "#111113",
      surface: "#18181b",
      subtle: "#202024",
      code: "#141417",
      border: "#2c2c32",
    };

    const mediaDark = {
      bg: resolveValue(darkMerged["--color-bg"], darkMerged, "dark"),
      surface: resolveValue(darkMerged["--color-surface"], darkMerged, "dark"),
      subtle: resolveValue(darkMerged["--color-surface-subtle"], darkMerged, "dark"),
      code: resolveValue(darkMerged["--surface-code"], darkMerged, "dark"),
      border: resolveValue(darkMerged["--color-border"], darkMerged, "dark"),
    };
    const lightDarkModeDark = {
      bg: resolveValue(supportsMerged["--color-bg"], supportsMerged, "dark"),
      surface: resolveValue(supportsMerged["--color-surface"], supportsMerged, "dark"),
      subtle: resolveValue(supportsMerged["--color-surface-subtle"], supportsMerged, "dark"),
      code: resolveValue(supportsMerged["--surface-code"], supportsMerged, "dark"),
      border: resolveValue(supportsMerged["--color-border"], supportsMerged, "dark"),
    };

    expect(mediaDark).toEqual(expectedDark);
    expect(lightDarkModeDark).toEqual(expectedDark);
    expect(new Set([mediaDark.bg, mediaDark.surface, mediaDark.subtle]).size).toBe(3);

    const lightBg = resolveValue(supportsMerged["--color-bg"], supportsMerged, "light");
    const lightBorder = resolveValue(supportsMerged["--color-border"], supportsMerged, "light");
    expect(lightBg).toBeTruthy();
    expect(lightBg).not.toBe(expectedDark.bg);
    expect(lightBorder).toBeTruthy();
    expect(lightBorder).not.toBe(expectedDark.border);
  });

  it("defines distinct semantic link, danger, success, and diff tokens across dark media, light-dark(), and @theme inline", () => {
    const { rootVars, supportsVars, darkMerged, supportsMerged, themeVars } = loadTokenMaps();

    const semanticTokens = [
      "--color-link",
      "--color-danger",
      "--color-danger-bg",
      "--color-danger-border",
      "--color-success",
      "--color-success-bg",
      "--color-success-border",
      "--color-diff-add",
      "--color-diff-add-bg",
      "--color-diff-del",
      "--color-diff-del-bg",
    ];

    for (const token of semanticTokens) {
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
      expect(themeVars[token], `${token} missing in @theme inline`).toBeTruthy();
    }

    for (const mode of ["light", "dark"] as const) {
      const map = mode === "light" ? rootVars : darkMerged;
      const fg = resolveValue(map["--color-fg"], map, mode);
      const bg = resolveValue(map["--color-bg"], map, mode);
      const border = resolveValue(map["--color-border"], map, mode);

      const danger = resolveValue(map["--color-danger"], map, mode);
      const dangerBg = resolveValue(map["--color-danger-bg"], map, mode);
      const dangerBorder = resolveValue(map["--color-danger-border"], map, mode);

      const success = resolveValue(map["--color-success"], map, mode);
      const successBg = resolveValue(map["--color-success-bg"], map, mode);
      const successBorder = resolveValue(map["--color-success-border"], map, mode);

      const diffAdd = resolveValue(map["--color-diff-add"], map, mode);
      const diffAddBg = resolveValue(map["--color-diff-add-bg"], map, mode);
      const diffDel = resolveValue(map["--color-diff-del"], map, mode);
      const diffDelBg = resolveValue(map["--color-diff-del-bg"], map, mode);

      expect(danger).not.toBe(fg);
      expect(dangerBg).not.toBe(bg);
      expect(dangerBorder).not.toBe(border);
      expect(success).not.toBe(fg);
      expect(successBg).not.toBe(bg);
      expect(successBorder).not.toBe(border);
      expect(danger).not.toBe(success);
      expect(diffAdd).not.toBe(diffDel);
      expect(diffAddBg).not.toBe(diffDelBg);
    }
  });

  it("defines syntax-highlighting token variables in both @media (prefers-color-scheme: dark) and light-dark()", () => {
    const { rootVars, supportsVars, darkMerged, supportsMerged } = loadTokenMaps();

    const hlTokens = [
      "--hl-keyword",
      "--hl-string",
      "--hl-comment",
      "--hl-number",
      "--hl-function",
      "--hl-type",
    ];

    for (const token of hlTokens) {
      const lightVal = resolveValue(rootVars[token], rootVars, "light");
      const mediaDarkVal = resolveValue(darkMerged[token], darkMerged, "dark");
      const supportsLightVal = resolveValue(supportsMerged[token], supportsMerged, "light");
      const supportsDarkVal = resolveValue(supportsMerged[token], supportsMerged, "dark");

      expect(lightVal, `${token} missing light value`).toBeTruthy();
      expect(mediaDarkVal, `${token} missing dark @media value`).toBeTruthy();
      expect(mediaDarkVal, `${token} dark value must differ from light value`).not.toBe(lightVal);
      expect(supportsLightVal, `${token} light-dark() light mismatch`).toBe(lightVal);
      expect(supportsDarkVal, `${token} light-dark() dark mismatch`).toBe(mediaDarkVal);
      expect(
        usesLightDark(token, supportsVars, rootVars),
        `${token} must use light-dark() in @supports`,
      ).toBe(true);
    }
  });
});
