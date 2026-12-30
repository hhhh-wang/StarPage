<script setup lang="ts">
import { computed, onBeforeUnmount, ref } from 'vue';
import { useRouter } from 'vue-router';
import { formatApiError } from '@starpage/api-client';
import OrgIcon from '../components/OrgIcon.vue';
import { orgLanding } from '../lib/navigation';
import { useOrgSession } from '../stores/session';

const session = useOrgSession();
const router = useRouter();
const destination = computed(() => orgLanding(permission => session.can(permission)));
const hasAccess = computed(() => destination.value !== '/access');
const pending = ref<'check' | 'logout'>();
const checked = ref(false);
const error = ref('');
let disposed = false;

async function checkAccess() {
  if (pending.value || !session.signedIn) return;
  pending.value = 'check';
  checked.value = false;
  error.value = '';
  try {
    const restored = await session.hydrate();
    if (disposed) return;
    if (!restored) {
      await router.replace(session.loadError ? '/session' : '/login');
    } else if (hasAccess.value) {
      await router.replace(destination.value);
    } else {
      checked.value = true;
    }
  } catch (failure) {
    if (!disposed) error.value = formatApiError(failure);
  } finally {
    pending.value = undefined;
  }
}

async function switchAccount() {
  if (pending.value || !session.signedIn) return;
  pending.value = 'logout';
  try {
    const cleared = await session.logout();
    if (cleared && !disposed) await router.replace('/login');
  } finally {
    pending.value = undefined;
  }
}

onBeforeUnmount(() => { disposed = true; });
</script>

<template>
  <section class="org-entry-message org-panel" aria-labelledby="org-access-title">
    <span class="org-access-icon"><OrgIcon name="building" :size="26" /></span>
    <h2 id="org-access-title">{{ hasAccess ? '当前账号可以进入机构空间' : '当前账号没有可访问的机构页面' }}</h2>
    <p v-if="!hasAccess" class="org-access-help">
      请联系本机构管理员核对账号和角色。权限调整后，可在此重新检查。
    </p>

    <dl v-if="session.signedIn" class="org-access-profile">
      <dt>当前机构</dt>
      <dd>{{ session.orgName }}</dd>
      <template v-if="session.organization?.code">
        <dt>学校编码</dt>
        <dd>{{ session.organization.code }}</dd>
      </template>
      <dt>当前账号</dt>
      <dd>{{ session.displayName }}</dd>
      <dt>机构角色</dt>
      <dd>{{ session.roleName }}</dd>
    </dl>

    <p v-if="error" class="org-form-error" role="alert">{{ error }}</p>
    <p v-else-if="checked && !hasAccess" class="org-access-feedback" role="status">
      已重新检查，当前账号仍无可访问的页面。
    </p>
    <div class="org-access-actions">
      <RouterLink v-if="hasAccess && !pending" class="org-primary" :to="destination">
        进入学校工作台<OrgIcon name="chevron-right" />
      </RouterLink>
      <button
        v-else class="org-primary" type="button" :disabled="!!pending || !session.signedIn"
        aria-live="polite" @click="checkAccess"
      >
        <OrgIcon name="refresh" />{{ pending === 'check' ? '正在检查权限…' : '重新检查权限' }}
      </button>
      <button
        class="org-secondary" type="button" :disabled="!!pending || !session.signedIn"
        aria-live="polite" @click="switchAccount"
      >
        <OrgIcon name="logout" />{{ pending === 'logout' ? '正在退出…' : '切换账号' }}
      </button>
    </div>
  </section>
</template>

<style scoped>
.org-entry-message {
  width: min(100%, 620px);
  margin: clamp(12px, 7vh, 80px) auto 0;
  padding: clamp(22px, 4vw, 42px);
  line-height: 1.7;
}

.org-access-icon {
  display: grid;
  place-items: center;
  width: 50px;
  height: 50px;
  border-radius: 14px;
  background: var(--org-green-soft);
  color: var(--org-green);
}

.org-entry-message h2 {
  margin: 18px 0 0;
  color: var(--org-forest);
  font-size: clamp(21px, 2.4vw, 26px);
  line-height: 1.45;
  text-wrap: balance;
}

.org-access-help,
.org-access-feedback {
  margin: 10px 0 0;
  color: var(--org-muted);
  font-size: 14px;
}

.org-access-profile {
  display: grid;
  grid-template-columns: auto minmax(0, 1fr);
  gap: 12px 24px;
  align-items: baseline;
  margin: 24px 0;
  padding: 20px 0;
  border-block: 1px solid var(--org-line);
}

.org-access-profile dt {
  color: var(--org-green);
  font-size: 13px;
}

.org-access-profile dd {
  margin: 0;
  overflow-wrap: anywhere;
  font-size: 15px;
  font-weight: 600;
}

.org-access-actions {
  display: flex;
  flex-wrap: wrap;
  gap: 12px;
  margin-top: 20px;
}

.org-access-actions > * {
  min-height: 46px;
  font-size: 15px;
}

@media (max-width: 540px) {
  .org-entry-message {
    margin-top: 0;
  }

  .org-access-actions {
    flex-direction: column;
  }
}
</style>
