<script setup lang="ts">
import { ref, watch } from 'vue';
import SiteIcon from './SiteIcon.vue';
import type { Course } from '~/types';
const props = defineProps<{ course: Course; query?: Record<string,string> }>();
const failed = ref(false);
watch(() => props.course.coverUrl, () => { failed.value = false; });
</script>
<template><NuxtLink class="academy-course-card" :to="{ path: `/edu/courses/${encodeURIComponent(course.id)}`, query }"><img v-if="course.coverUrl && !failed" v-media-src="course.coverUrl" alt="" loading="lazy" @error="failed = true" /><div v-else class="academy-cover-placeholder"><SiteIcon name="book" :size="40" /></div><div><span class="academy-tag">{{ course.category || '创作课程' }}{{ course.grade ? ' · ' + course.grade : '' }}</span><h3>{{ course.title }}</h3><p>{{ course.summary }}</p><small>{{ course.lessonCount }} 课时 · {{ course.durationMinutes > 0 ? course.durationMinutes + ' 分钟' : '时长待补充' }}</small><strong>{{ course.teacherName || '讲师信息待补充' }}</strong><span class="academy-course-read">查看课程与课时 <SiteIcon name="arrow-right" :size="18" /></span></div></NuxtLink></template>
