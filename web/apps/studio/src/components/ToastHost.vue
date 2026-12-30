<script setup lang="ts">
import { storeToRefs } from "pinia";
import { computed, shallowRef } from "vue";

import AppIcon from "./AppIcon.vue";
import { useToastStore, type ToastItem } from "../stores/toast";

const toast = useToastStore();
const { items } = storeToRefs(toast);
const hovered = shallowRef<ToastItem>();
const focused = shallowRef<ToastItem>();
let returnFocus: HTMLElement | null = null;

const groups = computed(() => {
  // 计时由 store 管理。读到一半的通知保留到指针和键盘焦点都离开。
  const visible = new Map(items.value.map((item) => [item.id, item]));
  for (const item of [hovered.value, focused.value]) {
    if (item) visible.set(item.id, item);
  }
  const ordered = [...visible.values()].sort((a, b) => a.id - b.id);
  return [
    { role: "alert", items: ordered.filter((item) => item.kind === "error") },
    { role: "status", items: ordered.filter((item) => item.kind !== "error") },
  ];
});

function onFocus(item: ToastItem, event: FocusEvent) {
  focused.value = item;
  const previous = event.relatedTarget;
  if (!(previous instanceof HTMLElement)) returnFocus = null;
  else if (!previous.closest(".toast-host")) returnFocus = previous;
}

function dismiss(id: number) {
  if (hovered.value?.id === id) hovered.value = undefined;
  if (focused.value?.id === id) {
    focused.value = undefined;
    if (returnFocus?.isConnected) returnFocus.focus({ preventScroll: true });
  }
  toast.remove(id);
}
</script>

<template>
  <Teleport to="body">
    <div class="toast-host">
      <TransitionGroup
        v-for="group in groups"
        :key="group.role"
        name="toast"
        tag="div"
        class="toast-list"
        :role="group.role"
        aria-atomic="false"
        aria-relevant="additions"
      >
        <button
          v-for="item in group.items"
          :key="item.id"
          type="button"
          class="toast-item"
          :class="`is-${item.kind}`"
          :aria-label="`${item.message}，关闭通知`"
          @pointerenter="hovered = item"
          @pointerleave="hovered = undefined"
          @mousedown.prevent
          @focus="onFocus(item, $event)"
          @blur="focused = undefined"
          @click="dismiss(item.id)"
        >
          <span class="toast-icon" aria-hidden="true">
            <template v-if="item.kind === 'error'">!</template>
            <AppIcon v-else :name="item.kind === 'success' ? 'check' : 'bell'" :size="18" />
          </span>
          <span class="toast-message">{{ item.message }}</span>
          <span class="toast-dismiss" aria-hidden="true"><AppIcon name="close" :size="17" /></span>
        </button>
      </TransitionGroup>
    </div>
  </Teleport>
</template>

<style scoped>
.toast-host {
  top: env(safe-area-inset-top, 0px);
  position: fixed;
  z-index: 150;
  display: grid;
  pointer-events: none;
  right: env(safe-area-inset-right, 0px);
  width: min(412px, 100% - env(safe-area-inset-left, 0px) - env(safe-area-inset-right, 0px));
  max-height: 50dvh;
  padding: 16px;
  grid-template-columns: minmax(0, 1fr);
  align-content: start;
  gap: 0;
  overflow-x: hidden;
  overflow-y: auto;
  overscroll-behavior: contain;
  scrollbar-width: thin;
}

.toast-list {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: 8px;
  justify-items: end;
}

.toast-list:not(:empty) + .toast-list:not(:empty) { margin-top: 8px; }

.toast-item {
  --notice-color: var(--violet-strong);
  --notice-paper: var(--violet-soft);
  pointer-events: auto;
  color: var(--ink);
  text-align: left;
  width: fit-content;
  max-width: 100%;
  min-width: 0;
  display: grid;
  grid-template-columns: 32px minmax(0, 1fr) 28px;
  align-items: center;
  gap: 10px;
  padding: 12px 10px 12px 14px;
  border: 1px solid var(--line);
  border-radius: var(--radius-md);
  background: var(--surface);
  box-shadow: var(--shadow-md);
  backdrop-filter: none;
  font-family: var(--font-ui);
  font-variant-numeric: lining-nums tabular-nums;
  font-size: var(--text-sm);
  line-height: 1.6;
}

.toast-item.is-error { --notice-color: var(--rose); --notice-paper: var(--rose-soft); }
.toast-item.is-success { --notice-color: var(--green); --notice-paper: var(--green-soft); }
.toast-message { color: var(--ink); overflow-wrap: anywhere; white-space: pre-line; }
.toast-icon, .toast-dismiss { display: grid; place-items: center; width: 100%; aspect-ratio: 1; border-radius: var(--radius-sm); }
.toast-icon { color: var(--notice-color); background: var(--notice-paper); font-size: 18px; font-weight: 700; }
.toast-dismiss { color: var(--muted-strong); }
.toast-item:is(:hover, :focus-visible) { border-color: var(--line-strong); }
.toast-item:is(:hover, :focus-visible) .toast-dismiss { color: var(--ink); background: var(--paper); }
.toast-enter-active, .toast-leave-active { transition: opacity 180ms ease, transform 200ms ease; }
.toast-enter-from, .toast-leave-to { opacity: 0; transform: translateX(16px); }
.toast-leave-active { pointer-events: none; }

@media (max-width: 540px) {
  .toast-host { padding: 12px; }
  .toast-item { width: 100%; }
}

@media (prefers-reduced-motion: reduce) {
  .toast-enter-active, .toast-leave-active { transition: none; }
  .toast-enter-from, .toast-leave-to { transform: none; }
}
</style>
