-- 0006_design: design tokens, komponen, versi komponen (PRD §4.5).
CREATE TABLE design_tokens (
    id         TEXT PRIMARY KEY,
    project_id TEXT NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    category   TEXT NOT NULL CHECK (category IN ('color', 'typography', 'spacing', 'radius', 'shadow', 'breakpoint', 'layout')),
    token_key  TEXT NOT NULL,
    value      TEXT NOT NULL,
    notes      TEXT NOT NULL DEFAULT '',
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL,
    UNIQUE (project_id, token_key)
);
CREATE INDEX idx_design_tokens_project_category ON design_tokens(project_id, category);

CREATE TABLE design_components (
    id               TEXT PRIMARY KEY,
    project_id       TEXT NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    component_key    TEXT NOT NULL,
    name             TEXT NOT NULL,
    category         TEXT NOT NULL CHECK (category IN ('button', 'input', 'card', 'table', 'modal', 'dropdown', 'navigation', 'form', 'feedback', 'other')),
    description      TEXT NOT NULL DEFAULT '',
    html_template    TEXT NOT NULL DEFAULT '',
    css              TEXT NOT NULL DEFAULT '',
    tailwind_classes TEXT NOT NULL DEFAULT '',
    spec_json        TEXT NOT NULL DEFAULT '{}',
    version          INTEGER NOT NULL DEFAULT 1 CHECK (version >= 1),
    created_at       TEXT NOT NULL,
    updated_at       TEXT NOT NULL,
    UNIQUE (project_id, component_key)
);

CREATE TABLE component_versions (
    id            TEXT PRIMARY KEY,
    project_id    TEXT NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    component_id  TEXT NOT NULL REFERENCES design_components(id) ON DELETE CASCADE,
    version       INTEGER NOT NULL CHECK (version >= 1),
    snapshot_json TEXT NOT NULL,
    note          TEXT NOT NULL DEFAULT '',
    author        TEXT NOT NULL DEFAULT 'user',
    created_at    TEXT NOT NULL,
    UNIQUE (component_id, version)
);
CREATE INDEX idx_component_versions_component ON component_versions(component_id, version);
CREATE INDEX idx_component_versions_project ON component_versions(project_id, component_id);
