const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');
const { webcrypto } = require('node:crypto');
const vue = require('vue');
const { parse, compileScript } = require('vue/compiler-sfc');
const ts = require('typescript');

class ApiError extends Error { constructor(message, status, code = status) { super(message); this.status = status; this.code = code; } get commitUnconfirmed() { return this.code === 1504; } }
const copy = value => JSON.parse(JSON.stringify(value));
const settle = async () => { await vue.nextTick(); await new Promise(setImmediate); await vue.nextTick(); };
const deferred = () => { let resolve, reject; const promise = new Promise((done, fail) => { resolve = done; reject = fail; }); return { promise, resolve, reject }; };
const allowed = ['classes.read', 'classes.write', 'courses.read', 'courses.write', 'members.read', 'works.read', 'assignments.write', 'submissions.review'];
const sessionFixture = (permissions = allowed) => vue.reactive({ admin: { id: 'principal-test', role: 'org_admin' }, organization: { id: 'org-test' }, signedIn: true, generation: 0, permissions: [...permissions], can(value) { return this.permissions.includes(value); } });
const lesson = (id = 'lesson-one', extra = {}) => ({ id, title: '观察课时', summary: '观察与表达', durationMinutes: 40, content: '真实教学正文', videoUrl: '/lesson.mp4', sort: 1, ...extra });
const course = (extra = {}) => ({ id: 'course-one', schoolId: 'org-test', title: '观察课程', summary: '课程说明', coverUrl: '', grade: '三年级', category: '校本课程', level: '基础', status: 'published', lessons: [lesson()], lessonCount: 1, durationMinutes: 40, teacherName: '测试教师', createdAt: '2026-01-01T00:00:00Z', updatedAt: '2026-01-01T00:00:00.123456789Z', ...extra });
const classGroup = (extra = {}) => ({ id: 'class-one', organizationId: 'org-test', name: '观察班级', grade: '三年级', teacherId: 'teacher-one', teacherName: '测试教师', courseIds: ['course-one'], studentCount: 2, createdAt: '2026-01-01T00:00:00Z', ...extra });
const template = (extra = {}) => ({ id: 'template-one', organizationId: 'org-test', title: '观察学习单', type: 'worksheet', grade: '三年级', subject: '语文', summary: '模板说明', content: '教学正文', tags: ['观察'], status: 'published', usageCount: 0, createdAt: '2026-01-01T00:00:00Z', updatedAt: '2026-01-01T00:00:00.123456789Z', ...extra });
const assignment = (extra = {}) => ({ id: 'assignment-one', organizationId: 'org-test', classId: 'class-one', courseId: 'course-one', title: '观察作业', description: '完成观察星页', status: 'active', dueAt: '2099-01-01T00:00:00Z', submittedCount: 1, totalCount: 2, createdAt: '2026-01-01T00:00:00Z', ...extra });
const submission = (extra = {}) => ({ id: 'submission-one', assignmentId: 'assignment-one', organizationId: 'org-test', classId: 'class-one', studentId: 'student-one', studentName: '测试学生', workId: 'work-one', content: '提交说明', status: 'submitted', submittedAt: '2026-01-01T00:00:00.123456789Z', ...extra });
const work = () => ({ id: 'work-one', ownerId: 'student-one', ownerName: '测试学生', title: '学生观察星页', type: 'book', coverUrl: '', status: 'draft', ratio: '4:3', pageCount: 1, likeCount: 0, viewCount: 0, updatedAt: '2026-01-01T00:00:00Z' });
const preview = () => ({ work: work(), document: { schemaVersion: 1, workId: 'work-one', revision: 1, updatedAt: '2026-01-01T00:00:00Z', meta: { title: '学生观察星页', author: '测试学生', ratio: '4:3' }, pages: [{ id: 'page-one', ratio: '4:3', background: '', backgroundColor: '#fff', narration: '观察故事', objects: [] }] } });
const renderer = vue.createRenderer({ createElement: () => ({}), createText: () => ({}), createComment: () => ({}), insert() {}, remove() {}, setText() {}, setElementText() {}, patchProp() {}, parentNode: () => null, nextSibling: () => null });
function evaluate(source, modules, extras = {}) {
  const exports = {};
  vm.runInNewContext(ts.transpileModule(source, { compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022 } }).outputText, { exports, require: name => { if (Object.hasOwn(modules, name)) return modules[name]; if (name.endsWith('.vue') || name.endsWith('.css')) return {}; throw new Error('未知课程测试依赖 ' + name); }, console, crypto: webcrypto, URL, Uint8Array, structuredClone: value => copy(value), ...extras });
  return exports;
}
const values = evaluate(fs.readFileSync(path.join(__dirname, '../src/views/courses/values.ts'), 'utf8'), {});
const workModel = evaluate(fs.readFileSync(path.join(__dirname, '../src/views/works/model.ts'), 'utf8'), {});
function mount(api, session = sessionFixture(), extras = {}) {
  const filename = path.join(__dirname, '../src/views/CoursesView.vue'), guards = [], notices = [], events = new Map(), storage = new Map();
  const route = vue.reactive({ query: { tab: 'classes' } });
  const { descriptor } = parse(fs.readFileSync(filename, 'utf8'), { filename });
  const component = evaluate(compileScript(descriptor, { id: 'curriculum' }).content, {
    vue, 'vue-router': { onBeforeRouteLeave: guard => guards.push(guard), useRoute: () => route, useRouter: () => ({ replace: async value => { route.query = value.query; } }) },
    '@starpage/api-client': { ApiError, formatApiError: failure => failure.message }, '../lib/api': { api, API_BASE_URL: '' }, '../stores/session': { useOrgSession: () => session }, '../stores/toast': { useOrgToast: () => ({ success: value => notices.push(value), error: value => notices.push(value) }) }, './courses/values': values, './works/model': workModel,
  }, { window: { location: { origin: 'https://org.example.invalid' }, confirm: () => true, addEventListener: (key, value) => events.set(key, value), removeEventListener: key => events.delete(key) }, sessionStorage: { getItem: key => storage.get(key) || null, setItem: (key, value) => storage.set(key, value), removeItem: key => storage.delete(key) }, navigator: { clipboard: { writeText: async () => {} } }, ...extras }).default;
  let state;
  const app = renderer.createApp({ ...component, setup(props, context) { state = component.setup(props, context); return () => null; } }); app.mount({});
  return { state, session, route, guards, notices, events, storage, unmount: () => app.unmount() };
}
function apiFixture(extra = {}) {
  const data = { classes: [classGroup()], courses: [course()], templates: [template()], assignments: [assignment()], members: [{ member: { id: 'member-teacher', organizationId: 'org-test', userId: 'teacher-one', role: 'teacher', status: 'active' }, user: { id: 'teacher-one', organizationId: 'org-test', role: 'teacher', status: 'active', nickname: '测试教师' } }], works: [work()], submissions: [submission()], ...extra };
  const calls = [];
  const api = { get: async (url, query) => { calls.push({ method: 'get', url, query }); if (url.endsWith('/submissions')) return copy(data.submissions); if (url.endsWith('/preview')) return preview(); const key = url.split('/').at(-1); if (data[key]) return copy(data[key]); throw new ApiError('测试记录暂不可读', 404); }, post: async () => { throw new Error('没有模拟写操作'); }, patch: async () => { throw new Error('没有模拟写操作'); } };
  return { api, data, calls };
}

