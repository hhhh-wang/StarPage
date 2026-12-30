<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, reactive, ref, toRaw, watch } from 'vue';
import { onBeforeRouteLeave, useRoute, useRouter } from 'vue-router';
import { ApiError, formatApiError } from '@starpage/api-client';
import OrgIcon from '../components/OrgIcon.vue';
import OrgModal from '../components/OrgModal.vue';
import OrgUnknownCommandExitModal from '../components/OrgUnknownCommandExitModal.vue';
import WorkPreview from './works/WorkPreview.vue';
import { readPreview } from './works/model';
import type { OrgPreview } from './works/model';
import { api, API_BASE_URL } from '../lib/api';
import { orgCommandEndpoint, readCurriculumCommandResult } from '../lib/org-command-recovery';
import { useOrgSession } from '../stores/session';
import { useOrgToast } from '../stores/toast';
import type { Assignment, AssignmentSubmission, ClassGroup, Course, MemberView, OrgOperation, OrgTemplate, Work } from '../types';
import { blankLesson, catalogRows, courseDraft, coursePayload, displayDate, localDateTime, requestKey, safeMediaURL, templateDraft, templatePayload } from './courses/values';
import './courses/curriculum.css';

type Tab = 'classes' | 'courses' | 'templates' | 'assignments';
type Collection = Tab | 'members' | 'works';
type EditMode = 'class' | 'course' | 'template' | 'assignment';
type WriteKind = 'class.create' | 'course.create' | 'course.update' | 'template.create' | 'template.update' | 'assignment.create' | 'submission.review' | 'template.use';
type WritePlan = { kind: WriteKind; label: string; summary: string; tab: Tab; path: string; method: 'post' | 'patch'; payload: Record<string, unknown>; resourceId?: string; parentId?: string; permission: string };
type Recovery = { kind: WriteKind; tab: Tab; resourceId: string; parentId: string; requestKey: string; permission: string; oldVersion: string; oldSubmittedAt: string; oldReviewedAt: string; conflict: boolean };
type SavedItem = Course | OrgTemplate | ClassGroup | Assignment | AssignmentSubmission;
const copy = <T,>(value: T): T => structuredClone(toRaw(value));

const session = useOrgSession(), toast = useOrgToast(), route = useRoute(), router = useRouter();
const classes = ref<ClassGroup[]>([]), courses = ref<Course[]>([]), templates = ref<OrgTemplate[]>([]), assignments = ref<Assignment[]>([]);
const members = ref<MemberView[]>([]), works = ref<Work[]>([]);
const collections = { classes, courses, templates, assignments, members, works };
const tabs: { id: Tab; label: string; permission: string; search: string; icon: string }[] = [
  { id: 'classes', label: '班级', permission: 'classes.read', search: '搜索班级、年级或教师', icon: 'users' },
  { id: 'courses', label: '课程', permission: 'courses.read', search: '搜索课程、分类或教师', icon: 'courses' },
  { id: 'templates', label: '教学模板', permission: 'courses.read', search: '搜索模板、学科或标签', icon: 'book' },
  { id: 'assignments', label: '作业', permission: 'classes.read', search: '搜索作业、班级或课程', icon: 'edit' },
];
const availableTabs = computed(() => tabs.filter(tab => session.can(tab.permission)));
const activeTab = ref<Tab>('classes');
const currentTab = computed(() => tabs.find(tab => tab.id === activeTab.value)!);
const query = ref(''), statusFilter = ref('all'), page = ref(1), pageSize = 9;
const classFilter = ref('');
const filtering = computed(() => !!query.value.trim() || statusFilter.value !== 'all' || !!classFilter.value);
const loadState = reactive(Object.fromEntries(['classes', 'courses', 'templates', 'assignments', 'members', 'works'].map(key => [key, { loading: false, loaded: false, error: '' }])) as Record<Collection, { loading: boolean; loaded: boolean; error: string }>);
const versions: Record<Collection, number> = { classes: 0, courses: 0, templates: 0, assignments: 0, members: 0, works: 0 };
let disposed = false, submissionVersion = 0, writeVersion = 0, workPreviewVersion = 0;
const identityKey = computed(() => `${session.generation}:${session.organization?.id || ''}:${session.admin?.id || ''}:${session.admin?.role || ''}:${session.signedIn}:${session.permissions.join('|')}`);
const storageKey = computed(() => `starpage.org.curriculum.recovery:${session.organization?.id || ''}:${session.admin?.id || ''}`);
const currentScope = (identity: string) => !disposed && identityKey.value === identity;
const mediaBase = computed(() => API_BASE_URL || window.location.origin);
const mediaURL = (value?: string) => safeMediaURL(value || '', mediaBase.value);
const failedCoverUrls = reactive(new WeakMap<Course, string>());
const coverRevision = ref(0);
// 刷新目录时，即使封面地址相同，也要让媒体指令重新读取已修复的图片。
watch(courses, () => { coverRevision.value++; });
const isManager = computed(() => session.can('courses.write'));
const teacherOptions = computed(() => members.value.filter(row => row.member.role === 'teacher' && row.member.status === 'active' && row.user.status === 'active'));
const assignableCourses = computed(() => courses.value.filter(course => course.status === 'published' && (!course.schoolId || course.schoolId === session.organization?.id)));
const classById = computed(() => new Map(classes.value.map(item => [item.id, item])));
const courseById = computed(() => new Map(courses.value.map(item => [item.id, item])));

function permissionFor(key: Collection) { return key === 'members' ? 'members.read' : key === 'works' ? 'works.read' : key === 'classes' || key === 'assignments' ? 'classes.read' : 'courses.read'; }
async function loadCollection(key: Collection) {
  const version = ++versions[key], identity = identityKey.value, state = loadState[key];
  if (disposed || !session.signedIn || !session.organization?.id || !session.can(permissionFor(key))) { collections[key].value = []; Object.assign(state, { loading: false, loaded: false, error: '' }); return false; }
  state.loading = true; state.error = '';
  try {
    const result = await api.get<unknown>(`/api/org/v1/${key}`, key === 'members' ? { role: 'teacher' } : key === 'templates' ? { status: isManager.value ? 'all' : 'published' } : undefined);
    if (!currentScope(identity) || version !== versions[key]) return false;
    collections[key].value = catalogRows(key, result, session.organization.id, isManager.value) as never[]; state.loaded = true; return true;
  } catch (failure) { if (currentScope(identity) && version === versions[key]) state.error = formatApiError(failure); return false; }
  finally { if (currentScope(identity) && version === versions[key]) state.loading = false; }
}
async function load() { await Promise.allSettled(availableTabs.value.map(tab => loadCollection(tab.id))); }
const currentState = computed(() => loadState[activeTab.value]);
const refreshing = computed(() => availableTabs.value.some(tab => loadState[tab.id].loading));
const emptyHint = computed(() => {
  if (filtering.value) return '请调整搜索词或清除筛选条件。';
  switch (activeTab.value) {
    case 'classes': return session.can('classes.write') ? '创建班级时可以同时分配教师和已发布的课程。' : '当前账号暂无可查看的班级。';
    case 'courses': return isManager.value ? '先保存课程草稿，添加课时后即可发布。' : '当前账号暂无可查看的课程。';
    case 'templates': return isManager.value ? '可以把教案、活动、学习单或评价量表保存为模板。' : '机构发布的教学模板会显示在这里。';
    case 'assignments': return session.can('assignments.write') ? '选择班级发布作业，学生提交后即可点评。' : '当前班级暂无可查看的作业。';
  }
});
function matches(text: string, ...fields: (string | undefined)[]) {
  return !text || fields.some(value => typeof value === 'string' && value.toLocaleLowerCase().includes(text));
}
const filtered = computed(() => {
  const text = query.value.trim().toLocaleLowerCase();
  const rows: (ClassGroup | Course | OrgTemplate | Assignment)[] = collections[activeTab.value].value;
  return rows.filter(item => {
    if ('name' in item) return matches(text, item.name, item.grade, item.teacherName, item.id);
    if (statusFilter.value !== 'all' && (item.status || 'draft') !== statusFilter.value) return false;
    if ('classId' in item) {
      if (classFilter.value && item.classId !== classFilter.value) return false;
      return matches(text, item.title, item.description, item.id, classById.value.get(item.classId)?.name, courseById.value.get(item.courseId)?.title);
    }
    if ('tags' in item) return matches(text, item.title, item.summary, item.grade, item.subject, item.id, ...item.tags);
    return matches(text, item.title, item.summary, item.grade, item.category, item.teacherName, item.level, item.id);
  });
});
const pageCount = computed(() => Math.max(1, Math.ceil(filtered.value.length / pageSize)));
const paged = computed(() => filtered.value.slice((page.value - 1) * pageSize, page.value * pageSize));
const visibleClasses = computed(() => paged.value as ClassGroup[]), visibleCourses = computed(() => paged.value as Course[]), visibleTemplates = computed(() => paged.value as OrgTemplate[]), visibleAssignments = computed(() => paged.value as Assignment[]);
function clearFilters() {
  query.value = '';
  statusFilter.value = 'all';
  classFilter.value = '';
}
watch(activeTab, clearFilters, { flush: 'sync' });
watch([query, statusFilter, classFilter, activeTab], () => { page.value = 1; });
watch(pageCount, count => { page.value = Math.min(page.value, count); });
function syncTab() { const value = route.query.tab; activeTab.value = availableTabs.value.find(tab => tab.id === value)?.id || availableTabs.value[0]?.id || 'classes'; }
function switchTab(tab: Tab, classId = '') {
  if (activeTab.value === tab || !availableTabs.value.some(item => item.id === tab) || saving.value || checking.value) return;
  activeTab.value = tab;
  classFilter.value = classId;
  void router.replace({ query: { ...route.query, tab } });
}
watch(() => route.query.tab, syncTab);

