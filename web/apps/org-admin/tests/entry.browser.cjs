const test = require('node:test');
const assert = require('node:assert/strict');
const { randomUUID } = require('node:crypto');
const { openApp } = require('./browser-helper.cjs');

const organization = () => ({ id: 'org-test', name: '测试学校创作中心', code: 'ORG_TEST', status: 'active', brandColor: '#2e6b56', quotaPoints: 20000, usedPoints: 1250 });
const administrator = (role = 'org_admin') => ({ id: 'principal-test', organizationId: 'org-test', displayName: '测试管理者', role, status: 'active' });
const permissions = ['dashboard.read', 'classes.read', 'quota.read', 'works.read', 'learning.export'];
const dashboard = (extra = {}) => ({
  organization: organization(), scope: 'organization', generatedAt: '2026-01-07T00:00:00Z',
  teacherCount: 8, studentCount: 12345, classCount: 23, courseCount: 6, workCount: 215,
  published: 35, activeToday: 18, activeWeek: 65, activeMonth: 108, completionRate: 75.5,
  learningStudents: 20, pointsQuota: 20000, pointsUsed: 1250, recentWorks: [],
  classActivity: Array.from({ length: 23 }, (_, index) => ({ classId: 'class-' + index, userId: 'class-' + index, name: '创作班 ' + (index + 1), studentCount: 30, activeWeek: 15, workCount: 40, totalLessons: 60, completedLessons: 45, submittedAssignments: 18, reviewedAssignments: 12, lastActive: '2026-01-06T00:00:00Z' })), ...extra,
});

