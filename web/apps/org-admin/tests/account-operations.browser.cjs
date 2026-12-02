const test = require('node:test');
const assert = require('node:assert/strict');
const { randomUUID } = require('node:crypto');
const { openApp } = require('./browser-helper.cjs');

const copy = value => JSON.parse(JSON.stringify(value));
const permissions = ['dashboard.read', 'quota.read', 'quota.write', 'settings.write', 'audit.read'];
const organization = extra => ({ id: 'org-test', name: '测试星页学校', code: 'ORG_TEST', contact: '测试联系人', phone: '', brandColor: '#2e6b56', status: 'active', quotaPoints: 1000, usedPoints: 100, storageQuotaMb: 4096, minorPolicy: { allowSelfPublish: true, allowVoiceClone: false, allowUpload: true, dailyGenerationLimit: 20 }, createdAt: '2026-01-01T00:00:00Z', updatedAt: '2026-01-01T00:00:00.000000001Z', ...extra });
const administrator = role => ({ id: 'principal-test', organizationId: 'org-test', displayName: '测试机构管理员', role: role || 'org_admin', status: 'active' });
const member = index => ({ userId: `user-${index}`, name: `测试成员 ${index}`, role: index === 2 ? 'teacher' : 'student', balance: index * 10, lifetime: index * 2 });
const quota = extra => ({ organizationId: 'org-test', scope: 'organization', quotaPoints: 1000, usedPoints: 100, remaining: 900, storageQuotaMb: 4096, allocations: Array.from({ length: 25 }, (_, index) => member(index + 1)), ...extra });
const audit = index => ({ id: `audit-${index}`, organizationId: 'org-test', actorId: 'principal-test', actorName: '测试机构管理员', actorType: 'organization', action: 'org.settings.update', resourceType: 'organization', resourceId: 'org-test', summary: `设置回归记录 ${index}`, createdAt: '2026-01-01T01:00:00Z' });
const deferred = () => { let resolve; const promise = new Promise(done => { resolve = done; }); return { promise, resolve }; };

async function checkUI(app, selectors) {
  await app.checkFonts(selectors);
  assert.equal((await app.page.locator('body').innerText()).includes('绘本'), false);
  const invalid = await app.page.locator('.org-quota-page, .org-settings-console, dialog[open]').evaluateAll(roots => roots.flatMap(root => [...root.querySelectorAll('p, label, input, textarea, button, td, th, dt, dd')]).filter(element => {
    if (!element.getClientRects().length || !element.textContent.trim() && !element.matches('input,textarea')) return false;
    return Number.parseFloat(getComputedStyle(element).fontSize) < 14;
  }).map(element => element.className));
  assert.deepEqual(invalid, [], '正文与控件字号低于 14px');
  const numeric = await app.page.locator(selectors.at(-1)).first().evaluate(element => getComputedStyle(element).fontVariantNumeric);
  assert.match(numeric, /lining-nums.*tabular-nums/);
}

