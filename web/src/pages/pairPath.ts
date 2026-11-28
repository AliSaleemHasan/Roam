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
