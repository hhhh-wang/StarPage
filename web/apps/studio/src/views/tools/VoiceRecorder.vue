<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onDeactivated, onMounted, ref, useId, watch } from "vue";
import { useRoute } from "vue-router";

import AppIcon from "../../components/AppIcon.vue";
import AppModal from "../../components/AppModal.vue";
import { TOKEN_KEY } from "../../lib/api";
import { useSessionStore } from "../../stores/session";
import ToolArtwork from "./ToolArtwork.vue";
import { MAX_RECORD_SECONDS, MIN_RECORD_SECONDS, useVoiceRecording } from "./useVoiceRecording";

const props = defineProps<{
  disabled: boolean;
  policy: { enabled: boolean; reason?: string; agreementVersion: string; agreementText: string };
  cost?: number;
  estimating: boolean;
  canSubmit: boolean;
}>();
const emit = defineEmits<{
  recordingStarted: [];
  submit: [value: { file: File; voiceName: string }];
}>();

const id = useId();
const route = useRoute();
const session = useSessionStore();
const { phase, elapsed, volume, clip, error, start, stop, togglePause, clear } = useVoiceRecording();
const player = ref<HTMLAudioElement>();
const actions = ref<HTMLDivElement>();
const recordButton = ref<HTMLButtonElement>();
const agreed = ref(false);
const voiceName = ref("");
const quotedCost = ref<number>();

const unavailable = computed(() => {
  if (!props.policy.enabled) return props.policy.reason?.trim() || "当前尚未接入语音克隆服务。";
  if (!props.policy.agreementVersion?.trim() || !props.policy.agreementText?.trim()) {
    return "录音授权条款暂时无法加载，请刷新后重试。";
  }
  return "";
});
const canRecord = computed(() => !unavailable.value && !props.disabled && session.signedIn && !!session.user?.id);
const active = computed(() => phase.value === "recording" || phase.value === "paused");
const clock = computed(() => "00:" + String(Math.floor(elapsed.value)).padStart(2, "0"));
const controls = {
  idle: { status: "等待录音", icon: "mic", action: "开始录音" },
  requesting: { status: "正在请求麦克风权限", icon: "close", action: "取消请求" },
  recording: { status: "录音中", icon: "square", action: "停止录音" },
  paused: { status: "已暂停", icon: "square", action: "停止录音" },
  processing: { status: "正在处理录音", icon: "close", action: "取消处理" },
  ready: { status: "试听录音", icon: "refresh", action: "重新录音" },
};
const hasCost = computed(() => props.cost !== undefined && Number.isSafeInteger(props.cost) && props.cost >= 0);
const readyToSubmit = computed(() => canRecord.value && agreed.value && !!clip.value &&
  voiceName.value.trim().length > 0 && voiceName.value.length <= 24 &&
  !props.estimating && hasCost.value && props.canSubmit);

function handleRecording() {
  if (!canRecord.value || !agreed.value) return;
  if (active.value) stop();
  else if (phase.value === "requesting" || phase.value === "processing") clear();
  else void start();
}

function playbackFailed(event: Event) {
  if (!clip.value || event.target !== player.value) return;
  clear();
  error.value = "无法试听这段录音，请重新录音。";
}

function review() {
  if (!readyToSubmit.value) return;
  player.value?.pause();
  quotedCost.value = props.cost;
}

function submit() {
  if (!readyToSubmit.value || !clip.value || quotedCost.value !== props.cost) return;
  quotedCost.value = undefined;
  emit("submit", { file: clip.value.file, voiceName: voiceName.value.trim() });
}

function reset() {
  agreed.value = false;
  voiceName.value = "";
  quotedCost.value = undefined;
}

function onStorage(event: StorageEvent) {
  if (event.key === TOKEN_KEY || event.key === null) reset();
}

watch([
  () => route.fullPath, () => session.generation, () => session.user?.id, () => session.signedIn,
  () => props.policy.enabled, () => props.policy.agreementVersion, () => props.policy.agreementText,
], reset, { flush: "sync" });
watch(agreed, (checked) => { if (!checked) clear(); }, { flush: "sync" });
watch(phase, (current, previous) => {
  if (current === "recording" && previous === "requesting") emit("recordingStarted");
  if (active.value || !actions.value?.contains(document.activeElement)) return;
  if (current === "ready") void nextTick(() => player.value?.focus());
  else recordButton.value?.focus({ preventScroll: true });
});
watch(() => props.disabled, (disabled) => {
  if (!disabled) return;
  player.value?.pause();
  if (!clip.value) clear();
}, { flush: "sync" });
watch(clip, () => {
  if (!player.value) return;
  player.value.pause();
  player.value.removeAttribute("src");
  player.value.load();
}, { flush: "sync" });
watch([readyToSubmit, () => props.cost], () => { quotedCost.value = undefined; }, { flush: "sync" });
onMounted(() => {
  window.addEventListener("pagehide", reset);
  window.addEventListener("storage", onStorage);
});
onDeactivated(reset);
onBeforeUnmount(() => {
  window.removeEventListener("pagehide", reset);
  window.removeEventListener("storage", onStorage);
  clear();
});
defineExpose({ reset });
</script>

