<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from "vue";
import { ApiError, createRequestKey, formatApiError } from "@starpage/api-client";

import AppIcon from "../components/AppIcon.vue";
import AssetPreview from "../components/AssetPreview.vue";
import { api, SITE_BASE_URL, downloadPrivateFile } from "../lib/api";
import { mediaDate as date, mediaSize as bytes, mediaAvailable, mediaStatus } from "../lib/media-library";
import { useToastStore } from "../stores/toast";
import { useSessionStore } from "../stores/session";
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
type FavoriteSource = "publication" | "asset";

const toast = useToastStore();
const session = useSessionStore();
const pendingRemovals = new Map<string, string>();
const publications = ref<FavoritePublication[]>([]);
const assets = ref<Asset[]>([]);
const loading = ref(true);
const publicationError = ref("");
const assetError = ref("");
const actionError = ref("");
const uncertain = ref<FavoriteSource | null>(null);
const preview = ref<Asset | null>(null);
const previewError = ref("");
const downloading = ref(false);
let version = 0;
let disposed = false;
const removing = ref("");
const search = ref("");
const searchInput = ref<HTMLInputElement | null>(null);
const filter = ref<FavoriteFilter>("all");

const filterOptions: Array<{ key: FavoriteFilter; label: string; icon: string }> = [
  { key: "all", label: "全部", icon: "grid" },
  { key: "book", label: "星页", icon: "book" },
  { key: "image", label: "图片", icon: "image" },
  { key: "video", label: "视频", icon: "video" },
  { key: "card", label: "卡牌", icon: "cards" },
];

const query = computed(() => search.value.trim().toLowerCase());
const hasFilters = computed(() => filter.value !== "all" || Boolean(query.value));
const visiblePublications = computed(() => {
  return publications.value.filter((item) => {
    if (filter.value !== "all" && item.type !== filter.value) return false;
    if (!query.value) return true;
    return `${item.title} ${item.authorName} ${item.summary || ""}`.toLowerCase().includes(query.value);
  });
});

const visibleAssets = computed(() => {
  return assets.value.filter((item) => {
    if (filter.value !== "all" && item.kind !== filter.value) return false;
    if (!query.value) return true;
    return `${item.name} ${item.kind} ${item.mimeType}`.toLowerCase().includes(query.value);
  });
});

const totalCount = computed(() => publications.value.length + assets.value.length);
const resultCount = computed(() => visiblePublications.value.length + visibleAssets.value.length);
const loaded = computed(() => !loading.value && !publicationError.value && !assetError.value);
const isEmpty = computed(() => loaded.value && !totalCount.value);
const noMatches = computed(() => loaded.value && totalCount.value > 0 && !resultCount.value);
const removalDisabled = computed(() => loading.value || Boolean(removing.value || uncertain.value));
const resultLabel = computed(() => {
  if (loading.value) return totalCount.value ? "正在刷新…" : "正在加载…";
  if (!loaded.value) return totalCount.value ? `当前显示 ${resultCount.value} 项` : "收藏加载不完整";
  if (hasFilters.value && totalCount.value) return `匹配 ${resultCount.value} / ${totalCount.value} 项`;
  return `${totalCount.value} 项收藏`;
});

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
  if (publicationData.status === "fulfilled") {
    publications.value = publicationData.value;
    const visible = new Set(publicationData.value.map(item => item.id));
    for (const id of pendingRemovals.keys()) if (!visible.has(id)) pendingRemovals.delete(id);
  }
  if (assetData.status === "fulfilled") assets.value = assetData.value;
  const inspected = uncertain.value === "publication" ? publicationData : assetData;
  if (uncertain.value && inspected.status === "fulfilled") {
    actionError.value = "已读取最新收藏，请核对上次操作后继续。";
    uncertain.value = null;
  }
  loading.value = false;
}

function removePublicationFavorite(item: FavoritePublication) {
  return removeFavorite("publication", item.id, item.title);
}

function removeAssetFavorite(item: Asset) {
  return removeFavorite("asset", item.id, item.name);
}

