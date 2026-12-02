const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');
const { webcrypto } = require('node:crypto');
const vue = require('vue');
const { parse, compileScript } = require('vue/compiler-sfc');
const ts = require('typescript');

class ApiError extends Error {
  constructor(message, status, code = status) { super(message); this.status = status; this.code = code; }
  get commitUnconfirmed() { return Number(this.code) === 1504; }
}
const clone = value => JSON.parse(JSON.stringify(value));
const settle = async () => { await vue.nextTick(); await new Promise(setImmediate); await vue.nextTick(); };
const deferred = () => { let resolve, reject; const promise = new Promise((done, fail) => { resolve = done; reject = fail; }); return { promise, resolve, reject }; };
function memoryStorage() { const entries = new Map(); return { getItem: key => entries.get(key) ?? null, setItem: (key, value) => entries.set(key, String(value)), removeItem: key => entries.delete(key) }; }
const work = (index = 1, extra = {}) => ({ id: 'work-' + index, ownerId: 'student-' + index, ownerName: '测试创作者 ' + index, type: 'book', title: '观察日记 ' + index, coverUrl: '', style: '水彩', ratio: '4:3', ageRange: '6-8', status: 'draft', pageCount: 2, likeCount: index, viewCount: index * 2, updatedAt: '2026-01-07T08:00:00Z', ...extra });
const feature = (index = 1, extra = {}) => ({ work: work(index), featured: { workId: 'work-' + index, organizationId: 'org-test', note: '课程推荐 ' + index, sort: index - 1, featuredAt: '2026-01-07T08:00:00Z', ...extra } });
const exhibition = (index = 1, extra = {}) => ({ id: 'exhibition-' + index, organizationId: 'org-test', title: '自然观察展 ' + index, description: '共同记录校园', coverUrl: '', workIds: ['work-1', 'work-2'], startAt: '2026-01-07T08:12:33.123456789Z', endAt: '2026-01-09T08:24:12.234567891Z', status: 'draft', sort: index - 1, createdBy: '测试管理员', createdAt: '2026-01-07T00:00:00Z', updatedAt: '2026-01-07T09:12:13.123456789Z', ...extra });
const asset = (index = 1, extra = {}) => ({ id: 'asset-' + index, ownerId: 'student-' + index, ownerName: '测试创作者 ' + index, organizationId: 'org-test', name: '教学图片 ' + index, url: '/uploads/test-image.png', kind: 'image', mimeType: 'image/png', status: 'ready', size: 1024, createdAt: '2026-01-07T00:00:00Z', ...extra });
const previewPage = (id = 'page-one', extra = {}) => ({ id, index: 0, kind: 'page', ratio: '4:3', background: '', backgroundColor: '#ffffff', narration: '校园里的小树长高了。', objects: [], ...extra });
const preview = (index = 1, extra = {}) => ({ work: work(index), document: { schemaVersion: 1, workId: 'work-' + index, revision: 3, updatedAt: '2026-01-07T00:00:00Z', meta: { title: '观察日记 ' + index, author: '测试创作者 ' + index, ratio: '4:3' }, pages: [previewPage()] }, ...extra });
const allowed = ['works.read', 'works.write'];
const sessionFixture = (permissions = allowed) => vue.reactive({ admin: { id: 'principal-test', role: 'org_admin' }, organization: { id: 'org-test' }, permissions: [...permissions], generation: 0, can(permission) { return this.permissions.includes(permission); } });
const renderer = vue.createRenderer({ createElement: () => ({}), createText: () => ({}), createComment: () => ({}), insert() {}, remove() {}, setText() {}, setElementText() {}, patchProp() {}, parentNode: () => null, nextSibling: () => null });
function evaluate(source, modules, extras = {}) {
  const exports = {};
  vm.runInNewContext(ts.transpileModule(source, { compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022 } }).outputText, {
    exports, require: name => { if (Object.hasOwn(modules, name)) return modules[name]; if (name === '@starpage/ui/document-fonts') return { loadDocumentFonts: () => Promise.resolve() }; if (name.endsWith('.vue') || name.endsWith('.css')) return {}; throw new Error('未知作品测试依赖 ' + name); },
    console, URL, Uint8Array, crypto: webcrypto, ...extras,
  });
  return exports;
}
const model = evaluate(fs.readFileSync(path.join(__dirname, '../src/views/works/model.ts'), 'utf8'), {});
const recoverySource = fs.readFileSync(path.join(__dirname, '../src/lib/org-command-recovery.ts'), 'utf8');
test('作品品牌：平台显示、无障碍与错误文案使用星页，技术book标识保留', () => {
  for (const relative of ['../src/views/WorksView.vue', '../src/views/works/WorkPreview.vue', '../src/views/works/BookPreview.vue', '../src/views/works/model.ts']) assert.equal(fs.readFileSync(path.join(__dirname, relative), 'utf8').includes('绘本'), false, relative + ' 恢复了旧界面文案');
  assert.equal(model.workType('book'), '星页');
  assert.throws(() => model.readPreview(preview(1, { document: { ...preview(1).document, schemaVersion: 2 } }), 'work-1', 'org-test'), /星页文档/);
});
function mount(api, session = sessionFixture(), storage = memoryStorage()) {
  const filename = path.join(__dirname, '../src/views/WorksView.vue');
  const { descriptor } = parse(fs.readFileSync(filename, 'utf8'), { filename });
  const commandRecovery = evaluate(recoverySource, {}, { sessionStorage: storage });
  const guards = [], notices = [], events = new Map();
  const component = evaluate(compileScript(descriptor, { id: 'works' }).content, {
    vue, 'vue-router': { onBeforeRouteLeave: guard => guards.push(guard) }, '@starpage/api-client': { ApiError, formatApiError: failure => failure.message },
    '../lib/api': { api, API_BASE_URL: '' }, '../stores/session': { useOrgSession: () => session }, '../stores/toast': { useOrgToast: () => ({ success: text => notices.push(text), error: text => notices.push(text) }) }, './works/model': model,
    '../lib/org-command-recovery': commandRecovery,
  }, { window: { addEventListener: (name, callback) => events.set(name, callback), removeEventListener: name => events.delete(name) }, sessionStorage: storage }).default;
  let state;
  const app = renderer.createApp({ ...component, setup(props, context) { state = component.setup(props, context); return () => null; } });
  app.mount({});
  return { state, session, notices, guards, events, storage, commandRecovery, unmount: () => app.unmount() };
}
function apiFixture(extra = {}) {
  const data = { works: [work(1), work(2)], featured: [feature(1)], exhibitions: [exhibition(1)], assets: [asset(1)], ...extra }, calls = [];
  const api = {
    get: async (url, query) => { calls.push({ method: 'GET', url, query }); if (url === '/api/org/v1/works') return clone(data.works); if (url === '/api/org/v1/works/featured') return clone(data.featured); if (url === '/api/org/v1/exhibitions') return clone(data.exhibitions); if (url === '/api/org/v1/assets') return clone(data.assets); throw new ApiError('测试记录不存在', 404); },
    request: async (url, init) => {
      if (init?.method === 'DELETE') return api.delete(url, init);
      calls.push({ method: init?.method || 'GET', url, input: clone(init?.body) });
      throw new Error('未配置请求');
    },
    post: async (url, input) => { calls.push({ method: 'POST', url, input: clone(input) }); throw new Error('未配置作品写入'); },
    patch: async (url, input) => { calls.push({ method: 'PATCH', url, input: clone(input) }); throw new Error('未配置展映写入'); },
    delete: async url => { calls.push({ method: 'DELETE', url }); throw new Error('未配置删除'); },
  };
  return { api, data, calls };
}
function fillExhibition(state, extra = {}) { Object.assign(state.exhibitionForm, { title: '校园观察联展', description: '记录自然与成长', coverUrl: '', workIds: ['work-1', 'work-2'], startAt: '2026-02-01T09:15:00', endAt: '2026-02-02T17:30:00', status: 'published', sort: 0, ...extra }); }
function fromExhibitionInput(input, index = 2) { return exhibition(index, { ...clone(input), coverUrl: input.coverUrl || '', updatedAt: '2026-01-08T09:12:13.123456789Z' }); }

