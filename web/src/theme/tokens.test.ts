import { readFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";
import { describe, expect, it } from "vitest";

const tokensPath = join(dirname(fileURLToPath(import.meta.url)), "tokens.css");

const sitePalette = ["#ffffff", "#000000", "#1a1a1a", "#f2f2f2"];
const retiredWashes = ["#0284c7", "#38bdf8", "#0f172a", "#f8fafc", "#047857", "#b91c1c"];

describe("web theme tokens", () => {
  it("uses the site ground and ink colors and leaves out the slate, sky, emerald, and red washes", () => {
    const css = readFileSync(tokensPath, "utf8").toLowerCase();
    const missing = sitePalette.filter((hex) => !css.includes(hex));
    const stillPresent = retiredWashes.filter((hex) => css.includes(hex));

    expect({ missing, stillPresent }).toEqual({ missing: [], stillPresent: [] });
  });
});
