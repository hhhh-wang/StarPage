const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');
const ts = require('../../../apps/studio/node_modules/typescript');
const source = fs.readFileSync(path.join(__dirname, '../src/index.ts'), 'utf8');
const exported = {};
vm.runInNewContext(ts.transpileModule(source, { compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022 } }).outputText, {
  exports: exported, Headers, Response, FormData, Blob, URL, URLSearchParams, fetch, AbortController, DOMException, setTimeout, clearTimeout, crypto: require('node:crypto').webcrypto,
});
const { createApiClient, ApiError } = exported;
const json = (status, payload) => new Response(JSON.stringify(payload), { status, headers: { 'Content-Type': 'application/json' } });

test('账号切换：旧写请求的 401 不刷新、重放或退出新账号', async () => {
  const randomUUID = require('node:crypto').randomUUID;
  let token = randomUUID(), finish;
  const response = new Promise(resolve => { finish = resolve; });
  let calls=0, refreshes=0, signouts=0;
  const client=createApiClient({getToken:()=>token,refreshToken:async()=>{refreshes++;return token;},onUnauthorized:()=>signouts++,fetcher:async()=>{calls++;return response;}});
  const pending=client.post('/api/v1/print/orders',{requestKey:'original-scoped-purchase'});
  token=randomUUID();client.resetSession();finish(json(401,{code:1002,message:'原会话已失效'}));
  await assert.rejects(pending,error=>error.commitUnconfirmed);
  assert.equal(calls,1);assert.equal(refreshes,0);assert.equal(signouts,0);
});

test('账号切换：新账号刷新与旧刷新分别完成，旧回调不能清除新刷新', async () => {
  const randomUUID=require('node:crypto').randomUUID;
  const first=randomUUID(),second=randomUUID(),renewed=randomUUID();let token=first,finishOld,finishNew,refreshes=0,signouts=0;
  const oldRefresh=new Promise(resolve=>{finishOld=resolve;}),newRefresh=new Promise(resolve=>{finishNew=resolve;});
  const client=createApiClient({getToken:()=>token,onUnauthorized:()=>signouts++,refreshToken:()=>++refreshes===1?oldRefresh:newRefresh,fetcher:async(_,init)=>init.headers.get('Authorization')===`Bearer ${renewed}`?json(200,{code:0,data:{scoped:true}}):json(401,{code:1002})});
  const oldRequest=client.get('/api/v1/print/orders');await new Promise(setImmediate);
  token=second;client.resetSession();const newRequest=client.get('/api/v1/print/orders');await new Promise(setImmediate);
  finishOld(first);await assert.rejects(oldRequest,error=>error.code===1002);
  const sharedNewRequest=client.get('/api/v1/print/orders');await new Promise(setImmediate);
  assert.equal(refreshes,2);token=renewed;finishNew(renewed);
  assert.equal((await newRequest).scoped,true);assert.equal((await sharedNewRequest).scoped,true);assert.equal(signouts,0);
});

test('登录失败：错误凭据不触发当前会话刷新或退出', async()=>{
  let refreshes=0,signouts=0;
  const client=createApiClient({refreshToken:async()=>{refreshes++;return null;},onUnauthorized:()=>signouts++,fetcher:async()=>json(401,{code:1002,message:'登录信息不正确'})});
  await assert.rejects(client.post('/api/v1/auth/login',{}),error=>error.status===401&&!error.commitUnconfirmed);
  assert.equal(refreshes,0);assert.equal(signouts,0);
});

test('管理员重新验证：精确begin/disable POST的401不刷新、重放或退出合法会话', async () => {
  const randomUUID = require('node:crypto').randomUUID;
  for (const endpoint of ['/api/admin/v1/auth/mfa/begin', '/api/admin/v1/auth/mfa/disable', '/api/admin/v1/auth/mfa/begin?from=security']) {
    const token = randomUUID(); let calls = 0, refreshes = 0, signouts = 0;
    const client = createApiClient({ getToken: () => token, refreshToken: async () => { refreshes++; return token; }, onUnauthorized: () => signouts++, fetcher: async (_url, init) => { calls++; assert.equal(init.headers.get('Authorization'), `Bearer ${token}`); return json(401, { code: 1002, message: '当前密码或动态验证码不正确' }); } });
    await assert.rejects(client.post(endpoint, { password: randomUUID(), code: '0'.repeat(6) }), error => error.status === 401 && error.code === 1002 && !error.commitUnconfirmed);
    assert.equal(calls, 1); assert.equal(refreshes, 0); assert.equal(signouts, 0);
  }
});

