<script setup lang="ts">
import { computed, onMounted, reactive, ref } from "vue";
import { formatApiError } from "@starpage/api-client";

import AdminIcon from "../components/AdminIcon.vue";
import AdminModal from "../components/AdminModal.vue";
import { api } from "../lib/api";
import { useAdminSession } from "../stores/session";
import { useToast } from "../stores/toast";
import type { Channel, Coupon, InviteRecord, Invoice, Order, Plan, PointsReconciliation, PricingRule, PricingVersion, PrintOrder } from "../types";

const session = useAdminSession();
const toast = useToast();
const activeTab = ref<"orders" | "print" | "invoices" | "plans" | "pricing" | "coupons" | "channels" | "reconciliation" | "invites">("orders");
const orders = ref<Order[]>([]);
const printOrders = ref<PrintOrder[]>([]);
const invoices = ref<Invoice[]>([]);
const plans = ref<Plan[]>([]);
const pricing = ref<PricingRule[]>([]);
const loading = ref(true);
const orderStatus = ref("all");
const refundOpen = ref(false);
const refundOrder = ref<Order | null>(null);
const refundReason = ref("");
const refundReviewOpen = ref(false);
const refundReviewTarget = ref<Order | null>(null);
const refundReviewForm = reactive({ action: "approve" as "approve" | "reject", note: "" });
const orderActionOpen = ref(false);
const orderActionMode = ref<"close" | "reconcile">("close");
const orderActionTarget = ref<Order | null>(null);
const orderActionReason = ref("");
const orderActionTradeNo = ref("");
const invoiceActionOpen = ref(false);
const invoiceActionMode = ref<"void" | "deliver">("void");
const invoiceActionTarget = ref<Invoice | null>(null);
const invoiceActionReason = ref("");
const invoiceDeliveryType = ref<"email" | "express">("email");
const invoiceTrackingNo = ref("");
const planOpen = ref(false);
const editingPlan = ref<Plan | null>(null);
const pricingOpen = ref(false);
const editingPricing = ref<PricingRule | null>(null);
const pricingForm = reactive({ points: 0, memberPoints: 0, note: "", modelPricesText: "", resolutionPricesText: "" });
const pricingVersionsOpen = ref(false);
const pricingVersions = ref<PricingVersion[]>([]);
const pricingVersionCapability = ref("");
const submitting = ref(false);
const printShipOpen = ref(false);
const shippingPrint = ref<PrintOrder | null>(null);
const shippingForm = reactive({ trackingCompany: "", trackingNo: "" });
const reconciliation = ref<PointsReconciliation[]>([]);
const reconciliationLoading = ref(false);
const invites = ref<InviteRecord[]>([]);
const coupons = ref<Coupon[]>([]);
const channels = ref<Channel[]>([]);
const channelOpen = ref(false);
const editingChannel = ref<Channel | null>(null);
const channelForm = reactive({ code: "", name: "", contact: "", commissionPercent: 10, enabled: true });
const couponOpen = ref(false);
const editingCoupon = ref<Coupon | null>(null);
const couponForm = reactive({
  code: "", name: "", kind: "percent" as "percent" | "fixed", valueYuan: 20,
  minYuan: 0, maxYuan: 0, totalQuota: 0, perUserLimit: 1, enabled: true, startsAt: "", endsAt: "",
});
const inviteStatus = ref("all");
const inviteLoading = ref(false);

const paidRevenue = computed(() => orders.value.filter((order) => order.status === "paid").reduce((sum, order) => sum + order.amountCents, 0));
const refundedAmount = computed(() => orders.value.filter((order) => order.status === "refunded").reduce((sum, order) => sum + order.amountCents, 0));
const pendingInvoices = computed(() => invoices.value.filter((invoice) => invoice.status === "processing").length);
const tabs = [
  { key: "orders", label: "订单" },
  { key: "print", label: "实体书" },
  { key: "invoices", label: "发票" },
  { key: "plans", label: "套餐与权益" },
  { key: "pricing", label: "能力价格" },
  { key: "coupons", label: "优惠券" },
  { key: "channels", label: "渠道分销" },
  { key: "reconciliation", label: "积分对账" },
  { key: "invites", label: "邀请审核" },
];

async function load() {
  loading.value = true;
  try {
    const [orderData, printData, invoiceData, planData, pricingData, couponData, channelData] = await Promise.all([
      api.get<Order[]>("/api/admin/v1/orders", { status: orderStatus.value }),
      api.get<PrintOrder[]>("/api/admin/v1/print/orders"),
      api.get<Invoice[]>("/api/admin/v1/invoices"),
      api.get<Plan[]>("/api/admin/v1/plans"),
      api.get<PricingRule[]>("/api/admin/v1/pricing"),
      api.get<Coupon[]>("/api/admin/v1/coupons"),
      api.get<Channel[]>("/api/admin/v1/channels"),
    ]);
    orders.value = orderData;
    printOrders.value = printData;
    invoices.value = invoiceData;
    plans.value = planData;
    pricing.value = pricingData;
    coupons.value = couponData;
    channels.value = channelData;
  } catch (error) {
    toast.error(formatApiError(error));
  } finally {
    loading.value = false;
  }
}

async function loadReconciliation() {
  reconciliationLoading.value = true;
  try {
    const response = await api.get<{ items: PointsReconciliation[]; accounts: number; discrepancies: number; totalGranted: number; totalSettled: number; checkedAt: string }>("/api/admin/v1/points/reconciliation");
    reconciliation.value = response.items;
  } catch (error) {
    toast.error(formatApiError(error));
  } finally {
    reconciliationLoading.value = false;
  }
}

function setBillingTab(tab: typeof activeTab.value) {
  activeTab.value = tab;
  if (tab === "reconciliation") void loadReconciliation();
}

const riskLabel: Record<string, string> = { low: "低风险", medium: "中风险", high: "高风险" };

function setTab(tab: string) {
  activeTab.value = tab as typeof activeTab.value;
  if (tab === "reconciliation") void loadReconciliation();
  if (tab === "invites") void loadInvites();
}

async function loadInvites() {
  inviteLoading.value = true;
  try {
    invites.value = await api.get<InviteRecord[]>("/api/admin/v1/invites", { status: inviteStatus.value });
  } catch (error) {
    toast.error(formatApiError(error));
  } finally {
    inviteLoading.value = false;
  }
}

function openCoupon(coupon?: Coupon) {
  editingCoupon.value = coupon || null;
  Object.assign(couponForm, coupon ? {
    code: coupon.code,
    name: coupon.name,
    kind: coupon.kind,
    valueYuan: coupon.kind === "fixed" ? coupon.value / 100 : coupon.value,
    minYuan: coupon.minAmountCents / 100,
    maxYuan: coupon.maxDiscountCents / 100,
    totalQuota: coupon.totalQuota,
    perUserLimit: coupon.perUserLimit,
    enabled: coupon.enabled,
    startsAt: coupon.startsAt ? new Date(coupon.startsAt).toISOString().slice(0, 16) : "",
    endsAt: coupon.endsAt ? new Date(coupon.endsAt).toISOString().slice(0, 16) : "",
  } : {
    code: "", name: "", kind: "percent", valueYuan: 20, minYuan: 0, maxYuan: 0,
    totalQuota: 0, perUserLimit: 1, enabled: true, startsAt: "", endsAt: "",
  });
  couponOpen.value = true;
}

