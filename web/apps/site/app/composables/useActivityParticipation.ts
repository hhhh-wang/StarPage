import { computed, onBeforeUnmount, reactive, ref, watch } from 'vue';
import { ApiError, formatApiError } from '@starpage/api-client';
import { useSiteApi, useSiteAuth } from './useSiteApi';
import type { Activity, ActivityCompetitionView, ActivitySignup, ActivitySubmission } from '~/types';
type Work = { id: string; title: string; coverUrl: string; type: string };
export function useActivityParticipation(options: { id: () => string; activity: () => Activity | null | undefined; now: () => number }) {
  const api = useSiteApi(), auth = useSiteAuth();
  const signup = ref<ActivitySignup | null>(null), competition = ref<ActivityCompetitionView | null>(null);
  const signupLoading = ref(false), competitionLoading = ref(false), signupLoaded = ref(false), competitionLoaded = ref(false);
  const signupError = ref(''), competitionError = ref(''), signupMessage = ref(''), submissionMessage = ref('');
  const signupOpen = ref(false), submissionOpen = ref(false), signupSubmitting = ref(false), submissionSubmitting = ref(false);
  const signupNeedsCheck = ref(false), submissionNeedsCheck = ref(false), submissionChecked = ref(false);
  const form = reactive({ name: '', phone: '', school: '', contact: '', note: '' });
  const selectedWorkID = ref(''), submissionNote = ref(''), expectedUpdatedAt = ref(''), confirmReplace = ref(false);
  const works = ref<Work[]>([]), worksLoading = ref(false), worksError = ref(''), workTotal = ref(0), workPage = ref(1), workQuery = ref(''), workSearch = ref('');
  const selectedTitle = ref('');
  const workPages = computed(() => Math.max(1, Math.ceil(workTotal.value / 12)));
  const full = computed(() => !!options.activity() && options.activity()!.capacity > 0 && options.activity()!.signupCount >= options.activity()!.capacity);
  const canSignup = computed(() => options.activity()?.status === 'published' && Date.parse(options.activity()!.endAt) > options.now());
  const canSubmit = computed(() => canSignup.value && !!options.activity()?.allowSubmissions && Date.parse(options.activity()!.startAt) <= options.now());
  let disposed = false, version = 0, signupVersion = 0, competitionVersion = 0, worksVersion = 0;
  let drafted = false, signupPrefilled = false;
  const uncertainty = (failure: unknown) => !(failure instanceof ApiError) || failure.commitUnconfirmed || failure.status >= 500;
  const active = (current: number, id: string, user: string | undefined) => !disposed && version === current && options.id() === id && auth.user.value?.id === user;
  async function loadSignup() {
    if (!auth.user.value || signupSubmitting.value || disposed) return false;
    const current = version, request = ++signupVersion, id = options.id(), user = auth.user.value.id;
    signupLoading.value = true; signupError.value = '';
    try {
      const result = await api.get<ActivitySignup[]>('/api/v1/me/activity-signups');
      if (!active(current, id, user) || request !== signupVersion) return false;
      signup.value = result.find(item => item.activityId === id) || null; signupLoaded.value = true; signupNeedsCheck.value = false;
      if (signupOpen.value && !signupPrefilled && !signup.value) { form.name = auth.user.value?.nickname || ''; form.phone = auth.user.value?.phone || ''; signupPrefilled = true; }
      return true;
    } catch (failure) { if (active(current, id, user) && request === signupVersion) signupError.value = formatApiError(failure); return false; }
    finally { if (active(current, id, user) && request === signupVersion) signupLoading.value = false; }
  }
  async function loadCompetition() {
    if (!options.activity()?.allowSubmissions || submissionSubmitting.value || disposed) return false;
    const current = version, request = ++competitionVersion, id = options.id(), user = auth.user.value?.id;
    competitionLoading.value = true; competitionError.value = ''; submissionChecked.value = false;
    try {
      const result = await api.get<ActivityCompetitionView>(`/api/public/v1/cms/activities/${encodeURIComponent(id)}/competition`);
      if (!active(current, id, user) || request !== competitionVersion) return false;
      competition.value = result; competitionLoaded.value = true;
      if (submissionOpen.value && !drafted && !submissionNeedsCheck.value) { selectedWorkID.value = result.submission?.workId || ''; selectedTitle.value = result.submission?.title || ''; submissionNote.value = result.submission?.note || ''; expectedUpdatedAt.value = result.submission?.updatedAt || ''; drafted = true; }
      if (submissionNeedsCheck.value) submissionChecked.value = true;
      return true;
    } catch (failure) { if (active(current, id, user) && request === competitionVersion) competitionError.value = formatApiError(failure); return false; }
    finally { if (active(current, id, user) && request === competitionVersion) competitionLoading.value = false; }
  }
  async function authenticated() {
    const id = options.id();
    await auth.load();
    if (auth.loadError.value) return false;
    if (!auth.user.value) { await navigateTo({ path: '/login', query: { redirect: `/activities/${encodeURIComponent(options.id())}` } }); return false; }
    return !disposed && id === options.id();
  }
  async function openSignup() {
    if (signupSubmitting.value || !await authenticated()) return;
    signupOpen.value = true;
    if (!signupLoaded.value && !await loadSignup()) return;
    if (!signupPrefilled && !signup.value) { form.name = auth.user.value?.nickname || ''; form.phone = auth.user.value?.phone || ''; signupPrefilled = true; }
  }
  async function submitSignup() {
    if (signupSubmitting.value || signupLoading.value || signupNeedsCheck.value || !signupLoaded.value || signup.value || !canSignup.value) return;
    const snapshot = Object.fromEntries(Object.entries(form).map(([key, value]) => [key, value.trim()])) as typeof form;
    if (!snapshot.name || [...snapshot.name].length > 30 || !/^1[0-9]{10}$/.test(snapshot.phone)) { signupError.value = '请填写 1–30 字的姓名和有效的 11 位手机号。'; return; }
    if ([...snapshot.school].length > 80 || [...snapshot.contact].length > 80 || [...snapshot.note].length > 300) { signupError.value = '学校与联系备注最多 80 字，报名备注最多 300 字。'; return; }
    const current = version, id = options.id(), user = auth.user.value?.id;
    signupSubmitting.value = true; signupError.value = ''; signupMessage.value = ''; signupVersion++;
    try {
      const result = await api.post<ActivitySignup>(`/api/public/v1/cms/activities/${encodeURIComponent(id)}/signup`, snapshot);
      if (!active(current, id, user)) return;
      signup.value = result; signupMessage.value = '报名已收到，请以当前审核状态为准。';
    } catch (failure) { if (active(current, id, user)) { signupNeedsCheck.value = uncertainty(failure); signupError.value = signupNeedsCheck.value ? '报名结果尚未确认，输入已保留。请先查询报名记录。' : formatApiError(failure); } }
    finally { if (active(current, id, user)) signupSubmitting.value = false; }
  }
  async function loadWorks() {
    if (!submissionOpen.value || !auth.user.value || disposed) return;
    const current = version, request = ++worksVersion, id = options.id(), user = auth.user.value.id;
    worksLoading.value = true; worksError.value = '';
    try {
      const result = await api.get<{ items: Work[]; total: number }>('/api/v1/works', { status: 'published', type: 'all', q: workSearch.value || undefined, page: workPage.value, pageSize: 12 });
      if (!active(current, id, user) || request !== worksVersion) return;
      works.value = result.items; workTotal.value = result.total;
      const selected = result.items.find(item => item.id === selectedWorkID.value); if (selected) selectedTitle.value = selected.title;
      if (workPage.value > workPages.value) { workPage.value = workPages.value; await loadWorks(); }
    } catch (failure) { if (active(current, id, user) && request === worksVersion) worksError.value = formatApiError(failure); }
    finally { if (active(current, id, user) && request === worksVersion) worksLoading.value = false; }
  }
  function searchWorks() { workSearch.value = workQuery.value.trim(); workPage.value = 1; works.value = []; void loadWorks(); }
  function changeWorkPage(page: number) { workPage.value = Math.max(1, Math.min(workPages.value, page)); works.value = []; void loadWorks(); }
  function chooseWork(work: Work) { selectedWorkID.value = work.id; selectedTitle.value = work.title; }
  async function openSubmission() {
    if (submissionSubmitting.value || !await authenticated()) return;
    submissionOpen.value = true;
    if (!competitionLoaded.value && !await loadCompetition()) return;
    if (!drafted) {
      selectedWorkID.value = competition.value?.submission?.workId || ''; selectedTitle.value = competition.value?.submission?.title || '';
      submissionNote.value = competition.value?.submission?.note || ''; expectedUpdatedAt.value = competition.value?.submission?.updatedAt || ''; drafted = true;
    }
    await loadWorks();
  }
  function resolveSubmission(useServer: boolean) {
    if (!submissionChecked.value || competitionLoading.value || !competitionLoaded.value) return;
    const saved = competition.value?.submission;
    if (useServer) { selectedWorkID.value = saved?.workId || ''; selectedTitle.value = saved?.title || ''; submissionNote.value = saved?.note || ''; }
    expectedUpdatedAt.value = saved?.updatedAt || ''; submissionNeedsCheck.value = false; submissionChecked.value = false; confirmReplace.value = false; competitionError.value = ''; submissionMessage.value = '已核对当前记录，可以继续编辑。';
  }
  async function submitWork() {
    if (submissionSubmitting.value || competitionLoading.value || !competitionLoaded.value || submissionNeedsCheck.value || !canSubmit.value) return;
    if (!selectedWorkID.value) { competitionError.value = '请选择一件本人已发布的作品。'; return; }
    if ([...submissionNote.value.trim()].length > 300) { competitionError.value = '创作说明最多 300 字。'; return; }
    if (competition.value?.submission && !confirmReplace.value) { competitionError.value = '请确认：更新投稿可能清除原评审并重新进入审核。'; return; }
    const current = version, id = options.id(), user = auth.user.value?.id;
    const snapshot = { workId: selectedWorkID.value, note: submissionNote.value.trim(), expectedUpdatedAt: expectedUpdatedAt.value };
    submissionSubmitting.value = true; competitionError.value = ''; submissionMessage.value = ''; competitionVersion++;
    try {
      const result = await api.post<ActivitySubmission>(`/api/public/v1/cms/activities/${encodeURIComponent(id)}/submissions`, snapshot);
      if (!active(current, id, user)) return;
      if (competition.value) competition.value = { ...competition.value, submission: result, leaderboard: competition.value.leaderboard.filter(item => item.submissionId !== result.id || result.status === 'approved' && result.judgeCount > 0) };
      expectedUpdatedAt.value = result.updatedAt; confirmReplace.value = false;
      submissionMessage.value = result.status === 'pending' ? '作品已提交，等待审核。' : '投稿内容未变化，保留已有审核与评审结果。';
    } catch (failure) { if (active(current, id, user)) { submissionNeedsCheck.value = uncertainty(failure) || failure instanceof ApiError && failure.status === 409; submissionChecked.value = false; competitionError.value = submissionNeedsCheck.value ? '投稿结果未确认或参赛记录已更新，请先查询当前记录并核对。' : formatApiError(failure); } }
    finally { if (active(current, id, user)) submissionSubmitting.value = false; }
  }
  function reset() {
    version++; signupVersion++; competitionVersion++; worksVersion++;
    signup.value = null; competition.value = null; signupLoaded.value = false; competitionLoaded.value = false;
    signupLoading.value = false; competitionLoading.value = false; signupSubmitting.value = false; submissionSubmitting.value = false; worksLoading.value = false;
    signupOpen.value = false; submissionOpen.value = false; signupNeedsCheck.value = false; submissionNeedsCheck.value = false;
    signupError.value = ''; competitionError.value = ''; signupMessage.value = ''; submissionMessage.value = '';
    Object.assign(form, { name: '', phone: '', school: '', contact: '', note: '' }); selectedWorkID.value = ''; selectedTitle.value = ''; submissionNote.value = ''; works.value = []; workPage.value = 1; workQuery.value = ''; workSearch.value = ''; drafted = false; signupPrefilled = false;
  }
  watch(() => [options.id(), auth.user.value?.id], () => { reset(); if (auth.user.value) void loadSignup(); if (options.activity()?.allowSubmissions) void loadCompetition(); });
  watch(() => options.activity()?.allowSubmissions, value => { if (value) void loadCompetition(); });
  onBeforeUnmount(() => { disposed = true; version++; });
  return { signup, competition, signupLoading, competitionLoading, signupLoaded, competitionLoaded, signupError, competitionError, signupMessage, submissionMessage, signupOpen, submissionOpen, signupSubmitting, submissionSubmitting, signupNeedsCheck, submissionNeedsCheck, submissionChecked, form, selectedWorkID, selectedTitle, submissionNote, confirmReplace, works, worksLoading, worksError, workTotal, workPage, workPages, workQuery, full, canSignup, canSubmit, loadSignup, loadCompetition, openSignup, submitSignup, openSubmission, loadWorks, searchWorks, changeWorkPage, chooseWork, submitWork, resolveSubmission };
}
