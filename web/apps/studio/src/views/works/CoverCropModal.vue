<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, reactive, ref, watch } from "vue";
import { formatApiError } from "@starpage/api-client";

import AppIcon from "../../components/AppIcon.vue";
import AppModal from "../../components/AppModal.vue";
import { api } from "../../lib/api";
import { mediaAvailable } from "../../lib/media-library";
import type { Asset } from "../../types";

const props = defineProps<{
  open: boolean;
  workTitle: string;
  coverUrl: string;
  ratio: string;
  saving: boolean;
  saveError?: string;
}>();

const emit = defineEmits<{ close: []; change: []; save: [file: File] }>();

const stage = ref<HTMLDivElement | null>(null);
const sourceImage = ref<HTMLImageElement | null>(null);
const sourceURL = ref("");
const sourceFailed = ref(false);
const imageVersion = ref(0);
const zoom = ref(1);
const offsetX = ref(0);
const offsetY = ref(0);
const baseScale = ref(1);
const drag = reactive({ pointerId: null as number | null, startX: 0, startY: 0, originX: 0, originY: 0 });
const stageSize = reactive({ width: 0, height: 0 });
const naturalSize = reactive({ width: 0, height: 0 });
const assets = ref<Asset[]>([]);
const loadingAssets = ref(false);
const assetError = ref("");
const assetLimit = ref(12);
const uploadingSource = ref(false);
const preparingSave = ref(false);
const message = ref("");
let resizeObserver: ResizeObserver | null = null;
let pickerVersion = 0;

const ratioPair = computed(() => {
  const [width, height] = props.ratio.split(":").map(Number);
  if (!Number.isFinite(width) || !Number.isFinite(height) || width <= 0 || height <= 0) return { width: 4, height: 3 };
  return { width, height };
});

const stageStyle = computed(() => {
  const value = ratioPair.value.width / ratioPair.value.height;
  return {
    aspectRatio: `${ratioPair.value.width} / ${ratioPair.value.height}`,
    width: `min(100%, ${420 * value}px, ${52 * value}dvh)`,
  };
});

const outputSize = computed(() => {
  const ratio = ratioPair.value.width / ratioPair.value.height;
  return {
    width: ratio >= 1 ? 1600 : Math.round(1600 * ratio),
    height: ratio >= 1 ? Math.round(1600 / ratio) : 1600,
  };
});

const imageStyle = computed(() => {
  if (!naturalSize.width || !naturalSize.height) return {};
  const scale = baseScale.value * zoom.value;
  return {
    width: `${naturalSize.width * scale}px`,
    height: `${naturalSize.height * scale}px`,
    transform: `translate(calc(-50% + ${offsetX.value}px), calc(-50% + ${offsetY.value}px))`,
  };
});

const imageAssets = computed(() => assets.value.filter(asset => asset.mimeType.startsWith("image/") && mediaAvailable(asset)));
const busy = computed(() => uploadingSource.value || preparingSave.value || props.saving);
const imageReady = computed(() => Boolean(
  sourceURL.value && sourceImage.value && !sourceFailed.value &&
  naturalSize.width && naturalSize.height && stageSize.width && stageSize.height,
));
const canSave = computed(() => imageReady.value && !busy.value);

watch(
  () => props.open,
  async (open) => {
    const version = ++pickerVersion;
    assets.value = [];
    assetError.value = "";
    assetLimit.value = 12;
    uploadingSource.value = false;
    preparingSave.value = false;
    loadingAssets.value = false;
    if (!open) {
      stopObserving();
      sourceURL.value = "";
      return;
    }
    setSource(props.coverUrl);
    await nextTick();
    if (version !== pickerVersion) return;
    startObserving();
    void loadAssets();
  },
  { immediate: true },
);

watch(
  () => props.coverUrl,
  (value) => {
    if (!props.open || value === sourceURL.value) return;
    setSource(value);
  },
);

watch(
  () => props.ratio,
  async () => {
    await nextTick();
    measureStage();
  },
);

