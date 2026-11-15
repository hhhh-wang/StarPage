const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs/promises');
const path = require('node:path');
const { randomUUID } = require('node:crypto');
const { chromium } = require('playwright-core');

async function browserExecutable() {
  const candidates = [process.env.STARPAGE_BROWSER_EXECUTABLE];
  if (process.platform === 'win32') {
    candidates.push(path.join(process.env.ProgramFiles || 'C:/Program Files', 'Google/Chrome/Application/chrome.exe'));
    candidates.push(path.join(process.env['ProgramFiles(x86)'] || 'C:/Program Files (x86)', 'Microsoft/Edge/Application/msedge.exe'));
  } else if (process.platform === 'darwin') candidates.push('/Applications/Google Chrome.app/Contents/MacOS/Google Chrome');
  else candidates.push('/usr/bin/chromium', '/usr/bin/chromium-browser', '/usr/bin/google-chrome');
  for (const candidate of candidates.filter(Boolean)) {
    if (await fs.access(candidate).then(() => true, () => false)) return candidate;
  }
  throw new Error('未找到 Chromium/Chrome/Edge，请设置 STARPAGE_BROWSER_EXECUTABLE。');
}

test('后台构建：字体、响应式、权限、弹窗与失败恢复', { timeout: 60000 }, async t => {
  const browser = await chromium.launch({ executablePath: await browserExecutable(), headless: true });
  t.after(() => browser.close());
  const context = await browser.newContext({ viewport: { width: 1440, height: 900 }, locale: 'zh-CN' });
  const page = await context.newPage();
  page.setDefaultTimeout(10000);
  const errors = [], requests = [], measurements = [];
  page.on('pageerror', error => errors.push(error.message));
  const scenario = { permissions: ['*'], profileRole: 'operator', usersError: false, overviewError: false, analyticsError: false, emptyDurations: false, sessionsError: false, unconfirmed: false, writes: 0, holdWrite: null, adminsError: false, adminConflict: false, adminWrites: 0 };
  const admin = (id, role='reviewer') => ({ id, username:id, displayName:id==='admin-test'?'测试管理员':`账号 ${id}`, role, status:'active',twoFactor:true,dataScope:'content',permissions:role==='super_admin'?['*']:role==='admin_manager'?['dashboard.view','admins.read','admins.write','audit.read']:['reviews.read'],createdAt:'2026-01-01T00:00:00Z',updatedAt:'2026-01-02T00:00:00Z' });
  const administrators = [admin('admin-test','admin_manager'), admin('super-test','super_admin'), ...Array.from({length:23},(_,i)=>admin(`reviewer-${i+1}`))];
  const account = { balance: 1250, held: 20, lifetimeEarned: 2000, lifetimeSpent: 750 };
  const user = id => ({ user: { id, nickname: `测试创作者 ${id.split('-').at(-1)}`, phone: '1'+'0'.repeat(10), status: 'active', role: 'user', createdAt: '2026-01-01T08:00:00Z', kidMode: false, minor: false }, account, workCount: 8, publishedWorks: 3 });
  const overview = { users: 12345, newUsers: 123, works: 8034, publishedWorks: 4567, jobs: 100, succeededJobs: 4, failedJobs: 1, runningJobs: 70, queuedJobs: 20, canceledJobs: 5, revenueCents: 123456, orders: 12, pointsSpent: 8567, pendingReviews: 4, openReports: 2, trend: Array.from({ length: 7 }, (_, i) => ({ date: `01-0${i+1}`, users: 8+i*3, works: 12+i*4, jobs: 7+i*6, revenueCents: 12000+i*243 })), recentJobs: [], recentAudits: [] };
  const analytics = { generatedAt: '2026-01-10T08:00:00Z', funnel: { registered: 100, createdWork: 70, generated: 50, published: 30, paid: 20, workRate: 70, generateRate: 50, publishRate: 30, payRate: 20 }, activeUsers7d: 42, eventCount7d: 90, cohorts: [{ date: '2026-01-01', newUsers: 20, retainedD1: 10, retainedD7: 5, retentionD1: 50, retentionD7: 25, d1Ready: true, d7Ready: true }, { date: '2026-01-02', newUsers: 0, retainedD1: 0, retainedD7: 0, retentionD1: 0, retentionD7: 0, d1Ready: true, d7Ready: true }, { date: '2026-01-10', newUsers: 10, retainedD1: 0, retainedD7: 0, retentionD1: 0, retentionD7: 0, d1Ready: false, d7Ready: false }], costs: [{ capability: 'image', jobs: 10, failedJobs: 1, pointsCost: 90, costMicros: 400000, averageMillis: 700, durationSamples: 5 }], revenueCents: 123456, totalCostMicros: 400000, grossMarginCents: 123416, grossMarginRate: 99, averageJobMillis: 700, durationSamples: 5, slowJobs: 0 };
  const dist = path.resolve(__dirname, '../dist');
  // 浏览器直接接收构建文件和隔离 API 数据，不监听端口或连接运行中的业务服务。
  await context.route('**/*', async route => {
    const request = route.request(), url = new URL(request.url()), pathname = url.pathname;
    if (url.origin !== 'http://starpage.test') return route.abort();
    if (pathname.startsWith('/api/')) {
      requests.push(`${request.method()} ${pathname}`);
      let status = 200, data;
      if (pathname === '/api/admin/v1/auth/me') data = { id: 'admin-test', displayName: '测试管理员', role: scenario.profileRole, permissions: scenario.permissions };
      else if (pathname === '/api/admin/v1/admins' && request.method()==='GET') { data=administrators.map(admin=>({admin}));if(scenario.adminsError)status=503; }
      else if (pathname.startsWith('/api/admin/v1/admins') && request.method()!=='GET') {
        scenario.adminWrites++;
        const body=request.postDataJSON();
        if(scenario.adminConflict){status=409;data={};}
        else if(request.method()==='POST'){data={...admin('created-test',body.role),username:body.username,displayName:body.displayName,twoFactor:body.twoFactor};administrators.push(data);}
        else { const index=administrators.findIndex(admin=>admin.id===pathname.split('/').at(-1));const {password,reason,expectedUpdatedAt,...fields}=body;data={...administrators[index],...fields,updatedAt:'2026-01-03T00:00:00Z'};administrators[index]=data; }
      }
      else if (pathname === '/api/v1/public/config') data = { environment: 'test' };
      else if (pathname === '/api/admin/v1/dashboard') { data = overview; if (scenario.overviewError) status = 503; }
      else if (pathname === '/api/admin/v1/analytics') { data = { ...analytics, durationSamples: scenario.emptyDurations ? 0 : analytics.durationSamples, costs: analytics.costs.map(cost => ({ ...cost, durationSamples: scenario.emptyDurations ? 0 : cost.durationSamples })) }; if (scenario.analyticsError) status = 503; }
      else if (pathname === '/api/admin/v1/users') { data = Array.from({ length: 25 }, (_, i) => user(`user-${i+1}`)); if (scenario.usersError) status = 503; }
      else if (pathname.endsWith('/sessions')) { data = { sessions: [] }; if (scenario.sessionsError) status = 503; }
      else if (request.method() === 'GET' && pathname.startsWith('/api/admin/v1/users/')) data = user(pathname.split('/').at(-1));
      else if (pathname.endsWith('/points') && request.method() === 'POST') {
        scenario.writes++;
        if (scenario.holdWrite) await scenario.holdWrite;
        data = { ...account, balance: 1255 };
        if (scenario.unconfirmed) status = 503;
      } else if (pathname === '/api/admin/v1/auth/logout') data = {};
      else { status = 404; data = {}; }
      return route.fulfill({ status, contentType: 'application/json', body: JSON.stringify(status === 200 ? { code: 0, data, message: 'ok', requestId: 'browser-test' } : { code: status === 503 ? 1504 : 1004, message: '测试请求失败', requestId: 'browser-test' }) });
    }
    const asset = path.resolve(dist, pathname.startsWith('/assets/') ? pathname.slice(1) : 'index.html');
    if (!asset.startsWith(dist + path.sep)) return route.abort();
    return route.fulfill({ status: 200, body: await fs.readFile(asset), contentType: asset.endsWith('.js') ? 'text/javascript' : asset.endsWith('.css') ? 'text/css' : 'text/html' });
  });
  await page.addInitScript(token => localStorage.setItem('starpage.admin.accessToken', token), randomUUID());
  const screenshot = async name => {
    if (!process.env.STARPAGE_BROWSER_OUTPUT) return;
    await fs.mkdir(process.env.STARPAGE_BROWSER_OUTPUT, { recursive: true });
    await page.screenshot({ path: path.join(process.env.STARPAGE_BROWSER_OUTPUT, name+'.png') });
  };
  const widths = async route => {
    for (const width of [1440, 1024, 768, 390]) {
      await page.setViewportSize({ width, height: 900 });
      const scrollWidth = await page.evaluate(() => document.documentElement.scrollWidth);
      assert.equal(scrollWidth, width, `${route} 在 ${width}px 出现整页横向溢出`);
      if (route === '/dashboard') {
        const retentionWidths = await page.locator('.console-analytic-card .console-table-wrap').evaluate(el => ({ content: el.scrollWidth, viewport: el.clientWidth }));
        assert.ok(retentionWidths.content <= retentionWidths.viewport + 1, `留存四列在 ${width}px 未完整显示`);
      }
      measurements.push({ route, width, scrollWidth });
    }
  };
  await page.goto('http://starpage.test/dashboard');
  await page.getByText('80.0%', { exact: true }).waitFor();
  const retentionTable = page.locator('.console-analytic-card').filter({ has: page.getByRole('heading', { name: '注册批次留存', exact: true }) });
  await retentionTable.getByText('待观察', { exact: true }).first().waitFor();
  assert.equal(await retentionTable.getByText('待观察', { exact: true }).count(), 2);
  assert.equal(await retentionTable.getByText('无样本', { exact: true }).count(), 2);
  assert.equal(await retentionTable.getByText('50%', { exact: true }).count(), 1);
  assert.match(await page.locator('.console-costs tbody').innerText(), /5\s+700.0 ms/);
  assert.equal(await page.evaluate(() => document.body.innerText.includes('绘本')), false);
  assert.match(await page.locator('.console-metrics strong').first().evaluate(el => getComputedStyle(el).fontVariantNumeric), /lining-nums.*tabular-nums/);
  await screenshot('admin-dashboard-desktop');
  const cdp = await context.newCDPSession(page);
  await cdp.send('DOM.enable'); await cdp.send('CSS.enable');
  const document = await cdp.send('DOM.getDocument');
  const renderedFonts = [];
  for (const selector of ['.console-metrics strong', '.admin-page-head h2', '.console-analytic-card .admin-table td']) {
    const { nodeId } = await cdp.send('DOM.querySelector', { nodeId: document.root.nodeId, selector });
    const { fonts } = await cdp.send('CSS.getPlatformFontsForNode', { nodeId });
    renderedFonts.push({ selector, fonts: fonts.map(font => font.familyName) });
    if (process.platform === 'win32') assert.ok(fonts.some(font => font.familyName === 'Microsoft YaHei'), `${selector} 未使用微软雅黑`);
  }
  await cdp.detach();
  await page.locator('.console-analytics').evaluate(el => el.scrollIntoView({ block: 'start' }));
  await screenshot('admin-statistics-desktop');
  await page.evaluate(() => window.scrollTo(0, 0));
  await widths('/dashboard');
  await screenshot('admin-dashboard-mobile');
  await retentionTable.evaluate(el => el.scrollIntoView({ block: 'start' }));
  await screenshot('admin-statistics-mobile');
  await page.evaluate(() => window.scrollTo(0, 0));
  scenario.emptyDurations = true;
  await page.getByRole('button', { name: '刷新分析', exact: true }).click();
  await page.locator('.console-costs tbody').getByText('无完整时间样本', { exact: true }).waitFor();
  scenario.analyticsError = true;
  await page.getByRole('button', { name: '刷新分析', exact: true }).click();
  await page.getByRole('button', { name: '重试分析', exact: true }).waitFor();
  assert.equal(await page.locator('.console-metrics strong').first().innerText(), '12,345');
  scenario.analyticsError = false; scenario.emptyDurations = false;
  await page.getByRole('button', { name: '重试分析', exact: true }).click();
  await page.getByRole('button', { name: '重试分析', exact: true }).waitFor({ state: 'hidden' });
  scenario.overviewError = true;
  await page.getByRole('button', { name: '刷新数据', exact: true }).click();
  await page.getByRole('button', { name: '重新读取概览', exact: true }).waitFor();
  assert.equal(await page.getByRole('heading', { name: '用户转化', exact: true }).count(), 1);
  scenario.overviewError = false;
  await page.getByRole('button', { name: '重新读取概览', exact: true }).click();
  await page.getByRole('button', { name: '重新读取概览', exact: true }).waitFor({ state: 'hidden' });
  await page.getByRole('button', { name: '打开后台导航', exact: true }).click();
  await page.getByRole('navigation', { name: '移动后台导航' }).getByRole('link', { name: '用户管理' }).click();
  await page.getByRole('button', { name: '测试创作者 1', exact: true }).waitFor();
  await widths('/users');
  await screenshot('admin-users-mobile');
  await page.setViewportSize({ width: 1440, height: 900 });
  scenario.usersError = true;
  await page.getByRole('button', { name: '刷新列表', exact: true }).click();
  await page.getByRole('button', { name: '重新加载', exact: true }).waitFor();
  assert.equal(await page.locator('.console-user-table tbody tr').count(), 20);
  scenario.usersError = false;
  await page.getByRole('button', { name: '重新加载', exact: true }).click();
  await page.getByRole('button', { name: '重新加载', exact: true }).waitFor({ state: 'hidden' });
  const detail = page.getByRole('dialog', { name: '用户详情', exact: true });
  const points = page.getByRole('dialog', { name: '调整积分', exact: true });
  scenario.sessionsError = true;
  await page.getByRole('button', { name: '详情', exact: true }).first().click();
  await detail.getByRole('alert').waitFor();
  assert.equal(await detail.getByText('当前没有有效会话。').count(), 0);
  scenario.sessionsError = false;
  await detail.getByRole('button', { name: '刷新会话', exact: true }).click();
  await detail.getByText('当前没有有效会话。').waitFor();
  await detail.getByRole('button', { name: '调整积分', exact: true }).click();
  await points.waitFor();
  for (const key of [...Array(12).fill('Tab'), ...Array(12).fill('Shift+Tab')]) {
    await page.keyboard.press(key);
    assert.equal(await page.evaluate(() => document.activeElement.closest('dialog')?.getAttribute('aria-label')), '调整积分');
  }
  await screenshot('admin-points-dialog');
  await page.keyboard.press('Escape');
  await points.waitFor({ state: 'hidden' });
  assert.equal(await page.evaluate(() => document.body.style.overflow), 'hidden');
  assert.equal(await page.evaluate(() => document.activeElement.textContent), '调整积分');
  await page.keyboard.press('Escape');
  await detail.waitFor({ state: 'hidden' });
  assert.notEqual(await page.evaluate(() => document.body.style.overflow), 'hidden');
  await page.getByRole('button', { name: '积分', exact: true }).first().click();
  await points.getByRole('spinbutton').fill('5');
  await points.getByRole('textbox', { name: '操作原因' }).fill('测试调整原因');
  await points.getByRole('checkbox').check();
  scenario.unconfirmed = true;
  let release;
  scenario.holdWrite = new Promise(resolve => { release = resolve; });
  t.after(() => release());
  await points.getByRole('button', { name: '确认执行', exact: true }).click();
  await points.getByRole('button', { name: '处理中…', exact: true }).waitFor();
  await page.keyboard.press('Escape');
  assert.equal(await points.isVisible(), true);
  assert.equal(await points.getByRole('button', { name: '关闭', exact: true }).isDisabled(), true);
  release(); scenario.holdWrite = null;
  await points.getByRole('button', { name: '查询受影响账号', exact: true }).waitFor();
  assert.equal(scenario.writes, 1);
  assert.equal(await points.getByRole('button', { name: '确认执行', exact: true }).count(), 0);
  await points.getByRole('button', { name: '查询受影响账号', exact: true }).click();
  await points.getByRole('button', { name: '已核对，更新显示并关闭' }).click();
  await points.waitFor({ state: 'hidden' });
  assert.equal(scenario.writes, 1);
  scenario.permissions = ['dashboard.view', 'users.read'];
  await page.goto('http://starpage.test/users');
  await page.getByRole('button', { name: '测试创作者 1', exact: true }).waitFor();
  assert.equal(await page.getByRole('button', { name: '积分', exact: true }).count(), 0);
  assert.equal(await page.getByRole('checkbox').count(), 0);
  requests.length = 0;
  await page.goto('http://starpage.test/dashboard');
  await page.getByText('80.0%', { exact: true }).waitFor();
  assert.equal(await page.getByText('已支付订单收入', { exact: true }).count(), 0);
  assert.equal(requests.some(request => request.endsWith('/analytics')), false);
  scenario.permissions = ['dashboard.view','admins.read','admins.write']; scenario.profileRole='admin_manager';
  await page.goto('http://starpage.test/admins');
  await page.getByRole('button',{name:'新增管理员',exact:true}).waitFor();
  await page.locator('.accounts-table tbody tr').first().waitFor();
  await widths('/admins'); await screenshot('admin-accounts-mobile');
  await page.setViewportSize({width:1440,height:900});await screenshot('admin-accounts-desktop');
  const accountCdp=await context.newCDPSession(page);await accountCdp.send('DOM.enable');await accountCdp.send('CSS.enable');
  const accountDOM=await accountCdp.send('DOM.getDocument');
  for(const selector of ['.accounts-page h2','.accounts-summary strong']) {
    const {nodeId}=await accountCdp.send('DOM.querySelector',{nodeId:accountDOM.root.nodeId,selector});
    const {fonts}=await accountCdp.send('CSS.getPlatformFontsForNode',{nodeId});
    renderedFonts.push({selector,fonts:fonts.map(font=>font.familyName)});
    if(process.platform==='win32')assert.ok(fonts.some(font=>font.familyName==='Microsoft YaHei'));
  }
  await accountCdp.detach();
  const superRow=page.locator('.accounts-table tbody tr').filter({hasText:'super-test'});
  assert.equal(await superRow.getByRole('button',{name:'重置密码',exact:true}).count(),0);
  await page.getByRole('searchbox',{name:'搜索账号',exact:true}).fill('not-found');
  await page.getByText('没有匹配账号，请调整筛选条件。',{exact:true}).waitFor();
  await page.getByRole('searchbox',{name:'搜索账号',exact:true}).fill('');
  await page.getByRole('button',{name:'新增管理员',exact:true}).click();
  const create=page.getByRole('dialog',{name:'新增管理员',exact:true});
  await page.setViewportSize({width:390,height:900});
  const dialogBounds=await create.boundingBox();assert.ok(dialogBounds.x>=0 && dialogBounds.x+dialogBounds.width<=390);
  await screenshot('admin-account-create-mobile');await page.setViewportSize({width:1440,height:900});await screenshot('admin-account-create-desktop');
  assert.equal(await create.getByRole('option',{name:'超级管理员',exact:true}).count(),0);
  await create.getByRole('textbox',{name:'登录账号',exact:true}).fill('New_Reviewer');
  await create.getByRole('textbox',{name:'姓名',exact:true}).fill('新增审核员');
  const password=randomUUID();
  await create.getByLabel('初始密码',{exact:true}).fill(password);await create.getByLabel('确认密码',{exact:true}).fill(password);
  await create.getByRole('textbox',{name:'操作原因',exact:true}).fill('测试分配审核职责');
  await create.getByRole('checkbox').check();
  await create.getByRole('button',{name:'确认创建',exact:true}).click();
  await create.waitFor({state:'hidden'});assert.equal(scenario.adminWrites,1);
  const selfRow=page.locator('.accounts-table tbody tr').filter({hasText:'admin-test'});
  await selfRow.getByRole('button',{name:'编辑资料',exact:true}).click();
  const editor=page.getByRole('dialog',{name:'编辑管理员',exact:true});
  assert.equal(await editor.getByRole('combobox',{name:'角色',exact:true}).isDisabled(),true);
  assert.equal(await editor.getByRole('combobox',{name:'状态',exact:true}).isDisabled(),true);
  await editor.getByRole('textbox',{name:'姓名',exact:true}).fill('未保存名字');
  await editor.getByRole('button',{name:'关闭',exact:true}).click();
  const discard=page.getByRole('dialog',{name:'放弃未保存修改？',exact:true});await discard.getByRole('button',{name:'放弃修改',exact:true}).click();await editor.waitFor({state:'hidden'});
  await page.getByRole('searchbox',{name:'搜索账号',exact:true}).fill('reviewer-1');
  await page.getByRole('button',{name:'重置密码',exact:true}).first().click();
  const reset=page.getByRole('dialog',{name:'重置管理员密码',exact:true});
  await reset.getByLabel('新密码',{exact:true}).fill(password);await reset.getByLabel('确认密码',{exact:true}).fill(password);await reset.getByRole('textbox',{name:'操作原因',exact:true}).fill('测试密码恢复');await reset.getByRole('checkbox').check();
  scenario.adminConflict=true;await reset.getByRole('button',{name:'确认重置密码',exact:true}).click();
  await reset.getByRole('button',{name:'查询最新账号',exact:true}).waitFor();assert.equal(scenario.adminWrites,2);
  assert.equal(await reset.locator('input[type=password]').count(),0);
  await reset.getByRole('button',{name:'查询最新账号',exact:true}).click();await reset.getByRole('button',{name:'已核对，关闭本次操作',exact:true}).click();await reset.waitFor({state:'hidden'});assert.equal(scenario.adminWrites,2);
  scenario.adminsError=true;await page.getByRole('button',{name:'刷新账号',exact:true}).click();await page.getByRole('button',{name:'重新读取账号',exact:true}).waitFor();assert.ok(await page.locator('.accounts-table tbody tr').count()>0);
  scenario.adminsError=false;await page.getByRole('button',{name:'重新读取账号',exact:true}).click();await page.getByRole('button',{name:'重新读取账号',exact:true}).waitFor({state:'hidden'});
  scenario.permissions=['admins.read'];await page.goto('http://starpage.test/admins');await page.locator('.accounts-table tbody tr').first().waitFor();assert.equal(await page.getByRole('button',{name:'新增管理员',exact:true}).count(),0);assert.equal(await page.getByRole('button',{name:'编辑资料',exact:true}).count(),0);
  scenario.permissions = [];
  await page.goto('http://starpage.test/users');
  await page.waitForURL('http://starpage.test/access');
  await page.getByRole('button', { name: '退出管理员登录', exact: true }).click();
  await page.waitForURL('http://starpage.test/login');
  assert.equal(await page.getByRole('textbox', { name: '管理员账号', exact: true }).inputValue(), '');
  assert.equal(await page.locator('input[autocomplete=current-password]').inputValue(), '');
  assert.ok(await page.locator('.admin-field small').evaluate(el => parseFloat(getComputedStyle(el).fontSize) >= 12), '登录说明字号应至少为 12px');
  await screenshot('admin-login-desktop');
  await widths('/login');
  await screenshot('admin-login-mobile');
  await page.getByRole('button', { name: '进入平台后台', exact: true }).click();
  await page.getByRole('alert').waitFor();
  await page.getByRole('textbox', { name: '管理员账号', exact: true }).fill('test-admin');
  await page.locator('input[autocomplete=current-password]').fill(randomUUID());
  await page.locator('input[autocomplete=one-time-code]').fill('abc');
  await page.getByRole('button', { name: '进入平台后台', exact: true }).click();
  assert.equal(requests.some(request => request === 'POST /api/admin/v1/auth/login'), false);
  assert.deepEqual(errors, []);
  t.diagnostic(JSON.stringify({ measurements, renderedFonts, unconfirmedWrites: scenario.writes }));
});

