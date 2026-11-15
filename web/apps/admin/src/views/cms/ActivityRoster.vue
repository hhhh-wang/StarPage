<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue';
import { ApiError, formatApiError } from '@starpage/api-client';
import AdminModal from '../../components/AdminModal.vue';
import ContentPreview from '../../components/ContentPreview.vue';
import { api } from '../../lib/api';
import { downloadFile } from '../../lib/download';
import { useAdminSession } from '../../stores/session';
import { label, type Data } from './schema';
import type { AdminPublication } from '../../types';

type Kind = 'signups' | 'submissions';
type Operation = 'review' | 'score';
type ActionContext = { activityId: string; kind: Kind; recordId: string; operation: Operation; adminId: string };
const props = defineProps<{ open: boolean; activity: Data | null; kind: Kind }>();
const emit = defineEmits<{ close: []; changed: []; busy: [value: boolean] }>();
const session = useAdminSession();
const rows = ref<Data[]>([]), loading = ref(false), error = ref(''), status = ref('all'), page = ref(1), query = ref('');
const exporting = ref(false), exportError = ref(''), message = ref('');
const modal = ref(false), target = ref<Data | null>(null), context = ref<ActionContext | null>(null);
const operation = ref<Operation>('review'), decision = ref(''), note = ref(''), score = ref<number | ''>('');
const confirmed = ref(false), saving = ref(false), checking = ref(false), needsCheck = ref(false), checked = ref(false);
const actionError = ref(''), inspection = ref<Data | null>(null), inspectionConfirmed = ref(false);
const preview = ref<AdminPublication | null>(null), previewLoading = ref(false), previewError = ref(''), mediaFailed = ref(false), previewKey = ref(0);
let version = 0, previewVersion = 0, actionVersion = 0, exportVersion = 0, disposed = false;
const busy = computed(() => saving.value || checking.value || needsCheck.value);
const actionKind = computed(() => context.value?.kind || props.kind);
const readable = computed(() => canRead(props.kind));
const writable = computed(() => !!context.value && context.value.adminId === session.admin?.id && canRead(actionKind.value) && session.can(actionKind.value === 'signups' ? 'cms.write' : 'activities.review'));
const decisions = computed(() => actionKind.value === 'signups' ? ['approved', 'rejected', 'waitlisted'] : ['approved', 'rejected', 'pending']);
const filtered = computed(() => rows.value.filter(row => (status.value === 'all' || row.status === status.value) && [row.name, row.title, row.id, row.userName, row.school].join(' ').toLowerCase().includes(query.value.trim().toLowerCase())));
const pages = computed(() => Math.max(1, Math.ceil(filtered.value.length / 20)));
const visible = computed(() => filtered.value.slice((page.value - 1) * 20, page.value * 20));
const previewReady = computed(() => !!preview.value && !previewLoading.value && !previewError.value && !mediaFailed.value && preview.value.id === target.value?.publicationId && preview.value.pages.length > 0);

