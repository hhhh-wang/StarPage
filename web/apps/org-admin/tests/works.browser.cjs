const test = require('node:test');
const assert = require('node:assert/strict');
const { randomUUID } = require('node:crypto');
const { openApp } = require('./browser-helper.cjs');

const svg = '<svg xmlns="http://www.w3.org/2000/svg" width="720" height="480" viewBox="0 0 720 480"><rect width="720" height="480" fill="#e2f0e8"/><path d="M0 360Q180 220 360 330T720 260V480H0Z" fill="#bfd9c9"/><circle cx="540" cy="110" r="54" fill="#ead1a2"/><path d="M180 340V170M180 245L125 205M180 210L235 160" stroke="#537761" stroke-width="18" stroke-linecap="round"/></svg>';
const cover = 'data:image/svg+xml,' + encodeURIComponent(svg);
const organization = () => ({ id: 'org-test', name: '测试学校创作中心', code: 'ORG_TEST', status: 'active', brandColor: '#2e6b56', quotaPoints: 20000, usedPoints: 1250 });
const administrator = (role = 'org_admin') => ({ id: 'principal-test', organizationId: 'org-test', displayName: '测试管理者', role, status: 'active' });
const work = (index = 1, extra = {}) => ({ id: 'work-' + index, ownerId: 'student-' + index, ownerName: '测试创作者 ' + index, type: index === 2 ? 'video' : index === 3 ? 'card' : 'book', title: '校园观察 ' + index, coverUrl: cover, style: '水彩', ratio: '4:3', ageRange: '6-8', status: index % 3 ? 'draft' : 'published', pageCount: 2, likeCount: index, viewCount: index * 3, updatedAt: '2026-01-07T08:00:00Z', ...extra });
const feature = (index = 1, extra = {}) => ({ work: work(index), featured: { workId: 'work-' + index, organizationId: 'org-test', note: '自然观察课程推荐 ' + index, sort: index - 1, featuredAt: '2026-01-07T08:00:00Z', ...extra } });
const exhibition = (index = 1, extra = {}) => ({ id: 'exhibition-' + index, organizationId: 'org-test', title: '校园成长联展 ' + index, description: '一起分享校园创作成果', coverUrl: '/uploads/org-works-cover.svg', workIds: ['work-1', 'work-2', 'work-3'], startAt: '2026-01-07T08:12:33.123456789Z', endAt: '2026-01-09T08:24:12.234567891Z', status: 'draft', sort: index - 1, createdBy: '测试管理员', createdAt: '2026-01-07T00:00:00Z', updatedAt: '2026-01-07T09:12:13.123456789Z', ...extra });
const asset = (index = 1, extra = {}) => ({ id: 'asset-' + index, ownerId: 'student-' + index, ownerName: '测试创作者 ' + index, organizationId: 'org-test', name: '教学素材 ' + index, url: cover, kind: 'image', mimeType: 'image/svg+xml', status: 'ready', size: 1024, createdAt: '2026-01-07T00:00:00Z', ...extra });
const object = (id, type, zIndex, props = {}, extra = {}) => ({ id, type, x: 120, y: 150, width: 800, height: 160, rotation: 0, zIndex, visible: true, name: id, props, ...extra });
const bookPreview = () => ({ work: work(1), document: { schemaVersion: 1, workId: 'work-1', revision: 3, updatedAt: '2026-01-07T00:00:00Z', meta: { title: '校园观察 1', author: '测试创作者 1', ratio: '4:3' }, pages: [
  { id: 'page-one', index: 0, kind: 'page', ratio: '4:3', background: '', backgroundColor: '#ffffff', narration: '校园里的小树长高了。', objects: [object('caption', 'text', 4, { text: 'Field notes', fontFamily: 'Times New Roman', fontSize: 72, color: '#234536' }), object('hidden-caption', 'text', 0, { text: 'Hidden answer' }, { visible: false }), object('rectangle', 'rect', 1, { fill: '#E2F0E8', borderRadius: 20 }, { y: 350, width: 350, height: 220 }), object('photo', 'image', 2, { src: cover }, { x: 600, y: 350, width: 350, height: 220 }), object('star', 'icon', 3, { glyph: '✦', size: 70, color: '#A77734' }, { x: 1050, y: 80, width: 80, height: 100 })] },
  { id: 'page-two', index: 1, kind: 'page', ratio: '3:4', background: '', backgroundColor: '#fff8ef', narration: '我们给树苗浇水，并记下它的变化。', objects: [object('page-two-caption', 'text', 1, { text: 'Growing together', fontFamily: 'Times New Roman', fontSize: 60 })] },
] } });
const videoPreview = () => ({ work: work(2), video: { workId: 'work-2', ratio: '16:9', summary: '一段真实保存的校园观察视频', script: '第一幕，走进校园。第二幕，观察自然。', moral: '用心观察身边的变化', duration: 12, shots: [{ id: 'shot-one', index: 0, title: '早晨的校园', narration: '阳光照在小树上。', visual: '清晨校道上的小树', imageUrl: cover, duration: 12, subtitle: '一起记录校园', transition: 'fade', transitionDuration: 0.5 }] } });
const cardPreview = () => ({ work: work(3), cardSet: { set: { id: 'set-one', workId: 'work-3', name: '校园自然卡组', description: '认识身边的植物' }, theme: { name: '自然观察', description: '用卡牌记录校园物种' }, cards: [{ id: 'card-one', setId: 'set-one', index: 0, type: 'role', name: '观察小树', title: '校园守护者', rarity: '普通', role: '守护', cost: 0, attack: 2, health: 5, element: '木', skillName: '成长', skillDescription: '一起守护校园植物。', backstory: '从校园里的一颗种子开始。', imageUrl: cover, backColor: '#E2F0E8', backText: '记下你观察到的植物变化。', status: 'ready' }] } });
const clone = value => JSON.parse(JSON.stringify(value));
const deferred = () => { let resolve; const promise = new Promise(done => { resolve = done; }); return { promise, resolve }; };
async function prepare(t, handleAPI, scenario) {
  const token = randomUUID();
  const app = await openApp(t, async (request, url) => {
    if (url.pathname === '/api/org/v1/auth/me') { assert.equal(request.headers().authorization, 'Bearer ' + token); return { data: { admin: administrator(scenario.role || 'org_admin'), organization: organization(), permissions: scenario.permissions || ['works.read', 'works.write', 'dashboard.read'] } }; }
    if (url.pathname === '/api/v1/public/config') return { data: { environment: 'test' } };
    return handleAPI(request, url);
  });
  await app.context.route('**/uploads/org-works-cover.svg', route => route.fulfill({ status: 200, contentType: 'image/svg+xml', body: svg }));
  await app.context.addInitScript(token => localStorage.setItem('starpage.orgAdmin.accessToken', token), token);
  return app;
}
async function assertUIFonts(page, selector) {
  const small = await page.locator(selector).evaluate(root => [...root.querySelectorAll('*')].filter(element => element.getClientRects().length && !element.closest('.works-book-canvas') && [...element.childNodes].some(node => node.nodeType === Node.TEXT_NODE && node.textContent.trim())).map(element => ({ text: element.textContent.trim().slice(0, 60), size: parseFloat(getComputedStyle(element).fontSize) })).filter(item => item.size < 14));
  assert.deepEqual(small, [], '作品页出现小于14px的界面文字');
  assert.equal((await page.locator('body').innerText()).includes('绘本'), false, '作品页界面文案必须使用星页');
  assert.equal(await page.locator('[aria-label*="绘本"]').count(), 0, '作品页无障碍标签必须使用星页');
}

