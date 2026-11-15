const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');
const vue = require('vue');
const ts = require('typescript');
const {randomUUID} = require('node:crypto');

class ApiError extends Error {
  constructor(message,status,code){super(message);this.status=status;this.code=code;}
  get commitUnconfirmed(){return this.code===1504;}
}
const deferred=()=>{let resolve,reject;const promise=new Promise((a,b)=>{resolve=a;reject=b;});return{promise,resolve,reject};};
const work={id:'content-work',title:'原星页',status:'draft',updatedAt:'2026-01-01T00:00:00Z'};
function fixture(api,storage=new Map(),settings={}){
  const state={user:'content-author',generation:0};
  const exports={};
  vm.runInNewContext(ts.transpileModule(fs.readFileSync(path.join(__dirname,'../src/lib/content-operations.ts'),'utf8'),{compilerOptions:{module:ts.ModuleKind.CommonJS,target:ts.ScriptTarget.ES2022}}).outputText,{
    exports,require:name=>name==='vue'?vue:name==='@starpage/api-client'?{ApiError,createRequestKey:randomUUID,formatApiError:e=>e.message}:name==='./api'?{api}: {},
    sessionStorage:{getItem:k=>storage.get(k)||null,setItem:(k,v)=>storage.set(k,v),removeItem:k=>storage.delete(k)},
  });
  return{...exports.useContentOperations({userID:()=>state.user,generation:()=>state.generation,storageID:'content-test',...settings}),state,storage};
}
test('内容原请求：未知结果持久化标识，当前相同状态不能代替原结果，也不会自动重发',async()=>{
  let writes=0,queries=0,input,found=false;
  const actions=fixture({request:async(path,options)=>{writes++;input=options.body;throw new ApiError('原结果待核对',503,1504);},get:async()=>{queries++;return found?{requestKey:input.requestKey,operation:'delete_work',workId:work.id,changed:true,updatedAt:'2026-01-01T00:01:00Z'}:null;}});
  await actions.start({operation:'delete_work',path:`/api/v1/works/${work.id}`,method:'DELETE',workId:work.id,expectedUpdatedAt:work.updatedAt},{expectedUpdatedAt:work.updatedAt});
  assert.equal(writes,1);assert.equal(actions.blocked.value,true);
  const marker=JSON.parse([...actions.storage.values()][0]);assert.equal(marker.expectedUpdatedAt,work.updatedAt);assert.equal(marker.requestKey,input.requestKey);assert.equal(Object.hasOwn(marker,'body'),false);
  await actions.start({operation:'restore_work',path:'/api/v1/works/content-work/restore',method:'POST'});assert.equal(writes,1);
  await actions.inspect();assert.equal(actions.blocked.value,true);assert.equal(queries,1);
  found=true;await actions.inspect();assert.equal(actions.blocked.value,false);assert.equal(actions.result.value.operation,'delete_work');assert.equal(actions.storage.size,0);assert.equal(writes,1);
});
test('内容原请求：刷新只恢复标识并查询，错误目标或错误类型不能解锁',async()=>{
  let writes=0,original,wrong=true;
  const api={post:async(path,body)=>{writes++;original=body;throw new TypeError('连接中断');},get:async()=>({requestKey:original.requestKey,operation:wrong?'restore_work':'duplicate_work',workId:'copy-work',work:{...work,id:'copy-work'},changed:true,updatedAt:work.updatedAt})};
  const first=fixture(api);await first.start({operation:'duplicate_work',path:'/api/v1/works/content-work/duplicate',method:'POST',workId:work.id},{expectedUpdatedAt:work.updatedAt});
  const second=fixture(api,first.storage);second.restore();assert.equal(second.needsCheck.value,true);assert.equal(writes,1);
  await second.inspect();assert.equal(second.needsCheck.value,true);wrong=false;await second.inspect();assert.equal(second.result.value.work.id,'copy-work');assert.equal(writes,1);
});
test('内容原请求：账号世代变化隔离迟到回复，不写新账号状态',async()=>{
  const response=deferred();let confirms=0;
  const actions=fixture({patch:()=>response.promise},new Map(),{confirmed:()=>{confirms++;}});
  const sending=actions.start({operation:'patch_work',path:'/api/v1/works/content-work',method:'PATCH',workId:work.id},{title:'本次星页标题'});
  actions.state.user='another-author';actions.state.generation++;actions.restore();response.resolve({...work,title:'本次星页标题'});await sending;
  assert.equal(confirms,0);assert.equal(actions.pending.value,null);assert.equal(actions.result.value,null);assert.equal(actions.blocked.value,false);
});
test('内容原请求：确认后的读取失败保留原请求，重试只查询；冲突明确结束原写入',async()=>{
  let writes=0,reloadFails=true,key;
  const actions=fixture({patch:async(path,input)=>{writes++;key=input.requestKey;return work;},get:async()=>({requestKey:key,operation:'patch_work',workId:work.id,work,changed:true,updatedAt:work.updatedAt})},new Map(),{confirmed:async()=>{if(reloadFails)throw new Error('当前列表读取失败');}});
  await actions.start({operation:'patch_work',path:'/api/v1/works/content-work',method:'PATCH',workId:work.id},{tags:['测试']});assert.equal(actions.blocked.value,true);
  reloadFails=false;await actions.inspect();assert.equal(actions.blocked.value,false);assert.equal(writes,1);
  const conflicting=fixture({patch:async()=>{throw new ApiError('版本已变化',409,1409);}});
  await conflicting.start({operation:'patch_work',path:'/api/v1/works/content-work',method:'PATCH',workId:work.id},{title:'新标题'});assert.equal(conflicting.needsCheck.value,false);assert.equal(conflicting.failedStatus.value,409);assert.equal(conflicting.storage.size,0);
});
test('内容原请求：空创建响应保留核对，不把成功状态码当业务完成',async()=>{
  let writes=0,key;
  const actions=fixture({post:async(path,input)=>{writes++;key=input.requestKey;return{};},get:async()=>({requestKey:key,operation:'create_series',seriesId:'series-new',series:{id:'series-new',updatedAt:work.updatedAt},changed:true,updatedAt:work.updatedAt})});
  await actions.start({operation:'create_series',path:'/api/v1/series',method:'POST'},{title:'新系列'});assert.equal(actions.needsCheck.value,true);
  await actions.inspect();assert.equal(actions.result.value.series.id,'series-new');assert.equal(writes,1);
});
test('内容原请求：嵌套资源和角色标识与原目标不一致时保持核对',async()=>{
  let key,valid=false;
  const actions=fixture({request:async(path,input)=>{key=input.body.requestKey;throw new ApiError('结果未确认',503,1504);},get:async()=>({requestKey:key,operation:'delete_character',workId:work.id,characterId:valid?'character-original':'character-other',work:{...work,id:valid?work.id:'different-work'},changed:true,updatedAt:work.updatedAt})});
  await actions.start({operation:'delete_character',path:'/api/v1/works/content-work/characters/character-original',method:'DELETE',workId:work.id,characterId:'character-original'});
  await actions.inspect();assert.equal(actions.needsCheck.value,true);valid=true;await actions.inspect();assert.equal(actions.needsCheck.value,false);
});
