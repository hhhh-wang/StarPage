<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from "vue";
import { ApiError, formatApiError } from "@starpage/api-client";

import AppIcon from "../components/AppIcon.vue";
import AssetPreview from "../components/AssetPreview.vue";
import { api, SITE_BASE_URL, downloadPrivateFile } from "../lib/api";
import { mediaDate as date, mediaSize as bytes, mediaAvailable } from "../lib/media-library";
import { useToastStore } from "../stores/toast";
import type { Asset } from "../types";

type FavoritePublication = {
  id: string;
  workId: string;
  type: string;
  title: string;
  summary: string;
  authorName: string;
  coverUrl: string;
  ratio: string;
  pageCount: number;
  likeCount: number;
  viewCount: number;
  publishedAt: string;
  liked: boolean;
  favorited: boolean;
};

type FavoriteFilter = "all" | "book" | "video" | "image" | "card";

const toast = useToastStore();
const publications = ref<FavoritePublication[]>([]);
const assets = ref<Asset[]>([]);
const loading = ref(true);
const publicationError = ref("");
const assetError = ref("");
const actionError = ref("");
const uncertain = ref(false);
const preview = ref<Asset | null>(null);
const downloading = ref(false);
let version = 0;
let disposed = false;
const removing = ref("");
const search = ref("");
const filter = ref<FavoriteFilter>("all");

const filterOptions: Array<{ key: FavoriteFilter; label: string }> = [
  { key: "all", label: "全部" },
  { key: "book", label: "星页" },
  { key: "image", label: "图片" },
  { key: "video", label: "视频" },
  { key: "card", label: "卡牌" },
];

const visiblePublications = computed(() => {
  const query = search.value.trim().toLowerCase();
  return publications.value.filter((item) => {
    if (filter.value !== "all" && item.type !== filter.value) return false;
    if (!query) return true;
    return `${item.title} ${item.authorName} ${item.summary}`.toLowerCase().includes(query);
  });
});

const visibleAssets = computed(() => {
  const query = search.value.trim().toLowerCase();
  return assets.value.filter((item) => {
    if (filter.value === "book" || filter.value === "card") return false;
    if (filter.value === "image" && item.kind !== "image") return false;
    if (filter.value === "video" && item.kind !== "video") return false;
    if (!query) return true;
    return `${item.name} ${item.kind} ${item.mimeType}`.toLowerCase().includes(query);
  });
});

const resultCount = computed(() => visiblePublications.value.length + visibleAssets.value.length);

async function load() {
  if (disposed || removing.value) return;
  const current = ++version;
  loading.value = true;
  const [publicationData, assetData] = await Promise.allSettled([
    api.get<FavoritePublication[]>("/api/v1/community/favorites"),
    api.get<Asset[]>("/api/v1/media/favorites"),
  ]);
  if (disposed || current !== version) return;
  publicationError.value = publicationData.status === "rejected" ? formatApiError(publicationData.reason) : "";
  assetError.value = assetData.status === "rejected" ? formatApiError(assetData.reason) : "";
  if (publicationData.status === "fulfilled") publications.value = publicationData.value;
  if (assetData.status === "fulfilled") assets.value = assetData.value;
  if (publicationData.status === "fulfilled" && assetData.status === "fulfilled") {
    if (uncertain.value) actionError.value = "已读取最新收藏，请核对上次操作后继续。";
    uncertain.value = false;
  }
  loading.value = false;
}

async function removePublicationFavorite(item: FavoritePublication) {
  if (removing.value || uncertain.value || disposed) return;
  if (!window.confirm(`确认取消收藏《${item.title}》？`)) return;
  removing.value = `publication:${item.id}`;
  version++; loading.value = false; actionError.value = "";
  try {
    const result = await api.post<{ active: boolean }>(`/api/v1/community/publications/${item.id}/favorite`);
    if (disposed) return;
    if (!result.active) publications.value = publications.value.filter((entry) => entry.id !== item.id);
    toast.info(result.active ? "服务器仍显示已收藏，请刷新确认后再操作。" : "已取消作品收藏");
  } catch (error) {
    if (!disposed) mutationFailure(error);
  } finally {
    removing.value = "";
  }
}

