<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, reactive, ref, watch } from "vue";
import { useRoute, useRouter } from "vue-router";
import { ApiError, formatApiError } from "@starpage/api-client";
import AppIcon from "../components/AppIcon.vue";
import AppModal from "../components/AppModal.vue";
import { api, downloadPrivateFile, SITE_BASE_URL } from "../lib/api";
import { useSessionStore } from "../stores/session";
import { useToastStore } from "../stores/toast";
import { useBillingCheckout } from "./billing/checkout";
import type { BillingOverview, FreeQuota, Invoice, LedgerEntry, Order, Plan } from "../types";

type Tab = "overview" | "plans" | "orders" | "invoices" | "invite" | "pricing";
type Resource = Tab | "quota" | "config" | "packages" | "ledger";
type PointPackage = { id: string; name: string; points: number; priceCents: number };
const session = useSessionStore();
const toast = useToastStore();
const route = useRoute();
const router = useRouter();
const overview = ref<BillingOverview | null>(null);
const plans = ref<Plan[]>([]);
const orders = ref<Order[]>([]);
const invoices = ref<Invoice[]>([]);
const pricing = ref<Array<{ capability: string; name: string; points: number; memberPoints: number; unit: string }>>([]);
const invitations = ref<{ code: string; invitees: Array<{ id: string; reward: number; status: string; acceptedAt?: string; createdAt: string }>; total: number; earned: number; rewardRule: string } | null>(null);
const freeQuota = ref<FreeQuota | null>(null);
const pointPackages = ref<PointPackage[]>([]);
const packagePanel = ref<HTMLElement | null>(null);
const ledger = ref<LedgerEntry[]>([]);
const ledgerType = ref("all");
const capabilityNames = computed(() => new Map(pricing.value.map(item => [item.capability, item.name])));
const activeTab = ref<Tab>("overview");
const tabs: Array<{ key: Tab; label: string }> = [
  { key: "overview", label: "积分概览" },
  { key: "plans", label: "会员套餐" },
  { key: "orders", label: "我的订单" },
  { key: "invoices", label: "发票" },
  { key: "invite", label: "邀请好友" },
  { key: "pricing", label: "价格目录" },
];
const resources: Resource[] = [...tabs.map(tab => tab.key), "quota", "config", "packages", "ledger"];
const state = reactive(Object.fromEntries(resources.map(key => [key, { loading: false, loaded: false, error: "" }])) as Record<Resource, { loading: boolean; loaded: boolean; error: string }>);
const versions = Object.fromEntries(resources.map(key => [key, 0])) as Record<Resource, number>;
const actionError = ref("");
const linkedOrderError = ref("");
const linkedOrderLoading = ref(false);
let linkedOrderVersion = 0;
const paymentFeatures = ref({ mockPayments: false, wechatPay: false });
const paymentMethods = ref<string[]>([]);
const paymentNotice = ref("");
const payment = computed(() => {
  const method = paymentMethods.value.includes("wechat") ? "wechat" : paymentMethods.value[0] || "";
  return { ...paymentFeatures.value, method, available: state.config.loaded && !state.config.error && !state.config.loading && !!method && (paymentFeatures.value.mockPayments || paymentFeatures.value.wechatPay && method === "wechat") };
});
const paymentLabel = computed(() => {
  if (state.config.loading) return "正在读取支付方式…";
  if (!payment.value.available) return "在线支付暂不可用";
  return payment.value.mockPayments ? "模拟支付（不会实际扣款）" : "微信扫码支付";
});
const displayBalance = computed(() => overview.value?.account.balance ?? session.account?.balance ?? "—");
const plan = computed(() => overview.value?.plan ?? session.plan);
const subscription = computed(() => overview.value?.subscription);
const activePlans = computed(() => plans.value.filter(item => item.enabled && item.priceCents > 0 && item.id !== "free" && item.id !== "education"));
const invoicedOrderIDs = computed(() => new Set(invoices.value.filter(item => item.status !== "void").map(item => item.orderId)));
const paidOrders = computed(() => orders.value.filter(order => order.status === "paid" && !invoicedOrderIDs.value.has(order.id)));
const invoiceReady = computed(() => [state.orders, state.invoices].every(resource => resource.loaded && !resource.loading && !resource.error));
const checkingIn = ref(false);
const claimingFreeQuota = ref(false);
const quotaNeedsCheck = ref(false);
const orderQuery = ref("");
const orderFilter = ref("all");
const orderPage = ref(1);
const filteredOrders = computed(() => orders.value.filter(order => (orderFilter.value === "all" || order.status === orderFilter.value) && `${order.id} ${order.productName}`.toLowerCase().includes(orderQuery.value.trim().toLowerCase())));
const orderPages = computed(() => Math.max(1, Math.ceil(filteredOrders.value.length / 10)));
const visibleOrders = computed(() => filteredOrders.value.slice((orderPage.value - 1) * 10, orderPage.value * 10));
const invoiceOpen = ref(false);
const invoiceOrderID = ref("");
const selectedInvoiceOrder = computed(() => paidOrders.value.find(item => item.id === invoiceOrderID.value));
const invoiceForm = reactive({ title: "", taxNumber: "", email: "" });
const creatingInvoice = ref(false);
const invoiceError = ref("");
const invoiceNeedsCheck = ref(false);
const downloadingInvoice = ref("");
const invoiceDownloadError = ref<{ id: string; message: string } | null>(null);
const refundOpen = ref(false);
const refundOrder = ref<Order | null>(null);
const refundReason = ref("");
const requestingRefund = ref(false);
const refundError = ref("");
const refundNeedsCheck = ref(false);
const copying = ref(false);
const inviteLink = computed(() => invitations.value?.code ? `${window.location.origin}/register?invite=${encodeURIComponent(invitations.value.code)}` : "");
let disposed = false;

function invalidate(key: Resource) { versions[key]++; state[key].loading = false; }
function putOrder(value: Order) {
  invalidate("orders");
  orders.value = [value, ...orders.value.filter(item => item.id !== value.id)].sort((a, b) => b.createdAt.localeCompare(a.createdAt));
  if (!state.orders.loaded) void loadResource("orders");
}
const checkout = reactive(useBillingCheckout({
  userID: () => session.user?.id,
  payment: () => payment.value,
  onOrder: putOrder,
  onPaid: async () => { toast.success("订单已支付，正在刷新积分和会员权益"); await refreshAccount(); },
}));
const confirmPaymentLabel = computed(() => {
  if (checkout.paying) return "处理中…";
  if (checkout.order?.amountCents === 0) return "确认领取权益";
  return payment.value.mockPayments ? "确认模拟支付" : "确认金额，生成付款码";
});
const orderMembership = computed(() => {
  const order = checkout.order;
  if (order?.kind === "plan" && order.membership?.schemaVersion === 1) return order.membership;
});

