<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, reactive, ref, watch } from 'vue';
import { useSelectionTable } from '../lib/selection-table';
import { onBeforeRouteLeave } from 'vue-router';
import { ApiError, createRequestKey, formatApiError } from '@starpage/api-client';
import AdminIcon from '../components/AdminIcon.vue';
import AdminModal from '../components/AdminModal.vue';
import ContentPreview from '../components/ContentPreview.vue';
import { api } from '../lib/api';
import { useAdminSession } from '../stores/session';
import { moderationRequest, queryModeration, rememberModeration, restoreModeration } from '../lib/moderation';
import type { PendingModeration, ModerationResult, ModerationBatch } from '../lib/moderation';
import type { ReviewItem, ModerationItem, Report, AdminPublication } from '../types';
import './content/operations.css';

const queues = [
  { key: 'reviews', label: '发布审核', icon: 'shield', permission: 'reviews.read' },
  { key: 'moderation', label: '素材审核', icon: 'image', permission: 'reviews.read' },
  { key: 'reports', label: '举报管理', icon: 'flag', permission: 'reports.read' },
] as const;
type Queue = typeof queues[number]['key'];
type Row = {
  id: string; title: string; person: string; status: string; time: string;
  risk?: string; reason?: string; review?: ReviewItem; report?: Report; asset?: ModerationItem;
};
type PendingReview = { requestKey: string; workId: string; reviewId: string; operation: string };
const labels: Record<string, string> = {
  pending: '待处理', processing: '处理中', approved: '已通过', rejected: '已驳回', resolved: '已解决',
  superseded: '已被新版本替代', canceled: '已撤回', all: '全部状态', low: '低风险', medium: '中风险',
  high: '高风险', blocked: '拦截', image: '图片', audio: '音频', video: '视频', file: '文件',
  published: '已发布', unpublished: '已撤回', removed: '举报下架', archived: '已归档',
};
const machineLabels: Record<string, string> = {
  queued: '自动审核排队', running: '自动审核中', succeeded: '自动审核已完成', failed: '自动审核失败', canceled: '自动审核已取消',
};
const pageSize = 20, selectionLimit = 100;
const session = useAdminSession();
const tabs = computed(() => queues.filter(tab => session.can(tab.permission)));
const active = ref<Queue>('reviews'), query = ref(''), page = ref(1);
const searchInput = ref<HTMLInputElement | null>(null);
const status = reactive<Record<Queue, string>>({ reviews: 'pending', moderation: 'pending', reports: 'pending' });
const rows = reactive<Record<Queue, Row[]>>({ reviews: [], moderation: [], reports: [] });
const loading = reactive({ reviews: false, moderation: false, reports: false });
const loaded = reactive({ reviews: false, moderation: false, reports: false });
const errors = reactive({ reviews: '', moderation: '', reports: '' });
const selection = ref<string[]>([]), message = ref('');
const statuses = computed(() => active.value === 'reports'
  ? ['pending', 'processing', 'resolved', 'rejected', 'all']
  : ['pending', 'approved', 'rejected', 'superseded', 'canceled', 'all']);
const filtered = computed(() => {
  const term = query.value.trim().toLowerCase();
  if (!term) return rows[active.value];
  return rows[active.value].filter(row => [row.title, row.person, row.id, row.reason, row.review?.workId,
    row.report?.workId, row.review?.publicationId, row.report?.publicationId, row.asset?.assetId]
    .join(' ').toLowerCase().includes(term));
});
const pages = computed(() => Math.max(1, Math.ceil(filtered.value.length / pageSize)));
const { tableRegion, selectionBar, selectionHeight, changePage } = useSelectionTable(page, pages);
const visible = computed(() => filtered.value.slice((page.value - 1) * pageSize, page.value * pageSize));
const queueWritable = computed(() => session.can(active.value === 'reports' ? 'reports.write' : 'reviews.write'));
const canSelect = computed(() => active.value === 'reports' && queueWritable.value);
const pageIDs = computed(() => visible.value.filter(actionable).map(row => row.id));
const pageSelected = computed(() => pageIDs.value.filter(id => selection.value.includes(id)).length);
const allSelected = computed(() => pageIDs.value.length > 0 && pageSelected.value === pageIDs.value.length);
const atLimit = computed(() => selection.value.length >= selectionLimit);
const outsideFilter = computed(() => selection.value.filter(id => !filtered.value.some(row => row.id === id)).length);

