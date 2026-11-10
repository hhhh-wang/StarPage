<script setup lang="ts">
import SiteIcon from "~/components/SiteIcon.vue";
import { useSiteApi, useSiteAuth } from "~/composables/useSiteApi";
import { useSquareState } from "~/composables/useSquareState";
import type { PublicationCard } from "~/types";

type PublicationList = {
  items: PublicationCard[];
  total: number;
  page: number;
  pageSize: number;
  topics: Array<{ name: string; count: number }>;
  series: Array<{ id: string; title: string; description: string; coverUrl: string; workCount: number }>;
};

type CuratedTopic = {
  id: string;
  title: string;
  description: string;
  coverUrl: string;
  workIds: string[];
  sort: number;
};

const route = useRoute();
const router = useRouter();
const api = useSiteApi();
const auth = useSiteAuth();
const toast = useSiteToast();
const squareState = useSquareState();
const search = ref(String(route.query.q || ""));
const activeType = ref(String(route.query.type || "book"));
const activeTopic = ref(String(route.query.topic || ""));
const activeSeries = ref(String(route.query.seriesId || ""));
const sort = ref(String(route.query.sort || "latest"));
const page = ref(Number(route.query.page || 1));
const curatedTopics = ref<CuratedTopic[]>([]);
const SCROLL_KEY = "starpage:square:scroll";
const FILTER_KEY = "starpage:square:last-query";
let searchTimer: number | undefined;

const { data, pending, refresh } = await useAsyncData(
  "square-publications",
  () => api.get<PublicationList>("/api/v1/public/community/publications", {
    type: activeType.value,
    topic: activeTopic.value,
    seriesId: activeSeries.value,
    sort: sort.value,
    q: search.value.trim(),
    page: page.value,
    pageSize: 12,
  }),
  { watch: [activeType, activeTopic, activeSeries, sort, page] },
);

const types = [
  { value: "book", label: "绘本", icon: "book" },
  { value: "video", label: "视频", icon: "video" },
  { value: "image", label: "图片", icon: "image" },
  { value: "all", label: "全部", icon: "grid" },
];
const sortOptions = [
  { value: "recommended", label: "为你推荐" },
  { value: "latest", label: "最新发布" },
  { value: "hot", label: "最多喜欢" },
  { value: "views", label: "最多阅读" },
];
const totalPages = computed(() => Math.max(1, Math.ceil((data.value?.total || 0) / (data.value?.pageSize || 12))));
const displayTopics = computed(() => (data.value?.topics || []).slice(0, 10));

async function updateQuery() {
  await router.replace({
    query: {
      ...(search.value ? { q: search.value } : {}),
      ...(activeType.value !== "book" ? { type: activeType.value } : {}),
      ...(activeTopic.value ? { topic: activeTopic.value } : {}),
      ...(activeSeries.value ? { seriesId: activeSeries.value } : {}),
      ...(sort.value !== "latest" ? { sort: sort.value } : {}),
      ...(page.value > 1 ? { page: page.value } : {}),
    },
  });
}

async function loadTopics() {
  try {
    curatedTopics.value = await api.get<CuratedTopic[]>("/api/public/v1/cms/topics");
  } catch {
    curatedTopics.value = [];
  }
}

function setType(value: string) {
  activeType.value = value;
  activeTopic.value = "";
  activeSeries.value = "";
  page.value = 1;
  void updateQuery();
}

function setSort(value: string) {
  sort.value = value;
  page.value = 1;
  void updateQuery();
}

function setTopic(value: string) {
  activeTopic.value = activeTopic.value === value ? "" : value;
  page.value = 1;
  void updateQuery();
}

function setSeries(value: string) {
  activeSeries.value = activeSeries.value === value ? "" : value;
  page.value = 1;
  void updateQuery();
}

function onSearch() {
  if (searchTimer) window.clearTimeout(searchTimer);
  searchTimer = window.setTimeout(() => {
    page.value = 1;
    void updateQuery();
    void refresh();
  }, 380);
}

function submitSearch() {
  page.value = 1;
  void updateQuery();
  void refresh();
}

async function toggleLike(work: PublicationCard, event: Event) {
  event.stopPropagation();
  if (!await requireSiteAuth("/square")) return;
  try {
    const result = await api.post<{ active: boolean; count: number }>(`/api/v1/community/publications/${work.id}/like`);
    work.liked = result.active;
    work.likeCount = result.count;
  } catch (error) {
    toast.error(formatApiErrorText(error));
  }
}

async function toggleFavorite(work: PublicationCard, event: Event) {
  event.stopPropagation();
  if (!await requireSiteAuth("/square")) return;
  try {
    const result = await api.post<{ active: boolean; count: number }>(`/api/v1/community/publications/${work.id}/favorite`);
    work.favorited = result.active;
    work.favoriteCount = result.count;
    toast.success(result.active ? "已收藏到你的作品集" : "已取消收藏");
  } catch (error) {
    toast.error(formatApiErrorText(error));
  }
}