async function saveCoupon() {
  if (!couponForm.code.trim() || !couponForm.name.trim() || Number(couponForm.valueYuan) <= 0) {
    toast.error("请填写兑换码、名称和有效优惠值");
    return;
  }
  submitting.value = true;
  try {
    const body = {
      code: couponForm.code,
      name: couponForm.name,
      kind: couponForm.kind,
      value: couponForm.kind === "fixed" ? Math.round(Number(couponForm.valueYuan) * 100) : Number(couponForm.valueYuan),
      minAmountCents: Math.round(Number(couponForm.minYuan) * 100),
      maxDiscountCents: Math.round(Number(couponForm.maxYuan) * 100),
      totalQuota: Number(couponForm.totalQuota),
      perUserLimit: Number(couponForm.perUserLimit),
      enabled: couponForm.enabled,
      startsAt: couponForm.startsAt ? new Date(couponForm.startsAt).toISOString() : undefined,
      endsAt: couponForm.endsAt ? new Date(couponForm.endsAt).toISOString() : undefined,
    };
    if (editingCoupon.value) await api.patch(`/api/admin/v1/coupons/${editingCoupon.value.id}`, body);
    else await api.post("/api/admin/v1/coupons", body);
    toast.success("优惠券已保存");
    couponOpen.value = false;
    await load();
  } catch (error) {
    toast.error(formatApiError(error));
  } finally {
    submitting.value = false;
  }
}

function couponValidity(coupon: Coupon) {
  if (!coupon.startsAt && !coupon.endsAt) return "长期有效";
  return `${coupon.startsAt ? date(coupon.startsAt) : "立即"} — ${coupon.endsAt ? date(coupon.endsAt) : "长期"}`;
}

function couponValue(coupon: Coupon) {
  return coupon.kind === "fixed" ? money(coupon.value) : `${coupon.value}% OFF`;
}

function openChannel(channel?: Channel) {
  editingChannel.value = channel || null;
  Object.assign(channelForm, channel ? {
    code: channel.code, name: channel.name, contact: channel.contact,
    commissionPercent: channel.commissionPercent, enabled: channel.enabled,
  } : { code: "", name: "", contact: "", commissionPercent: 10, enabled: true });
  channelOpen.value = true;
}

async function saveChannel() {
  if (!channelForm.code.trim() || !channelForm.name.trim()) {
    toast.error("请填写渠道码和渠道名称");
    return;
  }
  submitting.value = true;
  try {
    if (editingChannel.value) await api.patch(`/api/admin/v1/channels/${editingChannel.value.id}`, channelForm);
    else await api.post("/api/admin/v1/channels", channelForm);
    toast.success("渠道已保存");
    channelOpen.value = false;
    await load();
  } catch (error) {
    toast.error(formatApiError(error));
  } finally {
    submitting.value = false;
  }
}

async function reviewInvite(invite: InviteRecord, action: "approve" | "freeze") {
  const reason = window.prompt(action === "approve" ? "请输入补发依据" : "请输入冻结原因", action === "approve" ? "人工核验通过" : "疑似同设备批量注册");
  if (reason === null) return;
  try {
    await api.post(`/api/admin/v1/invites/${invite.id}/review`, { action, reason });
    toast.success(action === "approve" ? "邀请奖励已补发" : "邀请记录已冻结");
    await loadInvites();
  } catch (error) {
    toast.error(formatApiError(error));
  }
}

function openRefund(order: Order) {
  refundOrder.value = order;
  refundReason.value = "";
  refundOpen.value = true;
}

function openRefundReview(order: Order) {
  refundReviewTarget.value = order;
  refundReviewForm.action = "approve";
  refundReviewForm.note = "";
  refundReviewOpen.value = true;
}

async function submitRefundReview() {
  if (!refundReviewTarget.value) return;
  if (refundReviewForm.action === "reject" && !refundReviewForm.note.trim()) {
    toast.error("驳回退款需填写原因");
    return;
  }
  submitting.value = true;
  try {
    const reviewed = await api.post<Order>(`/api/admin/v1/orders/${refundReviewTarget.value.id}/refund-review`, refundReviewForm);
    toast.success(refundReviewForm.action === "reject"
      ? "退款申请已驳回"
      : reviewed.status === "refund_finance_approved" ? "财务初审通过，等待独立复核" : "退款已完成");
    refundReviewOpen.value = false;
    await load();
  } catch (error) {
    toast.error(formatApiError(error));
  } finally {
    submitting.value = false;
  }
}

function openOrderAction(order: Order, mode: "close" | "reconcile") {
  orderActionTarget.value = order;
  orderActionMode.value = mode;
  orderActionReason.value = "";
  orderActionTradeNo.value = "";
  orderActionOpen.value = true;
}

async function submitOrderAction() {
  if (!orderActionTarget.value || !orderActionReason.value.trim()) {
    toast.error(orderActionMode.value === "close" ? "请填写关单原因" : "请填写补单原因");
    return;
  }
  if (orderActionMode.value === "reconcile" && !orderActionTradeNo.value.trim()) {
    toast.error("请填写渠道交易号");
    return;
  }
  submitting.value = true;
  try {
    await api.post(`/api/admin/v1/orders/${orderActionTarget.value.id}/${orderActionMode.value}`, {
      reason: orderActionReason.value.trim(),
      channelTradeNo: orderActionTradeNo.value.trim(),
    });
    toast.success(orderActionMode.value === "close" ? "订单已关闭" : "补单完成，权益已结算");
    orderActionOpen.value = false;
    await load();
  } catch (error) {
    toast.error(formatApiError(error));
  } finally {
    submitting.value = false;
  }
}

function openInvoiceAction(invoice: Invoice, mode: "void" | "deliver") {
  invoiceActionTarget.value = invoice;
  invoiceActionMode.value = mode;
  invoiceActionReason.value = "";
  invoiceDeliveryType.value = "email";
  invoiceTrackingNo.value = "";
  invoiceActionOpen.value = true;
}

async function submitInvoiceAction() {
  if (!invoiceActionTarget.value) return;
  if (invoiceActionMode.value === "void" && !invoiceActionReason.value.trim()) {
    toast.error("请填写作废原因");
    return;
  }
  if (invoiceActionMode.value === "deliver" && invoiceDeliveryType.value === "express" && !invoiceTrackingNo.value.trim()) {
    toast.error("快递寄送需填写运单号");
    return;
  }
  submitting.value = true;
  try {
    if (invoiceActionMode.value === "void") {
      await api.post(`/api/admin/v1/invoices/${invoiceActionTarget.value.id}/void`, { reason: invoiceActionReason.value.trim() });
    } else {
      await api.post(`/api/admin/v1/invoices/${invoiceActionTarget.value.id}/deliver`, {
        deliveryType: invoiceDeliveryType.value,
        trackingNo: invoiceTrackingNo.value.trim(),
      });
    }
    toast.success(invoiceActionMode.value === "void" ? "发票已作废" : "发票已标记为已交付");
    invoiceActionOpen.value = false;
    await load();
  } catch (error) {
    toast.error(formatApiError(error));
  } finally {
    submitting.value = false;
  }
}

