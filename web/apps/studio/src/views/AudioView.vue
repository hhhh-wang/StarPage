<script setup lang="ts">
import { computed, onMounted, reactive, ref } from "vue";
import { formatApiError } from "@starpage/api-client";

import AppIcon from "../components/AppIcon.vue";
import { api } from "../lib/api";
import { useToastStore } from "../stores/toast";
import type { Asset } from "../types";

const toast = useToastStore();
const assets = ref<Asset[]>([]);
const loading = ref(true);
const uploading = ref(false);
const search = ref("");
const durations = reactive<Record<string, number>>({});
const fileInput = ref<HTMLInputElement | null>(null);

const audioAssets = computed(() =>
  assets.value.filter((asset) => asset.kind === "audio" && asset.mimeType.startsWith("audio/")),
);
const filtered = computed(() => {
  const query = search.value.trim().toLowerCase();
  if (!query) return audioAssets.value;
  return audioAssets.value.filter((asset) => asset.name.toLowerCase().includes(query));
});
const totals = computed(() => ({
  count: audioAssets.value.length,
  bytes: audioAssets.value.reduce((sum, asset) => sum + asset.size, 0),
  duration: audioAssets.value.reduce((sum, asset) => sum + (durations[asset.id] || 0), 0),
}));

async function load() {
  loading.value = true;
  try {
    assets.value = await api.get<Asset[]>("/api/v1/media/assets");
  } catch (error) {
    toast.error(formatApiError(error));
  } finally {
    loading.value = false;
  }
}

function pickFile() {
  fileInput.value?.click();
}

async function onFileChange(event: Event) {
  const input = event.target as HTMLInputElement;
  const file = input.files?.[0];
  input.value = "";
  if (!file) return;
  if (!file.type.startsWith("audio/")) {
    toast.error("请选择音频文件");
    return;
  }
  uploading.value = true;
  try {
    await api.upload<Asset>("/api/v1/media/uploads", file);
    toast.success("音频已上传，审核通过后可用于公开作品");
    await load();
  } catch (error) {
    toast.error(formatApiError(error));
  } finally {
    uploading.value = false;
  }
}

async function removeAsset(asset: Asset) {
  if (!window.confirm(`确认删除音频「${asset.name}」？被作品引用的音频无法删除。`)) return;
  try {
    await api.delete(`/api/v1/media/assets/${asset.id}`);
    toast.success("音频已删除");
    await load();
  } catch (error) {
    toast.error(formatApiError(error));
  }
}

function onLoadedMetadata(asset: Asset, event: Event) {
  const duration = (event.target as HTMLAudioElement).duration;
  if (Number.isFinite(duration)) durations[asset.id] = duration;
}

function formatDuration(seconds?: number) {
  if (!seconds || !Number.isFinite(seconds)) return "时长待读取";
  const minutes = Math.floor(seconds / 60);
  const rest = Math.floor(seconds % 60);
  return `${minutes}:${String(rest).padStart(2, "0")}`;
}

function sizeLabel(bytes: number) {
  if (bytes <= 0) return "0 B";
  if (bytes < 1024) return `${bytes} B`;
  if (bytes < 1024 * 1024) return `${Math.round(bytes / 1024)} KB`;
  return `${(bytes / (1024 * 1024)).toFixed(1)} MB`;
}

function statusLabel(status: string) {
  return { pending: "审核中", ready: "可用", rejected: "未通过" }[status] || status;
}

function date(value: string) {
  return new Intl.DateTimeFormat("zh-CN", { month: "short", day: "numeric", hour: "2-digit", minute: "2-digit" }).format(new Date(value));
}

onMounted(load);
</script>

