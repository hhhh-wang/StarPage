<script setup lang="ts">
import { computed, useId } from "vue";

import AppModal from "./AppModal.vue";

const props = defineProps<{
  open: boolean;
  busy: boolean;
  error: string;
  canRetry?: boolean;
  hasOriginalBody?: boolean;
  canAbandon?: boolean;
  retryBusy?: boolean;
  retryLabel?: string;
}>();
defineEmits<{ inspect: []; retry: []; edit: []; abandon: [] }>();

const abandonNote = useId();
const working = computed(() => props.busy || !!props.retryBusy);
const message = computed(() => {
  if (props.retryBusy) return "正在提交原请求，请稍候。";
  if (props.busy) return "正在查询原内容操作的结果…";
  if (props.error) return props.error;
  if (props.canRetry) return "暂未查到原结果。你可以继续查询，或主动重试原请求。";
  return "内容操作结果尚未确认，请查询原请求。本页不会自动重新提交。";
});
</script>

<template>
  <AppModal
    :open="open"
    title="内容操作核对"
    :closable="false"
    :busy="working"
    :notice-error="!working && (canAbandon || (!!error && !canRetry))"
    width="560px"
  >
    <template #notice>
      <div class="content-recovery">
        <p>{{ message }}</p>
        <p v-if="canRetry && !working" class="recovery-hint">
          <template v-if="hasOriginalBody">重试会沿用原操作标识、原版本和原输入。</template>
          <template v-else>刷新后原输入已不在本页，请重新填写原资料。重试会沿用原操作标识和原版本，输入与已完成的原请求不同时会提示冲突。</template>
        </p>
        <p v-if="canAbandon" :id="abandonNote" class="recovery-conflict">
          重试时发生版本或输入冲突。放弃本地恢复只清除本页的恢复标识，服务器上的操作仍可能完成。请先核对当前内容。
        </p>
      </div>
    </template>
    <div v-if="$slots.default" class="recovery-context"><slot /></div>
    <template #footer>
      <div class="recovery-actions" :class="{ 'has-conflict': canAbandon }">
        <button
          type="button"
          :class="canRetry || retryBusy ? 'secondary-button' : 'primary-button'"
          :disabled="working"
          @click="$emit('inspect')"
        >
          {{ busy && !retryBusy ? '正在核对…' : '查询原内容操作' }}
        </button>
        <button
          v-if="(canRetry && hasOriginalBody) || retryBusy"
          type="button"
          class="primary-button"
          :disabled="working"
          @click="$emit('retry')"
        >
          {{ retryBusy ? '正在提交原请求…' : retryLabel || '使用原请求重试' }}
        </button>
        <button
          v-if="canRetry"
          type="button"
          :class="hasOriginalBody ? 'ghost-button' : 'primary-button'"
          :disabled="working"
          @click="$emit('edit')"
        >
          重新填写原输入
        </button>
        <button
          v-if="canAbandon"
          type="button"
          class="ghost-button abandon-recovery"
          :aria-describedby="abandonNote"
          :disabled="working"
          @click="$emit('abandon')"
        >
          放弃本地恢复
        </button>
      </div>
    </template>
  </AppModal>
</template>

<style scoped>
.content-recovery { align-self: center; }
.content-recovery p { margin: 0; }
.content-recovery p + p { margin-top: 10px; font-size: var(--text-sm); }
.recovery-hint { color: var(--muted-strong); }
.recovery-conflict { padding-top: 10px; border-top: 1px solid var(--line); color: var(--rose); }
.recovery-context:not(:empty) { margin-top: 16px; }

.recovery-actions {
  width: 100%;
  display: flex;
  flex-wrap: wrap;
  justify-content: flex-end;
  gap: 8px;
}

.recovery-actions button {
  min-width: 0;
  min-height: var(--control-height);
  padding-block: 8px;
  font-size: var(--text-sm);
}

.recovery-actions button:disabled { opacity: .75; cursor: wait; }
.abandon-recovery { color: var(--rose); }
.abandon-recovery:hover { color: var(--rose); background: var(--rose-soft); }
.recovery-actions.has-conflict { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); }
.recovery-actions button:last-child:nth-child(odd) { grid-column: 1 / -1; }

@media (max-width: 540px) {
  .recovery-actions { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); }
  .recovery-actions button { padding-inline: 10px; }
}
</style>
