const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs/promises');
const path = require('node:path');
const { randomUUID } = require('node:crypto');
const { chromium } = require('playwright-core');

const adminID = 'content-browser-admin';
const originalTime = '2026-01-01T00:00:00.123456789Z';
const changedTime = '2026-01-01T00:00:03.123456789Z';
const work = (id = 'content-work') => ({ id, ownerId: 'fixture-author', ownerName: '测试作者', title: '待整理作品', type: 'book', status: 'draft', tags: [], style: '原风格', ageRange: '', seriesId: '', pageCount: 1, updatedAt: originalTime, createdAt: originalTime });
const series = () => ({ id: 'content-series', ownerId: 'fixture-author', title: '作者原系列', description: '服务器原说明', tags: [], status: 'draft', featured: true, sort: 9, updatedAt: originalTime, workOrder: [], workCount: 0 });

async function executable() {
  const candidates = [process.env.STARPAGE_BROWSER_EXECUTABLE];
  if (process.platform === 'win32') candidates.push(path.join(process.env.ProgramFiles || 'C:/Program Files', 'Google/Chrome/Application/chrome.exe'), path.join(process.env['ProgramFiles(x86)'] || 'C:/Program Files (x86)', 'Microsoft/Edge/Application/msedge.exe'));
  else if (process.platform === 'darwin') candidates.push('/Applications/Google Chrome.app/Contents/MacOS/Google Chrome');
  else candidates.push('/usr/bin/chromium', '/usr/bin/chromium-browser', '/usr/bin/google-chrome');
  for (const value of candidates.filter(Boolean)) if (await fs.access(value).then(() => true, () => false)) return value;
  throw new Error('未找到 Chromium/Chrome/Edge，请设置 STARPAGE_BROWSER_EXECUTABLE。');
}

async function openAdmin(t, pathname, handle, pending = []) {
  const browser = await chromium.launch({ executablePath: await executable(), headless: true });
  t.after(() => browser.close());
  const context = await browser.newContext({ viewport: { width: 1440, height: 1000 }, locale: 'zh-CN' });
  const page = await context.newPage(), errors = [];
  page.setDefaultTimeout(8000);
  page.on('pageerror', error => errors.push(error.message));
  page.on('dialog', dialog => dialog.accept());
  const dist = path.resolve(__dirname, '../dist');
  await context.route('**/*', async route => {
    const request = route.request(), url = new URL(request.url());
    if (url.origin !== 'http://starpage.test') return route.abort();
    if (url.pathname.startsWith('/api/')) {
      let response;
      if (url.pathname === '/api/admin/v1/auth/me') response = { data: { id: adminID, displayName: '内容测试运营', role: 'operator', permissions: ['*'] } };
      else if (url.pathname === '/api/v1/public/config') response = { data: { environment: 'test' } };
      else response = await handle(request, url);
      if (response?.abort) return route.abort(response.abort);
      const status = response?.status || 200;
      const body = status < 400 ? { code: 0, data: response ? response.data : [], message: 'ok', requestId: 'admin-content-browser' } : { code: response.code || 1400 + status % 100, message: response.message || '当前请求读取失败', requestId: 'admin-content-browser' };
      return route.fulfill({ status, contentType: 'application/json', headers: { 'Cache-Control': 'private, no-store' }, body: JSON.stringify(body) });
    }
    const asset = path.resolve(dist, url.pathname.startsWith('/assets/') ? url.pathname.slice(1) : 'index.html');
    if (!asset.startsWith(dist + path.sep)) return route.abort();
    return route.fulfill({ body: await fs.readFile(asset), contentType: asset.endsWith('.js') ? 'text/javascript' : asset.endsWith('.css') ? 'text/css' : 'text/html' });
  });
  await context.addInitScript(({ token, pending }) => {
    if (window.top !== window || location.origin !== 'http://starpage.test') return;
    localStorage.setItem('starpage.admin.accessToken', token);
    if (pending.length && sessionStorage.getItem('starpage.fixture.pending-seeded') !== '1') {
      for (const [key, value] of pending) sessionStorage.setItem(key, JSON.stringify(value));
      sessionStorage.setItem('starpage.fixture.pending-seeded', '1');
    }
  }, { token: randomUUID(), pending });
  await page.goto('http://starpage.test' + pathname);
  return { page, context, errors };
}

