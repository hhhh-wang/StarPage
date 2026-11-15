<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import { ApiError, formatApiError } from '@starpage/api-client';
import AdminIcon from '../components/AdminIcon.vue';
import AdminMfaEnrollment from '../components/AdminMfaEnrollment.vue';
import { useAdminSession } from '../stores/session';
import { adminRedirect } from '../lib/navigation';
import type { AdminMFASetup } from '../types';
const route = useRoute(), router = useRouter(), session = useAdminSession();
const username = ref(''), password = ref(''), twoFactorCode = ref('');
const loading = ref(false), showPassword = ref(false), errorMessage = ref('');
const setup = ref<AdminMFASetup | null>(null), enrollmentBusy = ref(false), notice = ref('');
const message = computed(() => notice.value || (route.query.notice === 'mfa-enabled' ? '动态验证器已绑定。等待验证码更新后，使用新的动态验证码登录。' : route.query.notice === 'mfa-disabled' ? '动态验证器已关闭，请重新登录。' : route.query.notice === 'mfa-uncertain' ? '上次绑定结果未确认，请重新登录核对当前验证方式。' : ''));
let disposed = false, version = 0, loginAccepted = false;
function cancelEnrollment(message?: string) { setup.value = null; enrollmentBusy.value = false; password.value = ''; twoFactorCode.value = ''; errorMessage.value = message || '已退出绑定，请重新登录。'; }
function enrollmentCompleted() { setup.value = null; enrollmentBusy.value = false; password.value = ''; twoFactorCode.value = ''; errorMessage.value = ''; notice.value = '动态验证器已绑定。等待验证码更新后，使用新的动态验证码登录。'; session.clear(); }
async function login() {
  if (loading.value || setup.value) return;
  if (!username.value.trim() || !password.value || twoFactorCode.value && !/^[0-9]{6}$/.test(twoFactorCode.value)) { errorMessage.value = '请填写账号、密码；已启用双重验证的账号还需输入 6 位验证码。'; return; }
  const current = ++version;
  loading.value = true; errorMessage.value = '';
  try {
    const nextSetup = await session.login(username.value.trim(), password.value, twoFactorCode.value.trim());
    if (disposed || current !== version) return;
    password.value = ''; twoFactorCode.value = ''; showPassword.value = false;
    if (nextSetup) { setup.value = nextSetup; notice.value = ''; return; }
    loginAccepted = true;
    await router.replace(adminRedirect(route.query.redirect, permission => session.can(permission)));
  } catch (failure) { if (!disposed && current === version) errorMessage.value = failure instanceof ApiError && failure.commitUnconfirmed ? '登录结果暂未确认，请稍后重新登录。' : formatApiError(failure); }
  finally { if (current === version) loading.value = false; }
}
async function retrySession() { if (loading.value) return; if (await session.hydrate()) await router.replace(adminRedirect(route.query.redirect, permission => session.can(permission))); }
watch(username, () => { if (loading.value) { version++; session.clear(); loading.value = false; } if (setup.value) cancelEnrollment('账号已变化，请重新登录。'); }, { flush: 'sync' });
watch(() => session.generation, () => { if (!loading.value && setup.value) cancelEnrollment('登录状态已变化，请重新登录。'); });
onBeforeUnmount(() => { disposed = true; version++; setup.value = null; password.value = ''; twoFactorCode.value = ''; if (loading.value && !loginAccepted) session.clear(); });
</script>
<template>
  <main class="console-login">
    <section class="console-login-intro"><div class="console-login-brand"><span class="admin-mark large">星</span><strong>星页 · 平台后台</strong></div><p class="admin-eyebrow">PLATFORM OPERATIONS</p><h1>清楚地查看，<br />稳妥地处理。</h1><p>使用独立管理员账号处理用户、作品、审核、计费与内容运营。</p><div class="console-login-boundary"><AdminIcon name="shield" :size="28" /><strong>独立身份与角色权限</strong><span>登录后根据当前角色开放相应页面和操作。</span></div></section>
    <section class="console-login-panel">
      <div v-if="setup" class="console-login-enrollment"><p class="admin-mfa-login-note">此账号需要完成动态验证器绑定，再使用新的验证码登录。</p><AdminMfaEnrollment :setup="setup" @completed="enrollmentCompleted" @cancel="cancelEnrollment" @busy="enrollmentBusy = $event" /></div>
      <form v-else @submit.prevent="login" :aria-busy="loading">
        <p class="admin-eyebrow">ADMIN SIGN IN</p><h2>管理员登录</h2><p>输入分配给你的平台账号。已绑定的账号使用验证器中的动态验证码。</p>
        <p v-if="message" class="console-message admin-mfa-login-note" role="status">{{ message }}</p>
        <div v-if="session.loadError" class="console-error" role="alert">登录状态读取失败：{{ session.loadError }}<button type="button" :disabled="session.loading" @click="retrySession">重新读取会话</button></div>
        <fieldset class="console-fields" :disabled="loading"><label class="admin-field"><span>管理员账号</span><input v-model="username" autocomplete="username" maxlength="80" placeholder="请输入管理员账号" /></label><label class="admin-field"><span>密码</span><div class="console-password"><input v-model="password" :type="showPassword ? 'text' : 'password'" autocomplete="current-password" /><button type="button" :aria-label="showPassword ? '隐藏密码' : '显示密码'" :aria-pressed="showPassword" @click="showPassword = !showPassword"><AdminIcon name="eye" :size="20" /></button></div></label><label class="admin-field"><span>动态验证码 <small>已绑定验证器时必填</small></span><input v-model="twoFactorCode" inputmode="numeric" autocomplete="one-time-code" maxlength="6" placeholder="6 位数字" /></label></fieldset>
        <p v-if="errorMessage" class="console-error" role="alert">{{ errorMessage }}</p><button class="admin-primary console-login-submit" :disabled="loading" type="submit">{{ loading ? '验证中…' : '进入平台后台' }}</button><p class="console-login-note">仅限授权人员使用。管理操作按权限执行并保留相应审计记录。</p>
      </form>
    </section>
  </main>
</template>
<style scoped>
.console-login-enrollment { width: 100%; max-width: 460px; }
.admin-mfa-login-note { margin: 0 0 20px; padding: 14px 16px; border: 1px solid var(--a-line); border-radius: 10px; background: var(--a-paper); color: var(--a-muted); font-size: 14px; line-height: 1.8; }
</style>
