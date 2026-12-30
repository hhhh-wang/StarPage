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
const filteredCourses = computed(() => {
  const keyword = courseQuery.value.trim().toLowerCase();
  return courses.value.filter(({ course, classNames, assigned, progress }) => {
    const searchable = [course.title, course.summary, course.teacherName, ...classNames].join(" ");
    if (keyword && !searchable.toLowerCase().includes(keyword)) return false;
    if (courseFilter.value === "assigned") return assigned;
    return courseFilter.value === "all" || courseState(progress) === courseFilter.value;
  });
});
const coursePages = computed(() => Math.max(1, Math.ceil(filteredCourses.value.length / 6)));
const courseStates = {
  empty: { label: "暂无课时", action: "查看课程" },
  new: { label: "未开始", action: "查看课程" },
  started: { label: "学习中", action: "继续学习" },
  completed: { label: "已完成", action: "复习课程" },
};
const visibleCourses = computed(() => {
  const start = (coursePage.value - 1) * 6;
  return filteredCourses.value.slice(start, start + 6).map(item => {
    const status = courseState(item.progress);
    return { ...item, status, ...courseStates[status] };
  });
});
const workStatuses: Record<string, string> = {
  draft: "草稿", generating: "生成中", pending: "审核中", reviewing: "审核中",
  published: "已发布", rejected: "需修改", archived: "已归档",
};
const milestones = computed(() => [
  { key: "works", icon: "book", title: "完成第一份作品", count: workTotal.value, note: `已有 ${workTotal.value} 个作品`, prompt: "从第一个故事开始" },
  { key: "assignments", icon: "edit", title: "收到老师点评", count: reviewedAssignments.value, note: `${reviewedAssignments.value} 份作业已有点评`, prompt: "提交后等待老师反馈" },
  { key: "courses", icon: "calendar", title: "完成第一节课", count: completedLessons.value, note: `已完成 ${completedLessons.value} 课时`, prompt: "选择一门课程开始学习" },
  { key: "published", icon: "star", title: "让作品被看见", count: publishedTotal.value, note: `已发布 ${publishedTotal.value} 个作品`, prompt: "完成作品后可申请公开发布" },
] as const);
const now = ref(Date.now());
const clock = window.setInterval(() => { now.value = Date.now(); }, 60000);
let disposed = false;

function courseState(progress: CourseLearningProgress): keyof typeof courseStates {
  if (!progress.totalLessons) return "empty";
  if (!progress.completedLessons) return "new";
  return progress.completedLessons === progress.totalLessons ? "completed" : "started";
}

function clearCourseFilters() {
  courseQuery.value = "";
  courseFilter.value = "all";
}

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
watch([() => session.user?.id, () => session.user?.organizationId, () => session.user?.role], () => {
  resources.forEach(key => { versions[key]++; state[key] = { loading: false, loaded: false, error: "" }; });
  assignments.value = []; courses.value = []; works.value = [];
  workTotal.value = 0; publishedTotal.value = 0; coursePage.value = 1;
  clearCourseFilters();
  if (isStudent.value) void load();
}, { immediate: true });
onBeforeUnmount(() => {
  disposed = true;
  window.clearInterval(clock);
  resources.forEach(key => versions[key]++);
});
</script>

