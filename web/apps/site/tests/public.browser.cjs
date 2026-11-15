const test = require('node:test');
const assert = require('node:assert/strict');
const { randomUUID } = require('node:crypto');
const { openSite } = require('./browser-helper.cjs');

const time = '2026-11-01T08:00:00Z';
const picture = 'data:image/svg+xml,' + encodeURIComponent('<svg xmlns="http://www.w3.org/2000/svg" width="800" height="600"><rect width="800" height="600" fill="#f0e8d9"/><circle cx="540" cy="160" r="70" fill="#eac789"/><path d="M0 480 220 250 400 440 610 310 800 470V600H0Z" fill="#bdcdb8"/></svg>');
const card = { id: 'fixture-publication', workId: 'fixture-work', type: 'book', title: '云上的小屋', summary: '隔离浏览器测试的虚构故事，所有数据仅驻留测试进程。', authorId: 'fixture-author', authorName: '虚构创作者', coverUrl: picture, ratio: '4:3', tags: ['成长', '亲子'], seriesId: 'fixture-series', style: '水彩', pageCount: 3, likeCount: 12, favoriteCount: 8, viewCount: 203, aigcLabel: 'AI 辅助创作', publishedAt: time, liked: false, favorited: false };
const pages = Array.from({ length: 3 }, (_, index) => ({ id: `fixture-page-${index + 1}`, index, kind: 'content', ratio: '4:3', background: picture, backgroundColor: '#f6efe2', narration: `第 ${index + 1} 页的旁白：小云打开窗户，看见一个新的故事。`, objects: [
  { id: `fixture-text-${index + 1}`, type: 'text', x: 80, y: 400, width: 600, height: 110, rotation: 0, zIndex: 0, visible: true, locked: false, name: '故事文字', props: { text: `云上的小屋 · 第 ${index + 1} 页`, fontFamily: 'Microsoft YaHei', fontSize: 36, color: '#24302b' } },
  { id: `fixture-author-font-${index + 1}`, type: 'text', x: 80, y: 540, width: 600, height: 50, rotation: 0, zIndex: 1, visible: true, locked: false, name: '作者设置字体', props: { text: 'Author font 0123456789', fontFamily: 'Georgia', fontSize: 22, color: '#24302b' } },
] }));
const article = { id: 'fixture-article', slug: 'fixture-article', type: 'tutorial', title: '从观察开始写故事', summary: '用几个具体问题安排故事、角色和画面。', content: '<h2>从观察写起</h2><p>观察身边的声音与颜色，为故事找一个起点。</p><h3>安排三页故事</h3><p>第 1 页介绍主角，第 2 页遇见问题，第 3 页带着发现继续前进。</p>', coverUrl: picture, tags: ['创作', '教程'], publishedAt: time, authorName: '虚构编辑' };
const activity = { id: 'fixture-activity', title: '星页故事创作会', coverUrl: picture, level: '公开活动', kind: '创作征集', summary: '隔离验收用虚构活动，练习表达自己的观察。', content: '用三页故事讲述一次发现，提交前核对作品与创作说明。', location: '虚构在线课堂', startAt: '2020-01-01T00:00:00Z', endAt: '2099-12-31T23:59:59Z', signupCount: 12, capacity: 60, status: 'published', featured: true, allowSubmissions: true, judgingCriteria: '观察、表达和故事完整性，每项计入综合评分。' };
const course = { id: 'fixture-course', title: '故事与画面表达', summary: '从观察、角色到画面，用三节公开课程认识创作。', coverUrl: picture, grade: '小学', category: '创作入门', level: '基础', lessonCount: 3, durationMinutes: 45, teacherName: '虚构讲师', teacherTitle: '创作教师', studentCount: 120, rating: 4.8, featured: true, lessons: Array.from({ length: 3 }, (_, index) => ({ id: `fixture-lesson-${index + 1}`, title: ['发现故事', '认识角色', '编排画面'][index], summary: '用观察和练习组织自己的表达。', durationMinutes: 15, content: '阅读示例，写下一次观察，再组织画面与文字。', sort: index })) };
const plans = [
  { id: 'fixture-basic', name: '畅享创作', tagline: '按照自己的节奏完成故事。', priceCents: 3900, originalPriceCents: 4900, period: '月', level: 1, benefits: ['每月 1200 创作积分', '支持 30 页作品', '画布与音频编辑'], highlight: false, enabled: true },
  { id: 'fixture-plus', name: '全能创作', tagline: '组织更多作品、画面与声音。', priceCents: 9900, originalPriceCents: 12900, period: '月', level: 2, benefits: ['每月 3600 创作积分', '支持 60 页作品', '创作、阅读与导出'], highlight: true, enabled: true, badge: '进阶选择' },
];
const fakeUser = { id: 'fixture-user', phone: '10000000000', nickname: '虚构验收用户', role: 'user', kidMode: false, preferredContentLanguage: 'zh-CN' };

