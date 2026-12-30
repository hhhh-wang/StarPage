<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from "vue";
import { useRoute, useRouter } from "vue-router";
import { ApiError, createRequestKey, formatApiError } from "@starpage/api-client";

import AppIcon from "../components/AppIcon.vue";
import AppModal from "../components/AppModal.vue";
import { api, downloadPrivateFile } from "../lib/api";
import { isJobStatus } from "../lib/jobs";
import { useSessionStore } from "../stores/session";
import { useToastStore } from "../stores/toast";
import type { Artifact, Job, JobEstimate, JobList, WorkDetail } from "../types";
import { exportFormats, validId, validPoints } from "./works/batch-commands";

const router = useRouter();
const route = useRoute();
const session = useSessionStore();
const toast = useToastStore();
const jobs = ref<Job[]>([]);
const loading = ref(true);
const refreshing = ref(false);
const loadError = ref("");
const detailError = ref("");
const detailLoading = ref(false);
const actionError = ref("");
const actionJobID = ref("");
const uncertainCancelID = ref("");
const uncertainRetry = ref<{ job: Job; requestId: string } | null>(null);
const uncertainJobID = computed(() => uncertainRetry.value?.job.id || uncertainCancelID.value);
const actionLocked = computed(() => Boolean(actionJobID.value || uncertainJobID.value));
const downloadingID = ref("");
const openingWork = ref(false);
const mediaError = ref(false);
const page = ref(1);
const pageSize = 20;
const total = ref(0);
const pageCount = computed(() => Math.max(1, Math.ceil(total.value / pageSize)));
const jobIDQuery = ref("");
const retryTarget = ref<Job | null>(null);
const retryRequestId = ref("");
const retryEstimate = ref<JobEstimate | null>(null);
const retryEstimateLoading = ref(false);
const retryEstimateError = ref("");
const lastUpdated = ref("");
const activeStatus = ref("all");
const activeCapability = ref("all");
const selectedJob = ref<Job | null>(null);
const detailOpen = ref(false);
let pollTimer: number | undefined;
let loadVersion = 0;
let detailVersion = 0;
let retryVersion = 0;
let disposed = false;

const statuses = [
  { value: "all", label: "全部" },
  { value: "running", label: "执行中" },
  { value: "queued", label: "排队中" },
  { value: "succeeded", label: "已完成" },
  { value: "failed", label: "失败" },
  { value: "canceled", label: "已取消" },
];
const capabilities = [
  { value: "all", label: "全部能力" },
  { value: "text", label: "文本生成" },
  { value: "story", label: "故事生成" },
  { value: "storyboard", label: "智能分镜" },
  { value: "page_image", label: "场景生图" },
  { value: "character", label: "角色形象" },
  { value: "image", label: "文生图" },
  { value: "image_edit", label: "图像编辑" },
  { value: "video", label: "AI 视频" },
  { value: "card", label: "卡牌生成" },
  { value: "tts", label: "旁白配音", filterLabel: "配音与语音克隆" },
  { value: "export", label: "作品导出" },
];
const hasFilters = computed(() => activeStatus.value !== "all" || activeCapability.value !== "all");
const stats = computed(() => {
  const completed = jobs.value.filter((job) => job.status === "succeeded");
  return [
    { label: "本页进行中", value: jobs.value.filter(isActive).length, tone: "running", icon: "clock" },
    { label: "本页已完成", value: completed.length, tone: "success", icon: "check" },
    { label: "本页失败任务", value: jobs.value.filter((job) => job.status === "failed").length, tone: "failed", icon: "close" },
    { label: "本页已结算积分", value: completed.reduce((sum, job) => sum + job.cost, 0), tone: "points", icon: "credit" },
  ];
});
const updateTime = new Intl.DateTimeFormat("zh-CN", { hour: "2-digit", minute: "2-digit", second: "2-digit" });
const createdTime = new Intl.DateTimeFormat("zh-CN", { month: "short", day: "numeric", hour: "2-digit", minute: "2-digit" });

async function load(silent = false) {
  if (disposed) return;
  const version = ++loadVersion;
  const checkAction = !silent && Boolean(uncertainJobID.value);
  if (pollTimer) window.clearTimeout(pollTimer);
  if (!silent) loading.value = true;
  refreshing.value = true;
  try {
    const response = await api.get<JobList>("/api/v1/jobs", {
      status: activeStatus.value,
      capability: activeCapability.value === "all" ? undefined : activeCapability.value,
      page: page.value,
      pageSize,
    });
    if (disposed || version !== loadVersion) return;
    const lastPage = Math.max(1, Math.ceil(response.total / pageSize));
    if (page.value > lastPage) { page.value = lastPage; await load(silent); return; }
    jobs.value = response.items;
    total.value = response.total;
    loadError.value = "";
    lastUpdated.value = updateTime.format(new Date());
  } catch (error) {
    if (disposed || version !== loadVersion) return;
    loadError.value = formatApiError(error);
  }

  if (checkAction) {
    await verifyAction(version);
  } else if (detailOpen.value && selectedJob.value && !detailLoading.value && (!silent || isActive(selectedJob.value))) {
    await loadDetail(selectedJob.value.id, true);
  }
  if (disposed || version !== loadVersion) return;
  loading.value = false;
  refreshing.value = false;
  schedulePoll();
}

