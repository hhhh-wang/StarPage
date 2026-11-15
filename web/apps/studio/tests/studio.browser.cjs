const test = require('node:test');
const assert = require('node:assert/strict');
const { openApp } = require('./browser-helper.cjs');
const { createFixtures, tools, deferred } = require('./studio-fixtures.cjs');

test('Studio 构建：发布原请求核对、刷新恢复和四档弹窗', { timeout: 45000 }, async t => {
  const fixture=createFixtures();let original,canFind=false,writes=0;
  const app=await openApp(t,async(request,url)=>{
    if(url.pathname==='/api/v1/works/work-1/publish'){
      writes++;const input=request.postDataJSON();assert.ok(input.requestKey);assert.equal(input.expectedRevision,fixture.data.details['work-1'].document.revision);
      original={requestKey:input.requestKey,workId:'work-1',operation:'publish',status:'pending',updatedAt:'2026-03-04T05:06:07Z'};
      fixture.data.details['work-1'].work.status='pending';
      return {status:503,code:1504,message:'发布结果尚未确认'};
    }
    if(url.pathname.startsWith('/api/v1/works/work-1/publication-commands/'))return {data:canFind?original:null};
    return fixture.handleAPI(request,url);
  });
  await fixture.initialize(app.context);const {page}=app;
  await page.goto('http://starpage.test/editor/work-1');await page.locator('.page-surface').waitFor();await page.getByRole('button',{name:'发布',exact:true}).click();
  const publish=page.getByRole('dialog',{name:'发布星页作品',exact:true});await publish.getByRole('button',{name:'提交审核',exact:true}).click();
  let dialog=page.getByRole('dialog',{name:'发布操作核对',exact:true});await dialog.getByRole('button',{name:'查询原操作',exact:true}).waitFor();
  assert.equal(writes,1);assert.equal(await page.getByRole('textbox',{name:'作品标题',exact:true}).isDisabled(),true);assert.equal(await dialog.getByRole('button',{name:'关闭对话框',exact:true}).isDisabled(),true);
  await dialog.getByRole('button',{name:'查询原操作',exact:true}).click();await dialog.getByRole('button',{name:'使用原请求重试',exact:true}).waitFor();assert.equal(writes,1);
  const saved=await page.evaluate(()=>Object.entries(sessionStorage).filter(([key])=>key.startsWith('starpage.publication.')).map(([,value])=>JSON.parse(value)));
  assert.equal(saved.length,1);assert.equal(saved[0].requestKey,original.requestKey);assert.deepEqual(Object.keys(saved[0]).sort(),['expectedRevision','operation','requestKey','workId']);
  await app.checkFonts(['.publication-recovery p']);await app.capture('studio-publication-original-desktop',false);await app.widths('/editor publication original request',dialog);await app.capture('studio-publication-original-mobile',false);
  await page.reload();dialog=page.getByRole('dialog',{name:'发布操作核对',exact:true});await dialog.getByRole('button',{name:'查询原操作',exact:true}).waitFor();assert.equal(writes,1);
  canFind=true;fixture.data.details['work-1'].work.status='published';await dialog.getByRole('button',{name:'查询原操作',exact:true}).click();await dialog.waitFor({state:'hidden'});assert.equal(writes,1);
  assert.equal(await page.evaluate(()=>Object.keys(sessionStorage).filter(key=>key.startsWith('starpage.publication.')).length),0);
  assert.deepEqual(fixture.unexpected,[]);app.finish();
});

test('Studio 构建：历史恢复原请求、失败保留、刷新查询及四档弹窗', { timeout: 45000 }, async t => {
  const fixture = createFixtures();
  const initial = structuredClone(fixture.data.details['work-1'].document);
  let original, allowQuery = false, restores = 0;
  const app = await openApp(t, async (request, url) => {
    if (url.pathname === '/api/v1/works/work-1/versions') return { data: [{ id: 'original-browser-version', revision: initial.revision, label: '观察日记原版本', automatic: false, createdAt: initial.updatedAt }] };
    if (url.pathname === '/api/v1/works/work-1/versions/original-browser-version/restore') {
      restores++;
      const input = request.postDataJSON();
      assert.equal(input.expectedRevision, initial.revision);
      assert.match(input.requestKey, /^[A-Za-z0-9_-]{8,100}$/);
      const document = { ...structuredClone(initial), revision: input.expectedRevision + 1, updatedAt: '2026-03-04T05:06:07Z', meta: { ...initial.meta, title: '已恢复的观察日记' } };
      fixture.data.details['work-1'].document = document;
      original = { requestKey: input.requestKey, workId: 'work-1', operation: 'restore_version', revision: document.revision, updatedAt: document.updatedAt, committedAt: document.updatedAt, document };
      return { status: 503, code: 1504, message: '恢复结果尚未确认' };
    }
    if (url.pathname.startsWith('/api/v1/works/work-1/editor/commands/')) {
      assert.equal(url.pathname.split('/').at(-1), original.requestKey);
      return { data: allowQuery ? original : null };
    }
    return fixture.handleAPI(request, url);
  });
  await fixture.initialize(app.context);
  const { page } = app;
  await page.goto('http://starpage.test/editor/work-1'); await page.locator('.page-surface').waitFor();
  await page.getByRole('button', { name: '版本历史', exact: true }).click();
  let dialog = page.getByRole('dialog', { name: '版本历史', exact: true });
  await dialog.getByText('观察日记原版本', { exact: true }).waitFor();
  page.once('dialog', confirm => confirm.accept());
  await dialog.getByRole('button', { name: '恢复', exact: true }).click();
  await dialog.getByRole('button', { name: '查询原恢复', exact: true }).waitFor();
  assert.equal(restores, 1); assert.equal(await page.getByRole('textbox', { name: '作品标题', exact: true }).inputValue(), initial.meta.title);
  assert.equal(await dialog.getByRole('button', { name: '关闭对话框', exact: true }).isDisabled(), true);
  assert.equal(await dialog.getByRole('button', { name: '恢复', exact: true }).isDisabled(), true);
  await page.keyboard.press('Escape'); assert.equal(await dialog.isVisible(), true);
  await dialog.getByRole('button', { name: '查询原恢复', exact: true }).click();
  await dialog.getByRole('button', { name: '使用原请求重试', exact: true }).waitFor();
  assert.equal(restores, 1);
  const saved = await page.evaluate(() => Object.entries(sessionStorage).filter(([key]) => key.startsWith('starpage.editor.restore.')).map(([, value]) => JSON.parse(value)));
  assert.equal(saved.length, 1); assert.equal(saved[0].requestKey, original.requestKey);
  assert.deepEqual(Object.keys(saved[0]).sort(), ['expectedRevision', 'requestKey', 'versionId']);
  await app.checkFonts(['.editor-inline-error p']); await app.capture('studio-editor-restore-original-desktop', false);
  await app.widths('/editor original restore query', dialog); await app.capture('studio-editor-restore-original-mobile', false);
  await page.reload();
  dialog = page.getByRole('dialog', { name: '版本历史', exact: true });
  await dialog.getByRole('button', { name: '查询原恢复', exact: true }).waitFor();
  assert.equal(restores, 1);
  allowQuery = true; await dialog.getByRole('button', { name: '查询原恢复', exact: true }).click();
  await dialog.waitFor({ state: 'hidden' });
  assert.equal(await page.getByRole('textbox', { name: '作品标题', exact: true }).inputValue(), '已恢复的观察日记');
  assert.equal(restores, 1);
  assert.equal(await page.evaluate(() => Object.keys(sessionStorage).filter(key => key.startsWith('starpage.editor.restore.')).length), 0);
  assert.deepEqual(fixture.unexpected, []); app.finish();
});

