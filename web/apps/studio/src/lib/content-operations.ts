import { computed, ref } from 'vue';
import { ApiError, createRequestKey, formatApiError } from '@starpage/api-client';
import { api } from './api';
import type { Book, Character } from '@starpage/document-schema';
import type { Work, WorkDetail, Series, LibraryCharacter, CardProject, CardItem, CardSet, CardTheme, VideoProject } from '../types';

export type ContentReceipt = {
  requestKey: string;
  operation: string;
  workId?: string;
  seriesId?: string;
  characterId?: string;
  cardId?: string;
  themeId?: string;
  work?: Work;
  book?: Book;
  series?: Series;
  character?: Character & { bookUpdatedAt: string };
  libraryCharacter?: LibraryCharacter;
  video?: VideoProject;
  cardSet?: CardProject;
  set?: CardSet;
  card?: CardItem;
  cardTheme?: CardTheme;
  changed: boolean;
  purged?: boolean;
  updatedAt: string;
};
export type ContentOperation = {
  operation: string;
  path: string;
  method: 'POST' | 'PATCH' | 'DELETE';
  workId?: string;
  seriesId?: string;
  characterId?: string;
  versionId?: string;
  cardId?: string;
  themeId?: string;
  expectedUpdatedAt?: string;
};
type PendingContent = ContentOperation & { requestKey: string; fields?: string[] };