test('课程目录：分区独立失败恢复、旧响应隔离与只读公共课程', async t => {
  const fixture = apiFixture(), pending = deferred(); let classesReads = 0, failTemplates = true;
  const original = fixture.api.get;
  fixture.api.get = async (url, query) => { if (url.endsWith('/classes') && ++classesReads === 1) return pending.promise; if (url.endsWith('/templates') && failTemplates) throw new Error('模板读取失败'); return original(url, query); };
  const app = mount(fixture.api); t.after(app.unmount); await settle(); await app.state.loadCollection('classes'); pending.resolve([classGroup({ name: '迟到班级' })]); await settle();
  assert.equal(app.state.classes.value[0].name, '观察班级'); assert.match(app.state.loadState.templates.error, /模板读取失败/); assert.equal(app.state.courses.value.length, 1);
  failTemplates = false; await app.state.loadCollection('templates'); assert.equal(app.state.templates.value.length, 1);
  app.state.openCourse(course({ schoolId: '' })); assert.equal(app.state.editMode.value, null);
  app.state.openCourse(course()); assert.equal(app.state.editMode.value, 'course');
});

test('课程字段：完整课时ID、正文视频和顺序保留，空课时拒绝且不截断', () => {
  const draft = values.courseDraft(course({ lessons: [lesson(), lesson('lesson-two', { title: '第二课时' })] }));
  const first = draft.lessons.shift(); draft.lessons.push(first);
  const payload = values.coursePayload(draft, 'https://org.example.invalid');
  assert.deepEqual(Array.from(payload.lessons, value => value.id), ['lesson-two', 'lesson-one']); assert.equal(payload.lessons[0].content, '真实教学正文'); assert.equal(payload.lessons[0].videoUrl, '/lesson.mp4'); assert.equal(payload.lessons[0].sort, 1);
  draft.lessons.push({ ...draft.lessons[0], id: '', title: '', content: '不能丢弃' }); assert.throws(() => values.coursePayload(draft, 'https://org.example.invalid'), /标题/);
  assert.equal(draft.lessons.length, 3); assert.throws(() => values.templatePayload({ ...values.templateDraft(template()), content: '', status: 'published' }), /正文/);
  assert.equal(values.catalogRows('classes', [classGroup({ courseIds: null })], 'org-test', true)[0].courseIds.length, 0);
  assert.throws(() => values.catalogRows('courses', [course({ schoolId: 'other-org' })], 'org-test', true), /范围/);
});

