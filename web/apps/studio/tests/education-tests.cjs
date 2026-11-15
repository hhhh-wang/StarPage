module.exports = ({ test, assert, mountPage, settle, deferred, TestApiError }) => {
  const student = { user: { id: 'student-test', nickname: '测试学生', role: 'student', organizationId: 'org-test' } };
  const assignment = (extra = {}) => ({ assignment: { id: 'assignment-test', title: '课堂创作', description: '完成一个故事', classId: 'class-test', status: 'active', dueAt: '2099-01-01T00:00:00Z' }, className: '测试班级', ...extra });
  const progress = (id = 'course-test', completed = 0) => ({ courseId: id, completedLessonIds: completed ? ['lesson-test'] : [], completedLessons: completed, totalLessons: 2, progressPercent: completed * 50 });
  const course = (id = 'course-test', completed = 0) => ({ course: { id, title: '故事创作课', lessonCount: 2, lessons: [{ id: 'lesson-test', title: '第一课', content: '学习内容', sort: 1 }, { id: 'lesson-two', title: '第二课', content: '下一课', sort: 2 }] }, progress: progress(id, completed), assigned: true, classNames: ['测试班级'] });
  const work = (id = 'work-test', type = 'book') => ({ id, type, title: '课堂作品', pageCount: 4, updatedAt: '2026-01-01T00:00:00Z' });
  const apiFixture = (overrides = {}) => ({ get: async (url, query) => {
    if (url === '/api/v1/me/assignments') return [assignment()];
    if (url === '/api/v1/me/courses') return [course()];
    if (url.startsWith('/api/v1/me/courses/')) return course(url.split('/').at(-1));
    if (url === '/api/v1/works') return { items: [work()], total: query?.status === 'published' ? 15 : 45 };
    return { work: work() };
  }, ...overrides });

  test('学习：非学生不请求学生资料，已发布数使用服务端总数', async (t) => {
    let calls = 0;
    const teacher = mountPage('LearningView.vue', { get: async () => { calls++; return []; } }, { session: { user: { role: 'teacher', organizationId: 'org-test' } } }); t.after(teacher.unmount);
    await settle(); assert.equal(calls, 0);
    const page = mountPage('LearningView.vue', apiFixture(), { session: student }); t.after(page.unmount);
    await settle(); assert.equal(page.state.publishedTotal.value, 15); assert.equal(page.state.workTotal.value, 45); assert.equal(page.state.works.value.length, 1);
  });

  test('学习：作业失败保留独立课程，课程统计覆盖全部可学习内容', async (t) => {
    const defaults = apiFixture();
    const page = mountPage('LearningView.vue', apiFixture({ get: async (url, query) => {
      if (url.endsWith('/assignments')) throw new Error('作业读取失败');
      if (url.endsWith('/courses')) return Array.from({ length: 9 }, (_, index) => course('course-' + index, 1));
      return defaults.get(url, query);
    } }), { session: student }); t.after(page.unmount);
    await settle(); assert.equal(page.state.state.assignments.error, '作业读取失败'); assert.equal(page.state.completedLessons.value, 9); assert.equal(page.state.totalLessons.value, 18); assert.equal(page.state.visibleCourses.value.length, 6);
    page.state.coursePage.value = 2; assert.equal(page.state.visibleCourses.value.length, 3);
  });

  test('学习：迟到的目录刷新不能撤销新课时进度', async (t) => {
    const old = deferred(); let reads = 0; const defaults = apiFixture();
    const page = mountPage('LearningView.vue', apiFixture({ get: async (url, query) => { if (url.endsWith('/courses') && ++reads > 1) return old.promise; return defaults.get(url, query); } }), { session: student }); t.after(page.unmount);
    await settle(); const refresh = page.state.loadResource('courses'); page.state.updateProgress(progress('course-test', 1)); old.resolve([course()]); await refresh;
    assert.equal(page.state.completedLessons.value, 1);
  });

  test('作业：作品读取失败不影响作业列表，文字说明仍可提交', async (t) => {
    const defaults = apiFixture(); let body;
    const page = mountPage('AssignmentsView.vue', apiFixture({ get: async (url, query) => { if (url === '/api/v1/works') throw new Error('作品读取失败'); return defaults.get(url, query); }, post: async (_url, input) => { body = input; return { id: 'submission-test', content: input.content, status: 'submitted', submittedAt: '2026-01-01T00:00:00Z' }; } }), { session: student }); t.after(page.unmount);
    await settle(); assert.equal(page.state.items.value.length, 1); assert.equal(page.state.loadError.value, ''); page.state.openSubmit(page.state.items.value[0]); await settle(); assert.equal(page.state.workError.value, '作品读取失败');
    page.state.form.content = '只提交文字说明'; await page.state.submit(); assert.equal(body.content, '只提交文字说明'); assert.equal(body.expectedSubmittedAt, ''); assert.equal(page.state.modalOpen.value, false);
  });

  test('作业：关闭弹窗保留草稿，提交中不允许切换目标和重复提交', async (t) => {
    const pending = deferred(); let calls = 0;
    const page = mountPage('AssignmentsView.vue', apiFixture({ post: () => { calls++; return pending.promise; } }), { session: student }); t.after(page.unmount);
    await settle(); const item = page.state.items.value[0]; page.state.openSubmit(item); page.state.form.content = '尚未提交的创作说明'; page.state.closeSubmit(); page.state.openSubmit(item); assert.equal(page.state.form.content, '尚未提交的创作说明');
    const submit = page.state.submit(); page.state.closeSubmit(); page.state.openSubmit(assignment({ assignment: { ...item.assignment, id: 'other' } })); await page.state.submit(); assert.equal(calls, 1); assert.equal(page.state.selectedID.value, 'assignment-test'); assert.equal(page.state.modalOpen.value, true);
    pending.reject(new TestApiError('说明被拒绝', 400, 1001)); await submit; assert.equal(page.state.form.content, '尚未提交的创作说明'); assert.equal(page.state.needsCheck.value, false);
  });

  test('作业：未确认结果查询失败不能重提，成功查询后仍需显式核对', async (t) => {
    let failRead = false; let calls = 0; const defaults = apiFixture();
    const page = mountPage('AssignmentsView.vue', apiFixture({ get: async (url, query) => { if (url.endsWith('/assignments') && failRead) throw new Error('查询失败'); return defaults.get(url, query); }, post: async () => { calls++; throw new TestApiError('未确认', 503, 1504); } }), { session: student }); t.after(page.unmount);
    await settle(); page.state.openSubmit(page.state.items.value[0]); page.state.form.content = '等待确认的提交'; await page.state.submit(); await page.state.submit(); assert.equal(calls, 1);
    failRead = true; await page.state.inspectSubmission(); page.state.resolveSubmission(false); assert.equal(page.state.needsCheck.value, true);
    failRead = false; await page.state.inspectSubmission(); assert.equal(page.state.needsCheck.value, true); assert.equal(page.state.form.content, '等待确认的提交'); page.state.resolveSubmission(false); assert.equal(page.state.needsCheck.value, false);
  });

  test('作业：已点评改内容需明确确认，关闭作业不能提交', async (t) => {
    let calls = 0;
    const reviewed = assignment({ submission: { id: 'submission-test', content: '旧内容', status: 'reviewed', score: 0, feedback: '补充细节', submittedAt: '2026-01-01T00:00:00.123456789Z' } });
    const defaults = apiFixture();
    const page = mountPage('AssignmentsView.vue', apiFixture({ get: async (url, query) => url.endsWith('/assignments') ? [reviewed] : defaults.get(url, query), post: async (_url, body) => { calls++; assert.equal(body.expectedSubmittedAt, reviewed.submission.submittedAt); return { ...reviewed.submission, status: 'submitted' }; } }), { session: student }); t.after(page.unmount);
    await settle(); page.state.openSubmit(page.state.items.value[0]); page.state.form.content = '补充后的说明'; await page.state.submit(); assert.equal(calls, 0); page.state.acknowledgeResubmit.value = true; await page.state.submit(); assert.equal(calls, 1);
    page.state.items.value[0].assignment.status = 'closed'; page.state.openSubmit(page.state.items.value[0]); await page.state.submit(); assert.equal(calls, 1);
  });

  test('作业：作品分页保留已选作品，搜索迟到结果不会覆盖新条件', async (t) => {
    const old = deferred(); let requests = []; const defaults = apiFixture();
    const page = mountPage('AssignmentsView.vue', apiFixture({ get: async (url, query) => { if (url !== '/api/v1/works') return defaults.get(url, query); requests.push(query); if (query.q === '旧搜索') return old.promise; return { items: [work(query.q || 'first')], total: 25 }; } }), { session: student }); t.after(page.unmount);
    await settle(); page.state.openSubmit(page.state.items.value[0]); await settle(); page.state.form.workId = 'first'; page.state.changeWorkPage(2); await settle(); assert.equal(requests.at(-1).page, 2); assert.equal(page.state.form.workId, 'first');
    page.state.workQuery.value = '旧搜索'; page.state.searchWorks(); page.state.workQuery.value = '新搜索'; page.state.searchWorks(); await settle(); old.resolve({ items: [work('old')], total: 1 }); await settle(); assert.equal(page.state.works.value[0].id, '新搜索'); assert.equal(page.state.form.workId, 'first');
  });

  test('作业：直达链接定位指定作业，视频作品进入视频编辑路由', async (t) => {
    let destination;
    const defaults = apiFixture();
    const page = mountPage('AssignmentsView.vue', apiFixture({ get: async (url, query) => url === '/api/v1/works/video-test' ? { work: work('video-test', 'video') } : defaults.get(url, query) }), { session: student, route: { query: { assignment: 'assignment-test' } }, router: { push: async value => { destination = value; }, replace: async () => {} } }); t.after(page.unmount);
    await settle(); assert.equal(page.state.modalOpen.value, true); assert.equal(page.state.selectedID.value, 'assignment-test'); await page.state.openWork('video-test'); assert.equal(destination, '/create/video/video-test');
  });

  test('课时：重复完成被拦截，不确定结果先重新查询进度', async (t) => {
    const pending = deferred(); let calls = 0; let completed = 0;
    const page = mountPage('education/CourseStudyModal.vue', apiFixture({ get: async () => course('course-test', completed), post: () => { calls++; return pending.promise; } }), { props: { courseId: 'course-test' } }); t.after(page.unmount);
    await settle(); assert.equal(page.state.lessonID.value, 'lesson-test'); const save = page.state.toggleComplete(); await page.state.toggleComplete(); assert.equal(calls, 1);
    completed = 1; pending.reject(new TestApiError('未确认', 503, 1504)); await save; await page.state.toggleComplete(); assert.equal(calls, 1); assert.equal(page.state.needsCheck.value, true);
    await page.state.load(); assert.equal(page.state.needsCheck.value, false); assert.equal(page.state.completed.value, true);
  });

  test('课时：切换课程忽略旧读取，权限撤销清除已显示内容', async (t) => {
    const old = deferred(); let denied = false;
    const page = mountPage('education/CourseStudyModal.vue', apiFixture({ get: async (url) => { if (denied) throw new TestApiError('课程不可访问', 404, 1004); if (url.endsWith('/old')) return old.promise; return course('new'); } }), { props: { courseId: 'old' } }); t.after(page.unmount);
    page.setProps({ courseId: 'new' }); await settle(); old.resolve(course('old')); await settle(); assert.equal(page.state.detail.value.course.id, 'new');
    denied = true; await page.state.load(); assert.equal(page.state.detail.value, null); assert.equal(page.state.loadError.value, '课程不可访问');
  });

  test('课时：保存期间路由切换不把旧进度写到新课程', async (t) => {
    const pending = deferred();
    const page = mountPage('education/CourseStudyModal.vue', apiFixture({ get: async url => course(url.split('/').at(-1)), post: () => pending.promise }), { props: { courseId: 'old' } }); t.after(page.unmount);
    await settle(); const save = page.state.toggleComplete(); page.setProps({ courseId: 'new' }); await settle(); pending.resolve(progress('old', 1)); await save; await settle(); assert.equal(page.state.detail.value.course.id, 'new'); assert.equal(page.state.detail.value.progress.completedLessons, 0);
  });
};