function fixtureAPI(overrides = {}) {
  const state = { liked: false, favorited: false, signups: [], submission: null, orders: [], completedLessonIds: [], reading: null, comments: [{ id: 'fixture-comment', userName: '虚构读者', content: '喜欢这个故事里温暖的颜色。', createdAt: time }], reports: [], notificationsRead: false };
  const completeProgress = () => ({ courseId: course.id, completedLessonIds: state.completedLessonIds, totalLessons: 3, completedLessons: state.completedLessonIds.length, progressPercent: Math.round(state.completedLessonIds.length / 3 * 100), updatedAt: time });
  const handle = async (request, url, source) => {
    const pathname = url.pathname, method = request.method(), key = `${method} ${pathname}`;
    if (overrides[key]) return overrides[key](request, url, source, state);
    if (pathname === '/api/public/v1/cms/notices') return { data: [{ id: 'fixture-notice', title: '创作与阅读', body: '隔离验收用公告，阅读公开故事，发现新的想法。', level: 'info', link: '/blog', createdAt: time }] };
    if (pathname === '/api/v1/public/config') return { data: { site: { shareEnabled: true, shareChannels: ['copy'], shareMessageTemplate: '{title}', paymentMethods: ['wechat'], paymentNotice: '核对原订单后继续付款。', supportPhone: '', icpNumber: '' }, features: { mockPayments: true, wechatPay: false } } };
    if (pathname === '/api/public/v1/home') return { data: { heroSubtitle: '把观察、角色和画面连成自己的故事。', featuredWorks: [card], banners: [], latestArticles: [article], activities: [activity], plans, stats: { works: 12, creators: 8, chapters: 120, courses: 3 } } };
    if (pathname === '/api/public/v1/config/plans') return { data: plans };
    if (pathname === '/api/public/v1/cms/faqs') return { data: [{ id: 'fixture-faq', category: 'membership', question: '如何查看创作积分？', answer: '登录后查看当前会员和可用积分，提交生成前核对积分预估。' }] };
    if (pathname === '/api/public/v1/community/publications') {
      const matches = !url.searchParams.get('q') || card.title.includes(url.searchParams.get('q'));
      return { data: { items: matches ? [{ ...card, liked: state.liked, favorited: state.favorited }] : [], total: matches ? 24 : 0, page: Number(url.searchParams.get('page') || 1), pageSize: 12, topics: [{ name: '成长', count: 12 }, { name: '亲子', count: 8 }], series: [{ id: 'fixture-series', title: '小云的故事', description: '从小屋开始的新发现。', coverUrl: picture, workCount: 1 }] } };
    }
    if (pathname === `/api/public/v1/community/publications/${card.id}`) return { data: { publication: { ...card, kind: 'book', ageRange: '6–12', pages, createdAt: time, likeCount: 12 + Number(state.liked), favoriteCount: 8 + Number(state.favorited) }, liked: state.liked, favorited: state.favorited, comments: state.comments, authorWorks: 4, series: { id: 'fixture-series', title: '小云的故事', description: '一个新的发现。', coverUrl: picture } } };
    if (pathname === `/api/public/v1/community/publications/${card.id}/view`) return { data: { viewCount: 204 } };
    if (pathname === '/api/public/v1/community/series/fixture-series') return { data: { series: { id: 'fixture-series', title: '小云的故事', description: '按顺序阅读小云的发现，作品保留作者编排。', coverUrl: picture, tags: ['成长'] }, items: [card], total: 1 } };
    if (pathname === '/api/public/v1/cms/topics') return { data: [{ id: 'fixture-topic', title: '亲子共读时光', workIds: [card.workId] }] };
    if (pathname === '/api/public/v1/cms/topics/fixture-topic') return { data: { topic: { id: 'fixture-topic', title: '亲子共读时光', description: '一起阅读一个温暖的故事。', coverUrl: picture }, items: [card] } };
    if (pathname === '/api/public/v1/cms/articles') return { data: { items: [article], total: 18, page: Number(url.searchParams.get('page') || 1), pageSize: 9 } };
    if (pathname === '/api/public/v1/cms/articles/fixture-article') return { data: article };
    if (pathname === '/api/public/v1/cms/activities') return { data: [activity] };
    if (pathname === '/api/public/v1/cms/activities/fixture-activity') return { data: activity };
    if (pathname === '/api/public/v1/cms/activities/fixture-activity/competition') return { data: { activity, submission: state.submission, leaderboard: [{ rank: 1, submissionId: 'fixture-ranked', publicationId: card.id, userName: '虚构作者', title: card.title, coverUrl: picture, averageScore: 95.5, judgeCount: 3 }] } };
    if (pathname === '/api/public/v1/edu/courses') return { data: [course] };
    if (pathname === '/api/public/v1/edu/courses/fixture-course') return { data: course };
    if (pathname === '/api/public/v1/edu/consultations') return { data: { id: 'fixture-consultation', school: request.postDataJSON().school } };
    if (pathname === '/api/public/v1/kids/home') return { data: { greeting: '今天一起写故事吧！', works: [card], courses: [course], tools: [{ key: 'text-to-image', name: '文字变画面', description: '用文字描述想象，生成前核对积分。' }], policy: { moderation: 'strict', publishPolicy: 'reviewed' } } };
    if (pathname.startsWith('/api/public/v1/notary/')) return { data: { valid: true, statusValid: true, snapshotAvailable: true, metadataMatches: true, publicationReadable: true, contentHashMatches: true, signatureValid: true, message: '隔离测试存证记录核验通过。', certificate: { certificateNo: 'FIXTURE-202611-0001', workId: card.workId, publicationId: card.id, ownerName: card.authorName, title: card.title, kind: 'book', contentHash: '0123456789abcdef'.repeat(4), hashAlgorithm: 'SHA-256', signatureMethod: 'HMAC-SHA256', issuer: '星页', status: 'active', issuedAt: time, verificationUrl: 'http://starpage.test/notary/FIXTURE-202611-0001' } } };
    if (pathname === '/api/v1/me') return { data: { user: fakeUser, account: { balance: 1234 } } };
    if (pathname === '/api/v1/me/notifications') return { data: { items: [{ id: 'fixture-notification', kind: 'system', title: '虚构验收通知', body: '查看会员和积分记录。', link: '/membership', read: state.notificationsRead, createdAt: time }], unread: Number(!state.notificationsRead) } };
    if (pathname === '/api/v1/me/notifications/read-all') { state.notificationsRead = true; return { data: {} }; }
    if (pathname === '/api/v1/me/activity-signups') return { data: state.signups };
    if (pathname === '/api/public/v1/cms/activities/fixture-activity/signup') {
      const signup = { ...request.postDataJSON(), id: 'fixture-signup', activityId: activity.id, status: 'pending', createdAt: time }; state.signups = [signup]; return { data: signup };
    }
    if (pathname === '/api/v1/works') return { data: { items: [{ id: card.workId, title: card.title, coverUrl: picture, type: 'book', status: 'published' }], total: 1 } };
    if (pathname === '/api/public/v1/cms/activities/fixture-activity/submissions') {
      state.submission = { id: 'fixture-submission', activityId: activity.id, userName: fakeUser.nickname, workId: card.workId, publicationId: card.id, title: card.title, coverUrl: picture, status: 'pending', note: request.postDataJSON().note, averageScore: 0, judgeCount: 0, createdAt: time, updatedAt: time }; return { data: state.submission };
    }
    if (pathname === `/api/v1/community/publications/${card.id}/like`) { state.liked = !state.liked; return { data: { liked: state.liked, likeCount: 12 + Number(state.liked) } }; }
    if (pathname === `/api/v1/community/publications/${card.id}/favorite`) { state.favorited = !state.favorited; return { data: { favorited: state.favorited, favoriteCount: 8 + Number(state.favorited) } }; }
    if (pathname === `/api/v1/community/publications/${card.id}/comments`) { const comment = { id: 'fixture-new-comment', userId: fakeUser.id, userName: fakeUser.nickname, content: request.postDataJSON().content, createdAt: time, status: 'pending' }; state.comments.push(comment); return { data: comment }; }
    if (pathname === '/api/v1/community/reports') { if (method === 'GET') return { data: state.reports }; const report = { ...request.postDataJSON(), id: 'fixture-report', status: 'pending', createdAt: time }; state.reports.push(report); return { data: report }; }
    if (pathname === `/api/v1/me/reading-progress/${card.id}`) {
      if (method === 'PUT') state.reading = { ...request.postDataJSON(), userId: fakeUser.id, publicationId: card.id, totalPages: 3, progressPercent: 67, updatedAt: time };
      return state.reading ? { data: state.reading } : { status: 404, code: 1004, message: '隔离测试账号尚无阅读进度' };
    }
    if (pathname === `/api/v1/me/course-progress/${course.id}`) return { data: completeProgress() };
    if (pathname.startsWith(`/api/v1/me/course-progress/${course.id}/lessons/`)) { const id = pathname.split('/').at(-2); state.completedLessonIds = method === 'DELETE' ? state.completedLessonIds.filter(item => item !== id) : [...new Set([...state.completedLessonIds, id])]; return { data: completeProgress() }; }
    if (pathname === '/api/v1/billing') return { data: { account: { balance: 1234 }, subscription: state.orders.some(order => order.status === 'paid') ? { id: 'fixture-subscription', userId: fakeUser.id, planId: plans[0].id, planName: plans[0].name, status: 'active', startsAt: time, expiresAt: '2099-12-31T00:00:00Z', autoRenew: false } : null } };
    if (pathname === '/api/v1/billing/orders') {
      if (method === 'GET') return { data: state.orders };
      const payload = request.postDataJSON();
      const order = { ...payload, id: 'fixture-order', userId: fakeUser.id, productName: plans[0].name, amountCents: 3900, originalAmountCents: 3900, discountCents: 0, status: 'pending', createdAt: time };
      state.orders = [order]; return { data: order };
    }
    if (pathname === '/api/v1/billing/orders/fixture-order') return { data: state.orders[0] };
    if (pathname === '/api/v1/billing/orders/fixture-order/pay') { state.orders[0].status = 'paid'; return { data: state.orders[0] }; }
    return null;
  };
  return { handle, state };
}

