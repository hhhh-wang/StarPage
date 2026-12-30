<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue';
import { ApiError, formatApiError } from '@starpage/api-client';
import AdminIcon from '../../components/AdminIcon.vue';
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
const errorNotice = ref<HTMLElement | null>(null);
const preview = ref<AdminPublication | null>(null), previewLoading = ref(false), previewError = ref(''), mediaFailed = ref(false), previewKey = ref(0);
let version = 0, previewVersion = 0, actionVersion = 0, exportVersion = 0, disposed = false;
const busy = computed(() => saving.value || checking.value || needsCheck.value);
const actionKind = computed(() => context.value?.kind || props.kind);
const readable = computed(() => canRead(props.kind));
const writable = computed(() => !!context.value && context.value.adminId === session.admin?.id && canRead(actionKind.value) && session.can(actionKind.value === 'signups' ? 'cms.write' : 'activities.review'));
const decisions = computed(() => actionKind.value === 'signups' ? ['approved', 'rejected', 'waitlisted'] : ['approved', 'rejected', 'pending']);
const hasFilters = computed(() => !!query.value.trim() || status.value !== 'all');
const filtered = computed(() => {
  const keyword = query.value.trim().toLowerCase();
  return rows.value.filter(row => {
    if (status.value !== 'all' && row.status !== status.value) return false;
    return !keyword || [row.name, row.title, row.id, row.userName, row.school].join(' ').toLowerCase().includes(keyword);
  });
});
const noteLimit = computed(() => operation.value === 'score' ? 500 : 200);
const displayedRecord = computed(() => needsCheck.value ? inspection.value : target.value);
const pages = computed(() => Math.max(1, Math.ceil(filtered.value.length / 20)));
const visible = computed(() => filtered.value.slice((page.value - 1) * 20, page.value * 20));
const previewReady = computed(() => !!preview.value && !previewLoading.value && !previewError.value && !mediaFailed.value && preview.value.id === target.value?.publicationId && preview.value.pages.length > 0);
const canConfirm = computed(() => actionKind.value !== 'submissions' || previewReady.value);

