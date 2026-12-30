<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, reactive, ref, shallowRef, watch } from "vue";
import { onBeforeRouteLeave, onBeforeRouteUpdate, useRoute, useRouter } from "vue-router";
import { ApiError, createRequestKey, formatApiError } from "@starpage/api-client";

import AppIcon from "../components/AppIcon.vue";
import AppModal from "../components/AppModal.vue";
import ContentRecovery from "../components/ContentRecovery.vue";
import { api } from "../lib/api";
import { useContentOperations, type ContentReceipt } from "../lib/content-operations";
import { watchJob, type JobWatcher } from "../lib/jobs";
import { useSessionStore } from "../stores/session";
import { useToastStore } from "../stores/toast";
import { useVideoExport } from "./video/exports";
import { downloadRecording, recordVideo } from "./video/recording";
import type {
  Job,
  JobEstimate,
  Music,
  Style,
  VideoExportTicket,
  VideoProject,
  VideoShot,
  Voice,
  WorkDetail,
} from "../types";

type AgreementItem = { version: string; title: string; summary: string; effectiveAt: string };
type CatalogVoice = Voice & { enabled?: boolean };

const route = useRoute();
const router = useRouter();
const session = useSessionStore();
const toast = useToastStore();
const contentAction = reactive(useContentOperations({ userID: () => session.user?.id, generation: () => session.generation, storageID: "video-create" }));
const videoReentry = ref(false);
const reentryAgreementVersion = ref("");
const autosavePaused = ref(false);
const requiresCurrentRead = ref(false);
const recoveryNotice = ref("");

const loading = ref(true);
const loadError = ref("");
const catalogError = ref("");
const saveError = ref("");
const actionError = ref("");
const createError = ref("");
const unconfirmed = ref(false);
const observationInterrupted = ref(false);
const generationRequest = ref<{ kind: "script" | "storyboard" | "cover"; shot?: VideoShot } | null>(null);
const generationEstimate = ref<JobEstimate | null>(null);
const estimating = ref(false);
const estimateError = ref("");
const navigating = ref(false);
const themeInput = ref<HTMLTextAreaElement | null>(null);
const coverInput = ref<HTMLInputElement | null>(null);
const creating = ref(false);
const saving = ref(false);
const dirty = ref(false);
const saveOutcome = ref<"unchanged" | "voice-reverted" | "partial">();
const voiceReverted = computed(() => saveOutcome.value === "voice-reverted" || saveOutcome.value === "partial");
const saveStatus = computed(() => {
  if (saving.value) return "保存中…";
  if (saveError.value) return voiceReverted.value ? "已保留原音色，保存尚未完成" : "保存尚未完成";
  if (dirty.value) return autosavePaused.value ? "草稿待手动保存" : "等待自动保存…";
  if (saveOutcome.value === "voice-reverted") return "新音色暂不可用，已保留原设置";
  if (saveOutcome.value === "partial") return "新音色暂不可用，已保留原设置。其他修改已保存";
  return saveOutcome.value === "unchanged" ? "没有新修改" : "进度已保存";
});
const autoSaveReady = ref(false);
const generating = ref(false);
const generateStage = ref("");
const activeJob = ref<Job | null>(null);
const detail = ref<WorkDetail | null>(null);
const project = ref<VideoProject | null>(null);
const step = ref(1);
const workTitle = ref("");
const shots = ref<VideoShot[]>([]);
const voices = ref<Voice[]>([]);
const voiceLoadFailed = ref(false);
const voiceRequest = shallowRef<{ controller: AbortController; result: Promise<CatalogVoice[] | null> }>();
const voiceLoading = computed(() => Boolean(voiceRequest.value));
const music = ref<Music[]>([]);
const styles = ref<Style[]>([]);
const agreements = ref<AgreementItem[]>([]);
const uploadingCover = ref(false);
const playerIndex = ref(0);
const shotElapsed = ref(0);
const filmstrip = ref<HTMLElement | null>(null);
const draggedIndex = ref<number | null>(null);
const dropIndex = ref<number | null>(null);
const mediaRevision = ref(0);
const playing = ref(false);
const narrationEnabled = ref(true);
const playerShell = ref<HTMLElement | null>(null);
const exporting = ref(false);
const exportProgress = ref(0);
const exportStatus = ref("");
let activeWatcher: JobWatcher | null = null;
let playbackToken = 0;
let narrationPaused = false;
let playbackTimer: number | undefined;
let finishPlaybackWait: (() => void) | undefined;
let autosaveTimer: number | undefined;
let applyingProject = false;
let savedState = "";
let saveFlight: Promise<void> | null = null;
let saveFlightScope = "";
let loadVersion = 0;
let estimateVersion = 0;
let disposed = false;
let scopeEpoch = 0;
const currentScope = () => `${session.user?.id || ""}:${session.generation || 0}:${String(route.params.id || "")}:${scopeEpoch}`;
const scopeActive = (scope: string) => !disposed && scope === currentScope();
const videoExport = useVideoExport();
const delivery = videoExport.state;
const recording = ref<{ ticketId: string; blob: Blob; title: string } | null>(null);
const exportMediaRead = shallowRef<AbortController>();
const stopMediaObservation = api.observeMedia?.(() => {
  exportMediaRead.value?.abort();
  recording.value = null;
});
const exportBlocked = computed(() => {
  if (recording.value) return false;
  if (delivery.loading || delivery.checking) return true;
  if (delivery.pending) return !delivery.canRetry;
  return !allShotsReady.value || Boolean(delivery.optionsError);
});
const exportLabel = computed(() => {
  if (exporting.value) return exportStatus.value;
  if (recording.value) return "确认并下载已录制文件";
  if (delivery.canRetry) return "按原请求重试";
  if (delivery.loading) return "读取导出选项…";
  return delivery.server ? "提交 MP4 合成" : "导出视频文件";
});
const busy = computed(() => generating.value || exporting.value || uploadingCover.value || navigating.value);
const locked = computed(() => busy.value || unconfirmed.value || observationInterrupted.value || contentAction.blocked);
const editLocked = computed(() => busy.value || unconfirmed.value || observationInterrupted.value || contentAction.checking || contentAction.needsCheck && !saving.value && !videoReentry.value || videoReentry.value && contentAction.submitting);
const allShotsReady = computed(() => shots.value.length > 0 && readyShots.value.length === shots.value.length);

const form = reactive({
  theme: "",
  genre: "成长故事",
  script: "",
  summary: "",
  moral: "",
  style: "柔光手绘",
  ratio: "16:9",
  voice: "",
  musicId: "",
  musicTitle: "",
  subtitleStyle: "candy",
  subtitleFontSize: 42,
  subtitlePosition: "bottom",
  coverTitle: "",
  coverSubtitle: "",
  coverUrl: "",
});
const startForm = reactive({
  title: "",
  theme: "",
  genre: "成长故事",
  style: "柔光手绘",
  ratio: "16:9",
  agreementAccepted: false,
});

const workId = computed(() => String(route.params.id || ""));
const work = computed(() => detail.value?.work);
// 草稿保留原始引用，选择框只接受本次目录中的音色。
const selectedVoiceId = computed({
  get: () => voices.value.find((voice) => voice.id === form.voice)?.id ?? "",
  set(id: string) {
    if (voices.value.some((voice) => voice.id === id)) form.voice = id;
  },
});
const voicePlaceholder = computed(() => {
  if (voiceLoading.value) return "正在加载音色…";
  if (voiceLoadFailed.value) return "音色待确认";
  if (form.voice) return "原音色不可用";
  return voices.value.length ? "请选择音色" : "暂无可用音色";
});
const readyShots = computed(() => shots.value.filter((shot) => shot.imageUrl));
const firstMissingShot = computed(() => shots.value.findIndex(shot => !shot.imageUrl));
const timeline = computed(() => {
  let end = 0;
  return shots.value.map(shot => {
    const start = end;
    end += Math.max(1, Number(shot.duration) || 4);
    return { shot, start, end };
  });
});
const totalDuration = computed(() => timeline.value[timeline.value.length - 1]?.end ?? 0);
const previewTime = computed(() => (timeline.value[playerIndex.value]?.start ?? 0) + shotElapsed.value);
const currentShot = computed(() => shots.value[playerIndex.value] || shots.value[0] || null);
const frameRatio = computed(() => form.ratio === "9:16" ? 9 / 16 : form.ratio === "1:1" ? 1 : 16 / 9);
const canGenerateScript = computed(() => Boolean(form.theme.trim()) && !generating.value);
const canGenerateStoryboard = computed(() => Boolean(form.script.trim()) && !generating.value);
const agreementVersion = computed(() => agreements.value[0]?.version || "2026-01");
const stepDefs = [
  { index: 1, label: "故事", hint: "文案与旁白", icon: "type" },
  { index: 2, label: "镜头", hint: "画面与时长", icon: "video" },
  { index: 3, label: "封面字幕", hint: "风格与音乐", icon: "image" },
  { index: 4, label: "预览", hint: "播放与导出", icon: "play" },
];
const genres = ["成长故事", "神话", "成语故事", "历史故事", "科普故事"];
const themes = [
  { title: "发光的种子", text: "一颗会发光的种子，乘着风寻找属于自己的屋顶花园" },
  { title: "雨天商店", text: "小狐狸在一家只在雨天营业的商店里，收集人们遗落的愿望" },
  { title: "影子放假", text: "如果影子可以放假一天，它会去哪里？" },
  { title: "旧收音机", text: "外婆的旧收音机里，藏着一段来自海边的夏天" },
  { title: "星星回家", text: "最后一颗星星落进学校操场，孩子们决定送它回家" },
];
const ratios = [
  { value: "16:9", label: "横屏", hint: "1920 × 1080" },
  { value: "9:16", label: "竖屏", hint: "1080 × 1920" },
  { value: "1:1", label: "方形", hint: "1080 × 1080" },
];
const transitions = [
  { value: "fade", label: "淡入淡出" },
  { value: "slide", label: "横向滑动" },
  { value: "zoom", label: "轻微推镜" },
  { value: "none", label: "硬切" },
];
const subtitleStyles = [
  { value: "candy", label: "糖果描边" },
  { value: "minimal", label: "极简留白" },
  { value: "storybook", label: "手账贴纸" },
];
const subtitlePositions = [
  { value: "top", label: "上方" },
  { value: "middle", label: "居中" },
  { value: "bottom", label: "下方" },
];

function clearVoices() {
  voiceRequest.value?.controller.abort();
  voiceRequest.value = undefined;
  voices.value = [];
  voiceLoadFailed.value = false;
}