async function removeFavorite(source: FavoriteSource, id: string, name: string) {
  if (removalDisabled.value || disposed || !session.user) return;
  const publication = source === "publication";
  const label = publication ? `《${name}》` : `素材「${name}」`;
  if (!window.confirm(`确认取消收藏${label}？`)) return;
  const current = ++version;
  removing.value = `${source}:${id}`;
  loading.value = false;
  actionError.value = "";
  try {
    const path = publication ? "community/publications" : "media/assets";
    const url = `/api/v1/${path}/${encodeURIComponent(id)}/favorite`;
    let headers: Record<string, string> | undefined;
    if (publication) {
      const key = pendingRemovals.get(id) || createRequestKey();
      pendingRemovals.set(id, key);
      headers = { "Idempotency-Key": key };
    }
    const result = await api.post<{ active: boolean }>(url, undefined, { headers });
    if (disposed || current !== version) return;
    if (typeof result?.active !== "boolean") throw new Error("收藏结果不完整。");
    if (publication) pendingRemovals.delete(id);
    if (result.active) {
      toast.info("服务器仍显示已收藏，请刷新确认后再操作。");
      return;
    }
    if (publication) publications.value = publications.value.filter(entry => entry.id !== id);
    else assets.value = assets.value.filter(entry => entry.id !== id);
    toast.info(publication ? "已取消作品收藏" : "已取消素材收藏");
  } catch (error) {
    if (disposed || current !== version) return;
    actionError.value = formatApiError(error);
    if (!(error instanceof ApiError) || error.commitUnconfirmed || error.status === 408 || error.status >= 500) {
      uncertain.value = source;
      actionError.value += " 请先刷新收藏列表核对结果，避免重复切换收藏状态。";
    } else if (publication) {
      pendingRemovals.delete(id);
    }
  } finally {
    if (current === version) removing.value = "";
  }
}

const siteBase = SITE_BASE_URL.replace(/\/$/, "");

function readerURL(item: FavoritePublication) {
  return `${siteBase}/read/${encodeURIComponent(item.id)}`;
}

function openAsset(item: Asset) {
  if (!mediaAvailable(item)) return;
  previewError.value = "";
  preview.value = item;
}

async function downloadAsset(item: Asset) {
  if (downloading.value || !mediaAvailable(item)) return;
  const owner = session.user?.id;
  const generation = session.generation;
  const current = () => !disposed && owner === session.user?.id && generation === session.generation;
  downloading.value = true;
  previewError.value = "";
  try {
    await downloadPrivateFile(item.url, item.name);
  } catch (error) {
    if (!current()) return;
    const message = formatApiError(error);
    if (preview.value?.id === item.id) previewError.value = message;
    else toast.error(message);
  } finally {
    if (current()) downloading.value = false;
  }
}

function typeLabel(type: string) {
  return filterOptions.find(option => option.key === type)?.label || type || "作品";
}

function clearFilters() {
  search.value = "";
  filter.value = "all";
}

watch([() => session.user?.id, () => session.generation], ([userID]) => {
  version++;
  pendingRemovals.clear();
  publications.value = [];
  assets.value = [];
  preview.value = null;
  previewError.value = "";
  downloading.value = false;
  removing.value = "";
  uncertain.value = null;
  publicationError.value = "";
  assetError.value = "";
  actionError.value = "";
  clearFilters();
  loading.value = Boolean(userID);
  if (userID) void load();
}, { immediate: true });

onBeforeUnmount(() => { disposed = true; version++; });
</script>