// 取消核对原任务，重新生成按请求标识查找新任务。筛选和后台轮询不解除提交锁。
async function verifyAction(version: number) {
  const id = uncertainJobID.value;
  const retry = uncertainRetry.value;
  try {
    if (retry) {
      const response = await api.get<JobList>("/api/v1/jobs", { requestId: retry.requestId, pageSize }, { cache: "no-store" });
      if (disposed || version !== loadVersion) return;
      const result = response.items.find(job => matchesRetry(job, retry.job, retry.requestId));
      if (!result) {
        if (response.total === 0 && response.items.length === 0) {
          uncertainRetry.value = null;
          retryRequestId.value = retry.requestId;
          retryTarget.value = retry.job;
          actionError.value = "原请求暂无记录。请再次核对报价，确认后将沿用原请求。";
          await estimateRetry();
          return;
        }
        actionError.value = "未找到与原任务匹配的记录，请稍后再查询。";
        return;
      }
      rememberRetry(retry.job, "");
      showDetail(result);
    } else {
      const listed = loadError.value ? undefined : jobs.value.find((job) => job.id === id);
      const result = listed ?? await api.get<Job>(`/api/v1/jobs/${encodeURIComponent(id)}`);
      if (disposed || version !== loadVersion) return;
      updateJob(result);
      toast.info(`任务最新状态为${statusLabel(result.status)}`);
    }
    uncertainCancelID.value = "";
    uncertainRetry.value = null;
    actionError.value = "";
    await refreshAccount();
  } catch (error) {
    if (!disposed && version === loadVersion) actionError.value = formatApiError(error);
  }
}

function schedulePoll() {
  if (pollTimer) window.clearTimeout(pollTimer);
  if (disposed || document.visibilityState === "hidden") return;
  if (loadError.value || jobs.value.some(isActive) || (detailOpen.value && selectedJob.value && isActive(selectedJob.value))) {
    pollTimer = window.setTimeout(() => void load(true), loadError.value ? 6000 : 2500);
  }
}

function isActive(job: Job) { return job.status === "running" || job.status === "queued"; }

function onVisibilityChange() {
  if (document.visibilityState === "hidden") { if (pollTimer) window.clearTimeout(pollTimer); }
  else if (!refreshing.value) void load(true);
}

function clearFilters() { activeStatus.value = "all"; activeCapability.value = "all"; }

function loadPage() {
  jobs.value = [];
  lastUpdated.value = "";
  loadError.value = "";
  loading.value = true;
  return load(true);
}

async function changePage(next: number) {
  if (refreshing.value || next < 1 || next > pageCount.value) return;
  page.value = next;
  await loadPage();
}

function jobParameters(job: Job): Record<string, unknown> {
  const parameters = job.input?.parameters;
  return parameters && typeof parameters === "object" ? parameters as Record<string, unknown> : {};
}

function isVoiceClone(job: Job) {
  return jobParameters(job).tool === "voice-clone";
}

function jobLabel(job: Job) {
  if (isVoiceClone(job)) return "语音克隆";
  const label = capabilities.find((item) => item.value === job.capability)?.label || job.capability;
  const tool = jobParameters(job).tool;
  if (job.output?.mode === "local-preview" && typeof tool === "string" && ["doodle", "eraser", "inpaint", "outpaint"].includes(tool)) {
    return `${label} · 本地预览`;
  }
  return label;
}

function hasVoiceId(job: Job) {
  return typeof job.output?.voiceId === "string" && job.output.voiceId.trim() !== "";
}

function createdVoice(job: Job) {
  return job.status === "succeeded" && job.output?.mode === "voice-clone" && job.output.status === "ready" && hasVoiceId(job);
}

function voiceAction(job: Job) {
  if (!isVoiceClone(job)) return "";
  if (job.status === "failed" || job.status === "canceled") return "重新录制";
  return createdVoice(job) ? "管理个人音色" : "";
}

function retryable(job: Job) {
  if (isVoiceClone(job) || job.input?.systemKind === "publication_moderation") return false;
  return job.status === "failed" || job.status === "canceled" || (job.status === "succeeded" && job.capability === "export");
}

function capabilityIcon(value: string) {
  if (value.includes("image") || value === "character") return "image";
  if (value === "export") return "download";
  if (value === "tts") return "mic";
  if (value === "video") return "video";
  if (value === "card") return "cards";
  if (value === "story" || value === "storyboard") return "book";
  return "sparkles";
}

function progressOf(job: Job) {
  return Number.isFinite(job.progress) ? Math.max(0, Math.min(100, job.progress)) : 0;
}

function statusLabel(value: string) {
  return statuses.find((item) => item.value === value)?.label || value;
}

function statusIcon(value: string) {
  if (value === "succeeded") return "check";
  if (value === "failed") return "close";
  if (value === "canceled") return "pause";
  if (value === "running") return "refresh";
  return "clock";
}

function updateJob(job: Job) {
  const index = jobs.value.findIndex((item) => item.id === job.id);
  if (index >= 0) jobs.value[index] = job;
  if (selectedJob.value?.id !== job.id) return;
  detailVersion++;
  selectedJob.value = job;
  detailLoading.value = false;
  detailError.value = "";
}

function showDetail(job: Job | null) {
  detailVersion++;
  selectedJob.value = job;
  detailOpen.value = true;
  detailLoading.value = false;
  detailError.value = "";
  mediaError.value = false;
  if (!uncertainJobID.value) actionError.value = "";
}