async function loadVoices() {
  if (!session.user?.id || !project.value || step.value !== 3) return;
  clearVoices();
  const scope = currentScope();
  const controller = new AbortController();
  const result = api.get<CatalogVoice[]>(
    "/api/v1/catalog/voices", undefined, { signal: controller.signal, cache: "no-store" },
  ).catch(() => null);
  voiceRequest.value = { controller, result };
  const catalog = await result;
  if (controller.signal.aborted || !scopeActive(scope)) return;
  voiceRequest.value = undefined;
  if (!Array.isArray(catalog)) {
    voiceLoadFailed.value = true;
    return;
  }
  voices.value = catalog.filter((voice) => {
    if (typeof voice?.id !== "string" || !voice.id.trim() || typeof voice.name !== "string" || !voice.name.trim()) return false;
    if (voice.personal || voice.id.startsWith("vcl_")) {
      return voice.personal === true && voice.enabled === true && /^vcl_[\w-]+$/.test(voice.id);
    }
    return voice.enabled === undefined || voice.enabled === true;
  });
}

function refreshVisibleVoices() {
  if (document.visibilityState === "visible" && step.value === 3) void loadVoices();
}

async function loadCatalogs() {
  if (!session.user?.id) return;
  const scope = currentScope();
  catalogError.value = "";
  const [styleData, musicData, agreementData] = await Promise.allSettled([
    api.get<Style[]>("/api/v1/catalog/styles"),
    api.get<Music[]>("/api/v1/catalog/music"),
    api.get<AgreementItem[]>("/api/v1/me/agreements"),
  ]);
  if (!scopeActive(scope)) return;
  if (styleData.status === "fulfilled") styles.value = styleData.value;
  if (musicData.status === "fulfilled") music.value = musicData.value;
  if (agreementData.status === "fulfilled") agreements.value = agreementData.value;
  if ([styleData, musicData, agreementData].some((result) => result.status === "rejected")) catalogError.value = "部分风格、音乐或协议资料加载失败，请重试获取。";
}

function applyProject(value: VideoProject) {
  applyingProject = true;
  saveOutcome.value = undefined;
  project.value = value;
  step.value = Math.min(4, Math.max(1, value.step || 1));
  shots.value = (value.shots || []).map((shot) => ({ ...shot }));
  Object.assign(form, {
    theme: value.theme || "",
    genre: value.genre || "成长故事",
    script: value.script || "",
    summary: value.summary || "",
    moral: value.moral || "",
    style: value.style || "柔光手绘",
    ratio: value.ratio || "16:9",
    voice: value.voice || "",
    musicId: value.musicId || "",
    musicTitle: value.musicTitle || "",
    subtitleStyle: value.subtitleStyle || "candy",
    subtitleFontSize: value.subtitleFontSize || 42,
    subtitlePosition: value.subtitlePosition || "bottom",
    coverTitle: value.coverTitle || workTitle.value,
    coverSubtitle: value.coverSubtitle || "",
    coverUrl: value.coverUrl || "",
  });
  savedState = videoSnapshot();
  dirty.value = false;
  applyingProject = false;
}

function videoSnapshot() { return JSON.stringify({ title: workTitle.value, project: videoPatch() }); }

function serverVideoSnapshot(value: VideoProject, title: string) {
  return JSON.stringify({ title, project: { step: Math.min(4, Math.max(1, value.step || 1)), theme: value.theme || "", genre: value.genre || "成长故事", script: value.script || "", summary: value.summary || "", moral: value.moral || "", style: value.style || "柔光手绘", ratio: value.ratio || "16:9", voice: value.voice || "", musicId: value.musicId || "", musicTitle: value.musicTitle || "", subtitleStyle: value.subtitleStyle || "candy", subtitleFontSize: value.subtitleFontSize || 42, subtitlePosition: value.subtitlePosition || "bottom", coverTitle: value.coverTitle || title, coverSubtitle: value.coverSubtitle || "", coverUrl: value.coverUrl || "", shots: (value.shots || []).map(shot => ({ ...shot })) } });
}

async function load() {
  const version = ++loadVersion;
  const scope = currentScope(), id = workId.value;
  const selectedId = currentShot.value?.id;
  stopPlayback();
  clearVoices();
  clearDrag();
  if (autosaveTimer) window.clearTimeout(autosaveTimer);
  loading.value = true;
  autoSaveReady.value = false;
  loadError.value = "";
  project.value = null; detail.value = null;
  try {
    if (!session.user?.id) return;
    void loadCatalogs();
    if (!id) return;
    const response = await api.get<WorkDetail>(`/api/v1/works/${encodeURIComponent(id)}`);
    if (!scopeActive(scope) || version !== loadVersion) return;
    if (response.work.type !== "video" || !response.video) {
      throw new Error("该作品不是视频项目");
    }
    detail.value = response;
    workTitle.value = response.work.title;
    applyProject(response.video);
    playerIndex.value = Math.max(0, shots.value.findIndex(shot => shot.id === selectedId));
    saveError.value = "";
    autosavePaused.value = contentAction.needsCheck;
    void videoExport.open(session.user.id, id);
  } catch (error) {
    if (scopeActive(scope) && version === loadVersion) loadError.value = formatApiError(error);
  } finally {
    if (scopeActive(scope) && version === loadVersion) { loading.value = false; autoSaveReady.value = Boolean(project.value); }
  }
}

async function startCreate() {
  if (!session.user?.id || creating.value || unconfirmed.value || contentAction.blocked) return;
  createError.value = "";
  if (!startForm.theme.trim()) {
    createError.value = "先写下视频想讲的故事。";
    themeInput.value?.focus();
    return;
  }
  if (!startForm.agreementAccepted) {
    createError.value = "请先阅读并同意视频服务协议。";
    return;
  }
  creating.value = true;
  const scope = currentScope();
  try {
    const response = await contentAction.start({ operation: "create_video", path: "/api/v1/videos", method: "POST" }, {
      title: startForm.title.trim() || "未命名视频",
      theme: startForm.theme.trim(),
      genre: startForm.genre,
      style: startForm.style,
      ratio: startForm.ratio,
      agreementAccepted: true,
      agreementVersion: agreementVersion.value,
    });
    if (!scopeActive(scope)) return;
    if (!response?.work?.id) { createError.value = contentAction.error; return; }
    await router.replace(`/create/video/${encodeURIComponent(response.work.id)}`);
  } catch (error) {
    if (scopeActive(scope)) createError.value = formatApiError(error);
  } finally {
    if (scopeActive(scope)) creating.value = false;
  }
}

function videoPatch() {
  return {
    step: step.value,
    theme: form.theme,
    genre: form.genre,
    script: form.script,
    summary: form.summary,
    moral: form.moral,
    style: form.style,
    ratio: form.ratio,
    voice: form.voice,
    musicId: form.musicId,
    musicTitle: form.musicTitle,
    subtitleStyle: form.subtitleStyle,
    subtitleFontSize: form.subtitleFontSize,
    subtitlePosition: form.subtitlePosition,
    coverTitle: form.coverTitle,
    coverSubtitle: form.coverSubtitle,
    coverUrl: form.coverUrl,
    shots: shots.value,
  };
}

async function saveVideo(silent = false) {
  if (!workId.value || !autoSaveReady.value || disposed) return;
  const scope = currentScope();
  if (saveFlight && saveFlightScope === scope) {
    await saveFlight;
    if (!scopeActive(scope)) return;
    if (unconfirmed.value || contentAction.needsCheck) throw new Error("上次保存结果未确认，请先查询原请求。");
    return;
  }
  if (saveFlight && saveFlightScope !== scope) { saveFlight = null; saveFlightScope = ""; }
  if (unconfirmed.value || contentAction.blocked) throw new Error("上次保存结果未确认，请先查询原请求。");
  if (autosavePaused.value) throw new Error("本页草稿已保留，请先核对当前版本后手动保存。");
  if (autosaveTimer) window.clearTimeout(autosaveTimer);
  if (!saveFlight) {
    const id = workId.value;
    const previousState = savedState;
    if (!silent && !dirty.value && !saveOutcome.value) saveOutcome.value = "unchanged";
    saving.value = true; saveError.value = "";
    const flight: Promise<void> = (async () => {
      while (scopeActive(scope) && videoSnapshot() !== savedState) {
        const snapshot = videoSnapshot();
        const input = JSON.parse(snapshot) as { title: string; project: ReturnType<typeof videoPatch> };
        if (input.title.trim() && input.title.trim() !== work.value?.title) {
          const result = await contentAction.start({ operation: "patch_work", path: `/api/v1/works/${encodeURIComponent(id)}`, method: "PATCH", workId: id, expectedUpdatedAt: work.value?.updatedAt }, { title: input.title.trim() });
          if (!scopeActive(scope)) return;
          if (!result?.work) throw new Error(contentAction.error || "标题保存结果未确认，请查询原请求。");
          if (detail.value) detail.value.work = result.work;
        }
        // 原引用可以失效。只有本次改选需要等目录刷新并确认仍然可用。
        const { voice, ...otherFields } = input.project;
        const savedVoice = project.value?.voice || "";
        if (voice !== savedVoice && !voices.value.some((item) => item.id === voice)) {
          if (voiceRequest.value) {
            await voiceRequest.value.result;
          } else if (form.voice === voice) {
            form.voice = savedVoice;
            saveOutcome.value = "voice-reverted";
          }
          continue;
        }
        const patch = voice === savedVoice ? otherFields : input.project;
        const receipt = await contentAction.start({ operation: "patch_video", path: `/api/v1/works/${encodeURIComponent(id)}/video`, method: "PATCH", workId: id, expectedUpdatedAt: project.value?.updatedAt }, patch);
        if (!scopeActive(scope)) return;
        const updated = receipt?.video;
        if (!updated) throw new Error(contentAction.error || "视频保存结果未确认，请查询原请求。");
        project.value = updated;
        savedState = snapshot;
        dirty.value = videoSnapshot() !== savedState;
        const current = await api.get<WorkDetail>(`/api/v1/works/${encodeURIComponent(id)}`);
        if (!scopeActive(scope)) return;
        if (!current.video || current.video.updatedAt !== updated.updatedAt) { requiresCurrentRead.value = true; throw new Error("视频又有新的修改。本页草稿已保留，请读取当前版本后手动保存。"); }
        detail.value = current;
      }
      if (scopeActive(scope)) {
        dirty.value = videoSnapshot() !== savedState;
        if (saveOutcome.value === "voice-reverted" && savedState !== previousState) saveOutcome.value = "partial";
      }
    })().catch((error) => {
      if (scopeActive(scope)) { saveError.value = formatApiError(error); dirty.value = true; autosavePaused.value = true; requiresCurrentRead.value = !contentAction.needsCheck; }
      throw error;
    }).finally(() => { if (scopeActive(scope) && saveFlight === flight) { saving.value = false; saveFlight = null; saveFlightScope = ""; } });
    saveFlight = flight; saveFlightScope = scope;
  }
  await saveFlight;
}

