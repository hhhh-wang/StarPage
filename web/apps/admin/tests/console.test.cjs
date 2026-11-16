const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');
const vue = require('vue');
const pinia = require('pinia');
const { parse, compileScript } = require('vue/compiler-sfc');
const ts = require('typescript');
class ApiError extends Error { constructor(message, status, code) { super(message); this.status = status; this.code = code; } get commitUnconfirmed() { return this.code === 1504; } }
const settle = async () => { await vue.nextTick(); await new Promise(setImmediate); await vue.nextTick(); };
const deferred = () => { let resolve, reject; const promise = new Promise((a,b) => { resolve = a; reject = b; }); return { promise, resolve, reject }; };
const renderer = vue.createRenderer({ createElement: () => ({}), createText: () => ({}), createComment: () => ({}), insert() {}, remove() {}, setText() {}, setElementText() {}, patchProp() {}, parentNode: () => null, nextSibling: () => null });
function evaluate(source, requireModule, globals = {}) { const exports = {}; vm.runInNewContext(ts.transpileModule(source, { compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022 } }).outputText, { exports, require: requireModule, console, ...globals }); return exports; }
const navigation = evaluate(fs.readFileSync(path.join(__dirname,'../src/lib/navigation.ts'),'utf8'), () => {});
const billingValues = evaluate(fs.readFileSync(path.join(__dirname,'../src/views/billing/values.ts'),'utf8'), () => {});
const billingSchema = evaluate(fs.readFileSync(path.join(__dirname,'../src/views/billing/schema.ts'),'utf8'), name => { if(name==='./values')return billingValues;throw new Error(name); });
function mount(filename, api, options = {}) {
  const originalAPI = api;
  if (!api.request) api = { ...api, request: (url, options) => options.method === 'DELETE' ? originalAPI.delete(url, options.body) : originalAPI[options.method.toLowerCase()](url, options.body) };
  const filenamePath = path.join(__dirname, '../src', filename);
  const { descriptor } = parse(fs.readFileSync(filenamePath, 'utf8'), { filename: filenamePath });
  const source = compileScript(descriptor, { id: filename }).content;
  const session = options.session || { admin: { id: 'console-admin-test' }, generation: 0, signedIn: true, can: () => true, displayName: '测试管理员', roleName: '测试角色' };
  const route = options.route || { query: {}, meta: {}, path: '/users', fullPath: '/users' };
  const guards = {};
  const modules = { vue, pinia, 'vue-router': { useRoute: () => route, useRouter: () => options.router || { push: async () => {}, replace: async () => {} }, onBeforeRouteLeave: fn => { guards.leave = fn; } }, '@starpage/api-client': { ApiError, createRequestKey: () => require('node:crypto').randomUUID(), formatApiError: error => error.message }, '../lib/api': { api, SITE_BASE_URL: 'https://site.example.invalid' }, '../lib/navigation': navigation, '../stores/session': { useAdminSession: () => session } };
  modules['../lib/moderation']=evaluate(fs.readFileSync(path.join(__dirname,'../src/lib/moderation.ts'),'utf8'),name=>{if(name==='./api')return {api};throw new Error(name);},{sessionStorage:options.sessionStorage||{getItem:()=>null,setItem(){},removeItem(){}}});
  modules['../lib/content-operations']=evaluate(fs.readFileSync(path.join(__dirname,'../src/lib/content-operations.ts'),'utf8'),name=>name==='./api'?{api}:modules[name],{sessionStorage:options.sessionStorage||{getItem:()=>null,setItem(){},removeItem(){}}});
  const exports = evaluate(source, name => { if(name==='../lib/download')return {downloadFile:options.downloadFile||async function(){}};if(name==='./billing/values')return billingValues;if(name==='./billing/schema')return billingSchema;if (modules[name]) return modules[name]; if (name.endsWith('.vue') || name.endsWith('.css')) return {}; throw new Error('未知测试依赖 '+name); }, { crypto:require('node:crypto').webcrypto, URL, sessionStorage:options.sessionStorage||{getItem:()=>null,setItem(){},removeItem(){}}, window: { addEventListener() {}, removeEventListener() {}, setTimeout:()=>1, clearTimeout(){}, ...options.window }, document: { body: { style: { overflow: '' } }, activeElement: null, hidden:false, addEventListener(){}, removeEventListener(){}, ...options.document }, ...options.globals });
  let state;
  const app = renderer.createApp({ ...exports.default, setup(props, context) { state = exports.default.setup(props, context); return () => null; } }, options.props);
  app.mount({});
  return { state, session, guards, setProps: props => Object.assign(app._instance.props, props), unmount: () => app.unmount() };
}
const user = (id = 'user-test', extra = {}) => ({ user: { id, nickname: id, phone: '1'+'0'.repeat(10), status: 'active', role: 'user', createdAt: '2026-01-01T00:00:00Z', ...extra }, account: { balance: 20, held: 0, lifetimeEarned: 20, lifetimeSpent: 0 }, workCount: 2, publishedWorks: 1 });
const userAPI = (overrides = {}) => ({ get: async url => url.endsWith('/sessions') ? { sessions: [] } : url === '/api/admin/v1/users' ? [user()] : user(url.split('/').at(-1)), ...overrides });
const dashboard = () => ({ users: 10, newUsers: 2, works: 12, publishedWorks: 5, jobs: 100, succeededJobs: 4, failedJobs: 1, runningJobs: 70, queuedJobs: 20, canceledJobs: 5, revenueCents: 1234, orders: 1, pointsSpent: 5, pendingReviews: 2, openReports: 1, trend: [{ date: '01-01', users: 1, works: 1, jobs: 7, revenueCents: 1234 }, { date: '01-02', users: 1, works: 1, jobs: 3, revenueCents: 0 }], recentJobs: [], recentAudits: [] });

test('管理导航：无权限落到访问页，返回路径不造成登录循环或外部跳转', () => {
  assert.equal(navigation.adminLanding(() => false), '/access');
  assert.equal(navigation.adminRedirect('//outside.example.invalid', permission => permission === 'users.read'), '/users');
  assert.equal(navigation.adminRedirect('/login', () => false), '/access');
  assert.equal(navigation.adminRedirect('/users?q=abc', permission => permission === 'users.read'), '/users?q=abc');
});

test('管理员登录：无预填凭据、校验验证码、重复提交拦截与安全跳转', async t => {
  let calls = 0, destination; const pending = deferred();
  const page = mount('views/LoginView.vue', {}, { route: { query: { redirect: '//outside.invalid' } }, session: { can: permission => permission === 'users.read', login: () => { calls++; return pending.promise; } }, router: { replace: async path => { destination = path; } } }); t.after(page.unmount);
  assert.equal(page.state.username.value, ''); assert.equal(page.state.password.value, ''); assert.equal(page.state.twoFactorCode.value, '');
  page.state.username.value = 'operator-test'; page.state.password.value = 'x'.repeat(12); page.state.twoFactorCode.value = 'abc'; await page.state.login(); assert.equal(calls, 0);
  page.state.twoFactorCode.value = '1'.repeat(6); const login = page.state.login(); await page.state.login(); assert.equal(calls, 1); pending.resolve(); await login; assert.equal(destination, '/users'); assert.equal(page.state.password.value, '');
});

