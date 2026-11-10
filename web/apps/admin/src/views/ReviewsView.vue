<script setup lang="ts">
import { computed, onMounted, reactive, ref } from "vue";
import { formatApiError } from "@starpage/api-client";

import AdminIcon from "../components/AdminIcon.vue";
import AdminModal from "../components/AdminModal.vue";
import { api } from "../lib/api";
import { useAdminSession } from "../stores/session";
import { useToast } from "../stores/toast";
import type { ModerationItem, Report, ReviewItem } from "../types";

const session = useAdminSession();
const toast = useToast();
const activeTab = ref<"reviews" | "moderation" | "reports">("reviews");
const reviews = ref<ReviewItem[]>([]);
const moderation = ref<ModerationItem[]>([]);
const reports = ref<Report[]>([]);
const reviewStatus = ref("pending");
const moderationStatus = ref("pending");
const reportStatus = ref("pending");
const loading = ref(true);
const selectedReview = ref<ReviewItem | null>(null);
const selectedReport = ref<Report | null>(null);
const selectedModeration = ref<ModerationItem | null>(null);
const reviewModal = ref(false);
const rejectModal = ref(false);
const reportModal = ref(false);
const moderationApproveModal = ref(false);
const moderationRejectModal = ref(false);
const actionForm = reactive({ note: "", reason: "", resolution: "" });
const submitting = ref(false);
const selectedReportIDs = ref<string[]>([]);
const reportBatchModal = ref(false);
const reportBatchAction = ref<"processing" | "resolve" | "take_down" | "reject">("resolve");
const reportBatchResolution = ref("");
const reportBatchResult = ref<{ requested: number; succeeded: number; failed: number; errors: string[] } | null>(null);

const pendingReviews = computed(() => reviews.value.filter((item) => item.status === "pending").length);
const pendingModeration = computed(() => moderation.value.filter((item) => item.status === "pending").length);
const riskLabel = computed(() => ({ low: "低风险", medium: "中风险", high: "高风险" } as Record<string, string>));
const statuses = [
  { value: "pending", label: "待处理" },
  { value: "approved", label: "已通过" },
  { value: "rejected", label: "已驳回" },
  { value: "all", label: "全部" },
];
const reportStatuses = [
  { value: "pending", label: "待处理" },
  { value: "resolved", label: "已解决" },
  { value: "rejected", label: "已驳回" },
  { value: "all", label: "全部" },
];

async function loadReviews() {
  try {
    reviews.value = await api.get<ReviewItem[]>("/api/admin/v1/reviews", { status: reviewStatus.value });
  } catch (error) {
    toast.error(formatApiError(error));
  }
}

async function loadReports() {
  selectedReportIDs.value = [];
  try {
    reports.value = await api.get<Report[]>("/api/admin/v1/reports", { status: reportStatus.value });
  } catch (error) {
    toast.error(formatApiError(error));
  }
}

function toggleReport(report: Report) {
  if (report.status !== "pending") return;
  selectedReportIDs.value = selectedReportIDs.value.includes(report.id)
    ? selectedReportIDs.value.filter((id) => id !== report.id)
    : [...selectedReportIDs.value, report.id];
}

function toggleAllReports() {
  const selectable = reports.value.filter((report) => report.status === "pending").map((report) => report.id);
  selectedReportIDs.value = selectable.length > 0 && selectable.every((id) => selectedReportIDs.value.includes(id)) ? [] : selectable;
}

function openReportBatch(action: "processing" | "resolve" | "take_down" | "reject") {
  reportBatchAction.value = action;
  reportBatchResolution.value = "";
  reportBatchResult.value = null;
  reportBatchModal.value = true;
}

