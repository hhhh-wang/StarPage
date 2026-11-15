<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, reactive, ref, watch } from 'vue';
import { onBeforeRouteLeave, useRouter } from 'vue-router';
import { ApiError, formatApiError } from '@starpage/api-client';
import AdminIcon from '../components/AdminIcon.vue';
import AdminModal from '../components/AdminModal.vue';
import { api } from '../lib/api';
import { useAdminSession } from '../stores/session';
import type { AdminAccountRow, AdminProfile } from '../types';
import './admins/accounts.css';

type Mode = 'detail' | 'create' | 'edit' | 'password';
const session = useAdminSession(), router = useRouter();
const accounts = ref<AdminAccountRow[]>([]), loading = ref(false), loaded = ref(false), loadError = ref('');
const query = ref(''), roleFilter = ref('all'), statusFilter = ref('all'), page = ref(1), message = ref('');
const modalOpen = ref(false), mode = ref<Mode>('detail'), selected = ref<AdminProfile | null>(null), discardOpen = ref(false);
const saving = ref(false), checking = ref(false), needsCheck = ref(false), checked = ref(false), formError = ref(''), confirmed = ref(false);
const inspected = ref<AdminProfile | null>(null), pendingUsername = ref('');
const form = reactive({ username: '', displayName: '', role: 'reviewer', status: 'active', dataScope: 'all', twoFactor: true, password: '', passwordConfirm: '', reason: '' });
let disposed = false, version = 0;
const original = ref('');
const roles = [
  { value: 'super_admin', label: '超级管理员', description: '管理全部业务及管理员账号。' },
  { value: 'admin_manager', label: '账号管理员', description: '管理普通管理员账号，查看概览与审计；不能修改超级管理员。' },
  { value: 'reviewer', label: '内容审核员', description: '审核内容与活动，处理举报，查看相关用户和任务。' },
  { value: 'finance', label: '财务管理员', description: '处理套餐、订单、退款与发票，查看财务分析及审计。' },
  { value: 'operator', label: '运营管理员', description: '处理用户、作品、内容、模型、课程及运营设置。' },
  { value: 'auditor', label: '审计员', description: '查看业务记录、财务和审计，导出报表。' },
];
const isSuper = computed(() => session.admin?.role === 'super_admin');
const isSelf = computed(() => selected.value?.id === session.admin?.id);
const availableRoles = computed(() => roles.filter(role => isSuper.value || role.value !== 'super_admin'));
const roleDescription = computed(() => roles.find(role => role.value === form.role)?.description || '');
const activeCount = computed(() => accounts.value.filter(row => row.admin.status === 'active').length);
const superCount = computed(() => accounts.value.filter(row => row.admin.status === 'active' && row.admin.role === 'super_admin').length);
const filtered = computed(() => accounts.value.filter(({ admin }) => (roleFilter.value === 'all' || admin.role === roleFilter.value) && (statusFilter.value === 'all' || admin.status === statusFilter.value) && `${admin.username} ${admin.displayName} ${admin.id}`.toLowerCase().includes(query.value.trim().toLowerCase())));
const pages = computed(() => Math.max(1, Math.ceil(filtered.value.length / 20)));
const visible = computed(() => filtered.value.slice((page.value - 1) * 20, page.value * 20));
const lastSuper = computed(() => selected.value?.role === 'super_admin' && selected.value.status === 'active' && superCount.value <= 1);
const title = computed(() => ({ detail: '管理员详情', create: '新增管理员', edit: '编辑管理员', password: '重置管理员密码' }[mode.value]));
const dirty = computed(() => mode.value !== 'detail' && JSON.stringify(form) !== original.value);
const changes = computed(() => {
  if (mode.value === 'create') return [`创建账号 ${form.username.trim().toLowerCase() || '待填写'}`, `角色：${roleLabel(form.role)}`, `登录验证码：${form.twoFactor ? '启用' : '关闭'}`];
  if (mode.value === 'password') return ['重置密码，已有登录及刷新会话将失效'];
  const current = selected.value;
  if (!current) return [];
  const result = [];
  if (form.displayName.trim() !== current.displayName) result.push(`姓名：${current.displayName} → ${form.displayName.trim()}`);
  if (form.role !== current.role) result.push(`角色：${roleLabel(current.role)} → ${roleLabel(form.role)}，已有会话将失效`);
  if (form.status !== current.status) result.push(`状态：${statusLabel(current.status)} → ${statusLabel(form.status)}，已有会话将失效`);
  if (form.twoFactor !== current.twoFactor) result.push(`登录验证码：${form.twoFactor ? '启用' : '关闭'}，已有会话将失效`);
  if (form.dataScope.trim() !== current.dataScope) result.push(`范围备注：${form.dataScope.trim() || 'all'}（不改变授权）`);
  return result;
});
function roleLabel(value: string) { return roles.find(role => role.value === value)?.label || value; }
function statusLabel(value: string) { return value === 'active' ? '启用' : value === 'disabled' ? '停用' : value; }
function date(value?: string) { return !value || value.startsWith('0001-') ? '尚无记录' : Number.isFinite(Date.parse(value)) ? new Date(value).toLocaleString('zh-CN') : '时间不可用'; }
function canEdit(account: AdminProfile) { return session.can('admins.write') && (isSuper.value || account.role !== 'super_admin'); }
async function load() {
  if (saving.value || checking.value) return;
  const current = ++version; loading.value = true; loadError.value = '';
  try { const rows = await api.get<AdminAccountRow[]>('/api/admin/v1/admins'); if (!disposed && current === version) { accounts.value = rows; loaded.value = true; page.value = Math.min(page.value, pages.value); } }
  catch (error) { if (!disposed && current === version) loadError.value = formatApiError(error); }
  finally { if (current === version) loading.value = false; }
}
function openEditor(nextMode: Mode, account?: AdminProfile) {
  if (saving.value || checking.value) return;
  if (needsCheck.value) { modalOpen.value = true; return; }
  if (nextMode !== 'detail' && (!session.can('admins.write') || account && !canEdit(account))) return;
  mode.value = nextMode; selected.value = account ? { ...account, permissions: [...account.permissions] } : null;
  Object.assign(form, { username: account?.username || '', displayName: account?.displayName || '', role: account?.role || 'reviewer', status: account?.status || 'active', dataScope: account?.dataScope || 'all', twoFactor: account?.twoFactor ?? true, password: '', passwordConfirm: '', reason: '' });
  original.value = JSON.stringify(form); confirmed.value = false; formError.value = ''; inspected.value = null; checked.value = false; modalOpen.value = true;
}
function clearPasswords() { form.password = ''; form.passwordConfirm = ''; }
function closeEditor() {
  if (saving.value || checking.value) return;
  if (needsCheck.value) { modalOpen.value = false; return; }
  if (dirty.value) { discardOpen.value = true; return; }
  clearPasswords(); modalOpen.value = false;
}
function discard() { clearPasswords(); original.value = JSON.stringify(form); discardOpen.value = false; modalOpen.value = false; }
function validate() {
  if (!confirmed.value || !form.reason.trim() || [...form.reason.trim()].length > 200) return '请填写 1–200 字的原因，并确认变更内容。';
  if (mode.value !== 'password') {
    if (![...form.displayName.trim()].length || [...form.displayName.trim()].length > 30) return '姓名需为 1–30 个字符。';
    if (!availableRoles.value.some(role => role.value === form.role)) return '请选择有权授予的角色。';
    if ([...form.dataScope.trim()].length > 80) return '范围备注最多 80 个字符。';
  }
  if (mode.value === 'create' && !/^[a-z0-9_-]{3,32}$/.test(form.username.trim().toLowerCase())) return '账号需为 3–32 位字母、数字、下划线或短横线。';
  if (mode.value === 'create' || mode.value === 'password') {
    if ([...form.password].length < 8 || [...form.password].length > 128) return '密码需为 8–128 个字符。';
    if (form.password !== form.passwordConfirm) return '两次输入的密码不一致。';
  }
  if (mode.value === 'edit' && !changes.value.length) return '尚未修改任何内容。';
  return '';
}
async function save() {
  if (saving.value || checking.value || needsCheck.value || mode.value === 'detail' || !session.can('admins.write') || selected.value && !canEdit(selected.value)) return;
  formError.value = validate(); if (formError.value) return;
  const current = selected.value, currentMode = mode.value, self = isSelf.value;
  const reason = form.reason.trim();
  const payload = currentMode === 'create' ? { username: form.username.trim().toLowerCase(), displayName: form.displayName.trim(), password: form.password, role: form.role, dataScope: form.dataScope.trim(), twoFactor: form.twoFactor, reason } : currentMode === 'password' ? { password: form.password, expectedUpdatedAt: current?.updatedAt || '0001-01-01T00:00:00Z', reason } : { displayName: form.displayName.trim(), role: form.role, status: form.status, dataScope: form.dataScope.trim(), twoFactor: form.twoFactor, expectedUpdatedAt: current?.updatedAt || '0001-01-01T00:00:00Z', reason };
  pendingUsername.value = form.username.trim().toLowerCase(); saving.value = true; version++; loading.value = false; message.value = '';
  try {
    const result = currentMode === 'create' ? await api.post<AdminProfile>('/api/admin/v1/admins', payload) : await api.patch<AdminProfile>(`/api/admin/v1/admins/${encodeURIComponent(current!.id)}`, payload);
    if (disposed) return;
    clearPasswords(); original.value = JSON.stringify(form); modalOpen.value = false;
    accounts.value = currentMode === 'create' ? [...accounts.value, { admin: result }] : accounts.value.map(row => row.admin.id === result.id ? { admin: result } : row);
    message.value = currentMode === 'create' ? '管理员账号已创建。' : currentMode === 'password' ? '密码已重置，该账号已有会话已失效。' : '管理员资料已更新。';
    if (self && (currentMode === 'password' || result.twoFactor !== current?.twoFactor)) { session.clear(); saving.value = false; await router.replace({ path: '/login', query: { redirect: '/admins' } }); return; }
    if (self) session.applyProfile(result);
  } catch (error) {
    if (disposed) return;
    needsCheck.value = !(error instanceof ApiError) || error.commitUnconfirmed || error.status >= 500 || error.status === 409;
    formError.value = needsCheck.value ? '结果未确认或账号已变化，请先查询最新账号并核对；当前操作不会自动重放。' : formatApiError(error);
    if (needsCheck.value) { clearPasswords(); checked.value = false; inspected.value = null; }
  } finally { saving.value = false; }
}
async function inspect() {
  if (saving.value || checking.value) return;
  checking.value = true; checked.value = false; formError.value = '';
  const current = ++version; loading.value = false;
  try {
    const rows = await api.get<AdminAccountRow[]>('/api/admin/v1/admins');
    if (disposed || current !== version) return;
    accounts.value = rows; loaded.value = true; loadError.value = ''; page.value = Math.min(page.value, pages.value);
    inspected.value = rows.find(row => selected.value ? row.admin.id === selected.value.id : row.admin.username.toLowerCase() === pendingUsername.value)?.admin || null;
    checked.value = true;
  } catch (error) { if (!disposed) formError.value = `查询失败：${formatApiError(error)}`; }
  finally { checking.value = false; }
}
function acceptInspection() {
  if (!checked.value || checking.value) return;
  if (isSelf.value && inspected.value) session.applyProfile(inspected.value);
  needsCheck.value = false; clearPasswords(); original.value = JSON.stringify(form); modalOpen.value = false;
  message.value = '已更新查询结果。密码是否重置需结合审计或重新登录核对；继续修改请重新打开操作。';
}
watch([query, roleFilter, statusFilter], () => { page.value = 1; });
watch(() => JSON.stringify(form), () => { confirmed.value = false; }, { flush: 'sync' });
onBeforeRouteLeave(() => {
  if (session.signedIn === false) return true;
  if (saving.value || checking.value || needsCheck.value || modalOpen.value && dirty.value) { message.value = '请先完成查询核对，或关闭弹窗并放弃未保存修改，再离开本页。'; return false; }
  return true;
});
onMounted(load);
onBeforeUnmount(() => { disposed = true; version++; clearPasswords(); });
</script>

