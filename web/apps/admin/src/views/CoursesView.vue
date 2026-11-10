<script setup lang="ts">
import { computed, onMounted, reactive, ref } from "vue";
import { formatApiError } from "@starpage/api-client";

import AdminIcon from "../components/AdminIcon.vue";
import AdminModal from "../components/AdminModal.vue";
import { API_BASE_URL, TOKEN_KEY, api } from "../lib/api";
import { useAdminSession } from "../stores/session";
import { useToast } from "../stores/toast";
import type { AdminCourse, AdminCourseRow, AdminCourseSchool, AdminLearningAnalytics } from "../types";

const session = useAdminSession();
const toast = useToast();
const courses = ref<AdminCourseRow[]>([]);
const schools = ref<AdminCourseSchool[]>([]);
const learning = ref<AdminLearningAnalytics | null>(null);
const loading = ref(true);
const exportingLearning = ref(false);
const filters = reactive({ q: "", status: "all", schoolId: "" });
const courseOpen = ref(false);
const editingCourse = ref<AdminCourse | null>(null);
const saving = ref(false);
let searchTimer: number | undefined;

const courseForm = reactive({
  schoolId: "", title: "", summary: "", coverUrl: "", grade: "三年级", category: "公共课程",
  level: "入门", status: "draft", featured: false, teacherName: "平台讲师", teacherTitle: "课程设计师",
  lessons: [] as Array<{ id: string; title: string; summary: string; durationMinutes: number; content: string; videoUrl?: string; sort: number }>,
});

const stats = computed(() => ({
  total: courses.value.length,
  published: courses.value.filter((item) => item.course.status === "published").length,
  school: new Set(courses.value.filter((item) => item.course.schoolId).map((item) => item.course.schoolId)).size,
}));

async function load() {
  loading.value = true;
  try {
    const [rows, schoolRows, learningData] = await Promise.all([
      api.get<AdminCourseRow[]>("/api/admin/v1/courses", {
        q: filters.q.trim(), status: filters.status, schoolId: filters.schoolId,
      }),
      api.get<AdminCourseSchool[]>("/api/admin/v1/course-schools"),
      api.get<AdminLearningAnalytics>("/api/admin/v1/learning-analytics"),
    ]);
    courses.value = rows;
    schools.value = schoolRows;
    learning.value = learningData;
  } catch (error) {
    toast.error(formatApiError(error));
  } finally {
    loading.value = false;
  }
}

function onSearch() {
  if (searchTimer) window.clearTimeout(searchTimer);
  searchTimer = window.setTimeout(load, 320);
}

function openCourse(row?: AdminCourseRow) {
  editingCourse.value = row?.course || null;
  Object.assign(courseForm, row ? {
    schoolId: row.course.schoolId || "", title: row.course.title, summary: row.course.summary,
    coverUrl: row.course.coverUrl, grade: row.course.grade, category: row.course.category,
    level: row.course.level, status: row.course.status, featured: row.course.featured,
    teacherName: row.course.teacherName, teacherTitle: row.course.teacherTitle,
    lessons: (row.course.lessons || []).map((lesson) => ({ ...lesson })),
  } : {
    schoolId: "", title: "", summary: "", coverUrl: "", grade: "三年级", category: "公共课程",
    level: "入门", status: "draft", featured: false, teacherName: "平台讲师", teacherTitle: "课程设计师",
    lessons: [{ id: "", title: "", summary: "", durationMinutes: 40, content: "", sort: 1 }],
  });
  if (!courseForm.lessons.length) courseForm.lessons = [{ id: "", title: "", summary: "", durationMinutes: 40, content: "", sort: 1 }];
  courseOpen.value = true;
}

function addLesson() {
  courseForm.lessons.push({ id: "", title: "", summary: "", durationMinutes: 40, content: "", sort: courseForm.lessons.length + 1 });
}

function removeLesson(index: number) {
  if (courseForm.lessons.length <= 1) return;
  courseForm.lessons.splice(index, 1);
  courseForm.lessons.forEach((lesson, itemIndex) => { lesson.sort = itemIndex + 1; });
}

