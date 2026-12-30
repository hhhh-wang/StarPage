<script lang="ts">
import { computed, shallowReactive } from "vue";

interface DialogLayer {
  element: HTMLDialogElement;
  trigger: HTMLElement | null;
  toastHost: HTMLElement | null;
  lastNoticeID: number;
}

const layers = shallowReactive<DialogLayer[]>([]);
let previousOverflow = "";

// 原生模态框会让外部节点失去交互能力，通知随当前可操作的弹窗移动。
export const orgToastTarget = computed(() => layers.at(-1)?.toastHost ?? "body");
export const orgToastStart = computed(() => layers.at(-1)?.lastNoticeID ?? 0);
</script>

<script setup lang="ts">
import { onBeforeUnmount, onMounted, onUpdated, ref, useId, watch } from "vue";
import { useOrgToast } from "../stores/toast";
import OrgIcon from "./OrgIcon.vue";

const props = withDefaults(defineProps<{
  open: boolean;
  title?: string;
  subtitle?: string;
  width?: string;
  busy?: boolean;
  closable?: boolean;
  describedBy?: string;
}>(), { title: "", subtitle: "", width: "620px", busy: false, closable: true });
const emit = defineEmits<{ close: [] }>();

const toast = useOrgToast();
const dialog = ref<HTMLDialogElement | null>(null);
const content = ref<HTMLElement | null>(null);
const toastHost = ref<HTMLElement | null>(null);
const subtitleId = useId();
const description = computed(() => [props.subtitle && subtitleId, props.describedBy].filter(Boolean).join(" ") || undefined);
const nested = computed(() => layers.length > 1 && layers[0].element !== dialog.value);
let pressedBackdrop = false;

function close() {
  if (props.closable && !props.busy && layers.at(-1)?.element === dialog.value) emit("close");
}

function isBackdrop(event: MouseEvent) {
  const element = dialog.value;
  if (!element || event.target !== element) return false;
  const bounds = element.getBoundingClientRect();
  return event.clientX < bounds.left || event.clientX >= bounds.right ||
    event.clientY < bounds.top || event.clientY >= bounds.bottom;
}

function pointerDown(event: PointerEvent) {
  pressedBackdrop = event.isPrimary && event.button === 0 && props.closable && !props.busy && isBackdrop(event);
}

function clickBackdrop(event: MouseEvent) {
  if (pressedBackdrop && isBackdrop(event)) close();
  pressedBackdrop = false;
}

function trapTab(event: KeyboardEvent) {
  const element = dialog.value;
  if (!element || layers.at(-1)?.element !== element || event.defaultPrevented || event.isComposing) return;
  if (event.ctrlKey || event.metaKey || event.altKey) return;
  const active = document.activeElement;
  // 媒体内部控件的键盘事件都指向播放器，交给浏览器逐项移动，离开播放器后再回环。
  if (!event.shiftKey && active?.matches("audio[controls], video[controls]")) return;
  const controls = [...element.querySelectorAll<HTMLElement>(
    "a[href], button, input, select, textarea, summary, [tabindex]:not(.org-media-end), audio[controls], video[controls], [contenteditable]",
  )].filter(control =>
    control.tabIndex >= 0 && !control.matches(":disabled") && !control.closest("[inert]") &&
    control.getClientRects().length && getComputedStyle(control).visibility === "visible",
  );
  const first = controls[0];
  const last = controls.at(-1);
  if (first && active !== element && element.contains(active) && active !== (event.shiftKey ? first : last)) return;
  event.preventDefault();
  ((event.shiftKey ? last : first) ?? element).focus();
}

function returnFromMedia() {
  const first = dialog.value?.querySelector<HTMLButtonElement>(".org-modal-card > header button:enabled");
  (first ?? content.value)?.focus();
}