<template>
  <section class="generator-panel" :aria-labelledby="id + '-title'">
    <div v-if="unavailable" class="unavailable">
      <ToolArtwork class="cover" tool-key="voice-clone"><AppIcon name="mic" :size="32" /></ToolArtwork>
      <h3 :id="id + '-title'">语音克隆暂未开放</h3>
      <p role="status">{{ unavailable }}</p>
      <p>创建专属音色需要本人录音和授权。</p>
      <RouterLink to="/tools/tts" class="primary-button">使用语音合成 <AppIcon name="chevron-right" :size="16" /></RouterLink>
    </div>

    <form v-else class="voice-form" @submit.prevent="review">
      <header class="voice-heading">
        <div>
          <h3 :id="id + '-title'">录制我的声音</h3>
          <p>录音仅在确认提交后上传，用于创建你的专属旁白音色。</p>
        </div>
        <ToolArtwork class="cover" tool-key="voice-clone"><AppIcon name="mic" :size="26" /></ToolArtwork>
      </header>

      <div class="authorization">
        <h4 :id="id + '-agreement'">
          <AppIcon name="shield" :size="17" /> 录音授权条款
          <small>版本 {{ policy.agreementVersion }}</small>
        </h4>
        <p class="agreement" tabindex="0" role="region" :aria-labelledby="id + '-agreement'">{{ policy.agreementText }}</p>
        <label class="consent">
          <input v-model="agreed" type="checkbox" :disabled="!canRecord" required autocomplete="off" />
          <span>我已阅读并同意上述条款，确认由本人朗读。</span>
        </label>
      </div>

      <div class="recording">
        <p :id="id + '-instructions'">请在安静处自然朗读，至少 {{ MIN_RECORD_SECONDS }} 秒，满 {{ MAX_RECORD_SECONDS }} 秒自动停止。</p>
        <blockquote>雨停了，我沿着石阶走进小院。一只蜗牛正慢慢爬过树叶，背着一座会发光的小房子。</blockquote>
        <div class="reading">
          <strong role="status" :class="{ live: phase === 'recording' }">{{ controls[phase].status }}</strong>
          <span role="timer" :aria-label="'已录制 ' + Math.floor(elapsed) + ' 秒'">{{ clock }} / 00:{{ MAX_RECORD_SECONDS }}</span>
        </div>
        <audio
          v-if="clip" :key="clip.url" ref="player" :src="clip.url" controls preload="metadata"
          aria-label="试听本人录音" @error="playbackFailed"
        />
        <div v-else class="meter" role="meter" aria-label="麦克风音量" aria-valuemin="0" aria-valuemax="100" :aria-valuenow="volume">
          <span :style="{ width: volume + '%' }" />
        </div>
        <div ref="actions" class="actions">
          <button
            ref="recordButton" type="button" :class="[clip ? 'secondary-button' : 'primary-button', { stop: active }]"
            :disabled="!agreed || !canRecord" :aria-describedby="id + '-instructions'" @click="handleRecording"
          >
            <AppIcon :name="controls[phase].icon" :size="18" /> {{ controls[phase].action }}
          </button>
          <button v-if="active" type="button" class="secondary-button" :disabled="disabled" @click="togglePause">
            <AppIcon :name="phase === 'paused' ? 'play' : 'pause'" :size="18" />
            {{ phase === "paused" ? "继续录音" : "暂停录音" }}
          </button>
        </div>
        <p v-if="error" class="error" role="alert">{{ error }}</p>
      </div>

      <label class="field">
        <span>音色名称 <small aria-hidden="true">{{ voiceName.length }} / 24</small></span>
        <input
          v-model="voiceName" type="text" maxlength="24" autocomplete="off" required :disabled="disabled"
          placeholder="例如，睡前故事" aria-label="音色名称" :aria-describedby="id + '-name-limit'"
        />
      </label>
      <span :id="id + '-name-limit'" hidden>最多 24 个字符</span>
      <button type="submit" class="primary-button submit" :disabled="!readyToSubmit">
        <AppIcon name="sparkles" :size="18" /> 创建音色
        <span>{{ estimating ? "正在预估…" : hasCost ? `${cost} 积分` : "积分暂不可用" }}</span>
      </button>
    </form>

    <AppModal :open="quotedCost !== undefined" title="确认创建音色" width="440px" @close="quotedCost = undefined">
      <p class="quote">将上传这段本人录音，创建音色「{{ voiceName.trim() }}」。本次预扣 <strong>{{ quotedCost }} 积分</strong>，任务失败或取消后退回。</p>
      <template #footer>
        <button type="button" class="secondary-button" @click="quotedCost = undefined">取消</button>
        <button type="button" class="primary-button" :disabled="!readyToSubmit || quotedCost !== cost" @click="submit">确认提交</button>
      </template>
    </AppModal>
  </section>
