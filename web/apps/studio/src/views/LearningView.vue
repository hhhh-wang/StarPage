<script setup lang="ts">
import { computed, onMounted, ref } from "vue";
import { useRouter } from "vue-router";
import { formatApiError } from "@starpage/api-client";

import AppIcon from "../components/AppIcon.vue";
import { api } from "../lib/api";
import { useSessionStore } from "../stores/session";
import { useToastStore } from "../stores/toast";
import type { StudentAssignmentView, Work, WorkList } from "../types";

type Course = {
  id: string;
  title: string;
  summary: string;
  coverUrl: string;
  grade: string;
  category: string;
  lessonCount: number;
  durationMinutes: number;
  teacherName: string;
  lessons?: Array<{ id: string; title: string }>;
};

type CourseProgress = {
  courseId: string;
  completedLessonIds: string[];
  completedLessons: number;
  totalLessons: number;
  progressPercent: number;
};

const SITE_BASE_URL = (import.meta.env.VITE_SITE_BASE_URL as string | undefined) ?? "http://localhost:3000";
const router = useRouter();
const session = useSessionStore();
const toast = useToastStore();
const loading = ref(true);
const assignments = ref<StudentAssignmentView[]>([]);
const works = ref<Work[]>([]);
const courses = ref<Array<{ course: Course; progress: CourseProgress | null }>>([]);

const isStudent = computed(() => Boolean(session.user?.organizationId) && session.user?.role === "student");
const pendingAssignments = computed(() => assignments.value.filter((item) => !item.submission).length);
const reviewPending = computed(() => assignments.value.filter((item) => item.submission && item.submission.status !== "reviewed").length);
const reviewedAssignments = computed(() => assignments.value.filter((item) => item.submission?.status === "reviewed").length);
const completedLessons = computed(() => courses.value.reduce((sum, item) => sum + (item.progress?.completedLessons || 0), 0));
const publishedWorks = computed(() => works.value.filter((work) => work.status === "published").length);

async function load() {
  loading.value = true;
  try {
    const [assignmentData, workData, courseData] = await Promise.all([
      api.get<StudentAssignmentView[]>("/api/v1/me/assignments"),
      api.get<WorkList>("/api/v1/works", { pageSize: 8, sort: "updated" }),
      api.get<Course[]>("/api/public/v1/edu/courses"),
    ]);
    assignments.value = assignmentData;
    works.value = workData.items;
    const selectedCourses = courseData.slice(0, 4);
    const progress = await Promise.all(selectedCourses.map((course) =>
      api.get<CourseProgress>(`/api/v1/me/course-progress/${course.id}`).catch(() => null),
    ));
    courses.value = selectedCourses.map((course, index) => ({ course, progress: progress[index] }));
  } catch (error) {
    toast.error(formatApiError(error));
  } finally {
    loading.value = false;
  }
}

function openCourse(courseID: string) {
  window.open(`${SITE_BASE_URL.replace(/\/$/, "")}/edu/courses/${courseID}`, "_blank", "noopener");
}

function openWork(work: Work) {
  if (work.type === "book") void router.push(`/editor/${work.id}`);
  else if (work.type === "video") void router.push(`/create/video/${work.id}`);
  else if (work.type === "card") void router.push(`/cards/${work.id}`);
}

function time(value: string) {
  return new Intl.DateTimeFormat("zh-CN", { month: "short", day: "numeric" }).format(new Date(value));
}

onMounted(load);
</script>

