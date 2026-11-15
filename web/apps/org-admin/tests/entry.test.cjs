const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');
const { randomUUID } = require('node:crypto');
const vue = require('vue');
const pinia = require('pinia');
const { parse, compileScript } = require('vue/compiler-sfc');
const ts = require('typescript');

class ApiError extends Error {
  constructor(message, status, code) { super(message); this.status = status; this.code = code; }
  get commitUnconfirmed() { return this.code === 1504; }
}
const settle = async () => { await vue.nextTick(); await new Promise(setImmediate); await vue.nextTick(); };
const deferred = () => {
  let resolve, reject;
  const promise = new Promise((done, fail) => { resolve = done; reject = fail; });
  return { promise, resolve, reject };
};
const renderer = vue.createRenderer({
  createElement: () => ({}), createText: () => ({}), createComment: () => ({}),
  insert() {}, remove() {}, setText() {}, setElementText() {}, patchProp() {},
  parentNode: () => null, nextSibling: () => null,
});
function evaluate(source, modules, globals = {}) {
  const exports = {};
  vm.runInNewContext(ts.transpileModule(source, {
    compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022 },
  }).outputText, { exports, require: name => {
    if (Object.hasOwn(modules, name)) return modules[name];
    if (name.endsWith('.vue') || name.endsWith('.css')) return {};
    throw new Error('未知测试依赖 ' + name);
  }, console, ...globals });
  return exports;
}
const navigation = evaluate(fs.readFileSync(path.join(__dirname, '../src/lib/navigation.ts'), 'utf8'), {});
function mount(filename, api = {}, options = {}) {
  const filenamePath = path.join(__dirname, '../src', filename);
  const { descriptor } = parse(fs.readFileSync(filenamePath, 'utf8'), { filename: filenamePath });
  const source = compileScript(descriptor, { id: filename }).content;
  const session = options.session || vue.reactive({
    admin: { id: 'principal-test', role: 'org_admin' }, organization: { id: 'org-test' },
    generation: 0, can: () => true,
  });
  const route = options.route || vue.reactive({ query: {}, meta: {}, path: '/dashboard', fullPath: '/dashboard' });
  const modules = {
    vue, pinia,
    'vue-router': { useRoute: () => route, useRouter: () => options.router || { push: async () => {}, replace: async () => {} } },
    '@starpage/api-client': { ApiError, formatApiError: failure => failure.message },
    '../lib/api': { api, API_BASE_URL: 'https://api.example.invalid', SITE_BASE_URL: 'https://site.example.invalid' },
    '../lib/navigation': navigation, '../stores/session': { useOrgSession: () => session },
  };
  const exports = evaluate(source, modules, {
    URL, window: { location: { origin: 'https://org.example.invalid' }, setTimeout: () => 1, ...options.window },
    document: { body: { style: { overflow: '' } }, activeElement: null, getElementById: () => null, ...options.document },
  });
  let state;
  const app = renderer.createApp({ ...exports.default, setup(props, context) {
    state = exports.default.setup(props, context);
    return () => null;
  } }, options.props);
  app.mount({});
  return { state, session, route, setProps: props => Object.assign(app._instance.props, props), unmount: () => app.unmount() };
}
const profile = (extra = {}) => ({
  admin: { id: 'principal-test', organizationId: 'org-test', displayName: '测试机构管理员', role: 'org_admin', status: 'active' },
  organization: { id: 'org-test', name: '测试学校', status: 'active' },
  permissions: ['dashboard.read'], ...extra,
});
function sessionFixture(api) {
  pinia.setActivePinia(pinia.createPinia());
  const storage = new Map([['token', randomUUID()], ['refresh', randomUUID()]]);
  const module = evaluate(fs.readFileSync(path.join(__dirname, '../src/stores/session.ts'), 'utf8'), {
    pinia, '@starpage/api-client': { ApiError, formatApiError: failure => failure.message },
    '../lib/api': { api, TOKEN_KEY: 'token', REFRESH_KEY: 'refresh' },
  }, { localStorage: { getItem: key => storage.get(key) || null, setItem: (key, value) => storage.set(key, value), removeItem: key => storage.delete(key) } });
  return { session: module.useOrgSession(), storage };
}
const dashboard = (extra = {}) => ({
  organization: { id: 'org-test' }, scope: 'organization', generatedAt: '2026-01-07T00:00:00Z',
  teacherCount: 2, studentCount: 30, classCount: 2, courseCount: 4, workCount: 12,
  published: 3, activeToday: 2, activeWeek: 10, activeMonth: 15, completionRate: 50,
  learningStudents: 20, pointsQuota: 1000, pointsUsed: 200, recentWorks: [], classActivity: [], ...extra,
});

