import { onBeforeUnmount, onMounted, ref, watch } from "vue";
import { ApiError, formatApiError } from "@starpage/api-client";
import { useSiteApi } from "./useSiteApi";
import type { BookPage, ReadingProgress } from "~/types";
type Position = { pageId: string; pageIndex: number; updatedAt: string };
type Context = { id: string; user: string; active: boolean; moved: number; restoring: boolean; pending: Position | null; flight: Promise<void> | null; blocked: boolean };

export function useReadingPosition(options: { id: () => string; user: () => string; pages: () => BookPage[] }) {
  const api = useSiteApi();
  const index = ref(0);
  const message = ref("");
  const error = ref("");
  const saving = ref(false);
  const needsCheck = ref(false);
  const checking = ref(false);
  const inspected = ref(false);
  const remotePage = ref<number | null>(null);
  const ready = ref(false);
  let context: Context | null = null;
  let timer: number | undefined;
  let disposed = false;
  const requests = new Map<AbortController, number>();
  async function timed<T>(action: (signal: AbortSignal) => Promise<T>) {
    const controller = new AbortController();
    const timeout = window.setTimeout(() => controller.abort(), 10000);
    requests.set(controller, timeout);
    try { return await action(controller.signal); } finally { window.clearTimeout(timeout); requests.delete(controller); }
  }
  const key = (ctx: Context) => `starpage:reader:${ctx.user || 'guest'}:${ctx.id}`;
  function clamp(value: number) { return Math.max(0, Math.min(Math.max(0, options.pages().length - 1), Number.isFinite(value) ? Math.floor(value) : 0)); }
  function resolve(position: Position) { const found = options.pages().findIndex(page => page.id === position.pageId); return found >= 0 ? found : clamp(position.pageIndex); }
  function local(ctx: Context, position: Position) {
    try { localStorage.setItem(key(ctx), JSON.stringify(position)); }
    catch { if (ctx.active) message.value = "浏览器无法保存本地进度，本次仍可继续阅读。"; }
  }
  async function restore(ctx: Context) {
    let stored: Position | null = null;
    try {
      const value = JSON.parse(localStorage.getItem(key(ctx)) || 'null');
      if (value && typeof value.pageId === "string" && Number.isFinite(value.pageIndex) && Number.isFinite(Date.parse(value.updatedAt))) stored = value;
    } catch { /* Invalid local records do not interrupt reading. */ }
    if (stored) { index.value = resolve(stored); message.value = "已恢复本机阅读位置"; }
    if (!ctx.user) { ctx.restoring = false; return; }
    try {
      const remote = await timed(signal => api.get<ReadingProgress>(`/api/v1/me/reading-progress/${encodeURIComponent(ctx.id)}`, undefined, { signal }));
      if (!ctx.active || disposed) return;
      if (ctx.moved === 0 && (!stored || Date.parse(remote.updatedAt) >= Date.parse(stored.updatedAt))) {
        index.value = resolve(remote); local(ctx, remote); message.value = "已恢复账号阅读位置";
      } else if (ctx.moved === 0 && stored) { ctx.pending = stored; message.value = "保留较新的本机阅读位置"; }
    } catch (failure) {
      if (!ctx.active || disposed) return;
      if (!(failure instanceof ApiError && failure.status === 404)) { ctx.blocked = true; needsCheck.value = true; error.value = `账号进度读取失败：${formatApiError(failure)}；当前位置不会被重置，请先查询后同步。`; }
      if (stored && ctx.moved === 0) ctx.pending = stored;
    } finally {
      ctx.restoring = false;
      if (ctx.active && ctx.pending && !disposed) schedule();
    }
  }
  function snapshot(): Position | null { const page = options.pages()[index.value]; return page ? { pageId: page.id, pageIndex: index.value, updatedAt: new Date().toISOString() } : null; }
  function move(value: number) {
    const next = clamp(value);
    if (!context || !options.pages().length || next === index.value) return false;
    index.value = next; context.moved++;
    const position = snapshot()!;
    local(context, position);
    if (context.user) { context.pending = position; schedule(); }
    else message.value = "阅读位置已保存在本机";
    return true;
  }
  function schedule() { if (timer !== undefined) window.clearTimeout(timer); timer = window.setTimeout(() => { timer = undefined; void flush(); }, 500); }
  async function flush() {
    if (timer !== undefined) window.clearTimeout(timer); timer = undefined;
    const ctx = context;
    if (!ctx || !ctx.user || ctx.blocked || ctx.restoring || !ctx.active) return;
    if (ctx.flight) return ctx.flight;
    const run = (async () => {
      while (ctx.active && ctx.pending && !ctx.blocked) {
        const position = ctx.pending; ctx.pending = null;
        saving.value = true;
        try {
          await timed(signal => api.put<ReadingProgress>(`/api/v1/me/reading-progress/${encodeURIComponent(ctx.id)}`, { pageId: position.pageId, pageIndex: position.pageIndex }, { signal }));
          if (ctx.active) { message.value = "阅读位置已同步"; error.value = ""; }
        } catch (failure) {
          if (!ctx.active) return;
          ctx.pending ??= position; ctx.blocked = true;
          needsCheck.value = !(failure instanceof ApiError) || failure.commitUnconfirmed || failure.status >= 500;
          inspected.value = false;
          error.value = needsCheck.value ? "进度同步结果未确认，本机位置已保留。请先查询账号进度。" : `进度同步失败：${formatApiError(failure)}`;
        } finally { if (ctx.active) saving.value = false; }
      }
    })();
    ctx.flight = run;
    try { await run; } finally { ctx.flight = null; }
  }
  async function inspect() {
    const ctx = context;
    if (!ctx?.user || saving.value || checking.value) return;
    checking.value = true;
    try {
      const remote = await timed(signal => api.get<ReadingProgress>(`/api/v1/me/reading-progress/${encodeURIComponent(ctx.id)}`, undefined, { signal }));
      if (!ctx.active) return;
      remotePage.value = resolve(remote) + 1; inspected.value = true;
      if (remote.pageId === options.pages()[index.value]?.id) { ctx.pending = null; ctx.blocked = false; needsCheck.value = false; error.value = ""; message.value = "账号进度与当前页一致"; }
      else error.value = `账号保存于第 ${remotePage.value} 页，当前阅读第 ${index.value + 1} 页。可将当前页重新同步。`;
    } catch (failure) {
      if (!ctx.active) return;
      if (failure instanceof ApiError && failure.status === 404) { inspected.value = true; remotePage.value = null; error.value = "账号尚无阅读位置，可重新同步当前页。"; }
      else { inspected.value = false; error.value = `查询失败：${formatApiError(failure)}`; }
    } finally { if (ctx.active) checking.value = false; }
  }
  async function retry() {
    if (!context || checking.value || needsCheck.value && !inspected.value) return;
    context.blocked = false; context.pending = snapshot(); needsCheck.value = false; error.value = "";
    await flush();
  }
  watch(() => [options.id(), options.user(), options.pages().map(page => page.id).join('|'), ready.value], () => {
    if (!ready.value) return;
    const preserveGuestPosition = context?.id === options.id() && !context.user && !!options.user() && context.moved > 0;
    const guestPosition = preserveGuestPosition ? snapshot() : null;
    if (context) context.active = false;
    if (timer !== undefined) window.clearTimeout(timer); timer = undefined;
    index.value = 0; saving.value = false; error.value = ""; message.value = ""; needsCheck.value = false; inspected.value = false; checking.value = false;
    context = { id: options.id(), user: options.user(), active: true, moved: 0, restoring: true, pending: null, flight: null, blocked: false };
    if (guestPosition) { index.value = resolve(guestPosition); context.moved = 1; context.pending = guestPosition; local(context, guestPosition); }
    if (context.id && options.pages().length) void restore(context);
  }, { immediate: true });
  onMounted(() => { ready.value = true; });
  onBeforeUnmount(() => { disposed = true; if (context) context.active = false; if (timer !== undefined) window.clearTimeout(timer); for (const [controller, timeout] of requests) { controller.abort(); window.clearTimeout(timeout); } requests.clear(); });
  return { index, message, error, saving, needsCheck, checking, inspected, remotePage, move, flush, retry, inspect };
}
