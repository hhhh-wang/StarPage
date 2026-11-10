<script setup lang="ts">
import { computed, onMounted, ref } from "vue";
import { useRouter } from "vue-router";
import { formatApiError } from "@starpage/api-client";

import AppIcon from "../components/AppIcon.vue";
import { api } from "../lib/api";
import { useToastStore } from "../stores/toast";
import type { Asset } from "../types";

const SITE_BASE_URL = (import.meta.env.VITE_SITE_BASE_URL as string | undefined) ?? "http://localhost:3000";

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

type FavoriteFilter = "all" | "book" | "video" | "image";

const router = useRouter();
const toast = useToastStore();
const publications = ref<FavoritePublication[]>([]);
const assets = ref<Asset[]>([]);
const loading = ref(true);
const removing = ref("");
const search = ref("");
const filter = ref<FavoriteFilter>("all");

const filterOptions: Array<{ key: FavoriteFilter; label: string }> = [
  { key: "all", label: "全部" },
  { key: "book", label: "绘本" },
  { key: "image", label: "图片" },
  { key: "video", label: "视频" },
];

const visiblePublications = computed(() => {
  const query = search.value.trim().toLowerCase();
  return publications.value.filter((item) => {
    if (filter.value === "book" && item.type !== "book") return false;
    if (filter.value === "video" && item.type !== "video") return false;
    if (filter.value === "image") return false;
    if (!query) return true;
    return `${item.title} ${item.authorName} ${item.summary}`.toLowerCase().includes(query);
  });
});

const visibleAssets = computed(() => {
  const query = search.value.trim().toLowerCase();
  return assets.value.filter((item) => {
    if (filter.value === "book") return false;
    if (filter.value === "image" && item.kind !== "image") return false;
    if (filter.value === "video" && item.kind !== "video") return false;
    if (!query) return true;
    return `${item.name} ${item.kind} ${item.mimeType}`.toLowerCase().includes(query);
  });
});

const resultCount = computed(() => visiblePublications.value.length + visibleAssets.value.length);

async function load() {
  loading.value = true;
  try {
    const [publicationData, assetData] = await Promise.all([
      api.get<FavoritePublication[]>("/api/v1/community/favorites"),
      api.get<Asset[]>("/api/v1/media/favorites"),
    ]);
    publications.value = publicationData;
    assets.value = assetData;
  } catch (error) {
    toast.error(formatApiError(error));
  } finally {
    loading.value = false;
  }
}

async function removePublicationFavorite(item: FavoritePublication) {
  if (!window.confirm(`确认取消收藏《${item.title}》？`)) return;
  removing.value = `publication:${item.id}`;
  try {
    await api.post(`/api/v1/community/publications/${item.id}/favorite`);
    publications.value = publications.value.filter((entry) => entry.id !== item.id);
    toast.success("已取消作品收藏");
  } catch (error) {
    toast.error(formatApiError(error));
  } finally {
    removing.value = "";
  }
}

async function removeAssetFavorite(item: Asset) {
  if (!window.confirm(`确认取消收藏素材「${item.name}」？`)) return;
  removing.value = `asset:${item.id}`;
  try {
    await api.post(`/api/v1/media/assets/${item.id}/favorite`);
    assets.value = assets.value.filter((entry) => entry.id !== item.id);
    toast.success("已取消素材收藏");
  } catch (error) {
    toast.error(formatApiError(error));
  } finally {
    removing.value = "";
  }
}

function openReader(item: FavoritePublication) {
  window.open(`${SITE_BASE_URL.replace(/\/$/, "")}/read/${item.id}`, "_blank", "noopener");
}

function openAsset(item: Asset) {
  window.open(item.url, "_blank", "noopener");
}

function typeLabel(type: string) {
  return ({ book: "绘本", video: "视频", image: "图片", card: "卡牌" } as Record<string, string>)[type] || type;
}

function date(value: string) {
  return new Intl.DateTimeFormat("zh-CN", { month: "short", day: "numeric" }).format(new Date(value));
}

function bytes(value: number) {
  if (value < 1024 * 1024) return `${Math.max(1, Math.round(value / 1024))} KB`;
  return `${(value / (1024 * 1024)).toFixed(1)} MB`;
}

function clearFilters() {
  search.value = "";
  filter.value = "all";
}

