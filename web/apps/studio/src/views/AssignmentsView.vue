<script setup lang="ts">
import { computed, onMounted, reactive, ref } from "vue";
import { useRouter } from "vue-router";
import { formatApiError } from "@starpage/api-client";

import AppIcon from "../components/AppIcon.vue";
import AppModal from "../components/AppModal.vue";
import { api } from "../lib/api";
import { useSessionStore } from "../stores/session";
import { useToastStore } from "../stores/toast";
import type { StudentAssignmentView, Work, WorkList } from "../types";

const router = useRouter();
const session = useSessionStore();
const toast = useToastStore();
const items = ref<StudentAssignmentView[]>([]);
const works = ref<Work[]>([]);
const loading = ref(true);
const modalOpen = ref(false);
const selected = ref<StudentAssignmentView | null>(null);
const submitting = ref(false);
const form = reactive({ workId: "", content: "" });

const pendingCount = computed(() => items.value.filter((item) => !item.submission).length);
const reviewedCount = computed(() => items.value.filter((item) => item.submission?.status === "reviewed").length);
const isOrgStudent = computed(() => Boolean(session.user?.organizationId));

async function load() {
  loading.value = true;
  try {
    const [assignments, workData] = await Promise.all([
      api.get<StudentAssignmentView[]>("/api/v1/me/assignments"),
      api.get<WorkList>("/api/v1/works", { type: "book", status: "all", pageSize: 100 }),
    ]);
    items.value = assignments;
    works.value = workData.items;
  } catch (error) {
    toast.error(formatApiError(error));
  } finally {
    loading.value = false;
  }
}

function openSubmit(item: StudentAssignmentView) {
  selected.value = item;
  form.workId = item.submission?.workId || "";
  form.content = item.submission?.content || "";
  modalOpen.value = true;
}

async function submit() {
  if (!selected.value || submitting.value) return;
  if (!form.workId && !form.content.trim()) {
    toast.info("请填写提交说明或选择一本自己的作品");
    return;
  }
  submitting.value = true;
  try {
    const submission = await api.post(`/api/v1/me/assignments/${selected.value.assignment.id}/submissions`, {
      workId: form.workId,
      content: form.content.trim(),
    });
    const item = items.value.find((entry) => entry.assignment.id === selected.value?.assignment.id);
    if (item) item.submission = submission as StudentAssignmentView["submission"];
    selected.value = item || selected.value;
    modalOpen.value = false;
    toast.success("作业已提交，等待老师点评");
  } catch (error) {
    toast.error(formatApiError(error));
  } finally {
    submitting.value = false;
  }
}

function statusLabel(item: StudentAssignmentView) {
  if (item.submission?.status === "reviewed") return "已点评";
  if (item.submission) return "待点评";
  if (new Date(item.assignment.dueAt).getTime() < Date.now()) return "已逾期";
  return "待提交";
}

function statusClass(item: StudentAssignmentView) {
  if (item.submission?.status === "reviewed") return "reviewed";
  if (item.submission) return "submitted";
  if (new Date(item.assignment.dueAt).getTime() < Date.now()) return "overdue";
  return "pending";
}

function workTitle(workId?: string) {
  if (!workId) return "";
  return works.value.find((work) => work.id === workId)?.title || "已提交作品";
}

function date(value: string, includeTime = false) {
  if (!value) return "—";
  return new Intl.DateTimeFormat("zh-CN", {
    month: "short",
    day: "numeric",
    ...(includeTime ? { hour: "2-digit", minute: "2-digit" } : {}),
  }).format(new Date(value));
}

function openWork(workId?: string) {
  if (workId) void router.push(`/editor/${workId}`);
}

onMounted(load);
</script>

