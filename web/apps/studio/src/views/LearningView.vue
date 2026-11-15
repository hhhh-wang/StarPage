<script setup lang="ts">
import { computed, onBeforeUnmount, reactive, ref, watch } from "vue";
import { useRoute, useRouter } from "vue-router";
import { formatApiError } from "@starpage/api-client";
import AppIcon from "../components/AppIcon.vue";
import CourseStudyModal from "./education/CourseStudyModal.vue";
import { api, SITE_BASE_URL } from "../lib/api";
import { useSessionStore } from "../stores/session";
import { assignmentLabel, assignmentStatus, educationDate, learningWorkPath, learningWorkType } from "./education/learning";
import type { CourseLearningProgress, StudentAssignmentView, StudentCourseView, Work, WorkList } from "../types";

type Resource = "assignments" | "courses" | "works" | "published";
const session = useSessionStore();
const router = useRouter();
const route = useRoute();
const isStudent = computed(() => !!session.user?.organizationId && session.user.role === "student");
const assignments = ref<StudentAssignmentView[]>([]);
const courses = ref<StudentCourseView[]>([]);
const works = ref<Work[]>([]);
const workTotal = ref(0);
const publishedTotal = ref(0);
const resources: Resource[] = ["assignments", "courses", "works", "published"];
const state = reactive(Object.fromEntries(resources.map(key => [key, { loading: false, loaded: false, error: "" }])) as Record<Resource, { loading: boolean; loaded: boolean; error: string }>);
const versions = { assignments: 0, courses: 0, works: 0, published: 0 };
const courseQuery = ref("");
const courseFilter = ref("all");
const coursePage = ref(1);
const courseID = computed(() => isStudent.value && typeof route.query.course === "string" ? route.query.course : "");
const pendingAssignments = computed(() => assignments.value.filter(item => item.assignment.status === "active" && !item.submission));
const reviewedAssignments = computed(() => assignments.value.filter(item => item.submission?.status === "reviewed").length);
const waitingAssignments = computed(() => assignments.value.filter(item => item.submission && item.submission.status !== "reviewed").length);
const nearestAssignments = computed(() => [...assignments.value].sort((a, b) => {
  const priority = (item: StudentAssignmentView) => item.assignment.status === "active" && !item.submission ? 0 : item.submission?.status === "reviewed" ? 2 : 1;
  return priority(a) - priority(b) || Date.parse(a.assignment.dueAt) - Date.parse(b.assignment.dueAt);
}).slice(0, 4));
const completedLessons = computed(() => courses.value.reduce((total, item) => total + item.progress.completedLessons, 0));
const totalLessons = computed(() => courses.value.reduce((total, item) => total + item.progress.totalLessons, 0));
const filteredCourses = computed(() => courses.value.filter(item => `${item.course.title} ${item.course.summary} ${item.course.teacherName} ${item.classNames.join(' ')}`.toLowerCase().includes(courseQuery.value.trim().toLowerCase()) && (courseFilter.value === "all" || courseFilter.value === "assigned" && item.assigned || courseFilter.value === "started" && item.progress.completedLessons > 0 && item.progress.completedLessons < item.progress.totalLessons || courseFilter.value === "completed" && item.progress.totalLessons > 0 && item.progress.completedLessons === item.progress.totalLessons)));
const coursePages = computed(() => Math.max(1, Math.ceil(filteredCourses.value.length / 6)));
const visibleCourses = computed(() => filteredCourses.value.slice((coursePage.value - 1) * 6, coursePage.value * 6));
let disposed = false;

