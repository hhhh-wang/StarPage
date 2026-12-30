<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, shallowRef, watch } from "vue";
import { formatApiError } from "@starpage/api-client";
import sketch from "@starpage/ui/art/sketch.webp";
import meadow from "@starpage/ui/art/meadow.webp";
import umbrella from "@starpage/ui/art/umbrella.webp";
import ocean from "@starpage/ui/art/ocean.webp";
import AppIcon from "../../components/AppIcon.vue";
import { api } from "../../lib/api";
import type { Asset } from "../../types";
import { context, encodePicture, exportMask, fitPicture, loadMask, maxPixels, readPicture, surface, type Frame } from "./image-canvas";
import { useDrawing } from "./useDrawing";

type Layers = { key: symbol; paper?: HTMLCanvasElement; ink?: HTMLCanvasElement };
type Replacement = { target: Layers; image: HTMLCanvasElement; crop?: Frame; mask?: ImageData };

const props = defineProps<{ tool: string; disabled: boolean }>();
const emit = defineEmits<{ sourceChanged: [] }>();
const doodle = props.tool === "doodle";
const expand = props.tool === "outpaint";
const samples: Record<string, string> = { doodle: sketch, eraser: meadow, inpaint: umbrella, outpaint: ocean };
const swatches = ["#18315b", "#3452d5", "#008675", "#f1b024", "#eb573b", "#b43f82", "#7b4fd5"];
const blankSizes: Record<string, [number, number]> = {
  "4:3": [1280, 960], "1:1": [1080, 1080], "3:4": [960, 1280], "16:9": [1440, 810], "9:16": [810, 1440],
};
const presets = Object.keys(blankSizes);
const picker = ref<HTMLInputElement>();
const current = ref<Layers>({ key: Symbol() });
const pending = ref<Layers>();
const layers = computed(() => pending.value ? [current.value, pending.value] : [current.value]);
const paper = computed(() => current.value.paper);
const ink = computed(() => current.value.ink);
const source = shallowRef<HTMLCanvasElement>();
const ready = ref(false);
const loading = ref(false);
const error = ref("");
const filename = ref("");
const blankRatio = ref("4:3");
const width = ref(1280);
const height = ref(960);
const aligned = ref(true);
const anchor = ref(4);
const showOriginal = ref(false);
const dragOver = ref(false);
const scale = ref(125);
const blocked = computed(() => props.disabled || loading.value);
const drawDisabled = computed(() => blocked.value || !ready.value || showOriginal.value || expand);
const { brush, size, tolerance, color, hasInk, coversAll, cursorStyle, strokeActive, revision,
  canUndo, canRedo, canClear, reset, travel, clear, down, move, up, keydown, blur } = useDrawing(paper, ink, doodle, drawDisabled);
const disabled = computed(() => blocked.value || strokeActive.value);
const hint = computed(() => {
  if (loading.value) return "正在读取图片";
  if (!ready.value) return "请先导入一张图片";
  if (strokeActive.value) return "请完成这一笔";
  if (showOriginal.value) return "正在查看原图，请点击“继续编辑”确认画面后再生成";
  if (doodle) return source.value || hasInk.value ? "" : "先画几笔，或导入线稿";
  if (expand) return source.value?.width === width.value && source.value?.height === height.value ? "请增加扩图宽度或高度" : "";
  if (!hasInk.value) return "请在原图上标出要处理的区域";
  return coversAll.value ? "请留出一部分原图作为参照" : "";
});
const maxScale = computed(() => {
  const image = source.value;
  if (!image) return 200;
  return Math.floor(100 * Math.min(3, 4096 / image.width, 4096 / image.height, Math.sqrt(maxPixels / (image.width * image.height))));
});
const areaStyle = computed(() => ({
  aspectRatio: width.value + "/" + height.value,
  maxWidth: "min(100%, " + (Math.max(1, width.value) / Math.max(1, height.value) * 52) + "dvh)",
}));
const positions = ["左上", "上方", "右上", "左侧", "居中", "右侧", "左下", "下方", "右下"];
let sourceURL = "";
let maskURL = "";
let reader: AbortController | undefined;
let disposed = false;
let frame: Frame;

