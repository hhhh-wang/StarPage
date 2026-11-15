const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');
const vue = require('vue');
const { parse, compileScript } = require('vue/compiler-sfc');
const ts = require('typescript');
class ApiError extends Error { constructor(message, status, code) { super(message); this.status = status; this.code = code; } get commitUnconfirmed() { return this.code === 1504; } }
const deferred = () => { let resolve, reject; const promise = new Promise((a, b) => { resolve = a; reject = b; }); return { promise, resolve, reject }; };
const settle = async () => { await vue.nextTick(); await new Promise(setImmediate); await vue.nextTick(); };
function evaluate(source, globals, requireModule) {
  const exports = {};
  const code = ts.transpileModule(source.replaceAll('import.meta.client', 'true'), { compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022 } }).outputText;
  vm.runInNewContext(code, { exports, require: requireModule, URL, AbortController, console, ...vue, ...globals });
  return exports;
}
function loadModule(name, globals = {}, requireModule = () => {}) { return evaluate(fs.readFileSync(path.join(__dirname, '../app', name), 'utf8'), globals, requireModule); }
const queryTools = loadModule('utils/square-query.ts');
const apiClientExports = evaluate(fs.readFileSync(path.join(__dirname, '../../../packages/api-client/src/index.ts'), 'utf8'), { crypto: require('node:crypto').webcrypto }, () => {});
const links = loadModule('utils/public-navigation.ts');
const renderer = vue.createRenderer({ createElement: () => ({}), createText: () => ({}), createComment: () => ({}), insert() {}, remove() {}, setText() {}, setElementText() {}, patchProp() {}, parentNode: () => null, nextSibling: () => null });
const card = () => ({ id: 'publication-test', title: '测试作品', type: 'book', tags: [], liked: false, favorited: false, likeCount: 0, favoriteCount: 0, viewCount: 0 });
const catalog = (items = [], page = 1, total = items.length) => ({ items, page, pageSize: 12, total, topics: [], series: [] });

