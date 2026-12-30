<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from "vue";
import SiteIcon from "~/components/SiteIcon.vue";
import PublicationCardView from "~/components/PublicationCard.vue";
import { useSiteApi, useSiteAuth } from "~/composables/useSiteApi";
import { usePublicationActions } from "~/composables/usePublicationActions";
import { parseSquareQuery, squarePageNumbers, squareQueryParams, type SquareQuery } from "~/utils/square-query";
import { studioLink } from "~/utils/public-navigation";
import type { PublicationList } from "~/types";

type EditorialTopic = { id: string; title: string; coverUrl?: string; workIds: string[] };

const route = useRoute();
const router = useRouter();
const api = useSiteApi();
const auth = useSiteAuth();
const actions = usePublicationActions();
const config = useRuntimeConfig();
const createURL = studioLink(String(config.public.studioBase), "/create/book");
const filter = computed(() => parseSquareQuery(route.query));
const search = ref(filter.value.q);
const resultHeading = ref<HTMLElement | null>(null);
const expandedTopics = ref(false);
const failedCovers = ref(new Set<string>());
const pageSize = 12;
const topicLimit = 6;
const types = [
  { value: "book", label: "星页" },
  { value: "video", label: "视频" },
  { value: "image", label: "图片" },
  { value: "card", label: "卡牌" },
  { value: "audio", label: "音频" },
  { value: "all", label: "全部" },
];

const [
  { data, pending, error, refresh },
  { data: topics, pending: topicsPending, error: topicsError, refresh: refreshTopics },
] = await Promise.all([
  useAsyncData(
    () => `square:${JSON.stringify(filter.value)}:${auth.user.value?.id || "visitor"}`,
    async () => {
      const requested = { ...filter.value };
      const result = await api.get<PublicationList>("/api/public/v1/community/publications", { ...requested, pageSize });
      return { ...result, requested: JSON.stringify(requested) };
    },
  ),
  useAsyncData("square-topics", () => api.get<EditorialTopic[]>("/api/public/v1/cms/topics"), { lazy: true }),
]);

const totalPages = computed(() => Math.max(1, Math.ceil((data.value?.total ?? 0) / pageSize)));
const currentPage = computed(() => data.value?.page || filter.value.page);
const pageNumbers = computed(() => squarePageNumbers(currentPage.value, totalPages.value));
const selectedSeries = computed(() => data.value?.series.find(item => item.id === filter.value.seriesId));
const activeFilters = computed(() => [
  { label: "关键词", value: filter.value.q, clear: { q: "" } },
  { label: "主题", value: filter.value.topic, clear: { topic: "" } },
  { label: "系列", value: selectedSeries.value?.title || filter.value.seriesId, clear: { seriesId: "" } },
].filter(item => item.value));
const hasFilters = computed(() => activeFilters.value.length > 0 || filter.value.type !== "book" || filter.value.sort !== "latest");
const visibleTopics = computed(() => {
  const choices = data.value?.topics || [];
  if (expandedTopics.value || choices.length <= topicLimit) return choices;
  const selected = choices.find((item, index) => index >= topicLimit && item.name === filter.value.topic);
  if (!selected) return choices.slice(0, topicLimit);
  return [...choices.slice(0, topicLimit - 1), selected];
});

let disposed = false;
let deferredScroll: { path: string; top: number } | undefined;

async function change(patch: Partial<SquareQuery>) {
  const next = { ...filter.value, page: 1, ...patch };
  await router.push({ query: squareQueryParams(next) });
}

async function submitSearch(event?: KeyboardEvent) {
  if (event?.isComposing) return;
  await change({ q: search.value.trim() });
}

function clearFilters() {
  search.value = "";
  expandedTopics.value = false;
  deferredScroll = undefined;
  void router.push({ query: {} });
}

async function changeAndFocus(patch: Partial<SquareQuery>) {
  await change(patch);
  await nextTick();
  resultHeading.value?.scrollIntoView({ block: "start", behavior: "instant" });
  resultHeading.value?.focus({ preventScroll: true });
}

function changePage(page: number) {
  return changeAndFocus({ page });
}

