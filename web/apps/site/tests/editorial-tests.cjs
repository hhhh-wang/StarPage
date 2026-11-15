module.exports = ({ test, assert, vue, deferred, settle, ApiError, mountFile }) => {
  const event = (id = 'event-test') => ({ id, title: '测试活动', status: 'published', startAt: '2020-01-01T00:00:00Z', endAt: '2099-01-01T00:00:00Z', capacity: 1, signupCount: 1, allowSubmissions: true });
  const route = () => vue.reactive({ params: { id: 'event-test' }, query: {}, fullPath: '/activities/event-test' });
  const submitted = (overrides = {}) => ({ id: 'submission-test', workId: 'work-test', title: '原作品', note: '原说明', status: 'approved', judgeCount: 1, averageScore: 0, updatedAt: '2026-01-01T00:00:00.123456789Z', ...overrides });
  const apiFixture = (overrides = {}) => ({ get: async (url, query) => {
    if (url === '/api/v1/me/activity-signups') return [];
    if (url.endsWith('/competition')) return { activity: event(), leaderboard: [] };
    if (url === '/api/v1/works') return { items: [{ id: 'work-' + query.page, title: '作品' + query.page, type: 'book' }], total: 25 };
    if (url.endsWith('/config')) return { site: { shareEnabled: true, shareChannels: ['native','link'] } };
    return event(url.split('/').at(-1));
  }, ...overrides });
  const fill = state => Object.assign(state.form, { name: '测试报名人', phone: '1' + '0'.repeat(10) });

  test('博客：URL 分类搜索分页同步，返回时恢复搜索内容', async t => {
    const requests = [];
    const blogRoute = vue.reactive({ query: { type: 'tutorial', page: '5', q: '角色' }, params: {}, fullPath: '/blog' });
    const page = await mountFile('pages/blog/index.vue', { get: async (_url, query) => { requests.push(query); return { items: [], page: query.page, pageSize: 9, total: 100 }; } }, { route: blogRoute }); t.after(page.unmount);
    assert.equal(requests[0].type, 'tutorial'); assert.equal(page.state.search.value, '角色'); page.state.search.value = '画面'; await page.state.searchArticles(); await settle(); assert.equal(requests.at(-1).page, 1); assert.equal(blogRoute.query.q, '画面'); blogRoute.query = { type: 'changelog', q: '更新', page: '2' }; await settle(); assert.equal(page.state.search.value, '更新'); assert.equal(requests.at(-1).type, 'changelog');
  });

  test('文章：正文目录来自实际标题，不添加固定结论', async t => {
    const headings = [{ tagName: 'H2', textContent: '创作方法' }, { tagName: 'H3', textContent: '第一步' }];
    const page = await mountFile('pages/blog/[slug].vue', { get: async () => ({ id: 'article', title: '文章', authorName: '真实署名', content: '<h2>创作方法</h2>', tags: [] }) }, { route: vue.reactive({ params: { slug: 'article' }, query: {} }) }); t.after(page.unmount);
    page.state.body.value = { querySelectorAll: () => headings }; await page.state.buildOutline(); assert.equal(page.state.outline.value.length, 2); assert.equal(page.state.outline.value[1].text, '第一步'); assert.equal(headings[0].id, 'article-section-1'); assert.equal(page.state.article.value.authorName, '真实署名');
  });

  test('活动列表：结束状态和筛选来自日期，错误保留为失败', async t => {
    let failed = true;
    const page = await mountFile('pages/activities/index.vue', { get: async () => { if (failed) throw new Error('读取失败'); return [event(), { ...event('past'), endAt: '2021-01-01T00:00:00Z' }]; } }); t.after(page.unmount);
    assert.equal(page.state.error.value.message, '读取失败'); failed = false; await page.state.refresh(); await page.state.change({ phase: 'ended' }); await settle(); assert.equal(page.state.filtered.value.length, 1); assert.equal(page.state.filtered.value[0].id, 'past');
  });

  test('报名：个人记录失败不当作未报名，成功重试后保留表单', async t => {
    let failed = true, writes = 0; const defaults = apiFixture();
    const page = await mountFile('pages/activities/[id].vue', apiFixture({ get: async (url, query) => { if (url === '/api/v1/me/activity-signups' && failed) throw new Error('记录读取失败'); return defaults.get(url, query); }, post: async () => { writes++; return {}; } }), { route: route() }); t.after(page.unmount); await settle();
    const state = page.state.participation; await state.openSignup(); fill(state); await state.submitSignup(); assert.equal(writes, 0); assert.equal(state.signupLoaded, false); failed = false; await state.loadSignup(); state.form.note = '我的说明'; state.signupOpen = false; await state.openSignup(); assert.equal(state.form.note, '我的说明');
  });

  test('报名：重复提交拦截，未确认后查询原报名而不重建', async t => {
    let writes = 0, saved = false; const pending = deferred(), defaults = apiFixture();
    const page = await mountFile('pages/activities/[id].vue', apiFixture({ get: async (url, query) => url === '/api/v1/me/activity-signups' && saved ? [{ id: 'signup', activityId: 'event-test', status: 'waitlisted', name: '测试报名人' }] : defaults.get(url, query), post: () => { writes++; return pending.promise; } }), { route: route() }); t.after(page.unmount); await settle();
    const state = page.state.participation; await state.openSignup(); fill(state); const submit = state.submitSignup(); await state.submitSignup(); assert.equal(writes, 1); saved = true; pending.reject(new ApiError('未确认', 503, 1504)); await submit; assert.equal(state.signupNeedsCheck, true); assert.equal(state.form.name, '测试报名人'); await state.loadSignup(); assert.equal(state.signup.status, 'waitlisted'); await state.submitSignup(); assert.equal(writes, 1);
  });

  test('投稿：作品搜索分页不丢选择，状态刷新不覆盖创作说明', async t => {
    const defaults = apiFixture(), requests = [];
    const page = await mountFile('pages/activities/[id].vue', apiFixture({ get: async (url, query) => { if (url === '/api/v1/works') requests.push(query); return defaults.get(url, query); } }), { route: route() }); t.after(page.unmount); await settle();
    const state = page.state.participation; await state.openSubmission(); assert.equal(state.selectedWorkID, ''); state.chooseWork(state.works[0]); state.submissionNote = '未提交说明'; state.changeWorkPage(2); await settle(); assert.equal(requests.at(-1).page, 2); assert.equal(state.selectedWorkID, 'work-1'); await state.loadCompetition(); assert.equal(state.submissionNote, '未提交说明'); state.workQuery = '远方'; state.searchWorks(); await settle(); assert.equal(requests.at(-1).q, '远方'); assert.equal(requests.at(-1).page, 1);
  });

  test('投稿：更新需确认并传原时间，未知提交核对前禁止重提', async t => {
    let writes = 0, failRead = false, body; const defaults = apiFixture();
    const page = await mountFile('pages/activities/[id].vue', apiFixture({ get: async (url, query) => { if (url.endsWith('/competition')) { if (failRead) throw new Error('查询失败'); return { activity: event(), submission: submitted(), leaderboard: [] }; } return defaults.get(url, query); }, post: async (_url, input) => { writes++; body = input; throw new ApiError('未确认', 503, 1504); } }), { route: route() }); t.after(page.unmount); await settle();
    const state = page.state.participation; await state.openSubmission(); state.submissionNote = '修改说明'; await state.submitWork(); assert.equal(writes, 0); state.confirmReplace = true; await state.submitWork(); assert.equal(body.expectedUpdatedAt, submitted().updatedAt); await state.submitWork(); assert.equal(writes, 1); failRead = true; await state.loadCompetition(); state.resolveSubmission(false); assert.equal(state.submissionNeedsCheck, true); failRead = false; await state.loadCompetition(); assert.equal(state.submissionNote, '修改说明'); assert.equal(state.submissionNeedsCheck, true); state.resolveSubmission(false); assert.equal(state.submissionNeedsCheck, false);
  });

  test('活动：账号切换忽略旧报名响应，结束后阻止新提交', async t => {
    const pending = deferred(); let writes = 0;
    const page = await mountFile('pages/activities/[id].vue', apiFixture({ post: () => { writes++; return pending.promise; } }), { route: route() }); t.after(page.unmount); await settle();
    const state = page.state.participation; await state.openSignup(); fill(state); const submit = state.submitSignup(); page.auth.user.value = { id: 'other-user' }; await settle(); pending.resolve({ id: 'old-signup', activityId: 'event-test' }); await submit; assert.equal(state.signup, null); page.state.now.value = Date.parse('2100-01-01'); await state.openSignup(); fill(state); await state.submitSignup(); assert.equal(writes, 1); assert.equal(state.canSubmit, false);
  });

  test('活动：排行榜接口失败不阻断公开详情及个人报名', async t => {
    const defaults = apiFixture();
    const page = await mountFile('pages/activities/[id].vue', apiFixture({ get: async (url, query) => { if (url.endsWith('/competition')) throw new Error('排行榜不可用'); return defaults.get(url, query); } }), { route: route() }); t.after(page.unmount); await settle();
    assert.equal(page.state.activity.value.title, '测试活动'); assert.equal(page.state.participation.signupLoaded, true); assert.equal(page.state.participation.competitionError, '排行榜不可用');
  });

  test('内容分享：取消不复制，读取配置失败不继续分享', async t => {
    const props = vue.reactive({ open: false, title: '文章', path: '/blog/article' }); let copies = 0, failed = false;
    const page = await mountFile('components/ContentShare.vue', { get: async () => { if (failed) throw new Error('失败'); return { site: { shareEnabled: true, shareChannels: ['native','link'] } }; } }, { props, navigator: { share: async () => { const failure = new Error('cancel'); failure.name = 'AbortError'; throw failure; }, clipboard: { writeText: async () => { copies++; } } } }); t.after(page.unmount);
    props.open = true; await settle(); await page.state.share(true); assert.equal(copies, 0); assert.equal(page.state.message.value, ''); failed = true; await page.state.load(); await page.state.share(false); assert.equal(copies, 0); assert.equal(page.state.allowed.value, false);
  });
};