async function mountFile(filename, api, options = {}) {
  api = { ...api, client: { mediaSource: async url => ({ url, release() {} }), observeMedia: () => () => {}, ...api.client } };
  const route = options.route || vue.reactive({ path: '/square', fullPath: '/square', query: {} });
  const router = { push: async ({ query }) => { route.query = query; route.fullPath = '/square?' + new URLSearchParams(query); }, replace: async ({ query }) => { route.query = query; }, ...options.router };
  const auth = { user: vue.ref({ id: 'user-test' }), balance: vue.ref(20), loaded: vue.ref(true), loading: vue.ref(false), loadError: vue.ref(''), load: async () => {}, logout: async () => {}, ...options.auth };
  const state = new Map();
  const globals = {
    useRoute: () => route, useRouter: () => router, navigateTo: options.navigateTo || (async () => {}), useSeoMeta() {}, definePageMeta() {},
    useRuntimeConfig: () => ({ public: { studioBase: 'https://studio.example.invalid', apiBase: '' } }),
    useState: (key, factory) => { if (!state.has(key)) state.set(key, vue.ref(factory())); return state.get(key); },
    window: { location: { origin: 'https://site.example.invalid' }, addEventListener() {}, removeEventListener() {}, scrollY: 0, setTimeout, clearTimeout, setInterval, clearInterval, requestAnimationFrame: callback => callback(), scrollTo() {}, ...options.window },
    document: { addEventListener() {}, removeEventListener() {}, body: { style: {} }, activeElement: null, ...options.document },
    sessionStorage: options.storage || { getItem: () => null, setItem() {}, removeItem() {} },
    localStorage: options.localStorage || { getItem: () => null, setItem() {} },
    navigator: options.navigator || {},
    ResizeObserver: class { observe() {} disconnect() {} },
    crypto: require('node:crypto').webcrypto,
    ...options.globals,
  };
  // Nuxt owns request cancellation; this stub preserves its latest-key result contract.
  globals.useAsyncData = (key, handler) => {
    const data = vue.ref(null), pending = vue.ref(false), error = vue.ref(null);
    let version = 0;
    const refresh = async () => { const current = ++version; pending.value = true; error.value = null; try { const value = await handler(); if (current === version) data.value = value; } catch (failure) { if (current === version) error.value = failure; } finally { if (current === version) pending.value = false; } };
    if (typeof key === 'function') vue.watch(key, () => { data.value = null; void refresh(); });
    return refresh().then(() => ({ data, pending, error, refresh }));
  };
  const modules = { vue, '@starpage/api-client': { ApiError, createRequestKey: apiClientExports.createRequestKey, formatApiError: e => e.message }, '~/utils/square-query': queryTools, '~/utils/public-navigation': links, '~/composables/useSiteApi': { useSiteApi: () => api, useSiteAuth: () => auth }, './useSiteApi': { useSiteApi: () => api, useSiteAuth: () => auth }, '~/composables/useSiteToast': { useSiteToast: () => ({ success() {}, error() {} }) } };
  modules['~/utils/editorial'] = loadModule('utils/editorial.ts');
  modules['~/utils/course-query'] = loadModule('utils/course-query.ts', globals, name => modules['~/utils/editorial']);
  function requireModule(name) { if (modules[name]) return modules[name]; if (name.endsWith('.vue')) return {}; throw new Error('未声明依赖：' + name); }
  modules['vue-router'] = { onBeforeRouteLeave() {} };
  modules['@starpage/ui/document-fonts.css'] = {};
  modules['@starpage/ui/document-fonts'] = { loadDocumentFonts: () => Promise.resolve() };
  modules['@starpage/document-schema'] = evaluate(fs.readFileSync(path.join(__dirname, '../../../packages/document-schema/src/index.ts'), 'utf8'), {}, requireModule);
  modules['~/composables/useSquareState'] = loadModule('composables/useSquareState.ts', globals, requireModule);
  modules['~/composables/usePublicationActions'] = loadModule('composables/usePublicationActions.ts', globals, requireModule);
  modules['~/composables/useReaderAudio'] = loadModule('composables/useReaderAudio.ts', globals, requireModule);
  modules['~/composables/useReadingPosition'] = loadModule('composables/useReadingPosition.ts', globals, requireModule);
  modules['~/composables/useActivityParticipation'] = loadModule('composables/useActivityParticipation.ts', globals, requireModule);
  modules['~/composables/useMembershipPurchase'] = loadModule('composables/useMembershipPurchase.ts', globals, requireModule);
  modules['~/composables/useCourseStudy'] = loadModule('composables/useCourseStudy.ts', globals, requireModule);
  const source = fs.readFileSync(path.join(__dirname, '../app', filename), 'utf8');
  const { descriptor } = parse(source, { filename });
  const compiled = compileScript(descriptor, { id: filename });
  const component = evaluate(compiled.content, globals, requireModule).default;
  let pageState;
  const child = { ...component, async setup(props, context) { pageState = await component.setup(props, context); return () => null; } };
  const app = renderer.createApp({ render: () => vue.h(vue.Suspense, null, { default: () => vue.h(child, options.props || {}) }) });
  app.mount({});
  for (let i = 0; i < 10 && !pageState; i++) await settle();
  assert.ok(pageState, '页面 setup 应完成');
  return { state: pageState, route, auth, unmount: () => app.unmount() };
}

function mountReaderComposable(filename, exported, options, api = {}, browser = {}) {
  const siteApi = { ...api, client: { mediaSource: async url => ({ url, release() {} }), observeMedia: () => () => {}, ...api.client } };
  const globals = { window: { setTimeout, clearTimeout, ...browser.window }, localStorage: browser.localStorage || { getItem: () => null, setItem() {} }, ...browser.globals };
  const module = loadModule('composables/' + filename, globals, name => name === 'vue' ? vue : name === './useSiteApi' ? { useSiteApi: () => siteApi } : name.includes('public-navigation') ? links : { ApiError, formatApiError: e => e.message });
  let state;
  const app = renderer.createApp({ setup() { state = module[exported](options); return () => null; } }); app.mount({});
  return { state, unmount: () => app.unmount() };
}
require('./reader-tests.cjs')({ test, assert, vue, deferred, settle, ApiError, mountReaderComposable, mountFile });
require('./editorial-tests.cjs')({ test, assert, vue, deferred, settle, ApiError, mountFile });
require('./academy-tests.cjs')({ test, assert, vue, deferred, settle, ApiError, mountFile });
require('./remaining-public-tests.cjs')({ test, assert, vue, deferred, settle, ApiError, mountFile });