<template>
  <div class="learning-view education-view">
    <div class="learning-overview">
      <header class="learning-hero">
        <div v-if="isStudent" class="learning-intro">
          <h2>{{ session.user?.nickname || '同学' }}，继续今天的学习</h2>
          <div class="learning-hero-progress" :aria-busy="state.courses.loading">
            <template v-if="state.courses.loaded && totalLessons">
              <div class="learning-progress-caption">
                <span>已完成课时</span>
                <strong>{{ completedLessons }} <small>/ {{ totalLessons }}</small></strong>
              </div>
              <progress :value="completedLessons" :max="totalLessons" aria-label="全部可学习课程的完成进度" />
            </template>
            <span v-else-if="state.courses.loading" role="status">正在读取学习进度…</span>
            <span v-else-if="state.courses.loaded">暂无可学习课时</span>
            <span v-if="state.courses.error">进度更新失败，请在课程区重试。</span>
          </div>
          <div class="education-actions">
            <RouterLink class="primary-button" to="/assignments"><AppIcon name="edit" :size="18" />查看作业</RouterLink>
            <RouterLink class="secondary-button" to="/works">我的作品</RouterLink>
          </div>
        </div>
        <div v-else class="learning-intro">
          <h2>学习空间面向机构学生</h2>
          <p>当前账号没有学校学生身份。已加入学校的同学可联系老师核对账号与班级。</p>
          <div class="education-actions">
            <RouterLink class="primary-button" to="/works">返回作品</RouterLink>
            <a class="secondary-button" :href="`${SITE_BASE_URL}/edu/courses`" target="_blank" rel="noopener">浏览公开课程</a>
          </div>
        </div>
        <div class="education-scene" aria-hidden="true"></div>
      </header>

      <div v-if="isStudent" class="education-stats">
        <div><AppIcon name="edit" /><span>待提交作业</span><strong>{{ state.assignments.loaded ? pendingAssignments.length : '—' }}</strong></div>
        <div><AppIcon name="clock" /><span>等待点评</span><strong>{{ state.assignments.loaded ? waitingAssignments : '—' }}</strong></div>
        <div><AppIcon name="check" /><span>已获点评</span><strong>{{ state.assignments.loaded ? reviewedAssignments : '—' }}</strong></div>
        <div>
          <AppIcon name="book" /><span>已发布作品</span>
          <strong>{{ state.published.loaded ? publishedTotal : '—' }}</strong>
          <button v-if="state.published.error" class="text-button" :disabled="state.published.loading" @click="loadResource('published')">读取失败，重试</button>
        </div>
      </div>
    </div>

    <template v-if="isStudent">
      <div class="learning-board">
        <section class="education-card learning-courses" aria-labelledby="learning-courses-title">
          <div class="education-section-head">
            <h3 id="learning-courses-title">我的课程</h3>
            <button class="text-button" :disabled="state.courses.loading || !!courseID" @click="loadResource('courses')">
              <AppIcon name="refresh" :size="16" />{{ state.courses.loading ? '刷新中…' : '刷新进度' }}
            </button>
          </div>
          <div v-if="courses.length" class="education-filters">
            <label>搜索课程<input v-model="courseQuery" type="search" placeholder="课程、讲师或班级" /></label>
            <label>学习状态
              <select v-model="courseFilter">
                <option value="all">全部课程</option>
                <option value="assigned">班级分配</option>
                <option value="new">未开始</option>
                <option value="started">学习中</option>
                <option value="completed">已完成</option>
              </select>
            </label>
            <span role="status">{{ filteredCourses.length }} 门课程</span>
          </div>
          <div v-if="state.courses.error" class="education-alert" role="alert">
            <span>{{ state.courses.error }}</span>
            <button :disabled="state.courses.loading" @click="loadResource('courses')">重试课程</button>
          </div>
          <div v-if="state.courses.loading && !state.courses.loaded" class="education-empty" role="status">正在加载课程和进度…</div>
          <div v-else-if="visibleCourses.length" class="learning-course-grid">
            <article v-for="item in visibleCourses" :key="item.course.id" class="learning-course-copy">
              <div class="learning-course-placeholder">
                <AppIcon name="book" :size="32" />
                <img v-if="item.course.coverUrl" v-media-src="item.course.coverUrl" alt="" loading="lazy" />
              </div>
              <div class="learning-course-details">
                <div class="learning-course-source">
                  <span class="education-meta">
                    {{ item.assigned ? '班级课程' : '公开课程' }}<template v-if="item.assigned && item.classNames.length"> · {{ item.classNames.join('、') }}</template>
                  </span>
                  <span class="education-status" :class="item.status">{{ item.label }}</span>
                </div>
                <h4>{{ item.course.title }}</h4>
                <p v-if="item.course.summary">{{ item.course.summary }}</p>
                <small>{{ item.course.teacherName || '讲师待补充' }} · {{ item.progress.totalLessons }} 课时</small>
                <div v-if="item.progress.totalLessons" class="learning-course-progress">
                  <progress :value="item.progress.completedLessons" :max="item.progress.totalLessons" :aria-label="item.course.title + '完成进度'" />
                  <span>{{ item.progress.completedLessons }} / {{ item.progress.totalLessons }}</span>
                </div>
                <RouterLink
                  class="secondary-button"
                  :to="{ query: { ...route.query, course: item.course.id } }"
                  :aria-label="item.action + '《' + item.course.title + '》'"
                >
                  {{ item.action }}<AppIcon name="chevron-right" :size="16" />
                </RouterLink>
              </div>
            </article>
          </div>
          <div v-else-if="state.courses.loaded && !state.courses.error" class="education-empty">
            <AppIcon name="book" :size="28" />
            <template v-if="courses.length">
              <p>没有符合条件的课程，请调整筛选。</p>
              <button class="secondary-button" @click="clearCourseFilters">清除筛选</button>
            </template>
            <p v-else>目前没有可学习课程，请联系老师分配课程。</p>
          </div>
          <nav v-if="coursePages > 1" class="education-pagination" aria-label="课程分页">
            <button class="secondary-button" :disabled="coursePage <= 1" @click="coursePage--">上一页</button>
            <span role="status">{{ coursePage }} / {{ coursePages }}</span>
            <button class="secondary-button" :disabled="coursePage >= coursePages" @click="coursePage++">下一页</button>
          </nav>
        </section>

        <div class="learning-side">
          <section class="education-card" aria-labelledby="learning-assignments-title">
            <div class="education-section-head">
              <h3 id="learning-assignments-title">最近作业</h3>
              <RouterLink to="/assignments" class="text-button">全部作业<AppIcon name="chevron-right" :size="16" /></RouterLink>
            </div>
            <div v-if="state.assignments.error" class="education-alert" role="alert">
              <span>{{ state.assignments.error }}</span>
              <button :disabled="state.assignments.loading" @click="loadResource('assignments')">重试作业</button>
            </div>
            <div v-if="state.assignments.loading && !state.assignments.loaded" class="education-empty" role="status">正在加载作业…</div>
            <div v-else-if="nearestAssignments.length" class="learning-assignment-list">
              <RouterLink
                v-for="item in nearestAssignments"
                :key="item.assignment.id"
                :to="{ path: '/assignments', query: { assignment: item.assignment.id } }"
              >
                <div class="assignment-card-head">
                  <strong>{{ item.assignment.title }}</strong>
                  <span class="education-status" :class="assignmentStatus(item, now)">{{ assignmentLabel(item, now) }}</span>
                </div>
                <span class="education-meta">{{ item.className || '班级作业' }}{{ item.courseTitle ? ' · ' + item.courseTitle : '' }}</span>
                <span class="assignment-due"><AppIcon name="calendar" :size="15" />截止 {{ educationDate(item.assignment.dueAt) }}</span>
              </RouterLink>
            </div>
            <div v-else-if="state.assignments.loaded && !state.assignments.error" class="education-empty">
              <AppIcon name="edit" :size="28" /><p>老师还没有向你的班级发布作业。</p>
            </div>
          </section>

          <section class="education-card learning-growth" aria-labelledby="learning-growth-title">
            <div class="education-section-head"><h3 id="learning-growth-title">成长记录</h3></div>
            <div class="learning-growth-grid">
              <div v-for="item in milestones" :key="item.key" :class="{ done: state[item.key].loaded && item.count > 0 }">
                <AppIcon :name="item.count ? 'check' : item.icon" :size="18" />
                <strong>{{ item.title }}</strong>
                <span v-if="state[item.key].loaded">{{ item.count ? item.note : item.prompt }}</span>
                <span v-else>{{ state[item.key].error ? '记录暂不可用' : '正在读取…' }}</span>
              </div>
            </div>
          </section>
        </div>

        <section class="education-card learning-works" aria-labelledby="learning-works-title">
          <div class="education-section-head">
            <div>
              <h3 id="learning-works-title">成长作品</h3>
              <p v-if="state.works.loaded">共 {{ workTotal }} 个作品<template v-if="works.length && workTotal > works.length">，展示最近更新的 {{ works.length }} 个</template></p>
            </div>
            <RouterLink to="/works" class="text-button">作品库<AppIcon name="chevron-right" :size="16" /></RouterLink>
          </div>
          <div v-if="state.works.error" class="education-alert" role="alert">
            <span>{{ state.works.error }}</span>
            <button :disabled="state.works.loading" @click="loadResource('works')">重试作品</button>
          </div>
          <div v-if="works.length" class="learning-work-grid">
            <RouterLink v-for="work in works" :key="work.id" :to="learningWorkPath(work)">
              <div class="learning-course-placeholder">
                <AppIcon name="book" :size="26" />
                <img v-if="work.coverUrl" v-media-src="work.coverUrl" alt="" loading="lazy" />
              </div>
              <strong>{{ work.title }}</strong>
              <small>{{ learningWorkType(work.type) }} · {{ workStatuses[work.status] || work.status }}</small>
            </RouterLink>
          </div>
          <div v-else-if="state.works.loading" class="education-empty" role="status">正在读取作品…</div>
          <div v-else-if="state.works.loaded && !state.works.error" class="education-empty">
            <AppIcon name="book" :size="28" /><p>还没有作品，从第一份课堂创作开始吧。</p>
          </div>
        </section>
      </div>

      <div class="education-footer-note">
        <AppIcon name="shield" :size="18" />
        <p>校本课程只对有班级权限的学生开放。完成课时不会自动发布你的作品。</p>
        <a :href="`${SITE_BASE_URL}/edu/courses`" target="_blank" rel="noopener">浏览公开课程<AppIcon name="external" :size="15" /></a>
      </div>
      <CourseStudyModal
        :key="`${session.user?.organizationId}-${session.user?.id}`"
        :course-id="courseID"
        @close="closeCourse"
        @progress="updateProgress"
      />
    </template>
  </div>
</template>

<style src="./education/education.css"></style>
