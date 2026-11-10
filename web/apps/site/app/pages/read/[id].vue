<script setup lang="ts">
import BookCanvas from "~/components/BookCanvas.vue";
import SiteIcon from "~/components/SiteIcon.vue";
import { useSiteApi, useSiteAuth } from "~/composables/useSiteApi";
import type { PublicationDetail, ReadingProgress } from "~/types";

definePageMeta({ layout: "blank" });

const route = useRoute();
const router = useRouter();
const api = useSiteApi();
const auth = useSiteAuth();
const toast = useSiteToast();
const publicationID = String(route.params.id);
const currentIndex = ref(0);
const commentsOpen = ref(false);
const reportOpen = ref(false);
const reportReason = ref("内容不适合儿童");
const reportDetail = ref("");
const reportEvidence = ref<Array<{ url: string; name: string }>>([]);
const evidenceUploading = ref(false);
const commentText = ref("");
const sendingComment = ref(false);
const reporting = ref(false);
const autoPlay = ref(false);
const speaking = ref(false);
const fullscreen = ref(false);
const readerRoot = ref<HTMLElement | null>(null);
const liked = ref(false);
const favorited = ref(false);
const likeCount = ref(0);
const favoriteCount = ref(0);
const viewRecorded = ref(false);
const progressKey = computed(() => `starpage:reader:${publicationID}`);
const progressRestored = ref(false);
let remoteSaveTimer: number | undefined;

const [{ data, error, refresh }, { data: publicConfig }] = await Promise.all([
  useAsyncData(`publication-${publicationID}`, () =>
    api.get<PublicationDetail>(`/api/v1/public/community/publications/${publicationID}`),
  ),
  useAsyncData("public-share-config", () =>
    api.get<{ site: { shareEnabled?: boolean; shareChannels?: string[]; shareMessageTemplate?: string } }>("/api/v1/public/config").catch(() => null),
  ),
]);

const publication = computed(() => data.value?.publication);
const isVideo = computed(() => publication.value?.kind === "video");
const pages = computed(() => publication.value?.pages ?? []);
const currentPage = computed(() => pages.value[currentIndex.value]);
const progress = computed(() => pages.value.length ? ((currentIndex.value + 1) / pages.value.length) * 100 : 0);
const comments = computed(() => data.value?.comments ?? []);
const shareEnabled = computed(() => publicConfig.value?.site.shareEnabled !== false);
const shareChannels = computed(() => publicConfig.value?.site.shareChannels ?? ["native", "link"]);

function saveReturnState() {
  if (!import.meta.client) return;
  try {
    sessionStorage.setItem(`starpage:return:${publicationID}`, JSON.stringify({
      path: route.fullPath,
      page: currentIndex.value,
      scrollY: window.scrollY,
      at: Date.now(),
    }));
  } catch {
    // Return-position memory is optional when storage is unavailable.
  }
}

async function recordView() {
  if (viewRecorded.value) return;
  viewRecorded.value = true;
  await api.post(`/api/public/v1/community/publications/${publicationID}/view`).catch(() => undefined);
}

function changePage(next: number) {
  stopSpeaking();
  currentIndex.value = Math.max(0, Math.min(pages.value.length - 1, next));
  persistProgress();
  if (autoPlay.value) window.setTimeout(() => speakCurrent(), 320);
}

function persistProgress() {
  if (!import.meta.client || !pages.value.length) return;
  writeLocalProgress();
  if (auth.user.value) {
    if (remoteSaveTimer) window.clearTimeout(remoteSaveTimer);
    remoteSaveTimer = window.setTimeout(() => {
      void api.put<ReadingProgress>(`/api/v1/me/reading-progress/${publicationID}`, {
        pageId: pages.value[currentIndex.value]?.id,
        pageIndex: currentIndex.value,
      }).catch(() => undefined);
    }, 500);
  }
}

