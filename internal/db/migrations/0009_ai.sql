-- 0009_ai: provider, model, sesi, task, event, usage, approval, context pack (PRD §5, §7, §11.3).
CREATE TABLE ai_providers (
    id             TEXT PRIMARY KEY,
    kind           TEXT NOT NULL CHECK (kind IN ('openai', 'anthropic', 'deepseek', 'openrouter', 'ollama', 'openai_compatible')),
    name           TEXT NOT NULL,
    base_url       TEXT NOT NULL DEFAULT '',
    -- api_key_enc berisi blob terenkripsi DPAPI; tidak pernah berisi plaintext.
    api_key_enc    BLOB,
    has_key        INTEGER NOT NULL DEFAULT 0 CHECK (has_key IN (0, 1)),
    extra_json     TEXT NOT NULL DEFAULT '{}',
    health_json    TEXT NOT NULL DEFAULT '{}',
    last_tested_at TEXT,
    created_at     TEXT NOT NULL,
    updated_at     TEXT NOT NULL,
    UNIQUE (kind, name)
);

CREATE TABLE ai_models (
    id                   TEXT PRIMARY KEY,
    provider_id          TEXT NOT NULL REFERENCES ai_providers(id) ON DELETE CASCADE,
    model_id             TEXT NOT NULL,
    display_name         TEXT NOT NULL DEFAULT '',
    context_budget       INTEGER NOT NULL DEFAULT 16000 CHECK (context_budget > 0),
    max_output_tokens    INTEGER NOT NULL DEFAULT 4096 CHECK (max_output_tokens > 0),
    supports_json_schema INTEGER NOT NULL DEFAULT 0 CHECK (supports_json_schema IN (0, 1)),
    cost_json            TEXT NOT NULL DEFAULT '{}',
    created_at           TEXT NOT NULL,
    updated_at           TEXT NOT NULL,
    UNIQUE (provider_id, model_id)
);

CREATE TABLE ai_agent_configs (
    id               TEXT PRIMARY KEY,
    project_id       TEXT NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    engine           TEXT NOT NULL DEFAULT 'native' CHECK (engine IN ('native', 'opencode', 'assistant')),
    permission_level INTEGER NOT NULL DEFAULT 1 CHECK (permission_level BETWEEN 1 AND 4),
    config_json      TEXT NOT NULL DEFAULT '{}',
    created_at       TEXT NOT NULL,
    updated_at       TEXT NOT NULL,
    UNIQUE (project_id, engine)
);

CREATE TABLE ai_sessions (
    id          TEXT PRIMARY KEY,
    project_id  TEXT NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    module      TEXT NOT NULL DEFAULT 'architecture',
    title       TEXT NOT NULL DEFAULT '',
    provider_id TEXT REFERENCES ai_providers(id) ON DELETE SET NULL,
    model_id    TEXT NOT NULL DEFAULT '',
    created_at  TEXT NOT NULL,
    updated_at  TEXT NOT NULL
);
CREATE INDEX idx_ai_sessions_project ON ai_sessions(project_id);
CREATE INDEX idx_ai_sessions_provider ON ai_sessions(provider_id);

CREATE TABLE ai_messages (
    id          TEXT PRIMARY KEY,
    project_id  TEXT NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    session_id  TEXT NOT NULL REFERENCES ai_sessions(id) ON DELETE CASCADE,
    role        TEXT NOT NULL CHECK (role IN ('user', 'assistant', 'system')),
    content     TEXT NOT NULL,
    tokens_in   INTEGER NOT NULL DEFAULT 0,
    tokens_out  INTEGER NOT NULL DEFAULT 0,
    meta_json   TEXT NOT NULL DEFAULT '{}',
    created_at  TEXT NOT NULL
);
CREATE INDEX idx_ai_messages_session ON ai_messages(session_id, created_at);
CREATE INDEX idx_ai_messages_project ON ai_messages(project_id);