test('机构导航：按当前权限落点，保留内部筛选，拒绝外部跳转和登录循环', () => {
  assert.equal(navigation.orgLanding(() => false), '/access');
  assert.equal(navigation.orgRedirect('//outside.invalid', permission => permission === 'classes.read'), '/courses');
  assert.equal(navigation.orgRedirect('/login', () => false), '/access');
  assert.equal(navigation.orgRedirect('/courses?tab=assignments', permission => permission === 'classes.read'), '/courses?tab=assignments');
  assert.equal(navigation.orgAllowed('/settings', permission => permission === 'audit.read'), true);
});
test('机构会话：并发恢复共用请求，临时失败保留凭据且关闭权限', async () => {
  const pending = deferred(); let calls = 0;
  const { session, storage } = sessionFixture({ get: () => { calls++; return pending.promise; } });
  const one = session.hydrate(), two = session.hydrate();
  assert.equal(calls, 1);
  pending.reject(new Error('资料暂时不可读'));
  await Promise.all([one, two]);
  assert.equal(storage.has('token'), true); assert.equal(storage.has('refresh'), true);
  assert.equal(session.signedIn, false); assert.equal(session.permissions.length, 0);
  assert.equal(session.loadError, '资料暂时不可读');
});
test('机构会话：失效令牌或跨机构资料清理凭据，不恢复权限', async () => {
  for (const get of [async () => { throw new ApiError('登录失效', 401, 1401); }, async () => profile({ organization: { id: 'other-org', status: 'active' } })]) {
    const { session, storage } = sessionFixture({ get });
    assert.equal(await session.hydrate(), false);
    assert.equal(session.signedIn, false); assert.equal(storage.size, 0);
  }
});
test('机构会话：新资料更新后迟到的相同账号响应不覆盖新名字', async () => {
  const pending = deferred(); const { session } = sessionFixture({ get: () => pending.promise });
  const load = session.hydrate();
  session.applyProfile(profile({ admin: { ...profile().admin, displayName: '更新后的名字' } }));
  pending.resolve(profile()); await load;
  assert.equal(session.displayName, '更新后的名字'); assert.equal(session.loading, false);
});
test('机构退出：立即关闭权限，迟到退出不清除后来登录的其他机构', async () => {
  const pending = deferred(); const { session, storage } = sessionFixture({ post: () => pending.promise });
  session.applyProfile(profile());
  const logout = session.logout();
  assert.equal(session.can('dashboard.read'), false); assert.equal(session.signedIn, false);
  const second = profile({ admin: { ...profile().admin, id: 'second', organizationId: 'second-org' }, organization: { id: 'second-org', status: 'active' } });
  const token = randomUUID();
  session.applySession({ accessToken: token, refreshToken: randomUUID(), ...second });
  session.applyProfile(second);
  pending.resolve({}); assert.equal(await logout, false);
  assert.equal(session.signedIn, true); assert.equal(session.organization.id, 'second-org');
  assert.equal(storage.get('token'), token);
});
test('机构会话：退出后迟到的资料不能重新开放权限', async () => {
  const pending = deferred(); const { session } = sessionFixture({ get: () => pending.promise, post: async () => ({}) });
  const load = session.hydrate(); await session.logout(); pending.resolve(profile()); await load;
  assert.equal(session.admin, null); assert.equal(session.signedIn, false);
});
test('机构登录：空凭据、学校编码校验、单次提交与内部权限落点', async t => {
  const pending = deferred(); let calls = 0, destination, snapshot;
  const page = mount('views/LoginView.vue', {}, { route: { query: { redirect: '//outside.invalid' } }, session: {
    can: permission => permission === 'classes.read', login: (...args) => { calls++; snapshot = args; return pending.promise; },
  }, router: { replace: async value => { destination = value; } } });
  t.after(page.unmount);
  assert.equal(page.state.username.value, ''); assert.equal(page.state.password.value, ''); assert.equal(page.state.organizationCode.value, '');
  await page.state.submit(); assert.equal(calls, 0);
  page.state.organizationCode.value = 'TEST_SCHOOL'; page.state.username.value = 'teacher-test'; page.state.password.value = randomUUID();
  const secret = page.state.password.value;
  const one = page.state.submit(); await page.state.submit(); assert.equal(calls, 1);
  page.state.username.value = 'late-edit';
  pending.resolve(true); await one;
  assert.equal(snapshot[1], 'teacher-test'); assert.equal(snapshot[2], secret);
  assert.equal(page.state.password.value, ''); assert.equal(destination, '/courses');
});
test('机构登录：资料暂时失败转向恢复页，离开页面清除密码与迟到跳转', async () => {
  let destination;
  const page = mount('views/LoginView.vue', {}, { session: { can: () => false, loadError: '资料故障', login: async () => false }, router: { replace: async value => { destination = value; } } });
  page.state.organizationCode.value = 'TEST'; page.state.username.value = 'account-test'; page.state.password.value = randomUUID();
  await page.state.submit(); assert.equal(destination.path, '/session'); page.unmount(); assert.equal(page.state.password.value, '');
  const pending = deferred(); destination = undefined;
  const abandoned = mount('views/LoginView.vue', {}, { session: { can: () => true, login: () => pending.promise }, router: { replace: async value => { destination = value; } } });
  abandoned.state.organizationCode.value = 'TEST'; abandoned.state.username.value = 'account-test'; abandoned.state.password.value = randomUUID();
  const login = abandoned.state.submit(); abandoned.unmount(); pending.resolve(true); await login;
  assert.equal(destination, undefined); assert.equal(abandoned.state.password.value, '');
});
test('机构概览：失败保留先前资料，旧请求不能覆盖刷新结果', async t => {
  const old = deferred(); let calls = 0, failed = false;
  const page = mount('views/DashboardView.vue', { get: async () => { if (++calls === 1) return old.promise; if (failed) throw new Error('概览读取失败'); return dashboard({ studentCount: 99 }); } });
  t.after(page.unmount);
  await page.state.load(); old.resolve(dashboard()); await settle();
  assert.equal(page.state.data.value.studentCount, 99);
  failed = true; await page.state.load(); assert.equal(page.state.error.value, '概览读取失败'); assert.equal(page.state.data.value.studentCount, 99);
});
test('机构概览：跨机构或教师范围错误不回填，权限回收清除旧统计', async t => {
  const session = vue.reactive({ admin: { id: 'teacher-test', role: 'teacher' }, organization: { id: 'org-test' }, generation: 0, allowed: true, can() { return this.allowed; } });
  let value = dashboard({ organization: { id: 'other-org' }, scope: 'classes' });
  const page = mount('views/DashboardView.vue', { get: async () => value }, { session }); t.after(page.unmount); await settle();
  assert.equal(page.state.data.value, null); assert.match(page.state.error.value, /范围/);
  value = dashboard(); await page.state.load(); assert.equal(page.state.data.value, null);
  value = dashboard({ scope: 'classes' }); await page.state.load(); assert.ok(page.state.data.value);
  session.allowed = false; await settle(); assert.equal(page.state.data.value, null);
});
test('机构概览：零配额如实展示，筛选重置分页，无导出权限不下载', async t => {
  let downloads = 0;
  const classes = Array.from({ length: 23 }, (_, index) => ({ classId: 'class-' + index, name: '班级 ' + index }));
  const page = mount('views/DashboardView.vue', { get: async () => dashboard({ pointsQuota: 0, pointsUsed: 10, classActivity: classes }), assetBlob: async () => { downloads++; } }, { session: {
    admin: { id: 'principal-test', role: 'org_admin' }, organization: { id: 'org-test' }, generation: 0, can: permission => permission === 'dashboard.read',
  } }); t.after(page.unmount); await settle();
  assert.equal(page.state.remaining.value, 0); assert.equal(page.state.quotaPercent.value, null);
  assert.equal(page.state.classPages.value, 3); page.state.classPage.value = 3; page.state.classQuery.value = '班级 22'; await settle();
  assert.equal(page.state.classPage.value, 1); assert.equal(page.state.visibleClasses.value.length, 1);
  await page.state.exportLearning(); assert.equal(downloads, 0);
  assert.equal(page.state.cover('javascript:alert(1)'), ''); assert.equal(page.state.cover('https://name:password@example.invalid/x'), '');
});
test('机构概览：卸载后导出响应不产生下载，失败不误报成功', async () => {
  const pending = deferred(); let clicks = 0;
  const page = mount('views/DashboardView.vue', { get: async () => dashboard(), assetBlob: () => pending.promise }, { document: { createElement() { clicks++; return {}; } } });
  await settle(); const download = page.state.exportLearning(); page.unmount(); pending.resolve(new Blob(['test'])); await download;
  assert.equal(clicks, 0);
  const failed = mount('views/DashboardView.vue', { get: async () => dashboard(), assetBlob: async () => { throw new Error('导出文件不可读'); } });
  await failed.state.exportLearning(); assert.equal(failed.state.downloadError.value, '导出文件不可读'); failed.unmount();
});
test('机构弹窗：原生对话框锁定滚动，忙碌禁止关闭，关闭归还焦点', async t => {
  let focus = 0, opened = 0, closed = 0;
  const body = { style: { overflow: 'auto' } };
  const page = mount('components/OrgModal.vue', {}, { props: { open: false, title: '机构确认', busy: false, onClose() { closed++; } }, document: { body, activeElement: { isConnected: true, focus() { focus++; } } } });
  t.after(page.unmount);
  page.state.dialog.value = { open: false, showModal() { this.open = true; opened++; }, close() { this.open = false; } };
  page.setProps({ open: true }); await settle(); assert.equal(opened, 1); assert.equal(body.style.overflow, 'hidden');
  page.setProps({ busy: true }); page.state.close(); assert.equal(closed, 0);
  page.setProps({ busy: false, closable: false }); page.state.close(); assert.equal(closed, 0);
  page.setProps({ closable: true }); page.state.close(); assert.equal(closed, 1);
  page.setProps({ open: false }); await settle(); assert.equal(body.style.overflow, 'auto'); assert.equal(focus, 1);
});
test('机构导航：切页关闭移动弹窗并将键盘焦点移到内容', async t => {
  let focused = 0;
  const page = mount('layouts/OrgLayout.vue', { get: async () => ({ environment: 'test' }) }, { document: { getElementById: id => id === 'org-content' ? { focus() { focused++; } } : null } });
  t.after(page.unmount); page.state.mobileOpen.value = true; page.route.fullPath = '/members'; await settle();
  assert.equal(page.state.mobileOpen.value, false); assert.equal(focused, 1);
});