async function pendingMetadata(page) {
  return page.evaluate(() => Object.keys(sessionStorage).filter(key => key.startsWith('starpage.admin.content-operation.')).map(key => JSON.parse(sessionStorage.getItem(key))));
}

async function screenshot(page, name) {
  if (!process.env.STARPAGE_BROWSER_OUTPUT) return;
  await fs.mkdir(process.env.STARPAGE_BROWSER_OUTPUT, { recursive: true });
  await page.screenshot({ path: path.join(process.env.STARPAGE_BROWSER_OUTPUT, name + '.png') });
}

async function verifyLayout(page, context) {
  for (const width of [1440, 1024, 768, 390]) {
    await page.setViewportSize({ width, height: 1000 });
    assert.equal(await page.evaluate(() => document.documentElement.scrollWidth), width, `内容恢复界面在 ${width}px 溢出`);
  }
  await page.evaluate(() => document.fonts.ready);
  if (process.platform === 'win32') {
    const cdp = await context.newCDPSession(page);
    await cdp.send('DOM.enable'); await cdp.send('CSS.enable');
    const { root } = await cdp.send('DOM.getDocument');
    const { nodeId } = await cdp.send('DOM.querySelector', { nodeId: root.nodeId, selector: '.admin-page-head h2' });
    const result = await cdp.send('CSS.getPlatformFontsForNode', { nodeId });
    assert.ok(result.fonts.some(font => font.familyName === 'Microsoft YaHei'), '后台标题未使用微软雅黑');
    await cdp.detach();
  }
}

test('平台作品网络未送达：原查询失败不重试，GET空结果后主动同字节提交一次', { timeout: 45000 }, async t => {
  const writes = []; let current = work(), accepted = 0, queryFails = true;
  const app = await openAdmin(t, '/works', async (request, url) => {
    if (url.pathname.includes('/content-commands/')) return queryFails ? { status: 503, code: 1507, message: '原结果暂时读取失败' } : { data: null };
    if (url.pathname === '/api/admin/v1/works') return { data: [current] };
    if (url.pathname === '/api/admin/v1/series') return { data: [] };
    if (url.pathname === '/api/admin/v1/works/' + current.id && request.method() === 'GET') return { data: { work: current } };
    if (request.method() === 'PATCH') {
      writes.push(request.postData());
      if (writes.length === 1) return { abort: 'failed' };
      accepted++; const input = request.postDataJSON(); current = { ...current, tags: input.tags, style: input.style, ageRange: input.ageRange, seriesId: input.seriesId, updatedAt: changedTime };
      return { data: current };
    }
    return { data: [] };
  });
  const { page } = app;
  await page.getByRole('button', { name: '标签与分类', exact: true }).click();
  const form = page.getByRole('dialog', { name: '标签与分类', exact: true });
  await form.getByLabel('风格', { exact: true }).fill('只留本页的分类');
  await form.getByRole('checkbox').check(); await form.getByRole('button', { name: '确认执行', exact: true }).click();
  const recovery = page.getByRole('dialog', { name: '内容整理核对', exact: true }); await recovery.waitFor();
  assert.equal(writes.length, 1); assert.equal(await recovery.getByRole('button', { name: '使用原请求重试', exact: true }).count(), 0);
  await recovery.getByRole('button', { name: '查询原内容操作', exact: true }).click(); await recovery.getByText('原结果暂时读取失败', { exact: true }).waitFor();
  assert.equal(writes.length, 1); assert.equal(await recovery.getByRole('button', { name: '使用原请求重试', exact: true }).count(), 0);
  queryFails = false; await recovery.getByRole('button', { name: '查询原内容操作', exact: true }).click();
  await recovery.getByRole('button', { name: '使用原请求重试', exact: true }).waitFor();
  const metadata = await pendingMetadata(page); assert.equal(metadata.length, 1); assert.equal(metadata[0].expectedUpdatedAt, originalTime); assert.equal(JSON.stringify(metadata).includes('只留本页的分类'), false);
  await verifyLayout(page, app.context); await screenshot(page, 'phase46-admin-work-original-retry-390');
  await recovery.getByRole('button', { name: '使用原请求重试', exact: true }).click();
  await form.getByRole('button', { name: '已核对，结束操作', exact: true }).waitFor();
  assert.equal(writes.length, 2); assert.equal(writes[1], writes[0]); assert.equal(accepted, 1); assert.equal((await pendingMetadata(page)).length, 0);
  await form.getByRole('button', { name: '已核对，结束操作', exact: true }).click(); assert.deepEqual(app.errors, []);
});

