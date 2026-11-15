<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from "vue";
import { useRoute, useRouter } from "vue-router";
import { storeToRefs } from "pinia";

import AppIcon from "./components/AppIcon.vue";
import ToastHost from "./components/ToastHost.vue";
import { api } from "./lib/api";
import { useSessionStore } from "./stores/session";

const route = useRoute();
const router = useRouter();
const session = useSessionStore();
const { user, account, signedIn, plan } = storeToRefs(session);
const mobileNavOpen = ref(false);
const navigationMedia = window.matchMedia("(max-width: 760px)");
const narrowViewport = ref(navigationMedia.matches);
const userMenuOpen = ref(false);
const unread = ref(0);

const isAuthRoute = computed(() => Boolean(route.meta.publicLayout));
const activeNav = computed(() => {
  if (route.path.startsWith("/works") || route.path.startsWith("/create") || route.path.startsWith("/editor") || route.path.startsWith("/cards")) return "works";
  if (route.path.startsWith("/tools")) return "tools";
  if (route.path.startsWith("/roles")) return "roles";
  if (route.path.startsWith("/learning")) return "learning";
  if (route.path.startsWith("/assignments")) return "assignments";
  if (route.path.startsWith("/assets")) return "assets";
  if (route.path.startsWith("/audio")) return "audio";
  if (route.path.startsWith("/favorites")) return "favorites";
  if (route.path.startsWith("/jobs")) return "jobs";
  if (route.path.startsWith("/billing")) return "billing";
  if (route.path.startsWith("/profile")) return "profile";
  return "home";
});
const pageTitle = computed(() => String(route.meta.title || "工作台"));

const navItems = computed(() => [
  { key: "home", icon: "home", label: "工作台", to: "/" },
  { key: "works", icon: "book", label: "我的作品", to: "/works" },
  { key: "tools", icon: "wand", label: "AI 工具", to: "/tools" },
  { key: "roles", icon: "users", label: "角色库", to: "/roles" },
  ...(user.value?.organizationId && user.value.role === "student" ? [{ key: "learning", icon: "star", label: "学习空间", to: "/learning" }] : []),
  ...(user.value?.organizationId && user.value.role === "student" ? [{ key: "assignments", icon: "calendar", label: "我的作业", to: "/assignments" }] : []),
  { key: "favorites", icon: "bookmark", label: "我的收藏", to: "/favorites" },
  { key: "assets", icon: "image", label: "素材库", to: "/assets" },
  { key: "audio", icon: "mic", label: "我的音频", to: "/audio" },
  { key: "jobs", icon: "clock", label: "任务中心", to: "/jobs" },
  { key: "billing", icon: "credit", label: "积分与会员", to: "/billing" },
]);

function closeMenus() {
  mobileNavOpen.value = false;
  userMenuOpen.value = false;
}

function onNavigationResize(event: MediaQueryListEvent) {
  narrowViewport.value = event.matches;
  mobileNavOpen.value = false;
}

async function loadNotifications() {
  if (!signedIn.value) return;
  try {
    const response = await api.get<{ unread: number }>("/api/v1/me/notifications");
    unread.value = response.unread;
  } catch {
    unread.value = 0;
  }
}

async function signOut() {
  await session.logout();
  closeMenus();
  await router.push("/login");
}

function onUnauthorized() {
  session.clear();
  if (!isAuthRoute.value) void router.push({ path: "/login", query: { redirect: route.fullPath } });
}

watch(signedIn, (value) => {
  if (value) void loadNotifications();
});
watch(() => route.fullPath, closeMenus);

onMounted(async () => {
  navigationMedia.addEventListener("change", onNavigationResize);
  window.addEventListener("starpage:unauthorized", onUnauthorized);
  if (!signedIn.value) await session.hydrate();
  await loadNotifications();
});

onBeforeUnmount(() => {
  window.removeEventListener("starpage:unauthorized", onUnauthorized);
  navigationMedia.removeEventListener("change", onNavigationResize);
});
</script>