CREATE TABLE ai_tasks (
    id                    TEXT PRIMARY KEY,
    project_id            TEXT NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    agent_id              TEXT NOT NULL DEFAULT 'native',
    engine                TEXT NOT NULL DEFAULT 'native' CHECK (engine IN ('native', 'opencode', 'assistant')),
    task_type             TEXT NOT NULL DEFAULT 'assistant',
    permission_level      INTEGER NOT NULL DEFAULT 1 CHECK (permission_level BETWEEN 1 AND 4),
    status                TEXT NOT NULL DEFAULT 'queued' CHECK (status IN ('queued', 'running', 'waiting_approval', 'completed', 'failed', 'cancelled', 'interrupted')),
    instruction           TEXT NOT NULL DEFAULT '',
    context_hash          TEXT NOT NULL DEFAULT '',
    context_json          TEXT NOT NULL DEFAULT '{}',
    input_summary         TEXT NOT NULL DEFAULT '',
    changed_files_json    TEXT NOT NULL DEFAULT '[]',
    command_history_json  TEXT NOT NULL DEFAULT '[]',
    test_results_json     TEXT NOT NULL DEFAULT '[]',
    final_summary         TEXT NOT NULL DEFAULT '',
    error_json            TEXT NOT NULL DEFAULT '{}',
    created_at            TEXT NOT NULL,
    started_at            TEXT,
    finished_at           TEXT,
    updated_at            TEXT NOT NULL
);
CREATE INDEX idx_ai_tasks_project_status ON ai_tasks(project_id, status);
CREATE INDEX idx_ai_tasks_project_created ON ai_tasks(project_id, created_at);

CREATE TABLE ai_task_events (
    id           TEXT PRIMARY KEY,
    project_id   TEXT NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    task_id      TEXT NOT NULL REFERENCES ai_tasks(id) ON DELETE CASCADE,
    seq          INTEGER NOT NULL CHECK (seq >= 1),
    type         TEXT NOT NULL,
    payload_json TEXT NOT NULL DEFAULT '{}',
    created_at   TEXT NOT NULL,
    UNIQUE (task_id, seq)
);
CREATE INDEX idx_ai_task_events_project ON ai_task_events(project_id);

CREATE TABLE ai_usage_records (
    id                TEXT PRIMARY KEY,
    project_id        TEXT NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    task_id           TEXT REFERENCES ai_tasks(id) ON DELETE SET NULL,
    provider_id       TEXT REFERENCES ai_providers(id) ON DELETE SET NULL,
    model_id          TEXT NOT NULL DEFAULT '',
    prompt_tokens     INTEGER NOT NULL DEFAULT 0,
    completion_tokens INTEGER NOT NULL DEFAULT 0,
    cost              REAL NOT NULL DEFAULT 0,
    created_at        TEXT NOT NULL
);
CREATE INDEX idx_ai_usage_project ON ai_usage_records(project_id, created_at);
CREATE INDEX idx_ai_usage_task ON ai_usage_records(task_id);
CREATE INDEX idx_ai_usage_provider ON ai_usage_records(provider_id);

CREATE TABLE approvals (
    id            TEXT PRIMARY KEY,
    project_id    TEXT NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    task_id       TEXT REFERENCES ai_tasks(id) ON DELETE CASCADE,
    action_type   TEXT NOT NULL,
    action_hash   TEXT NOT NULL,
    payload_json  TEXT NOT NULL DEFAULT '{}',
    risk          TEXT NOT NULL DEFAULT 'high' CHECK (risk IN ('low', 'medium', 'high')),
    status        TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'approved', 'denied', 'expired')),
    requested_at  TEXT NOT NULL,
    decided_at    TEXT,
    decided_note  TEXT NOT NULL DEFAULT '',
    expires_at    TEXT NOT NULL
);
CREATE INDEX idx_approvals_project_status ON approvals(project_id, status);
CREATE INDEX idx_approvals_task ON approvals(task_id);

CREATE TABLE context_packs (
    id           TEXT PRIMARY KEY,
    project_id   TEXT NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    task_type    TEXT NOT NULL DEFAULT '',
    context_hash TEXT NOT NULL,
    context_json TEXT NOT NULL,
    tokens       INTEGER NOT NULL DEFAULT 0,
    packs        INTEGER NOT NULL DEFAULT 1 CHECK (packs >= 1),
    created_at   TEXT NOT NULL
);
CREATE INDEX idx_context_packs_project ON context_packs(project_id, created_at);
