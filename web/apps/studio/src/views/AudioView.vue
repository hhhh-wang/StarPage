<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, reactive, ref, watch } from "vue";
import { ApiError } from "@starpage/api-client";

import AppIcon from "../components/AppIcon.vue";
import { api } from "../lib/api";
import {
  AUDIO_UPLOAD_ACCEPT, mediaAvailable, mediaDate as date, mediaSize as sizeLabel,
  mediaStatus as statusLabel, useMediaLibrary,
} from "../lib/media-library";
import { useSessionStore } from "../stores/session";
import type { Asset, PersonalVoice, Tool, VoiceLibrary } from "../types";

const session = useSessionStore();
const {
  assets, loading, loadError, actionError, uncertain, uploading, busy, downloadingID, mutationID,
  load, upload, remove, download,
} = useMediaLibrary();
const search = ref("");
const status = ref("all");
const playErrors = reactive<Record<string, boolean>>({});
const attempts = reactive<Record<string, number>>({});
const players = new Map<string, HTMLAudioElement>();
const playingID = ref("");
const playbackRate = ref(1);
const durations = reactive<Record<string, number>>({});
const fileInput = ref<HTMLInputElement | null>(null);
const dragging = ref(false);
const uploadingName = ref("");
const personalVoices = ref<PersonalVoice[]>([]);
const canManageVoices = ref(false);
const ttsEnabled = ref<boolean>();
const voiceStatus = ref("");
const voiceLoadFailed = ref(false);
let voiceRequest: AbortController | undefined;

const audioAssets = computed(() =>
  assets.value.filter((asset) => asset.kind === "audio" && asset.mimeType.startsWith("audio/")),
);
const filtered = computed(() => {
  const query = search.value.trim().toLowerCase();
  return audioAssets.value.filter((asset) => (status.value === "all" || asset.status === status.value) && asset.name.toLowerCase().includes(query));
});
const hasFilters = computed(() => Boolean(search.value.trim()) || status.value !== "all");
const hasList = computed(() => audioAssets.value.length > 0 || (!loading.value && !loadError.value));
const isEmpty = computed(() => hasList.value && !audioAssets.value.length && !hasFilters.value);
const durationCount = computed(() => audioAssets.value.filter((asset) => Number.isFinite(durations[asset.id])).length);
const totals = computed(() => ({
  count: audioAssets.value.length,
  bytes: audioAssets.value.reduce((sum, asset) => sum + asset.size, 0),
  duration: audioAssets.value.reduce((sum, asset) => sum + (durations[asset.id] || 0), 0),
}));

async function loadTtsStatus(signal: AbortSignal) {
  const tools = await api.get<Tool[]>("/api/v1/tools", undefined, { signal, cache: "no-store" }).catch(() => null);
  if (signal.aborted || !Array.isArray(tools)) return;
  ttsEnabled.value = tools.some((tool) => tool?.key === "tts" && tool.enabled === true && tool.runMode !== "unavailable");
}

async function loadPersonalVoices() {
  voiceRequest?.abort();
  personalVoices.value = [];
  canManageVoices.value = false;
  ttsEnabled.value = undefined;
  voiceLoadFailed.value = false;
  if (!session.signedIn || !session.user?.id) {
    voiceStatus.value = "登录后可查看个人音色";
    return;
  }
  voiceStatus.value = "正在加载个人音色…";
  voiceRequest = new AbortController();
  const { signal } = voiceRequest;
  const ttsStatus = loadTtsStatus(signal);
  try {
    const library = await api.get<VoiceLibrary>("/api/v1/voice-clones", undefined, { signal, cache: "no-store" });
    if (signal.aborted) return;
    if (!Array.isArray(library?.items)) throw new Error("个人音色目录格式错误");
    // 工具列表会隐藏暂停的克隆工具，已有授权仍可从音色库管理。
    canManageVoices.value = library.enabled === true || library.items.length > 0;
    if (library.enabled !== true) {
      voiceStatus.value = library.reason?.trim() || "个人音色暂未开放";
      return;
    }
    voiceStatus.value = "正在确认语音合成状态…";
    await ttsStatus;
    if (signal.aborted) return;
    if (ttsEnabled.value === undefined) {
      voiceStatus.value = "暂时无法确认语音合成状态";
      voiceLoadFailed.value = true;
      return;
    }
    if (!ttsEnabled.value) {
      voiceStatus.value = "语音合成暂未开放";
      return;
    }
    personalVoices.value = library.items.filter((voice) =>
      voice?.available === true && typeof voice.id === "string" && /^vcl_[\w-]+$/.test(voice.id)
      && typeof voice.name === "string" && voice.name.trim(),
    );
    voiceStatus.value = personalVoices.value.length ? "" : "暂无可用的个人音色";
  } catch (error) {
    if (signal.aborted) return;
    if (error instanceof ApiError && (error.status === 401 || error.status === 403)) {
      voiceStatus.value = "当前账号无法访问个人音色";
      return;
    }
    voiceStatus.value = "个人音色加载失败";
    voiceLoadFailed.value = true;
  }
}