test('概览：成功率排除排队运行取消，日均只取七日趋势，金额保留分', async t => {
  const page = mount('views/DashboardView.vue', { get: async url => url.endsWith('/dashboard') ? dashboard() : Promise.reject(new Error('分析故障')) }); t.after(page.unmount); await settle();
  assert.equal(page.state.successRate.value, '80.0%'); assert.equal(page.state.dailyJobs.value, '5.0'); assert.equal(page.state.money(1234), '¥12.34'); assert.equal(page.state.analyticsError.value, '分析故障'); assert.ok(page.state.data.value);
  page.state.data.value = { ...dashboard(), succeededJobs: 0, failedJobs: 0 }; assert.equal(page.state.successRate.value, '—');
});

test('概览：独立分析不被概览故障阻断，迟到请求不覆盖最新数据', async t => {
  let count = 0; const old = deferred();
  const page = mount('views/DashboardView.vue', { get: async url => { if (url.endsWith('/analytics')) return { funnel: {} }; if (++count === 1) return old.promise; return { ...dashboard(), users: 99 }; } }); t.after(page.unmount);
  await page.state.loadOverview(); old.reject(new Error('旧请求失败')); await settle(); assert.equal(page.state.data.value.users, 99); assert.equal(page.state.loadError.value, ''); assert.ok(page.state.analytics.value);
});

test('概览：没有分析权限不请求财务分析', async t => {
  const requests = []; const page = mount('views/DashboardView.vue', { get: async url => { requests.push(url); return dashboard(); } }, { session: { can: () => false } }); t.after(page.unmount); await settle(); assert.deepEqual(requests, ['/api/admin/v1/dashboard']);
});

test('统计：完整观察日与有效样本分开展示，零耗时不被当成缺失', async t => {
  const page = mount('views/DashboardView.vue', { get: async url => url.endsWith('/dashboard') ? dashboard() : { funnel: {} } }); t.after(page.unmount); await settle();
  assert.equal(page.state.retention(0, false, 10), '待观察');
  assert.equal(page.state.retention(0, true, 0), '无样本');
  assert.equal(page.state.retention(0, true, 10), '0%');
  assert.equal(page.state.retention(50, true, 10), '50%');
  assert.equal(page.state.duration(0, 1), '0.0 ms');
  assert.equal(page.state.duration(0, 0), '无完整时间样本');
  assert.equal(page.state.duration(2345, 2), '2.3 s');
});

test('统计：账号切换与财务权限撤回清除旧结果，迟到数据不能回填', async t => {
  const oldOverview = deferred(), oldAnalytics = deferred(); let overviewCalls = 0, analyticsCalls = 0;
  const session = vue.reactive({ admin: { id: 'first-admin', role: 'finance' }, signedIn: true, financeAllowed: true, can: permission => permission === 'dashboard.view' || permission === 'billing.read' && session.financeAllowed });
  const page = mount('views/DashboardView.vue', { get: url => url.endsWith('/dashboard') ? (++overviewCalls === 1 ? oldOverview.promise : Promise.resolve({ ...dashboard(), users: 99 })) : (++analyticsCalls === 1 ? oldAnalytics.promise : Promise.resolve({ funnel: {}, durationSamples: 1, averageJobMillis: 2.3 })) }, { session }); t.after(page.unmount);
  session.admin = { id: 'second-admin', role: 'finance' }; await settle();
  assert.equal(page.state.data.value.users, 99); assert.equal(page.state.analytics.value.durationSamples, 1);
  oldOverview.resolve({ ...dashboard(), users: 1 }); oldAnalytics.resolve({ funnel: {}, durationSamples: 99 }); await settle();
  assert.equal(page.state.data.value.users, 99); assert.equal(page.state.analytics.value.durationSamples, 1);
  session.financeAllowed = false; await settle();
  assert.equal(page.state.analytics.value, null); assert.equal(page.state.analyticsLoading.value, false); assert.equal(analyticsCalls, 2);
  session.signedIn = false; await settle(); assert.equal(page.state.data.value, null); assert.equal(page.state.analytics.value, null);
});

test('用户：旧搜索响应不覆盖新筛选，分页选择限于可见用户', async t => {
  const old = deferred(); let count = 0;
  const page = mount('views/UsersView.vue', userAPI({ get: async () => ++count === 1 ? old.promise : Array.from({ length: 45 }, (_,i)=>user('new-'+i)) })); t.after(page.unmount);
  page.state.query.value = 'new'; page.state.submitSearch(); await settle(); old.resolve([user('old')]); await settle(); assert.equal(page.state.rows.value.length, 45); assert.equal(page.state.pages.value, 3); page.state.toggleAll(); assert.equal(page.state.selectedIDs.value.length, 20); page.state.page.value = 2; page.state.toggleAll(); assert.equal(page.state.selectedIDs.value.length, 40); page.state.toggleAll(); assert.equal(page.state.selectedIDs.value.length, 20);
});

test('用户：切换详情后旧会话和详情响应不能覆盖新用户', async t => {
  const oldDetail = deferred(), oldSessions = deferred(); const defaults = userAPI();
  const page = mount('views/UsersView.vue', userAPI({ get: async url => url.endsWith('/old/sessions') ? oldSessions.promise : url.endsWith('/old') ? oldDetail.promise : defaults.get(url) })); t.after(page.unmount); await settle();
  const first = page.state.openDetail(user('old')); await page.state.openDetail(user('new')); oldDetail.resolve(user('old')); oldSessions.resolve({ sessions: [{ id: 'old-session' }] }); await first;
  assert.equal(page.state.selected.value.user.id, 'new'); assert.equal(page.state.sessions.value.length, 0);
});

test('用户：会话读取失败仍显示用户资料，错误不伪装空列表', async t => {
  const defaults = userAPI(); const page = mount('views/UsersView.vue', userAPI({ get: async url => { if (url.endsWith('/sessions')) throw new Error('会话读取失败'); return defaults.get(url); } })); t.after(page.unmount); await settle(); await page.state.openDetail(user()); assert.ok(page.state.selected.value); assert.equal(page.state.sessionsError.value, '会话读取失败');
});

test('积分调整：确认与整数校验、重复提交拦截，未知结果需查询核对', async t => {
  let writes = 0, failedRead = false; const pending = deferred(), defaults = userAPI();
  const page = mount('views/UsersView.vue', userAPI({ get: async url => { if (failedRead && url.endsWith('/user-test')) throw new Error('查询失败'); return defaults.get(url); }, post: () => { writes++; return pending.promise; } })); t.after(page.unmount); await settle(); page.state.openAction('points', user()); page.state.form.reason = '测试调整'; page.state.form.amount = 1.5; page.state.reviewed.value = true; await page.state.saveAction(); assert.equal(writes, 0);
  page.state.form.amount = 5; const save = page.state.saveAction(); await page.state.saveAction(); assert.equal(writes, 1); assert.equal(page.guards.leave(), false); pending.reject(new ApiError('未确认',503,1504)); await save; await page.state.saveAction(); assert.equal(writes, 1); assert.equal(page.state.needsCheck.value, true);
  failedRead = true; await page.state.inspectAction(); page.state.acceptInspection(); assert.equal(page.state.needsCheck.value, true); failedRead = false; await page.state.inspectAction(); page.state.acceptInspection(); assert.equal(page.state.needsCheck.value, false); assert.equal(page.state.actionOpen.value, false);
});

