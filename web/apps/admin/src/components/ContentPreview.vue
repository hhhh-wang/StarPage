<script setup lang="ts">
import { computed, ref, watch, watchEffect } from 'vue';
import { loadDocumentFonts } from '@starpage/ui/document-fonts';
import { canvasGlyphStyle, canvasImageFit, canvasObjectStyle, canvasShapeStyle, canvasTextStyle, observeCanvasWidth, usesDocumentFonts } from '@starpage/ui/canvas';
import { RATIO_SIZES, type BookPage } from '@starpage/document-schema';
import AdminIcon from './AdminIcon.vue';

const props = defineProps<{ pages: BookPage[]; label: string }>();
const canvas = ref<HTMLElement | null>(null);
const width = ref(0);
const index = ref(0);
const imageFailed = ref(false);
const audioFailed = ref(false);
const imageAttempt = ref(0);
const audioAttempt = ref(0);
const page = computed(() => props.pages[index.value]);
const dimensions = computed(() => RATIO_SIZES[page.value?.ratio] || RATIO_SIZES['4:3']);
const ratio = computed(() => dimensions.value.width / dimensions.value.height);
const scale = computed(() => width.value / dimensions.value.width);
const objects = computed(() => (page.value?.objects || []).filter(item => item.visible).sort((a, b) => a.zIndex - b.zIndex));
const objectTypes = { text: '文字', image: '图片', shape: '形状', icon: '图标', sticker: '贴纸' };

function retryImages() {
  imageFailed.value = false;
  imageAttempt.value++;
}

function retryAudio() {
  audioFailed.value = false;
  audioAttempt.value++;
}

function jump(event: Event) {
  const input = event.target as HTMLInputElement;
  if (input.validity.valid && Number.isInteger(input.valueAsNumber)) index.value = input.valueAsNumber - 1;
  input.value = String(index.value + 1);
}

watch(() => props.pages, () => { index.value = 0; });
watch(page, () => {
  imageFailed.value = false;
  audioFailed.value = false;
});

watch(canvas, (element, _, onCleanup) => {
  if (element) onCleanup(observeCanvasWidth(element, width));
}, { flush: 'post' });

watchEffect(() => {
  if (usesDocumentFonts(objects.value)) void loadDocumentFonts();
});
</script>

<template>
  <section class="content-preview" :aria-label="label">
    <template v-if="page">
      <nav aria-label="预览翻页">
        <button type="button" class="admin-secondary small" :disabled="index === 0" @click="index--">
          <AdminIcon name="chevron-left" :size="15" />上一页
        </button>
        <span class="preview-position">
          <strong>{{ label }}</strong>
          <input
            v-if="pages.length > 2" type="number" min="1" :max="pages.length" :value="index + 1"
            aria-label="跳转到指定页" @change="jump" @keydown.enter.prevent="jump"
          />
          <span v-else>{{ index + 1 }}</span>
          / {{ pages.length }}
        </span>
        <button type="button" class="admin-secondary small" :disabled="index >= pages.length - 1" @click="index++">
          下一页<AdminIcon name="chevron-right" :size="15" />
        </button>
      </nav>
      <div class="preview-stage">
        <div
          ref="canvas" :key="`${page.id}-${imageAttempt}`" class="content-preview-canvas"
          :style="{ aspectRatio: String(ratio), maxWidth: `max(240px, ${ratio * 56}dvh)`, backgroundColor: page.backgroundColor }"
        >
          <img v-if="page.background" v-media-src="page.background" class="content-preview-background" alt="页面背景" @error="imageFailed = true" />
          <div v-for="item in objects" :key="item.id" class="preview-object" :style="canvasObjectStyle(item, scale)">
            <div v-if="item.type === 'text'" :style="canvasTextStyle(item.props, scale)">{{ item.props.text }}</div>
            <img v-else-if="item.type === 'image'" v-media-src="String(item.props.src || '')"
              :style="{ objectFit: canvasImageFit(item.props.objectFit) }" :alt="item.name" @error="imageFailed = true" />
            <div v-else-if="item.type === 'shape'" class="content-preview-shape" :style="canvasShapeStyle(item, scale)" />
            <span v-else :style="canvasGlyphStyle(item.props, scale)">
              {{ item.props.glyph || '✦' }}
            </span>
          </div>
        </div>
      </div>
      <div v-if="imageFailed" class="console-error preview-error" role="alert">
        <span>部分图片读取失败，请核对资源后再作出审核决定。</span>
        <button type="button" class="admin-secondary small" @click="retryImages">重新读取本页图片</button>
      </div>
      <div class="preview-narration">
        <strong>旁白</strong>
        <p class="content-preview-narration">{{ page.narration || '本页未填写旁白。' }}</p>
        <audio
          v-if="page.audioUrl" :key="`${page.id}-${audioAttempt}`" v-media-src="page.audioUrl"
          controls preload="none" aria-label="本页旁白" @error="audioFailed = true"
        />
        <div v-if="audioFailed" class="console-error preview-error" role="alert">
          <span>本页旁白音频读取失败，请核对音频资源。</span>
          <button type="button" class="admin-secondary small" @click="retryAudio">重新读取本页旁白</button>
        </div>
      </div>
      <details :key="page.id">
        <summary>查看本页文字与对象（{{ objects.length }}）</summary>
        <ul v-if="objects.length">
          <li v-for="item in objects" :key="item.id">
            <span>{{ objectTypes[item.type] || item.type }}</span> {{ item.name }}
            <p v-if="item.type === 'text'">{{ item.props.text }}</p>
          </li>
        </ul>
        <p v-else>本页没有可见对象。</p>
      </details>
    </template>
    <p v-else class="console-empty">{{ label }}暂无可预览页面。</p>
  </section>