async function submitReportBatch() {
  if (!selectedReportIDs.value.length) {
    toast.error("请先选择举报");
    return;
  }
  if (reportBatchAction.value !== "reject" && !reportBatchResolution.value.trim()) {
    toast.error("请填写处理说明");
    return;
  }
  const labels = { processing: "受理", resolve: "标记已解决", take_down: "下架内容", reject: "驳回" };
  if (!window.confirm(`确认批量${labels[reportBatchAction.value]} ${selectedReportIDs.value.length} 条举报？`)) return;
  submitting.value = true;
  try {
    reportBatchResult.value = await api.post<typeof reportBatchResult.value>("/api/admin/v1/reports/batch", {
      reportIds: selectedReportIDs.value,
      action: reportBatchAction.value,
      resolution: reportBatchResolution.value.trim(),
    });
    toast.success(`批量处理完成：成功 ${reportBatchResult.value?.succeeded ?? 0} 条`);
    await Promise.all([loadReports(), loadReviews()]);
  } catch (error) {
    toast.error(formatApiError(error));
  } finally {
    submitting.value = false;
  }
}

async function loadModeration() {
  try {
    moderation.value = await api.get<ModerationItem[]>("/api/admin/v1/moderation", { status: moderationStatus.value });
  } catch (error) {
    toast.error(formatApiError(error));
  }
}

async function load() {
  loading.value = true;
  await Promise.all([loadReviews(), loadModeration(), loadReports()]);
  loading.value = false;
}

function openApprove(review: ReviewItem) {
  selectedReview.value = review;
  actionForm.note = "内容结构与安全性符合发布规范。";
  reviewModal.value = true;
}

function openReject(review: ReviewItem) {
  selectedReview.value = review;
  actionForm.reason = "";
  rejectModal.value = true;
}

async function approveReview() {
  if (!selectedReview.value || submitting.value) return;
  submitting.value = true;
  try {
    await api.post(`/api/admin/v1/reviews/${selectedReview.value.id}/approve`, { note: actionForm.note });
    toast.success("审核已通过，作品已发布");
    reviewModal.value = false;
    await Promise.all([loadReviews(), loadReports()]);
  } catch (error) {
    toast.error(formatApiError(error));
  } finally {
    submitting.value = false;
  }
}

async function rejectReview() {
  if (!selectedReview.value || !actionForm.reason.trim() || submitting.value) {
    toast.error("请填写驳回原因");
    return;
  }
  submitting.value = true;
  try {
    await api.post(`/api/admin/v1/reviews/${selectedReview.value.id}/reject`, { reason: actionForm.reason });
    toast.success("审核已驳回，作者会收到通知");
    rejectModal.value = false;
    await loadReviews();
  } catch (error) {
    toast.error(formatApiError(error));
  } finally {
    submitting.value = false;
  }
}

function openReport(report: Report) {
  selectedReport.value = report;
  actionForm.resolution = "";
  reportModal.value = true;
}

function openModerationApprove(item: ModerationItem) {
  selectedModeration.value = item;
  actionForm.note = "素材类型、尺寸与基础安全策略检查通过。";
  moderationApproveModal.value = true;
}

function openModerationReject(item: ModerationItem) {
  selectedModeration.value = item;
  actionForm.reason = "";
  moderationRejectModal.value = true;
}

async function approveModeration() {
  if (!selectedModeration.value || submitting.value) return;
  submitting.value = true;
  try {
    await api.post(`/api/admin/v1/moderation/${selectedModeration.value.id}/approve`, { note: actionForm.note });
    toast.success("素材审核通过，可用于公开作品");
    moderationApproveModal.value = false;
    await loadModeration();
  } catch (error) {
    toast.error(formatApiError(error));
  } finally {
    submitting.value = false;
  }
}

async function rejectModeration() {
  if (!selectedModeration.value || !actionForm.reason.trim() || submitting.value) {
    toast.error("请填写素材驳回原因");
    return;
  }
  submitting.value = true;
  try {
    await api.post(`/api/admin/v1/moderation/${selectedModeration.value.id}/reject`, { reason: actionForm.reason });
    toast.success("素材已驳回，作者会收到通知");
    moderationRejectModal.value = false;
    await loadModeration();
  } catch (error) {
    toast.error(formatApiError(error));
  } finally {
    submitting.value = false;
  }
}

