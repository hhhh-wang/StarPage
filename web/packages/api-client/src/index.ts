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
};

export type RequestOptions = Omit<RequestInit, "body"> & {
  body?: unknown;
  query?: Record<string, string | number | boolean | null | undefined>;
};

export type ApiClient = ReturnType<typeof createApiClient>;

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

  // 并发请求共享同一次刷新，避免多个 401 同时触发令牌轮换。
  async function refreshAccessToken(): Promise<string | null> {
    if (!options.refreshToken) return null;
    if (!refreshing) {
      refreshing = options.refreshToken().finally(() => {
        refreshing = null;
      });
    }
    return refreshing;
  }

  async function request<T>(path: string, requestOptions: RequestOptions = {}): Promise<T> {
    return send<T>(path, requestOptions, true);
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

  async function send<T>(path: string, requestOptions: RequestOptions, allowRefresh: boolean): Promise<T> {
    const token = options.getToken?.();
    const headers = new Headers(requestOptions.headers);
    if (!(requestOptions.body instanceof FormData) && requestOptions.body !== undefined) {
      headers.set("Content-Type", "application/json");
    }
    if (token) headers.set("Authorization", `Bearer ${token}`);
    headers.set("Accept", "application/json");

    const response = await fetcher(`${baseUrl}${path}${buildQuery(requestOptions.query)}`, {
      ...requestOptions,
      headers,
      body:
        requestOptions.body === undefined
          ? undefined
          : requestOptions.body instanceof FormData
            ? requestOptions.body
            : JSON.stringify(requestOptions.body),
    });

    const contentType = response.headers.get("content-type") ?? "";
    if (!contentType.includes("application/json")) {
      if (!response.ok) {
        throw new ApiError(response.statusText || "请求失败", response.status, response.status);
      }
      return (await response.text()) as T;
    }

    const payload = (await response.json().catch(() => null)) as
      | ApiEnvelope<T>
      | ApiErrorPayload
      | null;

    if (!response.ok) {
      const error = (payload ?? {}) as ApiErrorPayload;
      // 401 且存在刷新令牌时先刷新并重放一次，避免用户每两小时被动掉线。
      if (response.status === 401 && allowRefresh && options.refreshToken) {
        const refreshed = await refreshAccessToken();
        if (refreshed) {
          return send<T>(path, requestOptions, false);
        }
      }
      if (response.status === 401) options.onUnauthorized?.();
      throw new ApiError(
        error.message || response.statusText || "请求失败",
        response.status,
        error.code ?? response.status,
        error.requestId,
      );
    }

    if (!payload || !("code" in payload)) {
      throw new ApiError("响应格式不正确", response.status, "invalid_response");
    }
    if (payload.code !== 0) {
      const error = payload as ApiErrorPayload;
      throw new ApiError(
        error.message || "请求失败",
        response.status,
        error.code ?? response.status,
        error.requestId,
      );
    }
    return (payload as ApiEnvelope<T>).data;
  }

  return {
    request,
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
