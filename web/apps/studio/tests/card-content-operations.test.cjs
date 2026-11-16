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
const clone = value => JSON.parse(JSON.stringify(value));
const deferred = () => { let resolve, reject; const promise = new Promise((yes, no) => { resolve = yes; reject = no; }); return { promise, resolve, reject }; };
const settle = async () => { await vue.nextTick(); await new Promise(setImmediate); await vue.nextTick(); };
const renderer = vue.createRenderer({ createElement: () => ({}), createText: () => ({}), createComment: () => ({}), insert() {}, remove() {}, setText() {}, setElementText() {}, patchProp() {}, parentNode: () => null, nextSibling: () => null });

function mountCard(api, session, route, values = new Map(), watchJob = () => { throw new Error('本测试不连接真实任务服务'); }) {
  const filename = path.join(__dirname, '../src/views/CardWorkshopView.vue');
  const descriptor = parse(fs.readFileSync(filename, 'utf8'), { filename }).descriptor;
  const source = compileScript(descriptor, { id: 'card-content-operations' }).content;
  const messages = [], destinations = [], guards = {};
  const storage = { getItem: key => values.get(key) || null, setItem: (key, value) => values.set(key, value), removeItem: key => values.delete(key) };
  const modules = {
    vue,
    'vue-router': { useRoute: () => route, useRouter: () => ({ replace: async value => destinations.push(value), push: async value => destinations.push(value) }), onBeforeRouteLeave: callback => { guards.leave = callback; }, onBeforeRouteUpdate: callback => { guards.update = callback; } },
    '@starpage/api-client': { ApiError, createRequestKey: randomUUID, formatApiError: error => error.message },
    '../lib/api': { api, downloadPrivateFile: async () => { throw new Error('本恢复测试不得下载导出文件'); } },
    '../lib/jobs': { watchJob },
    '../stores/session': { useSessionStore: () => session },
    '../stores/toast': { useToastStore: () => ({ success: message => messages.push(message), info: message => messages.push(message) }) },
  };
  const evaluate = (text, resolve) => {
    const exports = {};
    const code = ts.transpileModule(text, { compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022 } }).outputText;
    vm.runInNewContext(code, { exports, require: resolve, Error, console, sessionStorage: storage, window: { confirm: () => true, addEventListener() {}, removeEventListener() {}, scrollTo() {} } });
    return exports;
  };
  modules['../lib/content-operations'] = evaluate(fs.readFileSync(path.join(__dirname, '../src/lib/content-operations.ts'), 'utf8'), name => name === './api' ? { api } : modules[name]);
  const component = evaluate(source, name => modules[name] || (name.endsWith('.vue') ? {} : (() => { throw new Error('未知卡牌页面依赖 ' + name); })()));
  let state;
  const app = renderer.createApp({ ...component.default, setup(props, context) { state = component.default.setup(props, context); return () => null; } });
  app.mount({});
  return { state, values, messages, destinations, guards, unmount: () => app.unmount() };
}

function project(ownerId, id = 'card-work', prefix = 'original') {
  const updatedAt = '2026-01-01T00:00:02.123456789Z';
  const theme = { id: 'theme-original', name: '原创世界', faction: '自然', description: '原世界说明', prompt: '原主视觉提示', color: '#346873', tags: ['自然'], coverUrl: '', version: 3, enabled: true, createdAt: updatedAt, updatedAt };
  return { set: { id, workId: id, ownerId, themeId: theme.id, name: '原套组名称', description: '原套组简介', cardCount: 2, mode: 'custom', step: 2, createdAt: updatedAt, updatedAt }, theme, cards: [1, 2].map(index => ({ id: `${prefix}-card-${index}`, setId: id, ownerId, index, type: index === 1 ? 'role' : 'item', name: `原卡牌${index}`, title: '原副标题', rarity: 'R', role: '探索', cost: 1, attack: 2, health: 5, element: '自然', skillName: '原技能', skillDescription: '原技能说明', backstory: '原背景故事', imageUrl: '', backColor: '#346873', backText: '原卡背', status: 'draft', createdAt: updatedAt, updatedAt })) };
}
const detail = current => ({ work: { id: current.set.workId, ownerId: current.set.ownerId, ownerName: '当前作者', type: 'card', title: current.set.name, pageCount: current.cards.length, status: 'draft', updatedAt: current.set.updatedAt }, cardSet: clone(current) });
const sessionFor = id => vue.reactive({ user: { id }, generation: 1, signedIn: true, balance: 120, refreshProfile: async () => {} });
const readProject = getCurrent => async url => {
  const current = getCurrent();
  if (url === `/api/v1/cards/${current.set.workId}`) return clone(current);
  if (url === `/api/v1/works/${current.set.workId}`) return detail(current);
  if (url === '/api/v1/catalog/card-themes') return [clone(current.theme)];
  if (url.startsWith('/api/v1/content-commands/')) return null;
  throw new Error('未预置卡牌读取 ' + url);
};
const fields = input => Object.fromEntries(Object.entries(input).filter(([key]) => !['requestKey', 'expectedUpdatedAt'].includes(key)));
const advance = serial => `2026-01-01T00:00:${String(3 + serial).padStart(2, '0')}.123456789Z`;