test('平台系列刷新恢复：普通表单重填原资料，原key纳秒条件和false零排序保留', { timeout: 45000 }, async t => {
  const writes = []; let current = series();
  const app = await openAdmin(t, '/cms', async (request, url) => {
    if (url.pathname.includes('/content-commands/')) return { data: null };
    if (url.pathname === '/api/admin/v1/series') return { data: [{ series: current, published: 0, drafts: 0 }] };
    if (request.method() === 'PATCH') {
      writes.push(request.postData()); if (writes.length === 1) return { status: 503, code: 1504, message: '系列操作结果未确认' };
      const input = request.postDataJSON(); current = { ...current, title: input.title, description: input.description, tags: input.tags, status: input.status, featured: input.featured, sort: input.sort, updatedAt: changedTime }; return { data: current };
    }
    return { data: [] };
  });
  const { page } = app;
  await page.getByRole('navigation', { name: 'CMS 分区' }).getByRole('button', { name: '系列', exact: true }).click();
  await page.getByRole('button', { name: '编辑内容', exact: true }).click();
  const fill = async form => {
    await form.getByLabel('系列标题', { exact: true }).fill('用户重填的原系列');
    await form.getByLabel('系列说明', { exact: true }).fill('仅在本页重新填写的说明');
    await form.getByLabel(/^标签，用逗号/).fill('阅读');
    await form.getByLabel('系列状态', { exact: true }).selectOption('published');
    await form.getByLabel('推荐系列', { exact: true }).selectOption('false');
    await form.getByLabel(/^排序/).fill('0'); await form.getByRole('checkbox').check();
  };
  await fill(page.getByRole('dialog', { name: '编辑系列', exact: true }));
  await page.getByRole('dialog', { name: '编辑系列', exact: true }).getByRole('button', { name: '确认提交', exact: true }).click();
  await page.getByRole('dialog', { name: '系列整理核对', exact: true }).waitFor();
  assert.equal(writes.length, 1); assert.equal(JSON.stringify(await pendingMetadata(page)).includes('仅在本页重新填写的说明'), false);
  await page.reload();
  const recovery = page.getByRole('dialog', { name: '系列整理核对', exact: true }); await recovery.waitFor();
  assert.equal(writes.length, 1); assert.equal(await recovery.getByRole('button', { name: '使用原请求重试', exact: true }).count(), 0);
  await recovery.getByRole('button', { name: '查询原内容操作', exact: true }).click();
  await recovery.getByRole('button', { name: '重新填写原资料', exact: true }).click();
  const form = page.getByRole('dialog', { name: '重新填写原系列资料', exact: true }); await form.waitFor();
  assert.equal(await form.getByLabel('系列标题', { exact: true }).inputValue(), '作者原系列');
  await fill(form); await verifyLayout(page, app.context); await screenshot(page, 'phase46-admin-series-reentry-390');
  await form.getByRole('button', { name: '使用重填资料重试原操作', exact: true }).click(); await form.waitFor({ state: 'hidden' });
  assert.equal(writes.length, 2); assert.equal(writes[1], writes[0]); const retried = JSON.parse(writes[1]); assert.equal(retried.expectedUpdatedAt, originalTime); assert.equal(retried.featured, false); assert.equal(retried.sort, 0); assert.equal((await pendingMetadata(page)).length, 0); assert.deepEqual(app.errors, []);
});

