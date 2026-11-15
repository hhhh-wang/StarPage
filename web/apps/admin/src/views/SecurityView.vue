<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue';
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
const busy = computed(() => saving.value || checking.value || enrollmentBusy.value);
const modalTitle = computed(() => setup.value ? '绑定动态验证器' : operation.value === 'disable' ? '关闭动态验证器' : status.value?.enabled ? '更换验证器设备' : '绑定动态验证器');
const statusLabel = computed(() => status.value?.needsMigration ? '需要重新绑定' : status.value?.enabled ? '已绑定' : '尚未绑定');
let disposed = false, generation = 0, loadVersion = 0;
function clearCredentials() { password.value = ''; code.value = ''; reason.value = ''; confirmed.value = false; }
function date(value?: string) { return value && Number.isFinite(Date.parse(value)) ? new Date(value).toLocaleString('zh-CN') : '暂无记录'; }
async function load() {
  if (busy.value || !session.signedIn) return;
  const current = ++loadVersion, owner = generation;
  loading.value = true; loadError.value = '';
  try { const next = await api.get<AdminMFAStatus>('/api/admin/v1/auth/mfa/status'); if (!disposed && owner === generation && current === loadVersion) status.value = next; }
  catch (failure) { if (!disposed && owner === generation && current === loadVersion) loadError.value = formatApiError(failure); }
  finally { if (owner === generation && current === loadVersion) loading.value = false; }
}
function open(next: 'begin' | 'disable') {
  if (needsCheck.value && !busy.value) { modalOpen.value = true; return; }
  if (!status.value || loading.value || loadError.value || busy.value || next === 'disable' && (!status.value.enabled || status.value.required)) return;
  clearCredentials(); operation.value = next; setup.value = null; needsCheck.value = false; checked.value = false; operationError.value = ''; modalOpen.value = true;
}
function close() {
  if (busy.value) return;
  if (setup.value && enrollmentUnconfirmed.value) { void signInAgain('mfa-uncertain'); return; }
  if (needsCheck.value) { clearCredentials(); modalOpen.value = false; return; }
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
  message.value = error || '已退出绑定，请重新读取当前验证状态核对。'; void load();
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
    needsCheck.value = false; checked.value = true;
    operationError.value = operation.value === 'begin' ? '已读取当前状态。重新开始需要再次填写密码；此前未完成的绑定凭据将失效。' : '动态验证器仍启用。如需再次关闭，请输入密码和下一次动态验证码，并明确确认。';
  } catch (failure) { if (!disposed && current === generation) operationError.value = formatApiError(failure); }
  finally { if (current === generation) checking.value = false; }
}
watch([password, code, reason], () => { confirmed.value = false; }, { flush: 'sync' });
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
    <header class="admin-page-head"><div><p class="admin-eyebrow">ACCOUNT SECURITY</p><h2>本人账号安全</h2><p>查看和管理当前管理员的动态验证器。绑定完成后，所有旧登录会话都会失效。</p></div><button class="admin-secondary" :disabled="loading || busy" @click="load"><AdminIcon name="refresh" :size="18" />重新读取</button></header>
    <p v-if="message" class="console-message" role="status">{{ message }}</p>
    <div v-if="needsCheck && !modalOpen" class="console-error" role="alert">上次操作结果尚未确认，请先查询当前验证状态。<button class="admin-secondary" @click="modalOpen = true">继续核对</button></div>
    <div v-if="loadError" class="console-error" role="alert">验证状态读取失败：{{ loadError }}<button class="admin-secondary" :disabled="loading" @click="load">重试</button></div>
    <div v-else-if="loading && !status" class="console-loading" role="status">正在读取验证状态…</div>
    <section v-if="status" class="admin-panel admin-security-card">
      <div class="admin-security-summary"><span class="admin-security-icon"><AdminIcon name="shield" :size="28" /></span><div><h3>动态验证器</h3><p>{{ session.admin?.username || session.displayName }} · {{ statusLabel }}</p></div><span :class="['admin-security-state', { enabled: status.enabled }]">{{ statusLabel }}</span></div>
      <dl class="admin-security-details"><div><dt>验证要求</dt><dd>{{ status.required ? '平台要求启用，不能自行关闭' : '可在核对密码和动态验证码后管理' }}</dd></div><div><dt>绑定时间</dt><dd>{{ date(status.enrolledAt) }}</dd></div><div v-if="status.enrollmentStatus === 'pending'"><dt>未完成绑定</dt><dd>仍待验证，凭据在 {{ date(status.expiresAt) }} 到期</dd></div></dl>
      <p class="admin-security-help">验证器使用账号独立密钥生成动态验证码。已用过的验证码不能重复使用，请等待下一次更新。</p>
      <div class="admin-security-actions"><button class="admin-primary" :disabled="loading || busy || !!loadError" @click="open('begin')">{{ status.enabled ? '更换验证器设备' : '绑定动态验证器' }}</button><button v-if="status.enabled && !status.required" class="admin-secondary danger" :disabled="loading || busy || !!loadError" @click="open('disable')">关闭动态验证器</button></div>
    </section>
    <AdminModal :open="modalOpen" :title="modalTitle" width="600px" :busy="busy" @close="close">
      <AdminMfaEnrollment v-if="setup" :setup="setup" @completed="signInAgain('mfa-enabled')" @cancel="cancelEnrollment" @busy="enrollmentBusy = $event" @uncertain="enrollmentUnconfirmed = $event" />
      <form v-else class="admin-security-form" @submit.prevent="submit">
        <p>{{ operation === 'disable' ? '关闭后登录将不再要求动态验证码，旧登录会话会失效。' : status?.enabled ? '先验证当前设备，再为新设备绑定独立密钥。完成新设备验证前，当前设备仍可使用。' : '先验证当前管理员密码，再在手机验证器中添加账号。' }}</p>
        <fieldset class="console-fields" :disabled="busy || needsCheck"><label class="admin-field"><span>当前管理员密码</span><input v-model="password" type="password" autocomplete="current-password" maxlength="128" /></label><label v-if="status?.enabled" class="admin-field"><span>当前验证器的动态验证码</span><input v-model="code" autocomplete="one-time-code" inputmode="numeric" maxlength="6" placeholder="6 位数字" /></label><label v-if="operation === 'disable'" class="admin-field"><span>关闭原因</span><textarea v-model="reason" maxlength="200" rows="3" /></label><label v-if="operation === 'disable' || checked" class="admin-security-confirm"><input v-model="confirmed" type="checkbox" /><span>{{ checked ? '我已核对当前状态，并要重新提交本次操作。' : '我已了解关闭动态验证器的影响，并确认关闭。' }}</span></label></fieldset>
        <p v-if="operationError" class="console-error" role="alert">{{ operationError }}</p>
        <div class="admin-mfa-actions"><button v-if="needsCheck" type="button" class="admin-primary" :disabled="busy" @click="inspect">{{ checking ? '查询中…' : '查询当前验证状态' }}</button><button v-else type="submit" :class="['admin-primary', { danger: operation === 'disable' }]" :disabled="busy">{{ saving ? '验证中…' : operation === 'disable' ? '确认关闭' : checked ? '重新开始绑定' : '验证并开始绑定' }}</button><button type="button" class="admin-secondary" :disabled="busy" @click="close">取消</button></div>
      </form>
    </AdminModal>
  </section>
