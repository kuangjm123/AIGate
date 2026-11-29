-- 0001_init.sql：Hub 初始结构，对应 DESIGN.md §8。
-- 全局表：users、user_identities、price_catalog。
-- 其余表都带 tenant_id，启用 RLS，并通过组合外键保证子记录与父记录属于同一租户。
-- 应用侧在每个事务中执行：SET LOCAL app.tenant_id = '<tenant>'。

-- 不同团队
CREATE TABLE tenants (
    id          TEXT PRIMARY KEY,
    name        TEXT NOT NULL,
    slug        TEXT NOT NULL UNIQUE,
    plan        TEXT NOT NULL DEFAULT 'team' CHECK (plan IN ('team', 'enterprise')),
    region      TEXT NOT NULL DEFAULT 'default',
    status      TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'suspended', 'deleted')),
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- 全局身份（不带 tenant_id）。
CREATE TABLE users (
    id            TEXT PRIMARY KEY,
    email         TEXT NOT NULL UNIQUE,
    display_name  TEXT NOT NULL DEFAULT '',
    status        TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'disabled')),
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- 用户登录凭证
CREATE TABLE user_identities (
    id            TEXT PRIMARY KEY,
    user_id       TEXT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    issuer        TEXT NOT NULL,
    subject       TEXT NOT NULL,
    email_at_idp  TEXT,
    verified_at   TIMESTAMPTZ,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (issuer, subject)
);

CREATE TABLE idp_connections (
    id          TEXT PRIMARY KEY,
    tenant_id   TEXT NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    issuer      TEXT NOT NULL,
    client_id   TEXT NOT NULL,
    secret_ref  TEXT NOT NULL,
    status      TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'disabled')),
    UNIQUE (tenant_id, issuer),
    UNIQUE (tenant_id, id)
);

-- 团队x用户x角色
CREATE TABLE memberships (
    tenant_id   TEXT NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    user_id     TEXT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    role        TEXT NOT NULL CHECK (role IN ('owner', 'admin', 'member', 'billing', 'viewer')),
    status      TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'suspended')),
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (tenant_id, user_id)
);

CREATE TABLE invitations (
    id           TEXT PRIMARY KEY,
    tenant_id    TEXT NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    email        TEXT NOT NULL,
    role         TEXT NOT NULL CHECK (role IN ('owner', 'admin', 'member', 'billing', 'viewer')),
    token_hash   TEXT NOT NULL UNIQUE,
    expires_at   TIMESTAMPTZ NOT NULL,
    accepted_at  TIMESTAMPTZ,
    created_by   TEXT REFERENCES users (id),
    UNIQUE (tenant_id, id)
);

CREATE TABLE devices (
    id            TEXT PRIMARY KEY,
    tenant_id     TEXT NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    user_id       TEXT NOT NULL REFERENCES users (id),
    name          TEXT NOT NULL DEFAULT '',
    public_key    TEXT NOT NULL,
    os            TEXT NOT NULL DEFAULT '',
    arch          TEXT NOT NULL DEFAULT '',
    version       TEXT NOT NULL DEFAULT '',
    status        TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'revoked')),
    last_seen_at  TIMESTAMPTZ,
    revoked_at    TIMESTAMPTZ,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, id),
    UNIQUE (tenant_id, public_key)
);

CREATE TABLE pairing_codes (
    id                 TEXT PRIMARY KEY,
    tenant_id          TEXT NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    user_id            TEXT REFERENCES users (id),
    code_hash          TEXT NOT NULL UNIQUE,
    device_public_key  TEXT NOT NULL,
    device_name        TEXT NOT NULL DEFAULT '',
    os                 TEXT NOT NULL DEFAULT '',
    arch               TEXT NOT NULL DEFAULT '',
    expires_at         TIMESTAMPTZ NOT NULL,
    used_at            TIMESTAMPTZ,
    created_at         TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, id)
);

CREATE TABLE agent_profiles (
    id             TEXT PRIMARY KEY,
    tenant_id      TEXT NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    device_id      TEXT NOT NULL,
    agent_id       TEXT NOT NULL CHECK (agent_id IN ('claude-code', 'codex', 'gemini-cli', 'opencode')),
    desired_state  JSONB NOT NULL DEFAULT '{}'::jsonb,
    revision       BIGINT NOT NULL DEFAULT 1,
    status         TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'applied', 'drift', 'failed', 'unsupported')),
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, id),
    UNIQUE (tenant_id, device_id, agent_id),
    FOREIGN KEY (tenant_id, device_id) REFERENCES devices (tenant_id, id) ON DELETE CASCADE
);

