<script setup lang="ts">
import { computed, nextTick, ref, watch } from "vue";
import shelf from "@starpage/ui/art/shelf.webp";
import SiteIcon from "./SiteIcon.vue";
import type { PublicationCard } from "~/types";

const props = defineProps<{
  title?: string;
  description?: string;
  coverUrl?: string;
  items: PublicationCard[];
  tags?: string[];
  kind: "series" | "topic";
  returnTo: string;
  pending?: boolean;
  error?: { message: string } | null;
}>();
const emit = defineEmits<{ retry: [] }>();

const typeLabels: Record<string, string> = { book: "星页", video: "视频", image: "图片", card: "卡牌", audio: "音频" };
const pageSize = 12;
const search = ref("");
const type = ref("all");
const page = ref(1);
const listHeading = ref<HTMLElement | null>(null);
const searchField = ref<HTMLInputElement | null>(null);
const failedCovers = ref(new Set<string>());
const isSeries = computed(() => props.kind === "series");
const first = computed(() => props.items[0]);
const headerCover = computed(() => {
  const failed = failedCovers.value;
  if (props.coverUrl && !failed.has(props.coverUrl)) return props.coverUrl;
  return props.items.find(work => work.coverUrl && !failed.has(work.coverUrl))?.coverUrl;
});
const totalViews = computed(() => props.items.reduce((sum, item) => sum + item.viewCount, 0));
const hasFilters = computed(() => Boolean(search.value.trim()) || type.value !== "all");

const filtered = computed(() => {
  const query = search.value.trim().toLowerCase();
  return props.items
    .map((work, index) => ({ work, index }))
    .filter(({ work }) => {
      if (type.value !== "all" && work.type !== type.value) return false;
      return !query || `${work.title} ${work.summary} ${work.authorName}`.toLowerCase().includes(query);
    });
});
const pageCount = computed(() => Math.max(1, Math.ceil(filtered.value.length / pageSize)));
const visible = computed(() => filtered.value.slice((page.value - 1) * pageSize, page.value * pageSize));

function readPath(work: PublicationCard) {
  return { path: `/read/${encodeURIComponent(work.id)}`, query: { from: props.returnTo } };
}

function clearFilters() {
  search.value = "";
  type.value = "all";
  page.value = 1;
}

async function changePage(nextPage: number) {
  page.value = nextPage;
  await nextTick();
  listHeading.value?.scrollIntoView({ block: "start", behavior: "instant" });
  listHeading.value?.focus({ preventScroll: true });
}

watch([search, type], () => { page.value = 1; });
watch(() => props.returnTo, () => {
  clearFilters();
  failedCovers.value.clear();
});
watch(pageCount, count => { page.value = Math.min(page.value, count); });
</script>