test('卡牌实际SFC：真实CardProject ACK串行保存套组与卡牌，迟到旧卡面不覆盖后续输入', async t => {
  const session = sessionFor(randomUUID()), route = vue.reactive({ params: { id: 'card-work' } });
  let current = project(session.user.id), serial = 0;
  const setGate = deferred(), cardGate = deferred(), writes = [];
  t.after(() => { setGate.resolve(); cardGate.resolve(); });
  const page = mountCard({ get: readProject(() => current), patch: async (url, input) => {
    writes.push({ url, input: clone(input) });
    if (writes.length === 1) await setGate.promise;
    if (writes.length === 2) await cardGate.promise;
    const timestamp = advance(serial++);
    if (url === '/api/v1/cards/card-work') {
      current.set = { ...current.set, ...fields(input), updatedAt: timestamp };
      return clone(current);
    }
    const id = url.split('/').at(-1);
    current.cards = current.cards.map(card => card.id === id ? { ...card, ...fields(input), updatedAt: timestamp } : card);
    current.set.updatedAt = timestamp;
    return clone(current.cards.find(card => card.id === id));
  } }, session, route);
  t.after(page.unmount);
  await settle();
  page.state.project.value.set.name = '套组提交快照';
  page.state.project.value.cards[0].skillDescription = '第一个卡牌提交前输入';
  const save = page.state.saveAll();
  save.catch(() => {});
  await settle();
  assert.equal(writes.length, 1);
  assert.equal(page.state.saving.value, true);
  page.state.project.value.cards[0].skillDescription = '套组响应途中保留的新正文';
  page.state.project.value.cards[1].backText = '第二张卡牌的新卡背';
  setGate.resolve();
  await settle();
  assert.equal(writes.length, 2);
  assert.equal(writes[1].input.skillDescription, '套组响应途中保留的新正文');
  assert.equal(writes[1].input.expectedUpdatedAt, '2026-01-01T00:00:02.123456789Z');
  page.state.project.value.cards[0].name = '卡牌等待期间新名称';
  page.state.project.value.cards[1].health = 11;
  cardGate.resolve();
  await save;
  assert.equal(writes.length, 4);
  assert.equal(writes[2].input.backText, '第二张卡牌的新卡背');
  assert.equal(writes[2].input.health, 11);
  assert.equal(writes[3].input.name, '卡牌等待期间新名称');
  assert.equal(writes[3].input.expectedUpdatedAt, advance(1));
  assert.equal(page.state.project.value.cards[0].name, '卡牌等待期间新名称');
  assert.equal(page.state.project.value.cards[1].backText, '第二张卡牌的新卡背');
  assert.equal(page.state.dirty.value, false);
  assert.equal(page.state.contentAction.pending, null);
  assert.equal(page.values.size, 0);
});

