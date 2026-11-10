<script setup lang="ts">
import SiteIcon from "~/components/SiteIcon.vue";
import { useSiteApi } from "~/composables/useSiteApi";
import type { Article } from "~/types";

const route = useRoute();
const router = useRouter();
const api = useSiteApi();
const toast = useSiteToast();
const { data: article, error } = await useAsyncData(`article-${route.params.slug}`, () =>
  api.get<Article>(`/api/public/v1/cms/articles/${String(route.params.slug)}`),
);

const readingMinutes = computed(() => {
  const text = article.value?.content.replace(/<[^>]+>/g, "") || "";
  return Math.max(2, Math.round(text.length / 400));
});

async function share() {
  if (!import.meta.client) return;
  if (navigator.share) {
    await navigator.share({ title: article.value?.title, text: article.value?.summary, url: window.location.href }).catch(() => undefined);
    return;
  }
  await navigator.clipboard.writeText(window.location.href);
  toast.success("文章链接已复制");
}

useSeoMeta({
  title: computed(() => `${article.value?.title || "文章"} · 星页 StarPage`),
  description: computed(() => article.value?.summary || ""),
  ogTitle: computed(() => article.value?.title || ""),
  ogDescription: computed(() => article.value?.summary || ""),
  ogImage: computed(() => article.value?.coverUrl || ""),
});
</script>

<template>
  <div v-if="error" class="public-empty page-padding"><SiteIcon name="book" :size="28" /><strong>文章不存在</strong><NuxtLink class="public-primary-cta" to="/blog">返回博客</NuxtLink></div>
  <article v-else-if="article" class="article-page">
    <header class="article-hero">
      <div class="article-breadcrumb"><NuxtLink to="/blog">创作博客</NuxtLink><SiteIcon name="chevron-right" :size="13" /><span>{{ article.tags[0] || "方法" }}</span></div>
      <div class="article-title-block"><div class="article-kicker"><span>{{ article.tags[0] || "创作方法" }}</span><time>{{ formatDate(article.publishedAt) }} · {{ readingMinutes }} 分钟阅读</time></div><h1>{{ article.title }}</h1><p>{{ article.summary }}</p><div class="article-author-row"><span class="article-author">{{ article.tags[0]?.slice(0, 1) || "星" }}</span><div><strong>星页创作编辑部</strong><small>把复杂的事，写得再清楚一点</small></div><button @click="share"><SiteIcon name="share" :size="16" /> 分享</button></div></div>
      <div class="article-cover" :style="{ backgroundImage: `url(${article.coverUrl})` }" />
    </header>
    <div class="article-body-layout">
      <aside class="article-aside"><span>IN THIS NOTE</span><a href="#content">正文</a><a href="#takeaway">带走一件事</a><button @click="share"><SiteIcon name="share" :size="14" /> 分享文章</button></aside>
      <div class="article-body">
        <div id="content" class="article-html" v-html="article.content" />
        <div id="takeaway" class="article-takeaway"><span>✦</span><div><strong>带走一件事</strong><p>创作不是把所有答案都想清楚之后才开始。先写下一个具体的动作，故事会沿着它自己长出来。</p></div></div>
        <div class="article-tags"><span v-for="tag in article.tags" :key="tag">{{ tag }}</span></div>
        <div class="article-next"><NuxtLink to="/blog"><SiteIcon name="arrow-left" :size="16" /> 返回全部文章</NuxtLink><a href="http://localhost:5180/create/book">用今天读到的方法开始创作 <SiteIcon name="arrow-right" :size="15" /></a></div>
      </div>
      <aside class="article-right-rail"><div class="article-side-card"><span>✦</span><h3>把故事写下来</h3><p>从一个主题开始，完成一本属于你的绘本。</p><a href="http://localhost:5180/create/book">开始创作 <SiteIcon name="arrow-right" :size="14" /></a></div></aside>
    </div>
  </article>
</template>