function payload(overrides: Record<string, unknown> = {}) {
  return {
    ...courseForm,
    lessons: courseForm.lessons.filter((lesson) => lesson.title.trim()),
    ...overrides,
  };
}

async function saveCourse() {
  if (!courseForm.title.trim()) {
    toast.error("请填写课程标题");
    return;
  }
  saving.value = true;
  try {
    if (editingCourse.value) {
      await api.patch(`/api/admin/v1/courses/${editingCourse.value.id}`, payload());
    } else {
      await api.post("/api/admin/v1/courses", payload());
    }
    toast.success("课程与课时大纲已保存");
    courseOpen.value = false;
    await load();
  } catch (error) {
    toast.error(formatApiError(error));
  } finally {
    saving.value = false;
  }
}

function coursePayload(course: AdminCourse, overrides: Record<string, unknown>) {
  return {
    schoolId: course.schoolId || "", title: course.title, summary: course.summary,
    coverUrl: course.coverUrl, grade: course.grade, category: course.category, level: course.level,
    status: course.status, featured: course.featured, teacherName: course.teacherName,
    teacherTitle: course.teacherTitle, lessons: course.lessons || [], ...overrides,
  };
}

async function setCourseStatus(course: AdminCourse, status: string) {
  try {
    await api.patch(`/api/admin/v1/courses/${course.id}`, coursePayload(course, { status }));
    toast.success(status === "published" ? "课程已上架" : "课程已归档");
    await load();
  } catch (error) {
    toast.error(formatApiError(error));
  }
}

async function deleteCourse(course: AdminCourse) {
  if (!window.confirm(`删除《${course.title}》？已分配班级或被作业引用的课程无法删除。`)) return;
  try {
    await api.delete(`/api/admin/v1/courses/${course.id}`);
    toast.success("课程已删除");
    await load();
  } catch (error) {
    toast.error(formatApiError(error));
  }
}

function statusLabel(status: string) {
  return { draft: "草稿", published: "已上架", archived: "已归档" }[status] || status;
}

function date(value: string) {
  return new Intl.DateTimeFormat("zh-CN", { month: "short", day: "numeric" }).format(new Date(value));
}

async function exportLearning() {
  exportingLearning.value = true;
  try {
    const token = localStorage.getItem(TOKEN_KEY) || "";
    const response = await fetch(`${API_BASE_URL}/api/admin/v1/learning-analytics/export`, {
      headers: { Authorization: `Bearer ${token}` },
    });
    if (!response.ok) {
      toast.error("学情导出失败，请检查权限");
      return;
    }
    const blob = await response.blob();
    const url = URL.createObjectURL(blob);
    const anchor = document.createElement("a");
    anchor.href = url;
    anchor.download = "starpage-learning-analytics.csv";
    anchor.click();
    URL.revokeObjectURL(url);
    toast.success("平台学情汇总已导出");
  } catch {
    toast.error("学情导出失败，请稍后重试");
  } finally {
    exportingLearning.value = false;
  }
}

onMounted(load);
</script>

