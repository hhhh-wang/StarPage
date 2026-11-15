const assert = require('node:assert/strict');
const fs = require('node:fs/promises');
const path = require('node:path');
const net = require('node:net');
const { pathToFileURL } = require('node:url');
const { randomUUID } = require('node:crypto');
const { after } = require('node:test');

const origin = 'http://starpage.test';
const output = path.resolve(__dirname, '../.output');
const { chromium } = require('playwright-core');
const widths = [1440, 1024, 768, 390];
let nitro;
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

async function useBuiltNitro() {
  if (!nitro) {
    process.env.NUXT_PUBLIC_API_BASE = origin;
    process.env.NUXT_PUBLIC_SITE_BASE = origin;
    process.env.NUXT_PUBLIC_STUDIO_BASE = 'http://starpage-studio.test';
    // Windows 的打包入口使用占位 file URL；这里只补齐测试进程上下文。
    globalThis._importMeta_ = { url: pathToFileURL(path.join(output, 'server/chunks/virtual/entry.mjs')).href, env: process.env };
    const module = await import(pathToFileURL(path.join(output, 'server/chunks/_/nitro.mjs')).href);
    assert.equal(typeof module.b, 'function', 'Nuxt 构建必须提供 useNitroApp，不能导入会监听端口的 server/index.mjs');
    nitro = module.b();
  }
  return nitro;
}

function responseBody(result) {
  if (Object.hasOwn(result || {}, 'body')) return result;
  const status = result?.status || 200;
  return {
    status,
    headers: { 'content-type': 'application/json' },
    body: JSON.stringify(status < 400
      ? { code: 0, data: result?.data ?? {}, message: 'ok', requestId: 'site-browser-test' }
      : { code: result?.code || 1004, message: result?.message || '隔离测试请求失败', requestId: 'site-browser-test' }),
  };
}

function contentType(filename) {
  return ({ '.js': 'text/javascript', '.mjs': 'text/javascript', '.css': 'text/css', '.json': 'application/json', '.svg': 'image/svg+xml', '.png': 'image/png', '.jpg': 'image/jpeg', '.webp': 'image/webp', '.ico': 'image/x-icon', '.woff2': 'font/woff2', '.woff': 'font/woff', '.txt': 'text/plain' })[path.extname(filename)] || 'application/octet-stream';
}