test('平台回收站原请求：恢复始终草稿，彻底删除重试仍需标题和二次确认', { timeout: 45000 }, async t => {
  let restored = { ...work('restore-work'), title: '待恢复的测试作品', deletedAt: originalTime };
  let purged = { ...work('purge-work'), title: '待彻底删除的测试作品', deletedAt: originalTime };
  const restoreWrites = [], purgeWrites = []; let purges = 0;
  const app = await openAdmin(t, '/works', async (request, url) => {
    if (url.pathname.includes('/content-commands/')) return { data: null };
    if (url.pathname === '/api/admin/v1/works') return { data: restored.deletedAt ? [] : [restored] };
    if (url.pathname === '/api/admin/v1/works/trash') return { data: [restored.deletedAt && restored, purged].filter(Boolean) };
    if (request.method() === 'GET' && url.pathname === '/api/admin/v1/works/' + restored.id) return { data: { work: restored } };
    if (request.method() === 'GET' && url.pathname === '/api/admin/v1/works/purge-work') return purged ? { data: { work: purged } } : { status: 404 };
    if (request.method() === 'POST' && url.pathname.endsWith('/trash/restore')) {
      restoreWrites.push(request.postData()); if (restoreWrites.length === 1) return { abort: 'failed' };
      restored = { ...restored, status: 'draft', deletedAt: undefined, publishedAt: undefined, updatedAt: changedTime }; return { data: restored };
    }
    if (request.method() === 'DELETE' && url.pathname.endsWith('/trash')) {
      purgeWrites.push(request.postData()); if (purgeWrites.length === 1) return { status: 503, code: 1504, message: '删除结果未确认' };
      purged = null; purges++; return { data: { purged: true } };
    }
    return { data: [] };
  });
  const { page } = app;
  await page.getByRole('button', { name: '回收站', exact: true }).click();
  await page.getByRole('row').filter({ hasText: restored.title }).getByRole('button', { name: '恢复草稿', exact: true }).click();
  const restoreForm = page.getByRole('dialog', { name: '从回收站恢复', exact: true });
  await restoreForm.getByRole('checkbox').check(); await restoreForm.getByRole('button', { name: '确认执行', exact: true }).click();
  const recovery = page.getByRole('dialog', { name: '内容整理核对', exact: true }); await recovery.waitFor();
  await recovery.getByRole('button', { name: '查询原内容操作', exact: true }).click(); await recovery.getByRole('button', { name: '使用原请求重试', exact: true }).click();
  await restoreForm.getByRole('button', { name: '已核对，结束操作', exact: true }).waitFor();
  assert.equal(restoreWrites.length, 2); assert.equal(restoreWrites[1], restoreWrites[0]); assert.equal(restored.status, 'draft'); assert.equal(restored.publishedAt, undefined);
  await restoreForm.getByRole('button', { name: '已核对，结束操作', exact: true }).click();
  await page.getByRole('button', { name: '作品列表', exact: true }).click(); await page.getByRole('row').filter({ hasText: restored.title }).getByText('草稿', { exact: true }).waitFor();
  await page.getByRole('button', { name: '回收站', exact: true }).click();
  await page.getByRole('row').filter({ hasText: purged.title }).getByRole('button', { name: '彻底删除', exact: true }).click();
  const purgeForm = page.getByRole('dialog', { name: '彻底删除作品', exact: true });
  await purgeForm.getByLabel('输入完整作品标题', { exact: true }).fill(purged.title); await purgeForm.getByRole('checkbox').check(); await purgeForm.getByRole('button', { name: '确认执行', exact: true }).click();
  await recovery.waitFor(); await recovery.getByRole('button', { name: '查询原内容操作', exact: true }).click(); await recovery.getByRole('button', { name: '使用原请求重试', exact: true }).click();
  await purgeForm.waitFor(); assert.equal(purgeWrites.length, 1); assert.equal(await purgeForm.getByLabel('输入完整作品标题', { exact: true }).inputValue(), ''); assert.equal(await purgeForm.getByRole('checkbox').isChecked(), false);
  assert.equal(await purgeForm.getByRole('button', { name: '使用重填资料重试原操作', exact: true }).isDisabled(), true);
  await purgeForm.getByLabel('输入完整作品标题', { exact: true }).fill(purged.title); await purgeForm.getByRole('checkbox').check();
  await verifyLayout(page, app.context); await screenshot(page, 'phase46-admin-trash-confirm-390');
  await purgeForm.getByRole('button', { name: '使用重填资料重试原操作', exact: true }).click(); await purgeForm.waitFor({ state: 'hidden' });
  assert.equal(purgeWrites.length, 2); assert.equal(purgeWrites[1], purgeWrites[0]); assert.equal(purges, 1); assert.equal((await pendingMetadata(page)).length, 0); assert.deepEqual(app.errors, []);
});

