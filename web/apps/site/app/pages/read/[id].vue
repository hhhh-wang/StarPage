<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, reactive, ref, watch } from "vue";
import { onBeforeRouteLeave } from "vue-router";
import { ApiError, createRequestKey, formatApiError } from "@starpage/api-client";
import { RATIO_SIZES, type PageRatio } from "@starpage/document-schema";
import BookCanvas from "~/components/BookCanvas.vue";
import SiteIcon from "~/components/SiteIcon.vue";
import SiteDialog from "~/components/SiteDialog.vue";
import { useSiteApi, useSiteAuth } from "~/composables/useSiteApi";
import { usePublicationActions } from "~/composables/usePublicationActions";
import { useReaderAudio } from "~/composables/useReaderAudio";
import { useReadingPosition } from "~/composables/useReadingPosition";
import type { PublicationCard, PublicationDetail } from "~/types";

definePageMeta({ layout: "blank", key: route => String(route.params.id) });
type Comment = PublicationDetail["comments"][number];
type Report = { id: string; reason: string; detail: string; evidence?: string[]; status: string; createdAt: string };
const route = useRoute();
const router = useRouter();
const api = useSiteApi();
const auth = useSiteAuth();
const publicationID = computed(() => String(route.params.id));
const { data, error, pending, refresh } = await useAsyncData(() => `reader:${publicationID.value}`, () => api.get<PublicationDetail>(`/api/public/v1/community/publications/${encodeURIComponent(publicationID.value)}`));
const { data: publicConfig, error: configError, pending: configPending, refresh: refreshConfig } = await useAsyncData(
  "public-share-config",
  () => api.get<{ site: { shareEnabled?: boolean; shareChannels?: string[]; shareMessageTemplate?: string } }>("/api/v1/public/config"),
);
const publication = computed(() => !error.value && data.value?.publication?.id === publicationID.value ? data.value.publication : undefined);
const opening = computed(() => pending.value && !error.value);
const pages = computed(() => publication.value?.pages || []);
const position = reactive(useReadingPosition({ id: () => publicationID.value, user: () => auth.user.value?.id || "", pages: () => pages.value }));
const currentPage = computed(() => pages.value[position.index]);
const audio = reactive(useReaderAudio({ page: () => currentPage.value, next: () => position.move(position.index + 1) }));
const actions = usePublicationActions();
const interaction = ref<PublicationCard | null>(null);
const interactionDisabled = computed(() => actions.busy.has(publicationID.value) || actions.needsCheck.has(publicationID.value));
const readerRoot = ref<HTMLElement | null>(null);
const canvasArea = ref<HTMLElement | null>(null);
const thumbnails = ref<HTMLElement | null>(null);
const failedThumbnails = ref(new Set<string>());
const mediaError = ref(false);
const canvasAttempt = ref(0);
const fullscreen = ref(false);
const fullscreenSupported = ref(false);
const fullscreenError = ref("");
const viewport = reactive({ width: 0, height: 0 });
const zoom = ref(100);
const pageRatio = computed(() => {
  const size = RATIO_SIZES[currentPage.value?.ratio as PageRatio] || RATIO_SIZES["4:3"];
  return size.width / size.height;
});
const pageWidth = computed(() => Math.min(viewport.width, viewport.height * pageRatio.value) * zoom.value / 100);
const unit = computed(() => publication.value?.kind === "video" ? "镜头" : publication.value?.kind === "card" ? "张" : "页");
const pageLabel = computed(() => currentPage.value ? `第 ${position.index + 1} ${unit.value}` : "暂无页面");
const audioLabel = computed(() => ({
  idle: "朗读本页",
  loading: "载入配音…",
  playing: "暂停朗读",
  paused: "继续朗读",
})[audio.status]);
const audioHelp = computed(() => {
  if (audio.status !== "idle" && audio.source) return audio.source;
  if (currentPage.value?.audioUrl) return "本页有作品配音";
  return audio.canRead ? "本页使用设备朗读" : "连续朗读时，本页停留 4 秒后翻页。";
});
const commentsOpen = ref(false);
const reportOpen = ref(false);
const shareOpen = ref(false);
const anyDialog = computed(() => commentsOpen.value || reportOpen.value || shareOpen.value);
const uiError = ref("");
const squarePath = ref("");
const returnPath = computed(() => typeof route.query.from === 'string' && /^\/(series|topics)\/[A-Za-z0-9_%.-]+$/.test(route.query.from) ? route.query.from : '');
const returnLabel = computed(() => returnPath.value.startsWith('/series/') ? '返回系列' : returnPath.value ? '返回专题' : '返回广场');
const comments = ref<Comment[]>([]);
const commentsLoading = ref(false);
const commentsError = ref("");
const commentText = ref("");
const commentLength = computed(() => [...commentText.value].length);
const sendingComment = ref(false);
const commentNeedsCheck = ref(false);
const commentInspected = ref(false);
const commentNotice = ref("");
const commentRefresh = ref<HTMLButtonElement | null>(null);
const commentConfirm = ref<HTMLButtonElement | null>(null);
const commentSubmit = ref<HTMLButtonElement | null>(null);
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
const reportStatuses: Record<string, string> = { pending: "待处理", processing: "处理中", resolved: "已处理", rejected: "未通过" };
const shareError = ref("");
const sharing = ref(false);
const shareURL = ref("");
const nativeShareSupported = ref(false);
const shareEnabled = computed(() => !!publicConfig.value?.site.shareEnabled && !configError.value);
const shareChannels = computed(() => publicConfig.value?.site.shareChannels || []);
let disposed = false;
let swipeStart: Touch | undefined;
let commentVersion = 0;
let reportVersion = 0;
let recorded = "";
let submittedComment = "";
let commentKey = "";
let commentIDs = new Set<string>();