function drawSource(dimensions = { width: width.value, height: height.value }, replacement?: Replacement) {
  const target = replacement?.target ?? current.value;
  const image = replacement?.image ?? source.value;
  const ctx = context(target.paper!);
  const overlay = context(target.ink!);
  const { width: w, height: h } = dimensions;
  const position = replacement ? 4 : anchor.value;
  const originalWidth = image?.width ?? w;
  const originalHeight = image?.height ?? h;
  const bounds = replacement?.crop ?? {
    width: originalWidth, height: originalHeight,
    left: Math.round((w - originalWidth) * (position % 3) / 2),
    top: Math.round((h - originalHeight) * Math.floor(position / 3) / 2),
  };
  ctx.canvas.width = overlay.canvas.width = w;
  ctx.canvas.height = overlay.canvas.height = h;
  if (doodle) {
    ctx.fillStyle = "#ffffff";
    ctx.fillRect(0, 0, w, h);
  }
  if (image) ctx.drawImage(image, bounds.left, bounds.top);
  if (replacement?.mask) overlay.putImageData(replacement.mask, 0, 0);
  current.value = target;
  anchor.value = position;
  frame = bounds;
  source.value = image;
  width.value = w;
  height.value = h;
  if (!expand) reset(Boolean(replacement?.mask));
  sourceURL = maskURL = "";
  showOriginal.value = false;
}

function blank(ratio: string) {
  blankRatio.value = ratio;
  [width.value, height.value] = blankSizes[ratio];
  source.value = undefined;
  ready.value = doodle;
  filename.value = error.value = "";
  drawSource();
  emit("sourceChanged");
}

function scaledSize(image: HTMLCanvasElement, percent: number) {
  return { width: Math.floor(image.width * percent / 100), height: Math.floor(image.height * percent / 100) };
}

function resize(percent: number) {
  scale.value = Math.min(maxScale.value, Math.max(100, Math.round(percent)));
  drawSource(scaledSize(source.value!, scale.value));
}

function dimension(e: Event, axis: "width" | "height") {
  const input = e.target as HTMLInputElement;
  const target = axis === "width" ? width : height;
  const other = axis === "width" ? height : width;
  const value = Math.round(input.valueAsNumber);
  if (Number.isFinite(value)) {
    target.value = Math.max(source.value![axis], Math.min(4096, Math.floor(maxPixels / other.value), value));
    drawSource();
  }
  input.value = String(target.value);
}

function aspect(ratio: string) {
  const image = source.value!;
  const [x, y] = blankSizes[ratio];
  const w = Math.round(Math.max(image.width, image.height * x / y));
  const h = Math.round(Math.max(image.height, image.width * y / x));
  if (w > 4096 || h > 4096 || w * h > maxPixels) {
    error.value = "这个比例超出画布上限，请选择接近原图的比例。";
    return;
  }
  error.value = "";
  const factor = Math.min(1.15, 4096 / w, 4096 / h, Math.sqrt(maxPixels / (w * h)));
  width.value = Math.max(image.width, Math.floor(w * factor));
  height.value = Math.max(image.height, Math.floor(h * factor));
  aligned.value = false;
  drawSource();
}

