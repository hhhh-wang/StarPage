<script setup lang="ts">
import { ref, useId, watch } from "vue";
import OrgIcon from "./OrgIcon.vue";
import OrgModal from "./OrgModal.vue";

const props = withDefaults(defineProps<{ open: boolean; busy?: boolean; error?: string }>(), {
  busy: false,
  error: "",
});
const emit = defineEmits<{ close: []; confirm: [] }>();
const warningId = useId();
const errorMessage = ref<HTMLElement | null>(null);

watch(() => props.error, error => {
  if (error && props.open) errorMessage.value?.scrollIntoView({ block: "nearest" });
}, { flush: "post" });
</script>

<template>
  <OrgModal
    :open="open" :busy="busy" width="580px" title="人工结束未知状态？"
    subtitle="高风险 · 仅解除本机写锁" :described-by="warningId" @close="emit('close')"
  >
    <div :id="warningId" class="org-error exit-warning" role="alert">
      <OrgIcon name="clock" :size="22" />
      <div>
        <strong>404 不能证明操作没有写入。</strong>
        <p>回执暂时不可读。请先到当前业务列表或目标记录核对实际结果，避免重复操作。</p>
      </div>
    </div>
    <dl class="exit-effects">
      <dt>本浏览器</dt>
      <dd>确认后，清除当前账号的本次恢复记录并解除写锁。</dd>
      <dt>原操作</dt>
      <dd>系统不会重发或取消原操作。业务数据和服务端回执都会保留。</dd>
    </dl>
    <p v-if="error" ref="errorMessage" class="org-form-error exit-error" role="alert">{{ error }}</p>
    <template #footer>
      <button autofocus type="button" class="org-secondary" :disabled="busy" @click="emit('close')">
        继续核对
      </button>
      <button type="button" class="org-primary exit-confirm" :disabled="busy" @click="emit('confirm')">
        我已核对，结束本地未知状态
      </button>
    </template>
  </OrgModal>
</template>

<style scoped>
.exit-warning {
  display: grid;
  grid-template-columns: auto minmax(0, 1fr);
  align-items: start;
  gap: 12px;
  border-color: var(--org-amber-soft);
  background: var(--org-cream);
  color: var(--org-amber);
}

.exit-warning .org-icon { margin-top: 3px; }
.exit-warning strong { font-size: 16px; }
.exit-warning p { margin: 4px 0 0; color: var(--org-ink); }
.exit-effects {
  display: grid;
  grid-template-columns: max-content minmax(0, 1fr);
  gap: 12px 20px;
  margin: 20px 0 0;
}

.exit-effects dt { color: var(--org-forest); font-weight: 600; }
.exit-effects dd { margin: 0; }
.exit-error { margin: 16px 0 0; }
.exit-confirm { background: var(--org-rose); }
.exit-confirm:enabled:hover { background: color-mix(in srgb, var(--org-rose), black 16%); }

@media (max-width: 480px) {
  .exit-warning { gap: 8px; padding: 12px; }
  .exit-effects { grid-template-columns: minmax(0, 1fr); gap: 3px; margin-top: 16px; }
  .exit-effects dt:not(:first-child) { margin-top: 9px; }
}
</style>