<template>
  <div class="learning-view">
    <section class="learning-hero">
      <div>
        <p class="eyebrow">MY LEARNING SPACE</p>
        <h2>{{ session.user?.nickname || "同学" }}，<br /><em>今天继续发光。</em></h2>
        <p>作业、课程进度、作品和成长记录都在这里。每一次完成都会被保存。</p>
        <div class="learning-hero-actions">
          <button class="primary-button" @click="router.push('/assignments')"><AppIcon name="calendar" :size="16" /> 查看作业</button>
          <button class="secondary-button" @click="router.push('/works')"><AppIcon name="book" :size="16" /> 我的作品</button>
        </div>
      </div>
      <div class="learning-orbit">
        <span class="learning-orbit-core">{{ session.initial }}</span>
        <span class="learning-orbit-star star-a">✦</span><span class="learning-orbit-star star-b">✧</span>
        <div><strong>{{ completedLessons }}</strong><small>课时完成</small></div>
      </div>
    </section>

    <div v-if="loading" class="learning-grid"><div v-for="index in 4" :key="index" class="learning-card skeleton-card"><div class="skeleton" /></div></div>
    <div v-else-if="!isStudent" class="empty-state">
      <span class="empty-orb"><AppIcon name="users" :size="23" /></span>
      <strong>学习空间面向机构学生</strong>
      <p>当前账号未绑定学校学生身份。你仍可以继续使用作品、AI 工具和素材库。</p>
      <button class="primary-button" @click="router.push('/works')">返回作品</button>
    </div>
    <template v-else>
      <div class="learning-stats">
        <div><span class="learning-stat-icon amber"><AppIcon name="calendar" :size="18" /></span><strong>{{ pendingAssignments }}</strong><small>待提交作业</small></div>
        <div><span class="learning-stat-icon violet"><AppIcon name="clock" :size="18" /></span><strong>{{ reviewPending }}</strong><small>等待点评</small></div>
        <div><span class="learning-stat-icon green"><AppIcon name="check" :size="18" /></span><strong>{{ reviewedAssignments }}</strong><small>已点评</small></div>
        <div><span class="learning-stat-icon blue"><AppIcon name="book" :size="18" /></span><strong>{{ publishedWorks }}</strong><small>已发布作品</small></div>
      </div>

      <div class="learning-main-grid">
        <section class="learning-card">
          <div class="learning-card-head"><div><p class="eyebrow">ASSIGNMENTS</p><h3>最近作业</h3></div><RouterLink to="/assignments">全部作业</RouterLink></div>
          <div v-if="assignments.length" class="learning-assignment-list">
            <button v-for="item in assignments.slice(0, 3)" :key="item.assignment.id" @click="router.push('/assignments')">
              <span class="learning-assignment-date">{{ time(item.assignment.dueAt) }}</span>
              <div><strong>{{ item.assignment.title }}</strong><small>{{ item.assignment.description }}</small></div>
              <span class="badge" :class="item.submission?.status === 'reviewed' ? 'published' : item.submission ? 'pending' : 'draft'">{{ item.submission?.status === "reviewed" ? "已点评" : item.submission ? "待点评" : "待提交" }}</span>
            </button>
          </div>
          <div v-else class="small-empty">老师还没有发布作业。</div>
        </section>

        <section class="learning-card">
          <div class="learning-card-head"><div><p class="eyebrow">COURSES</p><h3>课程进度</h3></div><span class="learning-course-total">{{ completedLessons }} 课时</span></div>
          <div v-if="courses.length" class="learning-course-list">
            <article v-for="item in courses" :key="item.course.id">
              <div class="learning-course-cover" :style="{ backgroundImage: `url(${item.course.coverUrl})` }" />
              <div><strong>{{ item.course.title }}</strong><small>{{ item.course.grade }} · {{ item.course.lessonCount }} 课时</small><span class="learning-progress"><i :style="{ width: `${item.progress?.progressPercent || 0}%` }" /></span></div>
              <button @click="openCourse(item.course.id)">{{ item.progress?.progressPercent ? "继续" : "开始" }}</button>
            </article>
          </div>
          <div v-else class="small-empty">暂无公开课程。</div>
        </section>

        <section class="learning-card">
          <div class="learning-card-head"><div><p class="eyebrow">RECENT WORKS</p><h3>成长作品</h3></div><RouterLink to="/works">作品库</RouterLink></div>
          <div v-if="works.length" class="learning-work-grid">
            <button v-for="work in works.slice(0, 4)" :key="work.id" @click="openWork(work)">
              <span :style="{ backgroundImage: `url(${work.coverUrl})` }" /><strong>{{ work.title }}</strong><small>{{ work.pageCount }} 页 · {{ work.status === "published" ? "已发布" : "草稿" }}</small>
            </button>
          </div>
          <div v-else class="small-empty">还没有作品，去完成第一份作业吧。</div>
        </section>

        <section class="learning-card learning-growth">
          <div class="learning-card-head"><div><p class="eyebrow">GROWTH</p><h3>成长记录</h3></div><span>持续积累</span></div>
          <div class="growth-steps">
            <div :class="{ done: works.length > 0 }"><span>01</span><div><strong>完成第一份作品</strong><small>{{ works.length ? `已有 ${works.length} 个作品` : "从一个小故事开始" }}</small></div></div>
            <div :class="{ done: reviewedAssignments > 0 }"><span>02</span><div><strong>收到第一次点评</strong><small>{{ reviewedAssignments ? `已完成 ${reviewedAssignments} 次点评` : "提交作业后等待老师" }}</small></div></div>
            <div :class="{ done: completedLessons > 0 }"><span>03</span><div><strong>完成第一节课</strong><small>{{ completedLessons ? `累计 ${completedLessons} 个课时` : "选择课程继续学习" }}</small></div></div>
            <div :class="{ done: publishedWorks > 0 }"><span>04</span><div><strong>让作品被看见</strong><small>{{ publishedWorks ? `已发布 ${publishedWorks} 个作品` : "经审核后展示到广场" }}</small></div></div>
          </div>
        </section>
      </div>
    </template>
  </div>