async function load(value: File | string, label: string, previous?: Record<string, unknown>): Promise<boolean> {
  if (disposed || strokeActive.value || (!previous && blocked.value)) return false;
  reader?.abort();
  reader = new AbortController();
  const { signal } = reader;
  pending.value = undefined;
  loading.value = true;
  error.value = "";
  let picture: ImageBitmap | undefined;
  let region: ImageBitmap | undefined;
  try {
    if (!value) throw new Error("历史记录缺少原图，请重新选择。");
    const maskUrl = typeof previous?.maskUrl === "string" ? previous.maskUrl.trim() : "";
    if (previous && !doodle && !maskUrl) throw new Error("历史记录缺少选区，请重新选择。");
    const fetchImage = (url: string) => api.assetBlob(url, window.location.origin, { signal });
    const blob = typeof value === "string" ? await fetchImage(value) : value;
    if (signal.aborted) return false;
    picture = await readPicture(blob);
    if (signal.aborted) return false;
    if (previous && (picture.width > 4096 || picture.height > 4096 || picture.width * picture.height > maxPixels)) {
      throw new Error("历史原图超出画布上限，请重新导入图片。");
    }
    let mask: ImageData | undefined;
    let crop: Frame | undefined;
    if (previous && !doodle) {
      const selection = await fetchImage(maskUrl);
      if (signal.aborted) return false;
      if (selection.type !== "image/png") throw new Error("历史选区必须是 PNG 图片。");
      region = await readPicture(selection);
      if (signal.aborted) return false;
      if (region.width !== picture.width || region.height !== picture.height) throw new Error("历史选区与原图尺寸不同，请重新选区。");
      ({ mask, crop } = loadMask(region, expand, previous.frame as Frame | undefined));
    }
    const initialExpansion = expand && !previous;
    const image = fitPicture(picture, initialExpansion, crop);
    const dimensions = initialExpansion ? scaledSize(image, 125) : crop ? picture : image;
    // 先在隐藏图层绘制，任一步失败都不调整旧画布的尺寸或清空笔迹。
    pending.value = { key: Symbol() };
    await nextTick();
    if (signal.aborted) return false;
    drawSource(dimensions, { target: pending.value, image, crop, mask });
    scale.value = 125;
    if (crop) {
      anchor.value = Math.round(crop.left * 2 / Math.max(1, picture.width - crop.width)) +
        3 * Math.round(crop.top * 2 / Math.max(1, picture.height - crop.height));
    }
    aligned.value = !crop;
    filename.value = label;
    ready.value = true;
    if (previous && typeof value === "string") {
      sourceURL = value;
      if (region) maskURL = maskUrl;
    }
    emit("sourceChanged");
    return true;
  } catch (failure) {
    if (!signal.aborted) error.value = formatApiError(failure);
    return false;
  } finally {
    picture?.close();
    region?.close();
    if (!signal.aborted) {
      pending.value = undefined;
      loading.value = false;
    }
  }
}

function restore(parameters: Record<string, unknown>): Promise<boolean> {
  const reference = typeof parameters.referenceUrl === "string" ? parameters.referenceUrl.trim() : "";
  return load(reference, "历史参考图", parameters);
}

function sample() {
  void load(new URL(samples[props.tool], window.location.href).href, "示例图片");
}
function choose() {
  const file = picker.value?.files?.[0];
  if (picker.value) picker.value.value = "";
  if (file) void load(file, file.name);
}
function drop(e: DragEvent) {
  dragOver.value = false;
  const file = e.dataTransfer?.files[0];
  if (file) void load(file, file.name);
}

async function upload(canvas: HTMLCanvasElement, label: string) {
  const file = await encodePicture(canvas, label);
  if (disposed) throw new Error("当前画布已关闭。");
  const asset = await api.upload<Asset>("/api/v1/media/uploads", file);
  if (disposed || !asset.url) throw new Error("图片上传结果待核对。");
  return asset.url;
}

async function prepare() {
  if (hint.value) throw new Error(hint.value);
  error.value = "";
  if (!sourceURL) {
    let image = paper.value!;
    if (doodle) {
      image = surface(width.value, height.value);
      const ctx = context(image);
      ctx.drawImage(paper.value!, 0, 0);
      ctx.drawImage(ink.value!, 0, 0);
      const rgba = ctx.getImageData(0, 0, width.value, height.value);
      const colors = new Uint32Array(rgba.data.buffer);
      if (colors.every(pixel => pixel === colors[0])) throw new Error("线稿为空，请先绘制线条或导入线稿。");
    }
    sourceURL = await upload(image, doodle ? "涂鸦线稿" : expand ? "扩图底图" : "创作原图");
  }
  if (!doodle && !maskURL) {
    const selection = exportMask(ink.value!, expand ? frame : undefined);
    maskURL = await upload(selection, "画面选区");
  }
  const ratio = presets.find(key => {
    const [w, h] = blankSizes[key];
    return Math.abs(width.value - height.value * w / h) < 1;
  }) ?? width.value + ":" + height.value;
  return {
    referenceUrl: sourceURL, maskUrl: maskURL || undefined, ratio,
    frame: expand ? frame : undefined,
  };
}

