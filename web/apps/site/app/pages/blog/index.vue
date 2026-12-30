<script setup lang="ts">
import { computed, ref, watch } from 'vue';
import SiteIcon from '~/components/SiteIcon.vue';
import { useSiteApi } from '~/composables/useSiteApi';
import { blogQuery, blogParams, articleType, editorialDate } from '~/utils/editorial';
import { squarePageNumbers } from '~/utils/square-query';
import type { Article } from '~/types';

const route = useRoute();
const router = useRouter();
const api = useSiteApi();
const filter = computed(() => blogQuery(route.query));
const search = ref(filter.value.q);
const toolbar = ref<HTMLElement | null>(null);
const failedCovers = ref(new Map<string, string>());
const tabs = [
  { value: 'all', label: '全部文章' },
  { value: 'blog', label: '创作博客' },
  { value: 'tutorial', label: '使用教程' },
  { value: 'changelog', label: '更新日志' },
];
const category = computed(() => tabs.find(tab => tab.value === filter.value.type)?.label);
const { data, pending, error, refresh } = await useAsyncData(() => `blog:${JSON.stringify(filter.value)}`, async () => {
  const requested = { ...filter.value };
  const result = await api.get<{ items: Article[]; total: number; page: number; pageSize: number }>(
    '/api/public/v1/cms/articles',
    { ...requested, pageSize: 9 },
  );
  return { ...result, requested: JSON.stringify(requested) };
});
const totalPages = computed(() => Math.max(1, Math.ceil((data.value?.total || 0) / (data.value?.pageSize || 9))));
const numbers = computed(() => squarePageNumbers(filter.value.page, totalPages.value));

async function change(patch: Partial<ReturnType<typeof blogQuery>>) {
  await router.push({ query: blogParams({ ...filter.value, page: 1, ...patch }) });
}

function searchArticles() {
  return change({ q: search.value.trim() });
}

function clearSearch(type = filter.value.type) {
  search.value = '';
  return change({ type, q: '' });
}

async function changePage(page: number) {
  await change({ page });
  toolbar.value?.focus({ preventScroll: true });
  toolbar.value?.scrollIntoView({ block: 'start' });
}

function articlePath(article: Article) {
  return { path: `/blog/${encodeURIComponent(article.slug)}`, query: blogParams(filter.value) };
}

watch(() => filter.value.q, value => { search.value = value; });
watch(data, () => { failedCovers.value.clear(); });
watch([data, pending], () => {
  const result = data.value;
  if (pending.value || !result || result.requested !== JSON.stringify(filter.value)) return;
  if (result.page !== filter.value.page) {
    void router.replace({ query: blogParams({ ...filter.value, page: result.page }) });
  }
}, { immediate: import.meta.client });

useSeoMeta({
  title: '创作博客与使用教程 · 星页',
  description: '阅读创作方法、使用教程和产品更新，从故事、画面到课堂实践，找到下一次创作的灵感。',
});
</script>

