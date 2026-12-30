<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import { ApiError, formatApiError } from '@starpage/api-client';
import AdminIcon from '../components/AdminIcon.vue';
import AdminMfaEnrollment from '../components/AdminMfaEnrollment.vue';
import { useAdminSession } from '../stores/session';
import { adminRedirect } from '../lib/navigation';
import type { AdminMFASetup } from '../types';

type LoginField = 'username' | 'password' | 'twoFactorCode';

const route = useRoute();
const router = useRouter();
const session = useAdminSession();
const loginForm = ref<HTMLFormElement | null>(null);
const loginHeading = ref<HTMLElement | null>(null);
const username = ref('');
const password = ref('');
const twoFactorCode = ref('');
const loading = ref(false);
const busy = computed(() => loading.value || session.loading);
const showPassword = ref(false);
const loginError = ref<{ field?: LoginField; message: string }>();
const recoveryError = ref('');
const invalidField = computed(() => loginError.value?.field ?? '');
const errorMessage = computed(() => loginError.value?.message ?? recoveryError.value);
const setup = ref<AdminMFASetup | null>(null);
const enrollmentBusy = ref(false);
const notice = ref('');
const enabledNotice = '动态验证器已绑定。等待验证码更新后，使用新的动态验证码登录。';
const message = computed(() => {
  if (notice.value) return notice.value;
  if (route.query.notice === 'mfa-enabled') return enabledNotice;
  if (route.query.notice === 'mfa-disabled') return '动态验证器已关闭，请重新登录。';
  if (route.query.notice === 'mfa-uncertain') return '上次绑定结果未确认，请重新登录核对当前验证方式。';
  return '';
});
let disposed = false;
let version = 0;
let loginAccepted = false;

function clearCredentials() {
  password.value = '';
  twoFactorCode.value = '';
  showPassword.value = false;
}

function cancelEnrollment(reason?: string) {
  setup.value = null;
  enrollmentBusy.value = false;
  clearCredentials();
  recoveryError.value = reason || '已退出绑定，请重新登录。';
}

function enrollmentCompleted() {
  setup.value = null;
  enrollmentBusy.value = false;
  clearCredentials();
  recoveryError.value = '';
  notice.value = enabledNotice;
  session.clear();
}

function showFieldError(field: LoginField, message: string) {
  loginError.value = { field, message };
  loginForm.value?.querySelector<HTMLInputElement>(`[name="${field}"]`)?.focus();
}

function clearFieldError(field: LoginField) {
  if (invalidField.value && invalidField.value !== field) return;
  loginError.value = undefined;
}

function enterConsole() {
  return router.replace(adminRedirect(route.query.redirect, permission => session.can(permission)));
}

async function login() {
  if (busy.value || setup.value) return;
  if (!username.value.trim()) return showFieldError('username', '请输入管理员账号。');
  if (!password.value) return showFieldError('password', '请输入密码。');
  if (twoFactorCode.value && !/^[0-9]{6}$/.test(twoFactorCode.value)) {
    return showFieldError('twoFactorCode', '请输入验证器中的 6 位数字验证码。');
  }

  const current = ++version;
  loading.value = true;
  loginError.value = undefined;
  recoveryError.value = '';
  try {
    const nextSetup = await session.login(username.value.trim(), password.value, twoFactorCode.value.trim());
    if (disposed || current !== version) return;
    clearCredentials();
    if (nextSetup) {
      setup.value = nextSetup;
      notice.value = '';
      return;
    }
    loginAccepted = true;
    await enterConsole();
  } catch (failure) {
    if (disposed || current !== version) return;
    const message = failure instanceof ApiError && failure.commitUnconfirmed
      ? '登录结果暂未确认，请稍后重新登录。'
      : formatApiError(failure);
    loginError.value = { message };
  } finally {
    if (current === version) loading.value = false;
  }
}

async function retrySession() {
  if (busy.value) return;
  loginError.value = undefined;
  recoveryError.value = '';
  const restored = await session.hydrate();
  if (disposed) return;
  if (restored) await enterConsole();
  else if (!session.loadError) recoveryError.value = '登录状态已失效，请重新登录。';
}

