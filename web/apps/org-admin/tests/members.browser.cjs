const test = require('node:test');
const assert = require('node:assert/strict');
const { randomUUID } = require('node:crypto');
const { openApp } = require('./browser-helper.cjs');

const phone = index => '1' + String(7000000000 + index);
const organization = () => ({ id: 'org-test', name: '测试星页学校', code: 'ORG_TEST', status: 'active', brandColor: '#2e6b56' });
const administrator = role => ({ id: 'principal-test', organizationId: 'org-test', displayName: '测试机构管理员', role: role || 'org_admin', status: 'active' });
const classGroup = () => ({ id: 'class-a', organizationId: 'org-test', name: '星页创作班', grade: '三年级', teacherId: 'user-1', courseIds: [] });
const member = (id, extra = {}) => ({
  member: { id: 'member-' + id, organizationId: 'org-test', userId: 'user-' + id, role: 'student', status: 'active', classIds: ['class-a'], createdAt: '2026-01-07T00:00:00Z', ...extra.member },
  user: { id: 'user-' + id, organizationId: 'org-test', nickname: '测试学生 ' + id, phone: phone(id), status: 'active', ...extra.user },
});
const fromInput = (input, id) => member(id, { member: { role: input.role, title: input.title, classIds: input.classIds, guardianName: input.guardianName, guardianPhone: input.guardianPhone, guardianRelation: input.guardianRelation }, user: { nickname: input.name, phone: input.phone } });
const allPermissions = ['members.read', 'members.write', 'classes.read'];

