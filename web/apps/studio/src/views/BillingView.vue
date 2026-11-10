<script setup lang="ts">
import { computed, onMounted, reactive, ref } from "vue";
import { formatApiError } from "@starpage/api-client";

import AppIcon from "../components/AppIcon.vue";
import AppModal from "../components/AppModal.vue";
import { api } from "../lib/api";
import { useSessionStore } from "../stores/session";
import { useToastStore } from "../stores/toast";
import type { BillingOverview, FreeQuota, Invoice, LedgerEntry, Order, Plan } from "../types";

const session = useSessionStore();
const toast = useToastStore();
const overview = ref<BillingOverview | null>(null);
const plans = ref<Plan[]>([]);
const orders = ref<Order[]>([]);
const invoices = ref<Invoice[]>([]);
const pricing = ref<Array<{ capability: string; name: string; points: number; memberPoints: number; unit: string }>>([]);
const invitations = ref<{ code: string; link: string; invitees: Array<{ id: string; inviteeId: string; reward: number; acceptedAt?: string }>; total: number; earned: number; rewardRule: string } | null>(null);
const loading = ref(true);
const activeTab = ref<"overview" | "plans" | "orders" | "invoices" | "invite" | "pricing">("overview");
const checkoutOpen = ref(false);
const checkoutCouponCode = ref("");
const checkoutPlan = ref<Plan | null>(null);
const checkoutPackage = ref<{ id: string; name: string; points: number; price: number } | null>(null);
const paying = ref(false);
const invoiceOpen = ref(false);
const invoiceOrderID = ref("");
const invoiceForm = reactive({ title: "", taxNumber: "", email: "" });
const creatingInvoice = ref(false);
const checkingIn = ref(false);
const freeQuota = ref<FreeQuota | null>(null);
const claimingFreeQuota = ref(false);
const refundOpen = ref(false);
const refundOrder = ref<Order | null>(null);
const refundReason = ref("");
const requestingRefund = ref(false);
const paymentFeatures = ref({ mockPayments: true, wechatPay: false });
const wechatIntent = ref<{ orderId: string; qrDataUrl: string; productName: string; amountCents: number } | null>(null);
let paymentPollToken = 0;

const pointPackages = [
  { id: "points_300", name: "轻量积分包", points: 300, price: 1900 },
  { id: "points_800", name: "创作积分包", points: 800, price: 4500 },
  { id: "points_2000", name: "畅享积分包", points: 2000, price: 9900 },
];
const tabs = [
  { key: "overview", label: "积分概览" },
  { key: "plans", label: "会员套餐" },
  { key: "orders", label: "我的订单" },
  { key: "invoices", label: "发票" },
  { key: "invite", label: "邀请好友" },
  { key: "pricing", label: "价格目录" },
];
const displayBalance = computed(() => overview.value?.account.balance ?? session.balance);
const plan = computed(() => overview.value?.plan ?? session.plan);
const subscription = computed(() => overview.value?.subscription);
const recentLedger = computed(() => overview.value?.recentLedger ?? []);
const activePlans = computed(() => plans.value.filter((item) => item.id !== "free" && item.id !== "education"));
const paidOrders = computed(() => orders.value.filter((order) => order.status === "paid"));

async function load() {
  loading.value = true;
  try {
    const [overviewData, planData, orderData, invoiceData, pricingData, inviteData, quotaData, publicConfig] = await Promise.all([
      api.get<BillingOverview>("/api/v1/billing"),
      api.get<Plan[]>("/api/v1/billing/plans"),
      api.get<Order[]>("/api/v1/billing/orders"),
      api.get<Invoice[]>("/api/v1/billing/invoices"),
      api.get<Array<{ capability: string; name: string; points: number; memberPoints: number; unit: string }>>("/api/v1/billing/pricing"),
      api.get<typeof invitations.value>("/api/v1/billing/invites"),
      api.get<FreeQuota>("/api/v1/billing/free-quota"),
      api.get<{ features?: { mockPayments?: boolean; wechatPay?: boolean } }>("/api/v1/public/config"),
    ]);
    overview.value = overviewData;
    plans.value = planData;
    orders.value = orderData;
    invoices.value = invoiceData;
    pricing.value = pricingData;
    invitations.value = inviteData;
    freeQuota.value = quotaData;
    paymentFeatures.value = {
      mockPayments: publicConfig.features?.mockPayments !== false,
      wechatPay: publicConfig.features?.wechatPay === true,
    };
  } catch (error) {
    toast.error(formatApiError(error));
  } finally {
    loading.value = false;
  }
}

