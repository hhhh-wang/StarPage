const test=require('node:test');
const assert=require('node:assert/strict');
const fs=require('node:fs/promises');
const path=require('node:path');
const {randomUUID}=require('node:crypto');
const {chromium}=require('playwright-core');

async function executable(){
  const candidates=[process.env.STARPAGE_BROWSER_EXECUTABLE];
  if(process.platform==='win32')candidates.push(path.join(process.env.ProgramFiles||'C:/Program Files','Google/Chrome/Application/chrome.exe'),path.join(process.env['ProgramFiles(x86)']||'C:/Program Files (x86)','Microsoft/Edge/Application/msedge.exe'));
  else if(process.platform==='darwin')candidates.push('/Applications/Google Chrome.app/Contents/MacOS/Google Chrome');
  else candidates.push('/usr/bin/chromium','/usr/bin/chromium-browser','/usr/bin/google-chrome');
  for(const value of candidates.filter(Boolean))if(await fs.access(value).then(()=>true,()=>false))return value;
  throw new Error('未找到 Chromium/Chrome/Edge，请设置 STARPAGE_BROWSER_EXECUTABLE。');
}

test('CMS 全分区：排版字体、完整编辑、编排、反馈历史、导出与刷新核对',{timeout:60000},async t=>{
  const browser=await chromium.launch({executablePath:await executable(),headless:true});t.after(()=>browser.close());
  const context=await browser.newContext({viewport:{width:1440,height:1000},locale:'zh-CN'}),page=await context.newPage();page.setDefaultTimeout(7000);
  const dist=path.resolve(__dirname,'../dist'),errors=[],writes=[],measurements=[],fonts=[];
  page.on('pageerror',error=>errors.push(error.message));page.on('dialog',dialog=>dialog.accept());
  const stamp='2026-01-01T00:00:00.000000001Z';
  const data={
    articles:Array.from({length:25},(_,i)=>({id:'article-'+i,title:'运营文章 '+(i+1),type:'blog',slug:'article-'+i,status:i===1?'review':'draft',summary:'这是来自测试内容的文章摘要。',content:'<h2>文章正文</h2><p>星页运营正文与段落示例。</p>',tags:['科普'],updatedAt:stamp,createdAt:stamp})),
    activities:[{id:'activity-test',title:'活动与赛事测试',summary:'介绍、时间、报名与赛事规则',content:'活动正文',status:'published',capacity:20,signupCount:12,allowSubmissions:true,featured:true,level:'校级',kind:'竞赛',judgingCriteria:'核对提交的公开快照后评分',startAt:'2027-01-01T09:10:13.123456789+08:00',endAt:'2027-01-01T15:20:24.123456789+08:00'}],
    series:[{id:'series-test',title:'星页科普系列',description:'系列简介',tags:['科普'],status:'published',featured:true,sort:3,updatedAt:stamp}],
    topics:[{id:'topic-test',title:'星页专题',description:'按作品顺序展示专题',enabled:true,sort:2,workIds:['work-one'],updatedAt:stamp}],
    tags:[{id:'tag-test',name:'科普',category:'主题',color:'#6D4C91',sort:1,enabled:true,usageCount:12,updatedAt:stamp}],
    banners:[{id:'banner-test',title:'首页运营内容',subtitle:'活动推荐与创作入口',placement:'home-hero',imageUrl:'/fixture-cover.svg',link:'/activities',sort:1,enabled:true}],
    notices:[{id:'notice-test',title:'运营公告',body:'来自后台配置的公告正文',level:'info',link:'/blog'}],
    faqs:[{id:'faq-test',category:'会员',question:'如何查看权益？',answer:'查看会员页面中的实际权益。',sort:1}],
    feedback:[{id:'feedback-test',userName:'测试提交人',content:'希望查看反馈处理记录。',contact:'',images:['/fixture-cover.svg','javascript:alert(1)'],status:'resolved',reply:'后续说明',replies:[{body:'首次回复',actorName:'测试运营一',createdAt:stamp},{body:'后续说明',actorName:'测试运营二',createdAt:stamp}],updatedAt:stamp,createdAt:stamp}],
  };
  const paths={articles:'/cms/articles',activities:'/activities',series:'/series',topics:'/topics',tags:'/tags',banners:'/banners',notices:'/notices',faqs:'/faqs',feedback:'/feedback'};
  const labels={articles:'文章与更新',activities:'活动与赛事',series:'系列',topics:'专题',tags:'标签体系',banners:'Banner',notices:'公告',faqs:'FAQ',feedback:'用户反馈'};
  const scenario={permissions:['*'],unknown:false,archiveError:false,catalogError:false};
  await context.route('**/*',async route=>{
    const request=route.request(),url=new URL(request.url()),pathname=url.pathname;
    if(url.origin!=='http://starpage.test')return route.abort();
    if(pathname==='/fixture-cover.svg')return route.fulfill({contentType:'image/svg+xml',body:'<svg xmlns="http://www.w3.org/2000/svg" width="600" height="450"><rect width="600" height="450" fill="#eee5f7"/><circle cx="300" cy="220" r="130" fill="#9675bc"/></svg>'});
    if(pathname.startsWith('/api/')){
      if(pathname==='/api/admin/v1/export.csv')return route.fulfill({contentType:'text/csv',body:'ID,内容\nfeedback-test,测试反馈\n'});
      if(pathname==='/api/admin/v1/feedback/archive.zip')return scenario.archiveError?route.fulfill({status:500,contentType:'application/json',body:JSON.stringify({code:1500,message:'反馈附件读取失败',requestId:'cms-archive-test'})}):route.fulfill({contentType:'application/zip',body:Buffer.from('504b05060000000000000000000000000000000000000000','hex')});
      let result,status=200;
      if(pathname==='/api/admin/v1/auth/me')result={id:'cms-browser-admin',displayName:'测试运营',role:'operator',permissions:scenario.permissions};
      else if(pathname==='/api/v1/public/config')result={environment:'test'};
      else if(pathname==='/api/admin/v1/works'){if(scenario.catalogError)status=503;result=[{id:'work-one',title:'星页作品一',ownerName:'测试作者',status:'published'},{id:'work-two',title:'星页作品二',ownerName:'测试作者',status:'published'}];}
      else if(pathname==='/api/admin/v1/tags/tag-test/suggested-works')result=[{id:'work-two'},{id:'work-one'}];
      else{
        const tab=Object.keys(paths).find(key=>pathname==='/api/admin/v1'+paths[key]||pathname.startsWith('/api/admin/v1'+paths[key]+'/'));
        if(!tab){status=404;result={};}
        else if(request.method()==='GET')result=tab==='series'?data.series.map(series=>({series,published:8,drafts:2})):data[tab];
        else{
          const body=request.postDataJSON()||{},id=pathname.slice(('/api/admin/v1'+paths[tab]).length).split('/')[1],index=data[tab].findIndex(row=>row.id===id);writes.push({tab,path:pathname,method:request.method(),body});
          if(request.method()==='DELETE'){data[tab]=data[tab].filter(row=>row.id!==id);result={deleted:true};}
          else if(tab==='feedback'&&pathname.endsWith('/reply')){result={...data.feedback[index],status:'resolved',reply:body.reply,replies:[...data.feedback[index].replies,{body:body.reply,actorName:'当前测试运营',createdAt:'2026-01-02T00:00:00Z'}],updatedAt:'2026-01-02T00:00:00Z'};data.feedback[index]=result;}
          else{result={...(index<0?{}:data[tab][index]),...body,id:index<0?'created-'+tab:id,updatedAt:'2026-01-02T00:00:00Z'};if(index<0)data[tab].push(result);else data[tab][index]=result;}
          if(scenario.unknown)status=503;
        }
      }
      return route.fulfill({status,contentType:'application/json',body:JSON.stringify(status===200?{code:0,data:result,message:'ok',requestId:'cms-console-browser'}:{code:status===503?1504:1004,message:'CMS 测试请求结果未确认',requestId:'cms-console-browser'})});
    }
    const asset=path.resolve(dist,pathname.startsWith('/assets/')?pathname.slice(1):'index.html');if(!asset.startsWith(dist+path.sep))return route.abort();
    return route.fulfill({body:await fs.readFile(asset),contentType:asset.endsWith('.js')?'text/javascript':asset.endsWith('.css')?'text/css':'text/html'});
  });
  await context.addInitScript(token=>{if(window.top===window&&location.origin==='http://starpage.test')localStorage.setItem('starpage.admin.accessToken',token);},randomUUID());
  await page.goto('http://starpage.test/cms');await page.getByRole('button',{name:'编辑内容',exact:true}).first().waitFor();
  const widths=async(tab,state)=>{for(const width of [1440,1024,768,390]){await page.setViewportSize({width,height:1000});const scrollWidth=await page.evaluate(()=>document.documentElement.scrollWidth);assert.equal(scrollWidth,width,`${tab}/${state} 在 ${width}px 溢出`);measurements.push({tab,state,width,scrollWidth});}};
  const screenshot=async name=>{if(!process.env.STARPAGE_BROWSER_OUTPUT)return;await fs.mkdir(process.env.STARPAGE_BROWSER_OUTPUT,{recursive:true});await page.screenshot({path:path.join(process.env.STARPAGE_BROWSER_OUTPUT,name+'.png')});};
  const cdp=await context.newCDPSession(page);await cdp.send('DOM.enable');await cdp.send('CSS.enable');const doc=await cdp.send('DOM.getDocument');
  for(const selector of ['.admin-page-head h2','.console-filters span']){const {nodeId}=await cdp.send('DOM.querySelector',{nodeId:doc.root.nodeId,selector});const result=await cdp.send('CSS.getPlatformFontsForNode',{nodeId});fonts.push({selector,families:result.fonts.map(font=>font.familyName)});if(process.platform==='win32')assert.ok(result.fonts.some(font=>font.familyName==='Microsoft YaHei'));}
  await cdp.detach();assert.match(await page.locator('.console-filters span').evaluate(el=>getComputedStyle(el).fontVariantNumeric),/lining-nums.*tabular-nums/);assert.equal(await page.evaluate(()=>document.body.innerText.includes('绘本')),false);
  const switchTab=async tab=>{await page.getByRole('navigation',{name:'CMS 分区'}).getByRole('button',{name:labels[tab],exact:true}).click();await page.getByRole('button',{name:'查看详情',exact:true}).first().waitFor();};
  for(const tab of Object.keys(paths)){
    if(tab!=='articles')await switchTab(tab);await widths(tab,'list');await page.setViewportSize({width:1440,height:1000});
    if(tab==='feedback'){
      await page.getByRole('button',{name:'查看详情',exact:true}).click();const detail=page.getByRole('dialog',{name:'查看用户反馈',exact:true});await detail.locator('.cms-history').getByText('后续说明',{exact:true}).waitFor();assert.equal(await detail.getByText('附件地址无效。',{exact:true}).count(),1);await widths(tab,'detail');await detail.getByRole('button',{name:'关闭',exact:true}).click();
      await page.getByRole('button',{name:'回复',exact:true}).click();const reply=page.getByRole('dialog',{name:'回复用户反馈',exact:true});await reply.getByLabel('本次回复',{exact:true}).fill('本次已核对并回复');await reply.getByRole('checkbox').check();await reply.getByRole('button',{name:'确认提交',exact:true}).click();await reply.waitFor({state:'hidden'});
    }else{
      await page.getByRole('button',{name:'编辑内容',exact:true}).first().click();const dialog=page.getByRole('dialog',{name:'编辑'+labels[tab],exact:true});await widths(tab,'editor');await page.setViewportSize({width:1440,height:1000});
      if(tab==='banners'){await dialog.getByLabel('运营位标题',{exact:true}).fill('true');await dialog.getByLabel('副标题',{exact:true}).fill('false');await dialog.getByLabel('启用运营位',{exact:true}).selectOption('false');}
      if(tab==='activities')await dialog.getByLabel('活动名额（0 为不限）',{exact:true}).fill('25');
      if(tab==='topics'){
        await dialog.getByRole('combobox',{name:'推荐标签',exact:true}).selectOption('tag-test');await dialog.getByRole('button',{name:'追加标签推荐',exact:true}).click();await dialog.locator('.cms-work-order li').nth(1).waitFor();await dialog.locator('.cms-work-order li').nth(1).getByRole('button',{name:'上移',exact:true}).click();assert.match(await dialog.locator('.cms-work-order li').first().innerText(),/星页作品二/);
      }
      await dialog.getByRole('checkbox',{name:'已核对内容、状态及操作影响，确认提交。',exact:true}).check();await dialog.getByRole('button',{name:'确认提交',exact:true}).click();await dialog.waitFor({state:'hidden'});
    }
  }
  assert.equal(writes.filter(row=>row.tab==='banners')[0].body.title,'true');assert.equal(writes.filter(row=>row.tab==='banners')[0].body.subtitle,'false');assert.equal(writes.filter(row=>row.tab==='banners')[0].body.enabled,false);
  assert.deepEqual(writes.find(row=>row.tab==='topics').body.workIds,['work-two','work-one']);assert.equal(writes.find(row=>row.tab==='articles').body.expectedUpdatedAt,stamp);assert.equal(writes.find(row=>row.tab==='activities').body.startAt,'2027-01-01T09:10:13.123456789+08:00');assert.equal(writes.find(row=>row.tab==='activities').body.capacity,25);
  await page.setViewportSize({width:1440,height:1000});await screenshot('admin-cms-feedback-desktop');
  const [csv]=await Promise.all([page.waitForEvent('download'),page.getByRole('button',{name:'导出全部反馈 CSV',exact:true}).click()]);assert.equal(csv.suggestedFilename(),'starpage-feedback.csv');
  scenario.archiveError=true;await page.getByRole('button',{name:'下载当前状态反馈归档',exact:true}).click();await page.getByRole('button',{name:'重试下载',exact:true}).waitFor();scenario.archiveError=false;const [zip]=await Promise.all([page.waitForEvent('download'),page.getByRole('button',{name:'重试下载',exact:true}).click()]);assert.equal(zip.suggestedFilename(),'starpage-feedback.zip');
  // 模拟服务器已保存而响应丢失，刷新只能恢复目标 ID 和查询入口。
  scenario.unknown=true;await page.getByRole('button',{name:'回复',exact:true}).click();const reply=page.getByRole('dialog',{name:'回复用户反馈',exact:true});await reply.getByLabel('本次回复',{exact:true}).fill('未知结果的最新回复');await reply.getByRole('checkbox').check();await reply.getByRole('button',{name:'确认提交',exact:true}).click();await page.getByRole('button',{name:'读取服务器最新内容',exact:true}).waitFor();
  const stored=await page.evaluate(()=>JSON.parse(sessionStorage.getItem('starpage.admin.pendingCms.cms-browser-admin')));assert.deepEqual(stored,{tab:'feedback',recordId:'feedback-test',operation:'reply'});const count=writes.length;
  await page.reload();await page.getByRole('button',{name:'读取服务器最新内容',exact:true}).click();await page.getByText('未知结果的最新回复',{exact:true}).waitFor();assert.equal(writes.length,count);await page.getByRole('button',{name:'已核对，关闭本次操作',exact:true}).click();assert.equal(await page.evaluate(()=>sessionStorage.getItem('starpage.admin.pendingCms.cms-browser-admin')),null);
  scenario.unknown=false;await switchTab('topics');scenario.catalogError=true;await page.getByRole('button',{name:'编辑内容',exact:true}).click();const topic=page.getByRole('dialog',{name:'编辑专题',exact:true});await topic.getByRole('button',{name:'重试作品目录',exact:true}).waitFor();assert.equal(await topic.locator('.cms-work-order li').count(),2);scenario.catalogError=false;await topic.getByRole('button',{name:'重试作品目录',exact:true}).click();await topic.getByRole('button',{name:'重试作品目录',exact:true}).waitFor({state:'hidden'});await topic.getByRole('button',{name:'关闭',exact:true}).click();
  await switchTab('articles');await page.setViewportSize({width:390,height:1000});await screenshot('admin-cms-articles-mobile');
  await page.getByRole('button',{name:'运营文章 1',exact:true}).click();const mobileDetail=page.getByRole('dialog',{name:'查看文章与更新',exact:true});await mobileDetail.waitFor();await mobileDetail.getByRole('button',{name:'关闭',exact:true}).click();
  scenario.permissions=['cms.read'];await page.reload();await page.getByRole('button',{name:'查看详情',exact:true}).first().waitFor();assert.equal(await page.getByRole('button',{name:'编辑内容',exact:true}).count(),0);assert.equal(await page.getByRole('button',{name:'新建文章与更新',exact:true}).count(),0);
  assert.deepEqual(errors,[]);console.log(JSON.stringify({cmsWidthChecks:measurements.length,uniqueTabWidths:36,fonts,writeFlows:writes.length,runtimeErrors:errors}));
});