const routes = [
  ['/', /把灵感/], ['/square', /好故事/], ['/blog', /关于创作/], ['/blog/fixture-article', /从观察开始写故事/],
  ['/activities', /带上故事/], ['/activities/fixture-activity', /星页故事创作会/], ['/membership', /为你的创作/],
  ['/edu', /让课堂中的想法/], ['/edu/courses', /选一门课程/], ['/edu/courses/fixture-course', /故事与画面表达/],
  ['/kids', /你好呀/], ['/login', /故事与灵感/], ['/about', /我们相信/], ['/terms', /用户协议/], ['/privacy', /隐私政策/],
  ['/read/fixture-publication', /云上的小屋/], ['/series/fixture-series', /小云的故事/], ['/topics/fixture-topic', /亲子共读时光/], ['/notary/FIXTURE-202611-0001', /数字作品存证验真/],
];

test('Site：全部 19 个真实 SSR 路由在四种宽度使用微软雅黑和等高等宽数字，无整页横向溢出', { timeout: 240000 }, async t => {
  const api = fixtureAPI(), app = await openSite(t, api.handle);
  for (const [route, heading] of routes) {
    const started = Date.now();
    await app.page.setViewportSize({ width: 1440, height: 900 });
    await app.goto(route);
    const loaded = Date.now();
    assert.match(await app.page.locator('h1').innerText(), heading, `${route} 应打开实际业务页面`);
    await app.checkWidths(route);
    await app.checkFonts(['h1']);
    const inspected = Date.now();
    await app.capture('site-' + route.replace(/[^a-z0-9]+/gi, '-').replace(/^-|-$/g, '') + '-390');
    if (Date.now()-started>3500) t.diagnostic(JSON.stringify({route,loadMs:loaded-started,inspectionMs:inspected-loaded,captureMs:Date.now()-inspected,visibility:await app.page.evaluate(()=>document.visibilityState)}));
  }
  for (const mode of ['register', 'reset']) {
    await app.goto('/login?mode=' + mode);
    assert.match(await app.page.locator('.account-panel h2').innerText(), mode === 'register' ? /创建星页账号/ : /找回密码/);
    await app.checkWidths('/login?mode=' + mode);
  }
  app.finish();
});

