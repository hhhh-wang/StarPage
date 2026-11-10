<script setup lang="ts">
import SiteIcon from "~/components/SiteIcon.vue";
import { useSiteApi, useSiteAuth } from "~/composables/useSiteApi";

const route = useRoute();
const router = useRouter();
const api = useSiteApi();
const auth = useSiteAuth();
const toast = useSiteToast();
const mode = ref<"login" | "register" | "reset">(String(route.query.mode) === "register" ? "register" : "login");
const loginType = ref<"password" | "sms">("password");
const account = ref("");
const password = ref("");
const nickname = ref("");
const inviteCode = ref("");
const channelCode = ref(String(route.query.channel || ""));
const smsCode = ref("");
const agree = ref(true);
const loading = ref(false);
const sending = ref(false);
const countdown = ref(0);
const errorMessage = ref("");
const resetSending = ref(false);
const resetCountdown = ref(0);
const resetSubmitting = ref(false);
let resetTimer: number | undefined;
let countdownTimer: number | undefined;

async function submitLogin() {
  if (loading.value) return;
  loading.value = true;
  errorMessage.value = "";
  try {
    if (loginType.value === "password") await auth.login(account.value.trim(), password.value);
    else await auth.loginWithSMS(account.value.trim(), smsCode.value.trim());
    toast.success("欢迎回来，继续去读或去写一个故事。");
    const redirect = typeof route.query.redirect === "string" ? route.query.redirect : "/";
    await router.replace(redirect);
  } catch (error) {
    errorMessage.value = formatError(error);
  } finally {
    loading.value = false;
  }
}

async function submitRegister() {
  if (!agree.value) {
    errorMessage.value = "请先阅读并同意用户协议与隐私政策";
    return;
  }
  loading.value = true;
  errorMessage.value = "";
  try {
    await auth.register({
      phone: account.value.trim(),
      password: password.value,
      nickname: nickname.value.trim(),
      inviteCode: inviteCode.value.trim() || undefined,
      channelCode: channelCode.value.trim() || undefined,
      agreeTerms: agree.value,
      agreePrivacy: agree.value,
    });
    toast.success("账号创建成功，已获得 80 积分");
    const redirect = typeof route.query.redirect === "string" ? route.query.redirect : "/";
    await router.replace(redirect);
  } catch (error) {
    errorMessage.value = formatError(error);
  } finally {
    loading.value = false;
  }
}

async function sendCode() {
  if (!account.value.trim() || sending.value || countdown.value > 0) return;
  sending.value = true;
  try {
    const response = await api.post<{ devCode?: string }>("/api/v1/auth/sms/send", { phone: account.value.trim(), purpose: "login" });
    if (response.devCode) {
      smsCode.value = response.devCode;
      toast.info(`开发环境验证码：${response.devCode}`);
    } else {
      toast.success("验证码已发送");
    }
    countdown.value = 60;
    countdownTimer = window.setInterval(() => {
      countdown.value--;
      if (countdown.value <= 0 && countdownTimer) window.clearInterval(countdownTimer);
    }, 1000);
  } catch (error) {
    toast.error(formatError(error));
  } finally {
    sending.value = false;
  }
}

