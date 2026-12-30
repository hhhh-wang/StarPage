<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, shallowRef, watch } from 'vue';
import { ApiError, createRequestKey, formatApiError } from '@starpage/api-client';
import { codeLifetimeSeconds, createSmsRecovery, resendIntervalMs, type SmsRecoveryEntry } from '../../../../packages/api-client/src/identity';
import SiteIcon from '~/components/SiteIcon.vue';
import { useSiteApi, useSiteAuth } from '~/composables/useSiteApi';
import { loginRedirect } from '~/utils/public-navigation';
import { queryText } from '~/utils/editorial';

type Mode = 'login' | 'register' | 'reset';
type LoginType = 'password' | 'sms';
type SmsResult = { expiresIn: number; message: string; devCode?: string };

const route = useRoute();
const router = useRouter();
const api = useSiteApi();
const auth = useSiteAuth();
const routeMode = computed<Mode>(() => {
  const value = queryText(route.query, 'mode');
  return value === 'register' || value === 'reset' ? value : 'login';
});
const mode = ref<Mode>(routeMode.value);
const loginType = ref<LoginType>('password');
const account = ref('');
const password = ref('');
const nickname = ref('');
const inviteCode = ref(queryText(route.query, 'invite', 40));
const channelCode = ref(queryText(route.query, 'channel', 40));
const smsCode = ref('');
const agree = ref(false);
const showPassword = ref(false);
const loading = ref(false);
const sending = ref(false);
const errorMessage = ref('');
const message = ref('');
const invalidField = ref('');
const form = ref<HTMLFormElement | null>(null);
const heading = ref<HTMLHeadingElement | null>(null);
const codeInput = ref<HTMLInputElement | null>(null);
const registerUnconfirmed = ref(false);
const resetUnconfirmed = ref(false);
const changingMode = ref(false);
const smsPurpose = computed(() => mode.value === 'reset' ? 'reset' : 'login');
const smsTarget = computed(() => `${smsPurpose.value}:${account.value.trim()}`);
const recovery = { login: createSmsRecovery('site', 'login'), reset: createSmsRecovery('site', 'reset') };
const selected = shallowRef<SmsRecoveryEntry>();
const countdown = ref(0);
const retryPending = ref(false);
const busy = computed(() => auth.loading.value || loading.value || sending.value || changingMode.value);
const validPhone = computed(() => /^1[0-9]{10}$/.test(account.value.trim()));
const restoring = computed(() => validPhone.value && !selected.value);
const blocked = computed(() => mode.value === 'register' ? registerUnconfirmed.value :
  mode.value === 'reset' && resetUnconfirmed.value);
const needsCode = computed(() => mode.value === 'reset' || (mode.value === 'login' && loginType.value === 'sms'));
const needsPassword = computed(() => mode.value !== 'login' || loginType.value === 'password');
let timer: number | undefined;
let expiresAt = 0;
let filledCode = '';
let disposed = false;

function smsUnconfirmed(error: unknown) {
  // 写请求的 503/1505 可能被客户端统一映射为 1504，保留短信通道不可用提示。
  return error instanceof ApiError && error.commitUnconfirmed &&
    !(error.status === 503 && /短信.*(?:未配置|不可用|未启用|未接入)/.test(error.message));
}

function clearCode() {
  smsCode.value = '';
  filledCode = '';
  message.value = '';
  expiresAt = 0;
}

function updateTime() {
  const now = Date.now();
  const record = selected.value;
  record?.expire(now);
  const current = record?.attempt;
  resetUnconfirmed.value = !!record?.resetUntil;
  retryPending.value = !!current?.retryKey;
  countdown.value = current && !current.retryKey ? Math.ceil((current.until - now) / 1000) : 0;
  if (expiresAt && expiresAt <= now) {
    if (smsCode.value === filledCode) smsCode.value = '';
    filledCode = '';
    message.value = '';
    expiresAt = 0;
  }
  const ticking = current || expiresAt || resetUnconfirmed.value;
  if (ticking && !disposed && timer === undefined) timer = window.setInterval(updateTime, 1000);
  if (!ticking && timer !== undefined) {
    window.clearInterval(timer);
    timer = undefined;
  }
}

function clearError() {
  invalidField.value = '';
  errorMessage.value = '';
}

