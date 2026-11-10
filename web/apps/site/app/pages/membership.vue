<script setup lang="ts">
import SiteIcon from "~/components/SiteIcon.vue";
import { useSiteApi, useSiteAuth } from "~/composables/useSiteApi";
import type { Plan, Subscription } from "~/types";

const api = useSiteApi();
const auth = useSiteAuth();
const toast = useSiteToast();
const purchasing = ref("");
const openFaq = ref(0);
const wechatIntent = ref<{ orderId: string; qrDataUrl: string; planName: string; amountCents: number } | null>(null);
let paymentPollToken = 0;

const [{ data: plans }, { data: faqs }, { data: subscription, refresh: refreshSubscription }, { data: publicConfig }] = await Promise.all([
  useAsyncData("public-plans", () => api.get<Plan[]>("/api/public/v1/config/plans")),
  useAsyncData("public-faqs", () => api.get<Array<{ id: string; category: string; question: string; answer: string }>>("/api/public/v1/cms/faqs")),
  useAsyncData("membership-subscription", () =>
    auth.load().then(() => auth.user.value ? api.get<Subscription | null>("/api/v1/billing/subscription").catch(() => null) : null),
  ),
  useAsyncData("membership-public-config", () =>
    api.get<{ features?: { mockPayments?: boolean; wechatPay?: boolean }; site: { paymentMethods?: string[]; paymentNotice?: string } }>("/api/v1/public/config").catch(() => null),
  ),
]);

const activePlan = computed(() => plans.value?.find((plan) => plan.id === subscription.value?.planId) || null);
const pendingPlan = computed(() => plans.value?.find((plan) => plan.id === subscription.value?.pendingPlanId) || null);
const displayPlans = computed(() => (plans.value ?? []).filter((plan) => plan.id !== "free" && plan.id !== "education"));
const paymentMethod = computed(() => publicConfig.value?.site.paymentMethods?.[0] ?? "");
const paymentLabel = computed(() => paymentMethod.value === "alipay" ? "支付宝" : paymentMethod.value === "wechat" ? "微信支付" : "暂未开放");
const paymentNotice = computed(() => publicConfig.value?.site.paymentNotice ?? "");
const mockPayments = computed(() => publicConfig.value?.features?.mockPayments !== false);
const wechatPay = computed(() => publicConfig.value?.features?.wechatPay === true);
const comparison = [
  { feature: "创作积分", experience: "300", enjoy: "1,200 / 月", omni: "3,600 / 月" },
  { feature: "单本页数", experience: "30 页", enjoy: "80 页", omni: "200 页" },
  { feature: "AI 模型", experience: "标准", enjoy: "高级", omni: "全部模型" },
  { feature: "角色一致性", experience: "—", enjoy: "基础", omni: "完整策略" },
  { feature: "音色与 BGM", experience: "标准音色", enjoy: "完整曲库", omni: "专属声音" },
  { feature: "PDF / PNG", experience: "✓", enjoy: "✓", omni: "✓" },
  { feature: "PPT / 剪映", experience: "—", enjoy: "PPT", omni: "全部" },
  { feature: "商业授权", experience: "—", enjoy: "✓", omni: "✓" },
];

