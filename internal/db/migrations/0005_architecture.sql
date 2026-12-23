-- 0005_architecture: chat diskusi arsitektur & decision registry (PRD §4.4, §5.1).
CREATE TABLE architecture_chats (
    id         TEXT PRIMARY KEY,
    project_id TEXT NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    -- session_id merujuk ai_sessions.id (tabel dibuat di 0009); tanpa FK agar urutan migrasi bebas.
    session_id TEXT NOT NULL DEFAULT '',
    role       TEXT NOT NULL CHECK (role IN ('user', 'assistant', 'system')),
    content    TEXT NOT NULL,
    meta_json  TEXT NOT NULL DEFAULT '{}',
    created_at TEXT NOT NULL
);
CREATE INDEX idx_architecture_chats_project ON architecture_chats(project_id, created_at);

CREATE TABLE architecture_decisions (
    id               TEXT PRIMARY KEY,
    project_id       TEXT NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    decision_code    TEXT NOT NULL,
    title            TEXT NOT NULL,
    description      TEXT NOT NULL DEFAULT '',
    rationale        TEXT NOT NULL DEFAULT '',
    alternatives_json TEXT NOT NULL DEFAULT '[]',
    status           TEXT NOT NULL DEFAULT 'draft' CHECK (status IN ('draft', 'approved', 'locked', 'superseded')),
    version          INTEGER NOT NULL DEFAULT 1 CHECK (version >= 1),
    created_at       TEXT NOT NULL,
    updated_at       TEXT NOT NULL,
    approved_at      TEXT,
    locked_at        TEXT,
    UNIQUE (project_id, decision_code)
);
CREATE INDEX idx_architecture_decisions_project_status ON architecture_decisions(project_id, status);

CREATE TABLE architecture_modules (
    id             TEXT PRIMARY KEY,
    project_id     TEXT NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    name           TEXT NOT NULL,
    description    TEXT NOT NULL DEFAULT '',
    responsibility TEXT NOT NULL DEFAULT '',
    depends_on_json TEXT NOT NULL DEFAULT '[]',
    created_at     TEXT NOT NULL,
    updated_at     TEXT NOT NULL,
    UNIQUE (project_id, name)
);

CREATE TABLE architecture_diagrams (
    id         TEXT PRIMARY KEY,
    project_id TEXT NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    title      TEXT NOT NULL,
    kind       TEXT NOT NULL DEFAULT 'mermaid' CHECK (kind IN ('mermaid', 'json')),
    source     TEXT NOT NULL,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL
);
CREATE INDEX idx_architecture_diagrams_project ON architecture_diagrams(project_id);