test('广场参数：非法数组、类型、页码回退，末页窗口包含当前页', () => {
  const parsed = queryTools.parseSquareQuery({ type: ['video'], q: ['bad'], page: 'NaN', sort: 'invalid' });
  assert.equal(parsed.type, 'book'); assert.equal(parsed.q, ''); assert.equal(parsed.page, 1); assert.equal(parsed.sort, 'latest');
  assert.deepEqual(Array.from(queryTools.squarePageNumbers(12, 15)), [10, 11, 12, 13, 14]);
  assert.deepEqual(Array.from(queryTools.squarePageNumbers(15, 15)), [11, 12, 13, 14, 15]);
  assert.equal(queryTools.parseSquareQuery(null).page, 1);
});

test('公开导航：拒绝脚本和协议相对地址，工作台通知进入配置的创作台', () => {
  for (const value of ['javascript:alert(1)', '//outside.example.invalid', '/\\outside', 'https://name:pass@example.invalid']) assert.equal(links.publicLink(value), '');
  assert.equal(links.notificationLink('/assignments?assignment=one', 'https://studio.example.invalid/'), 'https://studio.example.invalid/assignments?assignment=one');
  assert.equal(links.notificationLink('/membership', 'https://studio.example.invalid'), '/membership');
});

test('首页：空数据保持零统计和空作品，不生成虚构创作者', async t => {
  const page = await mountFile('pages/index.vue', { get: async () => ({ featuredWorks: [], banners: [], plans: [], latestArticles: [], activities: [], stats: { works: 0, creators: 0, chapters: 0, courses: 0 } }) }); t.after(page.unmount);
  assert.equal(page.state.home.value.stats.creators, 0); assert.equal(page.state.heroWork.value, undefined); assert.equal(page.state.works.value.length, 0);
});

test('广场：返回改变查询时刷新对应类型与页码，提交搜索重置页码', async t => {
  const requests = [];
  const page = await mountFile('pages/square.vue', { get: async (url, query) => { if (url.includes('/topics')) return []; requests.push(query); return catalog([card()], query.page, 240); } }); t.after(page.unmount);
  page.route.query = { type: 'card', page: '9', q: '星光' }; await settle(); assert.equal(requests.at(-1).type, 'card'); assert.equal(requests.at(-1).page, 9); assert.equal(page.state.search.value, '星光');
  page.state.search.value = '新的故事'; await page.state.submitSearch(); await settle(); assert.equal(requests.at(-1).page, 1); assert.equal(requests.at(-1).q, '新的故事');
});

test('广场：作品读取失败与空结果区分，专题仍可显示', async t => {
  let failed = true;
  const page = await mountFile('pages/square.vue', { get: async url => { if (url.includes('/topics')) return [{ id: 'topic-test', title: '专题', workIds: [] }]; if (failed) throw new Error('读取失败'); return catalog(); } }); t.after(page.unmount);
  assert.equal(page.state.error.value.message, '读取失败'); assert.equal(page.state.topics.value.length, 1); failed = false; await page.state.refresh(); assert.equal(page.state.error.value, null); assert.equal(page.state.data.value.total, 0);
});

test('广场：相同作品互动串行，未确认响应先查询再解除操作保护', async t => {
  const pending = deferred(); let writes = 0;
  const page = await mountFile('pages/square.vue', { get: async url => { if (url.includes('/topics')) return []; if (url.endsWith('/publication-test')) return { publication: { likeCount: 1, favoriteCount: 0 }, liked: true, favorited: false }; return catalog([card()]); }, post: () => { writes++; return pending.promise; } }); t.after(page.unmount);
  const work = page.state.data.value.items[0]; const first = page.state.actions.toggle(work, 'like'); await settle(); await page.state.actions.toggle(work, 'favorite'); assert.equal(writes, 1);
  pending.reject(new ApiError('未确认', 503, 1504)); await first; await page.state.actions.toggle(work, 'like'); assert.equal(writes, 1); assert.equal(page.state.actions.needsCheck.has(work.id), true);
  await page.state.actions.inspect(work); assert.equal(work.liked, true); assert.equal(work.likeCount, 1); assert.equal(page.state.actions.needsCheck.has(work.id), false);
});

