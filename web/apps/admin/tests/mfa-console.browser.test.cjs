const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs/promises');
const path = require('node:path');
const { randomUUID, randomBytes } = require('node:crypto');
const { chromium } = require('playwright-core');

async function browserExecutable() {
  const candidates = [process.env.STARPAGE_BROWSER_EXECUTABLE];
  if (process.platform === 'win32') {
    candidates.push(path.join(process.env.ProgramFiles || 'C:/Program Files', 'Google/Chrome/Application/chrome.exe'));
    candidates.push(path.join(process.env['ProgramFiles(x86)'] || 'C:/Program Files (x86)', 'Microsoft/Edge/Application/msedge.exe'));
  } else if (process.platform === 'darwin') candidates.push('/Applications/Google Chrome.app/Contents/MacOS/Google Chrome');
  else candidates.push('/usr/bin/chromium', '/usr/bin/google-chrome');
  for (const candidate of candidates.filter(Boolean)) if (await fs.access(candidate).then(() => true, () => false)) return candidate;
  throw new Error('未找到浏览器，请设置 STARPAGE_BROWSER_EXECUTABLE。');
}
const setupFixture = () => ({ enrollmentId: randomUUID(), token: randomUUID(), secret: [...randomBytes(32)].map(value => 'ABCDEFGHIJKLMNOPQRSTUVWXYZ234567'[value % 32]).join(''), account: 'fixture-admin', issuer: '星页', expiresAt: new Date(Date.now() + 600000).toISOString() });
const profile = () => ({ id: 'fixture-admin', username: 'fixture-admin', displayName: '测试管理员', role: 'reviewer', status: 'active', permissions: ['reviews.read'] });
const sessionFixture = () => ({ accessToken: randomUUID(), refreshToken: randomUUID(), admin: profile(), permissions: ['reviews.read'], expiresAt: new Date(Date.now() + 600000).toISOString() });

async function fixture(t, handle, options = {}) {
  const browser = await chromium.launch({ executablePath: await browserExecutable(), headless: true }); t.after(() => browser.close());
  const context = await browser.newContext({ viewport: { width: options.width || 1440, height: 960 }, locale: 'zh-CN' });
  const page = await context.newPage(); page.setDefaultTimeout(10000);
  const errors = [], requests = [], dist = path.resolve(__dirname, '../dist');
  page.on('pageerror', error => errors.push(error.message));
  await context.route('**/*', async route => {
    const request = route.request(), url = new URL(request.url());
    if (url.origin !== 'http://starpage.test') return route.abort();
    if (url.pathname.startsWith('/api/')) {
      const record = { path: url.pathname, method: request.method(), body: request.method() === 'POST' ? request.postDataJSON() : null, authorization: request.headers().authorization };
      requests.push(record);
      let result = await handle(record);
      if (!result && url.pathname === '/api/admin/v1/auth/me') result = { data: profile() };
      if (!result && url.pathname === '/api/v1/public/config') result = { data: { environment: 'test' } };
      if (!result && url.pathname === '/api/admin/v1/reviews') result = { data: [] };
      const status = result?.status || (result ? 200 : 404);
      return route.fulfill({ status, contentType: 'application/json', body: JSON.stringify(status === 200 ? { code: 0, data: result.data, message: 'ok', requestId: 'mfa-browser-fixture' } : { code: result?.code || 1004, message: result?.message || '测试请求失败', requestId: 'mfa-browser-fixture' }) });
    }
    const asset = path.resolve(dist, url.pathname.startsWith('/assets/') ? url.pathname.slice(1) : 'index.html');
    if (!asset.startsWith(dist + path.sep)) return route.abort();
    return route.fulfill({ status: 200, body: await fs.readFile(asset), contentType: asset.endsWith('.js') ? 'text/javascript' : asset.endsWith('.css') ? 'text/css' : 'text/html' });
  });
  if (options.session) await page.addInitScript(value => { localStorage.setItem('starpage.admin.accessToken', value.accessToken); localStorage.setItem('starpage.admin.refreshToken', value.refreshToken); }, options.session);
  const screenshot = async name => {
    if (!process.env.STARPAGE_BROWSER_OUTPUT) return;
    await fs.mkdir(process.env.STARPAGE_BROWSER_OUTPUT, { recursive: true });
    await page.locator('input[autocomplete="current-password"], input[autocomplete="one-time-code"]').evaluateAll(inputs => inputs.forEach(input => { input.value = ''; }));
    const secretLabels = page.locator('.admin-mfa-secret code');
    const originalLabels = await secretLabels.evaluateAll(labels => labels.map(label => { const original = label.textContent || ''; label.textContent = 'X'.repeat(original.length); return original; }));
    try { await page.screenshot({ path: path.join(process.env.STARPAGE_BROWSER_OUTPUT, `${name}.png`), fullPage: true }); }
    finally { await secretLabels.evaluateAll((labels, originals) => labels.forEach((label, index) => { label.textContent = originals[index] || ''; }), originalLabels); }
  };
  const noBindingStorage = async setups => {
    const stored = await page.evaluate(() => JSON.stringify({ local: { ...localStorage }, session: { ...sessionStorage } }));
    for (const setup of setups) { assert.equal(stored.includes(setup.secret), false); assert.equal(stored.includes(setup.token), false); }
  };
  const widths = async () => { for (const width of [1440, 768, 390]) { await page.setViewportSize({ width, height: 960 }); assert.equal(await page.evaluate(() => document.documentElement.scrollWidth), width); } };
  return { page, context, requests, errors, screenshot, noBindingStorage, widths };
}
async function enterLogin(page) {
  await page.getByLabel('管理员账号', { exact: true }).fill('fixture-admin');
  await page.getByLabel('密码', { exact: true }).fill(randomUUID());
  await page.getByRole('button', { name: '进入平台后台', exact: true }).click();
}
async function beginSecurity(page) {
  await page.getByRole('button', { name: '更换验证器设备', exact: true }).click();
  await page.getByLabel('当前管理员密码').fill(randomUUID());
  await page.getByLabel('当前验证器的动态验证码').fill('0'.repeat(6));
  await page.getByRole('button', { name: '验证并开始绑定', exact: true }).click();
}

