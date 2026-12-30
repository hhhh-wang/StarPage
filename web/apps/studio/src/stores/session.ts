import { defineStore } from "pinia";
import { ApiError } from "@starpage/api-client";
import { validUserSession } from "../../../../packages/api-client/src/identity";

import type { AuthSession, Plan, PointAccount, ProfileResponse, Subscription, User } from "../types";
import { api, REFRESH_KEY, TOKEN_KEY } from "../lib/api";

type SessionState = {
  generation: number;
  token: string;
  signedIn: boolean;
  loading: boolean;
  user: User | null;
  account: PointAccount | null;
  plan: Plan | null;
  subscription: Subscription | null;
  stats: Record<string, number>;
  unreadNotifications: number | null;
};

export const useSessionStore = defineStore("session", {
  state: (): SessionState => ({
    generation: 0,
    token: "",
    signedIn: false,
    loading: true,
    user: null,
    account: null,
    plan: null,
    subscription: null,
    stats: {},
    unreadNotifications: null,
  }),
  getters: {
    displayName: (state) => state.user?.nickname || "创作者",
    balance: (state) => state.account?.balance ?? 0,
    formattedBalance(): string {
      return this.balance.toLocaleString("zh-CN");
    },
    initial: (state) => (state.user?.nickname || "星").slice(0, 1),
  },
  actions: {
    applySession(session: AuthSession) {
      if (!validUserSession(session)) throw new ApiError("登录结果暂未确认，请重新登录。", 200, 1504);
      this.generation++;
      localStorage.setItem(TOKEN_KEY, session.accessToken);
      localStorage.setItem(REFRESH_KEY, session.refreshToken);
      api.resetSession?.();
      this.token = session.accessToken;
      this.signedIn = true;
      this.user = session.user;
      this.unreadNotifications = null;
      this.account = session.account;
      this.plan = session.plan ?? null;
      this.subscription = session.subscription ?? null;
      this.loading = false;
    },
    applyProfile(profile: ProfileResponse) {
      this.signedIn = true;
      this.user = profile.user;
      this.account = profile.account;
      this.plan = profile.plan ?? null;
      this.subscription = profile.subscription ?? null;
      this.stats = profile.stats;
      this.loading = false;
    },
    async hydrate() {
      const generation = this.generation;
      const token = localStorage.getItem(TOKEN_KEY);
      if (!token) {
        this.clear();
        return false;
      }
      this.token = token;
      try {
        const profile = await api.get<ProfileResponse>("/api/v1/me");
        if (generation !== this.generation) return this.signedIn;
        this.applyProfile(profile);
        return true;
      } catch {
        if (generation !== this.generation) return this.signedIn;
        this.clear();
        return false;
      }
    },
    async login(account: string, password: string) {
      const generation = ++this.generation;
      const session = await api.post<AuthSession>("/api/v1/auth/login", {
        type: "password",
        account,
        password,
      });
      if (generation !== this.generation) throw new ApiError("登录状态已变化，请核对当前账号", 0, 1504);
      this.applySession(session);
      return session;
    },
    async loginWithSMS(phone: string, code: string) {
      const generation = ++this.generation;
      const session = await api.post<AuthSession>("/api/v1/auth/login", {
        type: "sms",
        account: phone,
        code,
      });
      if (generation !== this.generation) throw new ApiError("登录状态已变化，请核对当前账号", 0, 1504);
      this.applySession(session);
      return session;
    },
    async register(input: {
      phone: string;
      password: string;
      nickname: string;
      inviteCode?: string;
      channelCode?: string;
      agreeTerms: boolean;
      agreePrivacy: boolean;
    }) {
      const generation = ++this.generation;
      const session = await api.post<AuthSession>("/api/v1/auth/register", input);
      if (generation !== this.generation) throw new ApiError("注册状态已变化，请核对当前账号", 0, 1504);
      this.applySession(session);
      return session;
    },
    async refreshProfile() {
      const generation = this.generation;
      const profile = await api.get<ProfileResponse>("/api/v1/me");
      if (generation !== this.generation) throw new ApiError("账号状态已变化，请重新查询", 0, 1002);
      this.applyProfile(profile);
    },
    async logout() {
      const generation = ++this.generation;
      try {
        await api.post("/api/v1/auth/logout");
      } catch {
        // Local sign-out must still succeed when the server session expired.
      }
      if (generation === this.generation) this.clear();
    },
    clear() {
      this.generation++;
      localStorage.removeItem(TOKEN_KEY);
      localStorage.removeItem(REFRESH_KEY);
      api.resetSession?.();
      this.$patch({
        token: "",
        signedIn: false,
        loading: false,
        user: null,
        account: null,
        plan: null,
        subscription: null,
        stats: {},
        unreadNotifications: null,
      });
    },
  },
});
