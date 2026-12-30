<script setup lang="ts">
import {computed,nextTick,onBeforeUnmount,onMounted,reactive,ref,watch} from 'vue';
import {onBeforeRouteLeave,useRouter} from 'vue-router';
import {ApiError,formatApiError} from '@starpage/api-client';
import AdminModal from '../components/AdminModal.vue';
import AdminIcon from '../components/AdminIcon.vue';
import {api} from '../lib/api';
import {saveBlob} from '../lib/download';
import {useAdminSession} from '../stores/session';
import {date,isoDate} from './billing/values';
import {tabs,label,settingsFields,flagFields,organizationFields,broadcastFields,templateFields,exportTables,fieldBody,localPath,type Scope,type Mode,type Data,type Field} from './system/schema';
import {parseOrganizationCSV} from './system/csv';
import './system/console.css';

type Pending={scope:Scope;mode:Mode;id:string;requestKey?:string};
const tabIcons: Record<Scope, string> = {
  audit: 'shield', flags: 'flag', settings: 'settings', notifications: 'bell',
  organizations: 'building', consultations: 'course', exports: 'download',
};
const tableHeaders: Partial<Record<Scope, string[]>> = {
  audit: ['操作与摘要', '操作者', '关联对象', '时间与请求'],
  notifications: ['通知', '状态与渠道', '正文与投递', '更新时间'],
  organizations: ['机构与编码', '状态与套餐', '额度使用', '更新时间'],
  consultations: ['咨询学校', '跟进状态', '需求与联系', '咨询时间'],
  exports: ['导出任务', '状态与范围', '文件大小', '时间与操作人'],
};
const actorLabels: Record<string, string> = {
  admin: '平台管理员', user: '用户', organization: '机构', system: '系统',
};
const detailLabels: Record<string, string> = {
  summary: '摘要', action: '操作', createdAt: '创建时间', actorName: '操作者', actorType: '账号类型',
  actorId: '操作者 ID', organizationId: '机构 ID', resourceType: '对象类型', resourceId: '对象 ID',
  id: '记录 ID', requestId: '请求 ID', ip: '请求 IP', key: '开关标识', title: '标题', body: '正文',
  audience: '发送对象', channels: '投递渠道', recipients: '站内通知数', externalQueued: '外部入队',
  externalSkipped: '入队前跳过', link: '站内跳转路径', status: '状态', school: '学校', contact: '联系人',
  phone: '电话', needs: '需求', code: '机构编码', planName: '套餐', planExpiresAt: '套餐到期',
  quotaPoints: '年度积分', usedPoints: '已使用积分', storageQuotaMb: '存储额度 MB', createdBy: '创建人',
  updatedAt: '更新时间', scheduledAt: '计划发送', sentAt: '实际发送', startedAt: '开始时间',
  completedAt: '完成时间', table: '导出范围', fileName: '文件名', size: '文件大小', error: '失败信息',
};
const settingsGroups = [
  { key: 'site', title: '站点与联系', keys: ['siteName', 'agreementVersion', 'supportEmail', 'supportPhone', 'icpNumber'] },
  { key: 'access', title: '注册、额度与维护', keys: ['uploadMaxMb', 'pointsValidityDays', 'allowRegistration', 'maintenanceMode', 'maintenanceNotice'] },
  { key: 'payment', title: '支付设置', keys: ['paymentNotice'] },
  { key: 'share', title: '分享设置', keys: ['shareEnabled', 'shareMessageTemplate'] },
].map(({ key, title, keys }) => ({ key, title, fields: settingsFields.filter(field => keys.includes(field.key)) }));
const snapshotLabels = new Map(Object.entries(detailLabels));
for (const field of [...settingsFields, ...flagFields]) snapshotLabels.set(field.key, field.label);
snapshotLabels.set('paymentMethods', '支付方式');
snapshotLabels.set('shareChannels', '分享渠道');

const session=useAdminSession(),router=useRouter();
const active=ref<Scope>('audit'),query=ref(''),filter=ref('all'),page=ref(1);
const rows=reactive<Record<Scope,Data[]>>({audit:[],flags:[],settings:[],notifications:[],organizations:[],consultations:[],exports:[]});
const loading=reactive<Record<string,boolean>>({}),loaded=reactive<Record<string,boolean>>({}),errors=reactive<Record<string,string>>({});
const environment=ref(''),environmentError=ref(''),message=ref('');
const open=ref(false),mode=ref<Mode>('detail'),source=ref<Scope>('audit'),target=ref<Data|null>(null);
const form=reactive<Record<string,string>>({}),selection=reactive({paymentMethods:[] as string[],shareChannels:[] as string[],tenantIds:[] as string[],channels:['inapp'],userIds:[] as string[]});
const environmentText=ref(''),bulkText=ref(''),bulkIssues=ref<string[]>([]),bulkResult=ref<{created:Data[];failed:string[]}|null>(null);
const saving=ref(false),checking=ref(false),needsCheck=ref(false),checked=ref(false),inspectionConfirmed=ref(false),actionError=ref('');
const confirmed=ref(false),deleteName=ref(''),original=ref(''),requestKey=ref(''),pending=ref<Pending|null>(null),inspected=ref<Data[]>([]),inspectionQuery=ref('');
const discardOpen=ref(false),templates=ref<Data[]>([]),templateLoading=ref(false),templateError=ref('');
const organizations=ref<Data[]>([]),plans=ref<Data[]>([]),users=ref<Data[]>([]),catalogLoading=ref(false),catalogError=ref(''),userQuery=ref('');
const downloading=ref(false),downloadError=ref(''),exportTable=ref('users');
const resultList = ref<HTMLElement | null>(null);
const actionNotice = ref<HTMLElement | null>(null);
const changedOnly = ref(false);
const available=computed(()=>tabs.filter(tab=>canRead(tab.key))),current=computed(()=>tabs.find(tab=>tab.key===active.value)!);
const busy=computed(()=>saving.value||checking.value),locked=computed(()=>busy.value||needsCheck.value);
const bodySnapshot=computed(()=>JSON.stringify({form,selection,environmentText:environmentText.value,bulkText:bulkText.value}));
const dirty=computed(()=>mode.value!=='detail'&&bodySnapshot.value!==original.value);
const headers = computed(() => tableHeaders[active.value] ?? []);
const settings = computed(() => rows.settings[0]);
const activeOrganizations = computed(() => organizations.value.filter(row => row.status === 'active'));
const modalWidth = computed(() => {
  if (needsCheck.value || ['detail', 'settings', 'organization-bulk'].includes(mode.value)) return '920px';
  if (['template-delete', 'cancel-broadcast', 'export'].includes(mode.value)) return '520px';
  return '740px';
});
const stateOptions = computed<string[]>(() => {
  switch (active.value) {
    case 'audit': return [...new Set(rows.audit.map(row => row.actorType).filter(Boolean))];
    case 'organizations': return ['active', 'disabled'];
    case 'notifications': return ['scheduled', 'sent', 'failed', 'canceled'];
    case 'exports': return ['queued', 'running', 'succeeded', 'failed'];
    case 'consultations': return [...new Set(rows.consultations.map(row => row.status).filter(Boolean))];
    default: return [];
  }
});
const hasFilters = computed(() => Boolean(query.value.trim()) || filter.value !== 'all');
const filtered = computed(() => {
  const term = query.value.trim().toLowerCase();
  const records = rows[active.value];
  if (!hasFilters.value) return records;
  return records.filter(row => {
    const state = active.value === 'audit' ? row.actorType : row.status;
    if (filter.value !== 'all' && state !== filter.value) return false;
    if (!term) return true;
    return [
      name(row), row.id, row.key, row.action, row.resourceId, row.resourceType, row.requestId,
      row.actorId, row.actorName, row.ip, row.organizationId, row.code, row.contact, row.phone,
      row.createdBy, row.updatedBy, row.planName, row.school, row.summary, row.description, row.body, row.needs,
    ].some(value => String(value ?? '').toLowerCase().includes(term));
  });
});
const pages=computed(()=>Math.max(1,Math.ceil(filtered.value.length/20))),visible=computed(()=>filtered.value.slice((page.value-1)*20,page.value*20));
const selectableUsers=computed(()=>users.value.filter(row=>row.user?.status==='active'&&`${row.user?.nickname} ${row.user?.id}`.toLowerCase().includes(userQuery.value.trim().toLowerCase())));
const inspectionRows=computed(()=>inspected.value.filter(row=>`${name(row)} ${row.id} ${row.key}`.toLowerCase().includes(inspectionQuery.value.trim().toLowerCase())));
const editorFields=computed<Field[]>(()=>mode.value==='settings'?settingsFields:mode.value==='flag'?flagFields:mode.value==='organization-create'?organizationFields:mode.value==='organization-edit'?organizationFields.filter(field=>['quotaPoints','storageQuotaMb','status'].includes(field.key)):mode.value==='broadcast'?broadcastFields:mode.value.startsWith('template-')?templateFields:mode.value==='cancel-broadcast'?[{key:'reason',label:'取消原因',required:true,max:200,type:'textarea'}]:[]);
const editorGroups = computed(() => mode.value === 'settings'
  ? settingsGroups
  : [{ key: 'main', title: '', fields: editorFields.value }]);
