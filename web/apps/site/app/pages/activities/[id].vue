<script setup lang="ts">
import SiteIcon from "~/components/SiteIcon.vue";
import { requireSiteAuth, useSiteApi, useSiteAuth } from "~/composables/useSiteApi";
import type { Activity, ActivityCompetitionView, ActivitySignup, ActivitySubmission } from "~/types";

type EligibleWork = {
  id: string;
  title: string;
  coverUrl: string;
  type: string;
  status: string;
};

const route = useRoute();
const api = useSiteApi();
const toast = useSiteToast();
const auth = useSiteAuth();
const runtimeConfig = useRuntimeConfig();
const STUDIO_BASE_URL = String(runtimeConfig.public.studioBase || "http://localhost:5180").replace(/\/$/, "");
const { data: activity, error, refresh } = await useAsyncData(`activity-${route.params.id}`, () =>
  api.get<Activity>(`/api/public/v1/cms/activities/${String(route.params.id)}`),
);

const signupOpen = ref(false);
const signupSubmitting = ref(false);
const mySignup = ref<ActivitySignup | null>(null);
const form = reactive({ name: "", school: "", contact: "", phone: "", note: "" });
const signupStatusLabel: Record<string, string> = {
  pending: "待审核",
  approved: "已通过",
  rejected: "未通过",
  waitlisted: "候补",
};
const competition = ref<ActivityCompetitionView | null>(null);
const competitionLoading = ref(false);
const submissionOpen = ref(false);
const submissionSubmitting = ref(false);
const eligibleWorks = ref<EligibleWork[]>([]);
const eligibleWorksLoading = ref(false);
const selectedWorkID = ref("");
const submissionNote = ref("");
const submissionStatusLabel: Record<string, string> = { pending: "待审核", approved: "已通过", rejected: "未通过" };

async function loadMySignup() {
  if (!auth.user.value) return;
  const items = await api.get<ActivitySignup[]>("/api/v1/me/activity-signups").catch(() => []);
  mySignup.value = items.find((item) => item.activityId === String(route.params.id)) || null;
}

async function openSignup() {
  if (!await requireSiteAuth(`/activities/${String(route.params.id)}`)) return;
  if (mySignup.value) {
    toast.success(`当前报名状态：${signupStatusLabel[mySignup.value.status] || mySignup.value.status}`);
    return;
  }
  const user = auth.user.value;
  form.name = user?.nickname || "";
  form.phone = user?.phone || "";
  signupOpen.value = true;
}

async function submitSignup() {
  if (signupSubmitting.value) return;
  if (!form.name.trim() || !/^1[3-9]\d{9}$/.test(form.phone.trim())) {
    toast.error("请填写报名人姓名和有效手机号");
    return;
  }
  signupSubmitting.value = true;
  try {
    mySignup.value = await api.post<ActivitySignup>(`/api/public/v1/cms/activities/${String(route.params.id)}/signup`, form);
    signupOpen.value = false;
    toast.success(`报名已提交：${signupStatusLabel[mySignup.value.status] || mySignup.value.status}`);
    await refresh();
  } catch (error) {
    toast.error(error instanceof Error ? error.message : "报名提交失败，请稍后重试");
  } finally {
    signupSubmitting.value = false;
  }
}

async function loadCompetition() {
  competitionLoading.value = true;
  try {
    competition.value = await api.get<ActivityCompetitionView>(`/api/public/v1/cms/activities/${String(route.params.id)}/competition`).catch(() => null);
    if (competition.value?.submission) {
      selectedWorkID.value = competition.value.submission.workId;
      submissionNote.value = competition.value.submission.note || "";
    }
  } finally {
    competitionLoading.value = false;
  }
}

