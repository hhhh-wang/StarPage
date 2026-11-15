<script setup lang="ts">
import AppModal from './AppModal.vue';
defineProps<{ open: boolean; busy: boolean; error: string; canRetry?: boolean; hasOriginalBody?: boolean; canAbandon?: boolean; retryBusy?: boolean; retryLabel?: string }>();
defineEmits<{ inspect: []; retry: []; edit: []; abandon: [] }>();
</script>

<template>
  <AppModal :open="open" title="内容操作核对" :closable="false" width="560px">
    <div class="content-recovery" role="status">
      <p>{{ error || '内容操作结果尚未确认，请查询原请求。本页不会自动重新提交。' }}</p>
      <p v-if="canRetry">暂未查到原结果。你可以主动重试原请求，仍使用原操作标识和原版本。</p>
      <p v-if="canRetry && !hasOriginalBody">刷新后原输入已不在本页，请重新填写原资料。输入与已完成的原请求不同时会提示冲突。</p>
      <p v-if="canAbandon">重试提示版本或输入冲突，且查询仍未找到结果。放弃只清除本页恢复标识，不会取消服务器上的操作；请核对当前内容后再决定下一步。</p>
    </div>
    <slot />
    <template #footer>
      <button class="secondary-button" :disabled="busy || retryBusy" @click="$emit('inspect')">{{ busy && !retryBusy ? '正在核对…' : '查询原内容操作' }}</button>
      <button v-if="canRetry && hasOriginalBody || retryBusy" class="primary-button" :disabled="busy || retryBusy" @click="$emit('retry')">{{ retryBusy ? '正在提交原请求…' : retryLabel || '使用原请求重试' }}</button>
      <button v-if="canRetry" class="secondary-button" :disabled="busy || retryBusy" @click="$emit('edit')">重新填写原输入</button>
      <button v-if="canAbandon" class="ghost-button" :disabled="busy || retryBusy" @click="$emit('abandon')">放弃本地恢复</button>
    </template>
  </AppModal>
</template>

<style scoped>
.content-recovery { padding: 16px; border-radius: var(--radius-md); background: var(--rose-soft); color: var(--ink); font-size: var(--text-sm); line-height: 1.8; overflow-wrap: anywhere; }
.content-recovery p { margin: 0; }
.content-recovery p + p { margin-top: 12px; }
</style>