async function loadResource(key: Resource): Promise<boolean> {
  if (disposed) return false;
  const version = ++versions[key];
  const userID = session.user?.id;
  const current = () => !disposed && version === versions[key] && session.user?.id === userID;
  state[key].loading = true;
  state[key].error = "";
  const paths: Record<Resource, string> = { overview: "/api/v1/billing", plans: "/api/v1/billing/plans", orders: "/api/v1/billing/orders", invoices: "/api/v1/billing/invoices", pricing: "/api/v1/billing/pricing", invite: "/api/v1/billing/invites", quota: "/api/v1/billing/free-quota", config: "/api/v1/public/config", packages: "/api/v1/billing/point-packages", ledger: "/api/v1/billing/ledger" };
  try {
    const data = await api.get<unknown>(paths[key], key === "ledger" ? { type: ledgerType.value } : undefined);
    if (!current()) return false;
    if (key === "overview") {
      overview.value = data as BillingOverview;
      session.account = overview.value.account;
      session.plan = overview.value.plan ?? null;
      session.subscription = overview.value.subscription ?? null;
    } else if (key === "plans") plans.value = data as Plan[];
    else if (key === "orders") orders.value = data as Order[];
    else if (key === "invoices") invoices.value = data as Invoice[];
    else if (key === "pricing") pricing.value = data as typeof pricing.value;
    else if (key === "invite") invitations.value = data as typeof invitations.value;
    else if (key === "quota") { freeQuota.value = data as FreeQuota; quotaNeedsCheck.value = false; }
    else if (key === "packages") pointPackages.value = data as PointPackage[];
    else if (key === "ledger") ledger.value = data as LedgerEntry[];
    else {
      const config = data as { features?: { mockPayments?: boolean; wechatPay?: boolean }; site?: { paymentMethods?: string[]; paymentNotice?: string } };
      paymentFeatures.value = { mockPayments: config.features?.mockPayments === true, wechatPay: config.features?.wechatPay === true };
      paymentMethods.value = config.site?.paymentMethods ?? [];
      paymentNotice.value = config.site?.paymentNotice ?? "";
    }
    state[key].loaded = true;
    return true;
  } catch (failure) {
    if (current()) state[key].error = formatApiError(failure);
    return false;
  } finally { if (current()) state[key].loading = false; }
}

async function load() { await Promise.all(resources.map(loadResource)); }
async function inspectLinkedOrder() {
  const id = route.query.order;
  if (typeof id !== "string" || !id) return;
  if (!/^[A-Za-z0-9_-]{1,120}$/.test(id)) { linkedOrderError.value = "订单链接中的编号无效。"; return; }
  if (checkout.busy) { linkedOrderError.value = "当前购买正在核对，请完成后再打开这张订单。"; return; }
  const version = ++linkedOrderVersion, userID = session.user?.id;
  linkedOrderLoading.value = true; linkedOrderError.value = "";
  try {
    const value = await api.get<Order>(`/api/v1/billing/orders/${encodeURIComponent(id)}`);
    if (disposed || version !== linkedOrderVersion || session.user?.id !== userID || route.query.order !== id) return;
    if (value.id !== id) throw new Error("返回的订单编号不一致，请重新查询。");
    await checkout.resume(value);
    if (!disposed && version === linkedOrderVersion && checkout.order?.id !== id) linkedOrderError.value = "另有未确认的购买，请先核对原购买进度。";
  } catch (failure) { if (!disposed && version === linkedOrderVersion) linkedOrderError.value = `订单读取失败：${formatApiError(failure)}`; }
  finally { if (version === linkedOrderVersion) linkedOrderLoading.value = false; }
}
async function refreshAccount() { await Promise.all(["overview", "quota", "ledger", "orders"].map(key => loadResource(key as Resource))); }
function uncertain(failure: unknown) { return !(failure instanceof ApiError) || failure.commitUnconfirmed || failure.status >= 500; }
async function claimFreeQuota() {
  if (claimingFreeQuota.value || quotaNeedsCheck.value || !freeQuota.value?.canClaim) return;
  claimingFreeQuota.value = true;
  actionError.value = "";
  invalidate("quota");
  try {
    const result = await api.post<FreeQuota>("/api/v1/billing/free-quota/claim");
    if (disposed) return;
    freeQuota.value = result;
    toast.success(`已领取今日 ${result.dailyPoints} 积分`);
    await refreshAccount();
  } catch (failure) { quotaNeedsCheck.value = uncertain(failure); actionError.value = quotaNeedsCheck.value ? "领取结果未确认，请先刷新每日额度后核对。" : formatApiError(failure); }
  finally { claimingFreeQuota.value = false; }
}
async function checkin() {
  if (checkingIn.value) return;
  checkingIn.value = true;
  actionError.value = "";
  try {
    const result = await api.post<{ message: string }>("/api/v1/me/checkin");
    if (disposed) return;
    toast.success(result.message);
    await refreshAccount();
  } catch (failure) { if (!disposed) actionError.value = formatApiError(failure); }
  finally { checkingIn.value = false; }
}
function membershipDescription(period: string, monthlyPoints: number) {
  const duration = period === "月" ? "1 个月" : period === "年" ? "1 年" : period === "季" ? "1 个季度" : period;
  return `${duration} · 每月 ${formatPoints(monthlyPoints)} 积分`;
}
function openPlan(item: Plan) {
  const points = item.monthlyPoints ?? (item.id === "enjoy" ? 1200 : item.id === "omni" ? 3600 : 0);
  checkout.begin({
    kind: "plan", productId: item.id, name: item.name, amountCents: item.priceCents,
    description: membershipDescription(item.period, points),
  });
}
function openPoints(item: PointPackage) { checkout.begin({ kind: "points", productId: item.id, name: item.name, amountCents: item.priceCents, description: `${formatPoints(item.points)} 创作积分` }); }
function setTab(tab: Tab) { activeTab.value = tab; void router.replace({ query: { ...route.query, tab } }); }
async function showPointPackages() {
  if (activeTab.value !== "overview") setTab("overview");
  await nextTick();
  packagePanel.value?.focus({ preventScroll: true });
  packagePanel.value?.scrollIntoView({ block: "nearest" });
}