test('批量处置：目标为打开弹窗时的快照，保留全部失败反馈', async t => {
  let body; const page = mount('views/UsersView.vue', userAPI({ get: async ()=>[user('a'),user('b')], post: async (_url, input)=>{ body=input; return { requested:2,succeeded:1,failed:1,errors:['b：不存在'] }; } })); t.after(page.unmount); await settle(); page.state.selectedIDs.value=['a','b']; page.state.openAction('bulk',undefined,'disabled'); page.state.selectedIDs.value=[]; page.state.form.reason='批量复核'; page.state.reviewed.value=true; await page.state.saveAction(); assert.deepEqual(Array.from(body.userIds),['a','b']); assert.equal(page.state.batchResult.value.errors[0],'b：不存在'); assert.equal(page.state.actionOpen.value,true);
});

test('用户处置：只读权限不打开修改弹窗', async t => {
  const page=mount('views/UsersView.vue',userAPI(),{session:{can:()=>false}});t.after(page.unmount);await settle();page.state.openAction('status',user());assert.equal(page.state.actionOpen.value,false);page.state.toggleAll();assert.equal(page.state.selectedIDs.value.length,0);
});

test('管理弹窗：原生对话框锁定滚动，忙碌时不可关闭并归还焦点', async t => {
  let focused=0,opened=0,closed=0;const body={style:{overflow:'auto'}};
  const page=mount('components/AdminModal.vue',{}, {props:{open:false,title:'确认操作',busy:false,onClose(){closed++;}},document:{body,activeElement:{isConnected:true,focus(){focused++;}}}});t.after(page.unmount);page.state.dialog.value={open:false,showModal(){this.open=true;opened++;},close(){this.open=false;}};
  page.setProps({open:true});await settle();assert.equal(opened,1);assert.equal(body.style.overflow,'hidden');
  page.setProps({busy:true});page.state.close();assert.equal(closed,0);
  page.setProps({busy:false,closable:false});page.state.close();assert.equal(closed,0);
  page.setProps({closable:true});page.state.close();assert.equal(closed,1);
  page.setProps({open:false});await settle();assert.equal(body.style.overflow,'auto');assert.equal(focused,1);
});

function sessionFixture(api) {
  pinia.setActivePinia(pinia.createPinia());
  const storage=new Map([['token', 'test-session'],['refresh','test-refresh']]);
  const module=evaluate(fs.readFileSync(path.join(__dirname,'../src/stores/session.ts'),'utf8'),name=>name==='pinia'?pinia:name==='@starpage/api-client'?{ApiError,createRequestKey:()=>require('node:crypto').randomUUID(),formatApiError:e=>e.message}:{api,TOKEN_KEY:'token',REFRESH_KEY:'refresh'}, {localStorage:{getItem:key=>storage.get(key)||null,setItem:(key,value)=>storage.set(key,value),removeItem:key=>storage.delete(key)}});
  return {session:module.useAdminSession(),storage};
}
test('管理员会话：并发恢复共用一次请求，暂时故障保留凭据且不开放权限',async()=>{
  const pending=deferred();let calls=0;const {session,storage}=sessionFixture({get:()=>{calls++;return pending.promise;}});const one=session.hydrate(),two=session.hydrate();assert.equal(calls,1);pending.reject(new Error('网络故障'));await Promise.all([one,two]);assert.equal(storage.has('token'),true);assert.equal(session.signedIn,false);assert.equal(session.permissions.length,0);assert.equal(session.loadError,'网络故障');
});
test('管理员会话：退出后迟到资料不能恢复权限',async()=>{
  const pending=deferred();const {session}=sessionFixture({get:()=>pending.promise,post:async()=>{}});const load=session.hydrate();await session.logout();pending.resolve({id:'admin-test',permissions:['*']});await load;assert.equal(session.admin,null);assert.equal(session.signedIn,false);
});

const adminAccount = (id='reviewer-test',extra={})=>({id,username:id,displayName:'测试审核员',role:'reviewer',status:'active',twoFactor:true,dataScope:'content',createdAt:'2026-01-01T00:00:00Z',updatedAt:'2026-01-02T00:00:00Z',permissions:['reviews.read'],...extra});
const adminSession = (extra={})=>({admin:adminAccount('manager-test',{role:'admin_manager'}),signedIn:true,can:()=>true,applyProfile(){},clear(){},...extra});
test('管理员账号：错误独立展示，旧列表不覆盖新列表，筛选分页可恢复',async t=>{
  const old=deferred();let count=0;const rows=Array.from({length:25},(_,i)=>({admin:adminAccount('account-'+i)}));
  const page=mount('views/AdminsView.vue',{get:()=>++count===1?old.promise:Promise.resolve(rows)},{session:adminSession()});t.after(page.unmount);
  await page.state.load();old.resolve([{admin:adminAccount('old')}]);await settle();assert.equal(page.state.accounts.value.length,25);assert.equal(page.state.pages.value,2);
  page.state.page.value=2;page.state.query.value='account-24';await settle();assert.equal(page.state.page.value,1);assert.equal(page.state.visible.value.length,1);
});
test('管理员账号：只读与超级管理员保护，自己角色不能改变',async t=>{
  const page=mount('views/AdminsView.vue',{get:async()=>[]},{session:adminSession()});t.after(page.unmount);await settle();
  page.state.openEditor('edit',adminAccount('super',{role:'super_admin'}));assert.equal(page.state.modalOpen.value,false);assert.equal(page.state.availableRoles.value.some(r=>r.value==='super_admin'),false);
  page.state.openEditor('edit',page.session.admin);assert.equal(page.state.isSelf.value,true);
  const readonly=mount('views/AdminsView.vue',{get:async()=>[]},{session:adminSession({can:()=>false})});t.after(readonly.unmount);readonly.state.openEditor('create');assert.equal(readonly.state.modalOpen.value,false);
});
test('管理员创建：校验确认密码、快照提交、防重复及成功清理',async t=>{
  const pending=deferred();let writes=0,payload;
  const page=mount('views/AdminsView.vue',{get:async()=>[],post:async(url,body)=>{writes++;payload=body;return pending.promise;}},{session:adminSession()});t.after(page.unmount);await settle();page.state.openEditor('create');
  Object.assign(page.state.form,{username:' NEW_ACCOUNT ',displayName:'新账号',password:'x'.repeat(10),passwordConfirm:'wrong',reason:'职责分配'});page.state.confirmed.value=true;await page.state.save();assert.equal(writes,0);
  page.state.form.passwordConfirm=page.state.form.password;page.state.confirmed.value=true;const save=page.state.save();await page.state.save();assert.equal(writes,1);assert.equal(payload.username,'new_account');assert.equal(page.guards.leave(),false);page.state.closeEditor();assert.equal(page.state.modalOpen.value,true);
  page.state.form.displayName='后续输入';assert.equal(payload.displayName,'新账号');pending.resolve(adminAccount('new_account'));await save;assert.equal(page.state.form.password,'');assert.equal(page.state.modalOpen.value,false);
});
test('管理员修改：版本冲突保留查询入口，不重放密码，失败查询不可确认',async t=>{
  let writes=0,failed=false,payload;const target=adminAccount();
  const page=mount('views/AdminsView.vue',{get:async()=>{if(failed)throw new Error('读取失败');return [{admin:target}];},patch:async(url,body)=>{writes++;payload=body;throw new ApiError('版本冲突',409,1409);}},{session:adminSession()});t.after(page.unmount);await settle();page.state.openEditor('password',target);
  Object.assign(page.state.form,{password:'x'.repeat(10),passwordConfirm:'x'.repeat(10),reason:'密码恢复'});page.state.confirmed.value=true;await page.state.save();assert.equal(payload.expectedUpdatedAt,target.updatedAt);assert.equal(page.state.form.password,'');assert.equal(page.state.needsCheck.value,true);await page.state.save();assert.equal(writes,1);
  page.state.closeEditor();assert.equal(page.guards.leave(),false);page.state.openEditor('create');assert.equal(page.state.mode.value,'password');
  failed=true;await page.state.inspect();page.state.acceptInspection();assert.equal(page.state.needsCheck.value,true);failed=false;await page.state.inspect();page.state.acceptInspection();assert.equal(page.state.needsCheck.value,false);assert.equal(writes,1);
});
test('管理员编辑：未保存内容关闭确认，修改后需重新勾选确认',async t=>{
  const page=mount('views/AdminsView.vue',{get:async()=>[]},{session:adminSession()});t.after(page.unmount);page.state.openEditor('edit',adminAccount());page.state.form.displayName='修改姓名';page.state.confirmed.value=true;page.state.form.role='operator';assert.equal(page.state.confirmed.value,false);page.state.closeEditor();assert.equal(page.state.discardOpen.value,true);page.state.discard();assert.equal(page.state.modalOpen.value,false);
});
test('当前管理员重置密码成功后清理会话并返回登录',async t=>{
  let cleared=false,destination;const self=adminAccount('manager-test',{role:'admin_manager'});
  const page=mount('views/AdminsView.vue',{get:async()=>[{admin:self}],patch:async()=>({...self,sessionVersion:1})},{session:adminSession({admin:self,clear(){cleared=true;}}),router:{replace:async value=>{destination=value;}}});t.after(page.unmount);await settle();page.state.openEditor('password',self);Object.assign(page.state.form,{password:'x'.repeat(10),passwordConfirm:'x'.repeat(10),reason:'本人改密'});page.state.confirmed.value=true;await page.state.save();assert.equal(cleared,true);assert.equal(destination.path,'/login');assert.equal(page.state.form.password,'');
});
test('当前管理员更新资料后迟到的会话读取不覆盖新名字',async()=>{
  const pending=deferred();const {session}=sessionFixture({get:()=>pending.promise});
  session.applySession({accessToken:'test-only',admin:adminAccount('self'),permissions:['admins.read']});
  const load=session.hydrate();session.applyProfile(adminAccount('self',{displayName:'新名字'}));pending.resolve(adminAccount('self'));await load;
  assert.equal(session.displayName,'新名字');assert.equal(session.loading,false);
});

