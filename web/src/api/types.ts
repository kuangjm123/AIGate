export type Role = "owner" | "admin" | "member" | "billing" | "viewer";

export const roleLabels: Record<Role, string> = {
  owner: "Owner",
  admin: "Admin",
  member: "Member",
  billing: "Billing",
  viewer: "Viewer",
};

export interface User {
  id: string;
  email: string;
  name: string;
  emailVerified: boolean;
  createdAt: string;
}

export interface Membership {
  id: string;
  name: string;
  slug: string;
  plan: string;
  role: Role;
  createdAt: string;
}

export interface Member {
  userId: string;
  email: string;
  name: string;
  role: Role;
  status: string;
  joinedAt: string;
}

export interface Invitation {
  id: string;
  email: string;
  role: Role;
  status: "pending" | "accepted" | "expired";
  expiresAt: string;
  createdAt: string;
}

export interface AddMemberResult {
  kind: "member" | "invitation";
  member?: Member;
  invitation?: Invitation;
  link?: string;
}

export interface MeResponse {
  user: User;
  memberships: Membership[];
}

export interface TenantResponse {
  tenant: Membership;
}