function canRead(kind: Kind) { return session.can(kind === 'signups' ? 'cms.read' : 'activities.read'); }
function endpoint(kind: Kind) { return '/api/admin/v1/activity-' + kind; }
function date(value?: string) { return value && Number.isFinite(Date.parse(value)) ? new Date(value).toLocaleString('zh-CN') : '—'; }
function scoreSummary(row: Data) { return Number(row.judgeCount) > 0 ? `${row.judgeCount} 位评委 · 平均 ${row.averageScore ?? '—'} 分` : '尚无评分'; }
function clearFilters() {
  query.value = '';
  status.value = 'all';
  page.value = 1;
}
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
  if (!confirmed.value || operation.value === 'review' && (!decisions.value.includes(decision.value) || !explanation) || [...explanation].length > noteLimit.value) { actionError.value = '请选择有效处理结果、填写规定长度的说明并确认。'; return; }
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
watch(actionError, value => { if (value) errorNotice.value?.focus(); }, { flush: 'post' });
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
    <div v-if="open" class="cms-detail cms-roster">
      <header class="cms-record">
        <h3>{{ activity?.title }}</h3>
        <p v-if="activity?.startAt && activity.endAt" class="cms-secondary-text">
          {{ date(activity.startAt) }} 至 {{ date(activity.endAt) }}{{ activity.location ? ' · ' + activity.location : '' }}
        </p>
      </header>
      <p v-if="!readable" class="console-error" role="alert">当前账号没有读取此名单的权限。</p>
      <template v-else>
        <p v-if="kind === 'submissions'" class="cms-note">评审规则：{{ activity?.judgingCriteria || '未填写' }}</p>
        <form class="console-filters cms-filters" role="search" aria-label="筛选活动名单" @submit.prevent>
          <label class="cms-query">
            搜索名单
            <AdminIcon name="search" :size="17" />
            <input v-model="query" type="search" :placeholder="kind === 'signups' ? '姓名、学校或 ID' : '作品、作者或 ID'" :disabled="busy" />
          </label>
          <label>
            名单状态
            <select v-model="status" aria-label="名单状态" :disabled="busy">
              <option value="all">全部</option>
              <option v-for="value in kind === 'signups' ? ['pending', 'approved', 'rejected', 'waitlisted'] : ['pending', 'approved', 'rejected']" :key="value" :value="value">
                {{ label(value) }}
              </option>
            </select>
          </label>
          <button type="button" class="admin-text-btn" :disabled="!hasFilters || busy" @click="clearFilters">清空筛选</button>
          <button type="button" class="admin-secondary" :disabled="loading || busy" @click="load">
            <AdminIcon name="refresh" :size="16" />刷新名单
          </button>
          <button v-if="kind === 'signups'" type="button" class="admin-secondary" :disabled="exporting || busy" @click="exportRoster">
            <AdminIcon name="download" :size="16" />{{ exporting ? '导出中…' : '导出全部报名' }}
          </button>
        </form>
        <div v-if="error" class="console-error" role="alert">
          <span>{{ error }}{{ rows.length ? ' 当前显示上次读取的名单，请刷新后再处理。' : '' }}</span>
          <button :disabled="busy || loading" @click="load">重试读取名单</button>
        </div>
        <div v-if="exportError" class="console-error" role="alert">
          {{ exportError }}<button :disabled="busy || exporting" @click="exportRoster">重试导出</button>
        </div>
        <p v-if="message" class="console-message" role="status">{{ message }}</p>
        <p v-if="needsCheck" class="console-error" role="alert">
          有一项处理结果待核对。<button @click="modal = true">查看待核对操作</button>
        </p>
        <div class="cms-section-head cms-secondary-text">
          <p v-if="loading" role="status">读取名单…</p>
          <p v-else-if="!error" role="status">{{ filtered.length }} 条结果，每页 20 条</p>
          <p v-if="kind === 'signups'">CSV 包含整场活动的报名记录，筛选仅影响列表。</p>
        </div>
        <div
          v-if="visible.length" class="console-table-wrap cms-list" role="region" tabindex="0"
          :aria-label="kind === 'signups' ? '报名记录' : '投稿记录'" :aria-busy="loading"
        >
          <table class="admin-table cms-table cms-roster-table">
            <thead>
              <tr>
                <th scope="col">{{ kind === 'signups' ? '报名人' : '作品' }}</th>
                <th scope="col">状态</th>
                <th scope="col">原说明</th>
                <th scope="col">{{ kind === 'signups' ? '审核说明' : '审核说明 / 评分' }}</th>
                <th scope="col">操作</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="row in visible" :key="row.id">
                <td>
                  <strong>{{ row.name || row.title }}</strong>
                  <small v-if="row.school || row.userName">{{ row.school || row.userName }}</small>
                  <code>{{ row.id }}</code>
                  <small v-if="kind === 'signups' && (row.phone || row.contact)">{{ [row.phone, row.contact].filter(Boolean).join(' · ') }}</small>
                </td>
                <td class="cms-state-cell"><span class="admin-status cms-status" :data-state="row.status">{{ label(row.status) }}</span></td>
                <td class="cms-summary-cell">
                  <small class="cms-mobile-label" aria-hidden="true">原说明</small>
                  <div class="cms-excerpt">{{ row.note || '未填写' }}</div>
                </td>
                <td class="cms-summary-cell">
                  <small class="cms-mobile-label" aria-hidden="true">审核说明</small>
                  <div class="cms-excerpt">{{ row.reviewNote || '尚无审核说明' }}</div>
                  <small v-if="kind === 'submissions'">{{ scoreSummary(row) }}</small>
                </td>
                <td>
                  <div class="cms-actions">
                    <button class="admin-text-btn" :disabled="busy || loading || !!error" @click="openAction(row, 'review')">查看与审核</button>
                    <button
                      v-if="kind === 'submissions' && session.can('activities.review') && row.status === 'approved'"
                      class="admin-text-btn" :disabled="busy || loading || !!error" @click="openAction(row, 'score')"
                    >评分</button>
                  </div>
                </td>
              </tr>
            </tbody>
          </table>
        </div>
        <div v-else-if="!loading && !error" class="console-empty cms-empty" role="status">
          <AdminIcon :name="hasFilters ? 'search' : 'users'" :size="26" />
          <p>{{ hasFilters ? '暂无匹配记录。' : kind === 'signups' ? '此活动暂无报名记录。' : '此活动暂无参赛作品。' }}</p>
          <button v-if="hasFilters" class="admin-secondary small" :disabled="busy" @click="clearFilters">查看全部记录</button>
        </div>
        <nav v-if="pages > 1" class="console-pagination" aria-label="名单分页">
          <button class="admin-secondary small" :disabled="page <= 1 || busy" @click="page--"><AdminIcon name="chevron-left" :size="15" />上一页</button>
          <span>{{ page }} / {{ pages }}</span>
          <button class="admin-secondary small" :disabled="page >= pages || busy" @click="page++">下一页<AdminIcon name="chevron-right" :size="15" /></button>
        </nav>
      </template>
    </div>
  </AdminModal>

  <AdminModal
    :open="modal" :title="operation === 'score' ? '赛事评分' : '审核名单记录'"
    :width="actionKind === 'submissions' && !needsCheck ? '1120px' : '700px'" :busy="busy" @close="closeAction"
  >
    <div v-if="modal" class="cms-detail">
      <header class="cms-record">
        <h3>{{ displayedRecord?.name || displayedRecord?.title || target?.name || target?.title || target?.id }}</h3>
        <p class="cms-secondary-text">记录 {{ target?.id }} · 活动 {{ context?.activityId }}</p>
      </header>
      <div v-if="actionError" ref="errorNotice" class="console-error" role="alert" tabindex="-1">{{ actionError }}</div>
      <button v-if="needsCheck" class="admin-secondary" :disabled="checking || saving" @click="inspect">
        <AdminIcon name="refresh" :size="16" />{{ checking ? '查询中…' : '查询最新记录' }}
      </button>

      <div v-if="displayedRecord" class="cms-form-layout" :class="{ 'cms-split cms-judging': actionKind === 'submissions' && !needsCheck }">
        <section v-if="actionKind === 'submissions' && !needsCheck" class="cms-preview">
          <div class="cms-section-head">
            <h4>参赛快照</h4>
            <button v-if="session.can('works.preview')" class="admin-secondary small" :disabled="busy || previewLoading" @click="loadPreview">
              <AdminIcon name="refresh" :size="15" />重新读取快照与素材
            </button>
          </div>
          <p v-if="!preview" class="cms-secondary-text">参赛快照：{{ displayedRecord.publicationId || '缺少快照标识' }}</p>
          <p v-if="!session.can('works.preview')" class="console-error" role="alert">当前账号没有作品预览权限，无法核对快照并提交评审。</p>
          <p v-if="previewLoading" class="console-loading" role="status">读取作品快照…</p>
          <p v-if="previewError" class="console-error" role="alert">{{ previewError }}</p>
          <p v-if="mediaFailed" class="console-error" role="alert">快照素材读取失败，请重试并核对后再处理。</p>
          <div v-if="preview" :key="previewKey" :data-preview-key="previewKey" @error.capture="mediaError">
            <p class="cms-secondary-text">快照版本 {{ preview.revision }} · {{ preview.id }}</p>
            <ContentPreview :pages="preview.pages" label="参赛快照" />
          </div>
        </section>

        <section class="cms-form-section">
          <div class="cms-section-head">
            <span class="admin-status cms-status" :data-state="displayedRecord.status">{{ label(displayedRecord.status) }}</span>
            <p class="cms-secondary-text">更新时间：{{ date(displayedRecord.updatedAt) }}</p>
          </div>
          <dl class="cms-dl">
            <div v-if="actionKind === 'signups' && displayedRecord.school"><dt>学校</dt><dd>{{ displayedRecord.school }}</dd></div>
            <div v-if="actionKind === 'signups' && (displayedRecord.phone || displayedRecord.contact)">
              <dt>联系方式</dt><dd>{{ [displayedRecord.phone, displayedRecord.contact].filter(Boolean).join(' · ') }}</dd>
            </div>
            <div v-if="actionKind === 'submissions' && displayedRecord.userName"><dt>作者</dt><dd>{{ displayedRecord.userName }}</dd></div>
            <div v-if="actionKind === 'submissions' && needsCheck"><dt>快照</dt><dd>{{ displayedRecord.publicationId }}</dd></div>
            <div class="wide"><dt>原说明</dt><dd>{{ displayedRecord.note || '未填写' }}</dd></div>
            <div class="wide"><dt>审核说明</dt><dd>{{ displayedRecord.reviewNote || '尚无审核说明' }}</dd></div>
          </dl>

          <section v-if="actionKind === 'submissions'" class="cms-history">
            <div class="cms-section-head">
              <h4>评委评分</h4>
              <span class="cms-secondary-text">{{ scoreSummary(displayedRecord) }}</span>
            </div>
            <article v-for="entry in displayedRecord.scores || []" :key="entry.judgeId">
              <div class="cms-section-head">
                <strong>{{ entry.judgeName }}{{ entry.judgeId === session.admin?.id ? '（本人）' : '' }}</strong>
                <strong class="cms-score">{{ entry.score }} 分</strong>
              </div>
              <p>{{ entry.comment || '未填写评分说明' }}</p>
              <p class="cms-secondary-text">{{ date(entry.updatedAt) }}</p>
            </article>
          </section>
          <template v-if="!needsCheck">
            <p v-if="!writable" class="cms-note">当前账号可查看记录，没有此项处理权限。</p>
            <fieldset v-else class="cms-fields" :disabled="busy" :aria-label="operation === 'score' ? '本次评分' : '本次审核'">
              <p v-if="actionKind === 'submissions' && activity?.id === context?.activityId && activity?.judgingCriteria" class="cms-note">评审规则：{{ activity.judgingCriteria }}</p>
              <label v-if="operation === 'review'" class="admin-field">
                <span>审核结果</span>
                <select v-model="decision" aria-label="审核结果" required>
                  <option value="">请选择</option>
                  <option v-for="value in decisions" :key="value" :value="value">{{ label(value) }}</option>
                </select>
              </label>
              <label v-else class="admin-field">
                <span>评分（0–100）</span>
                <input v-model.number="score" type="number" min="0" max="100" step="1" required placeholder="输入 0–100 的整数" />
              </label>
              <label class="admin-field">
                <span>
                  {{ operation === 'score' ? '评分说明' : '审核说明' }}
                  <small aria-hidden="true">{{ note.length }} / {{ noteLimit }}</small>
                </span>
                <textarea
                  v-model="note" rows="3" :maxlength="noteLimit" :required="operation === 'review'"
                  :aria-label="operation === 'score' ? '评分说明' : '审核说明'"
                  :placeholder="operation === 'score' ? '可填写评分依据' : '请填写本次审核的理由'"
                />
              </label>
            </fieldset>
          </template>
        </section>
      </div>

      <template v-if="needsCheck">
        <p v-if="checked && !inspection" class="cms-note">本次未查到记录，请核对审计。未查到记录不能证明上次操作未生效。</p>
        <label v-if="checked" class="console-check">
          <input v-model="inspectionConfirmed" type="checkbox" :disabled="checking" />
          <span>已核对服务器记录及必要的审计信息，结束本次处理。</span>
        </label>
        <button class="admin-primary" :disabled="!checked || !inspectionConfirmed || checking" @click="accept">已核对，刷新名单</button>
      </template>
    </div>
    <template #footer>
      <label v-if="writable && !needsCheck" class="console-check cms-confirm">
        <input v-model="confirmed" type="checkbox" :disabled="busy || !canConfirm" />
        <span>已核对内容、版本与本次处理结果{{ operation === 'score' ? '，再次评分会覆盖本人原评分' : '' }}。</span>
      </label>
      <button class="admin-secondary" :disabled="busy" @click="closeAction">关闭</button>
      <button v-if="writable && !needsCheck" class="admin-primary" :disabled="busy || !confirmed || !canConfirm" @click="submit">
        {{ saving ? '处理中…' : '确认处理' }}
      </button>
    </template>
  </AdminModal>
</template>
