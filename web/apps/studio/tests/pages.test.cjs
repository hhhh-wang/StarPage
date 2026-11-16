const assert = require("node:assert/strict");
const test = require("node:test");
const fs = require("node:fs");
const path = require("node:path");
const vm = require("node:vm");
const vue = require("vue");
const { parse, compileScript } = require("vue/compiler-sfc");
const ts = require("typescript");
class TestApiError extends Error {
  constructor(message, status, code) { super(message); this.status = status; this.code = code; }
  get commitUnconfirmed() { return Number(this.code) === 1504; }
}
const schemaExports = {};
vm.runInNewContext(ts.transpileModule(fs.readFileSync(path.join(__dirname, "../../../packages/document-schema/src/index.ts"), "utf8"), { compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022 } }).outputText, { exports: schemaExports, crypto: require("node:crypto").webcrypto });
const apiClientExports = {};
vm.runInNewContext(ts.transpileModule(fs.readFileSync(path.join(__dirname, "../../../packages/api-client/src/index.ts"), "utf8"), { compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022 } }).outputText, { exports: apiClientExports, crypto: require("node:crypto").webcrypto });

const renderer = vue.createRenderer({
  createElement: () => ({}), createText: () => ({}), createComment: () => ({}),
  insert() {}, remove() {}, setText() {}, setElementText() {}, patchProp() {},
  parentNode: () => null, nextSibling: () => null,
});

const settle = async () => { await vue.nextTick(); await new Promise(setImmediate); await vue.nextTick(); };
const deferred = () => {
  let resolve, reject;
  const promise = new Promise((accept, decline) => { resolve = accept; reject = decline; });
  return { promise, resolve, reject };
};
const list = (items = [], total = items.length) => ({ items, total, series: [], page: 1, pageSize: 24 });

// 编译真实 SFC 的 setup，并用 Vue 无界面 renderer 运行生命周期与 watch；仅替换外部 API。
function mountPage(filename, api, options = {}) {
  const mediaApi = { mediaSource: async url => ({ url, release() {} }), observeMedia: () => () => {}, ...api };
  const filenamePath = path.join(__dirname, "../src/views", filename);
  const { descriptor } = parse(fs.readFileSync(filenamePath, "utf8"), { filename: filenamePath });
  const script = compileScript(descriptor, { id: filename });
  const code = ts.transpileModule(script.content, { compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022 } }).outputText;
  const exports = {};
  const route = options.route || { params: {}, query: {} };
  const router = options.router || { push: async () => {}, replace: async () => {} };
  const guards = {};
  const mocks = {
    "vue": vue,
    "vue-router": { useRouter: () => router, useRoute: () => route, onBeforeRouteLeave: (guard) => { guards.leave = guard; }, onBeforeRouteUpdate: (guard) => { guards.update = guard; } },
    "@starpage/api-client": { formatApiError: (error) => error.message, ApiError: TestApiError, createRequestKey: apiClientExports.createRequestKey },
    "@starpage/document-schema": schemaExports,
    "@starpage/ui/document-fonts.css": {},
    "@starpage/ui/document-fonts": { loadDocumentFonts: () => Promise.resolve() },
    "../lib/api": { api: mediaApi, SITE_BASE_URL: "https://site.example.invalid", downloadPrivateFile: options.downloadPrivateFile || (async () => {}) },
    "../lib/jobs": { watchJob: options.watchJob || (() => ({ cancel() {} })) },
    "../stores/session": { useSessionStore: () => ({ user: {id:'page-owner-test'}, balance: 120, displayName: "测试创作者", refreshProfile: async () => {}, applyProfile() {}, ...options.session }) },
    "../stores/toast": { useToastStore: () => ({ error() {}, info() {}, success() {} }) },
  };
  const mediaExports = {};
  vm.runInNewContext(ts.transpileModule(fs.readFileSync(path.join(__dirname, "../src/lib/media-library.ts"), "utf8"), { compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022 } }).outputText, {
    exports: mediaExports,
    require(name) { return name === "./api" ? mocks["../lib/api"] : mocks[name]; },
    window: { confirm: options.confirm || (() => true) },
    navigator: options.navigator || {},
  });
  mocks["../lib/media-library"] = mediaExports;
  const publicationExports = {};
  vm.runInNewContext(ts.transpileModule(fs.readFileSync(path.join(__dirname, "../src/lib/publication.ts"), "utf8"), { compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022 } }).outputText, {
    exports: publicationExports,
    require: name => name === './api' ? mocks['../lib/api'] : mocks[name],
    sessionStorage: options.sessionStorage || { getItem: () => null, setItem() {}, removeItem() {} },
  });
  mocks['../lib/publication'] = publicationExports;
  const contentExports = {};
  vm.runInNewContext(ts.transpileModule(fs.readFileSync(path.join(__dirname, "../src/lib/content-operations.ts"), "utf8"), {compilerOptions: {module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022}}).outputText, {
    exports: contentExports, require: name => name === './api' ? mocks['../lib/api'] : mocks[name],
    sessionStorage: options.sessionStorage || {getItem: () => null, setItem() {}, removeItem() {}},
  });
  mocks['../lib/content-operations'] = contentExports;
  const checkoutExports = {};
  vm.runInNewContext(ts.transpileModule(fs.readFileSync(path.join(__dirname, "../src/views/billing/checkout.ts"), "utf8"), { compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022 } }).outputText, {
    exports: checkoutExports,
    require(name) { return name === "../../lib/api" ? mocks["../lib/api"] : mocks[name]; },
    window: { setTimeout, clearTimeout, ...options.window },
    document: options.document || { visibilityState: "visible", addEventListener() {}, removeEventListener() {} },
    sessionStorage: options.sessionStorage || { getItem: () => null, setItem() {}, removeItem() {} },
    crypto: require("node:crypto").webcrypto, AbortController, ...options.globals,
  });
  mocks["./billing/checkout"] = checkoutExports;
  const printExports = {};
  vm.runInNewContext(ts.transpileModule(fs.readFileSync(path.join(__dirname, "../src/views/works/print-order.ts"), "utf8"), { compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022 } }).outputText, {
    exports: printExports,
    require(name) { return name === "../../lib/api" ? mocks["../lib/api"] : mocks[name]; },
    window: { setTimeout, clearTimeout, confirm: options.confirm || (() => true), ...options.window },
    sessionStorage: options.sessionStorage || { getItem: () => null, setItem() {}, removeItem() {} },
    AbortController,
  });
  mocks["./works/print-order"] = printExports;
  const learningExports = {};
  vm.runInNewContext(ts.transpileModule(fs.readFileSync(path.join(__dirname, "../src/views/education/learning.ts"), "utf8"), { compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022 } }).outputText, { exports: learningExports });
  mocks["./education/learning"] = learningExports;
  mocks["../../lib/api"] = { ...mocks["../lib/api"], absoluteApiUrl: value => value };
  vm.runInNewContext(code, {
    exports,
    require: (name) => {
      if (mocks[name]) return mocks[name];
      if (name.endsWith(".vue")) return { default: {} };
      throw new Error(`未声明的测试依赖：${name}`);
    },
    window: { innerWidth: 1440, innerHeight: 900, location: { origin: "https://studio.example.invalid" }, setTimeout, clearTimeout, setInterval, clearInterval, addEventListener() {}, removeEventListener() {}, confirm: options.confirm || (() => true), ...options.window },
    document: options.document || { visibilityState: "visible", addEventListener() {}, removeEventListener() {} },
    HTMLAudioElement: options.HTMLAudioElement || class {},
    navigator: options.navigator || {},
    localStorage: options.storage || { getItem: () => null, setItem() {}, removeItem() {} },
    sessionStorage: options.sessionStorage || { getItem: () => null, setItem() {}, removeItem() {} },
    crypto: require("node:crypto").webcrypto,
    AbortController,
    console,
    ...options.globals,
  });
  let state;
  const component = exports.default;
  const app = renderer.createApp({
    ...component,
    setup(props, context) {
      state = component.setup(props, context);
      return () => null;
    },
  }, options.props);
  app.mount({});
  return { state, guards, setProps: (next) => Object.assign(app._instance.props, next), unmount: () => app.unmount() };
}

const accountFixture = () => ({ user: { id: 'user-test', nickname: '原昵称', kidMode: false, minor: false, email: '', bio: '原简介', preferredContentLanguage: 'zh-CN', exportWatermark: '', createdAt: '2026-01-01T00:00:00Z' }, account: { balance: 20 }, stats: { works: 2, published: 1, likes: 3 } });
require('./billing-tests.cjs')({ test, assert, mountPage, settle, deferred, TestApiError });
require('./education-tests.cjs')({ test, assert, mountPage, settle, deferred, TestApiError });
require('./delivery-tests.cjs')({ test, assert, mountPage, settle, deferred, TestApiError });
const profileAPI = (overrides = {}) => ({
  get: async (url) => {
    if (url === '/api/v1/me') return accountFixture();
    if (url.endsWith('/notifications')) return { items: [{ id: 'notice-test', read: false }] };
    if (url.endsWith('/sessions') || url.endsWith('/agreements')) return [];
    return null;
  },
  ...overrides,
});

test('登录：空凭据与未勾选协议不能提交，非法跳转返回首页', async () => {
  for (const redirect of ['https://outside.example.invalid', '//outside.example.invalid', '/\\outside.example.invalid', '/login?redirect=/']) {
    let calls = 0; let destination;
    const page = mountPage('LoginView.vue', {}, { route: { query: { redirect } }, session: { login: async () => { calls++; } }, router: { replace: async (value) => { destination = value; } } });
    try {
      assert.equal(page.state.phone.value, ''); assert.equal(page.state.password.value, '');
      page.state.phone.value = '1' + '0'.repeat(10); page.state.password.value = 'x'.repeat(12);
      await page.state.submit(); assert.equal(calls, 0);
      page.state.agree.value = true;
      await page.state.submit(); assert.equal(calls, 1); assert.equal(destination, '/');
    } finally { page.unmount(); }
  }
});

test('登录：验证码必须为六位数字，卸载后的发送响应不创建倒计时', async () => {
  const pending = deferred(); let timers = 0;
  const page = mountPage('LoginView.vue', { post: () => pending.promise }, { window: { setInterval: () => { timers++; return 1; } } });
  page.state.phone.value = '1' + '0'.repeat(10); page.state.mode.value = 'sms'; page.state.agree.value = true;
  page.state.smsCode.value = 'abcdef'; assert.equal(page.state.canSubmit.value, false);
  const send = page.state.sendSMSCode(); page.unmount(); pending.resolve({}); await send;
  assert.equal(timers, 0);
});

test('密码恢复：重复提交被拦截，未确认结果不再次重置', async (t) => {
  const pending = deferred(); let calls = 0;
  const page = mountPage('LoginView.vue', { post: () => { calls++; return pending.promise; } }); t.after(page.unmount);
  page.state.resetPhone.value = '1' + '0'.repeat(10); page.state.resetCode.value = '1'.repeat(6); page.state.resetPassword.value = 'x'.repeat(12);
  const reset = page.state.submitReset(); await page.state.submitReset(); assert.equal(calls, 1);
  pending.reject(new TestApiError('未确认', 503, 1504)); await reset; await page.state.submitReset();
  assert.equal(calls, 1); assert.equal(page.state.resetUnconfirmed.value, true); assert.match(page.state.resetError.value, /尝试使用新密码登录/);
});

