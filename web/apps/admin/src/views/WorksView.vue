<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, reactive, ref, watch } from 'vue';
import { useSelectionTable } from '../lib/selection-table';
import { onBeforeRouteLeave } from 'vue-router';
import { ApiError, createRequestKey, formatApiError } from '@starpage/api-client';
import AdminIcon from '../components/AdminIcon.vue';
import AdminModal from '../components/AdminModal.vue';
import ContentPreview from '../components/ContentPreview.vue';
import ContentRecovery from '../components/ContentRecovery.vue';
import { api, SITE_BASE_URL } from '../lib/api';
import { useAdminSession } from '../stores/session';
import { moderationRequest, queryModeration, rememberModeration, restoreModeration } from '../lib/moderation';
import type { PendingModeration, ModerationBatch, ModerationResult } from '../lib/moderation';
import type { Work, AdminWorkDetail } from '../types';
import { useAdminContentOperations, type AdminContentReceipt } from '../lib/content-operations';
import './content/operations.css';

const actionTitles = {
  takedown: '下架作品', restore: '恢复公开', edit: '标签与分类', 'trash-restore': '从回收站恢复',
  purge: '彻底删除作品', 'batch-takedown': '批量下架作品', 'batch-restore': '批量恢复公开',
};
type Action = keyof typeof actionTitles;
const labels: Record<string, string> = {
  book: '星页', video: '视频', card: '卡牌', image: '图片', audio: '音频',
  draft: '草稿', pending: '审核中', published: '已发布', rejected: '已驳回', archived: '已归档',
  unpublished: '已撤回', superseded: '已替代', removed: '举报下架',
};
const kinds = ['book', 'video', 'card', 'image', 'audio'];
const selectionLimit = 50;
const pageSize = 20;
const session = useAdminSession();
const rows = ref<Work[]>([]);
const loading = ref(false), loaded = ref(false), error = ref(''), message = ref('');
const view = ref<'active' | 'trash'>('active');
const query = ref(''), search = ref(''), status = ref('all'), type = ref('all');
const page = ref(1), selection = ref<string[]>([]);
const pages = computed(() => Math.max(1, Math.ceil(rows.value.length / pageSize)));
const { tableRegion, selectionBar, selectionHeight, changePage } = useSelectionTable(page, pages);
const visible = computed(() => rows.value.slice((page.value - 1) * pageSize, page.value * pageSize));
const canSelect = computed(() => view.value === 'active' && session.can('reviews.write'));
const hasFilters = computed(() => Boolean(query.value || search.value || view.value === 'active' && (status.value !== 'all' || type.value !== 'all')));
const pageSelected = computed(() => visible.value.filter(row => selection.value.includes(row.id)).length);
const allSelected = computed(() => visible.value.length > 0 && pageSelected.value === visible.value.length);
const atLimit = computed(() => selection.value.length >= selectionLimit);

const detailOpen = ref(false), detail = ref<AdminWorkDetail | null>(null), detailID = ref('');
const detailLoading = ref(false), detailError = ref(''), previewMode = ref('draft');
const actionOpen = ref(false), action = ref<Action>('takedown'), targets = ref<Work[]>([]);
const saving = ref(false), checking = ref(false), needsCheck = ref(false), checked = ref(false);
const confirmed = ref(false), actionError = ref('');
const errorAlert = ref<HTMLElement | null>(null);
const emptyForm = { reason: '', tags: '', style: '', ageRange: '', seriesId: '', confirmTitle: '' };
const form = reactive({ ...emptyForm });
const tags = computed(() => form.tags.split(/[、,，]/).map(value => value.trim()).filter(Boolean));
const series = ref<Array<{ series: { id: string; title: string; ownerId: string } }>>([]);
const seriesLoading = ref(false), seriesError = ref('');
const ownedSeries = computed(() => series.value.filter(row => row.series.ownerId === targets.value[0]?.ownerId));
const batch = ref<ModerationBatch | null>(null), inspection = ref<string[]>([]);
const moderationPending = ref<PendingModeration | null>(null), moderationOriginal = ref<ModerationResult | null>(null);
const originalMissing = ref(false), originalReason = ref(''), originalRejected = ref(false), originalMessage = ref('');
const contentEditing = ref(false), contentOriginal = ref<AdminContentReceipt | null>(null), contentCurrent = ref<Work | null>(null);
let disposed = false, listVersion = 0, detailVersion = 0, seriesVersion = 0, workEpoch = 0;
const workScope = () => `${session.admin?.id || ''}:${session.generation || 0}:${workEpoch}`;
const contentAction = useAdminContentOperations({
  adminID: () => session.admin?.id,
  generation: () => session.generation,
  storageID: 'works',
  canWrite: () => session.signedIn !== false && session.can('works.write'),
  confirmed: refreshContentAfter,
});
const contentBusy = computed(() => contentAction.submitting.value || contentAction.checking.value);
const busy = computed(() => saving.value || checking.value || contentBusy.value);
const contentRecoveryOpen = computed(() => needsCheck.value && contentAction.needsCheck.value && !contentEditing.value && !moderationPending.value);
const actionTitle = computed(() => actionTitles[action.value]);
const destructive = computed(() => ['purge', 'takedown', 'batch-takedown'].includes(action.value));
const actionNotice = computed(() => {
  switch (action.value) {
    case 'edit': return '仅修改作品分类。已发布快照保持原内容，新的分类随后续发布生效。';
    case 'trash-restore': return '恢复后作品将进入草稿，原发布快照继续归档。';
    case 'restore':
    case 'batch-restore': return '仅恢复曾经审核通过的撤回快照。系统会重新核验作者、素材与审核状态。';
    case 'purge': return '彻底删除不可撤销。关联实体订单、存证或执行中任务时服务器会拒绝删除。';
    default: return '下架会停止所选作品的全部公开快照，并撤销尚未完成的发布审核。';
  }
});
const actionPublication = computed(() => {
  if (moderationPending.value) return moderationPending.value.publicationId;
  const current = detail.value;
  if (!current || current.work.id !== targets.value[0]?.id) return;
  if (action.value === 'restore') return current.restorablePublicationId;
  if (action.value === 'takedown') return current.publicPublicationId;
});