function selectSeries(id: string) {
  return changeAndFocus({ seriesId: filter.value.seriesId === id ? "" : id, type: "all", topic: "" });
}

function syncPage() {
  const response = data.value;
  if (pending.value || error.value || !response || response.requested !== JSON.stringify(filter.value)) return;
  if (response.page !== filter.value.page) {
    void router.replace({ query: squareQueryParams({ ...filter.value, page: response.page }) });
    return;
  }
  const saved = deferredScroll;
  if (!saved) return;
  deferredScroll = undefined;
  window.requestAnimationFrame(() => {
    if (!disposed && route.fullPath === saved.path) window.scrollTo({ top: saved.top, behavior: "instant" });
  });
}

watch(() => filter.value.q, q => { search.value = q; });
watch(() => route.fullPath, () => { deferredScroll = undefined; });
watch([data, pending], syncPage, { flush: "post" });

onMounted(async () => {
  // 正常回退由路由恢复滚动。列表尚未就绪时，等本条历史记录的结果加载成功再定位。
  const state = window.history?.state;
  const top = state?.scroll?.top;
  if (state?.current === route.fullPath && Number.isFinite(top) && top > 0 && (pending.value || error.value)) {
    deferredScroll = { path: route.fullPath, top };
  }
  await auth.load();
  if (!disposed) syncPage();
});
onBeforeUnmount(() => { disposed = true; });

useSeoMeta({
  title: "作品广场 · 星页",
  description: "发现原创故事、视频、图片、卡牌和音频，按主题、作者和阅读热度找到喜欢的作品。",
});
</script>

