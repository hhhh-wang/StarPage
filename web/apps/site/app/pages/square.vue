<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from "vue";
import SiteIcon from "~/components/SiteIcon.vue";
import PublicationCardView from "~/components/PublicationCard.vue";
import { useSiteApi, useSiteAuth } from "~/composables/useSiteApi";
import { usePublicationActions } from "~/composables/usePublicationActions";
import { useSquareState } from "~/composables/useSquareState";
import { parseSquareQuery, squarePageNumbers, squareQueryParams, type SquareQuery } from "~/utils/square-query";
import { studioLink } from "~/utils/public-navigation";
import type { PublicationList } from "~/types";

const route = useRoute();
const router = useRouter();
const api = useSiteApi();
const auth = useSiteAuth();
const actions = usePublicationActions();
const squareState = useSquareState();
const config = useRuntimeConfig();
const createURL = studioLink(String(config.public.studioBase), "/create/book");
const filter = computed(() => parseSquareQuery(route.query));
const search = ref(filter.value.q);
const resultHeading = ref<HTMLElement | null>(null);
const { data, pending, error, refresh } = await useAsyncData(
  () => `square:${JSON.stringify(filter.value)}:${auth.user.value?.id || 'visitor'}`,
  async () => { const requested = { ...filter.value }; const result = await api.get<PublicationList>("/api/public/v1/community/publications", { ...requested, pageSize: 12 }); return { ...result, requested: JSON.stringify(requested) }; },
);
const { data: topics, error: topicsError, refresh: refreshTopics } = await useAsyncData("square-topics", () => api.get<Array<{ id: string; title: string; workIds: string[] }>>("/api/public/v1/cms/topics"));
const totalPages = computed(() => Math.max(1, Math.ceil((data.value?.total ?? 0) / 12)));
const pageNumbers = computed(() => squarePageNumbers(data.value?.page || filter.value.page, totalPages.value));
const selectedSeries = computed(() => data.value?.series.find(item => item.id === filter.value.seriesId));
const types = [{ value: "book", label: "星页" }, { value: "video", label: "视频" }, { value: "image", label: "图片" }, { value: "card", label: "卡牌" }, { value: "audio", label: "音频" }, { value: "all", label: "全部" }];
let disposed = false;
let restoreY: number | null = null;
let restoreQuery = "";

async function change(patch: Partial<SquareQuery>) {
  const next = { ...filter.value, page: 1, ...patch };
  await router.push({ query: squareQueryParams(next) });
}
async function submitSearch(event?: KeyboardEvent) {
  if (event?.isComposing) return;
  await change({ q: search.value.trim() });
}
function clearFilters() { search.value = ""; void router.push({ query: {} }); }
function remember() {
  const query = squareQueryParams(filter.value);
  squareState.save("square", query, window.scrollY);
  try { sessionStorage.setItem("starpage:square:last-query", JSON.stringify(query)); sessionStorage.setItem("starpage:square:scroll", String(window.scrollY)); } catch { /* Browsing does not require storage. */ }
}
async function restoreScroll() {
  if (restoreY === null || pending.value || error.value || !data.value || JSON.stringify(squareQueryParams(filter.value)) !== restoreQuery) return;
  const y = restoreY; restoreY = null;
  await nextTick();
  if (!disposed) window.requestAnimationFrame(() => { if (!disposed) window.scrollTo({ top: y, behavior: "instant" }); });
}
async function changePage(page: number) {
  await change({ page });
  await nextTick();
  resultHeading.value?.scrollIntoView({ block: "start", behavior: "instant" });
  resultHeading.value?.focus({ preventScroll: true });
}
watch(() => filter.value.q, q => { search.value = q; });
watch([data, pending], () => {
  if (!pending.value && data.value?.requested === JSON.stringify(filter.value) && data.value.page !== filter.value.page) void router.replace({ query: squareQueryParams({ ...filter.value, page: data.value.page }) });
  if (import.meta.client) void restoreScroll();
});
onMounted(async () => {
  let snapshot = squareState.restore("square");
  if (!snapshot) {
    try { snapshot = { query: JSON.parse(sessionStorage.getItem("starpage:square:last-query") || "{}"), scrollY: Number(sessionStorage.getItem("starpage:square:scroll") || 0) }; } catch { /* Ignore malformed navigation state. */ }
  }
  if (snapshot) {
    const saved = parseSquareQuery(snapshot.query);
    const requested = squareQueryParams(filter.value);
    const savedQuery = squareQueryParams(saved);
    if (!Object.keys(route.query).length || JSON.stringify(requested) === JSON.stringify(savedQuery)) {
      restoreY = Number.isFinite(snapshot.scrollY) ? Math.max(0, snapshot.scrollY) : 0;
      restoreQuery = JSON.stringify(savedQuery);
      if (!Object.keys(route.query).length && Object.keys(savedQuery).length) await router.replace({ query: savedQuery });
    }
  }
  await auth.load();
  await restoreScroll();
});
onBeforeUnmount(() => { disposed = true; });
useSeoMeta({ title: "作品广场 · 星页", description: "发现原创星页、视频、图片与卡牌，按主题、作者和阅读热度找到喜欢的作品。" });
</script>

