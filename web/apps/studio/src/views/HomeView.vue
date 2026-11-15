<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from "vue";
import { useRouter } from "vue-router";
import { formatApiError } from "@starpage/api-client";

import AppIcon from "../components/AppIcon.vue";
import { api } from "../lib/api";
import { useSessionStore } from "../stores/session";
import { useToastStore } from "../stores/toast";
import type { Job, JobList, Work, WorkList } from "../types";

const router = useRouter();
const session = useSessionStore();
const toast = useToastStore();
const recentWorks = ref<Work[]>([]);
const jobs = ref<Job[]>([]);
const publishedWorks = ref<Work[]>([]);
const workError = ref("");
const jobError = ref("");
const publishedError = ref("");
const workTotal = ref(0);
const activeJobTotal = ref(0);
const loading = ref(true);
const creating = ref(false);
let loadVersion = 0;

const greeting = computed(() => {
  const hour = new Date().getHours();
  if (hour < 6) return "夜深了";
  if (hour < 11) return "早上好";
  if (hour < 14) return "中午好";
  if (hour < 18) return "下午好";
  return "晚上好";
});
const activeJobs = computed(() => jobs.value.filter((job) => job.status === "running" || job.status === "queued").slice(0, 3));
const latestPublished = computed(() => publishedWorks.value);
const creationEntries = [
  { icon: "book", label: "星页创作", description: "故事、角色、分镜与场景", to: "/create/book", tone: "story" },
  { icon: "video", label: "视频创作", description: "从脚本到画面、字幕与配音", to: "/create/video", tone: "video" },
  { icon: "cards", label: "卡牌工坊", description: "主题套组与双面卡牌设计", to: "/cards", tone: "card" },
  { icon: "image", label: "生成图片", description: "把文字描述变成一幅画", to: "/tools/text-to-image", tone: "tool" },
  { icon: "users", label: "角色库", description: "建立可以反复使用的角色", to: "/roles", tone: "character" },
  { icon: "wand", label: "全部 AI 工具", description: "配音、涂鸦、扩图与翻译", to: "/tools", tone: "more" },
];
const ideas = [
  "如果月亮是一间只在夜晚营业的邮局，谁会是它的邮递员？",
  "写一个关于“最后一颗种子”和城市屋顶花园的故事。",
  "一只小狐狸开了一家只在雨天营业的商店，它卖什么？",
  "用“外婆、旧收音机和海风”写一个温柔的三代故事。",
  "如果影子可以去度假，它会去哪里，又会带回什么？",
];
const todayIdea = computed(() => ideas[(new Date().getDate() + new Date().getMonth()) % ideas.length]);
const dayNumber = computed(() => new Date().getDate().toString().padStart(2, "0"));
const monthLabel = computed(() =>
  new Intl.DateTimeFormat("zh-CN", { month: "long", day: "numeric", weekday: "short" }).format(new Date()),
);
const shortMonth = computed(() => new Intl.DateTimeFormat("en", { month: "short" }).format(new Date()).toUpperCase());

function formatRelative(date: string) {
  const diff = Date.now() - new Date(date).getTime();
  const minutes = Math.floor(diff / 60000);
  if (minutes < 1) return "刚刚";
  if (minutes < 60) return `${minutes} 分钟前`;
  const hours = Math.floor(minutes / 60);
  if (hours < 24) return `${hours} 小时前`;
  const days = Math.floor(hours / 24);
  if (days < 30) return `${days} 天前`;
  return new Intl.DateTimeFormat("zh-CN", { month: "short", day: "numeric" }).format(new Date(date));
}

function statusLabel(status: string) {
  return { draft: "草稿", pending: "审核中", published: "已发布", rejected: "需修改" }[status] ?? status;
}

async function load() {
  const version = ++loadVersion;
  loading.value = true;
  const [worksResult, runningResult, queuedResult, publishedResult] = await Promise.allSettled([
    api.get<WorkList>("/api/v1/works", { pageSize: 3 }),
    api.get<JobList>("/api/v1/jobs", { status: "running", pageSize: 3 }),
    api.get<JobList>("/api/v1/jobs", { status: "queued", pageSize: 3 }),
    api.get<WorkList>("/api/v1/works", { status: "published", pageSize: 3 }),
  ]);
  if (version !== loadVersion) return;
  workError.value = worksResult.status === "rejected" ? formatApiError(worksResult.reason) : "";
  if (worksResult.status === "fulfilled") {
    recentWorks.value = worksResult.value.items;
    workTotal.value = worksResult.value.total;
  }
  jobError.value = "";
  if (runningResult.status === "fulfilled" && queuedResult.status === "fulfilled") {
    jobs.value = [...runningResult.value.items, ...queuedResult.value.items];
    activeJobTotal.value = runningResult.value.total + queuedResult.value.total;
  } else {
    jobError.value = "任务暂时无法加载，请重试。";
  }
  publishedError.value = publishedResult.status === "rejected" ? formatApiError(publishedResult.reason) : "";
  if (publishedResult.status === "fulfilled") publishedWorks.value = publishedResult.value.items;
  loading.value = false;
}

