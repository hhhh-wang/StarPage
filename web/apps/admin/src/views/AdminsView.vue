<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, reactive, ref, watch } from 'vue';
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
const searchInput = ref<HTMLInputElement | null>(null);
const tableRegion = ref<HTMLElement | null>(null);
const errorNotice = ref<HTMLElement | null>(null);
const pendingAction = ref<HTMLButtonElement | null>(null);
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
const permissionAreas: Record<string, string> = {
  '*': '整个平台', dashboard: '运营概览', admins: '管理员账号', users: '用户',
  works: '作品', reviews: '审核', reports: '举报', cms: '内容运营', activities: '活动',
  billing: '计费', plans: '套餐', orders: '订单', invoices: '发票', data: '数据',
  ai: 'AI 与模型', jobs: '任务', notifications: '通知', courses: '课程', audit: '审计', system: '系统',
};
const permissionGroups = computed(() => {
  const groups = new Map<string, string[]>();
  for (const permission of selected.value?.permissions ?? []) {
    const area = permissionAreas[permission.split('.')[0]] || '其他权限';
    const items = groups.get(area);
    if (items) items.push(permission);
    else groups.set(area, [permission]);
  }
  return groups;
});
const isSuper = computed(() => session.admin?.role === 'super_admin');
const isSelf = computed(() => !!selected.value && selected.value.id === session.admin?.id);
const verificationLocked = computed(() => selected.value?.twoFactor || selected.value?.twoFactorMode === 'totp' || selected.value?.twoFactorMode === 'enrollment');
const availableRoles = computed(() => roles.filter(role => isSuper.value || role.value !== 'super_admin'));
const roleDescription = computed(() => roles.find(role => role.value === form.role)?.description || '');
const activeCount = computed(() => accounts.value.filter(row => row.admin.status === 'active').length);
const superCount = computed(() => accounts.value.filter(row => row.admin.status === 'active' && row.admin.role === 'super_admin').length);
const hasFilters = computed(() => !!query.value || roleFilter.value !== 'all' || statusFilter.value !== 'all');
const filtered = computed(() => {
  const keyword = query.value.trim().toLowerCase();
  return accounts.value.filter(({ admin }) =>
    (roleFilter.value === 'all' || admin.role === roleFilter.value) &&
    (statusFilter.value === 'all' || admin.status === statusFilter.value) &&
    `${admin.username} ${admin.displayName} ${admin.id}`.toLowerCase().includes(keyword)
  );
});
const pages = computed(() => Math.max(1, Math.ceil(filtered.value.length / 20)));
const visible = computed(() => filtered.value.slice((page.value - 1) * 20, page.value * 20));
const lastSuper = computed(() => selected.value?.role === 'super_admin' && selected.value.status === 'active' && superCount.value <= 1);
const title = computed(() => ({ detail: '管理员详情', create: '新增管理员', edit: '编辑管理员', password: '重置管理员密码' }[mode.value]));
const dirty = computed(() => mode.value !== 'detail' && JSON.stringify(form) !== original.value);
const changes = computed(() => {
  if (mode.value === 'create') return [
    `创建账号 ${form.username.trim().toLowerCase() || '待填写'}`,
    `姓名：${form.displayName.trim() || '待填写'}`,
    `角色：${roleLabel(form.role)}`,
    `登录验证码：${form.twoFactor ? '启用' : '关闭'}`,
  ];
  if (mode.value === 'password') return ['重置密码，已有登录及刷新会话将失效'];
  const current = selected.value;
  if (!current) return [];
  const result = [];
  if (form.displayName.trim() !== current.displayName) result.push(`姓名：${current.displayName} → ${form.displayName.trim()}`);
  if (form.role !== current.role) result.push(`角色：${roleLabel(current.role)} → ${roleLabel(form.role)}，已有会话将失效`);
  if (form.status !== current.status) result.push(`状态：${statusLabel(current.status)} → ${statusLabel(form.status)}，已有会话将失效`);
  if (form.twoFactor !== current.twoFactor) result.push(`登录验证码：${form.twoFactor ? '启用' : '关闭'}，已有会话将失效`);
  const scope = form.dataScope.trim() || 'all';
  if (scope !== current.dataScope) result.push(`范围备注：${scope}，已有会话将失效，授权保持不变`);
  return result;
});
function roleLabel(value: string) { return roles.find(role => role.value === value)?.label || value; }
function statusLabel(value: string) { return value === 'active' ? '启用' : value === 'disabled' ? '停用' : value; }
function verificationLabel(account: AdminProfile) {
  if (account.twoFactorMode === 'enrollment') return '待绑定';
  if (account.twoFactorMode === 'totp') return '已绑定';
  if (account.twoFactorMode === 'off') return '未启用';
  return account.twoFactor ? '已启用' : '未启用';
}
function resetFilters() {
  query.value = '';
  roleFilter.value = 'all';
  statusFilter.value = 'all';
  searchInput.value?.focus();
}
async function changePage(nextPage: number) {
  page.value = nextPage;
  await nextTick();
  tableRegion.value?.focus({ preventScroll: true });
  tableRegion.value?.scrollIntoView({ block: 'start' });
}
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
  if (needsCheck.value) {
    modalOpen.value = false;
    void nextTick(() => pendingAction.value?.focus());
    return;
  }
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
    page.value = Math.min(page.value, pages.value);
    message.value = currentMode === 'create' ? '管理员账号已创建。' : currentMode === 'password' ? '密码已重置，该账号已有会话已失效。' : '管理员资料已更新。';
    if (self && (currentMode === 'password' || result.twoFactor !== current?.twoFactor || result.dataScope !== current?.dataScope)) {
      session.clear();
      saving.value = false;
      await router.replace({ path: '/login', query: { redirect: '/admins' } });
      return;
    }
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
  message.value = mode.value === 'password'
    ? '已更新查询结果。密码是否重置需结合审计或重新登录核对；继续修改请重新打开操作。'
    : '已更新查询结果。继续修改请重新打开操作。';
}
watch([query, roleFilter, statusFilter], () => { page.value = 1; });
watch(formError, value => { if (value) errorNotice.value?.focus(); }, { flush: 'post' });
watch(form, () => {
  confirmed.value = false;
  if (!needsCheck.value) formError.value = '';
}, { flush: 'sync' });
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
      <div>
        <h2>管理员账号</h2>
        <p>{{ session.can('admins.write') ? '分配平台后台角色，管理登录验证与账号状态。' : '当前权限仅支持查看管理员资料与授权。' }}</p>
      </div>
      <div class="admin-head-actions">
        <button class="admin-secondary" :disabled="loading || saving || checking" @click="load">
          <AdminIcon name="refresh" :size="18" />{{ loading && loaded ? '刷新中…' : '刷新账号' }}
        </button>
        <button v-if="session.can('admins.write')" class="admin-primary" :disabled="saving || checking || needsCheck" @click="openEditor('create')">
          <AdminIcon name="plus" :size="18" />新增管理员
        </button>
      </div>
    </header>

    <div class="admin-panel accounts-overview">
      <dl class="accounts-summary" aria-label="全部管理员账号统计">
        <div><dt>账号总数</dt><dd><strong>{{ loaded ? accounts.length : '—' }}</strong></dd></div>
        <div><dt>已启用</dt><dd><strong>{{ loaded ? activeCount : '—' }}</strong></dd></div>
        <div><dt>启用中的超级管理员</dt><dd><strong>{{ loaded ? superCount : '—' }}</strong></dd></div>
      </dl>
      <div class="accounts-boundary">
        <AdminIcon name="shield" :size="21" />
        <p>角色决定操作权限，范围备注不限制数据或租户。只有超级管理员能修改超级管理员账号。</p>
      </div>
    </div>

    <div v-if="message" class="console-message" role="status">{{ message }}</div>
    <div v-if="needsCheck && !modalOpen" class="console-error" role="alert">
      <span>{{ selected?.username || pendingUsername }} 的操作结果待核对。</span>
      <button ref="pendingAction" @click="modalOpen = true">打开待核对操作</button>
    </div>
    <div v-if="loadError" class="console-error" role="alert">
      <span>账号读取失败：{{ loadError }}<template v-if="loaded"> 正在显示上次读取的结果。</template></span>
      <button :disabled="loading" @click="load">重新读取账号</button>
    </div>

    <section class="admin-panel accounts-directory" aria-label="管理员名录">
      <form class="console-filters accounts-filters" @submit.prevent>
        <label>
          搜索账号
          <span class="accounts-search">
            <AdminIcon name="search" :size="18" />
            <input ref="searchInput" v-model="query" type="search" maxlength="100" placeholder="姓名、账号或 ID" />
          </span>
        </label>
        <label>
          角色筛选
          <select v-model="roleFilter">
            <option value="all">全部角色</option>
            <option v-for="role in roles" :key="role.value" :value="role.value">{{ role.label }}</option>
          </select>
        </label>
        <label>
          状态筛选
          <select v-model="statusFilter">
            <option value="all">全部状态</option>
            <option value="active">启用</option>
            <option value="disabled">停用</option>
          </select>
        </label>
        <div class="accounts-filter-actions">
          <span role="status">{{ loaded ? `匹配 ${filtered.length} 个` : '—' }}</span>
          <button type="button" class="admin-text-btn" :disabled="!hasFilters" @click="resetFilters">清空筛选</button>
        </div>
      </form>

      <p v-if="loading && !loaded" class="console-loading" role="status">正在读取管理员账号…</p>
      <div
        v-else-if="visible.length"
        ref="tableRegion"
        class="console-table-wrap accounts-table-wrap"
        tabindex="0"
        role="region"
        aria-label="管理员列表"
        :aria-busy="loading"
      >
        <table class="admin-table accounts-table">
          <thead>
            <tr>
              <th scope="col">管理员</th>
              <th scope="col">角色 / 权限</th>
              <th scope="col">登录验证码</th>
              <th scope="col">最近登录</th>
              <th scope="col">状态</th>
              <th scope="col">操作</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="{ admin } in visible" :key="admin.id">
              <td class="accounts-identity">
                <strong>{{ admin.displayName }} <small v-if="admin.id === session.admin?.id" class="accounts-self">当前账号</small></strong>
                <small>{{ admin.username }}</small>
                <code>ID&ensp;{{ admin.id }}</code>
              </td>
              <td class="accounts-role">
                <span class="role-badge">{{ roleLabel(admin.role) }}</span>
                <small>{{ admin.permissions.includes('*') ? '全部权限' : `${admin.permissions.length} 项授权` }}</small>
              </td>
              <td class="accounts-verification">
                <span class="accounts-compact-label" aria-hidden="true">登录验证码</span>
                <span class="accounts-factor" :data-mode="admin.twoFactorMode">
                  <AdminIcon :name="admin.twoFactorMode === 'enrollment' ? 'clock' : admin.twoFactor ? 'shield' : 'lock'" :size="16" />
                  {{ verificationLabel(admin) }}
                </span>
              </td>
              <td class="accounts-login"><span class="accounts-compact-label" aria-hidden="true">最近登录</span>{{ date(admin.lastLoginAt) }}</td>
              <td class="accounts-state"><span class="admin-status" :class="admin.status">{{ statusLabel(admin.status) }}</span></td>
              <td class="accounts-controls">
                <div class="accounts-actions">
                  <button class="admin-text-btn" :disabled="saving || checking || needsCheck" @click="openEditor('detail', admin)">详情</button>
                  <template v-if="canEdit(admin)">
                    <button class="admin-text-btn" :disabled="saving || checking || needsCheck" @click="openEditor('edit', admin)">编辑资料</button>
                    <button class="admin-text-btn" :disabled="saving || checking || needsCheck" @click="openEditor('password', admin)">重置密码</button>
                  </template>
                  <small v-else-if="session.can('admins.write')">需超级管理员操作</small>
                </div>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
      <div v-else-if="!loadError" class="console-empty accounts-empty" role="status">
        <AdminIcon :name="accounts.length ? 'search' : 'admin'" :size="32" />
        <p>{{ accounts.length ? '没有匹配账号，请调整筛选条件。' : '暂无管理员账号。' }}</p>
        <button v-if="accounts.length" class="admin-secondary" @click="resetFilters">显示全部账号</button>
      </div>
      <nav v-if="pages > 1" class="console-pagination" aria-label="管理员分页">
        <button class="admin-secondary" :disabled="page <= 1" @click="changePage(page - 1)"><AdminIcon name="chevron-left" :size="16" />上一页</button>
        <span aria-live="polite">{{ page }} / {{ pages }}</span>
        <button class="admin-secondary" :disabled="page >= pages" @click="changePage(page + 1)">下一页<AdminIcon name="chevron-right" :size="16" /></button>
      </nav>
    </section>

    <AdminModal :open="modalOpen" :title="title" width="760px" :busy="saving || checking" @close="closeEditor">
      <div v-if="modalOpen" class="account-editor">
        <div v-if="selected" class="accounts-target">
          <AdminIcon name="admin" :size="24" />
          <div>
            <strong>{{ selected.displayName }} <small v-if="isSelf" class="accounts-self">当前账号</small></strong>
            <span>{{ selected.username }} · ID {{ selected.id }}</span>
          </div>
          <RouterLink v-if="isSelf && mode === 'detail'" class="admin-text-btn" to="/security">
            本人账号安全<AdminIcon name="chevron-right" :size="16" />
          </RouterLink>
        </div>
        <div v-if="formError" ref="errorNotice" class="console-error" role="alert" tabindex="-1">{{ formError }}</div>

        <div v-if="needsCheck" class="console-reconcile accounts-reconcile">
          <h3>核对{{ selected?.username || pendingUsername }} 的最新资料</h3>
          <p v-if="mode === 'password'">密码不会从服务器返回，请结合审计记录或重新登录确认。</p>
          <ul v-else class="accounts-changes">
            <li v-for="change in changes" :key="change">{{ change }}</li>
          </ul>
          <button class="admin-secondary" :disabled="checking" @click="inspect">
            <AdminIcon name="search" :size="17" />{{ checking ? '查询中…' : '查询最新账号' }}
          </button>
          <dl v-if="checked && inspected" class="accounts-details" aria-label="最新账号资料">
            <div><dt>账号</dt><dd>{{ inspected.username }}</dd></div>
            <div><dt>姓名</dt><dd>{{ inspected.displayName }}</dd></div>
            <div><dt>角色 / 状态</dt><dd>{{ roleLabel(inspected.role) }} · {{ statusLabel(inspected.status) }}</dd></div>
            <div><dt>登录验证码</dt><dd>{{ verificationLabel(inspected) }}</dd></div>
            <div><dt>范围备注</dt><dd>{{ inspected.dataScope || '未填写' }}</dd></div>
            <div><dt>最近修改</dt><dd>{{ date(inspected.updatedAt) }}</dd></div>
          </dl>
          <p v-else-if="checked" role="status">本次查询未找到对应账号。这不能证明先前请求一定未执行，重新创建前请核对审计记录。</p>
          <a v-if="session.can('audit.read')" href="/system" target="_blank" rel="noopener">
            在新标签页核对审计记录 <AdminIcon name="external" :size="15" />
          </a>
        </div>

        <template v-else-if="mode === 'detail' && selected">
          <dl class="accounts-details">
            <div><dt>角色</dt><dd>{{ roleLabel(selected.role) }}</dd></div>
            <div><dt>状态</dt><dd><span class="admin-status" :class="selected.status">{{ statusLabel(selected.status) }}</span></dd></div>
            <div><dt>登录验证码</dt><dd>{{ verificationLabel(selected) }}</dd></div>
            <div><dt>范围备注</dt><dd>{{ selected.dataScope || '未填写' }}（不影响授权）</dd></div>
            <div><dt>创建时间</dt><dd>{{ date(selected.createdAt) }}</dd></div>
            <div><dt>最近修改</dt><dd>{{ date(selected.updatedAt) }}</dd></div>
            <div><dt>最近登录</dt><dd>{{ date(selected.lastLoginAt) }}</dd></div>
            <div><dt>登录 IP</dt><dd>{{ selected.lastLoginIp || '尚无记录' }}</dd></div>
          </dl>
          <section class="accounts-grants">
            <h3>服务端返回的权限</h3>
            <p class="console-help">
              {{ selected.permissions.includes('*') ? '此账号具有全部平台权限。' : selected.permissions.length ? `共 ${selected.permissions.length} 项授权，随角色配置生效。` : '此账号当前没有授权。' }}
            </p>
            <dl v-if="permissionGroups.size" class="accounts-permissions">
              <div v-for="[area, permissions] in permissionGroups" :key="area">
                <dt>{{ area }}</dt>
                <dd><code v-for="permission in permissions" :key="permission">{{ permission }}</code></dd>
              </div>
            </dl>
          </section>
        </template>

        <template v-else>
          <fieldset class="accounts-fields" :disabled="saving">
            <legend>{{ mode === 'password' ? '设置新密码' : '账号资料' }}</legend>
            <label v-if="mode === 'create'" class="admin-field">
              <span>登录账号</span>
              <input v-model="form.username" maxlength="32" autocomplete="off" autocapitalize="none" spellcheck="false" placeholder="3–32 位字母、数字、_ 或 -" />
            </label>
            <label v-if="mode !== 'password'" class="admin-field">
              <span>姓名</span>
              <input v-model="form.displayName" maxlength="30" autocomplete="off" placeholder="填写管理员姓名" />
            </label>
            <label v-if="mode === 'edit'" class="admin-field">
              <span>状态</span>
              <select v-model="form.status" :disabled="isSelf || lastSuper">
                <option value="active">启用</option>
                <option value="disabled">停用</option>
              </select>
            </label>
            <template v-if="mode === 'create' || mode === 'password'">
              <label class="admin-field">
                <span>{{ mode === 'create' ? '初始密码' : '新密码' }}</span>
                <input v-model="form.password" type="password" autocomplete="new-password" maxlength="256" placeholder="8–128 个字符" />
              </label>
              <label class="admin-field">
                <span>确认密码</span>
                <input v-model="form.passwordConfirm" type="password" autocomplete="new-password" maxlength="256" placeholder="再次输入密码" />
              </label>
            </template>
          </fieldset>
          <fieldset v-if="mode !== 'password'" class="accounts-fields" :disabled="saving">
            <legend>角色与登录验证</legend>
            <div class="accounts-field-group">
              <label class="admin-field">
                <span>角色</span>
                <select v-model="form.role" :disabled="isSelf || lastSuper" aria-describedby="account-role-info">
                  <option v-for="role in availableRoles" :key="role.value" :value="role.value">{{ role.label }}</option>
                </select>
              </label>
              <p id="account-role-info" class="console-help">
                {{ roleDescription }}
                <template v-if="isSelf"> 当前账号不能修改自己的角色或启停状态。</template>
                <template v-else-if="lastSuper"> 系统必须保留至少一个启用中的超级管理员。</template>
              </p>
            </div>
            <div class="accounts-field-group">
              <label class="admin-field">
                <span>登录验证码</span>
                <select v-model="form.twoFactor" :disabled="verificationLocked" aria-describedby="account-verification-info">
                  <option :value="true">启用</option>
                  <option :value="false">关闭</option>
                </select>
              </label>
              <p id="account-verification-info" class="console-help">
                <template v-if="verificationLocked">仅账号本人可在“本人账号安全”中管理验证器，关闭须符合平台要求。</template>
                <template v-else-if="form.twoFactor">启用后，账号本人需在下次登录时绑定动态验证器。</template>
                <template v-else>平台要求验证时，账号本人仍需完成绑定。</template>
              </p>
            </div>
            <label class="admin-field accounts-full">
              <span>范围备注 <small>仅记录分工，不限制数据或租户</small></span>
              <input v-model="form.dataScope" maxlength="80" placeholder="记录负责的业务范围" />
            </label>
          </fieldset>
          <label class="admin-field">
            <span>操作原因 <small aria-hidden="true">{{ form.reason.length }} / 200</small></span>
            <textarea v-model="form.reason" :disabled="saving" maxlength="200" rows="2" placeholder="说明本次操作的原因，将记入审计记录" />
          </label>
          <section id="accounts-change-summary" class="accounts-review">
            <h3>确认本次变更</h3>
            <ul v-if="changes.length" class="accounts-changes" :class="{ 'accounts-new-summary': mode === 'create' }">
              <li v-for="change in changes" :key="change">{{ change }}</li>
            </ul>
            <p v-else class="console-help">尚未修改内容。</p>
            <p v-if="isSelf && mode === 'password'">重置当前账号密码后，将退出后台并返回登录页。</p>
          </section>
        </template>
      </div>
      <template #footer>
        <template v-if="modalOpen && mode !== 'detail' && !needsCheck">
          <label class="console-check accounts-confirm">
            <input v-model="confirmed" type="checkbox" required aria-describedby="accounts-change-summary" :disabled="saving" />
            <span>已核对账号、变更内容和原因，确认执行。</span>
          </label>
          <button class="admin-primary" :disabled="saving || !confirmed" @click="save">
            {{ saving ? '提交中…' : mode === 'create' ? '确认创建' : mode === 'password' ? '确认重置密码' : '保存修改' }}
          </button>
        </template>
        <button class="admin-secondary" :disabled="saving || checking" @click="closeEditor">关闭</button>
        <button v-if="needsCheck" class="admin-primary" :disabled="!checked || checking" @click="acceptInspection">已核对，关闭本次操作</button>
      </template>
    </AdminModal>

    <AdminModal :open="discardOpen" title="放弃未保存修改？" width="440px" @close="discardOpen = false">
      <p class="console-help">本次填写的资料和密码将清除，服务器上的账号保持不变。</p>
      <template #footer>
        <button class="admin-secondary" @click="discardOpen = false">继续编辑</button>
        <button class="admin-primary danger" @click="discard">放弃修改</button>
      </template>
    </AdminModal>
  </div>
</template>
