const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');
const { webcrypto } = require('node:crypto');
const vue = require('vue');
const { parse, compileScript } = require('vue/compiler-sfc');
const ts = require('typescript');

class ApiError extends Error {
  constructor(message, status, code = status) { super(message); this.status = status; this.code = code; }
  get commitUnconfirmed() { return Number(this.code) === 1504; }
}
const clone = value => JSON.parse(JSON.stringify(value));
const settle = async () => { await vue.nextTick(); await new Promise(setImmediate); await vue.nextTick(); };
const deferred = () => { let resolve, reject; const promise = new Promise((done, fail) => { resolve = done; reject = fail; }); return { promise, resolve, reject }; };
const permissions = ['quota.read', 'quota.write', 'settings.write', 'audit.read'];
const organization = (extra = {}) => ({ id: 'org-test', name: '测试星页学校', code: 'ORG_TEST', contact: '测试联系人', phone: '', brandColor: '#2e6b56', status: 'active', quotaPoints: 1000, usedPoints: 100, storageQuotaMb: 4096, minorPolicy: { allowSelfPublish: true, allowVoiceClone: false, allowUpload: true, dailyGenerationLimit: 20 }, createdAt: '2026-01-01T00:00:00Z', updatedAt: '2026-01-01T00:00:00.000000001Z', ...extra });
const member = (id = 1, extra = {}) => ({ userId: 'user-' + id, name: '测试成员 ' + id, role: 'student', balance: 40, lifetime: 10, ...extra });
const quota = (extra = {}) => ({ organizationId: 'org-test', scope: 'organization', quotaPoints: 1000, usedPoints: 100, remaining: 900, storageQuotaMb: 4096, allocations: [member()], ...extra });
const audit = (extra = {}) => ({ id: 'audit-test', organizationId: 'org-test', actorId: 'principal-test', actorName: '测试机构管理员', actorType: 'org_admin', action: 'org.settings.update', resourceType: 'organization', resourceId: 'org-test', summary: '更新机构设置', createdAt: '2026-01-01T01:00:00Z', ...extra });
const quotaReceipt = (input, extra = {}) => ({ schemaVersion: 1, requestKey: input.requestKey, organizationId: 'org-test', actorId: 'principal-test', kind: 'quota.allocate', resourceId: input.userId, userId: input.userId, points: input.points, scope: 'organization', status: 'succeeded', createdAt: '2026-01-01T00:00:00Z', memberBalanceAfter: 50, usedPointsAfter: 110, remainingAfter: 890, ...extra });
const quotaCommandResult = (input, value = quota({ usedPoints: 110, remaining: 890, allocations: [member(1, { balance: 50 })] }), extra = {}) => ({ quota: value, receipt: quotaReceipt(input, extra) });
function sessionFixture(allowed = permissions) {
  return vue.reactive({ admin: { id: 'principal-test', organizationId: 'org-test', displayName: '测试机构管理员', role: 'org_admin', status: 'active' }, organization: organization(), generation: 0, signedIn: true, permissions: [...allowed],
    can(permission) { return this.permissions.includes(permission); },
    applyProfile(profile) { this.generation++; this.admin = profile.admin; this.organization = profile.organization; this.permissions = [...profile.permissions]; },
  });
}
const profile = (session, org = organization()) => ({ admin: clone(session.admin), organization: clone(org), permissions: [...session.permissions] });
function memoryStorage() { const entries = new Map(); return { getItem: key => entries.get(key) ?? null, setItem: (key, value) => entries.set(key, String(value)), removeItem: key => entries.delete(key) }; }
const renderer = vue.createRenderer({ createElement: () => ({}), createText: () => ({}), createComment: () => ({}), insert() {}, remove() {}, setText() {}, setElementText() {}, patchProp() {}, parentNode: () => null, nextSibling: () => null });
function evaluate(source, modules, globals = {}) {
  const exports = {};
  vm.runInNewContext(ts.transpileModule(source, { compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022 } }).outputText, {
    exports, require: name => { if (Object.hasOwn(modules, name)) return modules[name]; if (name.endsWith('.vue') || name.endsWith('.css')) return {}; throw new Error('未知设置/配额测试依赖 ' + name); },
    console, crypto: webcrypto, Uint8Array, URLSearchParams, ...globals,
  });
  return exports;
}
const recoverySource = fs.readFileSync(path.join(__dirname, '../src/lib/org-command-recovery.ts'), 'utf8');
function mount(name, api, session = sessionFixture(), storage = memoryStorage()) {
  const listeners = new Map(), notices = [], guards = [];
  const globals = { sessionStorage: storage, window: { addEventListener: (name, handler) => listeners.set(name, handler), removeEventListener: name => listeners.delete(name) } };
  const folder = name === 'QuotaView' ? 'quota' : 'settings';
  const commandRecovery = evaluate(recoverySource, {}, globals);
  const model = evaluate(fs.readFileSync(path.join(__dirname, '../src/views', folder, 'model.ts'), 'utf8'), { '../../lib/org-command-recovery': commandRecovery }, globals);
  const filename = path.join(__dirname, '../src/views', name + '.vue');
  const { descriptor } = parse(fs.readFileSync(filename, 'utf8'), { filename });
  const component = evaluate(compileScript(descriptor, { id: name }).content, {
    vue, 'vue-router': { onBeforeRouteLeave: guard => guards.push(guard) },
    '@starpage/api-client': { ApiError, formatApiError: failure => failure.message },
    '../lib/api': { api }, '../stores/session': { useOrgSession: () => session },
    '../stores/toast': { useOrgToast: () => ({ success: text => notices.push(text), error: text => notices.push(text) }) },
    ['./' + folder + '/model']: model,
    '../lib/org-command-recovery': commandRecovery,
  }, globals).default;
  let state;
  const app = renderer.createApp({ ...component, setup(props, context) { state = component.setup(props, context); return () => null; } });
  app.mount({});
  return { state, session, storage, notices, guards, listeners, model, commandRecovery, unmount: () => app.unmount() };
}

