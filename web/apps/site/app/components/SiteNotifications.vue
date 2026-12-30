<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from "vue";
import { formatApiError } from "@starpage/api-client";

import SiteIcon from "./SiteIcon.vue";
import { useSiteApi, useSiteAuth } from "~/composables/useSiteApi";
import { useSiteToast } from "~/composables/useSiteToast";
import { notificationLink } from "~/utils/public-navigation";

type Notification = {
  id: string;
  kind: string;
  title: string;
  body: string;
  link?: string;
  read: boolean;
  createdAt: string;
};

const api = useSiteApi();
const auth = useSiteAuth();
const toast = useSiteToast();
const route = useRoute();
const open = ref(false);
const loading = ref(false);
const items = ref<Notification[]>([]);
const unread = ref(0);
const error = ref("");
const marking = ref("");
const wrapper = ref<HTMLElement | null>(null);
const trigger = ref<HTMLButtonElement | null>(null);
const panel = ref<HTMLElement | null>(null);
const list = ref<HTMLElement | null>(null);
const readAllButton = ref<HTMLButtonElement | null>(null);
const studioBase = String(useRuntimeConfig().public.studioBase);
const dateFormat = new Intl.DateTimeFormat("zh-CN", { month: "short", day: "numeric", hour: "2-digit", minute: "2-digit" });
let timer: number | undefined;
let disposed = false;
let version = 0;

const hasUnread = computed(() => unread.value > 0);
const busy = computed(() => loading.value || !!marking.value);
const summary = computed(() => {
  if (error.value) return "更新失败，以下为上次记录";
  if (loading.value) return "正在读取";
  return hasUnread.value ? `${unread.value} 条未读` : "全部已读";
});

async function load() {
  if (!auth.user.value || busy.value || disposed || document.visibilityState === "hidden") return;
  const current = ++version;
  const userID = auth.user.value.id;
  loading.value = true;
  error.value = "";
  try {
    const response = await api.get<{ items: Notification[]; unread: number }>("/api/v1/me/notifications");
    if (disposed || current !== version || auth.user.value?.id !== userID) return;
    items.value = response.items ?? [];
    unread.value = response.unread ?? 0;
  } catch (failure) {
    if (!disposed && current === version) error.value = formatApiError(failure);
  } finally {
    if (current === version) loading.value = false;
  }
}

async function toggle() {
  if (open.value) return close(true);
  open.value = true;
  void load();
  await nextTick();
  if (open.value) panel.value?.focus({ preventScroll: true });
}

function retry() {
  panel.value?.focus({ preventScroll: true });
  void load();
}

function showActionError(current: number, failure: unknown) {
  if (disposed || current !== version) return;
  error.value = formatApiError(failure);
  if (list.value) list.value.scrollTop = 0;
}

async function markAllRead() {
  if (busy.value) return;
  marking.value = "all";
  error.value = "";
  const current = ++version;
  try {
    await api.post("/api/v1/me/notifications/read-all");
    if (disposed || current !== version) return;
    if (document.activeElement === readAllButton.value) panel.value?.focus({ preventScroll: true });
    items.value = items.value.map((item) => ({ ...item, read: true }));
    unread.value = 0;
    toast.success("已将全部通知标为已读");
  } catch (failure) {
    showActionError(current, failure);
  } finally {
    marking.value = "";
  }
}

async function markRead(item: Notification) {
  if (busy.value) return;
  const link = notificationLink(item.link, studioBase);
  const activePanel = panel.value;
  marking.value = item.id;
  error.value = "";
  const current = ++version;
  try {
    if (!item.read) {
      await api.post(`/api/v1/me/notifications/${encodeURIComponent(item.id)}/read`);
      if (disposed || current !== version) return;
      item.read = true;
      unread.value = Math.max(0, unread.value - 1);
    }
    // 写入期间已关闭或重新打开面板时，只更新已读状态。
    if (!open.value || panel.value !== activePanel) return;
    if (link && link !== route.fullPath) await navigateTo(link, { external: !link.startsWith("/") });
    if (panel.value === activePanel) close(true);
  } catch (failure) {
    showActionError(current, failure);
  } finally {
    marking.value = "";
  }
}

