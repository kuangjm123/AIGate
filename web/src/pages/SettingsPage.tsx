import { useQueryClient } from "@tanstack/react-query";
import { useState, type FormEvent } from "react";
import { renameTenant } from "../api/tenants";
import { useCurrentTenant } from "../auth/useTenant";

export function SettingsPage() {
  const tenant = useCurrentTenant();
  const queryClient = useQueryClient();
  const canManage = tenant.role === "owner" || tenant.role === "admin";
  const [name, setName] = useState(tenant.name);
  const [error, setError] = useState("");
  const [saved, setSaved] = useState(false);
  const [pending, setPending] = useState(false);

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setError("");
    setSaved(false);
    setPending(true);
    try {
      await renameTenant(tenant.id, name.trim());
      await queryClient.invalidateQueries({ queryKey: ["me"] });
      setSaved(true);
    } catch (err) {
      setError(err instanceof Error ? err.message : "保存失败。");
    } finally {
      setPending(false);
    }
  }

  return (
    <section className="module">
      <header className="module-head">
        <h1>设置</h1>
        <p>工作区的基本信息。安全、数据保留和计费设置即将开放。</p>
      </header>

      <form className="form narrow" onSubmit={submit}>
        <label className="field">
          工作区名称
          <input
            type="text"
            required
            disabled={!canManage}
            value={name}
            onChange={(e) => setName(e.target.value)}
          />
        </label>
        <label className="field">
          工作区地址
          <input type="text" disabled value={tenant.slug} />
          <span className="hint">地址创建后不可修改。</span>
        </label>

        {error && (
          <p className="form-error" role="alert">
            {error}
          </p>
        )}
        {saved && <p className="form-ok">已保存。</p>}
        {!canManage && <p className="hint">你的角色只能查看设置。</p>}

        {canManage && (
          <button type="submit" className="btn-solid" disabled={pending}>
            {pending ? "保存中…" : "保存"}
          </button>
        )}
      </form>
    </section>
  );
}