test('注册：协议默认未勾选，未确认时保留表单并阻止重复注册', async (t) => {
  let calls = 0;
  const page = mountPage('RegisterView.vue', {}, { session: { register: async () => { calls++; throw new TestApiError('未确认', 503, 1504); } } }); t.after(page.unmount);
  assert.equal(page.state.agree.value, false);
  page.state.phone.value = '1' + '0'.repeat(10); page.state.password.value = 'x'.repeat(12); page.state.nickname.value = '新创作者';
  await page.state.submit(); assert.equal(calls, 0);
  page.state.agree.value = true; await page.state.submit(); await page.state.submit();
  assert.equal(calls, 1); assert.equal(page.state.nickname.value, '新创作者'); assert.equal(page.state.unconfirmed.value, true);
});

test('资料：单区失败不阻断其他资料，非法 tab 回退且路由变化同步', async (t) => {
  const defaults = profileAPI(); const route = vue.reactive({ query: { tab: 'unknown' } });
  const page = mountPage('ProfileView.vue', profileAPI({ get: async (url) => { if (url.endsWith('/sessions')) throw new Error('设备读取失败'); return defaults.get(url); } }), { route }); t.after(page.unmount);
  await settle();
  assert.equal(page.state.form.nickname, '原昵称'); assert.equal(page.state.resourceLoaded.notifications, true); assert.equal(page.state.resourceErrors.sessions, '设备读取失败');
  assert.equal(page.state.activeTab.value, 'profile');
  route.query.tab = 'notifications'; await settle(); assert.equal(page.state.activeTab.value, 'notifications');
});

test('资料：签到刷新保留未保存草稿，余额取实际响应', async (t) => {
  const defaults = profileAPI(); let checked = false;
  const page = mountPage('ProfileView.vue', profileAPI({ get: async (url) => url === '/api/v1/me' && checked ? { ...accountFixture(), account: { balance: 30 } } : defaults.get(url), post: async () => { checked = true; return { message: '已签到', account: { balance: 30 } }; } })); t.after(page.unmount);
  await settle(); page.state.form.bio = '尚未保存的简介'; await page.state.checkin();
  assert.equal(page.state.form.bio, '尚未保存的简介'); assert.equal(page.state.dirty.value, true); assert.equal(page.state.account.value.balance, 30);
});

test('资料：保存使用独立快照，响应不覆盖提交期间继续输入的字段', async (t) => {
  const pending = deferred(); let body; let writes = 0;
  const page = mountPage('ProfileView.vue', profileAPI({ patch: (_url, input) => { body = input; writes++; return pending.promise; } })); t.after(page.unmount);
  await settle(); page.state.form.nickname = '第一版昵称';
  const save = page.state.saveProfile(); page.state.form.nickname = '继续编辑的昵称'; await page.state.saveProfile();
  assert.equal(body.nickname, '第一版昵称'); assert.equal(writes, 1);
  pending.resolve({ ...accountFixture().user, nickname: '第一版昵称' }); await save;
  assert.equal(page.state.form.nickname, '继续编辑的昵称'); assert.equal(page.state.user.value.nickname, '第一版昵称'); assert.equal(page.state.dirty.value, true);
});

test('资料：未确认保存必须成功查询并显式核对后才能再次保存', async (t) => {
  let writes = 0; let failRead = false; const defaults = profileAPI();
  const page = mountPage('ProfileView.vue', profileAPI({ get: async (url) => { if (failRead && url === '/api/v1/me') throw new Error('仍无法读取'); return defaults.get(url); }, patch: async () => { writes++; throw new TestApiError('未确认', 503, 1504); } })); t.after(page.unmount);
  await settle(); page.state.form.bio = '待确认的修改'; await page.state.saveProfile(); await page.state.saveProfile(); assert.equal(writes, 1);
  failRead = true; await page.state.inspectProfile(); page.state.resolveProfile(false); assert.equal(page.state.profileUnconfirmed.value, true);
  failRead = false; await page.state.inspectProfile(); assert.equal(page.state.profileUnconfirmed.value, true); assert.equal(page.state.form.bio, '待确认的修改');
  page.state.resolveProfile(false); assert.equal(page.state.profileUnconfirmed.value, false); assert.equal(page.state.dirty.value, true);
});

test('资料：迟到的首次读取不能撤销已保存资料', async (t) => {
  const old = deferred(); let reads = 0;
  const defaults = profileAPI();
  const page = mountPage('ProfileView.vue', profileAPI({ get: async (url) => { if (url !== '/api/v1/me') return defaults.get(url); reads++; return reads === 2 ? old.promise : accountFixture(); }, patch: async (_url, body) => ({ ...accountFixture().user, ...body }) })); t.after(page.unmount);
  await settle(); const refresh = page.state.loadResource('profile'); page.state.form.nickname = '已保存的新昵称'; await page.state.saveProfile();
  old.resolve(accountFixture()); await refresh;
  assert.equal(page.state.user.value.nickname, '已保存的新昵称'); assert.equal(page.state.form.nickname, '已保存的新昵称');
});

test('反馈：重复提交被拦截，响应不清空后来输入的内容', async (t) => {
  const pending = deferred(); let writes = 0; let submitted;
  const page = mountPage('ProfileView.vue', profileAPI({ post: (_url, body) => { writes++; submitted = body; return pending.promise; } })); t.after(page.unmount);
  await settle(); page.state.feedback.content = '希望改善页面的清晰度'; const send = page.state.submitFeedback();
  page.state.feedback.content = '刚刚补充的新问题'; await page.state.submitFeedback(); assert.equal(writes, 1); assert.equal(submitted.content, '希望改善页面的清晰度');
  pending.resolve({}); await send; assert.equal(page.state.feedback.content, '刚刚补充的新问题');
});

test('账号注销：未确认后先查询状态，查询失败不能解除重复提交保护', async (t) => {
  let writes = 0; let failed = false; const defaults = profileAPI();
  const page = mountPage('ProfileView.vue', profileAPI({ get: async (url) => { if (failed && url.endsWith('/deletion')) throw new Error('查询失败'); return defaults.get(url); }, post: async () => { writes++; throw new TestApiError('未确认', 503, 1504); } })); t.after(page.unmount);
  await settle(); page.state.deletionForm.password = 'x'.repeat(12); page.state.deletionForm.confirmed = true;
  await page.state.requestDeletion(); failed = true; await page.state.loadResource('privacy'); await page.state.requestDeletion(); assert.equal(writes, 1);
  failed = false; await page.state.loadResource('privacy'); assert.equal(page.state.deletionUnconfirmed.value, false);
});

test("作品：迟到的旧请求和错误不能覆盖当前类型", async (t) => {
  const first = deferred();
  const second = deferred();
  const requests = [];
  const page = mountPage("WorksView.vue", { get: (_url, query) => {
    requests.push(query);
    return requests.length === 1 ? first.promise : second.promise;
  } });
  t.after(page.unmount);
  page.state.setType("video");
  await settle();
  second.resolve(list([{ id: "new-video", title: "新视频" }], 1));
  await settle();
  first.reject(new Error("旧请求失败"));
  await settle();
  assert.equal(requests[1].type, "video");
  assert.equal(page.state.works.value[0].id, "new-video");
  assert.equal(page.state.loadError.value, "");
  assert.equal(page.state.loading.value, false);
});

test("作品：末页删除最后一项时回到仍有数据的上一页", async (t) => {
  const requests = [];
  const responses = [list([{ id: "first" }], 25), list([{ id: "last" }], 25), list([], 24), list([{ id: "remaining" }], 24)];
  const page = mountPage("WorksView.vue", { get: async (_url, query) => { requests.push(query); return responses.shift(); } });
  t.after(page.unmount);
  await settle();
  await page.state.changePage(2);
  assert.equal(page.state.page.value, 2);
  await page.state.load();
  assert.equal(page.state.page.value, 1);
  assert.equal(page.state.works.value[0].id, "remaining");
  assert.deepEqual(requests.map((query) => query.page), [1, 2, 2, 1]);
});

test("作品：失败可重试，筛选重置页码，回收站不沿用发布筛选", async (t) => {
  let fail = true;
  const requests = [];
  const page = mountPage("WorksView.vue", { get: async (_url, query) => {
    requests.push(query);
    if (fail) throw new Error("网络暂时不可用");
    return list([], 72);
  } });
  t.after(page.unmount);
  await settle();
  assert.equal(page.state.loadError.value, "网络暂时不可用");
  fail = false;
  await page.state.load();
  assert.equal(page.state.loadError.value, "");
  await page.state.changePage(3);
  page.state.statusFilter.value = "published";
  await settle();
  assert.equal(requests.at(-1).page, 1);
  assert.equal(requests.at(-1).status, "published");
  page.state.toggleRecycle();
  await settle();
  assert.equal(requests.at(-1).view, "trash");
  assert.equal(requests.at(-1).type, undefined);
  assert.equal(requests.at(-1).status, undefined);
});

test("首页：作品加载失败时仍展示独立加载成功的任务与发布记录", async (t) => {
  const page = mountPage("HomeView.vue", { get: async (url, query) => {
    if (url.includes("jobs")) return list([{ id: query.status, status: query.status }], query.status === "running" ? 5 : 4);
    if (query.status === "published") return list([{ id: "published" }]);
    throw new Error("作品加载失败");
  } });
  t.after(page.unmount);
  await settle();
  assert.equal(page.state.workError.value, "作品加载失败");
  assert.equal(page.state.jobError.value, "");
  assert.equal(page.state.activeJobTotal.value, 9);
  assert.equal(page.state.latestPublished.value[0].id, "published");
});

test("开始创作：空主题聚焦错误字段，重复提交被拦截，失败保留输入", async (t) => {
  const request = deferred();
  let submitted = 0;
  let focused = false;
  const page = mountPage("BookCreateView.vue", { post: () => { submitted += 1; return request.promise; } });
  t.after(page.unmount);
  page.state.themeInput.value = { focus: () => { focused = true; } };
  await page.state.startCreate();
  assert.equal(submitted, 0);
  assert.equal(focused, true);
  assert.ok(page.state.themeError.value);
  page.state.startForm.theme = "会发光的种子";
  page.state.startForm.title = "种子的旅程";
  const submit = page.state.startCreate();
  await page.state.startCreate();
  assert.equal(submitted, 1);
  request.reject(new Error("创建失败"));
  await submit;
  assert.equal(page.state.createError.value, "创建失败");
  assert.equal(page.state.startForm.theme, "会发光的种子");
  assert.equal(page.state.startForm.title, "种子的旅程");
  assert.equal(page.state.creating.value, false);
});

const bookFixture = () => ({
  work: { id: "work-test", title: "纸飞机", style: "柔光水彩", updatedAt: "2026-01-01T00:00:00Z" },
  book: { step: 1, theme: "纸飞机寻找家", story: "第一版故事", synopsis: "寻找回家的路", moral: "勇敢", genre: "童话", ageRange: "3-6岁", language: "zh-CN", perspective: "第三人称", wordTarget: 600, deepThink: false, webSearch: false, personification: false, characters: [], shots: [], updatedAt: "2026-01-01T00:00:00Z" },
});
const estimate = { cost: 3, balance: 100, canRun: true };
const bookRoute = () => ({ params: { id: "work-test" } });

test("向导：保存期间继续编辑时补存新快照，退出等待最后一次提交", async (t) => {
  const writes = [];
  const first = deferred();
  const second = deferred();
  let navigated = false;
  const page = mountPage("BookCreateView.vue", {
    get: async () => bookFixture(), post: async () => estimate,
    patch: (_url, body) => { writes.push(body); return writes.length === 1 ? first.promise : second.promise; },
  }, { route: bookRoute(), router: { push: async () => { navigated = true; }, replace: async () => {} } });
  t.after(page.unmount);
  await settle();
  page.state.storyDraft.value = "第一段修改";
  const save = page.state.saveBook(true);
  page.state.storyDraft.value = "保存中追加的内容";
  const exit = page.state.saveAndExit();
  first.resolve({updatedAt: "2026-01-01T00:01:00Z"});
  await settle();
  assert.equal(navigated, false);
  assert.equal(page.state.saving.value, true);
  assert.equal(page.state.dirty.value, true);
  assert.equal(writes[0].story, "第一段修改");
  assert.equal(writes[1].story, "保存中追加的内容");
  second.resolve({updatedAt: "2026-01-01T00:02:00Z"});
  await Promise.all([save, exit]);
  assert.equal(navigated, true);
  assert.equal(page.state.dirty.value, false);
});

