<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from "vue";
import SiteIcon from "~/components/SiteIcon.vue";
import SiteNotifications from "~/components/SiteNotifications.vue";
import SiteToast from "~/components/SiteToast.vue";
import SiteDialog from "~/components/SiteDialog.vue";
import { useSiteApi, useSiteAuth } from "~/composables/useSiteApi";
import { publicLink, studioLink } from "~/utils/public-navigation";
import type { Notice } from "~/types";

const route = useRoute();
const api = useSiteApi();
const auth = useSiteAuth();
const studioBase = String(useRuntimeConfig().public.studioBase);
const mobileOpen = ref(false);
const userMenu = ref(false);
const supportOpen = ref(false);
const signingOut = ref(false);
const userWrap = ref<HTMLElement | null>(null);
const userButton = ref<HTMLButtonElement | null>(null);
const year = new Date().getFullYear();

const { data: notices } = await useAsyncData("site-notices", () => api.get<Notice[]>("/api/public/v1/cms/notices"));
const { data: configuration, error: configError, refresh: refreshConfig } = await useAsyncData("site-public-config", () =>
  api.get<{ site: { supportEmail?: string; supportPhone?: string; icpNumber?: string } }>("/api/v1/public/config"),
);
const latestNotice = computed(() => notices.value?.[0]);
const noticeLink = computed(() => publicLink(latestNotice.value?.link, studioBase));
const supportEmail = computed(() => {
  const value = configuration.value?.site.supportEmail?.trim() || "";
  return /^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(value) && !/\.(example|invalid)$/i.test(value) ? value : "";
});
const supportPhone = computed(() => configuration.value?.site.supportPhone?.trim() || "");
const nav = [
  { to: "/", label: "首页" },
  { to: "/square", label: "作品广场" },
  { to: "/blog", label: "博客" },
  { to: "/activities", label: "活动" },
  { to: "/edu", label: "AIGC 教育" },
  { to: "/kids", label: "儿童乐园" },
  { to: "/membership", label: "会员" },
];
const isActive = (path: string) => path === "/" ? route.path === "/" : route.path === path || route.path.startsWith(path + "/");
const initial = computed(() => [...(auth.user.value?.nickname || '星')][0]);

async function logout() {
  if (signingOut.value) return;
  signingOut.value = true;
  try {
    await auth.logout();
    userMenu.value = false;
    mobileOpen.value = false;
    await navigateTo("/");
  } finally {
    signingOut.value = false;
  }
}

async function toggleUser() {
  userMenu.value = !userMenu.value;
  if (userMenu.value) {
    await nextTick();
    userWrap.value?.querySelector<HTMLElement>(".public-user-menu a")?.focus();
  }
}

function closeUser(restore = false) {
  userMenu.value = false;
  if (restore) userButton.value?.focus();
}

function outside(event: PointerEvent) {
  if (!userWrap.value?.contains(event.target as Node)) closeUser();
}

watch(() => route.fullPath, () => {
  mobileOpen.value = false;
  closeUser();
  supportOpen.value = false;
});
onMounted(() => {
  void auth.load();
  document.addEventListener("pointerdown", outside);
});
onBeforeUnmount(() => document.removeEventListener("pointerdown", outside));
</script>

