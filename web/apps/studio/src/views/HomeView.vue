<script setup lang="ts">
import { computed, onMounted, ref } from "vue";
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
const loading = ref(true);
const creating = ref(false);

const greeting = computed(() => {
  const hour = new Date().getHours();
  if (hour < 6) return "夜深了";
  if (hour < 11) return "早上好";
  if (hour < 14) return "中午好";
  if (hour < 18) return "下午好";
  return "晚上好";
});
const activeJobs = computed(() => jobs.value.filter((job) => job.status === "running" || job.status === "queued").slice(0, 3));
const latestPublished = computed(() => recentWorks.value.filter((work) => work.status === "published").slice(0, 3));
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
  loading.value = true;
  try {
    const [workList, jobList] = await Promise.all([
      api.get<WorkList>("/api/v1/works", { pageSize: 8 }),
      api.get<JobList>("/api/v1/jobs", { pageSize: 6 }),
    ]);
    recentWorks.value = workList.items;
    jobs.value = jobList.items;
  } catch (error) {
    toast.error(formatApiError(error));
  } finally {
    loading.value = false;
  }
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
</script>

<template>
  <div class="home-view">
    <section class="home-hero">
      <div class="home-hero-copy">
        <div class="hero-greeting">
          <span>{{ greeting }}，{{ session.displayName }}</span>
          <span class="hero-date">{{ monthLabel }}</span>
        </div>
        <h2>今天，想讲一个<br /><em>什么样的故事？</em></h2>
        <p>从一句话开始，星页会陪你长出角色、画面和声音。你只需要负责想象。</p>
        <div class="hero-actions">
          <button class="hero-primary" :disabled="creating" @click="router.push('/create/book')">
            <AppIcon name="sparkles" :size="18" />
            {{ creating ? "正在打开…" : "开始一本新绘本" }}
          </button>
          <button class="hero-secondary" :disabled="creating" @click="startBookWithIdea">
            <AppIcon name="refresh" :size="17" /> 用今日灵感开工
          </button>
        </div>
        <div class="hero-meta">
          <span><AppIcon name="shield" :size="14" /> 原创内容保护</span>
          <span><AppIcon name="sparkles" :size="14" /> AI 辅助创作</span>
          <span><AppIcon name="download" :size="14" /> 多格式导出</span>
        </div>
      </div>
      <div class="home-hero-art">
        <div class="hero-art-halo" />
        <div class="hero-paper">
          <div class="paper-sky">
            <span class="paper-moon" />
            <span v-for="n in 9" :key="n" class="paper-star" :style="{ '--i': n }" />
            <div class="paper-hill hill-one" />
            <div class="paper-hill hill-two" />
            <div class="paper-child"><span class="child-head" /><span class="child-body" /></div>
          </div>
          <div class="paper-caption">
            <span>今日灵感</span>
            <strong>把一个小小的愿望，<br />变成会发光的书。</strong>
          </div>
        </div>
        <div class="hero-floating-note">
          <AppIcon name="wand" :size="17" />
          <span><strong>故事已准备好</strong><small>下一步：遇见你的角色</small></span>
        </div>
        <span class="hero-scribble">once upon a time…</span>
      </div>
    </section>

    <section class="dashboard-grid">
      <div class="dashboard-main">
        <div class="section-heading">
          <div><p class="eyebrow">YOUR CREATIONS</p><h3>继续创作</h3></div>
          <RouterLink class="section-link" to="/works">全部作品 <AppIcon name="chevron-right" :size="14" /></RouterLink>
        </div>

        <div v-if="loading" class="recent-work-grid">
          <div v-for="i in 3" :key="i" class="recent-work-card skeleton-card"><div class="skeleton recent-cover" /><div class="skeleton line" /></div>
        </div>
        <div v-else-if="recentWorks.length" class="recent-work-grid">
          <article v-for="work in recentWorks.slice(0, 3)" :key="work.id" class="recent-work-card" @click="router.push(work.type === 'book' ? `/editor/${work.id}` : work.type === 'video' ? `/create/video/${work.id}` : work.type === 'card' ? `/cards/${work.id}` : '/works')">
            <div class="recent-cover" :style="{ backgroundImage: `url(${work.coverUrl})` }">
              <span class="badge" :class="work.status">{{ statusLabel(work.status) }}</span>
              <span class="recent-cover-shade" />
              <span class="recent-open"><AppIcon name="edit" :size="16" /> 继续编辑</span>
            </div>
            <div class="recent-work-copy">
              <div><h4>{{ work.title }}</h4><p>{{ work.pageCount }} {{ work.type === "video" ? "个镜头" : work.type === "card" ? "张卡牌" : "页" }} · {{ work.style }}</p></div>
              <span class="recent-time">{{ formatRelative(work.updatedAt) }}</span>
            </div>
          </article>
        </div>
        <div v-else class="empty-state home-empty">
          <span class="empty-orb"><AppIcon name="book" :size="22" /></span>
          <strong>你的第一本书，还在等一个开头</strong>
          <p>从一个主题开始，星页会帮你写出故事、抽取角色，再把它们放进画面里。</p>
          <button class="primary-button" @click="router.push('/create/book')">创建第一本绘本</button>
        </div>

        <div class="section-heading section-spaced">
          <div><p class="eyebrow">START SOMETHING NEW</p><h3>从哪里开始？</h3></div>
        </div>
        <div class="creation-entry-grid">
          <button class="creation-entry entry-story" @click="router.push('/create/book')">
            <span class="entry-icon"><AppIcon name="book" :size="23" /></span>
            <span><strong>绘本创作</strong><small>故事、角色、分镜、画布</small></span>
            <AppIcon name="chevron-right" :size="17" />
          </button>
          <button class="creation-entry entry-tool" @click="router.push('/tools/text-to-image')">
            <span class="entry-icon"><AppIcon name="image" :size="23" /></span>
            <span><strong>生成一张画</strong><small>把脑海里的场景变成画面</small></span>
            <AppIcon name="chevron-right" :size="17" />
          </button>
          <button class="creation-entry entry-character" @click="router.push('/roles')">
            <span class="entry-icon"><AppIcon name="users" :size="23" /></span>
            <span><strong>认识新角色</strong><small>让角色拥有自己的故事</small></span>
            <AppIcon name="chevron-right" :size="17" />
          </button>
          <button class="creation-entry entry-more" @click="router.push('/tools')">
            <span class="entry-icon"><AppIcon name="grid" :size="23" /></span>
            <span><strong>探索 AI 工具</strong><small>视频、涂鸦、配音、翻译</small></span>
            <AppIcon name="chevron-right" :size="17" />
          </button>
          <button class="creation-entry entry-video creation-entry-wide" @click="router.push('/create/video')">
            <span class="entry-icon"><AppIcon name="video" :size="23" /></span>
            <span><strong>四步做一支原创短片</strong><small>故事文案、镜头画面、封面字幕、预览导出，一次完成</small></span>
            <span class="entry-video-tag">NEW</span>
            <AppIcon name="chevron-right" :size="17" />
          </button>
          <button class="creation-entry entry-card creation-entry-wide" @click="router.push('/cards')">
            <span class="entry-icon"><AppIcon name="cards" :size="23" /></span>
            <span><strong>打开卡牌工坊</strong><small>文化主题、十二张套组、双面卡牌与卡组导出</small></span>
            <span class="entry-card-tag">CARD</span>
            <AppIcon name="chevron-right" :size="17" />
          </button>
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
          <div v-if="activeJobs.length" class="mini-task-list">
            <div v-for="job in activeJobs" :key="job.id" class="mini-task">
              <span class="mini-task-icon"><AppIcon name="sparkles" :size="16" /></span>
              <div><strong>{{ job.stage }}</strong><span>{{ job.capability }}</span><div class="mini-progress"><i :style="{ width: `${job.progress}%` }" /></div></div>
              <b>{{ job.progress }}%</b>
            </div>
          </div>
          <div v-else class="rail-empty"><AppIcon name="clock" :size="18" /><span>没有正在执行的任务</span></div>
          <div v-if="jobs.length" class="task-foot"><span>最近完成 {{ jobs.filter((job) => job.status === "succeeded").length }} 个任务</span><RouterLink to="/jobs">查看记录</RouterLink></div>
        </div>

        <div class="rail-card published-card">
          <div class="rail-card-head"><h3>社区回响</h3><a href="http://localhost:3000/square" target="_blank" rel="noreferrer">去广场</a></div>
          <div v-if="latestPublished.length" class="mini-publication-list">
            <a v-for="work in latestPublished" :key="work.id" :href="`http://localhost:3000/square?q=${encodeURIComponent(work.title)}`" target="_blank" rel="noreferrer">
              <img :src="work.coverUrl" :alt="work.title" />
              <span><strong>{{ work.title }}</strong><small>{{ work.likeCount }} 喜欢 · {{ work.viewCount }} 阅读</small></span>
            </a>
          </div>
          <div v-else class="rail-empty"><AppIcon name="heart" :size="18" /><span>发布作品后，读者会在这里留下回响</span></div>
        </div>
      </aside>
    </section>
  </div>
</template>
