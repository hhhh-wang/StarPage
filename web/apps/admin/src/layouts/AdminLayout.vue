<script setup lang="ts">
import { computed, ref } from "vue";
import { useRoute, useRouter } from "vue-router";
import { storeToRefs } from "pinia";

import AdminIcon from "../components/AdminIcon.vue";
import { useAdminSession } from "../stores/session";

const route = useRoute();
const router = useRouter();
const session = useAdminSession();
const { admin } = storeToRefs(session);
const navOpen = ref(false);

const nav = [
  { to: "/dashboard", icon: "dashboard", label: "运营概览", permission: "dashboard.view" },
  { to: "/users", icon: "users", label: "用户管理", permission: "users.read" },
  { to: "/admins", icon: "shield", label: "管理员账号", permission: "admins.read" },
  { to: "/works", icon: "book", label: "作品管理", permission: "works.read" },
  { to: "/reviews", icon: "shield", label: "审核与举报", permission: "reviews.read" },
  { to: "/billing", icon: "billing", label: "计费与订单", permission: "billing.read" },
  { to: "/ai", icon: "ai", label: "AI 与模型", permission: "ai.read" },
  { to: "/jobs", icon: "jobs", label: "生成任务", permission: "jobs.read" },
  { to: "/cms", icon: "cms", label: "内容运营", permission: "cms.read" },
  { to: "/courses", icon: "book", label: "课程管理", permission: "courses.read" },
  { to: "/system", icon: "settings", label: "系统与审计", permission: "audit.read" },
].filter((item) => session.can(item.permission));

const pageTitle = computed(() => String(route.meta.title || "管理后台"));

async function logout() {
  await session.logout();
  await router.push("/login");
}
</script>

<template>
  <div class="admin-shell">
    <button class="admin-scrim" :class="{ show: navOpen }" aria-label="关闭导航" @click="navOpen = false" />
    <aside class="admin-sidebar" :class="{ open: navOpen }">
      <div class="admin-brand">
        <span class="admin-mark">星</span>
        <div><strong>星页 StarPage</strong><small>PLATFORM CONSOLE</small></div>
      </div>
      <div class="admin-workspace">
        <span class="workspace-avatar">P</span>
        <div><strong>平台运营空间</strong><small>生产环境 · 演示数据</small></div>
        <AdminIcon name="chevron-down" :size="14" />
      </div>
      <nav class="admin-nav">
        <span class="admin-nav-label">WORKSPACE</span>
        <RouterLink v-for="item in nav" :key="item.to" :to="item.to" @click="navOpen = false">
          <AdminIcon :name="item.icon" :size="18" />
          <span>{{ item.label }}</span>
          <i v-if="item.to === '/reviews'" />
        </RouterLink>
      </nav>
      <div class="admin-sidebar-spacer" />
      <div class="admin-health-card">
        <span class="health-dot" />
        <div><strong>服务运行正常</strong><small>API · Worker · Renderer</small></div>
      </div>
      <div class="admin-user">
        <span class="admin-avatar">{{ session.displayName.slice(0, 1) }}</span>
        <div><strong>{{ session.displayName }}</strong><small>{{ session.roleName }}</small></div>
        <button @click="logout"><AdminIcon name="logout" :size="16" /></button>
      </div>
    </aside>

    <section class="admin-main">
      <header class="admin-topbar">
        <div class="admin-top-leading">
          <button class="admin-icon-btn mobile" @click="navOpen = true"><AdminIcon name="menu" :size="19" /></button>
          <div><span>PLATFORM / {{ pageTitle }}</span><h1>{{ pageTitle }}</h1></div>
        </div>
        <div class="admin-top-actions">
          <span class="admin-env"><i /> DEMO ENVIRONMENT</span>
          <button class="admin-icon-btn"><AdminIcon name="bell" :size="18" /></button>
          <a class="admin-site-link" href="http://localhost:3000" target="_blank" rel="noreferrer">查看站点 <AdminIcon name="external" :size="13" /></a>
          <span class="admin-top-avatar">{{ session.displayName.slice(0, 1) }}</span>
        </div>
      </header>
      <main class="admin-content"><RouterView /></main>
    </section>
  </div>
</template>