async function claimFreeQuota() {
  if (claimingFreeQuota.value || !freeQuota.value?.canClaim) return;
  claimingFreeQuota.value = true;
  try {
    freeQuota.value = await api.post<FreeQuota>("/api/v1/billing/free-quota/claim");
    toast.success(`已领取今日 ${freeQuota.value.dailyPoints} 积分`);
    await Promise.all([load(), session.refreshProfile()]);
  } catch (error) {
    toast.error(formatApiError(error));
  } finally {
    claimingFreeQuota.value = false;
  }
}

function openPlan(planItem: Plan) {
  checkoutPlan.value = planItem;
  checkoutPackage.value = null;
  checkoutOpen.value = true;
  checkoutCouponCode.value = "";
}

function openPoints(item: (typeof pointPackages)[number]) {
  checkoutPlan.value = null;
  checkoutPackage.value = item;
  checkoutOpen.value = true;
  checkoutCouponCode.value = "";
}

async function pay() {
  if (paying.value) return;
  paying.value = true;
  try {
    const order = await api.post<Order>("/api/v1/billing/orders", {
      kind: checkoutPlan.value ? "plan" : "points",
      productId: checkoutPlan.value?.id ?? checkoutPackage.value?.id,
      paymentMethod: "wechat",
      couponCode: checkoutCouponCode.value.trim(),
    });
    const productName = checkoutPlan.value?.name || checkoutPackage.value?.name || order.productName;
    if (!paymentFeatures.value.mockPayments && paymentFeatures.value.wechatPay) {
      const intent = await api.post<{ orderId: string; qrDataUrl: string }>(`/api/v1/billing/orders/${order.id}/wechat-native`);
      checkoutOpen.value = false;
      wechatIntent.value = { orderId: order.id, qrDataUrl: intent.qrDataUrl, productName, amountCents: order.amountCents };
      const paid = await waitForWeChatOrder(order.id);
      if (!paid) {
        if (wechatIntent.value) toast.info("尚未检测到支付完成，可稍后在订单中查看");
        return;
      }
      wechatIntent.value = null;
    } else {
      await api.post(`/api/v1/billing/orders/${order.id}/pay`);
      checkoutOpen.value = false;
    }
    toast.success(order.discountCents ? `优惠已生效，实付 ${formatMoney(order.amountCents)}` : checkoutPlan.value ? "会员已生效，权益已同步" : "积分已到账");
    await Promise.all([load(), session.refreshProfile()]);
  } catch (error) {
    toast.error(formatApiError(error));
  } finally {
    paying.value = false;
  }
}

async function waitForWeChatOrder(orderID: string) {
  const token = ++paymentPollToken;
  for (let attempt = 0; attempt < 90; attempt++) {
    await new Promise((resolve) => window.setTimeout(resolve, 2000));
    if (token !== paymentPollToken || !wechatIntent.value) return false;
    try {
      const order = await api.get<Order>(`/api/v1/billing/orders/${orderID}`);
      if (order.status === "paid") return true;
      if (order.status === "closed" || order.status === "refunded") return false;
    } catch {
      // Poll through transient network failures while the callback settles.
    }
  }
  return false;
}

function closeWeChatIntent() {
  paymentPollToken++;
  wechatIntent.value = null;
  paying.value = false;
  toast.info("支付窗口已关闭，可稍后在订单中查看状态");
}

async function checkin() {
  if (checkingIn.value) return;
  checkingIn.value = true;
  try {
    const response = await api.post<{ rewarded: boolean; points: number; message: string }>("/api/v1/me/checkin");
    toast.success(response.message);
    await Promise.all([load(), session.refreshProfile()]);
  } catch (error) {
    toast.error(formatApiError(error));
  } finally {
    checkingIn.value = false;
  }
}

function openRefund(order: Order) {
  refundOrder.value = order;
  refundReason.value = "";
  refundOpen.value = true;
}

async function submitRefundRequest() {
  if (!refundOrder.value || refundReason.value.trim().length < 5) {
    toast.error("请至少填写 5 个字符的退款原因");
    return;
  }
  requestingRefund.value = true;
  try {
    await api.post(`/api/v1/billing/orders/${refundOrder.value.id}/refund-request`, { reason: refundReason.value.trim() });
    toast.success("退款申请已提交，财务会在 1-3 个工作日内处理");
    refundOpen.value = false;
    await load();
  } catch (error) {
    toast.error(formatApiError(error));
  } finally {
    requestingRefund.value = false;
  }
}

