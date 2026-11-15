<script lang="ts">
const modalStack: symbol[] = [];
let previousBodyOverflow = "";
let modalLayer = 100;
</script>

<script setup lang="ts">
import { nextTick, onBeforeUnmount, onMounted, ref, watch } from "vue";

import AppIcon from "./AppIcon.vue";

const props = withDefaults(
  defineProps<{
    open: boolean;
    title?: string;
    subtitle?: string;
    width?: string;
    closeOnBackdrop?: boolean;
    closable?: boolean;
    fullscreen?: boolean;
  }>(),
  {
    title: "",
    subtitle: "",
    width: "640px",
    closeOnBackdrop: true,
    closable: true,
    fullscreen: false,
  },
);

const emit = defineEmits<{ close: [] }>();
const dialog = ref<HTMLElement | null>(null);
const layer = ref(100);
const modalID = Symbol("modal");
let previousFocus: HTMLElement | null = null;
let registered = false;

function focusableElements() {
  return Array.from(dialog.value?.querySelectorAll<HTMLElement>('a[href], button, input, select, textarea, [tabindex]:not([tabindex="-1"])') ?? [])
    .filter((element) => !element.matches(":disabled, [hidden], [aria-hidden='true']") && element.getClientRects().length > 0 && element.tabIndex >= 0);
}

function isTopModal() { return modalStack.at(-1) === modalID; }

function closeModal() {
  if (props.closable && isTopModal()) emit("close");
}

async function activate() {
  if (registered) return;
  previousFocus = document.activeElement instanceof HTMLElement ? document.activeElement : null;
  if (!modalStack.length) {
    previousBodyOverflow = document.body.style.overflow;
    document.body.style.overflow = "hidden";
  }
  modalStack.push(modalID);
  layer.value = ++modalLayer;
  registered = true;
  await nextTick();
  if (props.open && registered && isTopModal()) dialog.value?.focus({ preventScroll: true });
}

function deactivate() {
  if (!registered) return;
  const wasTop = isTopModal();
  modalStack.splice(modalStack.indexOf(modalID), 1);
  registered = false;
  if (!modalStack.length) {
    document.body.style.overflow = previousBodyOverflow;
    modalLayer = 100;
  }
  if (wasTop && previousFocus?.isConnected) previousFocus.focus({ preventScroll: true });
}

function onKeydown(event: KeyboardEvent) {
  if (!props.open || !isTopModal() || event.defaultPrevented) return;
  if (event.key === "Escape") {
    event.preventDefault();
    event.stopImmediatePropagation();
    closeModal();
  } else if (event.key === "Tab") {
    const elements = focusableElements();
    const first = elements[0];
    const last = elements.at(-1);
    const active = document.activeElement;
    if (!first) {
      event.preventDefault();
      dialog.value?.focus();
    } else if (event.shiftKey && (active === first || active === dialog.value || !dialog.value?.contains(active))) {
      event.preventDefault();
      last?.focus();
    } else if (!event.shiftKey && (active === last || active === dialog.value || !dialog.value?.contains(active))) {
      event.preventDefault();
      first.focus();
    }
  }
}

function onBackdrop() {
  if (props.closeOnBackdrop) closeModal();
}

watch(() => props.open, (open) => { if (open) void activate(); else deactivate(); }, { flush: "post" });
onMounted(() => {
  window.addEventListener("keydown", onKeydown, true);
  if (props.open) void activate();
});
onBeforeUnmount(() => {
  window.removeEventListener("keydown", onKeydown, true);
  deactivate();
});
</script>

<template>
  <Teleport to="body">
    <Transition name="modal">
      <div v-if="open" class="modal-backdrop" :style="{ zIndex: layer }" @click.self="onBackdrop">
        <section
          ref="dialog"
          tabindex="-1"
          class="modal-card"
          :class="{ 'is-fullscreen': fullscreen }"
          role="dialog"
          aria-modal="true"
          :aria-label="title || '对话框'"
          :style="{ width: fullscreen ? 'calc(100vw - 32px)' : width }"
        >
          <header v-if="title || $slots.header" class="modal-head">
            <slot name="header">
              <div>
                <p v-if="subtitle" class="modal-eyebrow">{{ subtitle }}</p>
                <h2>{{ title }}</h2>
              </div>
            </slot>
            <button class="icon-button" type="button" aria-label="关闭对话框" :disabled="!closable" @click="closeModal">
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