test('机构配额构建：四档字体、分页筛选、独立失败、确认忙碌与原请求核对', { timeout: 45000 }, async t => {
  const token = randomUUID(), state = { allowed: [...permissions], role: 'org_admin', failRead: false, unknown: false, receipt: null, commandReads: 0, operationReads: 0, data: quota() };
  const held = deferred(), entered = deferred(); let holdWrite = false, writes = 0, lastInput;
  t.after(() => held.resolve());
  const app = await openApp(t, async (request, url) => {
    if (url.pathname === '/api/org/v1/auth/me') return { data: { admin: administrator(state.role), organization: organization(), permissions: state.allowed } };
    if (url.pathname === '/api/v1/public/config') return { data: { environment: 'test' } };
    if (url.pathname === '/api/org/v1/quota') return state.failRead ? { status: 503, message: '配额暂时不可读' } : { data: copy(state.data) };
    if (url.pathname === '/api/org/v1/quota/allocate') {
      writes++; lastInput = request.postDataJSON(); entered.resolve();
      if (holdWrite) await held.promise;
      if (state.unknown) return { status: 503, code: 1504, message: '分配结果待确认' };
      state.data = quota({
        usedPoints: 110,
        remaining: 890,
        allocations: quota().allocations.map(item => item.userId === 'user-1' ? { ...item, balance: item.balance + lastInput.points, lifetime: item.lifetime + lastInput.points } : item),
      });
      const receipt = {
        schemaVersion: 1, requestKey: lastInput.requestKey, organizationId: 'org-test', actorId: 'principal-test',
        kind: 'quota.allocate', resourceId: 'user-1', userId: 'user-1', points: lastInput.points,
        scope: 'organization', status: 'succeeded', createdAt: '2026-01-01T02:00:00Z',
        memberBalanceAfter: 20, usedPointsAfter: 110, remainingAfter: 890,
      };
      return { data: { quota: copy(state.data), receipt } };
    }
    if (url.pathname.startsWith('/api/org/v1/quota/commands/')) {
      state.commandReads++;
      return state.receipt ? { data: state.receipt } : { status: 404, code: 1404, message: '尚未找到原操作' };
    }
    if (url.pathname.startsWith('/api/org/v1/operations/')) {
      state.operationReads++;
      return { status: 500, message: '配额恢复不得读取通用操作记录' };
    }
    return { status: 404 };
  });
  await app.context.addInitScript(token => localStorage.setItem('starpage.orgAdmin.accessToken', token), token);
  const { page } = app;
  await page.goto('http://starpage.test/quota');
  await page.getByText('测试成员 1', { exact: true }).waitFor();
  await checkUI(app, ['.org-quota-page h2', '.org-quota-big strong']);
  await app.capture('org-quota-desktop'); await app.widths('/quota'); await app.capture('org-quota-mobile');
  await page.getByRole('button', { name: '下一页', exact: true }).click(); await page.getByText('测试成员 25', { exact: true }).waitFor();
  await page.getByRole('searchbox', { name: '搜索成员姓名或编号', exact: true }).fill('测试成员 1');
  assert.equal(await page.getByRole('button', { name: '下一页', exact: true }).count(), 0);
  await page.getByRole('searchbox', { name: '搜索成员姓名或编号', exact: true }).fill('不存在');
  await page.getByRole('heading', { name: '没有符合筛选的成员', exact: true }).waitFor();
  await page.getByRole('button', { name: '清除筛选', exact: true }).click();
  state.failRead = true; await page.getByRole('button', { name: '刷新配额', exact: true }).click();
  await page.getByText('配额读取失败', { exact: true }).waitFor();
  assert.equal(await page.getByRole('button', { name: '向 测试成员 1 分配积分', exact: true }).isDisabled(), true);
  state.failRead = false; await page.getByRole('button', { name: '重新读取配额', exact: true }).click();
  await page.getByRole('button', { name: '向 测试成员 1 分配积分', exact: true }).click();
  const dialog = page.getByRole('dialog', { name: '分配机构积分', exact: true });
  await dialog.waitFor(); await app.widths('/quota allocation', dialog); await app.capture('org-quota-allocation-mobile');
  await dialog.getByLabel('分配积分', { exact: true }).fill('0'); await dialog.getByLabel('分配原因', { exact: true }).fill('课堂奖励');
  await dialog.getByRole('button', { name: '确认分配', exact: true }).click(); await dialog.getByRole('alert').waitFor(); assert.equal(writes, 0);
  await dialog.getByLabel('分配积分', { exact: true }).fill('10'); holdWrite = true;
  await dialog.getByRole('button', { name: '确认分配', exact: true }).click(); await entered.promise;
  assert.equal(await dialog.getByLabel('分配原因', { exact: true }).isDisabled(), true);
  await page.keyboard.press('Escape'); assert.equal(await dialog.isVisible(), true);
  await page.locator('#org-allocate-form').evaluate(form => form.requestSubmit()); assert.equal(writes, 1);
  held.resolve(); holdWrite = false; await dialog.waitFor({ state: 'hidden' });
  assert.equal(lastInput.points, 10); assert.equal(lastInput.reason, '课堂奖励');
  assert.match(lastInput.requestKey, /^[A-Za-z0-9_-]{8,100}$/);
  await page.getByRole('button', { name: '向 测试成员 1 分配积分', exact: true }).click();
  await dialog.getByLabel('分配原因', { exact: true }).fill('待核对奖励'); state.unknown = true;
  await dialog.getByRole('button', { name: '确认分配', exact: true }).click();
  await dialog.getByRole('button', { name: '查询原分配结果', exact: true }).waitFor();
  const unknownKey = lastInput.requestKey;
  await dialog.getByRole('button', { name: '查询原分配结果', exact: true }).click();
  await dialog.getByText(/原积分分配回执当前返回 404/).waitFor();
  await dialog.getByRole('button', { name: '人工结束未知状态', exact: true }).click();
  const manualExit = page.getByRole('dialog', { name: '人工结束未知状态？', exact: true }); await manualExit.waitFor(); await manualExit.getByText('404 不能证明操作没有写入。', { exact: true }).waitFor();
  await app.widths('/quota unknown exit', manualExit); await page.setViewportSize({ width: 1440, height: 900 });
  await manualExit.getByRole('button', { name: '继续核对', exact: true }).click(); await manualExit.waitFor({ state: 'hidden' }); await dialog.getByRole('button', { name: '查询原分配结果', exact: true }).waitFor();
  assert.equal(writes, 2);
  state.receipt = {
    schemaVersion: 1, requestKey: unknownKey, organizationId: 'org-test', actorId: 'principal-test',
    kind: 'quota.allocate', resourceId: 'user-1', userId: 'user-1', points: lastInput.points,
    status: 'succeeded', createdAt: '2026-01-01T02:00:00Z', legacy: true,
  };
  await dialog.getByRole('button', { name: '查询原分配结果', exact: true }).click(); await dialog.waitFor({ state: 'hidden' });
  await page.locator('.org-quota-feedback.success').getByText('旧记录不含当时余额，不按当前余额推断历史。', { exact: false }).waitFor();
  assert.equal(writes, 2);
  assert.equal(state.operationReads, 0, '配额恢复必须使用强类型命令回执入口');
  assert.ok(state.commandReads >= 2, '配额恢复应只通过 quota/commands 查询');
  state.receipt = null;
  await page.getByRole('button', { name: '向 测试成员 1 分配积分', exact: true }).click();
  await dialog.getByLabel('分配原因', { exact: true }).fill('人工结束本地未知分配'); await dialog.getByRole('button', { name: '确认分配', exact: true }).click();
  await dialog.getByRole('button', { name: '查询原分配结果', exact: true }).click(); await dialog.getByText(/原积分分配回执当前返回 404/).waitFor();
  await dialog.getByRole('button', { name: '人工结束未知状态', exact: true }).click(); await manualExit.waitFor();
  const writesBeforeManualExit = writes; await manualExit.getByRole('button', { name: '我已核对，结束本地未知状态', exact: true }).click(); await manualExit.waitFor({ state: 'hidden' });
  assert.equal(writes, writesBeforeManualExit); assert.equal(await dialog.getByRole('button', { name: '确认分配', exact: true }).isEnabled(), true);
  assert.equal(await page.evaluate(() => sessionStorage.getItem('starpage.orgAdmin.pendingQuota:org-test:principal-test')), null);
  state.allowed = ['quota.read']; await page.goto('http://starpage.test/quota'); await page.getByText('当前账号可查看余额，暂无分配权限。', { exact: true }).waitFor();
  assert.equal(await page.getByRole('button', { name: /向 .* 分配积分/ }).count(), 0);
  state.allowed = ['quota.read', 'quota.write']; state.role = 'teacher'; state.data = quota({ scope: 'teacher', usedPoints: 0, remaining: 1000, allocations: [member(1)] });
  await page.goto('http://starpage.test/quota'); await page.getByRole('heading', { name: '班级积分', exact: true }).waitFor();
  await page.getByText('个人课堂积分', { exact: true }).waitFor(); assert.equal(await page.getByRole('combobox', { name: '筛选积分成员角色', exact: true }).count(), 0);
  await app.widths('/quota teacher'); app.finish();
});

