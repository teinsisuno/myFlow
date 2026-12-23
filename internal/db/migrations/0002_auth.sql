-- 0002_auth: autentikasi lokal & sesi (PRD §11.3, §13).
CREATE TABLE users (
    id            TEXT PRIMARY KEY,
    username      TEXT NOT NULL COLLATE NOCASE UNIQUE,
    password_hash TEXT NOT NULL,
    created_at    TEXT NOT NULL,
    updated_at    TEXT NOT NULL
);

CREATE TABLE user_sessions (
    id           TEXT PRIMARY KEY,
    user_id      TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    token_hash   TEXT NOT NULL UNIQUE,
    created_at   TEXT NOT NULL,
    expires_at   TEXT NOT NULL,
    last_seen_at TEXT NOT NULL,
    revoked_at   TEXT
);
CREATE INDEX idx_user_sessions_user ON user_sessions(user_id);

CREATE TABLE rate_limit_events (
    id         TEXT PRIMARY KEY,
    username   TEXT NOT NULL COLLATE NOCASE,
    event_type TEXT NOT NULL CHECK (event_type IN ('login_failed', 'login_locked')),
    created_at TEXT NOT NULL
);
CREATE INDEX idx_rate_limit_events_lookup ON rate_limit_events(username, created_at);
