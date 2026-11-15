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
const deferred = () => {
  let resolve, reject;
  const promise = new Promise((accept, decline) => { resolve = accept; reject = decline; });
  return { promise, resolve, reject };
};
const settle = async () => { await vue.nextTick(); await new Promise(setImmediate); await vue.nextTick(); };
const renderer = vue.createRenderer({ createElement: () => ({}), createText: () => ({}), createComment: () => ({}), insert() {}, remove() {}, setText() {}, setElementText() {}, patchProp() {}, parentNode: () => null, nextSibling: () => null });

function mountWorks(api, session) {
  const filename = path.join(__dirname, '../src/views/WorksView.vue');
  const descriptor = parse(fs.readFileSync(filename, 'utf8'), { filename }).descriptor;
  const script = compileScript(descriptor, { id: 'works-content-scope' }).content;
  const values = new Map(), destinations = [], messages = [], guards = {};
  const storage = { getItem: key => values.get(key) || null, setItem: (key, value) => values.set(key, value), removeItem: key => values.delete(key) };
  const modules = {
    vue,
    'vue-router': { useRouter: () => ({ push: async value => destinations.push(value), replace: async value => destinations.push(value) }), onBeforeRouteLeave: handler => { guards.leave = handler; } },
    '@starpage/api-client': { ApiError, createRequestKey: randomUUID, formatApiError: failure => failure.message },
    '../lib/api': { api, downloadPrivateFile: async () => {} },
    '../stores/session': { useSessionStore: () => session },
    '../stores/toast': { useToastStore: () => ({ success: message => messages.push(message), error: message => messages.push(message) }) },
  };
  const timers = new Map(); let timerID = 0;
  const globals = { crypto: webcrypto, sessionStorage: storage, localStorage: storage, AbortController, window: { setTimeout: callback => { const id = ++timerID; timers.set(id, callback); return id; }, clearTimeout: id => timers.delete(id), addEventListener() {}, removeEventListener() {}, confirm: () => true } };
  function evaluate(source, resolve) {
    const exports = {};
    const code = ts.transpileModule(source, { compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022 } }).outputText;
    vm.runInNewContext(code, { exports, require: resolve, Error, console, ...globals });
    return exports;
  }
  for (const [name, relative] of [['../lib/content-operations', '../src/lib/content-operations.ts'], ['../lib/publication', '../src/lib/publication.ts'], ['./works/print-order', '../src/views/works/print-order.ts']]) {
    modules[name] = evaluate(fs.readFileSync(path.join(__dirname, relative), 'utf8'), dependency => dependency === './api' || dependency === '../../lib/api' ? { api } : modules[dependency]);
  }
  const component = evaluate(script, name => modules[name] || (name.endsWith('.vue') ? {} : (() => { throw new Error('未知Works依赖 ' + name); })()));
  let state;
  const app = renderer.createApp({ ...component.default, setup(props, context) { state = component.default.setup(props, context); return () => null; } });
  app.mount({});
  return { state, values, destinations, messages, guards, unmount: () => app.unmount() };
}

function work(ownerId, id, title) {
  return { id, ownerId, type: 'book', title, status: 'draft', ratio: '4:3', coverUrl: '/assets/original-cover.png', updatedAt: '2026-01-01T00:00:00Z' };
}
const list = (value, series = []) => ({ items: [value], series, total: 1 });