function permission(kind: Action) {
  return ['edit', 'trash-restore', 'purge'].includes(kind) ? 'works.write' : 'reviews.write';
}
function label(value: string) { return labels[value] || value; }
function date(value?: string) {
  return value && Number.isFinite(Date.parse(value)) ? new Date(value).toLocaleString('zh-CN') : '—';
}

async function load() {
  if (saving.value) return;
  const version = ++listVersion;
  loading.value = true;
  error.value = '';
  try {
    const values = view.value === 'trash'
      ? await api.get<Work[]>('/api/admin/v1/works/trash', { q: search.value })
      : await api.get<Work[]>('/api/admin/v1/works', { q: search.value, status: status.value, type: type.value });
    if (disposed || version !== listVersion) return;
    rows.value = values;
    loaded.value = true;
    page.value = Math.min(page.value, pages.value);
    selection.value = selection.value.filter(id => values.some(row => row.id === id));
  } catch (failure) {
    if (!disposed && version === listVersion) error.value = formatApiError(failure);
  } finally {
    if (version === listVersion) loading.value = false;
  }
}

function refreshFilters() {
  search.value = query.value.trim();
  page.value = 1;
  selection.value = [];
  rows.value = [];
  loaded.value = false;
  message.value = '';
  void load();
}

function submitSearch() {
  if (saving.value) return;
  refreshFilters();
}

function resetSearch() {
  query.value = '';
  search.value = '';
  if (view.value === 'active' && (type.value !== 'all' || status.value !== 'all')) {
    type.value = 'all';
    status.value = 'all';
  } else refreshFilters();
}

function clearSelection() {
  selection.value = [];
  tableRegion.value?.focus({ preventScroll: true });
}

function toggle(id: string) {
  if (!canSelect.value || busy.value) return;
  if (selection.value.includes(id)) selection.value = selection.value.filter(value => value !== id);
  else if (!atLimit.value) selection.value.push(id);
}

function togglePage() {
  if (!canSelect.value || busy.value) return;
  const ids = visible.value.map(row => row.id);
  selection.value = allSelected.value || atLimit.value
    ? selection.value.filter(id => !ids.includes(id))
    : [...new Set([...selection.value, ...ids])].slice(0, selectionLimit);
}

async function openDetail(work: Work) {
  if (busy.value) return;
  detailID.value = work.id;
  detailOpen.value = true;
  detail.value = null;
  previewMode.value = 'draft';
  await loadDetail();
}

async function loadDetail() {
  const id = detailID.value, version = ++detailVersion;
  detailLoading.value = true;
  detailError.value = '';
  try {
    const value = await api.get<AdminWorkDetail>(`/api/admin/v1/works/${encodeURIComponent(id)}`);
    if (disposed || version !== detailVersion) return;
    if (value.work?.id !== id) throw new Error('作品详情与所选记录不一致，请重新读取。');
    detail.value = value;
    if (!value.publication) previewMode.value = 'draft';
  } catch (failure) {
    if (!disposed && version === detailVersion) detailError.value = formatApiError(failure);
  } finally {
    if (version === detailVersion) detailLoading.value = false;
  }
}

async function loadSeries() {
  const version = ++seriesVersion;
  seriesLoading.value = true;
  seriesError.value = '';
  series.value = [];
  try {
    const value = await api.get<typeof series.value>('/api/admin/v1/series');
    if (!disposed && version === seriesVersion) series.value = value;
  } catch (failure) {
    if (!disposed && version === seriesVersion) seriesError.value = formatApiError(failure);
  } finally {
    if (version === seriesVersion) seriesLoading.value = false;
  }
}

function clearModeration() {
  rememberModeration(session.admin?.id || '', 'works', null);
  moderationPending.value = null;
  moderationOriginal.value = null;
  originalMissing.value = false;
  originalRejected.value = false;
  originalMessage.value = '';
  originalReason.value = '';
}

function openAction(kind: Action, work?: Work) {
  if (busy.value || !session.can(permission(kind))) return;
  if (needsCheck.value || contentAction.needsCheck.value) {
    actionOpen.value = true;
    return;
  }
  targets.value = work ? [{ ...work }] : rows.value.filter(row => selection.value.includes(row.id)).map(row => ({ ...row }));
  if (!targets.value.length) return;
  action.value = kind;
  Object.assign(form, {
    ...emptyForm, tags: (work?.tags || []).join('、'), style: work?.style || '',
    ageRange: work?.ageRange || '', seriesId: work?.seriesId || '',
  });
  confirmed.value = false;
  actionError.value = '';
  message.value = '';
  batch.value = null;
  checked.value = false;
  inspection.value = [];
  contentOriginal.value = null;
  contentCurrent.value = null;
  contentEditing.value = false;
  actionOpen.value = true;
  if (kind === 'edit') void loadSeries();
}