export function useContentOperations(options: {
  userID: () => string | undefined;
  generation: () => number | undefined;
  storageID: string;
  confirmed?: (receipt: ContentReceipt) => void | Promise<void>;
}) {
  const pending = ref<PendingContent | null>(null);
  const submitting = ref(false), checking = ref(false), needsCheck = ref(false), error = ref(''), failedStatus = ref(0);
  const queryMissing = ref(false), queryFailedStatus = ref(0), hasOriginalBody = ref(false);
  const result = ref<ContentReceipt | null>(null);
  let epoch = 0;
  let originalBody: string | null = null;
  let originalScope = '';
  let retryConflict = false;
  const identity = () => `${options.userID() || ''}:${options.generation() || 0}:${epoch}`;
  const storageKey = () => `starpage.content-operation.${options.storageID}.${options.userID() || ''}`;
  const blocked = computed(() => submitting.value || checking.value || needsCheck.value);
  const canRetry = computed(() => Boolean(pending.value && identity() === originalScope && queryMissing.value && !submitting.value && !checking.value));
  const canAbandon = computed(() => canRetry.value && retryConflict && failedStatus.value === 409);
  function metadata(value: PendingContent): PendingContent {
    return { requestKey: value.requestKey, operation: value.operation, path: value.path, method: value.method, workId: value.workId, seriesId: value.seriesId, characterId: value.characterId, versionId: value.versionId, cardId: value.cardId, themeId: value.themeId, expectedUpdatedAt: value.expectedUpdatedAt, fields: value.fields ? [...value.fields] : undefined };
  }
  function validRecoveryTarget(value: PendingContent) {
    const workPath = value.workId ? `/api/v1/works/${encodeURIComponent(value.workId)}` : '';
    const seriesPath = value.seriesId ? `/api/v1/series/${encodeURIComponent(value.seriesId)}` : '';
    const characterPath = value.characterId ? `/api/v1/characters/${encodeURIComponent(value.characterId)}` : '';
    const cardSetPath = value.workId ? `/api/v1/cards/${encodeURIComponent(value.workId)}` : '';
    const paths: Record<string, [ContentOperation['method'], string]> = {
      create_work: ['POST', '/api/v1/works'],
      patch_work: ['PATCH', workPath],
      delete_work: ['DELETE', workPath],
      restore_work: ['POST', workPath && `${workPath}/restore`],
      purge_work: ['DELETE', workPath && `${workPath}/purge`],
      duplicate_work: ['POST', workPath && `${workPath}/duplicate`],
      create_series: ['POST', '/api/v1/series'],
      patch_series: ['PATCH', seriesPath],
      reorder_series: ['POST', seriesPath && `${seriesPath}/reorder`],
      patch_book: ['PATCH', workPath && `${workPath}/book`],
      add_character: ['POST', workPath && `${workPath}/characters`],
      delete_character: ['DELETE', workPath && value.characterId ? `${workPath}/characters/${encodeURIComponent(value.characterId)}` : ''],
      use_library_character: ['POST', value.characterId && value.workId ? `/api/v1/characters/${encodeURIComponent(value.characterId)}/use` : ''],
      create_library_character: ['POST', '/api/v1/characters'],
      patch_library_character: ['PATCH', characterPath],
      delete_library_character: ['DELETE', characterPath],
      restore_library_character: ['POST', characterPath && value.versionId ? `${characterPath}/versions/${encodeURIComponent(value.versionId)}/restore` : ''],
      duplicate_library_character: ['POST', characterPath && `${characterPath}/duplicate`],
      create_video: ['POST', '/api/v1/videos'],
      patch_video: ['PATCH', workPath && `${workPath}/video`],
      create_card_set: ['POST', '/api/v1/cards'],
      patch_card_set: ['PATCH', cardSetPath],
      patch_card: ['PATCH', cardSetPath && value.cardId ? `${cardSetPath}/cards/${encodeURIComponent(value.cardId)}` : ''],
      add_card: ['POST', cardSetPath && `${cardSetPath}/cards`],
      delete_card: ['DELETE', cardSetPath && value.cardId ? `${cardSetPath}/cards/${encodeURIComponent(value.cardId)}` : ''],
    };
    const target = paths[value.operation];
    return Boolean(target?.[1] && target[0] === value.method && target[1] === value.path);
  }
  function remember(value: PendingContent | null) {
    try { if (value) sessionStorage.setItem(storageKey(), JSON.stringify(metadata(value))); else sessionStorage.removeItem(storageKey()); } catch {}
  }
  function reset() {
    epoch++; pending.value = null; submitting.value = false; checking.value = false; needsCheck.value = false; error.value = ''; failedStatus.value = 0; result.value = null;
    originalBody = null; originalScope = ''; retryConflict = false; hasOriginalBody.value = false; queryMissing.value = false; queryFailedStatus.value = 0;
  }
  function restore() {
    reset();
    if (!options.userID()) return;
    try {
      const value = JSON.parse(sessionStorage.getItem(storageKey()) || 'null');
      if (!value || !/^[A-Za-z0-9_-]{8,100}$/.test(value.requestKey) || !/^[a-z_]{1,64}$/.test(value.operation) || !['POST', 'PATCH', 'DELETE'].includes(value.method) || typeof value.path !== 'string' || !value.path.startsWith('/api/v1/') || value.path.length > 600) return;
      for (const key of ['workId', 'seriesId', 'characterId', 'versionId', 'cardId', 'themeId']) if (value[key] !== undefined && (typeof value[key] !== 'string' || value[key].length > 200)) return;
      if (value.expectedUpdatedAt !== undefined && (typeof value.expectedUpdatedAt !== 'string' || !Number.isFinite(Date.parse(value.expectedUpdatedAt)))) return;
      if (value.fields !== undefined && (!Array.isArray(value.fields) || value.fields.length > 64 || value.fields.some((field: unknown) => typeof field !== 'string' || !/^[A-Za-z][A-Za-z0-9]{0,63}$/.test(field) || ['requestKey', 'expectedUpdatedAt'].includes(field)) || new Set(value.fields).size !== value.fields.length)) return;
      const original = metadata(value);
      if (!validRecoveryTarget(original)) return;
      pending.value = original; originalScope = identity(); needsCheck.value = true; error.value = '上次内容操作结果尚未确认，请查询原请求。';
    } catch {}
  }
  function validateReceipt(value: ContentReceipt, original: PendingContent) {
    if (!value || value.requestKey !== original.requestKey || value.operation !== original.operation || typeof value.changed !== 'boolean' || !Number.isFinite(Date.parse(value.updatedAt))) throw new Error('原结果与本次内容操作不一致，请继续核对。');
    if (original.seriesId && value.seriesId !== original.seriesId || original.workId && !['duplicate_work'].includes(original.operation) && value.workId !== original.workId) throw new Error('原结果目标与本次操作不一致。');
	if (value.work && value.work.id !== value.workId || value.series && value.series.id !== value.seriesId) throw new Error('原结果中的资源与目标标识不一致。');
	if (original.operation === 'delete_character' && original.characterId && value.characterId !== original.characterId) throw new Error('原角色删除结果与本次操作不一致。');
	if (original.operation === 'use_library_character' && original.characterId && value.character?.sourceLibraryId !== original.characterId) throw new Error('原角色复用结果与本次来源不一致。');
    if (value.libraryCharacter && value.libraryCharacter.id !== value.characterId || original.characterId && ['patch_library_character', 'delete_library_character', 'restore_library_character'].includes(original.operation) && value.characterId !== original.characterId) throw new Error('原角色库结果与目标不一致。');
    if (value.video && value.video.workId !== value.workId || value.cardSet && value.cardSet.set.workId !== value.workId || value.set && value.set.workId !== value.workId) throw new Error('原项目结果与目标不一致。');
    if (value.card && value.card.id !== value.cardId || original.cardId && value.cardId !== original.cardId) throw new Error('原卡牌结果与目标不一致。');
  }
  function immediateReceipt(value: unknown, original: PendingContent): ContentReceipt {
    if (['create_work', 'duplicate_work', 'create_video', 'create_card_set'].includes(original.operation)) {
      const detail = value as WorkDetail;
      if (!detail?.work?.id) throw new Error('作品创建结果不完整，请查询原请求。');
      return { ...original, workId: detail.work.id, work: detail.work, book: detail.book, video: detail.video, cardSet: detail.cardSet, changed: true, updatedAt: detail.work.updatedAt };
    }
    if (['create_series', 'patch_series', 'reorder_series'].includes(original.operation)) {
      const series = value as Series;
      if (!series?.id || original.seriesId && series.id !== original.seriesId) throw new Error('系列返回结果不完整，请查询原请求。');
      return { ...original, seriesId: series.id, series, changed: true, updatedAt: series.updatedAt };
    }
    if (['delete_work', 'delete_character', 'purge_work', 'delete_library_character', 'delete_card'].includes(original.operation)) {
      const flag = original.operation === 'purge_work' ? 'purged' : 'deleted';
      if ((value as Record<string, unknown>)?.[flag] !== true) throw new Error('删除结果不完整，请查询原请求。');
      return { ...original, changed: true, purged: flag === 'purged' || original.operation === 'delete_library_character', updatedAt: original.expectedUpdatedAt || new Date().toISOString() };
    }
    if (['create_library_character', 'patch_library_character', 'restore_library_character', 'duplicate_library_character'].includes(original.operation)) {
      const character = value as LibraryCharacter;
      if (!character?.id || !character.updatedAt) throw new Error('角色库结果不完整，请查询原请求。');
      return { ...original, characterId: character.id, libraryCharacter: character, changed: true, updatedAt: character.updatedAt };
    }
    if (original.operation === 'patch_video') {
      const project = value as VideoProject;
      if (!project?.workId || !project.updatedAt) throw new Error('视频保存结果不完整，请查询原请求。');
      return { ...original, workId: project.workId, video: project, changed: true, updatedAt: project.updatedAt };
    }
    if (original.operation === 'patch_card_set') {
      const project = value as CardProject;
      const set = project?.set || value as CardSet;
      if (!set?.workId || !set.updatedAt) throw new Error('卡组保存结果不完整，请查询原请求。');
      return { ...original, workId: set.workId, set, cardSet: project?.set ? project : undefined, changed: true, updatedAt: set.updatedAt };
    }
    if (['patch_card', 'add_card'].includes(original.operation)) {
      const card = value as CardItem;
      if (!card?.id || !card.updatedAt) throw new Error('卡牌保存结果不完整，请查询原请求。');
      return { ...original, cardId: card.id, card, changed: true, updatedAt: card.updatedAt };
    }
    if (original.operation === 'patch_book') {
      const book = value as Book;
      if (!book?.updatedAt) throw new Error('创作设定结果不完整，请查询原请求。');
      return { ...original, book, changed: true, updatedAt: book.updatedAt };
    }
    if (['add_character', 'use_library_character'].includes(original.operation)) {
      const character = value as Character & { bookUpdatedAt: string };
      if (!character?.id || !character.bookUpdatedAt) throw new Error('角色结果不完整，请查询原请求。');
      return { ...original, characterId: character.id, character, changed: true, updatedAt: character.bookUpdatedAt };
    }
    const work = value as Work;
    if (!work?.id || original.workId && work.id !== original.workId) throw new Error('作品返回结果不完整，请查询原请求。');
    return { ...original, workId: work.id, work, changed: true, updatedAt: work.updatedAt };
  }
  async function finish(scope: string, original: PendingContent, receipt: ContentReceipt) {
    if (identity() !== scope) return false;
    validateReceipt(receipt, original);
    await options.confirmed?.(receipt);
    if (identity() !== scope) return false;
    result.value = receipt; remember(null); pending.value = null; needsCheck.value = false; error.value = ''; failedStatus.value = 0;
    originalBody = null; hasOriginalBody.value = false; queryMissing.value = false; retryConflict = false;
    return true;
  }
  function serializeBody(body: Record<string, unknown>, original: PendingContent, reentered = false) {
    const input: Record<string, unknown> = reentered && original.fields ? Object.fromEntries(original.fields.map(field => [field, body[field]])) : { ...body };
    input.requestKey = original.requestKey;
    if (original.expectedUpdatedAt !== undefined) input.expectedUpdatedAt = original.expectedUpdatedAt;
    else delete input.expectedUpdatedAt;
    if (original.operation === 'use_library_character') input.workId = original.workId;
    return JSON.stringify(input);
  }
  async function send(scope: string, original: PendingContent, serialized: string, retrying: boolean) {
    submitting.value = true; queryMissing.value = false; queryFailedStatus.value = 0; error.value = ''; failedStatus.value = 0; retryConflict = false;
    let acknowledged = false;
    try {
      const input = JSON.parse(serialized) as Record<string, unknown>;
      const response = original.method === 'DELETE' ? await api.request<unknown>(original.path, { method: 'DELETE', body: input }) : original.method === 'PATCH' ? await api.patch<unknown>(original.path, input) : await api.post<unknown>(original.path, input);
      if (identity() !== scope) return null;
      const receipt = immediateReceipt(response, original); acknowledged = true;
      return await finish(scope, original, receipt) ? receipt : null;
    } catch (failure) {
      if (identity() !== scope) return null;
      error.value = formatApiError(failure);
      failedStatus.value = failure instanceof ApiError ? failure.status : 0;
      retryConflict = retrying && !acknowledged && failure instanceof ApiError && !failure.commitUnconfirmed && failure.status === 409;
      if (!retrying && !acknowledged && failure instanceof ApiError && !failure.commitUnconfirmed && failure.status >= 400 && failure.status < 500 && failure.status !== 408) {
        remember(null); pending.value = null; needsCheck.value = false; originalBody = null; hasOriginalBody.value = false;
      }
      return null;
    } finally { if (identity() === scope) submitting.value = false; }
  }
  async function start(operation: ContentOperation, body: Record<string, unknown> = {}) {
    if (blocked.value || !options.userID()) return null;
    const scope = identity(), original = metadata({ ...operation, expectedUpdatedAt: operation.expectedUpdatedAt ?? (typeof body.expectedUpdatedAt === 'string' ? body.expectedUpdatedAt : undefined), requestKey: createRequestKey() });
    try {
      // 原请求正文只保留在本实例内存，刷新仅恢复无正文的元信息。
      originalBody = serializeBody(body, original);
      original.fields = Object.keys(JSON.parse(originalBody)).filter(field => !['requestKey', 'expectedUpdatedAt'].includes(field));
    } catch (failure) { error.value = formatApiError(failure); return null; }
    originalScope = scope; hasOriginalBody.value = true; pending.value = original; result.value = null; needsCheck.value = true; remember(original);
    return send(scope, original, originalBody, false);
  }
  async function retryOriginal(bodyOverride?: Record<string, unknown>) {
    if (!canRetry.value || !pending.value) return null;
    const scope = identity(), original = pending.value;
    try {
      if (bodyOverride !== undefined) { originalBody = serializeBody(bodyOverride, original, true); hasOriginalBody.value = true; }
      if (!originalBody) { error.value = '原输入已不在本页，请重新填写原输入后重试。'; return null; }
      return send(scope, original, originalBody, true);
    } catch (failure) { if (identity() === scope) error.value = formatApiError(failure); return null; }
  }
  async function inspect() {
    if (!pending.value || submitting.value || checking.value || identity() !== originalScope) return null;
    const scope = identity(), original = pending.value; checking.value = true; queryMissing.value = false; queryFailedStatus.value = 0; error.value = '';
    try {
      const receipt = await api.get<ContentReceipt | null>(`/api/v1/content-commands/${encodeURIComponent(original.requestKey)}`);
      if (identity() !== scope) return null;
      if (receipt === null) { queryMissing.value = true; error.value = '暂未查到原操作结果，请继续查询；本页不会自动重新提交。'; return null; }
      return await finish(scope, original, receipt) ? receipt : null;
    } catch (failure) { if (identity() === scope) { error.value = formatApiError(failure); queryFailedStatus.value = failure instanceof ApiError ? failure.status : 0; } return null; }
    finally { if (identity() === scope) checking.value = false; }
  }
  function abandon() {
    if (!canAbandon.value) return false;
    remember(null); reset(); return true;
  }
  return { pending, submitting, checking, needsCheck, blocked, error, failedStatus, queryMissing, queryFailedStatus, hasOriginalBody, canRetry, canAbandon, result, start, retryOriginal, inspect, abandon, restore, reset };
}
