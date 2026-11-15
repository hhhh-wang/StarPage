<script setup lang="ts">
import { computed, onMounted, ref } from "vue";

import AppIcon from "../components/AppIcon.vue";
import AssetPreview from "../components/AssetPreview.vue";
import { useMediaLibrary, MEDIA_UPLOAD_ACCEPT, mediaSize as sizeLabel, mediaStatus as statusLabel, mediaDate as date, mediaAvailable } from "../lib/media-library";
import type { Asset } from "../types";

const { assets, loading, loadError, actionError, uncertain, uploading, mutationID, downloadingID, busy, load, upload, remove: removeAsset, favorite: toggleFavorite, download, copyURL } = useMediaLibrary();
const search = ref("");
const status = ref("all");
const preview = ref<Asset | null>(null);
const filter = ref<"all" | "image" | "audio" | "video" | "file">("all");
const fileInput = ref<HTMLInputElement | null>(null);

const filtered = computed(() => assets.value.filter((asset) =>
  (filter.value === "all" || asset.kind === filter.value) &&
  (status.value === "all" || asset.status === status.value) &&
  `${asset.name} ${asset.mimeType}`.toLowerCase().includes(search.value.trim().toLowerCase()),
));
const hasFilters = computed(() => filter.value !== "all" || status.value !== "all" || Boolean(search.value.trim()));
const totals = computed(() => ({
  count: assets.value.length,
  bytes: assets.value.reduce((sum, asset) => sum + asset.size, 0),
  pending: assets.value.filter((asset) => asset.status === "pending").length,
}));

function pickFile() {
  if (busy.value || uncertain.value) return;
  fileInput.value?.click();
}

async function onFileChange(event: Event) {
  const input = event.target as HTMLInputElement;
  const file = input.files?.[0];
  input.value = "";
  if (file) await upload(file);
}

function clearFilters() { search.value = ""; status.value = "all"; filter.value = "all"; }

onMounted(load);
</script>

