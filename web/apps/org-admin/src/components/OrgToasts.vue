<script setup lang="ts">
import { computed, shallowRef, watch } from "vue";
import { useOrgToast } from "../stores/toast";
import OrgIcon from "./OrgIcon.vue";
import { orgToastStart, orgToastTarget } from "./OrgModal.vue";

const toast = useOrgToast();
type Notice = (typeof toast.items)[number];
const hovered = shallowRef<Notice>();
const focused = shallowRef<Notice>();
let returnFocus: HTMLElement | null = null;

// 到期由 store 处理，正在阅读的通知保留到鼠标和键盘焦点都离开。
const visibleItems = computed(() => {
  const items = new Map(toast.items.map(item => [item.id, item]));
  if (hovered.value) items.set(hovered.value.id, hovered.value);
  if (focused.value) items.set(focused.value.id, focused.value);
  return [...items.values()].filter(item => item.id > orgToastStart.value).sort((a, b) => b.id - a.id);
});

function rememberFocus(item: Notice, event: FocusEvent) {
  focused.value = item;
  const previous = event.relatedTarget;
  if (previous instanceof HTMLElement && !previous.closest(".org-toasts")) returnFocus = previous;
}

function leaveFocus(event: FocusEvent) {
  focused.value = undefined;
  const next = event.relatedTarget;
  if (!(next instanceof HTMLElement && next.closest(".org-toasts"))) returnFocus = null;
}

function dismiss(item: Notice) {
  if (hovered.value?.id === item.id) hovered.value = undefined;
  if (focused.value?.id === item.id) {
    if (returnFocus?.isConnected) returnFocus.focus({ preventScroll: true });
    if (document.activeElement?.closest(".org-toasts")) {
      const host = orgToastTarget.value;
      const fallback = typeof host === "string" ? document.getElementById("org-content") : host.closest("dialog");
      fallback?.focus({ preventScroll: true });
    }
    focused.value = undefined;
    returnFocus = null;
  }
  toast.items = toast.items.filter(current => current.id !== item.id);
}

watch(orgToastTarget, () => {
  hovered.value = undefined;
  focused.value = undefined;
  returnFocus = null;
});
</script>

<template>
  <Teleport :to="orgToastTarget">
    <div :key="orgToastStart" class="org-toasts" :class="{ 'in-dialog': orgToastTarget !== 'body' }">
      <TransitionGroup name="org-toast" @before-leave="$event.setAttribute('inert', '')">
        <div
          v-for="item in visibleItems" :key="item.id"
          :role="item.kind === 'error' ? 'alert' : 'status'" aria-atomic="true"
        >
          <button
            type="button" class="org-toast-button" :class="item.kind"
            :aria-label="'关闭通知，' + item.message" title="关闭通知"
            @pointerenter="hovered = item" @pointerleave="hovered = undefined"
            @focus="rememberFocus(item, $event)" @blur="leaveFocus"
            @click="dismiss(item)" @keydown.esc.stop.prevent="dismiss(item)"
          >
            <span class="org-toast-symbol" aria-hidden="true">
              <OrgIcon v-if="item.kind === 'success'" name="check" :size="18" />
              <template v-else>{{ item.kind === "error" ? "!" : "i" }}</template>
            </span>
            <span class="org-toast-message">{{ item.message }}</span>
            <OrgIcon name="close" :size="18" />
          </button>
        </div>
      </TransitionGroup>
    </div>
  </Teleport>
</template>

<style scoped>
.org-toasts {
  --toast-inset: max(8px, env(safe-area-inset-left), env(safe-area-inset-right));
  right: var(--toast-inset);
  bottom: max(12px, env(safe-area-inset-bottom));
  grid-template-columns: minmax(0, 1fr);
  max-width: min(406px, 100% - 2 * var(--toast-inset));
  max-height: min(50dvh, 28rem);
  overflow: auto;
  overscroll-behavior: contain;
  scroll-padding: 8px;
}

.org-toasts:has(.org-toast-button) { padding: 8px; }
.org-toasts.in-dialog { position: static; max-width: none; max-height: max(80px, 20dvh); }
.org-toasts.in-dialog:has(.org-toast-button) { padding: 12px var(--dialog-pad) 6px; }

.org-toast-button {
  --notice-tint: var(--org-blue-soft);
  display: grid;
  grid-template-columns: 28px minmax(0, 1fr) 18px;
  align-items: start;
  gap: 12px;
  width: 100%;
  padding: 12px 14px;
  border-left: 1px solid var(--org-line);
  border-radius: 14px;
  box-shadow: var(--org-shadow);
}

.org-toast-button.success { --notice-tint: var(--org-green-soft); }
.org-toast-button.error { --notice-tint: var(--org-rose-soft); }
.org-toast-button:is(:hover, :focus-visible) { border-color: currentColor; }
.in-dialog .org-toast-button { background: var(--notice-tint); box-shadow: none; }
.org-toast-button > .org-icon { margin-top: 5px; color: var(--org-muted); }

.org-toast-symbol {
  display: grid;
  place-items: center;
  width: 28px;
  height: 28px;
  border-radius: 50%;
  background: var(--notice-tint);
  font-size: 16px;
  font-weight: 700;
}

.in-dialog .org-toast-symbol { background: var(--org-surface); }
.org-toast-message {
  padding-block: 2px;
  color: var(--org-ink);
  font-size: 14px;
  line-height: 1.7;
  white-space: pre-wrap;
}
</style>