const editMode = ref<EditMode | null>(null), formError = ref(''), baseline = ref('');
const editingCourse = ref<Course | null>(null), editingTemplate = ref<OrgTemplate | null>(null);
const classForm = reactive({ name: '', grade: '三年级', teacherId: '', courseIds: [] as string[] });
const courseQuery = ref('');
const courseChoices = computed(() => {
  const text = courseQuery.value.trim().toLocaleLowerCase();
  return assignableCourses.value.filter(course => matches(text, course.title, course.grade, course.category, course.teacherName));
});
const assignmentForm = reactive({ classId: '', courseId: '', title: '', description: '', dueAt: '' });
const courseForm = reactive(courseDraft()), templateForm = reactive(templateDraft());
const assignmentClass = computed(() => classById.value.get(assignmentForm.classId));
const assignmentCourses = computed(() => assignableCourses.value.filter(course => assignmentClass.value?.courseIds.includes(course.id)));
watch(() => assignmentForm.classId, () => { if (!assignmentCourses.value.some(item => item.id === assignmentForm.courseId)) assignmentForm.courseId = ''; });
const formSnapshot = () => JSON.stringify(editMode.value === 'class' ? classForm : editMode.value === 'assignment' ? assignmentForm : editMode.value === 'course' ? courseForm : editMode.value === 'template' ? templateForm : null);
const formDirty = computed(() => !!editMode.value && baseline.value !== formSnapshot());
const editTitle = computed(() => editMode.value === 'class' ? '创建班级' : editMode.value === 'assignment' ? '发布作业' : editMode.value === 'course' ? editingCourse.value ? '编辑校本课程' : '新建校本课程' : editingTemplate.value ? '编辑教学内容模板' : '新建教学内容模板');
const editPermission = computed(() => editMode.value === 'class' ? 'classes.write' : editMode.value === 'assignment' ? 'assignments.write' : 'courses.write');
const confirmPlan = ref<WritePlan | null>(null), saving = ref(false), checking = ref(false);
const recovery = ref<Recovery | null>(null), recoveryOpen = ref(false), recoveryError = ref(''), recoveryNotice = ref(''), recovered = ref<SavedItem | null>(null), recoveryReady = ref(false), recoveryStored = ref(false);
const recoveryReceiptNotFound = ref(false), manualEndOpen = ref(false), manualEndError = ref('');
const pendingWritePlan = ref<WritePlan | null>(null);
const locked = computed(() => saving.value || checking.value || !!recovery.value);
const manualEndAvailable = computed(() => !!recovery.value && !recovery.value.conflict && !saving.value && !checking.value && recoveryReceiptNotFound.value);
const canStart = (permission: string) => !locked.value && !editMode.value && !submissionsOpen.value && session.can(permission);
function startEditor(mode: EditMode) { editMode.value = mode; formError.value = ''; baseline.value = formSnapshot(); }
function openClass() {
  if (!canStart('classes.write')) return;
  courseQuery.value = '';
  Object.assign(classForm, { name: '', grade: '三年级', teacherId: '', courseIds: [] }); startEditor('class');
  if (!loadState.members.loaded) void loadCollection('members'); if (!loadState.courses.loaded) void loadCollection('courses');
}
function openAssignment(classId = classById.value.has(classFilter.value) ? classFilter.value : '') {
  if (!canStart('assignments.write')) return;
  Object.assign(assignmentForm, { classId, courseId: '', title: '', description: '', dueAt: localDateTime(new Date(Date.now() + 7 * 86400000)) }); startEditor('assignment');
  if (!loadState.classes.loaded) void loadCollection('classes'); if (!loadState.courses.loaded) void loadCollection('courses');
}
function courseEditable(course: Course) { return session.can('courses.write') && !!session.organization?.id && course.schoolId === session.organization.id; }
function openCourse(course?: Course) {
  if (!canStart('courses.write') || course && !courseEditable(course)) return;
  editingCourse.value = course ? copy(course) : null; Object.assign(courseForm, courseDraft(course)); startEditor('course');
}
function openTemplate(template?: OrgTemplate) {
  if (!canStart('courses.write') || template && template.organizationId !== session.organization?.id) return;
  editingTemplate.value = template ? copy(template) : null; Object.assign(templateForm, templateDraft(template)); startEditor('template');
}
function closeEditor(force = false) {
  if (!force && (locked.value || confirmPlan.value || formDirty.value && !window.confirm('放弃尚未保存的内容？'))) return;
  editMode.value = null; editingCourse.value = null; editingTemplate.value = null; baseline.value = ''; formError.value = '';
}
const lessonPanel = ref<HTMLElement | null>(null);
async function addLesson() {
  if (locked.value || courseForm.lessons.length >= 100) return;
  courseForm.lessons.push(blankLesson());
  await nextTick();
  lessonPanel.value?.querySelector<HTMLInputElement>('details:last-of-type input')?.focus();
}
function moveLesson(index: number, delta: number) { const target = index + delta; if (locked.value || target < 0 || target >= courseForm.lessons.length) return; const item = courseForm.lessons.splice(index, 1)[0]!; courseForm.lessons.splice(target, 0, item); }
function removeLesson(index: number) { if (!locked.value && window.confirm(`删除第 ${index + 1} 课时？已有学习记录的课时会由服务端阻止删除。`)) courseForm.lessons.splice(index, 1); }
function prepare(plan: WritePlan) { if (!locked.value && !confirmPlan.value && session.can(plan.permission)) { formError.value = ''; confirmPlan.value = { ...plan, payload: copy(plan.payload) }; } }
function saveEditor() {
  if (!editMode.value || locked.value || confirmPlan.value || !session.can(editPermission.value)) return;
  try {
    if (editMode.value === 'course') {
      const payload = coursePayload(courseForm, mediaBase.value), current = editingCourse.value;
      prepare({ kind: current ? 'course.update' : 'course.create', label: '保存课程', summary: `《${payload.title}》 · ${statusLabel(payload.status)} · ${payload.lessons.length} 个课时`, tab: 'courses', method: current ? 'patch' : 'post', path: `/api/org/v1/courses${current ? '/' + current.id : ''}`, resourceId: current?.id, permission: 'courses.write', payload: { ...payload, requestKey: requestKey(), ...(current ? { expectedUpdatedAt: current.updatedAt || '0001-01-01T00:00:00Z' } : {}) } });
    } else if (editMode.value === 'template') {
      const payload = templatePayload(templateForm), current = editingTemplate.value;
      prepare({ kind: current ? 'template.update' : 'template.create', label: '保存模板', summary: `《${payload.title}》 · ${statusLabel(payload.status)}`, tab: 'templates', method: current ? 'patch' : 'post', path: `/api/org/v1/templates${current ? '/' + current.id : ''}`, resourceId: current?.id, permission: 'courses.write', payload: { ...payload, requestKey: requestKey(), ...(current ? { expectedUpdatedAt: current.updatedAt || '0001-01-01T00:00:00Z' } : {}) } });
    } else if (editMode.value === 'class') {
      const name = classForm.name.trim(), grade = classForm.grade.trim();
      if (!name || [...name].length > 80 || [...grade].length > 40) throw new Error('班级名称需为 1–80 字，年级最多 40 字。');
      if (classForm.courseIds.length > 100) throw new Error('班级最多分配 100 门课程。');
      if (classForm.teacherId && (!loadState.members.loaded || loadState.members.error || !teacherOptions.value.some(row => row.member.userId === classForm.teacherId))) throw new Error('请重新读取教师目录并选择有效教师。');
      if (classForm.courseIds.length && (loadState.courses.error || !loadState.courses.loaded || classForm.courseIds.some(id => !assignableCourses.value.some(course => course.id === id)))) throw new Error('部分课程未发布或不可分配，请重新选择。');
      prepare({ kind: 'class.create', label: '创建班级', summary: `${name} · ${grade || '未设置年级'} · ${classForm.courseIds.length} 门课程`, tab: 'classes', method: 'post', path: '/api/org/v1/classes', permission: 'classes.write', payload: { name, grade, teacherId: classForm.teacherId, courseIds: [...new Set(classForm.courseIds)], requestKey: requestKey() } });
    } else {
      const title = assignmentForm.title.trim(), description = assignmentForm.description.trim();
      if (!loadState.classes.loaded || loadState.classes.error || !classes.value.some(item => item.id === assignmentForm.classId)) throw new Error('请读取并选择有权限的目标班级。');
      if (!title || [...title].length > 80 || [...description].length > 2000) throw new Error('作业标题需为 1–80 字，说明最多 2000 字。');
      if (assignmentForm.courseId && (!loadState.courses.loaded || loadState.courses.error || !assignmentCourses.value.some(item => item.id === assignmentForm.courseId))) throw new Error('关联课程必须是当前班级已分配的发布课程。');
      const deadline = new Date(assignmentForm.dueAt);
      if (!Number.isFinite(deadline.getTime()) || deadline.getTime() <= Date.now()) throw new Error('请选择晚于当前时间的截止时间。');
      prepare({
        kind: 'assignment.create', label: '发布作业', tab: 'assignments', method: 'post',
        summary: `《${title}》 · ${className(assignmentForm.classId)} · ${courseName(assignmentForm.courseId)} · 截止 ${displayDate(deadline.toISOString())}`,
        path: '/api/org/v1/assignments', permission: 'assignments.write',
        payload: { classId: assignmentForm.classId, courseId: assignmentForm.courseId, title, description, dueAt: deadline.toISOString(), requestKey: requestKey() },
      });
    }
  } catch (failure) { formError.value = formatApiError(failure); }
}

