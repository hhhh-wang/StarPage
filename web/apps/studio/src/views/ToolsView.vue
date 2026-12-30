<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from "vue";
import { formatApiError } from "@starpage/api-client";

import AppIcon from "../components/AppIcon.vue";
import { api } from "../lib/api";
import { useSessionStore } from "../stores/session";
import type { Job, JobList, Tool } from "../types";

const session = useSessionStore();
const tools = ref<Tool[]>([]);
const recentJobs = ref<Job[]>([]);
const loading = ref(true);
const loadError = ref("");
const recentError = ref("");
const recentLoading = ref(true);
let loadVersion = 0;
let recentVersion = 0;
const activeCategory = ref("全部");
const search = ref("");
const searchInput = ref<HTMLInputElement | null>(null);

const categories = computed(() => ["全部", ...Array.from(new Set(tools.value.map((tool) => tool.category)))]);
const filteredTools = computed(() => {
  const query = search.value.trim().toLowerCase();
  return tools.value.filter((tool) => {
    if (activeCategory.value !== "全部" && tool.category !== activeCategory.value) return false;
    if (query && !`${tool.name} ${tool.description} ${tool.category} ${tool.key}`.toLowerCase().includes(query)) return false;
    return true;
  });
});
const featuredKeys = ["chat", "text-to-image", "image-to-image", "tts"];
const featuredTools = computed(() => {
  if (search.value.trim() || activeCategory.value !== "全部") return [];
  return featuredKeys
    .map((key) => tools.value.find((tool) => tool.key === key))
    .filter((tool): tool is Tool => Boolean(tool));
});
const catalogTools = computed(() => filteredTools.value.filter((tool) => !featuredTools.value.includes(tool)));
const recentSucceeded = computed(() => recentJobs.value.filter((job) => job.status === "succeeded").slice(0, 4));

const toolIcons: Record<string, string> = {
  chat: "book", "prompt-translate": "type", "image-to-image": "layers",
  doodle: "edit", eraser: "wand", inpaint: "palette", outpaint: "maximize",
  cutout: "user", background: "image", "voice-clone": "mic", tts: "music",
};
const capabilityIcons: Record<string, string> = {
  text: "type", story: "book", storyboard: "cards", character: "user", image: "image",
  image_edit: "palette", page_image: "image", tts: "mic", video: "video", export: "download",
};

async function loadTools() {
  const version = ++loadVersion;
  loading.value = true;
  loadError.value = "";
  try {
    const list = await api.get<Tool[]>("/api/v1/tools");
    if (version !== loadVersion) return;
    tools.value = list.filter((tool) => tool.enabled);
    if (!categories.value.includes(activeCategory.value)) activeCategory.value = "全部";
  } catch (error) {
    if (version === loadVersion) loadError.value = formatApiError(error);
  } finally {
    if (version === loadVersion) loading.value = false;
  }
}

async function loadRecent() {
  const version = ++recentVersion;
  recentLoading.value = true;
  recentError.value = "";
  try {
    const list = await api.get<JobList>("/api/v1/jobs", { status: "succeeded", pageSize: 4 });
    if (version === recentVersion) recentJobs.value = list.items;
  } catch (error) {
    if (version === recentVersion) recentError.value = formatApiError(error);
  } finally {
    if (version === recentVersion) recentLoading.value = false;
  }
}

function load() {
  tools.value = [];
  recentJobs.value = [];
  void loadTools();
  void loadRecent();
}

function clearFilters() { search.value = ""; activeCategory.value = "全部"; }
function catalogCost(tool: Tool) { return session.plan?.level ? tool.memberPoints : tool.points; }

const resultNames: Record<string, string> = {
  story: "故事生成", storyboard: "分镜生成", page_image: "页面生图", character: "角色形象",
  export: "作品导出", video: "视频生成", tts: "语音合成", image: "图片生成", image_edit: "图像编辑", text: "文本生成",
};

function jobTitle(job: Job) {
  const parameters = job.input?.parameters as Record<string, unknown> | undefined;
  const source = tools.value.find((item) => item.key === parameters?.tool);
  return source?.name || resultNames[job.capability] || "创作结果";
}

