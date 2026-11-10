<script setup lang="ts">
import { computed, onBeforeUnmount, ref } from "vue";
import { useRoute, useRouter } from "vue-router";
import { formatApiError } from "@starpage/api-client";

import AppIcon from "../components/AppIcon.vue";
import AppModal from "../components/AppModal.vue";
import { api } from "../lib/api";
import { useSessionStore } from "../stores/session";
import { useToastStore } from "../stores/toast";

const route = useRoute();
const router = useRouter();
const session = useSessionStore();
const toast = useToastStore();

const mode = ref<"password" | "sms">("password");
const phone = ref("13800138000");
const password = ref("starpage123");
const smsCode = ref("");
const showPassword = ref(false);
const loading = ref(false);
const sending = ref(false);
const countdown = ref(0);
const errorMessage = ref("");
const resetMode = ref(false);
const resetPhone = ref("13800138000");
const resetCode = ref("");
const resetPassword = ref("");
const resetSending = ref(false);
const resetSubmitting = ref(false);
const resetCountdown = ref(0);
const resetError = ref("");
let countdownTimer: number | undefined;
let resetTimer: number | undefined;

const canSubmit = computed(() => {
  if (!phone.value.trim()) return false;
  return mode.value === "password" ? password.value.length >= 8 : smsCode.value.length === 6;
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
    toast.success("欢迎回来，继续把灵感变成故事。");
    const redirect = typeof route.query.redirect === "string" ? route.query.redirect : "/";
    await router.replace(redirect);
  } catch (error) {
    errorMessage.value = formatApiError(error);
  } finally {
    loading.value = false;
  }
}