function fieldFeedback(field: string) {
  return invalidField.value === field ? { 'aria-invalid': true, 'aria-describedby': 'account-error' } : {};
}

function changeMode(next: Mode) {
  if (next === 'login' && mode.value === 'reset' && blocked.value) loginType.value = 'password';
  mode.value = next;
  clearCode();
  updateTime();
  password.value = '';
  showPassword.value = false;
  clearError();
}

async function switchMode(next: Mode) {
  if (busy.value || mode.value === next) return;
  // 由路由确认后统一切换，避免快速发码的回执被旧路由清空。
  changingMode.value = true;
  try {
    await router.replace({ query: { ...route.query, mode: next === 'login' ? undefined : next } });
  } finally {
    changingMode.value = false;
  }
}

function switchLoginType(next: LoginType) {
  if (busy.value || loginType.value === next) return;
  loginType.value = next;
  clearCode();
  showPassword.value = false;
  clearError();
}

function validation(kind: Mode) {
  if (!validPhone.value) return { field: 'phone', message: '请输入有效的 11 位手机号。' };
  if (needsCode.value && !/^[0-9]{6}$/.test(smsCode.value.trim())) return { field: 'code', message: '请输入 6 位数字验证码。' };
  if (needsPassword.value && [...password.value].length < 8) return { field: 'password', message: '密码至少需要 8 个字符。' };
  if (kind === 'register' && [...nickname.value.trim()].length > 24) return { field: 'nickname', message: '昵称最多 24 个字符。' };
  if (kind !== 'reset' && !agree.value) return { field: 'agree', message: '请先阅读并同意用户协议和隐私政策。' };
}

async function submit(kind: Mode) {
  if (busy.value || kind !== mode.value || blocked.value || (kind === 'reset' && restoring.value)) return;
  clearError();
  message.value = '';
  const issue = validation(kind);
  if (issue) {
    invalidField.value = issue.field;
    errorMessage.value = issue.message;
    await nextTick();
    form.value?.querySelector<HTMLInputElement>('input[aria-invalid="true"]')?.focus();
    return;
  }
  loading.value = true;
  const phone = account.value.trim(), secret = password.value, code = smsCode.value.trim();
  const record = selected.value;
  try {
    if (kind === 'reset') {
      const key = createRequestKey();
      record?.setResetPending(true);
      const result = await api.post<{ reset: boolean }>('/api/v1/auth/password/reset', { phone, code, newPassword: secret }, {
        headers: { 'Idempotency-Key': key },
      });
      if (result?.reset !== true) throw new ApiError('密码更新结果暂未确认', 200, 1504);
      record?.setResetPending(false);
      if (auth.user.value?.phone === phone) await auth.logout();
      if (disposed) return;
      changeMode('login');
      loginType.value = 'password';
      message.value = '密码已重置，旧设备已退出，请使用新密码登录。';
      await router.replace({ query: { ...route.query, mode: undefined } });
    } else {
      if (kind === 'register') {
        await auth.register({
          phone, password: secret, nickname: nickname.value.trim(),
          inviteCode: inviteCode.value.trim() || undefined,
          channelCode: channelCode.value.trim() || undefined,
          agreeTerms: true, agreePrivacy: true,
        });
      } else if (loginType.value === 'password') {
        await auth.login(phone, secret);
        await recovery.reset.resolveReset(phone);
      } else {
        await auth.loginWithSMS(phone, code);
        clearCode();
      }
      if (!disposed) {
        password.value = '';
        await router.replace(loginRedirect(route.query.redirect));
      }
    }
  } catch (failure) {
    if (disposed) return;
    if (needsCode.value && failure instanceof ApiError && [401, 409, 429].includes(failure.status)) clearCode();
    if (kind === 'register' && (!(failure instanceof ApiError) || failure.commitUnconfirmed || failure.status >= 500)) {
      registerUnconfirmed.value = true;
      showPassword.value = false;
      errorMessage.value = '账号创建结果暂未确认，请先尝试登录，避免重复注册。';
    } else if (kind === 'reset' && (smsUnconfirmed(failure) || (failure instanceof ApiError && failure.status === 409))) {
      clearCode();
      password.value = '';
      showPassword.value = false;
    } else if (kind === 'login' && loginType.value === 'sms' && smsUnconfirmed(failure)) {
      clearCode();
      errorMessage.value = '登录结果暂未确认，请使用密码登录或重新获取验证码。';
    } else if (kind === 'login' && failure instanceof ApiError && failure.status === 401 && loginType.value === 'sms') {
      errorMessage.value = '请核对手机号和最新验证码，验证码可能已过期。';
    } else if (kind === 'login' && failure instanceof ApiError && failure.status === 401 && await recovery.reset.resolveReset(phone)) {
      errorMessage.value = '新密码登录未成功，请核对密码或重新获取验证码找回密码。';
    } else {
      if (kind === 'reset') record?.setResetPending(false);
      errorMessage.value = formatApiError(failure);
    }
  } finally {
    loading.value = false;
    if (!disposed) updateTime();
  }
}

