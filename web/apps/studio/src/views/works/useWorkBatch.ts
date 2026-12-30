import { computed, onBeforeUnmount, ref, watch } from "vue";
import { ApiError, createRequestKey, formatApiError } from "@starpage/api-client";
import { isJobStatus } from "../../lib/jobs";
import { useSessionStore } from "../../stores/session";
import {
  exportFormats, exportLimit, inspectItem, readBatchProfile, resolutions, submitItem, validId, validPoints,
  type BatchItem, type BatchPlan, type WorkBatch,
} from "./batch-commands";

export const worksPageSize = 24;
type Selection = Pick<BatchItem, "workId" | "title" | "updatedAt" | "revision" | "cost">;

function storageKey(ownerId: string) {
  return `starpage.studio.works.batch.${ownerId}`;
}

function persist(batch: WorkBatch) {
  // 标题、错误正文和服务端回执只留在内存中。
  const items = batch.items.map(item => ({
    workId: item.workId, requestKey: item.requestKey, state: item.state, httpStatus: item.httpStatus,
    updatedAt: item.updatedAt, revision: item.revision, cost: item.cost,
    jobId: item.jobId, jobStatus: item.jobStatus, actualCost: item.actualCost,
  }));
  sessionStorage.setItem(storageKey(batch.ownerId), JSON.stringify({ ownerId: batch.ownerId, plan: batch.plan, items }));
}

function restorePlan(plan: BatchPlan): BatchPlan | null {
  if (plan?.kind === "trash") return { kind: "trash" };
  if (plan?.kind === "move" && (plan.seriesId === "" || validId(plan.seriesId))) {
    return { kind: "move", seriesId: plan.seriesId };
  }
  if (plan?.kind === "export" && exportFormats.some(format => format.value === plan.format) &&
    resolutions.includes(plan.resolution) && typeof plan.watermark === "boolean") {
    return { kind: "export", format: plan.format, resolution: plan.resolution, watermark: plan.watermark };
  }
  return null;
}

function restoreBatch(ownerId: string): WorkBatch | null {
  const raw = sessionStorage.getItem(storageKey(ownerId));
  if (!raw) return null;
  const saved = JSON.parse(raw) as WorkBatch;
  const plan = restorePlan(saved?.plan);
  if (saved?.ownerId !== ownerId || !plan || !Array.isArray(saved.items) ||
    !saved.items.length || saved.items.length > (plan.kind === "export" ? exportLimit : worksPageSize)) return null;
  const items: BatchItem[] = [];
  for (const entry of saved.items) {
    if (!validId(entry?.workId) || typeof entry.requestKey !== "string" || !/^[a-zA-Z0-9_-]{8,100}$/.test(entry.requestKey) ||
      items.some(item => item.workId === entry.workId || item.requestKey === entry.requestKey) ||
      !["waiting", "unknown", "missing", "failed", "done"].includes(entry.state)) return null;
    const item: BatchItem = {
      workId: entry.workId, requestKey: entry.requestKey, state: entry.state === "missing" ? "unknown" : entry.state,
    };
    if (Number.isInteger(entry.httpStatus)) item.httpStatus = entry.httpStatus;
    if (plan.kind === "export") {
      if (!validPoints(entry.cost) || !Number.isSafeInteger(entry.revision) || !entry.revision || entry.revision < 1) return null;
      item.revision = entry.revision;
      item.cost = entry.cost;
      if (entry.jobId !== undefined) {
        if (!validId(entry.jobId) || !isJobStatus(entry.jobStatus) ||
          !validPoints(entry.actualCost) || !["failed", "done"].includes(item.state)) return null;
        item.state = entry.jobStatus === "failed" || entry.jobStatus === "canceled" ? "failed" : "done";
        item.jobId = entry.jobId;
        item.jobStatus = entry.jobStatus;
        item.actualCost = entry.actualCost;
      } else if (item.state === "done") return null;
    } else {
      if (typeof entry.updatedAt !== "string" || entry.updatedAt.length > 64 || !Number.isFinite(Date.parse(entry.updatedAt))) return null;
      item.updatedAt = entry.updatedAt;
    }
    items.push(item);
  }
  return { ownerId, plan, items };
}

export function needsInspection(item: BatchItem) {
  return item.state === "unknown" || item.state === "missing";
}

export function canInspectItem(item: BatchItem) {
  return needsInspection(item) || item.jobStatus === "queued" || item.jobStatus === "running";
}

export function canSubmitItem(item: BatchItem) {
  if (item.jobId) return false;
  return item.state === "waiting" || item.state === "missing" ||
    (item.state === "failed" && ![400, 403, 404, 409, 422].includes(item.httpStatus ?? 0));
}

export function itemMessage(item: BatchItem) {
  if (item.actualCost !== undefined && item.actualCost !== item.cost) {
    return `任务积分与确认金额不符，原报价 ${item.cost} 积分，请到任务中心核对。`;
  }
  if (item.message) return item.message;
  if (item.state !== "failed" || item.jobId) return "";
  if (item.httpStatus === 409) return "作品版本或报价有变化，请重新选择作品。";
  if (item.httpStatus === 429) return "已达到提交频率限制，请稍后重试。";
  if (item.httpStatus === 403) return "当前没有操作权限。";
  return "上次提交失败，请核对作品和操作条件。";
}

