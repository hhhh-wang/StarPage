export type ApiEnvelope<T> = {
  code: number;
  data: T;
  message: string;
  requestId: string;
};

export type ApiErrorPayload = {
  code?: number | string;
  message?: string;
  requestId?: string;
};

export class ApiError extends Error {
  readonly status: number;
  readonly code: number | string;
  readonly requestId?: string;

  get commitUnconfirmed(): boolean {
    return Number(this.code) === 1504;
  }

  constructor(message: string, status: number, code: number | string, requestId?: string) {
    super(message);
    this.name = "ApiError";
    this.status = status;
    this.code = code;
    this.requestId = requestId;
  }
}

export type ApiClientOptions = {
  baseUrl?: string;
  getToken?: () => string | null | undefined;
  onUnauthorized?: () => void;
  /** 访问令牌过期时调用；返回新令牌则自动重放一次原请求。 */
  refreshToken?: () => Promise<string | null>;
  fetcher?: typeof fetch;
  mediaScope?: "user" | "admin" | "organization";
};

export type MediaSource = { url: string; release: () => void };

export type RequestOptions = Omit<RequestInit, "body"> & {
  body?: unknown;
  query?: Record<string, string | number | boolean | null | undefined>;
};

export type ApiClient = ReturnType<typeof createApiClient>;

export function createRequestKey(): string {
  const random = globalThis.crypto;
  if (typeof random?.randomUUID === "function") return random.randomUUID();
  if (typeof random?.getRandomValues !== "function") throw new Error("当前浏览器无法创建请求标识，请更新浏览器后重试。");
  const bytes = random.getRandomValues(new Uint8Array(16));
  bytes[6] = (bytes[6]! & 15) | 64;
  bytes[8] = (bytes[8]! & 63) | 128;
  const value = Array.from(bytes, byte => byte.toString(16).padStart(2, "0")).join("");
  return `${value.slice(0, 8)}-${value.slice(8, 12)}-${value.slice(12, 16)}-${value.slice(16, 20)}-${value.slice(20)}`;
}

export function buildQuery(query?: RequestOptions["query"]): string {
  if (!query) return "";
  const params = new URLSearchParams();
  for (const [key, value] of Object.entries(query)) {
    if (value === undefined || value === null || value === "") continue;
    params.set(key, String(value));
  }
  const encoded = params.toString();
  return encoded ? `?${encoded}` : "";
}