function submitLogin() { return submit('login'); }
function submitRegister() { return submit('register'); }
function submitReset() { return submit('reset'); }

async function sendCode() {
  if (disposed || !needsCode.value || busy.value) return;
  updateTime();
  if (blocked.value || countdown.value) return;
  if (!validPhone.value) { errorMessage.value = '请先填写有效的 11 位手机号。'; return; }
  const record = selected.value;
  if (!record) return;
  const phone = account.value.trim();
  const purpose = smsPurpose.value;
  const target = smsTarget.value;
  const previous = record.attempt;
  const freshUntil = Date.now() + resendIntervalMs;
  const until = previous?.until ?? freshUntil;
  let key = previous?.retryKey;
  sending.value = true;
  clearError();
  message.value = '';
  try {
    key ??= createRequestKey();
    record.setAttempt({ until, retryKey: key });
    const result = await api.post<SmsResult>('/api/v1/auth/sms/send', { phone, purpose }, {
      headers: { 'Idempotency-Key': key },
    });
    if (disposed || target !== smsTarget.value || !needsCode.value) return;
    if (!Number.isInteger(result?.expiresIn) || result.expiresIn <= 0 || result.expiresIn > codeLifetimeSeconds ||
      typeof result.message !== 'string' || !result.message.trim()) {
      throw new ApiError('发送结果暂未确认', 200, 1504);
    }
    // 首次请求可能未送达。重试收到完整有效期时，从本次实际发码重新计时。
    record.setAttempt({ until: result.expiresIn === codeLifetimeSeconds ? freshUntil : until });
    expiresAt = Date.now() + result.expiresIn * 1000;
    const duration = result.expiresIn % 60 === 0 ? `${result.expiresIn / 60} 分钟` : `${result.expiresIn} 秒`;
    filledCode = import.meta.dev && typeof result.devCode === 'string' && /^[0-9]{6}$/.test(result.devCode)
      ? result.devCode : '';
    smsCode.value = filledCode;
    message.value = `${result.message}，${duration}内有效。${filledCode ? '开发验证码已填入。' : ''}`;
  } catch (failure) {
    if (disposed || target !== smsTarget.value || !needsCode.value) return;
    if (key && smsUnconfirmed(failure)) {
      // 用户在重发间隔内重试时沿用原键，避免重复下发短信。
      clearCode();
    } else {
      record.setAttempt(failure instanceof ApiError && failure.status === 429 ? { until } : undefined);
      errorMessage.value = formatApiError(failure);
    }
  } finally {
    sending.value = false;
    if (!disposed) updateTime();
  }
  await nextTick();
  if (message.value) codeInput.value?.focus();
}

watch(smsTarget, (target) => {
  clearCode();
  clearError();
  if (mode.value === 'reset') {
    password.value = '';
    showPassword.value = false;
  }
  selected.value = undefined;
  updateTime();
  if (!validPhone.value) return;
  const record = recovery[smsPurpose.value].select(account.value.trim());
  function restore() {
    if (disposed || target !== smsTarget.value) return;
    selected.value = record;
    updateTime();
  }
  if (record.ready) void record.ready.then(restore);
  else restore();
}, { flush: 'sync' });
watch([routeMode, busy], ([next, pending]) => {
  if (!pending && mode.value !== next) changeMode(next);
});
watch(mode, () => heading.value?.focus(), { flush: 'post' });
onMounted(async () => {
  const user = await auth.load();
  if (!disposed && user && mode.value !== 'reset' && !busy.value) await router.replace(loginRedirect(route.query.redirect));
});
onBeforeUnmount(() => {
  disposed = true;
  if (timer !== undefined) window.clearInterval(timer);
});
useSeoMeta({ title: '登录与注册 · 星页', description: '登录星页账号，继续阅读、收藏与创作。支持密码登录、验证码登录和密码恢复。' });
</script>

