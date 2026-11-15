import { defineStore } from "pinia";
import { ApiError, createRequestKey, formatApiError } from '@starpage/api-client';

import type { AdminLoginResult, AdminProfile, AdminSession } from "../types";
import { api, REFRESH_KEY, TOKEN_KEY } from "../lib/api";
const hydrations = new WeakMap<object, Promise<boolean>>();

export const useAdminSession = defineStore("admin-session", {
  state: () => ({
    token: "",
    signedIn: false,
    loading: true,
    loadError: '',
    generation: 0,
    admin: null as AdminProfile | null,
    permissions: [] as string[],
  }),
  getters: {
    displayName: (state) => state.admin?.displayName || "管理员",
    roleName: (state) => {
      const roles: Record<string, string> = {
        super_admin: "超级管理员",
        admin_manager: "账号管理员",
        reviewer: "内容审核员",
        finance: "财务管理员",
        operator: "运营管理员",
        auditor: "审计员",
      };
      return roles[state.admin?.role || ""] || state.admin?.role || "";
    },
  },
  actions: {
    applyProfile(profile: AdminProfile) {
      if (!this.signedIn || profile.id !== this.admin?.id) return;
      this.generation++; hydrations.delete(this); this.loading = false;
      this.admin = profile;
      this.permissions = profile.permissions;
    },
    can(permission: string) {
      return this.permissions.includes("*") || this.permissions.includes(permission);
    },
    applySession(session: AdminSession) {
      this.generation++; hydrations.delete(this); this.loadError = '';
      localStorage.setItem(TOKEN_KEY, session.accessToken);
      if (session.refreshToken) localStorage.setItem(REFRESH_KEY, session.refreshToken);
      else localStorage.removeItem(REFRESH_KEY);
      api.resetSession?.();
      this.token = session.accessToken;
      this.signedIn = true;
      this.loading = false;
      this.admin = session.admin;
      this.permissions = session.permissions;
    },
    async login(username: string, password: string, twoFactorCode: string) {
      const generation = ++this.generation; hydrations.delete(this);
      const result = await api.post<AdminLoginResult>("/api/admin/v1/auth/login", {
        username,
        password,
        twoFactorCode,
        requestKey: createRequestKey(),
      });
      if (generation !== this.generation) throw new ApiError("登录状态已变化，请核对当前账号", 0, 1504);
      if ('mfaSetup' in result) {
        this.clear();
        const setup = result.mfaSetup;
        if (!setup || typeof setup.enrollmentId !== 'string' || !setup.enrollmentId || typeof setup.token !== 'string' || !setup.token || typeof setup.secret !== 'string' || !/^[A-Z2-7]{16,128}$/.test(setup.secret) || typeof setup.account !== 'string' || !setup.account || typeof setup.issuer !== 'string' || !setup.issuer || !Number.isFinite(Date.parse(setup.expiresAt))) {
          throw new ApiError('绑定响应暂时无法确认，请重新登录。', 0, 1504);
        }
        return { enrollmentId: setup.enrollmentId, token: setup.token, secret: setup.secret, account: setup.account, issuer: setup.issuer, expiresAt: setup.expiresAt };
      }
      if (typeof result.accessToken !== 'string' || !result.accessToken || !result.admin || !Array.isArray(result.permissions)) throw new ApiError('登录响应暂时无法确认，请重新登录。', 0, 1504);
      this.applySession(result);
      return null;
    },
    async hydrate() {
      const existing = hydrations.get(this); if (existing) return existing;
      const token = localStorage.getItem(TOKEN_KEY);
      if (!token && !localStorage.getItem(REFRESH_KEY)) {
        this.clear();
        return false;
      }
      this.token = token || ''; this.loading = true; this.loadError = '';
      const current = this.generation;
      const task = (async () => { try {
        const admin = await api.get<AdminProfile>("/api/admin/v1/auth/me");
        if (current !== this.generation) return this.signedIn;
        this.admin = admin;
        this.permissions = admin.permissions;
        this.signedIn = true;
        this.loading = false;
        return true;
      } catch (failure) {
        if (current !== this.generation) return this.signedIn;
        if (failure instanceof ApiError && failure.status === 401) this.clear();
        else { this.loadError = formatApiError(failure); this.loading = false; this.signedIn = false; this.admin = null; this.permissions = []; }
        return false;
      } })();
      hydrations.set(this, task);
      try { return await task; } finally { if (hydrations.get(this) === task) hydrations.delete(this); }
    },
    async logout() {
      const generation = ++this.generation; hydrations.delete(this);
      try {
        await api.post("/api/admin/v1/auth/logout");
      } catch {
        // Local sign-out remains available if the admin token has expired.
      }
      if (generation === this.generation) this.clear();
    },
    clear() {
      this.generation++; hydrations.delete(this);
      localStorage.removeItem(TOKEN_KEY);
      localStorage.removeItem(REFRESH_KEY);
      api.resetSession?.();
      this.$patch({ token: "", signedIn: false, loading: false, admin: null, permissions: [], loadError: '' });
    },
  },
});