function release() {
  const index = layers.findIndex(layer => layer.element === dialog.value);
  if (index < 0) return;
  const [layer] = layers.splice(index, 1);
  layer.element.close();

  // 核对成功时父层可能先卸载，最上层关闭后仍要能返回原入口。
  const child = layers[index];
  if (child) {
    child.trigger = layer.trigger;
    return;
  }
  const parent = layers.at(-1);
  if (!parent) document.body.style.overflow = previousOverflow;
  if (layer.trigger?.isConnected) layer.trigger.focus({ preventScroll: true });
  if (document.activeElement === document.body) {
    (parent?.element ?? document.getElementById("org-content"))?.focus({ preventScroll: true });
  }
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
    document.body.style.overflow = "hidden";
  }
  // 打开新表单时，上一项操作的通知留在原界面，当前操作的结果仍能在返回后显示。
  layers.push({
    element, trigger, toastHost: toastHost.value,
    lastNoticeID: toast.items.at(-1)?.id ?? 0,
  });
  if (content.value) content.value.scrollTop = 0;
}

watch(() => props.open, synchronize, { flush: "post" });
onMounted(() => synchronize(props.open));
onUpdated(() => {
  if (!content.value || layers.at(-1)?.element !== dialog.value) return;
  const active = document.activeElement;
  if (active === document.body || active?.matches(":disabled")) content.value.focus({ preventScroll: true });
});
onBeforeUnmount(release);
</script>

<template>
  <Teleport to="body">
    <dialog
      ref="dialog" class="org-native-dialog" :class="{ nested }" :style="{ width }"
      :aria-label="title || '机构操作'" :aria-describedby="description" :aria-busy="busy" aria-modal="true"
      @cancel.self.prevent="close" @keydown.tab="trapTab"
      @pointerdown.capture="pointerDown" @pointercancel="pressedBackdrop = false" @click.self="clickBackdrop"
    >
      <section class="org-modal-card">
        <header>
          <div class="org-modal-heading">
            <h2>{{ title || "机构操作" }}</h2>
            <p v-if="subtitle" :id="subtitleId">{{ subtitle }}</p>
          </div>
          <button
            type="button" aria-label="关闭对话框" :disabled="busy || !closable"
            :title="busy || !closable ? '请先完成当前操作' : '关闭对话框（Esc）'" @click="close"
          >
            <OrgIcon name="close" :size="20" />
          </button>
        </header>
        <div ref="toastHost" class="org-modal-notices" />
        <div ref="content" class="org-modal-body" role="group" aria-label="对话框内容" tabindex="0">
          <slot />
        </div>
        <footer v-if="$slots.footer">
          <slot name="footer" />
        </footer>
      </section>
      <span v-if="!$slots.footer" class="org-media-end" tabindex="0" @focus="returnFromMedia" />
    </dialog>
  </Teleport>
</template>

<style scoped>
.org-native-dialog {
  --dialog-gap: clamp(12px, 2vw, 24px);
  --dialog-height: calc(100dvh - 2 * max(var(--dialog-gap), env(safe-area-inset-top), env(safe-area-inset-bottom)));
  max-width: calc(100% - 2 * max(var(--dialog-gap), env(safe-area-inset-left), env(safe-area-inset-right)));
  overscroll-behavior: contain;
}

.org-native-dialog.nested::backdrop { background: rgb(10 36 33 / 26%); }
.org-modal-card > header {
  background: color-mix(in srgb, var(--org-green-soft) 35%, var(--org-surface));
}

.org-modal-card > header button {
  border: 1px solid var(--org-line);
  background: var(--org-surface);
  color: var(--org-forest);
}

.org-modal-heading { overscroll-behavior: contain; }
.org-modal-heading h2 { color: var(--org-forest); text-wrap: pretty; }
.org-modal-heading p { margin: 4px 0 0; }
.org-modal-notices { flex: none; min-width: 0; }
.org-modal-body { scrollbar-color: var(--org-control-line) transparent; }
.org-modal-body:focus-visible { outline-offset: -3px; }
.org-media-end { display: none; }
.org-modal-card:has(audio[controls], video[controls]) + .org-media-end {
  display: block;
  position: absolute;
  inset: 0 auto auto 0;
}

.org-modal-card > footer {
  max-height: 34dvh;
  overflow: auto;
  overscroll-behavior: contain;
  scroll-padding: 8px;
}

@media (max-width: 520px) {
  .org-modal-card > header button { width: 44px; height: 44px; }
  .org-modal-card > footer > :slotted(button) { flex: 1 0 auto; min-height: 44px; }
}

@media (max-height: 480px) {
  .org-native-dialog { --dialog-gap: 8px; }
  .org-modal-card > header > .org-modal-heading,
  .org-modal-card > footer { max-height: none; overflow: visible; }
}
</style>
