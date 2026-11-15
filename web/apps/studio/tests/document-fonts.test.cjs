const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');
const ts = require('typescript');
const source = fs.readFileSync(path.join(__dirname, '../../../packages/ui/src/document-fonts.ts'), 'utf8');
function load(globals = {}) {
  const exports = {};
  vm.runInNewContext(ts.transpileModule(source, { compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022 } }).outputText, { exports, ...globals });
  return exports;
}
test('作品字体：SSR不访问DOM，字体请求失败仍完成并共享一次加载', async () => {
  await load().loadDocumentFonts();
  const handlers = new Map(), links = [];
  const element = { addEventListener: (name, handler) => handlers.set(name, handler) };
  const fonts = load({ document: { createElement: () => element, head: { appendChild: link => links.push(link) } }, window: { setTimeout: () => 1, clearTimeout() {} } });
  const one = fonts.loadDocumentFonts(), two = fonts.loadDocumentFonts();
  assert.equal(one, two); assert.equal(links.length, 1); assert.equal(element.rel, 'stylesheet');
  handlers.get('error')(); await one;
});
test('作品字体：网络一直无响应按超时降级而不阻断页面', async () => {
  let timeout;
  const fonts = load({ document: { createElement: () => ({ addEventListener() {} }), head: { appendChild() {} } }, window: { setTimeout: handler => { timeout = handler; return 1; }, clearTimeout() {} } });
  const pending = fonts.loadDocumentFonts(); timeout(); await pending;
});