test('管理员重新验证例外范围：GET状态、其他方法和相邻业务路径仍按401刷新策略处理', async () => {
  const randomUUID = require('node:crypto').randomUUID;
  for (const [endpoint, method] of [
    ['/api/admin/v1/auth/mfa/status', 'GET'],
    ['/api/admin/v1/auth/mfa/begin', 'GET'],
    ['/api/admin/v1/auth/mfa/disable', 'PATCH'],
    ['/api/admin/v1/auth/mfa/begin/extra', 'POST'],
    ['/api/v1/auth/mfa/begin', 'POST'],
    ['/api/org/v1/auth/mfa/disable', 'POST'],
    ['/api/admin/v1/jobs', 'POST'],
  ]) {
    let token = randomUUID(), calls = 0, refreshes = 0, signouts = 0;
    const client = createApiClient({ getToken: () => token, refreshToken: async () => { refreshes++; token = randomUUID(); return token; }, onUnauthorized: () => signouts++, fetcher: async () => ++calls === 1 ? json(401, { code: 1002 }) : json(200, { code: 0, data: { current: true } }) });
    assert.equal((await client.request(endpoint, { method, body: method === 'GET' ? undefined : {} })).current, true);
    assert.equal(calls, 2); assert.equal(refreshes, 1); assert.equal(signouts, 0);
  }
  let refreshes = 0, signouts = 0;
  const expired = createApiClient({ refreshToken: async () => { refreshes++; return null; }, onUnauthorized: () => signouts++, fetcher: async () => json(401, { code: 1002 }) });
  await assert.rejects(expired.get('/api/admin/v1/auth/mfa/status'), error => error.status === 401);
  assert.equal(refreshes, 1); assert.equal(signouts, 1);
});

test('写请求：认证刷新保留原请求标识和原正文，输入后续编辑不被重放', async () => {
  const payload = { prompt: '原输入', parameters: { style: '原风格' } };
  const requests = [];
  let token = 'expired-test-placeholder';
  const client = createApiClient({
    getToken: () => token,
    refreshToken: async () => { token = 'renewed-test-placeholder'; return token; },
    fetcher: async (_, init) => {
      requests.push({ body: init.body, trace: init.headers.get('X-Request-ID'), auth: init.headers.get('Authorization') });
      if (requests.length === 1) {
        payload.parameters.style = '请求期间修改的风格';
        return json(401, { code: 1002, message: '测试令牌过期' });
      }
      return json(202, { code: 0, data: { id: 'original-job' }, message: 'ok' });
    },
  });
  assert.equal((await client.post('/api/v1/tools/text-to-image/runs', payload)).id, 'original-job');
  assert.equal(requests.length, 2);
  assert.match(requests[0].trace, /^[0-9a-f-]{36}$/i);
  assert.equal(requests[0].trace, requests[1].trace);
  assert.equal(requests[0].body, requests[1].body);
  assert.equal(JSON.parse(requests[1].body).parameters.style, '原风格');
  assert.equal(requests[1].auth, 'Bearer renewed-test-placeholder');
});

test('写请求：传输中断携带原标识并明确结果未确认，不自动重发', async () => {
  let calls = 0;
  let trace;
  const client = createApiClient({ fetcher: async (_, init) => {
    calls++; trace = init.headers.get('X-Request-ID');
    throw new Error('private-transport-detail-placeholder');
  } });
  await assert.rejects(client.post('/api/v1/jobs', { prompt: '测试输入' }), error => {
    assert.ok(error instanceof ApiError);
    assert.equal(error.commitUnconfirmed, true);
    assert.equal(error.requestId, trace);
    assert.doesNotMatch(error.message, /private-transport-detail/);
    return true;
  });
  assert.equal(calls, 1);
});

test('写请求：缺失数据结构、非 JSON 成功响应和通用服务错误均需先查询', async () => {
  for (const response of [json(200, null), json(200, { code: 0 }), new Response('unexpected-response-placeholder', { status: 200 }), json(500, { code: 5000, message: '服务暂时不可用' })]) {
    const client = createApiClient({ fetcher: async () => response });
    await assert.rejects(client.post('/api/v1/jobs', {}, { headers: { 'X-Request-ID': 'original-trace-test' } }), error => error.commitUnconfirmed && error.requestId === 'original-trace-test');
  }
});