function applyInteraction(value: PublicationDetail) {
  const p = value.publication;
  interaction.value = { id: p.id, workId: p.workId, type: p.kind || 'book', title: p.title, summary: p.summary, authorId: p.authorId, authorName: p.authorName, coverUrl: p.coverUrl, ratio: p.ratio, tags: p.tags || [], style: p.style, pageCount: p.pages.length, likeCount: p.likeCount, favoriteCount: p.favoriteCount, viewCount: p.viewCount, publishedAt: p.publishedAt || p.createdAt, liked: value.liked, favorited: value.favorited };
}
watch(data, value => { if (value?.publication.id === publicationID.value) { comments.value = value.comments || []; applyInteraction(value); } }, { immediate: true });
async function refreshAccountState() {
  if (!publication.value) return;
  uiError.value = "";
  const id = publicationID.value, userID = auth.user.value?.id;
  const version = commentVersion;
  try {
    const value = await api.get<PublicationDetail>(`/api/public/v1/community/publications/${encodeURIComponent(id)}`);
    if (disposed || id !== publicationID.value || auth.user.value?.id !== userID) return;
    if (!interaction.value || !actions.busy.has(id)) applyInteraction(value);
    if (version === commentVersion && !sendingComment.value) comments.value = value.comments || [];
  } catch (failure) {
    if (!disposed && id === publicationID.value && userID === auth.user.value?.id) {
      uiError.value = `账户互动状态读取失败：${formatApiError(failure)}`;
    }
  }
}
async function retryAccount() {
  const previous = auth.user.value?.id;
  await auth.load();
  if (!disposed && !auth.loadError.value && previous === auth.user.value?.id) await refreshAccountState();
}
watch(() => auth.user.value?.id, (_, previous) => {
  commentVersion++; reportVersion++;
  commentsLoading.value = false;
  reportChecking.value = false;
  myReports.value = [];
  comments.value = comments.value.filter(item => item.status !== 'pending');
  if (previous) {
    submittedComment = ""; commentKey = ""; commentText.value = "";
    commentNeedsCheck.value = false; commentInspected.value = false;
    commentNotice.value = ""; commentsError.value = "";
  }
  void refreshAccountState();
});
async function authenticate() {
  await auth.load();
  if (disposed) return false;
  if (auth.loadError.value) { uiError.value = "账号状态读取失败，请重试后操作。"; return false; }
  if (!auth.user.value) { await navigateTo({ path: "/login", query: { redirect: route.fullPath } }); return false; }
  return true;
}
function changePage(index: number) { if (anyDialog.value) return; position.move(index); }
function retryPageMedia() {
  if (!currentPage.value) return;
  failedThumbnails.value.delete(currentPage.value.id);
  mediaError.value = false;
  canvasAttempt.value++;
}
function startSwipe(event: TouchEvent) {
  swipeStart = event.touches.length === 1 && zoom.value === 100 ? event.touches[0] : undefined;
}
function finishSwipe(event: TouchEvent) {
  const start = swipeStart;
  swipeStart = undefined;
  const end = event.changedTouches[0];
  if (!start || !end || end.identifier !== start.identifier || zoom.value !== 100) return;
  const dx = end.clientX - start.clientX;
  const dy = end.clientY - start.clientY;
  if (Math.abs(dx) < 48 || Math.abs(dx) < Math.abs(dy) * 1.5) return;
  changePage(position.index + (dx < 0 ? 1 : -1));
}
function leaveForSquare(destination = returnPath.value || squarePath.value || "/square") {
  const state = window.history?.state;
  if (state?.current === route.fullPath) {
    // 回到原来的历史项，由路由恢复完整查询和该次浏览的滚动位置。
    if (state.back === destination) return router.back();
    if (state.back === route.fullPath && state.readerSquare === destination) return router.go(-2);
  }
  return navigateTo(destination);
}
async function toggleFullscreen() {
  fullscreenError.value = "";
  try { if (document.fullscreenElement === readerRoot.value) await document.exitFullscreen(); else await readerRoot.value?.requestFullscreen(); }
  catch { fullscreenError.value = "浏览器未允许全屏，可继续在当前窗口阅读。"; }
}
function syncFullscreen() { fullscreen.value = document.fullscreenElement === readerRoot.value; }
function onKeydown(event: KeyboardEvent) {
  const target = event.target as HTMLElement | null;
  if (event.defaultPrevented || event.isComposing || event.altKey || event.ctrlKey || event.metaKey || anyDialog.value || target?.closest('input,textarea,select,[contenteditable="true"],button,a')) return;
  if (!currentPage.value || (zoom.value > 100 && target === canvasArea.value)) return;
  if (event.key === 'ArrowRight' || event.key === 'ArrowLeft') { event.preventDefault(); changePage(position.index + (event.key === 'ArrowRight' ? 1 : -1)); }
}
function visibilityChanged() { if (document.visibilityState === 'hidden') { audio.stop(); void position.flush(); } }
watch(anyDialog, open => { if (open) audio.stop(); });
watch(error, failure => { if (failure) audio.stop(); });
watch(canvasArea, (area, _, onCleanup) => {
  if (!area) return;
  const observer = new ResizeObserver(([entry]) => {
    if (!entry) return;
    viewport.width = entry.contentRect.width;
    viewport.height = entry.contentRect.height;
  });
  observer.observe(area);
  onCleanup(() => observer.disconnect());
}, { flush: "post" });
watch(currentPage, (page, previous) => {
  if (page?.id === previous?.id) return;
  // 相邻页可能共用同一个失败的背景，翻页时让指令重新尝试该资源。
  if (mediaError.value && page?.background && page.background === previous?.background) canvasAttempt.value++;
  mediaError.value = false;
  swipeStart = undefined;
  canvasArea.value?.scrollTo(0, 0);
});
watch([thumbnails, () => position.index, () => viewport.width], () => {
  const strip = thumbnails.value;
  const active = strip?.querySelector<HTMLElement>('[aria-current="page"]');
  if (!strip || !active) return;
  // 只滚动缩略图栏，避免恢复进度或连续朗读时带动整个页面。
  strip.scrollLeft = active.offsetLeft - (strip.clientWidth - active.offsetWidth) / 2;
}, { flush: "post" });
watch([commentNeedsCheck, commentsLoading], ([needsCheck, loading], [wasChecking]) => {
  if (!commentsOpen.value || loading) return;
  if (needsCheck) {
    const action = commentInspected.value ? commentConfirm.value : commentRefresh.value;
    action?.focus();
  } else if (wasChecking && commentInspected.value && commentText.value.trim()) {
    commentSubmit.value?.focus();
  }
}, { flush: "post" });
async function loadComments() {
  if (commentsLoading.value || sendingComment.value) return;
  const version = ++commentVersion, id = publicationID.value;
  commentsLoading.value = true; commentsError.value = "";
  if (commentNeedsCheck.value) {
    commentInspected.value = false;
    commentNotice.value = "";
  }
  try {
    const value = await api.get<PublicationDetail>(`/api/public/v1/community/publications/${encodeURIComponent(id)}`);
    if (disposed || version !== commentVersion || id !== publicationID.value) return;
    comments.value = value.comments || [];
    if (commentNeedsCheck.value) {
      commentInspected.value = true;
      const found = comments.value.find(item => item.userId === auth.user.value?.id && item.content === submittedComment && !commentIDs.has(item.id));
      if (found) { commentKey = ""; commentNeedsCheck.value = false; commentNotice.value = found.status === 'pending' ? '已找到留言，正在等待审核。' : '已找到刚才提交的留言。'; if (commentText.value.trim() === submittedComment) commentText.value = ''; }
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
  let userID: string | undefined;
  try {
    if (!await authenticate()) return;
    userID = auth.user.value?.id;
    if (!commentKey || content !== submittedComment) commentKey = createRequestKey();
    submittedComment = content; commentIDs = new Set(comments.value.map(item => item.id));
    const result = await api.post<Comment>(`/api/v1/community/publications/${encodeURIComponent(id)}/comments`, { content }, {
      headers: { "Idempotency-Key": commentKey },
    });
    if (disposed || id !== publicationID.value || userID !== auth.user.value?.id) return;
    commentKey = "";
    comments.value = [...comments.value.filter(item => item.id !== result.id), result];
    if (commentText.value.trim() === content) commentText.value = '';
    commentNotice.value = result.status === 'pending' ? '留言已提交，审核通过后公开显示。' : '留言已发布。';
  } catch (failure) {
    if (disposed || userID !== auth.user.value?.id) return;
    commentNeedsCheck.value = !(failure instanceof ApiError) || failure.commitUnconfirmed || failure.status >= 500;
    if (!commentNeedsCheck.value) commentKey = "";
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
  } catch (failure) { if (!(failure && typeof failure === 'object' && 'name' in failure && failure.name === 'AbortError')) shareError.value = '分享未完成，可选中作品链接手动复制。'; }
  finally { sharing.value = false; }
}
function date(value?: string) { return value && Number.isFinite(Date.parse(value)) ? new Date(value).toLocaleString('zh-CN') : '时间未记录'; }
onBeforeRouteLeave(async (to, from) => {
  audio.stop();
  await position.flush();
  if (!squarePath.value || to.path !== "/login" || to.query.redirect !== from.fullPath) return;
  // 登录成功会用原阅读地址替换登录页，只把来源交给这一次登录的历史项。
  const stop = router.afterEach((target, _, failure) => {
    stop();
    const history = window.history;
    if (failure || target !== to || history.state?.back !== from.fullPath) return;
    history.replaceState({ ...history.state, readerSquare: squarePath.value }, "");
  });
});
onMounted(async () => {
  fullscreenSupported.value = !!document.fullscreenEnabled && !!readerRoot.value?.requestFullscreen;
  nativeShareSupported.value = typeof navigator.share === "function";
  shareURL.value = `${window.location.origin}/read/${encodeURIComponent(publicationID.value)}`;
  const state = window.history?.state;
  if (state?.current === route.fullPath) {
    const origin = state.back === route.fullPath ? state.readerSquare : state.back;
    if (typeof origin === "string" && /^\/square\/?(?:[?#]|$)/.test(origin)) squarePath.value = origin;
  }
  window.addEventListener('keydown', onKeydown); document.addEventListener('fullscreenchange', syncFullscreen); document.addEventListener('visibilitychange', visibilityChanged);
  await auth.load();
  if (!disposed && publication.value && recorded !== publicationID.value) { recorded = publicationID.value; void api.post(`/api/public/v1/community/publications/${encodeURIComponent(recorded)}/view`).catch(() => undefined); }
});
onBeforeUnmount(() => {
  disposed = true;
  commentVersion++;
  reportVersion++;
  window.removeEventListener("keydown", onKeydown);
  document.removeEventListener("fullscreenchange", syncFullscreen);
  document.removeEventListener("visibilitychange", visibilityChanged);
});
useSeoMeta({ title: computed(() => `${publication.value?.title || '阅读作品'} · 星页`), description: computed(() => publication.value?.summary || ''), ogImage: computed(() => publication.value?.coverUrl || '') });
</script>

<template>
  <main ref="readerRoot" class="reader-refresh">
    <div v-if="!publication" class="site-empty" :class="opening ? 'reader-loading' : 'reader-load-error'">
      <template v-if="opening">
        <span class="starpage-mark" aria-hidden="true"></span>
        <span role="status">正在打开作品…</span>
      </template>
      <template v-else>
        <SiteIcon name="book" :size="40" />
        <h1>这个作品暂时无法打开</h1>
        <p role="alert">{{ error?.message || '暂时无法读取作品内容，请稍后重试。' }}</p>
      </template>
      <div class="reader-button-row">
        <button v-if="!opening" class="reading-primary" :disabled="pending" @click="refresh()">{{ pending ? '正在加载…' : '重新加载' }}</button>
        <NuxtLink v-slot="{ href }" :to="squarePath || '/square'" custom>
          <a :href="href ?? (squarePath || '/square')" @click.left.exact.prevent="leaveForSquare(squarePath || '/square')">回到作品广场</a>
        </NuxtLink>
      </div>
    </div>

    <template v-else>
      <header class="reading-header">
        <button class="reading-back" @click="leaveForSquare()">
          <SiteIcon name="arrow-left" :size="20" />{{ returnLabel }}
        </button>
        <div class="reading-title">
          <h1>{{ publication.title }}</h1>
          <p>{{ publication.authorName || '星页创作者' }}</p>
        </div>
        <nav aria-label="作品操作">
          <button
            v-if="interaction"
            class="reading-like"
            :disabled="interactionDisabled"
            :aria-pressed="interaction.liked"
            aria-label="喜欢作品"
            :title="interaction.liked ? '取消喜欢' : '喜欢作品'"
            @click="actions.toggle(interaction, 'like')"
          >
            <SiteIcon name="heart" />{{ interaction.likeCount }}
          </button>
          <button
            v-if="interaction"
            :disabled="interactionDisabled"
            :aria-pressed="interaction.favorited"
            @click="actions.toggle(interaction, 'favorite')"
          >
            <SiteIcon name="bookmark" />{{ interaction.favorited ? '已收藏' : '收藏' }}
          </button>
          <button aria-haspopup="dialog" @click="shareError = ''; shareOpen = true">
            <SiteIcon name="share" />分享
          </button>
          <button aria-haspopup="dialog" @click="commentsOpen = true; loadComments()">
            <SiteIcon name="message" />留言
          </button>
          <button class="reading-icon" aria-haspopup="dialog" aria-label="举报作品" title="举报作品" @click="reportOpen = true; loadReports()">
            <SiteIcon name="flag" :size="18" />
          </button>
        </nav>
      </header>

      <div v-if="uiError || auth.loadError.value" class="reading-alert" role="alert">
        {{ uiError || auth.loadError.value }}
        <button :disabled="auth.loading.value" @click="retryAccount">重试账号状态</button>
      </div>
      <div v-if="interaction && actions.errors[publication.id]" class="reading-alert" role="alert">
        {{ actions.errors[publication.id] }}
        <button v-if="actions.needsCheck.has(publication.id)" :disabled="actions.busy.has(publication.id)" @click="actions.inspect(interaction)">
          查询互动状态
        </button>
      </div>

      <div class="reading-body">
        <section class="reading-stage" aria-label="作品阅读">
          <div class="reading-canvas-panel">
            <div class="reading-canvas-toolbar">
              <strong class="reading-mode">
                <template v-if="publication.kind === 'video'"><SiteIcon name="video" />视频故事 · 分镜阅读</template>
                <template v-else-if="publication.kind === 'card'"><SiteIcon name="grid" />卡牌作品</template>
                <template v-else><span class="starpage-mark" aria-hidden="true"></span>星页阅读</template>
              </strong>
              <label>
                <span>缩放</span>
                <select v-model.number="zoom" aria-label="缩放" :disabled="!currentPage">
                  <option :value="100">适合窗口</option>
                  <option :value="125">125%</option>
                  <option :value="150">150%</option>
                  <option :value="200">200%</option>
                </select>
              </label>
              <button
                class="reading-icon"
                :disabled="!fullscreenSupported"
                :aria-label="fullscreen ? '退出全屏' : '进入全屏'"
                :title="!fullscreenSupported ? '当前浏览器不支持全屏' : fullscreen ? '退出全屏' : '进入全屏'"
                @click="toggleFullscreen"
              >
                <SiteIcon name="maximize" />
              </button>
            </div>
            <div
              ref="canvasArea"
              class="reading-canvas-viewport"
              :class="{ 'is-zoomed': zoom > 100 }"
              :style="{ aspectRatio: currentPage ? String(pageRatio) : undefined }"
              role="region"
              :aria-label="pageLabel"
              :tabindex="currentPage ? 0 : undefined"
              :aria-keyshortcuts="zoom === 100 && pages.length > 1 ? 'ArrowLeft ArrowRight' : undefined"
              @touchstart.passive="startSwipe"
              @touchend.passive="finishSwipe"
              @touchcancel.passive="swipeStart = undefined"
            >
              <div v-if="currentPage" class="reading-canvas-page" :style="{ width: pageWidth ? `${pageWidth}px` : '100%' }">
                <BookCanvas :key="canvasAttempt" :page="currentPage" @media-error="mediaError = true" />
              </div>
              <div v-else class="site-empty" role="status">这个作品暂时没有可阅读页面。</div>
            </div>
            <progress v-if="pages.length" class="reading-page-progress" :value="position.index + 1" :max="pages.length" aria-label="阅读页码进度" />
            <div v-if="pages.length" class="reading-pagination">
              <button :disabled="position.index <= 0" @click="changePage(position.index - 1)">
                <SiteIcon name="chevron-left" />上一{{ unit }}
              </button>
              <label>
                <span>当前{{ unit }}</span>
                <select
                  :value="position.index"
                  :aria-label="`当前${unit}`"
                  @change="changePage(Number(($event.target as HTMLSelectElement).value))"
                >
                  <option v-for="(page, index) in pages" :key="page.id" :value="index">{{ index + 1 }} / {{ pages.length }}</option>
                </select>
              </label>
              <button class="reading-primary" :disabled="position.index >= pages.length - 1" @click="changePage(position.index + 1)">
                下一{{ unit }}<SiteIcon name="chevron-right" />
              </button>
            </div>
          </div>
          <div v-if="fullscreenError" class="reading-alert" role="alert">{{ fullscreenError }}</div>
          <div v-if="mediaError" class="reading-alert" role="alert">
            本页部分图片加载失败。
            <button @click="retryPageMedia">重新加载图片</button>
          </div>
          <nav v-if="pages.length" ref="thumbnails" class="reading-thumbnails" aria-label="页面缩略图">
            <button
              v-for="(page, index) in pages"
              :key="page.id"
              :aria-current="index === position.index ? 'page' : undefined"
              :aria-label="`第 ${index + 1} ${unit}`"
              @click="changePage(index)"
            >
              <span :style="{ backgroundColor: failedThumbnails.has(page.id) ? undefined : page.backgroundColor }">
                <img
                  v-if="page.background && !failedThumbnails.has(page.id)"
                  v-media-src="page.background"
                  alt=""
                  loading="lazy"
                  @error="failedThumbnails.add(page.id)"
                />
                <SiteIcon v-else name="book" :size="18" />
              </span>
              <small>{{ index + 1 }}</small>
            </button>
          </nav>
          <div v-if="currentPage" class="reading-save">
            <div class="reading-save-line">
              <span role="status"><SiteIcon name="clock" :size="16" />{{ position.saving ? '同步阅读位置…' : position.message || '阅读位置会保存在本机' }}</span>
              <small v-if="zoom > 100">放大后可滚动查看画布</small>
              <small v-else-if="pages.length > 1" class="reading-key-hint">按 ← / → 翻页</small>
              <small v-if="zoom === 100 && pages.length > 1" class="reading-touch-hint">左右滑动翻页</small>
            </div>
            <div v-if="position.error" class="reading-alert" role="alert">
              {{ position.error }}
              <button v-if="position.needsCheck" :disabled="position.checking || position.saving" @click="position.inspect()">
                {{ position.checking ? '查询中…' : '查询账号进度' }}
              </button>
              <button v-if="!position.needsCheck || position.inspected" :disabled="position.saving || position.checking" @click="position.retry()">
                同步当前页
              </button>
            </div>
          </div>
        </section>

        <aside class="reading-notes" aria-label="旁白与作品信息">
          <section v-if="currentPage" class="reading-voice">
            <h2 aria-live="polite" aria-atomic="true">{{ pageLabel }}</h2>
            <p v-if="currentPage.narration" class="reading-narration">{{ currentPage.narration }}</p>
            <p v-else class="reading-help">本页没有旁白文字，可以直接阅读画面。</p>
            <div class="reader-button-row">
              <button class="reading-primary" :disabled="!audio.canRead || audio.status === 'loading'" @click="audio.toggle()">
                <SiteIcon :name="audio.status === 'playing' ? 'pause' : 'play'" />{{ audioLabel }}
              </button>
              <button v-if="audio.status !== 'idle'" @click="audio.stop()">停止</button>
            </div>
            <label class="reading-autoplay">
              <input type="checkbox" :checked="audio.continuous" @change="audio.setContinuous(($event.target as HTMLInputElement).checked)" />
              连续朗读与翻页
            </label>
            <p class="reading-help" role="status">{{ audioHelp }}</p>
            <div v-if="audio.error" class="reading-alert" role="alert">
              {{ audio.error }}
              <button v-if="currentPage.narration" @click="audio.play(true)">使用设备朗读</button>
            </div>
          </section>
          <section class="reading-about">
            <h2>关于这个作品</h2>
            <p v-if="publication.kind === 'video'" class="reading-help">此页面按发布时的分镜展示画面和文字，尚未提供完整视频文件播放。</p>
            <p v-if="publication.summary" class="reading-summary">{{ publication.summary }}</p>
            <div v-if="publication.tags?.length || publication.style || publication.aigcLabel" class="reading-tags">
              <span v-if="publication.aigcLabel" class="reading-aigc">{{ publication.aigcLabel }}</span>
              <span v-for="tag in publication.tags" :key="tag">{{ tag }}</span>
              <span v-if="publication.style">{{ publication.style }}</span>
            </div>
            <div class="reading-author">
              <SiteIcon name="user" :size="20" />
              <div>
                <strong>{{ publication.authorName || '星页创作者' }}</strong>
                <span v-if="data?.authorWorks != null">{{ data.authorWorks }} 个公开作品</span>
                <span v-if="data?.authorOrganization">{{ data.authorOrganization.name }}</span>
              </div>
            </div>
            <NuxtLink v-if="data?.series" :to="`/series/${encodeURIComponent(data.series.id)}`">
              查看《{{ data.series.title }}》系列 <SiteIcon name="arrow-right" :size="18" />
            </NuxtLink>
          </section>
        </aside>
      </div>

      <SiteDialog :open="commentsOpen" title="读者留言" wide :busy="sendingComment" @close="commentsOpen = false">
        <div class="reading-dialog">
          <div v-if="!commentNeedsCheck || commentsLoading || comments.length" class="reading-comment-tools">
            <span v-if="commentsLoading" role="status">正在读取留言…</span>
            <span v-else-if="comments.length">{{ comments.length }} 条留言</span>
            <span v-else-if="!commentsError">还没有留言，可以写下你的阅读感受。</span>
            <button v-if="!commentNeedsCheck" :disabled="commentsLoading || sendingComment" @click="loadComments()">
              {{ commentsLoading ? '加载中…' : '刷新留言' }}
            </button>
          </div>
          <div v-if="comments.length" class="reading-comment-list" :aria-busy="commentsLoading" role="region" aria-label="留言列表" tabindex="0">
            <article v-for="comment in comments" :key="comment.id">
              <div class="reading-comment-meta">
                <strong>{{ comment.userName }}</strong>
                <span v-if="comment.status === 'pending'">仅你可见 · 待审核</span>
                <time :datetime="comment.createdAt">{{ date(comment.createdAt) }}</time>
              </div>
              <p>{{ comment.content }}</p>
            </article>
          </div>
          <form @submit.prevent="addComment">
            <label>
              你的留言（2–300 字）
              <textarea
                v-model="commentText"
                rows="4"
                maxlength="300"
                :disabled="sendingComment || commentNeedsCheck"
                placeholder="写下阅读感受，也请尊重他人的表达。"
              />
            </label>
            <div v-if="commentsError || auth.loadError.value" id="reading-comment-error" class="site-error" role="alert">
              {{ commentsError || auth.loadError.value }}
            </div>
            <p v-if="commentNotice" class="site-help" role="status">{{ commentNotice }}</p>
            <div class="reader-button-row">
              <span class="reading-counter">{{ commentLength }} / 300</span>
              <button
                v-if="commentNeedsCheck"
                ref="commentRefresh"
                type="button"
                :class="{ 'reading-primary': !commentInspected }"
                :aria-describedby="commentsError || auth.loadError.value ? 'reading-comment-error' : undefined"
                :disabled="commentsLoading || sendingComment"
                @click="loadComments()"
              >{{ commentsLoading ? '加载中…' : '刷新留言' }}</button>
              <button
                v-if="commentNeedsCheck && commentInspected"
                ref="commentConfirm"
                class="reading-primary"
                type="button"
                @click="commentNeedsCheck = false; commentsError = ''"
              >
                已核对，允许重新提交
              </button>
              <button
                ref="commentSubmit"
                type="submit"
                :class="{ 'reading-primary': !commentNeedsCheck }"
                :disabled="sendingComment || commentNeedsCheck || commentsLoading"
              >
                <SiteIcon name="send" :size="17" />{{ sendingComment ? '提交中…' : '提交留言' }}
              </button>
            </div>
          </form>
        </div>
      </SiteDialog>

      <SiteDialog :open="reportOpen" title="举报这个作品" :busy="reporting || evidenceUploading" wide @close="reportOpen = false">
        <div class="reading-dialog">
          <p class="site-help">请说明具体问题，证据仅用于核验与处理。</p>
          <fieldset :disabled="reporting || evidenceUploading || reportNeedsCheck || reportChecking">
            <label>
              举报原因
              <select v-model="reportReason">
                <option v-for="reason in ['内容不适合儿童', '疑似侵权', '不当或冒犯性内容', '其他问题']" :key="reason">{{ reason }}</option>
              </select>
            </label>
            <label>
              补充说明（选填，最多 2000 字）
              <textarea v-model="reportDetail" rows="4" maxlength="2000" />
            </label>
            <label>
              证据图片（最多 3 张，每张不超过 10 MB）
              <input type="file" accept="image/png,image/jpeg,image/webp" multiple :disabled="reportEvidence.length >= 3" @change="uploadEvidence" />
            </label>
            <div v-if="reportEvidence.length" class="reading-evidence">
              <div v-for="item in reportEvidence" :key="item.url">
                <img v-media-src="item.url" :alt="item.name" />
                <button type="button" aria-label="移除证据图片" @click="reportEvidence = reportEvidence.filter(e => e.url !== item.url)">移除</button>
              </div>
            </div>
          </fieldset>
          <div v-if="reportError || auth.loadError.value" class="site-error" role="alert">{{ reportError || auth.loadError.value }}</div>
          <p v-if="reportNotice" class="site-help" role="status">{{ reportNotice }}</p>
          <div class="reader-button-row">
            <button :disabled="reportChecking || reporting || evidenceUploading" @click="loadReports()">
              {{ reportChecking ? '查询中…' : '查询我的举报' }}
            </button>
            <button v-if="reportNeedsCheck && reportInspected" @click="reportNeedsCheck = false; reportError = ''">
              已核对，允许重新提交
            </button>
            <button class="reading-primary" :disabled="reporting || evidenceUploading || reportNeedsCheck || reportChecking" @click="submitReport">
              {{ reporting ? '提交中…' : evidenceUploading ? '上传中…' : '提交举报' }}
            </button>
          </div>
          <div v-if="myReports.length" class="reading-report-history">
            <h3>你的举报记录</h3>
            <p v-for="report in myReports" :key="report.id">
              {{ report.reason }} · {{ reportStatuses[report.status] || report.status }} · {{ date(report.createdAt) }}
            </p>
          </div>
          <p v-else-if="reportInspected && !reportNotice" class="site-help" role="status">你还没有举报过这个作品。</p>
        </div>
      </SiteDialog>

      <SiteDialog :open="shareOpen" title="分享作品" :busy="sharing" @close="shareOpen = false">
        <div class="reading-dialog">
          <div class="reading-share-title">
            <img v-if="shareOpen && publication.coverUrl" v-media-src="publication.coverUrl" alt="" />
            <div>
              <strong>{{ publication.title }}</strong>
              <p v-if="publication.authorName" class="site-help">{{ publication.authorName }}</p>
            </div>
          </div>
          <p v-if="configPending" role="status">正在读取分享方式…</p>
          <div v-else-if="configError" class="site-error" role="alert">
            分享配置读取失败。<button @click="refreshConfig()">重新读取</button>
          </div>
          <p v-else-if="!shareEnabled" class="site-help">当前站点未开放作品分享。</p>
          <template v-else>
            <label>
              作品链接
              <input :value="shareURL" readonly @focus="($event.target as HTMLInputElement).select()" />
            </label>
            <div v-if="shareChannels.includes('native') || shareChannels.includes('link')" class="reader-button-row">
              <button v-if="shareChannels.includes('native')" :disabled="sharing || !nativeShareSupported" @click="share(true)">
                <SiteIcon name="share" :size="18" />设备分享
              </button>
              <button v-if="shareChannels.includes('link')" class="reading-primary" :disabled="sharing" @click="share(false)">复制链接</button>
            </div>
            <p v-if="shareError" class="site-help" role="status">{{ shareError }}</p>
            <p v-else-if="!shareChannels.includes('link') && (!nativeShareSupported || !shareChannels.includes('native'))" class="site-help">
              可选中作品链接手动复制。
            </p>
          </template>
        </div>
      </SiteDialog>
    </template>
  </main>
</template>

<style src="../../assets/css/reader.css"></style>
