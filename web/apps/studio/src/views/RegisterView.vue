<script setup lang="ts">
import { computed, onBeforeUnmount, ref } from "vue";
import { useRoute, useRouter } from "vue-router";
import { ApiError, formatApiError } from "@starpage/api-client";

import AppIcon from "../components/AppIcon.vue";
import { SITE_BASE_URL } from "../lib/api";
import { useSessionStore } from "../stores/session";
import { useToastStore } from "../stores/toast";

const router = useRouter();
const route = useRoute();
const session = useSessionStore();
const toast = useToastStore();
const nickname = ref("");
const phone = ref("");
const password = ref("");
const inviteCode = ref(typeof route.query.invite === "string" ? route.query.invite.slice(0, 40) : "");
const channelCode = ref("");
const agree = ref(false);
const showPassword = ref(false);
const loading = ref(false);
const errorMessage = ref("");
const unconfirmed = ref(false);
let disposed = false;

const strength = computed(() => {
  const length = [...password.value].length;
  if (length < 8) return 0;
  let score = 1;
  if (/[A-Za-z]/.test(password.value) && /\d/.test(password.value)) score++;
  if (length >= 12) score++;
  return score;
});

const strengthHint = computed(() => ["至少 8 个字符", "密码强度较弱", "密码强度中等", "密码强度较强"][strength.value]);

async function submit() {
  if (loading.value || unconfirmed.value) return;
  if (!/^1[0-9]{10}$/.test(phone.value.trim())) {
    errorMessage.value = "请输入有效的 11 位手机号";
    return;
  }
  if ([...password.value].length < 8) {
    errorMessage.value = "密码至少需要 8 个字符";
    return;
  }
  if ([...nickname.value.trim()].length > 24) {
    errorMessage.value = "昵称不能超过 24 个字符";
    return;
  }
  if (!agree.value) {
    errorMessage.value = "请先阅读并同意用户协议与隐私政策";
    return;
  }
  showPassword.value = false;
  loading.value = true;
  errorMessage.value = "";
  try {
    await session.register({
      phone: phone.value.trim(),
      password: password.value,
      nickname: nickname.value.trim(),
      inviteCode: inviteCode.value.trim(),
      channelCode: channelCode.value.trim() || undefined,
      agreeTerms: agree.value,
      agreePrivacy: agree.value,
    });
    if (disposed) return;
    toast.success("账号创建成功，欢迎来到星页。");
    await router.replace("/");
  } catch (error) {
    if (disposed) return;
    unconfirmed.value = error instanceof ApiError && error.commitUnconfirmed;
    errorMessage.value = unconfirmed.value
      ? "账号创建结果暂未确认。请先前往登录页尝试登录，避免重复注册。"
      : formatApiError(error);
  } finally {
    loading.value = false;
  }
}
onBeforeUnmount(() => { disposed = true; });
</script>

<template>
  <main class="auth-page studio-auth register-page">
    <header class="auth-header">
      <RouterLink to="/" class="brand-lockup">
        <span class="starpage-mark" aria-hidden="true"></span>
        <strong class="quote-author">星页 <span>Studio</span></strong>
      </RouterLink>
      <a :href="SITE_BASE_URL" class="back-site">返回公共站 <AppIcon name="external" :size="15" /></a>
    </header>
    <div class="auth-art" aria-hidden="true"></div>

    <section class="auth-panel" aria-labelledby="register-title">
      <div class="auth-form-wrap">
        <h1 id="register-title">创建星页账号</h1>
        <p class="auth-lead">用手机号注册，开始创作你的第一个故事。</p>

        <form class="auth-form" novalidate :aria-busy="loading" @input="errorMessage = ''" @submit.prevent="submit">
          <fieldset class="auth-fields" :disabled="loading || unconfirmed">
            <div class="field">
              <label for="register-phone">手机号</label>
              <div class="input-with-prefix">
                <span aria-hidden="true">+86</span>
                <input
                  id="register-phone"
                  v-model="phone"
                  type="tel"
                  inputmode="numeric"
                  maxlength="11"
                  autocomplete="tel"
                  required
                  pattern="1[0-9]{10}"
                  placeholder="请输入 11 位手机号"
                />
              </div>
            </div>

            <div class="field">
              <div class="auth-field-head">
                <label for="register-password">设置密码</label>
                <small id="register-password-hint" class="field-hint">{{ strengthHint }}</small>
                <span v-if="password" class="strength-meter" :data-strength="strength" aria-hidden="true">
                  <i v-for="level in 3" :key="level" :class="{ active: level <= strength }"></i>
                </span>
              </div>
              <div class="input-with-action">
                <input
                  id="register-password"
                  v-model="password"
                  :type="showPassword ? 'text' : 'password'"
                  aria-describedby="register-password-hint"
                  autocomplete="new-password"
                  required
                  placeholder="建议字母与数字组合"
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

            <div class="field">
              <div class="auth-field-head">
                <label for="register-nickname">你的称呼</label>
                <small class="field-hint">选填</small>
              </div>
              <input id="register-nickname" v-model="nickname" maxlength="24" autocomplete="nickname" placeholder="例如：小满" />
            </div>

            <div class="auth-codes">
              <div class="field">
                <div class="auth-field-head">
                  <label for="register-invite">邀请码</label>
                  <small class="field-hint">选填</small>
                </div>
                <input id="register-invite" v-model="inviteCode" placeholder="如果有朋友邀请你" />
              </div>
              <div class="field">
                <div class="auth-field-head">
                  <label for="register-channel">渠道码</label>
                  <small class="field-hint">选填</small>
                </div>
                <input id="register-channel" v-model="channelCode" placeholder="合作伙伴渠道码" />
              </div>
            </div>

            <label class="check-row">
              <input v-model="agree" type="checkbox" required />
              <span>
                我已阅读并同意
                <a :href="`${SITE_BASE_URL}/terms`" target="_blank" rel="noopener">用户协议与 AIGC 内容规范</a>、
                <a :href="`${SITE_BASE_URL}/privacy`" target="_blank" rel="noopener">隐私政策</a>
              </span>
            </label>
          </fieldset>

          <p v-if="errorMessage" class="form-error" role="alert">{{ errorMessage }}</p>
          <RouterLink v-if="unconfirmed" class="auth-submit" to="/login">
            直接登录 <AppIcon name="chevron-right" :size="18" />
          </RouterLink>
          <button v-else class="auth-submit" type="submit" :disabled="loading">
            <span>{{ loading ? "正在创建…" : "创建账号，开始创作" }}</span>
            <AppIcon v-if="!loading" name="sparkles" :size="18" />
          </button>
        </form>
        <p v-if="!unconfirmed" class="auth-switch">已经有账号？<RouterLink to="/login">直接登录</RouterLink></p>
      </div>
    </section>
  </main>
</template>

<style src="./account/auth.css"></style>
