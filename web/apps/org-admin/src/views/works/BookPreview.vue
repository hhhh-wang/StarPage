<script setup lang="ts">
import { computed, ref, watch, watchEffect } from "vue";
import { loadDocumentFonts } from "@starpage/ui/document-fonts";
import { RATIO_SIZES } from "@starpage/document-schema";
import { canvasGlyphStyle, canvasImageFit, canvasObjectStyle, canvasShapeStyle, canvasTextStyle, observeCanvasWidth, usesDocumentFonts } from "@starpage/ui/canvas";
import { API_BASE_URL } from "../../lib/api";
import { mediaURL, type PreviewObject, type PreviewPage } from "./model";

const props = defineProps<{ pages: PreviewPage[] }>();
const index = ref(0);
const canvas = ref<HTMLElement | null>(null);
const width = ref(800);
const mediaFailed = ref(false);
const mediaVersion = ref(0);
const page = computed(() => props.pages[index.value]);
const dimensions = computed(() => RATIO_SIZES[page.value?.ratio || "4:3"]);
const ratio = computed(() => dimensions.value.width / dimensions.value.height);
const scale = computed(() => width.value / dimensions.value.width);
const objects = computed(() => (page.value?.objects || []).filter(item => item.visible).sort((a, b) => a.zIndex - b.zIndex));
const layerLabels: Record<string, string> = {
  text: "文字", image: "图片", shape: "形状", rect: "矩形", ellipse: "椭圆", icon: "图标", sticker: "贴纸",
};

function objectStyle(item: PreviewObject) {
  return canvasObjectStyle(item, scale.value);
}

function textStyle(item: PreviewObject) {
  return canvasTextStyle(item.props, scale.value);
}

function retryMedia() {
  mediaFailed.value = false;
  mediaVersion.value++;
}

watch(() => props.pages, () => { index.value = 0; });
watch(page, retryMedia);
watch(canvas, (element, _, onCleanup) => {
  if (element) onCleanup(observeCanvasWidth(element, width));
}, { flush: "post" });
watchEffect(() => {
  if (usesDocumentFonts(objects.value)) void loadDocumentFonts();
});
</script>

<template>
  <section v-if="page" class="works-book-preview">
    <nav class="works-preview-pages" aria-label="星页翻页">
      <button type="button" class="org-secondary" :disabled="index === 0" @click="index--">上一页</button>
      <select v-if="pages.length > 2" v-model="index" aria-label="跳转到指定页">
        <option v-for="(entry, position) in pages" :key="entry.id" :value="position">
          第 {{ position + 1 }} / {{ pages.length }} 页
        </option>
      </select>
      <span v-else aria-live="polite">第 {{ index + 1 }} / {{ pages.length }} 页</span>
      <button type="button" class="org-secondary" :disabled="index >= pages.length - 1" @click="index++">下一页</button>
    </nav>
    <div class="works-book-stage">
      <div
        ref="canvas" :key="page.id" class="works-book-canvas" role="group" :aria-label="'星页第 ' + (index + 1) + ' 页画布'"
        :style="{ aspectRatio: String(ratio), maxWidth: 'max(200px, ' + ratio * 55 + 'dvh)', backgroundColor: page.backgroundColor }"
      >
        <img
          v-if="page.background" :key="'background-' + page.id + '-' + mediaVersion" class="works-book-background"
          v-media-src="mediaURL(page.background, API_BASE_URL)" alt="页面背景" @error="mediaFailed = true"
        />
        <div v-for="item in objects" :key="'layer-' + item.id + '-' + mediaVersion" class="works-book-object" :style="objectStyle(item)">
          <div v-if="item.type === 'text'" class="works-book-text" :style="textStyle(item)">{{ item.props.text }}</div>
          <img
            v-else-if="item.type === 'image'" v-media-src="mediaURL(String(item.props.src || ''), API_BASE_URL)"
            :alt="item.name || '作品图片'" :style="{ objectFit: canvasImageFit(item.props.objectFit) }"
            @error="mediaFailed = true"
          />
          <div v-else-if="['shape', 'rect', 'ellipse'].includes(item.type)" :style="canvasShapeStyle(item, scale)" />
          <span v-else-if="['icon', 'sticker'].includes(item.type)" :style="canvasGlyphStyle(item.props, scale)">
            {{ item.props.glyph || '✦' }}
          </span>
        </div>
      </div>
    </div>
    <div class="works-book-notes">
      <div v-if="mediaFailed" class="org-error works-inline-error" role="alert">
        <p>部分图片或音频读取失败。当前页面文字仍可查看。</p>
        <button type="button" class="org-secondary" @click="retryMedia">重新读取本页媒体</button>
      </div>
      <div class="works-preview-narration">
        <h4>本页旁白</h4>
        <p>{{ page.narration || '本页未填写旁白。' }}</p>
        <audio
          v-if="page.audioUrl" :key="page.id + '-' + mediaVersion" controls preload="none" aria-label="本页旁白"
          v-media-src="mediaURL(page.audioUrl, API_BASE_URL)" @error="mediaFailed = true"
        />
      </div>
      <details :key="page.id" class="works-preview-details">
        <summary>查看本页文字与图层（{{ objects.length }} 个）</summary>
        <ul v-if="objects.length">
          <li v-for="item in objects" :key="item.id">
            <strong>{{ item.name || '未命名图层' }}</strong>
            <span>{{ layerLabels[item.type] || '暂不支持的图层：' + item.type }}</span>
            <p v-if="item.type === 'text'">{{ item.props.text }}</p>
          </li>
        </ul>
        <p v-else>本页没有可见图层。</p>
      </details>
    </div>
  </section>
  <p v-else class="works-empty">这部星页暂未保存可预览页面。</p>