test('机构设置构建：三分区字体布局、零值策略、纳秒版本、冲突草稿与未知保存', { timeout: 45000 }, async t => {
  const token = randomUUID(), held = deferred(), entered = deferred(); let holdWrite = false, writes = 0, lastInput;
  const state = { org: organization(), failAudit: true, mode: 'success', allowed: [...permissions] };
  t.after(() => held.resolve());
  const app = await openApp(t, async (request, url) => {
    if (url.pathname === '/api/org/v1/auth/me') return { data: { admin: administrator(), organization: copy(state.org), permissions: state.allowed } };
    if (url.pathname === '/api/v1/public/config') return { data: { environment: 'test' } };
    if (url.pathname === '/api/org/v1/audit') return state.failAudit ? { status: 503, message: '审计暂时不可读' } : { data: Array.from({ length: 25 }, (_, index) => audit(index + 1)) };
    if (url.pathname === '/api/org/v1/settings') {
      writes++; lastInput = request.postDataJSON(); entered.resolve();
      if (holdWrite) await held.promise;
      if (state.mode === 'conflict') { state.org = organization({ contact: '其他管理员修改', updatedAt: '2026-01-01T00:00:00.000000003Z' }); return { status: 409, message: '设置原版本冲突' }; }
      if (state.mode === 'unknown') return { status: 503, code: 1504, message: '设置结果尚未确认' };
      state.org = organization({ ...lastInput, updatedAt: writes === 1 ? '2026-01-01T00:00:00.000000002Z' : '2026-01-01T00:00:00.000000004Z' }); return { data: state.org };
    }
    return { status: 404 };
  });
  await app.context.addInitScript(token => localStorage.setItem('starpage.orgAdmin.accessToken', token), token);
  const { page } = app; await page.goto('http://starpage.test/settings');
  await page.getByLabel('学校名称', { exact: true }).waitFor();
  await checkUI(app, ['.settings-head h2', '.settings-preview dd']);
  assert.equal(await page.getByLabel('学校名称', { exact: true }).inputValue(), '测试星页学校');
  await app.capture('org-settings-desktop'); await app.widths('/settings'); await app.capture('org-settings-mobile');
  await page.getByRole('button', { name: '操作审计', exact: true }).click(); await page.getByRole('button', { name: '重试审计读取', exact: true }).waitFor();
  state.failAudit = false; await page.getByRole('button', { name: '重试审计读取', exact: true }).click(); await page.getByText('设置回归记录 1', { exact: true }).waitFor();
  await app.widths('/settings audit'); await page.getByRole('button', { name: '下一页', exact: true }).click(); await page.getByText('设置回归记录 25', { exact: true }).waitFor();
  await page.getByRole('searchbox', { name: '搜索审计记录', exact: true }).fill('没有记录'); await page.getByText('没有符合搜索的操作记录。', { exact: true }).waitFor();
  await page.getByRole('button', { name: '访问范围', exact: true }).click(); await page.getByText('当前页面权限', { exact: true }).waitFor(); await app.widths('/settings access');
  await page.getByRole('button', { name: '机构设置', exact: true }).click();
  await page.getByLabel('学校名称', { exact: true }).fill(' '); await page.getByRole('button', { name: '保存设置', exact: true }).click(); await page.getByText('学校名称需为 1–80 个字符。', { exact: true }).waitFor(); assert.equal(writes, 0);
  await page.getByLabel('学校名称', { exact: true }).fill('测试学校新名称'); await page.getByLabel('每日生成次数上限', { exact: false }).fill('0');
  await page.getByRole('button', { name: '保存设置', exact: true }).click();
  const dialog = page.getByRole('dialog', { name: '确认保存机构设置', exact: true }); await dialog.waitFor();
  await app.widths('/settings confirmation', dialog); await app.capture('org-settings-confirmation-mobile');
  holdWrite = true; await dialog.getByRole('button', { name: '确认保存', exact: true }).click(); await entered.promise;
  assert.equal(await page.getByLabel('学校名称', { exact: true }).isDisabled(), true); await page.keyboard.press('Escape'); assert.equal(await dialog.isVisible(), true);
  assert.equal(lastInput.expectedUpdatedAt, '2026-01-01T00:00:00.000000001Z'); assert.equal(lastInput.minorPolicy.dailyGenerationLimit, 0);
  held.resolve(); holdWrite = false; await dialog.waitFor({ state: 'hidden' }); await page.getByText('机构设置已保存。', { exact: true }).first().waitFor();
  state.mode = 'conflict'; await page.getByLabel('学校名称', { exact: true }).fill('保留我的草稿'); await page.getByRole('button', { name: '保存设置', exact: true }).click(); await dialog.getByRole('button', { name: '确认保存', exact: true }).click();
  await page.getByRole('heading', { name: '设置已被其他操作修改', exact: true }).waitFor(); assert.equal(await page.getByLabel('学校名称', { exact: true }).inputValue(), '保留我的草稿');
  await page.getByRole('button', { name: '查询当前设置', exact: true }).click(); await page.getByText('其他管理员修改', { exact: true }).waitFor();
  await page.getByRole('button', { name: '保留草稿并使用新版本', exact: true }).click(); assert.equal(await page.getByLabel('学校名称', { exact: true }).inputValue(), '保留我的草稿');
  state.mode = 'unknown'; await page.getByRole('button', { name: '保存设置', exact: true }).click(); await dialog.getByRole('button', { name: '确认保存', exact: true }).click();
  await page.getByRole('heading', { name: '上次保存结果待确认', exact: true }).waitFor(); await page.getByRole('button', { name: '查询当前设置', exact: true }).click();
  await page.getByText('当前版本尚未变化，结果仍待确认。请稍后再次查询。', { exact: true }).waitFor(); assert.equal(writes, 3);
  assert.equal(await page.getByRole('button', { name: '保存设置', exact: true }).isDisabled(), true);
  state.org = organization({ ...lastInput, updatedAt: '2026-01-01T00:00:00.000000004Z' }); await page.getByRole('button', { name: '查询当前设置', exact: true }).click();
  await page.getByText('已确认机构设置保存成功。', { exact: true }).first().waitFor(); assert.equal(writes, 3);
  state.allowed = ['audit.read']; await page.goto('http://starpage.test/settings'); await page.getByText('设置回归记录 1', { exact: true }).waitFor();
  assert.equal(await page.getByRole('button', { name: '保存设置', exact: true }).count(), 0); assert.equal(await page.getByLabel('学校名称', { exact: true }).count(), 0);
  app.finish();
});