test('作品读取：四分区互不阻塞，失败保留原查询结果，重试只读取对应分区', async t => {
  const fixture = apiFixture({ works: Array.from({ length: 25 }, (_, i) => work(i + 1)), exhibitions: Array.from({ length: 9 }, (_, i) => exhibition(i + 1)), assets: Array.from({ length: 17 }, (_, i) => asset(i + 1)) });
  const read = fixture.api.get; let assetFailure = true, worksFailure = false;
  fixture.api.get = async (url, query) => { if (url.endsWith('/assets') && assetFailure) { fixture.calls.push({ method: 'GET', url }); throw new Error('素材读取失败'); } if (url === '/api/org/v1/works' && worksFailure) throw new Error('作品读取失败'); return read(url, query); };
  const page = mount(fixture.api); t.after(page.unmount); await settle();
  assert.equal(page.state.works.value.length, 25); assert.equal(page.state.featured.value.length, 1); assert.equal(page.state.exhibitions.value.length, 9);
  assert.equal(page.state.assetsLoaded.value, false); assert.equal(page.state.assetsError.value, '素材读取失败');
  const workReads = fixture.calls.filter(call => call.url === '/api/org/v1/works').length;
  assetFailure = false; await page.state.loadAssets(); assert.equal(page.state.assets.value.length, 17); assert.equal(page.state.assetsError.value, '');
  assert.equal(fixture.calls.filter(call => call.url === '/api/org/v1/works').length, workReads);
  page.state.workPage.value = 3; page.state.query.value = '观察日记 25'; await settle(); assert.equal(page.state.workPage.value, 1); assert.equal(page.state.visibleWorks.value[0].id, 'work-25');
  worksFailure = true; await page.state.loadWorks(); assert.equal(page.state.works.value.length, 25); assert.equal(page.state.visibleWorks.value[0].id, 'work-25'); assert.equal(page.state.worksError.value, '作品读取失败');
  assert.equal(page.state.featuredError.value, ''); assert.equal(page.state.exhibitionsError.value, '');
  worksFailure = false; fixture.data.works = [work(25)]; await page.state.loadWorks(); assert.equal(page.state.works.value.length, 1); assert.equal(page.state.query.value, '观察日记 25');
});

test('作品读取：旧请求、账号、租户及权限切换的迟到响应不回填', async t => {
  const old = deferred(), fixture = apiFixture(); const read = fixture.api.get; let first = true;
  fixture.api.get = (url, query) => url === '/api/org/v1/works' && first ? (first = false, old.promise) : read(url, query);
  const page = mount(fixture.api); t.after(page.unmount); await page.state.loadWorks(); old.resolve([work(99)]); await settle();
  assert.deepEqual(page.state.works.value.map(item => item.id), ['work-1', 'work-2']);
  const delayed = deferred(); fixture.api.get = url => url === '/api/org/v1/works' ? delayed.promise : read(url);
  const refreshing = page.state.loadWorks(); page.session.organization.id = 'other-org'; page.session.permissions = []; await settle(); delayed.resolve([work(99)]); await refreshing;
  assert.equal(page.state.works.value.length, 0); assert.equal(page.state.featured.value.length, 0); assert.equal(page.state.exhibitions.value.length, 0); assert.equal(page.state.assets.value.length, 0); assert.equal(page.state.worksLoading.value, false);
  assert.equal(page.notices.length, 0);
});

