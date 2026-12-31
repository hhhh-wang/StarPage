<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, reactive, ref, watch } from 'vue';
import { formatApiError } from '@starpage/api-client';
import SiteDialog from '~/components/SiteDialog.vue';
import SiteIcon from '~/components/SiteIcon.vue';
import { useMembershipPurchase } from '~/composables/useMembershipPurchase';
import { useSiteApi, useSiteAuth } from '~/composables/useSiteApi';
import type { MembershipOrder, Plan, Subscription } from '~/types';
import { editorialDate } from '~/utils/editorial';
import { studioLink } from '~/utils/public-navigation';

type Faq = { id: string; category: string; question: string; answer: string };
type PaymentConfig = {
  features?: { mockPayments?: boolean; wechatPay?: boolean };
  site?: { paymentMethods?: string[]; paymentNotice?: string };
};

const api = useSiteApi();
const auth = useSiteAuth();
const billingLink = studioLink(String(useRuntimeConfig().public.studioBase), '/billing');
const [
  { data: plans, error: plansError, pending: plansLoading, refresh: refreshPlans },
  { data: faqs, error: faqError, pending: faqLoading, refresh: refreshFaqs },
  { data: config, error: configError, pending: configLoading, refresh: refreshConfig },
] = await Promise.all([
  useAsyncData('public-plans', () => api.get<Plan[]>('/api/public/v1/config/plans')),
  useAsyncData('public-faqs', () => api.get<Faq[]>('/api/public/v1/cms/faqs')),
  useAsyncData('membership-config', () => api.get<PaymentConfig>('/api/v1/public/config')),
]);

const subscription = ref<Subscription | null>(null);
const subscriptionLoaded = ref(false);
const accountLoading = ref(false);
const accountError = ref('');
const orders = ref<MembershipOrder[]>([]);
const ordersLoading = ref(false);
const ordersLoaded = ref(false);
const ordersError = ref('');
const selectionBusy = ref(false);
const selectionError = ref('');
const faqQuery = ref('');
let accountVersion = 0;
let orderVersion = 0;
let disposed = false;

const displayPlans = computed(() => (plans.value || []).filter(plan => plan.enabled && plan.id !== 'free' && plan.id !== 'education'));
const activePlan = computed(() => subscription.value?.planName
  || plans.value?.find(plan => plan.id === subscription.value?.planId)?.name
  || subscription.value?.planId);
const visibleFaqs = computed(() => {
  const query = faqQuery.value.trim().toLowerCase();
  return (faqs.value || []).filter(faq => (faq.question + ' ' + faq.answer).toLowerCase().includes(query));
});
const payment = computed(() => {
  const methods = config.value?.site?.paymentMethods || [];
  const method = methods.includes('wechat') ? 'wechat' : methods[0] || '';
  const mock = config.value?.features?.mockPayments === true;
  const wechat = config.value?.features?.wechatPay === true;
  const available = !!method && !configError.value && !configLoading.value && (mock || (method === 'wechat' && wechat));
  return { method, mock, wechat, available };
});

const purchase = reactive(useMembershipPurchase({
  payment: () => payment.value,
  update(value) {
    orders.value = [value, ...orders.value.filter(item => item.id !== value.id)];
  },
  async paid() {
    const ok = await loadAccount();
    void loadOrders();
    if (!ok) throw new Error('权益未刷新');
  },
}));
const purchaseFeedback = computed(() => {
  if (purchase.error) return purchase.error;
  if (purchase.busy && purchase.needsCheck) return '正在查询原订单…';
  if (purchase.intent) return '';
  // 权益可在订单支付完成后单独重试，按最新读取结果更新提示。
  if (purchase.order?.status === 'paid') {
    if (accountLoading.value) return '订单已支付，正在更新会员权益。';
    if (subscriptionLoaded.value && !accountError.value) return '订单已支付，当前权益已刷新。';
  }
  return purchase.message;
});
const showProgress = computed(() => !auth.loadError.value && (
  purchaseFeedback.value || purchase.request || purchase.needsCheck || purchase.order?.status === 'pending'
));
const needsPayment = computed(() => !purchase.order || (purchase.order.status === 'pending' && purchase.order.amountCents > 0));
const orderMembership = computed(() => {
  const order = purchase.order;
  if (order?.kind === 'plan' && order.membership?.schemaVersion === 1) return order.membership;
});
const selectedMonthlyPoints = computed(() => {
  const plan = purchase.chosen;
  if (!plan || purchase.request || purchase.order) return;
  return plan.monthlyPoints ?? (plan.id === 'enjoy' ? 1200 : plan.id === 'omni' ? 3600 : 0);
});

function periodLabel(period: string) {
  return period === '月' ? '1 个月' : period === '年' ? '1 年' : period === '季' ? '1 个季度' : period;
}