test('机构构建：概览字体、四档宽度、键盘、导出失败和权限边界', { timeout: 60000 }, async t => {
  const token = randomUUID();
  const scenario = { allowed: [...permissions], role: 'org_admin', scope: 'organization', error: false, exportError: true, wrongOrganization: false, zeroQuota: false };
  const app = await openApp(t, async (request, url) => {
    if (url.pathname === '/api/org/v1/auth/me') {
      assert.equal(request.headers().authorization, 'Bearer ' + token);
      return { data: { admin: administrator(scenario.role), organization: organization(), permissions: scenario.allowed } };
    }
    if (url.pathname === '/api/v1/public/config') return { data: { environment: 'test' } };
    if (url.pathname === '/api/org/v1/dashboard') return scenario.error ? { status: 503, message: '概览读取失败' } : { data: dashboard({ scope: scenario.scope, organization: scenario.wrongOrganization ? { id: 'other-org' } : organization(), ...(scenario.zeroQuota ? { pointsQuota: 0, pointsUsed: 10 } : {}) }) };
    if (url.pathname === '/api/org/v1/learning/export') return scenario.exportError ? { status: 503, message: '导出文件不可读' } : { status: 200, headers: { 'content-type': 'text/csv', 'content-disposition': 'attachment; filename=learning.csv' }, body: '\ufeff成员,完成课时\n测试学生,3\n' };
    return { status: 404 };
  });
  const { page, context } = app;
  await context.addInitScript(({ token, otherToken }) => {
    localStorage.setItem('starpage.orgAdmin.accessToken', token);
    localStorage.setItem('starpage.admin.accessToken', otherToken);
    localStorage.setItem('starpage.accessToken', otherToken);
  }, { token, otherToken: randomUUID() });
  await page.goto('http://starpage.test/dashboard');
  await page.getByText('12,345', { exact: true }).waitFor();
  assert.equal((await page.locator('body').innerText()).includes('绘本'), false);
  assert.match(await page.locator('.org-overview-metrics strong').first().evaluate(element => getComputedStyle(element).fontVariantNumeric), /lining-nums.*tabular-nums/);
  await app.checkFonts(['.org-page-head h2', '.org-overview-metrics strong']);
  await app.capture('org-dashboard-desktop'); await app.widths('/dashboard'); await app.capture('org-dashboard-mobile');
  await page.getByRole('button', { name: '打开机构导航', exact: true }).click();
  const navigation = page.getByRole('dialog', { name: '机构导航', exact: true });
  await navigation.waitFor(); await app.widths('/dashboard navigation', navigation);
  await page.setViewportSize({ width: 390, height: 900 });
  for (const key of [...Array(9).fill('Tab'), ...Array(9).fill('Shift+Tab')]) {
    await page.keyboard.press(key);
    assert.equal(await page.evaluate(() => document.activeElement.closest('dialog')?.getAttribute('aria-label')), '机构导航');
  }
  await app.capture('org-navigation-mobile');
  await page.keyboard.press('Escape'); await navigation.waitFor({ state: 'hidden' });
  assert.equal(await page.evaluate(() => document.activeElement.getAttribute('aria-label')), '打开机构导航');
  assert.notEqual(await page.evaluate(() => document.body.style.overflow), 'hidden');
  await page.getByRole('button', { name: '打开机构导航', exact: true }).click();
  await navigation.getByRole('link', { name: '机构概览', exact: true }).click();
  await navigation.waitFor({ state: 'hidden' });
  scenario.error = true;
  await page.getByRole('button', { name: '刷新概览', exact: true }).click();
  await page.getByRole('button', { name: '重新读取概览', exact: true }).waitFor();
  assert.equal(await page.getByText('12,345', { exact: true }).count(), 1);
  scenario.error = false;
  await page.getByRole('button', { name: '重新读取概览', exact: true }).click();
  await page.getByRole('button', { name: '重新读取概览', exact: true }).waitFor({ state: 'hidden' });
  await page.getByRole('searchbox', { name: '搜索班级', exact: true }).fill('不存在的班级');
  await page.getByText('没有符合搜索的班级。', { exact: true }).waitFor();
  await page.getByRole('searchbox', { name: '搜索班级', exact: true }).fill('');
  await page.getByRole('button', { name: '下一页', exact: true }).click();
  await page.getByText('创作班 11', { exact: true }).waitFor();
  await page.getByRole('searchbox', { name: '搜索班级', exact: true }).fill('创作班 23');
  await page.getByText('创作班 23', { exact: true }).waitFor();
  assert.equal(await page.getByRole('button', { name: '下一页', exact: true }).count(), 0);
  await page.getByRole('button', { name: '导出学情', exact: true }).click();
  await page.getByText('导出文件不可读', { exact: false }).waitFor();
  scenario.exportError = false;
  const download = page.waitForEvent('download');
  await page.getByRole('button', { name: '重试学情导出', exact: true }).click();
  assert.equal((await download).suggestedFilename(), '机构学情.csv');
  scenario.zeroQuota = true; await page.getByRole('button', { name: '刷新概览', exact: true }).click();
  await page.getByText('未设置', { exact: true }).waitFor();
  await page.getByText('已使用积分超过当前年度额度，请联系机构管理员核对。', { exact: true }).waitFor();
  scenario.wrongOrganization = true; await page.getByRole('button', { name: '刷新概览', exact: true }).click();
  await page.getByText('概览范围与当前机构身份不一致，请重新登录核对。', { exact: false }).waitFor();
  scenario.wrongOrganization = false; scenario.role = 'teacher'; scenario.scope = 'classes'; scenario.allowed = ['dashboard.read'];
  app.requests.length = 0; await page.goto('http://starpage.test/dashboard');
  await page.getByText('统计范围：负责班级的有效师生及作品。', { exact: true }).waitFor();
  assert.equal(await page.getByRole('button', { name: '导出学情', exact: true }).count(), 0);
  assert.equal(await page.getByRole('button', { name: '管理成员', exact: true }).count(), 0);
  assert.equal(app.requests.some(request => request.pathname === '/api/org/v1/members'), false);
  scenario.allowed = []; app.requests.length = 0;
  await page.goto('http://starpage.test/dashboard');
  await page.getByRole('heading', { name: '当前账号没有可访问的机构页面', exact: true }).waitFor();
  assert.equal(new URL(page.url()).pathname, '/access');
  assert.equal(app.requests.some(request => request.pathname === '/api/org/v1/dashboard'), false);
  await app.widths('/access'); await app.capture('org-access-mobile');
  app.finish();
});

