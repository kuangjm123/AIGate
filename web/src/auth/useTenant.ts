import { useParams } from "react-router";
import { useAuth } from "./AuthContext";
import type { Membership } from "../api/types";

// TenantLayout 已经保证 slug 能解析到当前用户可访问的工作区。
export function useCurrentTenant(): Membership {
  const { slug } = useParams();
  const { memberships } = useAuth();
  const membership = memberships.find((item) => item.slug === slug);
  if (!membership) {
    throw new Error(`找不到工作区 ${slug}`);
  }
  return membership;
}
