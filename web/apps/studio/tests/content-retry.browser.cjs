const test = require('node:test');
const assert = require('node:assert/strict');
const { openApp } = require('./browser-helper.cjs');
const { createFixtures } = require('./studio-fixtures.cjs');

const deferred = () => { let resolve; const promise = new Promise(done => { resolve = done; }); return { promise, resolve }; };

test('Works当前构建：副本请求断网后GET空，显式同键原版本重试只一个在途且手机无溢出', { timeout: 45000 }, async t => {
  const fixture = createFixtures(), retryArrived = deferred(), allowResponse = deferred();
  const attempts = []; let queries = 0, committed = 0;
  t.after(() => allowResponse.resolve());
  const source = fixture.data.details['work-1'].work;
  const app = await openApp(t, async (request, url) => {
    if (url.pathname === '/api/v1/works/work-1/duplicate' && request.method() === 'POST') {
      const input = structuredClone(request.postDataJSON());
      attempts.push({ path: url.pathname, input });
      if (attempts.length === 1) return { abort: 'failed' };
      if (attempts.length !== 2) return { status: 409, code: 1005, message: '重复点击不应产生第三次请求' };
      assert.deepEqual(attempts[1], attempts[0]);
      retryArrived.resolve();
      await allowResponse.promise;
      const detail = structuredClone(fixture.data.details['work-1']);
      detail.work = { ...detail.work, id: 'copy-explicit-retry', title: '原请求确认的星页副本', status: 'draft' };
      detail.book.workId = detail.work.id;
      detail.document.workId = detail.work.id;
      fixture.data.details[detail.work.id] = detail;
      fixture.data.works.unshift(detail.work);
      committed++;
      return { data: detail };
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
  await page.goto('http://starpage.test/works');
  await page.getByRole('button', { name: source.title + '的更多操作', exact: true }).click();
  await page.getByRole('button', { name: '创建副本', exact: true }).click();
  const dialog = page.getByRole('dialog', { name: '内容操作核对', exact: true });
  const inspect = dialog.getByRole('button', { name: '查询原内容操作', exact: true });
  await inspect.waitFor();
  assert.equal(attempts.length, 1); assert.equal(committed, 0); assert.equal(queries, 0);
  assert.equal(attempts[0].input.expectedUpdatedAt, source.updatedAt);
  assert.match(attempts[0].input.requestKey, /^[a-f\d-]{36}$/);
  await inspect.click();
  const retry = dialog.getByRole('button', { name: '使用原请求重试', exact: true });
  await retry.waitFor();
  assert.equal(queries, 1); assert.equal(attempts.length, 1); assert.equal(committed, 0);
  await page.setViewportSize({ width: 390, height: 900 });
  await app.settled();
  const width = await page.evaluate(() => ({ client: document.documentElement.clientWidth, scroll: document.documentElement.scrollWidth }));
  const bounds = await dialog.boundingBox();
  assert.equal(width.client, 390); assert.ok(width.scroll <= 391);
  assert.ok(bounds && bounds.x >= -1 && bounds.x + bounds.width <= 391);
  await app.capture('studio-works-explicit-retry-mobile', false);
  await retry.evaluate(element => { element.click(); element.click(); });
  await retryArrived.promise;
  await app.settled();
  assert.equal(attempts.length, 2); assert.equal(committed, 0);
  const pending = await page.evaluate(() => Object.entries(sessionStorage).filter(([key]) => key.startsWith('starpage.content-operation.works.')).map(([, value]) => JSON.parse(value)));
  assert.equal(pending.length, 1); assert.equal(pending[0].requestKey, attempts[0].input.requestKey);
  assert.equal(pending[0].operation, 'duplicate_work'); assert.equal(pending[0].workId, source.id);
  assert.equal(pending[0].path, '/api/v1/works/work-1/duplicate'); assert.equal(pending[0].expectedUpdatedAt, source.updatedAt);
  assert.equal(Object.hasOwn(pending[0], 'body'), false);
  allowResponse.resolve();
  await dialog.waitFor({ state: 'hidden' });
  await page.getByRole('button', { name: '原请求确认的星页副本的更多操作', exact: true }).waitFor();
  assert.equal(attempts.length, 2); assert.equal(committed, 1);
  assert.equal(await page.evaluate(() => Object.keys(sessionStorage).filter(key => key.startsWith('starpage.content-operation.works.')).length), 0);
  assert.deepEqual(fixture.unexpected, []);
  app.finish();
});
