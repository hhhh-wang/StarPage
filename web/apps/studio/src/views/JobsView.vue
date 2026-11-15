<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from "vue";
import { useRoute, useRouter } from "vue-router";
import { ApiError, formatApiError } from "@starpage/api-client";

import AppIcon from "../components/AppIcon.vue";
import AppModal from "../components/AppModal.vue";
import { api, downloadPrivateFile } from "../lib/api";
import { useSessionStore } from "../stores/session";
import { useToastStore } from "../stores/toast";
import type { Artifact, Job, JobEstimate, JobList, WorkDetail } from "../types";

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
const uncertainJobID = ref("");
const downloadingID = ref("");
const openingWork = ref(false);
const page = ref(1);
const pageSize = 20;
const total = ref(0);
const pageCount = computed(() => Math.max(1, Math.ceil(total.value / pageSize)));
const jobIDQuery = ref("");
const retryTarget = ref<Job | null>(null);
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
  { value: "tts", label: "旁白配音" },
  { value: "export", label: "作品导出" },
];
const filtered = computed(() => jobs.value);
const hasFilters = computed(() => activeStatus.value !== "all" || activeCapability.value !== "all");
const stats = computed(() => ({
  running: jobs.value.filter((job) => job.status === "running" || job.status === "queued").length,
  succeeded: jobs.value.filter((job) => job.status === "succeeded").length,
  failed: jobs.value.filter((job) => job.status === "failed").length,
  points: jobs.value.filter((job) => job.status === "succeeded").reduce((sum, job) => sum + job.cost, 0),
}));

