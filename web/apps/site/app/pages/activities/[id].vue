<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, reactive, ref, watch } from 'vue';
import SiteIcon from '~/components/SiteIcon.vue';
import SiteDialog from '~/components/SiteDialog.vue';
import ContentShare from '~/components/ContentShare.vue';
import { useSiteApi, useSiteAuth } from '~/composables/useSiteApi';
import { useActivityParticipation } from '~/composables/useActivityParticipation';
import { activityPhase, phaseLabel, editorialDate, queryPage, queryText } from '~/utils/editorial';
import { studioLink } from '~/utils/public-navigation';
import type { Activity, ActivitySignup } from '~/types';

definePageMeta({ key: route => String(route.params.id) });

const route = useRoute();
const api = useSiteApi();
const auth = useSiteAuth();
const id = computed(() => String(route.params.id));
const { data: activity, pending, error, refresh } = await useAsyncData(
  () => `activity:${id.value}`,
  () => api.get<Activity>(`/api/public/v1/cms/activities/${encodeURIComponent(id.value)}`)
);
const listLink = computed(() => {
  const page = queryPage(route.query);
  return {
    path: '/activities',
    query: {
      q: queryText(route.query, 'q') || undefined,
      level: queryText(route.query, 'level', 80) || undefined,
      phase: queryText(route.query, 'phase') || undefined,
      page: page > 1 ? String(page) : undefined,
    },
  };
});
const worksLink = studioLink(String(useRuntimeConfig().public.studioBase), '/works');
const now = useState('activity-detail-now', () => Date.now());
const shareOpen = ref(false);
const failedCovers = ref(new Set<string>());
const posterUrl = computed(() => {
  const url = activity.value?.coverUrl;
  return url && !failedCovers.value.has(url) ? url : '';
});
const phase = computed(() => activity.value ? activityPhase(activity.value, now.value) : 'unknown');
const participation = reactive(useActivityParticipation({
  id: () => id.value,
  activity: () => error.value ? null : activity.value,
  now: () => now.value,
}));
const signup = computed(() => participation.signup);
const submission = computed(() => participation.competition?.submission);
const reviewLabels: Record<ActivitySignup['status'], string> = {
  pending: '待审核', approved: '已通过', waitlisted: '候补中', rejected: '未通过',
};
const workTypes: Record<string, string> = {
  book: '故事', video: '视频', card: '卡牌', image: '图片', audio: '音频',
};
const signupAction = computed(() => {
  if (participation.signupNeedsCheck) return '核对报名结果';
  if (signup.value) return '查看报名：' + reviewLabels[signup.value.status];
  if (!participation.canSignup) return '报名已结束';
  return participation.full ? '提交候补报名' : '在线报名';
});
const submissionAction = computed(() => {
  if (participation.submissionNeedsCheck) return '核对投稿结果';
  if (submission.value) return participation.canSubmit ? '查看 / 更新投稿' : '查看投稿';
  if (phase.value === 'upcoming') return '投稿尚未开始';
  if (phase.value === 'ended') return '投稿已截止';
  return '提交参赛作品';
});
const signupDisabled = computed(() =>
  participation.signupLoading || participation.signupSubmitting ||
  (!participation.canSignup && !signup.value && !participation.signupNeedsCheck)
);
const submissionDisabled = computed(() =>
  participation.submissionSubmitting ||
  (!participation.canSubmit && !submission.value && !participation.submissionNeedsCheck)
);

const signupFeedback = ref<HTMLElement>();
const submissionFeedback = ref<HTMLElement>();
watch(() => participation.signupError || participation.signupMessage, message => {
  if (message && participation.signupOpen) signupFeedback.value?.focus();
}, { flush: 'post' });
watch(() => participation.competitionError || participation.submissionMessage, message => {
  if (message && participation.submissionOpen) submissionFeedback.value?.focus();
}, { flush: 'post' });

let clock: number | undefined;
onMounted(async () => {
  now.value = Date.now();
  clock = window.setInterval(() => { now.value = Date.now(); }, 30000);
  await auth.load();
  if (!participation.signupLoading && !participation.signupLoaded) void participation.loadSignup();
  if (!participation.competitionLoading && !participation.competitionLoaded) void participation.loadCompetition();
});
onBeforeUnmount(() => window.clearInterval(clock));

useSeoMeta({
  title: computed(() => `${activity.value?.title || '活动'} · 星页`),
  description: computed(() => activity.value?.summary || ''),
  ogImage: computed(() => activity.value?.coverUrl || ''),
});
</script>

