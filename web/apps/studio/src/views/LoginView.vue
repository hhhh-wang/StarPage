<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, ref, watch, type Ref } from "vue";
import { useRoute, useRouter } from "vue-router";
import { ApiError, formatApiError } from "@starpage/api-client";

import AppIcon from "../components/AppIcon.vue";
import AppModal from "../components/AppModal.vue";
import { api, SITE_BASE_URL } from "../lib/api";
import { useSessionStore } from "../stores/session";
import { useToastStore } from "../stores/toast";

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
const resetUnconfirmed = ref(false);
let disposed = false;

const { phone, validPhone, code: smsCode, sending, countdown, message: smsMessage, send: sendSMSCode } =
  useSMSCode("login", loading, errorMessage);
const {
  phone: resetPhone, validPhone: validResetPhone, code: resetCode, sending: resetSending,
  countdown: resetCountdown, message: resetSMSMessage, send: sendResetCode,
} = useSMSCode("reset", computed(() => resetSubmitting.value || resetUnconfirmed.value), resetError);

const busy = computed(() => loading.value || sending.value);
const resetBusy = computed(() => resetSubmitting.value || resetSending.value);
const validPassword = computed(() => [...password.value].length >= 8);
const validCode = computed(() => /^[0-9]{6}$/.test(smsCode.value.trim()));
const canSubmit = computed(() => {
  if (!validPhone.value || !agree.value) return false;
  return mode.value === "password" ? validPassword.value : validCode.value;
});

function useSMSCode(purpose: "login" | "reset", blocked: Ref<boolean>, error: Ref<string>) {
  const phone = ref("");
  const validPhone = computed(() => /^1[0-9]{10}$/.test(phone.value.trim()));
  const code = ref("");
  const sending = ref(false);
  const message = ref("");
  const countdown = ref(0);
  let timer: number | undefined;

  watch(phone, () => {
    code.value = "";
    message.value = "";
  }, { flush: "sync" });

  async function send() {
    if (!validPhone.value || blocked.value || sending.value || countdown.value > 0) return;
    sending.value = true;
    error.value = "";
    message.value = "";
    const sentPhone = phone.value.trim();
    try {
      const response = await api.post<{ devCode?: string }>("/api/v1/auth/sms/send", {
        phone: sentPhone,
        purpose,
      });
      if (disposed || phone.value.trim() !== sentPhone) return;
      code.value = response.devCode ?? "";
      message.value = response.devCode ? "当前为开发环境，测试验证码已填入。" : "验证码已发送，5 分钟内有效。";
      countdown.value = 60;
      timer = window.setInterval(() => {
        countdown.value--;
        if (countdown.value <= 0) window.clearInterval(timer);
      }, 1000);
    } catch (reason) {
      if (!disposed && phone.value.trim() === sentPhone) error.value = formatApiError(reason);
    } finally {
      sending.value = false;
    }
  }

  onBeforeUnmount(() => window.clearInterval(timer));
  return { phone, validPhone, code, sending, countdown, message, send };
}

