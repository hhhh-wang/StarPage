<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import { formatApiError } from '@starpage/api-client';
import OrgIcon from '../components/OrgIcon.vue';
import OrgModal from '../components/OrgModal.vue';
import { api, SITE_BASE_URL } from '../lib/api';
import { orgNavigation } from '../lib/navigation';
import { useOrgSession } from '../stores/session';

const route = useRoute();
const router = useRouter();
const session = useOrgSession();
const collapsed = ref(false);
const mobileOpen = ref(false);
const signingOut = ref(false);
const environment = ref('');
const environmentError = ref('');
const environmentLoading = ref(false);
let disposed = false;

const nav = computed(() => orgNavigation.filter(item =>
  item.permissions.some(permission => session.can(permission))
));
const pageTitle = computed(() => String(route.meta.title || '机构后台'));
const brandColor = computed(() => {
  const color = session.organization?.brandColor;
  return color && /^#[0-9a-f]{6}$/i.test(color) ? color : 'var(--org-green)';
});
const publicURL = computed(() => {
  try {
    const url = new URL('/edu', SITE_BASE_URL);
    return ['http:', 'https:'].includes(url.protocol) && !url.username && !url.password ? url.href : '';
  } catch {
    return '';
  }
});

const environmentLabels: Record<string, string> = {
  development: '开发环境',
  test: '测试环境',
  staging: '预发布环境',
  production: '生产环境',
  demo: '演示环境',
};

async function loadEnvironment() {
  if (environmentLoading.value) return;
  environmentLoading.value = true;
  environmentError.value = '';
  try {
    const data = await api.get<{ environment: string }>('/api/v1/public/config');
    if (!disposed) environment.value = environmentLabels[data.environment] || data.environment || '未提供';
  } catch (failure) {
    if (!disposed) environmentError.value = formatApiError(failure);
  } finally {
    if (!disposed) environmentLoading.value = false;
  }
}

async function logout() {
  if (signingOut.value || !session.signedIn) return;
  mobileOpen.value = false;
  signingOut.value = true;
  // 只标记发起退出的当前路由，保留会话供业务页执行离开检查。
  const source = route.meta;
  source.orgLogoutGeneration = session.generation;
  try {
    await router.push('/login');
  } finally {
    delete source.orgLogoutGeneration;
    signingOut.value = false;
  }
}

watch(() => route.fullPath, async () => {
  mobileOpen.value = false;
  await nextTick();
  if (!disposed) document.getElementById('org-content')?.focus({ preventScroll: true });
});
onMounted(loadEnvironment);
onBeforeUnmount(() => { disposed = true; });
</script>