test('作品权限：无读取权限不请求，教师只读且不发写入，跨租户结构拒绝', async t => {
  const none = apiFixture(); const denied = mount(none.api, sessionFixture([])); t.after(denied.unmount); await settle();
  await denied.state.load(); denied.state.openExhibition(); await denied.state.saveFeature(); await denied.state.saveExhibition(); assert.equal(none.calls.length, 0);
  const fixture = apiFixture({ works: [work(1)], featured: [feature(1)], exhibitions: [exhibition(1, { workIds: ['work-1'] })] });
  const teacher = sessionFixture(['works.read']); teacher.admin.role = 'teacher'; const page = mount(fixture.api, teacher); t.after(page.unmount); await settle();
  assert.equal(page.state.canWrite.value, false); assert.equal(page.state.teacher.value, true); assert.equal(page.state.exhibitions.value[0].workIds.length, 1);
  page.state.openFeature(work(1)); page.state.openExhibition(); page.state.unfeature(feature(1)); page.state.deleteExhibition(exhibition(1)); await page.state.confirmRemoval();
  assert.equal(fixture.calls.some(call => call.method !== 'GET'), false); assert.equal(page.state.featureOpen.value, false);
  fixture.data.featured = [feature(1, { organizationId: 'other-org' })]; await page.state.loadFeatured(); assert.match(page.state.featuredError.value, /当前机构/); assert.equal(page.state.featured.value[0].featured.organizationId, 'org-test');
  fixture.data.exhibitions = [exhibition(1, { organizationId: 'other-org' })]; await page.state.loadExhibitions(); assert.match(page.state.exhibitionsError.value, /当前机构/);
  fixture.data.assets = [asset(1, { organizationId: 'other-org' })]; await page.state.loadAssets(); assert.match(page.state.assetsError.value, /当前机构/);
});

test('作品搜索分页：推荐、展映、素材与参展多页选择保留独立筛选', async t => {
  const fixture = apiFixture({ works: Array.from({ length: 53 }, (_, i) => work(i + 1)), featured: Array.from({ length: 14 }, (_, i) => feature(i + 1)), exhibitions: Array.from({ length: 9 }, (_, i) => exhibition(i + 1)), assets: Array.from({ length: 17 }, (_, i) => asset(i + 1)) });
  const page = mount(fixture.api); t.after(page.unmount); await settle();
  page.state.featuredPage.value = 2; assert.equal(page.state.visibleFeatured.value.length, 4); page.state.featuredQuery.value = '课程推荐 14'; await settle(); assert.equal(page.state.featuredPage.value, 1); assert.equal(page.state.visibleFeatured.value[0].work.id, 'work-14');
  page.state.exhibitionPage.value = 2; page.state.exhibitionQuery.value = '观察展 9'; await settle(); assert.equal(page.state.exhibitionPage.value, 1); assert.equal(page.state.visibleExhibitions.value[0].id, 'exhibition-9');
  page.state.assetPage.value = 2; page.state.assetQuery.value = '图片 17'; await settle(); assert.equal(page.state.assetPage.value, 1); assert.equal(page.state.visibleAssets.value[0].id, 'asset-17');
  page.state.openExhibition(); page.state.toggleExhibitionWork('work-1'); page.state.pickerPage.value = 3; page.state.toggleExhibitionWork('work-25'); page.state.pickerQuery.value = '观察日记 53'; await settle();
  assert.equal(page.state.pickerPage.value, 1); assert.deepEqual(Array.from(page.state.exhibitionForm.workIds), ['work-1', 'work-25']); assert.equal(page.state.visiblePickerWorks.value[0].id, 'work-53');
  for (let i = 1; i <= 53; i++) if (!page.state.exhibitionForm.workIds.includes('work-' + i)) page.state.toggleExhibitionWork('work-' + i);
  assert.equal(page.state.exhibitionForm.workIds.length, 50); assert.match(page.state.exhibitionError.value, /50/);
  page.state.toggleExhibitionWork('work-1'); assert.equal(page.state.exhibitionForm.workIds.length, 49); page.state.toggleExhibitionWork('work-53'); assert.equal(page.state.exhibitionForm.workIds.length, 50);
});

test('推荐保存：推荐语与整数范围校验，提交快照、重复点击及忙碌关闭保护', async t => {
  const fixture = apiFixture(), pending = deferred(); let writes = 0, submitted;
  fixture.api.post = (url, input) => { writes++; submitted = clone(input); return pending.promise; };
  const page = mount(fixture.api); t.after(page.unmount); await settle(); page.state.openFeature(work(2));
  page.state.featureForm.note = '  '; await page.state.saveFeature(); assert.equal(writes, 0); assert.match(page.state.featureError.value, /1–200/);
  page.state.featureForm.note = '校内自然观察优秀作品'; page.state.featureForm.sort = 0.5; await page.state.saveFeature(); assert.equal(writes, 0); assert.match(page.state.featureError.value, /整数/);
  page.state.featureForm.sort = 0; const saving = page.state.saveFeature(); await settle(); await page.state.saveFeature(); page.state.closeFeature();
  assert.equal(writes, 1); assert.equal(page.state.featureOpen.value, true); assert.equal(page.state.mutationBusy.value, true); assert.equal(page.state.discardOpen.value, false);
  page.state.featureForm.note = '提交之后的编辑'; pending.resolve(feature(2, { ...submitted }).featured); await saving;
  assert.equal(submitted.note, '校内自然观察优秀作品'); assert.equal(submitted.sort, 0); assert.equal(page.state.featureOpen.value, false); assert.equal(page.notices.length, 1);
  assert.deepEqual(clone(model.featureInput({ note: '🌱'.repeat(200), sort: 100000 })), { note: '🌱'.repeat(200), sort: 100000 });
  for (const sort of [-1, 100001, 0.1, NaN, Infinity, '']) assert.throws(() => model.featureInput({ note: '推荐', sort }), /整数/);
  assert.throws(() => model.featureInput({ note: '🌱'.repeat(201), sort: 0 }), /1–200/);
});