test('Studio 构建：私有画布图片通过认证读取，切换账号清理原媒体', { timeout: 30000 }, async t => {
  const fixture = createFixtures();
  const source = '/api/public/v1/assets/private-picture/content';
  const document = fixture.data.details['work-1'].document;
  document.pages[0].background = source;
  document.pages[0].objects.find(item => item.type === 'image').props.src = source;
  const mediaReads = [];
  let publicReads = 0, allowPrivate = true;
  const app = await openApp(t, async (request, url) => {
    if (url.pathname === source) { publicReads++; return { status: 404, message: '该文件没有公开引用' }; }
    if (url.pathname === '/api/v1/media/assets/private-picture/content') {
      assert.match(request.headers().authorization || '', /^Bearer /);
      assert.equal(url.searchParams.has('token'), false);
      mediaReads.push(url.pathname);
      return allowPrivate ? { status: 200, contentType: 'image/svg+xml', body: '<svg xmlns="http://www.w3.org/2000/svg" width="720" height="480"><rect width="720" height="480" fill="#bfd9c9"/></svg>' } : { status: 404, message: '新账号无原作者素材权限' };
    }
    return fixture.handleAPI(request, url);
  });
  await fixture.initialize(app.context);
  await app.page.goto('http://starpage.test/editor/work-1');
  await app.page.waitForFunction(() => {
    const canvas = document.querySelector('.page-surface');
    const image = canvas?.querySelector('img');
    return canvas?.style.backgroundImage.includes('blob:') && image?.src.startsWith('blob:') && image.complete && image.naturalWidth > 0;
  });
  assert.equal(publicReads, 0);
  assert.ok(mediaReads.length > 0);
  await app.widths('/editor private media');
  await app.capture('studio-editor-private-media-mobile');
  allowPrivate = false;
  await app.page.evaluate(() => {
    const vue = document.querySelector('#app').__vue_app__;
    const session = vue.config.globalProperties.$pinia._s.get('session');
    session.applySession({ accessToken: 'another-browser-media-placeholder', refreshToken: 'another-browser-refresh-placeholder', user: { id: 'another-user', nickname: '另一测试作者' }, account: { balance: 0 } });
  });
  await app.page.waitForFunction(() => {
    const canvas = document.querySelector('.page-surface');
    return !canvas || canvas.dataset.mediaState === 'error' && !canvas.style.backgroundImage.includes('blob:');
  });
  assert.ok(mediaReads.length > 1);
  app.finish();
});

async function prepare(t, options = {}) {
  const fixture = createFixtures(options);
  const app = await openApp(t, fixture.handleAPI);
  if (!options.anonymous) await fixture.initialize(app.context);
  return { ...app, fixture };
}

