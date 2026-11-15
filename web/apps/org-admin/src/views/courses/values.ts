import type { Course, OrgTemplate } from '../../types';

export type LessonDraft = { key: string; id: string; title: string; summary: string; durationMinutes: number | string; content: string; videoUrl: string };

export function requestKey() {
  if (typeof crypto.randomUUID === 'function') return crypto.randomUUID();
  return [...crypto.getRandomValues(new Uint8Array(16))].map(value => value.toString(16).padStart(2, '0')).join('');
}

export function safeMediaURL(value: string, base: string) {
  const text = value.trim();
  if (!text || text.length > 2048 || /[\\\u0000-\u0020]/.test(text) || text.startsWith('//')) return '';
  try {
    const url = new URL(text, base);
    if (!['http:', 'https:'].includes(url.protocol) || url.username || url.password) return '';
    if (!text.startsWith('/') && !/^https?:\/\//i.test(text)) return '';
    return url.href;
  } catch { return ''; }
}

export function localDateTime(value: Date) {
  const pad = (part: number) => String(part).padStart(2, '0');
  return `${value.getFullYear()}-${pad(value.getMonth() + 1)}-${pad(value.getDate())}T${pad(value.getHours())}:${pad(value.getMinutes())}`;
}

export function displayDate(value?: string) {
  if (!value || value.startsWith('0001-')) return '未提供';
  const date = new Date(value);
  if (!Number.isFinite(date.getTime())) return '时间不可读';
  return new Intl.DateTimeFormat('zh-CN', { year: 'numeric', month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit', hour12: false }).format(date);
}

export function blankLesson(): LessonDraft { return { key: requestKey(), id: '', title: '', summary: '', durationMinutes: 40, content: '', videoUrl: '' }; }

export function courseDraft(course?: Course) {
  return {
    title: course?.title ?? '', summary: course?.summary ?? '', grade: course?.grade ?? '三年级',
    category: course?.category ?? '校本课程', level: course?.level ?? '基础', status: course?.status || 'draft', coverUrl: course?.coverUrl ?? '',
    lessons: (course?.lessons || []).map(lesson => ({ key: requestKey(), id: lesson.id, title: lesson.title, summary: lesson.summary || '', durationMinutes: lesson.durationMinutes, content: lesson.content || '', videoUrl: lesson.videoUrl || '' })) as LessonDraft[],
  };
}

export function templateDraft(template?: OrgTemplate) {
  return { title: template?.title ?? '', type: template?.type || 'lesson-plan', grade: template?.grade ?? '三年级', subject: template?.subject ?? '语文', summary: template?.summary ?? '', content: template?.content ?? '', tags: (template?.tags || []).join('、'), status: template?.status || 'draft' };
}

export type CatalogKey = 'classes' | 'courses' | 'templates' | 'assignments' | 'members' | 'works';

export function catalogRows(key: CatalogKey, value: unknown, organizationId: string, canWriteCourses: boolean) {
  if (!Array.isArray(value)) throw new Error('收到的列表格式不完整，请重新读取。');
  const seen = new Set<string>();
  const strings = (items: unknown) => items == null ? [] : Array.isArray(items) && items.every(item => typeof item === 'string') ? [...new Set(items)] : null;
  return value.map(raw => {
    if (!raw || typeof raw !== 'object' || Array.isArray(raw)) throw new Error('目录记录不完整，请重新读取。');
    const row = { ...raw } as Record<string, any>;
    const id = key === 'members' ? row.member?.id : row.id;
    if (typeof id !== 'string' || !id || seen.has(id)) throw new Error('目录标识缺失或重复，请重新读取。');
    seen.add(id);
    if (key === 'courses') {
      if (row.schoolId ? row.schoolId !== organizationId : row.status !== 'published') throw new Error('课程超出当前机构的可访问范围，请重新读取。');
      if (row.lessons != null && !Array.isArray(row.lessons) || row.lessonCount > 0 && !Array.isArray(row.lessons)) throw new Error('课程课时未完整读取，请重新读取后编辑。');
      row.lessons = row.lessons || [];
    } else if (key === 'members') {
      if (row.member?.organizationId !== organizationId || row.user?.organizationId !== organizationId || row.member?.userId !== row.user?.id || row.member?.role !== 'teacher' || row.user?.role !== 'teacher') throw new Error('教师目录超出当前机构的可访问范围，请重新读取。');
    } else if (key !== 'works') {
      if (row.organizationId !== organizationId) throw new Error('目录记录超出当前机构的可访问范围，请重新读取。');
      if (key === 'templates') {
        if (!canWriteCourses && row.status !== 'published') throw new Error('当前账号只能读取已发布模板，请重新读取。');
        row.tags = strings(row.tags);
        if (!row.tags) throw new Error('模板标签格式不完整，请重新读取。');
      } else if (key === 'classes') {
        row.courseIds = strings(row.courseIds);
        if (!row.courseIds) throw new Error('班级课程目录不完整，请重新读取。');
      }
    }
    return row;
  });
}

export function coursePayload(draft: ReturnType<typeof courseDraft>, mediaBase: string) {
  const length = (value: string) => [...value.trim()].length;
  if (!length(draft.title) || length(draft.title) > 80) throw new Error('课程标题需为 1–80 个字符。');
  if (length(draft.summary) > 400 || [draft.grade, draft.category, draft.level].some(value => length(value) > 40)) throw new Error('课程简介最多 400 字，年级、分类和难度各最多 40 字。');
  if (!['draft', 'published', 'archived'].includes(draft.status)) throw new Error('请选择有效的课程状态。');
  if (draft.coverUrl.trim() && !safeMediaURL(draft.coverUrl, mediaBase)) throw new Error('请填写有效的封面地址。');
  if (draft.lessons.length > 100) throw new Error('一门课程最多 100 个课时。');
  if (draft.status === 'published' && !draft.lessons.length) throw new Error('发布课程至少需要一个完整课时。');
  const seen = new Set<string>();
  const lessons = draft.lessons.map((lesson, index) => {
    if (!length(lesson.title) || length(lesson.title) > 80) throw new Error(`第 ${index + 1} 课时标题需为 1–80 字，请补充或删除该课时。`);
    if (length(lesson.summary) > 300 || length(lesson.content) > 2000) throw new Error(`第 ${index + 1} 课时简介最多 300 字，正文最多 2000 字。`);
    if (String(lesson.durationMinutes).trim() === '' || !Number.isInteger(Number(lesson.durationMinutes)) || Number(lesson.durationMinutes) < 0 || Number(lesson.durationMinutes) > 1440) throw new Error(`第 ${index + 1} 课时时长需为 0–1440 的整数分钟。`);
    if (lesson.videoUrl.trim() && !safeMediaURL(lesson.videoUrl, mediaBase)) throw new Error(`第 ${index + 1} 课时的视频地址无效。`);
    if (draft.status === 'published' && !lesson.content.trim() && !lesson.videoUrl.trim()) throw new Error(`第 ${index + 1} 课时需提供教学正文或视频后再发布。`);
    if (lesson.id && seen.has(lesson.id)) throw new Error('课时标识重复，请重新读取课程。');
    if (lesson.id) seen.add(lesson.id);
    return { id: lesson.id, title: lesson.title.trim(), summary: lesson.summary.trim(), durationMinutes: Number(lesson.durationMinutes), content: lesson.content.trim(), videoUrl: lesson.videoUrl.trim(), sort: index + 1 };
  });
  return { title: draft.title.trim(), summary: draft.summary.trim(), grade: draft.grade.trim(), category: draft.category.trim(), level: draft.level.trim(), status: draft.status, coverUrl: draft.coverUrl.trim(), lessons };
}

export function templatePayload(draft: ReturnType<typeof templateDraft>) {
  const length = (value: string) => [...value.trim()].length;
  if (!length(draft.title) || length(draft.title) > 80) throw new Error('模板标题需为 1–80 个字符。');
  if (length(draft.grade) > 40 || length(draft.subject) > 40 || length(draft.summary) > 400 || length(draft.content) > 8000) throw new Error('请检查模板字段长度：年级/学科 40 字，说明 400 字，正文 8000 字。');
  if (!['lesson-plan', 'activity', 'worksheet', 'rubric'].includes(draft.type) || !['draft', 'published', 'archived'].includes(draft.status)) throw new Error('模板类型或状态无效。');
  if (draft.status === 'published' && !draft.content.trim()) throw new Error('发布给教师的模板需要填写正文。');
  const tags = [...new Set(draft.tags.split(/[、,，]/).map(value => value.trim()).filter(Boolean))];
  if (tags.length > 10 || tags.some(value => [...value].length > 20)) throw new Error('模板最多 10 个标签，每个标签最多 20 字。');
  return { title: draft.title.trim(), type: draft.type, grade: draft.grade.trim(), subject: draft.subject.trim(), summary: draft.summary.trim(), content: draft.content.trim(), tags, status: draft.status };
}
