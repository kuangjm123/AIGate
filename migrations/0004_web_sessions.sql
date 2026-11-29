-- 0004_web_sessions.sql：控制台 Cookie 会话。
-- 浏览器只持有会话令牌，库中只存 SHA-256。

CREATE TABLE web_sessions (
    id                   TEXT PRIMARY KEY,
    user_id              TEXT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    token_hash           TEXT NOT NULL UNIQUE,
    expires_at           TIMESTAMPTZ NOT NULL,
    absolute_expires_at  TIMESTAMPTZ NOT NULL,
    revoked_at           TIMESTAMPTZ,
    user_agent           TEXT NOT NULL DEFAULT '',
    ip                   INET,
    created_at           TIMESTAMPTZ NOT NULL DEFAULT now(),
    last_seen_at         TIMESTAMPTZ
);

CREATE INDEX web_sessions_user ON web_sessions (user_id);
