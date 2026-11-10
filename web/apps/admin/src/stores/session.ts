import { defineStore } from "pinia";

import type { AdminProfile, AdminSession } from "../types";
import { api, REFRESH_KEY, TOKEN_KEY } from "../lib/api";

export const useAdminSession = defineStore("admin-session", {
  state: () => ({
    token: "",
    signedIn: false,
    loading: true,
    admin: null as AdminProfile | null,
    permissions: [] as string[],
  }),
  getters: {
    displayName: (state) => state.admin?.displayName || "管理员",
    roleName: (state) => {
      const roles: Record<string, string> = {
        super_admin: "超级管理员",
        admin_manager: "管理员管理员",
        reviewer: "内容审核员",
        finance: "财务管理员",
        operator: "运营管理员",
        auditor: "审计员",
      };
      return roles[state.admin?.role || ""] || state.admin?.role || "";
    },
  },
  actions: {
    can(permission: string) {
      return this.permissions.includes("*") || this.permissions.includes(permission);
    },
    applySession(session: AdminSession) {
      localStorage.setItem(TOKEN_KEY, session.accessToken);
      if (session.refreshToken) localStorage.setItem(REFRESH_KEY, session.refreshToken);
      this.token = session.accessToken;
      this.signedIn = true;
      this.loading = false;
      this.admin = session.admin;
      this.permissions = session.permissions;
    },
    async login(username: string, password: string, twoFactorCode: string) {
      const session = await api.post<AdminSession>("/api/admin/v1/auth/login", {
        username,
        password,
        twoFactorCode,
      });
      this.applySession(session);
    },
    async hydrate() {
      const token = localStorage.getItem(TOKEN_KEY);
      if (!token) {
        this.clear();
        return false;
      }
      this.token = token;
      try {
        const admin = await api.get<AdminProfile>("/api/admin/v1/auth/me");
        this.admin = admin;
        this.permissions = admin.permissions;
        this.signedIn = true;
        this.loading = false;
        return true;
      } catch {
        this.clear();
        return false;
      }
    },
    async logout() {
      try {
        await api.post("/api/admin/v1/auth/logout");
      } catch {
        // Local sign-out remains available if the admin token has expired.
      }
      this.clear();
    },
    clear() {
      localStorage.removeItem(TOKEN_KEY);
      localStorage.removeItem(REFRESH_KEY);
      this.$patch({ token: "", signedIn: false, loading: false, admin: null, permissions: [] });
    },
  },
});
