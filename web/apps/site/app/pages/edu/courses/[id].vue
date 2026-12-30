<script setup lang="ts">
import { computed, nextTick, onMounted, reactive, ref, watch } from 'vue';
import SiteIcon from '~/components/SiteIcon.vue';
import { useSiteApi, useSiteAuth } from '~/composables/useSiteApi';
import { useCourseStudy } from '~/composables/useCourseStudy';
import { courseParams, courseQuery } from '~/utils/course-query';
import { publicLink } from '~/utils/public-navigation';
import type { Course } from '~/types';

definePageMeta({ key: route => String(route.params.id) });
const route = useRoute();
const router = useRouter();
const api = useSiteApi();
const auth = useSiteAuth();
const id = computed(() => String(route.params.id));
const catalogLink = computed(() => ({ path: '/edu/courses', query: courseParams(courseQuery(route.query)) }));
const loginLink = computed(() => ({ path: '/login', query: { redirect: route.fullPath } }));
const { data: course, error, pending, refresh } = await useAsyncData(
  () => `public-course:${id.value}`,
  () => api.get<Course>(`/api/public/v1/edu/courses/${encodeURIComponent(id.value)}`),
);
const study = reactive(useCourseStudy({ id: () => id.value, course: () => error.value ? null : course.value }));
const coverFailed = ref(false);
const lessonID = ref('');
const lessonTitle = ref<HTMLElement>();
const progressRetry = ref<HTMLButtonElement>();
const videoError = ref(false);
const videoKey = ref(0);
const lessons = computed(() => course.value?.lessons ?? []);
const lessonIndex = computed(() => lessons.value.findIndex(lesson => lesson.id === lessonID.value));
const currentLesson = computed(() => lessons.value[lessonIndex.value]);
const progressError = computed(() => study.error || auth.loadError.value);
const navigationLocked = computed(() => !!study.savingID || study.loading || study.needsCheck || !!progressError.value);
const progress = computed(() => study.loading || study.needsCheck || progressError.value ? null : study.progress);
const completedIDs = computed(() => new Set(progress.value?.completedLessonIds));

async function chooseLesson(index: number) {
  const target = lessons.value[index];
  if (!target || navigationLocked.value) return;
  lessonID.value = target.id;
  await router.replace({ query: { ...route.query, lesson: target.id } });
  await nextTick();
  lessonTitle.value?.focus({ preventScroll: true });
  lessonTitle.value?.scrollIntoView({ block: 'start' });
}

async function loadProgress() {
  await auth.load();
  if (!study.loading && !auth.loadError.value) await study.load();
}

async function toggleProgress() {
  if (navigationLocked.value) return;
  if (auth.loaded.value && !auth.user.value) {
    await navigateTo(loginLink.value);
    return;
  }
  await study.toggle(lessonID.value);
  if (study.error) {
    await nextTick();
    progressRetry.value?.focus();
  }
}

watch([lessons, () => route.query.lesson], () => {
  const requested = route.query.lesson;
  if (typeof requested === 'string' && lessons.value.some(lesson => lesson.id === requested)) {
    lessonID.value = requested;
  } else if (lessonIndex.value < 0) {
    lessonID.value = lessons.value[0]?.id ?? '';
  }
}, { immediate: true });

watch(() => course.value?.coverUrl, () => { coverFailed.value = false; });
watch(lessonID, () => {
  videoError.value = false;
  videoKey.value++;
  study.message = '';
});
onMounted(loadProgress);
useSeoMeta({
  title: computed(() => `${course.value?.title || '课程'} · 星页教育`),
  description: computed(() => course.value?.summary || ''),
  ogImage: computed(() => course.value?.coverUrl || ''),
});
</script>

