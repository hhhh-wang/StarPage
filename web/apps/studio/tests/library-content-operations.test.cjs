const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');
const vue = require('vue');
const ts = require('typescript');
const { parse, compileScript } = require('vue/compiler-sfc');
const { randomUUID } = require('node:crypto');

class ApiError extends Error {
  constructor(message, status, code) { super(message); this.status = status; this.code = code; }
  get commitUnconfirmed() { return Number(this.code) === 1504; }
}
const deferred = () => { let resolve, reject; const promise = new Promise((accept, decline) => { resolve = accept; reject = decline; }); return { promise, resolve, reject }; };
const settle = async () => { await vue.nextTick(); await new Promise(setImmediate); await vue.nextTick(); };
const renderer = vue.createRenderer({ createElement: () => ({}), createText: () => ({}), createComment: () => ({}), insert() {}, remove() {}, setText() {}, setElementText() {}, patchProp() {}, parentNode: () => null, nextSibling: () => null });

function mountRoles(api, session, values = new Map()) {
  const filename = path.join(__dirname, '../src/views/RolesView.vue');
  const descriptor = parse(fs.readFileSync(filename, 'utf8'), { filename }).descriptor;
  const script = compileScript(descriptor, { id: 'library-content-operations' }).content;
  const messages = [];
  const storage = { getItem: key => values.get(key) || null, setItem: (key, value) => values.set(key, value), removeItem: key => values.delete(key) };
  const modules = {
    vue,
    '@starpage/api-client': { ApiError, createRequestKey: randomUUID, formatApiError: failure => failure.message },
    '../lib/api': { api },
    '../lib/jobs': { watchJob: () => { throw new Error('本回归不连接任务服务'); } },
    '../stores/session': { useSessionStore: () => session },
    '../stores/toast': { useToastStore: () => ({ success: message => messages.push(message), info: message => messages.push(message) }) },
  };
  function evaluate(source, resolve) {
    const exports = {};
    const code = ts.transpileModule(source, { compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022 } }).outputText;
    vm.runInNewContext(code, { exports, require: resolve, Error, console, sessionStorage: storage, window: { confirm: () => true } });
    return exports;
  }
  modules['../lib/content-operations'] = evaluate(fs.readFileSync(path.join(__dirname, '../src/lib/content-operations.ts'), 'utf8'), name => name === './api' ? { api } : modules[name]);
  const component = evaluate(script, name => modules[name] || (name.endsWith('.vue') ? {} : (() => { throw new Error('未知角色页依赖 ' + name); })()));
  let state;
  const app = renderer.createApp({ ...component.default, setup(props, context) { state = component.default.setup(props, context); return () => null; } });
  app.mount({});
  return { state, values, messages, unmount: () => app.unmount() };
}

function character(ownerId, id = 'library-character', name = '作者原创角色') {
  return { id, ownerId, name, category: '作者分类', role: '主角', age: '八岁', gender: '自定义', appearance: '作者原外观', style: '作者自定义画风', prompt: '作者原提示词', imageUrl: '/artworks/original.svg', refImageUrl: '', actions: ['阅读'], expressions: ['微笑'], version: 2, useCount: 0, createdAt: '2026-01-01T00:00:00Z', updatedAt: '2026-01-01T00:00:02.123456789Z' };
}
const motion = { actions: ['阅读', '站立', '挥手'], expressions: ['微笑', '好奇'] };
const baseGet = (session, current) => async url => url === '/api/v1/catalog/character-motion' ? motion : url === '/api/v1/characters' ? [typeof current === 'function' ? current() : current] : url.startsWith('/api/v1/content-commands/') ? null : [];

