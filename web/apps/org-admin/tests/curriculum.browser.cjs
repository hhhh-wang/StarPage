const test = require('node:test');
const assert = require('node:assert/strict');
const { randomUUID } = require('node:crypto');
const { openApp } = require('./browser-helper.cjs');
const copy = value => JSON.parse(JSON.stringify(value));
const allowed = ['dashboard.read', 'classes.read', 'classes.write', 'courses.read', 'courses.write', 'members.read', 'works.read', 'assignments.write', 'submissions.review'];
const course = (index = 1, extra = {}) => ({ id: `course-${index}`, schoolId: 'org-test', title: `校本观察课程 ${index}`, summary: '观察、表达与原创作品', coverUrl: '', grade: '三年级', category: '校本课程', level: '基础', status: 'published', lessons: [{ id: `lesson-${index}`, title: '观察课时', summary: '观察校园', durationMinutes: 40, content: '教学正文原内容', videoUrl: '', sort: 1 }], lessonCount: 1, durationMinutes: 40, teacherName: '测试教师', createdAt: '2026-01-01T00:00:00Z', updatedAt: '2026-01-01T00:00:00.123456789Z', ...extra });
const classGroup = index => ({ id: `class-${index}`, organizationId: 'org-test', name: `观察班级 ${index}`, grade: '三年级', teacherId: 'teacher-one', teacherName: '测试教师', courseIds: ['course-1'], studentCount: 25, createdAt: '2026-01-01T00:00:00Z' });
const template = (extra = {}) => ({ id: 'template-one', organizationId: 'org-test', title: '自然观察学习单', type: 'worksheet', grade: '三年级', subject: '语文', summary: '教学说明', content: '观察树叶，记录颜色，写下故事。', tags: ['观察'], status: 'published', usageCount: 0, createdAt: '2026-01-01T00:00:00Z', updatedAt: '2026-01-01T00:00:00.123456789Z', ...extra });
const assignment = () => ({ id: 'assignment-one', organizationId: 'org-test', classId: 'class-1', courseId: 'course-1', title: '校园观察作业', description: '用星页记录校园观察', status: 'active', dueAt: '2099-01-01T00:00:00Z', submittedCount: 1, totalCount: 25, createdAt: '2026-01-01T00:00:00Z' });
const submission = extra => ({ id: 'submission-one', assignmentId: 'assignment-one', organizationId: 'org-test', classId: 'class-1', studentId: 'student-one', studentName: '测试学生', workId: 'work-one', content: '我观察了校园的小树', status: 'submitted', submittedAt: '2026-01-01T00:00:00.123456789Z', ...extra });
const work = () => ({ id: 'work-one', ownerId: 'student-one', ownerName: '测试学生', title: '校园小树星页', type: 'book', status: 'draft', coverUrl: '', ratio: '4:3', pageCount: 1, likeCount: 0, viewCount: 0, updatedAt: '2026-01-01T00:00:00Z' });
const preview = () => ({ work: work(), document: { schemaVersion: 1, workId: 'work-one', revision: 3, updatedAt: '2026-01-01T00:00:00Z', meta: { title: '校园小树星页', author: '测试学生', ratio: '4:3' }, pages: [{ id: 'page-one', index: 0, kind: 'page', ratio: '4:3', background: '', backgroundColor: '#e2f0e8', narration: '小树在春天长高了', objects: [{ id: 'caption', type: 'text', x: 80, y: 90, width: 1000, height: 160, rotation: 0, zIndex: 1, visible: true, name: '旁白', props: { text: '小树的春天', fontFamily: 'Microsoft YaHei', fontSize: 68, color: '#234536' } }] }] } });
function scenario() { return { permissions: [...allowed], role: 'org_admin', actorId: 'principal-test', failTemplates: false, unknown: false, conflict: false, receipt: null, commandReads: 0, operationReads: 0, courses: [course(1), course(2, { schoolId: '' })], classes: Array.from({ length: 12 }, (_, i) => classGroup(i + 1)), templates: [template()], assignments: [assignment()], submissions: [submission()], requests: [], writes: [] }; }
async function prepare(t, state) {
  const app = await openApp(t, async (request, url) => {
    state.requests.push({ path: url.pathname, method: request.method() });
    if (url.pathname === '/api/org/v1/auth/me') return { data: { admin: { id: state.actorId, organizationId: 'org-test', displayName: '测试机构教师', status: 'active', role: state.role }, organization: { id: 'org-test', name: '测试星页学校', code: 'ORG_TEST', status: 'active', brandColor: '#2e6b56' }, permissions: state.permissions } };
    if (url.pathname === '/api/v1/public/config') return { data: { environment: 'test' } };
    if (url.pathname.endsWith('/preview')) return { data: preview() };
    if (url.pathname.startsWith('/api/org/v1/curriculum-commands/')) {
      state.commandReads++;
      return state.receipt ? { data: state.receipt } : { status: 404, code: 1404, message: '尚未找到原请求' };
    }
    if (url.pathname.includes('/operations/')) {
      state.operationReads++;
      return { status: 500, message: '课程与模板恢复不得读取通用操作记录' };
    }
    if (request.method() !== 'GET') {
      const input = request.postDataJSON(); state.writes.push({ path: url.pathname, method: request.method(), input });
      if (state.unknown) return { status: 503, code: 1504, message: '操作结果待核对' };
      if (state.conflict) { if (url.pathname === '/api/org/v1/courses/course-1') state.courses = []; return { status: 409, code: 1409, message: '课程已被其他管理员修改' }; }
      if (url.pathname === '/api/org/v1/courses') { const next = course(3, { ...input, updatedAt: '2026-01-02T00:00:00Z' }); state.courses.push(next); return { data: next }; }
      if (url.pathname === '/api/org/v1/courses/course-1') { state.courses[0] = { ...state.courses[0], ...input, updatedAt: '2026-01-02T00:00:00Z' }; return { data: state.courses[0] }; }
      if (url.pathname.endsWith('/use')) { state.templates[0].usageCount++; return { data: state.templates[0] }; }
      if (url.pathname.endsWith('/review')) { state.submissions[0] = submission({ ...input, status: 'reviewed', reviewedAt: '2026-01-02T00:00:00Z' }); return { data: state.submissions[0] }; }
      if (url.pathname === '/api/org/v1/classes') { const next = { ...classGroup(13), ...input }; state.classes.push(next); return { data: next }; }
      if (url.pathname === '/api/org/v1/assignments') { const next = { ...assignment(), ...input, id: 'assignment-two' }; state.assignments.push(next); return { data: next }; }
      return { status: 400, message: '未配置写入' };
    }
    if (url.pathname === '/api/org/v1/templates') return state.failTemplates ? { status: 503, message: '教学模板暂时不可读' } : { data: state.templates };
    if (url.pathname === '/api/org/v1/classes') return { data: state.classes };
    if (url.pathname === '/api/org/v1/courses') return { data: state.courses };
    if (url.pathname === '/api/org/v1/assignments') return { data: state.assignments };
    if (url.pathname.endsWith('/submissions')) return { data: state.submissions };
    if (url.pathname === '/api/org/v1/members') return { data: [{ member: { id: 'member-teacher', organizationId: 'org-test', userId: 'teacher-one', role: 'teacher', status: 'active' }, user: { id: 'teacher-one', organizationId: 'org-test', role: 'teacher', status: 'active', nickname: '测试教师' } }] };
    if (url.pathname === '/api/org/v1/works') return { data: [work()] };
    return { status: 404 };
  });
  await app.context.addInitScript(token => localStorage.setItem('starpage.orgAdmin.accessToken', token), randomUUID());
  return app;
}
async function clickTab(page, name) { await page.getByRole('navigation', { name: '教学分区', exact: true }).getByRole('button', { name: new RegExp(`^${name}`) }).click(); }
async function checkCopy(app) { assert.equal((await app.page.locator('body').innerText()).includes('绘本'), false); await app.checkFonts(['.curriculum-heading h2']); }

