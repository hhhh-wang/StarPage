<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from "vue";
import { useRoute, useRouter } from "vue-router";
import { storeToRefs } from "pinia";

import AppIcon from "./components/AppIcon.vue";
import ToastHost from "./components/ToastHost.vue";
import { api, SITE_BASE_URL } from "./lib/api";
import { useSessionStore } from "./stores/session";

const route = useRoute();
const router = useRouter();
const session = useSessionStore();
const { user, account, signedIn, plan } = storeToRefs(session);
const mobileNavOpen = ref(false);
const navigationMedia = window.matchMedia("(max-width: 760px)");
const narrowViewport = ref(navigationMedia.matches);
const userMenuOpen = ref(false);
const unread = computed(() => session.unreadNotifications ?? 0);
const menuTrigger = ref<HTMLButtonElement | null>(null);
const closeTrigger = ref<HTMLButtonElement | null>(null);
const userTrigger = ref<HTMLButtonElement | null>(null);
const userArea = ref<HTMLElement | null>(null);
const content = ref<HTMLElement | null>(null);

const isAuthRoute = computed(() => Boolean(route.meta.publicLayout));
const activeNav = computed(() => {
  if (route.path.startsWith("/works") || route.path.startsWith("/create") || route.path.startsWith("/cards")) return "works";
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
const showReturnLink = computed(() =>
  ["works", "jobs", "billing", "assignments", "assets", "audio", "favorites", "roles", "tools"].includes(String(route.name)),
);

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

async function openNavigation() {
  mobileNavOpen.value = true;
  await nextTick();
  closeTrigger.value?.focus();
}

async function closeNavigation() {
  closeMenus();
  await nextTick();
  menuTrigger.value?.focus();
}

function escapeMenu() {
  if (userMenuOpen.value) {
    userMenuOpen.value = false;
    userTrigger.value?.focus();
  } else if (mobileNavOpen.value) {
    void closeNavigation();
  }
}

function dismissUser(event: Event) {
  if (!userArea.value?.contains(event.target as Node)) userMenuOpen.value = false;
}

function onNavigationClick(path: string) {
  if (route.fullPath !== path) return;
  if (mobileNavOpen.value) void closeNavigation();
  else if (userMenuOpen.value) escapeMenu();
}

async function searchWorks() {
  await router.push("/works");
  await nextTick();
  content.value?.querySelector<HTMLInputElement>("#studio-work-search")?.focus();
}

function onNavigationResize(event: MediaQueryListEvent) {
  narrowViewport.value = event.matches;
  closeMenus();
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

watch(() => signedIn.value ? user.value?.id : undefined, async (userId, _, onCleanup) => {
  session.unreadNotifications = null;
  if (!userId || route.name === "profile") return;
  let current = true;
  onCleanup(() => { current = false; });
  try {
    const response = await api.get<{ unread: number }>("/api/v1/me/notifications");
    if (current && session.unreadNotifications === null) session.unreadNotifications = response.unread;
  } catch {
    // 个人中心可独立重试，顶栏只显示确认过的计数。
  }
}, { immediate: true });
watch(() => route.fullPath, async () => {
  const fromDrawer = mobileNavOpen.value;
  closeMenus();
  if (fromDrawer) {
    await nextTick();
    content.value?.focus({ preventScroll: true });
  }
});

onMounted(() => {
  navigationMedia.addEventListener("change", onNavigationResize);
  window.addEventListener("starpage:unauthorized", onUnauthorized);
  document.addEventListener("pointerdown", dismissUser);
  document.addEventListener("focusin", dismissUser);
});

onBeforeUnmount(() => {
  window.removeEventListener("starpage:unauthorized", onUnauthorized);
  navigationMedia.removeEventListener("change", onNavigationResize);
  document.removeEventListener("pointerdown", dismissUser);
  document.removeEventListener("focusin", dismissUser);
});
</script>

<template>
  <div v-if="isAuthRoute" class="auth-root">
    <RouterView />
  </div>

  <main v-else-if="route.name === 'editor'" ref="content" id="studio-main-content" class="studio-content" tabindex="-1" :aria-label="pageTitle">
    <RouterView />
  </main>

  <div v-else class="studio-shell" @keydown.esc="escapeMenu">
    <a class="skip-link" href="#studio-main-content" :inert="mobileNavOpen">跳到页面内容</a>
    <button class="mobile-scrim" :class="{ show: mobileNavOpen }" tabindex="-1" aria-hidden="true" @click="closeNavigation" />
    <aside
      id="studio-navigation"
      class="studio-sidebar"
      :class="{ 'is-open': mobileNavOpen }"
      :inert="narrowViewport && !mobileNavOpen"
      :role="narrowViewport ? 'dialog' : undefined"
      :aria-modal="mobileNavOpen || undefined"
      aria-label="星页创作空间"
    >
      <div class="studio-brand-row">
        <RouterLink class="studio-brand" to="/" @click="onNavigationClick('/')">
          <span class="starpage-mark" aria-hidden="true"></span>
          <strong>星页 <span>Studio</span></strong>
        </RouterLink>
        <button ref="closeTrigger" class="icon-button mobile-menu-button" aria-label="关闭导航" @click="closeNavigation">
          <AppIcon name="close" :size="18" />
        </button>
      </div>

      <RouterLink class="create-main-button" to="/create/book" @click="onNavigationClick('/create/book')">
        <AppIcon name="plus" :size="19" /> 开始创作
      </RouterLink>

      <nav class="primary-nav" aria-label="工作台导航">
        <template v-for="item in navItems" :key="item.key">
          <p v-if="item.key === 'home'" class="nav-label">创作空间</p>
          <p v-if="item.key === 'favorites'" class="nav-label">资源与管理</p>
          <RouterLink :to="item.to" :class="{ active: activeNav === item.key }" @click="onNavigationClick(item.to)"
            :aria-current="activeNav === item.key ? 'page' : undefined">
            <AppIcon :name="item.icon" :size="19" />
            <span>{{ item.label }}</span>
          </RouterLink>
        </template>
      </nav>

      <div ref="userArea" class="sidebar-user">
        <button ref="userTrigger" class="user-trigger" :aria-expanded="userMenuOpen" aria-controls="studio-user-menu"
          @click="userMenuOpen = !userMenuOpen">
          <span class="avatar">{{ session.initial }}</span>
          <span class="user-copy">
            <strong>{{ user?.nickname || "创作者" }}</strong>
            <small>{{ plan?.name || "账户设置" }}</small>
          </span>
          <AppIcon name="more" :size="18" />
        </button>
        <Transition name="fade">
          <div v-if="userMenuOpen" id="studio-user-menu" class="user-popover">
            <RouterLink to="/profile" @click="onNavigationClick('/profile')"><AppIcon name="user" :size="17" />个人资料</RouterLink>
            <RouterLink to="/billing" @click="onNavigationClick('/billing')"><AppIcon name="credit" :size="17" />积分明细</RouterLink>
            <a :href="SITE_BASE_URL" target="_blank" rel="noreferrer"><AppIcon name="external" :size="17" />前往公共站</a>
            <button @click="signOut"><AppIcon name="logout" :size="17" />退出登录</button>
          </div>
        </Transition>
      </div>
    </aside>

    <section class="studio-main" :inert="mobileNavOpen">
      <header class="studio-topbar">
        <div class="topbar-leading">
          <button ref="menuTrigger" class="icon-button mobile-menu-button" aria-label="打开导航" :aria-expanded="mobileNavOpen"
            aria-controls="studio-navigation" @click="openNavigation">
            <AppIcon name="menu" :size="20" />
          </button>
          <RouterLink v-if="showReturnLink" class="back-to-studio" to="/" aria-label="返回工作台">
            <AppIcon name="chevron-left" :size="17" /> 工作台
          </RouterLink>
          <h1 :class="{ 'visually-hidden': showReturnLink }">{{ pageTitle }}</h1>
        </div>
        <div class="topbar-actions">
          <button class="topbar-search" @click="searchWorks">
            <AppIcon name="search" :size="18" />
            <span>搜索作品</span>
          </button>
          <RouterLink class="icon-button has-indicator" aria-label="通知" to="/profile?tab=notifications">
            <AppIcon name="bell" :size="19" />
            <span v-if="unread" class="indicator">{{ unread > 9 ? "9+" : unread }}</span>
          </RouterLink>
          <RouterLink class="points-pill" to="/billing" :aria-label="(account?.balance ?? 0) + ' 积分，查看会员权益'">
            <AppIcon name="sparkles" :size="16" />
            <strong>{{ session.formattedBalance }}</strong>
            <span>积分</span>
          </RouterLink>
          <RouterLink class="topbar-avatar" to="/profile" aria-label="个人中心">{{ session.initial }}</RouterLink>
        </div>
      </header>

      <main ref="content" id="studio-main-content" class="studio-content" tabindex="-1">
        <RouterView />
      </main>
    </section>

    <nav :inert="mobileNavOpen" class="mobile-bottom-nav" aria-label="移动端导航">
      <RouterLink to="/" :class="{ active: activeNav === 'home' }"><AppIcon name="home" /><span>工作台</span></RouterLink>
      <RouterLink to="/works" :class="{ active: activeNav === 'works' }"><AppIcon name="book" /><span>作品</span></RouterLink>
      <button class="mobile-create" aria-label="开始创作" @click="router.push('/create/book')"><AppIcon name="plus" :size="23" /></button>
      <RouterLink to="/tools" :class="{ active: activeNav === 'tools' }"><AppIcon name="wand" /><span>工具</span></RouterLink>
      <RouterLink to="/profile" :class="{ active: route.path === '/profile' }"><AppIcon name="user" /><span>我的</span></RouterLink>
    </nav>
  </div>

  <ToastHost v-if="!isAuthRoute" />
</template>