test('Works实际页面：旧会话封面上传完成不会PATCH新账号，也不会结束新上传', async t => {
  for (const sameOwner of [false, true]) {
    const ownerA = randomUUID(), ownerB = sameOwner ? ownerA : randomUUID();
    const session = vue.reactive({ user: { id: ownerA }, generation: 1, signedIn: true });
    const firstWork = work(ownerA, 'old-cover-work', '旧会话作品'), nextWork = work(ownerB, 'current-cover-work', '当前会话作品');
    const oldUpload = deferred(), currentUpload = deferred(), patches = [], uploads = [];
    const page = mountWorks({
      get: async () => list(session.generation === 1 ? firstWork : nextWork),
      upload: async (url, file) => { uploads.push({ url, file }); return uploads.length === 1 ? oldUpload.promise : currentUpload.promise; },
      patch: async (url, input) => { patches.push({ url, input: structuredClone(input), userID: session.user.id, generation: session.generation }); return { ...nextWork, coverUrl: input.coverUrl, updatedAt: '2026-01-01T00:00:01Z' }; },
    }, session);
    t.after(page.unmount);
    await settle();
    page.state.openCoverEditor(firstWork);
    const oldRequest = page.state.saveCover({ name: 'old-crop.png' });
    assert.equal(page.state.coverSaving.value, true);
    session.user = { id: ownerB }; session.generation = 2;
    await settle();
    assert.equal(page.state.coverWork.value, null);
    assert.equal(page.state.coverEditOpen.value, false);
    assert.equal(page.state.coverSaving.value, false);
    assert.equal(page.state.works.value[0].id, nextWork.id);
    page.state.openCoverEditor(nextWork);
    const currentRequest = page.state.saveCover({ name: 'current-crop.png' });
    oldUpload.resolve({ id: 'old-asset', url: '/assets/old-account-crop.png' });
    await oldRequest; await settle();
    assert.equal(patches.length, 0);
    assert.equal(page.state.coverSaving.value, true);
    assert.equal(page.state.coverWork.value.id, nextWork.id);
    assert.equal(page.state.coverEditOpen.value, true);
    assert.equal(page.messages.length, 0);
    assert.equal(page.values.size, 0);
    currentUpload.resolve({ id: 'current-asset', url: '/assets/current-account-crop.png' });
    await currentRequest; await settle();
    assert.equal(patches.length, 1);
    assert.equal(patches[0].url, `/api/v1/works/${nextWork.id}`);
    assert.equal(patches[0].userID, ownerB);
    assert.equal(patches[0].generation, 2);
    assert.equal(patches[0].input.coverUrl, '/assets/current-account-crop.png');
    assert.equal(page.state.coverSaving.value, false);
    assert.equal(page.state.coverWork.value, null);
  }
});

test('Works实际页面：账号或会话代次切换清空旧资料，迟到列表不能填入当前账号', async t => {
  for (const sameOwner of [false, true]) {
    const ownerA = randomUUID(), ownerB = sameOwner ? ownerA : randomUUID();
    const session = vue.reactive({ user: { id: ownerA }, generation: 1, signedIn: true });
    const oldWork = work(ownerA, 'old-list-work', '旧账号私有标题'), currentWork = work(ownerB, 'current-list-work', '当前账号标题');
    const oldList = deferred(), currentList = deferred(), requests = [];
    const page = mountWorks({ get: async () => { requests.push({ owner: session.user.id, generation: session.generation }); return requests.length === 1 ? oldList.promise : currentList.promise; } }, session);
    t.after(page.unmount);
    page.state.works.value = [oldWork];
    page.state.series.value = [{ id: 'old-series', title: '旧账号系列标题' }];
    page.state.seriesWorks.value = [oldWork];
    page.state.seriesTitle.value = '旧账号系列编辑标题';
    page.state.total.value = 1;
    page.state.openCoverEditor(oldWork);
    session.user = { id: ownerB }; session.generation = 2;
    await settle();
    assert.equal(page.state.works.value.length, 0);
    assert.equal(page.state.series.value.length, 0);
    assert.equal(page.state.seriesWorks.value.length, 0);
    assert.equal(page.state.seriesTitle.value, '');
    assert.equal(page.state.total.value, 0);
    assert.equal(page.state.coverWork.value, null);
    assert.equal(page.state.coverEditOpen.value, false);
    oldList.resolve(list(oldWork, [{ id: 'old-series', title: '旧账号系列标题' }]));
    await settle();
    assert.equal(page.state.works.value.length, 0);
    assert.equal(page.state.series.value.length, 0);
    assert.equal(page.state.total.value, 0);
    assert.equal(page.state.loading.value, true);
    assert.equal(requests.length, 2);
    assert.equal(requests[1].owner, ownerB);
    assert.equal(requests[1].generation, 2);
    currentList.resolve(list(currentWork));
    await settle();
    assert.equal(page.state.works.value.length, 1);
    assert.equal(page.state.works.value[0].id, currentWork.id);
    assert.equal(page.state.works.value[0].ownerId, ownerB);
    assert.equal(page.state.loading.value, false);
    assert.equal(page.state.total.value, 1);
  }
});