<template>
  <div class="editorial-page event-detail">
    <div v-if="pending" class="site-empty" role="status">正在读取活动…</div>
    <div v-else-if="error || !activity" class="site-empty editorial-load-error" role="alert">
      <h1>活动暂时无法打开</h1>
      <p>{{ error?.message || '活动可能已下线，请返回列表查看其他活动。' }}</p>
      <div class="editorial-actions">
        <button @click="refresh()">重试</button>
        <NuxtLink :to="listLink">返回活动列表</NuxtLink>
      </div>
    </div>

    <template v-else>
      <div class="event-navigation">
        <NuxtLink class="editorial-back" :to="listLink">
          <SiteIcon name="arrow-left" :size="18" />返回活动列表
        </NuxtLink>
        <button @click="shareOpen = true"><SiteIcon name="share" :size="18" />分享活动</button>
      </div>

      <header class="event-detail-head">
        <div class="event-summary">
          <div class="editorial-kicker">
            <span class="event-phase" :class="phase">{{ phaseLabel(phase) }}</span>
            <span v-if="activity.level || activity.kind">{{ [activity.level, activity.kind].filter(Boolean).join(' · ') }}</span>
          </div>
          <h1>{{ activity.title }}</h1>
          <p v-if="activity.summary">{{ activity.summary }}</p>
        </div>
        <div class="event-poster" :class="{ 'event-cover-placeholder': !posterUrl }" aria-hidden="true">
          <img
            v-if="posterUrl"
            :key="posterUrl"
            v-media-src="posterUrl"
            alt=""
            @error="failedCovers.add(posterUrl)"
          />
        </div>
        <div class="event-options">
          <dl class="event-main-facts">
            <div>
              <dt><SiteIcon name="calendar" :size="17" />活动时间</dt>
              <dd>
                <time :datetime="activity.startAt">{{ editorialDate(activity.startAt, true) }}</time> 至
                <time :datetime="activity.endAt">{{ editorialDate(activity.endAt, true) }}</time>
              </dd>
            </div>
            <div>
              <dt><SiteIcon name="flag" :size="17" />地点</dt>
              <dd>{{ activity.location || '待主办方公布' }}</dd>
            </div>
            <div>
              <dt><SiteIcon name="users" :size="17" />报名名额</dt>
              <dd>
                {{ activity.capacity > 0 ? `已占用 ${activity.signupCount} / ${activity.capacity} 个` : '不限人数' }}
                <strong v-if="participation.full && participation.canSignup && !signup">名额已满，新增报名进入候补</strong>
              </dd>
            </div>
          </dl>
          <div class="editorial-actions event-entries">
            <button
              class="editorial-primary"
              :disabled="signupDisabled"
              aria-haspopup="dialog"
              @click="participation.openSignup()"
            >
              <SiteIcon :name="signup ? 'user' : 'edit'" :size="18" />{{ signupAction }}
            </button>
            <button
              v-if="activity.allowSubmissions"
              :disabled="submissionDisabled"
              aria-haspopup="dialog"
              @click="participation.openSubmission()"
            >
              <SiteIcon name="send" :size="18" />{{ submissionAction }}
            </button>
          </div>
          <p v-if="activity.allowSubmissions && participation.canSignup" class="site-help">
            {{ phase === 'upcoming' ? '现在可提前报名，活动开始后可提交作品。' : '报名和投稿分别提交，可独立查询审核状态。' }}
          </p>
        </div>
      </header>

      <div v-if="auth.loadError.value" class="site-error" role="alert">
        账号状态读取失败。
        <button :disabled="auth.loading.value" @click="auth.load()">重试登录状态</button>
      </div>

      <div class="event-content-layout">
        <div class="event-body">
          <section class="event-section">
            <h2>活动介绍与规则</h2>
            <p class="event-description">{{ activity.content || '主办方暂未补充详细说明，请联系主办方确认参与要求。' }}</p>
          </section>

          <section v-if="activity.allowSubmissions" class="event-section">
            <div class="editorial-results-heading">
              <h2>投稿与评审</h2>
              <button
                :disabled="participation.competitionLoading || participation.submissionSubmitting"
                @click="participation.loadCompetition()"
              >
                {{ participation.competitionLoading ? '刷新中…' : '刷新结果' }}
              </button>
            </div>
            <p class="site-help">
              作品提交时间
              <time :datetime="activity.startAt">{{ editorialDate(activity.startAt, true) }}</time> 至
              <time :datetime="activity.endAt">{{ editorialDate(activity.endAt, true) }}</time>
            </p>
            <h3>评审标准</h3>
            <p class="event-description">{{ activity.judgingCriteria || '评审标准暂未公布，请以主办方后续说明为准。' }}</p>
            <div v-if="participation.competitionError && !participation.submissionOpen" class="site-error" role="alert">
              {{ participation.competitionError }}
              <button :disabled="participation.competitionLoading" @click="participation.loadCompetition()">重新读取参赛记录</button>
            </div>

            <section v-if="submission" class="event-my-submission">
              <div class="event-record-heading">
                <h3>我的投稿</h3>
                <span class="event-status" :class="submission.status">{{ reviewLabels[submission.status] }}</span>
              </div>
              <strong>{{ submission.title }}</strong>
              <p>{{ submission.note || '未填写创作说明' }}</p>
              <div v-if="submission.reviewNote" class="event-review-note">
                <h4>我的参赛审核意见</h4>
                <p>{{ submission.reviewNote }}</p>
              </div>
              <strong>{{ submission.judgeCount > 0 ? `${submission.averageScore} 分 · ${submission.judgeCount} 位评委` : '尚未评分' }}</strong>
              <ul v-if="submission.scores?.length">
                <li v-for="score in submission.scores" :key="score.judgeId">
                  {{ score.judgeName }}：{{ score.score }} 分{{ score.comment ? ' · ' + score.comment : '' }}
                </li>
              </ul>
              <button :disabled="submissionDisabled" @click="participation.openSubmission()">查看投稿详情</button>
            </section>

            <h3 v-if="participation.competitionLoaded || participation.competitionLoading" id="event-ranking">公开排行榜</h3>
            <p v-if="participation.competitionLoading && !participation.competitionLoaded" role="status">正在加载排行榜…</p>
            <div v-else-if="participation.competition?.leaderboard.length" class="event-leaderboard">
              <table aria-labelledby="event-ranking">
                <thead>
                  <tr><th scope="col">排名</th><th scope="col">作品</th><th scope="col">作者</th><th scope="col">平均分</th></tr>
                </thead>
                <tbody>
                  <tr v-for="entry in participation.competition.leaderboard" :key="entry.submissionId">
                    <td>{{ entry.rank }}</td>
                    <td>
                      <NuxtLink :to="`/read/${encodeURIComponent(entry.publicationId)}`">{{ entry.title }} →</NuxtLink>
                    </td>
                    <td>{{ entry.userName }}</td>
                    <td><strong>{{ entry.averageScore }} 分</strong><small>{{ entry.judgeCount }} 位评委</small></td>
                  </tr>
                </tbody>
              </table>
            </div>
            <p v-else-if="participation.competitionLoaded && !participation.competitionError" class="site-help">
              还没有已通过审核且完成评分的公开作品。
            </p>
          </section>
        </div>

        <aside>
          <section class="event-section event-account">
            <div class="event-record-heading">
              <h2>我的报名</h2>
              <span v-if="signup" class="event-status" :class="signup.status">{{ reviewLabels[signup.status] }}</span>
            </div>
            <p v-if="auth.loading.value || participation.signupLoading" role="status">正在读取报名记录…</p>
            <p v-else-if="auth.loadError.value" class="site-help">请先重试登录状态。</p>
            <p v-else-if="!auth.user.value" class="site-help">
              {{ participation.canSignup ? '登录后可提交报名并查询审核状态。' : '登录后可查询已有报名记录。' }}
            </p>
            <div v-else-if="participation.signupError && !participation.signupOpen" class="site-error" role="alert">
              {{ participation.signupError }}
              <button @click="participation.loadSignup()">重新查询</button>
            </div>
            <template v-else-if="signup">
              <strong>{{ signup.name }}</strong>
              <p class="site-help">{{ editorialDate(signup.createdAt, true) }} 提交</p>
              <p v-if="signup.note">{{ signup.note }}</p>
              <p v-if="signup.reviewNote"><strong>审核意见</strong> {{ signup.reviewNote }}</p>
            </template>
            <p v-else-if="participation.signupLoaded" class="site-help">当前账号尚未报名。</p>
            <button
              v-if="participation.canSignup || signup"
              :disabled="signupDisabled"
              @click="participation.openSignup()"
            >
              {{ signup ? '查看报名资料' : '填写报名表' }}
            </button>
            <button v-else-if="!auth.user.value && !auth.loading.value" @click="participation.openSignup()">登录查询报名</button>
          </section>
          <section class="event-section event-studio">
            <h3>准备自己的作品</h3>
            <p v-if="activity.allowSubmissions && participation.canSignup">作品通过公开发布审核后，就能在投稿时选择。</p>
            <a :href="worksLink">进入我的作品 <SiteIcon name="arrow-right" :size="17" /></a>
          </section>
        </aside>
      </div>
    </template>

    <SiteDialog
      :open="participation.signupOpen"
      title="活动报名"
      :busy="participation.signupSubmitting"
      wide
      @close="participation.signupOpen = false"
    >
      <div class="editorial-dialog event-dialog">
        <h3>{{ activity?.title }}</h3>
        <div v-if="participation.signupMessage || participation.signupError" ref="signupFeedback" tabindex="-1">
          <p v-if="participation.signupMessage" class="event-receipt" role="status">{{ participation.signupMessage }}</p>
          <div v-if="participation.signupError" class="site-error" role="alert">{{ participation.signupError }}</div>
        </div>
        <template v-if="signup">
          <span class="event-status" :class="signup.status">{{ reviewLabels[signup.status] }}</span>
          <dl class="event-main-facts">
            <div><dt>报名人</dt><dd>{{ signup.name }}</dd></div>
            <div><dt>联系电话</dt><dd>{{ signup.phone }}</dd></div>
            <div><dt>学校 / 机构</dt><dd>{{ signup.school || '未填写' }}</dd></div>
            <div v-if="signup.contact"><dt>联系备注</dt><dd>{{ signup.contact }}</dd></div>
            <div v-if="signup.note"><dt>补充说明</dt><dd>{{ signup.note }}</dd></div>
            <div><dt>提交时间</dt><dd>{{ editorialDate(signup.createdAt, true) }}</dd></div>
            <div v-if="signup.reviewNote"><dt>审核意见</dt><dd>{{ signup.reviewNote }}</dd></div>
          </dl>
          <p class="site-help">同一账号重复报名会返回原记录。如需修改资料，请通过帮助与反馈联系主办方。</p>
        </template>
        <form v-else-if="participation.signupLoaded" @submit.prevent="participation.submitSignup()">
          <fieldset
            :disabled="participation.signupSubmitting || participation.signupNeedsCheck || participation.signupLoading || !participation.canSignup"
          >
            <div class="event-form-grid">
              <label>报名人姓名<input v-model="participation.form.name" maxlength="30" autocomplete="name" required /></label>
              <label>
                联系电话
                <input
                  v-model="participation.form.phone"
                  type="tel"
                  inputmode="tel"
                  maxlength="11"
                  autocomplete="tel"
                  placeholder="11 位手机号"
                  required
                />
              </label>
              <label>学校 / 机构（选填）<input v-model="participation.form.school" maxlength="80" autocomplete="organization" /></label>
              <label>联系备注（选填）<input v-model="participation.form.contact" maxlength="80" /></label>
            </div>
            <label>
              <span class="event-note-label">补充说明（选填）<small aria-hidden="true">{{ participation.form.note.length }} / 300</small></span>
              <textarea v-model="participation.form.note" rows="3" maxlength="300" />
            </label>
            <p v-if="!participation.canSignup" class="site-help">报名已结束</p>
            <p v-else-if="participation.full" class="event-caution">当前名额已满，新报名将进入候补。</p>
            <p v-else class="site-help">提交后请等待主办方审核，报名状态可在本页查看。</p>
            <button class="editorial-primary" type="submit">
              {{ participation.signupSubmitting ? '提交中…' : '提交报名' }}
            </button>
          </fieldset>
        </form>
        <button
          :disabled="participation.signupLoading || participation.signupSubmitting"
          @click="participation.loadSignup()"
        >
          {{ participation.signupLoading ? '查询中…' : '查询最新报名状态' }}
        </button>
      </div>
    </SiteDialog>

    <SiteDialog
      :open="participation.submissionOpen"
      title="参赛作品"
      :busy="participation.submissionSubmitting"
      wide
      @close="participation.submissionOpen = false"
    >
      <div class="editorial-dialog event-dialog">
        <h3>{{ activity?.title }}</h3>
        <div v-if="participation.competitionError || participation.submissionMessage" ref="submissionFeedback" tabindex="-1">
          <div v-if="participation.competitionError" class="site-error" role="alert">{{ participation.competitionError }}</div>
          <p v-else class="event-receipt" role="status">{{ participation.submissionMessage }}</p>
        </div>
        <p v-if="!participation.canSubmit" class="site-help">当前不在投稿时间内，可以查看已有记录。</p>

        <div v-if="participation.submissionNeedsCheck" class="event-reconcile">
          <button :disabled="participation.competitionLoading" @click="participation.loadCompetition()">
            {{ participation.competitionLoading ? '查询中…' : '查询服务器参赛记录' }}
          </button>
          <template v-if="participation.submissionChecked">
            <template v-if="submission">
              <p>当前作品：{{ submission.title }}，状态：{{ reviewLabels[submission.status] }}</p>
              <blockquote>{{ submission.note || '未填写创作说明' }}</blockquote>
              <p v-if="submission.judgeCount">已有 {{ submission.judgeCount }} 位评委评分，平均 {{ submission.averageScore }} 分。</p>
            </template>
            <p v-else>尚未收到投稿</p>
            <div class="editorial-actions">
              <button @click="participation.resolveSubmission(true)">采用服务器记录</button>
              <button @click="participation.resolveSubmission(false)">已核对，保留本地输入</button>
            </div>
          </template>
        </div>
        <template v-else-if="!participation.competitionLoaded">
          <p v-if="participation.competitionLoading" role="status">正在读取参赛记录…</p>
          <button v-else @click="participation.openSubmission()">重新读取参赛状态</button>
        </template>
        <dl v-else-if="submission" class="event-main-facts">
          <div><dt>当前投稿</dt><dd>{{ submission.title }}</dd></div>
          <div><dt>审核状态</dt><dd class="event-status" :class="submission.status">{{ reviewLabels[submission.status] }}</dd></div>
          <div v-if="submission.reviewNote"><dt>审核意见</dt><dd>{{ submission.reviewNote }}</dd></div>
          <div v-if="!participation.canSubmit"><dt>创作说明</dt><dd>{{ submission.note || '未填写创作说明' }}</dd></div>
        </dl>

        <form
          v-if="participation.competitionLoaded && (participation.canSubmit || participation.submissionNeedsCheck)"
          @submit.prevent="participation.submitWork()"
        >
          <fieldset
            :disabled="participation.submissionSubmitting || participation.submissionNeedsCheck || participation.competitionLoading || !participation.canSubmit"
          >
            <div class="event-work-search">
              <label>
                搜索本人已发布作品
                <input
                  v-model="participation.workQuery"
                  type="search"
                  maxlength="200"
                  placeholder="作品标题"
                  @keydown.enter.prevent="!$event.isComposing && participation.searchWorks()"
                />
              </label>
              <button type="button" :disabled="participation.worksLoading" @click="participation.searchWorks()">搜索</button>
            </div>
            <div v-if="participation.worksError" class="site-error" role="alert">
              {{ participation.worksError }}
              <button type="button" @click="participation.loadWorks()">重试作品</button>
            </div>
            <p v-else-if="participation.worksLoading" role="status">正在读取作品…</p>
            <div v-else-if="participation.works.length" class="event-work-picker" role="group" aria-label="选择参赛作品">
              <button
                v-for="work in participation.works"
                :key="work.id"
                type="button"
                :aria-pressed="participation.selectedWorkID === work.id"
                @click="participation.chooseWork(work)"
              >
                <img
                  v-if="work.coverUrl && !failedCovers.has(work.coverUrl)"
                  :key="work.coverUrl"
                  v-media-src="work.coverUrl"
                  alt=""
                  @error="failedCovers.add(work.coverUrl)"
                />
                <SiteIcon v-else name="book" :size="22" />
                <span>{{ work.title }}<small>{{ workTypes[work.type] || '作品' }}</small></span>
                <SiteIcon v-if="participation.selectedWorkID === work.id" name="check" :size="18" />
              </button>
            </div>
            <p v-else class="site-help" role="status">
              没有匹配的已发布作品，可以调整搜索条件，或先到创作台发布作品。
              <a :href="worksLink">进入我的作品 →</a>
            </p>
            <nav v-if="participation.workPages > 1" class="editorial-actions event-work-pages" aria-label="参赛作品分页">
              <button
                type="button"
                :disabled="participation.workPage <= 1 || participation.worksLoading"
                @click="participation.changeWorkPage(participation.workPage - 1)"
              >
                上一页
              </button>
              <span>{{ participation.workPage }} / {{ participation.workPages }}</span>
              <button
                type="button"
                :disabled="participation.workPage >= participation.workPages || participation.worksLoading"
                @click="participation.changeWorkPage(participation.workPage + 1)"
              >
                下一页
              </button>
            </nav>
            <p v-if="participation.selectedWorkID" class="event-selected-work" role="status">
              已选择：{{ participation.selectedTitle || participation.selectedWorkID }}
            </p>
            <label>
              <span class="event-note-label">创作说明（选填，最多 300 字）<small aria-hidden="true">{{ participation.submissionNote.length }} / 300</small></span>
              <textarea v-model="participation.submissionNote" rows="3" maxlength="300" />
            </label>
            <label v-if="submission" class="editorial-check">
              <input v-model="participation.confirmReplace" type="checkbox" />
              <span>我已核对现有投稿。更换作品或修改说明会清除原评审记录，重新进入审核；相同内容保留已有结果。</span>
            </label>
            <button class="editorial-primary" type="submit">
              {{ participation.submissionSubmitting ? '提交中…' : '确认提交作品' }}
            </button>
          </fieldset>
        </form>
      </div>
    </SiteDialog>

    <ContentShare
      :open="shareOpen"
      :title="activity?.title || '星页活动'"
      :summary="activity?.summary"
      :path="`/activities/${encodeURIComponent(id)}`"
      @close="shareOpen = false"
    />
  </div>