</template>

<style scoped>
.admin-security-page { display: grid; gap: 20px; }
.admin-security-page .admin-page-head { margin-bottom: 0; }
.admin-security-card { padding: 24px; max-width: 840px; }
.admin-security-summary { display: flex; gap: 16px; align-items: center; flex-wrap: wrap; }
.admin-security-icon { display: grid; place-items: center; width: 52px; height: 52px; border-radius: 14px; color: var(--a-violet); background: var(--a-violet-soft); }
.admin-security-summary > div { flex: 1; min-width: 160px; }
.admin-security-summary h3 { margin: 0; font-size: 22px; line-height: 1.5; }
.admin-security-summary p { margin: 4px 0 0; font-size: 14px; line-height: 1.8; color: var(--a-muted); overflow-wrap: anywhere; }
.admin-security-state { padding: 8px 12px; font-size: 13px; border-radius: 8px; color: var(--a-amber); background: var(--a-amber-soft); }
.admin-security-state.enabled { color: var(--a-green); background: var(--a-green-soft); }
.admin-security-details { display: grid; gap: 16px; margin: 24px 0; padding-top: 24px; border-top: 1px solid var(--a-line); }
.admin-security-details > div { display: grid; grid-template-columns: 110px minmax(0, 1fr); gap: 16px; font-size: 14px; line-height: 1.8; }
.admin-security-details dt { color: var(--a-muted); }
.admin-security-details dd { margin: 0; overflow-wrap: anywhere; }
.admin-security-help, .admin-security-form > p { margin: 0; font-size: 14px; line-height: 1.8; color: var(--a-muted); }
.admin-security-actions, .admin-mfa-actions { display: flex; gap: 12px; flex-wrap: wrap; margin-top: 24px; }
.admin-security-form { display: grid; gap: 20px; }
.admin-security-confirm { display: flex; gap: 12px; align-items: flex-start; font-size: 14px; line-height: 1.8; }
.admin-security-confirm input { flex: 0 0 18px; width: 18px; height: 18px; margin-top: 4px; accent-color: var(--a-violet); }
.admin-security-form .admin-mfa-actions { margin-top: 0; }
@media (max-width: 480px) { .admin-security-card { padding: 20px; } .admin-security-details > div { grid-template-columns: 82px minmax(0, 1fr); gap: 12px; } .admin-security-actions button, .admin-mfa-actions button { flex: 1 1 140px; } }
</style>
