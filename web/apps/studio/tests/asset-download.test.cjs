const assert = require("node:assert/strict");
const test = require("node:test");
const fs = require("node:fs");
const path = require("node:path");
const vm = require("node:vm");
const ts = require("typescript");
const exportsUnderTest = {};
vm.runInNewContext(ts.transpileModule(fs.readFileSync(path.join(__dirname, "../../../packages/api-client/src/index.ts"), "utf8"), { compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022 } }).outputText, {
  exports: exportsUnderTest, URL, URLSearchParams, Headers, FormData, Blob, fetch, AbortController, DOMException, setTimeout, clearTimeout,
});

test("素材下载：API 文件附会话，外部文件不泄露令牌或 Cookie", async () => {
  const requests = [];
  const api = exportsUnderTest.createApiClient({ baseUrl: "https://api.example.invalid", getToken: () => "test-placeholder", fetcher: async (url, init) => { requests.push({ url, init }); return new Response("binary"); } });
  await api.assetBlob("/api/v1/artifacts/item/download", "https://studio.example.invalid");
  await api.assetBlob("https://cdn.example.invalid/object.png", "https://studio.example.invalid");
  assert.equal(requests[0].url, "https://api.example.invalid/api/v1/artifacts/item/download");
  assert.equal(requests[0].init.headers.Authorization, "Bearer test-placeholder");
  assert.equal(requests[0].init.redirect, "error");
  assert.equal(requests[1].init.headers, undefined);
  assert.equal(requests[1].init.credentials, "omit");
});

test("素材下载：401 刷新一次后读取文件，外部 401 不刷新会话", async () => {
  let refreshed = 0; let count = 0;
  const api = exportsUnderTest.createApiClient({ baseUrl: "https://api.example.invalid", getToken: () => "test", refreshToken: async () => { refreshed++; return "next-test"; }, fetcher: async () => ++count === 1 ? new Response('{"message":"过期"}', { status: 401 }) : new Response("content") });
  const result = await api.assetBlob("/asset", "https://studio.example.invalid");
  assert.equal(await result.text(), "content"); assert.equal(refreshed, 1); assert.equal(count, 2);
  count = 0;
  await assert.rejects(api.assetBlob("https://cdn.example.invalid/asset", "https://studio.example.invalid"));
  assert.equal(refreshed, 1); assert.equal(count, 1);
});

test("素材下载：拒绝脚本/数据和带账号的 URL，保留 API 错误说明", async () => {
  let requests = 0;
  const api = exportsUnderTest.createApiClient({ fetcher: async () => { requests++; return new Response('{"code":1004,"message":"文件已过期","requestId":"test-id"}', { status: 404 }); } });
  for (const url of ["javascript:alert(1)", "data:text/plain,hello", "https://user:pass@example.invalid/file"]) await assert.rejects(api.assetBlob(url, "https://app.example.invalid"));
  assert.equal(requests, 0);
  await assert.rejects(api.assetBlob("/api/file", "https://app.example.invalid"), (error) => error.message === "文件已过期" && error.requestId === "test-id");
});
