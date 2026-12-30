<script setup lang="ts">
import { computed, onBeforeUnmount, reactive, ref, watch } from "vue";
import { onBeforeRouteLeave, useRoute, useRouter } from "vue-router";
import { ApiError, formatApiError } from "@starpage/api-client";
import AppIcon from "../components/AppIcon.vue";
import AppModal from "../components/AppModal.vue";
import { api } from "../lib/api";
import { useSessionStore } from "../stores/session";
import { useToastStore } from "../stores/toast";
import { assignmentLabel, assignmentStatus, educationDate, learningWorkPath, learningWorkType } from "./education/learning";
import type { AssignmentSubmission, StudentAssignmentView, Work, WorkDetail, WorkList } from "../types";

type Draft = { workId: string; content: string; expectedSubmittedAt: string; needsCheck: boolean };
const router = useRouter();
const route = useRoute();
const session = useSessionStore();
const toast = useToastStore();
const isStudent = computed(() => !!session.user?.organizationId && session.user.role === "student");
const items = ref<StudentAssignmentView[]>([]);
const loading = ref(false);
const loaded = ref(false);
const loadError = ref("");
const query = ref("");
const status = ref("all");
const page = ref(1);
const modalOpen = ref(false);
const selectedID = ref("");
const selected = computed(() => items.value.find(item => item.assignment.id === selectedID.value) ?? null);
const submitting = ref(false);
const inspecting = ref(false);
const form = reactive({ workId: "", content: "" });
const expectedSubmittedAt = ref("");
const formError = ref("");
const formNotice = ref<HTMLElement | null>(null);
const actionError = ref("");
const needsCheck = ref(false);
const checked = ref(false);
const acknowledgeResubmit = ref(false);
const drafts = reactive(new Map<string, Draft>());
const works = ref<Work[]>([]);
const workQuery = ref("");
const workSearch = ref("");
const workType = ref("all");
const workPage = ref(1);
const workTotal = ref(0);
const workLoading = ref(false);
const workError = ref("");
const knownWorks = reactive(new Map<string, Work>());
const openingWork = ref("");
const now = ref(Date.now());
const filtered = computed(() => {
  const keyword = query.value.trim().toLowerCase();
  return items.value.filter(item => {
    const fields = [item.assignment.title, item.assignment.description, item.className, item.courseTitle];
    return (!keyword || fields.join(" ").toLowerCase().includes(keyword))
      && (status.value === "all" || assignmentStatus(item, now.value) === status.value);
  });
});
const pages = computed(() => Math.max(1, Math.ceil(filtered.value.length / 8)));
const visibleItems = computed(() => filtered.value.slice((page.value - 1) * 8, page.value * 8));
const pendingCount = computed(() => items.value.filter(item => item.assignment.status === "active" && !item.submission).length);
const reviewedCount = computed(() => items.value.filter(item => item.submission?.status === "reviewed").length);
const waitingCount = computed(() => items.value.filter(item => item.submission && item.submission.status !== "reviewed").length);
const workPages = computed(() => Math.max(1, Math.ceil(workTotal.value / 12)));
const active = computed(() => selected.value?.assignment.status === "active");
const canEdit = computed(() => active.value && !submitting.value && !inspecting.value && !needsCheck.value);
const hasChanged = computed(() => form.workId !== (selected.value?.submission?.workId || "") || form.content.trim() !== (selected.value?.submission?.content || ""));
let version = 0;
let worksVersion = 0;
let disposed = false;
let routeAssignment = "";
let accountVersion = 0;
const clock = window.setInterval(() => { now.value = Date.now(); }, 60000);

function clearFilters() {
  query.value = "";
  status.value = "all";
}

function submitLabel(item: StudentAssignmentView) {
  if (item.assignment.status !== "active") return "查看详情";
  if (drafts.has(item.assignment.id)) return "继续填写";
  return item.submission ? "修改提交" : "提交作业";
}

