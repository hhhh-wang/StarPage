<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue';
import SiteIcon from '~/components/SiteIcon.vue';
import { useSiteApi } from '~/composables/useSiteApi';
import { activityPhase, phaseLabel, editorialDate, queryText, queryPage } from '~/utils/editorial';
import type { Activity } from '~/types';

const route = useRoute();
const router = useRouter();
const api = useSiteApi();
const { data: activities, pending, error, refresh } = await useAsyncData('public-activities', () =>
  api.get<Activity[]>('/api/public/v1/cms/activities')
);

const phases = ['', 'ongoing', 'upcoming', 'ended'];
const pageSize = 9;
const failedCovers = ref(new Set<string>());
const now = useState('activities-now', () => Date.now());
const filter = computed(() => {
  const phase = queryText(route.query, 'phase');
  return {
    q: queryText(route.query, 'q'),
    level: queryText(route.query, 'level', 80),
    phase: phases.includes(phase) ? phase : '',
    page: queryPage(route.query),
  };
});
const search = ref(filter.value.q);
const hasFilters = computed(() => Boolean(filter.value.q || filter.value.level || filter.value.phase));
const levels = computed(() => [...new Set((activities.value || []).map(item => item.level).filter(Boolean))]);
const filtered = computed(() => {
  const { q, level, phase } = filter.value;
  const keyword = q.toLowerCase();
  return (activities.value || []).filter(item => {
    if (level && item.level !== level) return false;
    if (phase && activityPhase(item, now.value) !== phase) return false;
    return !keyword || [item.title, item.summary, item.kind, item.location].join(' ').toLowerCase().includes(keyword);
  });
});
const pageCount = computed(() => Math.max(1, Math.ceil(filtered.value.length / pageSize)));
const page = computed(() => Math.min(filter.value.page, pageCount.value));
const visible = computed(() => {
  const start = (page.value - 1) * pageSize;
  return filtered.value.slice(start, start + pageSize).map(activity => ({
    activity,
    phase: activityPhase(activity, now.value),
    full: activity.capacity > 0 && activity.signupCount >= activity.capacity,
  }));
});

function listQuery({ q, level, phase, page }: typeof filter.value) {
  return { q: q || undefined, level: level || undefined, phase: phase || undefined, page: page > 1 ? String(page) : undefined };
}

function change(patch: Partial<typeof filter.value>) {
  return router.push({ query: listQuery({ ...filter.value, page: 1, ...patch }) });
}

function clearFilters() {
  search.value = '';
  return change({ q: '', level: '', phase: '' });
}

function correctPage() {
  if (activities.value && !pending.value && !error.value && filter.value.page !== page.value) {
    void router.replace({ query: listQuery({ ...filter.value, page: page.value }) });
  }
}

watch(() => filter.value.q, value => { search.value = value; });
watch([filter, pageCount, pending], correctPage);
let clock: number | undefined;
onMounted(() => {
  now.value = Date.now();
  correctPage();
  clock = window.setInterval(() => { now.value = Date.now(); }, 60000);
});
onBeforeUnmount(() => window.clearInterval(clock));

useSeoMeta({
  title: '活动与赛事 · 星页',
  description: '查找星页创作征集、工作坊与教育活动，了解报名方式、作品要求与赛事进展。',
});
</script>

