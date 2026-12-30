import { reactive } from "vue";
import { ApiError, createRequestKey, formatApiError } from "@starpage/api-client";
import { api } from "../../lib/api";
import type { Job, JobList, VideoExportOptions } from "../../types";

type ExportRequest = {
  workId: string;
  requestKey: string;
  expectedUpdatedAt: string;
  format: "mp4";
  resolution: "720p" | "1080p";
  narrationAssetId: string;
  musicAssetId: string;
};

function restoreRequest(key: string, workId: string): ExportRequest | null {
  try {
    const value = JSON.parse(sessionStorage.getItem(key) || "null");
    if (value?.workId !== workId || value.format !== "mp4" || !["720p", "1080p"].includes(value.resolution)) return null;
    const fields = [value.requestKey, value.expectedUpdatedAt, value.narrationAssetId, value.musicAssetId];
    if (!fields.every(item => typeof item === "string" && item.length <= 200) || !value.requestKey || !value.expectedUpdatedAt) return null;
    return {
      workId, requestKey: value.requestKey, format: "mp4", expectedUpdatedAt: value.expectedUpdatedAt,
      resolution: value.resolution, narrationAssetId: value.narrationAssetId, musicAssetId: value.musicAssetId,
    };
  } catch {
    return null;
  }
}

function initialState() {
  return {
    server: false, legacyTicket: false, loading: false, checking: false, canRetry: false,
    optionsError: "", message: "", jobId: "",
    resolution: "1080p" as ExportRequest["resolution"],
    narrationAssetId: "", musicAssetId: "",
    audio: [] as VideoExportOptions["audio"],
    pending: null as ExportRequest | null,
  };
}

export function useVideoExport() {
  const state = reactive(initialState());
  let ownerId = "";
  let workId = "";
  let storageKey = "";
  let version = 0;

  function reset() {
    version++;
    ownerId = workId = storageKey = "";
    Object.assign(state, initialState());
  }

  function remember(request: ExportRequest | null) {
    state.pending = request;
    try {
      if (request) sessionStorage.setItem(storageKey, JSON.stringify(request));
      else sessionStorage.removeItem(storageKey);
    } catch {
      // 禁用会话存储时仍保留当前页面的请求标识。
    }
  }

  async function open(owner: string, id: string) {
    reset();
    ownerId = owner;
    workId = id;
    storageKey = `starpage.video.export.${owner}.${id}`;
    state.pending = restoreRequest(storageKey, id);
    if (state.pending) {
      state.resolution = state.pending.resolution;
      state.narrationAssetId = state.pending.narrationAssetId;
      state.musicAssetId = state.pending.musicAssetId;
      state.message = "有一笔视频导出待确认，请先查询原任务。";
    }
    await loadOptions();
  }

  async function loadOptions() {
    if (!workId || state.loading) return;
    const current = version;
    state.loading = true;
    state.optionsError = "";
    try {
      const options = await api.get<VideoExportOptions>(`/api/v1/works/${encodeURIComponent(workId)}/video/export-options`);
      if (current !== version) return;
      state.legacyTicket = false;
      state.server = options.server === true;
      state.audio = state.server && Array.isArray(options.audio) ? options.audio : [];
    } catch (error) {
      if (current !== version) return;
      // 旧服务在领票时计次，只有缺少选项接口时才兼容无编号票据。
      state.legacyTicket = error instanceof ApiError && error.status === 404;
      if (!state.legacyTicket) state.optionsError = formatApiError(error);
    } finally {
      if (current === version) state.loading = false;
    }
  }

  function matches(job: Job, request: ExportRequest) {
    return Boolean(job?.id) && job.ownerId === ownerId && job.workId === workId &&
      job.capability === "export" && job.requestKey === request.requestKey;
  }

  function acknowledge(job: Job) {
    remember(null);
    state.canRetry = false;
    state.jobId = job.id;
    state.message = "已找到导出任务，可在任务中心查看进度和下载成片。";
  }

  async function inspect() {
    const request = state.pending;
    if (!request || state.checking) return;
    const current = version;
    state.checking = true;
    state.canRetry = false;
    try {
      const result = await api.get<JobList>("/api/v1/jobs", { requestKey: request.requestKey, capability: "export", pageSize: 1 });
      if (current !== version) return;
      const original = result.items.find(job => matches(job, request));
      if (original) {
        acknowledge(original);
      } else if (result.total === 0 && result.items.length === 0) {
        state.canRetry = true;
        state.message = "还没查到这笔任务。可以按原版本和音轨重试。";
      } else {
        state.message = "任务信息与原请求不符，请在任务中心核对。";
      }
    } catch (error) {
      if (current === version) state.message = formatApiError(error);
    } finally {
      if (current === version) state.checking = false;
    }
  }

  async function submit(expectedUpdatedAt: string) {
    if (!workId || state.checking || (state.pending && !state.canRetry)) return;
    if (!expectedUpdatedAt) throw new Error("请先保存视频项目。");
    const request: ExportRequest = state.pending || {
      workId, format: "mp4", expectedUpdatedAt, requestKey: createRequestKey(),
      resolution: state.resolution, narrationAssetId: state.narrationAssetId, musicAssetId: state.musicAssetId,
    };
    const current = version;
    state.message = "";
    state.jobId = "";
    state.canRetry = false;
    remember(request);
    try {
      const job = await api.post<Job>("/api/v1/exports", request);
      if (current !== version) return;
      if (!matches(job, request)) throw new Error("任务回执不完整，请查询原请求。");
      acknowledge(job);
      state.message = "已提交视频合成，可在任务中心查看进度和下载成片。";
    } catch (error) {
      if (current !== version) return;
      if (error instanceof ApiError && error.status >= 400 && error.status < 500 && !error.commitUnconfirmed) {
        remember(null);
        throw error;
      }
      state.message = "提交结果待确认，请先查询原任务。";
    }
  }

  return { state, open, reset, loadOptions, inspect, submit };
}