async function saveManually() {
  if (contentAction.blocked || unconfirmed.value) return;
  if (requiresCurrentRead.value) { await readCurrentVideoVersions(); return; }
  autosavePaused.value = false;
  recoveryNotice.value = "";
  try { await saveVideo(); } catch { /* 保存错误持续显示在原页。 */ }
}
async function loadServerCopy() {
  if (busy.value || contentAction.blocked || !window.confirm("载入服务器版本会替换当前未保存的修改，请先复制需要保留的文案。继续？")) return;
  await load();
}

async function readCurrentVideoVersions() {
  if (!workId.value || contentAction.blocked) return false;
  const scope = currentScope(), id = workId.value;
  autosavePaused.value = true;
  if (autosaveTimer) window.clearTimeout(autosaveTimer);
  try {
    const current = await api.get<WorkDetail>(`/api/v1/works/${encodeURIComponent(id)}`);
    if (!scopeActive(scope)) return false;
    if (current.work.id !== id || current.work.type !== "video" || !current.video) throw new Error("当前视频版本无法读取");
    if (form.voice === (project.value?.voice || "")) form.voice = current.video.voice || "";
    detail.value = current; project.value = current.video;
    saveOutcome.value = undefined;
    savedState = serverVideoSnapshot(current.video, current.work.title);
    dirty.value = videoSnapshot() !== savedState;
    requiresCurrentRead.value = false; saveError.value = "";
    recoveryNotice.value = "当前版本已读取，本页输入仍然保留。请核对文案、镜头与封面后手动保存；本页不会自动重新写入。";
    return true;
  } catch (error) {
    if (scopeActive(scope)) { saveError.value = formatApiError(error); requiresCurrentRead.value = true; }
    return false;
  }
}

const retryOnCurrentRoute = computed(() => {
  const pending = contentAction.pending;
  return Boolean(pending && (pending.operation === "create_video" && !workId.value || ["patch_work", "patch_video"].includes(pending.operation) && pending.workId === workId.value));
});

async function acceptOriginalVideoReceipt(receipt: ContentReceipt, scope: string) {
  if (!scopeActive(scope)) return;
  videoReentry.value = false;
  if (receipt.operation === "create_video" && !workId.value && receipt.work?.id) {
    await router.replace(`/create/video/${encodeURIComponent(receipt.work.id)}`);
    return;
  }
  if (receipt.workId === workId.value && ["patch_work", "patch_video"].includes(receipt.operation)) {
    await readCurrentVideoVersions();
  } else {
    recoveryNotice.value = "原视频操作已确认。当前页面的草稿保持原样。";
  }
}

async function inspectVideoOperation() {
  const scope = currentScope();
  const receipt = await contentAction.inspect();
  if (scopeActive(scope) && receipt) await acceptOriginalVideoReceipt(receipt, scope);
}

function beginVideoReentry() {
  if (!contentAction.canRetry || !retryOnCurrentRoute.value) return;
  autosavePaused.value = true;
  if (autosaveTimer) window.clearTimeout(autosaveTimer);
  reentryAgreementVersion.value = agreementVersion.value;
  videoReentry.value = true;
  recoveryNotice.value = "请在原视频表单中重新填写上次的资料与镜头，再使用原请求重试。原操作标识和原版本保持一致。";
}

async function retryVideoOperation(reentered = false) {
  const pending = contentAction.pending;
  if (!pending || !contentAction.canRetry || !retryOnCurrentRoute.value) return;
  let body: Record<string, unknown> | undefined;
  if (reentered) {
    if (pending.operation === "create_video") {
      if (!startForm.theme.trim() || !startForm.agreementAccepted) { createError.value = "请重新填写原主题并确认服务协议。"; return; }
      body = { title: startForm.title.trim() || "未命名视频", theme: startForm.theme.trim(), genre: startForm.genre, style: startForm.style, ratio: startForm.ratio, agreementAccepted: true, agreementVersion: reentryAgreementVersion.value };
    } else if (pending.operation === "patch_work") {
      if (!workTitle.value.trim()) { saveError.value = "请重新填写原视频标题。"; return; }
      body = { title: workTitle.value.trim() };
    } else body = JSON.parse(JSON.stringify(videoPatch())) as Record<string, unknown>;
  }
  const scope = currentScope();
  const receipt = await contentAction.retryOriginal(body);
  if (!scopeActive(scope)) return;
  if (!receipt) { saveError.value = contentAction.error; return; }
  await acceptOriginalVideoReceipt(receipt, scope);
}

function abandonVideoOperation() {
  if (!contentAction.canAbandon || !window.confirm("只放弃本页的恢复标识，服务器上的原操作仍可能完成。确认已核对当前视频后继续？")) return;
  if (contentAction.abandon()) {
    videoReentry.value = false; autosavePaused.value = true;
    requiresCurrentRead.value = Boolean(workId.value);
    recoveryNotice.value = "本地恢复标识已清除，当前输入保留。请读取当前视频版本后再决定是否保存。";
  }
}

function scheduleVideoAutosave() {
  if (!autoSaveReady.value || loading.value || applyingProject || !workId.value) return;
  if (!saving.value || form.voice !== (project.value?.voice || "")) saveOutcome.value = undefined;
  dirty.value = videoSnapshot() !== savedState;
  if (autosaveTimer) window.clearTimeout(autosaveTimer);
  if (dirty.value && !busy.value && !unconfirmed.value && !contentAction.blocked && !autosavePaused.value && !videoReentry.value) autosaveTimer = window.setTimeout(() => void autoSaveVideo(), 1200);
}

async function autoSaveVideo() {
  if (!autoSaveReady.value || unconfirmed.value || contentAction.blocked || autosavePaused.value || disposed) return;
  const scope = currentScope();
  try {
    await saveVideo(true);
  } catch {
    if (scopeActive(scope)) dirty.value = true;
  }
}

async function goStep(nextStep: number, shotIndex = nextStep === 4 ? 0 : playerIndex.value) {
  if (videoReentry.value && !editLocked.value) {
    step.value = Math.min(4, Math.max(1, nextStep));
    selectShot(shotIndex);
    return;
  }
  if (!workId.value || locked.value || saving.value) return;
  const previous = step.value;
  const scope = currentScope();
  navigating.value = true;
  try {
    step.value = Math.min(4, Math.max(1, nextStep));
    await saveVideo(true);
    if (!scopeActive(scope)) return;
    selectShot(shotIndex);
    const reducedMotion = window.matchMedia?.("(prefers-reduced-motion: reduce)").matches;
    window.scrollTo({ top: 0, behavior: reducedMotion ? "auto" : "smooth" });
  } catch { if (scopeActive(scope)) step.value = previous; }
  finally { if (scopeActive(scope)) navigating.value = false; }
}

async function runGeneration(kind: "script" | "storyboard" | "cover", shot?: VideoShot) {
  if (!workId.value || locked.value) return;
  const scope = currentScope(), id = workId.value;
  generationRequest.value = { kind, shot };
  const version = ++estimateVersion;
  estimating.value = true; generationEstimate.value = null; estimateError.value = "";
  try {
    const result = await api.post<JobEstimate>("/api/v1/jobs/estimate", { workId: id, capability: "video", prompt: shot?.visual || form.theme, parameters: { stage: shot ? "shot" : kind, shotId: shot?.id, style: form.style, ratio: form.ratio } });
    if (scopeActive(scope) && version === estimateVersion) generationEstimate.value = result;
  } catch (error) { if (scopeActive(scope) && version === estimateVersion) estimateError.value = formatApiError(error); }
  finally { if (scopeActive(scope) && version === estimateVersion) estimating.value = false; }
}

async function confirmGeneration() {
  if (!generationRequest.value || locked.value || estimating.value || !generationEstimate.value?.canRun) return;
  const { kind, shot } = generationRequest.value;
  const scope = currentScope(), id = workId.value;
  generationRequest.value = null;
  generating.value = true;
  actionError.value = ""; activeJob.value = null;
  generateStage.value = shot ? "正在准备镜头画面…" : {
    script: "正在理解故事主题…",
    storyboard: "正在拆分镜头与旁白…",
    cover: "正在准备封面画面…",
  }[kind];
  try {
    await saveVideo(true);
    if (!scopeActive(scope)) return;
    let job: Job;
    if (kind === "script") {
      job = await api.post<Job>(`/api/v1/works/${encodeURIComponent(id)}/video/script/generate`);
    } else if (kind === "storyboard") {
      job = await api.post<Job>(`/api/v1/works/${encodeURIComponent(id)}/video/storyboard/generate`);
    } else if (shot) {
      job = await api.post<Job>(`/api/v1/works/${encodeURIComponent(id)}/video/shots/${encodeURIComponent(shot.id)}/generate`);
      generateStage.value = `正在为「${shot.title}」生成画面…`;
    } else {
      job = await api.post<Job>(`/api/v1/works/${encodeURIComponent(id)}/video/cover/generate`, {
        prompt: `${form.coverTitle || workTitle.value}，${form.theme}，${form.style}，电影感封面`,
      });
    }
    if (!scopeActive(scope)) return;
    activeJob.value = job;
    activeWatcher?.cancel();
    const watcher = watchJob(job.id, (progress) => {
      if (!scopeActive(scope)) return;
      activeJob.value = progress;
      if (kind === "storyboard" && progress.progress > 45) generateStage.value = "正在为每个镜头生成画面…";
      if (shot && progress.progress > 60) generateStage.value = "正在统一角色与光线…";
    });
    activeWatcher = watcher;
    await watcher.promise;
    if (!scopeActive(scope)) return;
    await load();
    if (!scopeActive(scope)) return;
    if (kind === "storyboard") step.value = 2;
    if (!loadError.value) toast.success(shot ? "镜头画面已生成" : kind === "script" ? "视频脚本已生成" : kind === "storyboard" ? "分镜与镜头画面已生成" : "封面已生成");
    try { await session.refreshProfile(); } catch { if (scopeActive(scope)) toast.info("生成已完成，积分余额稍后刷新。"); }
  } catch (error) {
    if (scopeActive(scope)) { actionError.value = formatApiError(error); observationInterrupted.value = Boolean(activeJob.value && ["queued", "running"].includes(activeJob.value.status)); if (error instanceof ApiError && error.commitUnconfirmed) unconfirmed.value = true; }
  } finally {
    if (scopeActive(scope)) { generating.value = false; generateStage.value = ""; activeWatcher = null; }
  }
}