<template>
  <div class="editorial-page activities-page">
    <header class="activities-hero">
      <div class="activities-intro">
        <h1>带上故事，<em>来参加活动</em></h1>
        <p>探索创作征集、工作坊与校园活动，查看报名时间和投稿要求。</p>
      </div>
      <div class="activities-art" aria-hidden="true" />
      <form class="activities-search" role="search" @submit.prevent="change({ q: search.trim() })">
        <label class="site-sr-only" for="activity-search">搜索活动</label>
        <input
          id="activity-search"
          v-model="search"
          type="search"
          maxlength="200"
          placeholder="名称、地点或关键词"
          @keydown.enter="$event.isComposing && $event.preventDefault()"
        />
        <button class="editorial-primary" type="submit"><SiteIcon name="search" :size="18" />搜索</button>
      </form>
    </header>

    <section aria-labelledby="activities-heading">
      <div class="editorial-toolbar activities-toolbar">
        <div class="editorial-results-heading">
          <h2 id="activities-heading">活动列表</h2>
          <span v-if="activities && !pending && !error" role="status">共 {{ filtered.length }} 个活动</span>
        </div>
        <button v-if="hasFilters" class="activity-clear" @click="clearFilters">清除筛选</button>
        <label>
          <span class="site-sr-only">活动级别</span>
          <select :value="filter.level" @change="change({ level: ($event.target as HTMLSelectElement).value })">
            <option value="">全部级别</option>
            <option v-if="filter.level && !levels.includes(filter.level)" :value="filter.level">{{ filter.level }}</option>
            <option v-for="level in levels" :key="level" :value="level">{{ level }}</option>
          </select>
        </label>
        <div class="activity-phases" role="group" aria-label="时间状态">
          <button
            v-for="phase in phases"
            :key="phase"
            :aria-pressed="filter.phase === phase"
            @click="change({ phase })"
          >
            {{ phase ? phaseLabel(phase) : '全部时间' }}
          </button>
        </div>
      </div>

      <div v-if="pending" class="editorial-card-grid" role="status" aria-label="正在读取活动">
        <div v-for="i in 3" :key="i" class="public-work-skeleton" aria-hidden="true" />
      </div>
      <div v-else-if="error" class="site-error" role="alert">
        <strong>活动读取失败</strong>
        <p>{{ error.message }}</p>
        <button @click="refresh()">重新加载</button>
      </div>
      <div v-else-if="visible.length" class="editorial-card-grid">
        <NuxtLink
          v-for="{ activity, phase, full } in visible"
          :key="activity.id"
          :to="{ path: `/activities/${encodeURIComponent(activity.id)}`, query: listQuery(filter) }"
          class="editorial-card activity-card"
        >
          <img
            v-if="activity.coverUrl && !failedCovers.has(activity.coverUrl)"
            :key="activity.coverUrl"
            v-media-src="activity.coverUrl"
            alt=""
            loading="lazy"
            @error="failedCovers.add(activity.coverUrl)"
          />
          <div v-else class="editorial-card-placeholder" aria-hidden="true">
            <SiteIcon name="calendar" :size="44" />
          </div>
          <div class="editorial-card-copy">
            <div class="editorial-kicker">
              <span class="event-phase" :class="phase">{{ phaseLabel(phase) }}</span>
              <span v-if="activity.level || activity.kind">{{ [activity.level, activity.kind].filter(Boolean).join(' · ') }}</span>
            </div>
            <h3>{{ activity.title }}</h3>
            <p v-if="activity.summary">{{ activity.summary }}</p>
            <dl class="event-card-facts">
              <div>
                <dt>时间</dt>
                <dd>
                  <time :datetime="activity.startAt">{{ editorialDate(activity.startAt) }}</time> 至
                  <time :datetime="activity.endAt">{{ editorialDate(activity.endAt) }}</time>
                </dd>
              </div>
              <div><dt>地点</dt><dd>{{ activity.location || '待主办方公布' }}</dd></div>
              <div>
                <dt>名额</dt>
                <dd>
                  {{ activity.capacity > 0 ? `已占用 ${activity.signupCount} / ${activity.capacity} 个` : '不限人数' }}
                  <strong v-if="full && (phase === 'upcoming' || phase === 'ongoing')">可候补</strong>
                </dd>
              </div>
            </dl>
            <div class="editorial-read">
              <span v-if="activity.allowSubmissions && phase === 'ongoing'">可投稿</span>
              查看规则与详情 <SiteIcon name="arrow-right" :size="18" />
            </div>
          </div>
        </NuxtLink>
      </div>
      <div v-else class="site-empty" role="status">
        <SiteIcon :name="hasFilters ? 'search' : 'calendar'" :size="30" />
        <h3>{{ hasFilters ? '没有匹配的活动' : '暂无公开活动' }}</h3>
        <p v-if="hasFilters">可以调整关键词、活动级别或时间状态。</p>
        <button v-if="hasFilters" class="editorial-primary" @click="clearFilters">查看全部活动</button>
        <button v-else @click="refresh()">刷新活动列表</button>
      </div>

      <nav v-if="!error && !pending && pageCount > 1" class="discover-pagination" aria-label="活动分页">
        <button :disabled="page <= 1" @click="change({ page: page - 1 })">上一页</button>
        <span>{{ page }} / {{ pageCount }}</span>
        <button :disabled="page >= pageCount" @click="change({ page: page + 1 })">下一页</button>
      </nav>
    </section>
  </div>
</template>

<style src="../../assets/css/editorial-refresh.css"></style>

<style scoped>
.event-card-facts { display: grid; margin: 0; }
.event-card-facts > div { display: flex; gap: 10px; }
.event-card-facts dt { flex: 0 0 30px; color: var(--public-muted); }
.event-card-facts dd { margin: 0; line-height: 1.8; }

.activities-page {
  width: min(var(--public-max), calc(100% - 2 * var(--public-gutter)));
  overflow-wrap: anywhere;
}

.activities-page :is(button, input, select) {
  min-height: 44px;
  border-radius: var(--sp-field-radius);
}

.activities-page button:enabled:hover { border-color: var(--public-violet); }
.activities-page .editorial-primary:hover { background: var(--sp-accent-active); }

.activities-hero {
  display: grid;
  grid-template-columns: minmax(0, 1fr) 38%;
  align-items: end;
  gap: 24px clamp(28px, 5vw, 72px);
  margin-bottom: clamp(24px, 3vw, 40px);
}

