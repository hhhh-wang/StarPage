<script setup lang="ts">
import { computed, onBeforeUnmount, ref } from "vue";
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
const phone = ref("");
const password = ref("");
const agree = ref(false);
const smsCode = ref("");
const showPassword = ref(false);
const loading = ref(false);
const sending = ref(false);
const countdown = ref(0);
const errorMessage = ref("");
const resetMode = ref(false);
const resetPhone = ref("");
const resetCode = ref("");
const resetPassword = ref("");
const resetSending = ref(false);
const resetSubmitting = ref(false);
const resetCountdown = ref(0);
const resetError = ref("");
const resetUnconfirmed = ref(false);
const smsMessage = ref("");
const resetSMSMessage = ref("");
let countdownTimer: number | undefined;
let resetTimer: number | undefined;
let disposed = false;

const validPhone = computed(() => /^1[0-9]{10}$/.test(phone.value.trim()));
const validResetPhone = computed(() => /^1[0-9]{10}$/.test(resetPhone.value.trim()));

const canSubmit = computed(() => {
  if (!validPhone.value || !agree.value) return false;
  return mode.value === "password" ? [...password.value].length >= 8 : /^[0-9]{6}$/.test(smsCode.value.trim());
});

async function submit() {
  if (!canSubmit.value || loading.value) return;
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
    if (!disposed) errorMessage.value = error instanceof ApiError && error.commitUnconfirmed ? "登录结果暂未确认，请稍后重新登录。" : formatApiError(error);
  } finally {
    loading.value = false;
  }
}

async function sendSMSCode() {
  if (!validPhone.value || sending.value || loading.value || countdown.value > 0) return;
  sending.value = true;
  errorMessage.value = "";
  const sentPhone = phone.value.trim();
  try {
    const response = await api.post<{ devCode?: string }>("/api/v1/auth/sms/send", {
      phone: sentPhone,
      purpose: "login",
    });
    if (disposed) return;
    if (response.devCode && phone.value.trim() === sentPhone) {
      smsCode.value = response.devCode;
      smsMessage.value = "当前为开发环境，测试验证码已填入。";
    } else {
      smsMessage.value = "验证码已发送，5 分钟内有效。";
    }
    countdown.value = 60;
    countdownTimer = window.setInterval(() => {
      countdown.value -= 1;
      if (countdown.value <= 0 && countdownTimer) {
        window.clearInterval(countdownTimer);
        countdownTimer = undefined;
      }
    }, 1000);
  } catch (error) {
    if (!disposed) errorMessage.value = formatApiError(error);
  } finally {
    sending.value = false;
  }
}

function openReset() {
  if (loading.value) return;
  resetPhone.value = phone.value;
  resetCode.value = "";
  resetPassword.value = "";
  if (!resetUnconfirmed.value) resetError.value = "";
  resetMode.value = true;
}

async function sendResetCode() {
  if (!validResetPhone.value || resetSending.value || resetSubmitting.value || resetUnconfirmed.value || resetCountdown.value > 0) return;
  resetSending.value = true;
  resetError.value = "";
  const sentPhone = resetPhone.value.trim();
  try {
    const response = await api.post<{ devCode?: string }>("/api/v1/auth/sms/send", {
      phone: sentPhone,
      purpose: "reset",
    });
    if (disposed) return;
    if (response.devCode && resetPhone.value.trim() === sentPhone) {
      resetCode.value = response.devCode;
      resetSMSMessage.value = "当前为开发环境，测试验证码已填入。";
    } else {
      resetSMSMessage.value = "验证码已发送，5 分钟内有效。";
    }
    resetCountdown.value = 60;
    resetTimer = window.setInterval(() => {
      resetCountdown.value--;
      if (resetCountdown.value <= 0 && resetTimer) {
        window.clearInterval(resetTimer);
        resetTimer = undefined;
      }
    }, 1000);
  } catch (error) {
    if (!disposed) resetError.value = formatApiError(error);
  } finally {
    resetSending.value = false;
  }
}

