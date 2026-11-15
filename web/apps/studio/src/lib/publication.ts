import { computed, ref } from 'vue';
import { ApiError, createRequestKey, formatApiError } from '@starpage/api-client';
import { api } from './api';
import type { Work } from '../types';

type PendingPublication = { requestKey: string; workId: string; operation: 'publish' | 'unpublish'; expectedRevision?: number; expectedUpdatedAt?: string };
type PublicationReceipt = { requestKey: string; workId: string; operation: string; status: string; updatedAt: string; publication?: { id: string; workId: string }; taskId?: string };

export function usePublicationActions(options: { userID: () => string | undefined; generation: () => number | undefined; confirmed: (work: Work) => void }) {
  const pending = ref<PendingPublication | null>(null);
  const submitting = ref(false), checking = ref(false), needsCheck = ref(false), canRetry = ref(false), error = ref('');
  let epoch = 0;
  const blocked = computed(() => submitting.value || checking.value || needsCheck.value);
  const scope = () => `${options.userID() || ''}:${options.generation() || 0}:${epoch}`;
  const storageKey = () => `starpage.publication.${options.userID() || ''}`;
  const remember = (value: PendingPublication | null) => { try { if (value) sessionStorage.setItem(storageKey(), JSON.stringify(value)); else sessionStorage.removeItem(storageKey()); } catch {} };
  const reset = () => { epoch++; pending.value = null; submitting.value = false; checking.value = false; needsCheck.value = false; canRetry.value = false; error.value = ''; };
  const restore = () => {
    reset();
    if (!options.userID()) return;
    try {
      const value = JSON.parse(sessionStorage.getItem(storageKey()) || 'null');
      if (!value || !/^[A-Za-z0-9_-]{8,100}$/.test(value.requestKey) || typeof value.workId !== 'string' || !value.workId || value.workId.length > 200 || !['publish', 'unpublish'].includes(value.operation)) return;
      if (value.expectedRevision !== undefined && (!Number.isSafeInteger(value.expectedRevision) || value.expectedRevision < 1)) return;
      if (value.expectedUpdatedAt !== undefined && (typeof value.expectedUpdatedAt !== 'string' || !Number.isFinite(Date.parse(value.expectedUpdatedAt)))) return;
      pending.value = value;
      needsCheck.value = true;
      error.value = '上次发布操作结果尚未确认，请查询原操作。';
    } catch {}
  };
  const complete = async (identity: string, original: PendingPublication) => {
    const detail = await api.get<{ work: Work }>(`/api/v1/works/${original.workId}`);
    if (scope() !== identity) return;
    if (detail?.work?.id !== original.workId) throw new ApiError('发布后的作品状态尚未确认，请查询原操作。', 0, 1504);
    options.confirmed(detail.work);
    remember(null); pending.value = null; needsCheck.value = false; canRetry.value = false; error.value = '';
  };
  const send = async (identity: string, original: PendingPublication) => {
    let committed = false;
    try {
      const { workId, operation, ...body } = original;
      const result = await api.post<{ publication?: { id: string; workId: string }; unpublished?: boolean }>(`/api/v1/works/${workId}/${operation}`, body);
      if (scope() !== identity) return false;
      if (operation === 'publish' ? !result?.publication?.id || result.publication.workId !== workId : result?.unpublished !== true) throw new ApiError('发布操作结果尚未确认，请查询原操作。', 0, 1504);
      committed = true;
      await complete(identity, original);
      return scope() === identity && !needsCheck.value;
    } catch (failure) {
      if (scope() !== identity) return false;
      error.value = formatApiError(failure);
      if (!committed && failure instanceof ApiError && !failure.commitUnconfirmed && failure.status < 500) {
        remember(null); pending.value = null; needsCheck.value = false; canRetry.value = false;
      }
      return false;
    }
  };
  const start = async (workId: string, operation: PendingPublication['operation'], version: { expectedRevision?: number; expectedUpdatedAt?: string } = {}) => {
    if (blocked.value || !options.userID()) return false;
    const identity = scope();
    const original = { requestKey: createRequestKey(), workId, operation, ...version };
    pending.value = original; needsCheck.value = true; submitting.value = true; error.value = ''; canRetry.value = false; remember(original);
    try { return await send(identity, original); }
    finally { if (scope() === identity) submitting.value = false; }
  };
  const inspect = async () => {
    if (!pending.value || submitting.value || checking.value) return;
    const identity = scope(), original = pending.value;
    checking.value = true; canRetry.value = false; error.value = '';
    try {
      const result = await api.get<PublicationReceipt | null>(`/api/v1/works/${original.workId}/publication-commands/${original.requestKey}`);
      if (scope() !== identity) return;
      if (!result) { canRetry.value = true; error.value = '暂未找到原操作结果。可以继续查询，或使用同一请求显式重试。'; return; }
      if (result.requestKey !== original.requestKey || result.workId !== original.workId || result.operation !== original.operation) throw new Error('原结果与这次发布操作不一致，请继续核对。');
      await complete(identity, original);
    } catch (failure) { if (scope() === identity) error.value = formatApiError(failure); }
    finally { if (scope() === identity) checking.value = false; }
  };
  const retry = async () => {
    if (!pending.value || !canRetry.value || submitting.value || checking.value) return;
    const identity = scope(), original = pending.value;
    submitting.value = true; canRetry.value = false; error.value = '';
    try { await send(identity, original); }
    finally { if (scope() === identity) submitting.value = false; }
  };
  return { pending, submitting, checking, needsCheck, canRetry, blocked, error, restore, reset, start, inspect, retry };
}