function canRead(kind: Kind) { return session.can(kind === 'signups' ? 'cms.read' : 'activities.read'); }
function endpoint(kind: Kind) { return '/api/admin/v1/activity-' + kind; }
function date(value?: string) { return value && Number.isFinite(Date.parse(value)) ? new Date(value).toLocaleString('zh-CN') : '—'; }
function scoreSummary(row: Data) { return Number(row.judgeCount) > 0 ? `${row.judgeCount} 位评委 · 平均 ${row.averageScore ?? '—'} 分` : '尚无评分'; }
function storageKey(adminId: string) { return `starpage.admin.pendingRoster.${adminId}`; }
function remember(value: ActionContext) {
  // 页面刷新只恢复核对目标，审核意见、联系方式和作品内容不进入浏览器存储。
  try { window.sessionStorage.setItem(storageKey(value.adminId), JSON.stringify({ activityId: value.activityId, kind: value.kind, recordId: value.recordId, operation: value.operation })); } catch { /* 存储不可用时仍保留当前页面的待核对状态。 */ }
}
function forget(value: ActionContext) { try { window.sessionStorage.removeItem(storageKey(value.adminId)); } catch { /* 浏览器可能禁用会话存储。 */ } }
function restore(adminId: string) {
  if (!adminId) return;
  try {
    const value = JSON.parse(window.sessionStorage.getItem(storageKey(adminId)) || 'null');
    const identifier = (item: unknown) => typeof item === 'string' && item.length > 0 && item.length <= 200 && !/[\u0000-\u001f]/.test(item);
    if (!value || !identifier(value.activityId) || !identifier(value.recordId) || !['signups', 'submissions'].includes(value.kind) || !['review', 'score'].includes(value.operation) || value.kind === 'signups' && value.operation !== 'review') return;
    context.value = { activityId: value.activityId, kind: value.kind, recordId: value.recordId, operation: value.operation, adminId };
    target.value = { id: value.recordId }; operation.value = value.operation;
    needsCheck.value = true; modal.value = true;
    actionError.value = '上次操作结果尚未核对，请查询服务器记录。本次不会恢复输入或重新提交。';
  } catch { /* 无效恢复记录不能触发请求。 */ }
}
function resetAction() {
  actionVersion++; previewVersion++;
  modal.value = false; target.value = null; context.value = null; preview.value = null;
  previewLoading.value = false; previewError.value = ''; mediaFailed.value = false;
  decision.value = ''; note.value = ''; score.value = ''; confirmed.value = false;
  checked.value = false; inspection.value = null; inspectionConfirmed.value = false; actionError.value = '';
}
async function load() {
  if (busy.value || !props.open || !props.activity || !readable.value) return;
  const current = ++version, activityId = String(props.activity.id), kind = props.kind, filter = status.value;
  loading.value = true; error.value = '';
  try {
    const data = await api.get<Data[]>(endpoint(kind), { activityId, status: filter });
    if (disposed || current !== version) return;
    rows.value = data.filter(row => row.activityId === activityId);
    page.value = Math.min(page.value, pages.value);
  } catch (failure) { if (!disposed && current === version) error.value = formatApiError(failure); }
  finally { if (!disposed && current === version) loading.value = false; }
}
async function loadPreview() {
  if (busy.value || !modal.value || !context.value || actionKind.value !== 'submissions') return;
  const current = ++previewVersion, action = actionVersion, record = target.value;
  preview.value = null; previewError.value = ''; mediaFailed.value = false; previewLoading.value = false; confirmed.value = false;
  if (!session.can('works.preview')) return;
  if (!record?.publicationId) { previewError.value = '投稿缺少发布快照标识，请刷新名单后核对。'; return; }
  previewLoading.value = true;
  try {
    const value = await api.get<AdminPublication>(`/api/admin/v1/publications/${encodeURIComponent(record.publicationId)}`);
    if (disposed || current !== previewVersion || action !== actionVersion || !session.can('works.preview')) return;
    if (value.id !== record.publicationId || value.workId !== record.workId || value.authorId !== record.userId) throw new Error('返回快照与参赛记录不一致，请重新读取并核对。');
    if (!Array.isArray(value.pages) || value.pages.length === 0) throw new Error('此发布快照没有可预览页面，暂不能进行内容评审。');
    preview.value = value; previewKey.value++;
  } catch (failure) { if (!disposed && current === previewVersion && action === actionVersion) previewError.value = formatApiError(failure); }
  finally { if (!disposed && current === previewVersion) previewLoading.value = false; }
}
function mediaError(event: Event) {
  const source = (event.currentTarget as HTMLElement | null)?.dataset.previewKey;
  if (!preview.value || source !== undefined && source !== String(previewKey.value)) return;
  if (!['IMG', 'AUDIO', 'VIDEO', 'SOURCE'].includes((event.target as HTMLElement | null)?.tagName || '')) return;
  mediaFailed.value = true; confirmed.value = false;
}
async function openAction(row: Data, kind: Operation) {
  if (busy.value) { if (needsCheck.value) modal.value = true; return; }
  if (!props.open || !props.activity || loading.value || error.value || !readable.value) return;
  const currentRow = visible.value.find(item => item.id === row.id && item.activityId === props.activity?.id);
  if (!currentRow || kind === 'score' && (props.kind !== 'submissions' || currentRow.status !== 'approved' || !session.can('activities.review'))) return;
  resetAction();
  target.value = { ...currentRow, scores: (currentRow.scores || []).map((entry: Data) => ({ ...entry })) };
  context.value = { activityId: String(props.activity.id), kind: props.kind, recordId: String(currentRow.id), operation: kind, adminId: session.admin?.id || '' };
  operation.value = kind; modal.value = true;
  if (kind === 'score') {
    const own = (currentRow.scores as Data[] || []).find(value => value.judgeId === session.admin?.id);
    score.value = own?.score ?? ''; note.value = own?.comment || '';
  }
  await loadPreview();
}
async function submit() {
  const currentContext = context.value, record = target.value;
  if (busy.value || !modal.value || !writable.value || !currentContext || !record) return;
  const explanation = note.value.trim();
  if (!confirmed.value || operation.value === 'review' && (!decisions.value.includes(decision.value) || !explanation) || [...explanation].length > (operation.value === 'score' ? 500 : 200)) { actionError.value = '请选择有效处理结果、填写规定长度的说明并确认。'; return; }
  if (operation.value === 'score' && (actionKind.value !== 'submissions' || record.status !== 'approved' || !Number.isInteger(score.value) || Number(score.value) < 0 || Number(score.value) > 100)) { actionError.value = '仅已通过的作品可评分，评分需为 0–100 的整数。'; return; }
  if (typeof record.updatedAt !== 'string' || !Number.isFinite(Date.parse(record.updatedAt))) { actionError.value = '记录缺少有效更新时间，请刷新名单后重新核对。'; confirmed.value = false; return; }
  if (actionKind.value === 'submissions' && (!session.can('works.preview') || !previewReady.value)) { actionError.value = '请先取得作品预览权限并成功读取对应参赛快照及素材。'; return; }
  const body = operation.value === 'score' ? { score: Number(score.value), comment: explanation, expectedUpdatedAt: record.updatedAt } : { status: decision.value, note: explanation, expectedUpdatedAt: record.updatedAt };
  const current = ++actionVersion;
  saving.value = true; actionError.value = ''; version++; loading.value = false; remember(currentContext);
  let succeeded = false;
  try {
    await api.post(`${endpoint(currentContext.kind)}/${encodeURIComponent(currentContext.recordId)}/${currentContext.operation}`, body);
    if (disposed || current !== actionVersion) return;
    forget(currentContext); succeeded = true; modal.value = false; message.value = '处理已完成。';
  } catch (failure) {
    if (disposed || current !== actionVersion) return;
    needsCheck.value = !(failure instanceof ApiError) || failure.commitUnconfirmed || failure.status >= 500 || failure.status === 409;
    confirmed.value = false;
    actionError.value = needsCheck.value ? '结果未确认或记录已变化，请查询后核对，当前操作不会自动重放。' : formatApiError(failure);
    if (!needsCheck.value) forget(currentContext);
  } finally { if (!disposed && current === actionVersion) saving.value = false; }
  if (succeeded && !disposed) { resetAction(); emit('changed'); await load(); }
}
async function inspect() {
  const currentContext = context.value;
  if (saving.value || checking.value || !needsCheck.value || !currentContext || currentContext.adminId !== session.admin?.id) return;
  if (!canRead(currentContext.kind)) { actionError.value = '当前账号没有读取此名单的权限，请恢复权限后查询核对。'; return; }
  const current = ++actionVersion;
  checking.value = true; checked.value = false; inspection.value = null; inspectionConfirmed.value = false; actionError.value = '';
  try {
    const data = await api.get<Data[]>(endpoint(currentContext.kind), { activityId: currentContext.activityId, status: 'all' });
    if (disposed || current !== actionVersion) return;
    inspection.value = data.find(row => row.id === currentContext.recordId && row.activityId === currentContext.activityId) || null;
    checked.value = true;
  } catch (failure) { if (!disposed && current === actionVersion) actionError.value = `查询失败：${formatApiError(failure)}`; }
  finally { if (!disposed && current === actionVersion) checking.value = false; }
}
function accept() {
  if (!needsCheck.value || !checked.value || !inspectionConfirmed.value || checking.value || saving.value || !context.value) return;
  forget(context.value); needsCheck.value = false; resetAction(); message.value = '已核对服务器记录，请重新打开记录进行后续处理。'; emit('changed'); void load();
}
async function exportRoster() {
  if (busy.value || exporting.value || !props.open || !props.activity || props.kind !== 'signups' || !session.can('cms.read')) return;
  const current = ++exportVersion, activityId = String(props.activity.id);
  exporting.value = true; exportError.value = '';
  try { await downloadFile(`/api/admin/v1/activities/${encodeURIComponent(activityId)}/signups/export`, 'starpage-signups.csv'); }
  catch (failure) { if (!disposed && current === exportVersion) exportError.value = formatApiError(failure); }
  finally { if (!disposed && current === exportVersion) exporting.value = false; }
}
function closeAction() { if (!busy.value) resetAction(); }
function close() { if (busy.value) { modal.value = true; return; } resetAction(); emit('close'); }

