<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from "vue";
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
let loadVersion = 0;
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
  const version = ++loadVersion;
  loading.value = true;
  const [toolList, jobList] = await Promise.allSettled([
    api.get<Tool[]>("/api/v1/tools"),
    api.get<JobList>("/api/v1/jobs", { status: "succeeded", pageSize: 4 }),
  ]);
  if (version !== loadVersion) return;
  loadError.value = toolList.status === "rejected" ? formatApiError(toolList.reason) : "";
  recentError.value = jobList.status === "rejected" ? formatApiError(jobList.reason) : "";
  if (toolList.status === "fulfilled") {
    tools.value = toolList.value.filter((tool) => tool.enabled);
    if (!categories.value.includes(activeCategory.value)) activeCategory.value = "全部";
  }
  if (jobList.status === "fulfilled") recentJobs.value = jobList.value.items;
  loading.value = false;
}

function clearFilters() { search.value = ""; activeCategory.value = "全部"; }
function catalogCost(tool: Tool) { return session.plan?.level ? tool.memberPoints : tool.points; }

function jobTitle(job: Job) {
  const parameters = job.input?.parameters as Record<string, unknown> | undefined;
  return tools.value.find((item) => item.key === parameters?.tool)?.name || ({ story: "故事生成", storyboard: "分镜生成", page_image: "页面生图", character: "角色形象", export: "作品导出", video: "视频生成", tts: "语音合成", image: "图片生成", image_edit: "图像编辑", text: "文本生成" } as Record<string, string>)[job.capability] || "创作结果";
}

function firstImage(job: Job): string {
  const images = job.output?.images;
  return Array.isArray(images) && typeof images[0] === "string" ? images[0] : "";
}

onMounted(load);
onBeforeUnmount(() => { loadVersion++; });
</script>

<template>
  <div class="tools-view">
    <section class="tools-hero">
      <div>
        <p class="eyebrow">AI 创作工具</p>
        <h2>为你的下一步，<em>找到合适的工具。</em></h2>
        <p>构思故事、生成画面、处理图片或制作旁白。选择工具后，先设置参数并确认积分，再开始生成。</p>
        <div class="tools-hero-meta"><span><AppIcon name="sparkles" :size="16" /> {{ loading || loadError ? "正在整理工具" : `${tools.length} 个工具` }}</span><RouterLink to="/billing"><AppIcon name="credit" :size="16" /> {{ session.balance }} 可用积分</RouterLink><RouterLink to="/jobs">任务与历史结果 <AppIcon name="chevron-right" :size="16" /></RouterLink></div>
      </div>
    </section>

    <div v-if="!loading && !loadError && featuredTools.length && !search && activeCategory === '全部'" class="tools-feature-strip">
      <RouterLink v-for="tool in featuredTools" :key="tool.key" class="featured-tool" :to="`/tools/${tool.key}`">
        <span class="featured-tool-icon" :style="{ background: toolGradients[tool.key] }"><AppIcon :name="tool.capability === 'text' ? 'type' : tool.capability === 'video' ? 'video' : 'image'" :size="21" /></span>
        <span><strong>{{ tool.name }}</strong><small>{{ tool.description }}</small></span>
        <span class="featured-cost">目录价 {{ catalogCost(tool) }} 积分起</span>
        <AppIcon name="chevron-right" :size="16" />
      </RouterLink>
    </div>

    <div class="tools-section-head"><div><h3>所有工具</h3><p>{{ filteredTools.length }} 个匹配 · 实际消耗以提交前预估为准</p></div><label class="search-field tools-search"><AppIcon name="search" :size="18" /><input v-model="search" type="search" aria-label="搜索工具名称或用途" placeholder="搜索名称或用途" /><button v-if="search" aria-label="清除搜索" @click="search = ''"><AppIcon name="close" :size="16" /></button></label></div>
    <div class="category-tabs" role="group" aria-label="工具分类"><button v-for="category in categories" :key="category" :aria-pressed="activeCategory === category" :class="{ active: activeCategory === category }" @click="activeCategory = category">{{ category }}</button></div>

    <div v-if="loading" class="tool-card-grid" aria-busy="true" role="status" aria-label="正在加载工具">
      <div v-for="i in 9" :key="i" class="tool-card skeleton-card"><div class="skeleton tool-card-art" /><div class="skeleton line" /></div>
    </div>
    <div v-else-if="loadError" class="page-load-error" role="alert"><strong>工具暂时无法加载</strong><p>{{ loadError }}</p><button class="secondary-button" @click="load">重新加载</button></div>
    <div v-else-if="filteredTools.length" class="tool-card-grid">
      <RouterLink v-for="tool in filteredTools" :key="tool.key" class="tool-card" :to="`/tools/${tool.key}`">
        <div class="tool-card-art" :style="{ background: toolGradients[tool.key] || 'linear-gradient(145deg,#f2edff,#dcd0f8)' }">
          <span class="tool-art-symbol"><AppIcon :name="tool.key === 'chat' ? 'type' : tool.capability === 'video' ? 'video' : tool.key.includes('voice') || tool.key === 'tts' ? 'mic' : tool.key.includes('doodle') ? 'edit' : tool.key.includes('cutout') ? 'maximize' : 'image'" :size="32" /></span>
          <span class="tool-category">{{ tool.category }}</span>
          <span class="tool-points">{{ catalogCost(tool) }} 积分起</span>
        </div>
        <div class="tool-card-copy"><div><h4>{{ tool.name }}</h4><p>{{ tool.description }}</p></div><span class="tool-open"><AppIcon name="chevron-right" :size="15" /></span></div>
      </RouterLink>
    </div>
    <div v-else class="empty-state"><AppIcon name="search" :size="30" /><strong>{{ tools.length ? "没有匹配的工具" : "暂时没有开放的工具" }}</strong><p>尝试其他关键词或分类。</p><button v-if="tools.length" class="secondary-button" @click="clearFilters">清除筛选</button></div>

    <div v-if="!loading" class="recent-results">
      <div class="tools-section-head"><div><p class="eyebrow">RECENT OUTPUTS</p><h3>最近的创作结果</h3></div><RouterLink to="/jobs" class="section-link">全部记录 <AppIcon name="chevron-right" :size="14" /></RouterLink></div>
      <p v-if="recentError" class="tools-recent-error" role="alert">历史结果暂未加载：{{ recentError }} <button class="text-button" @click="load">重试</button></p>
      <div v-else-if="recentSucceeded.length" class="recent-result-grid">
        <RouterLink v-for="job in recentSucceeded" :key="job.id" :to="{ path: '/jobs', query: { job: job.id } }">
          <div class="recent-result-art" v-media-background="firstImage(job)"><span v-if="!firstImage(job)" class="result-placeholder"><AppIcon name="sparkles" :size="22" /></span></div>
          <div><strong>{{ jobTitle(job) }}</strong><small>{{ new Date(job.createdAt).toLocaleDateString("zh-CN") }} · {{ job.cost }} 积分</small></div>
        </RouterLink>
      </div>
      <p v-else class="tools-recent-empty">还没有完成的任务，生成后的结果会出现在这里。</p>
    </div>
  </div>