function writeLocalProgress() {
  if (!import.meta.client || !pages.value.length) return;
  try {
    localStorage.setItem(progressKey.value, JSON.stringify({
      pageID: pages.value[currentIndex.value]?.id,
      index: currentIndex.value,
      total: pages.value.length,
      updatedAt: new Date().toISOString(),
    }));
  } catch {
    // Private browsing can reject storage writes; reading must still work.
  }
}

async function restoreRemoteProgress() {
  if (!import.meta.client || !auth.user.value || !pages.value.length) return;
  try {
    const saved = await api.get<ReadingProgress>(`/api/v1/me/reading-progress/${publicationID}`);
    const pageIndex = pages.value.findIndex((page) => page.id === saved.pageId);
    currentIndex.value = Math.max(0, Math.min(pages.value.length - 1, pageIndex >= 0 ? pageIndex : saved.pageIndex));
    progressRestored.value = true;
    writeLocalProgress();
  } catch {
    // A 404 is expected for a first read or anonymous reader.
  }
}

function restoreProgress() {
  if (!import.meta.client || progressRestored.value || !pages.value.length) return;
  progressRestored.value = true;
  try {
    const saved = JSON.parse(localStorage.getItem(progressKey.value) || "null") as { pageID?: string; index?: number } | null;
    if (!saved) return;
    const pageIndex = saved.pageID ? pages.value.findIndex((page) => page.id === saved.pageID) : -1;
    const fallback = typeof saved.index === "number" ? saved.index : 0;
    currentIndex.value = Math.max(0, Math.min(pages.value.length - 1, pageIndex >= 0 ? pageIndex : fallback));
  } catch {
    // Ignore corrupt or legacy progress records.
  }
}

watchEffect(() => {
  if (data.value) {
    liked.value = data.value.liked;
    favorited.value = data.value.favorited;
    likeCount.value = data.value.publication.likeCount;
    favoriteCount.value = data.value.publication.favoriteCount;
    restoreProgress();
  }
});

watch([currentIndex, pages], () => {
  if (progressRestored.value) {
    persistProgress();
    saveReturnState();
  }
});

function speakCurrent() {
  if (!import.meta.client || !currentPage.value?.narration) return;
  stopSpeaking();
  const utterance = new SpeechSynthesisUtterance(currentPage.value.narration);
  utterance.lang = "zh-CN";
  utterance.rate = 0.92;
  utterance.pitch = 1.02;
  speaking.value = true;
  utterance.onend = () => {
    speaking.value = false;
    if (autoPlay.value && currentIndex.value < pages.value.length - 1) {
      window.setTimeout(() => changePage(currentIndex.value + 1), 480);
    }
  };
  utterance.onerror = () => {
    speaking.value = false;
  };
  window.speechSynthesis.speak(utterance);
}

function stopSpeaking() {
  if (!import.meta.client) return;
  window.speechSynthesis?.cancel();
  speaking.value = false;
}

function toggleAutoPlay() {
  autoPlay.value = !autoPlay.value;
  if (autoPlay.value) speakCurrent();
  else stopSpeaking();
}

async function toggleLike() {
  if (!await requireSiteAuth(`/read/${publicationID}`)) return;
  try {
    const result = await api.post<{ active: boolean; count: number }>(`/api/v1/community/publications/${publicationID}/like`);
    liked.value = result.active;
    likeCount.value = result.count;
  } catch (error) {
    toast.error(formatError(error));
  }
}

async function toggleFavorite() {
  if (!await requireSiteAuth(`/read/${publicationID}`)) return;
  try {
    const result = await api.post<{ active: boolean; count: number }>(`/api/v1/community/publications/${publicationID}/favorite`);
    favorited.value = result.active;
    favoriteCount.value = result.count;
    toast.success(result.active ? "已收藏这本书" : "已取消收藏");
  } catch (error) {
    toast.error(formatError(error));
  }
}