async function loadAccount() {
  if (!auth.user.value) return false;
  const version = ++accountVersion;
  const user = auth.user.value.id;
  accountLoading.value = true;
  accountError.value = '';
  try {
    const value = await api.get<{ subscription?: Subscription; account: { balance: number } }>('/api/v1/billing');
    if (disposed || version !== accountVersion || user !== auth.user.value?.id) return false;
    subscription.value = value.subscription || null;
    auth.balance.value = value.account.balance;
    subscriptionLoaded.value = true;
    return true;
  } catch (failure) {
    if (!disposed && version === accountVersion) accountError.value = formatApiError(failure);
    return false;
  } finally {
    if (version === accountVersion) accountLoading.value = false;
  }
}

async function loadOrders() {
  if (!auth.user.value) return;
  const version = ++orderVersion;
  const user = auth.user.value.id;
  const previous = new Set(orders.value);
  ordersLoading.value = true;
  ordersError.value = '';
  try {
    const value = await api.get<MembershipOrder[]>('/api/v1/billing/orders');
    if (disposed || version !== orderVersion || user !== auth.user.value?.id) return;
    // 恢复购买进度和读取列表可能并行完成，保留期间已核对的订单和其余历史记录。
    const updated = orders.value.filter(item => !previous.has(item));
    const updatedIDs = new Set(updated.map(item => item.id));
    orders.value = [...updated, ...value.filter(item => item.kind === 'plan' && !updatedIDs.has(item.id))];
    ordersLoaded.value = true;
  } catch (failure) {
    if (!disposed && version === orderVersion) ordersError.value = formatApiError(failure);
  } finally {
    if (version === orderVersion) ordersLoading.value = false;
  }
}

async function selectPlan(plan: Plan) {
  if (selectionBusy.value || purchase.busy) return;
  selectionBusy.value = true;
  selectionError.value = '';
  try {
    if (plan.priceCents <= 0) {
      selectionError.value = '体验套餐暂未提供在线领取，请在创作台查看当前账号权益。';
      return;
    }
    await purchase.begin(plan);
  } finally {
    selectionBusy.value = false;
  }
}

function money(cents: number) {
  return '¥' + (cents / 100).toFixed(2);
}

const orderStatuses: Record<string, string> = {
  pending: '待支付', paid: '已支付', refunded: '已退款',
  refund_requested: '退款审核中', refund_finance_approved: '退款待复核', closed: '已关闭',
};

watch(() => auth.user.value?.id, () => {
  accountVersion++;
  orderVersion++;
  subscription.value = null;
  subscriptionLoaded.value = false;
  accountLoading.value = false;
  accountError.value = '';
  orders.value = [];
  ordersLoaded.value = false;
  ordersLoading.value = false;
  ordersError.value = '';
  selectionError.value = '';
  if (auth.user.value) {
    void loadAccount();
    void loadOrders();
  }
});

onMounted(async () => {
  await auth.load();
  if (disposed) return;
  if (!accountLoading.value && !subscriptionLoaded.value && !accountError.value) void loadAccount();
  if (!ordersLoading.value && !ordersLoaded.value && !ordersError.value) void loadOrders();
});

onBeforeUnmount(() => {
  disposed = true;
  accountVersion++;
  orderVersion++;
});

useSeoMeta({
  title: '会员与积分 · 星页',
  description: '查看星页会员套餐、周期与权益，核对订单金额后购买，管理当前会员和待支付订单。',
});
</script>