test('配额读取：独立失败重试保留上次结果，乱序响应不覆盖新结果，错误范围拒绝回填', async t => {
  const late = deferred(); let reads = 0, response = quota();
  const app = mount('QuotaView', { get: async () => { if (++reads === 1) return late.promise; if (response instanceof Error) throw response; return clone(response); } }); t.after(app.unmount);
  await app.state.loadQuota(); late.resolve(quota({ remaining: 500, usedPoints: 500 })); await settle();
  assert.equal(app.state.data.value.remaining, 900);
  response = new Error('配额暂时不可读'); await app.state.loadQuota(); assert.equal(app.state.data.value.remaining, 900); assert.match(app.state.quotaError.value, /配额暂时不可读/);
  response = quota({ organizationId: 'other-org' }); await app.state.loadQuota(); assert.equal(app.state.data.value.remaining, 900); assert.match(app.state.quotaError.value, /机构|范围/);
  response = quota({ quotaPoints: 0, usedPoints: 0, remaining: 0, allocations: [] }); await app.state.loadQuota(); assert.equal(app.state.usedPercent.value, 0); assert.equal(app.state.filtered.value.length, 0);
});

test('配额权限：只读账号不写入，教师范围只接受负责班级学生，身份切换丢弃迟到结果', async t => {
  let reads = 0, writes = 0;
  const denied = mount('QuotaView', { get: async () => { reads++; return quota(); }, post: async () => { writes++; } }, sessionFixture([])); t.after(denied.unmount); await settle();
  await denied.state.loadQuota(); denied.state.openAllocate(member()); await denied.state.allocate(); assert.equal(reads, 0); assert.equal(writes, 0);
  const teacher = sessionFixture(['quota.read', 'quota.write']); teacher.admin.role = 'teacher';
  const old = deferred(); let response = quota({ scope: 'teacher', usedPoints: 0, remaining: 1000, allocations: [member(1, { role: 'teacher' })] });
  const app = mount('QuotaView', { get: async () => response }, teacher); t.after(app.unmount); await settle(); assert.equal(app.state.data.value, null); assert.match(app.state.quotaError.value, /范围|学生/);
  response = old.promise; const loading = app.state.loadQuota(); teacher.generation++; teacher.permissions = []; await settle(); old.resolve(quota({ scope: 'teacher' })); await loading; assert.equal(app.state.data.value, null); assert.equal(app.state.loading.value, false);
});

test('积分分配：整数字段、余额和长度校验，提交快照、重复点击与忙碌关闭保护', async t => {
  const pending = deferred(); let writes = 0, body;
  const app = mount('QuotaView', { get: async () => quota(), post: (url, input) => { writes++; body = clone(input); return pending.promise; } }); t.after(app.unmount); await settle();
  app.state.openAllocate(app.state.data.value.allocations[0]); app.state.allocateReason.value = '课堂创作配额';
  for (const points of ['', 0, 1.1, 901, 1000000001, Infinity]) { app.state.allocatePoints.value = points; await app.state.allocate(); }
  app.state.allocatePoints.value = 10; app.state.allocateReason.value = '中'.repeat(201); await app.state.allocate(); assert.equal(writes, 0);
  app.state.allocateReason.value = '  课堂创作配额  '; const saving = app.state.allocate(); await settle(); await app.state.allocate(); app.state.closeAllocate();
  assert.equal(writes, 1); assert.equal(app.state.allocateOpen.value, true); assert.equal(body.reason, '课堂创作配额'); assert.match(body.requestKey, /^[\da-f-]{36}$/);
  app.state.allocatePoints.value = 77; pending.resolve(quotaCommandResult(body)); await saving;
  assert.equal(app.state.allocateOpen.value, false); assert.equal(app.state.data.value.remaining, 890); assert.match(app.notices[0], /10/);
});

