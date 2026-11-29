import { ModulePage } from "./ModulePage";

export function RoutesPage() {
  return (
    <ModulePage
      title="路由"
      summary="本机可以使用的模型，以及每个模型走团队中心还是本机订阅。"
      emptyTitle="还没有可用模型"
      emptyBody="登录团队工作区后，管理员分配给你的模型会显示在这里。"
    />
  );
}
