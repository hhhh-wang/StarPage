<script setup lang="ts">
import { computed, onMounted, ref } from "vue";
import { useRouter } from "vue-router";
import { formatApiError } from "@starpage/api-client";

import AppIcon from "../components/AppIcon.vue";
import { api } from "../lib/api";
import { useSessionStore } from "../stores/session";
import { useToastStore } from "../stores/toast";
import type { Job, JobList, Tool } from "../types";

const router = useRouter();
const session = useSessionStore();
const toast = useToastStore();
const tools = ref<Tool[]>([]);
const recentJobs = ref<Job[]>([]);
const loading = ref(true);
const activeCategory = ref("全部");
const search = ref("");

const categories = computed(() => ["全部", ...Array.from(new Set(tools.value.map((tool) => tool.category)))]);
const filteredTools = computed(() => {
  const query = search.value.trim().toLowerCase();
  return tools.value.filter((tool) => {
    if (activeCategory.value !== "全部" && tool.category !== activeCategory.value) return false;
    if (query && !`${tool.name} ${tool.description} ${tool.category}`.toLowerCase().includes(query)) return false;
    return true;
  });
});
const featuredTools = computed(() => tools.value.filter((tool) => ["chat", "text-to-image", "ai-video"].includes(tool.key)));
const recentSucceeded = computed(() => recentJobs.value.filter((job) => job.status === "succeeded").slice(0, 4));
const toolGradients: Record<string, string> = {
  chat: "linear-gradient(145deg,#efe7ff,#d8c8ff)",
  "text-to-image": "linear-gradient(145deg,#fff0e4,#f6c8a9)",
  "image-to-image": "linear-gradient(145deg,#e7f5f3,#b9dfd9)",
  "ai-video": "linear-gradient(145deg,#e4ecf7,#b8c9e4)",
  doodle: "linear-gradient(145deg,#fff4cf,#f3d88d)",
  eraser: "linear-gradient(145deg,#f8e8df,#e2c7b6)",
  inpaint: "linear-gradient(145deg,#f3e8ff,#d7c2ed)",
  outpaint: "linear-gradient(145deg,#e3f7f1,#b7e4d7)",
  cutout: "linear-gradient(145deg,#e8f1f8,#bfd5e7)",
  background: "linear-gradient(145deg,#fde8e3,#f3bfb2)",
  "voice-clone": "linear-gradient(145deg,#fbe8ee,#eec4d2)",
  tts: "linear-gradient(145deg,#eee8f8,#d5c7ea)",
  "prompt-translate": "linear-gradient(145deg,#edf3f7,#c8d7e1)",
};

async function load() {
  loading.value = true;
  try {
    const [toolList, jobList] = await Promise.all([
      api.get<Tool[]>("/api/v1/tools"),
      api.get<JobList>("/api/v1/jobs", { pageSize: 12 }),
    ]);
    tools.value = toolList;
    recentJobs.value = jobList.items;
  } catch (error) {
    toast.error(formatApiError(error));
  } finally {
    loading.value = false;
  }
}

function openTool(tool: Tool) {
  void router.push(`/tools/${tool.key}`);
}

function jobTitle(job: Job) {
  return tools.value.find((item) => item.capability === job.capability)?.name || job.capability;
}

function firstImage(job: Job): string {
  const images = job.output?.images;
  return Array.isArray(images) && typeof images[0] === "string" ? images[0] : "";
}

onMounted(load);
</script>