watch(username, (current, previous) => {
  clearFieldError('username');
  if (previous.trim() && current.trim().toLowerCase() !== previous.trim().toLowerCase()) {
    twoFactorCode.value = '';
    showPassword.value = false;
  }
  if (loading.value) {
    version++;
    session.clear();
    loading.value = false;
  }
  if (setup.value) cancelEnrollment('账号已变化，请重新登录。');
}, { flush: 'sync' });

watch(password, () => clearFieldError('password'), { flush: 'sync' });
watch(twoFactorCode, () => clearFieldError('twoFactorCode'), { flush: 'sync' });

watch(() => session.generation, () => {
  if (!loading.value && setup.value) cancelEnrollment('登录状态已变化，请重新登录。');
});

watch(setup, value => {
  if (!value) loginHeading.value?.focus();
}, { flush: 'post' });

onBeforeUnmount(() => {
  disposed = true;
  version++;
  setup.value = null;
  clearCredentials();
  if (loading.value && !loginAccepted) session.clear();
});
</script>

<template>
  <main class="console-login">
    <div class="console-login-spread">
      <div class="console-login-intro" aria-hidden="true"></div>
      <section class="console-login-panel">
        <div class="console-login-content">
          <h1 class="console-login-brand">
            <span class="starpage-mark" aria-hidden="true"></span>
            <strong>星页</strong>
            <span class="console-login-product">平台后台</span>
          </h1>

          <div v-if="setup" class="console-login-enrollment" :aria-busy="enrollmentBusy">
            <p class="console-message admin-mfa-login-note">此账号需要完成动态验证器绑定，再使用新的验证码登录。</p>
            <AdminMfaEnrollment
              :setup="setup"
              @completed="enrollmentCompleted"
              @cancel="cancelEnrollment"
              @busy="enrollmentBusy = $event"
            />
          </div>

          <form
            v-else
            ref="loginForm"
            novalidate
            aria-labelledby="admin-login-title"
            :aria-busy="busy"
            @submit.prevent="login"
          >
            <h2 id="admin-login-title" ref="loginHeading" tabindex="-1">管理员登录</h2>
            <p v-if="message" class="console-message admin-mfa-login-note" role="status">{{ message }}</p>
            <p v-if="session.loading" class="console-loading" role="status">正在读取登录状态…</p>
            <div v-else-if="session.loadError" class="console-error" role="alert">
              <span>登录状态读取失败：{{ session.loadError }}</span>
              <button type="button" :disabled="loading" @click="retrySession">
                <AdminIcon name="refresh" :size="16" />
                重新读取会话
              </button>
            </div>

            <fieldset class="console-fields" :disabled="busy">
              <label class="admin-field">
                <span>管理员账号</span>
                <input
                  v-model="username"
                  name="username"
                  required
                  autocomplete="username"
                  autocapitalize="none"
                  spellcheck="false"
                  maxlength="80"
                  placeholder="请输入平台分配的账号"
                  :aria-invalid="invalidField === 'username'"
                  aria-errormessage="admin-login-error"
                />
              </label>
              <div class="admin-field">
                <label for="admin-login-password">密码</label>
                <div class="console-password">
                  <input
                    id="admin-login-password"
                    v-model="password"
                    name="password"
                    required
                    :type="showPassword ? 'text' : 'password'"
                    autocomplete="current-password"
                    autocapitalize="none"
                    spellcheck="false"
                    placeholder="请输入密码"
                    :aria-invalid="invalidField === 'password'"
                    aria-errormessage="admin-login-error"
                  />
                  <button
                    type="button"
                    :aria-label="showPassword ? '隐藏密码' : '显示密码'"
                    :aria-pressed="showPassword"
                    aria-controls="admin-login-password"
                    @click="showPassword = !showPassword"
                  >
                    <AdminIcon name="eye" :size="20" />
                  </button>
                </div>
              </div>
              <label class="admin-field">
                <span>动态验证码 <small>已绑定验证器时必填</small></span>
                <input
                  v-model="twoFactorCode"
                  name="twoFactorCode"
                  inputmode="numeric"
                  autocomplete="one-time-code"
                  maxlength="6"
                  placeholder="6 位数字"
                  :aria-invalid="invalidField === 'twoFactorCode'"
                  aria-errormessage="admin-login-error"
                />
              </label>
            </fieldset>

            <p v-show="errorMessage" id="admin-login-error" class="console-error" role="alert">{{ errorMessage }}</p>
            <button class="admin-primary console-login-submit" :disabled="busy" type="submit">
              {{ loading ? '验证中…' : '进入平台后台' }}
            </button>
            <p class="console-login-note">
              <AdminIcon name="shield" :size="17" />
              仅限授权人员使用，管理操作将记入审计日志。
            </p>
          </form>
        </div>
      </section>
    </div>
  </main>