</template>

<style src="../../assets/css/editorial-refresh.css"></style>

<style scoped>
.event-status { display: inline-flex; width: fit-content; color: #634584; background: #f0e8fa; }
.event-detail-head { display: grid; align-items: center; }
.event-summary > p { font-size: 16px; line-height: 1.9; color: var(--public-muted); }
.event-cover-placeholder { width: 100%; border-radius: 18px; }
.event-main-facts { display: grid; font-size: 14px; }
.event-main-facts > div { display: flex; align-items: baseline; }
.event-main-facts dt { flex: 0 0 86px; color: var(--public-muted); }
.event-main-facts dd { margin: 0; line-height: 1.8; overflow-wrap: anywhere; }
.event-content-layout { display: grid; grid-template-columns: minmax(0, 1fr) 300px; align-items: start; }
.event-content-layout main, .event-content-layout aside { display: grid; min-width: 0; gap: 24px; }
.event-section { min-width: 0; border: 1px solid var(--public-line); border-radius: 16px; }
.event-section h3 { line-height: 1.7; }
.event-section p { font-size: 14px; line-height: 1.9; }
.event-section a { color: var(--public-violet); font-size: 14px; }
.event-section .event-description { white-space: pre-wrap; overflow-wrap: anywhere; font-size: 16px; line-height: 2; }
.event-my-submission p { white-space: pre-wrap; }
.event-my-submission ul { padding-left: 20px; font-size: 14px; line-height: 1.8; }
.event-leaderboard { overflow-x: auto; }
.event-leaderboard table { width: 100%; border-collapse: collapse; font-size: 14px; }
.event-leaderboard :is(th,td) { padding: 16px 12px; border-bottom: 1px solid var(--public-line); text-align: left; vertical-align: top; }
.event-leaderboard small { display: block; color: var(--public-muted); font-size: 12px; margin-top: 6px; }
.event-form-grid { display: grid; grid-template-columns: repeat(2, minmax(0,1fr)); }
.event-work-search { display: flex; align-items: flex-end; gap: 12px; }
.event-work-search label { flex: 1; min-width: 0; }
.event-work-picker { display: grid; grid-template-columns: repeat(2,minmax(0,1fr)); }
.event-work-picker button { text-align: left; min-width: 0; }
.event-work-picker img { object-fit: cover; border-radius: 6px; }
.event-work-picker span { flex: 1; min-width: 0; overflow-wrap: anywhere; }
.event-work-picker small { display: block; font-size: 12px; color: var(--public-muted); margin-top: 6px; }
.event-selected-work { margin: 0; }
.event-reconcile { padding: 20px; border: 1px solid var(--public-line-strong); border-radius: 12px; }
.event-reconcile blockquote { padding: 14px; background: #fff; border-radius: 8px; white-space: pre-wrap; overflow-wrap: anywhere; }
.event-review-note { margin-top: 24px; }

@media (max-width: 1050px) { .event-content-layout { grid-template-columns: minmax(0,1fr); } .event-content-layout aside { grid-template-columns: repeat(2,minmax(0,1fr)); } }

@media (max-width: 720px) { .event-content-layout aside { grid-template-columns: minmax(0,1fr); } .event-form-grid, .event-work-picker { grid-template-columns: minmax(0,1fr); } }

.event-detail {
  width: min(var(--public-max), calc(100% - 2 * var(--public-gutter)));
  padding-top: 22px;
  overflow-wrap: anywhere;
}

.event-detail button {
  min-height: 44px;
  border-radius: var(--sp-field-radius);
}

.event-detail button:enabled:hover { border-color: var(--public-violet); }
.event-detail .editorial-primary:enabled:hover { background: var(--sp-accent-active); }
.event-detail a:hover { color: var(--sp-accent-active); text-decoration: underline; text-underline-offset: 4px; }

.event-navigation, .event-record-heading, .event-note-label {
  display: flex;
  align-items: center;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: 8px;
}

.editorial-back { margin: 0; min-height: 44px; }
.event-navigation button { border-color: transparent; background: transparent; color: var(--public-violet); }
.event-detail-head {
  margin: 18px 0 32px;
  grid-template-columns: minmax(0, 1fr) 42%;
  gap: 20px clamp(24px, 4vw, 56px);
}

.event-summary { align-self: end; }
.editorial-kicker { gap: 8px 12px; font-size: 13px; }
.event-phase, .event-status { padding: 5px 10px; border-radius: 9px; font-size: 13px; font-weight: 700; }
.event-phase.ongoing, .event-status.approved, .event-receipt { color: var(--public-forest); background: var(--public-forest-soft); }
.event-phase.upcoming, .event-status.pending { color: var(--public-gold); background: var(--public-gold-soft); }
.event-phase:is(.ended, .unknown) { color: var(--public-muted); background: var(--public-surface); }
.event-status.waitlisted, .event-caution { color: var(--public-coral); background: var(--public-coral-soft); }
.event-status.rejected { color: var(--public-rose); background: var(--public-coral-soft); }
.event-summary h1 { margin: 12px 0 0; font-size: clamp(26px, 3vw, 40px); line-height: 1.45; }
.event-summary p, .event-options p { margin: 10px 0 0; }
.event-poster {
  grid-area: 1 / 2 / 3 / 3;
  width: 100%;
  max-height: 400px;
  border-radius: 18px;
  background: var(--public-sky);
  overflow: hidden;
}
.event-cover-placeholder {
  aspect-ratio: 3 / 2;
  background: var(--public-sky) url("@starpage/ui/art/festival.webp") center / cover no-repeat;
}
.event-poster img { width: 100%; max-height: inherit; aspect-ratio: auto 16 / 9; object-fit: contain; }
.event-options { align-self: start; }
.event-options .site-help { font-size: 13px; line-height: 1.9; }

.event-main-facts { margin: 0; gap: 9px; }
.event-main-facts > div { gap: 14px; }
.event-main-facts dt { display: flex; align-items: center; gap: 8px; }
.event-main-facts dd { min-width: 0; }
.event-main-facts strong { display: inline-block; margin-inline-start: 6px; color: var(--public-coral); }
.event-detail time { white-space: nowrap; }
.event-entries { margin-top: 22px; gap: 10px; }
.event-entries button { padding-inline: 20px; font-weight: 700; font-size: 15px; }
.event-entries button:not(.editorial-primary):enabled {
  color: var(--public-violet);
  border-color: currentColor;
  background: var(--public-surface);
}
.event-entries button:not(.editorial-primary):enabled:hover { background: var(--public-violet-soft); }

.event-content-layout { gap: 22px; }
.event-body, .event-content-layout aside { display: grid; gap: 20px; min-width: 0; }
.event-section { padding: clamp(20px, 2.3vw, 30px); background: var(--public-surface); }
.event-section h2 { margin: 0 0 16px; font-size: 21px; }
.event-section h3 { margin: 22px 0 8px; font-size: 17px; }
.event-section p { margin: 0; }
.editorial-results-heading { margin: 0 0 10px; gap: 10px; }
.editorial-results-heading h2, .event-record-heading :is(h2, h3), .event-studio h3 { margin: 0; }
.event-my-submission, .event-account, .event-studio { display: grid; gap: 12px; align-content: start; }
.event-my-submission {
  margin: 20px 0;
  padding: 18px 0;
  border-block: 1px solid var(--public-line);
  background: transparent;
  border-radius: 0;
}
.event-my-submission button { justify-self: start; }
.event-my-submission ul { margin: 0; }
.event-review-note { margin: 0; padding: 12px 16px; background: var(--public-cream); border-radius: var(--sp-field-radius); }
.event-review-note h4 { margin: 0 0 4px; font-size: 14px; }
.event-studio { background: var(--public-violet-soft); border-color: transparent; }
.event-studio a { display: inline-flex; align-items: center; gap: 8px; min-height: 40px; font-weight: 700; }
.event-leaderboard table { min-width: 0; table-layout: fixed; }
.event-leaderboard :is(th, td) { padding: 14px 8px; }
.event-leaderboard th { font-size: 13px; color: var(--public-muted); background: var(--sp-canvas); }
.event-leaderboard :is(th, td):first-child { width: 4em; text-align: center; }
.event-leaderboard th:nth-child(3) { width: 21%; }
.event-leaderboard :is(th, td):last-child { width: 6.5em; text-align: right; }
.event-leaderboard a { display: inline-block; padding-block: 4px; font-weight: 700; }

.event-dialog, .event-dialog fieldset, .event-form-grid { gap: 14px; }
.event-dialog { grid-template-columns: minmax(0, 1fr); padding-top: 16px; }
.event-dialog h3 { font-size: 17px; line-height: 1.55; }
.event-dialog :is(p, .site-error) { margin: 0; }
.event-dialog :is(form, fieldset, label) { min-width: 0; }
.event-dialog :is(input:not([type="checkbox"]), textarea) {
  border-radius: var(--sp-field-radius);
  padding: 8px 12px;
  font-size: 16px;
}
.event-dialog textarea { resize: vertical; }
.event-dialog dd { white-space: pre-wrap; }
.event-dialog .site-error { padding: 12px; }
.event-dialog .editorial-primary { font-weight: 700; font-size: 15px; }
.event-work-pages { justify-content: center; }
.event-work-picker { max-height: clamp(165px, 32dvh, 320px); overflow-y: auto; gap: 10px; }
.event-work-picker button { justify-content: flex-start; padding: 10px 12px; background: var(--public-surface); }
.event-work-picker button:focus-visible { outline-offset: -3px; }
.event-work-picker button[aria-pressed="true"] { border-color: var(--public-violet); background: var(--public-violet-soft); }
.event-work-picker img { width: 48px; height: 54px; }
.event-receipt, .event-caution, .event-selected-work { padding: 10px 14px; border-radius: var(--sp-field-radius); }
.event-selected-work { color: var(--sp-accent-active); background: var(--public-violet-soft); }
.event-note-label small { font-size: 12px; color: var(--public-muted); }
.event-reconcile { display: grid; gap: 12px; background: var(--public-gold-soft); }
.event-reconcile blockquote { margin: 0; }
.event-dialog a { color: var(--public-violet); }

@media (max-width: 1050px) {
  .event-detail-head { grid-template-columns: minmax(0, 1fr) 37%; }
  .event-content-layout aside { grid-template-columns: repeat(auto-fit, minmax(min(100%, 280px), 1fr)); }
}

@media (max-width: 720px) {
  .event-detail { padding-top: 10px; }
  .event-detail-head { grid-template-columns: minmax(0, 1fr); margin: 12px 0 22px; gap: 16px; }
  .event-poster { grid-area: auto; max-height: 260px; border-radius: var(--sp-panel-radius); }
  .event-main-facts > div { gap: 10px; }
  .event-main-facts dt { flex-basis: 82px; gap: 6px; }
  .event-main-facts strong { display: block; margin: 0; }
  .event-entries { display: grid; grid-template-columns: repeat(auto-fit, minmax(min(100%, 152px), 1fr)); margin-top: 16px; }
  .event-entries button { padding-inline: 6px; font-size: 14px; }
  .event-content-layout, .event-body, .event-content-layout aside { gap: 16px; }
  .event-section { padding: 18px; }
  .event-leaderboard :is(th, td) { padding: 12px 4px; }
  .event-leaderboard :is(th, td):first-child { width: 3em; }
  .event-leaderboard :is(th, td):last-child { width: 5.5em; }
  .event-dialog, .event-dialog fieldset, .event-form-grid { gap: 12px; }
  .event-dialog label { gap: 5px; }
  .event-work-pages { gap: 8px; }
  .event-work-pages button { padding-inline: 10px; }
  .event-reconcile { padding: 12px; }
}
</style>