async function openSubmission() {
  if (!await requireSiteAuth(`/activities/${String(route.params.id)}`)) return;
  eligibleWorksLoading.value = true;
  submissionOpen.value = true;
  try {
    const result = await api.get<{ items: EligibleWork[] }>("/api/v1/works", { type: "all", status: "published", pageSize: 60 });
    eligibleWorks.value = result.items;
    if (!selectedWorkID.value) selectedWorkID.value = eligibleWorks.value[0]?.id || "";
    if (!eligibleWorks.value.length) toast.info("你还没有已发布作品，请先完成并发布一本绘本");
  } catch (error) {
    toast.error(error instanceof Error ? error.message : "加载作品失败");
  } finally {
    eligibleWorksLoading.value = false;
  }
}

async function submitCompetitionWork() {
  if (!selectedWorkID.value || submissionSubmitting.value) {
    toast.error("请选择一件已发布作品");
    return;
  }
  submissionSubmitting.value = true;
  try {
    const submission = await api.post<ActivitySubmission>(`/api/public/v1/cms/activities/${String(route.params.id)}/submissions`, {
      workId: selectedWorkID.value,
      note: submissionNote.value.trim(),
    });
    await loadCompetition();
    submissionOpen.value = false;
    toast.success(`参赛作品已提交：${submissionStatusLabel[submission.status] || submission.status}`);
  } catch (error) {
    toast.error(error instanceof Error ? error.message : "参赛作品提交失败");
  } finally {
    submissionSubmitting.value = false;
  }
}

async function copyLink() {
  if (!import.meta.client) return;
  await navigator.clipboard.writeText(window.location.href);
  toast.success("活动链接已复制");
}

useSeoMeta({
  title: computed(() => `${activity.value?.title || "活动"} · 星页 StarPage`),
  description: computed(() => activity.value?.summary || ""),
  ogImage: computed(() => activity.value?.coverUrl || ""),
});

onMounted(async () => {
  await auth.load();
  await Promise.all([loadMySignup(), loadCompetition()]);
});
</script>

