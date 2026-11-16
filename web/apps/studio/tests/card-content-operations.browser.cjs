const test = require('node:test');
const assert = require('node:assert/strict');
const { randomUUID } = require('node:crypto');
const { openApp } = require('./browser-helper.cjs');
const { createFixtures, cardProject, clone } = require('./studio-fixtures.cjs');

const deferred = () => { let resolve; const promise = new Promise(done => { resolve = done; }); return { promise, resolve }; };
const fields = input => Object.fromEntries(Object.entries(input).filter(([key]) => !['requestKey', 'expectedUpdatedAt'].includes(key)));
const markers = page => page.evaluate(() => Object.entries(sessionStorage).filter(([key]) => key.startsWith('starpage.content-operation.card-workshop.')).map(([, value]) => JSON.parse(value)));

function realProject(fixture, id = 'work-3', count = 2) {
  const current = cardProject(), base = current.cards[0];
  current.set.id = id; current.set.workId = id; current.set.ownerId = fixture.data.user.id; current.set.mode = 'preset'; current.set.step = 2;
  current.theme.enabled = true; current.theme.version = 3;
  current.cards = Array.from({ length: count }, (_, index) => ({ ...clone(base), id: `${id}-card-${index + 1}`, setId: id, ownerId: fixture.data.user.id, index: index + 1, name: `原卡牌 ${index + 1}`, imageUrl: '' }));
  current.set.cardCount = count;
  return current;
}

function storeProject(fixture, current) {
  const previous = fixture.data.details['work-3'].work;
  const detail = { work: { ...clone(previous), id: current.set.workId, ownerId: current.set.ownerId, title: current.set.name, pageCount: current.cards.length, type: 'card', createdAt: current.set.createdAt, updatedAt: current.set.updatedAt }, cardSet: current };
  fixture.data.details[current.set.workId] = detail;
  const index = fixture.data.works.findIndex(work => work.id === current.set.workId);
  if (index >= 0) fixture.data.works[index] = detail.work;
  else fixture.data.works.unshift(detail.work);
  return detail;
}