const changedSettings = computed(() => {
  const record = target.value;
  if (mode.value !== 'settings' || !record) return [];
  const changes = settingsFields
    .filter(({ key }) => String(form[key]) !== String(record[key] ?? ''))
    .map(field => field.label);
  for (const key of ['paymentMethods', 'shareChannels'] as const) {
    const saved = record[key] ?? [];
    if (selection[key].length !== saved.length || selection[key].some(value => !saved.includes(value))) {
      changes.push(key === 'paymentMethods' ? '支付方式' : '分享渠道');
    }
  }
  return changes;
});
const detailItems = computed(() => {
  const record = target.value;
  if (!record) return [];
  return Object.entries(detailLabels)
    .filter(([key]) => record[key] !== undefined)
    .map(([key, title]) => ({ key, title, value: detailValue(key, record[key]) }));
});
const snapshotRows = computed(() => {
  const before = new Map(Object.entries(target.value?.before ?? {}));
  const after = new Map(Object.entries(target.value?.after ?? {}));
  return Array.from(new Set([...before.keys(), ...after.keys()]), key => {
    const previous = pretty(before.get(key));
    const next = pretty(after.get(key));
    return { key, title: snapshotLabels.get(key), previous, next, changed: previous !== next };
  });
});
const changes = computed(() => snapshotRows.value.filter(row => row.changed));
const modalTitle=computed(()=>needsCheck.value?'核对本次操作结果':({detail:'查看详情',settings:'编辑站点配置',flag:'编辑灰度策略','organization-create':'开通机构','organization-edit':'编辑机构套餐与额度','organization-bulk':'批量开通机构',broadcast:'新建通知','cancel-broadcast':'取消定时通知','template-create':'新建通知模板','template-edit':'编辑通知模板','template-delete':'删除通知模板',export:'创建异步导出'} as Record<Mode,string>)[mode.value]);
let disposed=false,editorVersion=0,catalogVersion=0,templateVersion=0,envVersion=0,pollVersion=0;
const versions:Record<string,number>={};let pollTimer:number|undefined,deferredChange:(()=>void)|null=null;

