-- 0016_architecture_documents: dokumen arsitektur berversi per tab
-- (Keputusan, Struktur Folder & Modul, Diagram DB) + chat revisi per tab.

CREATE TABLE architecture_documents (
    id           TEXT PRIMARY KEY,
    project_id   TEXT NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    tab          TEXT NOT NULL CHECK (tab IN ('decisions', 'structure', 'db_diagram')),
    version      INTEGER NOT NULL DEFAULT 1 CHECK (version >= 1),
    revision_seq INTEGER NOT NULL DEFAULT 0 CHECK (revision_seq >= 0),
    status       TEXT NOT NULL DEFAULT 'draft' CHECK (status IN ('draft', 'final')),
    content_json TEXT NOT NULL DEFAULT '{}',
    created_at   TEXT NOT NULL,
    updated_at   TEXT NOT NULL,
    approved_at  TEXT,
    UNIQUE (project_id, tab)
);

-- Snapshot hanya dibuat saat dokumen menjadi final.
CREATE TABLE architecture_document_versions (
    id           TEXT PRIMARY KEY,
    document_id  TEXT NOT NULL REFERENCES architecture_documents(id) ON DELETE CASCADE,
    version      INTEGER NOT NULL CHECK (version >= 1),
    content_json TEXT NOT NULL,
    approved_at  TEXT NOT NULL,
    UNIQUE (document_id, version)
);

CREATE TABLE architecture_document_messages (
    id          TEXT PRIMARY KEY,
    document_id TEXT NOT NULL REFERENCES architecture_documents(id) ON DELETE CASCADE,
    role        TEXT NOT NULL CHECK (role IN ('user', 'assistant')),
    content     TEXT NOT NULL,
    meta_json   TEXT NOT NULL DEFAULT '{}',
    created_at  TEXT NOT NULL
);
CREATE INDEX idx_arch_doc_messages_doc ON architecture_document_messages(document_id, created_at);

-- Penanda baris milik dokumen. Baris dengan doc_key='' tetap milik API lama.
ALTER TABLE architecture_decisions ADD COLUMN doc_key TEXT NOT NULL DEFAULT '';
ALTER TABLE architecture_modules ADD COLUMN doc_key TEXT NOT NULL DEFAULT '';
ALTER TABLE architecture_modules ADD COLUMN folder_path TEXT NOT NULL DEFAULT '';
ALTER TABLE architecture_diagrams ADD COLUMN doc_key TEXT NOT NULL DEFAULT '';

CREATE UNIQUE INDEX idx_arch_decisions_doc_key
    ON architecture_decisions(project_id, doc_key) WHERE doc_key <> '';
CREATE UNIQUE INDEX idx_arch_modules_doc_key
    ON architecture_modules(project_id, doc_key) WHERE doc_key <> '';
CREATE UNIQUE INDEX idx_arch_diagrams_doc_key
    ON architecture_diagrams(project_id, doc_key) WHERE doc_key <> '';
