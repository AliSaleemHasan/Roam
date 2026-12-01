export interface CapabilityAgent {
  readonly id: string;
  readonly protocol?: string;
  readonly command?: string;
  readonly supports_audio: boolean;
  readonly models?: readonly string[];
}

export interface CapabilityProvider {
  readonly id: string;
  readonly base_url?: string;
  readonly models: readonly string[];
}

export interface CapabilitiesResponse {
  readonly agents: readonly CapabilityAgent[];
  readonly providers: readonly CapabilityProvider[];
  readonly workspace_roots: readonly string[];
}

export interface ConnectProviderRequest {
  readonly id: string;
  readonly base_url: string;
  readonly api_key_env?: string;
  readonly supports_audio?: boolean;
}

export interface ConnectProviderResponse {
  readonly provider: CapabilityProvider;
  readonly capabilities: CapabilitiesResponse;
}

export interface ProjectRecord {
  readonly id: string;
  readonly name: string;
  readonly path: string;
  readonly root_id?: string;
  readonly vcs_type?: string;
  readonly forge_type?: string;
  readonly forge_remote?: string;
  readonly updated_at?: number;
}

export interface ProjectListResponse {
  readonly items: readonly ProjectRecord[];
  readonly next_cursor: string;
}

export interface SessionRecord {
  readonly id: string;
  readonly project_id: string;
  readonly agent_id: string;
  readonly model_id: string;
  readonly worktree_path?: string;
  readonly branch?: string;
  readonly status: string;
  readonly native_session_id?: string;
  readonly updated_at?: number;
}

export interface SessionListResponse {
  readonly items: readonly SessionRecord[];
  readonly next_cursor: string;
}

export interface CreateSessionRequest {
  readonly project_id: string;
  readonly agent_id: string;
  readonly model_id: string;
  readonly use_worktree?: boolean;
  readonly initial_prompt?: string;
}

export interface CreateSessionResponse {
  readonly session: SessionRecord;
}

export interface SessionCheckpoint {
  readonly id: string;
  readonly session_id?: string;
  readonly step_index: number;
  readonly native_session_id?: string;
  readonly summary_brief?: string;
  readonly git_head_sha?: string;
  readonly failure_reason?: string;
  readonly created_at?: number;
}

export interface PendingPermission {
  readonly id: string;
  readonly tool_name?: string;
  readonly status: string;
}

export interface SessionDetailResponse {
  readonly session: SessionRecord;
  readonly latest_checkpoint: SessionCheckpoint | null;
  readonly pending_permissions: readonly PendingPermission[];
}

export interface StopSessionResponse {
  readonly session_id: string;
  readonly status: string;
  readonly checkpoint_id: string;
}
