const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');
const { randomUUID, randomBytes, webcrypto } = require('node:crypto');
const vue = require('vue');
const pinia = require('pinia');
const ts = require('typescript');
const { parse, compileScript } = require('vue/compiler-sfc');
const settle = async () => { await vue.nextTick(); await new Promise(setImmediate); await vue.nextTick(); };
const deferred = () => { let resolve, reject; const promise = new Promise((a, b) => { resolve = a; reject = b; }); return { promise, resolve, reject }; };
function evaluate(source, requireModule, extra = {}) {
  const exports = {};
  vm.runInNewContext(ts.transpileModule(source, { compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022 } }).outputText, { exports, require: requireModule, console, Error, crypto: webcrypto, Headers, FormData, URLSearchParams, DOMException, AbortController, Response, setTimeout, clearTimeout, ...extra });
  return exports;
}
const apiClient = evaluate(fs.readFileSync(path.join(__dirname, '../../../packages/api-client/src/index.ts'), 'utf8'), () => {}, { fetch });
const { ApiError } = apiClient;
const setupFixture = () => ({ enrollmentId: randomUUID(), token: randomUUID(), secret: [...randomBytes(32)].map(value => 'ABCDEFGHIJKLMNOPQRSTUVWXYZ234567'[value % 32]).join(''), account: 'fixture-admin', issuer: '星页', expiresAt: new Date(Date.now() + 600000).toISOString() });
const profile = (id = 'fixture-admin') => ({ id, username: id, displayName: '测试管理员', role: 'reviewer', permissions: ['reviews.read'] });
const normalSession = () => ({ accessToken: randomUUID(), refreshToken: randomUUID(), admin: profile(), permissions: ['reviews.read'], expiresAt: new Date(Date.now() + 600000).toISOString() });
function sessionFixture(api) {
  pinia.setActivePinia(pinia.createPinia());
  const storage = new Map(), writes = [];
  const module = evaluate(fs.readFileSync(path.join(__dirname, '../src/stores/session.ts'), 'utf8'), name => name === 'pinia' ? pinia : name === '@starpage/api-client' ? apiClient : { api, TOKEN_KEY: 'token', REFRESH_KEY: 'refresh' }, { localStorage: { getItem: key => storage.get(key) || null, setItem(key, value) { writes.push(key); storage.set(key, value); }, removeItem: key => storage.delete(key) } });
  return { session: module.useAdminSession(), storage, writes };
}
const renderer = vue.createRenderer({ createElement: () => ({}), createText: () => ({}), createComment: () => ({}), insert() {}, remove() {}, setText() {}, setElementText() {}, patchProp() {}, parentNode: () => null, nextSibling: () => null });
function mount(filename, api = {}, options = {}) {
  const filenamePath = path.join(__dirname, '../src', filename);
  const descriptor = parse(fs.readFileSync(filenamePath, 'utf8'), { filename: filenamePath }).descriptor;
  const source = compileScript(descriptor, { id: filename }).content;
  const session = options.session || vue.reactive({ signedIn: true, generation: 1, admin: profile(), displayName: '测试管理员', can: () => false, clear() { this.generation++; this.signedIn = false; this.admin = null; } });
  const navigation = evaluate(fs.readFileSync(path.join(__dirname, '../src/lib/navigation.ts'), 'utf8'), () => {});
  const modules = { vue, 'vue-router': { useRoute: () => options.route || { query: {} }, useRouter: () => options.router || { replace: async () => {} } }, '@starpage/api-client': apiClient, '../stores/session': { useAdminSession: () => session }, '../lib/api': { api }, '../lib/navigation': navigation, '../lib/admin-mfa': { createEnrollmentClient: options.createEnrollmentClient } };
  let tick;
  const module = evaluate(source, name => modules[name] || (name.endsWith('.vue') ? {} : (() => { throw new Error('未知测试依赖 ' + name); })()), { window: { setInterval: callback => { tick = callback; return 1; }, clearInterval() {} } });
  let state;
  const app = renderer.createApp({ ...module.default, setup(props, context) { state = module.default.setup(props, context); return () => null; } }, options.props);
  app.mount({});
  return { state, session, tick: () => tick?.(), setProps: props => Object.assign(app._instance.props, props), unmount: () => app.unmount() };
}