function openInvoice(orderID?: string) {
  invoiceOrderID.value = orderID || orders.value.find((order) => order.status === "paid")?.id || "";
  Object.assign(invoiceForm, { title: "", taxNumber: "", email: "" });
  invoiceOpen.value = true;
}

async function createInvoice() {
  if (!invoiceOrderID.value || !invoiceForm.title.trim() || !invoiceForm.taxNumber.trim()) {
    toast.info("请填写发票抬头和税号");
    return;
  }
  creatingInvoice.value = true;
  try {
    await api.post("/api/v1/billing/invoices", { orderId: invoiceOrderID.value, ...invoiceForm });
    invoiceOpen.value = false;
    toast.success("发票申请已提交");
    await load();
    activeTab.value = "invoices";
  } catch (error) {
    toast.error(formatApiError(error));
  } finally {
    creatingInvoice.value = false;
  }
}

function copyInvite() {
  if (!invitations.value) return;
  void navigator.clipboard.writeText(invitations.value.link);
  toast.success("邀请链接已复制");
}

function setTab(tab: string) {
  activeTab.value = tab as typeof activeTab.value;
}

function downloadInvoice(url?: string) {
  if (url) window.open(url, "_blank", "noopener");
}

function formatMoney(cents: number) {
  return `¥${(cents / 100).toFixed(cents % 100 === 0 ? 0 : 2)}`;
}

function formatDate(value?: string) {
  if (!value) return "—";
  return new Intl.DateTimeFormat("zh-CN", { year: "numeric", month: "short", day: "numeric" }).format(new Date(value));
}

function orderStatusLabel(value: string) {
  return { pending: "待支付", paid: "已支付", refund_requested: "退款审核中", refund_finance_approved: "退款待复核", refunded: "已退款", closed: "已关闭" }[value] || value;
}

function invoiceStatusLabel(value: string) {
  return { processing: "处理中", issued: "已开具", void: "已作废" }[value] || value;
}

function ledgerLabel(entry: LedgerEntry) {
  if (entry.type === "settle") return entry.scene;
  return entry.scene;
}

function ledgerAmount(entry: LedgerEntry) {
  if (entry.type === "settle") return "已结算";
  return `${entry.amount > 0 ? "+" : ""}${entry.amount}`;
}

onMounted(load);
</script>

