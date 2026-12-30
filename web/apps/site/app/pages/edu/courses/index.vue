<script setup lang="ts">
import { computed, nextTick, onMounted, ref, watch } from 'vue';
import CourseCard from '~/components/CourseCard.vue';
import SiteIcon from '~/components/SiteIcon.vue';
import { useSiteApi } from '~/composables/useSiteApi';
import { courseParams, courseQuery } from '~/utils/course-query';
import { studioLink } from '~/utils/public-navigation';
import type { Course } from '~/types';

const route = useRoute();
const router = useRouter();
const api = useSiteApi();
const studioBase = String(useRuntimeConfig().public.studioBase);
const filter = computed(() => courseQuery(route.query));
const hasFilters = computed(() => !!(filter.value.q || filter.value.grade || filter.value.category));
const search = ref(filter.value.q);
const resultHeading = ref<HTMLElement>();
const { data: courses, error, pending, refresh } = await useAsyncData(
  'public-course-catalog',
  () => api.get<Course[]>('/api/public/v1/edu/courses'),
);
const grades = computed(() => [...new Set((courses.value ?? []).map(course => course.grade).filter(Boolean))]);
const categories = computed(() => [...new Set((courses.value ?? []).map(course => course.category).filter(Boolean))]);
const filtered = computed(() => {
  const { grade, category, q, sort } = filter.value;
  const keyword = q.toLowerCase();
  const result = (courses.value ?? []).filter(course =>
    (!grade || course.grade === grade) &&
    (!category || course.category === category) &&
    `${course.title} ${course.summary} ${course.teacherName}`.toLowerCase().includes(keyword),
  );
  if (sort === 'popular') result.sort((a, b) => b.studentCount - a.studentCount || a.id.localeCompare(b.id));
  if (sort === 'rating') result.sort((a, b) => b.rating - a.rating || a.id.localeCompare(b.id));
  return result;
});

const pageSize = 9;
const pageCount = computed(() => Math.max(1, Math.ceil(filtered.value.length / pageSize)));
const currentPage = computed(() => Math.min(filter.value.page, pageCount.value));
const visible = computed(() => filtered.value.slice((currentPage.value - 1) * pageSize, currentPage.value * pageSize));

function change(patch: Partial<typeof filter.value>) {
  return router.push({ query: courseParams({ ...filter.value, page: 1, ...patch }) });
}

function clearFilters() {
  search.value = '';
  return change({ q: '', grade: '', category: '' });
}

async function goToPage(page: number) {
  await change({ page });
  await nextTick();
  resultHeading.value?.focus({ preventScroll: true });
  resultHeading.value?.scrollIntoView({ block: 'start' });
}

function normalizePage() {
  if (!pending.value && !error.value && courses.value && filter.value.page !== currentPage.value) {
    void router.replace({ query: courseParams({ ...filter.value, page: currentPage.value }) });
  }
}

watch(() => filter.value.q, value => { search.value = value; });
watch([pageCount, pending, () => filter.value.page], normalizePage);
onMounted(normalizePage);
useSeoMeta({
  title: '公开课程 · 星页教育',
  description: '按年级、分类和关键词查找星页公开课程，阅读课时内容并记录自己的学习进度。',
});
</script>

