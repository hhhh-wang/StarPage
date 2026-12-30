<script setup lang="ts">
import { computed, onMounted, ref } from 'vue';
import SiteIcon from '~/components/SiteIcon.vue';
import PublicationCardView from '~/components/PublicationCard.vue';
import CourseCard from '~/components/CourseCard.vue';
import { useSiteApi, useSiteAuth } from '~/composables/useSiteApi';
import { studioLink } from '~/utils/public-navigation';
import type { Course, PublicationCard } from '~/types';

type KidsHome = {
  greeting: string;
  works: PublicationCard[];
  courses: Course[];
  tools: Array<{ key: string; name: string; description: string }>;
  policy: { moderation: string; publishPolicy: string };
};

const toolIcons: Record<string, string> = {
  chat: 'message',
  'text-to-image': 'image',
  'image-to-image': 'edit',
  tts: 'mic',
};

const api = useSiteApi();
const auth = useSiteAuth();
const studioBase = String(useRuntimeConfig().public.studioBase);
const { data, error, pending, refresh } = await useAsyncData('kids-home', () =>
  api.get<KidsHome>('/api/public/v1/kids/home'),
);

const accountStatus = computed(() => {
  if (auth.loading.value) return '正在读取账号儿童模式…';
  if (auth.loadError.value) return '暂时无法读取账号儿童模式';
  if (!auth.user.value) return '登录后可查看账号儿童模式';
  return auth.user.value.kidMode ? '当前账号已开启儿童模式' : '当前账号未开启儿童模式';
});

const searchInput = ref<HTMLInputElement>();
const query = ref('');
const keyword = computed(() => query.value.trim().toLowerCase());
const works = computed(() => {
  const stories = data.value?.works ?? [];
  if (!keyword.value) return stories;
  return stories.filter(story =>
    [story.title, story.authorName, ...(story.tags ?? [])].join(' ').toLowerCase().includes(keyword.value),
  );
});
const visibleTools = computed(() => data.value?.tools ?? []);

function clearSearch() {
  query.value = '';
  searchInput.value?.focus();
}

onMounted(() => { void auth.load(); });
useSeoMeta({
  title: '儿童创意乐园 · 星页',
  description: '和家人一起读故事、画画、学习创作。账号儿童模式与监护授权可在个人中心管理。',
});
</script>