test("向导：保存失败保留内容与原步骤，重试成功前不进入编辑器", async (t) => {
  let fail = true;
  let navigated = false, originalInput;
  const page = mountPage("BookCreateView.vue", {
    get: async url => url.includes('/content-commands/') ? {requestKey: originalInput.requestKey, operation: 'patch_book', workId: 'work-test', book: {...bookFixture().book, ...originalInput, updatedAt:"2026-01-01T00:01:00Z"}, changed:true, updatedAt:"2026-01-01T00:01:00Z"} : bookFixture(), post: async () => estimate,
    patch: async (_url, body) => { originalInput = body; if (fail) throw new Error("保存服务暂不可用"); return {updatedAt:"2026-01-01T00:02:00Z"}; },
  }, { route: bookRoute(), router: { push: async () => { navigated = true; }, replace: async () => {} }, confirm: () => false });
  t.after(page.unmount);
  await settle();
  page.state.storyDraft.value = "必须保留的手工修改";
  await page.state.changeStep(2);
  assert.equal(page.state.step.value, 1);
  assert.equal(page.state.saveError.value, "保存服务暂不可用");
  assert.equal(page.state.storyDraft.value, "必须保留的手工修改");
  await page.state.changeStep(4);
  assert.equal(navigated, false);
  assert.equal(await page.guards.leave(), false);
  fail = false;
  await page.state.inspectContentOperation();
  await page.state.changeStep(4);
  assert.equal(navigated, true);
  assert.equal(page.state.saveError.value, "");
});

test("向导：旧积分预估不能覆盖新参数，预估失败不冒用固定价格", async (t) => {
  const requests = [];
  const page = mountPage("BookCreateView.vue", {
    get: async () => bookFixture(),
    post: (_url, body) => { const item = deferred(); requests.push({ ...item, body }); return item.promise; },
  }, { route: bookRoute() });
  t.after(page.unmount);
  await settle();
  page.state.params.deepThink = true;
  await vue.nextTick();
  const latest = page.state.refreshStoryEstimate();
  requests[1].resolve({ ...estimate, cost: 7 });
  await latest;
  requests[0].resolve({ ...estimate, cost: 1 });
  await settle();
  assert.equal(page.state.storyEstimate.value.cost, 7);
  const failed = page.state.refreshStoryEstimate();
  requests[2].reject(new Error("无法预估"));
  await failed;
  assert.equal(page.state.storyEstimate.value, null);
  assert.equal(page.state.estimateError.value, "无法预估");
});

test("向导：生成预估失败或余额不足不提交任务，生成失败解锁并保留故事", async (t) => {
  let mode = "error";
  let submitted = 0;
  const page = mountPage("BookCreateView.vue", {
    get: async () => bookFixture(), patch: async () => ({}),
    post: async (url) => {
      if (url.endsWith("estimate")) {
        if (mode === "error") throw new Error("预估服务离线");
        return { ...estimate, canRun: mode === "ready" };
      }
      submitted += 1;
      return { id: "job-test", status: "queued" };
    },
  }, { route: bookRoute(), watchJob: () => ({ promise: Promise.reject(new Error("生成失败，积分已释放")), cancel() {} }) });
  t.after(page.unmount);
  await settle();
  await page.state.prepareGeneration("story");
  await page.state.confirmGeneration();
  assert.equal(submitted, 0);
  assert.equal(page.state.generationEstimateError.value, "预估服务离线");
  mode = "blocked";
  await page.state.estimateGeneration();
  await page.state.confirmGeneration();
  assert.equal(submitted, 0);
  mode = "ready";
  await page.state.estimateGeneration();
  await page.state.confirmGeneration();
  assert.equal(submitted, 1);
  assert.equal(page.state.editingLocked.value, false);
  assert.equal(page.state.storyDraft.value, "第一版故事");
  assert.equal(page.state.actionError.value, "生成失败，积分已释放");
});

test("向导：新角色创建后补存失败，重试只保存同一个角色", async (t) => {
  let creates = 0;
  let fail = true;
  const page = mountPage("BookCreateView.vue", {
    get: async () => bookFixture(),
    post: async (url, body) => { if (url.endsWith("estimate")) return estimate; creates += 1; return { id: "character-test", ...body, bookUpdatedAt:"2026-01-01T00:01:00Z" }; },
    patch: async () => { if (fail) throw new TestApiError("补存失败", 400, 1400); return {updatedAt:"2026-01-01T00:02:00Z"}; },
  }, { route: bookRoute() });
  t.after(page.unmount);
  await settle();
  page.state.openAddCharacter();
  page.state.characterDraft.name = "纸飞机";
  await page.state.saveCharacter();
  assert.equal(creates, 1);
  assert.equal(page.state.characterModalOpen.value, true);
  assert.equal(page.state.characterError.value, "补存失败");
  fail = false;
  await page.state.saveCharacter();
  assert.equal(creates, 1);
  assert.equal(page.state.characters.value.length, 1);
  assert.equal(page.state.characterModalOpen.value, false);
});

test("向导：导入空文件或读取失败保留原文，分镜重排保留 ID 并同步序号", async (t) => {
  const page = mountPage("BookCreateView.vue", { get: async () => bookFixture(), post: async () => estimate, patch: async () => ({}) }, { route: bookRoute() });
  t.after(page.unmount);
  await settle();
  const input = { value: "selected", files: [{ name: "story.md", size: 20, text: async () => "  " }] };
  await page.state.importStory({ target: input });
  assert.equal(page.state.storyDraft.value, "第一版故事");
  assert.ok(page.state.actionError.value.includes("没有可导入"));
  input.files[0].text = async () => { throw new Error("读取失败"); };
  await page.state.importStory({ target: input });
  assert.equal(page.state.storyDraft.value, "第一版故事");
  assert.equal(page.state.importing.value, false);
  page.state.addShot(); page.state.addShot(); page.state.addShot();
  const ids = Array.from(page.state.shots.value, (shot) => shot.id);
  page.state.moveShot(2, -1);
  assert.deepEqual(Array.from(page.state.shots.value, (shot) => shot.id), [ids[0], ids[2], ids[1]]);
  page.state.removeShot(0);
  assert.deepEqual(Array.from(page.state.shots.value, (shot) => shot.index), [1, 2]);
  assert.deepEqual(Array.from(page.state.shots.value, (shot) => shot.id), [ids[2], ids[1]]);
});

const editorFixture = () => ({
  work: { id: "editor-work", title: "画布测试", status: "draft", style: "柔光水彩" },
  document: {
    schemaVersion: 1, workId: "editor-work", revision: 1, updatedAt: "2026-01-01T00:00:00Z",
    meta: { title: "画布测试", author: "测试作者", style: "柔光水彩", ratio: "4:3", language: "zh-CN" },
    pages: [{ id: "page-one", index: 0, kind: "cover", ratio: "4:3", background: "", backgroundColor: "#ffffff", narration: "测试旁白", objects: [{ id: "object-one", type: "image", x: 10, y: 20, width: 200, height: 100, rotation: 0, zIndex: 0, visible: true, locked: false, name: "测试图片", props: { src: "original-image" } }] }],
  },
});
const editorRoute = () => ({ params: { id: "editor-work" } });
const editorAPI = (overrides = {}) => ({ get: async (url) => url.includes("catalog") ? [] : editorFixture(), post: async () => estimate, put: async () => ({ revision: 2, updatedAt: "2026-01-02T00:00:00Z" }), ...overrides });
require('./editor-restore-tests.cjs')({ test, assert, mountPage, settle, deferred, TestApiError, editorFixture, editorRoute, editorAPI, vue });
require('./publication-tests.cjs')({ test, assert, mountPage, settle, TestApiError, editorFixture, editorRoute, editorAPI, list });

test("编辑器：保存串行推进版本，请求期间继续编辑必须补存后才成功", async (t) => {
  const first = deferred(); const second = deferred(); const writes = [];
  const page = mountPage("EditorView.vue", editorAPI({ put: (_url, body) => { writes.push(body); return writes.length === 1 ? first.promise : second.promise; } }), { route: editorRoute() });
  t.after(page.unmount); await settle();
  page.state.doc.value.meta.title = "第一次修改";
  const save = page.state.saveDocument();
  page.state.doc.value.meta.title = "请求中追加修改";
  const leave = page.guards.leave();
  assert.equal(writes.length, 1);
  first.resolve({ revision: 2, updatedAt: "2026-01-02T00:00:00Z" }); await settle();
  assert.equal(writes.length, 2);
  assert.equal(writes[1].revision, 2);
  assert.equal(writes[1].meta.title, "请求中追加修改");
  assert.equal(page.state.saveStatus.value, "saving");
  second.resolve({ revision: 3, updatedAt: "2026-01-03T00:00:00Z" });
  assert.equal(await save, true); assert.equal(await leave, true);
  assert.equal(page.state.doc.value.revision, 3);
});

test("编辑器：保存失败或冲突时不允许发布、导出或离开", async (t) => {
  let conflict = false; let posts = 0;
  const page = mountPage("EditorView.vue", editorAPI({
    put: async () => { throw conflict ? new TestApiError("版本冲突", 409) : new Error("保存服务离线"); },
    post: async () => { posts++; return {}; },
  }), { route: editorRoute() });
  t.after(page.unmount); await settle();
  page.state.doc.value.meta.title = "必须保留";
  await page.state.publish();
  assert.equal(posts, 0); assert.equal(page.state.publishing.value, false);
  page.state.exportEstimate.value = estimate;
  await page.state.startExport();
  assert.equal(posts, 0); assert.equal(page.state.exportGenerating.value, false);
  assert.equal(await page.guards.leave(), false);
  conflict = true;
  assert.equal(await page.state.saveDocument(), false);
  assert.equal(page.state.saveStatus.value, "conflict");
  assert.equal(page.state.conflictOpen.value, true);
  assert.equal(page.state.doc.value.meta.title, "必须保留");
});

test("编辑器：音色失败不阻断文档，画布适配可用宽高，缩放统一限幅", async (t) => {
  const page = mountPage("EditorView.vue", editorAPI({ get: async (url) => { if (url.includes("catalog")) throw new Error("目录离线"); return editorFixture(); } }), { route: editorRoute() });
  t.after(page.unmount); await settle();
  assert.equal(page.state.loadError.value, ""); assert.ok(page.state.catalogError.value);
  page.state.doc.value.pages[0].ratio = "9:16";
  page.state.viewportWidth.value = 500; page.state.viewportHeight.value = 500;
  assert.ok(page.state.canvasHeight.value <= 404);
  assert.ok(page.state.canvasWidth.value <= 420);
  page.state.setZoom(999); assert.equal(page.state.zoomPercent.value, 250);
  page.state.setZoom(-30); assert.equal(page.state.zoomPercent.value, 25);
});

