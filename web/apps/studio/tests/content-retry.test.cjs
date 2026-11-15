const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');
const vue = require('vue');
const ts = require('typescript');
const { parse, compileScript } = require('vue/compiler-sfc');
const { randomUUID, webcrypto } = require('node:crypto');

class ApiError extends Error {
  constructor(message, status, code) { super(message); this.status = status; this.code = code; }
  get commitUnconfirmed() { return Number(this.code) === 1504; }
}
const deferred = () => { let resolve, reject; const promise = new Promise((accept, decline) => { resolve = accept; reject = decline; }); return { promise, resolve, reject }; };
const settle = async () => { await vue.nextTick(); await new Promise(setImmediate); await vue.nextTick(); };
const client = { ApiError, createRequestKey: randomUUID, formatApiError: failure => failure.message };
const timestamp = '2026-01-01T00:00:00Z';
const storageAdapter = values => ({ getItem: key => values.get(key) || null, setItem: (key, value) => values.set(key, value), removeItem: key => values.delete(key) });
function evaluate(source, requireModule, globals = {}) {
  const exports = {};
  const code = ts.transpileModule(source, { compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022 } }).outputText;
  vm.runInNewContext(code, { exports, require: requireModule, Error, console, crypto: webcrypto, ...globals });
  return exports;
}

function operations(api, values = new Map(), session = vue.reactive({ user: { id: randomUUID() }, generation: 1, signedIn: true })) {
  const module = evaluate(fs.readFileSync(path.join(__dirname, '../src/lib/content-operations.ts'), 'utf8'), name => name === 'vue' ? vue : name === '@starpage/api-client' ? client : name === './api' ? { api } : {}, { sessionStorage: storageAdapter(values) });
  const actions = module.useContentOperations({ userID: () => session.user?.id, generation: () => session.generation, storageID: 'retry-test' });
  return { actions, values, session };
}

const renderer = vue.createRenderer({ createElement: () => ({}), createText: () => ({}), createComment: () => ({}), insert() {}, remove() {}, setText() {}, setElementText() {}, patchProp() {}, parentNode: () => null, nextSibling: () => null });
function mountWorks(api, values, session) {
  const filename = path.join(__dirname, '../src/views/WorksView.vue');
  const script = compileScript(parse(fs.readFileSync(filename, 'utf8'), { filename }).descriptor, { id: 'works-content-retry' }).content;
  const storage = storageAdapter(values), messages = [], guards = {};
  const modules = {
    vue,
    'vue-router': { useRouter: () => ({ push: async () => {}, replace: async () => {} }), onBeforeRouteLeave: callback => { guards.leave = callback; } },
    '@starpage/api-client': client,
    '../lib/api': { api, downloadPrivateFile: async () => {} },
    '../stores/session': { useSessionStore: () => session },
    '../stores/toast': { useToastStore: () => ({ success: value => messages.push(value), error: value => messages.push(value), info: value => messages.push(value) }) },
  };
  const timers = new Map(); let timerID = 0;
  const globals = { sessionStorage: storage, localStorage: storage, AbortController, window: { setTimeout: callback => { const id = ++timerID; timers.set(id, callback); return id; }, clearTimeout: id => timers.delete(id), addEventListener() {}, removeEventListener() {}, confirm: () => true } };
  for (const [name, relative] of [['../lib/content-operations', '../src/lib/content-operations.ts'], ['../lib/publication', '../src/lib/publication.ts'], ['./works/print-order', '../src/views/works/print-order.ts']]) {
    modules[name] = evaluate(fs.readFileSync(path.join(__dirname, relative), 'utf8'), dependency => dependency === './api' || dependency === '../../lib/api' ? { api } : modules[dependency], globals);
  }
  const component = evaluate(script, name => modules[name] || (name.endsWith('.vue') ? {} : (() => { throw new Error('未知Works重试依赖 ' + name); })()), globals);
  let state;
  const app = renderer.createApp({ ...component.default, setup(props, context) { state = component.default.setup(props, context); return () => null; } });
  app.mount({});
  return { state, session, values, messages, guards, unmount: () => app.unmount() };
}

