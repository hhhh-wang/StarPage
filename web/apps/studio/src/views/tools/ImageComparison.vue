<script setup lang="ts">
import { ref } from "vue";

defineProps<{ before: string; after: string; index: number }>();

const divider = ref(50);
const ratio = ref(1);

function measure(event: Event) {
  const image = event.currentTarget as HTMLImageElement;
  if (image.naturalHeight) ratio.value = image.naturalWidth / image.naturalHeight;
}
</script>

<template>
  <div class="comparison">
    <div class="comparison-frame" :style="{ '--divide': divider + '%', '--ratio': ratio }">
      <img v-media-src="after" :alt="'生成结果 ' + (index + 1)" @load="measure" />
      <div class="before">
        <img v-media-src="before" alt="原始画面" />
      </div>
      <span class="tag" :class="{ hidden: divider < 18 }">原图</span>
      <span class="tag right" :class="{ hidden: divider > 82 }">方案 {{ index + 1 }}</span>
      <div class="divider" aria-hidden="true"><i>‹ ›</i></div>
      <input v-model.number="divider" type="range" min="0" max="100" step="1"
        :aria-label="'原图与方案 ' + (index + 1) + ' 对比，左右拖动查看'"
        :aria-valuetext="'原图显示 ' + divider + '%'" />
    </div>
  </div>
</template>

<style scoped>
.comparison {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  place-items: center;
  min-height: 100px;
  background: var(--paper);
  flex: 1;
}
.comparison-frame {
  --max-height: min(68dvh, 650px);
  position: relative;
  width: min(100%, calc(var(--max-height) * var(--ratio)));
  max-height: var(--max-height);
  aspect-ratio: var(--ratio);
  overflow: hidden;
  container-type: inline-size;
}
.comparison img, .before, .comparison input {
  position: absolute;
  inset: 0;
  display: block;
  width: 100%;
  height: 100%;
}
.comparison img { max-height: 100%; object-fit: contain; object-position: center; }
.before {
  background: repeating-conic-gradient(#e0e4ee 0 25%, white 0 50%) 50% / 22px 22px;
  clip-path: inset(0 calc(100% - var(--divide)) 0 0);
}
.comparison input {
  appearance: none;
  padding: 0;
  border: 0;
  margin: 0;
  cursor: ew-resize;
  opacity: 0;
  touch-action: pan-y;
}
.comparison input::-webkit-slider-thumb { appearance: none; width: 0; }
.comparison input::-moz-range-thumb { width: 0; border: 0; }
.comparison-frame:has(input:focus-visible) { outline: 3px solid var(--violet); outline-offset: -3px; }
.tag {
  position: absolute;
  top: 10px;
  left: 10px;
  color: white;
  background: #0e2047d9;
  line-height: 1.8;
  padding: 1px 10px;
  border-radius: 7px;
  font-size: var(--text-xs);
}
.tag.right { left: auto; right: 10px; }
@container (max-width: 148px) {
  .tag { top: 4px; left: 4px; padding-inline: 4px; }
  .tag.right { right: 4px; }
}
@container (max-width: 100px) {
  .tag.right { top: auto; bottom: 4px; }
}
.hidden { visibility: hidden; }
.divider {
  position: absolute;
  left: var(--divide);
  inset-block: 0;
  width: 2px;
  translate: -50% 0;
  background: white;
  box-shadow: 0 0 5px #08143e80;
}
.divider i {
  position: absolute;
  left: 50%;
  top: 50%;
  translate: -50% -50%;
  width: 38px;
  height: 38px;
  display: grid;
  place-items: center;
  border-radius: 50%;
  background: white;
  box-shadow: var(--sp-shadow);
  color: var(--ink);
  white-space: nowrap;
  font-size: 21px;
  font-weight: 700;
  font-style: normal;
}
</style>