test('作品构建：四分区独立恢复、搜索分页、四档布局、微软雅黑与键盘', { timeout: 60000 }, async t => {
  const scenario = { assetFailure: true, featuredFailure: true, worksFailure: false };
  const data = { works: Array.from({ length: 25 }, (_, i) => work(i + 1)), featured: Array.from({ length: 12 }, (_, i) => feature(i + 1)), exhibitions: Array.from({ length: 8 }, (_, i) => exhibition(i + 1)), assets: Array.from({ length: 17 }, (_, i) => asset(i + 1)) };
  const app = await prepare(t, async (request, url) => {
    if (url.pathname === '/api/org/v1/works') return scenario.worksFailure ? { status: 503, message: '成员作品暂时不可读' } : { data: data.works };
    if (url.pathname === '/api/org/v1/works/featured') return scenario.featuredFailure ? { status: 503, message: '推荐暂时不可读' } : { data: data.featured };
    if (url.pathname === '/api/org/v1/exhibitions') return { data: data.exhibitions };
    if (url.pathname === '/api/org/v1/assets') return scenario.assetFailure ? { status: 503, message: '教学素材暂时不可读' } : { data: data.assets };
    return { status: 404 };
  }, scenario);
  const { page } = app;
  await page.goto('http://starpage.test/works'); await page.locator('.works-card').first().waitFor();
  assert.equal(await page.locator('.works-card').count(), 12); await app.checkFonts(['.works-page-head h2', '.works-card-copy h4', '.works-overview strong']);
  await assertUIFonts(page, '.org-works-view'); await app.capture('org-works-desktop'); await app.widths('/works'); await app.capture('org-works-mobile');
  await page.setViewportSize({ width: 1440, height: 900 });
  const worksReads = app.requests.filter(request => request.pathname === '/api/org/v1/works').length;
  await page.getByRole('tab', { name: /^校内推荐/ }).click(); await page.getByRole('button', { name: '重新读取校内推荐', exact: true }).waitFor(); assert.equal(await page.getByRole('heading', { name: '暂无校内推荐', exact: true }).count(), 0);
  scenario.featuredFailure = false; await page.getByRole('button', { name: '重新读取校内推荐', exact: true }).click(); await page.locator('.works-featured-row').first().waitFor(); assert.equal(await page.locator('.works-featured-row').count(), 10);
  assert.equal(app.requests.filter(request => request.pathname === '/api/org/v1/works').length, worksReads);
  await page.getByRole('navigation', { name: '推荐分页', exact: true }).getByRole('button', { name: '下一页', exact: true }).click(); await page.getByRole('heading', { name: '校园观察 12', exact: true }).waitFor();
  await page.getByRole('searchbox', { name: '搜索校内推荐', exact: true }).fill('推荐 11'); await page.getByRole('heading', { name: '校园观察 11', exact: true }).waitFor(); assert.equal(await page.getByRole('navigation', { name: '推荐分页', exact: true }).count(), 0);
  await page.getByRole('tab', { name: /^跨班展映/ }).click(); assert.equal(await page.locator('.works-exhibition-card').count(), 6); await page.getByRole('searchbox', { name: '搜索跨班展映', exact: true }).fill('联展 8'); await page.getByRole('heading', { name: '校园成长联展 8', exact: true }).waitFor();
  await app.widths('/works exhibitions'); await app.capture('org-works-exhibitions-mobile');
  await page.getByRole('tab', { name: /^教学素材/ }).click(); await page.getByRole('button', { name: '重新读取教学素材', exact: true }).waitFor(); scenario.assetFailure = false; await page.getByRole('button', { name: '重新读取教学素材', exact: true }).click(); await page.locator('.works-card').first().waitFor();
  await page.getByRole('searchbox', { name: '搜索教学素材', exact: true }).fill('素材 17'); await page.getByRole('heading', { name: '教学素材 17', exact: true }).waitFor(); await page.getByRole('button', { name: '打开素材', exact: true }).click();
  const assetDialog = page.getByRole('dialog', { name: '教学素材 17', exact: true }); await assetDialog.waitFor(); await app.widths('/works asset preview', assetDialog); await assertUIFonts(page, 'dialog[open]'); await page.keyboard.press('Escape'); await assetDialog.waitFor({ state: 'hidden' });
  await page.setViewportSize({ width: 1440, height: 900 }); await page.getByRole('tab', { name: /^作品 / }).click();
  await page.getByRole('navigation', { name: '作品分页', exact: true }).getByRole('button', { name: '下一页', exact: true }).click(); await page.getByRole('heading', { name: '校园观察 13', exact: true }).waitFor();
  await page.getByRole('searchbox', { name: '搜索作品或创作者', exact: true }).fill('校园观察 25'); await page.getByRole('heading', { name: '校园观察 25', exact: true }).waitFor(); assert.equal(await page.locator('.works-card').count(), 1);
  scenario.worksFailure = true; await page.getByRole('button', { name: '刷新当前分区', exact: true }).click(); await page.getByRole('button', { name: '重新读取作品', exact: true }).waitFor(); assert.equal(await page.getByRole('heading', { name: '校园观察 25', exact: true }).count(), 1); assert.equal(await page.getByRole('searchbox', { name: '搜索作品或创作者', exact: true }).inputValue(), '校园观察 25');
  scenario.worksFailure = false; await page.getByRole('button', { name: '重新读取作品', exact: true }).click(); await page.getByRole('button', { name: '重新读取作品', exact: true }).waitFor({ state: 'hidden' });
  await page.getByRole('searchbox', { name: '搜索作品或创作者', exact: true }).fill('没有这个作品'); await page.getByRole('heading', { name: '没有符合筛选的作品', exact: true }).waitFor(); await page.getByRole('button', { name: '清除作品筛选', exact: true }).click();
  await page.getByRole('tab', { name: /^作品 / }).focus(); await page.keyboard.press('End'); assert.equal(await page.getByRole('tab', { name: /^教学素材/ }).getAttribute('aria-selected'), 'true'); await page.keyboard.press('Home'); assert.equal(await page.getByRole('tab', { name: /^作品 / }).getAttribute('aria-selected'), 'true');
  app.finish();
});