<template>
  <div class="assignments-view">
    <div class="page-heading">
      <div>
        <p class="eyebrow">CLASS ASSIGNMENTS</p>
        <h2>我的作业</h2>
        <p>提交课堂创作、查看老师点评，并继续修改自己的作品。</p>
      </div>
      <button class="secondary-button" :disabled="loading" @click="load">
        <AppIcon name="refresh" :size="16" /> 刷新
      </button>
    </div>

    <div v-if="isOrgStudent && !loading && items.length" class="assignment-summary">
      <div><span class="summary-dot pending" /><strong>{{ pendingCount }}</strong><small>待提交</small></div>
      <div><span class="summary-dot submitted" /><strong>{{ items.filter((item) => item.submission && item.submission.status !== "reviewed").length }}</strong><small>待点评</small></div>
      <div><span class="summary-dot reviewed" /><strong>{{ reviewedCount }}</strong><small>已点评</small></div>
      <p>老师点评后会通过通知提醒你；重新提交会更新同一条作业记录。</p>
    </div>

    <div v-if="loading" class="assignment-grid">
      <div v-for="index in 4" :key="index" class="assignment-card skeleton-card"><div class="skeleton" /></div>
    </div>
    <div v-else-if="!isOrgStudent" class="empty-state assignments-empty">
      <span class="empty-orb"><AppIcon name="shield" :size="23" /></span>
      <strong>作业区面向机构学生</strong>
      <p>当前账号未绑定学校或班级。若你已加入学校，请联系老师确认账号归属。</p>
      <button class="primary-button" @click="router.push('/works')">返回作品</button>
    </div>
    <div v-else-if="!items.length" class="empty-state assignments-empty">
      <span class="empty-orb"><AppIcon name="calendar" :size="23" /></span>
      <strong>暂时没有待完成作业</strong>
      <p>老师发布新作业后，会出现在这里。</p>
      <button class="primary-button" @click="router.push('/works')">继续创作</button>
    </div>
    <div v-else class="assignment-grid">
      <article v-for="item in items" :key="item.assignment.id" class="assignment-card">
        <div class="assignment-card-head">
          <span class="assignment-icon"><AppIcon name="calendar" :size="19" /></span>
          <span class="assignment-status" :class="statusClass(item)">{{ statusLabel(item) }}</span>
        </div>
        <div class="assignment-card-body">
          <p class="assignment-meta">截止 {{ date(item.assignment.dueAt) }}</p>
          <h3>{{ item.assignment.title }}</h3>
          <p class="assignment-description">{{ item.assignment.description }}</p>
        </div>

        <div v-if="item.submission" class="assignment-submission">
          <div class="assignment-submission-head">
            <span><AppIcon name="check" :size="13" /> {{ date(item.submission.submittedAt, true) }} 提交</span>
            <button v-if="item.submission.workId" class="ghost-button small" @click="openWork(item.submission.workId)">查看作品</button>
          </div>
          <p v-if="item.submission.workId" class="submitted-work"><AppIcon name="book" :size="13" /> {{ workTitle(item.submission.workId) }}</p>
          <p class="submitted-note">{{ item.submission.content || "已提交作品，未填写补充说明。" }}</p>
          <div v-if="item.submission.status === 'reviewed'" class="assignment-review">
            <div><strong>{{ item.submission.score ?? "—" }}<small>分</small></strong><span>{{ item.submission.reviewedBy }} 点评</span></div>
            <p>{{ item.submission.feedback }}</p>
          </div>
        </div>
        <div v-else class="assignment-no-submission">还没有提交内容，完成后记得回到这里交作业。</div>

        <div class="assignment-card-foot">
          <span>{{ item.submission ? (item.submission.status === "reviewed" ? "可重新提交并再次进入点评" : "已提交，等待点评") : "支持选择作品或文字说明" }}</span>
          <button class="primary-button small" @click="openSubmit(item)">
            <AppIcon name="upload" :size="14" /> {{ item.submission ? "重新提交" : "提交作业" }}
          </button>
        </div>
      </article>
    </div>

    <AppModal :open="modalOpen" :title="selected ? (selected.submission ? '重新提交作业' : '提交作业') : '提交作业'" :subtitle="selected?.assignment.title || 'ASSIGNMENT'" width="560px" @close="modalOpen = false">
      <div v-if="selected" class="assignment-form">
        <label class="field">
          <span>选择自己的绘本作品 <small>可选</small></span>
          <select v-model="form.workId">
            <option value="">不选择作品，仅提交说明</option>
            <option v-for="work in works" :key="work.id" :value="work.id">{{ work.title }} · {{ work.pageCount }} 页</option>
          </select>
        </label>
        <label class="field">
          <span>提交说明 <small>{{ form.content.length }}/2000</small></span>
          <textarea v-model="form.content" rows="6" maxlength="2000" placeholder="写下你的创作思路、完成过程或希望老师重点查看的内容。" />
        </label>
        <div class="assignment-form-note">
          <AppIcon name="shield" :size="15" />
          <p>只能选择自己名下、未删除的作品。重新提交会覆盖本作业之前的提交说明并重新进入点评队列。</p>
        </div>
      </div>
      <template #footer>
        <button class="secondary-button" @click="modalOpen = false">取消</button>
        <button class="primary-button" :disabled="submitting" @click="submit">{{ submitting ? "提交中…" : "确认提交" }}</button>
      </template>
    </AppModal>
  </div>
</template>