<template>
  <div class="academy-page membership-refresh">
    <header class="member-hero">
      <div class="member-intro">
        <h1>为你的创作，<em>选对套餐</em></h1>
        <p>选好套餐后，先核对订单金额，再确认付款。</p>
      </div>
      <div class="member-voyage" aria-hidden="true"></div>
      <section class="membership-account" aria-labelledby="account-title">
        <h2 id="account-title" class="site-sr-only">当前会员与积分</h2>
        <div v-if="auth.loadError.value" class="site-error" role="alert">
          账号状态读取失败：{{ auth.loadError.value }}
          <button type="button" @click="auth.load()">重试登录状态</button>
        </div>
        <p v-else-if="auth.loading.value || accountLoading" role="status">正在读取权益…</p>
        <div v-else-if="accountError" class="site-error" role="alert">
          会员权益读取失败：{{ accountError }}
          <button type="button" @click="loadAccount">刷新权益</button>
        </div>
        <template v-else-if="auth.user.value && subscriptionLoaded">
          <dl class="account-facts">
            <div><dt>当前会员</dt><dd>{{ subscription ? activePlan : '免费账户' }}</dd></div>
            <div><dt>可用积分</dt><dd>{{ auth.balance.value }}</dd></div>
            <div v-if="subscription"><dt>有效期至</dt><dd>{{ editorialDate(subscription.expiresAt) }}</dd></div>
          </dl>
          <p v-if="subscription?.pendingPlanId" class="site-help">
            待生效套餐：{{ subscription.pendingPlanName || subscription.pendingPlanId }}，计划 {{ editorialDate(subscription.pendingStartsAt) }} 起生效。
          </p>
        </template>
        <p v-else-if="!auth.user.value">登录后查看当前会员、可用积分和购买记录。</p>
        <div class="account-links">
          <a v-if="auth.user.value" href="#membership-orders">会员订单 <SiteIcon name="arrow-right" :size="16" /></a>
          <NuxtLink v-else-if="!auth.loading.value && !auth.loadError.value" class="academy-primary" to="/login?redirect=/membership">
            登录账号 <SiteIcon name="arrow-right" :size="17" />
          </NuxtLink>
          <a :href="billingLink">积分、发票与退款管理 <SiteIcon name="external" :size="16" /></a>
        </div>
      </section>
    </header>

    <div v-if="showProgress" class="membership-progress" :class="{ 'has-error': purchase.error }">
      <div :role="purchase.open ? undefined : purchase.error ? 'alert' : 'status'">
        <strong>购买进度</strong>
        <p>{{ purchaseFeedback || '有一笔购买可继续处理' }}</p>
        <small v-if="purchase.order">{{ purchase.order.productName }} · {{ money(purchase.order.amountCents) }} · {{ purchase.order.id }}</small>
      </div>
      <button type="button" :disabled="purchase.busy" @click="purchase.open = true">查看购买进度</button>
    </div>

    <section class="academy-section" aria-labelledby="offers-title">
      <div class="academy-heading">
        <div>
          <h2 id="offers-title">会员套餐</h2>
          <p>按所示周期购买，到期不自动续费。</p>
        </div>
        <button type="button" :disabled="plansLoading" @click="refreshPlans()">刷新套餐</button>
      </div>
      <div v-if="selectionError" class="site-error" role="alert">{{ selectionError }}</div>
      <div v-if="plansError" class="site-error" role="alert">
        套餐读取失败：{{ plansError.message }}
        <button type="button" @click="refreshPlans()">重新加载</button>
      </div>
      <p v-else-if="plansLoading" class="site-empty" role="status">正在读取套餐和权益…</p>
      <p v-else-if="!displayPlans.length" class="site-empty" role="status">目前没有可展示的套餐。</p>
      <template v-else>
        <div class="membership-offers">
          <article v-for="plan in displayPlans" :id="plan.id" :key="plan.id" class="plan" :class="{ featured: plan.highlight }">
            <div>
              <div class="plan-name">
                <h3>{{ plan.name }}</h3>
                <span v-if="subscription?.planId === plan.id" class="current-plan">当前套餐</span>
                <span v-if="plan.badge" class="academy-tag">{{ plan.badge }}</span>
              </div>
              <p v-if="plan.tagline">{{ plan.tagline }}</p>
            </div>
            <div class="membership-price-row">
              <strong>{{ money(plan.priceCents) }}</strong>
              <span>/ {{ plan.period }}</span>
              <s v-if="plan.priceCents > 0 && plan.originalPriceCents > plan.priceCents">
                <span class="site-sr-only">原价</span>{{ money(plan.originalPriceCents) }}
              </s>
            </div>
            <button v-if="plan.priceCents > 0" type="button" class="academy-primary"
              :disabled="purchase.busy" :aria-disabled="selectionBusy || purchase.busy" @click="selectPlan(plan)">
              {{ subscription?.planId === plan.id ? '续费' : '选择' }}{{ plan.name }}
              <SiteIcon name="arrow-right" :size="18" />
            </button>
            <a v-else class="academy-secondary" :href="billingLink">
              查看账号体验权益 <SiteIcon name="external" :size="16" />
            </a>
            <ul v-if="plan.benefits?.length">
              <li v-for="(benefit, index) in plan.benefits" :key="index">
                <SiteIcon name="check" :size="18" /><span>{{ benefit }}</span>
              </li>
            </ul>
            <p v-else class="no-benefits">暂无权益说明。</p>
          </article>
        </div>

        <details class="plan-comparison">
          <summary>套餐对比 <SiteIcon name="chevron-right" :size="20" /></summary>
          <p class="site-help">具体创作消耗以提交前的积分预估为准。</p>
          <div class="academy-table-wrap" role="region" aria-label="套餐价格、周期和权益对比" tabindex="0">
            <table class="academy-table">
              <thead>
                <tr>
                  <th scope="col">项目</th>
                  <th v-for="plan in displayPlans" :key="plan.id" scope="col">{{ plan.name }}</th>
                </tr>
              </thead>
              <tbody>
                <tr>
                  <th scope="row">价格</th>
                  <td v-for="plan in displayPlans" :key="plan.id">{{ money(plan.priceCents) }}</td>
                </tr>
                <tr>
                  <th scope="row">周期</th>
                  <td v-for="plan in displayPlans" :key="plan.id">{{ plan.period }}</td>
                </tr>
                <tr>
                  <th scope="row">权益</th>
                  <td v-for="plan in displayPlans" :key="plan.id">
                    <ul v-if="plan.benefits?.length">
                      <li v-for="(benefit, index) in plan.benefits" :key="index">{{ benefit }}</li>
                    </ul>
                    <span v-else>暂无权益说明。</span>
                  </td>
                </tr>
              </tbody>
            </table>
          </div>
        </details>
      </template>

      <div class="membership-education">
        <div>
          <h3><SiteIcon name="graduation" :size="24" />学校与机构教育方案</h3>
          <p>按学校需求安排课程、班级、师生账号、作业和配额。</p>
        </div>
        <NuxtLink to="/edu#consult">咨询教育方案 <SiteIcon name="arrow-right" :size="17" /></NuxtLink>
      </div>
    </section>

    <section v-if="auth.user.value" id="membership-orders" class="academy-section" aria-labelledby="orders-title">
      <div class="academy-heading">
        <div>
          <h2 id="orders-title">会员订单</h2>
          <p>付款中断后，可从原订单继续付款。</p>
        </div>
        <button type="button" :disabled="ordersLoading || purchase.busy" @click="loadOrders">
          {{ ordersLoading ? '读取中…' : '刷新订单' }}
        </button>
      </div>
      <div v-if="ordersError" class="site-error" role="alert">会员订单读取失败：{{ ordersError }}</div>
      <div v-if="orders.length" class="membership-orders" :aria-busy="ordersLoading">
        <article v-for="item in orders" :key="item.id">
          <div>
            <strong>{{ item.productName }}</strong>
            <small>{{ editorialDate(item.createdAt, true) }} · 订单号 {{ item.id }}</small>
          </div>
          <strong>{{ money(item.amountCents) }}</strong>
          <span class="order-state" :data-status="item.status">{{ orderStatuses[item.status] || item.status }}</span>
          <button type="button" :disabled="purchase.busy" :class="{ 'academy-primary': item.status === 'pending' }"
            @click="purchase.resume(item)">
            {{ item.status === 'pending' ? '继续付款' : '查看状态' }}
          </button>
        </article>
      </div>
      <p v-else-if="ordersLoading" class="site-empty" role="status">正在读取会员订单…</p>
      <p v-else-if="ordersLoaded && !ordersError" class="site-empty" role="status">还没有会员订单。</p>
    </section>

    <section id="faq" class="academy-section" aria-labelledby="faq-title">
      <div class="academy-heading">
        <h2 id="faq-title">常见问题</h2>
        <label class="faq-search">
          <span class="site-sr-only">搜索问题</span>
          <SiteIcon name="search" :size="18" />
          <input v-model="faqQuery" type="search" placeholder="搜索问题或答案" />
        </label>
      </div>
      <div v-if="faqError" class="site-error" role="alert">
        常见问题读取失败：{{ faqError.message }}
        <button type="button" @click="refreshFaqs()">重新加载问题</button>
      </div>
      <p v-else-if="faqLoading" class="site-empty" role="status">正在读取常见问题…</p>
      <div v-else-if="visibleFaqs.length" class="membership-faqs">
        <details v-for="faq in visibleFaqs" :key="faq.id">
          <summary>{{ faq.question }} <SiteIcon name="chevron-right" :size="18" /></summary>
          <p>{{ faq.answer }}</p>
        </details>
      </div>
      <div v-else class="site-empty" role="status">
        <template v-if="faqs?.length">
          没有匹配的问题，可通过帮助与反馈联系。
          <button type="button" @click="faqQuery = ''">清空搜索</button>
        </template>
        <template v-else>暂无常见问题，可通过帮助与反馈联系。</template>
      </div>
    </section>

    <SiteDialog :open="purchase.open" title="核对会员购买" class="purchase-sheet" wide :busy="purchase.busy" @close="purchase.close()">
      <div class="academy-dialog">
        <h3>{{ purchase.order?.productName || purchase.chosen?.name || '购买记录' }}</h3>
        <p v-if="purchaseFeedback" :class="purchase.error ? 'site-error' : 'purchase-note'"
          :role="purchase.error ? 'alert' : 'status'">{{ purchaseFeedback }}</p>

        <dl v-if="purchase.order" class="membership-receipt">
          <div><dt>订单</dt><dd>{{ purchase.order.id }}</dd></div>
          <div>
            <dt>状态</dt>
            <dd class="order-state" :data-status="purchase.order.status">{{ orderStatuses[purchase.order.status] || purchase.order.status }}</dd>
          </div>
          <div v-if="orderMembership">
            <dt>套餐权益</dt>
            <dd>{{ periodLabel(orderMembership.period) }} · 每月 {{ orderMembership.monthlyPoints }} 积分</dd>
          </div>
          <div v-if="orderMembership?.startsAt && orderMembership.expiresAt">
            <dt>有效期</dt>
            <dd>{{ editorialDate(orderMembership.startsAt) }} 至 {{ editorialDate(orderMembership.expiresAt) }}</dd>
          </div>
          <div><dt>原价</dt><dd>{{ money(purchase.order.originalAmountCents ?? purchase.order.amountCents) }}</dd></div>
          <div><dt>优惠</dt><dd>−{{ money(purchase.order.discountCents ?? 0) }}</dd></div>
          <div class="receipt-total"><dt>实付</dt><dd><strong>{{ money(purchase.order.amountCents) }}</strong></dd></div>
        </dl>
        <template v-else-if="purchase.chosen">
          <p class="purchase-price">
            <span v-if="selectedMonthlyPoints !== undefined">每月 {{ selectedMonthlyPoints }} 积分</span>
            <span v-else>套餐价格</span>
            <strong v-if="purchase.request">待查询确认</strong>
            <strong v-else>{{ money(purchase.chosen.priceCents) }} / {{ purchase.chosen.period }}</strong>
          </p>
          <label>优惠码（选填）
            <input v-model="purchase.coupon" maxlength="24" autocomplete="off" :disabled="purchase.locked" />
          </label>
        </template>

        <p v-if="selectedMonthlyPoints !== undefined || purchase.order?.status === 'pending'" class="site-help">
          积分按生效周期发放。同档续费顺延，降档在当前套餐到期后生效。
        </p>
        <div v-if="needsPayment" class="payment-info">
          <p v-if="configLoading" role="status">正在读取支付方式…</p>
          <div v-else-if="!payment.available" class="site-error" role="alert">
            {{ configError ? '支付配置读取失败。' : '在线付款暂不可用。' }}
            <button type="button" :disabled="purchase.busy" @click="refreshConfig()">刷新支付方式</button>
          </div>
          <p v-else-if="payment.mock">模拟支付不会实际扣款，会更新本站订单和会员权益。</p>
          <p v-else>微信扫码付款</p>
          <p v-if="config?.site?.paymentNotice" class="site-help">{{ config.site.paymentNotice }}</p>
        </div>

        <div v-if="purchase.intent" class="membership-qr">
          <img v-media-src="purchase.intent.qrDataUrl" alt="此会员订单的微信支付二维码" />
          <span>有效期至 {{ editorialDate(purchase.intent.expiresAt, true) }}</span>
          <p role="status">{{ purchase.pollMessage }}</p>
          <button type="button" :disabled="purchase.polling || purchase.busy" @click="purchase.startPolling()">
            {{ purchase.polling ? '查询付款结果中…' : '继续查询付款结果' }}
          </button>
        </div>

        <div class="academy-actions">
          <button v-if="purchase.needsCheck || purchase.intent" type="button" class="academy-primary"
            :disabled="purchase.busy" @click="purchase.inspect()">
            {{ purchase.busy ? '查询中…' : '查询原订单' }}
          </button>
          <button v-else-if="!purchase.order && purchase.chosen" type="button" class="academy-primary"
            :disabled="purchase.busy || !payment.available" @click="purchase.prepare()">
            {{ purchase.busy ? '处理中…' : '生成订单并核对金额' }}
          </button>
          <button v-else-if="purchase.order?.status === 'pending'" type="button" class="academy-primary"
            :disabled="purchase.busy || (!payment.available && purchase.order.amountCents > 0)" @click="purchase.pay()">
            {{ purchase.busy ? '处理中…' : purchase.order.amountCents === 0 ? '确认领取权益' : payment.mock ? '确认模拟支付' : '确认金额，获取付款码' }}
          </button>
          <button v-else-if="purchase.order?.status === 'paid' && accountError" type="button" class="academy-primary"
            :disabled="purchase.busy" @click="loadAccount">刷新权益</button>
          <button type="button" :disabled="purchase.busy" @click="purchase.close()">关闭</button>
        </div>
        <button v-if="!purchase.needsCheck && !purchase.intent" type="button" class="change-plan"
          :disabled="purchase.busy" @click="purchase.chooseAnother()">
          返回选择其他套餐<template v-if="purchase.order">（已创建订单保留）</template>
        </button>
      </div>
    </SiteDialog>
  </div>