test('积分分配：未知结果只查询原分配回执，同额余额/404/错误操作者不能解锁', async t => {
  let writes = 0, body, receipt = null;
  const app = mount('QuotaView', { get: async url => {
    if (url.includes('/quota/commands/')) { if (!receipt) throw new ApiError('尚未找到', 404); return clone(receipt); }
    return quota({ remaining: 890, usedPoints: 110, allocations: [member(1, { balance: 50 })] });
  }, post: async (url, input) => { writes++; body = clone(input); throw new ApiError('提交结果未确认', 503, 1504); } }); t.after(app.unmount); await settle();
  app.state.openAllocate(app.state.data.value.allocations[0]); app.state.allocatePoints.value = 10; app.state.allocateReason.value = '课堂创作配额'; await app.state.allocate();
  assert.ok(app.state.pendingAllocation.value); await app.state.checkAllocation(); await app.state.allocate(); assert.equal(writes, 1); assert.ok(app.state.pendingAllocation.value);
  receipt = quotaReceipt(body, { actorId: 'other-actor' });
  await app.state.checkAllocation(); assert.ok(app.state.pendingAllocation.value);
  receipt.actorId = 'principal-test'; await app.state.checkAllocation(); assert.equal(app.state.pendingAllocation.value, null); assert.equal(writes, 1); assert.equal(app.state.data.value.remaining, 890);
  assert.equal(receipt.memberBalanceAfter, 50);
});

test('积分人工结束：明确 404 后才开放，取消保留，确认只清本地恢复元数据', async t => {
  const storage = memoryStorage(); let writes = 0, commandReads = 0;
  const app = mount('QuotaView', {
    get: async url => {
      if (url.includes('/quota/commands/')) { commandReads++; throw new ApiError('原回执不存在', 404); }
      return quota();
    },
    post: async () => { writes++; throw new ApiError('分配结果未确认', 503, 1504); },
  }, sessionFixture(), storage); t.after(app.unmount); await settle();
  app.state.openAllocate(app.state.data.value.allocations[0]); app.state.allocatePoints.value = 10; app.state.allocateReason.value = '等待明确 404 的分配'; await app.state.allocate();
  assert.ok(app.state.pendingAllocation.value); assert.equal(app.state.manualEndAvailable.value, false);
  app.state.openManualEnd(); assert.equal(app.state.manualEndOpen.value, false);
  await app.state.checkAllocation();
  const pendingKey = app.model.allocationStorageKey('org-test', 'principal-test');
  assert.equal(commandReads, 1); assert.equal(app.state.manualEndAvailable.value, true); assert.ok(storage.getItem(pendingKey));
  app.state.openManualEnd(); assert.equal(app.state.manualEndOpen.value, true); app.state.cancelManualEnd();
  assert.ok(app.state.pendingAllocation.value); assert.equal(app.state.mutationLocked.value, true); assert.ok(storage.getItem(pendingKey));
  const readsBeforeConfirm = commandReads;
  app.state.openManualEnd(); app.state.confirmManualEnd();
  assert.equal(app.state.pendingAllocation.value, null); assert.equal(app.state.mutationLocked.value, false); assert.equal(storage.getItem(pendingKey), null);
  assert.equal(app.state.allocateReason.value, '等待明确 404 的分配'); assert.equal(writes, 1); assert.equal(commandReads, readsBeforeConfirm);
});

