import { useCallback, useEffect, useState, type FormEvent } from "react";
import { DeleteProvider, ListProviders, SaveProvider } from "../wailsjs/go/main/App";
import type { main } from "../wailsjs/go/models";
import { errorMessage } from "./errors";

interface FormState {
  id: string;
  name: string;
  baseUrl: string;
  protocol: string;
  models: string;
  apiKey: string;
}

const emptyForm: FormState = {
  id: "",
  name: "",
  baseUrl: "",
  protocol: "openai_responses",
  models: "",
  apiKey: "",
};

const protocolLabels: Record<string, string> = {
  openai_responses: "OpenAI Responses（Codex）",
  openai_chat: "OpenAI Chat",
  anthropic_messages: "Anthropic Messages",
};

export function ProvidersPage() {
  const [providers, setProviders] = useState<main.ProviderView[]>([]);
  const [form, setForm] = useState<FormState>(emptyForm);
  const [editingID, setEditingID] = useState<string | null>(null);
  const [showForm, setShowForm] = useState(false);
  const [error, setError] = useState("");
  const [pending, setPending] = useState(false);

  const reload = useCallback(async () => {
    try {
      setProviders(await ListProviders());
      setError("");
    } catch (err) {
      setError(errorMessage(err));
    }
  }, []);

  useEffect(() => {
    void reload();
  }, [reload]);

  function startAdd() {
    setEditingID(null);
    setForm(emptyForm);
    setShowForm(true);
    setError("");
  }

  function startEdit(p: main.ProviderView) {
    setEditingID(p.id);
    setForm({
      id: p.id,
      name: p.name,
      baseUrl: p.baseUrl,
      protocol: p.protocol,
      models: p.models.join(", "),
      apiKey: "",
    });
    setShowForm(true);
    setError("");
  }

  function closeForm() {
    setShowForm(false);
    setEditingID(null);
    setForm(emptyForm);
  }

  async function handleSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setPending(true);
    setError("");
    try {
      const models = form.models
        .split(",")
        .map((m) => m.trim())
        .filter(Boolean);
      await SaveProvider(
        form.id.trim(),
        form.name.trim(),
        form.baseUrl.trim(),
        form.protocol,
        models,
        form.apiKey,
      );
      closeForm();
      await reload();
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setPending(false);
    }
  }

  async function handleDelete(p: main.ProviderView) {
    if (!window.confirm(`删除供应商 ${p.name || p.id}？钥匙串里的 API Key 也会删除。`)) {
      return;
    }
    setError("");
    try {
      await DeleteProvider(p.id);
      await reload();
    } catch (err) {
      setError(errorMessage(err));
    }
  }

  return (
    <section className="module">
      <header className="module-head page-head">
        <div>
          <h1>供应商</h1>
          <p>API Key 保存在系统钥匙串；这里只显示是否已配置，不会回显明文。</p>
        </div>
        <button type="button" className="btn-solid" onClick={startAdd}>
          添加供应商
        </button>
      </header>

      {error && <p className="form-error">{error}</p>}

      {providers.length === 0 ? (
        <div className="module-empty">
          <h2>还没有供应商</h2>
          <p>先添加一个供应商和模型，再到「接入」页把它接到 Codex。</p>
        </div>
      ) : (
        <ul className="item-list">
          {providers.map((p) => (
            <li key={p.id} className="item">
              <div className="item-main">
                <div className="item-title">
                  <strong>{p.name || p.id}</strong>
                  <span className="mono">{p.id}</span>
                  {p.active && <span className="badge">当前</span>}
                  <span className={p.hasKey ? "badge badge-ok" : "badge badge-warn"}>
                    {p.hasKey ? "Key 已保存" : "缺少 Key"}
                  </span>
                </div>
                <div className="item-meta">
                  <span className="mono">{p.baseUrl}</span>
                  <span>{protocolLabels[p.protocol] ?? p.protocol}</span>
                  <span>模型：{p.models.join(", ")}</span>
                </div>
              </div>
              <div className="item-actions">
                <button type="button" className="btn-text" onClick={() => startEdit(p)}>
                  编辑
                </button>
                <button type="button" className="btn-text btn-danger" onClick={() => void handleDelete(p)}>
                  删除
                </button>
              </div>
            </li>
          ))}
        </ul>
      )}

      {showForm && (
        <form className="panel" onSubmit={handleSubmit}>
          <h2>{editingID ? "编辑供应商" : "添加供应商"}</h2>
          <div className="panel-grid">
            <label className="field">
              供应商 ID
              <input
                value={form.id}
                onChange={(e) => setForm({ ...form, id: e.target.value })}
                placeholder="deepseek"
                disabled={editingID !== null}
                required
              />
              <span className="hint">小写字母、数字和连字符；接入后不建议修改。</span>
            </label>
            <label className="field">
              显示名称
              <input
                value={form.name}
                onChange={(e) => setForm({ ...form, name: e.target.value })}
                placeholder="DeepSeek"
              />
            </label>
          </div>
          <label className="field">
            Base URL
            <input
              value={form.baseUrl}
              onChange={(e) => setForm({ ...form, baseUrl: e.target.value })}
              placeholder="https://api.deepseek.com"
              required
            />
            <span className="hint">
              填 Codex/SDK 会使用的根地址，不要包含 /responses。同协议透传，不做协议转换。
            </span>
          </label>
          <div className="panel-grid">
            <label className="field">
              协议
              <select
                value={form.protocol}
                onChange={(e) => setForm({ ...form, protocol: e.target.value })}
              >
                <option value="openai_responses">OpenAI Responses（Codex）</option>
                <option value="openai_chat">OpenAI Chat</option>
                <option value="anthropic_messages">Anthropic Messages</option>
              </select>
            </label>
            <label className="field">
              模型
              <input
                value={form.models}
                onChange={(e) => setForm({ ...form, models: e.target.value })}
                placeholder="deepseek-flash, deepseek-v4-pro"
                required
              />
              <span className="hint">多个模型用逗号分隔。</span>
            </label>
          </div>
          <label className="field">
            API Key
            <input
              type="password"
              autoComplete="off"
              value={form.apiKey}
              onChange={(e) => setForm({ ...form, apiKey: e.target.value })}
              placeholder={editingID ? "留空表示保留已保存的 Key" : "粘贴供应商 API Key"}
              required={editingID === null}
            />
            <span className="hint">写入系统钥匙串，不保存到 agent.json。</span>
          </label>
          <div className="panel-actions">
            <button type="button" className="btn-text" onClick={closeForm}>
              取消
            </button>
            <button type="submit" className="btn-solid" disabled={pending}>
              {pending ? "保存中…" : "保存"}
            </button>
          </div>
        </form>
      )}
    </section>
  );
}
