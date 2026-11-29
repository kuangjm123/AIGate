-- 0002_auth_password.sql：密码注册与登录（第一阶段）。
-- 只增加列，不修改 0001 已创建的结构。

ALTER TABLE users
    ADD COLUMN password_hash       TEXT,
    ADD COLUMN password_updated_at TIMESTAMPTZ,
    ADD COLUMN email_verified_at   TIMESTAMPTZ;

-- 登录按邮箱大小写不敏感查找。
CREATE UNIQUE INDEX users_email_lower ON users (lower(email));