test('动态验证器登录：受限绑定、未确认查询、新验证码及本人路由', { timeout: 60000 }, async t => {
  const setup = setupFixture(), ordinary = sessionFixture(); let loginCalls = 0, confirms = 0;
  const ui = await fixture(t, record => {
    if (record.path === '/api/admin/v1/auth/login') { loginCalls++; return { data: loginCalls === 1 ? { mfaSetup: setup } : ordinary }; }
    if (record.path.endsWith('/confirm')) { confirms++; return { status: 503, code: 1504, message: '绑定结果未确认' }; }
    if (record.path.endsWith(`/enrollments/${setup.enrollmentId}`)) return { data: { enabled: true, required: true, needsMigration: false, enrollmentId: setup.enrollmentId, enrollmentStatus: 'consumed' } };
    if (record.path === '/api/admin/v1/auth/mfa/status') return { data: { enabled: true, required: true, needsMigration: false, enrolledAt: new Date().toISOString() } };
  });
  await ui.page.goto('http://starpage.test/login?redirect=%2Fsecurity'); await enterLogin(ui.page);
  await ui.page.getByRole('heading', { name: '绑定动态验证器', exact: true }).waitFor();
  assert.equal(await ui.page.evaluate(() => localStorage.getItem('starpage.admin.accessToken')), null);
  await ui.noBindingStorage([setup]); await ui.widths(); await ui.screenshot('admin-mfa-binding-mobile');
  await ui.page.getByLabel('新验证器的动态验证码').fill('0'.repeat(6));
  await ui.page.getByRole('button', { name: '确认绑定', exact: true }).click();
  await ui.page.getByRole('button', { name: '查询绑定状态', exact: true }).waitFor();
  assert.equal(confirms, 1); await ui.page.getByRole('button', { name: '查询绑定状态', exact: true }).click();
  await ui.page.getByText('动态验证器已绑定。等待验证码更新后，使用新的动态验证码登录。', { exact: true }).waitFor();
  await ui.noBindingStorage([setup]); assert.equal(confirms, 1);
  await ui.page.getByLabel('管理员账号', { exact: true }).fill('fixture-admin'); await ui.page.getByLabel('密码', { exact: true }).fill(randomUUID());
  await ui.page.getByLabel(/^动态验证码/).fill('1'.repeat(6)); await ui.page.getByRole('button', { name: '进入平台后台', exact: true }).click();
  await ui.page.waitForURL('**/security'); await ui.page.getByRole('heading', { name: '本人账号安全', level: 2, exact: true }).waitFor();
  assert.equal(await ui.page.getByRole('link', { name: '管理员账号', exact: true }).count(), 0);
  await ui.noBindingStorage([setup]);
  const enrollmentRequests = ui.requests.filter(record => record.path.includes('/enrollments/'));
  assert.equal(enrollmentRequests.length, 2); assert.equal(enrollmentRequests.every(record => record.authorization === `Bearer ${setup.token}`), true);
  assert.equal(ui.requests.some(record => record.path.endsWith('/refresh')), false); assert.deepEqual(ui.errors, []);
});