<template>
  <div class="editorial-page blog-index">
    <header class="editorial-hero">
      <div class="blog-intro">
        <h1>关于<em>创作</em></h1>
        <p>从写好第一句旁白，到安排每一次翻页。读故事写法、画面技巧与星页教程。</p>
      </div>
      <form class="blog-search" role="search" @submit.prevent="searchArticles">
        <label class="site-sr-only" for="article-search">搜索文章</label>
        <SiteIcon name="search" :size="20" />
        <input
          id="article-search"
          v-model="search"
          type="search"
          maxlength="200"
          placeholder="标题、摘要或标签"
          @keydown.enter="$event.isComposing && $event.preventDefault()"
        />
        <button type="submit" class="editorial-primary">搜索</button>
      </form>
      <div class="blog-desk" aria-hidden="true" />
    </header>

    <section aria-labelledby="article-category">
      <div ref="toolbar" class="editorial-toolbar" tabindex="-1">
        <nav aria-label="文章分类">
          <button
            v-for="tab in tabs"
            :key="tab.value"
            :aria-pressed="filter.type === tab.value"
            @click="change({ type: tab.value })"
          >{{ tab.label }}</button>
        </nav>
        <div class="editorial-results-heading">
          <h2 id="article-category" class="site-sr-only">{{ category }}</h2>
          <button v-if="filter.q" class="site-text-button" @click="clearSearch()">
            <span>清除“{{ filter.q }}”</span>
            <SiteIcon name="close" :size="16" />
          </button>
          <span v-if="data && !error && !pending" role="status">共 {{ data.total }} 篇</span>
        </div>
      </div>

      <div v-if="pending" class="editorial-card-grid" role="status" aria-label="文章加载中">
        <div v-for="i in 4" :key="i" class="public-work-skeleton" aria-hidden="true" />
      </div>
      <div v-else-if="error" class="site-error" role="alert">
        <strong>文章暂时加载失败</strong>
        <p>{{ error.message }}</p>
        <button @click="refresh()">重新加载</button>
      </div>
      <div v-else-if="data?.items.length" class="editorial-card-grid">
        <NuxtLink
          v-for="(article, index) in data.items"
          :key="article.id"
          :to="articlePath(article)"
          class="editorial-card"
        >
          <div v-if="article.coverUrl" class="blog-card-cover">
            <span v-if="failedCovers.get(article.id) === article.coverUrl" class="blog-cover-error" role="status">
              <SiteIcon name="image" :size="26" />
              封面暂时无法显示
            </span>
            <img
              :key="article.coverUrl"
              v-media-src="article.coverUrl"
              alt=""
              :loading="index ? 'lazy' : 'eager'"
              @error="failedCovers.set(article.id, article.coverUrl)"
              @load="failedCovers.delete(article.id)"
            />
          </div>
          <div v-else-if="index === 0" class="editorial-card-placeholder" aria-hidden="true" />
          <div class="editorial-card-copy">
            <div class="editorial-kicker">
              <span>{{ articleType(article.type) }}</span>
              <time :datetime="article.publishedAt">{{ editorialDate(article.publishedAt) }}</time>
            </div>
            <h3>{{ article.title }}</h3>
            <p v-if="article.summary">{{ article.summary }}</p>
            <div v-if="article.tags?.length" class="editorial-tags">
              <span v-for="tag in article.tags.slice(0, 3)" :key="tag">{{ tag }}</span>
            </div>
            <span class="editorial-read">阅读全文 <SiteIcon name="arrow-right" :size="18" /></span>
          </div>
        </NuxtLink>
      </div>
      <div v-else class="site-empty" role="status">
        <SiteIcon :name="filter.q ? 'search' : 'book'" :size="32" />
        <h3>{{ filter.q ? '没有匹配的文章' : '这里还没有文章' }}</h3>
        <template v-if="filter.q || filter.type !== 'all'">
          <p>可以试试其他关键词或分类。</p>
          <button @click="clearSearch('all')">查看全部文章</button>
        </template>
      </div>

      <nav v-if="!pending && !error && totalPages > 1" class="discover-pagination" aria-label="文章分页">
        <button :disabled="filter.page <= 1" @click="changePage(1)">首页</button>
        <button :disabled="filter.page <= 1" aria-label="上一页" @click="changePage(filter.page - 1)">
          <SiteIcon name="chevron-left" :size="18" />
        </button>
        <button
          v-for="number in numbers"
          :key="number"
          class="blog-page-number"
          :class="{ active: filter.page === number }"
          :aria-current="filter.page === number ? 'page' : undefined"
          @click="changePage(number)"
        >{{ number }}</button>
        <span class="blog-page-position">{{ filter.page }} / {{ totalPages }}</span>
        <button :disabled="filter.page >= totalPages" aria-label="下一页" @click="changePage(filter.page + 1)">
          <SiteIcon name="chevron-right" :size="18" />
        </button>
        <button :disabled="filter.page >= totalPages" @click="changePage(totalPages)">末页</button>
      </nav>
    </section>
  </div>
</template>

<style src="../../assets/css/editorial-refresh.css"></style>

<style scoped>
.editorial-hero h1 { margin: 14px 0 20px; font-size: clamp(30px, 3.4vw, 44px); line-height: 1.5; }
.editorial-hero h1 em { color: var(--public-violet); font-style: normal; }
.editorial-hero p:not(.public-eyebrow) { color: var(--public-muted); font-size: 16px; line-height: 1.9; margin: 0; }

