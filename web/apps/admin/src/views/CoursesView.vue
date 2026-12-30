<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, reactive, ref, watch } from 'vue';
import { onBeforeRouteLeave } from 'vue-router';
import { ApiError, formatApiError } from '@starpage/api-client';
import AdminIcon from '../components/AdminIcon.vue';
import AdminModal from '../components/AdminModal.vue';
import { api, SITE_BASE_URL } from '../lib/api';
import { downloadFile } from '../lib/download';
import { useAdminSession } from '../stores/session';
import type { AdminCourse, AdminCourseRow, AdminCourseSchool, AdminLearningAnalytics } from '../types';
import './courses/catalog.css';

type Lesson = NonNullable<AdminCourse['lessons']>[number];
type CourseAction = 'published' | 'archived' | 'delete';

const session = useAdminSession();
const courses = ref<AdminCourseRow[]>([]);
const schools = ref<AdminCourseSchool[]>([]);
const learning = ref<AdminLearningAnalytics | null>(null);
const loading = ref(false), loaded = ref(false), error = ref('');
const schoolLoading = ref(false), schoolError = ref('');
const learningLoading = ref(false), learningError = ref('');
const exporting = ref(false), exportError = ref(''), exportMessage = ref('');
const query = ref(''), search = ref(''), status = ref('all'), school = ref('');
const page = ref(1), message = ref('');
let disposed = false, listVersion = 0, schoolVersion = 0, learningVersion = 0;

const courseOpen = ref(false), editing = ref<AdminCourse | null>(null), original = ref('');
const editor = ref<HTMLElement | null>(null), invalidField = ref('');
const discardOpen = ref(false), confirmed = ref(false), saving = ref(false);
const form = reactive({
  schoolId: '', title: '', summary: '', coverUrl: '', grade: '', category: '', level: '',
  status: 'draft', featured: false, teacherName: '', teacherTitle: '', lessons: [] as Lesson[],
});
const actionOpen = ref(false), action = ref<CourseAction>('published');
const target = ref<Pick<AdminCourse, 'id' | 'title' | 'schoolId' | 'updatedAt'> | null>(null);
const actionConfirmed = ref(false), titleConfirmation = ref(''), actionError = ref('');
const checking = ref(false), needsCheck = ref(false), checked = ref(false);
const inspection = ref<AdminCourseRow | null>(null);
const previewOpen = ref(false), preview = ref<AdminCourseRow | null>(null), previewIndex = ref(0);
const mediaError = ref(''), coverFailed = ref(false);

const pageSize = 20;
const filtered = computed(() => !!search.value || status.value !== 'all' || !!school.value);
const pages = computed(() => Math.max(1, Math.ceil(courses.value.length / pageSize)));
const visible = computed(() => courses.value.slice((page.value - 1) * pageSize, page.value * pageSize));
const stats = computed(() => ({
  total: courses.value.length,
  public: courses.value.filter(row => !row.course.schoolId && row.course.status === 'published').length,
  school: courses.value.filter(row => row.course.schoolId && row.course.status === 'published').length,
}));
const dirty = computed(() => JSON.stringify(form) !== original.value);
const totalMinutes = computed(() => form.lessons.reduce((sum, lesson) => sum + (Number(lesson.durationMinutes) || 0), 0));
const previewLesson = computed(() => preview.value?.course.lessons?.[previewIndex.value]);
const statusLabels: Record<string, string> = { draft: '草稿', published: '已上架', archived: '已归档' };
const actionTitles = { published: '上架课程', archived: '归档课程', delete: '删除课程' };
const actionNote = computed(() => {
  if (action.value === 'delete') return '删除后无法恢复。已有班级、作业或学习记录引用的课程无法删除，可改为归档。';
  if (action.value === 'archived') return '归档后关闭课程学习入口，保留历史内容和学习记录。';
  return target.value?.schoolId ? '机构课程上架后仅授权班级学生可学习。' : '公共课程上架后可匿名浏览。';
});

function label(value: string) {
  return statusLabels[value] || value;
}

function date(value?: string) {
  if (!value || value.startsWith('0001-') || !Number.isFinite(Date.parse(value))) return '—';
  return new Date(value).toLocaleString('zh-CN');
}

function sourceName(row: AdminCourseRow) {
  return row.course.schoolId ? row.schoolName || `机构 ${row.course.schoolId}` : '公共课程';
}

