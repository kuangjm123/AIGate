export interface ModuleNavItem {
  path: string;
  label: string;
}

export const moduleNav: ModuleNavItem[] = [
  { path: "/sessions", label: "会话" },
  { path: "/routes", label: "路由" },
  { path: "/usage", label: "用量" },
];