function switchMode(next: "password" | "sms") {
  if (busy.value || mode.value === next) return;
  mode.value = next;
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
  try {
    if (mode.value === "password") {
      await session.login(phone.value.trim(), password.value);
    } else {
      await session.loginWithSMS(phone.value.trim(), smsCode.value.trim());
    }
    if (disposed) return;
    toast.success("欢迎回来，继续把灵感变成故事。");
    const candidate = route.query.redirect;
    const redirect = typeof candidate === "string" && /^\/(?!\/)/.test(candidate) && !/[\\\u0000-\u001f]/.test(candidate) && !/^\/(login|register)([/?#]|$)/.test(candidate) ? candidate : "/";
    await router.replace(redirect);
  } catch (error) {
    if (disposed) return;
    errorMessage.value = error instanceof ApiError && error.commitUnconfirmed
      ? "登录结果暂未确认，请稍后重新登录。"
      : formatApiError(error);
  } finally {
    loading.value = false;
  }
}

function openReset() {
  if (busy.value) return;
  showPassword.value = false;
  loginNotice.value = "";
  if (!resetUnconfirmed.value) {
    resetPhone.value = phone.value;
    resetError.value = "";
  }
  resetMode.value = true;
}

function closeReset() {
  resetMode.value = false;
  resetPassword.value = "";
  showResetPassword.value = false;
  if (resetUnconfirmed.value) {
    phone.value = resetPhone.value.trim();
    password.value = "";
    errorMessage.value = "重置结果暂未确认，请先尝试使用新密码登录。";
  }
}

async function submitReset() {
  if (resetBusy.value || resetUnconfirmed.value) return;
  if (!validResetPhone.value || !/^[0-9]{6}$/.test(resetCode.value.trim()) || [...resetPassword.value].length < 8) {
    resetError.value = "请输入有效手机号、6 位数字验证码和至少 8 个字符的新密码";
    return;
  }
  resetSubmitting.value = true;
  showResetPassword.value = false;
  resetSMSMessage.value = "";
  resetError.value = "";
  try {
    await api.post("/api/v1/auth/password/reset", {
      phone: resetPhone.value.trim(),
      code: resetCode.value.trim(),
      newPassword: resetPassword.value,
    });
    if (disposed) return;
    closeReset();
    errorMessage.value = "";
    loginNotice.value = "密码已重置，旧设备已退出，请使用新密码登录。";
    phone.value = resetPhone.value.trim();
    password.value = "";
    resetCode.value = "";
    mode.value = "password";
  } catch (error) {
    if (disposed) return;
    resetUnconfirmed.value = error instanceof ApiError && error.commitUnconfirmed;
    resetError.value = resetUnconfirmed.value
      ? "重置结果暂未确认。请关闭弹窗，先尝试使用新密码登录，避免重复重置。"
      : formatApiError(error);
  } finally {
    resetSubmitting.value = false;
  }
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
                <button type="button" class="sms-button" :disabled="!validPhone || countdown > 0 || sending" @click="sendSMSCode">
                  {{ countdown > 0 ? countdown + "s 后重发" : sending ? "发送中…" : "发送验证码" }}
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

          <div v-if="errorMessage" class="form-error" role="alert">
            <span>{{ errorMessage }}</span>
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
        <fieldset class="auth-fields" :disabled="resetBusy || resetUnconfirmed">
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
                inputmode="numeric"
                maxlength="6"
                autocomplete="one-time-code"
                placeholder="6 位验证码"
                @input="resetSMSMessage = ''"
              />
              <button type="button" class="sms-button" :disabled="!validResetPhone || resetSending || resetCountdown > 0" @click="sendResetCode">
                {{ resetCountdown > 0 ? resetCountdown + "s 后重发" : resetSending ? "发送中…" : "发送验证码" }}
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
                :type="showResetPassword ? 'text' : 'password'"
                autocomplete="new-password"
                placeholder="至少 8 个字符"
              />
              <button
                type="button"
                class="input-action"
                :aria-label="showResetPassword ? '隐藏密码' : '显示密码'"
                :aria-pressed="showResetPassword"
                @click="showResetPassword = !showResetPassword"
              >
                <AppIcon :name="showResetPassword ? 'eye-off' : 'eye'" :size="19" />
              </button>
            </div>
          </div>
        </fieldset>
        <p v-if="resetError" class="form-error" role="alert">{{ resetError }}</p>
        <p class="auth-reset-tip">
          <AppIcon name="shield" :size="17" />
          重置成功后，所有旧登录设备将退出，需要使用新密码重新登录。
        </p>
      </form>
      <template #footer>
        <button type="button" class="secondary-button" :disabled="resetBusy" @click="closeReset">关闭</button>
        <button type="submit" form="studio-reset-form" class="primary-button" :disabled="resetBusy || resetUnconfirmed">
          {{ resetSubmitting ? "正在重置…" : "确认重置密码" }}
        </button>
      </template>
    </AppModal>
  </main>
</template>

<style src="./account/auth.css"></style>