function addShot() {
  if (editLocked.value) return;
  const index = shots.value.length + 1;
  shots.value.push({
    id: `vsh_local_${createRequestKey()}`,
    index,
    title: `镜头 ${String(index).padStart(2, "0")}`,
    narration: "",
    visual: "",
    prompt: "",
    imageUrl: "",
    duration: 4,
    transition: "fade",
    transitionDuration: 0.5,
    subtitle: "",
    status: "draft",
  });
  selectShot(index - 1);
  void autoSaveVideo();
}

function removeShot(index: number) {
  if (editLocked.value) return;
  if (!window.confirm("删除这个镜头？")) return;
  shots.value.splice(index, 1);
  shots.value.forEach((shot, itemIndex) => {
    shot.index = itemIndex + 1;
  });
  selectShot(index);
  void autoSaveVideo();
}

function moveShot(index: number, distance: number) {
  const target = index + distance;
  if (editLocked.value || !distance || !shots.value[index] || !shots.value[target]) return;
  const [shot] = shots.value.splice(index, 1);
  shots.value.splice(target, 0, shot);
  shots.value.forEach((item, itemIndex) => {
    item.index = itemIndex + 1;
  });
  selectShot(target);
  void autoSaveVideo();
}

function clearDrag() {
  draggedIndex.value = null;
  dropIndex.value = null;
}

function dropShot(index: number) {
  const source = draggedIndex.value;
  clearDrag();
  if (source !== null) moveShot(source, index - source);
}

function navigateFrames(event: KeyboardEvent, index: number) {
  const targets: Record<string, number> = {
    ArrowLeft: index - 1, ArrowRight: index + 1, Home: 0, End: shots.value.length - 1,
  };
  if (event.altKey || event.ctrlKey || event.metaKey || !Object.hasOwn(targets, event.key)) return;
  event.preventDefault();
  selectShot(targets[event.key]);
  const button = filmstrip.value?.children.item(playerIndex.value);
  if (button instanceof HTMLElement) button.focus({ preventScroll: true });
}

watch([filmstrip, playerIndex], ([strip, index]) => {
  const button = strip?.children.item(index);
  if (!strip || !(button instanceof HTMLElement)) return;
  // 播放时只移动分镜条，避免把阅读导出设置的用户拉回播放器。
  const left = button.offsetLeft - strip.scrollLeft;
  const right = left + button.offsetWidth;
  if (left < 0 || right > strip.clientWidth) {
    strip.scrollLeft += left - (strip.clientWidth - button.offsetWidth) / 2;
  }
}, { flush: "post" });

async function uploadCover(event: Event) {
  const input = event.target as HTMLInputElement;
  const file = input.files?.[0];
  if (!file || locked.value) return;
  uploadingCover.value = true;
  const scope = currentScope();
  try {
    const asset = await api.upload<{ url: string; name: string }>("/api/v1/media/uploads", file);
    if (!scopeActive(scope)) return;
    form.coverUrl = asset.url;
    await saveVideo(true);
    if (!scopeActive(scope)) return;
    toast.success("视频封面已更新");
  } catch (error) {
    if (scopeActive(scope)) actionError.value = formatApiError(error);
  } finally {
    if (scopeActive(scope)) { uploadingCover.value = false; input.value = ""; }
  }
}

function updateMusic() {
  const selected = music.value.find((item) => item.id === form.musicId);
  form.musicTitle = selected?.title || "";
}

function previewVoice() {
  const text = (form.script || form.summary || form.theme).slice(0, 120);
  if (!text) return;
  if (!window.speechSynthesis) {
    toast.info("当前浏览器暂不支持旁白试听。");
    return;
  }
  speak(text);
}

function speak(text: string) {
  if (typeof window.speechSynthesis === "undefined") return;
  window.speechSynthesis.cancel();
  if (!text) return;
  const utterance = new SpeechSynthesisUtterance(text);
  utterance.lang = "zh-CN";
  utterance.rate = 0.94;
  window.speechSynthesis.speak(utterance);
}

function stopNarration() {
  window.speechSynthesis?.cancel();
  if (narrationPaused) window.speechSynthesis?.resume();
  narrationPaused = false;
}

watch(narrationEnabled, enabled => {
  if (!enabled) stopNarration();
  else if (playing.value) speak(currentShot.value?.narration || "");
});

function stopPlayback(pause = false) {
  playbackToken++;
  playing.value = false;
  if (playbackTimer) {
    window.clearTimeout(playbackTimer);
    playbackTimer = undefined;
  }
  if (!pause) shotElapsed.value = 0;
  if (pause && window.speechSynthesis?.speaking) {
    window.speechSynthesis.pause();
    narrationPaused = true;
  } else {
    stopNarration();
  }
  finishPlaybackWait?.(); finishPlaybackWait = undefined;
}

async function togglePlayback() {
  if (playing.value) {
    stopPlayback(true);
    return;
  }
  if (!shots.value.length) return;
  if (previewTime.value >= totalDuration.value) selectShot(0);
  const token = ++playbackToken;
  playing.value = true;
  for (let index = playerIndex.value; index < shots.value.length; index++) {
    playerIndex.value = index;
    const { shot, start, end } = timeline.value[index];
    if (narrationPaused) {
      window.speechSynthesis?.resume();
      narrationPaused = false;
    } else if (narrationEnabled.value) {
      speak(shot.narration);
    }
    const started = Date.now() - shotElapsed.value * 1000;
    const duration = end - start;
    await new Promise<void>((resolve) => {
      finishPlaybackWait = resolve;
      function tick() {
        shotElapsed.value = Math.min(duration, (Date.now() - started) / 1000);
        const remaining = (duration - shotElapsed.value) * 1000;
        if (remaining > 0) {
          playbackTimer = window.setTimeout(tick, Math.min(100, remaining));
          return;
        }
        playbackTimer = undefined;
        finishPlaybackWait = undefined;
        resolve();
      }
      tick();
    });
    if (token !== playbackToken) return;
    shotElapsed.value = 0;
  }
  selectShot(0);
}

function selectShot(index: number) {
  stopPlayback();
  playerIndex.value = Math.max(0, Math.min(index, shots.value.length - 1));
}

function seekPreview(event: Event) {
  const seconds = (event.target as HTMLInputElement).valueAsNumber;
  const index = timeline.value.findIndex(frame => seconds < frame.end);
  selectShot(index < 0 ? shots.value.length - 1 : index);
  shotElapsed.value = seconds - (timeline.value[playerIndex.value]?.start ?? 0);
}

async function toggleFullscreen() {
  if (!playerShell.value) return;
  try {
    if (document.fullscreenElement) await document.exitFullscreen();
    else if (playerShell.value.requestFullscreen) await playerShell.value.requestFullscreen();
    else actionError.value = "此浏览器暂不支持全屏，可继续在页面预览。";
  } catch { actionError.value = "浏览器未能进入全屏，可继续在页面预览。"; }
}

function formatDuration(value: number) {
  const tenths = Math.max(0, Math.round(value * 10));
  const seconds = Math.floor(tenths / 10);
  return `${Math.floor(seconds / 60)}:${String(seconds % 60).padStart(2, "0")}.${tenths % 10}`;
}

async function confirmRecording(scope: string) {
  const pending = recording.value;
  if (!pending) return;
  exportStatus.value = "正在确认文件…";
  try {
    if (pending.ticketId) {
      const prefix = `/api/v1/works/${encodeURIComponent(workId.value)}/video/export-ticket`;
      const result = await api.post<{ ticketId: string; completedAt: string }>(`${prefix}/${encodeURIComponent(pending.ticketId)}/complete`);
      if (result?.ticketId !== pending.ticketId || !Number.isFinite(Date.parse(result.completedAt))) {
        throw new Error("导出回执不完整，请再次确认。");
      }
    }
  } catch (error) {
    if (scopeActive(scope) && error instanceof ApiError && !error.commitUnconfirmed &&
        [400, 403, 404, 409, 410, 422].includes(error.status)) {
      recording.value = null;
    }
    throw error;
  }
  if (!scopeActive(scope) || pending !== recording.value) return;
  const extension = downloadRecording(pending.blob, pending.title);
  recording.value = null;
  exportProgress.value = 100;
  exportStatus.value = "视频已生成";
  toast.success(`视频已导出为 ${extension}`);
}

async function recordLocally(scope: string, id: string) {
  const controller = new AbortController();
  exportMediaRead.value = controller;
  try {
    const url = `/api/v1/works/${encodeURIComponent(id)}/video/export-ticket`;
    const ticket = await api.post<VideoExportTicket>(url, undefined, { signal: controller.signal }).catch(error => {
      if (controller.signal.aborted) throw new Error("本次导出已停止。");
      throw error;
    });
    if (!scopeActive(scope)) return;
    if (controller.signal.aborted) throw new Error("本次导出已停止。");
    const ticketId = typeof ticket?.ticketId === "string" ? ticket.ticketId.trim() : "";
    if (!ticket?.allowed || !ticket.project || !ticket.shots?.length || (!ticketId && !delivery.legacyTicket)) {
      throw new Error("未取得完整的导出票据，请稍后重试。");
    }
    if (ticket.project.workId !== id || ticket.project.ownerId !== session.user?.id ||
        ticket.project.updatedAt !== project.value?.updatedAt) {
      throw new Error("项目已更新，请核对最新版本后导出。");
    }
    exportStatus.value = "正在准备镜头与封面…";
    const title = workTitle.value;
    const blob = await recordVideo(ticket, title, controller, (progress, retrying) => {
      if (!scopeActive(scope)) return;
      exportProgress.value = progress;
      const stage = retrying ? "首选编码未生成文件，正在切换编码重录" : "正在合成画面";
      exportStatus.value = progress === 100 ? "正在生成本地文件…" : `${stage} · ${progress}%`;
    });
    if (scopeActive(scope)) recording.value = { ticketId, title, blob };
  } finally {
    if (exportMediaRead.value === controller) exportMediaRead.value = undefined;
  }
  if (scopeActive(scope)) await confirmRecording(scope);
}