</template>

<style scoped>
.generator-panel {
  container-type: inline-size;
  min-width: 0;
  overflow-wrap: anywhere;
  font-size: var(--text-sm);
  line-height: 1.65;
}
.generator-panel :is(h3, h4, p, blockquote), .quote { margin: 0; }
.generator-panel h3 { font-weight: 600; font-size: 19px; line-height: 1.5; color: var(--ink); }
.generator-panel p, small { color: var(--muted-strong); }
small { font-size: var(--text-xs); font-weight: 400; }
.cover { width: min(100%, 320px); aspect-ratio: 3 / 2; border-radius: var(--radius-md); }
.unavailable, .voice-form, .authorization, .recording, .field {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  min-width: 0;
  gap: 10px;
}
.unavailable { justify-items: center; gap: 14px; text-align: center; }
.unavailable p { max-width: 25em; text-wrap: pretty; }
.voice-form { gap: 16px; }
.voice-heading, h4, .consent, .reading, .actions { display: flex; align-items: center; gap: 8px; }
.voice-heading { justify-content: space-between; gap: 14px; }
.voice-heading p { margin-top: 4px; }
.voice-heading .cover { flex: 0 0 clamp(84px, 25%, 134px); border-radius: var(--radius-sm); }
h4, .reading, .actions { flex-wrap: wrap; }
h4 { color: var(--ink); font-size: var(--text-sm); }
h4 svg, .quote strong { color: var(--violet-strong); }
h4 small { margin-left: auto; }
.agreement {
  max-height: clamp(92px, 20dvh, 164px);
  overflow: auto;
  white-space: pre-wrap;
  padding: 10px 12px;
  border-radius: var(--radius-sm);
  border: 1px solid var(--line);
  background: var(--surface-soft);
}
.consent { align-items: flex-start; color: var(--ink-soft); cursor: pointer; }
.consent input { flex: none; width: 18px; height: 18px; margin: 3px 0; accent-color: var(--violet); }
.recording { padding-block: 16px; border-block: 1px solid var(--line); }
blockquote { padding: 12px 14px; border-radius: var(--radius-sm); color: var(--ink); background: var(--violet-mist); font-size: var(--text-md); line-height: 1.8; }
.reading { justify-content: space-between; color: var(--muted-strong); }
.live, .generator-panel .error { color: var(--rose); }
.meter { height: 8px; overflow: hidden; border-radius: 8px; background: var(--violet-soft); }
.meter span { display: block; height: 100%; border-radius: inherit; background: var(--teal); }
audio { display: block; width: 100%; min-width: 0; }
.actions button { flex: 1 1 110px; padding: 6px 10px; }
.actions .stop { background: var(--rose); }
.field { margin: 0; gap: 6px; }
.field input { font-size: var(--text-md); }
.submit { flex-wrap: wrap; padding: 8px; min-height: 48px; }
.submit span { padding: 2px 8px; background: rgb(255 255 255 / 15%); border-radius: var(--radius-sm); }
.quote { color: var(--ink-soft); line-height: 1.8; overflow-wrap: anywhere; }
.generator-panel :is(button, input, audio, a, [tabindex]):focus-visible {
  outline: 2px solid var(--violet);
  outline-offset: 3px;
}
@container (max-width: 310px) {
  .voice-heading { gap: 8px; }
  .voice-heading .cover { flex-basis: 72px; aspect-ratio: 1; }
  .voice-heading h3 { font-size: 18px; }
  .actions button { padding-inline: 6px; }
}
@media (max-height: 480px) and (orientation: landscape) {
  .voice-form { gap: 10px; }
  .recording { padding-block: 10px; gap: 6px; }
  blockquote { padding: 8px 12px; line-height: 1.6; }
  .unavailable .cover { width: min(100%, 200px); }
}
</style>