async function submitReset() {
  if (resetSubmitting.value || resetUnconfirmed.value || resetSending.value) return;
  if (!validResetPhone.value || !/^[0-9]{6}$/.test(resetCode.value.trim()) || [...resetPassword.value].length < 8) {
    resetError.value = "请输入有效手机号、6 位数字验证码和至少 8 个字符的新密码";
    return;
  }
  resetSubmitting.value = true;
  resetError.value = "";
  try {
    await api.post("/api/v1/auth/password/reset", {
      phone: resetPhone.value.trim(),
      code: resetCode.value.trim(),
      newPassword: resetPassword.value,
    });
    if (disposed) return;
    toast.success("密码已重置，旧设备已退出，请使用新密码登录");
    resetMode.value = false;
    phone.value = resetPhone.value.trim();
    password.value = "";
    resetPassword.value = "";
    resetCode.value = "";
    mode.value = "password";
  } catch (error) {
    if (disposed) return;
    resetUnconfirmed.value = error instanceof ApiError && error.commitUnconfirmed;
    resetError.value = resetUnconfirmed.value ? "重置结果暂未确认。请关闭弹窗，先尝试使用新密码登录，避免重复重置。" : formatApiError(error);
  } finally {
    resetSubmitting.value = false;
  }
}

onBeforeUnmount(() => {
  disposed = true;
  if (countdownTimer) window.clearInterval(countdownTimer);
  if (resetTimer) window.clearInterval(resetTimer);
});
</script>