test('推荐失败：当前推荐核对确认后解锁，结果未知时只查询并保留查询条件', async t => {
  const fixture = apiFixture({ featured: [] }); let writes = 0, submitted;
  fixture.api.post = async (url, input) => { writes++; submitted = clone(input); throw new ApiError('提交结果待核对', 503, 1504); };
  const page = mount(fixture.api); t.after(page.unmount); await settle(); page.state.featuredQuery.value = '当前筛选'; page.state.openFeature(work(1)); Object.assign(page.state.featureForm, { note: '当前筛选下的推荐', sort: 0 });
  await page.state.saveFeature(); assert.equal(page.state.pendingMutation.value.kind, 'feature'); assert.equal(page.state.mutationLocked.value, true); assert.equal(page.notices.length, 0);
  await page.state.saveFeature(); page.state.openExhibition(); assert.equal(writes, 1); assert.equal(page.state.exhibitionOpen.value, false);
  await page.state.checkPendingMutation(); assert.equal(writes, 1); assert.equal(page.state.featureForm.note, submitted.note);
  fixture.data.featured = [feature(1, submitted)]; await page.state.checkPendingMutation(); assert.equal(page.state.pendingMutation.value, null); assert.equal(page.state.featureOpen.value, false); assert.equal(page.state.featuredQuery.value, '当前筛选'); assert.equal(page.notices.length, 1);
  fixture.api.post = async () => { writes++; throw new ApiError('推荐语被拒绝', 400); }; page.state.openFeature(work(2)); page.state.featureForm.note = '修正前的推荐'; await page.state.saveFeature();
  assert.equal(page.state.pendingMutation.value, null); assert.equal(page.state.featureOpen.value, true); assert.equal(page.state.featureForm.note, '修正前的推荐'); assert.equal(page.state.featureError.value, '推荐语被拒绝');
});

test('推荐未知状态：明确 404 后才能人工结束，取消保留，确认只清解锁并隔离账号', async t => {
  const fixture = apiFixture({ featured: [] }), lookupGate = deferred();
  let writes = 0, deferLookup = false, lookup404 = false;
  const read = fixture.api.get;
  fixture.api.get = async (url, query) => {
    if (url === '/api/org/v1/works/featured' && deferLookup) { deferLookup = false; return lookupGate.promise; }
    if (url === '/api/org/v1/works/featured' && lookup404) throw new ApiError('当前推荐查询不存在', 404);
    return read(url, query);
  };
  fixture.api.post = async () => { writes++; deferLookup = true; throw new ApiError('推荐结果未确认', 503, 1504); };
  const page = mount(fixture.api); t.after(page.unmount); await settle();
  page.state.openFeature(work(1)); page.state.featureForm.note = '等待明确 404 的推荐'; page.state.featureForm.sort = 0;
  const saving = page.state.saveFeature(); await settle();
  assert.equal(writes, 1); assert.equal(page.state.pendingMutation.value.kind, 'feature'); assert.equal(page.state.manualExitAvailable.value, false);
  page.state.openManualExit(); assert.equal(page.state.manualExitOpen.value, false);
  lookupGate.reject(new ApiError('当前推荐查询不存在', 404)); await saving; await settle();
  assert.equal(page.state.manualExitAvailable.value, true); assert.equal(page.state.mutationLocked.value, true);
  page.state.openManualExit(); assert.equal(page.state.manualExitOpen.value, true); page.state.cancelManualExit();
  assert.equal(page.state.pendingMutation.value.kind, 'feature'); assert.equal(page.state.featureForm.note, '等待明确 404 的推荐');
  const callsBeforeConfirm = fixture.calls.length;
  page.state.openManualExit(); page.state.confirmManualExit();
  assert.equal(page.state.pendingMutation.value, null); assert.equal(page.state.mutationLocked.value, false);
  assert.equal(page.state.featureForm.note, '等待明确 404 的推荐'); assert.equal(writes, 1); assert.equal(fixture.calls.length, callsBeforeConfirm);

  fixture.api.post = async () => { writes++; lookup404 = true; throw new ApiError('第二次推荐结果未确认', 503, 1504); };
  page.state.openFeature(work(1)); page.state.featureForm.note = '账号切换中的推荐'; page.state.featureForm.sort = 0; await page.state.saveFeature();
  assert.equal(page.state.manualExitAvailable.value, true);
  page.session.admin.id = 'other-actor'; page.session.generation++; await settle();
  assert.equal(page.state.pendingMutation.value, null); assert.equal(page.state.manualExitAvailable.value, false); assert.equal(page.state.manualExitOpen.value, false); assert.equal(writes, 2);
});

test('取消推荐：确认前核对最新记录，忙碌互斥，未知删除只查询直到当前记录消失', async t => {
  const fixture = apiFixture(), removal = deferred(); let deletes = 0;
  fixture.api.delete = () => { deletes++; return removal.promise; };
  const page = mount(fixture.api); t.after(page.unmount); await settle(); page.state.unfeature(page.state.featured.value[0]);
  const deleting = page.state.confirmRemoval(); await settle(); await page.state.confirmRemoval(); page.state.closeRemoval(); assert.equal(deletes, 1); assert.equal(page.state.removalOpen.value, true);
  removal.reject(new ApiError('删除响应丢失', 503, 1504)); await deleting; assert.equal(page.state.pendingMutation.value.kind, 'unfeature'); await page.state.confirmRemoval(); assert.equal(deletes, 1);
  fixture.data.featured = []; await page.state.checkPendingMutation(); assert.equal(page.state.pendingMutation.value, null); assert.equal(page.state.removalOpen.value, false); assert.equal(page.notices.length, 1);
  fixture.data.featured = [feature(1)]; await page.state.loadFeatured(); page.state.unfeature(page.state.featured.value[0]); fixture.data.featured = [feature(1, { note: '其他管理员已更新', featuredAt: '2026-01-08T08:00:00Z' })]; await page.state.confirmRemoval();
  assert.equal(deletes, 1); assert.match(page.state.removalError.value, /已更新/);
});