<template>
  <div class="account-public">
    <div class="account-art" aria-hidden="true"></div>
    <h1 class="account-caption">故事与灵感，<em>从这里继续</em></h1>

    <section class="account-panel" aria-labelledby="account-heading">
      <header>
        <div class="account-heading-row">
          <h2 id="account-heading" ref="heading" tabindex="-1">
            {{ mode === 'login' ? '欢迎回来' : mode === 'register' ? '创建星页账号' : '找回密码' }}
          </h2>
          <nav class="account-modes" aria-label="账号操作">
            <button v-if="mode === 'register'" type="button" :disabled="busy" @click="switchMode('login')">
              <SiteIcon name="arrow-left" :size="17" />登录
            </button>
            <button v-else type="button" :disabled="busy" @click="switchMode('register')">
              创建账号<SiteIcon name="arrow-right" :size="17" />
            </button>
          </nav>
        </div>
        <p v-if="mode === 'reset'" class="account-lead">验证注册手机号后设置新密码。重置成功后，旧设备将退出登录。</p>
        <p v-else-if="mode === 'register'" class="account-lead">用手机号注册，保存你的收藏和创作。</p>
        <p v-else class="account-lead">使用手机号登录，继续上一次的阅读和创作。</p>
      </header>

      <div v-if="mode === 'login'" class="account-login-tabs" role="group" aria-label="登录方式">
        <button type="button" :aria-pressed="loginType === 'password'" :disabled="busy" @click="switchLoginType('password')">
          密码登录
        </button>
        <button type="button" :aria-pressed="loginType === 'sms'" :disabled="busy" @click="switchLoginType('sms')">
          验证码登录
        </button>
      </div>

      <div v-if="auth.loadError.value" class="site-error" role="alert">
        {{ auth.loadError.value }}
        <button type="button" :disabled="auth.loading.value || busy" @click="auth.load()">重新读取登录状态</button>
      </div>
      <p v-if="blocked && !loading" class="site-error" role="alert">
        {{ errorMessage || (mode === 'register' ? '上次注册结果尚未确认，请先尝试登录。' : '上次重置结果暂未确认，请先尝试用新密码登录，避免重复重置。') }}
      </p>

      <form ref="form" :aria-busy="busy" @submit.prevent="submit(mode)" @input="clearError">
        <fieldset :disabled="busy || (mode === 'register' && blocked)">
          <div class="account-field">
            <label for="account-phone">手机号</label>
            <input
              id="account-phone" v-model="account" v-bind="fieldFeedback('phone')"
              type="tel" inputmode="numeric" maxlength="11" autocomplete="tel" aria-required="true"
              placeholder="请输入 11 位手机号"
            />
          </div>

          <div v-if="needsCode" class="account-field">
            <div class="account-label-row">
              <label for="account-code">短信验证码</label>
              <button v-if="mode === 'login'" type="button" class="account-switch" @click="switchMode('reset')">忘记密码？</button>
            </div>
            <div class="account-code-row">
              <input
                id="account-code" ref="codeInput" v-model="smsCode" v-bind="fieldFeedback('code')" :disabled="blocked"
                inputmode="numeric" maxlength="6" autocomplete="one-time-code" aria-required="true" placeholder="6 位数字" @input="message = ''"
              />
              <button type="button" :disabled="blocked || restoring || sending || countdown > 0 || !validPhone" @click="sendCode">
                {{ sending ? '发送中…' : countdown > 0 ? `${countdown} 秒后重发` : retryPending ? '重试发送' : '发送验证码' }}
              </button>
            </div>
          </div>

          <div v-if="needsPassword" class="account-field">
            <div class="account-label-row">
              <label for="account-password">{{ mode === 'reset' ? '新密码' : mode === 'register' ? '设置密码' : '密码' }}</label>
              <button v-if="mode === 'login'" type="button" class="account-switch" @click="switchMode('reset')">忘记密码？</button>
            </div>
            <div class="account-password-row">
              <input
                id="account-password" v-model="password" v-bind="fieldFeedback('password')" :disabled="blocked"
                :type="showPassword ? 'text' : 'password'" :autocomplete="mode === 'login' ? 'current-password' : 'new-password'"
                aria-required="true" placeholder="至少 8 个字符"
              />
              <button
                type="button" :disabled="blocked" :aria-label="showPassword ? '隐藏密码' : '显示密码'"
                :aria-pressed="showPassword" aria-controls="account-password" @click="showPassword = !showPassword"
              >
                <SiteIcon name="eye" :size="20" />
              </button>
            </div>
          </div>

          <template v-if="mode === 'register'">
            <div class="account-field">
              <label for="account-nickname">你的称呼<span>（选填）</span></label>
              <input
                id="account-nickname" v-model="nickname" v-bind="fieldFeedback('nickname')"
                maxlength="24" autocomplete="nickname" placeholder="最多 24 个字符"
              />
            </div>
            <div class="account-codes">
              <div class="account-field">
                <label for="account-invite">邀请码<span>（选填）</span></label>
                <input id="account-invite" v-model="inviteCode" maxlength="40" placeholder="朋友提供的邀请码" />
              </div>
              <div class="account-field">
                <label for="account-channel">渠道码<span>（选填）</span></label>
                <input id="account-channel" v-model="channelCode" maxlength="40" placeholder="输入渠道码" />
              </div>
            </div>
          </template>

          <label v-if="mode !== 'reset'" class="account-agreement">
            <input v-model="agree" v-bind="fieldFeedback('agree')" type="checkbox" aria-required="true" />
            <span>我已阅读并同意<NuxtLink to="/terms" target="_blank">用户协议与创作规范</NuxtLink>及<NuxtLink to="/privacy" target="_blank">隐私政策</NuxtLink>。</span>
          </label>
        </fieldset>

        <p v-if="errorMessage && !blocked" id="account-error" class="site-error" role="alert">{{ errorMessage }}</p>
        <p v-else-if="needsCode && retryPending && !busy && !blocked && !smsCode" class="site-error" role="alert">
          发送结果暂未确认，请先查看短信，未收到可重试本次发送。
        </p>
        <p v-if="message" class="account-message" role="status">
          <SiteIcon name="check" :size="18" />{{ message }}
        </p>
        <button class="account-submit" :disabled="busy || blocked || (mode === 'reset' && restoring)" type="submit">
          {{ loading ? '提交中…' : mode === 'login' ? '登录星页' : mode === 'register' ? '创建账号' : '确认重置密码' }}
          <SiteIcon v-if="!loading" name="arrow-right" :size="20" />
        </button>
      </form>

      <button v-if="mode === 'reset' || blocked" type="button" class="account-switch" :disabled="busy" @click="switchMode('login')">
        <SiteIcon name="arrow-left" :size="17" />返回登录
      </button>
    </section>

    <NuxtLink class="account-browse" to="/square">
      <SiteIcon name="book" :size="18" />先去广场读一读<SiteIcon name="arrow-right" :size="17" />
    </NuxtLink>
  </div>
