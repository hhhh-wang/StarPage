<script setup lang="ts">
import { computed, onMounted, ref, watch } from "vue";

import SiteIcon from "~/components/SiteIcon.vue";
import SiteNotifications from "~/components/SiteNotifications.vue";
import SiteToast from "~/components/SiteToast.vue";
import { useSiteApi, useSiteAuth } from "~/composables/useSiteApi";
import type { Notice } from "~/types";

const route = useRoute();
const auth = useSiteAuth();
const mobileOpen = ref(false);
const userMenu = ref(false);
const supportOpen = ref(false);
const year = new Date().getFullYear();
const api = useSiteApi();
const { data: notices } = await useAsyncData("site-notices", () =>
  api.get<Notice[]>("/api/public/v1/cms/notices").catch(() => [] as Notice[]),
);
const latestNotice = computed(() => notices.value?.[0] || null);

const nav = [
  { to: "/", label: "首页" },
  { to: "/square", label: "作品广场" },
  { to: "/blog", label: "博客" },
  { to: "/activities", label: "活动" },
  { to: "/edu", label: "AIGC 教育" },
  { to: "/kids", label: "儿童乐园" },
  { to: "/membership", label: "会员" },
];

const isActive = (path: string) => path === "/" ? route.path === "/" : route.path.startsWith(path);
const initial = computed(() => auth.user.value?.nickname?.slice(0, 1) || "星");

async function logout() {
  await auth.logout();
  userMenu.value = false;
  mobileOpen.value = false;
  await navigateTo("/");
}

watch(() => route.fullPath, () => {
  mobileOpen.value = false;
  userMenu.value = false;
  supportOpen.value = false;
});

onMounted(() => {
  void auth.load();
});
</script>