const contentWork=(id='work-test',extra={})=>({id,ownerId:'owner',ownerName:'测试作者',title:id,type:'book',status:'published',updatedAt:'2026-01-01T00:00:00Z',tags:[],...extra});
const contentSession=()=>({admin:{id:'content-console-admin'},generation:0,signedIn:true,can:()=>true});
test('作品管理：切换回收站后旧列表响应不覆盖新列表',async t=>{
 const old=deferred();const page=mount('views/WorksView.vue',{get:async url=>url.endsWith('/trash')?[contentWork('trash')]:old.promise},{session:contentSession()});t.after(page.unmount);
 page.state.view.value='trash';await settle();old.resolve([contentWork('stale')]);await settle();assert.equal(page.state.rows.value[0].id,'trash');
});
test('作品详情：切换作品后旧详情不覆盖，公开地址依赖快照 ID',async t=>{
 const old=deferred();const page=mount('views/WorksView.vue',{get:async url=>url.endsWith('/old')?old.promise:url.endsWith('/new')?{work:contentWork('new'),publicPublicationId:'pub-new'}:[]},{session:contentSession()});t.after(page.unmount);
 const first=page.state.openDetail(contentWork('old'));await page.state.openDetail(contentWork('new'));old.resolve({work:contentWork('old')});await first;assert.equal(page.state.detail.value.work.id,'new');assert.equal(page.state.detail.value.publicPublicationId,'pub-new');
});
test('作品分类：系列读取失败时不能覆盖原分类，保存携带版本',async t=>{
  let writes=0,payload,failed=true;const page=mount('views/WorksView.vue',{get:async url=>{if(url.endsWith('/series')){if(failed)throw new Error('系列故障');return [];}if(url.endsWith('/work-test'))return {work:contentWork('work-test',{style:'新风格',updatedAt:'2026-01-01T00:00:01Z'})};return [];},patch:async(url,body)=>{writes++;payload=body;return contentWork('work-test',{style:body.style,updatedAt:'2026-01-01T00:00:01Z'});}},{session:contentSession()});t.after(page.unmount);await settle();page.state.openAction('edit',contentWork());await settle();page.state.confirmed.value=true;await page.state.execute();assert.equal(writes,0);
 failed=false;await page.state.loadSeries();page.state.form.style='新风格';page.state.confirmed.value=true;await page.state.execute();assert.equal(writes,1);assert.equal(payload.expectedUpdatedAt,'2026-01-01T00:00:00Z');
});
test('作品处置：目标冻结、重复提交拦截、未知结果先查询',async t=>{
 let writes=0,requestKey;const pending=deferred();const page=mount('views/WorksView.vue',{get:async url=>url.includes('/moderation-commands/')?{requestKey,operation:'takedown',targetIds:['work-test'],updatedAt:contentWork().updatedAt,work:contentWork('work-test',{status:'draft'})}:url.endsWith('/works')?[contentWork()]:{work:contentWork()},post:(_url,body)=>{writes++;requestKey=body.requestKey;assert.equal(body.expectedUpdatedAt,contentWork().updatedAt);return pending.promise;}},{session:contentSession()});t.after(page.unmount);await settle();page.state.openAction('takedown',contentWork());page.state.form.reason='复核下架';page.state.confirmed.value=true;const first=page.state.execute();await page.state.execute();assert.equal(writes,1);assert.equal(page.guards.leave(),false);pending.reject(new ApiError('未确认',503,1504));await first;await page.state.execute();assert.equal(writes,1);await page.state.inspect();page.state.accept();assert.equal(page.state.needsCheck.value,false);
});
test('作品批量：失败明细完整保留，彻底删除需标题确认',async t=>{
 let deletes=0;const failures=Array.from({length:8},(_,i)=>'失败-'+i);const page=mount('views/WorksView.vue',{get:async()=>[contentWork()],post:async()=>({requested:9,succeeded:1,failed:8,errors:failures}),delete:async()=>{deletes++;}},{session:contentSession()});t.after(page.unmount);await settle();page.state.selection.value=['work-test'];page.state.openAction('batch-takedown');page.state.form.reason='测试批量';page.state.confirmed.value=true;await page.state.execute();assert.equal(page.state.batch.value.errors.length,8);
 page.state.openAction('purge',contentWork());page.state.form.reason='测试删除';page.state.confirmed.value=true;await page.state.execute();assert.equal(deletes,0);
});
const reviewRow=(id='review-test',extra={})=>({id,workId:'work-test',publicationId:'pub-test',title:'待审星页',authorName:'作者',status:'pending',submittedAt:'2026-01-01T00:00:00Z',risk:'low',...extra});
test('审核队列：按权限独立请求，失败不伪装空队列',async t=>{
 const requests=[];const page=mount('views/ReviewsView.vue',{get:async url=>{requests.push(url);throw new Error('审核故障');}},{session:contentSession()});t.after(page.unmount);await settle();assert.deepEqual(requests,['/api/admin/v1/reviews']);assert.equal(page.state.errors.reviews,'审核故障');assert.equal(page.state.loaded.reviews,false);
});
test('发布审核：读取指定快照后才允许处理，冲突不自动重试',async t=>{
 let writes=0,previewFailed=true;const page=mount('views/ReviewsView.vue',{get:async url=>{if(url.includes('/publication-commands/'))return null;if(url.includes('/publications/')){if(previewFailed)throw new Error('快照故障');return {id:'pub-test',pages:[]};}return [reviewRow()];},post:async()=>{writes++;throw new ApiError('版本变化',409,1409);}},{session:contentSession()});t.after(page.unmount);await settle();await page.state.open(page.state.rows.reviews[0]);page.state.action.value='approve';page.state.note.value='复核通过';page.state.confirmed.value=true;await page.state.submit();assert.equal(writes,0);
 previewFailed=false;await page.state.loadPreview();page.state.confirmed.value=true;await page.state.submit();assert.equal(writes,1);assert.equal(page.state.needsCheck.value,true);await page.state.submit();assert.equal(writes,1);await page.state.inspect();page.state.accept();assert.equal(page.state.needsCheck.value,false);
});
test('举报处理：处理中也可选择，批量目标在弹窗中固定',async t=>{
 let payload;const reports=[{id:'report-test',publicationId:'pub',publicationTitle:'被举报作品',reporterName:'测试举报人',status:'processing',createdAt:'2026-01-01T00:00:00Z'}];const page=mount('views/ReviewsView.vue',{get:async url=>url.endsWith('/reports')?reports:[],post:async(url,body)=>{payload=body;return {requested:1,succeeded:1,failed:0,errors:[]};}},{session:contentSession()});t.after(page.unmount);page.state.active.value='reports';await settle();page.state.togglePage();page.state.openBatch();page.state.selection.value=[];page.state.action.value='resolve';page.state.note.value='已核实';page.state.confirmed.value=true;await page.state.submit();assert.equal(payload.reportIds[0],'report-test');
});

