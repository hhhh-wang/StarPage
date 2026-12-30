<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, ref, watch } from "vue";
import { ApiError, formatApiError } from "@starpage/api-client";
import AppModal from "../../components/AppModal.vue";
import AppIcon from "../../components/AppIcon.vue";
import { absoluteApiUrl, api } from "../../lib/api";
import type { CourseLearningProgress, StudentCourseView } from "../../types";

const props = defineProps<{ courseId: string }>();
const emit = defineEmits<{ close: []; progress: [CourseLearningProgress] }>();
const detail = ref<StudentCourseView | null>(null);
const loading = ref(false);
const loadError = ref("");
const actionError = ref("");
const saving = ref(false);
const needsCheck = ref(false);
const lessonID = ref("");
const videoFailed = ref(false);
const videoKey = ref(0);
const lessons = computed(() => detail.value?.course.lessons ?? []);
const lessonIndex = computed(() => lessons.value.findIndex(item => item.id === lessonID.value));
const lesson = computed(() => lessons.value[lessonIndex.value]);
const lessonTitle = ref<HTMLElement | null>(null);
const navigationLocked = computed(() => saving.value || loading.value || needsCheck.value || !!loadError.value);
const completed = computed(() => !!lesson.value && !!detail.value?.progress.completedLessonIds.includes(lesson.value.id));
let version = 0;
let disposed = false;

async function goToLesson(index: number) {
  const target = lessons.value[index];
  if (!target || navigationLocked.value) return;
  lessonID.value = target.id;
  await nextTick();
  lessonTitle.value?.focus();
}

async function load() {
  const courseID = props.courseId;
  if (!courseID || saving.value) return;
  const current = ++version;
  loading.value = true; loadError.value = "";
  try {
    const value = await api.get<StudentCourseView>(`/api/v1/me/courses/${encodeURIComponent(courseID)}`);
    if (disposed || current !== version || props.courseId !== courseID) return;
    detail.value = value;
    const outline = value.course.lessons ?? [];
    if (!outline.some(item => item.id === lessonID.value)) {
      const next = outline.find(item => !value.progress.completedLessonIds.includes(item.id));
      lessonID.value = next?.id || outline[0]?.id || "";
    }
    needsCheck.value = false; actionError.value = "";
    emit("progress", value.progress);
  } catch (failure) {
    if (disposed || current !== version) return;
    loadError.value = formatApiError(failure);
    if (failure instanceof ApiError && [401, 403, 404].includes(failure.status)) detail.value = null;
  } finally {
    if (current === version) loading.value = false;
  }
}

async function toggleComplete() {
  if (!detail.value || !lesson.value || navigationLocked.value) return;
  const courseID = props.courseId;
  const current = ++version;
  const path = `/api/v1/me/course-progress/${encodeURIComponent(courseID)}/lessons/${encodeURIComponent(lesson.value.id)}/complete`;
  saving.value = true; actionError.value = "";
  try {
    const progress = completed.value ? await api.delete<CourseLearningProgress>(path) : await api.post<CourseLearningProgress>(path);
    if (disposed || current !== version || props.courseId !== courseID) return;
    detail.value = { ...detail.value, progress };
    emit("progress", progress);
  } catch (failure) {
    if (disposed || current !== version) return;
    needsCheck.value = !(failure instanceof ApiError) || failure.commitUnconfirmed || failure.status >= 500;
    actionError.value = needsCheck.value ? "课时更新结果未确认，请先查询进度，避免重复切换完成状态。" : formatApiError(failure);
  } finally {
    saving.value = false;
    if (!disposed && props.courseId && (props.courseId !== courseID || !detail.value)) void load();
  }
}

watch(() => props.courseId, value => {
  version++;
  detail.value = null;
  lessonID.value = "";
  loadError.value = "";
  actionError.value = "";
  needsCheck.value = false;
  loading.value = false;
  if (value) void load();
}, { immediate: true });
watch(lessonID, () => {
  videoFailed.value = false;
  videoKey.value++;
  if (!needsCheck.value) actionError.value = "";
});
onBeforeUnmount(() => { disposed = true; version++; });
</script>

