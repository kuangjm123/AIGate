import { ModulePage } from "./ModulePage";

export function UsagePage() {
  return (
    <ModulePage
      title="用量"
      summary="团队模型的用量由中心统计，本机订阅只记录你自己这台设备的请求。"
      emptyTitle="还没有用量记录"
      emptyBody="发起第一次请求后，这里会显示 token 数量和耗时。"
    />
  );
}