<template>
  <div v-if="isAuthRoute" class="auth-root">
    <RouterView />
  </div>

  <div v-else class="studio-shell" @keydown.esc="closeMenus">
    <a class="skip-link" href="#studio-main-content">跳到页面内容</a>
    <button class="mobile-scrim" :class="{ show: mobileNavOpen }" aria-label="关闭导航" @click="closeMenus" />
    <aside id="studio-navigation" class="studio-sidebar" :class="{ 'is-open': mobileNavOpen }" :inert="narrowViewport && !mobileNavOpen">
      <RouterLink class="studio-brand" to="/" @click="closeMenus">
        <span class="brand-mark">星</span>
        <span class="brand-copy">
          <strong>星页 Studio</strong>
          <small>让故事被看见</small>
        </span>
      </RouterLink>

      <button class="create-main-button" @click="router.push('/create/book')">
        <span class="create-main-icon"><AppIcon name="plus" :size="17" /></span>
        <span>开始创作</span>
      </button>

      <nav class="primary-nav" aria-label="工作台导航">
        <p class="nav-label">创作空间</p>
        <RouterLink
          v-for="item in navItems.slice(0, 3)"
          :key="item.key"
          :to="item.to"
          :class="{ active: activeNav === item.key }"
        >
          <AppIcon :name="item.icon" :size="19" />
          <span>{{ item.label }}</span>
        </RouterLink>
        <p class="nav-label nav-label-spaced">资源与管理</p>
        <RouterLink
          v-for="item in navItems.slice(3)"
          :key="item.key"
          :to="item.to"
          :class="{ active: activeNav === item.key }"
        >
          <AppIcon :name="item.icon" :size="19" />
          <span>{{ item.label }}</span>
        </RouterLink>
      </nav>

      <div class="sidebar-spacer" />

      <div class="upgrade-card">
        <span class="upgrade-orb"><AppIcon name="sparkles" :size="18" /></span>
        <strong>{{ plan?.level ? plan.name : "解锁更多灵感" }}</strong>
        <p v-if="plan?.level">查看当前会员权益、积分与使用记录。</p>
        <p v-else>更高页数、更丰富的角色和 4K 动画。</p>
        <RouterLink to="/billing">{{ plan?.level ? "查看权益" : "了解会员" }} <AppIcon name="chevron-right" :size="14" /></RouterLink>
      </div>

      <div class="sidebar-user">
        <button class="user-trigger" :aria-expanded="userMenuOpen" aria-controls="studio-user-menu" @click.stop="userMenuOpen = !userMenuOpen">
          <span class="avatar">{{ session.initial }}</span>
          <span class="user-copy">
            <strong>{{ user?.nickname || "创作者" }}</strong>
            <small>{{ account?.balance ?? 0 }} 积分</small>
          </span>
          <AppIcon name="more" :size="17" />
        </button>
        <Transition name="fade">
          <div v-if="userMenuOpen" id="studio-user-menu" class="user-popover">
            <RouterLink to="/profile" @click="closeMenus">个人资料</RouterLink>
            <RouterLink to="/billing" @click="closeMenus">积分明细</RouterLink>
            <a href="http://localhost:3000" target="_blank" rel="noreferrer">前往公共站</a>
            <button @click="signOut"><AppIcon name="logout" :size="15" />退出登录</button>
          </div>
        </Transition>
      </div>
    </aside>

    <section class="studio-main">
      <header class="studio-topbar">
        <div class="topbar-leading">
          <button class="icon-button mobile-menu-button" aria-label="打开导航" :aria-expanded="mobileNavOpen" aria-controls="studio-navigation" @click="mobileNavOpen = true">
            <AppIcon name="menu" :size="20" />
          </button>
          <div>
            <span class="topbar-context">星页创作空间</span>
            <h1>{{ pageTitle }}</h1>
          </div>
        </div>
        <div class="topbar-actions">
          <button class="topbar-search" @click="router.push('/works')">
            <AppIcon name="search" :size="17" />
            <span>搜索作品</span>
          </button>
          <button class="icon-button has-indicator" aria-label="通知" @click="router.push('/profile?tab=notifications')">
            <AppIcon name="bell" :size="19" />
            <span v-if="unread" class="indicator">{{ unread > 9 ? "9+" : unread }}</span>
          </button>
          <RouterLink class="points-pill" to="/billing">
            <span class="points-gem">✦</span>
            <strong>{{ account?.balance ?? 0 }}</strong>
            <span>积分</span>
          </RouterLink>
          <RouterLink class="topbar-avatar" to="/profile" aria-label="个人中心">{{ session.initial }}</RouterLink>
        </div>
      </header>

      <main id="studio-main-content" class="studio-content" tabindex="-1">
        <RouterView />
      </main>
    </section>

    <nav class="mobile-bottom-nav" aria-label="移动端导航">
      <RouterLink to="/" :class="{ active: activeNav === 'home' }"><AppIcon name="home" /><span>工作台</span></RouterLink>
      <RouterLink to="/works" :class="{ active: activeNav === 'works' }"><AppIcon name="book" /><span>作品</span></RouterLink>
      <button class="mobile-create" aria-label="开始创作" @click="router.push('/create/book')"><AppIcon name="plus" :size="23" /></button>
      <RouterLink to="/tools" :class="{ active: activeNav === 'tools' }"><AppIcon name="wand" /><span>工具</span></RouterLink>
      <RouterLink to="/profile" :class="{ active: route.path === '/profile' }"><AppIcon name="user" /><span>我的</span></RouterLink>
    </nav>

    <ToastHost />
  </div>
</template>
