const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');
const vue = require('vue');
const { parse, compileScript } = require('vue/compiler-sfc');
const ts = require('typescript');

class ApiError extends Error { constructor(message,status,code){super(message);this.status=status;this.code=code;}get commitUnconfirmed(){return this.code===1504;} }
const settle=async()=>{await vue.nextTick();await new Promise(setImmediate);await vue.nextTick();};
const deferred=()=>{let resolve,reject;const promise=new Promise((a,b)=>{resolve=a;reject=b;});return {promise,resolve,reject};};
const plain=value=>JSON.parse(JSON.stringify(value));
const renderer=vue.createRenderer({createElement:()=>({}),createText:()=>({}),createComment:()=>({}),insert(){},remove(){},setText(){},setElementText(){},patchProp(){},parentNode:()=>null,nextSibling:()=>null});
function evaluate(source,requireModule,globals={}){const exports={};vm.runInNewContext(ts.transpileModule(source,{compilerOptions:{module:ts.ModuleKind.CommonJS,target:ts.ScriptTarget.ES2022}}).outputText,{exports,require:requireModule,console,...globals});return exports;}
const schema=evaluate(fs.readFileSync(path.join(__dirname,'../src/views/cms/schema.ts'),'utf8'),()=>{});
const values=evaluate(fs.readFileSync(path.join(__dirname,'../src/views/billing/values.ts'),'utf8'),()=>{});
const filename=path.join(__dirname,'../src/views/CmsView.vue');
const source=compileScript(parse(fs.readFileSync(filename,'utf8'),{filename}).descriptor,{id:filename}).content;
const article=(id='article-test',extra={})=>({id,title:'测试文章',type:'blog',slug:id,content:'<p>测试正文</p>',summary:'测试摘要',status:'draft',tags:[],updatedAt:'2026-01-01T00:00:00.000000001Z',...extra});
const row=data=>({id:data.id,name:data.title||data.name||data.question||data.id,data});
const apiFor=(overrides={})=>({get:async url=>url.endsWith('/cms/articles')?[article()]:[],post:async()=>({}),patch:async()=>({}),delete:async()=>({}),...overrides});
function mount(api=apiFor(),options={}){
  const originalAPI=api;if(!api.request)api={...api,request:(url,options)=>options.method==='DELETE'?originalAPI.delete(url,options.body):originalAPI[options.method.toLowerCase()](url,options.body)};
  const storage=options.storage||new Map(),guards={};
  const session=options.session||vue.reactive({admin:{id:'cms-admin-test'},signedIn:true,generation:0,permissions:['*'],can(permission){return this.permissions.includes('*')||this.permissions.includes(permission);}});
  const sessionStorage={getItem:key=>storage.get(key)||null,setItem:(key,value)=>storage.set(key,value),removeItem:key=>storage.delete(key)};
  const safeURL=(value,media=false)=>{if(!value||/[\\\s]/.test(value)||value.startsWith('//'))return false;try{const url=new URL(value,'https://api.example.invalid');return !url.username&&!url.password&&(['https:','http:'].includes(url.protocol)||!media&&url.protocol==='mailto:');}catch{return false;}};
  const modules={vue,'vue-router':{onBeforeRouteLeave:callback=>guards.leave=callback},'@starpage/api-client':{ApiError,createRequestKey:()=>require('node:crypto').randomUUID(),formatApiError:error=>error.message},'../lib/api':{api,API_BASE_URL:'https://api.example.invalid',SITE_BASE_URL:'https://site.example.invalid/'},'../stores/session':{useAdminSession:()=>session},'../lib/download':{downloadFile:options.downloadFile||async function(){}},'./billing/values':values,'./cms/schema':schema,'./cms/rich-text':{safeURL,cleanHTML:value=>value,previewHTML:value=>value}};
  modules['../lib/content-operations']=evaluate(fs.readFileSync(path.join(__dirname,'../src/lib/content-operations.ts'),'utf8'),name=>name==='./api'?{api}:modules[name],{sessionStorage});
  // HTML safety itself is verified in Chromium; these tests exercise the real Vue state and request boundaries.
  const exports=evaluate(source,name=>{if(modules[name])return modules[name];if(name.endsWith('.vue')||name.endsWith('.css'))return {};throw new Error(name);},{URL,sessionStorage,window:{location:{href:'https://admin.example.invalid/cms'},sessionStorage,addEventListener(){},removeEventListener(){}}});
  let state;const app=renderer.createApp({...exports.default,setup(props,context){state=exports.default.setup(props,context);return()=>null;}});app.mount({});
  return {state,session,storage,guards,unmount:()=>app.unmount()};
}