async function execute() {
  const kind = action.value, target = targets.value[0], reason = form.reason.trim();
  if (!target || busy.value || batch.value || contentOriginal.value || !session.can(permission(kind))) return;
  if (needsCheck.value && !contentEditing.value) return;
  if (!confirmed.value) {
    actionError.value = '请先核对受影响作品并勾选确认。';
    return;
  }
  if (kind === 'purge' && form.confirmTitle !== target.title) {
    actionError.value = '请输入作品完整标题确认彻底删除。';
    return;
  }
  if (kind === 'edit') {
    if (seriesLoading.value || seriesError.value) {
      actionError.value = '系列信息尚未成功读取，请重试后保存。';
      return;
    }
    if (tags.value.length > 12 || tags.value.some(tag => [...tag].length > 20)) {
      actionError.value = '最多设置 12 个标签，每个标签需为 1–20 个字符。';
      return;
    }
    await executeContent(target, {
      tags: tags.value, style: form.style.trim(), ageRange: form.ageRange.trim(),
      seriesId: form.seriesId, expectedUpdatedAt: target.updatedAt,
    });
    return;
  }
  if (kind === 'purge' || kind === 'trash-restore') {
    await executeContent(target, {});
    return;
  }
  if (!reason || [...reason].length > 200) {
    actionError.value = '请填写 1–200 字的操作说明。';
    return;
  }

  const scope = workScope(), publicationId = actionPublication.value;
  saving.value = true;
  actionError.value = '';
  listVersion++;
  detailVersion++;
  loading.value = false;
  detailLoading.value = false;
  try {
    const isBatch = kind.startsWith('batch-');
    moderationPending.value = {
      requestKey: createRequestKey(),
      operation: kind.replace('-', '_') as PendingModeration['operation'],
      ids: targets.value.map(row => row.id),
      ...(!isBatch ? { expectedUpdatedAt: target.updatedAt, ...(publicationId ? { publicationId } : {}) } : {}),
    };
    originalReason.value = reason;
    rememberModeration(session.admin?.id || '', 'works', moderationPending.value);
    const request = moderationRequest(moderationPending.value, reason);
    if (isBatch) {
      const response = await api.post<ModerationBatch>(request.url, request.body);
      if (disposed || scope !== workScope()) return;
      batch.value = response;
    } else await api.post<Work>(request.url, request.body);
    if (disposed || scope !== workScope()) return;
    needsCheck.value = true;
    selection.value = [];
  } catch (failure) {
    if (disposed || scope !== workScope()) return;
    needsCheck.value = !(failure instanceof ApiError) || failure.commitUnconfirmed || failure.status >= 500 || failure.status === 409;
    actionError.value = needsCheck.value ? '结果未确认或状态已变化，请先查询核对，不要重复提交。' : formatApiError(failure);
    if (!needsCheck.value) clearModeration();
    return;
  } finally {
    if (scope === workScope()) saving.value = false;
  }

  checking.value = true;
  try {
    await load();
    if (disposed || scope !== workScope()) return;
    if (detailOpen.value) await loadDetail();
    if (disposed || scope !== workScope()) return;
    if (error.value || detailOpen.value && detailError.value) {
      actionError.value = '操作已提交，当前状态读取失败，请查询原操作结果。';
      return;
    }
    clearModeration();
    needsCheck.value = false;
    message.value = batch.value ? `批量完成：成功 ${batch.value.succeeded}，失败 ${batch.value.failed}。` : '操作已完成，作品状态已更新。';
    if (!batch.value) actionOpen.value = false;
  } finally {
    if (scope === workScope()) checking.value = false;
  }
}

async function inspect() {
  if (busy.value) return;
  if (contentAction.pending.value && !moderationPending.value) {
    await inspectContent();
    return;
  }
  const scope = workScope();
  checking.value = true;
  checked.value = false;
  inspection.value = [];
  originalMissing.value = false;
  originalMessage.value = '';
  moderationOriginal.value = null;
  if (action.value === 'edit') contentCurrent.value = null;
  actionError.value = '';
  try {
    if (moderationPending.value) {
      const original = await queryModeration(moderationPending.value);
      if (disposed || scope !== workScope()) return;
      moderationOriginal.value = original;
      originalMissing.value = !original;
      if (original?.batch) originalMessage.value = `原操作已确认：成功 ${original.batch.succeeded}，失败 ${original.batch.failed}。`;
      else if (original) originalMessage.value = `原操作已确认：${label(original.work?.status || '')}。`;
      else originalMessage.value = originalRejected.value
        ? '原操作重试已被拒绝，当前没有回执。请核对最新作品状态。'
        : '暂未找到原操作回执。可以稍后再查，或填写上次相同说明后使用原操作重试。';
    }
    const results = await Promise.all(targets.value.map(async work => {
      try {
        const value = await api.get<AdminWorkDetail>(`/api/admin/v1/works/${encodeURIComponent(work.id)}`);
        if (value.work?.id !== work.id) throw new Error('当前作品与原操作目标不一致，请继续核对。');
        if (action.value === 'edit' && scope === workScope()) contentCurrent.value = value.work;
        return `${value.work.title}（${work.id}）：${value.work.deletedAt ? '在回收站' : label(value.work.status)}，更新于 ${date(value.work.updatedAt)}`;
      } catch (failure) {
        if (failure instanceof ApiError && failure.status === 404) return `${work.title}（${work.id}）：服务器未找到该作品，请结合审计核对。`;
        throw failure;
      }
    }));
    if (disposed || scope !== workScope()) return;
    inspection.value = results;
    checked.value = !moderationPending.value || !!moderationOriginal.value || originalRejected.value;
  } catch (failure) {
    if (!disposed && scope === workScope()) actionError.value = `查询失败：${formatApiError(failure)}`;
  } finally {
    if (scope === workScope()) checking.value = false;
  }
}

async function retryOriginal() {
  if (busy.value || !originalMissing.value || !moderationPending.value || !session.can('reviews.write')) return;
  const reason = originalReason.value.trim();
  if (!reason || [...reason].length > 200) {
    actionError.value = '请填写上次相同的 1–200 字操作说明。';
    return;
  }
  const scope = workScope(), request = moderationRequest(moderationPending.value, reason);
  saving.value = true;
  actionError.value = '';
  originalRejected.value = false;
  try {
    await api.post(request.url, request.body);
  } catch (failure) {
    if (disposed || scope !== workScope()) return;
    originalRejected.value = failure instanceof ApiError && !failure.commitUnconfirmed && [404, 409].includes(failure.status);
    actionError.value = formatApiError(failure);
  } finally {
    if (scope === workScope()) saving.value = false;
  }
  if (!disposed && scope === workScope()) await inspect();
}

function accept() {
  if (!checked.value || busy.value) return;
  clearModeration();
  needsCheck.value = false;
  contentOriginal.value = null;
  contentEditing.value = false;
  actionOpen.value = false;
  restoreWorkContent();
  void load();
  if (detailOpen.value) void loadDetail();
}