<template>
  <div class="tools-view">
    <section class="tools-hero">
      <div>
        <p class="eyebrow">AI CREATIVE TOOLBOX</p>
        <h2>让灵感<br /><em>换一种方式发生</em></h2>
        <p>一张画、一段视频、一个角色，或者一个还没有想清楚的问题。选一个工具，从此刻开始。</p>
        <div class="tools-hero-meta"><span><AppIcon name="sparkles" :size="14" /> {{ tools.length }} 个创作工具</span><span><AppIcon name="shield" :size="14" /> 统一内容审核</span><span><AppIcon name="credit" :size="14" /> {{ session.balance }} 积分可用</span></div>
      </div>
      <div class="tools-hero-art">
        <div class="tool-orbit orbit-one"><AppIcon name="image" :size="25" /></div>
        <div class="tool-orbit orbit-two"><AppIcon name="type" :size="22" /></div>
        <div class="tool-orbit orbit-three"><AppIcon name="music" :size="22" /></div>
        <div class="tool-center-mark"><AppIcon name="wand" :size="35" /></div>
        <div class="tool-art-card card-a"><span>以文字作画</span><strong>月光下的纸鹤</strong><small>柔光水彩 · 4:3</small></div>
        <div class="tool-art-card card-b"><span>正在生成</span><div class="tiny-progress"><i /></div><strong>AI 场景</strong><small>已完成 86%</small></div>
      </div>
    </section>

    <div class="tools-feature-strip">
      <button v-for="tool in featuredTools" :key="tool.key" class="featured-tool" @click="openTool(tool)">
        <span class="featured-tool-icon" :style="{ background: toolGradients[tool.key] }"><AppIcon :name="tool.capability === 'text' ? 'type' : tool.capability === 'video' ? 'video' : 'image'" :size="21" /></span>
        <span><strong>{{ tool.name }}</strong><small>{{ tool.description }}</small></span>
        <span class="featured-cost">{{ tool.memberPoints }} 积分起</span>
        <AppIcon name="chevron-right" :size="16" />
      </button>
    </div>

    <div class="tools-section-head"><div><p class="eyebrow">ALL TOOLS</p><h3>所有工具</h3></div><label class="search-field tools-search"><AppIcon name="search" :size="16" /><input v-model="search" placeholder="搜索工具" /></label></div>
    <div class="category-tabs"><button v-for="category in categories" :key="category" :class="{ active: activeCategory === category }" @click="activeCategory = category">{{ category }}</button></div>

    <div v-if="loading" class="tool-card-grid">
      <div v-for="i in 9" :key="i" class="tool-card skeleton-card"><div class="skeleton tool-card-art" /><div class="skeleton line" /></div>
    </div>
    <div v-else class="tool-card-grid">
      <button v-for="tool in filteredTools" :key="tool.key" class="tool-card" @click="openTool(tool)">
        <div class="tool-card-art" :style="{ background: toolGradients[tool.key] || 'linear-gradient(145deg,#f2edff,#dcd0f8)' }">
          <span class="tool-art-symbol"><AppIcon :name="tool.key === 'chat' ? 'type' : tool.capability === 'video' ? 'video' : tool.key.includes('voice') || tool.key === 'tts' ? 'mic' : tool.key.includes('doodle') ? 'edit' : tool.key.includes('cutout') ? 'maximize' : 'image'" :size="32" /></span>
          <span class="tool-category">{{ tool.category }}</span>
          <span class="tool-points">{{ tool.memberPoints }} 积分</span>
        </div>
        <div class="tool-card-copy"><div><h4>{{ tool.name }}</h4><p>{{ tool.description }}</p></div><span class="tool-open"><AppIcon name="chevron-right" :size="15" /></span></div>
      </button>
    </div>

    <div v-if="recentSucceeded.length" class="recent-results">
      <div class="tools-section-head"><div><p class="eyebrow">RECENT OUTPUTS</p><h3>最近的创作结果</h3></div><RouterLink to="/jobs" class="section-link">全部记录 <AppIcon name="chevron-right" :size="14" /></RouterLink></div>
      <div class="recent-result-grid">
        <article v-for="job in recentSucceeded" :key="job.id">
          <div class="recent-result-art" :style="{ backgroundImage: firstImage(job) ? `url(${firstImage(job)})` : undefined }"><span v-if="!firstImage(job)" class="result-placeholder"><AppIcon name="sparkles" :size="22" /></span></div>
          <div><strong>{{ jobTitle(job) }}</strong><small>{{ new Date(job.createdAt).toLocaleDateString("zh-CN") }} · {{ job.cost }} 积分</small></div>
        </article>
      </div>
    </div>
  </div>
</template>