test('CMS 分区独立读取，文章故障不阻断活动，并保留可重试状态',async t=>{
  const calls=[];const page=mount(apiFor({get:async url=>{calls.push(url);if(url.endsWith('/cms/articles'))throw new ApiError('文章读取失败',503,1504);return [{id:'activity-test',title:'活动',status:'published'}];}}));t.after(page.unmount);await settle();
  assert.deepEqual(calls,['/api/admin/v1/cms/articles']);assert.equal(page.state.errors.articles,'文章读取失败');page.state.active.value='activities';await settle();assert.equal(page.state.rows.activities[0].id,'activity-test');assert.equal(page.state.errors.activities,'');assert.equal(page.state.errors.articles,'文章读取失败');
});

test('CMS 旧列表请求不能覆盖新加载或已提交后的记录',async t=>{
  const old=deferred();let reads=0;const page=mount(apiFor({get:async()=>++reads===1?old.promise:[article('fresh')]}));t.after(page.unmount);
  await page.state.load();page.state.open('edit',row(article('fresh')));page.state.form.title='修改后';page.state.confirmed.value=true;await page.state.save();old.resolve([article('stale')]);await settle();assert.equal(page.state.rows.articles[0].id,'fresh');assert.equal(page.state.modalOpen.value,false);
});

test('CMS 无读取权限不请求，只有系列权限时落到系列且不读取运营接口',async t=>{
  const calls=[];const session=vue.reactive({admin:{id:'read-test'},signedIn:true,permissions:[],can(permission){return this.permissions.includes(permission);}});
  const page=mount(apiFor({get:async url=>{calls.push(url);return [];}}),{session});t.after(page.unmount);await settle();assert.equal(calls.length,0);page.state.open('create');assert.equal(page.state.modalOpen.value,false);
  session.permissions=['works.read'];await settle();assert.equal(page.state.active.value,'series');assert.deepEqual(calls,['/api/admin/v1/series']);
});

test('CMS 字面 true/false 标题保持文字，只转换声明的布尔字段',async t=>{
  const writes=[];const page=mount(apiFor({post:async(url,body)=>writes.push({url,body})}));t.after(page.unmount);await settle();page.state.active.value='banners';await settle();page.state.open('create');page.state.form.title='true';page.state.form.subtitle='false';page.state.form.enabled='false';page.state.confirmed.value=true;await page.state.save();
  assert.equal(writes[0].body.title,'true');assert.equal(writes[0].body.subtitle,'false');assert.equal(writes[0].body.enabled,false);assert.equal(writes[0].body.sort,0);assert.equal(writes[0].url,'/api/admin/v1/banners');
});

test('CMS 文章完整提交十二标签，系列第九个标签明确阻止提交',async t=>{
  const writes=[];const page=mount(apiFor({patch:async(url,body)=>writes.push({url,body})}));t.after(page.unmount);await settle();
  page.state.open('edit',row(article()));page.state.form.tags=Array.from({length:12},(_,i)=>'主题-'+i).join('、');page.state.confirmed.value=true;await page.state.save();assert.equal(writes[0].body.tags.length,12);
  page.state.active.value='series';await settle();page.state.open('edit',row({id:'series-test',title:'测试系列',description:'说明',status:'draft',featured:false,sort:0,tags:[]}));page.state.form.tags=Array.from({length:9},(_,i)=>'系列-'+i).join('、');page.state.confirmed.value=true;await page.state.save();assert.equal(writes.length,1);assert.match(page.state.actionError.value,/8 个标签/);
});

test('CMS 运营提交审核允许未来排期，撤回取消排期，文章版本保留纳秒精度',async t=>{
  const writes=[];const session=vue.reactive({admin:{id:'operator-test'},signedIn:true,permissions:['cms.read','cms.write'],can(permission){return this.permissions.includes(permission);}});
  const page=mount(apiFor({patch:async(url,body)=>writes.push({url,body})}),{session});t.after(page.unmount);await settle();page.state.open('edit',row(article()));page.state.form.status='review';page.state.form.scheduledAt=values.localDate(new Date(Date.now()+86400000*2).toISOString());page.state.confirmed.value=true;await page.state.save();assert.ok(writes[0].body.scheduledAt);assert.equal(writes[0].body.expectedUpdatedAt,article().updatedAt);
  page.state.open('edit',row(article('scheduled',{status:'scheduled',scheduledAt:new Date(Date.now()+86400000*3).toISOString()})));assert.equal(page.state.form.status,'review');page.state.form.status='draft';page.state.confirmed.value=true;await page.state.save();assert.equal(writes[1].body.scheduledAt,null);
  page.state.open('review',row(article('review',{status:'review'})));assert.equal(page.state.modalOpen.value,false);
});

