<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, reactive, ref, watch } from 'vue';
import { onBeforeRouteLeave } from 'vue-router';
import { ApiError, formatApiError } from '@starpage/api-client';
import AdminIcon from '../components/AdminIcon.vue';
import AdminModal from '../components/AdminModal.vue';
import { api } from '../lib/api';
import { useAdminSession } from '../stores/session';
import { tabs, columns, editFields, notes, normalize, type Tab, type Data, type Row, type Field } from './billing/schema';
import { money, yuan, cents, integer, date, localDate, isoDate, variantLines, parseVariants, label, invoiceNotice } from './billing/values';
import './billing/console.css';

const session = useAdminSession();
const active = ref<Tab>('orders');
const query = ref('');
const status = ref('all');
const noticeFilter = ref('all');
const page = ref(1);
const pageSize = 20;
const message = ref('');
const lists = reactive<Record<Tab, Row[]>>({
  orders: [], print: [], invoices: [], plans: [], pricing: [], coupons: [], channels: [], reconciliation: [], invites: [],
});
const loading = reactive<Record<string, boolean>>({});
const loaded = reactive<Record<string, boolean>>({});
const errors = reactive<Record<string, string>>({});
const versions: Record<string, number> = {};
const reconciliation = ref<Data>({});

const modalOpen = ref(false);
const mode = ref('detail');
const source = ref<Tab>('orders');
const target = ref<Row | null>(null);
const form = reactive<Record<string, string>>({});
const original = ref('');
const confirmed = ref(false);
const discardOpen = ref(false);
const saving = ref(false);
const checking = ref(false);
const needsCheck = ref(false);
const checked = ref(false);
const actionError = ref('');
const inspected = ref<Row[]>([]);
const historyOpen = ref(false);
const historyTarget = ref<Row | null>(null);
const history = ref<Data[]>([]);
const historyLoading = ref(false);
const historyError = ref('');
const ledgerOpen = ref(false);
const ledgerUser = ref('');
const ledger = ref<{ account: Data; items: Data[]; total: number; page: number; pageSize: number } | null>(null);
const ledgerLoading = ref(false);
const ledgerError = ref('');
const ledgerPage = ref(1);
let disposed = false, historyVersion = 0, ledgerVersion = 0;

const availableTabs = computed(() => tabs.filter(tab => !tab.permission || session.can(tab.permission)));
const statuses: Record<Tab, string[]> = {
  orders: ['pending', 'paid', 'refund_requested', 'refund_finance_approved', 'refunded', 'closed'],
  print: ['pending_payment', 'paid', 'production', 'shipped', 'completed', 'refunded', 'canceled'],
  invoices: ['processing', 'issued', 'void'],
  plans: ['enabled', 'disabled'],
  pricing: [],
  coupons: ['enabled', 'disabled'],
  channels: ['enabled', 'disabled'],
  reconciliation: ['mismatch'],
  invites: ['accepted', 'blocked', 'frozen'],
};
const statusOptions = computed(() => statuses[active.value]);
const searchHints: Partial<Record<Tab, string>> = {
  orders: '商品、订单 ID、用户或渠道交易号',
  print: '商品、用户、订单 ID 或运单号',
  invoices: '抬头、发票 ID、用户或订单 ID',
  coupons: '优惠名称、兑换码或记录 ID',
  channels: '渠道名称、渠道码或记录 ID',
  invites: '邀请码、邀请人或受邀人 ID',
};
const hasFilters = computed(() => Boolean(query.value) || status.value !== 'all' || noticeFilter.value !== 'all');

function resetFilters() {
  query.value = '';
  status.value = 'all';
  noticeFilter.value = 'all';
  page.value = 1;
}

function matchesStatus(data: Data) {
  switch (status.value) {
    case 'all': return true;
    case 'enabled': return data.enabled === true;
    case 'disabled': return data.enabled === false;
    case 'mismatch': return !data.balanceMatches || !data.heldMatches;
    default: return data.status === status.value;
  }
}

const filtered = computed(() => {
  const keyword = query.value.trim().toLowerCase();
  return lists[active.value].filter(({ name, id, data }) => {
    if (!matchesStatus(data)) return false;
    if (active.value === 'invoices' && noticeFilter.value !== 'all' && data.deliveryNotice !== noticeFilter.value) return false;
    if (!keyword) return true;
    return [
      name, id, data.userId, data.userName, data.inviterId, data.inviteeId, data.code,
      data.orderId, data.billingOrderId, data.channelTradeNo, data.trackingNo,
    ].filter(Boolean).join(' ').toLowerCase().includes(keyword);
  });
});
const pages = computed(() => Math.max(1, Math.ceil(filtered.value.length / pageSize)));
const visible = computed(() => filtered.value.slice((page.value - 1) * pageSize, page.value * pageSize));

const metrics = computed(() => {
  if (active.value === 'orders') {
    let paid = 0, refunded = 0, pendingReviews = 0;
    for (const { data } of filtered.value) {
      if (data.status === 'paid') paid += Number(data.amountCents);
      if (data.status === 'refunded') refunded += Number(data.amountCents);
      if (data.status === 'refund_requested' || data.status === 'refund_finance_approved') pendingReviews++;
    }
    return [
      { label: '当前筛选', value: filtered.value.length + ' 笔' },
      { label: '已支付', value: money(paid), tone: 'paid' },
      { label: '已登记退款', value: money(refunded) },
      { label: '退款待审批', value: pendingReviews + ' 笔', tone: pendingReviews ? 'attention' : '' },
    ];
  }
  if (active.value === 'reconciliation') {
    const totals = reconciliation.value;
    return [
      { label: '当前筛选', value: filtered.value.length + ' 个' },
      { label: '全部账户', value: totals.accounts ?? '—' },
      { label: '全部差异账户', value: totals.discrepancies ?? '—', tone: totals.discrepancies ? 'attention' : '' },
      { label: '累计结算消耗（积分）', value: totals.totalSettled ?? '—' },
    ];
  }
  return [];
});
const summary = computed(() => metrics.value.length
  ? metrics.value.map(item => item.label + ' ' + item.value).join('，')
  : `${filtered.value.length} 个匹配结果，每页 ${pageSize} 条。`);