test('发布审核：机器审核未完成不能批准，原请求查询不重复写入',async t=>{
 const storage=new Map();let writes=0,requestKey;const row=reviewRow('machine-review',{machineStatus:'queued'});const session=contentSession();session.admin={id:'reviewer-original'};
 const page=mount('views/ReviewsView.vue',{get:async url=>url.includes('/publication-commands/')?{requestKey,workId:row.workId,operation:'approve',review:{...row,status:'approved'}}:url.includes('/publications/')?{id:row.publicationId,pages:[]}:[row],post:async(_url,body)=>{writes++;requestKey=body.requestKey;assert.equal(body.publicationId,row.publicationId);throw new ApiError('提交未确认',503,1504);}},{session,sessionStorage:{getItem:key=>storage.get(key)||null,setItem:(key,value)=>storage.set(key,value),removeItem:key=>storage.delete(key)}});t.after(page.unmount);await settle();await page.state.open(page.state.rows.reviews[0]);page.state.action.value='approve';page.state.note.value='完整复核';page.state.confirmed.value=true;await page.state.submit();assert.equal(writes,0);assert.equal(page.state.machineReady.value,false);
 page.state.selected.value.review.machineStatus='succeeded';page.state.confirmed.value=true;await page.state.submit();assert.equal(writes,1);assert.equal(page.state.needsCheck.value,true);const saved=JSON.parse([...storage.values()][0]);assert.deepEqual(Object.keys(saved).sort(),['operation','requestKey','reviewId','workId']);await page.state.inspect();assert.ok(page.state.originalResult.value.includes('原请求已确认'));page.state.accept();assert.equal(page.state.needsCheck.value,false);assert.equal(writes,1);assert.equal(storage.size,0);
});

const moderationStorage=()=>{const values=new Map();return {values,sessionStorage:{getItem:key=>values.get(key)||null,setItem:(key,value)=>values.set(key,value),removeItem:key=>values.delete(key)}};};
test('作品恢复：刷新只查询，空回执保留原版本和快照，显式重试使用原操作',async t=>{
 const storage=moderationStorage(),session=vue.reactive({...contentSession(),admin:{id:'restore-admin'},generation:1});
 const work=contentWork('restore-work',{status:'draft'});let original=null;const requests=[];
 const api={get:async url=>url.includes('/moderation-commands/')?original:url.endsWith('/works')?[work]:{work},post:async(url,body)=>{requests.push({url,body:structuredClone(body)});if(requests.length===1)throw new ApiError('未确认',503,1504);original={requestKey:body.requestKey,operation:'restore',targetIds:[work.id],work:{...work,status:'published'},updatedAt:work.updatedAt};return original.work;}};
 const first=mount('views/WorksView.vue',api,{session,sessionStorage:storage.sessionStorage});await settle();first.state.detail.value={work,restorablePublicationId:'original-pub'};first.state.openAction('restore',work);first.state.form.reason='核对原公开版本';first.state.confirmed.value=true;await first.state.execute();
 const saved=JSON.parse([...storage.values.values()][0]);assert.deepEqual(Object.keys(saved).sort(),['expectedUpdatedAt','ids','operation','publicationId','requestKey']);assert.equal(saved.publicationId,'original-pub');assert.equal(saved.expectedUpdatedAt,work.updatedAt);first.unmount();
 const page=mount('views/WorksView.vue',api,{session,sessionStorage:storage.sessionStorage});t.after(page.unmount);await settle();assert.equal(requests.length,1);assert.equal(page.state.needsCheck.value,true);assert.equal(page.state.originalReason.value,'');await page.state.inspect();page.state.accept();assert.equal(page.state.needsCheck.value,true);assert.equal(page.state.checked.value,false);
 page.state.originalReason.value='核对原公开版本';await page.state.retryOriginal();assert.equal(requests.length,2);assert.deepEqual(requests[1],requests[0]);assert.equal(page.state.checked.value,true);page.state.accept();assert.equal(page.state.needsCheck.value,false);assert.equal(storage.values.size,0);
});