test('受限绑定登录：只有普通会话写入存储，绑定结果不开放权限', async () => {
  const setup = setupFixture(); let input;
  const { session, storage, writes } = sessionFixture({ post: async (_url, body) => { input = body; return { mfaSetup: setup }; }, resetSession() {} });
  const result = await session.login('fixture-admin', randomUUID(), '');
  assert.equal(result.enrollmentId, setup.enrollmentId);
  assert.match(input.requestKey, /^[a-f0-9-]{36}$/);
  assert.equal(session.signedIn, false); assert.equal(session.admin, null); assert.equal(session.permissions.length, 0);
  assert.equal(storage.size, 0); assert.equal(writes.length, 0);
  assert.equal(Object.keys(session.$state).some(key => /mfa|secret|enrollment/i.test(key)), false);
});

test('登录取消和畸形绑定响应：迟到权限与密钥不写入存储', async () => {
  const pending = deferred();
  const fixture = sessionFixture({ post: () => pending.promise, resetSession() {} });
  const task = fixture.session.login('fixture-admin', randomUUID(), '');
  fixture.session.clear(); pending.resolve(normalSession());
  await assert.rejects(task, failure => failure.commitUnconfirmed);
  assert.equal(fixture.storage.size, 0); assert.equal(fixture.session.signedIn, false);
  const malformed = sessionFixture({ post: async () => ({ mfaSetup: { token: randomUUID() } }), resetSession() {} });
  await assert.rejects(malformed.session.login('fixture-admin', randomUUID(), ''), failure => failure.commitUnconfirmed);
  assert.equal(malformed.storage.size, 0);
});

test('普通登录会话：没有新刷新令牌时不继承旧账号的刷新凭据', async () => {
  const ordinary = normalSession(); delete ordinary.refreshToken;
  const fixture = sessionFixture({ post: async () => ordinary, resetSession() {} });
  fixture.storage.set('refresh', randomUUID());
  await fixture.session.login('fixture-admin', randomUUID(), '');
  assert.equal(fixture.storage.has('refresh'), false); assert.equal(fixture.session.signedIn, true);
});

test('登录绑定页面：不跳入后台，确认后等待新验证码重新登录', async t => {
  const setup = setupFixture(); let destinations = 0, clears = 0;
  const page = mount('views/LoginView.vue', {}, { session: { generation: 1, login: async () => setup, can: () => false, clear: () => clears++ }, router: { replace: async () => destinations++ } }); t.after(page.unmount);
  page.state.username.value = 'fixture-admin'; page.state.password.value = randomUUID();
  await page.state.login();
  assert.equal(page.state.setup.value.enrollmentId, setup.enrollmentId); assert.equal(destinations, 0);
  assert.equal(page.state.password.value, ''); assert.equal(page.state.twoFactorCode.value, '');
  page.state.enrollmentCompleted(); assert.equal(page.state.setup.value, null); assert.equal(clears, 1); assert.match(page.state.message.value, /等待验证码更新/);
});

test('绑定client：独立凭据只访问当前绑定，关闭后不能继续请求', async () => {
  const requests = [], setup = setupFixture();
  const clientModule = evaluate(fs.readFileSync(path.join(__dirname, '../src/lib/admin-mfa.ts'), 'utf8'), name => name === './api' ? { API_BASE_URL: 'https://api.example.invalid' } : { ...apiClient, createApiClient: options => apiClient.createApiClient({ ...options, fetcher: async (url, init) => { requests.push({ url, init }); return new Response(JSON.stringify({ code: 0, data: { enabled: false, enrollmentId: setup.enrollmentId, enrollmentStatus: 'pending' } }), { headers: { 'content-type': 'application/json' } }); } }) });
  const client = clientModule.createEnrollmentClient(setup);
  await client.getStatus(); await client.confirm('0'.repeat(6), randomUUID());
  assert.equal(requests.length, 2);
  assert.equal(requests[0].url, `https://api.example.invalid/api/admin/v1/auth/mfa/enrollments/${setup.enrollmentId}`);
  for (const { init } of requests) { assert.equal(init.headers.get('Authorization'), `Bearer ${setup.token}`); assert.equal(init.credentials, 'omit'); assert.equal(init.redirect, 'error'); }
  client.dispose(); assert.equal(requests[0].init.signal.aborted, true);
  assert.throws(() => client.getStatus(), failure => failure.status === 401);
  assert.equal(requests.length, 2);
});

