const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');
const vue = require('vue');
const { parse, compileScript } = require('vue/compiler-sfc');
const ts = require('typescript');

class ApiError extends Error {
  constructor(message, status, code) { super(message); this.status = status; this.code = code; }
  get commitUnconfirmed() { return this.code === 1504; }
}
const settle = async () => { await vue.nextTick(); await new Promise(setImmediate); await vue.nextTick(); };
const deferred = () => { let resolve, reject; const promise = new Promise((a, b) => { resolve = a; reject = b; }); return { promise, resolve, reject }; };
const renderer = vue.createRenderer({ createElement: () => ({}), createText: () => ({}), createComment: () => ({}), insert() {}, remove() {}, setText() {}, setElementText() {}, patchProp() {}, parentNode: () => null, nextSibling: () => null });
const filename = path.join(__dirname, '../src/views/cms/ActivityRoster.vue');
const { descriptor } = parse(fs.readFileSync(filename, 'utf8'), { filename });
const source = ts.transpileModule(compileScript(descriptor, { id: filename }).content, { compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022 } }).outputText;
const activity = (id = 'activity-test') => ({ id, title: '测试活动', judgingCriteria: '测试评审规则' });
const signup = (id = 'signup-test', extra = {}) => ({ id, activityId: 'activity-test', name: '测试报名记录', school: '测试学校', phone: '', contact: '', note: '原报名说明', status: 'pending', updatedAt: '2026-01-01T00:00:00.000000001Z', ...extra });
const submission = (id = 'submission-test', extra = {}) => ({ id, activityId: 'activity-test', title: '测试作品', userId: 'author-test', userName: '测试作者', workId: 'work-' + id, publicationId: 'snapshot-' + id, status: 'approved', note: '原投稿说明', reviewNote: '原审核说明', scores: [], judgeCount: 0, averageScore: 0, updatedAt: '2026-01-01T00:00:00.000000001Z', ...extra });
const publication = row => ({ id: row.publicationId, workId: row.workId, authorId: row.userId, title: row.title, revision: 2, status: 'published', pages: [{ id: 'page-test', ratio: '4:3', objects: [] }] });
function mount(api = {}, options = {}) {
  const exports = {}, storage = options.storage || new Map(), events = [];
  const session = options.session || vue.reactive({ admin: { id: 'admin-test' }, permissions: ['*'], can(permission) { return this.permissions.includes('*') || this.permissions.includes(permission); } });
  vm.runInNewContext(source, {
    exports, console,
    window: { sessionStorage: { getItem: key => storage.get(key), setItem: (key, value) => storage.set(key, value), removeItem: key => storage.delete(key) } },
    require(name) {
      if (name === 'vue') return vue;
      if (name === '@starpage/api-client') return { ApiError, formatApiError: error => error.message };
      if (name === '../../lib/api') return { api };
      if (name === '../../lib/download') return { downloadFile: options.downloadFile || (async () => {}) };
      if (name === '../../stores/session') return { useAdminSession: () => session };
      if (name === './schema') return { label: value => String(value || '—') };
      if (name.endsWith('.vue')) return {};
      throw new Error('未知测试依赖 ' + name);
    },
  });
  let state;
  const app = renderer.createApp({ ...exports.default, setup(props, context) { state = exports.default.setup(props, context); return () => null; } }, { open: true, activity: activity(), kind: 'signups', onBusy: value => events.push(['busy', value]), onClose: () => events.push(['close']), onChanged: () => events.push(['changed']), ...options.props });
  app.mount({});
  return { state, session, storage, events, setProps: value => Object.assign(app._instance.props, value), unmount: () => app.unmount() };
}
function fillReview(page) { page.state.decision.value = 'approved'; page.state.note.value = '已核对本次记录'; page.state.confirmed.value = true; }

test('名单首次打开立即读取，关闭期间不请求，过滤非本活动记录', async t => {
  const requests = [];
  const page = mount({ get: async (url, query) => { requests.push([url, query]); return [signup(), signup('other', { activityId: 'other-activity' })]; } }); t.after(page.unmount);
  await settle(); assert.equal(requests.length, 1); assert.equal(page.state.rows.value.length, 1);
  assert.equal(requests[0][0], '/api/admin/v1/activity-signups'); assert.equal(requests[0][1].activityId, 'activity-test');
  page.setProps({ open: false }); await page.state.load(); assert.equal(requests.length, 1); assert.equal(page.state.rows.value.length, 0);
  page.setProps({ open: true }); await settle(); assert.equal(requests.length, 2);
});