<template>
  <div class="public-discover">
    <header class="discover-hero">
      <div>
        <p class="public-eyebrow"><SiteIcon name="compass" :size="17" />作品广场</p>
        <h1>好故事，<em>值得一起读</em></h1>
      </div>
      <div class="discover-shelf" aria-hidden="true" />
      <form class="discover-search" role="search" @submit.prevent="submitSearch()">
        <SiteIcon name="search" :size="21" />
        <label class="site-sr-only" for="square-search">搜索作品、作者或内容</label>
        <input
          id="square-search"
          v-model="search"
          type="search"
          maxlength="200"
          placeholder="搜索作品、作者或内容"
          @keydown.enter="$event.isComposing && $event.preventDefault()"
        />
        <button type="submit">搜索作品</button>
      </form>
    </header>

    <div class="discover-layout">
      <section class="discover-results" aria-labelledby="square-results">
        <div class="discover-toolbar">
          <nav aria-label="作品类型">
            <button
              v-for="item in types"
              :key="item.value"
              :class="{ active: filter.type === item.value }"
              :aria-pressed="filter.type === item.value"
              @click="change({ type: item.value, topic: '', seriesId: '' })"
            >{{ item.label }}</button>
          </nav>
          <div class="discover-shortcuts">
            <a href="#square-series">系列故事</a>
            <a href="#square-topics">编辑专题</a>
          </div>
          <label>
            排序
            <select :value="filter.sort" @change="change({ sort: ($event.target as HTMLSelectElement).value })">
              <option value="latest">最新发布</option>
              <option value="hot">热门作品</option>
              <option value="views">最多阅读</option>
              <option value="recommended">{{ auth.user.value ? '为你推荐' : '推荐作品' }}</option>
            </select>
          </label>
        </div>

        <div v-if="visibleTopics.length || filter.topic" class="discover-topics" role="group" aria-label="主题筛选">
          <span>主题</span>
          <button :class="{ active: !filter.topic }" :aria-pressed="!filter.topic" @click="change({ topic: '' })">全部</button>
          <button
            v-for="topic in visibleTopics"
            :key="topic.name"
            :class="{ active: filter.topic === topic.name }"
            :aria-pressed="filter.topic === topic.name"
            @click="change({ topic: filter.topic === topic.name ? '' : topic.name })"
          >{{ topic.name }} <small>{{ topic.count }}</small></button>
          <button
            v-if="(data?.topics.length || 0) > topicLimit"
            class="discover-more"
            :aria-expanded="expandedTopics"
            @click="expandedTopics = !expandedTopics"
          >{{ expandedTopics ? '收起主题' : '更多主题' }}</button>
        </div>

        <div class="discover-result-heading">
          <h2 id="square-results" ref="resultHeading" tabindex="-1">
            {{ filter.q ? '搜索结果' : '发现作品' }}
            <small v-if="data && !pending && !error" role="status">{{ data.total }} 个结果</small>
          </h2>
          <button v-if="hasFilters && (error || data?.items.length)" class="site-text-button" @click="clearFilters">清除筛选</button>
        </div>
        <div v-if="activeFilters.length" class="discover-applied site-help">
          <button v-for="item in activeFilters" :key="item.label" @click="change(item.clear)">
            <span>{{ item.label }}：{{ item.value }}</span>
            <span class="site-sr-only">，移除{{ item.label }}</span>
            <SiteIcon name="close" :size="15" />
          </button>
        </div>

        <div v-if="pending" class="public-work-grid" role="status" aria-label="正在加载作品">
          <span class="site-sr-only">正在加载作品…</span>
          <div v-for="i in 6" :key="i" class="public-work-skeleton" aria-hidden="true" />
        </div>
        <div v-else-if="error" class="site-error" role="alert">
          <strong>作品暂时加载失败</strong>
          <p>{{ error.message }}</p>
          <button @click="refresh()">重新加载</button>
        </div>
        <div v-else-if="data?.items.length" class="public-work-grid">
          <PublicationCardView
            v-for="work in data.items"
            :key="work.id"
            :work="work"
            interactive
            :busy="actions.busy.has(work.id)"
            :needs-check="actions.needsCheck.has(work.id)"
            :error="actions.errors[work.id]"
            @like="actions.toggle(work, 'like')"
            @favorite="actions.toggle(work, 'favorite')"
            @inspect="actions.inspect(work)"
          />
        </div>
        <div v-else class="site-empty">
          <SiteIcon name="compass" :size="32" />
          <h3>暂时没有匹配的作品</h3>
          <p>试试其他关键词或主题，也可以看看其他类型的作品。</p>
          <button v-if="hasFilters" class="public-secondary-cta" @click="clearFilters">清除筛选</button>
          <button v-else class="public-secondary-cta" @click="change({ type: 'all' })">查看全部类型</button>
        </div>

        <nav v-if="!pending && !error && totalPages > 1" class="discover-pagination" aria-label="作品分页">
          <button :disabled="currentPage <= 1" @click="changePage(1)">首页</button>
          <button :disabled="currentPage <= 1" aria-label="上一页" @click="changePage(currentPage - 1)">
            <SiteIcon name="chevron-left" :size="18" />
          </button>
          <button
            v-for="number in pageNumbers"
            :key="number"
            class="discover-page"
            :aria-current="number === currentPage ? 'page' : undefined"
            :class="{ active: number === currentPage }"
            @click="changePage(number)"
          >{{ number }}</button>
          <span class="discover-position" aria-current="page">{{ currentPage }} / {{ totalPages }}</span>
          <button :disabled="currentPage >= totalPages" aria-label="下一页" @click="changePage(currentPage + 1)">
            <SiteIcon name="chevron-right" :size="18" />
          </button>
          <button :disabled="currentPage >= totalPages" @click="changePage(totalPages)">末页</button>
          <span class="discover-total">共 {{ totalPages }} 页</span>
        </nav>
      </section>

      <aside class="discover-rail" aria-label="系列与专题">
        <section id="square-series" tabindex="-1">
          <h2><SiteIcon name="book" />系列故事</h2>
          <p v-if="pending" class="site-help" role="status">正在加载系列…</p>
          <p v-else-if="error" class="site-help">重新加载作品后可查看系列。</p>
          <template v-else-if="data?.series.length">
            <div v-for="series in data.series" :key="series.id" class="discover-series-row">
              <button
                class="discover-series"
                :class="{ active: filter.seriesId === series.id }"
                :aria-pressed="filter.seriesId === series.id"
                :aria-label="`筛选系列《${series.title}》，${series.workCount} 个公开作品`"
                @click="selectSeries(series.id)"
              >
                <span class="discover-thumb">
                  <img
                    v-if="series.coverUrl && !failedCovers.has(series.coverUrl)"
                    v-media-src="series.coverUrl"
                    alt=""
                    loading="lazy"
                    @error="failedCovers.add(series.coverUrl)"
                  />
                  <SiteIcon v-else name="book" />
                </span>
                <span>
                  <strong>{{ series.title }}</strong>
                  <small>{{ series.workCount }} 个公开作品</small>
                </span>
              </button>
              <NuxtLink
                class="discover-detail"
                :aria-label="`查看《${series.title}》系列详情`"
                :to="`/series/${encodeURIComponent(series.id)}`"
              >详情<SiteIcon name="chevron-right" :size="15" /></NuxtLink>
            </div>
          </template>
          <p v-else class="site-help">暂无公开系列。</p>
        </section>

        <section id="square-topics" tabindex="-1">
          <h2><SiteIcon name="bookmark" />编辑专题</h2>
          <p v-if="topicsPending || (!topics && !topicsError)" class="site-help" role="status">正在加载专题…</p>
          <div v-else-if="topicsError" class="site-error" role="alert">
            <p>专题加载失败</p>
            <button @click="refreshTopics()">重试</button>
          </div>
          <template v-else-if="topics?.length">
            <NuxtLink
              v-for="topic in topics"
              :key="topic.id"
              class="discover-topic-link"
              :to="`/topics/${encodeURIComponent(topic.id)}`"
            >
              <span class="discover-thumb">
                <img
                  v-if="topic.coverUrl && !failedCovers.has(topic.coverUrl)"
                  v-media-src="topic.coverUrl"
                  alt=""
                  loading="lazy"
                  @error="topic.coverUrl && failedCovers.add(topic.coverUrl)"
                />
                <SiteIcon v-else name="bookmark" />
              </span>
              <span><strong>{{ topic.title }}</strong><small>{{ topic.workIds.length }} 个作品</small></span>
              <SiteIcon name="chevron-right" :size="16" />
            </NuxtLink>
          </template>
          <p v-else class="site-help">暂无编辑专题。</p>
        </section>

        <section class="discover-create">
          <h2><SiteIcon name="edit" />创作自己的故事</h2>
          <a :href="createURL" class="public-primary-cta">开始创作 <SiteIcon name="arrow-right" :size="17" /></a>
        </section>
        <p class="site-help">发现不当内容，可进入作品阅读页提交举报。</p>
      </aside>
    </div>
  </div>
