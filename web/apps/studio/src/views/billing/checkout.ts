import { computed, onBeforeUnmount, onMounted, ref, watch } from "vue";
import { ApiError, createRequestKey, formatApiError } from "@starpage/api-client";
import { api } from "../../lib/api";
import type { Order } from "../../types";

export type Purchase = { kind: "plan" | "points" | "physical_book"; productId: string; name: string; amountCents: number; description: string };
type PurchaseRequest = { kind: "plan" | "points"; productId: string; paymentMethod: string; couponCode: string; idempotencyKey: string };
export type PaymentOptions = { available: boolean; mockPayments: boolean; wechatPay: boolean; method: string };
type Intent = { orderId: string; qrDataUrl: string; expiresAt: string };

export function useBillingCheckout(options: {
  userID: () => string | undefined;
  payment: () => PaymentOptions;
  onOrder: (order: Order) => void;
  onPaid: (order: Order) => Promise<void>;
}) {
  const open = ref(false);
  const purchase = ref<Purchase | null>(null);
  const order = ref<Order | null>(null);
  const request = ref<PurchaseRequest | null>(null);
  const restoredOrderID = ref("");
  const coupon = ref("");
  const error = ref("");
  const notice = ref("");
  const preparing = ref(false);
  const paying = ref(false);
  const inspecting = ref(false);
  const needsCheck = ref(false);
  const intent = ref<Intent | null>(null);
  const pollMessage = ref("");
  const polling = ref(false);
  const busy = computed(() => preparing.value || paying.value || inspecting.value);
  const locked = computed(() => busy.value || request.value !== null || order.value !== null);
  let disposed = false;
  let accountVersion = 0;
  let timer: number | undefined;
  let requestTimer: number | undefined;
  let controller: AbortController | undefined;
  let pollVersion = 0;
  let paidOrderID = "";
  function currentScope() { const version = accountVersion, userID = options.userID(); return () => !disposed && version === accountVersion && options.userID() === userID; }

  function storageKey() { return options.userID() ? `starpage.checkout.${options.userID()}` : ""; }
  function persist() {
    const key = storageKey();
    if (!key) return;
    try {
      if (request.value || order.value?.status === "pending") sessionStorage.setItem(key, JSON.stringify({ request: request.value, orderID: order.value?.id }));
      else sessionStorage.removeItem(key);
    } catch { notice.value = "当前浏览器无法保存购买进度；离开页面后请到订单列表查询。"; }
  }

  function remember(value: Order) {
    order.value = value;
    options.onOrder(value);
    purchase.value = { kind: value.kind === "plan" ? "plan" : value.kind === "physical_book" ? "physical_book" : "points", productId: value.productId, name: value.productName, amountCents: value.amountCents, description: value.kind === "physical_book" ? "实体书订单，原作品、收货和物流信息可在作品页查询。" : value.points ? `${value.points} 积分` : "会员订单" };
    restoredOrderID.value = value.id;
    persist();
  }

  function stopPolling() {
    pollVersion++;
    if (timer !== undefined) window.clearTimeout(timer);
    timer = undefined;
    if (requestTimer !== undefined) window.clearTimeout(requestTimer);
    requestTimer = undefined;
    controller?.abort();
    controller = undefined;
    polling.value = false;
  }

  async function confirmPaid(value: Order) {
    const current = currentScope();
    stopPolling();
    remember(value);
    intent.value = null;
    needsCheck.value = false;
    request.value = null;
    error.value = "";
    notice.value = `订单已支付，实付 ${money(value.amountCents)}。`;
    persist();
    if (paidOrderID === value.id) return;
    paidOrderID = value.id;
    try { await options.onPaid(value); }
    catch { if (current()) notice.value = "订单已支付，账户刷新暂未完成，请稍后刷新积分概览。"; }
  }

  function begin(value: Purchase) {
    if (busy.value || disposed) return;
    if (needsCheck.value || order.value?.status === "pending" || request.value) { open.value = true; return; }
    chooseAnother();
    purchase.value = { ...value };
    open.value = true;
  }

  function chooseAnother() {
    if (busy.value || needsCheck.value) return;
    stopPolling();
    intent.value = null;
    order.value = null;
    restoredOrderID.value = "";
    request.value = null;
    purchase.value = null;
    coupon.value = "";
    error.value = "";
    notice.value = "";
    open.value = false;
    persist();
  }

  async function prepare() {
    if (busy.value || order.value || needsCheck.value || !purchase.value || disposed) return;
    if (purchase.value.kind === "physical_book") { error.value = "请通过作品页生成实体书订单，再查询原订单付款。"; return; }
    const payment = options.payment();
    const current = currentScope();
    if (!payment.available) { error.value = "支付方式暂不可用，请先刷新支付配置。"; return; }
    try { request.value ??= { kind: purchase.value.kind, productId: purchase.value.productId, paymentMethod: payment.method, couponCode: coupon.value.trim(), idempotencyKey: createRequestKey() }; }
    catch (failure) { error.value = formatApiError(failure); return; }
    persist();
    preparing.value = true;
    error.value = "";
    notice.value = "";
    try {
      const result = await api.post<Order>("/api/v1/billing/orders", { ...request.value });
      if (!current()) return;
      remember(result);
      if (result.status === "paid") await confirmPaid(result);
      else notice.value = "订单已生成，请核对实付金额后确认支付。";
    } catch (failure) {
      if (!current()) return;
      const rejected = failure instanceof ApiError && failure.status >= 400 && failure.status < 500 && !failure.commitUnconfirmed;
      if (rejected) { request.value = null; persist(); error.value = formatApiError(failure); }
      else { needsCheck.value = true; error.value = "订单创建结果暂未确认，购买信息已保留。请先查询原订单，避免重复下单。"; }
    } finally { if (current()) preparing.value = false; }
  }

  async function inspect() {
    if (busy.value || disposed || (!order.value && !request.value && !restoredOrderID.value)) return;
    stopPolling();
    inspecting.value = true;
    const current = currentScope();
    error.value = "";
    try {
      const knownID = order.value?.id || restoredOrderID.value;
      const result = knownID
        ? await api.get<Order>(`/api/v1/billing/orders/${encodeURIComponent(knownID)}`)
        : (await api.get<Order[]>("/api/v1/billing/orders")).find((item) => item.idempotencyKey === request.value?.idempotencyKey);
      if (!current()) return;
      needsCheck.value = false;
      if (!result) { notice.value = "尚未找到原订单，可以使用保留的购买信息重新提交；会继续沿用同一请求标识。"; return; }
      remember(result);
      if (result.status === "paid") await confirmPaid(result);
      else { notice.value = result.status === "pending" ? "订单仍待支付，可以继续使用这张订单付款。" : "订单状态已更新，请在订单列表查看。"; if (result.status !== "pending") { intent.value = null; request.value = null; persist(); } }
    } catch (failure) { if (current()) { needsCheck.value = true; error.value = `查询失败：${formatApiError(failure)}`; } }
    finally { if (current()) inspecting.value = false; }
  }

  async function resume(value: Order) {
    if (busy.value || disposed) return;
    if (needsCheck.value && order.value?.id !== value.id) { open.value = true; return; }
    stopPolling();
    intent.value = null;
    request.value = null;
    purchase.value = null;
    remember(value);
    open.value = true;
    error.value = "";
    notice.value = "";
    needsCheck.value = true;
    await inspect();
  }

  async function pay() {
    if (busy.value || needsCheck.value || order.value?.status !== "pending" || disposed) return;
    const payment = options.payment();
    const snapshot = order.value;
    const current = currentScope();
    if (!Number.isSafeInteger(snapshot.amountCents) || snapshot.amountCents < 0) { error.value = "订单金额无法准确核对，请重新查询原订单。"; return; }
    if (!payment.available && snapshot.amountCents > 0) { error.value = "支付方式暂不可用，请先刷新支付配置。"; return; }
    if (snapshot.amountCents > 0 && !payment.mockPayments && (!payment.wechatPay || snapshot.paymentMethod !== "wechat")) { error.value = "此订单的支付方式当前不可用。"; return; }
    stopPolling();
    intent.value = null;
    paying.value = true;
    error.value = "";
    notice.value = "";
    try {
      if (snapshot.amountCents === 0 || payment.mockPayments) {
        const result = await api.post<Order>(`/api/v1/billing/orders/${encodeURIComponent(snapshot.id)}/pay`);
        if (!current()) return;
        if (result.id !== snapshot.id || result.status !== "paid") throw new Error("支付状态未确认");
        await confirmPaid(result);
      } else {
        const result = await api.post<Intent>(`/api/v1/billing/orders/${encodeURIComponent(snapshot.id)}/wechat-native`);
        if (!current()) return;
        if (result.orderId !== snapshot.id || !result.qrDataUrl?.startsWith("data:image/png;base64,") || !Number.isFinite(Date.parse(result.expiresAt))) throw new Error("支付二维码返回不完整，请查询订单状态后重试。");
        intent.value = result;
        open.value = false;
        startPolling();
      }
    } catch (failure) {
      if (!current()) return;
      needsCheck.value = true;
      error.value = `付款尚未确认：${formatApiError(failure)}。请查询这张订单后再继续付款。`;
    } finally { if (current()) paying.value = false; }
  }

  function startPolling() {
    stopPolling();
    if (!intent.value || disposed || inspecting.value) return;
    if (document.visibilityState === "hidden") { pollMessage.value = "页面不可见，返回后继续查询付款结果。"; return; }
    const version = pollVersion;
    const current = currentScope();
    const observed = { ...intent.value };
    let attempts = 0;
    let failures = 0;
    polling.value = true;
    pollMessage.value = "等待支付结果，请使用微信扫码。";
    const tick = async () => {
      if (!current() || version !== pollVersion) return;
      if (Date.parse(observed.expiresAt) <= Date.now()) { stopPolling(); pollMessage.value = "二维码已过期，请查询订单后重新获取二维码。"; return; }
      controller = new AbortController();
      const pendingController = controller;
      requestTimer = window.setTimeout(() => pendingController.abort(), 12000);
      try {
        const value = await api.get<Order>(`/api/v1/billing/orders/${encodeURIComponent(observed.orderId)}`, undefined, { signal: controller.signal });
        if (!current() || version !== pollVersion) return;
        remember(value);
        failures = 0;
        if (value.status === "paid") { await confirmPaid(value); return; }
        if (value.status !== "pending") { stopPolling(); intent.value = null; request.value = null; persist(); notice.value = "订单状态已更新，请在订单列表查看。"; return; }
        pollMessage.value = "尚未收到支付成功结果，将继续查询。";
      } catch (failure) {
        if (!current() || version !== pollVersion) return;
        failures++;
        pollMessage.value = `付款状态查询失败：${formatApiError(failure)}`;
        if (failures >= 4) { stopPolling(); pollMessage.value += "。请手动重试查询，勿重复付款。"; return; }
      } finally {
        if (version === pollVersion && requestTimer !== undefined) { window.clearTimeout(requestTimer); requestTimer = undefined; }
      }
      if (!current() || version !== pollVersion) return;
      if (++attempts >= 90) { stopPolling(); pollMessage.value = "暂未确认付款。可重试查询，或关闭窗口后在订单列表继续查看。"; return; }
      timer = window.setTimeout(tick, 2000);
    };
    timer = window.setTimeout(tick, 2000);
  }

  function closeIntent() {
    stopPolling();
    intent.value = null;
    needsCheck.value = order.value?.status === "pending";
    notice.value = "支付窗口已关闭，订单仍保留。可在我的订单中查询结果或继续付款。";
  }

  function visibilityChanged() {
    if (!intent.value) return;
    if (document.visibilityState === "hidden") { stopPolling(); pollMessage.value = "页面不可见，返回后继续查询付款结果。"; }
    else startPolling();
  }

  async function restore() {
    const current = currentScope();
    const key = storageKey();
    if (!key) return;
    try {
      const raw = sessionStorage.getItem(key);
      if (!raw) return;
      const saved = JSON.parse(raw) as { request?: PurchaseRequest; orderID?: string };
      if (typeof saved.orderID === "string") restoredOrderID.value = saved.orderID;
      if (saved.request && /^[A-Za-z0-9_-]{8,80}$/.test(saved.request.idempotencyKey) && ["plan", "points"].includes(saved.request.kind) && typeof saved.request.productId === "string" && typeof saved.request.paymentMethod === "string" && typeof saved.request.couponCode === "string") {
        request.value = saved.request;
        purchase.value = { kind: saved.request.kind, productId: saved.request.productId, name: "待核对的购买", amountCents: 0, description: "请查询订单确认商品与金额" };
        coupon.value = saved.request.couponCode;
      } else if (typeof saved.orderID === "string" && saved.orderID) {
        restoredOrderID.value = saved.orderID;
      } else return;
      if (!current()) return;
      needsCheck.value = true;
      await inspect();
    } catch (failure) { if (current()) { needsCheck.value = Boolean(request.value || restoredOrderID.value); error.value = `购买进度暂未恢复，请在订单列表查询：${formatApiError(failure)}`; } }
  }
  watch(options.userID, () => {
    accountVersion++; stopPolling();
    open.value=false; purchase.value=null; order.value=null; request.value=null; restoredOrderID.value=""; coupon.value=""; intent.value=null;
    error.value=""; notice.value=""; needsCheck.value=false; preparing.value=false; paying.value=false; inspecting.value=false; paidOrderID="";
    void restore();
  });
  onMounted(async () => { document.addEventListener("visibilitychange", visibilityChanged); await restore(); });
  onBeforeUnmount(() => { disposed = true; accountVersion++; stopPolling(); document.removeEventListener("visibilitychange", visibilityChanged); });

  return { open, purchase, order, request, coupon, error, notice, preparing, paying, inspecting, needsCheck, intent, pollMessage, polling, busy, locked, begin, chooseAnother, prepare, pay, inspect, resume, startPolling, closeIntent };
}

function money(cents: number) { return `¥${(cents / 100).toFixed(2)}`; }
