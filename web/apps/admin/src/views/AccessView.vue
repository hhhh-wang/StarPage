<script setup lang="ts">
import { computed, ref } from 'vue';
import { useRouter } from 'vue-router';
import AdminIcon from '../components/AdminIcon.vue';
import { adminNavigation } from '../lib/navigation';
import { useAdminSession } from '../stores/session';

const session = useAdminSession();
const router = useRouter();
const signingOut = ref(false);
const firstPage = computed(() => adminNavigation.find(item => session.can(item.permission)));

async function switchAccount() {
  if (signingOut.value) return;
  signingOut.value = true;
  try {
    await session.logout();
    if (!session.signedIn) await router.replace('/login');
  } finally {
    signingOut.value = false;
  }
}
</script>

<template>
  <section class="admin-panel admin-access-page" aria-labelledby="admin-access-title">
    <div class="access-symbol">
      <AdminIcon :name="firstPage ? 'shield' : 'lock'" :size="26" />
    </div>
    <h2 id="admin-access-title">{{ firstPage ? '当前账号可访问业务页面' : '当前账号没有可访问的业务页面' }}</h2>
    <p v-if="!firstPage">请联系平台系统管理员配置角色权限，授权后重新登录。</p>

    <dl v-if="session.admin" class="access-identity">
      <div>
        <dt>管理员账号</dt>
        <dd>{{ session.admin.username || session.admin.displayName }}</dd>
      </div>
      <div v-if="session.roleName">
        <dt>当前角色</dt>
        <dd>{{ session.roleName }}</dd>
      </div>
    </dl>

    <div class="access-actions">
      <RouterLink v-if="firstPage" class="admin-primary" :to="firstPage.to">
        进入{{ firstPage.label }}
        <AdminIcon name="chevron-right" :size="18" />
      </RouterLink>
      <button
        v-else
        type="button"
        class="admin-primary"
        :disabled="signingOut"
        :aria-busy="signingOut"
        @click="switchAccount"
      >
        <AdminIcon name="logout" :size="18" />
        {{ signingOut ? '正在退出…' : '退出并更换账号' }}
      </button>
      <RouterLink class="admin-secondary" to="/security">查看本人账号安全</RouterLink>
    </div>
  </section>
</template>

<style scoped>
.admin-access-page {
  max-width: 600px;
  margin: clamp(32px, 10svh, 104px) auto 0;
  padding: clamp(20px, 4vw, 40px);
  overflow-wrap: anywhere;
}
.access-symbol {
  display: grid;
  place-items: center;
  width: 52px;
  height: 52px;
  margin-bottom: 20px;
  border-radius: 16px;
  color: var(--a-violet);
  background: var(--a-violet-soft);
}
.admin-access-page h2 { font-size: clamp(20px, 2vw, 24px); line-height: 1.45; text-wrap: balance; }
.access-identity {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 12px 24px;
  margin-block: 24px;
  padding-block: 18px;
  border-block: 1px solid var(--a-line);
}
.access-identity dt { color: var(--a-muted); font-size: 13px; }
.access-identity dd { margin: 4px 0 0; font-size: 15px; font-weight: 600; }
.access-actions { display: flex; flex-wrap: wrap; gap: 12px; }
.access-actions > * { min-height: 44px; }

@media (max-width: 520px) {
  .admin-access-page { margin-top: 0; }
  .access-identity, .access-actions { display: grid; grid-template-columns: minmax(0, 1fr); }
  .access-identity > div { display: grid; grid-template-columns: 84px minmax(0, 1fr); align-items: baseline; }
  .access-identity dd { margin-top: 0; }
}
</style>
