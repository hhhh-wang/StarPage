<script setup lang="ts">
import SiteIcon from "~/components/SiteIcon.vue";
import { useSiteApi } from "~/composables/useSiteApi";
import type { Course } from "~/types";

const api = useSiteApi();
const { data: courses, pending } = await useAsyncData("edu-course-list", () => api.get<Course[]>("/api/public/v1/edu/courses"));
const grade = ref("all");
const category = ref("all");
const grades = computed(() => ["all", ...Array.from(new Set((courses.value ?? []).map((course) => course.grade)))]);
const categories = computed(() => ["all", ...Array.from(new Set((courses.value ?? []).map((course) => course.category)))]);
const filtered = computed(() => (courses.value ?? []).filter((course) => (grade.value === "all" || course.grade === grade.value) && (category.value === "all" || course.category === category.value)));
useSeoMeta({ title: "课程中心 · 星页教育", description: "星页 AIGC 创作课程：教师赋能、校本课程、跨学科项目式学习。" });
</script>

<template>
  <div class="edu-course-index">
    <section class="course-index-hero"><p class="public-eyebrow">COURSE CENTER</p><h1>给教师一套真正<br /><em>可以在课堂里使用的课程</em></h1><p>从 40 分钟的单课，到持续六周的项目。每门课都配套教案、学生任务和评价建议。</p></section>
    <section class="public-content">
      <div class="course-filter-row"><div class="public-segmented"><button v-for="item in grades" :key="item" :class="{ active: grade === item }" @click="grade = item">{{ item === "all" ? "全部年级" : item }}</button></div><label class="sort-select"><SiteIcon name="grid" :size="15" /><select v-model="category"><option v-for="item in categories" :key="item" :value="item">{{ item === "all" ? "全部类型" : item }}</option></select></label></div>
      <div v-if="pending" class="edu-course-grid"><div v-for="i in 4" :key="i" class="edu-course-card skeleton-card"><div class="skeleton edu-course-cover" /></div></div>
      <div v-else class="edu-course-grid"><NuxtLink v-for="course in filtered" :key="course.id" :to="`/edu/courses/${course.id}`" class="edu-course-card"><div class="edu-course-cover" :style="{ backgroundImage: `url(${course.coverUrl})` }"><span>{{ course.category }}</span><div class="edu-course-play"><SiteIcon name="play" :size="18" /></div></div><div class="edu-course-copy"><div class="edu-course-meta"><span>{{ course.grade }}</span><span>{{ course.lessonCount }} 课时</span><span>{{ course.durationMinutes }} 分钟</span></div><h3>{{ course.title }}</h3><p>{{ course.summary }}</p><div class="edu-course-foot"><span class="edu-course-teacher">{{ course.teacherName.slice(0, 1) }}</span><div><strong>{{ course.teacherName }}</strong><small>{{ course.teacherTitle }}</small></div><span class="edu-course-rating">★ {{ course.rating }}</span></div></div></NuxtLink></div>
    </section>
  </div>
</template>