async function share() {
  if (typeof navigator === "undefined") return;
  const template = publicConfig.value?.site.shareMessageTemplate || "我在星页读到《{{title}}》，推荐给你。";
  const text = template
    .replaceAll("{{title}}", publication.value?.title || "")
    .replaceAll("{{author}}", publication.value?.authorName || "");
  const payload = {
    title: publication.value?.title,
    text,
    url: window.location.href,
  };
  if (shareChannels.value.includes("native") && navigator.share) {
    try {
      await navigator.share(payload);
      return;
    } catch {
      // Fall through to copying the link.
    }
  }
  if (shareChannels.value.includes("link")) {
    await navigator.clipboard.writeText(window.location.href);
    toast.success("作品链接已复制");
    return;
  }
  toast.info("当前分享方式需要打开对应应用后粘贴作品链接");
}

async function addComment() {
  const content = commentText.value.trim();
  if (!content) return;
  if (!await requireSiteAuth(`/read/${publicationID}`)) return;
  sendingComment.value = true;
  try {
    await api.post(`/api/v1/community/publications/${publicationID}/comments`, { content });
    commentText.value = "";
    await refresh();
    toast.success("评论已发布");
  } catch (error) {
    toast.error(formatError(error));
  } finally {
    sendingComment.value = false;
  }
}

async function submitReport() {
  if (!await requireSiteAuth(`/read/${publicationID}`)) return;
  reporting.value = true;
  try {
    await api.post("/api/v1/community/reports", {
      publicationId: publicationID,
      reason: reportReason.value,
      detail: reportDetail.value,
      evidence: reportEvidence.value.map((item) => item.url),
    });
    reportOpen.value = false;
    reportDetail.value = "";
    reportEvidence.value = [];
    toast.success("举报已提交，我们会尽快核验");
  } catch (error) {
    toast.error(formatError(error));
  } finally {
    reporting.value = false;
  }
}

async function uploadReportEvidence(event: Event) {
  const input = event.target as HTMLInputElement;
  const files = Array.from(input.files || []).slice(0, Math.max(0, 3 - reportEvidence.value.length));
  if (!files.length) return;
  if (!await requireSiteAuth(`/read/${publicationID}`)) return;
  evidenceUploading.value = true;
  try {
    for (const file of files) {
      const asset = await api.upload<{ url: string; name: string }>("/api/v1/media/uploads", file);
      reportEvidence.value.push({ url: asset.url, name: asset.name });
    }
    toast.success("证据图片已上传，提交举报时会一并保存");
  } catch (error) {
    toast.error(formatError(error));
  } finally {
    evidenceUploading.value = false;
    input.value = "";
  }
}

function removeReportEvidence(url: string) {
  reportEvidence.value = reportEvidence.value.filter((item) => item.url !== url);
}

async function toggleFullscreen() {
  if (!readerRoot.value) return;
  if (!document.fullscreenElement) {
    await readerRoot.value.requestFullscreen?.();
    fullscreen.value = true;
  } else {
    await document.exitFullscreen?.();
    fullscreen.value = false;
  }
}

function onKeydown(event: KeyboardEvent) {
  if (event.key === "ArrowRight") changePage(currentIndex.value + 1);
  if (event.key === "ArrowLeft") changePage(currentIndex.value - 1);
  if (event.key === "Escape" && !document.fullscreenElement) {
    commentsOpen.value = false;
    reportOpen.value = false;
  }
}

function formatError(error: unknown) {
  if (error && typeof error === "object" && "message" in error) return String(error.message);
  return "操作失败，请稍后重试";
}

useSeoMeta({
  title: computed(() => `${publication.value?.title || "阅读作品"} · 星页 StarPage`),
  description: computed(() => publication.value?.summary || "在星页阅读原创绘本。"),
  ogTitle: computed(() => publication.value?.title || "星页原创绘本"),
  ogDescription: computed(() => publication.value?.summary || ""),
  ogImage: computed(() => publication.value?.coverUrl || ""),
});

onMounted(() => {
  void recordView();
  restoreProgress();
  void auth.load().then(() => restoreRemoteProgress());
  window.addEventListener("keydown", onKeydown);
  document.addEventListener("fullscreenchange", () => {
    fullscreen.value = Boolean(document.fullscreenElement);
  });
});