async function purchase(plan: Plan) {
  if (plan.priceCents === 0) {
    if (!await requireSiteAuth("/membership")) return;
    toast.info("体验版由新用户任务发放，当前演示账号可直接使用创作权益。");
    return;
  }
  if (!await requireSiteAuth("/membership")) return;
  if (!paymentMethod.value) {
    toast.error("当前暂未开放在线支付，请稍后再试");
    return;
  }
  purchasing.value = plan.id;
  try {
    const order = await api.post<{ id: string }>("/api/v1/billing/orders", { kind: "plan", productId: plan.id, paymentMethod: paymentMethod.value });
    if (!mockPayments.value && wechatPay.value && paymentMethod.value === "wechat") {
      const intent = await api.post<{ orderId: string; qrDataUrl: string }>(`/api/v1/billing/orders/${order.id}/wechat-native`);
      wechatIntent.value = { orderId: order.id, qrDataUrl: intent.qrDataUrl, planName: plan.name, amountCents: plan.priceCents };
      const paid = await waitForWeChatPayment(order.id);
      if (!paid) {
        if (wechatIntent.value) toast.info("尚未检测到支付完成，可稍后在订单中查看");
        purchasing.value = "";
        return;
      }
      wechatIntent.value = null;
    } else {
      await api.post(`/api/v1/billing/orders/${order.id}/pay`);
    }
    await refreshSubscription();
    if (activePlan.value?.id === plan.id) toast.success(`${plan.name}已生效，权益已立即更新`);
    else toast.success(`${plan.name}已加入续期队列，当前会员到期后自动生效`);
  } catch (error) {
    toast.error(error && typeof error === "object" && "message" in error ? String(error.message) : "购买失败，请稍后再试");
  } finally {
    purchasing.value = "";
  }
}

async function waitForWeChatPayment(orderID: string) {
  const token = ++paymentPollToken;
  for (let attempt = 0; attempt < 90; attempt++) {
    await new Promise((resolve) => window.setTimeout(resolve, 2000));
    if (token !== paymentPollToken || !wechatIntent.value) return false;
    try {
      const order = await api.get<{ status: string }>(`/api/v1/billing/orders/${orderID}`);
      if (order.status === "paid") return true;
      if (order.status === "closed" || order.status === "refunded") return false;
    } catch {
      // Keep polling through transient network failures while the signed callback settles.
    }
  }
  return false;
}

function closeWeChatIntent() {
  paymentPollToken++;
  wechatIntent.value = null;
  purchasing.value = "";
  toast.info("支付窗口已关闭，可稍后在订单中查看状态");
}

useSeoMeta({
  title: "会员与积分 · 星页 StarPage",
  description: "选择适合你的星页会员套餐，解锁更多页数、模型、音色、动画与无水印导出权益。",
});
</script>

