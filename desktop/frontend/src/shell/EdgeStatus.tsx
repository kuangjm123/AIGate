import { useEffect, useState } from "react";
import { GetAgentState } from "../wailsjs/go/main/App";
import type { main } from "../wailsjs/go/models";

// Local Edge 尚未实现，运行状态固定显示为未运行；地址和配置状态来自本机配置文件。
export function EdgeStatus() {
  const [agent, setAgent] = useState<main.AgentState | null>(null);
  const [failed, setFailed] = useState(false);

  useEffect(() => {
    try {
      GetAgentState()
        .then(setAgent)
        .catch(() => setFailed(true));
    } catch {
      // Wails 运行时不可用时（例如浏览器调试）降级为默认值。
      setFailed(true);
    }
  }, []);

  const address = agent?.edgeAddress ?? "127.0.0.1:4319";
  let stateText = "";
  if (failed) {
    stateText = "读取失败";
  } else if (agent) {
    stateText = agent.configured ? "未运行" : "未配置";
  }

  return (
    <div className="edge" role="status" title={agent?.configPath}>
      <span className="lamp" aria-hidden="true" />
      <span>
        本地入口 <span className="edge-address">{address}</span>
      </span>
      {stateText && <span className="edge-state">{stateText}</span>}
    </div>
  );
}