export function useWorkBatch(refresh: () => void, blocked: () => boolean) {
  const session = useSessionStore();
  const current = ref<WorkBatch | null>(null);
  const busy = ref(false);
  const checking = ref(false);
  const workingId = ref("");
  const notice = ref("");
  const writable = computed(() => session.signedIn && session.user?.status === "active" && !blocked());
  let controller: AbortController | undefined;
  let hasRecord = false;

  function stopRun() {
    controller?.abort();
    controller = undefined;
    busy.value = false;
    checking.value = false;
    workingId.value = "";
  }

  function reset() {
    stopRun();
    hasRecord = false;
    current.value = null;
    notice.value = "";
  }

  function saveProgress(batch: WorkBatch) {
    try {
      persist(batch);
      hasRecord = true;
      return true;
    } catch {
      notice.value = "浏览器无法保存恢复记录，本批已暂停。请检查会话存储后继续。";
      return false;
    }
  }

  async function run(items: BatchItem[], inspect: boolean) {
    const batch = current.value;
    if (!batch || busy.value || !items.length || batch.ownerId !== session.user?.id || (!inspect && !writable.value)) return;
    const generation = session.generation;
    controller = new AbortController();
    const { signal } = controller;
    // 刷新时网络取消可能早于组件卸载，必须阻止旧页面继续派发下一项。
    window.addEventListener("beforeunload", stopRun, { signal });
    window.addEventListener("pagehide", stopRun, { signal });
    const active = () => !signal.aborted && current.value === batch && generation === session.generation && session.user?.id === batch.ownerId;
    busy.value = true;
    checking.value = inspect;
    notice.value = "";
    try {
      for (const item of items) {
        if (!active()) return;
        if (!inspect && !writable.value) {
          notice.value = "当前无法继续提交，剩余作品已保留。";
          break;
        }
        workingId.value = item.workId;
        const previous = item.state;
        if (!item.jobId) {
          // 写入前先落下整批原键和本项待核对标记。被打断后只查询，不能自动重放。
          item.state = "unknown";
          if (!inspect && !saveProgress(batch)) {
            item.state = previous;
            break;
          }
        }
        item.message = "";
        item.httpStatus = undefined;
        try {
          if (inspect) await inspectItem(batch, item, signal);
          else await submitItem(batch, item, signal);
        } catch (error) {
          if (!active()) return;
          item.message = formatApiError(error);
          if (!inspect && error instanceof ApiError && !error.commitUnconfirmed &&
            error.status >= 400 && error.status < 500 && error.status !== 408) {
            // 重试被拒绝也不能据此判定已失联的首次请求失败。
            if (previous !== "missing") item.state = "failed";
            item.httpStatus = error.status;
          }
        }
        if (!active()) return;
        workingId.value = "";
        if (!saveProgress(batch)) break;
        if (item.httpStatus === 429) {
          notice.value = "已达到提交频率限制，请稍后按原请求继续。";
          break;
        }
        if (item.httpStatus === 401) {
          notice.value = "请登录原账号后继续提交。";
          break;
        }
        if (!inspect && item.actualCost !== undefined && item.actualCost !== item.cost) {
          notice.value = "本批已暂停，请先核对任务费用。";
          break;
        }
      }
      if (!active()) return;
      if (batch.plan.kind !== "export") refresh();
      else if (items.some(item => item.jobId)) {
        try {
          const profile = await readBatchProfile(signal);
          if (active()) session.applyProfile(profile);
        } catch {
          if (active()) notice.value ||= "积分余额暂时无法刷新，可在任务中心核对。";
        }
      }
    } finally {
      if (active()) stopRun();
    }
  }

  function start(plan: BatchPlan, selection: Selection[]) {
    if (current.value || !writable.value || !session.user || !selection.length) return false;
    if (selection.length > (plan.kind === "export" ? exportLimit : worksPageSize)) return false;
    const items = selection.map<BatchItem>(item => ({ ...item, requestKey: createRequestKey(), state: "waiting" }));
    current.value = { ownerId: session.user.id, plan, items };
    void run(current.value.items, false);
    return true;
  }

  function inspect() {
    const items = current.value?.items.filter(canInspectItem);
    if (items) void run(items, true);
  }

  function retry(items: BatchItem[]) {
    const pending = current.value?.items.filter(item => items.includes(item) && canSubmitItem(item));
    if (pending) void run(pending, false);
  }

  function finish() {
    if (busy.value || !current.value || current.value.ownerId !== session.user?.id) return false;
    try { if (hasRecord) sessionStorage.removeItem(storageKey(current.value.ownerId)); }
    catch { notice.value = "恢复记录清除失败，请检查浏览器会话存储。"; return false; }
    reset();
    return true;
  }

  watch([() => session.user?.id, () => session.generation, () => session.signedIn], ([ownerId]) => {
    reset();
    if (!ownerId || !session.signedIn) return;
    try { current.value = restoreBatch(ownerId); }
    catch { return; }
    if (current.value) {
      hasRecord = true;
      inspect();
    }
  }, { immediate: true });
  onBeforeUnmount(reset);

  return { current, busy, checking, workingId, notice, writable, start, inspect, retry, finish };
}