async function refund() {
  if (!refundOrder.value || !refundReason.value.trim()) {
    toast.error("请填写退款原因");
    return;
  }
  submitting.value = true;
  try {
    await api.post(`/api/admin/v1/orders/${refundOrder.value.id}/refund`, { reason: refundReason.value });
    toast.success("退款已完成，并写入审计日志");
    refundOpen.value = false;
    await load();
  } catch (error) {
    toast.error(formatApiError(error));
  } finally {
    submitting.value = false;
  }
}

async function issueInvoice(invoice: Invoice) {
  if (!window.confirm(`确认为「${invoice.title}」开具发票？`)) return;
  try {
    await api.post(`/api/admin/v1/invoices/${invoice.id}/issue`);
    toast.success("发票已开具");
    await load();
  } catch (error) {
    toast.error(formatApiError(error));
  }
}

async function startPrintProduction(order: PrintOrder) {
  if (!window.confirm(`确认《${order.title}》进入生产？`)) return;
  try {
    await api.post(`/api/admin/v1/print/orders/${order.id}/production`);
    toast.success("实体书已进入生产");
    await load();
  } catch (error) {
    toast.error(formatApiError(error));
  }
}

function openPrintShip(order: PrintOrder) {
  shippingPrint.value = order;
  shippingForm.trackingCompany = "";
  shippingForm.trackingNo = "";
  printShipOpen.value = true;
}

async function shipPrint() {
  if (!shippingPrint.value || !shippingForm.trackingCompany.trim() || !shippingForm.trackingNo.trim()) {
    toast.error("请填写物流公司和运单号");
    return;
  }
  submitting.value = true;
  try {
    await api.post(`/api/admin/v1/print/orders/${shippingPrint.value.id}/ship`, shippingForm);
    toast.success("实体书已发货");
    printShipOpen.value = false;
    await load();
  } catch (error) {
    toast.error(formatApiError(error));
  } finally {
    submitting.value = false;
  }
}

async function completePrint(order: PrintOrder) {
  if (!window.confirm(`确认《${order.title}》订单已完成？`)) return;
  try {
    await api.post(`/api/admin/v1/print/orders/${order.id}/complete`);
    toast.success("实体书订单已完成");
    await load();
  } catch (error) {
    toast.error(formatApiError(error));
  }
}

function editPlan(plan: Plan) {
  editingPlan.value = { ...plan, benefits: [...plan.benefits] };
  planOpen.value = true;
}

async function savePlan() {
  if (!editingPlan.value) return;
  submitting.value = true;
  try {
    await api.patch(`/api/admin/v1/plans/${editingPlan.value.id}`, editingPlan.value);
    toast.success("套餐配置已更新");
    planOpen.value = false;
    await load();
  } catch (error) {
    toast.error(formatApiError(error));
  } finally {
    submitting.value = false;
  }
}

function editPricing(rule: PricingRule) {
  editingPricing.value = rule;
  pricingForm.points = rule.points;
  pricingForm.memberPoints = rule.memberPoints;
  pricingForm.note = "";
  pricingForm.modelPricesText = variantLines(rule.modelPrices);
  pricingForm.resolutionPricesText = variantLines(rule.resolutionPrices);
  pricingOpen.value = true;
}

function variantLines(values?: Record<string, { points: number; memberPoints: number }>) {
  return Object.entries(values || {}).map(([key, value]) => `${key}=${value.points}/${value.memberPoints}`).join("\n");
}

function parseVariantLines(value: string) {
  const result: Record<string, { points: number; memberPoints: number }> = {};
  for (const line of value.split(/\r?\n/).map((item) => item.trim()).filter(Boolean)) {
    const match = line.match(/^([^=]+)=(\d+)\/(\d+)$/);
    if (!match) throw new Error(`维度价格格式错误：${line}，应为 key=标准积分/会员积分`);
    result[match[1].trim().toLowerCase()] = { points: Number(match[2]), memberPoints: Number(match[3]) };
  }
  return result;
}

async function savePricing() {
  if (!editingPricing.value) return;
  submitting.value = true;
  try {
    await api.patch(`/api/admin/v1/pricing/${editingPricing.value.capability}`, {
      points: pricingForm.points,
      memberPoints: pricingForm.memberPoints,
      note: pricingForm.note,
      modelPrices: parseVariantLines(pricingForm.modelPricesText),
      resolutionPrices: parseVariantLines(pricingForm.resolutionPricesText),
    });
    toast.success("价格已更新");
    pricingOpen.value = false;
    await load();
  } catch (error) {
    toast.error(error instanceof Error && error.message.startsWith("维度价格格式") ? error.message : formatApiError(error));
  } finally {
    submitting.value = false;
  }
}

async function openPricingVersions(rule: PricingRule) {
  pricingVersionCapability.value = rule.capability;
  pricingVersionsOpen.value = true;
  try {
    pricingVersions.value = await api.get<PricingVersion[]>("/api/admin/v1/pricing/versions", { capability: rule.capability });
  } catch (error) {
    toast.error(formatApiError(error));
  }
}

async function restorePricing(version: PricingVersion) {
  if (!window.confirm(`恢复 ${version.capability} 到版本 ${version.version}（${version.points}/${version.memberPoints} 积分）？`)) return;
  try {
    await api.patch(`/api/admin/v1/pricing/${version.capability}`, {
      points: version.points,
      memberPoints: version.memberPoints,
      note: `恢复自版本 ${version.version}`,
    });
    toast.success("价格已恢复，并追加新版本");
    pricingVersionsOpen.value = false;
    await load();
  } catch (error) {
    toast.error(formatApiError(error));
  }
}

function money(cents: number) {
  return `¥${(cents / 100).toLocaleString("zh-CN", { minimumFractionDigits: 0, maximumFractionDigits: 2 })}`;
}

function date(value?: string) {
  if (!value) return "—";
  return new Intl.DateTimeFormat("zh-CN", { month: "short", day: "numeric", hour: "2-digit", minute: "2-digit" }).format(new Date(value));
}

function orderStatusLabel(value: string) {
  return { pending: "待支付", paid: "已支付", refund_requested: "退款待审批", refund_finance_approved: "退款待复核", refunded: "已退款", closed: "已关闭" }[value] || value;
}

function invoiceStatusLabel(value: string) {
  return { processing: "待开具", issued: "已开具", void: "已作废" }[value] || value;
}

function printStatusLabel(value: string) {
  return { pending_payment: "待支付", paid: "已支付", production: "生产中", shipped: "已发货", completed: "已完成", canceled: "已取消", refunded: "已退款" }[value] || value;
}