</template>

<style scoped>
.works-book-preview {
  display: grid;
  grid-template-columns: minmax(0, 1fr) minmax(272px, 30%);
  grid-template-rows: auto 1fr;
  align-items: start;
  gap: 16px 22px;
  min-width: 0;
  overflow-wrap: anywhere;
}

.works-preview-pages {
  display: flex;
  justify-content: space-between;
  align-items: center;
  gap: 8px;
  min-width: 0;
  text-align: center;
}
.works-preview-pages button { flex: none; padding-inline: 11px; min-height: 44px; }
.works-preview-pages select {
  min-height: 44px;
  min-width: 0;
  max-width: 160px;
  padding: 6px;
  border-radius: var(--org-control-radius);
  border: 1px solid var(--org-control-line);
  background: var(--org-surface);
  color: var(--org-forest);
}

.works-book-stage {
  grid-column: 1;
  grid-row: 1 / 3;
  display: grid;
  place-items: center;
  padding: clamp(10px, 1.6vw, 18px);
  background: var(--org-paper);
  border: 1px solid var(--org-line);
  border-radius: var(--org-radius);
}
.works-book-canvas {
  position: relative;
  isolation: isolate;
  overflow: hidden;
  width: 100%;
  background: var(--org-surface);
  box-shadow: 0 0 0 1px var(--org-line), var(--org-shadow);
  line-height: 1.8;
}
.works-book-canvas img { display: block; width: 100%; height: 100%; object-fit: cover; }
.works-book-background { position: absolute; inset: 0; }
.works-book-object { position: absolute; transform-origin: center; pointer-events: none; }
.works-book-canvas img[data-media-state="error"] { visibility: hidden; }

.works-book-notes { display: grid; grid-template-columns: minmax(0, 1fr); gap: 16px; }
.works-preview-narration, .works-preview-details { border-top: 1px solid var(--org-line); }
.works-preview-narration h4 { margin: 14px 0 6px; color: var(--org-forest); font-size: 16px; }
.works-book-notes p { margin: 0; white-space: pre-wrap; line-height: 1.85; }
.works-preview-narration audio { display: block; width: 100%; min-width: 0; margin-top: 12px; }
.works-preview-details summary { cursor: pointer; padding: 12px 0; font-weight: 600; color: var(--org-green); }
.works-preview-details ul { margin: 0; padding: 0; list-style: none; }
.works-preview-details li { padding-block: 8px; }
.works-preview-details li + li { border-top: 1px dashed var(--org-line); }
.works-preview-details li span { margin-left: 8px; color: var(--org-muted); }
.works-empty { margin: 0; padding: 16px; background: var(--org-paper); border-radius: var(--org-control-radius); }

@media (max-width: 840px) {
  .works-book-preview { grid-template-columns: minmax(0, 1fr); gap: 12px; }
  .works-book-stage { grid-area: auto; }
  .works-preview-narration { border-top: 0; }
  .works-preview-narration h4 { margin-top: 0; }
}
</style>
