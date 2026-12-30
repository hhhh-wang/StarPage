<script setup lang="ts">
import { ref, watch } from "vue";
import { formatApiError } from "@starpage/api-client";
import AppIcon from "../../components/AppIcon.vue";
import AppModal from "../../components/AppModal.vue";
import { api } from "../../lib/api";
import { useToastStore } from "../../stores/toast";
import type { PersonalVoice, VoiceLibrary } from "../../types";

const props = defineProps<{
  library: VoiceLibrary;
  disabled: boolean;
  refreshing: boolean;
  recentId: string;
  error: string;
}>();
const emit = defineEmits<{ refresh: []; revoked: [id: string] }>();
const toast = useToastStore();
const selected = ref<PersonalVoice>();
const saving = defineModel<boolean>("saving", { required: true });
const failure = ref("");
const dateFormat = new Intl.DateTimeFormat("zh-CN", { year: "numeric", month: "short", day: "numeric" });

function closeDialog() {
  if (saving.value) return;
  selected.value = undefined;
  failure.value = "";
}

async function revoke() {
  const voice = selected.value;
  if (!voice || saving.value || props.disabled) return;
  saving.value = true;
  failure.value = "";
  try {
    await api.delete("/api/v1/voice-clones/" + encodeURIComponent(voice.id));
    if (voice !== selected.value) return;
    selected.value = undefined;
    toast.success("已撤销授权，个人音色已停用");
    emit("revoked", voice.id);
  } catch (error) {
    if (voice === selected.value) failure.value = formatApiError(error);
  } finally {
    saving.value = false;
  }
}

watch(() => props.library.items, (items) => {
  if (!items.some(item => item.id === selected.value?.id)) closeDialog();
});
</script>

<template>
  <section class="personal-voices" aria-labelledby="personal-voices-heading">
    <div class="tool-history-head">
      <h3 id="personal-voices-heading">我的音色</h3>
      <button type="button" class="ghost-button small" :disabled="refreshing || saving" @click="emit('refresh')">
        <AppIcon name="refresh" :size="15" :class="{ spin: refreshing }" /> 刷新音色
      </button>
    </div>
    <p v-if="error" role="alert" class="tool-feedback error">{{ error }}</p>
    <ul v-if="library.items.length">
      <li v-for="item in library.items" :key="item.id" :class="{ recent: item.id === recentId }">
        <div class="voice-name">
          <span class="icon"><AppIcon name="mic" :size="19" /></span>
          <div>
            <strong>{{ item.name }}</strong>
            <p>{{ dateFormat.format(new Date(item.consentedAt)) }} 授权 · {{ item.agreementVersion }}</p>
          </div>
        </div>
        <div class="voice-actions">
          <RouterLink v-if="item.available" :to="{ path: '/tools/tts', query: { voice: item.id } }" class="text-button">
            使用音色 <AppIcon name="chevron-right" :size="15" />
          </RouterLink>
          <span v-else>当前不可用</span>
          <button class="text-button revoke" :disabled="disabled || saving || refreshing" @click="selected = item">撤销授权</button>
        </div>
      </li>
    </ul>
    <p v-else-if="!error" class="empty">创建完成后，可在这里选择音色为故事配旁白。</p>

    <AppModal :open="!!selected" title="撤销声音授权" width="440px" @close="closeDialog">
      <p class="notice">确认停用「{{ selected?.name }}」并请求服务商删除这个音色？已合成的旁白仍可播放。再次创建时需要重新授权并录音。</p>
      <p v-if="failure" class="tool-feedback error" role="alert">{{ failure }}</p>
      <template #footer>
        <button type="button" class="secondary-button" :disabled="saving" @click="closeDialog">取消</button>
        <button type="button" class="primary-button danger" :disabled="saving || disabled" @click="revoke">
          {{ saving ? "正在撤销…" : "确认撤销" }}
        </button>
      </template>
    </AppModal>
  </section>
</template>

<style scoped>
.personal-voices { display: grid; min-width: 0; gap: 12px; }
.tool-history-head { display: flex; justify-content: space-between; gap: 8px; align-items: center; flex-wrap: wrap; }
h3, p, ul { margin: 0; }
h3 { font-size: 19px; }
ul { display: grid; gap: 9px; padding: 0; list-style: none; }
li {
  display: grid;
  gap: 5px;
  padding: 14px 14px 6px;
  border: 1px solid var(--line);
  border-radius: var(--radius-md);
}
.recent { border-color: var(--violet); background: var(--violet-mist); }
.voice-name { display: flex; align-items: center; gap: 10px; overflow-wrap: anywhere; }
.voice-name strong { font-size: var(--text-md); }
.voice-name p { color: var(--muted-strong); margin-top: 4px; font-size: var(--text-xs); }
.icon {
  flex: none;
  width: 38px;
  height: 38px;
  display: grid;
  place-items: center;
  background: var(--violet-soft);
  color: var(--violet-strong);
  border-radius: 50%;
}
.voice-actions { display: flex; align-items: center; gap: 8px; justify-content: space-between; flex-wrap: wrap; }
.voice-actions .text-button { min-height: 38px; color: var(--violet-strong); }
.voice-actions .revoke { color: var(--error-ink); }
.danger { background: var(--error-ink); }
.notice, .empty, .voice-actions { font-size: var(--text-sm); line-height: 1.7; color: var(--muted-strong); overflow-wrap: anywhere; }
.empty { padding: 18px 12px; text-align: center; background: var(--sp-canvas); border-radius: var(--radius-sm); }
</style>
