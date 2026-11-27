const PATH_ID = /^[A-Za-z0-9_-]+$/;

export function rejectUnsafePathId(id: string, invalid: () => Error): void {
  if (!PATH_ID.test(id)) {
    throw invalid();
  }
}
