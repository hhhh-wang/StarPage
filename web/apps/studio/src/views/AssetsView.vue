<script setup lang="ts">
import { computed, onMounted, ref } from "vue";

import AppIcon from "../components/AppIcon.vue";
import AssetPreview from "../components/AssetPreview.vue";
import {
  MEDIA_UPLOAD_ACCEPT, mediaAvailable, mediaDate as date, mediaSize as sizeLabel,
  mediaStatus as statusLabel, useMediaLibrary,
} from "../lib/media-library";
import type { Asset } from "../types";

const {
  assets, loading, loadError, actionError, uncertain, uploading, mutationID, downloadingID, busy,
  load, upload, remove: removeAsset, favorite: toggleFavorite, download, copyURL,
} = useMediaLibrary();
const types = [
  { key: "all", label: "全部" },
  { key: "image", label: "图片" },
  { key: "audio", label: "音频" },
  { key: "video", label: "视频" },
  { key: "file", label: "文件" },
] as const;
const search = ref("");
const status = ref("all");
const filter = ref<(typeof types)[number]["key"]>("all");
const preview = ref<Asset | null>(null);
const failedThumbnails = ref(new Set<string>());
const fileInput = ref<HTMLInputElement | null>(null);
const dragging = ref(false);
const uploadingName = ref("");

const filtered = computed(() => {
  const query = search.value.trim().toLowerCase();
  return assets.value.filter((asset) => {
    const kind = asset.kind === "document" ? "file" : asset.kind;
    return (filter.value === "all" || kind === filter.value) &&
      (status.value === "all" || asset.status === status.value) &&
      `${asset.name} ${asset.mimeType}`.toLowerCase().includes(query);
  });
});
const hasFilters = computed(() => filter.value !== "all" || status.value !== "all" || Boolean(search.value.trim()));
const hasList = computed(() => assets.value.length > 0 || (!loading.value && !loadError.value));
const isEmpty = computed(() => hasList.value && !assets.value.length && !hasFilters.value);
const totals = computed(() => ({
  count: assets.value.length,
  bytes: assets.value.reduce((sum, asset) => sum + asset.size, 0),
  pending: assets.value.filter((asset) => asset.status === "pending").length,
}));

function pickFile() {
  if (!busy.value && !uncertain.value) fileInput.value?.click();
}

function uploadFiles(files?: FileList | null) {
  dragging.value = false;
  if (busy.value || uncertain.value || !files?.length) return;
  if (files.length > 1) {
    actionError.value = "一次只能上传一个文件，请重新选择。";
    return;
  }
  uploadingName.value = files[0].name;
  return upload(files[0]);
}

function onFileChange(event: Event) {
  const input = event.target as HTMLInputElement;
  const result = uploadFiles(input.files);
  input.value = "";
  return result;
}

function clearFilters() {
  search.value = "";
  status.value = "all";
  filter.value = "all";
}

async function reload() {
  if (!(await load())) return;
  failedThumbnails.value.clear();
  const selected = preview.value;
  if (selected) preview.value = assets.value.find((asset) => asset.id === selected.id) ?? null;
}

function openPreview(asset: Asset) {
  if (!mediaAvailable(asset)) return;
  if (!uncertain.value) actionError.value = "";
  preview.value = asset;
}

onMounted(load);
</script>

