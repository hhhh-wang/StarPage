<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue';
import { ApiError, createRequestKey, formatApiError } from '@starpage/api-client';
import { createEnrollmentClient } from '../lib/admin-mfa';
import type { AdminMFASetup, AdminMFAStatus } from '../types';
import AdminIcon from './AdminIcon.vue';

const props = defineProps<{ setup: AdminMFASetup; embedded?: boolean }>();
const emit = defineEmits<{ completed: [status: AdminMFAStatus]; cancel: [message?: string]; busy: [value: boolean]; uncertain: [value: boolean] }>();
const code = ref(''), errorMessage = ref(''), submitting = ref(false), checking = ref(false), needsCheck = ref(false);
const heading = ref<HTMLElement | null>(null);
const codeInput = ref<HTMLInputElement | null>(null);
const inspectButton = ref<HTMLButtonElement | null>(null);
const now = ref(Date.now());
const remaining = computed(() => Math.max(0, Math.ceil((Date.parse(props.setup.expiresAt) - now.value) / 1000)));
const countdown = computed(() => `${Math.floor(remaining.value / 60)}:${String(remaining.value % 60).padStart(2, '0')}`);
const busy = computed(() => submitting.value || checking.value);
let client: ReturnType<typeof createEnrollmentClient> | null = null;
let disposed = false, generation = 0, timer: number | undefined;

function release() { client?.dispose(); client = null; code.value = ''; }
function cancel(message?: string) { if (busy.value) return; generation++; release(); emit('cancel', message); }
function applyStatus(status: AdminMFAStatus) {
  if (status.enrollmentId !== props.setup.enrollmentId) throw new ApiError('绑定状态与当前操作不一致，请重新查询。', 409, 1409);
  if (status.enabled === true && status.enrollmentStatus === 'consumed') {
    needsCheck.value = false; release(); emit('completed', status); return;
  }
  if (status.enrollmentStatus === 'canceled' || status.enrollmentStatus === 'expired' || status.enrollmentStatus === 'consumed') {
    const message = status.enrollmentStatus === 'canceled' ? '该绑定已取消或验证失败次数已用尽，请重新开始。' : status.enrollmentStatus === 'expired' ? '绑定已过期，请重新开始。' : '该绑定已使用，请重新登录核对当前验证方式。';
    needsCheck.value = false; release(); emit('cancel', message); return;
  }
  if (status.enrollmentStatus !== 'pending') throw new ApiError('绑定状态暂时无法确认，请重新查询。', 409, 1409);
  needsCheck.value = false;
  errorMessage.value = '绑定尚未完成，请输入验证器的下一次验证码，再明确确认绑定。';
}
async function confirm() {
  if (!client || busy.value || needsCheck.value || !remaining.value) return;
  if (!/^[0-9]{6}$/.test(code.value)) {
    errorMessage.value = '请输入验证器中显示的 6 位动态验证码。';
    codeInput.value?.focus();
    return;
  }
  const current = generation, currentClient = client, currentCode = code.value;
  const requestKey = createRequestKey();
  submitting.value = true; errorMessage.value = '';
  try {
    const status = await currentClient.confirm(currentCode, requestKey);
    if (disposed || current !== generation) return;
    applyStatus(status);
  } catch (failure) {
    if (disposed || current !== generation) return;
    const verifyFailure = failure instanceof ApiError && (failure.status === 401 || failure.status === 429);
    needsCheck.value = verifyFailure || !(failure instanceof ApiError) || failure.commitUnconfirmed || failure.status >= 500 || failure.status === 409;
    errorMessage.value = verifyFailure ? `${formatApiError(failure)} 请先查询本次绑定状态后再继续。` : needsCheck.value ? '绑定结果暂未确认。请先查询当前绑定状态，避免重复确认。' : formatApiError(failure);
  } finally { if (current === generation) { code.value = ''; submitting.value = false; } }
}
async function inspect() {
  if (!client || busy.value) return;
  const current = generation, currentClient = client;
  checking.value = true; errorMessage.value = '';
  try {
    const status = await currentClient.getStatus();
    if (!disposed && current === generation) applyStatus(status);
  } catch (failure) {
    if (!disposed && current === generation) {
      errorMessage.value = formatApiError(failure);
      if (failure instanceof ApiError && failure.status === 401) { release(); emit('cancel', '绑定凭据已失效，请重新登录核对验证方式。'); }
    }
  } finally { if (current === generation) checking.value = false; }
}
watch(() => props.setup, setup => {
  generation++; release(); client = createEnrollmentClient(setup);
  submitting.value = false; checking.value = false; needsCheck.value = false; errorMessage.value = ''; now.value = Date.now();
}, { immediate: true, flush: 'sync' });
watch(busy, value => emit('busy', value), { flush: 'sync' });
watch(busy, active => {
  if (active || !client) return;
  if (needsCheck.value) inspectButton.value?.focus();
  else codeInput.value?.focus();
}, { flush: 'post' });
watch(needsCheck, value => emit('uncertain', value), { flush: 'sync' });
function tick() {
  now.value = Date.now();
  if (!remaining.value && !busy.value && client) cancel('绑定已过期，请重新登录或开始绑定。');
}
onMounted(() => {
  tick();
  if (!client) return;
  timer = window.setInterval(tick, 1000);
  heading.value?.focus();
});
onBeforeUnmount(() => { disposed = true; generation++; release(); if (timer !== undefined) window.clearInterval(timer); });
</script>

