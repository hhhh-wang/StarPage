<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from "vue";
import SiteDialog from "./SiteDialog.vue";
import SiteIcon from "./SiteIcon.vue";
import { useSiteApi } from "~/composables/useSiteApi";

type ShareConfig = { shareEnabled?: boolean; shareChannels?: string[] };

const props = defineProps<{ open: boolean; title: string; summary?: string; path: string }>();
const emit = defineEmits<{ close: [] }>();
const api = useSiteApi();
const config = ref<ShareConfig | null>(null);
const loading = ref(false);
const error = ref("");
const url = ref("");
const shareTitle = ref<HTMLElement | null>(null);
const linkField = ref<HTMLInputElement | null>(null);
const nativeSupported = ref(false);
const activeAction = ref<"native" | "link" | null>(null);
const sharing = computed(() => activeAction.value !== null);
const message = ref("");
const canceled = ref(false);
const allowed = computed(() => props.open && !loading.value && !error.value && config.value?.shareEnabled === true);
const channels = computed(() => config.value?.shareChannels ?? []);
const hasNative = computed(() => channels.value.includes("native"));
const hasLink = computed(() => channels.value.includes("link"));
let version = 0;

async function load() {
  if (!props.open || loading.value || sharing.value) return;
  const current = version;
  if (error.value) shareTitle.value?.focus({ preventScroll: true });
  loading.value = true;
  error.value = "";
  try {
    const value = await api.get<{ site: ShareConfig }>("/api/v1/public/config");
    if (current === version) config.value = value.site;
  } catch {
    if (current === version) error.value = "分享配置暂时无法读取，请重试。";
  } finally {
    if (current === version) loading.value = false;
  }
}

async function share(native: boolean) {
  if (sharing.value || !allowed.value) return;
  if (native ? !hasNative.value || !nativeSupported.value : !hasLink.value) return;
  const current = version;
  activeAction.value = native ? "native" : "link";
  message.value = "";
  canceled.value = false;
  try {
    if (native) {
      await navigator.share({ title: props.title, text: props.summary, url: url.value });
    } else {
      await navigator.clipboard.writeText(url.value);
      if (current === version) message.value = "链接已复制。";
    }
  } catch (failure) {
    if (current !== version) return;
    if (native && failure && typeof failure === "object" && "name" in failure && failure.name === "AbortError") {
      canceled.value = true;
      return;
    }
    message.value = "分享未完成，可选中链接手动复制。";
    linkField.value?.focus();
    linkField.value?.select();
  } finally {
    if (current === version) activeAction.value = null;
  }
}

function reset() {
  version++;
  config.value = null;
  error.value = "";
  message.value = "";
  canceled.value = false;
  activeAction.value = null;
  loading.value = false;
  if (!props.open) return;
  url.value = `${window.location.origin}${props.path}`;
  nativeSupported.value = typeof navigator.share === "function";
  void load();
}

onMounted(reset);
watch([() => props.open, () => props.path], reset);
onBeforeUnmount(() => { version++; });
</script>

<template>
  <SiteDialog :open="open" title="分享内容" :busy="sharing" @close="emit('close')">
    <div class="editorial-dialog content-share">
      <p ref="shareTitle" class="share-title" tabindex="-1">{{ title }}</p>
      <p v-if="loading" class="site-help" role="status">正在读取分享方式…</p>
      <div v-else-if="error" class="site-error" role="alert">
        <span>{{ error }}</span>
        <button type="button" @click="load">重试</button>
      </div>
      <p v-else-if="!allowed" class="site-help" role="status">当前站点未开放内容分享。</p>
      <template v-else>
        <label>
          内容链接
          <input
            ref="linkField"
            :value="url"
            readonly
            dir="ltr"
            @focus="linkField?.select()"
            @click="linkField?.select()"
          />
        </label>
        <div v-if="hasNative || hasLink" class="editorial-actions">
          <button
            v-if="hasNative"
            type="button"
            :class="{ 'editorial-primary': !hasLink && nativeSupported }"
            :disabled="!nativeSupported"
            :aria-disabled="sharing || !nativeSupported"
            @click="share(true)"
          >
            <SiteIcon name="share" :size="18" />
            {{ activeAction === "native" ? "正在分享…" : "设备分享" }}
          </button>
          <button v-if="hasLink" type="button" class="editorial-primary" :aria-disabled="sharing" @click="share(false)">
            {{ activeAction === "link" ? "正在复制…" : "复制链接" }}
          </button>
        </div>
        <p v-if="message" class="site-help" role="status">{{ message }}</p>
        <p v-else-if="canceled" class="site-help" role="status">已取消设备分享。</p>
        <p v-else-if="!hasLink && (!hasNative || !nativeSupported)" class="site-help">
          当前设备没有可用分享方式，可选中链接手动复制。
        </p>
        <p v-else-if="hasNative && !nativeSupported" class="site-help">当前设备不支持设备分享，可复制链接。</p>
      </template>
    </div>
  </SiteDialog>
</template>

<style scoped>
.content-share {
  grid-template-columns: minmax(0, 1fr);
  gap: 16px;
}

.content-share p, .content-share .site-error { margin: 0; }
.share-title {
  color: var(--public-ink);
  font-size: 17px;
  font-weight: 600;
  line-height: 1.6;
  overflow-wrap: anywhere;
}
.share-title:focus-visible { outline: 2px solid var(--public-violet); outline-offset: 4px; }

.content-share label { gap: 6px; color: var(--public-ink-soft); font-weight: 600; }
.content-share input {
  width: 100%;
  min-width: 0;
  border-radius: var(--sp-field-radius);
  background: var(--public-paper);
  font-size: 16px;
  font-weight: 400;
}

.content-share input:focus { border-color: var(--public-violet); background: var(--public-surface); }
.content-share .editorial-actions { gap: 10px; justify-content: flex-end; }
.content-share button { min-height: 44px; border-radius: var(--sp-field-radius); font-weight: 600; }
.content-share button[aria-disabled="true"]:enabled { cursor: progress; }
.content-share button:not([aria-disabled="true"]):hover { border-color: var(--public-violet); color: var(--public-violet); }
.content-share .editorial-primary:not([aria-disabled="true"]):hover { background: var(--sp-accent-active); color: white; }

@media (max-width: 540px) {
  .content-share .editorial-actions button { flex: 1 1 118px; }
}
</style>