<template>
  <div class="favorites-view media-library">
    <header class="page-heading" :class="{ 'is-empty': isEmpty }">
      <div class="favorite-title">
        <h2>我的收藏</h2>
        <span role="status" aria-atomic="true">{{ resultLabel }}</span>
      </div>
      <div class="heading-actions">
        <label v-if="!isEmpty" class="search-field">
          <AppIcon name="search" :size="18" />
          <input
            ref="searchInput"
            v-model="search"
            type="search"
            aria-label="搜索收藏标题、作者或素材名称"
            placeholder="搜索标题、作者或素材名"
          />
        </label>
        <button class="secondary-button" :disabled="loading || Boolean(removing)" @click="load">
          <AppIcon name="refresh" :size="16" /> 刷新
        </button>
      </div>

      <div v-if="isEmpty" class="empty-state favorite-welcome">
        <strong>还没有收藏内容</strong>
        <p>在广场收藏喜欢的作品，或在素材库收藏常用的图片和视频。</p>
        <div class="heading-actions">
          <a class="primary-button" :href="siteBase + '/square'" target="_blank" rel="noopener noreferrer">
            <AppIcon name="book" :size="17" /> 去广场发现作品
          </a>
          <RouterLink class="secondary-button" to="/assets">
            <AppIcon name="image" :size="17" /> 打开素材库
          </RouterLink>
        </div>
      </div>
      <div v-else class="favorite-toolbar">
        <div class="favorite-tabs" role="group" aria-label="收藏类型">
          <button
            v-for="option in filterOptions"
            :key="option.key"
            :aria-pressed="filter === option.key"
            :class="{ active: filter === option.key }"
            @click="filter = option.key"
          >
            <AppIcon :name="option.icon" :size="16" /> {{ option.label }}
          </button>
        </div>
        <button
          v-if="hasFilters && !noMatches"
          class="text-button"
          aria-label="清除筛选"
          title="清除筛选"
          @click="clearFilters(); searchInput?.focus()"
        >
          <AppIcon name="close" :size="16" /><span>清除筛选</span>
        </button>
      </div>
      <div class="favorite-art" aria-hidden="true"></div>
    </header>

    <div v-if="actionError" class="media-feedback" :class="{ 'is-warning': uncertain }" role="alert">
      <span>{{ actionError }}</span>
      <button v-if="uncertain" class="secondary-button" :disabled="loading" @click="load">核对收藏状态</button>
      <button v-else class="icon-button" aria-label="关闭提示" @click="actionError = ''">
        <AppIcon name="close" :size="16" />
      </button>
    </div>
    <div v-if="publicationError" class="media-feedback is-warning" role="alert">
      <span>作品收藏暂未加载：{{ publicationError }}{{ publications.length ? "，已保留上次加载的作品。" : "" }}</span>
      <button class="secondary-button" :disabled="loading || Boolean(removing)" @click="load">重试</button>
    </div>
    <div v-if="assetError" class="media-feedback is-warning" role="alert">
      <span>素材收藏暂未加载：{{ assetError }}{{ assets.length ? "，已保留上次加载的素材。" : "" }}</span>
      <button class="secondary-button" :disabled="loading || Boolean(removing)" @click="load">重试</button>
    </div>

    <div v-if="loading && !totalCount" class="favorite-grid" aria-busy="true" aria-hidden="true">
      <div v-for="i in 4" :key="i" class="favorite-card skeleton-card">
        <div class="skeleton favorite-cover"></div>
        <div class="skeleton"></div>
        <div class="skeleton"></div>
      </div>
    </div>

    <section v-if="visiblePublications.length" class="favorite-section" aria-labelledby="favorite-publications">
      <div class="favorite-section-head">
        <h3 id="favorite-publications">公开作品</h3>
        <span>{{ visiblePublications.length }} 项</span>
        <a :href="siteBase + '/square'" target="_blank" rel="noopener noreferrer">
          去广场发现作品 <AppIcon name="chevron-right" :size="16" />
        </a>
      </div>
      <div class="favorite-grid">
        <article v-for="item in visiblePublications" :key="item.id" class="favorite-card">
          <a
            v-media-background="item.coverUrl"
            class="favorite-cover publication-cover"
            :href="readerURL(item)"
            target="_blank"
            rel="noopener noreferrer"
            :aria-label="`打开作品 ${item.title}`"
          >
            <span class="cover-placeholder"><AppIcon name="book" :size="30" /> 封面暂不可用</span>
          </a>
          <div class="favorite-body">
            <div class="favorite-meta">
              <span class="favorite-kind">{{ typeLabel(item.type) }}</span>
              <span v-if="item.ratio" class="favorite-ratio">{{ item.ratio }}</span>
              <span v-if="item.type === 'book' && item.pageCount > 0">{{ item.pageCount }} 页</span>
            </div>
            <strong :title="item.title">{{ item.title }}</strong>
            <small class="favorite-meta">
              <span class="favorite-author" :title="item.authorName">{{ item.authorName }}</span>
              <time :datetime="item.publishedAt">{{ date(item.publishedAt) }} 发布</time>
            </small>
            <p v-if="item.summary">{{ item.summary }}</p>
            <div class="favorite-actions">
              <a class="secondary-button small" :href="readerURL(item)" target="_blank" rel="noopener noreferrer">
                <AppIcon name="book" :size="16" /> 打开作品
              </a>
              <button
                class="ghost-button"
                :disabled="removalDisabled"
                :aria-busy="removing === 'publication:' + item.id"
                @click="removePublicationFavorite(item)"
              >
                <AppIcon name="bookmark" :size="16" /> {{ removing === 'publication:' + item.id ? '取消中…' : '取消收藏' }}
              </button>
            </div>
          </div>
        </article>
      </div>
    </section>

    <section v-if="visibleAssets.length" class="favorite-section" aria-labelledby="favorite-assets">
      <div class="favorite-section-head">
        <h3 id="favorite-assets">图片与视频素材</h3>
        <span>{{ visibleAssets.length }} 项</span>
        <RouterLink to="/assets">打开素材库 <AppIcon name="chevron-right" :size="16" /></RouterLink>
      </div>
      <div class="favorite-grid">
        <article v-for="item in visibleAssets" :key="item.id" class="favorite-card">
          <button
            class="favorite-cover asset-cover"
            :disabled="!mediaAvailable(item)"
            :aria-label="`预览素材 ${item.name}`"
            @click="openAsset(item)"
          >
            <span v-if="!mediaAvailable(item)" class="cover-placeholder">
              <AppIcon name="eye-off" :size="28" /> 暂不可预览
            </span>
            <img v-else-if="item.kind === 'image'" v-media-src="item.thumbUrl || item.url" :alt="item.name" loading="lazy" />
            <span v-else class="favorite-video-placeholder cover-placeholder">
              <AppIcon name="play" :size="30" /> 点击播放
            </span>
          </button>
          <div class="favorite-body">
            <div class="favorite-meta">
              <span class="favorite-kind">{{ typeLabel(item.kind) }}</span>
              <span class="favorite-asset-status" :class="item.status">{{ mediaStatus(item.status) }}</span>
            </div>
            <strong :title="item.name">{{ item.name }}</strong>
            <small class="favorite-meta">
              <span>{{ item.mimeType }}</span>
              <span>{{ bytes(item.size) }}</span>
              <span v-if="item.width && item.height">{{ item.width }}×{{ item.height }}</span>
            </small>
            <time class="favorite-meta" :datetime="item.createdAt">上传于 {{ date(item.createdAt) }}</time>
            <div class="favorite-actions">
              <button class="secondary-button small" :disabled="!mediaAvailable(item)" @click="openAsset(item)">
                <AppIcon :name="item.kind === 'video' ? 'play' : 'eye'" :size="16" /> 预览
              </button>
              <button
                class="ghost-button"
                :disabled="removalDisabled"
                :aria-busy="removing === 'asset:' + item.id"
                @click="removeAssetFavorite(item)"
              >
                <AppIcon name="bookmark" :size="16" /> {{ removing === 'asset:' + item.id ? '取消中…' : '取消收藏' }}
              </button>
            </div>
          </div>
        </article>
      </div>
    </section>

    <div v-if="noMatches" class="empty-state">
      <span class="empty-orb"><AppIcon name="search" :size="24" /></span>
      <strong>没有匹配的收藏</strong>
      <p>换一个标题、作者、素材名或类型试试。</p>
      <button class="primary-button" @click="clearFilters(); searchInput?.focus()">清除筛选</button>
    </div>
    <AssetPreview
      :asset="preview"
      :downloading="downloading"
      :error="previewError"
      @close="preview = null"
      @download="downloadAsset"
    />
  </div>