test("编辑器：替换图片保留 ID/位置/尺寸，失败时保留原图", async (t) => {
  let fail = true;
  const page = mountPage("EditorView.vue", editorAPI({ upload: async () => { if (fail) throw new Error("上传失败"); return { url: "new-image", name: "替换图" }; } }), { route: editorRoute() });
  t.after(page.unmount); await settle();
  page.state.selectedObjectID.value = "object-one";
  await page.state.uploadImage({ type: "image/png", size: 20 }, "replace");
  assert.equal(page.state.selectedObject.value.props.src, "original-image");
  fail = false;
  await page.state.uploadImage({ type: "image/png", size: 20 }, "replace");
  const object = page.state.selectedObject.value;
  assert.equal(object.props.src, "new-image");
  assert.deepEqual([object.id, object.x, object.y, object.width, object.height], ["object-one", 10, 20, 200, 100]);
  assert.equal(page.state.pages.value[0].objects.length, 1);
});

test("编辑器：锁定对象与弹窗不会响应画布删除/移动快捷键", async (t) => {
  const page = mountPage("EditorView.vue", editorAPI(), { route: editorRoute() });
  t.after(page.unmount); await settle();
  page.state.selectedObjectID.value = "object-one";
  page.state.selectedObject.value.locked = true;
  page.state.deleteSelectedObject();
  assert.equal(page.state.pages.value[0].objects.length, 1);
  const event = (key) => ({ key, target: { tagName: "BUTTON" }, preventDefault() {} });
  page.state.onKeydown(event("ArrowRight"));
  assert.equal(page.state.selectedObject.value.x, 10);
  page.state.selectedObject.value.locked = false; page.state.exportOpen.value = true;
  page.state.onKeydown(event("Delete"));
  assert.equal(page.state.pages.value[0].objects.length, 1);
});

test("编辑器：同一版本的本地未保存内容仍可恢复，达到页数上限不能复制", async (t) => {
  const draft = editorFixture().document; draft.meta.title = "本地未保存编辑";
  const storage = { getItem: () => JSON.stringify({ document: draft, pageID: "page-one" }), setItem() {}, removeItem() {} };
  const page = mountPage("EditorView.vue", editorAPI(), { route: editorRoute(), storage });
  t.after(page.unmount); await settle();
  page.state.restoreOfflineDraft(); await settle();
  assert.equal(page.state.doc.value.meta.title, "本地未保存编辑");
  assert.equal(page.state.saveStatus.value, "dirty");
  while (page.state.pages.value.length < 12) page.state.duplicatePage();
  page.state.duplicatePage(); assert.equal(page.state.pages.value.length, 12);
});

test("编辑器：旁白完成后同步服务端文档版本，下一次保存使用新版本", async (t) => {
  let submittedRevision;
  const audioDoc = editorFixture().document;
  audioDoc.revision = 5;
  audioDoc.pages[0].audioStatus = "ready";
  audioDoc.pages[0].audioUrl = "audio-result";
  const page = mountPage("EditorView.vue", editorAPI({
    get: async (url) => url.includes("catalog") ? [] : url.endsWith("/editor") ? audioDoc : editorFixture(),
    post: async (url) => url.endsWith("estimate") ? estimate : { id: "tts-test" },
    put: async (_url, body) => { submittedRevision = body.revision; return { revision: 6, updatedAt: "2026-01-06T00:00:00Z" }; },
  }), { route: editorRoute(), watchJob: () => ({ promise: Promise.resolve({ output: { audioUrl: "audio-result" } }), cancel() {} }) });
  t.after(page.unmount); await settle();
  await page.state.generateNarration(); await settle();
  assert.equal(page.state.doc.value.revision, 5);
  assert.equal(page.state.pages.value[0].audioUrl, "audio-result");
  page.state.doc.value.meta.title = "配音后的编辑";
  await page.state.saveDocument();
  assert.equal(submittedRevision, 5);
});

test("编辑器：导出任务缺少文件时先查询原任务，不自动重复创建", async (t) => {
  const page = mountPage("EditorView.vue", editorAPI({ post: async () => ({ id: "export-test" }) }), {
    route: editorRoute(), watchJob: () => ({ promise: Promise.resolve({ id:'export-test',status:'succeeded',output: {} }), cancel() {} }),
  });
  t.after(page.unmount); await settle();
  page.state.exportEstimate.value = estimate;
  await page.state.startExport();
  assert.ok(page.state.exportError.value.includes("未返回可下载文件"));
  assert.equal(page.state.exportArtifact.value, null);
  assert.equal(page.state.exportGenerating.value, false);
  assert.equal(page.state.exportNeedsCheck.value, true);
});

test("编辑器：静态导出不请求音轨，成功结果保留原版本与请求键", async (t) => {
  let sent;
  const page=mountPage('EditorView.vue',editorAPI({post:async(url,body)=>{sent=body;return{id:'export-fixture',status:'queued'};}}),{route:editorRoute(),watchJob:()=>({promise:Promise.resolve({id:'export-fixture',status:'succeeded',output:{artifact:{id:'artifact-fixture',url:'https://studio.example.invalid/file',name:'file.pdf',size:100},sourceRevision:4}}),cancel(){}})});
  t.after(page.unmount);await settle();page.state.exportEstimate.value=estimate;await page.state.startExport();
  assert.equal(sent.includeAudio,false);assert.ok(sent.requestKey);assert.equal(page.state.exportJob.value.output.sourceRevision,4);assert.equal(page.state.exportNeedsCheck.value,false);
});

test("编辑器：未确认导出刷新只恢复请求键，查不到原任务仍阻止重发", async (t) => {
  const stored=new Map();const storage={getItem:key=>stored.get(key)||null,setItem:(key,value)=>stored.set(key,value),removeItem:key=>stored.delete(key)};
  let writes=0;
  const first=mountPage('EditorView.vue',editorAPI({post:async()=>{writes++;throw new TestApiError('结果未确认',503,1504);}}),{route:editorRoute(),sessionStorage:storage});
  await settle();first.state.exportEstimate.value=estimate;await first.state.startExport();assert.equal(first.state.exportNeedsCheck.value,true);await first.state.startExport();assert.equal(writes,1);
  const record=JSON.parse([...stored.values()][0]);assert.deepEqual(Object.keys(record),['requestKey']);first.unmount();
  const second=mountPage('EditorView.vue',editorAPI({get:async(url)=>url==='/api/v1/jobs'?{items:[]}:url.includes('catalog')?{voices:[],music:[]}:editorFixture(),post:async()=>{writes++;return{};}}),{route:editorRoute(),sessionStorage:storage});
  t.after(second.unmount);await settle();assert.equal(second.state.exportNeedsCheck.value,true);assert.equal(second.state.exportRequestKey.value,record.requestKey);await second.state.inspectExport();assert.equal(second.state.exportNeedsCheck.value,true);assert.ok(second.state.exportError.value.includes('尚未找到原任务'));assert.equal(writes,1);
});

test("编辑器：持久化未确认时停止自动保存重试并保留本地编辑", async (t) => {
  const timers = new Map(); let sequence = 0; let writes = 0;
  const page = mountPage("EditorView.vue", editorAPI({ put: async () => { writes++; throw new TestApiError("结果未确认", 503, 1504); } }), {
    route: editorRoute(), window: { setTimeout: (callback, delay) => { const id = ++sequence; timers.set(id, { callback, delay }); return id; }, clearTimeout: (id) => timers.delete(id) },
  });
  t.after(page.unmount); await settle();
  page.state.doc.value.meta.title = "等待核对的内容";
  await page.state.saveDocument();
  assert.equal(writes, 1);
  assert.equal(page.state.saveUnconfirmed.value, true);
  assert.equal(page.state.saveStatus.value, "conflict");
  assert.equal(timers.size, 0);
  await page.state.saveDocument();
  assert.equal(writes, 1);
  assert.equal(page.state.doc.value.meta.title, "等待核对的内容");
});

test("向导：提交未确认后查询服务端不会覆盖本地，核对后可手动重试", async (t) => {
  let writes = 0, originalInput;
  const timers = new Map(); let sequence = 0;
  const page = mountPage("BookCreateView.vue", {
    get: async url => url.includes('/content-commands/') ? {requestKey:originalInput.requestKey,operation:'patch_book',workId:'work-test',book:{...bookFixture().book,...originalInput,updatedAt:"2026-01-01T00:01:00Z"},changed:true,updatedAt:"2026-01-01T00:01:00Z"} : bookFixture(), post: async () => estimate,
    patch: async (_url, body) => { originalInput=body; writes++; if (writes === 1) throw new TestApiError("提交未确认", 503, 1504); return {updatedAt:"2026-01-01T00:02:00Z"}; },
  }, { route: bookRoute(), window: {
    setTimeout: (callback) => { const id = ++sequence; timers.set(id, callback); return id; }, clearTimeout: (id) => timers.delete(id),
  } });
  t.after(page.unmount); await settle();
  page.state.storyDraft.value = "本地更新";
  await page.state.saveManually();
  assert.equal(page.state.saveUnconfirmed.value, true);
  assert.equal(timers.size, 0);
  page.state.storyDraft.value = "继续编辑的内容";
  await page.state.autoSaveBook(); assert.equal(writes, 1);
  await page.state.checkUnconfirmedSave();
  assert.equal(page.state.checkedServerBook.value.story, "第一版故事");
  assert.equal(page.state.storyDraft.value, "继续编辑的内容");
  await page.state.resubmitCheckedSave();
  assert.equal(writes, 2); assert.equal(page.state.saveUnconfirmed.value, false);
});

const task = (id, status = "succeeded") => ({ id, status, capability: "image", cost: 3, createdAt: "2026-01-01T00:00:00Z", input: { prompt: "测试场景", parameters: { tool: "text-to-image", resolution: "2k" } }, progress: status === "succeeded" ? 100 : 0 });

test("任务页：服务端筛选分页，迟到的旧列表不覆盖新结果", async (t) => {
  const first = deferred(); const second = deferred(); const requests = [];
  const page = mountPage("JobsView.vue", { get: (_url, query) => { requests.push(query); return requests.length === 1 ? first.promise : second.promise; } });
  t.after(page.unmount);
  page.state.activeStatus.value = "failed";
  page.state.activeCapability.value = "export";
  await settle();
  assert.equal(requests[1].status, "failed"); assert.equal(requests[1].capability, "export"); assert.equal(requests[1].pageSize, 20);
  second.resolve(list([task("latest")], 42)); await settle();
  first.resolve(list([task("old")], 99)); await settle();
  assert.equal(page.state.jobs.value[0].id, "latest");
  assert.equal(page.state.total.value, 42);
  assert.equal(page.state.pageCount.value, 3);
});

test("任务页：后台刷新失败保留上次数据和错误，列表失败仍可按 ID 查任务", async (t) => {
  let fail = false;
  const page = mountPage("JobsView.vue", { get: async (url) => {
    if (url.endsWith("/job-direct")) return task("job-direct");
    if (fail) throw new Error("列表暂不可用");
    return list([task("saved")]);
  } });
  t.after(page.unmount); await settle();
  fail = true; await page.state.load(true);
  assert.equal(page.state.jobs.value[0].id, "saved"); assert.equal(page.state.loadError.value, "列表暂不可用");
  page.state.jobIDQuery.value = "job-direct"; await page.state.findJob();
  assert.equal(page.state.selectedJob.value.id, "job-direct");
  assert.equal(page.state.detailError.value, "");
});

test("任务页：重试需成功预估，重复点击只创建一个任务", async (t) => {
  const retry = deferred(); let posts = 0; let requestBody;
  const page = mountPage("JobsView.vue", { get: async (url) => url.endsWith("/new-job") ? task("new-job") : list([]), post: async (url, body) => {
    if (url.endsWith("estimate")) { requestBody = body; return estimate; }
    posts++; return retry.promise;
  } });
  t.after(page.unmount); await settle();
  await page.state.retryJob(task("failed-job", "failed"));
  assert.equal(posts, 0); assert.equal(requestBody.tool, "text-to-image"); assert.equal(requestBody.parameters.resolution, "2k");
  const confirmed = page.state.confirmRetry(); await page.state.confirmRetry();
  assert.equal(posts, 1);
  retry.resolve(task("new-job")); await confirmed;
  assert.equal(page.state.selectedJob.value.id, "new-job"); assert.equal(page.state.actionJobID.value, "");
});