test('机构成员构建：微软雅黑及14px正文、四档宽度、独立失败恢复、创建和CSV导入', { timeout: 60000 }, async t => {
  const token = randomUUID();
  const rows = [member(1, { member: { role: 'teacher', title: '创作课程教师' }, user: { nickname: '测试教师' } }), ...Array.from({ length: 23 }, (_, index) => member(index + 2))];
  const scenario = { classError: true, memberError: false, writes: 0, imports: 0, holdCreate: null, releaseCreate: () => {}, markCreateStarted: () => {} };
  t.after(() => scenario.releaseCreate());
  const app = await openApp(t, async (request, url) => {
    if (url.pathname === '/api/org/v1/auth/me') {
      assert.equal(request.headers().authorization, 'Bearer ' + token);
      return { data: { admin: administrator(), organization: organization(), permissions: allPermissions } };
    }
    if (url.pathname === '/api/v1/public/config') return { data: { environment: 'test' } };
    if (url.pathname === '/api/org/v1/classes') return scenario.classError ? { status: 503, message: '班级目录暂时不可读' } : { data: [classGroup()] };
    if (url.pathname === '/api/org/v1/members' && request.method() === 'GET') {
      if (scenario.memberError) return { status: 503, message: '成员读取暂时失败' };
      const query = (url.searchParams.get('q') || '').toLowerCase(), role = url.searchParams.get('role');
      return { data: rows.filter(row => (!role || role === 'all' || row.member.role === role) && `${row.user.nickname} ${row.user.phone}`.toLowerCase().includes(query)) };
    }
    if (url.pathname === '/api/org/v1/members' && request.method() === 'POST') {
      scenario.writes++; const input = request.postDataJSON();
      assert.match(input.requestKey, /^[\da-f-]{36}$/); assert.ok(input.password.length >= 8); assert.equal(input.role, 'teacher'); assert.equal(input.title, '艺术与创作教师'); assert.deepEqual(input.classIds, ['class-a']);
      scenario.markCreateStarted();
      if (scenario.holdCreate) await scenario.holdCreate;
      const created = fromInput(input, 101); rows.unshift(created); return { data: created };
    }
    if (url.pathname === '/api/org/v1/members/import') {
      scenario.imports++; const inputs = request.postDataJSON(); assert.equal(inputs.length, scenario.imports === 1 ? 2 : 1);
      if (inputs.length > 1) assert.notEqual(inputs[0].requestKey, inputs[1].requestKey);
      const created = fromInput(inputs[0], 102 + scenario.imports); rows.unshift(created);
      return { data: { created: [created], failed: inputs.length > 1 ? ['第 2 行：测试失败行，请检查后重试'] : [] } };
    }
    return { status: 404 };
  });
  const { page, context } = app;
  await context.addInitScript(({ token, otherToken }) => { localStorage.setItem('starpage.orgAdmin.accessToken', token); localStorage.setItem('starpage.admin.accessToken', otherToken); localStorage.setItem('starpage.accessToken', otherToken); }, { token, otherToken: randomUUID() });
  await page.goto('http://starpage.test/members');
  await page.getByRole('button', { name: '查看 测试教师 的成员详情', exact: true }).waitFor();
  await page.getByRole('button', { name: '重新读取班级目录', exact: true }).waitFor();
  assert.equal(await page.getByText('当前机构暂无教师或学生', { exact: true }).count(), 0);
  assert.equal((await page.locator('body').innerText()).includes('绘本'), false);
  for (const selector of ['.org-page-head p:not(.org-eyebrow)', '.org-table td', '.org-member-cell small', '.org-table th', '.org-table-actions button', '.org-stat-strip span']) {
    assert.ok(Number.parseFloat(await page.locator(selector).first().evaluate(element => getComputedStyle(element).fontSize)) >= 14, selector + ' 字号太小');
  }
  await app.checkFonts(['.org-page-head h2', '.org-member-cell strong', '.org-table th']);
  await app.capture('org-members-desktop'); await app.widths('/members'); await app.capture('org-members-mobile');
  const reads = app.requests.filter(request => request.pathname === '/api/org/v1/members').length;
  scenario.classError = false; await page.getByRole('button', { name: '重新读取班级目录', exact: true }).click();
  await page.getByRole('button', { name: '重新读取班级目录', exact: true }).waitFor({ state: 'hidden' });
  assert.equal(app.requests.filter(request => request.pathname === '/api/org/v1/members').length, reads);
  scenario.memberError = true; await page.getByRole('button', { name: '刷新成员', exact: true }).click(); await page.getByRole('button', { name: '重新读取成员', exact: true }).waitFor();
  assert.equal(await page.getByRole('button', { name: '查看 测试教师 的成员详情', exact: true }).count(), 1);
  scenario.memberError = false; await page.getByRole('button', { name: '重新读取成员', exact: true }).click(); await page.getByRole('button', { name: '重新读取成员', exact: true }).waitFor({ state: 'hidden' });
  await page.getByRole('button', { name: '下一页', exact: true }).click(); await page.getByRole('button', { name: '查看 测试学生 24 的成员详情', exact: true }).waitFor();
  await page.getByRole('combobox', { name: '筛选成员角色', exact: true }).selectOption('teacher');
  await page.getByRole('button', { name: '查看 测试教师 的成员详情', exact: true }).waitFor(); assert.equal(await page.getByRole('button', { name: '下一页', exact: true }).count(), 0);
  await page.getByRole('searchbox', { name: '搜索姓名或手机号', exact: true }).fill('不存在的成员'); await page.getByRole('button', { name: '搜索成员', exact: true }).click();
  await page.getByText('没有符合筛选的成员', { exact: true }).waitFor();
  await page.getByRole('searchbox', { name: '搜索姓名或手机号', exact: true }).fill(''); await page.getByRole('button', { name: '搜索成员', exact: true }).click(); await page.getByRole('button', { name: '查看 测试教师 的成员详情', exact: true }).waitFor();
  await page.getByRole('button', { name: '添加成员', exact: true }).click();
  const create = page.getByRole('dialog', { name: '添加机构成员', exact: true }); await create.waitFor();
  assert.equal(await create.getByLabel('初始密码', { exact: true }).inputValue(), ''); assert.equal(await create.getByLabel('初始密码', { exact: true }).getAttribute('type'), 'password');
  await app.widths('/members create', create); await app.capture('org-member-create-mobile');
  await page.setViewportSize({ width: 390, height: 900 });
  for (const key of [...Array(14).fill('Tab'), ...Array(14).fill('Shift+Tab')]) { await page.keyboard.press(key); assert.equal(await page.evaluate(() => document.activeElement.closest('dialog')?.getAttribute('aria-label')), '添加机构成员'); }
  await create.getByRole('button', { name: '创建成员', exact: true }).click(); await create.getByRole('alert').waitFor(); assert.equal(scenario.writes, 0);
  await create.getByLabel('成员角色', { exact: true }).selectOption('teacher'); await create.getByLabel('姓名', { exact: true }).fill('测试新教师'); await create.getByLabel('手机号', { exact: true }).fill(phone(101)); await create.getByLabel('初始密码', { exact: true }).fill(randomUUID()); await create.getByLabel('教师职务', { exact: true }).fill('艺术与创作教师'); await create.getByRole('checkbox', { name: /星页创作班/ }).check();
  await create.getByLabel('初始密码', { exact: true }).fill('中'.repeat(7)); await create.getByRole('button', { name: '创建成员', exact: true }).click();
  await create.getByRole('alert').filter({ hasText: /至少需要 8 个字符/ }).waitFor(); assert.equal(scenario.writes, 0);
  await create.getByLabel('初始密码', { exact: true }).fill('中'.repeat(8));
  const createStarted = new Promise(resolve => { scenario.markCreateStarted = resolve; });
  scenario.holdCreate = new Promise(resolve => { scenario.releaseCreate = resolve; });
  await create.getByRole('button', { name: '创建成员', exact: true }).click(); await create.getByRole('button', { name: '创建中…', exact: true }).waitFor();
  await createStarted;
  assert.equal(await create.getByLabel('姓名', { exact: true }).isDisabled(), true); assert.equal(await create.getByRole('button', { name: '关闭对话框', exact: true }).isDisabled(), true);
  await page.keyboard.press('Escape'); assert.equal(await create.isVisible(), true); await create.locator('form').evaluate(form => form.requestSubmit()); assert.equal(scenario.writes, 1);
  scenario.releaseCreate(); scenario.holdCreate = null; await create.waitFor({ state: 'hidden' }); await page.getByRole('button', { name: '查看 测试新教师 的成员详情', exact: true }).waitFor();
  await page.getByRole('button', { name: '批量导入', exact: true }).click(); const bulk = page.getByRole('dialog', { name: '批量导入成员', exact: true }); await bulk.waitFor();
  await app.widths('/members import', bulk); await app.capture('org-member-import-mobile');
  await bulk.getByLabel('CSV 成员数据', { exact: true }).fill(`姓名,手机号,角色,班级名称\n测试导入学生甲,${phone(103)},student,星页创作班\n测试导入学生乙,${phone(104)},student,`);
  await bulk.getByLabel('导入初始密码', { exact: true }).fill('中'.repeat(7)); await bulk.getByRole('button', { name: '开始导入', exact: true }).click();
  await bulk.getByRole('alert').filter({ hasText: /至少需要 8 个字符/ }).waitFor(); assert.equal(scenario.imports, 0);
  await bulk.getByLabel('导入初始密码', { exact: true }).fill(randomUUID()); await bulk.getByRole('button', { name: '开始导入', exact: true }).click();
  await bulk.getByText('第 2 行：测试失败行，请检查后重试', { exact: true }).waitFor(); assert.equal(scenario.imports, 1);
  const remaining = await bulk.getByLabel('CSV 成员数据', { exact: true }).inputValue(); assert.equal(remaining.includes('测试导入学生甲'), false); assert.equal(remaining.includes('测试导入学生乙'), true); assert.equal(await bulk.getByLabel('导入初始密码', { exact: true }).inputValue(), '');
  await bulk.getByLabel('导入初始密码', { exact: true }).fill(randomUUID()); await bulk.getByRole('button', { name: '开始导入', exact: true }).click(); await bulk.waitFor({ state: 'hidden' }); assert.equal(scenario.imports, 2);
  assert.notEqual(await page.evaluate(() => document.body.style.overflow), 'hidden'); app.finish();
});