<template>
  <div class="collection-refresh">
    <div v-if="pending" class="site-empty collection-pending" role="status">
      <SiteIcon name="book" :size="32" />
      {{ isSeries ? '正在加载系列作品…' : '正在加载专题作品…' }}
    </div>
    <div v-else-if="error" class="collection-load-error site-empty" role="alert">
      <SiteIcon name="book" :size="34" />
      <h1>{{ isSeries ? '系列暂时无法打开' : '专题暂时无法打开' }}</h1>
      <p>{{ error.message }}</p>
      <div>
        <button class="public-primary-cta" @click="emit('retry')">重试加载</button>
        <NuxtLink to="/square" class="collection-back">返回广场</NuxtLink>
      </div>
    </div>

    <template v-else>
      <NuxtLink to="/square" class="collection-back">
        <SiteIcon name="arrow-left" :size="18" />返回作品广场
      </NuxtLink>
      <header class="collection-hero">
        <div class="collection-cover">
          <img
            v-if="headerCover"
            :key="headerCover"
            v-media-src="headerCover"
            alt=""
            @error="headerCover && failedCovers.add(headerCover)"
          />
          <img v-else-if="!failedCovers.has(shelf)" :src="shelf" alt="" @error="failedCovers.add(shelf)" />
          <SiteIcon v-else :name="isSeries ? 'book' : 'bookmark'" :size="44" />
        </div>
        <div class="collection-info">
          <div class="collection-title">
            <p class="public-eyebrow">
              <SiteIcon :name="isSeries ? 'book' : 'bookmark'" :size="17" />
              {{ isSeries ? '系列故事' : '编辑专题' }}
            </p>
            <h1>{{ title }}</h1>
          </div>
          <p v-if="description" class="collection-description">{{ description }}</p>
          <div v-if="tags?.length" class="collection-tags">
            <span v-for="tag in tags" :key="tag">{{ tag }}</span>
          </div>
          <div class="collection-reading">
            <p class="collection-count">
              <span>{{ items.length }} 个公开作品</span>
              <span><SiteIcon name="eye" :size="16" />{{ totalViews }} 次阅读</span>
            </p>
            <NuxtLink v-if="first" class="public-primary-cta" :to="readPath(first)">
              从第一篇开始 <SiteIcon name="arrow-right" :size="17" />
            </NuxtLink>
          </div>
        </div>
      </header>

      <section aria-labelledby="collection-works">
        <div class="collection-heading">
          <div>
            <h2 id="collection-works" ref="listHeading" tabindex="-1">{{ isSeries ? '按顺序阅读' : '专题作品' }}</h2>
            <p v-if="hasFilters" role="status">{{ filtered.length }} 个匹配结果，保留原序号</p>
          </div>
          <label v-if="items.length">
            搜索合集
            <input ref="searchField" v-model="search" type="search" maxlength="200" placeholder="作品标题、作者或内容" />
          </label>
          <label v-if="items.length">
            类型
            <select v-model="type">
              <option value="all">全部类型</option>
              <option v-for="(name, value) in typeLabels" :key="value" :value="value">{{ name }}</option>
            </select>
          </label>
        </div>

        <ol v-if="visible.length" class="collection-list">
          <li v-for="{ work, index } in visible" :key="work.id" :value="index + 1">
            <article>
              <NuxtLink :to="readPath(work)">
                <span class="collection-thumb">
                  <img
                    v-if="work.coverUrl && !failedCovers.has(work.coverUrl)"
                    v-media-src="work.coverUrl"
                    alt=""
                    loading="lazy"
                    @error="failedCovers.add(work.coverUrl)"
                  />
                  <SiteIcon v-else name="book" :size="26" />
                </span>
                <div class="collection-copy">
                  <div class="collection-type">
                    <span class="collection-number">第 {{ index + 1 }} 篇</span>
                    {{ typeLabels[work.type] || '作品' }}{{ work.aigcLabel ? ' · AI 创作' : '' }}
                  </div>
                  <h3>{{ work.title }}</h3>
                  <p v-if="work.summary">{{ work.summary }}</p>
                  <small>
                    {{ work.authorName }}
                    <template v-if="work.type === 'book' || work.type === 'card'">
                      · {{ work.pageCount }} {{ work.type === 'card' ? '张' : '页' }}
                    </template>
                  </small>
                </div>
                <div class="collection-metrics">
                  <span><SiteIcon name="heart" :size="15" />{{ work.likeCount }} 喜欢</span>
                  <span><SiteIcon name="eye" :size="15" />{{ work.viewCount }} 阅读</span>
                </div>
                <SiteIcon name="arrow-right" :size="19" />
              </NuxtLink>
            </article>
          </li>
        </ol>
        <div v-else class="site-empty">
          <SiteIcon :name="items.length ? 'search' : 'book'" :size="32" />
          <h3>{{ items.length ? '没有匹配的作品' : '作品正在准备中' }}</h3>
          <p>{{ items.length ? '试试其他关键词或类型。' : '公开作品会显示在这里。' }}</p>
          <button v-if="hasFilters" class="public-secondary-cta" @click="clearFilters(); searchField?.focus()">清除筛选</button>
        </div>
        <nav v-if="pageCount > 1" class="collection-pagination" aria-label="合集分页">
          <button :disabled="page <= 1" @click="changePage(page - 1)">
            <SiteIcon name="chevron-left" :size="16" />上一页
          </button>
          <span role="status">{{ page }} / {{ pageCount }}</span>
          <button :disabled="page >= pageCount" @click="changePage(page + 1)">
            下一页<SiteIcon name="chevron-right" :size="16" />
          </button>
        </nav>
      </section>
    </template>
  </div>
</template>

