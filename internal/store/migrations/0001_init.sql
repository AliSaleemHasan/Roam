CREATE TABLE IF NOT EXISTS daemon_meta (
    id INTEGER PRIMARY KEY CHECK (id = 1),
    owner_login TEXT NOT NULL DEFAULT '',
    schema_version INTEGER NOT NULL DEFAULT 0,
    updated_at INTEGER NOT NULL DEFAULT 0
);

CREATE TABLE IF NOT EXISTS projects (
    id TEXT PRIMARY KEY,
    name TEXT NOT NULL,
    path TEXT NOT NULL UNIQUE,
    vcs_type TEXT NOT NULL DEFAULT '',
    forge_type TEXT NOT NULL DEFAULT '',
    forge_remote TEXT NOT NULL DEFAULT '',
    updated_at INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS sessions (
    id TEXT PRIMARY KEY,
    project_id TEXT NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    agent_id TEXT NOT NULL,
    model_id TEXT NOT NULL,
    worktree_path TEXT NOT NULL DEFAULT '',
    branch TEXT NOT NULL DEFAULT '',
    status TEXT NOT NULL,
    native_session_id TEXT NOT NULL DEFAULT '',
    last_event_id INTEGER NOT NULL DEFAULT 0,
    updated_at INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS events (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    session_id TEXT NOT NULL REFERENCES sessions(id) ON DELETE CASCADE,
    seq INTEGER NOT NULL,
    kind TEXT NOT NULL,
    payload_json TEXT NOT NULL,
    created_at INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS checkpoints (
    id TEXT PRIMARY KEY,
    session_id TEXT NOT NULL REFERENCES sessions(id) ON DELETE CASCADE,
    step_index INTEGER NOT NULL,
    native_session_id TEXT NOT NULL DEFAULT '',
    summary_brief TEXT NOT NULL DEFAULT '',
    git_head_sha TEXT NOT NULL DEFAULT '',
    diff_patch TEXT NOT NULL DEFAULT '',
    untracked_manifest_json TEXT NOT NULL DEFAULT '',
    failure_reason TEXT NOT NULL DEFAULT '',
    created_at INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS permission_prompts (
    id TEXT PRIMARY KEY,
    session_id TEXT NOT NULL REFERENCES sessions(id) ON DELETE CASCADE,
    tool_name TEXT NOT NULL,
    payload_json TEXT NOT NULL DEFAULT '{}',
    status TEXT NOT NULL,
    decided_at INTEGER
);

CREATE TABLE IF NOT EXISTS devices (
    id TEXT PRIMARY KEY,
    name TEXT NOT NULL,
    tailscale_user TEXT NOT NULL,
    cookie_hash TEXT NOT NULL UNIQUE,
    expires_at INTEGER NOT NULL,
    revoked_at INTEGER
);

CREATE TABLE IF NOT EXISTS pairing_tokens (
    token_hash TEXT PRIMARY KEY,
    expires_at INTEGER NOT NULL,
    used_at INTEGER
);

CREATE TABLE IF NOT EXISTS idempotency_keys (
    key TEXT PRIMARY KEY,
    device_id TEXT NOT NULL REFERENCES devices(id) ON DELETE CASCADE,
    route TEXT NOT NULL,
    status_code INTEGER NOT NULL,
    response_json TEXT NOT NULL,
    expires_at INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS audit_log (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    device_id TEXT REFERENCES devices(id) ON DELETE SET NULL,
    session_id TEXT NOT NULL DEFAULT '',
    action TEXT NOT NULL,
    metadata_json TEXT NOT NULL DEFAULT '{}',
    created_at INTEGER NOT NULL
);

CREATE UNIQUE INDEX IF NOT EXISTS UX_events_session_id
    ON events (session_id, id);

CREATE INDEX IF NOT EXISTS IDX_sessions_proj_updated
    ON sessions (project_id, updated_at DESC, id DESC);

CREATE INDEX IF NOT EXISTS IDX_checkpoints_session
    ON checkpoints (session_id, created_at DESC);

CREATE INDEX IF NOT EXISTS IDX_perm_session_status
    ON permission_prompts (session_id, status);

CREATE INDEX IF NOT EXISTS IDX_audit_created
    ON audit_log (created_at DESC);

CREATE INDEX IF NOT EXISTS IDX_idem_expires
    ON idempotency_keys (expires_at);
