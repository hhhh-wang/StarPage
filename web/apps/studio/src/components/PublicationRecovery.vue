<script setup lang="ts">
import AppModal from './AppModal.vue';
defineProps<{ open: boolean; busy: boolean; canRetry: boolean; error: string }>();
defineEmits<{ inspect: []; retry: [] }>();
</script>

<template>
  <AppModal :open="open" title="发布操作核对" :closable="false" width="560px">
    <div class="publication-recovery" role="status"><p>{{ error || '发布操作结果尚未确认，请查询原操作。当前不会重复提交。' }}</p></div>
    <template #footer><button class="secondary-button" :disabled="busy" @click="$emit('inspect')">{{ busy ? '正在核对…' : '查询原操作' }}</button><button v-if="canRetry" class="ghost-button" :disabled="busy" @click="$emit('retry')">使用原请求重试</button></template>
  </AppModal>
</template>

<style scoped>
.publication-recovery { padding: 16px; border-radius: var(--radius-md); background: var(--rose-soft); color: var(--ink); font-size: var(--text-sm); line-height: 1.8; overflow-wrap: anywhere; }
.publication-recovery p { margin: 0; }
</style>
