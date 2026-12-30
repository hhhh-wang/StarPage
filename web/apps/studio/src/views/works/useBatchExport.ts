import { computed, ref, watch } from "vue";
import { ApiError, formatApiError } from "@starpage/api-client";
import { api } from "../../lib/api";
import type { JobEstimate, Work } from "../../types";
import { exportFormats, exportLimit, validPoints, type ExportFormat, type Resolution } from "./batch-commands";

type Quote = {
  revision?: number;
  cost?: number;
  balance?: number;
  error?: string;
};

export function useBatchExport(selection: () => Work[] | null, level: () => number) {
  const format = ref<ExportFormat>("pdf");
  const resolution = ref<Resolution>("1080p");
  const watermark = ref(false);
  const quotes = ref(new Map<string, Quote>());
  const estimating = ref(false);
  const attempt = ref(0);
  const total = computed(() => {
    let cost = 0;
    let balance = Infinity;
    for (const quote of quotes.value.values()) {
      if (!validPoints(quote.cost) || !validPoints(quote.balance)) return null;
      cost += quote.cost;
      balance = Math.min(balance, quote.balance);
    }
    if (!Number.isSafeInteger(cost) || !Number.isFinite(balance)) return null;
    return { cost, balance };
  });
  const problem = computed(() => {
    if (estimating.value) return "";
    if ([...quotes.value.values()].some(quote => quote.error)) return "请核对下方未通过估算的作品。";
    if (total.value && total.value.cost > total.value.balance) return "可用积分不足，请减少选择或补充积分。";
    return "";
  });
  const ready = computed(() => {
    const selected = selection();
    return !!selected?.length && selected.length <= exportLimit && !estimating.value && !problem.value &&
      !!total.value && selected.every(work => quotes.value.has(work.id));
  });

  watch([selection, format, resolution, level, attempt], async ([works, nextFormat, nextResolution, member], _, onCleanup) => {
    quotes.value.clear();
    estimating.value = false;
    if (!works?.length || works.length > exportLimit) return;
    if (!exportFormats.some(option => option.value === nextFormat && option.level <= member)) {
      format.value = "pdf";
      return;
    }
    if (nextResolution === "4k" && member < 3) {
      resolution.value = "1080p";
      return;
    }
    const controller = new AbortController();
    const { signal } = controller;
    onCleanup(() => controller.abort());
    estimating.value = true;
    const parameters = { format: nextFormat, resolution: nextResolution };
    await Promise.all(works.map(async work => {
      try {
        const result = await api.post<JobEstimate>("/api/v1/jobs/estimate", {
          workId: work.id, capability: "export", parameters,
        }, { signal });
        if (signal.aborted) return;
        const quote: Quote = { cost: result?.cost, balance: result?.balance, revision: result?.revision };
        if (result?.canRun !== true || result.sufficient === false) {
          quote.error = result?.blockedReason || (result?.sufficient === false ? "可用积分不足" : "当前无法导出");
        } else if (result.capability !== "export" || !validPoints(quote.cost) || !validPoints(quote.balance) ||
          !Number.isSafeInteger(quote.revision) || !quote.revision || quote.revision < 1) {
          quote.error = "未取得有效的文档版本或积分报价";
        }
        quotes.value.set(work.id, quote);
      } catch (error) {
        if (signal.aborted) return;
        const message = error instanceof ApiError && error.status === 0 ? "连接中断，请重新估算" : formatApiError(error);
        quotes.value.set(work.id, { error: message });
      }
    }));
    if (!signal.aborted) estimating.value = false;
  });

  function reestimate() {
    attempt.value++;
  }

  return { format, resolution, watermark, quotes, estimating, ready, total, problem, reestimate };
}
