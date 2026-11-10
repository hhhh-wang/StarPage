<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from "vue";

import type { BookPage } from "~/types";

const props = defineProps<{ page: BookPage; interactive?: boolean }>();
const root = ref<HTMLElement | null>(null);
const width = ref(900);
let observer: ResizeObserver | null = null;

const ratio = computed(() => {
  const [w, h] = props.page.ratio.split(":").map(Number);
  return w && h ? w / h : 4 / 3;
});
const scale = computed(() => {
  const designWidth = props.page.ratio === "16:9" ? 1440 : props.page.ratio === "9:16" ? 720 : props.page.ratio === "1:1" ? 1080 : 1200;
  return width.value / designWidth;
});
const visibleObjects = computed(() => [...props.page.objects].filter((object) => object.visible).sort((a, b) => a.zIndex - b.zIndex));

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
  const fontFamily = typeof object.props.fontFamily === "string" ? object.props.fontFamily : "Noto Serif SC";
  const textAlign = typeof object.props.align === "string" ? object.props.align : "left";
  return {
    color,
    fontSize: `${fontSize * scale.value}px`,
    fontFamily,
    textAlign,
    lineHeight: String(object.props.lineHeight ?? 1.35),
    whiteSpace: "pre-wrap",
  } as Record<string, string>;
}

onMounted(() => {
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
    :style="{
      aspectRatio: String(ratio),
      backgroundColor: page.backgroundColor,
      backgroundImage: page.background ? `url(${page.background})` : undefined,
    }"
  >
    <div v-for="object in visibleObjects" :key="object.id" class="book-canvas-object" :style="styleFor(object)">
      <div v-if="object.type === 'text'" :style="textStyle(object)">{{ object.props.text || "" }}</div>
      <img v-else-if="object.type === 'image'" :src="String(object.props.src || '')" :alt="object.name" />
      <div v-else-if="object.type === 'shape'" class="book-shape" :style="{ background: String(object.props.fill || '#F3C9A7'), borderRadius: `${Number(object.props.borderRadius || 22) * scale}px` }" />
      <div v-else class="book-sticker" :style="{ color: String(object.props.color || '#F5B84B'), fontSize: `${Number(object.props.size || 64) * scale}px` }">{{ object.props.glyph || "✦" }}</div>
    </div>
  </div>
</template>