test('Site：移动导航、帮助弹窗与通知失败重试可用，关闭恢复焦点', { timeout: 60000 }, async t => {
  let failNotifications = true;
  const api = fixtureAPI({ 'GET /api/v1/me/notifications': () => failNotifications ? { status: 503, message: '隔离通知暂时不可用' } : { data: { items: [], unread: 0 } } });
  const app = await openSite(t, api.handle, { authenticated: true });
  await app.goto('/');
  await app.page.setViewportSize({ width: 390, height: 900 });
  const trigger = app.page.getByRole('button', { name: '打开导航菜单' });
  await trigger.click();
  const navigation = app.page.getByRole('dialog', { name: '星页导航' });
  await navigation.waitFor({ state: 'visible' });
  await app.checkWidths('移动导航', navigation);
  await app.checkFonts(['dialog[open] h2']);
  await app.capture('site-navigation-mobile');
  await app.page.keyboard.press('Escape');
  await navigation.waitFor({ state: 'hidden' });
  assert.equal(await trigger.evaluate(element => element === document.activeElement), true);
  await trigger.click();
  await navigation.getByRole('link', { name: '作品广场' }).click();
  await app.page.waitForURL('**/square');
  await navigation.waitFor({ state: 'hidden' });
  await app.page.getByRole('button', { name: '打开帮助与反馈' }).click();
  const support = app.page.getByRole('dialog', { name: '帮助与反馈' });
  await support.waitFor({ state: 'visible' });
  await app.checkWidths('帮助与反馈', support);
  await app.checkFonts(['dialog[open] h2']);
  await app.capture('site-help-mobile');
  await support.getByRole('button', { name: '关闭对话框' }).click();
  await support.waitFor({ state: 'hidden' });
  await app.page.setViewportSize({ width: 1440, height: 900 });
  await app.page.getByRole('button', { name: '通知', exact: true }).click();
  await app.page.getByText('隔离通知暂时不可用').waitFor();
  failNotifications = false;
  await app.page.getByRole('button', { name: '重新读取通知' }).click();
  await app.page.getByText('暂时没有新通知').waitFor();
  await app.page.getByRole('button', { name: '关闭通知', exact: true }).click();
  app.finish();
});