function writeRecovery(value: Recovery | null, strict = false) {
  try {
    if (value) sessionStorage.setItem(storageKey.value, JSON.stringify(value)); else sessionStorage.removeItem(storageKey.value);
    recoveryStored.value = !!value;
    return true;
  } catch {
    recoveryStored.value = false;
    if (strict) throw new Error(value ? '无法保存本次操作进度，未发送写请求；请检查浏览器存储后重试。' : '无法清除本地恢复元数据，写锁尚未解除；请检查浏览器存储后重试。');
    return false;
  }
}
function restoreRecovery() {
  try {
    const text = sessionStorage.getItem(storageKey.value); if (!text) return;
    const data = JSON.parse(text) as Recovery;
    const kinds: WriteKind[] = ['class.create', 'course.create', 'course.update', 'template.create', 'template.update', 'assignment.create', 'submission.review', 'template.use'];
    const permissions: Record<WriteKind, string> = { 'class.create': 'classes.write', 'course.create': 'courses.write', 'course.update': 'courses.write', 'template.create': 'courses.write', 'template.update': 'courses.write', 'assignment.create': 'assignments.write', 'submission.review': 'submissions.review', 'template.use': 'courses.read' };
    const tabForKind: Record<WriteKind, Tab> = { 'class.create': 'classes', 'course.create': 'courses', 'course.update': 'courses', 'template.create': 'templates', 'template.update': 'templates', 'assignment.create': 'assignments', 'submission.review': 'assignments', 'template.use': 'templates' };
    if (!kinds.includes(data.kind) || data.tab !== tabForKind[data.kind] || typeof data.resourceId !== 'string' || typeof data.parentId !== 'string' || typeof data.requestKey !== 'string' || data.permission !== permissions[data.kind] || !session.can(data.permission) || data.requestKey && !/^[A-Za-z0-9_-]{8,100}$/.test(data.requestKey)) { sessionStorage.removeItem(storageKey.value); return; }
    recovery.value = data; recoveryStored.value = true; recoveryOpen.value = true; void checkRecovery();
  } catch { try { sessionStorage.removeItem(storageKey.value); } catch {} }
}
function recoveryFor(plan: WritePlan): Recovery { return { kind: plan.kind, tab: plan.tab, resourceId: plan.resourceId || '', parentId: plan.parentId || '', requestKey: String(plan.payload.requestKey || ''), permission: plan.permission, oldVersion: String(plan.payload.expectedUpdatedAt || ''), oldSubmittedAt: String(plan.payload.expectedSubmittedAt || ''), oldReviewedAt: String(plan.payload.expectedReviewedAt || ''), conflict: false }; }
function uncertain(failure: unknown) { return !(failure instanceof ApiError) || failure.commitUnconfirmed || failure.status >= 500 || failure.status === 408; }
function submissionRows(value: unknown, assignmentId: string, classId?: string) {
  if (!Array.isArray(value)) throw new Error('提交名单格式不完整，请重新读取。');
  const seen = new Set<string>();
  return value.map((item: AssignmentSubmission) => {
    if (!item || !item.id || seen.has(item.id) || item.assignmentId !== assignmentId || item.organizationId !== session.organization?.id || !item.classId || classId && item.classId !== classId) throw new Error('提交名单与当前班级或机构不一致，请重新读取。');
    seen.add(item.id); return item;
  });
}
function checkedSavedItem(plan: Pick<WritePlan, 'kind' | 'tab' | 'parentId' | 'resourceId'>, value: SavedItem) {
  if (!value || typeof value.id !== 'string' || !value.id || plan.resourceId && value.id !== plan.resourceId) throw new Error('保存响应缺少准确记录，请查询核对。');
  return plan.kind === 'submission.review'
    ? submissionRows([value], plan.parentId || '', activeAssignment.value?.classId)[0]!
    : catalogRows(plan.tab, [value], session.organization!.id, isManager.value)[0] as SavedItem;
}
async function confirmWrite() {
  const plan = confirmPlan.value;
  if (!plan || locked.value || !session.can(plan.permission)) return;
  const identity = identityKey.value, version = ++writeVersion, marker = recoveryFor(plan);
  formError.value = ''; reviewError.value = ''; recoveryNotice.value = '';
  recoveryReceiptNotFound.value = false; manualEndOpen.value = false; manualEndError.value = '';
  try { writeRecovery(marker, true); }
  catch (failure) {
    confirmPlan.value = null;
    const message = formatApiError(failure);
    if (plan.kind === 'submission.review') reviewError.value = message;
    else if (plan.kind === 'template.use') toast.error(message);
    else formError.value = message;
    return;
  }
  saving.value = true;
  try {
    const response = await api[plan.method]<SavedItem>(plan.path, plan.payload);
    if (!currentScope(identity) || version !== writeVersion) return;
    const item = checkedSavedItem(plan, response);
    writeRecovery(null); confirmPlan.value = null; finishWrite(plan, item); await loadCollection(plan.tab);
  } catch (failure) {
    if (!currentScope(identity) || version !== writeVersion) return;
    confirmPlan.value = null;
    const explicitConflict = failure instanceof ApiError && failure.status === 409 && !failure.commitUnconfirmed;
    if (explicitConflict && plan.kind === 'template.use') {
      pendingWritePlan.value = null;
      recovery.value = null;
      recoveryOpen.value = false;
      writeRecovery(null);
      toast.error(formatApiError(failure));
    } else if (uncertain(failure) || explicitConflict && !!plan.resourceId) {
      pendingWritePlan.value = copy(plan);
      marker.conflict = explicitConflict;
      recovery.value = marker; writeRecovery(marker); recoveryOpen.value = true;
      recoveryNotice.value = formatApiError(failure);
      recoveryError.value = marker.conflict ? '本次内容未能保存，请读取当前记录后核对。' : '本次结果尚未确认，请查询原操作后继续。';
    } else { writeRecovery(null); if (plan.kind === 'submission.review') reviewError.value = formatApiError(failure); else if (plan.kind === 'template.use') toast.error(formatApiError(failure)); else formError.value = formatApiError(failure); }
  } finally { if (currentScope(identity) && version === writeVersion) saving.value = false; }
  if (currentScope(identity) && recovery.value) void checkRecovery();
}
function finishWrite(plan: Pick<WritePlan, 'kind' | 'tab'>, item: SavedItem) {
  if (plan.kind === 'submission.review') { selectSubmission(item as AssignmentSubmission, true); const index = submissions.value.findIndex(row => row.id === item.id); if (index >= 0) submissions.value[index] = item as AssignmentSubmission; }
  else if (plan.kind === 'template.use') { templatePreview.value = item as OrgTemplate; void copyTemplate(item as OrgTemplate); }
  else closeEditor(true);
  toast.success(plan.kind === 'submission.review' ? '点评已保存。' : plan.kind === 'template.use' ? '模板使用已记录。' : '已保存，可以在列表中查看。');
}
function operationResource(marker: Recovery, operation: OrgOperation) {
  const kind = marker.kind === 'submission.review' ? 'assignment.review' : marker.kind;
  if (operation?.kind !== kind || operation.status !== 'succeeded' || operation.requestKey !== marker.requestKey ||
      operation.organizationId !== session.organization?.id || operation.actorId !== session.admin?.id ||
      typeof operation.resourceId !== 'string' || !operation.resourceId ||
      (marker.resourceId && operation.resourceId !== marker.resourceId)) {
    throw new Error('操作记录与当前机构、请求或目标不一致，请继续核对。');
  }
  return operation.resourceId;
}

async function checkRecovery() {
  const marker = recovery.value;
  if (!marker || checking.value || saving.value || !session.can(marker.permission)) return;
  const identity = identityKey.value, version = ++writeVersion;
  let readingReceipt = false;
  checking.value = true; recovered.value = null; recoveryReady.value = false; recoveryError.value = ''; recoveryReceiptNotFound.value = false;
  try {
    if (marker.conflict && (marker.kind === 'course.update' || marker.kind === 'template.update')) {
      const loaded = await loadCollection(marker.tab);
      if (!currentScope(identity) || version !== writeVersion) return;
      if (!loaded) throw new Error(`最新${marker.kind === 'course.update' ? '课程' : '模板'}读取失败，请重新读取后再核对。`);
      const item = (collections[marker.tab].value as SavedItem[]).find(value => value.id === marker.resourceId);
      if (!item) throw new Error('最新记录已不可读，请重新读取当前目录后再操作。');
      recovered.value = checkedSavedItem(marker, item);
      recoveryReady.value = true;
      return;
    }
    let id = marker.resourceId;
    if (marker.requestKey && !marker.conflict) {
      const curriculum = marker.tab === 'courses' || marker.tab === 'templates';
      const endpoint = curriculum
        ? orgCommandEndpoint('curriculum', marker.requestKey)
        : `/api/org/v1/operations/${encodeURIComponent(marker.requestKey)}`;
      // 只有原回执的 404 可以开放人工核对，后续业务目录的 404 必须保留写锁。
      readingReceipt = true;
      const receipt = await api.get<unknown>(endpoint);
      readingReceipt = false;
      if (!currentScope(identity) || version !== writeVersion) return;
      if (curriculum) {
        const command = readCurriculumCommandResult(receipt, session.organization!.id, marker.requestKey, [marker.kind], marker.resourceId);
        const target = marker.tab === 'courses' ? command.course : command.template;
        recovered.value = checkedSavedItem(marker, target as SavedItem);
        if (!recovered.value) throw new Error('原操作回执缺少当前机构可读取的目标记录，请继续核对。');
        recoveryReady.value = true;
        return;
      }
      id = operationResource(marker, receipt as OrgOperation);
    }
    if (!id) throw new Error('原操作尚未找到可核对的记录，请稍后重新读取。');
    const response = marker.kind === 'submission.review' ? await api.get<unknown>(`/api/org/v1/assignments/${encodeURIComponent(marker.parentId)}/submissions`) : await api.get<unknown>(`/api/org/v1/${marker.tab}`, marker.tab === 'templates' ? { status: isManager.value ? 'all' : 'published' } : undefined);
    if (!currentScope(identity) || version !== writeVersion) return;
    const rows = marker.kind === 'submission.review' ? submissionRows(response, marker.parentId, activeAssignment.value?.classId) : catalogRows(marker.tab, response, session.organization!.id, isManager.value) as SavedItem[];
    const item = rows.find(value => value.id === id);
    if (!item) throw new Error('已查询原操作，但目标记录暂不可读；请继续核对。');
    recovered.value = checkedSavedItem({ ...marker, resourceId: id }, item);
    const latest = item as unknown as Record<string, unknown>;
    recoveryReady.value = !!marker.requestKey || marker.conflict || (marker.kind === 'submission.review' ? latest.submittedAt !== marker.oldSubmittedAt || String(latest.reviewedAt || '') !== marker.oldReviewedAt : String(latest.updatedAt || '0001-01-01T00:00:00Z') !== marker.oldVersion);
    if (!marker.conflict && !marker.requestKey && pendingWritePlan.value) {
      const payload = pendingWritePlan.value.payload;
      recoveryReady.value = marker.kind === 'course.update'
        ? JSON.stringify(coursePayload(courseDraft(item as Course), mediaBase.value)) === JSON.stringify(Object.fromEntries(Object.entries(payload).filter(([key]) => key !== 'expectedUpdatedAt')))
        : marker.kind === 'template.update'
          ? JSON.stringify(templatePayload(templateDraft(item as OrgTemplate))) === JSON.stringify(Object.fromEntries(Object.entries(payload).filter(([key]) => key !== 'expectedUpdatedAt')))
          : marker.kind === 'submission.review'
            ? latest.status === 'reviewed' && latest.score === payload.score && latest.feedback === payload.feedback && latest.submittedAt === marker.oldSubmittedAt
            : recoveryReady.value;
      if (!recoveryReady.value) recoveryError.value = '当前记录与本次提交内容不同，结果仍需核对；不会重复发送原操作。';
    }
    if (!recoveryReady.value && !recoveryError.value) recoveryError.value = '当前记录尚未出现新的保存结果，无法确认本次提交；请稍后重新读取。';
  } catch (failure) {
    if (currentScope(identity) && version === writeVersion) {
      recoveryReceiptNotFound.value = readingReceipt && failure instanceof ApiError && failure.status === 404 && !failure.commitUnconfirmed;
      recoveryError.value = recoveryReceiptNotFound.value
        ? '原操作回执当前返回 404。404 不能证明写入未执行；请先核对当前业务数据，再决定是否继续查询或人工结束本地未知状态。'
        : formatApiError(failure);
    }
  }
  finally { if (currentScope(identity) && version === writeVersion) checking.value = false; }
}
function acceptRecovery() {
  const marker = recovery.value, item = recovered.value;
  if (!marker || !item || !recoveryReady.value || checking.value) return;
  recovery.value = null; recoveryOpen.value = false; writeRecovery(null); recovered.value = null; recoveryError.value = ''; recoveryNotice.value = '';
  recoveryReceiptNotFound.value = false; manualEndOpen.value = false; manualEndError.value = '';
  const hadWritePlan = !!pendingWritePlan.value; pendingWritePlan.value = null;
  if (marker.conflict) {
    if (marker.kind === 'course.update') { editingCourse.value = item as Course; Object.assign(courseForm, courseDraft(item as Course)); startEditor('course'); }
    else if (marker.kind === 'template.update') { editingTemplate.value = item as OrgTemplate; Object.assign(templateForm, templateDraft(item as OrgTemplate)); startEditor('template'); }
    else if (marker.kind === 'submission.review') selectSubmission(item as AssignmentSubmission, true);
  } else {
    if (marker.kind === 'submission.review') { selectSubmission(item as AssignmentSubmission, true); const index = submissions.value.findIndex(row => row.id === item.id); if (index >= 0) submissions.value[index] = item as AssignmentSubmission; }
    else if (marker.kind === 'template.use') { templatePreview.value = item as OrgTemplate; void copyTemplate(item as OrgTemplate); }
    else closeEditor(true);
    toast.success(!marker.requestKey && !hadWritePlan ? '已载入当前记录，请核对内容；原保存结果无法仅凭版本变化确认。' : '已确认查询到的记录，未重复提交。');
  }
  void loadCollection(marker.tab);
}
function deferRecovery() { if (saving.value || checking.value) return; recoveryOpen.value = false; }
function abandonConflict() {
  const marker = recovery.value;
  if (!marker?.conflict || saving.value || checking.value || !window.confirm('放弃本次未保存的修改并结束冲突核对？服务器中的最新记录不会被删除。')) return;
  recovery.value = null; recoveryOpen.value = false; recovered.value = null; recoveryReady.value = false;
  recoveryError.value = ''; recoveryNotice.value = ''; pendingWritePlan.value = null;
  recoveryReceiptNotFound.value = false; manualEndOpen.value = false; manualEndError.value = '';
  writeRecovery(null); closeEditor(true);
  toast.success('已放弃本次未保存的修改。');
  void loadCollection(marker.tab);
}
function openManualEnd() {
  if (!manualEndAvailable.value) return;
  manualEndError.value = '';
  manualEndOpen.value = true;
}
function cancelManualEnd() {
  if (checking.value) return;
  manualEndOpen.value = false;
  manualEndError.value = '';
}
function confirmManualEnd() {
  const marker = recovery.value;
  if (!marker || marker.conflict || !manualEndAvailable.value) return;
  manualEndError.value = '';
  try { writeRecovery(null, true); }
  catch (failure) { manualEndError.value = formatApiError(failure); return; }
  recovery.value = null; recoveryOpen.value = false; recovered.value = null; recoveryReady.value = false;
  recoveryError.value = ''; recoveryNotice.value = ''; pendingWritePlan.value = null;
  recoveryReceiptNotFound.value = false; manualEndOpen.value = false;
  toast.success('已结束本地未知状态；服务端回执和业务数据未改动。');
}