async function refreshContentAfter(receipt: AdminContentReceipt) {
  const scope = workScope();
  saving.value = false;
  await load();
  if (disposed || scope !== workScope()) return;
  if (error.value) throw new Error('原操作已提交，作品列表读取失败，请继续查询原操作。');
  if (receipt.operation === 'purge_work') {
    contentCurrent.value = null;
    detail.value = null;
    detailOpen.value = false;
    return;
  }
  const value = await api.get<AdminWorkDetail>(`/api/admin/v1/works/${encodeURIComponent(receipt.workId || '')}`);
  if (disposed || scope !== workScope()) return;
  if (value.work?.id !== receipt.workId) throw new Error('当前作品与原操作目标不一致，请继续核对。');
  contentCurrent.value = value.work;
  if (detailOpen.value && detailID.value === value.work.id) detail.value = value;
}

async function executeContent(target: Work, payload: Record<string, unknown>) {
  if (contentEditing.value && !contentAction.canRetry.value) return;
  const scope = workScope(), kind = action.value;
  saving.value = true;
  actionError.value = '';
  listVersion++;
  detailVersion++;
  loading.value = false;
  detailLoading.value = false;
  try {
    const receipt = contentEditing.value
      ? await contentAction.retryOriginal(payload)
      : await contentAction.start({
          operation: kind === 'edit' ? 'curate_work' : kind === 'purge' ? 'purge_work' : 'restore_work',
          workId: target.id, expectedUpdatedAt: target.updatedAt,
        }, payload);
    if (disposed || scope !== workScope()) return;
    if (!receipt) {
      needsCheck.value = contentAction.needsCheck.value || contentAction.failedStatus.value === 409;
      actionError.value = contentAction.error.value;
      return;
    }
    needsCheck.value = false;
    contentEditing.value = false;
    contentOriginal.value = null;
    selection.value = [];
    actionOpen.value = false;
    message.value = '操作已完成，请以当前服务器记录为准。';
  } finally {
    if (scope === workScope()) saving.value = false;
  }
}

async function inspectContent() {
  if (busy.value) return;
  const scope = workScope();
  actionError.value = '';
  const receipt = await contentAction.inspect();
  if (!disposed && scope === workScope()) showReceipt(receipt);
}

function showReceipt(receipt: AdminContentReceipt | null) {
  if (!receipt) {
    actionError.value = contentAction.error.value;
    return;
  }
  needsCheck.value = false;
  contentEditing.value = false;
  contentOriginal.value = receipt;
  checked.value = true;
  confirmed.value = false;
  actionOpen.value = true;
}

async function editContent() {
  const original = contentAction.pending.value;
  if (!original || busy.value || !contentAction.canRetry.value) return;
  const scope = workScope();
  checking.value = true;
  actionError.value = '';
  try {
    const value = await api.get<AdminWorkDetail>(`/api/admin/v1/works/${encodeURIComponent(original.workId || '')}`);
    if (disposed || scope !== workScope()) return;
    if (!value.work || value.work.id !== original.workId) throw new Error('当前作品与原操作目标不一致，请继续核对。');
    targets.value = [{ ...value.work }];
    contentCurrent.value = value.work;
    if (!contentAction.hasOriginalBody.value) Object.assign(form, {
      tags: (value.work.tags || []).join('、'), style: value.work.style || '',
      ageRange: value.work.ageRange || '', seriesId: value.work.seriesId || '',
    });
    form.confirmTitle = '';
    confirmed.value = false;
    contentEditing.value = true;
    actionOpen.value = true;
    if (action.value === 'edit') await loadSeries();
  } catch (failure) {
    if (disposed || scope !== workScope()) return;
    if (failure instanceof ApiError && failure.status === 404 && contentAction.markTargetMissing(original.requestKey, original.workId || '')) {
      contentCurrent.value = null;
    } else contentAction.error.value = formatApiError(failure);
  } finally {
    if (scope === workScope()) checking.value = false;
  }
}

async function retryContent() {
  const original = contentAction.pending.value;
  if (!original || busy.value || !contentAction.canRetry.value) return;
  if (contentAction.needsInput.value || original.operation === 'purge_work') {
    await editContent();
    return;
  }
  const scope = workScope();
  const receipt = await contentAction.retryOriginal();
  if (!disposed && scope === workScope()) showReceipt(receipt);
}

function keepContentDraft() {
  if (busy.value || !contentCurrent.value || !session.can('works.write')) return;
  targets.value = [{ ...contentCurrent.value }];
  contentOriginal.value = null;
  contentEditing.value = false;
  needsCheck.value = false;
  checked.value = false;
  confirmed.value = false;
  actionError.value = '';
  void loadSeries();
}

function abandonContent() {
  if (!contentAction.canAbandon.value || !window.confirm('只清除本页恢复标识，不取消服务器操作。请先核对当前记录再决定是否重新提交。确定放弃本地恢复？')) return;
  const missing = contentAction.targetMissing.value;
  if (!contentAction.abandon()) return;
  contentEditing.value = false;
  checked.value = false;
  contentOriginal.value = null;
  if (missing) {
    needsCheck.value = false;
    actionOpen.value = false;
    contentCurrent.value = null;
    targets.value = [];
    Object.assign(form, emptyForm);
    actionError.value = '';
    message.value = '当前记录已不存在，已结束本页恢复。没有取消或重新提交服务器操作。';
    void load();
    return;
  }
  needsCheck.value = true;
  actionOpen.value = true;
  actionError.value = '已放弃本地恢复，尚未重新提交。请读取当前作品再决定下一步。';
}

function restoreWorkContent() {
  if (moderationPending.value) return;
  contentAction.restore();
  const original = contentAction.pending.value;
  if (!original) return;
  action.value = original.operation === 'curate_work' ? 'edit' : original.operation === 'purge_work' ? 'purge' : 'trash-restore';
  targets.value = [{ id: original.workId || '', title: '待核对作品' } as Work];
  needsCheck.value = true;
  actionOpen.value = true;
  contentEditing.value = false;
  contentOriginal.value = null;
  contentCurrent.value = null;
  checked.value = false;
  inspection.value = [];
}