<template>
  <div class="kids-refresh">
    <header class="kids-welcome">
      <div>
        <h1>
          你好呀，<SiteIcon class="kids-star" name="star" :size="40" />
          <em>{{ data?.greeting || '今天想创造什么？' }}</em>
        </h1>
        <p class="kids-prompt">萤火虫落在小狐狸的鼻尖上。它们要去哪儿？用一句话接着写，或画出下一幕。</p>
        <div class="kids-buttons">
          <a :href="studioLink(studioBase, '/create/book')">
            <SiteIcon name="edit" :size="22" />写故事
          </a>
          <a :href="studioLink(studioBase, '/tools/text-to-image')">
            <SiteIcon name="image" :size="22" />画一张画
          </a>
        </div>
      </div>
      <div class="kids-imagination" aria-hidden="true"></div>
    </header>

    <div class="kids-account-state">
      <SiteIcon name="shield" :size="26" />
      <div>
        <strong role="status">{{ accountStatus }}</strong>
        <p>浏览这个页面不会自动更改账号设置。创作、上传和发布按账号设置与监护授权执行。</p>
      </div>
      <a class="kids-link" :href="studioLink(studioBase, '/profile')">
        查看账号设置 <SiteIcon name="arrow-right" :size="18" />
      </a>
    </div>

    <div v-if="error" class="site-error" role="alert">
      <strong>乐园内容暂时无法打开</strong>
      <p>{{ error.message }}</p>
      <button type="button" :disabled="pending" @click="refresh()">
        {{ pending ? '正在重试…' : '再试一次' }}
      </button>
    </div>

    <div v-else-if="pending" class="kids-loading" role="status">
      <p>正在加载故事、创作工具和课程…</p>
      <div class="public-work-grid" aria-hidden="true">
        <div v-for="i in 3" :key="i" class="public-work-skeleton"></div>
      </div>
    </div>

    <template v-else>
      <nav class="kids-quick-links" aria-label="创作与学习入口">
        <a href="#kids-stories">
          <SiteIcon name="book" :size="28" />
          <strong>读故事</strong>
          <span>选一个喜欢的故事</span>
        </a>
        <a :href="studioLink(studioBase, '/create/video')">
          <SiteIcon name="video" :size="28" />
          <strong>编排视频</strong>
          <span>安排镜头和字幕</span>
        </a>
        <a :href="studioLink(studioBase, '/works')">
          <SiteIcon name="grid" :size="28" />
          <strong>我的作品</strong>
          <span>看看自己的创作</span>
        </a>
        <NuxtLink to="/activities">
          <SiteIcon name="calendar" :size="28" />
          <strong>创作活动</strong>
          <span>和家长一起看规则</span>
        </NuxtLink>
      </nav>

      <section class="kids-content-section" aria-labelledby="kids-stories">
        <header>
          <div>
            <h2 id="kids-stories" tabindex="-1">一起读故事</h2>
            <p>这里推荐儿童、亲子与成长主题的公开作品。</p>
          </div>
          <div v-if="data?.works?.length" class="kids-search">
            <label class="site-sr-only" for="kids-query">找一个故事</label>
            <SiteIcon name="search" :size="22" />
            <input
              id="kids-query"
              ref="searchInput"
              v-model="query"
              type="search"
              maxlength="100"
              placeholder="按标题、作者或主题找故事"
            />
            <span class="site-sr-only" role="status">
              {{ keyword ? '找到 ' + works.length + ' 个故事' : '' }}
            </span>
          </div>
        </header>
        <div v-if="works.length" class="public-work-grid">
          <PublicationCardView v-for="work in works" :key="work.id" :work="work" />
        </div>
        <div v-else-if="keyword" class="site-empty">
          <h3>没有找到这个故事</h3>
          <p>换个关键词试试，或看看其他故事。</p>
          <button type="button" class="public-secondary-cta" @click="clearSearch">查看全部故事</button>
        </div>
        <div v-else class="site-empty">
          <h3>故事正在准备中</h3>
          <p>可以先和家长一起认识创作工具。</p>
        </div>
      </section>

      <section class="kids-content-section">
        <header class="kids-section-heading">
          <h2>认识创作工具</h2>
          <a class="kids-link" :href="studioLink(studioBase, '/tools')">
            全部工具 <SiteIcon name="arrow-right" :size="18" />
          </a>
          <p>和家长或老师一起选工具，提交前看一看需要多少积分。</p>
        </header>
        <div v-if="visibleTools.length" class="kids-tools">
          <a v-for="tool in visibleTools" :key="tool.key" :href="studioLink(studioBase, '/tools/' + tool.key)">
            <SiteIcon :name="toolIcons[tool.key] ?? 'sparkles'" :size="26" />
            <div>
              <h3>{{ tool.name }}</h3>
              <p v-if="tool.description">{{ tool.description }}</p>
            </div>
            <SiteIcon name="arrow-right" :size="20" />
          </a>
        </div>
        <p v-else class="site-empty">暂时没有可用的创作工具。</p>
      </section>

      <section class="kids-content-section">
        <header class="kids-section-heading">
          <h2>一起学创作</h2>
          <NuxtLink class="kids-link" to="/edu/courses">
            公开课程 <SiteIcon name="arrow-right" :size="18" />
          </NuxtLink>
          <p>跟着老师学一学，怎么用文字和画面讲故事。</p>
        </header>
        <div v-if="data?.courses?.length" class="academy-grid">
          <CourseCard v-for="course in data.courses" :key="course.id" :course="course" />
        </div>
        <p v-else class="site-empty">课程正在准备中。</p>
      </section>
    </template>

    <section class="kids-parent-note">
      <SiteIcon name="users" :size="28" />
      <div>
        <h2>给家长和老师</h2>
        <p>儿童主题推荐不代替家长判断。请陪孩子挑选故事，提醒孩子别把真实姓名、电话和住址写进作品。使用个人素材和公开发布作品都需满足账号设置与监护授权要求。</p>
        <div class="kids-parent-links">
          <NuxtLink to="/privacy#children">阅读未成年人保护说明</NuxtLink>
          <a :href="studioLink(studioBase, '/profile?tab=guardian')">管理监护授权</a>
          <NuxtLink to="/membership">会员与积分说明</NuxtLink>
          <NuxtLink to="/">返回公共首页</NuxtLink>
        </div>
      </div>
    </section>
  </div>
</template>

<style src="../../assets/css/academy-refresh.css"></style>

