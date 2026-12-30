<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue';
import { useRouter } from 'vue-router';
import { ApiError, createRequestKey, formatApiError } from '@starpage/api-client';
import AdminIcon from '../components/AdminIcon.vue';
import AdminModal from '../components/AdminModal.vue';
import AdminMfaEnrollment from '../components/AdminMfaEnrollment.vue';
import { api } from '../lib/api';
import { useAdminSession } from '../stores/session';
import type { AdminMFASetup, AdminMFASetupResponse, AdminMFAStatus } from '../types';

const session = useAdminSession(), router = useRouter();
const status = ref<AdminMFAStatus | null>(null), loading = ref(false), loadError = ref('');
const modalOpen = ref(false), operation = ref<'begin' | 'disable'>('begin'), setup = ref<AdminMFASetup | null>(null);
const password = ref(''), code = ref(''), reason = ref(''), confirmed = ref(false);
const saving = ref(false), checking = ref(false), enrollmentBusy = ref(false), needsCheck = ref(false), checked = ref(false);
const enrollmentUnconfirmed = ref(false);
const operationError = ref(''), message = ref('');
const passwordInput = ref<HTMLInputElement | null>(null);
const inspectButton = ref<HTMLButtonElement | null>(null);
const continueButton = ref<HTMLButtonElement | null>(null);
const busy = computed(() => saving.value || checking.value || enrollmentBusy.value);
const modalTitle = computed(() => setup.value ? '绑定动态验证器' : operation.value === 'disable' ? '关闭动态验证器' : status.value?.enabled ? '更换验证器设备' : '绑定动态验证器');
const statusLabel = computed(() => status.value?.needsMigration ? '需要重新绑定' : status.value?.enabled ? '已绑定' : '尚未绑定');
const operationHelp = computed(() => {
  if (operation.value === 'disable') return '关闭后登录将不再要求动态验证码，所有旧登录会话都会失效。';
  if (status.value?.enabled) return '先验证当前设备，再绑定新设备。完成新设备验证前，当前设备仍可使用。';
  return '先验证当前管理员密码，再在手机验证器中添加账号。';
});
let disposed = false, generation = 0, loadVersion = 0;
function clearCredentials() { password.value = ''; code.value = ''; reason.value = ''; confirmed.value = false; }
function date(value?: string) {
  if (!value || value.startsWith('0001-') || !Number.isFinite(Date.parse(value))) return '暂无记录';
  return new Date(value).toLocaleString('zh-CN');
}
async function load() {
  if (busy.value || !session.signedIn) return;
  const current = ++loadVersion, owner = generation;
  loading.value = true; loadError.value = '';
  try {
    const next = await api.get<AdminMFAStatus>('/api/admin/v1/auth/mfa/status');
    if (!disposed && owner === generation && current === loadVersion) status.value = next;
  } catch (failure) {
    if (disposed || owner !== generation || current !== loadVersion) return;
    status.value = null;
    loadError.value = formatApiError(failure);
  } finally {
    if (owner === generation && current === loadVersion) loading.value = false;
  }
}
function open(next: 'begin' | 'disable') {
  if (needsCheck.value && !busy.value) { modalOpen.value = true; return; }
  if (!status.value || loading.value || loadError.value || busy.value || next === 'disable' && (!status.value.enabled || status.value.required)) return;
  clearCredentials();
  operation.value = next;
  setup.value = null;
  needsCheck.value = false;
  checked.value = false;
  operationError.value = '';
  message.value = '';
  modalOpen.value = true;
}
function close() {
  if (busy.value) return;
  if (setup.value && enrollmentUnconfirmed.value) { void signInAgain('mfa-uncertain'); return; }
  if (needsCheck.value) {
    clearCredentials();
    modalOpen.value = false;
    void nextTick(() => continueButton.value?.focus());
    return;
  }
  setup.value = null; clearCredentials(); modalOpen.value = false; needsCheck.value = false; checked.value = false; operationError.value = '';
  void load();
}
async function signInAgain(notice: 'mfa-enabled' | 'mfa-disabled' | 'mfa-uncertain') {
  setup.value = null; clearCredentials(); modalOpen.value = false; enrollmentBusy.value = false;
  session.clear();
  await router.replace({ path: '/login', query: { notice, redirect: '/security' } });
}
function cancelEnrollment(error?: string) {
  if (enrollmentUnconfirmed.value) { void signInAgain('mfa-uncertain'); return; }
  setup.value = null; enrollmentBusy.value = false; clearCredentials(); modalOpen.value = false;
  message.value = error || '已退出绑定。'; void load();
}
function validate() {
  if (!password.value || [...password.value].length > 128) return '请填写当前管理员密码。';
  if (status.value?.enabled && !/^[0-9]{6}$/.test(code.value)) return '请输入当前验证器中的 6 位动态验证码。';
  if (operation.value === 'disable' && (!reason.value.trim() || [...reason.value.trim()].length > 200 || !confirmed.value)) return '请填写 1–200 字的关闭原因，并确认关闭后的影响。';
  if (checked.value && !confirmed.value) return '请确认已核对当前状态，并要重新提交。';
  return '';
}
async function submit() {
  if (busy.value || needsCheck.value || setup.value || !status.value || !session.signedIn || operation.value === 'disable' && status.value.required) return;
  operationError.value = validate(); if (operationError.value) return;
  const current = generation, currentOperation = operation.value;
  const input = { password: password.value, code: code.value, requestKey: createRequestKey() };
  const disableInput = { ...input, reason: reason.value.trim() };
  saving.value = true; message.value = '';
  try {
    if (currentOperation === 'begin') {
      const result = await api.post<AdminMFASetupResponse>('/api/admin/v1/auth/mfa/begin', input);
      if (disposed || current !== generation) return;
      const candidate = result.mfaSetup;
      if (!candidate || typeof candidate.enrollmentId !== 'string' || !candidate.enrollmentId || typeof candidate.token !== 'string' || !candidate.token || typeof candidate.secret !== 'string' || !/^[A-Z2-7]{16,128}$/.test(candidate.secret) || typeof candidate.account !== 'string' || !candidate.account || typeof candidate.issuer !== 'string' || !candidate.issuer || !Number.isFinite(Date.parse(candidate.expiresAt))) throw new ApiError('绑定响应暂时无法确认，请先查询当前状态。', 0, 1504);
      setup.value = result.mfaSetup;
      enrollmentUnconfirmed.value = false;
      needsCheck.value = false; checked.value = false;
    } else {
      const next = await api.post<AdminMFAStatus>('/api/admin/v1/auth/mfa/disable', disableInput);
      if (disposed || current !== generation) return;
      if (next.enabled !== false) throw new ApiError('关闭结果暂时无法确认，请先查询当前状态。', 0, 1504);
      await signInAgain('mfa-disabled');
    }
  } catch (failure) {
    if (disposed || current !== generation) return;
    const reauthenticationFailed = failure instanceof ApiError && failure.status === 401;
    needsCheck.value = reauthenticationFailed || !(failure instanceof ApiError) || failure.commitUnconfirmed || failure.status >= 500 || failure.status === 409;
    operationError.value = reauthenticationFailed ? `${formatApiError(failure)} 请先只读核对当前验证状态，再决定是否重新输入。` : needsCheck.value ? '操作结果暂未确认，请先查询当前验证状态。查询前不会再次提交。' : formatApiError(failure);
  } finally { if (current === generation) { clearCredentials(); saving.value = false; } }
}
async function inspect() {
  if (busy.value || !needsCheck.value || !session.signedIn) return;
  const current = generation;
  checking.value = true; operationError.value = '';
  try {
    const next = await api.get<AdminMFAStatus>('/api/admin/v1/auth/mfa/status');
    if (disposed || current !== generation) return;
    status.value = next;
    if (operation.value === 'disable' && next.enabled === false) { await signInAgain('mfa-disabled'); return; }
    needsCheck.value = false;
    if (operation.value === 'disable' && next.required) {
      clearCredentials();
      modalOpen.value = false;
      message.value = '验证要求已更新，此账号必须启用动态验证器。';
      return;
    }
    checked.value = true;
  } catch (failure) { if (!disposed && current === generation) operationError.value = formatApiError(failure); }
  finally { if (current === generation) checking.value = false; }
}
watch([password, code, reason], () => {
  confirmed.value = false;
  if (!busy.value && !needsCheck.value) operationError.value = '';
}, { flush: 'sync' });
watch(busy, active => {
  if (active || !modalOpen.value || setup.value) return;
  if (needsCheck.value) inspectButton.value?.focus();
  else passwordInput.value?.focus();
}, { flush: 'post' });
watch(() => [session.admin?.id, session.generation, session.signedIn], () => {
  generation++; loadVersion++; status.value = null; loadError.value = ''; loading.value = false;
  setup.value = null; modalOpen.value = false; saving.value = false; checking.value = false; enrollmentBusy.value = false; enrollmentUnconfirmed.value = false; needsCheck.value = false; checked.value = false; operationError.value = ''; message.value = ''; clearCredentials();
  if (session.signedIn) void load();
});
onMounted(load);
onBeforeUnmount(() => { disposed = true; generation++; loadVersion++; setup.value = null; clearCredentials(); });
</script>

