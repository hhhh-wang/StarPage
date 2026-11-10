import { createApiClient } from "@starpage/api-client";

export const TOKEN_KEY = "starpage.studio.accessToken";
export const REFRESH_KEY = "starpage.studio.refreshToken";
export const API_BASE_URL = (import.meta.env.VITE_API_BASE_URL as string | undefined) ?? "";

async function refreshSession(): Promise<string | null> {
  const stored = localStorage.getItem(REFRESH_KEY);
  if (!stored) return null;
  try {
    const response = await fetch(`${API_BASE_URL}/api/v1/auth/refresh`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ refreshToken: stored }),
    });
    if (!response.ok) return null;
    const payload = (await response.json()) as { data?: { accessToken?: string; refreshToken?: string } };
    const nextAccess = payload.data?.accessToken;
    if (!nextAccess) return null;
    localStorage.setItem(TOKEN_KEY, nextAccess);
    if (payload.data?.refreshToken) localStorage.setItem(REFRESH_KEY, payload.data.refreshToken);
    return nextAccess;
  } catch {
    return null;
  }
}

export const api = createApiClient({
  baseUrl: API_BASE_URL,
  getToken: () => localStorage.getItem(TOKEN_KEY),
  refreshToken: refreshSession,
  onUnauthorized: () => window.dispatchEvent(new CustomEvent("starpage:unauthorized")),
});

export function absoluteApiUrl(path: string): string {
  if (!path) return "";
  if (/^(https?:|data:|blob:)/i.test(path)) return path;
  return `${API_BASE_URL}/${path.replace(/^\//, "")}`;
}

export async function downloadPrivateFile(url: string, fallbackName = "starpage-download"): Promise<void> {
  const token = localStorage.getItem(TOKEN_KEY);
  const response = await fetch(absoluteApiUrl(url), {
    headers: token ? { Authorization: `Bearer ${token}` } : undefined,
  });
  if (!response.ok) {
    let message = "下载失败，请稍后重试";
    try {
      const payload = (await response.json()) as { message?: string };
      if (payload.message) message = payload.message;
    } catch {
      // The response may be binary or empty on upstream failures.
    }
    throw new Error(message);
  }
  const blob = await response.blob();
  const objectURL = URL.createObjectURL(blob);
  const anchor = document.createElement("a");
  anchor.href = objectURL;
  anchor.download = fallbackName;
  document.body.appendChild(anchor);
  anchor.click();
  anchor.remove();
  window.setTimeout(() => URL.revokeObjectURL(objectURL), 4000);
}