<style scoped>
.kids-welcome { display: grid; align-items: center; border-radius: 24px; }
.kids-welcome h1 em { font-style: normal; }
.kids-buttons { display: flex; flex-wrap: wrap; }
.kids-buttons a { display: inline-flex; align-items: center; justify-content: center; border-radius: 12px; }
.kids-account-state { align-items: center; }
.kids-account-state > div { flex: 1; }
.kids-account-state strong { font-size: 15px; }
.kids-account-state p { font-size: 13px; color: var(--public-muted); line-height: 1.8; margin: 8px 0 0; }
.kids-account-state a { color: var(--public-violet); font-size: 14px; }
.kids-quick-links { display: grid; grid-template-columns: repeat(4,minmax(0,1fr)); }
.kids-quick-links a { display: grid; border: 1px solid var(--public-line); border-radius: 16px; }
.kids-quick-links strong { font-size: 19px; }
.kids-quick-links svg { color: var(--public-violet); }
.kids-content-section > header { display: flex; align-items: flex-end; justify-content: space-between; flex-wrap: wrap; }
.kids-content-section header p:not(.public-eyebrow) { font-size: 15px; color: var(--public-muted); }
.kids-content-section header a { color: var(--public-violet); font-size: 15px; }
.kids-content-section label { display: grid; gap: 8px; font-size: 14px; }
.kids-content-section input { padding: 12px; border-radius: 8px; border: 1px solid var(--public-line-strong); font-size: 16px; }
.kids-parent-note { display: flex; align-items: flex-start; gap: 24px; padding: 32px; border-radius: 18px; }
.kids-parent-note > svg { flex-shrink: 0; margin-top: 6px; }
.kids-parent-note h2 { margin: 0 0 16px; }
.kids-parent-note p { font-size: 15px; color: #526078; line-height: 1.9; }
.kids-parent-links { display: flex; gap: 12px 24px; flex-wrap: wrap; }
.kids-parent-links a { font-size: 14px; text-decoration: underline; }

@media (max-width: 1050px) {
  .kids-quick-links { grid-template-columns: repeat(2, minmax(0, 1fr)); }
}

@media (max-width: 760px) {
  .kids-refresh { margin-top: 24px; }
  .kids-account-state { flex-wrap: wrap; }
  .kids-parent-note { padding: 24px; gap: 14px; }
}

@media (max-width: 440px) {
  .kids-quick-links { grid-template-columns: 1fr; }
  .kids-parent-note > svg { display: none; }
}

.kids-refresh {
  --kids-space: clamp(32px, 4vw, 58px);
  width: min(var(--public-max), calc(100% - 2 * var(--public-gutter)));
  margin: clamp(18px, 2.5vw, 36px) auto var(--kids-space);
  overflow-wrap: anywhere;
}

.kids-welcome {
  grid-template-columns: minmax(0, 1fr) minmax(0, 1.1fr);
  gap: clamp(20px, 4vw, 60px);
  padding: 0;
  background: transparent;
}

.kids-welcome h1 {
  margin: 0;
  font-size: clamp(30px, 3.9vw, 56px);
  line-height: 1.32;
  text-wrap: balance;
}

.kids-welcome h1 em {
  display: block;
  color: var(--public-violet);
}

.kids-star {
  width: .8em;
  height: .8em;
  vertical-align: baseline;
  fill: var(--sp-sun);
  color: var(--sp-sun);
  transform: rotate(12deg);
}

.kids-welcome .kids-prompt {
  max-width: 23em;
  margin: 16px 0 0;
  font-size: 16px;
  line-height: 1.8;
  color: var(--public-ink-soft);
  text-wrap: balance;
}

.kids-imagination {
  display: block;
  width: 100%;
  aspect-ratio: 3 / 2;
  padding: 0;
  border-radius: 20px;
  background: #114968 url("@starpage/ui/art/forest.webp") center / cover no-repeat;
  box-shadow: var(--sp-shadow);
}

.kids-buttons {
  gap: 12px;
  margin-top: clamp(18px, 2vw, 28px);
}

.kids-buttons a {
  gap: 9px;
  min-height: 54px;
  padding: 12px clamp(16px, 2vw, 30px);
  color: var(--public-surface);
  background: var(--public-violet);
  font-size: 16px;
  font-weight: 700;
}

.kids-buttons a:nth-child(2) {
  color: var(--public-ink);
  background: var(--sp-sun);
}

.kids-account-state {
  display: grid;
  grid-template-columns: auto minmax(0, 1fr) auto;
  gap: 4px 14px;
  margin-top: 10px;
  padding: 18px 0;
  border: 0;
  border-bottom: 1px solid var(--public-line);
  border-radius: 0;
  background: transparent;
}

.kids-account-state > div { min-width: 0; }
.kids-account-state p { margin-top: 2px; }
.kids-account-state > svg, .kids-tools svg { color: var(--public-violet); }

.kids-link {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  min-height: 44px;
  font-weight: 700;
}

.kids-quick-links {
  gap: clamp(12px, 1.4vw, 20px);
  margin-top: 24px;
}

.kids-quick-links a {
  grid-template-columns: auto minmax(0, 1fr);
  align-items: center;
  gap: 2px 14px;
  padding: 18px clamp(14px, 1.6vw, 24px);
  border-color: transparent;
  background: var(--public-violet-soft);
}

.kids-quick-links a:nth-child(2) { background: var(--public-coral-soft); }
.kids-quick-links a:nth-child(3) { background: var(--public-forest-soft); }
.kids-quick-links a:nth-child(4) { background: var(--public-gold-soft); }
.kids-quick-links svg { grid-row: span 2; }
.kids-quick-links a:nth-child(2) svg { color: var(--public-coral); }
.kids-quick-links a:nth-child(3) svg { color: var(--public-forest); }
.kids-quick-links a:nth-child(4) svg { color: var(--public-gold); }
.kids-quick-links span { color: var(--public-ink-soft); font-size: 13px; }

.kids-content-section, .kids-parent-note { margin-top: var(--kids-space); }
.kids-content-section > header { gap: 10px 20px; margin-bottom: 20px; }
.kids-content-section .kids-section-heading {
  display: grid;
  grid-template-columns: minmax(0, 1fr) auto;
  align-items: center;
  gap: 0 12px;
}

.kids-section-heading p { grid-column: 1 / -1; }
.kids-content-section h2 { margin: 0 0 5px; font-size: clamp(24px, 2.2vw, 30px); }
.kids-content-section header p, .kids-parent-note p { margin: 0; }
.kids-content-section .site-empty { margin: 0; padding: 32px 18px; }
.kids-loading { margin-top: 24px; color: var(--public-muted); }
.kids-loading .public-work-skeleton { height: auto; aspect-ratio: 3 / 2; background: var(--public-violet-soft); }
.site-error button { min-height: 46px; border-radius: var(--sp-field-radius); }

.kids-search {
  position: relative;
  width: min(100%, 320px);
}

.kids-search svg {
  position: absolute;
  top: 50%;
  left: 14px;
  transform: translateY(-50%);
  color: var(--public-muted);
  pointer-events: none;
}

.kids-search input {
  width: 100%;
  min-width: 0;
  min-height: 50px;
  padding: 10px 14px 10px 46px;
  border-radius: var(--sp-field-radius);
  color: var(--public-ink);
  background: var(--public-surface);
}

.kids-search input::placeholder { color: var(--public-muted); }

.kids-tools {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  column-gap: clamp(24px, 4vw, 56px);
}

.kids-tools a {
  display: grid;
  grid-template-columns: auto minmax(0, 1fr) auto;
  align-items: center;
  gap: 16px;
  padding: 18px 4px;
  border-top: 1px solid var(--public-line-strong);
}

.kids-tools a:only-child { grid-column: 1 / -1; }
.kids-tools h3 { margin: 0; font-size: 18px; }
.kids-tools p { margin: 4px 0 0; color: var(--public-muted); font-size: 14px; }

.kids-parent-note { background: var(--public-violet-soft); }
.kids-parent-note h2 { margin-bottom: 8px; font-size: 22px; }
.kids-parent-links { margin-top: 10px; row-gap: 0; }
.kids-parent-links a {
  display: inline-flex;
  align-items: center;
  min-height: 44px;
  color: var(--sp-accent-active);
  text-underline-offset: 4px;
}

@media (hover: hover) {
  .kids-buttons a:hover { box-shadow: inset 0 0 0 2px var(--public-ink); }
  .kids-link:hover { text-decoration: underline; text-underline-offset: 4px; }
  .kids-quick-links a:hover, .kids-tools a:hover { border-color: var(--public-violet); }
  .kids-tools a:hover, .kids-parent-links a:hover { color: var(--public-violet); }
}

@media (min-width: 1101px) {
  .academy-grid:has(> :nth-child(4)) { grid-template-columns: repeat(4, minmax(0, 1fr)); }
}

@media (max-width: 720px) {
  .kids-welcome { grid-template-columns: minmax(0, 1fr); text-align: center; }
  .kids-imagination { grid-row: 1; justify-self: center; max-width: 480px; }
  .kids-welcome .kids-prompt { margin: 12px auto 0; }
  .kids-buttons { justify-content: center; }
  .kids-account-state { grid-template-columns: auto minmax(0, 1fr); align-items: start; padding-bottom: 8px; }
  .kids-account-state a { grid-column: 2; justify-self: start; }
  .kids-search { width: 100%; }
  .kids-tools { grid-template-columns: minmax(0, 1fr); }
  .kids-loading .public-work-skeleton:not(:first-child) { display: none; }
}

@media (max-width: 540px) {
  .kids-quick-links { grid-template-columns: repeat(2, minmax(0, 1fr)); margin-top: 18px; }
  .kids-quick-links a { gap: 4px 8px; padding: 14px 12px; }
  .kids-quick-links svg { grid-row: auto; width: 23px; height: 23px; }
  .kids-quick-links span { grid-column: 1 / -1; }
  .kids-quick-links strong { font-size: 17px; }
  .kids-parent-note { padding: 20px; }
  .kids-parent-links { justify-content: space-between; column-gap: 16px; }
}
</style>