test('Site：首页、广场和阅读加载失败后可重试，广场搜索与翻页同步 URL', { timeout: 60000 }, async t => {
  const failures = new Set(['/api/public/v1/home', '/api/public/v1/community/publications', `/api/public/v1/community/publications/${card.id}`]);
  const base = fixtureAPI();
  const app = await openSite(t, async (request, url, source) => failures.has(url.pathname) ? { status: 503, message: '隔离内容暂时不可用' } : base.handle(request, url, source));
  for (const route of ['/', '/square', '/read/' + card.id]) {
    await app.goto(route);
    await app.page.getByText('隔离内容暂时不可用', { exact: true }).waitFor();
    await app.checkWidths(route + ' 加载失败');
    failures.delete(route === '/' ? '/api/public/v1/home' : route === '/square' ? '/api/public/v1/community/publications' : `/api/public/v1/community/publications/${card.id}`);
    await app.page.getByRole('button', { name: /重新加载/ }).click();
    await app.page.getByText('隔离内容暂时不可用', { exact: true }).waitFor({ state: 'hidden' });
  }
  await app.goto('/square');
  await app.page.getByRole('button', { name: '下一页', exact: true }).click();
  await app.page.waitForURL('**/square?page=2');
  await app.page.getByRole('searchbox', { name: '搜索作品、作者或内容' }).fill('不存在的故事');
  await app.page.getByRole('button', { name: '搜索作品', exact: true }).click();
  await app.page.getByRole('heading', { name: '暂时没有匹配的作品' }).waitFor();
  assert.equal(new URL(app.page.url()).searchParams.has('page'), false);
  await app.page.getByRole('button', { name: '清除筛选', exact: true }).first().click();
  await app.page.locator('.public-work-card').first().waitFor();
  app.finish();
});