async function loadResource(key: Resource) {
  if (disposed || !isStudent.value) return;
  const version = ++versions[key]; state[key].loading = true; state[key].error = "";
  try {
    if (key === "assignments") {
      const result = await api.get<StudentAssignmentView[]>("/api/v1/me/assignments");
      if (disposed || version !== versions[key]) return;
      assignments.value = result;
    } else if (key === "courses") {
      const result = await api.get<StudentCourseView[]>("/api/v1/me/courses");
      if (disposed || version !== versions[key]) return;
      courses.value = result;
    } else {
      const result = await api.get<WorkList>("/api/v1/works", key === "works" ? { page: 1, pageSize: 4, sort: "updated" } : { status: "published", page: 1, pageSize: 1 });
      if (disposed || version !== versions[key]) return;
      if (key === "works") { works.value = result.items; workTotal.value = result.total; } else publishedTotal.value = result.total;
    }
    state[key].loaded = true;
  } catch (failure) { if (!disposed && version === versions[key]) state[key].error = formatApiError(failure); }
  finally { if (version === versions[key]) state[key].loading = false; }
}
async function load() { await Promise.all(resources.map(loadResource)); }
function closeCourse() { const query = { ...route.query }; delete query.course; void router.replace({ query }); }
function updateProgress(value: CourseLearningProgress) {
  versions.courses++; state.courses.loading = false;
  courses.value = courses.value.map(item => item.course.id === value.courseId ? { ...item, progress: value } : item);
  if (!state.courses.loaded) void loadResource("courses");
}
watch([courseQuery, courseFilter], () => { coursePage.value = 1; });
watch(coursePages, count => { coursePage.value = Math.min(coursePage.value, count); });
watch(() => [session.user?.id, session.user?.organizationId, session.user?.role], () => {
  resources.forEach(key => { versions[key]++; state[key] = { loading: false, loaded: false, error: "" }; });
  assignments.value = []; courses.value = []; works.value = [];
  if (isStudent.value) void load();
}, { immediate: true });
onBeforeUnmount(() => { disposed = true; resources.forEach(key => versions[key]++); });
</script>