<template>
  <div class="audio-view">
    <div class="page-heading">
      <div><p class="eyebrow">AUDIO LIBRARY</p><h2>我的音频</h2><p>集中管理旁白、配音与环境声音；音频可直接试听、下载，或用于绘本页面和视频项目。</p></div>
      <div class="heading-actions">
        <label class="search-field"><AppIcon name="search" :size="16" /><input v-model="search" placeholder="搜索音频名称" /></label>
        <button class="secondary-button" :disabled="loading" @click="load"><AppIcon name="refresh" :size="16" /> 刷新</button>
        <button class="primary-button" :disabled="uploading" @click="pickFile"><AppIcon name="upload" :size="16" /> {{ uploading ? "上传中…" : "上传音频" }}</button>
        <input ref="fileInput" type="file" hidden accept="audio/*" @change="onFileChange" />
      </div>
    </div>

    <div class="audio-stat-grid">
      <article><span>音频数量</span><strong>{{ totals.count }}</strong><small>旁白、配音与声音素材</small></article>
      <article><span>占用空间</span><strong>{{ sizeLabel(totals.bytes) }}</strong><small>单文件上限 10MB</small></article>
      <article><span>已读取时长</span><strong>{{ formatDuration(totals.duration) }}</strong><small>播放器加载后统计</small></article>
    </div>

    <div v-if="loading" class="audio-grid"><div v-for="i in 4" :key="i" class="audio-card skeleton-card"><div class="skeleton" /></div></div>
    <div v-else-if="filtered.length" class="audio-grid">
      <article v-for="asset in filtered" :key="asset.id" class="audio-card">
        <header><span class="audio-symbol"><AppIcon name="mic" :size="22" /></span><span class="badge" :class="asset.status">{{ statusLabel(asset.status) }}</span></header>
        <h3 :title="asset.name">{{ asset.name }}</h3>
        <small>{{ asset.mimeType }} · {{ sizeLabel(asset.size) }} · {{ formatDuration(durations[asset.id]) }}</small>
        <audio :src="asset.url" controls preload="metadata" @loadedmetadata="onLoadedMetadata(asset, $event)" />
        <footer><span>{{ date(asset.createdAt) }}</span><div><a :href="asset.url" :download="asset.name" class="audio-action" title="下载音频"><AppIcon name="download" :size="14" /></a><button class="audio-action danger" title="删除音频" @click="removeAsset(asset)"><AppIcon name="trash" :size="14" /></button></div></footer>
      </article>
    </div>
    <div v-else class="empty-state">
      <span class="empty-orb"><AppIcon name="mic" :size="23" /></span>
      <template v-if="audioAssets.length"><strong>没有匹配的音频</strong><p>换一个名称关键词试试。</p><button class="primary-button" @click="search = ''">清除搜索</button></template>
      <template v-else><strong>还没有音频素材</strong><p>上传旁白、配音或背景声音，之后可在编辑器和视频项目中复用。</p><button class="primary-button" @click="pickFile">上传第一条音频</button></template>
    </div>
  </div>
</template>

<style scoped>
.audio-stat-grid { display: grid; grid-template-columns: repeat(3, 1fr); gap: 10px; }
.audio-stat-grid article { display: grid; gap: 4px; padding: 14px 16px; border: 1px solid var(--line); border-radius: 11px; background: var(--surface); }
.audio-stat-grid span { color: var(--muted); font-size: 8px; }
.audio-stat-grid strong { font-family: "Noto Serif SC",serif; font-size: 22px; }
.audio-stat-grid small { color: var(--muted); font-size: 7px; }
.audio-grid { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 12px; }
.audio-card { display: grid; gap: 8px; padding: 15px; border: 1px solid var(--line); border-radius: 12px; background: var(--surface); }
.audio-card.skeleton-card { min-height: 180px; }
.audio-card > header { display: flex; align-items: center; justify-content: space-between; }
.audio-symbol { width: 38px; height: 38px; display: grid; place-items: center; border-radius: 10px; color: #6d4c91; background: #f0e8f7; }
.audio-card h3 { overflow: hidden; margin: 2px 0 0; font-family: "Noto Serif SC",serif; font-size: 15px; text-overflow: ellipsis; white-space: nowrap; }
.audio-card > small { color: var(--muted); font-size: 8px; }
.audio-card audio { width: 100%; height: 36px; }
.audio-card footer { display: flex; align-items: center; justify-content: space-between; padding-top: 8px; border-top: 1px solid var(--line); color: var(--muted); font-size: 8px; }
.audio-card footer > div { display: flex; gap: 5px; }
.audio-action { width: 28px; height: 28px; display: grid; place-items: center; border: 1px solid var(--line); border-radius: 7px; color: var(--ink); background: transparent; cursor: pointer; }
.audio-action.danger { color: #a65a55; }
@media (max-width: 720px) {
  .audio-stat-grid { grid-template-columns: 1fr; }
  .audio-grid { grid-template-columns: 1fr; }
}
</style>
