const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');
const vue = require('vue');
const ts = require('typescript');
const { parse, compileScript } = require('vue/compiler-sfc');
const { randomUUID } = require('node:crypto');

class ApiError extends Error {
  constructor(message, status, code) { super(message); this.status = status; this.code = code; }
  get commitUnconfirmed() { return Number(this.code) === 1504; }
}
const deferred = () => { let resolve, reject; const promise = new Promise((accept, decline) => { resolve = accept; reject = decline; }); return { promise, resolve, reject }; };
const settle = async () => { await vue.nextTick(); await new Promise(setImmediate); await vue.nextTick(); };
const renderer = vue.createRenderer({ createElement: () => ({}), createText: () => ({}), createComment: () => ({}), insert() {}, remove() {}, setText() {}, setElementText() {}, patchProp() {}, parentNode: () => null, nextSibling: () => null });

function mountVideo(api, session, route, values = new Map(), watchJob = () => { throw new Error('未预置视频任务观察'); }) {
  const filename = path.join(__dirname, '../src/views/VideoCreateView.vue');
  const descriptor = parse(fs.readFileSync(filename, 'utf8'), { filename }).descriptor;
  const script = compileScript(descriptor, { id: 'video-content-operations' }).content;
  const destinations = [], messages = [], guards = {}, timers = new Map(); let timerID = 0;
  const storage = { getItem: key => values.get(key) || null, setItem: (key, value) => values.set(key, value), removeItem: key => values.delete(key) };
  const modules = {
    vue,
    'vue-router': { useRoute: () => route, useRouter: () => ({ replace: async value => destinations.push(value), push: async value => destinations.push(value) }), onBeforeRouteLeave: callback => { guards.leave = callback; }, onBeforeRouteUpdate: callback => { guards.update = callback; } },
    '@starpage/api-client': { ApiError, createRequestKey: randomUUID, formatApiError: error => error.message },
    '../lib/api': { api },
    '../lib/jobs': { watchJob },
    '../stores/session': { useSessionStore: () => session },
    '../stores/toast': { useToastStore: () => ({ success: message => messages.push(message), info: message => messages.push(message) }) },
  };
  function evaluate(source, resolve) {
    const exports = {};
    const code = ts.transpileModule(source, { compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022 } }).outputText;
    vm.runInNewContext(code, { exports, require: resolve, Error, console, AbortController, sessionStorage: storage, MediaRecorder: class { static isTypeSupported() { return true; } }, window: { confirm: () => true, addEventListener() {}, removeEventListener() {}, scrollTo() {}, setTimeout: callback => { const id = ++timerID; timers.set(id, callback); return id; }, clearTimeout: id => timers.delete(id) } });
    return exports;
  }
  modules['../lib/content-operations'] = evaluate(fs.readFileSync(path.join(__dirname, '../src/lib/content-operations.ts'), 'utf8'), name => name === './api' ? { api } : modules[name]);
  const component = evaluate(script, name => modules[name] || (name.endsWith('.vue') ? {} : (() => { throw new Error('未知视频页依赖 ' + name); })()));
  let state;
  const app = renderer.createApp({ ...component.default, setup(props, context) { state = component.default.setup(props, context); return () => null; } });
  app.mount({});
  return { state, values, destinations, messages, guards, timers, unmount: () => app.unmount() };
}

function video(ownerId, id = 'video-a') {
  return { work: { id, ownerId, type: 'video', title: '原视频标题', status: 'draft', updatedAt: '2026-01-01T00:00:01.123456789Z' }, video: { workId: id, ownerId, step: 1, theme: '作者原主题', genre: '作者原类型', script: '作者原文案', summary: '作者原摘要', moral: '原寓意', style: '作者原画风', ratio: '16:9', voice: 'original-voice', musicId: '', musicTitle: '', subtitleStyle: 'minimal', subtitleFontSize: 42, subtitlePosition: 'bottom', coverTitle: '原视频标题', coverSubtitle: '', coverUrl: '', duration: 4, shots: [{ id: id + '-shot', index: 1, title: '原镜头', narration: '原旁白', visual: '作者原构图', prompt: '原画面提示', imageUrl: '/fixtures/video.svg', duration: 4, transition: 'fade', transitionDuration: 0.5, subtitle: '原字幕', status: 'ready' }], createdAt: '2026-01-01T00:00:00Z', updatedAt: '2026-01-01T00:00:02.123456789Z' } };
}
const catalog = url => url === '/api/v1/me/agreements' ? [{ version: 'original-terms', title: '原视频协议' }] : [];
const bodyFields = input => Object.fromEntries(Object.entries(input).filter(([key]) => !['requestKey', 'expectedUpdatedAt'].includes(key)));
const readCurrent = current => async url => url.startsWith('/api/v1/works/') ? structuredClone(current()) : catalog(url);