function firstImage(job: Job): string {
  const images = job.output?.images;
  return Array.isArray(images) && typeof images[0] === "string" ? images[0] : "";
}

function jobSummary(job: Job) {
  const prompt = job.input?.prompt;
  return typeof prompt === "string" ? prompt.trim() : "";
}

function jobDate(value: string) {
  const date = new Date(value);
  return Number.isFinite(date.getTime()) ? date.toLocaleDateString("zh-CN") : "时间未知";
}

watch(() => session.user?.id, () => {
  clearFilters();
  load();
});
onMounted(load);
onBeforeUnmount(() => { loadVersion++; recentVersion++; });
</script>

<template>
  <div class="tools-view">
    <header class="tools-hero">
      <h2>AI 创作工具</h2>
      <div class="tools-hero-meta">
        <RouterLink to="/billing"><AppIcon name="credit" :size="17" /> {{ session.formattedBalance }} 可用积分</RouterLink>
        <RouterLink to="/jobs"><AppIcon name="clock" :size="17" /> 任务与历史结果</RouterLink>
      </div>
    </header>

    <section class="tools-catalog" aria-label="所有工具">
      <div class="tools-section-head">
        <div class="category-tabs" role="group" aria-label="工具分类">
          <button
            v-for="category in categories" :key="category"
            :aria-pressed="activeCategory === category" :class="{ active: activeCategory === category }"
            @click="activeCategory = category"
          >{{ category }}</button>
        </div>
        <div class="search-field tools-search" role="search">
          <AppIcon name="search" :size="18" />
          <input ref="searchInput" v-model="search" type="search" aria-label="搜索工具名称或用途" placeholder="搜索名称或用途" />
          <button v-if="search" aria-label="清除搜索" @click="search = ''; searchInput?.focus()"><AppIcon name="close" :size="16" /></button>
        </div>
      </div>
      <div v-if="loading" class="tool-card-grid" aria-busy="true" role="status" aria-label="正在加载工具">
        <div v-for="i in 6" :key="i" class="tool-card skeleton-card" aria-hidden="true">
          <div class="skeleton tool-card-art" /><div class="skeleton line" />
        </div>
      </div>
      <div v-else-if="loadError" class="page-load-error" role="alert">
        <strong>工具暂时无法加载</strong>
        <p>{{ loadError }}</p>
        <button class="secondary-button" @click="loadTools">重新加载</button>
      </div>
      <template v-else>
        <p v-if="tools.length" class="catalog-count" role="status">
          {{ filteredTools.length }} 个匹配 · 实际消耗以提交前预估为准
        </p>
        <div v-if="featuredTools.length" class="tools-feature-strip">
          <RouterLink
            v-for="tool in featuredTools" :key="tool.key" class="tool-card featured-tool"
            :data-tool="tool.key" :to="`/tools/${tool.key}`"
          >
            <span class="featured-art" aria-hidden="true" />
            <div class="featured-copy">
              <div class="tool-name"><h3>{{ tool.name }}</h3><AppIcon name="chevron-right" :size="17" /></div>
              <p>{{ tool.description }}</p>
              <div class="tool-info">
                <span class="featured-cost">目录价 {{ catalogCost(tool) }} 积分起</span>
                <span v-if="tool.inputs.includes('image')">需参考图</span>
              </div>
            </div>
          </RouterLink>
        </div>
        <div v-if="catalogTools.length" class="tool-card-grid">
          <RouterLink
            v-for="tool in catalogTools" :key="tool.key" class="tool-card catalog-tool"
            :data-kind="tool.capability" :to="`/tools/${tool.key}`"
          >
            <span class="tool-card-art">
              <AppIcon :name="toolIcons[tool.key] || capabilityIcons[tool.capability] || 'sparkles'" :size="22" />
            </span>
            <div class="catalog-copy">
              <div class="tool-name"><h3>{{ tool.name }}</h3><AppIcon name="chevron-right" :size="16" /></div>
              <p>{{ tool.description }}</p>
              <div class="tool-info">
                <span>{{ tool.category }}</span>
                <span v-if="tool.key === 'voice-clone' && tool.runMode !== 'unavailable'">本人授权</span>
                <span v-else-if="tool.inputs.includes('image') && tool.key !== 'doodle'">需参考图</span>
                <span v-if="tool.runMode === 'unavailable'" class="tool-points">暂未开放</span>
                <span v-else-if="tool.runMode === 'local-preview'" class="tool-points">本地免费预览</span>
                <span v-else class="tool-points">{{ catalogCost(tool) }} 积分起</span>
              </div>
            </div>
          </RouterLink>
        </div>
        <div v-if="!filteredTools.length" class="empty-state" role="status">
          <AppIcon :name="tools.length ? 'search' : 'grid'" :size="28" />
          <strong>{{ tools.length ? "没有匹配的工具" : "暂时没有开放的工具" }}</strong>
          <template v-if="tools.length">
            <p>尝试其他关键词或分类。</p>
            <button class="secondary-button" @click="clearFilters">清除筛选</button>
          </template>
          <button v-else class="secondary-button" @click="loadTools">重新加载</button>
        </div>
      </template>
    </section>

    <section class="recent-results" aria-labelledby="recent-title">
      <div class="tools-section-head">
        <h3 id="recent-title">最近的创作结果</h3>
        <RouterLink to="/jobs" class="section-link">全部记录 <AppIcon name="chevron-right" :size="15" /></RouterLink>
      </div>
      <div v-if="recentLoading" class="recent-result-grid" role="status" aria-label="正在加载历史结果" aria-busy="true">
        <div v-for="i in 4" :key="i" class="skeleton" />
      </div>
      <div v-else-if="recentError" class="tools-recent-error" role="alert">
        <span>历史结果暂未加载：{{ recentError }}</span>
        <button class="text-button" @click="loadRecent">重试</button>
      </div>
      <div v-else-if="recentSucceeded.length" class="recent-result-grid">
        <RouterLink v-for="job in recentSucceeded" :key="job.id" :to="{ path: '/jobs', query: { job: job.id } }">
          <div class="recent-result-art" v-media-background="firstImage(job)">
            <span class="result-placeholder"><AppIcon :name="capabilityIcons[job.capability] || 'sparkles'" :size="22" /></span>
          </div>
          <div class="recent-copy">
            <strong>{{ jobTitle(job) }}</strong>
            <p v-if="jobSummary(job)" :title="jobSummary(job)">{{ jobSummary(job) }}</p>
            <small>{{ jobDate(job.createdAt) }} · {{ job.cost }} 积分</small>
          </div>
        </RouterLink>
      </div>
      <p v-else class="tools-recent-empty">还没有完成的任务，生成后的结果会出现在这里。</p>
    </section>
  </div>