test('绑定核对：错ID不能确认，pending不自动重发，显式重试使用新请求标识', { timeout: 60000 }, async t => {
  const setup = setupFixture(), keys = []; let queries = 0;
  const ui = await fixture(t, record => {
    if (record.path === '/api/admin/v1/auth/login') return { data: { mfaSetup: setup } };
    if (record.path.endsWith('/confirm')) { keys.push(record.body.requestKey); return keys.length === 1 ? { status: 503, code: 1504 } : { data: { enabled: true, enrollmentId: setup.enrollmentId, enrollmentStatus: 'consumed' } }; }
    if (record.path.endsWith(`/enrollments/${setup.enrollmentId}`)) { queries++; return { data: { enabled: queries === 1, enrollmentId: queries === 1 ? randomUUID() : setup.enrollmentId, enrollmentStatus: queries === 1 ? 'consumed' : 'pending' } }; }
  }, { width: 390 });
  await ui.page.goto('http://starpage.test/login'); await enterLogin(ui.page);
  await ui.page.getByLabel('新验证器的动态验证码').fill('0'.repeat(6)); await ui.page.getByRole('button', { name: '确认绑定', exact: true }).click();
  await ui.page.getByRole('button', { name: '查询绑定状态', exact: true }).click();
  await ui.page.getByText('绑定状态与当前操作不一致，请重新查询。', { exact: true }).waitFor();
  assert.equal(keys.length, 1); await ui.page.getByRole('button', { name: '查询绑定状态', exact: true }).click();
  await ui.page.getByText('绑定尚未完成，请输入验证器的下一次验证码，再明确确认绑定。', { exact: true }).waitFor();
  assert.equal(keys.length, 1); await ui.page.getByLabel('新验证器的动态验证码').fill('1'.repeat(6)); await ui.page.getByRole('button', { name: '确认绑定', exact: true }).click();
  await ui.page.getByRole('heading', { name: '管理员登录', exact: true }).waitFor();
  assert.equal(keys.length, 2); assert.notEqual(keys[0], keys[1]); await ui.noBindingStorage([setup]); assert.deepEqual(ui.errors, []);
});