test('机构构建：登录校验、提交互斥、资料失败恢复与独立登录存储', { timeout: 60000 }, async t => {
  const access = randomUUID(), refresh = randomUUID();
  let writes = 0, holdLogin, releaseLogin, profileError = true, signalLogin;
  const loginStarted = new Promise(resolve => { signalLogin = resolve; });
  t.after(() => releaseLogin?.());
  const app = await openApp(t, async (request, url) => {
    if (url.pathname === '/api/org/v1/auth/login') {
      writes++;
      signalLogin();
      const body = request.postDataJSON();
      assert.equal(body.organizationCode, 'ORG_TEST'); assert.equal(body.username, 'account-test');
      if (holdLogin) await holdLogin;
      return { data: { accessToken: access, refreshToken: refresh, expiresAt: '2026-01-08T00:00:00Z', admin: administrator(), organization: organization() } };
    }
    if (url.pathname === '/api/org/v1/auth/me') return profileError ? { status: 503, message: '机构资料暂时不可读' } : { data: { admin: administrator(), organization: organization(), permissions: ['dashboard.read'] } };
    if (url.pathname === '/api/v1/public/config') return { data: { environment: 'test' } };
    if (url.pathname === '/api/org/v1/dashboard') return { data: dashboard() };
    return { status: 404 };
  });
  const { page } = app;
  await page.goto('http://starpage.test/login?redirect=//outside.invalid');
  await page.getByRole('heading', { name: '进入机构空间', exact: true }).waitFor();
  for (const name of ['学校编码', '管理员账号 / 教师手机号', '密码']) assert.equal(await page.getByLabel(name, { exact: true }).inputValue(), '');
  await app.checkFonts(['.org-login-form h1']); await app.capture('org-login-desktop'); await app.widths('/login'); await app.capture('org-login-mobile');
  await page.getByRole('button', { name: '进入学校工作台', exact: true }).click();
  await page.getByRole('alert').waitFor(); assert.equal(writes, 0);
  await page.getByLabel('学校编码', { exact: true }).fill('ORG_TEST');
  await page.getByLabel('管理员账号 / 教师手机号', { exact: true }).fill('account-test');
  await page.getByLabel('密码', { exact: true }).fill(randomUUID());
  await page.getByRole('button', { name: '显示密码', exact: true }).click();
  assert.equal(await page.getByLabel('密码', { exact: true }).getAttribute('type'), 'text');
  assert.equal(writes, 0);
  holdLogin = new Promise(resolve => { releaseLogin = resolve; });
  await page.getByRole('button', { name: '进入学校工作台', exact: true }).click();
  await loginStarted;
  await page.getByRole('button', { name: '正在验证机构…', exact: true }).waitFor();
  assert.equal(await page.getByLabel('学校编码', { exact: true }).isDisabled(), true);
  await page.locator('form').evaluate(form => form.requestSubmit()); assert.equal(writes, 1);
  releaseLogin(); holdLogin = null;
  await page.getByRole('heading', { name: '机构登录暂未恢复', exact: true }).waitFor();
  assert.equal(new URL(page.url()).pathname, '/session');
  assert.equal(await page.evaluate(() => localStorage.getItem('starpage.orgAdmin.accessToken')), access);
  assert.equal(await page.evaluate(() => localStorage.getItem('starpage.admin.accessToken')), null);
  assert.equal(app.requests.some(request => request.pathname === '/api/org/v1/dashboard'), false);
  await app.widths('/session'); await app.capture('org-session-mobile');
  profileError = false;
  await page.getByRole('button', { name: '重试机构资料', exact: true }).click();
  await page.getByText('12,345', { exact: true }).waitFor();
  assert.equal(new URL(page.url()).pathname, '/dashboard'); assert.equal(writes, 1);
  app.finish();
});
