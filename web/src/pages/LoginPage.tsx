import { useEffect, useState, type FormEvent } from "react";
import { useNavigate, useSearchParams } from "react-router";
import { useAuth } from "../auth/AuthContext";

export function LoginPage() {
  const { user, ready, login, register } = useAuth();
  const navigate = useNavigate();
  const [params] = useSearchParams();
  const [mode, setMode] = useState<"login" | "register">("login");
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [name, setName] = useState("");
  const [error, setError] = useState("");
  const [pending, setPending] = useState(false);

  const requested = params.get("next");
  const next = requested && requested.startsWith("/") ? requested : "/select";

  useEffect(() => {
    if (ready && user) {
      navigate(next, { replace: true });
    }
  }, [ready, user, next, navigate]);

  async function handleSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setError("");
    setPending(true);
    try {
      if (mode === "login") {
        await login(email.trim(), password);
      } else {
        await register(email.trim(), password, name.trim());
      }
      navigate(next, { replace: true });
    } catch (err) {
      setError(err instanceof Error ? err.message : "操作失败，请稍后重试。");
    } finally {
      setPending(false);
    }
  }

  return (
    <div className="auth-page">
      <main className="auth-card">
        <span className="brand">AIGate</span>
        <h1>{mode === "login" ? "登录控制台" : "创建管理员账号"}</h1>
        <p className="lead">
          {mode === "login"
            ? "用工作邮箱和密码登录，管理团队的工作区。"
            : "注册后可以创建工作区。普通成员请使用 Agent 客户端。"}
        </p>

        <div className="tabs" role="tablist">
          <button
            type="button"
            role="tab"
            aria-selected={mode === "login"}
            className={mode === "login" ? "tab active" : "tab"}
            onClick={() => setMode("login")}
          >
            登录
          </button>
          <button
            type="button"
            role="tab"
            aria-selected={mode === "register"}
            className={mode === "register" ? "tab active" : "tab"}
            onClick={() => setMode("register")}
          >
            注册
          </button>
        </div>

        <form className="form" onSubmit={handleSubmit}>
          <label className="field">
            工作邮箱
            <input
              type="email"
              required
              autoComplete="email"
              value={email}
              onChange={(e) => setEmail(e.target.value)}
            />
          </label>

          {mode === "register" && (
            <label className="field">
              姓名
              <input
                type="text"
                required
                autoComplete="name"
                value={name}
                onChange={(e) => setName(e.target.value)}
              />
            </label>
          )}

          <label className="field">
            密码
            <input
              type="password"
              required
              minLength={mode === "register" ? 12 : undefined}
              autoComplete={mode === "login" ? "current-password" : "new-password"}
              value={password}
              onChange={(e) => setPassword(e.target.value)}
            />
            {mode === "register" && <span className="hint">至少 12 个字符。</span>}
          </label>

          {error && (
            <p className="form-error" role="alert">
              {error}
            </p>
          )}

          <button type="submit" className="btn-solid btn-block" disabled={pending}>
            {pending ? "处理中…" : mode === "login" ? "登录" : "创建账号"}
          </button>
        </form>
      </main>
    </div>
  );
}