test('写请求：不可编码内容在发送前报错，读取错误不标记为写入未确认', async () => {
  let calls = 0;
  const client = createApiClient({ fetcher: async () => { calls++; return json(200, null); } });
  const body = {}; body.self = body;
  await assert.rejects(client.post('/api/v1/jobs', body), error => error.status === 400 && !error.commitUnconfirmed);
  assert.equal(calls, 0);
  await assert.rejects(client.get('/api/v1/jobs'), error => !error.commitUnconfirmed && error.code === 'invalid_response');
  assert.equal(calls, 1);
});

test('媒体：三端沿各自权限入口读取，外部地址不附凭据', async () => {
  for (const [scope, prefix] of [['user', '/api/v1/media'], ['admin', '/api/admin/v1/media'], ['organization', '/api/org/v1/media']]) {
    const requests = [];
    const client = createApiClient({ baseUrl: 'https://api.invalid', mediaScope: scope, getToken: () => 'media-test-placeholder', fetcher: async (url, init) => { requests.push({ url, init }); return new Response('image bytes', { headers: { 'Content-Type': 'image/png' } }); } });
    await client.assetBlob('https://api.invalid/api/public/v1/assets/test/content', 'https://app.invalid');
    assert.equal(new URL(requests[0].url).pathname, `${prefix}/assets/test/content`);
    assert.equal(requests[0].init.headers.Authorization, 'Bearer media-test-placeholder');
    assert.equal(requests[0].init.redirect, 'error');
    await client.assetBlob('https://external.invalid/api/public/v1/assets/test/content', 'https://app.invalid');
    assert.equal(requests[1].init.headers, undefined);
    assert.equal(requests[1].init.credentials, 'omit');
    assert.doesNotMatch(requests[0].url, /media-test-placeholder/);
  }
});

test('媒体：并发图片共享请求，最后释放与切换账号撤销临时地址', async () => {
  let calls = 0, releases = 0;
  const revoked = [], urls = [];
  class MediaURL extends URL {
    static createObjectURL() { const url = `blob:https://app.invalid/test-${urls.length}`; urls.push(url); return url; }
    static revokeObjectURL(value) { revoked.push(value); }
  }
  const module = {};
  vm.runInNewContext(ts.transpileModule(source, { compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022 } }).outputText, { exports: module, Headers, Response, FormData, Blob, URL: MediaURL, URLSearchParams, fetch, AbortController, DOMException, setTimeout, clearTimeout });
  const client = module.createApiClient({ baseUrl: 'https://api.invalid', mediaScope: 'user', getToken: () => 'media-test-placeholder', fetcher: async () => { calls++; return new Response('image'); } });
  client.observeMedia(() => releases++);
  const [first, second] = await Promise.all([client.mediaSource('/api/public/v1/assets/test/content', undefined, 'https://app.invalid'), client.mediaSource('/api/public/v1/assets/test/content', undefined, 'https://app.invalid')]);
  assert.equal(calls, 1); assert.equal(first.url, second.url);
  first.release(); assert.equal(revoked.length, 0);
  second.release(); assert.deepEqual(revoked, [first.url]);
  const third = await client.mediaSource('/api/public/v1/assets/test/content', undefined, 'https://app.invalid');
  client.resetMedia(); assert.equal(releases, 1); assert.ok(revoked.includes(third.url)); third.release();
});

test('媒体：账号变化与取消阻止迟到文件回填', async () => {
  let complete, token = 'original-media-placeholder';
  const client = createApiClient({ baseUrl: 'https://api.invalid', mediaScope: 'user', getToken: () => token, fetcher: async () => new Promise(resolve => { complete = resolve; }) });
  const read = client.mediaSource('/api/public/v1/assets/test/content', undefined, 'https://app.invalid');
  token = 'another-media-placeholder'; client.resetMedia(); complete(new Response('private original file'));
  await assert.rejects(read, error => error.name === 'AbortError');
  const controller = new AbortController();
  const pending = client.mediaSource('/api/public/v1/assets/test/content', controller.signal, 'https://app.invalid');
  controller.abort(); complete(new Response('late private file'));
  await assert.rejects(pending, error => error.name === 'AbortError');
});