<template>
  <section class="admin-security-page">
    <header class="admin-page-head">
      <div>
        <h2>本人账号安全</h2>
        <p>绑定、更换或关闭动态验证器后，所有旧登录会话都会失效。</p>
      </div>
      <button class="admin-secondary" :disabled="loading || busy || needsCheck" @click="load">
        <AdminIcon name="refresh" :size="18" />{{ loading ? '读取中…' : '重新读取' }}
      </button>
    </header>
    <p v-if="message" class="console-message" role="status">{{ message }}</p>
    <div v-if="needsCheck && !modalOpen" class="console-error" role="alert">
      <span>上次操作结果尚未确认，请先查询当前验证状态。</span>
      <button ref="continueButton" class="admin-secondary" @click="modalOpen = true">继续核对</button>
    </div>
    <div v-if="loadError" class="console-error" role="alert">
      <span>验证状态读取失败：{{ loadError }}</span>
      <button class="admin-secondary" :disabled="loading" @click="load">重试</button>
    </div>
    <div v-else-if="loading && !status" class="admin-panel console-loading" role="status">正在读取验证状态…</div>

    <section v-else-if="status" class="admin-panel admin-security-card" :aria-busy="loading">
      <div class="admin-security-device">
        <div class="admin-security-summary">
          <span class="admin-security-icon"><AdminIcon name="shield" :size="26" /></span>
          <h3>动态验证器</h3>
          <span :class="['admin-security-state', { enabled: status.enabled }]">
            <AdminIcon :name="status.enabled ? 'check' : 'clock'" :size="16" />
            {{ statusLabel }}
          </span>
        </div>
        <p class="admin-security-help">
          <template v-if="status.enabled">登录时输入密码和验证器生成的 6 位动态验证码。已用过的验证码不能重复使用，请等待下一次更新。</template>
          <template v-else>绑定后，登录时还需输入手机验证器生成的 6 位动态验证码。每个管理员账号使用独立密钥。</template>
        </p>
        <dl class="admin-security-details">
          <div>
            <dt>验证要求</dt>
            <dd>{{ status.required ? '平台要求启用，不能自行关闭' : status.enabled ? '可在核对密码和动态验证码后管理' : '可自行绑定，需先验证当前密码' }}</dd>
          </div>
          <div><dt>绑定时间</dt><dd>{{ date(status.enrolledAt) }}</dd></div>
        </dl>
        <div v-if="status.enrollmentStatus === 'pending'" class="admin-security-pending" role="status">
          <AdminIcon name="clock" :size="19" />
          <div>
            <strong>未完成绑定</strong>
            <p v-if="status.expiresAt">仍待验证，凭据在 {{ date(status.expiresAt) }} 到期。</p>
            <p>重新开始后，上一次的绑定凭据将失效。</p>
          </div>
        </div>
        <p v-else-if="!message && (status.enrollmentStatus === 'expired' || status.enrollmentStatus === 'canceled')" class="admin-security-help" role="status">
          上一次绑定{{ status.enrollmentStatus === 'expired' ? '已过期' : '已取消' }}，可重新开始。
        </p>
        <div class="admin-security-actions">
          <button class="admin-primary" :disabled="loading || busy || needsCheck" @click="open('begin')">
            <AdminIcon :name="status.enabled ? 'refresh' : 'lock'" :size="17" />
            {{ status.enabled ? '更换验证器设备' : '绑定动态验证器' }}
          </button>
          <button v-if="status.enabled && !status.required" class="admin-secondary danger" :disabled="loading || busy || needsCheck" @click="open('disable')">
            关闭动态验证器
          </button>
        </div>
      </div>

      <aside class="admin-security-identity">
        <h3><AdminIcon name="admin" :size="20" />当前管理员</h3>
        <dl class="admin-security-details">
          <div><dt>姓名</dt><dd>{{ session.displayName }}</dd></div>
          <div><dt>登录账号</dt><dd>{{ session.admin?.username }}</dd></div>
          <div><dt>角色</dt><dd>{{ session.roleName }}</dd></div>
          <div><dt>最近登录</dt><dd>{{ date(session.admin?.lastLoginAt) }}</dd></div>
        </dl>
      </aside>
    </section>

    <AdminModal :open="modalOpen" :title="modalTitle" width="580px" :busy="busy" @close="close">
      <AdminMfaEnrollment
        v-if="setup"
        :setup="setup"
        embedded
        @completed="signInAgain('mfa-enabled')"
        @cancel="cancelEnrollment"
        @busy="enrollmentBusy = $event"
        @uncertain="enrollmentUnconfirmed = $event"
      />
      <form v-else-if="modalOpen" class="admin-security-form" @submit.prevent="submit">
        <div :class="['admin-security-intro', { danger: operation === 'disable' }]">
          <strong>{{ session.admin?.username || session.displayName }}</strong>
          <p>{{ operationHelp }}</p>
        </div>
        <p v-if="checked && !needsCheck && !busy" class="console-message" role="status">
          {{ operation === 'begin'
            ? '已读取当前状态。重新开始需要再次填写密码，此前未完成的绑定凭据将失效。'
            : '动态验证器仍启用。如需再次关闭，请输入密码和下一次动态验证码，并明确确认。' }}
        </p>
        <fieldset class="console-fields" :disabled="busy || needsCheck">
          <label class="admin-field">
            <span>当前管理员密码</span>
            <input ref="passwordInput" v-model="password" type="password" autocomplete="current-password" maxlength="128" />
          </label>
          <label v-if="status?.enabled" class="admin-field">
            <span>当前验证器的动态验证码</span>
            <input v-model="code" class="admin-security-code" autocomplete="one-time-code" inputmode="numeric" maxlength="6" placeholder="6 位数字" />
          </label>
          <label v-if="operation === 'disable'" class="admin-field">
            <span>关闭原因 <small aria-hidden="true">{{ reason.length }} / 200</small></span>
            <textarea v-model="reason" maxlength="200" rows="3" placeholder="说明关闭动态验证器的原因" />
          </label>
          <label v-if="operation === 'disable' || checked" class="console-check admin-security-confirm">
            <input v-model="confirmed" type="checkbox" />
            <span>{{ checked ? '我已核对当前状态，并要重新提交本次操作。' : '我已了解关闭动态验证器的影响，并确认关闭。' }}</span>
          </label>
        </fieldset>
        <p v-if="operationError" class="console-error" role="alert">{{ operationError }}</p>
        <div class="admin-mfa-actions">
          <button v-if="needsCheck" ref="inspectButton" type="button" class="admin-primary" :disabled="busy" @click="inspect">
            {{ checking ? '查询中…' : '查询当前验证状态' }}
          </button>
          <button v-else type="submit" :class="['admin-primary', { danger: operation === 'disable' }]" :disabled="busy">
            {{ saving ? '验证中…' : operation === 'disable' ? '确认关闭' : checked ? '重新开始绑定' : '验证并开始绑定' }}
          </button>
          <button type="button" class="admin-secondary" :disabled="busy" @click="close">取消</button>
        </div>
      </form>
    </AdminModal>
  </section>