<style scoped>
.assignments-view { display: grid; gap: 20px; }
.assignment-summary { display: flex; align-items: center; gap: 24px; padding: 14px 18px; border: 1px solid var(--line); border-radius: 13px; background: var(--surface); }
.assignment-summary > div { display: grid; grid-template-columns: auto auto; align-items: center; gap: 0 7px; }
.assignment-summary strong { font-family: var(--display); font-size: 21px; font-weight: 600; }
.assignment-summary small { grid-column: 2; color: var(--muted); font-size: 7px; }
.assignment-summary p { margin: 0 0 0 auto; color: var(--muted); font-size: 8px; }
.summary-dot { width: 7px; height: 7px; border-radius: 50%; }
.summary-dot.pending { background: #b79a67; }
.summary-dot.submitted { background: #7e6bb2; }
.summary-dot.reviewed { background: #4f936d; }
.assignment-grid { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 14px; }
.assignment-card { display: flex; flex-direction: column; min-height: 285px; border: 1px solid var(--line); border-radius: 14px; background: var(--surface); transition: transform .17s ease, box-shadow .17s ease; }
.assignment-card:not(.skeleton-card):hover { transform: translateY(-2px); box-shadow: var(--shadow-md); }
.assignment-card.skeleton-card { min-height: 285px; padding: 15px; }
.assignment-card.skeleton-card .skeleton { height: 100%; border-radius: 9px; }
.assignment-card-head { display: flex; align-items: center; justify-content: space-between; padding: 15px 17px 0; }
.assignment-icon { width: 36px; height: 36px; display: grid; place-items: center; border-radius: 11px; color: var(--violet); background: var(--violet-soft); }
.assignment-status { padding: 4px 8px; border-radius: 999px; font-size: 7px; }
.assignment-status.pending { color: #8b6a33; background: #f8eedb; }
.assignment-status.submitted { color: #69569b; background: #efe9fa; }
.assignment-status.reviewed { color: #34734f; background: #e3f0e8; }
.assignment-status.overdue { color: #a24e54; background: #fbe8e9; }
.assignment-card-body { padding: 12px 17px 13px; }
.assignment-meta { margin: 0 0 6px; color: var(--muted); font-size: 7px; }
.assignment-card-body h3 { margin: 0 0 6px; font-family: var(--display); font-size: 18px; font-weight: 600; line-height: 1.35; }
.assignment-description { display: -webkit-box; overflow: hidden; margin: 0; color: var(--muted-strong); font-size: 8px; line-height: 1.65; -webkit-box-orient: vertical; -webkit-line-clamp: 3; }
.assignment-submission { flex: 1; display: grid; gap: 7px; margin: 0 17px 13px; padding: 11px 12px; border-radius: 9px; background: #faf8fc; }
.assignment-submission-head { display: flex; align-items: center; justify-content: space-between; color: var(--muted); font-size: 7px; }
.assignment-submission-head > span { display: flex; align-items: center; gap: 4px; }
.assignment-submission-head .ghost-button { padding: 0; font-size: 7px; }
.submitted-work { display: flex; align-items: center; gap: 5px; margin: 0; color: var(--violet); font-size: 8px; font-weight: 600; }
.submitted-note { display: -webkit-box; overflow: hidden; margin: 0; color: var(--muted-strong); font-size: 8px; line-height: 1.6; -webkit-box-orient: vertical; -webkit-line-clamp: 2; }
.assignment-review { display: grid; gap: 6px; margin-top: 2px; padding-top: 8px; border-top: 1px dashed var(--line); }
.assignment-review > div { display: flex; align-items: baseline; justify-content: space-between; gap: 8px; }
.assignment-review strong { color: var(--violet); font-family: var(--display); font-size: 22px; font-weight: 600; }
.assignment-review strong small { margin-left: 2px; font-family: inherit; font-size: 8px; }
.assignment-review span { color: var(--muted); font-size: 7px; }
.assignment-review p { margin: 0; color: var(--muted-strong); font-size: 8px; line-height: 1.6; }
.assignment-no-submission { flex: 1; display: grid; place-items: center; margin: 0 17px 13px; padding: 18px 12px; border: 1px dashed var(--line); border-radius: 9px; color: var(--muted); font-size: 8px; text-align: center; }
.assignment-card-foot { display: flex; align-items: center; justify-content: space-between; gap: 10px; padding: 11px 17px 14px; border-top: 1px solid var(--line); }
.assignment-card-foot > span { color: var(--muted); font-size: 7px; }
.assignment-card-foot .primary-button { flex: 0 0 auto; }
.assignments-empty { min-height: 330px; }
.assignment-form { display: grid; gap: 15px; }
.assignment-form .field select { min-height: 39px; }
.assignment-form .field textarea { min-height: 135px; }
.assignment-form-note { display: flex; align-items: flex-start; gap: 8px; padding: 10px 11px; border-radius: 9px; color: var(--muted); background: var(--violet-soft); }
.assignment-form-note p { margin: 0; font-size: 8px; line-height: 1.6; }
@media (max-width: 920px) {
  .assignment-grid { grid-template-columns: 1fr; }
  .assignment-summary { flex-wrap: wrap; gap: 15px 24px; }
  .assignment-summary p { width: 100%; margin: 0; }
}
@media (max-width: 560px) {
  .assignment-card-foot { align-items: flex-start; flex-direction: column; }
  .assignment-card-foot .primary-button { width: 100%; }
}
</style>