function setSource(url: string) {
  drag.pointerId = null;
  message.value = "";
  if (url === sourceURL.value && imageReady.value) return;
  resetPosition();
  sourceURL.value = url;
  sourceFailed.value = false;
  imageVersion.value++;
  naturalSize.width = 0;
  naturalSize.height = 0;
  baseScale.value = 1;
}

function startObserving() {
  stopObserving();
  if (!stage.value) return;
  measureStage();
  if (typeof ResizeObserver === "undefined") return;
  resizeObserver = new ResizeObserver(measureStage);
  resizeObserver.observe(stage.value);
}

function stopObserving() {
  resizeObserver?.disconnect();
  resizeObserver = null;
}

function measureStage() {
  if (!stage.value) return;
  // 弹窗进场时有缩放，按布局尺寸换算构图，避免把动画比例计入导出。
  const style = getComputedStyle(stage.value);
  stageSize.width = parseFloat(style.width);
  stageSize.height = parseFloat(style.height);
  if (!naturalSize.width || !naturalSize.height || !stageSize.width || !stageSize.height) return;
  const previousScale = baseScale.value;
  baseScale.value = Math.max(stageSize.width / naturalSize.width, stageSize.height / naturalSize.height);
  offsetX.value *= baseScale.value / previousScale;
  offsetY.value *= baseScale.value / previousScale;
  clampOffsets();
}

function onImageLoad(event: Event) {
  const image = sourceImage.value;
  if (!image || image !== event.target) return;
  sourceFailed.value = false;
  naturalSize.width = image.naturalWidth;
  naturalSize.height = image.naturalHeight;
  measureStage();
}

function onImageError(event: Event) {
  if (event.target !== sourceImage.value) return;
  naturalSize.width = 0;
  naturalSize.height = 0;
  sourceFailed.value = true;
}

function clampOffsets() {
  const scale = baseScale.value * zoom.value;
  if (!scale || !naturalSize.width || !naturalSize.height || !stageSize.width || !stageSize.height) return;
  const maxX = Math.max(0, (naturalSize.width * scale - stageSize.width) / 2);
  const maxY = Math.max(0, (naturalSize.height * scale - stageSize.height) / 2);
  offsetX.value = Math.min(maxX, Math.max(-maxX, offsetX.value));
  offsetY.value = Math.min(maxY, Math.max(-maxY, offsetY.value));
}

function setZoom(event: Event) {
  zoom.value = Number((event.target as HTMLInputElement).value);
  clampOffsets();
}

function resetPosition() {
  zoom.value = 1;
  offsetX.value = 0;
  offsetY.value = 0;
}

function nudgeImage(event: KeyboardEvent) {
  if (!canSave.value) return;
  const step = event.shiftKey ? 10 : 1;
  switch (event.key) {
    case "ArrowLeft": offsetX.value -= step; break;
    case "ArrowRight": offsetX.value += step; break;
    case "ArrowUp": offsetY.value -= step; break;
    case "ArrowDown": offsetY.value += step; break;
    default: return;
  }
  event.preventDefault();
  clampOffsets();
}

function startDrag(event: PointerEvent) {
  if (!canSave.value || !event.isPrimary || event.button !== 0 || drag.pointerId !== null) return;
  drag.pointerId = event.pointerId;
  drag.startX = event.clientX;
  drag.startY = event.clientY;
  drag.originX = offsetX.value;
  drag.originY = offsetY.value;
  stage.value?.focus({ preventScroll: true });
  stage.value?.setPointerCapture(event.pointerId);
  event.preventDefault();
}

function moveDrag(event: PointerEvent) {
  if (drag.pointerId !== event.pointerId || !canSave.value) return;
  offsetX.value = drag.originX + event.clientX - drag.startX;
  offsetY.value = drag.originY + event.clientY - drag.startY;
  clampOffsets();
}

function endDrag(event: PointerEvent) {
  if (drag.pointerId !== event.pointerId) return;
  drag.pointerId = null;
  if (stage.value?.hasPointerCapture(event.pointerId)) stage.value.releasePointerCapture(event.pointerId);
}