<template>
  <div v-if="error" class="public-empty page-padding"><SiteIcon name="calendar" :size="28" /><strong>活动不存在</strong><NuxtLink class="public-primary-cta" to="/activities">返回活动列表</NuxtLink></div>
  <article v-else-if="activity" class="activity-detail-page">
    <header class="activity-detail-hero" :style="{ backgroundImage: `linear-gradient(90deg,rgba(22,16,35,.78),rgba(22,16,35,.18)),url(${activity.coverUrl})` }">
      <div class="activity-detail-copy">
        <div class="article-breadcrumb light"><NuxtLink to="/activities">活动</NuxtLink><SiteIcon name="chevron-right" :size="13" /><span>{{ activity.level }}</span></div>
        <span class="activity-tag">{{ activity.level }} · {{ activity.kind }}</span>
        <h1>{{ activity.title }}</h1>
        <p>{{ activity.summary }}</p>
        <div class="activity-detail-facts">
          <span><SiteIcon name="calendar" :size="16" /> {{ formatDate(activity.startAt) }} — {{ formatDate(activity.endAt) }}</span>
          <span><SiteIcon name="compass" :size="16" /> {{ activity.location }}</span>
          <span><SiteIcon name="users" :size="16" /> {{ activity.signupCount }} 人已报名</span>
        </div>
        <div class="activity-hero-actions">
          <button class="public-primary-cta light" @click="openSignup">{{ mySignup ? `报名状态：${signupStatusLabel[mySignup.status] || mySignup.status}` : "在线报名" }} <SiteIcon name="arrow-right" :size="16" /></button>
          <button v-if="activity.allowSubmissions" class="activity-competition-cta" @click="openSubmission">{{ competition?.submission ? "更新参赛作品" : "提交参赛作品" }} <SiteIcon name="flag" :size="15" /></button>
        </div>
      </div>
      <div class="activity-date-poster"><strong>{{ new Date(activity.startAt).getDate() }}</strong><span>{{ new Intl.DateTimeFormat("en",{month:"long"}).format(new Date(activity.startAt)).toUpperCase() }}</span><small>{{ new Date(activity.startAt).getFullYear() }}</small></div>
    </header>
    <div class="public-content activity-detail-body">
      <main>
        <p class="public-eyebrow">ABOUT THE EVENT</p>
        <h2>活动介绍</h2>
        <div class="activity-content-text">{{ activity.content }}</div>
        <div class="activity-detail-cards">
          <div><SiteIcon name="users" :size="20" /><strong>参与对象</strong><p>面向所有热爱故事的创作者；未成年人需在监护人同意下参与。</p></div>
          <div><SiteIcon name="book" :size="20" /><strong>作品要求</strong><p>原创、完整、未在其他公开赛事中获奖的作品。使用 AI 创作需遵守 AIGC 标识规范。</p></div>
          <div><SiteIcon name="shield" :size="20" /><strong>内容保护</strong><p>投稿作品仅用于本次活动评审与展示，版权归创作者所有。</p></div>
        </div>
        <section v-if="activity.allowSubmissions" class="activity-competition-section">
          <div class="activity-competition-head">
            <div><p class="public-eyebrow">COMPETITION</p><h2>参赛与排行榜</h2><p>{{ activity.judgingCriteria || "评审维度与权重由主办方统一执行。" }}</p></div>
            <button class="outline-link" @click="openSubmission">{{ competition?.submission ? "更新作品" : "提交作品" }}</button>
          </div>
          <div v-if="competition?.submission" class="activity-my-submission">
            <span class="activity-submission-status" :class="competition.submission.status">{{ submissionStatusLabel[competition.submission.status] }}</span>
            <div><strong>{{ competition.submission.title }}</strong><small>{{ competition.submission.judgeCount }} 位评委 · 平均 {{ competition.submission.averageScore || "—" }} 分</small></div>
            <span v-if="competition.submission.scores?.length">{{ competition.submission.scores.map((score) => `${score.judgeName} ${score.score}`).join(" · ") }}</span>
          </div>
          <div v-if="competitionLoading" class="activity-leaderboard-loading skeleton" />
          <div v-else-if="competition?.leaderboard.length" class="activity-leaderboard">
            <div class="activity-leaderboard-row head"><span>排名</span><span>作品</span><span>作者</span><span>评分</span></div>
            <div v-for="entry in competition.leaderboard" :key="entry.submissionId" class="activity-leaderboard-row">
              <strong class="activity-rank">{{ entry.rank }}</strong>
              <div class="activity-rank-work"><span :style="{ backgroundImage: `url(${entry.coverUrl})` }" /><div><strong>{{ entry.title }}</strong><small>{{ entry.judgeCount }} 位评委</small></div></div>
              <span>{{ entry.userName }}</span>
              <strong>{{ entry.averageScore }} 分</strong>
            </div>
          </div>
          <p v-else class="activity-leaderboard-empty">排行榜将在作品审核通过并完成专家评分后更新。</p>
        </section>
      </main>
      <aside>
        <div class="activity-side-card">
          <h3>报名信息</h3>
          <dl>
            <div><dt>活动时间</dt><dd>{{ formatDate(activity.startAt) }}<br />至 {{ formatDate(activity.endAt) }}</dd></div>
            <div><dt>地点</dt><dd>{{ activity.location }}</dd></div>
            <div><dt>名额</dt><dd>{{ activity.capacity }} 人（已报名 {{ activity.signupCount }}）</dd></div>
            <div><dt>参与方式</dt><dd>{{ mySignup ? `当前状态：${signupStatusLabel[mySignup.status] || mySignup.status}` : "登录后在线提交报名，名额满后自动进入候补" }}</dd></div>
          </dl>
          <button class="membership-cta featured" @click="openSignup">{{ mySignup ? "查看报名状态" : "在线报名" }}</button>
        </div>
        <div class="activity-share-card"><SiteIcon name="share" :size="19" /><p>把这个活动分享给一个朋友</p><button @click="copyLink">复制链接</button></div>
      </aside>
    </div>
  </article>

  <div v-if="signupOpen" class="report-overlay" @click.self="signupOpen = false">
    <form class="report-card signup-card" @submit.prevent="submitSignup">
      <header><span><SiteIcon name="users" :size="19" /></span><div><h3>活动报名</h3><p>{{ activity?.title }}</p></div><button type="button" @click="signupOpen = false"><SiteIcon name="close" :size="18" /></button></header>
      <div class="signup-form-grid">
        <label><span>报名人</span><input v-model="form.name" maxlength="30" /></label>
        <label><span>手机号</span><input v-model="form.phone" inputmode="tel" maxlength="11" /></label>
        <label><span>学校/机构 <small>选填</small></span><input v-model="form.school" maxlength="80" /></label>
        <label><span>联系备注 <small>选填</small></span><input v-model="form.contact" maxlength="80" /></label>
      </div>
      <label><span>备注 <small>选填</small></span><textarea v-model="form.note" rows="3" maxlength="300" placeholder="可填写年级、参与人数或需要说明的情况" /></label>
      <button class="public-primary-cta" type="submit" :disabled="signupSubmitting">{{ signupSubmitting ? "提交中…" : "提交报名" }}</button>
    </form>
  </div>

  <div v-if="submissionOpen" class="report-overlay" @click.self="submissionOpen = false">
    <form class="report-card competition-submit-card" @submit.prevent="submitCompetitionWork">
      <header><span><SiteIcon name="flag" :size="19" /></span><div><h3>提交参赛作品</h3><p>{{ activity?.title }}</p></div><button type="button" @click="submissionOpen = false"><SiteIcon name="close" :size="18" /></button></header>
      <div v-if="eligibleWorksLoading" class="activity-work-loading"><div v-for="i in 3" :key="i" class="skeleton" /></div>
      <div v-else-if="eligibleWorks.length" class="activity-work-picker">
        <label v-for="work in eligibleWorks" :key="work.id" :class="{ active: selectedWorkID === work.id }">
          <input v-model="selectedWorkID" type="radio" :value="work.id" />
          <span :style="{ backgroundImage: `url(${work.coverUrl})` }" />
          <div><strong>{{ work.title }}</strong><small>{{ work.type === "video" ? "视频" : work.type === "card" ? "卡牌" : "绘本" }} · 已发布</small></div>
        </label>
      </div>
      <div v-else class="public-empty compact"><SiteIcon name="book" :size="24" /><strong>没有可参赛的已发布作品</strong><a class="outline-link" :href="STUDIO_BASE_URL">前往工作台</a></div>
      <label><span>创作说明 <small>选填</small></span><textarea v-model="submissionNote" rows="3" maxlength="300" placeholder="介绍作品灵感、创作过程或团队分工。" /></label>
      <div class="competition-submit-note"><SiteIcon name="shield" :size="15" /><span>提交会重置此前评审记录并进入第 1 轮；评审结果由主办方统一公布。</span></div>
      <button class="public-primary-cta" type="submit" :disabled="submissionSubmitting || !selectedWorkID">{{ submissionSubmitting ? "提交中…" : "确认提交" }}</button>
    </form>
  </div>