const modalOpen = ref(false), selected = ref<Row | null>(null), targets = ref<Row[]>([]);
const batchMode = ref(false), targetQueue = ref<Queue>('reviews');
const snapshot = ref<AdminPublication | null>(null), previewLoading = ref(false), previewError = ref('');
const mediaFailed = ref(false), mediaVersion = ref(0);
const action = ref(''), note = ref(''), confirmed = ref(false), actionError = ref('');
const errorAlert = ref<HTMLElement | null>(null);
const saving = ref(false), checking = ref(false), needsCheck = ref(false), checked = ref(false);
const busy = computed(() => saving.value || checking.value);
const reviewRequest = ref<PendingReview | null>(null);
const reportRequest = ref<PendingModeration | null>(null), reportOriginal = ref<ModerationResult | null>(null);
const reportOriginalMissing = ref(false), originalReason = ref(''), originalRejected = ref(false), originalResult = ref('');
const result = ref<ModerationBatch | null>(null), inspection = ref<Row[]>([]);
let disposed = false, reviewEpoch = 0, previewVersion = 0;
const versions = { reviews: 0, moderation: 0, reports: 0 };
const reviewScope = () => `${session.admin?.id || ''}:${session.generation || 0}:${reviewEpoch}`;
const reviewStorageKey = () => `starpage.admin.review.${session.admin?.id || ''}`;
const writable = computed(() => session.can(targetQueue.value === 'reports' ? 'reports.write' : 'reviews.write'));
const showActions = computed(() => writable.value && !needsCheck.value && !result.value &&
  (batchMode.value || selected.value && actionable(selected.value)) &&
  (targetQueue.value !== 'reviews' || session.can('works.preview')));
const machineReady = computed(() => !selected.value?.review?.machineStatus || selected.value.review.machineStatus === 'succeeded');
const actions = computed(() => targetQueue.value === 'reports'
  ? [
      { value: 'processing', label: '受理调查' }, { value: 'resolve', label: '标记已解决' },
      { value: 'take_down', label: '下架作品并解决' }, { value: 'reject', label: '驳回举报' },
    ]
  : [{ value: 'approve', label: '审核通过' }, { value: 'reject', label: '审核驳回' }]);
const originalAction = computed(() => {
  const value = reportRequest.value?.action || reviewRequest.value?.operation || action.value;
  return actions.value.find(item => item.value === value)?.label;
});

function rememberReview(value: PendingReview | null) {
  try {
    if (value) sessionStorage.setItem(reviewStorageKey(), JSON.stringify(value));
    else sessionStorage.removeItem(reviewStorageKey());
  } catch {}
}
function label(value: string) { return labels[value] || value; }
function machineLabel(value?: string) { return machineLabels[value || ''] || ''; }
function date(value?: string) {
  return value && Number.isFinite(Date.parse(value)) ? new Date(value).toLocaleString('zh-CN') : '—';
}
function actionable(row: Row) { return row.status === 'pending' || !!row.report && row.status === 'processing'; }

function normalize(queue: Queue, data: Array<ReviewItem | ModerationItem | Report>): Row[] {
  return data.map(item => {
    const common = { id: item.id, status: item.status, reason: item.reason };
    if (queue === 'reviews') {
      const review = item as ReviewItem;
      return { ...common, title: review.title, person: review.authorName, time: review.submittedAt, risk: review.risk, review };
    }
    if (queue === 'moderation') {
      const asset = item as ModerationItem;
      return { ...common, title: asset.name, person: asset.ownerName, time: asset.createdAt, risk: asset.risk, asset };
    }
    const report = item as Report;
    return { ...common, title: report.publicationTitle, person: report.reporterName, time: report.createdAt, report };
  });
}

async function load(queue = active.value) {
  if (saving.value || !tabs.value.some(tab => tab.key === queue)) return;
  const version = ++versions[queue];
  loading[queue] = true;
  errors[queue] = '';
  try {
    const data = await api.get<Array<ReviewItem | ModerationItem | Report>>(`/api/admin/v1/${queue}`, { status: status[queue] });
    if (disposed || version !== versions[queue]) return;
    rows[queue] = normalize(queue, data);
    loaded[queue] = true;
    if (queue === active.value) page.value = Math.min(page.value, pages.value);
    if (queue === 'reports') selection.value = selection.value.filter(id => rows.reports.some(row => row.id === id && actionable(row)));
  } catch (failure) {
    if (!disposed && version === versions[queue]) errors[queue] = formatApiError(failure);
  } finally {
    if (version === versions[queue]) loading[queue] = false;
  }
}

function clearSelection() {
  selection.value = [];
  const focusTarget = tableRegion.value ?? searchInput.value;
  focusTarget?.focus({ preventScroll: true });
}

function toggle(id: string) {
  if (!canSelect.value || busy.value) return;
  if (selection.value.includes(id)) selection.value = selection.value.filter(value => value !== id);
  else if (!atLimit.value) selection.value.push(id);
}

function togglePage() {
  if (!canSelect.value || busy.value) return;
  selection.value = allSelected.value || atLimit.value
    ? selection.value.filter(id => !pageIDs.value.includes(id))
    : [...new Set([...selection.value, ...pageIDs.value])].slice(0, selectionLimit);
}

