<script setup lang="ts">
import { onBeforeUnmount, onMounted } from "vue";

import AdminIcon from "./AdminIcon.vue";

const props = withDefaults(defineProps<{ open: boolean; title?: string; subtitle?: string; width?: string }>(), {
  title: "",
  subtitle: "",
  width: "640px",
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
    <Transition name="admin-modal">
      <div v-if="open" class="admin-modal-backdrop" @mousedown.self="emit('close')">
        <section class="admin-modal-card" :style="{ width }" role="dialog" aria-modal="true">
          <header>
            <div><p v-if="subtitle">{{ subtitle }}</p><h2>{{ title }}</h2></div>
            <button class="admin-icon-btn" @click="emit('close')"><AdminIcon name="close" :size="17" /></button>
          </header>
          <div class="admin-modal-body"><slot /></div>
          <footer v-if="$slots.footer"><slot name="footer" /></footer>
        </section>
      </div>
    </Transition>
  </Teleport>
</template>