test('Studio 构建：实体书原请求恢复、订单金额与证书验真和下载', { timeout: 60000 }, async t => {
  const fixture = createFixtures();
  fixture.data.works[0].status = 'published'; fixture.data.works[0].pageCount = 6;
  const product = { id:'print-browser', name:'原印刷规格', description:'用于隔离浏览器验收', binding:'软封胶装', size:'A4', paper:'原纸张', cover:'原封面', basePriceCents:6800, perPageCents:180, minPages:6, maxPages:80, productionDays:5, enabled:true };
  const address = { id:'address-browser', userId:fixture.data.user.id, recipient:'原收货人', phone:'1'+'0'.repeat(10), province:'隔离省', city:'隔离市', district:'隔离区', detail:'原订单测试地址', isDefault:true };
  const certificate = { id:'notary-browser', certificateNo:'SP-browser-original', workId:'work-1', publicationId:'publication-original', ownerId:fixture.data.user.id, title:'校园观察 1', kind:'book', contentHash:'0123456789abcdef'.repeat(4), hashAlgorithm:'SHA-256', signatureMethod:'HMAC-SHA256', issuer:'隔离证书签发者', status:'active', issuedAt:'2026-03-04T05:06:07.123456789Z', verificationUrl:'http://starpage.test/api/public/v1/notary/SP-browser-original' };
  let original, canFind=false, canReadNotary=false, notaryExists=false, verificationValid=true, creations=0, payments=0, certificates=0, downloads=0;
  const app = await openApp(t, async (request, url) => {
    const method=request.method(), path=url.pathname;
    if(path==='/api/v1/print/products') return {data:[product]};
    if(path==='/api/v1/me/addresses') return {data:[address]};
    if(path==='/api/v1/works/work-1/print/quote') { const body=request.postDataJSON(); return {data:{workId:'work-1',productId:product.id,title:'校园观察 1',pageCount:6,copies:body.copies,unitPriceCents:7880,subtotalCents:7880*body.copies,shippingCents:800,totalCents:7880*body.copies+800,currency:'CNY',estimatedShipAt:'2026-03-11T05:06:07Z',product}}; }
    if(path==='/api/v1/print/orders'&&method==='POST') {
      creations++; const body=request.postDataJSON();
      original={id:'print-original-browser',billingOrderId:'payment-original-browser',requestKey:body.requestKey,userId:fixture.data.user.id,workId:'work-1',publicationId:'publication-original',productId:product.id,productName:product.name,title:'校园观察 1',coverUrl:fixture.data.works[0].coverUrl,addressId:address.id,recipient:address.recipient,phone:'100****0000',addressText:address.province+address.city+address.district+address.detail,copies:body.copies,pageCount:6,amountCents:8780,status:'pending_payment',createdAt:'2026-03-04T05:06:07Z',updatedAt:'2026-03-04T05:06:07Z'};
      return {status:503,code:1504,message:'下单结果未确认'};
    }
    if(path==='/api/v1/print/orders') return {data:canFind&&original&&(!url.searchParams.get('requestKey')||url.searchParams.get('requestKey')===original.requestKey)?[original]:[]};
    if(path==='/api/v1/print/orders/print-original-browser') return {data:original};
    if(path==='/api/v1/billing/orders/payment-original-browser') return {data:{id:original.billingOrderId,userId:fixture.data.user.id,kind:'physical_book',productId:product.id,productName:product.name,amountCents:original.amountCents,paymentMethod:'wechat',status:'pending',createdAt:original.createdAt}};
    if(path.endsWith('/pay')) { payments++; return {status:503,message:'隔离付款不能自动执行'}; }
    if(path==='/api/v1/public/config') return {data:{features:{mockPayments:false,wechatPay:false},site:{paymentMethods:[]}}};
    if(path==='/api/v1/works/work-1/notary') {
      if(method==='POST') { certificates++; notaryExists=true; return {data:certificate}; }
      return canReadNotary?{data:notaryExists?certificate:null}:{status:503,message:'证书读取暂不可用'};
    }
    if(path==='/api/public/v1/notary/SP-browser-original') return {data:{valid:verificationValid,contentHashMatches:verificationValid,signatureValid:true,statusValid:true,snapshotAvailable:true,metadataMatches:true,publicationReadable:verificationValid,message:verificationValid?'存证签名与发布快照哈希一致':'发布快照与存证哈希不一致',certificate}};
    if(path==='/api/v1/works/work-1/notary/certificate') { assert.equal(method,'POST'); return {data:{id:'artifact-notary-browser',ownerId:fixture.data.user.id,name:'starpage-certificate.json',mimeType:'application/json',size:40,url:'http://starpage.test/api/v1/artifacts/artifact-notary-browser/download',status:'ready'}}; }
    if(path==='/api/v1/artifacts/artifact-notary-browser/download') { downloads++; assert.match(request.headers().authorization||'',/^Bearer /); return {status:200,contentType:'application/json',body:'{"certificateNo":"SP-browser-original"}'}; }
    return fixture.handleAPI(request,url);
  });
  await fixture.initialize(app.context);
  const {page}=app;
  const menu = async label => { await page.getByRole('button',{name:'校园观察 1的更多操作',exact:true}).click(); await page.getByRole('button',{name:label,exact:true}).click(); };
  await page.goto('http://starpage.test/works'); await menu('制作实体书');
  let dialog=page.getByRole('dialog',{name:'制作实体书',exact:true});
  await dialog.getByText('当前报价',{exact:true}).waitFor();
  await dialog.getByRole('button',{name:'生成订单并核对金额',exact:true}).click();
  await dialog.getByText('下单结果未确认，请查询原订单。购买请求已保留，不会自动重复下单或付款。',{exact:true}).waitFor();
  assert.equal(creations,1); assert.equal(payments,0);
  await dialog.getByRole('button',{name:'查询原订单',exact:true}).click();
  await dialog.getByText('尚未找到原订单，请稍后再查询。当前请求不会自动重新下单。',{exact:true}).waitFor();
  const saved=await page.evaluate(()=>Object.entries(sessionStorage).filter(([key])=>key.startsWith('starpage.print.')).map(([,value])=>JSON.parse(value)));
  assert.equal(saved.length,1); assert.equal(saved[0].requestKey,original.requestKey); assert.deepEqual(Object.keys(saved[0]).sort(),['orderId','requestKey']);
  await page.reload(); await menu('制作实体书'); dialog=page.getByRole('dialog',{name:'制作实体书',exact:true});
  await dialog.getByText('尚未找到原订单，请稍后再查询。当前请求不会自动重新下单。',{exact:true}).waitFor();
  canFind=true; await dialog.getByRole('button',{name:'查询原订单',exact:true}).click();
  await dialog.getByText('¥87.80',{exact:true}).waitFor(); assert.equal(creations,1);
  assert.ok(await dialog.locator('.print-order-status span,.print-order-status strong,.print-book-head p').evaluateAll(elements=>elements.every(element=>parseFloat(getComputedStyle(element).fontSize)>=12)),'印刷信息字号低于12px');
  await app.checkFonts(['.print-order-status strong']); await app.checkNumeric('.print-order-status>div:nth-child(4) strong');
  await app.capture('studio-print-original-order-desktop',false); await app.widths('/works print original order',dialog); await app.capture('studio-print-original-order-mobile',false);
  await dialog.getByRole('button',{name:'核对金额并前往付款',exact:true}).click();
  const checkout=page.getByRole('dialog',{name:'核对购买信息',exact:true}); await checkout.locator('.billing-receipt code').waitFor(); assert.equal(await checkout.locator('.billing-receipt code').innerText(),'payment-original-browser');
  assert.equal(new URL(page.url()).searchParams.get('order'),'payment-original-browser');
  assert.equal(await checkout.getByRole('button',{name:'确认金额，生成付款码',exact:true}).isDisabled(),true); assert.equal(payments,0);
  await page.goto('http://starpage.test/works'); await menu('数字存证');
  const notary=page.getByRole('dialog',{name:'作品数字存证',exact:true}); await notary.getByRole('button',{name:'查询原证书记录',exact:true}).waitFor(); assert.equal(certificates,0);
  canReadNotary=true; await notary.getByRole('button',{name:'查询原证书记录',exact:true}).click(); await notary.getByRole('button',{name:'生成存证证书',exact:true}).click();
  await notary.getByText('验真通过',{exact:true}).waitFor(); assert.equal(certificates,1);
  verificationValid=false; await notary.getByRole('button',{name:'重新验真',exact:true}).click(); await notary.getByText('发布快照与存证哈希不一致',{exact:true}).waitFor(); assert.equal(await notary.getByText('验真通过',{exact:true}).count(),0);
  assert.ok(await notary.locator('.notary-certificate-copy span,.notary-certificate-copy strong,.notary-certificate-copy code,.notary-disclaimer').evaluateAll(elements=>elements.every(element=>parseFloat(getComputedStyle(element).fontSize)>=12)),'存证信息字号低于12px');
  const completedDownload=page.waitForEvent('download'); await notary.getByRole('button',{name:'下载证书',exact:true}).click(); assert.equal((await completedDownload).suggestedFilename(),'starpage-certificate.json'); assert.equal(downloads,1);
  await page.setViewportSize({width:1440,height:900}); await app.checkFonts(['.notary-certificate-copy h3']); await app.capture('studio-notary-verification-desktop',false); await app.widths('/works notary verification',notary); await app.capture('studio-notary-verification-mobile',false);
  assert.deepEqual(fixture.unexpected,[]); app.finish();
});

test('Studio 构建：全部真实路由、四档宽度、实际微软雅黑和等高等宽数字', { timeout: 180000 }, async t => {
  const app = await prepare(t, { student: true });
  const { page, fixture } = app;
  const routes = [
    ['/', '.home-view h2', '.recent-work-card'],
    ['/works', '.works-view h2', '.work-tile'],
    ['/create/book', '.wizard-start h2', '.start-form-card'],
    ['/create/book/work-1', '.wizard-title-block h2', '.story-prompt-card'],
    ['/editor/work-1', '.editor-title .save-state', '.page-surface'],
    ['/create/video', '.video-start-copy h2', '.video-start-form'],
    ['/create/video/work-2', '.video-panel h3', '.video-story-step'],
    ['/cards', '.card-start-head h2', '.card-theme-option'],
    ['/cards/work-3', '.card-title-block input', '.card-workshop-shell'],
    ['/tools', '.tools-hero h2', '.tool-card'],
    ...tools.map(tool => ['/tools/' + tool.key, '.tool-title h2', '.tool-workspace']),
    ['/roles', '.roles-view h2', '.library-character-card'],
    ['/assets', '.assets-view h2', '.asset-card'],
    ['/audio', '.audio-view h2', '.audio-card'],
    ['/favorites', '.favorites-view h2', '.favorite-card'],
    ['/jobs', '.jobs-view h2', '.job-row'],
    ['/billing', '.billing-hero h2', '.ledger-row'],
    ['/profile', '.profile-card h3', '.profile-content .profile-card'],
    ['/learning', '.learning-hero h2', '.learning-course-copy'],
    ['/assignments', '.education-section-head h2', '.assignment-card'],
  ];
  for (const [route, heading, ready] of routes) {
    await t.test(route, async () => {
      await page.setViewportSize({ width: 1440, height: 900 });
      await page.goto('http://starpage.test' + route);
      await page.locator(ready).first().waitFor();
      assert.equal(new URL(page.url()).pathname, route);
      assert.equal(await page.locator('.page-load-error').count(), 0, route + ' 数据未成功加载');
      await app.checkCopy();
      await app.checkFonts([heading, '.points-pill strong']);
      await app.checkNumeric('.points-pill strong');
      await app.checkTypography();
      await app.capture('studio-' + route.replace(/[^a-z0-9]+/gi, '-').replace(/^-|-$/g, '') + '-desktop');
      await app.widths(route);
      await app.capture('studio-' + route.replace(/[^a-z0-9]+/gi, '-').replace(/^-|-$/g, '') + '-mobile');
    });
  }
  assert.deepEqual(fixture.unexpected, [], '页面调用未配置的测试接口');
  app.finish();
});

