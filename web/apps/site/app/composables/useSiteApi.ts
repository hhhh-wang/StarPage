import { createApiClient } from "@starpage/api-client";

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

export function useSiteApi() {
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
    getToken: () => token.value,
    // 刷新令牌轮换后写回 Cookie，保证 SSR 与客户端读到同一份会话。
    refreshToken: async () => {
      if (!refreshToken.value) return null;
      try {
        const response = await fetch(`${baseURL}/api/v1/auth/refresh`, {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({ refreshToken: refreshToken.value }),
        });
        if (!response.ok) return null;
        const payload = (await response.json()) as { data?: { accessToken?: string; refreshToken?: string } };
        const nextAccess = payload.data?.accessToken;
        const nextRefresh = payload.data?.refreshToken;
        if (!nextAccess) return null;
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
    get<T>(path: string, query?: Record<string, string | number | boolean | null | undefined>) {
      return client.get<T>(path, query);
    },
    post<T>(path: string, body?: unknown) {
      return client.post<T>(path, body);
    },
    patch<T>(path: string, body?: unknown) {
      return client.patch<T>(path, body);
    },
    put<T>(path: string, body?: unknown) {
      return client.put<T>(path, body);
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
  const api = useSiteApi();
  const user = useState<SiteUser | null>("site-user", () => null);
  const balance = useState<number>("site-balance", () => 0);
  const loaded = useState<boolean>("site-auth-loaded", () => false);

  async function load() {
    if (loaded.value) return user.value;
    loaded.value = true;
    if (!api.token.value) return null;
    try {
      const profile = await api.get<{ user: SiteUser; account: { balance: number } }>("/api/v1/me");
      user.value = profile.user;
      balance.value = profile.account.balance;
    } catch {
      api.token.value = null;
      api.refreshToken.value = null;
      user.value = null;
    }
    return user.value;
  }

  async function login(account: string, password: string) {
    const session = await api.post<SiteAuthSession>("/api/v1/auth/login", {
      type: "password",
      account,
      password,
    });
    api.token.value = session.accessToken;
    api.refreshToken.value = session.refreshToken;
    user.value = session.user;
    balance.value = session.account.balance;
    loaded.value = true;
    return session;
  }

  async function loginWithSMS(phone: string, code: string) {
    const session = await api.post<SiteAuthSession>("/api/v1/auth/login", {
      type: "sms",
      account: phone,
      code,
    });
    api.token.value = session.accessToken;
    api.refreshToken.value = session.refreshToken;
    user.value = session.user;
    balance.value = session.account.balance;
    loaded.value = true;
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
    const session = await api.post<SiteAuthSession>("/api/v1/auth/register", payload);
    api.token.value = session.accessToken;
    api.refreshToken.value = session.refreshToken;
    user.value = session.user;
    balance.value = session.account.balance;
    loaded.value = true;
    return session;
  }

  async function logout() {
    try {
      if (api.token.value) await api.post("/api/v1/auth/logout");
    } finally {
      api.token.value = null;
      api.refreshToken.value = null;
      user.value = null;
      balance.value = 0;
      loaded.value = false;
    }
  }

  return {
    user,
    balance,
    loaded,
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