<template>
  <div class="academy-page course-detail">
    <div v-if="error" class="site-empty" role="alert">
      <h1>课程暂时无法打开</h1>
      <p>{{ error.message }}</p>
      <div class="academy-actions">
        <button type="button" :disabled="pending" @click="refresh()">重试课程</button>
        <NuxtLink :to="catalogLink" class="academy-secondary">返回公开课程</NuxtLink>
      </div>
    </div>
    <p v-else-if="pending || !course" class="site-empty" role="status">正在读取课程…</p>
    <template v-else>
      <NuxtLink :to="catalogLink" class="academy-back">
        <SiteIcon name="arrow-left" :size="18" />返回课程列表
      </NuxtLink>
      <header class="academy-course-hero">
        <div>
          <span class="academy-tag">
            {{ course.category || '公开课程' }}{{ course.level ? ' · ' + course.level : '' }}
          </span>
          <h1>{{ course.title }}</h1>
          <p v-if="course.summary">{{ course.summary }}</p>
          <div class="academy-course-facts">
            <span><SiteIcon name="graduation" :size="18" />{{ course.grade || '适用年级待补充' }}</span>
            <span><SiteIcon name="book" :size="17" />{{ course.lessonCount }} 课时</span>
            <span>
              <SiteIcon name="clock" :size="17" />
              {{ course.durationMinutes > 0 ? course.durationMinutes + ' 分钟' : '时长待补充' }}
            </span>
          </div>
          <div class="academy-teacher">
            <strong><SiteIcon name="user" :size="17" />{{ course.teacherName || '讲师信息待补充' }}</strong>
            <span v-if="course.teacherTitle">{{ course.teacherTitle }}</span>
          </div>
          <a v-if="currentLesson" href="#current-lesson" class="academy-primary enter-lesson">
            进入当前课时<SiteIcon name="arrow-right" :size="18" />
          </a>
        </div>
        <div class="course-art" aria-hidden="true">
          <img
            v-if="course.coverUrl"
            :key="course.coverUrl"
            v-media-src="course.coverUrl"
            alt=""
            decoding="async"
            @load="coverFailed = false"
            @error="coverFailed = true"
          />
          <div v-if="!course.coverUrl || coverFailed" class="academy-cover-placeholder" />
        </div>
      </header>

      <section class="academy-section" aria-labelledby="course-study">
        <div class="academy-heading">
          <div>
            <h2 id="course-study">课程学习</h2>
            <p>完成图文或视频学习后，手动标记课时进度。</p>
          </div>
          <div v-if="auth.user.value" class="academy-progress">
            <span v-if="study.loading" role="status">正在读取进度…</span>
            <span v-else-if="progress" role="status">{{ progress.completedLessons }} / {{ progress.totalLessons }} 课时已完成</span>
            <span v-else>{{ study.needsCheck ? '进度待确认' : '进度尚未读取' }}</span>
            <progress
              v-if="progress"
              :value="progress.completedLessons"
              :max="progress.totalLessons || 1"
              aria-label="课程完成进度"
            />
          </div>
          <NuxtLink v-else-if="!auth.loadError.value" :to="loginLink">
            登录后记录进度<SiteIcon name="arrow-right" :size="18" />
          </NuxtLink>
        </div>
        <div v-if="progressError" class="site-error" role="alert">
          {{ progressError }}
          <button ref="progressRetry" type="button" :disabled="auth.loading.value || study.loading || !!study.savingID" @click="loadProgress">
            查询最新进度
          </button>
        </div>

        <div v-if="lessons.length" class="academy-study-layout">
          <nav id="lesson-outline" class="academy-outline" aria-label="课时目录" tabindex="-1">
            <h3>课时目录</h3>
            <button
              v-for="(lesson, index) in lessons"
              :key="lesson.id"
              type="button"
              class="lesson-choice"
              :disabled="navigationLocked"
              :aria-current="lesson.id === lessonID ? 'step' : undefined"
              aria-controls="current-lesson"
              @click="chooseLesson(index)"
            >
              <span class="lesson-number">{{ index + 1 }}</span>
              <span class="lesson-copy">
                <strong>{{ lesson.title }}</strong>
                <small>
                  <span v-if="lesson.durationMinutes > 0">{{ lesson.durationMinutes }} 分钟</span>
                  <span v-else>{{ lesson.videoUrl ? '视频课时' : '图文课时' }}</span>
                  <span v-if="completedIDs.has(lesson.id)" class="lesson-done">
                    <SiteIcon name="check" :size="15" />已完成
                  </span>
                  <span v-else-if="progress">未完成</span>
                </small>
              </span>
            </button>
          </nav>

          <article v-if="currentLesson" id="current-lesson" class="academy-lesson" aria-labelledby="lesson-title" tabindex="-1">
            <div class="lesson-meta">
              <span>第 {{ lessonIndex + 1 }} 课时</span>
              <span v-if="currentLesson.durationMinutes > 0">{{ currentLesson.durationMinutes }} 分钟</span>
              <a href="#lesson-outline">课时目录</a>
            </div>
            <h3 id="lesson-title" ref="lessonTitle" tabindex="-1">{{ currentLesson.title }}</h3>
            <p v-if="currentLesson.summary" class="academy-lesson-summary">{{ currentLesson.summary }}</p>
            <template v-if="currentLesson.videoUrl">
              <video
                v-if="!videoError && publicLink(currentLesson.videoUrl)"
                :key="`${lessonID}-${videoKey}`"
                v-media-src="publicLink(currentLesson.videoUrl)"
                :aria-label="currentLesson.title + '课程视频'"
                controls
                playsinline
                preload="metadata"
                @error="videoError = true"
              />
              <div v-else class="site-error" role="alert">
                课时视频无法播放。{{ currentLesson.content ? '可先阅读图文内容。' : '' }}
                <button type="button" @click="videoError = false; videoKey++">重试视频</button>
              </div>
            </template>
            <div v-if="currentLesson.content" class="academy-lesson-text">{{ currentLesson.content }}</div>
            <p v-else-if="!currentLesson.videoUrl" class="site-empty">这一课时暂未添加图文或视频，请等待内容补充。</p>
            <div class="academy-lesson-actions">
              <button
                type="button"
                class="academy-primary"
                :disabled="navigationLocked || auth.loading.value"
                @click="toggleProgress"
              >
                {{ study.savingID ? '保存中…' : completedIDs.has(lessonID) ? '取消完成标记' : '标记本课时已完成' }}
              </button>
              <div v-if="lessons.length > 1" class="lesson-turns">
                <button type="button" :disabled="navigationLocked || lessonIndex === 0" @click="chooseLesson(lessonIndex - 1)">
                  <SiteIcon name="chevron-left" :size="16" />上一课时
                </button>
                <button type="button" :disabled="navigationLocked || lessonIndex + 1 >= lessons.length" @click="chooseLesson(lessonIndex + 1)">
                  下一课时<SiteIcon name="chevron-right" :size="16" />
                </button>
              </div>
              <p v-if="study.message" role="status">{{ study.message }}</p>
            </div>
          </article>
        </div>
        <p v-else class="site-empty">课程目录还在准备中。</p>
      </section>
      <section class="academy-course-footer">
        <div>
          <h2>希望在学校使用这些课程？</h2>
          <p>结合教学目标，讨论班级、课程与作业的组织方式。</p>
        </div>
        <NuxtLink to="/edu#consult" class="academy-secondary">咨询学校方案<SiteIcon name="arrow-right" :size="18" /></NuxtLink>
      </section>
    </template>
  </div>