async function loadPreview() {
  const record = selected.value?.review || selected.value?.report;
  const id = record?.publicationId, version = ++previewVersion;
  if (previewError.value) actionError.value = '';
  snapshot.value = null;
  previewError.value = '';
  previewLoading.value = false;
  if (!record || !id || !session.can('works.preview')) return;
  previewLoading.value = true;
  try {
    const data = await api.get<AdminPublication>(`/api/admin/v1/publications/${encodeURIComponent(id)}`);
    if (disposed || version !== previewVersion) return;
    if (data?.id !== id || data.workId && record.workId && data.workId !== record.workId) {
      throw new Error('快照与当前记录不一致，请重新读取。');
    }
    snapshot.value = data;
  } catch (failure) {
    if (!disposed && version === previewVersion) previewError.value = formatApiError(failure);
  } finally {
    if (version === previewVersion) previewLoading.value = false;
  }
}

function resetAction() {
  action.value = '';
  note.value = '';
  confirmed.value = false;
  actionError.value = '';
  result.value = null;
  inspection.value = [];
  checked.value = false;
  reviewRequest.value = null;
  reportRequest.value = null;
  reportOriginal.value = null;
  reportOriginalMissing.value = false;
  originalReason.value = '';
  originalRejected.value = false;
  originalResult.value = '';
  mediaFailed.value = false;
  message.value = '';
}

async function open(row: Row) {
  if (busy.value) return;
  if (needsCheck.value) {
    modalOpen.value = true;
    return;
  }
  targetQueue.value = active.value;
  selected.value = { ...row };
  targets.value = [{ ...row }];
  batchMode.value = false;
  resetAction();
  modalOpen.value = true;
  await loadPreview();
}

function openBatch() {
  if (busy.value || !session.can('reports.write')) return;
  if (needsCheck.value) {
    modalOpen.value = true;
    return;
  }
  targets.value = rows.reports.filter(row => selection.value.includes(row.id) && actionable(row)).map(row => ({ ...row }));
  if (!targets.value.length) return;
  targetQueue.value = 'reports';
  selected.value = null;
  batchMode.value = true;
  resetAction();
  modalOpen.value = true;
}

function close() {
  if (busy.value) return;
  previewVersion++;
  previewLoading.value = false;
  snapshot.value = null;
  modalOpen.value = false;
}

async function submit() {
  if (busy.value || needsCheck.value || result.value || !writable.value || !targets.value.length) return;
  if (!action.value || !confirmed.value || !note.value.trim() || [...note.value.trim()].length > 200) {
    actionError.value = '请选择操作，填写 1–200 字说明并确认。';
    return;
  }
  if (targetQueue.value === 'reviews') {
    if (!session.can('works.preview') || !snapshot.value || snapshot.value.id !== selected.value?.review?.publicationId || previewLoading.value || previewError.value) {
      actionError.value = '请先成功读取本次审核的发布快照。';
      return;
    }
    if (action.value === 'approve' && !machineReady.value) {
      actionError.value = '自动内容审核尚未成功完成，暂不能批准这份快照。';
      return;
    }
  }
  const queue = targetQueue.value, kind = action.value, ids = targets.value.map(row => row.id);
  const explanation = note.value.trim(), isBatch = batchMode.value, scope = reviewScope();
  saving.value = true;
  actionError.value = '';
  versions[queue]++;
  loading[queue] = false;
  try {
    if (queue === 'reports') {
      const report = selected.value?.report;
      reportRequest.value = {
        requestKey: createRequestKey(), operation: isBatch ? 'batch_report' : 'report', ids, action: kind,
        ...(!isBatch && report?.publicationId ? { publicationId: report.publicationId } : {}),
        ...(!isBatch && report?.updatedAt ? { expectedUpdatedAt: report.updatedAt } : {}),
      };
      originalReason.value = explanation;
      rememberModeration(session.admin?.id || '', 'reports', reportRequest.value);
      const request = moderationRequest(reportRequest.value, explanation);
      if (isBatch) {
        const response = await api.post<ModerationBatch>(request.url, request.body);
        if (disposed || scope !== reviewScope()) return;
        result.value = response;
      } else await api.post<Report>(request.url, request.body);
    } else {
      const body = kind === 'approve' ? { note: explanation } : { reason: explanation };
      if (queue === 'reviews' && selected.value?.review) {
        reviewRequest.value = { requestKey: createRequestKey(), workId: selected.value.review.workId, reviewId: ids[0], operation: kind };
        rememberReview(reviewRequest.value);
        Object.assign(body, { requestKey: reviewRequest.value.requestKey, publicationId: selected.value.review.publicationId });
      }
      await api.post(`/api/admin/v1/${queue}/${encodeURIComponent(ids[0])}/${kind}`, body);
    }
    if (disposed || scope !== reviewScope()) return;
    if (queue === 'reviews' || queue === 'reports') needsCheck.value = true;
    selection.value = [];
  } catch (failure) {
    if (disposed || scope !== reviewScope()) return;
    needsCheck.value = !(failure instanceof ApiError) || failure.commitUnconfirmed || failure.status >= 500 || failure.status === 409;
    actionError.value = needsCheck.value ? '结果未确认或记录已变化，请先查询核对，当前操作不会自动重放。' : formatApiError(failure);
    if (!needsCheck.value) clearPending();
    return;
  } finally {
    if (scope === reviewScope()) saving.value = false;
  }
  checking.value = true;
  await load(queue);
  if (disposed || scope !== reviewScope()) return;
  checking.value = false;
  if (errors[queue] && needsCheck.value) {
    actionError.value = '处理已提交，最新队列读取失败，请查询原操作结果。';
    return;
  }
  clearPending();
  needsCheck.value = false;
  message.value = result.value ? `批量完成：成功 ${result.value.succeeded}，失败 ${result.value.failed}。` : '处理完成。';
  if (!result.value) close();
}

