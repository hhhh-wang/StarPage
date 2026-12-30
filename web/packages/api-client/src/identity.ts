type SessionData = {
  accessToken: string;
  refreshToken: string;
  user: { id: string };
  account: { balance: number };
};

export function validUserSession(session: SessionData | null | undefined): boolean {
  const present = (value: unknown) => typeof value === "string" && !!value.trim() && !/^(undefined|null)$/i.test(value.trim());
  return !!session && present(session.accessToken) && present(session.refreshToken) &&
    present(session.user?.id) && Number.isFinite(session.account?.balance);
}

export const resendIntervalMs = 60_000;
export const codeLifetimeSeconds = 5 * 60;
const resetIntervalMs = codeLifetimeSeconds * 1000;

type Attempt = { until: number; retryKey?: string };
type Receipt = { tag: string; attempt?: Attempt; resetUntil?: number };

function active(receipt: Receipt, now: number) {
  const attempt = receipt.attempt;
  if (!attempt || !Number.isSafeInteger(attempt.until) || attempt.until <= now || attempt.until > now + resendIntervalMs) {
    delete receipt.attempt;
  } else if (typeof attempt.retryKey !== "string" || !/^[\da-f]{8}-(?:[\da-f]{4}-){3}[\da-f]{12}$/i.test(attempt.retryKey)) {
    delete attempt.retryKey;
  }
  const until = receipt.resetUntil;
  if (!until || !Number.isSafeInteger(until) || until <= now || until > now + resetIntervalMs) delete receipt.resetUntil;
  return !!(receipt.attempt || receipt.resetUntil);
}

function encoded(buffer: ArrayBuffer) {
  return btoa(String.fromCharCode(...new Uint8Array(buffer)));
}

// 只在当前标签页用随机盐匹配重新输入的号码。监护场景的匹配范围还包含发起人。
export function createSmsRecovery(app: "site" | "studio", purpose: "login" | "reset" | "guardian") {
  const storageKey = "starpage.sms.v1." + app + "." + purpose;
  const records = new Map<string, Receipt>();
  const memory = new Map<string, ReturnType<typeof entry>>();
  const unscoped = new Set<Receipt>();
  let salt = "";
  let storage: Storage | undefined;
  let raw: string | null = null;
  try {
    if (typeof window !== "undefined") {
      storage = window.sessionStorage;
      raw = storage?.getItem(storageKey) ?? null;
      const saved = JSON.parse(raw || "null");
      if (typeof saved?.salt === "string" && (!saved.salt || /^[\w+/]{22}==$/.test(saved.salt)) && Array.isArray(saved.entries)) {
        salt = saved.salt;
        for (const item of saved.entries) {
          const tag = item?.tag;
          if (tag !== "*" && (!salt || typeof tag !== "string" || !/^[\w+/]{43}=$/.test(tag))) continue;
          // 仅恢复约定字段，避免把旧记录中的其他内容写回会话存储。
          const receipt: Receipt = { tag };
          if (purpose === "reset") receipt.resetUntil = item.resetUntil;
          if (item.attempt) {
            receipt.attempt = { until: item.attempt.until };
            if (tag !== "*") receipt.attempt.retryKey = item.attempt.retryKey;
          }
          if (active(receipt, Date.now())) records.set(tag, receipt);
        }
      }
    }
  } catch {
    // 隐私模式或损坏的旧记录不应阻断登录。
    records.clear();
  }

  function persist() {
    const now = Date.now();
    for (const [tag, record] of records) {
      if (!active(record, now)) records.delete(tag);
    }
    try {
      if (records.size) storage?.setItem(storageKey, JSON.stringify({ salt, entries: [...records.values()] }));
      else storage?.removeItem(storageKey);
    } catch {
      // 无法写入会话存储时仍保留本页的频控。
    }
  }

  if (raw !== null) persist();

  // 无 Web Crypto 的环境仅恢复用途级等待时间，不能将某个号码的请求键重放给另一个号码。
  const fallback = records.get("*");
  function entry(scope: string) {
    const receipt: Receipt = { tag: "" };
    let ready: Promise<void> | undefined;
    function restore(tag: string) {
      Object.assign(receipt, tag === "*" ? fallback : records.get(tag), { tag });
      if (tag === "*") unscoped.add(receipt);
      active(receipt, Date.now());
    }
    if (storage && globalThis.crypto?.subtle) {
      try {
        salt ||= encoded(crypto.getRandomValues(new Uint8Array(16)).buffer);
        const input = new TextEncoder().encode(JSON.stringify([salt, storageKey, scope]));
        ready = crypto.subtle.digest("SHA-256", input).then(hash => restore(encoded(hash))).catch(() => restore("*"));
      } catch {
        restore("*");
      }
    } else {
      restore("*");
    }

    function save() {
      if (receipt.tag === "*") {
        // 从当前页仍有效的请求重新汇总，明确失败时释放该请求的临时占位。
        const lock: Receipt = { tag: "*" };
        for (const other of unscoped) {
          if (other.attempt && other.attempt.until > (lock.attempt?.until || 0)) lock.attempt = { until: other.attempt.until };
          if (other.resetUntil && other.resetUntil > (lock.resetUntil || 0)) lock.resetUntil = other.resetUntil;
        }
        records.set("*", lock);
      } else {
        records.set(receipt.tag, receipt);
      }
      persist();
    }

    return {
      ready,
      get attempt() { return receipt.attempt; },
      get resetUntil() { return receipt.resetUntil || 0; },
      setAttempt(attempt?: Attempt) {
        receipt.attempt = attempt;
        save();
      },
      setResetPending(pending: boolean) {
        if (!pending && receipt.tag === "*" && fallback?.resetUntil && receipt.resetUntil === fallback.resetUntil) {
          for (const other of unscoped) {
            if (other.resetUntil === fallback.resetUntil) delete other.resetUntil;
          }
          delete fallback.resetUntil;
        }
        receipt.resetUntil = pending ? Date.now() + resetIntervalMs : undefined;
        save();
      },
      expire(now: number) {
        if ((receipt.attempt && receipt.attempt.until <= now) || (receipt.resetUntil && receipt.resetUntil <= now)) {
          active(receipt, now);
          save();
        }
      },
    };
  }

  function select(scope: string) {
    let record = memory.get(scope);
    if (!record) {
      record = entry(scope);
      memory.set(scope, record);
    }
    return record;
  }

  async function resolveReset(phone: string) {
    const record = select(phone);
    await record.ready;
    const pending = record.resetUntil > Date.now();
    if (pending) record.setResetPending(false);
    return pending;
  }

  return { select, resolveReset };
}

export type SmsRecoveryEntry = ReturnType<ReturnType<typeof createSmsRecovery>["select"]>;
