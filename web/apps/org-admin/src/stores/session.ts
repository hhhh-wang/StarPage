import { defineStore } from "pinia";

import type { OrgAdmin, Organization, OrgProfile, OrgSession } from "../types";
import { api, REFRESH_KEY, TOKEN_KEY } from "../lib/api";

export const useOrgSession = defineStore("org-session", {
  state: () => ({
    token: "",
    signedIn: false,
    loading: true,
    admin: null as OrgAdmin | null,
    organization: null as Organization | null,
    permissions: [] as string[],
  }),
  getters: {
    displayName: (state) => state.admin?.displayName || "机构管理员",
    orgName: (state) => state.organization?.name || "机构空间",
  },
  actions: {
    can(permission: string) {
      return this.permissions.includes(permission);
    },
    applySession(session: OrgSession) {
      localStorage.setItem(TOKEN_KEY, session.accessToken);
      if (session.refreshToken) localStorage.setItem(REFRESH_KEY, session.refreshToken);
      this.token = session.accessToken;
      this.signedIn = true;
      this.loading = false;
      this.admin = session.admin;
      this.organization = session.organization;
    },
    applyProfile(profile: OrgProfile) {
      this.admin = profile.admin;
      this.organization = profile.organization;
      this.permissions = profile.permissions;
      this.signedIn = true;
      this.loading = false;
    },
    async login(organizationCode: string, username: string, password: string) {
      const session = await api.post<OrgSession>("/api/org/v1/auth/login", {
        organizationCode,
        username,
        password,
      });
      this.applySession(session);
      const profile = await api.get<OrgProfile>("/api/org/v1/auth/me");
      this.applyProfile(profile);
    },
    async hydrate() {
      const token = localStorage.getItem(TOKEN_KEY);
      if (!token) {
        this.clear();
        return false;
      }
      this.token = token;
      try {
        const profile = await api.get<OrgProfile>("/api/org/v1/auth/me");
        this.applyProfile(profile);
        return true;
      } catch {
        this.clear();
        return false;
      }
    },
    async logout() {
      try {
        await api.post("/api/org/v1/auth/logout");
      } catch {
        // Local sign-out remains available if the org token expired.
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
        admin: null,
        organization: null,
        permissions: [],
      });
    },
  },
});