const columnKinds: Record<Tab, string[]> = {
  orders: ['customer', 'amount', 'state', 'time'],
  print: ['customer', 'amount', 'state', 'text'],
  invoices: ['customer', 'amount', 'state', 'delivery'],
  plans: ['amount', 'text', 'state', 'number'],
  pricing: ['number', 'number', 'time', 'text'],
  coupons: ['amount', 'number', 'period', 'state'],
  channels: ['number', 'amount', 'number', 'state'],
  reconciliation: ['number', 'number', 'number', 'state'],
  invites: ['text', 'number', 'state', 'time'],
};
const tableColumns = computed(() => columns[active.value].map((column, index) => ({
  ...column, kind: columnKinds[active.value][index],
})));

function stateTone(data: Data) {
  if ('balanceMatches' in data) return data.balanceMatches && data.heldMatches ? 'active' : 'failed';
  if (typeof data.enabled === 'boolean') return data.enabled ? 'active' : '';
  const state = String(data.status);
  if (['paid', 'issued', 'completed', 'accepted'].includes(state)) return 'active';
  if (['refund_requested', 'refund_finance_approved', 'pending', 'pending_payment', 'processing', 'blocked'].includes(state)) return 'pending';
  if (['production', 'shipped'].includes(state)) return 'in-progress';
  if (['void', 'refunded', 'frozen'].includes(state)) return 'failed';
  return '';
}

const dirty = computed(() => !['detail', 'history'].includes(mode.value) && JSON.stringify(form) !== original.value);
const titles: Record<string, string> = {
  detail: '记录详情', edit: '编辑配置', create: '新增配置', refund: '登记直接退款', 'refund-review': '退款审批',
  close: '关闭订单', reconcile: '补单结算', issue: '登记开具', void: '作废发票登记', deliver: '登记发票交付',
  production: '开始生产', ship: '发货登记', complete: '确认订单完成', approve: '补发邀请奖励',
  freeze: '冻结邀请记录', restore: '恢复价格版本',
};
const modalTitle = computed(() => titles[mode.value] || '计费操作');
const storageKey = computed(() => `starpage.admin.pendingBilling.${session.admin?.id || 'unknown'}`);
const timezone = Intl.DateTimeFormat().resolvedOptions().timeZone;
const details: Record<string, string> = {
  id: '标识', userId: '用户 ID', userName: '用户', orderId: '订单 ID', billingOrderId: '支付订单',
  productName: '商品', productId: '商品 ID', kind: '类型', amountCents: '实付金额', originalAmountCents: '原始金额',
  discountCents: '优惠金额', couponCode: '兑换码', paymentMethod: '付款方式', channelTradeNo: '渠道交易号',
  status: '状态', points: '积分', createdAt: '创建时间', paidAt: '付款时间', refundedAt: '退款登记时间',
  refundReason: '退款原因', refundRequestReason: '退款申请原因', refundRequestedAt: '退款申请时间',
  refundFirstApprovedBy: '退款初审人', refundFirstApprovedById: '初审人 ID', refundFirstApprovedAt: '初审时间',
  refundFirstApprovalNote: '初审说明', refundReviewedBy: '复核人', refundReviewedAt: '复核时间', refundReviewNote: '复核说明',
  title: '标题 / 抬头', email: '收件邮箱', taxNumber: '税号', deliveryType: '交付方式', deliveryNotice: '交付通知',
  trackingNo: '运单号', trackingCompany: '物流公司', deliveredAt: '交付登记时间', issuedAt: '开具登记时间',
  voidReason: '作废原因', voidedAt: '作废时间', recipient: '收件人', phone: '联系电话', addressText: '收件地址',
  copies: '份数', pageCount: '页数', productionAt: '生产时间', shippedAt: '发货时间', completedAt: '完成时间',
  priceCents: '售价', originalPriceCents: '划线价', name: '名称', tagline: '说明', period: '周期说明', level: '等级',
  monthlyPoints: '每月积分', benefits: '权益说明', badge: '标签', highlight: '突出展示', enabled: '启用状态', code: '兑换码 / 渠道码',
  value: '优惠值', minAmountCents: '最低金额', maxDiscountCents: '最高减免', startsAt: '开始时间', endsAt: '结束时间',
  usedCount: '使用及预留', totalQuota: '总额度', perUserLimit: '每用户次数', commissionPercent: '佣金比例（%）',
  salesCents: '销售额', commissionCents: '佣金', contact: '联系人', capability: '能力', version: '版本',
  memberPoints: '会员积分', unit: '单位', modelPrices: '模型价格', resolutionPrices: '分辨率价格',
  updatedBy: '更新人', updatedAt: '更新时间', inviterId: '邀请人', inviteeId: '受邀人', reward: '每人奖励',
  device: '设备', ip: 'IP', risk: '风险', reason: '原因', reviewedBy: '审核人', reviewedAt: '审核时间',
  balance: '可用积分', held: '冻结积分', granted: '累计发放', settled: '累计结算', released: '累计释放',
  refunded: '退款回收', adjusted: '手动调整', expired: '过期积分', reserved: '累计预扣', entryCount: '账本条数',
  ledgerBalance: '账本余额', ledgerHeld: '账本冻结', discrepancyNote: '差异说明',
};

function detailValue(key: string, value: unknown, data: Data) {
  if (key === 'deliveryNotice') return invoiceNotice(value);
  if (key === 'value' && source.value === 'coupons') return data.kind === 'fixed' ? money(value) : String(value) + '%';
  if (key.endsWith('Cents')) return money(value);
  if (key.endsWith('At')) return date(value);
  if (typeof value === 'boolean') return value ? '是' : '否';
  if (Array.isArray(value)) return value.join('\n');
  if (value && typeof value === 'object') return variantLines(value);
  if (['status', 'kind', 'risk', 'paymentMethod', 'deliveryType'].includes(key)) return label(value);
  return String(value ?? '—');
}

const contextFields: Partial<Record<Tab, string[]>> = {
  orders: [
    'paymentMethod', 'channelTradeNo', 'paidAt', 'points', 'refundRequestedAt', 'refundRequestReason',
    'refundFirstApprovedBy', 'refundFirstApprovedAt', 'refundFirstApprovalNote',
  ],
  print: ['billingOrderId', 'copies', 'recipient', 'phone', 'addressText', 'trackingCompany', 'trackingNo'],
  invoices: ['orderId', 'taxNumber', 'email', 'deliveryType', 'deliveryNotice'],
  invites: ['inviterId', 'inviteeId', 'reward', 'risk'],
};
const operationFields = computed(() => {
  const data = target.value?.data;
  if (!data) return [];
  return (contextFields[source.value] || []).filter(key => data[key] != null && data[key] !== '');
});
const detailRows = computed(() => {
  if (needsCheck.value) return inspected.value;
  return mode.value === 'detail' && target.value ? [target.value] : [];
});