async function load(): Promise<boolean> {
  if (!isStudent.value || disposed) return false;
  const current = ++version;
  loading.value = true; loadError.value = ""; actionError.value = "";
  try {
    const data = await api.get<StudentAssignmentView[]>("/api/v1/me/assignments");
    if (disposed || current !== version) return false;
    items.value = data;
    loaded.value = true;
    openRouteAssignment();
    return true;
  } catch (failure) { if (!disposed && current === version) loadError.value = formatApiError(failure); return false; }
  finally { if (current === version) loading.value = false; }
}
async function loadWorks() {
  if (!isStudent.value || !modalOpen.value || !active.value || disposed) return;
  const current = ++worksVersion; workLoading.value = true; workError.value = "";
  try {
    const data = await api.get<WorkList>("/api/v1/works", { type: workType.value === "all" ? undefined : workType.value, q: workSearch.value.trim() || undefined, page: workPage.value, pageSize: 12, sort: "updated" });
    if (disposed || current !== worksVersion) return;
    works.value = data.items; workTotal.value = data.total;
    data.items.forEach(work => knownWorks.set(work.id, work));
    if (workPage.value > workPages.value) { workPage.value = workPages.value; await loadWorks(); }
  } catch (failure) { if (!disposed && current === worksVersion) workError.value = formatApiError(failure); }
  finally { if (current === worksVersion) workLoading.value = false; }
}
function searchWorks() {
  workSearch.value = workQuery.value;
  workTotal.value = 0;
  changeWorkPage(1);
}
function changeWorkPage(value: number) { workPage.value = value; works.value = []; void loadWorks(); }
function rememberDraft() {
  if (!modalOpen.value || !selectedID.value) return;
  if (hasChanged.value || needsCheck.value) drafts.set(selectedID.value, { ...form, expectedSubmittedAt: expectedSubmittedAt.value, needsCheck: needsCheck.value });
  else drafts.delete(selectedID.value);
}
function openSubmit(item: StudentAssignmentView) {
  if (submitting.value || inspecting.value) return;
  rememberDraft();
  selectedID.value = item.assignment.id;
  const draft = drafts.get(selectedID.value);
  Object.assign(form, draft ? { workId: draft.workId, content: draft.content } : { workId: item.submission?.workId || "", content: item.submission?.content || "" });
  expectedSubmittedAt.value = draft?.expectedSubmittedAt ?? item.submission?.submittedAt ?? "";
  needsCheck.value = draft?.needsCheck ?? false;
  checked.value = false; acknowledgeResubmit.value = false;
  formError.value = needsCheck.value ? "这份作业的提交结果尚未确认，请先查询。" : "";
  modalOpen.value = true;
  worksVersion++;
  workLoading.value = false;
  workError.value = "";
  workType.value = "all";
  workQuery.value = "";
  searchWorks();
}

function dismissSubmit() {
  modalOpen.value = false;
  worksVersion++;
  workLoading.value = false;
  if (route.query.assignment) {
    const next = { ...route.query };
    delete next.assignment;
    void router.replace({ query: next });
  }
}

function closeSubmit() {
  if (submitting.value || inspecting.value) return;
  rememberDraft();
  dismissSubmit();
}

function openRouteAssignment() {
  const id = typeof route.query.assignment === "string" ? route.query.assignment : "";
  if (!id) { routeAssignment = ""; return; }
  if (!loaded.value || id === routeAssignment || submitting.value || inspecting.value) return;
  const item = items.value.find(value => value.assignment.id === id);
  if (!item) { actionError.value = "指定作业未找到，或当前账号已无访问权限。"; return; }
  routeAssignment = id; openSubmit(item);
}
async function inspectSubmission() {
  if (submitting.value || inspecting.value || !selectedID.value) return;
  const account = accountVersion;
  inspecting.value = true; checked.value = false;
  const refreshed = await load();
  if (disposed || account !== accountVersion) return;
  if (refreshed) {
    if (selected.value) { checked.value = true; formError.value = "已读取最新提交，请核对下面的服务器记录。本地输入仍保留。"; }
    else formError.value = "当前已无法访问此作业，本地输入仍保留，请联系老师核对。";
  } else formError.value = `查询失败：${loadError.value}`;
  inspecting.value = false;
}
function resolveSubmission(useServer: boolean) {
  if (!checked.value || !selected.value || submitting.value || inspecting.value) return;
  if (useServer) Object.assign(form, { workId: selected.value.submission?.workId || "", content: selected.value.submission?.content || "" });
  expectedSubmittedAt.value = selected.value.submission?.submittedAt || "";
  needsCheck.value = false; checked.value = false; formError.value = ""; acknowledgeResubmit.value = false;
  rememberDraft();
}

function clearFormError() {
  if (!needsCheck.value) formError.value = "";
}