<template>
  <div class="learning-view education-view">
    <header class="learning-hero"><div><p class="eyebrow">MY LEARNING SPACE</p><h2>{{ session.user?.nickname || '同学' }}，<br /><em>继续今天的学习</em></h2><p>查看老师布置的作业，学习班级课程，用作品记录每一步成长。</p><div class="education-actions"><RouterLink class="primary-button" to="/assignments">查看作业</RouterLink><RouterLink class="secondary-button" to="/works">我的作品</RouterLink></div></div><div v-if="isStudent" class="learning-hero-progress"><AppIcon name="book" :size="28" /><strong>{{ state.courses.loaded ? completedLessons : '—' }}<small> / {{ state.courses.loaded ? totalLessons : '—' }}</small></strong><span>可学习课程的已完成课时</span><small v-if="state.courses.error">进度更新失败，请在课程区重试</small></div></header>
    <div v-if="!isStudent" class="education-empty"><AppIcon name="users" :size="32" /><h3>学习空间面向机构学生</h3><p>当前账号没有学校学生身份。已加入学校的同学可联系老师核对账号与班级。</p><RouterLink class="primary-button" to="/works">返回作品</RouterLink></div>
    <template v-else>
      <div class="education-stats"><div><span>待提交作业</span><strong>{{ state.assignments.loaded ? pendingAssignments.length : '—' }}</strong></div><div><span>等待点评</span><strong>{{ state.assignments.loaded ? waitingAssignments : '—' }}</strong></div><div><span>已获点评</span><strong>{{ state.assignments.loaded ? reviewedAssignments : '—' }}</strong></div><div><span>已发布作品</span><strong>{{ state.published.loaded ? publishedTotal : '—' }}</strong><button v-if="state.published.error" class="text-button" :disabled="state.published.loading" @click="loadResource('published')">读取失败，重试</button></div></div>
      <section class="education-card"><div class="education-section-head"><div><p class="eyebrow">ASSIGNMENTS</p><h3>先看看最近作业</h3><p>未提交作业优先显示；截止时间已过但尚未关闭的作业仍可补交。</p></div><RouterLink to="/assignments" class="secondary-button">全部作业</RouterLink></div><div v-if="state.assignments.error" class="education-alert" role="alert"><span>{{ state.assignments.error }}</span><button :disabled="state.assignments.loading" @click="loadResource('assignments')">重试作业</button></div><div v-if="state.assignments.loading && !state.assignments.loaded" class="education-empty" role="status">正在加载作业…</div><div v-else-if="nearestAssignments.length" class="learning-assignment-list"><RouterLink v-for="item in nearestAssignments" :key="item.assignment.id" :to="{ path: '/assignments', query: { assignment: item.assignment.id } }"><div><span class="education-meta">{{ item.className }}{{ item.courseTitle ? ' · ' + item.courseTitle : '' }}</span><strong>{{ item.assignment.title }}</strong><small>截止 {{ educationDate(item.assignment.dueAt) }}</small></div><span class="education-status" :class="assignmentStatus(item)">{{ assignmentLabel(item) }}</span><AppIcon name="chevron-right" :size="18" /></RouterLink></div><div v-else-if="state.assignments.loaded && !state.assignments.error" class="education-empty">老师还没有向你的班级发布作业。</div></section>
      <section class="education-card"><div class="education-section-head"><div><p class="eyebrow">COURSES</p><h3>我的课程</h3><p>班级分配课程和可自行学习的公开课程，进度保存在当前学生账号。</p></div><button class="secondary-button" :disabled="state.courses.loading || !!courseID" @click="loadResource('courses')">{{ state.courses.loading ? '刷新中…' : '刷新进度' }}</button></div><div class="education-filters"><label>搜索课程<input v-model="courseQuery" type="search" placeholder="课程、讲师或班级" /></label><label>学习状态<select v-model="courseFilter"><option value="all">全部课程</option><option value="assigned">班级分配</option><option value="started">学习中</option><option value="completed">已完成</option></select></label><span>{{ filteredCourses.length }} 门课程</span></div><div v-if="state.courses.error" class="education-alert" role="alert"><span>{{ state.courses.error }}</span><button :disabled="state.courses.loading" @click="loadResource('courses')">重试课程</button></div><div v-if="state.courses.loading && !state.courses.loaded" class="education-empty" role="status">正在加载课程和进度…</div><div v-else-if="visibleCourses.length" class="learning-course-grid"><article v-for="item in visibleCourses" :key="item.course.id"><img v-if="item.course.coverUrl" v-media-src="item.course.coverUrl" alt="" loading="lazy" /><div v-else class="learning-course-placeholder"><AppIcon name="book" :size="30" /></div><div class="learning-course-copy"><span class="education-meta">{{ item.assigned ? item.classNames.join('、') + ' · 班级课程' : '公开课程' }}</span><h4>{{ item.course.title }}</h4><p>{{ item.course.summary }}</p><small>{{ item.course.teacherName || '讲师待补充' }} · {{ item.progress.totalLessons }} 课时</small><div class="learning-course-progress"><progress :value="item.progress.completedLessons" :max="item.progress.totalLessons || 1" :aria-label="item.course.title + '完成进度'" /><span>{{ item.progress.completedLessons }} / {{ item.progress.totalLessons }}</span></div><RouterLink class="secondary-button" :to="{ query: { ...route.query, course: item.course.id } }">{{ item.progress.totalLessons > 0 && item.progress.completedLessons === item.progress.totalLessons ? '复习课程' : item.progress.completedLessons > 0 ? '继续学习' : '查看课程' }}</RouterLink></div></article></div><div v-else-if="state.courses.loaded && !state.courses.error" class="education-empty">{{ courses.length ? '没有符合条件的课程，请调整筛选。' : '目前没有可学习课程，请联系老师分配课程。' }}</div><div v-if="coursePages > 1" class="education-pagination"><button class="secondary-button" :disabled="coursePage <= 1" @click="coursePage--">上一页</button><span>{{ coursePage }} / {{ coursePages }}</span><button class="secondary-button" :disabled="coursePage >= coursePages" @click="coursePage++">下一页</button></div></section>
      <section class="education-card"><div class="education-section-head"><div><p class="eyebrow">RECENT WORKS</p><h3>成长作品</h3><p>{{ state.works.loaded ? `共 ${workTotal} 个作品，展示最近更新的 4 个。` : '正在读取作品记录。' }}</p></div><RouterLink to="/works" class="secondary-button">作品库</RouterLink></div><div v-if="state.works.error" class="education-alert" role="alert"><span>{{ state.works.error }}</span><button :disabled="state.works.loading" @click="loadResource('works')">重试作品</button></div><div v-if="works.length" class="learning-work-grid"><RouterLink v-for="work in works" :key="work.id" :to="learningWorkPath(work)"><img v-if="work.coverUrl" v-media-src="work.coverUrl" alt="" loading="lazy" /><div v-else class="learning-course-placeholder"><AppIcon name="book" :size="26" /></div><strong>{{ work.title }}</strong><small>{{ learningWorkType(work.type) }} · {{ work.status === 'published' ? '已发布' : work.status === 'draft' ? '草稿' : work.status === 'generating' ? '生成中' : work.status === 'reviewing' ? '审核中' : work.status }}</small></RouterLink></div><div v-else-if="state.works.loading" class="education-empty" role="status">正在读取作品…</div><div v-else-if="state.works.loaded && !state.works.error" class="education-empty">还没有作品，从第一份课堂创作开始吧。</div></section>
      <section class="education-card"><div class="education-section-head"><div><p class="eyebrow">GROWTH</p><h3>成长记录</h3><p>从当前作品、点评和可学习课程记录中，看看已经完成的小目标。</p></div></div><div class="learning-growth-grid"><div :class="{ done: state.works.loaded && workTotal > 0 }"><AppIcon :name="state.works.loaded && workTotal > 0 ? 'check' : 'book'" :size="22" /><strong>完成第一份作品</strong><span>{{ !state.works.loaded ? '等待作品数据' : workTotal ? `已有 ${workTotal} 个作品` : '从第一个故事开始' }}</span></div><div :class="{ done: state.assignments.loaded && reviewedAssignments > 0 }"><AppIcon :name="reviewedAssignments ? 'check' : 'edit'" :size="22" /><strong>收到老师点评</strong><span>{{ !state.assignments.loaded ? '等待作业数据' : reviewedAssignments ? `${reviewedAssignments} 份作业已有点评` : '提交后等待老师反馈' }}</span></div><div :class="{ done: state.courses.loaded && completedLessons > 0 }"><AppIcon :name="completedLessons ? 'check' : 'calendar'" :size="22" /><strong>完成第一节课</strong><span>{{ !state.courses.loaded ? '等待课程进度' : completedLessons ? `当前课程已完成 ${completedLessons} 课时` : '选择一门课程开始学习' }}</span></div><div :class="{ done: state.published.loaded && publishedTotal > 0 }"><AppIcon :name="publishedTotal ? 'check' : 'star'" :size="22" /><strong>让作品被看见</strong><span>{{ !state.published.loaded ? '等待发布记录' : publishedTotal ? `已发布 ${publishedTotal} 个作品` : '完成作品后可申请公开发布' }}</span></div></div></section>
      <div class="education-footer-note"><AppIcon name="shield" :size="18" /><p>校本课程只对有班级权限的学生开放。完成课时不会自动发布你的作品。</p><a :href="`${SITE_BASE_URL}/edu/courses`" target="_blank" rel="noopener">浏览公开课程</a></div>
    </template>
    <CourseStudyModal :course-id="courseID" @close="closeCourse" @progress="updateProgress" />
  </div>
</template>

<style src="./education/education.css"></style>
