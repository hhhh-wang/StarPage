const assert = require('node:assert/strict');
const fs = require('node:fs/promises');
const path = require('node:path');
const { after } = require('node:test');
let browserLaunch;
after(async () => { if (browserLaunch) await (await browserLaunch).close(); });

function playwright() {
  for (const source of ['playwright-core', '../../org-admin/node_modules/playwright-core', '../../admin/node_modules/playwright-core']) {
    try { return require(source); }
    catch (error) { if (error.code !== 'MODULE_NOT_FOUND') throw error; }
  }
  throw new Error('未找到现有 Playwright 依赖，请先安装仓库依赖。');
}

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

async function openApp(t, handleAPI) {
  const dist = path.resolve(__dirname, '../dist');
  await fs.access(path.join(dist, 'index.html'));
  browserLaunch ||= browserExecutable().then(executablePath => playwright().chromium.launch({ executablePath, headless: true }));
  const browser = await browserLaunch;
  const context = await browser.newContext({ viewport: { width: 1440, height: 900 }, locale: 'zh-CN', acceptDownloads: true, serviceWorkers: 'block' });
  t.after(() => context.close());
  const page = await context.newPage();
  page.setDefaultTimeout(8000);
  const errors = [], requests = [], measurements = [], fonts = [], blocked = [];
  page.on('pageerror', error => errors.push(error.message));
  await context.route('**/*', async route => {
    const request = route.request(), url = new URL(request.url());
    // Every request is fulfilled in memory; no local service or external account is contacted.
    if (url.origin !== 'http://starpage.test') {
      blocked.push({ origin: url.origin, pathname: url.pathname });
      return route.abort();
    }
    if (url.pathname.startsWith('/api/') || url.pathname.startsWith('/fixtures/')) {
      const query = new URLSearchParams(url.search);
      query.delete('token');
      requests.push({ method: request.method(), pathname: url.pathname, search: query.size ? '?' + query : '' });
      const response = await handleAPI(request, url);
      if (response?.abort) return route.abort(response.abort);
      if (response && Object.hasOwn(response, 'body')) return route.fulfill(response);
      const status = response?.status || 200;
      return route.fulfill({ status, contentType: 'application/json', body: JSON.stringify(status < 400
        ? { code: 0, data: response && Object.hasOwn(response, 'data') ? response.data : {}, message: 'ok', requestId: 'studio-browser-test' }
        : { code: response?.code || 1004, message: response?.message || '测试请求失败', requestId: 'studio-browser-test' }) });
    }
    const asset = path.resolve(dist, url.pathname.startsWith('/assets/') ? url.pathname.slice(1) : 'index.html');
    const relative = path.relative(dist, asset);
    if (relative.startsWith('..') || path.isAbsolute(relative)) return route.abort();
    const mime = { '.js': 'text/javascript', '.css': 'text/css', '.html': 'text/html', '.svg': 'image/svg+xml', '.woff2': 'font/woff2' };
    return route.fulfill({ status: 200, body: await fs.readFile(asset), contentType: mime[path.extname(asset)] || 'application/octet-stream' });
  });
  const settled = () => page.evaluate(async () => {
    await new Promise(resolve => requestAnimationFrame(() => requestAnimationFrame(resolve)));
    const finite = document.getAnimations().filter(animation => Number.isFinite(animation.effect?.getComputedTiming().endTime));
    await Promise.allSettled(finite.map(animation => animation.finished));
    await new Promise(resolve => requestAnimationFrame(resolve));
  });
  const capture = async (name, fullPage = true) => {
    if (!process.env.STARPAGE_BROWSER_OUTPUT) return;
    await settled();
    await fs.mkdir(process.env.STARPAGE_BROWSER_OUTPUT, { recursive: true });
    await page.screenshot({ path: path.join(process.env.STARPAGE_BROWSER_OUTPUT, name + '.png'), fullPage });
  };
  const widths = async (route, dialog) => {
    for (const width of [1440, 1024, 768, 390]) {
      await page.setViewportSize({ width, height: 900 });
      await settled();
      const dimensions = await page.evaluate(() => ({ width: document.documentElement.clientWidth, scrollWidth: document.documentElement.scrollWidth }));
      measurements.push({ route, width, scrollWidth: dimensions.scrollWidth });
      assert.ok(dimensions.scrollWidth <= width + 1, `${route} 在 ${width}px 出现整页横向溢出（${dimensions.scrollWidth}px）`);
      if (dialog) {
        const bounds = await dialog.boundingBox();
        assert.ok(bounds && bounds.x >= -1 && bounds.x + bounds.width <= width + 1, `${route} 弹窗超出 ${width}px`);
        assert.ok(bounds.y >= -1 && bounds.y + bounds.height <= 901, `${route} 弹窗超出可见高度`);
      }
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
        const numeric = await page.locator(selector).first().evaluate(element => getComputedStyle(element).fontVariantNumeric);
        fonts.push({ route: new URL(page.url()).pathname, selector, families, numeric });
        if (process.platform === 'win32') assert.ok(families.includes('Microsoft YaHei'), `${selector} 未实际使用微软雅黑（${families.join(', ')}）`);
        assert.match(numeric, /lining-nums.*tabular-nums/, `${selector} 数字未使用等高等宽形式`);
      }
    } finally { await cdp.detach(); }
  };
  const checkNumeric = async selector => {
    const result = await page.locator(selector).first().evaluate(element => {
      const style = getComputedStyle(element);
      const samples = '0123456789'.split('').map(digit => {
        const span = document.createElement('span');
        span.textContent = digit;
        span.style.cssText = `font:${style.font};font-variant-numeric:${style.fontVariantNumeric};line-height:${style.lineHeight};position:absolute;visibility:hidden;white-space:pre`;
        element.appendChild(span);
        const bounds = span.getBoundingClientRect(); span.remove();
        return { width: bounds.width, height: bounds.height };
      });
      return { family: style.fontFamily, numeric: style.fontVariantNumeric, samples };
    });
    assert.match(result.numeric, /lining-nums.*tabular-nums/);
    assert.ok(Math.max(...result.samples.map(value => value.width)) - Math.min(...result.samples.map(value => value.width)) <= 0.05, '数字宽度不一致');
    assert.ok(Math.max(...result.samples.map(value => value.height)) - Math.min(...result.samples.map(value => value.height)) <= 0.05, '数字高度不一致');
    return result;
  };
  const checkTypography = async () => {
    const result = await page.locator('body').evaluate(body => {
      const ignored = '.page-surface,.preview-page,.thumb-canvas,.canvas-object,.editor-preview-page,.book-page-canvas,script,style,svg';
      const text = document.createTreeWalker(body, NodeFilter.SHOW_TEXT);
      const elements = new Set();
      while (text.nextNode()) {
        const node = text.currentNode, parent = node.parentElement;
        if (node.textContent.trim() && parent && !parent.closest(ignored) && parent.getClientRects().length && getComputedStyle(parent).visibility !== 'hidden') elements.add(parent);
      }
      for (const element of body.querySelectorAll('input,textarea,select')) if (!element.closest(ignored) && element.getClientRects().length) elements.add(element);
      const rows = [...elements].map(element => { const style = getComputedStyle(element); return { sample: element.textContent.trim().slice(0, 45), family: style.fontFamily, numeric: style.fontVariantNumeric, size: Number.parseFloat(style.fontSize) }; });
      return { count: rows.length, invalid: rows.filter(row => !row.family.startsWith('"Microsoft YaHei"') || !/lining-nums.*tabular-nums/.test(row.numeric)), smallest: Math.min(...rows.map(row => row.size)) };
    });
    assert.ok(result.count > 0, '页面没有可验证的界面文字');
    assert.deepEqual(result.invalid, [], '部分界面文字未使用统一微软雅黑与数字样式');
    return result;
  };
  const checkCopy = async () => {
    const labels = await page.locator('body').evaluate(body => {
      const ignored = '.page-surface,.preview-page,.thumb-canvas,.canvas-object,.editor-preview-page,.book-page-canvas';
      const walker = document.createTreeWalker(body, NodeFilter.SHOW_TEXT);
      const found = [];
      while (walker.nextNode()) {
        const node = walker.currentNode;
        if (!node.parentElement.closest(ignored) && node.parentElement.getClientRects().length && node.textContent.includes('绘本')) found.push(node.textContent.trim());
      }
      for (const element of body.querySelectorAll('[aria-label]')) {
        if (!element.closest(ignored) && element.getAttribute('aria-label').includes('绘本')) found.push(element.getAttribute('aria-label'));
      }
      return found;
    });
    assert.deepEqual(labels, [], '界面文案仍包含绘本');
  };
  const finish = () => {
    assert.deepEqual(errors, [], '页面出现运行时错误');
    t.diagnostic(JSON.stringify({ measurements, fonts, blockedRequests: blocked.length }));
  };
  return { context, page, requests, errors, measurements, fonts, widths, settled, capture, checkFonts, checkNumeric, checkTypography, checkCopy, finish };
}

module.exports = { openApp };