function name(row:Data){return String(row.title||row.name||row.siteName||row.school||row.action||row.fileName||(row.table?label(row.table):'')||row.id||row.key||'记录');}
function account(){return `${session.admin?.id||''}:${session.generation||0}`;}
function canRead(scope:Scope){return session.signedIn!==false&&session.can(tabs.find(tab=>tab.key===scope)!.permission);}
function permission(){return mode.value==='settings'||mode.value==='flag'?'system.write':mode.value.startsWith('organization-')?'users.write':mode.value==='export'?'data.export':'cms.write';}
function newRequestKey(){return Array.from(crypto.getRandomValues(new Uint8Array(16)),value=>value.toString(16).padStart(2,'0')).join('');}
function recoveryKey(){return session.admin?.id?`starpage.admin.pendingSystem.${session.admin.id}`:'';}
function persist(value:Pending|null){const key=recoveryKey();if(!key)return;try{if(value)sessionStorage.setItem(key,JSON.stringify(value));else sessionStorage.removeItem(key);}catch{}}
function restore(){const key=recoveryKey();if(!key)return;try{const value=JSON.parse(sessionStorage.getItem(key)||'null');if(!value||!tabs.some(tab=>tab.key===value.scope)||typeof value.id!=='string'||value.id.length>200||!['settings','flag','organization-create','organization-edit','organization-bulk','broadcast','cancel-broadcast','template-create','template-edit','template-delete','export'].includes(value.mode))return;if(value.requestKey!==undefined&&(typeof value.requestKey!=='string'||value.requestKey.length>128))return;pending.value={scope:value.scope,mode:value.mode,id:value.id,...(value.requestKey?{requestKey:value.requestKey}:{})};source.value=value.scope;mode.value=value.mode;needsCheck.value=true;checked.value=false;open.value=true;actionError.value='上次操作尚未确认，请查询服务器记录。刷新只恢复操作标识，不恢复输入或自动重复提交。';original.value=bodySnapshot.value;}catch{}}
async function fetchRows(scope:Scope){const data=await api.get<Data[]|Data>('/api/admin/v1'+tabs.find(tab=>tab.key===scope)!.path);return scope==='settings'?[data as Data]:data as Data[];}
async function load(scope=active.value){
  if(disposed||!canRead(scope)||busy.value)return;
  const version=versions[scope]=(versions[scope]||0)+1,identity=account();loading[scope]=true;errors[scope]='';
  try{const data=await fetchRows(scope);if(!disposed&&version===versions[scope]&&identity===account()&&canRead(scope)){rows[scope]=data;loaded[scope]=true;if(active.value===scope)page.value=Math.min(page.value,pages.value);}}
  catch(failure){if(!disposed&&version===versions[scope]&&identity===account()&&canRead(scope))errors[scope]=formatApiError(failure);}
  finally{if(version===versions[scope])loading[scope]=false;}
}
async function loadEnvironment(){const version=++envVersion;environmentError.value='';try{const value=await api.get<Data>('/api/v1/public/config');if(!disposed&&version===envVersion)environment.value=String(value.environment||'未提供');}catch(failure){if(!disposed&&version===envVersion)environmentError.value=formatApiError(failure);}}
async function loadTemplates(){if(!session.can('cms.read'))return;const version=++templateVersion,identity=account();templateLoading.value=true;templateError.value='';try{const data=await api.get<Data[]>('/api/admin/v1/notifications/templates');if(!disposed&&version===templateVersion&&identity===account()&&session.can('cms.read'))templates.value=data;}catch(failure){if(!disposed&&version===templateVersion&&identity===account())templateError.value=formatApiError(failure);}finally{if(version===templateVersion)templateLoading.value=false;}}
async function loadCatalog(){
  if(locked.value||!open.value)return;const version=++catalogVersion,editor=editorVersion,identity=account();catalogLoading.value=true;catalogError.value='';
  const reads:{kind:string;promise:Promise<Data[]>}[]=[];
  if(mode.value==='flag'&&form.scope==='tenants'){if(!session.can('users.read')){catalogError.value='机构灰度需要机构读取权限。';catalogLoading.value=false;return;}reads.push({kind:'organizations',promise:api.get<Data[]>('/api/admin/v1/organizations')});}
  if(mode.value.startsWith('organization-'))reads.push({kind:'plans',promise:api.get<Data[]>('/api/public/v1/config/plans')});
  if(mode.value==='broadcast'&&form.audience==='selected'){if(!session.can('users.read')){catalogError.value='指定用户通知需要用户读取权限。';catalogLoading.value=false;return;}reads.push({kind:'users',promise:api.get<Data[]>('/api/admin/v1/users')});}
  const result=await Promise.allSettled(reads.map(read=>read.promise));if(version===catalogVersion)catalogLoading.value=false;
  if(disposed||version!==catalogVersion||editor!==editorVersion||identity!==account()||!open.value)return;
  for(const [index,value]of result.entries()){if(value.status==='rejected')catalogError.value=formatApiError(value.reason);else if(reads[index].kind==='plans')plans.value=value.value;else if(!session.can('users.read')){users.value=[];organizations.value=[];catalogError.value='目录读取权限发生变化，请重新核对。';}else if(reads[index].kind==='users')users.value=value.value;else organizations.value=value.value;}
}
function stopPoll(){pollVersion++;if(pollTimer!==undefined)window.clearTimeout(pollTimer);pollTimer=undefined;}
function startPoll(){stopPoll();const section=active.value;if(disposed||!['exports','notifications'].includes(section)||!canRead(section)||document.hidden)return;const version=pollVersion;pollTimer=window.setTimeout(async()=>{pollTimer=undefined;if(version!==pollVersion||disposed)return;await load(section);if(version===pollVersion&&!disposed&&active.value===section)startPoll();},2500);}
function changeTab(scope:Scope){if(locked.value||!canRead(scope))return;if(open.value&&dirty.value){deferredChange=()=>{active.value=scope;};discardOpen.value=true;return;}open.value=false;active.value=scope;}
function clearFilters() {
  query.value = '';
  filter.value = 'all';
  page.value = 1;
}
async function goToPage(next: number) {
  page.value = Math.max(1, Math.min(next, pages.value));
  await nextTick();
  resultList.value?.focus({ preventScroll: true });
  resultList.value?.scrollIntoView({ block: 'start' });
}
function fill(row:Data){
  for(const key of Object.keys(form))delete form[key];for(const field of editorFields.value)form[field.key]=String(row[field.key]??(field.type==='number'?field.key==='storageQuotaMb'?10240:field.key==='uploadMaxMb'?10:field.key==='pointsValidityDays'?365:0:field.boolean?false:field.type==='select'?field.options?.[0]?.value||'':''));
  if(mode.value==='organization-create'){form.status='active';form.planId='';}if(mode.value==='organization-edit')form.planId=String(row.planId||'');
  if(mode.value==='broadcast'){form.audience='all';form.templateId='';form.scheduledAt='';}if(mode.value==='cancel-broadcast')form.reason='';
  selection.paymentMethods=[...(row.paymentMethods||[])];selection.shareChannels=[...(row.shareChannels||[])];selection.tenantIds=[...(row.tenantIds||[])];selection.channels=['inapp'];selection.userIds=[];
  environmentText.value=(row.environments||[]).join(', ');bulkText.value='';bulkIssues.value=[];bulkResult.value=null;userQuery.value='';
  confirmed.value=false;deleteName.value='';actionError.value='';checked.value=false;inspectionConfirmed.value=false;inspected.value=[];inspectionQuery.value='';requestKey.value=newRequestKey();
  original.value=bodySnapshot.value;
}
function begin(next:Mode,row?:Data){
  if(busy.value)return;if(needsCheck.value){open.value=true;return;}if(open.value&&dirty.value)return;
  const section:Scope=next==='settings'?'settings':next==='flag'?'flags':next.startsWith('organization-')?'organizations':next==='export'?'exports':next==='detail'?active.value:'notifications';
  if(!canRead(section)||next!=='detail'&&!session.can(next==='settings'||next==='flag'?'system.write':next.startsWith('organization-')?'users.write':next==='export'?'data.export':'cms.write'))return;
  catalogError.value = '';
  changedOnly.value = false;
  message.value = '';
  catalogVersion++;editorVersion++;source.value=section;mode.value=next;target.value=row?JSON.parse(JSON.stringify(row)):null;fill(row||{});open.value=true;
  if(next.startsWith('organization-')||next==='flag'&&form.scope==='tenants')void loadCatalog();
}
function close(){if(busy.value)return;if(dirty.value&&!needsCheck.value){deferredChange=()=>{open.value=false;};discardOpen.value=true;return;}open.value=false;}
function discard(){if(locked.value)return;original.value=bodySnapshot.value;open.value=false;discardOpen.value=false;const change=deferredChange;deferredChange=null;change?.();}
function applyTemplate(){if(locked.value||mode.value!=='broadcast')return;const value=templates.value.find(row=>row.id===form.templateId);if(value){form.title=value.title;form.body=value.body;form.link=value.link;}}
function toggleUser(id:string){if(locked.value)return;if(selection.userIds.includes(id))selection.userIds=selection.userIds.filter(value=>value!==id);else if(selection.userIds.length<500)selection.userIds=[...selection.userIds,id];else actionError.value='每次最多选择 500 个用户。';}
function prepare(){
  if(mode.value==='template-delete')return {};
  if(mode.value==='export'){if(!exportTables.includes(exportTable.value))throw new Error('请选择有效导出范围。');return {table:exportTable.value,requestKey:requestKey.value};}
  if(mode.value==='organization-bulk'){const parsed=parseOrganizationCSV(bulkText.value);bulkIssues.value=parsed.issues;if(parsed.issues.length||!parsed.inputs.length)throw new Error('请先修正所有批量输入问题。');return parsed.inputs;}
  const body=fieldBody(editorFields.value,form);
  if(body.link&&!localPath(body.link))throw new Error('跳转地址必须为安全的站内路径。');
  if(mode.value==='settings'){
    if(body.supportEmail&&!/^[^\s@<>]+@[^\s@<>]+$/.test(body.supportEmail))throw new Error('客服邮箱格式无效。');
    if(body.maintenanceMode&&!body.maintenanceNotice)throw new Error('维护模式需要提示文案。');
    if(!selection.paymentMethods.length)throw new Error('至少选择一种支付方式。');
    if(body.shareEnabled&&(!selection.shareChannels.length||!body.shareMessageTemplate))throw new Error('分享需要渠道与文案模板。');
    body.paymentMethods=[...selection.paymentMethods];body.shareChannels=[...selection.shareChannels];body.expectedUpdatedAt=target.value?.updatedAt||'0001-01-01T00:00:00Z';
  }
  if(mode.value==='flag'){
    if(form.scope==='tenants'&&(catalogLoading.value||catalogError.value||!selection.tenantIds.length))throw new Error('请成功读取并选择有效机构。');
    body.tenantIds=form.scope==='tenants'?[...selection.tenantIds]:[];body.environments=form.scope==='environment'?environmentText.value.split(/[,，\s]+/).map(value=>value.trim()).filter(Boolean):[];
    if(form.scope==='environment'&&!body.environments.length)throw new Error('请选择至少一个有效环境。');body.expectedUpdatedAt=target.value?.updatedAt||'0001-01-01T00:00:00Z';
  }
  if(mode.value.startsWith('organization-')){
    if(mode.value==='organization-create'){
      if(form.adminPassword!==form.confirmPassword)throw new Error('两次初始密码不一致。');
      if(Array.from(form.adminPassword||'').length<8||Array.from(form.adminPassword||'').length>128)throw new Error('密码需为 8–128 字符。');
      if(!/^[a-zA-Z0-9_-]{2,20}$/.test(form.code)||!/^[a-zA-Z0-9_-]{3,32}$/.test(form.adminUsername))throw new Error('机构编码或管理员账号格式无效。');delete body.confirmPassword;
    }else{if(body.quotaPoints<Number(target.value?.usedPoints||0))throw new Error('积分额度不能低于已使用积分。');body.expectedUpdatedAt=target.value?.updatedAt||'0001-01-01T00:00:00Z';}
    if(mode.value==='organization-create'||form.planId!==String(target.value?.planId||'')){
      if(catalogError.value||catalogLoading.value)throw new Error('请先成功读取套餐。');
      if(form.planId&&!plans.value.some(row=>row.id===form.planId&&row.enabled))throw new Error('请选择有效套餐或解除绑定。');body.planId=form.planId;
    }
  }
  if(mode.value==='broadcast'){
    body.scheduledAt=form.scheduledAt?isoDate(form.scheduledAt):'';if(body.scheduledAt&&Date.parse(body.scheduledAt)<=Date.now())throw new Error('定时发送需要未来时间。');
    if(form.audience==='selected'&&(catalogError.value||catalogLoading.value||!selection.userIds.length))throw new Error('请成功读取并选择至少一个有效用户。');
    body.userIds=form.audience==='selected'?[...selection.userIds]:[];body.channels=[...new Set(['inapp',...selection.channels])];body.requestKey=requestKey.value;body.templateId=form.templateId||'';
  }
  if(mode.value==='template-edit'||mode.value==='cancel-broadcast')body.expectedUpdatedAt=target.value?.updatedAt||'0001-01-01T00:00:00Z';
  if(mode.value==='template-edit')body.kind=target.value?.kind||'system';if(mode.value==='template-create')body.requestKey=requestKey.value;
  return body;
}
function savedMessage(operation: Exclude<Mode, 'detail'>, result: Data) {
  switch (operation) {
    case 'settings': return '站点配置已保存。';
    case 'flag': return '灰度策略已保存。';
    case 'organization-create': return '机构与管理员账号已开通。';
    case 'organization-edit': return '机构套餐与额度已保存。';
    case 'organization-bulk': return '本批开通 ' + result.created.length + ' 个机构。';
    case 'template-create': return '通知模板已创建。';
    case 'template-edit': return '通知模板已更新。';
    case 'template-delete': return '通知模板已删除。';
    case 'cancel-broadcast': return '定时通知已取消。';
    case 'export': return '导出任务已创建，可在列表查看生成结果。';
    case 'broadcast':
      if (result.status === 'scheduled') return '通知排期已保存，请以发送记录为准。';
      return `已写入 ${result.recipients} 条站内通知，外部入队 ${result.externalQueued || 0} 条，入队前跳过 ${result.externalSkipped || 0} 条。`;
  }
}
async function save(){
  if(locked.value||mode.value==='detail'||!session.can(permission())||!canRead(source.value))return;
  if(!confirmed.value){actionError.value='请先核对内容与本次操作影响。';return;}if(mode.value==='template-delete'&&deleteName.value!==target.value?.name){actionError.value='请填写完整模板名称确认删除。';return;}
  let body:Data|Data[];try{body=prepare();}catch(failure){actionError.value=formatApiError(failure);return;}
  const section=source.value,operation=mode.value,record=target.value?JSON.parse(JSON.stringify(target.value)):null,identity=account();
  pending.value={scope:section,mode:operation,id:String(record?.id||record?.key||''),...(['broadcast','template-create','export'].includes(operation)?{requestKey:requestKey.value}:{})};persist(pending.value);
  saving.value=true;actionError.value='';versions[section]=(versions[section]||0)+1;loading[section]=false;catalogVersion++;catalogLoading.value=false;
  try{
    let result:Data;
    if(operation==='settings')result=await api.patch<Data>('/api/admin/v1/system/settings',body);
    else if(operation==='flag')result=await api.patch<Data>('/api/admin/v1/system/flags/'+encodeURIComponent(record.key),body);
    else if(operation==='organization-create')result=await api.post<Data>('/api/admin/v1/organizations',body);
    else if(operation==='organization-edit')result=await api.patch<Data>('/api/admin/v1/organizations/'+encodeURIComponent(record.id),body);
    else if(operation==='organization-bulk')result=await api.post<Data>('/api/admin/v1/organizations/bulk',body);
    else if(operation==='broadcast')result=await api.post<Data>('/api/admin/v1/notifications/broadcast',body);
    else if(operation==='cancel-broadcast')result=await api.post<Data>('/api/admin/v1/notifications/broadcasts/'+encodeURIComponent(record.id)+'/cancel',body);
    else if(operation==='template-create')result=await api.post<Data>('/api/admin/v1/notifications/templates',body);
    else if(operation==='template-edit')result=await api.patch<Data>('/api/admin/v1/notifications/templates/'+encodeURIComponent(record.id),body);
    else if(operation==='template-delete')result=await api.delete<Data>('/api/admin/v1/notifications/templates/'+encodeURIComponent(record.id)+'?expectedUpdatedAt='+encodeURIComponent(record.updatedAt||'0001-01-01T00:00:00Z'));
    else result=await api.post<Data>('/api/admin/v1/export-jobs',body);
    if(disposed||identity!==account())return;persist(null);pending.value=null;
    if (operation === 'organization-bulk' && result.failed?.length) {
      bulkResult.value = { created: result.created, failed: result.failed };
      const failedIndexes = new Set((result.failed as string[]).map(value => /^第 (\d+) 行/.exec(value)?.[1] || ''));
      const sourceLines = bulkText.value.split(/\r?\n/).filter(value => value.trim() && !value.trim().startsWith('#'));
      bulkText.value = sourceLines.filter((_, index) => failedIndexes.has(String(index + 1))).join('\n');
      confirmed.value = false;
      message.value = `本批开通 ${result.created.length} 个机构，失败 ${result.failed.length} 个。`;
    } else {
      open.value = false;
      message.value = savedMessage(operation, result);
    }
    if(operation==='organization-create'){form.adminPassword='';form.confirmPassword='';}original.value=bodySnapshot.value;
  }catch(failure){if(disposed||identity!==account())return;needsCheck.value=!(failure instanceof ApiError)||failure.commitUnconfirmed||failure.status>=500||failure.status===409;checked.value=false;inspectionConfirmed.value=false;inspected.value=[];actionError.value=needsCheck.value?'结果未确认或记录已变化，请先查询核对，不要重复提交。':formatApiError(failure);if(!needsCheck.value){persist(null);pending.value=null;}}
  finally{saving.value=false;}
  if(!disposed&&identity===account()&&!needsCheck.value&&!actionError.value){await load(section);if(section==='notifications')void loadTemplates();if(section==='exports'||section==='notifications')startPoll();}
}
async function inspect(){
  if(busy.value||!needsCheck.value||!pending.value)return;const operation={...pending.value},identity=account();if(!canRead(operation.scope)){actionError.value='当前账号没有本次操作记录的读取权限。';return;}
  checking.value=true;checked.value=false;inspectionConfirmed.value=false;actionError.value='';inspected.value=[];versions[operation.scope]=(versions[operation.scope]||0)+1;loading[operation.scope]=false;
  try{const data=operation.mode.startsWith('template-')?await api.get<Data[]>('/api/admin/v1/notifications/templates'):await fetchRows(operation.scope);if(disposed||identity!==account()||!needsCheck.value||!canRead(operation.scope))return;
    if(operation.mode.startsWith('template-'))templates.value=data;else{rows[operation.scope]=data;loaded[operation.scope]=true;}
    inspected.value=operation.id?data.filter(row=>String(row.id||row.key||'')===operation.id):operation.requestKey?data.filter(row=>row.requestKey===operation.requestKey&&row.createdAdminId===session.admin?.id):data;
    inspectionQuery.value=operation.id||operation.requestKey?'':form.title||form.name||'';checked.value=true;
  }catch(failure){if(!disposed&&identity===account())actionError.value=formatApiError(failure);}finally{checking.value=false;}
}
function accept(){if(!checked.value||!inspectionConfirmed.value||busy.value)return;persist(null);pending.value=null;needsCheck.value=false;open.value=false;form.adminPassword='';form.confirmPassword='';bulkText.value='';original.value=bodySnapshot.value;message.value='已读取服务器记录；继续修改请从最新内容重新打开。';void load(source.value);}
async function download(kind: 'csv' | 'json', job?: Data) {
  if (downloading.value || !session.can('data.export')) return;
  if (job && (job.status !== 'succeeded' || expired(job))) return;
  const table = exportTable.value;
  const identity = account();
  downloading.value = true;
  downloadError.value = '';
  message.value = '';
  try {
    let file: Blob;
    let filename: string;
    if (job || kind === 'csv') {
      const path = job
        ? '/api/admin/v1/export-jobs/' + encodeURIComponent(job.id) + '/download'
        : '/api/admin/v1/export.csv?table=' + encodeURIComponent(table);
      file = await api.assetBlob(path);
      filename = job?.fileName || `starpage-${job?.table || table}.csv`;
    } else {
      const result = await api.get<Data>('/api/admin/v1/export');
      file = new Blob([JSON.stringify(result, null, 2)], { type: 'application/json' });
      filename = 'starpage-admin-data.json';
    }
    if (disposed || identity !== account() || !session.can('data.export')) return;
    saveBlob(file, filename);
    if (active.value === 'exports') message.value = '已发起下载 · ' + filename;
  } catch (failure) {
    if (!disposed && identity === account()) downloadError.value = formatApiError(failure);
  } finally {
    downloading.value = false;
  }
}
function expired(job:Data){return job.completedAt&&Date.parse(job.completedAt)+86400000<=Date.now();}
function bytes(value:unknown){const amount=Number(value);return Number.isFinite(amount)?amount<1024?`${amount} B`:amount<1048576?`${(amount/1024).toFixed(1)} KB`:`${(amount/1048576).toFixed(1)} MB`:'—';}
function summary(row:Data){return row.summary||row.description||row.body||row.needs||'';}
function deliverySummary(row:Data){const value=row.delivery;if(!value||!['pending','delivered','failed','skipped'].every(key=>Number.isInteger(value[key])&&value[key]>=0))return row.externalQueued>0?'最终投递结果尚未提供':'';return `待投递 ${value.pending} · 已交付 ${value.delivered} · 失败 ${value.failed} · 跳过 ${value.skipped}`;}
function paymentLabel(value:string){return value==='wechat'?'微信支付':label(value);}
function shareLabel(value:string){return value==='wechat'?'微信':label(value);}
function pretty(value: unknown) {
  return value === undefined ? '未记录' : JSON.stringify(value, null, 2);
}
function detailValue(key: string, value: unknown) {
  if (value === '' || value == null) return '—';
  if (key.endsWith('At')) return date(value);
  if (key === 'channels' && Array.isArray(value)) return value.map(label).join('、');
  if (key === 'audience' && value === 'active') return '最近 30 天登录用户';
  if (key === 'actorType') return actorLabels[String(value)] || value;
  if (key === 'size') return String(value) + ' B';
  if (['status', 'audience', 'table'].includes(key)) return label(value);
  return value;
}
function settingValue(field: Field, value: unknown) {
  if (value === '' || value == null) return '—';
  if (field.boolean) return value ? '开启' : '关闭';
  if (field.key === 'pointsValidityDays' && value === 0) return '0（不过期）';
  return value;
}
function isRequired(field: Field) {
  if (field.key === 'maintenanceNotice') return form.maintenanceMode === 'true';
  if (field.key === 'shareMessageTemplate') return form.shareEnabled === 'true';
  return field.required || field.type === 'number';
}
function visibility(){if(document.hidden)stopPoll();else startPoll();}
function beforeUnload(event:BeforeUnloadEvent){if(locked.value||open.value&&dirty.value){event.preventDefault();event.returnValue='';}}
watch(active, () => {
  clearFilters();
  message.value = '';
  void load();
  if (active.value === 'notifications') void loadTemplates();
  if (active.value === 'exports' || active.value === 'notifications') startPoll();
  else stopPoll();
});
watch(actionError, error => {
  if (error && open.value) actionNotice.value?.focus();
}, { flush: 'post' });
watch([query, filter], () => page.value = 1);
watch([bodySnapshot, exportTable], () => {
  confirmed.value = false;
  if (!locked.value && open.value) actionError.value = '';
}, { flush: 'sync' });
watch(bulkText, () => { bulkIssues.value = []; }, { flush: 'sync' });
watch(()=>form.scope,()=>{if(mode.value==='flag'&&open.value){catalogVersion++;catalogError.value='';catalogLoading.value=false;if(form.scope==='tenants')void loadCatalog();}});
watch(()=>form.audience,()=>{if(mode.value==='broadcast'&&open.value){catalogVersion++;catalogLoading.value=false;catalogError.value='';if(form.audience==='selected')void loadCatalog();}});
watch(open,value=>{if(!value){editorVersion++;catalogVersion++;catalogLoading.value=false;form.adminPassword='';form.confirmPassword='';}});
watch(()=>available.value.map(tab=>tab.key).join(','),()=>{for(const tab of tabs)if(!canRead(tab.key)){versions[tab.key]=(versions[tab.key]||0)+1;rows[tab.key]=[];loaded[tab.key]=false;loading[tab.key]=false;}if(!available.value.some(tab=>tab.key===active.value)&&available.value[0])active.value=available.value[0].key;});
watch(() => session.admin?.id, () => {
  editorVersion++;
  catalogVersion++;
  templateVersion++;
  open.value = false;
  discardOpen.value = false;
  deferredChange = null;
  needsCheck.value = false;
  pending.value = null;
  checked.value = false;
  inspectionConfirmed.value = false;
  inspected.value = [];
  inspectionQuery.value = '';
  target.value = null;
  message.value = '';
  actionError.value = '';
  downloadError.value = '';
  templateError.value = '';
  templateLoading.value = false;
  clearFilters();
  for (const tab of tabs) {
    versions[tab.key] = (versions[tab.key] || 0) + 1;
    rows[tab.key] = [];
    loaded[tab.key] = false;
    loading[tab.key] = false;
    errors[tab.key] = '';
  }
  templates.value = [];
  organizations.value = [];
  users.value = [];
  plans.value = [];
  for (const key of Object.keys(form)) delete form[key];
  bulkText.value = '';
  bulkResult.value = null;
  original.value = bodySnapshot.value;
  if (session.admin?.id) {
    restore();
    void load();
  }
}, { flush: 'post' });
onMounted(()=>{restore();if(!canRead(active.value)&&available.value[0])active.value=available.value[0].key;else void load();void loadEnvironment();document.addEventListener('visibilitychange',visibility);window.addEventListener('beforeunload',beforeUnload);});
onBeforeRouteLeave(to=>{if(session.signedIn===false)return true;if(locked.value){message.value='请先完成当前操作或查询未确认结果。';return false;}if(open.value&&dirty.value){deferredChange=()=>{void router.push(to.fullPath);};discardOpen.value=true;return false;}return true;});
onBeforeUnmount(()=>{disposed=true;editorVersion++;catalogVersion++;templateVersion++;envVersion++;stopPoll();for(const tab of tabs)versions[tab.key]=(versions[tab.key]||0)+1;form.adminPassword='';form.confirmPassword='';bulkText.value='';document.removeEventListener('visibilitychange',visibility);window.removeEventListener('beforeunload',beforeUnload);});
</script>

