<script setup lang="ts">
import { computed, onMounted, reactive, ref } from "vue";
import { formatApiError } from "@starpage/api-client";

import AdminIcon from "../components/AdminIcon.vue";
import AdminModal from "../components/AdminModal.vue";
import { api } from "../lib/api";
import { useAdminSession } from "../stores/session";
import { useToast } from "../stores/toast";
import type { AdminAccountRow, AdminProfile } from "../types";

const session = useAdminSession();
const toast = useToast();
const accounts = ref<AdminAccountRow[]>([]);
const loading = ref(true);
const createOpen = ref(false);
const editOpen = ref(false);
const selected = ref<AdminProfile | null>(null);
const submitting = ref(false);
const createForm = reactive({
  username: "",
  displayName: "",
  password: "",
  role: "reviewer",
  dataScope: "content",
  twoFactor: true,
});
const editForm = reactive({
  displayName: "",
  role: "",
  dataScope: "",
  status: "active",
  password: "",
});
const roles = [
  { value: "super_admin", label: "超级管理员" },
  { value: "admin_manager", label: "管理员管理员" },
  { value: "reviewer", label: "内容审核员" },
  { value: "finance", label: "财务管理员" },
  { value: "operator", label: "运营管理员" },
  { value: "auditor", label: "审计员" },
];
const activeCount = computed(() => accounts.value.filter((item) => item.admin.status === "active").length);

async function load() {
  loading.value = true;
  try {
    accounts.value = await api.get<AdminAccountRow[]>("/api/admin/v1/admins");
  } catch (error) {
    toast.error(formatApiError(error));
  } finally {
    loading.value = false;
  }
}

function openCreate() {
  Object.assign(createForm, {
    username: "",
    displayName: "",
    password: "",
    role: "reviewer",
    dataScope: "content",
    twoFactor: true,
  });
  createOpen.value = true;
}

async function createAccount() {
  if (submitting.value) return;
  if (!createForm.username.trim() || !createForm.displayName.trim() || createForm.password.length < 8) {
    toast.error("请填写账号、姓名和至少 8 位初始密码");
    return;
  }
  submitting.value = true;
  try {
    await api.post("/api/admin/v1/admins", createForm);
    toast.success("管理员账号已创建");
    createOpen.value = false;
    await load();
  } catch (error) {
    toast.error(formatApiError(error));
  } finally {
    submitting.value = false;
  }
}

function openEdit(account: AdminProfile) {
  selected.value = account;
  Object.assign(editForm, {
    displayName: account.displayName,
    role: account.role,
    dataScope: account.dataScope,
    status: account.status,
    password: "",
  });
  editOpen.value = true;
}

async function saveAccount() {
  if (!selected.value || submitting.value) return;
  submitting.value = true;
  try {
    const payload: Record<string, unknown> = {
      displayName: editForm.displayName,
      role: editForm.role,
      dataScope: editForm.dataScope,
      status: editForm.status,
    };
    if (editForm.password) payload.password = editForm.password;
    await api.patch(`/api/admin/v1/admins/${selected.value.id}`, payload);
    toast.success("管理员账号已更新");
    editOpen.value = false;
    await load();
  } catch (error) {
    toast.error(formatApiError(error));
  } finally {
    submitting.value = false;
  }
}

function roleLabel(role: string) {
  return roles.find((item) => item.value === role)?.label || role;
}

function date(value?: string) {
  if (!value) return "从未登录";
  return new Intl.DateTimeFormat("zh-CN", { year: "numeric", month: "2-digit", day: "2-digit" }).format(new Date(value));
}

onMounted(load);
</script>

