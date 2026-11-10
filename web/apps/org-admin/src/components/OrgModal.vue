<script setup lang="ts">
import { onBeforeUnmount, onMounted } from "vue";

import OrgIcon from "./OrgIcon.vue";

const props = withDefaults(defineProps<{ open: boolean; title?: string; subtitle?: string; width?: string }>(), {
  title: "",
  subtitle: "",
  width: "620px",
});
const emit = defineEmits<{ close: [] }>();

function keydown(event: KeyboardEvent) {
  if (event.key === "Escape" && props.open) emit("close");
}
onMounted(() => window.addEventListener("keydown", keydown));
onBeforeUnmount(() => window.removeEventListener("keydown", keydown));
</script>

<template>
  <Teleport to="body">
    <Transition name="org-modal">
      <div v-if="open" class="org-modal-backdrop" @mousedown.self="emit('close')">
        <section class="org-modal-card" :style="{ width }" role="dialog" aria-modal="true">
          <header><div><p v-if="subtitle">{{ subtitle }}</p><h2>{{ title }}</h2></div><button @click="emit('close')"><OrgIcon name="close" :size="17" /></button></header>
          <div class="org-modal-body"><slot /></div>
          <footer v-if="$slots.footer"><slot name="footer" /></footer>
        </section>
      </div>
    </Transition>
  </Teleport>
</template>