test('机构成员构建：未知写入只查询、原值冲突保留、启停确认互斥、教师与权限边界', { timeout: 60000 }, async t => {
  const token = randomUUID(); let rows = [member(2)];
  const scenario = { role: 'org_admin', allowed: [...allPermissions], createdBody: null, createWrites: 0, operationFound: false, statusWrites: 0, guardianWrites: 0, holdStatus: null, releaseStatus: () => {}, markStatusStarted: () => {}, guardianConflict: true, guardianUnknown: false, operations: 0, memberResults: new Map() };
  t.after(() => scenario.releaseStatus());
  const app = await openApp(t, async (request, url) => {
    if (url.pathname === '/api/org/v1/auth/me') return { data: { admin: administrator(scenario.role), organization: organization(), permissions: scenario.allowed } };
    if (url.pathname === '/api/v1/public/config') return { data: { environment: 'test' } };
    if (url.pathname === '/api/org/v1/classes') return { data: [classGroup()] };
    if (url.pathname === '/api/org/v1/members' && request.method() === 'GET') {
      const query = (url.searchParams.get('q') || '').toLowerCase(), role = url.searchParams.get('role');
      return { data: rows.filter(row => (!role || role === 'all' || row.member.role === role) && `${row.user.nickname} ${row.user.phone}`.toLowerCase().includes(query)) };
    }
    if (url.pathname === '/api/org/v1/members' && request.method() === 'POST') {
      scenario.createWrites++; scenario.createdBody = request.postDataJSON(); rows.push(fromInput(scenario.createdBody, 100)); return { status: 503, code: 1504, message: '成员创建提交结果待核对' };
    }
    if (url.pathname.startsWith('/api/org/v1/operations/')) {
      scenario.operations++; return scenario.operationFound ? { data: { requestKey: scenario.createdBody.requestKey, kind: 'member.create', resourceId: 'member-100', status: 'succeeded' } } : { status: 404, message: '尚未查到操作记录' };
    }
    if (url.pathname.startsWith('/api/org/v1/member-commands/')) {
      const key = url.pathname.split('/').pop();
      return scenario.memberResults.has(key) ? {data: scenario.memberResults.get(key)} : {status: 404, message: '原成员操作未找到'};
    }
    if (url.pathname === '/api/org/v1/members/member-2/status') {
      scenario.statusWrites++; const input = request.postDataJSON(); assert.equal(input.expectedStatus, 'active'); assert.equal(input.status, 'disabled'); assert.match(input.requestKey, /^[\da-f-]{36}$/);
      scenario.markStatusStarted();
      if (scenario.holdStatus) await scenario.holdStatus;
      rows = rows.map(row => row.member.id === 'member-2' ? { ...row, member: { ...row.member, status: input.status } } : row);
      scenario.memberResults.set(input.requestKey, JSON.parse(JSON.stringify(rows.find(row => row.member.id === 'member-2'))));
      return { status: 503, code: 1504, message: '账号状态提交结果待核对' };
    }
    if (url.pathname === '/api/org/v1/members/member-2/guardian') {
      scenario.guardianWrites++; const input = request.postDataJSON(); assert.equal(input.expectedGuardian.guardianName, ''); assert.equal(input.guardianName, '测试家长'); assert.match(input.requestKey, /^[\da-f-]{36}$/);
      if (scenario.guardianConflict) return { status: 409, message: '家长原值已变化，请核对' };
      rows = rows.map(row => row.member.id === 'member-2' ? { ...row, member: { ...row.member, guardianName: input.guardianName, guardianPhone: input.guardianPhone, guardianRelation: input.guardianRelation } } : row);
      scenario.memberResults.set(input.requestKey, JSON.parse(JSON.stringify(rows.find(row => row.member.id === 'member-2'))));
      return scenario.guardianUnknown ? { status: 503, code: 1504, message: '家长保存结果待核对' } : { data: rows.find(row => row.member.id === 'member-2') };
    }
    return { status: 404 };
  });
  const { page, context } = app;
  await context.addInitScript(token => localStorage.setItem('starpage.orgAdmin.accessToken', token), token);
  await page.goto('http://starpage.test/members'); await page.getByRole('button', { name: '查看 测试学生 2 的成员详情', exact: true }).waitFor();
  await page.getByRole('button', { name: '添加成员', exact: true }).click(); const create = page.getByRole('dialog', { name: '添加机构成员', exact: true });
  await create.getByLabel('姓名', { exact: true }).fill('测试待核对学生'); await create.getByLabel('手机号', { exact: true }).fill(phone(100)); await create.getByLabel('初始密码', { exact: true }).fill(randomUUID()); await create.getByRole('button', { name: '创建成员', exact: true }).click();
  await create.getByRole('button', { name: '查询成员记录核对', exact: true }).waitFor(); assert.equal(scenario.createWrites, 1); assert.equal(await create.getByLabel('初始密码', { exact: true }).inputValue(), '');
  await create.getByRole('button', { name: '查询成员记录核对', exact: true }).click(); await create.getByRole('button', { name: '查询成员记录核对', exact: true }).waitFor({ state: 'visible' }); assert.equal(await create.getByRole('button', { name: '创建成员', exact: true }).count(), 0);
  await create.getByRole('button', { name: '关闭', exact: true }).click(); await create.waitFor({ state: 'hidden' });
  const unresolved = page.getByRole('alert', { name: '待核对的成员变更', exact: true }); await unresolved.waitFor(); assert.equal(await page.getByRole('button', { name: '添加成员', exact: true }).isDisabled(), true);
  scenario.operationFound = true; await unresolved.getByRole('button', { name: '查询成员记录核对', exact: true }).click(); await unresolved.waitFor({ state: 'hidden' }); assert.equal(scenario.createWrites, 1); assert.ok(scenario.operations >= 2);
  await page.getByRole('button', { name: '查看 测试学生 2 的成员详情', exact: true }).click(); const detail = page.getByRole('dialog', { name: '测试学生 2', exact: true }); await detail.waitFor();
  await app.widths('/members detail', detail); await app.checkFonts(['.org-members-dialog .org-member-profile h3', '#org-member-guardian .org-field > span']); await app.capture('org-member-detail-mobile');
  await detail.getByLabel('家长姓名', { exact: true }).fill('测试家长'); await detail.getByLabel('家长手机号', { exact: true }).fill(phone(200)); await detail.getByLabel('关系', { exact: true }).selectOption('guardian'); await detail.getByRole('button', { name: '保存家长信息', exact: true }).click();
  await detail.getByText('家长原值已变化，请核对', { exact: true }).waitFor(); assert.equal(await detail.getByLabel('家长姓名', { exact: true }).inputValue(), '测试家长'); assert.equal(scenario.guardianWrites, 1);
  scenario.guardianConflict = false; scenario.guardianUnknown = true; await detail.getByRole('button', { name: '保存家长信息', exact: true }).click(); await detail.getByRole('button', { name: '查询成员记录核对', exact: true }).waitFor();
  await detail.getByRole('button', { name: '查询成员记录核对', exact: true }).click(); await detail.getByRole('button', { name: '保存家长信息', exact: true }).waitFor(); assert.equal(scenario.guardianWrites, 2);
  await detail.getByRole('button', { name: '关闭', exact: true }).click(); await detail.waitFor({ state: 'hidden' });
  await page.getByRole('button', { name: '停用 测试学生 2 的机构账号', exact: true }).click(); const status = page.getByRole('dialog', { name: '确认停用成员账号', exact: true }); await status.waitFor();
  await app.widths('/members status', status); await app.capture('org-member-status-mobile');
  const statusStarted = new Promise(resolve => { scenario.markStatusStarted = resolve; });
  scenario.holdStatus = new Promise(resolve => { scenario.releaseStatus = resolve; });
  await status.getByRole('button', { name: '确认停用', exact: true }).click(); await status.getByRole('button', { name: '正在更新…', exact: true }).waitFor();
  await statusStarted;
  assert.equal(await status.getByRole('button', { name: '取消', exact: true }).isDisabled(), true); await page.keyboard.press('Escape'); assert.equal(await status.isVisible(), true);
  scenario.releaseStatus(); scenario.holdStatus = null; await status.getByRole('button', { name: '查询成员记录核对', exact: true }).waitFor(); await status.getByRole('button', { name: '查询成员记录核对', exact: true }).click(); await status.waitFor({ state: 'hidden' }); assert.equal(scenario.statusWrites, 1);
  await page.getByRole('button', { name: '恢复 测试学生 2 的机构账号', exact: true }).waitFor();
  scenario.role = 'teacher'; scenario.allowed = ['members.read', 'classes.read']; rows = [member(2)]; app.requests.length = 0; await page.goto('http://starpage.test/members');
  await page.getByRole('heading', { name: '我的班级学生', exact: true }).waitFor(); await page.getByRole('button', { name: '查看 测试学生 2 的成员详情', exact: true }).waitFor();
  assert.equal(await page.getByRole('button', { name: '添加成员', exact: true }).count(), 0); assert.equal(await page.getByRole('button', { name: '批量导入', exact: true }).count(), 0); assert.equal(await page.getByRole('combobox', { name: '筛选成员角色', exact: true }).count(), 0);
  await page.getByRole('button', { name: '查看 测试学生 2 的成员详情', exact: true }).click(); await detail.waitFor(); assert.equal(await detail.getByRole('button', { name: '保存家长信息', exact: true }).count(), 0); await detail.getByRole('button', { name: '关闭', exact: true }).click();
  assert.equal(app.requests.some(request => request.method !== 'GET'), false);
  scenario.allowed = []; app.requests.length = 0; await page.goto('http://starpage.test/members'); await page.getByRole('heading', { name: '当前账号没有可访问的机构页面', exact: true }).waitFor(); assert.equal(app.requests.some(request => request.pathname === '/api/org/v1/members'), false);
  app.finish();
});