</template>

<style scoped>
.admin-security-page {
  container: security / inline-size;
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: 18px;
}

.admin-security-page .admin-page-head { margin: 0; }
.admin-security-card {
  display: grid;
  grid-template-columns: minmax(0, 1.8fr) minmax(270px, 1fr);
  overflow-wrap: anywhere;
}

.admin-security-device,
.admin-security-identity {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  align-content: start;
  gap: 18px;
  padding: clamp(20px, 2.3vw, 32px);
}

.admin-security-summary,
.admin-security-state,
.admin-security-identity h3,
.admin-security-actions,
.admin-mfa-actions {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 12px;
}

.admin-security-icon {
  display: grid;
  place-items: center;
  width: 46px;
  height: 46px;
  border-radius: 14px;
  color: var(--a-violet);
  background: var(--a-violet-soft);
}

.admin-security-summary h3 { margin: 0; font-size: 20px; line-height: 1.5; }
.admin-security-state {
  gap: 5px;
  padding: 5px 10px;
  margin-left: auto;
  border-radius: 9px;
  background: var(--a-amber-soft);
  color: var(--a-amber);
  font-size: 13px;
  font-weight: 600;
}

.admin-security-state.enabled { background: var(--a-green-soft); color: var(--a-green); }
.admin-security-help { margin: 0; line-height: 1.8; color: var(--a-muted); }
.admin-security-details { display: grid; gap: 14px; margin: 0; }
.admin-security-details > div {
  display: grid;
  grid-template-columns: 74px minmax(0, 1fr);
  gap: 12px;
  align-items: baseline;
}

