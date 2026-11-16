import { computed, ref } from 'vue';
import { ApiError, createRequestKey, formatApiError } from '@starpage/api-client';
import { api } from './api';
import type { Work } from '../types';

export type AdminSeriesMetadata = { id: string; ownerId: string; title: string; description: string; tags: string[]; status: string; featured: boolean; sort: number; updatedAt: string; workOrder?: string[]; workCount?: number };
export type AdminContentOperation = { operation: 'curate_work' | 'curate_series' | 'restore_work' | 'purge_work'; workId?: string; seriesId?: string; expectedUpdatedAt?: string };
export type PendingAdminContent = AdminContentOperation & { requestKey: string; fields: string[] };
export type AdminContentReceipt = { requestKey: string; operation: string; workId?: string; seriesId?: string; work?: Work; series?: AdminSeriesMetadata; changed: boolean; purged?: boolean; updatedAt: string };

const fields: Record<AdminContentOperation['operation'], string[]> = {
  curate_work: ['tags', 'style', 'ageRange', 'seriesId'],
  curate_series: ['title', 'description', 'tags', 'status', 'featured', 'sort'],
  restore_work: [],
  purge_work: [],
};

export function useAdminContentOperations(options: { adminID: () => string | undefined; generation: () => number | undefined; storageID: string; canWrite: () => boolean; confirmed?: (receipt: AdminContentReceipt) => void | Promise<void> }) {
  const pending = ref<PendingAdminContent | null>(null), result = ref<AdminContentReceipt | null>(null);
  const submitting = ref(false), checking = ref(false), needsCheck = ref(false), queryMissing = ref(false), hasOriginalBody = ref(false), targetMissing = ref(false);
  const error = ref(''), failedStatus = ref(0), queryFailedStatus = ref(0);
  let epoch = 0, originalScope = '', originalBody: string | null = null, retryRejected = false;
  const identity = () => `${options.adminID() || ''}:${options.generation() || 0}:${epoch}`;
  const storageKey = () => `starpage.admin.content-operation.${options.storageID}.${options.adminID() || ''}`;
  const blocked = computed(() => submitting.value || checking.value || needsCheck.value);
  const needsInput = computed(() => Boolean(pending.value?.fields.length && !hasOriginalBody.value));
  const canRetry = computed(() => Boolean(pending.value && identity() === originalScope && queryMissing.value && !submitting.value && !checking.value && options.canWrite()));
  const canAbandon = computed(() => canRetry.value && (targetMissing.value || retryRejected && [400, 404, 409, 422].includes(failedStatus.value)));
  function remember(value: PendingAdminContent | null) {
    if (!options.adminID()) return;
    try {
      if (value) sessionStorage.setItem(storageKey(), JSON.stringify({ requestKey: value.requestKey, operation: value.operation, workId: value.workId, seriesId: value.seriesId, expectedUpdatedAt: value.expectedUpdatedAt, fields: [...value.fields] }));
      else sessionStorage.removeItem(storageKey());
    } catch {}
  }
  function reset() {
    epoch++; originalScope = ''; originalBody = null; retryRejected = false;
    pending.value = null; result.value = null; submitting.value = false; checking.value = false; needsCheck.value = false; queryMissing.value = false; hasOriginalBody.value = false; targetMissing.value = false;
    error.value = ''; failedStatus.value = 0; queryFailedStatus.value = 0;
  }
  function restore() {
    reset();
    if (!options.adminID()) return;
    try {
      const value = JSON.parse(sessionStorage.getItem(storageKey()) || 'null');
      if (!value || !Object.hasOwn(fields, value.operation) || !/^[A-Za-z0-9_-]{8,100}$/.test(value.requestKey)) return;
      const key = value.operation === 'curate_series' ? 'seriesId' : 'workId';
      if (typeof value[key] !== 'string' || !/^[A-Za-z0-9_-]{1,200}$/.test(value[key]) || value[key === 'workId' ? 'seriesId' : 'workId'] !== undefined) return;
      if (value.expectedUpdatedAt !== undefined && (typeof value.expectedUpdatedAt !== 'string' || !Number.isFinite(Date.parse(value.expectedUpdatedAt)))) return;
      if (!Array.isArray(value.fields) || value.fields.length > 6 || new Set(value.fields).size !== value.fields.length || value.fields.some((field: unknown) => typeof field !== 'string' || !fields[value.operation as AdminContentOperation['operation']].includes(field))) return;
      pending.value = { requestKey: value.requestKey, operation: value.operation, [key]: value[key], expectedUpdatedAt: value.expectedUpdatedAt, fields: [...value.fields] };
      originalScope = identity(); needsCheck.value = true; error.value = '上次内容整理结果未确认，请先查询原操作。';
    } catch {}
  }
  function path(value: PendingAdminContent) {
    if (value.operation === 'curate_series') return `/api/admin/v1/series/${encodeURIComponent(value.seriesId || '')}`;
    const base = `/api/admin/v1/works/${encodeURIComponent(value.workId || '')}`;
    return value.operation === 'restore_work' ? `${base}/trash/restore` : value.operation === 'purge_work' ? `${base}/trash` : base;
  }
  function serialize(value: PendingAdminContent, body: Record<string, unknown>) {
    const input: Record<string, unknown> = Object.fromEntries(value.fields.map(field => [field, body[field]]));
    input.requestKey = value.requestKey;
    if (value.expectedUpdatedAt !== undefined) input.expectedUpdatedAt = value.expectedUpdatedAt;
    return JSON.stringify(input);
  }
  function validate(receipt: AdminContentReceipt, original: PendingAdminContent) {
    if (!receipt || receipt.requestKey !== original.requestKey || receipt.operation !== original.operation || typeof receipt.changed !== 'boolean' || !Number.isFinite(Date.parse(receipt.updatedAt))) throw new Error('原结果与本次内容整理不一致，请继续核对。');
    if (original.operation === 'curate_series') {
      const series = receipt.series;
      if (!series || receipt.seriesId !== original.seriesId || series.id !== original.seriesId || !Number.isFinite(Date.parse(series.updatedAt))) throw new Error('原系列结果与本次目标不一致。');
    } else {
      if (receipt.workId !== original.workId || receipt.work && receipt.work.id !== original.workId) throw new Error('原作品结果与本次目标不一致。');
      if (original.operation === 'purge_work') { if (receipt.purged !== true) throw new Error('原彻底删除结果不完整，请继续核对。'); }
      else if (!receipt.work || !Number.isFinite(Date.parse(receipt.work.updatedAt))) throw new Error('原作品整理结果不完整，请继续核对。');
      if (original.operation === 'restore_work' && (receipt.work?.status !== 'draft' || receipt.work.deletedAt || receipt.work.publishedAt)) throw new Error('原回收站恢复结果不是草稿，请继续核对。');
    }
  }
  function immediate(response: unknown, original: PendingAdminContent): AdminContentReceipt {
    if (original.operation === 'curate_series') {
      const series = response as AdminSeriesMetadata;
      return { ...original, series, changed: true, updatedAt: series?.updatedAt };
    }
    if (original.operation === 'purge_work') {
      if ((response as Record<string, unknown>)?.purged !== true) throw new Error('彻底删除结果未确认，请查询原操作。');
      return { ...original, purged: true, changed: true, updatedAt: original.expectedUpdatedAt || new Date().toISOString() };
    }
    const work = response as Work;
    return { ...original, work, changed: true, updatedAt: work?.updatedAt };
  }
  async function finish(scope: string, original: PendingAdminContent, receipt: AdminContentReceipt) {
    if (scope !== identity()) return null;
    validate(receipt, original); await options.confirmed?.(receipt);
    if (scope !== identity()) return null;
    remember(null); pending.value = null; needsCheck.value = false; queryMissing.value = false; hasOriginalBody.value = false; targetMissing.value = false; originalBody = null; retryRejected = false; failedStatus.value = 0; error.value = ''; result.value = receipt;
    return receipt;
  }
  async function send(scope: string, original: PendingAdminContent, body: string, retrying: boolean) {
    submitting.value = true; queryMissing.value = false; targetMissing.value = false; queryFailedStatus.value = 0; failedStatus.value = 0; error.value = ''; retryRejected = false;
    let acknowledged = false;
    try {
      const input = JSON.parse(body), url = path(original);
      const response = original.operation === 'purge_work' ? await api.request<unknown>(url, { method: 'DELETE', body: input }) : original.operation === 'restore_work' ? await api.post<unknown>(url, input) : await api.patch<unknown>(url, input);
      if (scope !== identity()) return null;
      const receipt = immediate(response, original); validate(receipt, original); acknowledged = true;
      return await finish(scope, original, receipt);
    } catch (failure) {
      if (scope !== identity()) return null;
      error.value = formatApiError(failure); failedStatus.value = failure instanceof ApiError ? failure.status : 0;
      const rejected = !acknowledged && failure instanceof ApiError && !failure.commitUnconfirmed && failure.status >= 400 && failure.status < 500 && failure.status !== 408;
      retryRejected = retrying && rejected;
      if (!retrying && rejected) { remember(null); pending.value = null; needsCheck.value = false; originalBody = null; hasOriginalBody.value = false; }
      return null;
    } finally { if (scope === identity()) submitting.value = false; }
  }
  async function start(operation: AdminContentOperation, body: Record<string, unknown> = {}) {
    if (blocked.value || !options.adminID() || !options.canWrite()) return null;
    const scope = identity(), original: PendingAdminContent = { ...operation, requestKey: createRequestKey(), fields: fields[operation.operation].filter(field => Object.hasOwn(body, field) && body[field] !== undefined) };
    try { originalBody = serialize(original, body); } catch (failure) { error.value = formatApiError(failure); return null; }
    originalScope = scope; pending.value = original; needsCheck.value = true; hasOriginalBody.value = true; result.value = null; remember(original);
    return send(scope, original, originalBody, false);
  }
  async function inspect() {
    if (!pending.value || submitting.value || checking.value || identity() !== originalScope) return null;
    const scope = identity(), original = pending.value; checking.value = true; queryMissing.value = false; targetMissing.value = false; queryFailedStatus.value = 0; error.value = '';
    try {
      const receipt = await api.get<AdminContentReceipt | null>(`/api/admin/v1/content-commands/${encodeURIComponent(original.requestKey)}`);
      if (scope !== identity()) return null;
      if (receipt === null) { queryMissing.value = true; error.value = '暂未查到原操作结果，请继续查询；本页不会自动重新提交。'; return null; }
      return await finish(scope, original, receipt);
    } catch (failure) { if (scope === identity()) { error.value = formatApiError(failure); queryFailedStatus.value = failure instanceof ApiError ? failure.status : 0; } return null; }
    finally { if (scope === identity()) checking.value = false; }
  }
  async function retryOriginal(bodyOverride?: Record<string, unknown>) {
    if (!canRetry.value || !pending.value) return null;
    const scope = identity(), original = pending.value;
    try {
      if (bodyOverride !== undefined) { originalBody = serialize(original, bodyOverride); hasOriginalBody.value = true; }
      if (!originalBody && !original.fields.length) originalBody = serialize(original, {});
      if (!originalBody) { error.value = '原资料已不在本页，请重新填写当初的资料后重试。'; return null; }
      return await send(scope, original, originalBody, true);
    } catch (failure) { if (scope === identity()) error.value = formatApiError(failure); return null; }
  }
  function markTargetMissing(requestKey: string, targetID: string) {
    const original = pending.value;
    if (!canRetry.value || !original || original.requestKey !== requestKey || (original.operation === 'curate_series' ? original.seriesId : original.workId) !== targetID) return false;
    targetMissing.value = true;
    error.value = '原操作结果暂未找到，当前授权查询也未找到该记录。可以只结束本页恢复；这不会取消或重新提交服务器操作。';
    return true;
  }
  function abandon() { if (!canAbandon.value) return false; remember(null); reset(); return true; }
  return { pending, result, submitting, checking, needsCheck, queryMissing, queryFailedStatus, failedStatus, hasOriginalBody, needsInput, targetMissing, canRetry, canAbandon, blocked, error, start, inspect, retryOriginal, markTargetMissing, abandon, restore, reset };
}
