const test = require('node:test');
const assert = require('node:assert/strict');
const { openApp } = require('./browser-helper.cjs');
const { createFixtures } = require('./studio-fixtures.cjs');

test('创作向导构建：创建未确认后刷新只核对原请求，不重复创建', { timeout: 45000 }, async t => {
  const fixture = createFixtures(); let key, writes = 0, find = false;
  const app = await openApp(t, async (request, url) => {
    if (url.pathname === '/api/v1/works' && request.method() === 'POST') { writes++; key = request.postDataJSON().requestKey; assert.ok(key); return { status: 503, code: 1504, message: '创建结果尚未确认' }; }
    if (url.pathname.startsWith('/api/v1/content-commands/')) return { data: find ? { requestKey: key, operation: 'create_work', workId: 'work-1', work: fixture.data.details['work-1'].work, book: fixture.data.details['work-1'].book, changed: true, updatedAt: fixture.data.details['work-1'].work.updatedAt } : null };
    return fixture.handleAPI(request, url);
  });
  await fixture.initialize(app.context); const { page } = app;
  await page.goto('http://starpage.test/create/book'); await page.getByLabel(/^故事主题/).fill('只在当前页面保留的创作主题');
  await page.getByRole('button', { name: '创建星页，进入故事创作', exact: true }).click();
  let dialog = page.getByRole('dialog', { name: '内容操作核对', exact: true }); await dialog.getByRole('button', { name: '查询原内容操作', exact: true }).waitFor();
  assert.equal(writes, 1);
  const stored = await page.evaluate(() => Object.entries(sessionStorage).filter(([key]) => key.startsWith('starpage.content-operation.book-wizard.')).map(([, value]) => JSON.parse(value)));
  assert.equal(stored.length, 1); assert.equal(stored[0].requestKey, key); assert.equal(JSON.stringify(stored).includes('只在当前页面保留的创作主题'), false); assert.equal(Object.hasOwn(stored[0], 'body'), false);
  await app.widths('/create/book original command', dialog); await app.capture('studio-book-create-original-mobile', false);
  await page.reload(); dialog = page.getByRole('dialog', { name: '内容操作核对', exact: true }); await dialog.getByRole('button', { name: '查询原内容操作', exact: true }).waitFor(); assert.equal(writes, 1);
  await dialog.getByRole('button', { name: '查询原内容操作', exact: true }).click(); await dialog.getByText('暂未查到原操作结果，请继续查询；本页不会自动重新提交。', { exact: true }).waitFor(); assert.equal(writes, 1);
  find = true; await dialog.getByRole('button', { name: '查询原内容操作', exact: true }).click(); await page.waitForURL(url => url.pathname === '/create/book/work-1'); await page.getByLabel('故事正文', { exact: true }).waitFor();
  assert.equal(writes, 1); assert.equal(await page.evaluate(() => Object.keys(sessionStorage).filter(key => key.startsWith('starpage.content-operation.book-wizard.')).length), 0);
  assert.deepEqual(fixture.unexpected, []); app.finish();
});

