export const maxValue = 1_000_000_000;
export function money(value: unknown) { const amount=Number(value); return Number.isFinite(amount)?`¥${(amount/100).toLocaleString('zh-CN',{minimumFractionDigits:2,maximumFractionDigits:2})}`:'—'; }
export function yuan(value: unknown) { return (Number(value||0)/100).toFixed(2); }
export function cents(value: string) {
  if(!/^\d+(\.\d{1,2})?$/.test(value.trim()))throw new Error('金额需为非负数字，最多保留两位小数。');
  const [whole,fraction='']=value.trim().split('.');const amount=BigInt(whole)*100n+BigInt(fraction.padEnd(2,'0'));
  if(amount>BigInt(maxValue))throw new Error('金额不能超过 10000000 元。');return Number(amount);
}
export function integer(value:string,min=0,max=maxValue) { const number=Number(value);if(!/^\d+$/.test(value.trim())||!Number.isSafeInteger(number)||number<min||number>max)throw new Error(`数值需为 ${min}–${max} 的整数。`);return number; }
export function date(value:unknown) { return typeof value==='string'&&Number.isFinite(Date.parse(value))?new Date(value).toLocaleString('zh-CN'):'—'; }
export function localDate(value:unknown) { if(typeof value!=='string'||!Number.isFinite(Date.parse(value)))return '';const d=new Date(value),pad=(n:number)=>String(n).padStart(2,'0');return `${d.getFullYear()}-${pad(d.getMonth()+1)}-${pad(d.getDate())}T${pad(d.getHours())}:${pad(d.getMinutes())}`; }
export function isoDate(value:string) { if(!value)return null;const d=new Date(value);if(!Number.isFinite(d.getTime()))throw new Error('日期格式无效。');return d.toISOString(); }
export function variantLines(value:unknown) { return Object.entries((value||{}) as Record<string,{points:number;memberPoints:number}>).map(([key,v])=>`${key}=${v.points}/${v.memberPoints}`).join('\n'); }
export function parseVariants(value:string) { const result:Record<string,{points:number;memberPoints:number}>={};for(const line of value.split(/\r?\n/).map(v=>v.trim()).filter(Boolean)){const match=/^([^=]+)=(\d+)\/(\d+)$/.exec(line);if(!match)throw new Error('维度价格格式为 key=标准积分/会员积分，每行一条。');const key=match[1].trim().toLowerCase();if(!key||Object.hasOwn(result,key))throw new Error('价格维度键为空或重复。');result[key]={points:integer(match[2]),memberPoints:integer(match[3])};}return result; }
export const labels:Record<string,string>={pending:'待支付',paid:'已支付',closed:'已关闭',refunded:'已登记退款',refund_requested:'退款待初审',refund_finance_approved:'退款待复核',processing:'待开具',issued:'已登记开具',void:'已作废',pending_payment:'待支付',production:'生产中',shipped:'已发货',completed:'已完成',canceled:'已取消',accepted:'奖励已发放',frozen:'已冻结',blocked:'待核验',suspected:'待核验',low:'低风险',medium:'中风险',high:'高风险',grant:'发放',reserve:'预扣',settle:'结算',release:'释放',expire:'过期',adjust:'调整',refund:'退款回收',points:'积分包',plan:'会员套餐',physical_book:'实体书',wechat:'微信',alipay:'支付宝',email:'邮件',express:'快递'};
export function label(value:unknown){return labels[String(value)]||String(value??'—');}
const noticeLabels: Record<string, string> = {
  pending: '通知排队中',
  sent: '渠道已接收',
  failed: '通知失败，请核对渠道记录',
  skipped: '仅登记',
};

export function invoiceNotice(value: unknown) {
  return noticeLabels[String(value)] || '暂无通知记录';
}
