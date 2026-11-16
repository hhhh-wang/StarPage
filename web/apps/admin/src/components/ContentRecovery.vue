<script setup lang="ts">
import AdminModal from './AdminModal.vue';
defineProps<{ open: boolean; busy: boolean; error: string; canRetry: boolean; needsInput: boolean; canAbandon: boolean; targetMissing?: boolean; title?: string; target?: string }>();
defineEmits<{ inspect: []; retry: []; edit: []; abandon: [] }>();
</script>

<template>
  <AdminModal :open="open" :title="title || '内容整理核对'" :busy="busy" :closable="false" width="560px">
    <div class="content-recovery" role="status">
      <p v-if="target"><strong>{{ target }}</strong></p>
      <p>{{ error || '原操作结果尚未确认，请先查询原结果。' }}</p>
      <p v-if="canRetry && !targetMissing">暂未查到原结果。你可以主动重试，仍使用原操作标识和原版本。</p>
      <p v-if="canRetry && needsInput && !targetMissing">刷新后原资料已不在本页，请重新填写当初修改的内容。输入不同可能提示冲突。</p>
      <p v-if="canAbandon && !targetMissing">重试已明确拒绝，且查询仍未找到结果。放弃只清除本页恢复标识，不会取消服务器操作；请核对当前记录后再决定下一步。</p>
      <p v-if="targetMissing">已核对原结果和当前记录。结束只清除本页恢复标识，不代表服务器操作被取消或已成功。</p>
    </div>
    <slot />
    <template #footer>
      <button class="admin-secondary" :disabled="busy" @click="$emit('inspect')">{{ busy ? '正在核对…' : '查询原内容操作' }}</button>
      <button v-if="canRetry && !needsInput && !targetMissing" class="admin-primary" :disabled="busy" @click="$emit('retry')">使用原请求重试</button>
      <button v-if="canRetry && !targetMissing" class="admin-secondary" :disabled="busy" @click="$emit('edit')">重新填写原资料</button>
      <button v-if="canAbandon" class="admin-secondary" :disabled="busy" @click="$emit('abandon')">放弃本地恢复</button>
    </template>
  </AdminModal>
</template>

<style scoped>
.content-recovery { padding: 16px; border-radius: 12px; background: var(--a-rose-soft); color: var(--a-ink); font-size: inherit; line-height: 1.8; overflow-wrap: anywhere; }
.content-recovery p { margin: 0; }
.content-recovery p + p { margin-top: 12px; }
</style>