test('机构课程构建：四分区字体布局、分页、独立错误与教师只读范围', { timeout: 45000 }, async t => {
  const state = scenario(); state.failTemplates = true; const app = await prepare(t, state), { page } = app;
  await page.goto('http://starpage.test/courses'); await page.getByRole('heading', { name: '观察班级 1', exact: true }).waitFor();
  await checkCopy(app); await app.capture('org-curriculum-desktop'); await app.widths('/courses classes');
  await page.getByRole('button', { name: '下一页', exact: true }).click(); await page.getByRole('heading', { name: '观察班级 12', exact: true }).waitFor();
  await page.getByRole('searchbox').fill('不存在'); await page.getByRole('heading', { name: '没有符合条件的记录', exact: true }).waitFor(); await page.getByRole('button', { name: '清除筛选', exact: true }).click();
  await clickTab(page, '课程'); await page.getByRole('heading', { name: '校本观察课程 1', exact: true }).waitFor(); assert.equal(await page.getByRole('button', { name: '编辑课程', exact: true }).count(), 1); await app.widths('/courses courses');
  await clickTab(page, '教学模板'); await page.getByText('教学模板暂时不可读', { exact: false }).waitFor(); state.failTemplates = false;
  await page.getByRole('button', { name: '重新读取教学模板', exact: true }).click(); await page.getByRole('heading', { name: '自然观察学习单', exact: true }).waitFor(); await app.widths('/courses templates');
  await clickTab(page, '作业'); await page.getByText('校园观察作业', { exact: true }).waitFor(); await app.widths('/courses assignments'); await app.capture('org-curriculum-assignments-mobile');
  state.role = 'teacher'; state.permissions = ['classes.read', 'courses.read', 'works.read', 'assignments.write', 'submissions.review']; await page.goto('http://starpage.test/courses?tab=courses'); await page.getByRole('heading', { name: '校本观察课程 1', exact: true }).waitFor();
  assert.equal(await page.getByRole('button', { name: '编辑课程', exact: true }).count(), 0); assert.equal(await page.getByRole('button', { name: '新建校本课程', exact: true }).count(), 0); app.finish();
});

