import { api } from "../../lib/api";
import type { ContentOperation, ContentReceipt } from "../../lib/content-operations";
import { isJobStatus } from "../../lib/jobs";
import type { Job, JobList, JobStatus, ProfileResponse, Work } from "../../types";
import { exportFormats as documentFormats } from "../editor/useDocumentExport";

export const exportLimit = 10;
export const exportFormats = documentFormats.map(({ value, label, level }) => ({
  value, level, label: value === "ppt" ? "PPTX 演示文稿" : label,
}));
export const resolutions = ["720p", "1080p", "2k", "4k"] as const;

export type ExportFormat = typeof exportFormats[number]["value"];
export type Resolution = typeof resolutions[number];
export type BatchPlan =
  | { kind: "move"; seriesId: string }
  | { kind: "trash" }
  | { kind: "export"; format: ExportFormat; resolution: Resolution; watermark: boolean };

export type BatchItem = {
  workId: string;
  requestKey: string;
  updatedAt?: string;
  revision?: number;
  cost?: number;
  state: "waiting" | "unknown" | "missing" | "failed" | "done";
  jobId?: string;
  jobStatus?: JobStatus;
  actualCost?: number;
  httpStatus?: number;
  title?: string;
  message?: string;
};

export type WorkBatch = {
  ownerId: string;
  plan: BatchPlan;
  items: BatchItem[];
};

export function selectionTitle(work: Work, page: Work[]) {
  if (!work.title) return `作品编号 ${work.id}`;
  return page.some(other => other.id !== work.id && other.title === work.title)
    ? `${work.title} · ${work.id.slice(-8)}` : work.title;
}

export function workChange(workId: string, expectedUpdatedAt: string, seriesId?: string): [ContentOperation, Record<string, unknown>] {
  const path = `/api/v1/works/${encodeURIComponent(workId)}`;
  if (seriesId === undefined) {
    return [{ operation: "delete_work", path, method: "DELETE", workId, expectedUpdatedAt }, { expectedUpdatedAt }];
  }
  return [{ operation: "patch_work", path, method: "PATCH", workId, expectedUpdatedAt }, { seriesId, expectedUpdatedAt }];
}

export function validId(value: unknown): value is string {
  return typeof value === "string" && /^[A-Za-z0-9_-]{1,200}$/.test(value);
}

export function validPoints(value: unknown): value is number {
  return typeof value === "number" && Number.isSafeInteger(value) && value >= 0;
}

export async function readBatchProfile(signal: AbortSignal) {
  const profile = await api.get<ProfileResponse>("/api/v1/me", undefined, { signal, cache: "no-store" });
  if (!profile?.user?.id || profile.account?.userId !== profile.user.id) throw new Error("无法核实当前作者");
  return profile;
}

export const jobLabels: Record<JobStatus, string> = {
  queued: "排队中", running: "生成中", succeeded: "已完成", failed: "生成失败", canceled: "已取消",
};

function confirmJob(batch: WorkBatch, item: BatchItem, job: Job) {
  const parameters = job?.input?.parameters as Record<string, unknown> | undefined;
  if (batch.plan.kind !== "export" || !validId(job?.id) || job.ownerId !== batch.ownerId ||
    job.workId !== item.workId || job.requestKey !== item.requestKey || job.capability !== "export" ||
    !isJobStatus(job.status) || !validPoints(job.cost) || (item.jobId && job.id !== item.jobId) ||
    (parameters?.format !== undefined && parameters.format !== batch.plan.format) ||
    (parameters?.resolution !== undefined && parameters.resolution !== batch.plan.resolution) ||
    (parameters?.watermark !== undefined && parameters.watermark !== batch.plan.watermark) ||
    (parameters?.bleed !== undefined && parameters.bleed !== (batch.plan.format === "saddle")) ||
    (parameters?.includeAudio !== undefined && parameters.includeAudio !== (batch.plan.format === "capcut")) ||
    (parameters?.expectedRevision !== undefined && parameters.expectedRevision !== item.revision)) {
    throw new Error("任务信息与原导出请求不一致，请继续核对。");
  }
  item.jobId = job.id;
  item.jobStatus = job.status;
  item.actualCost = job.cost;
  item.state = job.status === "failed" || job.status === "canceled" ? "failed" : "done";
  item.message = job.status === "failed" ? job.error || "请到任务中心查看失败原因。" : "";
}

function confirmChange(batch: WorkBatch, item: BatchItem, work: Work) {
  if (work?.id !== item.workId || work.ownerId !== batch.ownerId || !Number.isFinite(Date.parse(work.updatedAt)) ||
    (batch.plan.kind === "move" && (work.seriesId || "") !== batch.plan.seriesId)) {
    throw new Error("作品或所属系列与本次操作不一致，请继续核对。");
  }
  item.title ||= work.title;
  item.state = "done";
}

export async function submitItem(batch: WorkBatch, item: BatchItem, signal: AbortSignal) {
  const { plan } = batch;
  const { workId, requestKey } = item;
  if (plan.kind === "export") {
    const job = await api.post<Job>("/api/v1/exports", {
      workId, requestKey, format: plan.format, resolution: plan.resolution,
      expectedRevision: item.revision, expectedCost: item.cost, watermark: plan.watermark,
      bleed: plan.format === "saddle", includeAudio: plan.format === "capcut",
    }, { signal });
    confirmJob(batch, item, job);
    return;
  }
  if (!item.updatedAt) throw new Error("缺少作品原版本。");
  const [command, fields] = workChange(workId, item.updatedAt, plan.kind === "move" ? plan.seriesId : undefined);
  const body = { ...fields, requestKey };
  if (command.method === "DELETE") {
    const result = await api.request<{ deleted: boolean }>(command.path, { method: command.method, body, signal });
    if (result?.deleted !== true) throw new Error("未收到移入回收站的确认，请核对原结果。");
    item.state = "done";
  } else {
    confirmChange(batch, item, await api.patch<Work>(command.path, body, { signal }));
  }
}

export async function inspectItem(batch: WorkBatch, item: BatchItem, signal: AbortSignal) {
  const init = { signal, cache: "no-store" } as const;
  if (batch.plan.kind === "export") {
    const result = await api.get<JobList>("/api/v1/jobs", {
      requestKey: item.requestKey, capability: "export", page: 1, pageSize: 10,
    }, init);
    if (!Array.isArray(result?.items) || result.items.length > 1 || result.total !== result.items.length) {
      throw new Error("原任务查询结果异常，请继续核对。");
    }
    if (result.items.length === 1) {
      confirmJob(batch, item, result.items[0]);
      return;
    }
    if (item.jobId) throw new Error("暂时无法读取原任务，请稍后核对。");
  } else {
    const receipt = await api.get<ContentReceipt | null>(
      `/api/v1/content-commands/${encodeURIComponent(item.requestKey)}`, undefined, init,
    );
    if (receipt !== null) {
      const operation = batch.plan.kind === "move" ? "patch_work" : "delete_work";
      if (receipt?.requestKey !== item.requestKey || receipt.operation !== operation ||
        receipt.workId !== item.workId || receipt.changed !== true || !Number.isFinite(Date.parse(receipt.updatedAt))) {
        throw new Error("回执与原操作不一致，请继续核对。");
      }
      if (receipt.work) confirmChange(batch, item, receipt.work);
      else item.state = "done";
      return;
    }
  }
  // 空查询只能开启显式原键重试，不能据此判定第一次写入失败。
  item.state = "missing";
  item.message = "暂未查到原结果，可继续核对或按原请求重试。";
}
