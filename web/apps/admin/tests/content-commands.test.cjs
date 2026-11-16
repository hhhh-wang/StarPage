const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');
const vue = require('vue');
const ts = require('typescript');
const { parse, compileScript } = require('vue/compiler-sfc');
const { randomUUID } = require('node:crypto');

class ApiError extends Error { constructor(message, status, code) { super(message); this.status = status; this.code = code; } get commitUnconfirmed() { return this.code === 1504; } }
const settle = async () => { await vue.nextTick(); await new Promise(setImmediate); await vue.nextTick(); };
const deferred = () => { let resolve, reject; const promise = new Promise((a, b) => { resolve = a; reject = b; }); return { promise, resolve, reject }; };
function evaluate(source, requireModule, globals = {}) { const exports = {}; vm.runInNewContext(ts.transpileModule(source, { compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022 } }).outputText, { exports, require: requireModule, console, URL, ...globals }); return exports; }
const renderer = vue.createRenderer({ createElement: () => ({}), createText: () => ({}), createComment: () => ({}), insert() {}, remove() {}, setText() {}, setElementText() {}, patchProp() {}, parentNode: () => null, nextSibling: () => null });
const work = () => ({ id: 'work-test', ownerId: 'author-test', ownerName: '作者', title: '待整理作品', type: 'book', status: 'draft', tags: [], style: '原风格', ageRange: '', seriesId: '', updatedAt: '2026-01-01T00:00:00.123456789Z', pageCount: 1 });
const series = () => ({ id: 'series-test', ownerId: 'author-test', title: '作者系列', description: '服务器说明', tags: [], status: 'draft', featured: true, sort: 9, updatedAt: '2026-01-01T00:00:00.123456789Z' });
function harness(api, options = {}) {
  const storage = options.storage || new Map();
  const session = options.session || vue.reactive({ admin: { id: 'content-admin-test' }, generation: 0, signedIn: true, can: () => true });
  const sessionStorage = { getItem: key => storage.get(key) || null, setItem: (key, value) => storage.set(key, value), removeItem: key => storage.delete(key) };
  const modules = { vue, '@starpage/api-client': { ApiError, createRequestKey: randomUUID, formatApiError: error => error.message }, './api': { api } };
  const content = evaluate(fs.readFileSync(path.join(__dirname, '../src/lib/content-operations.ts'), 'utf8'), name => modules[name], { sessionStorage });
  return { api, storage, session, sessionStorage, content, modules };
}
function mount(file, api, options = {}) {
  const env = harness(api, options), guards = {};
  const filename = path.join(__dirname, '../src/views', file + '.vue'), script = compileScript(parse(fs.readFileSync(filename, 'utf8'), { filename }).descriptor, { id: file }).content;
  const values = evaluate(fs.readFileSync(path.join(__dirname, '../src/views/billing/values.ts'), 'utf8'), () => {});
  const schema = evaluate(fs.readFileSync(path.join(__dirname, '../src/views/cms/schema.ts'), 'utf8'), () => {});
  const modules = { ...env.modules, 'vue-router': { onBeforeRouteLeave: fn => { guards.leave = fn; } }, '../lib/api': { api, API_BASE_URL: 'https://api.example.invalid', SITE_BASE_URL: 'https://site.example.invalid' }, '../lib/content-operations': env.content, '../stores/session': { useAdminSession: () => env.session }, '../lib/download': { downloadFile: async () => {} }, './billing/values': values, './cms/schema': schema, './cms/rich-text': { safeURL: () => true, cleanHTML: value => value, previewHTML: value => value } };
  modules['../lib/moderation'] = evaluate(fs.readFileSync(path.join(__dirname, '../src/lib/moderation.ts'), 'utf8'), name => name === './api' ? { api } : {}, { sessionStorage: env.sessionStorage });
  const component = evaluate(script, name => modules[name] || (name.endsWith('.vue') || name.endsWith('.css') ? {} : (() => { throw new Error(name); })()), { sessionStorage: env.sessionStorage, window: { location: { href: 'https://admin.example.invalid/' }, addEventListener() {}, removeEventListener() {}, confirm: () => true } });
  let state; const app = renderer.createApp({ ...component.default, setup(props, context) { state = component.default.setup(props, context); return () => null; } }); app.mount({});
  return { ...env, state, guards, unmount: () => app.unmount() };
}

