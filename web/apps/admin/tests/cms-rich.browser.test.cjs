const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs/promises');
const path = require('node:path');
const { randomUUID } = require('node:crypto');
const { chromium } = require('playwright-core');
const ts = require('typescript');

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

test('CMS 富文本：键盘选区、源码应用、沙箱媒体和保存失败恢复', { timeout: 60000 }, async t => {
  // 新建不透明 srcdoc 框架可能早于 Playwright 附加跨进程网络拦截；测试保留 sandbox/CSP，关闭进程隔离以确保媒体也只走模拟响应。
  const browser = await chromium.launch({ executablePath: await browserExecutable(), headless: true, args: ['--disable-site-isolation-trials'] });
  t.after(() => browser.close());
  const context = await browser.newContext({ viewport: { width: 1440, height: 1100 }, locale: 'zh-CN' });
  const page = await context.newPage();
  page.setDefaultTimeout(8000);
  const errors = [], writes = [], mediaRequests = [];
  const screenshot = async name => {
    if (!process.env.STARPAGE_BROWSER_OUTPUT) return;
    await fs.mkdir(process.env.STARPAGE_BROWSER_OUTPUT, { recursive: true });
    await page.screenshot({ path: path.join(process.env.STARPAGE_BROWSER_OUTPUT, name+'.png') });
  };
  page.on('pageerror', error => errors.push(error.message));
  let article = { id: 'article-cms-test', type: 'blog', title: '正文编辑回归', slug: 'rich-editor-test', summary: '测试文章', content: '<p>Alpha Beta Gamma</p>', status: 'draft', tags: [], coverUrl: '', seoKeywords: '', updatedAt: '2026-01-01T00:00:00Z' };
  const scenario = { listError: true, saveError: false, imageError: false, holdWrite: null };
  const dist = path.resolve(__dirname, '../dist');
  const richTextModule = ts.transpileModule(await fs.readFile(path.resolve(__dirname, '../src/views/cms/rich-text.ts'), 'utf8'), { compilerOptions: { target: ts.ScriptTarget.ES2022, module: ts.ModuleKind.ES2022 } }).outputText;
  const pixel = Buffer.from('iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+jRZkAAAAASUVORK5CYII=', 'base64');
  // 与 browser.test.cjs 一样直接分发构建文件和隔离 API，不监听端口或连接业务服务。
  await context.route('**/*', async route => {
    const request = route.request(), url = new URL(request.url()), pathname = url.pathname;
    if (pathname === '/api/public/v1/assets/cms-private/content') return route.fulfill({ status: 404, body: '未公开媒体' });
    if (pathname === '/api/admin/v1/media/assets/cms-private/content') {
      assert.match(request.headers().authorization || '', /^Bearer /);
      assert.equal(url.searchParams.has('token'), false);
      mediaRequests.push(pathname);
      return route.fulfill({ status: 200, contentType: 'image/png', body: pixel });
    }
    if (pathname === '/__cms-rich-test.js') return route.fulfill({ contentType: 'text/javascript', body: richTextModule });
    if (pathname.startsWith('/test-media/')) {
      mediaRequests.push(request.url());
      return route.fulfill(scenario.imageError ? { status: 503, contentType: 'text/plain', body: '测试媒体读取失败' } : { status: 200, contentType: 'image/png', body: pixel });
    }
    if (pathname.startsWith('/api/')) {
      let status = 200, data = [];
      if (pathname === '/api/admin/v1/auth/me') data = { id: 'cms-admin-test', displayName: '测试运营', role: 'operator', permissions: ['dashboard.view', 'cms.read', 'cms.write'] };
      else if (pathname === '/api/v1/public/config') data = { environment: 'test' };
      else if (pathname === '/api/admin/v1/cms/articles' && request.method() === 'GET') { data = [article]; if (scenario.listError) status = 503; }
      else if (pathname === '/api/admin/v1/cms/articles/'+article.id && request.method() === 'PATCH') {
        const body = request.postDataJSON();writes.push(body);
        if (scenario.holdWrite) await scenario.holdWrite;
        if (scenario.saveError) status = 400;
        else { article = { ...article, ...body, updatedAt: '2026-01-02T00:00:00Z' }; data = article; }
      } else { status = 404; }
      return route.fulfill({ status, contentType: 'application/json', body: JSON.stringify(status === 200 ? { code: 0, data, message: 'ok', requestId: 'cms-browser-test' } : { code: status === 503 ? 1504 : 1001, message: '测试正文保存失败', requestId: 'cms-browser-test' }) });
    }
    if (url.origin !== 'http://starpage.test') return route.abort();
    const asset = path.resolve(dist, pathname.startsWith('/assets/') ? pathname.slice(1) : 'index.html');
    if (!asset.startsWith(dist + path.sep)) return route.abort();
    return route.fulfill({ body: await fs.readFile(asset), contentType: asset.endsWith('.js') ? 'text/javascript' : asset.endsWith('.css') ? 'text/css' : 'text/html' });
  });
  await page.addInitScript(token => { if (window === window.top) localStorage.setItem('starpage.admin.accessToken', token); }, randomUUID());
  await page.goto('http://starpage.test/cms');
  await page.getByRole('button', { name: '重新读取内容', exact: true }).waitFor();
  scenario.listError = false;
  await page.getByRole('button', { name: '重新读取内容', exact: true }).click();
  const row = page.getByRole('row').filter({ hasText: article.title });
  await row.getByRole('button', { name: '编辑内容', exact: true }).click();
  const dialog = page.getByRole('dialog', { name: '编辑文章与更新', exact: true });
  const editor = dialog.getByRole('textbox', { name: '文章正文', exact: true });
  const source = dialog.getByRole('textbox', { name: '文章 HTML 源码', exact: true });
  const button = name => dialog.getByRole('button', { name, exact: true });
  const selectText = async text => {
    await editor.evaluate((element, target) => {
      element.focus();
      const walker = document.createTreeWalker(element, NodeFilter.SHOW_TEXT);
      let node;
      while ((node = walker.nextNode())) {
        const start = node.textContent.indexOf(target);
        if (start < 0) continue;
        const range = document.createRange();range.setStart(node, start);range.setEnd(node, start+target.length);
        window.getSelection().removeAllRanges();window.getSelection().addRange(range);
        document.dispatchEvent(new Event('selectionchange'));return;
      }
      throw new Error('找不到目标正文 '+target);
    }, text);
  };
  const caretAtEnd = async () => {
    await editor.focus();await page.keyboard.press('Control+End');
  };
  await selectText('Alpha');await button('标题').click();
  assert.equal(await editor.locator('h2').innerText(), 'Alpha Beta Gamma');
  await button('正文').click();
  await selectText('Alpha');await button('斜体').click();
  assert.equal(await editor.locator('i,em').innerText(), 'Alpha');
  await button('清除格式').click();
  assert.equal(await editor.locator('i,em').count(), 0);
  await button('列表').click();assert.equal(await editor.locator('ul li').innerText(), 'Alpha Beta Gamma');
  await button('列表').click();assert.equal(await editor.locator('ul').count(), 0);
  await button('引用').click();assert.equal(await editor.locator('blockquote').innerText(), 'Alpha Beta Gamma');
  await button('正文').click();
  await editor.focus();await page.keyboard.press('Control+Home');await page.keyboard.press('Control+ArrowRight');
  for (let i = 0; i < 4; i++) await page.keyboard.press('Shift+ArrowRight');
  for (let i = 0; i < 8; i++) await page.keyboard.press('Shift+Tab');
  assert.equal(await button('加粗').evaluate(el => el === document.activeElement), true);
  await page.keyboard.press('Enter');
  assert.equal(await editor.locator('b,strong').innerText(), 'Beta');
  assert.equal((await editor.innerText()).replace(/\u00a0/g, ' '), 'Alpha Beta Gamma');

  await selectText('Gamma');
  for (let i = 0; i < 3; i++) await page.keyboard.press('Shift+Tab');
  assert.equal(await button('插入链接').evaluate(el => el === document.activeElement), true);
  await page.keyboard.press('Enter');
  const linkDialog = page.getByRole('dialog', { name: '插入链接', exact: true });
  await linkDialog.getByLabel('资源地址', { exact: true }).fill('javascript:alert(1)');
  await linkDialog.getByRole('button', { name: '插入正文', exact: true }).click();
  await linkDialog.getByRole('alert').waitFor();
  await linkDialog.getByLabel('资源地址', { exact: true }).fill('/guide');
  await linkDialog.getByRole('button', { name: '插入正文', exact: true }).click();
  await linkDialog.waitFor({ state: 'hidden' });
  assert.equal(await editor.locator('a').innerText(), 'Gamma');
  assert.equal(await editor.locator('a').getAttribute('href'), '/guide');
  assert.equal((await editor.innerText()).replace(/\u00a0/g, ' '), 'Alpha Beta Gamma');

  await caretAtEnd();
  await button('插入图片').click();
  const imageDialog = page.getByRole('dialog', { name: '插入图片', exact: true });
  await imageDialog.getByLabel('资源地址', { exact: true }).fill('/test-media/cover.png');
  await imageDialog.getByLabel('图片说明', { exact: true }).fill('测试图片说明');
  await imageDialog.getByRole('button', { name: '插入正文', exact: true }).click();
  assert.equal(await editor.locator('img').getAttribute('src'), '/test-media/cover.png');
  assert.equal(await editor.locator('figcaption').innerText(), '测试图片说明');
  await caretAtEnd();await button('插入视频').click();
  const videoDialog = page.getByRole('dialog', { name: '插入视频', exact: true });
  await videoDialog.getByLabel('资源地址', { exact: true }).fill('/test-media/clip.mp4');
  await videoDialog.getByRole('button', { name: '插入正文', exact: true }).click();
  assert.equal(await editor.locator('video').getAttribute('src'), '/test-media/clip.mp4');
  assert.equal(await editor.locator('video').getAttribute('preload'), 'none');
  await screenshot('admin-cms-rich-editor');

  await caretAtEnd();await button('插入图片').click();
  await imageDialog.getByLabel('资源地址', { exact: true }).fill('/api/public/v1/assets/cms-private/content');
  await imageDialog.getByRole('button', { name: '插入正文', exact: true }).click();
  const privateImage = editor.locator('img[data-media-original-src]');
  await privateImage.waitFor();
  await page.waitForFunction(() => { const image=document.querySelector('img[data-media-original-src]');return image?.src.startsWith('blob:') && image.complete && image.naturalWidth>0; });
  assert.ok(mediaRequests.includes('/api/admin/v1/media/assets/cms-private/content'));
  await screenshot('admin-cms-private-rich-editor');

  await button('HTML 源码').click();
  assert.match(await source.inputValue(), /\/api\/public\/v1\/assets\/cms-private\/content/);
  assert.doesNotMatch(await source.inputValue(), /blob:|data-media-original/);
  await source.fill('<p><str');
  assert.equal(await source.inputValue(), '<p><str');
  await source.press('End');await source.pressSequentially('ong>完整标签</strong></p>');
  assert.equal(await source.inputValue(), '<p><strong>完整标签</strong></p>');
  const unsafe = '<p onclick="alert(1)"><strong>保留格式</strong><a href="javascript:alert(1)">坏链接</a></p><script>window.cmsInjected=true</script><img src="/test-media/cover.png" onerror="window.cmsInjected=true"><video src="/test-media/clip.mp4" autoplay></video>';
  await source.fill(unsafe);
  assert.equal(await source.inputValue(), unsafe);
  await button('应用 HTML 源码').click();
  const sanitized = await source.inputValue();
  assert.doesNotMatch(sanitized, /script|onclick|onerror|javascript:|autoplay/);
  assert.match(sanitized, /<strong>保留格式<\/strong>/);
  scenario.imageError = true;
  await button('正文预览').click();
  const preview = dialog.locator('iframe[title="文章正文预览"]');
  assert.equal(await preview.getAttribute('sandbox'), '');
  assert.equal(await preview.evaluate(el => el.contentDocument), null);
  let frame = await preview.elementHandle().then(el => el.contentFrame());
  await frame.locator('img').scrollIntoViewIfNeeded();
  await frame.waitForFunction(() => document.querySelector('img')?.complete);
  assert.equal(await frame.locator('img').evaluate(el => el.naturalWidth), 0);
  scenario.imageError = false;
  await button('重新加载预览').click();
  frame = await preview.elementHandle().then(el => el.contentFrame());
  await frame.locator('img').scrollIntoViewIfNeeded();
  await frame.waitForFunction(() => document.querySelector('img')?.naturalWidth > 0);
  assert.equal(await frame.locator('script,[onclick],[onerror]').count(), 0);
  assert.equal(await frame.locator('video').getAttribute('preload'), 'none');
  assert.equal(await page.evaluate(() => window.cmsInjected), undefined);
  assert.ok(mediaRequests.some(url => url.endsWith('/test-media/cover.png')));
  await screenshot('admin-cms-rich-preview');

  await button('富文本编辑').click();
  await editor.fill('失败后保留正文');
  scenario.saveError = true;
  const confirm = dialog.getByRole('checkbox');
  await confirm.check();await button('确认提交').click();
  await dialog.getByRole('alert').filter({ hasText: '测试正文保存失败' }).waitFor();
  assert.equal(await editor.innerText(), '失败后保留正文');
  assert.equal(writes.length, 1);
  scenario.saveError = false;
  let release;
  scenario.holdWrite = new Promise(resolve => { release = resolve; });
  await button('确认提交').click();
  await button('提交中…').waitFor();
  assert.equal(await editor.getAttribute('contenteditable'), 'false');
  assert.equal(await button('插入链接').isDisabled(), true);
  assert.equal(await button('HTML 源码').isDisabled(), true);
  assert.equal(await button('正文预览').isDisabled(), true);
  release();await dialog.waitFor({ state: 'hidden' });
  assert.equal(writes.length, 2);
  assert.equal(writes[1].content, writes[0].content);
  assert.equal(writes[1].expectedUpdatedAt, '2026-01-01T00:00:00Z');

  article = { ...article, content: '<p>服务器重新读取的正文</p>' };
  await page.getByRole('button', { name: '刷新当前分区', exact: true }).click();
  await page.waitForFunction(() => ![...document.querySelectorAll('button')].find(el => el.textContent === '刷新当前分区')?.disabled);
  await row.getByRole('button', { name: '编辑内容', exact: true }).click();
  await button('富文本编辑').click();
  assert.equal(await editor.innerText(), '服务器重新读取的正文');
  await button('HTML 源码').click();await source.fill('<p>直接保存源码</p><script>window.cmsInjected=true</script>');
  let releaseSource;scenario.holdWrite = new Promise(resolve => { releaseSource = resolve; });
  await confirm.check();await button('确认提交').click();await button('提交中…').waitFor();
  assert.equal(await source.isDisabled(), true);assert.equal(await button('应用 HTML 源码').isDisabled(), true);
  releaseSource();
  await dialog.waitFor({ state: 'hidden' });
  assert.equal(writes.at(-1).content, '<p>直接保存源码</p>');

  const helperResult = await page.evaluate(async () => {
    const { cleanHTML, safeURL, previewHTML } = await import('/__cms-rich-test.js');
    const el = document.createElement('iframe');el.setAttribute('sandbox', '');el.id = 'cms-base-test';el.style.cssText='position:fixed;inset:0;width:400px;height:300px;z-index:99999';document.body.append(el);
    el.srcdoc = previewHTML('<img src="/test-media/remote.png"><img src="https://secure.cms.test/test-media/tls.png"><img src="http://insecure.cms.test/test-media/blocked.png">', 'http://media.cms.test/base/');
    return {
      safe: safeURL('/test-media/remote.png', true),
      invalid: ['//evil.test/x', '/\\evil.test/x', 'javascript:alert(1)', 'data:image/png;base64,eA==', 'https://user:info@evil.test/x', '/'+ 'a'.repeat(2048)].map(url => safeURL(url, true)),
      mediaMail: safeURL('mailto:reader@example.invalid', true), linkMail: safeURL('mailto:reader@example.invalid'),
      markup: cleanHTML('<svg onload="alert(1)"><script>alert(1)</script></svg><iframe src="/x"></iframe><p>安全正文</p>'),
      invalidBase: previewHTML('<p>正文</p>', 'javascript:alert(1)'),
      srcdoc: el.srcdoc,
    };
  });
  assert.equal(helperResult.safe, true);assert.deepEqual(helperResult.invalid, Array(6).fill(false));
  assert.equal(helperResult.mediaMail, false);assert.equal(helperResult.linkMail, true);
  assert.equal(helperResult.markup, '<p>安全正文</p>');
  assert.match(helperResult.invalidBase, /base href="http:\/\/starpage.test\/cms"/);
  assert.match(helperResult.srcdoc, /base href="http:\/\/media.cms.test\/base\/"/);
  const baseFrame = await page.locator('#cms-base-test').elementHandle().then(el => el.contentFrame());
  await baseFrame.waitForFunction(() => [...document.images].slice(0, 2).every(img => img.naturalWidth > 0));
  assert.ok(mediaRequests.includes('http://media.cms.test/test-media/remote.png'));
  assert.ok(mediaRequests.includes('https://secure.cms.test/test-media/tls.png'));
  assert.equal(mediaRequests.includes('http://insecure.cms.test/test-media/blocked.png'), false);
  assert.deepEqual(errors, []);
});