function date(value: string) {
  if (!Number.isFinite(Date.parse(value))) return "时间未记录";
  return dateFormat.format(new Date(value));
}

function close(restore = false) {
  if (!open.value) return;
  open.value = false;
  if (restore) trigger.value?.focus({ preventScroll: true });
}

function outside(event: Event) {
  if (open.value && !wrapper.value?.contains(event.target as Node)) close();
}

async function poll() {
  await load();
  if (!disposed) timer = window.setTimeout(poll, 60000);
}

watch(() => route.fullPath, () => close(true));
watch(() => auth.user.value?.id, () => {
  version++;
  close();
  items.value = [];
  unread.value = 0;
  error.value = "";
  loading.value = false;
  void load();
});
onMounted(() => {
  void poll();
  document.addEventListener("pointerdown", outside);
  document.addEventListener("focusin", outside);
});
onBeforeUnmount(() => {
  disposed = true;
  version++;
  if (timer) window.clearTimeout(timer);
  document.removeEventListener("pointerdown", outside);
  document.removeEventListener("focusin", outside);
});
</script>

<template>
  <div v-if="auth.user.value" ref="wrapper" class="site-notification-wrap" @keydown.esc.stop.prevent="close(true)">
    <button
      ref="trigger"
      type="button"
      class="header-notification"
      :class="{ active: open }"
      :aria-expanded="open"
      aria-controls="site-notifications"
      :aria-label="unread ? `通知，${unread} 条未读` : '通知'"
      @click.stop="toggle"
    >
      <SiteIcon name="bell" />
      <span v-if="hasUnread" class="site-notification-badge" aria-hidden="true">{{ unread > 9 ? "9+" : unread }}</span>
    </button>
    <Transition name="site-fade">
      <div
        v-if="open"
        id="site-notifications"
        ref="panel"
        class="site-notification-panel"
        role="region"
        aria-label="通知列表"
        tabindex="-1"
        @click.stop
      >
        <header>
          <div>
            <strong>通知</strong>
            <small v-if="items.length" role="status">{{ summary }}</small>
          </div>
          <div class="site-notification-head-actions">
            <button
              v-if="hasUnread"
              ref="readAllButton"
              type="button"
              class="site-notification-readall"
              :aria-disabled="busy"
              @click="markAllRead"
            >
              <SiteIcon name="check" :size="16" />{{ marking === "all" ? "更新中…" : "全部已读" }}
            </button>
            <button type="button" aria-label="关闭通知" @click="close(true)"><SiteIcon name="close" /></button>
          </div>
        </header>
        <div ref="list" class="site-notification-list" :aria-busy="busy">
          <div v-if="error" class="site-error" role="alert">
            <span>{{ error }}</span>
            <button type="button" :disabled="busy" @click="retry">重新读取通知</button>
          </div>
          <button
            v-for="item in items"
            :key="item.id"
            type="button"
            :aria-disabled="busy"
            :class="{ unread: !item.read }"
            @click="markRead(item)"
          >
            <span class="site-notification-dot" aria-hidden="true" />
            <span class="site-notification-copy">
              <span class="site-sr-only">{{ item.read ? "已读" : "未读" }}</span>
              <strong>{{ item.title }}</strong>
              <span v-if="item.body" class="site-notification-body">{{ item.body }}</span>
              <small>
                {{ date(item.createdAt) }}
                <span v-if="marking === item.id">更新中…</span>
                <SiteIcon v-else-if="notificationLink(item.link, studioBase)" name="arrow-right" :size="16" />
              </small>
            </span>
          </button>
          <div v-if="!items.length && !error" class="site-notification-empty" role="status">
            <SiteIcon :name="loading ? 'clock' : 'mail'" :size="28" />
            {{ loading ? "加载中…" : "暂时没有新通知" }}
          </div>
        </div>
      </div>
    </Transition>
  </div>
</template>

<style scoped>
.site-notification-wrap { position: relative; }
.header-notification {
  position: relative;
  display: grid;
  place-items: center;
  width: 40px;
  height: 40px;
  padding: 0;
  border: 0;
  border-radius: 50%;
  background: transparent;
  color: var(--public-ink-soft);
}

.header-notification:is(:hover, .active) {
  background: var(--public-violet-soft);
  color: var(--public-violet);
}