function workRoute(work: Work) {
  return work.type === "book" ? `/editor/${work.id}` : work.type === "video" ? `/create/video/${work.id}` : work.type === "card" ? `/cards/${work.id}` : "/works";
}

async function startBookWithIdea() {
  if (creating.value) return;
  creating.value = true;
  try {
    const result = await api.post<{ work: Work }>("/api/v1/works", {
      type: "book",
      title: "今天的小小故事",
      theme: todayIdea.value,
      genre: "童话",
      ageRange: "3-6岁",
      ratio: "4:3",
      style: "柔光水彩",
    });
    await router.push(`/create/book/${result.work.id}`);
  } catch (error) {
    toast.error(formatApiError(error));
  } finally {
    creating.value = false;
  }
}

onMounted(load);
onBeforeUnmount(() => { loadVersion += 1; });
</script>

<template>
  <div class="home-view">
    <section class="home-hero">
      <div class="home-hero-copy">
        <div class="hero-greeting">
          <span>{{ greeting }}，{{ session.displayName }}</span>
          <span class="hero-date">{{ monthLabel }}</span>
        </div>
        <h2>让今天的灵感，<br /><em>成为下一页故事。</em></h2>
        <p>继续完善你的作品，或从一个新想法开始。故事、画面和声音，都可以在这里完成。</p>
        <div class="hero-actions">
          <RouterLink class="hero-primary" to="/create/book">
            <AppIcon name="sparkles" :size="18" />
            新建星页
          </RouterLink>
          <RouterLink class="hero-secondary" to="/works"><AppIcon name="book" :size="17" /> 我的作品</RouterLink>
        </div>
        <div class="hero-meta">
          <span><AppIcon name="shield" :size="14" /> 原创内容保护</span>
          <span><AppIcon name="sparkles" :size="14" /> AI 辅助创作</span>
          <span><AppIcon name="download" :size="14" /> 多格式导出</span>
        </div>
      </div>
      <aside class="home-account" aria-label="创作账户">
        <div class="home-account-heading"><span>我的创作空间</span><RouterLink to="/billing">{{ session.plan?.name || "体验版" }} <AppIcon name="chevron-right" :size="14" /></RouterLink></div>
        <div class="home-account-balance"><strong>{{ session.balance.toLocaleString("zh-CN") }}</strong><span>可用积分</span></div>
        <div class="home-account-stats"><RouterLink to="/works"><strong>{{ loading || workError ? "—" : workTotal }}</strong><span>我的作品</span></RouterLink><RouterLink to="/jobs"><strong>{{ loading || jobError ? "—" : activeJobTotal }}</strong><span>进行中的任务</span></RouterLink></div>
        <RouterLink class="home-account-link" to="/billing">查看积分与会员权益 <AppIcon name="chevron-right" :size="16" /></RouterLink>
      </aside>
    </section>

    <section class="dashboard-grid">
      <div class="dashboard-main">
        <div class="section-heading">
          <div><p class="eyebrow">YOUR CREATIONS</p><h3>继续创作</h3></div>
          <RouterLink class="section-link" to="/works">全部作品 <AppIcon name="chevron-right" :size="14" /></RouterLink>
        </div>

        <div v-if="loading" class="recent-work-grid" role="status" aria-label="正在加载最近作品" aria-busy="true">
          <div v-for="i in 3" :key="i" class="recent-work-card skeleton-card"><div class="skeleton recent-cover" /><div class="skeleton line" /></div>
        </div>
        <div v-else-if="workError" class="page-load-error" role="alert"><AppIcon name="refresh" :size="24" /><strong>作品暂时无法加载</strong><p>{{ workError }}</p><button class="secondary-button" @click="load">重新加载</button></div>
        <div v-else-if="recentWorks.length" class="recent-work-grid">
          <RouterLink v-for="work in recentWorks" :key="work.id" :to="workRoute(work)" class="recent-work-card" :aria-label="`打开作品：${work.title}`">
            <div class="recent-cover" v-media-background="work.coverUrl">
              <span v-if="!work.coverUrl" class="recent-placeholder"><AppIcon :name="work.type === 'video' ? 'video' : work.type === 'card' ? 'cards' : 'book'" :size="32" /></span>
              <span class="badge" :class="work.status">{{ statusLabel(work.status) }}</span>
              <span class="recent-cover-shade" />
              <span class="recent-open"><AppIcon name="edit" :size="16" /> 继续编辑</span>
            </div>
            <div class="recent-work-copy">
              <div><h4 :title="work.title">{{ work.title }}</h4><p>{{ work.pageCount }} {{ work.type === "video" ? "个镜头" : work.type === "card" ? "张卡牌" : "页" }}<template v-if="work.style"> · {{ work.style }}</template></p></div>
              <span class="recent-time">{{ formatRelative(work.updatedAt) }}</span>
            </div>
          </RouterLink>
        </div>
        <div v-else class="empty-state home-empty">
          <span class="empty-orb"><AppIcon name="book" :size="22" /></span>
          <strong>你的第一本书，还在等一个开头</strong>
          <p>从一个主题开始，星页会帮你写出故事、抽取角色，再把它们放进画面里。</p>
          <button class="primary-button" @click="router.push('/create/book')">创建第一本星页</button>
        </div>

        <div class="section-heading section-spaced">
          <div><p class="eyebrow">START SOMETHING NEW</p><h3>从哪里开始？</h3></div>
        </div>
        <div class="creation-entry-grid">
          <RouterLink v-for="entry in creationEntries" :key="entry.to" class="creation-entry" :class="`entry-${entry.tone}`" :to="entry.to">
            <span class="entry-icon"><AppIcon :name="entry.icon" :size="23" /></span>
            <span><strong>{{ entry.label }}</strong><small>{{ entry.description }}</small></span>
            <AppIcon name="chevron-right" :size="17" />
          </RouterLink>
        </div>
      </div>

      <aside class="dashboard-rail">
        <div class="inspiration-card">
          <div class="inspiration-date"><strong>{{ dayNumber }}</strong><span>{{ shortMonth }}</span></div>
          <p class="eyebrow">A LITTLE SPARK</p>
          <h3>今天的灵感</h3>
          <blockquote>{{ todayIdea }}</blockquote>
          <button class="inspiration-action" :disabled="creating" @click="startBookWithIdea">就用这个灵感 <AppIcon name="chevron-right" :size="15" /></button>
          <span class="inspiration-orbit orbit-a" /><span class="inspiration-orbit orbit-b" />
        </div>

        <div class="rail-card tasks-card">
          <div class="rail-card-head"><h3>正在生成</h3><RouterLink to="/jobs">任务中心</RouterLink></div>
          <p v-if="loading" class="rail-empty" role="status">正在加载任务…</p>
          <div v-else-if="jobError" class="rail-error" role="alert"><p>{{ jobError }}</p><button class="text-button" @click="load">重试</button></div>
          <div v-else-if="activeJobs.length" class="mini-task-list">
            <RouterLink v-for="job in activeJobs" :key="job.id" to="/jobs" class="mini-task">
              <span class="mini-task-icon"><AppIcon name="sparkles" :size="16" /></span>
              <div><strong>{{ job.stage || (job.status === "queued" ? "等待生成" : "正在生成") }}</strong><span>{{ job.status === "queued" ? "已排队" : "处理中" }}</span><div class="mini-progress" role="progressbar" :aria-valuenow="job.progress" aria-valuemin="0" aria-valuemax="100" :aria-label="job.stage || '生成进度'"><i :style="{ width: `${job.progress}%` }" /></div></div>
              <b>{{ job.progress }}%</b>
            </RouterLink>
          </div>
          <div v-else class="rail-empty"><AppIcon name="clock" :size="18" /><span>没有正在执行的任务</span></div>
          <div v-if="!loading && !jobError && activeJobTotal" class="task-foot"><span>共 {{ activeJobTotal }} 个任务进行中</span><RouterLink to="/jobs">查看全部</RouterLink></div>
        </div>

        <div class="rail-card published-card">
          <div class="rail-card-head"><h3>社区回响</h3><a href="http://localhost:3000/square" target="_blank" rel="noreferrer">去广场</a></div>
          <p v-if="loading" class="rail-empty" role="status">正在加载已发布作品…</p>
          <div v-else-if="publishedError" class="rail-error" role="alert"><p>已发布作品暂时无法加载。</p><button class="text-button" @click="load">重试</button></div>
          <div v-else-if="latestPublished.length" class="mini-publication-list">
            <a v-for="work in latestPublished" :key="work.id" :href="`http://localhost:3000/square?q=${encodeURIComponent(work.title)}`" target="_blank" rel="noreferrer">
              <img v-if="work.coverUrl" v-media-src="work.coverUrl" alt="" loading="lazy" />
              <AppIcon v-else name="book" :size="24" />
              <span><strong>{{ work.title }}</strong><small>{{ work.likeCount }} 喜欢 · {{ work.viewCount }} 阅读</small></span>
            </a>
          </div>
          <div v-else class="rail-empty"><AppIcon name="heart" :size="18" /><span>发布作品后，读者会在这里留下回响</span></div>
        </div>
      </aside>
    </section>
  </div>
