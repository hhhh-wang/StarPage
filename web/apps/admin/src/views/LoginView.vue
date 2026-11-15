<script setup lang="ts">
import { onBeforeUnmount, ref } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import { ApiError, formatApiError } from '@starpage/api-client';
import AdminIcon from '../components/AdminIcon.vue';
import { useAdminSession } from '../stores/session';
import { adminRedirect } from '../lib/navigation';
const route = useRoute(), router = useRouter(), session = useAdminSession();
const username = ref(''), password = ref(''), twoFactorCode = ref('');
const loading = ref(false), showPassword = ref(false), errorMessage = ref('');
let disposed = false;
async function login() {
  if (loading.value) return;
  if (!username.value.trim() || !password.value || twoFactorCode.value && !/^[0-9]{6}$/.test(twoFactorCode.value)) { errorMessage.value = '请填写账号、密码；已启用双重验证的账号还需输入 6 位验证码。'; return; }
  loading.value = true; errorMessage.value = '';
  try { await session.login(username.value.trim(), password.value, twoFactorCode.value.trim()); if (disposed) return; password.value = ''; twoFactorCode.value = ''; await router.replace(adminRedirect(route.query.redirect, permission => session.can(permission))); }
  catch (failure) { if (!disposed) errorMessage.value = failure instanceof ApiError && failure.commitUnconfirmed ? '登录结果暂未确认，请稍后重新登录。' : formatApiError(failure); }
  finally { loading.value = false; }
}
async function retrySession() { if (loading.value) return; if (await session.hydrate()) await router.replace(adminRedirect(route.query.redirect, permission => session.can(permission))); }
onBeforeUnmount(() => { disposed = true; });
</script>
<template><main class="console-login"><section class="console-login-intro"><div class="console-login-brand"><span class="admin-mark large">星</span><strong>星页 · 平台后台</strong></div><p class="admin-eyebrow">PLATFORM OPERATIONS</p><h1>清楚地查看，<br />稳妥地处理。</h1><p>使用独立管理员账号处理用户、作品、审核、计费与内容运营。</p><div class="console-login-boundary"><AdminIcon name="shield" :size="28" /><strong>独立身份与角色权限</strong><span>登录后根据当前角色开放相应页面和操作。</span></div></section><section class="console-login-panel"><form @submit.prevent="login" :aria-busy="loading"><p class="admin-eyebrow">ADMIN SIGN IN</p><h2>管理员登录</h2><p>输入分配给你的平台账号。验证码由账号当前配置的验证方式提供。</p><div v-if="session.loadError" class="console-error" role="alert">登录状态读取失败：{{ session.loadError }}<button type="button" :disabled="session.loading" @click="retrySession">重新读取会话</button></div><fieldset class="console-fields" :disabled="loading"><label class="admin-field"><span>管理员账号</span><input v-model="username" autocomplete="username" maxlength="80" placeholder="请输入管理员账号" /></label><label class="admin-field"><span>密码</span><div class="console-password"><input v-model="password" :type="showPassword ? 'text' : 'password'" autocomplete="current-password" /><button type="button" :aria-label="showPassword ? '隐藏密码' : '显示密码'" :aria-pressed="showPassword" @click="showPassword = !showPassword"><AdminIcon name="eye" :size="20" /></button></div></label><label class="admin-field"><span>验证码 <small>已启用双重验证时必填</small></span><input v-model="twoFactorCode" inputmode="numeric" autocomplete="one-time-code" maxlength="6" placeholder="6 位数字" /></label></fieldset><p v-if="errorMessage" class="console-error" role="alert">{{ errorMessage }}</p><button class="admin-primary console-login-submit" :disabled="loading" type="submit">{{ loading ? '验证中…' : '进入平台后台' }}</button><p class="console-login-note">仅限授权人员使用。管理操作按权限执行并保留相应审计记录。</p></form></section></main></template>