function stateLabel(value: string) {
  const extra: Record<string, string> = { enabled: '启用', disabled: '停用', mismatch: '仅差异', blocked: '待核验' };
  return extra[value] || label(value);
}

function operationPermission() {
  return source.value === 'invites' ? 'users.write' : 'billing.write';
}

function isDestructive(action: string) {
  return ['refund', 'close', 'void', 'freeze'].includes(action);
}

function actions(row: Row): { mode: string; label: string }[] {
  const state = row.data.status;
  if (active.value === 'reconciliation') return [{ mode: 'ledger', label: '查看账本' }];
  if (!session.can(active.value === 'invites' ? 'users.write' : 'billing.write')) return [];
  if (editFields[active.value]) return [{ mode: 'edit', label: '编辑配置' }];

  if (active.value === 'orders') {
    const reconcile = { mode: 'reconcile', label: '补单' };
    if (state === 'paid') return [{ mode: 'refund', label: '直接退款' }];
    if (state === 'pending') return [{ mode: 'close', label: '关闭订单' }, reconcile];
    if (state === 'closed') return [reconcile];
    if (state === 'refund_requested') return [{ mode: 'refund-review', label: '财务初审' }];
    if (state === 'refund_finance_approved') return [{ mode: 'refund-review', label: '独立复核' }];
  }
  if (active.value === 'print') {
    if (state === 'paid') return [{ mode: 'production', label: '开始生产' }];
    if (state === 'production') return [{ mode: 'ship', label: '发货' }];
    if (state === 'shipped') return [{ mode: 'complete', label: '确认完成' }];
  }
  if (active.value === 'invoices') {
    const voidAction = { mode: 'void', label: '作废' };
    if (row.data.deliveryNotice === 'pending') return [];
    if (state === 'processing') return [{ mode: 'issue', label: '登记开具' }, voidAction];
    if (state !== 'issued') return [];
    return row.data.deliveredAt ? [voidAction] : [{ mode: 'deliver', label: '交付登记' }, voidAction];
  }
  if (active.value === 'invites' && state !== 'frozen') {
    const freeze = { mode: 'freeze', label: '冻结' };
    return state === 'accepted' ? [freeze] : [{ mode: 'approve', label: '核验补发' }, freeze];
  }
  return [];
}

async function fetchRows(tab: Tab) {
  const path = tabs.find(item => item.key === tab)!.path;
  const response = await api.get<Data[] | Data>('/api/admin/v1' + path, { status: 'all' });
  if (tab === 'reconciliation') {
    const meta = response as Data;
    return { rows: normalize(tab, meta.items as Data[]), meta };
  }
  return { rows: normalize(tab, response as Data[]) };
}

async function load(tab = active.value) {
  if (saving.value) return;
  const version = versions[tab] = (versions[tab] || 0) + 1;
  loading[tab] = true;
  errors[tab] = '';
  try {
    const result = await fetchRows(tab);
    if (disposed || versions[tab] !== version) return;
    lists[tab] = result.rows;
    loaded[tab] = true;
    if (result.meta) reconciliation.value = result.meta;
    if (tab === active.value) page.value = Math.min(page.value, pages.value);
  } catch (failure) {
    if (!disposed && versions[tab] === version) errors[tab] = formatApiError(failure);
  } finally {
    if (versions[tab] === version) loading[tab] = false;
  }
}

function refresh() {
  message.value = '';
  void load();
}

const editableMonthlyPoints = computed(() => {
  const id = target.value?.id;
  return source.value === 'plans' && !!id && id !== 'free' && id !== 'education';
});
const benefitLimit = computed(() => editableMonthlyPoints.value && Number(form.monthlyPoints) > 0 ? 29 : 30);
const monthlyBenefit = /^每月\s*[0-9]+\s*积分$/;

const fields = computed<Field[]>(() => {
  if (['edit', 'create', 'restore'].includes(mode.value)) {
    const config = editFields[source.value] || [];
    return config.filter(field => field.key !== 'monthlyPoints' || editableMonthlyPoints.value);
  }
  if (mode.value === 'refund-review') {
    return [
      {
        key: 'action', label: '审批决定', type: 'select', options: [
          { value: '', label: '请选择' },
          { value: 'approve', label: target.value?.data.status === 'refund_requested' ? '通过初审' : '通过独立复核' },
          { value: 'reject', label: '驳回申请' },
        ],
      },
      { key: 'note', label: '审批说明', required: true, type: 'textarea', max: 200 },
    ];
  }
  if (['refund', 'close', 'reconcile', 'void', 'approve', 'freeze'].includes(mode.value)) {
    const reason: Field = { key: 'reason', label: '操作原因', required: true, type: 'textarea', max: 200 };
    return mode.value === 'reconcile'
      ? [reason, { key: 'channelTradeNo', label: '已核实的渠道交易号', required: true, max: 120 }]
      : [reason];
  }
  if (mode.value === 'ship') {
    return [
      { key: 'trackingCompany', label: '物流公司', required: true, max: 40 },
      { key: 'trackingNo', label: '运单号', required: true, max: 60 },
    ];
  }
  if (mode.value === 'deliver') {
    return [
      { key: 'deliveryType', label: '交付方式', type: 'select', options: [{ value: 'email', label: '邮件' }, { value: 'express', label: '快递' }] },
      { key: 'trackingNo', label: '运单号（快递必填）', max: 120 },
    ];
  }
  return [];
});