watch(busy, value => emit('busy', value), { immediate: true, flush: 'sync' });
watch(() => session.admin?.id, adminId => {
  version++; exportVersion++; loading.value = false; exporting.value = false; rows.value = [];
  resetAction(); saving.value = false; checking.value = false; needsCheck.value = false;
  restore(adminId || '');
}, { immediate: true, flush: 'sync' });
watch(() => [props.open, props.activity?.id, props.kind, readable.value, session.admin?.id], () => {
  version++; exportVersion++; loading.value = false; exporting.value = false; rows.value = [];
  query.value = ''; page.value = 1; error.value = ''; exportError.value = ''; message.value = '';
  if (!busy.value) resetAction();
  if (status.value !== 'all') status.value = 'all'; else void load();
}, { immediate: true, flush: 'sync' });
watch(status, () => { version++; loading.value = false; rows.value = []; page.value = 1; void load(); });
watch(query, () => { page.value = 1; });
watch(pages, count => { page.value = Math.min(page.value, count); });
watch([decision, note, score], () => { confirmed.value = false; }, { flush: 'sync' });
watch(() => session.can('works.preview'), allowed => { if (!allowed) { previewVersion++; preview.value = null; previewLoading.value = false; confirmed.value = false; } });
watch(() => canRead(actionKind.value), allowed => {
  if (allowed || !busy.value) return;
  previewVersion++; preview.value = null; previewLoading.value = false; inspection.value = null; checked.value = false; inspectionConfirmed.value = false;
  target.value = context.value ? { id: context.value.recordId } : null; decision.value = ''; note.value = ''; score.value = ''; confirmed.value = false;
}, { flush: 'sync' });
onBeforeUnmount(() => { disposed = true; version++; previewVersion++; actionVersion++; exportVersion++; });
</script>

