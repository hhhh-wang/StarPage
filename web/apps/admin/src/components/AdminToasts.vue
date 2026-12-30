<script setup lang="ts">
import { computed, shallowRef, useId, watch } from 'vue';
import { useToast } from '../stores/toast';
import AdminIcon from './AdminIcon.vue';
import { adminToastTarget } from './AdminModal.vue';

const store = useToast();
type Toast = (typeof store.items)[number];
const icons = { success: 'check', error: 'flag', info: 'bell' };
const messageId = useId();
const hovered = shallowRef<Toast>();
const focused = shallowRef<Toast>();
let previousFocus: HTMLElement | null = null;

// 计时仍由 store 管理。阅读中的提示即使到期，也保留到指针和焦点都移开。
const visibleItems = computed(() => {
  const items = new Map(store.items.map(item => [item.id, item]));
  for (const item of [hovered.value, focused.value]) {
    if (item) items.set(item.id, item);
  }
  return [...items.values()].sort((a, b) => a.id - b.id);
});

function rememberFocus(item: Toast, event: FocusEvent) {
  focused.value = item;
  const from = event.relatedTarget;
  if (from instanceof HTMLElement && !from.closest('.admin-toasts')) previousFocus = from;
}

function leaveFocus(event: FocusEvent) {
  focused.value = undefined;
  const next = event.relatedTarget;
  if (!(next instanceof HTMLElement) || !next.closest('.admin-toasts')) previousFocus = null;
}

function dismiss(item: Toast, event: MouseEvent) {
  const selection = window.getSelection();
  const target = event.target as Element;
  if (!target.closest('button') && selection && !selection.isCollapsed && selection.containsNode(target, true)) return;

  if (hovered.value?.id === item.id) hovered.value = undefined;
  if (focused.value?.id === item.id) {
    focused.value = undefined;
    if (previousFocus?.isConnected) previousFocus.focus({ preventScroll: true });
    previousFocus = null;
  }
  store.items = store.items.filter(toast => toast.id !== item.id);
}

watch(adminToastTarget, () => {
  hovered.value = undefined;
  focused.value = undefined;
  previousFocus = null;
});
</script>

<template>
  <Teleport :to="adminToastTarget">
    <div class="admin-toasts" :class="{ 'in-dialog': adminToastTarget !== 'body' }">
      <TransitionGroup name="admin-toast">
        <div
          v-for="item in visibleItems" :key="item.id" class="admin-toast" :class="item.kind"
          @pointerenter="hovered = item" @pointerleave="hovered = undefined"
          @click="dismiss(item, $event)"
        >
          <span class="admin-toast-icon"><AdminIcon :name="icons[item.kind]" :size="17" /></span>
          <span
            :id="`${messageId}-${item.id}`" class="admin-toast-message"
            :role="item.kind === 'error' ? 'alert' : 'status'" aria-atomic="true"
          >{{ item.message }}</span>
          <button
            type="button" class="admin-icon-btn" aria-label="关闭提示" :aria-describedby="`${messageId}-${item.id}`"
            @focus="rememberFocus(item, $event)" @blur="leaveFocus"
          >
            <AdminIcon name="close" :size="18" />
          </button>
        </div>
      </TransitionGroup>
    </div>
  </Teleport>
</template>

<style scoped>
.admin-toasts {
  top: max(4px, env(safe-area-inset-top));
  right: max(4px, env(safe-area-inset-right));
  grid-template-columns: minmax(0, 1fr);
  width: min(404px, calc(100% - 8px));
  max-height: min(60dvh, 32rem);
  overflow: auto;
  overscroll-behavior: contain;
  scroll-padding-block: 12px;
}

.admin-toasts:has(.admin-toast) { padding: 12px; pointer-events: auto; }
.admin-toasts.in-dialog {
  position: static;
  width: 100%;
  max-height: min(22dvh, 12rem);
}

.admin-toast {
  display: grid;
  grid-template-columns: 28px minmax(0, 1fr) 40px;
  align-items: start;
  gap: 10px;
  padding: 9px 8px 9px 14px;
  border-left: 1px solid var(--a-line);
  border-radius: 14px;
}

.admin-toast-icon {
  display: grid;
  place-items: center;
  width: 28px;
  height: 28px;
  margin-top: 6px;
  border-radius: 50%;
  background: var(--a-blue-soft);
}

.admin-toast.success .admin-toast-icon { background: var(--a-green-soft); }
.admin-toast.error .admin-toast-icon { background: var(--a-rose-soft); }
.admin-toast-message {
  min-width: 0;
  padding-block: 8px;
  color: var(--a-ink);
  font-size: 14px;
  line-height: 1.7;
  white-space: pre-wrap;
  cursor: text;
  user-select: text;
}

.admin-toast .admin-icon-btn {
  position: sticky;
  top: 0;
  border-color: transparent;
}
</style>