test('活动切换拒绝旧响应与旧错误，关闭使加载状态失效', async t => {
  const old = deferred(), closed = deferred(); let calls = 0;
  const page = mount({ get: async (url, query) => { calls++; if (calls === 1) return old.promise; if (query.activityId === 'closed-activity') return closed.promise; return [signup('new', { activityId: query.activityId })]; } }); t.after(page.unmount);
  page.setProps({ activity: activity('new-activity') }); await settle(); old.reject(new Error('旧活动读取失败')); await settle();
  assert.equal(page.state.rows.value[0].id, 'new'); assert.equal(page.state.error.value, '');
  page.setProps({ activity: activity('closed-activity') }); assert.equal(page.state.loading.value, true);
  page.setProps({ open: false }); assert.equal(page.state.loading.value, false); closed.resolve([signup('late')]); await settle(); assert.equal(page.state.rows.value.length, 0);
});

test('筛选变化不接受旧列表，搜索重置页码且只能选择当前可见记录', async t => {
  const old = deferred(); let calls = 0;
  const records = Array.from({ length: 45 }, (_, index) => signup('record-' + index, { status: 'approved' }));
  const page = mount({ get: async () => ++calls === 1 ? old.promise : records }); t.after(page.unmount);
  page.state.status.value = 'approved'; await settle(); old.resolve([signup('late')]); await settle();
  assert.equal(page.state.rows.value.length, 45); page.state.page.value = 3;
  page.state.query.value = 'record-0'; await settle(); assert.equal(page.state.page.value, 1); assert.equal(page.state.visible.value.length, 1);
  await page.state.openAction(records[20], 'review'); assert.equal(page.state.target.value, null);
  await page.state.openAction(records[0], 'review'); assert.equal(page.state.target.value.id, 'record-0');
});

test('读取权限按报名与赛事隔离，缺少权限不请求和导出', async t => {
  let reads = 0, exports = 0;
  const session = vue.reactive({ admin: { id: 'admin-test' }, permissions: ['cms.read'], can(permission) { return this.permissions.includes(permission); } });
  const page = mount({ get: async () => { reads++; return []; } }, { session, props: { kind: 'submissions' }, downloadFile: async () => { exports++; } }); t.after(page.unmount);
  await settle(); assert.equal(reads, 0); await page.state.exportRoster(); assert.equal(exports, 0);
  page.setProps({ kind: 'signups' }); await settle(); assert.equal(reads, 1); await page.state.exportRoster(); assert.equal(exports, 1);
  session.permissions = []; await settle(); await page.state.load(); await page.state.exportRoster(); assert.equal(reads, 1); assert.equal(exports, 1);
});

test('切换记录时只保留对应发布快照，旧请求不能覆盖新的预览', async t => {
  const first = submission('first'), second = submission('second'), old = deferred();
  const page = mount({ get: async url => url.endsWith('/activity-submissions') ? [first, second] : url.endsWith(first.publicationId) ? old.promise : publication(second) }, { props: { kind: 'submissions' } }); t.after(page.unmount); await settle();
  const pending = page.state.openAction(first, 'review'); await page.state.openAction(second, 'review'); old.resolve(publication(first)); await pending;
  assert.equal(page.state.target.value.id, second.id); assert.equal(page.state.preview.value.id, second.publicationId); assert.equal(page.state.previewLoading.value, false);
  page.state.closeAction(); assert.equal(page.state.preview.value, null);
});

test('快照必须匹配投稿作品与作者，读取和素材失败需重试并重新确认', async t => {
  const row = submission(); let reads = 0, writes = 0;
  const page = mount({ get: async url => url.endsWith('/activity-submissions') ? [row] : ++reads === 1 ? { ...publication(row), workId: 'other-work' } : publication(row), post: async () => { writes++; } }, { props: { kind: 'submissions' } }); t.after(page.unmount); await settle();
  await page.state.openAction(row, 'review'); assert.match(page.state.previewError.value, /不一致/); fillReview(page); await page.state.submit(); assert.equal(writes, 0);
  await page.state.loadPreview(); assert.equal(page.state.previewReady.value, true); assert.equal(page.state.confirmed.value, false);
  fillReview(page); page.state.mediaError({ target: { tagName: 'IMG' } }); assert.equal(page.state.confirmed.value, false); assert.equal(page.state.previewReady.value, false);
  page.state.confirmed.value = true; await page.state.submit(); assert.equal(writes, 0);
  const key = page.state.previewKey.value; await page.state.loadPreview(); assert.ok(page.state.previewKey.value > key); assert.equal(page.state.mediaFailed.value, false); assert.equal(page.state.confirmed.value, false);
  page.state.mediaError({ target: { tagName: 'IMG' }, currentTarget: { dataset: { previewKey: String(key) } } }); assert.equal(page.state.mediaFailed.value, false);
  fillReview(page); await page.state.submit(); assert.equal(writes, 1);
});