test('课程保存：原纳秒版本、提交快照、busy互斥和失败保留编辑', async t => {
  const fixture = apiFixture(), held = deferred(); let input, writes = 0;
  fixture.api.patch = (url, body) => { writes++; input = copy(body); return held.promise; };
  const app = mount(fixture.api); t.after(app.unmount); await settle(); app.state.openCourse(app.state.courses.value[0]); app.state.courseForm.title = '新的课程标题'; app.state.saveEditor();
  const saving = app.state.confirmWrite(); await settle(); await app.state.confirmWrite(); app.state.closeEditor();
  assert.equal(writes, 1); assert.equal(input.expectedUpdatedAt, '2026-01-01T00:00:00.123456789Z'); assert.equal(app.state.editMode.value, 'course');
  app.state.courseForm.title = '迟到输入'; assert.equal(input.title, '新的课程标题'); held.reject(new ApiError('正文拒绝', 400)); await saving;
  assert.equal(app.state.courseForm.title, '迟到输入'); assert.equal(app.state.recovery.value, null); assert.match(app.state.formError.value, /正文拒绝/);
});

test('课程创建未知结果：404不解锁不重发，原请求成功后读取准确记录', async t => {
  const fixture = apiFixture(); let writes = 0, key, receipt = null;
  fixture.api.post = async (url, body) => { writes++; key = body.requestKey; throw new ApiError('结果未确认', 503, 1504); };
  const original = fixture.api.get; fixture.api.get = async (url, query) => { if (url.includes('/operations/')) { if (!receipt) throw new ApiError('没有记录', 404); return receipt; } return original(url, query); };
  const app = mount(fixture.api); t.after(app.unmount); await settle(); app.state.openCourse(); app.state.courseForm.title = '新课程'; app.state.saveEditor(); await app.state.confirmWrite(); await settle();
  await app.state.checkRecovery(); assert.equal(app.state.recoveryReady.value, false); app.state.saveEditor(); await app.state.confirmWrite(); assert.equal(writes, 1);
  fixture.data.courses.push(course({ id: 'created-course', title: '新课程', status: 'draft', lessons: [] })); receipt = { requestKey: key, kind: 'course.create', resourceId: 'created-course', organizationId: 'org-test', actorId: 'principal-test', status: 'succeeded' };
  await app.state.checkRecovery(); assert.equal(app.state.recoveryReady.value, true); app.state.acceptRecovery(); assert.equal(app.state.recovery.value, null); assert.equal(writes, 1);
});

test('课程未知编辑：其他修改不证明本次成功，只有当前内容匹配才能确认', async t => {
  const fixture = apiFixture(); let writes = 0, submitted;
  fixture.api.patch = async (url, body) => { writes++; submitted = copy(body); fixture.data.courses = [course({ title: '其他人的修改', updatedAt: '2026-01-02T00:00:00Z' })]; throw new ApiError('结果未确认', 503, 1504); };
  const app = mount(fixture.api); t.after(app.unmount); await settle(); app.state.openCourse(app.state.courses.value[0]); app.state.courseForm.title = '本次要保存'; app.state.saveEditor(); await app.state.confirmWrite(); await settle(); await app.state.checkRecovery();
  assert.equal(app.state.recoveryReady.value, false); assert.match(app.state.recoveryError.value, /不同|核对/);
  fixture.data.courses = [course({ ...submitted, updatedAt: '2026-01-02T00:00:00Z' })]; await app.state.checkRecovery(); assert.equal(app.state.recoveryReady.value, true); assert.equal(writes, 1);
});

