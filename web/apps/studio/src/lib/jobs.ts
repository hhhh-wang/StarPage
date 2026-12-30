import type { Job, JobStatus } from "../types";
import { ApiError } from "@starpage/api-client";
import { api, API_BASE_URL, TOKEN_KEY } from "./api";

export type JobWatcher = {
  promise: Promise<Job>;
  cancel: () => void;
};

export type JobConnection = "connecting" | "streaming" | "polling" | "reconnecting";

export function isJobStatus(value: unknown): value is JobStatus {
  return value === "queued" || value === "running" || value === "succeeded" || value === "failed" || value === "canceled";
}

export class JobObservationError extends Error {
  constructor(message = "任务进度连接中断，可重新连接或到任务中心查询，勿重复提交生成。") {
    super(message);
    this.name = "JobObservationError";
  }
}

export function watchJob(jobID: string, onProgress?: (job: Job) => void, onConnection?: (state: JobConnection) => void): JobWatcher {
  let stopped = false;
  let polling = false;
  let failures = 0;
  let timer: number | undefined;
  let source: EventSource | undefined;
  const controller = new AbortController();
  let resolve!: (job: Job) => void;
  let reject!: (error: Error) => void;
  const promise = new Promise<Job>((accept, decline) => { resolve = accept; reject = decline; });

  function clearTimer() { if (timer !== undefined) window.clearTimeout(timer); timer = undefined; }
  function stop() {
    stopped = true;
    clearTimer();
    source?.close(); source = undefined;
    controller.abort();
  }
  function fail(error: Error) { if (!stopped) { stop(); reject(error); } }
  function receive(value: unknown): boolean {
    if (stopped) return false;
    const job = value as Job;
    if (!job || job.id !== jobID || !isJobStatus(job.status)) return false;
    onProgress?.(job);
    if (job.status === "succeeded") { stop(); resolve(job); }
    else if (job.status === "failed" || job.status === "canceled") fail(new Error(job.error || (job.status === "canceled" ? "任务已取消" : "任务执行失败")));
    return true;
  }
  function schedulePoll(delay: number) {
    clearTimer();
    if (!stopped) timer = window.setTimeout(() => void poll(), delay);
  }
  async function poll() {
    if (stopped || polling) return;
    clearTimer(); polling = true;
    try {
      const job = await api.get<Job>(`/api/v1/jobs/${encodeURIComponent(jobID)}`, undefined, { signal: controller.signal });
      if (stopped) return;
      if (!receive(job)) throw new JobObservationError("进度响应无法识别，请重新查询任务。");
      failures = 0;
      if (!stopped) { onConnection?.("polling"); schedulePoll(1200); }
    } catch (error) {
      if (stopped) return;
      if (error instanceof ApiError && [401, 403, 404].includes(error.status)) fail(new JobObservationError(error.message));
      else if (++failures > 4) fail(new JobObservationError());
      else { onConnection?.("reconnecting"); schedulePoll(Math.min(8000, 1000 * 2 ** (failures - 1))); }
    } finally { polling = false; }
  }
  function usePolling() {
    if (stopped) return;
    source?.close(); source = undefined;
    clearTimer(); onConnection?.("polling");
    void poll();
  }
  function onEvent(event: Event) {
    if (stopped || !source) return;
    try {
      if (!receive(JSON.parse((event as MessageEvent).data))) { usePolling(); return; }
      if (!stopped) { onConnection?.("streaming"); clearTimer(); timer = window.setTimeout(usePolling, 12000); }
    } catch { usePolling(); }
  }

  onConnection?.("connecting");
  try {
    const token = localStorage.getItem(TOKEN_KEY);
    if (token && typeof EventSource !== "undefined") {
      source = new EventSource(`${API_BASE_URL.replace(/\/$/, "")}/api/v1/jobs/${encodeURIComponent(jobID)}/events?token=${encodeURIComponent(token)}`);
      source.addEventListener("progress", onEvent);
      source.addEventListener("done", onEvent);
      source.onerror = usePolling;
      timer = window.setTimeout(usePolling, 1600);
    } else usePolling();
  } catch { usePolling(); }
  // cancel 仅停止页面观察，服务端任务继续运行，可按同一 ID 重新连接。
  return { promise, cancel: stop };
}
