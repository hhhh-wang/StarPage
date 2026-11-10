<script setup lang="ts">
import { ref } from "vue";
import { useRoute, useRouter } from "vue-router";
import { formatApiError } from "@starpage/api-client";

import AdminIcon from "../components/AdminIcon.vue";
import { useAdminSession } from "../stores/session";

const route = useRoute();
const router = useRouter();
const session = useAdminSession();
const username = ref("admin");
const password = ref("StarPage@2026");
const twoFactorCode = ref("246810");
const loading = ref(false);
const errorMessage = ref("");
const showPassword = ref(false);

async function login() {
  if (loading.value) return;
  loading.value = true;
  errorMessage.value = "";
  try {
    await session.login(username.value.trim(), password.value, twoFactorCode.value.trim());
    const redirect = typeof route.query.redirect === "string" ? route.query.redirect : "/";
    await router.replace(redirect);
  } catch (error) {
    errorMessage.value = formatApiError(error);
  } finally {
    loading.value = false;
  }
}

function useRole(role: string) {
  const accounts: Record<string, [string, string]> = {
    admin: ["admin", "StarPage@2026"],
    reviewer: ["reviewer", "Review@2026"],
    finance: ["finance", "Finance@2026"],
    operator: ["operator", "Ops@2026"],
    auditor: ["auditor", "Audit@2026"],
  };
  [username.value, password.value] = accounts[role];
  twoFactorCode.value = "246810";
}
</script>

<template>
  <main class="admin-login-page">
    <section class="admin-login-brand">
      <div class="admin-login-brand-top"><span class="admin-mark large">星</span><div><strong>StarPage</strong><small>PLATFORM CONSOLE</small></div></div>
      <div class="admin-login-manifesto">
        <p>OPERATIONS WITH CARE</p>
        <h1>让每一个故事<br />都被认真对待。</h1>
        <span>审核、计费、模型、内容与用户安全，<br />在一个清晰而可追溯的工作台里完成。</span>
      </div>
      <div class="admin-login-cards">
        <div><AdminIcon name="shield" :size="20" /><span><strong>独立身份边界</strong><small>管理员 2FA / RBAC / 审计</small></span></div>
        <div><AdminIcon name="chart" :size="20" /><span><strong>运营数据视图</strong><small>用户、作品、任务与收入</small></span></div>
        <div><AdminIcon name="ai" :size="20" /><span><strong>模型与成本</strong><small>渠道、任务、失败与毛利</small></span></div>
      </div>
      <div class="admin-login-footer">STARPAGE INTERNAL SYSTEM · AUTHORIZED ACCESS ONLY</div>
    </section>
    <section class="admin-login-panel">
      <form class="admin-login-form" @submit.prevent="login">
        <div class="admin-login-heading"><p>SECURE SIGN-IN</p><h2>管理员登录</h2><span>使用独立管理员账号进入平台运营空间。</span></div>
        <label class="admin-field"><span>管理员账号</span><input v-model="username" autocomplete="username" placeholder="请输入管理员账号" /></label>
        <label class="admin-field"><span>密码</span><div class="admin-password"><input v-model="password" :type="showPassword ? 'text' : 'password'" autocomplete="current-password" placeholder="请输入密码" /><button type="button" @click="showPassword = !showPassword"><AdminIcon name="eye" :size="16" /></button></div></label>
        <label class="admin-field"><span>动态验证码 <small>6 位 2FA 验证码</small></span><div class="admin-2fa"><input v-model="twoFactorCode" maxlength="6" inputmode="numeric" placeholder="000000" /><span><AdminIcon name="shield" :size="15" /> 安全验证</span></div></label>
        <p v-if="errorMessage" class="admin-form-error">{{ errorMessage }}</p>
        <button class="admin-login-submit" :disabled="loading" type="submit">{{ loading ? "正在验证身份…" : "进入平台后台" }}<AdminIcon v-if="!loading" name="chevron-right" :size="17" /></button>
        <div class="admin-demo-box"><span>演示账号</span><div><button type="button" @click="useRole('admin')">超级管理员</button><button type="button" @click="useRole('reviewer')">审核员</button><button type="button" @click="useRole('finance')">财务</button><button type="button" @click="useRole('operator')">运营</button><button type="button" @click="useRole('auditor')">审计</button></div><small>统一 2FA 验证码：246810</small></div>
        <p class="admin-login-legal">仅限授权人员。登录、导出、审核与退款操作均会记录审计日志。</p>
      </form>
    </section>
  </main>
</template>
