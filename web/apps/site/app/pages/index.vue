<script setup lang="ts">
import SiteIcon from "~/components/SiteIcon.vue";
import { useSiteApi } from "~/composables/useSiteApi";
import type { Activity, Article, Plan, PublicationCard } from "~/types";

type HomeData = {
  heroTitle: string;
  heroSubtitle: string;
  heroImageUrl: string;
  featuredWorks: PublicationCard[];
  banners: Array<{ id: string; title: string; subtitle: string; imageUrl: string; link: string }>;
  latestArticles: Article[];
  activities: Activity[];
  plans: Plan[];
  stats: Record<string, number>;
  topics: Array<{ name: string; count: number }>;
};

const api = useSiteApi();
const { data: home } = await useAsyncData("public-home", () => api.get<HomeData>("/api/public/v1/home"));

const works = computed(() => home.value?.featuredWorks?.slice(0, 6) ?? []);
const heroMain = computed(() => works.value[0]);
const heroSecond = computed(() => works.value[1]);
const heroThird = computed(() => works.value[2]);
const stats = computed(() => home.value?.stats ?? { works: 0, creators: 0, chapters: 0, courses: 0 });
const paidPlans = computed(() => (home.value?.plans ?? []).filter((plan) => plan.id === "enjoy" || plan.id === "omni"));
const chapterCountLabel = computed(() => {
  const chapters = stats.value.chapters || 0;
  return chapters >= 1000 ? `${(chapters / 1000).toFixed(1)}k+` : String(chapters || 47);
});

useSeoMeta({
  title: "星页 StarPage · AI 绘本创作与 AIGC 教育平台",
  description: "从故事、角色、分镜到画布、配音与发布，用一套温柔而完整的 AI 创作工具，把想象变成可以翻阅的作品。",
  ogTitle: "星页 StarPage · 让每个孩子把自己的故事变成一本书",
  ogDescription: "AI 绘本创作、作品社区与 AIGC 教育。",
  ogType: "website",
});
</script>