</template>

<style src="../assets/css/academy-refresh.css"></style>

<style scoped>
.membership-account { display: grid; justify-items: start; }
.membership-account h2 { margin: 0; font-size: 20px; }
.membership-account strong { font-size: 28px; }
.membership-account > span { font-size: 16px; color: var(--public-violet); }
.membership-account > p { font-size: 14px; margin: 0; }
.membership-account a { font-size: 14px; color: var(--public-violet); }
.membership-progress { display: flex; justify-content: space-between; align-items: center; border: 1px solid #d6c6ed; border-radius: 14px; }
.membership-progress p { font-size: 14px; line-height: 1.8; }
.membership-progress small { font-size: 12px; overflow-wrap: anywhere; }
.membership-offers p { margin: 0; color: var(--public-muted); font-size: 14px; }
.membership-price-row :is(span,s) { font-size: 13px; color: var(--public-muted); }
.membership-education { display: flex; align-items: center; justify-content: space-between; border-radius: 14px; }
.membership-education h3 { margin: 0 0 8px; }
.membership-education p { font-size: 14px; margin: 0; line-height: 1.8; }
.membership-education a { font-size: 15px; color: #27533c; white-space: nowrap; }
.academy-table-wrap { overflow-x: auto; border: 1px solid var(--public-line); border-radius: 14px; }
.academy-table { width: 100%; border-collapse: collapse; font-size: 14px; }
.academy-table th, .academy-table td {
  padding: 20px;
  border-bottom: 1px solid var(--public-line);
  border-right: 1px solid var(--public-line);
  text-align: left;
  vertical-align: top;
}
.academy-table th { font-size: 15px; }
.academy-table ul { margin: 0; padding-left: 18px; line-height: 2; }
.membership-orders { display: grid; overflow: hidden; }
.membership-orders article { align-items: center; flex-wrap: wrap; border-bottom: 1px solid var(--public-line); font-size: 14px; }
.membership-orders article > div { flex: 1; display: grid; }
.membership-orders strong { font-size: 16px; }
.membership-orders small { font-size: 12px; color: var(--public-muted); overflow-wrap: anywhere; }
.membership-faqs { display: grid; }
.membership-faqs summary { font-size: 16px; line-height: 1.8; cursor: pointer; }
.membership-faqs p { font-size: 15px; line-height: 1.9; white-space: pre-wrap; color: var(--public-muted); }
.membership-receipt { display: grid; margin: 0; }
.membership-receipt dd { margin: 0; overflow-wrap: anywhere; }
.membership-receipt dt { color: var(--public-muted); flex-shrink: 0; }
.membership-receipt strong { font-size: 24px; }
.membership-qr { display: grid; gap: 12px; justify-items: center; text-align: center; }
.membership-qr img { width: min(280px,100%); }
.membership-qr span { font-size: 12px; color: var(--public-muted); }

.membership-refresh {
  --panel-space: clamp(18px, 2.2vw, 30px);
  width: min(var(--public-max), calc(100% - 2 * var(--public-gutter)));
  padding-block: clamp(20px, 2.4vw, 34px) 72px;
  overflow-wrap: anywhere;
}
.membership-refresh :is(button, input, .academy-primary, .academy-secondary) {
  min-width: 0;
  max-width: 100%;
  border-radius: var(--sp-field-radius);
}
.membership-refresh :is(a, button, summary) { font-weight: 600; }
.membership-refresh svg { flex: none; }
.membership-refresh button:enabled:hover, .academy-secondary:hover {
  color: var(--public-violet);
  border-color: var(--public-violet);
}
.membership-refresh .academy-primary:is(a, :enabled):hover {
  background: var(--sp-accent-active);
  border-color: var(--sp-accent-active);
  color: white;
}
.membership-refresh .site-empty { padding-block: 32px; margin: 0; }
.membership-refresh .site-error { margin: 0; padding: 14px 16px; }
.academy-heading { gap: 10px 18px; margin-bottom: 18px; align-items: center; }
.academy-heading > div { display: flex; flex-wrap: wrap; align-items: baseline; gap: 2px 18px; }
.academy-heading h2 { font-size: clamp(22px, 2vw, 26px); }
.academy-heading p:not(.public-eyebrow) { margin: 0; }
.academy-heading button { padding: 8px 14px; background: var(--public-surface); }

.member-hero {
  --inset: clamp(22px, 3vw, 42px);
  display: grid;
  grid-template-columns: minmax(0, 1fr) min(36%, 404px);
  min-height: clamp(216px, 23vw, 270px);
  border-radius: 20px;
  border: 1px solid var(--public-line);
  background: var(--public-cream);
}
.member-voyage {
  grid-area: 1 / 2 / 3;
  border-radius: 0 19px 19px 0;
  background: var(--public-sky) url("@starpage/ui/art/voyage.webp") center 60% / cover no-repeat;
}
.member-intro {
  align-self: end;
  padding: var(--panel-space) var(--inset) 18px;
}
.member-intro h1 { margin: 0; font-size: clamp(30px, 3.25vw, 46px); line-height: 1.35; }
.member-intro em { color: var(--public-violet); font-style: normal; }
.member-intro p { margin: 10px 0 0; color: var(--public-ink-soft); }
.membership-account {
  align-self: start;
  gap: 10px;
  margin-inline: var(--inset);
  padding: 16px 0 var(--panel-space);
  border: 0;
  border-top: 1px dashed var(--public-line-strong);
  border-radius: 0;
  background: transparent;
}
.account-facts, .account-links { display: flex; flex-wrap: wrap; align-items: center; gap: 8px 22px; margin: 0; }
.account-facts { gap: 10px clamp(18px, 3.4vw, 54px); }
.account-facts dt { font-size: 13px; color: var(--public-muted); }
.account-facts dd { margin: 0; font-size: 19px; font-weight: 700; }
.account-facts div:nth-child(2) dd { color: var(--public-violet); }
.account-links a, .membership-education a, .academy-secondary {
  display: inline-flex;
  align-items: center;
  gap: 7px;
  min-height: 44px;
}
.account-links .academy-primary { padding-block: 8px; color: white; }
.account-links a:not(.academy-primary):hover, .membership-education a:hover { text-decoration: underline; text-underline-offset: 4px; }
.membership-progress {
  flex-wrap: wrap;
  gap: 10px 20px;
  margin-top: 18px;
  padding: 16px var(--panel-space);
  border-color: var(--sp-line-strong);
  background: var(--public-violet-soft);
}
.membership-progress.has-error { border-color: var(--public-coral); background: var(--public-coral-soft); }
.membership-progress p { margin: 2px 0; }
.membership-progress small { color: var(--public-ink-soft); }

.membership-offers {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(min(100%, max(205px, 30%)), 1fr));
  gap: 16px clamp(12px, 1.6vw, 22px);
}
.membership-offers .plan {
  display: grid;
  grid-row: span 4;
  gap: 14px;
  border: 1px solid var(--public-line);
  grid-template-rows: subgrid;
  min-width: 0;
  padding: var(--panel-space);
  background: var(--public-surface);
  border-radius: var(--sp-panel-radius);
  scroll-margin-top: 14px;
}
.membership-offers .plan.featured {
  background: var(--public-violet-soft);
  border: 1px solid var(--public-violet);
  box-shadow: inset 0 0 0 1px var(--public-violet), var(--sp-shadow);
}
.plan:target { outline: 3px solid var(--sp-sun); outline-offset: 3px; }
.plan-name { display: flex; align-items: center; flex-wrap: wrap; gap: 6px 12px; margin-bottom: 4px; }
.plan-name h3 { margin: 0; line-height: 1.6; font-size: clamp(20px, 1.8vw, 24px); }
.plan-name span, .order-state {
  padding: 3px 9px;
  border-radius: 9px;
  background: var(--public-coral-soft);
  color: color-mix(in srgb, var(--public-coral) 85%, var(--public-ink));
  font-size: 12px;
  font-weight: 600;
}
.featured .academy-tag { background: var(--sp-sun); color: var(--public-ink); }
.plan-name .current-plan, .order-state[data-status="paid"] { background: var(--public-forest-soft); color: var(--public-forest); }
.membership-price-row { display: flex; flex-wrap: wrap; align-items: baseline; margin: 0; gap: 4px 9px; }
.membership-price-row strong { font-size: clamp(29px, 3.1vw, 42px); line-height: 1.25; }
.membership-price-row strong::first-letter { font-size: .72em; }
.membership-price-row span { font-size: 15px; }
.featured .membership-price-row strong { color: var(--public-violet); }
.plan :is(.academy-primary, .academy-secondary) { margin: 0; padding: 10px; font-size: 15px; }
.plan:not(.featured) .academy-primary { color: var(--public-violet); border-color: var(--public-violet); background: white; }
.plan ul { display: grid; padding: 0; list-style: none; }
.plan ul, .plan .no-benefits {
  align-content: start;
  gap: 9px;
  margin: 0;
  padding-top: 16px;
  border-top: 1px dashed var(--public-line-strong);
}
.plan li { display: flex; align-items: flex-start; gap: 8px; font-size: 14px; line-height: 1.8; color: var(--public-ink-soft); }
.plan li svg { flex-shrink: 0; margin-top: 4px; color: var(--public-violet); }

.membership-refresh summary {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 16px;
  min-height: 48px;
  list-style: none;
  cursor: pointer;
}
.membership-refresh summary::-webkit-details-marker { display: none; }
.membership-refresh summary:hover, details[open] > summary { color: var(--public-violet); }
details[open] > summary svg { transform: rotate(90deg); }
.plan-comparison { margin-top: 12px; }
.plan-comparison summary { font-size: 17px; }
.plan-comparison p { margin: 0 0 12px; }
.academy-table-wrap { background: var(--public-surface); }
.academy-table-wrap:focus-visible { outline: 3px solid var(--public-violet); outline-offset: 3px; }
.academy-table { min-width: 0; }
.academy-table :is(th, td) { padding: 12px 16px; min-width: 164px; }
.academy-table th { background: var(--public-cream); }
.academy-table th:first-child { position: sticky; left: 0; min-width: 68px; width: 1%; }
.membership-education {
  flex-wrap: wrap;
  gap: 8px 20px;
  margin-top: 18px;
  padding: 18px var(--panel-space);
  background: var(--public-gold-soft);
  border: 0;
}
.membership-education h3 { display: flex; align-items: center; gap: 8px; margin-bottom: 3px; font-size: 18px; }
.membership-education :is(svg, a) { color: var(--public-ink); }
.membership-education p { color: var(--public-ink-soft); }

.membership-orders, .membership-faqs {
  gap: 0;
  border: 1px solid var(--public-line);
  border-radius: var(--sp-panel-radius);
  background: var(--public-surface);
}
.membership-orders article {
  display: grid;
  grid-template-columns: minmax(0, 1fr) minmax(95px, auto) 96px auto;
  gap: 12px;
  padding: 16px var(--panel-space);
}
.membership-orders article > div { min-width: 0; gap: 2px; }
.membership-orders article:last-child, .membership-faqs details:last-child { border-bottom: 0; }
.order-state { justify-self: center; }
.order-state:not([data-status="pending"], [data-status="paid"]) { color: var(--public-muted); background: var(--sp-canvas); }
.academy-heading .faq-search { position: relative; width: min(100%, 300px); }
.faq-search svg { position: absolute; top: 50%; left: 14px; transform: translateY(-50%); }
.faq-search input { width: 100%; padding-left: 42px; }
.membership-faqs details {
  padding: 7px 0;
  margin-inline: var(--panel-space);
  border: 0;
  border-bottom: 1px solid var(--public-line);
  border-radius: 0;
  background: transparent;
}
.membership-faqs p { margin: 2px 0 14px; }

.purchase-sheet { width: min(540px, calc(100% - 32px)); background: var(--public-surface); }
.purchase-sheet :deep(.site-dialog-inner) { padding: clamp(16px, 4vw, 26px); }
.purchase-sheet :deep(header button) { flex: none; padding: 0; }
.academy-dialog { grid-template-columns: minmax(0, 1fr); gap: 14px; padding-top: 16px; }
.academy-dialog h3 { font-size: 19px; }
.academy-dialog p { margin: 0; }
.purchase-note { padding: 10px 14px; border-radius: var(--sp-field-radius); background: var(--public-violet-soft); }
.purchase-price, .membership-receipt {
  padding: 14px 16px;
  border-radius: 14px;
  background: var(--public-cream);
}
.purchase-price, .membership-receipt > div { display: flex; align-items: center; justify-content: space-between; gap: 10px; }
.purchase-price { flex-wrap: wrap; }
.purchase-price strong { color: var(--public-violet); font-size: 20px; }
.membership-receipt { gap: 8px; }
.membership-receipt dd { text-align: right; }
.receipt-total { margin-top: 2px; padding-top: 8px; border-top: 1px dashed var(--public-line-strong); }
.receipt-total strong { color: var(--public-violet); line-height: 1.4; }
.payment-info { color: var(--public-ink-soft); }
.academy-actions { margin: 4px 0 0; gap: 10px; }
.academy-actions .academy-primary { flex: 1 1 170px; }
.academy-dialog .change-plan { justify-self: center; padding: 6px; border: 0; background: transparent; color: var(--public-muted); font-size: 13px; }

@media (max-width: 760px) {
  .member-hero { grid-template-columns: minmax(0, 1fr) 43%; --inset: 16px; }
  .member-intro { align-self: center; padding: 16px var(--inset); }
  .member-intro h1 { font-size: clamp(22px, 5.9vw, 30px); }
  .member-intro em { display: block; }
  .member-intro p { font-size: 13px; }
  .member-voyage { grid-area: 1 / 2; border-radius: 0 19px 0 0; }
  .membership-account { grid-column: 1 / -1; margin: 0; padding: 14px var(--inset); }
  .account-links { gap: 4px 14px; }
  .account-links .academy-primary { padding-inline: 14px; }
  .account-facts dd { font-size: 16px; }
  .academy-heading > div { flex: 1; min-width: 150px; }
  .academy-heading p:not(.public-eyebrow) { font-size: 13px; }
  .academy-heading button { padding-inline: 11px; }
  .membership-orders article { grid-template-columns: minmax(0, 1fr) auto; }
  .membership-orders .order-state { grid-area: 1 / 2; justify-self: end; }
  .membership-faqs summary { font-size: 15px; }
}
@media (max-width: 500px) {
  .member-intro h1 { font-size: clamp(20px, 6vw, 26px); }
  .academy-heading .faq-search { width: 100%; }
  .membership-offers { grid-template-columns: minmax(0, 1fr); }
  .membership-progress button { width: 100%; }
  .academy-actions button { padding-inline: 10px; }
}
@media (prefers-reduced-motion: no-preference) {
  summary svg { transition: transform .16s ease; }
}
</style>