function restoreWorkModeration() {
  const pending = restoreModeration(session.admin?.id || '', 'works');
  if (!pending) return;
  moderationPending.value = pending;
  action.value = pending.operation.replace('_', '-') as Action;
  targets.value = pending.ids.map(id => ({ id, title: '待核对作品' } as Work));
  needsCheck.value = true;
  actionOpen.value = true;
  actionError.value = '上次操作结果尚未确认，请查询原操作及当前作品状态。';
}

watch([view, status, type], refreshFilters);
watch(actionError, value => { if (value) errorAlert.value?.focus(); }, { flush: 'post' });
watch(form, () => {
  confirmed.value = false;
  if (!needsCheck.value) actionError.value = '';
}, { flush: 'sync' });
watch([() => session.admin?.id, () => session.generation], () => {
  workEpoch++;
  listVersion++;
  detailVersion++;
  seriesVersion++;
  contentAction.reset();
  rows.value = [];
  page.value = 1;
  loaded.value = false;
  detailOpen.value = false;
  detail.value = null;
  series.value = [];
  selection.value = [];
  targets.value = [];
  inspection.value = [];
  batch.value = null;
  query.value = search.value = message.value = actionError.value = '';
  saving.value = checking.value = checked.value = needsCheck.value = actionOpen.value = false;
  moderationPending.value = null;
  moderationOriginal.value = null;
  originalMissing.value = originalRejected.value = false;
  originalReason.value = originalMessage.value = '';
  contentEditing.value = false;
  contentOriginal.value = null;
  contentCurrent.value = null;
  Object.assign(form, emptyForm);
  restoreWorkModeration();
  restoreWorkContent();
  void load();
});
onBeforeRouteLeave(() => session.signedIn === false || !busy.value && !needsCheck.value && !contentAction.blocked.value);
onMounted(() => {
  restoreWorkModeration();
  restoreWorkContent();
  void load();
});
onBeforeUnmount(() => {
  disposed = true;
  workEpoch++;
  listVersion++;
  detailVersion++;
  seriesVersion++;
  contentAction.reset();
  contentOriginal.value = null;
  contentCurrent.value = null;
  Object.assign(form, emptyForm);
});
</script>