test('内容重试：断网保留原输入深拷贝，GET空后同键同版本显式重试仅一个在途请求', async () => {
  const abort = deferred(), accepted = deferred(), calls = [];
  let committed = 0;
  const api = {
    patch: async (url, input) => {
      calls.push({ url, input: structuredClone(input) });
      if (calls.length === 1) { input.tags.push('传输对象修改'); return abort.promise; }
      const value = await accepted.promise; committed++; return value;
    },
    get: async () => null,
  };
  const { actions, values } = operations(api);
  const original = { title: '只留内存的系列名称', description: '只留内存的简介', tags: ['原标签'], workOrder: ['work-a', 'work-b'], expectedUpdatedAt: timestamp };
  const first = actions.start({ operation: 'patch_series', path: '/api/v1/series/original-series', method: 'PATCH', seriesId: 'original-series', expectedUpdatedAt: timestamp }, original);
  original.title = '发送后修改的名称'; original.tags.push('发送后修改'); original.workOrder.reverse(); original.expectedUpdatedAt = '2026-01-01T00:00:09Z';
  abort.reject(new TypeError('Failed to fetch'));
  await first;
  assert.equal(calls.length, 1); assert.equal(committed, 0); assert.equal(actions.hasOriginalBody.value, true); assert.equal(actions.canRetry.value, false);
  const marker = JSON.parse([...values.values()][0]);
  assert.equal(marker.requestKey, calls[0].input.requestKey); assert.equal(marker.expectedUpdatedAt, timestamp);
  assert.equal(JSON.stringify(marker).includes('只留内存的'), false); assert.equal(Object.hasOwn(marker, 'body'), false);
  await actions.inspect(); assert.equal(actions.queryMissing.value, true); assert.equal(actions.canRetry.value, true); assert.equal(calls.length, 1);
  const retry = actions.retryOriginal(), racing = actions.retryOriginal();
  await racing;
  assert.equal(calls.length, 2); assert.equal(actions.submitting.value, true); assert.equal(actions.canRetry.value, false);
  assert.deepEqual(calls[1], calls[0]);
  assert.equal(actions.pending.value.seriesId, 'original-series'); assert.equal(actions.pending.value.path, '/api/v1/series/original-series');
  await actions.start({ operation: 'create_series', path: '/api/v1/series', method: 'POST' }, { title: '不得重复创建' });
  assert.equal(calls.length, 2);
  accepted.resolve({ id: 'original-series', updatedAt: '2026-01-01T00:00:01Z' });
  await retry;
  assert.equal(committed, 1); assert.equal(actions.blocked.value, false); assert.equal(values.size, 0);
});

test('内容重试：刷新仅有字段标识，重填不同输入409后保留恢复并只查询原回执', async () => {
  const calls = []; let found = false;
  const api = {
    patch: async (url, input) => { calls.push({ url, input: structuredClone(input) }); throw calls.length === 1 ? new TypeError('Failed to fetch') : new ApiError('原输入不同', 409, 1005); },
    get: async () => found ? { requestKey: calls[0].input.requestKey, operation: 'patch_series', seriesId: 'original-series', series: { id: 'original-series', title: '原名称', updatedAt: timestamp }, changed: true, updatedAt: timestamp } : null,
  };
  const first = operations(api);
  await first.actions.start({ operation: 'patch_series', path: '/api/v1/series/original-series', method: 'PATCH', seriesId: 'original-series', expectedUpdatedAt: timestamp }, { title: '原名称', tags: ['原标签'] });
  const restored = operations(api, first.values, first.session); restored.actions.restore();
  const { actions } = restored;
  assert.equal(actions.hasOriginalBody.value, false); assert.deepEqual(Array.from(actions.pending.value.fields), ['title', 'tags']);
  await actions.inspect(); await actions.retryOriginal(); assert.equal(calls.length, 1);
  await actions.retryOriginal({ title: '重填的不同名称', description: '不得增加未选择字段', expectedUpdatedAt: '2026-01-01T00:09:00Z', requestKey: randomUUID() });
  assert.equal(calls.length, 2); assert.equal(calls[1].input.requestKey, calls[0].input.requestKey); assert.equal(calls[1].input.expectedUpdatedAt, timestamp);
  assert.deepEqual(Object.keys(calls[1].input).sort(), ['expectedUpdatedAt', 'requestKey', 'title']);
  assert.equal(actions.failedStatus.value, 409); assert.equal(actions.needsCheck.value, true); assert.equal(actions.canAbandon.value, false); assert.equal(first.values.size, 1);
  found = true; await actions.inspect();
  assert.equal(calls.length, 2); assert.equal(actions.result.value.series.id, 'original-series'); assert.equal(actions.blocked.value, false); assert.equal(first.values.size, 0);
});