async function removeAssetFavorite(item: Asset) {
  if (removing.value || uncertain.value || disposed) return;
  if (!window.confirm(`确认取消收藏素材「${item.name}」？`)) return;
  removing.value = `asset:${item.id}`;
  version++; loading.value = false; actionError.value = "";
  try {
    const result = await api.post<{ active: boolean }>(`/api/v1/media/assets/${item.id}/favorite`);
    if (disposed) return;
    if (!result.active) assets.value = assets.value.filter((entry) => entry.id !== item.id);
    toast.info(result.active ? "服务器仍显示已收藏，请刷新确认后再操作。" : "已取消素材收藏");
  } catch (error) {
    if (!disposed) mutationFailure(error);
  } finally {
    removing.value = "";
  }
}

function readerURL(item: FavoritePublication) { return `${SITE_BASE_URL.replace(/\/$/, "")}/read/${encodeURIComponent(item.id)}`; }

function openAsset(item: Asset) {
  if (mediaAvailable(item)) { actionError.value = ""; preview.value = item; }
}

function mutationFailure(error: unknown) {
  actionError.value = formatApiError(error);
  uncertain.value = !(error instanceof ApiError) || error.commitUnconfirmed;
  if (uncertain.value) actionError.value += " 请先刷新收藏列表核对结果，避免重复切换收藏状态。";
}

async function downloadAsset(item: Asset) {
  if (downloading.value || !mediaAvailable(item)) return;
  downloading.value = true;
  actionError.value = "";
  try { await downloadPrivateFile(item.url, item.name); }
  catch (error) { actionError.value = formatApiError(error); }
  finally { downloading.value = false; }
}

function typeLabel(type: string) {
  return ({ book: "星页", video: "视频", image: "图片", card: "卡牌" } as Record<string, string>)[type] || type;
}

function clearFilters() {
  search.value = "";
  filter.value = "all";
}

onMounted(load);
onBeforeUnmount(() => { disposed = true; version++; });
</script>

