<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from "vue";
import { loadDocumentFonts } from "@starpage/ui/document-fonts";
import { RATIO_SIZES, type PageRatio } from "@starpage/document-schema";

import type { BookPage } from "~/types";

const props = defineProps<{ page: BookPage; interactive?: boolean }>();
const root = ref<HTMLElement | null>(null);
const width = ref(900);
let observer: ResizeObserver | null = null;

const ratio = computed(() => {
  const dimensions = RATIO_SIZES[props.page.ratio as PageRatio] || RATIO_SIZES["4:3"];
  return dimensions.width / dimensions.height;
});
const scale = computed(() => {
  const designWidth = (RATIO_SIZES[props.page.ratio as PageRatio] || RATIO_SIZES["4:3"]).width;
  return width.value / designWidth;
});
const visibleObjects = computed(() => [...(props.page.objects || [])].filter((object) => object.visible).sort((a, b) => a.zIndex - b.zIndex));

function styleFor(object: BookPage["objects"][number]) {
  return {
    left: `${object.x * scale.value}px`,
    top: `${object.y * scale.value}px`,
    width: `${object.width * scale.value}px`,
    height: `${object.height * scale.value}px`,
    transform: `rotate(${object.rotation}deg)`,
    zIndex: object.zIndex + 1,
  };
}

function textStyle(object: BookPage["objects"][number]) {
  const color = typeof object.props.color === "string" ? object.props.color : "#2B1E3E";
  const fontSize = Number(object.props.fontSize ?? 36);
  const fontFamily = typeof object.props.fontFamily === "string" ? object.props.fontFamily : "Microsoft YaHei";
  const textAlign = typeof object.props.align === "string" ? object.props.align : "left";
  return {
    color,
    fontSize: `${fontSize * scale.value}px`,
    fontFamily,
    fontWeight: String(object.props.fontWeight ?? 400),
    letterSpacing: `${Number(object.props.letterSpacing ?? 0) * scale.value}px`,
    writingMode: object.props.vertical ? "vertical-rl" : "horizontal-tb",
    textAlign,
    lineHeight: String(object.props.lineHeight ?? 1.35),
    whiteSpace: "pre-wrap",
  } as Record<string, string>;
}

onMounted(() => {
  void loadDocumentFonts();
  if (!root.value) return;
  width.value = root.value.clientWidth;
  observer = new ResizeObserver(() => {
    if (root.value) width.value = root.value.clientWidth;
  });
  observer.observe(root.value);
});
onBeforeUnmount(() => observer?.disconnect());
</script>

<template>
  <div
    ref="root"
    class="book-canvas"
    v-media-background="page.background" :style="{
      aspectRatio: String(ratio),
      backgroundColor: page.backgroundColor}"
  >
    <div v-for="object in visibleObjects" :key="object.id" class="book-canvas-object" :style="styleFor(object)">
      <div v-if="object.type === 'text'" :style="textStyle(object)">{{ object.props.text || "" }}</div>
      <img v-else-if="object.type === 'image'" v-media-src="String(object.props.src || '')" :alt="object.name" />
      <div v-else-if="object.type === 'shape'" class="book-shape" :style="{ background: String(object.props.fill || '#F3C9A7'), borderRadius: `${Number(object.props.borderRadius || 22) * scale}px` }" />
      <div v-else class="book-sticker" :style="{ color: String(object.props.color || '#F5B84B'), fontSize: `${Number(object.props.size || 64) * scale}px` }">{{ object.props.glyph || "✦" }}</div>
    </div>
  </div>
</template>