function closeDetail() {
  detailOpen.value = false;
  if (route.query?.job) void router.replace({ query: { ...route.query, job: undefined } });
}

async function openDetail(job: Job) {
  showDetail(job);
  await loadDetail(job.id);
}

async function loadDetail(id: string, silent = false) {
  if (disposed) return;
  const version = ++detailVersion;
  if (!silent) {
    detailLoading.value = true;
    detailError.value = "";
    mediaError.value = false;
  }
  try {
    const job = await api.get<Job>(`/api/v1/jobs/${encodeURIComponent(id)}`);
    if (disposed || version !== detailVersion || !detailOpen.value) return;
    selectedJob.value = job;
    detailError.value = "";
  } catch (error) {
    if (!disposed && version === detailVersion) detailError.value = formatApiError(error);
  } finally {
    if (!disposed && version === detailVersion) {
      detailLoading.value = false;
      if (!refreshing.value) schedulePoll();
    }
  }
}

async function findJob() {
  const id = jobIDQuery.value.trim();
  if (!id || detailLoading.value) return;
  showDetail(null);
  await loadDetail(id);
}

function artifactOf(job: Job): Artifact | null {
  if (isVoiceClone(job)) return null;
  const value = job.output?.artifact;
  if (!value || typeof value !== "object" || typeof (value as Artifact).url !== "string" || typeof (value as Artifact).name !== "string") return null;
  return value as Artifact;
}

const selectedArtifact = computed(() => selectedJob.value && artifactOf(selectedJob.value));
const selectedOutput = computed(() => {
  const job = selectedJob.value;
  const output = job?.output;
  const audio = typeof output?.audioUrl === "string" ? output.audioUrl : "";
  if (job && isVoiceClone(job)) {
    // 旧版克隆工具产出的是合成旁白，只有历史输出可供播放。
    const legacyAudio = job.status === "succeeded" && !hasVoiceId(job) ? audio : "";
    return { text: "", images: [], audio: legacyAudio, video: "" };
  }
  const text = output?.text ?? output?.reply;
  const video = output?.videoUrl ?? output?.clipUrl;
  return {
    text: typeof text === "string" ? text : "",
    images: Array.isArray(output?.images) ? output.images.filter((image): image is string => typeof image === "string") : [],
    audio,
    video: typeof video === "string" ? video : "",
  };
});

async function downloadArtifact(job: Job) {
  const artifact = artifactOf(job);
  if (!artifact || downloadingID.value || artifactExpired(artifact)) return;
  downloadingID.value = job.id;
  if (!uncertainJobID.value) actionError.value = "";
  try {
    await downloadPrivateFile(artifact.url, artifact.name, artifact);
  } catch (error) {
    actionError.value = formatApiError(error);
  } finally { downloadingID.value = ""; }
}

function artifactExpired(artifact: Artifact | null) {
  return Boolean(artifact?.expiresAt && new Date(artifact.expiresAt).getTime() <= Date.now());
}

function isVideoExport(job: Job | null) {
  if (job?.capability !== "export") return false;
  const format = jobParameters(job).format || job.output?.format;
  return typeof format === "string" && format.trim().toLowerCase() === "mp4";
}

const retryingVideo = computed(() => isVideoExport(retryTarget.value));
const retryExportOptions = computed(() => {
  const job = retryTarget.value;
  if (job?.capability !== "export") return "";
  const params = jobParameters(job);
  const video = retryingVideo.value;
  const format = video ? "mp4" : String(params.format || "pdf").trim().toLowerCase();
  const name = exportFormats.find(option => option.value === format)?.label || format.toUpperCase();
  const resolution = String(params.resolution || "1080p").trim().toUpperCase();
  const watermark = (session.plan?.level ?? 0) < (video ? 1 : 2) || params.watermark === true;
  const options = [name, resolution, watermark ? "带水印" : "无水印"];
  if (video) {
    options.push(params.narrationAssetId ? "含旁白" : "无旁白", params.musicAssetId ? "含配乐" : "无配乐");
    if (typeof params.expectedUpdatedAt === "string" && Number.isFinite(Date.parse(params.expectedUpdatedAt))) {
      options.push("项目版本 " + new Date(params.expectedUpdatedAt).toLocaleString("zh-CN", { hour12: false }));
    }
  } else {
    if (format === "saddle" || params.bleed) options.push(params.bleed ? "含出血" : "无出血");
    if (format === "capcut" || params.includeAudio) options.push(params.includeAudio ? "含音轨" : "无音轨");
  }
  return options.join(" · ");
});

function pointsLabel(job: Job) {
  if (isVideoExport(job)) return "视频合成";
  if (job.status === "succeeded") return "已结算";
  if (isActive(job)) return "预扣";
  return "已释放";
}

function previewPrompt(job: Job) {
  const name = job.output?.voiceName;
  if (isVoiceClone(job) && createdVoice(job) && typeof name === "string" && name.trim()) return name;
  return typeof job.input?.prompt === "string" ? job.input.prompt : "";
}

async function refreshAccount() {
  if (disposed) return;
  try { await session.refreshProfile(); } catch {
    toast.info("任务状态已更新，积分余额暂未刷新，可稍后到积分页核对。");
  }
}

