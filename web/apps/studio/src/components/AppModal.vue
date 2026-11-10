<script setup lang="ts">
import { onBeforeUnmount, onMounted } from "vue";

import AppIcon from "./AppIcon.vue";

const props = withDefaults(
  defineProps<{
    open: boolean;
    title?: string;
    subtitle?: string;
    width?: string;
    closeOnBackdrop?: boolean;
  }>(),
  {
    title: "",
    subtitle: "",
    width: "640px",
    closeOnBackdrop: true,
  },
);

const emit = defineEmits<{ close: [] }>();

function onKeydown(event: KeyboardEvent) {
  if (event.key === "Escape" && props.open) emit("close");
}

function onBackdrop() {
  if (props.closeOnBackdrop) emit("close");
}

onMounted(() => window.addEventListener("keydown", onKeydown));
onBeforeUnmount(() => window.removeEventListener("keydown", onKeydown));
</script>

<template>
  <Teleport to="body">
    <Transition name="modal">
      <div v-if="open" class="modal-backdrop" @mousedown.self="onBackdrop">
        <section
          class="modal-card"
          role="dialog"
          aria-modal="true"
          :aria-label="title || '对话框'"
          :style="{ width }"
        >
          <header v-if="title || $slots.header" class="modal-head">
            <slot name="header">
              <div>
                <p v-if="subtitle" class="modal-eyebrow">{{ subtitle }}</p>
                <h2>{{ title }}</h2>
              </div>
            </slot>
            <button class="icon-button" aria-label="关闭" @click="emit('close')">
              <AppIcon name="close" :size="18" />
            </button>
          </header>
          <div class="modal-body"><slot /></div>
          <footer v-if="$slots.footer" class="modal-foot"><slot name="footer" /></footer>
        </section>
      </div>
    </Transition>
  </Teleport>
</template>
