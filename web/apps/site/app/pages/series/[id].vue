<script setup lang="ts">
import SiteIcon from "~/components/SiteIcon.vue";
import { useSiteApi } from "~/composables/useSiteApi";
import type { PublicationCard } from "~/types";

const route = useRoute();
const api = useSiteApi();
const { data, error } = await useAsyncData(`series-${route.params.id}`, () =>
  api.get<{ series: { id: string; title: string; description: string; coverUrl: string; tags: string[]; workCount: number; updatedAt: string }; items: PublicationCard[]; total: number }>(`/api/public/v1/community/series/${String(route.params.id)}`),
);

useSeoMeta({
  title: computed(() => `${data.value?.series.title || "系列"} · 星页 StarPage`),
  description: computed(() => data.value?.series.description || "星页原创系列绘本。"),
  ogImage: computed(() => data.value?.series.coverUrl || ""),
});
</script>

<template>
  <div v-if="error" class="public-empty page-padding"><SiteIcon name="book" :size="28" /><strong>系列不存在</strong><NuxtLink class="public-primary-cta" to="/square">回到广场</NuxtLink></div>
  <div v-else-if="data" class="series-page">
    <section class="series-hero">
      <div class="series-hero-cover" :style="{ backgroundImage: `url(${data.series.coverUrl})` }"><span>{{ data.series.workCount }} 集</span></div>
      <div class="series-hero-copy">
        <p class="public-eyebrow">A STORY SERIES</p>
        <h1>{{ data.series.title }}</h1>
        <p>{{ data.series.description }}</p>
        <div class="series-tags"><span v-for="tag in data.series.tags" :key="tag">{{ tag }}</span></div>
        <div class="series-meta"><span><SiteIcon name="book" :size="15" /> {{ data.total }} 个故事</span><span><SiteIcon name="calendar" :size="15" /> 更新于 {{ formatDate(data.series.updatedAt, { month: "long", day: "numeric" }) }}</span></div>
      </div>
    </section>
    <section class="public-content section-narrow">
      <div class="series-list-head"><h2>按顺序阅读</h2><span>每一本都可以独立阅读，按顺序会发现更多小细节。</span></div>
      <div class="series-work-list">
        <NuxtLink v-for="(work, index) in data.items" :key="work.id" :to="`/read/${work.id}`">
          <span class="series-index">{{ String(index + 1).padStart(2, "0") }}</span>
          <div class="series-work-cover" :style="{ backgroundImage: `url(${work.coverUrl})` }" />
          <div><h3>{{ work.title }}</h3><p>{{ work.summary }}</p><span>{{ work.authorName }} · {{ work.pageCount }} 页 · {{ work.style }}</span></div>
          <div class="series-work-stats"><span><SiteIcon name="heart" :size="14" /> {{ work.likeCount }}</span><span><SiteIcon name="eye" :size="14" /> {{ work.viewCount }}</span></div>
          <SiteIcon name="arrow-right" :size="18" />
        </NuxtLink>
      </div>
    </section>
  </div>
</template>