async function resolveReport(action: "processing" | "resolve" | "take_down" | "reject") {
  if (!selectedReport.value || !actionForm.resolution.trim() || submitting.value) {
    toast.error("请填写处理说明");
    return;
  }
  submitting.value = true;
  try {
    await api.post(`/api/admin/v1/reports/${selectedReport.value.id}/resolve`, { action, resolution: actionForm.resolution });
    toast.success(action === "take_down" ? "内容已下架并归档举报" : action === "processing" ? "举报已受理" : "举报已处理");
    reportModal.value = false;
    await Promise.all([loadReports(), loadReviews()]);
  } catch (error) {
    toast.error(formatApiError(error));
  } finally {
    submitting.value = false;
  }
}

function date(value: string) {
  return new Intl.DateTimeFormat("zh-CN", { month: "short", day: "numeric", hour: "2-digit", minute: "2-digit" }).format(new Date(value));
}

function statusLabel(status: string) {
  return { pending: "待处理", approved: "已通过", rejected: "已驳回", resolved: "已解决", processing: "处理中" }[status] || status;
}

function kindLabel(kind: string) {
  return { image: "图片", audio: "音频", video: "视频", file: "文件" }[kind] || kind;
}

function fileSize(value: number) {
  if (value >= 1024 * 1024) return `${(value / 1024 / 1024).toFixed(1)} MB`;
  return `${Math.max(1, Math.round(value / 1024))} KB`;
}

onMounted(load);
</script>