function refresh() {
  void load();
  void loadPersonalVoices();
}

function onVisibilityChange() {
  if (document.visibilityState === "visible") void loadPersonalVoices();
}

function pickFile() {
  if (!busy.value && !uncertain.value) fileInput.value?.click();
}

function uploadFiles(files?: FileList | null) {
  dragging.value = false;
  if (busy.value || uncertain.value || !files?.length) return;
  if (files.length > 1) {
    actionError.value = "一次只能上传一条音频，请重新选择。";
    return;
  }
  uploadingName.value = files[0].name;
  return upload(files[0], true);
}

function onFileChange(event: Event) {
  const input = event.target as HTMLInputElement;
  const result = uploadFiles(input.files);
  input.value = "";
  return result;
}

async function removeAsset(asset: Asset) {
  if (await remove(asset)) {
    registerPlayer(asset.id, null);
    delete durations[asset.id];
    delete playErrors[asset.id];
    delete attempts[asset.id];
  }
}

function applyPlaybackRate(player: HTMLAudioElement) {
  if (player.defaultPlaybackRate !== playbackRate.value) player.defaultPlaybackRate = playbackRate.value;
  if (player.playbackRate !== playbackRate.value) player.playbackRate = playbackRate.value;
}

function registerPlayer(id: string, element: unknown) {
  if (element instanceof HTMLAudioElement) {
    if (players.get(id) === element) return;
    applyPlaybackRate(element);
    players.set(id, element);
    return;
  }
  players.get(id)?.pause();
  players.delete(id);
  onStop(id);
}

function onPlay(asset: Asset, event: Event) {
  const current = event.target as HTMLAudioElement;
  players.forEach((player) => { if (player !== current) player.pause(); });
  playingID.value = asset.id;
  playErrors[asset.id] = false;
}

function onStop(id: string) {
  if (playingID.value === id) playingID.value = "";
}

function onPlaybackError(asset: Asset) {
  playErrors[asset.id] = true;
  onStop(asset.id);
}

function retryPlayback(asset: Asset) {
  playErrors[asset.id] = false;
  const player = players.get(asset.id);
  // 私有地址解析失败时没有可供 load() 重读的 src，需要重新挂载媒体指令。
  if (player?.dataset?.mediaState === "error") {
    attempts[asset.id] = (attempts[asset.id] || 0) + 1;
  } else {
    player?.load();
  }
}

function clearFilters() {
  search.value = "";
  status.value = "all";
}

function onLoadedMetadata(asset: Asset, event: Event) {
  const duration = (event.target as HTMLAudioElement).duration;
  playErrors[asset.id] = false;
  if (Number.isFinite(duration) && duration >= 0) durations[asset.id] = duration;
}

function formatDuration(seconds?: number) {
  if (seconds === undefined || !Number.isFinite(seconds) || seconds < 0) return "时长待读取";
  const minutes = Math.floor(seconds / 60);
  const rest = Math.floor(seconds % 60);
  return `${minutes}:${String(rest).padStart(2, "0")}`;
}

watch(playbackRate, () => players.forEach(applyPlaybackRate));
watch(filtered, (items) => {
  const ids = new Set(items.map((asset) => asset.id));
  players.forEach((player, id) => { if (!ids.has(id)) player.pause(); });
});
watch([() => session.user?.id, () => session.generation], loadPersonalVoices);
onMounted(() => {
  refresh();
  document.addEventListener("visibilitychange", onVisibilityChange);
});
onBeforeUnmount(() => {
  voiceRequest?.abort();
  document.removeEventListener("visibilitychange", onVisibilityChange);
  players.forEach((player) => player.pause());
  players.clear();
});
</script>