async function submit() {
  if (!selected.value || !canEdit.value || disposed) return;
  if (!form.workId && !form.content.trim()) { formError.value = "请选择自己的作品，或填写提交说明。"; return; }
  if ([...form.content.trim()].length > 2000) { formError.value = "提交说明不能超过 2000 个字符。"; return; }
  if (selected.value.submission?.status === "reviewed" && hasChanged.value && !acknowledgeResubmit.value) { formError.value = "请确认修改后的内容会重新等待点评，原评分和点评将清除。"; return; }
  const account = accountVersion;
  const assignmentID = selectedID.value;
  const snapshot = { workId: form.workId, content: form.content.trim(), expectedSubmittedAt: expectedSubmittedAt.value };
  version++; loading.value = false; submitting.value = true; formError.value = "";
  try {
    const result = await api.post<AssignmentSubmission>(`/api/v1/me/assignments/${encodeURIComponent(assignmentID)}/submissions`, snapshot);
    if (disposed || account !== accountVersion) return;
    version++; loading.value = false;
    items.value = items.value.map(item => item.assignment.id === assignmentID ? { ...item, submission: result } : item);
    drafts.delete(assignmentID);
    needsCheck.value = false;
    dismissSubmit();
    expectedSubmittedAt.value = result.submittedAt;
    toast.success(result.status === "reviewed" ? "提交内容没有变化，已保留老师点评" : "作业已提交，等待老师点评");
  } catch (failure) {
    if (disposed || account !== accountVersion) return;
    needsCheck.value = !(failure instanceof ApiError) || failure.commitUnconfirmed || failure.status === 409 || failure.status >= 500;
    formError.value = needsCheck.value ? "提交结果未确认或记录已更新。请先查询当前提交，再核对是否需要重新提交。" : formatApiError(failure);
    rememberDraft();
  } finally { if (account === accountVersion) submitting.value = false; }
}
async function openWork(workID?: string) {
  if (!workID || openingWork.value) return;
  const account = accountVersion;
  openingWork.value = workID; actionError.value = "";
  try {
    const { work } = await api.get<WorkDetail>(`/api/v1/works/${encodeURIComponent(workID)}`);
    if (!disposed && account === accountVersion) await router.push(learningWorkPath(work));
  } catch (failure) { if (!disposed && account === accountVersion) actionError.value = `无法打开作品：${formatApiError(failure)}`; }
  finally { if (account === accountVersion) openingWork.value = ""; }
}
watch(formError, message => {
  if (message) formNotice.value?.focus();
}, { flush: "post" });
watch([query, status], () => { page.value = 1; });
watch(pages, count => { page.value = Math.min(page.value, count); });
watch(() => route.query.assignment, openRouteAssignment);
watch([() => session.user?.id, () => session.user?.organizationId, () => session.user?.role], () => {
  accountVersion++;
  routeAssignment = "";
  submitting.value = false; inspecting.value = false; openingWork.value = "";
  form.workId = ""; form.content = ""; formError.value = ""; actionError.value = "";
  expectedSubmittedAt.value = ""; needsCheck.value = false; checked.value = false;
  acknowledgeResubmit.value = false; loading.value = false;
  clearFilters(); page.value = 1;
  version++; worksVersion++; loaded.value = false; items.value = []; loadError.value = "";
  modalOpen.value = false; selectedID.value = ""; drafts.clear(); knownWorks.clear(); works.value = [];
  if (isStudent.value) void load();
}, { immediate: true });
onBeforeRouteLeave(() => {
  if (submitting.value || inspecting.value) return false;
  rememberDraft();
  return drafts.size === 0 || window.confirm("还有未提交的作业输入，离开页面后不会保留。确定离开吗？");
});
function beforeUnload(event: BeforeUnloadEvent) {
  if (!drafts.size && !submitting.value && !(modalOpen.value && (hasChanged.value || needsCheck.value))) return;
  event.preventDefault(); event.returnValue = "";
}
window.addEventListener("beforeunload", beforeUnload);
onBeforeUnmount(() => { disposed = true; version++; worksVersion++; window.clearInterval(clock); window.removeEventListener("beforeunload", beforeUnload); });
</script>

