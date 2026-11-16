<script setup lang="ts">
import {computed,onBeforeUnmount,onMounted,reactive,ref,watch} from 'vue';
import {onBeforeRouteLeave} from 'vue-router';
import {ApiError,formatApiError} from '@starpage/api-client';
import AdminModal from '../components/AdminModal.vue';
import CmsRichEditor from '../components/CmsRichEditor.vue';
import ActivityRoster from './cms/ActivityRoster.vue';
import ContentRecovery from '../components/ContentRecovery.vue';
import {useAdminContentOperations,type AdminContentReceipt} from '../lib/content-operations';
import {api,API_BASE_URL,SITE_BASE_URL} from '../lib/api';
import {downloadFile} from '../lib/download';
import {useAdminSession} from '../stores/session';
import {localDate,isoDate,date,integer} from './billing/values';
import {tabs,fields,label,normalize,type Tab,type Row,type Data,type Field} from './cms/schema';
import {safeURL,cleanHTML,previewHTML} from './cms/rich-text';
import './cms/console.css';

type Mode='create'|'edit'|'detail'|'delete'|'review'|'reply'|'feedback-status';
type Pending={tab:Tab;recordId:string;operation:Exclude<Mode,'detail'>};
const session=useAdminSession();
const active=ref<Tab>('articles'),query=ref(''),status=ref('all'),page=ref(1),message=ref('');
const rows=reactive<Record<Tab,Row[]>>({articles:[],activities:[],series:[],topics:[],tags:[],banners:[],notices:[],faqs:[],feedback:[]});
const loading=reactive<Record<string,boolean>>({}),errors=reactive<Record<string,string>>({}),loaded=reactive<Record<string,boolean>>({});
const modalOpen=ref(false),mode=ref<Mode>('detail'),source=ref<Tab>('articles'),target=ref<Row|null>(null);
const form=reactive<Record<string,string>>({}),content=ref(''),selectedWorks=ref<string[]>([]),original=ref('');
const saving=ref(false),checking=ref(false),needsCheck=ref(false),checked=ref(false),actionError=ref('');
const confirmed=ref(false),deleteName=ref(''),discardOpen=ref(false),pending=ref<Pending|null>(null);
const inspected=ref<Row[]>([]),inspectionQuery=ref('');
const works=ref<Data[]>([]),topicTags=ref<Data[]>([]),workQuery=ref(''),tagID=ref('');
const catalogLoading=ref(false),catalogError=ref(''),suggesting=ref(false),suggestionError=ref('');
const rosterOpen=ref(false),rosterBusy=ref(false),rosterActivity=ref<Data|null>(null),rosterKind=ref<'signups'|'submissions'>('signups');
const downloading=ref(false),downloadError=ref(''),downloadKind=ref<'zip'|'csv'>('zip');
const previewVersion=ref(0),attachmentErrors=ref<string[]>([]),attachmentVersion=ref(0),coverErrors=ref<string[]>([]);
const seriesEditing=ref(false),seriesOriginal=ref<AdminContentReceipt|null>(null),seriesCurrent=ref<Row|null>(null);
let disposed=false,catalogVersion=0,suggestionVersion=0,editorVersion=0;
const seriesAction=useAdminContentOperations({adminID:()=>session.admin?.id,generation:()=>session.generation,storageID:'cms-series',canWrite:()=>session.signedIn!==false&&session.can('works.write'),confirmed:refreshSeriesAfter});
const versions:Record<string,number>={};
const availableTabs=computed(()=>tabs.filter(tab=>session.can(tab.read)));
const currentTab=computed(()=>tabs.find(tab=>tab.key===active.value)!);
const sourceTab=computed(()=>tabs.find(tab=>tab.key===source.value)!);
const busy=computed(()=>saving.value||checking.value||rosterBusy.value||seriesAction.submitting.value||seriesAction.checking.value);
const locked=computed(()=>busy.value||needsCheck.value||seriesAction.blocked.value);
const seriesInputLocked=computed(()=>busy.value||needsCheck.value||seriesAction.needsCheck.value&&!seriesEditing.value);
const seriesRecoveryOpen=computed(()=>seriesAction.needsCheck.value&&!seriesEditing.value&&!needsCheck.value);
const stateOptions=computed(()=>{
  if(['topics','tags','banners'].includes(active.value))return [{value:'enabled',label:'启用'},{value:'disabled',label:'停用'}];
  if(active.value==='feedback')return ['pending','processing','resolved','rejected'].map(value=>({value,label:label(value)}));
  return fields[active.value].find(field=>field.key==='status')?.options||[];
});
const filtered=computed(()=>rows[active.value].filter(row=>`${row.name} ${row.id} ${summary(row)}`.toLowerCase().includes(query.value.toLowerCase().trim())&&(
  status.value==='all'||row.data.status===status.value||status.value==='enabled'&&row.data.enabled===true||status.value==='disabled'&&row.data.enabled===false)));
const pages=computed(()=>Math.max(1,Math.ceil(filtered.value.length/20)));
const visible=computed(()=>filtered.value.slice((page.value-1)*20,page.value*20));
const snapshot=computed(()=>JSON.stringify({form,content:content.value,selectedWorks:selectedWorks.value}));
const dirty=computed(()=>mode.value!=='detail'&&snapshot.value!==original.value);
const modalTitle=computed(()=>needsCheck.value?`核对${sourceTab.value.label}操作结果`:mode.value==='review'?'文章审核':mode.value==='reply'?'回复用户反馈':mode.value==='feedback-status'?'变更反馈状态':`${mode.value==='create'?'新建':mode.value==='edit'?'编辑':mode.value==='delete'?'删除':'查看'}${sourceTab.value.label}`);
const editorFields=computed<Field[]>(()=>mode.value==='review'?[{key:'action',label:'审核决定',type:'select',options:[{value:'',label:'请选择'},{value:'approve',label:'通过'},{value:'reject',label:'驳回'}]},{key:'note',label:'审核说明',required:true,type:'textarea',max:200}]:mode.value==='reply'?[{key:'reply',label:'本次回复',required:true,type:'textarea',max:2000}]:mode.value==='feedback-status'?[{key:'status',label:'处理状态',type:'select',options:['pending','processing','resolved','rejected'].map(value=>({value,label:label(value)}))}]:fields[source.value]);
const availableWorks=computed(()=>works.value.filter(row=>`${row.title} ${row.ownerName} ${row.id}`.toLowerCase().includes(workQuery.value.trim().toLowerCase())));
const inspectionRows=computed(()=>inspected.value.filter(row=>`${row.name} ${row.id}`.toLowerCase().includes(inspectionQuery.value.trim().toLowerCase())));
const mediaBase=(()=>{const pageURL=window.location?.href||'https://admin.example.invalid/';try{const url=new URL(API_BASE_URL||'/',pageURL);if(['http:','https:'].includes(url.protocol)&&!url.username&&!url.password)return url.href;}catch{}return new URL('/',pageURL).href;})();
const feedbackAttachments=computed(()=>(Array.isArray(target.value?.data.images)?target.value!.data.images:[]).map((url:unknown,index:number)=>({index,url:assetURL(url)})));

