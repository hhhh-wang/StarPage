<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, reactive, ref, watch } from 'vue';
import { useSelectionTable } from '../lib/selection-table';
import { onBeforeRouteLeave } from 'vue-router';
import { ApiError, formatApiError } from '@starpage/api-client';
import AdminIcon from '../components/AdminIcon.vue';
import AdminModal from '../components/AdminModal.vue';
import { api } from '../lib/api';
import { useAdminSession } from '../stores/session';
import type { Account, User, UserRow, UserSession } from '../types';

type Action = 'status' | 'points' | 'limit' | 'clear-limit' | 'revoke' | 'bulk';
type BatchResult = { requested: number; succeeded: number; failed: number; errors: string[] };
const session = useAdminSession();
const canWrite = computed(() => session.can('users.write'));
const statusLabels: Record<string, string> = { active: '正常', disabled: '已停用', pending: '待激活', deleted: '已注销' };
const roleLabels: Record<string, string> = { user: '用户', member: '会员', teacher: '教师', student: '学生', org_admin: '机构管理员' };
const pageSize = 20;
const selectionLimit = 100;
const rows = ref<UserRow[]>([]);
const loading = ref(false), loaded = ref(false), loadError = ref('');
const query = ref(''), search = ref(''), status = ref('all'), page = ref(1);
const pages = computed(() => Math.max(1, Math.ceil(rows.value.length / pageSize)));
const { tableRegion, selectionBar, selectionHeight, changePage } = useSelectionTable(page, pages);
const visibleRows = computed(() => rows.value.slice((page.value - 1) * pageSize, page.value * pageSize));
const selectedIDs = ref<string[]>([]);
const pageIDs = computed(() => visibleRows.value.filter(row => row.user.status !== 'deleted').map(row => row.user.id));
const pageSelected = computed(() => pageIDs.value.filter(id => selectedIDs.value.includes(id)).length);
const allVisibleSelected = computed(() => pageSelected.value > 0 && pageSelected.value === pageIDs.value.length);
const atLimit = computed(() => selectedIDs.value.length >= selectionLimit);

const detailOpen = ref(false), detailLoading = ref(false), detailError = ref('');
const selected = ref<UserRow | null>(null), selectedID = ref('');
const sessions = ref<UserSession[]>([]), sessionsLoading = ref(false), sessionsError = ref('');

const actionOpen = ref(false), action = ref<Action>('status');
const target = ref<UserRow | null>(null);
const targets = ref<Array<{ id: string; name: string; status: string }>>([]);
const targetIDs = computed(() => targets.value.map(item => item.id));
const form = reactive({ reason: '', amount: '' as number | '', minutes: 60, status: 'disabled' });
const saving = ref(false), reviewed = ref(false), attempted = ref(false);
const actionError = ref(''), actionMessage = ref('');
const needsCheck = ref(false), checking = ref(false), checked = ref(false);
const pendingRequestId = ref('');
const serverRows = ref<UserRow[]>([]), serverSessions = ref<UserSession[] | null>(null);
const batchResult = ref<BatchResult | null>(null);
const numberInput = ref<HTMLInputElement | null>(null);
const reasonInput = ref<HTMLTextAreaElement | null>(null);
const errorNotice = ref<HTMLElement | null>(null);
const actionTitle = computed(() => ({
  status: form.status === 'disabled' ? '停用账号' : '恢复账号',
  points: '调整积分',
  limit: '临时限制创作',
  'clear-limit': '解除创作限制',
  revoke: '退出用户全部会话',
  bulk: form.status === 'disabled' ? '批量停用账号' : '批量恢复账号',
}[action.value]));
const pendingNotice = computed(() => {
  const name = targets.value[0]?.name || targets.value[0]?.id;
  const affected = targets.value.length > 1 ? `${name} 等 ${targets.value.length} 位用户` : name;
  return `${affected} 的“${actionTitle.value}”操作结果待核对。`;
});
const destructive = computed(() => {
  if (action.value === 'points') return Number(form.amount) < 0;
  if (action.value === 'status' || action.value === 'bulk') return form.status === 'disabled';
  return action.value === 'limit' || action.value === 'revoke';
});
const reasonLength = computed(() => [...form.reason.trim()].length);
const invalidReason = computed(() => reasonLength.value < 1 || reasonLength.value > 200);
const numberError = computed(() => {
  if (action.value === 'points' && (!Number.isSafeInteger(form.amount) || form.amount === 0)) {
    return '请输入非零整数，正数增加积分，负数扣减积分。';
  }
  if (action.value === 'limit' && (!Number.isInteger(form.minutes) || form.minutes < 1 || form.minutes > 43200)) {
    return '限制时长需为 1–43200 分钟的整数。';
  }
  return '';
});
const estimatedBalance = computed(() => {
  if (!target.value || numberError.value || form.amount === '') return '—';
  const balance = target.value.account.balance + form.amount;
  if (balance < 0) return '超出当前余额';
  return Number.isSafeInteger(balance) ? balance.toLocaleString('zh-CN') : '待服务器核算';
});

let disposed = false, listVersion = 0, detailVersion = 0, sessionVersion = 0;

function userPath(id: string) {
  return `/api/admin/v1/users/${encodeURIComponent(id)}`;
}