const coursePreview = ref<Course | null>(null), previewLesson = ref(0), mediaError = ref(''), mediaVersion = ref(0);
const templatePreview = ref<OrgTemplate | null>(null), copyMessage = ref('');
function previewCourse(course: Course) { if (locked.value) return; coursePreview.value = copy(course); previewLesson.value = 0; mediaError.value = ''; }
function previewTemplate(template: OrgTemplate) { if (locked.value) return; templatePreview.value = copy(template); copyMessage.value = ''; }
const selectedLesson = computed(() => coursePreview.value?.lessons?.[previewLesson.value]);
watch(previewLesson, () => { mediaError.value = ''; mediaVersion.value++; });
async function copyTemplate(template: OrgTemplate) {
  const identity = identityKey.value;
  try { await navigator.clipboard.writeText(template.content); if (currentScope(identity)) copyMessage.value = '模板正文已复制。'; }
  catch { if (currentScope(identity)) copyMessage.value = '无法访问剪贴板，请选中下方正文手动复制。'; }
}
function useTemplate(template: OrgTemplate) {
  if (locked.value || template.organizationId !== session.organization?.id || template.status !== 'published' || !session.can('courses.read')) return;
  templatePreview.value = copy(template); copyMessage.value = '';
  prepare({ kind: 'template.use', label: '使用并复制模板', summary: `《${template.title}》将记录一次使用，并复制当前正文。`, tab: 'templates', method: 'post', path: `/api/org/v1/templates/${template.id}/use`, resourceId: template.id, permission: 'courses.read', payload: { requestKey: requestKey() } });
}

const submissionsOpen = ref(false), submissionsLoading = ref(false), submissionsError = ref('');
const submissionPreviewOpen = ref(false), submissionPreview = ref<OrgPreview | null>(null), submissionPreviewLoading = ref(false), submissionPreviewError = ref('');
const activeAssignment = ref<Assignment | null>(null), submissions = ref<AssignmentSubmission[]>([]), selectedSubmission = ref<AssignmentSubmission | null>(null);
const submissionQuery = ref(''), reviewForm = reactive({ score: 90 as number | string, feedback: '' }), reviewBaseline = ref(''), reviewError = ref('');
const visibleSubmissions = computed(() => {
  const text = submissionQuery.value.trim().toLocaleLowerCase();
  return submissions.value.filter(item => matches(text, item.studentName));
});
const pendingReviews = computed(() => submissions.value.filter(item => item.status === 'submitted').length);
const roster = ref<HTMLElement | null>(null);
const reviewHeading = ref<HTMLElement | null>(null);
const selectedInResults = computed(() => visibleSubmissions.value.some(item => item.id === selectedSubmission.value?.id));
const nextPending = computed(() => {
  const rows = visibleSubmissions.value;
  const current = rows.findIndex(item => item.id === selectedSubmission.value?.id);
  return rows.find((item, index) => index > current && item.status === 'submitted')
    ?? rows.find((item, index) => index < current && item.status === 'submitted');
});
const reviewDirty = computed(() => !!selectedSubmission.value && reviewBaseline.value !== JSON.stringify(reviewForm));
async function loadSubmissions() {
  if (!activeAssignment.value || !session.can('classes.read') || locked.value || confirmPlan.value || reviewDirty.value) return;
  const target = activeAssignment.value.id, identity = identityKey.value, version = ++submissionVersion;
  submissionsLoading.value = true; submissionsError.value = '';
  try {
    const response = await api.get<unknown>(`/api/org/v1/assignments/${target}/submissions`);
    if (!currentScope(identity) || version !== submissionVersion || !submissionsOpen.value || activeAssignment.value?.id !== target) return;
    const rows = submissionRows(response, target, activeAssignment.value.classId);
    submissions.value = rows;
    if (!reviewDirty.value && !locked.value && !confirmPlan.value) {
      const selected = rows.find(item => item.id === selectedSubmission.value?.id) || rows[0];
      if (selected) selectSubmission(selected, true); else selectedSubmission.value = null;
    }
  } catch (failure) { if (currentScope(identity) && version === submissionVersion) submissionsError.value = formatApiError(failure); }
  finally { if (currentScope(identity) && version === submissionVersion) submissionsLoading.value = false; }
}
function openSubmissions(assignment: Assignment) {
  if (locked.value || editMode.value || !session.can('classes.read')) return;
  activeAssignment.value = copy(assignment); submissions.value = []; selectedSubmission.value = null; submissionQuery.value = ''; submissionsOpen.value = true; reviewError.value = '';
  void loadSubmissions(); if (!loadState.works.loaded) void loadCollection('works');
}
function selectSubmission(item: AssignmentSubmission, force = false) {
  if (!force && item.id === selectedSubmission.value?.id) return;
  if (!force && (locked.value || confirmPlan.value || reviewDirty.value && !window.confirm('放弃当前尚未保存的点评？'))) return;
  selectedSubmission.value = copy(item); Object.assign(reviewForm, { score: item.score ?? 90, feedback: item.feedback || '' }); reviewBaseline.value = JSON.stringify(reviewForm); reviewError.value = '';
  closeSubmissionPreview();
}
async function goToNextReview() {
  if (!nextPending.value || reviewDirty.value || locked.value || submissionsLoading.value || submissionsError.value || confirmPlan.value) return;
  selectSubmission(nextPending.value);
  await nextTick();
  roster.value?.querySelector('button[aria-current="true"]')?.scrollIntoView({ block: 'nearest' });
  reviewHeading.value?.focus();
}
function closeSubmissionPreview() { workPreviewVersion++; submissionPreviewOpen.value = false; submissionPreview.value = null; submissionPreviewLoading.value = false; submissionPreviewError.value = ''; }
async function previewSubmissionWork() {
  const workId = selectedSubmission.value?.workId;
  if (!workId || !session.can('works.read') || !submissionsOpen.value || locked.value) return;
  const target = selectedSubmission.value!.id, identity = identityKey.value, version = ++workPreviewVersion;
  submissionPreviewOpen.value = true; submissionPreviewLoading.value = true; submissionPreview.value = null; submissionPreviewError.value = '';
  try {
    const raw = await api.get<unknown>(`/api/org/v1/works/${encodeURIComponent(workId)}/preview`);
    if (!currentScope(identity) || version !== workPreviewVersion || !submissionPreviewOpen.value || selectedSubmission.value?.id !== target || selectedSubmission.value.workId !== workId) return;
    submissionPreview.value = readPreview(raw, workId, session.organization!.id);
  } catch (failure) { if (currentScope(identity) && version === workPreviewVersion) submissionPreviewError.value = formatApiError(failure); }
  finally { if (currentScope(identity) && version === workPreviewVersion) submissionPreviewLoading.value = false; }
}
function closeSubmissions() {
  if (locked.value || confirmPlan.value || reviewDirty.value && !window.confirm('放弃当前尚未保存的点评？')) return;
  submissionVersion++; submissionsOpen.value = false; selectedSubmission.value = null; activeAssignment.value = null; submissionsLoading.value = false;
  closeSubmissionPreview();
}
function saveReview() {
  const item = selectedSubmission.value;
  if (!item || locked.value || !session.can('submissions.review') || confirmPlan.value) return;
  if (submissionsError.value || submissionsLoading.value || !submissions.value.some(row => row.id === item.id) || item.assignmentId !== activeAssignment.value?.id) { reviewError.value = '请先重新读取当前作业的提交名单，再保存点评。'; return; }
  if (!['submitted', 'reviewed'].includes(item.status)) { reviewError.value = '当前提交状态不可点评，请重新读取名单。'; return; }
  if (String(reviewForm.score).trim() === '' || !Number.isInteger(Number(reviewForm.score)) || Number(reviewForm.score) < 0 || Number(reviewForm.score) > 100) { reviewError.value = '评分需为 0–100 的整数，0 分可以正常保存。'; return; }
  if (!reviewForm.feedback.trim() || [...reviewForm.feedback.trim()].length > 1000) { reviewError.value = '请填写 1–1000 字的具体点评。'; return; }
  try {
    prepare({
      kind: 'submission.review', label: '保存点评', tab: 'assignments', method: 'post',
      summary: `${item.studentName} · ${Number(reviewForm.score)} 分 · 《${activeAssignment.value?.title || '作业'}》`,
      path: `/api/org/v1/submissions/${item.id}/review`, resourceId: item.id, parentId: item.assignmentId, permission: 'submissions.review',
      payload: {
        requestKey: requestKey(), score: Number(reviewForm.score), feedback: reviewForm.feedback.trim(),
        expectedSubmittedAt: item.submittedAt, expectedReviewedAt: item.reviewedAt || '',
      },
    });
  } catch (failure) {
    reviewError.value = formatApiError(failure);
  }
}