<template>
  <div class="reviews-view">
    <div class="admin-page-head"><div><p class="admin-eyebrow">TRUST & SAFETY</p><h2>审核与举报</h2><p>公开作品、上传素材和社区举报都需要可追溯的人工复核。风险标记不等于处罚结论。</p></div><div class="admin-head-actions"><span class="review-pending-pill">{{ pendingReviews + pendingModeration }} 个待审核</span><button class="admin-secondary" @click="load"><AdminIcon name="refresh" :size="15" /> 刷新队列</button></div></div>
    <div class="review-tabs"><button :class="{ active: activeTab === 'reviews' }" @click="activeTab = 'reviews'"><AdminIcon name="shield" :size="16" /> 发布审核 <span>{{ pendingReviews }}</span></button><button :class="{ active: activeTab === 'moderation' }" @click="activeTab = 'moderation'"><AdminIcon name="image" :size="16" /> 素材审核 <span>{{ pendingModeration }}</span></button><button :class="{ active: activeTab === 'reports' }" @click="activeTab = 'reports'"><AdminIcon name="flag" :size="16" /> 举报管理 <span>{{ reports.filter((item) => item.status === 'pending').length }}</span></button></div>

    <template v-if="activeTab === 'reviews'">
      <div class="admin-inline-tabs"><button v-for="item in statuses" :key="item.value" :class="{ active: reviewStatus === item.value }" @click="reviewStatus = item.value; loadReviews()">{{ item.label }}</button></div>
      <div v-if="loading" class="admin-table-loading"><div v-for="i in 4" :key="i" class="skeleton" /></div>
      <div v-else-if="reviews.length" class="review-queue">
        <article v-for="review in reviews" :key="review.id" class="review-card">
          <div class="review-cover" :style="{ backgroundImage: `url(${review.coverUrl})` }"><span class="admin-status" :class="review.status">{{ statusLabel(review.status) }}</span></div>
          <div class="review-content"><div class="review-title-row"><div><h3>{{ review.title }}</h3><p>{{ review.authorName }} · 提交于 {{ date(review.submittedAt) }}</p></div><span class="risk-badge" :class="review.risk"><i /> {{ riskLabel[review.risk] || review.risk }}</span></div><div class="review-flags"><span><AdminIcon name="book" :size="13" /> 原创声明已提交</span><span><AdminIcon name="shield" :size="13" /> 自动审核通过</span><span><AdminIcon name="file" :size="13" /> 快照可追溯</span></div><p v-if="review.reason" class="review-reason">{{ review.reason }}</p><div v-if="review.status === 'pending' && session.can('reviews.write')" class="review-actions"><button class="admin-primary small" @click="openApprove(review)"><AdminIcon name="check" :size="14" /> 通过并发布</button><button class="admin-secondary small" @click="openReject(review)"><AdminIcon name="x" :size="14" /> 驳回</button></div></div>
        </article>
      </div>
      <div v-else class="admin-empty"><AdminIcon name="shield" :size="26" /><strong>当前没有待处理审核</strong><p>新的发布提交会自动进入这个队列。</p></div>
    </template>

    <template v-else-if="activeTab === 'moderation'">
      <div class="admin-inline-tabs"><button v-for="item in statuses" :key="item.value" :class="{ active: moderationStatus === item.value }" @click="moderationStatus = item.value; loadModeration()">{{ item.label }}</button></div>
      <div v-if="moderation.length" class="admin-panel">
        <div class="admin-table-wrap">
          <table class="admin-table">
            <thead><tr><th>素材</th><th>类型 / 大小</th><th>作者</th><th>风险</th><th>状态</th><th>提交时间</th><th></th></tr></thead>
            <tbody>
              <tr v-for="item in moderation" :key="item.id">
                <td><div class="moderation-asset"><span class="moderation-thumb" :class="item.kind" :style="item.kind === 'image' ? { backgroundImage: `url(${item.url})` } : undefined"><AdminIcon :name="item.kind === 'audio' ? 'audio' : item.kind === 'video' ? 'video' : item.kind === 'image' ? 'image' : 'file'" :size="18" /></span><div><strong>{{ item.name }}</strong><small>{{ item.mimeType }}</small></div></div></td>
                <td>{{ kindLabel(item.kind) }} · {{ fileSize(item.size) }}</td>
                <td>{{ item.ownerName }}</td>
                <td><span class="risk-badge" :class="item.risk"><i /> {{ riskLabel[item.risk] || item.risk }}</span></td>
                <td><span class="admin-status" :class="item.status">{{ statusLabel(item.status) }}</span></td>
                <td>{{ date(item.createdAt) }}</td>
                <td><div v-if="item.status === 'pending' && session.can('reviews.write')" class="moderation-actions"><button class="admin-text-btn" @click="openModerationApprove(item)">通过</button><button class="admin-text-btn danger" @click="openModerationReject(item)">驳回</button></div><span v-else-if="item.reviewerName" class="moderation-reviewer">{{ item.reviewerName }}</span></td>
              </tr>
            </tbody>
          </table>
        </div>
      </div>
      <div v-else class="admin-empty"><AdminIcon name="image" :size="26" /><strong>当前没有待审核素材</strong><p>用户上传的图片、音频、视频和文件会先进入这个队列。</p></div>
    </template>

    <template v-else>
      <div class="admin-inline-tabs"><button v-for="item in reportStatuses" :key="item.value" :class="{ active: reportStatus === item.value }" @click="reportStatus = item.value; loadReports()">{{ item.label }}</button></div>
      <div v-if="selectedReportIDs.length || reports.some((report) => report.status === 'pending')" class="report-batch-toolbar">
        <label class="admin-check"><input type="checkbox" :checked="selectedReportIDs.length > 0 && reports.filter((report) => report.status === 'pending').every((report) => selectedReportIDs.includes(report.id))" @change="toggleAllReports" /> 全选待处理</label>
        <span>{{ selectedReportIDs.length }} 条已选</span>
        <template v-if="session.can('reviews.write')">
          <button class="admin-secondary small" :disabled="!selectedReportIDs.length" @click="openReportBatch('processing')">批量受理</button>
          <button class="admin-secondary small" :disabled="!selectedReportIDs.length" @click="openReportBatch('resolve')">批量解决</button>
          <button class="admin-secondary small danger" :disabled="!selectedReportIDs.length" @click="openReportBatch('take_down')">批量下架</button>
          <button class="admin-secondary small" :disabled="!selectedReportIDs.length" @click="openReportBatch('reject')">批量驳回</button>
        </template>
      </div>
      <div v-if="reports.length" class="admin-panel"><div class="admin-table-wrap"><table class="admin-table"><thead><tr><th></th><th>举报内容</th><th>作品</th><th>原因</th><th>状态</th><th>提交时间</th><th></th></tr></thead><tbody><tr v-for="report in reports" :key="report.id"><td><input v-if="report.status === 'pending'" class="report-select" type="checkbox" :checked="selectedReportIDs.includes(report.id)" @change="toggleReport(report)" /></td><td>{{ report.detail || report.reason }}</td><td>{{ report.publicationTitle }}</td><td><span class="risk-badge medium"><i /> {{ report.reason }}</span></td><td><span class="admin-status" :class="report.status">{{ statusLabel(report.status) }}</span></td><td>{{ date(report.createdAt) }}</td><td><button v-if="report.status === 'pending' && session.can('reviews.write')" class="admin-text-btn" @click="openReport(report)">处理</button></td></tr></tbody></table></div></div>
      <div v-else class="admin-empty"><AdminIcon name="flag" :size="26" /><strong>当前没有举报</strong><p>社区内容举报会出现在这里。</p></div>
    </template>

    <AdminModal :open="reviewModal" title="审核通过" subtitle="APPROVE PUBLICATION" width="560px" @close="reviewModal = false">
      <div v-if="selectedReview" class="modal-review-summary"><div class="review-cover" :style="{ backgroundImage: `url(${selectedReview.coverUrl})` }" /><div><h3>{{ selectedReview.title }}</h3><p>{{ selectedReview.authorName }}</p></div></div>
      <label class="admin-field"><span>审核备注 <small>会展示在作品审核记录中</small></span><textarea v-model="actionForm.note" rows="4" /></label>
      <div class="admin-warning success"><AdminIcon name="check" :size="15" /><span>通过后将生成不可变公开快照并立即在广场展示。</span></div>
      <template #footer><button class="admin-secondary" @click="reviewModal = false">取消</button><button class="admin-primary" :disabled="submitting" @click="approveReview">{{ submitting ? "提交中…" : "确认通过" }}</button></template>
    </AdminModal>

    <AdminModal :open="rejectModal" title="驳回发布" subtitle="REJECT PUBLICATION" width="560px" @close="rejectModal = false">
      <label class="admin-field"><span>驳回原因 <small>作者会收到明确说明</small></span><textarea v-model="actionForm.reason" rows="5" placeholder="例如：第 4 页文字包含不适合儿童的表达，请修改后重新提交。" /></label>
      <template #footer><button class="admin-secondary" @click="rejectModal = false">取消</button><button class="admin-primary danger" :disabled="submitting" @click="rejectReview">{{ submitting ? "提交中…" : "确认驳回" }}</button></template>
    </AdminModal>

    <AdminModal :open="reportModal" title="处理举报" subtitle="RESOLVE REPORT" width="600px" @close="reportModal = false">
        <div v-if="selectedReport" class="report-detail-box"><div><span>作品</span><strong>{{ selectedReport.publicationTitle }}</strong></div><div><span>举报原因</span><strong>{{ selectedReport.reason }}</strong></div><p>{{ selectedReport.detail }}</p><div v-if="selectedReport.evidence?.length" class="report-evidence-gallery"><a v-for="url in selectedReport.evidence" :key="url" :href="url" target="_blank"><img :src="url" alt="举报证据" /></a></div></div>
      <label class="admin-field"><span>处理说明</span><textarea v-model="actionForm.resolution" rows="4" placeholder="说明核查结果和采取的动作。" /></label>
      <template #footer><button v-if="selectedReport?.status === 'pending'" class="admin-secondary" @click="selectedReport && resolveReport('processing')">开始核实</button><button class="admin-secondary" @click="selectedReport && resolveReport('reject')">驳回举报</button><button class="admin-secondary" @click="selectedReport && resolveReport('resolve')">标记已解决</button><button class="admin-primary danger" @click="selectedReport && resolveReport('take_down')">下架内容</button></template>
    </AdminModal>

    <AdminModal :open="reportBatchModal" title="批量处理举报" subtitle="BATCH REPORT REVIEW" width="580px" @close="reportBatchModal = false">
      <div class="admin-warning danger"><AdminIcon name="shield" :size="15" /><span>将处理 {{ selectedReportIDs.length }} 条举报：{{ { processing: '受理', resolve: '标记已解决', take_down: '下架内容', reject: '驳回' }[reportBatchAction] }}。下架会归档对应发布快照并通知作者。</span></div>
      <label class="admin-field"><span>处理说明</span><textarea v-model="reportBatchResolution" rows="4" placeholder="说明核查结论和采取的动作。" /></label>
      <div v-if="reportBatchResult" class="admin-warning" :class="{ success: !reportBatchResult.failed, danger: reportBatchResult.failed }">
        <AdminIcon name="shield" :size="15" />
        <span>已处理 {{ reportBatchResult.requested }} 条：成功 {{ reportBatchResult.succeeded }}，失败 {{ reportBatchResult.failed }}。<template v-if="reportBatchResult.errors.length"><br />{{ reportBatchResult.errors.slice(0, 5).join("；") }}</template></span>
      </div>
      <template #footer><button class="admin-secondary" @click="reportBatchModal = false">关闭</button><button class="admin-primary" :class="{ danger: reportBatchAction === 'take_down' || reportBatchAction === 'reject' }" :disabled="submitting || !selectedReportIDs.length" @click="submitReportBatch">{{ submitting ? "处理中…" : "确认批量处理" }}</button></template>
    </AdminModal>

    <AdminModal :open="moderationApproveModal" title="素材审核通过" subtitle="APPROVE ASSET" width="520px" @close="moderationApproveModal = false">
      <div v-if="selectedModeration" class="moderation-modal-summary"><span class="moderation-thumb large" :style="selectedModeration.kind === 'image' ? { backgroundImage: `url(${selectedModeration.url})` } : undefined"><AdminIcon :name="selectedModeration.kind === 'audio' ? 'audio' : selectedModeration.kind === 'video' ? 'video' : 'image'" :size="22" /></span><div><strong>{{ selectedModeration.name }}</strong><p>{{ selectedModeration.ownerName }} · {{ selectedModeration.mimeType }} · {{ fileSize(selectedModeration.size) }}</p></div></div>
      <label class="admin-field"><span>审核备注 <small>记录在素材审核日志中</small></span><textarea v-model="actionForm.note" rows="4" /></label>
      <div class="admin-warning success"><AdminIcon name="check" :size="15" /><span>通过后素材可被作品引用并进入公开发布流程；作品本身仍需单独审核。</span></div>
      <template #footer><button class="admin-secondary" @click="moderationApproveModal = false">取消</button><button class="admin-primary" :disabled="submitting" @click="approveModeration">{{ submitting ? "提交中…" : "确认通过" }}</button></template>
    </AdminModal>

    <AdminModal :open="moderationRejectModal" title="驳回素材" subtitle="REJECT ASSET" width="520px" @close="moderationRejectModal = false">
      <label class="admin-field"><span>驳回原因 <small>作者会收到明确说明</small></span><textarea v-model="actionForm.reason" rows="5" placeholder="例如：图片包含真实姓名和学校信息，请裁剪或替换后重新上传。" /></label>
      <template #footer><button class="admin-secondary" @click="moderationRejectModal = false">取消</button><button class="admin-primary danger" :disabled="submitting" @click="rejectModeration">{{ submitting ? "提交中…" : "确认驳回" }}</button></template>
    </AdminModal>
  </div>
</template>