</template>

<style scoped>
.public-discover {
  --rail-width: clamp(248px, 22vw, 294px);
  --column-gap: clamp(24px, 2.5vw, 36px);
  width: min(var(--public-max), calc(100% - 2 * var(--public-gutter)));
  margin-inline: auto;
  padding-bottom: clamp(44px, 6vw, 80px);
  overflow-wrap: anywhere;
}

.discover-hero, .discover-layout {
  display: grid;
  grid-template-columns: minmax(0, 1fr) var(--rail-width);
  column-gap: var(--column-gap);
}
.discover-hero { align-items: end; row-gap: 18px; padding: 24px 0; }
.public-eyebrow, .discover-rail h2 { display: flex; align-items: center; gap: 8px; margin: 0 0 8px; }
.public-eyebrow { font-size: 13px; }
.discover-hero h1 { margin: 0; font-size: clamp(30px, 3vw, 40px); line-height: 1.35; }
.discover-hero em {
  color: var(--public-violet);
  font-style: normal;
  text-decoration: underline var(--sp-sun) .13em;
  text-underline-offset: .06em;
}
.discover-shelf {
  grid-area: 1 / 2 / 3;
  align-self: center;
  width: 100%;
  aspect-ratio: 3 / 2;
  border-radius: var(--sp-panel-radius);
  background: var(--public-gold-soft) url("@starpage/ui/art/shelf.webp") center / cover no-repeat;
}
.discover-search {
  display: flex;
  align-self: start;
  align-items: center;
  gap: 10px;
  margin: 0;
  padding: 6px 6px 6px 16px;
  color: var(--public-muted);
  background: var(--public-surface);
  border: 1px solid var(--public-line-strong);
  border-radius: 14px;
  box-shadow: var(--sp-shadow);
}
.discover-search:focus-within { border-color: var(--public-violet); box-shadow: 0 0 0 3px var(--public-violet-soft); }
.discover-search input { min-width: 0; flex: 1; padding: 6px 0; color: var(--public-ink); border: 0; background: transparent; font-size: 16px; }
.discover-search input:focus-visible { outline: none; }
.discover-search > button {
  min-height: 44px;
  padding: 8px 18px;
  border: 0;
  border-radius: var(--sp-field-radius);
  background: var(--public-violet);
  color: white;
  font-weight: 600;
  font-size: 14px;
}
.discover-search > button:hover { background: var(--sp-accent-active); }