.admin-security-details dt { color: var(--a-muted); font-size: 13px; }
.admin-security-details dd { margin: 0; font-weight: 500; }
.admin-security-pending {
  display: flex;
  gap: 10px;
  padding: 14px 16px;
  border-radius: 12px;
  color: var(--a-amber);
  background: var(--a-amber-soft);
}

.admin-security-pending svg { flex: none; margin-top: 2px; }
.admin-security-pending p { margin: 4px 0 0; font-size: 13px; }
.admin-security-actions { padding-top: 18px; border-top: 1px solid var(--a-line); }
.admin-security-identity {
  gap: 24px;
  border-left: 1px solid var(--a-line);
  border-radius: 0 var(--a-radius) var(--a-radius) 0;
  background: var(--a-paper);
}

.admin-security-identity h3 { gap: 8px; min-height: 46px; margin: 0; font-size: 16px; }
.admin-security-identity svg { color: var(--a-violet); }
.admin-security-form { display: grid; grid-template-columns: minmax(0, 1fr); gap: 18px; }
.admin-security-intro { padding: 14px 16px; border-radius: 12px; background: var(--a-paper); }
.admin-security-intro p { margin: 4px 0 0; line-height: 1.75; color: var(--a-body); }
.admin-security-intro.danger { background: var(--a-rose-soft); }
.admin-security-intro.danger p { color: var(--a-rose); }
.admin-security-code { letter-spacing: .2em; font-variant-numeric: lining-nums tabular-nums; }
.admin-security-code::placeholder { letter-spacing: normal; }
.admin-security-form .admin-mfa-actions { justify-content: flex-end; border-top: 1px solid var(--a-line); padding-top: 16px; }

