-- 0003_projects: multi-project, template, folder workspace (PRD §8, §11.3).
CREATE TABLE project_templates (
    id           TEXT PRIMARY KEY,
    template_key TEXT NOT NULL UNIQUE,
    name         TEXT NOT NULL,
    description  TEXT NOT NULL DEFAULT '',
    kind         TEXT NOT NULL CHECK (kind IN ('builtin', 'user')),
    content_json TEXT NOT NULL DEFAULT '{}',
    created_at   TEXT NOT NULL,
    updated_at   TEXT NOT NULL
);

CREATE TABLE projects (
    id          TEXT PRIMARY KEY,
    user_id     TEXT REFERENCES users(id) ON DELETE SET NULL,
    name        TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    status      TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'archived')),
    template_id TEXT REFERENCES project_templates(id) ON DELETE SET NULL,
    deleted_at  TEXT,
    created_at  TEXT NOT NULL,
    updated_at  TEXT NOT NULL
);
CREATE INDEX idx_projects_status ON projects(status, deleted_at);
CREATE INDEX idx_projects_user ON projects(user_id);
CREATE INDEX idx_projects_template ON projects(template_id);

CREATE TABLE project_settings (
    id          TEXT PRIMARY KEY,
    project_id  TEXT NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    key         TEXT NOT NULL,
    value_json  TEXT NOT NULL,
    updated_at  TEXT NOT NULL,
    UNIQUE (project_id, key)
);

CREATE TABLE project_folders (
    id         TEXT PRIMARY KEY,
    project_id TEXT NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    path       TEXT NOT NULL,
    kind       TEXT NOT NULL CHECK (kind IN ('created', 'connected')),
    is_active  INTEGER NOT NULL DEFAULT 1 CHECK (is_active IN (0, 1)),
    is_network INTEGER NOT NULL DEFAULT 0 CHECK (is_network IN (0, 1)),
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL
);
CREATE INDEX idx_project_folders_project ON project_folders(project_id, is_active);
-- Maksimal satu folder aktif per proyek.
CREATE UNIQUE INDEX idx_project_folders_one_active ON project_folders(project_id) WHERE is_active = 1;