test('角色实际页面：断线后刷新列表不解锁，GET null后同键原版本原正文显式重试且只有一条flight', async t => {
  const session = vue.reactive({ user: { id: randomUUID() }, generation: 1 });
  let current = character(session.user.id);
  const retried = deferred(), writes = [], reads = [];
  const page = mountRoles({
    get: async url => { reads.push(url); return baseGet(session, () => current)(url); },
    patch: async (url, input) => { writes.push({ url, input: structuredClone(input) }); if (writes.length === 1) throw new Error('连接中断'); return retried.promise; },
  }, session);
  t.after(page.unmount);
  await settle();
  page.state.openEdit(current);
  page.state.form.name = '保留原重试正文'; page.state.form.prompt = '作者私有正文不得进入存储';
  await page.state.saveCharacter();
  const first = structuredClone(writes[0]);
  assert.equal(page.state.contentAction.needsCheck, true);
  assert.equal(page.state.contentAction.canRetry, false);
  assert.ok(![...page.values.values()].join('').includes('作者私有正文不得进入存储'));
  await page.state.load();
  assert.equal(page.state.contentAction.pending.requestKey, first.input.requestKey);
  assert.equal(page.state.blocked.value, true);
  assert.equal(writes.length, 1);
  await page.state.inspectContentOperation();
  assert.equal(page.state.contentAction.canRetry, true);
  page.state.form.name = '此后表单变化不得替换原请求'; page.state.form.actions.push('挥手');
  const one = page.state.retryContentOperation();
  const two = page.state.retryContentOperation();
  await settle();
  assert.equal(writes.length, 2);
  assert.deepEqual(writes[1], first);
  assert.equal(writes[1].input.expectedUpdatedAt, current.updatedAt);
  current = { ...current, name: first.input.name, prompt: first.input.prompt, version: 3, updatedAt: '2026-01-01T00:00:03Z' };
  retried.resolve(current);
  await Promise.all([one, two]);
  assert.equal(page.state.contentAction.pending, null);
  assert.equal(page.state.characters.value[0].name, first.input.name);
  assert.ok(reads.some(url => url.endsWith(first.input.requestKey)));
});

test('角色实际页面：刷新只读元信息，普通字段重填的409保原标识，查询成功恢复冻结角色', async t => {
  const session = vue.reactive({ user: { id: randomUUID() }, generation: 1 });
  const original = character(session.user.id, 'created-library', '原创建结果');
  const values = new Map(), key = randomUUID(), writes = [];
  const marker = { requestKey: key, operation: 'create_library_character', path: '/api/v1/characters', method: 'POST', fields: ['name', 'prompt', 'actions'] };
  values.set(`starpage.content-operation.library.${session.user.id}`, JSON.stringify(marker));
  let receipt = null;
  const page = mountRoles({ get: async url => url.startsWith('/api/v1/content-commands/') ? receipt : baseGet(session, original)(url), post: async (url, input) => { writes.push({ url, input: structuredClone(input) }); throw new ApiError('原输入不一致', 409); } }, session, values);
  t.after(page.unmount);
  await settle();
  assert.equal(page.state.contentAction.hasOriginalBody, false);
  assert.equal(page.state.form.prompt, '');
  await page.state.inspectContentOperation();
  page.state.editOriginalOperation();
  assert.equal(page.state.contentReentry.value, true);
  page.state.retryForm.name = '用户重填的原名称'; page.state.retryForm.prompt = '重填作者正文'; page.state.retryForm.actions = ['阅读'];
  await page.state.retryContentOperation(true);
  assert.equal(writes.length, 1);
  assert.deepEqual(Object.keys(writes[0].input).sort(), ['actions', 'name', 'prompt', 'requestKey']);
  assert.equal(writes[0].input.requestKey, key);
  assert.equal(page.state.contentAction.pending.requestKey, key);
  assert.equal(page.state.contentAction.canAbandon, false);
  assert.ok(![...values.values()].join('').includes('重填作者正文'));
  receipt = { requestKey: key, operation: marker.operation, characterId: original.id, libraryCharacter: original, changed: true, updatedAt: original.updatedAt };
  page.state.contentReentry.value = false;
  await page.state.inspectContentOperation();
  assert.equal(page.state.contentAction.pending, null);
  assert.equal(values.size, 0);
  assert.equal(writes.length, 1);
  assert.equal(page.state.characters.value[0].id, original.id);
});

test('角色实际页面：明确重试冲突后再次GET null才允许放弃，放弃仅清本地恢复', async t => {
  const session = vue.reactive({ user: { id: randomUUID() }, generation: 1 });
  const current = character(session.user.id), values = new Map(), key = randomUUID();
  const marker = { requestKey: key, operation: 'restore_library_character', path: `/api/v1/characters/${current.id}/versions/original-version/restore`, method: 'POST', characterId: current.id, versionId: 'original-version', expectedUpdatedAt: current.updatedAt, fields: [] };
  values.set(`starpage.content-operation.library.${session.user.id}`, JSON.stringify(marker));
  const writes = [];
  const page = mountRoles({ get: baseGet(session, current), post: async (url, input) => { writes.push({ url, input: structuredClone(input) }); throw new ApiError('角色已更新', 409); } }, session, values);
  t.after(page.unmount);
  await settle();
  await page.state.inspectContentOperation();
  page.state.editOriginalOperation();
  await page.state.retryContentOperation(true);
  assert.equal(writes[0].url, marker.path);
  assert.deepEqual(writes[0].input, { requestKey: key, expectedUpdatedAt: current.updatedAt });
  assert.equal(page.state.contentAction.canAbandon, false);
  page.state.contentReentry.value = false;
  await page.state.inspectContentOperation();
  assert.equal(page.state.contentAction.canAbandon, true);
  page.state.abandonContentOperation();
  await settle();
  assert.equal(page.state.contentAction.pending, null);
  assert.equal(values.size, 0);
  assert.equal(writes.length, 1);
});

