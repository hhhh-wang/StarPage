import { computed, onBeforeUnmount, reactive, ref, watch } from "vue";
import { ApiError, createRequestKey, formatApiError } from "@starpage/api-client";
import { api } from "../../lib/api";
import type { PrintAddress, PrintOrder, PrintProduct, PrintQuote, Work } from "../../types";

type Request = { workId: string; productId: string; addressId: string; copies: number; requestKey: string };
type Progress = { requestKey: string; orderId: string };

export function usePrintOrder(options: { userID: () => string | undefined; pay: (orderID: string) => Promise<unknown> }) {
  const open = ref(false), work = ref<Work | null>(null);
  const products = ref<PrintProduct[]>([]), addresses = ref<PrintAddress[]>([]);
  const quote = ref<PrintQuote | null>(null), order = ref<PrintOrder | null>(null);
  const productID = ref(""), addressID = ref(""), copies = ref(1);
  const loading = ref(false), quoting = ref(false), submitting = ref(false), creating = ref(false), inspecting = ref(false);
  const error = ref(""), loadError = ref(""), notice = ref(""), needsCheck = ref(false), showAddressForm = ref(false);
  const addressNeedsCheck = ref(false);
  const addressForm = reactive({ recipient: "", phone: "", province: "", city: "", district: "", detail: "", postalCode: "", isDefault: true });
  const request = ref<Request | null>(null), progress = ref<Progress>({ requestKey: "", orderId: "" });
  const busy = computed(() => loading.value || submitting.value || creating.value || inspecting.value);
  const locked = computed(() => busy.value || needsCheck.value || !!request.value || !!order.value);
  let disposed = false, version = 0, quoteVersion = 0;
  let addressAttempt: typeof addressForm | null = null;
  const controllers = new Set<AbortController>();

  function storageKey(userID = options.userID(), workID = work.value?.id) { return userID && workID ? `starpage.print.${userID}.${workID}` : ""; }
  function save(value: Progress, key = storageKey()) {
    if (!key) return;
    try { if (value.requestKey || value.orderId) sessionStorage.setItem(key, JSON.stringify(value)); else sessionStorage.removeItem(key); }
    catch { notice.value = "本机无法保存下单进度；离开后请先到订单中心核对。"; }
  }
  function valid(epoch: number, userID: string | undefined) { return !disposed && epoch === version && options.userID() === userID; }
  function reset() {
    version++; quoteVersion++;
    for (const controller of controllers) controller.abort();
    controllers.clear();
    products.value = []; addresses.value = []; quote.value = null; order.value = null;
    productID.value = ""; addressID.value = ""; copies.value = 1;
    request.value = null; progress.value = { requestKey: "", orderId: "" }; needsCheck.value = false;
    addressNeedsCheck.value = false; addressAttempt = null;
    loading.value = false; quoting.value = false; submitting.value = false; creating.value = false; inspecting.value = false;
    error.value = ""; loadError.value = ""; notice.value = ""; showAddressForm.value = false;
  }
  async function operation<T>(execute: (signal: AbortSignal) => Promise<T>) {
    const controller = new AbortController(); controllers.add(controller);
    const timeout = window.setTimeout(() => controller.abort(), 12000);
    try { return await execute(controller.signal); }
    finally { window.clearTimeout(timeout); controllers.delete(controller); }
  }
  function read<T>(path: string, query?: Record<string, string>) { return operation(signal => api.get<T>(path, query, { signal })); }
  function accept(value: PrintOrder) {
    if (!value.id || !value.billingOrderId || value.workId !== work.value?.id) throw new Error("返回的实体订单不属于当前作品");
    order.value = value; needsCheck.value = false;
    progress.value = { requestKey: value.requestKey || progress.value.requestKey, orderId: value.id };
    save(progress.value);
  }

  async function inspect() {
    if (busy.value || !work.value || disposed) return;
    if (addressNeedsCheck.value) { await load(); return; }
    const epoch = version, userID = options.userID(), target = work.value.id, saved = { ...progress.value };
    inspecting.value = true; error.value = "";
    try {
      const values = saved.orderId
        ? [await read<PrintOrder>(`/api/v1/print/orders/${encodeURIComponent(saved.orderId)}`)]
        : await read<PrintOrder[]>("/api/v1/print/orders", saved.requestKey ? { requestKey: saved.requestKey } : undefined);
      if (!valid(epoch, userID)) return;
      const value = values.find(item => item.workId === target && (!saved.requestKey || item.requestKey === saved.requestKey) && (saved.orderId || item.status !== "canceled"));
      if (!value) {
        needsCheck.value = !!saved.requestKey || !!saved.orderId;
        notice.value = needsCheck.value ? "尚未找到原订单，请稍后再查询。当前请求不会自动重新下单。" : "这件作品还没有实体书订单。";
        return;
      }
      accept(value);
      notice.value = value.status === "pending_payment" ? "原订单仍待支付，请到订单中心核对实际金额后付款。" : "订单状态已更新。";
    } catch (failure) {
      if (valid(epoch, userID)) { needsCheck.value = true; error.value = `订单查询失败：${formatApiError(failure)}`; }
    } finally { if (valid(epoch, userID)) inspecting.value = false; }
  }

  async function refreshQuote() {
    if (disposed || locked.value || !work.value || !productID.value) { if (!order.value) quote.value = null; return; }
    const epoch = version, userID = options.userID(), target = work.value.id, selected = productID.value, count = Number(copies.value), quoteEpoch = ++quoteVersion;
    quoting.value = true; quote.value = null; error.value = "";
    try {
      const value = await operation(signal => api.post<PrintQuote>(`/api/v1/works/${encodeURIComponent(target)}/print/quote`, { productId: selected, copies: count }, { signal }));
      if (!valid(epoch, userID) || quoteEpoch !== quoteVersion) return;
      if (value.workId !== target || value.productId !== selected || value.copies !== count || !Number.isSafeInteger(value.totalCents) || value.totalCents < 0) throw new Error("报价内容或金额未确认，请重新查询。");
      quote.value = value;
    } catch (failure) { if (valid(epoch, userID) && quoteEpoch === quoteVersion) error.value = `报价失败：${formatApiError(failure)}`; }
    finally { if (valid(epoch, userID) && quoteEpoch === quoteVersion) quoting.value = false; }
  }

  async function load() {
    if (busy.value || !work.value || disposed) return;
    const epoch = version, userID = options.userID(); loading.value = true; loadError.value = "";
    const results = await Promise.allSettled([read<PrintProduct[]>("/api/v1/print/products"), read<PrintAddress[]>("/api/v1/me/addresses")]);
    if (!valid(epoch, userID)) return;
    const messages: string[] = [];
    if (results[0].status === "fulfilled") {
      products.value = results[0].value;
      if (!products.value.some(value => value.id === productID.value)) productID.value = products.value[0]?.id || "";
    } else messages.push(`印刷规格：${formatApiError(results[0].reason)}`);
    if (results[1].status === "fulfilled") {
      addresses.value = results[1].value;
      if (!addresses.value.some(value => value.id === addressID.value)) addressID.value = addresses.value.find(value => value.isDefault)?.id || addresses.value[0]?.id || "";
      showAddressForm.value = !addresses.value.length;
      if (addressNeedsCheck.value && addressAttempt) {
        const matched = addresses.value.find(value => value.recipient.trim() === addressAttempt!.recipient.trim() && value.phone === addressAttempt!.phone && value.province.trim() === addressAttempt!.province.trim() && value.city.trim() === addressAttempt!.city.trim() && value.district.trim() === addressAttempt!.district.trim() && value.detail.trim() === addressAttempt!.detail.trim());
        if (matched) { addressID.value = matched.id; addressNeedsCheck.value = false; needsCheck.value = false; showAddressForm.value = false; notice.value = "已找到对应的收货地址。"; error.value = ""; }
        else { notice.value = "尚未找到刚才保存的地址，请稍后再查询，原输入已保留。"; }
      }
    } else messages.push(`收货地址：${formatApiError(results[1].reason)}`);
    loadError.value = messages.join("；"); loading.value = false;
    if (addressNeedsCheck.value) return;
    await inspect();
    if (valid(epoch, userID) && !order.value && !needsCheck.value && !loadError.value) await refreshQuote();
  }

  async function begin(value: Work) {
    if (creating.value || submitting.value || inspecting.value || disposed) return;
    reset(); work.value = { ...value }; open.value = true;
    try {
      const raw = sessionStorage.getItem(storageKey());
      if (raw) {
        const saved = JSON.parse(raw) as Partial<Progress>;
        if (typeof saved.requestKey === "string" && (!saved.requestKey || /^[A-Za-z0-9_-]{8,80}$/.test(saved.requestKey)) && typeof saved.orderId === "string" && (!saved.orderId || /^[A-Za-z0-9_-]{1,120}$/.test(saved.orderId))) {
          progress.value = { requestKey: saved.requestKey, orderId: saved.orderId }; needsCheck.value = true;
        }
      }
    } catch { notice.value = "本机下单进度无法读取，请先核对服务器订单。"; }
    await load();
  }

  async function createAddress() {
    if (locked.value || submitting.value || disposed) return;
    const epoch = version, userID = options.userID(), snapshot = { ...addressForm };
    error.value = "";
    if (!snapshot.recipient.trim() || !/^1\d{10}$/.test(snapshot.phone) || !snapshot.province.trim() || !snapshot.city.trim() || !snapshot.district.trim() || !snapshot.detail.trim()) {
      error.value = "请填写收货人、11 位手机号和完整地址。"; return;
    }
    submitting.value = true;
    addressAttempt = snapshot;
    try {
      const value = await operation(signal => api.post<PrintAddress>("/api/v1/me/addresses", snapshot, { signal }));
      if (!valid(epoch, userID)) return;
      addresses.value = [value, ...addresses.value.map(item => value.isDefault ? { ...item, isDefault: false } : item)];
      addressID.value = value.id; showAddressForm.value = false; notice.value = "收货地址已保存。";
    } catch (failure) {
      if (valid(epoch, userID)) { addressNeedsCheck.value = !(failure instanceof ApiError) || failure.commitUnconfirmed || failure.status >= 500; needsCheck.value = addressNeedsCheck.value; error.value = needsCheck.value ? "地址保存结果未确认，请刷新地址和订单后核对，原输入已保留。" : formatApiError(failure); }
    } finally { if (valid(epoch, userID)) submitting.value = false; }
  }

  async function prepare() {
    if (busy.value || quoting.value || needsCheck.value || order.value || !work.value || !quote.value || !addressID.value || loadError.value || disposed) return;
    const epoch = version, userID = options.userID(), target = work.value.id, storage = storageKey(userID, target);
    if (quote.value.productId !== productID.value || quote.value.copies !== Number(copies.value)) { error.value = "印刷选项已变化，请重新报价。"; return; }
    try { request.value ??= { workId: target, productId: productID.value, addressId: addressID.value, copies: Number(copies.value), requestKey: createRequestKey() }; }
    catch (failure) { error.value = formatApiError(failure); return; }
    const snapshot = { ...request.value };
    progress.value = { requestKey: snapshot.requestKey, orderId: "" }; save(progress.value, storage);
    creating.value = true; error.value = ""; notice.value = "";
    try {
      const value = await operation(signal => api.post<PrintOrder>("/api/v1/print/orders", snapshot, { signal }));
      if (!value.id || !value.billingOrderId || value.workId !== target || value.requestKey && value.requestKey !== snapshot.requestKey) throw new Error("下单响应未确认");
      save({ requestKey: snapshot.requestKey, orderId: value.id }, storage);
      if (!valid(epoch, userID)) return;
      accept(value); notice.value = "订单已生成，请核对订单的实际金额、版本和收货信息，再到订单中心付款。";
    } catch (failure) {
      if (!valid(epoch, userID)) return;
      needsCheck.value = !(failure instanceof ApiError) || failure.commitUnconfirmed || failure.status >= 500 || failure.status === 409;
      if (needsCheck.value) error.value = "下单结果未确认，请查询原订单。购买请求已保留，不会自动重复下单或付款。";
      else { request.value = null; progress.value = { requestKey: "", orderId: "" }; save(progress.value, storage); error.value = formatApiError(failure); }
    } finally { if (valid(epoch, userID)) creating.value = false; }
  }

  async function cancelOrder() {
    if (busy.value || needsCheck.value || order.value?.status !== "pending_payment" || !window.confirm("取消这笔未支付的实体书订单？")) return;
    const epoch = version, userID = options.userID(), id = order.value.id;
    creating.value = true; error.value = "";
    try {
      const value = await operation(signal => api.delete<PrintOrder>(`/api/v1/print/orders/${encodeURIComponent(id)}`, { signal }));
      if (!valid(epoch, userID)) return;
      if (value.id !== id || value.status !== "canceled") throw new Error("取消结果未确认");
      accept(value); notice.value = "原订单已取消。";
    } catch (failure) { if (valid(epoch, userID)) { needsCheck.value = true; error.value = `取消结果未确认，请先查询原订单：${formatApiError(failure)}`; } }
    finally { if (valid(epoch, userID)) creating.value = false; }
  }
  async function pay() {
    if (busy.value || needsCheck.value || order.value?.status !== "pending_payment") return;
    if (!Number.isSafeInteger(order.value.amountCents) || order.value.amountCents < 0) { error.value = "订单金额无法准确核对，请先查询原订单。"; return; }
    await options.pay(order.value.billingOrderId);
    open.value = false;
  }
  async function chooseAnother() {
    if (busy.value || needsCheck.value || !order.value || order.value.status === "pending_payment") return;
    order.value = null; request.value = null; progress.value = { requestKey: "", orderId: "" }; save(progress.value); notice.value = "请重新选择本次制作的规格与数量。";
    await refreshQuote();
  }
  function close() { if (!busy.value) open.value = false; }
  async function check() { if (addressNeedsCheck.value) await load(); else await inspect(); }
  watch(options.userID, () => { reset(); work.value = null; open.value = false; Object.assign(addressForm, { recipient: "", phone: "", province: "", city: "", district: "", detail: "", postalCode: "", isDefault: true }); });
  onBeforeUnmount(() => { disposed = true; reset(); });
  return { open, work, products, addresses, quote, order, productID, addressID, copies, loading, quoting, submitting, creating, inspecting,
    error, loadError, notice, needsCheck, addressNeedsCheck, busy, locked, showAddressForm, addressForm, begin, load, inspect, check, refreshQuote, createAddress, prepare, cancelOrder, pay, chooseAnother, close };
}
