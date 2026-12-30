<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import AdminIcon from '../components/AdminIcon.vue';
import AdminModal from '../components/AdminModal.vue';
import { api, SITE_BASE_URL } from '../lib/api';
import { adminNavigation } from '../lib/navigation';
import { useAdminSession } from '../stores/session';

const route = useRoute();
const router = useRouter();
const session = useAdminSession();
const content = ref<HTMLElement | null>(null);
const navOpen = ref(false);
const signingOut = ref(false);
const environment = ref('');
const readingEnvironment = ref(false);
const environmentNames: Record<string, string> = {
  development: '开发环境',
  test: '测试环境',
  production: '生产环境',
};
const navIcons: Record<string, string> = { '/admins': 'admin', '/courses': 'course' };
const avatar = computed(() => Array.from(session.displayName.trim())[0] || '管');
const pageTitle = computed(() => String(route.meta.title || '平台后台'));

function sectionFor(path: string) {
  if (['/billing', '/ai', '/jobs'].includes(path)) return '生成与计费';
  if (['/admins', '/system', '/security', '/access'].includes(path)) return '系统与安全';
  return '日常运营';
}

const navGroups = computed(() => {
  const items = [
    ...adminNavigation.filter(item => session.can(item.permission)),
    { to: '/security', label: '本人账号安全', icon: 'lock' },
  ];
  return ['日常运营', '生成与计费', '系统与安全']
    .map(label => ({ label, items: items.filter(item => sectionFor(item.to) === label) }))
    .filter(group => group.items.length);
});

let viewport: MediaQueryList;
let disposed = false;

async function readEnvironment() {
  if (readingEnvironment.value) return;
  readingEnvironment.value = true;
  try {
    const config = await api.get<{ environment: string }>('/api/v1/public/config');
    if (!disposed) environment.value = config.environment || '';
  } catch {
    if (!disposed) environment.value = '';
  } finally {
    if (!disposed) readingEnvironment.value = false;
  }
}

async function logout() {
  if (signingOut.value) return;
  signingOut.value = true;
  try {
    await session.logout();
    await router.push('/login');
  } finally {
    signingOut.value = false;
  }
}

function closeNavigation() {
  navOpen.value = false;
}

watch(() => route.path, async () => {
  closeNavigation();
  await nextTick();
  content.value?.focus({ preventScroll: true });
  content.value?.scrollIntoView({ block: 'start' });
});

onMounted(() => {
  viewport = window.matchMedia('(max-width: 1000px)');
  viewport.addEventListener('change', closeNavigation);
  void readEnvironment();
});

onBeforeUnmount(() => {
  disposed = true;
  viewport.removeEventListener('change', closeNavigation);
});
</script>

<template>
  <div class="admin-shell console-shell">
    <a class="console-skip" href="#admin-content">跳到页面内容</a>
    <aside class="admin-sidebar">
      <div class="admin-brand">
        <span class="starpage-mark" aria-hidden="true"></span>
        <strong>星页</strong>
      </div>
      <nav class="admin-nav" aria-label="后台主导航">
        <div v-for="group in navGroups" :key="group.label" class="admin-nav-group">
          <span class="admin-nav-label">{{ group.label }}</span>
          <RouterLink v-for="item in group.items" :key="item.to" :to="item.to">
            <AdminIcon :name="navIcons[item.to] || item.icon" :size="20" />
            <span>{{ item.label }}</span>
          </RouterLink>
        </div>
      </nav>
      <div class="admin-user">
        <span class="admin-avatar" aria-hidden="true">{{ avatar }}</span>
        <div class="admin-identity">
          <strong :title="session.displayName">{{ session.displayName }}</strong>
          <small :title="session.roleName">{{ session.roleName }}</small>
        </div>
        <button
          type="button"
          class="admin-icon-btn"
          aria-label="退出管理员登录"
          :title="signingOut ? '正在退出…' : '退出管理员登录'"
          :disabled="signingOut"
          :aria-busy="signingOut"
          @click="logout"
        >
          <AdminIcon name="logout" :size="20" />
        </button>
      </div>
    </aside>

    <section class="admin-main">
      <header class="admin-topbar">
        <div class="admin-top-leading">
          <button
            type="button"
            class="admin-icon-btn mobile"
            aria-label="打开后台导航"
            aria-haspopup="dialog"
            :aria-expanded="navOpen"
            @click="navOpen = true"
          >
            <AdminIcon name="menu" :size="22" />
          </button>
          <div class="admin-brand">
            <span class="starpage-mark" aria-hidden="true"></span>
            <strong>星页</strong>
          </div>
          <h1>平台后台</h1>
          <div class="admin-section-name">
            <AdminIcon name="chevron-right" :size="16" />
            {{ sectionFor(route.path) }}
          </div>
        </div>
        <div class="admin-top-actions">
          <span v-if="readingEnvironment" class="admin-env" role="status">读取环境…</span>
          <span v-else-if="environment" class="admin-env" :class="{ production: environment === 'production' }">
            <AdminIcon name="server" :size="16" />
            {{ environmentNames[environment] || '其他环境' }}
          </span>
          <button v-else type="button" class="admin-env" aria-label="重新读取环境信息" @click="readEnvironment">
            环境未读取
            <AdminIcon name="refresh" :size="16" />
          </button>
          <a class="admin-site-link" :href="SITE_BASE_URL" target="_blank" rel="noopener" aria-label="查看公共站">
            <span>查看公共站</span>
            <AdminIcon name="external" :size="17" />
          </a>
        </div>
      </header>
      <main id="admin-content" ref="content" tabindex="-1" class="admin-content" :aria-label="pageTitle">
        <RouterView />
      </main>
    </section>

    <AdminModal :open="navOpen" title="后台导航" width="480px" @close="closeNavigation">
      <nav class="console-mobile-nav" aria-label="移动后台导航">
        <div v-for="group in navGroups" :key="group.label" class="admin-nav-group">
          <span class="admin-nav-label">{{ group.label }}</span>
          <RouterLink v-for="item in group.items" :key="item.to" :to="item.to" @click="closeNavigation">
            <AdminIcon :name="navIcons[item.to] || item.icon" :size="20" />
            <span>{{ item.label }}</span>
          </RouterLink>
        </div>
      </nav>
      <template #footer>
        <div class="console-mobile-user">
          <span class="admin-avatar" aria-hidden="true">{{ avatar }}</span>
          <div class="admin-identity">
            <strong>{{ session.displayName }}</strong>
            <small>{{ session.roleName }}</small>
          </div>
          <button type="button" class="admin-secondary" :disabled="signingOut" @click="logout">
            <AdminIcon name="logout" :size="18" />
            {{ signingOut ? '正在退出…' : '退出登录' }}
          </button>
        </div>
      </template>
    </AdminModal>
  </div>
</template>