test('作品构建：推荐忙碌确认、未保存保护、未知创建核对、展映冲突与删除', { timeout: 60000 }, async t => {
  const scenario = { featureSlow: false, createUnknown: false, updateUnknown: false, patchConflict: false, deleteUnknown: false, operationReads: 0 };
  const data = { works: Array.from({ length: 25 }, (_, i) => work(i + 1)), featured: [feature(1)], exhibitions: [exhibition(1)], assets: [] };
  const commands = new Map(), visibleCommands = new Set(), featureSending = deferred(); let featurePosts = 0, exhibitionPosts = 0, exhibitionPatches = 0, deletes = 0, createdInput, patchInput, deleteInput;
  const app = await prepare(t, async (request, url) => {
    if (url.pathname === '/api/org/v1/works') return { data: data.works };
    if (url.pathname === '/api/org/v1/works/featured') return { data: data.featured };
    if (url.pathname === '/api/org/v1/assets') return { data: data.assets };
    if (url.pathname === '/api/org/v1/exhibitions' && request.method() === 'GET') return { data: data.exhibitions };
    if (/\/works\/work-\d+\/feature$/.test(url.pathname) && request.method() === 'POST') {
      featurePosts++; const index = Number(url.pathname.match(/work-(\d+)/)[1]), input = request.postDataJSON(), row = feature(index, { ...input, featuredAt: '2026-01-08T08:00:00Z' });
      if (scenario.featureSlow) await featureSending.promise;
      data.featured = [...data.featured.filter(item => item.work.id !== row.work.id), row]; return { data: row.featured };
    }
    if (/\/works\/work-\d+\/feature$/.test(url.pathname) && request.method() === 'DELETE') { deletes++; data.featured = data.featured.filter(item => !url.pathname.includes(item.work.id + '/feature')); return { data: { deleted: true } }; }
    if (url.pathname === '/api/org/v1/exhibitions' && request.method() === 'POST') {
      exhibitionPosts++; createdInput = request.postDataJSON(); assert.match(createdInput.requestKey, /^[\da-f-]{36}$/);
      const created = exhibition(2, { ...createdInput, coverUrl: createdInput.coverUrl || cover, updatedAt: '2026-01-08T09:12:13.234567891Z' }); data.exhibitions = [...data.exhibitions, created];
      commands.set(createdInput.requestKey, { kind: 'exhibition.create', requestKey: createdInput.requestKey, organizationId: 'org-test', exhibitionId: created.id, exhibition: created, deleted: false, createdAt: '2026-01-08T09:00:00Z', updatedAt: created.updatedAt, legacy: true });
      return scenario.createUnknown ? { status: 503, code: 1504, message: '创建响应暂未确认' } : { data: created };
    }
    if (url.pathname === '/api/org/v1/exhibitions/exhibition-1' && request.method() === 'PATCH') {
      patchInput = request.postDataJSON(); if (scenario.patchConflict) { scenario.patchConflict = false; data.exhibitions = data.exhibitions.map(item => item.id === 'exhibition-1' ? { ...item, title: '最新展映标题', description: '其他管理员的最新简介', updatedAt: '2026-01-10T09:00:00.234567891Z' } : item); return { status: 409, message: '展映已被修改，请核对' }; }
      assert.equal(patchInput.expectedUpdatedAt, data.exhibitions.find(item => item.id === 'exhibition-1').updatedAt);
      exhibitionPatches++;
      const updated = exhibition(1, { ...patchInput, updatedAt: '2026-01-11T09:00:00.234567891Z' }); data.exhibitions = data.exhibitions.map(item => item.id === updated.id ? updated : item);
      commands.set(patchInput.requestKey, { kind: 'exhibition.update', requestKey: patchInput.requestKey, organizationId: 'org-test', exhibitionId: updated.id, exhibition: updated, deleted: false, createdAt: '2026-01-07T00:00:00Z', updatedAt: updated.updatedAt });
      return scenario.updateUnknown ? { status: 503, code: 1504, message: '更新响应暂未确认' } : { data: updated };
    }
    if (url.pathname === '/api/org/v1/exhibitions/exhibition-2' && request.method() === 'DELETE') {
      deletes++; deleteInput = request.postDataJSON(); data.exhibitions = data.exhibitions.filter(item => item.id !== 'exhibition-2');
      commands.set(deleteInput.requestKey, { kind: 'exhibition.delete', requestKey: deleteInput.requestKey, organizationId: 'org-test', exhibitionId: 'exhibition-2', deleted: true, createdAt: '2026-01-12T09:00:00Z', updatedAt: '2026-01-12T09:00:00Z' });
      return scenario.deleteUnknown ? { status: 503, code: 1504, message: '删除响应暂未确认' } : { data: { deleted: true } };
    }
    if (url.pathname.startsWith('/api/org/v1/exhibition-commands/')) {
      const key = decodeURIComponent(url.pathname.slice('/api/org/v1/exhibition-commands/'.length));
      return visibleCommands.has(key) ? { data: commands.get(key) } : { status: 404, code: 1404, message: '本次操作记录尚未可读' };
    }
    if (url.pathname.startsWith('/api/org/v1/operations/')) {
      scenario.operationReads++;
      return { status: 500, message: '展映恢复不得读取通用操作记录' };
    }
    return { status: 404 };
  }, scenario);
  const { page } = app; await page.goto('http://starpage.test/works'); await page.locator('.works-card').first().waitFor();
  const secondCard = page.locator('.works-card').filter({ has: page.getByRole('heading', { name: '校园观察 2', exact: true }) }); await secondCard.getByRole('button', { name: '推荐作品', exact: true }).click();
  const featureDialog = page.getByRole('dialog', { name: '推荐校内作品', exact: true }); await featureDialog.waitFor(); await featureDialog.getByLabel(/^推荐语/).fill('尚未保存的推荐理由');
  await page.keyboard.press('Escape'); const discard = page.getByRole('dialog', { name: '放弃未保存的修改？', exact: true }); await discard.waitFor(); await discard.getByRole('button', { name: '继续编辑', exact: true }).click(); assert.equal(await featureDialog.getByLabel(/^推荐语/).inputValue(), '尚未保存的推荐理由');
  await app.widths('/works feature form', featureDialog); await app.checkFonts(['dialog[open] .org-field span']); await assertUIFonts(page, 'dialog[open]');
  await page.setViewportSize({ width: 1440, height: 900 }); scenario.featureSlow = true; await featureDialog.getByLabel(/^推荐展示顺序/).fill('0'); await featureDialog.getByRole('button', { name: '保存推荐', exact: true }).click();
  await featureDialog.getByRole('button', { name: '保存中…', exact: true }).waitFor(); assert.equal(await featureDialog.getByRole('button', { name: '关闭对话框', exact: true }).isDisabled(), true); assert.equal(await featureDialog.getByLabel(/^推荐语/).isDisabled(), true);
  await page.keyboard.press('Escape'); assert.equal(await featureDialog.isVisible(), true); await featureDialog.getByRole('button', { name: '保存中…', exact: true }).dispatchEvent('click'); assert.equal(featurePosts, 1);
  featureSending.resolve(); await featureDialog.waitFor({ state: 'hidden' }); await page.locator('.works-success').getByText('校内推荐已保存。', { exact: true }).waitFor();
  await page.getByRole('tab', { name: /^校内推荐/ }).click(); const row = page.locator('.works-featured-row').filter({ has: page.getByRole('heading', { name: '校园观察 2', exact: true }) }); await row.getByRole('button', { name: '取消推荐', exact: true }).click();
  const removal = page.getByRole('dialog', { name: '取消校内推荐？', exact: true }); await removal.waitFor(); await app.widths('/works remove feature', removal); await page.setViewportSize({ width: 1440, height: 900 }); await removal.getByRole('button', { name: '确认取消推荐', exact: true }).click(); await removal.waitFor({ state: 'hidden' }); assert.equal(deletes, 1);
  scenario.createUnknown = true; await page.getByRole('button', { name: '新建展映', exact: true }).click(); const create = page.getByRole('dialog', { name: '新建校内展映', exact: true }); await create.waitFor();
  await create.getByLabel(/^展映标题/).fill('新的校园联展'); await create.getByLabel(/^展映简介/).fill('多页选择校内创作'); await create.getByRole('searchbox', { name: '搜索参展作品', exact: true }).fill('校园观察 1'); await create.getByRole('checkbox').first().check();
  await create.getByRole('searchbox', { name: '搜索参展作品', exact: true }).fill(''); await create.getByRole('navigation', { name: '参展作品分页', exact: true }).getByRole('button', { name: '下一页', exact: true }).click(); await create.locator('.works-picker-list').getByText('校园观察 11', { exact: true }).waitFor(); await create.getByRole('checkbox').first().check();
  assert.equal(await create.getByRole('list', { name: '已选参展作品', exact: true }).locator('li').count(), 2); await create.getByRole('searchbox', { name: '搜索参展作品', exact: true }).fill('校园观察 25'); await create.locator('.works-picker-list').getByText('校园观察 25', { exact: true }).waitFor(); assert.equal(await create.getByRole('list', { name: '已选参展作品', exact: true }).locator('li').count(), 2);
  await app.widths('/works exhibition form', create); await assertUIFonts(page, 'dialog[open]'); await app.capture('org-works-exhibition-form-mobile'); await page.setViewportSize({ width: 1440, height: 900 });
  await create.getByRole('button', { name: '保存展映', exact: true }).click(); await create.getByRole('button', { name: '查询展映保存结果', exact: true }).waitFor(); assert.equal(exhibitionPosts, 1); assert.equal(await create.getByLabel(/^展映标题/).isDisabled(), true); assert.equal(await create.getByRole('button', { name: '保存展映', exact: true }).count(), 0);
  await create.getByText(/当前查询返回 404/).waitFor(); await create.getByRole('button', { name: '人工结束未知状态', exact: true }).click();
  const manualExit = page.getByRole('dialog', { name: '人工结束未知状态？', exact: true }); await manualExit.waitFor(); await manualExit.getByText('404 不能证明操作没有写入。', { exact: true }).waitFor();
  await app.widths('/works unknown exit', manualExit); await page.setViewportSize({ width: 1440, height: 900 });
  await manualExit.getByRole('button', { name: '继续核对', exact: true }).click(); await manualExit.waitFor({ state: 'hidden' });
  await create.getByRole('button', { name: '查询展映保存结果', exact: true }).click(); await create.getByRole('button', { name: '查询展映保存结果', exact: true }).waitFor(); assert.equal(exhibitionPosts, 1); assert.equal(await create.getByLabel(/^展映标题/).inputValue(), '新的校园联展');
  visibleCommands.add(createdInput.requestKey); await create.getByRole('button', { name: '查询展映保存结果', exact: true }).click(); await create.waitFor({ state: 'hidden' });
  await page.locator('.works-success').getByText('已读取旧展映创建回执的当前权威记录，未重复提交。', { exact: true }).waitFor();
  assert.equal(exhibitionPosts, 1); assert.equal(scenario.operationReads, 0, '展映恢复必须使用强类型命令回执入口');
  await page.getByRole('tab', { name: /^跨班展映/ }).click(); const originalRow = page.locator('.works-exhibition-card').filter({ has: page.getByRole('heading', { name: '校园成长联展 1', exact: true }) }); await originalRow.getByRole('button', { name: '编辑', exact: true }).click();
  const edit = page.getByRole('dialog', { name: '编辑校内展映', exact: true }); await edit.waitFor(); await edit.getByLabel(/^展映标题/).fill('未保存的本地展映标题');
  scenario.patchConflict = true; await edit.getByRole('button', { name: '保存展映', exact: true }).click(); await edit.getByRole('heading', { name: '展映版本已变化', exact: true }).waitFor(); assert.equal(await edit.getByLabel(/^展映标题/).inputValue(), '未保存的本地展映标题'); assert.equal(patchInput.expectedUpdatedAt, '2026-01-07T09:12:13.123456789Z'); assert.equal(patchInput.startAt, '2026-01-07T08:12:33.123456789Z');
  await edit.getByRole('button', { name: '重新载入最新版本', exact: true }).click(); await discard.waitFor(); await discard.getByRole('button', { name: '使用最新记录', exact: true }).click(); assert.equal(await edit.getByLabel(/^展映标题/).inputValue(), '最新展映标题'); await edit.getByLabel(/^展映简介/).fill('核对后新的展映简介');
  scenario.updateUnknown = true; await edit.getByRole('button', { name: '保存展映', exact: true }).click(); await edit.getByRole('button', { name: '查询展映保存结果', exact: true }).waitFor();
  const updateKey = patchInput.requestKey; assert.equal(patchInput.expectedUpdatedAt, '2026-01-10T09:00:00.234567891Z'); assert.equal(exhibitionPatches, 1);
  visibleCommands.add(updateKey); await edit.getByRole('button', { name: '查询展映保存结果', exact: true }).click(); await edit.waitFor({ state: 'hidden' });
  assert.equal(exhibitionPatches, 1); assert.equal(scenario.operationReads, 0);
  scenario.updateUnknown = false; scenario.deleteUnknown = true;
  const createdRow = page.locator('.works-exhibition-card').filter({ has: page.getByRole('heading', { name: '新的校园联展', exact: true }) }); await createdRow.getByRole('button', { name: '删除', exact: true }).click();
  const deleteDialog = page.getByRole('dialog', { name: '删除校内展映？', exact: true }); await deleteDialog.waitFor(); await deleteDialog.getByRole('button', { name: '确认删除展映', exact: true }).click(); await deleteDialog.getByRole('button', { name: '查询当前状态', exact: true }).waitFor();
  await deleteDialog.getByRole('button', { name: '查询当前状态', exact: true }).click(); await deleteDialog.getByText(/当前查询返回 404/).waitFor();
  await deleteDialog.getByRole('button', { name: '人工结束未知状态', exact: true }).click(); await manualExit.waitFor();
  const deletesBeforeManualExit = deletes; await manualExit.getByRole('button', { name: '我已核对，结束本地未知状态', exact: true }).click(); await manualExit.waitFor({ state: 'hidden' });
  assert.equal(deletes, deletesBeforeManualExit); assert.equal(await deleteDialog.getByRole('button', { name: '确认删除展映', exact: true }).isEnabled(), true);
  await deleteDialog.getByRole('button', { name: '取消', exact: true }).click(); await deleteDialog.waitFor({ state: 'hidden' });
  assert.equal(data.works.length, 25); assert.equal(scenario.operationReads, 0);
  app.finish();
});

