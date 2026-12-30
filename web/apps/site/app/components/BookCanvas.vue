<script setup lang="ts">
import { computed, ref, watch, watchEffect } from "vue";
import { loadDocumentFonts } from "@starpage/ui/document-fonts";
import { canvasGlyphStyle, canvasImageFit, canvasObjectStyle, canvasShapeStyle, canvasTextStyle, observeCanvasWidth, usesDocumentFonts } from "@starpage/ui/canvas";
import { RATIO_SIZES, type PageRatio } from "@starpage/document-schema";

import type { BookPage } from "~/types";

const props = defineProps<{ page: BookPage; interactive?: boolean }>();
const emit = defineEmits<{ mediaError: [] }>();
const root = ref<HTMLElement | null>(null);
const width = ref(900);

const dimensions = computed(() => RATIO_SIZES[props.page.ratio as PageRatio] || RATIO_SIZES["4:3"]);
const ratio = computed(() => dimensions.value.width / dimensions.value.height);
const scale = computed(() => width.value / dimensions.value.width);
const visibleObjects = computed(() => (props.page.objects || [])
  .filter(object => object.visible)
  .sort((a, b) => a.zIndex - b.zIndex));

function textStyle(object: BookPage["objects"][number]) {
  return canvasTextStyle(object.props, scale.value);
}

watchEffect(() => {
  if (usesDocumentFonts(visibleObjects.value)) void loadDocumentFonts();
});

watch(root, (element, _, onCleanup) => {
  if (element) onCleanup(observeCanvasWidth(element, width));
}, { flush: "post" });
</script>

<template>
  <div
    ref="root"
    class="book-canvas"
    v-media-background="page.background"
    :style="{ aspectRatio: String(ratio), backgroundColor: page.backgroundColor }"
    @error="emit('mediaError')"
  >
    <div v-for="object in visibleObjects" :key="object.id" class="book-canvas-object" :style="canvasObjectStyle(object, scale)">
      <div v-if="object.type === 'text'" :style="textStyle(object)">{{ object.props.text || "" }}</div>
      <img
        v-else-if="object.type === 'image'"
        v-media-src="String(object.props.src || '')"
        :style="{ objectFit: canvasImageFit(object.props.objectFit) }"
        :alt="object.name"
        @error="emit('mediaError')"
      />
      <div v-else-if="object.type === 'shape'" class="book-shape" :style="canvasShapeStyle(object, scale)" />
      <div v-else class="book-sticker" :style="canvasGlyphStyle(object.props, scale)">{{ object.props.glyph || "✦" }}</div>
    </div>
  </div>
</template>
