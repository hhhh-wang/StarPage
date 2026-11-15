<script lang="ts">
let openCount = 0;
let previousOverflow = '';
</script>
<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref, watch } from 'vue';
import AdminIcon from './AdminIcon.vue';
const props = withDefaults(defineProps<{ open: boolean; title?: string; subtitle?: string; width?: string; busy?: boolean; closable?: boolean }>(), { title: '', subtitle: '', width: '640px', busy: false, closable: true });
const emit = defineEmits<{ close: [] }>();
const dialog = ref<HTMLDialogElement | null>(null);
let locked = false, previousFocus: HTMLElement | null = null;
function close() { if (!props.busy && props.closable) emit('close'); }
function trapTab(event: KeyboardEvent) {
  const element = dialog.value;
  if (!element) return;
  const controls = [...element.querySelectorAll<HTMLElement>('a[href], button, input, select, textarea, [tabindex]')].filter(control => !control.matches(':disabled') && control.tabIndex >= 0 && control.getClientRects().length);
  const first = controls[0], last = controls[controls.length - 1];
  if (!first) { event.preventDefault(); element.focus(); }
  else if (event.shiftKey && (document.activeElement === first || document.activeElement === element)) { event.preventDefault(); last.focus(); }
  else if (!event.shiftKey && document.activeElement === last) { event.preventDefault(); first.focus(); }
}
function release() { if (!locked) return; locked = false; openCount--; if (!openCount) document.body.style.overflow = previousOverflow; if (previousFocus?.isConnected) previousFocus.focus(); }
function synchronize(open: boolean) {
  if (!dialog.value) return;
  if (open) { if (dialog.value.open) return; previousFocus = document.activeElement as HTMLElement; if (!openCount++) { previousOverflow = document.body.style.overflow; document.body.style.overflow = 'hidden'; } locked = true; dialog.value.showModal(); }
  else { dialog.value.close(); release(); }
}
watch(() => props.open, synchronize, { flush: 'post' });
onMounted(() => synchronize(props.open));
onBeforeUnmount(release);
</script>
<template><Teleport to="body"><dialog ref="dialog" tabindex="-1" class="admin-native-dialog" :style="{ width }" :aria-label="title || '管理操作'" :aria-busy="busy" @keydown.tab="trapTab" @cancel.prevent="close" @click="($event.target === dialog) && close()"><section class="admin-modal-card"><header><div><p v-if="subtitle">{{ subtitle }}</p><h2>{{ title }}</h2></div><button autofocus type="button" class="admin-icon-btn" aria-label="关闭对话框" :disabled="busy || !closable" @click="close"><AdminIcon name="close" :size="20" /></button></header><div class="admin-modal-body"><slot /></div><footer v-if="$slots.footer"><slot name="footer" /></footer></section></dialog></Teleport></template>