test('课程构建：公开与机构边界、课时编排、冲突核对和学情导出', {timeout:60000}, async t=>{
  const browser=await chromium.launch({executablePath:await browserExecutable(),headless:true});t.after(()=>browser.close());
  const context=await browser.newContext({viewport:{width:1440,height:1000},locale:'zh-CN'});const page=await context.newPage();page.setDefaultTimeout(10000);
  const errors=[],writes=[],measures=[],downloads=[],fontEvidence=[];page.on('pageerror',error=>errors.push(error.message));
  const scenario={permissions:['*'],learningFailure:true,schoolFailure:false,conflict:false};
  const lesson=(id,title)=>({id,title,summary:'课时介绍',content:title+'教学正文',videoUrl:'',durationMinutes:20,sort:1});
  const course={id:'public-course',title:'公共创作课',schoolId:'',status:'published',summary:'学习原创故事表达',coverUrl:'',grade:'三年级',category:'创作',level:'入门',teacherName:'测试教师',teacherTitle:'讲师',featured:true,lessonCount:2,durationMinutes:40,updatedAt:'2026-11-12T00:00:00Z',createdAt:'2026-11-01T00:00:00Z',lessons:[lesson('one','第一课'),{...lesson('two','第二课'),sort:2,videoUrl:'http://starpage.test/bad-video.mp4'}]};
  const schoolCourse={...course,id:'school-course',title:'机构专属创作课',schoolId:'org-test',lessons:[lesson('school-one','校本第一课')]};
  const courses=[{course,schoolName:''},{course:schoolCourse,schoolName:'测试学校'},{course:{...course,id:'draft-course',title:'未上架课程',status:'draft'},schoolName:''}];
  const learning={generatedAt:'2026-11-12T01:00:00Z',organizations:1,students:20,teachers:2,activeWeek:8,activeMonth:15,works:10,published:4,courses:1,assignments:2,submitted:10,reviewed:8,completionRate:50,rows:[{organizationId:'org-test',organization:'测试学校',code:'TEST',students:20,teachers:2,activeWeek:8,activeMonth:15,works:10,published:4,courses:1,assignments:2,submitted:10,reviewed:8,completionRate:50}]};
  const dist=path.resolve(__dirname,'../dist');await context.route('**/*',async route=>{
    const request=route.request(),url=new URL(request.url()),p=url.pathname;if(url.origin!=='http://starpage.test')return route.abort();
    if(p==='/bad-video.mp4')return route.fulfill({contentType:'video/mp4',body:'invalid media for failure verification'});
    if(p.endsWith('/learning-analytics/export')){downloads.push({authorization:!!request.headers().authorization});return route.fulfill({contentType:'text/csv',body:'机构,学生\n测试学校,20',headers:{'Content-Disposition':'attachment; filename="learning.csv"'}});}
    if(p.startsWith('/api/')){
      let data={},status=200;
      if(p.endsWith('/auth/me'))data={id:'courses-admin',displayName:'测试课程运营员',role:'operator',permissions:scenario.permissions};
      else if(p.endsWith('/public/config'))data={environment:'test'};
      else if(request.method()!=='GET'){const body=request.postDataJSON();writes.push({p,body});if(scenario.conflict)status=409;else data={...course,...body};}
      else if(p.endsWith('/course-schools')){data=[{id:'org-test',name:'测试学校',code:'TEST'}];if(scenario.schoolFailure)status=503;}
      else if(p.endsWith('/learning-analytics')){data=learning;if(scenario.learningFailure)status=503;}
      else if(p.endsWith('/courses')){data=courses.filter(row=>(!url.searchParams.get('q')||`${row.course.id} ${row.course.title}`.includes(url.searchParams.get('q')))&&(!url.searchParams.get('schoolId')||url.searchParams.get('schoolId')==='public'&&!row.course.schoolId||row.course.schoolId===url.searchParams.get('schoolId'))&&(url.searchParams.get('status')==='all'||!url.searchParams.get('status')||row.course.status===url.searchParams.get('status')));}
      else status=404;
      return route.fulfill({status,contentType:'application/json',body:JSON.stringify(status===200?{code:0,data,message:'ok',requestId:'course-browser-test'}:{code:status===409?1409:1504,message:'课程测试读取或版本故障',requestId:'course-browser-test'})});
    }
    const file=path.resolve(dist,p.startsWith('/assets/')?p.slice(1):'index.html');if(!file.startsWith(dist+path.sep))return route.abort();return route.fulfill({body:await fs.readFile(file),contentType:file.endsWith('.js')?'text/javascript':file.endsWith('.css')?'text/css':'text/html'});
  });await page.addInitScript(token=>localStorage.setItem('starpage.admin.accessToken',token),randomUUID());
  const shot=async name=>{if(process.env.STARPAGE_BROWSER_OUTPUT){await fs.mkdir(process.env.STARPAGE_BROWSER_OUTPUT,{recursive:true});await page.screenshot({path:path.join(process.env.STARPAGE_BROWSER_OUTPUT,name+'.png')});}};
  await page.goto('http://starpage.test/courses');await page.getByRole('button',{name:'预览课时',exact:true}).first().waitFor();await page.getByRole('button',{name:'重试学情',exact:true}).waitFor();assert.equal(await page.getByRole('region',{name:'课程列表',exact:true}).locator('tbody tr').count(),3);
  scenario.learningFailure=false;await page.getByRole('button',{name:'重试学情',exact:true}).click();await page.getByText('学生平均完成率 50%',{exact:true}).waitFor();
  await page.evaluate(()=>window.scrollTo(0,0));await shot('admin-courses-desktop');const cdp=await context.newCDPSession(page);await cdp.send('DOM.enable');await cdp.send('CSS.enable');const doc=await cdp.send('DOM.getDocument');for(const selector of ['.course-console h2','.course-metrics strong']){const {nodeId}=await cdp.send('DOM.querySelector',{nodeId:doc.root.nodeId,selector});const {fonts}=await cdp.send('CSS.getPlatformFontsForNode',{nodeId});fontEvidence.push({selector,fonts:fonts.map(f=>f.familyName)});if(process.platform==='win32')assert.ok(fonts.some(font=>font.familyName==='Microsoft YaHei'));}await cdp.detach();
  for(const width of [1440,1024,768,390]){await page.setViewportSize({width,height:1000});assert.equal(await page.evaluate(()=>document.documentElement.scrollWidth),width);measures.push({route:'/courses',width});}await shot('admin-courses-mobile');await page.setViewportSize({width:1440,height:1000});
  await page.getByRole('combobox',{name:'课程来源',exact:true}).selectOption('public');await page.getByRole('region',{name:'课程列表',exact:true}).locator('tbody tr').filter({hasText:'公共创作课'}).waitFor();await page.waitForFunction(()=>document.querySelector('[aria-label="课程列表"] tbody').children.length===2);assert.equal(await page.getByRole('region',{name:'课程列表',exact:true}).getByText('机构专属创作课',{exact:true}).count(),0);await page.getByRole('combobox',{name:'课程来源',exact:true}).selectOption('');
  await page.getByRole('region',{name:'课程列表',exact:true}).locator('tr').filter({hasText:'机构专属创作课'}).getByRole('button',{name:'预览课时',exact:true}).click();const preview=page.getByRole('dialog',{name:'课程预览',exact:true});await preview.getByText('校本第一课教学正文',{exact:true}).waitFor();assert.equal(await preview.getByRole('link',{name:'查看公共课程',exact:true}).count(),0);await preview.getByRole('button',{name:'关闭对话框',exact:true}).click();
  await page.getByRole('region',{name:'课程列表',exact:true}).locator('tr').filter({hasText:'公共创作课'}).getByRole('button',{name:'预览课时',exact:true}).click();assert.ok((await preview.getByRole('link',{name:'查看公共课程',exact:true}).getAttribute('href')).endsWith('/edu/courses/public-course'));await preview.getByRole('combobox',{name:'选择课时',exact:true}).selectOption('1');await preview.getByRole('alert').waitFor();await preview.getByRole('button',{name:'关闭对话框',exact:true}).click();assert.equal(await page.locator('video').count(),0);
  await page.getByRole('region',{name:'课程列表',exact:true}).locator('tr').filter({hasText:'公共创作课'}).getByRole('button',{name:'编辑课程',exact:true}).click();const editor=page.getByRole('dialog',{name:'编辑课程',exact:true});await editor.getByRole('button',{name:'添加课时',exact:true}).click();await editor.getByRole('checkbox',{name:'已核对来源、发布状态与课时变更，确认保存。'}).check();await editor.getByRole('button',{name:'保存课程',exact:true}).click();await editor.getByRole('alert').waitFor();assert.equal(writes.length,0);await editor.getByRole('group',{name:'第 3 课时',exact:true}).getByRole('button',{name:'移除课时',exact:true}).click();await editor.getByRole('group',{name:'第 2 课时',exact:true}).getByRole('button',{name:'上移',exact:true}).click();assert.equal(await editor.getByRole('group',{name:'第 1 课时',exact:true}).getByLabel('课时标题',{exact:true}).inputValue(),'第二课');await editor.getByRole('group',{name:'第 1 课时',exact:true}).getByLabel('视频地址',{exact:true}).fill('/lesson-updated.mp4');
  await page.setViewportSize({width:390,height:1000});const bounds=await editor.boundingBox();assert.ok(bounds.x>=0&&bounds.x+bounds.width<=390);await shot('admin-course-editor-mobile');await page.setViewportSize({width:1440,height:1000});await editor.getByRole('checkbox',{name:'已核对来源、发布状态与课时变更，确认保存。'}).check();await shot('admin-course-editor-desktop');scenario.conflict=true;await editor.getByRole('button',{name:'保存课程',exact:true}).click();const reconcile=page.getByRole('dialog',{name:'核对课程结果',exact:true});await reconcile.getByRole('button',{name:'查询最新课程',exact:true}).click();await reconcile.getByRole('button',{name:'已核对，重新读取列表',exact:true}).click();await editor.waitFor({state:'hidden'});assert.equal(writes.length,1);assert.equal(writes[0].body.lessons[0].id,'two');assert.equal(writes[0].body.lessons[0].videoUrl,'/lesson-updated.mp4');assert.equal(writes[0].body.expectedUpdatedAt,course.updatedAt);scenario.conflict=false;
  await page.getByRole('region',{name:'课程列表',exact:true}).locator('tr').filter({hasText:'公共创作课'}).getByRole('button',{name:'归档',exact:true}).click();const archive=page.getByRole('dialog',{name:'归档课程',exact:true});await archive.getByRole('checkbox').check();await archive.getByRole('button',{name:'确认执行',exact:true}).click();await archive.waitFor({state:'hidden'});assert.ok(writes[1].p.endsWith('/status'));assert.deepEqual(Object.keys(writes[1].body).sort(),['expectedUpdatedAt','status']);
  await page.getByRole('region',{name:'课程列表',exact:true}).locator('tr').filter({hasText:'公共创作课'}).getByRole('button',{name:'删除',exact:true}).click();const removal=page.getByRole('dialog',{name:'删除课程',exact:true});await removal.getByRole('checkbox').check();await removal.getByRole('button',{name:'确认执行',exact:true}).click();await removal.getByRole('alert').waitFor();assert.equal(writes.length,2);await removal.getByRole('button',{name:'关闭',exact:true}).click();
  const download=page.waitForEvent('download');await page.getByRole('button',{name:'导出学情',exact:true}).click();const file=await download;assert.equal(file.suggestedFilename(),'starpage-learning-analytics.csv');assert.equal(downloads[0].authorization,true);
  scenario.permissions=['courses.read'];await page.goto('http://starpage.test/courses');await page.getByRole('button',{name:'预览课时',exact:true}).first().waitFor();assert.equal(await page.getByRole('button',{name:'新建课程',exact:true}).count(),0);assert.equal(await page.getByRole('button',{name:'导出学情',exact:true}).count(),0);assert.equal(await page.getByRole('button',{name:'编辑课程',exact:true}).count(),0);
  assert.deepEqual(errors,[]);t.diagnostic(JSON.stringify({measures,writes:writes.length,downloads:downloads.length,fontEvidence}));
});