</template>

<style src="../../../assets/css/academy-refresh.css"></style>

<style scoped>
.academy-course-hero { display: grid; align-items: center; }
.academy-course-hero p:not(.public-eyebrow) { line-height: 1.9; white-space: pre-wrap; }
.academy-course-hero > img, .academy-course-hero .academy-cover-placeholder { width: 100%; aspect-ratio: 1.4; object-fit: cover; border-radius: 18px; }
.academy-course-facts { display: flex; gap: 10px 20px; flex-wrap: wrap; font-size: 14px; color: var(--public-muted); }
.academy-teacher span { font-size: 13px; color: var(--public-muted); }
.academy-progress { display: grid; gap: 10px; font-size: 13px; }
.academy-progress progress { height: 9px; accent-color: var(--public-violet); }
.academy-study-layout { display: grid; }
.academy-outline { align-content: start; }
.academy-outline button { text-align: left; justify-content: flex-start; align-items: flex-start; gap: 12px; padding: 18px; }
.academy-outline button[aria-current] { border-color: var(--public-violet); background: var(--public-violet-soft); }
.academy-outline button > div { flex: 1; min-width: 0; display: grid; gap: 8px; }
.academy-outline strong { font-size: 15px; line-height: 1.8; }
.academy-outline small { font-size: 12px; color: var(--public-muted); }
.academy-outline button > span { min-width: 20px; font-size: 17px; }
.academy-lesson { min-width: 0; border: 1px solid var(--public-line); }
.academy-lesson-summary { color: var(--public-muted); font-size: 15px; line-height: 1.9; }
.academy-lesson video { display: block; width: 100%; max-height: 500px; background: #221c27; border-radius: 10px; margin: 24px 0; }
.academy-lesson-text { white-space: pre-wrap; overflow-wrap: anywhere; line-height: 2; margin: 24px 0; }
.academy-lesson-actions { border-top: 1px solid var(--public-line); }
.academy-lesson-actions p { font-size: 13px; }
.academy-course-footer { display: flex; align-items: center; justify-content: space-between; margin-top: 40px; }
.academy-course-footer h2 { margin: 0 0 10px; }
.academy-course-footer p { font-size: 14px; line-height: 1.8; margin: 0; color: var(--public-muted); }

@media (max-width: 760px) { .academy-outline { overflow-x: auto; padding-bottom: 10px; } .academy-outline button { flex: 0 0 240px; } }

.course-detail {
  container: detail / inline-size;
  width: min(var(--public-max), 100% - 2 * var(--public-gutter));
  padding-top: clamp(14px, 2vw, 28px);
  overflow-wrap: anywhere;
}

.course-detail :where(button, .academy-primary, .academy-secondary) {
  min-width: 0;
  max-width: 100%;
  gap: 8px;
  padding: 10px 16px;
  border-radius: var(--sp-field-radius);
  font-weight: 600;
  white-space: normal;
  overflow-wrap: anywhere;
}

.academy-secondary:hover,
.lesson-turns button:not(:disabled):hover {
  border-color: var(--public-violet);
  color: var(--public-violet);
}

.course-detail .academy-primary:not(:disabled):hover {
  background: var(--sp-accent-active);
  border-color: var(--sp-accent-active);
}

.academy-back:hover,
.academy-heading a:hover,
.lesson-meta a:hover {
  color: var(--sp-accent-active);
  text-decoration: underline;
  text-underline-offset: 4px;
}

.academy-course-hero {
  grid-template-columns: minmax(0, 1.15fr) minmax(0, .85fr);
  gap: clamp(24px, 5cqi, 64px);
  margin: 20px 0 0;
  padding-bottom: clamp(28px, 4cqi, 48px);
  border-bottom: 1px solid var(--public-line);
}

.academy-tag {
  max-width: 100%;
  padding: 0;
  color: var(--public-coral);
  background: transparent;
  font-weight: 700;
  font-size: 14px;
}

.academy-course-hero h1 {
  margin: 10px 0 14px;
  font-size: clamp(27px, 3.3cqi, 42px);
  line-height: 1.4;
}

.academy-course-hero p:not(.public-eyebrow) {
  margin: 0;
  font-size: 15px;
  color: var(--public-ink-soft);
}

.academy-course-facts {
  margin: 18px 0 10px;
}

.academy-course-facts span,
.academy-teacher strong,
.academy-heading a,
.lesson-done {
  display: inline-flex;
  align-items: center;
  gap: 6px;
}

.course-detail svg {
  flex: none;
}

.academy-teacher {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 4px 10px;
  font-size: 14px;
}

.enter-lesson {
  margin-top: 22px;
}

.course-art {
  position: relative;
  width: 100%;
  aspect-ratio: 16 / 9;
  background: var(--public-cream);
  border-radius: var(--sp-panel-radius);
}

.course-art img,
.course-art .academy-cover-placeholder {
  position: absolute;
  inset: 0;
  width: 100%;
  height: 100%;
  border-radius: inherit;
  object-fit: contain;
}

.course-art .academy-cover-placeholder {
  background: var(--public-gold-soft) url("@starpage/ui/art/desk.webp") center / cover no-repeat;
}

.academy-heading {
  align-items: center;
  gap: 12px;
  margin-bottom: 20px;
}

.academy-heading h2 {
  font-size: clamp(22px, 2.2cqi, 28px);
}

.academy-heading a {
  min-height: 44px;
}

.academy-progress {
  width: min(100%, 240px);
  color: var(--public-ink-soft);
}

.academy-progress progress {
  width: 100%;
}

.academy-study-layout {
  grid-template-columns: minmax(244px, 27%) minmax(0, 1fr);
  align-items: start;
  gap: clamp(16px, 2cqi, 28px);
}

.academy-outline {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: 4px;
  min-width: 0;
  padding: 8px;
  border: 1px solid var(--public-line);
  border-radius: var(--sp-panel-radius);
  background: var(--public-surface);
  overflow: visible;
}

.academy-outline h3 {
  margin: 8px 12px;
  font-size: 16px;
}

.academy-outline .lesson-choice {
  display: grid;
  grid-template-columns: max-content minmax(0, 1fr);
  width: 100%;
  padding: 12px;
  gap: 10px;
  background: transparent;
  border-color: transparent;
  font-weight: 400;
}

.academy-outline .lesson-choice:not(:disabled):hover {
  border-color: var(--public-line-strong);
}

.academy-outline .lesson-choice[aria-current] {
  color: var(--sp-accent-active);
  background: var(--public-violet-soft);
  border-color: var(--public-violet);
}

.lesson-choice .lesson-number {
  font-size: 14px;
  text-align: center;
  font-weight: 600;
  line-height: 24px;
}

.lesson-choice .lesson-copy {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: 4px;
  min-width: 0;
}

.lesson-copy strong {
  line-height: 1.6;
}

.lesson-copy small {
  display: flex;
  flex-wrap: wrap;
  gap: 2px 12px;
  font-size: 13px;
}

.lesson-done {
  gap: 3px;
  color: var(--public-forest);
}

.academy-lesson {
  container: lesson / inline-size;
  padding: clamp(16px, 3cqi, 36px);
  border-radius: var(--sp-panel-radius);
  background: var(--public-surface);
}

.lesson-meta {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 4px 14px;
  font-size: 13px;
  font-weight: 600;
  color: var(--public-violet);
}

.lesson-meta a {
  display: none;
  margin-left: auto;
}

.academy-lesson h3 {
  margin: 8px 0 14px;
  font-size: clamp(20px, 4cqi, 26px);
  line-height: 1.5;
  scroll-margin-top: 40px;
}

.academy-lesson-summary {
  padding-left: 14px;
  margin: 0;
  border-left: 3px solid var(--sp-sun);
  white-space: pre-wrap;
}

.academy-lesson-text {
  font-size: 16px;
}

.academy-lesson-actions {
  display: grid;
  grid-template-columns: minmax(0, 1fr) auto;
  gap: 12px;
  padding-top: 18px;
  margin-top: 24px;
}

.academy-lesson-actions .academy-primary {
  justify-self: start;
}

.academy-lesson-actions p {
  grid-column: 1 / -1;
  margin: 0;
  color: var(--public-forest);
}

.lesson-turns {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 8px;
}

.lesson-turns button {
  padding-inline: 12px;
  gap: 4px;
}

.academy-course-footer {
  flex-wrap: wrap;
  gap: 16px;
  padding: clamp(18px, 3cqi, 32px);
  background: var(--public-violet-soft);
  border-radius: var(--sp-panel-radius);
}

.academy-course-footer h2 {
  font-size: clamp(19px, 2cqi, 24px);
}

@container detail (max-width: 780px) {
  .academy-study-layout {
    grid-template-columns: minmax(0, 1fr);
  }

  .lesson-meta a {
    display: inline-flex;
    align-items: center;
    min-height: 44px;
  }
}

@container detail (max-width: 660px) {
  .academy-course-hero {
    grid-template-columns: minmax(0, 1fr);
    margin-top: 12px;
  }

  .course-art {
    order: -1;
  }

  .academy-progress {
    width: 100%;
  }
}

@container lesson (max-width: 460px) {
  .academy-lesson-actions {
    grid-template-columns: minmax(0, 1fr);
  }

  .academy-lesson-actions .academy-primary {
    justify-self: stretch;
  }
}
</style>
