<script setup lang="ts">
import { ref, watch } from 'vue';
import SiteIcon from './SiteIcon.vue';
import type { Course } from '~/types';

const props = defineProps<{ course: Course; query?: Record<string, string> }>();
const failed = ref(false);
watch(() => props.course.coverUrl, () => { failed.value = false; });
</script>

<template>
  <NuxtLink
    class="academy-course-card"
    :to="{ path: `/edu/courses/${encodeURIComponent(course.id)}`, query }"
  >
    <article class="course-entry">
      <div class="course-cover" aria-hidden="true">
        <img
          v-if="course.coverUrl"
          :key="course.coverUrl"
          v-media-src="course.coverUrl"
          alt=""
          loading="lazy"
          decoding="async"
          @load="failed = false"
          @error="failed = true"
        />
        <div v-if="!course.coverUrl || failed" class="academy-cover-placeholder" />
      </div>
      <div class="course-copy">
        <div class="course-audience">
          <span class="academy-tag">{{ course.category || '公开课程' }}</span>
          <span v-if="course.grade">{{ course.grade }}</span>
        </div>
        <h3>{{ course.title }}</h3>
        <p v-if="course.summary">{{ course.summary }}</p>
        <div class="course-duration">
          <span><SiteIcon name="book" :size="16" />{{ course.lessonCount }} 课时</span>
          <span>
            <SiteIcon name="clock" :size="16" />
            {{ course.durationMinutes > 0 ? course.durationMinutes + ' 分钟' : '时长待补充' }}
          </span>
        </div>
        <footer>
          <strong><SiteIcon name="user" :size="16" />{{ course.teacherName || '讲师信息待补充' }}</strong>
          <span class="academy-course-read">查看课程与课时<SiteIcon name="arrow-right" :size="17" /></span>
        </footer>
      </div>
    </article>
  </NuxtLink>
</template>

<style scoped>
.academy-course-card { display: flex; flex-direction: column; overflow: hidden; min-width: 0; border: 1px solid var(--public-line); }
.academy-course-card > img { aspect-ratio: 1.7; width: 100%; object-fit: cover; }
.academy-course-card > div:last-child { flex: 1; display: flex; flex-direction: column; gap: 14px; padding: 22px; }
.academy-course-card h3 { margin: 0; font-size: 20px; line-height: 1.6; }
.academy-course-card p { margin: 0; font-size: 14px; color: var(--public-muted); line-height: 1.9; }
.academy-course-card small { margin-top: auto; font-size: 12px; color: var(--public-muted); }
.academy-course-card strong { font-size: 14px; }
.academy-course-read { font-size: 14px; color: var(--public-violet); }

.academy-course-card {
  container: course-card / inline-size;
  background: var(--public-surface);
  border-radius: var(--sp-panel-radius);
  overflow-wrap: anywhere;
}

.academy-course-card:is(:hover, :focus-visible) {
  border-color: var(--public-line-strong);
  box-shadow: var(--sp-shadow);
}

.academy-course-card:is(:hover, :focus-visible) h3 {
  color: var(--public-violet);
}

.course-entry {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  grid-template-rows: auto 1fr;
  flex: 1;
}

.course-cover {
  position: relative;
  width: 100%;
  aspect-ratio: 16 / 9;
  background: var(--public-cream);
}

.course-cover img,
.academy-cover-placeholder {
  position: absolute;
  inset: 0;
  width: 100%;
  height: 100%;
  object-fit: cover;
}

.academy-cover-placeholder {
  background: var(--public-gold-soft) url("@starpage/ui/art/desk.webp") center / cover no-repeat;
}

.course-copy {
  display: flex;
  flex-direction: column;
  gap: 10px;
  padding: clamp(16px, 5cqi, 24px);
}

.course-audience,
.course-duration,
.course-copy footer {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 6px 16px;
  font-size: 13px;
  color: var(--public-muted);
}

.academy-tag {
  max-width: 100%;
  padding: 0;
  color: var(--public-violet);
  background: transparent;
  font-size: inherit;
  font-weight: 700;
}

.course-copy h3 {
  font-size: clamp(19px, 5cqi, 23px);
  line-height: 1.45;
}

.course-copy p {
  display: -webkit-box;
  overflow: hidden;
  -webkit-line-clamp: 2;
  -webkit-box-orient: vertical;
  line-height: 1.75;
}

.course-duration {
  margin-top: auto;
  padding-top: 6px;
}

.course-duration span,
.course-copy strong,
.academy-course-read {
  display: inline-flex;
  align-items: center;
  gap: 6px;
}

.course-copy svg {
  flex: none;
}

.course-copy footer {
  justify-content: space-between;
  padding-top: 14px;
  margin-top: 4px;
  border-top: 1px solid var(--public-line);
}

.course-copy strong {
  color: var(--public-ink-soft);
  font-weight: 500;
}

.academy-course-read {
  font-weight: 600;
}

@container course-card (min-width: 640px) {
  .course-entry {
    grid-template-columns: minmax(0, 42%) minmax(0, 1fr);
    grid-template-rows: auto;
  }

  .course-cover {
    aspect-ratio: auto;
    min-height: 24cqi;
  }

  .course-copy {
    justify-content: center;
    padding: clamp(20px, 3cqi, 40px);
  }

  .course-duration {
    margin-top: 0;
  }
}
</style>