test('创作向导构建：原保存查询不覆盖新稿，读取当前版本后显式保存', { timeout: 45000 }, async t => {
  const fixture = createFixtures(), initial = structuredClone(fixture.data.details['work-1'].book); let original = null, find = false; const writes = [];
  const app = await openApp(t, async (request, url) => {
    if (url.pathname === '/api/v1/works/work-1/book' && request.method() === 'PATCH') {
      const input = request.postDataJSON(); writes.push(structuredClone(input));
      const book = { ...structuredClone(initial), ...input, updatedAt: writes.length === 1 ? '2026-03-01T00:00:01Z' : '2026-03-01T00:00:02Z' }; delete book.requestKey; delete book.expectedUpdatedAt;
      fixture.data.details['work-1'].book = book;
      if (writes.length === 1) { original = { requestKey: input.requestKey, operation: 'patch_book', workId: 'work-1', book: structuredClone(book), changed: true, updatedAt: book.updatedAt }; return { status: 503, code: 1504, message: '故事保存未确认' }; }
      return { data: book };
    }
    if (url.pathname.startsWith('/api/v1/content-commands/')) return { data: find ? original : null };
    return fixture.handleAPI(request, url);
  });
  await fixture.initialize(app.context); const { page } = app;
  await page.goto('http://starpage.test/create/book/work-1'); const story = page.getByLabel('故事正文', { exact: true }); await story.fill('本次已发送的故事');
  await page.getByRole('button', { name: '保存', exact: true }).first().click();
  const dialog = page.getByRole('dialog', { name: '内容操作核对', exact: true }); await dialog.getByRole('button', { name: '查询原内容操作', exact: true }).waitFor();
  assert.equal(writes.length, 1); await story.evaluate(element => { element.value = '原请求完成后继续保留的新稿'; element.dispatchEvent(new Event('input', { bubbles: true })); });
  await dialog.getByRole('button', { name: '查询原内容操作', exact: true }).click(); await dialog.getByText('暂未查到原操作结果，请继续查询；本页不会自动重新提交。', { exact: true }).waitFor(); assert.equal(writes.length, 1);
  find = true; await dialog.getByRole('button', { name: '查询原内容操作', exact: true }).click(); await dialog.waitFor({ state: 'hidden' }); await page.getByText('服务器当前故事', { exact: true }).waitFor();
  assert.equal(await story.inputValue(), '原请求完成后继续保留的新稿'); assert.equal(writes.length, 1);
  await page.getByRole('button', { name: '使用本页内容再次保存', exact: true }).click();
  await page.getByText(/已保存 ·/).first().waitFor(); assert.equal(writes.length, 2); assert.equal(writes[1].expectedUpdatedAt, original.book.updatedAt); assert.notEqual(writes[0].requestKey, writes[1].requestKey);
  await app.widths('/create/book current version'); await app.capture('studio-book-command-current-mobile', false);
  assert.deepEqual(fixture.unexpected, []); app.finish();
});

test('创作向导构建：角色未确认原结果核对后只保留同一个角色', { timeout: 45000 }, async t => {
  const fixture = createFixtures(); fixture.data.details['work-1'].book.characters = [];
  let original, creates = 0; const writes = [];
  const app = await openApp(t, async (request, url) => {
    if (url.pathname === '/api/v1/works/work-1/characters' && request.method() === 'POST') {
      creates++; const input = request.postDataJSON();
      const created = { id: 'original-created-character', ownerId: 'user-test', ...input, bookUpdatedAt: '2026-03-01T00:00:03Z' }; delete created.requestKey; delete created.expectedUpdatedAt;
      original = { requestKey: input.requestKey, operation: 'add_character', workId: 'work-1', characterId: created.id, character: created, changed: true, updatedAt: created.bookUpdatedAt };
      const { bookUpdatedAt, ...character } = created; fixture.data.details['work-1'].book.characters = [character]; fixture.data.details['work-1'].book.updatedAt = bookUpdatedAt;
      return { status: 503, code: 1504, message: '角色创建未确认' };
    }
    if (url.pathname.startsWith('/api/v1/content-commands/')) return { data: original };
    if (url.pathname === '/api/v1/works/work-1/book' && request.method() === 'PATCH') { const input = request.postDataJSON(); writes.push(input); return { data: { ...fixture.data.details['work-1'].book, ...input, updatedAt: '2026-03-01T00:00:04Z' } }; }
    return fixture.handleAPI(request, url);
  });
  await fixture.initialize(app.context); const { page } = app;
  await page.goto('http://starpage.test/create/book/work-1'); await page.getByRole('button', { name: /角色.*让角色被记住/ }).click();
  await page.getByRole('button', { name: '添加第一个角色', exact: true }).click();
  const editor = page.getByRole('dialog', { name: '添加一个角色', exact: true }); await editor.getByLabel('角色名称 必填', { exact: true }).fill('新的观察员'); await editor.getByRole('button', { name: '保存角色', exact: true }).click();
  const dialog = page.getByRole('dialog', { name: '内容操作核对', exact: true }); await dialog.getByRole('button', { name: '查询原内容操作', exact: true }).waitFor(); assert.equal(creates, 1);
  await dialog.getByRole('button', { name: '查询原内容操作', exact: true }).click(); await dialog.waitFor({ state: 'hidden' });
  const existingEditor = page.getByRole('dialog', { name: '编辑角色设定', exact: true }); await existingEditor.getByRole('button', { name: '保存角色', exact: true }).click(); await existingEditor.waitFor({ state: 'hidden' });
  assert.equal(creates, 1); assert.equal(writes.at(-1).characters.filter(value => value.id === 'original-created-character').length, 1); assert.equal(Object.hasOwn(writes.at(-1).characters[0], 'bookUpdatedAt'), false);
  assert.deepEqual(fixture.unexpected, []); app.finish();
});

