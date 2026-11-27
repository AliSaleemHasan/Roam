export interface PairResponse {
  readonly device_id: string;
  readonly tailscale_user: string;
}

export interface MeResponse {
  readonly device_id: string;
  readonly tailscale_user: string;
  readonly paired_at: string;
}
