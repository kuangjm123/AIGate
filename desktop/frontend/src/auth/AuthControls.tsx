import { useState } from "react";
import { AuthDialog, type AuthMode } from "./AuthDialog";
import { useAuth } from "./AuthContext";

export function AuthControls() {
  const { account, logout, ready, restoreError } = useAuth();
  const [mode, setMode] = useState<AuthMode | null>(null);

  if (!ready) {
    return <div className="auth" />;
  }

  if (account) {
    return (
      <div className="auth">
        <span className="avatar" aria-hidden="true">
          {Array.from(account.name)[0]}
        </span>
        <span className="who">
          <strong>{account.name}</strong>
          <span>{account.email}</span>
        </span>
        <button type="button" className="btn-text" onClick={() => void logout()}>
          退出
        </button>
      </div>
    );
  }

  return (
    <div className="auth">
      {restoreError && (
        <span className="auth-note" title={restoreError}>
          未连接 Hub
        </span>
      )}
      <button type="button" className="btn-text" onClick={() => setMode("login")}>
        登录
      </button>
      <button type="button" className="btn-solid" onClick={() => setMode("register")}>
        注册
      </button>
      <AuthDialog mode={mode} onModeChange={setMode} onClose={() => setMode(null)} />
    </div>
  );
}
