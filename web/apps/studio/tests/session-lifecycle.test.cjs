const test=require('node:test');
const assert=require('node:assert/strict');
const fs=require('node:fs');
const path=require('node:path');
const vm=require('node:vm');
const ts=require('typescript');
const pinia=require('pinia');
const {randomUUID}=require('node:crypto');
const pending=()=>{let resolve;const promise=new Promise(done=>{resolve=done;});return{promise,resolve};};
class ApiError extends Error{constructor(message,status,code){super(message);this.status=status;this.code=code;}}
const session=id=>({accessToken:randomUUID(),refreshToken:randomUUID(),user:{id,nickname:'隔离测试作者'},account:{balance:0}});

function store(api){
  pinia.setActivePinia(pinia.createPinia());const values=new Map();const exports={};
  const storage={getItem:key=>values.get(key)||null,setItem:(key,value)=>values.set(key,value),removeItem:key=>values.delete(key)};
  const code=ts.transpileModule(fs.readFileSync(path.join(__dirname,'../src/stores/session.ts'),'utf8'),{compilerOptions:{module:ts.ModuleKind.CommonJS,target:ts.ScriptTarget.ES2022}}).outputText;
  vm.runInNewContext(code,{exports,localStorage:storage,require:name=>name==='pinia'?pinia:name==='@starpage/api-client'?{ApiError}:{api:{resetMedia(){},...api},TOKEN_KEY:'isolated-access',REFRESH_KEY:'isolated-refresh'}});
  return{session:exports.useSessionStore(),values};
}

test('创作会话：迟到退出和资料不能清除或覆盖新登录',async()=>{
  const logout=pending(),profile=pending();const fixture=store({post:()=>logout.promise,get:()=>profile.promise});
  const first=session('first-user'),second=session('second-user');fixture.session.applySession(first);
  const oldProfile=fixture.session.hydrate(),oldLogout=fixture.session.logout();fixture.session.applySession(second);
  profile.resolve({user:first.user,account:first.account,stats:{}});logout.resolve({});await Promise.all([oldProfile,oldLogout]);
  assert.equal(fixture.session.user.id,second.user.id);assert.equal(fixture.session.signedIn,true);assert.equal(fixture.values.get('isolated-access'),second.accessToken);
});

test('创作会话：迟到登录不会替换当前账号或凭据',async()=>{
  const login=pending();const fixture=store({post:()=>login.promise});const first=session('first-user'),second=session('second-user');
  const old=fixture.session.login('isolated-account',randomUUID());fixture.session.applySession(second);login.resolve(first);
  await assert.rejects(old,error=>error.code===1504);assert.equal(fixture.session.user.id,second.user.id);assert.equal(fixture.values.get('isolated-refresh'),second.refreshToken);
});