async function exportVideo() {
  if (!workId.value || locked.value || exportBlocked.value) return;
  const scope = currentScope(), id = workId.value;
  exporting.value = true;
  actionError.value = "";
  stopPlayback();
  exportProgress.value = 0;
  exportStatus.value = "正在检查导出权益…";
  try {
    if (recording.value) {
      await confirmRecording(scope);
      return;
    }
    if (!delivery.pending) await saveVideo(true);
    if (!scopeActive(scope)) return;
    if (delivery.server || delivery.pending) {
      exportStatus.value = "正在提交 MP4 合成任务…";
      await videoExport.submit(delivery.pending?.expectedUpdatedAt || project.value?.updatedAt || "");
    } else {
      await recordLocally(scope, id);
    }
  } catch (error) {
    if (!scopeActive(scope)) return;
    exportStatus.value = "导出未完成";
    actionError.value = formatApiError(error);
  } finally {
    if (scopeActive(scope)) exporting.value = false;
  }
}

async function reconnectGeneration() {
  if (!activeJob.value || generating.value) return;
  const scope = currentScope();
  generating.value = true; observationInterrupted.value = false; actionError.value = "";
  activeWatcher?.cancel();
  const watcher = watchJob(activeJob.value.id, (job) => { if (scopeActive(scope)) activeJob.value = job; });
  activeWatcher = watcher;
  try { await watcher.promise; if (scopeActive(scope)) await load(); }
  catch (error) { if (scopeActive(scope)) { actionError.value = formatApiError(error); observationInterrupted.value = Boolean(activeJob.value && ["queued","running"].includes(activeJob.value.status)); } }
  finally { if (scopeActive(scope) && activeWatcher === watcher) { generating.value = false; activeWatcher = null; } }
}
async function saveAndExit() { const scope = currentScope(); try { await saveVideo(true); if (scopeActive(scope)) await router.push('/works'); } catch { /* 留在页面处理保存错误。 */ } }
function beforeUnload(event: BeforeUnloadEvent) { if (dirty.value || saving.value || exporting.value || recording.value || contentAction.needsCheck) { event.preventDefault(); event.returnValue = ""; } }
async function beforeNavigate(to?: { params?: Record<string, unknown>; path?: string }) {
  if (contentAction.needsCheck) return Boolean(contentAction.pending?.workId && String(to?.params?.id || "") === contentAction.pending.workId);
  if (unconfirmed.value && !dirty.value && !saving.value && to?.path === "/jobs") return true;
  if (autosavePaused.value && !dirty.value && !saving.value && !unconfirmed.value && !busy.value) return true;
  if (!project.value) return true;
  if (busy.value) { actionError.value = "请等待当前操作结束后再离开。"; return false; }
  if (recording.value && !window.confirm("录制文件还在本页，离开后需要重新录制。确认离开？")) return false;
  try { await saveVideo(true); return true; } catch { return false; }
}

watch(() => [session.user?.id, session.generation, route.params.id], () => {
  scopeEpoch++; loadVersion++; estimateVersion++;
  activeWatcher?.cancel(); activeWatcher = null;
  exportMediaRead.value?.abort();
  exportMediaRead.value = undefined;
  recording.value = null;
  videoExport.reset();
  stopPlayback();
  if (autosaveTimer) window.clearTimeout(autosaveTimer); autosaveTimer = undefined;
  applyingProject = true;
  savedState = ""; saveFlight = null; saveFlightScope = ""; dirty.value = false; autoSaveReady.value = false;
  project.value = null; detail.value = null; shots.value = []; workTitle.value = ""; step.value = 1;
  creating.value = false; saving.value = false; navigating.value = false; generating.value = false; uploadingCover.value = false; exporting.value = false;
  activeJob.value = null; generationRequest.value = null; generationEstimate.value = null; estimating.value = false; observationInterrupted.value = false; unconfirmed.value = false;
  videoReentry.value = false; autosavePaused.value = true; requiresCurrentRead.value = false; recoveryNotice.value = ""; reentryAgreementVersion.value = "";
  saveError.value = ""; actionError.value = ""; createError.value = ""; estimateError.value = ""; generateStage.value = ""; exportProgress.value = 0; exportStatus.value = "";
  styles.value = []; music.value = []; agreements.value = [];
  Object.assign(form, { theme: "", genre: "成长故事", script: "", summary: "", moral: "", style: "柔光手绘", ratio: "16:9", voice: "", musicId: "", musicTitle: "", subtitleStyle: "candy", subtitleFontSize: 42, subtitlePosition: "bottom", coverTitle: "", coverSubtitle: "", coverUrl: "" });
  Object.assign(startForm, { title: "", theme: "", genre: "成长故事", style: "柔光手绘", ratio: "16:9", agreementAccepted: false });
  applyingProject = false;
  contentAction.restore(); void load();
}, { flush: "sync" });
watch([step, () => project.value?.workId], loadVoices);
watch([form, shots, workTitle, step], scheduleVideoAutosave, { deep: true, flush: "sync" });
onBeforeRouteLeave(beforeNavigate); onBeforeRouteUpdate(beforeNavigate);
onMounted(() => {
  window.addEventListener("beforeunload", beforeUnload);
  document.addEventListener("visibilitychange", refreshVisibleVoices);
  contentAction.restore();
  void load();
});
onBeforeUnmount(() => {
  disposed = true; scopeEpoch++; loadVersion++; estimateVersion++; contentAction.reset();
  clearVoices();
  document.removeEventListener("visibilitychange", refreshVisibleVoices);
  exportMediaRead.value?.abort();
  recording.value = null;
  videoExport.reset();
  stopMediaObservation?.();
  window.removeEventListener("beforeunload", beforeUnload);
  activeWatcher?.cancel();
  stopPlayback();
  if (autosaveTimer) window.clearTimeout(autosaveTimer);
});
</script>