test('平台重试409：原标识保留，空查询后本地放弃再由用户按当前版本提交', { timeout: 45000 }, async t => {
  let current = work(), originalQueries = 0; const writes = [];
  let releaseOriginalQuery, originalQueryArrived;
  const heldOriginalQuery = new Promise(resolve => { releaseOriginalQuery = resolve; });
  const originalQueryStarted = new Promise(resolve => { originalQueryArrived = resolve; });
  const app = await openAdmin(t, '/works', async (request, url) => {
    if (url.pathname.includes('/content-commands/')) { originalQueries++; if (originalQueries === 2) { originalQueryArrived(); await heldOriginalQuery; } return { data: null }; }
    if (url.pathname === '/api/admin/v1/works') return { data: [current] };
    if (url.pathname === '/api/admin/v1/works/' + current.id && request.method() === 'GET') return { data: { work: current } };
    if (request.method() === 'PATCH') {
      writes.push(request.postData());
      if (writes.length === 1) return { status: 503, code: 1504, message: '原分类结果未确认' };
      if (writes.length === 2) { current = { ...current, style: '服务器较新分类', updatedAt: changedTime }; return { status: 409, code: 1409, message: '原版本已变化，重试被拒绝' }; }
      current = { ...current, style: request.postDataJSON().style, updatedAt: '2026-01-01T00:00:05.123456789Z' }; return { data: current };
    }
    return { data: [] };
  });
  const { page } = app;
  await page.getByRole('button', { name: '标签与分类', exact: true }).click(); const form = page.getByRole('dialog', { name: '标签与分类', exact: true });
  await form.getByLabel('风格', { exact: true }).fill('本页待提交分类'); await form.getByRole('checkbox').check(); await form.getByRole('button', { name: '确认执行', exact: true }).click();
  const recovery = page.getByRole('dialog', { name: '内容整理核对', exact: true }); await recovery.waitFor();
  await recovery.getByRole('button', { name: '查询原内容操作', exact: true }).click(); await recovery.getByRole('button', { name: '使用原请求重试', exact: true }).click();
  await recovery.getByText('原版本已变化，重试被拒绝', { exact: true }).waitFor();
  const abandon = recovery.getByRole('button', { name: '放弃本地恢复', exact: true });
  await recovery.getByRole('button', { name: '查询原内容操作', exact: true }).waitFor();
  assert.equal(writes.length, 2); assert.equal(writes[1], writes[0]); assert.equal((await pendingMetadata(page)).length, 1); assert.equal(originalQueries, 1); assert.equal(await abandon.count(), 0);
  await recovery.getByRole('button', { name: '查询原内容操作', exact: true }).click(); await originalQueryStarted;
  assert.equal(await abandon.count(), 0); assert.equal((await pendingMetadata(page)).length, 1); assert.equal(writes.length, 2);
  releaseOriginalQuery(); await abandon.waitFor(); assert.equal(originalQueries, 2); await abandon.click();
  await form.getByRole('button', { name: '查询受影响作品', exact: true }).click(); await form.getByRole('button', { name: '保留本页资料继续编辑', exact: true }).click();
  assert.equal(writes.length, 2); assert.equal(await form.getByLabel('风格', { exact: true }).inputValue(), '本页待提交分类'); assert.equal(await form.getByRole('checkbox').isChecked(), false);
  await verifyLayout(page, app.context); await screenshot(page, 'phase46-admin-conflict-reentry-390');
  await form.getByRole('checkbox').check(); await form.getByRole('button', { name: '确认执行', exact: true }).click(); await page.getByText('操作已完成，请以当前服务器记录为准。', { exact: true }).waitFor(); await form.waitFor({ state: 'hidden' });
  assert.equal(writes.length, 3); assert.notEqual(JSON.parse(writes[2]).requestKey, JSON.parse(writes[0]).requestKey); assert.equal(JSON.parse(writes[2]).expectedUpdatedAt, changedTime); assert.equal((await pendingMetadata(page)).length, 0); assert.deepEqual(app.errors, []);
});