CREATE TABLE providers (
    id          TEXT PRIMARY KEY,
    tenant_id   TEXT NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    type        TEXT NOT NULL CHECK (type IN ('anthropic', 'openai', 'openai_compatible')),
    name        TEXT NOT NULL,
    base_url    TEXT NOT NULL,
    config      JSONB NOT NULL DEFAULT '{}'::jsonb,
    status      TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'disabled')),
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, name),
    UNIQUE (tenant_id, id)
);

CREATE TABLE provider_credentials (
    id             TEXT PRIMARY KEY,
    tenant_id      TEXT NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    provider_id    TEXT NOT NULL,
    encrypted_dek  BYTEA NOT NULL,
    ciphertext     BYTEA NOT NULL,
    fingerprint    TEXT NOT NULL,
    status         TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'retired', 'revoked')),
    last_used_at   TIMESTAMPTZ,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, id),
    FOREIGN KEY (tenant_id, provider_id) REFERENCES providers (tenant_id, id) ON DELETE CASCADE
);

CREATE TABLE models (
    id              TEXT PRIMARY KEY,
    tenant_id       TEXT NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    alias           TEXT NOT NULL,
    provider_id     TEXT NOT NULL,
    upstream_model  TEXT NOT NULL,
    capabilities    JSONB NOT NULL DEFAULT '{}'::jsonb,
    status          TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'disabled')),
    UNIQUE (tenant_id, alias),
    UNIQUE (tenant_id, id),
    FOREIGN KEY (tenant_id, provider_id) REFERENCES providers (tenant_id, id) ON DELETE CASCADE
);

CREATE TABLE routes (
    id          TEXT PRIMARY KEY,
    tenant_id   TEXT NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    alias       TEXT NOT NULL,
    strategy    TEXT NOT NULL CHECK (strategy IN ('priority', 'weighted')),
    config      JSONB NOT NULL DEFAULT '{}'::jsonb,
    revision    BIGINT NOT NULL DEFAULT 1,
    UNIQUE (tenant_id, alias),
    UNIQUE (tenant_id, id)
);

CREATE TABLE route_targets (
    id          TEXT PRIMARY KEY,
    tenant_id   TEXT NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    route_id    TEXT NOT NULL,
    model_id    TEXT NOT NULL,
    weight      INTEGER NOT NULL DEFAULT 1 CHECK (weight >= 0),
    priority    INTEGER NOT NULL DEFAULT 0,
    FOREIGN KEY (tenant_id, route_id) REFERENCES routes (tenant_id, id) ON DELETE CASCADE,
    FOREIGN KEY (tenant_id, model_id) REFERENCES models (tenant_id, id) ON DELETE CASCADE
);

-- 只保存哈希，明文只在创建时返回一次。
CREATE TABLE client_keys (
    id          TEXT PRIMARY KEY,
    tenant_id   TEXT NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    name        TEXT NOT NULL,
    key_hash    TEXT NOT NULL UNIQUE,
    scopes      JSONB NOT NULL DEFAULT '[]'::jsonb,
    limits      JSONB NOT NULL DEFAULT '{}'::jsonb,
    expires_at  TIMESTAMPTZ,
    revoked_at  TIMESTAMPTZ,
    created_by  TEXT REFERENCES users (id),
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, id)
);

CREATE TABLE usage_events (
    id               TEXT PRIMARY KEY,
    tenant_id        TEXT NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    user_id          TEXT REFERENCES users (id),
    device_id        TEXT,
    client_key_id   TEXT,
    source           TEXT NOT NULL CHECK (source IN ('hub', 'local')),
    trust            TEXT NOT NULL CHECK (trust IN ('verified', 'self_reported')),
    provider_id      TEXT,
    model_alias      TEXT,
    upstream_model   TEXT,
    request_id       TEXT NOT NULL,
    idempotency_key  TEXT NOT NULL,
    input_tokens     BIGINT NOT NULL DEFAULT 0,
    output_tokens    BIGINT NOT NULL DEFAULT 0,
    cache_tokens     BIGINT NOT NULL DEFAULT 0,
    reasoning_tokens BIGINT NOT NULL DEFAULT 0,
    cost_micro_usd   BIGINT NOT NULL DEFAULT 0,
    latency_ms       BIGINT NOT NULL DEFAULT 0,
    status           TEXT NOT NULL,
    error_code       TEXT,
    started_at       TIMESTAMPTZ NOT NULL,
    finished_at      TIMESTAMPTZ NOT NULL,
    created_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, idempotency_key),
    CHECK ((source = 'hub' AND trust = 'verified') OR (source = 'local' AND trust = 'self_reported'))
);
CREATE INDEX usage_events_tenant_time ON usage_events (tenant_id, created_at);
CREATE INDEX usage_events_tenant_device ON usage_events (tenant_id, device_id, created_at);