test('CMS 活动编辑保留未改动的完整时间，非法起止与容量拒绝提交',async t=>{
  let writes=0,body;const activity={id:'activity-test',title:'完整时间活动',startAt:'2027-02-01T09:30:19.123456789+08:00',endAt:'2027-02-01T12:40:28.123456789+08:00',status:'draft',capacity:0,featured:false,allowSubmissions:false};
  const page=mount(apiFor({patch:async(url,input)=>{writes++;body=input;}}));t.after(page.unmount);await settle();page.state.active.value='activities';await settle();page.state.open('edit',row(activity));page.state.confirmed.value=true;await page.state.save();assert.equal(body.startAt,activity.startAt);assert.equal(body.endAt,activity.endAt);
  page.state.open('edit',row(activity));page.state.form.endAt=values.localDate('2027-01-01T00:00:00Z');page.state.confirmed.value=true;await page.state.save();assert.equal(writes,1);assert.match(page.state.actionError.value,/结束时间/);page.state.form.endAt=values.localDate(activity.endAt);page.state.form.capacity='1.5';page.state.confirmed.value=true;await page.state.save();assert.equal(writes,1);
});

test('CMS 文章审核需要说明且携带原版本，输入变化撤销确认',async t=>{
  const writes=[];const page=mount(apiFor({post:async(url,body)=>writes.push({url,body})}));t.after(page.unmount);await settle();page.state.open('review',row(article('review',{status:'review'})));page.state.form.action='approve';page.state.confirmed.value=true;await page.state.save();assert.equal(writes.length,0);
  page.state.form.note='已核对正文';assert.equal(page.state.confirmed.value,false);page.state.confirmed.value=true;await page.state.save();assert.equal(writes[0].url,'/api/admin/v1/cms/articles/review/review');assert.equal(writes[0].body.expectedUpdatedAt,article().updatedAt);
});

test('CMS 标签推荐迟到不会改动新标签结果，并追加保留作品排序',async t=>{
  const old=deferred();const page=mount(apiFor({get:async url=>url.endsWith('/works')?[{id:'kept',title:'原作品'},{id:'new',title:'新作品'}]:url.endsWith('/tags')?[{id:'old-tag',name:'旧标签'},{id:'new-tag',name:'新标签'}]:url.includes('/old-tag/')?old.promise:url.includes('/new-tag/')?[{id:'new'},{id:'kept'}]:[]}));t.after(page.unmount);await settle();page.state.active.value='topics';await settle();page.state.open('edit',row({id:'topic-test',title:'专题',enabled:true,sort:0,workIds:['kept']}));await settle();
  page.state.tagID.value='old-tag';const earlier=page.state.suggest();page.state.tagID.value='new-tag';await page.state.suggest();old.resolve([{id:'stale'}]);await earlier;assert.deepEqual(plain(page.state.selectedWorks.value),['kept','new']);page.state.moveWork(1,-1);assert.deepEqual(plain(page.state.selectedWorks.value),['new','kept']);
});

test('CMS 关闭旧专题后目录不能污染新的编辑目标与作品编排',async t=>{
  const old=deferred();let calls=0;const page=mount(apiFor({get:async url=>url.endsWith('/works')?++calls===1?old.promise:[{id:'new-work',title:'新目录'}]:[]}));t.after(page.unmount);await settle();page.state.active.value='topics';await settle();page.state.open('edit',row({id:'first',title:'原专题',workIds:['old-work'],enabled:true,sort:0}));page.state.close();await settle();page.state.open('edit',row({id:'second',title:'新专题',workIds:['new-work'],enabled:true,sort:0}));await settle();old.resolve([{id:'stale'}]);await settle();assert.equal(page.state.target.value.id,'second');assert.equal(page.state.works.value[0].id,'new-work');assert.deepEqual(plain(page.state.selectedWorks.value),['new-work']);
});

test('CMS 写入前保存隔离 ID，重复点击与关闭受锁定，未知结果只查询后核对',async t=>{
  const write=deferred(),storage=new Map();let writes=0,failRead=false;const page=mount(apiFor({get:async()=>{if(failRead)throw new ApiError('核对失败',503,1504);return [article()];},patch:()=>{writes++;return write.promise;}}),{storage});t.after(page.unmount);await settle();page.state.open('edit',row(article()));page.state.form.title='敏感草稿不保存到存储';page.state.confirmed.value=true;const saving=page.state.save();await page.state.save();assert.equal(writes,1);const entry=JSON.parse(storage.values().next().value);assert.deepEqual(entry,{tab:'articles',recordId:'article-test',operation:'edit'});assert.equal(page.guards.leave(),false);page.state.close();assert.equal(page.state.modalOpen.value,true);
  write.reject(new ApiError('提交未确认',503,1504));await saving;assert.equal(page.state.needsCheck.value,true);await page.state.save();assert.equal(writes,1);failRead=true;await page.state.inspect();assert.equal(page.state.checked.value,false);page.state.accept();assert.equal(storage.size,1);failRead=false;await page.state.inspect();assert.equal(page.state.inspected.value[0].id,'article-test');page.state.accept();assert.equal(storage.size,0);assert.equal(page.state.needsCheck.value,false);
});