async function load() {
  if (saving.value) return;
  const version = ++listVersion;
  loading.value = true;
  loadError.value = '';
  try {
    const values = await api.get<UserRow[]>('/api/admin/v1/users', { q: search.value, status: status.value });
    if (disposed || version !== listVersion) return;
    rows.value = values;
    loaded.value = true;
    page.value = Math.min(page.value, pages.value);
    selectedIDs.value = selectedIDs.value.filter(id => values.some(row => row.user.id === id && row.user.status !== 'deleted'));
  } catch (failure) {
    if (!disposed && version === listVersion) loadError.value = formatApiError(failure);
  } finally {
    if (version === listVersion) loading.value = false;
  }
}

function submitSearch() {
  if (saving.value) return;
  search.value = query.value.trim();
  page.value = 1;
  selectedIDs.value = [];
  rows.value = [];
  loaded.value = false;
  void load();
}

function resetSearch() {
  query.value = '';
  if (status.value === 'all') submitSearch();
  else status.value = 'all';
}

function clearSelection() {
  selectedIDs.value = [];
  tableRegion.value?.focus({ preventScroll: true });
}

function toggleSelection(row: UserRow) {
  if (saving.value || !canWrite.value || row.user.status === 'deleted') return;
  const id = row.user.id;
  if (selectedIDs.value.includes(id)) selectedIDs.value = selectedIDs.value.filter(value => value !== id);
  else if (!atLimit.value) selectedIDs.value.push(id);
}

function toggleAll() {
  if (saving.value || !canWrite.value) return;
  selectedIDs.value = allVisibleSelected.value || atLimit.value
    ? selectedIDs.value.filter(id => !pageIDs.value.includes(id))
    : [...new Set([...selectedIDs.value, ...pageIDs.value])].slice(0, selectionLimit);
}

async function loadDetail(id = selectedID.value) {
  const version = ++detailVersion;
  detailLoading.value = true;
  detailError.value = '';
  try {
    const value = await api.get<UserRow>(userPath(id));
    if (!disposed && version === detailVersion && selectedID.value === id) selected.value = value;
  } catch (failure) {
    if (!disposed && version === detailVersion) detailError.value = formatApiError(failure);
  } finally {
    if (version === detailVersion) detailLoading.value = false;
  }
}

async function loadSessions(id = selectedID.value) {
  const version = ++sessionVersion;
  sessionsLoading.value = true;
  sessionsError.value = '';
  try {
    const value = await api.get<{ sessions: UserSession[] }>(`${userPath(id)}/sessions`);
    if (!disposed && version === sessionVersion && selectedID.value === id) sessions.value = value.sessions;
  } catch (failure) {
    if (!disposed && version === sessionVersion) sessionsError.value = formatApiError(failure);
  } finally {
    if (version === sessionVersion) sessionsLoading.value = false;
  }
}

async function openDetail(row: UserRow) {
  if (saving.value || checking.value) return;
  selectedID.value = row.user.id;
  selected.value = null;
  sessions.value = [];
  actionMessage.value = '';
  detailOpen.value = true;
  await Promise.all([loadDetail(row.user.id), loadSessions(row.user.id)]);
}

function closeDetail() {
  if (saving.value || checking.value) return;
  detailOpen.value = false;
  detailVersion++;
  sessionVersion++;
  detailLoading.value = false;
  sessionsLoading.value = false;
}

function openAction(kind: Action, row?: UserRow, next?: string) {
  if (saving.value || checking.value || !canWrite.value || needsCheck.value) return;
  const accounts = row ? [row] : rows.value.filter(item => selectedIDs.value.includes(item.user.id));
  if (!accounts.length) return;
  targets.value = accounts.map(({ user }) => ({ id: user.id, name: user.nickname, status: user.status }));
  target.value = row || null;
  action.value = kind;
  Object.assign(form, { reason: '', amount: '', minutes: 60, status: next || (row?.user.status === 'active' ? 'disabled' : 'active') });
  actionError.value = '';
  actionMessage.value = '';
  pendingRequestId.value = '';
  batchResult.value = null;
  serverRows.value = [];
  serverSessions.value = null;
  checked.value = false;
  reviewed.value = false;
  attempted.value = false;
  actionOpen.value = true;
}

function editAction() {
  reviewed.value = false;
  actionError.value = '';
}

async function inspectAction() {
  if (saving.value || checking.value || !needsCheck.value) return;
  checking.value = true;
  checked.value = false;
  actionError.value = '';
  serverRows.value = [];
  serverSessions.value = null;
  try {
    const values = await Promise.all(targetIDs.value.map(id => api.get<UserRow>(userPath(id))));
    if (disposed) return;
    serverRows.value = values;
    if (action.value === 'revoke') {
      const response = await api.get<{ sessions: UserSession[] }>(`${userPath(targetIDs.value[0])}/sessions`);
      if (disposed) return;
      serverSessions.value = response.sessions;
    }
    checked.value = true;
  } catch (failure) {
    if (!disposed) actionError.value = `状态查询失败：${formatApiError(failure)}`;
  } finally {
    checking.value = false;
  }
}

function acceptInspection() {
  if (!needsCheck.value || !checked.value || checking.value) return;
  const inspected = new Map(serverRows.value.map(row => [row.user.id, row]));
  rows.value = rows.value.map(row => inspected.get(row.user.id) ?? row);
  const current = inspected.get(selectedID.value);
  if (detailOpen.value && current) {
    // 较早打开的详情或会话请求可能晚于本次核对返回。
    detailVersion++;
    detailLoading.value = false;
    selected.value = current;
    detailError.value = '';
    if (serverSessions.value) {
      sessionVersion++;
      sessionsLoading.value = false;
      sessions.value = serverSessions.value;
      sessionsError.value = '';
    } else if (action.value === 'status' || action.value === 'bulk') {
      void loadSessions();
    }
  }
  needsCheck.value = false;
  actionOpen.value = false;
  actionMessage.value = '已更新服务器状态。需要继续处置时，请重新选择动作和原因。';
}