</template>

<style scoped>
.learning-view { display: grid; gap: 18px; }
.learning-hero { position: relative; display: flex; justify-content: space-between; gap: 24px; overflow: hidden; padding: 28px 32px; border-radius: 18px; color: #fff; background: radial-gradient(circle at 86% 20%,rgba(255,219,157,.32),transparent 36%),linear-gradient(125deg,#3f2a5f,#7c5aa7 55%,#bd806d); }
.learning-hero h2 { margin: 9px 0 8px; font-family: var(--display); font-size: clamp(27px,3vw,43px); font-weight: 500; line-height: 1.16; }
.learning-hero h2 em { color: #ffe1b7; font-style: normal; }
.learning-hero > div > p:not(.eyebrow) { max-width: 530px; margin: 0; color: rgba(255,255,255,.68); font-size: 9px; line-height: 1.7; }
.learning-hero .eyebrow { color: #e7d9ff; }
.learning-hero-actions { display: flex; gap: 8px; margin-top: 18px; }
.learning-hero-actions .secondary-button { color: #fff; border-color: rgba(255,255,255,.25); background: rgba(255,255,255,.1); }
.learning-orbit { position: relative; width: 180px; min-width: 150px; display: grid; place-items: center; }
.learning-orbit::before { content: ""; position: absolute; inset: 8px; border: 1px solid rgba(255,255,255,.18); border-radius: 50%; }
.learning-orbit-core { width: 84px; height: 84px; display: grid; place-items: center; border: 1px solid rgba(255,255,255,.4); border-radius: 50%; background: rgba(255,255,255,.16); font-family: var(--display); font-size: 35px; }
.learning-orbit > div { position: absolute; right: 0; bottom: 10px; display: grid; padding: 8px 10px; border-radius: 9px; background: rgba(42,27,62,.6); backdrop-filter: blur(8px); }
.learning-orbit > div strong { font-size: 18px; }
.learning-orbit > div small { color: rgba(255,255,255,.65); font-size: 6px; }
.learning-orbit-star { position: absolute; color: #ffe1b7; }
.star-a { left: 7px; top: 20px; font-size: 18px; }
.star-b { right: 10px; top: 4px; font-size: 24px; }
.learning-grid { display: grid; grid-template-columns: repeat(2,1fr); gap: 12px; }
.learning-card.skeleton-card { min-height: 240px; }
.learning-stats { display: grid; grid-template-columns: repeat(4,1fr); gap: 10px; }
.learning-stats > div { display: grid; grid-template-columns: auto 1fr; align-items: center; gap: 0 9px; padding: 13px 14px; border: 1px solid var(--line); border-radius: 12px; background: var(--surface); }
.learning-stats strong { align-self: end; font-family: var(--display); font-size: 24px; font-weight: 600; }
.learning-stats small { color: var(--muted); font-size: 7px; }
.learning-stat-icon { width: 34px; height: 34px; grid-row: span 2; display: grid; place-items: center; border-radius: 10px; }
.learning-stat-icon.amber { color: #9a6e31; background: #f8eeda; }
.learning-stat-icon.violet { color: var(--violet); background: var(--violet-soft); }
.learning-stat-icon.green { color: #377153; background: #e4f0e8; }
.learning-stat-icon.blue { color: #3c6e8e; background: #e4f0f6; }
.learning-main-grid { display: grid; grid-template-columns: repeat(2,minmax(0,1fr)); gap: 12px; }
.learning-card { min-width: 0; padding: 16px; border: 1px solid var(--line); border-radius: 13px; background: var(--surface); }
.learning-card-head { display: flex; align-items: flex-start; justify-content: space-between; gap: 10px; margin-bottom: 12px; }
.learning-card-head h3 { margin: 3px 0 0; font-family: var(--display); font-size: 18px; font-weight: 600; }
.learning-card-head a, .learning-card-head > span { color: var(--violet); font-size: 7px; text-decoration: none; }
.learning-card-head > span { color: var(--muted); }
.learning-assignment-list { display: grid; }
.learning-assignment-list button { display: grid; grid-template-columns: 62px minmax(0,1fr) auto; align-items: center; gap: 9px; padding: 9px 0; border: 0; border-top: 1px solid var(--line); background: transparent; text-align: left; cursor: pointer; }
.learning-assignment-list button:first-child { border-top: 0; }
.learning-assignment-date { color: var(--rose); font-family: var(--display); font-size: 9px; }
.learning-assignment-list button > div { display: grid; gap: 2px; min-width: 0; }
.learning-assignment-list strong { overflow: hidden; font-size: 8px; text-overflow: ellipsis; white-space: nowrap; }
.learning-assignment-list small { overflow: hidden; color: var(--muted); font-size: 7px; text-overflow: ellipsis; white-space: nowrap; }
.learning-course-list { display: grid; gap: 7px; }
.learning-course-list article { display: grid; grid-template-columns: 54px minmax(0,1fr) auto; align-items: center; gap: 9px; padding: 7px; border-radius: 8px; background: #faf8fc; }
.learning-course-cover { width: 54px; height: 40px; border-radius: 6px; background-position: center; background-size: cover; }
.learning-course-list article > div:nth-child(2) { display: grid; gap: 3px; min-width: 0; }
.learning-course-list strong { overflow: hidden; font-size: 8px; text-overflow: ellipsis; white-space: nowrap; }
.learning-course-list small { color: var(--muted); font-size: 6px; }
.learning-progress { height: 3px; overflow: hidden; border-radius: 999px; background: #ece6f2; }
.learning-progress i { display: block; height: 100%; border-radius: inherit; background: var(--violet); }
.learning-course-list button { padding: 5px 7px; border: 1px solid #d9ccef; border-radius: 999px; color: var(--violet); background: #fff; font-size: 7px; cursor: pointer; }
.learning-work-grid { display: grid; grid-template-columns: repeat(4,minmax(0,1fr)); gap: 7px; }
.learning-work-grid button { display: grid; gap: 4px; padding: 0; border: 0; background: transparent; text-align: left; cursor: pointer; }
.learning-work-grid button > span { aspect-ratio: 4/3; border-radius: 7px; background-position: center; background-size: cover; }
.learning-work-grid strong { overflow: hidden; font-size: 7px; text-overflow: ellipsis; white-space: nowrap; }
.learning-work-grid small { color: var(--muted); font-size: 6px; }
.growth-steps { display: grid; gap: 7px; }
.growth-steps > div { display: flex; align-items: center; gap: 9px; padding: 7px 8px; border-radius: 8px; color: var(--muted); background: #faf8fb; }
.growth-steps > div > span { width: 25px; height: 25px; display: grid; place-items: center; border-radius: 50%; color: var(--muted); background: #eeeaf2; font-family: var(--display); font-size: 8px; }
.growth-steps > div > div { display: grid; gap: 2px; }
.growth-steps strong { color: var(--ink); font-size: 7px; }
.growth-steps small { font-size: 6px; }
.growth-steps > div.done { color: #397657; background: #eef7f1; }
.growth-steps > div.done > span { color: #397657; background: #dcefe3; }
@media (max-width: 980px) { .learning-stats { grid-template-columns: repeat(2,1fr); } .learning-main-grid { grid-template-columns: 1fr; } }
@media (max-width: 640px) { .learning-hero { padding: 22px; } .learning-orbit { display: none; } .learning-work-grid { grid-template-columns: repeat(2,1fr); } }
</style>
