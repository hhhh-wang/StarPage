const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');
const vue = require('vue');
const ts = require('typescript');
const { parse, compileScript } = require('vue/compiler-sfc');
const { randomUUID, webcrypto } = require('node:crypto');

class ApiError extends Error { constructor(message, status, code) { super(message); this.status = status; this.code = code; } get commitUnconfirmed() { return Number(this.code) === 1504; } }
const settle = async () => { await vue.nextTick(); await new Promise(setImmediate); await vue.nextTick(); };
const deferred = () => { let resolve, reject; const promise = new Promise((a, b) => { resolve = a; reject = b; }); return { promise, resolve, reject }; };
function evaluate(source, requireModule, globals = {}) { const exports = {}; vm.runInNewContext(ts.transpileModule(source, { compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022 } }).outputText, { exports, require: requireModule, Error, console, crypto: webcrypto, ...globals }); return exports; }
const renderer = vue.createRenderer({ createElement: () => ({}), createText: () => ({}), createComment: () => ({}), insert() {}, remove() {}, setText() {}, setElementText() {}, patchProp() {}, parentNode: () => null, nextSibling: () => null });
const source = () => ({ work: { id: 'book-work', ownerId: 'creator-test', type: 'book', title: '原故事', style: '水彩', updatedAt: '2026-01-01T00:00:00Z' }, book: { workId: 'book-work', step: 1, theme: '原主题', story: '原故事正文', synopsis: '', moral: '', genre: '童话', ageRange: '3-6岁', language: 'zh-CN', perspective: '第三人称', wordTarget: 600, deepThink: false, webSearch: false, personification: false, characters: [], shots: [], updatedAt: '2026-01-01T00:00:00Z' } });
function mount(api, options = {}) {
  const filename = path.join(__dirname, '../src/views/BookCreateView.vue');
  const descriptor = parse(fs.readFileSync(filename, 'utf8'), { filename }).descriptor;
  const script = compileScript(descriptor, { id: 'book-content-commands' }).content;
  const session = options.session || vue.reactive({ user: { id: 'creator-test' }, generation: 1, balance: 120, refreshProfile: async () => {} });
  const storage = options.storage || new Map();
  const sessionStorage = { getItem: key => storage.get(key) || null, setItem: (key, value) => storage.set(key, value), removeItem: key => storage.delete(key) };
  const route = options.route || vue.reactive({ params: { id: 'book-work' }, query: {} }), destinations = [], guards = {};
  const modules = { vue, 'vue-router': { useRoute: () => route, useRouter: () => ({ replace: async value => { destinations.push(value); }, push: async value => { destinations.push(value); } }), onBeforeRouteLeave: fn => { guards.leave = fn; }, onBeforeRouteUpdate: fn => { guards.update = fn; } }, '@starpage/api-client': { ApiError, createRequestKey: randomUUID, formatApiError: failure => failure.message }, '../lib/api': { api }, '../lib/jobs': { watchJob: () => ({ cancel() {} }) }, '../stores/session': { useSessionStore: () => session }, '../stores/toast': { useToastStore: () => ({ success() {}, error() {} }) } };
  modules['../lib/content-operations'] = evaluate(fs.readFileSync(path.join(__dirname, '../src/lib/content-operations.ts'), 'utf8'), name => name === './api' ? { api } : modules[name], { sessionStorage });
  const timers = new Map(); let sequence = 0;
  const module = evaluate(script, name => modules[name] || (name.endsWith('.vue') ? {} : (() => { throw new Error('未知依赖 ' + name); })()), { sessionStorage, window: { setTimeout: callback => { const id = ++sequence; timers.set(id, callback); return id; }, clearTimeout: id => timers.delete(id), addEventListener() {}, removeEventListener() {}, confirm: () => true }, TextEncoder });
  let state;
  const app = renderer.createApp({ ...module.default, setup(props, context) { state = module.default.setup(props, context); return () => null; } }); app.mount({});
  return { state, session, route, storage, timers, destinations, guards, unmount: () => app.unmount() };
}
const estimate = { cost: 2, canRun: true, sufficient: true };