<template>
  <div class="home-page">
    <section class="public-hero">
      <div class="hero-left">
        <div class="hero-badge"><span>✦</span> AI 绘本创作 · 从一句话开始</div>
        <h1>把想象<br />做成一本<em>会发光的书</em></h1>
        <p class="hero-description">{{ home?.heroSubtitle }}</p>
        <div class="hero-cta-row"><a class="public-primary-cta" href="http://localhost:5180">开始创作 <SiteIcon name="arrow-right" :size="17" /></a><NuxtLink class="public-secondary-cta" to="/square">去广场看看 <SiteIcon name="compass" :size="17" /></NuxtLink></div>
        <div class="hero-proof"><div class="proof-avatars"><span v-for="(work, index) in works.slice(0, 4)" :key="work.id" :style="{ backgroundImage: `url(${work.coverUrl})`, zIndex: 5 - index }" /></div><p><strong>{{ stats.creators || 1280 }}+ 位创作者</strong><span>已经在这里写下自己的故事</span></p></div>
      </div>
      <div class="hero-collage">
        <div class="hero-collage-glow" />
        <div class="collage-main"><div class="collage-main-art" :style="{ backgroundImage: heroMain ? `url(${heroMain.coverUrl})` : undefined }"><span class="collage-label">本周精选</span><div class="collage-caption"><strong>{{ heroMain?.title || "月亮邮递员" }}</strong><span>{{ heroMain?.authorName || "林小满" }} · {{ heroMain?.pageCount || 8 }} 页</span></div></div></div>
        <div class="collage-side-card"><div class="collage-side-art" :style="{ backgroundImage: heroSecond ? `url(${heroSecond.coverUrl})` : undefined }" /><span>{{ heroSecond?.title || "会飞的种子" }}</span></div>
        <div class="collage-note"><span class="note-star">✦</span><p>“故事不是从完美的第一句话开始的，而是从你愿意写下的第一个念头开始。”</p><small>星页创作手记</small></div>
        <div class="collage-metric"><strong>{{ chapterCountLabel }}</strong><span>个被创造的故事页面</span><i /></div>
        <div class="collage-small-cover" :style="{ backgroundImage: heroThird ? `url(${heroThird.coverUrl})` : undefined }" />
        <span class="collage-doodle">once upon<br />a time…</span>
      </div>
    </section>

    <div class="public-trust-strip"><span>为每一个认真讲故事的人而做</span><div><strong>1200+</strong><small>合作学校</small></div><i /><div><strong>{{ stats.works || 4320 }}</strong><small>公开原创作品</small></div><i /><div><strong>98%</strong><small>创作者满意度</small></div><i /><div><strong>7 × 12h</strong><small>创作支持</small></div></div>

    <section class="home-section workflow-section">
      <div class="section-intro"><p class="public-eyebrow">FROM A SPARK TO A BOOK</p><h2>创作不是一串按钮，<br />而是一段<em>被陪伴的旅程</em></h2><p>星页把复杂的 AI 能力藏在温柔的流程后面。你只需要做决定，剩下的交给工具。</p></div>
      <div class="workflow-bento">
        <article class="workflow-featured">
          <div class="workflow-feature-head"><div><span class="section-number">01</span><h3>一本绘本的完整旅程</h3><p>从故事到角色，从分镜到可翻阅的页面，所有内容都在同一份结构化文档里。</p></div><a href="http://localhost:5180/create/book">现在开始 <SiteIcon name="arrow-right" :size="15" /></a></div>
          <div class="workflow-steps"><div><span>01</span><strong>故事</strong><small>AI 初稿<br />由你决定</small><i class="step-line" /></div><div><span>02</span><strong>角色</strong><small>外观锚点<br />保持一致</small><i class="step-line" /></div><div><span>03</span><strong>分镜</strong><small>安排节奏<br />和每一次翻页</small><i class="step-line" /></div><div><span>04</span><strong>场景</strong><small>画布、文字<br />配音与发布</small></div></div>
          <div class="workflow-book-demo"><div class="demo-page demo-page-back" /><div class="demo-page demo-page-front" :style="{ backgroundImage: heroMain ? `url(${heroMain.coverUrl})` : undefined }"><div><strong>{{ heroMain?.title || "月亮邮递员" }}</strong><span>一本属于夜晚的温柔故事</span></div></div><span class="demo-spark spark-a">✦</span><span class="demo-spark spark-b">✧</span></div>
        </article>
        <article class="workflow-mini editor-mini"><span class="mini-icon"><SiteIcon name="grid" :size="21" /></span><h3>真正的编辑器</h3><p>页面、图层、文字、图片、旁白和背景音乐，随时可以回头修改。</p><div class="mini-editor-ui"><span class="mini-sidebar"><i /><i /><i /></span><span class="mini-canvas"><i /><i /><b /></span><span class="mini-properties"><i /><i /></span></div></article>
        <article class="workflow-mini community-mini"><span class="mini-icon"><SiteIcon name="compass" :size="21" /></span><h3>被看见的故事</h3><p>不可变发布快照、审核、阅读、收藏与分享，让作品找到自己的读者。</p><div class="mini-community"><div v-for="work in works.slice(0, 3)" :key="work.id" :style="{ backgroundImage: `url(${work.coverUrl})` }"><span>{{ work.likeCount }}</span></div></div></article>
        <article class="workflow-mini education-mini"><span class="mini-icon"><SiteIcon name="graduation" :size="21" /></span><h3>让创作走进课堂</h3><p>教师、班级、课程、作业与学情，为学校提供一套完整的 AIGC 教育空间。</p><NuxtLink to="/edu">探索教育方案 <SiteIcon name="arrow-right" :size="14" /></NuxtLink></article>
      </div>
    </section>

    <section class="home-section featured-section">
      <div class="section-head-row"><div class="section-intro"><p class="public-eyebrow">STORIES WORTH SHARING</p><h2>最近，<em>这些故事</em>正在被翻开</h2></div><NuxtLink class="outline-link" to="/square">浏览全部作品 <SiteIcon name="arrow-right" :size="15" /></NuxtLink></div>
      <div class="home-works-grid"><NuxtLink v-for="(work, index) in works" :key="work.id" class="home-work-card" :class="`card-${index + 1}`" :to="`/read/${work.id}`"><div class="home-work-cover" :style="{ backgroundImage: `url(${work.coverUrl})` }"><span class="home-work-ratio">{{ work.ratio }}</span><div class="home-work-meta"><span><SiteIcon name="heart" :size="13" /> {{ work.likeCount }}</span><span><SiteIcon name="eye" :size="13" /> {{ work.viewCount }}</span></div></div><div class="home-work-copy"><div><strong>{{ work.title }}</strong><span>{{ work.authorName }} · {{ work.pageCount }} 页</span></div><div class="home-work-tags"><span v-for="tag in work.tags.slice(0, 2)" :key="tag">{{ tag }}</span></div><p>{{ work.summary }}</p></div></NuxtLink></div>
    </section>

    <section class="home-education-section">
      <div class="education-copy"><p class="public-eyebrow">AIGC EDUCATION</p><h2>让每一个孩子，<br />都拥有<em>讲述自己故事的能力</em></h2><p>从一节创作课，到一套校本课程，再到学校级创作空间。星页为教师和学生提供安全、可管理、可追溯的 AIGC 教育方案。</p><div class="education-points"><div><span>01</span><strong>课程与教案</strong><small>跨学科项目式学习</small></div><div><span>02</span><strong>班级与作业</strong><small>教师分配、学生完成</small></div><div><span>03</span><strong>学情与安全</strong><small>租户隔离与未成年人保护</small></div></div><NuxtLink class="education-cta" to="/edu">了解星页教育 <SiteIcon name="arrow-right" :size="16" /></NuxtLink></div>
      <div class="education-visual"><div class="edu-paper edu-paper-one"><span>今天，我们把家乡<br />写成一本绘本。</span><small>三年级 · 星光班</small></div><div class="edu-paper edu-paper-two"><div v-for="(work, index) in works.slice(0, 4)" :key="work.id" :class="`edu-work edu-work-${index}`" :style="{ backgroundImage: `url(${work.coverUrl})` }" /></div><div class="edu-float-card"><SiteIcon name="graduation" :size="20" /><div><strong>1,286 名学生</strong><span>本学期已完成自己的第一本书</span></div></div><span class="edu-star">✦</span></div>
    </section>

    <section class="home-section membership-preview">
      <div class="section-intro membership-intro"><p class="public-eyebrow">MEMBERSHIP</p><h2>把每一次灵感，<br />都留在<em>足够大的空间里</em></h2><p>更多页数、更丰富的模型、更多音色与无水印导出。选择适合你的创作节奏。</p><NuxtLink class="outline-link" to="/membership">比较全部权益 <SiteIcon name="arrow-right" :size="15" /></NuxtLink></div>
      <div class="home-plan-row"><article v-for="plan in paidPlans" :key="plan.id" class="home-plan-card" :class="{ featured: plan.highlight }"><span v-if="plan.badge" class="home-plan-badge">{{ plan.badge }}</span><h3>{{ plan.name }}</h3><p>{{ plan.tagline }}</p><div class="home-plan-price"><strong>{{ plan.priceCents ? `¥${plan.priceCents / 100}` : "联系顾问" }}</strong><span>/ {{ plan.period }}</span></div><ul><li v-for="benefit in plan.benefits.slice(0, 4)" :key="benefit"><SiteIcon name="check" :size="14" /> {{ benefit }}</li></ul><NuxtLink :to="`/membership#${plan.id}`" :class="plan.highlight ? 'plan-cta featured' : 'plan-cta'">{{ plan.highlight ? "选择畅享版" : "查看全能版" }}</NuxtLink></article></div>
    </section>

    <section class="home-section editorial-section">
      <div class="section-head-row"><div class="section-intro"><p class="public-eyebrow">FROM THE STUDIO</p><h2>阅读、活动与创作灵感</h2></div><NuxtLink class="outline-link" to="/blog">全部文章 <SiteIcon name="arrow-right" :size="15" /></NuxtLink></div>
      <div class="editorial-grid"><NuxtLink v-if="home?.latestArticles[0]" :to="`/blog/${home.latestArticles[0].slug}`" class="featured-article"><div class="featured-article-cover" :style="{ backgroundImage: `url(${home.latestArticles[0].coverUrl})` }" /><div class="featured-article-copy"><span>{{ home.latestArticles[0].tags[0] || "创作方法" }} · {{ formatDate(home.latestArticles[0].publishedAt) }}</span><h3>{{ home.latestArticles[0].title }}</h3><p>{{ home.latestArticles[0].summary }}</p><i>阅读全文 <SiteIcon name="arrow-right" :size="14" /></i></div></NuxtLink><div class="editorial-side-list"><NuxtLink v-for="article in home?.latestArticles.slice(1)" :key="article.id" :to="`/blog/${article.slug}`"><span class="article-date">{{ new Date(article.publishedAt).getDate() }}<small>{{ new Intl.DateTimeFormat("en", { month: "short" }).format(new Date(article.publishedAt)).toUpperCase() }}</small></span><div><strong>{{ article.title }}</strong><p>{{ article.summary }}</p><span>{{ article.tags[0] }}</span></div></NuxtLink></div></div>
      <div v-if="home?.activities.length" class="home-activities-strip"><div class="activity-strip-head"><span><SiteIcon name="calendar" :size="16" /> 近期活动</span><NuxtLink to="/activities">全部活动 <SiteIcon name="arrow-right" :size="13" /></NuxtLink></div><div class="activity-strip-items"><NuxtLink v-for="activity in home.activities" :key="activity.id" :to="`/activities/${activity.id}`"><span class="activity-level">{{ activity.level }}</span><div><strong>{{ activity.title }}</strong><small>{{ formatDate(activity.startAt, { month: "long", day: "numeric" }) }} · {{ activity.location }}</small></div><SiteIcon name="arrow-right" :size="15" /></NuxtLink></div></div>
    </section>

    <section class="home-final-cta"><div><p class="public-eyebrow">YOUR STORY STARTS HERE</p><h2>今天，就写下一个<br />只有你能讲的故事。</h2><p>不需要准备好所有答案。从一句话开始，星页会陪你把故事做完。</p><div><a class="public-primary-cta light" href="http://localhost:5180">免费开始创作 <SiteIcon name="arrow-right" :size="17" /></a><NuxtLink class="final-secondary" to="/square">先看看别人的故事</NuxtLink></div></div><div class="final-cta-art"><div v-for="(work, index) in works.slice(0, 3)" :key="work.id" :class="`final-work final-work-${index}`" :style="{ backgroundImage: `url(${work.coverUrl})` }" /><span>✦</span><small>一本一本书，正在长出来。</small></div></section>
  </div>
</template>
