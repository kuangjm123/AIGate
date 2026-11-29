-- 0005_invitation_created_at.sql：邀请列表需要创建时间。
ALTER TABLE invitations
    ADD COLUMN created_at TIMESTAMPTZ NOT NULL DEFAULT now();