export function createApiClient(options: ApiClientOptions = {}) {
  const baseUrl = (options.baseUrl ?? "").replace(/\/$/, "");
  const fetcher = options.fetcher ?? fetch;
  let refreshing: Promise<string | null> | null = null;
  let directUploadsAvailable: boolean | undefined;
  let mediaGeneration = 0;
  let sessionGeneration = 0;
  const mediaListeners = new Set<() => void>();
  const mediaSources = new Map<string, { users: number; promise: Promise<string>; controller: AbortController; url: string; disposed: boolean }>();

  function mediaTarget(value: string, pageOrigin: string): { target: URL; trusted: boolean; managed: boolean } {
    const base = new URL(`${baseUrl}/`, pageOrigin);
    const target = new URL(value, base);
    const trusted = target.origin === base.origin;
    const managed = trusted && /^\/api\/(?:public\/v1|v1\/media|admin\/v1\/media|org\/v1\/media)\/(?:assets\/[^/]+\/(?:content|thumb)|artworks\/[^/]+\.svg)$/.test(target.pathname);
    if (managed && options.mediaScope && options.getToken?.()) {
      const prefix = { user: "/api/v1/media", admin: "/api/admin/v1/media", organization: "/api/org/v1/media" }[options.mediaScope];
      target.pathname = target.pathname.replace(/^\/api\/(?:public\/v1|v1\/media|admin\/v1\/media|org\/v1\/media)/, prefix);
    }
    return { target, trusted, managed };
  }

  function resetMedia(): void {
    mediaGeneration++;
    for (const source of mediaSources.values()) {
      source.disposed = true;
      source.controller.abort();
      if (source.url) URL.revokeObjectURL(source.url);
      source.url = "";
    }
    mediaSources.clear();
    for (const listener of mediaListeners) listener();
  }

  function resetSession(): void {
    sessionGeneration++;
    refreshing = null;
    resetMedia();
  }

  function observeMedia(listener: () => void): () => void {
    mediaListeners.add(listener);
    return () => mediaListeners.delete(listener);
  }

  function needsMediaResolution(value: string, pageOrigin = window.location.origin): boolean {
    try { return !!options.getToken?.() && mediaTarget(value, pageOrigin).managed; }
    catch { return false; }
  }

  // 并发请求共享同一次刷新，避免多个 401 同时触发令牌轮换。
  async function refreshAccessToken(): Promise<string | null> {
    if (!options.refreshToken) return null;
    if (!refreshing) {
      const pending = options.refreshToken().finally(() => {
        if (refreshing === pending) refreshing = null;
      });
      refreshing = pending;
    }
    return refreshing;
  }

  async function request<T>(path: string, requestOptions: RequestOptions = {}): Promise<T> {
    const headers = new Headers(requestOptions.headers);
    if (["POST", "PUT", "PATCH", "DELETE"].includes((requestOptions.method || "GET").toUpperCase()) && !headers.has("X-Request-ID")) {
      headers.set("X-Request-ID", createRequestKey());
    }
    let body: BodyInit | undefined;
    try {
      if (requestOptions.body instanceof FormData) {
        const copied = new FormData();
        requestOptions.body.forEach((value, name) => copied.append(name, value));
        body = copied;
      } else if (requestOptions.body !== undefined) body = JSON.stringify(requestOptions.body);
    } catch {
      throw new ApiError("请求内容无法保存，请检查输入", 400, "invalid_request", headers.get("X-Request-ID") || undefined);
    }
    return send<T>(path, { ...requestOptions, headers }, true, body);
  }

  async function assetBlob(url: string, pageOrigin = window.location.origin, init: { signal?: AbortSignal } = {}): Promise<Blob> {
    if (!url.trim()) throw new ApiError("文件地址为空", 400, "invalid_asset_url");
    const { target, trusted } = mediaTarget(url, pageOrigin);
    if (!["http:", "https:"].includes(target.protocol) || target.username || target.password) {
      throw new ApiError("文件地址不受支持", 400, "invalid_asset_url");
    }
    const generation = mediaGeneration;
    const controller = new AbortController();
    const cancel = () => controller.abort();
    const timeout = setTimeout(cancel, 20000);
    if (init.signal?.aborted) controller.abort();
    else init.signal?.addEventListener("abort", cancel, { once: true });
    async function read(allowRefresh: boolean): Promise<Blob> {
      const token = trusted ? options.getToken?.() : null;
      // 外部素材不附带会话；API 文件不跟随重定向，避免凭证被转交给另一地址。
      const response = await fetcher(target.href, {
        headers: token ? { Authorization: `Bearer ${token}` } : undefined,
        credentials: trusted ? "same-origin" : "omit",
        redirect: trusted ? "error" : "follow",
        signal: controller.signal,
      });
      if (generation !== mediaGeneration || trusted && options.getToken?.() !== token) throw new DOMException("媒体会话已改变", "AbortError");
      if (!response.ok) {
        if (trusted && response.status === 401 && allowRefresh && options.refreshToken && await refreshAccessToken()) return read(false);
        if (trusted && response.status === 401) options.onUnauthorized?.();
        const payload = await response.json().catch(() => null) as ApiErrorPayload | null;
        throw new ApiError(payload?.message || "下载失败，请稍后重试", response.status, payload?.code ?? response.status, payload?.requestId);
      }
      const blob = await response.blob();
      if (generation !== mediaGeneration || trusted && options.getToken?.() !== token) throw new DOMException("媒体会话已改变", "AbortError");
      return blob;
    }
    try { return await read(true); }
    finally { clearTimeout(timeout); init.signal?.removeEventListener("abort", cancel); }
  }

  async function mediaSource(value: string, signal?: AbortSignal, pageOrigin = window.location.origin): Promise<MediaSource> {
    if (!value) return { url: "", release: () => {} };
    if (!needsMediaResolution(value, pageOrigin)) {
      const resolved = new URL(value, new URL(`${baseUrl}/`, pageOrigin));
      if (!["http:", "https:", "data:", "blob:"].includes(resolved.protocol) || resolved.username || resolved.password) throw new ApiError("媒体地址不受支持", 400, "invalid_asset_url");
      return { url: resolved.href, release: () => {} };
    }
    const key = `${mediaGeneration}:${value}`;
    let source = mediaSources.get(key);
    if (!source) {
      const entry = { users: 0, promise: Promise.resolve(""), controller: new AbortController(), url: "", disposed: false };
      entry.promise = assetBlob(value, pageOrigin, { signal: entry.controller.signal }).then(blob => {
        if (entry.disposed) throw new DOMException("媒体读取已取消", "AbortError");
        entry.url = URL.createObjectURL(blob);
        return entry.url;
      }).catch(failure => { if (mediaSources.get(key) === entry) mediaSources.delete(key); throw failure; });
      source = entry;
      mediaSources.set(key, entry);
    }
    source.users++;
    let released = false;
    const release = () => {
      if (released) return;
      released = true;
      source!.users--;
      if (source!.users === 0) {
        source!.disposed = true;
        source!.controller.abort();
        if (source!.url) URL.revokeObjectURL(source!.url);
        if (mediaSources.get(key) === source) mediaSources.delete(key);
      }
    };
    let cancel: (() => void) | undefined;
    try {
      const aborted = new Promise<never>((_, reject) => {
        cancel = () => { release(); reject(new DOMException("媒体读取已取消", "AbortError")); };
        if (signal?.aborted) cancel();
        else signal?.addEventListener("abort", cancel, { once: true });
      });
      const url = signal ? await Promise.race([source.promise, aborted]) : await source.promise;
      return { url, release };
    } catch (failure) { release(); throw failure; }
    finally { if (cancel) signal?.removeEventListener("abort", cancel); }
  }

  async function directUpload<T>(file: File): Promise<T | null> {
    if (directUploadsAvailable !== true) {
      if (directUploadsAvailable === false) return null;
      try {
        const config = await request<{ features?: { directUploads?: boolean } }>("/api/v1/public/config");
        directUploadsAvailable = Boolean(config.features?.directUploads);
      } catch {
        directUploadsAvailable = false;
      }
      if (!directUploadsAvailable) return null;
    }
    try {
      const ticket = await request<{
        ticketId: string;
        signature: string;
        uploadUrl: string;
        method: string;
        headers?: Record<string, string>;
      }>("/api/v1/media/direct-uploads", {
        method: "POST",
        body: { filename: file.name, contentType: file.type, size: file.size },
      });
      const headers = new Headers(ticket.headers ?? {});
      const response = await fetcher(ticket.uploadUrl, {
        method: ticket.method || "PUT",
        headers,
        body: file,
      });
      if (!response.ok) throw new ApiError("对象存储上传失败", response.status, response.status);
      return request<T>("/api/v1/media/direct-uploads/complete", {
        method: "POST",
        body: { ticketId: ticket.ticketId, signature: ticket.signature, size: file.size },
      });
    } catch {
      directUploadsAvailable = false;
      return null;
    }
  }

  async function send<T>(path: string, requestOptions: RequestOptions, allowRefresh: boolean, body: BodyInit | undefined): Promise<T> {
    const originalSession = sessionGeneration;
    const token = options.getToken?.();
    const headers = new Headers(requestOptions.headers);
    if (!(requestOptions.body instanceof FormData) && requestOptions.body !== undefined) {
      headers.set("Content-Type", "application/json");
    }
    if (token) headers.set("Authorization", `Bearer ${token}`);
    headers.set("Accept", "application/json");

    const method = (requestOptions.method || "GET").toUpperCase();
    const writing = ["POST", "PUT", "PATCH", "DELETE"].includes(method);
    const traceID = headers.get("X-Request-ID") || undefined;
    const adminReauthentication = method === "POST" && /^\/api\/admin\/v1\/auth\/mfa\/(?:begin|disable)$/.test(path.split(/[?#]/, 1)[0] || "");
    const sessionEndpoint = adminReauthentication || /\/auth\/(?:login|register|refresh|logout|sms(?:\/|$)|password(?:\/|$))/.test(path);
    const assertCurrentSession = () => {
      if (originalSession !== sessionGeneration) throw new ApiError("登录账号已变化，请重新查询当前状态", 0, writing ? 1504 : 1002, traceID);
    };
    let response: Response;
    try {
      response = await fetcher(`${baseUrl}${path}${buildQuery(requestOptions.query)}`, { ...requestOptions, headers, body });
    } catch (error) {
      if (writing) throw new ApiError("操作结果暂未确认，请先查询原请求，避免重复提交", 0, 1504, traceID);
      throw error;
    }

    assertCurrentSession();

    const contentType = response.headers.get("content-type") ?? "";
    if (!contentType.includes("application/json")) {
      if (!response.ok) {
        throw new ApiError(response.statusText || "请求失败", response.status, writing && response.status >= 500 ? 1504 : response.status, traceID);
      }
      if (writing) throw new ApiError("操作响应无法确认，请先查询原请求", response.status, 1504, traceID);
      const text = await response.text();
      assertCurrentSession();
      return text as T;
    }

    const payload = (await response.json().catch(() => null)) as
      | ApiEnvelope<T>
      | ApiErrorPayload
      | null;

    assertCurrentSession();

    if (!response.ok) {
      const error = (payload ?? {}) as ApiErrorPayload;
      // 401 且存在刷新令牌时先刷新并重放一次，避免用户每两小时被动掉线。
      if (response.status === 401 && allowRefresh && options.refreshToken && !sessionEndpoint) {
        const refreshed = await refreshAccessToken();
        assertCurrentSession();
        if (refreshed) {
          return send<T>(path, requestOptions, false, body);
        }
      }
      if (response.status === 401 && !sessionEndpoint) options.onUnauthorized?.();
      throw new ApiError(
        error.message || response.statusText || "请求失败",
        response.status,
        writing && response.status >= 500 && Number(error.code) !== 1503 ? 1504 : error.code ?? response.status,
        error.requestId || traceID,
      );
    }

    if (!payload || typeof payload !== "object" || Array.isArray(payload) || !("code" in payload) || payload.code === 0 && !("data" in payload)) {
      throw new ApiError("响应格式不正确，请查询当前状态", response.status, writing ? 1504 : "invalid_response", traceID);
    }
    if (payload.code !== 0) {
      const error = payload as ApiErrorPayload;
      throw new ApiError(
        error.message || "请求失败",
        response.status,
        writing ? 1504 : error.code ?? response.status,
        error.requestId || traceID,
      );
    }
    return (payload as ApiEnvelope<T>).data;
  }

  return {
    request,
    assetBlob,
    mediaSource,
    needsMediaResolution,
    resetMedia,
    resetSession,
    observeMedia,
    get<T>(path: string, query?: RequestOptions["query"], init?: Omit<RequestOptions, "body" | "query">) {
      return request<T>(path, { ...init, method: "GET", query });
    },
    post<T>(path: string, body?: unknown, init?: Omit<RequestOptions, "body" | "query">) {
      return request<T>(path, { ...init, method: "POST", body });
    },
    put<T>(path: string, body?: unknown, init?: Omit<RequestOptions, "body" | "query">) {
      return request<T>(path, { ...init, method: "PUT", body });
    },
    patch<T>(path: string, body?: unknown, init?: Omit<RequestOptions, "body" | "query">) {
      return request<T>(path, { ...init, method: "PATCH", body });
    },
    delete<T>(path: string, init?: Omit<RequestOptions, "body" | "query">) {
      return request<T>(path, { ...init, method: "DELETE" });
    },
    async upload<T>(path: string, file: File) {
      if (path === "/api/v1/media/uploads") {
        const direct = await directUpload<T>(file);
        if (direct) return direct;
      }
      const body = new FormData();
      body.append("file", file);
      return request<T>(path, { method: "POST", body });
    },
  };
}

export function resolveApiAsset(baseUrl: string, value?: string | null): string {
  if (!value) return "";
  if (/^(https?:|data:|blob:)/i.test(value)) return value;
  return `${baseUrl.replace(/\/$/, "")}/${value.replace(/^\//, "")}`;
}

export function formatApiError(error: unknown): string {
  if (error instanceof ApiError) return error.message;
  if (error instanceof Error) return error.message;
  return "操作失败，请稍后重试";
}