.activities-intro h1 {
  margin: 0;
  font-size: clamp(30px, 3.5vw, 46px);
  line-height: 1.4;
  text-wrap: balance;
}

.activities-intro em {
  color: var(--public-violet);
  font-style: normal;
  box-shadow: inset 0 -.2em var(--sp-sun);
  white-space: nowrap;
}

.activities-intro p {
  max-width: 30em;
  margin: 14px 0 0;
  color: var(--public-muted);
  font-size: 16px;
  line-height: 1.85;
}

.activities-art {
  grid-area: 1 / 2 / 3 / 3;
  align-self: center;
  width: 100%;
  aspect-ratio: 3 / 2;
  border-radius: 20px;
  background: var(--public-sky) url("@starpage/ui/art/festival.webp") center / cover no-repeat;
}

.activities-search {
  display: flex;
  align-self: start;
  gap: 10px;
  max-width: 560px;
}

.activities-search input {
  flex: 1;
  min-width: 0;
  padding: 10px 16px;
  background: var(--public-surface);
  color: var(--public-ink);
  border: 1px solid var(--public-line-strong);
  font-size: 16px;
}

.activities-toolbar {
  gap: 12px;
  align-items: center;
  padding: 18px 0;
  border-bottom: 0;
}

.editorial-results-heading { margin: 0 auto 0 0; gap: 10px; }
.editorial-results-heading h2 { font-size: 22px; }
.activity-phases { display: flex; gap: 4px; }

.activity-phases button, .activities-toolbar .activity-clear {
  padding-inline: 12px;
  border-color: transparent;
  background: transparent;
  color: var(--public-muted);
}

.activity-phases button[aria-pressed="true"] {
  background: var(--public-violet-soft);
  border-color: transparent;
  color: var(--sp-accent-active);
  font-weight: 700;
}

.activities-toolbar select {
  width: 126px;
  max-width: 32vw;
  padding: 8px 10px;
  text-overflow: ellipsis;
  font-size: 14px;
}

.activities-toolbar .activity-clear { color: var(--public-violet); padding-inline: 4px; }

.activity-card { background: var(--public-surface); }
.activity-card:is(:hover, :focus-visible) { border-color: var(--public-line-strong); box-shadow: var(--sp-shadow); }
.activity-card > img, .editorial-card-placeholder { aspect-ratio: 16 / 9; background-color: var(--public-sky); }
.editorial-card-copy { gap: 10px; padding: clamp(18px, 1.8vw, 24px); }
.editorial-kicker { gap: 8px 12px; font-size: 13px; }
.event-phase { align-items: center; gap: 6px; border-radius: 9px; font-weight: 700; }
.event-phase::before { content: ""; width: 6px; height: 6px; border-radius: 50%; background: currentColor; }
.event-phase.ongoing { color: var(--public-forest); background: var(--public-forest-soft); }
.event-phase.upcoming { color: var(--public-gold); background: var(--public-gold-soft); }
.event-phase:is(.ended, .unknown) { color: var(--public-muted); background: var(--sp-canvas); }
.event-card-facts { margin-top: auto; padding-top: 8px; gap: 5px; font-size: 14px; }
.event-card-facts > div { align-items: baseline; }
.event-card-facts time { white-space: nowrap; }
.event-card-facts strong { margin-left: 6px; color: var(--public-coral); }
.editorial-read { margin-top: 6px; border-top: 1px solid var(--public-line); color: var(--public-violet); font-weight: 700; }
.editorial-read span { margin-right: auto; color: var(--public-coral); font-size: 13px; }

@media (min-width: 721px) {
  .activity-card:only-child {
    grid-column: 1 / -1;
    display: grid;
    grid-template-columns: 38% minmax(0, 1fr);
    align-items: center;
  }
  .activity-card:only-child > :first-child { width: 100%; height: 100%; object-fit: cover; }
}

@media (max-width: 900px) {
  .activity-phases { flex-basis: 100%; }
  .activity-phases button { flex: 1; padding-inline: 2px; }
  .activities-toolbar { gap: 10px 8px; }
  .editorial-results-heading h2 { font-size: 19px; }
  .activities-toolbar select { width: 104px; }
}

@media (max-width: 720px) {
  .activities-hero { grid-template-columns: minmax(0, 1fr); gap: 16px; margin-bottom: 18px; }
  .activities-intro p { margin-top: 8px; font-size: 14px; }
  .activities-intro h1 { font-size: clamp(26px, 8vw, 34px); }
  .activities-art { grid-area: auto; max-height: 245px; border-radius: var(--sp-panel-radius); }
  .activities-search { max-width: none; }
  .activities-search input { padding-inline: 10px; }
  .activities-search button { padding-inline: 12px; }
  .activities-toolbar { padding-block: 12px; }
}
</style>