onMounted(load);
</script>

<template>
  <div class="favorites-view">
    <div class="page-heading">
      <div><p class="eyebrow">SAVED STORIES</p><h2>我的收藏</h2><p>统一回看收藏的公开作品、图片与视频素材，按类型快速筛选。</p></div>
      <div class="heading-actions">
        <label class="search-field">
          <AppIcon name="search" :size="16" />
          <input v-model="search" placeholder="搜索收藏内容" />
        </label>
        <button class="secondary-button" :disabled="loading" @click="load"><AppIcon name="refresh" :size="16" /> 刷新</button>
      </div>
    </div>

    <div class="favorite-toolbar">
      <div class="favorite-tabs">
        <button v-for="option in filterOptions" :key="option.key" :class="{ active: filter === option.key }" @click="filter = option.key">{{ option.label }}</button>
      </div>
      <span>{{ resultCount }} 项收藏</span>
    </div>

    <div v-if="loading" class="favorite-grid">
      <div v-for="i in 6" :key="i" class="favorite-card skeleton-card"><div class="skeleton" /></div>
    </div>
    <template v-else>
      <section v-if="visiblePublications.length" class="favorite-section">
        <div class="favorite-section-head"><div><p class="eyebrow">PUBLIC WORKS</p><h3>公开作品</h3></div><span>{{ visiblePublications.length }} 项</span></div>
        <div class="favorite-grid">
          <article v-for="item in visiblePublications" :key="item.id" class="favorite-card">
            <div class="favorite-cover" :style="{ backgroundImage: `url(${item.coverUrl})` }" @click="openReader(item)">
              <span class="favorite-ratio">{{ item.ratio }}</span>
              <span class="favorite-kind">{{ typeLabel(item.type) }}</span>
            </div>
            <div class="favorite-body">
              <strong :title="item.title">{{ item.title }}</strong>
              <small>{{ item.authorName }} · {{ item.pageCount }} 页 · {{ date(item.publishedAt) }}</small>
              <p>{{ item.summary }}</p>
              <div class="favorite-actions">
                <button class="secondary-button small" @click="openReader(item)"><AppIcon name="book" :size="14" /> 阅读</button>
                <button class="ghost-button" :disabled="removing === `publication:${item.id}`" @click="removePublicationFavorite(item)"><AppIcon name="bookmark" :size="14" /> 取消收藏</button>
              </div>
            </div>
          </article>
        </div>
      </section>

      <section v-if="visibleAssets.length" class="favorite-section">
        <div class="favorite-section-head"><div><p class="eyebrow">MEDIA LIBRARY</p><h3>图片与视频素材</h3></div><span>{{ visibleAssets.length }} 项</span></div>
        <div class="favorite-grid">
          <article v-for="item in visibleAssets" :key="item.id" class="favorite-card">
            <div class="favorite-cover asset-cover" @click="openAsset(item)">
              <img v-if="item.kind === 'image'" :src="item.thumbUrl || item.url" :alt="item.name" loading="lazy" />
              <video v-else :src="item.url" muted preload="metadata" />
              <span class="favorite-kind">{{ item.kind === "image" ? "图片" : "视频" }}</span>
              <span class="favorite-asset-status" :class="item.status">{{ item.status === "ready" ? "可用" : item.status === "pending" ? "审核中" : "未通过" }}</span>
            </div>
            <div class="favorite-body">
              <strong :title="item.name">{{ item.name }}</strong>
              <small>{{ item.mimeType }} · {{ bytes(item.size) }}<template v-if="item.width"> · {{ item.width }}×{{ item.height }}</template></small>
              <p>{{ date(item.createdAt) }} 收藏，可打开原文件或回到素材库继续复用。</p>
              <div class="favorite-actions">
                <button class="secondary-button small" @click="openAsset(item)"><AppIcon name="image" :size="14" /> 打开</button>
                <button class="ghost-button" :disabled="removing === `asset:${item.id}`" @click="removeAssetFavorite(item)"><AppIcon name="bookmark" :size="14" /> 取消收藏</button>
              </div>
            </div>
          </article>
        </div>
      </section>

      <div v-if="!resultCount" class="empty-state">
        <span class="empty-orb"><AppIcon name="bookmark" :size="23" /></span>
        <template v-if="publications.length || assets.length">
          <strong>没有匹配的收藏</strong>
          <p>换一个标题、作者、素材名或类型试试。</p>
          <button class="primary-button" @click="clearFilters">清除筛选</button>
        </template>
        <template v-else>
          <strong>还没有收藏内容</strong>
          <p>去广场收藏作品，或在素材库收藏自己的图片和视频。</p>
          <button class="primary-button" @click="router.push('/works')">返回作品</button>
        </template>
      </div>
    </template>
  </div>