test('卡牌当前构建：真实创建一次，add/delete响应丢失只查询原回执，390px恢复弹窗可读', { timeout: 60000 }, async t => {
  const fixture = createFixtures(), receipts = new Map(), attempts = { create: [], set: [], add: [], delete: [] };
  let current, serial = 0;
  const nextVersion = () => new Date(Date.parse('2026-01-07T08:00:00Z') + ++serial * 1000).toISOString();
  const app = await openApp(t, async (request, url) => {
    const method = request.method();
    if (url.pathname.startsWith('/api/v1/content-commands/')) return { data: receipts.get(url.pathname.split('/').at(-1)) || null };
    if (url.pathname === '/api/v1/cards' && method === 'POST') {
      const input = clone(request.postDataJSON()); attempts.create.push(input);
      assert.equal(attempts.create.length, 1);
      current = realProject(fixture, 'card-created', input.cardCount);
      current.set.name = input.name; current.set.description = input.description; current.set.mode = input.mode; current.set.themeId = input.themeId;
      current.set.createdAt = current.set.updatedAt = nextVersion();
      current.cards.forEach(card => { card.createdAt = card.updatedAt = current.set.createdAt; });
      const detail = storeProject(fixture, current);
      receipts.set(input.requestKey, { requestKey: input.requestKey, operation: 'create_card_set', workId: current.set.workId, work: clone(detail.work), cardSet: clone(current), changed: true, updatedAt: current.set.updatedAt });
      return { abort: 'failed' };
    }
    if (current && url.pathname === `/api/v1/cards/${current.set.workId}`) {
      if (method === 'PATCH') { const input = clone(request.postDataJSON()); attempts.set.push(input); Object.assign(current.set, fields(input), { updatedAt: nextVersion() }); storeProject(fixture, current); }
      return { data: clone(current) };
    }
    if (current && url.pathname === `/api/v1/cards/${current.set.workId}/cards` && method === 'POST') {
      const input = clone(request.postDataJSON()); attempts.add.push(input);
      assert.equal(attempts.add.length, 1);
      assert.equal(input.expectedUpdatedAt, current.set.updatedAt);
      const createdAt = nextVersion();
      const card = { ...clone(current.cards[0]), id: 'card-added-original', index: current.cards.length + 1, name: '本次新增卡牌', createdAt, updatedAt: createdAt };
      current.cards.push(card); current.set.cardCount = current.cards.length; current.set.updatedAt = card.updatedAt;
      storeProject(fixture, current);
      receipts.set(input.requestKey, { requestKey: input.requestKey, operation: 'add_card', workId: current.set.workId, cardId: card.id, card: clone(card), cardSet: clone(current), changed: true, updatedAt: card.updatedAt });
      return { abort: 'failed' };
    }
    if (current && url.pathname.endsWith('/cards/card-added-original') && method === 'DELETE') {
      const input = clone(request.postDataJSON()); attempts.delete.push(input);
      assert.equal(attempts.delete.length, 1);
      assert.equal(input.expectedUpdatedAt, current.cards.find(card => card.id === 'card-added-original').updatedAt);
      current.cards = current.cards.filter(card => card.id !== 'card-added-original'); current.set.cardCount = current.cards.length; current.set.updatedAt = nextVersion();
      storeProject(fixture, current);
      receipts.set(input.requestKey, { requestKey: input.requestKey, operation: 'delete_card', workId: current.set.workId, cardId: 'card-added-original', cardSet: clone(current), changed: true, updatedAt: current.set.updatedAt });
      return { abort: 'failed' };
    }
    return fixture.handleAPI(request, url);
  });
  await fixture.initialize(app.context);
  const { page } = app;
  page.on('dialog', dialog => dialog.accept());
  await page.goto('http://starpage.test/cards');
  await page.getByLabel('套组名称', { exact: true }).fill('浏览器原创卡组');
  await page.getByLabel('套组简介', { exact: true }).fill('私有原创建正文不得进入恢复存储');
  await page.getByLabel('卡牌数量').selectOption('8');
  await page.getByRole('button', { name: '创建卡牌套组', exact: true }).click();
  const recovery = page.getByRole('dialog', { name: '内容操作核对', exact: true });
  await recovery.waitFor();
  assert.equal(attempts.create.length, 1); assert.equal(current.cards.length, 8);
  assert.equal((await markers(page))[0].operation, 'create_card_set');
  assert.ok(!JSON.stringify(await markers(page)).includes('私有原创建正文不得进入恢复存储'));
  await recovery.getByRole('button', { name: '查询原内容操作', exact: true }).click();
  await page.waitForURL(url => url.pathname === '/cards/card-created');
  await recovery.waitFor({ state: 'hidden' });
  await page.getByRole('button', { name: /^添加卡牌/ }).click();
  await recovery.waitFor();
  assert.equal(attempts.add.length, 1); assert.equal(current.cards.length, 9);
  assert.equal((await markers(page))[0].operation, 'add_card');
  await app.widths('/cards/add-original-recovery', recovery);
  await app.checkTypography();
  await app.capture('studio-card-add-original-mobile', false);
  await recovery.getByRole('button', { name: '查询原内容操作', exact: true }).click();
  await recovery.waitFor({ state: 'hidden' });
  await page.getByRole('button', { name: '保存', exact: true }).click();
  await page.getByRole('button', { name: '编辑卡牌 本次新增卡牌', exact: true }).click();
  await page.getByLabel('卡牌名称', { exact: true }).waitFor();
  await page.getByRole('button', { name: '删除', exact: true }).click();
  await recovery.waitFor();
  assert.equal(attempts.delete.length, 1); assert.equal(current.cards.length, 8);
  const deletion = (await markers(page))[0];
  assert.equal(deletion.cardId, 'card-added-original'); assert.equal(deletion.operation, 'delete_card');
  await app.capture('studio-card-delete-original-mobile', false);
  await recovery.getByRole('button', { name: '查询原内容操作', exact: true }).click();
  await recovery.waitFor({ state: 'hidden' });
  assert.equal(await page.getByLabel('卡牌名称').inputValue(), '原卡牌 8');
  assert.equal((await markers(page)).length, 0);
  assert.equal(attempts.create.length, 1); assert.equal(attempts.add.length, 1); assert.equal(attempts.delete.length, 1);
  assert.deepEqual(fixture.unexpected, []);
  app.finish();
});

