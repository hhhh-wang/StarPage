<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, reactive, ref, watch } from "vue";

import AppIcon from "../components/AppIcon.vue";
import { useMediaLibrary, AUDIO_UPLOAD_ACCEPT, mediaSize as sizeLabel, mediaStatus as statusLabel, mediaDate as date, mediaAvailable } from "../lib/media-library";
import type { Asset } from "../types";

const { assets, loading, loadError, actionError, uncertain, uploading, busy, downloadingID, load, upload, remove, download } = useMediaLibrary();
const search = ref("");
const status = ref("all");
const playErrors = reactive<Record<string, boolean>>({});
const players = new Map<string, HTMLAudioElement>();
const playingID = ref("");
const durations = reactive<Record<string, number>>({});
const fileInput = ref<HTMLInputElement | null>(null);

const audioAssets = computed(() =>
  assets.value.filter((asset) => asset.kind === "audio" && asset.mimeType.startsWith("audio/")),
);
const filtered = computed(() => {
  const query = search.value.trim().toLowerCase();
  return audioAssets.value.filter((asset) => (status.value === "all" || asset.status === status.value) && asset.name.toLowerCase().includes(query));
});
const hasFilters = computed(() => Boolean(search.value.trim()) || status.value !== "all");
const durationCount = computed(() => audioAssets.value.filter((asset) => Number.isFinite(durations[asset.id])).length);
const totals = computed(() => ({
  count: audioAssets.value.length,
  bytes: audioAssets.value.reduce((sum, asset) => sum + asset.size, 0),
  duration: audioAssets.value.reduce((sum, asset) => sum + (durations[asset.id] || 0), 0),
}));

function pickFile() {
  if (busy.value || uncertain.value) return;
  fileInput.value?.click();
}

async function onFileChange(event: Event) {
  const input = event.target as HTMLInputElement;
  const file = input.files?.[0];
  input.value = "";
  if (file) await upload(file, true);
}

async function removeAsset(asset: Asset) {
  if (await remove(asset)) {
    players.get(asset.id)?.pause();
    players.delete(asset.id);
    delete durations[asset.id]; delete playErrors[asset.id];
    if (playingID.value === asset.id) playingID.value = "";
  }
}

function registerPlayer(id: string, element: unknown) {
  if (element instanceof HTMLAudioElement) players.set(id, element);
  else { players.get(id)?.pause(); players.delete(id); if (playingID.value === id) playingID.value = ""; }
}

function onPlay(asset: Asset, event: Event) {
  const current = event.target as HTMLAudioElement;
  players.forEach((player) => { if (player !== current) player.pause(); });
  playingID.value = asset.id; playErrors[asset.id] = false;
}

function onPlaybackError(asset: Asset) { playErrors[asset.id] = true; if (playingID.value === asset.id) playingID.value = ""; }
function retryPlayback(asset: Asset) { playErrors[asset.id] = false; players.get(asset.id)?.load(); }
function clearFilters() { search.value = ""; status.value = "all"; }

function onLoadedMetadata(asset: Asset, event: Event) {
  const duration = (event.target as HTMLAudioElement).duration;
  if (Number.isFinite(duration) && duration >= 0) durations[asset.id] = duration;
}

function formatDuration(seconds?: number) {
  if (seconds === undefined || !Number.isFinite(seconds) || seconds < 0) return "时长待读取";
  const minutes = Math.floor(seconds / 60);
  const rest = Math.floor(seconds % 60);
  return `${minutes}:${String(rest).padStart(2, "0")}`;
}

watch(filtered, (items) => { const ids = new Set(items.map((asset) => asset.id)); players.forEach((player, id) => { if (!ids.has(id)) player.pause(); }); });
onMounted(load);
onBeforeUnmount(() => { players.forEach((player) => player.pause()); players.clear(); });
</script>

