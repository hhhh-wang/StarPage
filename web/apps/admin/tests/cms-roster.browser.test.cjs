const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs/promises');
const path = require('node:path');
const { randomUUID } = require('node:crypto');
const { chromium } = require('playwright-core');

async function browserExecutable() {
  const candidates = [process.env.STARPAGE_BROWSER_EXECUTABLE];
  if (process.platform === 'win32') {
    candidates.push(path.join(process.env.ProgramFiles || 'C:/Program Files', 'Google/Chrome/Application/chrome.exe'));
    candidates.push(path.join(process.env['ProgramFiles(x86)'] || 'C:/Program Files (x86)', 'Microsoft/Edge/Application/msedge.exe'));
  } else if (process.platform === 'darwin') candidates.push('/Applications/Google Chrome.app/Contents/MacOS/Google Chrome');
  else candidates.push('/usr/bin/chromium', '/usr/bin/chromium-browser', '/usr/bin/google-chrome');
  for (const candidate of candidates.filter(Boolean)) if (await fs.access(candidate).then(() => true, () => false)) return candidate;
  throw new Error('未找到 Chromium/Chrome/Edge，请设置 STARPAGE_BROWSER_EXECUTABLE。');
}

test('CMS 名单：快照失败重试、零分版本、父级锁定、未知恢复和只读窄屏', { timeout: 60000 }, async t => {
  const browser = await chromium.launch({ executablePath: await browserExecutable(), headless: true });
  t.after(() => browser.close());
  const dist = path.resolve(__dirname, '../dist');
  const errors = [], writes = [], previewRequests = [], rosterRequests = [];
  const activity = { id: 'roster-activity-test', title: '名单与评审浏览器测试', kind: 'competition', status: 'published', capacity: 10, signupCount: 1, allowSubmissions: true, judgingCriteria: '核对参赛快照后独立评分', startAt: '2026-01-01T00:00:00Z', endAt: '2027-01-01T00:00:00Z' };
  const otherActivity = { ...activity, id: 'other-activity-test', title: '另一活动记录' };
  let signup = { id: 'signup-browser-test', activityId: activity.id, name: '测试报名记录', phone: '', contact: '', school: '测试学校', note: '报名人原说明', reviewNote: '', status: 'pending', updatedAt: '2026-01-01T00:00:00.000000001Z' };
  let submission = { id: 'submission-browser-test', activityId: activity.id, userId: 'author-browser-test', userName: '测试作者', publicationId: 'publication-exact-browser-test', workId: 'work-browser-test', title: '参赛快照测试作品', note: '作者投稿原说明', reviewNote: '已通过初审', status: 'approved', judgeCount: 1, averageScore: 0, scores: [{ judgeId: 'roster-admin-test', judgeName: '测试评委', score: 0, comment: '本人原零分', updatedAt: '2026-01-01T00:00:00Z' }], updatedAt: '2026-01-01T00:00:00.000000001Z' };
  const publication = { id: submission.publicationId, workId: submission.workId, authorId: submission.userId, authorName: submission.userName, kind: 'book', title: submission.title, revision: 7, status: 'published', pages: [{ id: 'snapshot-page-test', ratio: '4:3', background: '/test-roster-image.svg', backgroundColor: '#fff6e8', narration: '本次赛事提交的准确发布快照', objects: [{ id: 'snapshot-text-test', name: '参赛文字', type: 'text', visible: true, x: 40, y: 80, width: 800, height: 150, rotation: 0, zIndex: 1, props: { text: '准确参赛快照 · 第七版', fontSize: 48, color: '#37224d' } }] }] };
  const scenario = { previewError: true, mediaError: false, checkError: false, unknown: false, holdWrite: null, permissions: ['dashboard.view', 'cms.read', 'cms.write', 'activities.read', 'activities.review', 'works.preview', 'data.export'] };
  const createContext = async () => {
    const context = await browser.newContext({ viewport: { width: 1440, height: 1100 }, locale: 'zh-CN' });
    // 分发真实构建文件与隔离 API，不监听端口、不访问业务服务。
    await context.route('**/*', async route => {
      const request = route.request(), url = new URL(request.url()), pathname = url.pathname;
      if (pathname === '/test-roster-image.svg') return scenario.mediaError ? route.fulfill({ status: 503, contentType: 'text/plain', body: '媒体读取失败' }) : route.fulfill({ status: 200, contentType: 'image/svg+xml', body: '<svg xmlns="http://www.w3.org/2000/svg" width="1200" height="900"><rect width="1200" height="900" fill="#fff6e8"/><circle cx="820" cy="490" r="210" fill="#ceb8df"/></svg>' });
      if (pathname.startsWith('/api/')) {
        let status = 200, data = [];
        if (pathname === '/api/admin/v1/auth/me') data = { id: 'roster-admin-test', displayName: '测试运营', role: 'operator', permissions: scenario.permissions };
        else if (pathname === '/api/v1/public/config') data = { environment: 'test' };
        else if (pathname === '/api/admin/v1/cms/articles') data = [];
        else if (pathname === '/api/admin/v1/activities') data = [activity, otherActivity];
        else if (['/api/admin/v1/activity-signups', '/api/admin/v1/activity-submissions'].includes(pathname)) {
          rosterRequests.push({ pathname, activityId: url.searchParams.get('activityId'), status: url.searchParams.get('status') });
          if (scenario.checkError) status = 503;
          else data = url.searchParams.get('activityId') === activity.id ? [pathname.endsWith('signups') ? signup : submission] : [];
        } else if (pathname.startsWith('/api/admin/v1/publications/')) {
          previewRequests.push(pathname);
          if (scenario.previewError) status = 503; else data = publication;
        } else if (request.method() === 'POST' && (pathname.endsWith('/score') || pathname.endsWith('/review'))) {
          const body = request.postDataJSON(); writes.push({ pathname, body });
          if (scenario.holdWrite) await scenario.holdWrite;
          if (pathname.endsWith('/score')) {
            submission = { ...submission, averageScore: body.score, scores: [{ ...submission.scores[0], score: body.score, comment: body.comment, updatedAt: '2026-01-02T00:00:00Z' }], updatedAt: '2026-01-02T00:00:00Z' };
            data = submission;
          } else { signup = { ...signup, status: body.status, reviewNote: body.note, updatedAt: '2026-01-02T00:00:00Z' }; data = signup; }
          if (scenario.unknown) status = 503;
        } else status = 404;
        return route.fulfill({ status, contentType: 'application/json', body: JSON.stringify(status === 200 ? { code: 0, data, message: 'ok', requestId: 'roster-browser-test' } : { code: status === 503 ? 1504 : 1004, message: '名单测试读取或写入结果未确认', requestId: 'roster-browser-test' }) });
      }
      if (url.origin !== 'http://starpage.test') return route.abort();
      const asset = path.resolve(dist, pathname.startsWith('/assets/') ? pathname.slice(1) : 'index.html');
      if (!asset.startsWith(dist + path.sep)) return route.abort();
      return route.fulfill({ body: await fs.readFile(asset), contentType: asset.endsWith('.js') ? 'text/javascript' : asset.endsWith('.css') ? 'text/css' : 'text/html' });
    });
    await context.addInitScript(token => localStorage.setItem('starpage.admin.accessToken', token), randomUUID());
    const page = await context.newPage(); page.setDefaultTimeout(8000);
    page.on('pageerror', error => errors.push(error.message)); page.on('dialog', dialog => dialog.accept());
    return { context, page };
  };
  const { page } = await createContext();
  const screenshot = async name => {
    if (!process.env.STARPAGE_BROWSER_OUTPUT) return;
    await fs.mkdir(process.env.STARPAGE_BROWSER_OUTPUT, { recursive: true });
    await page.screenshot({ path: path.join(process.env.STARPAGE_BROWSER_OUTPUT, name + '.png') });
  };
  const openActivities = async targetPage => {
    await targetPage.getByRole('button', { name: '活动与赛事', exact: true }).click();
    await targetPage.getByRole('row').filter({ hasText: activity.title }).waitFor();
  };
  const navigateBehindModal = async () => {
    // 直接触发导航链接检验路由守卫；原生 dialog 已经阻止正常指针操作背景。
    await page.locator('a[href="/dashboard"]').first().evaluate(element => element.click());
    await page.evaluate(() => new Promise(resolve => requestAnimationFrame(() => requestAnimationFrame(resolve))));
    assert.equal(new URL(page.url()).pathname, '/cms');
  };
  await page.goto('http://starpage.test/cms'); await openActivities(page);
  const activityRow = page.getByRole('row').filter({ hasText: activity.title });
  await activityRow.getByRole('button', { name: '赛事评审', exact: true }).click();
  const roster = page.locator('dialog[aria-label="赛事作品与评分"]');
  const record = roster.getByRole('row').filter({ hasText: submission.title });
  await record.getByRole('button', { name: '评分', exact: true }).click();
  let action = page.getByRole('dialog', { name: '赛事评分', exact: true });
  await action.getByRole('alert').filter({ hasText: '名单测试读取' }).waitFor();
  assert.equal(await action.getByLabel('评分（0–100）', { exact: true }).inputValue(), '0');
  assert.equal(await action.getByRole('button', { name: '确认处理', exact: true }).isDisabled(), true);
  scenario.previewError = false; scenario.mediaError = true;
  await action.getByRole('button', { name: '重新读取快照与素材', exact: true }).click();
  await action.getByRole('alert').filter({ hasText: '快照素材读取失败' }).waitFor();
  assert.equal(await action.getByRole('checkbox').isDisabled(), true);
  scenario.mediaError = false;
  await action.getByRole('button', { name: '重新读取快照与素材', exact: true }).click();
  await action.locator('.content-preview-canvas').getByText('准确参赛快照 · 第七版', { exact: true }).waitFor();
  await action.locator('.content-preview-canvas img').evaluate(element => element.decode());
  assert.equal(await action.getByRole('checkbox').isChecked(), false);
  assert.ok(previewRequests.every(url => url === '/api/admin/v1/publications/' + publication.id));
  await action.getByLabel('评分说明', { exact: true }).fill('浏览器核对后保持零分');
  await action.getByRole('checkbox').check();
  let release;
  scenario.holdWrite = new Promise(resolve => { release = resolve; }); scenario.unknown = true;
  await action.getByRole('button', { name: '确认处理', exact: true }).click();
  await action.getByRole('button', { name: '处理中…', exact: true }).waitFor();
  assert.equal(writes.length, 1); assert.equal(writes[0].body.score, 0); assert.equal(writes[0].body.expectedUpdatedAt, '2026-01-01T00:00:00.000000001Z');
  assert.equal(await action.getByRole('button', { name: '关闭', exact: true }).isDisabled(), true);
  assert.equal(await roster.getByRole('button', { name: '关闭对话框', exact: true, includeHidden: true }).isDisabled(), true);
  assert.equal(await page.getByRole('button', { name: '活动与赛事', exact: true, includeHidden: true }).isDisabled(), true);
  assert.equal(await page.getByRole('row', { includeHidden: true }).filter({ hasText: otherActivity.title }).getByRole('button', { name: '赛事评审', exact: true, includeHidden: true }).isDisabled(), true);
  await page.keyboard.press('Escape'); assert.equal(await action.isVisible(), true); await navigateBehindModal();
  release(); await action.getByRole('button', { name: '查询最新记录', exact: true }).waitFor();
  const saved = await page.evaluate(() => JSON.parse(sessionStorage.getItem('starpage.admin.pendingRoster.roster-admin-test')));
  assert.deepEqual(Object.keys(saved).sort(), ['activityId', 'kind', 'operation', 'recordId']);
  assert.equal(saved.activityId, activity.id); assert.equal(saved.recordId, submission.id);
  await navigateBehindModal(); await page.reload();
  action = page.getByRole('dialog', { name: '赛事评分', exact: true });
  await action.getByRole('button', { name: '查询最新记录', exact: true }).waitFor();
  assert.equal(await action.getByRole('textbox').count(), 0); assert.equal(writes.length, 1);
  scenario.checkError = true; await action.getByRole('button', { name: '查询最新记录', exact: true }).click();
  await action.getByRole('alert').filter({ hasText: '查询失败' }).waitFor(); assert.equal(await action.getByRole('button', { name: '已核对，刷新名单', exact: true }).isDisabled(), true);
  scenario.checkError = false; await action.getByRole('button', { name: '查询最新记录', exact: true }).click();
  await action.getByText('浏览器核对后保持零分', { exact: false }).waitFor();
  assert.equal(rosterRequests.at(-1).activityId, activity.id); assert.equal(rosterRequests.at(-1).pathname, '/api/admin/v1/activity-submissions');
  assert.equal(await action.getByRole('button', { name: '已核对，刷新名单', exact: true }).isDisabled(), true);
  await action.getByRole('checkbox').check(); await action.getByRole('button', { name: '已核对，刷新名单', exact: true }).click(); await action.waitFor({ state: 'hidden' });
  assert.equal(await page.evaluate(() => sessionStorage.getItem('starpage.admin.pendingRoster.roster-admin-test')), null);
  assert.equal(writes.length, 1); scenario.unknown = false; scenario.holdWrite = null;

  await openActivities(page); await activityRow.getByRole('button', { name: '报名名单', exact: true }).click();
  const signups = page.getByRole('dialog', { name: '活动报名名单', exact: true });
  await signups.getByRole('button', { name: '查看与审核', exact: true }).click();
  const review = page.getByRole('dialog', { name: '审核名单记录', exact: true });
  await review.getByLabel('审核结果', { exact: true }).selectOption('approved'); await review.getByLabel('审核说明', { exact: true }).fill('报名审核独立说明'); await review.getByRole('checkbox').check();
  await review.getByRole('button', { name: '确认处理', exact: true }).click(); await review.waitFor({ state: 'hidden' });
  await signups.getByText('报名审核独立说明', { exact: true }).waitFor(); assert.equal(signup.note, '报名人原说明'); assert.equal(writes.at(-1).body.expectedUpdatedAt, '2026-01-01T00:00:00.000000001Z');
  await signups.getByRole('button', { name: '关闭对话框', exact: true }).click();

  await activityRow.getByRole('button', { name: '赛事评审', exact: true }).click(); await record.getByRole('button', { name: '查看与审核', exact: true }).click();
  const previewDialog = page.getByRole('dialog', { name: '审核名单记录', exact: true });
  await previewDialog.locator('.content-preview-canvas').waitFor(); await screenshot('admin-cms-roster-snapshot-desktop');
  await page.setViewportSize({ width: 390, height: 844 });
  await page.evaluate(() => new Promise(resolve => requestAnimationFrame(resolve)));
  const widths = await page.evaluate(() => ({ viewport: innerWidth, document: document.documentElement.scrollWidth, dialog: document.querySelector('dialog[open]:last-of-type')?.getBoundingClientRect().width }));
  assert.ok(widths.document <= widths.viewport + 1, JSON.stringify(widths));
  const bounds = await previewDialog.boundingBox(); assert.ok(bounds.x >= 0 && bounds.x + bounds.width <= 391, JSON.stringify(bounds));
  await screenshot('admin-cms-roster-snapshot-mobile');
  await previewDialog.getByRole('button', { name: '关闭', exact: true }).click(); await roster.getByRole('button', { name: '关闭对话框', exact: true }).click();

  scenario.permissions = ['cms.read', 'activities.read', 'works.preview'];
  const readOnly = await createContext(); await readOnly.page.goto('http://starpage.test/cms'); await openActivities(readOnly.page);
  await readOnly.page.getByRole('row').filter({ hasText: activity.title }).getByRole('button', { name: '赛事评审', exact: true }).click();
  const readRoster = readOnly.page.getByRole('dialog', { name: '赛事作品与评分', exact: true });
  await readRoster.getByRole('button', { name: '查看与审核', exact: true }).waitFor(); assert.equal(await readRoster.getByRole('button', { name: '评分', exact: true }).count(), 0);
  await readRoster.getByRole('button', { name: '查看与审核', exact: true }).click();
  const readDialog = readOnly.page.getByRole('dialog', { name: '审核名单记录', exact: true });
  await readDialog.locator('.content-preview-canvas').waitFor(); assert.equal(await readDialog.getByRole('button', { name: '确认处理', exact: true }).count(), 0); assert.equal(await readDialog.getByRole('combobox').count(), 0);
  assert.equal(writes.length, 2); assert.deepEqual(errors, []);
});