async function load(silent = false) {
  if (disposed) return;
  const version = ++loadVersion;
  if (pollTimer) window.clearTimeout(pollTimer);
  if (!silent) loading.value = true;
  refreshing.value = true;
  loadError.value = "";
  try {
    const response = await api.get<JobList>("/api/v1/jobs", { status: activeStatus.value, capability: activeCapability.value, page: page.value, pageSize });
    if (disposed || version !== loadVersion) return;
    const lastPage = Math.max(1, Math.ceil(response.total / pageSize));
    if (page.value > lastPage) { page.value = lastPage; await load(silent); return; }
    jobs.value = response.items;
    total.value = response.total;
    lastUpdated.value = new Intl.DateTimeFormat("zh-CN", { hour: "2-digit", minute: "2-digit", second: "2-digit" }).format(new Date());
    if (!silent) uncertainJobID.value = "";
    if (detailOpen.value && selectedJob.value && !detailLoading.value) await loadDetail(selectedJob.value.id, true);
  } catch (error) {
    if (!disposed && version === loadVersion) loadError.value = formatApiError(error);
  } finally {
    if (!disposed && version === loadVersion) {
      loading.value = false;
      refreshing.value = false;
      schedulePoll();
    }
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

async function changePage(next: number) {
  if (refreshing.value || next < 1 || next > pageCount.value) return;
  page.value = next;
  await load();
}

function capabilityLabel(value: string) {
  return capabilities.find((item) => item.value === value)?.label || value;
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

async function openDetail(job: Job) {
  selectedJob.value = job;
  detailOpen.value = true;
  actionError.value = "";
  await loadDetail(job.id);
}

async function loadDetail(id: string, silent = false) {
  if (disposed) return;
  const version = ++detailVersion;
  if (!silent) detailLoading.value = true;
  detailError.value = "";
  try {
    const job = await api.get<Job>(`/api/v1/jobs/${encodeURIComponent(id)}`);
    if (!disposed && version === detailVersion && detailOpen.value) selectedJob.value = job;
  } catch (error) {
    if (!disposed && version === detailVersion) detailError.value = formatApiError(error);
  } finally {
    if (!disposed && version === detailVersion) { detailLoading.value = false; if (!refreshing.value) schedulePoll(); }
  }
}

async function findJob() {
  const id = jobIDQuery.value.trim();
  if (!id || detailLoading.value) return;
  selectedJob.value = null;
  detailOpen.value = true;
  actionError.value = "";
  await loadDetail(id);
}

function artifactOf(job: Job): Artifact | null {
  const value = job.output?.artifact;
  if (!value || typeof value !== "object" || typeof (value as Artifact).url !== "string" || typeof (value as Artifact).name !== "string") return null;
  return value as Artifact;
}

async function downloadArtifact(job: Job) {
  const artifact = artifactOf(job);
  if (!artifact || downloadingID.value || artifactExpired(artifact)) return;
  downloadingID.value = job.id;
  actionError.value = "";
  try {
    await downloadPrivateFile(artifact.url, artifact.name);
  } catch (error) {
    actionError.value = formatApiError(error);
  } finally { downloadingID.value = ""; }
}

function artifactExpired(artifact: Artifact | null) {
  return Boolean(artifact?.expiresAt && new Date(artifact.expiresAt).getTime() <= Date.now());
}

function pointsLabel(job: Job) {
  if (job.status === "succeeded") return "已结算";
  if (isActive(job)) return "预扣";
  return "已释放";
}

function previewPrompt(job: Job) {
  return typeof job.input?.prompt === "string" ? job.input.prompt : "";
}

async function refreshAccount() {
  if (disposed) return;
  try { await session.refreshProfile(); } catch {
    toast.info("任务状态已更新，积分余额暂未刷新，可稍后到积分页核对。");
  }
}

function imagesOf(job: Job): string[] {
  const value = job.output?.images;
  return Array.isArray(value) ? value.filter((item): item is string => typeof item === "string") : [];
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

function outputText(job: Job): string {
  const value = job.output?.text ?? job.output?.reply;
  return typeof value === "string" ? value : "";
}

async function openWork(job: Job) {
  if (!job.workId || openingWork.value) return;
  openingWork.value = true;
  actionError.value = "";
  try {
    const detail = await api.get<WorkDetail>(`/api/v1/works/${encodeURIComponent(job.workId)}`);
    await router.push(detail.work.type === "video" ? `/create/video/${detail.work.id}` : detail.work.type === "card" ? `/cards/${detail.work.id}` : detail.work.type === "book" ? `/editor/${detail.work.id}` : "/works");
    detailOpen.value = false;
  } catch (error) { actionError.value = formatApiError(error); }
  finally { openingWork.value = false; }
}

async function cancelJob(job: Job) {
  if (actionJobID.value || uncertainJobID.value || !isActive(job)) return;
  if (!window.confirm("取消这个生成任务？已完成的任务不会被取消，积分按服务端结果结算。")) return;
  actionJobID.value = job.id;
  actionError.value = "";
  try {
    const result = await api.post<Job>(`/api/v1/jobs/${job.id}/cancel`);
    if (disposed) return;
    if (selectedJob.value?.id === result.id) selectedJob.value = result;
    toast.success(result.status === "canceled" ? "任务已取消，预扣积分已释放" : "任务已结束，已更新最终状态");
    await load(true);
    await refreshAccount();
  } catch (error) {
    actionError.value = formatApiError(error);
    if (error instanceof ApiError && error.commitUnconfirmed) uncertainJobID.value = job.id;
  } finally { actionJobID.value = ""; }
}

async function retryJob(job: Job) {
  if (actionJobID.value || uncertainJobID.value || isActive(job)) return;
  actionError.value = "";
  retryTarget.value = job;
  retryEstimate.value = null;
  await estimateRetry();
}

async function estimateRetry() {
  const job = retryTarget.value;
  if (!job) return;
  const version = ++retryVersion;
  retryEstimateLoading.value = true;
  retryEstimateError.value = "";
  retryEstimate.value = null;
  try {
    const parameters = job.input?.parameters && typeof job.input.parameters === "object" ? job.input.parameters as Record<string, unknown> : {};
    const result = await api.post<JobEstimate>("/api/v1/jobs/estimate", { workId: job.workId, capability: job.capability, provider: job.provider, model: job.model, tool: parameters.tool, prompt: previewPrompt(job), parameters });
    if (!disposed && version === retryVersion) retryEstimate.value = result;
  } catch (error) {
    if (!disposed && version === retryVersion) retryEstimateError.value = formatApiError(error);
  } finally { if (!disposed && version === retryVersion) retryEstimateLoading.value = false; }
}

function closeRetry() { if (!actionJobID.value) { retryVersion++; retryTarget.value = null; } }

async function confirmRetry() {
  const job = retryTarget.value;
  if (!job || actionJobID.value || uncertainJobID.value || retryEstimateLoading.value || !retryEstimate.value?.canRun) return;
  actionJobID.value = job.id;
  actionError.value = "";
  try {
    const result = await api.post<Job>(`/api/v1/jobs/${job.id}/retry`);
    if (disposed) return;
    retryTarget.value = null;
    selectedJob.value = result;
    detailOpen.value = true;
    toast.success("已重新提交任务");
    activeStatus.value = "all";
    page.value = 1;
    await load(true);
    await refreshAccount();
  } catch (error) {
    actionError.value = formatApiError(error);
    if (error instanceof ApiError && error.commitUnconfirmed) { uncertainJobID.value = job.id; retryTarget.value = null; }
  } finally { actionJobID.value = ""; }
}

function formatDate(value: string) {
  if (!Number.isFinite(new Date(value).getTime())) return "—";
  return new Intl.DateTimeFormat("zh-CN", {
    month: "short",
    day: "numeric",
    hour: "2-digit",
    minute: "2-digit",
  }).format(new Date(value));
}

function duration(job: Job) {
  if (!job.startedAt || !job.completedAt) return "—";
  const milliseconds = new Date(job.completedAt).getTime() - new Date(job.startedAt).getTime();
  return Number.isFinite(milliseconds) ? `${Math.max(1, Math.round(milliseconds / 1000))} 秒` : "—";
}

watch([activeStatus, activeCapability], () => { page.value = 1; void load(); });
watch(detailOpen, (open) => { if (!open) { detailVersion++; detailLoading.value = false; } });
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
    <div class="page-heading">
      <div><p class="eyebrow">生成与导出</p><h2>任务中心</h2><p>查看进度、下载结果，或处理未完成的生成任务。</p></div>
      <div class="heading-actions"><button class="secondary-button" :disabled="refreshing" @click="load()"><AppIcon name="refresh" :size="16" :class="{ spin: refreshing }" /> {{ refreshing ? "刷新中…" : "刷新状态" }}</button><RouterLink class="primary-button" to="/tools"><AppIcon name="sparkles" :size="16" /> 新建生成</RouterLink></div>
    </div>

    <div class="job-stat-grid">
      <article><span class="job-stat-icon running"><AppIcon name="refresh" :size="20" /></span><div><strong>{{ loading || loadError ? "—" : stats.running }}</strong><small>本页进行中</small></div></article>
      <article><span class="job-stat-icon success"><AppIcon name="check" :size="20" /></span><div><strong>{{ loading || loadError ? "—" : stats.succeeded }}</strong><small>本页已完成</small></div></article>
      <article><span class="job-stat-icon failed"><AppIcon name="close" :size="20" /></span><div><strong>{{ loading || loadError ? "—" : stats.failed }}</strong><small>本页失败任务</small></div></article>
      <article><span class="job-stat-icon points"><AppIcon name="credit" :size="20" /></span><div><strong>{{ loading || loadError ? "—" : stats.points }}</strong><small>本页已结算积分</small></div></article>
    </div>

    <div class="jobs-filter">
      <div class="jobs-status-tabs" role="group" aria-label="任务状态"><button v-for="status in statuses" :key="status.value" :aria-pressed="activeStatus === status.value" :class="{ active: activeStatus === status.value }" @click="activeStatus = status.value">{{ status.label }}</button></div>
      <label class="select-field"><AppIcon name="filter" :size="16" /><select v-model="activeCapability" aria-label="任务能力筛选"><option v-for="item in capabilities" :key="item.value" :value="item.value">{{ item.label }}</option></select></label>
    </div>

    <div class="jobs-result-heading"><span role="status">{{ loading ? "正在加载…" : loadError ? "刷新失败" : `共 ${total} 个任务` }}<small v-if="lastUpdated">上次更新 {{ lastUpdated }}</small></span><form class="job-id-search" @submit.prevent="findJob"><input v-model="jobIDQuery" aria-label="按任务 ID 查找" placeholder="输入任务 ID" /><button class="secondary-button" :disabled="detailLoading || !jobIDQuery.trim()">查找</button></form></div>
    <div v-if="actionError" class="jobs-error-banner" role="alert"><span>{{ actionError }}</span><button v-if="uncertainJobID" class="secondary-button" :disabled="refreshing" @click="load()">查询最新状态</button><button v-else class="icon-button" aria-label="关闭操作提示" @click="actionError = ''"><AppIcon name="close" :size="16" /></button></div>
    <div v-if="loadError" class="jobs-error-banner" role="alert"><span>{{ loadError }}{{ jobs.length ? "，下方保留上次成功加载的数据。" : "" }}</span><button class="secondary-button" :disabled="refreshing" @click="load()">重新加载</button></div>
    <div v-if="loading" class="job-list" aria-busy="true" aria-label="正在加载任务">
      <div v-for="i in 5" :key="i" class="job-row skeleton-card"><div class="skeleton" /><div class="skeleton" /></div>
    </div>
    <div v-else-if="filtered.length" class="job-list">
      <article v-for="job in filtered" :key="job.id" class="job-row">
        <span class="job-capability-icon" :class="`cap-${job.capability}`"><AppIcon :name="job.capability.includes('image') || job.capability === 'character' ? 'image' : job.capability === 'export' ? 'download' : job.capability === 'tts' ? 'mic' : job.capability === 'video' ? 'video' : 'sparkles'" :size="20" /></span>
        <div class="job-primary">
          <div class="job-title-line"><button class="job-title-button" @click="openDetail(job)">{{ capabilityLabel(job.capability) }}</button><span class="badge" :class="job.status">{{ statusLabel(job.status) }}</span></div>
          <p>{{ job.stage || statusLabel(job.status) }}<span v-if="job.attempts > 1" class="job-retry-chip">已尝试 {{ job.attempts }} 次</span></p><small class="job-id">{{ job.id }}</small>
          <div v-if="isActive(job)" class="job-inline-progress" role="progressbar" :aria-valuenow="job.progress" aria-valuemin="0" aria-valuemax="100" aria-label="任务生成进度"><i :style="{ width: `${job.progress}%` }" /><span>{{ job.progress }}%</span></div>
        </div>
        <div class="job-metrics"><span><small>{{ pointsLabel(job) }}</small><strong>{{ job.cost }} 积分</strong></span><span><small>耗时</small><strong>{{ duration(job) }}</strong></span><span><small>创建时间</small><strong>{{ formatDate(job.createdAt) }}</strong></span></div>
        <div class="job-row-actions">
          <button v-if="isActive(job)" class="job-action" :disabled="Boolean(actionJobID || uncertainJobID)" @click="cancelJob(job)">取消</button>
          <button v-if="job.status === 'failed' || job.status === 'canceled'" class="job-action" :disabled="Boolean(actionJobID || uncertainJobID)" @click="retryJob(job)">重试</button>
          <button v-if="artifactOf(job)" class="job-action" :disabled="Boolean(downloadingID) || artifactExpired(artifactOf(job))" @click="downloadArtifact(job)">{{ artifactExpired(artifactOf(job)) ? "文件已过期" : downloadingID === job.id ? "下载中" : "下载" }}</button>
          <button class="job-action" @click="openDetail(job)">详情 <AppIcon name="chevron-right" :size="15" /></button>
        </div>
      </article>
    </div>
    <div v-else-if="!loadError" class="empty-state jobs-empty"><span class="empty-orb"><AppIcon name="clock" :size="23" /></span><strong>{{ hasFilters ? "没有符合条件的任务" : "这里还没有任务" }}</strong><p>{{ hasFilters ? "切换状态或能力，查看其他生成记录。" : "从 AI 工具或星页编辑器发起生成后，可在这里查看进度和结果。" }}</p><button v-if="hasFilters" class="secondary-button" @click="clearFilters">清除筛选</button><RouterLink v-else class="primary-button" to="/tools">开始创作</RouterLink></div>
    <nav v-if="total > pageSize" class="jobs-pagination" aria-label="任务分页"><span>第 {{ page }} / {{ pageCount }} 页 · 每页 {{ pageSize }} 项</span><div><button class="secondary-button" :disabled="refreshing || page === 1" @click="changePage(page - 1)">上一页</button><button class="secondary-button" :disabled="refreshing || page >= pageCount" @click="changePage(page + 1)">下一页</button></div></nav>

    <AppModal :open="detailOpen" :title="selectedJob ? capabilityLabel(selectedJob.capability) : '任务详情'" width="760px" @close="detailOpen = false">
      <div v-if="detailLoading" class="small-empty" role="status">正在读取任务…</div>
      <div v-if="detailError" class="jobs-error-banner" role="alert"><span>{{ detailError }}</span><button class="secondary-button" @click="loadDetail(selectedJob?.id || jobIDQuery.trim())">重试</button></div>
      <div v-if="actionError" class="jobs-error-banner" role="alert"><span>{{ actionError }}</span><button v-if="uncertainJobID" class="secondary-button" :disabled="refreshing" @click="load()">查询状态</button></div>
      <template v-if="selectedJob && !detailLoading">
        <div class="job-detail-head">
          <span class="job-capability-icon" :class="`cap-${selectedJob.capability}`"><AppIcon name="sparkles" :size="22" /></span>
          <div><h3>{{ selectedJob.stage }}</h3><p>{{ selectedJob.id }}</p></div>
          <span class="badge" :class="selectedJob.status">{{ statusLabel(selectedJob.status) }}</span>
        </div>
        <div class="job-detail-grid">
          <div><span>能力</span><strong>{{ capabilityLabel(selectedJob.capability) }}</strong></div>
          <div><span>模型</span><strong>{{ selectedJob.model }}</strong></div>
          <div><span>{{ pointsLabel(selectedJob) }}</span><strong>{{ selectedJob.cost }} 积分</strong></div>
          <div><span>尝试次数</span><strong>{{ selectedJob.attempts }}</strong></div>
          <div><span>队列</span><strong>{{ selectedJob.queueName }}</strong></div>
          <div><span>创建时间</span><strong>{{ formatDate(selectedJob.createdAt) }}</strong></div>
        </div>
        <div v-if="selectedJob.status === 'running' || selectedJob.status === 'queued'" class="job-detail-progress"><div><span>{{ selectedJob.progress }}%</span><small>{{ selectedJob.stage }}</small></div><div class="job-progress-track"><i :style="{ width: `${selectedJob.progress}%` }" /></div></div>
        <div v-if="selectedJob.error" class="job-error-box"><AppIcon name="close" :size="16" /><div><strong>{{ selectedJob.status === 'canceled' ? '任务已取消' : '任务提示' }}</strong><p>{{ selectedJob.error }}</p></div></div>
        <div v-if="imagesOf(selectedJob).length" class="job-output-images"><img v-for="image in imagesOf(selectedJob)" :key="image" v-media-src="image" alt="任务生成结果" /></div>
        <div v-if="outputText(selectedJob)" class="job-output-text"><span>生成结果</span><p>{{ outputText(selectedJob) }}</p></div>
        <div v-if="artifactOf(selectedJob)" class="export-result">
          <span class="export-result-icon"><AppIcon name="download" :size="18" /></span>
          <div><strong>{{ artifactOf(selectedJob)?.name }}</strong><small>{{ Math.round((artifactOf(selectedJob)?.size || 0) / 1024) }} KB · {{ artifactExpiry(artifactOf(selectedJob)) }}</small></div>
          <button class="secondary-button" :disabled="Boolean(downloadingID) || artifactExpired(artifactOf(selectedJob))" @click="downloadArtifact(selectedJob)"><AppIcon name="download" :size="15" /> {{ artifactExpired(artifactOf(selectedJob)) ? "已过期" : downloadingID ? "下载中…" : "下载" }}</button>
        </div>
        <p v-if="selectedJob.capability === 'export' && selectedJob.output?.sourceRevision" class="job-prompt">文件使用已保存的版本 {{ selectedJob.output.sourceRevision }}。当前草稿的后续编辑不会改写这个导出文件。</p>
        <div v-if="previewPrompt(selectedJob)" class="job-prompt"><strong>创作输入</strong><p>{{ previewPrompt(selectedJob) }}</p></div>
        <details class="job-input-summary"><summary>查看任务技术详情</summary><pre>{{ JSON.stringify(selectedJob.input, null, 2) }}</pre></details>
      </template>
      <template #footer>
        <button v-if="selectedJob?.workId" class="secondary-button" :disabled="openingWork" @click="openWork(selectedJob)">{{ openingWork ? "打开中…" : "打开作品" }}</button>
        <button v-if="selectedJob?.status === 'failed' || selectedJob?.status === 'canceled'" class="primary-button" :disabled="Boolean(actionJobID || uncertainJobID)" @click="selectedJob && retryJob(selectedJob)"><AppIcon name="refresh" :size="15" /> 重试任务</button>
        <button v-if="selectedJob?.capability === 'export' && selectedJob?.status === 'succeeded'" class="secondary-button" :disabled="Boolean(actionJobID || uncertainJobID)" @click="retryJob(selectedJob)"><AppIcon name="refresh" :size="15" /> 重新生成导出</button>
        <button class="secondary-button" @click="detailOpen = false">关闭</button>
      </template>
    </AppModal>
    <AppModal :open="Boolean(retryTarget)" title="确认重新生成" :closable="!actionJobID" width="520px" @close="closeRetry">
      <div class="retry-review"><p>将按原任务的输入创建一个新任务，并重新预扣积分。原任务记录会保留。</p><div v-if="retryEstimateLoading" class="small-empty" role="status">正在计算本次积分…</div><div v-else-if="retryEstimateError" class="jobs-error-banner" role="alert"><span>{{ retryEstimateError }}</span><button class="secondary-button" @click="estimateRetry">重新计算</button></div><dl v-else-if="retryEstimate"><div><dt>本次预扣</dt><dd>{{ retryEstimate.cost }} 积分</dd></div><div><dt>可用余额</dt><dd>{{ retryEstimate.balance }} 积分</dd></div></dl><p v-if="retryEstimate && !retryEstimate.canRun" class="job-error-copy">{{ retryEstimate.blockedReason || '余额不足，暂时不能重新生成' }}</p><p v-if="actionError" class="job-error-copy" role="alert">{{ actionError }}</p></div>
      <template #footer><button class="secondary-button" :disabled="Boolean(actionJobID)" @click="closeRetry">返回</button><button class="primary-button" :disabled="Boolean(actionJobID || uncertainJobID) || retryEstimateLoading || !retryEstimate?.canRun" @click="confirmRetry">{{ actionJobID ? "正在提交…" : "确认生成" }}</button></template>
    </AppModal>
  </div>
</template>

<style scoped>
.jobs-view { gap: 24px; }
.page-heading { align-items: center; margin-bottom: 0; }
.page-heading h2 { font-size: 30px; font-weight: 700; letter-spacing: -.02em; }
.page-heading p:not(.eyebrow) { font-size: var(--text-sm); }
.job-stat-grid { grid-template-columns: repeat(4,minmax(0,1fr)); gap: 16px; }
.job-stat-grid article { padding: 20px; gap: 14px; border-radius: var(--radius-md); }
.job-stat-grid article strong { font-size: 28px; line-height: 1.3; font-weight: 700; }
.job-stat-grid article small { margin-top: 6px; color: var(--muted-strong); font-size: var(--text-xs); }
.job-stat-icon { width: 42px; height: 42px; flex-shrink: 0; }
.jobs-filter { flex-wrap: wrap; gap: 16px; padding: 16px; border: 1px solid var(--line); border-radius: var(--radius-md); background: var(--surface); }
.jobs-status-tabs { gap: 4px; flex-wrap: wrap; }
.jobs-status-tabs button { min-height: 40px; padding: 8px 14px; border-radius: 8px; font-size: var(--text-sm); }
.jobs-status-tabs button.active { color: var(--violet-strong); background: var(--violet-soft); }
.select-field { min-height: 42px; padding: 0 12px; gap: 8px; border-color: var(--line-strong); }
.select-field select { min-height: 40px; font-size: var(--text-sm); }
.jobs-result-heading { display: flex; justify-content: space-between; align-items: center; flex-wrap: wrap; gap: 14px; font-size: var(--text-sm); color: var(--muted-strong); }
.jobs-result-heading > span { display: flex; flex-wrap: wrap; align-items: baseline; gap: 12px; }
.jobs-result-heading small { color: var(--muted); font-size: var(--text-xs); }
.job-id-search { display: flex; gap: 8px; }
.job-id-search input { width: 260px; min-width: 0; padding: 10px 12px; border: 1px solid var(--line-strong); border-radius: 8px; background: var(--surface); font-size: var(--text-sm); }
.jobs-error-banner { display: flex; align-items: center; justify-content: space-between; gap: 16px; padding: 16px 20px; border: 1px solid #efcbd5; border-radius: var(--radius-sm); color: #8c314a; background: var(--rose-soft); font-size: var(--text-sm); line-height: 1.7; }
.jobs-error-banner > span { flex: 1; overflow-wrap: anywhere; }
.jobs-error-banner button { flex-shrink: 0; }
.job-list { display: grid; gap: 14px; }
.job-row { display: grid; grid-template-columns: 44px minmax(0,1fr) auto; align-items: start; gap: 16px; padding: 22px; border-radius: var(--radius-md); cursor: default; }
.job-capability-icon { width: 44px; height: 44px; }
.job-primary { min-width: 0; }
.job-title-line { flex-wrap: wrap; gap: 10px; }
.job-title-button { padding: 0; border: 0; color: var(--ink); background: transparent; font-size: var(--text-md); font-weight: 700; text-align: left; cursor: pointer; }
.job-title-button:hover { color: var(--violet-strong); }
.job-title-line .badge { font-size: var(--text-xs); }
.job-primary p { margin: 8px 0; color: var(--muted-strong); font-size: var(--text-sm); line-height: 1.6; }
.job-retry-chip { margin-left: 8px; font-size: var(--text-xs); }
.job-id { display: block; color: var(--muted); font-size: var(--text-xs); overflow-wrap: anywhere; }
.job-inline-progress { width: min(300px,90%); margin-top: 14px; height: 6px; }
.job-inline-progress span { top: -8px; font-size: var(--text-xs); }
.job-metrics { display: flex; gap: 24px; grid-column: 2; }
.job-metrics > span { min-width: 72px; gap: 6px; }
.job-metrics small { font-size: var(--text-xs); }
.job-metrics strong { font-size: var(--text-xs); font-weight: 500; white-space: nowrap; }
.job-row-actions { grid-column: 3; grid-row: 1 / span 2; display: flex; align-self: center; gap: 8px; }
.job-action { min-height: 38px; padding: 8px 12px; display: inline-flex; align-items: center; gap: 4px; border: 1px solid var(--line-strong); border-radius: 8px; color: var(--ink-soft); background: var(--surface); font-size: var(--text-xs); cursor: pointer; }
.job-action:hover { color: var(--violet-strong); border-color: var(--violet); background: var(--violet-mist); }
button:disabled { opacity: .5; cursor: not-allowed; }
.jobs-empty { min-height: 300px; background: var(--surface); }
.jobs-empty strong { font-size: 20px; }
.jobs-empty p { font-size: var(--text-sm); }
.jobs-pagination { display: flex; align-items: center; justify-content: space-between; flex-wrap: wrap; gap: 16px; color: var(--muted); font-size: var(--text-sm); }
.jobs-pagination > div { display: flex; gap: 10px; }
.job-detail-head { align-items: flex-start; gap: 14px; margin-bottom: 24px; }
.job-detail-head h3 { margin: 0 0 6px; font-size: 20px; }
.job-detail-head p { color: var(--muted); font-size: var(--text-xs); overflow-wrap: anywhere; }
.job-detail-head .badge { font-size: var(--text-xs); }
.job-detail-grid { grid-template-columns: repeat(3,minmax(0,1fr)); gap: 16px; }
.job-detail-grid > div { padding: 16px; gap: 8px; }
.job-detail-grid span { font-size: var(--text-xs); }
.job-detail-grid strong { font-size: var(--text-sm); font-weight: 500; overflow-wrap: anywhere; }
.job-detail-progress { margin: 24px 0; }
.job-detail-progress span, .job-detail-progress small { font-size: var(--text-sm); }
.job-error-box { gap: 12px; padding: 18px; }
.job-error-box strong { font-size: var(--text-sm); }
.job-error-box p { margin-top: 6px; font-size: var(--text-sm); line-height: 1.8; }
.job-output-text { margin-top: 20px; }
.job-output-text > span { font-size: var(--text-sm); }
.job-output-text p { max-height: 360px; padding: 18px; font-size: var(--text-sm); line-height: 1.9; }
.job-prompt { margin-top: 24px; }
.job-prompt strong { font-size: var(--text-sm); }
.job-prompt p { padding: 16px; background: var(--surface-soft); border-radius: 8px; color: var(--muted-strong); font-size: var(--text-sm); line-height: 1.8; white-space: pre-wrap; }
.job-input-summary { margin-top: 24px; }
.job-input-summary summary { min-height: 36px; color: var(--muted); font-size: var(--text-xs); cursor: pointer; }
.job-input-summary pre { max-height: 240px; padding: 16px; font-size: var(--text-xs); line-height: 1.7; }
.export-result { padding: 18px; gap: 12px; flex-wrap: wrap; }
.export-result strong { font-size: var(--text-sm); }
.export-result small { font-size: var(--text-xs); line-height: 1.7; }
.retry-review p { font-size: var(--text-sm); line-height: 1.8; }
.retry-review dl { display: grid; grid-template-columns: 1fr 1fr; gap: 20px; padding: 20px; border-radius: 12px; background: var(--surface-soft); }
.retry-review dt { color: var(--muted); font-size: var(--text-xs); }
.retry-review dd { margin: 10px 0 0; font-size: 22px; font-weight: 700; }
.job-error-copy { padding: 14px; background: var(--rose-soft); color: #8c314a; border-radius: 8px; }
.small-empty { font-size: var(--text-sm); }
@media (max-width: 1200px) {
  .job-stat-grid { grid-template-columns: repeat(2,minmax(0,1fr)); }
  .job-row { grid-template-columns: 44px minmax(0,1fr); }
  .job-row-actions { grid-row: auto; grid-column: 2; flex-wrap: wrap; }
}
@media (max-width: 600px) {
  .page-heading { align-items: flex-start; }
  .job-stat-grid { gap: 10px; }
  .job-stat-grid article { gap: 8px; padding: 14px; }
  .job-stat-icon { display: none; }
  .job-stat-grid article strong { font-size: 24px; }
  .jobs-filter { padding: 12px; }
  .jobs-status-tabs { gap: 2px; }
  .jobs-status-tabs button { font-size: 13px; padding-inline: 10px; }
  .job-id-search { width: 100%; }
  .job-id-search input { flex: 1; }
  .job-row { padding: 18px 14px; gap: 12px; }
  .job-metrics { grid-column: 1/-1; gap: 12px; justify-content: space-between; }
  .job-metrics > span { min-width: 0; }
  .job-row-actions { grid-column: 1/-1; }
  .job-detail-grid { grid-template-columns: repeat(2,minmax(0,1fr)); }
  .jobs-error-banner { flex-wrap: wrap; padding: 16px; }
  .jobs-error-banner > span { flex-basis: 100%; }
  .job-detail-head { flex-wrap: wrap; }
  .retry-review dl { gap: 12px; padding: 16px; }
}
</style>