test('计费构建：九分区、金额时间、完整价格恢复及退款核对', {timeout:60000}, async t=>{
 const browser=await chromium.launch({executablePath:await browserExecutable(),headless:true});t.after(()=>browser.close());
 const context=await browser.newContext({viewport:{width:1440,height:1000},locale:'zh-CN',timezoneId:'Asia/Shanghai'});const page=await context.newPage();page.setDefaultTimeout(10000);
 const errors=[],writes=[],measures=[],requests=[];page.on('pageerror',error=>errors.push(error.message));const scenario={unknown:false,permissions:['*'],failTab:'',refundStage:'refund_finance_approved'};
 const order={id:'order-test',productName:'测试积分订单',userId:'user-test',userName:'测试用户',kind:'points',amountCents:1299,points:300,status:'paid',createdAt:'2026-11-12T00:00:00Z'};
 const approval={...order,id:'approval-test',productName:'退款复核订单',status:'refund_finance_approved',refundFirstApprovedById:'finance-self',refundFirstApprovedBy:'测试财务'};
 const plan={id:'enjoy',name:'测试会员套餐',priceCents:2999,originalPriceCents:3999,period:'月',level:2,tagline:'创作服务',benefits:['完整权益说明，不应截断为短标签'],enabled:true,highlight:true};
 const price={capability:'image',name:'图像生成',points:20,memberPoints:10,version:5,modelPrices:{model:{points:30,memberPoints:15}},resolutionPrices:{'2k':{points:50,memberPoints:25}}};
 const coupon={id:'coupon-test',code:'TEST-COUPON',name:'测试优惠券',kind:'fixed',value:1234,minAmountCents:2000,maxDiscountCents:0,startsAt:'2026-11-12T00:00:00Z',endsAt:'2026-11-13T00:00:00Z',totalQuota:100,usedCount:3,perUserLimit:1,enabled:true};
 const invoice={id:'invoice-test',title:'测试抬头',orderId:'order-test',userId:'user-test',amountCents:1299,email:'invoice@example.invalid',taxNumber:'TEST',status:'issued'};
 const physical={id:'print-test',title:'测试实体星页',productName:'测试印刷订单',userId:'user-test',billingOrderId:'print-payment',copies:1,amountCents:4000,status:'production'};
 const invite={id:'invite-test',code:'TEST-INVITE',inviterId:'one',inviteeId:'two',reward:50,status:'blocked',risk:'medium'};
 const recon={items:[{userId:'user-test',nickname:'测试账户',balance:80,held:0,ledgerBalance:80,ledgerHeld:0,balanceMatches:true,heldMatches:true,settled:20,refunded:10}],accounts:1,discrepancies:0,totalSettled:20};
 const channel={id:'channel-test',name:'测试渠道',code:'CHANNEL',commissionPercent:10,salesCents:1299,commissionCents:130,users:3,paidOrders:1,enabled:true};
 const dist=path.resolve(__dirname,'../dist');await context.route('**/*',async route=>{
  const req=route.request(),url=new URL(req.url()),p=url.pathname;if(url.origin!=='http://starpage.test')return route.abort();
  if(p.startsWith('/api/')){requests.push(req.method()+' '+p);let data={},status=200;
   if(p.endsWith('/auth/me'))data={id:'finance-self',displayName:'测试财务',role:'finance',permissions:scenario.permissions};
   else if(p.endsWith('/public/config'))data={environment:'test'};
   else if(req.method()!=='GET'){const body=req.postDataJSON();writes.push({p,body});data=p.includes('refund')?{...order,status:'refunded'}:{};if(scenario.unknown)status=503;}
   else if(p.endsWith('/pricing/versions'))data=[{id:'version-2',capability:'image',version:2,points:12,memberPoints:6,modelPrices:{oldmodel:{points:18,memberPoints:9}},resolutionPrices:{'4k':{points:24,memberPoints:12}},createdBy:'先前配置者'}];
   else if(p.includes('/points/users/'))data={account:{balance:80,held:0},total:1,page:1,pageSize:50,items:[{id:'ledger-test',type:'settle',amount:0,balanceAfter:80,heldAfter:0,scene:'任务结算',refId:'job-test'}]};
   else if(p.endsWith('/points/reconciliation'))data=recon;
   else if(p.endsWith('/print/orders'))data=[physical];
   else if(p.endsWith('/orders'))data=[order,approval,{...order,id:'pending-test',productName:'待支付测试订单',status:'pending'}];
   else if(p.endsWith('/invoices'))data=[invoice,{...invoice,id:'void-test',title:'作废测试抬头',status:'void'}];
   else if(p.endsWith('/plans'))data=[plan];else if(p.endsWith('/pricing'))data=[price];else if(p.endsWith('/coupons'))data=[coupon];else if(p.endsWith('/channels'))data=[channel];else if(p.endsWith('/invites'))data=[invite];else status=404;
   if(scenario.failTab&&p.endsWith(scenario.failTab)&&req.method()==='GET')status=503;
   return route.fulfill({status,contentType:'application/json',body:JSON.stringify(status===200?{code:0,data,message:'ok',requestId:'billing-test'}:{code:1504,message:'测试结果未确认',requestId:'billing-test'})});
  }
  const file=path.resolve(dist,p.startsWith('/assets/')?p.slice(1):'index.html');if(!file.startsWith(dist+path.sep))return route.abort();return route.fulfill({body:await fs.readFile(file),contentType:file.endsWith('.js')?'text/javascript':file.endsWith('.css')?'text/css':'text/html'});
 });await page.addInitScript(token=>localStorage.setItem('starpage.admin.accessToken',token),randomUUID());
 const shot=async name=>{if(process.env.STARPAGE_BROWSER_OUTPUT){await fs.mkdir(process.env.STARPAGE_BROWSER_OUTPUT,{recursive:true});await page.screenshot({path:path.join(process.env.STARPAGE_BROWSER_OUTPUT,name+'.png')});}};
 const selectTab=async name=>{await page.getByRole('navigation',{name:'计费分区',exact:true}).getByRole('button',{name,exact:true}).click();await page.locator('.billing-table tbody tr').first().waitFor();};
 await page.goto('http://starpage.test/billing');await page.getByRole('button',{name:'直接退款',exact:true}).waitFor();assert.equal(requests.includes('GET /api/admin/v1/invoices'),false);assert.ok((await page.locator('.billing-summary').innerText()).includes('¥12.99'));await shot('admin-billing-orders-desktop');
 const fontCdp=await context.newCDPSession(page);await fontCdp.send('DOM.enable');await fontCdp.send('CSS.enable');const doc=await fontCdp.send('DOM.getDocument');const {nodeId}=await fontCdp.send('DOM.querySelector',{nodeId:doc.root.nodeId,selector:'.billing-console h2'});const {fonts}=await fontCdp.send('CSS.getPlatformFontsForNode',{nodeId});if(process.platform==='win32')assert.ok(fonts.some(f=>f.familyName==='Microsoft YaHei'));await fontCdp.detach();
 for(const tab of ['订单','实体书','发票','套餐与权益','能力价格','优惠券','渠道分销','积分对账','邀请审核']){await selectTab(tab);for(const width of [1440,1024,768,390]){await page.setViewportSize({width,height:1000});assert.equal(await page.evaluate(()=>document.documentElement.scrollWidth),width,tab+' 溢出');measures.push({tab,width});}if(tab==='订单')await shot('admin-billing-orders-mobile');}
 await page.setViewportSize({width:1440,height:1000});await selectTab('优惠券');await page.getByRole('button',{name:'编辑配置',exact:true}).click();const edit=page.getByRole('dialog',{name:'编辑配置',exact:true});assert.equal(await edit.getByLabel('开始时间（本地）',{exact:true}).inputValue(),'2026-11-12T08:00');assert.equal(await edit.getByLabel('优惠值：百分比或元',{exact:true}).inputValue(),'12.34');await edit.getByLabel('优惠值：百分比或元',{exact:true}).fill('12.345');await edit.getByRole('checkbox').check();await edit.getByRole('button',{name:'确认执行',exact:true}).click();await edit.getByRole('alert').waitFor();assert.equal(writes.length,0);await edit.getByLabel('优惠值：百分比或元',{exact:true}).fill('12.99');await edit.getByRole('checkbox').check();await edit.getByRole('button',{name:'确认执行',exact:true}).click();await edit.waitFor({state:'hidden'});assert.equal(writes[0].body.value,1299);assert.equal(writes[0].body.startsAt,'2026-11-12T00:00:00.000Z');
 await selectTab('能力价格');await page.getByRole('button',{name:'历史价格',exact:true}).click();const history=page.getByRole('dialog',{name:'历史价格版本',exact:true});await history.getByRole('button',{name:'恢复此版本',exact:true}).click();const restore=page.getByRole('dialog',{name:'恢复价格版本',exact:true});assert.equal(await restore.getByLabel('模型价格：模型 ID=标准/会员',{exact:true}).inputValue(),'oldmodel=18/9');await restore.getByRole('checkbox').check();await restore.getByRole('button',{name:'确认执行',exact:true}).click();await restore.waitFor({state:'hidden'});assert.equal(writes[1].body.resolutionPrices['4k'].points,24);assert.equal(writes[1].body.expectedVersion,5);
 await selectTab('订单');await page.getByRole('button',{name:'独立复核',exact:true}).click();const review=page.getByRole('dialog',{name:'退款审批',exact:true});await review.getByRole('combobox',{name:'审批决定',exact:true}).selectOption('approve');await review.getByLabel('审批说明',{exact:true}).fill('核对当前退款');await review.getByRole('checkbox').check();await review.getByRole('button',{name:'确认执行',exact:true}).click();await review.getByRole('alert').waitFor();assert.equal(writes.length,2);await review.getByRole('button',{name:'关闭',exact:true}).click();await page.getByRole('dialog',{name:'放弃未保存内容？',exact:true}).getByRole('button',{name:'放弃修改',exact:true}).click();
 await page.getByRole('button',{name:'直接退款',exact:true}).click();const refund=page.getByRole('dialog',{name:'登记直接退款',exact:true});await refund.getByLabel('操作原因',{exact:true}).fill('已核实内部退款依据');await refund.getByRole('checkbox').check();await shot('admin-billing-refund-dialog');scenario.unknown=true;await refund.getByRole('button',{name:'确认执行',exact:true}).click();await refund.getByRole('button',{name:'查询最新记录',exact:true}).waitFor();const written=writes.length;await page.reload();await page.getByRole('dialog',{name:'登记直接退款',exact:true}).getByRole('button',{name:'查询最新记录',exact:true}).click();await refund.getByRole('button',{name:'已核对，关闭本次操作',exact:true}).click();assert.equal(writes.length,written);scenario.unknown=false;
 await selectTab('积分对账');await page.getByRole('button',{name:'查看账本',exact:true}).click();const ledger=page.getByRole('dialog',{name:'用户积分账本',exact:true});await ledger.getByText('job-test',{exact:true}).waitFor();await shot('admin-billing-ledger');await ledger.getByRole('button',{name:'关闭对话框',exact:true}).click();
 await selectTab('发票');assert.equal(await page.locator('tr').filter({hasText:'作废测试抬头'}).getByRole('button',{name:'登记开具',exact:true}).count(),0);await page.locator('tr').filter({hasText:'测试抬头'}).first().getByRole('button',{name:'查看详情',exact:true}).click();const detail=page.getByRole('dialog',{name:'记录详情',exact:true});await detail.getByText('发票开具与交付状态为平台登记记录，当前未提供真实税务发票下载。',{exact:true}).waitFor();await detail.getByRole('button',{name:'关闭',exact:true}).click();
 scenario.failTab='/invoices';await page.getByRole('button',{name:'刷新当前分区',exact:true}).click();await page.getByRole('button',{name:'重新读取分区',exact:true}).waitFor();assert.equal(await page.getByRole('region',{name:'计费记录列表',exact:true}).locator('tbody tr').count(),2);scenario.failTab='';await page.getByRole('button',{name:'重新读取分区',exact:true}).click();await page.getByRole('button',{name:'重新读取分区',exact:true}).waitFor({state:'hidden'});
 await selectTab('套餐与权益');await page.getByRole('button',{name:'编辑配置',exact:true}).click();const fullBenefit='完整权益说明'.repeat(20);await edit.getByLabel('权益说明，每行一条',{exact:true}).fill(fullBenefit);await edit.getByLabel('售价（元）',{exact:true}).fill('29.99');await edit.getByRole('checkbox').check();await edit.getByRole('button',{name:'确认执行',exact:true}).click();await edit.waitFor({state:'hidden'});assert.equal(writes.at(-1).body.benefits[0],fullBenefit);assert.equal(writes.at(-1).body.priceCents,2999);
 await selectTab('实体书');await page.getByRole('button',{name:'发货',exact:true}).click();const shipping=page.getByRole('dialog',{name:'发货登记',exact:true});const beforeShip=writes.length;await shipping.getByRole('checkbox').check();await shipping.getByRole('button',{name:'确认执行',exact:true}).click();await shipping.getByRole('alert').waitFor();assert.equal(writes.length,beforeShip);await shipping.getByLabel('物流公司',{exact:true}).fill('测试物流');await shipping.getByLabel('运单号',{exact:true}).fill('TEST-TRACKING');await shipping.getByRole('checkbox').check();await shipping.getByRole('button',{name:'确认执行',exact:true}).click();await shipping.waitFor({state:'hidden'});assert.equal(writes.at(-1).body.trackingNo,'TEST-TRACKING');
 await selectTab('发票');await page.getByRole('button',{name:'交付登记',exact:true}).click();const delivery=page.getByRole('dialog',{name:'登记发票交付',exact:true});await delivery.getByRole('combobox',{name:'交付方式',exact:true}).selectOption('express');await delivery.getByLabel('运单号（快递必填）',{exact:true}).fill('INVOICE-TRACKING');await delivery.getByRole('checkbox').check();await delivery.getByRole('button',{name:'确认执行',exact:true}).click();await delivery.waitFor({state:'hidden'});assert.equal(writes.at(-1).body.deliveryType,'express');
 scenario.permissions=['billing.read','audit.read'];await page.goto('http://starpage.test/billing');await page.getByRole('button',{name:'查看详情',exact:true}).first().waitFor();assert.equal(await page.getByRole('button',{name:'直接退款',exact:true}).count(),0);await selectTab('优惠券');assert.equal(await page.getByRole('button',{name:'新增优惠券',exact:true}).count(),0);
 assert.deepEqual(errors,[]);t.diagnostic(JSON.stringify({measures,writes:writes.length,fonts:fonts.map(f=>f.familyName)}));
});

