export interface ModuleNavItem {
  path: string;
  label: string;
}

export const moduleNav: ModuleNavItem[] = [
  { path: "/agents", label: "接入" },
  { path: "/providers", label: "供应商" },
  { path: "/sessions", label: "会话" },
  { path: "/routes", label: "路由" },
  { path: "/usage", label: "用量" },
];