test('Studio 构建：匿名登录与注册入口的四档宽度和实际字体', { timeout: 30000 }, async t => {
  const app = await prepare(t, { anonymous: true });
  for (const route of ['/login', '/register']) {
    await app.page.setViewportSize({ width: 1440, height: 900 });
    await app.page.goto('http://starpage.test' + route);
    await app.page.locator('.auth-form-wrap h1').waitFor();
    await app.checkFonts(['.auth-form-wrap h1', '.quote-author']);
    await app.checkTypography();
    await app.checkCopy();
    await app.capture('studio-' + route.slice(1) + '-desktop');
    await app.widths(route);
    await app.capture('studio-' + route.slice(1) + '-mobile');
  }
  app.finish();
});

test('Studio 构建：作品筛选分页、失败重试、移动导航和键盘焦点', { timeout: 30000 }, async t => {
  const app = await prepare(t);
  const { page, fixture } = app;
  fixture.failures.set(fixture.key('GET', '/api/v1/works'), { status: 503, message: '测试作品列表暂不可用' });
  await page.goto('http://starpage.test/works');
  await page.getByText('作品暂时无法加载', { exact: true }).waitFor();
  fixture.failures.delete(fixture.key('GET', '/api/v1/works'));
  await page.getByRole('button', { name: '重新加载', exact: true }).click();
  await page.locator('.work-tile').first().waitFor();
  await page.getByRole('button', { name: '下一页', exact: true }).click();
  await page.locator('.work-tile').filter({ hasText: '校园观察 29' }).waitFor();
  await page.getByRole('searchbox', { name: '搜索作品名称', exact: true }).fill('不存在的观察');
  await page.getByText('没有找到符合条件的作品', { exact: true }).waitFor();
  await page.getByRole('button', { name: '清除条件', exact: true }).click();
  await page.locator('.work-tile').first().waitFor();
  await page.getByRole('button', { name: '列表视图', exact: true }).click();
  await app.widths('/works list');
  await page.getByRole('button', { name: '打开导航', exact: true }).click();
  const sidebar = page.locator('#studio-navigation');
  assert.equal(await sidebar.evaluate(element => element.inert), false);
  await sidebar.getByRole('link', { name: '角色库', exact: true }).click();
  await page.locator('.library-character-card').first().waitFor();
  assert.equal(await sidebar.evaluate(element => element.inert), true);
  assert.equal(new URL(page.url()).pathname, '/roles');
  await app.capture('studio-works-list-mobile');
  app.finish();
});

test('Studio 构建：完整系列排序、字段合并保存、版本冲突核对与提交锁', { timeout: 30000 }, async t => {
  let releaseHeld = () => {};
  t.after(() => releaseHeld());
  const app = await prepare(t), { page, fixture } = app;
  const s = fixture.data.series[0];
  const included = fixture.data.works.filter(work => work.type === 'book');
  included.forEach(work => { work.seriesId = s.id; });
  s.workCount = included.length; s.workOrder = included.map(work => work.id).reverse();
  await page.goto('http://starpage.test/works');
  await page.locator('.work-tile').first().waitFor();
  await page.getByRole('button', { name: '筛选', exact: true }).click();
  await page.getByRole('button', { name: s.title, exact: true }).click();
  await page.getByRole('button', { name: '管理系列', exact: true }).click();
  const dialog = page.getByRole('dialog', { name: '管理系列', exact: true });
  await dialog.locator('.series-order-row').first().waitFor();
  assert.equal(await dialog.locator('.series-order-row').count(), included.length);
  await app.checkFonts(['.modal-card .modal-head h2']);
  await app.widths('/works full series editor', dialog);
  await dialog.getByLabel('系列名称', { exact: true }).fill('校内观察系列的新名称');
  const originalVersion = s.updatedAt;
  const held = deferred(), entered = deferred(); releaseHeld = () => held.resolve();
  const inputs = [];
  const handle = fixture.handleAPI;
  await app.context.route('http://starpage.test/api/v1/series/' + s.id, async route => {
    if (route.request().method() === 'PATCH') {
      inputs.push(route.request().postDataJSON()); entered.resolve(); await held.promise;
    }
    const response = await handle(route.request(), new URL(route.request().url()));
    await route.fulfill({ status: response.status || 200, contentType: 'application/json', body: JSON.stringify({ code: response.status >= 400 ? 1000 : 0, data: response.data || null, message: response.message || 'ok', requestId: 'series-browser-test' }) });
  });
  await dialog.getByRole('button', { name: '保存系列', exact: true }).click(); await entered.promise;
  assert.equal(await dialog.getByLabel('系列名称', { exact: true }).isDisabled(), true);
  await page.keyboard.press('Escape'); assert.equal(await dialog.isVisible(), true);
  assert.equal(inputs.length, 1); assert.equal(inputs[0].expectedUpdatedAt, originalVersion);
  assert.equal(inputs[0].workOrder.length, included.length);
  held.resolve(); await dialog.waitFor({ state: 'hidden' });
  await page.getByRole('button', { name: '管理系列', exact: true }).click(); await dialog.locator('.series-order-row').first().waitFor();
  await dialog.getByLabel('系列名称', { exact: true }).fill('冲突后本页保留的名称');
  s.updatedAt = '2026-01-07T09:00:00Z'; s.description = '另一个窗口已保存的简介';
  await dialog.getByRole('button', { name: '保存系列', exact: true }).click();
  await dialog.getByRole('button', { name: '查询已保存资料', exact: true }).waitFor();
  assert.equal(await dialog.getByRole('button', { name: '保存系列', exact: true }).isDisabled(), true);
  await dialog.getByRole('button', { name: '查询已保存资料', exact: true }).click();
  await dialog.locator('.series-edit-review').waitFor();
  assert.equal(await dialog.getByLabel('系列名称', { exact: true }).inputValue(), '冲突后本页保留的名称');
  await dialog.getByRole('button', { name: '保存本页修改', exact: true }).click(); await dialog.waitFor({ state: 'hidden' });
  assert.equal(inputs.length, 3); assert.equal(inputs[2].expectedUpdatedAt, '2026-01-07T09:00:00Z');
  assert.equal(app.requests.filter(request => request.method === 'POST' && request.pathname.endsWith('/reorder')).length, 0);
  assert.deepEqual(fixture.unexpected, []);
  app.finish();
});

