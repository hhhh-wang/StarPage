<script setup lang="ts">
import { computed, ref, watch } from 'vue';
import CourseCard from '~/components/CourseCard.vue';
import { useSiteApi } from '~/composables/useSiteApi';
import { courseQuery, courseParams } from '~/utils/course-query';
import type { Course } from '~/types';
const route = useRoute(), router = useRouter(), api = useSiteApi();
const filter = computed(() => courseQuery(route.query)), search = ref(filter.value.q);
const { data: courses, error, pending, refresh } = await useAsyncData('public-course-catalog', () => api.get<Course[]>('/api/public/v1/edu/courses'));
const grades = computed(() => [...new Set((courses.value || []).map(course => course.grade).filter(Boolean))]);
const categories = computed(() => [...new Set((courses.value || []).map(course => course.category).filter(Boolean))]);
const filtered = computed(() => {
  const result = (courses.value || []).filter(course => (!filter.value.grade || course.grade === filter.value.grade) && (!filter.value.category || course.category === filter.value.category) && `${course.title} ${course.summary} ${course.teacherName}`.toLowerCase().includes(filter.value.q.toLowerCase()));
  if (filter.value.sort === 'popular') result.sort((a,b) => b.studentCount - a.studentCount || a.id.localeCompare(b.id));
  if (filter.value.sort === 'rating') result.sort((a,b) => b.rating - a.rating || a.id.localeCompare(b.id));
  return result;
});
const pageCount = computed(() => Math.max(1, Math.ceil(filtered.value.length / 9)));
const visible = computed(() => filtered.value.slice((filter.value.page - 1) * 9, filter.value.page * 9));
function change(patch: Partial<typeof filter.value>) { return router.push({ query: courseParams({ ...filter.value, page: 1, ...patch }) }); }
watch(() => filter.value.q, value => { search.value = value; });
watch([pageCount, pending], () => { if (!pending.value && courses.value && filter.value.page > pageCount.value) void router.replace({ query: courseParams({ ...filter.value, page: pageCount.value }) }); });
useSeoMeta({ title: '公开课程 · 星页教育', description: '按年级、分类和关键词查找星页公开课程，阅读课时内容并记录自己的学习进度。' });
</script>
<template><div class="academy-page"><header class="academy-hero academy-hero-simple"><div><p class="public-eyebrow">PUBLIC COURSE CENTER</p><h1>选一门课程，<br /><em>开始下一次创作</em></h1><p>公开课程可直接阅读。登录后记录课时进度，学校分配的课程可在学生学习空间查看。</p></div></header><section><div class="academy-course-filters"><form @submit.prevent="change({ q: search.trim() })"><label class="site-sr-only" for="course-search">搜索课程或讲师</label><input id="course-search" v-model="search" type="search" maxlength="200" placeholder="课程、简介或讲师" @keydown.enter="($event.isComposing) && $event.preventDefault()" /><button type="submit">搜索</button></form><label>年级<select :value="filter.grade" @change="change({ grade: ($event.target as HTMLSelectElement).value })"><option value="">全部年级</option><option v-for="grade in grades" :key="grade">{{ grade }}</option></select></label><label>分类<select :value="filter.category" @change="change({ category: ($event.target as HTMLSelectElement).value })"><option value="">全部分类</option><option v-for="category in categories" :key="category">{{ category }}</option></select></label><label>排序<select :value="filter.sort" @change="change({ sort: ($event.target as HTMLSelectElement).value })"><option value="latest">最新课程</option><option value="popular">参与人数</option><option value="rating">目录评分</option></select></label></div><div class="academy-heading"><h2>课程列表 <small v-if="courses && !pending">{{ filtered.length }} 门</small></h2><button v-if="filter.q || filter.grade || filter.category" @click="search = ''; change({ q: '', grade: '', category: '' })">清除筛选</button></div><div v-if="error" class="site-error" role="alert">{{ error.message }}<button :disabled="pending" @click="refresh()">重新加载课程</button></div><div v-else-if="pending" class="academy-grid" role="status"><div v-for="i in 3" :key="i" class="public-work-skeleton" /></div><div v-else-if="visible.length" class="academy-grid"><CourseCard v-for="course in visible" :key="course.id" :course="course" :query="courseParams(filter)" /></div><div v-else class="site-empty"><h3>没有匹配的公开课程</h3><p>试试其他关键词、年级或分类。</p></div><nav v-if="!pending && !error && pageCount > 1" class="discover-pagination" aria-label="课程分页"><button :disabled="filter.page <= 1" @click="change({ page: filter.page - 1 })">上一页</button><span>{{ filter.page }} / {{ pageCount }}</span><button :disabled="filter.page >= pageCount" @click="change({ page: filter.page + 1 })">下一页</button></nav></section></div></template>