function identity(){return `${session.admin?.id||''}:${session.generation||0}`;}
function canRead(tab:Tab){return session.signedIn!==false&&session.can(tabs.find(item=>item.key===tab)!.read);}
function writePermission(){return mode.value==='review'?'cms.review':sourceTab.value.write;}
function recoveryKey(){return session.admin?.id?`starpage.admin.pendingCms.${session.admin.id}`:'';}
function persistPending(value:Pending|null){
  const key=recoveryKey();if(!key)return;
  try{if(value)sessionStorage.setItem(key,JSON.stringify(value));else sessionStorage.removeItem(key);}catch{}
}
function restorePending(){
  const key=recoveryKey();if(!key)return;
  try{
    const value=JSON.parse(sessionStorage.getItem(key)||'null');
    if(!value||!tabs.some(tab=>tab.key===value.tab)||typeof value.recordId!=='string'||value.recordId.length>200||!['create','edit','delete','review','reply','feedback-status'].includes(value.operation))return;
    pending.value={tab:value.tab,recordId:value.recordId,operation:value.operation};source.value=value.tab;mode.value=value.operation;
    needsCheck.value=true;modalOpen.value=true;checked.value=false;target.value=null;original.value=snapshot.value;
    actionError.value='上次操作结果未确认，请读取该分区的服务器记录并核对；本页不会自动重发操作。';
  }catch{}
}
function options(field:Field){return field.key==='status'&&source.value==='articles'&&!session.can('cms.review')?(field.options||[]).filter(option=>['draft','review'].includes(option.value)):field.options||[];}
async function fetchRows(tab:Tab){return normalize(tab,await api.get<Data[]>('/api/admin/v1'+tabs.find(value=>value.key===tab)!.path));}
async function load(tab=active.value){
  if(disposed||!canRead(tab)||saving.value||checking.value)return;
  const version=versions[tab]=(versions[tab]||0)+1,account=identity();loading[tab]=true;errors[tab]='';
  try{const data=await fetchRows(tab);if(!disposed&&versions[tab]===version&&identity()===account&&canRead(tab)){rows[tab]=data;loaded[tab]=true;coverErrors.value=[];if(active.value===tab)page.value=Math.min(page.value,pages.value);}}
  catch(failure){if(!disposed&&versions[tab]===version&&identity()===account&&canRead(tab))errors[tab]=formatApiError(failure);}
  finally{if(versions[tab]===version)loading[tab]=false;}
}
function invalidateCatalog(){catalogVersion++;suggestionVersion++;catalogLoading.value=false;suggesting.value=false;}
function resetForm(row?:Row){
  for(const key of Object.keys(form))delete form[key];const data=row?.data||{};
  for(const field of editorFields.value)form[field.key]=String(data[field.key]??(field.type==='number'?0:field.boolean?field.key==='enabled':field.type==='select'?field.options?.[0]?.value||'':''));
  if(Array.isArray(data.tags))form.tags=data.tags.join('、');
  if(source.value==='articles'){form.scheduledAt=localDate(data.scheduledAt);if(!row)form.status='draft';if(!session.can('cms.review')&&!['draft','review'].includes(form.status))form.status='review';}
  if(source.value==='activities'){form.startAt=localDate(data.startAt);form.endAt=localDate(data.endAt);}
  if(source.value==='tags'&&!row){form.color='#6D4C91';form.category='主题';}
  content.value=String(data.content||'');selectedWorks.value=[...(Array.isArray(data.workIds)?data.workIds:[])];
  if(mode.value==='review'){form.action='';form.note='';}if(mode.value==='reply')form.reply='';
  original.value=snapshot.value;
}
function open(nextMode:Mode,row?:Row){
  if(busy.value||rosterOpen.value)return;if(needsCheck.value){modalOpen.value=true;return;}
  if(!canRead(active.value)||nextMode!=='detail'&&!session.can(nextMode==='review'?'cms.review':currentTab.value.write)||modalOpen.value&&dirty.value)return;
  invalidateCatalog();editorVersion++;source.value=active.value;mode.value=nextMode;
  target.value=row?{...row,data:JSON.parse(JSON.stringify(row.data))}:null;resetForm(row);
  confirmed.value=false;deleteName.value='';actionError.value='';checked.value=false;inspected.value=[];inspectionQuery.value='';
  previewVersion.value++;attachmentErrors.value=[];modalOpen.value=true;
  if(source.value==='topics'&&['create','edit'].includes(nextMode)){workQuery.value='';tagID.value='';works.value=[];topicTags.value=[];suggestionError.value='';void loadTopicCatalog();}
}
function close(){if(busy.value)return;if(seriesAction.needsCheck.value){seriesEditing.value=false;return;}if(dirty.value&&!needsCheck.value){discardOpen.value=true;return;}modalOpen.value=false;}
function discard(){if(locked.value)return;discardOpen.value=false;modalOpen.value=false;original.value=snapshot.value;}
async function loadTopicCatalog(){
  if(locked.value||!modalOpen.value||source.value!=='topics')return;
  if(!session.can('works.read')||!session.can('cms.read')){catalogError.value='需要作品与内容读取权限才能编排专题。';return;}
  const version=++catalogVersion,editor=editorVersion,account=identity();catalogLoading.value=true;catalogError.value='';
  const results=await Promise.allSettled([api.get<Data[]>('/api/admin/v1/works'),api.get<Data[]>('/api/admin/v1/tags')]);
  if(version===catalogVersion)catalogLoading.value=false;
  if(disposed||version!==catalogVersion||editor!==editorVersion||!modalOpen.value||source.value!=='topics'||identity()!==account||!session.can('works.read')||!session.can('cms.read'))return;
  for(const [index,result]of results.entries()){if(result.status==='fulfilled'){if(index===0)works.value=result.value;else topicTags.value=result.value.filter(tag=>tag.enabled===true);}else catalogError.value=formatApiError(result.reason);}
  catalogLoading.value=false;
}
function toggleWork(id:string){
  if(locked.value)return;
  if(selectedWorks.value.includes(id))selectedWorks.value=selectedWorks.value.filter(value=>value!==id);
  else if(selectedWorks.value.length<100)selectedWorks.value=[...selectedWorks.value,id];
  else suggestionError.value='一个专题最多选择 100 个作品。';
}
function moveWork(index:number,offset:number){if(locked.value||index+offset<0||index+offset>=selectedWorks.value.length)return;const items=[...selectedWorks.value],[item]=items.splice(index,1);items.splice(index+offset,0,item);selectedWorks.value=items;}
async function suggest(){
  if(!tagID.value||suggesting.value||locked.value||catalogLoading.value||catalogError.value||!modalOpen.value||source.value!=='topics'||!session.can('cms.read'))return;
  const version=++suggestionVersion,editor=editorVersion,tag=tagID.value,account=identity();suggesting.value=true;suggestionError.value='';
  try{const data=await api.get<Data[]>(`/api/admin/v1/tags/${encodeURIComponent(tag)}/suggested-works`,{limit:8});
    if(!disposed&&version===suggestionVersion&&editor===editorVersion&&modalOpen.value&&source.value==='topics'&&tagID.value===tag&&identity()===account){const ids=[...new Set([...selectedWorks.value,...data.map(row=>String(row.id))])];selectedWorks.value=ids.slice(0,100);if(ids.length>100)suggestionError.value='已达到 100 个作品上限，超出部分未加入。';}}
  catch(failure){if(!disposed&&version===suggestionVersion&&editor===editorVersion&&identity()===account)suggestionError.value=formatApiError(failure);}
  finally{if(version===suggestionVersion)suggesting.value=false;}
}
function prepareBody():Data{
  if(mode.value==='delete')return {};
  const body:Data={};
  for(const field of editorFields.value){
    const value=String(form[field.key]??'').trim();if(field.required&&!value||field.max&&Array.from(value).length>field.max)throw new Error(`${field.label}为空或超过长度限制。`);
    if(field.boolean&&!['true','false'].includes(value))throw new Error(`请选择${field.label}。`);
    if(field.type==='select'&&!options(field).some(option=>option.value===value))throw new Error(`请选择有效的${field.label}。`);
    body[field.key]=field.type==='number'?integer(value,0,field.key==='capacity'?1000000:9999):field.type==='datetime-local'?(target.value&&value===localDate(target.value.data[field.key])?target.value.data[field.key]||null:isoDate(value)):field.boolean?value==='true':value;
  }
  if(source.value==='articles'&&['create','edit'].includes(mode.value)){
    body.content=cleanHTML(content.value);if(Array.from(body.content).length>100000)throw new Error('文章正文超过 100000 个字符。');
    if(body.slug&&!/^[a-zA-Z0-9_-]+$/.test(body.slug))throw new Error('文章短链接只支持字母、数字、连字符与下划线。');
    if(body.status==='scheduled'&&!body.scheduledAt||['review','scheduled'].includes(body.status)&&body.scheduledAt&&Date.parse(body.scheduledAt)<=Date.now())throw new Error('定时发布需要未来时间。');
    if(!['review','scheduled'].includes(body.status))body.scheduledAt=null;if(target.value)body.expectedUpdatedAt=target.value.data.updatedAt;
  }
  if(mode.value==='review')body.expectedUpdatedAt=target.value?.data.updatedAt;
  if(source.value==='series'&&mode.value==='edit')body.expectedUpdatedAt=target.value?.data.updatedAt;
  if(source.value==='activities'&&['create','edit'].includes(mode.value)&&(!body.startAt||!body.endAt||Date.parse(body.endAt)<=Date.parse(body.startAt)))throw new Error('活动结束时间必须晚于开始时间。');
  if(['create','edit'].includes(mode.value)){
    if(form.tags!==undefined){body.tags=form.tags.split(/[、,，]/).map(value=>value.trim()).filter(Boolean);if(source.value==='articles'&&(body.tags.length>12||body.tags.some((tag:string)=>Array.from(tag).length>20)))throw new Error('文章最多 12 个标签，每个标签不超过 20 个字符。');if(source.value==='series'&&body.tags.length>8)throw new Error('系列最多 8 个标签。');}
    for(const key of ['coverUrl','imageUrl'])if(body[key]&&!safeURL(body[key],true))throw new Error('图片地址格式无效。');
    if(body.link&&(!body.link.startsWith('/')||body.link.startsWith('//')||/[\\\s]/.test(body.link)))throw new Error('跳转地址须为安全的站内路径。');
    if(source.value==='tags'&&!/^#[0-9a-fA-F]{6}$/.test(body.color))throw new Error('颜色需为 #RRGGBB。');
    if(source.value==='topics'){if(catalogError.value||catalogLoading.value||suggesting.value||!selectedWorks.value.length)throw new Error('请成功读取目录并选择至少一个专题作品，等待推荐完成。');body.workIds=[...selectedWorks.value];}
  }
  return body;
}
async function save(){
  if(busy.value||locked.value&&!seriesEditing.value||mode.value==='detail'||!canRead(source.value)||!session.can(writePermission()))return;
  if(!confirmed.value){actionError.value='请确认当前内容、状态和操作影响。';return;}
  if(mode.value==='delete'&&deleteName.value!==target.value?.name){actionError.value='请输入完整内容名称确认删除。';return;}
  let body:Data;try{body=prepareBody();}catch(failure){actionError.value=formatApiError(failure);return;}
  if(source.value==='series'){if(mode.value!=='edit'){actionError.value='系列仅支持整理已有资料。';return;}await saveSeries(body);return;}
  const tab=source.value,operation=mode.value,account=identity();
  const path='/api/admin/v1'+sourceTab.value.path+(target.value?'/'+encodeURIComponent(target.value.id):'');
  saving.value=true;actionError.value='';invalidateCatalog();versions[tab]=(versions[tab]||0)+1;loading[tab]=false;
  pending.value={tab,recordId:target.value?.id||'',operation};persistPending(pending.value);
  try{
    if(operation==='delete')await api.delete(path);else if(operation==='review')await api.post(path+'/review',body);else if(operation==='reply')await api.post(path+'/reply',body);else if(operation==='feedback-status')await api.patch(path+'/status',body);else if(operation==='create')await api.post(path,body);else await api.patch(path,body);
    if(disposed||identity()!==account)return;
    persistPending(null);pending.value=null;modalOpen.value=false;original.value=snapshot.value;message.value='操作已保存，请以最新记录的状态为准。';
  }catch(failure){
    if(disposed||identity()!==account)return;
    needsCheck.value=!(failure instanceof ApiError)||failure.commitUnconfirmed||failure.status>=500||failure.status===409;
    checked.value=false;inspected.value=[];actionError.value=needsCheck.value?'结果未确认或记录已变化，请先查询核对，不要直接重复提交。':formatApiError(failure);
    if(!needsCheck.value){persistPending(null);pending.value=null;}
  }finally{saving.value=false;}
  if(!disposed&&identity()===account&&!needsCheck.value&&!actionError.value)await load(tab);
}
async function inspect(){
  if(busy.value||!needsCheck.value||!pending.value)return;
  const operation={...pending.value},account=identity(),editor=editorVersion;
  if(!canRead(operation.tab)){actionError.value='当前账号没有该分区的读取权限，无法核对操作结果。';return;}
  checking.value=true;checked.value=false;actionError.value='';inspected.value=[];versions[operation.tab]=(versions[operation.tab]||0)+1;loading[operation.tab]=false;
  try{const data=await fetchRows(operation.tab);if(disposed||identity()!==account||editor!==editorVersion||!needsCheck.value||!canRead(operation.tab))return;
    rows[operation.tab]=data;loaded[operation.tab]=true;inspected.value=operation.recordId?data.filter(row=>row.id===operation.recordId):data;
    if(operation.tab==='series')seriesCurrent.value=data.find(row=>row.id===operation.recordId)||null;
    inspectionQuery.value=operation.recordId?'':form.title||form.name||form.question||'';checked.value=true;
  }catch(failure){if(!disposed&&identity()===account&&editor===editorVersion)actionError.value=formatApiError(failure);}
  finally{checking.value=false;}
}
function accept(){if(!needsCheck.value||!checked.value||busy.value)return;persistPending(null);pending.value=null;needsCheck.value=false;modalOpen.value=false;original.value=snapshot.value;message.value='已读取服务器结果，继续修改请从最新列表重新打开记录。';restoreSeriesContent();void load(source.value);}
async function refreshSeriesAfter(receipt:AdminContentReceipt){
  const account=identity();const version=versions.series=(versions.series||0)+1;loading.series=true;errors.series='';
  try{const data=await fetchRows('series');if(disposed||account!==identity()||versions.series!==version||!canRead('series'))return;rows.series=data;loaded.series=true;seriesCurrent.value=data.find(row=>row.id===receipt.seriesId)||null;if(!seriesCurrent.value)throw new Error('原系列操作已提交，当前系列暂时无法读取，请继续查询原操作。');}
  catch(failure){if(!disposed&&account===identity()&&versions.series===version)errors.series=formatApiError(failure);throw failure;}
  finally{if(account===identity()&&versions.series===version)loading.series=false;}
}
async function saveSeries(body:Data){
  const id=target.value?.id;if(!id||seriesEditing.value&&!seriesAction.canRetry.value)return;
  const account=identity();saving.value=true;actionError.value='';editorVersion++;
  try{const receipt=seriesEditing.value?await seriesAction.retryOriginal(body):await seriesAction.start({operation:'curate_series',seriesId:id,expectedUpdatedAt:target.value?.data.updatedAt},body);if(disposed||account!==identity())return;if(!receipt){actionError.value=seriesAction.error.value;if(!seriesAction.needsCheck.value&&seriesAction.failedStatus.value===409){needsCheck.value=true;checked.value=false;pending.value={tab:'series',recordId:id,operation:'edit'};persistPending(pending.value);}return;}seriesEditing.value=false;seriesOriginal.value=null;modalOpen.value=false;original.value=snapshot.value;message.value='系列整理已保存，请以最新服务器记录为准。';}
  finally{if(account===identity())saving.value=false;}
}
async function inspectSeries(){
  if(busy.value)return;const account=identity();actionError.value='';const receipt=await seriesAction.inspect();if(disposed||account!==identity())return;
  if(!receipt){actionError.value=seriesAction.error.value;return;}source.value='series';mode.value='edit';seriesOriginal.value=receipt;seriesEditing.value=false;confirmed.value=false;modalOpen.value=true;
}
async function editSeries(){
  const operation=seriesAction.pending.value;if(!operation||!seriesAction.canRetry.value)return;
  const account=identity();checking.value=true;actionError.value='';
  try{const data=await fetchRows('series');if(disposed||account!==identity())return;rows.series=data;loaded.series=true;const row=data.find(value=>value.id===operation.seriesId);if(!row){if(seriesAction.markTargetMissing(operation.requestKey,operation.seriesId||''))seriesCurrent.value=null;return;}source.value='series';active.value='series';mode.value='edit';target.value={...row,data:JSON.parse(JSON.stringify(row.data))};seriesCurrent.value=row;if(!seriesAction.hasOriginalBody.value)resetForm(row);seriesEditing.value=true;seriesOriginal.value=null;confirmed.value=false;modalOpen.value=true;}
  catch(failure){if(!disposed&&account===identity())seriesAction.error.value=formatApiError(failure);}
  finally{if(account===identity())checking.value=false;}
}
async function retrySeries(){
  if(!seriesAction.canRetry.value)return;if(seriesAction.needsInput.value){await editSeries();return;}const account=identity();const receipt=await seriesAction.retryOriginal();if(disposed||account!==identity())return;if(!receipt){actionError.value=seriesAction.error.value;return;}seriesOriginal.value=receipt;seriesEditing.value=false;source.value='series';mode.value='edit';confirmed.value=false;modalOpen.value=true;
}
function continueSeriesDraft(){
  if(busy.value||!seriesCurrent.value||!session.can('works.write'))return;
  const draft=JSON.parse(snapshot.value);target.value={...seriesCurrent.value,data:JSON.parse(JSON.stringify(seriesCurrent.value.data))};resetForm(target.value);for(const key of Object.keys(form))delete form[key];Object.assign(form,draft.form);content.value=draft.content;selectedWorks.value=draft.selectedWorks;seriesOriginal.value=null;seriesEditing.value=false;needsCheck.value=false;pending.value=null;persistPending(null);checked.value=false;confirmed.value=false;actionError.value='';
}
function finishSeries(){if(busy.value)return;seriesOriginal.value=null;seriesEditing.value=false;modalOpen.value=false;original.value=snapshot.value;message.value='原系列操作已确认。';}
function abandonSeries(){
  if(!seriesAction.canAbandon.value||!window.confirm('只清除本页恢复标识，不会取消服务器操作。请核对当前记录后再决定是否重新提交。确定放弃本地恢复？'))return;
  const id=seriesAction.pending.value?.seriesId,missing=seriesAction.targetMissing.value;if(!seriesAction.abandon()||!id)return;seriesEditing.value=false;seriesOriginal.value=null;source.value='series';mode.value='edit';checked.value=false;if(missing){needsCheck.value=false;pending.value=null;persistPending(null);modalOpen.value=false;target.value=null;seriesCurrent.value=null;for(const key of Object.keys(form))delete form[key];original.value=snapshot.value;actionError.value='';message.value='当前系列已不存在，已结束本页恢复。没有取消或重新提交服务器操作。';void load('series');return;}needsCheck.value=true;pending.value={tab:'series',recordId:id,operation:'edit'};persistPending(pending.value);modalOpen.value=true;actionError.value='已放弃本地恢复，尚未重新提交。请读取服务器当前系列。';
}
function restoreSeriesContent(){
  seriesAction.restore();const operation=seriesAction.pending.value;if(!operation||pending.value)return;source.value='series';active.value='series';mode.value='edit';target.value=null;seriesEditing.value=false;seriesOriginal.value=null;seriesCurrent.value=null;modalOpen.value=true;
}
function openRoster(row:Row,kind:'signups'|'submissions'){
  if(locked.value||modalOpen.value||!session.can(kind==='signups'?'cms.read':'activities.read'))return;
  rosterActivity.value=JSON.parse(JSON.stringify(row.data));rosterKind.value=kind;rosterOpen.value=true;
}
function closeRoster(){if(!rosterBusy.value)rosterOpen.value=false;}
async function exportFeedback(kind:'zip'|'csv'){
  if(downloading.value||active.value!=='feedback'||!session.can(kind==='zip'?'cms.write':'data.export'))return;
  const filter=status.value==='all'?'':status.value;downloading.value=true;downloadKind.value=kind;downloadError.value='';
  try{await downloadFile(kind==='zip'?`/api/admin/v1/feedback/archive.zip?status=${encodeURIComponent(filter)}`:'/api/admin/v1/export.csv?table=feedback',`starpage-feedback.${kind}`);}
  catch(failure){if(!disposed)downloadError.value=formatApiError(failure);}finally{downloading.value=false;}
}
function summary(row:Row){const value=row.data;return String(value.summary||value.description||value.subtitle||value.body||value.answer||value.content||'');}
function assetURL(value:unknown){return typeof value==='string'&&safeURL(value,true)?new URL(value,mediaBase).href:'';}
function cover(row:Row){return assetURL(row.data.coverUrl||row.data.imageUrl);}
function lastReply(row:Row){return row.data.replies?.at(-1)?.body||row.data.reply||'';}
function openTagToggle(row:Row){open('edit',row);if(target.value?.id===row.id&&modalOpen.value&&!locked.value)form.enabled=String(!row.data.enabled);}
function publicArticleURL(slug:string){try{const url=new URL('/blog/'+encodeURIComponent(slug),SITE_BASE_URL);return safeURL(url.href)?url.href:'';}catch{return '';}}
function retryAttachment(url:string){attachmentErrors.value=attachmentErrors.value.filter(value=>value!==url);attachmentVersion.value++;}
const detailFields:Record<string,string>={status:'状态',type:'类型',slug:'短链接',summary:'摘要',description:'说明',startAt:'开始时间',endAt:'结束时间',scheduledAt:'计划发布',updatedAt:'更新时间',createdAt:'创建时间',publishedAt:'发布时间',capacity:'名额',signupCount:'占用人数',authorName:'作者',reviewedBy:'审核人',reviewNote:'审核意见',judgingCriteria:'评审规则',allowSubmissions:'开放赛事投稿',enabled:'已启用',featured:'推荐',sort:'排序',link:'跳转路径',level:'级别',placement:'位置',category:'分类',question:'问题',answer:'答案',body:'正文',content:'内容',contact:'联系方式',userName:'提交人',reply:'最近回复',published:'已发布作品',drafts:'草稿作品',seoKeywords:'SEO 关键词',tags:'标签'};
function detailValue(key:string,value:unknown){return key.endsWith('At')?(typeof value==='string'&&value.startsWith('0001-')?'—':date(value)):typeof value==='boolean'?(value?'是':'否'):Array.isArray(value)?value.join('、'):key==='status'||key==='type'?label(value):String(value??'—');}
const seoSummary=computed(()=>form.summary||new DOMParser().parseFromString(content.value,'text/html').body.textContent?.trim().slice(0,160)||'尚未填写摘要或正文。');
function beforeUnload(event:BeforeUnloadEvent){if(busy.value||needsCheck.value||seriesAction.blocked.value||modalOpen.value&&dirty.value){event.preventDefault();event.returnValue='';}}
watch(active,()=>{query.value='';status.value='all';page.value=1;downloadError.value='';void load();});
watch([query,status],()=>page.value=1);watch(snapshot,()=>confirmed.value=false,{flush:'sync'});
watch(tagID,()=>{suggestionVersion++;suggesting.value=false;suggestionError.value='';},{flush:'sync'});
watch(modalOpen,open=>{if(!open){editorVersion++;invalidateCatalog();}});
watch(()=>availableTabs.value.map(tab=>tab.key).join(','),()=>{
  for(const tab of tabs)if(!canRead(tab.key)){versions[tab.key]=(versions[tab.key]||0)+1;rows[tab.key]=[];loaded[tab.key]=false;loading[tab.key]=false;}
  if(!availableTabs.value.some(tab=>tab.key===active.value)&&availableTabs.value[0])active.value=availableTabs.value[0].key;
});
watch(()=>[session.admin?.id,session.generation],()=>{seriesAction.reset();seriesEditing.value=false;seriesOriginal.value=null;seriesCurrent.value=null;if(source.value==='series'){editorVersion++;target.value=null;modalOpen.value=false;needsCheck.value=false;pending.value=null;for(const key of Object.keys(form))delete form[key];content.value='';selectedWorks.value=[];rows.series=[];loaded.series=false;}restoreSeriesContent();if(active.value==='series')void load('series');});
onMounted(()=>{restorePending();restoreSeriesContent();if(!availableTabs.value.some(tab=>tab.key===active.value)&&availableTabs.value[0])active.value=availableTabs.value[0].key;else void load();window.addEventListener('beforeunload',beforeUnload);});
onBeforeRouteLeave(()=>session.signedIn===false||!locked.value&&!(modalOpen.value&&dirty.value));
onBeforeUnmount(()=>{disposed=true;editorVersion++;invalidateCatalog();seriesAction.reset();seriesOriginal.value=null;seriesCurrent.value=null;if(source.value==='series'){for(const key of Object.keys(form))delete form[key];content.value='';}for(const tab of tabs)versions[tab.key]=(versions[tab.key]||0)+1;window.removeEventListener('beforeunload',beforeUnload);});
</script>

<template>
  <div class="cms-console">
    <header class="admin-page-head">
      <div><p class="admin-eyebrow">CONTENT OPERATIONS</p><h2>内容运营</h2><p>管理文章、活动、专题和运营内容，查看用户反馈。</p></div>
      <div class="admin-head-actions">
        <button class="admin-secondary" :disabled="loading[active]||locked||!availableTabs.length" @click="load()">刷新当前分区</button>
        <button v-if="currentTab.create&&session.can(currentTab.write)&&canRead(active)" class="admin-primary" :disabled="locked||rosterOpen" @click="open('create')">新建{{ currentTab.label }}</button>
      </div>
    </header>
    <nav class="cms-tabs" aria-label="CMS 分区"><button v-for="tab in availableTabs" :key="tab.key" :aria-pressed="active===tab.key" :disabled="locked||modalOpen||rosterOpen" @click="active=tab.key">{{ tab.label }}</button></nav>
    <p v-if="!availableTabs.length" class="console-empty">当前账号没有内容分区的读取权限。</p>
    <template v-else>
      <form class="console-filters" @submit.prevent>
        <label>搜索当前内容<input v-model="query" type="search" placeholder="标题、正文摘要或 ID" :disabled="busy" /></label>
        <label v-if="stateOptions.length">内容状态<select v-model="status" :disabled="busy"><option value="all">全部</option><option v-for="option in stateOptions" :key="option.value" :value="option.value">{{ option.label }}</option></select></label>
        <span>{{ filtered.length }} 条结果，每页 20 条</span>
      </form>
      <div v-if="active==='feedback'" class="cms-downloads">
        <button v-if="session.can('cms.write')" class="admin-secondary" :disabled="downloading||locked" @click="exportFeedback('zip')">下载当前状态反馈归档</button>
        <button v-if="session.can('data.export')" class="admin-secondary" :disabled="downloading||locked" @click="exportFeedback('csv')">导出全部反馈 CSV</button>
        <span class="cms-secondary-text">ZIP 按状态归档；CSV 导出全部反馈，均不应用当前搜索词。</span>
      </div>
      <div v-if="errors[active]" class="console-error" role="alert">{{ errors[active] }}<button :disabled="locked" @click="load()">重新读取内容</button></div>
      <div v-if="downloadError" class="console-error" role="alert">{{ downloadError }}<button :disabled="downloading||locked" @click="exportFeedback(downloadKind)">重试下载</button></div>
      <div v-if="message" class="console-message" role="status">{{ message }}</div>
      <div v-if="needsCheck" class="console-error" role="alert">有内容操作结果待核对。<button @click="modalOpen=true">查询操作结果</button></div>
      <p class="cms-table-hint">列表可左右滚动查看摘要和操作，点击内容名称可查看详情。</p>
      <section class="admin-panel">
        <p v-if="loading[active]&&!loaded[active]" class="console-empty" role="status">读取内容…</p>
        <div v-else-if="visible.length" class="console-table-wrap" tabindex="0" role="region" aria-label="CMS 内容列表">
          <table class="admin-table cms-table"><thead><tr><th>内容</th><th>状态 / 类型</th><th>摘要 / 说明</th><th>操作</th></tr></thead><tbody>
            <tr v-for="row in visible" :key="row.id">
              <td><div class="cms-row-title"><img v-if="cover(row)&&!coverErrors.includes(cover(row))" v-media-src="cover(row)" :alt="`${row.name}封面`" loading="lazy" @error="coverErrors.push(cover(row))" /><div><strong><button class="cms-title-button" :disabled="locked||rosterOpen" @click="open('detail',row)">{{ row.name }}</button></strong><code>{{ row.id }}</code><small>{{ date(row.data.updatedAt||row.data.createdAt) }}</small><small v-if="coverErrors.includes(cover(row))">封面读取失败<button class="admin-text-btn" @click="coverErrors=coverErrors.filter(url=>url!==cover(row))">重试封面</button></small></div></div></td>
              <td>{{ row.data.status?label(row.data.status):row.data.enabled===undefined?'—':row.data.enabled?'启用':'停用' }}<small>{{ label(row.data.type||row.data.category||row.data.placement||'') }}</small><small v-if="active==='activities'">{{ row.data.signupCount }} / {{ row.data.capacity||'不限' }} 人</small><small v-if="active==='series'">{{ row.data.published }} 已发布 / {{ row.data.drafts }} 草稿</small><small v-if="active==='topics'">{{ (row.data.workIds||[]).length }} 个作品</small><small v-if="active==='tags'">引用 {{ row.data.usageCount??0 }} 个作品</small><small v-if="row.data.featured">推荐展示</small><small v-if="row.data.sort!==undefined">排序 {{ row.data.sort }}</small></td>
              <td>{{ summary(row).slice(0,120) }}</td>
              <td><div class="cms-actions">
                <button class="admin-text-btn" :disabled="locked||rosterOpen" @click="open('detail',row)">查看详情</button>
                <button v-if="active!=='feedback'&&session.can(currentTab.write)" class="admin-text-btn" :disabled="locked||rosterOpen" @click="open('edit',row)">编辑内容</button>
                <button v-if="active==='articles'&&row.data.status==='review'&&session.can('cms.review')" class="admin-text-btn" :disabled="locked" @click="open('review',row)">审核文章</button>
                <button v-if="currentTab.remove&&session.can(currentTab.write)" class="admin-text-btn danger" :disabled="locked" @click="open('delete',row)">删除</button>
                <button v-if="active==='tags'&&session.can('cms.write')" class="admin-text-btn" :disabled="locked" @click="openTagToggle(row)">{{ row.data.enabled?'停用':'启用' }}</button>
                <template v-if="active==='activities'"><button class="admin-text-btn" :disabled="locked||modalOpen" @click="openRoster(row,'signups')">报名名单</button><button v-if="session.can('activities.read')" class="admin-text-btn" :disabled="locked||modalOpen" @click="openRoster(row,'submissions')">赛事评审</button></template>
                <template v-if="active==='feedback'&&session.can('cms.write')"><button class="admin-text-btn" :disabled="locked" @click="open('reply',row)">回复</button><button class="admin-text-btn" :disabled="locked" @click="open('feedback-status',row)">变更状态</button></template>
              </div></td>
            </tr>
          </tbody></table>
        </div>
        <p v-else-if="!errors[active]" class="console-empty">当前条件下没有内容。</p>
      </section>
      <nav v-if="pages>1" class="console-pagination"><button class="admin-secondary" :disabled="page<=1||busy" @click="page--">上一页</button><span>{{ page }} / {{ pages }}</span><button class="admin-secondary" :disabled="page>=pages||busy" @click="page++">下一页</button></nav>
    </template>

    <AdminModal :open="modalOpen&&(!seriesAction.needsCheck.value||seriesEditing||needsCheck)" :title="seriesEditing?'重新填写原系列资料':modalTitle" width="1000px" :busy="busy" @close="close">
      <div class="cms-detail">
        <h3 v-if="target">{{ target.name }}</h3><p v-if="pending?.recordId" class="cms-secondary-text">记录 ID：{{ pending.recordId }}</p>
        <div v-if="actionError" class="console-error" role="alert">{{ actionError }}</div>
        <div v-if="seriesEditing" class="cms-note" role="status"><p>请填写上次修改的系列资料，再主动重试原操作。仍使用原操作标识和原版本；输入不同可能提示冲突。</p><button class="admin-secondary" :disabled="busy" @click="inspectSeries">查询原内容操作</button><button class="admin-secondary" :disabled="busy" @click="seriesEditing=false">返回操作核对</button><button v-if="seriesAction.canAbandon.value" class="admin-secondary" :disabled="busy" @click="abandonSeries">放弃本地恢复</button></div>
        <template v-if="needsCheck">
          <p v-if="!pending?.recordId" class="cms-note">本次创建未确认新记录 ID。请读取当前分区，对照内容、时间和审计核对；刷新后只恢复查询，不保存草稿。</p>
          <button class="admin-secondary" :disabled="checking" @click="inspect">读取服务器最新内容</button>
          <label v-if="checked&&!pending?.recordId" class="admin-field"><span>搜索核对结果</span><input v-model="inspectionQuery" type="search" /></label>
          <p v-if="checked">{{ inspectionRows.length }} 条匹配记录，最多展示前 20 条。</p>
          <article v-for="row in inspectionRows.slice(0,20)" :key="row.id" class="cms-history"><strong>{{ row.name }} · {{ row.id }}</strong><p>{{ label(row.data.status) }} · {{ date(row.data.updatedAt) }}</p><p>{{ row.data.reviewNote||lastReply(row)||row.data.summary }}</p></article>
          <p v-if="checked&&!inspectionRows.length">本次未查到匹配内容，请核对审计后再决定后续操作。</p>
          <button class="admin-primary" :disabled="!checked||checking" @click="accept">已核对，关闭本次操作</button>
          <button v-if="source==='series'&&checked&&seriesCurrent" class="admin-secondary" :disabled="busy" @click="continueSeriesDraft">保留本页资料继续编辑</button>
        </template>
        <template v-else-if="seriesOriginal"><p class="cms-note" role="status">原系列操作已确认，提交时间 {{ date(seriesOriginal.updatedAt) }}。本页输入仍然保留；继续修改需要核对当前版本并明确提交。</p><dl v-if="seriesOriginal.series" class="cms-dl"><dt>原系列标题</dt><dd>{{ seriesOriginal.series.title }}</dd><dt>原说明</dt><dd>{{ seriesOriginal.series.description||'无说明' }}</dd><dt>原状态</dt><dd>{{ label(seriesOriginal.series.status) }}</dd></dl><p v-if="seriesCurrent">服务器当前：{{ seriesCurrent.name }} · {{ date(seriesCurrent.data.updatedAt) }}</p></template>
        <template v-else-if="mode==='detail'&&target">
          <dl class="cms-dl"><template v-for="(value,key) in target.data" :key="key"><template v-if="detailFields[key]&&!(source==='articles'&&key==='content')"><dt>{{ detailFields[key] }}</dt><dd>{{ detailValue(key,value) }}</dd></template></template></dl>
          <img v-if="cover(target)&&!coverErrors.includes(cover(target))" class="cms-cover-preview" v-media-src="cover(target)" :alt="`${target.name}封面`" @error="coverErrors.push(cover(target))" />
          <template v-if="source==='articles'"><button class="admin-secondary" @click="previewVersion++">重新载入文章预览</button><iframe :key="previewVersion" v-media-srcdoc="previewHTML(content,mediaBase)" sandbox="" title="文章详情预览" class="cms-preview-frame" /></template>
          <a v-if="source==='articles'&&target.data.status==='published'&&publicArticleURL(target.data.slug)" :href="publicArticleURL(target.data.slug)" target="_blank" rel="noopener">查看公开文章</a>
          <div v-if="source==='feedback'" class="cms-detail">
            <div class="cms-attachments"><figure v-for="attachment in feedbackAttachments" :key="attachment.index">
              <template v-if="attachment.url"><a v-media-href="attachment.url" target="_blank" rel="noopener"><img v-if="!attachmentErrors.includes(attachment.url)" :key="attachmentVersion" v-media-src="attachment.url" alt="用户反馈附件" @error="attachmentErrors.push(attachment.url)" /></a><p v-if="attachmentErrors.includes(attachment.url)">附件读取失败。<button @click="retryAttachment(attachment.url)">重试附件</button></p></template><p v-else>附件地址无效。</p>
            </figure></div>
            <h4>回复历史</h4><article v-for="(reply,index) in target.data.replies||[]" :key="index" class="cms-history"><p>{{ reply.actorName }} · {{ date(reply.createdAt) }}</p><p>{{ reply.body }}</p></article><p v-if="!(target.data.replies||[]).length">暂无回复历史。</p>
          </div>
          <ol v-if="source==='topics'"><li v-for="id in target.data.workIds" :key="id">{{ id }}</li></ol>
        </template>
        <template v-else>
          <template v-if="mode==='delete'"><p class="cms-note">确认删除此{{ sourceTab.label }}；作品本身不会被删除，有引用限制时服务端会拒绝。</p><label class="admin-field"><span>输入完整内容名称确认删除</span><input v-model="deleteName" :disabled="busy" /></label></template>
          <template v-else>
            <template v-if="mode==='review'"><button class="admin-secondary" :disabled="busy" @click="previewVersion++">重新载入审核预览</button><iframe :key="previewVersion" v-media-srcdoc="previewHTML(content,mediaBase)" sandbox="" title="审核文章预览" class="cms-preview-frame" /></template>
            <fieldset class="cms-fields" :disabled="source==='series'?seriesInputLocked:locked"><div class="cms-editor-grid">
              <label v-for="field in editorFields" :key="field.key" class="admin-field" :class="{wide:field.type==='textarea'}"><span>{{ field.label }}</span>
                <select v-if="field.type==='select'" v-model="form[field.key]" :aria-label="field.label"><option v-for="option in options(field)" :key="option.value" :value="option.value">{{ option.label }}</option></select>
                <textarea v-else-if="field.type==='textarea'" v-model="form[field.key]" :maxlength="field.max" rows="4" />
                <input v-else v-model="form[field.key]" :type="field.type==='datetime-local'?'datetime-local':field.type==='number'?'number':'text'" :maxlength="field.max" :min="field.type==='number'?0:undefined" :max="source==='series'&&field.key==='sort'?9999:undefined" :disabled="source==='articles'&&field.key==='scheduledAt'&&!['review','scheduled'].includes(form.status)" /><small v-if="source==='series'&&field.key==='sort'" class="cms-secondary-text">0–9999，数值越小越靠前。</small>
              </label>
            </div></fieldset>
            <CmsRichEditor v-if="source==='articles'&&['create','edit'].includes(mode)" :key="target?.id||'new'" v-model="content" :disabled="locked" />
            <template v-if="source==='articles'">
              <p class="cms-note">{{ form.status==='review'?'审核通过前仅后台可见；可设置未来发布时间，审核通过后按排期发布。正文修改后需重新核对版本。':'定时发布按浏览器本地时区填写；改回草稿或驳回状态会取消排期。' }}</p>
              <section v-if="['create','edit'].includes(mode)" class="cms-search-preview" aria-label="搜索结果摘要预览"><h4>搜索结果摘要预览</h4><p class="cms-secondary-text">{{ form.slug?publicArticleURL(form.slug):'保存后生成文章短链接' }}</p><strong>{{ form.title||'尚未填写文章标题' }}</strong><p>{{ seoSummary }}</p></section>
            </template>
            <div v-if="source==='topics'&&['create','edit'].includes(mode)" class="cms-detail">
              <p class="cms-note">选中作品按下方顺序显示；公开专题只展示可读的发布快照。标签推荐追加到当前选择，不清空已有编排。</p>
              <div v-if="catalogError" class="console-error" role="alert">{{ catalogError }}<button :disabled="locked" @click="loadTopicCatalog">重试作品目录</button></div><p v-if="catalogLoading" role="status">读取专题作品与标签…</p>
              <div v-if="suggestionError" class="console-error" role="alert">{{ suggestionError }}<button :disabled="suggesting||locked" @click="suggest">重试标签推荐</button></div>
              <label class="admin-field"><span>搜索专题作品</span><input v-model="workQuery" type="search" :disabled="locked" /></label>
              <div class="cms-actions"><select v-model="tagID" aria-label="推荐标签" :disabled="locked||catalogLoading||!!catalogError"><option value="">选择标签</option><option v-for="tag in topicTags" :key="tag.id" :value="tag.id">{{ tag.name }}</option></select><button class="admin-secondary" :disabled="suggesting||!tagID||locked||catalogLoading||!!catalogError" @click="suggest">{{ suggesting?'读取推荐…':'追加标签推荐' }}</button></div>
              <ol class="cms-work-order"><li v-for="(id,index) in selectedWorks" :key="id"><div><span>{{ works.find(work=>work.id===id)?.title||id }}</span><span><button :disabled="index===0||locked" @click="moveWork(index,-1)">上移</button><button :disabled="index===selectedWorks.length-1||locked" @click="moveWork(index,1)">下移</button><button :disabled="locked" @click="toggleWork(id)">移除</button></span></div></li></ol>
              <div class="cms-work-list"><label v-for="work in availableWorks" :key="work.id"><input type="checkbox" :disabled="locked" :checked="selectedWorks.includes(work.id)" @change="toggleWork(work.id)" /><span>{{ work.title }} · {{ work.ownerName }} · {{ label(work.status) }}</span></label></div>
            </div>
          </template>
          <label class="console-check"><input v-model="confirmed" type="checkbox" :disabled="source==='series'?seriesInputLocked:locked" /><span>已核对内容、状态及操作影响，确认提交。</span></label>
        </template>
      </div>
      <template #footer><button class="admin-secondary" :disabled="busy" @click="close">关闭</button><template v-if="seriesOriginal"><button class="admin-secondary" :disabled="busy||!seriesCurrent" @click="continueSeriesDraft">保留本页资料继续编辑</button><button class="admin-primary" :disabled="busy" @click="finishSeries">已核对，结束操作</button></template><button v-else-if="mode!=='detail'&&!needsCheck&&session.can(writePermission())" class="admin-primary" :disabled="(source==='series'?seriesInputLocked:locked)||!confirmed||seriesEditing&&!seriesAction.canRetry.value||suggesting||catalogLoading||mode==='delete'&&deleteName!==target?.name" @click="save">{{ saving||busy?'提交中…':seriesEditing?'使用重填资料重试原操作':'确认提交' }}</button></template>
    </AdminModal>
    <ContentRecovery :open="seriesRecoveryOpen" :busy="busy" :error="seriesAction.error.value" :can-retry="seriesAction.canRetry.value" :needs-input="seriesAction.needsInput.value" :can-abandon="seriesAction.canAbandon.value" :target-missing="seriesAction.targetMissing.value" :target="target?.name||seriesAction.pending.value?.seriesId" title="系列整理核对" @inspect="inspectSeries" @retry="retrySeries" @edit="editSeries" @abandon="abandonSeries" />
    <AdminModal :open="discardOpen" title="放弃未保存内容？" width="440px" :busy="busy" @close="discardOpen=false"><p class="cms-note">本次编辑尚未提交，放弃后服务器内容不会改变。</p><template #footer><button class="admin-secondary" @click="discardOpen=false">继续编辑</button><button class="admin-primary" :disabled="locked" @click="discard">放弃修改</button></template></AdminModal>
    <ActivityRoster :open="rosterOpen" :activity="rosterActivity" :kind="rosterKind" @busy="rosterBusy=$event" @close="closeRoster" @changed="load('activities')" />
  </div>
</template>
