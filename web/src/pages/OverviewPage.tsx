import { useQuery } from "@tanstack/react-query";
import { fetchInvitations, fetchMembers } from "../api/tenants";
import { roleLabels } from "../api/types";
import { useCurrentTenant } from "../auth/useTenant";

export function OverviewPage() {
  const tenant = useCurrentTenant();

  const members = useQuery({
    queryKey: ["members", tenant.id],
    queryFn: () => fetchMembers(tenant.id),
  });

  const invitations = useQuery({
    queryKey: ["invitations", tenant.id],
    queryFn: () => fetchInvitations(tenant.id),
    enabled: tenant.role === "owner" || tenant.role === "admin" || tenant.role === "viewer",
  });

  const pendingInvites = (invitations.data?.invitations ?? []).filter(
    (item) => item.status === "pending",
  ).length;
  const memberCount = members.data?.members?.length;

  return (
    <section className="module">
      <header className="module-head">
        <h1>{tenant.name}</h1>
        <p>
          {tenant.slug} · {roleLabels[tenant.role]}
        </p>
      </header>

      <dl className="facts">
        <div>
          <dt>成员</dt>
          <dd>{memberCount ?? "…"}</dd>
        </div>
        <div>
          <dt>待接受邀请</dt>
          <dd>{pendingInvites ?? "—"}</dd>
        </div>
        <div>
          <dt>套餐</dt>
          <dd>{tenant.plan === "team" ? "Team" : tenant.plan}</dd>
        </div>
      </dl>

      <div className="module-empty">
        <h2>下一步</h2>
        <p>接入供应商、模型路由和设备管理的模块即将开放。现在可以先把成员加进工作区。</p>
      </div>
    </section>
  );
}
