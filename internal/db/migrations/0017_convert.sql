-- 0017: Convert proyek lama — konversi, langkah analisis, dan pointer sumber.

CREATE TABLE project_conversions (
    id            TEXT PRIMARY KEY,
    project_id    TEXT NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    source_kind   TEXT NOT NULL CHECK (source_kind IN ('clone', 'copy', 'existing')),
    source_ref    TEXT NOT NULL DEFAULT '',
    source_branch TEXT NOT NULL DEFAULT '',
    target_path   TEXT NOT NULL DEFAULT '',
    status        TEXT NOT NULL CHECK (status IN
                    ('preparing', 'ready', 'analyzing', 'completed', 'partial', 'failed', 'cancelled')),
    started_at    TEXT NOT NULL,
    finished_at   TEXT NOT NULL DEFAULT '',
    created_at    TEXT NOT NULL,
    updated_at    TEXT NOT NULL
);
CREATE INDEX idx_project_conversions_project ON project_conversions(project_id, created_at);

CREATE TABLE convert_steps (
    id            TEXT PRIMARY KEY,
    conversion_id TEXT NOT NULL REFERENCES project_conversions(id) ON DELETE CASCADE,
    project_id    TEXT NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    step          TEXT NOT NULL CHECK (step IN
                    ('workspace', 'stack', 'idea', 'arch_decisions', 'arch_structure',
                     'arch_db', 'design', 'uiux', 'backend')),
    position      INTEGER NOT NULL,
    status        TEXT NOT NULL CHECK (status IN
                    ('pending', 'running', 'done', 'failed', 'skipped', 'cancelled')),
    summary       TEXT NOT NULL DEFAULT '',
    error_code    TEXT NOT NULL DEFAULT '',
    error_message TEXT NOT NULL DEFAULT '',
    started_at    TEXT NOT NULL DEFAULT '',
    finished_at   TEXT NOT NULL DEFAULT '',
    UNIQUE (conversion_id, step)
);
CREATE INDEX idx_convert_steps_project ON convert_steps(project_id, conversion_id, position);

CREATE TABLE source_pointers (
    id            TEXT PRIMARY KEY,
    project_id    TEXT NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    conversion_id TEXT NOT NULL REFERENCES project_conversions(id) ON DELETE CASCADE,
    module        TEXT NOT NULL CHECK (module IN ('idea', 'architecture', 'design', 'uiux', 'backend')),
    entity_type   TEXT NOT NULL,
    entity_id     TEXT NOT NULL,
    rel_path      TEXT NOT NULL,
    line_start    INTEGER NOT NULL DEFAULT 0 CHECK (line_start >= 0),
    line_end      INTEGER NOT NULL DEFAULT 0 CHECK (line_end >= 0),
    symbol        TEXT NOT NULL DEFAULT '',
    note          TEXT NOT NULL DEFAULT '',
    created_at    TEXT NOT NULL
);
CREATE INDEX idx_source_pointers_entity ON source_pointers(project_id, module, entity_id);
CREATE INDEX idx_source_pointers_conversion ON source_pointers(conversion_id);
CREATE UNIQUE INDEX idx_source_pointers_unique
    ON source_pointers(project_id, conversion_id, entity_type, entity_id, rel_path, line_start, symbol);
