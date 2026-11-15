<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, reactive, ref, watch } from "vue";
import { onBeforeRouteLeave } from "vue-router";
import { ApiError, formatApiError } from "@starpage/api-client";
import { RATIO_SIZES, type PageRatio } from "@starpage/document-schema";
import BookCanvas from "~/components/BookCanvas.vue";
import SiteIcon from "~/components/SiteIcon.vue";
import SiteDialog from "~/components/SiteDialog.vue";
import { useSiteApi, useSiteAuth } from "~/composables/useSiteApi";
import { usePublicationActions } from "~/composables/usePublicationActions";
import { useReaderAudio } from "~/composables/useReaderAudio";
import { useReadingPosition } from "~/composables/useReadingPosition";
import { parseSquareQuery, squareQueryParams } from "~/utils/square-query";
import type { PublicationCard, PublicationDetail } from "~/types";

definePageMeta({ layout: "blank", key: route => String(route.params.id) });
type Comment = PublicationDetail["comments"][number];
type Report = { id: string; reason: string; detail: string; evidence?: string[]; status: string; createdAt: string };
const route = useRoute();
const api = useSiteApi();
const auth = useSiteAuth();
const publicationID = computed(() => String(route.params.id));
const { data, error, pending, refresh } = await useAsyncData(() => `reader:${publicationID.value}`, () => api.get<PublicationDetail>(`/api/public/v1/community/publications/${encodeURIComponent(publicationID.value)}`));
const { data: publicConfig, error: configError, refresh: refreshConfig } = await useAsyncData("public-share-config", () => api.get<{ site: { shareEnabled?: boolean; shareChannels?: string[]; shareMessageTemplate?: string } }>("/api/v1/public/config"));
const publication = computed(() => !error.value && data.value?.publication?.id === publicationID.value ? data.value.publication : undefined);
const pages = computed(() => publication.value?.pages || []);
const position = reactive(useReadingPosition({ id: () => publicationID.value, user: () => auth.user.value?.id || "", pages: () => pages.value }));
const currentPage = computed(() => pages.value[position.index]);
const audio = reactive(useReaderAudio({ page: () => currentPage.value, next: () => position.move(position.index + 1) }));
const actions = usePublicationActions();
const interaction = ref<PublicationCard | null>(null);
const readerRoot = ref<HTMLElement | null>(null);
const canvasArea = ref<HTMLElement | null>(null);
const fullscreen = ref(false);
const fullscreenSupported = ref(false);
const viewport = reactive({ width: 900, height: 620 });
const zoom = ref(100);
const layoutSize = computed(() => RATIO_SIZES[(currentPage.value?.ratio || '4:3') as PageRatio] || RATIO_SIZES['4:3']);
const pageWidth = computed(() => Math.max(1, Math.min(viewport.width - 32, (viewport.height - 32) * layoutSize.value.width / layoutSize.value.height)) * zoom.value / 100);
const unit = computed(() => publication.value?.kind === "video" ? "镜头" : publication.value?.kind === "card" ? "张" : "页");
const commentsOpen = ref(false);
const reportOpen = ref(false);
const shareOpen = ref(false);
const anyDialog = computed(() => commentsOpen.value || reportOpen.value || shareOpen.value);
const uiError = ref("");
const backQuery = ref<Record<string, string>>({});
const returnPath = computed(() => typeof route.query.from === 'string' && /^\/(series|topics)\/[A-Za-z0-9_%.-]+$/.test(route.query.from) ? route.query.from : '');
const returnLabel = computed(() => returnPath.value.startsWith('/series/') ? '返回系列' : returnPath.value ? '返回专题' : '返回广场');
const comments = ref<Comment[]>([]);
const commentsLoading = ref(false);
const commentsError = ref("");
const commentText = ref("");
const sendingComment = ref(false);
const commentNeedsCheck = ref(false);
const commentInspected = ref(false);
const commentNotice = ref("");
const reportReason = ref("内容不适合儿童");
const reportDetail = ref("");
const reportEvidence = ref<Array<{ url: string; name: string }>>([]);
const reporting = ref(false);
const evidenceUploading = ref(false);
const reportError = ref("");
const reportNotice = ref("");
const reportNeedsCheck = ref(false);
const reportInspected = ref(false);
const reportChecking = ref(false);
const myReports = ref<Report[]>([]);
const shareError = ref("");
const sharing = ref(false);
const shareURL = ref("");
const shareEnabled = computed(() => !!publicConfig.value?.site.shareEnabled && !configError.value);
const shareChannels = computed(() => publicConfig.value?.site.shareChannels || []);
let disposed = false;
let observer: ResizeObserver | null = null;
let commentVersion = 0;
let reportVersion = 0;
let recorded = "";
let submittedComment = "";
let commentIDs = new Set<string>();