async function loadAssets() {
  if (loadingAssets.value || !props.open) return;
  const version = pickerVersion;
  loadingAssets.value = true;
  assetError.value = "";
  try {
    const result = await api.get<Asset[]>("/api/v1/media/assets");
    if (version !== pickerVersion) return;
    // 列表返回前可能已完成上传，保留本次刚选用的素材。
    const added = new Set(assets.value.map(asset => asset.id));
    assets.value = [...assets.value, ...result.filter(asset => !added.has(asset.id))];
  } catch (error) {
    if (version === pickerVersion) assetError.value = formatApiError(error);
  } finally {
    if (version === pickerVersion) loadingAssets.value = false;
  }
}

async function uploadSource(event: Event) {
  const input = event.target as HTMLInputElement;
  const file = input.files?.[0];
  input.value = "";
  if (!file || busy.value) return;
  emit("change");
  if (!file.type.startsWith("image/")) {
    message.value = "请选择图片文件。";
    return;
  }
  uploadingSource.value = true;
  message.value = "";
  const version = pickerVersion;
  try {
    const asset = await api.upload<Asset>("/api/v1/media/uploads", file);
    if (version !== pickerVersion) return;
    assets.value = [asset, ...assets.value.filter((item) => item.id !== asset.id)];
    setSource(asset.url);
  } catch (error) {
    if (version === pickerVersion) message.value = formatApiError(error);
  } finally {
    if (version === pickerVersion) uploadingSource.value = false;
  }
}

function chooseAsset(asset: Asset) {
  if (busy.value) return;
  emit("change");
  setSource(asset.url);
}

async function saveCrop() {
  if (busy.value) return;
  const version = pickerVersion;
  measureStage();
  const image = sourceImage.value;
  const scale = baseScale.value * zoom.value;
  if (!image || !naturalSize.width || !naturalSize.height || !stageSize.width || !stageSize.height || !scale) {
    message.value = "请先选择一张图片。";
    return;
  }
  preparingSave.value = true;
  message.value = "";
  try {
    const sourceWidth = stageSize.width / scale;
    const sourceHeight = stageSize.height / scale;
    const sourceX = (naturalSize.width - sourceWidth) / 2 - offsetX.value / scale;
    const sourceY = (naturalSize.height - sourceHeight) / 2 - offsetY.value / scale;
    const { width: targetWidth, height: targetHeight } = outputSize.value;
    const canvas = document.createElement("canvas");
    canvas.width = targetWidth;
    canvas.height = targetHeight;
    const context = canvas.getContext("2d");
    if (!context) throw new Error("浏览器无法创建图片画布");
    context.imageSmoothingEnabled = true;
    context.imageSmoothingQuality = "high";
    context.drawImage(
      image,
      Math.max(0, sourceX),
      Math.max(0, sourceY),
      Math.min(sourceWidth, naturalSize.width),
      Math.min(sourceHeight, naturalSize.height),
      0,
      0,
      targetWidth,
      targetHeight,
    );
    const blob = await new Promise<Blob>((resolve, reject) => {
      canvas.toBlob((result) => (result ? resolve(result) : reject(new Error("封面导出失败"))), "image/jpeg", 0.9);
    });
    if (version === pickerVersion) emit("save", new File([blob], `cover-${Date.now()}.jpg`, { type: "image/jpeg" }));
  } catch (error) {
    if (version !== pickerVersion) return;
    message.value = error instanceof DOMException && error.name === "SecurityError"
      ? "封面图片不允许浏览器裁剪，请重新上传后再保存。"
      : formatApiError(error);
  } finally {
    if (version === pickerVersion) preparingSave.value = false;
  }
}

onBeforeUnmount(() => {
  pickerVersion++;
  stopObserving();
});
</script>