test('Studio 构建：故事向导积分失败、覆盖确认、角色弹窗与提交互斥', { timeout: 30000 }, async t => {
  let releaseHeld = () => {};
  t.after(() => releaseHeld());
  const app = await prepare(t), { page, fixture } = app;
  fixture.failures.set(fixture.key('POST', '/api/v1/jobs/estimate'), { status: 503, message: '预估积分暂不可读' });
  await page.goto('http://starpage.test/create/book/work-1');
  await page.getByRole('textbox', { name: '故事正文', exact: true }).waitFor();
  await page.getByRole('button', { name: /重新生成故事/ }).click();
  const generation = page.getByRole('dialog', { name: /故事/ });
  await generation.getByRole('button', { name: '重新预估', exact: true }).waitFor();
  assert.equal(await generation.getByRole('button', { name: '确认生成', exact: true }).isDisabled(), true);
  fixture.failures.delete(fixture.key('POST', '/api/v1/jobs/estimate'));
  await generation.getByRole('button', { name: '重新预估', exact: true }).click();
  await generation.getByText('预计消耗', { exact: true }).waitFor();
  await app.widths('/create/book generation confirmation', generation);
  await generation.getByRole('button', { name: '返回编辑', exact: true }).click();
  await page.locator('.wizard-progress button').filter({ hasText: '角色' }).click();
  await page.getByRole('button', { name: /手动添加角色|添加角色/ }).first().click();
  const dialog = page.getByRole('dialog', { name: '添加一个角色', exact: true });
  await dialog.waitFor();
  await app.checkFonts(['.modal-card .modal-head h2']);
  await app.widths('/create/book character', dialog);
  await dialog.getByRole('button', { name: '保存角色', exact: true }).click();
  await dialog.getByText('请填写角色名称', { exact: false }).waitFor();
  await dialog.getByLabel('角色名称', { exact: false }).fill('新测试角色');
  const held = deferred(), started = deferred();
  releaseHeld = () => held.resolve();
  const handler = fixture.handleAPI;
  await app.context.route('http://starpage.test/api/v1/works/work-1/characters', async route => {
    started.resolve(); await held.promise;
    const response = await handler(route.request(), new URL(route.request().url()));
    await route.fulfill({ contentType: 'application/json', body: JSON.stringify({ code: 0, data: response.data, message: 'ok', requestId: 'studio-browser-test' }) });
  });
  await dialog.getByRole('button', { name: '保存角色', exact: true }).click(); await started.promise;
  assert.equal(await dialog.getByLabel('角色名称', { exact: false }).isDisabled(), true);
  await page.keyboard.press('Escape'); assert.equal(await dialog.isVisible(), true);
  held.resolve(); await dialog.waitFor({ state: 'hidden' });
  await page.getByRole('heading', { name: '新测试角色', exact: true }).waitFor();
  app.finish();
});

test('Studio 构建：编辑器画布边缘、原字体、图层键盘与预览比例', { timeout: 30000 }, async t => {
  const app = await prepare(t), { page } = app;
  await page.goto('http://starpage.test/editor/work-1');
  await page.locator('.page-surface').waitFor();
  assert.equal(await page.locator('.text-object').first().evaluate(element => getComputedStyle(element).fontFamily), '"Times New Roman"');
  assert.equal(await page.locator('.text-object').filter({ hasText: 'Hidden answer' }).count(), 0);
  await page.getByRole('button', { name: '管理图层', exact: true }).click();
  const layer = page.getByRole('button', { name: '隐藏图层：caption', exact: true });
  await layer.focus(); await page.keyboard.press('Enter');
  await page.getByRole('button', { name: '显示图层：caption', exact: true }).waitFor();
  await page.getByRole('button', { name: '显示图层：caption', exact: true }).click();
  for (let count = 0; count < 10; count++) await page.getByRole('button', { name: '放大画布', exact: true }).click();
  const viewport = page.locator('.canvas-viewport');
  const metrics = await viewport.evaluate(element => { element.scrollLeft = element.scrollWidth; element.scrollTop = element.scrollHeight; return { width: element.clientWidth, height: element.clientHeight, scrollWidth: element.scrollWidth, scrollHeight: element.scrollHeight, left: element.scrollLeft, top: element.scrollTop }; });
  assert.ok(metrics.scrollWidth > metrics.width && metrics.scrollHeight > metrics.height && metrics.left > 0 && metrics.top > 0, '放大画布无法滚动至边缘');
  await page.getByRole('button', { name: '适应画布宽高', exact: true }).click();
  await page.getByRole('button', { name: '预览', exact: true }).click();
  const dialog = page.getByRole('dialog', { name: /预览 · 校园观察 1/ }); await dialog.waitFor();
  await app.widths('/editor preview', dialog);
  await dialog.getByRole('button', { name: '下一页', exact: true }).click();
  await dialog.getByText('Growing together', { exact: true }).waitFor();
  await dialog.getByRole('button', { name: '9:16', exact: true }).click();
  await dialog.getByText('正在以 9:16 临时预览。比例变化可能需要回到编辑器重新排版文字和图片。', { exact: false }).waitFor();
  const authorFont = await dialog.getByText('Growing together', { exact: true }).evaluate(element => getComputedStyle(element).fontFamily);
  assert.equal(authorFont, '"Times New Roman"');
  await app.capture('studio-editor-preview-mobile'); await page.keyboard.press('Escape'); await dialog.waitFor({ state: 'hidden' });
  assert.notEqual(await page.evaluate(() => document.body.style.overflow), 'hidden');
  app.finish();
});

test('Studio 构建：保存失败阻断发布与导出，冲突保留草稿并可核对', { timeout: 30000 }, async t => {
  const app = await prepare(t), { page, fixture } = app;
  await page.goto('http://starpage.test/editor/work-1'); await page.locator('.page-surface').waitFor();
  fixture.failures.set(fixture.key('PUT', '/api/v1/works/work-1/editor'), { status: 503, code: 1504, message: '保存结果待确认' });
  await page.getByRole('textbox', { name: '作品标题', exact: true }).fill('编辑中的新标题');
  await page.getByRole('button', { name: '发布', exact: true }).click();
  const publish = page.getByRole('dialog', { name: /发布作品|发布/ }); await publish.waitFor();
  await publish.getByRole('button', { name: /提交审核|确认发布/ }).click();
  const conflict = page.getByRole('dialog', { name: '保存结果尚未确认', exact: true }); await conflict.waitFor();
  assert.equal(app.requests.some(request => request.method === 'POST' && request.pathname === '/api/v1/works/work-1/publish'), false);
  assert.equal(await page.getByRole('textbox', { name: '作品标题', exact: true }).inputValue(), '编辑中的新标题');
  await app.widths('/editor conflict', conflict);
  page.once('dialog', dialog => dialog.accept());
  await conflict.getByRole('button', { name: '载入云端版本', exact: true }).click();
  await conflict.waitFor({ state: 'hidden' });
  assert.equal(await page.getByRole('textbox', { name: '作品标题', exact: true }).inputValue(), '校园观察 1');
  assert.equal(app.requests.some(request => request.method === 'POST' && request.pathname === '/api/v1/exports'), false);
  app.finish();
});

