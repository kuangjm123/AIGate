import { useCallback, useEffect, useMemo, useState } from "react";
import { Link } from "react-router";
import {
  ConnectAgent,
  DisconnectAgent,
  GetEdgeState,
  ListAgents,
  ListProviders,
} from "../wailsjs/go/main/App";
import type { main } from "../wailsjs/go/models";
import { errorMessage } from "./errors";

interface Choice {
  providerId: string;
  model: string;
}

const statusLabels: Record<string, string> = {
  connected: "已接入",
  drift: "配置漂移",
  ready: "可接入",
  not_installed: "未检测到",
  unsupported: "暂不支持",
};

export function AgentsPage() {
  const [agents, setAgents] = useState<main.AgentView[]>([]);
  const [providers, setProviders] = useState<main.ProviderView[]>([]);
  const [edge, setEdge] = useState<main.EdgeState | null>(null);
  const [choices, setChoices] = useState<Record<string, Choice>>({});
  const [error, setError] = useState("");
  const [busy, setBusy] = useState<string | null>(null);

  const reload = useCallback(async () => {
    try {
      const [nextAgents, nextProviders, nextEdge] = await Promise.all([
        ListAgents(),
        ListProviders(),
        GetEdgeState(),
      ]);
      setAgents(nextAgents);
      setProviders(nextProviders);
      setEdge(nextEdge);
      setError("");
    } catch (err) {
      setError(errorMessage(err));
    }
  }, []);

  useEffect(() => {
    void reload();
  }, [reload]);

  const providersFor = useMemo(
    () => (protocol: string | undefined) =>
      providers.filter((p) => !protocol || p.protocol === protocol),
    [providers],
  );

  function modelsFor(agent: main.AgentView, providerID: string): string[] {
    const candidates = providersFor(agent.protocol);
    if (!providerID) {
      return candidates.flatMap((p) => p.models.map((m) => `${p.id}/${m}`));
    }
    const provider = candidates.find((p) => p.id === providerID);
    return provider ? provider.models.map((m) => `${provider.id}/${m}`) : [];
  }

  function defaultChoice(agent: main.AgentView): Choice {
    if (agent.connected) {
      return { providerId: agent.providerId ?? "", model: agent.model ?? "" };
    }
    const candidates = providersFor(agent.protocol);
    return {
      providerId: "",
      model: candidates[0] ? `${candidates[0].id}/${candidates[0].models[0]}` : "",
    };
  }

  function choiceFor(agent: main.AgentView): Choice {
    const existing = choices[agent.id];
    if (existing) {
      return existing;
    }
    return defaultChoice(agent);
  }

  function updateChoice(agentID: string, patch: Partial<Choice>) {
    setChoices((prev) => {
      const agent = agents.find((a) => a.id === agentID);
      const base = prev[agentID] ?? (agent ? defaultChoice(agent) : { providerId: "", model: "" });
      return { ...prev, [agentID]: { ...base, ...patch } };
    });
  }

  async function handleConnect(agent: main.AgentView) {
    const choice = choiceFor(agent);
    if (providersFor(agent.protocol).length === 0) {
      setError("请先在「供应商」页添加一个匹配协议的供应商");
      return;
    }
    setBusy(agent.id);
    setError("");
    try {
      await ConnectAgent(agent.id, choice.providerId, choice.model);
      await reload();
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setBusy(null);
    }
  }

  async function handleDisconnect(agent: main.AgentView) {
    setBusy(agent.id);
    setError("");
    try {
      await DisconnectAgent(agent.id);
      await reload();
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setBusy(null);
    }
  }

  return (
    <section className="module">
      <header className="module-head">
        <h1>接入</h1>
        <p>
          选择一个本机 Agent，把它接到 AIGate。接入后 Agent 只访问本机入口，供应商 Key
          不会写进它的配置。
        </p>
      </header>

      <div className="edge-banner">
        <span className={edge?.running ? "lamp lamp-live" : "lamp"} aria-hidden="true" />
        <span>
          本地入口 <span className="mono">{edge?.address ?? "127.0.0.1:4319"}</span>
          {edge?.running ? " 运行中" : " 未运行"}
          {edge?.activeProvider ? ` · 当前供应商 ${edge.activeProvider}` : ""}
        </span>
      </div>

      {error && <p className="form-error">{error}</p>}

      <ul className="item-list">
        {agents.map((agent) => {
          const candidates = providersFor(agent.protocol);
          const choice = choiceFor(agent);
          const modelOptions = modelsFor(agent, choice.providerId);
          const scopeProviders = choice.providerId
            ? candidates.filter((p) => p.id === choice.providerId)
            : candidates;
          const canConnect =
            agent.supported &&
            agent.detected &&
            !agent.connected &&
            scopeProviders.length > 0 &&
            scopeProviders.every((p) => p.hasKey);
          return (
            <li key={agent.id} className="item agent-item">
              <div className="item-main">
                <div className="item-title">
                  <strong>{agent.name}</strong>
                  <span className="mono">{agent.id}</span>
                  <span className={`badge status-${agent.status}`}>
                    {statusLabels[agent.status] ?? agent.status}
                  </span>
                </div>
                <div className="item-meta">
                  <span className="mono">{agent.configPath}</span>
                  {agent.connected && (
                    <span>
                      当前：{agent.providerId || "全部供应商"} / {agent.model}
                    </span>
                  )}
                  {agent.message && <span className="warn-text">{agent.message}</span>}
                </div>

                {agent.supported && agent.detected && !agent.connected && (
                  <div className="agent-form">
                    <label className="field">
                      供应商
                      <select
                        value={choice.providerId}
                        onChange={(e) => {
                          const providerID = e.target.value;
                          updateChoice(agent.id, {
                            providerId: providerID,
                            model: modelsFor(agent, providerID)[0] ?? "",
                          });
                        }}
                      >
                        <option value="">全部供应商</option>
                        {candidates.map((p) => (
                          <option key={p.id} value={p.id}>
                            {p.name || p.id}
                            {p.hasKey ? "" : "（缺少 Key）"}
                          </option>
                        ))}
                      </select>
                    </label>
                    <label className="field">
                      模型
                      <input
                        list={`models-${agent.id}`}
                        value={choice.model}
                        onChange={(e) => updateChoice(agent.id, { model: e.target.value })}
                        placeholder={modelOptions[0] ?? "provider/model"}
                      />
                      <datalist id={`models-${agent.id}`}>
                        {modelOptions.map((m) => (
                          <option key={m} value={m} />
                        ))}
                      </datalist>
                    </label>
                  </div>
                )}
              </div>

              <div className="item-actions">
                {agent.connected ? (
                  <button
                    type="button"
                    className="btn-text btn-danger"
                    disabled={busy === agent.id}
                    onClick={() => void handleDisconnect(agent)}
                  >
                    {busy === agent.id ? "断开中…" : "断开"}
                  </button>
                ) : (
                  <button
                    type="button"
                    className="btn-solid"
                    disabled={!canConnect || busy === agent.id}
                    onClick={() => void handleConnect(agent)}
                  >
                    {busy === agent.id ? "接入中…" : "接入"}
                  </button>
                )}
              </div>
            </li>
          );
        })}
      </ul>

      {providers.length === 0 && (
        <p className="hint">
          还没有供应商。先到 <Link to="/providers">供应商</Link> 页添加一个，再回来接入。
        </p>
      )}
    </section>
  );
}