.blog-index {
  width: min(var(--public-max), calc(100% - 2 * var(--public-gutter)));
  padding-top: clamp(20px, 3vw, 44px);
  overflow-wrap: anywhere;
}

.editorial-hero {
  display: grid;
  grid-template-columns: minmax(0, 1fr) 42%;
  align-items: center;
  gap: 24px clamp(24px, 5vw, 76px);
  max-width: none;
  padding: 0 0 clamp(24px, 3vw, 44px);
}
.blog-intro { align-self: end; }
.blog-intro h1 {
  margin: 0 0 14px;
  font-size: clamp(38px, 4.2vw, 60px);
  line-height: 1.3;
}
.blog-intro em {
  text-decoration: underline var(--sp-sun) .14em;
  text-underline-offset: .07em;
  text-decoration-skip-ink: none;
}
.blog-intro p { max-width: 27em; text-wrap: pretty; }
.blog-desk {
  grid-area: 1 / 2 / 3;
  aspect-ratio: 3 / 2;
  width: 100%;
  border-radius: var(--sp-panel-radius);
  background: var(--public-gold-soft) url("@starpage/ui/art/desk.webp") center / cover no-repeat;
  box-shadow: 5px 5px 0 var(--sp-sun);
}
.blog-search {
  display: flex;
  align-items: center;
  align-self: start;
  gap: 10px;
  max-width: 510px;
  padding: 5px 5px 5px 16px;
  border: 1px solid var(--public-line-strong);
  border-radius: 14px;
  background: var(--public-surface);
  color: var(--public-muted);
}
.blog-search input {
  flex: 1;
  min-width: 0;
  padding: 8px 0;
  color: var(--public-ink);
  font-size: 16px;
  border: 0;
  background: transparent;
}
.blog-search:focus-within { border-color: var(--public-violet); box-shadow: 0 0 0 3px var(--public-violet-soft); }
.blog-search input:focus-visible { outline-offset: 1px; }
.blog-index button { min-height: 44px; border-radius: var(--sp-field-radius); }
.blog-search button { padding-inline: 22px; font-weight: 600; }
.blog-search button:hover { background: var(--sp-accent-active); }