<template>
  <AppModal :open="open" title="裁剪封面" width="884px" :closable="!saving && !preparingSave" @close="emit('close')">
    <div class="cover-crop-layout">
      <div class="cover-crop-canvas">
        <div class="cover-crop-head">
          <h3 :title="workTitle">{{ workTitle }}</h3>
          <span class="cover-crop-ratio">{{ ratioPair.width }}:{{ ratioPair.height }}</span>
        </div>
        <div class="cover-crop-mat">
          <div
            ref="stage"
            class="cover-crop-stage"
            :class="{ dragging: drag.pointerId !== null, ready: canSave, empty: !sourceURL }"
            :style="stageStyle"
            role="group"
            aria-label="封面取景框"
            aria-describedby="crop-position-hint"
            :tabindex="canSave ? 0 : -1"
            @keydown="nudgeImage"
            @pointerdown="startDrag"
            @pointermove="moveDrag"
            @pointerup="endDrag"
            @pointercancel="endDrag"
            @lostpointercapture="endDrag"
          >
            <img
              v-if="sourceURL"
              :key="imageVersion"
              ref="sourceImage"
              v-media-src="sourceURL"
              :alt="`${workTitle} 封面预览`"
              crossorigin="anonymous"
              draggable="false"
              :style="imageStyle"
              @load="onImageLoad"
              @error="onImageError"
            />
            <div v-if="!sourceURL" class="cover-crop-placeholder">
              <AppIcon name="image" :size="30" />
              <strong>选择图片后在这里构图</strong>
            </div>
            <div v-else-if="sourceFailed" class="cover-crop-placeholder" role="alert">
              <strong>图片加载失败</strong>
              <button class="secondary-button" :disabled="busy" @click="setSource(sourceURL)">重新加载图片</button>
            </div>
            <div v-else-if="!imageReady" class="cover-crop-placeholder" role="status">正在加载图片…</div>
            <div v-else class="cover-crop-grid" aria-hidden="true"><i /><i /><i /><i /></div>
          </div>
        </div>
        <p id="crop-position-hint" class="cover-crop-hint">拖动图片调整构图，或选中取景框后用方向键微调。</p>
        <div class="cover-crop-actions">
          <label class="cover-crop-field">
            <span>缩放</span>
            <input
              type="range" min="1" max="3" step="0.01" :value="zoom" :disabled="!canSave"
              :aria-valuetext="`${Math.round(zoom * 100)}%`" @input="setZoom"
            />
            <span aria-hidden="true">{{ Math.round(zoom * 100) }}%</span>
          </label>
          <button class="secondary-button" :disabled="!canSave" @click="resetPosition">
            <AppIcon name="refresh" :size="15" /> 重置位置
          </button>
        </div>
      </div>

      <aside class="cover-crop-side" aria-label="封面图片来源">
        <label class="cover-upload-button" :class="{ disabled: busy }">
          <AppIcon name="upload" :size="18" /> {{ uploadingSource ? "上传中…" : "上传新图" }}
          <input type="file" accept="image/*" :disabled="busy" @change="uploadSource" />
        </label>
        <p class="cover-crop-hint">支持 JPG、PNG、WebP 和 GIF。</p>
        <div class="cover-asset-picker">
          <div class="cover-asset-head">
            <strong>素材库</strong>
            <span v-if="!loadingAssets && !assetError">{{ imageAssets.length }} 张图片</span>
          </div>
          <div v-if="loadingAssets" class="cover-asset-grid" role="status" aria-label="正在加载素材">
            <span v-for="i in 8" :key="i" class="skeleton" />
          </div>
          <div v-else-if="assetError" class="cover-asset-error" role="alert">
            <p>{{ assetError }}</p>
            <button class="secondary-button" :disabled="busy" @click="loadAssets">重新加载素材</button>
          </div>
          <template v-else-if="imageAssets.length">
            <div class="cover-asset-grid">
              <button
                v-for="asset in imageAssets.slice(0, assetLimit)"
                :key="asset.id"
                type="button"
                :class="{ active: sourceURL === asset.url }"
                :aria-label="`使用素材 ${asset.name}`"
                :aria-pressed="sourceURL === asset.url"
                :title="asset.name"
                :disabled="busy"
                @click="chooseAsset(asset)"
              >
                <img v-media-src="asset.thumbUrl || asset.url" :alt="asset.name" loading="lazy" />
                <span v-if="sourceURL === asset.url"><AppIcon name="check" :size="14" /></span>
              </button>
            </div>
            <button v-if="imageAssets.length > assetLimit" class="text-button" :disabled="busy" @click="assetLimit += 12">显示更多图片</button>
          </template>
          <p v-else class="cover-asset-empty">素材库还没有可用图片。</p>
        </div>
      </aside>
    </div>
    <template #footer>
      <div class="cover-crop-footer">
        <p v-if="message || saveError" class="cover-crop-message" role="alert">{{ message || saveError }}</p>
        <span>{{ outputSize.width }} × {{ outputSize.height }} 像素 · JPEG</span>
        <button class="secondary-button" :disabled="saving || preparingSave" @click="emit('close')">取消</button>
        <button class="primary-button" :disabled="!canSave" @click="saveCrop">
          {{ preparingSave ? "生成中…" : saving ? "保存中…" : "保存封面" }}
        </button>
      </div>
    </template>
  </AppModal>