<template>
  <div v-if="recoveryNotice" class="creation-error video-recovery-note" role="status">
    <span>{{ recoveryNotice }}</span>
    <template v-if="videoReentry">
      <label v-if="contentAction.pending?.operation === 'create_video'" class="field">
        <span>原服务协议版本</span>
        <input v-model="reentryAgreementVersion" aria-label="原服务协议版本" />
      </label>
      <button class="secondary-button" :disabled="contentAction.checking || contentAction.submitting" @click="videoReentry = false">
        返回原请求核对
      </button>
      <button class="primary-button" :disabled="!contentAction.canRetry || contentAction.submitting" @click="retryVideoOperation(true)">
        {{ contentAction.submitting ? '正在提交原请求…' : '使用原请求重试' }}
      </button>
    </template>
  </div>
  <div v-if="loading" class="video-loading" role="status" aria-busy="true" aria-label="正在加载视频项目">
    <div class="skeleton video-loading-head" />
    <div class="video-loading-grid"><div class="skeleton" /><div class="skeleton" /></div>
  </div>
  <div v-else-if="loadError" class="page-load-error" role="alert">
    <AppIcon name="video" :size="32" />
    <strong>视频项目暂时无法加载</strong>
    <p>{{ loadError }}</p>
    <button class="secondary-button" @click="load">重新加载</button>
    <RouterLink to="/works" class="ghost-button">返回作品</RouterLink>
  </div>
  <div v-else-if="!workId" class="video-start-page">
    <section class="video-start-copy">
      <div>
        <h2>创作视频</h2>
        <p>写下故事主题，安排每个镜头的画面、旁白和字幕。</p>
      </div>
      <div class="video-start-art" aria-hidden="true" />
      <div class="video-start-steps">
        <span v-for="item in stepDefs" :key="item.index">
          <AppIcon :name="item.icon" :size="18" />{{ item.hint }}
        </span>
      </div>
      <div class="video-start-note">
        <AppIcon name="shield" :size="17" /> 所有公开视频都需要内容审核，并使用 AIGC 标识。
      </div>
    </section>

    <section class="video-start-form" :inert="creating || contentAction.needsCheck && !videoReentry" :aria-busy="creating">
      <div class="video-start-form-head"><h3>设定你的短片</h3><AppIcon name="video" :size="22" /></div>
      <p v-if="createError" class="creation-error" role="alert">{{ createError }}</p>
      <RouterLink v-if="unconfirmed" class="secondary-button" to="/works">到作品列表核对创建结果</RouterLink>
      <div v-if="catalogError" class="creation-error" role="alert">
        <span>{{ catalogError }}</span>
        <button class="text-button" @click="loadCatalogs">重新加载资料</button>
      </div>
      <label class="field">
        <span>视频标题 <small class="field-hint">可以之后再改</small></span>
        <input v-model="startForm.title" maxlength="40" placeholder="给这支视频一个名字" />
      </label>
      <div class="video-theme-field">
        <label class="field">
          <span>想讲什么？<small class="field-hint" aria-hidden="true">{{ startForm.theme.length }} / 1500</small></span>
          <textarea ref="themeInput" v-model="startForm.theme" rows="4" maxlength="1500" required
            placeholder="例如：一颗会发光的种子乘着风穿过城市，最后落在屋顶花园……" />
        </label>
        <div class="example-prompt-row">
          <span>示例主题</span>
          <button v-for="theme in themes.slice(0, 3)" :key="theme.title" :title="theme.text"
            @click="startForm.theme = theme.text; themeInput?.focus()">{{ theme.title }}</button>
        </div>
      </div>
      <div class="video-start-grid">
        <label class="field">
          <span>故事类型</span>
          <select v-model="startForm.genre"><option v-for="genre in genres" :key="genre">{{ genre }}</option></select>
        </label>
        <label class="field">
          <span>画面风格</span>
          <select v-model="startForm.style">
            <option v-if="!styles.some(style => style.name === startForm.style)">{{ startForm.style }}</option>
            <option v-for="style in styles" :key="style.id" :value="style.name">{{ style.name }}</option>
          </select>
        </label>
      </div>
      <div class="ratio-picker video-ratio-picker" role="group" aria-label="视频尺寸">
        <span>视频尺寸</span>
        <div>
          <button v-for="ratio in ratios" :key="ratio.value" :aria-pressed="startForm.ratio === ratio.value"
            :class="{ active: startForm.ratio === ratio.value }" @click="startForm.ratio = ratio.value">
            <i :class="'ratio-' + ratio.value.replace(':', '-')" aria-hidden="true" />
            <strong>{{ ratio.label }} {{ ratio.value }}</strong>
            <small>{{ ratio.hint }}</small>
          </button>
        </div>
      </div>
      <label class="video-agreement">
        <input v-model="startForm.agreementAccepted" type="checkbox" />
        <span>我已阅读并同意《视频服务协议》《AIGC 内容规范》，并确认不使用他人肖像、声音或受版权保护素材进行未授权创作。</span>
      </label>
      <div>
        <button class="start-button" :disabled="creating || !startForm.agreementAccepted || unconfirmed || contentAction.blocked" @click="startCreate">
          <AppIcon name="video" :size="18" />{{ creating ? "正在创建…" : "开始视频创作" }}
        </button>
        <p class="start-cost">创建免费 · 脚本、分镜与镜头画面按生成任务计费</p>
      </div>
    </section>
  </div>

  <div v-else-if="work && project" class="video-shell" :style="{ '--frame-ratio': frameRatio }">
    <header class="video-topbar">
      <button class="wizard-back" @click="router.push('/works')">
        <AppIcon name="chevron-left" :size="18" /> 我的作品
      </button>
      <input v-model="workTitle" class="video-title-input" :disabled="editLocked" maxlength="40" aria-label="视频标题" />
      <span class="video-save-state" role="status" :class="{ pending: dirty || saving || voiceReverted, failed: saveError, 'voice-reverted': voiceReverted }">
        {{ saveStatus }}
      </span>
      <div class="video-top-actions">
        <span class="balance-note"><span class="points-gem">✦</span>{{ session.formattedBalance }} 积分</span>
        <button class="secondary-button" :disabled="saving || locked" @click="saveManually">
          <AppIcon name="save" :size="16" /> 保存
        </button>
        <button class="primary-button" :disabled="locked || saving" @click="goStep(4)">
          预览 <AppIcon name="play" :size="16" />
        </button>
      </div>
    </header>
    <div v-if="saveError || actionError" class="creation-error" role="alert">
      <span>{{ saveError || actionError }}</span>
      <button v-if="requiresCurrentRead && !contentAction.needsCheck" class="secondary-button" :disabled="saving || busy" @click="readCurrentVideoVersions">读取当前版本并保留草稿</button>
      <button v-else-if="saveError && !contentAction.needsCheck" class="secondary-button" :disabled="saving || busy" @click="saveManually">重试保存</button>
      <RouterLink v-if="unconfirmed" class="secondary-button" to="/jobs">到任务中心核对生成</RouterLink>
      <button v-if="observationInterrupted" class="secondary-button" @click="reconnectGeneration">重新连接任务</button>
    </div>
    <div v-if="catalogError" class="creation-error" role="alert">
      <span>{{ catalogError }}</span>
      <button class="secondary-button" @click="loadCatalogs">重试资料加载</button>
    </div>

    <nav class="video-progress" aria-label="视频创作步骤">
      <button v-for="item in stepDefs" :key="item.index" :disabled="busy || saving || locked && !videoReentry"
        :aria-current="step === item.index ? 'step' : undefined" :class="{ active: step === item.index }" @click="goStep(item.index)">
        <span class="step-node"><AppIcon :name="item.icon" :size="18" /></span>
        <span><strong>{{ item.label }}</strong><small>{{ item.hint }}</small></span>
      </button>
    </nav>

    <div v-if="generating || activeJob" class="wizard-job-banner video-job-banner" role="status">
      <span class="job-orbit"><AppIcon name="sparkles" :size="17" /></span>
      <div>
        <strong>{{ generateStage || "视频生成任务" }}</strong>
        <span v-if="activeJob">{{ activeJob.stage || activeJob.status }}</span>
      </div>
      <template v-if="activeJob">
        <div class="job-progress-track"><i :style="{ width: activeJob.progress + '%' }" /></div>
        <b>{{ activeJob.progress }}%</b>
        <RouterLink :to="{ path: '/jobs', query: { job: activeJob.id } }" target="_blank" rel="noopener noreferrer">查看任务</RouterLink>
      </template>
    </div>

    <div v-if="exporting" class="video-export-status" role="status">
      <span>{{ exportStatus }}</span>
      <button v-if="exportMediaRead" class="secondary-button" @click="exportMediaRead.abort()">停止导出</button>
    </div>
    <div class="video-body" :inert="editLocked">
      <section v-if="step === 1" class="video-panel video-story-step">
        <div class="video-panel-head">
          <div>
            <h3>故事与旁白</h3>
            <p>可以直接写旁白，也可根据主题生成初稿。换行标记分镜断点。</p>
          </div>
        </div>
        <div class="video-script-layout">
          <div class="video-script-main">
            <div class="video-theme-card">
              <label for="video-theme">视频主题</label>
              <textarea id="video-theme" ref="themeInput" v-model="form.theme" rows="3" maxlength="1500"
                aria-label="视频主题" placeholder="写下主题、角色或你脑海中的一个镜头……" />
              <div>
                <span>{{ form.theme.length }} / 1500</span>
                <button :disabled="!canGenerateScript || locked" title="生成视频文案" @click="runGeneration('script')">
                  <AppIcon name="sparkles" :size="16" />{{ form.script ? "重新生成文案" : "AI 生成文案" }}
                </button>
              </div>
            </div>
            <div class="example-prompt-row video-example-row">
              <span>示例主题</span>
              <button v-for="theme in themes" :key="theme.title" :title="theme.text"
                @click="form.theme = theme.text; themeInput?.focus()">{{ theme.title }}</button>
            </div>
            <div class="video-script-editor">
              <div class="video-block-head">
                <label for="video-script">旁白文案</label>
                <small>{{ form.script.replace(/\s/g, "").length }} 字</small>
              </div>
              <textarea id="video-script" v-model="form.script" rows="10" aria-label="视频旁白文案"
                placeholder="在这里写旁白，或修改 AI 生成的初稿。" />
            </div>
          </div>
          <aside class="video-story-aside">
            <label class="field compact">
              <span>故事类型</span>
              <input v-if="videoReentry" v-model="form.genre" aria-label="原视频故事类型" />
              <select v-else v-model="form.genre">
                <option v-if="!genres.includes(form.genre)">{{ form.genre }}</option>
                <option v-for="genre in genres" :key="genre">{{ genre }}</option>
              </select>
            </label>
            <label class="field compact">
              <span>画面风格</span>
              <input v-if="videoReentry" v-model="form.style" aria-label="原视频画风" />
              <select v-else v-model="form.style">
                <option v-if="!styles.some(style => style.name === form.style)">{{ form.style }}</option>
                <option v-for="style in styles" :key="style.id" :value="style.name">{{ style.name }}</option>
              </select>
            </label>
            <label class="field compact">
              <span>视频尺寸</span>
              <select v-model="form.ratio">
                <option v-for="ratio in ratios" :key="ratio.value" :value="ratio.value">{{ ratio.label }} · {{ ratio.hint }}</option>
              </select>
            </label>
            <label class="field compact">
              <span>故事梗概</span>
              <textarea v-model="form.summary" rows="4" placeholder="一句话说明这支视频" />
            </label>
            <label class="field compact">
              <span>想留下的余味</span>
              <textarea v-model="form.moral" rows="3" placeholder="看完以后，希望观众记住什么？" />
            </label>
          </aside>
        </div>
        <div class="video-foot-actions">
          <span>{{ shots.length ? '已有 ' + shots.length + ' 个镜头' : '下一步可以手动添加镜头或智能分镜' }}</span>
          <button class="primary-button" :disabled="saving" @click="goStep(2)">
            下一步：镜头 <AppIcon name="chevron-right" :size="16" />
          </button>
        </div>
      </section>

      <section v-else-if="step === 2" class="video-panel video-shots-step">
        <div class="video-panel-head">
          <div>
            <h3>镜头与画面</h3>
            <p v-if="shots.length">{{ shots.length }} 个镜头 · 画面就绪 {{ readyShots.length }} / {{ shots.length }} · 总时长 {{ formatDuration(totalDuration) }}</p>
            <p v-else>可以逐个添加镜头，也可以按旁白拆分画面。</p>
          </div>
          <div class="video-head-buttons">
            <button class="secondary-button" @click="addShot"><AppIcon name="plus" :size="16" /> 添加镜头</button>
            <button class="primary-button" :disabled="!canGenerateStoryboard || locked" @click="runGeneration('storyboard')">
              <AppIcon name="sparkles" :size="16" />{{ shots.length ? "重新智能分镜" : "智能生成分镜" }}
            </button>
          </div>
        </div>
        <div v-if="currentShot" class="video-shot-list">
          <div class="video-strip-head">
            <strong>分镜条</strong>
            <span>用方向键切换，拖动或用按钮排序</span>
          </div>
          <div ref="filmstrip" class="video-frames" role="group" aria-label="分镜条">
            <button v-for="({ shot, start }, index) in timeline" :key="shot.id"
              :class="{ active: index === playerIndex, moving: index === draggedIndex, target: index === dropIndex }"
              :aria-pressed="index === playerIndex" :tabindex="index === playerIndex ? 0 : -1"
              :title="shot.title" :draggable="!editLocked && shots.length > 1"
              @click="selectShot(index)" @keydown="navigateFrames($event, index)"
              @dragstart="draggedIndex = index" @dragover.prevent="dropIndex = draggedIndex === null ? null : index"
              @drop.prevent="dropShot(index)" @dragend="clearDrag">
              <span class="video-frame-image" v-media-background="shot.imageUrl">
                <AppIcon v-if="!shot.imageUrl" name="image" :size="20" />
                <span class="video-frame-number">{{ index + 1 }}</span>
                <span class="video-frame-length">{{ shot.duration }} 秒</span>
              </span>
              <strong>{{ shot.title || '未命名镜头' }}</strong>
              <small>{{ formatDuration(start) }}{{ shot.imageUrl ? '' : ' · 缺画面' }}</small>
            </button>
          </div>

          <article class="video-shot-card">
            <div class="video-shot-visual">
              <div class="video-shot-toolbar">
                <div class="video-shot-index">
                  <span>镜头 {{ playerIndex + 1 }}</span>
                  <small>{{ formatDuration(timeline[playerIndex].start) }} – {{ formatDuration(timeline[playerIndex].end) }}</small>
                </div>
                <div class="video-shot-actions">
                  <button :disabled="playerIndex === 0" aria-label="上移镜头" title="上移镜头" @click="moveShot(playerIndex, -1)">
                    <AppIcon name="chevron-left" :size="18" />
                  </button>
                  <button :disabled="playerIndex === shots.length - 1" aria-label="下移镜头" title="下移镜头" @click="moveShot(playerIndex, 1)">
                    <AppIcon name="chevron-right" :size="18" />
                  </button>
                  <button class="danger" aria-label="删除镜头" title="删除镜头" @click="removeShot(playerIndex)">
                    <AppIcon name="trash" :size="17" />
                  </button>
                </div>
              </div>
              <div class="video-monitor">
                <div :key="mediaRevision" v-media-background="currentShot.imageUrl" class="video-shot-cover video-media">
                  <span v-if="!currentShot.imageUrl" class="video-shot-placeholder">
                    <AppIcon name="image" :size="28" />等待画面
                  </span>
                  <span class="video-media-loading" role="status">正在加载画面…</span>
                  <button class="video-media-retry" @click="mediaRevision++">画面加载失败，重试</button>
                </div>
              </div>
              <button class="video-shot-generate" :disabled="locked" @click="runGeneration('cover', shots[playerIndex])">
                <AppIcon name="wand" :size="16" /> {{ currentShot.imageUrl ? "重绘画面" : "生成画面" }}
              </button>
            </div>
            <div class="video-shot-content">
              <div class="video-shot-title">
                <input v-model="currentShot.title" :aria-label="'第 ' + (playerIndex + 1) + ' 镜头标题'" placeholder="镜头标题" />
                <span class="badge" :class="currentShot.imageUrl ? 'success' : 'draft'">{{ currentShot.imageUrl ? "画面就绪" : "草稿" }}</span>
              </div>
              <label class="field compact">
                <span>旁白台词</span>
                <textarea v-model="currentShot.narration" rows="2" placeholder="这一刻要读出的旁白……" />
              </label>
              <label class="field compact">
                <span>画面提示</span>
                <textarea v-model="currentShot.visual" rows="2" placeholder="镜头、构图、光线和角色动作" />
              </label>
              <label class="field compact">
                <span>字幕</span>
                <input v-model="currentShot.subtitle" placeholder="默认使用旁白" />
              </label>
              <div class="video-shot-settings">
                <label class="field compact">
                  <span>时长 <b>{{ currentShot.duration }} 秒</b></span>
                  <input v-model.number="currentShot.duration" type="range" min="1" max="30" step="0.5" />
                </label>
                <label class="field compact">
                  <span>转场</span>
                  <select v-model="currentShot.transition">
                    <option v-for="transition in transitions" :key="transition.value" :value="transition.value">{{ transition.label }}</option>
                  </select>
                </label>
                <label class="field compact">
                  <span>转场时长 <b>{{ currentShot.transition === 'none' ? '硬切' : (currentShot.transitionDuration || 0.5) + ' 秒' }}</b></span>
                  <input v-model.number="currentShot.transitionDuration" type="range" min="0.2" max="1.5" step="0.1" :disabled="currentShot.transition === 'none'" />
                </label>
              </div>
            </div>
          </article>
        </div>
        <div v-else class="empty-state video-empty">
          <AppIcon name="video" :size="32" />
          <strong>{{ canGenerateStoryboard ? '文案已就绪，可以拆分镜头' : '还没有镜头' }}</strong>
          <p>{{ canGenerateStoryboard ? '点击「智能生成分镜」，按文案生成旁白、画面和时长。' : '点击「添加镜头」手动编排，或返回故事填写旁白后使用智能分镜。' }}</p>
        </div>
        <div class="video-foot-actions">
          <button class="ghost-button" :disabled="saving" @click="goStep(1)"><AppIcon name="chevron-left" :size="16" /> 返回故事</button>
          <button class="primary-button" :disabled="saving" @click="goStep(3)">下一步：封面字幕 <AppIcon name="chevron-right" :size="16" /></button>
        </div>
      </section>

      <section v-else-if="step === 3" class="video-panel video-cover-step">
        <div class="video-panel-head">
          <div>
            <h3>封面与字幕</h3>
            <p>旁白音色随草稿保存。本机朗读使用浏览器的声音，成片音轨在预览页选择。</p>
          </div>
          <button class="secondary-button" :disabled="locked" @click="runGeneration('cover')">
            <AppIcon name="sparkles" :size="16" /> AI 生成封面
          </button>
        </div>
        <div class="video-cover-layout">
          <div class="video-cover-main">
            <div class="video-monitor">
              <div :key="mediaRevision" class="video-cover-preview video-media" v-media-background="form.coverUrl">
                <template v-if="form.coverUrl">
                  <div class="video-cover-shade" />
                  <div class="video-cover-copy">
                    <h4>{{ form.coverTitle || workTitle }}</h4>
                    <p v-if="form.coverSubtitle || form.summary">{{ form.coverSubtitle || form.summary }}</p>
                  </div>
                </template>
                <span v-else class="video-shot-placeholder"><AppIcon name="image" :size="28" />上传图片或生成封面</span>
                <span class="video-media-loading" role="status">正在加载封面…</span>
                <button class="video-media-retry" @click="mediaRevision++">封面加载失败，重试</button>
              </div>
            </div>
            <div class="video-cover-actions">
              <span>{{ form.ratio }} · {{ form.coverUrl ? '片头 2.4 秒' : '未设置封面' }}</span>
              <button class="video-cover-upload secondary-button" :disabled="locked" @click="coverInput?.click()">
                <AppIcon name="upload" :size="16" />{{ uploadingCover ? "上传中…" : "更换封面" }}
              </button>
              <input ref="coverInput" type="file" hidden accept="image/*" :disabled="uploadingCover" @change="uploadCover" />
            </div>
            <label class="field"><span>封面主标题</span><input v-model="form.coverTitle" maxlength="24" :placeholder="workTitle" /></label>
            <label class="field"><span>封面副标题</span><input v-model="form.coverSubtitle" maxlength="44" placeholder="默认使用故事梗概" /></label>
          </div>
          <div class="video-cover-settings">
            <div class="video-setting-group" role="group" aria-label="字幕样式">
              <span>字幕样式</span>
              <div class="video-choice-row">
                <button v-for="style in subtitleStyles" :key="style.value" :class="{ active: form.subtitleStyle === style.value }"
                  :aria-pressed="form.subtitleStyle === style.value" @click="form.subtitleStyle = style.value">{{ style.label }}</button>
              </div>
            </div>
            <div class="video-setting-group" role="group" aria-label="字幕位置">
              <span>字幕位置</span>
              <div class="video-choice-row">
                <button v-for="position in subtitlePositions" :key="position.value" :class="{ active: form.subtitlePosition === position.value }"
                  :aria-pressed="form.subtitlePosition === position.value" @click="form.subtitlePosition = position.value">{{ position.label }}</button>
              </div>
            </div>
            <label class="field compact">
              <span>字幕字号 <b>{{ form.subtitleFontSize }} px</b></span>
              <input v-model.number="form.subtitleFontSize" type="range" min="28" max="64" step="2" />
            </label>
            <div class="video-setting-grid">
              <label class="field">
                <span>旁白音色</span>
                <select v-model="selectedVoiceId" :disabled="!voices.length" :aria-busy="voiceLoading">
                  <option v-if="!selectedVoiceId" value="" disabled>{{ voicePlaceholder }}</option>
                  <option v-for="voice in voices" :key="voice.id" :value="voice.id">
                    {{ voice.personal ? "个人音色 · " + voice.name : [voice.name, voice.style].filter(Boolean).join(" · ") }}
                  </option>
                </select>
              </label>
              <label class="field">
                <span>背景音乐</span>
                <select v-model="form.musicId" @change="updateMusic">
                  <option value="">无背景音乐</option>
                  <option v-if="form.musicId && !music.some(track => track.id === form.musicId)" :value="form.musicId">{{ form.musicTitle || form.musicId }}</option>
                  <option v-for="track in music" :key="track.id" :value="track.id">{{ track.title }} · {{ track.mood }}</option>
                </select>
              </label>
            </div>
            <div v-if="voiceLoadFailed" class="creation-error" role="alert">
              <span>音色加载失败，已保留草稿中的音色。</span>
              <button class="text-button" @click="loadVoices">重试加载音色</button>
            </div>
            <div v-else-if="!voiceLoading && form.voice && !selectedVoiceId" class="video-cover-actions" role="status">
              <span>原音色暂不可用。可重新选择音色，或保留原设置继续编辑。</span>
            </div>
            <div class="video-cover-actions">
              <button class="secondary-button" :disabled="!(form.script || form.summary || form.theme)" @click="previewVoice">
                <AppIcon name="play" :size="16" /> 本机朗读
              </button>
              <span>{{ form.musicTitle || "未选择背景音乐" }}</span>
            </div>
          </div>
        </div>
        <div class="video-foot-actions">
          <button class="ghost-button" :disabled="saving" @click="goStep(2)"><AppIcon name="chevron-left" :size="16" /> 返回镜头</button>
          <button class="primary-button" :disabled="saving" @click="goStep(4)">下一步：预览 <AppIcon name="chevron-right" :size="16" /></button>
        </div>
      </section>

      <section v-else class="video-panel video-preview-step">
        <div class="video-panel-head">
          <div>
            <h3>预览与导出</h3>
            <p>按时间轴检查画面和字幕。浏览器旁白用于试听。</p>
          </div>
          <div class="video-preview-head-actions">
            <button class="secondary-button" :disabled="saving" @click="goStep(2)">
              <AppIcon name="edit" :size="16" /> 返回镜头
            </button>
            <button v-if="!delivery.pending || delivery.canRetry" class="primary-button" :disabled="locked || exportBlocked" @click="exportVideo">
              <AppIcon name="download" :size="16" />{{ exportLabel }}
            </button>
          </div>
        </div>
        <div class="video-preview-layout">
          <div class="video-preview-main">
            <div ref="playerShell" class="video-player-shell" :class="'ratio-' + form.ratio.replace(':', '-')">
              <div class="video-monitor">
                <div :key="(currentShot?.id || 'empty') + ':' + mediaRevision" class="video-player-stage video-media"
                  v-media-background="currentShot?.imageUrl" :class="playing && currentShot ? 'transition-' + currentShot.transition : ''"
                  :style="{ '--transition-time': (currentShot?.transitionDuration || 0.5) + 's' }">
                  <div v-if="!currentShot || !currentShot.imageUrl" class="video-player-empty">
                    <AppIcon :name="currentShot ? 'image' : 'video'" :size="32" />
                    <span>{{ currentShot ? '这个镜头还没有画面' : '还没有可播放的镜头' }}</span>
                  </div>
                  <template v-else>
                    <span class="video-media-loading" role="status">正在加载画面…</span>
                    <button class="video-media-retry" @click="mediaRevision++">画面加载失败，重试</button>
                    <div v-if="currentShot.subtitle || currentShot.narration" class="video-player-caption"
                      :class="['style-' + form.subtitleStyle, 'pos-' + form.subtitlePosition]"
                      :style="{ '--caption-scale': form.subtitleFontSize / 42 }">
                      {{ currentShot.subtitle || currentShot.narration }}
                    </div>
                    <span v-if="!session.plan?.level" class="video-player-watermark">星页 · AIGC</span>
                  </template>
                </div>
              </div>
              <div class="video-player-controls">
                <input class="video-seek" type="range" aria-label="预览进度" :aria-valuetext="formatDuration(previewTime)"
                  min="0" :max="totalDuration" step="0.1" :value="previewTime" :disabled="!shots.length" @input="seekPreview" />
                <div class="video-transport">
                  <button aria-label="上一镜头" :disabled="playerIndex === 0" @click="selectShot(playerIndex - 1)">
                    <AppIcon name="chevron-left" :size="19" />
                  </button>
                  <button class="video-player-play" :disabled="!shots.length" :aria-label="playing ? '暂停预览' : '播放预览'" @click="togglePlayback">
                    <AppIcon :name="playing ? 'pause' : 'play'" :size="22" />
                  </button>
                  <button aria-label="下一镜头" :disabled="playerIndex >= shots.length - 1" @click="selectShot(playerIndex + 1)">
                    <AppIcon name="chevron-right" :size="19" />
                  </button>
                </div>
                <span>{{ formatDuration(previewTime) }} / {{ formatDuration(totalDuration) }}</span>
                <label class="video-narration-toggle">
                  <input v-model="narrationEnabled" type="checkbox" /><span>旁白</span>
                </label>
                <button aria-label="全屏" title="切换全屏" @click="toggleFullscreen"><AppIcon name="maximize" :size="18" /></button>
              </div>
              <div v-if="shots.length" ref="filmstrip" class="video-player-timeline video-frames" role="group" aria-label="镜头时间轴">
                <button v-for="({ shot, start }, index) in timeline" :key="shot.id" :title="shot.title"
                  :aria-label="'镜头 ' + (index + 1) + ' ' + shot.title + '，从 ' + formatDuration(start) + ' 开始'"
                  :aria-pressed="index === playerIndex" :tabindex="index === playerIndex ? 0 : -1"
                  :class="{ active: index === playerIndex }" :style="{ flexGrow: shot.duration }"
                  @click="selectShot(index)" @keydown="navigateFrames($event, index)">
                  <small>{{ formatDuration(start) }}</small>
                  <span class="video-frame-image" v-media-background="shot.imageUrl">
                    <AppIcon v-if="!shot.imageUrl" name="image" :size="20" />
                    <span class="video-frame-number">{{ index + 1 }}</span>
                    <span class="video-frame-length">{{ shot.duration }} 秒</span>
                    <i v-if="index === playerIndex" :style="{ left: (shotElapsed / shot.duration * 100) + '%' }" />
                  </span>
                </button>
              </div>
            </div>
            <div v-if="currentShot" class="video-current-caption">
              <strong>镜头 {{ playerIndex + 1 }} · {{ currentShot.title || "未命名镜头" }}</strong>
              <p>{{ currentShot.subtitle || currentShot.narration || "未填写字幕和旁白" }}</p>
            </div>
            <div class="video-preview-summary">
              <h4>{{ workTitle }}</h4>
              <p v-if="form.summary">{{ form.summary }}</p>
              <div>
                <span>{{ shots.length }} 个镜头</span>
                <span>分镜 {{ formatDuration(totalDuration) }}</span>
                <span v-if="form.coverUrl">片头 2.4 秒</span>
                <span>{{ form.ratio }}</span>
              </div>
            </div>
          </div>
          <aside class="video-preview-aside" aria-label="导出设置">
            <div class="video-export-card">
              <div class="video-export-head">
                <AppIcon name="download" :size="20" />
                <div>
                  <strong>{{ session.plan?.level ? "会员无限导出" : "免费账户每 24 小时 1 次" }}</strong>
                  <small v-if="!delivery.loading && !delivery.optionsError">{{ delivery.server ? "MP4 · 服务端合成" : "MP4 / WebM · 浏览器合成" }}</small>
                </div>
              </div>
              <p v-if="delivery.loading" role="status">正在读取导出选项…</p>
              <div v-else-if="delivery.optionsError" class="video-export-error" role="alert">
                <p>{{ delivery.optionsError }}</p>
                <button class="secondary-button" @click="videoExport.loadOptions">重试加载导出选项</button>
              </div>
              <template v-else-if="delivery.server">
                <div class="video-export-options">
                  <label class="field compact">
                    <span>清晰度</span>
                    <select v-model="delivery.resolution" :disabled="Boolean(delivery.pending)">
                      <option value="1080p">1080p</option>
                      <option value="720p">720p</option>
                    </select>
                  </label>
                  <label class="field compact">
                    <span>整片旁白</span>
                    <select v-model="delivery.narrationAssetId" :disabled="Boolean(delivery.pending)">
                      <option value="">无旁白</option>
                      <option v-for="track in delivery.audio" :key="track.id" :value="track.id">{{ track.name }}</option>
                    </select>
                  </label>
                  <label class="field compact">
                    <span>背景音乐</span>
                    <select v-model="delivery.musicAssetId" :disabled="Boolean(delivery.pending)">
                      <option value="">无配乐</option>
                      <option v-for="track in delivery.audio" :key="track.id" :value="track.id">{{ track.name }}</option>
                    </select>
                  </label>
                </div>
                <p v-if="delivery.audio.length">成片使用这里选定的音轨。旁白从首个镜头开始，配乐循环至片尾。</p>
                <p v-else>可在素材库上传音频，审核通过后在这里选用。</p>
                <button class="ghost-button" :disabled="locked || delivery.loading || Boolean(delivery.pending)" @click="videoExport.loadOptions">
                  <AppIcon name="refresh" :size="15" /> 刷新音轨
                </button>
              </template>
              <p v-else>本地录制包含画面和字幕，生成的静音文件保存在当前设备。</p>
              <p v-if="!session.plan?.level">免费成片带 AIGC 标识，合成成功后计次。</p>
              <div v-if="exporting && !delivery.server" class="video-export-progress">
                <div><i :style="{ width: exportProgress + '%' }" /></div>
                <span>{{ exportStatus }}</span>
              </div>
              <div v-if="!allShotsReady && !recording && !delivery.pending" class="video-missing-frames">
                <p>{{ shots.length ? '还有 ' + (shots.length - readyShots.length) + ' 个镜头缺少画面。' : '添加镜头并生成画面后即可导出。' }}</p>
                <button class="text-button" :disabled="saving" @click="goStep(2, firstMissingShot)">
                  {{ firstMissingShot >= 0 ? '前往镜头 ' + (firstMissingShot + 1) : '添加镜头' }} <AppIcon name="chevron-right" :size="15" />
                </button>
              </div>
              <div v-if="delivery.message || delivery.jobId" class="video-delivery-message" role="status">
                <p>{{ delivery.message }}</p>
                <RouterLink v-if="delivery.jobId" class="secondary-button" :to="{ path: '/jobs', query: { job: delivery.jobId } }">查看合成任务</RouterLink>
              </div>
              <p v-if="recording && !exporting">录制文件暂存在本页，确认后即可下载。</p>
              <button v-if="delivery.pending" class="secondary-button" :disabled="delivery.checking || locked" @click="videoExport.inspect">
                {{ delivery.checking ? "正在查询…" : "查询原导出任务" }}
              </button>
              <button v-if="!delivery.pending || delivery.canRetry" class="primary-button" :disabled="locked || exportBlocked" @click="exportVideo">
                <AppIcon name="download" :size="15" /> {{ exportLabel }}
              </button>
            </div>
            <div class="video-checklist">
              <strong>发布前检查</strong>
              <div><AppIcon :name="form.script ? 'check' : 'minus'" :size="16" /><span>文案与旁白</span></div>
              <div><AppIcon :name="allShotsReady ? 'check' : 'minus'" :size="16" /><span>全部镜头画面</span></div>
              <div><AppIcon :name="form.coverUrl ? 'check' : 'minus'" :size="16" /><span>视频封面</span></div>
              <div><AppIcon :name="form.subtitleStyle ? 'check' : 'minus'" :size="16" /><span>字幕设置</span></div>
            </div>
            <button class="secondary-button video-publish-button" :disabled="!readyShots.length || locked" @click="saveAndExit">
              <AppIcon name="upload" :size="16" /> 保存并前往作品发布
            </button>
          </aside>
        </div>
      </section>
    </div>
    <AppModal :open="Boolean(generationRequest)" title="确认视频生成任务" width="540px" @close="generationRequest = null; estimateVersion++">
      <p class="generation-copy">
        <template v-if="generationRequest?.kind === 'script'">生成会替换当前旁白脚本。</template>
        <template v-else-if="generationRequest?.kind === 'storyboard'">重新分镜会替换镜头列表及对应画面。</template>
        <template v-else-if="generationRequest?.shot">生成会替换当前镜头画面。</template>
        <template v-else>生成会替换当前视频封面。</template>
        生成前会先保存本页内容。
      </p>
      <p v-if="estimating" class="small-empty" role="status">正在预估积分…</p>
      <div v-else-if="estimateError" class="creation-error" role="alert">
        <span>{{ estimateError }}</span>
        <button class="secondary-button" @click="generationRequest && runGeneration(generationRequest.kind, generationRequest.shot)">重新预估</button>
      </div>
      <p v-else-if="generationEstimate" class="generation-price">
        本次预计 <strong>{{ generationEstimate.cost }}</strong> 积分 · 可用 {{ generationEstimate.balance }} 积分
      </p>
      <p v-if="generationEstimate && !generationEstimate.canRun" class="creation-error" role="alert">
        {{ generationEstimate.blockedReason || '当前积分不足' }}
      </p>
      <template #footer>
        <button class="secondary-button" @click="generationRequest = null">返回编辑</button>
        <button class="primary-button" :disabled="estimating || !generationEstimate?.canRun || locked" @click="confirmGeneration">确认生成</button>
      </template>
    </AppModal>
  </div>
  <ContentRecovery
    :open="contentAction.needsCheck && !videoReentry && !saving && !creating"
    :busy="contentAction.checking"
    :retry-busy="contentAction.submitting"
    :error="contentAction.error"
    :can-retry="contentAction.canRetry && retryOnCurrentRoute"
    :has-original-body="contentAction.hasOriginalBody"
    :can-abandon="contentAction.canAbandon"
    @inspect="inspectVideoOperation"
    @retry="retryVideoOperation()"
    @edit="beginVideoReentry"
    @abandon="abandonVideoOperation"
  >
    <RouterLink v-if="contentAction.pending?.workId && !retryOnCurrentRoute" class="secondary-button"
      :to="'/create/video/' + encodeURIComponent(contentAction.pending.workId)">返回原视频核对</RouterLink>
  </ContentRecovery>
</template>

<style scoped src="./video/workspace.css"></style>

<style scoped>
.video-save-state.voice-reverted {
  order: 1;
  flex-basis: 100%;
  grid-column: 1 / -1;
  color: var(--muted-strong);
  text-wrap: balance;
}
.video-save-state.voice-reverted + .video-top-actions { grid-column: 1 / -1; }
</style>