function formatApiErrorText(error: unknown) {
  if (error && typeof error === "object" && "message" in error) return String(error.message);
  return "操作失败，请稍后再试";
}

function changePage(next: number) {
  page.value = Math.max(1, Math.min(totalPages.value, next));
  void updateQuery();
}

function currentQuery() {
  return {
    ...(search.value ? { q: search.value } : {}),
    ...(activeType.value !== "book" ? { type: activeType.value } : {}),
    ...(activeTopic.value ? { topic: activeTopic.value } : {}),
    ...(activeSeries.value ? { seriesId: activeSeries.value } : {}),
    ...(sort.value !== "latest" ? { sort: sort.value } : {}),
    ...(page.value > 1 ? { page: page.value } : {}),
  };
}

function rememberSquareState() {
  if (!import.meta.client) return;
  squareState.save("square", currentQuery(), window.scrollY);
  try {
    sessionStorage.setItem(SCROLL_KEY, String(window.scrollY));
    sessionStorage.setItem(FILTER_KEY, JSON.stringify(currentQuery()));
  } catch {
    // Browsing must not depend on storage availability.
  }
}

function restoreSquareScroll() {
  if (!import.meta.client) return;
  try {
    const snapshot = squareState.restore("square");
    const saved = snapshot?.scrollY ?? Number(sessionStorage.getItem(SCROLL_KEY) || 0);
    if (saved > 0) requestAnimationFrame(() => window.scrollTo({ top: saved, behavior: "instant" }));
  } catch {
    // Ignore invalid scroll snapshots.
  }
}

function rememberFilterForNextVisit() {
  if (!import.meta.client) return;
  const snapshot = squareState.restore("square");
  if (Object.keys(route.query).length === 0 && snapshot && Object.keys(snapshot.query).length > 0) {
    search.value = String(snapshot.query.q || "");
    activeType.value = String(snapshot.query.type || "book");
    activeTopic.value = String(snapshot.query.topic || "");
    activeSeries.value = String(snapshot.query.seriesId || "");
    sort.value = String(snapshot.query.sort || "latest");
    page.value = Number(snapshot.query.page || 1);
    void refresh();
    return;
  }
  if (Object.keys(route.query).length > 0) return;
  try {
    const saved = JSON.parse(sessionStorage.getItem(FILTER_KEY) || "null") as Record<string, string> | null;
    if (!saved || Object.keys(saved).length === 0) return;
    search.value = String(saved.q || "");
    activeType.value = String(saved.type || "book");
    activeTopic.value = String(saved.topic || "");
    activeSeries.value = String(saved.seriesId || "");
    sort.value = String(saved.sort || "latest");
    page.value = Number(saved.page || 1);
    void refresh();
  } catch {
    // Fall back to the default square view.
  }
}

function openPublication(publicationID: string) {
  rememberSquareState();
  void navigateTo(`/read/${publicationID}`);
}

onMounted(() => {
  void auth.load();
  void loadTopics();
  rememberFilterForNextVisit();
  restoreSquareScroll();
});

useSeoMeta({
  title: "作品广场 · 星页 StarPage",
  description: "阅读来自星页创作者的原创绘本、系列与视频作品。按主题、热度和阅读量发现下一个故事。",
});
</script>

