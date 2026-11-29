import { ModulePage } from "./ModulePage";

export function SessionsPage() {
  return (
    <ModulePage
      title="会话"
      summary="每次 Claude Code 或 Codex 的请求都会按会话归档在这里。"
      emptyTitle="还没有会话"
      emptyBody={
        <>
          在终端运行 <span className="cmd">agent connect claude-code</span>，接入后发起第一次对话。
        </>
      }
    />
  );
}