function openRefund(order: Order) {
  if (requestingRefund.value || refundNeedsCheck.value) { refundOpen.value = true; return; }
  refundOrder.value = order; refundReason.value = ""; refundError.value = ""; refundOpen.value = true;
}
async function inspectRefund() {
  if (!refundOrder.value || requestingRefund.value) return;
  requestingRefund.value = true;
  try {
    const value = await api.get<Order>(`/api/v1/billing/orders/${encodeURIComponent(refundOrder.value.id)}`);
    if (disposed) return;
    putOrder(value); refundOrder.value = value; refundNeedsCheck.value = false;
    refundError.value = value.status === "paid" ? "订单仍为已支付，可再次提交退款申请。" : `当前状态：${orderStatusLabel(value.status)}`;
  } catch (failure) { if (!disposed) refundError.value = `查询失败：${formatApiError(failure)}`; }
  finally { requestingRefund.value = false; }
}
async function submitRefundRequest() {
  if (requestingRefund.value || refundNeedsCheck.value || refundOrder.value?.status !== "paid") return;
  const reason = refundReason.value.trim();
  if ([...reason].length < 5 || [...reason].length > 300) { refundError.value = "请填写 5–300 个字符的退款原因。"; return; }
  requestingRefund.value = true; refundError.value = ""; invalidate("orders");
  try {
    const result = await api.post<Order>(`/api/v1/billing/orders/${encodeURIComponent(refundOrder.value.id)}/refund-request`, { reason });
    if (disposed) return;
    putOrder(result); refundOpen.value = false; toast.success("退款申请已提交，处理进度会通过通知告知");
  } catch (failure) { if (!disposed) { refundNeedsCheck.value = uncertain(failure); refundError.value = refundNeedsCheck.value ? "退款申请结果未确认，请先查询此订单的审核状态。" : formatApiError(failure); } }
  finally { requestingRefund.value = false; }
}

function openInvoice(orderID?: string) {
  if (creatingInvoice.value || invoiceNeedsCheck.value) { invoiceOpen.value = true; return; }
  invoiceOrderID.value = orderID || paidOrders.value[0]?.id || "";
  Object.assign(invoiceForm, { title: "", taxNumber: "", email: session.user?.email || "" });
  invoiceError.value = ""; invoiceOpen.value = true;
}
async function inspectInvoice() {
  if (creatingInvoice.value) return;
  creatingInvoice.value = true;
  if (await loadResource("invoices")) {
    invoiceNeedsCheck.value = false;
    const existing = invoices.value.find(item => item.orderId === invoiceOrderID.value && item.status !== "void");
    if (existing) { invoiceOpen.value = false; setTab("invoices"); toast.info("已找到该订单的发票申请"); }
    else invoiceError.value = "尚未找到发票申请，可以再次提交。";
  } else invoiceError.value = `查询失败：${state.invoices.error}`;
  creatingInvoice.value = false;
}
async function createInvoice() {
  if (creatingInvoice.value || invoiceNeedsCheck.value) return;
  const snapshot = { orderId: invoiceOrderID.value, title: invoiceForm.title.trim(), taxNumber: invoiceForm.taxNumber.trim(), email: invoiceForm.email.trim() };
  if (!paidOrders.value.some(item => item.id === snapshot.orderId) || !snapshot.title || !snapshot.taxNumber) { invoiceError.value = "请选择未开票的已支付订单，并填写发票抬头和税号。"; return; }
  if (snapshot.email && !/^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(snapshot.email)) { invoiceError.value = "请输入有效的接收邮箱，或留空。"; return; }
  creatingInvoice.value = true; invoiceError.value = ""; invalidate("invoices");
  try {
    const result = await api.post<Invoice>("/api/v1/billing/invoices", snapshot);
    if (disposed) return;
    invoices.value = [result, ...invoices.value.filter(item => item.id !== result.id)];
    invoiceOpen.value = false; toast.success("发票申请已提交"); setTab("invoices");
  } catch (failure) { if (!disposed) { invoiceNeedsCheck.value = uncertain(failure); invoiceError.value = invoiceNeedsCheck.value ? "发票申请结果未确认，请先查询申请记录。" : formatApiError(failure); } }
  finally { creatingInvoice.value = false; }
}
async function downloadInvoice(invoice: Invoice) {
  if (!invoice.fileUrl || invoice.status === "void" || downloadingInvoice.value) return;
  const userID = session.user?.id;
  downloadingInvoice.value = invoice.id;
  invoiceDownloadError.value = null;
  try {
    await downloadPrivateFile(invoice.fileUrl, `starpage-invoice-${invoice.id}`);
  } catch (failure) {
    if (!disposed && session.user?.id === userID) {
      invoiceDownloadError.value = { id: invoice.id, message: formatApiError(failure) };
    }
  } finally {
    downloadingInvoice.value = "";
  }
}
async function copyInvite() {
  if (!inviteLink.value || copying.value) return;
  copying.value = true; actionError.value = "";
  try { await navigator.clipboard.writeText(inviteLink.value); if (!disposed) toast.success("邀请链接已复制"); }
  catch { if (!disposed) actionError.value = "浏览器未允许复制，请选中邀请链接手动复制。"; }
  finally { copying.value = false; }
}
function formatPoints(value?: number | "—" | null) {
  return typeof value === "number" ? value.toLocaleString("zh-CN") : "—";
}
function formatMoney(cents: number) { return `¥${(cents / 100).toFixed(2)}`; }
function formatDate(value?: string, withTime = false) {
  if (!value || !Number.isFinite(Date.parse(value))) return "—";
  return new Intl.DateTimeFormat("zh-CN", { year: "numeric", month: "2-digit", day: "2-digit", ...(withTime ? { hour: "2-digit", minute: "2-digit" } as const : {}) }).format(new Date(value));
}
const paymentMethodLabels: Record<string, string> = { wechat: "微信", alipay: "支付宝", mock: "模拟支付" };
const inviteStatusLabels: Record<string, string> = { accepted: "邀请已通过", blocked: "邀请未通过", expired: "邀请已过期" };
function inviteRewardLabel(status: string, reward: number) {
  if (status === "accepted") return "+" + formatPoints(reward);
  return status === "blocked" || status === "expired" ? "未发放" : "待处理";
}
function orderStatusLabel(value: string) { return ({ pending: "待支付", paid: "已支付", refund_requested: "退款审核中", refund_finance_approved: "退款待复核", refunded: "已退款", closed: "已关闭" } as Record<string, string>)[value] || value; }
function invoiceStatusLabel(value: string) { return ({ processing: "开票处理中", issued: "已开具", delivered: "已交付", void: "已作废" } as Record<string, string>)[value] || value; }
function ledgerTypeLabel(value: string) { return ({ grant: "积分入账", reserve: "生成预扣", settle: "完成结算", release: "预扣退回", expire: "到期回收", adjust: "积分调整", refund: "订单退款回收", spend: "积分消耗" } as Record<string, string>)[value] || value; }
function ledgerAmount(entry: LedgerEntry) {
  if (entry.type === "settle") return `${formatPoints(Math.abs(entry.amount))} 已结算`;
  return `${entry.amount > 0 ? "+" : ""}${formatPoints(entry.amount)}`;
}
watch(() => route.query.tab, value => { activeTab.value = tabs.find(tab => tab.key === value)?.key ?? "overview"; }, { immediate: true });
watch([orderFilter, orderQuery], () => { orderPage.value = 1; });
watch(orderPages, value => { orderPage.value = Math.min(orderPage.value, value); });
watch(ledgerType, () => { ledger.value = []; state.ledger.loaded = false; void loadResource("ledger"); });
watch(() => route.query.order, () => { linkedOrderVersion++; void inspectLinkedOrder(); });
watch(() => session.user?.id, () => {
  linkedOrderVersion++; resources.forEach(invalidate);
  overview.value=null; orders.value=[]; invoices.value=[]; ledger.value=[];
  invoiceDownloadError.value = null;
  for (const key of resources) { state[key].loaded=false; state[key].error=""; }
  if (session.user?.id) void load().then(inspectLinkedOrder);
});
onMounted(async () => { await load(); await inspectLinkedOrder(); });
onBeforeUnmount(() => { disposed = true; linkedOrderVersion++; resources.forEach(invalidate); });
</script>