test('视频实际页面：Work和Project各用原准确版本，串行保存保留在途之后的文案与镜头', async t => {
  const session = vue.reactive({ user: { id: randomUUID() }, generation: 1 }), route = vue.reactive({ params: { id: 'video-a' } });
  let current = video(session.user.id);
  const firstProject = deferred(), writes = [];
  const page = mountVideo({ get: readCurrent(() => current), patch: async (url, input) => {
    writes.push({ url, input: structuredClone(input) });
    if (!url.endsWith('/video')) { current.work = { ...current.work, ...bodyFields(input), updatedAt: writes.length === 1 ? '2026-01-01T00:00:03Z' : '2026-01-01T00:00:06Z' }; return structuredClone(current.work); }
    if (writes.filter(value => value.url.endsWith('/video')).length === 1) return firstProject.promise;
    current.video = { ...current.video, ...bodyFields(input), updatedAt: '2026-01-01T00:00:07Z' }; current.work.updatedAt = '2026-01-01T00:00:08Z';
    return structuredClone(current.video);
  } }, session, route);
  t.after(page.unmount); await settle();
  const workVersion = current.work.updatedAt, projectVersion = current.video.updatedAt;
  page.state.workTitle.value = '本轮原标题'; page.state.form.script = '本轮原文案';
  const saving = page.state.saveVideo(true);
  await settle();
  assert.equal(writes.length, 2); assert.equal(writes[0].input.expectedUpdatedAt, workVersion); assert.equal(writes[1].input.expectedUpdatedAt, projectVersion);
  page.state.workTitle.value = '后续标题'; page.state.form.script = '在途之后的新文案'; page.state.shots.value[0].narration = '在途之后的新旁白';
  current.video = { ...current.video, ...bodyFields(writes[1].input), updatedAt: '2026-01-01T00:00:04Z' }; current.work.updatedAt = '2026-01-01T00:00:05Z';
  firstProject.resolve(structuredClone(current.video));
  await saving; await settle();
  assert.equal(writes.length, 4); assert.equal(writes[2].input.expectedUpdatedAt, '2026-01-01T00:00:05Z'); assert.equal(writes[3].input.expectedUpdatedAt, '2026-01-01T00:00:04Z');
  assert.equal(writes[1].input.script, '本轮原文案'); assert.equal(writes[3].input.script, '在途之后的新文案');
  assert.equal(writes[3].input.shots[0].narration, '在途之后的新旁白');
  assert.equal(page.state.form.script, '在途之后的新文案'); assert.equal(page.state.dirty.value, false); assert.equal(page.state.contentAction.pending, null);
  assert.ok(![...page.values.values()].join('').includes('在途之后的新文案'));
});

test('视频实际页面：未知保存先查原回执再读当前版本，保later草稿且不自动重新写入', async t => {
  const session = vue.reactive({ user: { id: randomUUID() }, generation: 1 }), route = vue.reactive({ params: { id: 'video-a' } });
  let current = video(session.user.id), receipt = null;
  const interrupted = deferred(), writes = [], reads = [];
  const page = mountVideo({ get: async url => { reads.push(url); return url.startsWith('/api/v1/content-commands/') ? receipt : readCurrent(() => current)(url); }, patch: async (url, input) => {
    writes.push({ url, input: structuredClone(input) });
    if (writes.length === 1) return interrupted.promise;
    current.video = { ...current.video, ...bodyFields(input), updatedAt: '2026-01-01T00:00:06Z' }; current.work.updatedAt = '2026-01-01T00:00:07Z';
    return structuredClone(current.video);
  } }, session, route);
  t.after(page.unmount); await settle();
  page.state.form.script = '原未知保存文案';
  const saving = page.state.saveVideo(true).catch(error => error);
  await settle(); page.state.form.script = '须保留的页内后续稿'; page.state.shots.value[0].subtitle = '后续字幕';
  interrupted.reject(new Error('连接中断')); await saving;
  assert.equal(page.state.contentAction.needsCheck, true); assert.equal(page.state.autosavePaused.value, true);
  current.video = { ...current.video, ...bodyFields(writes[0].input), updatedAt: '2026-01-01T00:00:04Z' }; current.work.updatedAt = '2026-01-01T00:00:05Z';
  receipt = { operation: 'patch_video', requestKey: writes[0].input.requestKey, workId: current.work.id, video: structuredClone(current.video), work: structuredClone(current.work), changed: true, updatedAt: current.video.updatedAt };
  await page.state.inspectVideoOperation();
  assert.equal(page.state.contentAction.pending, null); assert.equal(page.state.form.script, '须保留的页内后续稿'); assert.equal(page.state.shots.value[0].subtitle, '后续字幕');
  assert.equal(page.state.project.value.updatedAt, current.video.updatedAt); assert.equal(page.state.autosavePaused.value, true); assert.equal(writes.length, 1);
  assert.equal(await page.guards.leave({ path: '/works' }), false); assert.equal(writes.length, 1);
  assert.equal(page.timers.size, 0); assert.ok(reads.some(url => url.endsWith(receipt.requestKey)));
  await page.state.saveManually();
  assert.equal(writes.length, 2); assert.notEqual(writes[1].input.requestKey, writes[0].input.requestKey); assert.equal(writes[1].input.expectedUpdatedAt, '2026-01-01T00:00:04Z');
  assert.equal(writes[1].input.script, '须保留的页内后续稿'); assert.equal(page.state.dirty.value, false);
});