test('班级和作业：课程所属班级、未来截止与发布字段完整校验', async t => {
  const fixture = apiFixture(), app = mount(fixture.api); t.after(app.unmount); await settle(); app.state.openClass(); app.state.classForm.name = '新班级'; app.state.classForm.teacherId = 'missing'; app.state.saveEditor(); assert.equal(app.state.confirmPlan.value, null);
  await app.state.loadCollection('members'); app.state.classForm.teacherId = 'teacher-one'; app.state.classForm.courseIds = ['course-one']; app.state.saveEditor(); assert.equal(app.state.confirmPlan.value.kind, 'class.create'); app.state.confirmPlan.value = null; app.state.closeEditor(true);
  app.state.openAssignment('class-one'); app.state.assignmentForm.title = '课堂作业'; app.state.assignmentForm.courseId = 'unassigned'; app.state.assignmentForm.dueAt = '2099-01-01T08:00'; app.state.saveEditor(); assert.equal(app.state.confirmPlan.value, null);
  app.state.assignmentForm.courseId = 'course-one'; app.state.assignmentForm.dueAt = '2020-01-01T08:00'; app.state.saveEditor(); assert.match(app.state.formError.value, /截止/);
  app.state.assignmentForm.dueAt = '2099-01-01T08:00'; app.state.saveEditor(); assert.equal(app.state.confirmPlan.value.payload.courseId, 'course-one'); assert.match(app.state.confirmPlan.value.payload.dueAt, /2099-/);
});

test('模板使用：明确请求标识、一次计数与剪贴板失败反馈', async t => {
  const fixture = apiFixture(); let writes = 0, copied = 0, body;
  fixture.api.post = async (url, input) => { writes++; body = input; return template({ usageCount: 1 }); };
  const app = mount(fixture.api, sessionFixture(), { navigator: { clipboard: { writeText: async () => { copied++; throw new Error('不能复制'); } } } }); t.after(app.unmount); await settle(); app.state.useTemplate(app.state.templates.value[0]); await app.state.confirmWrite(); await settle();
  assert.equal(writes, 1); assert.equal(copied, 1); assert.match(body.requestKey, /^[A-Za-z0-9_-]{8,100}$/); assert.match(app.state.copyMessage.value, /手动复制/);
});

test('作业点评：合法零分、原提交与原点评时间、刷新选中版本', async t => {
  const fixture = apiFixture(); let body;
  fixture.api.post = async (url, input) => { body = copy(input); return submission({ score: input.score, feedback: input.feedback, status: 'reviewed', reviewedAt: '2026-01-02T00:00:00Z' }); };
  const app = mount(fixture.api); t.after(app.unmount); await settle(); app.state.openSubmissions(app.state.assignments.value[0]); await settle();
  app.state.reviewForm.score = 0; app.state.reviewForm.feedback = '请继续修改'; app.state.saveReview(); await app.state.confirmWrite();
  assert.equal(body.score, 0); assert.equal(body.expectedReviewedAt, ''); assert.equal(body.expectedSubmittedAt, fixture.data.submissions[0].submittedAt);
  fixture.data.submissions = [submission({ status: 'reviewed', score: 55, feedback: '新的点评', reviewedAt: '2026-01-03T00:00:00Z' })]; await app.state.loadSubmissions();
  assert.equal(app.state.selectedSubmission.value.reviewedAt, '2026-01-03T00:00:00Z'); assert.equal(app.state.reviewForm.score, 55);
});

test('作品预览：只读真实草稿，切换学生或身份后迟到响应不回填', async t => {
  const fixture = apiFixture(), held = deferred(); const original = fixture.api.get; fixture.api.get = (url, query) => url.endsWith('/preview') ? held.promise : original(url, query);
  const app = mount(fixture.api); t.after(app.unmount); await settle(); app.state.openSubmissions(app.state.assignments.value[0]); await settle();
  const pending = app.state.previewSubmissionWork(); app.state.closeSubmissionPreview(); held.resolve(preview()); await pending; assert.equal(app.state.submissionPreview.value, null);
  await app.state.previewSubmissionWork(); assert.equal(app.state.submissionPreview.value.work.id, 'work-one'); assert.equal(app.state.submissionPreview.value.document.pages[0].narration, '观察故事');
  app.session.generation++; app.session.permissions = []; await settle(); assert.equal(app.state.submissionPreview.value, null); assert.equal(app.state.classes.value.length, 0);
});

test('权限与离开：未授权目录不请求，教师不编辑公共课，未保存拦截', async t => {
  const fixture = apiFixture(), session = sessionFixture(['classes.read']), app = mount(fixture.api, session, { window: { location: { origin: 'https://org.example.invalid' }, confirm: () => false, addEventListener() {}, removeEventListener() {} } }); t.after(app.unmount); await settle();
  assert.deepEqual(fixture.calls.map(call => call.url), ['/api/org/v1/classes', '/api/org/v1/assignments']); app.state.openCourse(); assert.equal(app.state.editMode.value, null);
  session.permissions = [...allowed]; session.generation++; await settle(); app.state.openCourse(); app.state.courseForm.title = '未保存'; assert.equal(app.guards[0](), false);
  app.unmount(); const old = fixture.calls.length; await app.state.loadCollection('courses'); assert.equal(fixture.calls.length, old);
});