function artifactExpiry(artifact: Artifact | null): string {
  if (!artifact?.expiresAt) return "有效期未知";
  const expiresAt = new Date(artifact.expiresAt).getTime();
  if (!Number.isFinite(expiresAt)) return "有效期未知";
  const remainingMs = expiresAt - Date.now();
  if (remainingMs <= 0) return "已过期，可重新生成";
  const remainingHours = Math.floor(remainingMs / (60 * 60 * 1000));
  if (remainingHours >= 24) return `${Math.floor(remainingHours / 24)} 天内可下载`;
  if (remainingHours >= 1) return `${remainingHours} 小时内可下载`;
  return `${Math.max(1, Math.floor(remainingMs / (60 * 1000)))} 分钟内可下载`;
}

async function openWork(job: Job) {
  if (!job.workId || openingWork.value) return;
  openingWork.value = true;
  if (!uncertainJobID.value) actionError.value = "";
  try {
    const detail = await api.get<WorkDetail>(`/api/v1/works/${encodeURIComponent(job.workId)}`);
    await router.push(detail.work.type === "video" ? `/create/video/${detail.work.id}` : detail.work.type === "card" ? `/cards/${detail.work.id}` : detail.work.type === "book" ? `/editor/${detail.work.id}` : "/works");
    detailOpen.value = false;
  } catch (error) { actionError.value = formatApiError(error); }
  finally { openingWork.value = false; }
}

async function cancelJob(job: Job) {
  if (actionLocked.value || !isActive(job)) return;
  const message = isVideoExport(job)
    ? "取消这次视频合成？取消成功后可以重新提交。"
    : "取消这个生成任务？已完成的任务不会被取消，积分按服务端结果结算。";
  if (!window.confirm(message)) return;
  actionJobID.value = job.id;
  actionError.value = "";
  try {
    const result = await api.post<Job>(`/api/v1/jobs/${encodeURIComponent(job.id)}/cancel`);
    if (disposed) return;
    updateJob(result);
    const canceled = isVideoExport(job) ? "视频合成已取消，本次未计入导出次数" : "任务已取消，预扣积分已释放";
    toast.success(result.status === "canceled" ? canceled : "任务已结束，已更新最终状态");
    await load(true);
    await refreshAccount();
  } catch (error) {
    actionError.value = formatApiError(error);
    if (error instanceof ApiError && error.commitUnconfirmed) uncertainCancelID.value = job.id;
  } finally { actionJobID.value = ""; }
}

// 离开页面时请求也可能已经提交。只保留原请求标识，再次操作同一任务时先核对。
function retryStorageKey(job: Job) {
  return "starpage.jobs.retry." + job.ownerId + ":" + job.id;
}

function rememberRetry(job: Job, requestId: string) {
  try {
    if (requestId) sessionStorage.setItem(retryStorageKey(job), requestId);
    else sessionStorage.removeItem(retryStorageKey(job));
  } catch { /* 当前页面仍可通过原请求标识查询。 */ }
}

function matchesRetry(result: Job, job: Job, requestId: string) {
  return validId(result?.id) && result.id !== job.id && result.requestId === requestId && isJobStatus(result.status) &&
    result.ownerId === job.ownerId && result.capability === job.capability && result.workId === job.workId &&
    (result.retryOf === undefined || result.retryOf === job.id);
}

function markRetryUnconfirmed(job: Job, requestId: string) {
  uncertainRetry.value = { job, requestId };
  retryTarget.value = null;
  retryRequestId.value = "";
  actionError.value = "重新生成的结果尚未确认，请查询原请求，避免重复预扣。";
}

async function retryJob(job: Job) {
  if (actionLocked.value || retryTarget.value || !retryable(job)) return;
  let requestId = "";
  try { requestId = sessionStorage.getItem(retryStorageKey(job)) || ""; } catch { /* 会话存储不可用。 */ }
  if (validId(requestId)) {
    markRetryUnconfirmed(job, requestId);
    await load();
    return;
  }
  actionError.value = "";
  retryRequestId.value = "";
  retryTarget.value = job;
  await estimateRetry();
}

async function estimateRetry() {
  const job = retryTarget.value;
  if (!job || !retryable(job)) return;
  const version = ++retryVersion;
  retryEstimateLoading.value = true;
  retryEstimateError.value = "";
  retryEstimate.value = null;
  try {
    const parameters = jobParameters(job);
    const result = await api.post<JobEstimate>("/api/v1/jobs/estimate", {
      workId: job.workId, capability: job.capability, provider: job.provider, model: job.model,
      tool: parameters.tool, prompt: previewPrompt(job), parameters,
    });
    if (disposed || version !== retryVersion) return;
    if (!validPoints(result?.cost) || typeof result.canRun !== "boolean" || result.capability !== job.capability ||
      !validPoints(result.balance) || (result.canRun && (result.sufficient === false || result.balance < result.cost))) {
      throw new Error("积分报价不完整，请重新计算。");
    }
    const pageJob = (job.capability === "page_image" || job.capability === "tts") &&
      !!job.workId && typeof parameters.pageId === "string" && parameters.pageId.trim() !== "";
    const needsRevision = pageJob || (job.capability === "export" && !isVideoExport(job));
    if ((result.revision !== undefined || (result.canRun && needsRevision)) &&
      (!validPoints(result.revision) || result.revision === 0)) {
      throw new Error("未取得有效的文档版本，请重新计算。");
    }
    retryEstimate.value = result;
  } catch (error) {
    if (!disposed && version === retryVersion) retryEstimateError.value = formatApiError(error);
  } finally { if (!disposed && version === retryVersion) retryEstimateLoading.value = false; }
}

