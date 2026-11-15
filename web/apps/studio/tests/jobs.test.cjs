const assert = require("node:assert/strict");
const test = require("node:test");
const fs = require("node:fs");
const path = require("node:path");
const vm = require("node:vm");
const ts = require("typescript");

const settle = () => new Promise(setImmediate);
const job = (status, progress = 0) => ({ id: "job-test", status, progress });

function harness(get, token = "test-only-token") {
  const timers = new Map(); const sources = []; const requests = []; let id = 0;
  class ApiError extends Error { constructor(status) { super("读取失败"); this.status = status; } }
  class EventSource {
    constructor(url) { this.url = url; this.handlers = {}; this.closed = false; sources.push(this); }
    addEventListener(type, callback) { this.handlers[type] = callback; }
    close() { this.closed = true; }
    event(type, value) { this.handlers[type]?.({ data: typeof value === "string" ? value : JSON.stringify(value) }); }
  }
  const exports = {};
  const source = fs.readFileSync(path.join(__dirname, "../src/lib/jobs.ts"), "utf8");
  vm.runInNewContext(ts.transpileModule(source, { compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022 } }).outputText, {
    exports, AbortController, EventSource,
    localStorage: { getItem: () => token },
    window: { setTimeout(callback, delay) { const key = ++id; timers.set(key, { callback, delay }); return key; }, clearTimeout(key) { timers.delete(key); } },
    require(name) {
      if (name === "@starpage/api-client") return { ApiError };
      if (name === "./api") return { API_BASE_URL: "", TOKEN_KEY: "test-key", api: { get(...args) { requests.push(args); return get(...args); } } };
      throw new Error(name);
    },
  });
  return { ...exports, timers, sources, requests, ApiError,
    async tick() { const [key, value] = timers.entries().next().value || []; assert.ok(value, "没有待触发定时器"); timers.delete(key); value.callback(); await settle(); },
  };
}

test("任务监听：收到进度后断线仍切到轮询，成功不依赖 done 事件", async () => {
  const env = harness(async () => job("succeeded", 100)); const states = [];
  const watcher = env.watchJob("job-test", undefined, (state) => states.push(state));
  env.sources[0].event("progress", job("running", 30));
  env.sources[0].onerror();
  const result = await watcher.promise;
  assert.equal(result.status, "succeeded"); assert.equal(env.requests.length, 1);
  assert.ok(states.includes("streaming")); assert.ok(states.includes("polling"));
  assert.equal(env.sources[0].closed, true); assert.equal(env.timers.size, 0);
});

test("任务监听：终态 progress 直接结束且忽略后续事件", async () => {
  const env = harness(async () => { throw new Error("不应轮询"); }); const progress = [];
  const watcher = env.watchJob("job-test", (value) => progress.push(value.status));
  env.sources[0].event("progress", job("succeeded", 100));
  await watcher.promise;
  env.sources[0].event("done", job("succeeded", 100)); env.sources[0].onerror();
  assert.deepEqual(progress, ["succeeded"]); assert.equal(env.requests.length, 0); assert.equal(env.timers.size, 0);
});

test("任务监听：损坏事件、错误任务 ID、无进度超时都进入轮询", async () => {
  for (const reason of ["malformed", "wrong-id", "silent"]) {
    const env = harness(async () => job("succeeded", 100));
    const watcher = env.watchJob("job-test");
    if (reason === "malformed") env.sources[0].event("progress", "not json");
    if (reason === "wrong-id") env.sources[0].event("progress", { ...job("running"), id: "other" });
    if (reason === "silent") { env.sources[0].event("progress", job("running", 10)); assert.equal([...env.timers.values()][0].delay, 12000); await env.tick(); }
    await watcher.promise; assert.equal(env.requests.length, 1);
  }
});

test("任务监听：读取故障退避重试，超过限制只报告连接中断", async () => {
  const env = harness(async () => { throw new Error("临时网络故障"); }, null);
  const watcher = env.watchJob("job-test");
  const failure = watcher.promise.catch((error) => error);
  await settle();
  for (const delay of [1000, 2000, 4000, 8000]) { assert.equal([...env.timers.values()][0].delay, delay); await env.tick(); }
  assert.ok(await failure instanceof env.JobObservationError);
  assert.equal(env.requests.length, 5); assert.equal(env.timers.size, 0);
});

test("任务监听：恢复成功后清零失败计数，任务失败立即结束", async () => {
  let call = 0;
  const env = harness(async () => { if (++call === 1) throw new Error("offline"); return call === 2 ? job("running", 40) : { ...job("failed"), error: "上游拒绝生成" }; }, null);
  const watcher = env.watchJob("job-test"); const result = watcher.promise.catch((e) => e);
  await settle(); await env.tick();
  assert.equal([...env.timers.values()][0].delay, 1200);
  await env.tick(); assert.equal((await result).message, "上游拒绝生成"); assert.equal(env.timers.size, 0);
});

test("任务监听：取消观察会中止在途读取且不再更新页面", async () => {
  let complete; const progress = [];
  const env = harness(() => new Promise((resolve) => { complete = resolve; }), null);
  const watcher = env.watchJob("job-test", (value) => progress.push(value));
  watcher.cancel();
  assert.equal(env.requests[0][2].signal.aborted, true);
  complete(job("succeeded", 100)); await settle();
  assert.equal(progress.length, 0); assert.equal(env.timers.size, 0);
});
