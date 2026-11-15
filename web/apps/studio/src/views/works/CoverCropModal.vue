<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, reactive, ref, watch } from "vue";
import { formatApiError } from "@starpage/api-client";

import AppIcon from "../../components/AppIcon.vue";
import AppModal from "../../components/AppModal.vue";
import { api } from "../../lib/api";
import type { Asset } from "../../types";

const props = defineProps<{
  open: boolean;
  workTitle: string;
  coverUrl: string;
  ratio: string;
  saving: boolean;
}>();

const emit = defineEmits<{ close: []; save: [file: File] }>();

const stage = ref<HTMLDivElement | null>(null);
const sourceImage = ref<HTMLImageElement | null>(null);
const sourceURL = ref("");
const zoom = ref(1);
const offsetX = ref(0);
const offsetY = ref(0);
const baseScale = ref(1);
const drag = reactive({ active: false, startX: 0, startY: 0, originX: 0, originY: 0 });
const stageSize = reactive({ width: 0, height: 0 });
const naturalSize = reactive({ width: 0, height: 0 });
const assets = ref<Asset[]>([]);
const loadingAssets = ref(false);
const uploadingSource = ref(false);
const preparingSave = ref(false);
const message = ref("");
let resizeObserver: ResizeObserver | null = null;

const ratioPair = computed(() => {
  const [width, height] = props.ratio.split(":").map(Number);
  if (!Number.isFinite(width) || !Number.isFinite(height) || width <= 0 || height <= 0) return { width: 4, height: 3 };
  return { width, height };
});

