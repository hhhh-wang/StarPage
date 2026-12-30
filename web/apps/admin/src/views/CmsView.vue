<script setup lang="ts">
import {computed,onBeforeUnmount,onMounted,reactive,ref,watch} from 'vue';
import {onBeforeRouteLeave} from 'vue-router';
import {ApiError,formatApiError} from '@starpage/api-client';
import AdminIcon from '../components/AdminIcon.vue';
import AdminModal from '../components/AdminModal.vue';
import CmsRichEditor from '../components/CmsRichEditor.vue';
import ActivityRoster from './cms/ActivityRoster.vue';
import ContentRecovery from '../components/ContentRecovery.vue';
import {useAdminContentOperations,type AdminContentReceipt} from '../lib/content-operations';
import {api,API_BASE_URL,SITE_BASE_URL} from '../lib/api';
import {downloadFile} from '../lib/download';
import {useAdminSession} from '../stores/session';
import type {Article, ArticleInput, ArticleReviewInput} from '../types';
import {localDate,isoDate,date,integer} from './billing/values';
import {tabs,fields,label,normalize,type Tab,type Row,type Data,type Field} from './cms/schema';
import {safeURL,cleanHTML,previewHTML} from './cms/rich-text';
import './cms/console.css';

type Mode='create'|'edit'|'detail'|'delete'|'review'|'withdraw'|'reply'|'feedback-status';
type Pending={tab:Tab;recordId:string;operation:Exclude<Mode,'detail'>};
const session=useAdminSession();
const active=ref<Tab>('articles'),query=ref(''),status=ref('all'),page=ref(1),message=ref('');
const articleType = ref('all');
const articleTypes = fields.articles.find(field => field.key === 'type')?.options || [];
const canPublishArticle = computed(() => session.can('cms.publish') || session.can('cms.review'));
const errorNotice = ref<HTMLElement | null>(null);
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
const hasFilters = computed(() => !!query.value.trim() || status.value !== 'all' || articleType.value !== 'all');
const filtered = computed(() => {
  const keyword = query.value.trim().toLowerCase();
  return rows[active.value].filter(row => {
    if (status.value !== 'all' && rowState(row) !== status.value) return false;
    if (active.value === 'articles' && articleType.value !== 'all' && row.data.type !== articleType.value) return false;
    if (!keyword) return true;
    const articleFields = active.value === 'articles' ? [row.data.slug, row.data.liveTitle, row.data.liveSlug] : [];
    return [row.name, row.id, summary(row), ...articleFields].join(' ').toLowerCase().includes(keyword);
  });
});
const pages=computed(()=>Math.max(1,Math.ceil(filtered.value.length/20)));
const visible=computed(()=>filtered.value.slice((page.value-1)*20,page.value*20));
const snapshot=computed(()=>JSON.stringify({form,content:content.value,selectedWorks:selectedWorks.value}));
const dirty=computed(()=>mode.value!=='detail'&&snapshot.value!==original.value);
const modalTitle = computed(() => {
  if (needsCheck.value) return `核对${sourceTab.value.label}操作结果`;
  if (mode.value === 'withdraw') return '撤回线上版本';
  if (mode.value === 'review') return '文章审核';
  if (mode.value === 'reply') return '回复用户反馈';
  if (mode.value === 'feedback-status') return '变更反馈状态';
  return ({create: '新建', edit: '编辑', delete: '删除', detail: '查看'})[mode.value] + sourceTab.value.label;
});
const editorFields = computed<Field[]>(() => {
  if (mode.value === 'withdraw') return [];
  if (mode.value === 'review') return [
    { key: 'action', label: '审核决定', required: true, type: 'select', options: [{ value: '', label: '请选择' }, { value: 'approve', label: '通过' }, { value: 'reject', label: '驳回' }] },
    { key: 'note', label: '审核说明', required: true, type: 'textarea', max: 200 },
  ];
  if (mode.value === 'reply') return [{ key: 'reply', label: '本次回复', required: true, type: 'textarea', max: 2000 }];
  if (mode.value === 'feedback-status') return [
    { key: 'status', label: '处理状态', type: 'select', options: ['pending', 'processing', 'resolved', 'rejected'].map(value => ({ value, label: label(value) })) },
  ];
  return fields[source.value];
});
const editing = computed(() => mode.value === 'create' || mode.value === 'edit');
const inputLocked = computed(() => source.value === 'series' ? seriesInputLocked.value : locked.value);
const editorGroups = computed(() => {
  const items = editorFields.value;
  if (!editing.value || !['articles', 'activities'].includes(source.value)) {
    return [{ key: 'form', title: '', fields: items }];
  }
  const article = source.value === 'articles';
  const settings = article ? ['status', 'scheduledAt'] : ['location', 'startAt', 'endAt', 'capacity', 'status', 'featured'];
  const extras = article ? ['slug', 'coverUrl', 'seoKeywords', 'tags'] : ['allowSubmissions', 'judgingCriteria'];
  return [
    { key: 'main', title: article ? '文章信息' : '活动介绍', fields: items.filter(field => !settings.includes(field.key) && !extras.includes(field.key)) },
    { key: 'settings', title: article ? '发布设置' : '时间与报名', fields: items.filter(field => settings.includes(field.key)) },
    { key: 'extras', title: article ? '封面与搜索' : '赛事投稿', fields: items.filter(field => extras.includes(field.key)) },
  ];
});
const modalWidth = computed(() => {
  if (needsCheck.value || seriesOriginal.value) return '720px';
  if (mode.value === 'delete' || mode.value === 'withdraw' || source.value === 'feedback' && mode.value !== 'detail') return '580px';
  if (editing.value && editorGroups.value.length > 1) return '1160px';
  if (source.value === 'articles' || source.value === 'topics') return '980px';
  return '780px';
});
const articlePreview = computed(() => source.value === 'articles' && (mode.value === 'detail' || mode.value === 'review'));
const liveArticleURL = computed(() => publicArticleURL(target.value?.data.liveSlug));
const canPublishSavedArticle = computed(() => canPublishArticle.value && !!target.value
  && ['draft', 'scheduled'].includes(target.value.data.status) && !isArticleAuthor(target.value));
const originalArticle = computed(() => original.value
  ? JSON.parse(original.value) as { form: Record<string, string>; content: string }
  : null);
const publishingEdits = computed(() => {
  if (source.value !== 'articles' || !editing.value || !['published', 'scheduled'].includes(form.status)) return false;
  const saved = originalArticle.value;
  if (!saved || content.value !== saved.content) return true;
  return fields.articles.some(({ key }) => key !== 'status' && key !== 'scheduledAt' && form[key] !== saved.form[key]);
});
const articleNotice = computed(() => {
  if (publishingEdits.value) return '稿件内容已修改。请先保存草稿或提交审核，再由其他审核员发布。';
  const current = target.value?.data;
  const live = current?.liveRevision;
  const visibility = live ? `发布前，读者仍可阅读线上 v${live}。` : '发布前仅后台可见。';
  switch (form.status) {
    case 'published':
      return `立即发布稿件 v${current?.revision}${live ? '，替换线上 v' + live : ''}。作者、编辑人和送审人需交由他人发布。`;
    case 'scheduled':
      return `按本地时间填写未来排期，届时发布稿件 v${current?.revision}。${visibility}`;
    case 'review':
      return `请交由其他审核员审核。通过后按排期发布，未设置或已过期则立即发布。${visibility}`;
    default:
      if (current?.status === 'published') return `保存后生成独立草稿，读者仍可阅读线上 v${live}。`;
      return (current?.scheduledAt ? '保存后取消原排期。' : '') + visibility;
  }
});
const previewFailed = ref(false);
const canResumeArticle = computed(() => {
  if (source.value !== 'articles' || !needsCheck.value || !checked.value || !editing.value || !dirty.value) return false;
  if (!canOperate('articles', mode.value, target.value)) return false;
  if (mode.value === 'create') return true;
  const current = inspected.value[0];
  return !!current && current.id === target.value?.id && current.data.updatedAt === target.value.data.updatedAt
    && current.data.revision === target.value.data.revision;
});
const availableWorks=computed(()=>works.value.filter(row=>`${row.title} ${row.ownerName} ${row.id}`.toLowerCase().includes(workQuery.value.trim().toLowerCase())));
const inspectionRows=computed(()=>inspected.value.filter(row=>`${row.name} ${row.id}`.toLowerCase().includes(inspectionQuery.value.trim().toLowerCase())));
const mediaBase=(()=>{const pageURL=window.location?.href||'https://admin.example.invalid/';try{const url=new URL(API_BASE_URL||'/',pageURL);if(['http:','https:'].includes(url.protocol)&&!url.username&&!url.password)return url.href;}catch{}return new URL('/',pageURL).href;})();
const feedbackAttachments=computed(()=>(Array.isArray(target.value?.data.images)?target.value!.data.images:[]).map((url:unknown,index:number)=>({index,url:assetURL(url)})));