test('Studio 构建：导出原请求刷新恢复、原版本和四档字体', { timeout: 30000 }, async t => {
  const app=await prepare(t),{page,fixture}=app;let writes=0,original;
  await app.context.route('http://starpage.test/api/v1/exports',async route=>{
    writes++;const body=route.request().postDataJSON();assert.equal(body.includeAudio,false);assert.ok(body.requestKey);
    original={...fixture.data.jobs[0],id:'original-export',ownerId:'user-test',workId:'work-1',capability:'export',requestKey:body.requestKey,status:'succeeded',progress:100,output:{sourceRevision:4,artifact:{id:'export-artifact',ownerId:'user-test',jobId:'original-export',url:'/api/v1/artifacts/export-artifact/download',name:'原版本星页.pdf',size:100,status:'ready',expiresAt:'2099-01-01T00:00:00Z'}}};
    await route.fulfill({status:503,contentType:'application/json',body:JSON.stringify({code:1504,message:'原导出结果待核对'})});
  });
  await app.context.route('http://starpage.test/api/v1/jobs?**',async route=>{const url=new URL(route.request().url());if(url.searchParams.get('requestKey')===original?.requestKey)await route.fulfill({contentType:'application/json',body:JSON.stringify({code:0,data:{items:[original],total:1,page:1,pageSize:20}})});else await route.fallback();});
  await page.goto('http://starpage.test/editor/work-1');await page.locator('.page-surface').waitFor();await page.getByRole('button',{name:'导出',exact:true}).click();
  let dialog=page.getByRole('dialog',{name:'导出作品',exact:true});await dialog.getByRole('button',{name:'生成文件',exact:true}).waitFor({state:'visible'});
  try { await dialog.locator('.modal-foot button.primary-button:enabled').waitFor(); }
  catch(error) { t.diagnostic(JSON.stringify({dialog:await dialog.innerText(),requests:app.requests}));throw error; }
  await dialog.getByRole('button',{name:'生成文件',exact:true}).click();await dialog.getByRole('button',{name:'查询原导出任务',exact:true}).waitFor();assert.equal(await dialog.getByRole('button',{name:'生成文件',exact:true}).isDisabled(),true);
  const pending=await page.evaluate(()=>Object.keys(sessionStorage).filter(key=>key.startsWith('starpage.editor.export.')).map(key=>JSON.parse(sessionStorage.getItem(key))));assert.deepEqual(Object.keys(pending[0]),['requestKey']);
  await page.reload();dialog=page.getByRole('dialog',{name:'导出作品',exact:true});await dialog.getByRole('button',{name:'查询原导出任务',exact:true}).waitFor();assert.equal(writes,1);await dialog.getByRole('button',{name:'查询原导出任务',exact:true}).click();
  await dialog.getByText('文件已准备好',{exact:true}).waitFor();await dialog.getByText('导出使用已保存的版本 4，后续编辑会保留在当前草稿。',{exact:true}).waitFor();assert.equal(writes,1);
  await app.checkFonts(['.export-result strong','.export-result small']);await app.widths('/editor original export',dialog);await app.capture('studio-editor-export-original-mobile');await page.setViewportSize({width:1440,height:900});await app.capture('studio-editor-export-original-desktop');app.finish();
});

test('Studio 构建：工具预估失败、生成互斥、轮询回填与图片弹窗', { timeout: 30000 }, async t => {
  let releaseHeld = () => {};
  t.after(() => releaseHeld());
  const app = await prepare(t), { page, fixture } = app;
  fixture.failures.set(fixture.key('POST', '/api/v1/jobs/estimate'), { status: 503, message: '积分预估失败' });
  await page.goto('http://starpage.test/tools/text-to-image'); await page.locator('.tool-workspace').waitFor();
  await page.getByRole('textbox', { name: '创作提示词或正文', exact: true }).fill('校园里的小树');
  await page.locator('.tool-feedback').filter({ hasText: '积分预估失败' }).getByRole('button', { name: '重新预估', exact: true }).waitFor();
  await page.waitForFunction(() => [...document.querySelectorAll('.tool-feedback button')].some(button => button.textContent === '重新预估' && !button.disabled));
  assert.equal(await page.locator('.generator-submit').isDisabled(), true);
  fixture.failures.delete(fixture.key('POST', '/api/v1/jobs/estimate'));
  await page.getByRole('button', { name: '重新预估', exact: true }).click(); await page.locator('.generator-submit:enabled').waitFor();
  const held = deferred(), started = deferred(); releaseHeld = () => held.resolve(); let writes = 0;
  await app.context.route('http://starpage.test/api/v1/tools/text-to-image/runs', async route => {
    writes++; started.resolve(); await held.promise;
    const generated = { ...fixture.data.jobs[3], id: 'generated-test', status: 'succeeded', progress: 100, input: { prompt: route.request().postDataJSON().prompt, parameters: { tool: 'text-to-image' } } };
    fixture.data.jobs.unshift(generated);
    await route.fulfill({ contentType: 'application/json', body: JSON.stringify({ code: 0, data: generated, message: 'ok', requestId: 'studio-browser-test' }) });
  });
  await page.locator('.generator-submit').click(); await started.promise;
  assert.equal(await page.getByRole('textbox', { name: '创作提示词或正文', exact: true }).isDisabled(), true);
  await page.locator('.generator-submit').evaluate(element => element.click()); assert.equal(writes, 1);
  held.resolve(); await page.getByRole('button', { name: '放大查看方案 1', exact: true }).waitFor();
  assert.ok(app.requests.some(request => request.pathname === '/api/v1/jobs/generated-test'));
  await page.getByRole('button', { name: '放大查看方案 1', exact: true }).click();
  const dialog = page.getByRole('dialog', { name: '查看生成图片', exact: true }); await dialog.waitFor(); await app.widths('/tools image preview', dialog); await page.keyboard.press('Escape');
  await dialog.waitFor({ state: 'hidden' });
  await page.goto('http://starpage.test/tools/voice-clone'); await page.locator('.tool-workspace').waitFor();
  assert.equal(await page.locator('.generator-submit').isDisabled(), true);
  assert.equal(writes, 1); app.finish();
});

test('Studio 构建：会员购买原请求恢复、金额确认及未知订单不重复写入', { timeout: 30000 }, async t => {
  const app = await prepare(t), { page, fixture } = app;
  fixture.failures.set(fixture.key('POST', '/api/v1/billing/orders'), { status: 503, code: 1504, message: '订单结果待确认' });
  await page.goto('http://starpage.test/billing'); await page.locator('.ledger-row').waitFor();
  await page.getByRole('button', { name: /测试积分包/ }).click();
  const dialog = page.getByRole('dialog', { name: '核对购买信息', exact: true }); await dialog.waitFor();
  await app.widths('/billing purchase', dialog);
  await dialog.getByRole('button', { name: '生成订单并核对金额', exact: true }).click();
  await dialog.getByRole('button', { name: '查询原订单', exact: true }).waitFor();
  const writes = app.requests.filter(request => request.method === 'POST' && request.pathname === '/api/v1/billing/orders').length;
  await dialog.getByRole('button', { name: '查询原订单', exact: true }).click();
  assert.equal(app.requests.filter(request => request.method === 'POST' && request.pathname === '/api/v1/billing/orders').length, writes);
  assert.equal(await dialog.getByRole('button', { name: '生成订单并核对金额', exact: true }).count(), 0);
  await dialog.getByRole('button', { name: '关闭', exact: true }).click();
  await page.getByRole('button', { name: '查看购买进度', exact: true }).click(); await dialog.waitFor();
  assert.equal(app.requests.filter(request => request.method === 'POST' && request.pathname === '/api/v1/billing/orders').length, 1);
  app.finish();
});

