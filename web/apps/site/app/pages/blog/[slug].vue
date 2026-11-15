<script setup lang="ts">
import { computed, nextTick, onMounted, ref, watch } from 'vue';
import SiteIcon from '~/components/SiteIcon.vue';
import ContentShare from '~/components/ContentShare.vue';
import { useSiteApi } from '~/composables/useSiteApi';
import { articleType, blogParams, blogQuery, editorialDate } from '~/utils/editorial';
import { studioLink } from '~/utils/public-navigation';
import type { Article } from '~/types';
const route = useRoute(), api = useSiteApi();
const slug = computed(() => String(route.params.slug));
const { data: article, pending, error, refresh } = await useAsyncData(() => `article:${slug.value}`, () => api.get<Article>(`/api/public/v1/cms/articles/${encodeURIComponent(slug.value)}`));
const studioBase = String(useRuntimeConfig().public.studioBase);
const body = ref<HTMLElement | null>(null);
const outline = ref<Array<{ id: string; text: string; level: string }>>([]);
const shareOpen = ref(false);
const readingMinutes = computed(() => Math.max(1, Math.ceil((article.value?.content.replace(/<[^>]*>/g, '').length || 0) / 400)));
async function buildOutline() {
  await nextTick();
  outline.value = Array.from(body.value?.querySelectorAll('h2,h3') || []).map((heading, index) => { const id = `article-section-${index + 1}`; heading.id = id; return { id, text: heading.textContent || '段落', level: heading.tagName }; });
}
watch(article, () => { shareOpen.value = false; if (import.meta.client) void buildOutline(); });
onMounted(buildOutline);
useSeoMeta({ title: computed(() => `${article.value?.title || '文章'} · 星页`), description: computed(() => article.value?.summary || ''), ogTitle: computed(() => article.value?.title || ''), ogImage: computed(() => article.value?.coverUrl || '') });
</script>
<template><div class="editorial-page"><div v-if="error" class="site-empty editorial-load-error"><h1>文章暂时无法打开</h1><p>{{ error.message }}</p><div class="editorial-actions"><button :disabled="pending" @click="refresh()">重新加载</button><NuxtLink to="/blog">返回博客</NuxtLink></div></div><div v-else-if="pending || !article" class="site-empty" role="status">正在读取文章…</div><article v-else class="editorial-article"><NuxtLink :to="{ path: '/blog', query: blogParams(blogQuery(route.query)) }" class="editorial-back"><SiteIcon name="arrow-left" :size="18" />返回文章列表</NuxtLink><header class="editorial-article-head"><div class="editorial-kicker"><span>{{ articleType(article.type) }}</span><time :datetime="article.publishedAt">{{ editorialDate(article.publishedAt) }}</time><span>约 {{ readingMinutes }} 分钟阅读</span></div><h1>{{ article.title }}</h1><p>{{ article.summary }}</p><div class="editorial-author"><span v-if="article.authorName">{{ article.authorName }}</span><span v-else>星页内容</span><button @click="shareOpen = true"><SiteIcon name="share" :size="18" />分享文章</button></div><img v-if="article.coverUrl" class="editorial-article-cover" v-media-src="article.coverUrl" alt="" /></header><div class="editorial-article-layout"><aside class="editorial-outline"><strong>文章目录</strong><a href="#article-content">正文</a><a v-for="heading in outline" :key="heading.id" :href="`#${heading.id}`" :class="{ sub: heading.level === 'H3' }">{{ heading.text }}</a></aside><div><div v-if="article.content" id="article-content" ref="body" class="editorial-richtext" v-media-html="article.content" /><p v-else class="site-empty">文章正文正在准备中。</p><div class="editorial-tags"><span v-for="tag in article.tags || []" :key="tag">{{ tag }}</span></div><div class="editorial-article-foot"><NuxtLink :to="{ path: '/blog', query: blogParams(blogQuery(route.query)) }">返回文章列表</NuxtLink><a :href="studioLink(studioBase, '/create/book')">把灵感写成星页 <SiteIcon name="arrow-right" :size="18" /></a></div></div></div></article><ContentShare :open="shareOpen" :title="article?.title || '星页文章'" :summary="article?.summary" :path="`/blog/${encodeURIComponent(slug)}`" @close="shareOpen = false" /></div></template>
