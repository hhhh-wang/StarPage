<script setup lang="ts">
import { computed, ref } from "vue";
import { useRoute, useRouter } from "vue-router";

import OrgIcon from "../components/OrgIcon.vue";
import { useOrgSession } from "../stores/session";

const route = useRoute();
const router = useRouter();
const session = useOrgSession();
const mobileOpen = ref(false);

const nav = [
  { to: "/dashboard", icon: "dashboard", label: "机构概览", permission: "dashboard.read" },
  { to: "/members", icon: "users", label: "教师与学生", permission: "members.read" },
  { to: "/courses", icon: "courses", label: "课程与班级", permission: "courses.read" },
  { to: "/works", icon: "works", label: "校内作品", permission: "works.read" },
  { to: "/quota", icon: "quota", label: "积分与配额", permission: "quota.read" },
  { to: "/settings", icon: "settings", label: "设置与审计", permission: "settings.write" },
];
const pageTitle = computed(() => String(route.meta.title || "机构后台"));
const visibleNav = computed(() => nav.filter((item) => session.can(item.permission)));
const roleLabel = computed(() => {
  const role = session.admin?.role;
  if (role === "owner") return "机构所有者";
  if (role === "teacher") return "任课教师";
  if (role === "org_admin" || role === "admin") return "机构管理员";
  return "机构成员";
});

async function logout() {
  await session.logout();
  await router.push("/login");
}
</script>

<template>
  <div class="org-shell">
    <button class="org-scrim" :class="{ show: mobileOpen }" aria-label="关闭导航" @click="mobileOpen = false" />
    <aside class="org-sidebar" :class="{ open: mobileOpen }">
      <div class="org-brand"><span class="org-mark"><i>星</i></span><div><strong>星页</strong><small>EDUCATION SPACE</small></div></div>
      <div class="org-switcher"><span class="org-switcher-logo" :style="{ background: session.organization?.brandColor }">{{ session.orgName.slice(0, 1) }}</span><div><strong>{{ session.orgName }}</strong><small>{{ session.organization?.code }} · 机构空间</small></div><OrgIcon name="chevron-down" :size="14" /></div>
      <nav class="org-nav">
        <span class="org-nav-label">SCHOOL WORKSPACE</span>
        <RouterLink v-for="item in visibleNav" :key="item.to" :to="item.to" @click="mobileOpen = false"><OrgIcon :name="item.icon" :size="18" /><span>{{ item.label }}</span></RouterLink>
      </nav>
      <div class="org-sidebar-spacer" />
      <div class="org-security-card"><span><OrgIcon name="shield" :size="17" /></span><div><strong>租户数据已隔离</strong><small>所有查询自动限定当前机构</small></div></div>
      <div class="org-user"><span class="org-avatar">{{ session.displayName.slice(0, 1) }}</span><div><strong>{{ session.displayName }}</strong><small>{{ roleLabel }}</small></div><button @click="logout"><OrgIcon name="logout" :size="16" /></button></div>
    </aside>
    <section class="org-main">
      <header class="org-topbar">
        <div class="org-top-leading"><button class="org-icon-btn mobile" @click="mobileOpen = true"><OrgIcon name="menu" :size="19" /></button><div><span>SCHOOL WORKSPACE / {{ pageTitle }}</span><h1>{{ pageTitle }}</h1></div></div>
        <div class="org-top-actions"><span class="org-term-badge"><i /> 2026 秋季学期</span><button class="org-icon-btn"><OrgIcon name="refresh" :size="17" /></button><a class="org-site-link" href="http://localhost:3000/edu" target="_blank" rel="noreferrer">教育公开页</a><span class="org-top-avatar">{{ session.displayName.slice(0, 1) }}</span></div>
      </header>
      <main class="org-content"><RouterView /></main>
    </section>
  </div>
</template>