<template>
  <div class="audio-view media-library library-page">
    <header class="page-heading">
      <div>
        <h2>我的音频</h2>
        <dl class="audio-stat-grid library-stats">
          <div><dt>音频数量</dt><dd>{{ hasList ? totals.count : '—' }}</dd></div>
          <div><dt>文件大小</dt><dd>{{ hasList ? sizeLabel(totals.bytes) : '—' }}</dd></div>
          <div>
            <dt>已读取时长</dt>
            <dd>{{ durationCount ? formatDuration(totals.duration) : '—' }}</dd>
            <span v-if="totals.count">（{{ durationCount }} / {{ totals.count }} 条）</span>
          </div>
        </dl>
      </div>
      <div class="heading-actions">
        <RouterLink v-if="ttsEnabled" class="secondary-button" to="/tools/tts"><AppIcon name="mic" :size="17" />生成旁白</RouterLink>
        <button class="secondary-button" :disabled="loading || busy" @click="refresh"><AppIcon name="refresh" :size="16" />刷新</button>
      </div>
    </header>

    <section class="personal-voices" aria-labelledby="personal-voice-heading">
      <strong id="personal-voice-heading">个人音色</strong>
      <span v-if="voiceStatus" role="status">{{ voiceStatus }}</span>
      <button v-if="voiceLoadFailed" class="text-button" @click="loadPersonalVoices">重试加载音色</button>
      <RouterLink
        v-for="voice in personalVoices" :key="voice.id" class="media-action"
        :to="{ path: '/tools/tts', query: { voice: voice.id } }" :aria-label="`${voice.name}，去合成语音`"
      >
        <span>{{ voice.name }}</span>去合成
      </RouterLink>
      <RouterLink v-if="canManageVoices" class="text-button voice-management" to="/tools/voice-clone">
        管理个人音色<AppIcon name="chevron-right" :size="16" />
      </RouterLink>
    </section>

    <div
      class="media-upload"
      :class="{ 'empty-state': isEmpty, 'is-dragging': dragging }"
      :aria-busy="uploading"
      @dragover.prevent="dragging = !busy && !uncertain"
      @dragleave="dragging = false"
      @drop.prevent="uploadFiles($event.dataTransfer?.files)"
    >
      <span class="media-art" aria-hidden="true" />
      <div class="upload-copy" id="audio-upload-info">
        <strong v-if="uploading" role="status">正在上传 {{ uploadingName }}</strong>
        <strong v-else-if="dragging">松开即可上传</strong>
        <strong v-else>{{ isEmpty ? '还没有音频素材' : '拖入或选择音频文件' }}</strong>
        <p>MP3、WAV、M4A<span>单个文件最大 10 MB</span></p>
        <p v-if="isEmpty && ttsEnabled">拖入声音文件，或通过语音合成生成第一段旁白。</p>
      </div>
      <button class="primary-button" aria-describedby="audio-upload-info" :disabled="busy || uncertain" @click="pickFile">
        {{ uploading ? '上传中…' : isEmpty ? '上传第一条音频' : '上传音频' }}
      </button>
      <input ref="fileInput" type="file" hidden :accept="AUDIO_UPLOAD_ACCEPT" @change="onFileChange" />
    </div>

    <div v-if="actionError || uncertain" class="media-feedback" role="alert">
      <span>{{ actionError || '请先查询最新列表，核对上次操作的结果。' }}</span>
      <button v-if="uncertain" class="secondary-button" :disabled="loading || busy" @click="load">查询最新列表</button>
      <button v-else class="icon-button" aria-label="关闭提示" @click="actionError = ''"><AppIcon name="close" :size="16" /></button>
    </div>
    <div v-if="loadError" class="media-feedback" role="alert">
      <span>{{ loadError }}{{ audioAssets.length ? '，下方保留上次加载的数据。' : '' }}</span>
      <button class="secondary-button" :disabled="loading || busy" @click="load">重新加载</button>
    </div>

    <div v-if="!isEmpty" class="media-toolbar">
      <div class="media-filter-controls">
        <label class="search-field">
          <AppIcon name="search" :size="17" />
          <input v-model="search" type="search" aria-label="搜索音频名称" placeholder="搜索音频名称" />
        </label>
        <select v-model="status" aria-label="音频审核状态">
          <option value="all">全部状态</option>
          <option value="ready">可用</option>
          <option value="pending">审核中</option>
          <option value="rejected">未通过</option>
        </select>
      </div>
      <label class="audio-rate">
        试听倍速
        <select v-model.number="playbackRate" aria-label="试听倍速">
          <option v-for="speed in [0.25, 0.5, 0.75, 1, 1.25, 1.5, 1.75, 2]" :key="speed" :value="speed">{{ speed }}×</option>
        </select>
      </label>
    </div>
    <div v-if="loading || (hasFilters && filtered.length)" class="media-list-meta" role="status">
      <span>{{ loading ? '正在加载音频…' : `${filtered.length} 条匹配` }}</span>
      <button v-if="hasFilters" class="text-button" @click="clearFilters">清除条件</button>
    </div>

    <div v-if="loading && !audioAssets.length" class="audio-grid" aria-busy="true">
      <div v-for="i in 4" :key="i" class="audio-card skeleton-card"><div class="skeleton" /></div>
    </div>
    <div v-else-if="filtered.length" class="audio-grid" :aria-busy="loading">
      <article
        v-for="asset in filtered" :key="asset.id" class="audio-card" :class="{ playing: playingID === asset.id }"
        :aria-busy="mutationID === asset.id"
      >
        <header>
          <span class="audio-symbol">
            <span v-if="playingID === asset.id" class="audio-playing" role="status">试听中</span>
            <AppIcon v-else name="music" :size="22" />
          </span>
          <div class="audio-info">
            <h3 :title="asset.name">{{ asset.name }}</h3>
            <div class="asset-details">
              <span>{{ asset.mimeType }}</span>
              <span>{{ sizeLabel(asset.size) }}</span>
              <span v-if="mediaAvailable(asset)">{{ formatDuration(durations[asset.id]) }}</span>
            </div>
          </div>
          <span class="badge" :class="asset.status">{{ statusLabel(asset.status) }}</span>
        </header>
        <div class="audio-player">
          <audio
            v-if="mediaAvailable(asset)" :key="attempts[asset.id] || 0"
            :ref="element => registerPlayer(asset.id, element)" v-media-src="asset.url"
            :aria-label="`试听 ${asset.name}`" controls preload="metadata"
            @ratechange="playbackRate = ($event.target as HTMLAudioElement).playbackRate"
            @loadedmetadata="onLoadedMetadata(asset, $event)" @play="onPlay(asset, $event)"
            @pause="onStop(asset.id)" @ended="onStop(asset.id)" @error="onPlaybackError(asset)"
          />
          <p v-else class="audio-play-error">素材未通过审核，当前不可试听或下载。</p>
          <div v-if="playErrors[asset.id] && mediaAvailable(asset)" class="audio-play-error" role="alert">
            暂时无法播放此音频。
            <button class="text-button" @click="retryPlayback(asset)">重新加载</button>
          </div>
        </div>
        <footer>
          <span>上传于 {{ date(asset.createdAt) }}</span>
          <div class="audio-actions">
            <button class="media-action" :disabled="Boolean(downloadingID) || !mediaAvailable(asset)" @click="download(asset)">
              <AppIcon name="download" :size="17" />{{ downloadingID === asset.id ? '下载中…' : '下载' }}
            </button>
            <button class="icon-button danger" :disabled="busy || uncertain" :aria-label="`删除音频 ${asset.name}`" title="删除音频" @click="removeAsset(asset)">
              <AppIcon name="trash" :size="17" />
            </button>
          </div>
        </footer>
      </article>
    </div>
    <div v-else-if="hasFilters && !loading && !loadError" class="empty-state filter-empty" role="status">
      <AppIcon name="search" :size="26" />
      <strong>没有匹配的音频</strong>
      <p>尝试其他名称或审核状态。</p>
      <button class="secondary-button" @click="clearFilters">清除筛选</button>
    </div>
  </div>
</template>

<style scoped src="./media/library.css"></style>
<style scoped>
.personal-voices {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px 14px;
  padding: 12px 16px;
  border: 1px solid var(--line);
  border-radius: var(--radius-md);
  background: var(--surface);
}
.personal-voices > span { overflow-wrap: anywhere; color: var(--muted-strong); }
.personal-voices .media-action { max-width: 100%; margin: 0; }
.personal-voices .media-action:hover { color: white; background: var(--violet); }
.personal-voices .media-action span { min-width: 0; overflow-wrap: anywhere; }
.personal-voices .text-button { min-height: 40px; color: var(--violet-strong); }
.voice-management { margin-left: auto; }
</style>
