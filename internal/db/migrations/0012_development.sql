-- 0012_development: Git cache, debug logs, test runs & results (PRD §9, §13).
CREATE TABLE git_repositories (
    id             TEXT PRIMARY KEY,
    project_id     TEXT NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    path           TEXT NOT NULL,
    current_branch TEXT NOT NULL DEFAULT '',
    last_synced_at TEXT,
    created_at     TEXT NOT NULL,
    updated_at     TEXT NOT NULL,
    UNIQUE (project_id, path)
);

CREATE TABLE git_branches (
    id         TEXT PRIMARY KEY,
    project_id TEXT NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    repo_id    TEXT NOT NULL REFERENCES git_repositories(id) ON DELETE CASCADE,
    name       TEXT NOT NULL,
    is_current INTEGER NOT NULL DEFAULT 0 CHECK (is_current IN (0, 1)),
    created_at TEXT NOT NULL,
    UNIQUE (repo_id, name)
);
CREATE INDEX idx_git_branches_project ON git_branches(project_id);

CREATE TABLE git_commits (
    id           TEXT PRIMARY KEY,
    project_id   TEXT NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    repo_id      TEXT NOT NULL REFERENCES git_repositories(id) ON DELETE CASCADE,
    commit_hash  TEXT NOT NULL,
    branch       TEXT NOT NULL DEFAULT '',
    author       TEXT NOT NULL DEFAULT '',
    message      TEXT NOT NULL DEFAULT '',
    committed_at TEXT NOT NULL,
    created_at   TEXT NOT NULL,
    UNIQUE (repo_id, commit_hash)
);
CREATE INDEX idx_git_commits_project ON git_commits(project_id);

CREATE TABLE debug_logs (
    id                TEXT PRIMARY KEY,
    project_id        TEXT NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    page_id           TEXT REFERENCES ui_pages(id) ON DELETE SET NULL,
    node_key          TEXT NOT NULL DEFAULT '',
    task_id           TEXT REFERENCES ai_tasks(id) ON DELETE SET NULL,
    severity          TEXT NOT NULL DEFAULT 'error' CHECK (severity IN ('error', 'warning', 'info')),
    source            TEXT NOT NULL DEFAULT 'canvas' CHECK (source IN ('canvas', 'backend', 'ai', 'api', 'test', 'app')),
    message           TEXT NOT NULL,
    stack_trace       TEXT NOT NULL DEFAULT '',
    meta_json         TEXT NOT NULL DEFAULT '{}',
    resolution_status TEXT NOT NULL DEFAULT 'open' CHECK (resolution_status IN ('open', 'resolved', 'ignored')),
    occurrences       INTEGER NOT NULL DEFAULT 1 CHECK (occurrences >= 1),
    created_at        TEXT NOT NULL,
    updated_at        TEXT NOT NULL,
    resolved_at       TEXT
);
CREATE INDEX idx_debug_logs_project_status ON debug_logs(project_id, resolution_status);
CREATE INDEX idx_debug_logs_node ON debug_logs(project_id, node_key);
CREATE INDEX idx_debug_logs_page ON debug_logs(page_id);
CREATE INDEX idx_debug_logs_task ON debug_logs(task_id);

CREATE TABLE test_runs (
    id            TEXT PRIMARY KEY,
    project_id    TEXT NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    task_id       TEXT REFERENCES ai_tasks(id) ON DELETE SET NULL,
    kind          TEXT NOT NULL DEFAULT 'endpoint' CHECK (kind IN ('endpoint', 'unit', 'integration', 'e2e', 'build', 'lint', 'other')),
    target        TEXT NOT NULL DEFAULT '',
    status        TEXT NOT NULL DEFAULT 'running' CHECK (status IN ('running', 'passed', 'failed', 'error')),
    started_at    TEXT NOT NULL,
    finished_at   TEXT,
    duration_ms   INTEGER NOT NULL DEFAULT 0,
    summary_json  TEXT NOT NULL DEFAULT '{}'
);
CREATE INDEX idx_test_runs_project ON test_runs(project_id, started_at);
CREATE INDEX idx_test_runs_task ON test_runs(task_id);

CREATE TABLE test_results (
    id          TEXT PRIMARY KEY,
    project_id  TEXT NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    run_id      TEXT NOT NULL REFERENCES test_runs(id) ON DELETE CASCADE,
    name        TEXT NOT NULL,
    status      TEXT NOT NULL DEFAULT 'passed' CHECK (status IN ('passed', 'failed', 'error', 'skipped')),
    message     TEXT NOT NULL DEFAULT '',
    duration_ms INTEGER NOT NULL DEFAULT 0,
    details_json TEXT NOT NULL DEFAULT '{}'
);
CREATE INDEX idx_test_results_run ON test_results(run_id);
CREATE INDEX idx_test_results_project ON test_results(project_id);
