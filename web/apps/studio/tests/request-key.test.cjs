const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');
const { webcrypto, randomUUID } = require('node:crypto');
const ts = require('typescript');
const source = fs.readFileSync(path.join(__dirname, '../../../packages/api-client/src/index.ts'), 'utf8');
function load(crypto) {
  const exports = {};
  vm.runInNewContext(ts.transpileModule(source, { compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022 } }).outputText, { exports, crypto });
  return exports;
}
test('请求标识：HTTP环境没有randomUUID仍生成独立标准UUID', () => {
  const client = load({ getRandomValues: array => webcrypto.getRandomValues(array) });
  const ids = Array.from({ length: 100 }, () => client.createRequestKey());
  for (const id of ids) assert.match(id, /^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/);
  assert.equal(new Set(ids).size, ids.length);
});
test('请求标识：安全上下文原生UUID与缺失随机源错误', () => {
  const id = randomUUID();
  assert.equal(load({ randomUUID: () => id }).createRequestKey(), id);
  assert.throws(() => load({}).createRequestKey(), /浏览器/);
});
