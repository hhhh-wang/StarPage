<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from "vue";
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
const open = ref(false);
const loading = ref(false);
const items = ref<Notification[]>([]);
const unread = ref(0);
const error = ref("");
const marking = ref("");
const wrapper = ref<HTMLElement | null>(null);
const trigger = ref<HTMLButtonElement | null>(null);
const studioBase = String(useRuntimeConfig().public.studioBase);
let timer: number | undefined;
let disposed = false;
let version = 0;

const hasUnread = computed(() => unread.value > 0);

async function load() {
  if (!auth.user.value || loading.value || marking.value || disposed || document.visibilityState === "hidden") return;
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
  open.value = !open.value;
  if (open.value) await load();
}

async function markAllRead() {
  if (marking.value || loading.value) return;
  marking.value = "all"; error.value = ""; const current = ++version;
  try {
    await api.post("/api/v1/me/notifications/read-all");
    if (disposed || current !== version) return;
    items.value = items.value.map((item) => ({ ...item, read: true }));
    unread.value = 0;
    toast.success("已将全部通知标为已读");
  } catch (failure) { if (!disposed && current === version) error.value = formatApiError(failure); }
  finally { marking.value = ""; }
}

async function markRead(item: Notification) {
  if (marking.value || loading.value) return;
  const link = notificationLink(item.link, studioBase);
  if (item.read) {
    if (link) await navigateTo(link, { external: !link.startsWith("/") });
    open.value = false;
    return;
  }
  marking.value = item.id; error.value = ""; const current = ++version;
  try {
    await api.post(`/api/v1/me/notifications/${item.id}/read`);
    if (disposed || current !== version) return;
    item.read = true;
    unread.value = Math.max(0, unread.value - 1);
    if (link) await navigateTo(link, { external: !link.startsWith("/") });
    open.value = false;
  } catch (failure) { if (!disposed && current === version) error.value = formatApiError(failure); }
  finally { marking.value = ""; }
}

function date(value: string) {
  if (!Number.isFinite(Date.parse(value))) return "时间未记录";
  return new Intl.DateTimeFormat("zh-CN", { month: "short", day: "numeric", hour: "2-digit", minute: "2-digit" }).format(new Date(value));
}

function close(restore = false) { open.value = false; if (restore) trigger.value?.focus(); }
function outside(event: PointerEvent) { if (!wrapper.value?.contains(event.target as Node)) close(); }
async function poll() { await load(); if (!disposed) timer = window.setTimeout(poll, 60000); }
watch(() => auth.user.value?.id, () => { version++; items.value = []; unread.value = 0; open.value = false; loading.value = false; void load(); });
onMounted(() => { void poll(); document.addEventListener("pointerdown", outside); });
onBeforeUnmount(() => {
  disposed = true; version++;
  if (timer) window.clearTimeout(timer);
  document.removeEventListener("pointerdown", outside);
});
</script>

<template>
  <div v-if="auth.user.value" ref="wrapper" class="site-notification-wrap" @keydown.esc.prevent="close(true)">
    <button ref="trigger" class="header-notification" :class="{ active: open }" :aria-expanded="open" aria-controls="site-notifications" :aria-label="unread ? `通知，${unread} 条未读` : '通知'" @click.stop="toggle">
      <SiteIcon name="bell" :size="18" />
      <span v-if="hasUnread" class="site-notification-badge">{{ unread > 9 ? "9+" : unread }}</span>
    </button>
    <Transition name="site-fade">
      <div v-if="open" id="site-notifications" class="site-notification-panel" role="region" aria-label="通知列表" @click.stop>
        <header>
          <div><strong>通知</strong><small>{{ error ? '更新失败，以下为上次记录' : loading ? '正在读取' : hasUnread ? `${unread} 条未读` : '全部已读' }}</small></div>
          <div class="site-notification-head-actions"><button v-if="hasUnread" class="site-notification-readall" :disabled="!!marking || loading" @click="markAllRead">{{ marking === 'all' ? '更新中…' : '全部已读' }}</button><button aria-label="关闭通知" @click="close(true)"><SiteIcon name="close" :size="18" /></button></div>
        </header>
        <div v-if="error" class="site-error" role="alert"><span>{{ error }}</span><button :disabled="loading || !!marking" @click="load">重新读取通知</button></div>
        <div v-if="loading" class="site-notification-empty" role="status">加载中…</div>
        <div v-else-if="items.length" class="site-notification-list">
          <button v-for="item in items" :key="item.id" :disabled="!!marking" :class="{ unread: !item.read }" @click="markRead(item)">
            <span class="site-notification-dot" />
            <div>
              <strong>{{ item.title }}</strong>
              <p>{{ item.body }}</p>
              <small>{{ date(item.createdAt) }}</small>
            </div>
          </button>
        </div>
        <div v-else-if="!error" class="site-notification-empty">暂时没有新通知</div>
      </div>
    </Transition>
  </div>
</template>
