const assert = require('node:assert/strict');
const fs = require('node:fs/promises');
const path = require('node:path');
const { chromium } = require('playwright-core');
const { after } = require('node:test');
let browserLaunch;
after(async () => { if (browserLaunch) await (await browserLaunch).close(); });

async function browserExecutable() {
  const candidates = [process.env.STARPAGE_BROWSER_EXECUTABLE];
  if (process.platform === 'win32') {
    candidates.push(path.join(process.env.ProgramFiles || 'C:/Program Files', 'Google/Chrome/Application/chrome.exe'));
    candidates.push(path.join(process.env['ProgramFiles(x86)'] || 'C:/Program Files (x86)', 'Microsoft/Edge/Application/msedge.exe'));
  } else if (process.platform === 'darwin') {
    candidates.push('/Applications/Google Chrome.app/Contents/MacOS/Google Chrome');
  } else {
    candidates.push('/usr/bin/chromium', '/usr/bin/chromium-browser', '/usr/bin/google-chrome');
  }
  for (const candidate of candidates.filter(Boolean)) {
    if (await fs.access(candidate).then(() => true, () => false)) return candidate;
  }
  throw new Error('未找到 Chromium/Chrome/Edge，请设置 STARPAGE_BROWSER_EXECUTABLE。');
}

async function openApp(t, handleAPI, initialize) {
  browserLaunch ||= browserExecutable().then(executablePath => chromium.launch({ executablePath, headless: true }));
  const browser = await browserLaunch;
  const context = await browser.newContext({ viewport: { width: 1440, height: 900 }, locale: 'zh-CN', acceptDownloads: true });
  t.after(() => context.close());
  if (initialize) await context.addInitScript(initialize);
  const page = await context.newPage();
  page.setDefaultTimeout(8000);
  const errors = [], requests = [], measurements = [], fonts = [];
  page.on('pageerror', error => errors.push(error.message));
  const dist = path.resolve(__dirname, '../dist');
  await context.route('**/*', async route => {
    const request = route.request(), url = new URL(request.url());
    if (url.origin !== 'http://starpage.test') return route.abort();
    if (url.pathname.startsWith('/api/')) {
      requests.push({ method: request.method(), pathname: url.pathname });
      const response = await handleAPI(request, url);
      if (response && Object.hasOwn(response, 'body')) return route.fulfill(response);
      const status = response?.status || 200;
      return route.fulfill({ status, contentType: 'application/json', body: JSON.stringify(status < 400
        ? { code: 0, data: response?.data ?? {}, message: 'ok', requestId: 'org-browser-test' }
        : { code: response?.code || 1004, message: response?.message || '测试请求失败', requestId: 'org-browser-test' }) });
    }
    const asset = path.resolve(dist, url.pathname.startsWith('/assets/') ? url.pathname.slice(1) : 'index.html');
    const relative = path.relative(dist, asset);
    if (relative.startsWith('..') || path.isAbsolute(relative)) return route.abort();
    return route.fulfill({ status: 200, body: await fs.readFile(asset), contentType: asset.endsWith('.js') ? 'text/javascript' : asset.endsWith('.css') ? 'text/css' : 'text/html' });
  });
  const capture = async name => {
    if (!process.env.STARPAGE_BROWSER_OUTPUT) return;
    await fs.mkdir(process.env.STARPAGE_BROWSER_OUTPUT, { recursive: true });
    await page.screenshot({ path: path.join(process.env.STARPAGE_BROWSER_OUTPUT, name + '.png'), fullPage: true });
  };
  const widths = async (route, dialog) => {
    for (const width of [1440, 1024, 768, 390]) {
      await page.setViewportSize({ width, height: 900 });
      const scrollWidth = await page.evaluate(() => document.documentElement.scrollWidth);
      assert.equal(scrollWidth, width, `${route} 在 ${width}px 出现整页横向溢出`);
      if (dialog) {
        const bounds = await dialog.boundingBox();
        assert.ok(bounds && bounds.x >= 0 && bounds.x + bounds.width <= width + 1, `${route} 弹窗超出 ${width}px`);
      }
      measurements.push({ route, width, scrollWidth });
    }
  };
  const checkFonts = async selectors => {
    const cdp = await context.newCDPSession(page);
    try {
      await cdp.send('DOM.enable'); await cdp.send('CSS.enable');
      const document = await cdp.send('DOM.getDocument');
      for (const selector of selectors) {
        const { nodeId } = await cdp.send('DOM.querySelector', { nodeId: document.root.nodeId, selector });
        assert.ok(nodeId, '字体目标缺失 ' + selector);
        const result = await cdp.send('CSS.getPlatformFontsForNode', { nodeId });
        const families = result.fonts.map(font => font.familyName);
        fonts.push({ selector, families });
        if (process.platform === 'win32') assert.ok(families.includes('Microsoft YaHei'), `${selector} 未使用微软雅黑`);
      }
    } finally { await cdp.detach(); }
  };
  const finish = () => {
    assert.deepEqual(errors, [], '页面出现运行时错误');
    t.diagnostic(JSON.stringify({ measurements, fonts }));
  };
  return { context, page, requests, widths, capture, checkFonts, finish };
}
module.exports = { openApp };