test('CMS 刷新只恢复同管理员的查询，创建结果没有 ID 时不存标题或自动重发',async t=>{
  const storage=new Map();let writes=0;const first=mount(apiFor({post:async()=>{writes++;throw new ApiError('提交未知',503,1504);}}),{storage});await settle();first.state.open('create');first.state.form.title='不能存储的草稿';first.state.confirmed.value=true;await first.state.save();assert.deepEqual(JSON.parse(storage.values().next().value),{tab:'articles',recordId:'',operation:'create'});first.unmount();
  const restored=mount(apiFor({post:async()=>writes++}),{storage});t.after(restored.unmount);await settle();assert.equal(restored.state.needsCheck.value,true);assert.equal(restored.state.form.title,undefined);assert.equal(restored.state.checked.value,false);assert.equal(writes,1);await restored.state.inspect();assert.equal(restored.state.inspected.value.length,1);
  const other=mount(apiFor(),{storage,session:{admin:{id:'other-admin'},signedIn:true,can:()=>true}});t.after(other.unmount);await settle();assert.equal(other.state.needsCheck.value,false);
});

test('CMS 删除需要完整名称，但不受旧记录无效编辑字段阻挡',async t=>{
  let writes=0;const page=mount(apiFor({delete:async()=>writes++}));t.after(page.unmount);await settle();page.state.active.value='tags';await settle();page.state.open('delete',row({id:'invalid-old-tag',name:'旧标签',color:'invalid',enabled:true,sort:0}));page.state.confirmed.value=true;await page.state.save();assert.equal(writes,0);page.state.deleteName.value='旧标签';await page.state.save();assert.equal(writes,1);
});

test('CMS 反馈下载使用实际 CSV 路由，按状态归档且权限和并发分开校验',async t=>{
  const calls=[],wait=deferred();const page=mount(apiFor(),{downloadFile:async(url,name)=>{calls.push([url,name]);if(calls.length===1)return wait.promise;}});t.after(page.unmount);await settle();page.state.active.value='feedback';await settle();const exporting=page.state.exportFeedback('csv');await page.state.exportFeedback('csv');assert.equal(calls.length,1);assert.equal(calls[0][0],'/api/admin/v1/export.csv?table=feedback');wait.reject(new Error('下载失败'));await exporting;assert.equal(page.state.downloadError.value,'下载失败');assert.equal(page.state.needsCheck.value,false);
  page.state.status.value='resolved';await page.state.exportFeedback('zip');assert.equal(calls[1][0],'/api/admin/v1/feedback/archive.zip?status=resolved');page.session.permissions=['cms.read'];await page.state.exportFeedback('csv');await page.state.exportFeedback('zip');assert.equal(calls.length,2);
});

test('CMS 名单忙碌阻止父级目标替换，权限撤销后的迟到结果不回填',async t=>{
  const old=deferred();const page=mount(apiFor({get:async()=>old.promise}));t.after(page.unmount);page.state.rosterBusy.value=true;page.state.openRoster(row({id:'new-activity'}),'signups');assert.equal(page.state.rosterActivity.value,null);assert.equal(page.guards.leave(),false);page.state.rosterOpen.value=true;page.state.closeRoster();assert.equal(page.state.rosterOpen.value,true);page.session.permissions=[];await settle();old.resolve([article('hidden')]);await settle();assert.equal(page.state.rows.articles.length,0);
});

test('CMS 反馈附件按 API 来源解析，非法地址不生成可点链接',async t=>{
  const page=mount(apiFor());t.after(page.unmount);await settle();page.state.active.value='feedback';await settle();page.state.open('detail',row({id:'feedback-test',userName:'测试提交人',content:'反馈正文',images:['/asset.png','javascript:alert(1)','//outside.invalid/file.png'],replies:[{body:'第一条',actorName:'测试运营'}]}));assert.equal(page.state.feedbackAttachments.value[0].url,'https://api.example.invalid/asset.png');assert.equal(page.state.feedbackAttachments.value[1].url,'');assert.equal(page.state.feedbackAttachments.value[2].url,'');page.state.attachmentErrors.value=['https://api.example.invalid/asset.png'];page.state.retryAttachment('https://api.example.invalid/asset.png');assert.equal(page.state.attachmentErrors.value.length,0);
});