test('故事保存：原请求冻结标识、串行下一版推进版本并保留新输入', async t => {
  const first = deferred(), second = deferred(), writes = [];
  const page = mount({ get: async () => source(), post: async () => estimate, patch: async (_url, input) => { writes.push(structuredClone(input)); return writes.length === 1 ? first.promise : second.promise; } }); t.after(page.unmount); await settle();
  page.state.storyDraft.value = '第一版修改'; const task = page.state.saveBook(true);
  page.state.storyDraft.value = '保存期间的第二版'; const exit = page.state.saveAndExit(); assert.equal(page.destinations.length, 0); first.resolve({ updatedAt: '2026-01-01T00:00:01Z' }); await settle();
  assert.equal(writes.length, 2); assert.notEqual(writes[0].requestKey, writes[1].requestKey); assert.equal(writes[1].expectedUpdatedAt, '2026-01-01T00:00:01Z'); assert.equal(writes[1].story, '保存期间的第二版');
  assert.equal(page.destinations.length, 0); second.resolve({ updatedAt: '2026-01-01T00:00:02Z' }); await Promise.all([task, exit]);
  assert.equal(page.state.dirty.value, false); assert.equal(page.storage.size, 0); assert.equal(page.destinations.at(-1), '/works');
});

test('新作品创建未确认：存储仅原标识，刷新查询同一请求而不再次创建', async t => {
  const storage = new Map(), requests = []; let key;
  const api = { post: async (_url, input) => { key = input.requestKey; requests.push(input); throw new ApiError('创建结果未确认', 503, 1504); }, get: async url => url.includes('/content-commands/') ? { requestKey: key, operation: 'create_work', workId: 'book-work', work: source().work, book: source().book, changed: true, updatedAt: source().work.updatedAt } : source() };
  const first = mount(api, { storage, route: vue.reactive({ params: {}, query: {} }) }); first.state.startForm.theme = '不得写入存储的主题'; await first.state.startCreate();
  assert.equal(first.state.contentNeedsCheck.value, true); const saved = JSON.parse([...storage.values()][0]); assert.equal(Object.hasOwn(saved, 'theme'), false); assert.equal(Object.hasOwn(saved, 'title'), false); assert.equal(JSON.stringify(saved).includes('不得写入存储的主题'), false); first.unmount();
  const page = mount(api, { storage, route: vue.reactive({ params: {}, query: {} }) }); t.after(page.unmount); await settle();
  await page.state.startCreate(); assert.equal(requests.length, 1); assert.equal(await page.guards.leave(), false);
  await page.state.inspectContentOperation(); assert.equal(requests.length, 1); assert.equal(page.destinations.at(-1), '/create/book/book-work'); assert.equal(storage.size, 0);
});

test('未确认故事保存：空回执持续阻断AI和离开，原结果加当前查询保留本页新稿', async t => {
  let key, receipt = null, writes = 0, queries = 0;
  const current = source();
  const page = mount({ get: async url => { if (url.includes('/content-commands/')) { queries++; return receipt; } return current; }, post: async () => estimate, patch: async (_url, input) => { writes++; key = input.requestKey; throw new ApiError('提交未确认', 503, 1504); } }); t.after(page.unmount); await settle();
  page.state.storyDraft.value = '已发送原文'; await page.state.saveManually(); page.state.storyDraft.value = '继续输入的新稿';
  await page.state.autoSaveBook(); assert.equal(writes, 1); assert.equal(await page.guards.leave(), false);
  await page.state.checkUnconfirmedSave(); assert.equal(queries, 1); assert.equal(page.state.contentNeedsCheck.value, true); assert.equal(page.state.storyDraft.value, '继续输入的新稿');
  current.book.story = '已发送原文'; current.book.updatedAt = '2026-01-01T00:00:01Z'; receipt = { requestKey: key, operation: 'patch_book', workId: 'book-work', book: structuredClone(current.book), changed: true, updatedAt: current.book.updatedAt };
  await page.state.checkUnconfirmedSave(); assert.equal(writes, 1); assert.equal(page.state.contentNeedsCheck.value, false); assert.equal(page.state.bookVersion.value, current.book.updatedAt); assert.equal(page.state.storyDraft.value, '继续输入的新稿'); assert.equal(page.state.dirty.value, true); assert.equal(page.timers.size, 0);
});

