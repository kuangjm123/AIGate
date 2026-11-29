import { useEffect, useState } from "react";
import { GetAgentState } from "../wailsjs/go/main/App";
import type { main } from "../wailsjs/go/models";

// 顶部状态栏：显示本地入口地址和运行状态。每 5 秒刷新一次。
export function EdgeStatus() {
  const [agent, setAgent] = useState<main.AgentState | null>(null);
  const [failed, setFailed] = useState(false);

  useEffect(() => {
    let cancelled = false;

    async function load() {
      try {
        const next = await GetAgentState();
        if (!cancelled) {
          setAgent(next);
          setFailed(false);
        }
      } catch {
        if (!cancelled) {
          setFailed(true);
        }
      }
    }

    void load();
    const timer = window.setInterval(() => void load(), 5000);
    return () => {
      cancelled = true;
      window.clearInterval(timer);
    };
  }, []);

  const address = agent?.edgeAddress ?? "127.0.0.1:4319";
  const running = agent?.running === true;
  let stateText = "";
  if (failed) {
    stateText = "读取失败";
  } else if (agent) {
    stateText = running ? "运行中" : agent.configured ? "未运行" : "未配置";
  }

  return (
    <div className="edge" role="status" title={agent?.configPath}>
      <span className={running ? "lamp lamp-live" : "lamp"} aria-hidden="true" />
      <span>
        本地入口 <span className="edge-address">{address}</span>
      </span>
      {stateText && <span className={running ? "edge-state edge-live" : "edge-state"}>{stateText}</span>}
    </div>
  );
}
