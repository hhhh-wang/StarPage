<script setup lang="ts">
import { ref } from "vue";
import { useRoute, useRouter } from "vue-router";
import { formatApiError } from "@starpage/api-client";

import OrgIcon from "../components/OrgIcon.vue";
import { useOrgSession } from "../stores/session";

const route = useRoute();
const router = useRouter();
const session = useOrgSession();
const organizationCode = ref("XHXX");
const username = ref("orgadmin");
const password = ref("Org@2026");
const loading = ref(false);
const error = ref("");
const showPassword = ref(false);

async function submit() {
  if (loading.value) return;
  loading.value = true;
  error.value = "";
  try {
    await session.login(organizationCode.value.trim(), username.value.trim(), password.value);
    const redirect = typeof route.query.redirect === "string" ? route.query.redirect : "/";
    await router.replace(redirect);
  } catch (err) {
    error.value = formatApiError(err);
  } finally {
    loading.value = false;
  }
}
</script>

<template>
  <main class="org-login-page">
    <section class="org-login-art">
      <div class="org-login-brand"><span class="org-mark large"><i>星</i></span><div><strong>星页教育</strong><small>SCHOOL WORKSPACE</small></div></div>
      <div class="org-login-quote"><span>✦</span><p>当孩子发现自己的观察值得被写下来，<br />课堂就变成了一个真实的世界。</p><small>星河实验小学 · 创作项目手记</small></div>
      <div class="org-login-board"><div><span>本周课程</span><strong>把家乡写成一本书</strong><small>三年级 · 星光班 · 28 名学生</small></div><div class="org-login-progress"><span><i style="width: 72%" /></span><small>项目进度 72%</small></div></div>
      <div class="org-login-foot">AUTHORIZED SCHOOL ACCESS ONLY</div>
    </section>
    <section class="org-login-panel">
      <form class="org-login-form" @submit.prevent="submit">
        <p class="org-eyebrow">SCHOOL SIGN-IN</p><h1>进入机构空间</h1><p class="org-login-subtitle">机构管理员使用账号登录；任课教师使用学校编码和手机号登录。</p>
        <label class="org-field"><span>学校编码</span><input v-model="organizationCode" placeholder="例如：XHXX" /></label>
        <label class="org-field"><span>管理员账号 / 教师手机号</span><input v-model="username" placeholder="请输入账号或手机号" /></label>
        <label class="org-field"><span>密码</span><div class="org-password"><input v-model="password" :type="showPassword ? 'text' : 'password'" autocomplete="current-password" placeholder="请输入密码" /><button type="button" @click="showPassword = !showPassword"><OrgIcon name="eye" :size="16" /></button></div></label>
        <p v-if="error" class="org-form-error">{{ error }}</p>
        <button class="org-login-submit" :disabled="loading" type="submit">{{ loading ? "正在验证机构…" : "进入学校工作台" }}<OrgIcon v-if="!loading" name="chevron-right" :size="16" /></button>
        <div class="org-demo"><span>演示机构</span><strong>星河实验小学</strong><small>管理员 XHXX / orgadmin / Org@2026<br />教师 XHXX / 13600001111 / teacher123</small></div>
        <p class="org-login-legal">机构查询只返回当前租户内的数据。所有导入、账号调整和配额变更均记录机构审计。</p>
      </form>
    </section>
  </main>
</template>