watch(revision, () => {
  maskURL = "";
  if (doodle) sourceURL = "";
}, { flush: "sync" });
onMounted(() => blank("4:3"));
onBeforeUnmount(() => {
  disposed = true;
  reader?.abort();
});
defineExpose({ prepare, restore, hint });
</script>

<template>
  <section class="generator-panel workbench" :class="{ 'drag-over': dragOver }"
    :aria-busy="loading" @dragover.prevent="dragOver = !disabled" @dragleave.self="dragOver = false" @drop.prevent="drop">
    <header class="board-head">
      <h3>{{ doodle ? "涂鸦画布" : expand ? "扩展画面" : "标记选区" }}</h3>
      <div class="actions">
        <button v-if="ready && source" type="button" class="text-button" :disabled="disabled" @click="blank('4:3')">
          {{ doodle ? "新建空白" : "移除原图" }}
        </button>
        <button v-if="ready" type="button" class="secondary-button small" :disabled="disabled" @click="picker?.click()">
          <AppIcon name="upload" :size="16" />{{ source ? "换一张" : "导入线稿" }}
        </button>
        <input ref="picker" type="file" hidden accept="image/jpeg,image/png,image/webp" aria-label="选择创作图片" @change="choose" />
      </div>
    </header>

    <div v-if="error" class="tool-feedback error" role="alert">
      <span>{{ error }}</span><button class="text-button" :disabled="disabled" @click="picker?.click()">重新选择</button>
    </div>
    <div v-if="!ready" class="empty-source">
      <button class="drop-zone" :disabled="disabled" @click="picker?.click()">
        <AppIcon name="upload" :size="28" />
        <strong>{{ loading ? "正在读取图片…" : "选择图片或拖到这里" }}</strong>
        <span>JPG、PNG 或 WebP，最大 20 MB</span>
      </button>
      <button class="try-sample" :disabled="disabled" @click="sample">
        <img :src="samples[tool]" alt="" />
        <span>用示例图片试一试</span>
        <AppIcon name="chevron-right" :size="16" />
      </button>
    </div>

    <div v-if="ready && !expand" class="board-tools">
      <div class="brush-group" role="group" aria-label="绘制工具">
        <button :disabled="disabled" :aria-pressed="brush === 'brush'" @click="brush = 'brush'; showOriginal = false">
          <AppIcon name="edit" :size="16" />{{ doodle ? "画笔" : "涂抹" }}
        </button>
        <button v-if="!doodle" :disabled="disabled" :aria-pressed="brush === 'lasso'" @click="brush = 'lasso'; showOriginal = false">
          <AppIcon name="lasso" :size="16" />圈选
        </button>
        <button v-if="!doodle" :disabled="disabled" :aria-pressed="brush === 'pick'" @click="brush = 'pick'; showOriginal = false">
          <AppIcon name="wand" :size="16" />点选
        </button>
        <button :disabled="disabled" :aria-pressed="brush === 'erase'" @click="brush = 'erase'; showOriginal = false">
          <AppIcon name="erase" :size="16" />橡皮
        </button>
      </div>
      <div class="board-history" role="group" aria-label="笔迹历史">
        <button aria-label="撤销" title="撤销" :disabled="!canUndo" @click="travel(-1)"><AppIcon name="undo" :size="17" /></button>
        <button aria-label="重做" title="重做" :disabled="!canRedo" @click="travel(1)"><AppIcon name="redo" :size="17" /></button>
        <button :disabled="!canClear" @click="clear">清空</button>
      </div>
    </div>

    <div v-show="ready" class="board-area" :class="{ 'mask-area': !doodle, expanded: expand }">
      <div v-for="layer in layers" v-show="layer === current" :key="layer.key" class="paper" :style="areaStyle">
        <canvas :ref="el => { layer.paper = el as HTMLCanvasElement }" aria-hidden="true" />
        <canvas :ref="el => { layer.ink = el as HTMLCanvasElement }" class="ink" :class="{ invisible: showOriginal || expand }"
          :aria-label="doodle ? '涂鸦画布' : '选区画布'" aria-describedby="draw-tip"
          :tabindex="drawDisabled ? -1 : 0" :aria-disabled="drawDisabled"
          @pointerdown="down" @pointermove="move" @pointerup="up" @pointercancel="up"
          @lostpointercapture="up" @pointerleave="!strokeActive && blur()" @blur="blur" @keydown="keydown" />
        <i v-if="cursorStyle" class="brush-cursor" :style="cursorStyle" aria-hidden="true" />
      </div>
    </div>

    <template v-if="ready">
      <div class="board-info">
        <span v-if="filename" :title="filename">{{ filename }}</span>
        <span>{{ width }} × {{ height }} px</span>
        <button v-if="!expand && source" class="text-button" :aria-pressed="showOriginal" :disabled="disabled" @click="showOriginal = !showOriginal">
          <AppIcon :name="showOriginal ? 'eye-off' : 'eye'" :size="16" />{{ showOriginal ? "继续编辑" : "查看原图" }}
        </button>
        <button v-else-if="doodle" class="text-button" :disabled="disabled" @click="sample">试用示例</button>
      </div>
      <fieldset :disabled="disabled" class="board-settings">
        <template v-if="expand && source">
          <div class="brush-group">
            <button :aria-pressed="aligned" @click="aligned = true; resize(scale)">等比扩展</button>
            <button :aria-pressed="!aligned" @click="aligned = false">自由扩展</button>
          </div>
          <div class="framing">
            <div class="dimensions">
              <label v-if="aligned" class="stroke-slider">
                <span>缩放</span>
                <input type="range" min="100" :max="maxScale" :value="scale" @input="resize(Number(($event.target as HTMLInputElement).value))" />
                <strong>{{ scale }}%</strong>
              </label>
              <div v-else class="custom-sizes">
                <label>宽<input type="number" :value="width" :min="source.width" :max="Math.min(4096, Math.floor(maxPixels / height))" @change="dimension($event, 'width')" /></label>
                <label>高<input type="number" :value="height" :min="source.height" :max="Math.min(4096, Math.floor(maxPixels / width))" @change="dimension($event, 'height')" /></label>
              </div>
              <div class="proportions" role="group" aria-label="扩图比例">
                <button v-for="ratio in presets" :key="ratio" @click="aspect(ratio)">{{ ratio }}</button>
              </div>
            </div>
            <div class="positions" role="group" aria-label="原图位置">
              <button v-for="(position, i) in positions" :key="position" :aria-pressed="anchor === i" :title="position" :aria-label="position" @click="anchor = i; drawSource()"><i /></button>
            </div>
          </div>
        </template>
        <template v-else>
          <div v-if="doodle" class="swatches" role="group" aria-label="画笔颜色">
            <button v-for="item in swatches" :key="item" :style="{ '--swatch': item }" :aria-pressed="color === item" :aria-label="'使用颜色 ' + item" @click="color = item; brush = 'brush'; showOriginal = false">
              <i><AppIcon v-if="color === item" name="check" :size="16" /></i>
            </button>
            <label class="custom-color" title="自定义颜色"><input v-model="color" type="color" aria-label="自定义颜色" @input="brush = 'brush'; showOriginal = false" /></label>
          </div>
          <label v-if="brush === 'pick'" class="stroke-slider">
            <span>容差</span><input v-model.number="tolerance" type="range" min="2" max="90" /><strong>{{ tolerance }}</strong>
          </label>
          <label v-else-if="brush !== 'lasso'" class="stroke-slider">
            <span>{{ brush === 'erase' ? '橡皮' : '画笔' }}粗细</span>
            <input v-model.number="size" type="range" min="2" max="160" step="1" />
            <strong>{{ size }} px</strong>
          </label>
          <div v-if="doodle && !source" class="proportions" role="group" aria-label="空白画布比例">
            <button v-for="ratio in presets" :key="ratio" :disabled="hasInk" :aria-pressed="ratio === blankRatio" @click="blank(ratio)">{{ ratio }}</button>
          </div>
        </template>
      </fieldset>
      <p id="draw-tip" class="draw-tip">
        <template v-if="expand">棋盘格是将要补全的区域。用九宫格调整原图位置。</template>
        <template v-else-if="showOriginal">正在查看原图。点击“继续编辑”返回。</template>
        <template v-else-if="brush === 'pick'">点击相近颜色的连通区域。容差越大，选取的颜色范围越宽。</template>
        <template v-else-if="brush === 'lasso'">按住并沿轮廓画一圈，松开后自动闭合选区。</template>
        <template v-else-if="doodle">用鼠标或手指画出轮廓。上传线稿后也可以继续画。</template>
        <template v-else>蓝色区域将被{{ tool === "eraser" ? "消除" : "重绘" }}，用橡皮可以修整边缘。</template>
        <span v-if="!expand" class="keyboard-hint">方向键移动，空格开始或结束绘制，Esc 取消。</span>
      </p>
    </template>
  </section>