test('视频实际页面：创建断线后GET null同键原资料重试一个flight，刷新project用普通镜头字段重填保409标识', async t => {
  const session = vue.reactive({ user: { id: randomUUID() }, generation: 1 }), route = vue.reactive({ params: {} });
  const second = deferred(), writes = [];
  const page = mountVideo({ get: async url => url.startsWith('/api/v1/content-commands/') ? null : catalog(url), post: async (url, input) => { writes.push({ url, input: structuredClone(input) }); if (writes.length === 1) throw new Error('连接中断'); return second.promise; } }, session, route);
  t.after(page.unmount); await settle();
  page.state.startForm.title = '原创建视频'; page.state.startForm.theme = '原创建私有主题'; page.state.startForm.agreementAccepted = true;
  await page.state.startCreate();
  assert.equal(page.state.contentAction.needsCheck, true); assert.ok(![...page.values.values()].join('').includes('原创建私有主题'));
  await page.state.inspectVideoOperation();
  page.state.startForm.theme = '不能代替原请求的新主题';
  const one = page.state.retryVideoOperation(), two = page.state.retryVideoOperation();
  await settle(); assert.equal(writes.length, 2); assert.deepEqual(writes[1], writes[0]);
  second.resolve(video(session.user.id, 'created-video'));
  await Promise.all([one, two]); assert.deepEqual(page.destinations, ['/create/video/created-video']);

  const current = video(session.user.id), key = randomUUID(), values = new Map();
  values.set(`starpage.content-operation.video-create.${session.user.id}`, JSON.stringify({ operation: 'patch_video', requestKey: key, path: '/api/v1/works/video-a/video', method: 'PATCH', workId: 'video-a', expectedUpdatedAt: current.video.updatedAt, fields: ['script', 'shots'] }));
  const entered = [];
  const restored = mountVideo({ get: async url => url.startsWith('/api/v1/content-commands/') ? null : readCurrent(() => current)(url), patch: async (url, input) => { entered.push({ url, input: structuredClone(input) }); throw new ApiError('原输入已变化', 409); } }, session, vue.reactive({ params: { id: 'video-a' } }), values);
  t.after(restored.unmount); await settle();
  assert.equal(restored.state.contentAction.hasOriginalBody, false);
  await restored.state.inspectVideoOperation(); restored.state.beginVideoReentry();
  restored.state.form.script = '普通表单原文案'; restored.state.shots.value[0].narration = '普通镜头原旁白';
  await restored.state.retryVideoOperation(true);
  assert.equal(entered.length, 1); assert.equal(entered[0].input.requestKey, key); assert.equal(entered[0].input.expectedUpdatedAt, current.video.updatedAt);
  assert.deepEqual(Object.keys(entered[0].input).sort(), ['expectedUpdatedAt', 'requestKey', 'script', 'shots']);
  assert.equal(entered[0].input.shots[0].narration, '普通镜头原旁白'); assert.equal(restored.state.contentAction.pending.requestKey, key);
  assert.ok(![...values.values()].join('').includes('普通镜头原旁白'));
});