test('举报批量：刷新保留原目标和动作，错序回执不能结束核对，正确查询不重复下架',async t=>{
 const storage=moderationStorage(),session=vue.reactive({...contentSession(),admin:{id:'report-admin'},generation:1});
 const reports=['report-first','report-second'].map(id=>({id,publicationId:'pub-test',workId:'work-test',reporterId:'reporter-test',publicationTitle:'举报作品',reporterName:'测试举报人',status:'processing',detail:'原证据说明',createdAt:contentWork().updatedAt,updatedAt:contentWork().updatedAt}));
 let request,original=null,writes=0;const api={get:async url=>url.includes('/moderation-commands/')?original:url.endsWith('/reports')?reports:[],post:async(_url,body)=>{writes++;request=JSON.parse(JSON.stringify(body));throw new ApiError('未确认',503,1504);}};
 const first=mount('views/ReviewsView.vue',api,{session,sessionStorage:storage.sessionStorage});first.state.active.value='reports';await settle();first.state.togglePage();first.state.openBatch();first.state.action.value='take_down';first.state.note.value='核实后停止公开';first.state.confirmed.value=true;await first.state.submit();const saved=JSON.parse([...storage.values.values()][0]);assert.deepEqual(Object.keys(saved).sort(),['action','ids','operation','requestKey']);assert.deepEqual(saved.ids,reports.map(row=>row.id));first.unmount();
 const page=mount('views/ReviewsView.vue',api,{session,sessionStorage:storage.sessionStorage});t.after(page.unmount);await settle();assert.equal(writes,1);assert.equal(page.state.targetQueue.value,'reports');assert.equal(page.state.batchMode.value,true);
 original={requestKey:request.requestKey,operation:'batch_report',targetIds:[...request.reportIds].reverse(),batch:{requested:2,succeeded:1,failed:1,errors:['第二条已经处理']},updatedAt:contentWork().updatedAt};await page.state.inspect();assert.equal(page.state.checked.value,false);page.state.accept();assert.equal(page.state.needsCheck.value,true);
 original.targetIds=[...request.reportIds];await page.state.inspect();assert.equal(page.state.checked.value,true);assert.ok(page.state.originalResult.value.includes('成功 1，失败 1'));page.state.accept();assert.equal(writes,1);assert.equal(storage.values.size,0);
});

test('内容处置：提交成功后的读取失败保留回执，账号切换隔离迟到原结果',async t=>{
 const storage=moderationStorage(),session=vue.reactive({...contentSession(),admin:{id:'first-content-admin'},generation:1});const pending=deferred();let reads=0,original,writes=0;
 const api={get:async url=>{if(url.includes('/moderation-commands/'))return original;if(url.endsWith('/works')){if(++reads===2)throw new Error('提交后的列表读取失败');return [contentWork()];}return {work:contentWork()};},post:async(_url,body)=>{writes++;original={requestKey:body.requestKey,operation:'takedown',targetIds:['work-test'],work:contentWork('work-test',{status:'draft'}),updatedAt:contentWork().updatedAt};return pending.promise;}};
 const page=mount('views/WorksView.vue',api,{session,sessionStorage:storage.sessionStorage});t.after(page.unmount);await settle();page.state.openAction('takedown',contentWork());page.state.form.reason='原下架说明';page.state.confirmed.value=true;const save=page.state.execute();pending.resolve(contentWork('work-test',{status:'draft'}));await save;assert.equal(page.state.needsCheck.value,true);assert.equal(storage.values.size,1);assert.ok(page.state.actionError.value.includes('读取失败'));
 const oldQuery=deferred();api.get=async url=>url.includes('/moderation-commands/')?oldQuery.promise:url.endsWith('/works')?[]:{work:contentWork()};const checking=page.state.inspect();session.admin={id:'second-content-admin'};session.generation++;await settle();oldQuery.resolve(original);await checking;assert.equal(page.state.moderationOriginal.value,null);assert.equal(page.state.needsCheck.value,false);assert.equal(storage.values.size,1);assert.equal(writes,1);
 session.admin={id:'first-content-admin'};session.generation++;await settle();assert.equal(page.state.needsCheck.value,true);assert.equal(page.state.originalReason.value,'');
});

test('原举报结果：缺少单项终态或批量整数计数不能误判已确认',async t=>{
 const storage=moderationStorage(),admin='malformed-report-admin',key='malformed-report-original';
 storage.values.set(`starpage.admin.moderation.reports.${admin}`,JSON.stringify({requestKey:key,operation:'batch_report',ids:['report-test'],action:'resolve'}));
 const page=mount('views/ReviewsView.vue',{get:async url=>url.includes('/moderation-commands/')?{requestKey:key,operation:'batch_report',targetIds:['report-test'],updatedAt:contentWork().updatedAt,batch:{requested:1,succeeded:0.5,failed:0.5,errors:[]}}:[]},{session:{...contentSession(),admin:{id:admin}},sessionStorage:storage.sessionStorage});t.after(page.unmount);await settle();await page.state.inspect();assert.equal(page.state.checked.value,false);assert.equal(page.state.needsCheck.value,true);assert.equal(storage.values.size,1);
});

