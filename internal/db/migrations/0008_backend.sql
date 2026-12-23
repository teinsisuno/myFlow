-- 0008_backend: API registry, backend bindings, database mapping, validasi (PRD §4.7).
CREATE TABLE api_endpoints (
    id             TEXT PRIMARY KEY,
    project_id     TEXT NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    method         TEXT NOT NULL CHECK (method IN ('GET', 'POST', 'PUT', 'PATCH', 'DELETE')),
    route          TEXT NOT NULL,
    summary        TEXT NOT NULL DEFAULT '',
    description    TEXT NOT NULL DEFAULT '',
    auth_rules_json TEXT NOT NULL DEFAULT '{}',
    status         TEXT NOT NULL DEFAULT 'draft' CHECK (status IN ('draft', 'locked')),
    version        INTEGER NOT NULL DEFAULT 1 CHECK (version >= 1),
    created_at     TEXT NOT NULL,
    updated_at     TEXT NOT NULL,
    UNIQUE (project_id, method, route)
);

CREATE TABLE database_schemas (
    id          TEXT PRIMARY KEY,
    project_id  TEXT NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    table_name  TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    created_at  TEXT NOT NULL,
    updated_at  TEXT NOT NULL,
    UNIQUE (project_id, table_name)
);

CREATE TABLE database_columns (
    id          TEXT PRIMARY KEY,
    project_id  TEXT NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    schema_id   TEXT NOT NULL REFERENCES database_schemas(id) ON DELETE CASCADE,
    column_name TEXT NOT NULL,
    data_type   TEXT NOT NULL DEFAULT 'TEXT',
    nullable    INTEGER NOT NULL DEFAULT 1 CHECK (nullable IN (0, 1)),
    is_locked   INTEGER NOT NULL DEFAULT 0 CHECK (is_locked IN (0, 1)),
    notes       TEXT NOT NULL DEFAULT '',
    position    INTEGER NOT NULL DEFAULT 0,
    created_at  TEXT NOT NULL,
    updated_at  TEXT NOT NULL,
    UNIQUE (schema_id, column_name)
);
CREATE INDEX idx_database_columns_project ON database_columns(project_id);

CREATE TABLE backend_bindings (
    id                   TEXT PRIMARY KEY,
    project_id           TEXT NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    node_id              TEXT NOT NULL REFERENCES ui_nodes(id) ON DELETE CASCADE,
    endpoint_id          TEXT REFERENCES api_endpoints(id) ON DELETE SET NULL,
    request_schema_json  TEXT NOT NULL DEFAULT '{}',
    response_schema_json TEXT NOT NULL DEFAULT '{}',
    db_mapping_json      TEXT NOT NULL DEFAULT '{}',
    validation_json      TEXT NOT NULL DEFAULT '[]',
    error_handling_json  TEXT NOT NULL DEFAULT '{}',
    status               TEXT NOT NULL DEFAULT 'draft' CHECK (status IN ('draft', 'locked')),
    version              INTEGER NOT NULL DEFAULT 1 CHECK (version >= 1),
    created_at           TEXT NOT NULL,
    updated_at           TEXT NOT NULL
);
CREATE INDEX idx_backend_bindings_node ON backend_bindings(node_id);
CREATE INDEX idx_backend_bindings_endpoint ON backend_bindings(endpoint_id);
CREATE INDEX idx_backend_bindings_project ON backend_bindings(project_id);

CREATE TABLE validation_rules (
    id          TEXT PRIMARY KEY,
    project_id  TEXT NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    binding_id  TEXT REFERENCES backend_bindings(id) ON DELETE CASCADE,
    endpoint_id TEXT REFERENCES api_endpoints(id) ON DELETE CASCADE,
    field       TEXT NOT NULL,
    rule        TEXT NOT NULL,
    value       TEXT NOT NULL DEFAULT '',
    message     TEXT NOT NULL DEFAULT '',
    created_at  TEXT NOT NULL,
    updated_at  TEXT NOT NULL
);
CREATE INDEX idx_validation_rules_binding ON validation_rules(binding_id);
CREATE INDEX idx_validation_rules_endpoint ON validation_rules(endpoint_id);
CREATE INDEX idx_validation_rules_project ON validation_rules(project_id);

CREATE TABLE response_schemas (
    id          TEXT PRIMARY KEY,
    project_id  TEXT NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    endpoint_id TEXT REFERENCES api_endpoints(id) ON DELETE CASCADE,
    binding_id  TEXT REFERENCES backend_bindings(id) ON DELETE CASCADE,
    name        TEXT NOT NULL,
    schema_json TEXT NOT NULL DEFAULT '{}',
    created_at  TEXT NOT NULL,
    updated_at  TEXT NOT NULL
);
CREATE INDEX idx_response_schemas_endpoint ON response_schemas(endpoint_id);
CREATE INDEX idx_response_schemas_binding ON response_schemas(binding_id);
CREATE INDEX idx_response_schemas_project ON response_schemas(project_id);
