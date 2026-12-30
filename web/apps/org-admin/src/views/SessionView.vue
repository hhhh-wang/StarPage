<script setup lang="ts">
import { onBeforeUnmount, ref } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import { formatApiError } from '@starpage/api-client';
import OrgIcon from '../components/OrgIcon.vue';
import { orgRedirect } from '../lib/navigation';
import { useOrgSession } from '../stores/session';

const session = useOrgSession();
const route = useRoute();
const router = useRouter();
const retrying = ref(false);
const error = ref('');
let disposed = false;

async function retry() {
  if (retrying.value) return;
  retrying.value = true;
  error.value = '';
  const redirect = route.query.redirect;
  try {
    const restored = await session.hydrate();
    if (disposed) return;
    if (restored) {
      await router.replace(orgRedirect(redirect, permission => session.can(permission)));
    } else if (!session.loadError) {
      await router.replace({ path: '/login', query: { redirect } });
    }
  } catch (failure) {
    if (!disposed) error.value = formatApiError(failure);
  } finally {
    retrying.value = false;
  }
}

function signIn() {
  if (retrying.value) return;
  session.clear();
  void router.replace('/login');
}

onBeforeUnmount(() => { disposed = true; });
</script>

<template>
  <main class="org-session-page">
    <section class="org-session-card org-panel" aria-labelledby="org-session-title">
      <header class="org-session-brand org-brand">
        <span class="starpage-mark" aria-hidden="true"></span>
        <strong>星页教育</strong>
      </header>
      <h1 id="org-session-title">机构登录暂未恢复</h1>
      <p class="org-session-help">
        读取机构资料后才能确认你的访问权限。请检查网络后重试，或重新登录。
      </p>
      <p v-if="retrying" class="org-session-notice" role="status">
        <OrgIcon name="clock" :size="20" />
        正在读取机构资料并核对账号权限…
      </p>
      <p v-else class="org-session-notice" role="alert">
        <OrgIcon name="building" :size="20" />
        {{ error || session.loadError || '请重新读取当前机构资料。' }}
      </p>
      <footer class="org-session-actions">
        <button class="org-primary" type="button" :disabled="retrying" @click="retry">
          <OrgIcon name="refresh" />{{ retrying ? '恢复中…' : '重试机构资料' }}
        </button>
        <button class="org-secondary" type="button" :disabled="retrying" @click="signIn">重新登录</button>
      </footer>
    </section>
  </main>
</template>

<style scoped>
.org-session-page {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  place-items: center;
  min-height: 100svh;
  padding: clamp(16px, 4vw, 40px);
}

.org-session-card {
  width: min(100%, 540px);
  padding: clamp(24px, 5vw, 44px);
  border-radius: 20px;
  overflow-wrap: anywhere;
  font-size: 15px;
  line-height: 1.75;
}

.org-session-brand {
  color: var(--org-forest);
}

.org-session-card h1 {
  margin: 28px 0 8px;
  color: var(--org-forest);
  font-size: clamp(24px, 4vw, 30px);
  line-height: 1.4;
}

.org-session-help {
  margin: 0;
  color: var(--org-muted);
}

.org-session-notice {
  display: flex;
  gap: 10px;
  margin: 22px 0 28px;
  padding: 14px 16px;
  border-radius: var(--org-control-radius);
  background: var(--org-green-soft);
  color: var(--org-forest);
  font-size: 14px;
}

.org-session-notice[role="alert"] {
  background: var(--org-amber-soft);
  color: var(--org-amber);
}

.org-session-notice svg {
  flex: none;
  margin-top: 2px;
}

.org-session-actions {
  display: grid;
  grid-template-columns: minmax(0, 3fr) minmax(0, 2fr);
  gap: 12px;
}

.org-session-actions button {
  min-height: 48px;
  font-size: 15px;
}

@media (max-width: 480px) {
  .org-session-actions {
    grid-template-columns: minmax(0, 1fr);
  }
}
</style>
