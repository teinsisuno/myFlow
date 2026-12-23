-- 0011_versioning: snapshot spesifikasi proyek, perubahan versi, audit log (PRD §8.3, §9.3, §14.4).
CREATE TABLE project_snapshots (
    id            TEXT PRIMARY KEY,
    project_id    TEXT NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    note          TEXT NOT NULL DEFAULT '',
    author        TEXT NOT NULL DEFAULT 'user',
    app_version   TEXT NOT NULL DEFAULT '',
    hash          TEXT NOT NULL DEFAULT '',
    snapshot_json TEXT NOT NULL DEFAULT '{}',
    created_at    TEXT NOT NULL
);
CREATE INDEX idx_project_snapshots_project ON project_snapshots(project_id, created_at);

CREATE TABLE version_changes (
    id               TEXT PRIMARY KEY,
    project_id       TEXT NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    from_snapshot_id TEXT REFERENCES project_snapshots(id) ON DELETE SET NULL,
    to_snapshot_id   TEXT REFERENCES project_snapshots(id) ON DELETE SET NULL,
    entity_type      TEXT NOT NULL,
    entity_id        TEXT NOT NULL,
    change_type      TEXT NOT NULL CHECK (change_type IN ('added', 'removed', 'changed')),
    summary          TEXT NOT NULL DEFAULT '',
    details_json     TEXT NOT NULL DEFAULT '{}',
    created_at       TEXT NOT NULL
);
CREATE INDEX idx_version_changes_project ON version_changes(project_id, created_at);
CREATE INDEX idx_version_changes_from_snapshot ON version_changes(from_snapshot_id);
CREATE INDEX idx_version_changes_to_snapshot ON version_changes(to_snapshot_id);

-- project_id NULL = entri global atau proyek sudah di-purge (log dipertahankan).
CREATE TABLE audit_logs (
    id           TEXT PRIMARY KEY,
    project_id   TEXT REFERENCES projects(id) ON DELETE SET NULL,
    actor        TEXT NOT NULL DEFAULT 'user',
    action       TEXT NOT NULL,
    entity_type  TEXT NOT NULL DEFAULT '',
    entity_id    TEXT NOT NULL DEFAULT '',
    details_json TEXT NOT NULL DEFAULT '{}',
    created_at   TEXT NOT NULL
);
CREATE INDEX idx_audit_logs_project ON audit_logs(project_id, created_at);
CREATE INDEX idx_audit_logs_action ON audit_logs(action);