</template>

<style scoped>
.favorites-view {
  container-type: inline-size;
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: clamp(18px, 2vw, 26px);
  color: var(--sp-ink);
}

.page-heading {
  display: grid;
  grid-template-areas: "title art" "actions art" "filters art";
  grid-template-columns: minmax(0, 1fr) clamp(180px, 27%, 282px);
  align-items: center;
  gap: 14px 24px;
  margin: 0;
  padding: clamp(16px, 2.4cqi, 28px);
  background: var(--surface);
  border: 1px solid var(--sp-line);
  border-radius: var(--radius-md);
}
.favorite-title {
  grid-area: title;
  display: flex;
  flex-wrap: wrap;
  align-items: baseline;
  gap: 4px 14px;
  color: var(--sp-secondary);
  font-size: var(--text-sm);
}
.favorite-title h2 {
  color: var(--sp-ink);
  font-size: clamp(26px, 3.4cqi, 32px);
  font-weight: 700;
  letter-spacing: 0;
  line-height: 1.35;
}
.favorite-art {
  grid-area: art;
  width: 100%;
  aspect-ratio: 3 / 2;
  border-radius: 12px;
  background: var(--sp-paper) url("@starpage/ui/art/shelf.webp") center / cover no-repeat;
}
.page-heading > .heading-actions {
  grid-area: actions;
  flex-wrap: nowrap;
  max-width: 580px;
}
.search-field {
  flex: 1;
  gap: 10px;
  min-width: 0;
  height: var(--control-height);
  padding: 0 14px;
  color: var(--sp-secondary);
  background: var(--sp-canvas);
  border: 1px solid var(--sp-line);
  border-radius: var(--radius-sm);
}
.search-field input { padding: 0; color: var(--sp-ink); font-size: var(--text-sm); }
.search-field input::placeholder { color: var(--sp-secondary); }
.search-field:focus-within { background: var(--surface); }
.search-field:focus-within, .favorites-view :is(a, button):focus-visible {
  outline: 2px solid var(--sp-accent);
  outline-offset: 3px;
}
.favorite-toolbar {
  grid-area: filters;
  display: flex;
  align-items: center;
  gap: 10px;
}
.favorite-tabs {
  flex: 1;
  display: grid;
  grid-template-columns: repeat(5, minmax(0, 1fr));
  gap: 4px;
  max-width: 426px;
}
.favorite-tabs button {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 6px;
  min-height: 40px;
  padding: 0;
  border: 0;
  border-radius: var(--radius-sm);
  background: transparent;
  color: var(--sp-ink-soft);
  font-size: var(--text-sm);
  cursor: pointer;
}
.favorite-tabs button:hover { background: var(--sp-accent-soft); }
.favorite-tabs button.active { color: white; background: var(--sp-accent); font-weight: 600; }
.favorite-toolbar .text-button { min-width: 40px; min-height: 40px; font-size: 13px; color: var(--sp-accent-active); }