test('内容重试：重填冲突后必须再次GET空，明确放弃仅移除当前本地标识', async () => {
  const calls = []; let queryValue = null;
  const api = {
    patch: async (url, input) => { calls.push({ url, input: structuredClone(input) }); throw calls.length === 1 ? new TypeError('Failed to fetch') : new ApiError('原版本或输入冲突', 409, 1005); },
    get: async () => queryValue,
    request: async () => { throw new Error('放弃恢复不得发送取消请求'); },
  };
  const first = operations(api);
  await first.actions.start({ operation: 'patch_work', path: '/api/v1/works/original-work', method: 'PATCH', workId: 'original-work', expectedUpdatedAt: timestamp }, { seriesId: 'original-series' });
  first.values.set('starpage.content-operation.retry-test.other-account', 'other-account-marker');
  const { actions } = operations(api, first.values, first.session); actions.restore();
  assert.equal(actions.abandon(), false);
  queryValue = undefined; await actions.inspect(); assert.equal(actions.canRetry.value, false);
  queryValue = null; await actions.inspect(); assert.equal(actions.canRetry.value, true);
  await actions.retryOriginal({ seriesId: 'different-series' });
  assert.equal(actions.failedStatus.value, 409); assert.equal(actions.canAbandon.value, false); assert.equal(actions.abandon(), false);
  await actions.inspect(); assert.equal(actions.canAbandon.value, true);
  assert.equal(actions.abandon(), true); assert.equal(actions.pending.value, null); assert.equal(actions.blocked.value, false); assert.equal(calls.length, 2);
  assert.deepEqual([...first.values.entries()], [['starpage.content-operation.retry-test.other-account', 'other-account-marker']]);
  assert.equal(actions.abandon(), false); assert.equal(calls.length, 2);
});

test('Works重试：刷新后用类型表单重填原系列输入，同键重试不持久化正文且只提交一次', async t => {
  const values = new Map(), session = vue.reactive({ user: { id: randomUUID() }, generation: 1, signedIn: true });
  const accepted = deferred(), calls = []; let created;
  const api = {
    get: async url => url.startsWith('/api/v1/content-commands/') ? null : { items: [], series: created ? [created] : [], total: 0 },
    post: async (url, input) => { calls.push({ url, input: structuredClone(input) }); if (calls.length === 1) throw new TypeError('Failed to fetch'); created = await accepted.promise; return created; },
  };
  const original = mountWorks(api, values, session); await settle();
  original.state.openSeriesDialog(); original.state.seriesTitle.value = '  原系列名称  '; original.state.seriesDescription.value = '  原系列简介  '; original.state.seriesTags.value = '原标签、第二标签';
  await original.state.createSeries(); assert.equal(calls.length, 1);
  const marker = JSON.parse([...values.values()][0]);
  assert.equal(Object.hasOwn(marker, 'body'), false); assert.equal(Object.hasOwn(marker, 'title'), false); assert.equal(JSON.stringify(marker).includes('原系列名称'), false);
  original.unmount();
  const page = mountWorks(api, values, session); t.after(page.unmount); await settle();
  assert.equal(page.state.contentAction.hasOriginalBody, false); assert.equal(page.state.seriesTitle.value, ''); assert.equal(calls.length, 1);
  await page.state.inspectContentOperation(); page.state.reenterContentInput();
  assert.equal(page.state.contentReentry.value, true); assert.deepEqual(Array.from(page.state.contentRetryFields.value), ['title', 'description', 'tags']);
  assert.equal(Object.hasOwn(page.state.contentRetryForm, 'json'), false);
  Object.assign(page.state.contentRetryForm, { title: '  原系列名称  ', description: '  原系列简介  ', tags: '原标签，第二标签' });
  const retry = page.state.retryEnteredContent(), racing = page.state.retryEnteredContent(); await racing;
  assert.equal(calls.length, 2); assert.deepEqual(calls[1], calls[0]); assert.equal(page.state.contentAction.pending.path, '/api/v1/series'); assert.equal(page.state.contentAction.submitting, true);
  assert.equal(JSON.stringify([...values.values()]).includes('原系列名称'), false);
  accepted.resolve({ id: 'created-original-series', title: '原系列名称', description: '原系列简介', tags: ['原标签', '第二标签'], updatedAt: timestamp });
  await retry; await settle();
  assert.equal(calls.length, 2); assert.equal(page.state.contentAction.blocked, false); assert.equal(page.state.series.value[0].id, 'created-original-series'); assert.equal(values.size, 0);
});

