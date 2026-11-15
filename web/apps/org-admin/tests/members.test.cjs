const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');
const { randomUUID, webcrypto } = require('node:crypto');
const vue = require('vue');
const { parse, compileScript } = require('vue/compiler-sfc');
const ts = require('typescript');

class ApiError extends Error {
  constructor(message, status, code) { super(message); this.status = status; this.code = code; }
  get commitUnconfirmed() { return Number(this.code) === 1504; }
}
const settle = async () => { await vue.nextTick(); await new Promise(setImmediate); await vue.nextTick(); };
const deferred = () => { let resolve, reject; const promise = new Promise((done, fail) => { resolve = done; reject = fail; }); return { promise, resolve, reject }; };
const clone = value => JSON.parse(JSON.stringify(value));
const phone = index => '1' + String(7000000000 + index);
const member = (id, extra = {}) => ({
  member: { id: 'member-' + id, organizationId: 'org-test', userId: 'user-' + id, role: 'student', status: 'active', classIds: ['class-a'], createdAt: '2026-01-07T00:00:00Z', ...extra.member },
  user: { id: 'user-' + id, organizationId: 'org-test', nickname: '测试成员 ' + id, phone: phone(id), status: 'active', ...extra.user },
});
const classGroup = (id = 'class-a', name = '星页创作班') => ({ id, name, organizationId: 'org-test', courseIds: [] });
const fromInput = (input, id) => member(id, { member: { role: input.role, title: input.title, classIds: input.classIds, guardianName: input.guardianName, guardianPhone: input.guardianPhone, guardianRelation: input.guardianRelation }, user: { nickname: input.name, phone: input.phone } });
const permissions = ['members.read', 'members.write', 'classes.read'];
const sessionFixture = allowed => vue.reactive({
  admin: { id: 'principal-test', role: 'org_admin' }, organization: { id: 'org-test' }, generation: 0,
  permissions: allowed || [...permissions], can(permission) { return this.permissions.includes(permission); },
});
const renderer = vue.createRenderer({
  createElement: () => ({}), createText: () => ({}), createComment: () => ({}), insert() {}, remove() {}, setText() {}, setElementText() {}, patchProp() {}, parentNode: () => null, nextSibling: () => null,
});
function evaluate(source, modules) {
  const exports = {};
  vm.runInNewContext(ts.transpileModule(source, { compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022 } }).outputText, {
    exports, require: name => {
      if (Object.hasOwn(modules, name)) return modules[name];
      if (name.endsWith('.vue') || name.endsWith('.css')) return {};
      throw new Error('未知成员测试依赖 ' + name);
    }, console, TextEncoder, Uint8Array, crypto: webcrypto,
  });
  return exports;
}
const model = evaluate(fs.readFileSync(path.join(__dirname, '../src/views/members/model.ts'), 'utf8'), {});
function mount(api, session = sessionFixture()) {
  const filename = path.join(__dirname, '../src/views/MembersView.vue');
  const { descriptor } = parse(fs.readFileSync(filename, 'utf8'), { filename });
  const source = compileScript(descriptor, { id: 'members' }).content;
  const notices = [];
  const component = evaluate(source, {
    vue, '@starpage/api-client': { ApiError, formatApiError: failure => failure.message },
    '../lib/api': { api }, '../stores/session': { useOrgSession: () => session },
    '../stores/toast': { useOrgToast: () => ({ success: text => notices.push(text), error: text => notices.push(text) }) },
    './members/model': model,
  }).default;
  let state;
  const app = renderer.createApp({ ...component, setup(props, context) { state = component.setup(props, context); return () => null; } });
  app.mount({});
  return { state, session, notices, unmount: () => app.unmount() };
}
function apiFixture(rows = [member(1)]) {
  const calls = [];
  const api = { get: async (url, query) => { calls.push({ method: 'GET', url, query }); return url.endsWith('/classes') ? [classGroup()] : clone(rows); }, post: async () => { throw new Error('未配置成员写入'); }, patch: async () => { throw new Error('未配置成员写入'); } };
  return { api, calls };
}
function fillCreate(state, id = 2) { Object.assign(state.form, { name: '测试新增成员 ' + id, phone: phone(id), password: randomUUID(), classIds: ['class-a'] }); }

