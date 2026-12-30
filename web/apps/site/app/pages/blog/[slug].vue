<script setup lang="ts">
import { computed, ref, watch } from 'vue';
import SiteIcon from '~/components/SiteIcon.vue';
import ContentShare from '~/components/ContentShare.vue';
import { useSiteApi } from '~/composables/useSiteApi';
import { articleType, blogParams, blogQuery, editorialDate } from '~/utils/editorial';
import { studioLink } from '~/utils/public-navigation';
import type { Article } from '~/types';

const route = useRoute();
const api = useSiteApi();
const slug = computed(() => String(route.params.slug));
const listRoute = computed(() => ({ path: '/blog', query: blogParams(blogQuery(route.query)) }));
const { data: article, pending, error, refresh } = await useAsyncData(
  () => `article:${slug.value}`,
  () => api.get<Article>(`/api/public/v1/cms/articles/${encodeURIComponent(slug.value)}`),
);
const studioBase = String(useRuntimeConfig().public.studioBase);
const body = ref<HTMLElement | null>(null);
const outlinePanel = ref<HTMLDetailsElement | null>(null);
const outline = ref<Array<{ id: string; text: string; level: string }> | null>(null);
const hasOutline = computed(() => {
  if (outline.value !== null) return outline.value.length > 0;

  // 首屏只从已净化的正文判断是否预留目录栏，链接和标题文字仍取自实际节点。
  const content = article.value?.content || '';
  for (const match of content.matchAll(/<h([23])\b[^>]*>([\s\S]*?)<\/h\1\s*>/gi)) {
    const text = (match[2] || '').replace(/<[^>]*>/g, '').replace(/&(?:nbsp|#160|#xa0);/gi, ' ');
    if (text.trim()) return true;
  }
  return false;
});
const shareOpen = ref(false);
const coverFailed = ref(false);
const readingMinutes = computed(() => {
  const text = article.value?.content?.replace(/<[^>]*>/g, '').trim() || '';
  return Math.ceil(text.length / 400);
});

function buildOutline() {
  if (!body.value) {
    outline.value = null;
    return;
  }
  const headings = Array.from(body.value.querySelectorAll('h2,h3'));
  outline.value = headings.map((heading, index) => {
    const id = `article-section-${index + 1}`;
    heading.id = id;
    return { id, text: heading.textContent?.trim() || '', level: heading.tagName };
  }).filter(heading => heading.text);
}

watch(body, (element, _, onCleanup) => {
  buildOutline();
  if (!element || typeof MutationObserver === 'undefined') return;

  const observer = new MutationObserver(buildOutline);
  observer.observe(element, { childList: true });
  onCleanup(() => observer.disconnect());
}, { flush: 'post' });

watch(outlinePanel, (panel, _, onCleanup) => {
  if (!panel) return;
  const compact = window.matchMedia('(max-width: 880px)');
  const syncLayout = () => { panel.open = !compact.matches; };
  syncLayout();
  compact.addEventListener('change', syncLayout);
  onCleanup(() => compact.removeEventListener('change', syncLayout));
});

watch(article, () => { shareOpen.value = false; });
watch([article, () => article.value?.coverUrl], () => { coverFailed.value = false; });

useSeoMeta({
  title: computed(() => `${article.value?.title || '文章'} · 星页`),
  description: computed(() => article.value?.summary || ''),
  ogTitle: computed(() => article.value?.title || ''),
  ogImage: computed(() => article.value?.coverUrl || ''),
});
</script>

<template>
  <div class="editorial-page blog-reader">
    <div v-if="pending" class="site-empty blog-status" role="status">
      <SiteIcon name="book" :size="32" />
      正在读取文章…
    </div>
    <div v-else-if="error || !article" class="site-empty editorial-load-error blog-status" role="alert">
      <h1>文章暂时无法打开</h1>
      <p>{{ error?.message || '未找到这篇文章。' }}</p>
      <div class="editorial-actions">
        <button class="editorial-primary" @click="refresh()">重新加载</button>
        <NuxtLink :to="listRoute">返回博客</NuxtLink>
      </div>
    </div>
    <article v-else :key="article.id" class="editorial-article">
      <NuxtLink :to="listRoute" class="editorial-back">
        <SiteIcon name="arrow-left" :size="18" />返回文章列表
      </NuxtLink>
      <header class="editorial-article-head">
        <div class="blog-byline">
          <div class="editorial-kicker">
            <span>{{ articleType(article.type) }}</span>
            <time :datetime="article.publishedAt">{{ editorialDate(article.publishedAt) }}</time>
            <span v-if="readingMinutes" class="blog-duration">
              <SiteIcon name="clock" :size="15" />约 {{ readingMinutes }} 分钟阅读
            </span>
          </div>
          <h1>{{ article.title }}</h1>
          <p v-if="article.summary">{{ article.summary }}</p>
          <div class="editorial-author">
            <span v-if="article.authorName">{{ article.authorName }}</span>
            <button aria-haspopup="dialog" @click="shareOpen = true">
              <SiteIcon name="share" :size="18" />分享文章
            </button>
          </div>
        </div>
        <div v-if="article.coverUrl" class="blog-cover">
          <img
            :key="article.coverUrl"
            v-show="!coverFailed"
            v-media-src="article.coverUrl"
            class="editorial-article-cover"
            alt=""
            @error="coverFailed = true"
            @load="coverFailed = false"
          />
          <span v-if="coverFailed" class="blog-cover-error" role="status">
            <SiteIcon name="image" :size="26" />
            封面暂时无法显示
          </span>
        </div>
        <div v-else class="blog-cover blog-paint" aria-hidden="true" />
      </header>

      <div class="editorial-article-layout" :class="{ 'with-outline': hasOutline }">
        <aside v-if="hasOutline" class="editorial-outline">
          <details ref="outlinePanel">
            <summary>文章目录</summary>
            <nav v-if="outline?.length" aria-label="文章目录">
              <a href="#article-content" :aria-current="route.hash === '#article-content' ? 'location' : undefined">正文</a>
              <a
                v-for="heading in outline"
                :key="heading.id"
                :href="`#${heading.id}`"
                :class="{ sub: heading.level === 'H3' }"
                :aria-current="route.hash === `#${heading.id}` ? 'location' : undefined"
              >{{ heading.text }}</a>
            </nav>
          </details>
        </aside>
        <div class="blog-text">
          <div
            v-if="article.content"
            id="article-content"
            ref="body"
            class="editorial-richtext"
            v-media-html="article.content"
          />
          <p v-else class="site-empty" role="status">文章正文正在准备中。</p>
          <div v-if="article.tags?.length" class="editorial-tags">
            <span v-for="tag in article.tags" :key="tag">{{ tag }}</span>
          </div>
          <footer class="editorial-article-foot">
            <NuxtLink :to="listRoute"><SiteIcon name="arrow-left" :size="18" />返回文章列表</NuxtLink>
            <a class="public-primary-cta" :href="studioLink(studioBase, '/create/book')">
              把灵感写成星页 <SiteIcon name="arrow-right" :size="18" />
            </a>
          </footer>
        </div>
      </div>
    </article>

    <ContentShare
      :open="shareOpen"
      :title="article?.title || '星页文章'"
      :summary="article?.summary"
      :path="`/blog/${encodeURIComponent(slug)}`"
      @close="shareOpen = false"
    />
  </div>
</template>

<style src="../../assets/css/editorial-refresh.css"></style>

<style scoped>
.editorial-article-head { margin: 0 auto 36px; }
.editorial-article-head h1 { overflow-wrap: anywhere; }
.editorial-article-head > p { color: var(--public-muted); font-size: 17px; line-height: 1.9; }
.editorial-author { display: flex; align-items: center; color: var(--public-muted); font-size: 14px; }
.editorial-article-cover { width: 100%; max-height: 480px; border-radius: 16px; }
.editorial-article-layout { display: grid; justify-content: center; gap: 40px; }
.editorial-article-layout > div { min-width: 0; }
.editorial-outline { position: sticky; top: 110px; align-self: start; gap: 10px; overflow-y: auto; font-size: 14px; }
.editorial-outline strong { margin-bottom: 6px; font-size: 15px; }
.editorial-outline a { color: var(--public-muted); overflow-wrap: anywhere; }
.editorial-outline a.sub { font-size: 13px; }
.editorial-richtext { overflow-wrap: anywhere; }
.editorial-richtext :deep(:is(h1,h2,h3,h4)) { line-height: 1.6; margin: 32px 0 18px; scroll-margin-top: 110px; }
.editorial-richtext :deep(h1) { font-size: 30px; }
.editorial-richtext :deep(p) { margin: 18px 0; }
.editorial-richtext :deep(img), .editorial-richtext :deep(video) { max-width: 100%; height: auto; border-radius: 8px; margin: 24px auto; }
.editorial-richtext :deep(a) { color: var(--public-violet); text-decoration: underline; text-underline-offset: 4px; }
.editorial-richtext :deep(ul), .editorial-richtext :deep(ol) { padding-left: 26px; }
.editorial-richtext :deep(blockquote) { margin: 24px 0; border-left: 4px solid #bfabd9; }
.editorial-richtext :deep(pre) { overflow-x: auto; padding: 20px; border-radius: 8px; background: #ece7e1; font-size: 14px; }
.editorial-richtext :deep(table) { display: block; max-width: 100%; overflow-x: auto; border-collapse: collapse; font-size: 15px; margin: 24px 0; }
.editorial-richtext :deep(td), .editorial-richtext :deep(th) { padding: 12px 16px; border: 1px solid var(--public-line-strong); }
.editorial-article .editorial-tags { margin-top: 32px; }
.editorial-article-foot {
  display: flex;
  justify-content: space-between;
  flex-wrap: wrap;
  margin-top: 32px;
  padding-top: 24px;
  border-top: 1px solid var(--public-line);
  font-size: 14px;
  color: var(--public-violet);
}
.editorial-article-foot a { display: inline-flex; align-items: center; gap: 8px; }

@media (max-width: 1050px) { .editorial-article-layout { gap: 24px; } }

@media (max-width: 720px) { .editorial-outline { position: static; padding: 20px; border: 1px solid var(--public-line); border-radius: 12px; } }

.blog-reader {
  width: min(1120px, calc(100% - 2 * var(--public-gutter)));
  padding-top: 18px;
  overflow-wrap: anywhere;
}
.blog-status { min-height: 42dvh; align-content: center; }
.blog-status h1 { margin: 0; color: var(--public-ink); font-size: clamp(22px, 3vw, 28px); }
.blog-reader button, .editorial-actions a { min-height: 44px; border-radius: var(--sp-field-radius); }
.editorial-actions a { display: inline-flex; align-items: center; padding-inline: 12px; }
.editorial-back { min-height: 44px; margin-bottom: 16px; }
.editorial-back:hover, .editorial-article-foot a:first-child:hover, .editorial-actions a:hover {
  color: var(--public-violet);
  text-decoration: underline;
  text-underline-offset: 4px;
}

.editorial-article-head {
  display: grid;
  grid-template-columns: minmax(0, 1fr) 41%;
  align-items: center;
  gap: clamp(24px, 4vw, 60px);
  max-width: none;
  padding-bottom: clamp(28px, 3.5vw, 48px);
  margin-bottom: clamp(28px, 3.5vw, 48px);
  border-bottom: 1px solid var(--public-line-strong);
}
.editorial-kicker { font-size: 13px; gap: 6px 16px; }
.editorial-kicker span:first-child {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  color: var(--public-coral);
  font-weight: 700;
}
.editorial-kicker span:first-child::before {
  content: "";
  width: 12px;
  height: 17px;
  background: currentColor;
  clip-path: polygon(0 0, 100% 0, 100% 100%, 50% 76%, 0 100%);
}
.blog-duration { display: inline-flex; align-items: center; gap: 5px; }
.editorial-article-head h1 {
  margin: 16px 0;
  font-size: clamp(28px, 3vw, 42px);
  line-height: 1.4;
  text-wrap: balance;
}
.blog-byline p { margin: 0; color: var(--public-muted); font-size: 16px; line-height: 1.85; }
.editorial-author { margin: 24px 0 0; justify-content: flex-start; flex-wrap: wrap; gap: 12px 24px; }
.editorial-author span { color: var(--public-ink-soft); font-weight: 600; }
.editorial-author button { background: var(--public-surface); color: var(--public-violet); }
.editorial-author button:hover { border-color: currentColor; background: var(--public-violet-soft); }
.blog-cover {
  position: relative;
  display: grid;
  place-items: center;
  width: 100%;
  aspect-ratio: 3 / 2;
  max-height: 380px;
  border-radius: var(--sp-panel-radius);
  background: var(--sp-canvas);
  color: var(--public-muted);
  font-size: 14px;
}
.editorial-article-cover { position: absolute; inset: 0; height: 100%; object-fit: contain; }
.blog-cover-error { display: grid; justify-items: center; gap: 8px; }
.blog-paint { background: var(--public-sky) url("@starpage/ui/art/paint.webp") center / cover no-repeat; }

.editorial-article-layout { grid-template-columns: minmax(0, 760px); }
.editorial-article-layout.with-outline {
  grid-template-columns: minmax(0, 228px) minmax(0, 760px);
  gap: clamp(32px, 5vw, 74px);
}
.editorial-outline { display: block; max-height: none; overflow: visible; }
.editorial-outline summary {
  padding: 8px 0 12px;
  font-size: 16px;
  font-weight: 700;
  cursor: pointer;
}
.editorial-outline summary::marker { color: var(--public-violet); }
.editorial-outline nav {
  max-height: max(160px, calc(100dvh - 200px));
  overflow-y: auto;
  overscroll-behavior: contain;
}
.editorial-outline a {
  display: block;
  padding: 10px 12px;
  border-left: 2px solid var(--public-line);
  line-height: 1.65;
}
.editorial-outline a.sub { padding-left: 28px; }
.editorial-outline a:is(:hover, [aria-current]) {
  border-color: var(--public-violet);
  background: var(--public-violet-soft);
  color: var(--public-violet);
}
.editorial-outline a:focus-visible { outline-offset: -3px; }

.editorial-richtext { font-size: 16px; line-height: 2; color: var(--public-ink-soft); }
.editorial-richtext :deep(:is(h1, h2, h3, h4)) {
  margin: 1.65em 0 .65em;
  color: var(--public-ink);
  line-height: 1.5;
  scroll-margin-top: 16px;
}
.editorial-richtext :deep(h2) {
  padding-left: .6em;
  border-left: 4px solid var(--sp-sun);
  font-size: clamp(21px, 2vw, 25px);
}
.editorial-richtext :deep(h3) { font-size: 19px; }
.editorial-richtext :deep(> :first-child) { margin-top: 0; }
.editorial-richtext :deep(li::marker) { color: var(--public-coral); }
.editorial-richtext :deep(blockquote) {
  margin-inline: 0;
  padding: 16px 20px;
  background: var(--public-violet-soft);
  border-left-color: var(--public-violet);
}
.editorial-richtext :deep(blockquote > :first-child) { margin-top: 0; }
.editorial-richtext :deep(blockquote > :last-child) { margin-bottom: 0; }
.editorial-richtext :deep(audio) { max-width: 100%; }
.editorial-richtext :deep(th) { color: var(--public-ink); background: var(--public-violet-soft); }
.editorial-richtext :deep(:is(th, td)) { min-width: 7em; padding: 10px 14px; }
.editorial-tags span { padding: 0; background: transparent; font-size: 13px; }
.editorial-tags span::before { content: "#"; margin-right: 2px; color: var(--public-coral); }
.editorial-article-foot { align-items: center; gap: 12px; }
.editorial-article-foot a { min-height: 44px; }
.editorial-article-foot a:first-child { color: var(--public-muted); }

@media (max-width: 880px) {
  .editorial-article-layout.with-outline { grid-template-columns: minmax(0, 760px); gap: 24px; }
  .editorial-outline {
    position: static;
    padding: 0 16px;
    background: var(--public-surface);
    border: 1px solid var(--public-line);
    border-radius: var(--sp-panel-radius);
  }
  .editorial-outline summary { padding: 12px 0; font-size: 15px; }
  .editorial-outline nav { margin-bottom: 14px; max-height: min(34dvh, 260px); }
}
@media (max-width: 720px) {
  .blog-reader { padding-block: 10px 44px; }
  .editorial-back { margin-bottom: 10px; }
  .editorial-article-head { grid-template-columns: minmax(0, 1fr); gap: 20px; }
  .editorial-article-head h1 { margin: 12px 0; font-size: clamp(25px, 6vw, 32px); }
  .blog-byline p { font-size: 15px; }
  .editorial-author { margin-top: 14px; justify-content: space-between; }
  .blog-cover { max-height: 320px; }
  .editorial-article-foot { margin-top: 24px; padding-top: 16px; }
  .editorial-article-foot .public-primary-cta { padding-inline: 12px; font-size: 14px; }
}
</style>