function updateRow(id: string, change: Pick<UserRow, 'user'> | Pick<UserRow, 'account'>) {
  rows.value = rows.value.map(row => row.user.id === id ? { ...row, ...change } : row);
  if (selected.value?.user.id === id) selected.value = { ...selected.value, ...change };
}

async function saveAction() {
  if (!actionOpen.value || saving.value || checking.value || needsCheck.value || batchResult.value || !canWrite.value || !targetIDs.value.length) return;
  attempted.value = true;
  if (numberError.value || invalidReason.value || !reviewed.value) {
    const field = numberError.value ? numberInput.value : reasonInput.value;
    field?.focus();
    return;
  }
  const kind = action.value, ids = [...targetIDs.value], snapshot = { ...form, reason: form.reason.trim() };
  const path = userPath(ids[0]);
  saving.value = true;
  actionError.value = '';
  actionMessage.value = '';
  listVersion++;
  loading.value = false;
  try {
    if (kind === 'bulk') {
      const result = await api.post<BatchResult>('/api/admin/v1/users/batch/status', { userIds: ids, status: snapshot.status, reason: snapshot.reason });
      if (disposed) return;
      batchResult.value = result;
      selectedIDs.value = [];
      actionMessage.value = `批量执行完成：成功 ${result.succeeded}，失败 ${result.failed}。`;
    } else if (kind === 'points') {
      const account = await api.post<Account>(`${path}/points`, { amount: snapshot.amount, reason: snapshot.reason });
      if (disposed) return;
      updateRow(ids[0], { account });
      actionMessage.value = `已调整 ${targets.value[0].name} 的积分，可用余额为 ${account.balance}。`;
    } else if (kind === 'revoke') {
      const result = await api.post<{ revoked: number }>(`${path}/sessions/revoke`, { reason: snapshot.reason });
      if (disposed) return;
      if (selectedID.value === ids[0]) sessions.value = [];
      actionMessage.value = `已退出 ${result.revoked} 个会话。`;
    } else {
      let user: User;
      if (kind === 'status') {
        user = await api.patch<User>(`${path}/status`, { status: snapshot.status, reason: snapshot.reason });
      } else if (kind === 'limit') {
        user = await api.post<User>(`${path}/rate-limit`, { minutes: snapshot.minutes, reason: snapshot.reason });
      } else {
        user = await api.post<User>(`${path}/rate-limit/clear`, { reason: snapshot.reason });
      }
      if (disposed) return;
      updateRow(ids[0], { user });
      actionMessage.value = `${user.nickname}：${actionTitle.value}已完成。`;
    }
    if (kind !== 'bulk') actionOpen.value = false;
  } catch (failure) {
    if (disposed) return;
    needsCheck.value = !(failure instanceof ApiError) || failure.commitUnconfirmed || failure.status >= 500;
    if (needsCheck.value) pendingRequestId.value = failure instanceof ApiError ? failure.requestId || '' : '';
    else actionError.value = formatApiError(failure);
    return;
  } finally {
    saving.value = false;
  }
  await Promise.all([load(), ...(detailOpen.value ? [loadDetail(), loadSessions()] : [])]);
}

function date(value?: string) {
  if (!value || value.startsWith('0001-') || !Number.isFinite(Date.parse(value))) return '暂无记录';
  return new Date(value).toLocaleString('zh-CN');
}

function maskPhone(value: string) {
  return value.length === 11 ? value.slice(0, 3) + '****' + value.slice(-4) : value || '未绑定手机号';
}

function planName(row: UserRow) {
  return row.subscription?.planName || row.plan?.name || '免费版';
}

function limited(row: UserRow) {
  return !!row.user.rateLimitedUntil && Date.parse(row.user.rateLimitedUntil) > Date.now();
}

watch(status, submitSearch);
watch(actionError, message => {
  if (message) errorNotice.value?.focus();
}, { flush: 'post' });
onBeforeRouteLeave(() => !saving.value && !checking.value);
onMounted(load);
onBeforeUnmount(() => {
  disposed = true;
  listVersion++;
  detailVersion++;
  sessionVersion++;
});
</script>

