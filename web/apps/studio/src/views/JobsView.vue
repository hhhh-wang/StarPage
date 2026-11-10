<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from "vue";
import { useRouter } from "vue-router";
import { formatApiError } from "@starpage/api-client";

import AppIcon from "../components/AppIcon.vue";
import AppModal from "../components/AppModal.vue";
import { api, downloadPrivateFile } from "../lib/api";
import { useSessionStore } from "../stores/session";
import { useToastStore } from "../stores/toast";
import type { Artifact, Job, JobList } from "../types";

const router = useRouter();
const session = useSessionStore();
const toast = useToastStore();
const jobs = ref<Job[]>([]);
const loading = ref(true);
const activeStatus = ref("all");
const activeCapability = ref("all");
const selectedJob = ref<Job | null>(null);
const detailOpen = ref(false);
let pollTimer: number | undefined;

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
  { value: "story", label: "故事生成" },
  { value: "storyboard", label: "智能分镜" },
  { value: "page_image", label: "场景生图" },
  { value: "character", label: "角色形象" },
  { value: "image", label: "文生图" },
  { value: "image_edit", label: "图像编辑" },
  { value: "video", label: "AI 视频" },
  { value: "tts", label: "旁白配音" },
  { value: "export", label: "作品导出" },
];
const filtered = computed(() =>
  jobs.value.filter((job) => {
    if (activeStatus.value !== "all" && job.status !== activeStatus.value) return false;
    if (activeCapability.value !== "all" && job.capability !== activeCapability.value) return false;
    return true;
  }),
);
const stats = computed(() => ({
  running: jobs.value.filter((job) => job.status === "running" || job.status === "queued").length,
  succeeded: jobs.value.filter((job) => job.status === "succeeded").length,
  failed: jobs.value.filter((job) => job.status === "failed").length,
  points: jobs.value.filter((job) => job.status === "succeeded").reduce((sum, job) => sum + job.cost, 0),
}));

