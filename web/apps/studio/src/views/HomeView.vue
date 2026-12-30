<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from "vue";
import { useRouter } from "vue-router";
import { formatApiError } from "@starpage/api-client";

import AppIcon from "../components/AppIcon.vue";
import { api, SITE_BASE_URL } from "../lib/api";
import { useSessionStore } from "../stores/session";
import { useToastStore } from "../stores/toast";
import type { Job, JobList, Work, WorkList } from "../types";

const router = useRouter();
const squareUrl = `${SITE_BASE_URL.replace(/\/+$/, "")}/square`;
const failedCovers = ref<Record<string, boolean>>({});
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
  { label: "星页创作", description: "故事、角色、分镜与场景", to: "/create/book", tone: "story" },
  { label: "视频创作", description: "从脚本到画面、字幕与配音", to: "/create/video", tone: "video" },
  { label: "卡牌工坊", description: "主题套组与双面卡牌设计", to: "/cards", tone: "card" },
  { label: "生成图片", description: "把文字描述变成一幅画", to: "/tools/text-to-image", tone: "tool" },
  { label: "角色库", description: "建立可以反复使用的角色", to: "/roles", tone: "character" },
  { label: "全部 AI 工具", description: "配音、涂鸦、扩图与翻译", to: "/tools", tone: "more" },
];
const ideas = [
  "如果月亮是一间只在夜晚营业的邮局，谁会是它的邮递员？",
  "写一个关于“最后一颗种子”和城市屋顶花园的故事。",
  "一只小狐狸开了一家只在雨天营业的商店，它卖什么？",
  "用“外婆、旧收音机和海风”写一个温柔的三代故事。",
  "如果影子可以去度假，它会去哪里，又会带回什么？",
];
const todayIdea = computed(() => ideas[(new Date().getDate() + new Date().getMonth()) % ideas.length]);
const monthLabel = computed(() =>
  new Intl.DateTimeFormat("zh-CN", { month: "long", day: "numeric", weekday: "short" }).format(new Date()),
);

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
  failedCovers.value = {};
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
    <section class="dashboard-grid">
      <div class="home-hero">
        <div class="home-hero-copy">
          <p class="hero-greeting" :title="session.displayName">{{ greeting }}，{{ session.displayName }}</p>
          <h2>今天，想讲<br />怎样的故事？</h2>
          <div class="hero-actions">
            <RouterLink class="primary-button" to="/create/book">
              <AppIcon name="plus" :size="18" />新建星页
            </RouterLink>
            <RouterLink class="secondary-button" to="/works"><AppIcon name="book" :size="17" />我的作品</RouterLink>
          </div>
        </div>
      </div>
      <aside class="home-account" aria-label="创作账户">
        <div class="home-account-heading">
          <span>我的创作空间</span>
          <RouterLink to="/billing">{{ session.plan?.name || "会员权益" }} <AppIcon name="chevron-right" :size="14" /></RouterLink>
        </div>
        <RouterLink class="home-account-balance" to="/billing">
          <strong>{{ session.formattedBalance }}</strong>
          <span>可用积分</span>
        </RouterLink>
        <div class="home-account-stats">
          <RouterLink to="/works">
            <strong>{{ loading || workError ? "—" : workTotal }}</strong><span>我的作品</span>
          </RouterLink>
          <RouterLink to="/jobs">
            <strong>{{ loading || jobError ? "—" : activeJobTotal }}</strong><span>进行中任务</span>
          </RouterLink>
        </div>
      </aside>
    </section>

    <div class="dashboard-grid">
      <div class="dashboard-main">
        <section>
          <div class="section-heading">
            <h3>继续创作</h3>
            <RouterLink class="section-link" to="/works">全部作品 <AppIcon name="chevron-right" :size="16" /></RouterLink>
          </div>
          <div v-if="loading" class="recent-work-grid" role="status" aria-label="正在加载最近作品" aria-busy="true">
            <div v-for="i in 3" :key="i" class="recent-work-card skeleton-card">
              <div class="skeleton recent-cover" /><div class="skeleton line" />
            </div>
          </div>
          <div v-else-if="workError" class="page-load-error" role="alert">
            <AppIcon name="refresh" :size="24" /><strong>作品暂时无法加载</strong>
            <p>{{ workError }}</p>
            <button class="secondary-button" @click="load">重新加载</button>
          </div>
          <div v-else-if="recentWorks.length" class="recent-work-grid">
            <RouterLink v-for="work in recentWorks" :key="work.id" :to="workRoute(work)" class="recent-work-card"
              :aria-label="`打开作品：${work.title}`">
              <div class="recent-cover">
                <img v-if="work.coverUrl && !failedCovers[work.id]" v-media-src="work.coverUrl" alt=""
                  @error="failedCovers[work.id] = true" />
                <span v-else class="recent-placeholder">
                  <AppIcon :name="work.type === 'video' ? 'video' : work.type === 'card' ? 'cards' : 'book'" :size="32" />
                  <span v-if="work.coverUrl">封面暂不可用</span>
                </span>
                <span class="badge" :class="work.status">{{ statusLabel(work.status) }}</span>
                <span class="recent-open"><AppIcon name="edit" :size="16" />继续编辑</span>
              </div>
              <div class="recent-work-copy">
                <h4 :title="work.title">{{ work.title }}</h4>
                <div>
                  <span>{{ work.pageCount }} {{ work.type === "video" ? "个镜头" : work.type === "card" ? "张卡牌" : "页" }}<template v-if="work.style"> · {{ work.style }}</template></span>
                  <time :datetime="work.updatedAt">{{ formatRelative(work.updatedAt) }}</time>
                </div>
              </div>
            </RouterLink>
          </div>
          <div v-else class="home-empty">
            <img src="@starpage/ui/art/shelf.webp" alt="" width="204" height="136" />
            <div>
              <strong>你的第一本书，还在等一个开头</strong>
              <p>写下主题，试着为故事设计角色和画面。</p>
              <RouterLink class="primary-button" to="/create/book">创建第一本星页</RouterLink>
            </div>
          </div>
        </section>
        <section>
          <div class="section-heading"><h3>创作工具</h3></div>
          <div class="creation-entry-grid">
            <RouterLink v-for="entry in creationEntries" :key="entry.to" class="creation-entry" :to="entry.to">
              <span class="entry-art" :class="entry.tone" aria-hidden="true"></span>
              <span class="entry-body"><strong>{{ entry.label }}</strong><small>{{ entry.description }}</small></span>
              <AppIcon name="chevron-right" :size="17" />
            </RouterLink>
          </div>
        </section>
      </div>

      <aside class="dashboard-rail">
        <section class="inspiration-card">
          <div class="rail-card-head">
            <h3><AppIcon name="sparkles" :size="18" />今天的灵感</h3>
            <span>{{ monthLabel }}</span>
          </div>
          <blockquote>{{ todayIdea }}</blockquote>
          <button class="inspiration-action" :disabled="creating" @click="startBookWithIdea">
            {{ creating ? "正在创建…" : "就用这个灵感" }}<AppIcon name="chevron-right" :size="16" />
          </button>
        </section>

        <section class="rail-card">
          <div class="rail-card-head"><h3>正在生成</h3><RouterLink to="/jobs">任务中心</RouterLink></div>
          <p v-if="loading" class="rail-empty" role="status">正在加载任务…</p>
          <div v-else-if="jobError" class="rail-error" role="alert">
            <p>{{ jobError }}</p><button class="text-button" @click="load">重试</button>
          </div>
          <div v-else-if="activeJobs.length" class="mini-task-list">
            <RouterLink v-for="job in activeJobs" :key="job.id" to="/jobs" class="mini-task">
              <div>
                <strong>{{ job.stage || (job.status === "queued" ? "等待生成" : "正在生成") }}</strong>
                <div class="mini-progress" role="progressbar" :aria-valuenow="job.progress" aria-valuemin="0" aria-valuemax="100"
                  :aria-label="job.stage || '生成进度'">
                  <i :style="{ width: `${job.progress}%` }" />
                </div>
              </div>
              <span>{{ job.status === "queued" ? "已排队" : job.progress + "%" }}</span>
            </RouterLink>
          </div>
          <div v-else class="rail-empty"><AppIcon name="clock" :size="18" /><span>没有正在执行的任务</span></div>
          <div v-if="!loading && !jobError && activeJobTotal > activeJobs.length" class="task-foot">
            <span>共 {{ activeJobTotal }} 个任务进行中</span><RouterLink to="/jobs">查看全部</RouterLink>
          </div>
        </section>

        <section class="rail-card">
          <div class="rail-card-head">
            <h3>社区回响</h3><a :href="squareUrl" target="_blank" rel="noreferrer">去广场</a>
          </div>
          <p v-if="loading" class="rail-empty" role="status">正在加载已发布作品…</p>
          <div v-else-if="publishedError" class="rail-error" role="alert">
            <p>已发布作品暂时无法加载。</p><button class="text-button" @click="load">重试</button>
          </div>
          <div v-else-if="latestPublished.length" class="mini-publication-list">
            <a v-for="work in latestPublished" :key="work.id" :href="`${squareUrl}?q=${encodeURIComponent(work.title)}`"
              target="_blank" rel="noreferrer">
              <img v-if="work.coverUrl && !failedCovers[work.id]" v-media-src="work.coverUrl" alt="" loading="lazy"
                @error="failedCovers[work.id] = true" />
              <span v-else class="mini-fallback"><AppIcon name="book" :size="22" /></span>
              <span>
                <strong>{{ work.title }}</strong>
                <small>{{ work.likeCount }} 喜欢 · {{ work.viewCount }} 阅读</small>
              </span>
            </a>
          </div>
          <div v-else class="rail-empty"><AppIcon name="heart" :size="18" /><span>发布作品后，可以在这里查看读者互动</span></div>
        </section>
      </aside>
    </div>
  </div>
</template>

<style scoped src="./home/dashboard.css"></style>
