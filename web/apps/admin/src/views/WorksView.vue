<script setup lang="ts">
import { computed,onBeforeUnmount,onMounted,reactive,ref,watch } from 'vue';
import { onBeforeRouteLeave } from 'vue-router';
import { ApiError,createRequestKey,formatApiError } from '@starpage/api-client';
import AdminModal from '../components/AdminModal.vue';
import ContentPreview from '../components/ContentPreview.vue';
import ContentRecovery from '../components/ContentRecovery.vue';
import { api,SITE_BASE_URL } from '../lib/api';
import { useAdminSession } from '../stores/session';
import { moderationRequest,queryModeration,rememberModeration,restoreModeration } from '../lib/moderation';
import type { PendingModeration,ModerationResult } from '../lib/moderation';
import type { Work,AdminWorkDetail } from '../types';
import { useAdminContentOperations, type AdminContentReceipt } from '../lib/content-operations';
import './content/operations.css';
type Action='takedown'|'restore'|'edit'|'trash-restore'|'purge'|'batch-takedown'|'batch-restore';
const session=useAdminSession();
const rows=ref<Work[]>([]),loading=ref(false),loaded=ref(false),error=ref(''),message=ref('');
const view=ref<'active'|'trash'>('active'),query=ref(''),search=ref(''),status=ref('all'),type=ref('all'),page=ref(1),selection=ref<string[]>([]);
const pages=computed(()=>Math.max(1,Math.ceil(rows.value.length/20))),visible=computed(()=>rows.value.slice((page.value-1)*20,page.value*20));
const detailOpen=ref(false),detail=ref<AdminWorkDetail|null>(null),detailID=ref(''),detailLoading=ref(false),detailError=ref(''),previewMode=ref('draft');
const actionOpen=ref(false),action=ref<Action>('takedown'),targets=ref<Work[]>([]),saving=ref(false),checking=ref(false),needsCheck=ref(false),checked=ref(false),confirmed=ref(false),actionError=ref('');
const form=reactive({reason:'',tags:'',style:'',ageRange:'',seriesId:'',confirmTitle:''});
const series=ref<Array<{series:{id:string;title:string;ownerId:string}}>>([]),seriesLoading=ref(false),seriesError=ref('');
const batch=ref<{requested:number;succeeded:number;failed:number;errors:string[]}|null>(null),inspection=ref<string[]>([]);
const moderationPending=ref<PendingModeration|null>(null),moderationOriginal=ref<ModerationResult|null>(null),originalMissing=ref(false),originalReason=ref(''),originalRejected=ref(false),originalMessage=ref('');
const contentEditing=ref(false),contentOriginal=ref<AdminContentReceipt|null>(null),contentCurrent=ref<Work|null>(null);
let disposed=false,listVersion=0,detailVersion=0,seriesVersion=0,workEpoch=0;
const workScope=()=>`${session.admin?.id||''}:${session.generation||0}:${workEpoch}`;
const contentAction=useAdminContentOperations({adminID:()=>session.admin?.id,generation:()=>session.generation,storageID:'works',canWrite:()=>session.signedIn!==false&&session.can('works.write'),confirmed:refreshContentAfter});
const contentBusy=computed(()=>contentAction.submitting.value||contentAction.checking.value);
const contentRecoveryOpen=computed(()=>contentAction.needsCheck.value&&!contentEditing.value&&!moderationPending.value);
const isContentAction=()=>['edit','trash-restore','purge'].includes(action.value);
function clearModeration(){rememberModeration(session.admin?.id||'','works',null);moderationPending.value=null;moderationOriginal.value=null;originalMissing.value=false;originalRejected.value=false;originalMessage.value='';originalReason.value='';}
const actionTitle=computed(()=>({takedown:'下架作品',restore:'恢复公开',edit:'标签与分类','trash-restore':'从回收站恢复',purge:'彻底删除作品','batch-takedown':'批量下架作品','batch-restore':'批量恢复公开'}[action.value]));
const ownedSeries=computed(()=>series.value.filter(row=>row.series.ownerId===targets.value[0]?.ownerId));
function permission(kind:Action){return ['edit','trash-restore','purge'].includes(kind)?'works.write':'reviews.write';}
function label(value:string){return ({book:'星页',video:'视频',card:'卡牌',image:'图片',audio:'音频',draft:'草稿',pending:'审核中',published:'已发布',rejected:'已驳回',archived:'已归档',unpublished:'已撤回',superseded:'已替代',removed:'举报下架'} as Record<string,string>)[value]||value;}
function date(value?:string){return value&&Number.isFinite(Date.parse(value))?new Date(value).toLocaleString('zh-CN'):'—';}
async function load(){if(saving.value)return;const version=++listVersion;loading.value=true;error.value='';try{const value=await api.get<Work[]>(view.value==='trash'?'/api/admin/v1/works/trash':'/api/admin/v1/works',{q:search.value,status:status.value,type:type.value});if(disposed||version!==listVersion)return;rows.value=value;loaded.value=true;page.value=Math.min(page.value,pages.value);selection.value=selection.value.filter(id=>value.some(row=>row.id===id));}catch(failure){if(!disposed&&version===listVersion)error.value=formatApiError(failure);}finally{if(version===listVersion)loading.value=false;}}
function submitSearch(){search.value=query.value.trim();page.value=1;selection.value=[];void load();}
function toggle(id:string){selection.value=selection.value.includes(id)?selection.value.filter(value=>value!==id):[...selection.value,id].slice(0,50);}
function togglePage(){const ids=visible.value.map(row=>row.id);selection.value=ids.every(id=>selection.value.includes(id))?selection.value.filter(id=>!ids.includes(id)):[...new Set([...selection.value,...ids])].slice(0,50);}
async function openDetail(work:Work){if(saving.value||checking.value||contentBusy.value)return;detailID.value=work.id;detailOpen.value=true;detail.value=null;previewMode.value='draft';await loadDetail();}
async function loadDetail(){const id=detailID.value,version=++detailVersion;detailLoading.value=true;detailError.value='';try{const value=await api.get<AdminWorkDetail>(`/api/admin/v1/works/${encodeURIComponent(id)}`);if(!disposed&&version===detailVersion)detail.value=value;}catch(failure){if(!disposed&&version===detailVersion)detailError.value=formatApiError(failure);}finally{if(version===detailVersion)detailLoading.value=false;}}
async function loadSeries(){const version=++seriesVersion;seriesLoading.value=true;seriesError.value='';try{const value=await api.get<typeof series.value>('/api/admin/v1/series');if(!disposed&&version===seriesVersion)series.value=value;}catch(failure){if(!disposed&&version===seriesVersion)seriesError.value=formatApiError(failure);}finally{if(version===seriesVersion)seriesLoading.value=false;}}
function openAction(kind:Action,work?:Work){if(saving.value||checking.value||contentBusy.value||!session.can(permission(kind)))return;if(needsCheck.value||contentAction.needsCheck.value){actionOpen.value=true;return;}targets.value=work?[{...work}]:rows.value.filter(row=>selection.value.includes(row.id)).map(row=>({...row}));if(!targets.value.length)return;action.value=kind;Object.assign(form,{reason:'',tags:(work?.tags||[]).join('、'),style:work?.style||'',ageRange:work?.ageRange||'',seriesId:work?.seriesId||'',confirmTitle:''});confirmed.value=false;actionError.value='';batch.value=null;checked.value=false;inspection.value=[];moderationOriginal.value=null;originalMissing.value=false;originalRejected.value=false;originalMessage.value='';contentOriginal.value=null;contentCurrent.value=null;contentEditing.value=false;actionOpen.value=true;if(kind==='edit')void loadSeries();}
async function execute(){if(saving.value||checking.value||contentBusy.value||needsCheck.value&&!contentEditing.value||!session.can(permission(action.value)))return;if(!confirmed.value){actionError.value='请先核对受影响作品并勾选确认。';return;}if(!['edit','purge','trash-restore'].includes(action.value)&&(!form.reason.trim()||[...form.reason.trim()].length>200)){actionError.value='请填写 1–200 字的操作说明。';return;}if(action.value==='purge'&&form.confirmTitle!==targets.value[0]?.title){actionError.value='请输入作品完整标题确认彻底删除。';return;}
 const kind=action.value,target=targets.value[0],ids=targets.value.map(row=>row.id),reason=form.reason.trim();
 const payload={tags:form.tags.split(/[、,，]/).map(v=>v.trim()).filter(Boolean),style:form.style.trim(),ageRange:form.ageRange.trim(),seriesId:form.seriesId,expectedUpdatedAt:target?.updatedAt};
 if(kind==='edit'&&(seriesLoading.value||seriesError.value)){actionError.value='系列信息尚未成功读取，请重试后保存。';return;}
 if(isContentAction()){await executeContent(target,payload);return;}
 const scope=workScope(),managed=['takedown','restore','batch-takedown','batch-restore'].includes(kind);
 saving.value=true;actionError.value='';listVersion++;detailVersion++;loading.value=false;detailLoading.value=false;
 try{
  const base=`/api/admin/v1/works/${encodeURIComponent(target.id)}`;
  if(managed){
   const publicationId=detail.value?.work.id===target.id?(kind==='restore'?detail.value.restorablePublicationId:detail.value.publicPublicationId):undefined;
   moderationPending.value={requestKey:createRequestKey(),operation:kind.replace('-','_') as PendingModeration['operation'],ids,...(!kind.startsWith('batch-')?{expectedUpdatedAt:target.updatedAt,...(publicationId?{publicationId}:{})}:{})};
   originalReason.value=reason;rememberModeration(session.admin?.id||'','works',moderationPending.value);
   const request=moderationRequest(moderationPending.value,reason);
   if(kind.startsWith('batch-')){const response=await api.post<NonNullable<typeof batch.value>>(request.url,request.body);if(disposed||scope!==workScope())return;batch.value=response;}else await api.post<Work>(request.url,request.body);
   if(disposed||scope!==workScope())return;
   needsCheck.value=true;
  }
  if(disposed||scope!==workScope())return;
  message.value=batch.value?`批量完成：成功 ${batch.value.succeeded}，失败 ${batch.value.failed}。`:'操作已完成，正在更新列表。';selection.value=[];
 }catch(failure){if(disposed||scope!==workScope())return;needsCheck.value=!(failure instanceof ApiError)||failure.commitUnconfirmed||failure.status>=500||failure.status===409;actionError.value=needsCheck.value?'结果未确认或状态已变化，请先查询核对，不要重复提交。':formatApiError(failure);if(!needsCheck.value&&managed)clearModeration();}
 finally{if(scope===workScope())saving.value=false;}
 if(disposed||scope!==workScope()||actionError.value)return;
 await load();if(detailOpen.value&&kind!=='purge')await loadDetail();if(disposed||scope!==workScope())return;
 if(managed&&(error.value||detailOpen.value&&detailError.value)){needsCheck.value=true;actionOpen.value=true;actionError.value='操作已提交，当前状态读取失败，请查询原操作结果。';return;}
 if(managed){clearModeration();needsCheck.value=false;}if(!batch.value)actionOpen.value=false;if(kind==='purge')detailOpen.value=false;
}
async function inspect(){
 if(contentAction.pending.value){await inspectContent();return;}
 if(checking.value||saving.value)return;const scope=workScope();checking.value=true;checked.value=false;inspection.value=[];actionError.value='';
 try{
  if(moderationPending.value){const original=await queryModeration(moderationPending.value);if(disposed||scope!==workScope())return;moderationOriginal.value=original;originalMissing.value=!original;originalMessage.value=original?(original.batch?`原操作已确认：成功 ${original.batch.succeeded}，失败 ${original.batch.failed}。`:`原操作已确认：${label(original.work?.status||'')}。`):originalRejected.value?'原操作重试已被拒绝，当前没有回执。请核对最新作品状态。':'暂未找到原操作回执。可以稍后再查，或填写上次相同说明后使用原操作重试。';}
  const results=await Promise.all(targets.value.map(async work=>{try{const value=await api.get<AdminWorkDetail>(`/api/admin/v1/works/${encodeURIComponent(work.id)}`);if(isContentAction()&&scope===workScope())contentCurrent.value=value.work;return `${value.work.title}：${value.work.deletedAt?'在回收站':label(value.work.status)}，更新于 ${date(value.work.updatedAt)}`;}catch(failure){if(failure instanceof ApiError&&failure.status===404)return `${work.title}：服务器未找到该作品，请结合审计核对。`;throw failure;}}));
  if(disposed||scope!==workScope())return;inspection.value=results;checked.value=!moderationPending.value||!!moderationOriginal.value||originalRejected.value;
 }catch(failure){if(!disposed&&scope===workScope())actionError.value=`查询失败：${formatApiError(failure)}`;}finally{if(scope===workScope())checking.value=false;}
}
async function retryOriginal(){
 if(saving.value||checking.value||!originalMissing.value||!moderationPending.value||!session.can('reviews.write'))return;
 const reason=originalReason.value.trim();if(!reason||[...reason].length>200){actionError.value='请填写上次相同的 1–200 字操作说明。';return;}
 const scope=workScope(),request=moderationRequest(moderationPending.value,reason);saving.value=true;actionError.value='';originalRejected.value=false;
 try{await api.post(request.url,request.body);}catch(failure){if(disposed||scope!==workScope())return;originalRejected.value=failure instanceof ApiError&&!failure.commitUnconfirmed&&[404,409].includes(failure.status);actionError.value=formatApiError(failure);}finally{if(scope===workScope())saving.value=false;}
 if(!disposed&&scope===workScope())await inspect();
}
function accept(){if(!checked.value||checking.value||saving.value||contentBusy.value)return;clearModeration();needsCheck.value=false;contentOriginal.value=null;contentEditing.value=false;actionOpen.value=false;restoreWorkContent();void load();if(detailOpen.value)void loadDetail();}
async function refreshContentAfter(receipt:AdminContentReceipt){
 const scope=workScope();saving.value=false;await load();if(disposed||scope!==workScope())return;
 if(error.value)throw new Error('原操作已提交，作品列表读取失败，请继续查询原操作。');
 if(receipt.operation==='purge_work'){contentCurrent.value=null;detail.value=null;detailOpen.value=false;return;}
 const value=await api.get<AdminWorkDetail>(`/api/admin/v1/works/${encodeURIComponent(receipt.workId||'')}`);
 if(disposed||scope!==workScope())return;contentCurrent.value=value.work;if(detailOpen.value&&detailID.value===value.work.id)detail.value=value;
}
async function executeContent(target:Work,payload:Record<string,unknown>){
 if(!target||contentEditing.value&&!contentAction.canRetry.value)return;
 const scope=workScope(),kind=action.value; saving.value=true;actionError.value='';listVersion++;detailVersion++;loading.value=false;detailLoading.value=false;
 try{
  const body=kind==='edit'?payload:{};
  const receipt=contentEditing.value?await contentAction.retryOriginal(body):await contentAction.start({operation:kind==='edit'?'curate_work':kind==='purge'?'purge_work':'restore_work',workId:target.id,expectedUpdatedAt:target.updatedAt},body);
  if(disposed||scope!==workScope())return;
  if(!receipt){needsCheck.value=contentAction.needsCheck.value||contentAction.failedStatus.value===409;actionError.value=contentAction.error.value;return;}
  needsCheck.value=false;contentEditing.value=false;contentOriginal.value=null;selection.value=[];actionOpen.value=false;message.value='操作已完成，请以当前服务器记录为准。';
 }finally{if(scope===workScope())saving.value=false;}
}
async function inspectContent(){
 if(contentBusy.value)return;const scope=workScope();actionError.value='';
 const receipt=await contentAction.inspect();if(disposed||scope!==workScope())return;
 if(!receipt){actionError.value=contentAction.error.value;return;}
 needsCheck.value=false;contentEditing.value=false;contentOriginal.value=receipt;checked.value=true;confirmed.value=false;actionOpen.value=true;
}
async function editContent(){
 const original=contentAction.pending.value;if(!original||!contentAction.canRetry.value)return;
 const scope=workScope();checking.value=true;actionError.value='';
 try{
  const value=await api.get<AdminWorkDetail>(`/api/admin/v1/works/${encodeURIComponent(original.workId||'')}`);
  if(disposed||scope!==workScope())return;
  if(value.work?.id!==original.workId)throw new Error('当前作品与原操作目标不一致，请继续核对。');
  targets.value=[{...value.work}];contentCurrent.value=value.work;
  if(!contentAction.hasOriginalBody.value)Object.assign(form,{tags:(value.work.tags||[]).join('、'),style:value.work.style||'',ageRange:value.work.ageRange||'',seriesId:value.work.seriesId||''});
  form.confirmTitle='';confirmed.value=false;contentEditing.value=true;actionOpen.value=true;if(action.value==='edit')await loadSeries();
 }catch(failure){if(!disposed&&scope===workScope()){if(failure instanceof ApiError&&failure.status===404&&contentAction.markTargetMissing(original.requestKey,original.workId||''))contentCurrent.value=null;else contentAction.error.value=formatApiError(failure);}}
 finally{if(scope===workScope())checking.value=false;}
}
async function retryContent(){
 const original=contentAction.pending.value;if(!original||!contentAction.canRetry.value)return;
 if(contentAction.needsInput.value||original.operation==='purge_work'){await editContent();return;}
 const scope=workScope();const receipt=await contentAction.retryOriginal();if(disposed||scope!==workScope())return;
 if(!receipt){actionError.value=contentAction.error.value;return;}needsCheck.value=false;contentEditing.value=false;contentOriginal.value=receipt;checked.value=true;confirmed.value=false;actionOpen.value=true;
}
function keepContentDraft(){if(contentBusy.value||!contentCurrent.value||!session.can('works.write'))return;targets.value=[{...contentCurrent.value}];contentOriginal.value=null;contentEditing.value=false;needsCheck.value=false;checked.value=false;confirmed.value=false;actionError.value='';}
function abandonContent(){if(!contentAction.canAbandon.value||!window.confirm('只清除本页恢复标识，不取消服务器操作。请先核对当前记录再决定是否重新提交。确定放弃本地恢复？'))return;const missing=contentAction.targetMissing.value;if(!contentAction.abandon())return;contentEditing.value=false;checked.value=false;contentOriginal.value=null;if(missing){needsCheck.value=false;actionOpen.value=false;contentCurrent.value=null;targets.value=[];Object.assign(form,{reason:'',tags:'',style:'',ageRange:'',seriesId:'',confirmTitle:''});actionError.value='';message.value='当前记录已不存在，已结束本页恢复。没有取消或重新提交服务器操作。';void load();return;}needsCheck.value=true;actionOpen.value=true;actionError.value='已放弃本地恢复，尚未重新提交。请读取当前作品再决定下一步。';}
function restoreWorkContent(){contentAction.restore();const original=contentAction.pending.value;if(!original||moderationPending.value)return;action.value=original.operation==='curate_work'?'edit':original.operation==='purge_work'?'purge':'trash-restore';targets.value=[{id:original.workId||'',title:'待核对作品'} as Work];needsCheck.value=true;actionOpen.value=true;contentEditing.value=false;contentOriginal.value=null;contentCurrent.value=null;}
function restoreWorkModeration(){const pending=restoreModeration(session.admin?.id||'','works');if(!pending)return;moderationPending.value=pending;action.value=pending.operation.replace('_','-') as Action;targets.value=pending.ids.map(id=>({id,title:'待核对作品'} as Work));needsCheck.value=true;actionOpen.value=true;actionError.value='上次操作结果尚未确认，请查询原操作及当前作品状态。';}
watch([view,status,type],()=>{page.value=1;selection.value=[];rows.value=[];loaded.value=false;void load();});watch(()=>JSON.stringify(form),()=>confirmed.value=false,{flush:'sync'});
watch([()=>session.admin?.id,()=>session.generation],()=>{workEpoch++;listVersion++;detailVersion++;seriesVersion++;rows.value=[];detail.value=null;selection.value=[];targets.value=[];saving.value=false;checking.value=false;needsCheck.value=false;actionOpen.value=false;moderationPending.value=null;moderationOriginal.value=null;originalMissing.value=false;originalRejected.value=false;originalReason.value='';originalMessage.value='';contentEditing.value=false;contentOriginal.value=null;contentCurrent.value=null;Object.assign(form,{reason:'',tags:'',style:'',ageRange:'',seriesId:'',confirmTitle:''});restoreWorkModeration();restoreWorkContent();void load();});
onBeforeRouteLeave(()=>session.signedIn===false||!saving.value&&!checking.value&&!needsCheck.value&&!contentAction.blocked.value);onMounted(()=>{restoreWorkModeration();restoreWorkContent();void load();});onBeforeUnmount(()=>{disposed=true;workEpoch++;listVersion++;detailVersion++;seriesVersion++;contentAction.reset();contentOriginal.value=null;contentCurrent.value=null;Object.assign(form,{reason:'',tags:'',style:'',ageRange:'',seriesId:'',confirmTitle:''});});
</script>
<template><div class="content-admin">
<header class="admin-page-head"><div><p class="admin-eyebrow">CONTENT INVENTORY</p><h2>作品管理</h2><p>查看创作内容与发布快照，按权限管理公开状态和分类。</p></div><button class="admin-secondary" :disabled="loading||saving" @click="load">刷新作品</button></header>
<div class="content-tabs"><button :aria-pressed="view==='active'" :disabled="saving" @click="view='active'">作品列表</button><button :aria-pressed="view==='trash'" :disabled="saving" @click="view='trash'">回收站</button></div>
<form class="console-filters" @submit.prevent="submitSearch"><label>搜索作品<input v-model="query" type="search" placeholder="标题、作者或 ID" /></label><template v-if="view==='active'"><label>作品状态<select v-model="status" :disabled="saving"><option value="all">全部状态</option><option v-for="state in ['draft','pending','published','rejected']" :key="state" :value="state">{{ label(state) }}</option></select></label><label>作品类型<select v-model="type" :disabled="saving"><option value="all">全部类型</option><option v-for="kind in ['book','video','card','image','audio']" :key="kind" :value="kind">{{ label(kind) }}</option></select></label></template><button class="admin-primary" :disabled="saving">搜索</button><span>{{ rows.length }} 个结果</span></form>
<div v-if="error" class="console-error" role="alert">{{ error }}<button @click="load">重试作品列表</button></div><div v-if="message" class="console-message" role="status">{{ message }}</div><div v-if="needsCheck" class="console-error" role="alert">有作品操作结果待核对。<button @click="actionOpen=true">核对操作结果</button></div>
<div v-if="selection.length&&view==='active'" class="console-selection"><span>已选 {{ selection.length }} / 50 个</span><button class="admin-secondary" :disabled="saving" @click="openAction('batch-takedown')">批量下架</button><button class="admin-secondary" :disabled="saving" @click="openAction('batch-restore')">批量恢复公开</button><button @click="selection=[]">清除选择</button></div>
<section class="admin-panel"><p v-if="loading&&!loaded" class="console-empty" role="status">正在读取作品…</p><div v-else-if="visible.length" class="console-table-wrap" tabindex="0" role="region" aria-label="作品列表"><table class="admin-table content-admin-table"><thead><tr><th><input v-if="view==='active'&&session.can('reviews.write')" type="checkbox" class="content-checkbox" aria-label="选择本页作品" :checked="visible.every(row=>selection.includes(row.id))" :disabled="saving" @change="togglePage" />作品</th><th>作者 / 类型</th><th>状态</th><th>{{ view==='trash'?'删除时间':'更新时间' }}</th><th>操作</th></tr></thead><tbody><tr v-for="work in visible" :key="work.id"><td><input v-if="view==='active'&&session.can('reviews.write')" type="checkbox" class="content-checkbox" :aria-label="`选择${work.title}`" :checked="selection.includes(work.id)" :disabled="saving" @change="toggle(work.id)" /><strong>{{ work.title }}</strong><code>{{ work.id }}</code></td><td>{{ work.ownerName }}<small>{{ label(work.type) }} · {{ work.pageCount }} 页</small></td><td>{{ label(work.status) }}</td><td>{{ date(view==='trash'?work.deletedAt:work.updatedAt) }}</td><td><div class="content-actions"><button class="admin-text-btn" @click="openDetail(work)">查看详情</button><template v-if="session.can('works.write')"><button v-if="view==='active'" class="admin-text-btn" :disabled="saving" @click="openAction('edit',work)">标签与分类</button><template v-else><button class="admin-text-btn" @click="openAction('trash-restore',work)">恢复草稿</button><button class="admin-text-btn danger" @click="openAction('purge',work)">彻底删除</button></template></template></div></td></tr></tbody></table></div><p v-else-if="!error" class="console-empty">{{ view==='trash'?'回收站暂无匹配作品。':'暂无匹配作品，请调整搜索条件。' }}</p></section>
<nav v-if="pages>1" class="console-pagination" aria-label="作品分页"><button class="admin-secondary" :disabled="page<=1" @click="page--">上一页</button><span>{{ page }} / {{ pages }}</span><button class="admin-secondary" :disabled="page>=pages" @click="page++">下一页</button></nav>
<AdminModal :open="detailOpen" title="作品详情" width="980px" :busy="saving" @close="detailOpen=false"><div class="content-detail"><p v-if="detailLoading" role="status">读取作品详情…</p><div v-if="detailError" class="console-error" role="alert">{{ detailError }}<button @click="loadDetail">重试详情</button></div><template v-if="detail"><h3>{{ detail.work.title }}</h3><dl><dt>作者</dt><dd>{{ detail.work.ownerName }} · {{ detail.work.ownerId }}</dd><dt>状态 / 类型</dt><dd>{{ label(detail.work.status) }} · {{ label(detail.work.type) }}</dd><dt>互动统计</dt><dd>{{ detail.work.viewCount }} 阅读 · {{ detail.work.likeCount }} 喜欢 · {{ detail.work.favoriteCount }} 收藏</dd></dl>
<template v-if="session.can('works.preview')"><div class="content-tabs"><button :aria-pressed="previewMode==='draft'" @click="previewMode='draft'">当前创作内容</button><button :disabled="!detail.publication" :aria-pressed="previewMode==='snapshot'" @click="previewMode='snapshot'">最新发布快照</button></div><template v-if="previewMode==='snapshot'&&detail.publication"><p>快照 {{ detail.publication.id }} · {{ label(detail.publication.status) }} · 版本 {{ detail.publication.revision }}</p><ContentPreview :pages="detail.publication.pages||[]" label="发布快照" /></template><template v-else><ContentPreview v-if="detail.document" :pages="detail.document.pages" label="创作草稿" /><template v-else-if="detail.video"><p class="content-text">{{ detail.video.script }}</p><article v-for="shot in detail.video.shots" :key="shot.id"><img v-if="shot.imageUrl" class="content-media" v-media-src="shot.imageUrl" alt="视频镜头" /><p>{{ shot.narration }} · {{ shot.duration }} 秒</p></article></template><template v-else-if="detail.cardSet"><article v-for="card in detail.cardSet.cards" :key="card.id"><h3>{{ card.name }}</h3><img v-if="card.imageUrl" class="content-media" v-media-src="card.imageUrl" :alt="card.name" /><p>{{ card.backstory }}</p></article></template><p v-else>尚无结构化页面。</p><details v-if="detail.book"><summary>查看故事与创作结构</summary><p>{{ detail.book.synopsis }}</p><p>{{ detail.book.story }}</p><span>{{ detail.book.characters?.length||0 }} 个角色 · {{ detail.book.shots?.length||0 }} 组分镜</span></details></template></template><p v-else class="content-notice">当前角色可查看作品资料，内容预览需要相应权限。</p></template></div><template #footer><button class="admin-secondary" @click="detailOpen=false">关闭</button><template v-if="detail&&!detail.work.deletedAt"><button v-if="detail.publicPublicationId&&session.can('reviews.write')" class="admin-secondary danger" :disabled="saving" @click="openAction('takedown',detail.work)">下架作品</button><button v-if="detail.restorablePublicationId&&session.can('reviews.write')" class="admin-secondary" :disabled="saving" @click="openAction('restore',detail.work)">恢复公开</button><a v-if="detail.publicPublicationId" class="admin-primary" :href="`${SITE_BASE_URL}/read/${encodeURIComponent(detail.publicPublicationId)}`" target="_blank" rel="noopener">查看公开作品</a></template></template></AdminModal>
<AdminModal :open="actionOpen&&(!contentAction.needsCheck.value||contentEditing)" :title="actionTitle" width="720px" :busy="saving||checking||contentBusy||needsCheck&&!contentEditing" @close="actionOpen=false"><div class="content-detail"><ul class="content-targets"><li v-for="work in targets" :key="work.id">{{ work.title }} · {{ work.id }}</li></ul><div v-if="actionError" class="console-error" role="alert">{{ actionError }}</div>
<div v-if="contentEditing" class="content-notice" role="status"><p>请填写上次修改的资料，再主动重试原操作。仍使用原操作标识和原版本；输入不同可能提示冲突。</p><button class="admin-secondary" :disabled="contentBusy" @click="inspectContent">查询原内容操作</button><button class="admin-secondary" :disabled="contentBusy" @click="contentEditing=false">返回操作核对</button><button v-if="contentAction.canAbandon.value" class="admin-secondary" :disabled="contentBusy" @click="abandonContent">放弃本地恢复</button></div>
<template v-if="needsCheck&&!contentEditing"><button class="admin-secondary" :disabled="checking||saving" @click="inspect">查询受影响作品</button><p v-if="originalMessage" class="content-notice" role="status">{{ originalMessage }}</p><ul><li v-for="line in inspection" :key="line">{{ line }}</li></ul><template v-if="moderationPending&&originalMissing&&!moderationOriginal"><label class="admin-field"><span>上次相同的操作说明</span><textarea v-model="originalReason" rows="3" maxlength="200" :disabled="saving||checking" /></label><button class="admin-secondary" :disabled="saving||checking||!originalReason.trim()" @click="retryOriginal">使用原操作重试</button></template><button class="admin-primary" :disabled="!checked||checking||saving" @click="accept">已核对，更新显示</button><button v-if="action==='edit'&&checked&&contentCurrent" class="admin-secondary" :disabled="checking||saving" @click="keepContentDraft">保留本页资料继续编辑</button></template>
<template v-else-if="contentOriginal"><p class="content-notice" role="status">原操作已确认，提交时间 {{ date(contentOriginal.updatedAt) }}。本页输入仍然保留；继续修改需要重新核对当前版本并明确提交。</p><dl v-if="contentOriginal.work"><dt>原分类</dt><dd>{{ (contentOriginal.work.tags||[]).join('、')||'无标签' }} · {{ contentOriginal.work.style||'未设置风格' }}</dd></dl><p v-if="contentCurrent">服务器当前：{{ contentCurrent.title }} · {{ label(contentCurrent.status) }} · {{ date(contentCurrent.updatedAt) }}</p></template>
<template v-else-if="batch"><strong>{{ message }}</strong><ul><li v-for="line in batch.errors" :key="line">{{ line }}</li></ul></template><template v-else><fieldset class="content-fields" :disabled="saving||checking||contentBusy"><template v-if="action==='edit'"><p class="content-notice">仅修改作品分类。已发布快照保持原内容，新的分类随后续发布生效。</p><label class="admin-field"><span>标签，最多 12 个</span><input v-model="form.tags" placeholder="用逗号分隔" /></label><label class="admin-field"><span>风格</span><input v-model="form.style" maxlength="40" /></label><label class="admin-field"><span>适龄说明</span><input v-model="form.ageRange" maxlength="20" /></label><label class="admin-field"><span>同作者系列</span><select v-model="form.seriesId" :disabled="seriesLoading||!!seriesError"><option value="">不加入系列</option><option v-for="row in ownedSeries" :key="row.series.id" :value="row.series.id">{{ row.series.title }}</option></select></label><div v-if="seriesError" class="console-error" role="alert">{{ seriesError }}<button @click="loadSeries">重试系列</button></div></template><template v-else><p class="content-notice">{{ action.includes('restore')? '从回收站恢复不会公开作品；恢复公开只使用曾经审核通过的撤回快照。':action==='purge'?'彻底删除不可撤销。关联实体订单、存证或执行中任务时服务器会拒绝删除。':'下架会停止该作品全部公开快照，并撤销尚未完成的发布审核。' }}</p>
<label v-if="!['purge','trash-restore'].includes(action)" class="admin-field"><span>操作说明</span><textarea v-model="form.reason" rows="3" maxlength="200" /></label><label v-if="action==='purge'" class="admin-field"><span>输入完整作品标题</span><input v-model="form.confirmTitle" /></label></template><label class="console-check"><input v-model="confirmed" type="checkbox" /><span>已核对上述作品和操作内容，确认执行。</span></label></fieldset></template></div><template #footer><button class="admin-secondary" :disabled="saving||checking||contentBusy||needsCheck" @click="actionOpen=false">关闭</button><template v-if="contentOriginal"><button v-if="action==='edit'&&contentCurrent" class="admin-secondary" :disabled="contentBusy" @click="keepContentDraft">保留本页资料继续编辑</button><button class="admin-primary" :disabled="contentBusy" @click="accept">已核对，结束操作</button></template><button v-else-if="(!needsCheck||contentEditing)&&!batch" class="admin-primary" :disabled="saving||checking||contentBusy||!confirmed||contentEditing&&!contentAction.canRetry.value" @click="execute">{{ saving||contentBusy?'处理中…':contentEditing?'使用重填资料重试原操作':'确认执行' }}</button></template></AdminModal>
<ContentRecovery :open="contentRecoveryOpen" :busy="contentBusy||checking" :error="contentAction.error.value" :can-retry="contentAction.canRetry.value" :needs-input="contentAction.needsInput.value" :can-abandon="contentAction.canAbandon.value" :target-missing="contentAction.targetMissing.value" :target="targets[0]?.title||contentAction.pending.value?.workId" @inspect="inspectContent" @retry="retryContent" @edit="editContent" @abandon="abandonContent" />
</div></template>
