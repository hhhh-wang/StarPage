const { randomUUID } = require('node:crypto');

const timestamp = '2026-01-07T08:00:00Z';
const svg = '<svg xmlns="http://www.w3.org/2000/svg" width="720" height="480" viewBox="0 0 720 480"><rect width="720" height="480" fill="#e2f0e8"/><path d="M0 360Q180 220 360 330T720 260V480H0Z" fill="#bfd9c9"/><circle cx="540" cy="110" r="54" fill="#ead1a2"/><path d="M180 340V170M180 245L125 205M180 210L235 160" stroke="#537761" stroke-width="18" stroke-linecap="round"/></svg>';
const cover = 'data:image/svg+xml,' + encodeURIComponent(svg);
const clone = value => JSON.parse(JSON.stringify(value));
const deferred = () => { let resolve; const promise = new Promise(done => { resolve = done; }); return { promise, resolve }; };
const user = (extra = {}) => ({ id: 'user-test', phone: '00000000000', email: 'creator@example.invalid', nickname: '测试创作者', bio: '观察校园里的自然变化。', role: 'user', status: 'active', kidMode: false, minor: false, inviteCode: 'INVITE_TEST', createdAt: timestamp, updatedAt: timestamp, consecutiveCheckinDays: 3, preferredContentLanguage: 'zh-CN', agreementVersion: 'test-v1', agreementAcceptedAt: timestamp, ...extra });
const account = () => ({ userId: 'user-test', balance: 12345, held: 12, lifetimeEarned: 20000, lifetimeSpent: 7655, expiringSoon: 0, updatedAt: timestamp });
const plan = () => ({ id: 'plan-test', name: '测试创作会员', tagline: '给灵感多一点空间', priceCents: 2900, originalPriceCents: 3900, period: 'monthly', level: 1, benefits: ['更高创作额度', '高清导出'], highlight: true, enabled: true });
const subscription = () => ({ id: 'subscription-test', userId: 'user-test', planId: 'plan-test', planName: '测试创作会员', status: 'active', startsAt: timestamp, expiresAt: '2099-01-07T00:00:00Z', autoRenew: false });
const work = (index = 1, extra = {}) => ({ id: 'work-' + index, ownerId: 'user-test', ownerName: '测试创作者', type: 'book', title: '校园观察 ' + index, subtitle: '发现小树的秘密', coverUrl: cover, style: '柔光水彩', ratio: '4:3', language: 'zh-CN', ageRange: '3-6岁', tags: ['自然', '成长'], status: index % 4 === 0 ? 'published' : 'draft', pageCount: 2, likeCount: index, favoriteCount: index, viewCount: index * 3, createdAt: timestamp, updatedAt: timestamp, ...extra });
const character = (index = 1, extra = {}) => ({ id: 'character-' + index, ownerId: 'user-test', name: '观察员 ' + index, category: '主角', role: '自然观察员', age: '8 岁', gender: '不限定', appearance: '戴着黄色帽子，背着绿色背包。', style: '柔光水彩', prompt: '校园里的小小观察员', imageUrl: cover, status: 'ready', actions: ['挥手'], expressions: ['微笑'], useCount: index, version: 1, createdAt: timestamp, updatedAt: timestamp, ...extra });
const canvasObject = (id, type, zIndex, props = {}, extra = {}) => ({ id, type, x: 120, y: 150, width: 800, height: 160, rotation: 0, zIndex, visible: true, locked: false, name: id, props, ...extra });
const bookDetail = (index = 1, extra = {}) => ({
  work: work(index),
  book: { workId: 'work-' + index, step: 1, theme: '校园里的小树怎样长大', genre: '童话', ageRange: '3-6岁', language: 'zh-CN', perspective: '第三人称', wordTarget: 500, deepThink: false, webSearch: false, personification: false, story: '清晨，观察员走进校园。他记录小树的叶子，也发现了藏在叶子里的小秘密。', synopsis: '一起记录校园里的成长', moral: '用心观察身边的变化', storyVersion: 1, characters: [character()], shots: [{ id: 'shot-one', index: 0, act: '起', title: '走进校园', description: '晨光照在小树上', narration: '阳光照在小树上。', visual: '校园里的小树和观察员', pageId: 'page-one', status: 'draft' }, { id: 'shot-two', index: 1, act: '承', title: '记录叶子', description: '观察员拿起记录本', narration: '我们记下它的变化。', visual: '观察员在树下写笔记', pageId: 'page-two', status: 'draft' }], updatedAt: timestamp },
  document: { schemaVersion: 1, workId: 'work-' + index, revision: 3, updatedAt: timestamp, meta: { title: '校园观察 ' + index, author: '测试创作者', style: '柔光水彩', ratio: '4:3', language: 'zh-CN' }, pages: [
    { id: 'page-one', index: 0, kind: 'cover', ratio: '4:3', background: '', backgroundColor: '#fff8ee', narration: '校园里的小树长高了。', objects: [canvasObject('caption', 'text', 4, { text: 'Field notes', fontFamily: 'Times New Roman', fontSize: 72, color: '#234536', fontWeight: 400, align: 'left', lineHeight: 1.35 }), canvasObject('hidden-caption', 'text', 0, { text: 'Hidden answer' }, { visible: false }), canvasObject('rectangle', 'shape', 1, { shape: 'rect', fill: '#E2F0E8', borderRadius: 20 }, { y: 350, width: 350, height: 220 }), canvasObject('photo', 'image', 2, { src: cover }, { x: 600, y: 350, width: 350, height: 220 }), canvasObject('star', 'icon', 3, { glyph: '✦', size: 70, color: '#A77734' }, { x: 1050, y: 80, width: 80, height: 100 })] },
    { id: 'page-two', index: 1, kind: 'page', ratio: '4:3', background: '', backgroundColor: '#ffffff', narration: '我们给树苗浇水，并记下它的变化。', objects: [canvasObject('page-two-caption', 'text', 1, { text: 'Growing together', fontFamily: 'Times New Roman', fontSize: 60 })] },
  ] }, ...extra,
});
const videoDetail = () => ({ work: work(2, { type: 'video', ratio: '16:9' }), video: { workId: 'work-2', ownerId: 'user-test', step: 1, theme: '校园观察', genre: '童话', script: '第一幕，走进校园。第二幕，观察自然。', summary: '一起记录小树的成长', moral: '用心观察身边的变化', style: '柔光水彩', ratio: '16:9', duration: 12, voice: 'voice-test', subtitleStyle: 'bottom', subtitleFontSize: 36, subtitlePosition: 'bottom', coverTitle: '校园观察', coverSubtitle: '看见身边的小秘密', coverUrl: cover, agreementVersion: 'test-v1', agreementAcceptedAt: timestamp, shots: [{ id: 'video-shot-one', index: 0, title: '早晨的校园', narration: '阳光照在小树上。', visual: '清晨校道上的小树', prompt: '清晨校园观察', imageUrl: cover, duration: 12, subtitle: '一起记录校园', transition: 'fade', transitionDuration: 0.5, status: 'ready' }], createdAt: timestamp, updatedAt: timestamp } });
const theme = () => ({ id: 'theme-test', name: '自然观察', faction: '校园', description: '用卡牌记录校园物种', coverUrl: cover, color: '#537761', tags: ['自然'], prompt: '校园植物' });
const cardProject = () => ({ set: { id: 'set-test', workId: 'work-3', ownerId: 'user-test', themeId: 'theme-test', name: '校园自然卡组', description: '认识身边的植物', mode: 'classic', cardCount: 2, step: 1, createdAt: timestamp, updatedAt: timestamp }, theme: theme(), cards: [1, 2].map(index => ({ id: 'card-' + index, setId: 'set-test', ownerId: 'user-test', index: index - 1, type: 'role', name: '观察小树 ' + index, title: '校园守护者', rarity: 'R', role: '守护', cost: 0, attack: 2, health: 5, element: '木', skillName: '成长', skillDescription: '一起守护校园植物。', backstory: '从校园里的一颗种子开始。', imageUrl: cover, backColor: '#E2F0E8', backText: '记下你观察到的植物变化。', status: 'ready', createdAt: timestamp, updatedAt: timestamp })) });
const asset = (index = 1, extra = {}) => ({ id: 'asset-' + index, ownerId: 'user-test', name: '教学素材 ' + index + '.svg', url: cover, thumbUrl: cover, mimeType: 'image/svg+xml', size: 1024, kind: 'image', width: 720, height: 480, status: 'ready', favorited: false, createdAt: timestamp, ...extra });
const job = (index = 1, extra = {}) => ({ id: 'job-' + index, ownerId: 'user-test', workId: 'work-1', capability: 'image', provider: 'fixture-provider', model: 'fixture-model', status: index === 1 ? 'running' : index === 2 ? 'queued' : index === 3 ? 'failed' : 'succeeded', progress: index === 1 ? 35 : index === 2 ? 0 : 100, stage: index === 1 ? '绘制校园画面' : index === 2 ? '等待生成' : index === 3 ? '生成失败' : '生成完成', input: { prompt: '校园里的小树', parameters: {} }, output: index > 3 ? { images: [cover], text: '校园里的小树长大了。' } : {}, cost: 2, originalCost: 2, attempts: 1, queueName: 'fixture-image', createdAt: timestamp, ...(index === 3 ? { error: '测试生成暂时不可用' } : {}), ...extra });
const estimate = (extra = {}) => ({ capability: 'image', name: '测试生成', provider: 'fixture-provider', model: 'fixture-model', unit: '次', originalCost: 2, cost: 2, discountPercent: 100, balance: 12345, held: 12, sufficient: true, canRun: true, queueName: 'fixture-image', estimatedSeconds: 10, ...extra });
const tools = [
  ['chat', '文生文对话', '文本', 'text', ['prompt']], ['text-to-image', '文生图', '图像', 'image', ['prompt', 'ratio', 'style']],
  ['image-to-image', '图生图', '图像', 'image_edit', ['image', 'prompt', 'style']], ['ai-video', 'AI 视频', '视频', 'video', ['prompt', 'ratio', 'duration']],
  ['doodle', 'AI 涂鸦', '图像', 'image_edit', ['image', 'prompt']], ['eraser', 'AI 消除', '图像', 'image_edit', ['image', 'mask']],
  ['inpaint', 'AI 重绘', '图像', 'image_edit', ['image', 'prompt', 'mask']], ['outpaint', 'AI 扩图', '图像', 'image_edit', ['image', 'ratio']],
  ['cutout', 'AI 抠图', '图像', 'image_edit', ['image']], ['background', '背景替换', '图像', 'image_edit', ['image', 'prompt', 'style']],
  ['voice-clone', '语音克隆', '音频', 'tts', ['audio', 'consent']], ['tts', '语音合成', '音频', 'tts', ['text', 'voice', 'speed']],
  ['prompt-translate', '提示词翻译', '文本', 'text', ['prompt']],
].map(([key, name, category, capability, inputs]) => ({ key, name, description: '通过创作输入完成 ' + name + '，结果可以继续用于自己的作品。', category, capability, inputs, points: 2, memberPoints: 1, ratio: key === 'ai-video' ? '16:9' : '4:3', accent: '#6742f3', enabled: true }));
const course = (index = 1) => ({ course: { id: 'course-' + index, schoolId: 'org-test', title: '校园自然观察 ' + index, summary: '走进校园，记录小树与叶子的变化。', coverUrl: cover, grade: '小学', category: '自然', lessonCount: 2, durationMinutes: 20, teacherName: '测试老师', lessons: [1, 2].map(i => ({ id: 'lesson-' + index + '-' + i, title: i === 1 ? '认识小树' : '记录叶子', summary: '认识校园里的植物', content: '观察叶子的形状和颜色，并在自己的记录本上画下来。', durationMinutes: 10, sort: i - 1 })) }, progress: { courseId: 'course-' + index, completedLessonIds: [], completedLessons: 0, totalLessons: 2, progressPercent: 0, updatedAt: timestamp }, assigned: true, classNames: ['测试创作班'] });
const assignment = (index = 1, extra = {}) => ({ assignment: { id: 'assignment-' + index, organizationId: 'org-test', classId: 'class-test', courseId: 'course-1', title: '记录校园小树 ' + index, description: '选择一棵校园小树，用作品记录它的变化。', dueAt: '2099-01-07T00:00:00Z', status: 'active', submittedCount: 2, totalCount: 20, createdAt: timestamp }, className: '测试创作班', courseTitle: '校园自然观察 1', ...extra });
const order = (index = 1, extra = {}) => ({ id: 'order-' + index, userId: 'user-test', kind: 'points', productId: 'points-test', productName: '测试积分包', amountCents: 1900, points: 100, status: 'paid', paymentMethod: 'mock', createdAt: timestamp, paidAt: timestamp, ...extra });