<template>
  <div class="billing-view">
    <section class="billing-hero" aria-labelledby="billing-title">
      <div class="billing-hero-copy">
        <h2 id="billing-title">积分与会员</h2>
        <div class="billing-hero-actions">
          <button class="billing-ghost" :disabled="checkingIn" @click="checkin">
            <AppIcon name="calendar" :size="17" />{{ checkingIn ? '签到中…' : '每日签到' }}
          </button>
          <button class="billing-primary" @click="showPointPackages">
            <AppIcon name="plus" :size="17" />补充积分
          </button>
        </div>
      </div>
      <div class="balance-card" :aria-busy="state.overview.loading">
        <div class="balance-overview">
          <span class="balance-label"><AppIcon name="credit" :size="18" />可用创作积分</span>
          <div class="balance-number" aria-live="polite">{{ formatPoints(displayBalance) }}<small>积分</small></div>
          <dl class="balance-sub">
            <div><dt>冻结</dt><dd>{{ formatPoints(overview?.account.held) }}</dd></div>
            <div><dt>7 日内到期</dt><dd>{{ formatPoints(overview?.account.expiringSoon) }}</dd></div>
            <div><dt>累计消耗</dt><dd>{{ formatPoints(overview?.account.lifetimeSpent) }}</dd></div>
          </dl>
        </div>
        <div class="balance-membership">
          <span class="balance-label"><AppIcon name="sparkles" :size="18" />当前套餐</span>
          <strong>{{ plan?.name || (state.overview.loading ? '读取中…' : '—') }}</strong>
          <small v-if="subscription">{{ formatDate(subscription.expiresAt) }} 到期</small>
          <button @click="setTab('plans')">
            {{ subscription ? '管理会员' : '查看会员套餐' }}<AppIcon name="chevron-right" :size="16" />
          </button>
        </div>
      </div>
    </section>

    <div v-if="state.overview.error" class="billing-alert" role="alert">
      <span>账户读取失败：{{ state.overview.error }}</span>
      <button :disabled="state.overview.loading" @click="loadResource('overview')">刷新账户</button>
    </div>
    <div v-if="linkedOrderLoading" class="billing-progress" role="status">正在查询这张订单，核对后可选择付款。</div>
    <div v-else-if="linkedOrderError" class="billing-alert" role="alert">
      <span>{{ linkedOrderError }}</span>
      <button :disabled="checkout.busy" @click="inspectLinkedOrder()">重新查询订单</button>
    </div>
    <div v-if="checkout.notice || checkout.error || checkout.request || checkout.order?.status === 'pending'" class="billing-progress" role="status">
      <div>
        <strong>{{ checkout.order?.status === 'paid' ? '付款已确认' : '购买进度' }}</strong>
        <p>{{ checkout.error || checkout.notice || '有一笔购买可继续处理。' }}</p>
        <small v-if="checkout.order">{{ checkout.order.id }} · {{ checkout.order.productName }} · {{ formatMoney(checkout.order.amountCents) }}</small>
      </div>
      <button class="secondary-button" :disabled="checkout.busy" @click="checkout.open = true">查看购买进度</button>
    </div>
    <div v-if="actionError" class="billing-alert" role="alert">
      <span>{{ actionError }}</span><button aria-label="关闭提示" @click="actionError = ''">关闭</button>
    </div>

    <nav class="billing-tabs" aria-label="积分与会员分区">
      <button v-for="tab in tabs" :key="tab.key" :class="{ active: activeTab === tab.key }"
        :aria-current="activeTab === tab.key ? 'page' : undefined" @click="setTab(tab.key)">
        {{ tab.label }}
      </button>
    </nav>
    <div v-if="activeTab !== 'overview' && state[activeTab].error" class="billing-alert" role="alert">
      <span>{{ state[activeTab].error }}</span>
      <button :disabled="state[activeTab].loading" @click="loadResource(activeTab)">重新加载本区</button>
    </div>
    <div v-if="invoiceNeedsCheck && (activeTab === 'invoices' || activeTab === 'orders')" class="billing-alert" role="status">
      <span>有一笔发票申请结果待确认。</span><button @click="invoiceOpen = true">查看申请</button>
    </div>
    <div v-if="activeTab !== 'overview' && !state[activeTab].loaded && state[activeTab].loading"
      class="billing-loading" role="status" aria-label="正在加载本区">
      <span>正在加载本区…</span><div class="skeleton" /><div class="skeleton" />
    </div>
    <div v-else-if="activeTab !== 'overview' && !state[activeTab].loaded" class="billing-main-card small-empty">
      本区数据尚未加载成功，其他分区仍可使用。
    </div>

    <section v-else-if="activeTab === 'overview'" class="billing-overview-grid">
      <div class="billing-main-card">
        <div class="section-heading">
          <h3>积分明细</h3>
          <RouterLink class="section-link" to="/jobs">生成记录 <AppIcon name="chevron-right" :size="16" /></RouterLink>
        </div>
        <p class="billing-help">提交任务时预扣积分，成功后结算，失败或取消后退回。结算不重复扣款。</p>
        <div class="billing-filters">
          <label>记录类型
            <select v-model="ledgerType">
              <option value="all">全部类型</option>
              <option v-for="kind in ['grant', 'reserve', 'settle', 'release', 'expire', 'adjust', 'refund']" :key="kind" :value="kind">
                {{ ledgerTypeLabel(kind) }}
              </option>
            </select>
          </label>
          <button class="secondary-button" :disabled="state.ledger.loading" @click="loadResource('ledger')">
            <AppIcon name="refresh" :size="16" />{{ state.ledger.loading ? '刷新中…' : '刷新记录' }}
          </button>
          <span>最多显示最近 100 条符合条件的记录。</span>
        </div>
        <div v-if="state.ledger.error" class="billing-alert" role="alert">积分明细读取失败：{{ state.ledger.error }}</div>
        <div v-if="state.ledger.loading && !state.ledger.loaded" class="small-empty" role="status">正在加载积分明细…</div>
        <ul v-else-if="ledger.length" class="ledger-list" aria-label="积分明细" :aria-busy="state.ledger.loading">
          <li v-for="entry in ledger" :key="entry.id" class="ledger-row">
            <span class="ledger-icon" :class="entry.amount > 0 ? 'income' : entry.type">
              <AppIcon :name="entry.type === 'settle' ? 'check' : entry.amount > 0 ? 'plus' : 'minus'" :size="18" />
            </span>
            <div>
              <strong>{{ capabilityNames.get(entry.scene) || entry.scene || ledgerTypeLabel(entry.type) }}</strong>
              <small>{{ formatDate(entry.createdAt, true) }}<template v-if="entry.scene"> · {{ ledgerTypeLabel(entry.type) }}</template></small>
              <small v-if="entry.note">{{ entry.note }}</small>
              <small v-if="entry.expiresAt">有效期至 {{ formatDate(entry.expiresAt, true) }}</small>
            </div>
            <span class="ledger-amount" :class="{ positive: entry.amount > 0 }">{{ ledgerAmount(entry) }}</span>
            <span class="ledger-balance">余额 {{ formatPoints(entry.balanceAfter) }}<small>冻结 {{ formatPoints(entry.heldAfter ?? 0) }}</small></span>
          </li>
        </ul>
        <div v-else-if="state.ledger.loaded && !state.ledger.error" class="small-empty" role="status">
          {{ ledgerType === 'all' ? '还没有积分记录' : '没有这类积分记录' }}
          <button v-if="ledgerType !== 'all'" class="text-button" @click="ledgerType = 'all'">查看全部类型</button>
        </div>
      </div>

      <aside ref="packagePanel" class="billing-side" aria-labelledby="package-heading" tabindex="-1">
        <div class="billing-quick-card">
          <h3 id="package-heading">补充创作积分</h3>
          <p>先核对订单金额，再选择付款。</p>
          <div v-if="state.quota.error" class="billing-alert" role="alert">
            <span>免费额度读取失败：{{ state.quota.error }}</span>
            <button @click="loadResource('quota')">重试</button>
          </div>
          <button v-if="freeQuota && !freeQuota.member" class="quota-action"
            :disabled="!freeQuota.canClaim || claimingFreeQuota || quotaNeedsCheck || state.quota.loading || !!state.quota.error" @click="claimFreeQuota">
            <span>
              <strong>{{ claimingFreeQuota ? '领取中…' : freeQuota.canClaim ? '领取每日免费积分' : '今日已领取' }}</strong>
              <small v-if="!freeQuota.canClaim">下次领取：{{ formatDate(freeQuota.nextGrantAt, true) }}</small>
            </span>
            <b>+{{ freeQuota.dailyPoints }}</b>
          </button>
          <button v-if="quotaNeedsCheck" :disabled="state.quota.loading" @click="loadResource('quota')">查询领取状态</button>
          <div v-if="state.packages.error" class="billing-alert" role="alert">
            <span>积分包读取失败：{{ state.packages.error }}</span><button @click="loadResource('packages')">刷新积分包</button>
          </div>
          <div v-if="state.packages.loading && !state.packages.loaded" class="small-empty" role="status">正在加载积分包…</div>
          <div v-else-if="state.packages.loaded && !pointPackages.length && !state.packages.error" class="small-empty">暂无可购买的积分包。</div>
          <button v-for="item in pointPackages" :key="item.id" :disabled="checkout.busy" @click="openPoints(item)">
            <span>
              <strong>{{ item.name }}</strong>
              <small v-if="!item.name.endsWith(' · ' + item.points + ' 积分')">{{ formatPoints(item.points) }} 创作积分</small>
            </span>
            <b>{{ formatMoney(item.priceCents) }}</b><AppIcon name="chevron-right" :size="16" />
          </button>
        </div>
      </aside>
    </section>

    <section v-else-if="activeTab === 'plans'" class="plans-section">
      <div class="section-heading">
        <div>
          <h3>会员套餐</h3>
          <p class="billing-help">同档续费顺延，升级立即生效，降档在当前套餐到期后生效。</p>
        </div>
        <a class="secondary-button" :href="SITE_BASE_URL + '/edu'">教育合作<AppIcon name="external" :size="16" /></a>
      </div>
      <div v-if="activePlans.length" class="plan-grid">
        <article v-for="item in activePlans" :key="item.id" class="plan-card" :class="{ featured: item.highlight }">
          <div class="plan-card-head">
            <div class="plan-title">
              <h3>{{ item.name }}</h3>
              <span v-if="item.badge || item.highlight" class="plan-badge">{{ item.badge || '推荐' }}</span>
            </div>
            <p v-if="item.tagline">{{ item.tagline }}</p>
            <div class="plan-price">
              <strong>{{ formatMoney(item.priceCents) }}</strong><span>/ {{ item.period }}</span>
              <s v-if="item.originalPriceCents > item.priceCents">{{ formatMoney(item.originalPriceCents) }}</s>
            </div>
          </div>
          <ul>
            <li v-for="benefit in item.benefits" :key="benefit"><AppIcon name="check" :size="16" />{{ benefit }}</li>
          </ul>
          <button class="plan-action" :class="{ featured: item.highlight }" :disabled="checkout.busy" @click="openPlan(item)">
            {{ plan?.id === item.id ? '续费此套餐' : '选择' + item.name }}
          </button>
        </article>
      </div>
      <div v-else class="billing-main-card small-empty">当前没有可购买的会员套餐。</div>
      <div class="plan-footnote">
        <AppIcon name="shield" :size="18" />
        <span>{{ paymentLabel }}{{ paymentNotice ? ' · ' + paymentNotice : '' }}</span>
        <button class="text-button" :disabled="state.config.loading" @click="loadResource('config')">刷新支付方式</button>
      </div>
      <div v-if="state.config.error" class="billing-alert" role="alert">{{ state.config.error }}</div>
    </section>

    <section v-else-if="activeTab === 'orders'" class="billing-main-card">
      <div class="section-heading">
        <h3>我的订单</h3>
        <button class="secondary-button" :disabled="state.orders.loading || checkout.busy || requestingRefund" @click="loadResource('orders')">
          <AppIcon name="refresh" :size="16" />{{ state.orders.loading ? '刷新中…' : '刷新订单' }}
        </button>
      </div>
      <div v-if="refundNeedsCheck" class="billing-alert" role="status">
        <span>订单 {{ refundOrder?.id }} 的退款申请结果待确认。</span>
        <button @click="refundOpen = true">查看退款申请</button>
      </div>
      <div v-if="state.invoices.error" class="billing-alert" role="alert">
        <span>发票记录读取失败，暂时无法申请发票。</span><button @click="loadResource('invoices')">刷新发票记录</button>
      </div>
      <div class="billing-filters">
        <label class="order-search">搜索订单<input v-model="orderQuery" type="search" placeholder="商品名称或订单编号" /></label>
        <label>订单状态
          <select v-model="orderFilter">
            <option value="all">全部状态</option>
            <option v-for="status in ['pending', 'paid', 'refund_requested', 'refund_finance_approved', 'refunded', 'closed']"
              :key="status" :value="status">{{ orderStatusLabel(status) }}</option>
          </select>
        </label>
        <span role="status">共 {{ filteredOrders.length }} 笔</span>
      </div>
      <div v-if="visibleOrders.length" class="data-table-wrap">
        <table class="data-table" aria-label="我的订单" :aria-busy="state.orders.loading">
          <thead>
            <tr>
              <th scope="col">订单 / 创建时间</th><th scope="col">商品</th><th scope="col">实付金额</th>
              <th scope="col">状态</th><th scope="col">操作</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="item in visibleOrders" :key="item.id">
              <td class="order-id"><code>{{ item.id }}</code><small>{{ formatDate(item.createdAt, true) }}</small></td>
              <td class="order-product">
                <strong>{{ item.productName }}</strong>
                <small v-if="item.discountCents">已优惠 {{ formatMoney(item.discountCents) }}</small>
                <small v-if="item.refundRequestReason">退款原因：{{ item.refundRequestReason }}</small>
              </td>
              <td class="order-amount">
                <strong>{{ formatMoney(item.amountCents) }}</strong>
                <small>{{ paymentMethodLabels[item.paymentMethod] || item.paymentMethod }}</small>
              </td>
              <td class="order-status"><span class="badge" :class="item.status">{{ orderStatusLabel(item.status) }}</span></td>
              <td class="order-controls">
                <div class="order-actions">
                  <button v-if="item.status === 'pending'" class="primary-button" :disabled="checkout.busy" @click="checkout.resume(item)">继续付款</button>
                  <button v-if="item.status === 'paid' && !invoicedOrderIDs.has(item.id)" class="text-button"
                    :disabled="!invoiceReady || creatingInvoice || invoiceNeedsCheck" @click="openInvoice(item.id)">申请发票</button>
                  <button v-if="item.status === 'paid'" class="text-button" :disabled="requestingRefund || refundNeedsCheck" @click="openRefund(item)">申请退款</button>
                  <button class="text-button" :disabled="checkout.busy" @click="checkout.resume(item)">查看状态</button>
                </div>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
      <div v-else class="small-empty">
        {{ orders.length ? '没有匹配的订单，请调整筛选条件。' : '还没有订单，选择会员或积分包后会在这里显示。' }}
        <button v-if="orders.length" class="text-button" @click="orderQuery = ''; orderFilter = 'all'">清除筛选</button>
      </div>
      <div v-if="orderPages > 1" class="billing-pagination">
        <button class="secondary-button" :disabled="orderPage <= 1" @click="orderPage--">上一页</button>
        <span>{{ orderPage }} / {{ orderPages }}</span>
        <button class="secondary-button" :disabled="orderPage >= orderPages" @click="orderPage++">下一页</button>
      </div>
    </section>

    <section v-else-if="activeTab === 'invoices'" class="billing-main-card">
      <div class="section-heading">
        <div>
          <h3>发票</h3>
          <p class="billing-help">每笔已支付订单可保留一张有效发票申请。</p>
        </div>
        <div class="billing-button-row">
          <button class="secondary-button" :disabled="state.invoices.loading || creatingInvoice" @click="loadResource('invoices')">
            <AppIcon name="refresh" :size="16" />{{ state.invoices.loading ? '刷新中…' : '刷新记录' }}
          </button>
          <button class="primary-button" :disabled="!paidOrders.length || !invoiceReady || creatingInvoice || invoiceNeedsCheck" @click="openInvoice()">
            <AppIcon name="file" :size="16" />申请发票
          </button>
        </div>
      </div>
      <div v-if="state.orders.error" class="billing-alert" role="alert">
        <span>订单读取失败，暂不能选择开票订单。</span><button @click="loadResource('orders')">刷新订单</button>
      </div>
      <p v-else-if="state.orders.loading" class="billing-help" role="status">正在核对可开票订单…</p>
      <p v-else-if="invoiceReady" class="billing-help" role="status">
        {{ paidOrders.length ? '有 ' + paidOrders.length + ' 笔已支付订单可申请发票。' : '暂无可开票的已支付订单。' }}
      </p>
      <div v-if="invoices.length" class="invoice-grid" :aria-busy="state.invoices.loading">
        <article v-for="item in invoices" :key="item.id" class="invoice-card">
          <span class="invoice-icon"><AppIcon name="file" :size="21" /></span>
          <div class="invoice-meta">
            <strong>{{ item.title }}</strong>
            <small>税号 {{ item.taxNumber }}</small>
            <small>订单 {{ item.orderId }}</small>
          </div>
          <div class="invoice-total">
            <strong>{{ formatMoney(item.amountCents) }}</strong>
            <small>申请于 {{ formatDate(item.createdAt) }}</small>
          </div>
          <span class="badge" :class="item.status">{{ invoiceStatusLabel(item.status) }}</span>
          <button v-if="item.fileUrl && item.status !== 'void'" class="secondary-button" :disabled="!!downloadingInvoice" @click="downloadInvoice(item)">
            <AppIcon name="download" :size="16" />{{ downloadingInvoice === item.id ? '下载中…' : '下载' }}
          </button>
          <div v-if="invoiceDownloadError?.id === item.id" class="billing-alert" role="alert">
            <span>发票下载失败：{{ invoiceDownloadError.message }}</span>
            <button aria-label="关闭提示" @click="invoiceDownloadError = null">关闭</button>
          </div>
        </article>
      </div>
      <div v-else class="small-empty">还没有发票申请。</div>
    </section>

    <section v-else-if="activeTab === 'invite'" class="invite-section">
      <div class="invite-card">
        <h2>邀请好友一起创作</h2>
        <p v-if="invitations?.rewardRule">{{ invitations.rewardRule }}</p>
        <div class="invite-code">
          <span>{{ invitations?.code || '—' }}</span>
          <button :disabled="copying || !inviteLink" @click="copyInvite">
            <AppIcon name="copy" :size="17" />{{ copying ? '复制中…' : '复制链接' }}
          </button>
        </div>
        <label class="billing-invite-link">邀请链接<input :value="inviteLink" readonly @focus="($event.target as HTMLInputElement).select()" /></label>
        <div class="invite-stats">
          <div><strong>{{ invitations?.total ?? '—' }}</strong><span>邀请记录</span></div>
          <div><strong>{{ formatPoints(invitations?.earned) }}</strong><span>已到账奖励积分</span></div>
        </div>
      </div>
      <div class="invite-history">
        <div class="section-heading"><h3>邀请记录</h3></div>
        <ul v-if="invitations?.invitees.length" class="ledger-list">
          <li v-for="item in invitations.invitees" :key="item.id" class="ledger-row">
            <span class="ledger-icon" :class="{ income: item.status === 'accepted' }"><AppIcon name="user" :size="18" /></span>
            <div>
              <strong>{{ inviteStatusLabels[item.status] || '邀请待确认' }}</strong>
              <small>{{ formatDate(item.acceptedAt || item.createdAt) }}</small>
            </div>
            <span class="ledger-amount" :class="{ positive: item.status === 'accepted' }">
              {{ inviteRewardLabel(item.status, item.reward) }}
            </span>
          </li>
        </ul>
        <div v-else class="small-empty">还没有邀请记录。</div>
      </div>
    </section>

    <section v-else class="billing-main-card">
      <div class="section-heading">
        <div>
          <h3>能力价格</h3>
          <p class="billing-help">显示当前会员等级的目录价格，具体配置以提交前预估为准。</p>
        </div>
        <button class="secondary-button" :disabled="state.pricing.loading" @click="loadResource('pricing')">
          <AppIcon name="refresh" :size="16" />{{ state.pricing.loading ? '刷新中…' : '刷新价格' }}
        </button>
      </div>
      <div v-if="pricing.length" class="price-catalog">
        <div v-for="item in pricing" :key="item.capability">
          <span>{{ item.name }}</span>
          <s v-if="(plan?.level ?? 0) > 0 && item.points !== item.memberPoints">{{ item.points }}</s>
          <strong>{{ (plan?.level ?? 0) > 0 ? item.memberPoints : item.points }} <small>积分 / {{ item.unit }}</small></strong>
        </div>
      </div>
      <div v-else class="small-empty">当前没有价格记录。</div>
    </section>

    <AppModal :open="checkout.open" :closable="!checkout.busy" title="核对购买信息" width="560px" @close="checkout.open = false">
      <div class="billing-dialog" :aria-busy="checkout.busy">
        <div v-if="checkout.purchase" class="checkout-product">
          <span class="checkout-icon"><AppIcon :name="checkout.purchase.kind === 'points' ? 'credit' : 'sparkles'" :size="22" /></span>
          <div>
            <strong>{{ checkout.order?.productName || checkout.purchase.name }}</strong>
            <p v-if="orderMembership">{{ membershipDescription(orderMembership.period, orderMembership.monthlyPoints) }}</p>
            <p v-else>{{ checkout.purchase.description }}</p>
          </div>
          <b v-if="checkout.order || checkout.purchase.amountCents > 0">{{ formatMoney(checkout.order?.amountCents ?? checkout.purchase.amountCents) }}</b>
        </div>
        <p v-if="checkout.error" class="billing-alert" role="alert">{{ checkout.error }}</p>
        <p v-if="checkout.notice" class="billing-help" role="status">{{ checkout.notice }}</p>
        <div v-if="checkout.order" class="billing-receipt">
          <div><span>订单编号</span><code>{{ checkout.order.id }}</code></div>
          <div><span>订单状态</span><strong>{{ orderStatusLabel(checkout.order.status) }}</strong></div>
          <div v-if="orderMembership?.startsAt && orderMembership.expiresAt">
            <span>有效期</span><strong>{{ formatDate(orderMembership.startsAt) }} 至 {{ formatDate(orderMembership.expiresAt) }}</strong>
          </div>
          <div><span>原价</span><strong>{{ formatMoney(checkout.order.originalAmountCents ?? checkout.order.amountCents) }}</strong></div>
          <div><span>优惠</span><strong>−{{ formatMoney(checkout.order.discountCents ?? 0) }}</strong></div>
          <div class="receipt-total"><span>实付金额</span><strong>{{ formatMoney(checkout.order.amountCents) }}</strong></div>
        </div>
        <label v-else class="field">
          <span>优惠券 / 兑换码（选填）</span>
          <input v-model="checkout.coupon" :disabled="checkout.locked" maxlength="24" placeholder="输入兑换码，生成订单时核验" />
        </label>
        <p v-if="checkout.purchase?.kind === 'plan' && (!checkout.order || checkout.order.status === 'pending')" class="billing-help">
          积分按生效周期发放。同档续费顺延，降档在当前套餐到期后生效。
        </p>
        <div class="checkout-detail">
          <span>支付方式</span><strong>{{ checkout.order?.amountCents === 0 ? '零元订单，确认后领取权益' : paymentLabel }}</strong>
        </div>
        <p v-if="paymentNotice" class="billing-help">{{ paymentNotice }}</p>
        <p v-if="state.config.error" class="billing-alert" role="alert">{{ state.config.error }}</p>
        <button v-if="!payment.available" class="secondary-button" :disabled="state.config.loading" @click="loadResource('config')">
          {{ state.config.loading ? '读取中…' : '刷新支付方式' }}
        </button>
        <p class="billing-help">
          {{ payment.mockPayments ? '当前为演示环境。模拟付款不会实际扣款，会更新本站订单与创作权益。' : '付款结果以订单状态为准。关闭窗口后仍可在我的订单中继续查询。' }}
        </p>
        <button v-if="!checkout.needsCheck && !checkout.busy && checkout.order" class="text-button" @click="checkout.chooseAnother()">
          返回选择其他商品（当前订单保留）
        </button>
        <button v-else-if="checkout.request && !checkout.needsCheck && !checkout.busy" class="text-button billing-abandon" @click="checkout.chooseAnother()">
          返回选择其他商品
        </button>
      </div>
      <template #footer>
        <div class="billing-dialog-actions">
          <button class="secondary-button" :disabled="checkout.busy" @click="checkout.open = false">关闭</button>
          <button v-if="checkout.needsCheck" class="primary-button" :disabled="checkout.busy" @click="checkout.inspect()">
            {{ checkout.inspecting ? '查询中…' : '查询原订单' }}
          </button>
          <button v-else-if="!checkout.order" class="primary-button" :disabled="checkout.busy || !payment.available || !checkout.purchase" @click="checkout.prepare()">
            {{ checkout.preparing ? '生成中…' : '生成订单并核对金额' }}
          </button>
          <button v-else-if="checkout.order.status === 'pending'" class="primary-button"
            :disabled="checkout.busy || (!payment.available && checkout.order.amountCents > 0)" @click="checkout.pay()">
            {{ confirmPaymentLabel }}
          </button>
        </div>
      </template>
    </AppModal>

    <AppModal :open="Boolean(checkout.intent)" title="微信扫码支付" width="440px" @close="checkout.closeIntent()">
      <div v-if="checkout.intent" class="billing-dialog wechat-pay-card">
        <strong>{{ checkout.order?.productName }}</strong>
        <span>{{ formatMoney(checkout.order?.amountCents ?? 0) }}</span>
        <img v-media-src="checkout.intent.qrDataUrl" alt="此订单的微信付款二维码" />
        <small>有效期至 {{ formatDate(checkout.intent.expiresAt, true) }}</small>
        <p role="status">{{ checkout.pollMessage }}</p>
        <button class="secondary-button" :disabled="checkout.polling" @click="checkout.startPolling()">
          {{ checkout.polling ? '正在查询支付结果…' : '重试查询付款结果' }}
        </button>
        <button class="text-button" @click="checkout.closeIntent(); checkout.open = true; checkout.inspect()">返回订单核对状态</button>
      </div>
    </AppModal>

    <AppModal :open="invoiceOpen" :closable="!creatingInvoice" title="申请发票" width="560px" @close="invoiceOpen = false">
      <div class="billing-dialog" :aria-busy="creatingInvoice">
        <p v-if="invoiceError" class="billing-alert" role="alert">{{ invoiceError }}</p>
        <fieldset class="billing-fields" :disabled="creatingInvoice || invoiceNeedsCheck">
          <label class="field">
            <span>关联订单</span>
            <select v-model="invoiceOrderID" required>
              <option value="" disabled>请选择已支付且未开票的订单</option>
              <option v-for="item in paidOrders" :key="item.id" :value="item.id">
                {{ item.productName }} · {{ formatMoney(item.amountCents) }} · {{ item.id }}
              </option>
            </select>
          </label>
          <div v-if="selectedInvoiceOrder" class="billing-receipt" aria-live="polite">
            <div><span>订单编号</span><code>{{ selectedInvoiceOrder.id }}</code></div>
            <div class="receipt-total"><span>开票金额</span><strong>{{ formatMoney(selectedInvoiceOrder.amountCents) }}</strong></div>
          </div>
          <label class="field">
            <span>发票抬头</span><input v-model="invoiceForm.title" required maxlength="100" placeholder="个人或企业名称" />
          </label>
          <label class="field">
            <span>税号</span><input v-model="invoiceForm.taxNumber" required maxlength="30" placeholder="纳税人识别号" />
          </label>
          <label class="field">
            <span>接收邮箱（选填）</span><input v-model="invoiceForm.email" type="email" maxlength="254" placeholder="用于接收电子发票" />
          </label>
        </fieldset>
      </div>
      <template #footer>
        <div class="billing-dialog-actions">
          <button class="secondary-button" :disabled="creatingInvoice" @click="invoiceOpen = false">关闭</button>
          <button v-if="invoiceNeedsCheck" class="primary-button" :disabled="creatingInvoice" @click="inspectInvoice">查询申请记录</button>
          <button v-else class="primary-button" :disabled="creatingInvoice" @click="createInvoice">{{ creatingInvoice ? '提交中…' : '提交申请' }}</button>
        </div>
      </template>
    </AppModal>

    <AppModal :open="refundOpen" :closable="!requestingRefund" title="申请退款" width="540px" @close="refundOpen = false">
      <div class="billing-dialog" :aria-busy="requestingRefund">
        <div v-if="refundOrder" class="refund-order-summary">
          <strong>{{ refundOrder.productName }}</strong>
          <small>{{ refundOrder.id }} · {{ formatMoney(refundOrder.amountCents) }} · {{ orderStatusLabel(refundOrder.status) }}</small>
        </div>
        <p v-if="refundError" class="billing-alert" role="alert">{{ refundError }}</p>
        <label class="field">
          <span>退款原因</span>
          <textarea v-model="refundReason" :disabled="requestingRefund || refundNeedsCheck || refundOrder?.status !== 'paid'"
            rows="4" maxlength="300" placeholder="请填写 5–300 个字符，说明退款原因。" />
        </label>
        <p class="billing-help">提交后进入审核。积分已使用、已开具发票或实体书已生产的订单可能需要人工处理。审核通过后，到账时间以支付渠道为准。</p>
      </div>
      <template #footer>
        <div class="billing-dialog-actions">
          <button class="secondary-button" :disabled="requestingRefund" @click="refundOpen = false">关闭</button>
          <button v-if="refundNeedsCheck" class="primary-button" :disabled="requestingRefund" @click="inspectRefund">查询申请状态</button>
          <button v-else class="primary-button" :disabled="requestingRefund || refundOrder?.status !== 'paid'" @click="submitRefundRequest">
            {{ requestingRefund ? '提交中…' : '提交退款申请' }}
          </button>
        </div>
      </template>
    </AppModal>
  </div>
</template>

<style src="./billing/billing.css"></style>