test('绑定失败：401保留绑定，GET核对后显式重试，第五次429取消', { timeout: 60000 }, async t => {
  const setup = setupFixture(), keys = []; let failures = 0, reads = 0;
  const ui = await fixture(t, record => {
    if (record.path === '/api/admin/v1/auth/login') return { data: { mfaSetup: setup } };
    if (record.path.endsWith('/confirm')) { failures++; keys.push(record.body.requestKey); return { status: failures < 5 ? 401 : 429, code: 1002, message: failures < 5 ? '动态验证码不正确、已使用或已过期' : '验证失败次数过多，绑定已取消，请重新登录' }; }
    if (record.path.endsWith(`/enrollments/${setup.enrollmentId}`)) { reads++; return { data: { enabled: false, enrollmentId: setup.enrollmentId, enrollmentStatus: failures < 5 ? 'pending' : 'canceled' } }; }
  }, { width: 390 });
  await ui.page.goto('http://starpage.test/login'); await enterLogin(ui.page);
  for (let attempt = 1; attempt <= 5; attempt++) {
    await ui.page.getByLabel('新验证器的动态验证码').fill(String(attempt).repeat(6)); await ui.page.getByRole('button', { name: '确认绑定', exact: true }).click();
    await ui.page.getByRole('button', { name: '查询绑定状态', exact: true }).waitFor();
    assert.equal(failures, attempt); assert.equal(await ui.page.getByLabel('新验证器的动态验证码').inputValue(), ''); await ui.noBindingStorage([setup]);
    await ui.page.getByRole('button', { name: '查询绑定状态', exact: true }).click();
    if (attempt < 5) await ui.page.getByText('绑定尚未完成，请输入验证器的下一次验证码，再明确确认绑定。', { exact: true }).waitFor();
  }
  await ui.page.getByRole('heading', { name: '管理员登录', exact: true }).waitFor();
  await ui.page.getByText('该绑定已取消或验证失败次数已用尽，请重新开始。', { exact: true }).waitFor();
  assert.equal(failures, 5); assert.equal(reads, 5); assert.equal(new Set(keys).size, 5);
  assert.equal(await ui.page.getByLabel('绑定密钥').count(), 0); await ui.noBindingStorage([setup]); assert.deepEqual(ui.errors, []);
});

test('绑定凭据失效：只有原绑定GET401才退出并清理界面', { timeout: 60000 }, async t => {
  const setup = setupFixture(); let confirms = 0, reads = 0;
  const ui = await fixture(t, record => {
    if (record.path === '/api/admin/v1/auth/login') return { data: { mfaSetup: setup } };
    if (record.path.endsWith('/confirm')) { confirms++; return { status: 401, code: 1002, message: '验证失败' }; }
    if (record.path.endsWith(`/enrollments/${setup.enrollmentId}`)) { reads++; return { status: 401, code: 1002, message: '绑定凭据已失效' }; }
  });
  await ui.page.goto('http://starpage.test/login'); await enterLogin(ui.page);
  await ui.page.getByLabel('新验证器的动态验证码').fill('0'.repeat(6)); await ui.page.getByRole('button', { name: '确认绑定', exact: true }).click();
  await ui.page.getByRole('button', { name: '查询绑定状态', exact: true }).waitFor(); assert.equal(await ui.page.getByLabel('绑定密钥').count(), 1);
  await ui.page.getByRole('button', { name: '查询绑定状态', exact: true }).click(); await ui.page.getByRole('heading', { name: '管理员登录', exact: true }).waitFor();
  assert.equal(confirms, 1); assert.equal(reads, 1); assert.equal(await ui.page.getByLabel('绑定密钥').count(), 0); await ui.noBindingStorage([setup]); assert.deepEqual(ui.errors, []);
});

test('验证器轮换：刷新丢弃绑定凭据，原设备核验后重新开始并清理旧登录', { timeout: 60000 }, async t => {
  const setups = []; let confirms = 0;
  const ui = await fixture(t, record => {
    if (record.path === '/api/admin/v1/auth/mfa/status') return { data: { enabled: true, required: false, needsMigration: false, enrolledAt: new Date().toISOString(), ...(setups.length ? { enrollmentId: setups.at(-1).enrollmentId, enrollmentStatus: 'pending', expiresAt: setups.at(-1).expiresAt } : {}) } };
    if (record.path === '/api/admin/v1/auth/mfa/begin') { const setup = setupFixture(); setups.push(setup); return { data: { mfaSetup: setup } }; }
    if (record.path.endsWith('/confirm')) { confirms++; return { data: { enabled: true, enrollmentId: setups.at(-1).enrollmentId, enrollmentStatus: 'consumed' } }; }
  }, { session: sessionFixture() });
  await ui.page.goto('http://starpage.test/security'); await beginSecurity(ui.page);
  await ui.page.getByLabel('新验证器的动态验证码').waitFor(); await ui.noBindingStorage(setups); await ui.screenshot('admin-mfa-security-desktop');
  await ui.page.reload(); await ui.page.getByText(/仍待验证，凭据在/).waitFor();
  assert.equal(await ui.page.getByLabel('绑定密钥').count(), 0); assert.equal(setups.length, 1); assert.equal(confirms, 0);
  await ui.widths(); await beginSecurity(ui.page); await ui.noBindingStorage(setups);
  await ui.page.getByLabel('新验证器的动态验证码').fill('0'.repeat(6)); await ui.page.getByRole('button', { name: '确认绑定', exact: true }).click();
  await ui.page.waitForURL(url => url.pathname === '/login' && url.searchParams.get('notice') === 'mfa-enabled' && url.searchParams.get('redirect') === '/security', { timeout: 10000 }); await ui.page.getByText(/动态验证器已绑定。等待验证码更新后/).waitFor();
  assert.equal(await ui.page.evaluate(() => localStorage.getItem('starpage.admin.accessToken')), null);
  assert.equal(await ui.page.evaluate(() => localStorage.getItem('starpage.admin.refreshToken')), null);
  assert.equal(setups.length, 2); assert.equal(confirms, 1); await ui.noBindingStorage(setups); assert.deepEqual(ui.errors, []);
});

