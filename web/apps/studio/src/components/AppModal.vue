<script lang="ts">
type ModalEntry = {
  element: HTMLElement;
  returnFocus: HTMLElement | null;
};

const modalStack: ModalEntry[] = [];
let previousBodyOverflow = "";
let modalLayer = 100;
</script>

<script setup lang="ts">
import { nextTick, onBeforeUnmount, onMounted, onUpdated, ref, useId, watch } from "vue";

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
    busy?: boolean;
    noticeError?: boolean;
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
const id = useId();
let entry: ModalEntry | undefined;
let pressedBackdrop = false;

function focusableElements() {
  const controls = dialog.value?.querySelectorAll<HTMLElement>(
    'a[href], button, input, select, textarea, summary, audio[controls], video[controls], [contenteditable="true"], [tabindex]',
  );
  return Array.from(controls ?? []).filter((element) =>
    element.tabIndex >= 0 &&
    !element.matches(":disabled, [hidden], [inert], [inert] *, [aria-hidden='true'], [aria-hidden='true'] *") &&
    element.getClientRects().length > 0 &&
    element.checkVisibility?.({ visibilityProperty: true }) !== false,
  );
}

function isTopModal() {
  return entry !== undefined && modalStack.at(-1) === entry;
}

function closeModal() {
  if (props.closable && isTopModal()) emit("close");
}

function containFocus() {
  if (props.open && isTopModal() && dialog.value && !dialog.value.contains(document.activeElement)) {
    dialog.value.focus({ preventScroll: true });
  }
}

async function activate() {
  if (entry || !dialog.value) return;
  entry = {
    element: dialog.value,
    returnFocus: document.activeElement instanceof HTMLElement ? document.activeElement : null,
  };
  const parent = modalStack.at(-1);
  if (parent) {
    parent.element.inert = true;
  } else {
    previousBodyOverflow = document.body.style.overflow;
    document.body.style.overflow = "hidden";
  }
  modalStack.push(entry);
  layer.value = ++modalLayer;
  window.addEventListener("keydown", onKeydown, true);
  window.addEventListener("focusin", containFocus, true);
  await nextTick();
  containFocus();
}

function deactivate() {
  if (!entry) return;
  window.removeEventListener("keydown", onKeydown, true);
  window.removeEventListener("focusin", containFocus, true);
  entry.element.inert = true;
  const { returnFocus } = entry;
  const index = modalStack.indexOf(entry);
  modalStack.splice(index, 1);
  entry = undefined;
  // 下层先关闭时，把原入口交给仍然打开的上层，避免焦点回到正在离场的节点。
  const child = modalStack[index];
  if (child) {
    child.returnFocus = returnFocus;
    return;
  }
  const parent = modalStack.at(-1);
  if (parent) {
    parent.element.inert = false;
  } else {
    document.body.style.overflow = previousBodyOverflow;
    modalLayer = 100;
  }
  if (returnFocus?.isConnected) returnFocus.focus({ preventScroll: true });
  if (parent && !parent.element.contains(document.activeElement)) {
    parent.element.focus({ preventScroll: true });
  } else if (!parent && document.activeElement === document.body) {
    document.getElementById("studio-main-content")?.focus({ preventScroll: true });
  }
}

function onKeydown(event: KeyboardEvent) {
  if (!props.open || !isTopModal() || event.defaultPrevented || event.isComposing) return;
  if (event.key === "Escape") {
    event.preventDefault();
    event.stopImmediatePropagation();
    closeModal();
  } else if (event.key === "Tab" && !event.ctrlKey && !event.metaKey && !event.altKey) {
    const elements = focusableElements();
    const first = elements[0];
    const last = elements.at(-1);
    const active = document.activeElement;
    const edge = event.shiftKey ? first : last;
    if (!first || active === edge || active === dialog.value || !dialog.value?.contains(active)) {
      event.preventDefault();
      const target = event.shiftKey ? last : first;
      (target ?? dialog.value)?.focus();
    }
  }
}

function onPointerDown(event: PointerEvent) {
  pressedBackdrop = event.target === event.currentTarget;
  if (pressedBackdrop) event.preventDefault();
}

function onBackdrop() {
  if (pressedBackdrop && props.closeOnBackdrop) closeModal();
}

watch(() => props.open, (open) => {
  if (open) void activate();
  else deactivate();
}, { flush: "post" });
onMounted(() => { if (props.open) void activate(); });
onUpdated(containFocus);
onBeforeUnmount(deactivate);
</script>

<template>
  <Teleport to="body">
    <Transition name="modal">
      <div
        v-if="open"
        class="modal-backdrop"
        :style="{ zIndex: layer }"
        @pointerdown="onPointerDown"
        @click.self="onBackdrop"
      >
        <section
          ref="dialog"
          tabindex="-1"
          class="modal-card"
          :class="{ 'is-fullscreen': fullscreen }"
          role="dialog"
          aria-modal="true"
          :aria-labelledby="title && !$slots.header ? id + '-title' : undefined"
          :aria-label="$slots.header || !title ? title || '对话框' : undefined"
          :aria-describedby="$slots.notice ? id + '-notice' : undefined"
          :style="{ width: fullscreen ? '100%' : width }"
        >
          <header v-if="title || $slots.header" class="modal-head">
            <slot name="header">
              <div class="modal-heading">
                <h2 :id="id + '-title'">{{ title }}</h2>
                <p v-if="subtitle" class="modal-eyebrow">{{ subtitle }}</p>
              </div>
            </slot>
            <button class="icon-button modal-close" type="button" aria-label="关闭对话框" :disabled="!closable" @click="closeModal">
              <AppIcon name="close" :size="20" />
            </button>
          </header>
          <div class="modal-body">
            <div
              v-if="$slots.notice"
              :id="id + '-notice'"
              class="modal-notice"
              :class="{ 'is-error': noticeError }"
              :role="noticeError ? 'alert' : 'status'"
              aria-atomic="true"
            >
              <span class="modal-notice-icon" aria-hidden="true">
                <AppIcon v-if="busy" name="refresh" class="spin" />
                <AppIcon v-else :name="noticeError ? 'bell' : 'clock'" />
              </span>
              <slot name="notice" />
            </div>
            <slot />
          </div>
          <footer v-if="$slots.footer" class="modal-foot" :aria-busy="busy || undefined">
            <slot name="footer" />
          </footer>
        </section>
      </div>
    </Transition>
  </Teleport>
