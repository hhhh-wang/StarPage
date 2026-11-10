<script setup lang="ts">
import SiteIcon from "~/components/SiteIcon.vue";
import { useSiteApi } from "~/composables/useSiteApi";
import type { PublicationCard } from "~/types";

const route = useRoute();
const api = useSiteApi();
const { data, error } = await useAsyncData(`topic-${route.params.id}`, () =>
  api.get<{ topic: { id: string; title: string; description: string; coverUrl: string; workIds: string[] }; items: PublicationCard[] }>(`/api/public/v1/cms/topics/${String(route.params.id)}`),
);

useSeoMeta({
  title: computed(() => `${data.value?.topic.title || "专题"} · 星页 StarPage`),
  description: computed(() => data.value?.topic.description || "星页人工精选专题。"),
  ogImage: computed(() => data.value?.topic.coverUrl || data.value?.items[0]?.coverUrl || ""),
});
</script>

<template>
  <div v-if="error" class="public-empty page-padding"><SiteIcon name="grid" :size="28" /><strong>专题不存在或已下线</strong><NuxtLink class="public-primary-cta" to="/square">回到广场</NuxtLink></div>
  <div v-else-if="data" class="topic-page">
    <section class="topic-hero">
      <div class="topic-hero-copy"><p class="public-eyebrow">EDITOR'S TOPIC</p><h1>{{ data.topic.title }}</h1><p>{{ data.topic.description }}</p><span>{{ data.items.length }} 部精选作品</span></div>
      <div class="topic-hero-art" :style="{ backgroundImage: `url(${data.topic.coverUrl || data.items[0]?.coverUrl})` }" />
    </section>
    <section class="public-content section-narrow">
      <div class="series-list-head"><h2>专题作品</h2><span>由运营人工编排，按专题顺序阅读。</span></div>
      <div class="topic-work-grid">
        <NuxtLink v-for="(work, index) in data.items" :key="work.id" :to="`/read/${work.id}`" class="topic-work-card">
          <div class="topic-work-cover" :style="{ backgroundImage: `url(${work.coverUrl})` }"><span>{{ String(index + 1).padStart(2, "0") }}</span></div>
          <div><h3>{{ work.title }}</h3><p>{{ work.summary }}</p><span>{{ work.authorName }} · {{ work.pageCount }} 页</span></div>
        </NuxtLink>
      </div>
      <div v-if="!data.items.length" class="public-empty"><SiteIcon name="book" :size="24" /><strong>专题作品正在准备中</strong></div>
    </section>
  </div>
</template>

<style scoped>
.topic-page { padding-bottom: 70px; }
.topic-hero { display: grid; grid-template-columns: 1.1fr .9fr; gap: 28px; max-width: 1180px; margin: 28px auto 0; padding: 0 32px; }
.topic-hero-copy { align-self: center; padding: 32px; border-radius: 20px; background: linear-gradient(135deg,#fff,#f7f2ff); border: 1px solid #ebe2f3; }
.topic-hero-copy h1 { margin: 10px 0; font-family: "Noto Serif SC",serif; font-size: clamp(34px,4vw,54px); font-weight: 600; }
.topic-hero-copy > p:not(.public-eyebrow) { margin: 0 0 14px; color: #746b80; line-height: 1.9; }
.topic-hero-copy > span { color: #8c7ba8; font-size: 12px; }
.topic-hero-art { min-height: 300px; border-radius: 20px; background-position: center; background-size: cover; box-shadow: 0 20px 50px rgba(48,31,75,.14); }
.topic-work-grid { display: grid; grid-template-columns: repeat(auto-fill,minmax(240px,1fr)); gap: 16px; }
.topic-work-card { overflow: hidden; border: 1px solid #ece4f4; border-radius: 14px; background: #fff; transition: transform .18s ease,box-shadow .18s ease; }
.topic-work-card:hover { transform: translateY(-3px); box-shadow: 0 16px 34px rgba(48,31,75,.1); }
.topic-work-cover { position: relative; aspect-ratio: 4/3; background-position: center; background-size: cover; }
.topic-work-cover span { position: absolute; left: 10px; top: 10px; padding: 3px 8px; border-radius: 999px; color: #fff; background: rgba(29,20,40,.45); font-size: 11px; }
.topic-work-card > div:last-child { padding: 12px 14px 14px; }
.topic-work-card h3 { margin: 0 0 5px; font-family: "Noto Serif SC",serif; font-size: 17px; }
.topic-work-card p { display: -webkit-box; overflow: hidden; margin: 0 0 6px; color: #746b80; font-size: 12px; line-height: 1.6; -webkit-box-orient: vertical; -webkit-line-clamp: 2; }
.topic-work-card > div:last-child > span { color: #9b93a3; font-size: 11px; }
@media (max-width: 800px) { .topic-hero { grid-template-columns: 1fr; padding: 0 16px; } .topic-hero-art { min-height: 220px; } .topic-hero-copy { padding: 22px; } }
</style>