test('Works重试：账号或会话代次更新隔离迟到重试结果，当前表单与恢复标识不被旧结果清除', async t => {
  for (const sameOwner of [false, true]) {
    const ownerA = randomUUID(), ownerB = sameOwner ? ownerA : randomUUID();
    const values = new Map(), session = vue.reactive({ user: { id: ownerA }, generation: 1, signedIn: true });
    const response = deferred(), calls = [];
    const currentSeries = { id: 'current-session-series', ownerId: ownerB, title: '当前会话系列', updatedAt: timestamp };
    const api = {
      get: async url => url.startsWith('/api/v1/content-commands/') ? null : { items: [], series: session.generation === 1 ? [] : [currentSeries], total: 0 },
      post: async (url, input) => { calls.push({ url, input: structuredClone(input) }); if (calls.length === 1) throw new TypeError('Failed to fetch'); return response.promise; },
    };
    const page = mountWorks(api, values, session); t.after(page.unmount); await settle();
    page.state.openSeriesDialog(); page.state.seriesTitle.value = '旧会话原系列'; await page.state.createSeries(); await page.state.inspectContentOperation();
    const pendingKey = page.state.contentAction.pending.requestKey, retry = page.state.retryContentOperation();
    assert.equal(calls.length, 2); assert.equal(calls[1].input.requestKey, pendingKey);
    Object.assign(page.state.contentRetryForm, { title: '旧账号重填名称', description: '旧账号重填简介', tags: '旧账号标签', seriesId: 'old-account-series', coverUrl: '/assets/old-account-cover.png', status: 'published', workOrder: 'old-account-work' });
    session.user = { id: ownerB }; session.generation = 2; await settle();
    assert.deepEqual({ ...page.state.contentRetryForm }, { title: '', description: '', tags: '', seriesId: '', coverUrl: '', status: 'draft', workOrder: '' });
    page.state.seriesTitle.value = '当前会话未发送的新输入';
    response.resolve({ id: 'old-retry-result', ownerId: ownerA, title: '旧会话原系列', updatedAt: timestamp });
    await retry; await settle();
    assert.equal(page.state.seriesTitle.value, '当前会话未发送的新输入'); assert.equal(page.state.series.value[0].id, currentSeries.id);
    assert.equal(page.state.contentAction.result, null); assert.equal(page.messages.length, 0); assert.equal(calls.length, 2);
    const oldMarker = JSON.parse(values.get(`starpage.content-operation.works.${ownerA}`));
    assert.equal(oldMarker.requestKey, pendingKey); assert.equal(Object.hasOwn(oldMarker, 'body'), false);
    if (!sameOwner) assert.equal(page.state.contentAction.pending, null);
    else { assert.equal(page.state.contentAction.pending.requestKey, pendingKey); assert.equal(page.state.contentAction.hasOriginalBody, false); }
  }
});