test('平台整理原请求：只有成功空查询开放重试，正文同字节且429/409保留原标识', async () => {
  const writes = [], response = deferred(); let queryFails = true, status = 429;
  const env = harness({ get: async () => { if (queryFails) throw new ApiError('读取失败', 503, 1507); return null; }, patch: async (_path, input) => { writes.push(JSON.stringify(input)); if (writes.length === 1) throw new TypeError('未送达'); if (writes.length === 2) return response.promise; throw new ApiError('同一标识输入不同', status, 1409); } });
  const actions = env.content.useAdminContentOperations({ adminID: () => env.session.admin.id, generation: () => env.session.generation, storageID: 'test', canWrite: () => true });
  const input = { style: '只在内存的分类', tags: ['阅读'] }; await actions.start({ operation: 'curate_work', workId: work().id, expectedUpdatedAt: work().updatedAt }, input); input.style = '后来输入';
  assert.equal(actions.canRetry.value, false); await actions.inspect(); assert.equal(actions.canRetry.value, false); assert.equal(actions.queryFailedStatus.value, 503);
  queryFails = false; await actions.inspect(); assert.equal(actions.canRetry.value, true);
  const retry = actions.retryOriginal(); await actions.retryOriginal(); assert.equal(writes.length, 2); assert.equal(writes[1], writes[0]); response.reject(new ApiError('限流', 429, 1429)); await retry;
  assert.equal(actions.pending.value.requestKey, JSON.parse(writes[0]).requestKey); assert.equal(env.storage.size, 1); assert.equal(actions.canRetry.value, false);
  status = 409; await actions.inspect(); await actions.retryOriginal({ style: '重填内容', tags: ['阅读'] }); assert.equal(env.storage.size, 1); assert.equal(actions.canAbandon.value, false);
  await actions.inspect(); assert.equal(actions.canAbandon.value, true); assert.equal(JSON.stringify([...env.storage.values()]).includes('只在内存的分类'), false); actions.reset(); assert.equal(actions.hasOriginalBody.value, false);
});

test('平台作品整理：刷新重填普通资料，同key原版本重试且不自动新写入', async t => {
  const storage = new Map(), writes = []; let current = work();
  const api = { get: async path => path.includes('/content-commands/') ? null : path.endsWith('/series') || path.endsWith('/works') ? [] : { work: current }, patch: async (_path, input) => { writes.push(structuredClone(input)); if (writes.length === 1) throw new ApiError('事务未确认', 503, 1504); current = { ...current, ...input, updatedAt: '2026-01-01T00:00:01Z' }; return current; } };
  const first = mount('WorksView', api, { storage }); await settle(); first.state.openAction('edit', work()); await settle(); first.state.form.style = '当初提交的分类'; first.state.confirmed.value = true; await first.state.execute(); first.unmount();
  const page = mount('WorksView', api, { storage }); t.after(page.unmount); await settle(); await page.state.execute(); assert.equal(writes.length, 1);
  await page.state.inspectContent(); await page.state.editContent(); assert.equal(page.state.contentEditing.value, true); page.state.form.style = '当初提交的分类'; page.state.confirmed.value = true; await page.state.execute();
  assert.deepEqual(writes[1], writes[0]); assert.equal(writes[1].expectedUpdatedAt, work().updatedAt); assert.equal(page.state.actionOpen.value, false); assert.equal(storage.size, 0);
});

test('平台作品整理：原回执先核对，再读当前资料，保留本页尚未提交的新分类', async t => {
  let key, found = false, writes = 0; const current = { ...work(), style: '后来服务器分类', updatedAt: '2026-01-01T00:00:03Z' };
  const page = mount('WorksView', { get: async path => path.includes('/content-commands/') ? found ? { requestKey: key, operation: 'curate_work', workId: work().id, work: { ...work(), style: '原请求分类', updatedAt: '2026-01-01T00:00:01Z' }, changed: true, updatedAt: '2026-01-01T00:00:01Z' } : null : path.endsWith('/series') || path.endsWith('/works') ? [] : { work: current }, patch: async (_path, input) => { writes++; key = input.requestKey; throw new ApiError('未确认', 503, 1504); } }); t.after(page.unmount); await settle();
  page.state.openAction('edit', work()); await settle(); page.state.form.style = '原请求分类'; page.state.confirmed.value = true; await page.state.execute();
  await page.state.inspectContent(); await page.state.editContent(); page.state.form.style = '本页新分类'; found = true; await page.state.inspectContent();
  assert.equal(writes, 1); assert.equal(page.state.contentOriginal.value.work.style, '原请求分类'); assert.equal(page.state.contentCurrent.value.style, current.style); assert.equal(page.state.form.style, '本页新分类');
  page.state.keepContentDraft(); assert.equal(page.state.targets.value[0].updatedAt, current.updatedAt); assert.equal(page.state.form.style, '本页新分类'); assert.equal(page.state.confirmed.value, false);
});

test('平台系列整理：刷新后普通表单重填，保留纳秒条件、显式false与零排序', async t => {
  const storage = new Map(), writes = []; let current = series();
  const api = { get: async path => path.includes('/content-commands/') ? null : path.endsWith('/series') ? [{ series: current, published: 0, drafts: 0 }] : [], patch: async (_path, input) => { writes.push(structuredClone(input)); if (writes.length === 1) throw new ApiError('系列未确认', 503, 1504); current = { ...current, ...input, updatedAt: '2026-01-01T00:00:01Z' }; return current; } };
  const first = mount('CmsView', api, { storage }); await settle(); first.state.active.value = 'series'; await settle(); first.state.open('edit', { id: current.id, name: current.title, data: current }); first.state.form.description = '当初提交的说明'; first.state.form.featured = 'false'; first.state.form.sort = '0'; first.state.confirmed.value = true; await first.state.save(); first.unmount();
  const page = mount('CmsView', api, { storage }); t.after(page.unmount); await settle(); await page.state.inspectSeries(); await page.state.editSeries(); assert.equal(page.state.seriesEditing.value, true);
  page.state.form.description = '当初提交的说明'; page.state.form.featured = 'false'; page.state.form.sort = '0'; page.state.confirmed.value = true; await page.state.save();
  assert.deepEqual(writes[1], writes[0]); assert.equal(writes[1].expectedUpdatedAt, series().updatedAt); assert.equal(writes[1].featured, false); assert.equal(writes[1].sort, 0); assert.equal(storage.size, 0); assert.equal(page.state.modalOpen.value, false);
});