<template>
  <div class="audio-view media-library">
    <div class="page-heading">
      <div><p class="eyebrow">声音素材</p><h2>我的音频</h2><p>集中管理旁白、配音和环境声音，试听后用于星页或视频创作。</p></div>
      <div class="heading-actions">
        <RouterLink class="secondary-button" to="/tools/tts"><AppIcon name="mic" :size="16" /> 生成旁白</RouterLink>
        <button class="secondary-button" :disabled="loading || busy" @click="load"><AppIcon name="refresh" :size="16" /> 刷新</button>
        <button class="primary-button" :disabled="busy || uncertain" @click="pickFile"><AppIcon name="upload" :size="16" /> {{ uploading ? "上传中…" : "上传音频" }}</button>
        <input ref="fileInput" type="file" hidden :accept="AUDIO_UPLOAD_ACCEPT" @change="onFileChange" />
      </div>
    </div>

    <div class="audio-stat-grid">
      <article><span>音频数量</span><strong>{{ loading || loadError ? '—' : totals.count }}</strong><small>当前账号的声音素材</small></article>
      <article><span>文件大小</span><strong>{{ loading || loadError ? '—' : sizeLabel(totals.bytes) }}</strong><small>支持 MP3/WAV/M4A · 最大 10 MB</small></article>
      <article><span>已读取时长</span><strong>{{ durationCount ? formatDuration(totals.duration) : '—' }}</strong><small>已读取 {{ durationCount }} / {{ totals.count }} 条，非全部时长</small></article>
    </div>
    <div class="media-toolbar"><label class="search-field"><AppIcon name="search" :size="18" /><input v-model="search" type="search" aria-label="搜索音频名称" placeholder="搜索音频名称" /></label><div class="media-filter-controls"><select v-model="status" aria-label="音频审核状态"><option value="all">全部状态</option><option value="ready">可用</option><option value="pending">审核中</option><option value="rejected">未通过</option></select><button v-if="hasFilters" class="text-button" @click="clearFilters">清除条件</button></div></div>
    <div v-if="actionError" class="media-feedback" role="alert"><span>{{ actionError }}</span><button v-if="uncertain" class="secondary-button" :disabled="loading || busy" @click="load">查询最新列表</button><button v-else class="icon-button" aria-label="关闭提示" @click="actionError = ''"><AppIcon name="close" :size="16" /></button></div>
    <div v-if="loadError" class="media-feedback" role="alert"><span>{{ loadError }}{{ assets.length ? '，下方保留上次加载的数据。' : '' }}</span><button class="secondary-button" :disabled="loading || busy" @click="load">重新加载</button></div>

    <div v-if="loading" class="audio-grid" aria-busy="true"><div v-for="i in 4" :key="i" class="audio-card skeleton-card"><div class="skeleton" /></div></div>
    <div v-else-if="filtered.length" class="audio-grid">
      <article v-for="asset in filtered" :key="asset.id" class="audio-card" :class="{ playing: playingID === asset.id }">
        <header><span class="audio-symbol"><AppIcon name="mic" :size="22" /></span><span class="badge" :class="asset.status">{{ statusLabel(asset.status) }}</span></header>
        <h3 :title="asset.name">{{ asset.name }}</h3>
        <small>{{ asset.mimeType }} · {{ sizeLabel(asset.size) }} · {{ formatDuration(durations[asset.id]) }}</small>
        <audio v-if="mediaAvailable(asset)" :ref="element => registerPlayer(asset.id, element)" v-media-src="asset.url" :aria-label="`试听 ${asset.name}`" controls preload="metadata" @loadedmetadata="onLoadedMetadata(asset, $event)" @play="onPlay(asset, $event)" @pause="playingID === asset.id && (playingID = '')" @ended="playingID === asset.id && (playingID = '')" @error="onPlaybackError(asset)" />
        <p v-else class="audio-play-error">素材未通过审核，当前不可试听或下载。</p>
        <div v-if="playErrors[asset.id]" class="audio-play-error" role="alert">暂时无法播放此音频。<button class="text-button" @click="retryPlayback(asset)">重新加载</button></div>
        <footer><span>上传于 {{ date(asset.createdAt) }}</span><div><button class="media-action" :disabled="Boolean(downloadingID) || !mediaAvailable(asset)" @click="download(asset)"><AppIcon name="download" :size="16" />{{ downloadingID === asset.id ? '下载中…' : '下载' }}</button><button class="icon-button danger" :disabled="busy || uncertain" :aria-label="`删除音频 ${asset.name}`" @click="removeAsset(asset)"><AppIcon name="trash" :size="16" /></button></div></footer>
      </article>
    </div>
    <div v-else-if="!loadError" class="empty-state">
      <span class="empty-orb"><AppIcon name="mic" :size="23" /></span>
      <template v-if="hasFilters"><strong>没有匹配的音频</strong><p>尝试其他名称或审核状态。</p><button class="secondary-button" @click="clearFilters">清除筛选</button></template>
      <template v-else><strong>还没有音频素材</strong><p>上传声音素材，或前往语音合成生成第一段旁白。</p><button class="primary-button" :disabled="busy || uncertain" @click="pickFile">上传第一条音频</button></template>
    </div>
  </div>
</template>

<style scoped src="./media/library.css"></style>