</template>

<style scoped>
.modal-backdrop {
  --modal-inset: clamp(12px, 2vw, 24px);
  --modal-padding: clamp(16px, 3vw, 24px);
  display: grid;
  position: fixed;
  z-index: 100;
  inset: 0;
  place-items: center;
  grid-template: minmax(0, 1fr) / minmax(0, 1fr);
  max-height: 100dvh;
  padding: max(var(--modal-inset), env(safe-area-inset-top))
    max(var(--modal-inset), env(safe-area-inset-right))
    max(var(--modal-inset), env(safe-area-inset-bottom))
    max(var(--modal-inset), env(safe-area-inset-left));
  background: rgb(15 30 62 / 44%);
  backdrop-filter: none;
  overscroll-behavior: contain;
}

.modal-card {
  min-width: 0;
  display: flex;
  flex-direction: column;
  overflow: hidden;
  background: var(--surface);
  box-shadow: var(--shadow-lg);
  max-width: 100%;
  max-height: 100%;
  border: 1px solid var(--line);
  border-radius: var(--radius-lg);
  font-family: var(--font-ui);
  font-variant-numeric: lining-nums tabular-nums;
}

.modal-card.is-fullscreen { height: 100%; max-height: 100%; }
.modal-card.is-fullscreen .modal-body { flex: 1; padding: 16px; }
.modal-card:focus { outline: none; }
.modal-card:focus-visible { outline: 3px solid var(--violet); outline-offset: -3px; }

.modal-head, .modal-foot {
  display: flex;
  flex: none;
  align-items: center;
  padding-inline: var(--modal-padding);
  overflow-wrap: anywhere;
}

.modal-head { justify-content: space-between; gap: 14px; padding-block: 16px; border-bottom: 1px solid var(--line); }
.modal-head :deep(h2) { margin: 0; font-size: 22px; font-weight: 600; }
.modal-heading { min-width: 0; max-height: 26dvh; overflow-y: auto; }
.modal-heading h2 { font-size: clamp(18px, 2.3vw, 21px); line-height: 1.4; color: var(--ink); }
.modal-eyebrow { margin: 4px 0 0; color: var(--muted-strong); font-size: 13px; font-weight: 400; letter-spacing: normal; }
.modal-close { width: 42px; height: 42px; }
.modal-close:enabled:hover { color: var(--violet-strong); border-color: var(--line-strong); background: var(--violet-mist); }

.modal-body {
  min-width: 0;
  overflow: auto;
  overscroll-behavior: contain;
  min-height: 0;
  padding: var(--modal-padding);
  scroll-padding-block: 12px;
}

.modal-notice {
  display: grid;
  grid-template-columns: 40px minmax(0, 1fr);
  align-items: start;
  gap: 14px;
  color: var(--ink);
  font-size: 15px;
  line-height: 1.7;
  overflow-wrap: anywhere;
}

.modal-notice-icon {
  display: grid;
  place-items: center;
  width: 100%;
  aspect-ratio: 1;
  border-radius: 12px;
  color: var(--violet-strong);
  background: var(--violet-soft);
}

.modal-notice.is-error .modal-notice-icon { color: var(--rose); background: var(--rose-soft); }
.modal-foot {
  justify-content: flex-end;
  flex-wrap: wrap;
  gap: 10px;
  padding-block: 14px;
  border-top: 1px solid var(--line);
  background: var(--surface-soft);
}
.modal-enter-active, .modal-leave-active { transition: opacity 180ms ease; }
.modal-enter-active .modal-card, .modal-leave-active .modal-card { transition: transform 200ms ease, opacity 160ms ease; }
.modal-enter-from, .modal-leave-to { opacity: 0; }
.modal-enter-from .modal-card, .modal-leave-to .modal-card { opacity: 0; transform: translateY(12px) scale(.98); }

@media (max-width: 540px) {
  .modal-head, .modal-foot { padding-block: 12px; gap: 8px; }
  .modal-card { border-radius: var(--radius-md); }
  .modal-notice { grid-template-columns: 32px minmax(0, 1fr); gap: 10px; }
  .modal-notice-icon { border-radius: var(--radius-sm); }
}

@media (max-width: 720px), (max-height: 540px) {
  .modal-backdrop:has(> .is-fullscreen) { --modal-inset: 0px; }
  .modal-card.is-fullscreen { border: 0; border-radius: 0; }
  .modal-card.is-fullscreen .modal-head { padding-block: 6px; }
  .modal-card.is-fullscreen .modal-body { padding: 10px 12px; }
}

@media (max-height: 500px) {
  .modal-card { overflow-y: auto; overscroll-behavior: contain; }
  .modal-card:not(.is-fullscreen) .modal-body { flex: none; overflow: visible; }
  .modal-head, .modal-foot { padding-block: 10px; }
}

@media (prefers-reduced-motion: reduce) {
  .modal-enter-active, .modal-leave-active, .modal-card { transition: none; }
  .modal-enter-from .modal-card, .modal-leave-to .modal-card { transform: none; }
  .modal-notice-icon .spin { animation: none; }
}
</style>
