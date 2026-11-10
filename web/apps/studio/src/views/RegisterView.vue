<script setup lang="ts">
import { computed, ref } from "vue";
import { useRouter } from "vue-router";
import { formatApiError } from "@starpage/api-client";

import AppIcon from "../components/AppIcon.vue";
import { useSessionStore } from "../stores/session";
import { useToastStore } from "../stores/toast";

const router = useRouter();
const session = useSessionStore();
const toast = useToastStore();
const nickname = ref("");
const phone = ref("");
const password = ref("");
const inviteCode = ref("");
const channelCode = ref("");
const agree = ref(true);
const loading = ref(false);
const errorMessage = ref("");

const strength = computed(() => {
  let score = 0;
  if (password.value.length >= 8) score++;
  if (/[A-Za-z]/.test(password.value) && /\d/.test(password.value)) score++;
  if (password.value.length >= 12) score++;
  return score;
});

async function submit() {
  if (loading.value) return;
  if (!agree.value) {
    errorMessage.value = "请先阅读并同意用户协议与隐私政策";
    return;
  }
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
    toast.success("账号创建成功，已获得 80 积分。");
    await router.replace("/");
  } catch (error) {
    errorMessage.value = formatApiError(error);
  } finally {
    loading.value = false;
  }
}
</script>

<template>
  <main class="auth-page studio-auth register-page">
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
        <p>每一个孩子都有一本属于自己的书，只是它还在等待被打开。</p>
        <span class="quote-author">星页创作手记 · 02</span>
      </div>
      <div class="auth-steps-card">
        <div><span>01</span><strong>写下灵感</strong><small>一句话也可以</small></div>
        <div><span>02</span><strong>长出角色</strong><small>让他们有自己的样子</small></div>
        <div><span>03</span><strong>变成一本书</strong><small>翻页、朗读、分享</small></div>
      </div>
    </section>
    <section class="auth-panel">
      <div class="auth-form-wrap">
        <p class="eyebrow">CREATE YOUR SPACE</p>
        <h1>开始你的<br /><em>第一本绘本</em></h1>
        <p class="auth-lead">注册后立即获得 80 体验积分。</p>
        <form @submit.prevent="submit">
          <label class="field">
            <span>你的称呼</span>
            <input v-model="nickname" maxlength="24" autocomplete="nickname" placeholder="例如：小满" />
          </label>
          <label class="field">
            <span>手机号</span>
            <div class="input-with-prefix">
              <span>+86</span>
              <input v-model="phone" inputmode="numeric" maxlength="11" autocomplete="tel" placeholder="请输入手机号" />
            </div>
          </label>
          <label class="field">
            <span>设置密码 <small class="field-hint">至少 8 个字符</small></span>
            <input v-model="password" type="password" autocomplete="new-password" placeholder="建议字母与数字组合" />
            <span class="strength-meter"><i :style="{ width: `${strength * 33.3}%` }" /></span>
          </label>
          <label class="field">
            <span>邀请码 <small class="field-hint">选填，双方各得 50 积分</small></span>
            <input v-model="inviteCode" placeholder="如果有朋友邀请你" />
          </label>
          <label class="field">
            <span>渠道码 <small class="field-hint">选填</small></span>
            <input v-model="channelCode" placeholder="合作伙伴渠道码" />
          </label>
          <label class="check-row">
            <input v-model="agree" type="checkbox" />
            <span>我已阅读并同意 <a href="/terms">用户协议</a>、<a href="/privacy">隐私政策</a> 与 AIGC 内容规范</span>
          </label>
          <p v-if="errorMessage" class="form-error">{{ errorMessage }}</p>
          <button class="auth-submit" type="submit" :disabled="loading">
            <span>{{ loading ? "正在创建…" : "创建账号，开始创作" }}</span>
            <AppIcon v-if="!loading" name="sparkles" :size="18" />
          </button>
        </form>
        <p class="auth-switch">已经有账号？<RouterLink to="/login">直接登录</RouterLink></p>
      </div>
    </section>
  </main>
</template>
