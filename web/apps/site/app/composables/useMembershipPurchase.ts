import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue';
import { ApiError, createRequestKey, formatApiError } from '@starpage/api-client';
import { useSiteApi, useSiteAuth } from './useSiteApi';
import type { Plan, MembershipOrder } from '~/types';
type Request = { kind: 'plan'; productId: string; paymentMethod: string; couponCode: string; idempotencyKey: string };
type PaymentIntent = { orderId: string; qrDataUrl: string; expiresAt: string };
export function useMembershipPurchase(options: { payment: () => { available: boolean; method: string; mock: boolean; wechat: boolean }; paid: () => Promise<void>; update: (order: MembershipOrder) => void }) {
  const api = useSiteApi(), auth = useSiteAuth();
  const open = ref(false), chosen = ref<Plan | null>(null), coupon = ref('');
  const request = ref<Request | null>(null), order = ref<MembershipOrder | null>(null), knownID = ref('');
  const busy = ref(false), error = ref(''), message = ref(''), needsCheck = ref(false);
  const intent = ref<PaymentIntent | null>(null);
  const polling = ref(false), pollMessage = ref('');
  const locked = computed(() => busy.value || !!request.value || !!order.value);
  let generation = 0, disposed = false, timer: number | undefined, timeout: number | undefined, pollGeneration = 0;
  let controller: AbortController | undefined, paidID = '';
  const key = () => `starpage.site.purchase.${auth.user.value?.id}`;
  const current = (version: number, user: string | undefined) => !disposed && version === generation && user === auth.user.value?.id;
  function persist() { if (!auth.user.value) return; try { if (request.value || order.value?.status === 'pending') sessionStorage.setItem(key(), JSON.stringify({ request: request.value, orderId: order.value?.id || knownID.value })); else sessionStorage.removeItem(key()); } catch { message.value = '浏览器未保存购买进度，离开后可在订单列表查看。'; } }
  function remember(value: MembershipOrder) { order.value = value; knownID.value = value.id; options.update(value); persist(); }
  function stop() { pollGeneration++; polling.value = false; if (timer !== undefined) window.clearTimeout(timer); if (timeout !== undefined) window.clearTimeout(timeout); timer = undefined; timeout = undefined; controller?.abort(); controller = undefined; }
  async function complete(value: MembershipOrder) {
    const version = generation, user = auth.user.value?.id;
    stop(); remember(value); intent.value = null; request.value = null; needsCheck.value = false; error.value = ''; message.value = '订单已支付，正在更新会员权益。'; persist();
    if (paidID === value.id) return; paidID = value.id;
    try { await options.paid(); if (current(version, user)) message.value = '订单已支付，当前权益已刷新。'; }
    catch { if (current(version, user)) message.value = '订单已支付，权益刷新暂未完成，请稍后刷新当前会员状态。'; }
  }
  async function begin(plan: Plan) {
    if (busy.value) return;
    await auth.load();
    if (disposed) return;
    if (auth.loadError.value) { error.value = '账号读取失败，请重试登录状态。'; return; }
    if (!auth.user.value) { await navigateTo({ path: '/login', query: { redirect: '/membership' } }); return; }
    if (needsCheck.value || request.value || order.value?.status === 'pending') { open.value = true; return; }
    stop(); chosen.value = plan; coupon.value = ''; order.value = null; knownID.value = ''; request.value = null; intent.value = null; error.value = ''; message.value = ''; open.value = true;
  }
  function chooseAnother() { if (busy.value || needsCheck.value) return; stop(); request.value = null; order.value = null; knownID.value = ''; chosen.value = null; coupon.value = ''; intent.value = null; error.value = ''; message.value = ''; open.value = false; persist(); }
  async function prepare() {
    if (busy.value || needsCheck.value || order.value || !chosen.value || !auth.user.value) return;
    if (!options.payment().available) { error.value = '支付方式不可用，请刷新支付配置后重试。'; return; }
    if (chosen.value.priceCents <= 0) { error.value = '此套餐不支持在线购买，请查看对应领取或咨询入口。'; return; }
    const version = generation, user = auth.user.value.id;
    try { request.value ??= { kind: 'plan', productId: chosen.value.id, paymentMethod: options.payment().method, couponCode: coupon.value.trim(), idempotencyKey: createRequestKey() }; }
    catch (failure) { error.value = formatApiError(failure); return; }
    persist(); busy.value = true; error.value = ''; message.value = '';
    try { const value = await api.post<MembershipOrder>('/api/v1/billing/orders', { ...request.value }); if (!current(version, user)) return; remember(value); if (value.status === 'paid') await complete(value); else message.value = '订单已生成，请核对实付金额后再确认支付。'; }
    catch (failure) { if (!current(version, user)) return; const rejected = failure instanceof ApiError && failure.status >= 400 && failure.status < 500 && !failure.commitUnconfirmed; needsCheck.value = !rejected; error.value = rejected ? formatApiError(failure) : '订单结果未确认，请先查询原订单。'; if (rejected) { request.value = null; persist(); } }
    finally { if (current(version, user)) busy.value = false; }
  }
  async function inspect() {
    if (busy.value || !auth.user.value || (!knownID.value && !request.value)) return;
    const version = generation, user = auth.user.value.id; stop(); busy.value = true; error.value = '';
    try {
      const value = knownID.value ? await api.get<MembershipOrder>(`/api/v1/billing/orders/${encodeURIComponent(knownID.value)}`) : (await api.get<MembershipOrder[]>('/api/v1/billing/orders')).find(item => item.idempotencyKey === request.value?.idempotencyKey);
      if (!current(version, user)) return; needsCheck.value = false;
      if (!value) { message.value = '未找到原订单，可沿用原请求标识再次提交。'; return; }
      remember(value); intent.value = null; if (value.status === 'paid') await complete(value);
      else { message.value = value.status === 'pending' ? '原订单仍待支付，可继续核对金额并付款。' : '订单状态已更新。'; if (value.status !== 'pending') { request.value = null; intent.value = null; persist(); } }
    } catch (failure) { if (current(version, user)) { needsCheck.value = true; error.value = `查询失败：${formatApiError(failure)}`; } }
    finally { if (current(version, user)) busy.value = false; }
  }
  async function resume(value: MembershipOrder) { if (busy.value) return; if (needsCheck.value && knownID.value !== value.id) { open.value = true; return; } stop(); intent.value = null; request.value = null; chosen.value = null; remember(value); open.value = true; needsCheck.value = true; await inspect(); }
  async function pay() {
    if (busy.value || needsCheck.value || order.value?.status !== 'pending' || !auth.user.value) return;
    const payment = options.payment(), value = order.value, version = generation, user = auth.user.value.id;
    if (value.amountCents > 0 && (!payment.available || !payment.mock && (!payment.wechat || value.paymentMethod !== 'wechat'))) { error.value = '此订单的支付方式当前不可用。'; return; }
    stop(); intent.value = null; busy.value = true; error.value = '';
    try {
      if (value.amountCents === 0 || payment.mock) { const paid = await api.post<MembershipOrder>(`/api/v1/billing/orders/${encodeURIComponent(value.id)}/pay`); if (!current(version, user)) return; if (paid.id !== value.id || paid.status !== 'paid') throw new Error('付款状态未确认'); await complete(paid); }
      else { const result = await api.post<PaymentIntent>(`/api/v1/billing/orders/${encodeURIComponent(value.id)}/wechat-native`); if (!current(version, user)) return; if (result.orderId !== value.id || !result.qrDataUrl?.startsWith('data:image/png;base64,') || !Number.isFinite(Date.parse(result.expiresAt))) throw new Error('二维码响应不完整'); intent.value = result; startPolling(); }
    } catch (failure) { if (current(version, user)) { needsCheck.value = true; error.value = `付款未确认：${formatApiError(failure)}。请先查询原订单后继续。`; } }
    finally { if (current(version, user)) busy.value = false; }
  }
  function startPolling() {
    stop(); if (!intent.value || disposed || document.visibilityState === 'hidden') return;
    const observed = { ...intent.value }, version = pollGeneration, user = auth.user.value?.id;
    let attempts = 0, failures = 0; polling.value = true; pollMessage.value = '请使用微信扫码，付款结果会自动更新。';
    const tick = async () => {
      if (disposed || version !== pollGeneration || user !== auth.user.value?.id) return;
      if (Date.now() >= Date.parse(observed.expiresAt)) { stop(); pollMessage.value = '二维码已过期，请查询订单后重新获取。'; return; }
      const abort = new AbortController(); controller = abort; timeout = window.setTimeout(() => abort.abort(), 12000);
      try {
        const value = await api.get<MembershipOrder>(`/api/v1/billing/orders/${encodeURIComponent(observed.orderId)}`, undefined, { signal: abort.signal });
        if (disposed || version !== pollGeneration || user !== auth.user.value?.id) return;
        if (value.id !== observed.orderId) throw new Error('订单响应不匹配'); remember(value); failures = 0;
        if (value.status === 'paid') { await complete(value); return; }
        if (value.status !== 'pending') { stop(); intent.value = null; request.value = null; persist(); message.value = '订单状态已更新，请查看订单记录。'; return; }
      } catch (failure) { if (disposed || version !== pollGeneration) return; failures++; pollMessage.value = `付款状态读取失败：${formatApiError(failure)}`; if (failures >= 4) { stop(); pollMessage.value += '。请手动查询，避免重复付款。'; return; } }
      finally { if (version === pollGeneration && timeout !== undefined) { window.clearTimeout(timeout); timeout = undefined; } }
      if (version !== pollGeneration || disposed) return;
      if (++attempts >= 90) { stop(); pollMessage.value = '暂未确认付款，请手动查询订单。'; return; }
      timer = window.setTimeout(tick, 2000);
    };
    timer = window.setTimeout(tick, 2000);
  }
  function close() { if (busy.value) return; stop(); if (intent.value) { intent.value = null; needsCheck.value = true; message.value = '支付窗口已关闭，可查询原订单继续处理。'; } open.value = false; }
  function visibility() { if (document.visibilityState === 'hidden') stop(); else if (intent.value) startPolling(); }
  async function restore() {
    if (!auth.user.value || disposed) return;
    try { const saved = JSON.parse(sessionStorage.getItem(key()) || 'null'); if (!saved) return;
      knownID.value = typeof saved.orderId === 'string' ? saved.orderId : '';
      const r = saved.request;
      if (r && r.kind === 'plan' && typeof r.productId === 'string' && /^[A-Za-z0-9_-]{8,80}$/.test(r.idempotencyKey) && typeof r.paymentMethod === 'string' && typeof r.couponCode === 'string') { request.value = r; coupon.value = r.couponCode; chosen.value = { id: r.productId, name: '待核对购买', priceCents: 1 } as Plan; }
      if (knownID.value || request.value) { needsCheck.value = true; await inspect(); }
    } catch { error.value = '购买进度恢复失败，可在订单列表查询。'; }
  }
  watch(() => auth.user.value?.id, () => { generation++; stop(); busy.value = false; open.value = false; order.value = null; request.value = null; chosen.value = null; knownID.value = ''; needsCheck.value = false; intent.value = null; error.value = ''; message.value = ''; paidID = ''; void restore(); });
  onMounted(() => { document.addEventListener('visibilitychange', visibility); void restore(); });
  onBeforeUnmount(() => { disposed = true; generation++; stop(); document.removeEventListener('visibilitychange', visibility); });
  return { open, chosen, coupon, request, order, busy, error, message, needsCheck, intent, polling, pollMessage, locked, begin, prepare, inspect, pay, resume, close, chooseAnother, startPolling };
}