test('绑定未确认：查询原绑定完成后不重复消费验证码', async t => {
  const setup = setupFixture(); let writes = 0, reads = 0, completed = 0, disposed = 0;
  const page = mount('components/AdminMfaEnrollment.vue', {}, { props: { setup, onCompleted: () => completed++ }, createEnrollmentClient: () => ({ confirm: async () => { writes++; throw new ApiError('结果未确认', 503, 1504); }, getStatus: async () => { reads++; return { enabled: true, enrollmentId: setup.enrollmentId, enrollmentStatus: 'consumed' }; }, dispose: () => disposed++ }) }); t.after(page.unmount);
  page.state.code.value = '0'.repeat(6); await page.state.confirm(); await page.state.confirm();
  assert.equal(writes, 1); assert.equal(page.state.needsCheck.value, true); assert.equal(page.state.code.value, '');
  await page.state.inspect(); assert.equal(reads, 1); assert.equal(writes, 1); assert.equal(completed, 1); assert.equal(disposed, 1);
});

test('绑定核对：错误ID不能确认，pending后只能显式输入下一码再提交', async t => {
  const setup = setupFixture(), keys = []; let wrongID = true, completed = 0;
  const page = mount('components/AdminMfaEnrollment.vue', {}, { props: { setup, onCompleted: () => completed++ }, createEnrollmentClient: () => ({ confirm: async (_code, key) => { keys.push(key); throw new ApiError('未确认', 503, 1504); }, getStatus: async () => ({ enabled: wrongID, enrollmentId: wrongID ? randomUUID() : setup.enrollmentId, enrollmentStatus: wrongID ? 'consumed' : 'pending' }), dispose() {} }) }); t.after(page.unmount);
  page.state.code.value = '0'.repeat(6); await page.state.confirm(); await page.state.inspect();
  assert.equal(page.state.needsCheck.value, true); assert.equal(completed, 0);
  wrongID = false; await page.state.inspect(); assert.equal(page.state.needsCheck.value, false); assert.equal(keys.length, 1);
  page.state.code.value = '1'.repeat(6); await page.state.confirm(); assert.equal(keys.length, 2); assert.notEqual(keys[0], keys[1]);
});

test('错误动态码：401或429先核对原绑定，前四次可显式重试，第五次取消', async t => {
  const setup = setupFixture(), keys = []; let writes = 0, reads = 0, released = 0, canceled = 0;
  const page = mount('components/AdminMfaEnrollment.vue', {}, { props: { setup, onCancel: () => canceled++ }, createEnrollmentClient: () => ({ confirm: async (_code, key) => { writes++; keys.push(key); throw new ApiError('动态验证码不正确', writes < 5 ? 401 : 429, 1002); }, getStatus: async () => { reads++; return { enabled: false, enrollmentId: setup.enrollmentId, enrollmentStatus: writes < 5 ? 'pending' : 'canceled' }; }, dispose: () => released++ }) }); t.after(page.unmount);
  for (let attempt = 1; attempt <= 5; attempt++) {
    page.state.code.value = String(attempt).repeat(6); await page.state.confirm(); await page.state.confirm();
    assert.equal(writes, attempt); assert.equal(released, 0); assert.equal(canceled, 0); assert.equal(page.state.code.value, ''); assert.equal(page.state.needsCheck.value, true);
    await page.state.inspect(); assert.equal(reads, attempt); assert.equal(writes, attempt);
    if (attempt < 5) { assert.equal(page.state.needsCheck.value, false); assert.equal(released, 0); }
  }
  assert.equal(new Set(keys).size, 5); assert.equal(released, 1); assert.equal(canceled, 1); assert.equal(page.state.needsCheck.value, false);
});

