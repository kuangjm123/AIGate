import { useNavigate } from "react-router";
import { useAuth } from "../auth/AuthContext";

export function DeniedPage() {
  const { user, memberships, logout } = useAuth();
  const navigate = useNavigate();
  const hasConsoleAccess = memberships.some((item) => item.role !== "member");

  async function signOut() {
    await logout();
    window.location.assign("/login");
  }

  return (
    <div className="auth-page">
      <main className="auth-card">
        <span className="brand">AIGate</span>
        <h1>无法进入控制台</h1>
        <p className="lead">
          你当前是普通成员（{user?.email}）。控制台只对 Owner、Admin、Billing 和 Viewer 开放，
          日常使用请打开 Agent 客户端。
        </p>
        {hasConsoleAccess && (
          <button type="button" className="btn-solid btn-block" onClick={() => navigate("/select")}>
            选择其他工作区
          </button>
        )}
        <button type="button" className="btn-text btn-block" onClick={() => void signOut()}>
          退出登录
        </button>
      </main>
    </div>
  );
}