test('平台刷新缺失记录：原结果失败或目标403保留，GETnull加确切缺失只结束本地恢复', { timeout: 45000 }, async t => {
  const pending = [
    ['starpage.admin.content-operation.works.' + adminID, { requestKey: 'missing-work-original', operation: 'curate_work', workId: 'missing-work', expectedUpdatedAt: originalTime, fields: ['style'] }],
    ['starpage.admin.content-operation.cms-series.' + adminID, { requestKey: 'missing-series-original', operation: 'curate_series', seriesId: 'missing-series', expectedUpdatedAt: originalTime, fields: ['description'] }],
  ];
  let queryFails = true, workStatus = 403, seriesStatus = 403, writes = 0;
  const app = await openAdmin(t, '/works', async (request, url) => {
    if (request.method() !== 'GET') { writes++; return { status: 400 }; }
    if (url.pathname.includes('/content-commands/')) return queryFails ? { status: 503, code: 1507, message: '原结果读取失败' } : { data: null };
    if (url.pathname === '/api/admin/v1/works/missing-work') return { status: workStatus, message: workStatus === 403 ? '当前作品权限不足' : '当前作品不存在' };
    if (url.pathname === '/api/admin/v1/series') return seriesStatus === 200 ? { data: [] } : { status: seriesStatus, message: '当前系列权限不足' };
    return { data: [] };
  }, pending);
  const { page } = app;
  const recovery = page.getByRole('dialog', { name: '内容整理核对', exact: true }); await recovery.waitFor();
  await recovery.getByRole('button', { name: '查询原内容操作', exact: true }).click(); await recovery.getByText('原结果读取失败', { exact: true }).waitFor();
  assert.equal(await recovery.getByRole('button', { name: '重新填写原资料', exact: true }).count(), 0); assert.equal(await recovery.getByRole('button', { name: '放弃本地恢复', exact: true }).count(), 0);
  queryFails = false; await recovery.getByRole('button', { name: '查询原内容操作', exact: true }).click(); await recovery.getByRole('button', { name: '重新填写原资料', exact: true }).click();
  await recovery.getByText('当前作品权限不足', { exact: true }).waitFor(); assert.equal(await recovery.getByRole('button', { name: '放弃本地恢复', exact: true }).count(), 0); assert.equal((await pendingMetadata(page)).length, 2);
  workStatus = 404; await recovery.getByRole('button', { name: '重新填写原资料', exact: true }).click(); await recovery.getByRole('button', { name: '放弃本地恢复', exact: true }).waitFor();
  await verifyLayout(page, app.context); await screenshot(page, 'phase46-admin-missing-target-390');
  await recovery.getByRole('button', { name: '放弃本地恢复', exact: true }).click(); await recovery.waitFor({ state: 'hidden' });
  assert.equal((await pendingMetadata(page)).length, 1); assert.equal(writes, 0);
  await page.goto('http://starpage.test/cms'); const seriesRecovery = page.getByRole('dialog', { name: '系列整理核对', exact: true }); await seriesRecovery.waitFor();
  await seriesRecovery.getByRole('button', { name: '查询原内容操作', exact: true }).click(); await seriesRecovery.getByRole('button', { name: '重新填写原资料', exact: true }).click();
  await seriesRecovery.getByText('当前系列权限不足', { exact: true }).waitFor(); assert.equal(await seriesRecovery.getByRole('button', { name: '放弃本地恢复', exact: true }).count(), 0); assert.equal((await pendingMetadata(page)).length, 1);
  seriesStatus = 200; await seriesRecovery.getByRole('button', { name: '重新填写原资料', exact: true }).click(); await seriesRecovery.getByRole('button', { name: '放弃本地恢复', exact: true }).click(); await seriesRecovery.waitFor({ state: 'hidden' });
  assert.equal((await pendingMetadata(page)).length, 0); assert.equal(writes, 0); assert.deepEqual(app.errors, []);
});