<template>
  <div class="accounts-page">
    <header class="admin-page-head">
      <div><p class="admin-eyebrow">ADMINISTRATOR ACCOUNTS</p><h2>管理员账号</h2><p>查看角色与登录状态，管理独立的平台后台账号。</p></div>
      <div class="admin-head-actions"><button class="admin-secondary" :disabled="loading || saving || checking" @click="load"><AdminIcon name="refresh" :size="18" />刷新账号</button><button v-if="session.can('admins.write')" class="admin-primary" :disabled="saving || checking" @click="openEditor('create')"><AdminIcon name="plus" :size="18" />新增管理员</button></div>
    </header>
    <div class="accounts-summary"><span>共 <strong>{{ loaded ? accounts.length : '—' }}</strong> 个账号</span><span>启用 <strong>{{ loaded ? activeCount : '—' }}</strong> 个</span><span>启用中的超级管理员 <strong>{{ loaded ? superCount : '—' }}</strong> 个</span></div>
    <p class="accounts-boundary">角色决定可访问的页面和操作。范围备注用于记录分工，不限制数据或租户；只有超级管理员能修改超级管理员账号。</p>
    <div v-if="message" class="console-message" role="status">{{ message }}</div>
    <div v-if="needsCheck" class="console-error" role="alert"><span>{{ selected?.username || pendingUsername }} 的操作结果待核对。</span><button @click="modalOpen = true">打开待核对操作</button></div>
    <form class="console-filters" @submit.prevent>
      <label>搜索账号<input v-model="query" type="search" maxlength="100" placeholder="姓名、账号或 ID" /></label>
      <label>角色筛选<select v-model="roleFilter"><option value="all">全部角色</option><option v-for="role in roles" :key="role.value" :value="role.value">{{ role.label }}</option></select></label>
      <label>状态筛选<select v-model="statusFilter"><option value="all">全部状态</option><option value="active">启用</option><option value="disabled">停用</option></select></label>
      <span>匹配 {{ filtered.length }} 个</span>
    </form>
    <div v-if="loadError" class="console-error" role="alert"><span>账号读取失败：{{ loadError }}</span><button :disabled="loading" @click="load">重新读取账号</button></div>
    <section class="admin-panel">
      <p v-if="loading && !loaded" class="console-empty" role="status">正在读取管理员账号…</p>
      <div v-else-if="visible.length" class="console-table-wrap accounts-table-wrap" tabindex="0" role="region" aria-label="管理员列表，可横向滚动">
        <table class="admin-table accounts-table"><thead><tr><th>管理员</th><th>角色 / 权限</th><th>登录验证码</th><th>最近登录</th><th>状态</th><th>操作</th></tr></thead>
          <tbody><tr v-for="{ admin } in visible" :key="admin.id">
            <td><strong>{{ admin.displayName }} <small v-if="admin.id === session.admin?.id" class="accounts-self">当前账号</small></strong><small>{{ admin.username }}</small><code>{{ admin.id }}</code></td>
            <td><span class="role-badge">{{ roleLabel(admin.role) }}</span><small>{{ admin.permissions.includes('*') ? '全部权限' : `${admin.permissions.length} 项授权` }}</small></td>
            <td>{{ admin.twoFactor ? '已启用' : '未启用' }}</td><td>{{ date(admin.lastLoginAt) }}</td>
            <td><span class="admin-status" :class="admin.status">{{ statusLabel(admin.status) }}</span></td>
            <td><div class="accounts-actions"><button class="admin-text-btn" :disabled="saving || checking" @click="openEditor('detail', admin)">详情</button><template v-if="canEdit(admin)"><button class="admin-text-btn" :disabled="saving || checking" @click="openEditor('edit', admin)">编辑资料</button><button class="admin-text-btn" :disabled="saving || checking" @click="openEditor('password', admin)">重置密码</button></template><small v-else-if="session.can('admins.write')">需超级管理员操作</small></div></td>
          </tr></tbody>
        </table>
      </div>
      <p v-else-if="!loadError" class="console-empty">{{ accounts.length ? '没有匹配账号，请调整筛选条件。' : '暂无管理员账号。' }}</p>
    </section>
    <nav v-if="pages > 1" class="console-pagination" aria-label="管理员分页"><button class="admin-secondary" :disabled="page <= 1" @click="page--">上一页</button><span>{{ page }} / {{ pages }}</span><button class="admin-secondary" :disabled="page >= pages" @click="page++">下一页</button></nav>

    <AdminModal :open="modalOpen" :title="title" width="760px" :busy="saving || checking" @close="closeEditor">
      <div class="account-editor">
        <div v-if="selected" class="accounts-target"><strong>{{ selected.displayName }}</strong><span>{{ selected.username }} · {{ selected.id }}</span></div>
        <div v-if="formError" class="console-error" role="alert">{{ formError }}</div>
        <template v-if="needsCheck">
          <div class="console-reconcile"><p>先读取账号的最新状态，再核对当前操作；密码不会从服务器返回，需结合审计或重新登录确认。</p><button class="admin-secondary" :disabled="checking" @click="inspect">{{ checking ? '查询中…' : '查询最新账号' }}</button>
            <dl v-if="checked && inspected" class="accounts-details"><div><dt>账号</dt><dd>{{ inspected.username }}</dd></div><div><dt>姓名</dt><dd>{{ inspected.displayName }}</dd></div><div><dt>角色 / 状态</dt><dd>{{ roleLabel(inspected.role) }} · {{ statusLabel(inspected.status) }}</dd></div><div><dt>登录验证码</dt><dd>{{ inspected.twoFactor ? '启用' : '关闭' }}</dd></div><div><dt>最近修改</dt><dd>{{ date(inspected.updatedAt) }}</dd></div></dl>
            <p v-else-if="checked">本次查询未找到对应账号。这不能证明先前请求一定未执行，重新创建前请核对审计记录。</p>
            <a v-if="session.can('audit.read')" href="/system" target="_blank" rel="noopener">在新标签页核对审计记录</a>
            <button class="admin-primary" :disabled="!checked || checking" @click="acceptInspection">已核对，关闭本次操作</button>
          </div>
        </template>
        <template v-else-if="mode === 'detail' && selected">
          <dl class="accounts-details"><div><dt>角色</dt><dd>{{ roleLabel(selected.role) }}</dd></div><div><dt>状态</dt><dd>{{ statusLabel(selected.status) }}</dd></div><div><dt>登录验证码</dt><dd>{{ selected.twoFactor ? '已启用' : '未启用' }}</dd></div><div><dt>范围备注</dt><dd>{{ selected.dataScope || '未填写' }}（不影响授权）</dd></div><div><dt>创建时间</dt><dd>{{ date(selected.createdAt) }}</dd></div><div><dt>最近修改</dt><dd>{{ date(selected.updatedAt) }}</dd></div><div><dt>最近登录</dt><dd>{{ date(selected.lastLoginAt) }}</dd></div><div><dt>登录 IP</dt><dd>{{ selected.lastLoginIp || '尚无记录' }}</dd></div></dl>
          <section><h3>服务端返回的权限</h3><p class="console-help">{{ selected.permissions.includes('*') ? '此账号具有全部平台权限。' : '以下授权随角色配置生效。' }}</p><ul class="accounts-permissions"><li v-for="permission in selected.permissions" :key="permission"><code>{{ permission }}</code></li></ul></section>
        </template>
        <template v-else>
          <fieldset class="accounts-fields" :disabled="saving">
            <label v-if="mode === 'create'" class="admin-field"><span>登录账号</span><input v-model="form.username" maxlength="32" autocomplete="off" placeholder="3–32 位字母、数字、_ 或 -" /></label>
            <label v-if="mode !== 'password'" class="admin-field"><span>姓名</span><input v-model="form.displayName" maxlength="30" autocomplete="off" /></label>
            <template v-if="mode === 'create' || mode === 'password'"><label class="admin-field"><span>{{ mode === 'create' ? '初始密码' : '新密码' }}</span><input v-model="form.password" type="password" autocomplete="new-password" maxlength="256" placeholder="8–128 个字符" /></label><label class="admin-field"><span>确认密码</span><input v-model="form.passwordConfirm" type="password" autocomplete="new-password" maxlength="256" /></label></template>
            <template v-if="mode !== 'password'">
              <label class="admin-field"><span>角色</span><select v-model="form.role" :disabled="isSelf || lastSuper"><option v-for="role in availableRoles" :key="role.value" :value="role.value">{{ role.label }}</option></select></label>
              <label v-if="mode === 'edit'" class="admin-field"><span>状态</span><select v-model="form.status" :disabled="isSelf || lastSuper"><option value="active">启用</option><option value="disabled">停用</option></select></label>
              <p class="console-help accounts-full">{{ roleDescription }}<template v-if="isSelf"> 当前账号不能修改自己的角色或启停状态。</template><template v-else-if="lastSuper"> 系统必须保留至少一个启用中的超级管理员。</template></p>
              <label class="admin-field"><span>范围备注 <small>不影响授权</small></span><input v-model="form.dataScope" maxlength="80" placeholder="记录负责的业务范围" /></label>
              <label class="admin-field"><span>登录验证码</span><select v-model="form.twoFactor"><option :value="true">启用</option><option :value="false">关闭</option></select></label>
              <p class="console-help accounts-full">登录验证码使用当前平台配置的验证方式。修改此项会使该账号已有会话失效。</p>
            </template>
            <label class="admin-field accounts-full"><span>操作原因</span><textarea v-model="form.reason" maxlength="200" rows="3" placeholder="说明新增账号或调整权限的依据" /></label>
          </fieldset>
          <section class="accounts-review"><h3>确认本次变更</h3><ul v-if="changes.length"><li v-for="change in changes" :key="change">{{ change }}</li></ul><p v-else>尚未修改内容。</p><p v-if="isSelf && mode === 'password'">重置当前账号密码后，将退出后台并返回登录页。</p><label class="console-check"><input v-model="confirmed" type="checkbox" :disabled="saving" /><span>已核对账号、变更内容和原因，确认执行。</span></label></section>
        </template>
      </div>
      <template #footer><button class="admin-secondary" :disabled="saving || checking" @click="closeEditor">关闭</button><button v-if="mode !== 'detail' && !needsCheck" class="admin-primary" :disabled="saving || !confirmed" @click="save">{{ saving ? '提交中…' : mode === 'create' ? '确认创建' : mode === 'password' ? '确认重置密码' : '保存修改' }}</button></template>
    </AdminModal>
    <AdminModal :open="discardOpen" title="放弃未保存修改？" width="440px" @close="discardOpen = false"><p class="console-help">本次填写的资料和密码将清除，服务器上的账号保持不变。</p><template #footer><button class="admin-secondary" @click="discardOpen = false">继续编辑</button><button class="admin-primary" @click="discard">放弃修改</button></template></AdminModal>
  </div>
</template>
