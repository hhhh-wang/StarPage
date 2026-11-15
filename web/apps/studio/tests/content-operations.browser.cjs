const test = require('node:test');
const assert = require('node:assert/strict');
const {openApp} = require('./browser-helper.cjs');
const {createFixtures} = require('./studio-fixtures.cjs');

test('作品构建：副本原请求刷新查询、空结果继续保护与系列新结果核对', {timeout:45000},async t=>{
  const fixtures=createFixtures();let originalKey,writes=0,found=false;
  const app=await openApp(t,async(request,url)=>{
    if(url.pathname==='/api/v1/works/work-1/duplicate'&&request.method()==='POST'){
      const input=request.postDataJSON();originalKey=input.requestKey;writes++;assert.match(originalKey,/^[a-f\d-]{36}$/);assert.equal(input.expectedUpdatedAt,fixtures.data.details['work-1'].work.updatedAt);
      return{status:503,code:1504,message:'副本创建结果尚未确认'};
    }
    if(url.pathname.startsWith('/api/v1/content-commands/'))return{data:found?{requestKey:originalKey,operation:'duplicate_work',workId:'copy-work',work:{...fixtures.data.details['work-1'].work,id:'copy-work',title:'星页副本'},changed:true,updatedAt:fixtures.data.details['work-1'].work.updatedAt}:null};
    return fixtures.handleAPI(request,url);
  });
  await fixtures.initialize(app.context);const{page}=app;
  await page.goto('http://starpage.test/works');
  const source=fixtures.data.details['work-1'].work;
  await page.getByRole('button',{name:source.title+'的更多操作',exact:true}).click();
  await page.getByRole('button',{name:'创建副本',exact:true}).click();
  let dialog=page.getByRole('dialog',{name:'内容操作核对',exact:true});await dialog.getByRole('button',{name:'查询原内容操作',exact:true}).waitFor();assert.equal(writes,1);
  const stored=await page.evaluate(()=>Object.entries(sessionStorage).filter(([key])=>key.startsWith('starpage.content-operation.works.')).map(([,value])=>JSON.parse(value)));
  assert.equal(stored.length,1);assert.equal(stored[0].requestKey,originalKey);assert.equal(Object.hasOwn(stored[0],'body'),false);
  await app.widths('/works original copy',dialog);await app.checkFonts(['.content-recovery p']);await app.capture('studio-work-original-command-mobile',false);
  await page.reload();dialog=page.getByRole('dialog',{name:'内容操作核对',exact:true});await dialog.getByRole('button',{name:'查询原内容操作',exact:true}).waitFor();assert.equal(writes,1);
  await dialog.getByRole('button',{name:'查询原内容操作',exact:true}).click();await dialog.getByText('暂未查到原操作结果，请继续查询；本页不会自动重新提交。',{exact:true}).waitFor();assert.equal(writes,1);
  found=true;await dialog.getByRole('button',{name:'查询原内容操作',exact:true}).click();await dialog.waitFor({state:'hidden'});
  assert.equal(writes,1);assert.equal(await page.evaluate(()=>Object.keys(sessionStorage).filter(key=>key.startsWith('starpage.content-operation.works.')).length),0);
  assert.deepEqual(fixtures.unexpected,[]);app.finish();
});