<template>
  <div class="billing-view">
    <section class="billing-hero">
      <div class="billing-hero-copy">
        <p class="eyebrow">CREATIVE ENERGY</p>
        <h2>让灵感<br /><em>不被余额打断</em></h2>
        <p>积分用于故事、画面、配音和导出。每一次生成都先在服务端预扣，失败或取消会自动退回。</p>
        <div class="billing-hero-actions"><button class="billing-primary" @click="activeTab = 'plans'"><AppIcon name="sparkles" :size="17" /> 查看会员套餐</button><button class="billing-ghost" :disabled="checkingIn" @click="checkin"><AppIcon name="calendar" :size="16" /> {{ checkingIn ? "签到中…" : "每日签到 +10" }}</button></div>
      </div>
      <div class="balance-card">
        <div class="balance-glow" />
        <span class="balance-label">可用创作积分</span>
        <div class="balance-number">{{ displayBalance }}<small>积分</small></div>
        <div class="balance-sub"><span>冻结 {{ overview?.account.held ?? 0 }}</span><span v-if="(overview?.account.expiringSoon ?? 0) > 0">7 日内到期 {{ overview?.account.expiringSoon }}</span><span v-else>本月已消耗 {{ overview?.account.lifetimeSpent ?? 0 }}</span></div>
        <div class="balance-membership">
          <span class="membership-mark">✦</span>
          <div><strong>{{ plan?.name || "免费版" }}</strong><small>{{ subscription ? `${formatDate(subscription.expiresAt)} 到期` : "升级会员，解锁更多页数与导出能力" }}</small></div>
          <button @click="activeTab = 'plans'">{{ subscription ? "续费" : "升级" }}</button>
        </div>
        <span class="balance-star star-a">✦</span><span class="balance-star star-b">✧</span>
      </div>
    </section>

    <div class="billing-tabs"><button v-for="tab in tabs" :key="tab.key" :class="{ active: activeTab === tab.key }" @click="setTab(tab.key)">{{ tab.label }}</button></div>

    <div v-if="loading" class="billing-loading"><div class="skeleton" /><div class="skeleton" /></div>

    <template v-else>
      <section v-if="activeTab === 'overview'" class="billing-overview-grid">
        <div class="billing-main-card">
          <div class="section-heading"><div><p class="eyebrow">RECENT ACTIVITY</p><h3>积分明细</h3></div><RouterLink class="section-link" to="/jobs">生成记录 <AppIcon name="chevron-right" :size="14" /></RouterLink></div>
          <div v-if="recentLedger.length" class="ledger-list">
            <div v-for="entry in recentLedger" :key="entry.id" class="ledger-row">
              <span class="ledger-icon" :class="entry.amount > 0 ? 'income' : entry.type"><AppIcon :name="entry.amount > 0 ? 'plus' : entry.type === 'settle' ? 'check' : 'sparkles'" :size="16" /></span>
              <div><strong>{{ ledgerLabel(entry) }}</strong><small>{{ formatDate(entry.createdAt) }} · {{ entry.note || entry.type }}</small></div>
              <span class="ledger-amount" :class="{ positive: entry.amount > 0, muted: entry.type === 'settle' }">{{ ledgerAmount(entry) }}</span>
              <span class="ledger-balance">余 {{ entry.balanceAfter }}</span>
            </div>
          </div>
          <div v-else class="small-empty">还没有积分记录</div>
        </div>
        <aside class="billing-side">
          <div class="billing-quick-card">
            <h3>获取更多积分</h3>
            <p>持续创作需要能量。选择适合你的补充方式。</p>
            <button v-if="freeQuota && !freeQuota.member" :disabled="!freeQuota.canClaim || claimingFreeQuota" @click="claimFreeQuota"><span><strong>{{ freeQuota.canClaim ? "领取每日免费积分" : "今日免费积分已领取" }}</strong><small>{{ freeQuota.canClaim ? `免费账户每日 ${freeQuota.dailyPoints} 积分` : `明日 00:00 后可再次领取` }}</small></span><b>{{ freeQuota.canClaim ? `+${freeQuota.dailyPoints}` : freeQuota.remainingPoints }}</b><AppIcon name="chevron-right" :size="14" /></button>
            <button v-for="item in pointPackages" :key="item.id" @click="openPoints(item)"><span><strong>{{ item.name }}</strong><small>{{ item.points }} 积分</small></span><b>{{ formatMoney(item.price) }}</b><AppIcon name="chevron-right" :size="14" /></button>
          </div>
          <div class="billing-tip-card"><span><AppIcon name="shield" :size="19" /></span><div><strong>积分安全说明</strong><p>所有预扣、退回和消耗都有不可变的账本记录。会员积分按月发放，充值积分有效期更长。</p></div></div>
        </aside>
      </section>

      <section v-else-if="activeTab === 'plans'" class="plans-section">
        <div class="page-heading"><div><p class="eyebrow">MEMBERSHIP</p><h2>选择适合你的创作方式</h2><p>随时升级，会员权益立即生效。不同等级续期会按权益优先级顺延。</p></div><div class="billing-cycle"><button class="active">月付</button><button>年付 · 省 20%</button></div></div>
        <div class="plan-grid">
          <article v-for="item in activePlans" :key="item.id" class="plan-card" :class="{ featured: item.highlight }">
            <div class="plan-card-head"><span class="plan-badge">{{ item.badge || (item.highlight ? "推荐" : item.level === 3 ? "专业" : "进阶") }}</span><h3>{{ item.name }}</h3><p>{{ item.tagline }}</p><div class="plan-price"><strong>{{ item.priceCents ? formatMoney(item.priceCents) : "联系顾问" }}</strong><span>/ {{ item.period }}</span><s v-if="item.originalPriceCents > item.priceCents">{{ formatMoney(item.originalPriceCents) }}</s></div></div>
            <ul><li v-for="benefit in item.benefits" :key="benefit"><AppIcon name="check" :size="14" /> {{ benefit }}</li></ul>
            <button class="plan-action" :class="{ featured: item.highlight }" @click="openPlan(item)">{{ item.priceCents ? (plan?.id === item.id ? "续费这个套餐" : "选择" + item.name) : "咨询教育方案" }}</button>
          </article>
        </div>
        <div class="plan-footnote"><AppIcon name="shield" :size="15" /><span>演示环境使用模拟支付，不会产生真实扣款。生产环境接入微信支付回调验签与对账。</span></div>
      </section>

      <section v-else-if="activeTab === 'orders'" class="billing-main-card">
        <div class="section-heading"><div><p class="eyebrow">ORDERS</p><h3>我的订单</h3></div><button class="secondary-button" @click="activeTab = 'plans'">购买套餐</button></div>
        <div v-if="orders.length" class="data-table-wrap"><table class="data-table"><thead><tr><th>订单</th><th>商品</th><th>金额</th><th>状态</th><th>创建时间</th><th></th></tr></thead><tbody><tr v-for="order in orders" :key="order.id"><td><code>{{ order.id }}</code></td><td>{{ order.productName }}<small v-if="order.status === 'refund_requested'" class="refund-note">退款原因：{{ order.refundRequestReason }}</small><small v-else-if="order.status === 'refunded' && order.refundReason" class="refund-note">{{ order.refundReason }}</small></td><td>{{ formatMoney(order.amountCents) }}</td><td><span class="badge" :class="order.status">{{ orderStatusLabel(order.status) }}</span></td><td>{{ formatDate(order.createdAt) }}</td><td><div class="order-actions"><button v-if="order.status === 'paid'" class="text-button" @click="openInvoice(order.id)">申请发票</button><button v-if="order.status === 'paid'" class="text-button" @click="openRefund(order)">申请退款</button></div></td></tr></tbody></table></div>
        <div v-else class="small-empty">还没有订单</div>
      </section>

      <section v-else-if="activeTab === 'invoices'" class="billing-main-card">
        <div class="section-heading"><div><p class="eyebrow">INVOICES</p><h3>发票</h3></div><button class="secondary-button" :disabled="!paidOrders.length" @click="openInvoice()">申请发票</button></div>
        <div v-if="invoices.length" class="invoice-grid">
          <article v-for="invoice in invoices" :key="invoice.id" class="invoice-card"><span class="invoice-icon"><AppIcon name="file" :size="20" /></span><div><strong>{{ invoice.title }}</strong><small>{{ invoice.taxNumber }} · {{ formatMoney(invoice.amountCents) }}</small><span class="badge" :class="invoice.status === 'issued' ? 'success' : 'pending'">{{ invoiceStatusLabel(invoice.status) }}</span></div><button v-if="invoice.fileUrl" class="secondary-button" @click="downloadInvoice(invoice.fileUrl)">下载</button></article>
        </div>
        <div v-else class="small-empty">还没有发票申请</div>
      </section>



      <section v-else-if="activeTab === 'invite'" class="invite-section">
        <div class="invite-card">
          <p class="eyebrow">SHARE THE STORIES</p>
          <h2>把星页<br />分享给一个朋友</h2>
          <p>好友通过你的邀请码注册成功，你们各得 50 积分。</p>
          <div class="invite-code"><span>{{ invitations?.code }}</span><button @click="copyInvite"><AppIcon name="copy" :size="15" /> 复制链接</button></div>
          <div class="invite-stats"><div><strong>{{ invitations?.total || 0 }}</strong><span>已邀请好友</span></div><div><strong>{{ invitations?.earned || 0 }}</strong><span>累计获得积分</span></div></div>
          <span class="invite-figure">✦</span>
        </div>
        <div class="invite-history">
          <div class="section-heading"><div><p class="eyebrow">INVITATION HISTORY</p><h3>邀请记录</h3></div><span class="muted-label">{{ invitations?.rewardRule }}</span></div>
          <div v-if="invitations?.invitees.length" class="ledger-list"><div v-for="invite in invitations.invitees" :key="invite.id" class="ledger-row"><span class="ledger-icon income"><AppIcon name="user" :size="16" /></span><div><strong>好友已加入星页</strong><small>{{ formatDate(invite.acceptedAt) }}</small></div><span class="ledger-amount positive">+{{ invite.reward }}</span></div></div>
          <div v-else class="small-empty">还没有邀请记录</div>
        </div>
      </section>

      <section v-else class="billing-main-card">
        <div class="section-heading"><div><p class="eyebrow">PRICE CATALOG</p><h3>能力价格</h3></div><span class="muted-label">会员价会实时生效</span></div>
        <div class="price-catalog">
          <div v-for="item in pricing" :key="item.capability"><span>{{ item.name }}</span><strong>{{ item.memberPoints }} <small>/ {{ item.unit }}</small></strong><s v-if="item.points !== item.memberPoints">{{ item.points }}</s></div>
        </div>
        <div class="billing-tip-card"><span><AppIcon name="shield" :size="19" /></span><div><strong>失败自动退回</strong><p>生成或导出任务失败、取消时，预扣积分会自动退回，并在明细中留下可追溯记录。</p></div></div>
      </section>
    </template>

    <AppModal :open="checkoutOpen" title="确认购买" subtitle="CHECKOUT" width="520px" @close="checkoutOpen = false">
      <div class="checkout-product">
        <span class="checkout-icon"><AppIcon name="sparkles" :size="22" /></span>
        <div><strong>{{ checkoutPlan?.name || checkoutPackage?.name }}</strong><p>{{ checkoutPlan ? checkoutPlan.tagline : `${checkoutPackage?.points} 积分到账` }}</p></div>
        <b>{{ formatMoney(checkoutPlan?.priceCents || checkoutPackage?.price || 0) }}</b>
      </div>
      <div class="checkout-detail"><span>支付方式</span><strong>{{ paymentFeatures.mockPayments ? "微信支付 · 演示模式" : "微信支付 · 扫码支付" }}</strong></div>
      <label class="field"><span>优惠券 / 兑换码 <small>可选</small></span><input v-model="checkoutCouponCode" maxlength="24" placeholder="输入兑换码" /></label>
      <div class="checkout-note"><AppIcon name="shield" :size="14" /><span>{{ paymentFeatures.mockPayments ? "演示环境不会创建真实订单扣款。" : "支付结果以微信商户回调验签与金额校验为准。" }}</span></div>
      <template #footer><button class="secondary-button" @click="checkoutOpen = false">取消</button><button class="primary-button" :disabled="paying" @click="pay">{{ paying ? "正在处理…" : paymentFeatures.mockPayments ? "模拟支付" : "生成支付二维码" }}</button></template>
    </AppModal>

    <AppModal :open="Boolean(wechatIntent)" title="微信扫码支付" subtitle="WECHAT PAY" width="420px" @close="closeWeChatIntent">
      <div v-if="wechatIntent" class="wechat-pay-card">
        <strong>{{ wechatIntent.productName }}</strong>
        <span>{{ formatMoney(wechatIntent.amountCents) }}</span>
        <img :src="wechatIntent.qrDataUrl" alt="微信支付二维码" />
        <small>请使用微信扫码支付，完成后页面会自动更新。</small>
        <button class="secondary-button" disabled>等待支付结果…</button>
      </div>
    </AppModal>

    <AppModal :open="invoiceOpen" title="申请发票" subtitle="INVOICE" width="540px" @close="invoiceOpen = false">
      <label class="field"><span>关联订单</span><select v-model="invoiceOrderID"><option v-for="order in paidOrders" :key="order.id" :value="order.id">{{ order.productName }} · {{ formatMoney(order.amountCents) }}</option></select></label>
      <label class="field"><span>发票抬头</span><input v-model="invoiceForm.title" placeholder="个人或企业名称" /></label>
      <label class="field"><span>税号</span><input v-model="invoiceForm.taxNumber" placeholder="企业纳税人识别号" /></label>
      <label class="field"><span>接收邮箱</span><input v-model="invoiceForm.email" placeholder="用于接收电子发票" /></label>
      <template #footer><button class="secondary-button" @click="invoiceOpen = false">取消</button><button class="primary-button" :disabled="creatingInvoice" @click="createInvoice">{{ creatingInvoice ? "提交中…" : "提交申请" }}</button></template>
    </AppModal>
      <AppModal :open="refundOpen" title="申请退款" subtitle="REFUND REQUEST" width="520px" @close="refundOpen = false">
        <div v-if="refundOrder" class="refund-order-summary"><strong>{{ refundOrder.productName }}</strong><small>{{ refundOrder.id }} · {{ formatMoney(refundOrder.amountCents) }}</small></div>
        <label class="field"><span>退款原因</span><textarea v-model="refundReason" rows="4" maxlength="300" placeholder="请说明退款原因，财务会据此审核。" /></label>
        <div class="refund-warning">积分已使用、已开具发票或实体书已生产的订单可能无法直接退款，必要时会转人工处理。</div>
        <template #footer><button class="secondary-button" @click="refundOpen = false">取消</button><button class="primary-button" :disabled="requestingRefund" @click="submitRefundRequest">{{ requestingRefund ? "提交中…" : "提交退款申请" }}</button></template>
      </AppModal>
  </div>
</template>