async function openSite(t, handleAPI, options = {}) {
  const originalFetch = globalThis.fetch, originalListen = net.Server.prototype.listen;
  const requests = [], fontRequests = [], errors = [], hydrationErrors = [], unexpected = [], measurements = [], fonts = [], documents = [];
  let context;
  // 内部 SSR 和浏览器均不允许发出真实网络请求或创建服务端口。
  net.Server.prototype.listen = function () { throw new Error('Site 浏览器验收禁止监听端口'); };
  t.after(async () => {
    try { if (context) await context.close(); }
    finally { globalThis.fetch = originalFetch; net.Server.prototype.listen = originalListen; }
  });
  async function apiResponse(request, url, source) {
    requests.push({ method: request.method(), pathname: url.pathname, source });
    const value = await handleAPI(request, url, source);
    if (!value) {
      unexpected.push(`${source} ${request.method()} ${url.pathname}`);
      return responseBody({ status: 501, message: '该接口未配置隔离测试响应' });
    }
    return responseBody(value);
  }
  globalThis.fetch = async (input, init = {}) => {
    const url = new URL(typeof input === 'string' || input instanceof URL ? String(input) : input.url, origin);
    if (url.origin !== origin || !url.pathname.startsWith('/api/')) {
      unexpected.push(`SSR ${url.origin}${url.pathname}`);
      throw new Error('SSR 请求越过隔离数据边界');
    }
    const request = {
      method: () => init.method || input.method || 'GET',
      postDataJSON: () => typeof init.body === 'string' ? JSON.parse(init.body) : null,
    };
    const value = await apiResponse(request, url, 'ssr');
    return new Response(value.body, { status: value.status, headers: value.headers || { 'content-type': value.contentType || 'application/json' } });
  };
  const app = await useBuiltNitro();
  browserLaunch ||= browserExecutable().then(executablePath => chromium.launch({ executablePath, headless: true }));
  const browser = await browserLaunch;
  context = await browser.newContext({ viewport: { width: 1440, height: 900 }, locale: 'zh-CN', acceptDownloads: true });
  if (options.authenticated) {
    await context.addCookies([{ name: 'starpage_site_token', value: randomUUID(), url: origin }]);
  }
  if (options.initialize) await context.addInitScript(options.initialize);
  const page = await context.newPage();
  page.setDefaultTimeout(10000);
  page.on('pageerror', error => errors.push(error.message));
  page.on('console', message => { if (/hydration.*mismatch|mismatch.*hydration/i.test(message.text())) hydrationErrors.push(message.text()); });
  await context.route('**/*', async route => {
    const request = route.request(), url = new URL(request.url());
    if (url.hostname === 'fonts.googleapis.com') {
      fontRequests.push(url.pathname);
      return options.fontsUnavailable ? route.abort() : route.fulfill({ status: 200, contentType: 'text/css', body: '' });
    }
    if (url.origin !== origin) {
      unexpected.push(`browser ${url.origin}${url.pathname}`);
      return route.abort();
    }
    if (url.pathname.startsWith('/api/')) return route.fulfill(await apiResponse(request, url, 'browser'));
    if (request.resourceType() === 'document') {
      const headers = { host: url.host, cookie: request.headers().cookie || '' };
      const response = await app.localFetch(url.pathname + url.search, { headers });
      const body = await response.text();
      documents.push({ route: url.pathname, status: response.status, ssr: body.includes('__NUXT_DATA__') && body.includes('data-ssr="true"') });
      const responseHeaders = Object.fromEntries(response.headers);
      delete responseHeaders['content-length'];
      return route.fulfill({ status: response.status, headers: responseHeaders, body });
    }
    const publicDirectory = path.join(output, 'public');
    const filename = path.resolve(publicDirectory, '.' + decodeURIComponent(url.pathname));
    const relative = path.relative(publicDirectory, filename);
    if (relative.startsWith('..') || path.isAbsolute(relative)) return route.abort();
    try { return route.fulfill({ status: 200, body: await fs.readFile(filename), contentType: contentType(filename) }); }
    catch (failure) {
      if (url.pathname === '/favicon.ico') return route.fulfill({ status: 204, body: '' });
      unexpected.push(`asset ${url.pathname}`);
      return route.fulfill({ status: 404, body: '' });
    }
  });

  const ready = async () => {
    await page.bringToFront();
    await page.waitForFunction(() => !!document.querySelector('#__nuxt')?.__vue_app__);
    await page.evaluate(() => new Promise(resolve => requestAnimationFrame(() => requestAnimationFrame(resolve))));
  };
  const goto = async route => {
    const response = await page.goto(origin + route, { waitUntil: 'networkidle' });
    assert.equal(response.status(), 200, `${route} SSR 状态码`);
    await ready();
  };
  const capture = async name => {
    if (!process.env.STARPAGE_BROWSER_OUTPUT) return;
    await fs.mkdir(process.env.STARPAGE_BROWSER_OUTPUT, { recursive: true });
    await page.screenshot({ path: path.join(process.env.STARPAGE_BROWSER_OUTPUT, name + '.png'), fullPage: true });
  };
  const typography = async route => {
    assert.equal((await page.locator('body').innerText()).includes('绘本'), false, `${route} 平台文案仍出现旧名称`);
    assert.equal(await page.locator('[aria-label*="绘本"]').count(), 0, `${route} 无障碍标签仍出现旧名称`);
    const result = await page.evaluate(() => {
      const visible = element => !!(element.getClientRects().length && getComputedStyle(element).visibility !== 'hidden');
      const elements = [...document.body.querySelectorAll('*')].filter(element => element instanceof HTMLElement && visible(element) && !element.closest('.book-canvas') && [...element.childNodes].some(node => node.nodeType === Node.TEXT_NODE && node.textContent.trim()));
      const invalid = elements.flatMap(element => {
        const style = getComputedStyle(element), selector = element.tagName.toLowerCase() + (element.className ? '.' + String(element.className).split(/\s+/).join('.') : '');
        const failures = [];
        if (!/^["']?Microsoft YaHei["']?(?:,|$)/.test(style.fontFamily)) failures.push({ selector, fontFamily: style.fontFamily });
        if (!style.fontVariantNumeric.includes('lining-nums') || !style.fontVariantNumeric.includes('tabular-nums')) failures.push({ selector, numeric: style.fontVariantNumeric });
        return failures;
      });
      const numeric = elements.find(element => /[0-9]/.test(element.textContent));
      const style = getComputedStyle(numeric || document.body), probe = document.createElement('span');
      probe.textContent = '0123456789';
      Object.assign(probe.style, { position: 'fixed', left: '0', top: '0', visibility: 'hidden', whiteSpace: 'nowrap', fontFamily: style.fontFamily, fontSize: style.fontSize, fontWeight: style.fontWeight, fontVariantNumeric: style.fontVariantNumeric, letterSpacing: '0' });
      document.body.append(probe);
      const digits = Array.from({ length: 10 }, (_, index) => {
        const range = document.createRange(); range.setStart(probe.firstChild, index); range.setEnd(probe.firstChild, index + 1);
        const rect = range.getBoundingClientRect(); return { width: rect.width, height: rect.height };
      });
      probe.remove();
      return { count: elements.length, numericCount: elements.filter(element => /[0-9]/.test(element.textContent)).length, invalid, digits };
    });
    assert.ok(result.count > 0, `${route} 应渲染可见界面文字`);
    assert.deepEqual(result.invalid, [], `${route} 界面未统一微软雅黑或等高等宽数字`);
    const digitWidths = result.digits.map(digit => digit.width), digitHeights = result.digits.map(digit => digit.height);
    assert.ok(Math.max(...digitWidths) - Math.min(...digitWidths) <= 0.04, `${route} 数字宽度不一致`);
    assert.ok(Math.max(...digitHeights) - Math.min(...digitHeights) <= 0.04, `${route} 数字行高不一致`);
    return { elements: result.count, numericElements: result.numericCount };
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
        fonts.push({ route: new URL(page.url()).pathname, selector, families });
        if (process.platform === 'win32') assert.ok(families.includes('Microsoft YaHei'), `${selector} 实际未使用微软雅黑：${families.join(', ')}`);
      }
    } finally { await cdp.detach(); }
  };
  const checkWidths = async (route, dialog) => {
    for (const width of widths) {
      await page.setViewportSize({ width, height: 900 });
      await ready();
      const scrollWidth = await page.evaluate(() => document.documentElement.scrollWidth);
      assert.equal(scrollWidth, width, `${route} 在 ${width}px 出现整页横向溢出`);
      if (dialog) {
        const bounds = await dialog.boundingBox();
        assert.ok(bounds && bounds.x >= 0 && bounds.x + bounds.width <= width + 1, `${route} 弹窗超出 ${width}px`);
      }
      measurements.push({ route, width, scrollWidth, ...await typography(route) });
    }
  };
  const finish = () => {
    assert.deepEqual(errors, [], '页面出现运行时错误');
    assert.deepEqual(hydrationErrors, [], 'SSR 与客户端出现水合不一致');
    assert.deepEqual(unexpected, [], '出现未隔离的网络请求或缺失构建资源');
    assert.ok(documents.every(document => document.status === 200 && document.ssr), '每次首次加载必须经过真实 SSR');
    t.diagnostic(JSON.stringify({ documents: documents.length, measurements, fonts }));
  };
  return { context, page, goto, ready, requests, fontRequests, capture, checkWidths, checkFonts, typography, finish };
}

module.exports = { openSite, widths, origin };
