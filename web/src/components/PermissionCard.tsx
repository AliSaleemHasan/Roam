import type { ReactElement } from "react";

export interface PermissionCardProps {
  readonly sessionId: string;
  readonly permissionId: string;
  readonly toolName: string;
  readonly detail: string;
}

export function PermissionCard(props: PermissionCardProps): ReactElement {
  void props;
  return <p>Permission card is not implemented.</p>;
}