</template>

<style scoped>
.cover-crop-layout {
  display: grid;
  grid-template-columns: minmax(0, 1.8fr) minmax(240px, 1fr);
  align-items: start;
  gap: 24px;
  color: var(--sp-ink);
  font-size: var(--text-sm);
}
.cover-crop-canvas, .cover-crop-side { min-width: 0; }
.cover-crop-head, .cover-asset-head, .cover-crop-actions, .cover-crop-field, .cover-crop-footer {
  display: flex;
  align-items: center;
  gap: 10px;
}
.cover-crop-head, .cover-asset-head { justify-content: space-between; margin-bottom: 12px; }
.cover-crop-head h3 { margin: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; font-size: 17px; }
.cover-crop-ratio {
  padding: 3px 9px;
  border-radius: 8px;
  background: var(--sp-accent-soft);
  color: var(--sp-accent-active);
  font-size: 13px;
  font-weight: 600;
}
.cover-crop-mat { display: grid; place-items: center; padding: 12px; border-radius: var(--sp-panel-radius); background: var(--sp-canvas); }
.cover-crop-stage {
  position: relative;
  overflow: hidden;
  border-radius: 9px;
  background: #e6ebf5;
  box-shadow: inset 0 0 0 1px var(--sp-line);
  user-select: none;
}
.cover-crop-stage.ready { cursor: grab; touch-action: none; }
.cover-crop-stage.dragging { cursor: grabbing; }
.cover-crop-stage > img {
  position: absolute;
  left: 50%;
  top: 50%;
  max-width: none;
  max-height: none;
  pointer-events: none;
}
.cover-crop-placeholder {
  position: absolute;
  inset: 0;
  display: grid;
  place-content: center;
  justify-items: center;
  gap: 10px;
  padding: 8px;
  background: #e6ebf5;
  color: var(--sp-secondary);
  font-size: 13px;
  text-align: center;
}
.cover-crop-grid { position: absolute; inset: 0; pointer-events: none; box-shadow: inset 0 0 0 1px rgb(255 255 255 / 85%); }
.cover-crop-grid i { position: absolute; background: rgb(255 255 255 / 45%); }
.cover-crop-grid i:nth-child(-n+2) { top: 0; bottom: 0; width: 1px; }
.cover-crop-grid i:nth-child(1) { left: 33.333%; }
.cover-crop-grid i:nth-child(2) { left: 66.666%; }
.cover-crop-grid i:nth-child(n+3) { left: 0; right: 0; height: 1px; }
.cover-crop-grid i:nth-child(3) { top: 33.333%; }
.cover-crop-grid i:nth-child(4) { top: 66.666%; }
.cover-crop-hint, .cover-asset-head span, .cover-crop-footer > span { font-size: 13px; color: var(--sp-secondary); }
.cover-crop-hint { line-height: 1.65; margin: 8px 0 0; }
.cover-crop-actions { margin-top: 14px; gap: 16px; }
.cover-crop-field { flex: 1; min-width: 0; }
.cover-crop-field span { flex: none; font-weight: 600; }
.cover-crop-field span:last-child { min-width: 5ch; text-align: right; color: var(--sp-accent-active); }
.cover-crop-field input { flex: 1; min-width: 0; height: 38px; margin: 0; accent-color: var(--sp-accent); }
.cover-crop-actions button { padding-inline: 12px; font-size: 13px; min-height: 40px; }
.cover-upload-button {
  position: relative;
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 8px;
  min-height: 46px;
  border: 1px dashed var(--sp-accent);
  border-radius: var(--sp-field-radius);
  color: var(--sp-accent-active);
  background: var(--sp-accent-soft);
  font-weight: 600;
  cursor: pointer;
}
.cover-upload-button:hover { border-style: solid; }
.cover-upload-button input { position: absolute; inset: 0; width: 100%; height: 100%; opacity: 0; cursor: inherit; }
.cover-asset-picker { margin-top: 18px; padding-top: 16px; border-top: 1px solid var(--sp-line); }
.cover-asset-grid {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: 8px;
  padding: 4px;
  margin: -4px;
  max-height: 270px;
  overflow-y: auto;
}
.cover-asset-grid .skeleton, .cover-asset-grid button { aspect-ratio: 1; border-radius: 9px; }
.cover-asset-grid button {
  position: relative;
  min-width: 0;
  overflow: hidden;
  padding: 0;
  border: 1px solid var(--sp-line);
  color: var(--sp-secondary);
  background: var(--sp-canvas);
  font-size: var(--text-xs);
  cursor: pointer;
}
.cover-asset-grid button.active, .cover-asset-grid button:hover { border-color: var(--sp-accent); }
.cover-asset-grid button.active { box-shadow: 0 0 0 1px var(--sp-accent); }
.cover-asset-grid img { display: block; width: 100%; height: 100%; object-fit: cover; }
.cover-asset-grid button span {
  position: absolute;
  right: 3px;
  bottom: 3px;
  padding: 2px;
  border-radius: 50%;
  background: var(--sp-accent);
  color: white;
}
.cover-asset-picker .text-button { margin-top: 8px; min-height: 38px; font-size: 13px; }
.cover-asset-empty { margin: 0; padding: 20px 10px; text-align: center; color: var(--sp-secondary); background: var(--sp-canvas); border-radius: 10px; }
.cover-crop-footer { width: 100%; min-width: 0; flex-wrap: wrap; justify-content: flex-end; }
.cover-crop-footer > span { margin-right: auto; }
.cover-crop-message, .cover-asset-error {
  flex-basis: 100%;
  margin: 0;
  padding: 10px 12px;
  border-radius: 10px;
  color: #96283c;
  background: var(--rose-soft);
  font-size: 13px;
  overflow-wrap: anywhere;
}
.cover-asset-error p { margin: 0 0 8px; }
.cover-upload-button.disabled, .cover-asset-grid button:disabled { cursor: not-allowed; opacity: .6; }
.cover-upload-button:focus-within, :focus-visible { outline: 2px solid var(--sp-accent); outline-offset: 2px; }
@media (max-width: 740px) {
  .cover-crop-layout { grid-template-columns: minmax(0, 1fr); gap: 18px; }
  .cover-crop-mat { padding: 8px; }
  .cover-crop-actions { gap: 8px; flex-wrap: wrap; }
  .cover-crop-actions button { padding-inline: 8px; }
  .cover-crop-field { min-width: min(100%, 165px); gap: 6px; }
  .cover-asset-grid { grid-template-columns: repeat(auto-fill, minmax(58px, 1fr)); }
}
@media (max-width: 480px) {
  .cover-crop-footer > span { flex-basis: 100%; }
  .cover-crop-footer button { flex: 1; }
}
@media (prefers-reduced-motion: reduce) {
  .skeleton::after { animation: none; }
}
</style>