test('角色创建未确认：原结果核对只加入一次角色，后续保存衔接真实版本', async t => {
  let key, creates = 0, writes = 0; const current = source();
  const created = { id: 'created-character', name: '原角色', category: '主角', role: '', age: '', gender: '', appearance: '', style: '', prompt: '', bookUpdatedAt: '2026-01-01T00:00:03Z' };
  const page = mount({ get: async url => url.includes('/content-commands/') ? { requestKey: key, operation: 'add_character', workId: 'book-work', characterId: created.id, character: created, changed: true, updatedAt: created.bookUpdatedAt } : current, post: async (url, input) => { if (url.endsWith('/estimate')) return estimate; creates++; key = input.requestKey; throw new ApiError('角色创建未确认', 503, 1504); }, patch: async (_url, input) => { writes++; assert.equal(input.characters.filter(value => value.id === created.id).length, 1); return { updatedAt: '2026-01-01T00:00:04Z' }; } }); t.after(page.unmount); await settle();
  page.state.openAddCharacter(); page.state.characterDraft.name = created.name; await page.state.saveCharacter(); await page.state.saveCharacter(); assert.equal(creates, 1);
  current.book.characters = [{ ...created }]; delete current.book.characters[0].bookUpdatedAt; current.book.updatedAt = created.bookUpdatedAt;
  await page.state.inspectContentOperation(); assert.equal(creates, 1); assert.equal(page.state.characters.value.length, 1);
  await page.state.saveCharacter(); assert.equal(creates, 1); assert.equal(writes, 1); assert.equal(page.state.characterModalOpen.value, false);
});

test('向导账号切换：旧保存回复不改变新账号草稿、原标识按用户隔离', async t => {
  const pending = deferred(); let writes = 0;
  const page = mount({ get: async () => source(), post: async () => estimate, patch: async () => { writes++; return pending.promise; } }); t.after(page.unmount); await settle();
  page.state.storyDraft.value = '旧账号未完成内容'; const task = page.state.saveManually();
  page.session.user = { id: 'second-creator' }; page.session.generation++; await settle(); pending.resolve({ updatedAt: '2026-01-01T00:00:09Z' }); await task;
  assert.equal(writes, 1); assert.notEqual(page.state.bookVersion.value, '2026-01-01T00:00:09Z'); assert.equal(page.state.contentNeedsCheck.value, false); assert.equal([...page.storage.keys()][0].endsWith('creator-test'), true);
});

test('故事原请求重试：空查询后显式同字节重试只发送一次，确认原版本保留后来草稿', async t => {
  const response = deferred(), writes = [], current = source(); let attempts = 0;
  const page = mount({
    get: async url => url.includes('/content-commands/') ? null : current,
    post: async () => estimate,
    patch: async (_url, input) => { writes.push(JSON.stringify(input)); if (++attempts === 1) throw new TypeError('请求未送达'); return response.promise; },
  }); t.after(page.unmount); await settle();
  page.state.storyDraft.value = '原请求故事'; await page.state.saveManually(); page.state.storyDraft.value = '失败后继续保留的新故事';
  await page.state.retryContentOperation(); assert.equal(writes.length, 1);
  await page.state.inspectContentOperation(); assert.equal(page.state.contentCanRetry.value, true);
  const retry = page.state.retryContentOperation(); await page.state.retryContentOperation();
  assert.equal(writes.length, 2); assert.equal(writes[1], writes[0]);
  const sent = JSON.parse(writes[0]); assert.equal(sent.expectedUpdatedAt, source().book.updatedAt);
  const acknowledged = { ...structuredClone(current.book), ...sent, updatedAt: '2026-01-01T00:00:02Z' }; delete acknowledged.requestKey; delete acknowledged.expectedUpdatedAt;
  current.book = acknowledged; response.resolve(acknowledged); await retry;
  assert.equal(page.state.contentNeedsCheck.value, false); assert.equal(page.storage.size, 0);
  assert.equal(page.state.bookVersion.value, acknowledged.updatedAt); assert.equal(page.state.storyDraft.value, '失败后继续保留的新故事'); assert.equal(page.state.dirty.value, true);
  assert.equal(page.timers.size, 0); await settle(); assert.equal(writes.length, 2);
});

test('创建原请求重试：刷新只存字段名，空查询后普通表单重填仍使用原key', async t => {
  const storage = new Map(), writes = []; const originalTheme = '刷新后由本人重新填写的主题';
  const api = {
    get: async () => null,
    post: async (_url, input) => { writes.push(structuredClone(input)); if (writes.length === 1) throw new ApiError('创建事务未确认', 503, 1504); const created = source(); created.work.title = input.title; created.book.theme = input.theme; return created; },
  };
  const first = mount(api, { storage, route: vue.reactive({ params: {}, query: {} }) }); first.state.startForm.theme = originalTheme; await first.state.startCreate(); first.unmount();
  const marker = JSON.parse([...storage.values()][0]); assert.ok(marker.fields.includes('theme')); assert.equal(JSON.stringify(marker).includes(originalTheme), false);
  const page = mount(api, { storage, route: vue.reactive({ params: {}, query: {} }) }); t.after(page.unmount); await settle();
  assert.equal(page.state.contentOperations.hasOriginalBody.value, false); await page.state.editContentOperation(); assert.equal(page.state.recoveryEditing.value, false);
  await page.state.inspectContentOperation(); await page.state.editContentOperation(); assert.equal(page.state.recoveryEditing.value, true);
  page.state.startForm.theme = originalTheme; await page.state.retryContentOperation();
  assert.equal(writes.length, 2); assert.deepEqual(writes[1], writes[0]); assert.equal(storage.size, 0); assert.equal(page.destinations.at(-1), '/create/book/book-work');
});