.discover-layout { row-gap: 32px; }
.discover-results { min-width: 0; }
.discover-toolbar {
  display: flex;
  flex-wrap: wrap;
  justify-content: space-between;
  align-items: center;
  gap: 10px;
  padding-bottom: 14px;
  border-bottom: 1px solid var(--public-line);
}
.discover-toolbar nav { display: flex; flex-wrap: wrap; gap: 4px; }
.discover-toolbar > label { display: flex; gap: 10px; align-items: center; color: var(--public-muted); font-size: 13px; }
.discover-toolbar nav button, .discover-toolbar select, .discover-pagination button {
  min-height: 42px;
  padding: 8px 12px;
  border-radius: var(--sp-field-radius);
  font-size: 14px;
}
.discover-toolbar nav button { font-weight: 600; border: 1px solid transparent; background: transparent; }
.discover-toolbar nav button.active { color: white; background: var(--public-violet); border-color: var(--public-violet); }
.discover-toolbar select { color: var(--public-ink); border: 1px solid var(--public-line-strong); background: var(--public-surface); }
.discover-shortcuts, .discover-position { display: none; }
.discover-topics, .discover-applied { display: flex; align-items: center; flex-wrap: wrap; gap: 8px; }
.discover-topics { padding: 14px 0 0; font-size: 13px; }
.discover-topics > span { margin-right: 2px; color: var(--public-muted); }
.discover-topics button, .discover-applied button {
  max-width: 100%;
  min-height: 36px;
  padding: 5px 10px;
  border: 1px solid var(--public-line);
  border-radius: 9px;
  color: var(--public-ink-soft);
  background: var(--public-surface);
  font-size: 13px;
  overflow-wrap: anywhere;
}
.discover-topics small { margin-left: 4px; font-size: 12px; color: var(--public-muted); }
.discover-topics button.active, .discover-applied button {
  border-color: var(--public-violet-soft);
  color: var(--public-violet);
  background: var(--public-violet-soft);
}
.discover-topics button.active small { color: inherit; }
.discover-topics .discover-more { color: var(--public-violet); border-color: transparent; background: transparent; }
.discover-result-heading { display: flex; justify-content: space-between; align-items: center; gap: 12px; margin: 20px 0 14px; }
.discover-result-heading h2 { margin: 0; scroll-margin-top: 12px; font-size: 21px; line-height: 1.6; }
.discover-result-heading h2 small { display: inline-block; margin-left: 8px; font-size: 13px; font-weight: 400; color: var(--public-muted); }
.discover-result-heading button, .discover-applied svg { flex: none; }
.discover-applied { margin-bottom: 16px; }
.discover-applied button { display: flex; align-items: center; gap: 7px; text-align: left; }
.discover-toolbar nav button:not(.active):hover, .discover-topics button:hover, .discover-applied button:hover,
.discover-pagination button:enabled:not(.active):hover { color: var(--public-violet); border-color: var(--public-violet); }

.discover-results .public-work-grid { grid-template-columns: repeat(auto-fill, minmax(min(100%, 254px), 1fr)); gap: 20px; }
.public-work-skeleton { background: var(--public-surface); border: 1px solid var(--public-line); border-top: 172px solid var(--public-violet-soft); }
.discover-pagination { gap: 6px; }
.discover-pagination button { display: inline-grid; place-items: center; min-width: 42px; padding: 8px; }

