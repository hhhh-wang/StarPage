<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from "vue";

import SiteIcon from "./SiteIcon.vue";
import { useSiteApi, useSiteAuth } from "~/composables/useSiteApi";
import { useSiteToast } from "~/composables/useSiteToast";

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
let timer: number | undefined;

const hasUnread = computed(() => unread.value > 0);

async function load() {
  if (!auth.user.value) return;
  loading.value = true;
  try {
    const response = await api.get<{ items: Notification[]; unread: number }>("/api/v1/me/notifications");
    items.value = response.items ?? [];
    unread.value = response.unread ?? 0;
  } catch {
    items.value = [];
    unread.value = 0;
  } finally {
    loading.value = false;
  }
}

async function toggle() {
  open.value = !open.value;
  if (open.value) await load();
}

async function markAllRead() {
  try {
    await api.post("/api/v1/me/notifications/read-all");
    items.value = items.value.map((item) => ({ ...item, read: true }));
    unread.value = 0;
    toast.success("已将全部通知标为已读");
  } catch {
    toast.error("操作失败，请稍后重试");
  }
}

async function markRead(item: Notification) {
  if (item.read) {
    if (item.link) await navigateTo(item.link);
    open.value = false;
    return;
  }
  try {
    await api.post(`/api/v1/me/notifications/${item.id}/read`);
    item.read = true;
    unread.value = Math.max(0, unread.value - 1);
    if (item.link) await navigateTo(item.link);
    open.value = false;
  } catch {
    // 标记失败时保持列表状态，用户可再次点击重试。
  }
}

function date(value: string) {
  return new Intl.DateTimeFormat("zh-CN", { month: "short", day: "numeric", hour: "2-digit", minute: "2-digit" }).format(new Date(value));
}

onMounted(() => {
  void auth.load().then(load);
  timer = window.setInterval(load, 60000);
});
onBeforeUnmount(() => {
  if (timer) window.clearInterval(timer);
});
</script>

<template>
  <div v-if="auth.user.value" class="site-notification-wrap">
    <button class="header-notification" :class="{ active: open }" aria-label="通知" @click.stop="toggle">
      <SiteIcon name="bell" :size="18" />
      <span v-if="hasUnread" class="site-notification-badge">{{ unread > 9 ? "9+" : unread }}</span>
    </button>
    <Transition name="site-fade">
      <div v-if="open" class="site-notification-panel" @click.stop>
        <header>
          <div><strong>通知</strong><small>{{ hasUnread ? `${unread} 条未读` : "全部已读" }}</small></div>
          <div class="site-notification-head-actions"><button v-if="hasUnread" class="site-notification-readall" @click="markAllRead">全部已读</button><button aria-label="关闭" @click="open = false"><SiteIcon name="close" :size="16" /></button></div>
        </header>
        <div v-if="loading" class="site-notification-empty">加载中…</div>
        <div v-else-if="items.length" class="site-notification-list">
          <button v-for="item in items" :key="item.id" :class="{ unread: !item.read }" @click="markRead(item)">
            <span class="site-notification-dot" />
            <div>
              <strong>{{ item.title }}</strong>
              <p>{{ item.body }}</p>
              <small>{{ date(item.createdAt) }}</small>
            </div>
          </button>
        </div>
        <div v-else class="site-notification-empty">暂时没有新通知</div>
      </div>
    </Transition>
  </div>
</template>