<template>
  <div class="assets-view media-library">
    <div class="page-heading">
      <div><p class="eyebrow">创作资源</p><h2>素材库</h2><p>查找和预览上传的文件，将素材用于下一次创作。</p></div>
      <div class="heading-actions">
        <RouterLink class="secondary-button" to="/favorites"><AppIcon name="bookmark" :size="16" /> 我的收藏</RouterLink>
        <button class="secondary-button" :disabled="loading || busy" @click="load"><AppIcon name="refresh" :size="16" /> 刷新</button>
        <button class="primary-button" :disabled="busy || uncertain" @click="pickFile"><AppIcon name="upload" :size="16" /> {{ uploading ? "上传中…" : "上传素材" }}</button>
        <input ref="fileInput" type="file" hidden :accept="MEDIA_UPLOAD_ACCEPT" @change="onFileChange" />
      </div>
    </div>

    <div class="asset-stats">
      <article><span>素材总数</span><strong>{{ loading || loadError ? '—' : totals.count }}</strong><small>当前账号全部类型</small></article>
      <article><span>素材文件大小</span><strong>{{ loading || loadError ? '—' : sizeLabel(totals.bytes) }}</strong><small>上传单文件不超过 10 MB</small></article>
      <article><span>待审核</span><strong>{{ loading || loadError ? '—' : totals.pending }}</strong><small>通过后可用于公开作品</small></article>
    </div>

    <div class="works-toolbar media-toolbar">
      <div class="works-type-tabs" role="group" aria-label="素材类型">
        <button v-for="tab in [{ key: 'all', label: '全部' }, { key: 'image', label: '图片' }, { key: 'audio', label: '音频' }, { key: 'video', label: '视频' }, { key: 'file', label: '文件' }]" :key="tab.key" :aria-pressed="filter === tab.key" :class="{ active: filter === tab.key }" @click="filter = tab.key as typeof filter">{{ tab.label }}</button>
      </div>
      <div class="media-filter-controls"><label class="search-field"><AppIcon name="search" :size="18" /><input v-model="search" type="search" aria-label="搜索素材名称或格式" placeholder="搜索名称或格式" /></label><select v-model="status" aria-label="素材审核状态"><option value="all">全部状态</option><option value="ready">可用</option><option value="pending">审核中</option><option value="rejected">未通过</option></select></div>
    </div>
    <div class="media-list-meta"><span>{{ loading ? '正在加载素材…' : `${filtered.length} 项匹配` }}</span><button v-if="hasFilters" class="text-button" @click="clearFilters">清除条件</button><small>上传支持图片、MP3/WAV/M4A、PDF/TXT/Markdown</small></div>
    <div v-if="actionError" class="media-feedback" role="alert"><span>{{ actionError }}</span><button v-if="uncertain" class="secondary-button" :disabled="loading || busy" @click="load">查询最新列表</button><button v-else class="icon-button" aria-label="关闭提示" @click="actionError = ''"><AppIcon name="close" :size="16" /></button></div>
    <div v-if="loadError" class="media-feedback" role="alert"><span>{{ loadError }}{{ assets.length ? '，下方保留上次加载的数据。' : '' }}</span><button class="secondary-button" :disabled="loading || busy" @click="load">重新加载</button></div>

    <div v-if="loading" class="asset-grid" aria-busy="true"><div v-for="i in 8" :key="i" class="asset-card skeleton-card"><div class="skeleton" /></div></div>
    <div v-else-if="filtered.length" class="asset-grid">
      <article v-for="asset in filtered" :key="asset.id" class="asset-card">
        <button class="asset-preview asset-preview-button" :aria-label="`预览 ${asset.name}`" :disabled="!mediaAvailable(asset)" @click="preview = asset">
          <img v-if="asset.kind === 'image' && mediaAvailable(asset)" v-media-src="asset.thumbUrl || asset.url" :alt="asset.name" loading="lazy" />
          <span v-else class="asset-glyph"><AppIcon :name="asset.kind === 'audio' ? 'mic' : asset.kind === 'video' ? 'video' : 'file'" :size="26" /></span>
          <span class="badge" :class="asset.status">{{ statusLabel(asset.status) }}</span>
        </button>
        <div class="asset-body">
          <strong :title="asset.name">{{ asset.name }}</strong>
          <small>{{ sizeLabel(asset.size) }}<template v-if="asset.width"> · {{ asset.width }}×{{ asset.height }}</template></small>
          <small>上传于 {{ date(asset.createdAt) }}</small>
          <div class="asset-actions">
            <button class="media-action" :disabled="!mediaAvailable(asset)" @click="preview = asset">预览</button>
            <button v-if="asset.kind === 'image' || asset.kind === 'video'" class="icon-button favorite-action" :class="{ active: asset.favorited }" :aria-label="asset.favorited ? '取消收藏' : '收藏素材'" :aria-pressed="asset.favorited" :disabled="busy || uncertain || !mediaAvailable(asset)" @click="toggleFavorite(asset)"><AppIcon name="bookmark" :size="16" /></button>
            <button class="icon-button" aria-label="下载原文件" :disabled="Boolean(downloadingID) || !mediaAvailable(asset)" @click="download(asset)"><AppIcon name="download" :size="16" /></button>
            <button class="icon-button" aria-label="复制素材地址" :disabled="!mediaAvailable(asset)" @click="copyURL(asset)"><AppIcon name="link" :size="16" /></button>
            <button class="icon-button danger" :aria-label="`删除 ${asset.name}`" :disabled="busy || uncertain" @click="removeAsset(asset)"><AppIcon :name="mutationID === asset.id ? 'refresh' : 'trash'" :size="16" /></button>
          </div>
        </div>
      </article>
    </div>
    <div v-else-if="!loadError" class="empty-state">
      <span class="empty-orb"><AppIcon name="image" :size="23" /></span>
      <strong>{{ hasFilters ? '没有符合条件的素材' : '这里还没有素材' }}</strong>
      <p>{{ hasFilters ? '试试其他名称、格式或状态，或清除筛选。' : '上传图片、音频或文档后，可以在编辑器与工具里复用。' }}</p>
      <button v-if="hasFilters" class="secondary-button" @click="clearFilters">清除筛选</button>
      <button v-else class="primary-button" :disabled="busy || uncertain" @click="pickFile">上传第一个素材</button>
    </div>
    <AssetPreview :asset="preview" :downloading="Boolean(downloadingID)" :error="actionError" @close="preview = null" @download="download" />
  </div>
</template>

<style scoped src="./media/library.css"></style>
