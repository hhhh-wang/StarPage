import { createApiClient } from "@starpage/api-client";

export const TOKEN_KEY = "starpage.studio.accessToken";
export const REFRESH_KEY = "starpage.studio.refreshToken";
export const API_BASE_URL = (import.meta.env.VITE_API_BASE_URL as string | undefined) ?? "";
export const SITE_BASE_URL = (import.meta.env.VITE_SITE_BASE_URL as string | undefined) ?? "http://localhost:3000";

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
  mediaScope: "user",
  getToken: () => localStorage.getItem(TOKEN_KEY),
  refreshToken: refreshSession,
  onUnauthorized: () => window.dispatchEvent(new CustomEvent("starpage:unauthorized")),
});

export function absoluteApiUrl(path: string): string {
  if (!path) return "";
  if (/^(https?:|data:|blob:)/i.test(path)) return path;
  return `${API_BASE_URL}/${path.replace(/^\//, "")}`;
}

type DownloadMetadata = { size: number; mimeType: string };

export async function downloadPrivateFile(url: string, fallbackName = "starpage-download", expected?: DownloadMetadata): Promise<void> {
  const blob = await api.assetBlob(url);
  const actualType = blob.type.split(";", 1)[0].trim().toLowerCase();
  const expectedType = expected?.mimeType?.split(";", 1)[0].trim().toLowerCase();
  if (!blob.size || (expected?.size && blob.size !== expected.size)) {
    throw new Error("下载的文件不完整，请重新下载。");
  }
  if (expectedType && actualType && actualType !== expectedType &&
    actualType !== "application/octet-stream" && expectedType !== "application/octet-stream") {
    throw new Error("下载的文件格式与导出结果不一致，请重新下载。");
  }
  const objectURL = URL.createObjectURL(blob);
  const anchor = document.createElement("a");
  anchor.href = objectURL;
  anchor.download = fallbackName;
  document.body.appendChild(anchor);
  anchor.click();
  anchor.remove();
  window.setTimeout(() => URL.revokeObjectURL(objectURL), 4000);
}
