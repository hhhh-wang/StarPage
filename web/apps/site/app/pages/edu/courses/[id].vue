<script setup lang="ts">
import { formatApiError } from "@starpage/api-client";

import SiteIcon from "~/components/SiteIcon.vue";
import { requireSiteAuth, useSiteApi, useSiteAuth } from "~/composables/useSiteApi";
import type { Course, CourseLearningProgress } from "~/types";

const route = useRoute();
const api = useSiteApi();
const auth = useSiteAuth();
const toast = useSiteToast();
const openLesson = ref(0);
const progress = ref<CourseLearningProgress | null>(null);
const progressLoading = ref(false);
const savingLessonID = ref("");
const { data: course, error } = await useAsyncData(`edu-course-${route.params.id}`, () =>
  api.get<Course>(`/api/public/v1/edu/courses/${String(route.params.id)}`),
);

async function loadProgress() {
  if (!auth.user.value) return;
  progressLoading.value = true;
  try {
    progress.value = await api.get<CourseLearningProgress>(`/api/v1/me/course-progress/${String(route.params.id)}`);
  } catch {
    progress.value = null;
  } finally {
    progressLoading.value = false;
  }
}

async function toggleLesson(lessonID: string) {
  if (!await requireSiteAuth(`/edu/courses/${String(route.params.id)}`)) return;
  if (!progress.value) await loadProgress();
  const completed = progress.value?.completedLessonIds.includes(lessonID) || false;
  savingLessonID.value = lessonID;
  try {
    progress.value = completed
      ? await api.delete<CourseLearningProgress>(`/api/v1/me/course-progress/${String(route.params.id)}/lessons/${lessonID}/complete`)
      : await api.post<CourseLearningProgress>(`/api/v1/me/course-progress/${String(route.params.id)}/lessons/${lessonID}/complete`);
    toast.success(completed ? "已取消该课时的完成标记" : "课时已完成，学习进度已保存");
  } catch (error) {
    toast.error(formatApiError(error));
  } finally {
    savingLessonID.value = "";
  }
}

useSeoMeta({
  title: computed(() => `${course.value?.title || "课程"} · 星页教育`),
  description: computed(() => course.value?.summary || ""),
  ogImage: computed(() => course.value?.coverUrl || ""),
});

onMounted(async () => {
  await auth.load();
  await loadProgress();
});
</script>

<template>
  <div v-if="error" class="public-empty page-padding"><SiteIcon name="graduation" :size="28" /><strong>课程不存在</strong><NuxtLink class="public-primary-cta" to="/edu">返回教育首页</NuxtLink></div>
  <div v-else-if="course" class="course-detail-page">
    <section class="course-detail-hero"><div class="course-detail-copy"><div class="article-breadcrumb"><NuxtLink to="/edu">AIGC 教育</NuxtLink><SiteIcon name="chevron-right" :size="13" /><NuxtLink to="/edu/courses">课程</NuxtLink><SiteIcon name="chevron-right" :size="13" /><span>{{ course.category }}</span></div><span class="course-category">{{ course.category }} · {{ course.level }}</span><h1>{{ course.title }}</h1><p>{{ course.summary }}</p><div class="course-facts"><span><SiteIcon name="graduation" :size="15" /> {{ course.grade }}</span><span><SiteIcon name="book" :size="15" /> {{ course.lessonCount }} 课时</span><span><SiteIcon name="clock" :size="15" /> {{ course.durationMinutes }} 分钟</span><span><SiteIcon name="star" :size="15" /> {{ course.rating }} 分</span></div><div class="course-teacher"><span>{{ course.teacherName.slice(0, 1) }}</span><div><strong>{{ course.teacherName }}</strong><small>{{ course.teacherTitle }}</small></div><span>{{ course.studentCount }} 名学生参与</span></div></div><div class="course-detail-cover" :style="{ backgroundImage: `url(${course.coverUrl})` }"><span class="course-cover-play"><SiteIcon name="play" :size="24" /></span><small>课程导览 · 2 分钟</small></div></section>
    <div class="public-content course-detail-body">
      <main><div class="course-description"><p class="public-eyebrow">ABOUT THIS COURSE</p><h2>课程介绍</h2><p>这门课程以真实的地方文化为起点，把观察、采访、写作、视觉叙事和数字出版串成一个完整项目。学生会在教师引导下使用 AI 辅助，但故事中的观察、判断与表达始终由学生完成。</p></div><div class="course-lessons"><div class="course-learning-head"><h2>课程目录</h2><div v-if="auth.user.value" class="course-progress-summary"><span>{{ progressLoading ? "正在读取进度" : `${progress?.completedLessons || 0} / ${progress?.totalLessons || course.lessonCount} 已完成` }}</span><i><b :style="{ width: `${progress?.progressPercent || 0}%` }" /></i></div><NuxtLink v-else class="course-login-progress" to="/login">登录后记录学习进度 <SiteIcon name="arrow-right" :size="14" /></NuxtLink></div><article v-for="(lesson, index) in course.lessons" :key="lesson.id" class="course-lesson-row" :class="{ open: openLesson === index, completed: progress?.completedLessonIds.includes(lesson.id) }"><button class="course-lesson-toggle" @click="openLesson = openLesson === index ? -1 : index"><span class="lesson-number">{{ String(index + 1).padStart(2, "0") }}</span><div><strong>{{ lesson.title }}</strong><small>{{ lesson.summary }} · {{ lesson.durationMinutes }} 分钟 <span v-if="progress?.completedLessonIds.includes(lesson.id)" class="course-completed-chip">已完成</span></small></div><SiteIcon :name="openLesson === index ? 'close' : 'plus'" :size="17" /></button><div v-if="openLesson === index" class="course-lesson-detail"><video v-if="lesson.videoUrl" :src="lesson.videoUrl" controls playsinline preload="metadata" /><p>{{ lesson.content }}</p><button class="course-lesson-complete" :class="{ done: progress?.completedLessonIds.includes(lesson.id) }" :disabled="savingLessonID === lesson.id" @click="toggleLesson(lesson.id)"><SiteIcon :name="progress?.completedLessonIds.includes(lesson.id) ? 'check' : 'play'" :size="15" />{{ savingLessonID === lesson.id ? "保存中…" : progress?.completedLessonIds.includes(lesson.id) ? "取消完成标记" : "标记本课时已完成" }}</button></div></article></div></main>
      <aside><div class="course-side-card"><span class="course-side-icon"><SiteIcon name="graduation" :size="21" /></span><h3>为课堂准备好的一切</h3><ul><li>教师教案与课堂提示</li><li>学生观察卡与创作模板</li><li>评价量规与作品展映流程</li><li>学校租户与账号管理</li></ul><a href="/edu#consult" class="membership-cta featured">申请课程试用</a></div><div class="course-side-note"><SiteIcon name="shield" :size="16" /><p>课程内容与示例均使用星页自有素材。学生数据在租户内隔离，未经监护人授权不会公开展示。</p></div></aside>
    </div>
  </div>
</template>
