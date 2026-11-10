import { defineStore } from "pinia";

import type { AuthSession, Plan, PointAccount, ProfileResponse, Subscription, User } from "../types";
import { api, REFRESH_KEY, TOKEN_KEY } from "../lib/api";

type SessionState = {
  token: string;
  signedIn: boolean;
  loading: boolean;
  user: User | null;
  account: PointAccount | null;
  plan: Plan | null;
  subscription: Subscription | null;
  stats: Record<string, number>;
};

export const useSessionStore = defineStore("session", {
  state: (): SessionState => ({
    token: "",
    signedIn: false,
    loading: true,
    user: null,
    account: null,
    plan: null,
    subscription: null,
    stats: {},
  }),
  getters: {
    displayName: (state) => state.user?.nickname || "创作者",
    balance: (state) => state.account?.balance ?? 0,
    initial: (state) => (state.user?.nickname || "星").slice(0, 1),
  },
  actions: {
    applySession(session: AuthSession) {
      localStorage.setItem(TOKEN_KEY, session.accessToken);
      localStorage.setItem(REFRESH_KEY, session.refreshToken);
      this.token = session.accessToken;
      this.signedIn = true;
      this.user = session.user;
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
      const token = localStorage.getItem(TOKEN_KEY);
      if (!token) {
        this.clear();
        return false;
      }
      this.token = token;
      try {
        const profile = await api.get<ProfileResponse>("/api/v1/me");
        this.applyProfile(profile);
        return true;
      } catch {
        this.clear();
        return false;
      }
    },
    async login(account: string, password: string) {
      const session = await api.post<AuthSession>("/api/v1/auth/login", {
        type: "password",
        account,
        password,
      });
      this.applySession(session);
      return session;
    },
    async loginWithSMS(phone: string, code: string) {
      const session = await api.post<AuthSession>("/api/v1/auth/login", {
        type: "sms",
        account: phone,
        code,
      });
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
      const session = await api.post<AuthSession>("/api/v1/auth/register", input);
      this.applySession(session);
      return session;
    },
    async refreshProfile() {
      const profile = await api.get<ProfileResponse>("/api/v1/me");
      this.applyProfile(profile);
    },
    async logout() {
      try {
        await api.post("/api/v1/auth/logout");
      } catch {
        // Local sign-out must still succeed when the server session expired.
      }
      this.clear();
    },
    clear() {
      localStorage.removeItem(TOKEN_KEY);
      localStorage.removeItem(REFRESH_KEY);
      this.$patch({
        token: "",
        signedIn: false,
        loading: false,
        user: null,
        account: null,
        plan: null,
        subscription: null,
        stats: {},
      });
    },
  },
});
