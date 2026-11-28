const PAIR_PATH = /^\/pair(?:\/([A-Za-z0-9_-]+))?\/?$/;

export function readPairPath(
  pathname: string,
): { readonly token: string } | null {
  const match = PAIR_PATH.exec(pathname);
  if (match === null) {
    return null;
  }
  const segment = match[1];
  return { token: segment ?? "" };
}

export function extractPairCode(rawInput: string): string {
  const trimmed = rawInput.trim();
  if (!trimmed) {
    return "";
  }
  if (
    trimmed.startsWith("/") ||
    trimmed.startsWith("http://") ||
    trimmed.startsWith("https://")
  ) {
    try {
      const parsed = new URL(trimmed, "https://roam.local");
      const fromPath = readPairPath(parsed.pathname);
      if (fromPath !== null && fromPath.token !== "") {
        return fromPath.token;
      }
      const fromQuery = parsed.searchParams.get("code")?.trim() ?? "";
      if (fromQuery) {
        return fromQuery;
      }
      return "";
    } catch {
      return "";
    }
  }
  return trimmed;
}