test('角色实际页面：账号或同账号世代切换清空正文与恢复表单，迟到列表历史和目标作品不填入新世代', async t => {
  for (const sameOwner of [false, true]) {
    const ownerA = randomUUID(), ownerB = sameOwner ? ownerA : randomUUID();
    const session = vue.reactive({ user: { id: ownerA }, generation: 1 });
    const old = character(ownerA, 'old-library'), current = character(ownerB, 'current-library');
    const oldList = deferred(), oldHistory = deferred(), oldWorks = deferred(), oldEstimate = deferred();
    const page = mountRoles({
      get: async url => url === '/api/v1/catalog/character-motion' ? motion : url.endsWith('/versions') ? oldHistory.promise : url === '/api/v1/works' ? oldWorks.promise : session.generation === 1 ? oldList.promise : [current],
      post: async () => oldEstimate.promise,
    }, session);
    t.after(page.unmount);
    page.state.characters.value = [old];
    page.state.openEdit(old);
    page.state.form.prompt = '旧账号私有正文'; page.state.retryForm.prompt = '旧账号重填正文';
    const history = page.state.openHistory(old), use = page.state.openUse(old), estimate = page.state.generatePortrait(old);
    session.user = { id: ownerB }; session.generation = 2;
    await settle();
    assert.equal(page.state.form.name, ''); assert.equal(page.state.form.prompt, ''); assert.equal(page.state.retryForm.prompt, '');
    assert.equal(page.state.historyCharacter.value, null); assert.equal(page.state.selectedCharacter.value, null); assert.equal(page.state.generationTarget.value, null);
    assert.equal(page.state.editorOpen.value, false); assert.equal(page.state.useOpen.value, false); assert.equal(page.state.historyOpen.value, false);
    oldList.resolve([old]); oldHistory.resolve([{ id: 'old-history', snapshot: old }]); oldWorks.resolve({ items: [{ id: 'old-work', type: 'book' }], total: 1 }); oldEstimate.resolve({ canRun: true, cost: 1 });
    await Promise.all([history, use, estimate]); await settle();
    assert.equal(page.state.characters.value[0].id, current.id);
    assert.equal(page.state.historyVersions.value.length, 0); assert.equal(page.state.works.value.length, 0); assert.equal(page.state.generationEstimate.value, null);
    assert.equal(page.messages.length, 0);
  }
});

test('角色实际页面：旧账号保存迟到不能结束新账号flight或填回私有角色，复制确认允许新角色ID', async t => {
  const session = vue.reactive({ user: { id: randomUUID() }, generation: 1 });
  const old = character(session.user.id, 'old-library'), nextOwner = randomUUID(), current = character(nextOwner, 'current-library');
  const oldWrite = deferred(), currentWrite = deferred(), writes = [];
  const page = mountRoles({ get: baseGet(session, () => session.generation === 1 ? old : current), patch: async (url, input) => { writes.push({ url, input: structuredClone(input) }); return oldWrite.promise; }, post: async (url, input) => { writes.push({ url, input: structuredClone(input) }); return currentWrite.promise; } }, session);
  t.after(page.unmount);
  await settle();
  page.state.openEdit(old);
  const saving = page.state.saveCharacter();
  session.user = { id: nextOwner }; session.generation = 2;
  await settle();
  const copying = page.state.duplicateCharacter(current);
  oldWrite.resolve({ ...old, name: '不能填回的新旧账号资料' });
  await saving; await settle();
  assert.equal(page.state.duplicatingID.value, current.id);
  assert.equal(page.state.characters.value[0].ownerId, nextOwner);
  assert.equal(page.messages.length, 0);
  assert.equal(writes.length, 2);
  const copy = { ...current, id: 'current-independent-copy', version: 1, updatedAt: '2026-01-01T00:00:05Z' };
  currentWrite.resolve(copy);
  await copying;
  assert.equal(page.state.contentAction.pending, null);
  assert.equal(page.state.characters.value[0].id, copy.id);
  assert.equal(page.state.characters.value[0].ownerId, nextOwner);
});