test('机构课程构建：完整课时编辑、原版本确认、未知创建不重发与模板复用', { timeout: 45000 }, async t => {
  const state = scenario(), app = await prepare(t, state), { page } = app;
  page.on('dialog', dialog => dialog.accept());
  await page.goto('http://starpage.test/courses?tab=courses'); await page.getByRole('button', { name: '编辑课程', exact: true }).click();
  const editor = page.getByRole('dialog', { name: '编辑校本课程', exact: true }); await editor.waitFor(); await app.widths('/courses course editor', editor);
  assert.equal(await editor.getByLabel('教学正文', { exact: true }).inputValue(), '教学正文原内容');
  await editor.getByLabel('教学正文', { exact: true }).fill('更新后的教学正文'); await editor.getByLabel('视频地址', { exact: true }).fill('/updated-lesson.mp4'); await editor.getByRole('button', { name: '保存并确认', exact: true }).click();
  const confirm = page.getByRole('dialog', { name: '确认保存课程', exact: true }); await confirm.waitFor(); await app.widths('/courses save confirmation', confirm); await confirm.getByRole('button', { name: '确认提交', exact: true }).click(); await editor.waitFor({ state: 'hidden' });
  const input = state.writes[0].input; assert.equal(input.expectedUpdatedAt, '2026-01-01T00:00:00.123456789Z'); assert.equal(input.lessons[0].id, 'lesson-1'); assert.equal(input.lessons[0].content, '更新后的教学正文'); assert.equal(input.lessons[0].videoUrl, '/updated-lesson.mp4');
  await page.getByRole('button', { name: '新建校本课程', exact: true }).click(); const create = page.getByRole('dialog', { name: '新建校本课程', exact: true });
  await create.getByLabel('课程标题', { exact: true }).fill('待核对的草稿课程'); state.unknown = true; await create.getByRole('button', { name: '保存并确认', exact: true }).click(); await confirm.getByRole('button', { name: '确认提交', exact: true }).click();
  const recovery = page.getByRole('dialog', { name: '核对原操作结果', exact: true }); await recovery.waitFor(); await recovery.getByText(/原操作回执当前返回 404/).waitFor();
  assert.equal(await recovery.getByRole('button', { name: '确认查询到的结果', exact: true }).isDisabled(), true); const count = state.writes.length;
  await recovery.getByRole('button', { name: '人工结束未知状态', exact: true }).click();
  const manualExit = page.getByRole('dialog', { name: '人工结束未知状态？', exact: true }); await manualExit.waitFor();
  await manualExit.getByText('404 不能证明操作没有写入。', { exact: true }).waitFor(); await app.widths('/courses unknown exit', manualExit);
  await manualExit.getByRole('button', { name: '继续核对', exact: true }).click(); await manualExit.waitFor({ state: 'hidden' }); await recovery.waitFor();
  await recovery.getByRole('button', { name: '重新查询', exact: true }).click(); assert.equal(state.writes.length, count);
  const requestKey = state.writes.at(-1).input.requestKey, recoveredCourse = course(3, { title: '待核对的草稿课程', status: 'draft', lessons: [] });
  state.courses.push(recoveredCourse);
  state.receipt = { requestKey, kind: 'course.create', course: recoveredCourse };
  await recovery.getByRole('button', { name: '重新查询', exact: true }).click(); await recovery.getByRole('button', { name: '确认查询到的结果', exact: true }).click(); await recovery.waitFor({ state: 'hidden' }); assert.equal(state.writes.length, count);
  assert.equal(state.operationReads, 0, '课程恢复必须使用强类型命令回执入口');
  assert.ok(state.commandReads >= 3, '课程恢复应只通过原请求命令端点查询');
  state.receipt = null;
  await page.getByRole('button', { name: '新建校本课程', exact: true }).click(); const manualCreate = page.getByRole('dialog', { name: '新建校本课程', exact: true });
  await manualCreate.getByLabel('课程标题', { exact: true }).fill('人工结束本地未知状态'); await manualCreate.getByRole('button', { name: '保存并确认', exact: true }).click(); await confirm.getByRole('button', { name: '确认提交', exact: true }).click();
  await recovery.waitFor(); await recovery.getByRole('button', { name: '人工结束未知状态', exact: true }).click(); await manualExit.waitFor();
  const writesBeforeManualExit = state.writes.length; await manualExit.getByRole('button', { name: '我已核对，结束本地未知状态', exact: true }).click();
  await manualExit.waitFor({ state: 'hidden' }); await recovery.waitFor({ state: 'hidden' }); assert.equal(state.writes.length, writesBeforeManualExit);
  assert.equal(await manualCreate.getByRole('button', { name: '保存并确认', exact: true }).isEnabled(), true);
  assert.equal(await page.evaluate(() => sessionStorage.getItem('starpage.org.curriculum.recovery:org-test:principal-test')), null);
  await manualCreate.getByRole('button', { name: '关闭对话框', exact: true }).click(); await manualCreate.waitFor({ state: 'hidden' });
  await page.getByRole('button', { name: '新建校本课程', exact: true }).click(); const isolatedCreate = page.getByRole('dialog', { name: '新建校本课程', exact: true });
  await isolatedCreate.getByLabel('课程标题', { exact: true }).fill('账号切换隔离的未知课程'); await isolatedCreate.getByRole('button', { name: '保存并确认', exact: true }).click(); await confirm.getByRole('button', { name: '确认提交', exact: true }).click(); await recovery.waitFor();
  state.actorId = 'other-actor'; await page.goto('http://starpage.test/courses?tab=courses'); await page.getByRole('heading', { name: '校本观察课程 1', exact: true }).waitFor();
  assert.equal(await page.getByText('有一项操作等待核对', { exact: true }).count(), 0); assert.equal(await page.getByRole('button', { name: '人工结束未知状态', exact: true }).count(), 0);
  state.actorId = 'principal-test'; await page.goto('http://starpage.test/courses?tab=courses'); await recovery.waitFor(); await recovery.getByRole('button', { name: '人工结束未知状态', exact: true }).waitFor();
  await recovery.getByRole('button', { name: '人工结束未知状态', exact: true }).click(); await manualExit.waitFor(); await manualExit.getByRole('button', { name: '我已核对，结束本地未知状态', exact: true }).click(); await recovery.waitFor({ state: 'hidden' });
  state.unknown = false; await clickTab(page, '教学模板'); await page.getByRole('button', { name: '使用并复制', exact: true }).click(); const use = page.getByRole('dialog', { name: '确认使用并复制模板', exact: true }); await use.getByRole('button', { name: '确认提交', exact: true }).click(); await use.waitFor({ state: 'hidden' });
  assert.equal(state.templates[0].usageCount, 1); assert.match(state.writes.at(-1).input.requestKey, /^[A-Za-z0-9_-]{8,100}$/); app.finish();
});