<template>
  <div class="console-users">
    <header class="admin-page-head">
      <h2>用户管理</h2>
      <button class="admin-secondary" :disabled="loading || saving" @click="load">
        <AdminIcon name="refresh" :size="17" />{{ loading ? '刷新中…' : '刷新列表' }}
      </button>
    </header>

    <div v-if="actionMessage && !detailOpen && !actionOpen" class="console-message" role="status">{{ actionMessage }}</div>
    <div v-if="needsCheck && !detailOpen && !actionOpen" class="console-error" role="alert">
      <span>{{ pendingNotice }}</span>
      <button @click="actionOpen = true">查询与核对</button>
    </div>

    <section class="admin-panel users-directory" aria-label="用户列表">
      <form class="console-filters" role="search" @submit.prevent="submitSearch">
        <label>
          用户搜索
          <input
            v-model="query" type="search" maxlength="100" placeholder="昵称、手机号或用户 ID"
            :disabled="saving" @keydown.enter="($event.isComposing) && $event.preventDefault()"
          />
        </label>
        <label>
          账号状态
          <select v-model="status" :disabled="saving">
            <option value="all">全部</option>
            <option v-for="(label, key) in statusLabels" :key="key" :value="key">{{ label }}</option>
          </select>
        </label>
        <button class="admin-primary" type="submit" :disabled="saving"><AdminIcon name="search" :size="17" />搜索</button>
        <button class="admin-secondary" type="button" :disabled="saving || (!query && !search && status === 'all')" @click="resetSearch">重置</button>
      </form>

      <div v-if="loadError" class="console-error" role="alert">
        <span>{{ loaded ? '刷新失败，仍显示上次读取的结果。' : '用户列表读取失败。' }}{{ loadError }}</span>
        <button :disabled="loading || saving" @click="load">重新加载</button>
      </div>
      <div v-if="loaded && visibleRows.length" class="users-results">
        <span role="status">{{ loading ? '正在更新列表…' : `匹配 ${rows.length} 位，列表每页 ${pageSize} 位` }}</span>
        <span v-if="!canWrite">只读</span>
        <span v-else-if="pages > 1">第 {{ page }} / {{ pages }} 页</span>
      </div>
      <div v-if="canWrite && selectedIDs.length" ref="selectionBar" class="console-selection">
        <span role="status">已选 <strong>{{ selectedIDs.length }}</strong> 位（最多 {{ selectionLimit }} 位）</span>
        <button class="admin-secondary small" :disabled="saving || needsCheck" @click="openAction('bulk', undefined, 'active')">批量恢复</button>
        <button class="admin-secondary small danger" :disabled="saving || needsCheck" @click="openAction('bulk', undefined, 'disabled')">批量停用</button>
        <button class="admin-text-btn" :disabled="saving" @click="clearSelection">取消选择</button>
      </div>

      <div v-if="loading && !loaded" class="console-empty" role="status">读取用户列表…</div>
      <div
        v-else-if="visibleRows.length" ref="tableRegion" class="console-table-wrap"
        tabindex="0" role="region" aria-label="用户账号列表"
        :style="{ '--selection-height': selectionHeight + 'px' }"
      >
        <table class="admin-table console-user-table" aria-label="用户账号" :aria-busy="loading">
          <thead>
            <tr>
              <th scope="col">
                <div class="users-identity">
                  <label v-if="canWrite" class="users-select">
                    <input
                      type="checkbox" aria-label="选择本页用户" :checked="allVisibleSelected"
                      :indeterminate="pageSelected > 0 && !allVisibleSelected"
                      :disabled="saving || !pageIDs.length || (atLimit && !pageSelected)" @change="toggleAll"
                    />
                    <span class="compact-label">选择本页用户</span>
                  </label>
                  <span class="column-label">用户</span>
                </div>
              </th>
              <th scope="col" class="state-column">角色 / 状态</th>
              <th scope="col" class="credit-column">积分 / 会员</th>
              <th scope="col" class="work-column">作品</th>
              <th scope="col" class="login-column">最近登录</th>
              <th scope="col" class="actions-column" :class="{ 'read-only': !canWrite }">操作</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="row in visibleRows" :key="row.user.id" :class="{ 'is-selected': canWrite && selectedIDs.includes(row.user.id) }">
              <td class="identity-cell">
                <div class="users-identity">
                  <label v-if="canWrite" class="users-select">
                    <input
                      type="checkbox" :aria-label="`选择${row.user.nickname}`" :checked="selectedIDs.includes(row.user.id)"
                      :disabled="saving || row.user.status === 'deleted' || (atLimit && !selectedIDs.includes(row.user.id))"
                      @change="toggleSelection(row)"
                    />
                  </label>
                  <div class="users-caption">
                    <button class="console-user-name" @click="openDetail(row)">{{ row.user.nickname || row.user.id }}</button>
                    <small>{{ maskPhone(row.user.phone) }}</small>
                    <code>{{ row.user.id }}</code>
                  </div>
                </div>
              </td>
              <td class="state-cell">
                <div class="users-state">
                  <span class="admin-status" :class="row.user.status">{{ statusLabels[row.user.status] || row.user.status }}</span>
                  <span>{{ roleLabels[row.user.role] || row.user.role }}</span>
                </div>
                <small v-if="row.user.minor">未成年人账号</small>
                <small v-if="limited(row)" class="users-limit">限制至 {{ date(row.user.rateLimitedUntil) }}</small>
              </td>
              <td>
                <strong>{{ row.account.balance.toLocaleString('zh-CN') }}</strong> 积分
                <small>{{ planName(row) }}</small>
              </td>
              <td>
                <strong>{{ row.workCount }}</strong><span class="compact-label"> 作品</span>
                <small>{{ row.publishedWorks }} 已发布</small>
              </td>
              <td class="login-cell">
                <small class="compact-label">最近登录</small>
                {{ date(row.user.lastLoginAt) }}
              </td>
              <td class="actions-cell">
                <div class="console-user-actions">
                  <button class="admin-text-btn" @click="openDetail(row)">详情</button>
                  <template v-if="canWrite">
                    <button class="admin-text-btn" :disabled="saving || needsCheck" @click="openAction('points', row)">积分</button>
                    <button class="admin-text-btn" :disabled="saving || needsCheck" @click="openAction('limit', row)">限制创作</button>
                    <button
                      v-if="row.user.status !== 'deleted'" class="admin-text-btn" :class="{ danger: row.user.status === 'active' }"
                      :disabled="saving || needsCheck" @click="openAction('status', row)"
                    >{{ row.user.status === 'active' ? '停用' : '恢复' }}</button>
                  </template>
                </div>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
      <div v-else-if="!loadError" class="console-empty users-empty" aria-live="polite">
        <AdminIcon :name="search || status !== 'all' ? 'search' : 'users'" :size="28" />
        <template v-if="search || status !== 'all'">
          <strong>没有匹配用户，请调整搜索条件。</strong>
          <button class="admin-secondary" @click="resetSearch">清除筛选</button>
        </template>
        <strong v-else>暂无用户</strong>
      </div>
      <nav v-if="pages > 1" class="console-pagination" aria-label="用户分页">
        <button class="admin-secondary small" :disabled="page <= 1" @click="changePage(page - 1)"><AdminIcon name="chevron-left" :size="16" />上一页</button>
        <span aria-live="polite">{{ page }} / {{ pages }}</span>
        <button class="admin-secondary small" :disabled="page >= pages" @click="changePage(page + 1)">下一页<AdminIcon name="chevron-right" :size="16" /></button>
      </nav>
    </section>

    <AdminModal :open="detailOpen" title="用户详情" width="820px" :busy="saving || checking" @close="closeDetail">
      <div class="console-detail">
        <div v-if="actionMessage && !actionOpen" class="console-message" role="status">{{ actionMessage }}</div>
        <div v-if="needsCheck && !actionOpen" class="console-error" role="alert">
          <span>{{ pendingNotice }}</span>
          <button @click="actionOpen = true">查询与核对</button>
        </div>
        <div v-if="detailError" class="console-error" role="alert">
          <span>用户资料读取失败。{{ detailError }}</span>
          <button @click="loadDetail()">重试详情</button>
        </div>
        <p v-if="detailLoading" role="status">正在读取用户资料…</p>
        <template v-if="selected">
          <div class="users-profile">
            <div class="users-state">
              <h3>{{ selected.user.nickname || selected.user.id }}</h3>
              <span class="admin-status" :class="selected.user.status">{{ statusLabels[selected.user.status] || selected.user.status }}</span>
              <span v-if="selected.user.minor">未成年人账号</span>
            </div>
            <p>{{ maskPhone(selected.user.phone) }} <code>{{ selected.user.id }}</code></p>
          </div>
          <div v-if="limited(selected)" class="users-restriction">
            <strong>创作限制至 {{ date(selected.user.rateLimitedUntil) }}</strong>
            <p v-if="selected.user.rateLimitReason">{{ selected.user.rateLimitReason }}</p>
          </div>
          <div class="console-detail-stats">
            <div><span>可用积分</span><strong>{{ selected.account.balance.toLocaleString('zh-CN') }}</strong></div>
            <div><span>冻结积分</span><strong>{{ selected.account.held.toLocaleString('zh-CN') }}</strong></div>
            <div><span>累计获得</span><strong>{{ selected.account.lifetimeEarned.toLocaleString('zh-CN') }}</strong></div>
            <div><span>累计消耗</span><strong>{{ selected.account.lifetimeSpent.toLocaleString('zh-CN') }}</strong></div>
          </div>
          <dl>
            <div><dt>会员</dt><dd>{{ planName(selected) }}<small v-if="selected.subscription">到期 {{ date(selected.subscription.expiresAt) }}</small></dd></div>
            <div><dt>作品</dt><dd>{{ selected.workCount }} 个，{{ selected.publishedWorks }} 个已发布</dd></div>
            <div><dt>所属机构</dt><dd>{{ selected.user.organizationId || '个人账号' }}</dd></div>
            <div><dt>儿童模式</dt><dd>{{ selected.user.kidMode ? '已开启' : '未开启' }}</dd></div>
            <div><dt>邀请码</dt><dd>{{ selected.user.inviteCode || '未设置' }}</dd></div>
            <div><dt>账号角色</dt><dd>{{ roleLabels[selected.user.role] || selected.user.role }}</dd></div>
            <div><dt>注册时间</dt><dd>{{ date(selected.user.createdAt) }}</dd></div>
            <div><dt>最近登录</dt><dd>{{ date(selected.user.lastLoginAt) }}</dd></div>
          </dl>
        </template>

        <div class="console-section-heading">
          <h3>登录会话<span v-if="!sessionsLoading && !sessionsError">（{{ sessions.length }}）</span></h3>
          <button class="admin-secondary small" :disabled="sessionsLoading || saving" @click="loadSessions()">
            <AdminIcon name="refresh" :size="16" />刷新会话
          </button>
        </div>
        <div v-if="sessionsError" class="console-error" role="alert">会话读取失败。{{ sessionsError }}</div>
        <p v-else-if="sessionsLoading" role="status">正在读取会话…</p>
        <div v-else class="console-sessions">
          <article v-for="item in sessions" :key="item.id">
            <strong>{{ item.device || '未记录设备' }}</strong>
            <span>最近活跃 {{ date(item.lastActive) }}</span>
            <span>{{ item.ip || '未记录 IP' }}{{ item.location ? ' · ' + item.location : '' }}</span>
            <code>{{ item.userAgent || '未记录浏览器信息' }}</code>
          </article>
          <p v-if="!sessions.length">当前没有有效会话。</p>
        </div>
      </div>
      <template #footer>
        <button class="admin-secondary" :disabled="saving || checking" @click="closeDetail">关闭</button>
        <template v-if="selected && canWrite">
          <button class="admin-secondary" :disabled="saving || needsCheck" @click="openAction('revoke', selected)">强制下线</button>
          <button v-if="limited(selected)" class="admin-secondary" :disabled="saving || needsCheck" @click="openAction('clear-limit', selected)">解除限制</button>
          <button v-else class="admin-secondary" :disabled="saving || needsCheck" @click="openAction('limit', selected)">限制创作</button>
          <button class="admin-primary" :disabled="saving || needsCheck" @click="openAction('points', selected)">调整积分</button>
        </template>
      </template>
    </AdminModal>

    <AdminModal :open="actionOpen" :title="actionTitle" width="640px" :busy="saving || checking" @close="actionOpen = false">
      <div class="console-action">
        <section class="console-targets">
          <strong>受影响账号（{{ targets.length }} 位）</strong>
          <ul>
            <li v-for="item in targets" :key="item.id">
              <strong>{{ item.name }}</strong>
              <code>{{ item.id }}</code>
              <span>{{ statusLabels[item.status] || item.status }}</span>
            </li>
          </ul>
        </section>

        <template v-if="needsCheck">
          <div class="console-reconcile">
            <strong role="alert">操作结果尚未确认，请先查询受影响账号状态。</strong>
            <p v-if="action === 'points'">提交前余额 {{ target?.account.balance }}，本次调整 {{ Number(form.amount) > 0 ? '+' : '' }}{{ form.amount }} 积分。余额可能包含其他交易，请同时核对积分账本，避免重复调整。</p>
            <p v-if="action === 'limit'">提交的限制时长为 {{ form.minutes }} 分钟。</p>
            <p>操作原因：{{ form.reason.trim() }}</p>
            <p v-if="pendingRequestId">请求 ID：<code>{{ pendingRequestId }}</code></p>
            <RouterLink v-if="action === 'points' && session.can('billing.read')" to="/billing" target="_blank" rel="noopener">查看积分账本 <AdminIcon name="external" :size="15" /></RouterLink>
            <button class="admin-secondary" :disabled="checking" @click="inspectAction">{{ checking ? '查询中…' : '查询受影响账号' }}</button>
          </div>
          <section v-if="checked" class="users-inspection" role="status">
            <h3>当前服务器记录</h3>
            <article v-for="row in serverRows" :key="row.user.id">
              <strong>{{ row.user.nickname }}</strong> <code>{{ row.user.id }}</code>
              <p>状态：{{ statusLabels[row.user.status] || row.user.status }} · 可用积分 {{ row.account.balance }} · 冻结 {{ row.account.held }}</p>
              <p>创作限制：{{ limited(row) ? '至 ' + date(row.user.rateLimitedUntil) : '无限制' }}</p>
            </article>
            <p v-if="serverSessions !== null">当前有效会话：{{ serverSessions.length }}</p>
          </section>
        </template>
        <section v-else-if="batchResult" class="users-batch" role="status">
          <strong>{{ actionMessage }}</strong>
          <ul v-if="batchResult.errors.length">
            <li v-for="(error, index) in batchResult.errors" :key="index">{{ error }}</li>
          </ul>
        </section>
        <fieldset v-else-if="canWrite" class="console-fields" :disabled="saving">
          <div v-if="action === 'points'" class="users-points">
            <label class="admin-field">
              <span>调整积分</span>
              <input
                ref="numberInput" v-model.number="form.amount" type="number" step="1" placeholder="输入正数或负数"
                required :aria-describedby="attempted && numberError ? 'users-number-error' : 'users-points-hint'"
                :aria-invalid="attempted && !!numberError" @input="editAction"
              />
            </label>
            <div><small>当前可用</small><strong>{{ target?.account.balance.toLocaleString('zh-CN') }}</strong></div>
            <div aria-live="polite"><small>预计可用</small><strong>{{ estimatedBalance }}</strong></div>
            <p id="users-points-hint" class="console-help">正数增加、负数扣减。以服务器校验后的余额为准，提交后记入积分账本和审计。</p>
          </div>
          <template v-else-if="action === 'limit' || action === 'clear-limit'">
            <div v-if="target && limited(target)" class="users-restriction">
              <strong>当前限制至 {{ date(target.user.rateLimitedUntil) }}</strong>
              <p v-if="target.user.rateLimitReason">{{ target.user.rateLimitReason }}</p>
            </div>
            <label v-if="action === 'limit'" class="admin-field">
              <span>限制时长（分钟，最多 30 天）</span>
              <input
                ref="numberInput" v-model.number="form.minutes" type="number" min="1" max="43200" step="1"
                required :aria-describedby="attempted && numberError ? 'users-number-error' : 'users-limit-hint'"
                :aria-invalid="attempted && !!numberError" @input="editAction"
              />
            </label>
            <p id="users-limit-hint" class="console-help">
              {{ action === 'limit' ? '从确认时起暂停生成、上传和导出，期间仍可阅读。到期自动解除限制。' : '确认后立即解除当前创作限制。' }}
              操作原因将通知用户。
            </p>
          </template>
          <p v-else-if="action === 'revoke'" class="console-help">退出该用户当前所有登录设备，用户需重新登录。</p>
          <p v-else class="console-help">{{ form.status === 'disabled' ? '停用后，账号的所有登录会话将立即失效。' : '恢复后，用户需重新登录才能使用账号。' }}</p>
          <p v-if="attempted && numberError" id="users-number-error" class="users-field-error" role="alert">{{ numberError }}</p>
          <label class="admin-field">
            <span>操作原因 <small aria-hidden="true">{{ reasonLength }} / 200</small></span>
            <textarea
              ref="reasonInput" v-model="form.reason" maxlength="200" rows="3" placeholder="说明处置或调整依据"
              required :aria-invalid="attempted && invalidReason" :aria-describedby="attempted && invalidReason ? 'users-reason-error' : undefined"
              @input="editAction"
            />
          </label>
          <p v-if="attempted && invalidReason" id="users-reason-error" class="users-field-error" role="alert">请填写 1–200 字的操作原因。</p>
          <label class="console-check">
            <input v-model="reviewed" type="checkbox" />
            <span>已核对上述账号、操作内容和原因，确认执行。</span>
          </label>
        </fieldset>
        <p v-else class="console-error" role="alert">当前账号仅可查看用户信息。</p>
        <div v-if="actionError" ref="errorNotice" class="console-error" role="alert" tabindex="-1">{{ actionError }}</div>
      </div>
      <template #footer>
        <button class="admin-secondary" :disabled="saving || checking" @click="actionOpen = false">关闭</button>
        <button v-if="needsCheck" class="admin-primary" :disabled="!checked || checking" @click="acceptInspection">已核对，更新显示并关闭</button>
        <button v-else-if="!batchResult && canWrite" class="admin-primary" :class="{ danger: destructive }" :disabled="saving || !reviewed" @click="saveAction">
          {{ saving ? '处理中…' : '确认执行' }}
        </button>
      </template>
    </AdminModal>
  </div>