.header-notification .site-notification-badge {
  position: absolute;
  top: -2px;
  right: -3px;
  display: grid;
  place-items: center;
  min-width: 20px;
  height: 20px;
  padding: 0 4px;
  border: 2px solid var(--public-surface);
  border-radius: 12px;
  background: var(--public-coral);
  color: white;
  font-size: 12px;
  font-weight: 700;
  line-height: 16px;
}

.site-notification-wrap .site-notification-panel {
  position: absolute;
  z-index: 60;
  top: calc(100% + 12px);
  right: 0;
  display: flex;
  flex-direction: column;
  width: min(396px, calc(100vw - 32px));
  max-height: min(560px, calc(100dvh - 136px - env(safe-area-inset-bottom)));
  overflow: hidden;
  border: 1px solid var(--public-line);
  border-radius: var(--sp-panel-radius);
  background: var(--public-surface);
  color: var(--public-ink);
  box-shadow: var(--public-shadow);
  font-size: 14px;
  line-height: 1.6;
  overflow-wrap: anywhere;
}

.site-notification-panel:focus-visible,
.site-notification-list > button:focus-visible {
  outline: 2px solid var(--public-violet);
  outline-offset: -3px;
}

.site-notification-panel > header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  padding: 14px 16px;
  border-bottom: 1px solid var(--public-line);
  background: var(--public-cream);
}

.site-notification-panel header strong { display: block; font-size: 17px; }
.site-notification-panel small { color: var(--public-muted); font-size: 12px; }
.site-notification-head-actions { display: flex; flex: none; gap: 6px; }
.site-notification-head-actions button {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 4px;
  min-width: 40px;
  min-height: 40px;
  padding: 0 8px;
  border: 1px solid transparent;
  border-radius: var(--sp-field-radius);
  background: transparent;
  color: var(--public-ink-soft);
  font-size: 13px;
}

.site-notification-head-actions .site-notification-readall {
  color: var(--public-violet);
  font-weight: 600;
}

.site-notification-head-actions button:hover {
  border-color: var(--public-line);
  background: var(--public-surface);
}

.site-notification-panel button[aria-disabled="true"] { cursor: progress; }
.site-notification-list {
  min-height: 0;
  max-height: none;
  overflow-y: auto;
  overscroll-behavior: contain;
}

.site-notification-list .site-error { margin: 14px; padding: 14px; }
.site-notification-list > button {
  display: flex;
  align-items: flex-start;
  gap: 10px;
  width: 100%;
  padding: 16px;
  border: 0;
  background: transparent;
  text-align: left;
}

.site-notification-list > button + button { border-top: 1px solid var(--public-line); }
.site-notification-list > button.unread { background: var(--public-paper); }
.site-notification-list > button:is(:hover, :focus-visible) { background: var(--public-violet-soft); }
.site-notification-dot {
  flex: none;
  width: 8px;
  height: 8px;
  margin-top: 8px;
  border-radius: 50%;
}

.site-notification-list > button.unread .site-notification-dot { background: var(--public-coral); }
.site-notification-copy {
  display: grid;
  flex: 1;
  min-width: 0;
  gap: 4px;
  overflow-wrap: anywhere;
}

.site-notification-copy strong { font-size: 15px; }
.site-notification-body { white-space: pre-wrap; color: var(--public-ink-soft); line-height: 1.75; }
.site-notification-copy small {
  display: flex;
  align-items: center;
  justify-content: space-between;
  margin-top: 4px;
}

.site-notification-list .site-notification-empty {
  display: grid;
  justify-items: center;
  gap: 10px;
  padding: 36px 16px;
  color: var(--public-muted);
  font-size: 14px;
}

.site-notification-empty svg { color: var(--public-violet); }
.site-fade-leave-active { pointer-events: none; }

@media (max-width: 760px) {
  .site-notification-wrap { position: static; }
  .site-notification-wrap .site-notification-panel {
    inset: calc(100% + 6px) 14px auto;
    width: auto;
  }
}

@media (prefers-reduced-motion: no-preference) {
  .site-fade-enter-active, .site-fade-leave-active { transition: opacity .17s ease, transform .17s ease; }
  .site-fade-enter-from, .site-fade-leave-to { opacity: 0; transform: translateY(5px); }
}
</style>