function className(id: string) {
  return classById.value.get(id)?.name || (loadState.classes.loading ? '正在读取班级…' : loadState.classes.error ? '班级目录暂不可读' : '班级已移除或不可见');
}
function courseName(id: string) {
  if (!id) return '自主创作';
  return courseById.value.get(id)?.title || (loadState.courses.loading ? '正在读取课程…' : loadState.courses.error ? '课程目录暂不可读' : '课程已移除或不可见');
}
function workTitle(id?: string) {
  if (!id) return '仅提交文字说明';
  return works.value.find(item => item.id === id)?.title || (loadState.works.loading ? '正在读取作品…' : loadState.works.error ? '作品目录暂不可读' : '作品已移除或不可见');
}
function statusLabel(status?: string) { return ({ active: '进行中', closed: '已关闭', draft: '草稿', published: '已发布', archived: '已归档', reviewed: '已点评', submitted: '待点评' } as Record<string, string>)[status || 'draft'] || status || '未提供'; }
function templateTypeLabel(type: string) { return ({ 'lesson-plan': '教学教案', activity: '课堂活动', worksheet: '学习单', rubric: '评价量表' } as Record<string, string>)[type] || type; }
function completion(item: Assignment) { return item.totalCount > 0 ? Math.min(100, Math.max(0, item.submittedCount / item.totalCount * 100)) : 0; }
const recoveredTitle = computed(() => { const item = recovered.value; return item ? 'title' in item ? item.title : 'name' in item ? item.name : item.studentName : ''; });
const recoveredTime = computed(() => { const item = recovered.value; return item ? 'updatedAt' in item ? item.updatedAt : 'reviewedAt' in item ? item.reviewedAt || item.submittedAt : 'createdAt' in item ? item.createdAt : '' : ''; });
function beforeUnload(event: BeforeUnloadEvent) { if (saving.value || checking.value || formDirty.value || reviewDirty.value || recovery.value && !recoveryStored.value) { event.preventDefault(); event.returnValue = ''; } }
onBeforeRouteLeave(() => saving.value || checking.value ? false : !(formDirty.value || reviewDirty.value || recovery.value && !recoveryStored.value) || window.confirm('当前输入尚未保存，离开后无法恢复输入内容。确定离开？'));
watch(identityKey, () => {
  clearFilters();
  courseQuery.value = '';
  submissionQuery.value = '';
  writeVersion++; submissionVersion++; for (const key of Object.keys(versions) as Collection[]) { versions[key]++; collections[key].value = []; Object.assign(loadState[key], { loaded: false, loading: false, error: '' }); }
  saving.value = false; checking.value = false; confirmPlan.value = null; recovery.value = null; recoveryOpen.value = false; recovered.value = null; recoveryStored.value = false; recoveryError.value = ''; recoveryNotice.value = '';
  pendingWritePlan.value = null; recoveryReceiptNotFound.value = false; manualEndOpen.value = false; manualEndError.value = '';
  closeEditor(true); submissionsOpen.value = false; submissions.value = []; submissionsLoading.value = false; submissionsError.value = ''; selectedSubmission.value = null; activeAssignment.value = null; coursePreview.value = null; templatePreview.value = null;
  closeSubmissionPreview();
  syncTab(); if (!disposed && session.admin && session.organization) { void load(); restoreRecovery(); }
}, { flush: 'sync' });
onMounted(() => { syncTab(); void load(); restoreRecovery(); window.addEventListener('beforeunload', beforeUnload); });
onBeforeUnmount(() => { disposed = true; submissionVersion++; writeVersion++; workPreviewVersion++; window.removeEventListener('beforeunload', beforeUnload); });
</script>