</template>

<style scoped>
.console-users { container: users / inline-size; min-width: 0; }
.console-users .admin-page-head { align-items: center; margin-bottom: 18px; }
.console-users .console-filters {
  display: grid;
  grid-template-columns: minmax(0, 1fr) minmax(142px, 22%) auto auto;
  gap: 12px;
  margin: 0;
  padding: var(--a-panel-space) var(--a-panel-space) 12px;
}
.users-results, .console-selection, .console-pagination {
  padding: 12px var(--a-panel-space);
  font-size: 13px;
}
.users-results {
  display: flex;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: 8px;
  padding-top: 0;
  color: var(--a-muted);
}
.console-selection {
  position: sticky;
  top: var(--admin-bar-height);
  z-index: 2;
  gap: 4px 10px;
  padding-block: 8px;
  border-radius: 0;
  border-bottom: 1px solid var(--a-line);
}
.console-selection span { margin-right: auto; }
.console-selection strong, .users-inspection h3 { color: var(--a-violet); }
.console-table-wrap,
.console-table-wrap :is(button, input) {
  scroll-margin-top: calc(var(--admin-bar-height) + var(--selection-height) + 8px);
}
.console-table-wrap:focus-visible { outline-offset: -2px; }
.users-directory .console-error { margin: 6px var(--a-panel-space) 16px; }
.console-pagination { border-top: 1px solid var(--a-line); }
.console-pagination span { min-width: 58px; text-align: center; }
.users-empty { display: grid; justify-items: center; gap: 14px; padding-block: 54px; }
.users-empty strong { color: var(--a-ink); font-weight: 500; }