test('卡牌实际SFC：断线后GET null仅允许显式同键原版本深正文重试，双击只一条flight且保留laterdraft', async t => {
  const session = sessionFor(randomUUID()), route = vue.reactive({ params: { id: 'card-work' } });
  let current = project(session.user.id);
  const failure = deferred(), retried = deferred(), writes = [], reads = [];
  const page = mountCard({ get: async url => { reads.push(url); return readProject(() => current)(url); }, patch: async (url, input) => { writes.push({ url, input: clone(input) }); return writes.length === 1 ? failure.promise : retried.promise; } }, session, route);
  t.after(page.unmount);
  await settle();
  page.state.project.value.cards[0].name = '原重试名称';
  page.state.project.value.cards[0].skillDescription = '私有原正文不进入恢复存储';
  const saving = page.state.saveAll();
  const rejected = assert.rejects(saving, /连接中断/);
  await settle();
  page.state.project.value.cards[0].name = '等待期间后续草稿';
  failure.reject(new Error('连接中断'));
  await rejected;
  const original = clone(writes[0]);
  assert.equal(page.state.contentAction.needsCheck, true);
  assert.equal(page.state.contentAction.canRetry, false);
  assert.ok(![...page.values.values()].join('').includes('私有原正文不进入恢复存储'));
  await page.state.loadServerCopy();
  assert.equal(writes.length, 1);
  assert.equal(page.state.project.value.cards[0].name, '等待期间后续草稿');
  await page.state.inspectContentOperation();
  assert.equal(page.state.contentAction.canRetry, true);
  assert.equal(page.state.contentAction.pending.expectedUpdatedAt, current.cards[0].updatedAt);
  const one = page.state.retryContentOperation(), two = page.state.retryContentOperation();
  await settle();
  assert.equal(writes.length, 2);
  assert.deepEqual(writes[1], original);
  assert.equal(page.state.retryingContent.value, true);
  current.cards[0] = { ...current.cards[0], ...fields(original.input), updatedAt: advance(0) };
  current.set.updatedAt = advance(0);
  retried.resolve(clone(current.cards[0]));
  await Promise.all([one, two]);
  assert.equal(page.state.contentAction.pending, null);
  assert.equal(page.values.size, 0);
  assert.equal(page.state.project.value.cards[0].name, '等待期间后续草稿');
  assert.equal(page.state.project.value.cards[0].updatedAt, advance(0));
  assert.equal(page.state.savePaused.value, true);
  assert.equal(page.state.dirty.value, true);
  await settle();
  assert.equal(writes.length, 2);
  assert.equal(reads.filter(url => url.endsWith(original.input.requestKey)).length, 1);
});

test('卡牌实际SFC：刷新仅恢复元信息，普通表单重填409保原标识，再次GET null后只放弃本地恢复', async t => {
  const session = sessionFor(randomUUID()), route = vue.reactive({ params: { id: 'card-work' } }), values = new Map();
  const current = project(session.user.id), key = randomUUID(), writes = [], reads = [];
  const marker = { operation: 'patch_card', method: 'PATCH', path: `/api/v1/cards/card-work/cards/${current.cards[0].id}`, workId: 'card-work', cardId: current.cards[0].id, requestKey: key, expectedUpdatedAt: current.cards[0].updatedAt, fields: ['name', 'skillDescription'] };
  current.cards[0].updatedAt = advance(2);
  values.set(`starpage.content-operation.card-workshop.${session.user.id}`, JSON.stringify(marker));
  const page = mountCard({ get: async url => { reads.push(url); return readProject(() => current)(url); }, patch: async (url, input) => { writes.push({ url, input: clone(input) }); throw new ApiError('原参数或原版本冲突', 409); }, request: async () => { throw new Error('本地放弃不得向服务器发取消请求'); } }, session, route, values);
  t.after(page.unmount);
  await settle();
  assert.equal(page.state.contentAction.hasOriginalBody, false);
  assert.equal(writes.length, 0);
  await page.state.inspectContentOperation();
  await page.state.editContentOperation();
  assert.equal(page.state.contentReentry.value, true);
  assert.equal(page.state.step.value, 3);
  page.state.project.value.cards[0].name = '重新填写的名称';
  page.state.project.value.cards[0].skillDescription = '重填私有正文不存储';
  await page.state.submitReenteredContent();
  assert.equal(writes.length, 1);
  assert.deepEqual(Object.keys(writes[0].input).sort(), ['expectedUpdatedAt', 'name', 'requestKey', 'skillDescription']);
  assert.equal(writes[0].input.requestKey, key);
  assert.equal(writes[0].input.expectedUpdatedAt, marker.expectedUpdatedAt);
  assert.equal(page.state.contentAction.pending.requestKey, key);
  assert.equal(page.state.contentAction.canAbandon, false);
  assert.ok(![...values.values()].join('').includes('重填私有正文不存储'));
  await page.state.inspectContentOperation();
  assert.equal(page.state.contentAction.canAbandon, true);
  page.state.abandonContentOperation();
  assert.equal(page.state.contentAction.pending, null);
  assert.equal(values.size, 0);
  assert.equal(writes.length, 1);
  assert.equal(reads.filter(url => url.endsWith(key)).length, 2);
  assert.equal(page.state.project.value.cards[0].name, '重新填写的名称');
  assert.equal(page.state.savePaused.value, true);
});