function fillForm(row?: Row) {
  for (const key of Object.keys(form)) delete form[key];
  const data = row?.data || {};
  for (const field of fields.value) form[field.key] = String(data[field.key] ?? '');
  if (source.value === 'plans' && mode.value === 'edit') {
    const benefits = (data.benefits as string[] | null) || [];
    if (editableMonthlyPoints.value) {
      const fallback = row?.id === 'enjoy' ? 1200 : row?.id === 'omni' ? 3600 : 0;
      form.monthlyPoints = String(data.monthlyPoints ?? fallback);
    }
    // 服务端把每月积分放在首行，旧响应的文案也只用于展示。
    const descriptions = editableMonthlyPoints.value
      ? benefits.filter(line => !monthlyBenefit.test(line.trim()))
      : benefits;
    Object.assign(form, {
      price: yuan(data.priceCents),
      originalPrice: yuan(data.originalPriceCents),
      benefits: descriptions.join('\n'),
      enabled: String(data.enabled),
      highlight: String(!!data.highlight),
    });
  }
  if(source.value==='pricing'){Object.assign(form,{points:String(data.points||0),memberPoints:String(data.memberPoints||0),modelPrices:variantLines(data.modelPrices),resolutionPrices:variantLines(data.resolutionPrices),note:''});}if(source.value==='coupons'){Object.assign(form,{kind:String(data.kind||'percent'),value:data.kind==='fixed'?yuan(data.value):String(data.value||20),minAmount:yuan(data.minAmountCents),maxDiscount:yuan(data.maxDiscountCents),startsAt:localDate(data.startsAt),endsAt:localDate(data.endsAt),totalQuota:String(data.totalQuota||0),perUserLimit:String(data.perUserLimit||1),enabled:String(data.enabled??true)});}if(source.value==='channels'){Object.assign(form,{commissionPercent:String(data.commissionPercent??10),enabled:String(data.enabled??true)});}if(!['edit','create','restore','detail'].includes(mode.value)){for(const key of ['reason','note','trackingCompany','trackingNo','channelTradeNo'])form[key]='';form.action='';form.deliveryType='email';}
  original.value = JSON.stringify(form);
}
function open(nextMode:string,row?:Row){if(saving.value||checking.value)return;if(nextMode==='ledger'&&row){void openLedger(row.id);return;}if(needsCheck.value){modalOpen.value=true;return;}source.value=active.value;mode.value=nextMode;target.value=row?{...row,data:{...row.data}}:null;if(nextMode!=='detail'&&!session.can(operationPermission()))return;fillForm(row);confirmed.value=false;actionError.value='';checked.value=false;inspected.value=[];modalOpen.value=true;}
function close(){if(saving.value||checking.value)return;if(dirty.value&&!needsCheck.value){discardOpen.value=true;return;}modalOpen.value=false;}
function discard(){discardOpen.value=false;modalOpen.value=false;original.value=JSON.stringify(form);}
function prepareBody(): Data {
  for (const field of fields.value) {
    const value = (form[field.key] || '').trim();
    if ((field.required && !value) || (field.max && field.type !== 'integer' && [...value].length > field.max)) {
      throw new Error(`${field.label}为空或超过允许长度。`);
    }
    if (field.type === 'integer') integer(value, field.min ?? 0, field.max);
    if (field.type === 'money') cents(value);
  }
  const body: Data = {};
  for (const [key, value] of Object.entries(form)) body[key] = value.trim();
  const tab = source.value;
  if (['edit', 'create', 'restore'].includes(mode.value)) {
    if (tab === 'plans') {
      const benefits = form.benefits.split('\n').map(line => line.trim()).filter(Boolean);
      if (editableMonthlyPoints.value && benefits.some(line => monthlyBenefit.test(line))) {
        throw new Error('请在每月积分栏设置额度，权益说明会自动添加这一行。');
      }
      if (benefits.length > benefitLimit.value || benefits.some(line => [...line].length > 200)) {
        throw new Error(`最多填写 ${benefitLimit.value} 条权益，每条不超过 200 字。`);
      }
      body.id = target.value!.id;
      body.priceCents = cents(form.price);
      body.originalPriceCents = cents(form.originalPrice);
      body.level = integer(form.level, 0, 100);
      if (editableMonthlyPoints.value) body.monthlyPoints = integer(form.monthlyPoints);
      body.benefits = benefits;
      body.highlight = form.highlight === 'true';
      body.enabled = form.enabled === 'true';
      delete body.price;
      delete body.originalPrice;
    }
 if(tab==='pricing'){Object.assign(body,{points:integer(form.points),memberPoints:integer(form.memberPoints),modelPrices:parseVariants(form.modelPrices),resolutionPrices:parseVariants(form.resolutionPrices),expectedVersion:Number(target.value?.data.version)});}
 if(tab==='coupons'){if(!/^[A-Za-z0-9-]{3,24}$/.test(form.code.trim()))throw new Error('兑换码需为 3–24 位字母、数字或连字符。');Object.assign(body,{code:form.code.trim().toUpperCase(),value:form.kind==='fixed'?cents(form.value):integer(form.value,1,100),minAmountCents:cents(form.minAmount),maxDiscountCents:cents(form.maxDiscount),totalQuota:integer(form.totalQuota),perUserLimit:integer(form.perUserLimit,1,20),startsAt:isoDate(form.startsAt),endsAt:isoDate(form.endsAt),enabled:form.enabled==='true'});if(!Number(body.value))throw new Error('优惠值必须大于零。');if(body.startsAt&&body.endsAt&&String(body.endsAt)<=String(body.startsAt))throw new Error('结束时间必须晚于开始时间。');delete body.minAmount;delete body.maxDiscount;}
 if(tab==='channels'){if(!/^[A-Za-z0-9-]{2,24}$/.test(form.code.trim()))throw new Error('渠道码需为 2–24 位字母、数字或连字符。');body.code=form.code.trim().toUpperCase();body.commissionPercent=integer(form.commissionPercent,0,50);body.enabled=form.enabled==='true';}
 }else if(mode.value==='refund-review'){if(!['approve','reject'].includes(form.action))throw new Error('请选择审批决定。');if(form.action==='approve'&&target.value?.data.status==='refund_finance_approved'&&target.value.data.refundFirstApprovedById===session.admin?.id)throw new Error('复核必须由另一位管理员完成。');return {action:form.action,note:form.note.trim(),expectedStatus:target.value?.data.status};}else if(mode.value==='deliver'&&form.deliveryType==='express'&&!form.trackingNo.trim())throw new Error('快递交付需填写运单号。');return body;}