<template>
  <div class="org-shell org-entry-shell" :class="{ 'is-collapsed': collapsed }">
    <a class="org-skip" href="#org-content">跳到页面内容</a>
    <aside id="org-sidebar" class="org-sidebar" aria-label="机构后台">
      <div class="org-brand">
        <span class="starpage-mark" aria-hidden="true"></span>
        <strong>星页教育</strong>
      </div>
      <div class="org-switcher" role="group" aria-label="当前机构" :title="session.orgName">
        <span class="org-switcher-logo" :style="{ '--org-brand-color': brandColor }" aria-hidden="true">
          {{ Array.from(session.orgName)[0] }}
        </span>
        <div class="org-identity">
          <strong>{{ session.orgName }}</strong>
          <small v-if="session.organization?.code">{{ session.organization.code }}</small>
        </div>
      </div>
      <nav v-if="nav.length" class="org-nav" aria-label="机构主导航">
        <RouterLink
          v-for="item in nav"
          :key="item.to"
          :to="item.to"
          :aria-current="route.path === item.to ? 'page' : undefined"
          :aria-label="item.label"
          :title="collapsed ? item.label : undefined"
        >
          <OrgIcon :name="item.icon" :size="21" />
          <span>{{ item.label }}</span>
        </RouterLink>
      </nav>
      <div class="org-user">
        <span class="org-avatar" :title="session.displayName" aria-hidden="true">
          {{ Array.from(session.displayName)[0] }}
        </span>
        <div class="org-identity">
          <strong :title="session.displayName">{{ session.displayName }}</strong>
          <small>{{ session.roleName }}</small>
        </div>
        <button type="button" aria-label="退出机构登录" title="退出机构登录" :disabled="signingOut" @click="logout">
          <OrgIcon :name="signingOut ? 'clock' : 'logout'" :size="20" />
        </button>
      </div>
    </aside>

    <section class="org-main">
      <header class="org-topbar">
        <div class="org-top-leading">
          <button
            class="org-icon-btn desktop"
            type="button"
            aria-controls="org-sidebar"
            :aria-expanded="!collapsed"
            :aria-label="collapsed ? '展开机构导航' : '收起机构导航'"
            :title="collapsed ? '展开机构导航' : '收起机构导航'"
            @click="collapsed = !collapsed"
          >
            <OrgIcon :name="collapsed ? 'expand' : 'collapse'" :size="21" />
          </button>
          <button
            class="org-icon-btn mobile"
            type="button"
            aria-label="打开机构导航"
            aria-haspopup="dialog"
            :aria-expanded="mobileOpen"
            @click="mobileOpen = true"
          >
            <OrgIcon name="menu" :size="22" />
          </button>
          <h1>
            <span class="org-top-title">机构后台</span>
            <span class="org-brand">
              <span class="starpage-mark" aria-hidden="true"></span>
              <strong>星页教育</strong>
            </span>
          </h1>
          <span v-if="session.admin?.role === 'teacher'" class="org-scope">
            <OrgIcon name="shield" :size="17" />仅限负责班级
          </span>
        </div>
        <div class="org-top-actions">
          <div class="org-runtime-env" role="status" :aria-busy="environmentLoading">
            <button v-if="environmentError" type="button" class="org-text-btn" :title="environmentError" @click="loadEnvironment">
              <OrgIcon name="refresh" :size="16" />重试环境
            </button>
            <span v-else :title="environment">{{ environmentLoading ? '读取环境…' : environment }}</span>
          </div>
          <a v-if="publicURL" class="org-site-link" :href="publicURL" target="_blank" rel="noopener">
            教育公开页<OrgIcon name="external" :size="17" />
          </a>
        </div>
      </header>
      <main id="org-content" class="org-content" :aria-label="pageTitle" tabindex="-1">
        <RouterView />
      </main>
    </section>

    <OrgModal v-if="mobileOpen" open title="机构导航" width="430px" @close="mobileOpen = false">
      <div class="org-switcher" role="group" aria-label="当前机构">
        <span class="org-switcher-logo" :style="{ '--org-brand-color': brandColor }" aria-hidden="true">
          {{ Array.from(session.orgName)[0] }}
        </span>
        <div class="org-identity">
          <strong>{{ session.orgName }}</strong>
          <small v-if="session.organization?.code">{{ session.organization.code }}</small>
        </div>
      </div>
      <nav v-if="nav.length" class="org-mobile-nav" aria-label="移动机构导航">
        <RouterLink
          v-for="item in nav"
          :key="item.to"
          :to="item.to"
          :aria-current="route.path === item.to ? 'page' : undefined"
          @click="mobileOpen = false"
        >
          <OrgIcon :name="item.icon" :size="21" />
          <span>{{ item.label }}</span>
          <OrgIcon :name="route.path === item.to ? 'check' : 'chevron-right'" :size="18" />
        </RouterLink>
      </nav>
      <p v-else-if="!signingOut" class="org-help">当前账号暂无可用的机构页面。</p>
      <div class="org-mobile-account">
        <div class="org-identity">
          <strong>{{ session.displayName }}</strong>
          <small>{{ session.roleName }}</small>
        </div>
        <button type="button" class="org-secondary" :disabled="signingOut" @click="logout">
          <OrgIcon name="logout" :size="18" />{{ signingOut ? '正在退出…' : '退出机构登录' }}
        </button>
      </div>
      <a v-if="publicURL" class="org-site-link" :href="publicURL" target="_blank" rel="noopener">
        教育公开页<OrgIcon name="external" :size="17" />
      </a>
    </OrgModal>
  </div>
</template>