test('视频实际页面：账号、世代和路由切换清私有稿，旧上传与预估不能PATCH新目标或结束新上传', async t => {
  for (const change of ['account', 'generation', 'route']) {
    const ownerA = randomUUID(), ownerB = change === 'account' ? randomUUID() : ownerA;
    const session = vue.reactive({ user: { id: ownerA }, generation: 1 }), route = vue.reactive({ params: { id: 'video-a' } });
    let current = video(ownerA), active = false, needsLoad = true;
    const oldUpload = deferred(), newUpload = deferred(), oldEstimate = deferred(), currentLoad = deferred(), patches = [];
    const page = mountVideo({ get: async url => url.startsWith('/api/v1/works/') ? active && needsLoad ? currentLoad.promise : structuredClone(current) : catalog(url), upload: async () => active ? newUpload.promise : oldUpload.promise, post: async () => oldEstimate.promise, patch: async (url, input) => {
	  patches.push({ url, input: structuredClone(input) }); current.video = { ...current.video, ...bodyFields(input), updatedAt: '2026-01-01T00:00:09Z' }; current.work.updatedAt = '2026-01-01T00:00:10Z'; needsLoad = false; return structuredClone(current.video);
    } }, session, route);
    t.after(page.unmount); await settle();
    const estimating = page.state.runGeneration('script');
    const oldInput = { files: [{ name: 'old-cover.png' }], value: 'old-file' };
    const uploading = page.state.uploadCover({ target: oldInput });
    page.state.form.script = '旧私有文案'; page.state.form.coverUrl = '/fixtures/old-private.svg';
    active = true; current = video(ownerB, change === 'route' ? 'video-b' : 'video-a');
    if (change === 'account') session.user = { id: ownerB };
    if (change === 'generation') session.generation = 2;
    if (change === 'route') route.params.id = 'video-b';
    await settle();
    assert.equal(page.state.form.script, ''); assert.equal(page.state.form.coverUrl, ''); assert.equal(page.state.shots.value.length, 0); assert.equal(page.state.detail.value, null);
    currentLoad.resolve(structuredClone(current)); await settle();
    const newInput = { files: [{ name: 'current-cover.png' }], value: 'current-file' };
    const currentUploading = page.state.uploadCover({ target: newInput });
    oldUpload.resolve({ url: '/fixtures/old-upload.svg' }); oldEstimate.resolve({ canRun: true, cost: 1 });
    await Promise.all([uploading, estimating]); await settle();
    assert.equal(patches.length, 0); assert.equal(page.state.uploadingCover.value, true); assert.equal(newInput.value, 'current-file'); assert.equal(page.state.generationEstimate.value, null);
    newUpload.resolve({ url: '/fixtures/current-upload.svg' });
    await currentUploading; await settle();
    assert.equal(patches.length, 1); assert.ok(patches[0].url.includes(current.work.id)); assert.equal(patches[0].input.coverUrl, '/fixtures/current-upload.svg'); assert.equal(page.state.form.coverUrl, '/fixtures/current-upload.svg');
  }
});

test('视频实际页面：旧任务进度与旧导出票据不填新账号，也不清新导出读取控制器', async t => {
  const session = vue.reactive({ user: { id: randomUUID() }, generation: 1 }), route = vue.reactive({ params: { id: 'video-a' } });
  let current = video(session.user.id), callback;
  const watcher = deferred(); let canceled = 0;
  const page = mountVideo({ get: readCurrent(() => current), post: async url => url.endsWith('/estimate') ? { canRun: true } : { id: 'old-task', status: 'running' } }, session, route, new Map(), (id, receive) => { callback = receive; return { promise: watcher.promise, cancel: () => canceled++ }; });
  t.after(page.unmount); await settle();
  await page.state.runGeneration('script'); const generating = page.state.confirmGeneration(); await settle();
  current = video(randomUUID()); session.user = { id: current.work.ownerId }; session.generation = 2; await settle();
  callback({ id: 'old-task', status: 'running', progress: 75 }); watcher.resolve(); await generating; await settle();
  assert.ok(canceled > 0); assert.equal(page.state.activeJob.value, null); assert.equal(page.state.project.value.ownerId, current.work.ownerId); assert.equal(page.messages.length, 0);
  page.state.unconfirmed.value = true;
  assert.equal(await page.guards.leave({ path: '/jobs' }), true);

  const exportSession = vue.reactive({ user: { id: randomUUID() }, generation: 1 }), exportRoute = vue.reactive({ params: { id: 'video-a' } });
  let exportingCurrent = video(exportSession.user.id), old = true, mediaReads = 0;
  const oldTicket = deferred(), nextTicket = deferred();
  const exports = mountVideo({ get: readCurrent(() => exportingCurrent), post: async () => old ? oldTicket.promise : nextTicket.promise, mediaSource: async () => { mediaReads++; throw new Error('本测试不得读取迟到导出素材'); } }, exportSession, exportRoute);
  t.after(exports.unmount); await settle();
  const first = exports.state.exportVideo(); await settle();
  old = false; exportingCurrent = video(randomUUID()); exportSession.user = { id: exportingCurrent.work.ownerId }; exportSession.generation = 2; await settle();
  const second = exports.state.exportVideo(); await settle();
  const controller = exports.state.exportMediaRead;
  oldTicket.resolve({ shots: [{ imageUrl: '/fixtures/old-export.svg' }] }); await first; await settle();
  assert.equal(mediaReads, 0); assert.equal(exports.state.exporting.value, true); assert.equal(exports.state.exportMediaRead, controller); assert.equal(controller.signal.aborted, false);
  nextTicket.reject(new Error('隔离导出中止')); await second;
});