test('角色原请求重试：刷新重填原角色，ACK衔接版本而不自动追加保存', async t => {
  const storage = new Map(), writes = [], current = source(); let patches = 0;
  const api = {
    get: async url => url.includes('/content-commands/') ? null : current,
    post: async (url, input) => {
      if (url.endsWith('/estimate')) return estimate;
      writes.push(structuredClone(input)); if (writes.length === 1) throw new ApiError('角色事务未确认', 503, 1504);
      const created = { ...structuredClone(input), id: 'reentered-character', bookUpdatedAt: '2026-01-01T00:00:03Z' }; delete created.requestKey; delete created.expectedUpdatedAt;
      const { bookUpdatedAt, ...character } = created; current.book.characters = [character]; current.book.updatedAt = bookUpdatedAt; return created;
    },
    patch: async () => { patches++; return current.book; },
  };
  const first = mount(api, { storage }); await settle(); first.state.openAddCharacter(); first.state.characterDraft.name = '重新填写的角色'; await first.state.saveCharacter(); first.unmount();
  const page = mount(api, { storage }); t.after(page.unmount); await settle(); await page.state.inspectContentOperation(); await page.state.editContentOperation();
  assert.equal(page.state.characterModalOpen.value, true); page.state.characterDraft.name = '重新填写的角色'; await page.state.saveCharacter();
  assert.deepEqual(writes[1], writes[0]); assert.equal(patches, 0); assert.equal(page.state.characters.value.length, 1); assert.equal(page.state.editingCharacterIndex.value, 0); assert.equal(page.state.bookVersion.value, current.book.updatedAt); assert.equal(storage.size, 0);
});

test('故事原请求409：再查询空结果才允许放弃本地恢复，读取当前后只由用户新提交', async t => {
  const writes = [], current = source(); let queries = 0;
  const page = mount({
    get: async url => { if (url.includes('/content-commands/')) { queries++; return null; } return current; },
    post: async () => estimate,
    patch: async (_url, input) => { writes.push(structuredClone(input)); if (writes.length === 1) throw new ApiError('提交未确认', 503, 1504); if (writes.length === 2) throw new ApiError('原版本已经变化', 409, 1409); current.book = { ...current.book, ...input, updatedAt: '2026-01-01T00:00:05Z' }; return current.book; },
  }); t.after(page.unmount); await settle();
  page.state.storyDraft.value = '未送达的原故事'; await page.state.saveManually(); const marker = JSON.parse([...page.storage.values()][0]);
  current.book.updatedAt = '2026-01-01T00:00:04Z'; page.state.storyDraft.value = '本页继续保留的新故事';
  await page.state.inspectContentOperation(); await page.state.retryContentOperation();
  assert.equal(writes.length, 2); assert.equal(writes[1].requestKey, marker.requestKey); assert.equal(writes[1].expectedUpdatedAt, marker.expectedUpdatedAt);
  assert.equal(page.state.contentNeedsCheck.value, true); assert.equal(page.storage.size, 1); assert.equal(page.state.contentOperations.canAbandon.value, false);
  page.state.abandonContentOperation(); assert.equal(page.storage.size, 1);
  await page.state.inspectContentOperation(); assert.equal(queries, 2); assert.equal(page.state.contentOperations.canAbandon.value, true);
  page.state.abandonContentOperation(); assert.equal(page.storage.size, 0); assert.equal(page.state.saveUnconfirmed.value, true);
  await page.state.autoSaveBook(); assert.equal(writes.length, 2);
  await page.state.checkUnconfirmedSave(); await page.state.resubmitCheckedSave();
  assert.equal(writes.length, 3); assert.notEqual(writes[2].requestKey, marker.requestKey); assert.equal(writes[2].expectedUpdatedAt, '2026-01-01T00:00:04Z'); assert.equal(writes[2].story, '本页继续保留的新故事');
});
