<script setup lang="ts">
import AppModal from "./AppModal.vue";

defineProps<{ open: boolean; busy: boolean; canRetry: boolean; error: string }>();
defineEmits<{ inspect: []; retry: [] }>();
</script>

<template>
  <AppModal
    :open="open"
    title="发布操作核对"
    :closable="false"
    :busy="busy"
    :notice-error="!!error && !busy && !canRetry"
    width="560px"
  >
    <template #notice>
      <div class="publication-recovery">
        <p v-if="busy">正在查询原发布操作的结果…</p>
        <p v-else>{{ error || '发布操作结果尚未确认，请查询原操作。当前不会重复提交。' }}</p>
        <p v-if="canRetry && !busy" class="recovery-hint">重试会沿用原作品、原操作标识和提交时的版本。</p>
      </div>
    </template>
    <template #footer>
      <button
        type="button"
        class="publication-action"
        :class="canRetry ? 'secondary-button' : 'primary-button'"
        :disabled="busy"
        @click="$emit('inspect')"
      >
        {{ busy ? '正在核对…' : '查询原操作' }}
      </button>
      <button v-if="canRetry" type="button" class="publication-action primary-button" :disabled="busy" @click="$emit('retry')">
        使用原请求重试
      </button>
    </template>
  </AppModal>
</template>

<style scoped>
.publication-recovery { align-self: center; }
.publication-recovery p { margin: 0; }
.publication-recovery .recovery-hint { margin-top: 10px; font-size: var(--text-sm); color: var(--muted-strong); }
.publication-action:disabled { opacity: .75; cursor: wait; }

@media (max-width: 540px) {
  .publication-action { flex: 1 1 120px; padding: 8px 10px; }
}
</style>
