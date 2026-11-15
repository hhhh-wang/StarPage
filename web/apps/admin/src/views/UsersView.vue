<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, reactive, ref, watch } from 'vue';
import { onBeforeRouteLeave } from 'vue-router';
import { ApiError, formatApiError } from '@starpage/api-client';
import AdminModal from '../components/AdminModal.vue';
import { api } from '../lib/api';
import { useAdminSession } from '../stores/session';
import type { Account, User, UserRow, UserSession } from '../types';
type Action = 'status' | 'points' | 'limit' | 'clear-limit' | 'revoke' | 'bulk';
const session = useAdminSession();
const rows = ref<UserRow[]>([]), loading = ref(false), loaded = ref(false), loadError = ref('');
const query = ref(''), search = ref(''), status = ref('all'), page = ref(1);
const pages = computed(() => Math.max(1, Math.ceil(rows.value.length / 20)));
const visibleRows = computed(() => rows.value.slice((page.value-1)*20, page.value*20));
const selectedIDs = ref<string[]>([]);
const allVisibleSelected = computed(() => !!visibleRows.value.length && visibleRows.value.every(row => selectedIDs.value.includes(row.user.id)));
const detailOpen = ref(false), detailLoading = ref(false), detailError = ref(''), selected = ref<UserRow | null>(null), selectedID = ref('');
const sessions = ref<UserSession[]>([]), sessionsLoading = ref(false), sessionsError = ref('');
const actionOpen = ref(false), action = ref<Action>('status'), target = ref<UserRow | null>(null), targets = ref<Array<{ id: string; name: string }>>([]);
const form = reactive({ reason: '', amount: 0, minutes: 60, status: 'disabled' });
const saving = ref(false), actionError = ref(''), actionMessage = ref(''), needsCheck = ref(false), checking = ref(false), checked = ref(false), reviewed = ref(false);
const serverRows = ref<UserRow[]>([]), serverSessions = ref<number | null>(null);
const blockedIDs = reactive(new Set<string>());
const batchResult = ref<{ requested: number; succeeded: number; failed: number; errors: string[] } | null>(null);
const actionTitle = computed(() => ({ status: form.status === 'disabled' ? '停用账号' : '恢复账号', points: '调整积分', limit: '临时限制创作', 'clear-limit': '解除创作限制', revoke: '退出用户全部会话', bulk: form.status === 'disabled' ? '批量停用账号' : '批量恢复账号' }[action.value]));
const targetIDs = computed(() => targets.value.map(item => item.id));
const affected = computed(() => targets.value.map(item => item.name).join('、'));
let disposed = false, listVersion = 0, detailVersion = 0, sessionVersion = 0;
async function load() {
  if (saving.value) return;
  const version = ++listVersion; loading.value = true; loadError.value = '';
  try { const values = await api.get<UserRow[]>('/api/admin/v1/users', { q: search.value.trim(), status: status.value }); if (disposed || version !== listVersion) return; rows.value = values; loaded.value = true; page.value = Math.min(page.value, pages.value); selectedIDs.value = selectedIDs.value.filter(id => values.some(row => row.user.id === id)); }
  catch (failure) { if (!disposed && version === listVersion) loadError.value = formatApiError(failure); }
  finally { if (version === listVersion) loading.value = false; }
}
function submitSearch() { search.value = query.value.trim(); page.value = 1; selectedIDs.value = []; void load(); }
async function loadDetail(id = selectedID.value) {
  const version = ++detailVersion; detailLoading.value = true; detailError.value = '';
  try { const value = await api.get<UserRow>(`/api/admin/v1/users/${encodeURIComponent(id)}`); if (!disposed && version === detailVersion && selectedID.value === id) selected.value = value; }
  catch (failure) { if (!disposed && version === detailVersion) detailError.value = formatApiError(failure); }
  finally { if (version === detailVersion) detailLoading.value = false; }
}
async function loadSessions(id = selectedID.value) {
  const version = ++sessionVersion; sessionsLoading.value = true; sessionsError.value = '';
  try { const value = await api.get<{ sessions: UserSession[] }>(`/api/admin/v1/users/${encodeURIComponent(id)}/sessions`); if (!disposed && version === sessionVersion && selectedID.value === id) sessions.value = value.sessions; }
  catch (failure) { if (!disposed && version === sessionVersion) sessionsError.value = formatApiError(failure); }
  finally { if (version === sessionVersion) sessionsLoading.value = false; }
}
async function openDetail(row: UserRow) {
  if (saving.value || checking.value) return; selectedID.value = row.user.id; selected.value = null; sessions.value = []; detailOpen.value = true;
  await Promise.all([loadDetail(row.user.id), loadSessions(row.user.id)]);
}
function closeDetail() { if (saving.value) return; detailOpen.value = false; detailVersion++; sessionVersion++; detailLoading.value = false; sessionsLoading.value = false; }
function toggleSelection(row: UserRow) { if (saving.value || !session.can('users.write')) return; selectedIDs.value = selectedIDs.value.includes(row.user.id) ? selectedIDs.value.filter(id => id !== row.user.id) : [...selectedIDs.value,row.user.id].slice(0,100); }
function toggleAll() { if (saving.value || !session.can('users.write')) return; const pageIDs = visibleRows.value.map(row => row.user.id); selectedIDs.value = allVisibleSelected.value ? selectedIDs.value.filter(id => !pageIDs.includes(id)) : [...new Set([...selectedIDs.value, ...pageIDs])].slice(0,100); }
function openAction(kind: Action, row?: UserRow, next?: string) {
  if (saving.value || checking.value || !session.can('users.write')) return;
  if (needsCheck.value) { actionOpen.value = true; return; }
  target.value = row || null; action.value = kind;
  targets.value = row ? [{ id: row.user.id, name: row.user.nickname }] : rows.value.filter(item => selectedIDs.value.includes(item.user.id)).map(item => ({ id: item.user.id, name: item.user.nickname }));
  if (!targets.value.length) return;
  Object.assign(form, { reason: '', amount: 0, minutes: 60, status: next || (row?.user.status === 'active' ? 'disabled' : 'active') });
  actionError.value = ''; actionMessage.value = ''; batchResult.value = null; serverRows.value = []; serverSessions.value = null; checked.value = false; reviewed.value = false; actionOpen.value = true;
}
async function inspectAction() {
  if (saving.value || checking.value) return;
  checking.value = true; checked.value = false; actionError.value = ''; serverRows.value = []; serverSessions.value = null;
  try {
    const values = await Promise.all(targetIDs.value.map(id => api.get<UserRow>(`/api/admin/v1/users/${encodeURIComponent(id)}`)));
    if (disposed) return; serverRows.value = values;
    if (action.value === 'revoke') { const response = await api.get<{ sessions: UserSession[] }>(`/api/admin/v1/users/${encodeURIComponent(targetIDs.value[0])}/sessions`); if (disposed) return; serverSessions.value = response.sessions.length; }
    checked.value = true;
  } catch (failure) { if (!disposed) actionError.value = `状态查询失败：${formatApiError(failure)}`; }
  finally { checking.value = false; }
}
function acceptInspection() {
  if (!checked.value || checking.value) return;
  serverRows.value.forEach(row => { rows.value = rows.value.map(item => item.user.id === row.user.id ? row : item); if (selected.value?.user.id === row.user.id) selected.value = row; });
  targetIDs.value.forEach(id => blockedIDs.delete(id)); needsCheck.value = false; actionOpen.value = false; actionMessage.value = '已更新服务器状态。需要继续处置时，请重新选择动作和原因。';
}
function applyUser(value: User) { rows.value = rows.value.map(row => row.user.id === value.id ? { ...row, user: value } : row); if (selected.value?.user.id === value.id) selected.value = { ...selected.value, user: value }; }
async function saveAction() {
  if (saving.value || checking.value || needsCheck.value || !session.can('users.write') || !targetIDs.value.length) return;
  if (!form.reason.trim() || [...form.reason.trim()].length > 200 || !reviewed.value) { actionError.value = '请填写 1–200 字的操作原因，并确认受影响账号和操作内容。'; return; }
  if (action.value === 'points' && (!Number.isSafeInteger(form.amount) || form.amount === 0)) { actionError.value = '积分调整必须是不为 0 的安全整数。'; return; }
  if (action.value === 'limit' && (!Number.isInteger(form.minutes) || form.minutes < 1 || form.minutes > 43200)) { actionError.value = '限制时长需为 1–43200 分钟的整数。'; return; }
  const kind = action.value, ids = [...targetIDs.value], snapshot = { ...form, reason: form.reason.trim() }, userID = ids[0];
  saving.value = true; actionError.value = ''; actionMessage.value = ''; listVersion++; detailVersion++; sessionVersion++; loading.value = false; detailLoading.value = false; sessionsLoading.value = false;
  try {
    if (kind === 'bulk') {
      batchResult.value = await api.post('/api/admin/v1/users/batch/status', { userIds: ids, status: snapshot.status, reason: snapshot.reason });
      selectedIDs.value = [];
    } else if (kind === 'points') {
      const account = await api.post<Account>(`/api/admin/v1/users/${encodeURIComponent(userID)}/points`, { amount: snapshot.amount, reason: snapshot.reason });
      if (disposed) return;
      rows.value = rows.value.map(row => row.user.id === userID ? { ...row, account } : row); if (selected.value?.user.id === userID) selected.value = { ...selected.value, account };
    } else if (kind === 'revoke') {
      const result = await api.post<{ revoked: number }>(`/api/admin/v1/users/${encodeURIComponent(userID)}/sessions/revoke`, { reason: snapshot.reason });
      if (disposed) return;
      if (selectedID.value === userID) sessions.value = []; actionMessage.value = `已退出 ${result.revoked} 个会话。`;
    } else {
      const path = `/api/admin/v1/users/${encodeURIComponent(userID)}`;
      const value = kind === 'status' ? await api.patch<User>(`${path}/status`, { status: snapshot.status, reason: snapshot.reason }) : await api.post<User>(`${path}/rate-limit${kind === 'clear-limit' ? '/clear' : ''}`, kind === 'limit' ? { minutes: snapshot.minutes, reason: snapshot.reason } : { reason: snapshot.reason });
      if (disposed) return; applyUser(value);
    }
    if (disposed) return;
    actionMessage.value ||= kind === 'bulk' ? `批量执行完成：成功 ${batchResult.value?.succeeded}，失败 ${batchResult.value?.failed}。` : '操作已完成，记录已更新。';
    if (kind !== 'bulk') actionOpen.value = false;
  } catch (failure) {
    if (disposed) return;
    needsCheck.value = !(failure instanceof ApiError) || failure.commitUnconfirmed || failure.status >= 500;
    if (needsCheck.value) ids.forEach(id => blockedIDs.add(id));
    actionError.value = needsCheck.value ? '操作结果尚未确认。请先查询受影响账号状态，积分调整请同时核对账本，避免重复执行。' : formatApiError(failure);
  } finally { saving.value = false; }
  if (!needsCheck.value && !disposed && !actionError.value) { await load(); if (detailOpen.value) await Promise.all([loadDetail(), loadSessions()]); }
}
function date(value?: string) { return value && Number.isFinite(Date.parse(value)) ? new Date(value).toLocaleString('zh-CN') : '—'; }
function roleLabel(value: string) { return ({ user: '用户', member: '会员', teacher: '教师', student: '学生', org_admin: '机构管理员' } as Record<string,string>)[value] || value; }
function maskPhone(value: string) { return value.length === 11 ? value.slice(0,3)+'****'+value.slice(-4) : value; }
function limited(row: UserRow) { return !!row.user.rateLimitedUntil && Date.parse(row.user.rateLimitedUntil) > Date.now(); }
watch(status, () => { page.value = 1; selectedIDs.value = []; void load(); });
onBeforeRouteLeave(() => !saving.value && !checking.value);
onMounted(load);
onBeforeUnmount(() => { disposed = true; listVersion++; detailVersion++; sessionVersion++; });
</script>
<template><div class="console-users"><header class="admin-page-head"><div><p class="admin-eyebrow">IDENTITY & ACCOUNTS</p><h2>用户管理</h2><p>查找账号，查看会员、作品与会话，按权限执行用户处置。</p></div><button class="admin-secondary" :disabled="loading || saving" @click="load">{{ loading ? '刷新中…' : '刷新列表' }}</button></header><form class="console-filters" @submit.prevent="submitSearch"><label>用户搜索<input v-model="query" type="search" maxlength="100" placeholder="昵称、手机号或用户 ID" @keydown.enter="($event.isComposing) && $event.preventDefault()" /></label><label>账号状态<select v-model="status" :disabled="saving"><option value="all">全部</option><option value="active">正常</option><option value="disabled">已停用</option></select></label><button class="admin-primary" type="submit" :disabled="saving">搜索</button><span>匹配 {{ rows.length }} 位，列表每页 20 位</span></form><div v-if="loadError" class="console-error" role="alert">{{ loadError }}<button :disabled="loading || saving" @click="load">重新加载</button></div><div v-if="actionMessage" class="console-message" role="status">{{ actionMessage }}</div><div v-if="needsCheck" class="console-error" role="alert"><span>有操作结果待核对。{{ affected }}</span><button @click="actionOpen = true">查询与核对</button></div><div v-if="selectedIDs.length" class="console-selection"><span>已选 {{ selectedIDs.length }} 位（最多 100 位）</span><button class="admin-secondary" :disabled="saving" @click="openAction('bulk', undefined, 'active')">批量恢复</button><button class="admin-secondary danger" :disabled="saving" @click="openAction('bulk', undefined, 'disabled')">批量停用</button><button class="admin-text-btn" :disabled="saving" @click="selectedIDs = []">取消选择</button></div><section class="admin-panel"><div v-if="loading && !loaded" class="console-empty" role="status">读取用户列表…</div><div v-else-if="visibleRows.length" class="console-table-wrap"><table class="admin-table console-user-table"><thead><tr><th><input v-if="session.can('users.write')" type="checkbox" :checked="allVisibleSelected" :disabled="saving" aria-label="选择本页用户" @change="toggleAll" /></th><th>用户</th><th>角色 / 状态</th><th>积分 / 会员</th><th>作品</th><th>最近登录</th><th>操作</th></tr></thead><tbody><tr v-for="row in visibleRows" :key="row.user.id"><td><input v-if="session.can('users.write')" type="checkbox" :checked="selectedIDs.includes(row.user.id)" :disabled="saving" :aria-label="`选择${row.user.nickname}`" @change="toggleSelection(row)" /></td><td><button class="console-user-name" @click="openDetail(row)">{{ row.user.nickname }}</button><small>{{ maskPhone(row.user.phone) }}</small><code>{{ row.user.id }}</code></td><td><span>{{ roleLabel(row.user.role) }} · {{ row.user.status === 'active' ? '正常' : row.user.status === 'disabled' ? '停用' : row.user.status }}</span><small v-if="row.user.minor">未成年人账号</small><small v-if="limited(row)">限制至 {{ date(row.user.rateLimitedUntil) }}</small></td><td>{{ row.account.balance }} 积分<small>{{ row.subscription?.planName || '免费版' }}</small></td><td>{{ row.workCount }}<small>{{ row.publishedWorks }} 已发布</small></td><td>{{ date(row.user.lastLoginAt) }}</td><td><div class="console-user-actions"><button class="admin-text-btn" @click="openDetail(row)">详情</button><template v-if="session.can('users.write')"><button class="admin-text-btn" :disabled="saving || blockedIDs.has(row.user.id)" @click="openAction('points', row)">积分</button><button class="admin-text-btn" :disabled="saving || blockedIDs.has(row.user.id)" @click="openAction('limit', row)">限制创作</button><button class="admin-text-btn danger" :disabled="saving || blockedIDs.has(row.user.id)" @click="openAction('status', row)">{{ row.user.status === 'active' ? '停用' : '恢复' }}</button></template></div></td></tr></tbody></table></div><p v-else-if="!loadError" class="console-empty">没有匹配用户，请调整搜索条件。</p></section><nav v-if="pages > 1" class="console-pagination" aria-label="用户分页"><button class="admin-secondary" :disabled="page <= 1" @click="page--">上一页</button><span>{{ page }} / {{ pages }}</span><button class="admin-secondary" :disabled="page >= pages" @click="page++">下一页</button></nav>
<AdminModal :open="detailOpen" title="用户详情" width="850px" :busy="saving" @close="closeDetail"><div class="console-detail"><div v-if="detailError" class="console-error" role="alert">{{ detailError }}<button @click="loadDetail()">重试详情</button></div><p v-if="detailLoading" role="status">正在读取用户资料…</p><template v-if="selected"><h3>{{ selected.user.nickname }}</h3><p>{{ selected.user.id }} · {{ maskPhone(selected.user.phone) }} · {{ roleLabel(selected.user.role) }}</p><div class="console-detail-stats"><div><span>可用积分</span><strong>{{ selected.account.balance }}</strong></div><div><span>冻结积分</span><strong>{{ selected.account.held }}</strong></div><div><span>累计获得</span><strong>{{ selected.account.lifetimeEarned }}</strong></div><div><span>累计消耗</span><strong>{{ selected.account.lifetimeSpent }}</strong></div></div><dl><div><dt>账号状态</dt><dd>{{ selected.user.status }}</dd></div><div><dt>注册时间</dt><dd>{{ date(selected.user.createdAt) }}</dd></div><div><dt>最近登录</dt><dd>{{ date(selected.user.lastLoginAt) }}</dd></div><div><dt>所属机构</dt><dd>{{ selected.user.organizationId || '个人账号' }}</dd></div><div><dt>邀请码</dt><dd>{{ selected.user.inviteCode || '未设置' }}</dd></div><div><dt>儿童模式</dt><dd>{{ selected.user.kidMode ? '已开启' : '未开启' }}</dd></div><div><dt>会员</dt><dd>{{ selected.subscription?.planName || '免费版' }}{{ selected.subscription ? '，到期 ' + date(selected.subscription.expiresAt) : '' }}</dd></div><div><dt>作品</dt><dd>{{ selected.workCount }} 个，{{ selected.publishedWorks }} 个已发布</dd></div><div v-if="limited(selected)"><dt>创作限制</dt><dd>{{ date(selected.user.rateLimitedUntil) }} · {{ selected.user.rateLimitReason }}</dd></div></dl></template><div class="console-section-heading"><h3>登录会话</h3><button class="admin-secondary" :disabled="sessionsLoading || saving" @click="loadSessions()">刷新会话</button></div><div v-if="sessionsError" class="console-error" role="alert">{{ sessionsError }}</div><p v-if="sessionsLoading" role="status">正在读取会话…</p><div v-else class="console-sessions"><article v-for="item in sessions" :key="item.id"><strong>{{ item.device }}</strong><span>{{ item.ip || '未记录 IP' }} · 最近活跃 {{ date(item.lastActive) }}</span><code>{{ item.userAgent || '未记录浏览器信息' }}</code></article><p v-if="!sessions.length && !sessionsError">当前没有有效会话。</p></div></div><template #footer><button class="admin-secondary" :disabled="saving" @click="closeDetail">关闭</button><template v-if="selected && session.can('users.write')"><button class="admin-secondary" :disabled="saving" @click="openAction('revoke', selected)">强制下线</button><button v-if="limited(selected)" class="admin-secondary" :disabled="saving" @click="openAction('clear-limit', selected)">解除限制</button><button class="admin-primary" :disabled="saving" @click="openAction('points', selected)">调整积分</button></template></template></AdminModal>
<AdminModal :open="actionOpen" :title="actionTitle" width="720px" :busy="saving || checking" @close="actionOpen = false"><div class="console-action"><div class="console-targets"><strong>受影响账号（{{ targets.length }} 位）</strong><ul><li v-for="item in targets" :key="item.id">{{ item.name }} <code>{{ item.id }}</code></li></ul></div><p v-if="action === 'points'" class="console-help">当前显示余额 {{ target?.account.balance }}。正数增加、负数扣减，最终余额由服务端校验；提交后追加积分账本及审计。</p><p v-else-if="action === 'limit'" class="console-help">暂停生成、上传和导出等创作操作，允许阅读与查看历史；到期自动恢复。</p><p v-else-if="action === 'revoke'" class="console-help">退出该用户当前所有登录设备；恢复使用需重新登录。</p><p v-else class="console-help">停用账号会使已有会话失效。恢复账号不会恢复旧令牌。</p><div v-if="actionError" class="console-error" role="alert">{{ actionError }}</div><div v-if="needsCheck" class="console-reconcile"><button class="admin-secondary" :disabled="checking" @click="inspectAction">{{ checking ? '查询中…' : '查询受影响账号' }}</button><div v-for="row in serverRows" :key="row.user.id"><strong>{{ row.user.nickname }}</strong><p>状态：{{ row.user.status }} · 余额 {{ row.account.balance }} · 冻结 {{ row.account.held }}</p><p>创作限制：{{ date(row.user.rateLimitedUntil) }}</p></div><p v-if="serverSessions !== null">当前有效会话：{{ serverSessions }}</p><p v-if="action === 'points'">余额可能包含其他并发交易。请核对积分账本后决定是否需要新的调整；当前请求不会自动重放。</p><RouterLink v-if="action === 'points' && session.can('billing.read')" to="/billing">查看积分账本 →</RouterLink><button class="admin-primary" :disabled="!checked || checking" @click="acceptInspection">已核对，更新显示并关闭</button></div><template v-else-if="batchResult"><strong>{{ actionMessage }}</strong><ul><li v-for="(error,index) in batchResult.errors" :key="index">{{ error }}</li></ul></template><fieldset v-else class="console-fields" :disabled="saving"><label v-if="action === 'points'" class="admin-field"><span>调整积分</span><input v-model.number="form.amount" type="number" step="1" /></label><label v-if="action === 'limit'" class="admin-field"><span>限制时长（分钟，最多 30 天）</span><input v-model.number="form.minutes" type="number" min="1" max="43200" step="1" /></label><label class="admin-field"><span>操作原因</span><textarea v-model="form.reason" maxlength="200" rows="4" placeholder="说明处置或调整依据" /></label><label class="console-check"><input v-model="reviewed" type="checkbox" /><span>已核对上述账号、操作内容和原因，确认执行。</span></label></fieldset></div><template #footer><button class="admin-secondary" :disabled="saving || checking" @click="actionOpen = false">关闭</button><button v-if="!needsCheck && !batchResult" class="admin-primary" :disabled="saving || !reviewed" @click="saveAction">{{ saving ? '处理中…' : '确认执行' }}</button></template></AdminModal></div></template>