test('Site：阅读翻页、放大和本机进度恢复，留言与举报失败后保留输入并核对', { timeout: 60000 }, async t => {
  let failComment = true, failReport = true;
  const api = fixtureAPI({
    [`POST /api/v1/community/publications/${card.id}/comments`]: (request, url, source, state) => {
      if (failComment) return { status: 503, message: '隔离留言结果未确认' };
      const comment = { id: 'fixture-new-comment', userId: fakeUser.id, userName: fakeUser.nickname, content: request.postDataJSON().content, createdAt: time, status: 'pending' }; state.comments.push(comment); return { data: comment };
    },
    'POST /api/v1/community/reports': (request, url, source, state) => {
      if (failReport) return { status: 503, message: '隔离举报结果未确认' };
      const report = { ...request.postDataJSON(), id: 'fixture-report', status: 'pending', createdAt: time }; state.reports.push(report); return { data: report };
    },
  });
  const app = await openSite(t, api.handle, { authenticated: true, fontsUnavailable: true });
  await app.goto('/read/' + card.id);
  assert.ok(app.fontRequests.length > 0, '阅读画布应尝试按需加载作品字体');
  await app.page.getByRole('button', { name: '下一页', exact: true }).click();
  assert.equal(await app.page.locator('.reading-pagination select').inputValue(), '1');
  await app.page.locator('h1').click();
  await app.page.keyboard.press('ArrowRight');
  assert.equal(await app.page.locator('.reading-pagination select').inputValue(), '2');
  await app.page.getByRole('button', { name: '第 1 页', exact: true }).click();
  await app.page.locator('.reading-canvas-toolbar select').selectOption('200');
  await app.checkWidths('阅读 200% 放大');
  assert.equal(await app.page.locator('.book-canvas-object').nth(1).locator('div').evaluate(element => getComputedStyle(element).fontFamily), 'Georgia');
  await app.page.getByRole('button', { name: '第 2 页', exact: true }).click();
  await app.page.reload({ waitUntil: 'networkidle' }); await app.ready();
  await app.page.waitForFunction(() => document.querySelector('.reading-pagination select')?.value === '1');
  await app.page.getByRole('button', { name: '留言', exact: true }).click();
  const comments = app.page.getByRole('dialog', { name: '读者留言' });
  await comments.waitFor({ state: 'visible' });
  await comments.getByRole('textbox', { name: '你的留言（2–300 字）' }).fill('这是一条隔离验收留言。');
  await comments.getByRole('button', { name: '提交留言', exact: true }).click();
  await comments.getByText('留言结果未确认，请先查询留言，避免重复发布。', { exact: true }).waitFor();
  assert.equal(await comments.getByRole('textbox').inputValue(), '这是一条隔离验收留言。');
  await app.checkWidths('读者留言未确认', comments);
  await app.checkFonts(['dialog[open] h2']);
  await app.capture('site-comments-unknown-mobile');
  failComment = false;
  await comments.getByRole('button', { name: '刷新留言' }).click();
  await comments.getByRole('button', { name: '已核对，允许重新提交' }).click();
  await comments.getByRole('button', { name: '提交留言', exact: true }).click();
  await comments.getByText('留言已提交，审核通过后公开显示。', { exact: true }).waitFor();
  await comments.getByRole('button', { name: '关闭对话框' }).click();
  await app.page.getByRole('button', { name: '举报作品' }).click();
  const report = app.page.getByRole('dialog', { name: '举报这个作品' });
  await report.waitFor({ state: 'visible' });
  await report.getByRole('textbox', { name: '补充说明（选填，最多 2000 字）' }).fill('隔离测试：说明一个虚构问题。');
  await report.getByRole('button', { name: '提交举报', exact: true }).click();
  await report.getByText('举报提交结果未确认，请先查询自己的举报记录。', { exact: true }).waitFor();
  assert.equal(await report.getByRole('textbox', { name: '补充说明（选填，最多 2000 字）' }).inputValue(), '隔离测试：说明一个虚构问题。');
  await app.checkWidths('举报未确认', report);
  await app.checkFonts(['dialog[open] h2']);
  await app.capture('site-report-unknown-mobile');
  failReport = false;
  await report.getByRole('button', { name: '查询我的举报' }).click();
  await report.getByRole('button', { name: '已核对，允许重新提交' }).click();
  await report.getByRole('button', { name: '提交举报', exact: true }).click();
  await report.getByText(/举报已提交/).waitFor();
  await report.getByRole('button', { name: '关闭对话框' }).click();
  app.finish();
});