test('关闭验证器：未确认时保留核对，重新输入下一码后明确关闭', { timeout: 60000 }, async t => {
  let disables = 0, enabled = true; const keys = [];
  const ui = await fixture(t, record => {
    if (record.path === '/api/admin/v1/auth/mfa/status') return { data: { enabled, required: false, needsMigration: false } };
    if (record.path === '/api/admin/v1/auth/mfa/disable') { disables++; keys.push(record.body.requestKey); if (disables === 1) return { status: 503, code: 1504 }; enabled = false; return { data: { enabled: false, required: false, needsMigration: false } }; }
  }, { session: sessionFixture(), width: 390 });
  await ui.page.goto('http://starpage.test/security'); await ui.page.getByRole('button', { name: '关闭动态验证器', exact: true }).click();
  await ui.page.getByLabel('当前管理员密码').fill(randomUUID()); await ui.page.getByLabel('当前验证器的动态验证码').fill('0'.repeat(6)); await ui.page.getByLabel('关闭原因').fill('测试设备更换');
  await ui.page.getByRole('checkbox').check(); await ui.page.getByRole('button', { name: '确认关闭', exact: true }).click();
  await ui.page.getByRole('button', { name: '查询当前验证状态', exact: true }).waitFor(); assert.equal(disables, 1);
  assert.equal(await ui.page.getByLabel('当前管理员密码').inputValue(), ''); assert.equal(await ui.page.getByLabel('当前验证器的动态验证码').inputValue(), '');
  await ui.page.getByRole('button', { name: '关闭对话框', exact: true }).click(); await ui.page.getByRole('button', { name: '继续核对', exact: true }).click();
  await ui.page.getByRole('button', { name: '查询当前验证状态', exact: true }).click(); await ui.page.getByText(/动态验证器仍启用/).waitFor();
  assert.equal(disables, 1); await ui.page.getByLabel('当前管理员密码').fill(randomUUID()); await ui.page.getByLabel('当前验证器的动态验证码').fill('1'.repeat(6)); await ui.page.getByLabel('关闭原因').fill('再次确认关闭');
  await ui.page.getByRole('checkbox').check(); await ui.page.getByRole('button', { name: '确认关闭', exact: true }).click();
  await ui.page.waitForURL(url => url.pathname === '/login' && url.searchParams.get('notice') === 'mfa-disabled' && url.searchParams.get('redirect') === '/security', { timeout: 10000 }); await ui.page.getByText('动态验证器已关闭，请重新登录。', { exact: true }).waitFor();
  assert.equal(disables, 2); assert.notEqual(keys[0], keys[1]); assert.equal(await ui.page.evaluate(() => localStorage.length), 0); assert.deepEqual(ui.errors, []);
});