onBeforeUnmount(() => {
  stopSpeaking();
  if (remoteSaveTimer) window.clearTimeout(remoteSaveTimer);
  window.removeEventListener("keydown", onKeydown);
});
</script>

<template>
  <div v-if="error" class="reader-error"><span>✦</span><h1>这个故事暂时无法打开</h1><p>它可能还在审核，或者已经被作者收回。</p><NuxtLink to="/square">回到作品广场</NuxtLink></div>
  <div v-else-if="publication" ref="readerRoot" class="reader-shell" :class="{ speaking }">
    <header class="reader-topbar">
      <button class="reader-back" @click="router.back()"><SiteIcon name="arrow-left" :size="18" /><span>返回广场</span></button>
      <div class="reader-title-block"><span>{{ publication.authorName }}</span><h1>{{ publication.title }}</h1></div>
      <div class="reader-actions">
        <button :class="{ active: liked }" @click="toggleLike"><SiteIcon name="heart" :size="17" /><span>{{ likeCount }}</span></button>
        <button :class="{ active: favorited }" @click="toggleFavorite"><SiteIcon name="bookmark" :size="17" /><span>收藏</span></button>
        <button v-if="shareEnabled" @click="share"><SiteIcon name="share" :size="17" /><span>分享</span></button>
        <button @click="commentsOpen = true"><SiteIcon name="message" :size="17" /><span>{{ comments.length }}</span></button>
        <button @click="toggleFullscreen"><SiteIcon name="maximize" :size="17" /></button>
        <button @click="reportOpen = true" class="reader-more"><SiteIcon name="flag" :size="16" /></button>
      </div>
    </header>

    <div class="reader-stage">
      <button class="reader-arrow reader-arrow-left" :disabled="currentIndex === 0" @click="changePage(currentIndex - 1)"><SiteIcon name="chevron-left" :size="26" /></button>
      <div class="reader-page-wrap">
        <Transition name="page-turn" mode="out-in">
          <div v-if="currentPage" :key="currentPage.id" class="reader-page" :class="`reader-ratio-${currentPage.ratio.replace(':', '-')}`">
            <BookCanvas :page="currentPage" />
            <div class="reader-page-number">{{ currentIndex + 1 }}<span>/ {{ pages.length }}</span></div>
          </div>
        </Transition>
      </div>
      <aside class="reader-side">
        <div class="reader-story-card">
          <p class="public-eyebrow">STORY NOTES</p>
          <span class="chapter-label">{{ isVideo ? `镜头 ${currentIndex + 1}` : currentPage?.kind === "cover" ? "封面" : `第 ${currentIndex + 1} 页` }}</span>
          <blockquote>{{ currentPage?.narration || publication.summary }}</blockquote>
          <div class="reader-narration-controls">
            <button @click="speakCurrent" :class="{ active: speaking }"><span><SiteIcon :name="speaking ? 'pause' : 'play'" :size="17" /></span>{{ speaking ? "正在朗读…" : "朗读这一页" }}</button>
            <label class="reader-autoplay"><input v-model="autoPlay" type="checkbox" @change="toggleAutoPlay" /><span>自动翻页</span></label>
          </div>
          <div class="reader-story-meta"><span>{{ publication.style }}</span><span>{{ publication.ageRange }}</span><span>{{ publication.ratio }}</span><span v-if="isVideo && publication.duration">{{ Math.round(publication.duration) }} 秒</span><span v-if="publication.aigcLabel" class="reader-aigc-label">{{ publication.aigcLabel }}</span></div>
        </div>
        <div class="reader-author-card">
          <span class="reader-author-avatar">{{ publication.authorName.slice(0, 1) }}</span>
          <div><span>创作者</span><strong>{{ publication.authorName }}</strong><small>{{ data?.authorWorks || 1 }} 本公开作品</small><small v-if="data?.authorOrganization" class="reader-org-badge" :style="{ '--org-color': data.authorOrganization.brandColor || '#7a5bd4' }">{{ data.authorOrganization.name }}</small></div>
          <NuxtLink v-if="publication.seriesId && data?.series" :to="`/series/${data.series.id}`">查看系列 <SiteIcon name="arrow-right" :size="13" /></NuxtLink>
        </div>
        <div class="reader-tip"><span>✦</span><p>试着在翻页前停一秒，让孩子猜猜下一页会发生什么。</p></div>
      </aside>
    </div>

    <div class="reader-progress"><i :style="{ width: `${progress}%` }" /></div>
    <footer class="reader-footer">
      <div class="reader-thumbs">
        <button v-for="(page, index) in pages" :key="page.id" :class="{ active: index === currentIndex }" @click="changePage(index)">
          <span :style="{ backgroundImage: page.background ? `url(${page.background})` : undefined, backgroundColor: page.backgroundColor }" />
          <small>{{ index + 1 }}</small>
        </button>
      </div>
      <div class="reader-footer-center"><span class="reader-nav-hint"><kbd>←</kbd><kbd>→</kbd> 翻页</span><span class="reader-title-small">{{ publication.title }}</span></div>
      <button class="reader-next" :disabled="currentIndex >= pages.length - 1" @click="changePage(currentIndex + 1)">下一页 <SiteIcon name="arrow-right" :size="16" /></button>
    </footer>

    <button class="reader-arrow reader-arrow-right" :disabled="currentIndex >= pages.length - 1" @click="changePage(currentIndex + 1)"><SiteIcon name="chevron-right" :size="26" /></button>

    <Transition name="site-fade">
      <aside v-if="commentsOpen" class="reader-comments">
        <header><div><p class="public-eyebrow">READER NOTES</p><h2>读者留言</h2></div><button @click="commentsOpen = false"><SiteIcon name="close" :size="18" /></button></header>
        <div class="comment-list">
          <article v-for="comment in comments" :key="comment.id"><span class="comment-avatar">{{ comment.userName.slice(0, 1) }}</span><div><strong>{{ comment.userName }}</strong><p>{{ comment.content }}</p><small>{{ formatRelative(comment.createdAt) }}</small></div></article>
          <div v-if="!comments.length" class="comment-empty">还没有留言，成为第一个读完的人吧。</div>
        </div>
        <form class="comment-form" @submit.prevent="addComment"><textarea v-model="commentText" rows="3" maxlength="300" placeholder="写下你读完之后想说的话……" /><button :disabled="sendingComment || !commentText.trim()"><SiteIcon name="send" :size="16" /> 发送</button></form>
      </aside>
    </Transition>

    <Transition name="site-fade">
      <div v-if="reportOpen" class="report-overlay" @click.self="reportOpen = false">
        <form class="report-card" @submit.prevent="submitReport"><header><span><SiteIcon name="flag" :size="19" /></span><div><h3>举报这个作品</h3><p>我们会尽快核验并处理。</p></div><button type="button" @click="reportOpen = false"><SiteIcon name="close" :size="18" /></button></header><div class="report-reasons"><label v-for="reason in ['内容不适合儿童', '疑似侵权', '不当或冒犯性内容', '其他问题']" :key="reason"><input v-model="reportReason" type="radio" :value="reason" />{{ reason }}</label></div><textarea v-model="reportDetail" rows="3" placeholder="补充说明（选填）" /><div class="report-evidence-row"><label class="report-evidence-upload"><input type="file" accept="image/*" multiple :disabled="evidenceUploading || reportEvidence.length >= 3" @change="uploadReportEvidence" /><SiteIcon name="plus" :size="15" /> {{ evidenceUploading ? "上传中…" : reportEvidence.length >= 3 ? "最多 3 张证据" : "上传证据图片（选填）" }}</label><span v-for="item in reportEvidence" :key="item.url"><img :src="item.url" :alt="item.name" /><button type="button" aria-label="移除证据" @click="removeReportEvidence(item.url)"><SiteIcon name="close" :size="12" /></button></span></div><button class="public-primary-cta" type="submit" :disabled="reporting || evidenceUploading">{{ reporting ? "提交中…" : "提交举报" }}</button></form>
      </div>
    </Transition>
  </div>
</template>