onMounted(load);
</script>

<template>
  <div class="admin-billing-view">
    <div class="admin-page-head"><div><p class="admin-eyebrow">COMMERCE & LEDGER</p><h2>计费与订单</h2><p>支付、退款、发票和价格目录。退款与积分操作均走事务和审计日志。</p></div><div class="admin-head-actions"><button class="admin-secondary" @click="load"><AdminIcon name="refresh" :size="15" /> 刷新</button></div></div>
    <div class="commerce-stats"><article><span>已支付收入</span><strong>{{ money(paidRevenue) }}</strong><small>演示环境订单</small></article><article><span>已退款</span><strong>{{ money(refundedAmount) }}</strong><small>{{ orders.filter((order) => order.status === "refunded").length }} 笔</small></article><article><span>待开票</span><strong>{{ pendingInvoices }}</strong><small>共 {{ invoices.length }} 张申请</small></article><article><span>启用套餐</span><strong>{{ plans.filter((plan) => plan.enabled).length }}</strong><small>{{ pricing.length }} 项能力价格</small></article></div>
    <div class="admin-main-tabs"><button v-for="tab in tabs" :key="tab.key" :class="{ active: activeTab === tab.key }" @click="setTab(tab.key)">{{ tab.label }}</button></div>

    <section v-if="activeTab === 'orders'" class="admin-panel">
    <div class="admin-panel-head"><div><p class="admin-eyebrow">ORDERS</p><h3>订单列表</h3></div><label class="admin-select compact"><select v-model="orderStatus" @change="load"><option value="all">全部状态</option><option value="paid">已支付</option><option value="pending">待支付</option><option value="refund_requested">退款待审批</option><option value="refund_finance_approved">退款待复核</option><option value="refunded">已退款</option><option value="closed">已关闭</option></select></label></div>
      <div v-if="loading" class="admin-table-loading"><div v-for="i in 5" :key="i" class="skeleton" /></div>
    <div v-else class="admin-table-wrap"><table class="admin-table"><thead><tr><th>订单</th><th>商品</th><th>金额</th><th>状态</th><th>支付方式</th><th>创建时间</th><th>操作</th></tr></thead><tbody><tr v-for="order in orders" :key="order.id"><td><code>{{ order.id }}</code></td><td><div class="table-stack"><strong>{{ order.productName }}</strong><small v-if="order.couponCode">优惠券 {{ order.couponCode }} · 减免 {{ money(order.discountCents || 0) }}</small><small v-if="order.status === 'refund_finance_approved'">初审：{{ order.refundFirstApprovedBy }}</small></div></td><td>{{ money(order.amountCents) }}</td><td><span class="admin-status" :class="order.status">{{ orderStatusLabel(order.status) }}</span></td><td>{{ order.paymentMethod }}</td><td>{{ date(order.createdAt) }}</td><td><div class="moderation-actions"><button v-if="(order.status === 'refund_requested' || order.status === 'refund_finance_approved') && session.can('billing.write')" class="admin-text-btn" @click="openRefundReview(order)">{{ order.status === "refund_finance_approved" ? "复核退款" : "审批退款" }}</button><button v-if="order.status === 'paid' && session.can('billing.write')" class="admin-text-btn danger" @click="openRefund(order)">退款</button><button v-if="order.status === 'pending' && session.can('billing.write')" class="admin-text-btn" @click="openOrderAction(order, 'close')">关单</button><button v-if="(order.status === 'pending' || order.status === 'closed') && session.can('billing.write')" class="admin-text-btn" @click="openOrderAction(order, 'reconcile')">补单</button></div></td></tr></tbody></table></div>
    </section>

    <section v-else-if="activeTab === 'print'" class="admin-panel">
      <div class="admin-panel-head"><div><p class="admin-eyebrow">PRINT ON DEMAND</p><h3>实体书订单</h3><p>支付后进入生产，填写物流信息发货，收货完成后归档。</p></div><span class="admin-security-note">{{ printOrders.filter((order) => order.status === "paid" || order.status === "production").length }} 个待推进</span></div>
      <div v-if="printOrders.length" class="admin-table-wrap"><table class="admin-table"><thead><tr><th>作品</th><th>规格</th><th>收货信息</th><th>数量 / 页数</th><th>金额</th><th>状态</th><th>物流</th><th>操作</th></tr></thead><tbody><tr v-for="order in printOrders" :key="order.id"><td><div class="table-user"><span class="table-avatar" :style="{ backgroundImage: `url(${order.coverUrl})` }" /><div><strong>{{ order.title }}</strong><small>{{ order.id }}</small></div></div></td><td>{{ order.productName }}</td><td><div class="table-stack"><strong>{{ order.recipient }} · {{ order.phone }}</strong><small>{{ order.addressText }}</small></div></td><td>{{ order.copies }} 本 · {{ order.pageCount }} 页</td><td>{{ money(order.amountCents) }}</td><td><span class="admin-status" :class="order.status">{{ printStatusLabel(order.status) }}</span></td><td><div v-if="order.trackingNo" class="table-stack"><strong>{{ order.trackingCompany }}</strong><small>{{ order.trackingNo }}</small></div><span v-else>—</span></td><td><div class="moderation-actions"><button v-if="order.status === 'paid' && session.can('billing.write')" class="admin-text-btn" @click="startPrintProduction(order)">开始生产</button><button v-if="order.status === 'production' && session.can('billing.write')" class="admin-text-btn" @click="openPrintShip(order)">发货</button><button v-if="order.status === 'shipped' && session.can('billing.write')" class="admin-text-btn" @click="completePrint(order)">完成</button></div></td></tr></tbody></table></div>
      <div v-else class="admin-empty"><AdminIcon name="book" :size="26" /><strong>当前没有实体书订单</strong><p>用户支付实体书后会进入这个生产队列。</p></div>
    </section>

    <section v-else-if="activeTab === 'invoices'" class="admin-panel">
      <div class="admin-panel-head"><div><p class="admin-eyebrow">INVOICES</p><h3>发票申请</h3></div></div>
      <div class="admin-table-wrap"><table class="admin-table"><thead><tr><th>抬头 / 税号</th><th>订单</th><th>金额</th><th>邮箱</th><th>状态</th><th>交付</th><th>申请时间</th><th>操作</th></tr></thead><tbody><tr v-for="invoice in invoices" :key="invoice.id"><td><div class="table-stack"><strong>{{ invoice.title }}</strong><small>{{ invoice.taxNumber }}</small></div></td><td><code>{{ invoice.orderId }}</code></td><td>{{ money(invoice.amountCents) }}</td><td>{{ invoice.email }}</td><td><span class="admin-status" :class="invoice.status">{{ invoiceStatusLabel(invoice.status) }}</span></td><td><div v-if="invoice.deliveredAt" class="table-stack"><strong>{{ invoice.deliveryType === 'express' ? '快递寄送' : '邮件发送' }}</strong><small>{{ invoice.trackingNo || date(invoice.deliveredAt) }}</small></div><span v-else>—</span></td><td>{{ date(invoice.createdAt) }}</td><td><div class="moderation-actions"><button v-if="invoice.status === 'processing' && session.can('billing.write')" class="admin-text-btn" @click="issueInvoice(invoice)">开具</button><button v-if="invoice.status === 'issued' && !invoice.deliveredAt && session.can('billing.write')" class="admin-text-btn" @click="openInvoiceAction(invoice, 'deliver')">交付</button><button v-if="invoice.status !== 'void' && session.can('billing.write')" class="admin-text-btn danger" @click="openInvoiceAction(invoice, 'void')">作废</button><a v-if="invoice.fileUrl && invoice.status !== 'void'" class="admin-text-btn" :href="invoice.fileUrl" target="_blank">查看</a></div></td></tr></tbody></table></div>
    </section>

    <section v-else-if="activeTab === 'plans'" class="plan-admin-grid">
      <article v-for="plan in plans" :key="plan.id" class="admin-plan-card" :class="{ featured: plan.highlight }"><div class="admin-plan-head"><div><span class="role-badge">{{ plan.id }}</span><h3>{{ plan.name }}</h3><p>{{ plan.tagline }}</p></div><span class="admin-status" :class="plan.enabled ? 'approved' : 'disabled'">{{ plan.enabled ? "启用" : "停用" }}</span></div><div class="admin-plan-price">{{ plan.priceCents ? money(plan.priceCents) : "面议" }}<span>/ {{ plan.period }}</span></div><ul><li v-for="benefit in plan.benefits" :key="benefit"><AdminIcon name="check" :size="13" /> {{ benefit }}</li></ul><button v-if="session.can('plans.write')" class="admin-secondary full" @click="editPlan(plan)">编辑套餐</button></article>
    </section>

    <section v-else-if="activeTab === 'coupons'" class="admin-panel">
      <div class="admin-panel-head"><div><p class="admin-eyebrow">COUPONS & REDEMPTION</p><h3>优惠券与兑换码</h3><p>满减或折扣券在创建订单时核销；关单会自动释放未支付订单占用的名额。</p></div><button v-if="session.can('billing.write')" class="admin-primary" @click="openCoupon()"><AdminIcon name="plus" :size="14" /> 新建优惠券</button></div>
      <div v-if="loading" class="admin-table-loading"><div v-for="i in 4" :key="i" class="skeleton" /></div>
      <div v-else-if="coupons.length" class="admin-table-wrap"><table class="admin-table"><thead><tr><th>兑换码</th><th>名称</th><th>优惠</th><th>门槛 / 封顶</th><th>有效期</th><th>使用量</th><th>状态</th><th>操作</th></tr></thead><tbody><tr v-for="coupon in coupons" :key="coupon.id"><td><code>{{ coupon.code }}</code></td><td>{{ coupon.name }}</td><td><strong>{{ couponValue(coupon) }}</strong></td><td><div class="table-stack"><strong>满 {{ money(coupon.minAmountCents) }}</strong><small v-if="coupon.maxDiscountCents">最高减 {{ money(coupon.maxDiscountCents) }}</small><small v-else>无封顶</small></div></td><td>{{ couponValidity(coupon) }}</td><td><div class="table-stack"><strong>{{ coupon.usedCount }} / {{ coupon.totalQuota || "不限" }}</strong><small>每人 {{ coupon.perUserLimit }} 次</small></div></td><td><span class="admin-status" :class="coupon.enabled ? 'approved' : 'disabled'">{{ coupon.enabled ? "启用" : "停用" }}</span></td><td><button v-if="session.can('billing.write')" class="admin-text-btn" @click="openCoupon(coupon)">编辑</button></td></tr></tbody></table></div>
      <div v-else class="admin-empty"><AdminIcon name="billing" :size="26" /><strong>还没有优惠券</strong><p>新建兑换码后，用户可在结算时使用。</p></div>
    </section>

    <section v-else-if="activeTab === 'channels'" class="admin-panel">
      <div class="admin-panel-head"><div><p class="admin-eyebrow">DISTRIBUTION CHANNELS</p><h3>渠道与分销</h3><p>渠道码用于注册归因；渠道用户完成支付后按订单实付金额累计销售与佣金。</p></div><button v-if="session.can('billing.write')" class="admin-primary" @click="openChannel()"><AdminIcon name="plus" :size="14" /> 新建渠道</button></div>
      <div v-if="loading" class="admin-table-loading"><div v-for="i in 4" :key="i" class="skeleton" /></div>
      <div v-else-if="channels.length" class="admin-table-wrap"><table class="admin-table"><thead><tr><th>渠道</th><th>渠道码</th><th>佣金比例</th><th>归因用户</th><th>已支付订单</th><th>销售额</th><th>累计佣金</th><th>状态</th><th>操作</th></tr></thead><tbody><tr v-for="channel in channels" :key="channel.id"><td><div class="table-stack"><strong>{{ channel.name }}</strong><small>{{ channel.contact || "无联系人" }}</small></div></td><td><code>{{ channel.code }}</code></td><td>{{ channel.commissionPercent }}%</td><td>{{ channel.users }}</td><td>{{ channel.paidOrders }}</td><td>{{ money(channel.salesCents) }}</td><td>{{ money(channel.commissionCents) }}</td><td><span class="admin-status" :class="channel.enabled ? 'approved' : 'disabled'">{{ channel.enabled ? "启用" : "停用" }}</span></td><td><button v-if="session.can('billing.write')" class="admin-text-btn" @click="openChannel(channel)">编辑</button></td></tr></tbody></table></div>
      <div v-else class="admin-empty"><AdminIcon name="users" :size="26" /><strong>还没有分销渠道</strong><p>创建渠道码后，可在注册页传入渠道参数。</p></div>
    </section>

    <section v-else-if="activeTab === 'reconciliation'" class="admin-panel">
      <div class="admin-panel-head"><div><p class="admin-eyebrow">POINT RECONCILIATION</p><h3>积分对账</h3><p>以账本最后一条的余额与冻结快照核对账户，分类统计充值、预扣、结算、退回、退款和调整。</p></div><button class="admin-secondary" :disabled="reconciliationLoading" @click="loadReconciliation"><AdminIcon name="refresh" :size="15" /> {{ reconciliationLoading ? "核对中…" : "重新对账" }}</button></div>
      <div v-if="reconciliationLoading" class="admin-table-loading"><div v-for="i in 5" :key="i" class="skeleton" /></div>
      <div v-else-if="reconciliation.length" class="admin-table-wrap"><table class="admin-table"><thead><tr><th>用户</th><th>账户余额 / 账本</th><th>冻结 / 账本</th><th>充值</th><th>预扣 / 结算</th><th>退回 / 退款</th><th>调整 / 过期</th><th>状态</th></tr></thead><tbody><tr v-for="item in reconciliation" :key="item.userId"><td><div class="table-stack"><strong>{{ item.nickname }}</strong><small>{{ item.userId.slice(0, 14) }} · {{ item.entryCount }} 条</small></div></td><td><div class="table-stack"><strong>{{ item.balance }} / {{ item.ledgerBalance }}</strong><small>{{ item.balanceMatches ? "一致" : "不一致" }}</small></div></td><td><div class="table-stack"><strong>{{ item.held }} / {{ item.ledgerHeld }}</strong><small>{{ item.heldMatches ? "一致" : "不一致" }}</small></div></td><td>{{ item.granted }}</td><td>{{ item.reserved }} / {{ item.settled }}</td><td>{{ item.released }} / {{ item.refunded }}</td><td>{{ item.adjusted }} / {{ item.expired }}</td><td><span class="admin-status" :class="item.balanceMatches && item.heldMatches ? 'approved' : 'rejected'">{{ item.balanceMatches && item.heldMatches ? "正常" : "有差异" }}</span><small v-if="item.discrepancyNote" class="reconciliation-note">{{ item.discrepancyNote }}</small></td></tr></tbody></table></div>
      <div v-else class="admin-empty"><AdminIcon name="billing" :size="26" /><strong>没有可对账账户</strong><p>账户产生积分账本后即可核对。</p></div>
    </section>

    <section v-else-if="activeTab === 'invites'" class="admin-panel">
      <div class="admin-panel-head"><div><p class="admin-eyebrow">INVITE RISK CONTROL</p><h3>邀请审核</h3><p>可疑邀请不会自动发奖。核对设备、IP 与注册关系后可补发或冻结。</p></div><label class="admin-select compact"><select v-model="inviteStatus" @change="loadInvites"><option value="all">全部状态</option><option value="blocked">待审核</option><option value="accepted">已发奖</option><option value="frozen">已冻结</option></select></label></div>
      <div v-if="inviteLoading" class="admin-table-loading"><div v-for="i in 4" :key="i" class="skeleton" /></div>
      <div v-else-if="invites.length" class="admin-table-wrap"><table class="admin-table"><thead><tr><th>邀请码</th><th>邀请人 / 受邀人</th><th>设备与 IP</th><th>风险</th><th>状态</th><th>原因</th><th>时间</th><th>操作</th></tr></thead><tbody><tr v-for="invite in invites" :key="invite.id"><td><code>{{ invite.code }}</code></td><td><div class="table-stack"><strong>{{ invite.inviterId }}</strong><small>{{ invite.inviteeId || "—" }}</small></div></td><td><div class="table-stack"><strong>{{ invite.device || "未记录" }}</strong><small>{{ invite.ip || "未记录 IP" }}</small></div></td><td><span class="risk-badge" :class="invite.risk || 'low'"><i /> {{ riskLabel[invite.risk || "low"] || invite.risk }}</span></td><td><span class="admin-status" :class="invite.status === 'accepted' ? 'approved' : invite.status === 'frozen' ? 'rejected' : 'pending'">{{ invite.status === "accepted" ? "已发奖" : invite.status === "frozen" ? "已冻结" : "待审核" }}</span></td><td>{{ invite.reason || "—" }}</td><td>{{ date(invite.createdAt) }}</td><td><div class="moderation-actions"><button v-if="invite.status === 'blocked' && session.can('billing.write')" class="admin-text-btn" @click="reviewInvite(invite, 'approve')">补发</button><button v-if="invite.status === 'blocked' && session.can('billing.write')" class="admin-text-btn danger" @click="reviewInvite(invite, 'freeze')">冻结</button></div></td></tr></tbody></table></div>
      <div v-else class="admin-empty"><AdminIcon name="users" :size="26" /><strong>当前没有邀请记录</strong><p>可疑邀请会自动进入这个审核队列。</p></div>
    </section>

    <section v-else class="admin-panel">
      <div class="admin-panel-head"><div><p class="admin-eyebrow">PRICE CATALOG</p><h3>能力价格目录</h3></div><span class="admin-security-note">修改仅影响新任务</span></div>
      <div class="pricing-admin-list"><div v-for="rule in pricing" :key="rule.capability"><span class="pricing-name"><strong>{{ rule.name }}</strong><small>{{ rule.capability }}</small></span><span class="pricing-value"><strong>{{ rule.memberPoints }}</strong><small>会员 / {{ rule.unit }}</small></span><span class="pricing-value"><strong>{{ rule.points }}</strong><small>标准 / {{ rule.unit }}</small></span><span class="pricing-version">v{{ rule.version }}</span><button v-if="session.can('plans.write')" class="admin-text-btn" @click="openPricingVersions(rule)">版本</button><button v-if="session.can('plans.write')" class="admin-text-btn" @click="editPricing(rule)">编辑</button></div></div>
    </section>

    <AdminModal :open="refundOpen" title="订单退款" subtitle="REFUND CONFIRMATION" width="560px" @close="refundOpen = false">
      <div v-if="refundOrder" class="order-confirm"><span class="order-confirm-icon"><AdminIcon name="billing" :size="22" /></span><div><strong>{{ refundOrder.productName }}</strong><small>{{ refundOrder.id }} · {{ money(refundOrder.amountCents) }}</small></div></div>
      <div class="admin-warning danger"><AdminIcon name="shield" :size="15" /><span>退款会变更订单状态并写入审计日志。若为积分订单且积分已消耗，系统会阻止退款。</span></div>
      <label class="admin-field"><span>退款原因</span><textarea v-model="refundReason" rows="4" placeholder="请填写面向财务与审计的完整原因。" /></label>
      <template #footer><button class="admin-secondary" @click="refundOpen = false">取消</button><button class="admin-primary danger" :disabled="submitting" @click="refund">{{ submitting ? "处理中…" : "确认退款" }}</button></template>
    </AdminModal>

    <AdminModal :open="refundReviewOpen" title="退款审批" subtitle="REFUND REVIEW" width="560px" @close="refundReviewOpen = false">
      <div v-if="refundReviewTarget" class="order-confirm"><span class="order-confirm-icon"><AdminIcon name="billing" :size="22" /></span><div><strong>{{ refundReviewTarget.productName }}</strong><small>{{ refundReviewTarget.id }} · {{ money(refundReviewTarget.amountCents) }}</small></div></div>
      <div v-if="refundReviewTarget?.refundRequestReason" class="admin-warning"><AdminIcon name="file" :size="15" /><span>用户原因：{{ refundReviewTarget.refundRequestReason }}</span></div>
      <div v-if="refundReviewTarget?.status === 'refund_finance_approved'" class="admin-warning"><AdminIcon name="shield" :size="15" /><span>财务初审：{{ refundReviewTarget.refundFirstApprovedBy }} · {{ refundReviewTarget.refundFirstApprovalNote || "无补充说明" }}。复核必须由另一名有权管理员完成。</span></div>
      <div class="admin-form-grid"><label class="admin-field full"><span>审批动作</span><select v-model="refundReviewForm.action"><option value="approve">批准退款</option><option value="reject">驳回申请</option></select></label><label class="admin-field full"><span>审批说明</span><textarea v-model="refundReviewForm.note" rows="3" :placeholder="refundReviewForm.action === 'reject' ? '驳回时必须说明原因' : '可填写财务复核说明'" /></label></div>
      <div class="admin-warning danger"><AdminIcon name="shield" :size="15" /><span>{{ refundReviewTarget?.status === 'refund_finance_approved' ? "最终复核会回收积分或回滚实体书并完成退款。" : "首次批准只完成财务初审；需由另一名管理员复核后才会结算退款。" }}</span></div>
      <template #footer><button class="admin-secondary" @click="refundReviewOpen = false">取消</button><button class="admin-primary" :class="{ danger: refundReviewForm.action === 'approve' }" :disabled="submitting" @click="submitRefundReview">{{ submitting ? "处理中…" : refundReviewForm.action === "approve" ? refundReviewTarget?.status === "refund_finance_approved" ? "复核并退款" : "提交初审" : "驳回申请" }}</button></template>
    </AdminModal>

    <AdminModal :open="orderActionOpen" :title="orderActionMode === 'close' ? '关闭订单' : '订单补单'" :subtitle="orderActionMode === 'close' ? 'CLOSE ORDER' : 'RECONCILE PAYMENT'" width="540px" @close="orderActionOpen = false">
      <div v-if="orderActionTarget" class="order-confirm"><span class="order-confirm-icon"><AdminIcon name="billing" :size="22" /></span><div><strong>{{ orderActionTarget.productName }}</strong><small>{{ orderActionTarget.id }} · {{ money(orderActionTarget.amountCents) }}</small></div></div>
      <div class="admin-warning" :class="{ danger: orderActionMode === 'reconcile' }"><AdminIcon name="shield" :size="15" /><span>{{ orderActionMode === 'close' ? '关单只允许待支付订单，关闭后用户不能再支付。' : '补单用于渠道已收款但回调丢失，会走统一结算并发放权益；请先核对渠道交易号。' }}</span></div>
      <label v-if="orderActionMode === 'reconcile'" class="admin-field"><span>渠道交易号</span><input v-model="orderActionTradeNo" placeholder="例如微信支付商户单号" /></label>
      <label class="admin-field"><span>{{ orderActionMode === 'close' ? '关单原因' : '补单原因' }}</span><textarea v-model="orderActionReason" rows="3" :placeholder="orderActionMode === 'close' ? '例如：用户取消支付' : '例如：渠道已收款，回调丢失'" /></label>
      <template #footer><button class="admin-secondary" @click="orderActionOpen = false">取消</button><button class="admin-primary" :class="{ danger: orderActionMode === 'reconcile' }" :disabled="submitting" @click="submitOrderAction">{{ submitting ? "处理中…" : orderActionMode === 'close' ? "确认关单" : "确认补单" }}</button></template>
    </AdminModal>

    <AdminModal :open="invoiceActionOpen" :title="invoiceActionMode === 'void' ? '作废发票' : '交付发票'" :subtitle="invoiceActionMode === 'void' ? 'VOID INVOICE' : 'DELIVER INVOICE'" width="540px" @close="invoiceActionOpen = false">
      <div v-if="invoiceActionTarget" class="order-confirm"><span class="order-confirm-icon"><AdminIcon name="billing" :size="22" /></span><div><strong>{{ invoiceActionTarget.title }}</strong><small>{{ invoiceActionTarget.id }} · {{ money(invoiceActionTarget.amountCents) }}</small></div></div>
      <template v-if="invoiceActionMode === 'void'">
        <div class="admin-warning danger"><AdminIcon name="shield" :size="15" /><span>作废后该发票不可再交付，用户可凭同一订单重新申请。操作会写入审计日志。</span></div>
        <label class="admin-field"><span>作废原因</span><textarea v-model="invoiceActionReason" rows="3" placeholder="例如：抬头或税号有误" /></label>
      </template>
      <template v-else>
        <div class="admin-form-grid"><label class="admin-field full"><span>交付方式</span><select v-model="invoiceDeliveryType"><option value="email">邮件发送</option><option value="express">快递寄送</option></select></label><label v-if="invoiceDeliveryType === 'express'" class="admin-field full"><span>运单号</span><input v-model="invoiceTrackingNo" placeholder="填写快递运单号" /></label></div>
        <div class="admin-warning"><AdminIcon name="shield" :size="15" /><span>当前记录交付结果，不会自动调用邮件或快递服务。</span></div>
      </template>
      <template #footer><button class="admin-secondary" @click="invoiceActionOpen = false">取消</button><button class="admin-primary" :class="{ danger: invoiceActionMode === 'void' }" :disabled="submitting" @click="submitInvoiceAction">{{ submitting ? "处理中…" : invoiceActionMode === 'void' ? "确认作废" : "确认交付" }}</button></template>
    </AdminModal>

    <AdminModal :open="printShipOpen" title="实体书发货" subtitle="SHIP PRINT ORDER" width="500px" @close="printShipOpen = false">
      <div v-if="shippingPrint" class="order-confirm"><span class="order-confirm-icon"><AdminIcon name="book" :size="22" /></span><div><strong>{{ shippingPrint.title }}</strong><small>{{ shippingPrint.recipient }} · {{ shippingPrint.addressText }}</small></div></div>
      <label class="admin-field"><span>物流公司</span><input v-model="shippingForm.trackingCompany" placeholder="例如：顺丰速运" /></label>
      <label class="admin-field"><span>运单号</span><input v-model="shippingForm.trackingNo" placeholder="填写真实运单号" /></label>
      <template #footer><button class="admin-secondary" @click="printShipOpen = false">取消</button><button class="admin-primary" :disabled="submitting" @click="shipPrint">{{ submitting ? "提交中…" : "确认发货" }}</button></template>
    </AdminModal>

    <AdminModal :open="planOpen" :title="editingPlan ? `编辑${editingPlan.name}` : '编辑套餐'" subtitle="PLAN CONFIGURATION" width="680px" @close="planOpen = false">
      <template v-if="editingPlan">
        <div class="admin-form-grid"><label class="admin-field"><span>套餐名称</span><input v-model="editingPlan.name" /></label><label class="admin-field"><span>标签</span><input v-model="editingPlan.badge" /></label><label class="admin-field full"><span>一句话描述</span><input v-model="editingPlan.tagline" /></label><label class="admin-field"><span>价格（分）</span><input v-model.number="editingPlan.priceCents" type="number" /></label><label class="admin-field"><span>划线价（分）</span><input v-model.number="editingPlan.originalPriceCents" type="number" /></label><label class="admin-field"><span>周期</span><input v-model="editingPlan.period" /></label><label class="admin-field"><span>等级</span><input v-model.number="editingPlan.level" type="number" /></label><label class="admin-field full"><span>权益（每行一条）</span><textarea :value="editingPlan.benefits.join('\n')" rows="6" @input="editingPlan.benefits = ($event.target as HTMLTextAreaElement).value.split('\n').filter(Boolean)" /></label></div>
        <div class="admin-toggle-row"><span><strong>启用套餐</strong><small>停用后不再出现在用户端</small></span><label class="admin-switch"><input v-model="editingPlan.enabled" type="checkbox" /><i /></label></div>
      </template>
      <template #footer><button class="admin-secondary" @click="planOpen = false">取消</button><button class="admin-primary" :disabled="submitting" @click="savePlan">{{ submitting ? "保存中…" : "保存配置" }}</button></template>
    </AdminModal>

    <AdminModal :open="pricingOpen" :title="editingPricing ? `调整${editingPricing.name}` : '调整价格'" subtitle="PRICING RULE" width="500px" @close="pricingOpen = false">
      <div class="admin-form-grid"><label class="admin-field"><span>标准用户积分</span><input v-model.number="pricingForm.points" type="number" /></label><label class="admin-field"><span>会员积分</span><input v-model.number="pricingForm.memberPoints" type="number" /></label><label class="admin-field full"><span>模型维度价格</span><textarea v-model="pricingForm.modelPricesText" rows="3" placeholder="starpage-illustration-v2=5/3&#10;starpage-chat-v2=2/1" /><small class="admin-field-hint">每行 key=标准积分/会员积分；模型必须已存在。</small></label><label class="admin-field full"><span>分辨率维度价格</span><textarea v-model="pricingForm.resolutionPricesText" rows="3" placeholder="1080p=2/1&#10;4k=6/4" /><small class="admin-field-hint">仅支持 720p、1080p、2k、4k；模型维度优先于分辨率维度。</small></label><label class="admin-field full"><span>变更说明</span><input v-model="pricingForm.note" maxlength="120" placeholder="例如：上游成本上涨调整" /></label></div>
      <div class="admin-warning"><AdminIcon name="shield" :size="15" /><span>价格调整不影响已经预扣或正在执行的任务。</span></div>
      <template #footer><button class="admin-secondary" @click="pricingOpen = false">取消</button><button class="admin-primary" :disabled="submitting" @click="savePricing">保存价格</button></template>
    </AdminModal>

    <AdminModal :open="couponOpen" :title="editingCoupon ? '编辑优惠券' : '新建优惠券'" subtitle="COUPON & REDEMPTION CODE" width="620px" @close="couponOpen = false">
      <div class="admin-form-grid"><label class="admin-field"><span>兑换码</span><input v-model="couponForm.code" maxlength="24" placeholder="例如 SPRING20" /></label><label class="admin-field"><span>名称</span><input v-model="couponForm.name" maxlength="40" /></label><label class="admin-field"><span>优惠类型</span><select v-model="couponForm.kind"><option value="percent">百分比折扣</option><option value="fixed">固定金额</option></select></label><label class="admin-field"><span>{{ couponForm.kind === "percent" ? "折扣百分比" : "优惠金额（元）" }}</span><input v-model.number="couponForm.valueYuan" type="number" min="0.01" :max="couponForm.kind === 'percent' ? 100 : undefined" step="0.01" /></label><label class="admin-field"><span>最低订单金额（元）</span><input v-model.number="couponForm.minYuan" type="number" min="0" step="0.01" /></label><label class="admin-field"><span>最高优惠（元，0 为不限）</span><input v-model.number="couponForm.maxYuan" type="number" min="0" step="0.01" /></label><label class="admin-field"><span>总使用上限（0 为不限）</span><input v-model.number="couponForm.totalQuota" type="number" min="0" /></label><label class="admin-field"><span>单用户次数</span><input v-model.number="couponForm.perUserLimit" type="number" min="1" max="20" /></label><label class="admin-field"><span>开始时间</span><input v-model="couponForm.startsAt" type="datetime-local" /></label><label class="admin-field"><span>结束时间</span><input v-model="couponForm.endsAt" type="datetime-local" /></label></div>
      <div class="admin-toggle-row"><span><strong>启用优惠券</strong><small>停用后尚未支付的订单不能继续使用该兑换码</small></span><label class="admin-switch"><input v-model="couponForm.enabled" type="checkbox" /><i /></label></div>
      <div class="admin-warning"><AdminIcon name="shield" :size="15" /><span>兑换码、使用次数与关单释放都会写入持久化状态和审计日志。</span></div>
      <template #footer><button class="admin-secondary" @click="couponOpen = false">取消</button><button class="admin-primary" :disabled="submitting" @click="saveCoupon">{{ submitting ? "保存中…" : "保存优惠券" }}</button></template>
    </AdminModal>

    <AdminModal :open="channelOpen" :title="editingChannel ? '编辑渠道' : '新建渠道'" subtitle="DISTRIBUTION CHANNEL" width="560px" @close="channelOpen = false">
      <div class="admin-form-grid"><label class="admin-field"><span>渠道码</span><input v-model="channelForm.code" maxlength="24" placeholder="例如 PARTNER-SH" /></label><label class="admin-field"><span>渠道名称</span><input v-model="channelForm.name" maxlength="40" /></label><label class="admin-field full"><span>联系人 / 备注</span><input v-model="channelForm.contact" maxlength="80" /></label><label class="admin-field"><span>佣金比例（%）</span><input v-model.number="channelForm.commissionPercent" type="number" min="0" max="50" /></label></div>
      <div class="admin-toggle-row"><span><strong>启用渠道</strong><small>停用后新注册不能再使用该渠道码</small></span><label class="admin-switch"><input v-model="channelForm.enabled" type="checkbox" /><i /></label></div>
      <div class="admin-warning"><AdminIcon name="shield" :size="15" /><span>佣金按订单实付金额计算；退款会回滚渠道销售额和佣金统计。</span></div>
      <template #footer><button class="admin-secondary" @click="channelOpen = false">取消</button><button class="admin-primary" :disabled="submitting" @click="saveChannel">{{ submitting ? "保存中…" : "保存渠道" }}</button></template>
    </AdminModal>

    <AdminModal :open="pricingVersionsOpen" :title="`${pricingVersionCapability} 价格版本`" subtitle="PRICING HISTORY" width="680px" @close="pricingVersionsOpen = false">
      <div v-if="pricingVersions.length" class="admin-table-wrap"><table class="admin-table"><thead><tr><th>版本</th><th>标准 / 会员</th><th>说明</th><th>操作人</th><th>时间</th><th>操作</th></tr></thead><tbody><tr v-for="version in pricingVersions" :key="version.id"><td>v{{ version.version }}</td><td>{{ version.points }} / {{ version.memberPoints }}</td><td>{{ version.note || "—" }}</td><td>{{ version.createdBy }}</td><td>{{ date(version.createdAt) }}</td><td><button v-if="session.can('plans.write')" class="admin-text-btn" @click="restorePricing(version)">恢复</button></td></tr></tbody></table></div>
      <div v-else class="admin-empty compact"><AdminIcon name="billing" :size="22" /><strong>暂无版本记录</strong><p>修改价格后会在这里保留不可变版本。</p></div>
      <div class="admin-warning"><AdminIcon name="shield" :size="15" /><span>恢复旧价格会追加一个新版本，不会删除历史记录。</span></div>
      <template #footer><button class="admin-secondary" @click="pricingVersionsOpen = false">关闭</button></template>
    </AdminModal>
  </div>
</template>