test('机构课程构建：明确冲突后目标删除仍可放弃修改并继续操作', { timeout: 45000 }, async t => {
  const state = scenario(), app = await prepare(t, state), { page } = app;
  page.on('dialog', dialog => dialog.accept());
  await page.goto('http://starpage.test/courses?tab=courses'); await page.getByRole('button', { name: '编辑课程', exact: true }).click();
  const editor = page.getByRole('dialog', { name: '编辑校本课程', exact: true }); await editor.waitFor();
  await editor.getByLabel('教学正文', { exact: true }).fill('目标删除后的冲突输入'); await editor.getByRole('button', { name: '保存并确认', exact: true }).click();
  const confirm = page.getByRole('dialog', { name: '确认保存课程', exact: true }); state.conflict = true; await confirm.getByRole('button', { name: '确认提交', exact: true }).click();
  const recovery = page.getByRole('dialog', { name: '核对最新记录', exact: true }); await recovery.waitFor(); await recovery.getByText('最新记录已不可读，请重新读取当前目录后再操作。', { exact: true }).waitFor();
  await recovery.getByRole('button', { name: '放弃本次修改', exact: true }).click(); await recovery.waitFor({ state: 'hidden' }); await editor.waitFor({ state: 'hidden' });
  await page.getByRole('button', { name: '新建校本课程', exact: true }).click(); await page.getByRole('dialog', { name: '新建校本课程', exact: true }).waitFor(); app.finish();
});