test('平台整理账号切换：迟到回复不关闭新界面，旧标识按管理员隔离且正文清空', async t => {
  const response = deferred(); const session = vue.reactive({ admin: { id: 'first-admin' }, generation: 0, signedIn: true, can: () => true });
  const page = mount('WorksView', { get: async path => path.endsWith('/series') || path.endsWith('/works') ? [] : { work: work() }, patch: async () => response.promise }, { session }); t.after(page.unmount); await settle();
  page.state.openAction('edit', work()); await settle(); page.state.form.style = '旧账号未提交资料'; page.state.confirmed.value = true; const task = page.state.execute();
  session.admin = { id: 'second-admin' }; session.generation++; await settle(); response.resolve({ ...work(), updatedAt: '2026-01-01T00:00:01Z' }); await task;
  assert.equal(page.state.form.style, ''); assert.equal(page.state.contentAction.pending.value, null); assert.equal(page.state.contentAction.hasOriginalBody.value, false); assert.equal(page.state.contentOriginal.value, null); assert.equal(page.state.actionOpen.value, false);
  assert.equal(page.storage.size, 1); assert.equal([...page.storage.keys()][0].endsWith('.first-admin'), true); assert.equal(JSON.stringify([...page.storage.values()]).includes('旧账号未提交资料'), false);
});

test('平台恢复缺失目标：原结果确切为空且授权当前读取证明缺失才可结束本地恢复', async t => {
  const original = { requestKey: 'missing-target-original', operation: 'curate_work', workId: work().id, expectedUpdatedAt: work().updatedAt, fields: ['style'] };
  const storage = new Map([['starpage.admin.content-operation.works.content-admin-test', JSON.stringify(original)]]);
  let queryFails = true, targetStatus = 403, targetReads = 0, writes = 0;
  const page = mount('WorksView', {
    get: async path => {
      if (path.includes('/content-commands/')) { if (queryFails) throw new ApiError('原结果读取失败', 503, 1507); return null; }
      if (path.endsWith('/works') || path.endsWith('/series')) return [];
      targetReads++; throw new ApiError('当前记录无法读取', targetStatus, 1404);
    },
    patch: async () => { writes++; },
  }, { storage }); t.after(page.unmount); await settle();
  assert.equal(page.state.contentAction.markTargetMissing(original.requestKey, original.workId), false);
  await page.state.editContent(); assert.equal(targetReads, 0);
  await page.state.inspectContent(); await page.state.editContent(); assert.equal(targetReads, 0); assert.equal(page.state.contentAction.canAbandon.value, false);
  queryFails = false; await page.state.inspectContent(); await page.state.editContent();
  assert.equal(targetReads, 1); assert.equal(page.state.contentAction.canAbandon.value, false); assert.equal(storage.size, 1);
  targetStatus = 404; await page.state.editContent();
  assert.equal(page.state.contentAction.targetMissing.value, true); assert.equal(page.state.contentAction.canAbandon.value, true);
  page.state.abandonContent(); await settle();
  assert.equal(storage.size, 0); assert.equal(page.state.contentAction.pending.value, null); assert.equal(page.state.needsCheck.value, false); assert.equal(page.state.actionOpen.value, false); assert.equal(page.state.form.style, ''); assert.equal(writes, 0);

  const seriesStorage = new Map([['starpage.admin.content-operation.cms-series.content-admin-test', JSON.stringify({ requestKey: 'missing-series-original', operation: 'curate_series', seriesId: series().id, expectedUpdatedAt: series().updatedAt, fields: ['description'] })]]);
  let listFails = true;
  const cmsPage = mount('CmsView', { get: async path => { if (path.includes('/content-commands/')) return null; if (path.endsWith('/series') && listFails) throw new ApiError('系列权限不足', 403, 1403); return []; }, patch: async () => { writes++; } }, { storage: seriesStorage }); t.after(cmsPage.unmount); await settle();
  await cmsPage.state.inspectSeries(); await cmsPage.state.editSeries(); assert.equal(cmsPage.state.seriesAction.canAbandon.value, false); assert.equal(seriesStorage.size, 1);
  listFails = false; await cmsPage.state.editSeries(); assert.equal(cmsPage.state.seriesAction.targetMissing.value, true); assert.equal(cmsPage.state.seriesAction.canAbandon.value, true);
  cmsPage.state.abandonSeries(); await settle(); assert.equal(seriesStorage.size, 0); assert.equal(cmsPage.state.modalOpen.value, false); assert.equal(cmsPage.state.pending.value, null); assert.equal(writes, 0);
});
