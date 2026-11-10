<script setup lang="ts">
import { computed, onMounted, ref } from "vue";
import { formatApiError } from "@starpage/api-client";

import AppIcon from "../components/AppIcon.vue";
import { api } from "../lib/api";
import { useToastStore } from "../stores/toast";
import type { Asset } from "../types";

const toast = useToastStore();
const assets = ref<Asset[]>([]);
const loading = ref(true);
const uploading = ref(false);
const favoriting = ref("");
const filter = ref<"all" | "image" | "audio" | "video" | "file">("all");
const fileInput = ref<HTMLInputElement | null>(null);

const filtered = computed(() =>
  filter.value === "all" ? assets.value : assets.value.filter((asset) => asset.kind === filter.value),
);
const totals = computed(() => ({
  count: assets.value.length,
  bytes: assets.value.reduce((sum, asset) => sum + asset.size, 0),
  pending: assets.value.filter((asset) => asset.status === "pending").length,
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
  if (file.size > 10 * 1024 * 1024) {
    toast.error("单个文件不能超过 10MB");
    return;
  }
  uploading.value = true;
  try {
    await api.upload<Asset>("/api/v1/media/uploads", file);
    toast.success("素材已上传，审核通过后可用于公开作品");
    await load();
  } catch (error) {
    toast.error(formatApiError(error));
  } finally {
    uploading.value = false;
  }
}

async function removeAsset(asset: Asset) {
  if (!window.confirm(`确认删除「${asset.name}」？被作品引用的素材无法删除。`)) return;
  try {
    await api.delete(`/api/v1/media/assets/${asset.id}`);
    toast.success("素材已删除");
    await load();
  } catch (error) {
    toast.error(formatApiError(error));
  }
}

async function copyURL(asset: Asset) {
  try {
    await navigator.clipboard.writeText(asset.url);
    toast.success("素材地址已复制");
  } catch {
    toast.error("复制失败，请手动选择地址");
  }
}

async function toggleFavorite(asset: Asset) {
  if (!["image", "video"].includes(asset.kind) || favoriting.value) return;
  favoriting.value = asset.id;
  try {
    const result = await api.post<{ active: boolean }>(`/api/v1/media/assets/${asset.id}/favorite`);
    asset.favorited = result.active;
    toast.success(result.active ? "已加入素材收藏" : "已取消素材收藏");
  } catch (error) {
    toast.error(formatApiError(error));
  } finally {
    favoriting.value = "";
  }
}

function sizeLabel(bytes: number) {
  if (bytes < 1024) return `${bytes} B`;
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(0)} KB`;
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
  <div class="assets-view">
    <div class="page-heading">
      <div><p class="eyebrow">MEDIA LIBRARY</p><h2>素材库</h2><p>上传的图片、音频与文件都在这里；被作品引用的素材不会被误删。</p></div>
      <div class="heading-actions">
        <button class="secondary-button" :disabled="loading" @click="load"><AppIcon name="refresh" :size="16" /> 刷新</button>
        <button class="primary-button" :disabled="uploading" @click="pickFile"><AppIcon name="upload" :size="16" /> {{ uploading ? "上传中…" : "上传素材" }}</button>
        <input ref="fileInput" type="file" hidden accept="image/*,audio/*,video/*,.pdf,.txt,.md" @change="onFileChange" />
      </div>
    </div>

    <div class="asset-stats">
      <article><span>素材总数</span><strong>{{ totals.count }}</strong><small>全部类型</small></article>
      <article><span>占用空间</span><strong>{{ sizeLabel(totals.bytes) }}</strong><small>单文件上限 10MB</small></article>
      <article><span>待审核</span><strong>{{ totals.pending }}</strong><small>通过后可用于公开作品</small></article>
    </div>

    <div class="works-toolbar">
      <div class="works-type-tabs">
        <button v-for="tab in [{ key: 'all', label: '全部' }, { key: 'image', label: '图片' }, { key: 'audio', label: '音频' }, { key: 'video', label: '视频' }, { key: 'file', label: '文件' }]" :key="tab.key" :class="{ active: filter === tab.key }" @click="filter = tab.key as typeof filter">{{ tab.label }}</button>
      </div>
    </div>

    <div v-if="loading" class="asset-grid"><div v-for="i in 8" :key="i" class="asset-card skeleton-card"><div class="skeleton" /></div></div>
    <div v-else-if="filtered.length" class="asset-grid">
      <article v-for="asset in filtered" :key="asset.id" class="asset-card">
        <div class="asset-preview">
          <img v-if="asset.kind === 'image'" :src="asset.thumbUrl || asset.url" :alt="asset.name" loading="lazy" />
          <span v-else class="asset-glyph"><AppIcon :name="asset.kind === 'audio' ? 'mic' : asset.kind === 'video' ? 'video' : 'file'" :size="26" /></span>
          <span class="badge" :class="asset.status">{{ statusLabel(asset.status) }}</span>
        </div>
        <div class="asset-body">
          <strong :title="asset.name">{{ asset.name }}</strong>
          <small>{{ asset.mimeType }} · {{ sizeLabel(asset.size) }}<template v-if="asset.width"> · {{ asset.width }}×{{ asset.height }}</template></small>
          <small>{{ date(asset.createdAt) }}</small>
          <div class="asset-actions">
            <button v-if="asset.kind === 'image' || asset.kind === 'video'" class="icon-button mini favorite-action" :class="{ active: asset.favorited }" :title="asset.favorited ? '取消收藏' : '收藏素材'" :disabled="favoriting === asset.id" @click="toggleFavorite(asset)"><AppIcon name="bookmark" :size="14" /></button>
            <button class="icon-button mini" title="复制地址" @click="copyURL(asset)"><AppIcon name="link" :size="14" /></button>
            <button class="icon-button mini danger" title="删除" @click="removeAsset(asset)"><AppIcon name="trash" :size="14" /></button>
          </div>
        </div>
      </article>
    </div>
    <div v-else class="empty-state">
      <span class="empty-orb"><AppIcon name="image" :size="23" /></span>
      <strong>这里还没有素材</strong>
      <p>上传图片、音频或文件后，可以在编辑器与工具里复用。</p>
      <button class="primary-button" @click="pickFile">上传第一个素材</button>
    </div>
  </div>
</template>

<style scoped>
.favorite-action.active { color: #6b477f; background: #f1e8f7; }
</style>