function remember(){try{window.sessionStorage.setItem(storageKey.value,JSON.stringify({source:source.value,mode:mode.value,id:target.value?.id||'',name:target.value?.name||form.name||'',code:form.code||''}));}catch{}}
function forget(){try{window.sessionStorage.removeItem(storageKey.value);}catch{}}
function successText(data: Data) {
  if (mode.value === 'refund' || (mode.value === 'refund-review' && data.status === 'refunded')) {
    return '已登记退款并完成内部结算，请另行核对渠道资金及权益处理。';
  }
  if (mode.value === 'refund-review') {
    return data.status === 'refund_finance_approved' ? '财务初审通过，等待另一位管理员复核。' : '退款申请已驳回。';
  }
  if (mode.value === 'issue') return '已保存开具登记，税务发票文件仍需实际开票渠道提供。';
  if (mode.value === 'deliver') return `已登记交付，${invoiceNotice(data?.deliveryNotice)}。`;
  return '操作已保存。';
}

async function submit() {
  if (saving.value || checking.value || needsCheck.value || mode.value === 'detail' || !session.can(operationPermission())) return;
  if (!confirmed.value) {
    actionError.value = '请核对目标记录、金额和影响，并勾选确认。';
    return;
  }
  let body: Data;
  try {
    body = prepareBody();
  } catch (failure) {
    actionError.value = formatApiError(failure);
    return;
  }
  const tab = source.value, id = encodeURIComponent(target.value?.id || ''), operation = mode.value;
  const base = '/api/admin/v1' + tabs.find(item => item.key === tab)!.path;
  saving.value = true;
  actionError.value = '';
  versions[tab] = (versions[tab] || 0) + 1;
  loading[tab] = false;
  remember();
  try {
    let response: Data;
    if (operation === 'create') {
      response = await api.post<Data>(base, body);
    } else if (operation === 'edit' || operation === 'restore') {
      response = await api.patch<Data>(base + '/' + id, body);
    } else {
      const action = tab === 'invites' ? 'review' : operation;
      const input = tab === 'invites' ? { action: operation, reason: form.reason.trim() } : body;
      response = await api.post<Data>(base + '/' + id + '/' + action, input);
    }
    if (disposed) return;
    forget();
    message.value = successText(response);
    modalOpen.value = false;
    original.value = JSON.stringify(form);
    historyOpen.value = false;
  } catch (failure) {
    if (disposed) return;
    needsCheck.value = !(failure instanceof ApiError) || failure.commitUnconfirmed || failure.status >= 500 || failure.status === 409;
    actionError.value = needsCheck.value ? '结果未确认或记录状态已变化，请先查询核对，当前请求不会自动重放。' : formatApiError(failure);
    if (!needsCheck.value) forget();
  } finally {
    saving.value = false;
  }
  if (!disposed && !needsCheck.value && !actionError.value) await load(tab);
}
async function inspect() {
  if (saving.value || checking.value) return;
  const tab = source.value;
  checking.value = true;
  checked.value = false;
  inspected.value = [];
  actionError.value = '';
  try {
    const result = await fetchRows(tab);
    if (disposed) return;
    // 刷新页面后，首次读取可能晚于本次核对返回。
    versions[tab] = (versions[tab] || 0) + 1;
    loading[tab] = false;
    errors[tab] = '';
    lists[tab] = result.rows;
    loaded[tab] = true;
    if (tab === active.value) page.value = Math.min(page.value, pages.value);
    inspected.value = result.rows.filter(row => {
      if (target.value?.id) return row.id === target.value.id;
      return String(row.data.code).toUpperCase() === (form.code || '').trim().toUpperCase()
        || row.name === (form.name || target.value?.name);
    });
    checked.value = true;
  } catch (failure) {
    if (!disposed) actionError.value = `查询失败：${formatApiError(failure)}`;
  } finally {
    checking.value = false;
  }
}

function accept(){if(!checked.value||checking.value)return;needsCheck.value=false;forget();modalOpen.value=false;original.value=JSON.stringify(form);message.value='已更新服务器记录。涉及资金、奖励或交付时，请同时核对账本、审计与外部渠道。';}
async function openHistory(row:Row){if(saving.value)return;historyTarget.value=row;historyOpen.value=true;history.value=[];await loadHistory();}
async function loadHistory(){if(!historyTarget.value)return;const version=++historyVersion;historyLoading.value=true;historyError.value='';try{const values=await api.get<Data[]>('/api/admin/v1/pricing/versions',{capability:historyTarget.value.id});if(!disposed&&version===historyVersion)history.value=values;}catch(failure){if(!disposed&&version===historyVersion)historyError.value=formatApiError(failure);}finally{if(version===historyVersion)historyLoading.value=false;}}
function restoreVersion(version:Data){if(!historyTarget.value)return;open('restore',historyTarget.value);Object.assign(form,{points:String(version.points),memberPoints:String(version.memberPoints),modelPrices:variantLines(version.modelPrices),resolutionPrices:variantLines(version.resolutionPrices),note:`恢复自版本 ${version.version}`});confirmed.value=false;}
async function openLedger(userID: string, nextPage = 1) {
  const version = ++ledgerVersion;
  if (!ledgerOpen.value || userID !== ledgerUser.value) ledger.value = null;
  ledgerUser.value = userID;
  ledgerPage.value = nextPage;
  ledgerOpen.value = true;
  ledgerLoading.value = true;
  ledgerError.value = '';
  try {
    const data = await api.get<NonNullable<typeof ledger.value>>(
      `/api/admin/v1/points/users/${encodeURIComponent(userID)}/ledger`, { page: nextPage },
    );
    if (!disposed && version === ledgerVersion) ledger.value = data;
  } catch (failure) {
    if (!disposed && version === ledgerVersion) ledgerError.value = formatApiError(failure);
  } finally {
    if (version === ledgerVersion) ledgerLoading.value = false;
  }
}

watch(active, () => {
  resetFilters();
  refresh();
});
watch([query, status, noticeFilter], () => { page.value = 1; });
watch(() => JSON.stringify(form), () => {
  confirmed.value = false;
  if (!needsCheck.value) actionError.value = '';
}, { flush: 'sync' });

onMounted(()=>{try{const raw=window.sessionStorage.getItem(storageKey.value);if(raw){const pending=JSON.parse(raw);if(tabs.some(tab=>tab.key===pending.source)&&typeof pending.id==='string'){source.value=pending.source;mode.value=pending.mode;target.value={id:pending.id,name:pending.name,data:{}};form.code=pending.code||'';needsCheck.value=true;modalOpen.value=true;}}}catch{}void load();});
onBeforeRouteLeave(()=>session.signedIn===false||!saving.value&&!checking.value&&!(modalOpen.value&&dirty.value&&!needsCheck.value));onBeforeUnmount(()=>{disposed=true;historyVersion++;ledgerVersion++;for(const tab of tabs)versions[tab.key]=(versions[tab.key]||0)+1;});
</script>

