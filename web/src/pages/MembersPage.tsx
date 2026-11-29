import { useQuery, useQueryClient } from "@tanstack/react-query";
import { useState, type FormEvent } from "react";
import {
  addMember,
  fetchInvitations,
  fetchMembers,
  removeMember,
  revokeInvitation,
  updateMemberRole,
} from "../api/tenants";
import { roleLabels, type Role } from "../api/types";
import { useCurrentTenant } from "../auth/useTenant";
import { Modal } from "../components/Modal";

export function MembersPage() {
  const tenant = useCurrentTenant();
  const queryClient = useQueryClient();
  const canManage = tenant.role === "owner" || tenant.role === "admin";
  const canReadInvitations =
    tenant.role === "owner" || tenant.role === "admin" || tenant.role === "viewer";

  const members = useQuery({
    queryKey: ["members", tenant.id],
    queryFn: () => fetchMembers(tenant.id),
  });
  const invitations = useQuery({
    queryKey: ["invitations", tenant.id],
    queryFn: () => fetchInvitations(tenant.id),
    enabled: canReadInvitations,
  });

  const memberList = members.data?.members ?? [];
  const invitationList = invitations.data?.invitations ?? [];

  const [dialogOpen, setDialogOpen] = useState(false);
  const [email, setEmail] = useState("");
  const [role, setRole] = useState<Role>("member");
  const [error, setError] = useState("");
  const [pending, setPending] = useState(false);
  const [inviteLink, setInviteLink] = useState("");
  const [copied, setCopied] = useState(false);
  const [rowError, setRowError] = useState("");

  const assignable: Role[] =
    tenant.role === "owner"
      ? ["owner", "admin", "member", "billing", "viewer"]
      : ["admin", "member", "billing", "viewer"];

  function refreshAll() {
    void queryClient.invalidateQueries({ queryKey: ["members", tenant.id] });
    void queryClient.invalidateQueries({ queryKey: ["invitations", tenant.id] });
  }

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setError("");
    setPending(true);
    try {
      const result = await addMember(tenant.id, email.trim(), role);
      if (result.kind === "invitation" && result.link) {
        setInviteLink(result.link);
      } else {
        setDialogOpen(false);
        setEmail("");
      }
      refreshAll();
    } catch (err) {
      setError(err instanceof Error ? err.message : "添加失败。");
    } finally {
      setPending(false);
    }
  }

  async function copyLink() {
    try {
      await navigator.clipboard.writeText(inviteLink);
      setCopied(true);
    } catch {
      setCopied(false);
    }
  }

  async function changeRole(userId: string, next: Role) {
    setRowError("");
    try {
      await updateMemberRole(tenant.id, userId, next);
      refreshAll();
    } catch (err) {
      setRowError(err instanceof Error ? err.message : "修改角色失败。");
    }
  }

  async function remove(userId: string, name: string) {
    if (!window.confirm(`确定移除 ${name} 吗？该成员将失去此工作区的访问权限。`)) {
      return;
    }
    setRowError("");
    try {
      await removeMember(tenant.id, userId);
      refreshAll();
    } catch (err) {
      setRowError(err instanceof Error ? err.message : "移除失败。");
    }
  }

  async function revoke(id: string) {
    setRowError("");
    try {
      await revokeInvitation(tenant.id, id);
      refreshAll();
    } catch (err) {
      setRowError(err instanceof Error ? err.message : "撤销失败。");
    }
  }

  return (
    <section className="module">
      <header className="module-head row">
        <div>
          <h1>成员</h1>
          <p>管理工作区成员和角色。角色决定控制台里的权限。</p>
        </div>
        {canManage && (
          <button type="button" className="btn-solid" onClick={() => { setDialogOpen(true); setInviteLink(""); setError(""); }}>
            添加成员
          </button>
        )}
      </header>

      {rowError && (
        <p className="form-error" role="alert">
          {rowError}
        </p>
      )}

      <table className="table">
        <thead>
          <tr>
            <th>姓名</th>
            <th>邮箱</th>
            <th>角色</th>
            <th>状态</th>
            <th>加入时间</th>
            {canManage && <th aria-label="操作" />}
          </tr>
        </thead>
        <tbody>
          {memberList.map((member) => (
            <tr key={member.userId}>
              <td>{member.name}</td>
              <td className="mono">{member.email}</td>
              <td>
                {canManage ? (
                  <select
                    value={member.role}
                    onChange={(e) => void changeRole(member.userId, e.target.value as Role)}
                  >
                    {assignable.map((option) => (
                      <option key={option} value={option}>
                        {roleLabels[option]}
                      </option>
                    ))}
                  </select>
                ) : (
                  roleLabels[member.role]
                )}
              </td>
              <td>{member.status === "active" ? "正常" : member.status}</td>
              <td className="mono">{new Date(member.joinedAt).toLocaleDateString()}</td>
              {canManage && (
                <td>
                  <button
                    type="button"
                    className="btn-text danger"
                    onClick={() => void remove(member.userId, member.name)}
                  >
                    移除
                  </button>
                </td>
              )}
            </tr>
          ))}
        </tbody>
      </table>

      {canReadInvitations && (
        <>
          <h2 className="section-title">待接受邀请</h2>
          {invitations.data && invitationList.length === 0 && (
            <p className="muted">没有待接受的邀请。</p>
          )}
          {invitationList.length > 0 && (
            <table className="table">
              <thead>
                <tr>
                  <th>邮箱</th>
                  <th>角色</th>
                  <th>状态</th>
                  <th>过期时间</th>
                  {canManage && <th aria-label="操作" />}
                </tr>
              </thead>
              <tbody>
                {invitationList.map((invitation) => (
                  <tr key={invitation.id}>
                    <td className="mono">{invitation.email}</td>
                    <td>{roleLabels[invitation.role]}</td>
                    <td>{invitation.status === "pending" ? "待接受" : invitation.status === "expired" ? "已过期" : "已接受"}</td>
                    <td className="mono">{new Date(invitation.expiresAt).toLocaleDateString()}</td>
                    {canManage && (
                      <td>
                        {invitation.status === "pending" && (
                          <button type="button" className="btn-text danger" onClick={() => void revoke(invitation.id)}>
                            撤销
                          </button>
                        )}
                      </td>
                    )}
                  </tr>
                ))}
              </tbody>
            </table>
          )}
        </>
      )}

      <Modal open={dialogOpen} title="添加成员" onClose={() => setDialogOpen(false)}>
        {inviteLink ? (
          <div className="invite-result">
            <p className="lead">对方还没有账号。把下面的链接发给他，7 天内有效，只能使用一次。</p>
            <code className="invite-link">{inviteLink}</code>
            <button type="button" className="btn-solid btn-block" onClick={() => void copyLink()}>
              {copied ? "已复制" : "复制链接"}
            </button>
            <p className="hint">关闭后无法再次查看，需要重新生成。</p>
          </div>
        ) : (
          <form className="form" onSubmit={submit}>
            <label className="field">
              邮箱
              <input
                type="email"
                required
                value={email}
                onChange={(e) => setEmail(e.target.value)}
              />
            </label>
            <label className="field">
              角色
              <select value={role} onChange={(e) => setRole(e.target.value as Role)}>
                {assignable.map((option) => (
                  <option key={option} value={option}>
                    {roleLabels[option]}
                  </option>
                ))}
              </select>
              <span className="hint">
                已注册用户会直接加入；未注册用户会生成邀请链接。
              </span>
            </label>
            {error && (
              <p className="form-error" role="alert">
                {error}
              </p>
            )}
            <button type="submit" className="btn-solid btn-block" disabled={pending}>
              {pending ? "处理中…" : "添加"}
            </button>
          </form>
        )}
      </Modal>
    </section>
  );
}