test('Studio 构建：生成未确认保存原请求、刷新恢复、跨工具隔离与原任务查询', { timeout: 30000 }, async t => {
  const app = await prepare(t), { page, fixture } = app;
  const path = '/api/v1/tools/text-to-image/runs';
  fixture.failures.set(fixture.key('POST', path), { status: 503, code: 1504, message: '原生成结果待确认' });
  await page.goto('http://starpage.test/tools/text-to-image');
  await page.getByRole('textbox', { name: '创作提示词或正文', exact: true }).fill('原生成的校园小树');
  await page.locator('.generator-submit:enabled').waitFor();
  await page.locator('.generator-submit').click();
  const query = page.getByRole('button', { name: '查询最新记录', exact: true });
  await query.waitFor();
  const storageKey = 'starpage.tool-request.user-test.text-to-image';
  const originalKey = await page.evaluate(key => sessionStorage.getItem(key), storageKey);
  assert.match(originalKey, /^[0-9a-f-]{36}$/i);
  assert.equal(await page.locator('.generator-submit').isDisabled(), true);
  await query.click();
  await page.getByText('暂未找到原任务，当前结果仍待核对。请稍后再次查询。', { exact: true }).waitFor();
  assert.equal(await page.getByRole('button', { name: '已核对，返回编辑', exact: true }).count(), 0);
  assert.equal(await page.locator('.generator-submit').isDisabled(), true);
  assert.equal(app.requests.filter(request => request.method === 'POST' && request.pathname === path).length, 1);
  assert.ok(app.requests.some(request => request.pathname === '/api/v1/jobs' && new URLSearchParams(request.search).get('requestKey') === originalKey));
  await app.checkFonts(['.tool-title h2']);
  await app.widths('/tools unconfirmed request');
  await app.capture('studio-tool-unconfirmed-mobile');
  await page.reload();
  await page.getByText('暂未找到原任务，当前结果仍待核对。请稍后再次查询。', { exact: true }).waitFor();
  assert.equal(await page.evaluate(key => sessionStorage.getItem(key), storageKey), originalKey);
  assert.equal(await page.locator('.generator-submit').isDisabled(), true);
  await page.goto('http://starpage.test/tools/prompt-translate');
  await page.getByRole('textbox', { name: '创作提示词或正文', exact: true }).fill('另一个工具的独立输入');
  await page.locator('.generator-submit:enabled').waitFor();
  assert.equal(await page.getByRole('button', { name: '查询最新记录', exact: true }).count(), 0);
  await page.goto('http://starpage.test/tools/text-to-image');
  await page.getByText('暂未找到原任务，当前结果仍待核对。请稍后再次查询。', { exact: true }).waitFor();
  const original = { ...fixture.data.jobs[3], id: 'original-request-job', requestKey: originalKey, status: 'running', stage: '原请求正在生成', progress: 35, output: {}, input: { prompt: '原生成的校园小树', parameters: { tool: 'text-to-image' } } };
  fixture.data.jobs.unshift(original);
  await page.getByRole('button', { name: '查询最新记录', exact: true }).click();
  await page.locator('.result-loading strong').filter({ hasText: '原请求正在生成' }).waitFor();
  assert.equal(await page.evaluate(key => sessionStorage.getItem(key), storageKey), null);
  assert.equal(await page.evaluate(() => sessionStorage.getItem('starpage.tool-job.user-test.text-to-image')), original.id);
  original.status = 'succeeded'; original.progress = 100; original.output = { images: [fixture.data.works[0].coverUrl] };
  await page.getByRole('button', { name: '放大查看方案 1', exact: true }).waitFor();
  assert.equal(await page.evaluate(() => sessionStorage.getItem('starpage.tool-job.user-test.text-to-image')), null);
  assert.equal(app.requests.filter(request => request.method === 'POST' && request.pathname === path).length, 1);
  assert.ok(app.requests.some(request => request.pathname === '/api/v1/jobs/' + original.id));
  app.finish();
});

test('Studio 构建：学生作业零分、提交锁与学习进度未确认恢复', { timeout: 30000 }, async t => {
  let releaseHeld = () => {};
  t.after(() => releaseHeld());
  const app = await prepare(t, { student: true }), { page, fixture } = app;
  await page.goto('http://starpage.test/assignments'); await page.locator('.assignment-card').first().waitFor();
  assert.match(await page.locator('.assignment-review strong').innerText(), /^0/);
  const card = page.locator('.assignment-card').filter({ hasText: '记录校园小树 1' });
  await card.getByRole('button', { name: '提交作业', exact: true }).click();
  const dialog = page.getByRole('dialog', { name: '记录校园小树 1', exact: true }); await dialog.waitFor();
  await app.widths('/assignments submit', dialog);
  await dialog.getByLabel('提交说明', { exact: false }).fill('我观察了叶子的变化。');
  const held = deferred(), started = deferred(); releaseHeld = () => held.resolve();
  await app.context.route('http://starpage.test/api/v1/me/assignments/assignment-1/submissions', async route => {
    started.resolve(); await held.promise;
    await route.fulfill({ status: 503, contentType: 'application/json', body: JSON.stringify({ code: 1504, message: '提交结果待确认', requestId: 'studio-browser-test' }) });
  });
  await dialog.getByRole('button', { name: '确认提交', exact: true }).click(); await started.promise;
  assert.equal(await dialog.getByRole('button', { name: '关闭', exact: true }).isDisabled(), true); await page.keyboard.press('Escape'); assert.equal(await dialog.isVisible(), true);
  held.resolve(); await dialog.getByRole('button', { name: '查询当前提交', exact: true }).waitFor();
  await dialog.getByRole('button', { name: '查询当前提交', exact: true }).click();
  assert.equal(await dialog.getByRole('button', { name: '确认提交', exact: true }).isDisabled(), true);
  await dialog.getByRole('button', { name: '采用服务器内容', exact: true }).click(); await dialog.getByRole('button', { name: '关闭', exact: true }).click();
  await page.goto('http://starpage.test/learning'); await page.locator('.learning-course-copy').waitFor();
  await page.getByRole('link', { name: /查看课程|继续学习/ }).first().click();
  const study = page.getByRole('dialog', { name: '校园自然观察 1', exact: true }); await study.waitFor(); await page.locator('.study-text').waitFor();
  await app.widths('/learning course', study);
  const progressPath = '/api/v1/me/course-progress/course-1/lessons/lesson-1-1/complete';
  fixture.failures.set(fixture.key('POST', progressPath), { status: 503, code: 1504, message: '进度结果待确认' });
  await study.getByRole('button', { name: '标记本课时已完成', exact: true }).click(); await study.getByRole('button', { name: '查询最新进度', exact: true }).waitFor();
  fixture.data.courses[0].progress.completedLessonIds = ['lesson-1-1']; fixture.data.courses[0].progress.completedLessons = 1; fixture.data.courses[0].progress.progressPercent = 50;
  await study.getByRole('button', { name: '查询最新进度', exact: true }).click(); await study.getByRole('button', { name: '取消完成标记', exact: true }).waitFor();
  await study.getByRole('button', { name: '关闭对话框', exact: true }).click(); app.finish();
});