</template>

<style scoped>
.activity-hero-actions { display: flex; align-items: center; flex-wrap: wrap; gap: 9px; }
.activity-competition-cta { display: inline-flex; align-items: center; gap: 6px; padding: 11px 15px; border: 1px solid rgba(255,255,255,.45); border-radius: 999px; color: #fff; background: rgba(255,255,255,.1); font-size: 12px; cursor: pointer; backdrop-filter: blur(8px); }
.activity-competition-cta:hover { background: rgba(255,255,255,.18); }
.activity-competition-section { margin-top: 34px; padding-top: 28px; border-top: 1px solid var(--line); }
.activity-competition-head { display: flex; align-items: end; justify-content: space-between; gap: 18px; margin-bottom: 16px; }
.activity-competition-head h2 { margin: 3px 0 6px; }
.activity-competition-head p:last-child { max-width: 660px; margin: 0; color: var(--muted); font-size: 12px; line-height: 1.7; white-space: pre-wrap; }
.activity-my-submission { display: grid; grid-template-columns: auto minmax(0, 1fr) auto; align-items: center; gap: 11px; margin-bottom: 12px; padding: 12px 14px; border: 1px solid #ddd0e9; border-radius: 10px; background: #faf6fd; }
.activity-my-submission > div { display: grid; gap: 3px; }
.activity-my-submission small, .activity-my-submission > span:last-child { color: var(--muted); font-size: 10px; }
.activity-submission-status { padding: 4px 8px; border-radius: 999px; color: #745687; background: #eee3f6; font-size: 9px; }
.activity-submission-status.approved { color: #306b4b; background: #e3f3e9; }
.activity-submission-status.rejected { color: #8f3d49; background: #fbe7ea; }
.activity-leaderboard { overflow: hidden; border: 1px solid var(--line); border-radius: 11px; background: var(--surface); }
.activity-leaderboard-row { display: grid; grid-template-columns: 52px minmax(0, 1fr) 130px 80px; align-items: center; gap: 12px; padding: 10px 14px; border-bottom: 1px solid var(--line); }
.activity-leaderboard-row:last-child { border-bottom: 0; }
.activity-leaderboard-row.head { color: var(--muted); background: #f8f5fa; font-size: 9px; letter-spacing: .05em; }
.activity-rank { color: #8b6b27; font-family: "Noto Serif SC",serif; font-size: 16px; text-align: center; }
.activity-rank-work { display: flex; align-items: center; gap: 9px; min-width: 0; }
.activity-rank-work > span { width: 52px; height: 39px; flex: 0 0 auto; border-radius: 6px; background: #eee7f3 center/cover; }
.activity-rank-work > div { display: grid; gap: 3px; min-width: 0; }
.activity-rank-work strong { overflow: hidden; font-size: 11px; text-overflow: ellipsis; white-space: nowrap; }
.activity-rank-work small { color: var(--muted); font-size: 9px; }
.activity-leaderboard-row > span { color: var(--muted); font-size: 10px; }
.activity-leaderboard-row > strong:last-child { font-family: "Noto Serif SC",serif; font-size: 13px; }
.activity-leaderboard-empty { margin: 0; padding: 18px; border: 1px dashed var(--line); border-radius: 10px; color: var(--muted); text-align: center; font-size: 11px; }
.activity-leaderboard-loading { height: 105px; border-radius: 10px; }
.competition-submit-card { width: min(680px, calc(100vw - 32px)); }
.activity-work-picker { display: grid; grid-template-columns: 1fr 1fr; gap: 8px; max-height: 320px; overflow: auto; margin: 12px 0; }
.activity-work-picker label { display: flex; align-items: center; gap: 9px; padding: 8px; border: 1px solid var(--line); border-radius: 8px; cursor: pointer; }
.activity-work-picker label.active { border-color: #8e6ba6; background: #f8f2fc; box-shadow: 0 0 0 2px rgba(142,107,166,.1); }
.activity-work-picker input { accent-color: #6f4a86; }
.activity-work-picker label > span { width: 48px; height: 36px; flex: 0 0 auto; border-radius: 5px; background: #eee7f3 center/cover; }
.activity-work-picker label > div { display: grid; gap: 3px; min-width: 0; }
.activity-work-picker strong { overflow: hidden; font-size: 11px; text-overflow: ellipsis; white-space: nowrap; }
.activity-work-picker small { color: var(--muted); font-size: 9px; }
.activity-work-loading { display: grid; gap: 7px; margin: 12px 0; }
.activity-work-loading .skeleton { height: 54px; border-radius: 8px; }
.competition-submit-note { display: flex; align-items: flex-start; gap: 7px; margin: 10px 0 14px; padding: 9px 10px; border-radius: 8px; color: #715d30; background: #fbf5e4; font-size: 10px; line-height: 1.6; }
@media (max-width: 720px) {
  .activity-competition-head { align-items: start; flex-direction: column; }
  .activity-my-submission { grid-template-columns: auto 1fr; }
  .activity-my-submission > span:last-child { grid-column: 1 / -1; }
  .activity-leaderboard-row { grid-template-columns: 40px minmax(0, 1fr) 68px; }
  .activity-leaderboard-row > span:nth-child(3) { display: none; }
  .activity-work-picker { grid-template-columns: 1fr; }
}
</style>