test('成员读取：班级失败独立恢复，刷新失败保留查询结果，旧响应不覆盖新筛选', async t => {
  const old = deferred(); let calls = 0, memberFailure = false, classFailure = true;
  const page = mount({ get: async url => {
    if (url.endsWith('/classes')) { if (classFailure) throw new Error('班级目录暂时不可读'); return [classGroup()]; }
    if (++calls === 1) return old.promise;
    if (memberFailure) throw new Error('成员暂时不可读');
    return [member(2)];
  } }); t.after(page.unmount);
  await page.state.loadMembers(); old.resolve([member(1)]); await settle();
  assert.equal(page.state.members.value[0].member.id, 'member-2');
  assert.equal(page.state.classesError.value, '班级目录暂时不可读');
  memberFailure = true; await page.state.loadMembers();
  assert.equal(page.state.members.value[0].member.id, 'member-2'); assert.equal(page.state.membersError.value, '成员暂时不可读');
  classFailure = false; await page.state.loadClasses(); assert.equal(page.state.classesLoaded.value, true); assert.equal(page.state.classesError.value, '');
  assert.equal(calls, 3, '班级重试不应再次读取成员');
});
test('成员读取：租户、账号和权限切换清除旧资料，迟到响应及写入不回填', async t => {
  const old = deferred(), write = deferred(); let reads = 0;
  const session = sessionFixture();
  const page = mount({ get: async url => url.endsWith('/classes') ? [classGroup()] : (++reads === 1 ? old.promise : []), post: () => write.promise }, session); t.after(page.unmount);
  session.organization.id = 'other-org'; session.permissions = []; await settle(); old.resolve([member(1)]); await settle();
  assert.equal(page.state.members.value.length, 0); assert.equal(page.state.membersLoading.value, false);
  session.organization.id = 'org-test'; session.permissions = [...permissions]; await settle();
  page.state.openCreate(); fillCreate(page.state); const saving = page.state.createMember(); await settle();
  session.generation++; session.permissions = []; await settle(); write.resolve(member(2)); await saving;
  assert.equal(page.state.members.value.length, 0); assert.equal(page.state.pendingMutation.value, null); assert.equal(page.state.form.password, ''); assert.equal(page.notices.length, 0);
});
test('成员读取：错误租户与教师范围响应拒绝回填，只有实际权限才发请求', async t => {
  const none = apiFixture(); const denied = mount(none.api, sessionFixture([])); t.after(denied.unmount); await settle();
  assert.equal(none.calls.length, 0); await denied.state.createMember(); await denied.state.importMembers(); assert.equal(none.calls.length, 0);
  const teacher = sessionFixture(['members.read']); teacher.admin.role = 'teacher';
  let response = [member(1, { member: { role: 'teacher' } })]; const calls = [];
  const page = mount({ get: async (url, query) => { calls.push({ url, query }); return response; } }, teacher); t.after(page.unmount); await settle();
  assert.match(page.state.membersError.value, /可访问范围/); assert.equal(page.state.members.value.length, 0);
  assert.equal(calls[0].query.role, 'student'); assert.equal(calls.some(call => call.url.endsWith('/classes')), false);
  response = [member(1, { member: { organizationId: 'other-org' } })]; await page.state.loadMembers(); assert.equal(page.state.members.value.length, 0);
  response = [member(1)]; await page.state.loadMembers(); assert.equal(page.state.students.value.length, 1); assert.equal(page.state.canWrite.value, false);
});
test('成员创建：UTF-8密码、家长成对填写、班级校验、提交快照和确认忙碌锁', async t => {
  const fixture = apiFixture([]), pending = deferred(); let writes = 0, body;
  fixture.api.post = (url, input) => { writes++; body = clone(input); return pending.promise; };
  const page = mount(fixture.api); t.after(page.unmount); await settle(); page.state.openCreate(); fillCreate(page.state);
  page.state.form.password = '中'.repeat(7); await page.state.createMember(); assert.equal(writes, 0); assert.match(page.state.createError.value, /8 个字符/);
  page.state.form.password = '中'.repeat(25); await page.state.createMember(); assert.equal(writes, 0); assert.match(page.state.createError.value, /72 字节/);
  page.state.form.password = randomUUID(); page.state.form.guardianName = '测试监护人'; await page.state.createMember(); assert.equal(writes, 0); assert.match(page.state.createError.value, /同时填写/);
  page.state.form.guardianName = ''; page.state.form.classIds = ['foreign']; await page.state.createMember(); assert.equal(writes, 0); assert.match(page.state.createError.value, /所选班级/);
  page.state.form.classIds = ['class-a']; const one = page.state.createMember(); await settle(); await page.state.createMember(); assert.equal(writes, 1);
  const submittedName = body.name; page.state.form.name = '提交后的编辑'; page.state.closeCreate(); assert.equal(page.state.createOpen.value, true);
  assert.match(body.requestKey, /^[\da-f-]{36}$/); pending.resolve(fromInput(body, 2)); await one;
  assert.equal(page.state.createOpen.value, false); assert.equal(page.state.form.password, ''); assert.equal(body.name, submittedName); assert.equal(page.notices.length, 1);
});
test('成员创建：未知结果只查询操作与成员，404或同手机号其他记录不解锁、不重发', async t => {
  const fixture = apiFixture([]); let writes = 0, body, operationFound = false, rows = [];
  fixture.api.get = async url => {
    if (url.endsWith('/classes')) return [classGroup()];
    if (url.includes('/operations/')) { if (!operationFound) throw new ApiError('尚未找到操作记录', 404, 1404); return { requestKey: body.requestKey, kind: 'member.create', resourceId: 'member-2', status: 'succeeded' }; }
    return clone(rows);
  };
  fixture.api.post = async (url, input) => { writes++; body = clone(input); throw new ApiError('提交结果待核对', 503, 1504); };
  const page = mount(fixture.api); t.after(page.unmount); await settle(); page.state.openCreate(); fillCreate(page.state); await page.state.createMember();
  assert.equal(page.state.pendingMutation.value.kind, 'create'); assert.equal(page.state.form.password, ''); assert.equal(page.notices.length, 0);
  rows = [fromInput(body, 3)]; await page.state.reconcileMutation(); assert.ok(page.state.pendingMutation.value);
  operationFound = true; await page.state.reconcileMutation(); assert.ok(page.state.pendingMutation.value); await page.state.createMember(); assert.equal(writes, 1);
  rows = [fromInput(body, 2)]; await page.state.reconcileMutation(); assert.equal(page.state.pendingMutation.value, null); assert.match(page.state.message.value, /已核对/); assert.equal(writes, 1);
});
test('CSV导入：Excel粘贴、逗号引号、重复号码、非法角色和未知/重名班级必须校验', () => {
  const password = randomUUID(), classes = [classGroup(), classGroup('class-b', '星页朗读班')];
  const csv = model.parseMembersCSV(`姓名,手机号,角色,班级名称\n"测试,同学",${phone(1)},student,星页创作班/星页朗读班`, classes, password);
  assert.equal(csv.errors.length, 0); assert.equal(csv.rows[0].input.name, '测试,同学'); assert.equal(csv.rows[0].input.classIds.length, 2);
  assert.equal(model.parseMembersCSV(`姓名\t手机号\t角色\t班级名称\n测试教师\t${phone(2)}\tteacher\tclass-a`, classes, password).rows.length, 1);
  for (const line of [`测试同学,${phone(1)},unknown,`, `测试同学,${phone(1)},student,其他机构班级`, `测试同学,${phone(1)},student,星页创作班\n重复行,${phone(1)},student,`, `"未闭合,${phone(1)},student,`]) {
    assert.ok(model.parseMembersCSV(model.importHeader + '\n' + line, classes, password).errors.length);
  }
  const duplicates = [classGroup(), classGroup('duplicate')];
  assert.match(model.parseMembersCSV(`姓名,手机号,角色\n同学,${phone(1)},student,星页创作班`, duplicates, password).errors[0], /重名/);
  const tooMany = [model.importHeader, ...Array.from({ length: 101 }, (_, index) => `测试学生,${phone(index)},student,`)];
  assert.match(model.parseMembersCSV(tooMany.join('\n'), classes, password).errors[0], /最多导入 100/);
});
test('CSV导入：失败行可修正继续，成功行从重试内容移除，按行独立请求标识', async t => {
  const rows = []; let submitted, writes = 0;
  const fixture = apiFixture(rows);
  fixture.api.post = async (url, input) => { submitted = clone(input); writes++; const created = fromInput(input[0], writes + 1); rows.push(created); return { created: [created], failed: input.length > 1 ? ['第 2 行：手机号已存在'] : [] }; };
  const page = mount(fixture.api); t.after(page.unmount); await settle(); page.state.openImport();
  page.state.importText.value = `${model.importHeader}\n导入同学甲,${phone(2)},student,\n导入同学乙,${phone(3)},teacher,`;
  page.state.importPassword.value = randomUUID(); await page.state.importMembers();
  assert.equal(writes, 1); assert.notEqual(submitted[0].requestKey, submitted[1].requestKey);
  assert.equal(page.state.importText.value.includes('导入同学甲'), false); assert.equal(page.state.importText.value.includes('导入同学乙'), true);
  assert.equal(page.state.importPassword.value, ''); assert.equal(page.state.importOpen.value, true); assert.match(page.state.importSummary.value, /仅保留 1 行失败/);
  page.state.importPassword.value = randomUUID(); await page.state.importMembers(); assert.equal(writes, 2); assert.equal(submitted.length, 1); assert.equal(page.state.importOpen.value, false);
});
test('CSV导入：连接丢失后逐行查询操作，部分确认继续锁定，不能重复导入', async t => {
  const rows = []; let body, writes = 0, confirmed = 1;
  const page = mount({ get: async url => {
    if (url.endsWith('/classes')) return [classGroup()];
    if (url.includes('/operations/')) { const index = body.findIndex(input => url.endsWith(input.requestKey)); if (index >= confirmed) throw new ApiError('操作未找到', 404, 1404); return { requestKey: body[index].requestKey, kind: 'member.create', resourceId: 'member-' + (index + 2), status: 'succeeded' }; }
    return clone(rows);
  }, post: async (url, input) => { writes++; body = clone(input); rows.push(...body.map((input, index) => fromInput(input, index + 2))); throw new TypeError('连接中断'); } }); t.after(page.unmount); await settle();
  page.state.importText.value = `${model.importHeader}\n导入甲,${phone(2)},student,\n导入乙,${phone(3)},student,`; page.state.importPassword.value = randomUUID(); await page.state.importMembers();
  await page.state.reconcileMutation(); assert.equal(page.state.pendingMutation.value.verified.length, 1); assert.match(page.state.checkMessage.value, /1 \/ 2/);
  await page.state.importMembers(); assert.equal(writes, 1); confirmed = 2; await page.state.reconcileMutation(); assert.equal(page.state.pendingMutation.value, null); assert.equal(page.state.importText.value, model.importHeader);
});
test('账号启停：确认互斥、原状态提交校验、冲突后不写入，未知结果查询核对', async t => {
  let rows = [member(1)], writes = 0, body; const pending = deferred();
  const page = mount({ get: async url => url.endsWith('/classes') ? [classGroup()] : url.includes('/member-commands/') ? member(1, {member: {status: body.status}}) : clone(rows), patch: (url, input) => { writes++; body = clone(input); return pending.promise; } }); t.after(page.unmount); await settle();
  page.state.openStatus(page.state.members.value[0]); const first = page.state.confirmStatus(); await settle(); await page.state.confirmStatus(); page.state.closeStatus();
  assert.equal(writes, 1); assert.equal(page.state.statusOpen.value, true); assert.equal(body.expectedStatus, 'active'); assert.match(body.requestKey, /^[\da-f-]{36}$/);
  rows = [member(1, { member: { status: 'disabled' } })]; pending.reject(new ApiError('结果尚未确认', 503, 1504)); await first;
  assert.equal(page.state.pendingMutation.value.kind, 'status'); await page.state.reconcileMutation(); assert.equal(page.state.pendingMutation.value, null); assert.equal(page.state.statusOpen.value, false);
  page.state.openStatus(page.state.members.value[0]); rows = [member(1)]; await page.state.confirmStatus(); assert.equal(writes, 1); assert.match(page.state.statusError.value, /状态已变化/);
});
test('家长维护：原字段提交、禁止并发、失败保留编辑且查询不会串入其他成员详情', async t => {
  let rows = [member(1), member(2)], body, writes = 0; const pending = deferred();
  const page = mount({ get: async url => url.endsWith('/classes') ? [classGroup()] : url.includes('/member-commands/') ? member(1, {member: {...body}}) : clone(rows), patch: (url, input) => { body = clone(input); writes++; return pending.promise; } }); t.after(page.unmount); await settle();
  page.state.openDetail(page.state.members.value[0]); Object.assign(page.state.guardianForm, { guardianName: '测试监护人', guardianPhone: phone(8), guardianRelation: 'guardian' });
  const save = page.state.saveGuardian(); await settle(); await page.state.saveGuardian(); page.state.openDetail(page.state.members.value.find(row => row.member.id === 'member-2')); page.state.closeDetail();
  assert.equal(writes, 1); assert.equal(page.state.detail.value.member.id, 'member-1'); assert.equal(page.state.detailOpen.value, true);
  assert.equal(body.expectedGuardian.guardianName, ''); assert.equal(body.expectedGuardian.guardianRelation, '');
  pending.reject(new ApiError('无法确认保存结果', 503, 1504)); await save; assert.equal(page.state.guardianForm.guardianName, '测试监护人'); assert.equal(page.state.pendingMutation.value.kind, 'guardian');
  rows = [member(1, { member: { ...body } }), member(2)]; await page.state.reconcileMutation(); assert.equal(page.state.pendingMutation.value, null); assert.equal(page.state.detail.value.member.guardianName, '测试监护人');
});
test('家长维护：未知结果核对不覆盖后来打开的其他学生表单', async t => {
  let rows = [member(1), member(2)], body;
  const page = mount({ get: async url => url.endsWith('/classes') ? [classGroup()] : url.includes('/member-commands/') ? member(1, {member: {...body}}) : clone(rows), patch: async (url, input) => { body = clone(input); throw new ApiError('结果待核对', 503, 1504); } }); t.after(page.unmount); await settle();
  page.state.openDetail(page.state.members.value[0]); Object.assign(page.state.guardianForm, { guardianName: '测试甲家长', guardianPhone: phone(8), guardianRelation: 'parent' }); await page.state.saveGuardian();
  page.state.closeDetail(); page.state.openDetail(page.state.members.value.find(row => row.member.id === 'member-2')); rows = [member(1, { member: { ...body } }), member(2)]; await page.state.reconcileMutation();
  assert.equal(page.state.detail.value.member.id, 'member-2'); assert.equal(page.state.guardianForm.guardianName, ''); assert.equal(page.state.pendingMutation.value, null);
});
test('成员原结果：当前状态相同也不能替代原回执，后续状态变化不阻止核对原操作', async t => {
  let rows = [member(1)], writes = 0, body, receipt = false;
  const page = mount({ get: async url => {
    if (url.endsWith('/classes')) return [classGroup()];
    if (url.includes('/member-commands/')) { if (!receipt) throw new ApiError('原请求未找到', 404, 1404); return member(1, {member: {status: body.status}}); }
    return clone(rows);
  }, patch: async (url, input) => { writes++; body = clone(input); throw new ApiError('结果未确认', 503, 1504); } }); t.after(page.unmount); await settle();
  page.state.openStatus(page.state.members.value[0]); await page.state.confirmStatus();
  rows = [member(1, {member: {status: 'disabled'}})]; await page.state.reconcileMutation();
  assert.ok(page.state.pendingMutation.value); await page.state.confirmStatus(); assert.equal(writes, 1);
  receipt = true; rows = [member(1)]; await page.state.reconcileMutation();
  assert.equal(page.state.pendingMutation.value, null); assert.equal(page.state.members.value[0].member.status, 'active'); assert.match(page.state.message.value, /后续变更/); assert.equal(writes, 1);
});
test('家长维护：服务端原值冲突保留编辑，当前资料更新可重新读取，无写权限或教师成员不能保存', async t => {
  let rows = [member(1)], writes = 0;
  const fixture = apiFixture(); fixture.api.get = async url => url.endsWith('/classes') ? [classGroup()] : clone(rows); fixture.api.patch = async () => { writes++; throw new ApiError('家长原值冲突', 409, 1409); };
  const page = mount(fixture.api); t.after(page.unmount); await settle(); page.state.openDetail(page.state.members.value[0]); Object.assign(page.state.guardianForm, { guardianName: '本次编辑', guardianPhone: phone(8), guardianRelation: 'parent' });
  await page.state.saveGuardian(); assert.equal(page.state.pendingMutation.value, null); assert.equal(page.state.guardianForm.guardianName, '本次编辑'); assert.equal(writes, 1);
  rows = [member(1, { member: { guardianName: '其他管理员编辑', guardianPhone: phone(9), guardianRelation: 'guardian' } })]; await page.state.saveGuardian(); assert.equal(writes, 1); assert.match(page.state.guardianError.value, /已更新/); assert.equal(page.state.guardianForm.guardianName, '本次编辑');
  await page.state.refreshDetail(); assert.equal(page.state.guardianForm.guardianName, '其他管理员编辑');
  page.session.permissions = ['members.read']; await settle(); await page.state.saveGuardian(); assert.equal(writes, 1);
});
test('成员详情和查询：分页按实际匹配名单，离开后迟到详情不回填', async () => {
  let rows = Array.from({ length: 23 }, (_, index) => member(index + 1)); const pending = deferred(); let hold = false;
  const page = mount({ get: async url => url.endsWith('/classes') ? [classGroup()] : hold ? pending.promise : clone(rows) }); await settle();
  assert.equal(page.state.pageCount.value, 2); page.state.page.value = 2; assert.equal(page.state.visibleMembers.value.length, 3);
  rows = [member(23)]; page.state.query.value = '23'; await page.state.loadMembers(); assert.equal(page.state.page.value, 1); assert.equal(page.state.filtered.value, true); assert.equal(page.state.students.value.length, 1);
  page.state.openDetail(page.state.members.value[0]); hold = true; const read = page.state.refreshDetail(); page.unmount(); pending.resolve([member(23)]); await read; assert.equal(page.state.detail.value, null); assert.equal(page.state.form.password, '');
});