<template>
  <AppModal
    :open="Boolean(courseId)"
    :closable="!saving"
    :title="detail?.course.title || '课程学习'"
    fullscreen
    width="1200px"
    @close="emit('close')"
  >
    <template #header><h2 class="education-dialog-title">{{ detail?.course.title || '课程学习' }}</h2></template>
    <div class="course-study" :aria-busy="loading">
      <div v-if="loadError" class="education-alert" role="alert">
        <span>{{ loadError }}</span>
        <button class="secondary-button" :disabled="loading || saving" @click="load">重新加载课程</button>
      </div>
      <div v-if="loading && !detail" class="education-empty" role="status">正在读取课程与学习进度…</div>
      <template v-else-if="detail">
        <div class="study-overview">
          <div>
            <span class="education-meta">
              {{ detail.assigned ? '班级课程' : '公开课程' }}<template v-if="detail.assigned && detail.classNames.length"> · {{ detail.classNames.join('、') }}</template>
              · {{ detail.course.teacherName || '讲师待补充' }}
            </span>
            <p v-if="detail.course.summary">{{ detail.course.summary }}</p>
          </div>
          <div v-if="detail.progress.totalLessons" class="study-progress">
            <strong>{{ detail.progress.completedLessons }} / {{ detail.progress.totalLessons }} 课时已完成</strong>
            <progress
              :value="detail.progress.completedLessons"
              :max="detail.progress.totalLessons"
              aria-label="课程完成进度"
            />
          </div>
        </div>
        <div v-if="lessons.length" class="study-layout">
          <nav class="study-outline" aria-label="课时目录">
            <h3>课时目录</h3>
            <button
              v-for="(item, index) in lessons"
              :key="item.id"
              :class="{ active: lessonID === item.id }"
              :aria-current="lessonID === item.id ? 'step' : undefined"
              :disabled="navigationLocked"
              @click="lessonID = item.id"
            >
              <span class="study-lesson-number">{{ index + 1 }}</span>
              <span class="study-lesson-description">
                <strong>{{ item.title }}</strong>
                <small>
                  {{ item.durationMinutes > 0 ? item.durationMinutes + ' 分钟' : item.videoUrl ? '视频课时' : '图文课时' }}
                  · {{ detail.progress.completedLessonIds.includes(item.id) ? '已完成' : '未完成' }}
                </small>
              </span>
              <AppIcon v-if="detail.progress.completedLessonIds.includes(item.id)" name="check" :size="18" />
            </button>
          </nav>
          <label class="study-lesson-select">
            课时目录
            <select v-model="lessonID" :disabled="navigationLocked">
              <option v-for="(item, index) in lessons" :key="item.id" :value="item.id">
                第 {{ index + 1 }} 课时 · {{ detail.progress.completedLessonIds.includes(item.id) ? '已完成' : '未完成' }} · {{ item.title }}
              </option>
            </select>
          </label>
          <article v-if="lesson" class="study-content">
            <div class="study-lesson-meta">
              <span>第 {{ lessonIndex + 1 }} 课时</span>
              <span v-if="lesson.durationMinutes > 0"><AppIcon name="clock" :size="15" />{{ lesson.durationMinutes }} 分钟</span>
              <span v-if="completed" class="education-status completed"><AppIcon name="check" :size="15" />已完成</span>
            </div>
            <h3 ref="lessonTitle" tabindex="-1">{{ lesson.title }}</h3>
            <p v-if="lesson.summary" class="study-summary">{{ lesson.summary }}</p>
            <template v-if="lesson.videoUrl">
              <video
                v-if="!videoFailed"
                :key="`${lessonID}-${videoKey}`"
                v-media-src="absoluteApiUrl(lesson.videoUrl)"
                :aria-label="lesson.title + '课程视频'"
                controls
                playsinline
                preload="metadata"
                @error="videoFailed = true"
              />
              <div v-else class="education-alert" role="alert">
                <span>课程视频加载失败，可重试或先阅读图文内容。</span>
                <button class="secondary-button" @click="videoFailed = false; videoKey++">重试视频</button>
              </div>
            </template>
            <div v-if="lesson.content" class="study-text">{{ lesson.content }}</div>
            <p v-else-if="!lesson.videoUrl" class="education-empty">这一课时还没有图文或视频内容，请联系老师补充。</p>
            <div v-if="lessons.length > 1" class="study-navigation">
              <button class="text-button" :disabled="navigationLocked || lessonIndex === 0" @click="goToLesson(lessonIndex - 1)">
                <AppIcon name="chevron-left" :size="16" />上一课时
              </button>
              <button class="text-button" :disabled="navigationLocked || lessonIndex + 1 >= lessons.length" @click="goToLesson(lessonIndex + 1)">
                下一课时<AppIcon name="chevron-right" :size="16" />
              </button>
            </div>
          </article>
        </div>
        <div v-else class="education-empty"><AppIcon name="book" :size="28" />课程尚未发布课时内容。</div>
      </template>
    </div>

    <template v-if="detail && lesson" #footer>
      <div class="study-actions" :aria-busy="loading || saving">
        <span v-if="actionError" class="study-action-error" role="alert">{{ actionError }}</span>
        <span v-else role="status">{{ saving ? '正在保存进度' : completed ? '本课时已完成' : '完成学习后手动标记，进度会保存到当前账号。' }}</span>
        <button v-if="needsCheck" class="primary-button" :disabled="loading || saving" @click="load">
          {{ loading ? '查询中…' : '查询最新进度' }}
        </button>
        <button v-else :class="completed ? 'secondary-button' : 'primary-button'" :disabled="navigationLocked" @click="toggleComplete">
          <AppIcon :name="completed ? 'undo' : 'check'" :size="18" />
          {{ saving ? '保存中…' : completed ? '取消完成标记' : '标记本课时已完成' }}
        </button>
      </div>
    </template>
  </AppModal>
</template>
