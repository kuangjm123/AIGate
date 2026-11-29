import { NavLink, Outlet, useNavigate } from "react-router";
import { useAuth } from "../auth/AuthContext";
import { roleLabels, type Membership } from "../api/types";

export function AppShell({ membership }: { membership: Membership }) {
  const { user, memberships, logout } = useAuth();
  const navigate = useNavigate();
  const switchable = memberships.filter((item) => item.role !== "member");

  async function signOut() {
    await logout();
    window.location.assign("/login");
  }

  function switchTenant(id: string) {
    const target = switchable.find((item) => item.id === id);
    if (target) {
      navigate(`/t/${target.slug}/overview`);
    }
  }

  return (
    <div className="shell">
      <header className="topbar">
        <span className="brand">AIGate</span>

        <label className="tenant-switch">
          <span className="sr-only">切换工作区</span>
          <select value={membership.id} onChange={(e) => switchTenant(e.target.value)}>
            {switchable.map((item) => (
              <option key={item.id} value={item.id}>
                {item.name}
              </option>
            ))}
          </select>
        </label>

        <span className="role-badge">{roleLabels[membership.role]}</span>

        <div className="account">
          <span className="who">
            <strong>{user?.name}</strong>
            <span>{user?.email}</span>
          </span>
          <button type="button" className="btn-text" onClick={() => void signOut()}>
            退出
          </button>
        </div>
      </header>

      <nav className="rail" aria-label="主导航">
        <NavLink to={`/t/${membership.slug}/overview`} className="rail-link">
          概览
        </NavLink>
        <NavLink to={`/t/${membership.slug}/members`} className="rail-link">
          成员
        </NavLink>
        <NavLink to={`/t/${membership.slug}/settings`} className="rail-link">
          设置
        </NavLink>
        <p className="rail-note">供应商、设备、用量等模块即将开放。</p>
      </nav>

      <main className="content">
        <Outlet />
      </main>
    </div>
  );
}