</template>

<style scoped>
.content-preview {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: 14px;
  min-width: 0;
  overflow-wrap: anywhere;
  color: var(--a-body);
  font-size: 14px;
}
.content-preview nav, .preview-position { display: flex; align-items: center; gap: 8px; }
.content-preview nav { justify-content: space-between; font-size: 13px; }
.preview-position { flex-wrap: wrap; justify-content: center; gap: 4px 7px; color: var(--a-muted); }
.preview-position strong { color: var(--a-ink); }
.preview-position input {
  width: 60px;
  min-height: 36px;
  border: 1px solid var(--a-control-line);
  border-radius: var(--a-control-radius);
  background: var(--a-surface);
  color: var(--a-ink);
  text-align: center;
}
.preview-stage { padding: 12px; border-radius: 14px; background: var(--a-paper); }
.content-preview-canvas {
  position: relative;
  isolation: isolate;
  overflow: hidden;
  width: 100%;
  margin: auto;
  background: var(--a-surface);
  box-shadow: 0 0 0 1px var(--a-line), var(--a-shadow);
}
.preview-object, .content-preview-background { position: absolute; }
.content-preview-background { inset: 0; }
.content-preview-canvas img, .content-preview-shape { display: block; width: 100%; height: 100%; object-fit: cover; }
.content-preview-canvas img[data-media-state="error"] { visibility: hidden; }
.preview-error { display: flex; flex-wrap: wrap; align-items: center; gap: 8px; }
.preview-error button { flex-shrink: 0; min-height: 40px; }
.preview-narration { display: grid; grid-template-columns: minmax(0, 1fr); gap: 6px; }
.preview-narration strong { color: var(--a-muted); font-size: 13px; }
.content-preview-narration, .content-preview details p { margin: 0; white-space: pre-wrap; line-height: 1.8; }
.content-preview audio { width: 100%; min-width: 0; }
.content-preview details { border-top: 1px solid var(--a-line); }
.content-preview summary { padding-block: 10px; color: var(--a-violet); font-weight: 600; }
.content-preview ul { margin: 0; padding: 0; list-style: none; }
.content-preview li { padding: 8px 0; border-top: 1px solid var(--a-line); }
.content-preview li span { margin-right: 8px; color: var(--a-muted); font-size: 12px; }

@media (max-width: 540px) {
  .content-preview nav button { flex: none; gap: 2px; padding-inline: 8px; }
  .preview-position { gap: 3px; }
  .preview-position strong { flex-basis: 100%; text-align: center; }
  .preview-position input { width: 48px; }
  .preview-stage { padding: 8px; }
}
</style>