test('展映输入：完整字段、原始时间精度及版本保留，日期/封面/多选范围明确拒绝', () => {
  const current = exhibition(1), form = { title: current.title, description: current.description, coverUrl: current.coverUrl, workIds: [...current.workIds], startAt: model.toLocalInput(current.startAt), endAt: model.toLocalInput(current.endAt), status: current.status, sort: current.sort };
  const input = model.exhibitionInput(form, [work(1), work(2)], current); assert.equal(input.startAt, current.startAt); assert.equal(input.endAt, current.endAt); assert.equal(input.expectedUpdatedAt, current.updatedAt); assert.deepEqual(Array.from(input.workIds), current.workIds);
  assert.throws(() => model.exhibitionInput({ ...form, startAt: '' }, [work(1), work(2)], current), /有效/);
  assert.throws(() => model.exhibitionInput({ ...form, endAt: form.startAt }, [work(1), work(2)]), /晚于/);
  for (const coverUrl of ['javascript:alert(1)', '//other.test/image.png', '/uploads/../secret', 'https://account:secret@example.test/image.png']) assert.throws(() => model.exhibitionInput({ ...form, coverUrl }, [work(1), work(2)]), /封面/);
  assert.throws(() => model.exhibitionInput({ ...form, workIds: ['work-1', 'unavailable'] }, [work(1), work(2)]), /不可访问/);
  assert.throws(() => model.exhibitionInput({ ...form, workIds: ['work-1', 'work-1'] }, [work(1), work(2)]), /不同/);
  assert.throws(() => model.exhibitionInput({ ...form, sort: 0.5 }, [work(1), work(2)]), /整数/);
  assert.equal(model.exhibitionInput({ ...form, title: '🌱'.repeat(80), description: '🌱'.repeat(500) }, [work(1), work(2)]).title.length, 160);
  assert.equal(model.mediaURL('javascript:alert(1)'), ''); assert.equal(model.mediaURL('/uploads/a.png', 'https://api.example.test'), 'https://api.example.test/uploads/a.png');
});

test('展映创建：只持久化请求元数据，未知结果只查询原命令回执，404及错误记录不确认、不重发', async t => {
  const fixture = apiFixture({ exhibitions: [] }); let posts = 0, submitted, command = null;
  const read = fixture.api.get;
  fixture.api.get = async url => { if (url.includes('/exhibition-commands/')) { fixture.calls.push({ method: 'GET', url }); if (!command) throw new ApiError('尚未查询到原命令回执', 404, 1404); return clone(command); } return read(url); };
  const sending = deferred(); fixture.api.post = (url, input) => { posts++; submitted = clone(input); return sending.promise; };
  const page = mount(fixture.api); t.after(page.unmount); await settle(); page.state.openExhibition(); fillExhibition(page.state); const saving = page.state.saveExhibition(); await settle();
  page.state.closeExhibition(); await page.state.saveExhibition(); assert.equal(page.state.exhibitionOpen.value, true); assert.equal(posts, 1); assert.equal(page.state.mutationBusy.value, true); assert.match(submitted.requestKey, /^[\da-f-]{36}$/); assert.equal(Object.hasOwn(submitted, 'expectedUpdatedAt'), false);
  sending.reject(new ApiError('创建提交结果待核对', 503, 1504)); await saving; assert.equal(page.state.pendingMutation.value.kind, 'exhibition.create'); assert.equal(page.notices.length, 0);
  const metadataKey = page.commandRecovery.orgCommandMetadataStorageKey('exhibition', 'org-test', 'principal-test');
  const metadata = page.storage.getItem(metadataKey); assert.match(metadata, new RegExp(submitted.requestKey)); assert.doesNotMatch(metadata, /校园观察联展|记录自然与成长/);
  await page.state.checkPendingMutation(); await page.state.saveExhibition(); assert.equal(posts, 1); assert.equal(page.state.pendingMutation.value.requestKey, submitted.requestKey); assert.match(page.state.checkMessage.value, /404|待确认/);
  const created = fromExhibitionInput(submitted, 99);
  command = { kind: 'member.create', requestKey: submitted.requestKey, organizationId: 'org-test', exhibitionId: created.id, exhibition: created, deleted: false, createdAt: '2026-01-08T09:12:13Z', updatedAt: created.updatedAt }; await page.state.checkPendingMutation(); assert.equal(page.state.pendingMutation.value.kind, 'exhibition.create');
  command.kind = 'exhibition.create'; command.organizationId = 'other-org'; await page.state.checkPendingMutation(); assert.match(page.state.checkError.value, /机构|身份/);
  command.organizationId = 'org-test'; command.exhibition = fromExhibitionInput(submitted, 2); command.exhibitionId = command.exhibition.id; command.updatedAt = command.exhibition.updatedAt;
  fixture.data.exhibitions = [command.exhibition]; await page.state.checkPendingMutation();
  assert.equal(posts, 1); assert.equal(page.state.pendingMutation.value, null); assert.equal(page.state.exhibitionOpen.value, false); assert.equal(page.notices.length, 1);
  assert.equal(page.storage.getItem(metadataKey), null);
  assert.equal(fixture.calls.some(call => call.url.includes('/operations/')), false);
});

