<script lang="ts">
import { computed, shallowReactive } from 'vue';

interface ModalLayer {
  element: HTMLDialogElement;
  trigger: HTMLElement | null;
  notices: HTMLElement | null;
}

const layers = shallowReactive<ModalLayer[]>([]);
let previousOverflow = '';

// 原生模态框会使外部节点不可交互，提示也要随最上层对话框移动。
export const adminToastTarget = computed(() => layers.at(-1)?.notices ?? 'body');
</script>

<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref, useId, watch } from 'vue';
import AdminIcon from './AdminIcon.vue';

const props = withDefaults(defineProps<{
  open: boolean;
  title?: string;
  subtitle?: string;
  width?: string;
  busy?: boolean;
  closable?: boolean;
}>(), { title: '', subtitle: '', width: '640px', busy: false, closable: true });
const emit = defineEmits<{ close: [] }>();

const dialog = ref<HTMLDialogElement | null>(null);
const content = ref<HTMLElement | null>(null);
const notices = ref<HTMLElement | null>(null);
const subtitleId = useId();
const nested = computed(() => layers.length > 1 && layers[0].element !== dialog.value);
let pressedBackdrop = false;

function close() {
  if (!props.busy && props.closable && layers.at(-1)?.element === dialog.value) emit('close');
}

function isBackdrop(event: MouseEvent) {
  if (!dialog.value || event.target !== dialog.value) return false;
  const rect = dialog.value.getBoundingClientRect();
  return event.clientX < rect.left || event.clientX >= rect.right ||
    event.clientY < rect.top || event.clientY >= rect.bottom;
}

function pressBackdrop(event: PointerEvent) {
  pressedBackdrop = event.isPrimary && event.button === 0 && isBackdrop(event);
}

function clickBackdrop(event: MouseEvent) {
  if (pressedBackdrop && isBackdrop(event)) close();
  pressedBackdrop = false;
}

function trapTab(event: KeyboardEvent) {
  const element = dialog.value;
  if (!element || event.defaultPrevented || event.isComposing || layers.at(-1)?.element !== element) return;
  const controls = [...element.querySelectorAll<HTMLElement>(
    'a[href], button, input, select, textarea, summary, [tabindex], [contenteditable="true"], audio[controls], video[controls]',
  )].filter(control =>
    !control.matches(':disabled') && !control.closest('[inert]') &&
    (control.tabIndex >= 0 || (control.isContentEditable && !control.hasAttribute('tabindex'))) &&
    control.getClientRects().length && getComputedStyle(control).visibility === 'visible',
  );
  const first = controls[0];
  const last = controls.at(-1);
  const boundary = event.shiftKey ? first : last;
  if (first && document.activeElement !== element && document.activeElement !== boundary) return;
  event.preventDefault();
  ((event.shiftKey ? last : first) ?? element).focus();
}

function release() {
  const index = layers.findIndex(layer => layer.element === dialog.value);
  if (index < 0) return;
  const [layer] = layers.splice(index, 1);
  layer.element.close();
  // 父层可能先因路由切换或提交成功卸载，子层关闭时仍需返回最初的入口。
  const child = layers[index];
  if (child) {
    child.trigger = layer.trigger;
    return;
  }
  const parent = layers.at(-1);
  if (!parent) document.body.style.overflow = previousOverflow;
  if (layer.trigger?.isConnected) layer.trigger.focus({ preventScroll: true });
  if (parent && !parent.element.contains(document.activeElement)) parent.element.focus({ preventScroll: true });
}

function synchronize(open: boolean) {
  if (!open) return release();
  const element = dialog.value;
  if (!element || element.open) return;
  const trigger = document.activeElement as HTMLElement | null;
  pressedBackdrop = false;
  element.showModal();
  if (!layers.length) {
    previousOverflow = document.body.style.overflow;
    document.body.style.overflow = 'hidden';
  }
  layers.push({ element, trigger, notices: notices.value });
  element.scrollTop = 0;
  if (content.value) content.value.scrollTop = 0;
}

watch(() => props.open, synchronize, { flush: 'post' });
onMounted(() => synchronize(props.open));
onBeforeUnmount(release);
</script>

<template>
  <Teleport to="body">
    <dialog
      ref="dialog" class="admin-native-dialog" :class="{ nested }" :style="{ width }"
      :aria-label="title || '管理操作'" :aria-describedby="subtitle ? subtitleId : undefined"
      aria-modal="true" :aria-busy="busy"
      @keydown.tab="trapTab" @cancel.self.prevent="close"
      @pointerdown.capture="pressBackdrop" @pointercancel="pressedBackdrop = false"
      @click.self="clickBackdrop"
    >
      <section class="admin-modal-card">
        <header>
          <div class="admin-modal-heading">
            <h2>{{ title || '管理操作' }}</h2>
            <p v-if="subtitle" :id="subtitleId">{{ subtitle }}</p>
          </div>
          <button
            autofocus type="button" class="admin-icon-btn" aria-label="关闭对话框"
            :disabled="busy || !closable" @click="close"
          >
            <AdminIcon name="close" :size="20" />
          </button>
        </header>
        <div ref="notices" class="admin-modal-notices" />
        <div ref="content" class="admin-modal-body" tabindex="0" role="group" aria-label="对话框内容">
          <slot />
        </div>
        <footer v-if="$slots.footer">
          <slot name="footer" />
        </footer>
      </section>
    </dialog>
  </Teleport>
</template>

<style scoped>
.admin-native-dialog {
  --dialog-gap: 16px;
  --dialog-limit: calc(100dvh - 2 * max(var(--dialog-gap), env(safe-area-inset-top), env(safe-area-inset-bottom)));
  max-width: calc(100% - 2 * max(12px, env(safe-area-inset-left), env(safe-area-inset-right)));
  overscroll-behavior: contain;
}

.admin-native-dialog.nested::backdrop { background: rgb(12 24 53 / 30%); }

.admin-modal-heading {
  min-width: 0;
  max-height: 22dvh;
  overflow: auto;
  overscroll-behavior: contain;
}

.admin-modal-heading h2 {
  display: flex;
  gap: 10px;
  font-size: clamp(18px, 2vw, 20px);
  line-height: 1.45;
}

.admin-modal-heading h2::before {
  content: "";
  flex: none;
  width: 4px;
  height: 1em;
  margin-top: .22em;
  border-radius: 2px;
  background: var(--a-violet);
}

.admin-modal-heading p { margin: 5px 0 0 14px; }
.admin-modal-notices { flex: none; min-width: 0; }
.admin-modal-body {
  min-width: 0;
  scroll-padding-block: var(--a-panel-space);
  scrollbar-color: var(--a-control-line) transparent;
}

.admin-modal-body:focus-visible { outline-offset: -3px; }
.admin-modal-card > footer { min-width: 0; }

@media (max-width: 540px) {
  .admin-modal-card > footer > :slotted(button),
  .admin-modal-card > footer > :slotted(a) {
    flex: 1 1 7.5rem;
    min-width: 0;
    min-height: 44px;
  }
}

@media (max-height: 480px) {
  .admin-native-dialog { --dialog-gap: 8px; }
  .admin-modal-heading { max-height: none; overflow: visible; }
  .admin-modal-card > header, .admin-modal-card > footer { padding-block: 10px; }
}
</style>