test('机构课程构建：零分点评、原时间精度与真实学生作品预览', { timeout: 45000 }, async t => {
  const state = scenario(), app = await prepare(t, state), { page } = app;
  await page.goto('http://starpage.test/courses?tab=assignments'); await page.getByRole('button', { name: /提交|点评/ }).last().click();
  const roster = page.getByRole('dialog', { name: '校园观察作业', exact: true }); await roster.getByRole('heading', { name: '测试学生 的提交', exact: true }).waitFor(); await app.widths('/courses submissions', roster);
  await roster.getByRole('button', { name: '预览学生提交的作品', exact: true }).click(); const previewDialog = page.getByRole('dialog', { name: '学生作品只读预览', exact: true }); await previewDialog.getByLabel('星页第 1 页画布').getByText('小树的春天', { exact: true }).waitFor(); await app.widths('/courses submitted work', previewDialog);
  await previewDialog.getByRole('button', { name: '关闭对话框', exact: true }).click();
  await roster.getByLabel('评分（0–100）', { exact: true }).fill('0'); await roster.getByLabel('教师点评', { exact: true }).fill('请继续观察校园变化'); await roster.getByRole('button', { name: '保存点评', exact: true }).click();
  const confirm = page.getByRole('dialog', { name: '确认保存点评', exact: true }); await confirm.getByRole('button', { name: '确认提交', exact: true }).click(); await confirm.waitFor({ state: 'hidden' });
  const input = state.writes.at(-1).input; assert.equal(input.score, 0); assert.equal(input.expectedSubmittedAt, '2026-01-01T00:00:00.123456789Z'); assert.equal(input.expectedReviewedAt, '');
  await roster.getByText('已点评 · 0 分', { exact: true }).waitFor(); await app.capture('org-curriculum-review-mobile'); app.finish();
});