test('AI 配置与任务构建：全部分区、成本确认、结果恢复及只读权限', {timeout:60000}, async t=>{
 const browser=await chromium.launch({executablePath:await browserExecutable(),headless:true});t.after(()=>browser.close());
 const context=await browser.newContext({viewport:{width:1440,height:1000},locale:'zh-CN'});const page=await context.newPage();page.setDefaultTimeout(10000);
 const failures=[],measures=[],requests=[],writes=[],fontsUsed=[];page.on('pageerror',error=>failures.push(error.message));
 const state={permissions:['*'],unknown:false,readError:false,retryKey:'',cancelled:false};
 const provider={id:'provider-test',name:'测试模型渠道',kind:'gateway',status:'healthy',priority:1,capacity:20,keyConfigured:true,baseUrl:'https://provider.example.invalid',models:['model-test'],circuitState:'open',circuitFailures:3,lastCheckedAt:'2026-01-01T00:00:00Z'};
 const model={id:'model-test',providerId:provider.id,name:'测试图像模型',capabilities:['image','image_edit'],enabled:true,weight:50,upstreamCostMicros:123456};
 const catalog={voices:[{id:'voice-test',name:'测试音色',description:'清晰的旁白',style:'平静',providerVoiceId:'upstream-voice',premium:false,enabled:true}],music:[{id:'music-test',title:'测试背景音乐',mood:'轻快',copyrightStatus:'授权有效',providerTrackId:'track-test',premium:false,enabled:true}],styles:[{id:'style-test',name:'测试水彩',category:'插画',prompt:'柔和水彩',tags:['水彩'],version:2,enabled:true}]};
 const presets=[{id:'preset-test',name:'故事模板',prompt:'写一个关于合作的故事',description:'教学模板',toolKey:'',official:true,createdAt:'2026-01-01T00:00:00Z'}];
 const themes=[{id:'theme-test',name:'探索星空',faction:'探索者',description:'原创卡牌主题',prompt:'明亮的星空',color:'#8060aa',tags:['星空'],enabled:true,version:1}];
 const job=(id='failed-test',status='failed')=>({id,ownerId:'owner-test',workId:'work-test',capability:'image',model:'model-test',provider:'provider-test',status,progress:status==='running'?50:0,attempts:2,cost:10,originalCost:10,stage:'测试阶段',queueName:'image',input:{prompt:'测试创作内容'},createdAt:'2026-01-01T00:00:00Z',error:status==='failed'?'上游暂时不可用':''});
 const dist=path.resolve(__dirname,'../dist');await context.route('**/*',async route=>{
  const request=route.request(),url=new URL(request.url()),p=url.pathname;if(url.origin!=='http://starpage.test')return route.abort();
  if(p.startsWith('/api/')){requests.push(`${request.method()} ${p}${url.search}`);let data={},status=200;
   if(p.endsWith('/auth/me'))data={id:'ai-admin',displayName:'测试运营员',role:'operator',permissions:state.permissions};
   else if(p.endsWith('/public/config'))data={environment:'test'};
   else if(request.method()!=='GET'){
    const body=request.postDataJSON();writes.push({path:p,body});if(p.endsWith('/retry')){state.retryKey=body.requestKey;data={...job('created-retry','queued'),cost:12,retryOf:'failed-test',retryRequestKey:state.retryKey};}else if(p.endsWith('/cancel')){state.cancelled=true;data=job('running-test','canceled');}else data={};if(state.unknown)status=503;
   }else if(p==='/api/admin/v1/ai/providers')data={providers:[provider],models:[model]};
   else if(p==='/api/admin/v1/ai/catalog'){data=catalog;if(state.readError)status=503;}
   else if(p==='/api/admin/v1/ai/presets')data=presets;
   else if(p==='/api/admin/v1/card-themes')data=themes;
   else if(p.endsWith('/retry-estimate'))data={cost:12,originalCost:15,balance:100,held:0,canRun:true,sufficient:true,model:'model-test',provider:'provider-test'};
   else if(p==='/api/admin/v1/jobs'){
    const pageNumber=Number(url.searchParams.get('page')||1);
    data=url.searchParams.has('requestKey')?{items:state.retryKey?[{...job('created-retry','queued'),retryOf:'failed-test',retryRequestKey:state.retryKey}]:[],total:1,page:1,pageSize:20}:{items:pageNumber===1?[job(),job('running-test',state.cancelled?'canceled':'running')]:[job('historical-'+pageNumber)],total:235,page:pageNumber,pageSize:20};
   }else if(p.startsWith('/api/admin/v1/jobs/'))data=job(p.split('/').at(-1));else status=404;
   return route.fulfill({status,contentType:'application/json',body:JSON.stringify(status===200?{code:0,data,message:'ok',requestId:'ai-browser-test'}:{code:1504,message:'测试：结果未确认',requestId:'ai-browser-test'})});
  }
  const asset=path.resolve(dist,p.startsWith('/assets/')?p.slice(1):'index.html');if(!asset.startsWith(dist+path.sep))return route.abort();return route.fulfill({body:await fs.readFile(asset),contentType:asset.endsWith('.js')?'text/javascript':asset.endsWith('.css')?'text/css':'text/html'});
 });await page.addInitScript(token=>localStorage.setItem('starpage.admin.accessToken',token),randomUUID());
 const fontCheck=async selector=>{const cdp=await context.newCDPSession(page);await cdp.send('DOM.enable');await cdp.send('CSS.enable');const doc=await cdp.send('DOM.getDocument');const {nodeId}=await cdp.send('DOM.querySelector',{nodeId:doc.root.nodeId,selector});const {fonts}=await cdp.send('CSS.getPlatformFontsForNode',{nodeId});fontsUsed.push({selector,fonts:fonts.map(font=>font.familyName)});if(process.platform==='win32')assert.ok(fonts.some(font=>font.familyName==='Microsoft YaHei'));await cdp.detach();};
 const shot=async name=>{if(process.env.STARPAGE_BROWSER_OUTPUT){await fs.mkdir(process.env.STARPAGE_BROWSER_OUTPUT,{recursive:true});await page.screenshot({path:path.join(process.env.STARPAGE_BROWSER_OUTPUT,name+'.png')});}if(name==='admin-ai-providers-desktop'||name==='admin-jobs-desktop')await fontCheck('.ai-console h2');};
 const widths=async name=>{for(const width of [1440,1024,768,390]){await page.setViewportSize({width,height:1000});const scroll=await page.evaluate(()=>document.documentElement.scrollWidth);assert.equal(scroll,width,name+' 溢出');measures.push({name,width});}};
 await page.goto('http://starpage.test/ai');await page.getByRole('button',{name:'配置供应商',exact:true}).waitFor();await shot('admin-ai-providers-desktop');await widths('供应商');await shot('admin-ai-providers-mobile');await page.setViewportSize({width:1440,height:1000});
 await page.getByRole('button',{name:'配置供应商',exact:true}).click();const providerDialog=page.getByRole('dialog',{name:'配置供应商',exact:true});assert.equal(await providerDialog.getByRole('combobox',{name:'明确重置熔断状态',exact:true}).inputValue(),'false');await providerDialog.getByRole('spinbutton',{name:'配置容量',exact:true}).fill('30');await providerDialog.getByRole('checkbox').check();await providerDialog.getByRole('button',{name:'保存配置',exact:true}).click();await providerDialog.waitFor({state:'hidden'});assert.equal(writes[0].body.resetCircuit,false);assert.equal(writes[0].body.capacity,30);
 await page.getByRole('button',{name:'模型映射',exact:true}).click();await page.getByText('测试图像模型',{exact:true}).waitFor();await widths('模型映射');await page.setViewportSize({width:1440,height:1000});await page.getByRole('button',{name:'编辑配置',exact:true}).click();const modelDialog=page.getByRole('dialog',{name:'配置模型',exact:true});assert.equal(await modelDialog.getByRole('textbox',{name:'单次上游成本（元，最多 6 位小数）',exact:true}).inputValue(),'0.123456');await modelDialog.getByRole('textbox',{name:'单次上游成本（元，最多 6 位小数）',exact:true}).fill('0.654321');await modelDialog.getByRole('checkbox').check();state.unknown=true;await modelDialog.getByRole('button',{name:'保存配置',exact:true}).click();await modelDialog.getByRole('button',{name:'读取服务器配置',exact:true}).click();await modelDialog.getByRole('button',{name:'已核对，关闭操作',exact:true}).click();assert.equal(writes[1].body.upstreamCostMicros,654321);state.unknown=false;
 await page.getByRole('button',{name:'音色 · 音乐 · 风格',exact:true}).click();await page.getByText('测试背景音乐',{exact:true}).waitFor();assert.ok((await page.locator('body').innerText()).includes('版权：授权有效'));await widths('音色音乐风格');await page.setViewportSize({width:1440,height:1000});await page.locator('tr').filter({hasText:'测试背景音乐'}).getByRole('button',{name:'编辑配置',exact:true}).click();const musicDialog=page.getByRole('dialog',{name:'配置音乐',exact:true});assert.equal(await musicDialog.getByRole('textbox',{name:'版权状态说明',exact:true}).inputValue(),'授权有效');await musicDialog.getByRole('button',{name:'关闭',exact:true}).click();
 state.readError=true;await page.getByRole('button',{name:'刷新当前配置',exact:true}).click();await page.getByRole('button',{name:'重新读取配置',exact:true}).waitFor();state.readError=false;await page.getByRole('button',{name:'重新读取配置',exact:true}).click();await page.getByRole('button',{name:'重新读取配置',exact:true}).waitFor({state:'hidden'});
 await page.getByRole('button',{name:'提示词模板',exact:true}).click();await page.getByText('故事模板',{exact:true}).waitFor();await widths('提示词模板');await page.setViewportSize({width:1440,height:1000});await page.getByRole('button',{name:'新建模板',exact:true}).click();const presetDialog=page.getByRole('dialog',{name:'新增提示词模板',exact:true});await presetDialog.getByRole('textbox',{name:'模板名称',exact:true}).fill('未保存模板');await presetDialog.getByRole('button',{name:'关闭',exact:true}).click();await page.getByRole('dialog',{name:'放弃未保存配置？',exact:true}).getByRole('button',{name:'放弃修改',exact:true}).click();
 await page.getByRole('button',{name:'卡牌主题',exact:true}).click();await page.getByText('探索星空',{exact:true}).waitFor();await widths('卡牌主题');await page.setViewportSize({width:1440,height:1000});await page.getByRole('button',{name:'编辑配置',exact:true}).click();await shot('admin-ai-theme-dialog');await page.getByRole('dialog',{name:'配置卡牌主题',exact:true}).getByRole('button',{name:'关闭',exact:true}).click();
 await page.goto('http://starpage.test/jobs');await page.getByRole('button',{name:'查看任务',exact:true}).first().waitFor();await page.getByRole('checkbox',{name:'每 5 秒刷新'}).uncheck();await shot('admin-jobs-desktop');await widths('任务列表');await shot('admin-jobs-mobile');await page.setViewportSize({width:1440,height:1000});assert.ok((await page.locator('body').innerText()).includes('共 235 条匹配任务'));await page.getByRole('button',{name:'下一页',exact:true}).click();await page.getByText('historical-2',{exact:true}).waitFor();await page.getByRole('button',{name:'上一页',exact:true}).click();await page.getByRole('button',{name:'重试',exact:true}).click();const retryDialog=page.getByRole('dialog',{name:'重试生成任务',exact:true});await retryDialog.getByText('12',{exact:true}).waitFor();await retryDialog.getByRole('textbox',{name:'操作原因',exact:true}).fill('修复上游后重试');await retryDialog.getByRole('checkbox').check();await shot('admin-job-retry-dialog');state.unknown=true;await retryDialog.getByRole('button',{name:'确认执行',exact:true}).click();await retryDialog.getByRole('button',{name:'查询服务器结果',exact:true}).waitFor();const writeCount=writes.length;assert.equal(writes.at(-1).body.expectedCost,12);
 await page.reload();await page.getByRole('dialog',{name:'重试生成任务',exact:true}).getByRole('button',{name:'查询服务器结果',exact:true}).click();await retryDialog.getByText(/created-retry/).waitFor();await retryDialog.getByRole('button',{name:'已核对，关闭本次操作',exact:true}).click();assert.equal(writes.length,writeCount);state.unknown=false;
 await page.getByRole('button',{name:'取消任务',exact:true}).click();const cancelDialog=page.getByRole('dialog',{name:'取消生成任务',exact:true});await cancelDialog.getByRole('textbox',{name:'操作原因',exact:true}).fill('取消测试任务');await cancelDialog.getByRole('checkbox').check();await cancelDialog.getByRole('button',{name:'确认执行',exact:true}).click();await cancelDialog.waitFor({state:'hidden'});assert.equal(state.cancelled,true);
 state.permissions=['ai.read','jobs.read'];await page.goto('http://starpage.test/jobs');await page.getByRole('button',{name:'查看任务',exact:true}).first().waitFor();assert.equal(await page.getByRole('button',{name:'重试',exact:true}).count(),0);await page.goto('http://starpage.test/ai');await page.getByRole('button',{name:'查看配置',exact:true}).waitFor();assert.equal(await page.getByRole('button',{name:'配置供应商',exact:true}).count(),0);
 assert.deepEqual(failures,[]);t.diagnostic(JSON.stringify({measures,fontsUsed,writes:writes.length,retryRequests:writes.filter(write=>write.path.endsWith('/retry')).length}));
});

