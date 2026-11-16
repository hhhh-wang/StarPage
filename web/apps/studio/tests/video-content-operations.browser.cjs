const test = require('node:test');
const assert = require('node:assert/strict');
const { openApp } = require('./browser-helper.cjs');
const { createFixtures } = require('./studio-fixtures.cjs');

const deferred = () => { let resolve; const promise = new Promise(done => { resolve = done; }); return { promise, resolve }; };
const fields = input => Object.fromEntries(Object.entries(input).filter(([key]) => !['requestKey', 'expectedUpdatedAt'].includes(key)));

function commitVideo(fixture, input, index) {
  const current = fixture.data.details['work-2'];
  const time = Date.parse(current.video.updatedAt) + index * 1000;
  current.video = { ...current.video, ...fields(input), updatedAt: new Date(time).toISOString() };
  current.work.updatedAt = new Date(time + 1000).toISOString();
  return structuredClone(current.video);
}

test('视频当前构建：自动保存断网后GET null，原键原版本正文显式重试一个flight且手机可读', { timeout: 45000 }, async t => {
  const fixture = createFixtures(), arrived = deferred(), allowResponse = deferred();
  fixture.data.details['work-2'].video.subtitleStyle = 'candy';
  const source = structuredClone(fixture.data.details['work-2'].video);
  const attempts = []; let queries = 0;
  t.after(() => allowResponse.resolve());
  const app = await openApp(t, async (request, url) => {
    if (url.pathname === '/api/v1/works/work-2/video' && request.method() === 'PATCH') {
      const input = structuredClone(request.postDataJSON()); attempts.push(input);
      if (attempts.length === 1) return { abort: 'failed' };
      if (attempts.length !== 2) return { status: 409, code: 1005, message: '原视频重试不应重复发送' };
      assert.deepEqual(attempts[1], attempts[0]); arrived.resolve(); await allowResponse.promise;
      return { data: commitVideo(fixture, input, 1) };
    }
    if (url.pathname.startsWith('/api/v1/content-commands/')) { queries++; assert.equal(url.pathname, '/api/v1/content-commands/' + attempts[0].requestKey); return { data: null }; }
    return fixture.handleAPI(request, url);
  });
  await fixture.initialize(app.context);
  const { page } = app;
  await page.goto('http://starpage.test/create/video/work-2');
  await page.getByLabel('视频旁白文案').fill('原视频请求的作者文案');
  const dialog = page.getByRole('dialog', { name: '内容操作核对', exact: true });
  await dialog.waitFor();
  assert.equal(attempts.length, 1); assert.equal(attempts[0].expectedUpdatedAt, source.updatedAt); assert.equal(queries, 0);
  await dialog.getByRole('button', { name: '查询原内容操作', exact: true }).click();
  const retry = dialog.getByRole('button', { name: '使用原请求重试', exact: true }); await retry.waitFor();
  assert.equal(queries, 1); assert.equal(attempts.length, 1);
  await page.setViewportSize({ width: 390, height: 900 }); await app.settled();
  const width = await page.evaluate(() => ({ client: document.documentElement.clientWidth, scroll: document.documentElement.scrollWidth }));
  const bounds = await dialog.boundingBox();
  assert.equal(width.client, 390); assert.ok(width.scroll <= 391); assert.ok(bounds && bounds.x >= -1 && bounds.x + bounds.width <= 391);
  await app.checkTypography(); await app.capture('studio-video-content-retry-mobile', false);
  await retry.evaluate(element => { element.click(); element.click(); });
  await arrived.promise; await app.settled();
  assert.equal(attempts.length, 2);
  const pending = await page.evaluate(() => Object.entries(sessionStorage).filter(([key]) => key.startsWith('starpage.content-operation.video-create.')).map(([, value]) => JSON.parse(value)));
  assert.equal(pending.length, 1); assert.equal(pending[0].operation, 'patch_video'); assert.equal(pending[0].workId, 'work-2'); assert.equal(pending[0].requestKey, attempts[0].requestKey);
  assert.equal(pending[0].expectedUpdatedAt, source.updatedAt); assert.ok(!JSON.stringify(pending).includes('原视频请求的作者文案'));
  allowResponse.resolve(); await dialog.waitFor({ state: 'hidden' });
  await page.getByText('当前版本已读取，本页输入仍然保留。', { exact: false }).waitFor();
  assert.equal(attempts.length, 2); assert.equal(await page.getByLabel('视频旁白文案').inputValue(), attempts[0].script);
  assert.equal(await page.evaluate(() => Object.keys(sessionStorage).filter(key => key.startsWith('starpage.content-operation.video-create.')).length), 0);
  assert.deepEqual(fixture.unexpected, []); app.finish();
});

test('视频当前构建：保存期间后续稿可编辑，原回执核对保稿暂停自动写，手动保存新键准确版本', { timeout: 45000 }, async t => {
  const fixture = createFixtures(), arrived = deferred(), dropResponse = deferred();
  fixture.data.details['work-2'].video.subtitleStyle = 'candy';
  const attempts = []; let original, queries = 0;
  t.after(() => dropResponse.resolve());
  const app = await openApp(t, async (request, url) => {
    if (url.pathname === '/api/v1/works/work-2/video' && request.method() === 'PATCH') {
      const input = structuredClone(request.postDataJSON()); attempts.push(input);
      const saved = commitVideo(fixture, input, attempts.length);
      if (attempts.length === 1) {
        original = { requestKey: input.requestKey, operation: 'patch_video', workId: 'work-2', video: saved, work: structuredClone(fixture.data.details['work-2'].work), changed: true, updatedAt: saved.updatedAt };
        arrived.resolve(); await dropResponse.promise; return { abort: 'failed' };
      }
      assert.equal(input.expectedUpdatedAt, original.video.updatedAt); assert.notEqual(input.requestKey, original.requestKey);
      return { data: saved };
    }
    if (url.pathname.startsWith('/api/v1/content-commands/')) { queries++; assert.equal(url.pathname, '/api/v1/content-commands/' + original.requestKey); return { data: original }; }
    return fixture.handleAPI(request, url);
  });
  await fixture.initialize(app.context);
  const { page } = app;
  await page.goto('http://starpage.test/create/video/work-2');
  const script = page.getByLabel('视频旁白文案');
  await script.fill('原保存的作者文案'); await arrived.promise;
  await script.fill('保存途中继续输入的作者新稿');
  dropResponse.resolve();
  const dialog = page.getByRole('dialog', { name: '内容操作核对', exact: true }); await dialog.waitFor();
  await dialog.getByRole('button', { name: '查询原内容操作', exact: true }).click();
  await dialog.waitFor({ state: 'hidden' });
  await page.getByText('当前版本已读取，本页输入仍然保留。', { exact: false }).waitFor();
  assert.equal(await script.inputValue(), '保存途中继续输入的作者新稿'); assert.equal(attempts.length, 1); assert.equal(queries, 1);
  await page.getByRole('button', { name: '保存', exact: true }).click();
  await page.getByText('进度已保存', { exact: true }).waitFor();
  assert.equal(attempts.length, 2); assert.equal(attempts[0].script, '原保存的作者文案'); assert.equal(attempts[1].script, '保存途中继续输入的作者新稿');
  assert.equal(await script.inputValue(), attempts[1].script);
  assert.deepEqual(fixture.unexpected, []); app.finish();
});