for (const operation of ['begin', 'disable']) {
  test(`本人${operation === 'begin' ? '绑定' : '关闭'}重新验证401：不自动刷新或重发，手动状态查询仍可刷新会话`, { timeout: 60000 }, async t => {
    const ordinary = sessionFixture(), renewed = sessionFixture(), keys = [];
    let writes = 0, reads = 0, refreshes = 0;
    const ui = await fixture(t, record => {
      if (record.path === '/api/admin/v1/auth/mfa/status') { reads++; return reads === 2 ? { status: 401, code: 1002, message: '状态查询访问令牌已过期' } : { data: { enabled: true, required: false, needsMigration: false } }; }
      if (record.path === `/api/admin/v1/auth/mfa/${operation}`) { writes++; keys.push(record.body.requestKey); return { status: 401, code: 1002, message: '当前密码或动态验证码不正确' }; }
      if (record.path === '/api/admin/v1/auth/refresh') { refreshes++; return { data: renewed }; }
    }, { session: ordinary, width: 390 });
    await ui.page.goto('http://starpage.test/security');
    await ui.page.getByRole('button', { name: operation === 'begin' ? '更换验证器设备' : '关闭动态验证器', exact: true }).click();
    await ui.page.getByLabel('当前管理员密码').fill(randomUUID()); await ui.page.getByLabel('当前验证器的动态验证码').fill('0'.repeat(6));
    if (operation === 'disable') { await ui.page.getByLabel('关闭原因').fill('本人重新验证回归'); await ui.page.getByRole('checkbox').check(); }
    await ui.page.getByRole('button', { name: operation === 'begin' ? '验证并开始绑定' : '确认关闭', exact: true }).click();
    await ui.page.getByText(/请先只读核对当前验证状态/).waitFor();
    assert.equal(writes, 1); assert.equal(reads, 1); assert.equal(refreshes, 0); assert.equal(new URL(ui.page.url()).pathname, '/security');
    assert.equal(await ui.page.evaluate(() => localStorage.getItem('starpage.admin.accessToken')), ordinary.accessToken);
    assert.equal(await ui.page.getByLabel('当前管理员密码').inputValue(), ''); assert.equal(await ui.page.getByLabel('当前验证器的动态验证码').inputValue(), '');
    assert.equal(await ui.page.getByLabel('当前验证器的动态验证码').isDisabled(), true);
    await ui.page.getByRole('button', { name: '查询当前验证状态', exact: true }).click(); await ui.page.getByText(/已读取当前状态|动态验证器仍启用/).waitFor();
    assert.equal(reads, 3); assert.equal(refreshes, 1); assert.equal(writes, 1);
    await ui.page.getByLabel('当前管理员密码').fill(randomUUID()); await ui.page.getByLabel('当前验证器的动态验证码').fill('1'.repeat(6));
    if (operation === 'disable') await ui.page.getByLabel('关闭原因').fill('本人明确再次验证');
    await ui.page.getByRole('checkbox').check(); await ui.page.getByRole('button', { name: operation === 'begin' ? '重新开始绑定' : '确认关闭', exact: true }).click();
    await ui.page.getByRole('button', { name: '查询当前验证状态', exact: true }).waitFor();
    assert.equal(writes, 2); assert.notEqual(keys[0], keys[1]); assert.equal(refreshes, 1); assert.equal(new URL(ui.page.url()).pathname, '/security');
    assert.equal(await ui.page.evaluate(() => localStorage.getItem('starpage.admin.accessToken')), renewed.accessToken); assert.deepEqual(ui.errors, []);
  });
}

test('本人验证状态：读取失败可重试，平台要求启用时无关闭入口', { timeout: 60000 }, async t => {
  let failed = true;
  const ui = await fixture(t, record => {
    if (record.path === '/api/admin/v1/auth/mfa/status') return failed ? { status: 503, code: 1503, message: '验证状态读取故障' } : { data: { enabled: true, required: true, needsMigration: false } };
  }, { session: sessionFixture() });
  await ui.page.goto('http://starpage.test/security'); await ui.page.getByText(/验证状态读取失败/).waitFor();
  assert.equal(await ui.page.getByRole('button', { name: '更换验证器设备', exact: true }).count(), 0);
  failed = false; await ui.page.getByRole('button', { name: '重试', exact: true }).click(); await ui.page.getByText('平台要求启用，不能自行关闭', { exact: true }).waitFor();
  assert.equal(await ui.page.getByRole('button', { name: '关闭动态验证器', exact: true }).count(), 0);
  await ui.widths(); await ui.screenshot('admin-mfa-status-mobile');
  assert.match(await ui.page.locator('body').evaluate(element => getComputedStyle(element).fontFamily), /Microsoft YaHei/);
  assert.deepEqual(ui.errors, []);
});