</template>

<style scoped>
.workbench {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  container-type: inline-size;
  gap: 14px;
}
.workbench.drag-over { border-color: var(--violet); box-shadow: inset 0 0 0 2px var(--violet-soft); }
.board-head, .board-tools, .board-info, .actions, .brush-group, .board-history, .swatches, .proportions {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 6px;
}
.board-head, .board-tools { justify-content: space-between; }
.board-head h3 { margin: 0; font-size: 19px; line-height: 1.45; }
.brush-group button, .board-history button, .swatches button, .positions button {
  border: 1px solid transparent;
  background: transparent;
  padding: 0;
}
.workbench button:enabled { cursor: pointer; }
.workbench button:focus-visible { outline: 2px solid var(--violet); outline-offset: 2px; }
.actions { gap: 12px; }
.workbench button { font-size: var(--text-sm); min-height: 36px; }
.workbench .text-button { gap: 5px; color: var(--violet-strong); }
.empty-source { display: grid; gap: 14px; }
.drop-zone {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  min-height: clamp(220px, 34dvh, 390px);
  gap: 10px;
  padding: 24px 12px;
  color: var(--violet-strong);
  background: var(--sp-canvas);
  border: 1.5px dashed var(--line-strong);
  border-radius: var(--radius-md);
}
.drop-zone:hover, .try-sample:hover { border-color: var(--violet); background: var(--violet-soft); }
.drop-zone strong { font-size: 17px; }
.drop-zone span, .board-info, .draw-tip { color: var(--muted-strong); font-size: var(--text-xs); }
.try-sample {
  display: grid;
  grid-template-columns: clamp(68px, 33%, 150px) minmax(0, 1fr) auto;
  gap: 14px;
  align-items: center;
  text-align: left;
  border: 1px solid var(--line);
  border-radius: var(--radius-md);
  overflow: hidden;
  padding-right: 12px;
  font-weight: 600;
  background: white;
  color: var(--ink);
  padding-block: 0;
  padding-left: 0;
}
.try-sample img { display: block; width: 100%; aspect-ratio: 1.8; object-fit: cover; }
.board-area {
  display: grid;
  place-items: center;
  padding: clamp(10px, 3cqi, 22px);
  background-color: #eaf0f9;
  background-image: radial-gradient(#c6d2e4 1px, transparent 1px);
  background-size: 16px 16px;
  border: 1px solid var(--line);
  border-radius: var(--radius-sm);
  overflow: hidden;
}
.paper {
  width: 100%;
  position: relative;
  background: white;
  box-shadow: var(--sp-shadow);
  isolation: isolate;
  overflow: hidden;
}
.mask-area .paper {
  background: repeating-conic-gradient(#e0e4ee 0 25%, white 0 50%) 50% / 22px 22px;
}
.paper canvas { position: absolute; inset: 0; display: block; width: 100%; height: 100%; }
.ink { touch-action: none; cursor: crosshair; user-select: none; }
.ink:focus-visible { outline: 3px solid var(--violet); outline-offset: -3px; }
.mask-area .ink { opacity: .58; }
.ink.invisible { visibility: hidden; }
.ink[aria-disabled="true"] { pointer-events: none; }
.brush-cursor {
  position: absolute;
  pointer-events: none;
  translate: -50% -50%;
  aspect-ratio: 1;
  min-width: 5px;
  border-radius: 50%;
  border: 1px solid white;
  box-shadow: 0 0 0 1px #1c2c58;
}
.board-info { gap: 6px 14px; line-height: 1.6; }
.board-info > span:first-child { max-width: 16em; text-overflow: ellipsis; white-space: nowrap; overflow: hidden; }
.board-info button { margin-left: auto; }
.brush-group { gap: 3px; padding: 3px; border-radius: 11px; background: var(--sp-canvas); }
.board-history { gap: 3px; }
.board-history button:disabled { opacity: .48; }
.brush-group button, .board-history button, .proportions button {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 5px;
  padding: 5px 10px;
  font-weight: 500;
  border-radius: 8px;
  color: var(--ink-soft);
}
.board-history button { min-width: 36px; padding: 4px 7px; }
.brush-group button:enabled:hover, .board-history button:enabled:hover, .proportions button:enabled:hover {
  color: var(--violet-strong);
  background: var(--violet-mist);
}
.brush-group button[aria-pressed="true"] {
  color: var(--violet-strong);
  background: white;
  border-color: var(--line);
  box-shadow: 0 1px 3px #21377512;
}
.positions button[aria-pressed="true"], .proportions button[aria-pressed="true"] {
  color: var(--violet-strong);
  background: var(--violet-soft);
  border-color: var(--violet);
}
.workbench button:disabled { cursor: not-allowed; }
.board-settings { display: grid; gap: 12px; min-width: 0; margin: 0; padding: 0; border: 0; }
.stroke-slider { display: flex; align-items: center; gap: 12px; font-size: var(--text-sm); }
.stroke-slider input { accent-color: var(--violet); height: 36px; min-width: 32px; flex: 1; }
.stroke-slider strong { color: var(--violet-strong); text-align: right; width: 4em; }
.swatches { gap: 3px; }
.swatches button, .custom-color { display: grid; place-items: center; width: 36px; height: 36px; border-radius: 50%; }
.swatches i, .custom-color input {
  width: 25px;
  height: 25px;
  display: grid;
  place-items: center;
  border-radius: 50%;
  border: 0;
  padding: 0;
  color: white;
  background: var(--swatch);
}
.swatches button[aria-pressed="true"] i { outline: 2px solid var(--swatch); outline-offset: 2px; }
.custom-color { background: conic-gradient(#ee6841, #ffd156, #88be63, #3c9ded, #8d60cb, #ee6841); padding: 3px; width: 30px; height: 30px; margin-left: 4px; }
.custom-color input { cursor: pointer; width: 24px; height: 24px; background: white; padding: 4px; }
.custom-color input::-webkit-color-swatch-wrapper { padding: 0; }
.custom-color input::-webkit-color-swatch { border-radius: 50%; border: 0; }
.framing { display: grid; grid-template-columns: minmax(0, 1fr) auto; align-items: center; gap: 12px; }
.dimensions { display: grid; gap: 10px; min-width: 0; }
.positions { display: grid; grid-template-columns: repeat(3, 1fr); width: max-content; gap: 3px; }
.positions button { display: grid; place-items: center; width: 33px; min-height: 33px; border-radius: 6px; background: var(--sp-canvas); }
.positions i { width: 8px; height: 8px; border-radius: 3px; background: var(--line-strong); }
.positions button[aria-pressed="true"] i { width: 14px; height: 14px; background: var(--violet); }
.custom-sizes { display: flex; gap: 12px; }
.custom-sizes label { display: flex; align-items: center; gap: 8px; flex: 1; min-width: 0; }
.custom-sizes input { border: 1px solid var(--line-strong); border-radius: 8px; padding: 8px 6px; min-width: 0; width: 100%; }
.proportions button { border: 1px solid var(--line); background: white; flex: 1; font-size: 13px; }
.draw-tip { margin: 0; line-height: 1.75; }
.keyboard-hint { display: none; }
.workbench:has(.ink:focus-visible) .keyboard-hint { display: block; }
@container (max-width: 440px) {
  .framing { grid-template-columns: minmax(0, 1fr); justify-items: center; }
  .dimensions { width: 100%; }
  .board-tools { gap: 4px; }
  .board-tools .brush-group { width: 100%; }
  .board-tools .brush-group button { padding: 5px 7px; flex: auto; }
  .proportions button { padding-inline: 5px; }
  .swatches { gap: 1px; }
  .swatches button { width: 32px; }
  .try-sample { gap: 8px; }
}
@media (pointer: coarse) {
  .workbench button { min-height: 40px; }
  .positions button { width: 40px; }
}
</style>
