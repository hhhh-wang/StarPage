import { computed, onBeforeUnmount, reactive, ref, watch } from "vue";
import { ApiError, createRequestKey, formatApiError } from "@starpage/api-client";
import { api } from "../../lib/api";
import { isJobStatus, watchJob, type JobWatcher } from "../../lib/jobs";
import { useToastStore } from "../../stores/toast";
import type { Job, JobList, JobStatus } from "../../types";

type Estimate = {
  revision: number;
  pageCount: number;
  costPerPage: number;
  totalCost: number;
  balance: number;
  canRun: boolean;
  blockedReason?: string;
};

type PendingBatch = {
  requestId: string;
  pageCount: number;
  revision?: number;
  totalCost?: number;
  submitted?: number;
};

function hasQuote(batch: PendingBatch) {
  return Number.isSafeInteger(batch.revision) && batch.revision! > 0 &&
    Number.isSafeInteger(batch.totalCost) && batch.totalCost! >= 0;
}

type BatchEditor = {
  scope: () => string;
  storageKey: () => string;
  workId: () => string;
  revision: () => number | undefined;
  pageCount: () => number;
  clean: () => boolean;
  save: () => Promise<boolean>;
  reload: (scope: string) => Promise<void>;
};

export function usePageBatch(editor: BatchEditor) {
  const toast = useToastStore();
  const estimate = ref<Estimate>();
  const pending = ref<PendingBatch>();
  const phase = ref<"idle" | "pricing" | "submitting" | "checking" | "running">("idle");
  const canceling = ref(false);
  const error = ref("");
  const summary = ref("");
  const total = ref(0);
  const statuses = reactive(new Map<string, JobStatus>());
  const active = computed(() => Array.from(statuses).filter(([, status]) => status === "queued" || status === "running").map(([id]) => id));
  const finished = computed(() => statuses.size - active.value.length);
  const busy = computed(() => phase.value !== "idle" || canceling.value);
  const watching = new Set<JobWatcher>();
  let version = 0;

  function remember(value?: PendingBatch) {
    pending.value = value;
    try {
      if (value) sessionStorage.setItem(editor.storageKey(), JSON.stringify(value));
      else sessionStorage.removeItem(editor.storageKey());
    } catch { /* 浏览器禁用存储时保留当前页内的查询凭据。 */ }
  }

  function stopWatching() {
    version++;
    watching.forEach(watcher => watcher.cancel());
    watching.clear();
  }

  watch([editor.scope, editor.storageKey], () => {
    stopWatching();
    statuses.clear();
    phase.value = "idle";
    canceling.value = false;
    error.value = summary.value = "";
    estimate.value = pending.value = undefined;
    if (!editor.workId()) return;
    try {
      const saved: PendingBatch | null = JSON.parse(sessionStorage.getItem(editor.storageKey()) || "null");
      if (saved && typeof saved.requestId === "string" && /^[a-zA-Z0-9_-]{8,100}$/.test(saved.requestId) &&
        Number.isSafeInteger(saved.pageCount) && saved.pageCount > 0 &&
        (saved.submitted === undefined || Number.isSafeInteger(saved.submitted) && saved.submitted > 0 && saved.submitted <= saved.pageCount)) {
        pending.value = saved;
      }
    } catch { /* 损坏的本地记录不能用于恢复。 */ }
  }, { immediate: true, flush: "sync" });
  watch([editor.revision, editor.pageCount, editor.clean], () => { estimate.value = undefined; }, { flush: "sync" });
  onBeforeUnmount(stopWatching);

  async function quote() {
    const current = version;
    estimate.value = undefined;
    if (!await editor.save() || current !== version) throw new Error("请先保存当前作品，再计算页面积分。");
    const result = await api.get<Estimate>(`/api/v1/works/${editor.workId()}/pages/generation-estimate`);
    if (current !== version || !editor.clean() || result.revision !== editor.revision() || result.pageCount !== editor.pageCount()) {
      throw new Error("作品已更新，请核对最新页面后刷新预估。");
    }
    if (!Number.isSafeInteger(result.costPerPage) || result.costPerPage < 0 || !Number.isSafeInteger(result.totalCost) ||
      result.totalCost !== result.costPerPage * result.pageCount || typeof result.canRun !== "boolean") {
      throw new Error("预估积分不完整，请重新获取。");
    }
    estimate.value = result;
    return result;
  }

  function validateBatchJobs(jobs: Job[], batch: PendingBatch) {
    const ids = new Set<string>();
    const pages = new Set<number>();
    for (const job of jobs) {
      const number = job?.input?.batchPageNumber;
      if (!job?.id || job.requestId !== batch.requestId || job.workId !== editor.workId() || job.capability !== "page_image" ||
        !isJobStatus(job.status) || ids.has(job.id) || job.input?.batchPageCount !== batch.pageCount ||
        (batch.revision !== undefined && job.input.batchRevision !== batch.revision) ||
        typeof number !== "number" || !Number.isSafeInteger(number) || number < 1 || number > batch.pageCount || pages.has(number)) {
        throw new Error("批量任务与本次请求不一致，请重新核对。");
      }
      ids.add(job.id);
      pages.add(number);
    }
    return jobs;
  }

  async function lookup(batch: PendingBatch) {
    const jobs: Job[] = [];
    for (let page = 1; ; page++) {
      const list = await api.get<JobList>("/api/v1/jobs", { requestId: batch.requestId, capability: "page_image", page, pageSize: 100 });
      if (pending.value?.requestId !== batch.requestId) return [];
      if (!Array.isArray(list?.items) || !Number.isSafeInteger(list.pageSize) || list.pageSize < 1 ||
        !Number.isSafeInteger(list.total) || list.total < 0 || list.page !== page) {
        throw new Error("查询结果不完整，请重新核对本批任务。");
      }
      for (const job of list.items) {
        if (job?.workId === editor.workId() && job.input?.batchPageCount !== undefined) jobs.push(job);
      }
      if (!list.items.length || page * list.pageSize >= list.total) return validateBatchJobs(jobs, batch);
    }
  }

  async function observe(jobs: Job[], batch: PendingBatch, current: number, reason?: string) {
    total.value = batch.pageCount;
    statuses.clear();
    for (const job of jobs) statuses.set(job.id, job.status);
    phase.value = "running";
    // 仅并行观察少量任务，给页面保存和取消请求留出连接。
    const queue = [...active.value];
    let interrupted = false;
    async function observeNext() {
      while (!interrupted && current === version && queue.length) {
        const id = queue.shift()!;
        if (statuses.get(id) === "canceled") continue;
        const watcher = watchJob(id, job => {
          if (current === version && statuses.get(id) !== "canceled") statuses.set(id, job.status);
        });
        watching.add(watcher);
        try {
          await watcher.promise;
        } catch {
          const status = statuses.get(id);
          if (status !== "failed" && status !== "canceled") interrupted = true;
        } finally {
          watching.delete(watcher);
        }
      }
    }
    await Promise.all(Array.from({ length: Math.min(3, queue.length) }, observeNext));
    if (current !== version) return;
    const outcomes = [...statuses.values()];
    const done = outcomes.filter(value => value === "succeeded").length;
    const failed = outcomes.filter(value => value === "failed").length;
    const canceled = outcomes.filter(value => value === "canceled").length;
    const submitted = batch.submitted ?? batch.pageCount;
    const missing = batch.pageCount - submitted;
    const unknown = submitted - finished.value;
    const parts = [`共 ${batch.pageCount} 页，已生成 ${done} 页`];
    if (failed) parts.push(`${failed} 页失败`);
    if (canceled) parts.push(`${canceled} 页已取消`);
    if (missing) parts.push(`${missing} 页未提交`);
    if (unknown > 0) parts.push(`${unknown} 页待核对`);
    summary.value = parts.join("，");
    if (reason) error.value = reason;
    if (unknown > 0) {
      error.value ||= "请查询原任务，核对完成前请勿重复生成。";
    } else {
      remember();
      if (done === batch.pageCount) toast.success(summary.value);
      else toast.info(summary.value);
    }
    if (done) await editor.reload(editor.scope());
  }

  async function refresh() {
    if (busy.value || !editor.workId()) return;
    const current = ++version;
    const batch = pending.value;
    phase.value = batch ? "checking" : "pricing";
    error.value = summary.value = "";
    try {
      if (!batch) { await quote(); return; }
      const jobs = await lookup(batch);
      if (current === version) await observe(jobs, batch, current);
    } catch (cause) {
      if (current === version) error.value = formatApiError(cause);
    } finally {
      if (current === version) phase.value = "idle";
    }
  }

  const canRetry = computed(() => {
    const batch = pending.value;
    return batch && hasQuote(batch) && batch.submitted === undefined && !!summary.value && !active.value.length;
  });

  async function submit(batch: PendingBatch, current: number, retrying: boolean) {
    phase.value = "submitting";
    remember(batch);
    estimate.value = undefined;
    let result: Estimate & { jobs: Job[] };
    try {
      result = await api.post(`/api/v1/works/${editor.workId()}/pages/generate-all`, {
        expectedRevision: batch.revision, expectedTotalCost: batch.totalCost,
      }, { headers: { "X-Request-ID": batch.requestId } });
      if (current !== version) return;
      if (result?.revision !== batch.revision || result?.pageCount !== batch.pageCount ||
        !Array.isArray(result.jobs) || !result.jobs.length || result.jobs.length > batch.pageCount) {
        throw new Error("批量任务结果不完整，请核对原请求。");
      }
      validateBatchJobs(result.jobs, batch);
    } catch (cause) {
      if (current !== version) return;
      const rejected = cause instanceof ApiError && cause.status >= 400 && cause.status < 500 && !cause.commitUnconfirmed;
      if (rejected && !retrying) {
        remember();
        throw cause;
      }
      phase.value = "checking";
      const jobs = await lookup(batch);
      if (current !== version) return;
      if (rejected && !jobs.length && cause.status !== 429) {
        remember();
        throw cause;
      }
      await observe(jobs, batch, current, rejected ? formatApiError(cause) : undefined);
      return;
    }
    const confirmed = { ...batch, submitted: result.jobs.length };
    remember(confirmed);
    await observe(result.jobs, confirmed, current, result.blockedReason);
  }

  async function generate() {
    if (busy.value || !editor.workId()) return;
    const original = pending.value;
    if (original ? !canRetry.value : !estimate.value?.canRun) return;
    const current = ++version;
    phase.value = original ? "checking" : "pricing";
    error.value = "";
    try {
      if (original) {
        if (!window.confirm(`按原版本和报价核对 ${original.pageCount} 页。已提交的任务会返回原结果，尚未提交时将使用原请求生成，预计 ${original.totalCost} 积分。继续吗？`)) return;
        await submit(original, current, true);
        return;
      }
      summary.value = "";
      statuses.clear();
      const price = await quote();
      if (current !== version || !price.canRun) return;
      if (!window.confirm(`生成全部 ${price.pageCount} 页，预计 ${price.totalCost} 积分。已有页面背景会被替换，是否继续？`)) return;
      await submit({
        requestId: createRequestKey(), pageCount: price.pageCount, revision: price.revision, totalCost: price.totalCost,
      }, current, false);
    } catch (cause) {
      if (current === version) error.value = formatApiError(cause);
    } finally {
      if (current === version) phase.value = "idle";
    }
  }

  async function cancel() {
    if (phase.value !== "running" || canceling.value || !active.value.length) return;
    const current = version;
    canceling.value = true;
    try {
      const result = await api.post<{ jobIds: string[] }>(`/api/v1/works/${editor.workId()}/pages/generation-cancel`, { jobIds: active.value });
      if (current !== version) return;
      for (const id of result.jobIds) if (statuses.has(id)) statuses.set(id, "canceled");
    } catch (cause) {
      if (current === version) error.value = "取消结果待核对。" + formatApiError(cause);
    } finally {
      if (current === version) canceling.value = false;
    }
  }

  function dismiss() {
    if (busy.value || canRetry.value || active.value.length || !pending.value || !window.confirm("请先在任务中心核实本批任务。结束核对后，执行中的任务仍会继续。确认结束核对？")) return;
    remember();
    error.value = summary.value = "";
  }

  return reactive({ estimate, pending, canRetry, phase, busy, canceling, error, summary, total, active, finished, refresh, generate, cancel, dismiss });
}