const stageStyle = computed(() => {
  const value = ratioPair.value.width / ratioPair.value.height;
  return {
    aspectRatio: `${ratioPair.value.width} / ${ratioPair.value.height}`,
    width: `min(100%, ${Math.round(420 * value)}px)`,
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

const imageAssets = computed(() => assets.value.filter((asset) => asset.mimeType.startsWith("image/")));
const canSave = computed(() => Boolean(sourceImage.value && naturalSize.width && sourceURL.value && !preparingSave.value && !props.saving));

watch(
  () => props.open,
  async (open) => {
    if (!open) {
      stopObserving();
      return;
    }
    resetView();
    sourceURL.value = props.coverUrl;
    message.value = "";
    await nextTick();
    startObserving();
    void loadAssets();
  },
);

watch(
  () => props.coverUrl,
  (value) => {
    if (!props.open || value === sourceURL.value) return;
    sourceURL.value = value;
    resetView();
  },
);

watch(
  () => props.ratio,
  async () => {
    await nextTick();
    measureStage();
  },
);

function resetView() {
  zoom.value = 1;
  offsetX.value = 0;
  offsetY.value = 0;
  naturalSize.width = 0;
  naturalSize.height = 0;
  baseScale.value = 1;
}

function startObserving() {
  stopObserving();
  if (!stage.value || typeof ResizeObserver === "undefined") return;
  resizeObserver = new ResizeObserver(measureStage);
  resizeObserver.observe(stage.value);
  measureStage();
}

function stopObserving() {
  resizeObserver?.disconnect();
  resizeObserver = null;
}

function measureStage() {
  if (!stage.value) return;
  const bounds = stage.value.getBoundingClientRect();
  stageSize.width = bounds.width;
  stageSize.height = bounds.height;
  if (!naturalSize.width || !naturalSize.height || !stageSize.width || !stageSize.height) return;
  baseScale.value = Math.max(stageSize.width / naturalSize.width, stageSize.height / naturalSize.height);
  clampOffsets();
}

function onImageLoad() {
  const image = sourceImage.value;
  if (!image) return;
  naturalSize.width = image.naturalWidth;
  naturalSize.height = image.naturalHeight;
  message.value = "";
  void nextTick(measureStage);
}

function onImageError() {
  message.value = "图片加载失败，请确认素材仍有访问权限。";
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

function startDrag(event: PointerEvent) {
  if (!sourceImage.value) return;
  drag.active = true;
  drag.startX = event.clientX;
  drag.startY = event.clientY;
  drag.originX = offsetX.value;
  drag.originY = offsetY.value;
  stage.value?.setPointerCapture(event.pointerId);
  event.preventDefault();
}

function moveDrag(event: PointerEvent) {
  if (!drag.active) return;
  offsetX.value = drag.originX + event.clientX - drag.startX;
  offsetY.value = drag.originY + event.clientY - drag.startY;
  clampOffsets();
}

function endDrag(event: PointerEvent) {
  if (!drag.active) return;
  drag.active = false;
  if (stage.value?.hasPointerCapture(event.pointerId)) stage.value.releasePointerCapture(event.pointerId);
}

async function loadAssets() {
  loadingAssets.value = true;
  try {
    assets.value = await api.get<Asset[]>("/api/v1/media/assets");
  } catch (error) {
    message.value = formatApiError(error);
  } finally {
    loadingAssets.value = false;
  }
}

async function uploadSource(event: Event) {
  const input = event.target as HTMLInputElement;
  const file = input.files?.[0];
  input.value = "";
  if (!file || uploadingSource.value) return;
  if (!file.type.startsWith("image/")) {
    message.value = "请选择图片文件。";
    return;
  }
  uploadingSource.value = true;
  message.value = "";
  try {
    const asset = await api.upload<Asset>("/api/v1/media/uploads", file);
    assets.value = [asset, ...assets.value.filter((item) => item.id !== asset.id)];
    sourceURL.value = asset.url;
    resetView();
  } catch (error) {
    message.value = formatApiError(error);
  } finally {
    uploadingSource.value = false;
  }
}

function chooseAsset(asset: Asset) {
  sourceURL.value = asset.url;
  resetView();
  message.value = "";
}

async function saveCrop() {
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
    const ratio = ratioPair.value.width / ratioPair.value.height;
    const targetWidth = ratio >= 1 ? 1600 : Math.round(1600 * ratio);
    const targetHeight = ratio >= 1 ? Math.round(1600 / ratio) : 1600;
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
    emit("save", new File([blob], `cover-${Date.now()}.jpg`, { type: "image/jpeg" }));
  } catch (error) {
    message.value = error instanceof DOMException && error.name === "SecurityError"
      ? "封面图片不允许浏览器裁剪，请重新上传后再保存。"
      : formatApiError(error);
  } finally {
    preparingSave.value = false;
  }
}

onBeforeUnmount(stopObserving);
</script>

<template>
  <AppModal :open="open" title="裁剪封面" subtitle="COVER COMPOSER" width="780px" @close="emit('close')">
    <div class="cover-crop-layout">
      <div class="cover-crop-canvas">
        <div
          ref="stage"
          class="cover-crop-stage"
          :class="{ dragging: drag.active, empty: !sourceURL }"
          :style="stageStyle"
          @pointerdown="startDrag"
          @pointermove="moveDrag"
          @pointerup="endDrag"
          @pointercancel="endDrag"
        >
          <img
            v-if="sourceURL"
            ref="sourceImage"
            v-media-src="sourceURL"
            :alt="`${workTitle} 封面预览`"
            crossorigin="anonymous"
            draggable="false"
            :style="imageStyle"
            @load="onImageLoad"
            @error="onImageError"
          />
          <div v-else class="cover-crop-placeholder">
            <AppIcon name="image" :size="26" />
            <strong>选择图片后在这里构图</strong>
            <span>拖动画面调整位置，使用缩放控制取景范围。</span>
          </div>
          <div class="cover-crop-grid" aria-hidden="true"><i /><i /><i /><i /></div>
          <span class="cover-crop-ratio">{{ ratio }}</span>
        </div>
        <p class="cover-crop-hint"><AppIcon name="image" :size="13" /> 预览即最终封面比例，拖动图片调整构图。</p>
      </div>

      <aside class="cover-crop-side">
        <div>
          <p class="eyebrow">FRAMING</p>
          <h3>{{ workTitle }}</h3>
          <p>上传新图片，或从素材库选择。封面会裁剪为 {{ ratio }} 并保存为 JPEG。</p>
        </div>
        <label class="cover-crop-field">
          <span>缩放 <small>{{ Math.round(zoom * 100) }}%</small></span>
          <input :value="zoom" type="range" min="1" max="3" step="0.01" :disabled="!sourceURL" @input="setZoom" />
        </label>
        <div class="cover-crop-actions">
          <button class="secondary-button" :disabled="!sourceURL" @click="resetPosition"><AppIcon name="refresh" :size="14" /> 重置位置</button>
          <label class="cover-upload-button">
            <AppIcon name="upload" :size="14" /> {{ uploadingSource ? "上传中…" : "上传新图" }}
            <input type="file" accept="image/*" :disabled="uploadingSource" @change="uploadSource" />
          </label>
        </div>
        <div class="cover-asset-picker">
          <div class="cover-asset-head"><span>素材库</span><small>{{ imageAssets.length }} 张图片</small></div>
          <div v-if="loadingAssets" class="cover-asset-grid"><span v-for="i in 6" :key="i" class="skeleton" /></div>
          <div v-else-if="imageAssets.length" class="cover-asset-grid">
            <button
              v-for="asset in imageAssets.slice(0, 12)"
              :key="asset.id"
              type="button"
              :class="{ active: sourceURL === asset.url }"
              :aria-label="`使用素材 ${asset.name}`"
              @click="chooseAsset(asset)"
            >
              <img v-media-src="asset.thumbUrl || asset.url" :alt="asset.name" />
            </button>
          </div>
          <p v-else class="cover-asset-empty">素材库还没有可用图片。</p>
        </div>
        <p v-if="message" class="cover-crop-message" role="alert">{{ message }}</p>
      </aside>
    </div>
    <template #footer>
      <button class="secondary-button" @click="emit('close')">取消</button>
      <button class="primary-button" :disabled="!canSave" @click="saveCrop">{{ preparingSave ? "生成中…" : saving ? "保存中…" : "保存封面" }}</button>
    </template>
  </AppModal>
</template>

<style scoped>
.cover-crop-layout { display: grid; grid-template-columns: minmax(0, 1.55fr) minmax(210px, .8fr); gap: 18px; }
.cover-crop-canvas { min-width: 0; }
.cover-crop-stage { position: relative; margin: 0 auto; overflow: hidden; border-radius: 14px; background: #eee8f3; box-shadow: inset 0 0 0 1px rgba(50,35,66,.12); touch-action: none; user-select: none; cursor: grab; }
.cover-crop-stage.dragging { cursor: grabbing; }
.cover-crop-stage.empty { cursor: default; }
.cover-crop-stage > img { position: absolute; left: 50%; top: 50%; max-width: none; object-fit: fill; pointer-events: none; transition: width .12s ease, height .12s ease; }
.cover-crop-stage.dragging > img { transition: none; }
.cover-crop-placeholder { position: absolute; inset: 0; display: grid; place-content: center; justify-items: center; gap: 7px; padding: 24px; color: #746984; text-align: center; background: radial-gradient(circle at 50% 35%, #fff 0, #f5f0f8 60%, #eee5f3 100%); }
.cover-crop-placeholder strong { font-family: var(--font-ui); color: #3b3045; }
.cover-crop-placeholder span { max-width: 260px; font-size: 12px; line-height: 1.6; }
.cover-crop-grid { position: absolute; inset: 0; pointer-events: none; box-shadow: inset 0 0 0 2px rgba(255,255,255,.82); }
.cover-crop-grid i { position: absolute; background: rgba(255,255,255,.48); }
.cover-crop-grid i:nth-child(1), .cover-crop-grid i:nth-child(2) { top: 0; bottom: 0; width: 1px; }
.cover-crop-grid i:nth-child(1) { left: 33.333%; }
.cover-crop-grid i:nth-child(2) { left: 66.666%; }
.cover-crop-grid i:nth-child(3), .cover-crop-grid i:nth-child(4) { left: 0; right: 0; height: 1px; }
.cover-crop-grid i:nth-child(3) { top: 33.333%; }
.cover-crop-grid i:nth-child(4) { top: 66.666%; }
.cover-crop-ratio { position: absolute; right: 9px; bottom: 9px; padding: 3px 7px; border-radius: 999px; color: #fff; background: rgba(30,22,39,.68); font-size: 10px; letter-spacing: .08em; }
.cover-crop-hint { display: flex; justify-content: center; align-items: center; gap: 5px; margin: 9px 0 0; color: #867b91; font-size: 11px; }
.cover-crop-side { display: flex; flex-direction: column; gap: 13px; min-width: 0; }
.cover-crop-side h3 { margin: 3px 0 6px; font-family: var(--font-ui); font-size: 19px; color: #2f2837; }
.cover-crop-side > div > p:last-child { margin: 0; color: #776c82; font-size: 12px; line-height: 1.65; }
.cover-crop-field > span { display: flex; justify-content: space-between; margin-bottom: 7px; color: #5f546b; font-size: 12px; }
.cover-crop-field small { color: #9a8fa4; font-variant-numeric: lining-nums tabular-nums; }
.cover-crop-field input { width: 100%; accent-color: #6d4c91; }
.cover-crop-actions { display: grid; gap: 7px; }
.cover-upload-button { display: flex; align-items: center; justify-content: center; gap: 6px; min-height: 36px; border: 1px dashed #b9a9c9; border-radius: 9px; color: #604777; background: #faf7fc; font-size: 12px; cursor: pointer; }
.cover-upload-button:hover { border-color: #8c6da8; background: #f5effa; }
.cover-upload-button:focus-within { outline: 2px solid rgba(109,76,145,.35); outline-offset: 2px; }
.cover-upload-button input { position: absolute; width: 1px; height: 1px; opacity: 0; pointer-events: none; }
.cover-asset-picker { padding-top: 10px; border-top: 1px solid #ece5f1; }
.cover-asset-head { display: flex; justify-content: space-between; margin-bottom: 7px; color: #5f546b; font-size: 11px; }
.cover-asset-head small { color: #9a8fa4; }
.cover-asset-grid { display: grid; grid-template-columns: repeat(3, 1fr); gap: 5px; }
.cover-asset-grid .skeleton { aspect-ratio: 1; border-radius: 7px; }
.cover-asset-grid button { position: relative; aspect-ratio: 1; padding: 0; overflow: hidden; border: 2px solid transparent; border-radius: 8px; background: #f2edf6; cursor: pointer; }
.cover-asset-grid button.active { border-color: #6d4c91; box-shadow: 0 0 0 2px #fff, 0 0 0 3px #c7b5d9; }
.cover-asset-grid img { width: 100%; height: 100%; object-fit: cover; }
.cover-asset-grid button:focus-visible { outline: 2px solid #6d4c91; outline-offset: 2px; }
.cover-asset-empty { margin: 8px 0 0; color: #9b91a4; font-size: 11px; }
.cover-crop-message { margin: 0; padding: 8px 10px; border-radius: 8px; color: #8b3b45; background: #fff0f1; font-size: 11px; line-height: 1.5; }
@media (max-width: 680px) {
  .cover-crop-layout { grid-template-columns: 1fr; }
  .cover-crop-stage { max-width: 100%; }
}
</style>