<template>
  <div class="assets-view media-library library-page">
    <header class="page-heading">
      <div>
        <h2>素材库</h2>
        <dl class="asset-stats library-stats">
          <div><dt>素材总数</dt><dd>{{ hasList ? totals.count : '—' }}</dd></div>
          <div><dt>文件大小</dt><dd>{{ hasList ? sizeLabel(totals.bytes) : '—' }}</dd></div>
          <div><dt>待审核</dt><dd>{{ hasList ? totals.pending : '—' }}</dd></div>
        </dl>
      </div>
      <div class="heading-actions">
        <RouterLink class="secondary-button" to="/favorites"><AppIcon name="bookmark" :size="17" />我的收藏</RouterLink>
        <button class="secondary-button" :disabled="loading || busy" @click="reload"><AppIcon name="refresh" :size="16" />刷新</button>
      </div>
    </header>

    <div
      class="media-upload"
      :class="{ 'empty-state': isEmpty, 'is-dragging': dragging }"
      :aria-busy="uploading"
      @dragover.prevent="dragging = !busy && !uncertain"
      @dragleave="dragging = false"
      @drop.prevent="uploadFiles($event.dataTransfer?.files)"
    >
      <span class="media-art" aria-hidden="true" />
      <div class="upload-copy" id="asset-upload-info">
        <strong v-if="uploading" role="status">正在上传 {{ uploadingName }}</strong>
        <strong v-else-if="dragging">松开即可上传</strong>
        <strong v-else>{{ isEmpty ? '这里还没有素材' : '拖入或选择单个文件' }}</strong>
        <p>JPG、PNG、WebP、GIF、MP3、WAV、M4A、PDF、TXT、Markdown<span>单个文件最大 10 MB</span></p>
        <p v-if="isEmpty">可拖入文件上传，审核通过后可用于公开作品。</p>
      </div>
      <button class="primary-button" aria-describedby="asset-upload-info" :disabled="busy || uncertain" @click="pickFile">
        {{ uploading ? '上传中…' : isEmpty ? '上传第一个素材' : '上传素材' }}
      </button>
      <input ref="fileInput" type="file" hidden :accept="MEDIA_UPLOAD_ACCEPT" @change="onFileChange" />
    </div>

    <div v-if="actionError || uncertain" class="media-feedback" role="alert">
      <span>{{ actionError || '请先查询最新列表，核对上次操作的结果。' }}</span>
      <button v-if="uncertain" class="secondary-button" :disabled="loading || busy" @click="reload">查询最新列表</button>
      <button v-else class="icon-button" aria-label="关闭提示" @click="actionError = ''"><AppIcon name="close" :size="16" /></button>
    </div>
    <div v-if="loadError" class="media-feedback" role="alert">
      <span>{{ loadError }}{{ assets.length ? '，下方保留上次加载的数据。' : '' }}</span>
      <button class="secondary-button" :disabled="loading || busy" @click="reload">重新加载</button>
    </div>

    <div v-if="!isEmpty" class="works-toolbar media-toolbar">
      <div class="works-type-tabs" role="group" aria-label="素材类型">
        <button
          v-for="tab in types" :key="tab.key" :aria-pressed="filter === tab.key"
          :class="{ active: filter === tab.key }" @click="filter = tab.key"
        >{{ tab.label }}</button>
      </div>
      <div class="media-filter-controls">
        <label class="search-field">
          <AppIcon name="search" :size="17" />
          <input v-model="search" type="search" aria-label="搜索素材名称或格式" placeholder="搜索名称或格式" />
        </label>
        <select v-model="status" aria-label="素材审核状态">
          <option value="all">全部状态</option>
          <option value="ready">可用</option>
          <option value="pending">审核中</option>
          <option value="rejected">未通过</option>
        </select>
      </div>
    </div>
    <div v-if="loading || (hasFilters && filtered.length)" class="media-list-meta" role="status">
      <span>{{ loading ? '正在加载素材…' : `${filtered.length} 项匹配` }}</span>
      <button v-if="hasFilters" class="text-button" @click="clearFilters">清除条件</button>
    </div>

    <div v-if="loading && !assets.length" class="asset-grid" aria-busy="true">
      <div v-for="i in 6" :key="i" class="asset-card skeleton-card"><div class="skeleton" /></div>
    </div>
    <div v-else-if="filtered.length" class="asset-grid" :aria-busy="loading">
      <article v-for="asset in filtered" :key="asset.id" class="asset-card" :aria-busy="mutationID === asset.id">
        <button
          class="asset-preview asset-preview-button" :data-kind="asset.kind" :aria-label="`预览 ${asset.name}`"
          :disabled="!mediaAvailable(asset)" @click="openPreview(asset)"
        >
          <img
            v-if="asset.kind === 'image' && mediaAvailable(asset) && !failedThumbnails.has(asset.id)"
            v-media-src="asset.thumbUrl || asset.url" :alt="asset.name" loading="lazy" @error="failedThumbnails.add(asset.id)"
          />
          <span v-else-if="!mediaAvailable(asset)" class="asset-glyph"><AppIcon name="lock" :size="34" />暂不可预览</span>
          <span v-else-if="asset.kind === 'image'" class="asset-glyph"><AppIcon name="image" :size="34" />缩略图加载失败，点击查看原图</span>
          <span v-else class="asset-glyph">
            <AppIcon :name="asset.kind === 'audio' ? 'music' : asset.kind === 'video' ? 'video' : 'file'" :size="44" :stroke-width="1.5" />
            {{ asset.kind === 'audio' ? '音频' : asset.kind === 'video' ? '视频' : '文档' }}
          </span>
        </button>
        <div class="asset-body">
          <div class="asset-title">
            <strong :title="asset.name">{{ asset.name }}</strong>
            <span class="badge" :class="asset.status">{{ statusLabel(asset.status) }}</span>
          </div>
          <div class="asset-details">
            <span>{{ asset.mimeType }}</span>
            <span v-if="(asset.kind === 'image' || asset.kind === 'video') && asset.width && asset.height">{{ asset.width }} × {{ asset.height }}</span>
            <span>{{ sizeLabel(asset.size) }}</span>
          </div>
          <small>上传于 {{ date(asset.createdAt) }}</small>
          <div class="asset-actions">
            <button class="media-action" :disabled="!mediaAvailable(asset)" @click="openPreview(asset)"><AppIcon name="eye" :size="17" />预览</button>
            <button
              v-if="asset.kind === 'image' || asset.kind === 'video'" class="icon-button favorite-action"
              :class="{ active: asset.favorited }" :aria-pressed="asset.favorited"
              :aria-label="asset.favorited ? '取消收藏' : '收藏素材'" :title="asset.favorited ? '取消收藏' : '收藏素材'"
              :disabled="busy || uncertain || !mediaAvailable(asset)" @click="toggleFavorite(asset)"
            ><AppIcon name="bookmark" :size="17" /></button>
            <button
              class="icon-button" aria-label="下载原文件" title="下载原文件"
              :disabled="Boolean(downloadingID) || !mediaAvailable(asset)" :aria-busy="downloadingID === asset.id" @click="download(asset)"
            ><AppIcon :name="downloadingID === asset.id ? 'clock' : 'download'" :size="17" /></button>
            <button class="icon-button" aria-label="复制素材地址" title="复制素材地址" :disabled="!mediaAvailable(asset)" @click="copyURL(asset)">
              <AppIcon name="link" :size="17" />
            </button>
            <button class="icon-button danger" :aria-label="`删除 ${asset.name}`" title="删除素材" :disabled="busy || uncertain" @click="removeAsset(asset)">
              <AppIcon name="trash" :size="17" />
            </button>
          </div>
        </div>
      </article>
    </div>
    <div v-else-if="hasFilters && !loading && !loadError" class="empty-state filter-empty" role="status">
      <AppIcon name="search" :size="26" />
      <strong>没有符合条件的素材</strong>
      <p>试试其他名称、格式或状态，或清除筛选。</p>
      <button class="secondary-button" @click="clearFilters">清除筛选</button>
    </div>
    <AssetPreview
      :asset="preview" :downloading="Boolean(downloadingID)" :error="actionError"
      @close="preview = null" @download="download"
    />
  </div>
</template>

<style scoped src="./media/library.css"></style>
