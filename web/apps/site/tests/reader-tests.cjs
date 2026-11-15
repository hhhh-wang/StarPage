module.exports = ({ test, assert, vue, deferred, settle, ApiError, mountReaderComposable, mountFile }) => {
  const page = (id = 'one', extra = {}) => ({ id, ratio: '4:3', objects: [], narration: '这一页的故事', ...extra });
  const document = () => [page('one'), page('two'), page('three')];
  const detail = () => ({ publication: { id: 'publication-test', workId: 'work-test', title: '测试作品', kind: 'book', authorName: '作者', authorId: 'author-test', pages: document(), tags: [], createdAt: '2026-01-01T00:00:00Z', likeCount: 0, favoriteCount: 0, viewCount: 0 }, comments: [], authorWorks: 1, liked: false, favorited: false });
  const readerRoute = () => vue.reactive({ params: { id: 'publication-test' }, query: {}, fullPath: '/read/publication-test' });
  const apiFixture = (overrides = {}) => ({ get: async url => url.endsWith('/config') ? { site: { shareEnabled: true, shareChannels: ['native', 'link'] } } : url.includes('/reading-progress/') ? Promise.reject(new ApiError('暂无', 404, 1004)) : detail(), post: async () => ({}), ...overrides });
  const fakeTimers = () => { let next = 0; const tasks = new Map(); return { tasks, window: { setTimeout: (fn, delay) => { const id = ++next; tasks.set(id, { fn, delay }); return id; }, clearTimeout: id => tasks.delete(id) }, run: async () => { const [id, value] = tasks.entries().next().value; tasks.delete(id); await value.fn(); } }; };

  test('阅读进度：迟到远端读取不能覆盖已经翻到的页面', async t => {
    const remote = deferred(); const timers = fakeTimers();
    const reading = mountReaderComposable('useReadingPosition.ts', 'useReadingPosition', { id: () => 'pub', user: () => 'user', pages: document }, { get: () => remote.promise, put: async () => ({}) }, timers); t.after(reading.unmount);
    await settle(); reading.state.move(2); remote.resolve({ pageId: 'one', pageIndex: 0, updatedAt: '2099-01-01T00:00:00Z' }); await settle(); assert.equal(reading.state.index.value, 2);
  });

  test('阅读进度：串行提交最终页，不让旧保存覆盖新位置', async t => {
    const first = deferred(); const writes = []; const timers = fakeTimers();
    const reading = mountReaderComposable('useReadingPosition.ts', 'useReadingPosition', { id: () => 'pub', user: () => 'user', pages: document }, { get: async () => { throw new ApiError('暂无', 404, 1004); }, put: (_url, body) => { writes.push(body); return writes.length === 1 ? first.promise : Promise.resolve({}); } }, timers); t.after(reading.unmount);
    await settle(); reading.state.move(1); const save = reading.state.flush(); reading.state.move(2); await settle(); assert.equal(writes.length, 1); first.resolve({}); await save; assert.equal(writes.length, 2); assert.equal(writes[1].pageId, 'three');
  });

  test('阅读进度：不确定保存阻止自动重试，查询后显式同步当前页', async t => {
    let writes = 0; let queryFailed = false; const timers = fakeTimers();
    const reading = mountReaderComposable('useReadingPosition.ts', 'useReadingPosition', { id: () => 'pub', user: () => 'user', pages: document }, { get: async () => { if (queryFailed) throw new Error('网络失败'); return { pageId: 'one', pageIndex: 0, updatedAt: '2026-01-01T00:00:00Z' }; }, put: async () => { writes++; throw new ApiError('未确认', 503, 1504); } }, timers); t.after(reading.unmount);
    await settle(); reading.state.move(1); await reading.state.flush(); reading.state.move(2); await reading.state.flush(); assert.equal(writes, 1); await reading.state.retry(); assert.equal(writes, 1);
    queryFailed = true; await reading.state.inspect(); await reading.state.retry(); assert.equal(writes, 1);
    queryFailed = false; await reading.state.inspect(); assert.equal(reading.state.remotePage.value, 1); assert.equal(reading.state.index.value, 2); await reading.state.retry(); assert.equal(writes, 2);
  });

  test('阅读进度：账号隔离本地记录，登录恢复不拉回正在阅读的访客', async t => {
    const user = vue.ref(''); const keys = []; const timers = fakeTimers();
    const reading = mountReaderComposable('useReadingPosition.ts', 'useReadingPosition', { id: () => 'pub', user: () => user.value, pages: document }, { get: async () => ({ pageId: 'one', pageIndex: 0, updatedAt: '2099-01-01T00:00:00Z' }), put: async () => ({}) }, { ...timers, localStorage: { getItem: key => { keys.push(key); return null; }, setItem() {} } }); t.after(reading.unmount);
    await settle(); reading.state.move(2); user.value = 'first'; await settle(); assert.equal(reading.state.index.value, 2); user.value = 'second'; await settle(); assert.equal(reading.state.index.value, 0); assert.ok(keys.includes('starpage:reader:first:pub')); assert.ok(keys.includes('starpage:reader:second:pub'));
  });

  test('阅读进度：读取失败不会自动上传旧本机位置，卸载清理请求', async () => {
    const pending = deferred(); const timers = fakeTimers(); let signal; let writes = 0;
    const reading = mountReaderComposable('useReadingPosition.ts', 'useReadingPosition', { id: () => 'pub', user: () => 'user', pages: document }, { get: (_url, _query, init) => { signal = init.signal; return pending.promise; }, put: async () => { writes++; } }, { ...timers, localStorage: { getItem: () => JSON.stringify({ pageId: 'two', pageIndex: 1, updatedAt: '2026-01-01T00:00:00Z' }), setItem() {} } });
    await settle(); pending.reject(new Error('读取失败')); await settle(); await reading.state.flush(); assert.equal(writes, 0); assert.equal(reading.state.needsCheck.value, true); reading.unmount(); assert.equal(timers.tasks.size, 0);
  });

  test('朗读：优先配音，暂停继续，停止后旧结束事件不会翻页', async t => {
    const timers = fakeTimers(); let instance; let advances = 0; let synth = 0;
    class Audio { constructor(url) { this.url = url; instance = this; } play() { return Promise.resolve(); } pause() { this.paused = true; } removeAttribute() {} load() {} }
    const reading = mountReaderComposable('useReaderAudio.ts', 'useReaderAudio', { page: () => page('one', { audioUrl: '/voice.mp3' }), next: () => { advances++; return true; } }, {}, { window: { ...timers.window, speechSynthesis: { speak: () => { synth++; }, cancel() {} } }, globals: { Audio } }); t.after(reading.unmount);
    reading.state.setContinuous(true); await settle(); assert.equal(instance.url, '/voice.mp3'); assert.equal(synth, 0); await reading.state.toggle(); assert.equal(reading.state.status.value, 'paused'); await reading.state.toggle(); assert.equal(reading.state.status.value, 'playing'); const ended = instance.onended; reading.state.stop(); ended(); await settle(); assert.equal(advances, 0); assert.equal(timers.tasks.size, 0);
  });

  test('朗读：连续播放静默页会停留，最后一页结束停止', async t => {
    const timers = fakeTimers(); const reading = mountReaderComposable('useReaderAudio.ts', 'useReaderAudio', { page: () => page('silent', { narration: '' }), next: () => false }, {}, timers); t.after(reading.unmount);
    reading.state.setContinuous(true); assert.equal(Array.from(timers.tasks.values())[0].delay, 4000); await timers.run(); await timers.run(); assert.equal(reading.state.continuous.value, false); assert.equal(reading.state.status.value, 'idle');
  });

  test('朗读：播放被浏览器拒绝时停止自动翻页并显示错误', async t => {
    class Audio { play() { return Promise.reject(new Error('denied')); } pause() {} removeAttribute() {} load() {} }
    const reading = mountReaderComposable('useReaderAudio.ts', 'useReaderAudio', { page: () => page('one', { audioUrl: '/audio.mp3' }), next: () => true }, {}, { globals: { Audio } }); t.after(reading.unmount); reading.state.setContinuous(true); await settle(); assert.equal(reading.state.continuous.value, false); assert.match(reading.state.error.value, /未能播放/);
  });

  test('阅读页：待审核留言正确反馈，响应不清空后来输入', async t => {
    const pending = deferred(); const page = await mountFile('pages/read/[id].vue', apiFixture({ post: (url, body) => url.endsWith('/comments') ? pending.promise : Promise.resolve({}) }), { route: readerRoute() }); t.after(page.unmount);
    page.state.commentText.value = '第一条留言'; const send = page.state.addComment(); await settle(); page.state.commentText.value = '后面补充的想法'; await page.state.addComment(); pending.resolve({ id: 'comment-test', userId: 'user-test', userName: '读者', status: 'pending', content: '第一条留言' }); await send; assert.equal(page.state.commentText.value, '后面补充的想法'); assert.match(page.state.commentNotice.value, /审核/); assert.equal(page.state.comments.value.length, 1);
  });

  test('阅读页：留言未确认可查询自己的待审核内容并避免重复提交', async t => {
    let posted = false; let writes = 0;
    const defaults = apiFixture(); const page = await mountFile('pages/read/[id].vue', apiFixture({ get: async url => { if (url.includes('/community/publications/') && posted) return { ...detail(), comments: [{ id: 'pending-test', userId: 'user-test', status: 'pending', content: '等待审核的留言' }] }; return defaults.get(url); }, post: async url => { if (url.endsWith('/comments')) { writes++; posted = true; throw new ApiError('未确认', 503, 1504); } return {}; } }), { route: readerRoute() }); t.after(page.unmount);
    page.state.commentText.value = '等待审核的留言'; await page.state.addComment(); await page.state.addComment(); assert.equal(writes, 1); await page.state.loadComments(); assert.equal(page.state.commentNeedsCheck.value, false); assert.equal(page.state.commentText.value, '');
  });

  test('阅读页：分享取消不自动复制，剪贴板失败有可读提示', async t => {
    let copies = 0;
    const page = await mountFile('pages/read/[id].vue', apiFixture(), { route: readerRoute(), navigator: { share: async () => { const error = new Error('cancel'); error.name = 'AbortError'; throw error; }, clipboard: { writeText: async () => { copies++; throw new Error('blocked'); } } } }); t.after(page.unmount);
    await page.state.share(true); assert.equal(copies, 0); assert.equal(page.state.shareError.value, ''); await page.state.share(false); assert.equal(copies, 1); assert.match(page.state.shareError.value, /手动复制/);
  });

  test('阅读页：键盘输入和弹窗中方向键不翻页，正文快捷键有效', async t => {
    const page = await mountFile('pages/read/[id].vue', apiFixture(), { route: readerRoute() }); t.after(page.unmount);
    page.state.onKeydown({ key: 'ArrowRight', target: { closest: () => ({}) } }); assert.equal(page.state.position.index, 0);
    page.state.onKeydown({ key: 'ArrowRight', target: { closest: () => null }, preventDefault() {} }); assert.equal(page.state.position.index, 1);
    page.state.commentsOpen.value = true; page.state.onKeydown({ key: 'ArrowRight', target: { closest: () => null }, preventDefault() {} }); assert.equal(page.state.position.index, 1);
  });

  test('阅读页：举报未知结果先查本人记录，证据上传拒绝超量和不支持格式', async t => {
    let writes = 0, uploads = 0, created = false;
    const defaults = apiFixture();
    const page = await mountFile('pages/read/[id].vue', apiFixture({ get: async (url) => url === '/api/v1/community/reports' ? created ? [{ id: 'report-test', reason: '内容不适合儿童', detail: '举报说明', evidence: [], status: 'pending' }] : [] : defaults.get(url), post: async url => { if (url === '/api/v1/community/reports') { writes++; created = true; throw new ApiError('未确认', 503, 1504); } return {}; }, upload: async () => { uploads++; return {}; } }), { route: readerRoute() }); t.after(page.unmount);
    await page.state.uploadEvidence({ target: { files: [{ type: 'image/gif', size: 10 }], value: '' } }); assert.equal(uploads, 0); assert.match(page.state.reportError.value, /PNG/);
    await page.state.uploadEvidence({ target: { files: Array.from({ length: 4 }, () => ({ type: 'image/png', size: 10 })), value: '' } }); assert.equal(uploads, 0); assert.match(page.state.reportError.value, /3/);
    page.state.reportDetail.value = '举报说明'; await page.state.submitReport(); await page.state.submitReport(); assert.equal(writes, 1); await page.state.loadReports(); assert.equal(page.state.reportNeedsCheck.value, false); assert.match(page.state.reportNotice.value, /已找到/);
  });

  test('合集：筛选保留原编号，分页和返回链接包含所属系列', async t => {
    const items = Array.from({ length: 15 }, (_, i) => ({ id: 'pub-' + i, type: 'book', title: '故事' + i, authorName: '作者', summary: '', viewCount: i, tags: [] }));
    const page = await mountFile('components/CollectionContent.vue', {}, { props: { title: '系列', description: '', items, kind: 'series', returnTo: '/series/series-test' } }); t.after(page.unmount); assert.equal(page.state.visible.value.length, 12); page.state.page.value = 2; assert.equal(page.state.visible.value[0].index, 12); page.state.search.value = '故事14'; await settle(); assert.equal(page.state.visible.value[0].index, 14); assert.equal(page.state.readPath(items[14]).query.from, '/series/series-test');
  });

  test('画布：横屏、竖页与方形使用和编辑器相同的设计宽度', async t => {
    for (const [ratio, width] of [['16:9', 1280], ['3:4', 900], ['1:1', 1000]]) {
      const component = await mountFile('components/BookCanvas.vue', {}, { props: { page: page('one', { ratio }) } }); t.after(component.unmount); component.state.width.value = width; assert.equal(component.state.scale.value, 1);
      const style = component.state.textStyle({ props: { fontWeight: 600, letterSpacing: 2, vertical: true, fontFamily: 'chosen-font' } }); assert.equal(style.fontFamily, 'chosen-font'); assert.equal(style.fontWeight, '600'); assert.equal(style.letterSpacing, '2px'); assert.equal(style.writingMode, 'vertical-rl');
    }
  });
};
