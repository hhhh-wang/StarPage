export type Tab='articles'|'activities'|'series'|'topics'|'tags'|'banners'|'notices'|'faqs'|'feedback';
export type Data=Record<string,any>;
export type Row={id:string;name:string;data:Data};
export type Field={key:string;label:string;max?:number;type?:'textarea'|'number'|'select'|'datetime-local';boolean?:boolean;required?:boolean;options?:{value:string;label:string}[]};
const bool=[{value:'true',label:'是'},{value:'false',label:'否'}];
const states=(values:string[])=>values.map(value=>({value,label:label(value)}));
export function label(value:unknown){return ({draft:'草稿',review:'待审核',scheduled:'定时发布',published:'已发布',archived:'已归档',rejected:'已驳回',pending:'待处理',processing:'处理中',resolved:'已解决',approved:'已通过',waitlisted:'候补',blog:'博客',changelog:'更新日志',tutorial:'教程'} as Record<string,string>)[String(value)]||String(value??'—');}
export const tabs:{key:Tab;label:string;path:string;read:string;write:string;create?:boolean;remove?:boolean}[]=[{key:'articles',label:'文章与更新',path:'/cms/articles',read:'cms.read',write:'cms.write',create:true},{key:'activities',label:'活动与赛事',path:'/activities',read:'cms.read',write:'cms.write',create:true},{key:'series',label:'系列',path:'/series',read:'works.read',write:'works.write'},{key:'topics',label:'专题',path:'/topics',read:'cms.read',write:'cms.write',create:true,remove:true},{key:'tags',label:'标签体系',path:'/tags',read:'cms.read',write:'cms.write',create:true,remove:true},{key:'banners',label:'Banner',path:'/banners',read:'cms.read',write:'cms.write',create:true},{key:'notices',label:'公告',path:'/notices',read:'cms.read',write:'cms.write',create:true},{key:'faqs',label:'FAQ',path:'/faqs',read:'cms.read',write:'cms.write',create:true},{key:'feedback',label:'用户反馈',path:'/feedback',read:'cms.read',write:'cms.write'}];
export const fields:Record<Tab,Field[]>={
articles:[{key:'title',label:'文章标题',required:true,max:120},{key:'type',label:'内容类型',type:'select',options:states(['blog','changelog','tutorial'])},{key:'slug',label:'短链接 Slug',max:120},{key:'summary',label:'文章摘要',type:'textarea',max:1000},{key:'coverUrl',label:'封面地址',max:2048},{key:'status',label:'发布状态',type:'select',options:states(['draft','review','published','scheduled','rejected'])},{key:'scheduledAt',label:'计划发布时间（本地）',type:'datetime-local'},{key:'seoKeywords',label:'SEO 关键词',max:300},{key:'tags',label:'标签，用逗号分隔（最多 12 个）',max:300}],
activities:[{key:'title',label:'活动标题',required:true,max:120},{key:'level',label:'活动级别',max:40},{key:'kind',label:'活动类型',max:40},{key:'summary',label:'活动摘要',type:'textarea',max:1000},{key:'content',label:'活动正文',type:'textarea',max:100000},{key:'coverUrl',label:'封面地址',max:2048},{key:'location',label:'活动地点',max:200},{key:'startAt',label:'开始时间（本地）',required:true,type:'datetime-local'},{key:'endAt',label:'结束时间（本地）',required:true,type:'datetime-local'},{key:'capacity',label:'活动名额（0 为不限）',type:'number'},{key:'status',label:'活动状态',type:'select',options:states(['draft','published','archived'])},{key:'featured',label:'推荐活动',type:'select',boolean:true,options:bool},{key:'allowSubmissions',label:'开放赛事投稿',type:'select',boolean:true,options:bool},{key:'judgingCriteria',label:'赛事评审规则',type:'textarea',max:1000}],
series:[{key:'title',label:'系列标题',required:true,max:40},{key:'description',label:'系列说明',type:'textarea',max:300},{key:'tags',label:'标签，用逗号分隔（最多 8 个）',max:300},{key:'status',label:'系列状态',type:'select',options:states(['draft','published','archived'])},{key:'featured',label:'推荐系列',type:'select',boolean:true,options:bool},{key:'sort',label:'排序',type:'number'}],
topics:[{key:'title',label:'专题标题',required:true,max:60},{key:'description',label:'专题说明',type:'textarea',max:300},{key:'coverUrl',label:'封面地址',max:2048},{key:'sort',label:'排序',type:'number'},{key:'enabled',label:'启用专题',type:'select',boolean:true,options:bool}],
tags:[{key:'name',label:'标签名称',required:true,max:20},{key:'category',label:'标签分类',max:20},{key:'color',label:'标签颜色（#RRGGBB）',required:true,max:7},{key:'sort',label:'排序',type:'number'},{key:'enabled',label:'启用标签',type:'select',boolean:true,options:bool}],
banners:[{key:'title',label:'运营位标题',required:true,max:60},{key:'subtitle',label:'副标题',max:120},{key:'imageUrl',label:'图片地址',max:2048},{key:'link',label:'站内跳转路径',max:2048},{key:'placement',label:'展示位置',type:'select',options:[{value:'home-hero',label:'首页主视觉'},{value:'home-secondary',label:'首页次级运营位'}]},{key:'sort',label:'排序',type:'number'},{key:'enabled',label:'启用运营位',type:'select',boolean:true,options:bool}],
notices:[{key:'title',label:'公告标题',required:true,max:60},{key:'body',label:'公告正文',required:true,type:'textarea',max:600},{key:'level',label:'公告级别',type:'select',options:[{value:'info',label:'信息'},{value:'warning',label:'提醒'},{value:'success',label:'成功'}]},{key:'link',label:'站内跳转路径',max:2048}],
faqs:[{key:'category',label:'FAQ 分类',required:true,max:20},{key:'question',label:'问题',required:true,max:120},{key:'answer',label:'答案',required:true,type:'textarea',max:1200},{key:'sort',label:'排序',type:'number'}],feedback:[]};
function normalizeArticle(item: Data): Data {
  const revision = Number.isSafeInteger(item.revision) && item.revision > 0 ? item.revision : 1;
  // 旧版已发布文章自身就是线上版本，其他状态的稿件短链接不能用作公开入口。
  const published = item.status === 'published';
  const liveRevision = Number.isSafeInteger(item.liveRevision) && item.liveRevision > 0
    ? item.liveRevision
    : published ? revision : undefined;
  return {
    ...item,
    status: item.status === 'pending' ? 'review' : item.status,
    revision,
    liveRevision,
    liveSlug: liveRevision ? item.liveSlug || (published ? item.slug : undefined) : undefined,
    liveTitle: liveRevision ? item.liveTitle || (published ? item.title : undefined) : undefined,
  };
}

export function normalize(tab: Tab, values: Data[]): Row[] {
  return values.map(item => {
    let data = item;
    if (tab === 'articles') data = normalizeArticle(item);
    if (tab === 'series') data = { ...item.series, published: item.published, drafts: item.drafts };
    return { id: String(data.id), name: String(data.title || data.name || data.question || data.userName || data.id), data };
  });
}