<style scoped>
.collection-pagination button, .collection-load-error button {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 8px;
  padding: 10px 14px;
  min-height: 42px;
  border: 1px solid var(--public-line-strong);
  color: var(--public-ink);
  font-size: 14px;
  line-height: 1.6;
  cursor: pointer;
}
.collection-pagination button:disabled { opacity: .5; cursor: not-allowed; }
.collection-hero .public-primary-cta { min-height: 44px; padding: 12px 20px; font-size: 15px; }
.collection-heading { flex-wrap: wrap; }
.collection-heading > div { flex: 1; }
.collection-heading p { font-size: 13px; color: var(--public-muted); }
.collection-list { gap: 16px; }
.collection-number { min-width: 26px; }
.collection-list img { flex: 0 0 120px; width: 120px; height: 110px; object-fit: cover; border-radius: 8px; }
.collection-list a > div:not(.collection-metrics) { flex: 1; min-width: 0; }
.collection-list p { overflow-wrap: anywhere; }
.collection-pagination { font-size: 14px; }
.collection-load-error { padding: 50px 24px; }
.collection-load-error > div { display: flex; gap: 20px; align-items: center; }

@media (max-width: 720px) {
  .collection-hero { margin-bottom: 32px; }
  .collection-list article > a { flex-wrap: wrap; }
  .collection-list img { flex-basis: 78px; width: 78px; height: 88px; }
  .collection-metrics { margin-left: 40px; }
  .collection-list article > a > svg { margin-left: auto; }
}

.collection-refresh {
  width: min(1100px, calc(100% - 2 * var(--public-gutter)));
  margin: 18px auto clamp(44px, 6vw, 80px);
  overflow-wrap: anywhere;
}
.collection-load-error, .collection-pending { min-height: 45dvh; align-content: center; }
.collection-load-error h1 { margin: 0; font-size: 24px; color: var(--public-ink); }
.collection-load-error > div { flex-wrap: wrap; justify-content: center; }
.collection-load-error button { color: white; border: 0; background: var(--public-violet); border-radius: var(--sp-field-radius); }
.collection-load-error button:hover { background: var(--sp-accent-active); }
.collection-back { display: inline-flex; align-items: center; gap: 8px; min-height: 42px; font-size: 14px; color: var(--public-muted); }
.collection-back:hover { color: var(--public-violet); }
.collection-hero {
  display: grid;
  grid-template-columns: clamp(240px, 29vw, 354px) minmax(0, 1fr);
  align-items: center;
  gap: clamp(22px, 3.5vw, 46px);
  margin: 16px 0 24px;
  padding-bottom: 28px;
  border-bottom: 1px solid var(--public-line);
}
.collection-cover, .collection-thumb {
  display: grid;
  grid-template: minmax(0, 1fr) / minmax(0, 1fr);
  place-items: center;
  width: 100%;
  aspect-ratio: 3 / 2;
  border-radius: var(--sp-panel-radius);
  overflow: hidden;
  background: var(--public-violet-soft);
  color: var(--public-violet);
}
.collection-cover { box-shadow: var(--sp-shadow); }
.collection-cover img, .collection-thumb img { width: 100%; height: 100%; object-fit: cover; }
.collection-info { display: grid; gap: 12px; }
.public-eyebrow, .collection-count, .collection-count span, .collection-reading, .collection-type, .collection-metrics span {
  display: flex;
  align-items: center;
  gap: 6px;
}
.public-eyebrow { margin: 0 0 6px; font-size: 13px; }
.collection-hero h1 { margin: 0; font-size: clamp(26px, 2.7vw, 36px); line-height: 1.4; }
.collection-description { margin: 0; color: var(--public-ink-soft); font-size: 15px; line-height: 1.8; white-space: pre-wrap; }
.collection-tags { display: flex; flex-wrap: wrap; gap: 6px; }
.collection-tags span { padding: 3px 9px; border-radius: 9px; color: var(--public-violet); background: var(--public-violet-soft); font-size: 13px; }
.collection-reading { flex-wrap: wrap; gap: 14px 24px; margin-top: 4px; }
.collection-count { flex-wrap: wrap; gap: 6px 16px; margin: 0; font-size: 14px; color: var(--public-muted); }
.collection-reading .public-primary-cta { min-height: 44px; padding: 9px 16px; font-size: 14px; }