test('创作向导构建：网络未送达后查询空结果，显式同字节重试只提交一次并保留新稿', { timeout: 45000 }, async t => {
  const fixture = createFixtures(), bytes = []; let accepted = 0, releaseAbort, releaseReply, notifyFirst;
  const abortGate = new Promise(resolve => { releaseAbort = resolve; }), firstSeen = new Promise(resolve => { notifyFirst = resolve; });
  const replyGate = new Promise(resolve => { releaseReply = resolve; });
  const app = await openApp(t, async (request, url) => {
    if (url.pathname === '/api/v1/works/work-1/book' && request.method() === 'PATCH') {
      bytes.push(request.postData());
      if (bytes.length === 1) { notifyFirst(); await abortGate; return { abort: 'failed' }; }
      accepted++; const input = request.postDataJSON();
      const book = { ...fixture.data.details['work-1'].book, ...input, updatedAt: '2026-03-01T00:00:02Z' }; delete book.requestKey; delete book.expectedUpdatedAt;
      fixture.data.details['work-1'].book = book; await replyGate; return { data: book };
    }
    if (url.pathname.startsWith('/api/v1/content-commands/')) return { data: null };
    return fixture.handleAPI(request, url);
  });
  await fixture.initialize(app.context); const { page } = app;
  await page.goto('http://starpage.test/create/book/work-1'); const story = page.getByLabel('故事正文', { exact: true }); await story.fill('未送达的原请求正文');
  await page.getByRole('button', { name: '保存', exact: true }).first().click(); await firstSeen;
  assert.equal(await story.isEnabled(), true); await story.fill('请求期间继续保留的新稿'); releaseAbort();
  const dialog = page.getByRole('dialog', { name: '内容操作核对', exact: true }); await dialog.getByRole('button', { name: '查询原内容操作', exact: true }).waitFor(); assert.equal(accepted, 0);
  assert.equal(await dialog.getByRole('button', { name: '使用原请求重试', exact: true }).count(), 0);
  await dialog.getByRole('button', { name: '查询原内容操作', exact: true }).click();
  const retry = dialog.getByRole('button', { name: '使用原请求重试', exact: true }); await retry.waitFor(); assert.equal(bytes.length, 1);
  await app.widths('/create/book explicit original retry', dialog); await app.capture('studio-book-original-retry-mobile', false);
  await retry.click(); const busyRetry = dialog.getByRole('button', { name: '正在提交原请求…', exact: true }); await busyRetry.waitFor();
  assert.equal(await busyRetry.isDisabled(), true); await busyRetry.evaluate(button => button.click()); assert.equal(bytes.length, 2); assert.equal(accepted, 1); assert.equal(bytes[1], bytes[0]); releaseReply();
  await dialog.waitFor({ state: 'hidden' }); await page.getByText('服务器当前故事', { exact: true }).waitFor();
  assert.equal(await story.inputValue(), '请求期间继续保留的新稿'); assert.equal(fixture.data.details['work-1'].book.story, '未送达的原请求正文');
  assert.equal(await page.evaluate(() => Object.keys(sessionStorage).filter(key => key.startsWith('starpage.content-operation.book-wizard.')).length), 0);
  assert.equal(bytes.length, 2); assert.deepEqual(fixture.unexpected, []); app.finish();
});

