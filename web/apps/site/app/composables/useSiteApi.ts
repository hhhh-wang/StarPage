import { ApiError, createApiClient, formatApiError, type RequestOptions } from "@starpage/api-client";

export type SiteUser = {
  id: string;
  phone: string;
  nickname: string;
  avatarUrl?: string;
  role: string;
  kidMode: boolean;
  inviteCode?: string;
  organizationId?: string;
  channelId?: string;
  preferredContentLanguage: string;
};

export type SiteAuthSession = {
  accessToken: string;
  refreshToken: string;
  expiresAt: string;
  user: SiteUser;
  account: { balance: number };
};

const clients = new WeakMap<object, ReturnType<typeof createSiteApi>>();
const authRequests = new WeakMap<object, Promise<SiteUser | null>>();

export function useSiteApi() {
  const app = useNuxtApp();
  let client = clients.get(app);
  if (!client) { client = createSiteApi(); clients.set(app, client); }
  return client;
}

function createSiteApi() {
  const config = useRuntimeConfig();
  const baseURL = String(config.public.apiBase || "").replace(/\/$/, "");
  const token = useCookie<string | null>("starpage_site_token", {
    sameSite: "lax",
    maxAge: 60 * 60 * 2,
  });
  const refreshToken = useCookie<string | null>("starpage_site_refresh", {
    sameSite: "lax",
    maxAge: 60 * 60 * 24 * 30,
  });
  const client = createApiClient({
    baseUrl: baseURL,
    mediaScope: "user",
    getToken: () => token.value,
    // 刷新令牌轮换后写回 Cookie，保证 SSR 与客户端读到同一份会话。
    refreshToken: async () => {
      if (!refreshToken.value) return null;
      const previousRefresh = refreshToken.value;
      try {
        const response = await fetch(`${baseURL}/api/v1/auth/refresh`, {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({ refreshToken: previousRefresh }),
        });
        if (!response.ok) return null;
        const payload = (await response.json()) as { data?: { accessToken?: string; refreshToken?: string } };
        const nextAccess = payload.data?.accessToken;
        const nextRefresh = payload.data?.refreshToken;
        if (!nextAccess || refreshToken.value !== previousRefresh) return null;
        token.value = nextAccess;
        if (nextRefresh) refreshToken.value = nextRefresh;
        return nextAccess;
      } catch {
        return null;
      }
    },
  });

  return {
    baseURL,
    client,
    token,
    refreshToken,
    get<T>(path: string, query?: Record<string, string | number | boolean | null | undefined>, init?: Omit<RequestOptions, "body" | "query">) {
      return client.get<T>(path, query, init);
    },
    post<T>(path: string, body?: unknown, init?: Omit<RequestOptions, "body" | "query">) {
      return client.post<T>(path, body, init);
    },
    patch<T>(path: string, body?: unknown) {
      return client.patch<T>(path, body);
    },
    put<T>(path: string, body?: unknown, init?: Omit<RequestOptions, "body" | "query">) {
      return client.put<T>(path, body, init);
    },
    upload<T>(path: string, file: File) {
      return client.upload<T>(path, file);
    },
    delete<T>(path: string) {
      return client.delete<T>(path);
    },
  };
}

export function useSiteAuth() {
  const app = useNuxtApp();
  const api = useSiteApi();
  const user = useState<SiteUser | null>("site-user", () => null);
  const balance = useState<number>("site-balance", () => 0);
  const loaded = useState<boolean>("site-auth-loaded", () => false);
  const loading = useState<boolean>("site-auth-loading", () => false);
  const loadError = useState<string>("site-auth-error", () => "");
  const generation = useState<number>("site-auth-generation", () => 0);

  async function load() {
    const pending = authRequests.get(app);
    if (pending) return pending;
    if (loaded.value) return user.value;
    if (!api.token.value && !api.refreshToken.value) { loaded.value = true; return null; }
    loading.value = true; loadError.value = "";
    const current = generation.value;
    const request = (async () => {
      try {
        const profile = await api.get<{ user: SiteUser; account: { balance: number } }>("/api/v1/me");
        if (current !== generation.value) return user.value;
        user.value = profile.user; balance.value = profile.account.balance; loaded.value = true;
      } catch (failure) {
        if (current !== generation.value) return user.value;
        if (failure instanceof ApiError && failure.status === 401) {
          api.token.value = null; api.refreshToken.value = null; user.value = null; balance.value = 0; loaded.value = true;
          api.client.resetSession?.();
        } else { loadError.value = formatApiError(failure); loaded.value = false; }
      } finally { if (current === generation.value) loading.value = false; }
      return user.value;
    })();
    authRequests.set(app, request);
    try { return await request; } finally { if (authRequests.get(app) === request) authRequests.delete(app); }
  }

  async function login(account: string, password: string) {
    generation.value++; authRequests.delete(app); loadError.value = "";
    const current = generation.value;
    const session = await api.post<SiteAuthSession>("/api/v1/auth/login", {
      type: "password",
      account,
      password,
    });
    if (current !== generation.value) throw new ApiError("登录状态已变化，请核对当前账号", 0, 1504);
    api.token.value = session.accessToken;
    api.refreshToken.value = session.refreshToken;
    api.client.resetSession?.();
    user.value = session.user;
    balance.value = session.account.balance;
    loaded.value = true;
    loading.value = false;
    return session;
  }

  async function loginWithSMS(phone: string, code: string) {
    generation.value++; authRequests.delete(app); loadError.value = "";
    const current = generation.value;
    const session = await api.post<SiteAuthSession>("/api/v1/auth/login", {
      type: "sms",
      account: phone,
      code,
    });
    if (current !== generation.value) throw new ApiError("登录状态已变化，请核对当前账号", 0, 1504);
    api.token.value = session.accessToken;
    api.refreshToken.value = session.refreshToken;
    api.client.resetSession?.();
    user.value = session.user;
    balance.value = session.account.balance;
    loaded.value = true;
    loading.value = false;
    return session;
  }

  async function register(payload: {
    phone: string;
    password: string;
    nickname: string;
    inviteCode?: string;
    channelCode?: string;
    agreeTerms: boolean;
    agreePrivacy: boolean;
  }) {
    generation.value++; authRequests.delete(app); loadError.value = "";
    const current = generation.value;
    const session = await api.post<SiteAuthSession>("/api/v1/auth/register", payload);
    if (current !== generation.value) throw new ApiError("注册状态已变化，请核对当前账号", 0, 1504);
    api.token.value = session.accessToken;
    api.refreshToken.value = session.refreshToken;
    api.client.resetSession?.();
    user.value = session.user;
    balance.value = session.account.balance;
    loaded.value = true;
    loading.value = false;
    return session;
  }

  async function logout() {
    generation.value++; authRequests.delete(app); loading.value = false; loadError.value = "";
    const current = generation.value;
    try {
      if (api.token.value) await api.post("/api/v1/auth/logout");
    } catch {
      // Local sign-out still clears the browser session if the API is unavailable.
    } finally {
      if (current !== generation.value) return;
      api.token.value = null;
      api.refreshToken.value = null;
      api.client.resetSession?.();
      user.value = null;
      balance.value = 0;
      loaded.value = false;
    }
  }

  return {
    user,
    balance,
    loaded,
    loading,
    loadError,
    load,
    login,
    loginWithSMS,
    register,
    logout,
    api,
  };
}

export async function requireSiteAuth(redirect?: string) {
  const auth = useSiteAuth();
  await auth.load();
  if (!auth.user.value) {
    await navigateTo({ path: "/login", query: redirect ? { redirect } : undefined });
    return false;
  }
  return true;
}