test("任务页：取消响应未确认后禁止重复提交，显式查询成功后才解除", async (t) => {
  let writes = 0;
  const page = mountPage("JobsView.vue", { get: async () => list([task("job-check")]), post: async () => { writes++; throw new TestApiError("请查询结果", 503, 1504); } });
  t.after(page.unmount); await settle();
  await page.state.cancelJob(task("job-check", "running"));
  await page.state.cancelJob(task("job-check", "running"));
  assert.equal(writes, 1); assert.equal(page.state.uncertainJobID.value, "job-check");
  await page.state.load(true);
  assert.equal(page.state.uncertainJobID.value, "job-check");
  await page.state.load();
  assert.equal(page.state.uncertainJobID.value, "");
});

test("任务页：轮询在请求完成后排期，页面不可见时停止，卸载清理定时器", async () => {
  const timers = new Map(); let sequence = 0;
  const document = { visibilityState: "visible", addEventListener() {}, removeEventListener() {} };
  const page = mountPage("JobsView.vue", { get: async () => list([task("active", "running")]) }, { document, window: {
    setTimeout: (callback) => { const id = ++sequence; timers.set(id, callback); return id; }, clearTimeout: (id) => timers.delete(id),
  } });
  try {
    await settle(); assert.equal(timers.size, 1);
    await page.state.load(true); assert.equal(timers.size, 1);
    document.visibilityState = "hidden"; page.state.onVisibilityChange(); assert.equal(timers.size, 0);
    document.visibilityState = "visible"; page.state.onVisibilityChange(); await settle(); assert.equal(timers.size, 1);
  } finally { page.unmount(); }
  assert.equal(timers.size, 0);
});

test("任务页：视频和卡牌打开对应编辑器，过期文件不能下载", async (t) => {
  const routes = []; let workType = "video"; let downloads = 0;
  const page = mountPage("JobsView.vue", { get: async (url) => url.includes("/works/") ? { work: { id: "work-target", type: workType } } : list([]) }, {
    router: { push: async (route) => routes.push(route) }, downloadPrivateFile: async () => { downloads++; },
  });
  t.after(page.unmount); await settle();
  await page.state.openWork({ ...task("video-job"), workId: "work-target" });
  workType = "card"; await page.state.openWork({ ...task("card-job"), workId: "work-target" });
  assert.deepEqual(routes, ["/create/video/work-target", "/cards/work-target"]);
  await page.state.downloadArtifact({ ...task("export-job"), output: { artifact: { name: "expired.pdf", url: "expired-artifact", expiresAt: "2000-01-01T00:00:00Z" } } });
  assert.equal(downloads, 0);
});

const toolFixture = (key = "text-to-image") => ({ key, name: key, enabled: true, capability: key === "chat" ? "text" : "image", category: "图像", description: "测试用途", inputs: ["prompt"], points: 5, memberPoints: 3 });
const toolAPI = (overrides = {}) => ({
  get: async (url) => url.includes("/tools/") ? toolFixture(url.split("/").at(-1)) : url === "/api/v1/jobs" ? list([]) : [],
  post: async () => estimate,
  ...overrides,
});

test("工具目录：历史失败不影响工具，搜索无结果可以清除，按绑定工具显示名称", async (t) => {
  const page = mountPage("ToolsView.vue", { get: async (url) => { if (url.includes("jobs")) throw new Error("历史离线"); return [toolFixture("cutout"), { ...toolFixture("hidden"), enabled: false }]; } });
  t.after(page.unmount); await settle();
  assert.equal(page.state.tools.value.length, 1); assert.equal(page.state.loadError.value, ""); assert.equal(page.state.recentError.value, "历史离线");
  page.state.search.value = "不存在"; assert.equal(page.state.filteredTools.value.length, 0);
  page.state.clearFilters(); assert.equal(page.state.filteredTools.value.length, 1);
  assert.equal(page.state.jobTitle({ capability: "image_edit", input: { parameters: { tool: "cutout" } } }), "cutout");
});

test("工具页：价格预估失败禁止提交，成功但余额不足仍不可生成", async (t) => {
  let fail = true;
  const page = mountPage("ToolView.vue", toolAPI({ post: async () => { if (fail) throw new Error("价格离线"); return { ...estimate, canRun: false }; } }), { route: { params: { key: "text-to-image" } } });
  t.after(page.unmount); await settle();
  page.state.prompt.value = "月光"; await page.state.refreshEstimate();
  assert.equal(page.state.cost.value, undefined); assert.equal(page.state.canGenerate.value, false);
  fail = false; await page.state.refreshEstimate();
  assert.equal(page.state.canGenerate.value, false); assert.equal(page.state.estimateError.value, "");
});

test("工具页：生成失败保留旧结果，任务连接中断只能重连不能重复生成", async (t) => {
  let writes = 0;
  const page = mountPage("ToolView.vue", toolAPI({ post: async (url) => { if (url.endsWith("estimate")) return estimate; writes++; return task("new-job", "running"); } }), {
    route: { params: { key: "text-to-image" } }, watchJob: () => ({ promise: Promise.reject(new Error("进度连接中断")), cancel() {} }),
  });
  t.after(page.unmount); await settle();
  page.state.prompt.value = "新图"; await page.state.refreshEstimate();
  page.state.results.value = ["previous-image"];
  await page.state.generate();
  assert.equal(page.state.results.value[0], "previous-image"); assert.equal(page.state.observationInterrupted.value, true);
  await page.state.generate(); assert.equal(writes, 1);
});

test("工具页：切换工具后旧任务不污染输入或结果", async (t) => {
  const running = deferred();
  const route = vue.reactive({ params: { key: "text-to-image" } });
  const page = mountPage("ToolView.vue", toolAPI({ post: async (url) => url.endsWith("estimate") ? estimate : task("old-task", "running") }), {
    route, watchJob: () => ({ promise: running.promise, cancel() {} }),
  });
  t.after(page.unmount); await settle();
  page.state.prompt.value = "旧描述"; await page.state.refreshEstimate();
  const submitted = page.state.generate(); await settle();
  route.params.key = "chat"; await settle();
  running.resolve({ ...task("old-task"), output: { images: ["old-image"] } }); await submitted;
  assert.equal(page.state.tool.value.key, "chat"); assert.equal(page.state.results.value.length, 0); assert.equal(page.state.prompt.value, "");
});

test("工具页：中文输入法 Enter 不发送，聊天回复通过响应式数组更新", async (t) => {
  let submits = 0;
  const page = mountPage("ToolView.vue", toolAPI({ post: async (url) => { if (url.endsWith("estimate")) return estimate; submits++; return task("chat-job", "running"); } }), {
    route: { params: { key: "chat" } }, watchJob: () => ({ promise: Promise.resolve({ ...task("chat-job"), output: { reply: "故事回复" } }), cancel() {} }),
  });
  t.after(page.unmount); await settle();
  page.state.chatInput.value = "构思一个故事"; await page.state.refreshEstimate();
  page.state.onChatKeydown({ key: "Enter", isComposing: true, preventDefault() { throw new Error("不应拦截输入法"); } });
  assert.equal(submits, 0);
  await page.state.sendChat();
  assert.equal(page.state.chatMessages.value.at(-1).content, "故事回复"); assert.equal(page.state.chatMessages.value.at(-1).pending, undefined);
});

test("工具页：刷新按保存的任务 ID 恢复，复用音频会清除旧图片结果", async (t) => {
  let writes = 0;
  const saved = new Map([["starpage.tool-job.page-owner-test.tts", "audio-job"]]);
  const audioJob = { ...task("audio-job"), input: { parameters: { tool: "tts" }, prompt: "夜晚" }, output: { audioUrl: "audio-result", text: "夜晚" } };
  const page = mountPage("ToolView.vue", toolAPI({
    get: async (url) => url.includes("/tools/") ? { ...toolFixture("tts"), capability: "tts" } : url.endsWith("/audio-job") ? audioJob : url === "/api/v1/jobs" ? list([]) : [],
    post: async () => { writes++; return estimate; },
  }), { route: { params: { key: "tts" } }, sessionStorage: { getItem: (k) => saved.get(k), setItem: (k,v) => saved.set(k,v), removeItem: (k) => saved.delete(k) }, watchJob: () => ({ promise: Promise.resolve(audioJob), cancel() {} }) });
  t.after(page.unmount); await settle();
  assert.equal(page.state.audioUrl.value, "audio-result"); assert.equal(saved.size, 0);
  page.state.results.value = ["previous-image"];
  page.state.reuseHistory(audioJob);
  assert.equal(page.state.results.value.length, 0); assert.equal(page.state.audioUrl.value, "audio-result");
  assert.ok(writes <= 2, "恢复只应查询和估价，不应创建任务");
});

const mediaAsset = (id, kind = "image", status = "ready") => ({ id, ownerId: "owner-test", name: `${id}.${kind === "audio" ? "mp3" : "png"}`, kind, status, mimeType: `${kind}/${kind === "audio" ? "mpeg" : "png"}`, size: 1024, url: `https://assets.example.invalid/${id}`, favorited: false, createdAt: "2026-01-01T00:00:00Z" });

test("素材页：搜索与状态筛选独立，刷新失败保留数据并显示错误", async (t) => {
  let fail = false;
  const page = mountPage("AssetsView.vue", { get: async () => { if (fail) throw new Error("列表离线"); return [mediaAsset("cover"), mediaAsset("draft", "image", "pending"), mediaAsset("gone", "image", "deleted")]; } });
  t.after(page.unmount); await settle();
  assert.equal(page.state.assets.value.length, 2);
  page.state.search.value = "draft"; page.state.status.value = "pending";
  assert.equal(page.state.filtered.value[0].id, "draft");
  page.state.filter.value = "audio"; assert.equal(page.state.filtered.value.length, 0);
  page.state.clearFilters(); assert.equal(page.state.filtered.value.length, 2);
  fail = true; await page.state.load();
  assert.equal(page.state.assets.value.length, 2); assert.equal(page.state.loadError.value, "列表离线");
});

test("素材页：上传校验和重复提交拦截，迟到列表不能覆盖新素材", async (t) => {
  const initial = deferred(); const uploaded = deferred(); let uploads = 0;
  const page = mountPage("AssetsView.vue", { get: () => initial.promise, upload: () => { uploads++; return uploaded.promise; } });
  t.after(page.unmount);
  const uploadEvent = (name, size) => ({ target: { value: name, files: [{ name, size, type: "image/png" }] } });
  await page.state.onFileChange(uploadEvent("empty.png", 0));
  await page.state.onFileChange(uploadEvent("large.png", 11 * 1024 * 1024));
  assert.equal(uploads, 0);
  const first = page.state.onFileChange(uploadEvent("fresh.png", 100));
  await page.state.onFileChange(uploadEvent("again.png", 100));
  assert.equal(uploads, 1);
  uploaded.resolve(mediaAsset("fresh")); await first;
  initial.resolve([mediaAsset("old")]); await settle();
  assert.equal(page.state.assets.value[0].id, "fresh");
});