async function sendResetCode() {
  if (!account.value.trim() || resetSending.value || resetCountdown.value > 0) return;
  resetSending.value = true;
  errorMessage.value = "";
  try {
    const response = await api.post<{ devCode?: string }>("/api/v1/auth/sms/send", {
      phone: account.value.trim(),
      purpose: "reset",
    });
    if (response.devCode) {
      smsCode.value = response.devCode;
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
    errorMessage.value = formatError(error);
  } finally {
    resetSending.value = false;
  }
}

async function submitReset() {
  if (!smsCode.value.trim() || password.value.length < 8) {
    errorMessage.value = "请输入 6 位验证码和至少 8 位的新密码";
    return;
  }
  resetSubmitting.value = true;
  errorMessage.value = "";
  try {
    await api.post("/api/v1/auth/password/reset", {
      phone: account.value.trim(),
      code: smsCode.value.trim(),
      newPassword: password.value,
    });
    toast.success("密码已重置，请使用新密码登录");
    mode.value = "login";
    loginType.value = "password";
    smsCode.value = "";
  } catch (error) {
    errorMessage.value = formatError(error);
  } finally {
    resetSubmitting.value = false;
  }
}

function fillDemo() {
  mode.value = "login";
  loginType.value = "password";
  account.value = "13800138000";
  password.value = "starpage123";
}

function formatError(error: unknown) {
  if (error && typeof error === "object" && "message" in error) return String(error.message);
  return "操作失败，请稍后再试";
}

onMounted(async () => {
  const user = await auth.load();
  if (user) await router.replace("/");
});

onBeforeUnmount(() => {
  if (countdownTimer) window.clearInterval(countdownTimer);
  if (resetTimer) window.clearInterval(resetTimer);
});

useSeoMeta({
  title: "登录星页 · 继续你的创作与阅读",
  description: "登录星页，继续阅读、收藏和创作你的绘本故事。",
});
</script>

<template>
  <div class="site-login-page">
    <section class="site-login-art">
      <NuxtLink class="login-brand" to="/"><span class="public-mark"><i>星</i></span><span class="public-brand-copy"><strong>星页</strong><small>STARPAGE</small></span></NuxtLink>
      <div class="login-art-copy"><span class="quote-star">✦</span><p>“每一个故事，<br />都在等一个愿意翻开它的人。”</p><small>星页阅读手记</small></div>
      <div class="login-art-paper"><span>今天，也读一个<br />温柔的故事吧。</span><i>✦</i></div>
      <NuxtLink class="login-back" to="/">回到首页 <SiteIcon name="arrow-right" :size="14" /></NuxtLink>
    </section>
    <section class="site-login-panel">
      <div class="site-login-form-wrap">
        <div class="login-mode-tabs"><button :class="{ active: mode === 'login' }" @click="mode = 'login'">登录</button><button :class="{ active: mode === 'register' }" @click="mode = 'register'">注册</button></div>
        <template v-if="mode === 'login'">
          <p class="public-eyebrow">WELCOME BACK</p><h1>继续读，<br />或者继续写。</h1><p class="login-subtitle">登录后可以收藏作品、参与互动，并进入你的创作空间。</p>
          <div class="login-type-switch"><button :class="{ active: loginType === 'password' }" @click="loginType = 'password'">密码登录</button><button :class="{ active: loginType === 'sms' }" @click="loginType = 'sms'">验证码登录</button></div>
          <form @submit.prevent="submitLogin"><label class="site-field"><span>手机号</span><div><span class="phone-prefix">+86</span><input v-model="account" inputmode="numeric" maxlength="11" placeholder="请输入手机号" /></div></label><label v-if="loginType === 'password'" class="site-field"><span>密码 <button v-if="loginType === 'password'" type="button" class="login-forgot" @click="mode = 'reset'">忘记密码？</button></span><input v-model="password" type="password" autocomplete="current-password" placeholder="请输入密码" /></label><label v-else class="site-field"><span>验证码</span><div><input v-model="smsCode" inputmode="numeric" maxlength="6" placeholder="6 位验证码" /><button type="button" :disabled="sending || countdown > 0" @click="sendCode">{{ countdown > 0 ? `${countdown}s` : "发送验证码" }}</button></div></label><p v-if="errorMessage" class="site-form-error">{{ errorMessage }}</p><button class="site-login-submit" type="submit" :disabled="loading">{{ loading ? "正在登录…" : "登录星页" }}<SiteIcon v-if="!loading" name="arrow-right" :size="16" /></button></form>
          <button class="demo-account" @click="fillDemo">使用演示账号 13800138000 / starpage123</button>
          <p class="login-switch">还没有账号？<button @click="mode = 'register'">创建一个免费账号</button></p>
        </template>
        <template v-else-if="mode === 'reset'">
          <p class="public-eyebrow">ACCOUNT RECOVERY</p><h1>找回你的<br />创作空间。</h1><p class="login-subtitle">通过注册手机号验证身份，然后设置一个新密码。</p>
          <form @submit.prevent="submitReset"><label class="site-field"><span>手机号</span><div><span class="phone-prefix">+86</span><input v-model="account" inputmode="numeric" maxlength="11" placeholder="注册手机号" /></div></label><label class="site-field"><span>验证码</span><div><input v-model="smsCode" inputmode="numeric" maxlength="6" placeholder="6 位验证码" /><button type="button" :disabled="resetSending || resetCountdown > 0" @click="sendResetCode">{{ resetCountdown > 0 ? `${resetCountdown}s` : resetSending ? "发送中…" : "发送验证码" }}</button></div></label><label class="site-field"><span>新密码 <small>至少 8 位</small></span><input v-model="password" type="password" autocomplete="new-password" placeholder="请输入新密码" /></label><p v-if="errorMessage" class="site-form-error">{{ errorMessage }}</p><button class="site-login-submit" type="submit" :disabled="resetSubmitting">{{ resetSubmitting ? "正在重置…" : "确认重置密码" }}<SiteIcon v-if="!resetSubmitting" name="shield" :size="16" /></button></form>
          <p class="login-switch">想起密码了？<button @click="mode = 'login'">返回登录</button></p>
        </template>
        <template v-else>
          <p class="public-eyebrow">JOIN STARPAGE</p><h1>从今天开始，<br />讲一个自己的故事。</h1><p class="login-subtitle">注册即获得 80 体验积分，完成你的第一本绘本。</p>
          <form @submit.prevent="submitRegister"><div class="site-form-row"><label class="site-field"><span>你的称呼</span><input v-model="nickname" placeholder="例如：小满" /></label><label class="site-field"><span>手机号</span><div><span class="phone-prefix">+86</span><input v-model="account" inputmode="numeric" maxlength="11" placeholder="手机号" /></div></label></div><label class="site-field"><span>设置密码 <small>至少 8 位</small></span><input v-model="password" type="password" autocomplete="new-password" placeholder="建议字母与数字组合" /></label><div class="site-form-row"><label class="site-field"><span>邀请码 <small>选填</small></span><input v-model="inviteCode" placeholder="双方各得 50 积分" /></label><label class="site-field"><span>渠道码 <small>选填</small></span><input v-model="channelCode" placeholder="合作伙伴渠道码" /></label></div><label class="site-agreement"><input v-model="agree" type="checkbox" /><span>我已阅读并同意 <NuxtLink to="/terms">用户协议</NuxtLink>、<NuxtLink to="/privacy">隐私政策</NuxtLink> 与 AIGC 内容规范</span></label><p v-if="errorMessage" class="site-form-error">{{ errorMessage }}</p><button class="site-login-submit" type="submit" :disabled="loading">{{ loading ? "正在创建…" : "创建账号" }}<SiteIcon v-if="!loading" name="sparkles" :size="16" /></button></form>
          <p class="login-switch">已经有账号？<button @click="mode = 'login'">直接登录</button></p>
        </template>
        <p class="login-legal">登录、注册即表示你理解并同意 AIGC 内容标识与未成年人保护规范。</p>
      </div>
    </section>
  </div>
</template>
