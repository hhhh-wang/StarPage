import { chromium } from 'playwright-core';
import fs from 'node:fs/promises';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const maximumOutput = 128 * 1024 * 1024;
const aliases = new Map([
  ['microsoft yahei', ['microsoft yahei', 'microsoft yahei ui', '微软雅黑']],
  ['kaiti', ['kaiti', '楷体']], ['simsun', ['simsun', '宋体']],
  ['noto serif sc', ['noto serif sc', 'noto serif cjk sc']],
  ['noto sans sc', ['noto sans sc', 'noto sans cjk sc']],
]);

async function fonts(directory) {
  if (!directory) return [];
  const root = await fs.realpath(directory);
  const manifest = JSON.parse(await fs.readFile(path.join(root, 'manifest.json'), 'utf8'));
  const loaded = [];
  for (const [family, file] of Object.entries(manifest)) {
    if (typeof file !== 'string' || typeof family !== 'string' || !family.trim() || family.length > 128 || /[\r\n\\"'{};()]/.test(family)) throw new Error('render-font-configuration');
    const target = await fs.realpath(path.resolve(root, file));
    const relative = path.relative(root, target);
    if (relative.startsWith('..') || path.isAbsolute(relative) || !/\.(woff2?|ttf|otf)$/i.test(target)) throw new Error('render-font-configuration');
    const stat = await fs.stat(target);
    if (!stat.isFile() || stat.size > 32 * 1024 * 1024) throw new Error('render-font-configuration');
    loaded.push({ family, data: (await fs.readFile(target)).toString('base64') });
  }
  return loaded;
}

export async function renderLayout(request, options = {}) {
  if (!request || typeof request.html !== 'string' || request.html.length > 64 * 1024 * 1024 || !Array.isArray(request.pages) || !request.pages.length || request.pages.length > 200) throw new Error('render-request-invalid');
  let totalPixels = 0;
  for (const page of request.pages) {
    if (!/^render-page-\d{4}$/.test(page.id) || !Number.isInteger(page.width) || !Number.isInteger(page.height) || page.width < 1 || page.height < 1 || page.width > 8000 || page.height > 8000) throw new Error('render-request-invalid');
    totalPixels += page.width * page.height;
  }
  if (totalPixels > 320_000_000) throw new Error('render-size-limit');
  const executablePath = options.executablePath || process.env.CHROME_PATH;
  if (!executablePath) throw new Error('render-browser-unavailable');
  const browser = await chromium.launch({ executablePath, headless: true, timeout: 15000 });
  let canceled = false;
  const cancelFile = options.cancelPath || process.env.RENDERER_CANCEL_FILE;
  const cancellation = cancelFile ? setInterval(async () => {
    if (canceled) return;
    if (await fs.access(cancelFile).then(() => true, () => false)) {
      canceled = true;
      await browser.close().catch(() => {});
    }
  }, 100) : undefined;
  try {
    const context = await browser.newContext({ locale: 'zh-CN', timezoneId: 'Asia/Shanghai', javaScriptEnabled: false, deviceScaleFactor: 1 });
    await context.route('**/*', route => route.abort());
    const page = await context.newPage();
    page.setDefaultTimeout(15000);
    await page.setContent(request.html, { waitUntil: 'load' });
    const loadedFonts = await fonts(options.fontDirectory || process.env.RENDERER_FONT_DIRECTORY);
    if (loadedFonts.length) {
      await page.evaluate(async entries => {
        for (const entry of entries) {
          const face = new FontFace(entry.family, `url(data:font/woff2;base64,${entry.data})`);
          document.fonts.add(await face.load());
        }
      }, loadedFonts);
    }
    await page.evaluate(async () => {
      await document.fonts.ready;
      await Promise.all([...document.images].map(async image => {
        await image.decode();
        if (!image.naturalWidth || !image.naturalHeight) throw new Error('render-media-invalid');
      }));
    });
    const cdp = await context.newCDPSession(page);
    await cdp.send('DOM.enable');
    await cdp.send('CSS.enable');
    const families = await page.locator('[data-font-family]').evaluateAll(nodes => [...new Set(nodes.map(node => node.dataset.fontFamily))]);
    for (const family of families) {
      const loaded = loadedFonts.some(font => font.family === family);
      if (loaded) continue;
      const id = await page.evaluate(family => {
        const element = document.createElement('span');
        element.id = `font-verify-${document.querySelectorAll('[id^="font-verify-"]').length}`;
        element.textContent = '星页中文 0123456789';
        element.style.cssText = `position:fixed;left:0;top:0;font-size:20px;font-family:"${family}";z-index:2147483647;`;
        document.body.appendChild(element);
        return element.id;
      }, family);
      await page.locator(`#${id}`).screenshot({ type: 'png' });
      const root = await cdp.send('DOM.getDocument');
      const node = await cdp.send('DOM.querySelector', { nodeId: root.root.nodeId, selector: `#${id}` });
      const actual = await cdp.send('CSS.getPlatformFontsForNode', { nodeId: node.nodeId });
      const expected = aliases.get(family.toLowerCase()) || [family.toLowerCase()];
      if (!actual.fonts.some(font => expected.includes(font.familyName.toLowerCase()))) throw new Error('render-font-unavailable');
      await page.locator(`#${id}`).evaluate(element => element.remove());
    }
    await cdp.detach();
    await page.emulateMedia({ media: 'print' });
    let size = 0;
    const pages = [];
    for (const specification of request.pages) {
      await page.setViewportSize({ width: specification.width, height: specification.height });
      const sheet = page.locator(`#${specification.id}`);
      const image = await sheet.screenshot({ type: 'png', animations: 'disabled', timeout: 30000 });
      size += image.length;
      if (size > maximumOutput) throw new Error('render-size-limit');
      pages.push({ ...specification, png: image.toString('base64') });
      // 让下一页直接排在视口顶部。长文档滚动截图时，Chromium 可能截到尚未绘制的空白图块。
      if (pages.length < request.pages.length) await sheet.evaluate(element => { element.hidden = true; });
    }
    let pdf;
    if (options.pdf !== false) {
      if (options.booklet) {
        const total = Math.ceil(pages.length / 4) * 4;
        const width = pages[0].width;
        const height = pages[0].height;
        const panels = [];
        const image = index => index < pages.length ? `<img src="data:image/png;base64,${pages[index].png}">` : '<div></div>';
        for (let sheet = 0; sheet < total / 4; sheet++) {
          panels.push(`<section>${image(total - 1 - sheet * 2)}${image(sheet * 2)}</section>`);
          panels.push(`<section>${image(sheet * 2 + 1)}${image(total - 2 - sheet * 2)}</section>`);
        }
        await page.setContent(`<!doctype html><html><head><meta charset="utf-8"><meta http-equiv="Content-Security-Policy" content="default-src 'none';img-src data:;style-src 'unsafe-inline';"><style>@page{size:${width * 2}px ${height}px;margin:0;}html,body{margin:0;}section{width:${width * 2}px;height:${height}px;display:flex;break-after:page;}section:last-child{break-after:auto;}section>*{width:${width}px;height:${height}px;object-fit:contain;}</style></head><body>${panels.join('')}</body></html>`, { waitUntil: 'load' });
        await page.evaluate(() => Promise.all([...document.images].map(image => image.decode())));
      } else {
        await page.evaluate(ids => {
          for (const id of ids) document.getElementById(id).hidden = false;
        }, request.pages.map(specification => specification.id));
      }
      const body = await page.pdf({ printBackground: true, preferCSSPageSize: true, displayHeaderFooter: false, timeout: 45000 });
      if (body.subarray(0, 5).toString() !== '%PDF-') throw new Error('render-output-invalid');
      size += body.length;
      if (size > maximumOutput) throw new Error('render-size-limit');
      pdf = body.toString('base64');
    }
    return { pages, ...(pdf ? { pdf } : {}) };
  } finally {
    if (cancellation) clearInterval(cancellation);
    await browser.close();
  }
}

if (process.argv[1] && path.resolve(process.argv[1]) === fileURLToPath(import.meta.url)) {
  try {
    let input = '';
    for await (const chunk of process.stdin.setEncoding('utf8')) {
      input += chunk;
      if (input.length > 72 * 1024 * 1024) throw new Error('render-size-limit');
    }
    const request = JSON.parse(input);
    const result = await renderLayout(request, { pdf: request.pdf, booklet: request.booklet, fontDirectory: request.fontDirectory });
    process.stdout.write(JSON.stringify(result));
  } catch (error) {
    const code = typeof error?.message === 'string' && /^render-[a-z-]+$/.test(error.message) ? error.message : 'render-failed';
    process.stdout.write(JSON.stringify({ error: code }));
    process.exitCode = 1;
  }
}