.console-user-table { table-layout: fixed; min-width: 0; }
.console-user-table :is(td, th) { padding: 12px 10px; }
.console-user-table :is(td, th):first-child { padding-left: 16px; }
.console-user-table :is(td, th):last-child { padding-right: 16px; }
.state-column, .login-column { width: 15%; }
.credit-column { width: 14%; }
.work-column { width: 10%; }
.actions-column { width: 242px; }
.actions-column.read-only { width: 92px; }
.console-user-table tbody tr.is-selected { background: var(--a-violet-soft); }
.users-identity, .users-select, .users-state { display: flex; align-items: center; gap: 8px; }
.users-caption { display: flex; flex-wrap: wrap; align-items: baseline; min-width: 0; gap: 1px 10px; }
.users-caption code { flex-basis: 100%; }
.users-select { flex: none; justify-content: center; min-width: 32px; min-height: 32px; cursor: pointer; }
.console-user-name {
  max-width: 100%;
  padding: 2px 0;
  border: 0;
  background: transparent;
  color: var(--a-ink);
  font-size: 15px;
  line-height: 1.5;
  font-weight: 600;
  text-align: left;
  overflow-wrap: anywhere;
}
.console-user-name:hover { color: var(--a-violet); text-decoration: underline; text-underline-offset: 3px; }
.login-cell { font-size: 13px; }
.users-state { flex-wrap: wrap; gap: 5px 9px; font-size: 13px; }
.users-state .admin-status { gap: 6px; padding: 3px 8px; }
.users-state .admin-status::before { content: ""; flex: none; width: 6px; height: 6px; border-radius: 50%; background: currentColor; }
.users-limit, .users-restriction { color: var(--a-amber); }
.console-user-actions { display: flex; flex-wrap: wrap; gap: 4px; }
.console-user-actions button { min-height: 36px; padding: 6px 8px; border-radius: var(--a-control-radius); }
.console-user-actions button:first-child { font-weight: 600; background: var(--a-violet-soft); }
.console-user-actions button:first-child:hover { color: white; background: var(--a-violet); }
.compact-label { display: none; }