test("素材页：引用冲突不移除素材，未确认收藏需查询后再操作", async (t) => {
  let posts = 0;
  const page = mountPage("AssetsView.vue", {
    get: async () => [mediaAsset("used")], delete: async () => { throw new TestApiError("仍被作品引用", 409); },
    post: async () => { posts++; throw new TestApiError("结果未确认", 503, 1504); },
  });
  t.after(page.unmount); await settle();
  await page.state.removeAsset(page.state.assets.value[0]);
  assert.equal(page.state.assets.value.length, 1); assert.equal(page.state.actionError.value, "仍被作品引用");
  await page.state.toggleFavorite(page.state.assets.value[0]); await page.state.toggleFavorite(page.state.assets.value[0]);
  assert.equal(posts, 1); assert.equal(page.state.uncertain.value, true);
  await page.state.load(); assert.equal(page.state.uncertain.value, false);
});

test("音频页：只播放一条，筛选和卸载停止播放，拒绝无效时长", async (t) => {
  class Player { constructor() { this.paused = false; this.loaded = false; } pause() { this.paused = true; } load() { this.loaded = true; } }
  const page = mountPage("AudioView.vue", { get: async () => [mediaAsset("one", "audio"), mediaAsset("two", "audio")] }, { HTMLAudioElement: Player });
  await settle();
  const first = new Player(); const second = new Player();
  page.state.registerPlayer("one", first); page.state.registerPlayer("two", second);
  page.state.onPlay(page.state.audioAssets.value[1], { target: second });
  assert.equal(first.paused, true); assert.equal(page.state.playingID.value, "two");
  page.state.onLoadedMetadata(page.state.audioAssets.value[0], { target: { duration: Infinity } });
  assert.equal(page.state.durationCount.value, 0);
  page.state.onLoadedMetadata(page.state.audioAssets.value[1], { target: { duration: 90 } });
  assert.equal(page.state.formatDuration(90), "1:30"); assert.equal(page.state.durationCount.value, 1);
  page.state.onPlaybackError(page.state.audioAssets.value[1]); page.state.retryPlayback(page.state.audioAssets.value[1]);
  assert.equal(second.loaded, true);
  page.state.search.value = "one"; await settle(); assert.equal(second.paused, true);
  page.unmount(); assert.equal(first.paused, true);
});

test("收藏页：部分失败保留另一类，包含卡牌筛选，使用返回状态决定移除", async (t) => {
  let assetsFail = true; let active = true;
  const publication = { id: "card-test", title: "测试卡牌", authorName: "作者", summary: "说明", type: "card", favorited: true };
  const page = mountPage("FavoritesView.vue", { get: async (url) => { if (url.includes("community")) return [publication]; if (assetsFail) throw new Error("素材列表离线"); return [mediaAsset("image-test")]; }, post: async () => ({ active }) });
  t.after(page.unmount); await settle();
  assert.equal(page.state.publications.value.length, 1); assert.equal(page.state.assetError.value, "素材列表离线");
  page.state.filter.value = "card"; assert.equal(page.state.resultCount.value, 1);
  await page.state.removePublicationFavorite(publication); assert.equal(page.state.publications.value.length, 1);
  active = false; await page.state.removePublicationFavorite(publication); assert.equal(page.state.publications.value.length, 0);
  assetsFail = false; await page.state.load(); page.state.filter.value = "image";
  assert.equal(page.state.visibleAssets.value.length, 1);
});

const roleFixture = (id = "role-test") => ({ id, name: "小星", category: "原创角色", role: "邮递员", appearance: "蓝围巾", age: "8岁", gender: "不限定", style: "柔光水彩", imageUrl: "portrait-original", refImageUrl: "reference-original", prompt: "画面提示", actions: ["挥手"], expressions: ["开心"], version: 3, useCount: 0, createdAt: "2026-01-01T00:00:00Z" });

test("角色库：动作目录失败不阻断列表，名称/类别/形象筛选可清除", async (t) => {
  const page = mountPage("RolesView.vue", { get: async (url) => { if (url.includes("character-motion")) throw new Error("动作目录离线"); return [roleFixture()]; } });
  t.after(page.unmount); await settle();
  assert.equal(page.state.characters.value.length, 1); assert.equal(page.state.loadError.value, ""); assert.equal(page.state.motionError.value, "动作目录离线");
  page.state.search.value = "蓝围巾"; assert.equal(page.state.filtered.value.length, 1);
  page.state.imageFilter.value = "empty"; assert.equal(page.state.filtered.value.length, 0);
  page.state.clearFilters(); assert.equal(page.state.filtered.value.length, 1);
});

test("角色库：保存失败保持表单，重复提交只写一次，自定义选项不丢失", async (t) => {
  const request = deferred(); let writes = 0;
  const page = mountPage("RolesView.vue", { get: async (url) => url.includes("character-motion") ? { actions: [], expressions: [] } : [roleFixture()], patch: () => { writes++; return request.promise; } });
  t.after(page.unmount); await settle();
  page.state.openEdit({ ...roleFixture(), category: "自定义类别", style: "自定义风格" });
  page.state.form.name = "小星更新";
  const save = page.state.saveCharacter(); await page.state.saveCharacter();
  assert.equal(writes, 1);
  request.reject(new TestApiError("保存失败", 400)); await save;
  assert.equal(page.state.editorOpen.value, true); assert.equal(page.state.form.name, "小星更新");
  assert.equal(page.state.form.category, "自定义类别"); assert.equal(page.state.form.style, "自定义风格"); assert.equal(page.state.formError.value, "保存失败");
});

test("角色库：动作达到四项后禁选新项，取消一个后允许替换", async (t) => {
  const page = mountPage("RolesView.vue", { get: async (url) => url.includes("character-motion") ? { actions: [], expressions: [] } : [] });
  t.after(page.unmount); await settle();
  for (const name of ["站立", "挥手", "阅读", "奔跑", "跳跃"]) page.state.toggleMotion("actions", name);
  assert.equal(page.state.form.actions.length, 4); assert.equal(page.state.form.actions.includes("跳跃"), false);
  page.state.toggleMotion("actions", "阅读"); page.state.toggleMotion("actions", "跳跃");
  assert.equal(page.state.form.actions.length, 4); assert.equal(page.state.form.actions.includes("跳跃"), true);
});

test("角色库：作品选择使用服务端星页筛选，复用调用独立幂等接口", async (t) => {
  const requests = []; const writes = []; const pendingUse = deferred();
  const originalBookVersion = "2026-01-01T00:00:00.123456789Z";
  const page = mountPage("RolesView.vue", { get: async (url, query) => {
    requests.push({ url, query });
    if (url.includes("character-motion")) return { actions: [], expressions: [] };
    if (url.endsWith("/works")) return list([{ id: "book-one", type: "book", title: "星页作品", updatedAt: originalBookVersion }, { id: "video-one", type: "video" }], 25);
    return [roleFixture()];
  }, post: (url, body) => { writes.push({ url, body }); return pendingUse.promise; } });
  t.after(page.unmount); await settle();
  await page.state.openUse(roleFixture());
  assert.equal(requests.find((r) => r.url.endsWith("/works")).query.type, "book");
  assert.equal(page.state.works.value.length, 1); assert.equal(page.state.selectedWorkID.value, "");
  page.state.selectedWorkID.value = "book-one";
  const first = page.state.addToWork(); await page.state.addToWork();
  assert.equal(writes.length, 1); assert.equal(writes[0].url, "/api/v1/characters/role-test/use"); assert.equal(writes[0].body.workId, "book-one");
  assert.equal(writes[0].body.expectedUpdatedAt, originalBookVersion); assert.match(writes[0].body.requestKey, /^[a-f\d-]{36}$/);
  pendingUse.resolve({ id: "book-character", sourceLibraryId: "role-test", bookUpdatedAt: "2026-01-01T00:00:01.123456789Z" }); await first;
  assert.equal(page.state.useOpen.value, false);
});

test("角色库：迟到历史不覆盖当前角色，复制保留原图并更新列表", async (t) => {
  const old = deferred(); const fresh = deferred(); let historyCount = 0;
  const page = mountPage("RolesView.vue", { get: async (url) => {
    if (url.includes("character-motion")) return { actions: [], expressions: [] };
    if (url.endsWith("versions")) return ++historyCount === 1 ? old.promise : fresh.promise;
    return [roleFixture()];
  }, post: async () => ({ ...roleFixture("copy-test"), version: 1 }) });
  t.after(page.unmount); await settle();
  const first = page.state.openHistory(roleFixture("first"));
  const second = page.state.openHistory(roleFixture("second"));
  fresh.resolve([{ id: "fresh-version" }]); await second;
  old.resolve([{ id: "old-version" }]); await first;
  assert.equal(page.state.historyVersions.value[0].id, "fresh-version");
  await page.state.duplicateCharacter(roleFixture()); assert.equal(page.state.characters.value[0].imageUrl, "portrait-original");
});

test("角色库：生成预估失败不能提交，任务断线保留原图并提供重连", async (t) => {
  let canEstimate = false; let submissions = 0;
  const page = mountPage("RolesView.vue", { get: async (url) => url.includes("character-motion") ? { actions: [], expressions: [] } : [roleFixture()], post: async (url) => {
    if (url.endsWith("estimate")) { if (!canEstimate) throw new Error("预估离线"); return estimate; }
    submissions++; return { ...task("portrait-job", "running"), input: { parameters: { characterId: "role-test" } } };
  } }, { watchJob: () => ({ promise: Promise.reject(new Error("连接中断")), cancel() {} }) });
  t.after(page.unmount); await settle();
  await page.state.generatePortrait(roleFixture()); await page.state.confirmPortrait();
  assert.equal(submissions, 0); assert.equal(page.state.estimateError.value, "预估离线");
  canEstimate = true; await page.state.estimatePortrait(); await page.state.confirmPortrait();
  assert.equal(submissions, 1); assert.equal(page.state.reconnecting.value, true);
  assert.equal(page.state.characters.value[0].imageUrl, "portrait-original");
  await page.state.confirmDelete(roleFixture()); assert.equal(page.state.characters.value.length, 1);
});

const cardFixture = () => ({
  set: { id: "card-work", workId: "card-work", name: "测试卡组", description: "套组说明", step: 3, cardCount: 2, themeId: "theme-test" },
  theme: { id: "theme-test", name: "星空", color: "#6742f3", tags: [] },
  cards: [1,2].map((i) => ({ id: `card-${i}`, type: "role", name: `卡牌${i}`, title: "", rarity: "R", role: "探索", cost: 2, attack: 3, health: 4, element: "星", skillName: "技能", skillDescription: "描述", backstory: "背景", backColor: "#6742f3", backText: "卡背", imageUrl: "card-image" })),
});
const cardAPI = (overrides = {}) => ({ get: async (url) => url.includes("/works/") ? { work: { id: "card-work", type: "card", status: "draft" } } : url.includes("card-themes") ? [cardFixture().theme] : cardFixture(), patch: async () => cardFixture(), ...overrides });
const cardRoute = () => ({ params: { id: "card-work" } });