<template>
  <div class="public-shell">
    <a href="#site-main" class="site-skip-link">跳到正文</a>
    <div v-if="latestNotice" class="public-announcement">
      <span>{{ latestNotice.title }}：{{ latestNotice.body }}</span>
      <a v-if="noticeLink" :href="noticeLink">
        查看详情 <SiteIcon name="arrow-right" :size="16" />
      </a>
    </div>
    <header class="public-header">
      <NuxtLink class="public-brand" to="/" aria-label="星页首页">
        <span class="starpage-mark" aria-hidden="true"></span>
        <span class="public-brand-copy"><strong>星页</strong><small>StarPage</small></span>
      </NuxtLink>
      <nav class="public-nav" aria-label="主导航">
        <NuxtLink v-for="item in nav" :key="item.to" :to="item.to" :aria-current="isActive(item.to) ? 'page' : undefined">
          {{ item.label }}
        </NuxtLink>
      </nav>
      <div class="public-header-actions">
        <NuxtLink class="header-search" to="/square" aria-label="搜索作品">
          <SiteIcon name="search" :size="21" />
        </NuxtLink>
        <button class="header-help" aria-label="打开帮助与反馈" title="帮助与反馈" @click="supportOpen = true">
          <SiteIcon name="message" :size="20" />
        </button>
        <span v-if="auth.loading.value" class="site-help" role="status">读取账号…</span>
        <template v-else-if="auth.user.value">
          <SiteNotifications />
          <NuxtLink class="header-points" to="/membership">{{ auth.balance.value }} 积分</NuxtLink>
          <div ref="userWrap" class="public-user-wrap" @keydown.esc.prevent="closeUser(true)"
            @focusout="!userWrap?.contains($event.relatedTarget as Node) && closeUser()">
            <button ref="userButton" class="public-user" :aria-expanded="userMenu" aria-controls="public-account-menu"
              :aria-label="auth.user.value.nickname + ' 的账户菜单'" @click="toggleUser">
              <span class="public-avatar">{{ initial }}</span>
              <span>{{ auth.user.value.nickname }}</span>
            </button>
            <div v-if="userMenu" id="public-account-menu" class="public-user-menu">
              <a :href="studioLink(studioBase)">进入创作台</a>
              <NuxtLink to="/membership">会员与积分</NuxtLink>
              <NuxtLink to="/kids">儿童乐园</NuxtLink>
              <a :href="studioLink(studioBase, '/profile')">个人中心</a>
              <button :disabled="signingOut" @click="logout">{{ signingOut ? '退出中…' : '退出登录' }}</button>
            </div>
          </div>
        </template>
        <template v-else>
          <NuxtLink class="login-link" :to="{ path: '/login', query: { redirect: route.fullPath } }">登录</NuxtLink>
          <a class="header-cta" :href="studioLink(studioBase)"><SiteIcon name="sparkles" :size="18" />开始创作</a>
        </template>
        <button class="mobile-menu-trigger" aria-label="打开导航菜单" :aria-expanded="mobileOpen" @click="mobileOpen = true">
          <SiteIcon name="menu" :size="24" />
        </button>
      </div>
    </header>
    <div v-if="auth.loadError.value" class="site-session-error" role="alert">
      <span>账号状态暂时无法读取，你可以继续浏览。</span>
      <button :disabled="auth.loading.value" @click="auth.load()">重试登录状态</button>
    </div>
    <main id="site-main" class="public-main" tabindex="-1"><slot /></main>

    <footer class="public-footer">
      <div class="footer-top">
        <div class="footer-brand">
          <NuxtLink class="public-brand" to="/">
            <span class="starpage-mark" aria-hidden="true"></span><strong>星页 StarPage</strong>
          </NuxtLink>
          <p>让灵感成为可以翻阅的故事，<br />让创作成为学习的一部分。</p>
          <button class="footer-contact" @click="supportOpen = true">联系与反馈 <SiteIcon name="arrow-right" :size="17" /></button>
        </div>
        <div class="footer-columns">
          <div>
            <strong>创作与阅读</strong>
            <NuxtLink to="/square">作品广场</NuxtLink>
            <a :href="studioLink(studioBase, '/create/book')">星页创作</a>
            <a :href="studioLink(studioBase, '/tools')">AI 工具</a>
            <NuxtLink to="/membership">会员权益</NuxtLink>
          </div>
          <div>
            <strong>学习与支持</strong>
            <NuxtLink to="/blog?type=tutorial">使用教程</NuxtLink>
            <NuxtLink to="/edu">教育方案</NuxtLink>
            <NuxtLink to="/activities">活动</NuxtLink>
            <button @click="supportOpen = true">联系客服</button>
          </div>
          <div>
            <strong>关于与条款</strong>
            <NuxtLink to="/about">关于星页</NuxtLink>
            <NuxtLink to="/terms">用户协议</NuxtLink>
            <NuxtLink to="/privacy">隐私政策</NuxtLink>
            <NuxtLink to="/privacy#children">未成年人保护</NuxtLink>
          </div>
        </div>
      </div>
      <div class="footer-bottom">
        <span>© {{ year }} StarPage 星页</span>
        <a v-if="configuration?.site.icpNumber" href="https://beian.miit.gov.cn/" target="_blank" rel="noopener">
          {{ configuration.site.icpNumber }}
        </a>
        <NuxtLink to="/terms#aigc">AIGC 内容规范</NuxtLink>
      </div>
    </footer>

    <SiteDialog :open="mobileOpen" title="星页导航" @close="mobileOpen = false">
      <nav class="site-mobile-links" aria-label="移动导航">
        <NuxtLink v-for="item in nav" :key="item.to" :to="item.to" :aria-current="isActive(item.to) ? 'page' : undefined"
          @click="mobileOpen = false">
          {{ item.label }}<SiteIcon name="arrow-right" :size="18" />
        </NuxtLink>
      </nav>
      <div class="site-mobile-account">
        <a :href="studioLink(studioBase)" class="public-primary-cta">进入创作台</a>
        <NuxtLink v-if="!auth.user.value" to="/login" class="public-secondary-cta" @click="mobileOpen = false">登录 / 注册</NuxtLink>
        <button v-else class="public-secondary-cta" :disabled="signingOut" @click="logout">退出登录</button>
      </div>
    </SiteDialog>
    <SiteDialog :open="supportOpen" title="帮助与反馈" @close="supportOpen = false">
      <p class="site-help">创作、会员或课程相关的问题，可通过以下入口联系。</p>
      <div v-if="configError" class="site-error">
        <span>联系信息暂时无法读取。</span><button @click="refreshConfig()">重试</button>
      </div>
      <div class="site-support-links">
        <a v-if="supportEmail" :href="`mailto:${supportEmail}`">
          <SiteIcon name="mail" :size="22" />
          <span><strong>发送邮件</strong><small>{{ supportEmail }}</small></span>
        </a>
        <a v-if="supportPhone" :href="`tel:${supportPhone.replace(/[^+0-9]/g, '')}`">
          <SiteIcon name="phone" :size="22" />
          <span><strong>电话联系</strong><small>{{ supportPhone }}</small></span>
        </a>
        <a :href="studioLink(studioBase, '/profile?tab=feedback')">
          <SiteIcon name="edit" :size="22" />
          <span><strong>提交问题与建议</strong><small>进入创作台个人中心</small></span>
        </a>
        <NuxtLink to="/blog?type=tutorial" @click="supportOpen = false">
          <SiteIcon name="book" :size="22" />
          <span><strong>查看使用教程</strong><small>了解创作流程与常见操作</small></span>
        </NuxtLink>
        <NuxtLink to="/edu#consult" @click="supportOpen = false">
          <SiteIcon name="graduation" :size="22" />
          <span><strong>教育合作咨询</strong><small>学校与机构的课程方案</small></span>
        </NuxtLink>
      </div>
    </SiteDialog>
    <SiteToast />
  </div>
</template>
