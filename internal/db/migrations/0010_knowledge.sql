-- 0010_knowledge: knowledge index + FTS5 + file index (PRD §5.1).
CREATE TABLE knowledge_index (
    id          TEXT PRIMARY KEY,
    project_id  TEXT NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    entity_type TEXT NOT NULL,
    entity_id   TEXT NOT NULL,
    title       TEXT NOT NULL DEFAULT '',
    body        TEXT NOT NULL DEFAULT '',
    updated_at  TEXT NOT NULL,
    UNIQUE (project_id, entity_type, entity_id)
);
CREATE INDEX idx_knowledge_index_project ON knowledge_index(project_id);

-- FTS5 external-content table; tersinkron lewat trigger di bawah.
CREATE VIRTUAL TABLE knowledge_fts USING fts5(
    title,
    body,
    content='knowledge_index',
    tokenize='unicode61'
);

CREATE TRIGGER knowledge_index_ai AFTER INSERT ON knowledge_index BEGIN
    INSERT INTO knowledge_fts(rowid, title, body) VALUES (new.rowid, new.title, new.body);
END;

CREATE TRIGGER knowledge_index_ad AFTER DELETE ON knowledge_index BEGIN
    INSERT INTO knowledge_fts(knowledge_fts, rowid, title, body) VALUES ('delete', old.rowid, old.title, old.body);
END;

CREATE TRIGGER knowledge_index_au AFTER UPDATE ON knowledge_index BEGIN
    INSERT INTO knowledge_fts(knowledge_fts, rowid, title, body) VALUES ('delete', old.rowid, old.title, old.body);
    INSERT INTO knowledge_fts(rowid, title, body) VALUES (new.rowid, new.title, new.body);
END;

CREATE TABLE file_index (
    id         TEXT PRIMARY KEY,
    project_id TEXT NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    rel_path   TEXT NOT NULL,
    sha256     TEXT NOT NULL,
    size_bytes INTEGER NOT NULL DEFAULT 0,
    language   TEXT NOT NULL DEFAULT '',
    indexed_at TEXT NOT NULL,
    UNIQUE (project_id, rel_path)
);
