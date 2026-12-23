-- 0007_uiux: halaman, node registry (data-myflow-id), relasi, interaksi, state, versi (PRD §4.6, §6).
CREATE TABLE ui_pages (
    id                   TEXT PRIMARY KEY,
    project_id           TEXT NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    name                 TEXT NOT NULL,
    route                TEXT NOT NULL DEFAULT '',
    description          TEXT NOT NULL DEFAULT '',
    layout_json          TEXT NOT NULL DEFAULT '{}',
    ux_flow_json         TEXT NOT NULL DEFAULT '[]',
    responsive_rules_json TEXT NOT NULL DEFAULT '{}',
    html                 TEXT NOT NULL DEFAULT '',
    version              INTEGER NOT NULL DEFAULT 1 CHECK (version >= 1),
    created_at           TEXT NOT NULL,
    updated_at           TEXT NOT NULL
);
CREATE INDEX idx_ui_pages_project ON ui_pages(project_id);
-- Route unik per proyek untuk route non-kosong (halaman draft boleh route kosong).
CREATE UNIQUE INDEX idx_ui_pages_project_route ON ui_pages(project_id, route) WHERE route <> '';

CREATE TABLE ui_nodes (
    id               TEXT PRIMARY KEY,
    project_id       TEXT NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    page_id          TEXT NOT NULL REFERENCES ui_pages(id) ON DELETE CASCADE,
    node_key         TEXT NOT NULL,
    tag              TEXT NOT NULL DEFAULT 'div',
    label            TEXT NOT NULL DEFAULT '',
    parent_id        TEXT REFERENCES ui_nodes(id) ON DELETE SET NULL,
    classes          TEXT NOT NULL DEFAULT '',
    tailwind_classes TEXT NOT NULL DEFAULT '',
    position_json    TEXT NOT NULL DEFAULT '{}',
    spec_json        TEXT NOT NULL DEFAULT '{}',
    created_at       TEXT NOT NULL,
    updated_at       TEXT NOT NULL,
    UNIQUE (project_id, node_key)
);
CREATE INDEX idx_ui_nodes_page ON ui_nodes(page_id);
CREATE INDEX idx_ui_nodes_parent ON ui_nodes(parent_id);

CREATE TABLE ui_node_relationships (
    id           TEXT PRIMARY KEY,
    project_id   TEXT NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    from_node_id TEXT NOT NULL REFERENCES ui_nodes(id) ON DELETE CASCADE,
    to_node_id   TEXT NOT NULL REFERENCES ui_nodes(id) ON DELETE CASCADE,
    relation     TEXT NOT NULL DEFAULT 'sibling' CHECK (relation IN ('parent_child', 'sibling', 'triggers', 'navigates_to')),
    created_at   TEXT NOT NULL,
    UNIQUE (from_node_id, to_node_id, relation)
);
CREATE INDEX idx_ui_node_relationships_project ON ui_node_relationships(project_id);
CREATE INDEX idx_ui_node_relationships_to ON ui_node_relationships(to_node_id);

CREATE TABLE ui_interactions (
    id          TEXT PRIMARY KEY,
    project_id  TEXT NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    node_id     TEXT NOT NULL REFERENCES ui_nodes(id) ON DELETE CASCADE,
    event       TEXT NOT NULL,
    effect_type TEXT NOT NULL,
    target      TEXT NOT NULL DEFAULT '',
    spec_json   TEXT NOT NULL DEFAULT '{}',
    created_at  TEXT NOT NULL,
    updated_at  TEXT NOT NULL
);
CREATE INDEX idx_ui_interactions_node ON ui_interactions(node_id);
CREATE INDEX idx_ui_interactions_project ON ui_interactions(project_id);

CREATE TABLE ui_states (
    id         TEXT PRIMARY KEY,
    project_id TEXT NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    node_id    TEXT NOT NULL REFERENCES ui_nodes(id) ON DELETE CASCADE,
    state      TEXT NOT NULL CHECK (state IN ('default', 'hover', 'focus', 'active', 'disabled', 'loading', 'empty', 'success', 'error')),
    spec_json  TEXT NOT NULL DEFAULT '{}',
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL,
    UNIQUE (node_id, state)
);
CREATE INDEX idx_ui_states_project ON ui_states(project_id);

CREATE TABLE ui_versions (
    id          TEXT PRIMARY KEY,
    project_id  TEXT NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    page_id     TEXT NOT NULL REFERENCES ui_pages(id) ON DELETE CASCADE,
    version     INTEGER NOT NULL CHECK (version >= 1),
    html        TEXT NOT NULL,
    nodes_json  TEXT NOT NULL DEFAULT '[]',
    note        TEXT NOT NULL DEFAULT '',
    author      TEXT NOT NULL DEFAULT 'user',
    created_at  TEXT NOT NULL,
    UNIQUE (page_id, version)
);
CREATE INDEX idx_ui_versions_page ON ui_versions(page_id, version);
CREATE INDEX idx_ui_versions_project ON ui_versions(project_id);
