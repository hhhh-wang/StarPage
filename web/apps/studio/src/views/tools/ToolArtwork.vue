<script setup lang="ts">
import { computed, ref, watch } from "vue";

import coast from "@starpage/ui/art/coast.webp";
import cutpaper from "@starpage/ui/art/cutpaper.webp";
import desk from "@starpage/ui/art/desk.webp";
import listen from "@starpage/ui/art/listen.webp";
import meadow from "@starpage/ui/art/meadow.webp";
import ocean from "@starpage/ui/art/ocean.webp";
import pastel from "@starpage/ui/art/pastel.webp";
import post from "@starpage/ui/art/post.webp";
import seed from "@starpage/ui/art/seed.webp";
import sketch from "@starpage/ui/art/sketch.webp";
import sound from "@starpage/ui/art/sound.webp";
import starlight from "@starpage/ui/art/starlight.webp";
import umbrella from "@starpage/ui/art/umbrella.webp";

const props = defineProps<{ toolKey: string }>();
const artwork = new Map([
  ["chat", starlight],
  ["text-to-image", post],
  ["image-to-image", pastel],
  ["ai-video", seed],
  ["doodle", sketch],
  ["eraser", meadow],
  ["inpaint", umbrella],
  ["outpaint", ocean],
  ["cutout", cutpaper],
  ["background", coast],
  ["tts", sound],
  ["prompt-translate", desk],
  ["voice-clone", listen],
]);

const source = computed(() => artwork.get(props.toolKey));
const failed = ref(false);
watch(source, () => { failed.value = false; });
</script>

<template>
  <span class="tool-artwork" aria-hidden="true">
    <img v-if="source && !failed" :key="source" :src="source" alt="" loading="lazy" decoding="async" @error="failed = true" />
    <slot v-else />
  </span>
</template>

<style scoped>
.tool-artwork {
  display: grid;
  place-items: center;
  overflow: hidden;
  color: var(--violet);
  background: var(--violet-soft);
}
.tool-artwork img { display: block; width: 100%; height: 100%; object-fit: cover; }
</style>
