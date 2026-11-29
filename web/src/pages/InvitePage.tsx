import { useQueryClient } from "@tanstack/react-query";
import { useEffect, useState } from "react";
import { useNavigate, useParams } from "react-router";
import { acceptInvitation } from "../api/tenants";
import { useAuth } from "../auth/AuthContext";

export function InvitePage() {
  const { token = "" } = useParams();
  const { user, ready } = useAuth();
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const [error, setError] = useState("");
  const [pending, setPending] = useState(false);

  useEffect(() => {
    if (ready && !user) {
      navigate(`/login?next=${encodeURIComponent(`/invite/${token}`)}`, { replace: true });
    }
  }, [ready, user, token, navigate]);

  async function accept() {
    setError("");
    setPending(true);
    try {
      const result = await acceptInvitation(token);
      await queryClient.invalidateQueries({ queryKey: ["me"] });
      navigate(`/t/${result.tenant.slug}/overview`, { replace: true });
    } catch (err) {
      setError(err instanceof Error ? err.message : "接受邀请失败。");
    } finally {
      setPending(false);
    }
  }

  return (
    <div className="auth-page">
      <main className="auth-card">
        <span className="brand">AIGate</span>
        <h1>加入工作区</h1>
        <p className="lead">接受后会以邀请中指定的角色加入团队。</p>

        {error && (
          <p className="form-error" role="alert">
            {error}
          </p>
        )}

        <button type="button" className="btn-solid btn-block" disabled={pending || !user} onClick={() => void accept()}>
          {pending ? "处理中…" : "接受邀请"}
        </button>
      </main>
    </div>
  );
}
