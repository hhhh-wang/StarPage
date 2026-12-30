import { computed, onBeforeUnmount, reactive, ref, watch } from "vue";
import { ApiError, createRequestKey, formatApiError } from "@starpage/api-client";
import { api, downloadPrivateFile } from "../../lib/api";
import { isJobStatus, watchJob, type JobWatcher } from "../../lib/jobs";
import { useToastStore } from "../../stores/toast";
import type { Artifact, Job, JobEstimate, JobList } from "../../types";

export const exportFormats = [
  { value: "pdf", label: "PDF 星页", detail: "保留排版，适合阅读与打印", icon: "book", level: 0 },
  { value: "png", label: "PNG 图片包", detail: "逐页高清图片，ZIP 下载", icon: "image", level: 0 },
  { value: "ppt", label: "PowerPoint", detail: "逐页完整画布图片，保留比例用于演示", icon: "layers", level: 2 },
  { value: "saddle", label: "骑马钉 PDF", detail: "按折页顺序拼版，含出血及必要空白页", icon: "printer", level: 2 },
  { value: "capcut", label: "剪映草稿", detail: "包含页面图片和已生成音轨的时间线", icon: "video", level: 3 },
];

type ExportSettings = {
  format: string;
  resolution: string;
  watermark: boolean;
  expectedRevision: number;
  expectedCost: number;
};

type PendingExport = { requestKey: string; jobId?: string; settings?: ExportSettings };
type ExportEditor = {
  scope: () => string;
  ownerId: () => string;
  workId: () => string;
  revision: () => number | undefined;
  memberLevel: () => number;
  save: () => Promise<boolean>;
  reload: (scope: string) => Promise<void>;
};

function readPending(key: string): PendingExport | undefined {
  try {
    const value = JSON.parse(sessionStorage.getItem(key) || "null");
    if (typeof value?.requestKey !== "string" || !/^[A-Za-z0-9_.:-]{1,100}$/.test(value.requestKey)) return;
    const pending: PendingExport = { requestKey: value.requestKey };
    if (typeof value.jobId === "string" && value.jobId.length <= 200) pending.jobId = value.jobId;
    const settings = value.settings;
    if (settings && exportFormats.some(item => item.value === settings.format) &&
      ["720p", "1080p", "2k", "4k"].includes(settings.resolution) && typeof settings.watermark === "boolean" &&
      Number.isSafeInteger(settings.expectedRevision) && settings.expectedRevision > 0 &&
      Number.isSafeInteger(settings.expectedCost) && settings.expectedCost >= 0) {
      const { format, resolution, watermark, expectedRevision, expectedCost } = settings;
      pending.settings = { format, resolution, watermark, expectedRevision, expectedCost };
    }
    return pending;
  } catch { return; }
}