test('赛事写权限不能替代快照预览权限，非通过投稿不可评分', async t => {
  const row = submission(); let writes = 0, previews = 0;
  const session = vue.reactive({ admin: { id: 'admin-test' }, permissions: ['activities.read', 'activities.review'], can(permission) { return this.permissions.includes(permission); } });
  const page = mount({ get: async url => { if (!url.endsWith('/activity-submissions')) previews++; return [row]; }, post: async () => { writes++; } }, { session, props: { kind: 'submissions' } }); t.after(page.unmount); await settle();
  await page.state.openAction(row, 'review'); fillReview(page); await page.state.submit(); assert.equal(previews, 0); assert.equal(writes, 0); assert.match(page.state.actionError.value, /预览权限/);
  page.state.closeAction(); page.state.rows.value[0].status = 'pending'; await page.state.openAction(row, 'score'); assert.equal(page.state.target.value, null);
});

test('评分保留本人零分，拒绝小数并带精确版本提交，重复点击只写一次', async t => {
  const row = submission('zero', { judgeCount: 1, averageScore: 0, scores: [{ judgeId: 'admin-test', judgeName: '测试评委', score: 0, comment: '零分说明' }] });
  const pending = deferred(), requests = [];
  const page = mount({ get: async url => url.endsWith('/activity-submissions') ? [row] : publication(row), post: (url, body) => { requests.push([url, body]); return pending.promise; } }, { props: { kind: 'submissions' } }); t.after(page.unmount); await settle();
  await page.state.openAction(row, 'score'); assert.equal(page.state.score.value, 0); assert.match(page.state.scoreSummary(row), /平均 0 分/);
  page.state.score.value = 0.5; page.state.confirmed.value = true; await page.state.submit(); assert.equal(requests.length, 0);
  page.state.score.value = 0; page.state.confirmed.value = true; const saving = page.state.submit(); await page.state.submit();
  assert.equal(requests.length, 1); assert.equal(requests[0][1].score, 0); assert.equal(requests[0][1].expectedUpdatedAt, row.updatedAt);
  assert.equal(page.events.at(-1)[1], true); page.state.closeAction(); page.state.close(); assert.equal(page.state.modal.value, true);
  pending.resolve(row); await saving; assert.equal(page.state.busy.value, false); assert.equal(page.state.modal.value, false); assert.equal(page.storage.size, 0); assert.ok(page.events.some(event => event[0] === 'changed'));
});

test('审核确认随输入变化失效，缺少版本和非法状态不能提交', async t => {
  let writes = 0; const row = signup();
  const page = mount({ get: async () => [row], post: async () => { writes++; } }); t.after(page.unmount); await settle(); await page.state.openAction(row, 'review');
  fillReview(page); page.state.note.value = '修改审核说明'; assert.equal(page.state.confirmed.value, false); await page.state.submit(); assert.equal(writes, 0);
  page.state.decision.value = 'pending'; page.state.confirmed.value = true; await page.state.submit(); assert.equal(writes, 0);
  page.state.target.value.updatedAt = undefined; fillReview(page); await page.state.submit(); assert.equal(writes, 0); assert.match(page.state.actionError.value, /更新时间/);
});

test('未知写入锁定原活动和名单类型，查询失败不放行且不会自动重放', async t => {
  let writes = 0, failCheck = false; const requests = [], row = signup();
  const page = mount({ get: async (url, query) => { requests.push([url, query]); if (failCheck) throw new Error('核对读取失败'); return [row]; }, post: async () => { writes++; throw new ApiError('持久化结果未确认', 503, 1504); } }); t.after(page.unmount); await settle(); await page.state.openAction(row, 'review'); fillReview(page); await page.state.submit();
  assert.equal(page.state.needsCheck.value, true); assert.equal(page.state.busy.value, true);
  page.setProps({ activity: activity('different-activity'), kind: 'submissions', open: false }); await settle(); assert.equal(page.state.context.value.activityId, 'activity-test'); assert.equal(page.state.actionKind.value, 'signups');
  failCheck = true; await page.state.inspect(); page.state.inspectionConfirmed.value = true; page.state.accept(); assert.equal(page.state.needsCheck.value, true); assert.equal(page.state.checked.value, false);
  failCheck = false; await page.state.inspect(); assert.equal(requests.at(-1)[0], '/api/admin/v1/activity-signups'); assert.equal(requests.at(-1)[1].activityId, 'activity-test');
  page.state.accept(); assert.equal(page.state.needsCheck.value, true); page.state.inspectionConfirmed.value = true; page.state.accept();
  assert.equal(page.state.busy.value, false); assert.equal(page.storage.size, 0); assert.equal(writes, 1);
});