<template>
  <div class="billing-console">
    <header class="admin-page-head">
      <h2>计费与订单</h2>
      <button class="admin-secondary billing-refresh" :disabled="loading[active] || saving || checking" :aria-busy="loading[active]" @click="refresh">
        <AdminIcon name="refresh" :size="17" />刷新当前分区
      </button>
    </header>

    <nav class="billing-tabs" aria-label="计费分区">
      <button
        v-for="tab in availableTabs" :key="tab.key"
        :aria-pressed="active === tab.key" :disabled="saving || checking" @click="active = tab.key"
      >
        {{ tab.label }}
      </button>
    </nav>

    <div v-if="needsCheck" class="console-error" role="alert">
      有计费操作待核对。
      <button @click="modalOpen = true">查询本次结果</button>
    </div>
    <div v-else-if="message" class="console-message" role="status">{{ message }}</div>

    <section class="admin-panel billing-workspace">
      <form class="console-filters billing-filters" role="search" @submit.prevent>
        <label>
          搜索当前分区
          <span class="billing-search">
            <AdminIcon name="search" :size="18" />
            <input v-model="query" type="search" :placeholder="searchHints[active] || '名称、记录 ID 或用户'" />
          </span>
        </label>
        <label v-if="statusOptions.length">
          状态筛选
          <select v-model="status">
            <option value="all">全部</option>
            <option v-for="value in statusOptions" :key="value" :value="value">{{ stateLabel(value) }}</option>
          </select>
        </label>
        <label v-if="active === 'invoices'">
          交付通知
          <select v-model="noticeFilter">
            <option value="all">全部通知状态</option>
            <option value="pending">排队中</option>
            <option value="sent">已接收</option>
            <option value="failed">通知失败</option>
            <option value="skipped">仅登记</option>
          </select>
        </label>
        <button class="admin-secondary" type="button" :disabled="!hasFilters" @click="resetFilters">重置筛选</button>
        <button
          v-if="['coupons', 'channels'].includes(active) && session.can('billing.write')"
          type="button" class="admin-primary" @click="open('create')"
        >
          <AdminIcon name="plus" :size="17" />{{ active === 'coupons' ? '新增优惠券' : '新增渠道' }}
        </button>
      </form>

      <p class="billing-guidance">
        {{ notes[active] }}
        <template v-if="active === 'coupons'">当前时区为 {{ timezone }}。</template>
        <template v-if="active === 'reconciliation' && reconciliation.checkedAt">核对时间 {{ date(reconciliation.checkedAt) }}</template>
      </p>

      <div v-if="errors[active]" class="console-error" role="alert">
        <span><strong v-if="loaded[active]">刷新失败，当前显示上次读取的记录。</strong>{{ errors[active] }}</span>
        <button @click="refresh">重新读取分区</button>
      </div>
      <p v-if="loading[active] && !loaded[active]" class="console-loading" role="status">读取记录…</p>

      <template v-if="loaded[active]">
        <dl v-if="metrics.length" class="billing-summary" :aria-label="summary" aria-live="polite">
          <div v-for="metric in metrics" :key="metric.label">
            <dt>{{ metric.label }}</dt>
            <dd :class="metric.tone">{{ metric.value }}</dd>
          </div>
        </dl>
        <p v-else class="billing-summary" aria-live="polite">{{ summary }}</p>

        <div
          v-if="visible.length" class="console-table-wrap billing-records"
          tabindex="0" role="region" aria-label="计费记录列表" :aria-busy="loading[active]"
        >
          <table class="admin-table billing-table">
            <thead>
              <tr>
                <th scope="col">名称 / 标识</th>
                <th v-for="column in tableColumns" :key="column.label" scope="col" :class="'billing-cell-' + column.kind">
                  {{ column.label }}
                </th>
                <th scope="col">操作</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="row in visible" :key="row.id">
                <td class="billing-identity">
                  <strong>{{ row.name }}</strong>
                  <code v-if="row.name !== row.id">{{ row.id }}</code>
                  <small v-if="row.data.code && row.data.code !== row.name">{{ row.data.code }}</small>
                </td>
                <td
                  v-for="column in tableColumns" :key="column.label"
                  :class="'billing-cell-' + column.kind" :data-label="column.label"
                >
                  <template v-if="column.kind === 'customer'">
                    {{ row.data.userName || row.data.userId || '—' }}
                    <small v-if="active === 'orders'">
                      {{ label(row.data.kind) }}<template v-if="row.data.paymentMethod"> · {{ label(row.data.paymentMethod) }}</template>
                    </small>
                    <small v-else-if="active === 'print'">{{ row.data.copies }} 本</small>
                    <code v-else>{{ row.data.orderId }}</code>
                  </template>
                  <span v-else-if="column.kind === 'state'" class="admin-status" :class="stateTone(row.data)">
                    {{ column.value(row.data) }}
                  </span>
                  <template v-else-if="column.kind === 'delivery' && (row.data.deliveredAt || row.data.deliveryNotice)">
                    <span class="billing-notice" :data-notice="row.data.deliveryNotice">{{ invoiceNotice(row.data.deliveryNotice) }}</span>
                    <small>{{ label(row.data.deliveryType) }} · {{ date(row.data.deliveredAt) }}</small>
                  </template>
                  <template v-else-if="column.kind === 'period'">
                    {{ row.data.startsAt ? date(row.data.startsAt) : '立即' }}
                    <small>至 {{ row.data.endsAt ? date(row.data.endsAt) : '长期' }}</small>
                  </template>
                  <span v-else-if="column.kind === 'time'" class="billing-time">{{ column.value(row.data) }}</span>
                  <template v-else>{{ column.value(row.data) }}</template>
                </td>
                <td class="billing-operations">
                  <div class="billing-actions">
                    <button class="admin-text-btn" @click="open('detail', row)">查看详情</button>
                    <button
                      v-for="action in actions(row)" :key="action.mode" class="admin-text-btn"
                      :class="{ danger: isDestructive(action.mode), 'billing-review': action.mode === 'refund-review' }"
                      :disabled="saving || checking" @click="open(action.mode, row)"
                    >
                      {{ action.label }}
                    </button>
                    <button v-if="active === 'pricing'" class="admin-text-btn" @click="openHistory(row)">历史价格</button>
                  </div>
                </td>
              </tr>
            </tbody>
          </table>
        </div>
        <div v-else-if="!errors[active]" class="console-empty billing-empty" role="status">
          <AdminIcon :name="hasFilters ? 'search' : 'file'" :size="26" />
          <span>当前条件下没有记录。</span>
          <button v-if="hasFilters" class="admin-secondary small" @click="resetFilters">清除筛选条件</button>
        </div>

        <nav v-if="pages > 1" class="console-pagination" aria-label="计费分页">
          <button class="admin-secondary small" :disabled="page <= 1" @click="page--">
            <AdminIcon name="chevron-left" :size="16" />上一页
          </button>
          <span>{{ page }} / {{ pages }}</span>
          <button class="admin-secondary small" :disabled="page >= pages" @click="page++">
            下一页<AdminIcon name="chevron-right" :size="16" />
          </button>
        </nav>
      </template>
    </section>

    <AdminModal :open="modalOpen" :title="modalTitle" width="800px" :busy="saving || checking" @close="close">
      <div class="billing-detail">
        <div v-if="target" class="billing-target">
          <div>
            <strong>{{ target.name }}</strong>
            <code v-if="target.id && target.name !== target.id">{{ target.id }}</code>
            <span v-if="target.data.userId">
              用户：{{ target.data.userName || target.data.userId }}
              <template v-if="target.data.userName"> · {{ target.data.userId }}</template>
            </span>
          </div>
          <div v-if="target.data.amountCents !== undefined" class="billing-amount">
            <span>金额：{{ money(target.data.amountCents) }}</span>
            <span class="admin-status" :class="stateTone(target.data)">{{ label(target.data.status) }}</span>
          </div>
        </div>

        <template v-if="needsCheck">
          <p class="billing-note">请读取服务器状态并核对审计、积分账本及外部渠道结果，当前操作不会自动重放。</p>
          <button class="admin-secondary" :disabled="checking" @click="inspect">
            <AdminIcon name="refresh" :size="17" />查询最新记录
          </button>
          <p v-if="checking" class="console-loading" role="status">读取服务器记录…</p>
          <div v-if="actionError" class="console-error" role="alert">{{ actionError }}</div>
        </template>

        <div v-for="row in detailRows" :key="row.id" class="billing-record-detail">
          <strong v-if="needsCheck">{{ row.name }} · {{ row.id }}</strong>
          <dl class="billing-dl">
            <template v-for="(value, key) in row.data" :key="key">
              <template v-if="details[key]">
                <dt>{{ details[key] }}</dt>
                <dd>{{ detailValue(key, value, row.data) }}</dd>
              </template>
            </template>
          </dl>
        </div>

        <template v-if="needsCheck">
          <p v-if="checked && !inspected.length">本次未找到对应记录，不能据此断定操作从未执行；请结合审计核对。</p>
          <a v-if="session.can('audit.read')" href="/system" target="_blank" rel="noopener">
            在新标签页查看审计 <AdminIcon name="external" :size="15" />
          </a>
          <button class="admin-primary" :disabled="!checked || checking" @click="accept">已核对，关闭本次操作</button>
        </template>
        <template v-else-if="mode === 'detail' && target">
          <p v-if="source === 'invoices'" class="billing-note">发票开具与交付状态为平台登记记录，当前未提供真实税务发票下载。</p>
          <button v-if="source === 'orders'" class="admin-secondary" @click="openLedger(String(target.data.userId))">
            查看用户积分账本
          </button>
        </template>
        <template v-else>
          <dl v-if="target && operationFields.length" class="billing-dl">
            <template v-for="key in operationFields" :key="key">
              <dt>{{ details[key] }}</dt>
              <dd>{{ detailValue(key, target.data[key], target.data) }}</dd>
            </template>
          </dl>
          <p v-if="mode === 'reconcile'" class="billing-note caution">请先在渠道核实收款金额和交易号，补单将结算内部权益。</p>
          <p v-else-if="mode === 'refund'" class="billing-note caution">
            直接退款将进行内部状态与积分回收，需先核对渠道退款及权益处理依据。
          </p>
          <p v-else-if="mode === 'refund-review'" class="billing-note caution">
            初审通过后需不同管理员复核；退款登记不代表渠道已退款到账。
            <strong v-if="target?.data.refundFirstApprovedById && target.data.refundFirstApprovedById === session.admin?.id">
              你不能独立复核自己的初审。
            </strong>
          </p>
          <p v-else-if="mode === 'issue' || mode === 'deliver'" class="billing-note">
            {{ notes.invoices }}<template v-if="mode === 'deliver'">邮件或快递未配置时仅登记人工交付，请核对实际送达。</template>
          </p>
          <p v-else-if="mode === 'void'" class="billing-note caution">作废后无法继续交付或重新开具此发票，用户可为原订单重新申请。</p>
          <p v-else-if="mode === 'restore'" class="billing-note">将按下列完整价格表追加新版本，现有覆盖为空时会清除对应维度价格。</p>

          <fieldset class="billing-fields" :disabled="saving">
            <label
              v-for="field in fields" :key="field.key" class="admin-field"
              :class="{ 'billing-wide': field.type === 'textarea' || field.key === 'channelTradeNo' || field.key === 'action' }"
            >
              <span>
                {{ field.label }}<template v-if="field.key === 'benefits'">（最多 {{ benefitLimit }} 条）</template>
                <small v-if="field.key === 'period'" id="plan-period-hint">
                  {{ target?.id === 'free' ? '免费版填“永久”' : '如 7 天、2 周、月、按月、3个月、季度、半年、年、2年' }}
                </small>
              </span>
              <select v-if="field.type === 'select'" v-model="form[field.key]" :aria-required="field.key === 'action' || field.required">
                <option v-for="option in field.options" :key="option.value" :value="option.value">{{ option.label }}</option>
              </select>
              <textarea
                v-else-if="field.type === 'textarea'" v-model="form[field.key]"
                :maxlength="field.max" :aria-required="field.required" rows="4"
              />
              <input
                v-else-if="field.key === 'monthlyPoints'" type="number" inputmode="numeric" step="1"
                :min="field.min" :max="field.max" :aria-required="field.required" :value="form.monthlyPoints"
                @input="form.monthlyPoints = ($event.target as HTMLInputElement).value"
              />
              <input
                v-else v-model="form[field.key]" :type="field.type === 'datetime-local' ? 'datetime-local' : 'text'"
                :inputmode="field.type === 'money' ? 'decimal' : field.type === 'integer' ? 'numeric' : undefined"
                :maxlength="field.type !== 'integer' ? field.max : undefined"
                :aria-label="field.key === 'period' ? field.label : undefined"
                :aria-describedby="field.key === 'period' ? 'plan-period-hint' : undefined"
                :aria-required="field.required || (form.deliveryType === 'express' && field.key === 'trackingNo')"
              />
            </label>
            <p v-if="source === 'coupons'" class="console-help billing-wide">
              优惠值单位：{{ form.kind === 'fixed' ? '人民币元' : '减免百分比' }}；时间按 {{ timezone }} 处理。
            </p>
            <div v-if="actionError" class="console-error billing-wide" role="alert">{{ actionError }}</div>
            <label class="console-check billing-wide">
              <input v-model="confirmed" type="checkbox" />
              <span>已核对目标、金额、配置内容及操作影响，确认执行。</span>
            </label>
          </fieldset>
        </template>
      </div>
      <template #footer>
        <button class="admin-secondary" :disabled="saving || checking" @click="close">关闭</button>
        <button
          v-if="mode !== 'detail' && !needsCheck" class="admin-primary"
          :class="{ danger: isDestructive(mode) }" :disabled="saving || !confirmed" @click="submit"
        >
          {{ saving ? '处理中…' : '确认执行' }}
        </button>
      </template>
    </AdminModal>

    <AdminModal :open="discardOpen" title="放弃未保存内容？" width="440px" @close="discardOpen = false">
      <p class="billing-note">本次输入尚未提交，放弃后服务器记录不会改变。</p>
      <template #footer>
        <button class="admin-secondary" @click="discardOpen = false">继续编辑</button>
        <button class="admin-primary danger" @click="discard">放弃修改</button>
      </template>
    </AdminModal>

    <AdminModal :open="historyOpen" title="历史价格版本" width="860px" :busy="saving" @close="historyOpen = false">
      <div class="billing-detail">
        <p>{{ historyTarget?.name }} · {{ historyTarget?.id }}</p>
        <div v-if="historyError" class="console-error" role="alert">
          {{ historyError }}<button @click="loadHistory">重试历史价格</button>
        </div>
        <p v-if="historyLoading" class="console-loading" role="status">读取历史版本…</p>
        <article v-for="version in history" :key="String(version.id)" class="billing-history">
          <div>
            <strong>版本 {{ version.version }} · {{ version.points }} / {{ version.memberPoints }} 积分</strong>
            <p>{{ date(version.createdAt) }} · {{ version.createdBy }}</p>
            <p v-if="version.note">{{ version.note }}</p>
          </div>
          <button v-if="session.can('billing.write')" class="admin-secondary small" @click="restoreVersion(version)">恢复此版本</button>
          <details class="billing-wide">
            <summary>查看维度价格</summary>
            <pre>{{ variantLines(version.modelPrices) || '无模型覆盖' }}
{{ variantLines(version.resolutionPrices) || '无分辨率覆盖' }}</pre>
          </details>
        </article>
        <p v-if="!historyLoading && !historyError && !history.length" class="console-empty">没有历史价格记录。</p>
      </div>
    </AdminModal>

    <AdminModal :open="ledgerOpen" title="用户积分账本" width="960px" @close="ledgerOpen = false">
      <div class="billing-detail">
        <p>用户 ID <code>{{ ledgerUser }}</code></p>
        <div v-if="ledgerError" class="console-error" role="alert">
          {{ ledgerError }}<button @click="openLedger(ledgerUser, ledgerPage)">重试账本</button>
        </div>
        <p v-if="ledgerLoading" class="console-loading" role="status">读取积分账本…</p>
        <template v-if="ledger">
          <p class="billing-ledger-totals">
            <span>余额 <strong>{{ ledger.account.balance }}</strong></span>
            <span>冻结 <strong>{{ ledger.account.held }}</strong></span>
            <span>共 {{ ledger.total }} 条账本记录</span>
          </p>
          <div v-if="ledger.items.length" class="console-table-wrap billing-records" :aria-busy="ledgerLoading">
            <table class="admin-table billing-table billing-ledger">
              <thead>
                <tr>
                  <th scope="col">时间</th>
                  <th scope="col">类型 / 说明</th>
                  <th scope="col" class="billing-cell-number">金额</th>
                  <th scope="col" class="billing-cell-number">余额 / 冻结</th>
                  <th scope="col">关联记录</th>
                </tr>
              </thead>
              <tbody>
                <tr v-for="entry in ledger.items" :key="String(entry.id)">
                  <td data-label="时间"><span class="billing-time">{{ date(entry.createdAt) }}</span></td>
                  <td class="billing-identity">
                    <strong>{{ label(entry.type) }}</strong>
                    <small v-if="entry.scene || entry.note">{{ [entry.scene, entry.note].filter(Boolean).join(' · ') }}</small>
                  </td>
                  <td data-label="金额" class="billing-cell-number">{{ entry.amount }}</td>
                  <td data-label="余额 / 冻结" class="billing-cell-number">{{ entry.balanceAfter }} / {{ entry.heldAfter }}</td>
                  <td data-label="关联记录"><code>{{ entry.refId || '—' }}</code></td>
                </tr>
              </tbody>
            </table>
          </div>
          <p v-else-if="!ledgerLoading && !ledgerError" class="console-empty">该用户暂无积分账本记录。</p>
          <nav class="console-pagination" aria-label="积分账本分页">
            <button class="admin-secondary small" :disabled="ledger.page <= 1 || ledgerLoading" @click="openLedger(ledgerUser, ledger.page - 1)">上一页</button>
            <span>{{ ledger.page }} / {{ Math.max(1, Math.ceil(ledger.total / ledger.pageSize)) }}</span>
            <button
              class="admin-secondary small" :disabled="ledger.page * ledger.pageSize >= ledger.total || ledgerLoading"
              @click="openLedger(ledgerUser, ledger.page + 1)"
            >
              下一页
            </button>
          </nav>
        </template>
      </div>
    </AdminModal>
  </div>
</template>