test('通知：刷新失败保留已有通知，标记失败显示错误', async t => {
  let fail = false;
  const page = await mountFile('components/SiteNotifications.vue', { get: async () => { if (fail) throw new Error('通知网络失败'); return { items: [{ id: 'note-test', title: '提醒', read: false }], unread: 1 }; }, post: async () => { throw new Error('标记失败'); } }); t.after(page.unmount);
  await settle(); fail = true; await page.state.load(); assert.equal(page.state.items.value.length, 1); assert.equal(page.state.unread.value, 1); assert.equal(page.state.error.value, '通知网络失败'); await page.state.markAllRead(); assert.equal(page.state.error.value, '标记失败');
});

test('公共弹窗：打开锁定滚动，关闭还原原焦点与滚动样式', async t => {
  const props = vue.reactive({ open: false, title: '导航' }); let focused = 0; let opened = 0;
  const body = { style: { overflow: 'auto' } }; const previous = { isConnected: true, focus: () => { focused++; } };
  const page = await mountFile('components/SiteDialog.vue', {}, { props, document: { body, activeElement: previous } }); t.after(page.unmount);
  page.state.dialog.value = { open: false, showModal() { this.open = true; opened++; }, close() { this.open = false; } };
  props.open = true; await settle(); assert.equal(opened, 1); assert.equal(body.style.overflow, 'hidden');
  props.open = false; await settle(); assert.equal(body.style.overflow, 'auto'); assert.equal(focused, 1);
});

test('通知：切换账号后旧的标记结果不能清空新通知', async t => {
  const pending = deferred();
  const user = vue.ref({ id: 'first-user' });
  const page = await mountFile('components/SiteNotifications.vue', { get: async () => ({ items: [{ id: 'note-test', read: false }], unread: 1 }), post: () => pending.promise }, { auth: { user } }); t.after(page.unmount);
  await settle(); const write = page.state.markAllRead(); user.value = { id: 'new-user' }; await settle(); pending.resolve({}); await write; assert.equal(page.state.items.value.length, 0);
  await page.state.load(); assert.equal(page.state.unread.value, 1); assert.equal(page.state.items.value[0].read, false);
});

function authFixture(get) {
  let currentApp = {};
  const state = new WeakMap();
  function values() { if (!state.has(currentApp)) state.set(currentApp, new Map()); return state.get(currentApp); }
  const globals = { useNuxtApp: () => currentApp, useRuntimeConfig: () => ({ public: { apiBase: '' } }), useState: (key, factory) => { const store = values(); if (!store.has(key)) store.set(key, vue.ref(factory())); return store.get(key); }, useCookie: key => { const store = values(); if (!store.has(key)) store.set(key, vue.ref(null)); return store.get(key); } };
  const module = loadModule('composables/useSiteApi.ts', globals, name => ({ createApiClient: () => ({ get, post: async () => {} }), ApiError, formatApiError: e => e.message }));
  return { module, switchApp() { currentApp = {}; } };
}

test('登录状态：多组件并发共享查询，网络故障保留凭据并允许重试', async () => {
  const pending = deferred(); let calls = 0;
  const fixture = authFixture(() => { calls++; return calls === 1 ? pending.promise : Promise.resolve({ user: { id: 'user-test' }, account: { balance: 10 } }); });
  const first = fixture.module.useSiteAuth(); first.api.token.value = require('node:crypto').randomUUID(); const second = fixture.module.useSiteAuth(); const a = first.load(), b = second.load(); assert.equal(calls, 1);
  pending.reject(new Error('网络失败')); await Promise.all([a, b]); assert.ok(first.api.token.value); assert.equal(first.loaded.value, false); assert.equal(first.loadError.value, '网络失败'); await first.load(); assert.equal(first.user.value.id, 'user-test'); assert.equal(calls, 2);
});

test('登录状态：不同 Nuxt 请求隔离，退出后迟到资料不能恢复用户', async () => {
  const pending = deferred(); const fixture = authFixture(() => pending.promise);
  const auth = fixture.module.useSiteAuth(); auth.api.token.value = require('node:crypto').randomUUID(); const loading = auth.load(); await auth.logout(); pending.resolve({ user: { id: 'old-user' }, account: { balance: 10 } }); await loading; assert.equal(auth.user.value, null);
  fixture.switchApp(); const other = fixture.module.useSiteAuth(); assert.equal(other.user.value, null); assert.equal(other.api.token.value, null);
});