<template>
  <main class="auth-page studio-auth">
    <section class="auth-art">
      <div class="auth-art-top">
        <RouterLink to="/" class="brand-lockup">
          <span class="brand-mark">星</span>
          <span>StarPage Studio</span>
        </RouterLink>
        <a :href="SITE_BASE_URL" class="back-site">返回公共站 <AppIcon name="external" :size="14" /></a>
      </div>
      <div class="auth-quote">
        <span class="quote-mark">“</span>
        <p>故事不是从完美的第一句话开始的，而是从你愿意写下的第一个念头开始。</p>
        <span class="quote-author">星页创作手记 · 01</span>
      </div>
      <div class="auth-art-card auth-art-card-one">
        <span>今天</span>
        <strong>把一个小小的心愿<br />变成一本会发光的书。</strong>
        <small>AI 故事 · 角色 · 分镜 · 画布 · 朗读</small>
      </div>
      <div class="auth-art-card auth-art-card-two">
        <span class="mini-orbit">✦</span>
        <div><strong>从一个灵感开始</strong><small>写故事 · 创作角色 · 编排星页</small></div>
      </div>
    </section>

    <section class="auth-panel">
      <div class="auth-form-wrap">
        <p class="eyebrow">WELCOME BACK</p>
        <h1>继续你的<br /><em>创作旅程</em></h1>
        <p class="auth-lead">登录后，从上次停下的那一页继续。</p>

        <div class="segmented auth-tabs">
          <button :class="{ active: mode === 'password' }" :aria-pressed="mode === 'password'" :disabled="loading" @click="mode = 'password'; errorMessage = ''">密码登录</button>
          <button :class="{ active: mode === 'sms' }" :aria-pressed="mode === 'sms'" :disabled="loading" @click="mode = 'sms'; errorMessage = ''">验证码登录</button>
        </div>

        <form :aria-busy="loading" @submit.prevent="submit">
          <fieldset class="auth-fields" :disabled="loading">
          <label class="field">
            <span>手机号</span>
            <div class="input-with-prefix">
              <span>+86</span>
              <input v-model="phone" :disabled="sending" inputmode="numeric" maxlength="11" autocomplete="tel" required pattern="1[0-9]{10}" placeholder="请输入 11 位手机号" />
            </div>
          </label>

          <label v-if="mode === 'password'" class="field">
            <span>密码 <button type="button" class="text-button" @click="openReset">忘记密码？</button></span>
            <div class="input-with-action">
              <input
                v-model="password"
                :type="showPassword ? 'text' : 'password'"
                autocomplete="current-password"
                placeholder="请输入密码"
              />
              <button type="button" class="input-action" :aria-label="showPassword ? '隐藏密码' : '显示密码'" :aria-pressed="showPassword" @click="showPassword = !showPassword">
                <AppIcon :name="showPassword ? 'eye-off' : 'eye'" :size="18" />
              </button>
            </div>
          </label>

          <label v-else class="field">
            <span>短信验证码</span>
            <div class="input-with-action">
              <input v-model="smsCode" inputmode="numeric" maxlength="6" autocomplete="one-time-code" placeholder="6 位验证码" />
              <button type="button" class="sms-button" :disabled="!validPhone || countdown > 0 || sending" @click="sendSMSCode">
                {{ countdown > 0 ? `${countdown}s 后重发` : sending ? "发送中…" : "发送验证码" }}
              </button>
            </div>
          </label>

          <p v-if="smsMessage && mode === 'sms'" class="auth-message" role="status">{{ smsMessage }}</p>
          <label class="check-row"><input v-model="agree" type="checkbox" /><span>我已阅读并同意 <a :href="`${SITE_BASE_URL}/terms`" target="_blank" rel="noopener">用户协议</a> 与 <a :href="`${SITE_BASE_URL}/privacy`" target="_blank" rel="noopener">隐私政策</a></span></label>
          <p v-if="errorMessage" class="form-error" role="alert">{{ errorMessage }}</p>

          <button class="auth-submit" type="submit" :disabled="!canSubmit || loading">
            <span>{{ loading ? "正在进入…" : "进入创作台" }}</span>
            <AppIcon v-if="!loading" name="chevron-right" :size="18" />
          </button>
          </fieldset>
        </form>

        <p class="auth-switch">
          还没有账号？<RouterLink to="/register">创建一个免费账号</RouterLink>
        </p>
        <p class="auth-legal">
          账号与创作内容将按隐私政策受到保护。
        </p>
      </div>
    </section>

    <AppModal :open="resetMode" :closable="!resetSubmitting && !resetSending" :busy="resetSubmitting" title="重置密码" subtitle="ACCOUNT RECOVERY" width="480px" @close="resetMode = false">
      <fieldset class="auth-fields" :disabled="resetSubmitting || resetSending || resetUnconfirmed">
      <label class="field">
        <span>手机号</span>
        <input v-model="resetPhone" inputmode="numeric" maxlength="11" placeholder="请输入注册手机号" />
      </label>
      <label class="field">
        <span>短信验证码</span>
        <div class="input-with-action">
          <input v-model="resetCode" inputmode="numeric" maxlength="6" placeholder="6 位验证码" />
          <button type="button" class="sms-button" :disabled="!validResetPhone || resetSending || resetCountdown > 0" @click="sendResetCode">
            {{ resetCountdown > 0 ? `${resetCountdown}s` : resetSending ? "发送中…" : "发送验证码" }}
          </button>
        </div>
      </label>
      <label class="field">
        <span>新密码</span>
        <input v-model="resetPassword" type="password" autocomplete="new-password" placeholder="至少 8 个字符" />
      </label>
      </fieldset>
      <p v-if="resetSMSMessage" class="auth-message" role="status">{{ resetSMSMessage }}</p>
      <p v-if="resetError" class="form-error" role="alert">{{ resetError }}</p>
      <div class="assistant-tip">
        <AppIcon name="shield" :size="15" />
        <p>重置成功后，所有旧登录设备将退出，需要使用新密码重新登录。</p>
      </div>
      <template #footer>
        <button class="secondary-button" :disabled="resetSubmitting || resetSending" @click="resetMode = false">关闭</button>
        <button class="primary-button" :disabled="resetSubmitting || resetSending || resetUnconfirmed" @click="submitReset">
          {{ resetSubmitting ? "正在重置…" : "确认重置密码" }}
        </button>
      </template>
    </AppModal>
  </main>
</template>

<style src="./account/auth.css"></style>