export function useDocumentExport(editor: ExportEditor) {
  const toast = useToastStore();
  const open = ref(false);
  const format = ref("pdf");
  const resolution = ref("1080p");
  const watermark = ref(false);
  const phase = ref<"idle" | "refreshing" | "checking" | "exporting" | "canceling" | "downloading">("idle");
  const busy = computed(() => phase.value !== "idle");
  const job = ref<Job | null>(null);
  const artifact = ref<Artifact | null>(null);
  const estimate = ref<JobEstimate | null>(null);
  const stale = computed(() => !pending.value && !artifact.value && (estimate.value?.revision ?? 0) > (editor.revision() ?? 0));
  const pricing = ref(false);
  const priceError = ref("");
  const error = ref("");
  const pending = ref<PendingExport>();
  const missing = ref(false);
  const canManage = computed(() => phase.value === "exporting" && pending.value?.jobId &&
    (job.value?.status === "queued" || job.value?.status === "running"));
  const storageKey = () => `starpage.editor.export.${editor.ownerId()}:${editor.workId()}`;
  let watcher: JobWatcher | undefined;
  let version = 0;
  let quoteVersion = 0;

  function remember(value?: PendingExport) {
    pending.value = value;
    missing.value = false;
    try {
      if (value) sessionStorage.setItem(storageKey(), JSON.stringify(value));
      else sessionStorage.removeItem(storageKey());
    } catch { /* 本页仍可按原请求查询。 */ }
  }

  function stop() {
    version++;
    quoteVersion++;
    watcher?.cancel();
    watcher = undefined;
  }

  watch([editor.scope, storageKey], () => {
    stop();
    phase.value = "idle";
    job.value = artifact.value = estimate.value = null;
    pricing.value = missing.value = false;
    priceError.value = error.value = "";
    pending.value = editor.ownerId() && editor.workId() ? readPending(storageKey()) : undefined;
    open.value = !!pending.value;
    const settings = pending.value?.settings;
    format.value = settings?.format ?? "pdf";
    resolution.value = settings?.resolution ?? "1080p";
    watermark.value = settings?.watermark ?? editor.memberLevel() < 2;
    if (pending.value) error.value = "上次导出结果尚未确认，请查询原任务。";
  }, { immediate: true, flush: "sync" });
  onBeforeUnmount(stop);

  async function quote() {
    if (!open.value || !editor.workId() || busy.value || artifact.value || pending.value) return;
    const current = ++quoteVersion;
    pricing.value = true;
    priceError.value = "";
    estimate.value = null;
    try {
      const price = await api.post<JobEstimate>("/api/v1/jobs/estimate", {
        workId: editor.workId(), capability: "export", parameters: { format: format.value, resolution: resolution.value },
      });
      if (current !== quoteVersion) return;
      if (!Number.isSafeInteger(price?.cost) || price.cost < 0 || typeof price.canRun !== "boolean") {
        throw new Error("导出报价不完整，请重新计算积分。");
      }
      estimate.value = price;
    } catch (cause) {
      if (current === quoteVersion) priceError.value = formatApiError(cause);
    } finally {
      if (current === quoteVersion) pricing.value = false;
    }
  }

  watch([open, format, resolution], () => {
    if (!open.value || pending.value || artifact.value || busy.value) return;
    job.value = null;
    error.value = "";
    void quote();
  });

  function show() {
    if (!artifact.value && !pending.value) {
      if (editor.memberLevel() < 2) {
        if (!["pdf", "png"].includes(format.value)) format.value = "pdf";
        watermark.value = true;
      }
      if (editor.memberLevel() < 3 && resolution.value === "4k") resolution.value = "1080p";
    }
    open.value = true;
  }

  function choose(item: (typeof exportFormats)[number]) {
    if (artifact.value || pending.value || busy.value) return;
    if (editor.memberLevel() < item.level) {
      toast.info(item.level >= 3 ? "剪映草稿需要全能版会员权益" : "该格式需要畅享版或更高会员权益");
      return;
    }
    error.value = "";
    format.value = item.value;
  }

  function matchesRequest(value: Job) {
    const request = pending.value;
    return !!request && !!value?.id && value.workId === editor.workId() && value.capability === "export" &&
      value.requestKey === request.requestKey && (!request.jobId || value.id === request.jobId) && isJobStatus(value.status);
  }

  async function observe(original: Job, current: number, confirmed: boolean) {
    const request = pending.value;
    if (!request || !matchesRequest(original)) {
      throw new Error("导出任务与当前请求不一致，请查询原任务。");
    }
    job.value = original;
    remember({ ...request, jobId: original.id });
    phase.value = "exporting";
    if (original.status === "queued" || original.status === "running") {
      watcher = watchJob(original.id, progress => {
        if (current === version) job.value = progress;
      });
      try {
        const finished = await watcher.promise;
        if (current === version) job.value = finished;
      } catch (cause) {
        if (current !== version) return;
        if (job.value.status !== "failed" && job.value.status !== "canceled") throw cause;
      }
    }
    if (current !== version) return;
    if (job.value.status === "failed" || job.value.status === "canceled") {
      remember();
      throw new Error(job.value.error || (job.value.status === "canceled" ? "导出已取消" : "导出失败"));
    }
    const file = job.value.output?.artifact as Artifact | undefined;
    if (job.value.status !== "succeeded" || !file?.url) {
      if (confirmed && job.value.status === "succeeded") remember();
      throw new Error("导出任务未返回可下载文件，请先核对任务结果。");
    }
    artifact.value = file;
    remember();
    toast.success("导出完成，原版本文件已生成");
  }

  function finishRequest(current: number) {
    if (current !== version) return;
    phase.value = "idle";
    if (!artifact.value && !pending.value) void quote();
  }

  async function inspect() {
    const request = pending.value;
    if (!request || busy.value) return;
    const current = ++version;
    phase.value = "checking";
    error.value = "";
    missing.value = false;
    try {
      const result = await api.get<JobList>("/api/v1/jobs", {
        requestKey: request.requestKey, capability: "export", page: 1, pageSize: 20,
      });
      if (current !== version) return;
      const match = result.items.find(item => item.requestKey === request.requestKey && item.workId === editor.workId());
      if (!match) {
        missing.value = true;
        error.value = "暂未查到原导出任务，请稍后再查。";
        return;
      }
      await observe(match, current, true);
    } catch (cause) {
      if (current === version) error.value = formatApiError(cause);
    } finally {
      finishRequest(current);
    }
  }

  async function refreshDocument() {
    if (busy.value || !stale.value) return;
    const current = ++version;
    const expected = estimate.value?.revision;
    phase.value = "refreshing";
    error.value = "";
    try {
      await editor.reload(editor.scope());
      if (current === version && expected && (editor.revision() ?? 0) < expected) {
        error.value = "尚未读取到最新版本，请稍后再刷新。";
      }
    } catch (cause) {
      if (current === version) error.value = formatApiError(cause);
    } finally {
      finishRequest(current);
    }
  }

  async function start() {
    if (!editor.workId() || busy.value || stale.value || pricing.value || artifact.value) return;
    const original = pending.value;
    const price = estimate.value;
    if (original) {
      if (!missing.value || !original.settings || original.jobId) return;
      const { expectedRevision, expectedCost } = original.settings;
      if (!window.confirm(`沿用原请求导出版本 ${expectedRevision}，预计 ${expectedCost} 积分。已有任务将返回原结果，是否继续？`)) return;
    } else if (!price?.canRun) return;
    const current = ++version;
    phase.value = "exporting";
    error.value = "";
    job.value = null;
    try {
      if (!original && !await editor.save()) throw new Error("请先处理作品保存问题，再生成文件。");
      if (current !== version) return;
      const revision = editor.revision();
      if (!original && (!revision || !price)) throw new Error("请重新读取作品版本和所需积分。");
      const settings = original?.settings ?? {
        format: format.value, resolution: resolution.value, watermark: watermark.value,
        expectedRevision: revision!, expectedCost: price!.cost,
      };
      const requestKey = original?.requestKey || createRequestKey();
      remember({ requestKey, settings });
      const result = await api.post<Job>("/api/v1/exports", {
        workId: editor.workId(), ...settings, requestKey,
        bleed: settings.format === "saddle", includeAudio: settings.format === "capcut",
      });
      if (current === version) await observe(result, current, false);
    } catch (cause) {
      if (current !== version) return;
      error.value = formatApiError(cause);
      if (!job.value && cause instanceof ApiError && !cause.commitUnconfirmed && cause.status >= 400 && cause.status < 500) {
        if (!original || cause.status !== 429) remember();
      }
    } finally {
      finishRequest(current);
    }
  }

  function background() {
    if (!canManage.value) return;
    stop();
    phase.value = "idle";
    open.value = false;
    toast.info("导出将在后台继续，可在这里或任务中心查询。");
  }

  async function cancel() {
    const id = pending.value?.jobId;
    if (!canManage.value || !id || !window.confirm("确认取消本次导出？取消成功后将释放预扣积分。")) return;
    stop();
    const current = version;
    phase.value = "canceling";
    error.value = "";
    try {
      const result = await api.post<Job>(`/api/v1/jobs/${encodeURIComponent(id)}/cancel`);
      if (current !== version) return;
      if (!matchesRequest(result) || result.status !== "canceled") {
        throw new Error("请核对原任务的最终状态。");
      }
      remember();
      job.value = null;
      toast.success("导出已取消，预扣积分已释放");
    } catch (cause) {
      if (current === version) error.value = "取消结果待核对。" + formatApiError(cause);
    } finally {
      finishRequest(current);
    }
  }

  function dismiss() {
    if (!pending.value || !missing.value || busy.value || pending.value.settings && !pending.value.jobId) return;
    if (!window.confirm("请先在任务中心核实原导出。确认结束本次核对？")) return;
    remember();
    job.value = null;
    error.value = "";
    void quote();
  }

  function regenerate() {
    if (!artifact.value || busy.value) return;
    artifact.value = job.value = null;
    error.value = "";
    show();
    void quote();
  }

  async function download() {
    const file = artifact.value;
    if (!file || busy.value) return;
    const current = ++version;
    phase.value = "downloading";
    error.value = "";
    try {
      await downloadPrivateFile(file.url, file.name, file);
    } catch (cause) {
      if (current === version) error.value = formatApiError(cause);
    } finally {
      if (current === version) phase.value = "idle";
    }
  }

  return reactive({
    open, format, resolution, watermark, job, artifact, estimate, error, pricing, priceError, phase, busy, pending, missing,
    show, quote, stale, refreshDocument, choose, inspect, start, background, cancel, canManage, dismiss, regenerate, download,
  });
}
