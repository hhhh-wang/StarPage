import { money, label, date, invoiceNotice, maxValue } from './values';
export type Tab='orders'|'print'|'invoices'|'plans'|'pricing'|'coupons'|'channels'|'reconciliation'|'invites';
export type Data=Record<string,unknown>;
export type Row={id:string;name:string;data:Data};
export type Field={key:string;label:string;type?:'text'|'textarea'|'money'|'integer'|'datetime-local'|'select';required?:boolean;max?:number;min?:number;options?:{value:string;label:string}[]};
const enabled=[{value:'true',label:'启用'},{value:'false',label:'停用'}];
export const tabs:{key:Tab;label:string;path:string;permission?:string}[]=[{key:'orders',label:'订单',path:'/orders'},{key:'print',label:'实体书',path:'/print/orders'},{key:'invoices',label:'发票',path:'/invoices'},{key:'plans',label:'套餐与权益',path:'/plans'},{key:'pricing',label:'能力价格',path:'/pricing'},{key:'coupons',label:'优惠券',path:'/coupons'},{key:'channels',label:'渠道分销',path:'/channels'},{key:'reconciliation',label:'积分对账',path:'/points/reconciliation'},{key:'invites',label:'邀请审核',path:'/invites',permission:'audit.read'}];
export const editFields:Partial<Record<Tab,Field[]>>={
  plans: [
    { key: 'name', label: '套餐名称', required: true, max: 40 },
    { key: 'tagline', label: '一句话描述', max: 200 },
    { key: 'price', label: '售价（元）', type: 'money' },
    { key: 'originalPrice', label: '划线价（元）', type: 'money' },
    { key: 'period', label: '周期说明', required: true, max: 20 },
    { key: 'level', label: '套餐等级', type: 'integer', min: 0, max: 100 },
    { key: 'monthlyPoints', label: '每月积分', type: 'integer', min: 0, max: maxValue, required: true },
    { key: 'badge', label: '标签文案', max: 30 },
    { key: 'benefits', label: '权益说明，每行一条', type: 'textarea' },
    { key: 'highlight', label: '突出展示', type: 'select', options: enabled },
    { key: 'enabled', label: '套餐状态', type: 'select', options: enabled },
  ],
 pricing:[{key:'points',label:'标准积分',type:'integer'},{key:'memberPoints',label:'会员积分',type:'integer'},{key:'modelPrices',label:'模型价格：模型 ID=标准/会员',type:'textarea'},{key:'resolutionPrices',label:'分辨率价格：720p/1080p/2k/4k=标准/会员',type:'textarea'},{key:'note',label:'价格调整原因',required:true,max:200,type:'textarea'}],
 coupons:[{key:'code',label:'兑换码',required:true,max:24},{key:'name',label:'优惠名称',required:true,max:40},{key:'kind',label:'优惠类型',type:'select',options:[{value:'percent',label:'按比例减免'},{value:'fixed',label:'固定金额减免'}]},{key:'value',label:'优惠值：百分比或元',required:true},{key:'minAmount',label:'最低订单金额（元）',type:'money'},{key:'maxDiscount',label:'最高减免金额（元，0 为不限）',type:'money'},{key:'totalQuota',label:'总数量（0 为不限）',type:'integer'},{key:'perUserLimit',label:'每用户次数',type:'integer',min:1,max:20},{key:'startsAt',label:'开始时间（本地）',type:'datetime-local'},{key:'endsAt',label:'结束时间（本地）',type:'datetime-local'},{key:'enabled',label:'优惠状态',type:'select',options:enabled}],
 channels:[{key:'code',label:'渠道码',required:true,max:24},{key:'name',label:'渠道名称',required:true,max:40},{key:'contact',label:'联系人备注',max:80},{key:'commissionPercent',label:'佣金比例（%）',type:'integer',min:0,max:50},{key:'enabled',label:'渠道状态',type:'select',options:enabled}]
};
export const notes:Record<Tab,string>={orders:'订单金额来自当前筛选结果。补单需先核对真实渠道交易；退款登记和内部积分回收不代表支付渠道资金已到账。',print:'开始生产前核对支付与收货信息；发货需填写物流公司和运单号。',invoices:'此处管理开具与交付记录。税务开票及真实文件存储尚未接通，开具登记不等同于取得税务发票。',plans:'价格和每月积分仅影响新订单。系统会按每月积分设置自动生成首条权益说明。',pricing:'修改和历史恢复会追加新版本；恢复包含基础、模型及分辨率价格，空维度表示清除覆盖。',coupons:'百分比值表示减免比例，例如 20 为减免 20%。日期按当前浏览器时区显示和提交。',channels:'佣金按已记录订单结算；编辑渠道配置不会追溯改变历史订单。',reconciliation:'对比账户当前余额与最后一条账本余额；结算消耗同时支持旧负金额及预扣后释放冻结的记录。',invites:'风险标记供人工核验。通过会向双方补发奖励，冻结仅改变邀请记录状态，不回收已发放积分。'};
export function normalize(tab:Tab,data:Data[]):Row[]{return data.map(v=>({id:String(v.id||v.capability||v.userId),name:String(v.productName||v.title||v.name||v.nickname||v.code||v.id||v.capability||v.userId),data:v}));}
export const columns:Record<Tab,{label:string;value:(row:Data)=>string}[]>={
 orders:[{label:'用户 / 商品',value:r=>`${r.userName||r.userId} · ${label(r.kind)}`},{label:'实付金额',value:r=>money(r.amountCents)},{label:'状态',value:r=>label(r.status)},{label:'创建时间',value:r=>date(r.createdAt)}],
 print:[{label:'用户 / 份数',value:r=>`${r.userId} · ${r.copies} 本`},{label:'金额',value:r=>money(r.amountCents)},{label:'状态',value:r=>label(r.status)},{label:'物流',value:r=>[r.trackingCompany,r.trackingNo].filter(Boolean).join(' ')||'未发货'}],
 invoices: [
   { label: '用户 / 订单', value: row => `${row.userId} · ${row.orderId}` },
   { label: '金额', value: row => money(row.amountCents) },
   { label: '开具状态', value: row => label(row.status) },
   { label: '交付记录', value: row => row.deliveredAt
     ? `${label(row.deliveryType)} · ${date(row.deliveredAt)} · ${invoiceNotice(row.deliveryNotice)}`
     : '未登记交付' },
 ],
 plans:[{label:'售价',value:r=>money(r.priceCents)},{label:'周期 / 等级',value:r=>`${r.period} · ${r.level}`},{label:'状态',value:r=>r.enabled?'启用':'停用'},{label:'权益条数',value:r=>String((r.benefits as unknown[]||[]).length)}],
 pricing:[{label:'标准 / 会员',value:r=>`${r.points} / ${r.memberPoints} 积分`},{label:'版本',value:r=>String(r.version)},{label:'更新时间',value:r=>date(r.updatedAt)},{label:'更新人',value:r=>String(r.updatedBy||'—')}],
 coupons:[{label:'减免',value:r=>r.kind==='fixed'?money(r.value):`${r.value}%`},{label:'使用 / 总量',value:r=>`${r.usedCount} / ${Number(r.totalQuota)||'不限'}`},{label:'有效期',value:r=>`${r.startsAt?date(r.startsAt):'立即'} 至 ${r.endsAt?date(r.endsAt):'长期'}`},{label:'状态',value:r=>r.enabled?'启用':'停用'}],
 channels:[{label:'佣金比例',value:r=>`${r.commissionPercent}%`},{label:'销售额 / 佣金',value:r=>`${money(r.salesCents)} / ${money(r.commissionCents)}`},{label:'用户 / 支付单',value:r=>`${r.users} / ${r.paidOrders}`},{label:'状态',value:r=>r.enabled?'启用':'停用'}],
 reconciliation:[{label:'余额 / 冻结',value:r=>`${r.balance} / ${r.held}`},{label:'账本余额 / 冻结',value:r=>`${r.ledgerBalance} / ${r.ledgerHeld}`},{label:'已结算消耗',value:r=>String(r.settled)},{label:'结果',value:r=>r.balanceMatches&&r.heldMatches?'一致':String(r.discrepancyNote||'有差异')}],
 invites:[{label:'邀请人 / 受邀人',value:r=>`${r.inviterId} / ${r.inviteeId||'—'}`},{label:'双方奖励',value:r=>`${r.reward} 积分/人`},{label:'状态 / 风险',value:r=>`${label(r.status)} · ${label(r.risk)}`},{label:'审核时间',value:r=>date(r.reviewedAt)}]
};
