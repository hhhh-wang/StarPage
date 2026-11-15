<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref, watch } from "vue";
const props = defineProps<{ open: boolean; title: string; busy?: boolean; wide?: boolean }>();
const emit = defineEmits<{ close: [] }>();
const dialog = ref<HTMLDialogElement | null>(null);
let previousFocus: HTMLElement | null = null;
let previousOverflow = "";
let locked = false;
function release() {
  if (!locked) return;
  document.body.style.overflow = previousOverflow; locked = false;
  if (previousFocus?.isConnected) previousFocus.focus();
}
function synchronize(open: boolean) {
  if (!dialog.value) return;
  if (open) { if (dialog.value.open) return; previousFocus = document.activeElement as HTMLElement; previousOverflow = document.body.style.overflow; document.body.style.overflow = "hidden"; locked = true; dialog.value.showModal(); }
  else { dialog.value.close(); release(); }
}
watch(() => props.open, synchronize, { flush: "post" });
onMounted(() => synchronize(props.open));
onBeforeUnmount(release);
</script>
<template><dialog ref="dialog" class="site-dialog" :class="{ 'site-dialog-wide': wide }" :aria-label="title" :aria-busy="busy" @cancel.prevent="!busy && emit('close')" @click="($event.target === dialog) && !busy && emit('close')"><div class="site-dialog-inner"><header><h2>{{ title }}</h2><button type="button" autofocus :disabled="busy" aria-label="关闭对话框" @click="emit('close')">✕</button></header><slot /></div></dialog></template>