function closeRetry() {
  if (actionJobID.value) return;
  retryVersion++;
  retryTarget.value = null;
  retryRequestId.value = "";
  actionError.value = "";
}

async function confirmRetry() {
  const job = retryTarget.value;
  const estimate = retryEstimate.value;
  if (!job || !retryable(job) || actionLocked.value || retryEstimateLoading.value || !estimate?.canRun) return;
  const body: { expectedCost: number; expectedRevision?: number } = { expectedCost: estimate.cost };
  if (estimate.revision !== undefined) body.expectedRevision = estimate.revision;
  let requestId = "";
  actionJobID.value = job.id;
  actionError.value = "";
  try {
    requestId = retryRequestId.value || createRequestKey();
    rememberRetry(job, requestId);
    const result = await api.post<Job>(`/api/v1/jobs/${encodeURIComponent(job.id)}/retry`, body, {
      headers: { "X-Request-ID": requestId },
    });
    if (disposed) return;
    if (!matchesRetry(result, job, requestId)) {
      markRetryUnconfirmed(job, requestId);
      return;
    }
    rememberRetry(job, "");
    retryTarget.value = null;
    retryRequestId.value = "";
    showDetail(result);
    toast.success("已重新提交任务");
    page.value = 1;
    if (activeStatus.value !== "all") activeStatus.value = "all";
    else await load(true);
    await refreshAccount();
  } catch (error) {
    if (requestId && (!(error instanceof ApiError) || error.commitUnconfirmed)) {
      if (!disposed) markRetryUnconfirmed(job, requestId);
      return;
    }
    if (disposed) return;
    if (retryRequestId.value && error instanceof ApiError && error.status === 409) {
      markRetryUnconfirmed(job, requestId);
      await load();
      return;
    }
    rememberRetry(job, "");
    retryEstimate.value = null;
    if (error instanceof ApiError && [400, 402, 403, 409].includes(error.status)) {
      actionError.value = formatApiError(error);
      void estimateRetry();
    } else {
      retryEstimateError.value = formatApiError(error);
    }
  } finally { actionJobID.value = ""; }
}

function formatDate(value: string) {
  const date = new Date(value);
  return Number.isFinite(date.getTime()) ? createdTime.format(date) : "—";
}

function duration(job: Job) {
  if (!job.startedAt || !job.completedAt) return "—";
  const milliseconds = new Date(job.completedAt).getTime() - new Date(job.startedAt).getTime();
  return Number.isFinite(milliseconds) ? `${Math.max(1, Math.round(milliseconds / 1000))} 秒` : "—";
}

watch([activeStatus, activeCapability], () => {
  page.value = 1;
  total.value = 0;
  void loadPage();
});
watch(() => detailOpen.value && selectedJob.value?.id, (id) => {
  if (id && route.query?.job !== id) void router.replace({ query: { ...route.query, job: id } });
});
watch(detailOpen, (open) => {
  if (!open) {
    detailVersion++;
    detailLoading.value = false;
    if (!refreshing.value) schedulePoll();
  }
});
onMounted(() => {
  document.addEventListener("visibilitychange", onVisibilityChange);
  void load();
  if (typeof route.query?.job === "string") { jobIDQuery.value = route.query.job; void findJob(); }
});

onBeforeUnmount(() => {
  disposed = true; loadVersion++; detailVersion++; retryVersion++;
  if (pollTimer) window.clearTimeout(pollTimer);
  document.removeEventListener("visibilitychange", onVisibilityChange);
});
</script>