<template>
  <div class="admins-view">
    <div class="admin-page-head"><div><p class="admin-eyebrow">ADMIN IDENTITY</p><h2>管理员账号</h2><p>独立后台账号、角色绑定、启停与密码重置。所有变更写入审计日志。</p></div><div class="admin-head-actions"><span class="admin-result-count">{{ activeCount }} 个启用账号</span><button class="admin-secondary" @click="load"><AdminIcon name="refresh" :size="15" /> 刷新</button><button v-if="session.can('admins.write')" class="admin-primary" @click="openCreate"><AdminIcon name="plus" :size="15" /> 新增管理员</button></div></div>
    <div class="admin-security-banner"><AdminIcon name="shield" :size="18" /><div><strong>最小权限原则</strong><p>审核、财务、运营和审计角色只能访问各自业务范围。超级管理员角色仅由超级管理员授予，系统始终保留至少一个启用中的超级管理员。</p></div></div>
    <section class="admin-panel">
      <div v-if="loading" class="admin-table-loading"><div v-for="i in 5" :key="i" class="skeleton" /></div>
      <div v-else class="admin-table-wrap"><table class="admin-table"><thead><tr><th>管理员</th><th>角色</th><th>数据范围</th><th>2FA</th><th>最近登录</th><th>状态</th><th>操作</th></tr></thead><tbody><tr v-for="row in accounts" :key="row.admin.id"><td><div class="table-user"><span class="table-avatar">{{ row.admin.displayName.slice(0, 1) }}</span><div><strong>{{ row.admin.displayName }}</strong><small>{{ row.admin.username }} · {{ row.admin.id.slice(0, 14) }}</small></div></div></td><td><span class="role-badge">{{ roleLabel(row.admin.role) }}</span></td><td><code>{{ row.admin.dataScope }}</code></td><td>{{ row.admin.twoFactor ? "已启用" : "未启用" }}</td><td>{{ date(row.admin.lastLoginAt) }}</td><td><span class="admin-status" :class="row.admin.status">{{ row.admin.status === "active" ? "启用" : "停用" }}</span></td><td><button v-if="session.can('admins.write')" class="admin-text-btn" @click="openEdit(row.admin)">编辑</button></td></tr></tbody></table></div>
    </section>

    <AdminModal :open="createOpen" title="新增管理员" subtitle="CREATE ADMIN" width="580px" @close="createOpen = false">
      <div class="admin-form-grid"><label class="admin-field"><span>登录账号</span><input v-model="createForm.username" maxlength="32" placeholder="仅小写字母、数字、_ 或 -" /></label><label class="admin-field"><span>姓名</span><input v-model="createForm.displayName" maxlength="30" /></label><label class="admin-field"><span>初始密码</span><input v-model="createForm.password" type="password" autocomplete="new-password" placeholder="至少 8 个字符" /></label><label class="admin-field"><span>角色</span><select v-model="createForm.role"><option v-for="role in roles" :key="role.value" :value="role.value">{{ role.label }}</option></select></label><label class="admin-field"><span>数据范围</span><select v-model="createForm.dataScope"><option value="all">全部</option><option value="content">内容</option><option value="billing">财务</option><option value="operations">运营</option><option value="admin">管理员</option></select></label><label class="admin-field"><span>双重验证</span><select v-model="createForm.twoFactor"><option :value="true">启用</option><option :value="false">关闭</option></select></label></div>
      <div class="admin-warning"><AdminIcon name="shield" :size="15" /><span>初始密码仅通过安全渠道交付，请管理员首次登录后立即修改。</span></div>
      <template #footer><button class="admin-secondary" @click="createOpen = false">取消</button><button class="admin-primary" :disabled="submitting" @click="createAccount">{{ submitting ? "创建中…" : "创建账号" }}</button></template>
    </AdminModal>

    <AdminModal :open="editOpen" :title="selected ? `编辑 ${selected.displayName}` : '编辑管理员'" subtitle="UPDATE ADMIN" width="580px" @close="editOpen = false">
      <div class="admin-form-grid"><label class="admin-field"><span>姓名</span><input v-model="editForm.displayName" maxlength="30" /></label><label class="admin-field"><span>角色</span><select v-model="editForm.role"><option v-for="role in roles" :key="role.value" :value="role.value">{{ role.label }}</option></select></label><label class="admin-field"><span>数据范围</span><select v-model="editForm.dataScope"><option value="all">全部</option><option value="content">内容</option><option value="billing">财务</option><option value="operations">运营</option><option value="admin">管理员</option></select></label><label class="admin-field"><span>状态</span><select v-model="editForm.status"><option value="active">启用</option><option value="disabled">停用</option></select></label><label class="admin-field full"><span>重置密码 <small>留空则不修改</small></span><input v-model="editForm.password" type="password" autocomplete="new-password" placeholder="至少 8 个字符" /></label></div>
      <div class="admin-warning"><AdminIcon name="shield" :size="15" /><span>不能停用自己的账号，也不能降级或停用最后一个启用中的超级管理员。</span></div>
      <template #footer><button class="admin-secondary" @click="editOpen = false">取消</button><button class="admin-primary" :disabled="submitting" @click="saveAccount">{{ submitting ? "保存中…" : "保存修改" }}</button></template>
    </AdminModal>
  </div>
</template>
