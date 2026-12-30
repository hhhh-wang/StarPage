<script setup lang="ts">
import { computed, shallowRef } from "vue";
import SiteIcon from "./SiteIcon.vue";
import { useSiteToast } from "~/composables/useSiteToast";

const toast = useSiteToast();
type ToastItem = (typeof toast.items.value)[number];

const hovered = shallowRef<ToastItem>();
const focused = shallowRef<ToastItem>();
let previousFocus: HTMLElement | null = null;

// 共享计时器到期后，仍允许用户读完正在悬停或聚焦的消息。
const visible = computed(() => {
  const items = new Map(toast.items.value.map(item => [item.id, item]));
  if (hovered.value) items.set(hovered.value.id, hovered.value);
  if (focused.value) items.set(focused.value.id, focused.value);
  return Array.from(items.values()).sort((a, b) => a.id - b.id);
});

function onFocus(event: FocusEvent, item: ToastItem) {
  focused.value = item;
  const from = event.relatedTarget;
  if (!(from instanceof HTMLElement)) previousFocus = null;
  else if (!from.closest(".site-toast-host")) previousFocus = from;
}

function dismiss(id: number) {
  if (hovered.value?.id === id) hovered.value = undefined;
  if (focused.value?.id === id) {
    focused.value = undefined;
    if (previousFocus?.isConnected) previousFocus.focus({ preventScroll: true });
  }
  toast.items.value = toast.items.value.filter(item => item.id !== id);
}
</script>

<template>
  <Teleport to="body">
    <div class="site-toast-host" role="log" aria-label="操作提示" aria-relevant="additions">
      <TransitionGroup name="site-toast">
        <button
          v-for="item in visible"
          :key="item.id"
          type="button"
          class="site-toast"
          :class="item.kind"
          :aria-label="`${item.message}，关闭提示`"
          @pointerenter="hovered = item"
          @pointerleave="hovered = undefined"
          @mousedown.prevent
          @focus="onFocus($event, item)"
          @blur="focused = undefined"
          @keydown.esc.stop.prevent="dismiss(item.id)"
          @click="dismiss(item.id)"
        >
          <span class="site-toast-icon" aria-hidden="true">
            <template v-if="item.kind === 'error'">!</template>
            <SiteIcon v-else :name="item.kind === 'success' ? 'check' : 'bell'" :size="18" />
          </span>
          <span class="site-toast-message">{{ item.message }}</span>
          <SiteIcon name="close" :size="18" />
        </button>
      </TransitionGroup>
    </div>
  </Teleport>
</template>

<style scoped>
.site-toast-host {
  position: fixed;
  z-index: 200;
  inset: auto env(safe-area-inset-right) env(safe-area-inset-bottom) auto;
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  justify-items: end;
  gap: 10px;
  width: min(420px, 100% - env(safe-area-inset-left) - env(safe-area-inset-right));
  max-height: 50dvh;
  padding: 16px;
  overflow-y: auto;
  overscroll-behavior: contain;
  pointer-events: none;
}

.site-toast {
  display: grid;
  grid-template-columns: 32px minmax(0, 1fr) 18px;
  align-items: center;
  gap: 12px;
  min-width: 0;
  max-width: 100%;
  padding: 12px 16px 12px 12px;
  border: 1px solid var(--public-line);
  border-radius: 14px;
  background: var(--public-surface);
  box-shadow: var(--sp-shadow);
  font-size: 14px;
  line-height: 1.65;
  text-align: left;
  pointer-events: auto;
}

.site-toast-icon {
  display: grid;
  place-items: center;
  height: 32px;
  border-radius: var(--sp-field-radius);
  background: var(--public-violet-soft);
  color: var(--public-violet);
  font-size: 18px;
  font-weight: 700;
}

.success .site-toast-icon { color: var(--public-forest); background: var(--public-forest-soft); }
.error .site-toast-icon { color: var(--public-coral); background: var(--public-coral-soft); }
.site-toast-message { color: var(--public-ink); white-space: pre-wrap; overflow-wrap: anywhere; }
.site-toast > svg { color: var(--public-muted); }
.site-toast:is(:hover, :focus-visible) { border-color: var(--public-line-strong); }
.site-toast:is(:hover, :focus-visible) > svg { color: var(--public-violet); }
.site-toast-leave-active { pointer-events: none; }

@media (max-width: 540px) {
  .site-toast-host { padding: 12px; }
  .site-toast { width: 100%; }
}

@media (prefers-reduced-motion: no-preference) {
  .site-toast-enter-active, .site-toast-leave-active { transition: opacity .18s ease, transform .18s ease; }
  .site-toast-enter-from, .site-toast-leave-to { opacity: 0; transform: translateX(15px); }
}
</style>