<template>
  <div class="jobs-view">
    <header class="page-heading">
      <div>
        <h2>任务中心</h2>
        <div class="jobs-result-heading">
          <span role="status">{{ loadError ? "刷新失败" : loading && !lastUpdated ? "正在加载…" : `共 ${total} 个任务` }}</span>
          <small v-if="lastUpdated">上次更新 {{ lastUpdated }}</small>
        </div>
      </div>
      <div class="heading-actions">
        <button class="secondary-button" :disabled="refreshing" @click="load()">
          <AppIcon name="refresh" :size="16" :class="{ spin: loading }" />
          {{ loading ? "刷新中…" : "刷新状态" }}
        </button>
        <RouterLink class="primary-button" to="/tools"><AppIcon name="plus" :size="17" />新建生成</RouterLink>
      </div>
    </header>

    <section class="jobs-history" aria-label="任务记录">
      <dl class="job-stat-grid">
        <div v-for="stat in stats" :key="stat.label">
          <dt>
            <span class="job-stat-icon" :class="stat.tone"><AppIcon :name="stat.icon" :size="17" /></span>
            {{ stat.label }}
          </dt>
          <dd>{{ lastUpdated ? stat.value : "—" }}</dd>
        </div>
      </dl>

      <div class="jobs-filter">
        <div class="jobs-status-tabs" role="group" aria-label="任务状态">
          <button
            v-for="status in statuses"
            :key="status.value"
            :aria-pressed="activeStatus === status.value"
            :class="{ active: activeStatus === status.value }"
            @click="activeStatus = status.value"
          >
            {{ status.label }}
          </button>
        </div>
        <label class="select-field">
          <AppIcon name="filter" :size="16" />
          <select v-model="activeCapability" aria-label="任务能力筛选">
            <option v-for="item in capabilities" :key="item.value" :value="item.value">{{ item.filterLabel || item.label }}</option>
          </select>
        </label>
        <form class="job-id-search" role="search" aria-label="查找任务" @submit.prevent="findJob">
          <input v-model="jobIDQuery" aria-label="按任务 ID 查找" placeholder="输入任务 ID" autocomplete="off" />
          <button class="secondary-button" :disabled="detailLoading || !jobIDQuery.trim()">查找</button>
        </form>
      </div>

      <div v-if="actionError && !detailOpen && !retryTarget" class="jobs-error-banner" role="alert">
        <div>
          <span>{{ actionError }}</span>
          <small v-if="uncertainJobID">待核对任务 {{ uncertainJobID }}</small>
        </div>
        <button v-if="uncertainJobID" class="secondary-button" :disabled="refreshing" @click="load()">查询最新状态</button>
        <button v-else class="icon-button" aria-label="关闭操作提示" @click="actionError = ''"><AppIcon name="close" :size="16" /></button>
      </div>
      <div v-if="loadError" class="jobs-error-banner" role="alert">
        <span>{{ loadError }}{{ jobs.length ? "，下方保留上次成功加载的数据。" : "" }}</span>
        <button class="secondary-button" :disabled="refreshing" @click="load()">重新加载</button>
      </div>

      <div v-if="loading && !lastUpdated" class="job-list" aria-busy="true" aria-label="正在加载任务">
        <div v-for="i in 4" :key="i" class="job-placeholder skeleton-card" aria-hidden="true">
          <div class="skeleton" /><div class="skeleton" /><div class="skeleton" />
        </div>
      </div>
      <div v-else-if="jobs.length" class="job-list">
        <div class="job-columns" aria-hidden="true">
          <span>任务与状态</span><span>执行进度</span><span>积分</span><span>创建时间</span><span>操作</span>
        </div>
        <article v-for="job in jobs" :key="job.id" class="job-row" :aria-label="`${jobLabel(job)} ${job.id}`">
          <div class="job-primary">
            <span class="job-capability-icon" :class="`cap-${job.capability}`">
              <AppIcon :name="capabilityIcon(job.capability)" :size="19" />
            </span>
            <div>
              <div class="job-title-line">
                <button class="job-title-button" aria-haspopup="dialog" @click="openDetail(job)">
                  {{ jobLabel(job) }}{{ isVideoExport(job) ? " · MP4" : "" }}
                </button>
                <span class="badge" :class="job.status">
                  <AppIcon :name="statusIcon(job.status)" :size="13" />{{ statusLabel(job.status) }}
                </span>
              </div>
              <small class="job-id">{{ job.id }}</small>
            </div>
          </div>
          <div class="job-stage">
            <div class="job-stage-copy">
              <span :class="{ 'job-failure': job.status === 'failed' }">{{ job.error || job.stage || statusLabel(job.status) }}</span>
              <small v-if="job.attempts > 1" class="job-retry-chip">已尝试 {{ job.attempts }} 次</small>
            </div>
            <div v-if="isActive(job)" class="job-inline-progress">
              <progress :value="progressOf(job)" max="100" aria-label="任务生成进度" />
              <span>{{ progressOf(job) }}%</span>
            </div>
          </div>
          <div class="job-metrics">
            <span><strong>{{ job.cost }} 积分</strong><small>{{ pointsLabel(job) }}</small></span>
            <span><time :datetime="job.createdAt">{{ formatDate(job.createdAt) }}</time><small>耗时 {{ duration(job) }}</small></span>
          </div>
          <div class="job-row-actions">
            <button v-if="isActive(job)" class="job-action" :disabled="actionLocked" @click="cancelJob(job)">
              {{ actionJobID === job.id ? "取消中…" : "取消" }}
            </button>
            <RouterLink v-else-if="voiceAction(job)" class="job-action job-retry" to="/tools/voice-clone">{{ voiceAction(job) }}</RouterLink>
            <button v-else-if="job.status !== 'succeeded' && retryable(job)" class="job-action job-retry" :disabled="actionLocked" @click="retryJob(job)">重试</button>
            <button
              v-if="artifactOf(job)"
              class="job-action"
              :disabled="Boolean(downloadingID) || artifactExpired(artifactOf(job))"
              @click="downloadArtifact(job)"
            >
              {{ artifactExpired(artifactOf(job)) ? "文件已过期" : downloadingID === job.id ? "下载中" : "下载" }}
            </button>
            <button class="job-action job-view-detail" aria-haspopup="dialog" @click="openDetail(job)">
              详情 <AppIcon name="chevron-right" :size="15" />
            </button>
          </div>
        </article>
      </div>
      <div v-else-if="!loadError" class="empty-state jobs-empty">
        <span class="empty-orb"><AppIcon :name="hasFilters ? 'filter' : 'clock'" :size="23" /></span>
        <strong>{{ hasFilters ? "没有符合条件的任务" : "这里还没有任务" }}</strong>
        <p>{{ hasFilters ? "切换状态或能力，查看其他生成记录。" : "从 AI 工具或星页编辑器发起生成后，可在这里查看进度和结果。" }}</p>
        <button v-if="hasFilters" class="secondary-button" @click="clearFilters">清除筛选</button>
        <RouterLink v-else class="primary-button" to="/tools">开始创作</RouterLink>
      </div>

      <nav v-if="total > pageSize" class="jobs-pagination" aria-label="任务分页">
        <span>第 {{ page }} / {{ pageCount }} 页 · 每页 {{ pageSize }} 项</span>
        <div>
          <button class="secondary-button" :disabled="refreshing || page === 1" @click="changePage(page - 1)">上一页</button>
          <button class="secondary-button" :disabled="refreshing || page >= pageCount" @click="changePage(page + 1)">下一页</button>
        </div>
      </nav>
    </section>

    <AppModal :open="detailOpen" :title="selectedJob ? jobLabel(selectedJob) : '任务详情'" width="740px" @close="closeDetail">
      <div class="job-detail">
        <div v-if="detailLoading" class="small-empty" role="status">正在读取任务…</div>
        <div v-if="detailError" class="jobs-error-banner" role="alert">
          <span>{{ detailError }}</span>
          <button class="secondary-button" @click="loadDetail(selectedJob?.id || jobIDQuery.trim())">重试</button>
        </div>
        <div v-if="actionError && !retryTarget" class="jobs-error-banner" role="alert">
          <div>
            <span>{{ actionError }}</span>
            <small v-if="uncertainJobID">待核对任务 {{ uncertainJobID }}</small>
          </div>
          <button v-if="uncertainJobID" class="secondary-button" :disabled="refreshing" @click="load()">查询状态</button>
        </div>
        <template v-if="selectedJob && !detailLoading">
          <div class="job-detail-head">
            <span class="job-capability-icon" :class="`cap-${selectedJob.capability}`">
              <AppIcon :name="capabilityIcon(selectedJob.capability)" :size="20" />
            </span>
            <div>
              <h3>{{ selectedJob.stage || jobLabel(selectedJob) }}</h3>
              <p class="job-id">{{ selectedJob.id }}</p>
            </div>
            <span class="badge" :class="selectedJob.status">
              <AppIcon :name="statusIcon(selectedJob.status)" :size="14" />{{ statusLabel(selectedJob.status) }}
            </span>
          </div>
          <div v-if="isActive(selectedJob)" class="job-detail-progress job-inline-progress">
            <progress :value="progressOf(selectedJob)" max="100" aria-label="任务生成进度" />
            <span>{{ progressOf(selectedJob) }}%</span>
          </div>
          <div v-if="selectedJob.error" class="job-error-box">
            <AppIcon :name="statusIcon(selectedJob.status)" :size="17" />
            <div>
              <strong>{{ selectedJob.status === "canceled" ? "任务已取消" : "任务提示" }}</strong>
              <p>{{ selectedJob.error }}</p>
            </div>
          </div>
          <dl class="job-detail-grid">
            <div>
              <dt>{{ pointsLabel(selectedJob) }}</dt>
              <dd>
                {{ selectedJob.cost }} 积分
                <s v-if="selectedJob.originalCost > selectedJob.cost">原价 {{ selectedJob.originalCost }} 积分</s>
              </dd>
            </div>
            <div><dt>尝试次数</dt><dd>{{ selectedJob.attempts }}</dd></div>
            <div><dt>耗时</dt><dd>{{ duration(selectedJob) }}</dd></div>
            <div><dt>模型</dt><dd>{{ selectedJob.model || "—" }}</dd></div>
            <div><dt>队列</dt><dd>{{ selectedJob.queueName || "—" }}</dd></div>
            <div><dt>创建时间</dt><dd>{{ formatDate(selectedJob.createdAt) }}</dd></div>
          </dl>
          <div v-if="selectedArtifact" class="export-result">
            <span class="export-result-icon"><AppIcon name="file" :size="18" /></span>
            <div>
              <strong>{{ selectedArtifact.name }}</strong>
              <small>
                <template v-if="Number.isFinite(selectedArtifact.size)">{{ Math.round(selectedArtifact.size / 1024) }} KB · </template>
                {{ artifactExpiry(selectedArtifact) }}
              </small>
            </div>
            <button class="secondary-button" :disabled="Boolean(downloadingID) || artifactExpired(selectedArtifact)" @click="downloadArtifact(selectedJob)">
              <AppIcon name="download" :size="15" />
              {{ artifactExpired(selectedArtifact) ? "已过期" : downloadingID ? "下载中…" : "下载" }}
            </button>
          </div>
          <p v-if="selectedJob.capability === 'export' && selectedJob.output?.sourceRevision" class="job-prompt">
            文件使用已保存的版本 {{ selectedJob.output.sourceRevision }}。当前草稿的后续编辑不会改写这个导出文件。
          </p>
          <p v-if="selectedJob.capability === 'export' && selectedJob.output?.format === 'mp4'" class="job-prompt">
            MP4 · {{ selectedJob.output.width }} × {{ selectedJob.output.height }} · {{ selectedJob.output.shotCount }} 个镜头
            · {{ selectedJob.output.narration ? "含旁白" : "无旁白" }} · {{ selectedJob.output.music ? "含配乐" : "无配乐" }}
          </p>
          <div v-if="mediaError" class="jobs-error-banner" role="alert">
            <span>部分生成结果暂时无法预览。</span>
            <button class="secondary-button" @click="loadDetail(selectedJob.id)">重新加载</button>
          </div>
          <div v-if="selectedOutput.images.length" class="job-output-images">
            <img v-for="(image, index) in selectedOutput.images" :key="image" v-media-src="image" :alt="`任务生成结果 ${index + 1}`" @error="mediaError = true" />
          </div>
          <video v-if="selectedOutput.video" v-media-src="selectedOutput.video" controls playsinline preload="metadata" aria-label="生成视频" @error="mediaError = true" />
          <audio v-if="selectedOutput.audio" v-media-src="selectedOutput.audio" controls preload="metadata" aria-label="合成旁白" @error="mediaError = true" />
          <div v-if="selectedOutput.text" class="job-output-text"><strong>生成结果</strong><p tabindex="0">{{ selectedOutput.text }}</p></div>
          <div v-if="previewPrompt(selectedJob)" class="job-prompt">
            <strong>{{ isVoiceClone(selectedJob) ? "音色名称" : "创作输入" }}</strong>
            <p tabindex="0">{{ previewPrompt(selectedJob) }}</p>
          </div>
          <p v-if="isVoiceClone(selectedJob) && ['failed', 'canceled'].includes(selectedJob.status)" class="job-prompt">
            再次创建个人音色需要本人重新授权并录制。
          </p>
          <details class="job-input-summary">
            <summary tabindex="0">查看任务技术详情</summary>
            <p>能力 {{ jobLabel(selectedJob) }} · 供应商 {{ selectedJob.provider || "—" }}</p>
            <pre v-if="!isVoiceClone(selectedJob)" tabindex="0">{{ JSON.stringify(selectedJob.input, null, 2) }}</pre>
          </details>
        </template>
      </div>
      <template #footer>
        <div class="job-modal-actions">
          <button v-if="selectedJob?.workId" class="secondary-button" :disabled="openingWork" @click="openWork(selectedJob)">
            {{ openingWork ? "打开中…" : "打开作品" }}
          </button>
          <button v-if="selectedJob && isActive(selectedJob)" class="secondary-button" :disabled="actionLocked || detailLoading" @click="cancelJob(selectedJob)">
            {{ actionJobID === selectedJob.id ? "取消中…" : "取消任务" }}
          </button>
          <RouterLink v-if="selectedJob && voiceAction(selectedJob)" class="primary-button" to="/tools/voice-clone">
            {{ voiceAction(selectedJob) }}
          </RouterLink>
          <button
            v-else-if="selectedJob && retryable(selectedJob)"
            :class="selectedJob.status === 'succeeded' ? 'secondary-button' : 'primary-button'"
            :disabled="actionLocked || detailLoading" @click="retryJob(selectedJob)"
          >
            <AppIcon name="refresh" :size="15" />{{ selectedJob.status === "succeeded" ? "重新生成导出" : "重试任务" }}
          </button>
          <button class="secondary-button" @click="closeDetail">关闭</button>
        </div>
      </template>
    </AppModal>

    <AppModal :open="Boolean(retryTarget)" title="确认重新生成" :closable="!actionJobID" width="520px" @close="closeRetry">
      <div class="retry-review">
        <div v-if="retryTarget">
          <strong>{{ jobLabel(retryTarget) }}</strong>
          <small class="job-id">{{ retryTarget.id }}</small>
        </div>
        <p v-if="retryExportOptions">{{ retryExportOptions }}</p>
        <p v-if="retryingVideo">将按原项目版本和音轨重新合成。免费账号合成成功后计 1 次，会员不限次数。</p>
        <p v-else-if="retryTarget?.capability === 'export'">
          <template v-if="retryTarget.output?.sourceRevision">原文件使用版本 {{ retryTarget.output.sourceRevision }}。</template>
          将按本次确认的文档版本和原导出设置生成新文件，并重新预扣积分。
        </p>
        <p v-else>将按原任务的输入创建一个新任务，并重新预扣积分。原任务记录会保留。</p>
        <p v-if="actionError" class="job-error-copy" role="alert">{{ actionError }}</p>
        <div v-if="retryEstimateLoading" class="small-empty" role="status">{{ retryingVideo ? "正在核对导出权益…" : "正在计算本次积分…" }}</div>
        <div v-else-if="retryEstimateError" class="jobs-error-banner" role="alert">
          <span>{{ retryEstimateError }}</span>
          <button class="secondary-button" @click="estimateRetry">重新计算</button>
        </div>
        <dl v-else-if="retryEstimate" aria-live="polite">
          <div><dt>{{ retryingVideo ? "合成费用" : "本次预扣" }}</dt><dd>{{ retryEstimate.cost }} 积分</dd></div>
          <div v-if="!retryingVideo"><dt>可用余额</dt><dd>{{ retryEstimate.balance }} 积分</dd></div>
          <div v-if="retryEstimate.revision"><dt>本次文档版本</dt><dd>版本 {{ retryEstimate.revision }}</dd></div>
        </dl>
        <div v-if="retryEstimate && !retryEstimate.canRun" class="jobs-error-banner" role="alert">
          <span>{{ retryEstimate.blockedReason || (retryingVideo ? "请回到视频项目核对导出权益和当前版本。" : "余额不足，暂时不能重新生成") }}</span>
          <button class="secondary-button" @click="estimateRetry">重新计算</button>
        </div>
      </div>
      <template #footer>
        <div class="job-modal-actions">
          <button class="secondary-button" :disabled="Boolean(actionJobID)" @click="closeRetry">返回</button>
          <button class="primary-button" :disabled="actionLocked || retryEstimateLoading || !retryEstimate?.canRun" @click="confirmRetry">
            {{ actionJobID ? "正在提交…" : "确认生成" }}
          </button>
        </div>
      </template>
    </AppModal>
  </div>
</template>

<style scoped src="./jobs/history.css"></style>