function clearPending() {
  if (reviewRequest.value) rememberReview(null);
  if (reportRequest.value) rememberModeration(session.admin?.id || '', 'reports', null);
  reviewRequest.value = null;
  reportRequest.value = null;
}

async function inspect() {
  if (busy.value) return;
  const scope = reviewScope();
  checking.value = true;
  checked.value = false;
  actionError.value = '';
  originalResult.value = '';
  reportOriginalMissing.value = false;
  reportOriginal.value = null;
  inspection.value = [];
  try {
    const data = await api.get<Array<ReviewItem | ModerationItem | Report>>(`/api/admin/v1/${targetQueue.value}`, { status: 'all' });
    if (disposed || scope !== reviewScope()) return;
    const current = normalize(targetQueue.value, data);
    inspection.value = current.filter(row => targets.value.some(target => target.id === row.id));
    if (targetQueue.value === 'reports' && reportRequest.value) {
      const original = await queryModeration(reportRequest.value);
      if (disposed || scope !== reviewScope()) return;
      reportOriginal.value = original;
      reportOriginalMissing.value = !original;
      if (original?.batch) originalResult.value = `原操作已确认：成功 ${original.batch.succeeded}，失败 ${original.batch.failed}。`;
      else if (original) originalResult.value = `原操作已确认：${label(original.report?.status || '')}。`;
      else originalResult.value = originalRejected.value
        ? '原操作重试已被拒绝，当前没有回执。请核对最新举报状态。'
        : '暂未找到原操作回执。可以稍后再查，或填写上次相同说明后使用原操作重试。';
    }
    if (targetQueue.value === 'reviews' && reviewRequest.value) {
      const pending = reviewRequest.value;
      const original = await api.get<Omit<PendingReview, 'reviewId'> & { review?: ReviewItem } | null>(
        `/api/admin/v1/works/${encodeURIComponent(pending.workId)}/publication-commands/${encodeURIComponent(pending.requestKey)}`,
      );
      if (disposed || scope !== reviewScope()) return;
      if (original) {
        if (original.requestKey !== pending.requestKey || original.workId !== pending.workId ||
            original.operation !== pending.operation || original.review?.id !== pending.reviewId) {
          throw new Error('原请求结果与当前审核不一致，请继续核对。');
        }
        originalResult.value = `原请求已确认：${label(original.review.status)}`;
      } else originalResult.value = '暂未找到原请求记录，请结合最新处理状态核对。';
    }
    checked.value = !reportRequest.value || !!reportOriginal.value || originalRejected.value;
  } catch (failure) {
    if (!disposed && scope === reviewScope()) actionError.value = `查询失败：${formatApiError(failure)}`;
  } finally {
    if (scope === reviewScope()) checking.value = false;
  }
}

async function retryReportOriginal() {
  if (busy.value || !reportOriginalMissing.value || !reportRequest.value || !session.can('reports.write')) return;
  const reason = originalReason.value.trim();
  if (!reason || [...reason].length > 200) {
    actionError.value = '请填写上次相同的 1–200 字处理说明。';
    return;
  }
  const scope = reviewScope(), request = moderationRequest(reportRequest.value, reason);
  saving.value = true;
  actionError.value = '';
  originalRejected.value = false;
  try {
    await api.post(request.url, request.body);
  } catch (failure) {
    if (disposed || scope !== reviewScope()) return;
    originalRejected.value = failure instanceof ApiError && !failure.commitUnconfirmed && [404, 409].includes(failure.status);
    actionError.value = formatApiError(failure);
  } finally {
    if (scope === reviewScope()) saving.value = false;
  }
  if (!disposed && scope === reviewScope()) await inspect();
}

function accept() {
  if (!checked.value || busy.value) return;
  clearPending();
  needsCheck.value = false;
  close();
  void load(targetQueue.value);
  restoreReportModeration();
}

