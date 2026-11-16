const test = require('node:test');
const assert = require('node:assert/strict');
const { openApp } = require('./browser-helper.cjs');
const { createFixtures } = require('./studio-fixtures.cjs');

const deferred = () => { let resolve; const promise = new Promise(done => { resolve = done; }); return { promise, resolve }; };

test('角色库当前构建：编辑断网后原请求核对与同键正文重试，双击一个flight并保持手机可读', { timeout: 45000 }, async t => {
  const fixture = createFixtures(), arrived = deferred(), allowResponse = deferred();
  const source = fixture.data.characters[0];
  source.style = '作者自定义画风';
  source.prompt = '作者原形象提示词';
  const attempts = []; let queries = 0, committed = 0;
  t.after(() => allowResponse.resolve());
  const app = await openApp(t, async (request, url) => {
    if (url.pathname === `/api/v1/characters/${source.id}` && request.method() === 'PATCH') {
      const input = structuredClone(request.postDataJSON());
      attempts.push({ path: url.pathname, input });
      if (attempts.length === 1) return { abort: 'failed' };
      if (attempts.length !== 2) return { status: 409, code: 1005, message: '原请求重复点击不应多次发送' };
      assert.deepEqual(attempts[1], attempts[0]);
      arrived.resolve();
      await allowResponse.promise;
      const { requestKey, expectedUpdatedAt, ...fields } = input;
      const next = { ...source, ...fields, version: source.version + 1, updatedAt: new Date(Date.parse(source.updatedAt) + 1000).toISOString() };
      fixture.data.characters = fixture.data.characters.map(value => value.id === source.id ? next : value);
      committed++;
      return { data: next };
    }
    if (url.pathname.startsWith('/api/v1/content-commands/')) {
      queries++;
      assert.equal(url.pathname, '/api/v1/content-commands/' + attempts[0].input.requestKey);
      return { data: null };
    }
    return fixture.handleAPI(request, url);
  });
  await fixture.initialize(app.context);
  const { page } = app;
  await page.goto('http://starpage.test/roles');
  await page.getByRole('button', { name: `编辑 ${source.name}`, exact: true }).click();
  const editor = page.getByRole('dialog', { name: '编辑角色设定', exact: true });
  await editor.getByLabel('角色名称').fill('浏览器作者原请求角色');
  await editor.getByLabel('生成提示词').fill('作者私有重试正文');
  await editor.getByRole('button', { name: '保存角色', exact: true }).click();
  const dialog = page.getByRole('dialog', { name: '内容操作核对', exact: true });
  const inspect = dialog.getByRole('button', { name: '查询原内容操作', exact: true });
  await inspect.waitFor();
  assert.equal(attempts.length, 1); assert.equal(committed, 0); assert.equal(queries, 0);
  assert.equal(attempts[0].input.style, source.style);
  assert.equal(attempts[0].input.expectedUpdatedAt, source.updatedAt);
  const metadata = await page.evaluate(() => Object.entries(sessionStorage).filter(([key]) => key.startsWith('starpage.content-operation.library.')).map(([, value]) => JSON.parse(value)));
  assert.equal(metadata.length, 1); assert.equal(metadata[0].characterId, source.id);
  assert.equal(metadata[0].operation, 'patch_library_character');
  assert.equal(metadata[0].expectedUpdatedAt, source.updatedAt);
  assert.equal(Object.hasOwn(metadata[0], 'body'), false);
  assert.ok(!JSON.stringify(metadata).includes('作者私有重试正文'));
  await inspect.click();
  const retry = dialog.getByRole('button', { name: '使用原请求重试', exact: true });
  await retry.waitFor();
  assert.equal(queries, 1); assert.equal(attempts.length, 1);
  await page.setViewportSize({ width: 390, height: 900 });
  await app.settled();
  const width = await page.evaluate(() => ({ client: document.documentElement.clientWidth, scroll: document.documentElement.scrollWidth }));
  const bounds = await dialog.boundingBox();
  assert.equal(width.client, 390); assert.ok(width.scroll <= 391);
  assert.ok(bounds && bounds.x >= -1 && bounds.x + bounds.width <= 391);
  await app.checkTypography();
  await app.capture('studio-library-content-retry-mobile', false);
  await retry.evaluate(element => { element.click(); element.click(); });
  await arrived.promise;
  await app.settled();
  assert.equal(attempts.length, 2); assert.equal(committed, 0);
  const pending = await page.evaluate(() => Object.entries(sessionStorage).filter(([key]) => key.startsWith('starpage.content-operation.library.')).map(([, value]) => JSON.parse(value)));
  assert.equal(pending.length, 1); assert.equal(pending[0].requestKey, attempts[0].input.requestKey);
  assert.equal(pending[0].characterId, source.id); assert.equal(pending[0].path, attempts[0].path);
  allowResponse.resolve();
  await dialog.waitFor({ state: 'hidden' });
  await page.getByRole('button', { name: '编辑 浏览器作者原请求角色', exact: true }).waitFor();
  assert.equal(attempts.length, 2); assert.equal(committed, 1);
  assert.equal(await page.evaluate(() => Object.keys(sessionStorage).filter(key => key.startsWith('starpage.content-operation.library.')).length), 0);
  assert.deepEqual(fixture.unexpected, []);
  app.finish();
});