<template>
  <div class="assignments-view education-view">
    <header class="education-section-head">
      <h2>我的作业</h2>
      <div class="education-actions">
        <RouterLink class="secondary-button" to="/learning"><AppIcon name="book" :size="17" />学习空间</RouterLink>
        <button class="secondary-button" :disabled="loading || submitting || inspecting || !isStudent" @click="load">
          <AppIcon name="refresh" :size="17" />{{ loading ? '刷新中…' : '刷新作业' }}
        </button>
      </div>
    </header>
    <div v-if="!isStudent" class="education-empty assignment-intro">
      <div class="education-scene" aria-hidden="true"></div>
      <h3>作业区面向机构学生</h3>
      <p>当前账号没有学校学生身份。若你已加入学校，请联系老师确认账号和班级。</p>
      <RouterLink class="primary-button" to="/works">返回作品</RouterLink>
    </div>

    <template v-else>
      <div class="assignment-tools">
        <div class="education-stats" :aria-busy="loading">
          <div><AppIcon name="edit" /><span>待提交（含补交）</span><strong>{{ loaded ? pendingCount : '—' }}</strong></div>
          <div><AppIcon name="clock" /><span>等待点评</span><strong>{{ loaded ? waitingCount : '—' }}</strong></div>
          <div><AppIcon name="check" /><span>已有点评</span><strong>{{ loaded ? reviewedCount : '—' }}</strong></div>
          <div><AppIcon name="file" /><span>全部作业</span><strong>{{ loaded ? items.length : '—' }}</strong></div>
        </div>
        <div v-if="items.length" class="education-filters">
          <label>搜索作业<input v-model="query" type="search" placeholder="作业名称、要求、课程或班级" /></label>
          <label>状态
            <select v-model="status">
              <option value="all">全部作业</option>
              <option value="pending">待提交</option>
              <option value="overdue">已逾期</option>
              <option value="submitted">待点评</option>
              <option value="reviewed">已点评</option>
              <option value="closed">已关闭</option>
            </select>
          </label>
          <span role="status">{{ filtered.length }} 份作业</span>
          <button v-if="query || status !== 'all'" class="text-button" @click="clearFilters">清除筛选</button>
        </div>
      </div>
      <div v-if="loadError" class="education-alert" role="alert">
        <span>{{ loadError }}</span>
        <button :disabled="loading || submitting || inspecting" @click="load">重新加载作业</button>
      </div>
      <div v-if="actionError" class="education-alert" role="alert">{{ actionError }}</div>

      <div v-if="loading && !loaded" class="education-empty" role="status">正在加载课堂作业…</div>
      <div v-else-if="!visibleItems.length && loaded && !loadError" class="education-empty assignment-intro">
        <template v-if="items.length">
          <AppIcon name="search" :size="28" />
          <h3>没有匹配的作业</h3>
          <p>试试调整关键词或状态。</p>
        </template>
        <template v-else>
          <div class="education-scene" aria-hidden="true"></div>
          <h3>老师还没有发布作业</h3>
          <p>新作业发布后会在这里显示，也可以先学习课程。</p>
          <RouterLink class="primary-button" to="/learning">查看课程</RouterLink>
        </template>
      </div>

      <div v-else-if="visibleItems.length" class="assignment-grid">
        <article v-for="item in visibleItems" :key="item.assignment.id" class="assignment-card">
          <div class="assignment-brief">
            <div class="assignment-card-head">
              <span class="education-status" :class="assignmentStatus(item, now)">{{ assignmentLabel(item, now) }}</span>
              <span class="education-meta">{{ item.className || '班级作业' }}{{ item.courseTitle ? ' · ' + item.courseTitle : '' }}</span>
            </div>
            <h3>{{ item.assignment.title }}</h3>
            <p class="assignment-description">{{ item.assignment.description || '老师暂未填写补充说明。' }}</p>
          </div>
          <div class="assignment-card-foot">
            <p class="assignment-due"><AppIcon name="calendar" :size="16" />截止 {{ educationDate(item.assignment.dueAt) }}</p>
            <button
              :class="item.assignment.status === 'active' && (!item.submission || drafts.has(item.assignment.id)) ? 'primary-button' : 'secondary-button'"
              :disabled="submitting || inspecting"
              @click="openSubmit(item)"
            >
              {{ submitLabel(item) }}
            </button>
            <span v-if="drafts.get(item.assignment.id)?.needsCheck" class="assignment-draft">提交结果待核对</span>
            <span v-else-if="drafts.has(item.assignment.id)" class="assignment-draft">有本地未提交内容</span>
            <span v-else-if="item.assignment.status !== 'active'">作业已关闭，保留历史提交与点评</span>
            <span v-else-if="!item.submission" class="assignment-no-submission">可提交自己的作品或文字说明</span>
          </div>
          <div v-if="item.submission" class="assignment-submission">
            <div class="assignment-response">
              <div class="education-section-head">
                <strong>我的提交</strong>
                <small>{{ educationDate(item.submission.submittedAt) }}</small>
              </div>
              <p>{{ item.submission.content || '已附作品，未填写文字说明。' }}</p>
              <button v-if="item.submission.workId" class="text-button" :disabled="!!openingWork" @click="openWork(item.submission.workId)">
                <AppIcon name="book" :size="16" />{{ openingWork === item.submission.workId ? '正在打开…' : '查看已提交作品' }}
              </button>
            </div>
            <div v-if="item.submission.status === 'reviewed'" class="assignment-review">
              <div>
                <span>{{ item.submission.reviewedBy || '老师' }} 的点评</span>
                <strong>{{ item.submission.score ?? '—' }}<small> / 100</small></strong>
              </div>
              <p>{{ item.submission.feedback || '老师已评分，暂未填写点评。' }}</p>
              <small v-if="item.submission.reviewedAt">{{ educationDate(item.submission.reviewedAt) }}</small>
            </div>
          </div>
        </article>
      </div>
      <nav v-if="pages > 1" class="education-pagination" aria-label="作业分页">
        <button class="secondary-button" :disabled="page <= 1" @click="page--">上一页</button>
        <span role="status">{{ page }} / {{ pages }}</span>
        <button class="secondary-button" :disabled="page >= pages" @click="page++">下一页</button>
      </nav>
    </template>

    <AppModal
      :open="modalOpen"
      :closable="!submitting && !inspecting"
      :title="selected?.assignment.title || '作业提交'"
      width="780px"
      @close="closeSubmit"
    >
      <template #header><h2 class="education-dialog-title">{{ selected?.assignment.title || '作业提交' }}</h2></template>
      <div class="assignment-form" :aria-busy="submitting || inspecting">
        <template v-if="selected">
          <div class="assignment-card-head">
            <span class="education-status" :class="assignmentStatus(selected, now)">{{ assignmentLabel(selected, now) }}</span>
            <span class="education-meta">{{ selected.className || '班级作业' }}{{ selected.courseTitle ? ' · ' + selected.courseTitle : '' }}</span>
            <span class="assignment-due"><AppIcon name="calendar" :size="15" />截止 {{ educationDate(selected.assignment.dueAt) }}</span>
          </div>
          <p v-if="selected.assignment.description" class="assignment-requirements">{{ selected.assignment.description }}</p>
          <p v-if="!active" class="education-notice">这份作业已关闭，不能再次提交。</p>
          <p v-else-if="assignmentStatus(selected, now) === 'overdue'" class="education-notice">截止时间已过，老师尚未关闭作业，仍可补交。</p>
          <div v-if="selected.submission?.status === 'reviewed' && !needsCheck" class="assignment-feedback">
            <strong>{{ selected.submission.reviewedBy || '老师' }} 的点评 · {{ selected.submission.score ?? '—' }} / 100</strong>
            <p v-if="selected.submission.feedback">{{ selected.submission.feedback }}</p>
          </div>
        </template>
        <p v-else class="education-alert">当前已无法访问这份作业，本地输入保留供核对。</p>

        <p
          v-if="formError"
          ref="formNotice"
          tabindex="-1"
          :class="checked ? 'education-notice' : 'education-alert'"
          :role="checked ? 'status' : 'alert'"
        >{{ formError }}</p>
        <div v-if="needsCheck" class="assignment-reconcile">
          <button class="secondary-button" :disabled="inspecting || submitting" @click="inspectSubmission">
            <AppIcon name="refresh" :size="16" />{{ inspecting ? '查询中…' : '查询当前提交' }}
          </button>
          <template v-if="checked && selected">
            <div class="assignment-compare">
              <section>
                <h4>服务器上的提交</h4>
                <p>{{ selected.submission ? `提交于 ${educationDate(selected.submission.submittedAt)}` : '尚未收到提交' }}</p>
                <p v-if="selected.submission?.workId">作品编号：{{ selected.submission.workId }}</p>
                <blockquote v-if="selected.submission" tabindex="0">{{ selected.submission.content || '未填写说明' }}</blockquote>
                <p v-if="selected.submission?.status === 'reviewed'">老师评分 {{ selected.submission.score ?? '—' }}，点评：{{ selected.submission.feedback || '未填写' }}</p>
              </section>
              <section>
                <h4>本地输入</h4>
                <p v-if="form.workId">作品编号：{{ form.workId }}</p>
                <blockquote tabindex="0">{{ form.content || '未填写说明' }}</blockquote>
              </section>
            </div>
            <div class="education-actions">
              <button class="secondary-button" @click="resolveSubmission(true)">采用服务器内容</button>
              <button class="primary-button" @click="resolveSubmission(false)">已核对，保留本地输入</button>
            </div>
          </template>
        </div>

        <fieldset v-if="!checked" class="education-fields" :disabled="!canEdit">
          <label class="field">
            <span>提交说明 <small>{{ [...form.content].length }} / 2000</small></span>
            <textarea
              v-model="form.content"
              rows="4"
              maxlength="2000"
              :placeholder="active ? '写下创作思路、完成过程或希望老师查看的内容。' : '未填写说明'"
              @input="clearFormError"
            />
          </label>
          <template v-if="active && !needsCheck">
            <label v-if="selected?.submission?.status === 'reviewed' && hasChanged" class="education-check">
              <input v-model="acknowledgeResubmit" type="checkbox" @change="clearFormError" />
              <span>我确认修改后重新提交，将清除本次原评分和点评，重新等待老师点评。</span>
            </label>
            <div class="education-section-head">
              <h4>附上自己的作品（选填）</h4>
              <button v-if="form.workId" type="button" class="text-button" @click="form.workId = ''">取消附加作品</button>
            </div>
            <p class="education-notice">可以只交文字说明，也可以选择一份作品提交。</p>
          </template>
          <div v-if="form.workId" class="assignment-selected-work" role="status">
            <AppIcon name="check" :size="18" />
            <span>已选择：{{ knownWorks.get(form.workId)?.title || '作品 ' + form.workId }}</span>
          </div>

          <template v-if="active && !needsCheck">
            <div class="education-filters">
              <label>查找作品<input v-model="workQuery" type="search" placeholder="输入作品名称" @keydown.enter.prevent="searchWorks" /></label>
              <label>类型
                <select v-model="workType" @change="searchWorks">
                  <option value="all">全部类型</option>
                  <option value="book">星页</option>
                  <option value="video">视频</option>
                  <option value="card">卡牌</option>
                  <option value="image">图片</option>
                  <option value="audio">音频</option>
                </select>
              </label>
              <button class="secondary-button" type="button" :disabled="workLoading" @click="searchWorks">
                <AppIcon name="search" :size="16" />搜索
              </button>
            </div>
            <div v-if="workError" class="education-alert" role="alert">
              <span>作品读取失败：{{ workError }}。仍可提交文字说明。</span>
              <button type="button" :disabled="workLoading" @click="loadWorks">重试作品</button>
            </div>
            <div v-else-if="workLoading" class="education-empty" role="status">正在读取作品…</div>
            <div v-else-if="works.length" class="assignment-work-picker" role="group" aria-label="可附加的作品">
              <button
                v-for="work in works"
                :key="work.id"
                type="button"
                :class="{ selected: form.workId === work.id }"
                :aria-pressed="form.workId === work.id"
                @click="form.workId = work.id; clearFormError()"
              >
                <span class="learning-course-placeholder">
                  <AppIcon name="book" :size="22" />
                  <img v-if="work.coverUrl" v-media-src="work.coverUrl" alt="" loading="lazy" />
                </span>
                <span class="assignment-work-copy">
                  <strong>{{ work.title }}</strong>
                  <small>{{ learningWorkType(work.type) }} · {{ educationDate(work.updatedAt) }}</small>
                </span>
                <AppIcon v-if="form.workId === work.id" name="check" :size="18" />
              </button>
            </div>
            <div v-else class="education-empty">没有匹配的作品，可以调整条件或仅提交说明。</div>
            <nav v-if="workPages > 1" class="education-pagination" aria-label="作品分页">
              <button class="secondary-button" type="button" :disabled="workLoading || workPage <= 1" @click="changeWorkPage(workPage - 1)">上一页</button>
              <span role="status">{{ workPage }} / {{ workPages }}</span>
              <button class="secondary-button" type="button" :disabled="workLoading || workPage >= workPages" @click="changeWorkPage(workPage + 1)">下一页</button>
            </nav>
          </template>
        </fieldset>
        <p v-if="active && !needsCheck" class="education-notice">
          关闭弹窗后，输入仅保留在本页。<template v-if="selected?.submission?.status === 'reviewed'">提交相同内容会保留已有点评。</template>
        </p>
      </div>
      <template #footer>
        <div class="education-actions">
          <button class="secondary-button" :disabled="submitting || inspecting" @click="closeSubmit">关闭</button>
          <button v-if="active" class="primary-button" :disabled="!canEdit" @click="submit">{{ submitting ? '提交中…' : '确认提交' }}</button>
        </div>
      </template>
    </AppModal>
  </div>
</template>

<style src="./education/education.css"></style>