async function sendSMSCode() {
  if (!phone.value.trim() || sending.value || countdown.value > 0) return;
  sending.value = true;
  try {
    const response = await api.post<{ devCode?: string }>("/api/v1/auth/sms/send", {
      phone: phone.value.trim(),
      purpose: "login",
    });
    if (response.devCode) {
      smsCode.value = response.devCode;
      toast.info(`开发环境验证码：${response.devCode}`);
    } else {
      toast.success("验证码已发送");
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
    toast.error(formatApiError(error));
  } finally {
    sending.value = false;
  }
}

function useDemo() {
  phone.value = "13800138000";
  password.value = "starpage123";
  mode.value = "password";
}

function openReset() {
  resetPhone.value = phone.value;
  resetCode.value = "";
  resetPassword.value = "";
  resetError.value = "";
  resetMode.value = true;
}

async function sendResetCode() {
  if (!resetPhone.value.trim() || resetSending.value || resetCountdown.value > 0) return;
  resetSending.value = true;
  try {
    const response = await api.post<{ devCode?: string }>("/api/v1/auth/sms/send", {
      phone: resetPhone.value.trim(),
      purpose: "reset",
    });
    if (response.devCode) {
      resetCode.value = response.devCode;
      toast.info(`开发环境验证码：${response.devCode}`);
    } else {
      toast.success("重置验证码已发送");
    }
    resetCountdown.value = 60;
    resetTimer = window.setInterval(() => {
      resetCountdown.value--;
      if (resetCountdown.value <= 0 && resetTimer) window.clearInterval(resetTimer);
    }, 1000);
  } catch (error) {
    resetError.value = formatApiError(error);
  } finally {
    resetSending.value = false;
  }
}

async function submitReset() {
  if (!resetCode.value.trim() || resetPassword.value.length < 8) {
    resetError.value = "请输入 6 位验证码和至少 8 位的新密码";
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
    toast.success("密码已重置，请使用新密码登录");
    resetMode.value = false;
    phone.value = resetPhone.value.trim();
    password.value = resetPassword.value;
  } catch (error) {
    resetError.value = formatApiError(error);
  } finally {
    resetSubmitting.value = false;
  }
}

onBeforeUnmount(() => {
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
        <a href="http://localhost:3000" class="back-site">返回公共站 <AppIcon name="external" :size="14" /></a>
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
        <div><strong>12,680</strong><small>个故事正在被创造</small></div>
      </div>
    </section>

    <section class="auth-panel">
      <div class="auth-form-wrap">
        <p class="eyebrow">WELCOME BACK</p>
        <h1>继续你的<br /><em>创作旅程</em></h1>
        <p class="auth-lead">登录后，从上次停下的那一页继续。</p>

        <div class="segmented auth-tabs">
          <button :class="{ active: mode === 'password' }" @click="mode = 'password'">密码登录</button>
          <button :class="{ active: mode === 'sms' }" @click="mode = 'sms'">验证码登录</button>
        </div>

        <form @submit.prevent="submit">
          <label class="field">
            <span>手机号</span>
            <div class="input-with-prefix">
              <span>+86</span>
              <input v-model="phone" inputmode="numeric" maxlength="11" autocomplete="tel" placeholder="请输入手机号" />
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
              <button type="button" class="input-action" @click="showPassword = !showPassword">
                <AppIcon :name="showPassword ? 'eye-off' : 'eye'" :size="18" />
              </button>
            </div>
          </label>

          <label v-else class="field">
            <span>短信验证码</span>
            <div class="input-with-action">
              <input v-model="smsCode" inputmode="numeric" maxlength="6" autocomplete="one-time-code" placeholder="6 位验证码" />
              <button type="button" class="sms-button" :disabled="countdown > 0 || sending" @click="sendSMSCode">
                {{ countdown > 0 ? `${countdown}s 后重发` : sending ? "发送中…" : "发送验证码" }}
              </button>
            </div>
          </label>

          <p v-if="errorMessage" class="form-error">{{ errorMessage }}</p>

          <button class="auth-submit" type="submit" :disabled="!canSubmit || loading">
            <span>{{ loading ? "正在进入…" : "进入创作台" }}</span>
            <AppIcon v-if="!loading" name="chevron-right" :size="18" />
          </button>
        </form>

        <button class="demo-login" type="button" @click="useDemo">
          <AppIcon name="sparkles" :size="16" />
          使用演示账号：13800138000 / starpage123
        </button>

        <p class="auth-switch">
          还没有账号？<RouterLink to="/register">创建一个免费账号</RouterLink>
        </p>
        <p class="auth-legal">
          登录即表示你同意 <a href="/terms">用户协议</a> 与 <a href="/privacy">隐私政策</a>
        </p>
      </div>
    </section>

    <AppModal :open="resetMode" title="重置密码" subtitle="ACCOUNT RECOVERY" width="480px" @close="resetMode = false">
      <label class="field">
        <span>手机号</span>
        <input v-model="resetPhone" inputmode="numeric" maxlength="11" placeholder="请输入注册手机号" />
      </label>
      <label class="field">
        <span>短信验证码</span>
        <div class="input-with-action">
          <input v-model="resetCode" inputmode="numeric" maxlength="6" placeholder="6 位验证码" />
          <button type="button" class="sms-button" :disabled="resetSending || resetCountdown > 0" @click="sendResetCode">
            {{ resetCountdown > 0 ? `${resetCountdown}s` : resetSending ? "发送中…" : "发送验证码" }}
          </button>
        </div>
      </label>
      <label class="field">
        <span>新密码</span>
        <input v-model="resetPassword" type="password" autocomplete="new-password" placeholder="至少 8 个字符" />
      </label>
      <p v-if="resetError" class="form-error">{{ resetError }}</p>
      <div class="assistant-tip">
        <AppIcon name="shield" :size="15" />
        <p>重置成功后，建议立即检查登录设备与通知中心。</p>
      </div>
      <template #footer>
        <button class="secondary-button" @click="resetMode = false">取消</button>
        <button class="primary-button" :disabled="resetSubmitting" @click="submitReset">
          {{ resetSubmitting ? "正在重置…" : "确认重置密码" }}
        </button>
      </template>
    </AppModal>
  </main>
</template>