async function load(silent = false) {
  if (!silent) loading.value = true;
  try {
    const response = await api.get<JobList>("/api/v1/jobs", { pageSize: 100 });
    jobs.value = response.items;
    if (selectedJob.value) {
      selectedJob.value = jobs.value.find((job) => job.id === selectedJob.value?.id) || selectedJob.value;
    }
  } catch (error) {
    if (!silent) toast.error(formatApiError(error));
  } finally {
    loading.value = false;
  }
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

function openDetail(job: Job) {
  selectedJob.value = job;
  detailOpen.value = true;
}

function artifactOf(job: Job): Artifact | null {
  const value = job.output?.artifact;
  if (!value || typeof value !== "object") return null;
  return value as Artifact;
}

async function downloadArtifact(job: Job) {
  const artifact = artifactOf(job);
  if (!artifact) return;
  try {
    await downloadPrivateFile(artifact.url, artifact.name);
  } catch (error) {
    toast.error(formatApiError(error));
  }
}

function imagesOf(job: Job): string[] {
  const value = job.output?.images;
  return Array.isArray(value) ? value.filter((item): item is string => typeof item === "string") : [];
}

function artifactExpiry(artifact: Artifact | null): string {
  if (!artifact?.expiresAt) return "有效期未知";
  const expiresAt = new Date(artifact.expiresAt).getTime();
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

function openWork(job: Job) {
  detailOpen.value = false;
  if (job.workId) void router.push(`/editor/${job.workId}`);
  else void router.push("/works");
}

async function cancelJob(job: Job) {
  try {
    await api.post(`/api/v1/jobs/${job.id}/cancel`);
    toast.success("任务已取消，预扣积分已退回");
    await load(true);
    await session.refreshProfile();
  } catch (error) {
    toast.error(formatApiError(error));
  }
}

async function retryJob(job: Job) {
  try {
    await api.post(`/api/v1/jobs/${job.id}/retry`);
    toast.success("已重新提交任务");
    await load(true);
    await session.refreshProfile();
  } catch (error) {
    toast.error(formatApiError(error));
  }
}

function formatDate(value: string) {
  return new Intl.DateTimeFormat("zh-CN", {
    month: "short",
    day: "numeric",
    hour: "2-digit",
    minute: "2-digit",
  }).format(new Date(value));
}

function duration(job: Job) {
  if (!job.startedAt || !job.completedAt) return "—";
  return `${Math.max(1, Math.round((new Date(job.completedAt).getTime() - new Date(job.startedAt).getTime()) / 1000))}s`;
}

onMounted(async () => {
  await session.refreshProfile();
  await load();
  pollTimer = window.setInterval(() => {
    if (jobs.value.some((job) => job.status === "running" || job.status === "queued")) void load(true);
  }, 2200);
});

onBeforeUnmount(() => {
  if (pollTimer) window.clearInterval(pollTimer);
});
</script>

<template>
  <div class="jobs-view">
    <div class="page-heading">
      <div><p class="eyebrow">GENERATION CENTER</p><h2>任务中心</h2><p>所有 AI 生成、配音与导出任务都在这里。刷新页面后仍可按任务 ID 恢复状态。</p></div>
      <div class="heading-actions"><button class="secondary-button" @click="load()"><AppIcon name="refresh" :size="15" /> 刷新</button><button class="primary-button" @click="router.push('/tools')"><AppIcon name="sparkles" :size="15" /> 新建生成</button></div>
    </div>

    <div class="job-stat-grid">
      <article><span class="job-stat-icon running"><AppIcon name="refresh" :size="20" /></span><div><strong>{{ stats.running }}</strong><small>正在执行</small></div><span class="stat-spark">LIVE</span></article>
      <article><span class="job-stat-icon success"><AppIcon name="check" :size="20" /></span><div><strong>{{ stats.succeeded }}</strong><small>成功完成</small></div></article>
      <article><span class="job-stat-icon failed"><AppIcon name="close" :size="20" /></span><div><strong>{{ stats.failed }}</strong><small>失败已退回</small></div></article>
      <article><span class="job-stat-icon points"><AppIcon name="credit" :size="20" /></span><div><strong>{{ stats.points }}</strong><small>已消耗积分</small></div></article>
    </div>

    <div class="jobs-filter">
      <div class="jobs-status-tabs"><button v-for="status in statuses" :key="status.value" :class="{ active: activeStatus === status.value }" @click="activeStatus = status.value">{{ status.label }}<span v-if="status.value !== 'all'">{{ jobs.filter((job) => job.status === status.value).length }}</span></button></div>
      <label class="select-field"><AppIcon name="filter" :size="15" /><select v-model="activeCapability"><option v-for="item in capabilities" :key="item.value" :value="item.value">{{ item.label }}</option></select></label>
    </div>

    <div v-if="loading" class="job-list">
      <div v-for="i in 5" :key="i" class="job-row skeleton-card"><div class="skeleton" /><div class="skeleton" /></div>
    </div>
    <div v-else-if="filtered.length" class="job-list">
      <article v-for="job in filtered" :key="job.id" class="job-row" @click="openDetail(job)">
        <span class="job-capability-icon" :class="`cap-${job.capability}`"><AppIcon :name="job.capability.includes('image') || job.capability === 'character' ? 'image' : job.capability === 'export' ? 'download' : job.capability === 'tts' ? 'mic' : job.capability === 'video' ? 'video' : 'sparkles'" :size="20" /></span>
        <div class="job-primary">
          <div class="job-title-line"><strong>{{ capabilityLabel(job.capability) }}</strong><span class="badge" :class="job.status">{{ statusLabel(job.status) }}</span></div>
          <p>{{ job.stage }} · {{ job.provider }} / {{ job.model }}<span v-if="job.attempts > 1" class="job-retry-chip">已尝试 {{ job.attempts }} 次</span></p>
          <div v-if="job.status === 'running' || job.status === 'queued'" class="job-inline-progress"><i :style="{ width: `${job.progress}%` }" /><span>{{ job.progress }}%</span></div>
        </div>
        <div class="job-metrics"><span><small>消耗</small><strong>{{ job.cost }}</strong></span><span><small>耗时</small><strong>{{ duration(job) }}</strong></span><span><small>创建</small><strong>{{ formatDate(job.createdAt) }}</strong></span></div>
        <div class="job-row-actions">
          <button v-if="job.status === 'running' || job.status === 'queued'" class="icon-button mini" title="取消" @click.stop="cancelJob(job)"><AppIcon name="close" :size="14" /></button>
          <button v-if="job.status === 'failed' || job.status === 'canceled'" class="icon-button mini" title="重试" @click.stop="retryJob(job)"><AppIcon name="refresh" :size="14" /></button>
          <button v-if="artifactOf(job)" class="icon-button mini" title="下载" @click.stop="downloadArtifact(job)"><AppIcon name="download" :size="14" /></button>
          <button class="icon-button mini" title="详情" @click.stop="openDetail(job)"><AppIcon name="chevron-right" :size="14" /></button>
        </div>
      </article>
    </div>
    <div v-else class="empty-state jobs-empty"><span class="empty-orb"><AppIcon name="clock" :size="23" /></span><strong>这里还没有任务</strong><p>从 AI 工具或绘本编辑器发起一次生成，任务记录和结果会出现在这里。</p><button class="primary-button" @click="router.push('/tools')">去创作</button></div>

    <AppModal :open="detailOpen" :title="selectedJob ? capabilityLabel(selectedJob.capability) : '任务详情'" subtitle="JOB DETAIL" width="700px" @close="detailOpen = false">
      <template v-if="selectedJob">
        <div class="job-detail-head">
          <span class="job-capability-icon" :class="`cap-${selectedJob.capability}`"><AppIcon name="sparkles" :size="22" /></span>
          <div><h3>{{ selectedJob.stage }}</h3><p>{{ selectedJob.id }}</p></div>
          <span class="badge" :class="selectedJob.status">{{ statusLabel(selectedJob.status) }}</span>
        </div>
        <div class="job-detail-grid">
          <div><span>能力</span><strong>{{ capabilityLabel(selectedJob.capability) }}</strong></div>
          <div><span>模型</span><strong>{{ selectedJob.model }}</strong></div>
          <div><span>积分</span><strong>{{ selectedJob.cost }} / {{ selectedJob.originalCost }}</strong></div>
          <div><span>尝试次数</span><strong>{{ selectedJob.attempts }}</strong></div>
          <div><span>队列</span><strong>{{ selectedJob.queueName }}</strong></div>
          <div><span>创建时间</span><strong>{{ formatDate(selectedJob.createdAt) }}</strong></div>
        </div>
        <div v-if="selectedJob.status === 'running' || selectedJob.status === 'queued'" class="job-detail-progress"><div><span>{{ selectedJob.progress }}%</span><small>{{ selectedJob.stage }}</small></div><div class="job-progress-track"><i :style="{ width: `${selectedJob.progress}%` }" /></div></div>
        <div v-if="selectedJob.error" class="job-error-box"><AppIcon name="close" :size="16" /><div><strong>任务失败</strong><p>{{ selectedJob.error }}</p></div></div>
        <div v-if="imagesOf(selectedJob).length" class="job-output-images"><img v-for="image in imagesOf(selectedJob)" :key="image" :src="image" alt="任务生成结果" /></div>
        <div v-if="outputText(selectedJob)" class="job-output-text"><span>生成结果</span><p>{{ outputText(selectedJob) }}</p></div>
        <div v-if="artifactOf(selectedJob)" class="export-result">
          <span class="export-result-icon"><AppIcon name="download" :size="18" /></span>
          <div><strong>{{ artifactOf(selectedJob)?.name }}</strong><small>{{ Math.round((artifactOf(selectedJob)?.size || 0) / 1024) }} KB · {{ artifactExpiry(artifactOf(selectedJob)) }}</small></div>
          <button class="secondary-button" @click="downloadArtifact(selectedJob)"><AppIcon name="download" :size="15" /> 下载</button>
        </div>
        <div class="job-input-summary"><span>输入摘要</span><pre>{{ JSON.stringify(selectedJob.input, null, 2) }}</pre></div>
      </template>
      <template #footer>
        <button v-if="selectedJob?.workId" class="secondary-button" @click="openWork(selectedJob)">打开作品</button>
        <button v-if="selectedJob?.status === 'failed' || selectedJob?.status === 'canceled'" class="primary-button" @click="selectedJob && retryJob(selectedJob)"><AppIcon name="refresh" :size="15" /> 重试任务</button>
        <button v-if="selectedJob?.capability === 'export' && selectedJob?.status === 'succeeded'" class="secondary-button" @click="retryJob(selectedJob)"><AppIcon name="refresh" :size="15" /> 重新生成导出</button>
        <button class="secondary-button" @click="detailOpen = false">关闭</button>
      </template>
    </AppModal>
  </div>
</template>