function applyInteraction(value: PublicationDetail) {
  const p = value.publication;
  interaction.value = { id: p.id, workId: p.workId, type: p.kind || 'book', title: p.title, summary: p.summary, authorId: p.authorId, authorName: p.authorName, coverUrl: p.coverUrl, ratio: p.ratio, tags: p.tags || [], style: p.style, pageCount: p.pages.length, likeCount: p.likeCount, favoriteCount: p.favoriteCount, viewCount: p.viewCount, publishedAt: p.publishedAt || p.createdAt, liked: value.liked, favorited: value.favorited };
}
watch(data, value => { if (value?.publication.id === publicationID.value) { comments.value = value.comments || []; applyInteraction(value); } }, { immediate: true });
async function refreshAccountState() {
  if (!publication.value) return;
  const id = publicationID.value, userID = auth.user.value?.id;
  try {
    const value = await api.get<PublicationDetail>(`/api/public/v1/community/publications/${encodeURIComponent(id)}`);
    if (disposed || id !== publicationID.value || auth.user.value?.id !== userID) return;
    if (!interaction.value || !actions.busy.has(id)) applyInteraction(value);
    comments.value = value.comments || [];
  } catch (failure) { if (!disposed) uiError.value = `账户互动状态读取失败：${formatApiError(failure)}`; }
}
watch(() => auth.user.value?.id, () => { commentVersion++; reportVersion++; myReports.value = []; comments.value = comments.value.filter(item => item.status !== 'pending'); void refreshAccountState(); });
async function authenticate() {
  await auth.load();
  if (disposed) return false;
  if (auth.loadError.value) { uiError.value = "账号状态读取失败，请重试后操作。"; return false; }
  if (!auth.user.value) { await navigateTo({ path: "/login", query: { redirect: route.fullPath } }); return false; }
  return true;
}
function changePage(index: number) { if (anyDialog.value) return; position.move(index); }
async function leaveForSquare() { audio.stop(); await position.flush(); await navigateTo(returnPath.value || { path: '/square', query: backQuery.value }); }
async function toggleFullscreen() {
  uiError.value = "";
  try { if (document.fullscreenElement === readerRoot.value) await document.exitFullscreen(); else await readerRoot.value?.requestFullscreen(); }
  catch { uiError.value = "浏览器未允许全屏，可继续在当前窗口阅读。"; }
}
function syncFullscreen() { fullscreen.value = document.fullscreenElement === readerRoot.value; }
function onKeydown(event: KeyboardEvent) {
  const target = event.target as HTMLElement | null;
  if (event.defaultPrevented || event.isComposing || event.altKey || event.ctrlKey || event.metaKey || anyDialog.value || target?.closest('input,textarea,select,[contenteditable="true"],button,a')) return;
  if (event.key === 'ArrowRight' || event.key === 'ArrowLeft') { event.preventDefault(); changePage(position.index + (event.key === 'ArrowRight' ? 1 : -1)); }
}
function visibilityChanged() { if (document.visibilityState === 'hidden') { audio.stop(); void position.flush(); } }
watch(anyDialog, open => { if (open) audio.stop(); });
watch(error, failure => { if (failure) audio.stop(); });
function attachObserver() {
  observer?.disconnect();
  if (!canvasArea.value) return;
  const measure = () => { if (canvasArea.value) { viewport.width = canvasArea.value.clientWidth; viewport.height = canvasArea.value.clientHeight; } };
  measure(); observer = new ResizeObserver(measure); observer.observe(canvasArea.value);
}
watch(canvasArea, () => { if (import.meta.client) attachObserver(); });
async function loadComments() {
  if (commentsLoading.value || sendingComment.value) return;
  const version = ++commentVersion, id = publicationID.value;
  commentsLoading.value = true; commentsError.value = "";
  if (commentNeedsCheck.value) commentInspected.value = false;
  try {
    const value = await api.get<PublicationDetail>(`/api/public/v1/community/publications/${encodeURIComponent(id)}`);
    if (disposed || version !== commentVersion || id !== publicationID.value) return;
    comments.value = value.comments || [];
    if (commentNeedsCheck.value) {
      commentInspected.value = true;
      const found = comments.value.find(item => item.userId === auth.user.value?.id && item.content === submittedComment && !commentIDs.has(item.id));
      if (found) { commentNeedsCheck.value = false; commentNotice.value = found.status === 'pending' ? '已找到留言，正在等待审核。' : '已找到刚才提交的留言。'; if (commentText.value.trim() === submittedComment) commentText.value = ''; }
      else commentNotice.value = '暂未找到刚才的留言，本地输入已保留；核对后可手动重新提交。';
    }
  } catch (failure) { if (!disposed && version === commentVersion) commentsError.value = formatApiError(failure); }
  finally { if (version === commentVersion) commentsLoading.value = false; }
}
async function addComment() {
  if (sendingComment.value || commentNeedsCheck.value || commentsLoading.value) return;
  const content = commentText.value.trim();
  if ([...content].length < 2 || [...content].length > 300) { commentsError.value = '留言需为 2–300 个字符。'; return; }
  sendingComment.value = true; commentsError.value = ''; commentNotice.value = '';
  const id = publicationID.value;
  try {
    if (!await authenticate()) return;
    const userID = auth.user.value?.id;
    submittedComment = content; commentIDs = new Set(comments.value.map(item => item.id));
    const result = await api.post<Comment>(`/api/v1/community/publications/${encodeURIComponent(id)}/comments`, { content });
    if (disposed || id !== publicationID.value || userID !== auth.user.value?.id) return;
    comments.value = [...comments.value.filter(item => item.id !== result.id), result];
    if (commentText.value.trim() === content) commentText.value = '';
    commentNotice.value = result.status === 'pending' ? '留言已提交，审核通过后公开显示。' : '留言已发布。';
  } catch (failure) {
    if (disposed) return;
    commentNeedsCheck.value = !(failure instanceof ApiError) || failure.commitUnconfirmed || failure.status >= 500;
    commentInspected.value = false;
    commentsError.value = commentNeedsCheck.value ? '留言结果未确认，请先查询留言，避免重复发布。' : formatApiError(failure);
  } finally { sendingComment.value = false; }
}
async function loadReports() {
  if (reportChecking.value || reporting.value) return;
  if (!auth.user.value) { reportNotice.value = '登录后可查询自己的举报记录。'; return; }
  const version = ++reportVersion;
  reportChecking.value = true; reportError.value = ''; reportInspected.value = false;
  try {
    const result = await api.get<Report[]>('/api/v1/community/reports', { publicationId: publicationID.value });
    if (disposed || version !== reportVersion) return;
    myReports.value = result; reportInspected.value = true;
    if (reportNeedsCheck.value) {
      const found = result.find(item => item.reason === reportReason.value && item.detail === reportDetail.value.trim() && JSON.stringify(item.evidence || []) === JSON.stringify(reportEvidence.value.map(e => e.url)));
      if (found) { reportNeedsCheck.value = false; reportNotice.value = '已找到这份举报，处理进度会通过通知告知。'; }
      else reportNotice.value = '暂未找到刚才的举报，可在核对后重新提交。';
    }
  } catch (failure) { if (!disposed && version === reportVersion) reportError.value = formatApiError(failure); }
  finally { if (version === reportVersion) reportChecking.value = false; }
}
async function submitReport() {
  if (reporting.value || evidenceUploading.value || reportNeedsCheck.value || reportChecking.value) return;
  if (!reportReason.value || [...reportDetail.value.trim()].length > 2000) { reportError.value = '请选择举报原因，补充说明最多 2000 个字符。'; return; }
  reporting.value = true; reportError.value = ''; reportNotice.value = '';
  try {
    if (!await authenticate()) return;
    const userID = auth.user.value?.id;
    const result = await api.post<Report>('/api/v1/community/reports', { publicationId: publicationID.value, reason: reportReason.value, detail: reportDetail.value.trim(), evidence: reportEvidence.value.map(item => item.url) });
    if (disposed || userID !== auth.user.value?.id) return;
    myReports.value = [result, ...myReports.value]; reportDetail.value = ''; reportEvidence.value = [];
    reportNotice.value = '举报已提交，处理结果会通过账号通知告知。';
  } catch (failure) {
    if (disposed) return;
    reportNeedsCheck.value = !(failure instanceof ApiError) || failure.commitUnconfirmed || failure.status >= 500; reportInspected.value = false;
    reportError.value = reportNeedsCheck.value ? '举报提交结果未确认，请先查询自己的举报记录。' : formatApiError(failure);
  } finally { reporting.value = false; }
}
async function uploadEvidence(event: Event) {
  const input = event.target as HTMLInputElement, files = Array.from(input.files || []); input.value = '';
  if (evidenceUploading.value || reporting.value || reportNeedsCheck.value || !files.length) return;
  if (files.length + reportEvidence.value.length > 3) { reportError.value = '最多上传 3 张证据图片，请减少文件数量。'; return; }
  if (files.some(file => !['image/png','image/jpeg','image/webp'].includes(file.type) || file.size > 10 * 1024 * 1024)) { reportError.value = '证据支持 PNG、JPG、WebP，每张不超过 10 MB。'; return; }
  evidenceUploading.value = true; reportError.value = '';
  try {
    if (!await authenticate()) return;
    for (const file of files) { const asset = await api.upload<{ url: string; name: string }>('/api/v1/media/uploads', file); if (disposed) return; reportEvidence.value.push(asset); }
  } catch (failure) { if (!disposed) reportError.value = `上传失败：${formatApiError(failure)}。已上传的图片仍保留。`; }
  finally { evidenceUploading.value = false; }
}
async function share(native: boolean) {
  if (sharing.value || !shareEnabled.value || !publication.value) return;
  sharing.value = true; shareError.value = '';
  try {
    if (native && shareChannels.value.includes('native') && navigator.share) {
      const text = (publicConfig.value?.site.shareMessageTemplate || '我在星页读到《{{title}}》').replaceAll('{{title}}', publication.value.title).replaceAll('{{author}}', publication.value.authorName);
      await navigator.share({ title: publication.value.title, text, url: shareURL.value });
    } else if (shareChannels.value.includes('link')) { await navigator.clipboard.writeText(shareURL.value); shareError.value = '作品链接已复制。'; }
    else shareError.value = '当前未启用设备分享或链接复制。';
  } catch (failure) { if (!(failure && typeof failure === 'object' && 'name' in failure && failure.name === 'AbortError')) shareError.value = '分享未完成，可使用下方链接手动复制。'; }
  finally { sharing.value = false; }
}
function date(value?: string) { return value && Number.isFinite(Date.parse(value)) ? new Date(value).toLocaleString('zh-CN') : '时间未记录'; }
onBeforeRouteLeave(async () => { audio.stop(); await position.flush(); });
onMounted(async () => {
  fullscreenSupported.value = !!document.fullscreenEnabled && !!readerRoot.value?.requestFullscreen;
  shareURL.value = `${window.location.origin}/read/${encodeURIComponent(publicationID.value)}`;
  try { backQuery.value = squareQueryParams(parseSquareQuery(JSON.parse(sessionStorage.getItem('starpage:square:last-query') || '{}'))); } catch { /* Use the default square on invalid return state. */ }
  attachObserver();
  window.addEventListener('keydown', onKeydown); document.addEventListener('fullscreenchange', syncFullscreen); document.addEventListener('visibilitychange', visibilityChanged);
  await auth.load();
  if (!disposed && publication.value && recorded !== publicationID.value) { recorded = publicationID.value; void api.post(`/api/public/v1/community/publications/${encodeURIComponent(recorded)}/view`).catch(() => undefined); }
});
onBeforeUnmount(() => { disposed = true; commentVersion++; reportVersion++; observer?.disconnect(); window.removeEventListener('keydown', onKeydown); document.removeEventListener('fullscreenchange', syncFullscreen); document.removeEventListener('visibilitychange', visibilityChanged); });
useSeoMeta({ title: computed(() => `${publication.value?.title || '阅读作品'} · 星页`), description: computed(() => publication.value?.summary || ''), ogImage: computed(() => publication.value?.coverUrl || '') });
</script>

