export type Data=Record<string,any>;
export type Scope='audit'|'flags'|'settings'|'notifications'|'organizations'|'consultations'|'exports';
export type Mode='detail'|'settings'|'flag'|'organization-create'|'organization-edit'|'organization-bulk'|'broadcast'|'cancel-broadcast'|'template-create'|'template-edit'|'template-delete'|'export';
export type Field={key:string;label:string;type?:'number'|'textarea'|'select'|'email'|'password'|'datetime-local';max?:number;min?:number;required?:boolean;boolean?:boolean;options?:{value:string;label:string}[];help?:string};
export const tabs:{key:Scope;label:string;permission:string;path:string}[]=[
  {key:'audit',label:'审计日志',permission:'audit.read',path:'/audit'},
  {key:'flags',label:'功能开关',permission:'audit.read',path:'/system/flags'},
  {key:'settings',label:'站点配置',permission:'audit.read',path:'/system/settings'},
  {key:'notifications',label:'消息通知',permission:'cms.read',path:'/notifications/broadcasts'},
  {key:'organizations',label:'学校与机构',permission:'users.read',path:'/organizations'},
  {key:'consultations',label:'教育咨询',permission:'users.read',path:'/consultations'},
  {key:'exports',label:'数据导出',permission:'data.export',path:'/export-jobs'},
];
export function label(value:unknown){return ({global:'全部用户',members:'有效会员',tenants:'指定机构',environment:'指定环境',active:'有效',disabled:'已停用',pending:'待处理',new:'新咨询',contacted:'已联系',resolved:'已解决',closed:'已关闭',scheduled:'待定时发送',sent:'已写入站内通知',failed:'失败',canceled:'已取消',queued:'排队中',running:'生成中',succeeded:'已完成',inapp:'站内信',sms:'短信',email:'邮件',wechat:'微信模板消息',all:'全部有效用户',selected:'指定用户',native:'系统分享',link:'复制链接',weibo:'微博',alipay:'支付宝',users:'用户',orders:'订单',ledger:'积分流水',audits:'审计日志',works:'作品明细',feedback:'客服反馈'} as Record<string,string>)[String(value)]||String(value??'—');}
const values=(items:string[])=>items.map(value=>({value,label:label(value)}));
const yesNo=[{value:'true',label:'开启'},{value:'false',label:'关闭'}];
export const exportTables=['users','orders','ledger','audits','works','feedback'];
export const settingsFields:Field[]=[
  {key:'siteName',label:'站点名称',required:true,max:40},{key:'agreementVersion',label:'协议版本',required:true,max:20,help:'版本标识应与实际发布的协议正文对应。'},
  {key:'supportEmail',label:'客服邮箱',type:'email',max:254},{key:'supportPhone',label:'客服电话',max:30},{key:'icpNumber',label:'ICP 备案号',max:60},
  {key:'uploadMaxMb',label:'上传上限（MB）',type:'number',min:1,max:100},{key:'pointsValidityDays',label:'新积分有效期（天）',type:'number',min:0,max:3650,help:'0 表示不过期，影响新发放积分批次。'},
  {key:'allowRegistration',label:'开放注册',type:'select',boolean:true,options:yesNo},{key:'maintenanceMode',label:'维护模式',type:'select',boolean:true,options:yesNo},
  {key:'maintenanceNotice',label:'维护提示文案',type:'textarea',max:200},{key:'paymentNotice',label:'支付提示文案',type:'textarea',max:200},
  {key:'shareEnabled',label:'公开分享',type:'select',boolean:true,options:yesNo},{key:'shareMessageTemplate',label:'分享文案模板',type:'textarea',max:200,help:'支持 {{title}} 与 {{author}}。'},
];
export const flagFields:Field[]=[{key:'enabled',label:'启用开关',type:'select',boolean:true,options:yesNo},{key:'scope',label:'作用域',type:'select',options:values(['global','members','tenants','environment'])},{key:'rollout',label:'灰度比例（%）',type:'number',min:0,max:100,help:'0 表示暂不向任何目标开放；关闭开关保留此比例。'}];
export const organizationFields:Field[]=[{key:'name',label:'机构名称',required:true,max:80},{key:'code',label:'机构编码',required:true,max:20},{key:'contact',label:'联系人',max:30},{key:'phone',label:'联系电话',max:30},{key:'quotaPoints',label:'年度积分额度',type:'number',min:0,max:1000000000},{key:'storageQuotaMb',label:'存储额度（MB）',type:'number',min:1,max:1048576},{key:'status',label:'机构状态',type:'select',options:values(['active','disabled'])},{key:'adminUsername',label:'机构管理员账号',required:true,max:32},{key:'adminPassword',label:'初始密码',required:true,type:'password',min:8,max:128},{key:'confirmPassword',label:'确认初始密码',required:true,type:'password',min:8,max:128}];
export const broadcastFields:Field[]=[{key:'title',label:'通知标题',required:true,max:60},{key:'body',label:'通知正文',required:true,type:'textarea',max:500},{key:'link',label:'站内跳转路径',max:2048},{key:'audience',label:'发送对象',type:'select',options:[{value:'all',label:'全部有效用户'},{value:'active',label:'最近 30 天登录用户'},{value:'members',label:'有效会员'},{value:'selected',label:'指定用户'}]},{key:'scheduledAt',label:'定时发送（本地时间）',type:'datetime-local'}];
export const templateFields:Field[]=[{key:'name',label:'模板名称',required:true,max:40},{key:'title',label:'通知标题',required:true,max:60},{key:'body',label:'通知正文',required:true,type:'textarea',max:500},{key:'link',label:'站内跳转路径',max:2048}];
export function fieldBody(fields:Field[],form:Record<string,string>){const body:Data={};for(const field of fields){const value=String(form[field.key]??'').trim();if(field.required&&!value||field.type!=='number'&&field.max&&Array.from(value).length>field.max)throw new Error(`${field.label}为空或超长。`);if(field.type==='number'){const numeric=Number(value);if(!/^\d+$/.test(value)||!Number.isSafeInteger(numeric)||numeric<(field.min||0)||numeric>(field.max||1000000000))throw new Error(`${field.label}需要在允许范围内的整数。`);body[field.key]=numeric;}else if(field.boolean){if(value!=='true'&&value!=='false')throw new Error(`请选择${field.label}。`);body[field.key]=value==='true';}else if(field.type==='select'){if(!field.options?.some(option=>option.value===value))throw new Error(`请选择有效的${field.label}。`);body[field.key]=value;}else body[field.key]=field.type==='password'?form[field.key]:value;}return body;}
export function localPath(value:string){return !value||value.startsWith('/')&&!value.startsWith('//')&&!/[\\\s]/.test(value);}