test('卡牌当前构建：card断线GET null后同键版本正文显式重试，双击只一条flight且无自动保存', { timeout: 60000 }, async t => {
  const fixture = createFixtures(), current = realProject(fixture), attempts = [], entered = deferred(), release = deferred();
  current.set.step = 3; storeProject(fixture, current);
  let queries = 0, committed = 0;
  t.after(() => release.resolve());
  const app = await openApp(t, async (request, url) => {
    if (url.pathname === `/api/v1/cards/work-3/cards/${current.cards[0].id}` && request.method() === 'PATCH') {
      const input = clone(request.postDataJSON()); attempts.push({ path: url.pathname, input });
      if (attempts.length === 1) return { abort: 'failed' };
      assert.equal(attempts.length, 2); assert.deepEqual(attempts[1], attempts[0]);
      entered.resolve(); await release.promise;
      Object.assign(current.cards[0], fields(input), { updatedAt: '2026-01-07T08:00:01.123456789Z' });
      current.set.updatedAt = current.cards[0].updatedAt; storeProject(fixture, current); committed++;
      return { data: clone(current.cards[0]) };
    }
    if (url.pathname.startsWith('/api/v1/content-commands/')) { queries++; assert.equal(url.pathname.split('/').at(-1), attempts[0].input.requestKey); return { data: null }; }
    return fixture.handleAPI(request, url);
  });
  await fixture.initialize(app.context);
  const { page } = app;
  await page.goto('http://starpage.test/cards/work-3');
  await page.getByLabel('卡牌名称', { exact: true }).fill('原浏览器重试名称');
  const text = '私有技能原正文\n观察叶子的颜色与形状';
  await page.getByLabel('技能描述', { exact: true }).fill(text);
  await page.getByRole('button', { name: '保存卡牌', exact: true }).click();
  const recovery = page.getByRole('dialog', { name: '内容操作核对', exact: true });
  await recovery.waitFor();
  assert.equal(attempts.length, 1); assert.equal(queries, 0); assert.equal(committed, 0);
  const original = (await markers(page))[0];
  assert.equal(original.cardId, current.cards[0].id); assert.equal(original.expectedUpdatedAt, current.cards[0].updatedAt);
  assert.ok(!JSON.stringify(original).includes(text)); assert.equal(Object.hasOwn(original, 'body'), false);
  await recovery.getByRole('button', { name: '查询原内容操作', exact: true }).click();
  const retry = recovery.getByRole('button', { name: '使用原请求重试', exact: true });
  await retry.waitFor();
  await app.widths('/cards/card-retry', recovery);
  await app.checkTypography();
  await retry.evaluate(button => { button.click(); button.click(); });
  await entered.promise;
  assert.equal(attempts.length, 2); assert.equal(committed, 0);
  await app.capture('studio-card-retry-single-flight-mobile', false);
  release.resolve();
  await recovery.waitFor({ state: 'hidden' });
  assert.equal(await page.getByLabel('卡牌名称').inputValue(), attempts[0].input.name);
  assert.equal(await page.getByLabel('技能描述').inputValue(), text);
  await app.settled();
  assert.equal(attempts.length, 2); assert.equal(queries, 1); assert.equal(committed, 1);
  assert.equal((await markers(page)).length, 0);
  assert.deepEqual(fixture.unexpected, []);
  app.finish();
});

test('卡牌当前构建：刷新元信息用普通表单重填原资料，409后再查询空结果才放弃本地恢复', { timeout: 60000 }, async t => {
  const fixture = createFixtures(), current = realProject(fixture), attempts = [], key = randomUUID();
  current.set.step = 3; storeProject(fixture, current);
  const marker = { operation: 'patch_card', method: 'PATCH', path: `/api/v1/cards/work-3/cards/${current.cards[0].id}`, workId: 'work-3', cardId: current.cards[0].id, requestKey: key, expectedUpdatedAt: current.cards[0].updatedAt, fields: ['name', 'skillDescription'] };
  let queries = 0;
  const app = await openApp(t, async (request, url) => {
    if (url.pathname.startsWith('/api/v1/content-commands/')) { queries++; return { data: null }; }
    if (request.method() === 'PATCH' && url.pathname === marker.path) { attempts.push({ path: url.pathname, input: clone(request.postDataJSON()) }); return { status: 409, code: 1005, message: '原参数或版本冲突' }; }
    return fixture.handleAPI(request, url);
  });
  await fixture.initialize(app.context);
  await app.context.addInitScript(({ owner, marker }) => sessionStorage.setItem(`starpage.content-operation.card-workshop.${owner}`, JSON.stringify(marker)), { owner: fixture.data.user.id, marker });
  const { page } = app;
  page.on('dialog', dialog => dialog.accept());
  await page.goto('http://starpage.test/cards/work-3');
  const recovery = page.getByRole('dialog', { name: '内容操作核对', exact: true });
  await recovery.waitFor();
  assert.equal(attempts.length, 0);
  await recovery.getByRole('button', { name: '查询原内容操作', exact: true }).click();
  await recovery.getByRole('button', { name: '重新填写原输入', exact: true }).click();
  await page.getByLabel('卡牌名称', { exact: true }).fill('重填原卡牌名称');
  await page.getByLabel('技能描述', { exact: true }).fill('普通表单重新填写的原正文');
  await page.getByRole('button', { name: '按原资料重试', exact: true }).click();
  await page.getByText('原参数或版本冲突', { exact: true }).waitFor();
  assert.equal(attempts.length, 1);
  assert.deepEqual(Object.keys(attempts[0].input).sort(), ['expectedUpdatedAt', 'name', 'requestKey', 'skillDescription']);
  assert.equal(attempts[0].input.requestKey, key); assert.equal(attempts[0].input.expectedUpdatedAt, marker.expectedUpdatedAt);
  assert.equal((await markers(page))[0].requestKey, key);
  assert.equal(await page.getByRole('button', { name: '放弃本地恢复', exact: true }).count(), 0);
  await page.getByRole('button', { name: '查询原内容操作', exact: true }).click();
  await page.getByRole('button', { name: '放弃本地恢复', exact: true }).waitFor();
  await app.widths('/cards/reentered-original');
  await app.checkTypography();
  await app.capture('studio-card-original-reentry-mobile', false);
  await page.getByRole('button', { name: '放弃本地恢复', exact: true }).click();
  assert.equal((await markers(page)).length, 0);
  assert.equal(queries, 2); assert.equal(attempts.length, 1);
  assert.equal(await page.getByLabel('卡牌名称').inputValue(), '重填原卡牌名称');
  assert.deepEqual(fixture.unexpected, []);
  app.finish();
});