const aiProvider=()=>({id:'provider-test',name:'测试渠道',status:'healthy',priority:1,capacity:20,circuitState:'open',circuitFailures:3});
const aiModel=()=>({id:'model-test',name:'测试模型',providerId:'provider-test',capabilities:['image'],weight:20,enabled:true,upstreamCostMicros:123456});
test('AI 配置：分区独立读取，旧渠道响应不覆盖模型分区新响应',async t=>{
 const old=deferred();let count=0;const page=mount('views/AiView.vue',{get:async()=>++count===1?old.promise:{providers:[aiProvider()],models:[aiModel()]}},{session:contentSession()});t.after(page.unmount);page.state.active.value='models';await settle();old.resolve({providers:[],models:[]});await settle();assert.equal(page.state.rows.models.length,1);assert.equal(page.state.rows.providers.length,1);
});
test('AI 配置：容量编辑不默认重置熔断，音乐版权字段正确映射',async t=>{
 const page=mount('views/AiView.vue',{get:async()=>({providers:[aiProvider()],models:[]})},{session:contentSession()});t.after(page.unmount);await settle();page.state.open('provider',page.state.rows.providers[0]);assert.equal(page.state.form.resetCircuit,false);
 page.state.open('music',{id:'music-test',name:'音乐',kind:'music',data:{title:'音乐',copyrightStatus:'授权有效',enabled:true}});assert.equal(page.state.form.copyright,'授权有效');assert.equal(page.state.payload().copyright,'授权有效');
});
test('AI 配置：精确成本和输入校验、未知结果阻止重复写入',async t=>{
 let writes=0,payload;const page=mount('views/AiView.vue',{get:async()=>({providers:[aiProvider()],models:[aiModel()]}),patch:async(url,body)=>{writes++;payload=body;throw new ApiError('未确认',503,1504);}},{session:contentSession()});t.after(page.unmount);await settle();page.state.open('model',page.state.rows.models[0]);page.state.form.upstreamCostYuan='0.1234567';page.state.confirmed.value=true;await page.state.save();assert.equal(writes,0);page.state.form.upstreamCostYuan='0.123456';page.state.confirmed.value=true;await page.state.save();assert.equal(payload.upstreamCostMicros,123456);await page.state.save();assert.equal(writes,1);await page.state.inspect();page.state.accept();assert.equal(page.state.needsCheck.value,false);
});
test('AI 配置：只读禁用写入口，未保存内容需要放弃确认',async t=>{
 const session=contentSession();session.can=()=>false;const page=mount('views/AiView.vue',{get:async()=>({providers:[],models:[]})},{session});t.after(page.unmount);page.state.open('preset',undefined,'create');assert.equal(page.state.modalOpen.value,false);session.can=()=>true;page.state.open('preset',undefined,'create');page.state.form.name='新模板';page.state.close();assert.equal(page.state.discardOpen.value,true);page.state.discard();assert.equal(page.state.modalOpen.value,false);
});
const jobRow=(id='old-test',extra={})=>({id,ownerId:'owner-test',capability:'image',status:'failed',cost:10,progress:0,attempts:3,createdAt:'2026-01-01T00:00:00Z',...extra});
const jobEstimate=()=>({cost:12,balance:100,held:0,canRun:true,model:'image-test',provider:'provider-test'});
test('任务页面：分页使用服务端总数，筛选旧响应隔离，卸载不生成刷新计时器',async()=>{
 const old=deferred();let calls=0,timers=0;const page=mount('views/JobsView.vue',{get:async()=>++calls===1?old.promise:{items:[jobRow('new')],total:240,page:2,pageSize:20}},{session:contentSession(),window:{setTimeout(){timers++;return timers;},clearTimeout(){}}});page.state.changePage(2);await settle();assert.equal(page.state.total.value,240);assert.equal(page.state.pages.value,12);page.unmount();const before=timers;old.resolve({items:[],total:0,page:1,pageSize:20});await settle();assert.equal(timers,before);assert.equal(page.state.rows.value[0].id,'new');
});
test('任务页面：无写权限无法重试，预估失败不提交',async t=>{
 let writes=0;const session=contentSession();session.can=()=>false;const page=mount('views/JobsView.vue',{get:async url=>{if(url.endsWith('/retry-estimate'))throw new Error('预估故障');return {items:[],total:0,page:1,pageSize:20};},post:async()=>{writes++;}},{session});t.after(page.unmount);await page.state.openAction('retry',jobRow());assert.equal(page.state.actionOpen.value,false);session.can=()=>true;await page.state.openAction('retry',jobRow());page.state.reason.value='恢复后重试';page.state.confirmed.value=true;await page.state.submit();assert.equal(writes,0);assert.equal(page.state.estimateError.value,'预估故障');
});
test('任务重试：确认当前费用、重复提交拦截、原请求查询恢复',async t=>{
 let writes=0,payload,query;const pending=deferred();const page=mount('views/JobsView.vue',{get:async(url,params)=>{if(url.endsWith('/retry-estimate'))return jobEstimate();if(params?.requestKey){query=params;return {items:[jobRow('retry-created')],total:1,page:1,pageSize:20};}return {items:[],total:0,page:1,pageSize:20};},post:async(url,body)=>{writes++;payload=body;return pending.promise;}},{session:contentSession()});t.after(page.unmount);await page.state.openAction('retry',jobRow());page.state.reason.value='已修复上游';page.state.confirmed.value=true;const first=page.state.submit();await page.state.submit();assert.equal(writes,1);assert.equal(payload.expectedCost,12);pending.reject(new ApiError('未确认',503,1504));await first;await page.state.submit();assert.equal(writes,1);await page.state.inspect();assert.equal(query.requestKey,payload.requestKey);page.state.accept();assert.equal(page.state.needsCheck.value,false);
});
test('任务恢复：刷新后按管理员隔离的标识恢复查询，不重建任务',async t=>{
 let writes=0;const session={...contentSession(),admin:{id:'admin-test'}};const storage=new Map([['starpage.admin.pendingJob.admin-test',JSON.stringify({action:'retry',jobId:'old-test',requestKey:'retry-test-key-1234'})]]);const page=mount('views/JobsView.vue',{get:async()=>({items:[],total:0,page:1,pageSize:20}),post:async()=>{writes++;}},{session,window:{sessionStorage:{getItem:k=>storage.get(k),setItem:(k,v)=>storage.set(k,v),removeItem:k=>storage.delete(k)}}});t.after(page.unmount);await settle();assert.equal(page.state.needsCheck.value,true);assert.equal(page.state.requestKey.value,'retry-test-key-1234');assert.equal(writes,0);
});

test('计费金额：两位精度、非法小数拒绝、优惠时间本地往返一致',()=>{
 assert.equal(billingValues.cents('12.99'),1299);assert.equal(billingValues.money(100),'¥1.00');assert.throws(()=>billingValues.cents('12.999'));assert.throws(()=>billingValues.integer('1.2'));
 const iso='2026-11-12T00:15:00.000Z';assert.equal(billingValues.isoDate(billingValues.localDate(iso)),iso);assert.equal(billingValues.isoDate(''),null);
 assert.throws(()=>billingValues.parseVariants('A=10/5\na=20/10'));assert.equal(billingValues.parseVariants('model=10/5').model.points,10);
});
const billingRow=(id='order-test',extra={})=>({id,productName:'测试订单',userId:'owner-test',amountCents:1299,status:'paid',...extra});
test('计费分区：独立读取，失败不清空其他分区，筛选统计说明范围',async t=>{
 const requests=[];const page=mount('views/BillingView.vue',{get:async url=>{requests.push(url);if(url.endsWith('/invoices'))throw new Error('发票故障');return [billingRow(),billingRow('refunded',{status:'refunded',amountCents:100})];}},{session:contentSession()});t.after(page.unmount);await settle();assert.deepEqual(requests,['/api/admin/v1/orders']);assert.ok(page.state.summary.value.includes('¥12.99'));page.state.active.value='invoices';await settle();assert.equal(page.state.errors.invoices,'发票故障');assert.equal(page.state.lists.orders.length,2);
});
test('退款复核：同人禁止复核，提交包含打开时的阶段',async t=>{
 let payload,writes=0;const row=billingRow('order-test',{status:'refund_finance_approved',refundFirstApprovedById:'admin-test'});const session={...contentSession(),admin:{id:'admin-test'}};
 const page=mount('views/BillingView.vue',{get:async()=>[row],post:async(url,body)=>{writes++;payload=body;return {status:'refunded'};}},{session});t.after(page.unmount);await settle();page.state.open('refund-review',page.state.lists.orders[0]);page.state.form.action='approve';page.state.form.note='核验通过';page.state.confirmed.value=true;await page.state.submit();assert.equal(writes,0);session.admin.id='other-admin';page.state.confirmed.value=true;await page.state.submit();assert.equal(payload.expectedStatus,'refund_finance_approved');assert.equal(writes,1);assert.ok(page.state.message.value.includes('核对渠道资金'));
});
test('历史价格恢复：模型与分辨率覆盖完整恢复，追加条件版本',async t=>{
 let payload;const price={capability:'image',name:'图片',points:100,memberPoints:90,version:5,modelPrices:{model:{points:80,memberPoints:70}}};const page=mount('views/BillingView.vue',{get:async url=>url.endsWith('/pricing')?[price]:[],patch:async(url,body)=>{payload=body;return {}; }},{session:contentSession()});t.after(page.unmount);page.state.active.value='pricing';await settle();page.state.historyTarget.value=page.state.lists.pricing[0];page.state.restoreVersion({version:2,points:20,memberPoints:10,modelPrices:{old:{points:30,memberPoints:15}},resolutionPrices:{'2k':{points:40,memberPoints:25}}});page.state.confirmed.value=true;await page.state.submit();assert.equal(payload.modelPrices.old.points,30);assert.equal(payload.resolutionPrices['2k'].memberPoints,25);assert.equal(payload.expectedVersion,5);
});
test('优惠券：清除日期发 null，金额精确转换',async t=>{
 let payload;const coupon={id:'coupon-test',code:'COUPON',name:'优惠',kind:'fixed',value:1234,minAmountCents:2000,maxDiscountCents:0,totalQuota:3,perUserLimit:1,enabled:true,startsAt:'2026-11-12T00:00:00Z',endsAt:'2026-11-13T00:00:00Z'};
 const page=mount('views/BillingView.vue',{get:async url=>url.endsWith('/coupons')?[coupon]:[],patch:async(url,body)=>{payload=body;return {}; }},{session:contentSession()});t.after(page.unmount);page.state.active.value='coupons';await settle();page.state.open('edit',page.state.lists.coupons[0]);assert.equal(page.state.form.value,'12.34');page.state.form.startsAt='';page.state.form.endsAt='';page.state.confirmed.value=true;await page.state.submit();assert.equal(payload.startsAt,null);assert.equal(payload.endsAt,null);assert.equal(payload.value,1234);
});
test('计费写入：重复点击拦截，未知结果查询失败不可确认',async t=>{
 const pending=deferred();let writes=0,fail=false;const page=mount('views/BillingView.vue',{get:async()=>{if(fail)throw new Error('读取失败');return [billingRow()];},post:async()=>{writes++;return pending.promise;}},{session:contentSession()});t.after(page.unmount);await settle();page.state.open('refund',page.state.lists.orders[0]);page.state.form.reason='核验退款';page.state.confirmed.value=true;const first=page.state.submit();await page.state.submit();assert.equal(writes,1);assert.equal(page.guards.leave(),false);pending.reject(new ApiError('未确认',503,1504));await first;await page.state.submit();assert.equal(writes,1);fail=true;await page.state.inspect();page.state.accept();assert.equal(page.state.needsCheck.value,true);fail=false;await page.state.inspect();page.state.accept();assert.equal(page.state.needsCheck.value,false);
});
test('计费只读和价格历史旧响应隔离',async t=>{
 const old=deferred();const page=mount('views/BillingView.vue',{get:async(url,params)=>url.endsWith('/versions')?(params.capability==='old'?old.promise:[]):[]},{session:{...contentSession(),can:()=>false}});t.after(page.unmount);page.state.open('refund',{id:'x',name:'x',data:billingRow()});assert.equal(page.state.modalOpen.value,false);const first=page.state.openHistory({id:'old',name:'旧价格',data:{}});await page.state.openHistory({id:'new',name:'新价格',data:{}});old.resolve([{version:1}]);await first;assert.equal(page.state.history.value.length,0);
});