<template>
  <div class="academy-page course-catalog">
    <header class="academy-hero academy-hero-simple">
      <nav aria-label="教育服务">
        <NuxtLink to="/edu" class="academy-back"><SiteIcon name="arrow-left" :size="18" />AIGC 教育</NuxtLink>
        <NuxtLink to="/edu#consult"><SiteIcon name="message" :size="17" />咨询学校方案</NuxtLink>
      </nav>
      <h1>选一门课程，<em>开始下一次创作</em></h1>
      <p>
        公开课程可直接阅读，登录后可记录课时进度。学校分配的课程请前往
        <a :href="studioLink(studioBase, '/learning')">学生学习空间<SiteIcon name="external" :size="16" /></a>
      </p>
    </header>

    <section aria-labelledby="catalog-results">
      <div class="academy-course-filters">
        <form role="search" @submit.prevent="change({ q: search.trim() })">
          <label for="course-search">搜索课程或讲师</label>
          <input
            id="course-search"
            v-model="search"
            type="search"
            maxlength="200"
            placeholder="课程、简介或讲师"
            @keydown.enter="($event.isComposing) && $event.preventDefault()"
          />
          <button type="submit" class="academy-primary"><SiteIcon name="search" :size="18" />搜索</button>
        </form>
        <label>
          年级
          <select
            :value="filter.grade"
            :title="filter.grade || '全部年级'"
            @change="change({ grade: ($event.target as HTMLSelectElement).value })"
          >
            <option value="">全部年级</option>
            <option v-if="filter.grade && !grades.includes(filter.grade)">{{ filter.grade }}</option>
            <option v-for="grade in grades" :key="grade">{{ grade }}</option>
          </select>
        </label>
        <label>
          分类
          <select
            :value="filter.category"
            :title="filter.category || '全部分类'"
            @change="change({ category: ($event.target as HTMLSelectElement).value })"
          >
            <option value="">全部分类</option>
            <option v-if="filter.category && !categories.includes(filter.category)">{{ filter.category }}</option>
            <option v-for="category in categories" :key="category">{{ category }}</option>
          </select>
        </label>
      </div>

      <div class="academy-heading">
        <h2 id="catalog-results" ref="resultHeading" tabindex="-1" aria-live="polite">
          课程列表<small v-if="courses && !pending && !error">{{ filtered.length }} 门</small>
        </h2>
        <button v-if="hasFilters" type="button" class="clear-filters" @click="clearFilters">
          <SiteIcon name="close" :size="16" />清除筛选
        </button>
        <label>
          <span class="site-sr-only">排序</span>
          <select :value="filter.sort" @change="change({ sort: ($event.target as HTMLSelectElement).value })">
            <option value="latest">最新课程</option>
            <option value="popular">参与人数</option>
            <option value="rating">目录评分</option>
          </select>
        </label>
      </div>
      <div v-if="error" class="site-error" role="alert">
        <p>公开课程加载失败。{{ error.message }}</p>
        <button type="button" :disabled="pending" @click="refresh()">重新加载课程</button>
      </div>
      <div v-else-if="pending" class="academy-grid" role="status">
        <span class="site-sr-only">正在加载公开课程…</span>
        <div v-for="i in 3" :key="i" class="public-work-skeleton" aria-hidden="true" />
      </div>
      <div v-else-if="visible.length" class="academy-grid">
        <CourseCard v-for="course in visible" :key="course.id" :course="course" :query="courseParams(filter)" />
      </div>
      <div v-else-if="hasFilters" class="site-empty" role="status">
        <SiteIcon name="search" :size="28" />
        <h3>没有匹配的公开课程</h3>
        <p>试试其他关键词、年级或分类。</p>
      </div>
      <div v-else class="site-empty" role="status">
        <SiteIcon name="book" :size="28" />
        <h3>公开课程正在准备中</h3>
        <NuxtLink to="/edu#consult">咨询学校方案<SiteIcon name="arrow-right" :size="18" /></NuxtLink>
      </div>
      <nav v-if="!pending && !error && pageCount > 1" class="discover-pagination" aria-label="课程分页">
        <button type="button" :disabled="currentPage <= 1" @click="goToPage(currentPage - 1)">上一页</button>
        <span>{{ currentPage }} / {{ pageCount }}</span>
        <button type="button" :disabled="currentPage >= pageCount" @click="goToPage(currentPage + 1)">下一页</button>
      </nav>
    </section>
  </div>
</template>

<style src="../../../assets/css/academy-refresh.css"></style>

<style scoped>
.academy-hero-simple { display: block; }
.academy-course-filters { align-items: flex-end; flex-wrap: wrap; padding: 20px 0; border-block: 1px solid var(--public-line); }
.academy-course-filters form { flex: 1 1 280px; }
.academy-course-filters form input { flex: 1; min-width: 0; }
.academy-course-filters > label { display: grid; gap: 8px; font-size: 13px; }

