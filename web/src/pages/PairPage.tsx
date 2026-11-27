import type { ReactElement } from "react";
import type { PairResponse } from "../api/client";

export interface PairPageProps {
  readonly code?: string;
  readonly onPaired: (result: PairResponse) => void;
}

export function PairPage(_props: PairPageProps): ReactElement {
  throw new Error("not implemented");
}
