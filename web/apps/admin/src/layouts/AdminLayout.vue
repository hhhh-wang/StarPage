<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import AdminIcon from '../components/AdminIcon.vue';
import AdminModal from '../components/AdminModal.vue';
import { useAdminSession } from '../stores/session';
import { adminNavigation } from '../lib/navigation';
import { api, SITE_BASE_URL } from '../lib/api';
const route = useRoute(), router = useRouter(), session = useAdminSession();
const navOpen = ref(false), signingOut = ref(false), environment = ref('');
const nav = computed(() => [...adminNavigation.filter(item => session.can(item.permission)), { to: '/security', label: '本人账号安全', icon: 'lock' }]);
const pageTitle = computed(() => String(route.meta.title || '平台后台'));
let disposed = false;
async function logout() { if (signingOut.value) return; signingOut.value = true; try { await session.logout(); await router.push('/login'); } finally { signingOut.value = false; } }
watch(() => route.fullPath, () => { navOpen.value = false; });
onMounted(async () => { try { const value = await api.get<{ environment: string }>('/api/v1/public/config'); if (!disposed) environment.value = ({ development: '开发环境', test: '测试环境', production: '生产环境' } as Record<string,string>)[value.environment] || '运行环境已配置'; } catch { if (!disposed) environment.value = '环境信息未读取'; } });
onBeforeUnmount(() => { disposed = true; });
</script>
<template><div class="admin-shell console-shell"><a class="console-skip" href="#admin-content">跳到页面内容</a><aside class="admin-sidebar"><div class="admin-brand"><span class="admin-mark">星</span><div><strong>星页 StarPage</strong><small>PLATFORM CONSOLE</small></div></div><div class="admin-workspace"><span class="workspace-avatar">P</span><div><strong>平台运营空间</strong><small>{{ environment || '读取环境信息…' }}</small></div></div><nav class="admin-nav" aria-label="后台主导航"><span class="admin-nav-label">管理功能</span><RouterLink v-for="item in nav" :key="item.to" :to="item.to" :aria-current="route.path === item.to ? 'page' : undefined"><AdminIcon :name="item.icon" :size="20" /><span>{{ item.label }}</span></RouterLink></nav><div class="admin-sidebar-spacer" /><div class="console-role-note"><AdminIcon name="lock" :size="18" /><span>页面与操作按当前角色开放</span></div><div class="admin-user"><span class="admin-avatar">{{ session.displayName.slice(0,1) }}</span><div><strong>{{ session.displayName }}</strong><small>{{ session.roleName }}</small></div><button :disabled="signingOut" aria-label="退出管理员登录" @click="logout"><AdminIcon name="logout" :size="20" /></button></div></aside><section class="admin-main"><header class="admin-topbar"><div class="admin-top-leading"><button class="admin-icon-btn mobile" aria-label="打开后台导航" :aria-expanded="navOpen" @click="navOpen = true"><AdminIcon name="menu" :size="22" /></button><div><span>平台后台</span><h1>{{ pageTitle }}</h1></div></div><div class="admin-top-actions"><span class="admin-env">{{ environment || '环境待读取' }}</span><a class="admin-site-link" :href="SITE_BASE_URL" target="_blank" rel="noopener">查看公共站 <AdminIcon name="external" :size="16" /></a></div></header><main id="admin-content" tabindex="-1" class="admin-content"><RouterView /></main></section><AdminModal :open="navOpen" title="后台导航" width="440px" @close="navOpen = false"><nav class="console-mobile-nav" aria-label="移动后台导航"><RouterLink v-for="item in nav" :key="item.to" :to="item.to" :aria-current="route.path === item.to ? 'page' : undefined"><AdminIcon :name="item.icon" :size="20" />{{ item.label }}</RouterLink></nav><div class="console-mobile-user"><span>{{ session.displayName }} · {{ session.roleName }}</span><button class="admin-secondary" :disabled="signingOut" @click="logout">退出登录</button></div></AdminModal></div></template>