function createFixtures(options = {}) {
  const token = randomUUID(), refresh = randomUUID();
  const data = {
    user: user(options.student ? { role: 'student', organizationId: 'org-test', nickname: '测试同学' } : options.user), account: account(), plan: plan(), subscription: subscription(),
    works: Array.from({ length: 29 }, (_, i) => work(i + 1, i === 1 ? { type: 'video', ratio: '16:9' } : i === 2 ? { type: 'card' } : {})), details: { 'work-1': bookDetail(), 'work-2': videoDetail(), 'work-3': { work: work(3, { type: 'card' }), cardSet: cardProject() } },
    series: [{ id: 'series-test', ownerId: 'user-test', title: '校园成长记录', description: '一起记录校园生活', coverUrl: cover, tags: ['校园'], status: 'draft', workCount: 2, workOrder: ['work-1', 'work-4'], createdAt: timestamp, updatedAt: timestamp }],
    assets: [asset(), asset(2, { name: '校园旁白.wav', url: '/fixtures/audio.wav', thumbUrl: '', mimeType: 'audio/wav', kind: 'audio', size: 16044 }), asset(3, { name: '观察笔记.txt', url: '/fixtures/notes.txt', thumbUrl: '', mimeType: 'text/plain', kind: 'document' })],
    characters: [character(), character(2)], jobs: [1, 2, 3, 4].map(i => job(i)), courses: [course()], assignments: [assignment(), assignment(2, { submission: { id: 'submission-reviewed', assignmentId: 'assignment-2', organizationId: 'org-test', classId: 'class-test', studentId: 'user-test', studentName: '测试同学', workId: 'work-1', content: '我记录了小树叶子的变化。', status: 'reviewed', score: 0, feedback: '请补充观察的时间与地点。', submittedAt: timestamp, reviewedAt: timestamp, reviewedBy: '测试老师' } })],
    notifications: [{ id: 'notice-test', kind: 'system', title: '校园创作提醒', body: '一起记录今天的自然观察。', link: '/works', read: false, createdAt: timestamp }],
    orders: [order()], invoices: [], ledger: [{ id: 'ledger-test', userId: 'user-test', type: 'spend', amount: -2, balanceAfter: 12345, heldAfter: 0, scene: 'image', note: '测试图像生成', createdAt: timestamp }],
    presets: [{ id: 'preset-test', name: '校园观察模板', description: '描述校园里的自然变化', prompt: '校园里的小树和晨光', official: true, toolKey: 'text-to-image', createdAt: timestamp }],
  };
  const failures = new Map(), holds = new Map(), unexpected = [];
  let versionCounter = 0;
  const nextVersion = () => new Date(new Date(timestamp).getTime() + ++versionCounter).toISOString();
  const key = (method, pathname) => method + ' ' + pathname;
  const profile = () => ({ user: data.user, account: data.account, plan: data.plan, subscription: data.subscription, stats: { works: data.works.length, published: 7, likes: 12, favorites: 3 } });
  const handleAPI = async (request, url) => {
    const method = request.method(), pathname = url.pathname, requestKey = key(method, pathname);
    if (holds.has(requestKey)) await holds.get(requestKey).promise;
    if (failures.has(requestKey)) return failures.get(requestKey);
    const payload = () => request.postDataJSON() || {};
    if (pathname === '/fixtures/notes.txt') return { status: 200, contentType: 'text/plain', body: '校园自然观察测试文件\n' };
    if (pathname === '/fixtures/audio.wav') {
      const buffer = Buffer.alloc(16044); buffer.write('RIFF'); buffer.writeUInt32LE(16036, 4); buffer.write('WAVEfmt ', 8); buffer.writeUInt32LE(16, 16); buffer.writeUInt16LE(1, 20); buffer.writeUInt16LE(1, 22); buffer.writeUInt32LE(8000, 24); buffer.writeUInt32LE(16000, 28); buffer.writeUInt16LE(2, 32); buffer.writeUInt16LE(16, 34); buffer.write('data', 36); buffer.writeUInt32LE(16000, 40);
      return { status: 200, contentType: 'audio/wav', body: buffer };
    }
    if (pathname === '/api/v1/me' && method === 'GET') return { data: profile() };
    if (pathname === '/api/v1/me' && method === 'PATCH') { data.user = { ...data.user, ...payload(), updatedAt: timestamp }; return { data: data.user }; }
    if (pathname === '/api/v1/auth/login' || pathname === '/api/v1/auth/register') return { data: { accessToken: token, refreshToken: refresh, expiresAt: '2099-01-07T00:00:00Z', ...profile() } };
    if (pathname === '/api/v1/auth/logout') return { data: {} };
    if (pathname === '/api/v1/auth/sms/send') return { data: {} };
    if (pathname === '/api/v1/auth/password/reset') return { data: {} };
    if (pathname === '/api/v1/public/config') return { data: { environment: 'test', features: { mockPayments: true, wechatPay: false }, site: { paymentMethods: ['mock'], paymentNotice: '隔离测试支付' } } };
    if (pathname === '/api/v1/me/notifications') return { data: { items: data.notifications, unread: data.notifications.filter(item => !item.read).length } };
    if (/^\/api\/v1\/me\/notifications\/[^/]+\/read$/.test(pathname)) { data.notifications.forEach(item => { item.read = true; }); return { data: {} }; }
    if (pathname === '/api/v1/me/sessions') return { data: [{ id: 'session-test', device: '测试浏览器', ip: '192.0.2.10', location: '测试位置', current: true, lastActive: timestamp, createdAt: timestamp }, { id: 'session-other', device: '虚构平板', ip: '192.0.2.20', location: '测试位置', current: false, lastActive: timestamp, createdAt: timestamp }] };
    if (pathname.startsWith('/api/v1/me/sessions/')) return { data: { revoked: 1 } };
    if (pathname === '/api/v1/me/agreements') return { data: [{ version: 'test-v1', title: '测试用户协议', summary: '测试创作授权记录', effectiveAt: timestamp }] };
    if (pathname === '/api/v1/me/deletion') return { data: null };
    if (pathname === '/api/v1/me/guardian-consent') return { data: null };
    if (pathname === '/api/v1/me/checkin') return { data: { message: '签到成功', account: data.account } };
    if (pathname === '/api/v1/me/feedback') return { data: {} };
    if (pathname === '/api/v1/me/assignments') return { data: data.assignments };
    if (/^\/api\/v1\/me\/assignments\/[^/]+\/submissions$/.test(pathname)) {
      const id = pathname.split('/')[5], item = data.assignments.find(item => item.assignment.id === id);
      item.submission = { id: 'submission-test', assignmentId: id, organizationId: 'org-test', classId: 'class-test', studentId: 'user-test', studentName: '测试同学', ...payload(), status: 'submitted', submittedAt: timestamp };
      return { data: item.submission };
    }
    if (pathname === '/api/v1/me/courses') return { data: data.courses };
    if (/^\/api\/v1\/me\/courses\/[^/]+$/.test(pathname)) return { data: data.courses.find(item => item.course.id === pathname.split('/').pop()) };
    if (/^\/api\/v1\/me\/course-progress\/[^/]+\/lessons\/[^/]+\/complete$/.test(pathname)) {
      const id = pathname.split('/')[5], lessonId = pathname.split('/')[7], item = data.courses.find(value => value.course.id === id);
      const completed = new Set(item.progress.completedLessonIds);
      if (method === 'DELETE') completed.delete(lessonId); else completed.add(lessonId);
      item.progress = { ...item.progress, completedLessonIds: [...completed], completedLessons: completed.size, progressPercent: completed.size / item.progress.totalLessons * 100 };
      return { data: item.progress };
    }
    if (pathname.startsWith('/api/v1/me/courses/') && pathname.endsWith('/progress')) {
      const item = data.courses.find(item => item.course.id === pathname.split('/')[5]);
      if (method !== 'GET') { const p = payload(); item.progress.completedLessonIds = p.completedLessonIds || []; item.progress.completedLessons = item.progress.completedLessonIds.length; item.progress.progressPercent = item.progress.completedLessons / item.progress.totalLessons * 100; }
      return { data: item.progress };
    }
    if (pathname === '/api/v1/works' && method === 'GET') {
      const filter = url.searchParams; let items = [...data.works];
      if (filter.get('view') === 'trash') items = [];
      if (filter.get('type')) items = items.filter(item => item.type === filter.get('type'));
      if (filter.get('status') && filter.get('status') !== 'all') items = items.filter(item => item.status === filter.get('status'));
      if (filter.get('q')) items = items.filter(item => item.title.includes(filter.get('q')));
      const page = Math.max(1, Number(filter.get('page')) || 1), pageSize = Number(filter.get('pageSize')) || 24;
      return { data: { items: items.slice((page - 1) * pageSize, page * pageSize), total: items.length, page, pageSize, series: data.series } };
    }
    if (pathname === '/api/v1/works' && method === 'POST') { const detail = bookDetail(30); detail.work.title = payload().title || detail.work.title; detail.book.theme = payload().theme; data.details[detail.work.id] = detail; data.works.unshift(detail.work); return { data: detail }; }
    if (/^\/api\/v1\/works\/[^/]+$/.test(pathname)) {
      const id = pathname.split('/').pop(); const detail = data.details[id] || bookDetail(Number(id.replace('work-', '')) || 1);
      if (method === 'PATCH') Object.assign(detail.work, payload());
      return { data: detail };
    }
    if (pathname.startsWith('/api/v1/works/') && pathname.endsWith('/book')) {
      const detail = data.details[pathname.split('/')[4]];
      if (method === 'PATCH') {
        const { expectedUpdatedAt, ...input } = payload();
        if (expectedUpdatedAt && expectedUpdatedAt !== detail.book.updatedAt) return { status: 409, message: '创作设定版本已变化' };
        Object.assign(detail.book, input, { updatedAt: nextVersion() });
      }
      return { data: detail.book };
    }
    if (pathname.startsWith('/api/v1/works/') && pathname.endsWith('/video')) { const detail = data.details[pathname.split('/')[4]]; Object.assign(detail.video, payload()); return { data: detail.video }; }
    if (pathname.startsWith('/api/v1/works/') && pathname.endsWith('/editor')) {
      const detail = data.details[pathname.split('/')[4]];
      if (method === 'PUT') { detail.document = { ...payload(), revision: detail.document.revision + 1, updatedAt: timestamp }; return { data: { revision: detail.document.revision, updatedAt: timestamp } }; }
      return { data: detail.document };
    }
    if (pathname.startsWith('/api/v1/works/') && pathname.endsWith('/versions')) return { data: [{ id: 'version-test', label: '测试保存版本', revision: 3, createdAt: timestamp }] };
    if (pathname.startsWith('/api/v1/works/') && pathname.endsWith('/publish')) { const workId=pathname.split('/')[4];data.details[workId].work.status='pending';return { data: { message: '作品已提交审核',publication:{id:'publication-'+workId,workId} } }; }
    if (pathname.startsWith('/api/v1/works/') && pathname.endsWith('/unpublish')) { const workId=pathname.split('/')[4];data.details[workId].work.status='draft';return {data:{unpublished:true}}; }
    if (pathname.startsWith('/api/v1/works/') && pathname.endsWith('/characters')) {
      const c = character(3, payload()), book = data.details[pathname.split('/')[4]].book;
      book.characters.push(c); book.updatedAt = nextVersion();
      return { data: { ...c, bookUpdatedAt: book.updatedAt } };
    }
    if (pathname.startsWith('/api/v1/series/') && !pathname.endsWith('/reorder')) {
      const s = data.series.find(item => item.id === pathname.split('/').pop());
      if (!s) return { status: 404, message: '系列不存在' };
      if (method === 'PATCH') {
        const { expectedUpdatedAt, ...input } = payload();
        if (expectedUpdatedAt && expectedUpdatedAt !== s.updatedAt) return { status: 409, message: '系列版本已变化' };
        Object.assign(s, input, { updatedAt: nextVersion() }); return { data: s };
      }
      const seriesWorks = data.works.filter(item => item.seriesId === s.id);
      const order = [...new Set([...(s.workOrder || []), ...seriesWorks.map(item => item.id)])];
      return { data: { series: s, works: order.map(id => seriesWorks.find(item => item.id === id)).filter(Boolean) } };
    }
    if (pathname === '/api/v1/videos') return { data: videoDetail() };
    if (pathname === '/api/v1/cards' && method === 'POST') return { data: data.details['work-3'] };
    if (/^\/api\/v1\/cards\/[^/]+$/.test(pathname)) { if (method === 'PATCH') Object.assign(data.details['work-3'].cardSet.set, payload()); return { data: data.details['work-3'].cardSet }; }
    if (pathname.startsWith('/api/v1/cards/') && pathname.includes('/cards/')) { const c = data.details['work-3'].cardSet.cards.find(item => item.id === pathname.split('/').pop()); if (method === 'PATCH') Object.assign(c, payload()); return { data: c }; }
    if (pathname === '/api/v1/catalog/styles') return { data: [{ id: 'style-test', name: '柔光水彩', category: '插画', prompt: '柔光水彩', previewUrl: cover, tags: ['水彩'] }] };
    if (pathname === '/api/v1/catalog/voices') return { data: [{ id: 'voice-test', name: '测试温柔音色', description: '测试旁白音色', gender: '中性', age: '成人', style: '温柔', previewText: '校园里的小树长大了。', premium: false }] };
    if (pathname === '/api/v1/catalog/music') return { data: [{ id: 'music-test', title: '校园晨光', mood: '温柔', durationSeconds: 60, tags: ['自然'], copyrightStatus: 'licensed', premium: false }] };
    if (pathname === '/api/v1/catalog/card-themes') return { data: [theme()] };
    if (pathname === '/api/v1/catalog/character-motion') return { data: { actions: ['挥手', '走路'], expressions: ['微笑', '惊讶'] } };
    if (pathname === '/api/v1/characters') { if (method === 'POST') { const c = character(3, payload()); data.characters.unshift(c); return { data: c }; } return { data: data.characters }; }
    if (pathname.startsWith('/api/v1/characters/') && pathname.endsWith('/versions')) return { data: [{ id: 'character-version-test', characterId: 'character-1', version: 1, label: '初始设定', snapshot: data.characters[0], createdAt: timestamp }] };
    if (pathname === '/api/v1/media/assets') return { data: data.assets };
    if (pathname === '/api/v1/media/favorites') return { data: data.assets.filter(item => item.kind === 'image') };
    if (pathname === '/api/v1/media/uploads') { const a = asset(4, { name: '上传测试.png', mimeType: 'image/png' }); data.assets.unshift(a); return { data: a }; }
    if (pathname.startsWith('/api/v1/media/assets/') && pathname.endsWith('/favorite')) return { data: { active: true } };
    if (pathname === '/api/v1/community/favorites') return { data: [{ id: 'publication-test', workId: 'work-4', title: '校园观察分享', summary: '用心观察身边的变化', authorId: 'creator-other', authorName: '虚构创作者', coverUrl: cover, ratio: '4:3', tags: ['自然'], pageCount: 2, likeCount: 12, favoriteCount: 3, viewCount: 40, publishedAt: timestamp }] };
    if (pathname.startsWith('/api/v1/community/publications/') && pathname.endsWith('/favorite')) return { data: { active: false } };
    if (pathname === '/api/v1/tools') return { data: tools };
    if (/^\/api\/v1\/tools\/[^/]+$/.test(pathname)) return { data: tools.find(item => item.key === pathname.split('/').pop()) };
    if (pathname === '/api/v1/presets') { if (method === 'POST') { const p = { id: 'preset-created', ...payload(), official: false, createdAt: timestamp }; data.presets.unshift(p); return { data: p }; } return { data: data.presets }; }
    if (/^\/api\/v1\/presets\/[^/]+\/use$/.test(pathname)) { const preset = data.presets.find(item => item.id === pathname.split('/')[4]); if (preset) preset.lastUsedAt = timestamp; return { data: preset }; }
    if (pathname === '/api/v1/jobs/estimate') return { data: estimate({ capability: payload().capability, tool: payload().tool }) };
    if (pathname === '/api/v1/jobs') {
      const filter = url.searchParams; let items = data.jobs.filter(item => (!filter.get('status') || filter.get('status') === 'all' || item.status === filter.get('status')) && (!filter.get('capability') || filter.get('capability') === 'all' || item.capability === filter.get('capability')));
      if (filter.get('tool')) items = items.filter(item => item.input.parameters?.tool === filter.get('tool'));
      if (filter.get('requestKey')) items = items.filter(item => item.requestKey === filter.get('requestKey'));
      const page = Number(filter.get('page')) || 1, pageSize = Number(filter.get('pageSize')) || 12;
      return { data: { items: items.slice((page - 1) * pageSize, page * pageSize), total: items.length, page, pageSize } };
    }
    if (/^\/api\/v1\/jobs\/[^/]+$/.test(pathname)) return { data: data.jobs.find(item => item.id === pathname.split('/').pop()) || job(5) };
    if (pathname.endsWith('/events') && pathname.startsWith('/api/v1/jobs/')) return { status: 503, message: '测试使用轮询恢复任务状态' };
    if (pathname.endsWith('/cancel') && pathname.startsWith('/api/v1/jobs/')) { const j = data.jobs.find(item => item.id === pathname.split('/')[4]); j.status = 'canceled'; return { data: j }; }
    if (pathname.endsWith('/retry') && pathname.startsWith('/api/v1/jobs/')) { const j = job(5, { status: 'queued', progress: 0 }); data.jobs.unshift(j); return { data: j }; }
    if (pathname.endsWith('/runs') && pathname.startsWith('/api/v1/tools/')) {
      const input = payload();
      const existing = data.jobs.find(item => input.requestKey && item.requestKey === input.requestKey);
      if (existing) return { data: existing };
      const j = job(5, { status: 'running', progress: 35, requestKey: input.requestKey, input: { prompt: input.prompt, parameters: { ...input.parameters, tool: pathname.split('/')[4] } } });
      data.jobs.unshift(j); return { data: j };
    }
    if (pathname.endsWith('/generate') && pathname.startsWith('/api/v1/works/')) { const j = job(5, { status: 'queued', progress: 0 }); data.jobs.unshift(j); return { data: j }; }
    if (pathname === '/api/v1/billing') return { data: { account: data.account, plan: data.plan, subscription: data.subscription, recentLedger: data.ledger } };
    if (pathname === '/api/v1/billing/plans') return { data: [data.plan] };
    if (pathname === '/api/v1/billing/orders') { if (method === 'POST') { const o = order(2, { ...payload(), status: 'pending' }); data.orders.unshift(o); return { data: o }; } return { data: data.orders }; }
    if (/^\/api\/v1\/billing\/orders\/[^/]+$/.test(pathname)) return { data: data.orders.find(item => item.id === pathname.split('/').pop()) };
    if (/^\/api\/v1\/billing\/orders\/[^/]+\/pay$/.test(pathname)) { const item = data.orders.find(value => value.id === pathname.split('/')[5]); item.status = 'paid'; return { data: item }; }
    if (pathname === '/api/v1/billing/invoices') return { data: data.invoices };
    if (pathname === '/api/v1/billing/pricing') return { data: [{ capability: 'image', name: '图像生成', points: 2, memberPoints: 1, unit: '张' }] };
    if (pathname === '/api/v1/billing/invites') return { data: { code: 'INVITE_TEST', invitees: [{ id: 'invite-test', reward: 10, status: 'rewarded', acceptedAt: timestamp, createdAt: timestamp }], total: 1, earned: 10, rewardRule: '测试邀请规则' } };
    if (pathname === '/api/v1/billing/free-quota') return { data: { dailyPoints: 5, grantedToday: 0, remainingPoints: 5, nextGrantAt: '2099-01-07T00:00:00Z', member: true, canClaim: true } };
    if (pathname === '/api/v1/billing/point-packages') return { data: [{ id: 'points-test', name: '测试积分包', points: 100, priceCents: 1900 }] };
    if (pathname === '/api/v1/billing/ledger') return { data: data.ledger };
    unexpected.push({ method, pathname });
    return { status: 404, message: '未配置测试接口' };
  };
  const initialize = async context => context.addInitScript(({ token, refresh, otherToken }) => {
    localStorage.setItem('starpage.studio.accessToken', token);
    localStorage.setItem('starpage.studio.refreshToken', refresh);
    localStorage.setItem('starpage.admin.accessToken', otherToken);
    localStorage.setItem('starpage.orgAdmin.accessToken', otherToken);
  }, { token, refresh, otherToken: randomUUID() });
  return { data, token, refresh, failures, holds, unexpected, profile, handleAPI, initialize, key };
}

module.exports = { createFixtures, timestamp, cover, svg, clone, deferred, user, account, plan, work, bookDetail, videoDetail, cardProject, character, asset, job, estimate, tools, course, assignment, order };
