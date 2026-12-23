-- 0013_integration: MCP server & permission, integrasi eksternal (PRD §10).
CREATE TABLE mcp_servers (
    id         TEXT PRIMARY KEY,
    name       TEXT NOT NULL UNIQUE,
    transport  TEXT NOT NULL DEFAULT 'http' CHECK (transport IN ('http', 'stdio')),
    host       TEXT NOT NULL DEFAULT '127.0.0.1',
    port       INTEGER NOT NULL DEFAULT 34115 CHECK (port BETWEEN 1 AND 65535),
    enabled    INTEGER NOT NULL DEFAULT 0 CHECK (enabled IN (0, 1)),
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL
);

CREATE TABLE mcp_permissions (
    id           TEXT PRIMARY KEY,
    server_id    TEXT NOT NULL REFERENCES mcp_servers(id) ON DELETE CASCADE,
    token_hash   TEXT NOT NULL UNIQUE,
    label        TEXT NOT NULL DEFAULT '',
    -- 'read' = hanya tool baca; 'write' = hanya tool tulis; 'read_write' = keduanya.
    scopes       TEXT NOT NULL DEFAULT 'read' CHECK (scopes IN ('read', 'write', 'read_write')),
    -- project_id NULL = berlaku untuk semua proyek.
    project_id   TEXT REFERENCES projects(id) ON DELETE CASCADE,
    revoked_at   TEXT,
    last_used_at TEXT,
    created_at   TEXT NOT NULL
);
CREATE INDEX idx_mcp_permissions_server ON mcp_permissions(server_id);
CREATE INDEX idx_mcp_permissions_project ON mcp_permissions(project_id);

CREATE TABLE external_integrations (
    id          TEXT PRIMARY KEY,
    project_id  TEXT REFERENCES projects(id) ON DELETE CASCADE,
    kind        TEXT NOT NULL,
    name        TEXT NOT NULL,
    config_json TEXT NOT NULL DEFAULT '{}',
    enabled     INTEGER NOT NULL DEFAULT 0 CHECK (enabled IN (0, 1)),
    created_at  TEXT NOT NULL,
    updated_at  TEXT NOT NULL
);
CREATE INDEX idx_external_integrations_project ON external_integrations(project_id);
