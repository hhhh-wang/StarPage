<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, ref, watch } from "vue";
import { useRoute, useRouter } from "vue-router";
import { ApiError, createRequestKey, formatApiError } from "@starpage/api-client";

import AppIcon from "../components/AppIcon.vue";
import AppModal from "../components/AppModal.vue";
import { api, SITE_BASE_URL } from "../lib/api";
import { useSessionStore } from "../stores/session";
import { useToastStore } from "../stores/toast";
import { smsUnconfirmed, useSmsCode } from "./account/useSmsCode";

const route = useRoute();
const router = useRouter();
const session = useSessionStore();
const toast = useToastStore();

const mode = ref<"password" | "sms">("password");
const password = ref("");
const passwordInput = ref<HTMLInputElement | null>(null);
const agree = ref(false);
const showPassword = ref(false);
const loading = ref(false);
const errorMessage = ref("");
const loginNotice = ref("");
const resetMode = ref(false);
const resetPassword = ref("");
const showResetPassword = ref(false);
const resetSubmitting = ref(false);
const resetError = ref("");
let disposed = false;

const {
  phone, validPhone, code: smsCode, sending, countdown, retryPending, retryNotice, message: smsMessage,
  send: sendSMSCode, clearCode: clearLoginCode, restoring: loginRestoring,
} = useSmsCode("login", () => busy.value || mode.value !== "sms", errorMessage);
const {
  phone: resetPhone, validPhone: validResetPhone, code: resetCode, sending: resetSending,
  countdown: resetCountdown, retryPending: resetRetryPending, message: resetSMSMessage,
  send: sendResetCode, clearCode: clearResetCode, retryNotice: resetRetryNotice,
  restoring: resetRestoring, resetUnconfirmed, setResetPending, resolveReset,
} = useSmsCode("reset", () => !resetMode.value || resetBusy.value || resetUnconfirmed.value, resetError);

const busy = computed<boolean>(() => session.loading || session.signedIn || resetMode.value || loading.value || sending.value);
const resetBusy = computed<boolean>(() => session.loading || session.signedIn || resetSubmitting.value || resetSending.value);
const loginWarning = computed(() => {
  if (errorMessage.value || retryNotice.value) return errorMessage.value || retryNotice.value;
  return mode.value === "password" && !busy.value && resetUnconfirmed.value && phone.value === resetPhone.value && !password.value
    ? "重置结果暂未确认，请先尝试使用新密码登录。" : "";
});
const validPassword = computed(() => [...password.value].length >= 8);
const validCode = computed(() => /^[0-9]{6}$/.test(smsCode.value.trim()));
const canSubmit = computed(() => {
  if (!validPhone.value || !agree.value) return false;
  return mode.value === "password" ? validPassword.value : validCode.value;
});

function switchMode(next: "password" | "sms") {
  if (busy.value || mode.value === next) return;
  mode.value = next;
  clearLoginCode();
  showPassword.value = false;
  errorMessage.value = "";
  loginNotice.value = "";
}

async function returnToPassword() {
  switchMode("password");
  await nextTick();
  passwordInput.value?.focus();
}