</template>

<style scoped>
.home-view { gap: 32px; }
.home-hero { grid-template-columns: minmax(0,1fr) 310px; min-height: 0; gap: 32px; padding: 32px; border-radius: var(--radius-lg); background: linear-gradient(115deg,var(--surface),var(--violet-mist)); box-shadow: none; }
.home-hero::before { display: none; }
.hero-greeting { flex-wrap: wrap; gap: 8px 14px; font-size: var(--text-sm); }
.home-hero h2 { margin: 18px 0 14px; font-size: clamp(28px,2.6vw,38px); line-height: 1.4; letter-spacing: -.02em; font-weight: 700; }
.home-hero-copy > p { max-width: 530px; color: var(--muted-strong); font-size: var(--text-sm); line-height: 1.8; }
.hero-actions { margin-top: 24px; gap: 12px; }
.hero-primary, .hero-secondary { min-height: var(--control-height); padding: 0 18px; font-size: var(--text-sm); }
.hero-primary { background: var(--violet); box-shadow: var(--shadow-sm); }
.hero-meta { gap: 8px 16px; color: var(--muted); font-size: var(--text-xs); }
.home-account { align-self: stretch; display: flex; flex-direction: column; padding: 24px; border: 1px solid var(--line); border-radius: var(--radius-md); background: var(--surface); }
.home-account-heading { display: flex; flex-wrap: wrap; justify-content: space-between; gap: 8px; font-size: var(--text-xs); color: var(--muted); }
.home-account-heading a { display: inline-flex; align-items: center; color: var(--violet-strong); }
.home-account-balance { display: flex; align-items: baseline; gap: 10px; padding: 20px 0; }
.home-account-balance strong { font-size: 36px; line-height: 1.2; }
.home-account-balance > span { font-size: var(--text-xs); color: var(--muted); }
.home-account-stats { display: grid; grid-template-columns: 1fr 1fr; gap: 16px; padding: 16px 0; border-block: 1px solid var(--line); }
.home-account-stats a { display: grid; gap: 4px; }
.home-account-stats strong { font-size: 22px; }
.home-account-stats span { color: var(--muted); font-size: var(--text-xs); }
.home-account-link { display: flex; align-items: center; justify-content: space-between; gap: 8px; padding-top: 16px; margin-top: auto; font-size: var(--text-xs); color: var(--violet-strong); }
.dashboard-grid { grid-template-columns: minmax(0,1fr) 290px; gap: 24px; }
.section-heading { align-items: center; gap: 12px; margin-bottom: 18px; }
.section-heading h3 { font-size: 22px; letter-spacing: 0; }
.section-link { flex-shrink: 0; font-size: var(--text-xs); }
.section-spaced { margin-top: 32px; }
.recent-work-grid { grid-template-columns: repeat(auto-fit,minmax(180px,1fr)); gap: 16px; }
.recent-work-card { display: block; min-width: 0; border-radius: var(--radius-md); }
.recent-work-card:nth-child(3) { display: block; }
.recent-work-card:focus-visible { outline: 3px solid var(--violet); outline-offset: 3px; }
.recent-cover { aspect-ratio: 4/3; background-color: var(--violet-mist); }
.recent-placeholder { position: absolute; inset: 0; display: grid; place-items: center; color: var(--violet); }
.recent-cover .badge { top: 12px; left: 12px; font-size: var(--text-xs); }
.recent-open { font-size: var(--text-xs); background: #332347; opacity: 1; transform: none; }
.recent-work-card:focus-visible .recent-cover-shade { opacity: 1; }
.recent-work-copy { flex-direction: column; gap: 12px; padding: 16px; }
.recent-work-copy h4 { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; font-size: var(--text-md); line-height: 1.5; }
.recent-work-copy p { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; font-size: var(--text-xs); }
.recent-time { font-size: var(--text-xs); }
.creation-entry-grid { grid-template-columns: repeat(2,minmax(0,1fr)); gap: 12px; }
.creation-entry { min-width: 0; min-height: 92px; gap: 12px; padding: 18px; border-radius: var(--radius-md); }
.creation-entry > span:nth-child(2) { min-width: 0; gap: 6px; }
.creation-entry > svg { flex-shrink: 0; }
.creation-entry:hover { border-color: var(--violet); background: var(--violet-mist); }
.creation-entry strong { font-size: var(--text-sm); }
.creation-entry small { font-size: var(--text-xs); line-height: 1.6; }
.dashboard-rail { gap: 20px; }
.inspiration-card { padding: 24px; border-radius: var(--radius-md); }
.inspiration-date { margin-bottom: 16px; }
.inspiration-date strong { font-size: 28px; font-weight: 700; }
.inspiration-date span, .inspiration-card .eyebrow { font-size: var(--text-xs); }
.inspiration-card h3 { font-size: 20px; }
.inspiration-card blockquote { color: #ebe7df; font-size: var(--text-sm); line-height: 1.8; }
.inspiration-action { min-height: 36px; font-size: var(--text-sm); }
.inspiration-action:disabled { opacity: .6; cursor: wait; }
.rail-card { padding: 20px; border-radius: var(--radius-md); }
.rail-card-head h3 { font-size: var(--text-md); }
.rail-card-head > a { font-size: var(--text-xs); }
.rail-empty { align-items: flex-start; gap: 10px; font-size: var(--text-sm); line-height: 1.7; }
.rail-empty > svg { flex-shrink: 0; margin-top: 3px; }
.rail-error { color: var(--muted-strong); font-size: var(--text-sm); }
.rail-error p { margin: 0 0 8px; }
.rail-error button { font-size: var(--text-sm); }
.mini-task-list { gap: 16px; }
.mini-task { align-items: flex-start; gap: 8px; }
.mini-task > div { min-width: 0; gap: 6px; }
.mini-task strong { font-size: var(--text-xs); overflow-wrap: anywhere; }
.mini-task span, .mini-task b { font-size: var(--text-xs); }
.mini-task-icon { flex-shrink: 0; }
.mini-progress { height: 5px; }
.task-foot { flex-wrap: wrap; font-size: var(--text-xs); }
.mini-publication-list { gap: 16px; }
.mini-publication-list a { gap: 10px; }
.mini-publication-list a > span { min-width: 0; }
.mini-publication-list img { width: 44px; height: 52px; flex-shrink: 0; }
.mini-publication-list strong { font-size: var(--text-sm); overflow-wrap: anywhere; }
.mini-publication-list small { font-size: var(--text-xs); }
.home-empty { padding: 36px 24px; background: var(--surface); }
.home-empty strong { font-size: 18px; }
.home-empty p { font-size: var(--text-sm); }
@media (max-width: 1240px) {
  .home-hero { grid-template-columns: minmax(0,1fr) 270px; gap: 24px; padding: 24px; }
  .dashboard-grid { grid-template-columns: 1fr; }
  .dashboard-rail { grid-template-columns: repeat(3,minmax(0,1fr)); }
  .inspiration-card { grid-row: auto; }
}
@media (max-width: 960px) {
  .home-hero { grid-template-columns: 1fr; }
  .home-account { display: grid; grid-template-columns: 1fr 1fr; gap: 0 20px; padding: 20px; }
  .home-account-heading { grid-column: 1/-1; }
  .home-account-stats { border: 0; }
  .home-account-link { grid-column: 1/-1; border-top: 1px solid var(--line); }
  .dashboard-rail { grid-template-columns: 1fr 1fr; }
  .inspiration-card { grid-column: 1/-1; }
}
@media (max-width: 560px) {
  .home-hero { padding: 22px 18px; }
  .hero-date { border: 0; padding: 0; }
  .home-hero h2 { font-size: 28px; }
  .hero-meta { display: flex; }
  .home-account { display: flex; padding: 18px; }
  .home-account-stats { border-block: 1px solid var(--line); }
  .home-account-link { border: 0; }
  .recent-work-grid, .creation-entry-grid, .dashboard-rail { grid-template-columns: 1fr; }
  .recent-cover { aspect-ratio: 16/10; }
  .creation-entry { min-height: 82px; }
}
</style>