<template>
  <div class="membership-page">
    <section class="membership-hero">
      <div><p class="public-eyebrow">MEMBERSHIP</p><h1>让创作，不被<br /><em>页数和想象力限制</em></h1><p>更多空间、更丰富的模型、更完整的声音和更自由的导出。选择与你创作节奏相配的权益。</p></div>
      <div class="membership-badge-art"><span class="member-star">✦</span><div class="member-card member-card-back" /><div class="member-card member-card-front"><span>StarPage</span><strong>CREATOR<br />MEMBERSHIP</strong><small>让故事被看见</small><i>✦</i></div><span class="member-orbit">✧</span></div>
    </section>
    <section class="public-content membership-plans-wrap">
      <div class="membership-period"><button class="active">按月订阅</button><button disabled>按年订阅 · 即将开放</button><span>随时取消自动续费</span></div>
      <p v-if="paymentNotice" class="membership-payment-note">{{ paymentNotice }} · 当前支付方式：{{ paymentLabel }}</p>
      <div v-if="activePlan" class="membership-current">
        <span>当前会员</span>
        <strong>{{ activePlan.name }}</strong>
        <small>有效期至 {{ new Date(subscription!.expiresAt).toLocaleDateString("zh-CN") }}</small>
        <small v-if="pendingPlan">到期后自动切换为 {{ pendingPlan.name }}</small>
      </div>
      <div class="membership-plan-grid">
        <article v-for="plan in displayPlans" :id="plan.id" :key="plan.id" class="membership-plan-card" :class="{ featured: plan.highlight }">
          <div class="membership-plan-head"><div class="membership-plan-badge">{{ plan.badge || (plan.highlight ? "推荐" : plan.id === "omni" ? "专业创作" : "入门体验") }}</div><h2>{{ plan.name }}</h2><p>{{ plan.tagline }}</p></div>
          <div class="membership-price"><strong>{{ plan.priceCents ? `¥${plan.priceCents / 100}` : "免费体验" }}</strong><span v-if="plan.priceCents">/ {{ plan.period }}</span><s v-if="plan.originalPriceCents > plan.priceCents">¥{{ plan.originalPriceCents / 100 }}</s></div>
          <ul><li v-for="benefit in plan.benefits" :key="benefit"><SiteIcon name="check" :size="15" /> {{ benefit }}</li></ul>
          <button :class="plan.highlight ? 'membership-cta featured' : 'membership-cta'" :disabled="purchasing === plan.id" @click="purchase(plan)">{{ purchasing === plan.id ? "正在开通…" : plan.priceCents ? `选择${plan.name}` : "了解体验版" }} <SiteIcon name="arrow-right" :size="16" /></button>
        </article>
      </div>
      <div class="education-plan-banner"><div><span class="education-plan-icon"><SiteIcon name="graduation" :size="23" /></span><div><h3>学校与机构教育版</h3><p>独立空间、教师与学生账号、课程作业、积分配额、学情看板与未成年人保护。</p></div></div><NuxtLink to="/edu">获取教育方案 <SiteIcon name="arrow-right" :size="15" /></NuxtLink></div>
    </section>
    <section class="public-content comparison-section">
      <div class="public-section-head"><div><p class="public-eyebrow">WHAT'S INCLUDED</p><h2>权益对比</h2></div><span>所有付费套餐均包含内容审核与 AIGC 标识。</span></div>
      <div class="comparison-table-wrap"><table class="comparison-table"><thead><tr><th>权益</th><th>体验版</th><th class="featured-column">畅享版</th><th>全能版</th></tr></thead><tbody><tr v-for="row in comparison" :key="row.feature"><td>{{ row.feature }}</td><td>{{ row.experience }}</td><td class="featured-column">{{ row.enjoy }}</td><td>{{ row.omni }}</td></tr></tbody></table></div>
    </section>
    <section id="faq" class="public-content faq-section">
      <div class="faq-intro"><p class="public-eyebrow">QUESTIONS</p><h2>关于会员，<br />你可能还想知道</h2><p>如果没有找到答案，可以通过右下角联系小助手。</p></div>
      <div class="faq-list"><button v-for="(faq, index) in faqs" :key="faq.id" :class="{ open: openFaq === index }" @click="openFaq = openFaq === index ? -1 : index"><span><strong>{{ faq.question }}</strong><SiteIcon :name="openFaq === index ? 'close' : 'plus'" :size="17" /></span><p v-if="openFaq === index">{{ faq.answer }}</p></button></div>
    </section>
    <section class="membership-bottom-cta"><span class="bottom-star">✦</span><div><h2>让下一本绘本，<br />拥有它需要的空间。</h2><p>会员权益会立即生效，未使用的付费时长按规则顺延。</p></div><a class="public-primary-cta light" href="http://localhost:5180/billing">管理中心与积分 <SiteIcon name="arrow-right" :size="17" /></a></section>
    <Teleport to="body">
      <div v-if="wechatIntent" class="membership-pay-overlay" @click.self="closeWeChatIntent">
        <section class="membership-pay-dialog" role="dialog" aria-modal="true">
          <button class="membership-pay-close" aria-label="关闭支付窗口" @click="closeWeChatIntent"><SiteIcon name="close" :size="18" /></button>
          <p class="public-eyebrow">WECHAT PAY</p>
          <h2>微信扫码支付</h2>
          <p>{{ wechatIntent.planName }} · ¥{{ (wechatIntent.amountCents / 100).toFixed(2) }}</p>
          <img :src="wechatIntent.qrDataUrl" alt="微信支付二维码" />
          <small>请使用微信扫描二维码，支付完成后页面会自动更新。</small>
          <button class="membership-pay-status" disabled>等待支付结果…</button>
        </section>
      </div>
    </Teleport>
  </div>
</template>