.collection-heading {
  display: grid;
  grid-template-columns: minmax(0, 1fr) minmax(200px, 300px) auto;
  gap: 16px;
  align-items: end;
  margin: 0 0 18px;
}
.collection-heading > div, .collection-heading label { min-width: 0; }
.collection-heading h2 { width: fit-content; margin: 0; font-size: 22px; line-height: 1.6; scroll-margin-top: 12px; }
.collection-heading h2:focus-visible { outline: 2px solid var(--public-violet); outline-offset: 4px; }
.collection-heading p { margin: 4px 0 0; }
.collection-heading label { display: grid; gap: 6px; color: var(--public-muted); font-size: 13px; }
.collection-heading input, .collection-heading select {
  min-width: 0;
  width: 100%;
  min-height: 44px;
  padding: 8px 12px;
  border: 1px solid var(--public-line-strong);
  border-radius: var(--sp-field-radius);
  color: var(--public-ink);
  background: var(--public-surface);
  font-size: 14px;
}

.collection-list {
  display: block;
  margin: 0;
  padding: 0;
  list-style: none;
  border: 1px solid var(--public-line);
  border-radius: var(--sp-panel-radius);
  background: var(--public-surface);
}
.collection-list article { border: 0; border-radius: 0; background: transparent; overflow: visible; }
.collection-list li + li { border-top: 1px solid var(--public-line); }
.collection-list article > a {
  display: grid;
  grid-template-columns: clamp(124px, 15vw, 184px) minmax(0, 1fr) minmax(80px, 13%) auto;
  align-items: center;
  gap: clamp(16px, 2vw, 26px);
  padding: 20px;
  border-radius: var(--sp-panel-radius);
}
.collection-list article > a:is(:hover, :focus-visible) { background: var(--public-cream); color: var(--public-violet); }
.collection-thumb { border-radius: var(--sp-field-radius); }
.collection-type { flex-wrap: wrap; gap: 4px 12px; color: var(--public-muted); font-size: 12px; }
.collection-number { color: var(--public-violet); font-size: 13px; font-weight: 600; }
.collection-list h3 { margin: 3px 0; font-size: 18px; line-height: 1.55; }
.collection-list p {
  margin: 3px 0 6px;
  display: -webkit-box;
  -webkit-box-orient: vertical;
  -webkit-line-clamp: 2;
  overflow: hidden;
  color: var(--public-ink-soft);
  font-size: 14px;
  line-height: 1.7;
}
.collection-list small, .collection-metrics { color: var(--public-muted); font-size: 13px; }
.collection-metrics { display: grid; gap: 6px; margin: 0; white-space: normal; }
.collection-metrics svg { flex: none; }
.collection-pagination { display: flex; flex-wrap: wrap; align-items: center; justify-content: center; gap: 16px; margin-top: 24px; }
.collection-pagination button { border-radius: var(--sp-field-radius); background: var(--public-surface); }
.collection-pagination button:enabled:hover { color: var(--public-violet); border-color: var(--public-violet); }

@media (max-width: 760px) {
  .collection-refresh { margin-top: 10px; }
  .collection-heading { grid-template-columns: minmax(0, 1fr) auto; gap: 12px; }
  .collection-heading > div { grid-column: 1 / -1; }
  .collection-heading input, .collection-heading select { font-size: 16px; padding-inline: 9px; }
  .collection-list article > a { grid-template-columns: clamp(84px, 24vw, 136px) minmax(0, 1fr); align-items: start; gap: 8px 14px; padding: 15px; }
  .collection-list article > a > svg { display: none; }
  .collection-thumb { aspect-ratio: 1; }
  .collection-list h3 { font-size: 16px; }
  .collection-metrics { grid-column: 2; display: flex; flex-wrap: wrap; gap: 4px 14px; font-size: 12px; }
}
@media (max-width: 620px) {
  .collection-hero { grid-template-columns: 32% minmax(0, 1fr); gap: 14px; margin: 10px 0 18px; padding-bottom: 22px; }
  .collection-cover { aspect-ratio: 1.2; }
  .collection-info { display: contents; }
  .collection-hero h1 { font-size: 24px; }
  .collection-description, .collection-tags, .collection-reading { grid-column: 1 / -1; }
  .collection-reading { margin: 0; justify-content: space-between; }
  .collection-reading .public-primary-cta { width: 100%; }
  .collection-heading h2 { font-size: 20px; }
  .collection-pagination { gap: 10px; }
}
@media (max-width: 360px) {
  .collection-heading { grid-template-columns: minmax(0, 1fr); }
}
</style>