function identity(){return `${session.admin?.id||''}:${session.generation||0}`;}
function canRead(tab:Tab){return session.signedIn!==false&&session.can(tabs.find(item=>item.key===tab)!.read);}
function isArticleAuthor(row?: Row | null) {
  return !!row?.data.authorId && row.data.authorId === session.admin?.id;
}
function canOperate(tab: Tab, operation: Mode, row?: Row | null) {
  if (!canRead(tab)) return false;
  if (operation === 'detail') return true;
  if (operation === 'review') return tab === 'articles' && row?.data.status === 'review' && session.can('cms.review') && !isArticleAuthor(row);
  if (operation === 'withdraw') return tab === 'articles' && !!row?.data.liveRevision && canPublishArticle.value;
  return session.can(tabs.find(item => item.key === tab)!.write);
}
function recoveryKey(){return session.admin?.id?`starpage.admin.pendingCms.${session.admin.id}`:'';}
function persistPending(value:Pending|null){
  const key=recoveryKey();if(!key)return;
  try{if(value)sessionStorage.setItem(key,JSON.stringify(value));else sessionStorage.removeItem(key);}catch{}
}
function restorePending(){
  const key=recoveryKey();if(!key)return;
  try{
    const value=JSON.parse(sessionStorage.getItem(key)||'null');
    if(!value||!tabs.some(tab=>tab.key===value.tab)||typeof value.recordId!=='string'||value.recordId.length>200||!['create','edit','delete','review','withdraw','reply','feedback-status'].includes(value.operation))return;
    if (value.tab === 'articles' && !canRead('articles')) return;
    if (value.operation === 'withdraw' && (value.tab !== 'articles' || !value.recordId)) return;
    pending.value={tab:value.tab,recordId:value.recordId,operation:value.operation};source.value=value.tab;mode.value=value.operation;
    needsCheck.value=true;modalOpen.value=true;checked.value=false;target.value=null;original.value=snapshot.value;
    actionError.value='上次操作结果未确认，请读取该分区的服务器记录并核对；本页不会自动重发操作。';
  }catch{}
}
function options(field: Field) {
  const items = field.options || [];
  if (source.value !== 'articles' || field.key !== 'status') return items;
  return items.filter(({ value }) => {
    if (value === 'published' || value === 'scheduled') return canPublishSavedArticle.value;
    return value === 'draft' || value === 'review';
  });
}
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
  if (mode.value === 'withdraw') {
    content.value = '';
    selectedWorks.value = [];
    original.value = snapshot.value;
    return;
  }
  for(const field of editorFields.value)form[field.key]=String(data[field.key]??(field.type==='number'?0:field.boolean?field.key==='enabled':field.type==='select'?field.options?.[0]?.value||'':''));
  if(Array.isArray(data.tags))form.tags=data.tags.join('、');
  if (source.value === 'articles' && editing.value) {
    if (data.status === 'published' || data.status === 'rejected') form.status = 'draft';
    if (data.status === 'scheduled' && !canPublishSavedArticle.value) form.status = 'review';
    form.scheduledAt = localDate(data.scheduledAt);
  }
  if(source.value==='activities'){form.startAt=localDate(data.startAt);form.endAt=localDate(data.endAt);}
  if(source.value==='tags'&&!row){form.color='#6D4C91';form.category='主题';}
  content.value=String(data.content||'');selectedWorks.value=[...(Array.isArray(data.workIds)?data.workIds:[])];
  if(mode.value==='review'){form.action='';form.note='';}if(mode.value==='reply')form.reply='';
  original.value=snapshot.value;
}
function open(nextMode:Mode,row?:Row){
  if(busy.value||rosterOpen.value)return;if(needsCheck.value){modalOpen.value=true;return;}
  if (!canOperate(active.value, nextMode, row) || modalOpen.value && dirty.value) return;
  invalidateCatalog();editorVersion++;source.value=active.value;mode.value=nextMode;
  target.value=row?{...row,data:JSON.parse(JSON.stringify(row.data))}:null;resetForm(row);
  if (source.value === 'articles') message.value = '';
  confirmed.value=false;deleteName.value='';actionError.value='';checked.value=false;inspected.value=[];inspectionQuery.value='';
  reloadPreview();attachmentErrors.value=[];modalOpen.value=true;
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
function articleUpdatedAt(): string {
  const updatedAt = target.value?.data.updatedAt;
  if (!target.value?.id || typeof updatedAt !== 'string' || !Number.isFinite(Date.parse(updatedAt))) {
    throw new Error('缺少稿件更新时间，请刷新列表后重新打开文章。');
  }
  return updatedAt;
}
function prepareBody():Data{
  if(mode.value==='delete')return {};
  if (mode.value === 'withdraw') {
    if (dirty.value || !target.value?.data.liveRevision) throw new Error('请关闭编辑器，从列表重新选择要撤回的线上版本。');
    return { withdrawPublished: true, expectedUpdatedAt: articleUpdatedAt() } satisfies ArticleInput;
  }
  const body:Data={};
  for(const field of editorFields.value){
    const value = String(form[field.key] ?? '').trim();
    if (field.required && !value) throw new Error(`请${field.type === 'select' ? '选择' : '填写'}${field.label}。`);
    if (field.max && Array.from(value).length > field.max) throw new Error(`${field.label}最多 ${field.max} 个字符。`);
    if(field.boolean&&!['true','false'].includes(value))throw new Error(`请选择${field.label}。`);
    if(field.type==='select'&&!options(field).some(option=>option.value===value))throw new Error(`请选择有效的${field.label}。`);
    body[field.key]=field.type==='number'?integer(value,0,field.key==='capacity'?1000000:9999):field.type==='datetime-local'?(target.value&&value===localDate(target.value.data[field.key])?target.value.data[field.key]||null:isoDate(value)):field.boolean?value==='true':value;
  }
  if(source.value==='articles'&&['create','edit'].includes(mode.value)){
    if (publishingEdits.value) throw new Error(articleNotice.value);
    // 原稿只改发布设置时保留服务端净化后的正文，避免浏览器重新序列化导致内容版号变化。
    body.content = target.value && content.value === target.value.data.content ? content.value : cleanHTML(content.value);
    if (Array.from(body.content).length > 100000) throw new Error('文章正文超过 100000 个字符。');
    if(body.slug&&!/^[a-zA-Z0-9_-]+$/.test(body.slug))throw new Error('文章短链接只支持字母、数字、连字符与下划线。');
    if (!['review', 'scheduled'].includes(body.status)) body.scheduledAt = null;
    if (body.status === 'scheduled' && !body.scheduledAt) throw new Error('定时发布需要填写计划发布时间。');
    if (body.scheduledAt && !(Date.parse(body.scheduledAt) > Date.now())) throw new Error('请设置未来的发布时间，或清空待审核稿件的排期。');
    if (mode.value === 'edit') body.expectedUpdatedAt = articleUpdatedAt();
  }
  if (mode.value === 'review') {
    return {
      action: body.action,
      note: body.note,
      expectedUpdatedAt: articleUpdatedAt(),
      expectedRevision: target.value?.data.revision,
    } satisfies ArticleReviewInput;
  }
  if(source.value==='series'&&mode.value==='edit')body.expectedUpdatedAt=target.value?.data.updatedAt;
  if(source.value==='activities'&&['create','edit'].includes(mode.value)&&(!body.startAt||!body.endAt||Date.parse(body.endAt)<=Date.parse(body.startAt)))throw new Error('活动结束时间必须晚于开始时间。');
  if(['create','edit'].includes(mode.value)){
    if (form.tags !== undefined) {
      const savedTags = target.value?.data.tags;
      body.tags = source.value === 'articles' && Array.isArray(savedTags) && form.tags === savedTags.join('、')
        ? savedTags
        : form.tags.split(/[、,，]/).map(value => value.trim()).filter(Boolean);
      if (source.value === 'articles' && (body.tags.length > 12 || body.tags.some((tag: string) => Array.from(tag).length > 20))) throw new Error('文章最多 12 个标签，每个标签不超过 20 个字符。');
      if (source.value === 'series' && body.tags.length > 8) throw new Error('系列最多 8 个标签。');
    }
    for(const key of ['coverUrl','imageUrl'])if(body[key]&&!safeURL(body[key],true))throw new Error('图片地址格式无效。');
    if(body.link&&(!body.link.startsWith('/')||body.link.startsWith('//')||/[\\\s]/.test(body.link)))throw new Error('跳转地址须为安全的站内路径。');
    if(source.value==='tags'&&!/^#[0-9a-fA-F]{6}$/.test(body.color))throw new Error('颜色需为 #RRGGBB。');
    if(source.value==='topics'){if(catalogError.value||catalogLoading.value||suggesting.value||!selectedWorks.value.length)throw new Error('请成功读取目录并选择至少一个专题作品，等待推荐完成。');body.workIds=[...selectedWorks.value];}
  }
  return body;
}
function applyArticleResult(article: Article | undefined, operation: Mode) {
  if (!article?.id || target.value && article.id !== target.value.id || !article.status || !article.updatedAt) {
    throw new Error('文章回执缺少对应稿件信息。');
  }
  const [row] = normalize('articles', [article]);
  if (operation === 'withdraw' && (row.data.liveRevision || article.scheduledAt || article.status === 'scheduled')) {
    throw new Error('撤回结果仍显示线上版本或排期。');
  }
  rows.articles = [row, ...rows.articles.filter(item => item.id !== row.id)];
  if (active.value === 'articles') page.value = Math.min(page.value, pages.value);
  const state = `稿件 v${row.data.revision} · ${label(row.data.status)}`;
  if (operation === 'withdraw') return `已撤回线上版本。${state}。`;
  const result = operation === 'review' ? '审核已完成' : '文章已保存';
  return `${result}。${state}，${liveVersion(row.data)}。`;
}
async function save(){
  if (!modalOpen.value || busy.value || locked.value && !seriesEditing.value || mode.value === 'detail' || !canOperate(source.value, mode.value, target.value)) return;
  if(!confirmed.value){actionError.value='请确认当前内容、状态和操作影响。';return;}
  if(mode.value==='delete'&&deleteName.value!==target.value?.name){actionError.value='请输入完整内容名称确认删除。';return;}
  let body:Data;try{body=prepareBody();}catch(failure){actionError.value=formatApiError(failure);return;}
  if(source.value==='series'){if(mode.value!=='edit'){actionError.value='系列仅支持整理已有资料。';return;}await saveSeries(body);return;}
  const tab=source.value,operation=mode.value,account=identity(),editor=editorVersion;
  const path='/api/admin/v1'+sourceTab.value.path+(target.value?'/'+encodeURIComponent(target.value.id):'');
  saving.value=true;actionError.value='';invalidateCatalog();versions[tab]=(versions[tab]||0)+1;loading[tab]=false;
  pending.value={tab,recordId:target.value?.id||'',operation};persistPending(pending.value);
  try{
    let article: Article | undefined;
    if (tab === 'articles') {
      if (operation === 'review') article = await api.post<Article>(path + '/review', body);
      else if (operation === 'create') article = await api.post<Article>(path, body);
      else article = await api.patch<Article>(path, body);
    } else if (operation === 'delete') await api.delete(path);
    else if (operation === 'reply') await api.post(path + '/reply', body);
    else if (operation === 'feedback-status') await api.patch(path + '/status', body);
    else if (operation === 'create') await api.post(path, body);
    else await api.patch(path, body);
    if(disposed||identity()!==account||editor!==editorVersion)return;
    message.value = tab === 'articles' ? applyArticleResult(article, operation) : '操作已保存，请以最新记录的状态为准。';
    persistPending(null);pending.value=null;modalOpen.value=false;original.value=snapshot.value;
  }catch(failure){
    if(disposed||identity()!==account||editor!==editorVersion)return;
    needsCheck.value=!(failure instanceof ApiError)||failure.commitUnconfirmed||failure.status>=500||failure.status===409;
    checked.value=false;inspected.value=[];actionError.value=needsCheck.value?'结果未确认或记录已变化，请先查询核对，不要直接重复提交。':formatApiError(failure);
    if (tab === 'articles') {
      confirmed.value = false;
      if (failure instanceof ApiError && failure.status === 409) {
        actionError.value = `${formatApiError(failure)}。请读取最新稿件，核对版号、线上版本和排期。`;
      }
    }
    if(!needsCheck.value){persistPending(null);pending.value=null;}
  }finally{if (tab !== 'articles' || editor === editorVersion) saving.value = false;}
  if(!disposed&&identity()===account&&!needsCheck.value&&!actionError.value)await load(tab);
}
async function inspect(){
  if(busy.value||!needsCheck.value||!pending.value)return;
  const operation={...pending.value},account=identity(),editor=editorVersion;
  if(!canRead(operation.tab)){actionError.value='当前账号没有该分区的读取权限，无法核对操作结果。';return;}
  checking.value=true;checked.value=false;actionError.value='';inspected.value=[];versions[operation.tab]=(versions[operation.tab]||0)+1;loading[operation.tab]=false;
  try{const data=await fetchRows(operation.tab);if(disposed||identity()!==account||editor!==editorVersion||!needsCheck.value||!canRead(operation.tab))return;
    rows[operation.tab]=data;loaded[operation.tab]=true;inspected.value=operation.recordId?data.filter(row=>row.id===operation.recordId):data;
    if (operation.tab === 'articles') {
      errors.articles = '';
      if (active.value === 'articles') page.value = Math.min(page.value, pages.value);
    }
    if(operation.tab==='series')seriesCurrent.value=data.find(row=>row.id===operation.recordId)||null;
    inspectionQuery.value=operation.recordId?'':form.title||form.name||form.question||'';checked.value=true;
  }catch(failure){if(!disposed&&identity()===account&&editor===editorVersion)actionError.value=formatApiError(failure);}
  finally{if (operation.tab !== 'articles' || editor === editorVersion) checking.value = false;}
}
function accept(resumeArticle = false) {
  if (!needsCheck.value || !checked.value || busy.value || resumeArticle && !canResumeArticle.value) return;
  persistPending(null);
  pending.value = null;
  needsCheck.value = false;
  checked.value = false;
  confirmed.value = false;
  actionError.value = '';
  if (resumeArticle) return;
  modalOpen.value = false;
  original.value = snapshot.value;
  message.value = '已读取服务器结果，继续修改请从最新列表重新打开记录。';
  restoreSeriesContent();
  void load(source.value);
}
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
function rowState(row: Row): string {
  if (row.data.status) return row.data.status;
  if (typeof row.data.enabled === 'boolean') return row.data.enabled ? 'enabled' : 'disabled';
  return '';
}
function stateLabel(state: string) {
  if (state === 'enabled') return '启用';
  if (state === 'disabled') return '停用';
  return label(state);
}
function optionLabel(tab: Tab, key: string, value: string) {
  return fields[tab].find(field => field.key === key)?.options?.find(option => option.value === value)?.label || value;
}
function rowType(row: Row) {
  const data = row.data;
  if (data.placement) return optionLabel('banners', 'placement', data.placement);
  if (active.value === 'notices') return optionLabel('notices', 'level', data.level);
  return label(data.type || data.category || data.kind || '');
}
function clearFilters() {
  query.value = '';
  status.value = 'all';
  articleType.value = 'all';
  page.value = 1;
}
function reloadPreview() {
  previewFailed.value = false;
  previewVersion.value++;
}
function retryCover(url: string) {
  coverErrors.value = coverErrors.value.filter(value => value !== url);
}
function assetURL(value:unknown){return typeof value==='string'&&safeURL(value,true)?new URL(value,mediaBase).href:'';}
function cover(row:Row){return assetURL(row.data.coverUrl||row.data.imageUrl);}
function lastReply(row:Row){return row.data.replies?.at(-1)?.body||row.data.reply||'';}
function openTagToggle(row:Row){open('edit',row);if(target.value?.id===row.id&&modalOpen.value&&!locked.value)form.enabled=String(!row.data.enabled);}
function publicArticleURL(slug?: string) {
  if (!slug || !/^[A-Za-z0-9_-]+$/.test(slug)) return '';
  try {
    const url = new URL('/blog/' + encodeURIComponent(slug), SITE_BASE_URL);
    return safeURL(url.href) ? url.href : '';
  } catch { return ''; }
}
function liveVersion(article: Data) {
  return article.liveRevision ? `线上 v${article.liveRevision}` : '暂无线上版本';
}
function articleSchedule(article: Data) {
  if (article.status === 'review' && article.scheduledAt) return `待审排期 ${date(article.scheduledAt)}`;
  if (article.status !== 'scheduled') return '';
  if (!article.scheduledAt) return '排期缺少发布时间，请核对稿件。';
  const hint = Date.parse(article.scheduledAt) <= Date.now() ? '，已到期，请刷新核对发布结果' : '';
  return `计划发布 ${date(article.scheduledAt)}${hint}`;
}
function retryAttachment(url:string){attachmentErrors.value=attachmentErrors.value.filter(value=>value!==url);attachmentVersion.value++;}
const detailFields: Record<string, string> = {
  status: '状态', type: '类型', authorName: '作者', slug: '短链接', category: '分类', color: '标签颜色', usageCount: '引用作品',
  subtitle: '副标题', summary: '摘要', description: '说明', level: '级别', kind: '活动类型', location: '活动地点',
  startAt: '开始时间', endAt: '结束时间', capacity: '名额', signupCount: '占用人数', allowSubmissions: '开放赛事投稿',
  judgingCriteria: '评审规则', enabled: '已启用', featured: '推荐', sort: '排序', link: '跳转路径', placement: '位置',
  question: '问题', answer: '答案', body: '正文', content: '内容', contact: '联系方式', userName: '提交人', reply: '最近回复',
  published: '已发布作品', drafts: '草稿作品', seoKeywords: 'SEO 关键词', tags: '标签', reviewNote: '审核意见', reviewedBy: '审核人',
  submittedAt: '提交时间', reviewedAt: '审核时间', scheduledAt: '计划发布', publishedAt: '发布时间', createdAt: '创建时间', updatedAt: '更新时间',
};
const details = computed(() => {
  const data = target.value?.data;
  if (!data) return [];
  return Object.keys(detailFields).filter(key => key in data && !(source.value === 'articles' && ['content', 'status', 'slug', 'scheduledAt'].includes(key)));
});
function detailValue(key: string, value: unknown) {
  if (key.endsWith('At')) return typeof value === 'string' && value.startsWith('0001-') ? '—' : date(value);
  if (typeof value === 'boolean') return value ? '是' : '否';
  if (Array.isArray(value)) return value.join('、') || '—';
  if (key === 'capacity' && value === 0) return '不限';
  if (key === 'status' || key === 'type') return label(value);
  return optionLabel(source.value, key, String(value ?? '')) || '—';
}
function plainExcerpt(html: string) {
  if (!html) return '';
  const doc = new DOMParser().parseFromString(html, 'text/html');
  for (const node of doc.body.querySelectorAll('script, style, template')) node.remove();
  return doc.body.textContent?.trim().slice(0, 160) || '';
}
const seoSummary = computed(() => form.summary?.trim() || plainExcerpt(content.value) || '尚未填写摘要或正文。');
const excerpts = computed(() => visible.value.map(row => {
  if (active.value === 'articles' && !row.data.summary) return plainExcerpt(row.data.content || '');
  return summary(row).slice(0, 120);
}));
function beforeUnload(event:BeforeUnloadEvent){if(busy.value||needsCheck.value||seriesAction.blocked.value||modalOpen.value&&dirty.value){event.preventDefault();event.returnValue='';}}
watch(active, () => {
  clearFilters();
  message.value = '';
  downloadError.value = '';
  void load();
});
watch([query, status, articleType], () => page.value = 1);
watch(actionError, value => { if (value) errorNotice.value?.focus(); }, { flush: 'post' });
watch(snapshot,()=>confirmed.value=false,{flush:'sync'});
watch(tagID,()=>{suggestionVersion++;suggesting.value=false;suggestionError.value='';},{flush:'sync'});
watch(modalOpen,open=>{if(!open){editorVersion++;invalidateCatalog();}});
watch(() => canRead('articles') ? identity() : '', account => {
  versions.articles = (versions.articles || 0) + 1;
  rows.articles = [];
  loading.articles = false;
  loaded.articles = false;
  errors.articles = '';
  if (source.value === 'articles') {
    editorVersion++;
    modalOpen.value = false;
    discardOpen.value = false;
    saving.value = false;
    checking.value = false;
    needsCheck.value = false;
    checked.value = false;
    pending.value = null;
    inspected.value = [];
    inspectionQuery.value = '';
    confirmed.value = false;
    target.value = null;
    mode.value = 'detail';
    resetForm();
    if (account) restorePending();
  }
  if (active.value === 'articles') {
    message.value = '';
    clearFilters();
    if (account) void load('articles');
  }
});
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
      <h2>内容运营</h2>
      <div v-if="availableTabs.length" class="admin-head-actions">
        <button class="admin-secondary" :disabled="loading[active] || locked" @click="load()">
          <AdminIcon name="refresh" :size="17" />刷新当前分区
        </button>
        <button
          v-if="currentTab.create && session.can(currentTab.write) && canRead(active)"
          class="admin-primary" :disabled="locked || rosterOpen" @click="open('create')"
        >
          <AdminIcon name="plus" :size="17" />新建{{ currentTab.label }}
        </button>
      </div>
    </header>

    <div v-if="needsCheck" class="console-error" role="alert">
      有内容操作结果待核对。<button @click="modalOpen = true">查询操作结果</button>
    </div>
    <div v-if="message" class="console-message" role="status">{{ message }}</div>
    <p v-if="!availableTabs.length" class="admin-panel console-empty">当前账号没有内容分区的读取权限。</p>
    <section v-else class="admin-panel cms-catalog" :aria-label="currentTab.label">
      <nav class="cms-tabs" aria-label="CMS 分区">
        <button
          v-for="tab in availableTabs" :key="tab.key" :aria-pressed="active === tab.key"
          :disabled="locked || modalOpen || rosterOpen" @click="active = tab.key"
        >{{ tab.label }}</button>
      </nav>
      <form class="console-filters cms-filters" role="search" aria-label="筛选当前内容" @submit.prevent>
        <label class="cms-query">
          搜索当前内容
          <AdminIcon name="search" :size="17" />
          <input v-model="query" type="search" :placeholder="active === 'articles' ? '稿件或线上标题、短链接、摘要、ID' : '标题、正文摘要或 ID'" :disabled="busy" />
        </label>
        <label v-if="active === 'articles'">
          内容类型
          <select v-model="articleType" aria-label="筛选内容类型" :disabled="busy">
            <option value="all">全部类型</option>
            <option v-for="option in articleTypes" :key="option.value" :value="option.value">{{ option.label }}</option>
          </select>
        </label>
        <label v-if="stateOptions.length">
          {{ active === 'articles' ? '稿件状态' : '内容状态' }}
          <select v-model="status" :disabled="busy">
            <option value="all">全部</option>
            <option v-for="option in stateOptions" :key="option.value" :value="option.value">{{ option.label }}</option>
          </select>
        </label>
        <button type="button" class="admin-text-btn" :disabled="!hasFilters || busy" @click="clearFilters">清空筛选</button>
        <span role="status">
          <template v-if="loading[active]">{{ loaded[active] ? '正在刷新…' : '正在读取…' }}</template>
          <template v-else-if="loaded[active]">{{ filtered.length }} 条结果，每页 20 条</template>
        </span>
      </form>
      <div v-if="active === 'feedback' && (session.can('cms.write') || session.can('data.export'))" class="cms-downloads">
        <button v-if="session.can('cms.write')" class="admin-secondary small" :disabled="downloading || locked" @click="exportFeedback('zip')">
          <AdminIcon name="download" :size="16" />{{ downloading && downloadKind === 'zip' ? '归档中…' : '下载当前状态反馈归档' }}
        </button>
        <button v-if="session.can('data.export')" class="admin-secondary small" :disabled="downloading || locked" @click="exportFeedback('csv')">
          <AdminIcon name="download" :size="16" />{{ downloading && downloadKind === 'csv' ? '导出中…' : '导出全部反馈 CSV' }}
        </button>
        <span class="cms-secondary-text">ZIP 按状态归档，CSV 包含全部反馈。搜索词仅影响列表。</span>
      </div>
      <div v-if="downloadError && active === 'feedback'" class="console-error" role="alert">
        {{ downloadError }}<button :disabled="downloading || locked" @click="exportFeedback(downloadKind)">重试下载</button>
      </div>
      <div v-if="errors[active]" class="console-error" role="alert">
        <span>{{ errors[active] }}{{ loaded[active] ? ' 列表显示上次读取的内容。' : '' }}</span>
        <button :disabled="locked" @click="load()">重新读取内容</button>
      </div>
      <p v-if="loading[active] && !loaded[active]" class="console-loading" role="status">读取内容…</p>
      <div v-else-if="visible.length" class="console-table-wrap cms-list" tabindex="0" role="region" aria-label="CMS 内容列表" :aria-busy="loading[active]">
        <table class="admin-table cms-table">
          <thead>
            <tr>
              <th scope="col">内容</th>
              <th scope="col">状态 / 类型</th>
              <th scope="col">{{ active === 'tags' ? '标签颜色' : '摘要 / 说明' }}</th>
              <th scope="col">操作</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="(row, index) in visible" :key="row.id">
              <td>
                <div class="cms-row-title">
                  <img
                    v-if="cover(row) && !coverErrors.includes(cover(row))" v-media-src="cover(row)"
                    :alt="`${row.name}封面`" loading="lazy" @error="coverErrors.push(cover(row))"
                  />
                  <div>
                    <button class="cms-title-button" :disabled="locked || rosterOpen" @click="open('detail', row)">{{ row.name }}</button>
                    <small v-if="active === 'articles' && row.data.liveTitle && row.data.liveTitle !== row.name">线上标题 · {{ row.data.liveTitle }}</small>
                    <code>{{ row.id }}</code>
                    <small v-if="row.data.updatedAt || row.data.createdAt">{{ date(row.data.updatedAt || row.data.createdAt) }}</small>
                    <small v-if="coverErrors.includes(cover(row))">
                      封面读取失败 <button class="admin-text-btn" @click="retryCover(cover(row))">重试封面</button>
                    </small>
                  </div>
                </div>
              </td>
              <td class="cms-state-cell">
                <span v-if="rowState(row)" class="admin-status cms-status" :data-state="rowState(row)">{{ stateLabel(rowState(row)) }}</span>
                <template v-if="active === 'articles'">
                  <small>稿件 v{{ row.data.revision }}</small>
                  <small>{{ liveVersion(row.data) }}</small>
                </template>
                <small v-if="rowType(row)">{{ rowType(row) }}</small>
                <small v-if="active === 'activities'">{{ row.data.signupCount ?? '—' }} / {{ row.data.capacity === 0 ? '不限' : row.data.capacity ?? '—' }} 人</small>
                <small v-if="active === 'series'">{{ row.data.published ?? '—' }} 已发布 / {{ row.data.drafts ?? '—' }} 草稿</small>
                <small v-if="active === 'topics'">{{ (row.data.workIds || []).length }} 个作品</small>
                <small v-if="active === 'tags' && row.data.usageCount != null">引用 {{ row.data.usageCount }} 个作品</small>
                <small v-if="row.data.featured">推荐展示</small>
                <small v-if="row.data.sort !== undefined">排序 {{ row.data.sort }}</small>
              </td>
              <td class="cms-summary-cell">
                <div v-if="active === 'tags'" class="cms-color">
                  <i v-if="/^#[0-9a-f]{6}$/i.test(row.data.color)" :style="{ backgroundColor: row.data.color }" aria-hidden="true" />
                  {{ row.data.color || '—' }}
                </div>
                <div v-else class="cms-excerpt">{{ excerpts[index] || '—' }}</div>
                <small v-if="active === 'articles' && articleSchedule(row.data)">{{ articleSchedule(row.data) }}</small>
                <small v-if="active === 'activities' && row.data.startAt">开始时间 {{ date(row.data.startAt) }}</small>
                <small v-if="active === 'feedback' && row.data.replies?.length">{{ row.data.replies.length }} 条回复</small>
              </td>
              <td>
                <div class="cms-actions">
                  <button class="admin-text-btn" :disabled="locked || rosterOpen" @click="open('detail', row)">查看详情</button>
                  <button v-if="active !== 'feedback' && session.can(currentTab.write)" class="admin-text-btn" :disabled="locked || rosterOpen" @click="open('edit', row)">编辑内容</button>
                  <template v-if="active === 'articles'">
                    <button v-if="canOperate('articles', 'review', row)" class="admin-text-btn" :disabled="locked" @click="open('review', row)">审核文章</button>
                    <button v-if="canOperate('articles', 'withdraw', row)" class="admin-text-btn danger" :disabled="locked || modalOpen" @click="open('withdraw', row)">撤回线上版本</button>
                  </template>
                  <button v-if="active === 'tags' && session.can('cms.write')" class="admin-text-btn" :disabled="locked" @click="openTagToggle(row)">{{ row.data.enabled ? '停用' : '启用' }}</button>
                  <button v-if="currentTab.remove && session.can(currentTab.write)" class="admin-text-btn danger" :disabled="locked" @click="open('delete', row)">删除</button>
                  <template v-if="active === 'activities'">
                    <button class="admin-text-btn" :disabled="locked || modalOpen" @click="openRoster(row, 'signups')">报名名单</button>
                    <button v-if="session.can('activities.read')" class="admin-text-btn" :disabled="locked || modalOpen" @click="openRoster(row, 'submissions')">赛事评审</button>
                  </template>
                  <template v-if="active === 'feedback' && session.can('cms.write')">
                    <button class="admin-text-btn" :disabled="locked" @click="open('reply', row)">回复</button>
                    <button class="admin-text-btn" :disabled="locked" @click="open('feedback-status', row)">变更状态</button>
                  </template>
                </div>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
      <div v-else-if="!errors[active]" class="console-empty cms-empty" role="status">
        <AdminIcon :name="hasFilters ? 'search' : 'file'" :size="26" />
        <p>{{ hasFilters ? '当前条件下没有内容。' : `“${currentTab.label}”分区暂无内容。` }}</p>
        <button v-if="hasFilters" class="admin-secondary small" :disabled="busy" @click="clearFilters">查看全部内容</button>
      </div>
      <nav v-if="pages > 1" class="console-pagination" aria-label="内容分页">
        <button class="admin-secondary small" :disabled="page <= 1 || busy" @click="page--"><AdminIcon name="chevron-left" :size="15" />上一页</button>
        <span>{{ page }} / {{ pages }}</span>
        <button class="admin-secondary small" :disabled="page >= pages || busy" @click="page++">下一页<AdminIcon name="chevron-right" :size="15" /></button>
      </nav>
    </section>

    <AdminModal
      :open="modalOpen && (!seriesAction.needsCheck.value || seriesEditing || needsCheck)"
      :title="seriesEditing ? '重新填写原系列资料' : modalTitle" :width="modalWidth" :busy="busy" @close="close"
    >
      <div v-if="modalOpen" class="cms-detail">
        <header v-if="target || pending?.recordId" class="cms-record">
          <h3 v-if="target">{{ mode === 'withdraw' ? target.data.liveTitle || liveVersion(target.data) : target.name }}</h3>
          <p class="cms-secondary-text">记录 ID：{{ pending?.recordId || target?.id }}</p>
        </header>
        <div v-if="actionError" ref="errorNotice" class="console-error" role="alert" tabindex="-1">{{ actionError }}</div>
        <div v-if="seriesEditing" class="console-reconcile" role="status">
          <p>请填写上次修改的系列资料，再主动重试原操作。仍使用原操作标识和原版本，输入不同可能提示冲突。</p>
          <div class="cms-actions">
            <button class="admin-secondary small" :disabled="busy" @click="inspectSeries">查询原内容操作</button>
            <button class="admin-secondary small" :disabled="busy" @click="seriesEditing = false">返回操作核对</button>
            <button v-if="seriesAction.canAbandon.value" class="admin-secondary small danger" :disabled="busy" @click="abandonSeries">放弃本地恢复</button>
          </div>
        </div>
        <template v-if="needsCheck">
          <p v-if="source === 'articles' && pending?.recordId" class="cms-note">
            <template v-if="mode === 'withdraw'">请核对线上版本是否已撤回、排期是否已取消，并检查保留的稿件。</template>
            <template v-else-if="mode === 'review'">请核对审核结果。继续审核时，请重新打开最新稿件并预览正文。</template>
            <template v-else>请核对稿件内容、版号和发布状态。</template>
            <span v-if="target">操作时为稿件 v{{ target.data.revision }}，{{ liveVersion(target.data) }}。</span>
          </p>
          <p v-if="!pending?.recordId" class="cms-note">本次创建未确认新记录 ID。请读取当前分区，对照内容、时间和审计核对。刷新后只恢复查询，不保存草稿。</p>
          <button class="admin-secondary" :disabled="checking" @click="inspect">
            <AdminIcon name="refresh" :size="16" />{{ checking ? '查询中…' : '读取服务器最新内容' }}
          </button>
          <label v-if="checked && !pending?.recordId" class="admin-field">
            <span>搜索核对结果</span><input v-model="inspectionQuery" type="search" />
          </label>
          <p v-if="checked" class="cms-secondary-text" role="status">{{ inspectionRows.length }} 条匹配记录，最多展示前 20 条。</p>
          <div v-if="inspectionRows.length" class="cms-history">
            <article v-for="row in inspectionRows.slice(0, 20)" :key="row.id">
              <strong>{{ row.name }} · {{ row.id }}</strong>
              <p class="cms-secondary-text">{{ stateLabel(rowState(row)) || '—' }} · {{ date(row.data.updatedAt) }}</p>
              <template v-if="source === 'articles'">
                <p>稿件 v{{ row.data.revision }} · {{ row.data.slug }} · {{ articleSchedule(row.data) || '无排期' }}</p>
                <p>{{ liveVersion(row.data) }}<template v-if="row.data.liveTitle"> · {{ row.data.liveTitle }}</template><template v-if="row.data.liveSlug"> · /blog/{{ row.data.liveSlug }}</template></p>
              </template>
              <p>{{ row.data.reviewNote || lastReply(row) || row.data.summary }}</p>
            </article>
          </div>
          <p v-if="checked && !inspectionRows.length">本次未查到匹配内容，请核对审计后再决定后续操作。</p>
          <details v-if="source === 'articles' && editing && dirty && checked && !canResumeArticle" class="cms-note">
            <summary>稿件版本已变化，展开复制本页输入后再关闭</summary>
            <p v-for="field in editorFields" :key="field.key">{{ field.label }} · {{ form[field.key] || '—' }}</p>
            <label class="admin-field"><span>本页正文源码</span><textarea :value="content" rows="6" readonly /></label>
          </details>
          <button class="admin-primary" :disabled="!checked || checking" @click="accept()">已核对，关闭本次操作</button>
          <button v-if="canResumeArticle" class="admin-secondary" :disabled="busy" @click="accept(true)">已核对，保留本页输入继续编辑</button>
          <button v-if="source === 'series' && checked && seriesCurrent" class="admin-secondary" :disabled="busy" @click="continueSeriesDraft">保留本页资料继续编辑</button>
        </template>
        <template v-else-if="seriesOriginal">
          <p class="cms-note" role="status">原系列操作已确认，提交时间 {{ date(seriesOriginal.updatedAt) }}。本页输入仍然保留，继续修改需要核对当前版本并明确提交。</p>
          <dl v-if="seriesOriginal.series" class="cms-dl">
            <div><dt>原系列标题</dt><dd>{{ seriesOriginal.series.title }}</dd></div>
            <div><dt>原状态</dt><dd>{{ label(seriesOriginal.series.status) }}</dd></div>
            <div class="wide"><dt>原说明</dt><dd>{{ seriesOriginal.series.description || '无说明' }}</dd></div>
          </dl>
          <p v-if="seriesCurrent">服务器当前：{{ seriesCurrent.name }} · {{ date(seriesCurrent.data.updatedAt) }}</p>
        </template>
        <template v-else>
          <div v-if="source === 'articles' && target" class="cms-note">
            <p>
              <strong>稿件 v{{ target.data.revision }}</strong> · {{ label(target.data.status) }}
              <template v-if="mode === 'withdraw'"> · {{ target.name }}</template>
              <template v-if="target.data.slug"> · 短链接 {{ target.data.slug }}</template>
              <template v-if="articleSchedule(target.data)"> · {{ articleSchedule(target.data) }}</template>
            </p>
            <div class="cms-section-head">
              <span>
                <strong>{{ liveVersion(target.data) }}</strong>
                <template v-if="target.data.liveTitle"> · {{ target.data.liveTitle }}</template>
                <template v-if="target.data.liveSlug"> · /blog/{{ target.data.liveSlug }}</template>
              </span>
              <a v-if="liveArticleURL" class="admin-text-btn" :href="liveArticleURL" target="_blank" rel="noopener">
                查看公开文章<AdminIcon name="external" :size="15" />
              </a>
            </div>
            <p v-if="editing && target.data.status === 'rejected' && target.data.reviewNote">驳回说明 · {{ target.data.reviewNote }}</p>
          </div>
          <template v-if="mode === 'detail' && target">
            <dl class="cms-dl">
              <div v-for="key in details" :key="key" :class="{ wide: ['summary', 'description', 'body', 'content', 'answer', 'reply', 'reviewNote', 'judgingCriteria'].includes(key) }">
                <dt>{{ detailFields[key] }}</dt>
                <dd>{{ detailValue(key, target.data[key]) }}</dd>
              </div>
            </dl>
            <template v-if="source === 'feedback'">
              <div v-if="feedbackAttachments.length" class="cms-attachments">
                <figure v-for="attachment in feedbackAttachments" :key="attachment.index">
                  <template v-if="attachment.url">
                    <p v-if="attachmentErrors.includes(attachment.url)" class="console-error" role="alert">
                      附件读取失败。<button @click="retryAttachment(attachment.url)">重试附件</button>
                    </p>
                    <a v-else v-media-href="attachment.url" target="_blank" rel="noopener">
                      <img :key="attachmentVersion" v-media-src="attachment.url" alt="用户反馈附件" @error="attachmentErrors.push(attachment.url)" />
                    </a>
                  </template>
                  <p v-else class="console-error">附件地址无效。</p>
                </figure>
              </div>
              <section class="cms-history">
                <h4>回复历史</h4>
                <article v-for="(reply, index) in target.data.replies || []" :key="index">
                  <p class="cms-secondary-text">{{ reply.actorName }} · {{ date(reply.createdAt) }}</p>
                  <p>{{ reply.body }}</p>
                </article>
                <p v-if="!target.data.replies?.length" class="cms-secondary-text">暂无回复历史。</p>
              </section>
            </template>
            <section v-if="source === 'topics'">
              <h4>作品顺序</h4>
              <ol class="cms-work-order"><li v-for="id in target.data.workIds" :key="id">{{ id }}</li></ol>
            </section>
          </template>
          <div v-else-if="mode === 'review' && target" class="cms-note">
            <p>{{ label(target.data.type) }} · {{ target.data.authorName || '未标注作者' }} · 更新于 {{ date(target.data.updatedAt) }}</p>
            <p v-if="target.data.summary">{{ target.data.summary }}</p>
            <p>{{ target.data.scheduledAt ? '通过后按排期发布，已过排期则立即发布。' : '审核通过后立即发布。' }}驳回将取消排期。{{ target.data.liveRevision ? '新稿发布前，读者仍可阅读当前线上版本。' : '' }}</p>
          </div>
          <template v-if="(mode === 'detail' || mode === 'review') && target && cover(target)">
            <div v-if="coverErrors.includes(cover(target))" class="console-error" role="alert">
              封面读取失败<button @click="retryCover(cover(target))">重试封面</button>
            </div>
            <img v-else v-media-src="cover(target)" class="cms-cover-preview" :alt="`${target.name}封面`" @error="coverErrors.push(cover(target))" />
          </template>
          <section v-if="articlePreview && target" class="cms-preview">
            <div class="cms-section-head">
              <h4>稿件 v{{ target.data.revision }} 正文</h4>
              <div class="cms-actions">
                <button class="admin-secondary small" :disabled="busy" @click="reloadPreview">
                  <AdminIcon name="refresh" :size="15" />{{ mode === 'review' ? '重新载入审核预览' : '重新载入文章预览' }}
                </button>
              </div>
            </div>
            <p v-if="previewFailed" class="console-error" role="alert">部分正文媒体读取失败，请核对资源权限后重新载入预览。</p>
            <iframe
              :key="previewVersion" v-media-srcdoc="previewHTML(content, mediaBase)" sandbox="" referrerpolicy="no-referrer"
              :title="mode === 'review' ? '审核文章预览' : '文章详情预览'" class="cms-preview-frame" @error="previewFailed = true"
            />
          </section>

          <div v-if="mode === 'withdraw' && target" class="console-reconcile">
            <p>撤回后，读者将无法再通过公开链接阅读这篇文章。{{ target.data.scheduledAt ? '当前排期将取消。' : '' }}</p>
            <p v-if="target.data.status === 'published'">已发布的原稿将转为草稿。</p>
            <p v-else-if="target.data.status === 'scheduled'">排期稿 v{{ target.data.revision }} 将保留为草稿。</p>
            <p v-else-if="target.data.status === 'review'">稿件 v{{ target.data.revision }} 仍待审核，审核通过后将立即发布。</p>
            <p v-else>后台将保留独立稿件 v{{ target.data.revision }} 的内容。</p>
          </div>
          <template v-else-if="mode === 'delete'">
            <p class="console-reconcile">确认删除此{{ sourceTab.label }}。作品本身不会被删除，有引用限制时服务端会拒绝。</p>
            <label class="admin-field"><span>输入完整内容名称确认删除</span><input v-model="deleteName" :disabled="busy" /></label>
          </template>
          <template v-else-if="mode !== 'detail'">
            <div v-if="source === 'feedback' && target" class="cms-history">
              <div class="cms-section-head">
                <h4>用户反馈</h4>
                <span class="admin-status cms-status" :data-state="target.data.status">{{ label(target.data.status) }}</span>
              </div>
              <p>{{ target.data.content }}</p>
              <p v-if="lastReply(target)" class="cms-secondary-text">最近回复：{{ lastReply(target) }}</p>
              <p class="cms-note">{{ mode === 'reply' ? '回复将通知提交人，并将反馈标记为已解决。' : '变更状态后将通知提交人。' }}</p>
            </div>
            <div class="cms-form-layout" :class="{ 'cms-split': editorGroups.length > 1 }" :data-source="source">
              <section v-for="group in editorGroups" :key="group.key" class="cms-form-section" :data-group="group.key">
                <h4 v-if="group.title">{{ group.title }}</h4>
                <fieldset class="cms-fields cms-editor-grid" :aria-label="group.title || modalTitle" :disabled="inputLocked">
                  <label
                    v-for="field in group.fields" :key="field.key" class="admin-field"
                    :class="{ wide: field.type === 'textarea' || ['coverUrl', 'imageUrl', 'link', 'location', 'question'].includes(field.key) || group.fields.length === 1 }"
                  >
                    <span>
                      <b>{{ field.label }}<i v-if="field.required || field.key === 'scheduledAt' && form.status === 'scheduled'" aria-hidden="true"> *</i></b>
                      <small v-if="field.type === 'textarea' && field.max" aria-hidden="true">{{ (form[field.key] || '').length }} / {{ field.max }}</small>
                    </span>
                    <select v-if="field.type === 'select'" v-model="form[field.key]" :aria-label="field.label" :required="field.required">
                      <option v-for="option in options(field)" :key="option.value" :value="option.value">{{ option.label }}</option>
                    </select>
                    <textarea
                      v-else-if="field.type === 'textarea'" v-model="form[field.key]" :aria-label="field.label" :required="field.required"
                      :maxlength="field.max" :rows="field.key === 'content' ? 8 : 3"
                    />
                    <input
                      v-else v-model="form[field.key]" :aria-label="field.label" :type="field.type || 'text'" :maxlength="field.max"
                      :min="field.type === 'number' ? 0 : undefined" :max="field.type === 'number' ? (field.key === 'capacity' ? 1000000 : 9999) : undefined"
                      :required="field.required || field.key === 'scheduledAt' && form.status === 'scheduled'"
                      :disabled="field.key === 'scheduledAt' && !['review', 'scheduled'].includes(form.status)"
                    />
                    <small v-if="source === 'series' && field.key === 'sort'">0–9999，数值越小越靠前。</small>
                    <small v-if="field.key === 'slug'">可用字母、数字、连字符和下划线。留空自动生成。</small>
                    <small v-if="field.key === 'capacity' && target?.data.signupCount">已占用 {{ target.data.signupCount }} 个名额。</small>
                  </label>
                </fieldset>
                <CmsRichEditor v-if="source === 'articles' && group.key === 'main'" :key="target?.id || 'new'" v-model="content" :disabled="locked" />
                <p v-if="source === 'articles' && group.key === 'settings'" class="cms-note" role="status">
                  {{ articleNotice }}
                </p>
                <section v-if="source === 'articles' && group.key === 'extras'" class="cms-search-preview" aria-label="搜索结果摘要预览">
                  <h4>搜索结果摘要预览</h4>
                  <p class="cms-secondary-text">{{ form.slug ? publicArticleURL(form.slug) : '保存后生成文章短链接' }}</p>
                  <strong>{{ form.title || '尚未填写文章标题' }}</strong>
                  <p>{{ seoSummary }}</p>
                </section>
              </section>
            </div>
            <section v-if="source === 'topics' && editing" class="cms-topic">
              <div class="cms-section-head">
                <h4>作品编排</h4>
                <span class="cms-secondary-text" role="status">已选 {{ selectedWorks.length }} / 100</span>
              </div>
              <p class="cms-secondary-text">公开专题按编排顺序展示可读的发布快照。标签推荐会追加到已选作品末尾。</p>
              <div v-if="catalogError" class="console-error" role="alert">
                {{ catalogError }}<button :disabled="locked" @click="loadTopicCatalog">重试作品目录</button>
              </div>
              <p v-if="catalogLoading" role="status">读取专题作品与标签…</p>
              <div v-if="suggestionError" class="console-error" role="alert">
                {{ suggestionError }}<button v-if="tagID" :disabled="suggesting || locked" @click="suggest">重试标签推荐</button>
              </div>
              <div class="cms-topic-columns">
                <section>
                  <label class="admin-field">
                    <span>搜索专题作品</span>
                    <input v-model="workQuery" type="search" placeholder="作品名称、作者或 ID" :disabled="locked" />
                  </label>
                  <div class="cms-work-list">
                    <label v-for="work in availableWorks" :key="work.id">
                      <input type="checkbox" :disabled="locked" :checked="selectedWorks.includes(work.id)" @change="toggleWork(work.id)" />
                      <span>{{ work.title }}<small>{{ work.ownerName }} · {{ label(work.status) }}</small></span>
                    </label>
                    <p v-if="!catalogLoading && !catalogError && !availableWorks.length" class="cms-secondary-text">
                      {{ workQuery.trim() ? '没有匹配的作品。' : '当前目录暂无作品。' }}
                    </p>
                  </div>
                </section>
                <section>
                  <div class="cms-work-suggest">
                    <label class="admin-field">
                      <span>推荐标签</span>
                      <select v-model="tagID" aria-label="推荐标签" :disabled="locked || catalogLoading || !!catalogError">
                        <option value="">选择标签</option>
                        <option v-for="tag in topicTags" :key="tag.id" :value="tag.id">{{ tag.name }}</option>
                      </select>
                    </label>
                    <button class="admin-secondary" :disabled="suggesting || !tagID || locked || catalogLoading || !!catalogError" @click="suggest">
                      {{ suggesting ? '读取推荐…' : '追加标签推荐' }}
                    </button>
                  </div>
                  <ol v-if="selectedWorks.length" class="cms-work-order" aria-label="已选作品顺序">
                    <li v-for="(id, index) in selectedWorks" :key="id">
                      <div>
                        <span>{{ works.find(work => work.id === id)?.title || id }}</span>
                        <div class="cms-actions">
                          <button class="admin-text-btn" :disabled="index === 0 || locked" @click="moveWork(index, -1)">上移</button>
                          <button class="admin-text-btn" :disabled="index === selectedWorks.length - 1 || locked" @click="moveWork(index, 1)">下移</button>
                          <button class="admin-text-btn danger" :disabled="locked" @click="toggleWork(id)">移除</button>
                        </div>
                      </div>
                    </li>
                  </ol>
                  <p v-else class="cms-secondary-text">从作品目录选择，或按标签追加推荐作品。</p>
                </section>
              </div>
            </section>
          </template>
        </template>
      </div>
      <template #footer>
        <label v-if="mode !== 'detail' && !needsCheck && !seriesOriginal" class="console-check cms-confirm">
          <input v-model="confirmed" type="checkbox" :disabled="inputLocked || publishingEdits" />
          <span v-if="mode === 'withdraw'">已核对线上 v{{ target?.data.liveRevision }}，确认撤回{{ target?.data.scheduledAt ? '并取消排期' : '' }}。</span>
          <span v-else-if="mode === 'review'">已预览稿件 v{{ target?.data.revision }}，确认本次审核决定。</span>
          <span v-else-if="source === 'articles' && form.status === 'published'">已核对稿件，确认立即发布{{ target?.data.liveRevision ? '并替换线上版本' : '' }}。</span>
          <span v-else>已核对内容、状态及操作影响，确认提交。</span>
        </label>
        <button class="admin-secondary" :disabled="busy" @click="close">关闭</button>
        <template v-if="seriesOriginal">
          <button class="admin-secondary" :disabled="busy || !seriesCurrent" @click="continueSeriesDraft">保留本页资料继续编辑</button>
          <button class="admin-primary" :disabled="busy" @click="finishSeries">已核对，结束操作</button>
        </template>
        <button
          v-else-if="mode !== 'detail' && !needsCheck && canOperate(source, mode, target)"
          class="admin-primary" :class="{ danger: mode === 'delete' || mode === 'withdraw' }"
          :disabled="inputLocked || publishingEdits || !confirmed || seriesEditing && !seriesAction.canRetry.value || suggesting || catalogLoading || mode === 'delete' && deleteName !== target?.name"
          @click="save"
        >{{ saving || busy ? '提交中…' : mode === 'withdraw' ? '确认撤回' : seriesEditing ? '使用重填资料重试原操作' : '确认提交' }}</button>
      </template>
    </AdminModal>
    <ContentRecovery
      :open="seriesRecoveryOpen" :busy="busy" :error="seriesAction.error.value" :can-retry="seriesAction.canRetry.value"
      :needs-input="seriesAction.needsInput.value" :can-abandon="seriesAction.canAbandon.value" :target-missing="seriesAction.targetMissing.value"
      :target="target?.name || seriesAction.pending.value?.seriesId" title="系列整理核对"
      @inspect="inspectSeries" @retry="retrySeries" @edit="editSeries" @abandon="abandonSeries"
    />
    <AdminModal :open="discardOpen" title="放弃未保存内容？" width="440px" :busy="busy" @close="discardOpen = false">
      <p class="cms-note">本次编辑尚未提交，放弃后服务器内容不会改变。</p>
      <template #footer>
        <button class="admin-secondary" @click="discardOpen = false">继续编辑</button>
        <button class="admin-primary danger" :disabled="locked" @click="discard">放弃修改</button>
      </template>
    </AdminModal>
    <ActivityRoster
      :open="rosterOpen" :activity="rosterActivity" :kind="rosterKind"
      @busy="rosterBusy = $event" @close="closeRoster" @changed="load('activities')"
    />
  </div>
</template>