<template>
  <section class="admin-mfa-enrollment" :aria-busy="busy" aria-labelledby="admin-mfa-heading">
    <div class="admin-mfa-heading">
      <h3 id="admin-mfa-heading" ref="heading" tabindex="-1">{{ embedded ? '在验证器中添加账号' : '绑定动态验证器' }}</h3>
      <span class="admin-mfa-expiry" :class="{ expiring: remaining <= 60 }" role="timer" :aria-label="`本次绑定还剩 ${remaining} 秒`">
        <AdminIcon name="clock" :size="16" />
        剩余 {{ countdown }}
      </span>
    </div>
    <p class="admin-mfa-help">打开手机验证器，手动添加账号，选择基于时间的动态验证码。</p>
    <dl class="admin-mfa-account">
      <div><dt>服务名称</dt><dd>{{ setup.issuer }}</dd></div>
      <div><dt>管理员账号</dt><dd>{{ setup.account }}</dd></div>
    </dl>
    <div class="admin-mfa-secret">
      <span><AdminIcon name="lock" :size="17" />绑定密钥</span>
      <code dir="ltr" aria-label="绑定密钥" translate="no">{{ setup.secret }}</code>
      <small>将密钥输入验证器，仅限本人使用。离开此页后将无法再次查看。</small>
    </div>
    <form @submit.prevent="confirm">
      <label class="admin-field">
        <span>新验证器的动态验证码</span>
        <input
          ref="codeInput"
          v-model="code"
          :disabled="busy || needsCheck || !remaining"
          autocomplete="one-time-code"
          inputmode="numeric"
          maxlength="6"
          placeholder="6 位数字"
          aria-describedby="admin-mfa-note"
        />
      </label>
      <p id="admin-mfa-note" class="admin-mfa-note">确认后旧登录会话将失效。请等待验证码更新后重新登录。</p>
      <p v-if="errorMessage" class="console-error" role="alert">{{ errorMessage }}</p>
      <div class="admin-mfa-actions">
        <button v-if="needsCheck" ref="inspectButton" type="button" class="admin-primary" :disabled="busy" @click="inspect">
          {{ checking ? '查询中…' : '查询绑定状态' }}
        </button>
        <button v-else type="submit" class="admin-primary" :disabled="busy || !remaining">
          {{ submitting ? '确认中…' : '确认绑定' }}
        </button>
        <button type="button" class="admin-secondary" :disabled="busy" @click="cancel()">退出绑定</button>
      </div>
    </form>
  </section>
</template>

<style scoped>
.admin-mfa-enrollment,
.admin-mfa-enrollment form {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: 16px;
  min-width: 0;
  width: 100%;
  overflow-wrap: anywhere;
}

.admin-mfa-heading,
.admin-mfa-expiry,
.admin-mfa-secret > span,
.admin-mfa-actions {
  display: flex;
  align-items: center;
  gap: 7px;
}

.admin-mfa-heading { justify-content: space-between; flex-wrap: wrap; gap: 10px; }
.admin-mfa-heading h3 { margin: 0; font-size: 20px; line-height: 1.45; }
.admin-mfa-expiry {
  padding: 6px 10px;
  border-radius: 9px;
  background: var(--a-violet-soft);
  color: var(--a-violet-active);
  font-size: 13px;
  font-weight: 600;
  font-variant-numeric: lining-nums tabular-nums;
}

.admin-mfa-expiry.expiring { color: var(--a-amber); background: var(--a-amber-soft); }
.admin-mfa-help, .admin-mfa-note { margin: 0; color: var(--a-muted); line-height: 1.75; }
.admin-mfa-account { display: grid; gap: 8px; margin: 0; }
.admin-mfa-account > div { display: grid; grid-template-columns: 88px minmax(0, 1fr); align-items: baseline; gap: 12px; }
.admin-mfa-account dt { color: var(--a-muted); font-size: 13px; }
.admin-mfa-account dd { margin: 0; font-weight: 600; }
.admin-mfa-secret {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: 10px;
  padding: 16px;
  border: 1px solid var(--a-line);
  border-radius: 14px;
  background: var(--a-paper);
}

.admin-mfa-secret > span { color: var(--a-body); font-weight: 600; }
.admin-mfa-secret code {
  font-family: var(--font-ui);
  font-variant-numeric: lining-nums tabular-nums;
  font-size: 17px;
  line-height: 1.7;
  font-weight: 700;
  letter-spacing: .07em;
  color: var(--a-ink);
  overflow-wrap: anywhere;
  user-select: all;
}

.admin-mfa-secret small, .admin-mfa-note { font-size: 13px; color: var(--a-muted); }
.admin-mfa-enrollment form { gap: 10px; }
.admin-mfa-enrollment .admin-field input {
  min-height: 46px;
  letter-spacing: .24em;
  font-size: 18px;
  font-variant-numeric: lining-nums tabular-nums;
}

.admin-mfa-enrollment input::placeholder { letter-spacing: normal; font-size: 14px; }
.admin-mfa-enrollment .console-error { margin: 0; }
.admin-mfa-actions { flex-wrap: wrap; gap: 12px; margin-top: 6px; }
.admin-mfa-actions button { flex: 1 1 124px; min-height: 44px; }

@media (max-width: 480px) {
  .admin-mfa-heading h3 { font-size: 18px; }
  .admin-mfa-secret { padding: 14px; }
  .admin-mfa-secret code { font-size: 16px; }
}
</style>