async function submit() {
  if (!canSubmit.value || busy.value) return;
  showPassword.value = false;
  loginNotice.value = "";
  smsMessage.value = "";
  loading.value = true;
  errorMessage.value = "";
  const target = phone.value.trim();
  try {
    if (mode.value === "password") {
      await session.login(target, password.value);
      await resolveReset(target);
    } else {
      await session.loginWithSMS(target, smsCode.value.trim());
      clearLoginCode();
    }
    if (disposed) return;
    toast.success("欢迎回来，继续把灵感变成故事。");
    const candidate = route.query.redirect;
    const redirect = typeof candidate === "string" && /^\/(?!\/)/.test(candidate) && !/[\\\u0000-\u001f]/.test(candidate) && !/^\/(login|register)([/?#]|$)/.test(candidate) ? candidate : "/";
    await router.replace(redirect);
  } catch (error) {
    if (disposed) return;
    if (mode.value === "sms" && error instanceof ApiError && [401, 409, 429].includes(error.status)) clearLoginCode();
    if (error instanceof ApiError && error.status === 401 && mode.value === "password" && await resolveReset(target)) {
      errorMessage.value = "新密码登录未成功，请核对密码或重新获取验证码找回密码。";
    } else if (mode.value === "sms" && smsUnconfirmed(error)) {
      clearLoginCode();
      errorMessage.value = "登录结果暂未确认，请使用密码登录或重新获取验证码。";
    } else if (mode.value === "sms" && error instanceof ApiError && error.status === 401) {
      errorMessage.value = "请核对手机号和最新验证码，验证码可能已过期。";
    } else {
      errorMessage.value = smsUnconfirmed(error) ? "登录结果暂未确认，请稍后重新登录。" : formatApiError(error);
    }
  } finally {
    loading.value = false;
  }
}

watch(resetPhone, () => {
  resetPassword.value = "";
  showResetPassword.value = false;
}, { flush: "sync" });

function openReset() {
  if (busy.value || mode.value !== "password") return;
  showPassword.value = false;
  loginNotice.value = "";
  resetPhone.value = phone.value;
  resetError.value = "";
  resetMode.value = true;
}

function closeReset() {
  if (resetBusy.value) return;
  resetMode.value = false;
  resetPassword.value = "";
  showResetPassword.value = false;
  clearResetCode();
  if (resetUnconfirmed.value) {
    phone.value = resetPhone.value.trim();
    password.value = "";
    errorMessage.value = "";
  }
}

async function submitReset() {
  if (!resetMode.value || resetBusy.value || resetRestoring.value || resetUnconfirmed.value) return;
  if (!validResetPhone.value || !/^[0-9]{6}$/.test(resetCode.value.trim()) || [...resetPassword.value].length < 8) {
    resetError.value = "请输入有效手机号、6 位数字验证码和至少 8 个字符的新密码";
    return;
  }
  resetSubmitting.value = true;
  showResetPassword.value = false;
  resetSMSMessage.value = "";
  resetError.value = "";
  const target = resetPhone.value.trim();
  const generation = session.generation;
  try {
    const key = createRequestKey();
    setResetPending(true);
    const result = await api.post<{ reset: boolean }>("/api/v1/auth/password/reset", {
      phone: target,
      code: resetCode.value.trim(),
      newPassword: resetPassword.value,
    }, { headers: { "Idempotency-Key": key } });
    if (result?.reset !== true) throw new ApiError("重置结果暂未确认", 200, 1504);
    setResetPending(false);
  } catch (error) {
    if (disposed || generation !== session.generation) return;
    if (smsUnconfirmed(error) || (error instanceof ApiError && error.status === 409)) {
      clearResetCode();
      resetPassword.value = "";
      resetError.value = "重置结果暂未确认。请关闭弹窗，先尝试使用新密码登录，避免重复重置。";
    } else {
      setResetPending(false);
      if (error instanceof ApiError && [401, 429].includes(error.status)) clearResetCode();
      resetError.value = formatApiError(error);
    }
    return;
  } finally {
    resetSubmitting.value = false;
  }
  if (disposed || generation !== session.generation) return;
  closeReset();
  phone.value = target;
  password.value = "";
  errorMessage.value = "";
  loginNotice.value = "密码已重置，旧设备已退出，请使用新密码登录。";
}

onBeforeUnmount(() => { disposed = true; });
</script>

<template>
  <main class="auth-page studio-auth">
    <header class="auth-header">
      <RouterLink to="/" class="brand-lockup">
        <span class="starpage-mark" aria-hidden="true"></span>
        <strong class="quote-author">星页 <span>Studio</span></strong>
      </RouterLink>
      <a :href="SITE_BASE_URL" class="back-site">返回公共站 <AppIcon name="external" :size="15" /></a>
    </header>
    <div class="auth-art" aria-hidden="true"></div>

    <section class="auth-panel" aria-labelledby="login-title">
      <div class="auth-form-wrap">
        <h1 id="login-title">欢迎回来</h1>
        <p class="auth-lead">登录星页工作台，继续上次的创作。</p>

        <div class="segmented auth-tabs" role="group" aria-label="登录方式">
          <button
            type="button"
            :class="{ active: mode === 'password' }"
            :aria-pressed="mode === 'password'"
            :disabled="busy"
            @click="switchMode('password')"
          >
            密码登录
          </button>
          <button
            type="button"
            :class="{ active: mode === 'sms' }"
            :aria-pressed="mode === 'sms'"
            :disabled="busy"
            @click="switchMode('sms')"
          >
            验证码登录
          </button>
        </div>

        <form class="auth-form" :aria-busy="busy" @input="errorMessage = ''" @submit.prevent="submit">
          <p v-if="loginNotice" class="auth-message" role="status">{{ loginNotice }}</p>
          <fieldset class="auth-fields" :disabled="busy">
            <div class="field">
              <div class="auth-field-head">
                <label for="login-phone">手机号</label>
                <small v-if="phone && !validPhone" id="login-phone-hint" class="field-hint">请输入有效的 11 位手机号</small>
              </div>
              <div class="input-with-prefix">
                <span aria-hidden="true">+86</span>
                <input
                  id="login-phone"
                  v-model="phone"
                  :aria-describedby="phone && !validPhone ? 'login-phone-hint' : undefined"
                  type="tel"
                  inputmode="numeric"
                  maxlength="11"
                  autocomplete="tel"
                  required
                  pattern="1[0-9]{10}"
                  placeholder="请输入 11 位手机号"
                  @input="loginNotice = ''"
                />
              </div>
            </div>

            <div v-if="mode === 'password'" class="field">
              <div class="auth-field-head">
                <label for="login-password">密码</label>
                <small v-if="password && !validPassword" id="login-password-hint" class="field-hint">至少 8 个字符</small>
                <button type="button" class="text-button" @click="openReset">忘记密码？</button>
              </div>
              <div class="input-with-action">
                <input
                  id="login-password"
                    ref="passwordInput"
                  v-model="password"
                  :type="showPassword ? 'text' : 'password'"
                  :aria-describedby="password && !validPassword ? 'login-password-hint' : undefined"
                  autocomplete="current-password"
                  required
                  placeholder="请输入密码"
                />
                <button
                  type="button"
                  class="input-action"
                  :aria-label="showPassword ? '隐藏密码' : '显示密码'"
                  :aria-pressed="showPassword"
                  @click="showPassword = !showPassword"
                >
                  <AppIcon :name="showPassword ? 'eye-off' : 'eye'" :size="19" />
                </button>
              </div>
            </div>

            <div v-else class="field">
              <div class="auth-field-head">
                <label for="login-code">短信验证码</label>
                <small v-if="smsCode && !validCode" id="login-code-hint" class="field-hint">请输入 6 位数字</small>
              </div>
              <div class="input-with-action">
                <input
                  id="login-code"
                  v-model="smsCode"
                  :aria-describedby="smsCode && !validCode ? 'login-code-hint' : undefined"
                  inputmode="numeric"
                  maxlength="6"
                  pattern="[0-9]{6}"
                  autocomplete="one-time-code"
                  required
                  placeholder="6 位验证码"
                  @input="smsMessage = ''"
                />
                <button type="button" class="sms-button" :disabled="!validPhone || loginRestoring || countdown > 0 || sending" @click="sendSMSCode">
                  {{ sending ? "发送中…" : countdown > 0 ? countdown + "s 后重发" : retryPending ? "重试发送" : "发送验证码" }}
                </button>
              </div>
              <p v-if="smsMessage && !errorMessage" class="auth-message" role="status">{{ smsMessage }}</p>
            </div>

            <label class="check-row">
              <input v-model="agree" type="checkbox" required />
              <span>
                我已阅读并同意
                <a :href="`${SITE_BASE_URL}/terms`" target="_blank" rel="noopener">用户协议</a> 与
                <a :href="`${SITE_BASE_URL}/privacy`" target="_blank" rel="noopener">隐私政策</a>
              </span>
            </label>
          </fieldset>

          <div v-if="loginWarning" class="form-error" role="alert">
            <span>{{ loginWarning }}</span>
            <button v-if="mode === 'sms'" type="button" class="text-button" @click="returnToPassword">切换到密码登录</button>
          </div>
          <button class="auth-submit" type="submit" :disabled="!canSubmit || busy">
            <span>{{ loading ? "正在进入…" : "进入创作台" }}</span>
            <AppIcon v-if="!loading" name="chevron-right" :size="18" />
          </button>
        </form>

        <p class="auth-switch">还没有账号？<RouterLink to="/register">创建一个免费账号</RouterLink></p>
      </div>
    </section>

    <AppModal :open="resetMode" :closable="!resetBusy" title="重置密码" width="460px" @close="closeReset">
      <form id="studio-reset-form" class="auth-form auth-reset" :aria-busy="resetBusy" @input="resetError = ''" @submit.prevent="submitReset">
        <fieldset class="auth-fields" :disabled="resetBusy">
          <div class="field">
            <label for="reset-phone">手机号</label>
            <input
              id="reset-phone"
              v-model="resetPhone"
              type="tel"
              inputmode="numeric"
              maxlength="11"
              autocomplete="tel"
              placeholder="请输入注册手机号"
            />
          </div>
          <div class="field">
            <label for="reset-code">短信验证码</label>
            <div class="input-with-action">
              <input
                id="reset-code"
                v-model="resetCode"
                :disabled="resetUnconfirmed"
                inputmode="numeric"
                maxlength="6"
                autocomplete="one-time-code"
                placeholder="6 位验证码"
                @input="resetSMSMessage = ''"
              />
              <button type="button" class="sms-button" :disabled="!validResetPhone || resetRestoring || resetUnconfirmed || resetSending || resetCountdown > 0" @click="sendResetCode">
                {{ resetSending ? "发送中…" : resetCountdown > 0 ? resetCountdown + "s 后重发" : resetRetryPending ? "重试发送" : "发送验证码" }}
              </button>
            </div>
            <p v-if="resetSMSMessage && !resetError" class="auth-message" role="status">{{ resetSMSMessage }}</p>
          </div>
          <div class="field">
            <label for="reset-password">新密码</label>
            <div class="input-with-action">
              <input
                id="reset-password"
                v-model="resetPassword"
                :disabled="resetUnconfirmed"
                :type="showResetPassword ? 'text' : 'password'"
                autocomplete="new-password"
                placeholder="至少 8 个字符"
              />
              <button
                type="button"
                class="input-action"
                :aria-label="showResetPassword ? '隐藏密码' : '显示密码'"
                :disabled="resetUnconfirmed"
                :aria-pressed="showResetPassword"
                @click="showResetPassword = !showResetPassword"
              >
                <AppIcon :name="showResetPassword ? 'eye-off' : 'eye'" :size="19" />
              </button>
            </div>
          </div>
        </fieldset>
        <p v-if="resetError || resetRetryNotice || (resetUnconfirmed && !resetSubmitting)" class="form-error" role="alert">
          {{ resetError || resetRetryNotice || "上次重置结果暂未确认，请先尝试使用新密码登录。" }}
        </p>
        <p class="auth-reset-tip">
          <AppIcon name="shield" :size="17" />
          重置成功后，所有旧登录设备将退出，需要使用新密码重新登录。
        </p>
      </form>
      <template #footer>
        <button type="button" class="secondary-button" :disabled="resetBusy" @click="closeReset">关闭</button>
        <button type="submit" form="studio-reset-form" class="primary-button" :disabled="resetBusy || resetRestoring || resetUnconfirmed">
          {{ resetSubmitting ? "正在重置…" : "确认重置密码" }}
        </button>
      </template>
    </AppModal>
  </main>
</template>

<style src="./account/auth.css"></style>
