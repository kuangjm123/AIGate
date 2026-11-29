import { ModulePage } from "./ModulePage";

export function SessionsPage() {
  return (
    <ModulePage
      title="会话"
      summary="每次 Codex 的请求都会按会话归档在这里。"
      emptyTitle="还没有会话"
      emptyBody={
        <>
          先到 <span className="cmd">接入</span> 页把 Codex 接到 AIGate，再发起第一次对话。
        </>
      }
    />
  );
}