<template>
  <div class="admin-course-view">
    <div class="admin-page-head">
      <div><p class="admin-eyebrow">EDUCATION CATALOG</p><h2>课程管理</h2><p>维护公共课程与学校课程、课时大纲、资源字段、上架状态和运营推荐。</p></div>
      <div class="admin-head-actions"><button class="admin-secondary" :disabled="exportingLearning" @click="exportLearning"><AdminIcon name="download" :size="15" /> {{ exportingLearning ? "导出中…" : "导出学情" }}</button><button class="admin-secondary" :disabled="loading" @click="load"><AdminIcon name="refresh" :size="15" /> 刷新</button><button v-if="session.can('courses.write')" class="admin-primary" @click="openCourse()"><AdminIcon name="plus" :size="15" /> 新建课程</button></div>
    </div>

    <div class="course-stat-grid">
      <article><span>课程总数</span><strong>{{ stats.total }}</strong><small>当前筛选范围</small></article>
      <article><span>已上架</span><strong>{{ stats.published }}</strong><small>可从公共教育页访问</small></article>
      <article><span>学校课程来源</span><strong>{{ stats.school }}</strong><small>租户课程与公共课程分开标记</small></article>
    </div>

    <section class="admin-panel">
      <div class="admin-panel-head"><div><p class="admin-eyebrow">COURSE LIBRARY</p><h3>课程与课时</h3></div><div class="admin-head-actions"><label class="admin-search compact"><AdminIcon name="search" :size="14" /><input v-model="filters.q" placeholder="搜索课程、教师、分类" @input="onSearch" /></label><label class="admin-select compact"><select v-model="filters.status" @change="load"><option value="all">全部状态</option><option value="draft">草稿</option><option value="published">已上架</option><option value="archived">已归档</option></select></label><label class="admin-select compact"><select v-model="filters.schoolId" @change="load"><option value="">全部来源</option><option v-for="school in schools" :key="school.id" :value="school.id">{{ school.name }}</option></select></label></div></div>
      <div v-if="loading" class="admin-table-loading"><div v-for="i in 6" :key="i" class="skeleton" /></div>
      <div v-else-if="courses.length" class="admin-table-wrap">
        <table class="admin-table"><thead><tr><th>课程</th><th>来源</th><th>状态</th><th>课时</th><th>教师</th><th>更新时间</th><th>操作</th></tr></thead><tbody>
          <tr v-for="row in courses" :key="row.course.id">
            <td><div class="course-table-title"><span :style="{ backgroundImage: row.course.coverUrl ? `url(${row.course.coverUrl})` : undefined }" /><div><strong>{{ row.course.title }}</strong><small>{{ row.course.grade }} · {{ row.course.category }}</small></div></div></td>
            <td><div class="table-stack"><strong>{{ row.schoolName || "公共课程" }}</strong><small>{{ row.schoolName ? "机构租户" : "全站可见" }}</small></div></td>
            <td><span class="admin-status" :class="row.course.status === 'published' ? 'approved' : row.course.status === 'archived' ? 'rejected' : 'pending'">{{ statusLabel(row.course.status) }}</span><small v-if="row.course.featured" class="course-featured">运营推荐</small></td>
            <td>{{ row.course.lessonCount }} 课时<small class="table-inline-muted"> / {{ row.course.durationMinutes }} 分钟</small></td>
            <td><div class="table-stack"><strong>{{ row.course.teacherName || "未填写" }}</strong><small>{{ row.course.teacherTitle }}</small></div></td>
            <td>{{ date(row.course.updatedAt || row.course.createdAt) }}</td>
            <td><div class="moderation-actions"><button v-if="session.can('courses.write')" class="admin-text-btn" @click="openCourse(row)">编辑</button><button v-if="session.can('courses.write')" class="admin-text-btn" @click="setCourseStatus(row.course, row.course.status === 'published' ? 'archived' : 'published')">{{ row.course.status === "published" ? "归档" : "上架" }}</button><button v-if="session.can('courses.write')" class="admin-text-btn danger" @click="deleteCourse(row.course)">删除</button></div></td>
          </tr>
        </tbody></table>
      </div>
      <div v-else class="admin-empty"><AdminIcon name="book" :size="26" /><strong>没有匹配的课程</strong><p>调整筛选条件，或创建一门新的平台课程。</p></div>
    </section>

    <section class="admin-panel course-learning-panel">
      <div class="admin-panel-head"><div><p class="admin-eyebrow">LEARNING ANALYTICS</p><h3>平台学情汇总</h3><p>按机构汇总活跃、作品、课程完成与作业点评，导出与当前视图使用同一统计口径。</p></div><span class="admin-result-count">{{ learning?.organizations || 0 }} 个机构</span></div>
      <div v-if="learning" class="course-learning-summary">
        <article><span>学生</span><strong>{{ learning.students }}</strong></article>
        <article><span>教师</span><strong>{{ learning.teachers }}</strong></article>
        <article><span>7 日活跃</span><strong>{{ learning.activeWeek }}</strong></article>
        <article><span>作品</span><strong>{{ learning.works }}</strong><small>{{ learning.published }} 已发布</small></article>
        <article><span>作业提交 / 点评</span><strong>{{ learning.submitted }} / {{ learning.reviewed }}</strong></article>
        <article><span>课程完成率</span><strong>{{ learning.completionRate }}%</strong></article>
      </div>
      <div v-if="learning?.rows.length" class="admin-table-wrap"><table class="admin-table"><thead><tr><th>机构</th><th>学生 / 教师</th><th>7 日 / 30 日活跃</th><th>作品</th><th>课程 / 作业</th><th>提交 / 点评</th><th>完成率</th></tr></thead><tbody><tr v-for="row in learning.rows" :key="row.organizationId"><td><div class="table-stack"><strong>{{ row.organization }}</strong><small>{{ row.code }}</small></div></td><td>{{ row.students }} / {{ row.teachers }}</td><td>{{ row.activeWeek }} / {{ row.activeMonth }}</td><td>{{ row.works }}<small class="table-inline-muted"> / {{ row.published }} 发布</small></td><td>{{ row.courses }} / {{ row.assignments }}</td><td>{{ row.submitted }} / {{ row.reviewed }}</td><td>{{ row.completionRate }}%</td></tr></tbody></table></div>
      <div v-else-if="learning" class="admin-empty"><AdminIcon name="chart" :size="26" /><strong>暂无机构学情数据</strong><p>学校开通并导入成员后，统计会出现在这里。</p></div>
    </section>

    <AdminModal :open="courseOpen" :title="editingCourse ? '编辑课程' : '新建课程'" subtitle="COURSE EDITOR" width="820px" @close="courseOpen = false">
      <div class="admin-form-grid">
        <label class="admin-field full"><span>课程标题</span><input v-model="courseForm.title" maxlength="80" /></label>
        <label class="admin-field full"><span>课程简介</span><textarea v-model="courseForm.summary" rows="3" maxlength="400" /></label>
        <label class="admin-field"><span>所属来源</span><select v-model="courseForm.schoolId"><option value="">公共课程</option><option v-for="school in schools" :key="school.id" :value="school.id">{{ school.name }} · {{ school.code }}</option></select></label>
        <label class="admin-field"><span>状态</span><select v-model="courseForm.status"><option value="draft">草稿</option><option value="published">已上架</option><option value="archived">已归档</option></select></label>
        <label class="admin-field"><span>适用年级</span><input v-model="courseForm.grade" maxlength="40" /></label>
        <label class="admin-field"><span>分类</span><input v-model="courseForm.category" maxlength="40" /></label>
        <label class="admin-field"><span>难度 / 层级</span><input v-model="courseForm.level" maxlength="40" /></label>
        <label class="admin-field"><span>封面地址</span><input v-model="courseForm.coverUrl" /></label>
        <label class="admin-field"><span>授课教师</span><input v-model="courseForm.teacherName" maxlength="30" /></label>
        <label class="admin-field"><span>教师头衔</span><input v-model="courseForm.teacherTitle" maxlength="40" /></label>
      </div>
      <div class="admin-toggle-row"><span><strong>运营推荐</strong><small>在公共教育页的推荐区域优先展示</small></span><label class="admin-switch"><input v-model="courseForm.featured" type="checkbox" /><i /></label></div>
      <div class="admin-course-lessons">
        <div class="admin-panel-head compact"><div><p class="admin-eyebrow">LESSON OUTLINE</p><h3>课时编排</h3></div><button class="admin-text-btn" @click="addLesson">添加课时</button></div>
        <div v-for="(lesson, index) in courseForm.lessons" :key="index" class="admin-lesson-row">
          <span>{{ index + 1 }}</span>
          <div><input v-model="lesson.title" placeholder="课时标题" /><input v-model="lesson.summary" placeholder="课时简介" /><input v-model="lesson.content" placeholder="教学内容 / 资源说明" /></div>
          <label><input v-model.number="lesson.durationMinutes" type="number" min="0" /> 分钟</label>
          <button class="admin-text-btn danger" :disabled="courseForm.lessons.length <= 1" @click="removeLesson(index)">删除</button>
        </div>
      </div>
      <div class="admin-warning"><AdminIcon name="shield" :size="15" /><span>保存会写入课程审计；已分配班级或已有作业引用的课程不能删除，只能归档。</span></div>
      <template #footer><button class="admin-secondary" @click="courseOpen = false">取消</button><button class="admin-primary" :disabled="saving" @click="saveCourse">{{ saving ? "保存中…" : "保存课程" }}</button></template>
    </AdminModal>
  </div>
