<script setup lang="ts">
import SiteIcon from "~/components/SiteIcon.vue";
import { useSiteApi } from "~/composables/useSiteApi";
import type { Article } from "~/types";

const route = useRoute();
const router = useRouter();
const api = useSiteApi();
const activeType = ref(String(route.query.type || "all"));
const search = ref(String(route.query.q || ""));
const page = ref(Number(route.query.page || 1));
let searchTimer: number | undefined;

const { data, pending, refresh } = await useAsyncData(
  "public-articles",
  () => api.get<{ items: Article[]; total: number; page: number; pageSize: number }>("/api/public/v1/cms/articles", {
    type: activeType.value,
    q: search.value.trim(),
    page: page.value,
    pageSize: 9,
  }),
  { watch: [activeType, page] },
);

const tabs = [
  { value: "all", label: "全部内容" },
  { value: "blog", label: "创作博客" },
  { value: "tutorial", label: "使用教程" },
  { value: "changelog", label: "更新日志" },
];
const featured = computed(() => data.value?.items[0]);
const rest = computed(() => data.value?.items.slice(1) ?? []);
const totalPages = computed(() => Math.max(1, Math.ceil((data.value?.total || 0) / (data.value?.pageSize || 9))));

function setType(value: string) {
  activeType.value = value;
  page.value = 1;
  void router.replace({ query: { ...(value !== "all" ? { type: value } : {}), ...(search.value ? { q: search.value } : {}) } });
}

function onSearch() {
  if (searchTimer) window.clearTimeout(searchTimer);
  searchTimer = window.setTimeout(() => {
    page.value = 1;
    void refresh();
  }, 380);
}

function changePage(next: number) {
  page.value = Math.max(1, Math.min(totalPages.value, next));
}

useSeoMeta({
  title: "创作博客与教程 · 星页 StarPage",
  description: "关于 AI 绘本创作的方法、儿童叙事、产品更新与使用教程。",
});
</script>

<template>
  <div class="blog-page">
    <section class="blog-hero">
      <div><p class="public-eyebrow">FROM THE STUDIO</p><h1>关于故事、画面<br />和<em>如何把它们放在一起</em></h1><p>创作方法、产品更新、教育现场，以及一些值得我们慢下来想一想的事。</p></div>
      <div class="blog-hero-art"><span class="blog-sheet sheet-a">写<br />故事</span><span class="blog-sheet sheet-b">画<br />画面</span><span class="blog-sheet sheet-c">读<br />回声</span><span class="blog-quote">“</span></div>
    </section>
    <section class="public-content blog-content">
      <div class="blog-toolbar"><div class="public-segmented"><button v-for="tab in tabs" :key="tab.value" :class="{ active: activeType === tab.value }" @click="setType(tab.value)">{{ tab.label }}</button></div><label class="blog-search"><SiteIcon name="search" :size="16" /><input v-model="search" placeholder="搜索文章" @input="onSearch" /></label></div>
      <div v-if="pending" class="blog-grid"><div v-for="i in 6" :key="i" class="blog-card skeleton-card"><div class="skeleton blog-card-cover" /></div></div>
      <template v-else-if="data?.items.length">
        <NuxtLink v-if="featured" :to="`/blog/${featured.slug}`" class="blog-featured">
          <div class="blog-featured-cover" :style="{ backgroundImage: `url(${featured.coverUrl})` }" />
          <div class="blog-featured-copy"><div class="article-kicker"><span>{{ featured.tags[0] || "创作方法" }}</span><time>{{ formatDate(featured.publishedAt) }}</time></div><h2>{{ featured.title }}</h2><p>{{ featured.summary }}</p><span class="article-read">阅读全文 <SiteIcon name="arrow-right" :size="15" /></span></div>
        </NuxtLink>
        <div class="blog-grid">
          <NuxtLink v-for="article in rest" :key="article.id" :to="`/blog/${article.slug}`" class="blog-card">
            <div class="blog-card-cover" :style="{ backgroundImage: `url(${article.coverUrl})` }"><span>{{ article.tags[0] || "创作" }}</span></div>
            <div class="blog-card-copy"><time>{{ formatDate(article.publishedAt, { month: "long", day: "numeric" }) }}</time><h3>{{ article.title }}</h3><p>{{ article.summary }}</p><span>阅读 <SiteIcon name="arrow-right" :size="14" /></span></div>
          </NuxtLink>
        </div>
      </template>
      <div v-else class="public-empty"><SiteIcon name="book" :size="28" /><strong>没有找到文章</strong><p>试试其他关键词。</p></div>
      <div v-if="totalPages > 1" class="public-pagination"><button :disabled="page <= 1" @click="changePage(page - 1)"><SiteIcon name="chevron-left" :size="17" /></button><button v-for="number in totalPages" :key="number" :class="{ active: page === number }" @click="changePage(number)">{{ number }}</button><button :disabled="page >= totalPages" @click="changePage(page + 1)"><SiteIcon name="chevron-right" :size="17" /></button></div>
    </section>
  </div>
</template>
