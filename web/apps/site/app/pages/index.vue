<script setup lang="ts">
import { computed, ref } from "vue";
import SiteIcon from "~/components/SiteIcon.vue";
import PublicationCardView from "~/components/PublicationCard.vue";
import { useSiteApi } from "~/composables/useSiteApi";
import { publicLink, studioLink } from "~/utils/public-navigation";
import type { Activity, Article, Plan, PublicationCard } from "~/types";

type HomeData = {
  heroSubtitle: string;
  featuredWorks: PublicationCard[];
  banners: Array<{ id: string; title: string; subtitle: string; imageUrl: string; link: string }>;
  latestArticles: Article[];
  activities: Activity[];
  plans: Plan[];
  stats: Record<string, number>;
};

const api = useSiteApi();
const studioBase = String(useRuntimeConfig().public.studioBase);
const { data: home, pending, error, refresh } = await useAsyncData("public-home", () => api.get<HomeData>("/api/public/v1/home"));
const works = computed(() => home.value?.featuredWorks || []);
const heroWork = computed(() => works.value[0]);
const paidPlans = computed(() =>
  home.value?.plans.filter(plan => plan.priceCents > 0 && plan.enabled && plan.id !== "education").slice(0, 3) || [],
);
const banners = computed(() => (home.value?.banners || [])
  .map(item => ({ ...item, link: publicLink(item.link, studioBase) }))
  .filter(item => item.link));
const failedCovers = ref(new Set<string>());
const creations = [
  { title: "星页创作", description: "写故事，设计角色与分镜", art: "story", path: "/create/book" },
  { title: "视频创作", description: "用镜头、字幕和配音讲故事", art: "cinema", path: "/create/video" },
  { title: "卡牌工坊", description: "设计卡面，做成主题套组", art: "cards", path: "/cards" },
  { title: "AI 工具", description: "生成图片，处理画面与声音", art: "paint", path: "/tools" },
];
const metrics = [
  { key: "works", label: "公开作品" },
  { key: "creators", label: "公开作品创作者" },
  { key: "chapters", label: "公开作品页面" },
  { key: "courses", label: "公开课程" },
];
useSeoMeta({
  title: "星页 StarPage · AI 故事创作与 AIGC 教育",
  description: "从故事、角色、分镜到画布与配音，用星页完成原创作品。发现创作者的故事，探索课堂中的 AIGC 学习。",
  ogTitle: "星页 · 把灵感变成一本故事书",
  ogType: "website",
});
</script>