test('积分分配：未知标识跨重载保留且按机构/操作者隔离，已确认拒绝保留输入可重试', async t => {
  const storage = memoryStorage(); let writes = 0;
  const api = { get: async url => { if (url.includes('/quota/commands/')) throw new ApiError('尚未找到', 404); return quota(); }, post: async () => { writes++; throw new Error('连接中断'); } };
  const first = mount('QuotaView', api, sessionFixture(), storage); await settle(); first.state.openAllocate(first.state.data.value.allocations[0]); first.state.allocateReason.value = '课堂创作'; await first.state.allocate();
  await first.state.checkAllocation(); assert.equal(first.state.manualEndAvailable.value, true);
  first.session.admin.id = 'other-actor'; first.session.generation++; await settle();
  assert.equal(first.state.pendingAllocation.value, null); assert.equal(first.state.manualEndAvailable.value, false); assert.equal(first.state.manualEndOpen.value, false);
  assert.ok(storage.getItem(first.model.allocationStorageKey('org-test', 'principal-test'))); first.unmount();
  const second = mount('QuotaView', api, sessionFixture(), storage); t.after(second.unmount); await settle(); assert.ok(second.state.pendingAllocation.value); second.state.openAllocate(member()); await second.state.allocate(); assert.equal(writes, 1);
  const otherSession = sessionFixture(); otherSession.admin.id = 'other-actor'; const other = mount('QuotaView', api, otherSession, storage); t.after(other.unmount); await settle(); assert.equal(other.state.pendingAllocation.value, null);
  const rejected = mount('QuotaView', { get: async () => quota(), post: async () => { throw new ApiError('配额不足', 409); } }); t.after(rejected.unmount); await settle(); rejected.state.openAllocate(member()); rejected.state.allocateReason.value = '课堂创作'; await rejected.state.allocate(); assert.equal(rejected.state.pendingAllocation.value, null); assert.equal(rejected.state.allocateReason.value, '课堂创作'); assert.match(rejected.state.allocateError.value, /配额不足/);
});

test('设置资料与审计独立读取：审计失败不清空资料或误报保存失败，权限明确', async t => {
  const session = sessionFixture(); let auditFailure = true, patches = 0, auditReads = 0;
  const app = mount('SettingsView', { get: async url => { if (url.endsWith('/audit')) { auditReads++; if (auditFailure) throw new Error('审计暂时不可读'); return [audit()]; } return profile(session); }, patch: async (url, input) => { patches++; return organization({ ...input, updatedAt: '2026-01-01T00:00:00.000000002Z' }); } }, session); t.after(app.unmount); await settle();
  await app.state.loadAudits(); assert.equal(app.state.form.name, '测试星页学校'); assert.match(app.state.auditError.value, /审计暂时不可读/); assert.equal(app.state.profileError.value, '');
  app.state.form.contact = '新联系人'; app.state.requestSave(); await app.state.confirmSave(); assert.equal(patches, 1); assert.equal(app.state.form.contact, '新联系人'); assert.match(app.state.saveMessage.value, /已保存/); assert.equal(app.state.saveError.value, '');
  auditFailure = false; await app.state.loadAudits(); assert.equal(app.state.audits.value.length, 1); assert.equal(app.state.auditError.value, '');
  session.permissions = ['settings.write']; await settle(); const before = auditReads; await app.state.loadAudits(); assert.equal(auditReads, before); assert.equal(app.state.audits.value.length, 0);
});

test('设置编辑：克隆策略不污染会话，零次上限合法，原始纳秒版本和提交快照完整保留', async t => {
  const session = sessionFixture(), pending = deferred(); let writes = 0, body;
  const app = mount('SettingsView', { get: async url => url.endsWith('/audit') ? [] : profile(session), patch: (url, input) => { writes++; body = clone(input); return pending.promise; } }, session); t.after(app.unmount); await settle();
  app.state.form.minorPolicy.allowUpload = false; assert.equal(session.organization.minorPolicy.allowUpload, true); app.state.form.minorPolicy.dailyGenerationLimit = 0;
  app.state.form.name = ' '; app.state.requestSave(); assert.equal(app.state.confirmOpen.value, false); assert.match(app.state.saveError.value, /名称/);
  app.state.form.name = '新的测试学校'; app.state.form.brandColor = '#bad'; app.state.requestSave(); assert.match(app.state.saveError.value, /品牌/);
  app.state.form.brandColor = '#334455'; app.state.requestSave(); assert.equal(app.state.confirmOpen.value, true); const saving = app.state.confirmSave(); await settle(); await app.state.confirmSave(); app.state.closeConfirmation();
  assert.equal(writes, 1); assert.equal(app.state.confirmOpen.value, true); assert.equal(body.expectedUpdatedAt, '2026-01-01T00:00:00.000000001Z'); assert.equal(body.minorPolicy.dailyGenerationLimit, 0);
  app.state.form.name = '提交中的修改'; assert.equal(body.name, '新的测试学校'); pending.resolve(organization({ ...body, updatedAt: '2026-01-01T00:00:00.000000002Z' })); await saving;
  assert.equal(app.state.form.name, '新的测试学校'); assert.equal(app.state.dirty.value, false); assert.equal(app.state.confirmOpen.value, false);
});