</template>

<style scoped>
.tools-hero { position: relative; grid-template-columns: 1.15fr .85fr; align-items: center; }
.tools-hero h2 { font-family: var(--font-ui); line-height: 1.35; }
.tools-hero h2 em { color: #e6c48f; font-style: normal; }
.tools-hero-meta span { display: flex; align-items: center; gap: 4px; }
.tools-feature-strip { display: grid; }
.featured-tool { border: 1px solid var(--line); border-radius: 11px; background: var(--surface); text-align: left; cursor: pointer; }
.featured-tool > span:nth-child(2) { flex: 1; min-width: 0; display: grid; gap: 2px; }
.featured-tool strong { font-size: var(--text-sm); }
.featured-tool small { overflow: hidden; color: var(--muted); font-size: var(--text-xs); text-overflow: ellipsis; white-space: nowrap; }
.featured-cost { white-space: nowrap; }
.featured-tool > svg { color: #aaa3b1; }
.tools-section-head h3 { margin: 0; font-family: var(--font-ui); font-size: 24px; font-weight: 600; }
.tool-card { overflow: hidden; text-align: left; cursor: pointer; }
.tool-card-art { position: relative; }
.recent-result-grid { display: grid; }
.recent-result-grid article { overflow: hidden; border: 1px solid var(--line); border-radius: 11px; background: #fff; }
.recent-result-art { background-position: center; background-size: cover; }
.result-placeholder { height: 100%; display: grid; place-items: center; color: var(--violet); }
.recent-result-grid article > div:last-child { padding: 9px; display: grid; gap: 2px; }
.recent-result-grid strong { font-size: var(--text-sm); }
.recent-result-grid small { color: var(--muted); font-size: var(--text-xs); }

@media (max-width: 720px) {
  .tools-hero { grid-template-columns: 1fr; }
  .featured-cost { display: none; }
}

.tools-view {
  display: grid;
  container-type: inline-size;
  grid-template-columns: minmax(0, 1fr);
  gap: 24px;
  color: var(--ink);
  overflow-wrap: anywhere;
}
.tools-hero {
  display: flex;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: 8px 20px;
  min-height: 0;
  padding: 0;
  overflow: visible;
  border-radius: 0;
  background: transparent;
  color: inherit;
}
.tools-hero h2 { margin: 0; font-size: clamp(26px, 3vw, 34px); font-weight: 700; letter-spacing: 0; }
.tools-hero-meta, .tools-hero-meta a, .section-link, .tool-info {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
}
.tools-hero-meta { gap: 4px 20px; margin: 0; color: var(--muted-strong); font-size: var(--text-sm); }
.tools-hero-meta a, .section-link { min-height: 40px; gap: 6px; }
.tools-hero-meta a:last-child, .section-link { color: var(--violet-strong); font-size: var(--text-sm); font-weight: 600; }
.tools-hero-meta a:hover, .section-link:hover { text-decoration: underline; text-underline-offset: 4px; }

.tools-catalog, .recent-results { display: grid; grid-template-columns: minmax(0, 1fr); gap: 16px; }
.tools-section-head { display: flex; justify-content: space-between; align-items: center; flex-wrap: wrap; gap: 12px; }
.category-tabs { gap: 6px; margin: 0; }
.category-tabs button {
  min-height: 40px;
  padding: 6px 16px;
  border-radius: var(--radius-sm);
  color: var(--muted-strong);
  font-size: var(--text-sm);
}
.category-tabs button:hover { background: var(--surface); border-color: var(--line-strong); }
.category-tabs button.active { color: white; border-color: var(--violet); background: var(--violet); font-weight: 600; }
.tools-search {
  flex: 0 1 310px;
  min-width: 0;
  min-height: var(--control-height);
  padding: 0 12px;
  gap: 10px;
  border-radius: var(--radius-sm);
}
.tools-search > svg { flex: none; }
.tools-search input { font-size: var(--text-sm); color: var(--ink); }
.tools-search input::-webkit-search-cancel-button { display: none; }
.tools-search button { display: grid; place-items: center; min-width: 34px; height: 34px; cursor: pointer; }
.tools-search:focus-within, .tools-view :is(a, button):focus-visible {
  outline: 2px solid var(--violet);
  outline-offset: 3px;
}
.catalog-count { margin: 0; color: var(--muted-strong); font-size: 13px; }

.tools-feature-strip, .recent-result-grid { grid-template-columns: repeat(4, minmax(0, 1fr)); gap: 16px; }
.tool-card, .recent-result-grid > a {
  min-width: 0;
  border: 1px solid var(--line);
  border-radius: var(--radius-md);
  background: var(--surface);
  transition: border-color .16s ease, box-shadow .16s ease;
}
.tool-card:hover, .recent-result-grid > a:hover {
  transform: none;
  border-color: var(--violet);
  box-shadow: var(--shadow-sm);
}
.featured-tool { display: flex; align-items: stretch; flex-direction: column; padding: 0; gap: 0; }
.featured-art { width: 100%; aspect-ratio: 3 / 2; background: var(--violet-soft) center / cover no-repeat; }
[data-tool="chat"] .featured-art { background-image: url("@starpage/ui/art/story.webp"); }
[data-tool="text-to-image"] .featured-art { background-color: var(--orange-soft); background-image: url("@starpage/ui/art/paint.webp"); }
[data-tool="image-to-image"] .featured-art { background-color: var(--teal-soft); background-image: url("@starpage/ui/art/roles.webp"); }
[data-tool="tts"] .featured-art { background-color: var(--violet-mist); background-image: url("@starpage/ui/art/sound.webp"); }
.featured-copy, .catalog-copy { flex: 1; display: flex; flex-direction: column; min-width: 0; gap: 6px; }
.featured-copy { padding: 16px 18px 18px; }
.tool-name { display: flex; align-items: center; justify-content: space-between; gap: 8px; }
.tool-name h3 { margin: 0; font-size: 17px; line-height: 1.45; }
.tool-name svg { flex: none; color: var(--muted); }
.tool-card:hover .tool-name { color: var(--violet-strong); }
.tool-card p { margin: 0 0 6px; color: var(--muted-strong); font-size: var(--text-sm); line-height: 1.65; }
.featured-cost, .tool-points { color: var(--violet-strong); font-size: 13px; font-weight: 600; }
.tool-info { margin-top: auto; }
.tool-card-grid { display: grid; grid-template-columns: repeat(auto-fill, minmax(min(100%, 288px), 1fr)); gap: 16px; }
.catalog-tool, .skeleton-card { display: flex; align-items: flex-start; gap: 14px; padding: 18px; }
.tool-card-art, .recent-result-art {
  display: grid;
  place-items: center;
  flex: none;
  width: 44px;
  aspect-ratio: 1;
  border-radius: 12px;
  background-color: var(--violet-mist);
  color: var(--violet-strong);
}
[data-kind="video"] .tool-card-art { background: var(--orange-soft); color: #a44d28; }
[data-kind="image_edit"] .tool-card-art { background: var(--teal-soft); color: #236966; }
[data-kind="tts"] .tool-card-art { background: var(--violet-soft); }
.tool-info { gap: 4px 12px; color: var(--muted); font-size: var(--text-xs); }
.tool-points {
  right: 8px;
  bottom: 8px;
  border-radius: 999px;
  position: static;
  margin-left: auto;
  padding: 0;
  background: transparent;
}
.skeleton-card { align-items: center; min-height: 128px; }
.skeleton-card .line { height: 18px; width: 60%; }
.empty-state { min-height: 240px; padding: 24px; }
.empty-state strong { font-size: 18px; }
.empty-state p { font-size: var(--text-sm); }

.recent-results { padding-top: 8px; }
.recent-results h3 { font-size: 21px; }
.recent-result-grid > a { display: flex; align-items: center; gap: 12px; padding: 14px; }
.recent-result-grid > .skeleton { min-height: 84px; }
.recent-result-art { width: 54px; }
.recent-result-art[data-media-state="ready"] .result-placeholder { display: none; }
.recent-copy { min-width: 0; display: grid; gap: 4px; }
.recent-copy strong { font-size: var(--text-sm); }
.recent-copy small, .recent-copy p { font-size: var(--text-xs); color: var(--muted-strong); }
.recent-copy p { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; margin: 0; }
.tools-recent-error, .tools-recent-empty {
  margin: 0;
  padding: 16px 20px;
  border-radius: var(--radius-md);
  color: var(--muted-strong);
  background: var(--surface);
  font-size: var(--text-sm);
}
.tools-recent-error { display: flex; align-items: center; justify-content: space-between; gap: 12px; background: var(--rose-soft); }
.tools-recent-error button { min-height: 40px; flex: none; }

@container (max-width: 930px) {
  .recent-result-grid { grid-template-columns: repeat(2, minmax(0, 1fr)); }
  .tools-search { flex: 1 1 240px; }
  .featured-copy { padding: 12px; }
  .featured-copy h3 { font-size: var(--text-md); }
  .featured-copy p { font-size: 13px; }
  .featured-cost { white-space: normal; }
}
@container (max-width: 720px) {
  .tools-feature-strip { grid-template-columns: repeat(2, minmax(0, 1fr)); }
}
@container (max-width: 620px) {
  .tools-catalog .tools-section-head { flex-direction: column-reverse; align-items: stretch; }
  .tools-search { flex: none; }
  .category-tabs { gap: 4px; }
  .category-tabs button { flex: 1 0 auto; max-width: 100%; padding: 6px 9px; }
  .tools-feature-strip, .tool-card-grid { gap: 12px; }
  .catalog-tool { padding: 16px; }
  .recent-result-grid { grid-template-columns: minmax(0, 1fr); gap: 10px; }
}
@media (prefers-reduced-motion: reduce) {
  .tool-card, .recent-result-grid > a { transition: none; }
}
</style>