test('请求发送前仅存隔离标识，刷新恢复待核对且不恢复说明和个人资料', async t => {
  const pending = deferred(), row = signup(), storage = new Map(); let writes = 0;
  const first = mount({ get: async () => [row], post: () => { writes++; return pending.promise; } }, { storage }); await settle(); await first.state.openAction(row, 'review'); fillReview(first); const saving = first.state.submit();
  const saved = JSON.parse(storage.get('starpage.admin.pendingRoster.admin-test'));
  assert.deepEqual(Object.keys(saved).sort(), ['activityId', 'kind', 'operation', 'recordId']); assert.equal(saved.recordId, row.id);
  first.unmount(); pending.resolve(row); await saving;
  const recovered = mount({ get: async () => [row], post: async () => { writes++; } }, { storage, props: { open: false, activity: null } }); t.after(recovered.unmount); await settle();
  assert.equal(recovered.state.modal.value, true); assert.equal(recovered.state.needsCheck.value, true); assert.equal(recovered.state.note.value, ''); assert.deepEqual(Object.keys(recovered.state.target.value), ['id']); assert.equal(writes, 1);
  await recovered.state.submit(); assert.equal(writes, 1); await recovered.state.inspect(); assert.equal(recovered.state.inspection.value.id, row.id);
});

test('恢复记录按管理员隔离，账号切换拒绝旧检查响应', async t => {
  const stored = JSON.stringify({ activityId: 'activity-test', kind: 'signups', recordId: 'signup-test', operation: 'review' });
  const storage = new Map([['starpage.admin.pendingRoster.admin-test', stored]]), pending = deferred();
  const page = mount({ get: async () => pending.promise }, { storage, props: { open: false, activity: null } }); t.after(page.unmount);
  const inspecting = page.state.inspect(); page.session.admin = { id: 'other-admin' }; pending.resolve([signup()]); await inspecting; await settle();
  assert.equal(page.state.context.value, null); assert.equal(page.state.inspection.value, null); assert.equal(page.state.busy.value, false); assert.equal(storage.size, 1);
});

test('明确失败允许更正，版本冲突必须先查询，并保留原报名说明', async t => {
  let conflict = false, writes = 0; const row = signup();
  const page = mount({ get: async () => [row], post: async () => { writes++; throw new ApiError('测试拒绝', conflict ? 409 : 400); } }); t.after(page.unmount); await settle(); await page.state.openAction(row, 'review'); fillReview(page); await page.state.submit();
  assert.equal(page.state.needsCheck.value, false); assert.equal(page.storage.size, 0); assert.equal(page.state.note.value, '已核对本次记录'); assert.equal(page.state.confirmed.value, false);
  conflict = true; page.state.confirmed.value = true; await page.state.submit(); assert.equal(page.state.needsCheck.value, true); await page.state.submit(); assert.equal(writes, 2); assert.equal(page.state.target.value.note, '原报名说明');
});

test('关闭和换活动清除预览加载标识，旧导出错误不污染新活动', async t => {
  const row = submission(), oldPreview = deferred(), oldExport = deferred();
  const page = mount({ get: async url => url.endsWith('/activity-submissions') ? [row] : oldPreview.promise }, { props: { kind: 'submissions' }, downloadFile: () => oldExport.promise }); t.after(page.unmount); await settle();
  const previewing = page.state.openAction(row, 'review'); page.state.closeAction(); assert.equal(page.state.previewLoading.value, false); oldPreview.reject(new Error('旧预览失败')); await previewing; assert.equal(page.state.previewError.value, '');
  page.setProps({ kind: 'signups' }); const exporting = page.state.exportRoster(); page.setProps({ activity: activity('another-activity') }); oldExport.reject(new Error('旧导出失败')); await exporting; assert.equal(page.state.exportError.value, ''); assert.equal(page.state.exporting.value, false);
});