function restoreReview() {
  if (!session.admin?.id) return;
  try {
    const pending = JSON.parse(sessionStorage.getItem(reviewStorageKey()) || 'null');
    if (!pending || typeof pending.requestKey !== 'string' || !/^[A-Za-z0-9_-]{8,100}$/.test(pending.requestKey) ||
        typeof pending.reviewId !== 'string' || typeof pending.workId !== 'string' || !pending.reviewId || !pending.workId ||
        pending.reviewId.length > 200 || pending.workId.length > 200 || !['approve', 'reject'].includes(pending.operation)) return;
    reviewRequest.value = pending;
    targetQueue.value = 'reviews';
    batchMode.value = false;
    needsCheck.value = true;
    modalOpen.value = true;
    targets.value = [{ id: pending.reviewId, title: '待核对的发布审核', person: '', status: '', time: '' }];
    selected.value = null;
    actionError.value = '上次审核结果尚未确认，请查询原请求及最新处理状态。';
  } catch {}
}

function restoreReportModeration() {
  if (needsCheck.value) return;
  const pending = restoreModeration(session.admin?.id || '', 'reports');
  if (!pending) return;
  resetAction();
  reportRequest.value = pending;
  targetQueue.value = 'reports';
  batchMode.value = pending.operation === 'batch_report';
  targets.value = pending.ids.map(id => ({ id, title: '待核对的举报', person: '', status: '', time: '' }));
  selected.value = null;
  needsCheck.value = true;
  modalOpen.value = true;
  actionError.value = '上次举报处置尚未确认，请查询原操作及最新处理状态。';
}

function initialize() {
  restoreReview();
  restoreReportModeration();
  if (!tabs.value.some(tab => tab.key === active.value) && tabs.value[0]) active.value = tabs.value[0].key;
  else void load();
}

watch([active, () => status[active.value]] as const, ([queue], [previous]) => {
  page.value = 1;
  if (queue !== previous) query.value = '';
  else {
    rows[queue] = [];
    loaded[queue] = false;
  }
  selection.value = [];
  message.value = '';
  void load();
});
watch(query, () => { page.value = 1; });
watch(actionError, value => { if (value) errorAlert.value?.focus(); }, { flush: 'post' });
watch([action, note], () => {
  confirmed.value = false;
  if (!needsCheck.value) actionError.value = '';
}, { flush: 'sync' });
watch([() => session.admin?.id, () => session.generation], () => {
  reviewEpoch++;
  previewVersion++;
  for (const { key } of queues) {
    versions[key]++;
    rows[key] = [];
    loaded[key] = loading[key] = false;
    errors[key] = '';
  }
  snapshot.value = null;
  previewLoading.value = false;
  previewError.value = '';
  selected.value = null;
  selection.value = [];
  targets.value = [];
  query.value = '';
  page.value = 1;
  modalOpen.value = saving.value = checking.value = needsCheck.value = false;
  resetAction();
  initialize();
});
onMounted(initialize);
onBeforeRouteLeave(() => session.signedIn === false || !busy.value && !needsCheck.value);
onBeforeUnmount(() => {
  disposed = true;
  reviewEpoch++;
  previewVersion++;
  for (const { key } of queues) versions[key]++;
});
</script>