.editorial-toolbar {
  align-items: center;
  gap: 8px 20px;
  padding: 0;
  margin-bottom: 24px;
  border-top: none;
  border-bottom: 1px solid var(--public-line-strong);
}
.editorial-toolbar:focus-visible { outline: 2px solid var(--public-violet); outline-offset: 4px; }
.editorial-toolbar nav { flex: 1 0 auto; gap: clamp(14px, 3vw, 40px); }
.editorial-toolbar nav button {
  padding: 12px 0;
  border: 0;
  border-radius: 0;
  background: transparent;
  color: var(--public-ink-soft);
  font-size: 16px;
  font-weight: 600;
}
.editorial-toolbar nav button[aria-pressed="true"] {
  color: var(--public-violet);
  box-shadow: inset 0 -3px var(--public-violet);
}
.editorial-toolbar nav button:hover, .site-empty button:hover { color: var(--public-violet); }
.editorial-results-heading { flex-wrap: nowrap; min-width: 0; gap: 12px; margin: 0; }
.editorial-results-heading > span { flex: none; }
.editorial-results-heading .site-text-button {
  min-width: 0;
  max-width: min(35vw, 24em);
  min-height: 36px;
  padding: 6px 10px;
  background: var(--public-violet-soft);
  border-color: transparent;
  color: var(--public-violet);
}
.site-text-button span { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.site-text-button svg { flex: none; }
.site-text-button:hover, .discover-pagination button:enabled:hover { border-color: var(--public-violet); }

.editorial-card-grid { row-gap: 36px; }
.editorial-card {
  border: 0;
  background: transparent;
  overflow: visible;
}
.blog-card-cover, .editorial-card-placeholder {
  width: 100%;
  aspect-ratio: 16 / 9;
  border-radius: var(--sp-panel-radius);
}
.blog-card-cover {
  position: relative;
  display: grid;
  place-items: center;
  overflow: hidden;
  background: var(--sp-canvas);
}
.blog-card-cover img { position: absolute; inset: 0; width: 100%; height: 100%; object-fit: cover; }
.blog-cover-error { display: grid; justify-items: center; gap: 8px; color: var(--public-muted); font-size: 13px; }
.blog-cover-error + img { visibility: hidden; }
.editorial-card-placeholder {
  background: var(--public-sky) url("@starpage/ui/art/paint.webp") center / cover no-repeat;
}
.editorial-card-copy { min-width: 0; gap: 10px; padding: 18px 0 0; }
.editorial-card-copy:only-child { flex: none; border-top: 2px solid var(--public-ink); }
.editorial-kicker { font-size: 13px; }
.editorial-kicker span:first-child { color: var(--public-coral); font-weight: 700; }
.editorial-card h3 { line-height: 1.5; text-wrap: pretty; }
.editorial-card:is(:hover, :focus-visible) h3 { color: var(--public-violet); }
.editorial-tags span { padding: 0; background: transparent; }
.editorial-tags span::before { content: "#"; color: var(--public-coral); margin-right: 2px; }
.editorial-read { padding-top: 6px; font-weight: 600; }
.editorial-card:first-child {
  grid-column: 1 / -1;
  display: grid;
  grid-template-columns: 46% minmax(0, 1fr);
  align-items: center;
  border: 1px solid var(--public-line);
  background: var(--public-surface);
  overflow: hidden;
}
.editorial-card:first-child > :first-child { align-self: stretch; width: 100%; height: 100%; border-radius: 0; }
.editorial-card:first-child .editorial-card-copy { padding: clamp(22px, 3vw, 42px); }
.editorial-card:first-child h3 { font-size: clamp(22px, 2.1vw, 30px); }
.editorial-card:first-child p { font-size: 15px; }
.editorial-card:first-child:is(:hover, :focus-visible) { border-color: var(--public-line-strong); box-shadow: var(--sp-shadow); }
.public-work-skeleton { width: 100%; height: auto; aspect-ratio: 1; background: var(--public-line); }
.public-work-skeleton:first-child { grid-column: 1 / -1; aspect-ratio: 4 / 1; min-height: 230px; }
.discover-pagination button { min-width: 44px; padding: 8px 10px; }
.blog-page-position { display: none; }

@media (max-width: 820px) {
  .editorial-hero { gap: 18px; }
  .editorial-hero .blog-intro p { font-size: 14px; line-height: 1.75; }
  .blog-search button { padding-inline: 16px; }
  .editorial-toolbar nav button { font-size: 14px; }
  .editorial-card:first-child { grid-template-columns: 40% minmax(0, 1fr); }
}
@media (max-width: 720px) {
  .editorial-hero { grid-template-columns: minmax(0, 1fr) 35%; }
  .blog-intro { align-self: center; }
  .blog-intro h1 { margin-bottom: 8px; font-size: clamp(30px, 7.8vw, 38px); }
  .blog-desk { grid-row: 1; aspect-ratio: 1.1; box-shadow: 3px 3px 0 var(--sp-sun); }
  .blog-search { grid-column: 1 / -1; max-width: none; }
  .editorial-toolbar { margin-bottom: 18px; }
  .editorial-toolbar nav { justify-content: space-between; gap: 6px; }
  .editorial-results-heading:has(button) { width: 100%; padding-bottom: 8px; }
  .editorial-results-heading .site-text-button { max-width: 100%; margin: 0 auto 0 0; }
  .editorial-card-grid { row-gap: 28px; }
  .editorial-card:first-child { display: flex; }
  .editorial-card:first-child > :first-child { height: auto; }
  .editorial-card:first-child .editorial-card-copy { padding: 18px; }
  .public-work-skeleton:first-child { aspect-ratio: 1; }
  .discover-pagination { flex-wrap: nowrap; gap: 6px; }
  .discover-pagination button { padding-inline: 6px; }
  .discover-pagination .blog-page-number { display: none; }
  .discover-pagination .blog-page-position { display: inline; margin: 0; }
}
</style>