.console-detail, .console-action { overflow-wrap: anywhere; }
.console-detail :is(p, dl, h3, dd), .console-action p { margin: 0; }
.console-detail > :is(.console-message, .console-error) { margin-bottom: 14px; }
.console-detail h3 { font-size: 17px; }
.users-profile h3 { font-size: 20px; }
.users-profile p { display: flex; flex-wrap: wrap; align-items: center; gap: 4px 16px; margin-top: 6px; color: var(--a-muted); }
.users-profile code, .users-inspection code { color: var(--a-muted); font-size: 12px; }
.users-restriction { padding: 10px 14px; border-radius: var(--a-control-radius); background: var(--a-amber-soft); }
.users-profile + .users-restriction { margin-top: 14px; }
.console-detail-stats {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: 12px;
  padding: 16px 18px;
  margin: 18px 0;
  border-radius: 14px;
  background: var(--a-paper);
}
.console-detail-stats > div { display: grid; gap: 2px; }
.console-detail-stats span, .console-detail dt { color: var(--a-muted); font-size: 13px; }
.console-detail-stats strong { font-size: 21px; line-height: 1.5; }
.console-detail-stats > div:first-child strong { color: var(--a-violet); }
.console-detail dl { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 12px 24px; }
.console-detail dl > div { display: grid; grid-template-columns: 64px minmax(0, 1fr); gap: 8px; }
.console-detail dd small { display: block; color: var(--a-muted); }
.console-section-heading {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  margin-top: 20px;
  padding-top: 16px;
  border-top: 1px solid var(--a-line);
}
.console-section-heading h3 span { color: var(--a-muted); font-size: 14px; font-weight: 400; }
.console-section-heading + :is(p, .console-error), .console-sessions > p { margin: 12px 0 0; }
.console-sessions > p { color: var(--a-muted); }
.console-sessions article {
  display: grid;
  grid-template-columns: minmax(0, 1fr) auto;
  gap: 3px 12px;
  padding-block: 12px;
  border-bottom: 1px solid var(--a-line);
}
.console-sessions :is(span, code), .console-targets code { font-size: 12px; color: var(--a-muted); }
.console-sessions article:last-child { border: 0; }
.console-sessions article > :nth-child(n+3) { grid-column: 1 / -1; }