test('卡牌实际SFC：账号与同ID世代切换清空私有表单并隔离迟到load/estimate', async t => {
  for (const sameOwner of [false, true]) {
    const ownerA = randomUUID(), ownerB = sameOwner ? ownerA : randomUUID();
    const session = sessionFor(ownerA), route = vue.reactive({ params: { id: 'work-a' } });
    const old = project(ownerA, 'work-a', 'a'), latest = project(ownerB, sameOwner ? 'work-a' : 'work-b', 'b');
    latest.cards[0].name = '当前世代卡牌';
    let active = false, delayed = false;
    const loadCard = deferred(), loadWork = deferred(), estimate = deferred();
    const page = mountCard({ get: async url => {
      if (!active && delayed) return url.startsWith('/api/v1/cards/') ? loadCard.promise : loadWork.promise;
      return readProject(() => active ? latest : old)(url);
    }, post: async () => estimate.promise }, session, route);
    t.after(page.unmount);
    await settle();
    page.state.startForm.name = '前账号私有创建名称'; page.state.startForm.description = '前账号私有创建正文';
    page.state.project.value.cards[0].skillDescription = '前账号私有卡牌正文';
    const pricing = page.state.generateArt(page.state.project.value.cards[0]);
    delayed = true;
    const loading = page.state.load();
    await settle();
    active = true; session.user = { id: ownerB }; session.generation++;
    if (!sameOwner) route.params.id = latest.set.workId;
    await settle();
    assert.equal(page.state.startForm.name, '');
    assert.equal(page.state.startForm.description, '');
    assert.equal(page.state.generationTarget.value, null);
    assert.equal(page.state.project.value.cards[0].name, '当前世代卡牌');
    loadCard.resolve(clone(old)); loadWork.resolve(detail(old)); estimate.resolve({ canRun: true, cost: 999 });
    await Promise.all([loading, pricing]);
    assert.equal(page.state.project.value.set.ownerId, ownerB);
    assert.equal(page.state.project.value.cards[0].name, '当前世代卡牌');
    assert.equal(page.state.estimate.value, null);
    assert.equal(page.state.estimateLoading.value, false);
    assert.equal(page.state.createError.value, '');
    assert.equal(page.state.saveError.value, '');
    assert.deepEqual(page.destinations, []);
  }
});