<template>
  <div class="reader-refresh" ref="readerRoot">
    <div v-if="error" class="reader-load-error site-empty"><SiteIcon name="book" :size="36" /><h1>这个作品暂时无法打开</h1><p>{{ error.message }}</p><div class="reader-button-row"><button @click="refresh()" :disabled="pending">重新加载</button><NuxtLink to="/square">回到作品广场</NuxtLink></div></div>
    <div v-else-if="!publication" class="site-empty" role="status">正在打开作品…</div>
    <template v-else>
      <header class="reading-header"><button @click="leaveForSquare"><SiteIcon name="arrow-left" :size="20" /><span>{{ returnLabel }}</span></button><div><p>{{ publication.authorName }}</p><h1>{{ publication.title }}</h1></div><nav aria-label="作品操作"><button v-if="interaction" :disabled="actions.busy.has(publication.id) || actions.needsCheck.has(publication.id)" :aria-pressed="interaction.liked" aria-label="喜欢作品" @click="actions.toggle(interaction, 'like')"><SiteIcon name="heart" :size="20" />{{ interaction.likeCount }}</button><button v-if="interaction" :disabled="actions.busy.has(publication.id) || actions.needsCheck.has(publication.id)" :aria-pressed="interaction.favorited" @click="actions.toggle(interaction, 'favorite')"><SiteIcon name="bookmark" :size="20" />{{ interaction.favorited ? '已收藏' : '收藏' }}</button><button @click="shareOpen = true"><SiteIcon name="share" :size="20" />分享</button><button @click="commentsOpen = true; loadComments()"><SiteIcon name="message" :size="20" />留言</button><button :disabled="!fullscreenSupported" @click="toggleFullscreen" :aria-label="fullscreen ? '退出全屏' : '进入全屏'"><SiteIcon name="maximize" :size="20" /></button><button @click="reportOpen = true; loadReports()" aria-label="举报作品"><SiteIcon name="flag" :size="20" /></button></nav></header>
      <div v-if="uiError || auth.loadError.value" class="reading-alert" role="alert">{{ uiError || auth.loadError.value }}<button @click="auth.load(); refreshAccountState()">重试账号状态</button></div><div v-if="interaction && actions.errors[publication.id]" class="reading-alert" role="alert">{{ actions.errors[publication.id] }}<button v-if="actions.needsCheck.has(publication.id)" :disabled="actions.busy.has(publication.id)" @click="actions.inspect(interaction)">查询互动状态</button></div>
      <div class="reading-body"><section class="reading-canvas-panel"><div class="reading-canvas-toolbar"><span>{{ publication.kind === 'video' ? '视频故事 · 分镜阅读' : publication.kind === 'card' ? '卡牌作品' : '星页阅读' }}</span><label>缩放<select v-model.number="zoom"><option :value="100">适合窗口</option><option :value="125">125%</option><option :value="150">150%</option><option :value="200">200%</option></select></label></div><div ref="canvasArea" class="reading-canvas-viewport"><div v-if="currentPage" class="reading-canvas-page" :style="{ width: `${pageWidth}px` }"><BookCanvas :page="currentPage" /></div><div v-else class="site-empty">这个作品暂时没有可阅读页面。</div></div><div class="reading-pagination"><button :disabled="position.index <= 0 || !pages.length" @click="changePage(position.index - 1)"><SiteIcon name="chevron-left" :size="20" />上一{{ unit }}</button><label>当前{{ unit }}<select :value="position.index" :disabled="!pages.length" @change="changePage(Number(($event.target as HTMLSelectElement).value))"><option v-for="(page, index) in pages" :key="page.id" :value="index">{{ index + 1 }} / {{ pages.length }}</option></select></label><button :disabled="position.index >= pages.length - 1" @click="changePage(position.index + 1)">下一{{ unit }}<SiteIcon name="chevron-right" :size="20" /></button></div><progress class="reading-page-progress" :value="pages.length ? position.index + 1 : 0" :max="pages.length || 1" aria-label="阅读页码进度" /></section>
        <aside class="reading-notes"><section><p class="public-eyebrow">STORY NOTES</p><h2>第 {{ pages.length ? position.index + 1 : 0 }} {{ unit }}</h2><p class="reading-narration">{{ currentPage?.narration || '本页没有旁白文字，可以直接阅读画面。' }}</p><div class="reader-button-row"><button :disabled="!audio.canRead || audio.status === 'loading'" @click="audio.toggle()"><SiteIcon :name="audio.status === 'playing' ? 'pause' : 'play'" :size="20" />{{ audio.status === 'loading' ? '载入配音…' : audio.status === 'playing' ? '暂停朗读' : audio.status === 'paused' ? '继续朗读' : '朗读本页' }}</button><button v-if="audio.status !== 'idle'" @click="audio.stop()">停止</button></div><label class="reading-autoplay"><input type="checkbox" :checked="audio.continuous" :disabled="!pages.length" @change="audio.setContinuous(($event.target as HTMLInputElement).checked)" /> 连续朗读与翻页</label><p class="reading-help" role="status">{{ audio.source || '优先播放作品配音；没有配音时使用设备朗读。' }}</p><p v-if="audio.error" class="reading-alert" role="alert">{{ audio.error }}<button v-if="currentPage?.narration" @click="audio.play(true)">使用设备朗读</button></p><p v-if="publication.kind === 'video'" class="reading-help">此页面按发布时的分镜展示画面和文字，尚未提供完整视频文件播放。</p></section>
        <section><h2>关于这个作品</h2><p class="reading-summary">{{ publication.summary }}</p><div class="reading-tags"><span v-for="tag in publication.tags" :key="tag">{{ tag }}</span><span v-if="publication.style">{{ publication.style }}</span><span v-if="publication.aigcLabel">{{ publication.aigcLabel }}</span></div><div class="reading-author"><strong>{{ publication.authorName || '星页创作者' }}</strong><span>{{ data?.authorWorks ?? 0 }} 个公开作品</span><span v-if="data?.authorOrganization">{{ data.authorOrganization.name }}</span></div><NuxtLink v-if="data?.series" :to="`/series/${encodeURIComponent(data.series.id)}`">查看《{{ data.series.title }}》系列 →</NuxtLink></section>
        <section class="reading-save"><strong>{{ position.saving ? '同步阅读位置…' : position.message || '阅读位置会保存在本机' }}</strong><p v-if="position.error" role="alert">{{ position.error }}</p><div v-if="position.error" class="reader-button-row"><button v-if="position.needsCheck" :disabled="position.checking || position.saving" @click="position.inspect()">{{ position.checking ? '查询中…' : '查询账号进度' }}</button><button v-if="!position.needsCheck || position.inspected" :disabled="position.saving || position.checking" @click="position.retry()">同步当前页</button></div><small>← / → 可翻页；放大后可滚动查看画布。</small></section></aside>
      </div>
      <nav class="reading-thumbnails" aria-label="页面缩略图"><button v-for="(page, index) in pages" :key="page.id" :aria-current="index === position.index ? 'page' : undefined" :aria-label="`第 ${index + 1} ${unit}`" @click="changePage(index)"><img v-if="page.background" v-media-src="page.background" alt="" loading="lazy" /><span v-else :style="{ backgroundColor: page.backgroundColor }"><SiteIcon name="book" :size="20" /></span><small>{{ index + 1 }}</small></button></nav>
      <SiteDialog :open="commentsOpen" title="读者留言" wide :busy="sendingComment" @close="commentsOpen = false"><div class="reading-dialog"><div v-if="commentsError" class="site-error" role="alert">{{ commentsError }}</div><p v-if="commentNotice" class="site-help" role="status">{{ commentNotice }}</p><button :disabled="commentsLoading || sendingComment" @click="loadComments()">{{ commentsLoading ? '加载中…' : '刷新留言' }}</button><div class="reading-comment-list"><article v-for="comment in comments" :key="comment.id"><header><strong>{{ comment.userName }}</strong><span v-if="comment.status === 'pending'">仅你可见 · 待审核</span></header><p>{{ comment.content }}</p><small>{{ date(comment.createdAt) }}</small></article><p v-if="!comments.length && !commentsLoading && !commentsError" class="site-help">还没有留言，可以写下你的阅读感受。</p></div><form @submit.prevent="addComment"><label>你的留言（2–300 字）<textarea v-model="commentText" rows="4" maxlength="300" :disabled="sendingComment || commentNeedsCheck" placeholder="写下阅读感受，也请尊重他人的表达。" /></label><button v-if="commentNeedsCheck && commentInspected" type="button" @click="commentNeedsCheck = false; commentsError = ''">已核对，允许重新提交</button><button type="submit" :disabled="sendingComment || commentNeedsCheck || commentsLoading">{{ sendingComment ? '提交中…' : '提交留言' }}</button></form></div></SiteDialog>
      <SiteDialog :open="reportOpen" title="举报这个作品" :busy="reporting || evidenceUploading" wide @close="reportOpen = false"><div class="reading-dialog"><p class="site-help">请说明具体问题，证据仅用于核验与处理。</p><div v-if="reportError" class="site-error" role="alert">{{ reportError }}</div><p v-if="reportNotice" class="site-help" role="status">{{ reportNotice }}</p><fieldset :disabled="reporting || evidenceUploading || reportNeedsCheck || reportChecking"><label>举报原因<select v-model="reportReason"><option v-for="reason in ['内容不适合儿童','疑似侵权','不当或冒犯性内容','其他问题']" :key="reason">{{ reason }}</option></select></label><label>补充说明（选填，最多 2000 字）<textarea v-model="reportDetail" rows="4" maxlength="2000" /></label><label>证据图片（最多 3 张，每张不超过 10 MB）<input type="file" accept="image/png,image/jpeg,image/webp" multiple :disabled="reportEvidence.length >= 3" @change="uploadEvidence" /></label><div class="reading-evidence"><div v-for="item in reportEvidence" :key="item.url"><img v-media-src="item.url" :alt="item.name" /><button type="button" aria-label="移除证据图片" @click="reportEvidence = reportEvidence.filter(e => e.url !== item.url)">移除</button></div></div></fieldset><div class="reader-button-row"><button :disabled="reportChecking || reporting" @click="loadReports()">{{ reportChecking ? '查询中…' : '查询我的举报' }}</button><button v-if="reportNeedsCheck && reportInspected" @click="reportNeedsCheck = false; reportError = ''">已核对，允许重新提交</button><button :disabled="reporting || evidenceUploading || reportNeedsCheck || reportChecking" @click="submitReport">{{ reporting ? '提交中…' : evidenceUploading ? '上传中…' : '提交举报' }}</button></div><div v-if="myReports.length" class="reading-report-history"><h3>你的举报记录</h3><p v-for="report in myReports" :key="report.id">{{ report.reason }} · {{ ({ pending: '待处理', processing: '处理中', resolved: '已处理', rejected: '未通过' } as Record<string,string>)[report.status] || report.status }} · {{ date(report.createdAt) }}</p></div></div></SiteDialog>
      <SiteDialog :open="shareOpen" title="分享作品" :busy="sharing" @close="shareOpen = false"><div class="reading-dialog"><p class="site-help">{{ publication.title }}</p><div v-if="configError" class="site-error">分享配置读取失败。<button @click="refreshConfig()">重新读取</button></div><p v-else-if="!shareEnabled" class="site-help">当前站点未开放作品分享。</p><template v-else><label>作品链接<input :value="shareURL" readonly @focus="($event.target as HTMLInputElement).select()" /></label><div class="reader-button-row"><button v-if="shareChannels.includes('native')" :disabled="sharing" @click="share(true)">设备分享</button><button v-if="shareChannels.includes('link')" :disabled="sharing" @click="share(false)">复制链接</button></div><p v-if="shareError" class="site-help" role="status">{{ shareError }}</p></template></div></SiteDialog>
    </template>
  </div>
</template>