<template>
  <div class="public-discover">
    <section class="discover-hero"><p class="public-eyebrow">STARPAGE LIBRARY</p><h1>好故事，<em>值得一起读</em></h1><p>从星页、视频到卡牌，发现创作者们的想象。</p><form class="discover-search" @submit.prevent="submitSearch()"><SiteIcon name="search" :size="22" /><label class="site-sr-only" for="square-search">搜索作品、作者或内容</label><input id="square-search" v-model="search" type="search" maxlength="200" placeholder="搜索作品、作者或内容" @keydown.enter="($event.isComposing) && $event.preventDefault()" /><button type="submit">搜索作品</button></form></section>
    <div class="discover-layout"><section class="discover-results"><div class="discover-toolbar"><nav aria-label="作品类型"><button v-for="item in types" :key="item.value" :class="{ active: filter.type === item.value }" :aria-pressed="filter.type === item.value" @click="change({ type: item.value, topic: '', seriesId: '' })">{{ item.label }}</button></nav><label>排序<select :value="filter.sort" @change="change({ sort: ($event.target as HTMLSelectElement).value })"><option value="latest">最新发布</option><option value="hot">热门作品</option><option value="views">最多阅读</option><option value="recommended">{{ auth.user.value ? '为你推荐' : '推荐作品' }}</option></select></label></div>
      <div class="discover-topics"><span>主题</span><button :class="{ active: !filter.topic }" :aria-pressed="!filter.topic" @click="change({ topic: '' })">全部</button><button v-for="topic in (data?.topics || []).slice(0, 10)" :key="topic.name" :class="{ active: filter.topic === topic.name }" :aria-pressed="filter.topic === topic.name" @click="change({ topic: filter.topic === topic.name ? '' : topic.name })">{{ topic.name }} <small>{{ topic.count }}</small></button></div>
      <div class="discover-result-heading"><h2 ref="resultHeading" tabindex="-1">{{ selectedSeries?.title || '发现作品' }}<small v-if="data && !pending">{{ data.total }} 个结果</small></h2><button v-if="filter.q || filter.topic || filter.seriesId" class="site-text-button" @click="clearFilters">清除筛选</button></div><p v-if="filter.q || filter.topic || filter.seriesId" class="site-help">{{ filter.q ? `关键词：${filter.q} ` : '' }}{{ filter.topic ? `主题：${filter.topic} ` : '' }}{{ filter.seriesId ? `系列：${selectedSeries?.title || filter.seriesId}` : '' }}</p>
      <div v-if="error" class="site-error" role="alert"><strong>作品暂时加载失败</strong><p>{{ error.message }}</p><button :disabled="pending" @click="refresh()">重新加载</button></div><div v-else-if="pending" class="public-work-grid" role="status" aria-label="正在加载作品"><div v-for="i in 6" :key="i" class="public-work-skeleton" /></div><div v-else-if="data?.items.length" class="public-work-grid"><PublicationCardView v-for="work in data.items" :key="work.id" :work="work" interactive :busy="actions.busy.has(work.id)" :needs-check="actions.needsCheck.has(work.id)" :error="actions.errors[work.id]" @like="actions.toggle(work, 'like')" @favorite="actions.toggle(work, 'favorite')" @inspect="actions.inspect(work)" @open="remember" /></div><div v-else class="site-empty"><SiteIcon name="compass" :size="32" /><h3>暂时没有匹配的作品</h3><p>试试其他关键词或主题，也可以从自己的灵感开始创作。</p><button class="public-secondary-cta" @click="clearFilters">清除筛选</button></div>
      <nav v-if="!pending && !error && totalPages > 1" class="discover-pagination" aria-label="作品分页"><button :disabled="filter.page <= 1" @click="changePage(1)">首页</button><button :disabled="filter.page <= 1" @click="changePage(filter.page - 1)" aria-label="上一页">‹</button><button v-for="number in pageNumbers" :key="number" :aria-current="number === filter.page ? 'page' : undefined" :class="{ active: number === filter.page }" @click="changePage(number)">{{ number }}</button><button :disabled="filter.page >= totalPages" @click="changePage(filter.page + 1)" aria-label="下一页">›</button><button :disabled="filter.page >= totalPages" @click="changePage(totalPages)">末页</button><span>共 {{ totalPages }} 页</span></nav>
    </section><aside class="discover-rail"><section><p class="public-eyebrow">COLLECTIONS</p><h2>系列故事</h2><button v-for="series in data?.series" :key="series.id" class="discover-series" :class="{ active: filter.seriesId === series.id }" @click="change({ seriesId: filter.seriesId === series.id ? '' : series.id, type: 'all', topic: '' })"><img v-if="series.coverUrl" v-media-src="series.coverUrl" alt="" loading="lazy" /><span><strong>{{ series.title }}</strong><small>{{ series.workCount }} 个公开作品</small></span><SiteIcon name="chevron-right" :size="16" /></button><p v-if="data && !data.series.length" class="site-help">暂无公开系列。</p></section><section><p class="public-eyebrow">CURATED TOPICS</p><h2>编辑专题</h2><div v-if="topicsError" class="site-error"><p>专题加载失败</p><button @click="refreshTopics()">重试</button></div><NuxtLink v-for="topic in topics" :key="topic.id" class="discover-topic-link" :to="`/topics/${encodeURIComponent(topic.id)}`">{{ topic.title }}<small>{{ topic.workIds.length }} 个作品</small></NuxtLink><p v-if="topics && !topics.length" class="site-help">暂无编辑专题。</p></section><section class="discover-create"><SiteIcon name="sparkles" :size="28" /><h2>把灵感写成<br />你的下一页</h2><p>写故事、设计角色、编排画面，在创作台完成自己的星页。</p><a :href="createURL" class="public-primary-cta">开始创作 <SiteIcon name="arrow-right" :size="17" /></a></section><p class="site-help">发现不当内容，可进入作品阅读页提交举报。</p></aside></div>
  </div>
</template>