.console-action { display: grid; grid-template-columns: minmax(0, 1fr); gap: 16px; line-height: 1.75; }
.console-targets { padding: 14px 16px; border-radius: 12px; background: var(--a-paper); }
.console-targets > strong, .users-points small { color: var(--a-muted); font-size: 13px; font-weight: 400; }
.console-targets ul { max-height: 160px; overflow-y: auto; padding: 0; margin: 6px 0 0; overscroll-behavior: contain; }
.console-targets li { display: flex; flex-wrap: wrap; align-items: center; gap: 2px 12px; }
.console-targets li + li { margin-top: 6px; padding-top: 6px; border-top: 1px solid var(--a-line); }
.console-targets li > span { font-size: 13px; margin-left: auto; }
.console-action .console-check { padding-block: 12px 2px; border-top: 1px solid var(--a-line); }
.console-action .users-field-error { margin-top: -10px; color: var(--a-rose); font-size: 13px; }
.users-points { display: grid; grid-template-columns: minmax(0, 1.4fr) repeat(2, minmax(0, 1fr)); gap: 10px 18px; }
.users-points > div { display: grid; align-content: start; gap: 6px; }
.users-points strong { display: flex; align-items: center; min-height: 42px; font-size: 18px; }
.users-points > div:last-of-type strong { color: var(--a-violet); }
.users-points p { grid-column: 1 / -1; }
.console-reconcile a { display: inline-flex; align-items: center; gap: 6px; justify-self: start; }
.users-inspection h3 { margin: 0; font-size: 15px; }
.users-inspection article { padding-block: 10px; border-bottom: 1px solid var(--a-line); }
.users-batch ul { margin: 12px 0 0; padding-left: 20px; color: var(--a-rose); }

@container users (max-width: 950px) {
  .actions-column { width: 154px; }
  .console-user-actions { display: grid; grid-template-columns: auto auto; }
  .console-user-table :is(th, td) { padding-inline: 7px; }
  .console-user-table :is(th, td):first-child { padding-left: 10px; }
  .console-user-table :is(th, td):last-child { padding-right: 10px; }
  .users-identity { gap: 5px; }
}

@container users (max-width: 670px) {
  .console-users .console-filters { grid-template-columns: minmax(0, 1fr) auto auto; gap: 10px; }
  .console-filters label:first-child { grid-column: 1 / -1; }
  .console-user-table, .console-user-table :is(thead, tbody, thead tr, th:first-child) { display: block; }
  .console-user-table th:not(:first-child), .column-label, .console-user-table thead:has(.read-only) { display: none; }
  .compact-label { display: inline; }
  .login-cell .compact-label { display: block; margin: 0; }
  .console-user-table th:first-child { padding: 5px 14px; }
  .console-user-table tbody tr {
    display: grid;
    grid-template-columns: repeat(3, minmax(0, 1fr));
    align-items: start;
    gap: 12px 10px;
    padding: 15px 14px;
  }
  .console-user-table tbody tr td { padding: 0; }
  .identity-cell { grid-column: span 2; }
  .users-identity { align-items: start; }
  .users-select { min-width: 26px; min-height: 30px; justify-content: start; }
  .actions-cell { grid-column: 1 / -1; }
  .console-user-actions { display: flex; }
  .console-user-actions button { flex: 1 0 auto; min-height: 40px; }
  .console-pagination { justify-content: center; padding-inline: 8px; }
}

@container users (max-width: 480px) {
  .console-selection span { flex-basis: 100%; }
}

@media (max-height: 480px) {
  .console-selection { padding-block: 5px; }
}

@media (max-width: 650px) {
  .console-detail dl, .console-sessions article { grid-template-columns: minmax(0, 1fr); }
  .console-detail-stats, .users-points { grid-template-columns: repeat(2, minmax(0, 1fr)); }
  .users-points .admin-field { grid-column: 1 / -1; }
  .users-points > div { gap: 0; }
  .users-points strong { min-height: 28px; }
}
</style>