</template>

<style scoped>
.favorites-view { display: grid; gap: 20px; }
.favorite-toolbar { display: flex; align-items: center; justify-content: space-between; gap: 14px; padding: 5px 0 2px; border-bottom: 1px solid var(--line); }
.favorite-toolbar > span { color: var(--muted); font-size: 10px; }
.favorite-tabs { display: flex; gap: 4px; }
.favorite-tabs button { padding: 8px 13px; border: 0; border-bottom: 2px solid transparent; color: var(--muted); background: transparent; font-size: 11px; cursor: pointer; }
.favorite-tabs button.active { border-bottom-color: var(--accent); color: var(--ink); font-weight: 600; }
.favorite-tabs button:focus-visible { outline: 2px solid var(--accent-soft); outline-offset: 1px; }
.favorite-section { display: grid; gap: 11px; }
.favorite-section-head { display: flex; align-items: end; justify-content: space-between; }
.favorite-section-head h3 { margin: 2px 0 0; font-family: "Noto Serif SC",serif; font-size: 19px; }
.favorite-section-head > span { color: var(--muted); font-size: 10px; }
.favorite-grid { display: grid; grid-template-columns: repeat(auto-fill, minmax(215px, 1fr)); gap: 14px; }
.favorite-card { overflow: hidden; border: 1px solid var(--line); border-radius: 13px; background: var(--surface); transition: transform .17s ease, box-shadow .17s ease; }
.favorite-card:not(.skeleton-card):hover { transform: translateY(-2px); box-shadow: var(--shadow-md); }
.favorite-card.skeleton-card { min-height: 300px; }
.favorite-card.skeleton-card .skeleton { width: 100%; height: 100%; min-height: 300px; }
.favorite-cover { position: relative; aspect-ratio: 4 / 3; background-color: #f1ebf8; background-position: center; background-size: cover; cursor: pointer; }
.favorite-cover img, .favorite-cover video { width: 100%; height: 100%; object-fit: cover; }
.favorite-ratio, .favorite-kind { position: absolute; top: 8px; padding: 3px 7px; border-radius: 999px; color: #fff; background: rgba(30,21,38,.55); font-size: 7px; backdrop-filter: blur(5px); }
.favorite-ratio { left: 8px; }
.favorite-kind { right: 8px; }
.favorite-asset-status { position: absolute; left: 8px; bottom: 8px; padding: 3px 7px; border-radius: 999px; color: #fff; background: rgba(30,21,38,.55); font-size: 7px; }
.favorite-asset-status.pending { background: rgba(112,76,38,.72); }
.favorite-asset-status.rejected { background: rgba(126,45,57,.82); }
.favorite-body { display: grid; gap: 5px; padding: 11px 12px 12px; }
.favorite-body > strong { overflow: hidden; font-family: "Noto Serif SC",serif; font-size: 14px; font-weight: 600; text-overflow: ellipsis; white-space: nowrap; }
.favorite-body > small { color: var(--muted); font-size: 7px; }
.favorite-body > p { display: -webkit-box; overflow: hidden; min-height: 32px; margin: 1px 0 3px; color: var(--muted-strong); font-size: 8px; line-height: 1.6; -webkit-box-orient: vertical; -webkit-line-clamp: 2; }
.favorite-actions { display: flex; align-items: center; gap: 6px; }
.favorite-actions .ghost-button { margin-left: auto; color: #a05a4e; font-size: 7px; }
.favorite-actions .ghost-button:disabled { opacity: .5; cursor: wait; }
@media (max-width: 720px) {
  .favorite-grid { grid-template-columns: 1fr 1fr; gap: 9px; }
  .favorite-body { padding: 9px; }
  .favorite-toolbar { align-items: start; flex-direction: column; }
}
@media (max-width: 480px) {
  .favorite-grid { grid-template-columns: 1fr; }
}
</style>