const adminCourse=()=>({course:{id:'course-test',title:'测试课程',schoolId:'',status:'draft',summary:'简介',coverUrl:'',grade:'三年级',category:'通识',level:'入门',teacherName:'测试老师',teacherTitle:'讲师',updatedAt:'2026-11-12T00:00:00Z',lessons:[{id:'lesson-one',title:'第一课',summary:'',content:'教学正文',durationMinutes:30,sort:1},{id:'lesson-two',title:'第二课',summary:'',content:'第二课正文',durationMinutes:20,sort:2}]},schoolName:''});
const courseApi=(extra={})=>({get:async url=>url.endsWith('/course-schools')?[]:url.endsWith('/learning-analytics')?{organizations:0,rows:[]}: [adminCourse()],...extra});
test('课程列表与学情独立失败，机构读取失败不会伪称无数据',async t=>{
 const page=mount('views/CoursesView.vue',courseApi({get:async url=>{if(url.endsWith('/learning-analytics'))throw new Error('统计故障');if(url.endsWith('/course-schools'))throw new Error('机构故障');return [adminCourse()];}}),{session:contentSession()});t.after(page.unmount);await settle();assert.equal(page.state.courses.value.length,1);assert.equal(page.state.learningError.value,'统计故障');assert.equal(page.state.schoolError.value,'机构故障');assert.equal(page.state.learning.value,null);
});
test('课程课时：空标题不能静默丢弃、排序保留 ID、保存带版本且防重复',async t=>{
 const pending=deferred();let writes=0,payload;const page=mount('views/CoursesView.vue',courseApi({patch:async(url,body)=>{writes++;payload=body;return pending.promise;}}),{session:contentSession()});t.after(page.unmount);await settle();page.state.openCourse(adminCourse());page.state.addLesson();page.state.confirmed.value=true;await page.state.saveCourse();assert.equal(writes,0);assert.ok(page.state.actionError.value.includes('标题'));
 page.state.removeLesson(2);page.state.moveLesson(1,-1);assert.equal(page.state.form.lessons[0].id,'lesson-two');page.state.form.lessons[0].videoUrl='https://media.example.invalid/lesson.mp4';page.state.confirmed.value=true;const save=page.state.saveCourse();await page.state.saveCourse();assert.equal(writes,1);assert.equal(payload.expectedUpdatedAt,adminCourse().course.updatedAt);assert.equal(payload.lessons[0].sort,1);assert.equal(page.guards.leave(),false);pending.resolve(adminCourse().course);await save;
});
test('课程版本冲突后只查询，查询失败不能确认完成',async t=>{
 let writes=0,failed=false;const page=mount('views/CoursesView.vue',courseApi({get:async url=>{if(failed&&url.includes('/courses'))throw new Error('查询故障');return url.endsWith('/courses')?[adminCourse()]:url.endsWith('/course-schools')?[]:{rows:[]};},patch:async()=>{writes++;throw new ApiError('课程已变化',409,1409);}}),{session:contentSession()});t.after(page.unmount);await settle();page.state.openCourse(adminCourse());page.state.form.title='修改标题';page.state.confirmed.value=true;await page.state.saveCourse();assert.equal(page.state.needsCheck.value,true);await page.state.saveCourse();assert.equal(writes,1);failed=true;await page.state.inspect();page.state.accept();assert.equal(page.state.needsCheck.value,true);failed=false;await page.state.inspect();page.state.accept();assert.equal(page.state.needsCheck.value,false);assert.equal(page.state.courseOpen.value,false);
});
test('课程状态只提交状态和版本，删除要求完整标题确认',async t=>{
 let payload,path,deletes=0;const page=mount('views/CoursesView.vue',courseApi({patch:async(url,body)=>{path=url;payload=body;return {};},delete:async()=>{deletes++;}}),{session:contentSession()});t.after(page.unmount);await settle();page.state.openAction('published',adminCourse().course);page.state.actionConfirmed.value=true;await page.state.executeAction();assert.ok(path.endsWith('/status'));assert.equal(Object.keys(payload).length,2);assert.equal(payload.status,'published');page.state.openAction('delete',adminCourse().course);page.state.actionConfirmed.value=true;await page.state.executeAction();assert.equal(deletes,0);
});
test('课程编辑未保存保护、只读操作和导出权限',async t=>{
 let exports=0;const session={...contentSession(),can:permission=>permission==='courses.read'};const page=mount('views/CoursesView.vue',courseApi(),{session,downloadFile:async()=>{exports++;}});t.after(page.unmount);await settle();page.state.openCourse(adminCourse());assert.equal(page.state.courseOpen.value,false);await page.state.exportLearning();assert.equal(exports,0);session.can=()=>true;page.state.openCourse(adminCourse());page.state.form.title='新标题';page.state.closeEditor();assert.equal(page.state.discardOpen.value,true);page.state.discard();assert.equal(page.state.courseOpen.value,false);await page.state.exportLearning();assert.equal(exports,1);
});
