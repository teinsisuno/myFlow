-- 0015_ai_provider_opencode: tambah jenis provider AI 'opencode' (OpenCode
-- Console API inference — https://opencode.ai/docs/console/api/inference/).
-- SQLite tidak dapat mengubah CHECK constraint secara langsung sehingga tabel
-- ai_providers dibangun ulang. Marker "myflow:foreign_keys=off" membuat
-- migration runner mematikan foreign_keys sementara dan memverifikasi
-- PRAGMA foreign_key_check sebelum commit, sehingga DROP TABLE tidak memicu
-- ON DELETE CASCADE pada ai_models.
-- myflow:foreign_keys=off
CREATE TABLE ai_providers_new (
    id             TEXT PRIMARY KEY,
    kind           TEXT NOT NULL CHECK (kind IN ('openai', 'anthropic', 'deepseek', 'openrouter', 'ollama', 'openai_compatible', 'opencode')),
    name           TEXT NOT NULL,
    base_url       TEXT NOT NULL DEFAULT '',
    api_key_enc    BLOB,
    has_key        INTEGER NOT NULL DEFAULT 0 CHECK (has_key IN (0, 1)),
    extra_json     TEXT NOT NULL DEFAULT '{}',
    health_json    TEXT NOT NULL DEFAULT '{}',
    last_tested_at TEXT,
    created_at     TEXT NOT NULL,
    updated_at     TEXT NOT NULL,
    UNIQUE (kind, name)
);
INSERT INTO ai_providers_new (
    id, kind, name, base_url, api_key_enc, has_key, extra_json, health_json, last_tested_at, created_at, updated_at
)
SELECT id, kind, name, base_url, api_key_enc, has_key, extra_json, health_json, last_tested_at, created_at, updated_at
FROM ai_providers;
DROP TABLE ai_providers;
ALTER TABLE ai_providers_new RENAME TO ai_providers;