test('原绑定查询401：此时才清理无效凭据，不能重发确认', async t => {
  const setup = setupFixture(); let writes = 0, released = 0, canceled = 0;
  const page = mount('components/AdminMfaEnrollment.vue', {}, { props: { setup, onCancel: () => canceled++ }, createEnrollmentClient: () => ({ confirm: async () => { writes++; throw new ApiError('验证失败', 401, 1002); }, getStatus: async () => { throw new ApiError('绑定凭据已失效', 401, 1002); }, dispose: () => released++ }) }); t.after(page.unmount);
  page.state.code.value = '0'.repeat(6); await page.state.confirm(); assert.equal(released, 0);
  await page.state.inspect(); assert.equal(released, 1); assert.equal(canceled, 1);
  await page.state.confirm(); assert.equal(writes, 1);
});

test('绑定替换和退出：旧回复不能完成新绑定，敏感值及时释放', async t => {
  const old = setupFixture(), next = setupFixture(), pending = deferred(); let completed = 0, releases = 0;
  const page = mount('components/AdminMfaEnrollment.vue', {}, { props: { setup: old, onCompleted: () => completed++ }, createEnrollmentClient: () => ({ confirm: () => pending.promise, getStatus: async () => ({}), dispose: () => releases++ }) }); t.after(page.unmount);
  page.state.code.value = '0'.repeat(6); const task = page.state.confirm();
  page.setProps({ setup: next }); await settle();
  assert.equal(page.state.submitting.value, false);
  pending.resolve({ enabled: true, enrollmentId: old.enrollmentId, enrollmentStatus: 'consumed' }); await task;
  assert.equal(completed, 0); assert.equal(page.state.code.value, ''); assert.equal(releases, 1);
});

test('绑定终态：过期或失败取消后释放凭据，不能继续确认', async t => {
  for (const terminal of ['expired', 'canceled']) {
    const setup = setupFixture(); if (terminal === 'expired') setup.expiresAt = new Date(Date.now() - 1000).toISOString();
    let releases = 0, writes = 0, cancellations = 0;
    const page = mount('components/AdminMfaEnrollment.vue', {}, { props: { setup, onCancel: () => cancellations++ }, createEnrollmentClient: () => ({ confirm: async () => { writes++; }, getStatus: async () => ({ enabled: false, enrollmentId: setup.enrollmentId, enrollmentStatus: terminal }), dispose: () => releases++ }) }); t.after(page.unmount);
    if (terminal === 'canceled') await page.state.inspect();
    page.state.code.value = '0'.repeat(6); await page.state.confirm();
    assert.equal(releases, 1); assert.equal(cancellations, 1); assert.equal(writes, 0);
  }
});

test('本人安全：读取失败不开操作，平台要求启用时不能关闭', async t => {
  let failed = true, writes = 0;
  const page = mount('views/SecurityView.vue', { get: async () => { if (failed) throw new Error('状态读取故障'); return { enabled: true, required: true, needsMigration: false }; }, post: async () => writes++ }); t.after(page.unmount); await settle();
  page.state.open('begin'); assert.equal(page.state.modalOpen.value, false); assert.match(page.state.loadError.value, /读取故障/);
  failed = false; await page.state.load(); page.state.open('disable'); assert.equal(page.state.modalOpen.value, false);
  page.state.operation.value = 'disable'; page.state.password.value = randomUUID(); page.state.code.value = '0'.repeat(6); page.state.reason.value = '测试关闭'; page.state.confirmed.value = true;
  await page.state.submit(); assert.equal(writes, 0);
});

