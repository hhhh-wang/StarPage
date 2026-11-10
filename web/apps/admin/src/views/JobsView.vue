<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from "vue";
import { formatApiError } from "@starpage/api-client";

import AdminIcon from "../components/AdminIcon.vue";
import AdminModal from "../components/AdminModal.vue";
import { api } from "../lib/api";
import { useAdminSession } from "../stores/session";
import { useToast } from "../stores/toast";
import type { Job } from "../types";

const session = useAdminSession();
const toast = useToast();
const jobs = ref<Job[]>([]);
const loading = ref(true);
const status = ref("all");
const capability = ref("all");
const selected = ref<Job | null>(null);
const detailOpen = ref(false);
let timer: number | undefined;

const stats = computed(() => ({
  total: jobs.value.length,
  running: jobs.value.filter((job) => job.status === "running" || job.status === "queued").length,
  failed: jobs.value.filter((job) => job.status === "failed").length,
  dead: jobs.value.filter((job) => job.deadLetter).length,
  cost: jobs.value.filter((job) => job.status === "succeeded").reduce((sum, job) => sum + job.cost, 0),
}));
const capabilities = [
  { value: "all", label: "全部能力" },
  { value: "story", label: "故事" },
  { value: "storyboard", label: "分镜" },
  { value: "image", label: "文生图" },
  { value: "page_image", label: "场景生图" },
  { value: "character", label: "角色形象" },
  { value: "image_edit", label: "图像编辑" },
  { value: "video", label: "视频" },
  { value: "tts", label: "配音" },
  { value: "export", label: "导出" },
];

async function load(silent = false) {
  if (!silent) loading.value = true;
  try {
    jobs.value = await api.get<Job[]>("/api/admin/v1/jobs", { status: status.value, capability: capability.value });
    if (selected.value) selected.value = jobs.value.find((job) => job.id === selected.value?.id) || selected.value;
  } catch (error) {
    if (!silent) toast.error(formatApiError(error));
  } finally {
    loading.value = false;
  }
}

function openDetail(job: Job) {
  selected.value = job;
  detailOpen.value = true;
}

async function retry(job: Job) {
  if (!window.confirm("重试任务会重新预扣用户积分，确认继续？")) return;
  try {
    await api.post(`/api/admin/v1/jobs/${job.id}/retry`);
    toast.success("已重新提交任务");
    await load(true);
  } catch (error) {
    toast.error(formatApiError(error));
  }
}

async function cancel(job: Job) {
  try {
    await api.post(`/api/admin/v1/jobs/${job.id}/cancel`);
    toast.success("任务已取消并退回积分");
    await load(true);
  } catch (error) {
    toast.error(formatApiError(error));
  }
}

function date(value: string) {
  return new Intl.DateTimeFormat("zh-CN", { month: "short", day: "numeric", hour: "2-digit", minute: "2-digit" }).format(new Date(value));
}

function duration(job: Job) {
  if (!job.startedAt || !job.completedAt) return "—";
  return `${Math.max(1, Math.round((new Date(job.completedAt).getTime() - new Date(job.startedAt).getTime()) / 1000))}s`;
}

function statusLabel(value: string) {
  return { succeeded: "成功", failed: "失败", running: "执行中", queued: "排队", canceled: "已取消" }[value] || value;
}

onMounted(async () => {
  await load();
  timer = window.setInterval(() => {
    if (jobs.value.some((job) => job.status === "running" || job.status === "queued")) void load(true);
  }, 2500);
});
onBeforeUnmount(() => {
  if (timer) window.clearInterval(timer);
});
</script>