test('设置冲突：保留草稿，核对服务器内容后显式选择，再使用当前版本保存', async t => {
  const session = sessionFixture(); let org = organization(), writes = 0, body;
  const app = mount('SettingsView', { get: async url => url.endsWith('/audit') ? [] : profile(session, org), patch: async (url, input) => { writes++; body = clone(input); if (writes === 1) { org = organization({ contact: '其他管理员修改', updatedAt: '2026-01-01T00:00:00.000000002Z' }); throw new ApiError('机构设置已被修改', 409); } return organization({ ...input, updatedAt: '2026-01-01T00:00:00.000000003Z' }); } }, session); t.after(app.unmount); await settle();
  app.state.form.name = '我的名称修改'; app.state.requestSave(); await app.state.confirmSave(); assert.equal(app.state.form.name, '我的名称修改'); assert.ok(app.state.resolution.value);
  await app.state.checkSettings(); app.state.requestSave(); await app.state.confirmSave(); assert.equal(writes, 1);
  assert.equal(app.state.remoteOrganization.value.contact, '其他管理员修改'); app.state.keepDraft(); assert.equal(app.state.form.name, '我的名称修改'); assert.equal(app.state.resolution.value, null);
  app.state.requestSave(); await app.state.confirmSave(); assert.equal(writes, 2); assert.equal(body.expectedUpdatedAt, '2026-01-01T00:00:00.000000002Z');
});

test('设置未知结果：同版本不解锁、不重发，新版本完全匹配才确认，跨重载标识保留', async t => {
  const session = sessionFixture(), storage = memoryStorage(); let org = organization(), input, writes = 0;
  const api = { get: async url => url.endsWith('/audit') ? [] : profile(session, org), patch: async (url, body) => { writes++; input = clone(body); throw new Error('连接中断'); } };
  const app = mount('SettingsView', api, session, storage); await settle(); app.state.form.name = '待确认的学校名称'; app.state.requestSave(); await app.state.confirmSave(); await app.state.checkSettings();
  assert.ok(app.state.resolution.value); app.state.requestSave(); await app.state.confirmSave(); assert.equal(writes, 1); assert.equal(app.state.canResolve.value, false);
  org = organization({ ...input, updatedAt: '2026-01-01T00:00:00.000000002Z' }); await app.state.checkSettings(); assert.equal(app.state.resolution.value, null); assert.match(app.state.saveMessage.value, /已确认|已保存/); app.unmount();
  org = organization(); const nextSession = sessionFixture(); const next = mount('SettingsView', { get: async url => url.endsWith('/audit') ? [] : profile(nextSession, org), patch: api.patch }, nextSession, storage); await settle(); next.state.form.name = '下一次待确认'; next.state.requestSave(); await next.state.confirmSave(); next.unmount();
  const resumed = mount('SettingsView', { get: async url => url.endsWith('/audit') ? [] : profile(nextSession, org), patch: api.patch }, nextSession, storage); t.after(resumed.unmount); await settle(); assert.ok(resumed.state.resolution.value); resumed.state.requestSave(); await resumed.state.confirmSave(); assert.equal(writes, 2);
});

test('设置身份与权限：旧资料、旧保存和跨租户审计均不能回填，未保存内容离开前确认', async t => {
  const session = sessionFixture(), pending = deferred(); let org = organization(), deferWrite = false;
  const app = mount('SettingsView', { get: async url => url.endsWith('/audit') ? [audit({ organizationId: 'other-org' })] : profile(session, org), patch: async () => deferWrite ? pending.promise : organization() }, session); t.after(app.unmount); await settle();
  await app.state.loadAudits(); assert.equal(app.state.audits.value.length, 0); assert.match(app.state.auditError.value, /机构|范围/);
  app.state.form.name = '未保存的学校名称'; const leave = app.guards[0](); assert.equal(app.state.discardOpen.value, true); app.state.cancelDiscard(); assert.equal(await leave, false); assert.equal(app.state.form.name, '未保存的学校名称');
  const event = { prevented: false, preventDefault() { this.prevented = true; } }; app.listeners.get('beforeunload')(event); assert.equal(event.prevented, true);
  deferWrite = true; app.state.requestSave(); const saving = app.state.confirmSave(); await settle(); session.generation++; session.permissions = []; await settle(); pending.resolve(organization({ name: '迟到的机构资料' })); await saving;
  assert.notEqual(app.state.form.name, '迟到的机构资料'); assert.equal(app.state.saving.value, false); assert.equal(app.notices.length, 0);
});
