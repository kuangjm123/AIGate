import { apiFetch } from "./http";
import type { AddMemberResult, Invitation, Member, Membership, Role, TenantResponse } from "./types";

export function createTenant(name: string): Promise<TenantResponse> {
  return apiFetch<TenantResponse>("/api/v1/tenants", {
    method: "POST",
    body: JSON.stringify({ name }),
  });
}

export function renameTenant(tenantId: string, name: string): Promise<void> {
  return apiFetch<void>(`/api/v1/tenants/${tenantId}`, {
    method: "PATCH",
    body: JSON.stringify({ name }),
  });
}

export function fetchMembers(tenantId: string): Promise<{ members: Member[] }> {
  return apiFetch<{ members: Member[] }>(`/api/v1/tenants/${tenantId}/members`);
}

export function addMember(
  tenantId: string,
  email: string,
  role: Role,
): Promise<AddMemberResult> {
  return apiFetch<AddMemberResult>(`/api/v1/tenants/${tenantId}/members`, {
    method: "POST",
    body: JSON.stringify({ email, role }),
  });
}

export function updateMemberRole(
  tenantId: string,
  userId: string,
  role: Role,
): Promise<void> {
  return apiFetch<void>(`/api/v1/tenants/${tenantId}/members/${userId}`, {
    method: "PATCH",
    body: JSON.stringify({ role }),
  });
}

export function removeMember(tenantId: string, userId: string): Promise<void> {
  return apiFetch<void>(`/api/v1/tenants/${tenantId}/members/${userId}`, {
    method: "DELETE",
  });
}

export function fetchInvitations(tenantId: string): Promise<{ invitations: Invitation[] }> {
  return apiFetch<{ invitations: Invitation[] }>(`/api/v1/tenants/${tenantId}/invitations`);
}

export function revokeInvitation(tenantId: string, invitationId: string): Promise<void> {
  return apiFetch<void>(`/api/v1/tenants/${tenantId}/invitations/${invitationId}`, {
    method: "DELETE",
  });
}

export function acceptInvitation(token: string): Promise<{ tenant: Membership }> {
  return apiFetch<{ tenant: Membership }>(`/api/v1/invitations/${token}/accept`, {
    method: "POST",
  });
}