@container security (max-width: 780px) {
  .admin-security-card { grid-template-columns: minmax(0, 1fr); }
  .admin-security-identity {
    gap: 12px;
    border: 0;
    border-top: 1px solid var(--a-line);
    border-radius: 0 0 var(--a-radius) var(--a-radius);
  }

  .admin-security-identity h3 { min-height: 0; }
  .admin-security-identity .admin-security-details { grid-template-columns: repeat(2, minmax(0, 1fr)); }
}

@container security (max-width: 540px) {
  .admin-security-page .admin-page-head {
    display: grid;
    grid-template-columns: minmax(0, 1fr) auto;
    align-items: center;
    gap: 4px 10px;
  }

  .admin-page-head > div { display: contents; }
  .admin-page-head > button { grid-column: 2; grid-row: 1; padding-inline: 12px; }
  .admin-page-head p { grid-column: 1 / -1; }
  .admin-security-device, .admin-security-identity { gap: 14px; padding: var(--a-panel-space); }
  .admin-security-summary { gap: 8px; }
  .admin-security-summary h3 { font-size: 18px; }
  .admin-security-icon { width: 40px; height: 40px; border-radius: 12px; }
  .admin-security-identity .admin-security-details { grid-template-columns: minmax(0, 1fr); }
  .admin-security-details { gap: 10px; }
  .admin-security-actions button { flex: 1 1 auto; }
}

@media (max-width: 480px) {
  .admin-mfa-actions button { flex: 1 1 auto; }
}
</style>
