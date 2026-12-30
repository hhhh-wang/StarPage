<script lang="ts">
const dialogs: { element: HTMLDialogElement; trigger: HTMLElement | null }[] = [];
let previousOverflow = "";
</script>

<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref, watch } from "vue";
import SiteIcon from "./SiteIcon.vue";

const props = defineProps<{ open: boolean; title: string; busy?: boolean; wide?: boolean }>();
const emit = defineEmits<{ close: [] }>();
const dialog = ref<HTMLDialogElement | null>(null);
const content = ref<HTMLElement | null>(null);
let pressedBackdrop = false;

function requestClose() {
  if (!props.busy) emit("close");
}

function release() {
  const index = dialogs.findIndex(({ element }) => element === dialog.value);
  const closed = dialogs[index];
  if (!closed) return;
  dialogs.splice(index, 1);
  closed.element.close();
  if (!dialogs.length) document.body.style.overflow = previousOverflow;

  // 下层先卸载时，将入口留给仍在显示的弹窗。
  const child = dialogs[index];
  if (child) child.trigger = closed.trigger;
  else if (closed.trigger?.isConnected) closed.trigger.focus({ preventScroll: true });
}

function synchronize(open: boolean) {
  if (!open) return release();
  const element = dialog.value;
  if (!element || element.open) return;
  const trigger = document.activeElement as HTMLElement | null;
  pressedBackdrop = false;
  element.showModal();
  if (!dialogs.length) {
    previousOverflow = document.body.style.overflow;
    document.body.style.overflow = "hidden";
  }
  dialogs.push({ element, trigger });
  if (content.value) content.value.scrollTop = 0;
}

watch(() => props.open, synchronize, { flush: "post" });
onMounted(() => synchronize(props.open));
onBeforeUnmount(release);
</script>

<template>
  <dialog
    ref="dialog"
    class="site-dialog"
    :class="{ 'site-dialog-wide': wide }"
    :aria-label="title"
    :aria-busy="busy"
    @cancel.prevent="requestClose"
    @pointerdown="pressedBackdrop = $event.target === dialog"
    @click.self="pressedBackdrop && requestClose()"
  >
    <div class="site-dialog-inner">
      <header class="site-dialog-head">
        <h2>{{ title }}</h2>
        <button type="button" autofocus :disabled="busy" aria-label="关闭对话框" @click="requestClose">
          <SiteIcon name="close" />
        </button>
      </header>
      <div ref="content" class="site-dialog-content">
        <slot />
      </div>
    </div>
  </dialog>
</template>

<style scoped>
.site-dialog {
  --dialog-gutter: clamp(16px, 3vw, 24px);
  --dialog-inset: max(16px, env(safe-area-inset-top), env(safe-area-inset-bottom));
  --dialog-height: calc(100dvh - 2 * var(--dialog-inset));
  width: min(540px, calc(100% - 32px));
  max-height: var(--dialog-height);
  overflow: hidden;
  padding: 0;
  border: 1px solid var(--public-line);
  border-radius: 18px;
  background: var(--public-surface);
  color: var(--public-ink);
  box-shadow: var(--public-shadow);
  font-size: 15px;
  line-height: 1.7;
  overflow-wrap: anywhere;
}

.site-dialog-wide { width: min(760px, calc(100% - 32px)); }
.site-dialog::backdrop { background: rgb(16 30 58 / 44%); }

dialog.site-dialog .site-dialog-inner {
  display: flex;
  flex-direction: column;
  max-height: calc(var(--dialog-height) - 2px);
  padding: 0;
}

.site-dialog .site-dialog-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 16px;
  padding: 14px var(--dialog-gutter);
  border-bottom: 1px solid var(--public-line);
  background: var(--public-cream);
}

.site-dialog-head h2 {
  margin: 0;
  max-height: 24dvh;
  overflow-y: auto;
  font-size: clamp(18px, 2.5vw, 21px);
  font-weight: 700;
  line-height: 1.5;
}

.site-dialog-head button {
  display: grid;
  flex: none;
  place-items: center;
  width: 42px;
  height: 42px;
  padding: 0;
  border: 1px solid var(--public-line);
  border-radius: var(--sp-field-radius);
  color: var(--public-ink-soft);
  background: var(--public-surface);
}

.site-dialog-head button:enabled:hover {
  color: var(--public-violet);
  border-color: currentColor;
}

.site-dialog-content {
  min-height: 0;
  overflow: auto;
  overscroll-behavior: contain;
  scroll-padding-block: 12px;
  padding: 0 var(--dialog-gutter) var(--dialog-gutter);
}

.site-dialog-content > :slotted(*) { min-width: 0; }
.site-dialog-content :deep(:is(input, textarea, select)) { max-width: 100%; }
.site-dialog-content :deep(.site-mobile-links a) { padding-inline: 12px; border-radius: var(--sp-field-radius); }
.site-dialog-content :deep(.site-support-links a) { border: 1px solid var(--public-line); }
.site-dialog-content :deep(.site-support-links svg) { flex: none; color: var(--public-violet); }
.site-dialog-content :deep(:is(.site-mobile-links, .site-support-links) a:hover),
.site-dialog-content :deep(.site-mobile-links a[aria-current]) {
  color: var(--public-violet);
  background: var(--public-violet-soft);
}

@media (max-width: 540px), (max-height: 480px) {
  .site-dialog .site-dialog-head { padding-block: 10px; }
  .site-dialog-content :deep(:is(input, textarea, select)) { font-size: 16px; }
}
</style>