<template>
  <div class="site-home">
    <section class="home-intro" aria-labelledby="home-headline">
      <img
        class="home-sky"
        src="@starpage/ui/art/sky.webp"
        width="1942"
        height="809"
        fetchpriority="high"
        alt=""
      />
      <div class="home-width">
        <div class="home-intro-copy">
          <h1 id="home-headline">把灵感，<br />变成一本<em>故事书</em></h1>
          <p>{{ home?.heroSubtitle || '从第一句话到最后一页，用 AI 一起写故事、画角色、编排分镜，为自己的作品配上声音。' }}</p>
          <div class="home-actions">
            <a class="public-primary-cta" :href="studioLink(studioBase, '/create/book')">
              开始创作星页 <SiteIcon name="arrow-right" :size="19" />
            </a>
            <NuxtLink class="public-secondary-cta" to="/edu">
              <SiteIcon name="graduation" :size="20" /> 探索 AIGC 教育
            </NuxtLink>
          </div>
          <NuxtLink v-if="heroWork" class="home-browse-link" :to="`/read/${encodeURIComponent(heroWork.id)}`">
            <SiteIcon name="book" :size="17" />
            <span>读一读《{{ heroWork.title }}》</span>
            <SiteIcon name="chevron-right" :size="15" />
          </NuxtLink>
          <NuxtLink v-else class="home-browse-link" to="/square">
            <SiteIcon name="book" :size="17" /> 先读读大家的故事
          </NuxtLink>
        </div>
      </div>
    </section>

    <div class="home-width">
      <div v-if="error" class="site-error" role="alert">
        <strong>首页内容暂时无法加载</strong>
        <p>{{ error.message }}</p>
        <button :disabled="pending" @click="refresh()">重新加载</button>
      </div>

      <section class="home-section home-create">
        <header>
          <h2>今天，想创作什么？</h2>
          <a :href="studioLink(studioBase)" class="site-text-link">进入创作台 <SiteIcon name="arrow-right" :size="17" /></a>
        </header>
        <div class="home-creations">
          <a v-for="item in creations" :key="item.path" :href="studioLink(studioBase, item.path)">
            <div class="home-entry-art" :class="item.art" aria-hidden="true"></div>
            <div class="home-entry-title">
              <h3>{{ item.title }}</h3>
              <SiteIcon name="arrow-right" :size="19" />
            </div>
            <p>{{ item.description }}</p>
          </a>
        </div>
      </section>

      <section v-if="!error || works.length" class="home-section">
        <header>
          <h2>来自作品广场的故事</h2>
          <NuxtLink to="/square" class="site-text-link">浏览作品广场 <SiteIcon name="arrow-right" :size="17" /></NuxtLink>
        </header>
        <div v-if="pending && !home" class="public-work-grid" role="status" aria-label="正在加载作品">
          <div v-for="i in 3" :key="i" class="public-work-skeleton"></div>
        </div>
        <div v-else-if="works.length" class="public-work-grid home-library">
          <PublicationCardView v-for="work in works" :key="work.id" :work="work" />
        </div>
        <div v-else class="site-empty home-empty">
          <img src="@starpage/ui/art/shelf.webp" alt="" width="198" height="132" loading="lazy" />
          <h3>还没有公开作品</h3>
          <a class="site-text-link" :href="studioLink(studioBase, '/create/book')">创作第一本故事书</a>
        </div>
        <dl v-if="home" class="home-stats">
          <div v-for="metric in metrics" :key="metric.key">
            <dt>{{ metric.label }}</dt>
            <dd>{{ (home.stats[metric.key] ?? 0).toLocaleString('zh-CN') }}</dd>
          </div>
        </dl>
      </section>

      <section class="home-education">
        <img src="@starpage/ui/art/class.webp" width="900" height="600" loading="lazy" alt="" />
        <div>
          <h2>让创作走进课堂</h2>
          <p>从观察身边的事物开始，让学生用文字、画面和声音表达想法。老师可以安排课程与作业，跟踪学习进度，在作品上留下点评。</p>
          <NuxtLink class="public-primary-cta" to="/edu">了解教育方案 <SiteIcon name="arrow-right" :size="18" /></NuxtLink>
        </div>
      </section>

      <section v-if="home?.latestArticles.length || home?.activities.length || banners.length" class="home-section">
        <header>
          <h2>创作手记与活动</h2>
          <NuxtLink to="/blog" class="site-text-link">创作博客 <SiteIcon name="arrow-right" :size="17" /></NuxtLink>
        </header>
        <div class="home-editorial">
          <NuxtLink v-for="article in home?.latestArticles" :key="article.id" :to="`/blog/${encodeURIComponent(article.slug)}`">
            <img v-if="article.coverUrl && !failedCovers.has(article.coverUrl)" :key="article.coverUrl"
              v-media-src="article.coverUrl" alt="" loading="lazy" @error="failedCovers.add(article.coverUrl)" />
            <img v-else src="@starpage/ui/art/desk.webp" alt="" loading="lazy" />
            <div><span>创作阅读</span><h3>{{ article.title }}</h3><p>{{ article.summary }}</p></div>
          </NuxtLink>
          <NuxtLink v-for="activity in home?.activities" :key="activity.id" :to="`/activities/${encodeURIComponent(activity.id)}`">
            <img v-if="activity.coverUrl && !failedCovers.has(activity.coverUrl)" :key="activity.coverUrl"
              v-media-src="activity.coverUrl" alt="" loading="lazy" @error="failedCovers.add(activity.coverUrl)" />
            <img v-else src="@starpage/ui/art/festival.webp" alt="" loading="lazy" />
            <div><span>活动</span><h3>{{ activity.title }}</h3><p>{{ activity.summary }}</p></div>
          </NuxtLink>
          <a v-for="banner in banners" :key="banner.id" :href="banner.link">
            <img v-if="banner.imageUrl && !failedCovers.has(banner.imageUrl)" :key="banner.imageUrl"
              v-media-src="banner.imageUrl" alt="" loading="lazy" @error="failedCovers.add(banner.imageUrl)" />
            <img v-else src="@starpage/ui/art/voyage.webp" alt="" loading="lazy" />
            <div><span>站点推荐</span><h3>{{ banner.title }}</h3><p>{{ banner.subtitle }}</p></div>
          </a>
        </div>
      </section>

      <section v-if="paidPlans.length" class="home-section">
        <header>
          <h2>选择适合你的创作计划</h2>
          <NuxtLink to="/membership" class="site-text-link">比较全部权益 <SiteIcon name="arrow-right" :size="17" /></NuxtLink>
        </header>
        <div class="home-plans">
          <article v-for="plan in paidPlans" :key="plan.id">
            <h3>{{ plan.name }} <span v-if="plan.badge">{{ plan.badge }}</span></h3>
            <p>{{ plan.tagline }}</p>
            <div><strong>¥{{ (plan.priceCents / 100).toFixed(2) }}</strong> / {{ plan.period }}</div>
            <ul>
              <li v-for="benefit in plan.benefits.slice(0, 4)" :key="benefit">
                <SiteIcon name="check" :size="17" />{{ benefit }}
              </li>
            </ul>
            <NuxtLink class="public-secondary-cta" :to="`/membership#${encodeURIComponent(plan.id)}`">查看{{ plan.name }}</NuxtLink>
          </article>
        </div>
      </section>

      <section class="home-final-cta">
        <h2>下一个故事，由你开始</h2>
        <div class="home-actions">
          <a class="public-primary-cta" :href="studioLink(studioBase, '/create/book')">开始创作 <SiteIcon name="arrow-right" :size="18" /></a>
          <NuxtLink class="public-secondary-cta" to="/edu#consult">教育合作</NuxtLink>
        </div>
      </section>
    </div>
  </div>
</template>

<style src="../assets/css/home.css"></style>