test('作品构建：真实星页/视频/卡牌预览、迟到隔离、媒体失败重试与教师边界', { timeout: 60000 }, async t => {
  const scenario = { previewFailure: true, mediaFailure: true, delayed: false, role: 'org_admin', permissions: ['works.read', 'works.write', 'dashboard.read'] }, delayed = deferred();
  let mediaAttempts = 0;
  const app = await prepare(t, async (request, url) => {
    const teacher = scenario.role === 'teacher';
    if (url.pathname === '/api/org/v1/works') return { data: teacher ? [work(1)] : [work(1), work(2), work(3)] };
    if (url.pathname === '/api/org/v1/works/featured') return { data: teacher ? [feature(1)] : [feature(1), feature(2)] };
    if (url.pathname === '/api/org/v1/exhibitions') return { data: [exhibition(1, { workIds: teacher ? ['work-1'] : ['work-1', 'work-2', 'work-3'] })] };
    if (url.pathname === '/api/org/v1/assets') return { data: teacher ? [asset(1)] : [asset(1), asset(2)] };
    if (url.pathname === '/api/org/v1/works/work-1/preview') { if (scenario.delayed) await delayed.promise; const detail = bookPreview(); detail.document.pages[0].background = '/uploads/media-retry.svg'; return scenario.previewFailure ? { status: 503, message: '作品内容暂时不可读' } : { data: detail }; }
    if (url.pathname === '/api/org/v1/works/work-2/preview') return teacher ? { status: 404 } : { data: videoPreview() };
    if (url.pathname === '/api/org/v1/works/work-3/preview') return teacher ? { status: 404 } : { data: cardPreview() };
    return { status: 404 };
  }, scenario);
  const { page, context } = app;
  await context.route('**/uploads/media-retry.svg', route => { mediaAttempts++; return route.fulfill({ status: scenario.mediaFailure ? 503 : 200, contentType: scenario.mediaFailure ? 'text/plain' : 'image/svg+xml', headers: { 'cache-control': 'no-store' }, body: scenario.mediaFailure ? 'media temporarily unavailable' : svg }); });
  await page.goto('http://starpage.test/works'); await page.locator('.works-card').first().waitFor(); await page.getByRole('button', { name: '预览《校园观察 1》', exact: true }).click();
  const dialog = page.getByRole('dialog', { name: '作品预览', exact: true }); await dialog.waitFor(); await dialog.getByRole('button', { name: '重新读取作品预览', exact: true }).waitFor(); scenario.previewFailure = false; await dialog.getByRole('button', { name: '重新读取作品预览', exact: true }).click(); await dialog.locator('.works-book-text').getByText('Field notes', { exact: true }).waitFor();
  await dialog.getByRole('button', { name: '重新读取本页媒体', exact: true }).waitFor(); scenario.mediaFailure = false; await dialog.getByRole('button', { name: '重新读取本页媒体', exact: true }).click(); await dialog.getByRole('button', { name: '重新读取本页媒体', exact: true }).waitFor({ state: 'hidden' }); assert.ok(mediaAttempts >= 2);
  assert.equal(await dialog.locator('.works-book-object').count(), 4); assert.equal((await dialog.innerText()).includes('Hidden answer'), false); assert.match(await dialog.locator('.works-book-text').evaluate(element => getComputedStyle(element).fontFamily), /Times New Roman/);
  await app.checkFonts(['dialog[open] .works-preview-heading h3', 'dialog[open] .works-preview-narration h4']); await assertUIFonts(page, 'dialog[open]'); await app.capture('org-works-book-preview-desktop'); await app.widths('/works book preview', dialog); await app.capture('org-works-book-preview-mobile');
  await dialog.getByRole('navigation', { name: '星页翻页', exact: true }).getByRole('button', { name: '下一页', exact: true }).click(); await dialog.locator('.works-book-text').getByText('Growing together', { exact: true }).waitFor(); await page.keyboard.press('Escape'); await dialog.waitFor({ state: 'hidden' }); assert.equal(context.pages().length, 1); assert.equal(app.requests.some(request => /square/.test(request.pathname)), false);
  await page.setViewportSize({ width: 1440, height: 900 }); await page.getByRole('tab', { name: /^跨班展映/ }).click(); scenario.delayed = true; await page.getByRole('button', { name: '预览整场作品', exact: true }).click(); const screening = page.getByRole('dialog', { name: '校园成长联展 1 · 展映预览', exact: true }); await screening.waitFor(); await screening.getByRole('button', { name: '下一部作品', exact: true }).click(); await screening.getByRole('heading', { name: '早晨的校园', exact: false }).waitFor(); assert.equal(await screening.getByText('阳光照在小树上。', { exact: false }).count(), 1); delayed.resolve(); await screening.getByRole('heading', { name: '校园观察 2', exact: true }).waitFor(); assert.equal(await screening.getByText('Field notes', { exact: true }).count(), 0);
  await screening.getByRole('button', { name: '下一部作品', exact: true }).click(); await screening.getByRole('heading', { name: '校园自然卡组', exact: true }).waitFor(); await screening.getByRole('heading', { name: '观察小树', exact: true }).waitFor(); await screening.getByRole('button', { name: '查看卡牌背面', exact: true }).click(); await screening.getByText('记下你观察到的植物变化。', { exact: true }).waitFor(); await app.widths('/works card preview', screening); await app.capture('org-works-card-preview-mobile'); await page.keyboard.press('Escape'); await screening.waitFor({ state: 'hidden' });
  scenario.delayed = false; scenario.role = 'teacher'; scenario.permissions = ['works.read']; app.requests.length = 0; await page.goto('http://starpage.test/works'); await page.locator('.works-card').first().waitFor(); assert.equal(await page.locator('.works-card').count(), 1); assert.equal(await page.getByRole('button', { name: '新建展映', exact: true }).count(), 0); assert.equal(await page.getByRole('button', { name: '推荐作品', exact: true }).count(), 0);
  await page.getByRole('tab', { name: /^校内推荐/ }).click(); assert.equal(await page.locator('.works-featured-row').count(), 1); assert.equal(await page.getByRole('button', { name: '取消推荐', exact: true }).count(), 0); await page.getByRole('tab', { name: /^跨班展映/ }).click(); await page.getByText('1 部可访问作品', { exact: true }).waitFor(); assert.equal(await page.getByRole('button', { name: '编辑', exact: true }).count(), 0); assert.equal(await page.getByRole('button', { name: '删除', exact: true }).count(), 0); assert.equal((await page.locator('.org-works-view').innerText()).includes('校园观察 2'), false);
  assert.equal(app.requests.some(request => request.method !== 'GET'), false); await app.widths('/works teacher'); await app.capture('org-works-teacher-mobile');
  scenario.permissions = []; app.requests.length = 0; await page.goto('http://starpage.test/works'); await page.getByRole('heading', { name: '当前账号没有可访问的机构页面', exact: true }).waitFor(); assert.equal(new URL(page.url()).pathname, '/access'); assert.equal(app.requests.some(request => /\/(works|exhibitions|assets)(\/|$)/.test(request.pathname)), false);
  app.finish();
});