.media-feedback {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 10px 16px;
  padding: 12px 16px;
  border-radius: var(--radius-md);
  color: var(--sp-ink-soft);
  background: var(--sp-accent-soft);
  font-size: var(--text-sm);
  line-height: 1.7;
}
.media-feedback.is-warning { background: var(--rose-soft); color: #8b304a; }
.media-feedback > span { flex: 1 1 200px; overflow-wrap: anywhere; }
.media-feedback .icon-button { width: 40px; height: 40px; }
.favorites-view button:disabled { cursor: not-allowed; }
.favorites-view button:disabled:not(.asset-cover) { opacity: .55; }

.favorite-section-head {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 4px 10px;
  margin-bottom: 12px;
  font-size: 13px;
  color: var(--sp-secondary);
}
.favorite-section-head h3 {
  display: flex;
  align-items: center;
  gap: 10px;
  margin: 0;
  color: var(--sp-ink);
  font-size: clamp(18px, 2.4cqi, 21px);
}
.favorite-section-head h3::before {
  content: "";
  width: 13px;
  height: 19px;
  background: var(--sp-sun);
  clip-path: polygon(0 0, 100% 0, 100% 100%, 50% 76%, 0 100%);
}
.favorite-section-head::after { content: ""; flex: 1; height: 1px; background: var(--sp-line); }
.favorite-section-head a {
  order: 1;
  display: inline-flex;
  align-items: center;
  gap: 4px;
  min-height: 40px;
  margin-left: auto;
  color: var(--sp-accent-active);
}
.favorite-section-head a:hover, .favorite-toolbar .text-button:hover { text-decoration: underline; }
.favorite-grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(min(100%, 232px), 1fr));
  gap: 18px;
}
.favorite-card {
  display: flex;
  flex-direction: column;
  gap: 16px;
  min-width: 0;
  padding: 10px;
  border: 1px solid var(--sp-line);
  border-radius: var(--radius-md);
  background: var(--surface);
  box-shadow: 0 2px 4px rgb(23 38 69 / 3%);
}
.favorite-card:hover, .favorite-card:focus-within { border-color: var(--sp-line-strong); box-shadow: var(--sp-shadow); }
.favorite-cover {
  position: relative;
  display: grid;
  place-items: center;
  width: 100%;
  aspect-ratio: 4 / 3;
  padding: 0;
  border: 0;
  border-radius: var(--radius-sm);
  background: var(--sp-canvas) center / cover no-repeat;
  color: var(--sp-secondary);
  cursor: pointer;
}
.publication-cover {
  border-radius: 5px 10px 10px 5px;
  box-shadow: 0 2px var(--surface), 0 3px var(--sp-line-strong), 0 5px var(--surface), 0 6px var(--sp-line);
}
.favorite-cover img {
  position: absolute;
  inset: 0;
  width: 100%;
  height: 100%;
  object-fit: cover;
  border-radius: inherit;
  overflow-wrap: anywhere;
}
.cover-placeholder { display: grid; justify-items: center; gap: 8px; font-size: var(--text-sm); }
.publication-cover:not([data-media-state="empty"], [data-media-state="error"]) .cover-placeholder { display: none; }
.favorite-video-placeholder { color: var(--sp-accent-active); }
.favorite-body {
  display: flex;
  flex-direction: column;
  flex: 1;
  min-width: 0;
  gap: 6px;
  padding: 0 5px 4px;
  overflow-wrap: anywhere;
}
.favorite-meta {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 3px 12px;
  color: var(--sp-secondary);
  font-size: 13px;
  line-height: 1.6;
}
.favorite-kind { color: var(--sp-accent-active); font-weight: 600; }
.favorite-asset-status { color: #93334e; }
.favorite-asset-status.ready { color: #116c5b; }
.favorite-asset-status.pending { color: #855306; }
.favorite-author { max-width: 100%; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.favorite-body > strong, .favorite-body p {
  display: -webkit-box;
  overflow: hidden;
  -webkit-box-orient: vertical;
  -webkit-line-clamp: 2;
}
.favorite-body > strong { font-size: 17px; line-height: 1.5; }
.favorite-body p { margin: 0; color: var(--sp-ink-soft); font-size: var(--text-sm); line-height: 1.7; }
.favorite-actions {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 6px;
  flex-wrap: wrap;
  margin-top: auto;
  padding-top: 8px;
}
.favorite-actions :is(.secondary-button, .ghost-button) {
  min-height: 40px;
  gap: 6px;
  padding: 0 8px;
  font-size: var(--text-sm);
  border-radius: var(--radius-sm);
}
.favorite-actions .secondary-button { border-color: transparent; background: var(--sp-accent-soft); color: var(--sp-accent-active); }
.favorite-actions .secondary-button:hover:not(:disabled) { background: var(--sp-accent); color: white; }
.favorite-actions .ghost-button:hover:not(:disabled) { color: #93334e; background: var(--rose-soft); }

.skeleton-card .skeleton { background: var(--sp-line); }
.skeleton-card .skeleton:not(.favorite-cover) { width: 86%; height: 16px; }
.skeleton-card .skeleton:last-child { width: 56%; margin-bottom: 18px; }
.empty-state { gap: 12px; background: var(--surface); border: 1px solid var(--sp-line); color: var(--sp-secondary); }
.empty-state strong { font-size: 19px; }
.empty-state p { font-size: var(--text-sm); }
.page-heading.is-empty {
  grid-template-columns: minmax(0, 1fr) auto 36%;
  grid-template-areas: "title actions art" "welcome welcome art";
}
.favorite-welcome {
  grid-area: welcome;
  min-height: 0;
  place-content: center start;
  justify-items: start;
  text-align: left;
  padding: 0;
  border: 0;
}
.favorite-welcome p { margin: 0; }
.favorite-welcome .heading-actions { margin-top: 6px; }

@container (min-width: 480px) {
  .favorite-card:only-child {
    grid-column: 1 / -1;
    display: grid;
    grid-template-columns: clamp(194px, 25%, 276px) minmax(0, 1fr);
    align-items: center;
    gap: 24px;
    padding: 16px;
  }
  .favorite-card:only-child .favorite-actions { justify-content: flex-start; gap: 12px; }
}
@container (max-width: 800px) {
  .favorite-toolbar .text-button span { display: none; }
}
@container (max-width: 664px) {
  .page-heading {
    grid-template-columns: minmax(0, 1fr) 25%;
    grid-template-areas: "title art" "actions actions" "filters filters";
    gap: 12px;
  }
  .page-heading.is-empty {
    grid-template-columns: minmax(0, 1fr) auto;
    grid-template-areas: "title actions" "art art" "welcome welcome";
    gap: 20px 10px;
  }
  .is-empty .favorite-art { max-width: 360px; justify-self: center; }
  .favorite-welcome { justify-items: center; text-align: center; }
  .favorite-welcome .heading-actions { justify-content: center; }
  .favorite-tabs { max-width: none; }
}
@container (max-width: 430px) {
  .favorite-tabs .app-icon { display: none; }
  .search-field { padding-inline: 10px; gap: 6px; }
  .page-heading .secondary-button { padding-inline: 12px; }
  .favorite-section-head { column-gap: 6px; }
  .favorite-section-head h3 { gap: 6px; }
}
@media (prefers-reduced-motion: reduce) {
  .skeleton::after { animation: none; }
}
</style>