<template>
  <div class="public-shell">
    <div class="public-announcement" :class="latestNotice ? `notice-${latestNotice.level}` : ''">
      <template v-if="latestNotice">
        <span>✦ {{ latestNotice.title }}：{{ latestNotice.body }}</span>
        <NuxtLink v-if="latestNotice.link" :to="latestNotice.link">查看详情 <SiteIcon name="arrow-right" :size="13" /></NuxtLink>
      </template>
      <template v-else>
        <span>✦ 星页 1.0 已上线：从故事到成书，用一个下午完成第一本原创绘本。</span>
        <NuxtLink to="/blog/starpage-1-0">看看更新了什么 <SiteIcon name="arrow-right" :size="13" /></NuxtLink>
      </template>
    </div>
    <header class="public-header">
      <NuxtLink class="public-brand" to="/">
        <span class="public-mark"><i>星</i></span>
        <span class="public-brand-copy"><strong>星页</strong><small>STARPAGE</small></span>
      </NuxtLink>
      <nav class="public-nav" aria-label="主导航">
        <NuxtLink v-for="item in nav" :key="item.to" :to="item.to" :class="{ active: isActive(item.to) }">{{ item.label }}</NuxtLink>
      </nav>
      <div class="public-header-actions">
        <NuxtLink class="header-search" to="/square" aria-label="搜索作品"><SiteIcon name="search" :size="18" /></NuxtLink>
        <template v-if="auth.user.value">
          <SiteNotifications />
          <NuxtLink class="header-points" to="/membership"><span>✦</span>{{ auth.balance.value }} 积分</NuxtLink>
          <div class="public-user-wrap">
            <button class="public-user" @click="userMenu = !userMenu"><span class="public-avatar">{{ initial }}</span><span>{{ auth.user.value.nickname }}</span><SiteIcon name="chevron-right" :size="13" /></button>
            <Transition name="site-fade">
              <div v-if="userMenu" class="public-user-menu">
                <a href="http://localhost:5180">进入创作台</a>
                <NuxtLink to="/membership">会员与积分</NuxtLink>
                <NuxtLink v-if="auth.user.value.kidMode" to="/kids">儿童乐园</NuxtLink>
                <button @click="logout">退出登录</button>
              </div>
            </Transition>
          </div>
        </template>
        <template v-else>
          <NuxtLink class="login-link" to="/login">登录</NuxtLink>
          <a class="header-cta" href="http://localhost:5180">开始创作 <SiteIcon name="arrow-right" :size="14" /></a>
        </template>
        <button class="mobile-menu-trigger" aria-label="打开菜单" @click="mobileOpen = true"><SiteIcon name="menu" :size="21" /></button>
      </div>
    </header>

    <Transition name="site-fade">
      <div v-if="mobileOpen" class="mobile-public-menu">
        <div class="mobile-menu-head"><span>星页导航</span><button @click="mobileOpen = false"><SiteIcon name="close" :size="20" /></button></div>
        <nav><NuxtLink v-for="item in nav" :key="item.to" :to="item.to">{{ item.label }}<SiteIcon name="arrow-right" :size="16" /></NuxtLink></nav>
        <div class="mobile-menu-actions"><a href="http://localhost:5180">进入创作台</a><NuxtLink to="/login">登录 / 注册</NuxtLink></div>
      </div>
    </Transition>
    <button v-if="mobileOpen" class="mobile-public-scrim" aria-label="关闭" @click="mobileOpen = false" />

    <main class="public-main"><slot /></main>

    <footer class="public-footer">
      <div class="footer-top">
        <div class="footer-brand">
          <NuxtLink class="public-brand" to="/"><span class="public-mark"><i>星</i></span><span class="public-brand-copy"><strong>星页</strong><small>STARPAGE</small></span></NuxtLink>
          <p>让每一个孩子，都能把自己的故事<br />变成一本会发光的书。</p>
          <div class="footer-socials"><a href="#" aria-label="微信"><SiteIcon name="message" :size="17" /></a><a href="#" aria-label="邮箱"><SiteIcon name="mail" :size="17" /></a><a href="#" aria-label="小程序"><SiteIcon name="grid" :size="17" /></a></div>
        </div>
        <div class="footer-columns">
          <div><strong>产品</strong><NuxtLink to="/square">作品广场</NuxtLink><a href="http://localhost:5180">绘本创作</a><a href="http://localhost:5180/tools">AI 工具</a><NuxtLink to="/membership">会员权益</NuxtLink></div>
          <div><strong>学习与支持</strong><NuxtLink to="/blog">创作博客</NuxtLink><NuxtLink to="/blog?type=tutorial">使用教程</NuxtLink><NuxtLink to="/membership#faq">常见问题</NuxtLink><button @click="supportOpen = true">联系客服</button></div>
          <div><strong>关于</strong><NuxtLink to="/about">关于星页</NuxtLink><NuxtLink to="/edu">教育方案</NuxtLink><NuxtLink to="/activities">合作与活动</NuxtLink><a href="#" @click.prevent="supportOpen = true">加入我们</a></div>
          <div><strong>条款</strong><NuxtLink to="/terms">用户协议</NuxtLink><NuxtLink to="/privacy">隐私政策</NuxtLink><NuxtLink to="/terms#aigc">AIGC 规范</NuxtLink><NuxtLink to="/privacy#children">未成年人保护</NuxtLink></div>
        </div>
      </div>
      <div class="footer-bottom"><span>© {{ year }} StarPage 星页。本作品为功能复刻项目，使用自有设计与素材。</span><span>沪ICP备00000000号 · 沪公网安备00000000000000号</span></div>
    </footer>

    <button class="floating-support" :class="{ open: supportOpen }" @click="supportOpen = !supportOpen"><SiteIcon :name="supportOpen ? 'close' : 'message'" :size="22" /><span v-if="!supportOpen">需要帮助？</span></button>
    <Transition name="site-fade">
      <section v-if="supportOpen" class="support-panel">
        <div class="support-head"><span class="support-mark">星</span><div><strong>星页小助手</strong><small>工作日 9:00 - 18:00</small></div><button @click="supportOpen = false"><SiteIcon name="close" :size="17" /></button></div>
        <p>关于创作、会员或教育合作，都可以找到我们。</p>
        <div class="support-options"><a href="mailto:hello@starpage.example"><SiteIcon name="mail" :size="17" /><span><strong>发送邮件</strong><small>hello@starpage.example</small></span></a><button @click="supportOpen = false"><SiteIcon name="message" :size="17" /><span><strong>在线客服</strong><small>演示环境请使用反馈入口</small></span></button><a href="http://localhost:5180/profile?tab=feedback"><SiteIcon name="flag" :size="17" /><span><strong>提交反馈</strong><small>进入创作台个人中心</small></span></a></div>
        <div class="support-qr"><span>扫码添加小助手</span><div><i /><i /><i /><i /><i /><i /><i /></div><small>演示二维码占位</small></div>
      </section>
    </Transition>
    <SiteToast />
  </div>
</template>