<template>
  <div class="favorites-view media-library">
    <div class="page-heading">
      <div><p class="eyebrow">灵感收藏</p><h2>我的收藏</h2><p>回看喜欢的作品，整理可以复用的图片与视频素材。</p></div>
      <div class="heading-actions">
        <label class="search-field">
          <AppIcon name="search" :size="16" />
          <input v-model="search" type="search" aria-label="搜索收藏标题、作者或素材名称" placeholder="搜索标题、作者或素材名" />
        </label>
        <button class="secondary-button" :disabled="loading || Boolean(removing)" @click="load"><AppIcon name="refresh" :size="16" /> 刷新</button>
      </div>
    </div>

    <div class="favorite-toolbar">
      <div class="favorite-tabs" role="group" aria-label="收藏类型">
        <button v-for="option in filterOptions" :key="option.key" :aria-pressed="filter === option.key" :class="{ active: filter === option.key }" @click="filter = option.key">{{ option.label }}</button>
      </div>
      <span>{{ loading ? '正在加载…' : `${resultCount} 项收藏` }}</span>
    </div>
    <div v-if="actionError" class="media-feedback" role="alert"><span>{{ actionError }}</span><button v-if="uncertain" class="secondary-button" :disabled="loading" @click="load">核对收藏状态</button><button v-else class="icon-button" aria-label="关闭提示" @click="actionError = ''"><AppIcon name="close" :size="16" /></button></div>
    <div v-if="publicationError" class="media-feedback" role="alert"><span>作品收藏暂未加载：{{ publicationError }}</span><button class="secondary-button" :disabled="loading" @click="load">重试</button></div>
    <div v-if="assetError" class="media-feedback" role="alert"><span>素材收藏暂未加载：{{ assetError }}</span><button class="secondary-button" :disabled="loading" @click="load">重试</button></div>

    <div v-if="loading" class="favorite-grid" aria-busy="true">
      <div v-for="i in 6" :key="i" class="favorite-card skeleton-card"><div class="skeleton" /></div>
    </div>
    <template v-else>
      <section v-if="visiblePublications.length" class="favorite-section">
        <div class="favorite-section-head"><h3>公开作品</h3><span>{{ visiblePublications.length }} 项</span></div>
        <div class="favorite-grid">
          <article v-for="item in visiblePublications" :key="item.id" class="favorite-card">
            <a class="favorite-cover" :href="readerURL(item)" target="_blank" rel="noopener noreferrer" :aria-label="`打开作品 ${item.title}`" v-media-background="item.coverUrl">
              <span class="favorite-ratio">{{ item.ratio }}</span>
              <span class="favorite-kind">{{ typeLabel(item.type) }}</span>
            </a>
            <div class="favorite-body">
              <strong :title="item.title">{{ item.title }}</strong>
              <small>{{ item.authorName }} · {{ typeLabel(item.type) }} · {{ date(item.publishedAt) }} 发布</small>
              <p>{{ item.summary }}</p>
              <div class="favorite-actions">
                <a class="secondary-button small" :href="readerURL(item)" target="_blank" rel="noopener noreferrer"><AppIcon name="book" :size="16" /> 打开作品</a>
                <button class="ghost-button" :disabled="Boolean(removing) || uncertain" @click="removePublicationFavorite(item)"><AppIcon name="bookmark" :size="16" /> 取消收藏</button>
              </div>
            </div>
          </article>
        </div>
      </section>

      <section v-if="visibleAssets.length" class="favorite-section">
        <div class="favorite-section-head"><h3>图片与视频素材</h3><span>{{ visibleAssets.length }} 项</span></div>
        <div class="favorite-grid">
          <article v-for="item in visibleAssets" :key="item.id" class="favorite-card">
            <button class="favorite-cover asset-cover" :disabled="!mediaAvailable(item)" :aria-label="`预览素材 ${item.name}`" @click="openAsset(item)">
              <img v-if="item.kind === 'image'" v-media-src="item.thumbUrl || item.url" :alt="item.name" loading="lazy" />
              <span v-else class="favorite-video-placeholder"><AppIcon name="video" :size="36" />点击播放</span>
              <span class="favorite-kind">{{ item.kind === "image" ? "图片" : "视频" }}</span>
              <span class="favorite-asset-status" :class="item.status">{{ item.status === "ready" ? "可用" : item.status === "pending" ? "审核中" : "未通过" }}</span>
            </button>
            <div class="favorite-body">
              <strong :title="item.name">{{ item.name }}</strong>
              <small>{{ item.mimeType }} · {{ bytes(item.size) }}<template v-if="item.width"> · {{ item.width }}×{{ item.height }}</template></small>
              <p>上传于 {{ date(item.createdAt) }}。可预览或下载原文件。</p>
              <div class="favorite-actions">
                <button class="secondary-button small" :disabled="!mediaAvailable(item)" @click="openAsset(item)"><AppIcon name="image" :size="16" /> 预览</button>
                <button class="ghost-button" :disabled="Boolean(removing) || uncertain" @click="removeAssetFavorite(item)"><AppIcon name="bookmark" :size="16" /> 取消收藏</button>
              </div>
            </div>
          </article>
        </div>
      </section>

      <div v-if="!resultCount && !publicationError && !assetError" class="empty-state">
        <span class="empty-orb"><AppIcon name="bookmark" :size="23" /></span>
        <template v-if="publications.length || assets.length">
          <strong>没有匹配的收藏</strong>
          <p>换一个标题、作者、素材名或类型试试。</p>
          <button class="primary-button" @click="clearFilters">清除筛选</button>
        </template>
        <template v-else>
          <strong>还没有收藏内容</strong>
          <p>去广场收藏作品，或在素材库收藏自己的图片和视频。</p>
          <div class="heading-actions"><a class="primary-button" :href="`${SITE_BASE_URL}/square`" target="_blank" rel="noopener noreferrer">去广场发现作品</a><RouterLink class="secondary-button" to="/assets">打开素材库</RouterLink></div>
        </template>
      </div>
    </template>
    <AssetPreview :asset="preview" :downloading="downloading" :error="actionError" @close="preview = null" @download="downloadAsset" />
  </div>
</template>

<style scoped src="./media/library.css"></style>