<template>
  <div class="content-admin">
    <header class="admin-page-head">
      <h2>作品管理</h2>
      <button class="admin-secondary" :disabled="loading || busy" @click="load">
        <AdminIcon name="refresh" :size="17" />刷新作品
      </button>
    </header>
    <div v-if="message && !actionOpen" class="console-message" role="status">{{ message }}</div>
    <div v-if="needsCheck && !actionOpen" class="console-error" role="alert">
      有作品操作结果待核对。<button @click="actionOpen = true">核对操作结果</button>
    </div>

    <section class="admin-panel content-directory" aria-label="作品管理列表">
      <div class="content-tabbar">
        <div class="content-tabs" role="group" aria-label="作品范围">
          <button :aria-pressed="view === 'active'" :disabled="busy" @click="view = 'active'">
            <AdminIcon name="book" :size="17" />作品列表
          </button>
          <button :aria-pressed="view === 'trash'" :disabled="busy" @click="view = 'trash'">
            <AdminIcon name="trash" :size="17" />回收站
          </button>
        </div>
        <span v-if="!session.can('works.write') && !canSelect" class="content-readonly"><AdminIcon name="lock" :size="15" />只读</span>
      </div>

      <form class="console-filters" role="search" @submit.prevent="submitSearch">
        <label>
          搜索作品
          <input v-model="query" type="search" :disabled="busy" placeholder="标题、作者或 ID" @keydown.enter="($event.isComposing) && $event.preventDefault()" />
        </label>
        <template v-if="view === 'active'">
          <label>
            作品状态
            <select v-model="status" :disabled="busy">
              <option value="all">全部状态</option>
              <option v-for="state in ['draft', 'pending', 'published', 'rejected']" :key="state" :value="state">{{ label(state) }}</option>
            </select>
          </label>
          <label>
            作品类型
            <select v-model="type" :disabled="busy">
              <option value="all">全部类型</option>
              <option v-for="kind in kinds" :key="kind" :value="kind">{{ label(kind) }}</option>
            </select>
          </label>
        </template>
        <button class="admin-primary" type="submit" :disabled="busy"><AdminIcon name="search" :size="17" />搜索</button>
        <button class="admin-secondary" type="button" :disabled="busy || !hasFilters" @click="resetSearch">重置</button>
      </form>

      <div v-if="error" class="console-error" role="alert">
        <span>{{ loaded ? '刷新失败，仍显示上次读取的结果。' : '作品列表读取失败。' }}{{ error }}</span>
        <button :disabled="busy" @click="load">重试作品列表</button>
      </div>
      <div v-if="canSelect && selection.length" ref="selectionBar" class="console-selection">
        <span role="status">已选 <strong>{{ selection.length }}</strong> / {{ selectionLimit }} 个{{ atLimit ? '，已达上限' : '' }}</span>
        <button class="admin-secondary small danger" :disabled="busy || loading" @click="openAction('batch-takedown')">批量下架</button>
        <button class="admin-secondary small" :disabled="busy || loading" @click="openAction('batch-restore')">批量恢复公开</button>
        <button class="admin-text-btn" :disabled="busy" @click="clearSelection">清除选择</button>
      </div>
      <div v-else-if="loaded && rows.length" class="content-results">
        <span role="status">{{ loading ? '正在更新作品…' : `${rows.length} 个结果` }}</span>
        <span v-if="pages > 1">第 {{ page }} / {{ pages }} 页</span>
      </div>

      <p v-if="loading && !loaded" class="console-loading" role="status">正在读取作品…</p>
      <div
        v-else-if="visible.length" ref="tableRegion" class="console-table-wrap"
        tabindex="0" role="region" aria-label="作品列表"
        :style="{ '--selection-height': selectionHeight + 'px' }"
      >
        <table class="admin-table content-admin-table" :class="{ 'content-trash': view === 'trash' }" :aria-busy="loading">
          <thead>
            <tr>
              <th scope="col">
                <div class="content-identity">
                  <label v-if="canSelect" class="content-select">
                    <input
                      class="content-checkbox" type="checkbox" aria-label="选择本页作品"
                      :checked="allSelected" :indeterminate="pageSelected > 0 && !allSelected"
                      :disabled="busy || loading || atLimit && !pageSelected" @change="togglePage"
                    />
                    <span class="content-mobile-label">选择本页作品</span>
                  </label>
                  <span class="content-column-label">作品</span>
                </div>
              </th>
              <th scope="col">作者 / 类型</th>
              <th scope="col">状态</th>
              <th scope="col">{{ view === 'trash' ? '删除时间' : '更新时间' }}</th>
              <th scope="col">操作</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="work in visible" :key="work.id" :class="{ 'content-selected': selection.includes(work.id) }">
              <td>
                <div class="content-identity">
                  <label v-if="canSelect" class="content-select">
                    <input
                      class="content-checkbox" type="checkbox" :aria-label="`选择${work.title}`"
                      :checked="selection.includes(work.id)" :disabled="busy || loading || atLimit && !selection.includes(work.id)"
                      @change="toggle(work.id)"
                    />
                  </label>
                  <span class="content-format" aria-hidden="true">
                    <AdminIcon :name="work.type === 'card' ? 'cms' : kinds.includes(work.type) ? work.type : 'file'" />
                    <img
                      v-if="work.coverUrl && session.can('works.preview')" :key="work.coverUrl" v-media-src="work.coverUrl"
                      alt="" loading="lazy" @error="($event.target as HTMLImageElement).hidden = true"
                      @load="($event.target as HTMLImageElement).hidden = false"
                    />
                  </span>
                  <div><strong>{{ work.title }}</strong><code>{{ work.id }}</code></div>
                </div>
              </td>
              <td>
                <span class="content-mobile-label">作者</span>{{ work.ownerName || work.ownerId }}
                <small>{{ label(work.type) }}<template v-if="work.pageCount || work.type === 'book'"> · {{ work.pageCount ?? '—' }} 页</template></small>
              </td>
              <td><span class="admin-status" :class="work.status">{{ label(work.status) }}</span></td>
              <td>
                <span class="content-mobile-label">{{ view === 'trash' ? '删除时间' : '更新时间' }}</span>
                <time>{{ date(view === 'trash' ? work.deletedAt : work.updatedAt) }}</time>
              </td>
              <td>
                <div class="content-actions">
                  <button class="admin-text-btn" :disabled="busy" @click="openDetail(work)">查看详情</button>
                  <template v-if="session.can('works.write')">
                    <button v-if="view === 'active'" class="admin-text-btn" :disabled="busy" @click="openAction('edit', work)">标签与分类</button>
                    <template v-else>
                      <button class="admin-text-btn" :disabled="busy" @click="openAction('trash-restore', work)">恢复草稿</button>
                      <button class="admin-text-btn danger" :disabled="busy" @click="openAction('purge', work)">彻底删除</button>
                    </template>
                  </template>
                </div>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
      <div v-else-if="!error" class="console-empty content-empty" role="status">
        <AdminIcon :name="view === 'trash' ? 'trash' : 'book'" :size="30" />
        <span>{{ view === 'trash' ? '回收站暂无匹配作品。' : '暂无匹配作品，请调整搜索条件。' }}</span>
        <button v-if="hasFilters" class="admin-text-btn" @click="resetSearch">清空筛选条件</button>
      </div>
      <nav v-if="pages > 1" class="console-pagination" aria-label="作品分页">
        <button class="admin-secondary small" :disabled="page <= 1 || loading" @click="changePage(page - 1)">上一页</button>
        <span aria-live="polite">{{ page }} / {{ pages }}</span>
        <button class="admin-secondary small" :disabled="page >= pages || loading" @click="changePage(page + 1)">下一页</button>
      </nav>
    </section>

    <AdminModal :open="detailOpen" title="作品详情" width="1040px" :busy="busy || actionOpen" @close="detailOpen = false">
      <div v-if="detailOpen" class="content-detail">
        <p v-if="detailLoading" class="console-loading" role="status">读取作品详情…</p>
        <div v-else-if="detailError" class="console-error" role="alert">
          <span>{{ detailError }}</span><button @click="loadDetail">重试详情</button>
        </div>
        <template v-else-if="detail">
          <div class="content-heading">
            <div>
              <h3>{{ detail.work.title }}</h3>
              <p v-if="detail.work.subtitle">{{ detail.work.subtitle }}</p>
              <code>{{ detail.work.id }}</code>
            </div>
            <span class="admin-status" :class="detail.work.status">{{ label(detail.work.status) }}</span>
          </div>
          <div class="content-layout" :class="{ 'content-single': !session.can('works.preview') }">
            <section v-if="session.can('works.preview')" class="content-source" aria-label="作品预览">
              <div class="content-tabs" role="group" aria-label="预览版本">
                <button :aria-pressed="previewMode === 'draft'" @click="previewMode = 'draft'">当前创作内容</button>
                <button :disabled="!detail.publication" :aria-pressed="previewMode === 'snapshot'" @click="previewMode = 'snapshot'">最新发布快照</button>
              </div>
              <template v-if="previewMode === 'snapshot' && detail.publication">
                <p class="content-snapshot">
                  <strong>版本 {{ detail.publication.revision }}</strong>
                  <span>{{ label(detail.publication.status) }}</span>
                  <code>快照 {{ detail.publication.id }}</code>
                </p>
                <ContentPreview :pages="detail.publication.pages || []" label="发布快照" />
              </template>
              <template v-else>
                <ContentPreview v-if="detail.document" :pages="detail.document.pages || []" label="创作草稿" />
                <template v-else-if="detail.video">
                  <p v-if="detail.video.script || detail.video.summary" class="content-text">{{ detail.video.script || detail.video.summary }}</p>
                  <article v-for="shot in detail.video.shots" :key="shot.id" class="content-scene">
                    <img v-if="shot.imageUrl" v-media-src="shot.imageUrl" class="content-media" alt="视频镜头" />
                    <div><p>{{ shot.narration }}</p><small>{{ shot.duration }} 秒</small></div>
                  </article>
                  <p v-if="!detail.video.shots?.length" class="console-empty">暂无镜头。</p>
                </template>
                <template v-else-if="detail.cardSet">
                  <article v-for="card in detail.cardSet.cards" :key="card.id" class="content-scene">
                    <img v-if="card.imageUrl" v-media-src="card.imageUrl" class="content-media" :alt="card.name" />
                    <div><h4>{{ card.name }}</h4><p>{{ card.backstory }}</p></div>
                  </article>
                  <p v-if="!detail.cardSet.cards?.length" class="console-empty">暂无卡牌。</p>
                </template>
                <p v-else class="console-empty">尚无结构化页面。</p>
                <details v-if="detail.book" class="content-story">
                  <summary>查看故事与创作结构</summary>
                  <p class="console-help">{{ detail.book.characters?.length || 0 }} 个角色 · {{ detail.book.shots?.length || 0 }} 组分镜</p>
                  <p v-if="detail.book.synopsis">{{ detail.book.synopsis }}</p>
                  <p v-if="detail.book.story">{{ detail.book.story }}</p>
                </details>
              </template>
            </section>
            <aside class="content-aside" aria-label="作品资料">
              <p v-if="!session.can('works.preview')" class="content-notice">当前角色可查看作品资料，内容预览需要相应权限。</p>
              <dl class="content-facts">
                <dt>作者</dt><dd>{{ detail.work.ownerName }}<code>{{ detail.work.ownerId }}</code></dd>
                <dt>类型</dt><dd>{{ label(detail.work.type) }}<template v-if="detail.work.pageCount"> · {{ detail.work.pageCount }} 页</template></dd>
                <dt>更新时间</dt><dd>{{ date(detail.work.updatedAt) }}</dd>
                <template v-if="detail.work.deletedAt"><dt>删除时间</dt><dd>{{ date(detail.work.deletedAt) }}</dd></template>
                <dt>风格</dt><dd>{{ detail.work.style || '未设置' }}</dd>
                <dt>适龄说明</dt><dd>{{ detail.work.ageRange || '未设置' }}</dd>
                <dt>标签</dt><dd>{{ detail.work.tags?.join('、') || '无标签' }}</dd>
              </dl>
              <div class="content-stats" aria-label="互动统计">
                <span><strong>{{ detail.work.viewCount ?? '—' }}</strong>阅读</span>
                <span><strong>{{ detail.work.likeCount ?? '—' }}</strong>喜欢</span>
                <span><strong>{{ detail.work.favoriteCount ?? '—' }}</strong>收藏</span>
              </div>
              <dl v-if="!detail.work.deletedAt && (detail.publicPublicationId || detail.restorablePublicationId)" class="content-facts">
                <template v-if="detail.publicPublicationId">
                  <dt>公开快照</dt><dd><code>{{ detail.publicPublicationId }}</code></dd>
                </template>
                <template v-if="detail.restorablePublicationId && session.can('reviews.write')">
                  <dt>可恢复快照</dt><dd><code>{{ detail.restorablePublicationId }}</code></dd>
                </template>
              </dl>
            </aside>
          </div>
        </template>
      </div>
      <template #footer>
        <button class="admin-secondary" :disabled="busy || actionOpen" @click="detailOpen = false">关闭</button>
        <template v-if="detail && !detail.work.deletedAt && !detailError && !detailLoading">
          <button v-if="detail.publicPublicationId && session.can('reviews.write')" class="admin-secondary danger" :disabled="busy" @click="openAction('takedown', detail.work)">下架作品</button>
          <button v-if="detail.restorablePublicationId && session.can('reviews.write')" class="admin-secondary" :disabled="busy" @click="openAction('restore', detail.work)">恢复公开</button>
          <a
            v-if="detail.publicPublicationId" class="admin-primary" :href="`${SITE_BASE_URL}/read/${encodeURIComponent(detail.publicPublicationId)}`"
            target="_blank" rel="noopener"
          >
            查看公开作品<AdminIcon name="external" :size="16" />
          </a>
        </template>
      </template>
    </AdminModal>

    <AdminModal
      :open="actionOpen && !contentRecoveryOpen" :title="actionTitle" width="700px"
      :busy="busy" :closable="!needsCheck" @close="actionOpen = false"
    >
      <div v-if="actionOpen && !contentRecoveryOpen" class="content-detail">
        <div v-if="actionError" ref="errorAlert" tabindex="-1" class="console-error" role="alert">{{ actionError }}</div>
        <template v-if="batch && !needsCheck">
          <strong class="content-outcome" role="status">{{ message }}</strong>
          <ul v-if="batch.errors?.length" class="content-lines content-failures" aria-label="失败明细" tabindex="0">
            <li v-for="(line, index) in batch.errors" :key="index">{{ line }}</li>
          </ul>
        </template>
        <section v-else class="content-scope" aria-label="受影响作品">
          <h3 v-if="action.startsWith('batch-')">已选 {{ targets.length }} 个作品</h3>
          <ul class="content-targets" :tabindex="targets.length > 1 ? 0 : undefined">
            <li v-for="work in targets" :key="work.id">
              <div><strong>{{ work.title }}</strong><code>{{ work.id }}</code></div>
              <span v-if="work.status && !needsCheck && !contentOriginal" class="admin-status" :class="work.status">{{ label(work.status) }}</span>
            </li>
          </ul>
          <p v-if="actionPublication" class="console-help">{{ action === 'restore' ? '待恢复快照' : '公开快照' }} · {{ actionPublication }}</p>
        </section>

        <div v-if="contentEditing" class="content-notice" role="status">
          <p>{{ action === 'purge' ? '请再次输入完整作品标题并确认删除。' : '请核对上次提交的资料。' }}重试沿用原操作标识和版本，输入不同可能提示冲突。</p>
          <div class="content-actions">
            <button class="admin-secondary small" :disabled="busy" @click="inspectContent">查询原内容操作</button>
            <button class="admin-secondary small" :disabled="busy" @click="contentEditing = false">返回操作核对</button>
            <button v-if="contentAction.canAbandon.value" class="admin-secondary small danger" :disabled="busy" @click="abandonContent">放弃本地恢复</button>
          </div>
        </div>
        <template v-if="needsCheck && !contentEditing">
          <button class="admin-secondary" :disabled="busy" @click="inspect">
            <AdminIcon name="refresh" :size="16" />{{ checking ? '正在核对…' : '查询受影响作品' }}
          </button>
          <p v-if="originalMessage" class="content-notice" role="status">{{ originalMessage }}</p>
          <ul v-if="moderationOriginal?.batch?.errors?.length" class="content-lines content-failures" aria-label="原操作失败明细" tabindex="0">
            <li v-for="(line, index) in moderationOriginal.batch.errors" :key="index">{{ line }}</li>
          </ul>
          <ul v-if="inspection.length" class="content-lines" aria-label="作品当前状态" tabindex="0">
            <li v-for="(line, index) in inspection" :key="index">{{ line }}</li>
          </ul>
          <template v-if="moderationPending && originalMissing && !moderationOriginal && session.can('reviews.write')">
            <label class="admin-field">
              <span>上次相同的操作说明</span>
              <textarea v-model="originalReason" rows="3" maxlength="200" :disabled="busy" />
            </label>
            <button class="admin-secondary" :disabled="busy || !originalReason.trim()" @click="retryOriginal">使用原操作重试</button>
          </template>
        </template>
        <template v-else-if="contentOriginal">
          <p class="content-notice" role="status">原操作已确认，提交时间 {{ date(contentOriginal.updatedAt) }}。<template v-if="action === 'edit'">本页输入仍然保留，继续修改需要重新核对当前版本并明确提交。</template></p>
          <dl v-if="contentOriginal.work" class="content-facts">
            <dt>原分类</dt><dd>{{ contentOriginal.work.tags?.join('、') || '无标签' }} · {{ contentOriginal.work.style || '未设置风格' }}</dd>
            <template v-if="contentCurrent">
              <dt>服务器当前</dt>
              <dd>{{ contentCurrent.title }} · {{ label(contentCurrent.status) }} · {{ date(contentCurrent.updatedAt) }}</dd>
              <dt>当前分类</dt><dd>{{ contentCurrent.tags?.join('、') || '无标签' }} · {{ contentCurrent.style || '未设置风格' }}</dd>
            </template>
          </dl>
        </template>
        <fieldset v-else-if="!batch" class="content-fields" :disabled="busy" :aria-label="actionTitle">
          <p class="content-notice" :class="{ 'content-danger': destructive }">{{ actionNotice }}</p>
          <template v-if="action === 'edit'">
            <label class="admin-field">
              <span>标签，最多 12 个<small aria-hidden="true">{{ tags.length }} / 12</small></span>
              <input v-model="form.tags" placeholder="用逗号或顿号分隔，每个标签最多 20 字" />
            </label>
            <div class="content-field-pair">
              <label class="admin-field"><span>风格</span><input v-model="form.style" maxlength="40" /></label>
              <label class="admin-field"><span>适龄说明</span><input v-model="form.ageRange" maxlength="20" /></label>
            </div>
            <label class="admin-field">
              <span>同作者系列</span>
              <select v-model="form.seriesId" :disabled="seriesLoading || !!seriesError">
                <option value="">不加入系列</option>
                <option v-for="row in ownedSeries" :key="row.series.id" :value="row.series.id">{{ row.series.title }}</option>
              </select>
            </label>
            <p v-if="seriesLoading" role="status" class="console-help">正在读取同作者系列…</p>
            <div v-if="seriesError" class="console-error" role="alert">
              <span>{{ seriesError }}</span><button @click="loadSeries">重试系列</button>
            </div>
          </template>
          <label v-else-if="action === 'purge'" class="admin-field">
            <span>输入完整作品标题</span>
            <input v-model="form.confirmTitle" autocomplete="off" />
          </label>
          <label v-else-if="action !== 'trash-restore'" class="admin-field">
            <span>操作说明<small aria-hidden="true">{{ form.reason.length }} / 200</small></span>
            <textarea v-model="form.reason" rows="3" maxlength="200" placeholder="填写本次操作依据，1–200 字" />
          </label>
          <label class="console-check">
            <input v-model="confirmed" type="checkbox" />
            <span>已核对上述作品和操作内容，确认执行。</span>
          </label>
        </fieldset>
      </div>
      <template #footer>
        <button class="admin-secondary" :disabled="busy || needsCheck" @click="actionOpen = false">关闭</button>
        <template v-if="needsCheck && !contentEditing || contentOriginal">
          <button
            v-if="action === 'edit' && checked && contentCurrent && session.can('works.write')"
            class="admin-secondary" :disabled="busy" @click="keepContentDraft"
          >保留本页资料继续编辑</button>
          <button class="admin-primary" :disabled="!checked || busy" @click="accept">
            {{ contentOriginal ? '已核对，结束操作' : '已核对，更新显示' }}
          </button>
        </template>
        <button
          v-else-if="!batch && session.can(permission(action))" class="admin-primary" :class="{ danger: destructive }"
          :disabled="busy || !confirmed || contentEditing && !contentAction.canRetry.value || action === 'edit' && (seriesLoading || !!seriesError)"
          @click="execute"
        >{{ busy ? '处理中…' : contentEditing ? '使用重填资料重试原操作' : '确认执行' }}</button>
      </template>
    </AdminModal>

    <ContentRecovery
      :open="contentRecoveryOpen" :busy="busy" :error="contentAction.error.value"
      :can-retry="contentAction.canRetry.value" :needs-input="contentAction.needsInput.value"
      :can-abandon="contentAction.canAbandon.value" :target-missing="contentAction.targetMissing.value"
      :target="contentRecoveryOpen ? `${actionTitle} · ${targets[0]?.title || '待核对作品'}（${contentAction.pending.value?.workId}）` : undefined"
      @inspect="inspectContent" @retry="retryContent" @edit="editContent" @abandon="abandonContent"
    />
  </div>
</template>