test('卡牌实际SFC：迟到save/add回复不覆盖新账号或同ID世代，不清除新flight与privateform', async t => {
  for (const operation of ['save', 'add']) for (const sameOwner of [false, true]) {
    const ownerA = randomUUID(), ownerB = sameOwner ? ownerA : randomUUID();
    const session = sessionFor(ownerA), route = vue.reactive({ params: { id: 'work-a' } });
    let old = project(ownerA, 'work-a', 'a'), current = project(ownerB, sameOwner ? 'work-a' : 'work-b', 'b'), active = false;
    current.cards[0].name = '当前账号卡牌';
    const oldReply = deferred(), newReply = deferred(), writes = [];
    const send = async (url, input) => { writes.push({ owner: session.user.id, url, input: clone(input) }); return writes.length === 1 ? oldReply.promise : newReply.promise; };
    const page = mountCard({ get: readProject(() => active ? current : old), patch: send, post: send }, session, route);
    t.after(page.unmount);
    await settle();
    page.state.startForm.name = '旧私有创建表单';
    page.state.startForm.description = '旧私有创建正文';
    if (operation === 'save') page.state.project.value.cards[0].name = '旧账号提交正文';
    const oldFlight = operation === 'save' ? page.state.saveAll() : page.state.addCard();
    await settle();
    assert.equal(writes.length, 1);
    active = true; session.user = { id: ownerB }; session.generation++;
    if (!sameOwner) route.params.id = current.set.workId;
    await settle();
    assert.equal(page.state.startForm.name, ''); assert.equal(page.state.startForm.description, '');
    assert.equal(page.state.project.value.cards[0].name, '当前账号卡牌');
    let newFlight;
    if (!sameOwner) {
      if (operation === 'save') page.state.project.value.cards[0].name = '新账号保存中正文';
      newFlight = operation === 'save' ? page.state.saveAll() : page.state.addCard();
      await settle();
      assert.equal(writes.length, 2);
    } else {
      assert.equal(page.state.contentAction.hasOriginalBody, false);
      assert.equal(page.state.contentAction.pending.requestKey, writes[0].input.requestKey);
    }
    oldReply.resolve(operation === 'save' ? { ...old.cards[0], name: '旧账号提交正文', updatedAt: advance(0) } : { ...old.cards[0], id: 'old-added-card', index: 3, updatedAt: advance(0) });
    await oldFlight;
    assert.equal(page.state.project.value.set.ownerId, ownerB);
    assert.ok(!page.state.project.value.cards.some(card => card.id === 'old-added-card' || card.name === '旧账号提交正文'));
    if (!sameOwner) {
      assert.equal(operation === 'save' ? page.state.saving.value : page.state.mutating.value, true);
      assert.equal(page.state.contentAction.pending.requestKey, writes[1].input.requestKey);
      if (operation === 'save') {
        current.cards[0] = { ...current.cards[0], ...fields(writes[1].input), updatedAt: advance(1) };
        current.set.updatedAt = advance(1);
        newReply.resolve(clone(current.cards[0]));
      } else {
        const card = { ...current.cards[0], id: 'current-added-card', index: 3, name: '当前账号新卡牌', updatedAt: advance(1) };
        current.cards.push(card); current.set.cardCount = 3; current.set.updatedAt = advance(1);
        newReply.resolve(clone(card));
      }
      await newFlight;
      assert.equal(operation === 'save' ? page.state.saving.value : page.state.mutating.value, false);
      assert.equal(page.state.contentAction.pending, null);
    }
    assert.ok(![...page.values.values()].join('').includes('旧账号提交正文'));
  }
});

test('卡牌实际SFC：未知创建只查询原receipt导航，不自动再次创建且存储没有正文', async t => {
  const session = sessionFor(randomUUID()), route = vue.reactive({ params: { id: '' } });
  const created = project(session.user.id, 'created-card-work', 'created'), requests = [];
  let receipt = null;
  const page = mountCard({ get: async url => url.startsWith('/api/v1/content-commands/') ? receipt : [clone(created.theme)], post: async (url, input) => { requests.push({ url, input: clone(input) }); throw new Error('创建响应丢失'); } }, session, route);
  t.after(page.unmount);
  await settle();
  page.state.startForm.name = '原创建名称'; page.state.startForm.description = '私有创建正文';
  await page.state.startCreate();
  assert.equal(requests.length, 1);
  assert.deepEqual(page.destinations, []);
  assert.equal(page.state.contentAction.needsCheck, true);
  const key = requests[0].input.requestKey;
  assert.ok(![...page.values.values()].join('').includes('私有创建正文'));
  receipt = { requestKey: key, operation: 'create_card_set', workId: created.set.workId, work: detail(created).work, cardSet: clone(created), changed: true, updatedAt: created.set.updatedAt };
  await page.state.inspectContentOperation();
  assert.deepEqual(page.destinations, ['/cards/created-card-work']);
  assert.equal(page.state.contentAction.pending, null);
  assert.equal(page.values.size, 0);
  assert.equal(requests.length, 1);
});