test('展映未知回执：明确 404 后才能人工结束，取消保留，确认只清本地元数据', async t => {
  const fixture = apiFixture({ exhibitions: [] }), commandGate = deferred();
  let posts = 0, deferLookup = false, submitted;
  const read = fixture.api.get;
  fixture.api.get = async (url, query) => {
    if (url.includes('/exhibition-commands/') && deferLookup) { deferLookup = false; return commandGate.promise; }
    return read(url, query);
  };
  fixture.api.post = (url, input) => { posts++; submitted = clone(input); deferLookup = true; return Promise.reject(new ApiError('展映创建结果未确认', 503, 1504)); };
  const page = mount(fixture.api); t.after(page.unmount); await settle(); page.state.openExhibition(); fillExhibition(page.state);
  const saving = page.state.saveExhibition(); await settle();
  assert.equal(posts, 1); assert.equal(page.state.pendingMutation.value.kind, 'exhibition.create'); assert.equal(page.state.manualExitAvailable.value, false);
  commandGate.reject(new ApiError('原命令回执不存在', 404)); await saving; await settle();
  const metadataKey = page.commandRecovery.orgCommandMetadataStorageKey('exhibition', 'org-test', 'principal-test');
  assert.equal(page.state.manualExitAvailable.value, true); assert.ok(page.storage.getItem(metadataKey)); assert.equal(page.state.exhibitionForm.title, '校园观察联展');
  page.state.openManualExit(); page.state.cancelManualExit();
  assert.equal(page.state.pendingMutation.value.requestKey, submitted.requestKey); assert.ok(page.storage.getItem(metadataKey));
  page.state.openManualExit(); page.state.confirmManualExit();
  assert.equal(page.state.pendingMutation.value, null); assert.equal(page.state.mutationLocked.value, false); assert.equal(page.storage.getItem(metadataKey), null);
  assert.equal(page.state.exhibitionForm.title, '校园观察联展'); assert.equal(posts, 1); assert.equal(fixture.calls.some(call => call.url.includes('/operations/')), false);
});

test('展映恢复：刷新后只从会话元数据恢复原请求，不保存正文和参展作品', async t => {
  const fixture = apiFixture({ exhibitions: [] }), storage = memoryStorage(); let posts = 0, submitted, command = null;
  const read = fixture.api.get;
  fixture.api.get = async url => { if (url.includes('/exhibition-commands/')) { fixture.calls.push({ method: 'GET', url }); if (!command) throw new ApiError('尚未找到原命令', 404); return clone(command); } return read(url); };
  fixture.api.post = async (url, input) => { posts++; submitted = clone(input); throw new ApiError('创建提交结果待核对', 503, 1504); };
  const first = mount(fixture.api, sessionFixture(), storage); await settle(); first.state.openExhibition(); fillExhibition(first.state); await first.state.saveExhibition();
  const metadataKey = first.commandRecovery.orgCommandMetadataStorageKey('exhibition', 'org-test', 'principal-test');
  const persisted = first.storage.getItem(metadataKey); assert.match(persisted, new RegExp(submitted.requestKey)); assert.doesNotMatch(persisted, /校园观察联展|work-1|work-2/);
  first.unmount();
  const restored = mount(fixture.api, sessionFixture(), storage); t.after(restored.unmount); await settle();
  assert.equal(restored.state.pendingMutation.value.kind, 'exhibition.create'); assert.equal(restored.state.pendingMutation.value.requestKey, submitted.requestKey); assert.equal(restored.state.pendingMutation.value.input, undefined); assert.equal(posts, 1);
  const created = fromExhibitionInput(submitted, 88); command = { kind: 'exhibition.create', requestKey: submitted.requestKey, organizationId: 'org-test', exhibitionId: created.id, exhibition: created, deleted: false, createdAt: '2026-01-08T09:12:13Z', updatedAt: created.updatedAt };
  await restored.state.checkPendingMutation(); assert.equal(restored.state.pendingMutation.value, null); assert.equal(restored.storage.getItem(metadataKey), null); assert.equal(posts, 1);
});

test('展映更新：版本冲突保留本地输入，显式核对并载入后才使用新版本保存', async t => {
  const fixture = apiFixture(); let patches = 0, submitted;
  const newer = exhibition(1, { title: '另一位管理员的最新标题', description: '最新简介', updatedAt: '2026-01-08T09:12:13.234567891Z', workIds: ['work-2'] });
  fixture.api.patch = async (url, input) => { patches++; submitted = clone(input); if (patches === 1) { fixture.data.exhibitions = [newer]; throw new ApiError('展映已被修改，请重新核对', 409); } const result = fromExhibitionInput(input, 1); fixture.data.exhibitions = [result]; return clone(result); };
  const page = mount(fixture.api); t.after(page.unmount); await settle(); const original = page.state.exhibitions.value[0]; page.state.openExhibition(original); page.state.exhibitionForm.title = '尚未保存的本地标题'; await page.state.saveExhibition();
  assert.equal(submitted.expectedUpdatedAt, original.updatedAt); assert.equal(submitted.startAt, original.startAt); assert.equal(submitted.endAt, original.endAt); assert.equal(page.state.exhibitionForm.title, '尚未保存的本地标题'); assert.equal(page.state.editingExhibition.value.updatedAt, original.updatedAt); assert.equal(page.state.exhibitionConflict.value, true); assert.equal(page.state.latestExhibition.value.title, newer.title);
  await page.state.saveExhibition(); assert.equal(patches, 1); page.state.reloadLatestExhibition(); assert.equal(page.state.discardOpen.value, true); page.state.cancelDiscard(); assert.equal(page.state.exhibitionForm.title, '尚未保存的本地标题');
  page.state.reloadLatestExhibition(); page.state.confirmDiscard(); assert.equal(page.state.exhibitionForm.title, newer.title); assert.equal(page.state.editingExhibition.value.updatedAt, newer.updatedAt); assert.equal(page.state.exhibitionConflict.value, false);
  page.state.exhibitionForm.description = '核对后新的展映简介'; await page.state.saveExhibition(); assert.equal(patches, 2); assert.equal(submitted.expectedUpdatedAt, newer.updatedAt); assert.deepEqual(submitted.workIds, ['work-2']); assert.equal(page.state.exhibitionOpen.value, false);
});

