<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from "vue";

import AppModal from "./AppModal.vue";
import AppIcon from "./AppIcon.vue";
import { mediaAvailable, mediaDate, mediaSize, mediaStatus } from "../lib/media-library";
import type { Asset } from "../types";

const props = defineProps<{ asset: Asset | null; downloading?: boolean; error?: string }>();
const emit = defineEmits<{ close: []; download: [asset: Asset] }>();
const visual = computed(() => props.asset?.kind === "image" || props.asset?.kind === "video");
const player = ref<HTMLMediaElement | null>(null);
const failed = ref(false);
const loaded = ref(false);
const originalSize = ref(false);

function resetPreview() {
  player.value?.pause();
  failed.value = false;
  loaded.value = false;
  originalSize.value = false;
}

watch([() => props.asset?.id, () => props.asset?.url, () => props.asset && mediaAvailable(props.asset)], resetPreview);
onBeforeUnmount(() => player.value?.pause());
</script>

<template>
  <AppModal
    :open="Boolean(asset)" :title="asset?.name || '素材预览'" :width="visual ? '960px' : '640px'"
    @close="emit('close')"
  >
    <template #header>
      <h2 class="preview-title" :title="asset?.name">{{ asset?.name || '素材预览' }}</h2>
    </template>
    <template v-if="asset">
      <p v-if="error" class="preview-error" role="alert">{{ error }}</p>
      <div class="asset-preview-meta">
        <span class="badge" :class="asset.status">{{ mediaStatus(asset.status) }}</span>
        <span>{{ asset.mimeType }}</span>
        <span v-if="visual && asset.width && asset.height">{{ asset.width }} × {{ asset.height }}</span>
        <span>{{ mediaSize(asset.size) }}</span>
        <span>上传于 {{ mediaDate(asset.createdAt) }}</span>
        <button
          v-if="asset.kind === 'image' && loaded && !failed && mediaAvailable(asset)"
          class="text-button preview-size" :aria-pressed="originalSize" @click="originalSize = !originalSize"
        >
          <AppIcon :name="originalSize ? 'zoom-out' : 'maximize'" :size="16" />
          {{ originalSize ? '适应窗口' : '原始尺寸' }}
        </button>
      </div>

      <div v-if="!mediaAvailable(asset)" class="preview-message">
        <AppIcon name="lock" :size="32" />
        <strong>当前素材不可预览。请查看审核状态。</strong>
      </div>
      <div v-else-if="failed" class="preview-message" role="alert">
        <AppIcon name="file" :size="32" />
        <strong>暂时无法读取这个文件</strong>
        <p>文件地址可能已失效，或当前浏览器不支持该格式。</p>
        <button class="secondary-button" @click="resetPreview">重新加载</button>
      </div>
      <div v-else :key="asset.id" class="asset-preview-stage" :data-kind="asset.kind">
        <template v-if="asset.kind === 'image'">
          <span v-if="!loaded" class="preview-loading" role="status">正在加载原图…</span>
          <div v-show="loaded" class="preview-frame" :class="{ original: originalSize }" :tabindex="originalSize ? 0 : undefined">
            <img v-media-src="asset.url" :alt="asset.name" @load="loaded = true" @error="failed = true" />
          </div>
        </template>
        <video
          v-else-if="asset.kind === 'video'" ref="player" v-media-src="asset.url" :aria-label="`播放 ${asset.name}`"
          controls playsinline preload="metadata" tabindex="0" @error="failed = true"
        />
        <div v-else-if="asset.kind === 'audio'" class="preview-audio">
          <AppIcon name="music" :size="42" />
          <audio
            ref="player" v-media-src="asset.url" :aria-label="`试听 ${asset.name}`"
            controls preload="metadata" tabindex="0" @error="failed = true"
          />
        </div>
        <div v-else class="preview-message">
          <AppIcon name="file" :size="36" />
          <strong>文档素材</strong>
          <p>下载后使用本地应用查看内容。</p>
        </div>
      </div>
    </template>
    <template #footer>
      <button class="secondary-button" @click="emit('close')">关闭</button>
      <button v-if="asset && mediaAvailable(asset)" class="primary-button" :disabled="downloading" @click="emit('download', asset)">
        <AppIcon name="download" :size="17" />{{ downloading ? '下载中…' : '下载原文件' }}
      </button>
    </template>
  </AppModal>
</template>

<style scoped>
.preview-title {
  min-width: 0;
  display: -webkit-box;
  overflow: hidden;
  overflow-wrap: anywhere;
  -webkit-box-orient: vertical;
  -webkit-line-clamp: 3;
  line-height: 1.45;
}
.asset-preview-meta {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px 16px;
  margin-bottom: 16px;
  color: var(--muted-strong);
  font-size: 13px;
  overflow-wrap: anywhere;
}
.asset-preview-meta .badge { padding: 3px 9px; font-size: var(--text-xs); }
.asset-preview-meta .ready { color: #18674f; background: var(--green-soft); }
.asset-preview-meta .pending { color: #875407; }
.preview-size { margin-left: auto; min-height: 36px; padding-inline: 6px; border-radius: var(--radius-sm); }
.preview-size:hover { background: var(--violet-soft); }
.asset-preview-stage {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  place-items: center;
  min-height: 180px;
  border: 1px solid var(--line);
  border-radius: var(--radius-md);
  background: var(--paper);
}
.preview-loading { color: var(--muted-strong); font-size: var(--text-sm); }
.preview-frame {
  display: flex;
  width: 100%;
  max-height: 58dvh;
  overflow: auto;
  overscroll-behavior: contain;
  border-radius: inherit;
}
.preview-frame img { display: block; flex: none; margin: auto; max-width: 100%; max-height: 58dvh; object-fit: contain; }
.preview-frame.original img { max-width: none; max-height: none; }
.asset-preview-stage[data-kind="video"] { background: var(--ink); }
.asset-preview-stage video { display: block; width: 100%; max-height: 58dvh; border-radius: inherit; }
.preview-audio, .preview-message {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  justify-items: center;
  align-items: center;
  gap: 14px;
  width: 100%;
  padding: 32px 16px;
  color: var(--violet-strong);
  font-size: var(--text-sm);
  text-align: center;
}
.preview-audio { padding-inline: clamp(8px, 4vw, 32px); }
.preview-audio audio { width: 100%; min-width: 0; }
.preview-message strong { color: var(--ink); font-size: var(--text-md); }
.preview-message p { margin: 0; color: var(--muted-strong); line-height: 1.7; }
.preview-error {
  margin: 0 0 16px;
  padding: 12px 16px;
  border-radius: var(--radius-sm);
  color: #8b304a;
  background: var(--rose-soft);
  font-size: var(--text-sm);
  line-height: 1.7;
  overflow-wrap: anywhere;
}
:focus-visible { outline: 3px solid var(--violet); outline-offset: 2px; }
@media (max-width: 520px) {
  .asset-preview-meta { gap: 6px 12px; }
  .preview-size { margin-left: 0; }
  .preview-message { padding-inline: 10px; }
}
</style>
