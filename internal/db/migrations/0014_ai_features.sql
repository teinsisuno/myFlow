-- 0014_ai_features: usulan AI (proposal) untuk menu 2–5 dan AI fix workflow
-- (PRD §4.3–§4.7, §5.3, §14.3). Setiap output AI tervalidasi disimpan sebagai
-- usulan pending sampai pengguna menyetujui/menolak; hanya usulan approved
-- yang diterapkan ke data resmi.
CREATE TABLE ai_proposals (
    id              TEXT PRIMARY KEY,
    project_id      TEXT NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    task_id         TEXT REFERENCES ai_tasks(id) ON DELETE SET NULL,
    proposal_type   TEXT NOT NULL,
    schema_name     TEXT NOT NULL,
    source_ref      TEXT NOT NULL DEFAULT '',
    title           TEXT NOT NULL DEFAULT '',
    payload_json    TEXT NOT NULL,
    raw_output      TEXT NOT NULL DEFAULT '',
    status          TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'approved', 'rejected')),
    created_at      TEXT NOT NULL,
    decided_at      TEXT,
    decided_note    TEXT NOT NULL DEFAULT '',
    applied_summary TEXT NOT NULL DEFAULT ''
);
CREATE INDEX idx_ai_proposals_project_status ON ai_proposals(project_id, status);
CREATE INDEX idx_ai_proposals_project_type ON ai_proposals(project_id, proposal_type);
CREATE INDEX idx_ai_proposals_task ON ai_proposals(task_id);