test('Site：教育咨询失败恢复使用同一请求，表单校验与学校回执可用', { timeout: 60000 }, async t => {
  const submitted = [];
  let fail = true;
  const api = fixtureAPI({ 'POST /api/public/v1/edu/consultations': request => { const payload = request.postDataJSON(); submitted.push(payload); return fail ? { status: 503, message: '隔离咨询结果未确认' } : { data: { id: 'fixture-consultation', school: payload.school } }; } });
  const app = await openSite(t, api.handle);
  await app.goto('/edu');
  const form = app.page.locator('#consult form');
  await form.getByRole('button', { name: '提交咨询' }).click();
  await form.getByText(/请填写有效学校名称/).waitFor();
  await form.getByRole('textbox', { name: '学校 / 机构', exact: true }).fill('虚构验收学校');
  await form.getByRole('textbox', { name: '联系人', exact: true }).fill('虚构联系人');
  await form.getByRole('textbox', { name: '联系电话', exact: true }).fill('10000000000');
  await form.getByRole('checkbox').check();
  await form.getByRole('button', { name: '提交咨询' }).click();
  await form.getByText(/输入已保留/).waitFor();
  await app.checkWidths('教育咨询未确认');
  await app.capture('site-consultation-unknown-mobile');
  assert.equal(await form.getByRole('textbox', { name: '学校 / 机构', exact: true }).inputValue(), '虚构验收学校');
  fail = false;
  await form.getByRole('button', { name: '使用原请求确认结果' }).click();
  await app.page.getByRole('heading', { name: '咨询已收到' }).waitFor();
  assert.equal(submitted.length, 2);
  assert.equal(submitted[0].requestKey, submitted[1].requestKey);
  app.finish();
});

test('Site：报名、参赛和课程完成在真实弹窗与课时页面提交隔离数据', { timeout: 60000 }, async t => {
  const api = fixtureAPI(), app = await openSite(t, api.handle, { authenticated: true });
  await app.goto('/activities/' + activity.id);
  await app.page.getByRole('button', { name: '在线报名', exact: true }).click();
  const signup = app.page.getByRole('dialog', { name: '活动报名' });
  await signup.waitFor({ state: 'visible' });
  await signup.getByRole('textbox', { name: '报名人姓名' }).fill('虚构报名人');
  await signup.getByRole('textbox', { name: '联系电话' }).fill('10000000000');
  await app.checkWidths('活动报名', signup);
  await app.checkFonts(['dialog[open] h2']);
  await app.capture('site-signup-mobile');
  await signup.getByRole('button', { name: '提交报名', exact: true }).click();
  await signup.getByText('报名已收到，请以当前审核状态为准。').waitFor();
  await signup.getByRole('button', { name: '关闭对话框' }).click();
  await app.page.getByRole('button', { name: '提交参赛作品', exact: true }).click();
  const submission = app.page.getByRole('dialog', { name: '参赛作品' });
  await submission.waitFor({ state: 'visible' });
  await submission.locator('.event-work-picker button').click();
  await submission.getByRole('textbox', { name: '创作说明（选填，最多 300 字）' }).fill('隔离验收创作说明。');
  await app.checkWidths('参赛作品', submission);
  await app.checkFonts(['dialog[open] h2']);
  await app.capture('site-submission-mobile');
  await submission.getByRole('button', { name: '确认提交作品' }).click();
  await submission.getByText('作品已提交，等待审核。', { exact: true }).waitFor();
  assert.equal(api.state.submission.workId, card.workId);
  assert.equal(api.state.submission.note, '隔离验收创作说明。');
  await submission.getByRole('button', { name: '关闭对话框' }).click();
  await app.goto('/edu/courses/' + course.id);
  await app.page.getByRole('button', { name: '标记本课时已完成', exact: true }).click();
  await app.page.getByText('本课时已完成，进度已保存。').waitFor();
  assert.deepEqual(api.state.completedLessonIds, ['fixture-lesson-1']);
  await app.page.getByRole('button', { name: '取消完成标记', exact: true }).click();
  await app.page.getByText('已取消本课时完成标记。').waitFor();
  assert.deepEqual(api.state.completedLessonIds, []);
  await app.page.getByRole('button', { name: /认识角色/ }).click();
  await app.page.locator('.academy-lesson h3').filter({ hasText: '认识角色' }).waitFor();
  assert.equal(await app.page.getByRole('button', { name: /认识角色/ }).getAttribute('aria-current'), 'step');
  await app.goto('/edu/courses/' + course.id + '?lesson=fixture-lesson-3');
  await app.page.locator('.academy-lesson h3').filter({ hasText: '编排画面' }).waitFor();
  app.finish();
});

