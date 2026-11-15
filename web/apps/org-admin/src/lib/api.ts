import { createApiClient } from "@starpage/api-client";

export const TOKEN_KEY = "starpage.orgAdmin.accessToken";
export const REFRESH_KEY = "starpage.orgAdmin.refreshToken";
export const API_BASE_URL = (import.meta.env.VITE_API_BASE_URL as string | undefined) ?? "";
export const SITE_BASE_URL = (import.meta.env.VITE_SITE_BASE_URL as string | undefined) ?? 'http://localhost:3000';

// 机构令牌 2 小时过期，401 时统一刷新并重放一次。
async function refreshOrgSession(): Promise<string | null> {
  const stored = localStorage.getItem(REFRESH_KEY);
  if (!stored) return null;
  try {
    const response = await fetch(`${API_BASE_URL}/api/org/v1/auth/refresh`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ refreshToken: stored }),
    });
    if (!response.ok) return null;
    const payload = (await response.json()) as { data?: { accessToken?: string; refreshToken?: string } };
    const nextAccess = payload.data?.accessToken;
    if (!nextAccess || localStorage.getItem(REFRESH_KEY) !== stored) return null;
    localStorage.setItem(TOKEN_KEY, nextAccess);
    if (payload.data?.refreshToken) localStorage.setItem(REFRESH_KEY, payload.data.refreshToken);
    return nextAccess;
  } catch {
    return null;
  }
}

export const api = createApiClient({
  baseUrl: API_BASE_URL,
  mediaScope: "organization",
  getToken: () => localStorage.getItem(TOKEN_KEY),
  refreshToken: refreshOrgSession,
  onUnauthorized: () => window.dispatchEvent(new CustomEvent("starpage:org-unauthorized")),
});