test('本人安全未确认：关闭弹窗仍保留核对，查询后显式重新开始', async t => {
  let writes = 0; const keys = [];
  const page = mount('views/SecurityView.vue', { get: async () => ({ enabled: false, required: false, needsMigration: false, enrollmentStatus: 'pending' }), post: async (_url, input) => { writes++; keys.push(input.requestKey); throw new ApiError('结果未确认', 503, 1504); } }); t.after(page.unmount); await settle();
  page.state.open('begin'); page.state.password.value = randomUUID(); await page.state.submit();
  assert.equal(page.state.password.value, ''); assert.equal(page.state.needsCheck.value, true);
  page.state.close(); page.state.open('disable'); assert.equal(page.state.operation.value, 'begin'); assert.equal(page.state.needsCheck.value, true);
  await page.state.submit(); assert.equal(writes, 1); await page.state.inspect(); assert.equal(writes, 1);
  page.state.password.value = randomUUID(); await page.state.submit(); assert.equal(writes, 1);
  page.state.confirmed.value = true; await page.state.submit(); assert.equal(writes, 2); assert.notEqual(keys[0], keys[1]);
});

test('本人重新验证401：保留合法会话，清空验证码并先只读核对，再明确重填提交', async t => {
  for (const operation of ['begin', 'disable']) {
    let writes = 0, reads = 0; const keys = [];
    const page = mount('views/SecurityView.vue', { get: async () => { reads++; return { enabled: true, required: false, needsMigration: false }; }, post: async (_url, input) => { writes++; keys.push(input.requestKey); throw new ApiError('当前密码或动态验证码不正确', 401, 1002); } }); t.after(page.unmount); await settle();
    page.state.open(operation); page.state.password.value = randomUUID(); page.state.code.value = '0'.repeat(6); page.state.reason.value = '本人验证回归'; page.state.confirmed.value = true;
    await page.state.submit(); await page.state.submit();
    assert.equal(writes, 1); assert.equal(reads, 1); assert.equal(page.session.signedIn, true); assert.equal(page.state.needsCheck.value, true);
    assert.equal(page.state.code.value, ''); assert.equal(page.state.password.value, ''); assert.match(page.state.operationError.value, /只读核对/);
    await page.state.inspect(); assert.equal(reads, 2); assert.equal(writes, 1); assert.equal(page.state.needsCheck.value, false);
    page.state.password.value = randomUUID(); page.state.code.value = '1'.repeat(6); page.state.reason.value = '本人再次验证'; await page.state.submit(); assert.equal(writes, 1);
    page.state.confirmed.value = true; await page.state.submit(); assert.equal(writes, 2); assert.notEqual(keys[0], keys[1]); assert.equal(page.session.signedIn, true);
  }
});

test('本人安全：账号变化隔离旧状态和迟到绑定结果', async t => {
  const pending = deferred(); let calls = 0;
  const page = mount('views/SecurityView.vue', { get: async () => ({ enabled: false, required: false, needsMigration: false }), post: async () => { calls++; return pending.promise; } }); t.after(page.unmount); await settle();
  page.state.open('begin'); page.state.password.value = randomUUID(); const task = page.state.submit();
  page.session.admin = profile('second-fixture-admin'); page.session.generation++; await settle();
  pending.resolve({ mfaSetup: setupFixture() }); await task;
  assert.equal(calls, 1); assert.equal(page.state.setup.value, null); assert.equal(page.state.password.value, ''); assert.equal(page.state.modalOpen.value, false);
});

test('绑定完成和未确认退出：清理普通会话，回登录核对当前验证方式', async t => {
  let destination;
  const page = mount('views/SecurityView.vue', { get: async () => ({ enabled: true, required: false, needsMigration: false }) }, { router: { replace: async value => { destination = value; } } }); t.after(page.unmount); await settle();
  page.state.setup.value = setupFixture(); page.state.enrollmentUnconfirmed.value = true; page.state.cancelEnrollment(); await settle();
  assert.equal(page.session.signedIn, false); assert.equal(page.state.setup.value, null); assert.equal(destination.path, '/login'); assert.equal(destination.query.notice, 'mfa-uncertain');
});