.course-catalog {
  container: catalog / inline-size;
  width: min(var(--public-max), 100% - 2 * var(--public-gutter));
  padding-top: clamp(14px, 2vw, 28px);
  overflow-wrap: anywhere;
}

.academy-hero-simple {
  max-width: none;
  padding: 0 0 clamp(20px, 3cqi, 36px);
}

.academy-hero nav {
  display: flex;
  flex-wrap: wrap;
  justify-content: space-between;
  gap: 4px 16px;
}

.academy-hero a,
.site-empty a {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  color: var(--public-violet);
  font-size: 14px;
  font-weight: 600;
}

.academy-hero nav a,
.site-empty a {
  min-height: 44px;
}

.academy-hero .academy-back {
  color: var(--public-muted);
}

.academy-hero a:hover,
.site-empty a:hover {
  text-decoration: underline;
  text-underline-offset: 4px;
}

.academy-hero h1 {
  margin: 18px 0 12px;
  font-size: clamp(29px, 3.6cqi, 44px);
  line-height: 1.4;
}

.academy-hero em {
  display: inline-block;
}

.academy-hero p {
  margin: 0;
  font-size: 15px;
  line-height: 1.85;
  color: var(--public-muted);
}

.academy-course-filters {
  display: grid;
  grid-template-columns: minmax(0, 2.4fr) repeat(2, minmax(0, 1fr));
  gap: 14px 20px;
  margin-bottom: 22px;
}

.academy-course-filters form {
  display: grid;
  grid-template-columns: minmax(0, 1fr) auto;
  gap: 6px 10px;
}

.academy-course-filters label {
  min-width: 0;
  gap: 6px;
  font-size: 14px;
  font-weight: 600;
}

.academy-course-filters form label {
  grid-column: 1 / -1;
}

.course-catalog :is(select, input, button) {
  min-width: 0;
  min-height: 44px;
  border-radius: var(--sp-field-radius);
}

.course-catalog :is(select, input) {
  width: 100%;
  padding: 10px 12px;
  line-height: 1.6;
  font-weight: 400;
  text-overflow: ellipsis;
}

.academy-course-filters input {
  font-size: 16px;
}

.academy-course-filters button {
  padding-inline: 20px;
  font-weight: 600;
}

.academy-course-filters button:hover {
  background: var(--sp-accent-active);
}

.academy-heading {
  gap: 6px 16px;
  align-items: center;
  margin-bottom: 18px;
}

.academy-heading h2 {
  font-size: clamp(20px, 2.2cqi, 26px);
}

.academy-heading label {
  margin-inline-start: auto;
}

.academy-heading select {
  font-size: 14px;
}

.academy-heading .clear-filters {
  padding: 6px 0;
  gap: 4px;
  color: var(--public-violet);
  background: transparent;
  border: 0;
}

.academy-heading .clear-filters:hover {
  text-decoration: underline;
}

.academy-grid {
  grid-template-columns: repeat(auto-fit, minmax(min(100%, max(280px, 30%)), 1fr));
  gap: 20px;
}

.discover-pagination button {
  padding-inline: 16px;
}

.discover-pagination button:not(:disabled):hover {
  color: var(--public-violet);
  border-color: currentColor;
}

@container catalog (max-width: 720px) {
  .academy-course-filters {
    grid-template-columns: repeat(2, minmax(0, 1fr));
    column-gap: 12px;
  }

  .academy-course-filters form {
    grid-column: 1 / -1;
  }
}

@container catalog (max-width: 380px) {
  .academy-heading {
    gap: 4px 8px;
  }

  .academy-heading h2 {
    margin-right: auto;
  }

  .academy-heading h2 small {
    margin-left: 6px;
  }

  .academy-heading select {
    padding-inline: 6px;
  }
}
</style>