<template>
  <div class="org-curriculum">
    <header class="org-page-head curriculum-heading">
      <div>
        <h2>课程与班级</h2>
        <p v-if="session.admin?.role === 'teacher'">仅显示你负责的班级、已分配课程和班级作业。</p>
      </div>
      <button v-if="availableTabs.length" class="org-secondary" :disabled="saving || checking || refreshing" @click="load">
        <OrgIcon name="refresh" :size="17" />刷新目录
      </button>
    </header>

    <section v-if="recovery" class="curriculum-notice" role="status">
      <div>
        <strong>有一项操作等待核对</strong>
        <p>核对期间暂停提交。已保留请求标识和编辑版本，刷新页面会丢失本次输入的正文。</p>
      </div>
      <button class="org-secondary" :disabled="checking" @click="recoveryOpen = true; checkRecovery()">继续核对结果</button>
    </section>

    <nav v-if="availableTabs.length" class="curriculum-tabs" aria-label="教学分区">
      <button
        v-for="tab in availableTabs" :key="tab.id"
        :aria-current="activeTab === tab.id ? 'page' : undefined"
        :disabled="saving || checking" @click="switchTab(tab.id)"
      >
        <OrgIcon :name="tab.icon" :size="18" />{{ tab.label }}
        <span>{{ loadState[tab.id].loaded ? collections[tab.id].value.length : '—' }}</span>
      </button>
    </nav>

    <section v-if="availableTabs.length" :aria-label="currentTab.label" class="curriculum-section">
      <div class="curriculum-toolbar">
        <div class="curriculum-search">
          <label class="org-search">
            <OrgIcon name="search" :size="18" />
            <input v-model="query" type="search" :aria-label="'搜索' + currentTab.label" :placeholder="currentTab.search" />
          </label>
          <label v-if="activeTab === 'assignments' && (classes.length || classFilter)" class="org-select">
            <select v-model="classFilter" aria-label="筛选班级">
              <option value="">全部班级</option>
              <option v-if="classFilter && !classById.has(classFilter)" :value="classFilter" disabled>原班级已不可见</option>
              <option v-for="group in classes" :key="group.id" :value="group.id">{{ group.name }}</option>
            </select>
          </label>
          <label v-if="activeTab !== 'classes'" class="org-select">
            <select v-model="statusFilter" aria-label="状态">
              <option value="all">全部状态</option>
              <template v-if="activeTab === 'assignments'">
                <option value="active">进行中</option>
                <option value="closed">已关闭</option>
              </template>
              <option v-else value="published">已发布</option>
              <option value="draft">草稿</option>
              <option value="archived">已归档</option>
            </select>
          </label>
        </div>
        <button v-if="activeTab === 'classes' && session.can('classes.write')" class="org-primary" :disabled="locked" @click="openClass">
          <OrgIcon name="plus" :size="17" />创建班级
        </button>
        <button v-if="activeTab === 'courses' && session.can('courses.write')" class="org-primary" :disabled="locked" @click="openCourse()">
          <OrgIcon name="plus" :size="17" />新建校本课程
        </button>
        <button v-if="activeTab === 'templates' && session.can('courses.write')" class="org-primary" :disabled="locked" @click="openTemplate()">
          <OrgIcon name="plus" :size="17" />新建教学模板
        </button>
        <button v-if="activeTab === 'assignments' && session.can('assignments.write')" class="org-primary" :disabled="locked" @click="openAssignment()">
          <OrgIcon name="plus" :size="17" />发布作业
        </button>
      </div>

      <div v-if="currentState.error" class="org-error" role="alert">
        <span>{{ currentState.error }}{{ currentState.loaded ? ' 当前仍显示上次读取的数据。' : '' }}</span>
        <button @click="loadCollection(activeTab)">重新读取{{ currentTab.label }}</button>
      </div>
      <div v-if="activeTab === 'assignments' && loadState.classes.error" class="org-error" role="alert">
        <span>班级目录读取失败，班级筛选可能不完整。{{ loadState.classes.error }}</span>
        <button @click="loadCollection('classes')">重试班级目录</button>
      </div>
      <div v-if="(activeTab === 'classes' || activeTab === 'assignments') && loadState.courses.error" class="org-error" role="alert">
        <span>课程目录读取失败，课程信息可能不完整。{{ loadState.courses.error }}</span>
        <button @click="loadCollection('courses')">重试课程目录</button>
      </div>
      <p v-if="currentState.loading" role="status" class="curriculum-loading">
        <span v-if="!currentState.loaded" class="org-skeleton-block"></span>正在读取{{ currentTab.label }}…
      </p>
      <div v-else-if="currentState.loaded && filtering && filtered.length" class="curriculum-result">
        <span role="status">已筛选出 {{ filtered.length }} 条，共 {{ collections[activeTab].value.length }} 条</span>
        <button class="org-text-btn" @click="clearFilters">清除筛选</button>
      </div>
      <div v-if="currentState.loaded && !filtered.length && !currentState.loading && !currentState.error" class="org-panel org-empty curriculum-empty">
        <OrgIcon :name="filtering ? 'search' : currentTab.icon" :size="30" />
        <h3>{{ filtering ? '没有符合条件的记录' : '这里还没有记录' }}</h3>
        <p>{{ emptyHint }}</p>
        <button v-if="filtering" class="org-secondary" @click="clearFilters">清除筛选</button>
      </div>

      <div v-else-if="activeTab === 'classes' && visibleClasses.length" class="org-panel curriculum-table-container">
        <div class="curriculum-table-scroll">
          <table class="org-table curriculum-table curriculum-classes" aria-label="班级列表">
            <thead>
              <tr>
                <th scope="col">班级</th>
                <th scope="col">班级教师</th>
                <th scope="col">有效学生</th>
                <th scope="col">已分配课程</th>
                <th scope="col">操作</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="item in visibleClasses" :key="item.id">
                <td class="curriculum-record">
                  <h3>{{ item.name }}</h3>
                  <small>{{ item.grade || '未设置年级' }} · 创建于 {{ displayDate(item.createdAt) }}</small>
                </td>
                <td data-label="班级教师">{{ item.teacherName || '暂未分配' }}</td>
                <td data-label="有效学生"><strong class="curriculum-number">{{ item.studentCount }}</strong> 名</td>
                <td class="curriculum-assigned" data-label="已分配课程">
                  <span v-if="!item.courseIds.length" class="curriculum-help">暂未分配课程</span>
                  <div v-else class="curriculum-tags">
                    <span v-for="id in item.courseIds.slice(0, 2)" :key="id">{{ courseName(id) }}</span>
                  </div>
                  <details v-if="item.courseIds.length > 2">
                    <summary>其余 {{ item.courseIds.length - 2 }} 门课程</summary>
                    <div class="curriculum-tags">
                      <span v-for="id in item.courseIds.slice(2)" :key="id">{{ courseName(id) }}</span>
                    </div>
                  </details>
                </td>
                <td class="curriculum-row-actions">
                  <div>
                    <button class="org-text-btn" :disabled="saving || checking" @click="switchTab('assignments', item.id)">查看作业</button>
                    <button v-if="session.can('assignments.write')" class="org-secondary" :disabled="locked" @click="openAssignment(item.id)">发布作业</button>
                  </div>
                </td>
              </tr>
            </tbody>
          </table>
        </div>
      </div>

      <div v-else-if="activeTab === 'courses' && visibleCourses.length" class="curriculum-grid">
        <article v-for="course in visibleCourses" :key="course.id" class="org-panel curriculum-card">
          <div class="curriculum-card-meta">
            <span>{{ course.schoolId ? '校本课程' : '公共课程' }} · {{ course.grade || '未设置年级' }}</span>
            <span class="curriculum-status" :data-status="course.status || 'draft'">{{ statusLabel(course.status) }}</span>
          </div>
          <header>
            <span class="curriculum-cover-frame">
              <span v-if="!mediaURL(course.coverUrl) || failedCoverUrls.get(course) === course.coverUrl" class="curriculum-cover-placeholder">
                {{ course.coverUrl?.trim() ? '封面加载失败' : '暂无封面' }}
              </span>
              <img
                v-if="mediaURL(course.coverUrl)" :key="coverRevision + ':' + course.coverUrl"
                class="curriculum-cover" v-media-src="mediaURL(course.coverUrl)" alt="" loading="lazy"
                @error="failedCoverUrls.set(course, course.coverUrl)" @load="failedCoverUrls.delete(course)"
              />
            </span>
            <div>
              <h3>{{ course.title }}</h3>
              <small>{{ [course.category, course.level].filter(Boolean).join(' · ') }}</small>
            </div>
          </header>
          <p>{{ course.summary || '暂无课程简介。' }}</p>
          <div class="curriculum-card-meta curriculum-course-details">
            <span><OrgIcon name="clock" :size="16" />{{ course.lessonCount }} 课时 · {{ course.durationMinutes }} 分钟</span>
            <span>{{ course.teacherName || '未填写教师' }}</span>
          </div>
          <footer>
            <button class="org-text-btn" :disabled="locked" @click="previewCourse(course)"><OrgIcon name="book" :size="17" />查看课时</button>
            <button v-if="courseEditable(course)" class="org-text-btn" :disabled="locked" @click="openCourse(course)"><OrgIcon name="edit" :size="16" />编辑课程</button>
            <span v-else class="curriculum-help">只读课程</span>
          </footer>
        </article>
      </div>

      <div v-else-if="activeTab === 'templates' && visibleTemplates.length" class="curriculum-grid">
        <article v-for="template in visibleTemplates" :key="template.id" class="org-panel curriculum-card">
          <div class="curriculum-card-meta">
            <span>{{ templateTypeLabel(template.type) }}</span>
            <span class="curriculum-status" :data-status="template.status">{{ statusLabel(template.status) }}</span>
          </div>
          <h3>{{ template.title }}</h3>
          <p>{{ template.summary || '暂无模板说明。' }}</p>
          <div v-if="template.tags.length" class="curriculum-tags">
            <span v-for="tag in template.tags" :key="tag">{{ tag }}</span>
          </div>
          <div class="curriculum-card-meta curriculum-course-details">
            <span>{{ [template.grade, template.subject].filter(Boolean).join(' · ') }}</span>
            <span>使用 {{ template.usageCount }} 次</span>
          </div>
          <footer>
            <button class="org-text-btn" :disabled="locked" @click="previewTemplate(template)">查看正文</button>
            <button v-if="template.status === 'published'" class="org-text-btn" :disabled="locked" @click="useTemplate(template)">使用并复制</button>
            <button v-if="session.can('courses.write')" class="org-text-btn" :disabled="locked" @click="openTemplate(template)">编辑模板</button>
          </footer>
        </article>
      </div>

      <div v-else-if="activeTab === 'assignments' && visibleAssignments.length" class="org-panel curriculum-table-container">
        <div class="curriculum-table-scroll">
          <table class="org-table curriculum-table curriculum-assignments" aria-label="作业列表">
            <thead>
              <tr>
                <th scope="col">作业</th>
                <th scope="col">班级与课程</th>
                <th scope="col">截止时间</th>
                <th scope="col">提交人数</th>
                <th scope="col">状态</th>
                <th scope="col">操作</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="assignment in visibleAssignments" :key="assignment.id">
                <td class="curriculum-record">
                  <h3>{{ assignment.title }}</h3>
                  <details v-if="assignment.description?.length > 60">
                    <summary>查看作业说明</summary>
                    <p>{{ assignment.description }}</p>
                  </details>
                  <p v-else>{{ assignment.description || '未填写说明' }}</p>
                </td>
                <td class="curriculum-audience" data-label="班级与课程">
                  {{ className(assignment.classId) }}<small>{{ courseName(assignment.courseId) }}</small>
                </td>
                <td data-label="截止时间"><time :datetime="assignment.dueAt">{{ displayDate(assignment.dueAt) }}</time></td>
                <td data-label="提交人数">
                  <strong class="curriculum-number">{{ assignment.submittedCount }}</strong> / {{ assignment.totalCount }}
                  <progress :value="completion(assignment)" max="100" :aria-label="assignment.title + '提交比例'" />
                </td>
                <td><span class="curriculum-status" :data-status="assignment.status">{{ statusLabel(assignment.status) }}</span></td>
                <td class="curriculum-row-actions">
                  <button class="org-text-btn" :disabled="locked" @click="openSubmissions(assignment)">查看提交<OrgIcon name="chevron-right" :size="16" /></button>
                </td>
              </tr>
            </tbody>
          </table>
        </div>
      </div>

      <nav v-if="pageCount > 1" class="curriculum-pagination" aria-label="记录分页">
        <button class="org-secondary" :disabled="page <= 1" @click="page--">上一页</button>
        <span aria-live="polite">{{ page }} / {{ pageCount }}</span>
        <button class="org-secondary" :disabled="page >= pageCount" @click="page++">下一页</button>
      </nav>
    </section>
    <p v-else class="org-message">当前账号没有课程或班级读取权限。</p>

    <OrgModal :open="!!editMode" :title="editTitle" :width="editMode === 'assignment' ? '720px' : '880px'" :busy="locked" @close="closeEditor()">
      <form id="curriculum-editor" class="curriculum-form" @submit.prevent="saveEditor" @input="formError = ''">
        <fieldset :disabled="locked || !!confirmPlan">
          <legend class="curriculum-sr-only">{{ editTitle }}</legend>
          <div v-if="editMode === 'class'" class="org-form-grid curriculum-form-grid">
            <label class="org-field">
              <span>班级名称</span>
              <input v-model="classForm.name" maxlength="80" required />
            </label>
            <label class="org-field">
              <span>年级</span>
              <input v-model="classForm.grade" maxlength="40" list="curriculum-grades" />
            </label>
            <label class="org-field full">
              <span>班级教师</span>
              <select v-model="classForm.teacherId" :disabled="!session.can('members.read') || loadState.members.loading || !!loadState.members.error">
                <option value="">暂不分配</option>
                <option v-for="teacher in teacherOptions" :key="teacher.member.userId" :value="teacher.member.userId">{{ teacher.user.nickname }}</option>
              </select>
            </label>
            <p v-if="!session.can('members.read')" class="curriculum-help full">当前账号无教师目录读取权限。</p>
            <p v-else-if="loadState.members.loading" class="curriculum-help full" role="status">正在读取教师目录…</p>
            <div v-else-if="loadState.members.error" class="org-error full" role="alert">
              {{ loadState.members.error }}<button type="button" @click="loadCollection('members')">重试教师目录</button>
            </div>
            <p v-else-if="!teacherOptions.length" class="curriculum-help full">暂无可分配的在职教师，可先创建班级。</p>

            <fieldset class="curriculum-choice full">
              <legend>分配已发布课程</legend>
              <p v-if="!session.can('courses.read')" class="curriculum-help">当前账号无课程目录读取权限。</p>
              <p v-else-if="loadState.courses.loading" class="curriculum-help" role="status">正在读取课程目录…</p>
              <div v-else-if="loadState.courses.error" class="org-error" role="alert">
                {{ loadState.courses.error }}<button type="button" @click="loadCollection('courses')">重试课程目录</button>
              </div>
              <template v-else-if="assignableCourses.length">
                <div class="curriculum-choice-toolbar">
                  <label class="org-search">
                    <OrgIcon name="search" :size="17" />
                    <input v-model="courseQuery" type="search" aria-label="搜索可分配课程" placeholder="搜索课程、年级或教师" @keydown.enter.prevent />
                  </label>
                  <span class="curriculum-help" role="status">已选 {{ classForm.courseIds.length }} / 100 门</span>
                </div>
                <div v-if="courseChoices.length" class="curriculum-options">
                  <label v-for="course in courseChoices" :key="course.id" class="org-check">
                    <input
                      v-model="classForm.courseIds" type="checkbox" :value="course.id" :aria-label="course.title"
                      :disabled="classForm.courseIds.length >= 100 && !classForm.courseIds.includes(course.id)"
                    />
                    <span>{{ course.title }}
                      <small>{{ course.schoolId ? '校本课程' : '公共课程' }} · {{ course.grade || '未设置年级' }} · {{ course.lessonCount }} 课时</small>
                    </span>
                  </label>
                </div>
                <div v-else class="curriculum-result">
                  <span>没有匹配的课程。</span>
                  <button type="button" class="org-text-btn" @click="courseQuery = ''">清除搜索</button>
                </div>
              </template>
              <p v-else class="curriculum-help">暂无可分配课程，可以先创建班级后再安排教学。</p>
            </fieldset>
          </div>

          <div v-else-if="editMode === 'assignment'" class="org-form-grid curriculum-form-grid">
            <label class="org-field">
              <span>目标班级</span>
              <select v-model="assignmentForm.classId" required :disabled="loadState.classes.loading || !!loadState.classes.error">
                <option value="">请选择班级</option>
                <option v-for="item in classes" :key="item.id" :value="item.id">{{ item.name }}</option>
              </select>
            </label>
            <label class="org-field">
              <span>关联课程</span>
              <select v-model="assignmentForm.courseId" :disabled="!assignmentClass || loadState.courses.loading || !!loadState.courses.error || !assignmentCourses.length">
                <option value="">自主创作</option>
                <option v-for="course in assignmentCourses" :key="course.id" :value="course.id">{{ course.title }}</option>
              </select>
            </label>
            <div v-if="loadState.classes.error || loadState.courses.error" class="org-error full" role="alert">
              <span>{{ loadState.classes.error || loadState.courses.error }}</span>
              <button type="button" @click="loadCollection('classes'); loadCollection('courses')">重试班级与课程</button>
            </div>
            <p v-else-if="loadState.classes.loading || loadState.courses.loading" class="curriculum-help full" role="status">正在读取班级与课程…</p>
            <p v-else-if="!classes.length" class="org-message full">暂无可发布作业的班级，请先确认班级和任课权限。</p>
            <p v-else-if="assignmentClass" class="curriculum-help full" role="status">
              {{ assignmentClass.name }} · {{ assignmentClass.studentCount }} 名有效学生 ·
              {{ assignmentCourses.length ? '可关联 ' + assignmentCourses.length + ' 门已分配课程' : '暂无可关联课程，可布置自主创作' }}
            </p>
            <label class="org-field full">
              <span>作业标题</span>
              <input v-model="assignmentForm.title" required maxlength="80" placeholder="例如：我的家乡故事" />
            </label>
            <label class="org-field full">
              <span>作业说明</span>
              <textarea v-model="assignmentForm.description" rows="4" maxlength="2000" placeholder="填写创作要求、提交内容和评价标准" />
            </label>
            <label class="org-field">
              <span>截止时间（本地时间）</span>
              <input v-model="assignmentForm.dueAt" type="datetime-local" required />
            </label>
            <p class="curriculum-help curriculum-deadline">学生只能提交本班作业。截止后仍允许补交，已关闭的作业不可提交。</p>
          </div>

          <template v-else-if="editMode === 'course'">
            <div class="org-form-grid curriculum-form-grid">
              <label class="org-field"><span>课程标题</span><input v-model="courseForm.title" required maxlength="80" /></label>
              <label class="org-field">
                <span>课程状态</span>
                <select v-model="courseForm.status">
                  <option value="draft">草稿</option>
                  <option value="published">发布给班级</option>
                  <option value="archived">已归档</option>
                </select>
              </label>
              <label class="org-field full"><span>课程简介</span><textarea v-model="courseForm.summary" rows="2" maxlength="400" /></label>
              <div class="curriculum-course-fields full">
                <label class="org-field"><span>年级</span><input v-model="courseForm.grade" maxlength="40" list="curriculum-grades" /></label>
                <label class="org-field"><span>分类</span><input v-model="courseForm.category" maxlength="40" /></label>
                <label class="org-field"><span>难度</span><input v-model="courseForm.level" maxlength="40" /></label>
              </div>
              <label class="org-field full">
                <span>封面地址</span>
                <input v-model="courseForm.coverUrl" maxlength="2048" placeholder="https:// 或站内绝对路径" />
              </label>
            </div>
            <section ref="lessonPanel" class="curriculum-lessons">
              <header>
                <div>
                  <h3>课时内容 <span>{{ courseForm.lessons.length }} / 100</span></h3>
                  <p class="curriculum-help">按下方顺序展示。发布时每个课时需提供教学正文或视频。</p>
                </div>
                <button class="org-secondary" type="button" :disabled="courseForm.lessons.length >= 100" @click="addLesson">
                  <OrgIcon name="plus" :size="17" />添加课时
                </button>
              </header>
              <details v-for="(lesson, index) in courseForm.lessons" :key="lesson.key" class="curriculum-lesson" :open="index === 0 || !lesson.id">
                <summary>第 {{ index + 1 }} 课时 · {{ lesson.title || '未填写标题' }}</summary>
                <div class="curriculum-lesson-actions">
                  <button type="button" class="org-text-btn" :aria-label="'上移第' + (index + 1) + '课时'" :disabled="index === 0" @click="moveLesson(index, -1)">上移</button>
                  <button type="button" class="org-text-btn" :aria-label="'下移第' + (index + 1) + '课时'" :disabled="index === courseForm.lessons.length - 1" @click="moveLesson(index, 1)">下移</button>
                  <button type="button" class="org-text-btn danger" :aria-label="'删除第' + (index + 1) + '课时'" @click="removeLesson(index)">删除</button>
                </div>
                <div class="org-form-grid curriculum-form-grid">
                  <label class="org-field"><span>第 {{ index + 1 }} 课时标题</span><input v-model="lesson.title" maxlength="80" required /></label>
                  <label class="org-field"><span>时长（分钟）</span><input v-model="lesson.durationMinutes" type="number" min="0" max="1440" step="1" required /></label>
                  <label class="org-field full"><span>课时简介</span><input v-model="lesson.summary" maxlength="300" /></label>
                  <label class="org-field full"><span>教学正文</span><textarea v-model="lesson.content" rows="4" maxlength="2000" /></label>
                  <label class="org-field full">
                    <span>视频地址</span>
                    <input v-model="lesson.videoUrl" maxlength="2048" placeholder="https:// 或站内绝对路径" />
                  </label>
                </div>
              </details>
              <p v-if="!courseForm.lessons.length" class="curriculum-help">尚未添加课时，可先保存为草稿。</p>
            </section>
            <p class="curriculum-help">{{ editingCourse ? '编辑基于 ' + displayDate(editingCourse.updatedAt) + ' 的课程版本。' : '课程保存在当前机构，发布后可分配给班级。' }}</p>
          </template>

          <div v-else-if="editMode === 'template'" class="org-form-grid curriculum-form-grid">
            <label class="org-field full"><span>模板标题</span><input v-model="templateForm.title" required maxlength="80" /></label>
            <label class="org-field">
              <span>模板类型</span>
              <select v-model="templateForm.type">
                <option value="lesson-plan">教学教案</option>
                <option value="activity">课堂活动</option>
                <option value="worksheet">学习单</option>
                <option value="rubric">评价量表</option>
              </select>
            </label>
            <label class="org-field">
              <span>模板状态</span>
              <select v-model="templateForm.status">
                <option value="draft">草稿</option>
                <option value="published">发布给教师</option>
                <option value="archived">已归档</option>
              </select>
            </label>
            <label class="org-field"><span>适用年级</span><input v-model="templateForm.grade" maxlength="40" /></label>
            <label class="org-field"><span>学科</span><input v-model="templateForm.subject" maxlength="40" /></label>
            <label class="org-field full"><span>模板说明</span><textarea v-model="templateForm.summary" rows="2" maxlength="400" /></label>
            <label class="org-field full"><span>模板正文</span><textarea v-model="templateForm.content" rows="8" maxlength="8000" /></label>
            <label class="org-field full">
              <span>模板标签</span>
              <input v-model="templateForm.tags" maxlength="250" />
              <small>以逗号分隔，最多 10 个标签，每个标签最多 20 字。</small>
            </label>
          </div>
        </fieldset>
        <datalist id="curriculum-grades">
          <option v-for="grade in ['一年级', '二年级', '三年级', '四年级', '五年级', '六年级', '初中']" :key="grade" :value="grade" />
        </datalist>
      </form>
      <template #footer>
        <div v-if="formError" class="org-form-error curriculum-form-error" role="alert">{{ formError }}</div>
        <span v-else-if="formDirty" class="curriculum-help curriculum-dirty">内容尚未保存</span>
        <button class="org-secondary" :disabled="locked" @click="closeEditor()">取消</button>
        <button v-if="recovery" class="org-primary" :disabled="checking" @click="recoveryOpen = true; checkRecovery()">查询原操作</button>
        <button v-else class="org-primary" type="submit" form="curriculum-editor" :disabled="locked || !session.can(editPermission)">
          {{ saving ? '正在提交…' : editMode === 'class' ? '创建班级' : editMode === 'assignment' ? '发布作业' : '保存并确认' }}
        </button>
      </template>
    </OrgModal>

    <OrgModal :open="!!coursePreview" :title="coursePreview?.title || '课时预览'" width="980px" @close="coursePreview = null">
      <div v-if="coursePreview" class="curriculum-preview">
        <aside aria-label="课时目录">
          <button
            v-for="(lesson, index) in coursePreview.lessons" :key="lesson.id || index"
            :aria-current="previewLesson === index ? 'true' : undefined" @click="previewLesson = index"
          >
            {{ index + 1 }}. {{ lesson.title }}
          </button>
          <p v-if="!coursePreview.lessons?.length" class="curriculum-help">该课程还没有课时。</p>
        </aside>
        <section v-if="selectedLesson">
          <h3>{{ selectedLesson.title }}</h3>
          <p class="curriculum-help">{{ selectedLesson.durationMinutes }} 分钟{{ selectedLesson.summary ? ' · ' + selectedLesson.summary : '' }}</p>
          <p v-if="selectedLesson.content" class="curriculum-prose">{{ selectedLesson.content }}</p>
          <video
            v-if="mediaURL(selectedLesson.videoUrl)" :key="selectedLesson.id + '-' + mediaVersion"
            v-media-src="mediaURL(selectedLesson.videoUrl)" controls preload="metadata"
            @error="mediaError = '课时视频暂时无法播放，请检查资源后重试。'"
          />
          <div v-if="mediaError" class="org-error" role="alert">
            {{ mediaError }}<button @click="mediaError = ''; mediaVersion++">重新加载视频</button>
          </div>
          <p v-else-if="selectedLesson.videoUrl && !mediaURL(selectedLesson.videoUrl)" class="org-form-error">视频地址不可用。</p>
          <p v-if="!selectedLesson.content && !selectedLesson.videoUrl" class="curriculum-help">当前课时尚未添加正文或视频。</p>
        </section>
      </div>
    </OrgModal>

    <OrgModal :open="!!templatePreview" :title="templatePreview?.title || '模板正文'" width="760px" :busy="saving || checking" @close="templatePreview = null">
      <template v-if="templatePreview">
        <div class="curriculum-card-meta">
          <span>{{ templateTypeLabel(templatePreview.type) }} · {{ statusLabel(templatePreview.status) }}</span>
          <span>使用 {{ templatePreview.usageCount }} 次</span>
        </div>
        <p v-if="copyMessage" role="status" class="org-message">{{ copyMessage }}</p>
        <div class="curriculum-prose curriculum-template-body" tabindex="0">{{ templatePreview.content || '该模板尚未填写正文。' }}</div>
      </template>
      <template #footer>
        <button class="org-secondary" :disabled="saving || checking" @click="templatePreview = null">关闭</button>
        <button v-if="templatePreview?.status === 'published'" class="org-primary" :disabled="locked" @click="useTemplate(templatePreview)">使用并复制</button>
      </template>
    </OrgModal>

    <OrgModal :open="submissionsOpen" :title="activeAssignment?.title || '作业提交'" width="1050px" :busy="locked" @close="closeSubmissions">
      <div v-if="activeAssignment" class="curriculum-submission-head">
        <div>
          <strong>{{ className(activeAssignment.classId) }} · {{ courseName(activeAssignment.courseId) }}</strong>
          <p class="curriculum-help">
            截止 {{ displayDate(activeAssignment.dueAt) }}
            <span v-if="!submissionsLoading && !submissionsError"> · 已提交 {{ submissions.length }} 人 · 待点评 {{ pendingReviews }} 人</span>
          </p>
        </div>
        <button class="org-secondary" :disabled="locked || reviewDirty || submissionsLoading" @click="loadSubmissions">
          <OrgIcon name="refresh" :size="16" />刷新提交名单
        </button>
      </div>
      <div v-if="submissionsError" class="org-error" role="alert">
        <span>{{ submissionsError }}{{ submissions.length ? ' 当前显示上次读取的名单，请重新读取后点评。' : '' }}</span>
        <button :disabled="locked || reviewDirty" @click="loadSubmissions">重新读取提交名单</button>
      </div>
      <p v-if="submissionsLoading" class="curriculum-loading" role="status">正在读取提交名单…</p>
      <p v-else-if="!submissionsError && !submissions.length" class="org-empty curriculum-empty">学生提交后会显示在这里。</p>

      <div v-if="submissions.length" class="curriculum-review">
        <aside aria-label="提交学生名单">
          <label class="org-search">
            <OrgIcon name="search" :size="17" />
            <input v-model="submissionQuery" type="search" aria-label="搜索提交学生" placeholder="搜索提交学生" />
          </label>
          <div ref="roster" class="curriculum-roster">
            <button
              v-for="item in visibleSubmissions" :key="item.id"
              :aria-current="selectedSubmission?.id === item.id ? 'true' : undefined"
              :disabled="locked || !!confirmPlan || submissionsLoading" @click="selectSubmission(item)"
            >
              <strong>{{ item.studentName }}</strong>
              <span class="curriculum-status" :data-status="item.status">{{ statusLabel(item.status) }}{{ item.status === 'reviewed' && item.score != null ? ' · ' + item.score + ' 分' : '' }}</span>
              <small>{{ displayDate(item.submittedAt) }}</small>
            </button>
            <div v-if="!visibleSubmissions.length" class="curriculum-result">
              <span>没有找到该学生。</span>
              <button type="button" class="org-text-btn" @click="submissionQuery = ''">清除搜索</button>
            </div>
          </div>
        </aside>

        <section v-if="selectedSubmission && (selectedInResults || reviewDirty || recovery)" aria-label="提交内容与点评">
          <header class="curriculum-student">
            <h3 ref="reviewHeading" tabindex="-1">{{ selectedSubmission.studentName }} 的提交</h3>
            <small>提交于 {{ displayDate(selectedSubmission.submittedAt) }}</small>
          </header>
          <div class="curriculum-submission-content">
            <div class="curriculum-work">
              <strong>{{ workTitle(selectedSubmission.workId) }}</strong>
              <button v-if="selectedSubmission.workId && session.can('works.read')" class="org-secondary" :disabled="locked || submissionsLoading" @click="previewSubmissionWork">
                <OrgIcon name="eye" :size="17" />预览学生提交的作品
              </button>
            </div>
            <div v-if="selectedSubmission.workId && loadState.works.error" class="org-error" role="alert">
              {{ loadState.works.error }}<button @click="loadCollection('works')">重试作品目录</button>
            </div>
            <p class="curriculum-prose">{{ selectedSubmission.content || '学生未填写补充说明。' }}</p>
          </div>

          <form v-if="session.can('submissions.review')" @submit.prevent="saveReview" @input="reviewError = ''">
            <fieldset :disabled="locked || !!confirmPlan || submissionsLoading || !!submissionsError">
              <legend class="curriculum-sr-only">点评作业</legend>
              <label class="org-field curriculum-score">
                <span>评分（0–100）</span>
                <input v-model="reviewForm.score" type="number" min="0" max="100" step="1" required />
              </label>
              <label class="org-field">
                <span>教师点评</span>
                <textarea v-model="reviewForm.feedback" rows="4" maxlength="1000" required />
              </label>
            </fieldset>
            <p v-if="selectedSubmission.reviewedAt" class="curriculum-help">上次点评：{{ selectedSubmission.reviewedBy || '教师' }} · {{ displayDate(selectedSubmission.reviewedAt) }}</p>
            <div v-if="reviewError" class="org-form-error" role="alert">{{ reviewError }}</div>
            <div class="curriculum-review-actions">
              <span v-if="reviewDirty" class="curriculum-help curriculum-dirty">点评尚未保存</span>
              <button
                v-if="nextPending" type="button" class="org-text-btn"
                :disabled="locked || reviewDirty || submissionsLoading || !!submissionsError || !!confirmPlan" @click="goToNextReview"
              >
                下一份待点评<OrgIcon name="chevron-right" :size="16" />
              </button>
              <button v-if="recovery" type="button" class="org-primary" :disabled="checking" @click="recoveryOpen = true; checkRecovery()">查询原点评</button>
              <button v-else class="org-primary" :disabled="locked || !!confirmPlan || submissionsLoading || !!submissionsError">保存点评</button>
            </div>
          </form>
          <template v-else>
            <p v-if="selectedSubmission.status === 'reviewed'" class="curriculum-prose">
              <strong v-if="selectedSubmission.score != null">{{ selectedSubmission.score }} 分 · </strong>{{ selectedSubmission.feedback }}
            </p>
            <p v-if="selectedSubmission.reviewedAt" class="curriculum-help">上次点评：{{ selectedSubmission.reviewedBy || '教师' }} · {{ displayDate(selectedSubmission.reviewedAt) }}</p>
            <p class="curriculum-help">当前账号只可查看点评。</p>
          </template>
        </section>
        <p v-else-if="visibleSubmissions.length" class="org-empty curriculum-empty" role="status">请从搜索结果中选择学生，查看提交内容。</p>
      </div>
    </OrgModal>

    <OrgModal :open="!!confirmPlan" :title="'确认' + (confirmPlan?.label || '提交')" width="560px" :busy="saving" @close="confirmPlan = null">
      <p class="curriculum-confirm-summary">{{ confirmPlan?.summary }}</p>
      <p class="curriculum-help">提交期间会保留本次内容。若结果未确认，将先查询原记录。</p>
      <template #footer>
        <button class="org-secondary" :disabled="saving" @click="confirmPlan = null">返回修改</button>
        <button class="org-primary" :disabled="saving" @click="confirmWrite">{{ saving ? '正在提交…' : '确认提交' }}</button>
      </template>
    </OrgModal>

    <OrgModal :open="submissionPreviewOpen" title="学生作品只读预览" width="1050px" @close="closeSubmissionPreview">
      <p v-if="submissionPreviewLoading" class="curriculum-loading" role="status">正在读取学生作品…</p>
      <div v-if="submissionPreviewError" class="org-error" role="alert">
        {{ submissionPreviewError }}<button class="org-secondary" @click="previewSubmissionWork">重新读取作品预览</button>
      </div>
      <WorkPreview v-if="submissionPreview" :detail="submissionPreview" />
    </OrgModal>

    <OrgModal
      :open="recoveryOpen && !!recovery" :title="recovery?.conflict ? '核对最新记录' : '核对原操作结果'"
      width="680px" :busy="checking" :closable="false"
    >
      <p class="curriculum-help">
        {{ recovery?.conflict ? '系统仅保留请求标识与编辑时版本，不保存本次正文。请读取最新记录核对；若目标已删除或无法读取，可放弃本次未保存的修改。' : '页面不会重复发送本次操作。找到记录后，请确认当前保存结果。' }}
      </p>
      <p v-if="checking" class="curriculum-loading" role="status">正在查询原记录…</p>
      <div v-if="recoveryError" class="org-error" role="alert">{{ recoveryError }}</div>
      <div v-if="recovered" class="curriculum-recovered">
        <strong>{{ recoveredTitle }}</strong>
        <dl>
          <dt>最近记录时间</dt><dd>{{ displayDate(recoveredTime) }}</dd>
          <template v-if="'status' in recovered"><dt>状态</dt><dd>{{ statusLabel(recovered.status) }}</dd></template>
          <template v-if="'courseIds' in recovered">
            <dt>班级教师</dt><dd>{{ recovered.teacherName || '暂未分配' }}</dd>
            <dt>已分配课程</dt><dd>{{ recovered.courseIds.map(courseName).join('、') || '暂未分配课程' }}</dd>
          </template>
          <template v-if="'classId' in recovered"><dt>班级</dt><dd>{{ className(recovered.classId) }}</dd></template>
          <template v-if="'dueAt' in recovered">
            <dt>关联课程</dt><dd>{{ courseName(recovered.courseId) }}</dd>
            <dt>截止时间</dt><dd>{{ displayDate(recovered.dueAt) }}</dd>
            <dt>作业说明</dt><dd>{{ recovered.description || '未填写说明' }}</dd>
          </template>
          <template v-if="'lessonCount' in recovered"><dt>课时</dt><dd>{{ recovered.lessons?.length || 0 }}</dd></template>
          <template v-if="'summary' in recovered && recovered.summary"><dt>简介</dt><dd>{{ recovered.summary }}</dd></template>
          <template v-if="'submittedAt' in recovered">
            <dt>提交时间</dt><dd>{{ displayDate(recovered.submittedAt) }}</dd>
            <template v-if="recovered.status === 'reviewed'">
              <dt>教师点评</dt><dd><strong v-if="recovered.score != null">{{ recovered.score }} 分 · </strong>{{ recovered.feedback }}</dd>
            </template>
          </template>
        </dl>
      </div>
      <template #footer>
        <button v-if="recovery?.conflict" class="org-text-btn danger" :disabled="checking" @click="abandonConflict">放弃本次修改</button>
        <button v-if="manualEndAvailable" class="org-text-btn danger" @click="openManualEnd">人工结束未知状态</button>
        <button class="org-secondary" :disabled="checking" @click="deferRecovery">稍后核对</button>
        <button class="org-secondary" :disabled="checking" @click="checkRecovery">重新查询</button>
        <button class="org-primary" :disabled="checking || !recoveryReady" @click="acceptRecovery">{{ recovery?.conflict ? '载入最新内容' : '确认查询到的结果' }}</button>
      </template>
    </OrgModal>
    <OrgUnknownCommandExitModal
      :open="manualEndOpen && !!recovery" :busy="checking || saving" :error="manualEndError"
      @close="cancelManualEnd" @confirm="confirmManualEnd"
    />
  </div>
</template>