<template>
  <div class="content-admin">
    <header class="admin-page-head">
      <h2>审核与举报</h2>
      <button class="admin-secondary" :disabled="loading[active] || busy || !tabs.length" @click="load()">
        <AdminIcon name="refresh" :size="17" />刷新当前队列
      </button>
    </header>
    <div v-if="message && !modalOpen" class="console-message" role="status">{{ message }}</div>
    <div v-if="needsCheck && !modalOpen" class="console-error" role="alert">
      有处理结果待核对。<button @click="modalOpen = true">打开待核对操作</button>
    </div>

    <p v-if="!tabs.length" class="console-message" role="status">当前角色没有队列查看权限。</p>
    <section v-else class="admin-panel content-directory" aria-label="内容审核">
      <div class="content-tabbar">
        <div class="content-tabs" role="group" aria-label="审核队列类型">
          <button v-for="tab in tabs" :key="tab.key" :aria-pressed="active === tab.key" :disabled="busy" @click="active = tab.key">
            <AdminIcon :name="tab.icon" :size="17" />{{ tab.label }}
          </button>
        </div>
        <span v-if="!queueWritable" class="content-readonly"><AdminIcon name="lock" :size="15" />只读</span>
      </div>
      <form class="console-filters" role="search" @submit.prevent>
        <label>
          搜索当前队列
          <input ref="searchInput" v-model="query" type="search" placeholder="标题、姓名、原因或 ID" :disabled="busy" />
        </label>
        <label>
          处理状态
          <select v-model="status[active]" :disabled="busy">
            <option v-for="value in statuses" :key="value" :value="value">{{ label(value) }}</option>
          </select>
        </label>
        <button class="admin-secondary" type="button" :disabled="busy || !query && status[active] === 'pending'" @click="query = ''; status[active] = 'pending'">重置</button>
      </form>

      <div v-if="errors[active]" class="console-error" role="alert">
        <span>{{ loaded[active] ? '刷新失败，仍显示上次读取的结果。' : '当前队列读取失败。' }}{{ errors[active] }}</span>
        <button :disabled="busy" @click="load()">重试当前队列</button>
      </div>
      <div v-if="canSelect && selection.length" ref="selectionBar" class="console-selection">
        <span role="status">
          已选 <strong>{{ selection.length }}</strong> / {{ selectionLimit }} 条{{ atLimit ? '，已达上限' : '' }}
          <template v-if="outsideFilter">（含搜索范围外 {{ outsideFilter }} 条）</template>
        </span>
        <button class="admin-primary small" :disabled="busy || loading[active]" @click="openBatch">批量处理举报</button>
        <button class="admin-text-btn" :disabled="busy" @click="clearSelection">清除选择</button>
      </div>
      <div v-else-if="loaded[active] && filtered.length" class="content-results">
        <span role="status">{{ loading[active] ? '正在更新队列…' : `${filtered.length} 个匹配结果` }}</span>
        <span v-if="pages > 1">第 {{ page }} / {{ pages }} 页</span>
      </div>

      <p v-if="loading[active] && !loaded[active]" class="console-loading" role="status">正在读取队列…</p>
      <div
        v-else-if="visible.length" ref="tableRegion" class="console-table-wrap"
        tabindex="0" role="region" aria-label="审核队列"
        :style="{ '--selection-height': selectionHeight + 'px' }"
      >
        <table class="admin-table content-admin-table content-review-table" :aria-busy="loading[active]">
          <thead>
            <tr>
              <th scope="col">
                <div class="content-identity">
                  <label v-if="canSelect" class="content-select">
                    <input
                      class="content-checkbox" type="checkbox" aria-label="选择本页可处理举报"
                      :checked="allSelected" :indeterminate="pageSelected > 0 && !allSelected"
                      :disabled="busy || loading[active] || !pageIDs.length || atLimit && !pageSelected" @change="togglePage"
                    />
                    <span class="content-mobile-label">选择本页可处理举报</span>
                  </label>
                  <span class="content-column-label">内容</span>
                </div>
              </th>
              <th scope="col">{{ active === 'reports' ? '举报人' : '作者' }}</th>
              <th scope="col">{{ active === 'reports' ? '处理状态' : '状态 / 风险' }}</th>
              <th scope="col">提交时间</th>
              <th scope="col">操作</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="row in visible" :key="row.id" :class="{ 'content-selected': selection.includes(row.id) }">
              <td>
                <div class="content-identity">
                  <label v-if="canSelect && actionable(row)" class="content-select">
                    <input
                      class="content-checkbox" type="checkbox" :aria-label="`选择举报${row.id}`" :checked="selection.includes(row.id)"
                      :disabled="busy || loading[active] || atLimit && !selection.includes(row.id)" @change="toggle(row.id)"
                    />
                  </label>
                  <span v-if="row.asset" class="content-format" aria-hidden="true"><AdminIcon :name="row.asset.kind" /></span>
                  <div>
                    <strong>{{ row.title }}</strong>
                    <code>{{ row.id }}</code>
                    <small v-if="row.reason" class="content-reason">{{ row.reason }}</small>
                  </div>
                </div>
              </td>
              <td>
                <span class="content-mobile-label">{{ active === 'reports' ? '举报人' : '作者' }}</span>{{ row.person || '—' }}
                <small v-if="row.asset">{{ label(row.asset.kind) }}</small>
              </td>
              <td>
                <span class="admin-status" :class="row.status">{{ label(row.status) }}</span>
                <small v-if="row.risk" class="content-risk" :data-risk="row.risk">{{ label(row.risk) }}</small>
                <small v-if="row.review?.machineStatus && actionable(row)">{{ machineLabel(row.review.machineStatus) }}</small>
              </td>
              <td><span class="content-mobile-label">提交时间</span><time>{{ date(row.time) }}</time></td>
              <td>
                <div class="content-actions">
                  <button class="admin-text-btn" :disabled="busy" @click="open(row)">
                    {{ actionable(row) && queueWritable ? '查看并处理' : '查看记录' }}<AdminIcon name="chevron-right" :size="15" />
                  </button>
                </div>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
      <div v-else-if="!errors[active]" class="console-empty content-empty" role="status">
        <AdminIcon :name="active === 'reports' ? 'flag' : 'shield'" :size="30" />
        <span>当前条件下没有记录。</span>
        <button v-if="query" class="admin-text-btn" @click="query = ''">清空搜索</button>
        <button v-else-if="status[active] !== 'all'" class="admin-text-btn" @click="status[active] = 'all'">查看全部状态</button>
      </div>
      <nav v-if="pages > 1" class="console-pagination" aria-label="审核分页">
        <button class="admin-secondary small" :disabled="page <= 1 || loading[active]" @click="changePage(page - 1)">上一页</button>
        <span aria-live="polite">{{ page }} / {{ pages }}</span>
        <button class="admin-secondary small" :disabled="page >= pages || loading[active]" @click="changePage(page + 1)">下一页</button>
      </nav>
    </section>

    <AdminModal
      :open="modalOpen" :title="batchMode ? '批量处理举报' : '内容复核'"
      :width="batchMode || needsCheck ? '720px' : '1060px'" :busy="busy" @close="close"
    >
      <div v-if="modalOpen" class="content-detail">
        <div v-if="actionError" ref="errorAlert" tabindex="-1" class="console-error" role="alert">{{ actionError }}</div>
        <template v-if="needsCheck || batchMode && !result">
          <section class="content-scope" aria-label="处理目标">
            <h3>
              {{ needsCheck ? originalAction : '已选举报' }}
              <span v-if="batchMode"> · {{ targets.length }} 条</span>
            </h3>
            <ul class="content-targets" :tabindex="targets.length > 1 ? 0 : undefined">
              <li v-for="row in targets" :key="row.id">
                <div>
                  <strong>{{ row.title }}</strong>
                  <code>{{ row.id }}</code>
                  <p v-if="row.reason">{{ row.reason }}</p>
                </div>
                <span v-if="!needsCheck && row.status" class="admin-status" :class="row.status">{{ label(row.status) }}</span>
              </li>
            </ul>
          </section>
        </template>

        <template v-if="needsCheck">
          <button class="admin-secondary" :disabled="busy" @click="inspect">
            <AdminIcon name="refresh" :size="16" />{{ checking ? '正在核对…' : '查询最新处理状态' }}
          </button>
          <p v-if="originalResult" class="console-message" role="status">{{ originalResult }}</p>
          <ul v-if="reportOriginal?.batch?.errors?.length" class="content-lines content-failures" aria-label="原操作失败明细" tabindex="0">
            <li v-for="(line, index) in reportOriginal.batch.errors" :key="index">{{ line }}</li>
          </ul>
          <ul v-if="inspection.length" class="content-lines" aria-label="最新处理状态" tabindex="0">
            <li v-for="row in inspection" :key="row.id">
              <strong>{{ row.title }}</strong> · {{ label(row.status) }}
              <code>{{ row.id }}</code>
              <p v-if="row.report?.resolution || row.reason">{{ row.report?.resolution || row.reason }}</p>
            </li>
          </ul>
          <p v-if="checked && inspection.length !== targets.length" class="content-notice">部分记录未在本次查询中返回，请结合审计进一步核对。</p>
          <template v-if="reportRequest && reportOriginalMissing && !reportOriginal && writable">
            <label class="admin-field">
              <span>上次相同的处理说明</span>
              <textarea v-model="originalReason" maxlength="200" rows="3" :disabled="busy" />
            </label>
            <button class="admin-secondary" :disabled="busy || !originalReason.trim()" @click="retryReportOriginal">使用原举报操作重试</button>
          </template>
        </template>
        <template v-else-if="result">
          <strong class="content-outcome" role="status">{{ message }}</strong>
          <ul v-if="result.errors?.length" class="content-lines content-failures" aria-label="失败明细" tabindex="0">
            <li v-for="(line, index) in result.errors" :key="index">{{ line }}</li>
          </ul>
        </template>
        <template v-else>
          <div v-if="selected" class="content-heading">
            <div>
              <h3>{{ selected.title }}</h3>
              <code>{{ selected.id }}</code>
            </div>
            <span class="admin-status" :class="selected.status">{{ label(selected.status) }}</span>
          </div>

          <div class="content-layout" :class="{ 'content-single': batchMode }">
            <section v-if="selected" class="content-source" aria-label="复核内容">
              <template v-if="selected.report">
                <div class="content-report">
                  <h4>举报原因</h4>
                  <p>{{ selected.reason || '未填写' }}</p>
                  <p>举报说明：{{ selected.report.detail || '未填写' }}</p>
                  <div
                    v-if="selected.report.evidence?.length" :key="mediaVersion" class="content-evidence"
                    @error.capture="mediaFailed = true"
                  >
                    <a v-for="url in selected.report.evidence" :key="url" v-media-href="url" target="_blank" rel="noopener">
                      <img v-media-src="url" alt="举报证据，点击查看原图" />
                    </a>
                  </div>
                  <p v-if="selected.report.resolution" class="content-notice">处理结果：{{ selected.report.resolution }}</p>
                </div>
              </template>

              <div v-if="selected.asset" :key="mediaVersion" class="content-asset" @error.capture="mediaFailed = true">
                <img v-if="selected.asset.kind === 'image'" v-media-src="selected.asset.url" :alt="selected.asset.name" class="content-media" />
                <audio v-else-if="selected.asset.kind === 'audio'" v-media-src="selected.asset.url" controls preload="none" :aria-label="selected.asset.name" />
                <video v-else-if="selected.asset.kind === 'video'" v-media-src="selected.asset.url" controls preload="none" class="content-media" :aria-label="selected.asset.name" />
                <p>{{ label(selected.asset.kind) }} · {{ selected.asset.mimeType }} · {{ (selected.asset.size / 1024).toFixed(1) }} KB</p>
                <a v-media-href="selected.asset.url" class="admin-secondary small" target="_blank" rel="noopener">
                  打开素材原文件<AdminIcon name="external" :size="15" />
                </a>
              </div>
              <div v-if="mediaFailed" class="console-error" role="alert">
                <span>{{ selected.asset ? '素材' : '举报证据' }}读取失败，请重新核对。</span>
                <button :disabled="busy" @click="mediaFailed = false; mediaVersion++">重新读取</button>
              </div>

              <template v-if="!selected.asset">
                <p v-if="!session.can('works.preview')" class="content-notice">当前角色没有内容预览权限。</p>
                <p v-else-if="previewLoading" class="console-loading" role="status">读取对应发布快照…</p>
                <div v-else-if="previewError" class="console-error" role="alert">
                  <span>{{ previewError }}</span><button :disabled="busy" @click="loadPreview">重试快照预览</button>
                </div>
                <template v-else-if="snapshot">
                  <p class="content-snapshot">
                    <strong>版本 {{ snapshot.revision }}</strong>
                    <span>{{ label(snapshot.status) }}</span>
                    <code>本次记录对应快照：{{ snapshot.id }}</code>
                  </p>
                  <ContentPreview :pages="snapshot.pages || []" label="复核快照" />
                </template>
                <p v-else class="content-notice">当前记录缺少发布快照标识，请刷新队列后核对。</p>
              </template>
            </section>

            <aside class="content-aside" aria-label="处理信息">
              <template v-if="selected">
                <dl class="content-facts">
                  <dt>{{ selected.report ? '举报人' : '提交人' }}</dt><dd>{{ selected.person || '—' }}</dd>
                  <dt>提交时间</dt><dd>{{ date(selected.time) }}</dd>
                  <template v-if="selected.report?.resolvedAt">
                    <dt>处理时间</dt><dd>{{ date(selected.report.resolvedAt) }}</dd>
                  </template>
                  <template v-if="!selected.report">
                    <dt>风险</dt>
                    <dd class="content-risk" :data-risk="selected.risk">{{ selected.risk ? label(selected.risk) : '未提供风险标记' }}</dd>
                    <dt>原因</dt><dd>{{ selected.reason || '未填写' }}</dd>
                    <dt>审核人</dt><dd>{{ selected.review?.reviewerName || selected.asset?.reviewerName || '尚未处理' }}</dd>
                    <template v-if="selected.review?.reviewedAt || selected.asset?.reviewedAt">
                      <dt>审核时间</dt><dd>{{ date(selected.review?.reviewedAt || selected.asset?.reviewedAt) }}</dd>
                    </template>
                  </template>
                </dl>
                <p v-if="selected.review?.machineStatus" class="content-notice" :class="{ 'content-attention': !machineReady }" role="status">
                  {{ machineLabel(selected.review.machineStatus) }}<span v-if="!machineReady">，自动审核成功后才能批准。</span>
                </p>
                <p v-if="!writable && actionable(selected)" class="content-notice">当前角色仅可查看记录。</p>
              </template>
              <fieldset v-if="showActions" class="content-fields" :disabled="busy" aria-label="处理决定">
                <label class="admin-field">
                  <span>处理动作</span>
                  <select v-model="action">
                    <option value="">请选择</option>
                    <option
                      v-for="option in actions" :key="option.value" :value="option.value"
                      :disabled="option.value === 'processing' && selected?.status === 'processing' || option.value === 'approve' && targetQueue === 'reviews' && !machineReady"
                    >{{ option.label }}</option>
                  </select>
                </label>
                <p v-if="action === 'take_down'" class="content-notice content-danger">会停止该作品的全部公开快照，并取消尚未完成的发布审核。</p>
                <label class="admin-field">
                  <span>处理说明<small aria-hidden="true">{{ note.length }} / 200</small></span>
                  <textarea v-model="note" maxlength="200" rows="3" placeholder="填写检查结果或处置依据" />
                </label>
                <label class="console-check">
                  <input v-model="confirmed" type="checkbox" />
                  <span>已查看对应内容或证据，并核对处理动作和说明。</span>
                </label>
              </fieldset>
            </aside>
          </div>
        </template>
      </div>
      <template #footer>
        <button class="admin-secondary" :disabled="busy || needsCheck" @click="close">关闭</button>
        <button v-if="needsCheck" class="admin-primary" :disabled="!checked || busy" @click="accept">已核对，更新队列</button>
        <button
          v-else-if="showActions" class="admin-primary" :class="{ danger: action === 'take_down' || action === 'reject' }"
          :disabled="busy || !confirmed || previewLoading || action === 'approve' && targetQueue === 'reviews' && !machineReady"
          @click="submit"
        >{{ busy ? '处理中…' : '确认处理' }}</button>
      </template>
    </AdminModal>
  </div>
</template>