test('创作向导构建：刷新后普通表单重填原主题与角色，同key恢复两种创建', { timeout: 45000 }, async t => {
  const fixture = createFixtures(), creates = [], characters = []; let createdCount = 0, characterCount = 0, time = 0;
  const nextTime = () => `2026-03-01T00:00:${String(++time).padStart(2, '0')}Z`;
  const app = await openApp(t, async (request, url) => {
    if (url.pathname === '/api/v1/works' && request.method() === 'POST') {
      const input = request.postDataJSON(); creates.push(structuredClone(input)); if (creates.length === 1) return { abort: 'failed' };
      createdCount++; const detail = fixture.data.details['work-1'], updatedAt = nextTime();
      detail.work = { ...detail.work, title: input.title, style: input.style, updatedAt };
      detail.book = { ...detail.book, step: 1, theme: input.theme, genre: input.genre, ageRange: input.ageRange, language: input.language, story: '', characters: [], shots: [], updatedAt };
      return { data: detail };
    }
    if (url.pathname === '/api/v1/works/work-1/book' && request.method() === 'PATCH') {
      const input = request.postDataJSON(), detail = fixture.data.details['work-1']; assert.equal(input.expectedUpdatedAt, detail.book.updatedAt);
      detail.book = { ...detail.book, ...input, updatedAt: nextTime() }; delete detail.book.requestKey; delete detail.book.expectedUpdatedAt; return { data: detail.book };
    }
    if (url.pathname === '/api/v1/works/work-1/characters' && request.method() === 'POST') {
      const input = request.postDataJSON(); characters.push(structuredClone(input)); if (characters.length === 1) return { abort: 'failed' };
      characterCount++; const created = { ...input, id: 'reentered-book-character', bookUpdatedAt: nextTime() }; delete created.requestKey; delete created.expectedUpdatedAt;
      const { bookUpdatedAt, ...character } = created; fixture.data.details['work-1'].book.characters = [character]; fixture.data.details['work-1'].book.updatedAt = bookUpdatedAt; return { data: created };
    }
    if (url.pathname.startsWith('/api/v1/content-commands/')) return { data: null };
    return fixture.handleAPI(request, url);
  });
  await fixture.initialize(app.context); const { page } = app;
  await page.goto('http://starpage.test/create/book'); await page.getByLabel(/^故事主题/).fill('刷新后重新填写的原主题');
  await page.getByRole('button', { name: '创建星页，进入故事创作', exact: true }).click();
  let recovery = page.getByRole('dialog', { name: '内容操作核对', exact: true }); await recovery.waitFor(); await page.reload();
  recovery = page.getByRole('dialog', { name: '内容操作核对', exact: true }); await recovery.getByRole('button', { name: '查询原内容操作', exact: true }).click();
  await recovery.getByRole('button', { name: '重新填写原输入', exact: true }).click(); await recovery.waitFor({ state: 'hidden' });
  const theme = page.getByLabel(/^故事主题/); assert.equal(await theme.isEnabled(), true); assert.equal(await theme.inputValue(), ''); await theme.fill('刷新后重新填写的原主题');
  await page.locator('.start-form-card').getByRole('button', { name: '使用重填内容重试原请求', exact: true }).click(); await page.waitForURL(url => url.pathname === '/create/book/work-1');
  assert.deepEqual(creates[1], creates[0]); assert.equal(createdCount, 1);
  await page.getByRole('button', { name: /角色.*让角色被记住/ }).click(); await page.getByRole('button', { name: '添加第一个角色', exact: true }).click();
  let editor = page.getByRole('dialog', { name: '添加一个角色', exact: true }); await editor.getByLabel('角色名称 必填', { exact: true }).fill('重新填写的观察员'); await editor.getByRole('button', { name: '保存角色', exact: true }).click();
  recovery = page.getByRole('dialog', { name: '内容操作核对', exact: true }); await recovery.waitFor(); await page.reload();
  recovery = page.getByRole('dialog', { name: '内容操作核对', exact: true }); await recovery.getByRole('button', { name: '查询原内容操作', exact: true }).click(); await recovery.getByRole('button', { name: '重新填写原输入', exact: true }).click();
  editor = page.getByRole('dialog', { name: '添加一个角色', exact: true }); const name = editor.getByLabel('角色名称 必填', { exact: true }); assert.equal(await name.isEnabled(), true); await name.fill('重新填写的观察员');
  await app.widths('/create/book reentered original character', editor); await app.capture('studio-book-reentered-character-mobile', false);
  await editor.getByRole('button', { name: '使用重填内容重试原请求', exact: true }).click();
  const confirmed = page.getByRole('dialog', { name: '编辑角色设定', exact: true }); await confirmed.getByRole('button', { name: '保存角色', exact: true }).waitFor();
  assert.deepEqual(characters[1], characters[0]); assert.equal(characterCount, 1); assert.equal(fixture.data.details['work-1'].book.characters.length, 1);
  assert.equal(await page.evaluate(() => Object.keys(sessionStorage).filter(key => key.startsWith('starpage.content-operation.book-wizard.')).length), 0);
  await confirmed.getByRole('button', { name: '取消', exact: true }).click(); assert.deepEqual(fixture.unexpected, []); app.finish();
});