CREATE TABLE usage_daily (
    tenant_id        TEXT NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    day              DATE NOT NULL,
    dimension        TEXT NOT NULL,
    dimension_value  TEXT NOT NULL,
    calls            BIGINT NOT NULL DEFAULT 0,
    tokens           BIGINT NOT NULL DEFAULT 0,
    cost_micro_usd   BIGINT NOT NULL DEFAULT 0,
    PRIMARY KEY (tenant_id, day, dimension, dimension_value)
);

CREATE TABLE budgets (
    id               TEXT PRIMARY KEY,
    tenant_id        TEXT NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    scope_type       TEXT NOT NULL CHECK (scope_type IN ('tenant', 'member', 'client_key', 'model', 'device')),
    scope_id         TEXT NOT NULL,
    period           TEXT NOT NULL CHECK (period IN ('day', 'month')),
    limit_micro_usd  BIGINT NOT NULL CHECK (limit_micro_usd >= 0),
    action           TEXT NOT NULL CHECK (action IN ('alert', 'block')),
    UNIQUE (tenant_id, id)
);

CREATE TABLE quotas (
    id          TEXT PRIMARY KEY,
    tenant_id   TEXT NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    scope_type  TEXT NOT NULL CHECK (scope_type IN ('tenant', 'member', 'client_key', 'model', 'device')),
    scope_id    TEXT NOT NULL,
    "window"    TEXT NOT NULL CHECK ("window" IN ('minute', 'day', 'month')),
    limit_value BIGINT NOT NULL CHECK (limit_value >= 0),
    unit        TEXT NOT NULL CHECK (unit IN ('rpm', 'tpm', 'concurrency')),
    UNIQUE (tenant_id, id)
);

-- 价格目录是全局数据，不带 tenant_id。
CREATE TABLE price_catalog (
    provider         TEXT NOT NULL,
    model            TEXT NOT NULL,
    input_price      NUMERIC(18, 6) NOT NULL,
    output_price     NUMERIC(18, 6) NOT NULL,
    cache_price      NUMERIC(18, 6),
    currency         TEXT NOT NULL DEFAULT 'USD',
    effective_from   TIMESTAMPTZ NOT NULL,
    PRIMARY KEY (provider, model, effective_from)
);

CREATE TABLE audit_events (
    id           TEXT PRIMARY KEY,
    tenant_id    TEXT NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    actor_type   TEXT NOT NULL CHECK (actor_type IN ('user', 'device', 'system', 'support')),
    actor_id     TEXT NOT NULL,
    action       TEXT NOT NULL,
    target       TEXT NOT NULL,
    result       TEXT NOT NULL CHECK (result IN ('ok', 'denied', 'error')),
    ip           INET,
    request_id   TEXT,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX audit_events_tenant_time ON audit_events (tenant_id, created_at);

-- 行级安全：未设置 app.tenant_id 时查询不返回任何行。
DO $$
DECLARE
    t TEXT;
BEGIN
    FOREACH t IN ARRAY ARRAY[
        'idp_connections', 'memberships', 'invitations', 'devices', 'pairing_codes',
        'agent_profiles', 'providers', 'provider_credentials', 'models', 'routes',
        'route_targets', 'client_keys', 'usage_events', 'usage_daily', 'budgets', 'quotas'
    ] LOOP
        EXECUTE format('ALTER TABLE %I ENABLE ROW LEVEL SECURITY', t);
        EXECUTE format('ALTER TABLE %I FORCE ROW LEVEL SECURITY', t);
        EXECUTE format(
            'CREATE POLICY tenant_isolation ON %I USING (tenant_id = current_setting(''app.tenant_id'', true)) WITH CHECK (tenant_id = current_setting(''app.tenant_id'', true))',
            t
        );
    END LOOP;
END
$$;

-- 审计事件只允许查询和追加，不允许租户侧更新或删除。
ALTER TABLE audit_events ENABLE ROW LEVEL SECURITY;
ALTER TABLE audit_events FORCE ROW LEVEL SECURITY;
CREATE POLICY audit_select ON audit_events FOR SELECT
    USING (tenant_id = current_setting('app.tenant_id', true));
CREATE POLICY audit_insert ON audit_events FOR INSERT
    WITH CHECK (tenant_id = current_setting('app.tenant_id', true));
