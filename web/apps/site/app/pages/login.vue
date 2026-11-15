<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, reactive, ref, watch } from 'vue';
import { ApiError, formatApiError } from '@starpage/api-client';
import SiteIcon from '~/components/SiteIcon.vue';
import { useSiteApi, useSiteAuth } from '~/composables/useSiteApi';
import { loginRedirect } from '~/utils/public-navigation';
import { queryText } from '~/utils/editorial';
type Mode = 'login' | 'register' | 'reset';
const route = useRoute(), router = useRouter(), api = useSiteApi(), auth = useSiteAuth();
const mode = ref<Mode>(['register','reset'].includes(queryText(route.query, 'mode')) ? queryText(route.query, 'mode') as Mode : 'login');
const loginType = ref<'password' | 'sms'>('password');
const account = ref(''), password = ref(''), nickname = ref('');
const inviteCode = ref(queryText(route.query, 'invite', 40)), channelCode = ref(queryText(route.query, 'channel', 40));
const smsCode = ref(''), agree = ref(false), showPassword = ref(false), loading = ref(false), sending = ref(false);
const errorMessage = ref(''), message = ref('');
const uncertain = reactive({ register: false, reset: false });
const countdowns = reactive({ login: 0, reset: 0 });
const countdown = computed(() => mode.value === 'reset' ? countdowns.reset : countdowns.login);
const busy = computed(() => loading.value || sending.value);
const validPhone = computed(() => /^1[0-9]{10}$/.test(account.value.trim()));
const blocked = computed(() => mode.value !== 'login' && uncertain[mode.value]);
let timer: number | undefined, disposed = false;
function switchMode(next: Mode) {
  if (busy.value) return;
  mode.value = next; smsCode.value = ''; password.value = ''; showPassword.value = false;
  errorMessage.value = ''; message.value = '';
  void router.replace({ query: { ...route.query, mode: next === 'login' ? undefined : next } });
}
function validation(kind: Mode) {
  if (!validPhone.value) return '请输入有效的 11 位手机号。';
  if ((kind === 'reset' || kind === 'login' && loginType.value === 'sms') && !/^[0-9]{6}$/.test(smsCode.value.trim())) return '请输入 6 位数字验证码。';
  if ((kind !== 'login' || loginType.value === 'password') && [...password.value].length < 8) return '密码至少需要 8 个字符。';
  if (kind === 'register' && [...nickname.value.trim()].length > 24) return '昵称最多 24 个字符。';
  if (kind !== 'reset' && !agree.value) return '请先阅读并同意用户协议和隐私政策。';
  return '';
}
async function submit(kind: Mode) {
  if (busy.value || kind !== mode.value || kind !== 'login' && uncertain[kind]) return;
  errorMessage.value = validation(kind); if (errorMessage.value) return;
  loading.value = true; message.value = '';
  const phone = account.value.trim(), secret = password.value, code = smsCode.value.trim();
  try {
    if (kind === 'reset') {
      await api.post('/api/v1/auth/password/reset', { phone, code, newPassword: secret });
      if (disposed) return;
      password.value = ''; smsCode.value = ''; mode.value = 'login'; loginType.value = 'password';
      message.value = '密码已重置，旧设备已退出，请使用新密码登录。';
    } else {
      if (kind === 'register') await auth.register({ phone, password: secret, nickname: nickname.value.trim(), inviteCode: inviteCode.value.trim() || undefined, channelCode: channelCode.value.trim() || undefined, agreeTerms: true, agreePrivacy: true });
      else if (loginType.value === 'password') await auth.login(phone, secret);
      else await auth.loginWithSMS(phone, code);
      if (!disposed) { password.value = ''; await router.replace(loginRedirect(route.query.redirect)); }
    }
  } catch (failure) {
    if (disposed) return;
    const unknown = !(failure instanceof ApiError) || failure.commitUnconfirmed || failure.status >= 500;
    if (kind !== 'login' && unknown) {
      uncertain[kind] = true;
      errorMessage.value = kind === 'register' ? '账号创建结果暂未确认，请先返回登录尝试登录，避免重复注册。' : '密码更新结果暂未确认，请先返回登录尝试新密码，避免重复重置。';
    } else errorMessage.value = formatApiError(failure);
  } finally { loading.value = false; }
}
function submitLogin() { return submit('login'); }
function submitRegister() { return submit('register'); }
function submitReset() { return submit('reset'); }
async function sendCode() {
  const purpose = mode.value === 'reset' ? 'reset' : 'login';
  if (busy.value || blocked.value || countdowns[purpose] > 0) return;
  if (!validPhone.value) { errorMessage.value = '请先填写有效的 11 位手机号。'; return; }
  sending.value = true; errorMessage.value = ''; message.value = '';
  const phone = account.value.trim();
  try {
    const result = await api.post<{ devCode?: string }>('/api/v1/auth/sms/send', { phone, purpose });
    if (disposed) return;
    if (result.devCode && account.value.trim() === phone) { smsCode.value = result.devCode; message.value = '当前是开发环境，测试验证码已填入。'; }
    else message.value = '验证码已发送，5 分钟内有效。';
    countdowns[purpose] = 60;
    if (timer === undefined) timer = window.setInterval(() => { countdowns.login = Math.max(0, countdowns.login - 1); countdowns.reset = Math.max(0, countdowns.reset - 1); if (!countdowns.login && !countdowns.reset) { window.clearInterval(timer); timer = undefined; } }, 1000);
  } catch (failure) { if (!disposed) errorMessage.value = formatApiError(failure); }
  finally { sending.value = false; }
}
watch(() => route.query.mode, value => { if (!busy.value) { const next: Mode = value === 'register' || value === 'reset' ? value : 'login'; if (mode.value !== next) { mode.value = next; password.value = ''; smsCode.value = ''; errorMessage.value = ''; } } });
onMounted(async () => { const user = await auth.load(); if (!disposed && user && mode.value !== 'reset' && !busy.value) await router.replace(loginRedirect(route.query.redirect)); });
onBeforeUnmount(() => { disposed = true; if (timer !== undefined) window.clearInterval(timer); });
useSeoMeta({ title: '登录与注册 · 星页', description: '登录星页账号，继续阅读、收藏与创作。支持密码登录、验证码登录和密码恢复。' });
</script>
<template><div class="account-public"><section class="account-intro"><p class="public-eyebrow">YOUR STARPAGE ACCOUNT</p><h1>故事与灵感，<br /><em>从这里继续</em></h1><p>登录后保存阅读位置、收藏作品，也可以进入创作台，写下自己的星页。</p><NuxtLink to="/square">先去广场读一读 <SiteIcon name="arrow-right" :size="18" /></NuxtLink><div class="account-intro-note"><SiteIcon name="book" :size="32" /><strong>创作、阅读、学习</strong><p>你的故事，由你决定下一页。</p></div></section><section class="account-panel"><nav class="account-modes" aria-label="账号操作"><button :aria-pressed="mode === 'login'" :disabled="busy" @click="switchMode('login')">登录</button><button :aria-pressed="mode === 'register'" :disabled="busy" @click="switchMode('register')">创建账号</button></nav><h2>{{ mode === 'login' ? '欢迎回来' : mode === 'register' ? '创建星页账号' : '找回密码' }}</h2><p class="account-lead">{{ mode === 'reset' ? '验证注册手机号后设置新密码。重置成功将退出旧登录设备。' : mode === 'register' ? '填写基本信息，开始保存自己的阅读与创作。' : '使用手机号登录，继续上一次的阅读和创作。' }}</p><div v-if="mode === 'login'" class="account-login-tabs"><button :aria-pressed="loginType === 'password'" :disabled="busy" @click="loginType = 'password'; errorMessage = ''">密码登录</button><button :aria-pressed="loginType === 'sms'" :disabled="busy" @click="loginType = 'sms'; errorMessage = ''">验证码登录</button></div><div v-if="auth.loadError.value" class="site-error" role="alert">{{ auth.loadError.value }}<button :disabled="auth.loading.value" @click="auth.load()">重新读取登录状态</button></div><p v-if="blocked" class="site-error" role="alert">{{ mode === 'register' ? '上次注册结果尚未确认，请先尝试登录。' : '上次重置结果尚未确认，请先尝试用新密码登录。' }}</p><form :aria-busy="busy" @submit.prevent="submit(mode)"><fieldset :disabled="busy || blocked"><label v-if="mode === 'register'">你的称呼（选填）<input v-model="nickname" maxlength="24" autocomplete="nickname" placeholder="最多 24 个字符" /></label><label>手机号<input v-model="account" type="tel" inputmode="numeric" maxlength="11" autocomplete="tel" placeholder="请输入 11 位手机号" /></label><label v-if="mode === 'reset' || mode === 'login' && loginType === 'sms'">短信验证码<div class="account-code-row"><input v-model="smsCode" inputmode="numeric" maxlength="6" autocomplete="one-time-code" placeholder="6 位数字" /><button type="button" :disabled="sending || countdown > 0 || !validPhone" @click="sendCode">{{ sending ? '发送中…' : countdown > 0 ? `${countdown} 秒后重发` : '发送验证码' }}</button></div></label><label v-if="mode !== 'login' || loginType === 'password'">{{ mode === 'reset' ? '新密码' : mode === 'register' ? '设置密码' : '密码' }}<div class="account-password-row"><input v-model="password" :type="showPassword ? 'text' : 'password'" :autocomplete="mode === 'login' ? 'current-password' : 'new-password'" placeholder="至少 8 个字符" /><button type="button" :aria-label="showPassword ? '隐藏密码' : '显示密码'" :aria-pressed="showPassword" @click="showPassword = !showPassword"><SiteIcon name="eye" :size="20" /></button></div></label><template v-if="mode === 'register'"><label>邀请码（选填）<input v-model="inviteCode" maxlength="40" placeholder="朋友提供的邀请码" /></label><label>渠道码（选填）<input v-model="channelCode" maxlength="40" /></label></template><label v-if="mode !== 'reset'" class="account-agreement"><input v-model="agree" type="checkbox" /><span>我已阅读并同意<NuxtLink to="/terms" target="_blank">用户协议与创作规范</NuxtLink>及<NuxtLink to="/privacy" target="_blank">隐私政策</NuxtLink>。</span></label></fieldset><p v-if="errorMessage" class="site-error" role="alert">{{ errorMessage }}</p><p v-if="message" class="account-message" role="status">{{ message }}</p><button class="account-submit" :disabled="busy || blocked" type="submit">{{ loading ? '提交中…' : mode === 'login' ? '登录星页' : mode === 'register' ? '创建账号' : '确认重置密码' }}</button></form><button v-if="mode === 'login'" class="account-switch" :disabled="busy" @click="switchMode('reset')">忘记密码？</button><button v-else-if="mode === 'reset' || blocked" class="account-switch" :disabled="busy" @click="switchMode('login')">返回登录</button></section></div></template>
