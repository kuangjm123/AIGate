-- 0003_auth_sessions.sql：refresh token 会话链。
-- 一次登录创建一条链（family_id）；每次刷新把旧行标记 rotated_at，插入新行。
-- 只存 refresh token 的 SHA-256，不存明文。

CREATE TABLE auth_sessions (
    id                   TEXT PRIMARY KEY,
    family_id            TEXT NOT NULL,
    parent_id            TEXT REFERENCES auth_sessions (id),
    user_id              TEXT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    token_hash           TEXT NOT NULL UNIQUE,
    expires_at           TIMESTAMPTZ NOT NULL,
    absolute_expires_at  TIMESTAMPTZ NOT NULL,
    rotated_at           TIMESTAMPTZ,
    revoked_at           TIMESTAMPTZ,
    user_agent           TEXT NOT NULL DEFAULT '',
    ip                   INET,
    created_at           TIMESTAMPTZ NOT NULL DEFAULT now(),
    last_seen_at         TIMESTAMPTZ
);

CREATE INDEX auth_sessions_family ON auth_sessions (family_id);
CREATE INDEX auth_sessions_user ON auth_sessions (user_id);