</template>

<style scoped>
.account-modes, .account-login-tabs { display: flex; flex-wrap: wrap; gap: 8px; }
.account-public button {
  min-height: 44px;
  padding: 10px 16px;
  border: 1px solid var(--public-line-strong);
  border-radius: 8px;
  background: #fff;
  font-size: 14px;
  cursor: pointer;
}
.account-public button[aria-pressed="true"] { color: var(--public-violet); background: var(--public-violet-soft); border-color: #cbb9ed; }
.account-public fieldset { padding: 0; border: 0; }
.account-public label { display: grid; gap: 9px; font-size: 14px; }
.account-public input:not([type=checkbox]) {
  width: 100%;
  min-width: 0;
  min-height: 48px;
  border: 1px solid var(--public-line-strong);
  border-radius: 8px;
  padding: 10px 12px;
  background: #fff;
  font-size: 16px;
}
.account-code-row, .account-password-row { display: flex; gap: 8px; }
.account-code-row input, .account-password-row input { flex: 1; }
.account-code-row button { flex-shrink: 0; }
.account-password-row button { padding: 8px; }
.account-panel .account-agreement { display: flex; align-items: flex-start; font-size: 13px; line-height: 1.9; color: var(--public-muted); }
.account-agreement input { width: 18px; height: 18px; margin: 4px 0 0; flex-shrink: 0; accent-color: var(--public-violet); }
.account-agreement a { color: var(--public-violet); text-decoration: underline; }
.account-panel .account-submit { width: 100%; border-color: var(--public-violet); margin-top: 24px; }
.account-switch { margin-top: 20px; }
.account-public button:disabled { opacity: .5; cursor: not-allowed; }

@media (max-width: 760px) {
  .account-public { margin-top: 24px; }
}

@media (max-width: 440px) {
  .account-code-row { flex-wrap: wrap; }
  .account-code-row input { flex-basis: 100%; }
}

.account-public {
  --caption-inset: clamp(20px, 3vw, 36px);
  display: grid;
  grid-template-columns: 42% minmax(0, 1fr);
  grid-template-rows: 1fr auto auto;
  grid-template-areas: "art panel" "caption panel" "browse panel";
  gap: 0;
  width: min(956px, calc(100% - 2 * var(--public-gutter)));
  margin: clamp(32px, 5vw, 64px) auto;
  overflow: clip;
  border: 1px solid var(--public-line);
  border-radius: 20px;
  background: var(--public-ink);
  box-shadow: var(--sp-shadow);
  overflow-wrap: anywhere;
}

.account-art {
  grid-area: art;
  background: var(--public-ink-soft) url("@starpage/ui/art/moonlight.webp") 61% 30% / cover no-repeat;
}

.account-caption {
  grid-area: caption;
  align-self: end;
  margin: 20px var(--caption-inset) 0;
  color: var(--public-cream);
  font-size: clamp(20px, 2vw, 25px);
  line-height: 1.45;
}

.account-caption em {
  display: inline-block;
  color: var(--sp-sun);
  font-style: normal;
}

.account-browse {
  grid-area: browse;
  place-self: start;
  display: inline-flex;
  align-items: center;
  gap: 8px;
  min-height: 44px;
  margin: 0 var(--caption-inset) 12px;
  color: var(--public-cream);
  font-size: 14px;
}

.account-browse:hover { color: var(--sp-sun); }
.account-browse:focus-visible { outline-color: var(--sp-sun); }

.account-panel {
  grid-area: panel;
  display: flex;
  flex-direction: column;
  justify-content: center;
  gap: 22px;
  min-width: 0;
  min-height: clamp(560px, 65vw, 656px);
  padding: 40px clamp(28px, 5vw, 68px);
  border: 0;
  border-radius: 0;
  background: var(--public-surface);
}

.account-heading-row,
.account-label-row {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  column-gap: 12px;
}

.account-panel h2 {
  margin: 0;
  font-size: clamp(24px, 2.4vw, 32px);
  line-height: 1.4;
}

.account-lead {
  margin: 6px 0 0;
  color: var(--public-muted);
  font-size: 14px;
  line-height: 1.7;
}

.account-modes button,
.account-public .account-switch,
.account-panel .account-submit {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 6px;
  min-height: 44px;
  margin: 0;
  padding: 0;
  border: 0;
  border-radius: var(--sp-field-radius);
  color: var(--public-violet);
  background: transparent;
  font-weight: 600;
}

.account-modes button:hover,
.account-switch:hover,
.account-agreement a:hover {
  color: var(--sp-accent-active);
  text-decoration: underline;
  text-underline-offset: 4px;
}

.account-label-row .account-switch {
  min-height: 40px;
  margin: -10px 0 -7px;
  font-size: 13px;
  font-weight: 400;
}

.account-panel > .account-switch { align-self: center; margin-top: -12px; }
.account-login-tabs,
.account-codes {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 14px;
}

.account-login-tabs {
  gap: 4px;
  margin: 0;
  padding: 4px;
  border-radius: 12px;
  background: var(--sp-canvas);
}

.account-login-tabs button {
  padding: 8px;
  border: 1px solid transparent;
  border-radius: 9px;
  color: var(--public-muted);
  background: transparent;
  font-size: 15px;
}

.account-login-tabs button:hover { color: var(--public-violet); }
.account-login-tabs button[aria-pressed="true"] {
  border-color: var(--sp-line);
  background: var(--public-surface);
  color: var(--public-violet);
  box-shadow: 0 2px 4px rgb(23 38 69 / 6%);
  font-weight: 600;
}

.account-panel form,
.account-public fieldset,
.account-field {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: 16px;
  min-width: 0;
  margin: 0;
}

.account-field { gap: 7px; }
.account-field label { display: block; font-weight: 600; }
.account-field label span { color: var(--public-muted); font-size: 13px; font-weight: 400; }

.account-field input:not([type="checkbox"]) {
  border-radius: var(--sp-field-radius);
  color: var(--public-ink);
  line-height: 1.5;
}

.account-field input::placeholder { color: var(--public-muted); font-size: 14px; }
.account-field input:focus-visible {
  outline: 2px solid var(--public-violet);
  outline-offset: 2px;
}

.account-public input[aria-invalid="true"] {
  border-color: var(--public-coral);
  outline-color: var(--public-coral);
  box-shadow: 0 0 0 3px var(--public-coral-soft);
}

.account-password-row { position: relative; }
.account-field .account-password-row input { padding-right: 50px; }
.account-password-row button {
  position: absolute;
  inset: 2px 2px 2px auto;
  display: grid;
  place-items: center;
  min-width: 44px;
  border: 0;
  border-radius: 9px;
  color: var(--public-muted);
  background: transparent;
}

.account-password-row button:hover,
.account-password-row button[aria-pressed="true"] {
  color: var(--public-violet);
  background: var(--public-violet-soft);
}

.account-code-row {
  display: grid;
  grid-template-columns: minmax(0, 1fr) auto;
  gap: 10px;
}

.account-code-row button {
  min-width: 110px;
  padding: 8px 12px;
  border-color: transparent;
  border-radius: var(--sp-field-radius);
  color: var(--sp-accent-active);
  background: var(--public-violet-soft);
}

.account-code-row button:not(:disabled):hover { border-color: var(--public-violet); }
.account-code-row button:disabled { color: var(--public-muted); background: var(--sp-canvas); opacity: 1; }
.account-panel .account-agreement { gap: 8px; cursor: pointer; }
.account-agreement a { text-underline-offset: 3px; }
.account-panel .account-submit {
  gap: 10px;
  min-height: 50px;
  background: var(--public-violet);
  color: var(--public-surface);
  font-size: 16px;
}

.account-panel .account-submit:not(:disabled):hover { background: var(--sp-accent-active); }
.account-panel .site-error,
.account-message {
  margin: 0;
  padding: 10px 14px;
  border-radius: var(--sp-field-radius);
  font-size: 14px;
  line-height: 1.65;
}

.account-message {
  display: flex;
  align-items: flex-start;
  gap: 8px;
  background: var(--public-forest-soft);
  color: var(--public-forest);
}

.account-message svg { flex: none; margin-top: 2px; }

@media (max-width: 940px) {
  .account-public { width: calc(100% - 48px); grid-template-columns: 39% minmax(0, 1fr); }
  .account-panel { padding: 32px 28px; }
}

@media (max-width: 760px) {
  .account-public {
    --caption-inset: clamp(14px, 4vw, 20px);
    grid-template-columns: clamp(94px, 29vw, 128px) minmax(0, 1fr);
    grid-template-rows: auto minmax(72px, auto) minmax(72px, auto);
    grid-template-areas: "panel panel" "art caption" "art browse";
    width: min(504px, calc(100% - 32px));
    margin: 20px auto 36px;
    border-radius: var(--sp-panel-radius);
  }

  .account-art { background-image: url("@starpage/ui/art/moonlight.small.webp"); }
  .account-panel { min-height: 0; padding: 24px clamp(16px, 5vw, 28px); gap: 18px; }
  .account-caption { font-size: 18px; margin-top: 12px; }
  .account-browse { gap: 6px; font-size: 13px; }
  .account-codes { gap: 10px; }
}

@media (max-width: 370px) {
  .account-codes { grid-template-columns: minmax(0, 1fr); }
  .account-panel h2 { font-size: 22px; }
  .account-code-row button { min-width: 96px; padding-inline: 6px; }
}
</style>