test('内容管理构建：准确快照、分类、审核及举报恢复', { timeout:60000 }, async t=>{
 const browser=await chromium.launch({executablePath:await browserExecutable(),headless:true});t.after(()=>browser.close());
 const context=await browser.newContext({viewport:{width:1440,height:1000},locale:'zh-CN'});const page=await context.newPage();page.setDefaultTimeout(10000);
 const errors=[],requests=[],measurements=[];page.on('pageerror',error=>errors.push(error.message));
 const state={permissions:['*'],writes:0,unconfirmed:false,previewError:false,queueError:false};
 const work={id:'work-test',ownerId:'owner-test',ownerName:'测试作者',title:'星页测试作品',type:'book',status:'published',updatedAt:'2026-01-01T00:00:00Z',createdAt:'2026-01-01T00:00:00Z',tags:['成长'],style:'水彩',ageRange:'6–8岁',pageCount:2,viewCount:25,likeCount:3,favoriteCount:2};
 const bookPage=(text,index=0)=>({id:'page-'+index,index,kind:'page',ratio:'4:3',background:'',backgroundColor:'#fff8e8',narration:'旁白 '+text,objects:[{id:'text-'+index,type:'text',x:80,y:80,width:800,height:120,visible:true,rotation:0,zIndex:1,name:'文字',props:{text,fontFamily:'Microsoft YaHei',fontSize:42,color:'#32254a'}}]});
 const publication={id:'pub-exact',workId:'work-test',kind:'book',title:work.title,authorId:'owner-test',authorName:'测试作者',revision:2,status:'pending',createdAt:work.createdAt,pages:[bookPage('快照原文'),bookPage('快照第二页',1)]};
 const review={id:'review-test',workId:'work-test',publicationId:'pub-exact',title:'待审星页',authorName:'测试作者',status:'pending',risk:'low',submittedAt:work.createdAt,machineStatus:'queued'};
 let originalReviewRequest=null,originalModerationRequest=null;
 const report={id:'report-test',publicationId:'pub-exact',workId:'work-test',publicationTitle:'被举报星页',reporterName:'测试读者',reporterId:'reader-test',reason:'内容待核实',detail:'请核实第二页说明',status:'processing',createdAt:work.createdAt,updatedAt:work.updatedAt,evidence:['http://starpage.test/test-image.svg']};
 const dist=path.resolve(__dirname,'../dist');
 await context.route('**/*',async route=>{
  const request=route.request(),url=new URL(request.url()),p=url.pathname; if(url.origin!=='http://starpage.test')return route.abort();
  if(p==='/test-image.svg')return route.fulfill({contentType:'image/svg+xml',body:'<svg xmlns="http://www.w3.org/2000/svg" width="400" height="300"><rect width="400" height="300" fill="#f4dcbb"/><circle cx="200" cy="130" r="70" fill="#8b6aca"/></svg>'});
  if(p.startsWith('/api/')){
   requests.push(`${request.method()} ${p}`);let data={},status=200;
   if(p.endsWith('/auth/me'))data={id:'admin-test',displayName:'测试审核员',role:'reviewer',permissions:state.permissions};
   else if(p.endsWith('/public/config'))data={environment:'test'};
   else if(request.method()!=='GET'){
    state.writes++;status=state.unconfirmed?503:200;data=p.endsWith('/batch')?{requested:1,succeeded:1,failed:0,errors:[]}:work;
    if(p.includes('/reviews/')){const body=request.postDataJSON();assert.equal(body.publicationId,review.publicationId);assert.ok(body.requestKey);originalReviewRequest={requestKey:body.requestKey,workId:review.workId,operation:p.endsWith('/approve')?'approve':'reject',review:{...review,status:p.endsWith('/approve')?'approved':'rejected'}};}
    if(/\/works\/[^/]+\/(takedown|restore)$/.test(p)){const body=request.postDataJSON(),id=p.split('/').at(-2),operation=p.split('/').at(-1);assert.ok(body.requestKey);assert.equal(body.expectedUpdatedAt,work.updatedAt);originalModerationRequest={requestKey:body.requestKey,operation,targetIds:[id],updatedAt:work.updatedAt,work:{...work,id,status:operation==='restore'?'published':'draft'}};}
    if(p==='/api/admin/v1/reports/batch'){const body=request.postDataJSON();assert.ok(body.requestKey);report.status=body.action==='processing'?'processing':body.action==='reject'?'rejected':'resolved';report.resolution=body.resolution;report.updatedAt='2026-01-01T00:00:01Z';originalModerationRequest={requestKey:body.requestKey,operation:'batch_report',targetIds:body.reportIds,updatedAt:report.updatedAt,batch:data};}
   }
   else if(p==='/api/admin/v1/works')data=Array.from({length:26},(_,i)=>({...work,id:'work-'+i,title:i?'星页作品 '+i:work.title}));
   else if(p.endsWith('/works/trash'))data=[{...work,id:'trash-test',status:'archived',deletedAt:work.updatedAt}];
   else if(p.includes('/publication-commands/'))data=originalReviewRequest;
   else if(p.startsWith('/api/admin/v1/moderation-commands/'))data=originalModerationRequest;
   else if(p.startsWith('/api/admin/v1/works/'))data={work:{...work,id:p.split('/').at(-1)},document:{pages:[bookPage('草稿文字')]},publication,publicPublicationId:'pub-exact',restorablePublicationId:'pub-previous'};
   else if(p==='/api/admin/v1/series')data=[{series:{id:'same-author',ownerId:'owner-test',title:'同作者系列'}},{series:{id:'foreign-author',ownerId:'other',title:'其他作者系列'}}];
   else if(p.startsWith('/api/admin/v1/publications/')){data=publication;if(state.previewError)status=503;}
   else if(p==='/api/admin/v1/reviews'){data=[review];if(state.queueError)status=503;}
   else if(p==='/api/admin/v1/moderation')data=[{id:'asset-review',assetId:'asset',ownerId:'owner-test',ownerName:'测试作者',name:'测试插画',kind:'image',url:'http://starpage.test/test-image.svg',mimeType:'image/svg+xml',size:400,status:'pending',risk:'low',createdAt:work.createdAt}];
   else if(p==='/api/admin/v1/reports')data=['all',report.status].includes(url.searchParams.get('status'))?[report]:[];
   else status=404;
   return route.fulfill({status,contentType:'application/json',body:JSON.stringify(status===200?{code:0,data,message:'ok',requestId:'content-test'}:{code:1504,message:'测试读取或写入失败',requestId:'content-test'})});
  }
  const asset=path.resolve(dist,p.startsWith('/assets/')?p.slice(1):'index.html');if(!asset.startsWith(dist+path.sep))return route.abort();return route.fulfill({body:await fs.readFile(asset),contentType:asset.endsWith('.js')?'text/javascript':asset.endsWith('.css')?'text/css':'text/html'});
 });
 await page.addInitScript(token=>localStorage.setItem('starpage.admin.accessToken',token),randomUUID());
 const screenshot=async name=>{if(process.env.STARPAGE_BROWSER_OUTPUT){await fs.mkdir(process.env.STARPAGE_BROWSER_OUTPUT,{recursive:true});await page.screenshot({path:path.join(process.env.STARPAGE_BROWSER_OUTPUT,name+'.png')});}};
 const widths=async route=>{for(const width of [1440,1024,768,390]){await page.setViewportSize({width,height:1000});const scrollWidth=await page.evaluate(()=>document.documentElement.scrollWidth);assert.equal(scrollWidth,width,route+' 整页溢出');measurements.push({route,width,scrollWidth});}};
 await page.goto('http://starpage.test/works');await page.getByRole('button',{name:'查看详情',exact:true}).first().waitFor().catch(async error=>{t.diagnostic(JSON.stringify({url:page.url(),errors,requests,text:(await page.locator('body').innerText()).slice(0,1200)}));throw error;});await screenshot('admin-works-desktop');await widths('/works');await screenshot('admin-works-mobile');
 await page.setViewportSize({width:1440,height:1000});await page.getByRole('button',{name:'查看详情',exact:true}).first().click();const detail=page.getByRole('dialog',{name:'作品详情',exact:true});
 const canvas=detail.locator('.content-preview-canvas');await canvas.getByText('草稿文字',{exact:true}).waitFor();await detail.getByRole('button',{name:'最新发布快照',exact:true}).click();await canvas.getByText('快照原文',{exact:true}).waitFor();await detail.getByRole('button',{name:'下一页',exact:true}).click();await canvas.getByText('快照第二页',{exact:true}).waitFor();assert.ok((await detail.getByRole('link',{name:'查看公开作品',exact:true}).getAttribute('href')).endsWith('/read/pub-exact'));await screenshot('admin-work-snapshot');
 await detail.getByRole('button',{name:'下架作品',exact:true}).click();const action=page.getByRole('dialog',{name:'下架作品',exact:true});await action.getByRole('textbox',{name:'操作说明',exact:true}).fill('测试下架复核');await action.getByRole('checkbox').check();state.unconfirmed=true;await action.getByRole('button',{name:'确认执行',exact:true}).click();await action.getByRole('button',{name:'查询受影响作品',exact:true}).waitFor();assert.equal(state.writes,1);
 const savedWork=await page.evaluate(()=>JSON.parse(sessionStorage.getItem('starpage.admin.moderation.works.admin-test')));assert.deepEqual(Object.keys(savedWork).sort(),['expectedUpdatedAt','ids','operation','publicationId','requestKey']);originalModerationRequest=null;
 await page.reload();await action.getByRole('button',{name:'查询受影响作品',exact:true}).waitFor();assert.equal(state.writes,1);await action.getByRole('button',{name:'查询受影响作品',exact:true}).click();await action.getByRole('textbox',{name:'上次相同的操作说明',exact:true}).waitFor();assert.equal(await action.getByRole('button',{name:'已核对，更新显示',exact:true}).isDisabled(),true);await widths('/works original recovery');await screenshot('admin-work-original-mobile');
 await page.setViewportSize({width:1440,height:1000});await action.getByRole('textbox',{name:'上次相同的操作说明',exact:true}).fill('测试下架复核');state.unconfirmed=false;await action.getByRole('button',{name:'使用原操作重试',exact:true}).click();await action.getByText('原操作已确认：草稿。',{exact:true}).waitFor();assert.equal(originalModerationRequest.requestKey,savedWork.requestKey);assert.equal(state.writes,2);await action.getByRole('button',{name:'已核对，更新显示',exact:true}).click();await action.waitFor({state:'hidden'});
 await page.getByRole('button',{name:'标签与分类',exact:true}).first().click();const edit=page.getByRole('dialog',{name:'标签与分类',exact:true});await edit.getByRole('option',{name:'同作者系列',exact:true}).waitFor({state:'attached'});assert.equal(await edit.getByRole('option',{name:'其他作者系列',exact:true}).count(),0);await edit.getByRole('button',{name:'关闭',exact:true}).click();
 await page.getByRole('button',{name:'回收站',exact:true}).click();await page.getByRole('button',{name:'彻底删除',exact:true}).click();const purge=page.getByRole('dialog',{name:'彻底删除作品',exact:true});await purge.getByRole('checkbox').check();await purge.getByRole('button',{name:'确认执行',exact:true}).click();await purge.getByRole('alert').waitFor();assert.equal(state.writes,2);await purge.getByRole('button',{name:'关闭',exact:true}).click();
 await page.goto('http://starpage.test/reviews');await page.getByRole('button',{name:'查看并处理',exact:true}).click();let machineDialog=page.getByRole('dialog',{name:'内容复核',exact:true});await machineDialog.getByText('自动审核排队',{exact:false}).waitFor();assert.equal(await machineDialog.getByRole('option',{name:'审核通过',exact:true}).evaluate(option=>option.disabled&&option.hasAttribute('disabled')),true);await screenshot('admin-machine-review-desktop');await widths('/reviews machine queued');await screenshot('admin-machine-review-mobile');await machineDialog.getByRole('button',{name:'关闭',exact:true}).click();review.machineStatus='succeeded';await page.reload();
 await page.goto('http://starpage.test/reviews');await page.getByRole('button',{name:'查看并处理',exact:true}).waitFor();await screenshot('admin-reviews-desktop');await widths('/reviews');await screenshot('admin-reviews-mobile');await page.setViewportSize({width:1440,height:1000});state.previewError=true;await page.getByRole('button',{name:'查看并处理',exact:true}).click();const reviewDialog=page.getByRole('dialog',{name:'内容复核',exact:true});await reviewDialog.getByRole('button',{name:'重试快照预览',exact:true}).waitFor();await reviewDialog.getByRole('combobox',{name:'处理动作',exact:true}).selectOption('approve');await reviewDialog.getByRole('textbox',{name:'处理说明',exact:true}).fill('核对当前快照');await reviewDialog.getByRole('checkbox').check();await reviewDialog.getByRole('button',{name:'确认处理',exact:true}).click();assert.equal(state.writes,2);state.previewError=false;await reviewDialog.getByRole('button',{name:'重试快照预览',exact:true}).click();await reviewDialog.locator('.content-preview-canvas').getByText('快照原文',{exact:true}).waitFor();state.unconfirmed=true;await reviewDialog.getByRole('button',{name:'确认处理',exact:true}).click();await reviewDialog.getByRole('button',{name:'查询最新处理状态',exact:true}).click();await reviewDialog.getByRole('button',{name:'已核对，更新队列',exact:true}).click();await reviewDialog.waitFor({state:'hidden'});assert.equal(state.writes,3);state.unconfirmed=false;
 await page.getByRole('button',{name:'素材审核',exact:true}).click();await page.getByRole('button',{name:'查看并处理',exact:true}).click();await reviewDialog.getByRole('img',{name:'测试插画',exact:true}).waitFor();assert.equal(await reviewDialog.getByRole('img',{name:'测试插画',exact:true}).evaluate(image=>image.complete&&image.naturalWidth>0),true);await reviewDialog.getByRole('button',{name:'关闭',exact:true}).click();
 await page.getByRole('button',{name:'举报管理',exact:true}).click();await page.getByRole('combobox',{name:'处理状态',exact:true}).selectOption('processing');await page.getByRole('button',{name:'查看并处理',exact:true}).click();await reviewDialog.getByRole('img',{name:'举报证据，点击查看原图',exact:true}).waitFor();await reviewDialog.getByRole('button',{name:'关闭',exact:true}).click();await page.getByRole('checkbox',{name:'选择举报report-test',exact:true}).check();await page.getByRole('button',{name:'批量处理举报',exact:true}).click();const batch=page.getByRole('dialog',{name:'批量处理举报',exact:true});await batch.getByRole('combobox',{name:'处理动作',exact:true}).selectOption('resolve');await batch.getByRole('textbox',{name:'处理说明',exact:true}).fill('已核实并完成处理');await batch.getByRole('checkbox').check();state.unconfirmed=true;await batch.getByRole('button',{name:'确认处理',exact:true}).click();await batch.getByRole('button',{name:'查询最新处理状态',exact:true}).waitFor();assert.equal(state.writes,4);
 const savedReport=await page.evaluate(()=>JSON.parse(sessionStorage.getItem('starpage.admin.moderation.reports.admin-test')));assert.deepEqual(Object.keys(savedReport).sort(),['action','ids','operation','requestKey']);await page.reload();await batch.getByRole('button',{name:'查询最新处理状态',exact:true}).waitFor();assert.equal(state.writes,4);await batch.getByRole('button',{name:'查询最新处理状态',exact:true}).click();await batch.getByText('原操作已确认：成功 1，失败 0。',{exact:true}).waitFor();await widths('/reviews original report batch');await screenshot('admin-report-original-mobile');await batch.getByRole('button',{name:'已核对，更新队列',exact:true}).click();await batch.waitFor({state:'hidden'});state.unconfirmed=false;
 state.permissions=['works.read','reviews.read'];await page.goto('http://starpage.test/works');await page.getByRole('button',{name:'查看详情',exact:true}).first().click();await detail.getByText('当前角色可查看作品资料，内容预览需要相应权限。').waitFor();assert.equal(await detail.locator('.content-preview').count(),0);
 assert.deepEqual(errors,[]);t.diagnostic(JSON.stringify({measurements,writeCount:state.writes,exactSnapshotRequests:requests.filter(request=>request==='GET /api/admin/v1/publications/pub-exact').length}));
});
