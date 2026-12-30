import { computed, onBeforeUnmount, ref, shallowRef, watch, type Ref } from "vue";
import { ApiError, createRequestKey, formatApiError } from "@starpage/api-client";
import { codeLifetimeSeconds, createSmsRecovery, resendIntervalMs, type SmsRecoveryEntry } from "../../../../../packages/api-client/src/identity";

import { api } from "../../lib/api";
import { useSessionStore } from "../../stores/session";

type SmsResult = { expiresIn: number; message: string; devCode?: string };

export function smsUnconfirmed(error: unknown) {
  // 客户端可能把写请求的 503/1505 统一映射为 1504，通道不可用时保留原提示。
  return error instanceof ApiError && error.commitUnconfirmed &&
    !(error.status === 503 && /短信.*(?:未配置|不可用|未启用|未接入)/.test(error.message));
}

export function useSmsCode(purpose: "login" | "reset" | "guardian", blocked: () => boolean, error: Ref<string>) {
  const session = useSessionStore();
  const phone = ref("");
  const validPhone = computed(() => /^1[0-9]{10}$/.test(phone.value.trim()));
  const code = ref("");
  const devCode = ref("");
  const sending = ref(false);
  const message = ref("");
  const countdown = ref(0);
  const retryPending = ref(false);
  const retryNotice = computed(() => retryPending.value && !sending.value && !blocked() && !code.value
    ? "发送结果暂未确认，请先查看短信，未收到可重试本次发送。" : "");
  const recovery = createSmsRecovery("studio", purpose);
  const selected = shallowRef<SmsRecoveryEntry>();
  const restoring = computed(() => validPhone.value && !selected.value);
  const resetUnconfirmed = ref(false);
  const target = computed(() => purpose === "guardian" ? `${session.user?.id}:${phone.value.trim()}` : phone.value.trim());
  let expiresAt = 0;
  let timer: number | undefined;
  let disposed = false;

  function clearCode() {
    code.value = "";
    devCode.value = "";
    message.value = "";
    expiresAt = 0;
  }

  function updateTime() {
    const now = Date.now();
    const record = selected.value;
    record?.expire(now);
    const current = record?.attempt;
    if (resetUnconfirmed.value && !record?.resetUntil) error.value = "";
    resetUnconfirmed.value = !!record?.resetUntil;
    retryPending.value = !!current?.retryKey;
    countdown.value = current && !current.retryKey ? Math.ceil((current.until - now) / 1000) : 0;
    if (expiresAt && expiresAt <= now) {
      if (code.value === devCode.value) code.value = "";
      devCode.value = "";
      message.value = "";
      expiresAt = 0;
    }
    const ticking = current || expiresAt || resetUnconfirmed.value;
    if (ticking && !disposed && timer === undefined) timer = window.setInterval(updateTime, 1000);
    if (!ticking && timer !== undefined) {
      window.clearInterval(timer);
      timer = undefined;
    }
  }

  watch(target, (scope) => {
    clearCode();
    error.value = "";
    selected.value = undefined;
    updateTime();
    if (!validPhone.value || (purpose === "guardian" && !session.user?.id)) return;
    const record = recovery.select(scope);
    function restore() {
      if (disposed || scope !== target.value) return;
      selected.value = record;
      updateTime();
    }
    if (record.ready) void record.ready.then(restore);
    else restore();
  }, { flush: "sync" });

  async function send() {
    if (disposed || sending.value || blocked()) return;
    updateTime();
    const record = selected.value;
    if (!record || !validPhone.value || countdown.value) return;
    const recipient = phone.value.trim();
    const scope = target.value;
    const generation = session.generation;
    const current = () => !disposed && generation === session.generation && scope === target.value;
    const previous = record.attempt;
    const freshUntil = Date.now() + resendIntervalMs;
    const until = previous?.until ?? freshUntil;
    let key = previous?.retryKey;
    sending.value = true;
    error.value = "";
    message.value = "";
    try {
      key ??= createRequestKey();
      record.setAttempt({ until, retryKey: key });
      const headers = { "Idempotency-Key": key };
      const result = purpose === "guardian"
        ? await api.post<SmsResult>("/api/v1/me/guardian-consent/request-code", { guardianPhone: recipient }, { headers })
        : await api.post<SmsResult>("/api/v1/auth/sms/send", { phone: recipient, purpose }, { headers });
      if (!current()) return;
      if (!Number.isInteger(result?.expiresIn) || result.expiresIn <= 0 || result.expiresIn > codeLifetimeSeconds ||
        typeof result.message !== "string" || !result.message.trim()) {
        throw new ApiError("发送结果暂未确认", 200, 1504);
      }
      // 首次请求可能未送达。重试收到完整有效期时，从本次实际发码重新计时。
      record.setAttempt({ until: result.expiresIn === codeLifetimeSeconds ? freshUntil : until });
      expiresAt = Date.now() + result.expiresIn * 1000;
      const duration = result.expiresIn % 60 === 0 ? `${result.expiresIn / 60} 分钟` : `${result.expiresIn} 秒`;
      devCode.value = import.meta.env.DEV && typeof result.devCode === "string" && /^[0-9]{6}$/.test(result.devCode)
        ? result.devCode : "";
      code.value = purpose === "guardian" ? "" : devCode.value;
      message.value = `${result.message}，${duration}内有效。${code.value ? "开发验证码已填入。" : ""}`;
    } catch (reason) {
      if (!current()) return;
      if (key && smsUnconfirmed(reason)) {
        // 重发间隔内仅允许重试同一次请求，避免重复下发短信。
        clearCode();
      } else {
        record.setAttempt(reason instanceof ApiError && reason.status === 429 ? { until } : undefined);
        error.value = formatApiError(reason);
      }
    } finally {
      sending.value = false;
      if (!disposed) updateTime();
    }
  }

  onBeforeUnmount(() => {
    disposed = true;
    window.clearInterval(timer);
  });

  function setResetPending(pending: boolean) {
    selected.value?.setResetPending(pending);
    updateTime();
  }

  async function resolveReset(recipient: string) {
    const pending = await recovery.resolveReset(recipient);
    if (!disposed) updateTime();
    return pending;
  }

  return {
    phone, validPhone, code, devCode, sending, countdown, retryPending, retryNotice, message, send, clearCode,
    restoring, resetUnconfirmed, setResetPending, resolveReset,
  };
}