function mediaURL(value: string) {
  if (!value.trim()) return true;
  try {
    const url = new URL(value, 'https://starpage.invalid');
    return !/[\\\r\n\t]/.test(value) && !value.startsWith('//') && ['http:', 'https:'].includes(url.protocol)
      && !url.username && !url.password && (value.startsWith('/') || /^https?:\/\//.test(value));
  } catch {
    return false;
  }
}

async function load() {
  const version = ++listVersion;
  loading.value = true;
  error.value = '';
  try {
    const data = await api.get<AdminCourseRow[]>('/api/admin/v1/courses', {
      q: search.value, status: status.value, schoolId: school.value,
    });
    if (disposed || version !== listVersion) return;
    courses.value = data;
    loaded.value = true;
    page.value = Math.min(page.value, pages.value);
  } catch (failure) {
    if (!disposed && version === listVersion) error.value = formatApiError(failure);
  } finally {
    if (version === listVersion) loading.value = false;
  }
}

async function loadSchools() {
  const version = ++schoolVersion;
  schoolLoading.value = true;
  schoolError.value = '';
  try {
    const data = await api.get<AdminCourseSchool[]>('/api/admin/v1/course-schools');
    if (!disposed && version === schoolVersion) schools.value = data;
  } catch (failure) {
    if (!disposed && version === schoolVersion) schoolError.value = formatApiError(failure);
  } finally {
    if (version === schoolVersion) schoolLoading.value = false;
  }
}

async function loadLearning() {
  const version = ++learningVersion;
  learningLoading.value = true;
  learningError.value = '';
  try {
    const data = await api.get<AdminLearningAnalytics>('/api/admin/v1/learning-analytics');
    if (!disposed && version === learningVersion) learning.value = data;
  } catch (failure) {
    if (!disposed && version === learningVersion) learningError.value = formatApiError(failure);
  } finally {
    if (version === learningVersion) learningLoading.value = false;
  }
}

function searchCourses() {
  page.value = 1;
  const term = query.value.trim();
  if (term === search.value) void load();
  else search.value = term;
}

function resetFilters() {
  query.value = '';
  search.value = '';
  school.value = '';
  status.value = 'all';
}

function emptyLesson(): Lesson {
  return { id: '', title: '', summary: '', content: '', durationMinutes: 40, videoUrl: '', sort: form.lessons.length + 1 };
}

function openCourse(row?: AdminCourseRow) {
  if (saving.value || checking.value || !session.can('courses.write')) return;
  if (needsCheck.value) {
    actionOpen.value = true;
    return;
  }
  const value = row?.course;
  editing.value = value ? { ...value } : null;
  Object.assign(form, {
    schoolId: value?.schoolId || '', title: value?.title || '', summary: value?.summary || '',
    coverUrl: value?.coverUrl || '', grade: value?.grade || '', category: value?.category || '',
    level: value?.level || '', status: value?.status || 'draft', featured: value?.featured ?? false,
    teacherName: value?.teacherName || '', teacherTitle: value?.teacherTitle || '',
    lessons: (value?.lessons || []).map(lesson => ({ ...lesson })),
  });
  if (!value) form.lessons.push(emptyLesson());
  original.value = JSON.stringify(form);
  confirmed.value = false;
  invalidField.value = '';
  actionError.value = '';
  courseOpen.value = true;
}

function focusLesson(index: number) {
  void nextTick(() => {
    editor.value?.querySelector<HTMLElement>(`#course-lesson-title-${index}`)?.focus();
  });
}

function jumpToLesson(event: Event) {
  const select = event.target as HTMLSelectElement;
  focusLesson(Number(select.value));
  select.value = '';
}

function addLesson() {
  if (saving.value || needsCheck.value || form.lessons.length >= 100) return;
  form.lessons.push(emptyLesson());
  focusLesson(form.lessons.length - 1);
}

function moveLesson(index: number, offset: number) {
  const destination = index + offset;
  if (saving.value || needsCheck.value || destination < 0 || destination >= form.lessons.length) return;
  const [lesson] = form.lessons.splice(index, 1);
  form.lessons.splice(destination, 0, lesson);
  form.lessons.forEach((item, i) => item.sort = i + 1);
  focusLesson(destination);
}

function removeLesson(index: number) {
  if (saving.value || needsCheck.value) return;
  form.lessons.splice(index, 1);
  form.lessons.forEach((item, i) => item.sort = i + 1);
  if (form.lessons.length) focusLesson(Math.min(index, form.lessons.length - 1));
  else editor.value?.querySelector<HTMLElement>('#course-add-lesson')?.focus();
}

function closeEditor() {
  if (saving.value || checking.value) return;
  if (dirty.value && !needsCheck.value) {
    discardOpen.value = true;
    return;
  }
  courseOpen.value = false;
}

function discard() {
  discardOpen.value = false;
  courseOpen.value = false;
  original.value = JSON.stringify(form);
}

function invalid(field: string, message: string) {
  invalidField.value = field;
  return message;
}

function validate() {
  if (!form.title.trim() || [...form.title.trim()].length > 80) return invalid('title', '课程标题需为 1–80 个字符。');
  if (schoolLoading.value || schoolError.value) return '请先成功读取机构来源后保存。';
  if (!mediaURL(form.coverUrl)) return invalid('cover', '封面地址格式无效。');
  if (form.status === 'published' && !form.lessons.length) return invalid('add', '上架课程至少需要一个完整课时。');
  for (const [index, lesson] of form.lessons.entries()) {
    const prefix = `第 ${index + 1} 课时`;
    if (!lesson.title.trim()) return invalid(`title-${index}`, `${prefix}标题尚未填写，保存不会自动删除该课时。`);
    if (!Number.isInteger(lesson.durationMinutes) || lesson.durationMinutes < 0 || lesson.durationMinutes > 1440) {
      return invalid(`duration-${index}`, `${prefix}时长需为 0–1440 分钟整数。`);
    }
    if (!mediaURL(lesson.videoUrl || '')) return invalid(`video-${index}`, `${prefix}视频地址格式无效。`);
    if (form.status === 'published' && !lesson.content?.trim() && !lesson.videoUrl?.trim()) {
      return invalid(`content-${index}`, `${prefix}需提供教学正文或视频。`);
    }
  }
  if (!confirmed.value) return '请确认课程来源、发布状态和课时变更。';
  return '';
}

function requiresInspection(failure: unknown) {
  return !(failure instanceof ApiError) || failure.commitUnconfirmed || failure.status >= 500 || failure.status === 409;
}

async function saveCourse() {
  if (saving.value || checking.value || needsCheck.value || !session.can('courses.write')) return;
  actionError.value = validate();
  if (actionError.value) {
    await nextTick();
    const selector = invalidField.value === 'add' ? '#course-add-lesson' : '[aria-invalid="true"]';
    editor.value?.querySelector<HTMLElement>(selector)?.focus();
    return;
  }
  const current = editing.value;
  const body = {
    ...form,
    lessons: form.lessons.map((lesson, index) => ({ ...lesson, sort: index + 1 })),
    ...(current ? { expectedUpdatedAt: current.updatedAt || '0001-01-01T00:00:00Z' } : {}),
  };
  saving.value = true;
  try {
    const saved = current
      ? await api.patch<AdminCourse>(`/api/admin/v1/courses/${encodeURIComponent(current.id)}`, body)
      : await api.post<AdminCourse>('/api/admin/v1/courses', body);
    if (disposed) return;
    original.value = JSON.stringify(form);
    courseOpen.value = false;
    message.value = `课程《${saved.title}》已保存，${label(saved.status)}。`;
  } catch (failure) {
    if (disposed) return;
    needsCheck.value = requiresInspection(failure);
    actionError.value = needsCheck.value ? '保存结果未确认或课程已变化，请查询最新课程核对，不要直接重建或覆盖。' : formatApiError(failure);
    if (needsCheck.value) {
      target.value = current || { id: '', title: form.title.trim() };
      checked.value = false;
      inspection.value = null;
      actionOpen.value = true;
    }
  } finally {
    saving.value = false;
  }
  if (!disposed && !needsCheck.value && !actionError.value) {
    await load();
    void loadLearning();
  }
}

function openAction(kind: CourseAction, course: AdminCourse) {
  if (saving.value || checking.value || !session.can('courses.write')) return;
  if (!needsCheck.value) {
    target.value = { ...course };
    action.value = kind;
    actionError.value = '';
    actionConfirmed.value = false;
    titleConfirmation.value = '';
  }
  actionOpen.value = true;
}

async function executeAction() {
  const current = target.value;
  if (saving.value || checking.value || needsCheck.value || !current || !session.can('courses.write')) return;
  if (!actionConfirmed.value || (action.value === 'delete' && titleConfirmation.value !== current.title)) {
    actionError.value = '请确认操作，删除需输入完整课程标题。';
    return;
  }
  saving.value = true;
  actionError.value = '';
  try {
    const path = `/api/admin/v1/courses/${encodeURIComponent(current.id)}`;
    if (action.value === 'delete') await api.delete(path);
    else await api.patch(path + '/status', { status: action.value, expectedUpdatedAt: current.updatedAt || '0001-01-01T00:00:00Z' });
    if (disposed) return;
    actionOpen.value = false;
    message.value = action.value === 'delete' ? '课程已删除。' : `课程已${action.value === 'published' ? '上架' : '归档'}。`;
  } catch (failure) {
    if (disposed) return;
    needsCheck.value = requiresInspection(failure);
    checked.value = false;
    inspection.value = null;
    actionError.value = needsCheck.value ? '结果未确认或记录状态发生变化，请先查询核对。' : formatApiError(failure);
  } finally {
    saving.value = false;
  }
  if (!disposed && !needsCheck.value && !actionError.value) {
    await load();
    void loadLearning();
  }
}

async function inspect() {
  if (saving.value || checking.value) return;
  checking.value = true;
  checked.value = false;
  inspection.value = null;
  actionError.value = '';
  try {
    const values = await api.get<AdminCourseRow[]>('/api/admin/v1/courses', { q: target.value?.id || target.value?.title, status: 'all' });
    if (disposed) return;
    inspection.value = values.find(row => target.value?.id ? row.course.id === target.value.id : row.course.title === target.value?.title) || null;
    checked.value = true;
  } catch (failure) {
    if (!disposed) actionError.value = `查询失败：${formatApiError(failure)}`;
  } finally {
    checking.value = false;
  }
}

function accept() {
  if (!checked.value || checking.value) return;
  needsCheck.value = false;
  actionOpen.value = false;
  courseOpen.value = false;
  original.value = JSON.stringify(form);
  message.value = '已完成查询。需要继续编辑时，请从最新列表重新打开课程。';
  void load();
}

function openPreview(row: AdminCourseRow) {
  preview.value = { ...row, course: { ...row.course, lessons: row.course.lessons?.map(lesson => ({ ...lesson })) } };
  previewIndex.value = 0;
  mediaError.value = '';
  coverFailed.value = false;
  previewOpen.value = true;
}

async function exportLearning() {
  if (exporting.value || !session.can('courses.export')) return;
  exporting.value = true;
  exportError.value = '';
  exportMessage.value = '';
  try {
    await downloadFile('/api/admin/v1/learning-analytics/export', 'starpage-learning-analytics.csv');
    if (!disposed) exportMessage.value = '学情汇总已导出。导出时重新计算，数据时点可能晚于页面。';
  } catch (failure) {
    if (!disposed) exportError.value = formatApiError(failure);
  } finally {
    exporting.value = false;
  }
}

watch([status, school, search], () => {
  page.value = 1;
  loaded.value = false;
  void load();
});
watch(form, () => {
  confirmed.value = false;
  invalidField.value = '';
  if (courseOpen.value && !needsCheck.value) actionError.value = '';
}, { flush: 'sync' });
watch(previewIndex, () => mediaError.value = '');
watch(previewOpen, open => {
  if (!open) preview.value = null;
});

onMounted(() => {
  void load();
  void loadSchools();
  void loadLearning();
});
onBeforeRouteLeave(() => session.signedIn === false || (!saving.value && !checking.value && !needsCheck.value && !(courseOpen.value && dirty.value)));
onBeforeUnmount(() => {
  disposed = true;
  listVersion++;
  schoolVersion++;
  learningVersion++;
});
</script>

<template>
  <div class="course-console">
    <header class="admin-page-head">
      <h2>课程管理</h2>
      <div class="admin-head-actions">
        <button class="admin-secondary" :disabled="loading || saving" @click="load">
          <AdminIcon name="refresh" :size="17" />{{ loading ? '刷新中…' : '刷新课程' }}
        </button>
        <button v-if="session.can('courses.write')" class="admin-primary" :disabled="saving || checking" @click="openCourse()">
          <AdminIcon name="plus" :size="18" />新建课程
        </button>
      </div>
    </header>

    <div class="admin-panel course-metrics" :aria-busy="loading">
      <article>
        <AdminIcon name="book" :size="22" />
        <span>当前筛选课程</span>
        <strong>{{ loaded ? stats.total : '—' }}</strong>
      </article>
      <article>
        <AdminIcon name="course" :size="22" />
        <span>公共课程已上架</span>
        <strong>{{ loaded ? stats.public : '—' }}</strong>
      </article>
      <article>
        <AdminIcon name="building" :size="22" />
        <span>机构课程已上架</span>
        <strong>{{ loaded ? stats.school : '—' }}</strong>
      </article>
    </div>

    <div v-if="needsCheck" class="console-error" role="alert">
      课程操作结果待核对。<button @click="actionOpen = true">查询本次操作</button>
    </div>
    <div v-else-if="message" class="console-message" role="status">{{ message }}</div>

    <section class="admin-panel course-directory">
      <form class="console-filters" @submit.prevent="searchCourses">
        <label>搜索课程<input v-model="query" type="search" placeholder="标题、教师、分类或 ID" /></label>
        <label>课程状态
          <select v-model="status" :disabled="saving">
            <option value="all">全部状态</option>
            <option v-for="(text, value) in statusLabels" :key="value" :value="value">{{ text }}</option>
          </select>
        </label>
        <label>课程来源
          <select v-model="school" :disabled="schoolLoading || saving">
            <option value="">{{ schoolLoading ? '读取来源…' : '全部来源' }}</option>
            <option value="public">仅公共课程</option>
            <option v-for="org in schools" :key="org.id" :value="org.id">{{ org.name }}</option>
          </select>
        </label>
        <button class="admin-primary" :disabled="saving">
          <AdminIcon name="search" :size="17" />搜索
        </button>
        <button type="button" class="admin-secondary" :disabled="saving || (!filtered && !query)" @click="resetFilters">重置</button>
      </form>
      <div v-if="schoolError" class="console-error" role="alert">
        机构来源读取失败：{{ schoolError }}<button @click="loadSchools">重试机构来源</button>
      </div>
      <div v-if="error" class="console-error" role="alert">
        <span>课程列表读取失败：{{ error }}<template v-if="loaded">。当前显示上次读取结果。</template></span>
        <button @click="load">重试课程列表</button>
      </div>

      <p v-if="loading && !loaded" class="console-loading" role="status">读取课程列表…</p>
      <div v-else-if="loaded && visible.length" class="console-table-wrap" tabindex="0" role="region" aria-label="课程列表" :aria-busy="loading">
        <table class="admin-table course-table course-catalog">
          <colgroup>
            <col /><col class="course-source-column" /><col class="course-status-column" />
            <col class="course-duration-column" /><col class="course-teacher-column" />
            <col class="course-actions-column" :class="{ 'read-only': !session.can('courses.write') }" />
          </colgroup>
          <thead>
            <tr>
              <th scope="col">课程</th><th scope="col">来源与访问范围</th><th scope="col">状态</th>
              <th scope="col">课时 / 时长</th><th scope="col">教师</th><th scope="col">操作</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="row in visible" :key="row.course.id">
              <td class="course-name">
                <strong>{{ row.course.title }}</strong>
                <small v-if="row.course.grade || row.course.category || row.course.level">
                  {{ [row.course.grade, row.course.category, row.course.level].filter(Boolean).join(' · ') }}
                </small>
                <code>{{ row.course.id }}</code>
              </td>
              <td>
                {{ sourceName(row) }}
                <small>{{ row.course.schoolId ? '机构课程，仅限授权班级' : row.course.status === 'published' ? '可匿名访问' : '上架后可匿名访问' }}</small>
              </td>
              <td class="course-state">
                <span class="admin-status" :class="row.course.status">{{ label(row.course.status) }}</span>
                <small v-if="row.course.featured">推荐配置</small>
              </td>
              <td>{{ row.course.lessonCount }} 课时<small>{{ row.course.durationMinutes }} 分钟</small></td>
              <td>
                <span class="course-compact-label" aria-hidden="true">教师</span>
                {{ row.course.teacherName || '未填写' }}
                <small v-if="row.course.teacherTitle">{{ row.course.teacherTitle }}</small>
              </td>
              <td class="course-controls">
                <div class="course-actions">
                  <button class="admin-text-btn" @click="openPreview(row)">
                    <AdminIcon name="eye" :size="16" />预览课时
                  </button>
                  <template v-if="session.can('courses.write')">
                    <button class="admin-text-btn" :disabled="saving" @click="openCourse(row)">编辑课程</button>
                    <button class="admin-text-btn" :disabled="saving" @click="openAction(row.course.status === 'published' ? 'archived' : 'published', row.course)">
                      {{ row.course.status === 'published' ? '归档' : '上架' }}
                    </button>
                    <button class="admin-text-btn danger" :disabled="saving" @click="openAction('delete', row.course)">删除</button>
                  </template>
                </div>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
      <div v-else-if="loaded && !error" class="console-empty course-empty" role="status">
        <AdminIcon :name="filtered ? 'search' : 'book'" :size="28" />
        <span>{{ filtered ? '没有匹配课程，请调整筛选条件。' : '暂无课程。' }}</span>
        <button v-if="filtered" class="admin-secondary" @click="resetFilters">清除筛选条件</button>
      </div>
      <nav v-if="loaded && pages > 1" class="console-pagination" aria-label="课程分页">
        <button class="admin-secondary" :disabled="page <= 1" @click="page--">上一页</button>
        <span>{{ page }} / {{ pages }}</span>
        <button class="admin-secondary" :disabled="page >= pages" @click="page++">下一页</button>
      </nav>
    </section>

    <section class="admin-panel course-learning">
      <header class="admin-panel-head">
        <div>
          <h3>平台学情汇总</h3>
          <p>统计有效机构及有效师生，完成率按有可学习课程的学生平均。</p>
        </div>
        <div class="admin-head-actions">
          <button class="admin-secondary" :disabled="learningLoading" @click="loadLearning">
            <AdminIcon name="refresh" :size="17" />{{ learningLoading ? '计算中…' : '刷新学情' }}
          </button>
          <button v-if="session.can('courses.export')" class="admin-primary" :disabled="exporting" @click="exportLearning">
            <AdminIcon name="download" :size="17" />{{ exporting ? '导出中…' : '导出学情' }}
          </button>
        </div>
      </header>
      <div v-if="learningError" class="console-error" role="alert">
        <span>学情读取失败：{{ learningError }}<template v-if="learning">。当前显示上次汇总。</template></span>
        <button @click="loadLearning">重试学情</button>
      </div>
      <div v-if="exportError" class="console-error" role="alert">学情导出失败：{{ exportError }}</div>
      <div v-else-if="exportMessage" class="console-message" role="status">{{ exportMessage }}</div>
      <p v-if="learningLoading && !learning" class="console-loading" role="status">正在计算学情…</p>
      <template v-if="learning">
        <div class="course-learning-metrics" :aria-busy="learningLoading">
          <div><span><strong>{{ learning.students }}</strong> 学生</span><span>{{ learning.teachers }} 教师</span></div>
          <div><span><strong>{{ learning.activeWeek }}</strong> 人近 7 日活跃</span><span>{{ learning.activeMonth }} 人近 30 日活跃</span></div>
          <div><span><strong>{{ learning.submitted }}</strong> 份作业提交</span><span>{{ learning.reviewed }} 份已点评</span></div>
          <div class="course-rate">
            <span>学生平均完成率 {{ learning.completionRate }}%</span>
            <progress :value="learning.completionRate" max="100" aria-label="学生平均完成率" />
          </div>
        </div>
        <p class="course-generated">
          <span>有效机构 {{ learning.organizations }} 家</span>
          <span>生成于 {{ date(learning.generatedAt) }}</span>
        </p>
        <div v-if="learning.rows.length" class="console-table-wrap" tabindex="0" role="region" aria-label="机构学情">
          <table class="admin-table course-table course-analytics">
            <thead>
              <tr>
                <th scope="col">机构</th><th scope="col">学生 / 教师</th><th scope="col">7 / 30 日活跃</th>
                <th scope="col">作品 / 已发布</th><th scope="col">课程 / 作业</th>
                <th scope="col">提交 / 点评</th><th scope="col">完成率</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="row in learning.rows" :key="row.organizationId">
                <td class="course-name"><strong>{{ row.organization }}</strong><code>{{ row.code }}</code></td>
                <td><span class="course-compact-label" aria-hidden="true">学生 / 教师</span>{{ row.students }} / {{ row.teachers }}</td>
                <td><span class="course-compact-label" aria-hidden="true">7 / 30 日活跃</span>{{ row.activeWeek }} / {{ row.activeMonth }}</td>
                <td><span class="course-compact-label" aria-hidden="true">作品 / 已发布</span>{{ row.works }} / {{ row.published }}</td>
                <td><span class="course-compact-label" aria-hidden="true">课程 / 作业</span>{{ row.courses }} / {{ row.assignments }}</td>
                <td><span class="course-compact-label" aria-hidden="true">提交 / 点评</span>{{ row.submitted }} / {{ row.reviewed }}</td>
                <td><span class="course-compact-label" aria-hidden="true">完成率</span><strong>{{ row.completionRate }}%</strong></td>
              </tr>
            </tbody>
          </table>
        </div>
        <p v-else class="console-empty">暂无有效机构学情。</p>
      </template>
    </section>

    <AdminModal
      :open="courseOpen" :title="editing ? '编辑课程' : '新建课程'" width="980px"
      :busy="saving || checking" @close="closeEditor"
    >
      <div v-if="courseOpen" ref="editor" class="course-editor">
        <section>
          <header class="course-section-head">
            <h3>课程信息</h3>
            <span v-if="editing" class="console-help">最近更新 {{ date(editing.updatedAt) }}</span>
          </header>
          <fieldset class="course-fields" :disabled="saving || needsCheck">
            <label class="admin-field">
              <span>课程标题<small aria-hidden="true">{{ form.title.length }} / 80</small></span>
              <input v-model="form.title" maxlength="80" required :aria-invalid="invalidField === 'title'" />
            </label>
            <label class="admin-field">
              <span>封面地址</span>
              <input v-model="form.coverUrl" maxlength="2048" placeholder="站内路径或 https:// 地址" :aria-invalid="invalidField === 'cover'" />
            </label>
            <label class="admin-field full">
              <span>课程简介<small aria-hidden="true">{{ form.summary.length }} / 400</small></span>
              <textarea v-model="form.summary" maxlength="400" rows="3" />
            </label>
            <label class="admin-field course-third"><span>适用年级</span><input v-model="form.grade" maxlength="40" /></label>
            <label class="admin-field course-third"><span>分类</span><input v-model="form.category" maxlength="40" /></label>
            <label class="admin-field course-third"><span>难度 / 层级</span><input v-model="form.level" maxlength="40" /></label>
            <label class="admin-field"><span>授课教师</span><input v-model="form.teacherName" maxlength="30" /></label>
            <label class="admin-field"><span>教师头衔</span><input v-model="form.teacherTitle" maxlength="40" /></label>
          </fieldset>
        </section>

        <section>
          <header class="course-section-head"><h3>发布设置</h3></header>
          <fieldset class="course-fields" :disabled="saving || needsCheck">
            <label class="admin-field">
              <span>所属来源</span>
              <select v-model="form.schoolId" :disabled="schoolLoading || !!schoolError">
                <option value="">公共课程</option>
                <option v-if="form.schoolId && !schools.some(org => org.id === form.schoolId)" :value="form.schoolId" disabled>
                  机构 {{ form.schoolId }}
                </option>
                <option v-for="org in schools" :key="org.id" :value="org.id">{{ org.name }} · {{ org.code }}</option>
              </select>
            </label>
            <label class="admin-field">
              <span>发布状态</span>
              <select v-model="form.status">
                <option v-for="(text, value) in statusLabels" :key="value" :value="value">{{ text }}</option>
              </select>
            </label>
            <label class="console-check full">
              <input v-model="form.featured" type="checkbox" />
              <span>推荐展示（公共目录仅展示公开且已上架课程）</span>
            </label>
          </fieldset>
          <div v-if="schoolError" class="console-error" role="alert">
            来源读取失败，保存已暂停。<button @click="loadSchools">重新读取来源</button>
          </div>
          <p v-else-if="schoolLoading" class="console-help" role="status">正在读取机构来源…</p>
          <p v-else class="course-note">
            {{ form.schoolId ? '机构课程上架后仅授权班级学生可学习。' : '公共课程上架后可匿名浏览。' }}
            已有班级、作业或学习记录时不能改变来源。
          </p>
        </section>

        <section class="course-lessons">
          <header class="course-section-head">
            <h3>课时编排</h3>
            <span class="console-help">{{ form.lessons.length }} / 100 课时 · {{ totalMinutes }} 分钟</span>
            <label v-if="form.lessons.length > 1" class="admin-field course-jump">
              <select aria-label="跳转课时" @change="jumpToLesson">
                <option value="" disabled selected>跳转课时</option>
                <option v-for="(lesson, index) in form.lessons" :key="lesson.id || index" :value="index">
                  {{ index + 1 }} · {{ lesson.title || '未填写标题' }}
                </option>
              </select>
            </label>
            <button id="course-add-lesson" class="admin-secondary" :disabled="saving || needsCheck || form.lessons.length >= 100" @click="addLesson">
              <AdminIcon name="plus" :size="17" />添加课时
            </button>
          </header>
          <p class="console-help">课时标题必填，上架时每课时需填写教学正文或视频地址。有学习记录的课时不能移除。</p>
          <p v-if="!form.lessons.length" class="course-note">暂无课时。上架前请至少添加一个完整课时。</p>
          <fieldset
            v-for="(lesson, index) in form.lessons" :key="lesson.id || index"
            class="course-lesson" :aria-labelledby="`course-lesson-heading-${index}`" :disabled="saving || needsCheck"
          >
            <header class="course-section-head">
              <h4 :id="`course-lesson-heading-${index}`">第 {{ index + 1 }} 课时</h4>
              <div class="course-actions">
                <button class="admin-secondary small" :disabled="index === 0" @click="moveLesson(index, -1)">
                  <AdminIcon name="arrow-up" :size="15" />上移
                </button>
                <button class="admin-secondary small" :disabled="index === form.lessons.length - 1" @click="moveLesson(index, 1)">
                  <AdminIcon name="arrow-down" :size="15" />下移
                </button>
                <button class="admin-text-btn danger" @click="removeLesson(index)">移除课时</button>
              </div>
            </header>
            <div class="course-fields">
              <label class="admin-field course-wide">
                <span>课时标题</span>
                <input
                  :id="`course-lesson-title-${index}`" v-model="lesson.title" maxlength="80" required
                  :aria-invalid="invalidField === `title-${index}`"
                />
              </label>
              <label class="admin-field course-third">
                <span>时长（分钟）</span>
                <input v-model.number="lesson.durationMinutes" type="number" min="0" max="1440" step="1" :aria-invalid="invalidField === `duration-${index}`" />
              </label>
              <label class="admin-field"><span>课时简介</span><input v-model="lesson.summary" maxlength="300" /></label>
              <label class="admin-field">
                <span>视频地址</span>
                <input v-model="lesson.videoUrl" maxlength="2048" placeholder="站内路径或 https:// 地址" :aria-invalid="invalidField === `video-${index}`" />
              </label>
              <label class="admin-field full">
                <span>教学正文 / 资源说明<small aria-hidden="true">{{ lesson.content?.length ?? 0 }} / 2000</small></span>
                <textarea v-model="lesson.content" maxlength="2000" rows="4" :aria-invalid="invalidField === `content-${index}`" />
              </label>
            </div>
          </fieldset>
        </section>
      </div>
      <template #footer>
        <div v-if="actionError && !needsCheck" class="console-error course-save-error" role="alert">{{ actionError }}</div>
        <label v-if="!needsCheck" class="console-check course-confirm-save">
          <input v-model="confirmed" type="checkbox" :disabled="saving || schoolLoading || !!schoolError" />
          <span>已核对来源、发布状态与课时变更，确认保存。</span>
        </label>
        <button class="admin-secondary" :disabled="saving || checking" @click="closeEditor">关闭</button>
        <button v-if="needsCheck" class="admin-primary" @click="actionOpen = true">查询本次操作</button>
        <button v-else class="admin-primary" :disabled="saving || !confirmed || schoolLoading || !!schoolError" @click="saveCourse">
          {{ saving ? '保存中…' : '保存课程' }}
        </button>
      </template>
    </AdminModal>

    <AdminModal
      :open="actionOpen" :title="needsCheck ? '核对课程结果' : actionTitles[action]"
      width="620px" :busy="saving || checking" @close="actionOpen = false"
    >
      <div class="course-editor course-confirm">
        <header>
          <h3>{{ target?.title }}</h3>
          <code v-if="target?.id">{{ target.id }}</code>
        </header>
        <div v-if="actionError" class="console-error" role="alert">{{ actionError }}</div>
        <template v-if="needsCheck">
          <button class="admin-secondary" :disabled="checking" @click="inspect">
            <AdminIcon name="search" :size="17" />{{ checking ? '查询中…' : '查询最新课程' }}
          </button>
          <div v-if="inspection" class="course-inspection" role="status">
            <strong>{{ inspection.course.title }}</strong>
            <code>{{ inspection.course.id }}</code>
            <span>{{ sourceName(inspection) }} · {{ label(inspection.course.status) }} · {{ inspection.course.lessonCount }} 课时</span>
            <span class="console-help">最近更新 {{ date(inspection.course.updatedAt) }}</span>
          </div>
          <p v-else-if="checked" class="course-note" role="status">未找到匹配课程，创建或删除结果需结合审计核对。</p>
        </template>
        <template v-else>
          <p class="course-note" :class="{ 'course-danger': action === 'delete' }">{{ actionNote }}</p>
          <label v-if="action === 'delete'" class="admin-field">
            <span>输入完整课程标题</span>
            <input v-model="titleConfirmation" :disabled="saving" autocomplete="off" />
          </label>
          <label class="console-check">
            <input v-model="actionConfirmed" type="checkbox" :disabled="saving" />
            <span>已核对课程与影响，确认执行。</span>
          </label>
        </template>
      </div>
      <template #footer>
        <button class="admin-secondary" :disabled="saving || checking" @click="actionOpen = false">关闭</button>
        <button v-if="needsCheck" class="admin-primary" :disabled="!checked || checking" @click="accept">已核对，重新读取列表</button>
        <button v-else class="admin-primary" :class="{ danger: action === 'delete' }" :disabled="saving || !actionConfirmed" @click="executeAction">
          {{ saving ? '处理中…' : '确认执行' }}
        </button>
      </template>
    </AdminModal>

    <AdminModal :open="previewOpen" title="课程预览" width="900px" @close="previewOpen = false">
      <div v-if="preview" class="course-preview">
        <header class="course-preview-intro">
          <img
            v-if="preview.course.coverUrl && !coverFailed" v-media-src="preview.course.coverUrl"
            alt="课程封面" @error="coverFailed = true"
          />
          <div>
            <h3>{{ preview.course.title }}</h3>
            <p>
              <span class="admin-status" :class="preview.course.status">{{ label(preview.course.status) }}</span>
              {{ sourceName(preview) }} · {{ preview.course.teacherName || '教师未填写' }}
            </p>
            <a
              v-if="!preview.course.schoolId && preview.course.status === 'published'"
              :href="`${SITE_BASE_URL}/edu/courses/${encodeURIComponent(preview.course.id)}`" target="_blank" rel="noopener"
            >
              查看公共课程<AdminIcon name="external" :size="15" />
            </a>
          </div>
        </header>
        <div v-if="coverFailed" class="console-error" role="alert">
          封面读取失败，请核对资源地址与访问权限。<button @click="coverFailed = false">重试封面</button>
        </div>
        <p v-if="preview.course.summary">{{ preview.course.summary }}</p>
        <template v-if="previewLesson">
          <div class="course-preview-picker">
            <label class="admin-field">
              <span>选择课时</span>
              <select v-model.number="previewIndex">
                <option v-for="(lesson, index) in preview.course.lessons" :key="lesson.id || index" :value="index">
                  {{ index + 1 }} · {{ lesson.title }}
                </option>
              </select>
            </label>
            <button class="admin-icon-btn" aria-label="上一课时" :disabled="previewIndex === 0" @click="previewIndex--">
              <AdminIcon name="chevron-left" />
            </button>
            <button class="admin-icon-btn" aria-label="下一课时" :disabled="previewIndex + 1 >= (preview.course.lessons?.length || 0)" @click="previewIndex++">
              <AdminIcon name="chevron-right" />
            </button>
          </div>
          <article>
            <h4>{{ previewLesson.title }} · {{ previewLesson.durationMinutes }} 分钟</h4>
            <p v-if="previewLesson.summary" class="console-help">{{ previewLesson.summary }}</p>
            <video
              v-if="previewLesson.videoUrl && !mediaError" :key="previewLesson.id + previewLesson.videoUrl"
              v-media-src="previewLesson.videoUrl" controls playsinline preload="metadata" :aria-label="previewLesson.title"
              @error="mediaError = '视频读取失败，请核对资源地址与访问权限。'"
            />
            <div v-if="mediaError" class="console-error" role="alert">
              {{ mediaError }}<button @click="mediaError = ''">重试视频</button>
            </div>
            <p class="course-content">{{ previewLesson.content || '本课时未填写教学正文。' }}</p>
          </article>
        </template>
        <p v-else class="course-note">尚无课时。</p>
      </div>
    </AdminModal>

    <AdminModal :open="discardOpen" title="放弃未保存课程？" width="440px" @close="discardOpen = false">
      <p class="course-note">本次填写的课程与课时将丢弃，服务器内容不会改变。</p>
      <template #footer>
        <button class="admin-secondary" @click="discardOpen = false">继续编辑</button>
        <button class="admin-primary danger" @click="discard">放弃修改</button>
      </template>
    </AdminModal>
  </div>
</template>
