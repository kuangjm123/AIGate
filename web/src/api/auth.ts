import { apiFetch } from "./http";
import type { MeResponse, User } from "./types";

export function fetchMe(): Promise<MeResponse> {
  return apiFetch<MeResponse>("/api/v1/console/me");
}

export function login(email: string, password: string): Promise<{ user: User }> {
  return apiFetch<{ user: User }>("/api/v1/console/auth/login", {
    method: "POST",
    body: JSON.stringify({ email, password }),
  });
}

export function register(email: string, password: string, name: string): Promise<{ user: User }> {
  return apiFetch<{ user: User }>("/api/v1/console/auth/register", {
    method: "POST",
    body: JSON.stringify({ email, password, name }),
  });
}

export function logout(): Promise<void> {
  return apiFetch<void>("/api/v1/console/auth/logout", { method: "POST" });
}