<template>
  <div class="system-console">
    <header class="admin-page-head">
      <div>
        <h2>系统与审计</h2>
        <div class="system-context">
          <span><AdminIcon name="admin" :size="16" />{{ session.displayName }} · {{ session.roleName }}</span>
          <span>{{ session.permissions.includes('*') ? '全部权限' : session.permissions.length + ' 项权限' }}</span>
          <button v-if="environmentError" class="admin-text-btn danger" @click="loadEnvironment">重试环境信息</button>
          <span v-else>部署环境 {{ environment || '读取中…' }}</span>
        </div>
      </div>
      <div class="admin-head-actions">
        <button class="admin-secondary" :disabled="loading[active] || locked || !available.length" @click="load()">
          <AdminIcon name="refresh" :size="17" />刷新当前分区
        </button>
        <button v-if="session.can('data.export')" class="admin-secondary" :disabled="locked" @click="changeTab('exports')">
          <AdminIcon name="download" :size="17" />数据导出
        </button>
      </div>
    </header>

    <nav v-if="available.length" class="system-tabs admin-panel" aria-label="系统分区">
      <button
        v-for="tab in available"
        :key="tab.key"
        :aria-pressed="active === tab.key"
        :disabled="locked || open"
        @click="changeTab(tab.key)"
      >
        <AdminIcon :name="tabIcons[tab.key]" :size="17" />{{ tab.label }}
      </button>
    </nav>
    <p v-else class="admin-panel console-empty">当前账号没有系统分区读取权限。</p>

    <template v-if="available.length">
      <div v-if="message" class="console-message system-feedback">
        <span role="status">{{ message }}</span>
        <button class="admin-text-btn" aria-label="关闭操作提示" @click="message = ''"><AdminIcon name="close" /></button>
      </div>
      <div v-if="needsCheck" class="console-error" role="alert">
        有一项操作待核对。
        <button @click="open = true">查询本次结果</button>
      </div>
      <div v-if="errors[active]" class="console-error" role="alert">
        <span>{{ errors[active] }}<template v-if="loaded[active]">，当前显示上次读取的{{ current.label }}。</template></span>
        <button :disabled="locked || loading[active]" @click="load()">重新读取{{ current.label }}</button>
      </div>
      <p v-if="loading[active] && !loaded[active]" class="admin-panel console-loading" role="status">
        读取{{ current.label }}…
      </p>

      <template v-else-if="active === 'settings'">
        <section v-if="settings" class="admin-panel system-card system-settings">
          <header class="admin-panel-head system-card-head">
            <div>
              <h3>当前站点配置</h3>
              <p>最近更新 {{ date(settings.updatedAt) }} · {{ settings.updatedBy || '尚无操作记录' }}</p>
            </div>
            <button v-if="session.can('system.write')" class="admin-primary" :disabled="locked" @click="begin('settings', settings)">
              <AdminIcon name="edit" :size="17" />编辑站点配置
            </button>
            <span v-else class="admin-status">只读</span>
          </header>
          <div class="system-settings-grid">
            <section v-for="group in settingsGroups" :key="group.key" class="system-settings-group">
              <h4>{{ group.title }}</h4>
              <dl class="system-dl">
                <div v-if="group.key === 'payment'">
                  <dt>支付方式</dt>
                  <dd>{{ (settings.paymentMethods || []).map(paymentLabel).join('、') || '未提供' }}</dd>
                </div>
                <div v-if="group.key === 'share'">
                  <dt>分享渠道</dt>
                  <dd>{{ (settings.shareChannels || []).map(shareLabel).join('、') || '未提供' }}</dd>
                </div>
                <div v-for="field in group.fields" :key="field.key">
                  <dt>{{ field.label }}</dt>
                  <dd>
                    <span
                      v-if="field.boolean && settings[field.key] != null"
                      class="admin-status"
                      :class="{ active: settings[field.key] && field.key !== 'maintenanceMode', pending: settings[field.key] && field.key === 'maintenanceMode' }"
                    >{{ settingValue(field, settings[field.key]) }}</span>
                    <template v-else>{{ settingValue(field, settings[field.key]) }}</template>
                  </dd>
                </div>
              </dl>
            </section>
          </div>
          <p v-if="settings.maintenanceMode" class="system-note system-warning">维护模式已开启，用户写入操作受限。</p>
        </section>
        <p v-else-if="!errors.settings" class="admin-panel console-empty">暂无站点配置。</p>
      </template>

      <template v-else>
        <section v-if="active === 'exports'" class="admin-panel system-export">
          <div class="system-actions">
            <label class="admin-field">
              <span>导出范围</span>
              <select v-model="exportTable" aria-label="导出范围" :disabled="locked || downloading">
                <option v-for="table in exportTables" :key="table" :value="table">{{ label(table) }}</option>
              </select>
            </label>
            <button class="admin-secondary" :disabled="downloading || locked" @click="download('csv')">
              <AdminIcon name="download" :size="17" />导出 CSV
            </button>
            <button class="admin-primary" :disabled="locked" @click="begin('export')">
              <AdminIcon name="plus" :size="17" />创建异步导出
            </button>
            <button class="admin-secondary" :disabled="downloading || locked" @click="download('json')">下载基础数据 JSON</button>
          </div>
          <p class="system-text">
            CSV 按所选范围导出，异步文件生成后保留 24 小时。基础 JSON 包含用户、订单、积分流水与审计记录，用户手机号已脱敏。
          </p>
          <p v-if="downloading" class="system-text" role="status">正在准备下载…</p>
          <div v-if="downloadError" class="console-error" role="alert">{{ downloadError }}</div>
        </section>

        <section v-if="loaded[active] || active === 'notifications' || active === 'organizations'" class="admin-panel system-records">
          <div v-if="active === 'notifications'" class="system-actions system-tools">
            <button v-if="session.can('cms.write')" class="admin-primary" :disabled="locked" @click="begin('broadcast')">
              <AdminIcon name="plus" :size="17" />新建通知
            </button>
            <button v-if="session.can('cms.write')" class="admin-secondary" :disabled="locked" @click="begin('template-create')">新建通知模板</button>
            <span class="system-text">站内数量按写入统计，外部送达情况请查看投递回执。</span>
          </div>
          <div v-if="active === 'organizations'" class="system-actions system-tools">
            <button v-if="session.can('users.write')" class="admin-primary" :disabled="locked" @click="begin('organization-create')">
              <AdminIcon name="plus" :size="17" />开通机构
            </button>
            <button v-if="session.can('users.write')" class="admin-secondary" :disabled="locked" @click="begin('organization-bulk')">批量开通</button>
            <span class="system-text">机构管理员使用独立账号。调整额度时保留原套餐到期时间。</span>
          </div>
          <form v-if="loaded[active]" class="console-filters" role="search" :aria-label="current.label" @submit.prevent>
            <label>
              搜索当前记录
              <input
                v-model="query"
                type="search"
                :placeholder="active === 'audit' ? '操作者、动作、IP、对象或请求 ID' : '名称、摘要或记录 ID'"
                :disabled="busy"
              />
            </label>
            <label v-if="stateOptions.length">
              {{ active === 'audit' ? '账号类型' : '记录状态' }}
              <select v-model="filter" :aria-label="active === 'audit' ? '账号类型' : '记录状态'" :disabled="busy">
                <option value="all">全部</option>
                <option v-for="value in stateOptions" :key="value" :value="value">
                  {{ active === 'audit' ? actorLabels[value] || value : label(value) }}
                </option>
              </select>
            </label>
            <button v-if="hasFilters" class="admin-text-btn" type="button" :disabled="busy" @click="clearFilters">重置筛选</button>
            <span role="status">
              已读取 {{ rows[active].length }} 条<template v-if="hasFilters">，筛选 {{ filtered.length }} 条</template>
              <template v-if="active === 'notifications' || active === 'exports'"> · 自动刷新</template>
              <template v-else-if="loading[active]"> · 正在刷新…</template>
            </span>
          </form>

          <div v-if="active === 'flags' && visible.length" ref="resultList" class="system-cards" tabindex="-1">
            <article v-for="row in visible" :key="row.key" class="system-card system-flag">
              <div>
                <header class="system-card-head">
                  <h3>{{ row.name }}</h3>
                  <span class="admin-status" :class="{ active: row.enabled }">{{ row.enabled ? '已开启' : '已关闭' }}</span>
                </header>
                <code class="system-text">{{ row.key }}</code>
                <p v-if="row.description">{{ row.description }}</p>
              </div>
              <div class="system-rollout">
                <div><span>{{ label(row.scope) }}</span><strong>{{ row.rollout }}% 灰度</strong></div>
                <progress :value="row.rollout" max="100" :aria-label="row.name + '灰度比例'"></progress>
                <p v-if="row.scope === 'tenants'">{{ (row.tenantIds || []).length }} 个机构</p>
                <p v-if="row.scope === 'environment'">{{ (row.environments || []).join('、') }}</p>
              </div>
              <div>
                <p class="system-text">更新 {{ date(row.updatedAt) }} · {{ row.updatedBy || '—' }}</p>
                <button v-if="session.can('system.write')" class="admin-secondary" :disabled="locked" @click="begin('flag', row)">编辑灰度策略</button>
              </div>
            </article>
          </div>
          <div
            v-else-if="visible.length"
            ref="resultList"
            class="console-table-wrap"
            role="region"
            :aria-label="current.label + '列表'"
            tabindex="0"
          >
            <table class="admin-table system-table" :class="{ 'system-audit': active === 'audit' }">
              <thead>
                <tr>
                  <th v-for="heading in headers" :key="heading" scope="col">{{ heading }}</th>
                  <th scope="col">操作</th>
                </tr>
              </thead>
              <tbody>
                <tr v-for="row in visible" :key="row.id">
                  <td>
                    <button class="system-title" :disabled="locked" @click="begin('detail', row)">
                      {{ active === 'audit' && row.summary ? row.summary : name(row) }}
                    </button>
                    <small v-if="active === 'audit' && row.summary">{{ row.action }}</small>
                    <small v-if="active === 'organizations'">{{ row.code }}</small>
                    <code>{{ row.id }}</code>
                  </td>
                  <td :data-label="headers[1]">
                    <template v-if="active === 'audit'">
                      <strong>{{ row.actorName || row.actorId || '—' }}</strong>
                      <small>{{ actorLabels[row.actorType] || row.actorType }}</small>
                      <small>{{ row.ip || '无 IP' }}</small>
                    </template>
                    <template v-else>
                      <span class="admin-status" :class="row.status">{{ label(row.status || row.audience) }}</span>
                      <small v-if="active === 'notifications'">
                        {{ row.audience === 'active' ? '最近 30 天登录用户' : label(row.audience) }} · {{ (row.channels || ['inapp']).map(label).join('、') }}
                      </small>
                      <small v-if="active === 'exports'">{{ label(row.table) }}<span v-if="expired(row)"> · 产物已过期</span></small>
                      <small v-if="active === 'organizations'">{{ row.planName || '未绑定套餐' }}<span v-if="row.planExpiresAt"> · {{ date(row.planExpiresAt) }}</span></small>
                    </template>
                  </td>
                  <td :data-label="headers[2]">
                    <template v-if="active === 'audit'">
                      {{ row.resourceType || '—' }}
                      <code>{{ row.resourceId || '—' }}</code>
                    </template>
                    <template v-else>
                      <span v-if="summary(row)" class="system-summary">{{ summary(row) }}</span>
                      <template v-if="active === 'organizations'">
                        <strong>{{ row.usedPoints }} / {{ row.quotaPoints }} 积分</strong>
                        <small>存储 {{ row.storageQuotaMb }} MB</small>
                      </template>
                      <template v-if="active === 'exports'">
                        <strong>{{ bytes(row.size) }}</strong>
                        <small v-if="row.error" class="system-error-text">{{ row.error }}</small>
                      </template>
                      <template v-if="active === 'notifications'">
                        <small>站内 {{ row.recipients }} · 外部入队 {{ row.externalQueued || 0 }} · 入队前跳过 {{ row.externalSkipped || 0 }}</small>
                        <small v-if="deliverySummary(row)" class="system-delivery">{{ deliverySummary(row) }}</small>
                        <small v-if="row.scheduledAt">排期 {{ date(row.scheduledAt) }}</small>
                        <small v-if="row.error" class="system-error-text">{{ row.error }}</small>
                      </template>
                      <template v-if="active === 'consultations'">
                        <strong>{{ row.contact }}</strong>
                        <small>{{ row.phone }}</small>
                      </template>
                    </template>
                  </td>
                  <td :data-label="headers[3]">
                    {{ date(row.updatedAt || row.completedAt || row.createdAt) }}
                    <code v-if="active === 'audit'">{{ row.requestId || '无请求 ID' }}</code>
                    <small v-else>{{ row.createdBy || row.updatedBy }}</small>
                  </td>
                  <td>
                    <div class="system-actions">
                      <button class="admin-text-btn" :disabled="locked" @click="begin('detail', row)">查看详情</button>
                      <button v-if="active === 'organizations' && session.can('users.write')" class="admin-text-btn" :disabled="locked" @click="begin('organization-edit', row)">编辑套餐与额度</button>
                      <button v-if="active === 'notifications' && row.status === 'scheduled' && session.can('cms.write')" class="admin-text-btn danger" :disabled="locked" @click="begin('cancel-broadcast', row)">取消定时通知</button>
                      <button v-if="active === 'exports' && row.status === 'succeeded' && !expired(row)" class="admin-text-btn" :disabled="downloading || locked" @click="download('csv', row)">下载产物</button>
                    </div>
                  </td>
                </tr>
              </tbody>
            </table>
          </div>
          <p v-else-if="!errors[active]" class="console-empty">
            {{ hasFilters ? '当前条件下没有' + current.label + '，请调整筛选条件。' : '暂无' + current.label + '。' }}
          </p>
          <nav v-if="pages > 1" class="console-pagination" :aria-label="current.label + '分页'">
            <button class="admin-secondary" :disabled="page <= 1 || busy" @click="goToPage(page - 1)">
              <AdminIcon name="chevron-left" :size="16" />上一页
            </button>
            <span role="status">{{ page }} / {{ pages }}</span>
            <button class="admin-secondary" :disabled="page >= pages || busy" @click="goToPage(page + 1)">
              下一页<AdminIcon name="chevron-right" :size="16" />
            </button>
          </nav>
        </section>

        <section v-if="active === 'notifications'" class="admin-panel system-card">
          <header class="admin-panel-head">
            <h3>通知模板</h3>
            <div class="system-actions">
              <button class="admin-secondary" :disabled="templateLoading || locked" @click="loadTemplates">
                <AdminIcon name="refresh" :size="16" />刷新模板
              </button>
            </div>
          </header>
          <div v-if="templateError" class="console-error" role="alert">
            {{ templateError }}<button :disabled="locked" @click="loadTemplates">重试模板</button>
          </div>
          <p v-if="templateLoading" class="console-loading" role="status">读取通知模板…</p>
          <div v-if="templates.length" class="system-template-list">
            <article v-for="row in templates" :key="row.id">
              <div>
                <strong>{{ row.name }}</strong>
                <p>{{ row.title }} · {{ row.body }}</p>
                <p class="system-text">更新 {{ date(row.updatedAt) }}</p>
              </div>
              <div v-if="session.can('cms.write')" class="system-actions">
                <button class="admin-text-btn" :disabled="locked" @click="begin('template-edit', row)">编辑模板</button>
                <button class="admin-text-btn danger" :disabled="locked" @click="begin('template-delete', row)">删除模板</button>
              </div>
            </article>
          </div>
          <p v-else-if="!templateLoading && !templateError" class="console-empty">暂无通知模板。</p>
        </section>
      </template>
    </template>

    <AdminModal :open="open" :title="modalTitle" :width="modalWidth" :busy="busy" @close="close">
      <div v-if="open" class="system-detail">
        <h3 v-if="target && (mode !== 'detail' || source === 'organizations')">{{ name(target) }}</h3>
        <div v-if="actionError" ref="actionNotice" class="console-error" role="alert" tabindex="-1">{{ actionError }}</div>

        <template v-if="needsCheck">
          <p class="system-note system-warning">
            请查询本次记录并结合审计核对，查询不会重复提交。
            <template v-if="!pending?.id && !pending?.requestKey && source !== 'settings'">创建记录尚无 ID，可按名称和时间查找。</template>
          </p>
          <p v-if="pending?.id">记录 {{ pending.id }}</p>
          <div class="system-actions">
            <button class="admin-secondary" :disabled="checking" @click="inspect">
              <AdminIcon name="refresh" :size="17" />查询服务器最新记录
            </button>
            <span v-if="checking" class="system-text" role="status">正在查询…</span>
            <span v-else-if="checked" class="system-text" role="status">匹配 {{ inspectionRows.length }} 条</span>
          </div>
          <label v-if="checked && !pending?.id && !pending?.requestKey && source !== 'settings'" class="admin-field">
            <span>筛选核对结果</span>
            <input v-model="inspectionQuery" type="search" />
          </label>
          <p v-if="inspectionRows.length > 20" class="system-text">仅显示前 20 条，请缩小筛选范围。</p>
          <article v-for="row in inspectionRows.slice(0, 20)" :key="row.id || row.key || 'site'" class="system-history">
            <strong>{{ name(row) }} <template v-if="row.id || row.key">· {{ row.id || row.key }}</template></strong>
            <p class="system-text">
              <template v-if="row.status">{{ label(row.status) }} · </template>{{ date(row.updatedAt || row.completedAt || row.createdAt) }}
            </p>
            <p v-if="summary(row)">{{ summary(row) }}</p>
            <dl v-if="source === 'settings'" class="system-dl">
              <div v-for="field in settingsFields" :key="field.key">
                <dt>{{ field.label }}</dt>
                <dd>{{ settingValue(field, row[field.key]) }}</dd>
              </div>
              <div><dt>支付方式</dt><dd>{{ (row.paymentMethods || []).map(paymentLabel).join('、') || '未提供' }}</dd></div>
              <div><dt>分享渠道</dt><dd>{{ (row.shareChannels || []).map(shareLabel).join('、') || '未提供' }}</dd></div>
            </dl>
            <p v-if="row.rollout !== undefined">
              开关 {{ row.enabled ? '开启' : '关闭' }} · {{ label(row.scope) }} · {{ row.rollout }}%
              <template v-if="row.tenantIds?.length"> · {{ row.tenantIds.join('、') }}</template>
              <template v-if="row.environments?.length"> · {{ row.environments.join('、') }}</template>
            </p>
            <p v-if="row.quotaPoints !== undefined">{{ row.usedPoints }} / {{ row.quotaPoints }} 积分 · {{ row.planName || '无套餐' }}</p>
          </article>
          <p v-if="checked && !inspectionRows.length">未找到匹配记录。请结合审计确认结果，创建请求不会自动重发。</p>
          <label v-if="checked" class="console-check">
            <input v-model="inspectionConfirmed" type="checkbox" :disabled="checking" />
            <span>已核对服务器记录与本次操作结果。</span>
          </label>
        </template>

        <template v-else-if="mode === 'detail' && target">
          <dl class="system-dl system-metadata">
            <div v-for="item in detailItems" :key="item.key" :class="{ 'system-wide': ['summary', 'body', 'needs', 'error'].includes(item.key) }">
              <dt>{{ item.title }}</dt>
              <dd>{{ item.value }}</dd>
            </div>
            <div v-if="source === 'notifications' && deliverySummary(target)" class="system-wide">
              <dt>外部投递</dt>
              <dd>{{ deliverySummary(target) }}</dd>
            </div>
          </dl>

          <section v-if="snapshotRows.length" class="system-diff">
            <header class="system-card-head">
              <h3>变更快照 <small>{{ changes.length }} 项有变化</small></h3>
              <label v-if="changes.length && changes.length < snapshotRows.length" class="console-check">
                <input v-model="changedOnly" type="checkbox" />仅看变更字段
              </label>
            </header>
            <table class="admin-table">
              <thead>
                <tr><th scope="col">字段</th><th scope="col">变更前</th><th scope="col">变更后</th></tr>
              </thead>
              <tbody>
                <tr v-for="entry in changedOnly ? changes : snapshotRows" :key="entry.key" :class="{ 'system-changed': entry.changed }">
                  <th scope="row">{{ entry.title || entry.key }}<code v-if="entry.title">{{ entry.key }}</code></th>
                  <td data-label="变更前"><pre>{{ entry.previous }}</pre></td>
                  <td data-label="变更后"><pre>{{ entry.next }}</pre></td>
                </tr>
              </tbody>
            </table>
          </section>
          <p v-else-if="source === 'audit'" class="system-note">这条审计记录没有变更快照。</p>
        </template>

        <template v-else>
          <p v-if="mode === 'settings'" class="system-note">保存后配置生效。请确认协议版本对应的正文已发布。其他管理员更新配置后，需重新读取再编辑。</p>
          <p v-if="mode === 'organization-edit'" class="system-note">已使用 {{ target?.usedPoints }} 积分，额度不能低于已用量。保存相同套餐将保留原到期时间，解除绑定会清除套餐和到期时间。</p>
          <p v-if="mode === 'broadcast'" class="system-note">留空发送时间将立即发送，定时通知按本地时间排期。外部通道需先在服务端配置。</p>
          <p v-if="mode === 'cancel-broadcast'" class="system-note system-warning">仅取消尚未发送的定时通知，已发送通知会保留。</p>

          <template v-if="mode === 'organization-bulk'">
            <p class="system-note">每行九列，依次为机构名称、编码、联系人、电话、积分额度、存储 MB、套餐 ID、管理员账号、初始密码。用英文逗号分隔，支持 CSV 引号，每次最多 100 行。</p>
            <label class="admin-field">
              <span>批量机构 CSV</span>
              <textarea v-model="bulkText" class="system-bulk" aria-label="批量机构 CSV" spellcheck="false" autocomplete="off" :disabled="locked" />
            </label>
            <ul v-if="bulkIssues.length" class="console-error system-issues" role="alert">
              <li v-for="issue in bulkIssues" :key="issue">{{ issue }}</li>
            </ul>
            <div v-if="bulkResult" class="system-note system-warning" role="status">
              <p>已开通 {{ bulkResult.created.length }} 个，失败 {{ bulkResult.failed.length }} 个。输入区仅保留失败行。</p>
              <p v-for="failure in bulkResult.failed" :key="failure">{{ failure }}</p>
            </div>
          </template>
          <template v-else-if="mode === 'template-delete'">
            <p class="system-note system-warning">删除此模板后，已保存通知保留原正文与排期。</p>
            <label class="admin-field">
              <span>输入完整模板名称</span>
              <input v-model="deleteName" :disabled="locked" />
            </label>
          </template>
          <p v-else-if="mode === 'export'" class="system-note">按「{{ label(exportTable) }}」范围生成 CSV。文件生成后可在数据导出列表下载，有效期为 24 小时。</p>
          <template v-else>
            <label v-if="mode === 'broadcast'" class="admin-field">
              <span>使用通知模板（会替换当前正文）</span>
              <select v-model="form.templateId" aria-label="使用通知模板" :disabled="locked || templateLoading || !!templateError" @change="applyTemplate">
                <option value="">不使用模板</option>
                <option v-for="row in templates" :key="row.id" :value="row.id">{{ row.name }}</option>
              </select>
            </label>
            <fieldset v-for="group in editorGroups" :key="group.key" class="system-fields" :disabled="locked">
              <legend v-if="group.title">{{ group.title }}</legend>
              <fieldset v-if="group.key === 'payment'" class="system-option-list">
                <legend>支付方式（至少一种）</legend>
                <label v-for="value in ['wechat', 'alipay']" :key="value">
                  <input v-model="selection.paymentMethods" type="checkbox" :value="value" />{{ paymentLabel(value) }}
                </label>
              </fieldset>
              <div class="system-fields-grid">
                <template v-for="field in group.fields" :key="field.key">
                  <fieldset v-if="field.key === 'shareMessageTemplate'" class="system-option-list system-wide">
                    <legend>分享渠道</legend>
                    <label v-for="value in ['native', 'wechat', 'weibo', 'link']" :key="value">
                      <input v-model="selection.shareChannels" type="checkbox" :value="value" />{{ shareLabel(value) }}
                    </label>
                  </fieldset>
                  <label class="admin-field" :class="{ 'system-wide': field.type === 'textarea' || field.key === 'icpNumber' }">
                    <span>
                      <span :class="{ 'system-required': isRequired(field) }">{{ field.label }}</span>
                      <small v-if="field.type === 'number'" aria-hidden="true">{{ field.min }}–{{ field.max }}</small>
                      <small v-else-if="field.type === 'textarea' && field.max" aria-hidden="true">{{ form[field.key]?.length || 0 }} / {{ field.max }}</small>
                    </span>
                    <select v-if="field.type === 'select'" v-model="form[field.key]" :aria-label="field.label">
                      <option v-for="option in field.options" :key="option.value" :value="option.value">{{ option.label }}</option>
                    </select>
                    <textarea
                      v-else-if="field.type === 'textarea'"
                      v-model="form[field.key]"
                      :aria-label="field.label"
                      :aria-describedby="field.help ? 'system-help-' + field.key : undefined"
                      :maxlength="field.max"
                      :required="isRequired(field)"
                      :rows="mode === 'settings' ? 2 : 4"
                    />
                    <input
                      v-else
                      v-model="form[field.key]"
                      :aria-label="field.label"
                      :aria-describedby="field.help ? 'system-help-' + field.key : undefined"
                      :type="field.type || 'text'"
                      :required="isRequired(field)"
                      :min="field.type === 'number' ? field.min : undefined"
                      :max="field.type === 'number' ? field.max : undefined"
                      :maxlength="field.type !== 'number' ? field.max : undefined"
                      :autocomplete="field.type === 'password' ? 'new-password' : undefined"
                    />
                    <small v-if="field.help" :id="'system-help-' + field.key">{{ field.help }}</small>
                  </label>
                </template>
              </div>
              <p v-if="group.key === 'access' && form.maintenanceMode === 'true'" class="system-note system-warning">维护模式将限制用户写入操作，请核对维护提示文案。</p>
            </fieldset>

            <div v-if="catalogError" class="console-error" role="alert">
              {{ catalogError }}<button :disabled="locked" @click="loadCatalog">重试选择目录</button>
            </div>
            <p v-if="catalogLoading" class="system-text" role="status">读取选择目录…</p>
            <label v-if="mode.startsWith('organization-')" class="admin-field">
              <span>绑定套餐</span>
              <select v-model="form.planId" aria-label="绑定套餐" :disabled="locked || catalogLoading || !!catalogError">
                <option value="">不绑定套餐</option>
                <option v-for="plan in plans.filter(row => row.enabled)" :key="plan.id" :value="plan.id">{{ plan.name }} · {{ plan.period }}</option>
                <option v-if="target?.planId && !plans.some(row => row.id === target?.planId && row.enabled)" :value="target.planId">{{ target.planName || target.planId }}（保留现有绑定）</option>
              </select>
            </label>
            <template v-if="mode === 'flag' && form.scope === 'tenants'">
              <h4>指定机构 <small>已选择 {{ selection.tenantIds.length }} 个</small></h4>
              <div v-if="activeOrganizations.length" class="system-pick-list">
                <label v-for="row in activeOrganizations" :key="row.id">
                  <input v-model="selection.tenantIds" type="checkbox" :value="row.id" :disabled="locked || catalogLoading || !!catalogError" />
                  <span>{{ row.name }} · {{ row.code }}</span>
                </label>
              </div>
              <p v-else-if="!catalogLoading && !catalogError" class="system-text">暂无可选的有效机构。</p>
            </template>
            <label v-if="mode === 'flag' && form.scope === 'environment'" class="admin-field">
              <span>环境代码，逗号分隔</span>
              <input v-model="environmentText" :disabled="locked" placeholder="development, test, staging, production" />
            </label>

            <template v-if="mode === 'broadcast'">
              <fieldset class="system-option-list" :disabled="locked">
                <legend>投递渠道</legend>
                <label v-for="value in ['inapp', 'sms', 'email', 'wechat']" :key="value">
                  <input v-model="selection.channels" type="checkbox" :value="value" :disabled="value === 'inapp'" />{{ label(value) }}
                </label>
              </fieldset>
              <template v-if="form.audience === 'selected'">
                <label class="admin-field">
                  <span>搜索可接收通知的用户</span>
                  <input v-model="userQuery" type="search" :disabled="locked" />
                </label>
                <p class="system-text">已选择 {{ selection.userIds.length }} / 500 个用户，列表显示前 100 个搜索结果。</p>
                <div v-if="selectableUsers.length" class="system-pick-list">
                  <label v-for="row in selectableUsers.slice(0, 100)" :key="row.user.id">
                    <input type="checkbox" :checked="selection.userIds.includes(row.user.id)" :disabled="locked || catalogLoading || !!catalogError" @change="toggleUser(row.user.id)" />
                    <span>{{ row.user.nickname }} · {{ row.user.id }}</span>
                  </label>
                </div>
                <p v-else-if="!catalogLoading && !catalogError" class="system-text">没有符合条件的有效用户。</p>
              </template>
            </template>
          </template>
          <div class="system-confirm">
            <p v-if="changedSettings.length" class="system-text">待修改 {{ changedSettings.length }} 项 · {{ changedSettings.join('、') }}</p>
            <label class="console-check">
              <input v-model="confirmed" type="checkbox" :disabled="locked" />
              <span>已核对内容、对象和本次操作影响，确认提交。</span>
            </label>
          </div>
        </template>
      </div>
      <template #footer>
        <button class="admin-secondary" :disabled="busy" @click="close">关闭</button>
        <button v-if="needsCheck" class="admin-primary" :disabled="!checked || !inspectionConfirmed || checking" @click="accept">已核对，关闭本次操作</button>
        <button
          v-else-if="mode !== 'detail' && session.can(permission())"
          class="admin-primary"
          :class="{ danger: mode === 'template-delete' || mode === 'cancel-broadcast' }"
          :disabled="locked || !confirmed || catalogLoading || (mode === 'template-delete' && deleteName !== target?.name)"
          @click="save"
        >{{ saving ? '提交中…' : '确认提交' }}</button>
      </template>
    </AdminModal>

    <AdminModal :open="discardOpen" title="放弃未保存内容？" width="460px" :busy="busy" @close="discardOpen = false">
      <p class="system-note">当前内容尚未提交，放弃后需重新打开编辑。</p>
      <template #footer>
        <button class="admin-secondary" @click="discardOpen = false">继续编辑</button>
        <button class="admin-primary danger" :disabled="locked" @click="discard">放弃修改</button>
      </template>
    </AdminModal>
  </div>
</template>