test('展映更新与删除：丢失响应读取当前记录确认，未确认时禁止重发，删除不改作品', async t => {
  const fixture = apiFixture(); let patches = 0, deletes = 0, submitted, command = null, deleteCommand = null, deleteBody;
  fixture.api.patch = async (url, input) => { patches++; submitted = clone(input); throw new Error('网络中断'); };
  const read = fixture.api.get;
  fixture.api.get = async url => { if (url.includes('/exhibition-commands/')) { fixture.calls.push({ method: 'GET', url }); const value = deleteBody?.requestKey && url.includes(deleteBody.requestKey) ? deleteCommand : command; if (!value) throw new ApiError('尚未查询到原命令回执', 404, 1404); return clone(value); } return read(url); };
  fixture.api.delete = async (url, init) => { deletes++; deleteBody = clone(init.body); throw new ApiError('删除响应丢失', 503, 1504); };
  const page = mount(fixture.api); t.after(page.unmount); await settle(); page.state.openExhibition(page.state.exhibitions.value[0]); page.state.exhibitionForm.title = '修改后的联展'; await page.state.saveExhibition();
  assert.equal(page.state.pendingMutation.value.kind, 'exhibition.update'); await page.state.saveExhibition(); assert.equal(patches, 1);
  const updated = fromExhibitionInput(submitted, 1);
  command = { kind: 'exhibition.update', requestKey: submitted.requestKey, organizationId: 'org-test', exhibitionId: updated.id, exhibition: updated, deleted: false, createdAt: '2026-01-08T09:12:13Z', updatedAt: updated.updatedAt }; await page.state.checkPendingMutation(); assert.equal(page.state.pendingMutation.value, null); assert.equal(page.state.exhibitionOpen.value, false);
  fixture.data.exhibitions = [updated]; await page.state.loadExhibitions(); const before = clone(page.state.works.value); const removing = page.state.exhibitions.value[0]; page.state.deleteExhibition(removing); await page.state.confirmRemoval();
  assert.equal(deletes, 1); assert.equal(page.state.pendingMutation.value.kind, 'exhibition.delete'); assert.equal(deleteBody.expectedUpdatedAt, removing.updatedAt); assert.match(deleteBody.requestKey, /^[\da-f-]{36}$/);
  deleteCommand = { kind: 'exhibition.delete', requestKey: deleteBody.requestKey, organizationId: 'org-test', exhibitionId: removing.id, deleted: true, createdAt: '2026-01-08T09:12:13Z', updatedAt: '2026-01-08T09:12:13Z' };
  await page.state.checkPendingMutation(); assert.equal(page.state.pendingMutation.value, null); assert.equal(page.state.exhibitions.value.length, 0); assert.deepEqual(clone(page.state.works.value), before);
  fixture.data.exhibitions = [exhibition(2)]; await page.state.loadExhibitions(); page.state.deleteExhibition(page.state.exhibitions.value[0]); fixture.data.exhibitions = [exhibition(2, { updatedAt: '2026-01-10T00:00:00Z' })]; await page.state.confirmRemoval(); assert.equal(deletes, 1); assert.match(page.state.removalError.value, /已更新/);
});

test('作品写入：账号与权限在提交期间变化，迟到成功和未知结果均不回填', async t => {
  const fixture = apiFixture(), write = deferred(); fixture.api.post = () => write.promise;
  const page = mount(fixture.api); t.after(page.unmount); await settle(); page.state.openFeature(work(2)); page.state.featureForm.note = '待保存的推荐'; const saving = page.state.saveFeature();
  page.session.generation++; page.session.permissions = []; await settle(); write.resolve(feature(2, { note: '待保存的推荐', sort: 1 }).featured); await saving;
  assert.equal(page.state.works.value.length, 0); assert.equal(page.state.featured.value.length, 0); assert.equal(page.state.featureOpen.value, false); assert.equal(page.state.pendingMutation.value, null); assert.equal(page.state.mutationBusy.value, false); assert.equal(page.notices.length, 0);
});

test('未保存保护：关闭、离页确认与浏览器卸载保护，未知操作不能放弃核对', async t => {
  const fixture = apiFixture(); const page = mount(fixture.api); t.after(page.unmount); await settle();
  page.state.openFeature(work(2)); page.state.featureForm.note = '尚未保存的推荐'; page.state.closeFeature(); assert.equal(page.state.discardOpen.value, true); assert.equal(page.state.featureOpen.value, true);
  page.state.cancelDiscard(); assert.equal(page.state.featureOpen.value, true); assert.equal(page.state.featureForm.note, '尚未保存的推荐');
  let prevented = false; const event = { preventDefault: () => { prevented = true; }, returnValue: undefined }; page.events.get('beforeunload')(event); assert.equal(prevented, true); assert.equal(event.returnValue, '');
  const leaving = page.guards[0](); assert.equal(page.state.discardTarget.value, 'route'); page.state.cancelDiscard(); assert.equal(await leaving, false); assert.equal(page.state.featureOpen.value, true);
  page.state.closeFeature(); page.state.confirmDiscard(); assert.equal(page.state.featureOpen.value, false); assert.equal(page.guards[0](), true);
  page.state.openExhibition(); fillExhibition(page.state); const leaveAgain = page.guards[0](); page.state.confirmDiscard(); assert.equal(await leaveAgain, true); assert.equal(fixture.calls.some(call => call.method !== 'GET'), false);
  page.state.pendingMutation.value = { kind: 'exhibition.create', account: page.state.identity(), name: '待核对展映', requestKey: model.createRequestKey(), input: {}, cover: '', unknown: true, error: '提交结果不明' };
  assert.equal(page.guards[0](), false); assert.equal(page.state.blockedLeave.value, true); page.state.openExhibition(); assert.equal(page.state.exhibitionOpen.value, false);
});