<template>
  <div class="admin-jobs-view">
    <div class="admin-page-head"><div><p class="admin-eyebrow">QUEUE OBSERVABILITY</p><h2>生成任务</h2><p>队列、耗时、失败原因、上游成本与管理员重试。所有失败任务都应自动释放预扣积分。</p></div><div class="admin-head-actions"><button class="admin-secondary" @click="load()"><AdminIcon name="refresh" :size="15" /> 刷新队列</button></div></div>
    <div class="ai-stat-grid"><article><span class="ai-stat-icon"><AdminIcon name="jobs" :size="20" /></span><div><strong>{{ stats.total }}</strong><small>任务总数</small></div></article><article><span class="ai-stat-icon"><AdminIcon name="refresh" :size="20" /></span><div><strong>{{ stats.running }}</strong><small>正在执行</small></div></article><article><span class="ai-stat-icon"><AdminIcon name="x" :size="20" /></span><div><strong>{{ stats.failed }}</strong><small>{{ stats.dead }} 条在死信队列</small></div></article><article><span class="ai-stat-icon"><AdminIcon name="billing" :size="20" /></span><div><strong>{{ stats.cost }}</strong><small>成功消耗积分</small></div></article></div>
    <div class="admin-filter-bar"><label class="admin-select"><AdminIcon name="filter" :size="15" /><select v-model="status" @change="load()"><option value="all">全部状态</option><option value="running">执行中</option><option value="queued">排队</option><option value="succeeded">成功</option><option value="failed">失败</option><option value="canceled">取消</option></select></label><label class="admin-select"><AdminIcon name="ai" :size="15" /><select v-model="capability" @change="load()"><option v-for="item in capabilities" :key="item.value" :value="item.value">{{ item.label }}</option></select></label><div class="admin-filter-spacer" /><span class="admin-security-note"><AdminIcon name="shield" :size="14" /> 后台不显示供应商密钥</span></div>
    <section class="admin-panel">
      <div v-if="loading" class="admin-table-loading"><div v-for="i in 6" :key="i" class="skeleton" /></div>
      <div v-else-if="jobs.length" class="admin-table-wrap"><table class="admin-table"><thead><tr><th>任务</th><th>能力 / 模型</th><th>状态</th><th>进度</th><th>耗时</th><th>积分</th><th>创建时间</th><th>操作</th></tr></thead><tbody><tr v-for="job in jobs" :key="job.id"><td><div class="table-stack"><code>{{ job.id.slice(0, 15) }}</code><small>{{ job.ownerId.slice(0, 14) }}</small></div></td><td><div class="table-stack"><strong>{{ job.capability }}</strong><small>{{ job.model }}</small></div></td><td><div class="table-stack"><span class="admin-status" :class="job.status">{{ statusLabel(job.status) }}</span><small v-if="job.deadLetter" class="dead-letter-chip">死信</small></div></td><td><div class="table-progress"><i :style="{ width: `${job.progress}%` }" /><span>{{ job.progress }}%</span></div></td><td>{{ duration(job) }}</td><td>{{ job.cost }}</td><td>{{ date(job.createdAt) }}</td><td><div class="table-actions"><button class="admin-icon-btn" title="详情" @click="openDetail(job)"><AdminIcon name="eye" :size="15" /></button><button v-if="job.status === 'failed' && session.can('jobs.read')" class="admin-icon-btn" title="重试" @click="retry(job)"><AdminIcon name="refresh" :size="15" /></button><button v-if="(job.status === 'running' || job.status === 'queued') && session.can('jobs.read')" class="admin-icon-btn" title="取消" @click="cancel(job)"><AdminIcon name="x" :size="15" /></button></div></td></tr></tbody></table></div>
      <div v-else class="admin-empty"><AdminIcon name="jobs" :size="26" /><strong>没有匹配的任务</strong><p>调整筛选条件或稍后刷新。</p></div>
    </section>

    <AdminModal :open="detailOpen" title="生成任务详情" subtitle="JOB TRACE" width="720px" @close="detailOpen = false">
      <template v-if="selected">
        <div class="job-admin-head"><span class="job-admin-icon"><AdminIcon name="ai" :size="22" /></span><div><h3>{{ selected.stage }}</h3><p>{{ selected.id }}</p></div><span class="admin-status" :class="selected.status">{{ statusLabel(selected.status) }}</span></div>
        <div class="detail-stat-grid"><div><span>能力</span><strong>{{ selected.capability }}</strong></div><div><span>模型</span><strong>{{ selected.model }}</strong></div><div><span>尝试次数</span><strong>{{ selected.attempts }}</strong></div><div><span>积分</span><strong>{{ selected.cost }} / {{ selected.originalCost }}</strong></div><div><span>队列</span><strong>{{ selected.queueName }}</strong></div><div><span>耗时</span><strong>{{ duration(selected) }}</strong></div></div>
        <div v-if="selected.deadLetter" class="admin-warning danger"><AdminIcon name="x" :size="15" /><span>任务已达到自动重试上限并进入死信队列。管理员可在确认供应商恢复后手动重试。</span></div>
        <div v-if="selected.error" class="admin-warning danger"><AdminIcon name="x" :size="15" /><span>{{ selected.error }}</span></div>
        <div class="detail-section"><h4>输入摘要</h4><pre class="admin-json">{{ JSON.stringify(selected.input, null, 2) }}</pre></div>
        <div v-if="selected.output" class="detail-section"><h4>输出摘要</h4><pre class="admin-json">{{ JSON.stringify(selected.output, null, 2) }}</pre></div>
      </template>
      <template #footer><button class="admin-secondary" @click="detailOpen = false">关闭</button><button v-if="selected?.status === 'failed'" class="admin-primary" @click="selected && retry(selected)"><AdminIcon name="refresh" :size="15" /> 重试</button></template>
    </AdminModal>
  </div>
</template>