<template>
  <div class="square-page">
    <section class="square-hero">
      <div class="square-hero-copy">
        <p class="public-eyebrow">PUBLIC LIBRARY</p>
        <h1>让故事，<br />在这里<em>找到它的读者</em></h1>
        <p>原创绘本、系列作品、动画视频，和一群认真讲故事的人。</p>
        <form class="square-search" @submit.prevent="submitSearch"><SiteIcon name="search" :size="19" /><input v-model="search" placeholder="搜索作品、作者或故事里的一个词" @input="onSearch" /><button type="submit">搜索</button></form>
        <div class="square-suggestions"><span>试试：</span><button v-for="topic in displayTopics.slice(0, 4)" :key="topic.name" @click="setTopic(topic.name)">{{ topic.name }}</button></div>
      </div>
      <div class="square-hero-art"><div v-for="(work, index) in (data?.items || []).slice(0, 3)" :key="work.id" :class="`square-float-card float-${index}`" :style="{ backgroundImage: `url(${work.coverUrl})` }"><span>{{ work.title }}</span></div><div class="square-orbit"><span>✦</span><small>{{ data?.total || 0 }}<br />个故事</small></div></div>
    </section>

    <div class="square-layout">
      <main class="square-main">
        <div class="square-toolbar"><div class="public-segmented square-type-tabs"><button v-for="item in types" :key="item.value" :class="{ active: activeType === item.value }" @click="setType(item.value)"><SiteIcon :name="item.icon" :size="15" />{{ item.label }}</button></div><div class="sort-select"><SiteIcon name="grid" :size="15" /><select v-model="sort" @change="setSort(sort)"><option v-for="option in sortOptions" :key="option.value" :value="option.value">{{ option.label }}</option></select></div></div>
        <div class="square-topic-row"><span>热门主题</span><button :class="{ active: !activeTopic }" @click="setTopic('')">全部</button><button v-for="topic in displayTopics" :key="topic.name" :class="{ active: activeTopic === topic.name }" @click="setTopic(topic.name)">{{ topic.name }}<small>{{ topic.count }}</small></button></div>
        <div v-if="curatedTopics.length" class="square-topic-row square-curated-row"><span>编辑精选</span><NuxtLink v-for="topic in curatedTopics.slice(0, 5)" :key="topic.id" :to="`/topics/${topic.id}`" class="curated-topic-link">{{ topic.title }}<small>{{ topic.workIds.length }}</small></NuxtLink></div>

        <div v-if="pending" class="publication-grid"><div v-for="i in 8" :key="i" class="publication-card skeleton-card"><div class="skeleton publication-cover" /><div class="skeleton line" /></div></div>
        <div v-else-if="data?.items.length" class="publication-grid"><article v-for="work in data.items" :key="work.id" class="publication-card" @click="openPublication(work.id)"><div class="publication-cover" :style="{ backgroundImage: `url(${work.coverUrl})` }"><span class="publication-ratio">{{ work.ratio }}</span><span v-if="work.seriesId" class="publication-series">系列作品</span><span v-if="work.aigcLabel" class="publication-aigc" title="本作品含 AI 生成内容">AIGC</span><div class="publication-hover-actions"><button :class="{ active: work.liked }" @click="toggleLike(work, $event)"><SiteIcon name="heart" :size="16" /> {{ work.likeCount }}</button><button :class="{ active: work.favorited }" @click="toggleFavorite(work, $event)"><SiteIcon name="bookmark" :size="16" /></button></div></div><div class="publication-body"><div class="publication-title"><h3>{{ work.title }}</h3><span>{{ work.style }}</span></div><p>{{ work.summary }}</p><div class="publication-tags"><span v-for="tag in work.tags.slice(0, 3)" :key="tag">{{ tag }}</span></div><div class="publication-foot"><div class="publication-author"><span class="author-dot">{{ work.authorName.slice(0, 1) }}</span><span>{{ work.authorName }}<small>{{ work.pageCount }} 页</small></span></div><div class="publication-stats"><span><SiteIcon name="heart" :size="13" /> {{ work.likeCount }}</span><span><SiteIcon name="eye" :size="13" /> {{ work.viewCount }}</span></div></div></div></article></div>
        <div v-else class="public-empty"><div class="public-empty-illustration"><SiteIcon name="compass" :size="28" /></div><strong>还没有找到这样的故事</strong><p>换一个关键词或主题，或者成为第一个写这个故事的人。</p><a class="public-primary-cta" href="http://localhost:5180/create/book">开始创作 <SiteIcon name="arrow-right" :size="15" /></a></div>

        <div v-if="totalPages > 1" class="public-pagination"><button :disabled="page <= 1" @click="changePage(page - 1)"><SiteIcon name="chevron-left" :size="17" /></button><button v-for="number in Math.min(totalPages, 7)" :key="number" :class="{ active: page === number }" @click="changePage(number)">{{ number }}</button><button :disabled="page >= totalPages" @click="changePage(page + 1)"><SiteIcon name="chevron-right" :size="17" /></button></div>
      </main>

      <aside class="square-rail">
        <div class="square-rail-card series-rail"><div class="rail-title"><h3>系列故事</h3><span>{{ data?.series.length || 0 }} 个系列</span></div><button v-for="series in data?.series" :key="series.id" class="series-item" :class="{ active: activeSeries === series.id }" @click="setSeries(series.id)"><div class="series-thumb" :style="{ backgroundImage: `url(${series.coverUrl})` }" /><div><strong>{{ series.title }}</strong><small>{{ series.workCount }} 集 · {{ series.description }}</small></div><SiteIcon name="chevron-right" :size="14" /></button></div>
        <div class="square-rail-card community-prompt"><span class="prompt-star">✦</span><h3>你的故事，<br />也值得被看见。</h3><p>从一句话开始，完成一本绘本只需要一个下午。</p><a href="http://localhost:5180/create/book">开始创作 <SiteIcon name="arrow-right" :size="14" /></a></div>
        <div class="square-rail-note"><SiteIcon name="shield" :size="16" /><p>所有公开作品均经过审核，并保存不可变发布快照。发现不当内容可进入作品页举报。</p></div>
      </aside>
    </div>
  </div>
</template>