test("卡牌：保存套组不能覆盖未保存卡面，所有改动卡牌都提交", async (t) => {
  const writes = [];
  const originalTime = "2026-01-01T00:00:02.123456789Z";
  const current = cardFixture(); let serial = 0;
  Object.assign(current.set, { ownerId: "page-owner-test", mode: "custom", createdAt: originalTime, updatedAt: originalTime });
  Object.assign(current.theme, { version: 1, enabled: true, createdAt: originalTime, updatedAt: originalTime });
  current.cards.forEach((card, index) => Object.assign(card, { setId: current.set.id, ownerId: current.set.ownerId, index: index + 1, status: "ready", createdAt: originalTime, updatedAt: originalTime }));
  const copy = value => JSON.parse(JSON.stringify(value));
  const page = mountPage("CardWorkshopView.vue", cardAPI({
    get: async url => url.includes("/works/") ? { work: { id: current.set.workId, ownerId: current.set.ownerId, type: "card", status: "draft", title: current.set.name, updatedAt: current.set.updatedAt }, cardSet: copy(current) } : copy(current),
    patch: async (url, body) => {
      const input = copy(body); writes.push({ url, body: input });
      const { requestKey, expectedUpdatedAt, ...fields } = input;
      assert.match(requestKey, /^[A-Za-z0-9_-]{8,100}$/);
      const updatedAt = `2026-01-01T00:00:${String(3 + serial++).padStart(2, "0")}.123456789Z`;
      if (url === "/api/v1/cards/card-work") {
        assert.equal(expectedUpdatedAt, current.set.updatedAt);
        Object.assign(current.set, fields, { updatedAt });
        return copy(current);
      }
      const card = current.cards.find(card => card.id === url.split("/").at(-1));
      assert.ok(card); assert.equal(expectedUpdatedAt, card.updatedAt);
      Object.assign(card, fields, { updatedAt }); current.set.updatedAt = updatedAt;
      return copy(card);
    },
  }), { route: cardRoute() });
  t.after(page.unmount); await settle();
  page.state.project.value.set.name = "更新卡组";
  page.state.project.value.cards[0].name = "第一张新名称";
  page.state.project.value.cards[1].skillDescription = "第二张新技能";
  await page.state.saveAll();
  assert.equal(writes.length, 3);
  assert.equal(writes[0].body.expectedUpdatedAt, originalTime);
  assert.equal(writes[1].body.expectedUpdatedAt, originalTime);
  assert.equal(writes[2].body.expectedUpdatedAt, originalTime);
  assert.equal(writes.find((w) => w.url.endsWith('/cards/card-1')).body.name, "第一张新名称");
  assert.equal(writes.find((w) => w.url.endsWith('/cards/card-2')).body.skillDescription, "第二张新技能");
  assert.equal(page.state.project.value.cards[0].name, "第一张新名称"); assert.equal(page.state.dirty.value, false);
});

test("卡牌：请求中编辑补存，切换卡片等待保存，失败不离开", async (t) => {
  const pending = deferred(); const writes = [];
  const originalTime = "2026-01-01T00:00:02.123456789Z";
  const current = cardFixture(); let serial = 0;
  Object.assign(current.set, { ownerId: "page-owner-test", mode: "custom", createdAt: originalTime, updatedAt: originalTime });
  Object.assign(current.theme, { version: 1, enabled: true, createdAt: originalTime, updatedAt: originalTime });
  current.cards.forEach((card, index) => Object.assign(card, { setId: current.set.id, ownerId: current.set.ownerId, index: index + 1, status: "ready", createdAt: originalTime, updatedAt: originalTime }));
  const copy = value => JSON.parse(JSON.stringify(value));
  const page = mountPage("CardWorkshopView.vue", cardAPI({
    get: async url => url.includes("/works/") ? { work: { id: current.set.workId, ownerId: current.set.ownerId, type: "card", status: "draft", updatedAt: current.set.updatedAt }, cardSet: copy(current) } : copy(current),
    patch: async (url, body) => {
      const input = copy(body); writes.push(input);
      if (writes.length === 1) await pending.promise;
      const card = current.cards.find(card => card.id === url.split("/").at(-1));
      assert.ok(card); assert.equal(input.expectedUpdatedAt, card.updatedAt);
      assert.match(input.requestKey, /^[A-Za-z0-9_-]{8,100}$/);
      const { requestKey, expectedUpdatedAt, ...fields } = input;
      const updatedAt = `2026-01-01T00:00:${String(3 + serial++).padStart(2, "0")}.123456789Z`;
      Object.assign(card, fields, { updatedAt }); current.set.updatedAt = updatedAt;
      return copy(card);
    },
  }), { route: cardRoute() });
  t.after(page.unmount); await settle();
  page.state.project.value.cards[0].name = "首次修改";
  const save = page.state.saveAll();
  page.state.project.value.cards[0].name = "新增修改";
  pending.resolve(); await save;
  assert.equal(writes.length, 2); assert.equal(writes[1].name, "新增修改");
  assert.equal(writes[0].expectedUpdatedAt, originalTime);
  assert.equal(writes[1].expectedUpdatedAt, "2026-01-01T00:00:03.123456789Z");
  await page.state.selectCard(1); assert.equal(page.state.selectedIndex.value, 1);
});

test("卡牌：保存失败拦截切换、生成和导出，保留编辑", async (t) => {
  let posts = 0; let exports = 0;
  const page = mountPage("CardWorkshopView.vue", cardAPI({ patch: async () => { throw new TestApiError("保存不可用", 503); }, post: async () => { posts++; return {}; }, get: async (url) => { if (url.endsWith('/export')) exports++; return url.includes('/works/') ? { work: { type: 'card' } } : cardFixture(); } }), { route: cardRoute() });
  t.after(page.unmount); await settle();
  page.state.project.value.cards[0].name = "未保存名称";
  await page.state.selectCard(1); assert.equal(page.state.selectedIndex.value, 0);
  page.state.generationTarget.value = page.state.selectedCard.value; page.state.estimate.value = estimate;
  await page.state.confirmGenerate(); await page.state.exportCards();
  assert.equal(posts, 0); assert.equal(exports, 0); assert.equal(page.state.project.value.cards[0].name, "未保存名称");
  assert.equal(await page.guards.leave(), false);
});

const videoFixture = () => ({
  work: { id: "video-work", type: "video", title: "测试视频" },
  video: { workId: "video-work", step: 1, theme: "主题", genre: "成长故事", script: "视频正文", summary: "概要", moral: "", style: "柔光手绘", ratio: "16:9", voice: "star-gentle", musicId: "", musicTitle: "", subtitleStyle: "candy", subtitleFontSize: 42, subtitlePosition: "bottom", coverTitle: "测试视频", coverSubtitle: "", coverUrl: "", shots: [{ id: "shot-1", title: "镜头一", narration: "旁白", imageUrl: "image-1", duration: 1, transition: "fade", transitionDuration: .5, subtitle: "字幕", status: "ready" }] },
});
const videoRoute = () => ({ params: { id: "video-work" } });
const videoAPI = (overrides = {}) => ({ get: async (url) => url.includes('/works/') ? videoFixture() : [], patch: async () => videoFixture().video, ...overrides });

test("视频：保存响应不覆盖请求期间新增编辑，跳转等待全部提交", async (t) => {
  const pending = deferred(); const writes = []; let navigated = false;
  const current = videoFixture();
  current.work.updatedAt = "2026-01-01T00:00:00.123456789Z";
  current.video.updatedAt = "2026-01-01T00:00:01.123456789Z";
  const originalProjectVersion = current.video.updatedAt;
  const savedFields = body => Object.fromEntries(Object.entries(body).filter(([key]) => !["requestKey", "expectedUpdatedAt"].includes(key)));
  const page = mountPage("VideoCreateView.vue", videoAPI({ get: async url => url.includes("/works/") ? structuredClone(current) : [], patch: async (_url, body) => {
    writes.push(structuredClone(body));
    if (writes.length === 1) return pending.promise;
    current.video = { ...current.video, ...savedFields(body), updatedAt: "2026-01-01T00:00:04.123456789Z" };
    current.work.updatedAt = "2026-01-01T00:00:05.123456789Z";
    return structuredClone(current.video);
  } }), { route: videoRoute(), router: { push: async () => { navigated = true; } } });
  t.after(page.unmount); await settle();
  page.state.form.script = "第一轮编辑";
  const save = page.state.saveVideo(true);
  page.state.form.script = "请求期间追加内容";
  const exit = page.state.saveAndExit(); assert.equal(navigated, false);
  current.video = { ...current.video, ...savedFields(writes[0]), updatedAt: "2026-01-01T00:00:02.123456789Z" };
  current.work.updatedAt = "2026-01-01T00:00:03.123456789Z";
  pending.resolve(structuredClone(current.video)); await Promise.all([save,exit]);
  assert.equal(writes.length, 2); assert.equal(writes[1].script, "请求期间追加内容");
  assert.equal(writes[0].expectedUpdatedAt, originalProjectVersion); assert.equal(writes[1].expectedUpdatedAt, "2026-01-01T00:00:02.123456789Z");
  assert.match(writes[0].requestKey, /^[a-f\d-]{36}$/); assert.notEqual(writes[1].requestKey, writes[0].requestKey);
  assert.equal(page.state.form.script, "请求期间追加内容"); assert.equal(navigated, true); assert.equal(page.state.dirty.value, false);
});

test("视频：资料失败不阻断已保存项目，保存失败阻止切换和导出", async (t) => {
  let submitted = 0;
  const page = mountPage("VideoCreateView.vue", videoAPI({ get: async (url) => { if (url.includes('/works/')) return videoFixture(); throw new Error("资料离线"); }, patch: async () => { throw new TestApiError("保存失败", 400); }, post: async () => { submitted++; return {}; } }), { route: videoRoute(), globals: { MediaRecorder: class {} } });
  t.after(page.unmount); await settle();
  assert.ok(page.state.project.value); assert.equal(page.state.loadError.value, ''); assert.ok(page.state.catalogError.value);
  page.state.form.script = "未保存内容";
  await page.state.goStep(2); assert.equal(page.state.step.value, 1);
  await page.state.exportVideo(); assert.equal(submitted, 0); assert.equal(page.state.exporting.value, false);
  assert.equal(await page.guards.leave(), false);
});

test("视频：暂停释放等待中的播放循环，全部镜头有图才可导出", async (t) => {
  const page = mountPage("VideoCreateView.vue", videoAPI(), { route: videoRoute() });
  t.after(page.unmount); await settle();
  const playing = page.state.togglePlayback(); page.state.stopPlayback(); await playing;
  assert.equal(page.state.playing.value, false); assert.equal(page.state.allShotsReady.value, true);
  page.state.shots.value.push({ ...page.state.shots.value[0], id: 'empty-shot', imageUrl: '' });
  assert.equal(page.state.allShotsReady.value, false);
});

test("视频：录制器启动失败关闭全部媒体轨道，不误报导出完成", async (t) => {
  let stopped = 0;
  class FakeImage { set src(value) { this.onload?.(); } }
  class Recorder { static isTypeSupported() { return true; } constructor() { this.state = 'inactive'; } start() { throw new Error('编码器启动失败'); } stop() {} }
  const page = mountPage("VideoCreateView.vue", videoAPI({ post: async () => ({ width: 100, height: 100, watermark: false, shots: videoFixture().video.shots }) }), {
    route: videoRoute(), globals: { MediaRecorder: Recorder, Image: FakeImage },
    document: { addEventListener() {}, removeEventListener() {}, createElement: () => ({ getContext: () => ({}), captureStream: () => ({ getTracks: () => [{ stop: () => { stopped++; } }] }) }) },
  });
  t.after(page.unmount); await settle();
  await page.state.exportVideo();
  assert.equal(stopped, 1); assert.equal(page.state.exporting.value, false); assert.equal(page.state.exportStatus.value, "导出未完成"); assert.equal(page.state.actionError.value, "编码器启动失败");
});

test("视频与卡牌：切换项目加载失败时不将旧文档保存到新作品", async () => {
  for (const kind of ['video', 'card']) {
    const route = vue.reactive(kind === 'video' ? videoRoute() : cardRoute());
    let failed = false; let writes = 0;
    const defaults = kind === 'video' ? videoAPI() : cardAPI();
    const page = mountPage(kind === 'video' ? 'VideoCreateView.vue' : 'CardWorkshopView.vue', {
      ...defaults,
      get: async (...args) => { if (failed) throw new Error('项目无法加载'); return defaults.get(...args); },
      patch: async () => { writes++; return {}; },
    }, { route });
    try {
      await settle(); assert.ok(page.state.project.value);
      failed = true; route.params.id = 'other-work'; await settle();
      assert.equal(page.state.project.value, null); assert.equal(page.state.loadError.value, '项目无法加载');
      assert.equal(await page.guards.leave(), true); assert.equal(writes, 0);
    } finally { page.unmount(); }
  }
});

