<script setup lang="ts">
import AdminIcon from './AdminIcon.vue';
import AdminModal from './AdminModal.vue';

defineProps<{
  open: boolean;
  busy: boolean;
  error: string;
  canRetry: boolean;
  needsInput: boolean;
  canAbandon: boolean;
  targetMissing?: boolean;
  title?: string;
  target?: string;
}>();
defineEmits<{ inspect: []; retry: []; edit: []; abandon: [] }>();
</script>

<template>
  <AdminModal :open="open" :title="title || '内容整理核对'" :busy="busy" :closable="false" width="600px">
    <div class="content-recovery">
      <strong v-if="target">{{ target }}</strong>
      <div class="recovery-status" role="status" :aria-busy="busy">
        <AdminIcon name="clock" />
        <p>{{ busy ? '正在读取操作结果…' : error || '原操作结果尚未确认，请先查询原结果。' }}</p>
      </div>
      <p v-if="targetMissing">已核对原结果和当前记录。结束恢复只会清除本页标识，服务器操作仍以实际处理结果为准。</p>
      <template v-else-if="canRetry">
        <p v-if="needsInput">刷新后需要重新填写当初修改的内容。重试沿用原操作标识和版本，输入不同可能提示冲突。</p>
        <p v-else>重试会沿用原操作标识和原版本。请先核对目标和上次提交的内容。</p>
        <p v-if="canAbandon" class="recovery-warning">重试已被拒绝，再次查询仍未找到结果。放弃本地恢复只清除本页标识，服务器操作仍会保留。请核对当前记录后再决定下一步。</p>
      </template>
    </div>
    <slot />
    <template #footer>
      <button :class="canRetry ? 'admin-secondary' : 'admin-primary'" :disabled="busy" @click="$emit('inspect')">
        <AdminIcon name="refresh" :size="16" />{{ busy ? '正在核对…' : '查询原内容操作' }}
      </button>
      <button v-if="canRetry && !targetMissing" :class="needsInput ? 'admin-primary' : 'admin-secondary'" :disabled="busy" @click="$emit('edit')">重新填写原资料</button>
      <button v-if="canRetry && !needsInput && !targetMissing" class="admin-primary" :disabled="busy" @click="$emit('retry')">使用原请求重试</button>
      <button v-if="canAbandon" class="admin-secondary danger" :disabled="busy" @click="$emit('abandon')">放弃本地恢复</button>
    </template>
  </AdminModal>
</template>

<style scoped>
.content-recovery {
  display: grid;
  gap: 14px;
  min-width: 0;
  color: var(--a-body);
  line-height: 1.8;
  overflow-wrap: anywhere;
}
.content-recovery strong { color: var(--a-ink); font-size: 16px; }
.content-recovery p { margin: 0; }
.recovery-status {
  display: flex;
  align-items: flex-start;
  gap: 10px;
  padding: 14px 16px;
  border-radius: var(--a-control-radius);
  background: var(--a-amber-soft);
  color: var(--a-amber);
}
.recovery-status svg { flex: none; margin-top: 3px; }
.recovery-warning { color: var(--a-rose); }
</style>