</template>

<style scoped>
.course-stat-grid { display: grid; grid-template-columns: repeat(3, 1fr); gap: 10px; margin-bottom: 13px; }
.course-stat-grid article { display: grid; gap: 4px; padding: 14px 16px; border: 1px solid var(--a-line); border-radius: 10px; background: #fff; }
.course-stat-grid span { color: var(--a-muted); font-size: 6px; }
.course-stat-grid strong { font-family: "Noto Serif SC",serif; font-size: 22px; }
.course-stat-grid small { color: var(--a-muted); font-size: 6px; }
.course-learning-panel { margin-top: 13px; }
.course-learning-summary { display: grid; grid-template-columns: repeat(6, 1fr); gap: 8px; padding: 12px 0; }
.course-learning-summary article { display: grid; gap: 3px; padding: 10px 11px; border-radius: 8px; background: var(--a-paper); }
.course-learning-summary span { color: var(--a-muted); font-size: 6px; }
.course-learning-summary strong { font-family: "Noto Serif SC",serif; font-size: 15px; }
.course-learning-summary small { color: var(--a-muted); font-size: 6px; }
.course-table-title { display: flex; align-items: center; gap: 9px; min-width: 230px; }
.course-table-title > span { width: 48px; height: 34px; flex: 0 0 auto; border-radius: 6px; background: linear-gradient(135deg, #eee4f7, #dcebe3); background-position: center; background-size: cover; }
.course-table-title > div { display: grid; gap: 3px; }
.course-table-title strong { font-size: 8px; }
.course-table-title small, .course-featured { color: var(--a-muted); font-size: 6px; }
.course-featured { display: block; margin-top: 3px; color: #96712c; }
.admin-course-lessons { margin-top: 14px; padding-top: 12px; border-top: 1px solid var(--a-line); }
.admin-lesson-row { display: grid; grid-template-columns: 24px minmax(0, 1fr) 90px auto; align-items: start; gap: 8px; padding: 9px 0; border-bottom: 1px solid #f0ebf3; }
.admin-lesson-row > span { padding-top: 7px; color: var(--a-muted); font-size: 7px; text-align: center; }
.admin-lesson-row > div { display: grid; grid-template-columns: 1fr 1fr; gap: 6px; }
.admin-lesson-row > div input:nth-child(3) { grid-column: 1 / -1; }
.admin-lesson-row input { min-height: 30px; padding: 5px 7px; border: 1px solid var(--a-line); border-radius: 6px; font-size: 7px; }
.admin-lesson-row label { display: flex; align-items: center; gap: 4px; padding-top: 6px; color: var(--a-muted); font-size: 6px; }
.admin-lesson-row label input { width: 46px; }
.admin-lesson-row .admin-text-btn { margin-top: 5px; }
@media (max-width: 820px) {
  .course-stat-grid { grid-template-columns: 1fr; }
  .course-learning-summary { grid-template-columns: 1fr 1fr; }
  .admin-lesson-row { grid-template-columns: 22px 1fr; }
  .admin-lesson-row > label, .admin-lesson-row > button { grid-column: 2; justify-self: start; }
}
</style>
