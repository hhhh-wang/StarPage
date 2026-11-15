import { onBeforeUnmount, ref, watch } from 'vue';
import { ApiError, formatApiError } from '@starpage/api-client';
import { useSiteApi, useSiteAuth } from './useSiteApi';
import type { Course, CourseLearningProgress } from '~/types';
export function useCourseStudy(options: { course: () => Course | null | undefined; id: () => string }) {
  const api = useSiteApi(), auth = useSiteAuth();
  const progress = ref<CourseLearningProgress | null>(null), loading = ref(false), error = ref(''), savingID = ref('');
  const needsCheck = ref(false), message = ref('');
  let version = 0, disposed = false;
  async function load() {
    if (!auth.user.value || !options.course() || savingID.value || disposed) return false;
    const current = ++version, id = options.id(), user = auth.user.value.id; loading.value = true; error.value = '';
    try { const value = await api.get<CourseLearningProgress>(`/api/v1/me/course-progress/${encodeURIComponent(id)}`); if (disposed || current !== version || user !== auth.user.value?.id || id !== options.id()) return false; progress.value = value; needsCheck.value = false; return true; }
    catch (failure) { if (!disposed && current === version) error.value = `学习进度读取失败：${formatApiError(failure)}`; return false; }
    finally { if (current === version) loading.value = false; }
  }
  async function toggle(lessonID: string) {
    if (savingID.value || loading.value || needsCheck.value || !options.course()?.lessons?.some(item => item.id === lessonID)) return;
    const requestedID = options.id();
    await auth.load();
    if (disposed || requestedID !== options.id()) return;
    if (auth.loadError.value) { error.value = '请先重试读取登录状态。'; return; }
    if (!auth.user.value) { await navigateTo({ path: '/login', query: { redirect: `/edu/courses/${encodeURIComponent(options.id())}` } }); return; }
    if (savingID.value || loading.value || needsCheck.value) return;
    if ((!progress.value || error.value) && !await load()) return;
    if (savingID.value || requestedID !== options.id() || !progress.value || !options.course()?.lessons?.some(item => item.id === lessonID)) return;
    const current = ++version, id = options.id(), user = auth.user.value.id, completed = progress.value!.completedLessonIds.includes(lessonID);
    const path = `/api/v1/me/course-progress/${encodeURIComponent(id)}/lessons/${encodeURIComponent(lessonID)}/complete`;
    savingID.value = lessonID; message.value = ''; error.value = '';
    try { const value = completed ? await api.delete<CourseLearningProgress>(path) : await api.post<CourseLearningProgress>(path); if (disposed || current !== version || id !== options.id() || user !== auth.user.value?.id) return; progress.value = value; message.value = completed ? '已取消本课时完成标记。' : '本课时已完成，进度已保存。'; }
    catch (failure) { if (disposed || current !== version) return; needsCheck.value = !(failure instanceof ApiError) || failure.commitUnconfirmed || failure.status >= 500; error.value = needsCheck.value ? '进度更新结果尚未确认，请先查询进度后再操作。' : formatApiError(failure); }
    finally { if (current === version) savingID.value = ''; }
  }
  watch(() => [options.id(), options.course()?.id, auth.user.value?.id], () => { version++; progress.value = null; error.value = ''; message.value = ''; loading.value = false; savingID.value = ''; needsCheck.value = false; if (auth.user.value && options.course()) void load(); });
  onBeforeUnmount(() => { disposed = true; version++; });
  return { progress, loading, error, savingID, needsCheck, message, load, toggle };
}
