<script setup lang="ts">
import SiteIcon from "~/components/SiteIcon.vue";
import { useSiteApi } from "~/composables/useSiteApi";
import type { Activity } from "~/types";

const api = useSiteApi();
const { data: activities, pending } = await useAsyncData("public-activities", () => api.get<Activity[]>("/api/public/v1/cms/activities"));
const activeLevel = ref("全部");
const levels = computed(() => ["全部", ...Array.from(new Set((activities.value ?? []).map((item) => item.level)))]);
const filtered = computed(() => activeLevel.value === "全部" ? activities.value ?? [] : (activities.value ?? []).filter((item) => item.level === activeLevel.value));
const featured = computed(() => (activities.value ?? []).filter((item) => item.featured).slice(0, 2));

useSeoMeta({
  title: "活动与赛事 · 星页 StarPage",
  description: "关注星页原创绘本征集、亲子创作工作坊与校园 AIGC 活动。",
});
</script>

<template>
  <div class="activities-page">
    <section class="activities-hero"><div><p class="public-eyebrow">EVENTS & OPEN CALLS</p><h1>让创作，<br />在真实的相遇里<em>继续发生</em></h1><p>征集、展映、工作坊和校园活动。带着你的故事，来和更多讲故事的人见面。</p></div><div class="activities-hero-ticket"><span>OPEN CALL / 2026</span><strong>把家乡<br />写成一本书</strong><small>全国青少年原创绘本征集</small><i>✦</i></div></section>
    <section class="public-content activities-content">
      <div class="activities-filter"><div class="public-segmented"><button v-for="level in levels" :key="level" :class="{ active: activeLevel === level }" @click="activeLevel = level">{{ level }}</button></div><span>共 {{ filtered.length }} 个活动</span></div>
      <div v-if="pending" class="activity-public-grid"><div v-for="i in 4" :key="i" class="activity-public-card skeleton-card"><div class="skeleton activity-public-cover" /></div></div>
      <div v-else-if="filtered.length" class="activity-public-grid">
        <NuxtLink v-for="activity in filtered" :key="activity.id" :to="`/activities/${activity.id}`" class="activity-public-card" :class="{ featured: activity.featured }">
          <div class="activity-public-cover" :style="{ backgroundImage: `url(${activity.coverUrl})` }"><span>{{ activity.level }} · {{ activity.kind }}</span><div class="activity-date-chip"><strong>{{ new Date(activity.startAt).getDate() }}</strong><small>{{ new Intl.DateTimeFormat("en",{month:"short"}).format(new Date(activity.startAt)).toUpperCase() }}</small></div></div>
          <div class="activity-public-copy"><h3>{{ activity.title }}</h3><p>{{ activity.summary }}</p><div class="activity-public-meta"><span><SiteIcon name="calendar" :size="13" /> {{ formatDate(activity.startAt,{month:"long",day:"numeric"}) }}</span><span><SiteIcon name="users" :size="13" /> {{ activity.signupCount }} / {{ activity.capacity }}</span><span><SiteIcon name="compass" :size="13" /> {{ activity.location }}</span></div><span class="activity-read-more">查看详情 <SiteIcon name="arrow-right" :size="14" /></span></div>
        </NuxtLink>
      </div>
      <div v-else class="public-empty"><SiteIcon name="calendar" :size="28" /><strong>暂时没有此类活动</strong><p>关注星页博客，新的活动会第一时间发布。</p></div>
    </section>
    <section class="activities-callout"><div><p class="public-eyebrow">A STORY DESERVES A STAGE</p><h2>有一个故事，<br />正在等一个更大的舞台？</h2><p>把作品发布到广场，我们会在征集中找到它。</p></div><NuxtLink class="public-primary-cta light" to="/square">去作品广场 <SiteIcon name="arrow-right" :size="16" /></NuxtLink></section>
  </div>
</template>