test("向导：串行保存推进真实条件版本，创建角色返回的版本衔接后续保存", async (t) => {
  const source = bookFixture(); source.book.updatedAt = "2026-01-01T00:00:00.000001Z";
  const writes = []; let creates = 0;
  const page = mountPage("BookCreateView.vue", {
    get: async () => source,
    post: async (url, input) => { if (url.endsWith("estimate")) return estimate; creates++; return { ...input, id: "created-character", bookUpdatedAt: "2026-01-01T00:00:00.000003Z" }; },
    patch: async (_url, input) => { writes.push(input); return { updatedAt: writes.length === 1 ? "2026-01-01T00:00:00.000002Z" : "2026-01-01T00:00:00.000004Z" }; },
  }, { route: bookRoute() });
  t.after(page.unmount); await settle();
  page.state.storyDraft.value = "第一轮创作";
  await page.state.saveBook(true);
  assert.equal(writes[0].expectedUpdatedAt, source.book.updatedAt);
  page.state.openAddCharacter(); page.state.characterDraft.name = "纸飞机";
  await page.state.saveCharacter();
  assert.equal(creates, 1); assert.equal(writes[1].expectedUpdatedAt, "2026-01-01T00:00:00.000003Z");
  assert.equal(Object.hasOwn(writes[1].characters[0], "bookUpdatedAt"), false);
  assert.equal(page.state.characters.value.length, 1);
});

test("向导：条件版本冲突停止重放，查询保留本页故事并使用新版本显式保存", async (t) => {
  const source = bookFixture(); source.book.updatedAt = "2026-01-01T00:00:00Z";
  const latest = bookFixture(); latest.book.updatedAt = "2026-01-01T00:01:00Z"; latest.book.story = "服务器的新故事";
  const writes = []; let queried = false;
  const page = mountPage("BookCreateView.vue", {
    get: async () => queried ? latest : source,
    patch: async (_url, input) => { writes.push(input); if (writes.length === 1) throw new TestApiError("设定版本冲突", 409); return { updatedAt: "2026-01-01T00:02:00Z" }; },
  }, { route: bookRoute() });
  t.after(page.unmount); await settle();
  page.state.storyDraft.value = "本页未保存的故事";
  await assert.rejects(page.state.saveBook(true));
  await assert.rejects(page.state.saveBook(true)); assert.equal(writes.length, 1);
  queried = true; await page.state.checkUnconfirmedSave();
  assert.equal(page.state.storyDraft.value, "本页未保存的故事");
  await page.state.resubmitCheckedSave();
  assert.equal(writes.length, 2); assert.equal(writes[1].expectedUpdatedAt, latest.book.updatedAt);
  assert.equal(writes[1].story, "本页未保存的故事");
});

test("系列：完整详情保留当前作品页之外的排序，资料与顺序只提交一次", async (t) => {
  const source = { id: "series-one", title: "原系列", description: "原简介", tags: [], updatedAt: "2026-01-01T00:00:00Z" };
  const allWorks = [{ id: "work-three", title: "第三部" }, { id: "work-one", title: "第一部" }, { id: "work-two", title: "第二部" }];
  const pending = deferred(); const writes = []; let reorders = 0;
  const page = mountPage("WorksView.vue", {
    get: async url => url === "/api/v1/works" ? { ...list([{ id: "work-one" }]), series: [source] } : { series: source, works: allWorks },
    patch: (_url, input) => { writes.push(input); return pending.promise; },
    post: async () => { reorders++; },
  });
  t.after(page.unmount); await settle();
  await page.state.openSeriesEdit(source);
  assert.deepEqual(Array.from(page.state.seriesOrder.value), ["work-three", "work-one", "work-two"]);
  assert.equal(page.state.seriesWorkTitle("work-two"), "第二部");
  page.state.seriesTitle.value = "更新后的系列";
  const save = page.state.saveSeriesEdit(); await page.state.saveSeriesEdit(); page.state.closeSeriesEdit();
  assert.equal(writes.length, 1); assert.equal(page.state.seriesEditOpen.value, true);
  assert.deepEqual(Array.from(writes[0].workOrder), ["work-three", "work-one", "work-two"]);
  assert.equal(writes[0].expectedUpdatedAt, source.updatedAt);
  pending.resolve({ ...source, title: "更新后的系列" }); await save;
  assert.equal(reorders, 0); assert.equal(page.state.seriesEditOpen.value, false);
});

test("系列：冲突后查询不覆盖输入，查询失败继续锁定，显式保存使用新版本", async (t) => {
  const source = { id: "series-one", title: "原系列", description: "原简介", tags: [], updatedAt: "2026-01-01T00:00:00Z" };
  const latest = { ...source, title: "别的窗口已保存", updatedAt: "2026-01-01T00:01:00Z" };
  let reads = 0, writes = 0, offline = false; const bodies = [];
  const page = mountPage("WorksView.vue", {
    get: async url => { if (url === "/api/v1/works") return { ...list(), series: [source] }; reads++; if (offline) throw new Error("系列查询失败"); return { series: reads > 1 ? latest : source, works: [] }; },
    patch: async (_url, input) => { writes++; bodies.push(input); if (writes === 1) throw new TestApiError("系列版本冲突", 409); return latest; },
  });
  t.after(page.unmount); await settle(); await page.state.openSeriesEdit(source);
  page.state.seriesTitle.value = "本页保留的名称";
  await page.state.saveSeriesEdit(); await page.state.saveSeriesEdit(); assert.equal(writes, 1);
  offline = true; await page.state.loadSeriesDetails(true);
  assert.equal(page.state.seriesNeedsCheck.value, true); await page.state.saveSeriesEdit(); assert.equal(writes, 1);
  offline = false; await page.state.loadSeriesDetails(true);
  assert.equal(page.state.seriesTitle.value, "本页保留的名称"); assert.equal(page.state.seriesChecked.value, true);
  await page.state.saveSeriesEdit(); assert.equal(writes, 2); assert.equal(bodies[1].expectedUpdatedAt, latest.updatedAt);
});

test("系列：切换详情隔离迟到请求，失败详情不会提交空顺序", async (t) => {
  const first = deferred(); let writes = 0;
  const one = { id: "series-one", title: "系列一", description: "", tags: [], updatedAt: "2026-01-01T00:00:00Z" };
  const two = { ...one, id: "series-two", title: "系列二" };
  const page = mountPage("WorksView.vue", {
    get: async url => { if (url === "/api/v1/works") return list(); if (url.endsWith("series-one")) return first.promise; throw new Error("第二个系列加载失败"); },
    patch: async () => { writes++; },
  });
  t.after(page.unmount); await settle();
  const loading = page.state.openSeriesEdit(one); await page.state.openSeriesEdit(two);
  first.resolve({ series: one, works: [{ id: "old-work" }] }); await loading;
  assert.equal(page.state.editingSeries.value.id, "series-two");
  assert.equal(page.state.seriesOrderError.value, "第二个系列加载失败");
  assert.equal(page.state.seriesOrder.value.length, 0);
  await page.state.saveSeriesEdit(); assert.equal(writes, 0);
});

test("工具：生成未确认保存原请求标识，查询不到不能重发，找到原任务继续观察", async (t) => {
  const storage = new Map(); let writes = 0, requestKey = "", visible = false;
  const original = { ...task("original-task"), output: { images: ["image-original"] } };
  const observed = [];
  const api = toolAPI({
    get: async (url, query) => {
      if (url.includes("/tools/")) return toolFixture();
      if (url === "/api/v1/jobs") {
        if (query?.requestKey) assert.equal(query.requestKey, requestKey);
        return list(visible ? [{ ...original, requestKey }] : []);
      }
      return original;
    },
    post: async (url, body) => { if (url.endsWith("estimate")) return estimate; writes++; requestKey = body.requestKey; throw new TestApiError("请核对原任务", 503, 1504); },
  });
  const page = mountPage("ToolView.vue", api, {
    route: { params: { key: "text-to-image" } }, session: { user: { id: "creator-test" } },
    sessionStorage: { getItem: key => storage.get(key) || null, setItem: (key, value) => storage.set(key, value), removeItem: key => storage.delete(key) },
    watchJob: id => { observed.push(id); return { promise: Promise.resolve(original), cancel() {} }; },
  });
  t.after(page.unmount); await settle();
  page.state.prompt.value = "月光"; await page.state.refreshEstimate();
  await page.state.generate(); await page.state.generate();
  assert.equal(writes, 1); assert.ok(requestKey); assert.equal(storage.get("starpage.tool-request.creator-test.text-to-image"), requestKey);
  await page.state.loadHistory(); page.state.allowAfterReview();
  assert.equal(page.state.submissionUnconfirmed.value, true);
  visible = true; await page.state.loadHistory(); await settle();
  assert.equal(writes, 1); assert.deepEqual(observed, ["original-task"]);
  assert.equal(page.state.submissionUnconfirmed.value, false); assert.equal(storage.has("starpage.tool-request.creator-test.text-to-image"), false);
});

test("工具：账号变化取消旧输入，迟到生成只保留原作者任务标识", async (t) => {
  const storage = new Map(), response = deferred();
  const user = vue.reactive({ id: "old-creator" });
  const observed = [];
  const page = mountPage("ToolView.vue", toolAPI({
    post: async (url) => url.endsWith("estimate") ? estimate : response.promise,
  }), {
    route: { params: { key: "text-to-image" } }, session: { user },
    sessionStorage: { getItem: key => storage.get(key) || null, setItem: (key, value) => storage.set(key, value), removeItem: key => storage.delete(key) },
    watchJob: id => { observed.push(id); return { promise: Promise.resolve(task(id)), cancel() {} }; },
  });
  t.after(page.unmount); await settle();
  page.state.prompt.value = "原作者的输入";
  await page.state.refreshEstimate();
  const running = page.state.generate(); await settle();
  user.id = "new-creator"; await settle();
  assert.equal(page.state.prompt.value, "");
  response.resolve({ ...task("old-result"), ownerId: "old-creator" });
  await running; await settle();
  assert.deepEqual(observed, []);
  assert.equal(page.state.activeJob.value, null);
  assert.equal(storage.get("starpage.tool-job.old-creator.text-to-image"), "old-result");
  assert.equal(storage.has("starpage.tool-job.new-creator.text-to-image"), false);
  assert.equal(storage.has("starpage.tool-request.new-creator.text-to-image"), false);
});

test("工具：生成响应缺少任务标识仍保留原请求，不能返回编辑重发", async (t) => {
  const storage = new Map(); let writes = 0;
  const page = mountPage("ToolView.vue", toolAPI({ post: async (url) => {
    if (url.endsWith("estimate")) return estimate;
    writes++; return {};
  } }), {
    route: { params: { key: "text-to-image" } }, session: { user: { id: "creator-test" } },
    sessionStorage: { getItem: key => storage.get(key) || null, setItem: (key, value) => storage.set(key, value), removeItem: key => storage.delete(key) },
  });
  t.after(page.unmount); await settle();
  page.state.prompt.value = "原请求的输入"; await page.state.refreshEstimate();
  await page.state.generate(); page.state.allowAfterReview(); await page.state.generate();
  assert.equal(writes, 1);
  assert.equal(page.state.submissionUnconfirmed.value, true);
  assert.ok(storage.get("starpage.tool-request.creator-test.text-to-image"));
});