test('作品真预览：按作品ID读取结构，整场逐部可看，关闭与切换隔离迟到响应', async t => {
  const fixture = apiFixture(), slow = deferred(); const read = fixture.api.get; let previewFailure = false;
  fixture.api.get = async url => { if (url === '/api/org/v1/works/work-1/preview') return slow.promise; if (url === '/api/org/v1/works/work-2/preview') { if (previewFailure) throw new Error('预览读取失败'); return preview(2); } return read(url); };
  const page = mount(fixture.api); t.after(page.unmount); await settle(); page.state.previewExhibition(page.state.exhibitions.value[0]); assert.equal(page.state.previewLoading.value, true); page.state.switchPreview(1); await settle();
  assert.equal(page.state.previewDetail.value.work.id, 'work-2'); slow.resolve(preview(1)); await settle(); assert.equal(page.state.previewDetail.value.work.id, 'work-2'); assert.equal(page.state.previewIndex.value, 1);
  page.state.closePreview(); assert.equal(page.state.previewOpen.value, false); assert.equal(page.state.previewDetail.value, null);
  previewFailure = true; page.state.preview(work(2)); await settle(); assert.equal(page.state.previewDetail.value, null); assert.equal(page.state.previewError.value, '预览读取失败'); previewFailure = false; await page.state.loadPreview(); assert.equal(page.state.previewDetail.value.work.id, 'work-2');
  const closing = deferred(); fixture.api.get = async url => url.endsWith('/preview') ? closing.promise : read(url); page.state.preview(work(1)); page.state.closePreview(); closing.resolve(preview(1)); await settle(); assert.equal(page.state.previewDetail.value, null); assert.equal(page.state.previewLoading.value, false);
  assert.throws(() => model.readPreview(preview(2), 'work-1', 'org-test'), /其他作品/);
  assert.throws(() => model.readPreview(preview(1, { document: { ...preview(1).document, workId: 'work-2' } }), 'work-1', 'org-test'), /版本或结构/);
  assert.throws(() => model.readPreview(preview(1, { document: { ...preview(1).document, schemaVersion: 99 } }), 'work-1', 'org-test'), /版本或结构/);
});

test('作品预览：真实Go旧草稿null数组兼容，异常页面、图层和跨套组仍拒绝', () => {
  const raw = preview(1, { book: { workId: 'work-1', story: '保存的故事正文', synopsis: '', moral: '', characters: null, shots: null } });
  raw.document.pages[0].objects = null;
  const detail = model.readPreview(raw, 'work-1', 'org-test'); assert.equal(detail.document.pages[0].objects.length, 0); assert.equal(detail.book.characters.length, 0); assert.equal(detail.book.shots.length, 0); assert.equal(raw.book.characters, null, '不能改写响应中的原草稿');
  const emptyVideo = model.readPreview({ work: work(2, { type: 'video' }), video: { workId: 'work-2', shots: null } }, 'work-2', 'org-test'); assert.equal(emptyVideo.video.shots.length, 0);
  const emptyCards = model.readPreview({ work: work(3, { type: 'card' }), cardSet: { set: { id: 'set-1', workId: 'work-3' }, theme: { name: '自然' }, cards: null } }, 'work-3', 'org-test'); assert.equal(emptyCards.cardSet.cards.length, 0);
  const invalidPage = preview(1); invalidPage.document.pages[0].ratio = 'unknown'; assert.throws(() => model.readPreview(invalidPage, 'work-1', 'org-test'), /页面结构/);
  const invalidLayer = preview(1); invalidLayer.document.pages[0].objects = [{ id: 'layer', type: 'text', x: 0, y: 0, width: 100, height: 20, rotation: 0, zIndex: 0, visible: 'true', props: {} }]; assert.throws(() => model.readPreview(invalidLayer, 'work-1', 'org-test'), /图层结构/);
  assert.throws(() => model.readPreview({ work: work(3, { type: 'card' }), cardSet: { set: { id: 'set-1', workId: 'work-3' }, theme: {}, cards: [{ id: 'card-1', setId: 'other-set', index: 0 }] } }, 'work-3', 'org-test'), /套组/);
});

test('星页预览：作者字体与尺寸缩放保留，隐藏图层不展示，文本/图片/矩形/图标按层级排序', async t => {
  const filename = path.join(__dirname, '../src/views/works/BookPreview.vue'), { descriptor } = parse(fs.readFileSync(filename, 'utf8'), { filename });
  const component = evaluate(compileScript(descriptor, { id: 'book-preview' }).content, { vue, '../../lib/api': { API_BASE_URL: '' }, './model': model }, { ResizeObserver: class { observe() {} disconnect() {} } }).default;
  const object = (id, type, zIndex, extra = {}) => ({ id, type, x: 120, y: 90, width: 600, height: 180, rotation: 12, zIndex, visible: true, name: id, props: {}, ...extra });
  const pages = [previewPage('page-one', { objects: [object('hidden', 'text', 0, { visible: false }), object('caption', 'text', 4, { props: { text: '校园观察', fontFamily: 'Times New Roman', fontSize: 48 } }), object('photo', 'image', 3), object('rectangle', 'rect', 1), object('star', 'icon', 2)] })];
  let state; const app = renderer.createApp({ ...component, setup(props, context) { state = component.setup(props, context); return () => null; } }, { pages }); app.mount({}); t.after(() => app.unmount()); await settle();
  assert.deepEqual(Array.from(state.objects.value, item => item.id), ['rectangle', 'star', 'photo', 'caption']);
  const textStyle = state.textStyle(pages[0].objects[1]); assert.equal(textStyle.fontFamily, 'Times New Roman'); assert.equal(textStyle.fontSize, '32px');
  const position = state.objectStyle(pages[0].objects[1]); assert.equal(position.left, '80px'); assert.equal(position.top, '60px'); assert.equal(position.transform, 'rotate(12deg)');
});
