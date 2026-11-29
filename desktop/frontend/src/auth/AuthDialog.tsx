import { useEffect, useRef, useState, type FormEvent } from "react";
import { useAuth } from "./AuthContext";

export type AuthMode = "login" | "register";

interface AuthDialogProps {
  mode: AuthMode | null;
  onModeChange: (mode: AuthMode) => void;
  onClose: () => void;
}

export function AuthDialog({ mode, onModeChange, onClose }: AuthDialogProps) {
  const ref = useRef<HTMLDialogElement>(null);

  useEffect(() => {
    const el = ref.current;
    if (!el) {
      return;
    }
    if (mode && !el.open) {
      el.showModal();
    } else if (!mode && el.open) {
      el.close();
    }
  }, [mode]);

  return (
    <dialog ref={ref} className="auth-dialog" aria-labelledby="auth-title" onClose={onClose}>
      {mode && <AuthForm key={mode} mode={mode} onModeChange={onModeChange} onDone={onClose} />}
    </dialog>
  );
}

interface AuthFormProps {
  mode: AuthMode;
  onModeChange: (mode: AuthMode) => void;
  onDone: () => void;
}

function AuthForm({ mode, onModeChange, onDone }: AuthFormProps) {
  const { login, register } = useAuth();
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [name, setName] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [pending, setPending] = useState(false);
  const isLogin = mode === "login";

  async function handleSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setError(null);
    setPending(true);
    try {
      if (isLogin) {
        await login(email.trim(), password);
      } else {
        await register({ email: email.trim(), password, name: name.trim() });
      }
      onDone();
    } catch (err) {
      setError(err instanceof Error ? err.message : "操作失败，请稍后重试。");
    } finally {
      setPending(false);
    }
  }

  return (
    <form className="auth-form" onSubmit={handleSubmit}>
      <div className="auth-head">
        <h2 id="auth-title">{isLogin ? "登录" : "注册"}</h2>
        <button type="button" className="icon-btn" aria-label="关闭" onClick={onDone}>
          ×
        </button>
      </div>

      <p className="lead">
        {isLogin
          ? "用工作邮箱和密码登录。"
          : "创建账号。注册后还需要管理员把你的邮箱加入工作区。"}
      </p>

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

      {!isLogin && (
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
          minLength={isLogin ? undefined : 12}
          autoComplete={isLogin ? "current-password" : "new-password"}
          value={password}
          onChange={(e) => setPassword(e.target.value)}
        />
        {!isLogin && <span className="hint">至少 12 个字符。</span>}
      </label>

      {error && (
        <p className="form-error" role="alert">
          {error}
        </p>
      )}

      <button type="submit" className="btn-solid btn-block" disabled={pending}>
        {pending ? "处理中…" : isLogin ? "登录" : "创建账号"}
      </button>

      {isLogin && (
        <button type="button" className="btn-text btn-block" disabled>
          使用公司账号登录（即将支持）
        </button>
      )}

      <p className="form-foot">
        {isLogin ? "还没有账号？" : "已经注册过？"}
        <button
          type="button"
          className="switch"
          onClick={() => onModeChange(isLogin ? "register" : "login")}
        >
          {isLogin ? "注册" : "登录"}
        </button>
      </p>
    </form>
  );
}
