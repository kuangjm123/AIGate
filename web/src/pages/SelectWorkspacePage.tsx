import { useQueryClient } from "@tanstack/react-query";
import { useEffect, useState, type FormEvent } from "react";
import { useNavigate } from "react-router";
import { createTenant } from "../api/tenants";
import { roleLabels } from "../api/types";
import { useAuth } from "../auth/AuthContext";

export function SelectWorkspacePage() {
  const { user, memberships } = useAuth();
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const [name, setName] = useState("");
  const [error, setError] = useState("");
  const [pending, setPending] = useState(false);

  const allowed = memberships.filter((item) => item.role !== "member");

  useEffect(() => {
    if (allowed.length === 1) {
      navigate(`/t/${allowed[0].slug}/overview`, { replace: true });
    } else if (memberships.length > 0 && allowed.length === 0) {
      navigate("/denied", { replace: true });
    }
  }, [memberships.length, allowed, navigate]);

  async function create(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setError("");
    setPending(true);
    try {
      const result = await createTenant(name.trim());
      await queryClient.invalidateQueries({ queryKey: ["me"] });
      navigate(`/t/${result.tenant.slug}/overview`, { replace: true });
    } catch (err) {
      setError(err instanceof Error ? err.message : "创建失败，请稍后重试。");
    } finally {
      setPending(false);
    }
  }

  return (
    <div className="auth-page">
      <main className="auth-card wide">
        <span className="brand">AIGate</span>
        <h1>选择工作区</h1>
        <p className="lead">{user?.email}</p>

        {allowed.length > 0 && (
          <ul className="tenant-list">
            {allowed.map((item) => (
              <li key={item.id}>
                <button
                  type="button"
                  className="tenant-row"
                  onClick={() => navigate(`/t/${item.slug}/overview`)}
                >
                  <span>
                    <strong>{item.name}</strong>
                    <span className="muted">{item.slug}</span>
                  </span>
                  <span className="muted">{roleLabels[item.role]}</span>
                </button>
              </li>
            ))}
          </ul>
        )}

        <div className="divider" />

        <h2 className="section-title">创建新的工作区</h2>
        <form className="form" onSubmit={create}>
          <label className="field">
            工作区名称
            <input
              type="text"
              required
              placeholder="例如：研发一部"
              value={name}
              onChange={(e) => setName(e.target.value)}
            />
          </label>
          {error && (
            <p className="form-error" role="alert">
              {error}
            </p>
          )}
          <button type="submit" className="btn-solid btn-block" disabled={pending}>
            {pending ? "创建中…" : "创建工作区"}
          </button>
        </form>
      </main>
    </div>
  );
}
