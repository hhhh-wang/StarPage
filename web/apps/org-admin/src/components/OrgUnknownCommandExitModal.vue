<script setup lang="ts">
import OrgModal from "./OrgModal.vue";

withDefaults(defineProps<{ open: boolean; busy?: boolean; error?: string }>(), {
  busy: false,
  error: "",
});
const emit = defineEmits<{ close: []; confirm: [] }>();
</script>

<template>
  <OrgModal :open="open" title="人工结束未知状态？" subtitle="高风险 · 仅解除本机写锁" width="580px" :busy="busy" @close="emit('close')">
    <div class="org-error" role="alert">
      <strong>404 不能证明操作没有写入。</strong>
      <p>回执暂时不可读，不代表业务变更未执行。请先到当前业务列表或目标记录核对实际结果。</p>
    </div>
    <p>本流程不会自动重发或取消原操作，也不会删除服务端回执。</p>
    <p>确认后仅清除当前账号在本浏览器中的恢复元数据并解除写锁；业务数据和服务端记录保持原样。</p>
    <p v-if="error" class="org-form-error" role="alert">{{ error }}</p>
    <template #footer>
      <button type="button" class="org-secondary" :disabled="busy" @click="emit('close')">继续核对</button>
      <button type="button" class="org-primary" :disabled="busy" @click="emit('confirm')">我已核对，结束本地未知状态</button>
    </template>
  </OrgModal>
</template>
