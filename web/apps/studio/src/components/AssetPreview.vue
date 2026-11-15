<script setup lang="ts">
import { ref, watch } from "vue";
import AppModal from "./AppModal.vue";
import AppIcon from "./AppIcon.vue";
import { mediaAvailable, mediaDate, mediaSize, mediaStatus } from "../lib/media-library";
import type { Asset } from "../types";

const props = defineProps<{ asset: Asset | null; downloading?: boolean; error?: string }>();
const emit = defineEmits<{ close: []; download: [asset: Asset] }>();
const failed = ref(false);
const attempt = ref(0);
watch(() => props.asset?.id, () => { failed.value = false; attempt.value = 0; });
</script>

<template>
  <AppModal :open="Boolean(asset)" :title="asset?.name || '素材预览'" width="960px" @close="emit('close')">
    <template v-if="asset">
      <p v-if="error" class="preview-error" role="alert">{{ error }}</p>
      <div class="asset-preview-meta"><span>{{ mediaStatus(asset.status) }}</span><span>{{ mediaSize(asset.size) }}</span><span>{{ asset.mimeType }}</span><span>上传于 {{ mediaDate(asset.createdAt) }}</span></div>
      <p v-if="!mediaAvailable(asset)" class="preview-message">当前素材不可预览。请查看审核状态。</p>
      <div v-else-if="failed" class="preview-message" role="alert"><AppIcon name="image" :size="28" /><strong>暂时无法读取这个文件</strong><p>文件地址可能已失效，或当前浏览器不支持该格式。</p><button class="secondary-button" @click="failed = false; attempt++">重新加载</button></div>
      <div v-else class="asset-preview-stage" :key="`${asset.id}-${attempt}`">
        <img v-if="asset.kind === 'image'" v-media-src="asset.url" :alt="asset.name" @error="failed = true" />
        <video v-else-if="asset.kind === 'video'" v-media-src="asset.url" controls playsinline preload="metadata" @error="failed = true" />
        <audio v-else-if="asset.kind === 'audio'" v-media-src="asset.url" controls preload="metadata" @error="failed = true" />
        <div v-else class="preview-message"><AppIcon name="file" :size="36" /><strong>文档素材</strong><p>下载后使用本地应用查看内容。</p></div>
      </div>
    </template>
    <template #footer><button class="secondary-button" @click="emit('close')">关闭</button><button v-if="asset && mediaAvailable(asset)" class="primary-button" :disabled="downloading" @click="emit('download', asset)"><AppIcon name="download" :size="16" />{{ downloading ? '下载中…' : '下载原文件' }}</button></template>
  </AppModal>
</template>

<style scoped>
.asset-preview-meta { display: flex; flex-wrap: wrap; gap: 8px 20px; color: var(--muted); font-size: var(--text-xs); margin-bottom: 20px; }
.asset-preview-stage { min-height: 200px; display: grid; place-items: center; padding: 16px; border-radius: var(--radius-sm); background: var(--paper); }
.asset-preview-stage img, .asset-preview-stage video { display: block; max-width: 100%; max-height: 65dvh; object-fit: contain; }
.asset-preview-stage audio { width: min(580px,100%); }
.preview-message { display: grid; justify-items: center; gap: 14px; padding: 36px 20px; color: var(--muted-strong); font-size: var(--text-sm); text-align: center; }
.preview-message p { margin: 0; line-height: 1.8; }
.preview-error { margin: 0 0 16px; padding: 14px; border-radius: 8px; color: #8b304a; background: var(--rose-soft); font-size: var(--text-sm); line-height: 1.7; }
</style>