test('Site：会员购买未确认时查询原订单，金额核对和模拟付款刷新权益', { timeout: 60000 }, async t => {
  let failPrepare = true;
  const original = fixtureAPI();
  const app = await openSite(t, async (request, url, source) => {
    const value = await original.handle(request, url, source);
    if (request.method() === 'POST' && url.pathname === '/api/v1/billing/orders' && failPrepare) return { status: 503, message: '隔离订单结果未确认' };
    return value;
  }, { authenticated: true });
  await app.goto('/membership');
  await app.page.getByRole('button', { name: '选择畅享创作', exact: true }).click();
  const purchase = app.page.getByRole('dialog', { name: '核对会员购买' });
  await purchase.waitFor({ state: 'visible' });
  await app.checkWidths('会员购买', purchase);
  await app.checkFonts(['dialog[open] h2']);
  await app.capture('site-membership-purchase-mobile');
  await purchase.getByRole('button', { name: '生成订单并核对金额', exact: true }).click();
  await purchase.getByText('订单结果未确认，请先查询原订单。').waitFor();
  failPrepare = false;
  await purchase.getByRole('button', { name: '查询原订单', exact: true }).click();
  await purchase.locator('.membership-receipt').waitFor();
  assert.equal(original.state.orders.length, 1);
  assert.match(await purchase.locator('.membership-receipt').innerText(), /¥39\.00/);
  await app.checkWidths('会员订单金额核对', purchase);
  await app.capture('site-membership-receipt-mobile');
  await purchase.getByRole('button', { name: '确认模拟支付', exact: true }).click();
  await purchase.getByText('订单已支付，当前权益已刷新。').waitFor();
  assert.equal(original.state.orders[0].status, 'paid');
  assert.match(await app.page.locator('.membership-account').innerText(), /畅享创作/);
  await purchase.getByRole('button', { name: '关闭', exact: true }).click();
  app.finish();
});

test('Site：账号表单校验、密码可见状态和验证码错误重试可用', { timeout: 60000 }, async t => {
  let failCode = true;
  const api = fixtureAPI({ 'POST /api/v1/auth/sms/send': () => failCode ? { status: 503, message: '隔离验证码暂时不可用' } : { data: {} } });
  const app = await openSite(t, api.handle);
  await app.goto('/login');
  await app.page.getByRole('button', { name: '登录星页' }).click();
  await app.page.getByText('请输入有效的 11 位手机号。').waitFor();
  await app.page.getByRole('textbox', { name: '手机号', exact: true }).fill('10000000000');
  await app.page.locator('input[autocomplete="current-password"]').fill(randomUUID());
  await app.page.getByRole('button', { name: '显示密码' }).click();
  assert.equal(await app.page.locator('input[autocomplete="current-password"]').getAttribute('type'), 'text');
  await app.page.getByRole('button', { name: '隐藏密码' }).click();
  assert.equal(await app.page.locator('input[autocomplete="current-password"]').getAttribute('type'), 'password');
  await app.page.getByRole('button', { name: '验证码登录', exact: true }).click();
  await app.page.getByRole('button', { name: '发送验证码', exact: true }).click();
  await app.page.getByText('隔离验证码暂时不可用').waitFor();
  failCode = false;
  await app.page.getByRole('button', { name: '发送验证码', exact: true }).click();
  await app.page.getByText('验证码已发送，5 分钟内有效。').waitFor();
  await app.checkWidths('验证码登录');
  await app.page.getByRole('button', { name: '创建账号', exact: true }).first().click();
  await app.page.getByRole('heading', { name: '创建星页账号' }).waitFor();
  await app.checkWidths('创建账号');
  await app.page.getByRole('button', { name: '登录', exact: true }).click();
  await app.page.getByRole('button', { name: '忘记密码？' }).click();
  await app.page.getByRole('heading', { name: '找回密码' }).waitFor();
  await app.checkWidths('找回密码');
  app.finish();
});