</template>

<style scoped>
.console-login {
  display: flex;
  align-items: center;
  justify-content: center;
  min-height: 100svh;
  padding: clamp(16px, 4svh, 48px) clamp(12px, 3vw, 44px);
}

.console-login-spread {
  display: grid;
  grid-template-columns: minmax(0, 4fr) minmax(0, 5fr);
  width: min(100%, clamp(920px, 135svh, 1080px));
  min-width: 0;
  overflow: hidden;
  border: 1px solid var(--a-line);
  border-radius: 20px;
  background: var(--a-surface);
  box-shadow: var(--sp-shadow);
}

.console-login-intro {
  padding: 0;
  background: var(--a-ink) url("@starpage/ui/art/beacon.webp") center / cover no-repeat;
}

/* 用原画比例撑开书页，绑定说明或错误提示增高时让插画随行延展。 */
.console-login-intro::before {
  display: block;
  content: "";
  aspect-ratio: 2 / 3;
}

.console-login-panel { padding: clamp(28px, 4vw, 56px); }
.console-login-content { width: min(100%, 408px); min-width: 0; }
.console-login-content:has(.console-login-enrollment) { width: min(100%, 440px); }
.console-login-brand {
  gap: 10px;
  margin: 0 0 clamp(24px, 3vw, 36px);
  font-size: 22px;
  line-height: 1.3;
}
.console-login-product {
  padding-left: 12px;
  border-left: 1px solid var(--a-control-line);
  color: var(--a-muted);
  font-size: 15px;
  font-weight: 500;
}
.console-login-panel h2 { margin: 0; font-size: clamp(24px, 2.2vw, 30px); line-height: 1.4; }
.admin-mfa-login-note { margin-block: 16px; padding: 12px 14px; }
.console-login-panel .console-loading { padding: 16px 0 0; text-align: left; }
.console-fields input { min-height: 46px; padding-inline: 14px; font-size: 16px; }
.console-fields input::placeholder { color: var(--a-muted); font-size: 14px; letter-spacing: normal; }
.console-fields input[autocomplete="one-time-code"] { letter-spacing: .24em; font-variant-numeric: lining-nums tabular-nums; }
.console-password { position: relative; }
.console-password input { padding-right: 52px; }
.console-password button {
  position: absolute;
  inset: 1px 1px 1px auto;
  border: 0;
  background: transparent;
  color: var(--a-muted);
}
.console-password button:is(:hover, [aria-pressed="true"]):not(:disabled) {
  color: var(--a-violet-active);
  background: var(--a-violet-soft);
}
.console-password button:focus-visible { outline-offset: -4px; }
.console-login-note {
  display: flex;
  align-items: flex-start;
  justify-content: center;
  gap: 7px;
  margin-bottom: 0;
}
.console-login-note svg { flex: none; margin-top: 3px; color: var(--a-violet); }

@media (max-width: 719px) {
  .console-login-spread { grid-template-columns: minmax(0, 1fr); width: min(100%, 480px); }
  .console-login-panel { padding: 28px clamp(18px, 5.5vw, 32px); }
  .console-login-intro {
    order: 1;
    background-image: url("@starpage/ui/art/beacon-wide.webp");
    background-position: center;
  }
  .console-login-intro::before { aspect-ratio: 5 / 2; max-height: 160px; }
  .console-login-panel .console-fields { gap: 16px; margin-top: 20px; }
  .console-login-submit { margin-top: 20px; }
}
</style>