.discover-rail { display: grid; align-content: start; grid-template-columns: minmax(0, 1fr); gap: 22px; }
.discover-rail section { min-width: 0; }
.discover-rail h2 { font-size: 18px; min-height: 42px; }
.discover-rail h2 svg { color: var(--public-coral); }
.discover-series-row, .discover-topic-link {
  display: flex;
  gap: 10px;
  align-items: center;
  border-top: 1px solid var(--public-line);
  padding: 12px 0;
}
.discover-series {
  display: flex;
  flex: 1;
  align-items: center;
  min-width: 0;
  padding: 0;
  gap: 10px;
  border: 0;
  background: transparent;
  text-align: left;
}
.discover-series span, .discover-topic-link > span { display: grid; gap: 3px; min-width: 0; flex: 1; }
.discover-rail .discover-thumb {
  flex: 0 0 50px;
  grid-template: minmax(0, 1fr) / minmax(0, 1fr);
  height: 54px;
  place-items: center;
  border-radius: 9px;
  overflow: hidden;
  color: var(--public-violet);
  background: var(--public-violet-soft);
}
.discover-topic-link .discover-thumb { color: var(--public-coral); background: var(--public-coral-soft); }
.discover-thumb img { width: 100%; height: 100%; object-fit: cover; border-radius: inherit; }
.discover-rail strong { font-size: 14px; line-height: 1.6; }
.discover-rail small { color: var(--public-muted); font-size: 12px; }
.discover-detail { display: inline-flex; align-items: center; min-height: 44px; color: var(--public-muted); font-size: 13px; }
.discover-series:hover, .discover-topic-link:hover, .discover-detail:hover, .discover-series.active { color: var(--public-violet); }
.discover-series.active .discover-thumb { outline: 2px solid var(--public-violet); outline-offset: 2px; }
.discover-rail .discover-create { padding: 18px; border-radius: var(--sp-panel-radius); background: var(--public-violet-soft); }
.discover-create h2 { min-height: 0; margin: 0 0 14px; }
.discover-create .public-primary-cta { width: 100%; min-height: 42px; font-size: 14px; }
.discover-rail > .site-help { margin: 0; }
.discover-result-heading h2:focus-visible, .discover-rail section:focus-visible { outline: 2px solid var(--public-violet); outline-offset: 4px; }

@media (max-width: 959px) {
  .public-discover { --rail-width: 214px; }
  .discover-layout { grid-template-columns: minmax(0, 1fr); }
  .discover-rail { grid-template-columns: repeat(2, minmax(0, 1fr)); align-items: start; }
  .discover-shortcuts { display: flex; gap: 14px; color: var(--public-violet); font-size: 13px; }
  .discover-shortcuts a { display: inline-flex; align-items: center; min-height: 40px; }
}
@media (max-width: 759px) {
  .discover-toolbar nav { display: grid; width: 100%; grid-template-columns: repeat(6, minmax(0, 1fr)); }
  .discover-toolbar nav button { padding-inline: 0; }
  .discover-toolbar { gap: 6px; padding-bottom: 8px; }
  .discover-toolbar select { padding-inline: 8px; }
}
@media (max-width: 720px) {
  .discover-search > svg { display: none; }
}
@media (max-width: 640px) {
  .discover-hero { grid-template-columns: minmax(0, 1fr) 30%; gap: 14px 10px; align-items: center; padding: 18px 0; }
  .discover-hero h1 { font-size: clamp(20px, 6.3vw, 28px); }
  .public-eyebrow { margin-bottom: 4px; }
  .discover-shelf { grid-row: 1; border-radius: 14px; }
  .discover-search { grid-column: 1 / -1; padding-left: 12px; gap: 6px; }
  .discover-search > button { padding-inline: 12px; }
  .discover-rail { grid-template-columns: minmax(0, 1fr); }
  .discover-pagination .discover-page, .discover-total { display: none; }
  .discover-pagination .discover-position { display: inline; margin: 0 6px; }
}
</style>