</template>

<style scoped>
.tools-view { gap: 24px; }
.tools-hero { display: block; padding: 32px; border-radius: var(--radius-lg); background: linear-gradient(115deg,var(--surface),var(--violet-mist)); }
.tools-hero h2 { font-size: clamp(28px,3vw,38px); line-height: 1.5; letter-spacing: -.02em; }
.tools-hero > div > p:not(.eyebrow) { max-width: 820px; font-size: var(--text-md); line-height: 1.85; }
.tools-hero-meta { display: flex; flex-wrap: wrap; gap: 14px 24px; margin-top: 22px; font-size: var(--text-sm); }
.tools-hero-meta > a, .tools-hero-meta > span { display: inline-flex; align-items: center; gap: 6px; }
.tools-hero-meta a { color: var(--violet-strong); }
.tools-feature-strip { grid-template-columns: repeat(3,minmax(0,1fr)); gap: 16px; }
.featured-tool { display: grid; grid-template-columns: 44px minmax(0,1fr) auto; gap: 12px; padding: 20px; border: 1px solid var(--line); border-radius: var(--radius-md); background: var(--surface); }
.featured-tool strong { font-size: var(--text-md); }
.featured-tool small { margin-top: 6px; font-size: var(--text-xs); line-height: 1.7; }
.featured-cost { grid-column: 2; font-size: var(--text-xs); color: var(--violet-strong); }
.featured-tool > svg { grid-column: 3; grid-row: 1; }
.tools-section-head { align-items: center; gap: 20px; }
.tools-section-head h3 { font-size: 24px; }
.tools-section-head p { margin: 8px 0 0; color: var(--muted); font-size: var(--text-xs); }
.tools-search { min-width: 280px; min-height: 44px; padding: 0 14px; gap: 10px; }
.tools-search input { font-size: var(--text-sm); }
.tools-search:focus-within { outline: 2px solid var(--violet); outline-offset: 3px; }
.category-tabs { flex-wrap: wrap; gap: 8px; }
.category-tabs button { min-height: 40px; padding: 8px 18px; font-size: var(--text-sm); border-radius: 8px; }
.tool-card-grid { grid-template-columns: repeat(auto-fill,minmax(240px,1fr)); gap: 20px; }
.tool-card { display: block; min-width: 0; border-radius: var(--radius-md); }
.tool-card-art { height: 148px; }
.tool-category, .tool-points { padding: 5px 9px; font-size: var(--text-xs); }
.tool-card-copy { padding: 20px; gap: 12px; }
.tool-card-copy h4 { font-size: 18px; line-height: 1.5; }
.tool-card-copy p { min-height: 48px; font-size: var(--text-sm); line-height: 1.7; }
.tool-card:hover, .featured-tool:hover { border-color: var(--violet); box-shadow: var(--shadow-sm); }
.section-link { font-size: var(--text-sm); }
.recent-result-grid { grid-template-columns: repeat(4,minmax(0,1fr)); gap: 16px; }
.recent-result-grid > a { display: flex; align-items: center; gap: 12px; padding: 16px; border: 1px solid var(--line); border-radius: var(--radius-sm); background: var(--surface); }
.recent-result-grid strong { font-size: var(--text-sm); }
.recent-result-grid small { display: block; margin-top: 6px; font-size: var(--text-xs); color: var(--muted); }
.recent-result-art { width: 54px; height: 54px; flex-shrink: 0; }
.tools-recent-error, .tools-recent-empty { padding: 20px; border-radius: var(--radius-md); font-size: var(--text-sm); color: var(--muted-strong); background: var(--surface); }
.tools-recent-error { background: var(--rose-soft); }
.tools-recent-error button { font-size: var(--text-sm); }
.empty-state p { font-size: var(--text-sm); }
@media (max-width: 1100px) { .tools-feature-strip { grid-template-columns: 1fr; } .recent-result-grid { grid-template-columns: 1fr 1fr; } }
@media (max-width: 600px) {
  .tools-hero { padding: 24px 20px; }
  .tools-hero h2 { font-size: 28px; }
  .tools-hero > div > p:not(.eyebrow) { font-size: var(--text-sm); }
  .tools-section-head { align-items: stretch; flex-direction: column; }
  .tools-search { min-width: 0; }
  .tool-card-grid, .recent-result-grid { grid-template-columns: 1fr; }
}
</style>