test('Studio 构建：个人资料草稿、未知保存核对和通知独立失败恢复', { timeout: 30000 }, async t => {
  const app = await prepare(t), { page, fixture } = app;
  fixture.failures.set(fixture.key('GET', '/api/v1/me/notifications'), { status: 503, message: '通知暂不可读' });
  await page.goto('http://starpage.test/profile'); await page.getByLabel('昵称', { exact: true }).waitFor();
  await page.getByLabel('昵称', { exact: true }).fill('待核对昵称');
  await page.locator('.profile-nav').getByRole('button', { name: /^通知/ }).click();
  await page.getByRole('button', { name: '重新加载本区', exact: true }).waitFor();
  fixture.failures.delete(fixture.key('GET', '/api/v1/me/notifications'));
  await page.getByRole('button', { name: '重新加载本区', exact: true }).click(); await page.getByText('校园创作提醒', { exact: true }).waitFor();
  await page.locator('.profile-nav').getByRole('button', { name: '个人资料', exact: true }).click();
  assert.equal(await page.getByLabel('昵称', { exact: true }).inputValue(), '待核对昵称');
  fixture.failures.set(fixture.key('PATCH', '/api/v1/me'), { status: 503, code: 1504, message: '个人资料结果待确认' });
  await page.getByRole('button', { name: '保存修改', exact: true }).click(); await page.getByRole('button', { name: '查询服务器资料', exact: true }).waitFor();
  const writes = app.requests.filter(request => request.method === 'PATCH' && request.pathname === '/api/v1/me').length;
  await page.getByRole('button', { name: '查询服务器资料', exact: true }).click(); await page.getByText('服务器昵称', { exact: true }).waitFor();
  assert.equal(await page.getByLabel('昵称', { exact: true }).inputValue(), '待核对昵称');
  assert.equal(app.requests.filter(request => request.method === 'PATCH' && request.pathname === '/api/v1/me').length, writes);
  await page.getByRole('button', { name: '采用服务器资料', exact: true }).click(); assert.equal(await page.getByLabel('昵称', { exact: true }).inputValue(), '测试创作者');
  await page.locator('.profile-nav').getByRole('button', { name: '设备与会话', exact: true }).click(); await page.getByText('虚构平板', { exact: true }).waitFor();
  await app.widths('/profile sessions');
  app.finish();
});

test('Studio 构建：角色版本、素材预览失效恢复、音频与收藏独立查询', { timeout: 30000 }, async t => {
  const app = await prepare(t), { page, fixture } = app;
  await page.goto('http://starpage.test/roles'); await page.locator('.library-character-card').first().waitFor();
  await page.getByRole('searchbox', { name: '搜索角色名称、身份或外观', exact: true }).fill('没有的角色');
  await page.getByText('没有找到匹配的角色', { exact: true }).waitFor();
  await page.getByRole('button', { name: '清除筛选', exact: true }).first().click();
  await page.locator('.library-character-card').first().getByRole('button', { name: /版本 1/ }).click();
  const history = page.getByRole('dialog', { name: /版本历史/ }); await history.waitFor(); await app.widths('/roles history', history);
  await page.keyboard.press('Escape'); await history.waitFor({ state: 'hidden' });
  fixture.data.assets[0].url = '/fixtures/preview.svg'; fixture.data.assets[0].thumbUrl = fixture.data.assets[0].url;
  let mediaFailed = true;
  await app.context.route('http://starpage.test/fixtures/preview.svg', route => mediaFailed ? route.fulfill({ status: 404, body: '' }) : route.fulfill({ contentType: 'image/svg+xml', body: '<svg xmlns="http://www.w3.org/2000/svg" width="20" height="20"><rect width="20" height="20" fill="green"/></svg>' }));
  await page.goto('http://starpage.test/assets'); await page.locator('.asset-card').first().waitFor();
  await page.getByRole('button', { name: '预览 教学素材 1.svg', exact: true }).click();
  const preview = page.getByRole('dialog', { name: '教学素材 1.svg', exact: true }); await preview.getByText('暂时无法读取这个文件', { exact: true }).waitFor();
  mediaFailed = false; await preview.getByRole('button', { name: '重新加载', exact: true }).click();
  await preview.locator('.asset-preview-stage img').waitFor();
  assert.equal(await preview.locator('.asset-preview-stage img').evaluate(element => element.complete && element.naturalWidth > 0), true);
  await app.widths('/assets preview', preview); await page.keyboard.press('Escape');
  await page.goto('http://starpage.test/audio'); await page.locator('article.audio-card').first().waitFor();
  fixture.failures.set(fixture.key('GET', '/api/v1/community/favorites'), { status: 503, message: '作品收藏暂不可读' });
  await page.goto('http://starpage.test/favorites'); await page.getByText('作品收藏暂不可读', { exact: false }).first().waitFor();
  await page.getByRole('button', { name: '图片', exact: true }).click(); await page.locator('.favorite-card').first().waitFor();
  app.finish();
});

test('Studio 构建：任务详情失败、重新预估与取消结果核对', { timeout: 30000 }, async t => {
  const app = await prepare(t), { page, fixture } = app;
  await page.goto('http://starpage.test/jobs'); await page.locator('.job-row').first().waitFor();
  fixture.failures.set(fixture.key('GET', '/api/v1/jobs/job-3'), { status: 503, message: '任务详情暂不可读' });
  await page.locator('.job-row').filter({ hasText: 'job-3' }).getByRole('button', { name: /详情|生成失败/ }).first().click();
  const detail = page.getByRole('dialog', { name: /文生图|任务详情/ }); await detail.getByText('任务详情暂不可读', { exact: true }).waitFor();
  fixture.failures.delete(fixture.key('GET', '/api/v1/jobs/job-3'));
  await detail.getByRole('button', { name: '重试', exact: true }).click(); await detail.getByText('测试生成暂时不可用', { exact: true }).waitFor();
  fixture.failures.set(fixture.key('POST', '/api/v1/jobs/estimate'), { status: 503, message: '重新预估暂不可读' });
  await detail.getByRole('button', { name: '重试任务', exact: true }).click();
  const retry = page.getByRole('dialog', { name: '确认重新生成', exact: true }); await retry.getByRole('button', { name: '重新计算', exact: true }).waitFor();
  assert.equal(await retry.getByRole('button', { name: '确认生成', exact: true }).isDisabled(), true);
  fixture.failures.delete(fixture.key('POST', '/api/v1/jobs/estimate'));
  await retry.getByRole('button', { name: '重新计算', exact: true }).click(); await retry.getByText('本次预扣', { exact: true }).waitFor(); await app.widths('/jobs retry', retry);
  await retry.getByRole('button', { name: '返回', exact: true }).click(); await detail.getByRole('button', { name: '关闭', exact: true }).click();
  fixture.failures.set(fixture.key('POST', '/api/v1/jobs/job-1/cancel'), { status: 503, code: 1504, message: '取消结果尚未确认' });
  page.once('dialog', dialog => dialog.accept());
  await page.locator('.job-row').filter({ hasText: 'job-1' }).getByRole('button', { name: /取消/ }).click();
  await page.getByText('取消结果尚未确认', { exact: true }).waitFor();
  assert.equal(await page.locator('.job-row').filter({ hasText: 'job-1' }).getByRole('button', { name: /取消/ }).isDisabled(), true);
  app.finish();
});