<template>
  <AdminModal :open="open" :title="kind === 'signups' ? '活动报名名单' : '赛事作品与评分'" width="1100px" :busy="busy" @close="close">
    <div class="cms-detail">
      <h3>{{ activity?.title }}</h3>
      <p v-if="kind === 'submissions'">评审规则：{{ activity?.judgingCriteria || '未填写' }}</p>
      <p v-if="!readable" class="console-error" role="alert">当前账号没有读取此名单的权限。</p>
      <form v-else class="console-filters" @submit.prevent>
        <label>搜索名单<input v-model="query" type="search" :disabled="busy" /></label>
        <label>名单状态<select v-model="status" aria-label="名单状态" :disabled="busy"><option value="all">全部</option><option v-for="value in kind === 'signups' ? ['pending', 'approved', 'rejected', 'waitlisted'] : ['pending', 'approved', 'rejected']" :key="value" :value="value">{{ label(value) }}</option></select></label>
        <button type="button" class="admin-secondary" :disabled="loading || busy" @click="load">刷新名单</button>
        <button v-if="kind === 'signups'" type="button" class="admin-secondary" :disabled="exporting || busy" @click="exportRoster">{{ exporting ? '导出中…' : '导出全部报名' }}</button>
      </form>
      <div v-if="error || exportError" class="console-error" role="alert">{{ error || exportError }}</div>
      <p v-if="message" class="console-message" role="status">{{ message }}</p>
      <p v-if="needsCheck" class="console-error" role="alert">有一项处理结果待核对。<button class="admin-secondary" @click="modal = true">查看待核对操作</button></p>
      <p v-if="loading" role="status">读取名单…</p>
      <div v-if="readable" class="console-table-wrap"><table class="admin-table cms-table">
        <thead><tr><th>{{ kind === 'signups' ? '报名人' : '作品' }}</th><th>状态</th><th>原说明</th><th>审核说明 / 评分</th><th>操作</th></tr></thead>
        <tbody><tr v-for="row in visible" :key="row.id">
          <td><strong>{{ row.name || row.title }}</strong><small>{{ row.school || row.userName }}</small><code>{{ row.id }}</code><small v-if="kind === 'signups'">{{ row.phone }} · {{ row.contact }}</small></td>
          <td>{{ label(row.status) }}</td><td>{{ row.note || '未填写' }}</td>
          <td>{{ row.reviewNote || '尚无审核说明' }}<small v-if="kind === 'submissions'">{{ scoreSummary(row) }}</small></td>
          <td><div class="cms-actions"><button class="admin-text-btn" :disabled="busy || loading || !!error" @click="openAction(row, 'review')">查看与审核</button><button v-if="kind === 'submissions' && session.can('activities.review') && row.status === 'approved'" class="admin-text-btn" :disabled="busy || loading || !!error" @click="openAction(row, 'score')">评分</button></div></td>
        </tr></tbody>
      </table></div>
      <p v-if="readable && !loading && !error && !visible.length">暂无匹配记录。</p>
      <nav v-if="pages > 1" class="console-pagination" aria-label="名单分页"><button :disabled="page <= 1 || busy" @click="page--">上一页</button><span>{{ page }} / {{ pages }}</span><button :disabled="page >= pages || busy" @click="page++">下一页</button></nav>
    </div>
  </AdminModal>
  <AdminModal :open="modal" :title="operation === 'score' ? '赛事评分' : '审核名单记录'" width="900px" :busy="busy" @close="closeAction">
    <div class="cms-detail">
      <h3>{{ target?.name || target?.title || target?.id }}</h3>
      <p>记录 {{ target?.id }} · 活动 {{ context?.activityId }}</p>
      <div v-if="actionError" class="console-error" role="alert">{{ actionError }}</div>
      <template v-if="needsCheck">
        <button class="admin-secondary" :disabled="checking || saving" @click="inspect">{{ checking ? '查询中…' : '查询最新记录' }}</button>
        <article v-if="inspection" class="cms-history">
          <p>当前状态：{{ label(inspection.status) }} · 更新时间：{{ date(inspection.updatedAt) }}</p>
          <p>审核说明：{{ inspection.reviewNote || '未填写' }}</p>
          <template v-if="actionKind === 'submissions'"><p>快照 {{ inspection.publicationId }} · {{ scoreSummary(inspection) }}</p><p v-for="entry in inspection.scores || []" :key="entry.judgeId">{{ entry.judgeName }}：{{ entry.score }} 分 · {{ entry.comment || '未填写评分说明' }} · {{ date(entry.updatedAt) }}</p></template>
        </article>
        <p v-if="checked && !inspection">本次未查到记录，请核对审计。未查到记录不能证明上次操作未生效。</p>
        <label v-if="checked" class="console-check"><input v-model="inspectionConfirmed" type="checkbox" :disabled="checking" /><span>已核对服务器记录及必要的审计信息，结束本次处理。</span></label>
        <button class="admin-primary" :disabled="!checked || !inspectionConfirmed || checking" @click="accept">已核对，刷新名单</button>
      </template>
      <template v-else>
        <p>当前状态：{{ label(target?.status) }} · 更新时间：{{ date(target?.updatedAt) }}</p>
        <p>原说明：{{ target?.note || '未填写' }}</p><p>审核说明：{{ target?.reviewNote || '尚无审核说明' }}</p>
        <template v-if="actionKind === 'submissions'">
          <p>参赛快照：{{ target?.publicationId }}</p>
          <p v-if="!session.can('works.preview')" class="console-error" role="alert">当前账号没有作品预览权限，无法核对快照并提交评审。</p>
          <p v-if="previewLoading" role="status">读取作品快照…</p>
          <p v-if="previewError" class="console-error" role="alert">{{ previewError }}</p>
          <p v-if="mediaFailed" class="console-error" role="alert">快照素材读取失败，请重试并核对后再处理。</p>
          <button v-if="session.can('works.preview')" class="admin-secondary" :disabled="busy || previewLoading" @click="loadPreview">重新读取快照与素材</button>
          <div v-if="preview" :key="previewKey" :data-preview-key="previewKey" @error.capture="mediaError"><p>快照版本 {{ preview.revision }} · {{ preview.id }}</p><ContentPreview :pages="preview.pages" label="参赛快照" /></div>
          <div class="cms-history"><p>{{ target ? scoreSummary(target) : '尚无评分' }}</p><p v-for="entry in target?.scores || []" :key="entry.judgeId">{{ entry.judgeName }}：{{ entry.score }} 分 · {{ entry.comment || '未填写评分说明' }} · {{ date(entry.updatedAt) }}</p></div>
        </template>
        <p v-if="!writable" class="cms-note">当前账号可查看记录，没有此项处理权限。</p>
        <fieldset v-if="writable" class="cms-fields" :disabled="busy">
          <label v-if="operation === 'review'" class="admin-field"><span>审核结果</span><select v-model="decision" aria-label="审核结果"><option value="">请选择</option><option v-for="value in decisions" :key="value" :value="value">{{ label(value) }}</option></select></label>
          <label v-else class="admin-field"><span>评分（0–100）</span><input v-model.number="score" type="number" min="0" max="100" step="1" /></label>
          <label class="admin-field"><span>{{ operation === 'score' ? '评分说明' : '审核说明' }}</span><textarea v-model="note" rows="3" :maxlength="operation === 'score' ? 500 : 200" /></label>
          <label class="console-check"><input v-model="confirmed" type="checkbox" :disabled="actionKind === 'submissions' && !previewReady" /><span>已核对内容、版本与本次处理结果{{ operation === 'score' ? '，再次评分会覆盖本人原评分' : '' }}。</span></label>
        </fieldset>
      </template>
    </div>
    <template #footer><button class="admin-secondary" :disabled="busy" @click="closeAction">关闭</button><button v-if="writable && !needsCheck" class="admin-primary" :disabled="busy || !confirmed || actionKind === 'submissions' && !previewReady" @click="submit">{{ saving ? '处理中…' : '确认处理' }}</button></template>
  </AdminModal>
</template>
