<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, reactive, ref, watch, type CSSProperties } from "vue";
import { onBeforeRouteLeave, onBeforeRouteUpdate, useRoute, useRouter } from "vue-router";
import { ApiError, createRequestKey, formatApiError } from "@starpage/api-client";
import { loadDocumentFonts } from "@starpage/ui/document-fonts";
import {
  RATIO_SIZES,
  createEmptyPage,
  createId,
  createTextObject,
  duplicateObject,
  type BookDocument,
  type BookPage,
  type CanvasObject,
  type PageRatio,
} from "@starpage/document-schema";

import AppIcon from "../components/AppIcon.vue";
import AppModal from "../components/AppModal.vue";
import PublicationRecovery from "../components/PublicationRecovery.vue";
import { api, downloadPrivateFile } from "../lib/api";
import { watchJob, type JobWatcher } from "../lib/jobs";
import { useSessionStore } from "../stores/session";
import { useToastStore } from "../stores/toast";
import { usePublicationActions } from "../lib/publication";
import type { Artifact, Job, JobEstimate, JobList, Music, Voice, WorkDetail } from "../types";

type SaveStatus = "saved" | "dirty" | "saving" | "conflict";
type Gesture = {
  kind: "drag" | "resize";
  pointerId: number;
  startX: number;
  startY: number;
  originX: number;
  originY: number;
  originWidth: number;
  originHeight: number;
  moved: boolean;
};

const route = useRoute();
const router = useRouter();
const session = useSessionStore();
const toast = useToastStore();

const workDetail = ref<WorkDetail | null>(null);
const doc = ref<BookDocument | null>(null);
const publicationAction = reactive(usePublicationActions({ userID: () => session.user?.id, generation: () => session.generation, confirmed: next => { if (workDetail.value?.work.id === next.id) workDetail.value.work = next; } }));
const loading = ref(true);
const loadError = ref("");
const saveError = ref("");
const saveUnconfirmed = ref(false);
const catalogError = ref("");
const exportError = ref("");
const aiError = ref("");
const actionError = ref("");
const pickerError = ref("");
const versionsError = ref("");
const versionsLoading = ref(false);
const versionRestoring = ref(false);
const restoreNeedsCheck = ref(false);
const restoreChecking = ref(false);
const restoreCanRetry = ref(false);
const restoreCanRefresh = ref(false);
const restoreRequest = ref<{ requestKey: string; versionId: string; expectedRevision: number } | null>(null);
const publishing = ref(false);
const downloading = ref(false);
const saveStatus = ref<SaveStatus>("saved");
const lastSavedAt = ref<Date | null>(null);
const selectedPageIndex = ref(0);
const selectedObjectID = ref("");
const rightTab = ref<"page" | "layers" | "style">("page");
const zoomPercent = ref(100);
const viewportWidth = ref(900);
const viewportHeight = ref(680);
const windowWidth = ref(window.innerWidth);
const windowHeight = ref(window.innerHeight);
const narrowEditor = computed(() => windowWidth.value <= 1120);
const pagesPanelOpen = ref(true);
const propertiesPanelOpen = ref(true);
const uploadInput = ref<HTMLInputElement | null>(null);
const backgroundInput = ref<HTMLInputElement | null>(null);
const replaceInput = ref<HTMLInputElement | null>(null);
const canvasViewport = ref<HTMLElement | null>(null);
const gesture = ref<Gesture | null>(null);
const history = ref<string[]>([]);
const historyIndex = ref(0);
const lastSnapshot = ref("");
const previewOpen = ref(false);
const previewIndex = ref(0);
const speaking = ref(false);
const exportOpen = ref(false);
const versionsOpen = ref(false);
const publishOpen = ref(false);
const conflictOpen = ref(false);
const offlineDraftAt = ref<Date | null>(null);
const offlineDraftReady = ref(false);
const currentServerRevision = ref(0);
let saveRetryTimer: number | undefined;
let saveAttempts = 0;
const aiPanelOpen = ref(false);
const aiPrompt = ref("");
const aiStyle = ref("");
const aiJob = ref<Job | null>(null);
const aiGenerating = ref(false);
const sceneEstimate = ref<JobEstimate | null>(null);
const sceneEstimateLoading = ref(false);
const sceneEstimateError = ref("");
const batchEstimate = ref<{ pageCount: number; costPerPage: number; totalCost: number; originalCost: number; discountPercent: number; balance: number; canRun: boolean; blockedReason?: string } | null>(null);
const batchLoading = ref(false);
const batchGenerating = ref(false);
const batchProgress = ref({ done: 0, total: 0, failed: 0 });
const batchJobIDs = ref<string[]>([]);
const batchCanceling = ref(false);
let batchRunID = 0;
const exportFormat = ref("pdf");
const exportResolution = ref("1080p");
const exportWatermark = ref(false);
const exportJob = ref<Job | null>(null);
const exportArtifact = ref<Artifact | null>(null);
const exportGenerating = ref(false);
const exportNeedsCheck = ref(false);
const exportChecking = ref(false);
const exportRequestKey = ref("");
const exportEstimate = ref<JobEstimate | null>(null);
const exportEstimateLoading = ref(false);
const exportEstimateError = ref("");
const versions = ref<Array<{ id: string; revision: number; label: string; automatic: boolean; createdAt: string }>>([]);
const versionDiffOpen = ref(false);
const versionDiff = ref<{
  baseRevision: number;
  targetRevision: number;
  baseLabel: string;
  targetLabel: string;
  metaChanges: Array<{ field: string; before: string; after: string }>;
  pagesAdded: Array<{ pageId: string; index: number; kind: string; changes: string[] }>;
  pagesRemoved: Array<{ pageId: string; index: number; kind: string; changes: string[] }>;
  pagesModified: Array<{ pageId: string; index: number; kind: string; changes: string[]; objectsAdded: number; objectsRemoved: number; objectsChanged: number }>;
  truncated: boolean;
} | null>(null);
const versionDiffLoading = ref(false);
const voices = ref<Voice[]>([]);
const music = ref<Music[]>([]);
const narrating = ref(false);
const filesUploading = ref(false);
const assetPickerOpen = ref(false);
const assetPickerTarget = ref<"object" | "background">("object");
const pickerAssets = ref<Array<{ id: string; name: string; url: string; thumbUrl?: string; status: string }>>([]);
const pickerLoading = ref(false);

let saveTimer: number | undefined;
let suppressed = false;
let jobWatcher: JobWatcher | null = null;
let resizeObserver: ResizeObserver | null = null;
let saveFlight: Promise<boolean> | null = null;
let savedSnapshot = "";
let disposed = false;
let loadVersion = 0;
let exportEstimateVersion = 0;
let sceneEstimateVersion = 0;
let restoreEpoch = 0;
const batchWatchers = new Set<JobWatcher>();
const busy = computed(() => aiGenerating.value || batchGenerating.value || batchCanceling.value || exportGenerating.value || narrating.value || filesUploading.value || publishing.value || versionRestoring.value || restoreNeedsCheck.value || publicationAction.blocked);
const busyLabel = computed(() => filesUploading.value ? "正在上传图片…" : publishing.value ? "正在提交审核…" : publicationAction.blocked ? "正在核对发布操作…" : versionRestoring.value ? "正在恢复版本…" : restoreNeedsCheck.value ? "正在核对历史恢复…" : exportGenerating.value ? "正在生成导出文件…" : narrating.value ? "正在生成旁白…" : batchGenerating.value ? `正在生成页面：${batchProgress.value.done} / ${batchProgress.value.total}` : "正在生成场景…");
const hasDialog = computed(() => previewOpen.value || exportOpen.value || versionsOpen.value || versionDiffOpen.value || publishOpen.value || assetPickerOpen.value || conflictOpen.value);

const work = computed(() => workDetail.value?.work);
const pages = computed(() => doc.value?.pages ?? []);
const activePage = computed<BookPage | undefined>(() => pages.value[selectedPageIndex.value]);
const pageSize = computed(() => RATIO_SIZES[activePage.value?.ratio ?? "4:3"]);
const fitScale = computed(() => Math.max(0.05, Math.min(1, (viewportWidth.value - 80) / pageSize.value.width, (viewportHeight.value - 96) / pageSize.value.height)));
const displayScale = computed(() => fitScale.value * (zoomPercent.value / 100));
const canvasWidth = computed(() => pageSize.value.width * displayScale.value);
const canvasHeight = computed(() => pageSize.value.height * displayScale.value);
const selectedObject = computed<CanvasObject | undefined>(() =>
  activePage.value?.objects.find((object) => object.id === selectedObjectID.value),
);
const sortedObjects = computed(() =>
  [...(activePage.value?.objects ?? [])].filter((object) => object.visible).sort((a, b) => a.zIndex - b.zIndex),
);
const layerObjects = computed(() =>
  [...(activePage.value?.objects ?? [])].sort((a, b) => b.zIndex - a.zIndex),
);
const canUndo = computed(() => historyIndex.value > 0);
const canRedo = computed(() => historyIndex.value < history.value.length - 1);
const saveLabel = computed(() => {
  if (saveStatus.value === "saving") return "保存中…";
  if (saveError.value && saveStatus.value !== "conflict") return "保存失败，可重试";
  if (saveStatus.value === "dirty") return "有未保存的修改";
  if (saveStatus.value === "conflict") return "版本冲突";
  if (!lastSavedAt.value) return "已保存";
  return `已保存 ${new Intl.DateTimeFormat("zh-CN", { hour: "2-digit", minute: "2-digit" }).format(lastSavedAt.value)}`;
});
const currentVoice = computed(() => voices.value.find((voice) => voice.id === activePage.value?.audioVoiceId));
const currentMusic = computed(() => music.value.find((item) => item.id === (activePage.value?.musicId || doc.value?.musicId)));
const pageProgress = computed(() => `${selectedPageIndex.value + 1} / ${pages.value.length}`);
const pageLimit = computed(() => {
  const level = session.plan?.level ?? 0;
  if (level <= 0) return 12;
  if (level === 1) return 30;
  if (level === 2) return 80;
  return 200;
});
const pageLimitReached = computed(() => pages.value.length >= pageLimit.value);
const editorRatios: PageRatio[] = ["4:3", "1:1", "3:4", "16:9", "9:16"];
const previewPageData = computed(() => pages.value[previewIndex.value]);
const previewRatio = ref<PageRatio | "">("");
const activePreviewRatio = computed<PageRatio>(() => previewRatio.value || previewPageData.value?.ratio || "4:3");
const previewPageSize = computed(() => RATIO_SIZES[activePreviewRatio.value]);
const previewRatioChanged = computed(() => Boolean(previewRatio.value && previewPageData.value && previewRatio.value !== previewPageData.value.ratio));
const previewWidth = computed(() => Math.max(80, Math.min(1100, windowWidth.value - (windowWidth.value < 600 ? 88 : 180), (windowHeight.value - 250) * previewPageSize.value.width / previewPageSize.value.height)));
const previewObjects = computed(() => previewPageData.value?.objects.filter((object) => object.visible) ?? []);
const exportFormats = [
  { value: "pdf", label: "PDF 星页", detail: "保留排版，适合阅读与打印", icon: "book", level: 0 },
  { value: "png", label: "PNG 图片包", detail: "逐页高清图片，ZIP 下载", icon: "image", level: 0 },
  { value: "ppt", label: "PowerPoint", detail: "逐页完整画布图片，保留比例用于演示", icon: "layers", level: 2 },
  { value: "saddle", label: "骑马钉 PDF", detail: "按折页顺序拼版，含出血及必要空白页", icon: "printer", level: 2 },
  { value: "capcut", label: "剪映草稿", detail: "包含页面图片和已生成音轨的时间线", icon: "video", level: 3 },
];
const memberLevel = computed(() => session.plan?.level ?? 0);

function clone<T>(value: T): T {
  return JSON.parse(JSON.stringify(value)) as T;
}

function snapshot() {
  if (!doc.value) return "";
  return JSON.stringify({
    meta: doc.value.meta,
    pages: doc.value.pages,
    musicId: doc.value.musicId,
    musicTitle: doc.value.musicTitle,
  });
}

function applyHistorySnapshot(value: string) {
  if (!doc.value) return;
  const parsed = JSON.parse(value) as Pick<BookDocument, "meta" | "pages" | "musicId" | "musicTitle">;
  suppressed = true;
  doc.value.meta = parsed.meta;
  doc.value.pages = parsed.pages;
  doc.value.musicId = parsed.musicId;
  doc.value.musicTitle = parsed.musicTitle;
  lastSnapshot.value = snapshot();
  nextTick(() => {
    suppressed = false;
    scheduleSave();
  });
}

function loadHistory() {
  const state = snapshot();
  history.value = state ? [state] : [];
  historyIndex.value = 0;
  lastSnapshot.value = state;
}

function scheduleSave() {
  if (!doc.value || disposed || saveStatus.value === "conflict") return;
  if (!saveFlight) saveStatus.value = "dirty";
  if (saveTimer) window.clearTimeout(saveTimer);
  saveTimer = window.setTimeout(() => void saveDocument(), 900);
}

function draftKey() {
  return `starpage.editor.draft.${work.value?.id || String(route.params.id || "")}`;
}

function persistOfflineDraft() {
  if (typeof window === "undefined" || !doc.value || !work.value) return;
  try {
    localStorage.setItem(draftKey(), JSON.stringify({
      savedAt: new Date().toISOString(),
      document: doc.value,
      pageID: activePage.value?.id || "",
      pageIndex: selectedPageIndex.value,
    }));
    offlineDraftAt.value = new Date();
    offlineDraftReady.value = true;
  } catch {
    // 本地存储配额不足时放弃离线草稿，服务端保存仍是唯一权威。
  }
}

function clearOfflineDraft() {
  if (typeof window === "undefined" || !work.value) return;
  try {
    localStorage.removeItem(draftKey());
  } catch {
    // ignore
  }
  offlineDraftAt.value = null;
  offlineDraftReady.value = false;
}

function readOfflineDraft() {
  if (typeof window === "undefined" || !work.value) return null;
  try {
    const raw = localStorage.getItem(draftKey());
    if (!raw) return null;
    const parsed = JSON.parse(raw) as { savedAt?: string; document?: BookDocument; pageID?: string; pageIndex?: number };
    if (!parsed?.document || !Array.isArray(parsed.document.pages)) return null;
    return {
      savedAt: parsed.savedAt ? new Date(parsed.savedAt) : null,
      document: parsed.document,
      pageID: parsed.pageID || "",
      pageIndex: typeof parsed.pageIndex === "number" ? parsed.pageIndex : 0,
    };
  } catch {
    return null;
  }
}

function restoreOfflineDraft() {
  const draft = readOfflineDraft();
  if (!draft || !doc.value) return;
  if (JSON.stringify({ meta: draft.document.meta, pages: draft.document.pages, musicId: draft.document.musicId, musicTitle: draft.document.musicTitle }) === snapshot()) {
    clearOfflineDraft();
    return;
  }
  suppressed = true;
  doc.value = clone(draft.document);
  // 明确选择恢复本地草稿时，以服务端当前版本为基线重新提交，
  // 否则本地旧 revision 会被服务端判定为冲突而无法保存。
  doc.value.revision = currentServerRevision.value;
  const draftIndex = draft.pageID
    ? doc.value.pages.findIndex((page) => page.id === draft.pageID)
    : -1;
  selectedPageIndex.value = draftIndex >= 0
    ? draftIndex
    : Math.max(0, Math.min(doc.value.pages.length - 1, draft.pageIndex));
  selectedObjectID.value = "";
  nextTick(() => {
    suppressed = false;
    loadHistory();
    saveStatus.value = "dirty";
    toast.info(`已恢复上次未保存的本地草稿（第 ${selectedPageIndex.value + 1} 页），请确认后保存`);
    scheduleSave();
  });
}

function scheduleSaveRetry() {
  if (saveRetryTimer) window.clearTimeout(saveRetryTimer);
  saveAttempts += 1;
  const delay = Math.min(30000, 1500 * 2 ** Math.min(saveAttempts, 4));
  saveRetryTimer = window.setTimeout(() => {
    saveRetryTimer = undefined;
    void saveDocument();
  }, delay);
}

async function saveDocument(manual = false): Promise<boolean> {
  if (!doc.value || !work.value || disposed) return false;
  if (publicationAction.needsCheck && !publicationAction.submitting) { publishOpen.value = true; actionError.value = '发布结果尚未确认，请先查询原操作。'; return false; }
  if (restoreNeedsCheck.value) {
    versionsOpen.value = true;
    versionsError.value = "历史恢复结果尚未确认，请先查询原恢复操作。";
    return false;
  }
  if (saveStatus.value === "conflict") {
    conflictOpen.value = true;
    return false;
  }
  if (saveTimer) window.clearTimeout(saveTimer);
  saveTimer = undefined;
  if (!saveFlight) {
    const workID = work.value.id;
    saveStatus.value = "saving";
    saveError.value = "";
    saveFlight = (async () => {
      // 同一文档只允许一个写请求，持续补存请求期间的新编辑后再放行后续操作。
      while (!disposed && doc.value && work.value?.id === workID) {
        const state = snapshot();
        if (state === savedSnapshot) break;
        const payload = clone(doc.value);
        const result = await api.put<{ revision: number; updatedAt: string }>(`/api/v1/works/${workID}/editor`, payload);
        if (disposed || !doc.value || work.value?.id !== workID) return false;
        doc.value.revision = result.revision;
        doc.value.updatedAt = result.updatedAt;
        currentServerRevision.value = result.revision;
        savedSnapshot = state;
        lastSavedAt.value = new Date(result.updatedAt);
      }
      if (disposed) return false;
      saveStatus.value = "saved";
      saveError.value = "";
      saveUnconfirmed.value = false;
      saveAttempts = 0;
      if (saveRetryTimer) window.clearTimeout(saveRetryTimer);
      saveRetryTimer = undefined;
      clearOfflineDraft();
      return true;
    })().catch((error) => {
      if (disposed) return false;
      persistOfflineDraft();
      saveError.value = formatApiError(error);
      if (error instanceof ApiError && (error.status === 409 || error.commitUnconfirmed)) {
        saveUnconfirmed.value = error.commitUnconfirmed;
        saveStatus.value = "conflict";
        conflictOpen.value = true;
      } else {
        saveStatus.value = "dirty";
        scheduleSaveRetry();
      }
      return false;
    }).finally(() => { saveFlight = null; });
  }
  const success = await saveFlight;
  if (success && manual) toast.success("已保存到云端");
  return success;
}

function markChanged() {
  if (suppressed) return;
  scheduleSave();
}

watch(
  doc,
  () => {
    if (suppressed || !doc.value) return;
    const state = snapshot();
    if (state === lastSnapshot.value) return;
    if (!gesture.value) {
      const trimmed = history.value.slice(0, historyIndex.value + 1);
      trimmed.push(state);
      if (trimmed.length > 60) trimmed.shift();
      history.value = trimmed;
      historyIndex.value = trimmed.length - 1;
      lastSnapshot.value = state;
    }
    markChanged();
  },
  { deep: true, flush: "sync" },
);

function undo() {
  if (!canUndo.value) return;
  historyIndex.value--;
  applyHistorySnapshot(history.value[historyIndex.value]);
}

function redo() {
  if (!canRedo.value) return;
  historyIndex.value++;
  applyHistorySnapshot(history.value[historyIndex.value]);
}

async function loadEditor() {
  const version = ++loadVersion;
  const workID = String(route.params.id || "");
  if (!workID) {
    await router.replace("/works");
    return;
  }
  loading.value = true;
  loadError.value = "";
  try {
    const detail = await api.get<WorkDetail>(`/api/v1/works/${workID}`);
    if (disposed || version !== loadVersion) return;
    if (!detail.document) throw new Error("这本作品还没有可编辑的文档");
    workDetail.value = detail;
    void loadAudioCatalog();
    suppressed = true;
    doc.value = clone(detail.document);
    savedSnapshot = snapshot();
    saveError.value = "";
    saveUnconfirmed.value = false;
    currentServerRevision.value = doc.value.revision;
    aiStyle.value = detail.work.style || "柔光水彩";
    selectedPageIndex.value = 0;
    rightTab.value = "page";
    nextTick(() => {
      suppressed = false;
      loadHistory();
      saveStatus.value = "saved";
      lastSavedAt.value = new Date(detail.document?.updatedAt ?? Date.now());
      const draft = readOfflineDraft();
      if (draft) {
        offlineDraftAt.value = draft.savedAt;
        offlineDraftReady.value = true;
      }
    });
  } catch (error) {
    if (!disposed && version === loadVersion) loadError.value = formatApiError(error);
  } finally {
    if (!disposed && version === loadVersion) loading.value = false;
  }
}

async function loadAudioCatalog() {
  catalogError.value = "";
  const [voiceResult, musicResult] = await Promise.allSettled([api.get<Voice[]>("/api/v1/catalog/voices"), api.get<Music[]>("/api/v1/catalog/music")]);
  if (disposed) return;
  if (voiceResult.status === "fulfilled") voices.value = voiceResult.value;
  if (musicResult.status === "fulfilled") music.value = musicResult.value;
  if (voiceResult.status === "rejected" || musicResult.status === "rejected") catalogError.value = "部分音色或音乐暂未加载，可继续编辑画布，稍后重试声音列表。";
}

function updateViewport() {
  windowWidth.value = window.innerWidth;
  windowHeight.value = window.innerHeight;
  if (canvasViewport.value) {
    viewportWidth.value = canvasViewport.value.clientWidth;
    viewportHeight.value = canvasViewport.value.clientHeight;
  }
}

function togglePanel(panel: "pages" | "properties") {
  if (panel === "pages") {
    pagesPanelOpen.value = !pagesPanelOpen.value;
    if (narrowEditor.value && pagesPanelOpen.value) propertiesPanelOpen.value = false;
  } else {
    propertiesPanelOpen.value = !propertiesPanelOpen.value;
    if (narrowEditor.value && propertiesPanelOpen.value) pagesPanelOpen.value = false;
  }
}

function showProperties(tab: typeof rightTab.value) {
  rightTab.value = tab;
  propertiesPanelOpen.value = true;
  if (narrowEditor.value) pagesPanelOpen.value = false;
}

function setZoom(value: number) { zoomPercent.value = Math.max(25, Math.min(250, value)); }

function selectPage(index: number) {
  if (busy.value) return;
  endGesture();
  selectedPageIndex.value = Math.max(0, Math.min(pages.value.length - 1, index));
  selectedObjectID.value = "";
  if (narrowEditor.value) pagesPanelOpen.value = false;
  if (saveStatus.value !== "saved" && saveStatus.value !== "saving") persistOfflineDraft();
}

function selectObject(object: CanvasObject) {
  if (object.locked || busy.value) return;
  selectedObjectID.value = object.id;
  showProperties("style");
}

function clearSelection() {
  selectedObjectID.value = "";
}

function objectStyle(object: CanvasObject) {
  return {
    left: `${object.x * displayScale.value}px`,
    top: `${object.y * displayScale.value}px`,
    width: `${object.width * displayScale.value}px`,
    height: `${object.height * displayScale.value}px`,
    transform: `rotate(${object.rotation}deg)`,
    zIndex: object.zIndex + 2,
    opacity: object.visible ? 1 : 0,
  };
}

function objectText(object: CanvasObject) {
  return typeof object.props.text === "string" ? object.props.text : "";
}

function objectFontSize(object: CanvasObject) {
  const value = Number(object.props.fontSize ?? 36);
  return Math.max(8, value * displayScale.value);
}

function objectColor(object: CanvasObject) {
  return typeof object.props.color === "string" ? object.props.color : "#2B1E3E";
}

function objectFontFamily(object: CanvasObject) {
  return typeof object.props.fontFamily === "string" ? object.props.fontFamily : "Noto Serif SC";
}

function objectAlign(object: CanvasObject) {
  return typeof object.props.align === "string" ? object.props.align : "left";
}

function textObjectStyle(object: CanvasObject): CSSProperties {
  return {
    color: objectColor(object),
    fontSize: `${objectFontSize(object)}px`,
    fontFamily: objectFontFamily(object),
    fontWeight: String(object.props.fontWeight ?? 400),
    letterSpacing: `${Number(object.props.letterSpacing ?? 0) * displayScale.value}px`,
    writingMode: object.props.vertical ? "vertical-rl" : "horizontal-tb",
    textAlign: objectAlign(object) as CSSProperties["textAlign"],
    lineHeight: String(object.props.lineHeight ?? 1.35),
    whiteSpace: "pre-wrap",
  };
}

function previewTextObjectStyle(object: CanvasObject): CSSProperties {
  return {
    color: objectColor(object),
    fontSize: previewFontSize(object),
    fontFamily: objectFontFamily(object),
    fontWeight: String(object.props.fontWeight ?? 400),
    letterSpacing: `${Number(object.props.letterSpacing ?? 0) * previewWidth.value / previewPageSize.value.width}px`,
    writingMode: object.props.vertical ? "vertical-rl" : "horizontal-tb",
    textAlign: objectAlign(object) as CSSProperties["textAlign"],
    lineHeight: String(object.props.lineHeight ?? 1.35),
    whiteSpace: "pre-wrap",
  };
}

function objectShapeStyle(object: CanvasObject) {
  return {
    background: typeof object.props.fill === "string" ? object.props.fill : "#F3C9A7",
    borderRadius: `${Number(object.props.borderRadius ?? 22) * displayScale.value}px`,
    border: object.props.border ? `${Number(object.props.borderWidth ?? 2) * displayScale.value}px solid ${String(object.props.border)}` : undefined,
  };
}

function objectImageURL(object: CanvasObject) {
  return typeof object.props.src === "string" ? object.props.src : "";
}

function beginDrag(event: PointerEvent, object: CanvasObject) {
  if (object.locked) return;
  event.preventDefault();
  event.stopPropagation();
  selectObject(object);
  selectedObjectID.value = object.id;
  const target = event.currentTarget as HTMLElement;
  target.setPointerCapture?.(event.pointerId);
  gesture.value = {
    kind: "drag",
    pointerId: event.pointerId,
    startX: event.clientX,
    startY: event.clientY,
    originX: object.x,
    originY: object.y,
    originWidth: object.width,
    originHeight: object.height,
    moved: false,
  };
}

function beginResize(event: PointerEvent, object: CanvasObject) {
  if (object.locked) return;
  event.preventDefault();
  event.stopPropagation();
  const target = event.currentTarget as HTMLElement;
  target.setPointerCapture?.(event.pointerId);
  gesture.value = {
    kind: "resize",
    pointerId: event.pointerId,
    startX: event.clientX,
    startY: event.clientY,
    originX: object.x,
    originY: object.y,
    originWidth: object.width,
    originHeight: object.height,
    moved: false,
  };
}

function moveGesture(event: PointerEvent) {
  if (!gesture.value || !selectedObject.value) return;
  const current = gesture.value;
  if (event.pointerId !== current.pointerId) return;
  const dx = (event.clientX - current.startX) / displayScale.value;
  const dy = (event.clientY - current.startY) / displayScale.value;
  if (!current.moved && Math.abs(dx) < 1 && Math.abs(dy) < 1) return;
  current.moved = true;
  const object = selectedObject.value;
  if (current.kind === "drag") {
    object.x = Math.round(Math.max(-object.width * 0.3, Math.min(pageSize.value.width - object.width * 0.7, current.originX + dx)));
    object.y = Math.round(Math.max(-object.height * 0.3, Math.min(pageSize.value.height - object.height * 0.7, current.originY + dy)));
  } else {
    object.width = Math.round(Math.max(40, Math.min(pageSize.value.width - object.x, current.originWidth + dx)));
    object.height = Math.round(Math.max(36, Math.min(pageSize.value.height - object.y, current.originHeight + dy)));
  }
}

function endGesture() {
  if (gesture.value?.moved) {
    const state = snapshot();
    if (state && state !== lastSnapshot.value) {
      const trimmed = history.value.slice(0, historyIndex.value + 1);
      trimmed.push(state);
      if (trimmed.length > 60) trimmed.shift();
      history.value = trimmed;
      historyIndex.value = trimmed.length - 1;
      lastSnapshot.value = state;
    }
    markChanged();
  }
  gesture.value = null;
}

function addTextObject() {
  if (!activePage.value) return;
  const object = createTextObject("写下正文", {
    x: Math.round(pageSize.value.width * 0.16),
    y: Math.round(pageSize.value.height * 0.68),
    width: Math.round(pageSize.value.width * 0.68),
    height: 150,
    zIndex: Math.max(0, ...activePage.value.objects.map((item) => item.zIndex)) + 1,
  });
  activePage.value.objects.push(object);
  selectedObjectID.value = object.id;
  rightTab.value = "style";
}

function addShapeObject() {
  if (!activePage.value) return;
  const object: CanvasObject = {
    id: createId("obj"),
    type: "shape",
    x: Math.round(pageSize.value.width * 0.3),
    y: Math.round(pageSize.value.height * 0.28),
    width: 260,
    height: 180,
    rotation: 0,
    zIndex: Math.max(0, ...activePage.value.objects.map((item) => item.zIndex)) + 1,
    visible: true,
    locked: false,
    name: "色块",
    props: { fill: "#F3C9A7", borderRadius: 24 },
  };
  activePage.value.objects.push(object);
  selectedObjectID.value = object.id;
  rightTab.value = "style";
}

function addStickerObject() {
  if (!activePage.value) return;
  const object: CanvasObject = {
    id: createId("obj"),
    type: "sticker",
    x: 120,
    y: 120,
    width: 120,
    height: 120,
    rotation: 0,
    zIndex: Math.max(0, ...activePage.value.objects.map((item) => item.zIndex)) + 1,
    visible: true,
    locked: false,
    name: "小星星",
    props: { glyph: "✦", color: "#F5B84B", size: 68 },
  };
  activePage.value.objects.push(object);
  selectedObjectID.value = object.id;
  rightTab.value = "style";
}

async function uploadImage(file: File, target: "object" | "background" | "replace") {
  if (!file || !activePage.value) return;
  if (busy.value) return;
  const targetPage = activePage.value;
  const targetObject = target === "replace" ? selectedObject.value : undefined;
  if (target === "replace" && (!targetObject || targetObject.type !== "image" || targetObject.locked)) return;
  const targetSize = RATIO_SIZES[targetPage.ratio];
  filesUploading.value = true;
  actionError.value = "";
  try {
    const asset = await api.upload<{ url: string; name: string }>("/api/v1/media/uploads", file);
    if (disposed || !pages.value.includes(targetPage)) return;
    if (target === "background") {
      targetPage.background = asset.url;
    } else if (targetObject) {
      targetObject.props.src = asset.url;
      targetObject.props.alt = asset.name;
    } else {
      const object: CanvasObject = {
        id: createId("obj"),
        type: "image",
        x: Math.round(targetSize.width * 0.14),
        y: Math.round(targetSize.height * 0.14),
        width: Math.round(targetSize.width * 0.4),
        height: Math.round(targetSize.height * 0.36),
        rotation: 0,
        zIndex: Math.max(0, ...activePage.value.objects.map((item) => item.zIndex)) + 1,
        visible: true,
        locked: false,
        name: asset.name || "图片",
        props: { src: asset.url, alt: asset.name || "" },
      };
      targetPage.objects.push(object);
      selectedObjectID.value = object.id;
    }
    toast.success(target === "background" ? "页面背景已替换" : targetObject ? "图片已替换，位置和大小保持不变" : "图片已加入画布");
  } catch (error) {
    actionError.value = formatApiError(error);
  } finally {
    filesUploading.value = false;
  }
}

async function openAssetPicker(target: "object" | "background") {
  if (busy.value) return;
  assetPickerTarget.value = target;
  assetPickerOpen.value = true;
  pickerLoading.value = true;
  pickerError.value = "";
  try {
    pickerAssets.value = await api.get<typeof pickerAssets.value>("/api/v1/media/assets");
  } catch (error) {
    pickerError.value = formatApiError(error);
  } finally {
    pickerLoading.value = false;
  }
}

function applyPickedAsset(asset: { url: string; name: string }) {
  if (!activePage.value) return;
  if (assetPickerTarget.value === "background") {
    activePage.value.background = asset.url;
  } else {
    const object: CanvasObject = {
      id: createId("obj"),
      type: "image",
      x: Math.round(pageSize.value.width * 0.14),
      y: Math.round(pageSize.value.height * 0.14),
      width: Math.round(pageSize.value.width * 0.4),
      height: Math.round(pageSize.value.height * 0.36),
      rotation: 0,
      zIndex: Math.max(0, ...activePage.value.objects.map((item) => item.zIndex)) + 1,
      visible: true,
      locked: false,
      name: asset.name || "图片",
      props: { src: asset.url, alt: asset.name || "" },
    };
    activePage.value.objects.push(object);
    selectedObjectID.value = object.id;
  }
  assetPickerOpen.value = false;
  toast.success(assetPickerTarget.value === "background" ? "页面背景已替换" : "图片已加入画布");
}

function onAddImage(event: Event) {
  const file = (event.target as HTMLInputElement).files?.[0];
  if (file) void uploadImage(file, "object");
  (event.target as HTMLInputElement).value = "";
}

function onBackgroundUpload(event: Event) {
  const file = (event.target as HTMLInputElement).files?.[0];
  if (file) void uploadImage(file, "background");
  (event.target as HTMLInputElement).value = "";
}

function onReplaceImage(event: Event) {
  const input = event.target as HTMLInputElement;
  const file = input.files?.[0];
  if (file) void uploadImage(file, "replace");
  input.value = "";
}

function addPage(kind: BookPage["kind"] = "page") {
  if (!doc.value || busy.value) return;
  if (pageLimitReached.value) {
    toast.info(`当前会员权益最多支持 ${pageLimit.value} 页`);
    return;
  }
  const page = createEmptyPage(pages.value.length, activePage.value?.ratio ?? "4:3", kind);
  doc.value.pages.push(page);
  selectedPageIndex.value = doc.value.pages.length - 1;
  selectedObjectID.value = "";
  toast.success("新页面已添加");
}

function duplicatePage() {
  if (!activePage.value || !doc.value || busy.value) return;
  if (pageLimitReached.value) { toast.info(`当前会员权益最多支持 ${pageLimit.value} 页`); return; }
  const copy = clone(activePage.value);
  copy.id = createId("pg");
  copy.objects = copy.objects.map((object) => ({ ...object, id: createId("obj") }));
  doc.value.pages.splice(selectedPageIndex.value + 1, 0, copy);
  selectedPageIndex.value++;
  selectedObjectID.value = "";
  doc.value.pages.forEach((page, index) => { page.index = index; });
}

function deletePage() {
  if (!doc.value || busy.value) return;
  if (doc.value.pages.length <= 1) {
    toast.info("星页至少需要保留一页");
    return;
  }
  if (!window.confirm("删除当前页面？这个操作可以撤销。")) return;
  doc.value.pages.splice(selectedPageIndex.value, 1);
  selectedPageIndex.value = Math.max(0, selectedPageIndex.value - 1);
  selectedObjectID.value = "";
  doc.value.pages.forEach((page, index) => { page.index = index; });
}

function deleteSelectedObject() {
  if (!activePage.value || !selectedObject.value || selectedObject.value.locked || busy.value) return;
  activePage.value.objects = activePage.value.objects.filter((object) => object.id !== selectedObjectID.value);
  selectedObjectID.value = "";
}

function duplicateSelectedObject() {
  if (!activePage.value || !selectedObject.value) return;
  const copy = duplicateObject(selectedObject.value);
  copy.zIndex = Math.max(0, ...activePage.value.objects.map((item) => item.zIndex)) + 1;
  activePage.value.objects.push(copy);
  selectedObjectID.value = copy.id;
}

function toggleVisible(object: CanvasObject) {
  object.visible = !object.visible;
}

function toggleLocked(object: CanvasObject) {
  object.locked = !object.locked;
  if (object.locked && selectedObjectID.value === object.id) selectedObjectID.value = "";
}

function moveLayer(object: CanvasObject, direction: number) {
  if (object.locked || busy.value) return;
  const next = object.zIndex + direction;
  const collision = activePage.value?.objects.find((item) => item.id !== object.id && item.zIndex === next);
  if (collision) collision.zIndex = object.zIndex;
  object.zIndex = Math.max(0, next);
}

function pageLabel(page: BookPage, index: number) {
  if (page.kind === "cover") return "封面";
  if (page.kind === "back-cover") return "封底";
  return `第 ${index + 1} 页`;
}

function changePageRatio(ratio: PageRatio) {
  if (!activePage.value) return;
  activePage.value.ratio = ratio;
  if (doc.value) doc.value.meta.ratio = ratio;
}

function updateObjectProp(key: string, value: unknown) {
  if (selectedObject.value && !selectedObject.value.locked && !busy.value) selectedObject.value.props[key] = value;
}

function inputValue(event: Event): string {
  return (event.target as HTMLInputElement | HTMLTextAreaElement | HTMLSelectElement).value;
}

function inputNumber(event: Event): number {
  return Number((event.target as HTMLInputElement).value);
}

function stringProp(object: CanvasObject, key: string, fallback = ""): string {
  const value = object.props[key];
  return typeof value === "string" ? value : fallback;
}

function numberProp(object: CanvasObject, key: string, fallback = 0): number {
  const value = Number(object.props[key]);
  return Number.isFinite(value) ? value : fallback;
}

function setSelectedNumber(key: "x" | "y" | "width" | "height" | "rotation" | "zIndex", event: Event) {
  if (!selectedObject.value || selectedObject.value.locked || busy.value) return;
  const value = inputNumber(event);
  if (!Number.isFinite(value)) return;
  selectedObject.value[key] = key === "width" || key === "height" ? Math.max(1, value) : key === "zIndex" ? Math.max(0, Math.round(value)) : value;
}

async function copyLocalDocument() {
  try {
    await navigator.clipboard.writeText(JSON.stringify(doc.value, null, 2));
    toast.success("本地内容已复制到剪贴板");
  } catch (error) { actionError.value = `复制失败：${formatApiError(error)}`; }
}

function speak(text: string) {
  if (!text || typeof speechSynthesis === "undefined") {
    toast.info("当前浏览器不支持朗读预览");
    return;
  }
  window.speechSynthesis.cancel();
  const utterance = new SpeechSynthesisUtterance(text);
  utterance.lang = "zh-CN";
  utterance.rate = 0.92;
  utterance.pitch = 1.02;
  const preferred = currentVoice.value;
  const voice = window.speechSynthesis.getVoices().find((item) =>
    preferred?.gender === "男" ? /male|yunxi|kangkang/i.test(item.name) : /female|xiaoxiao|tingting/i.test(item.name),
  );
  if (voice) utterance.voice = voice;
  speaking.value = true;
  navigator.vibrate?.(10);
  utterance.onend = () => {
    speaking.value = false;
    if (previewOpen.value && previewIndex.value < pages.value.length - 1) {
      window.setTimeout(() => {
        previewIndex.value++;
      }, 600);
    }
  };
  utterance.onerror = () => {
    speaking.value = false;
  };
  window.speechSynthesis.speak(utterance);
}

function stopSpeaking() {
  window.speechSynthesis?.cancel();
  speaking.value = false;
}

function openPreview(index = selectedPageIndex.value) {
  previewIndex.value = index;
  previewRatio.value = "";
  previewOpen.value = true;
}

function closePreview() {
  stopSpeaking();
  previewOpen.value = false;
  previewRatio.value = "";
}

function previewObjectStyle(object: CanvasObject) {
  const scale = previewWidth.value / previewPageSize.value.width;
  return {
    left: `${object.x * scale}px`,
    top: `${object.y * scale}px`,
    width: `${object.width * scale}px`,
    height: `${object.height * scale}px`,
    transform: `rotate(${object.rotation}deg)`,
    zIndex: object.zIndex + 1,
  };
}

function turnPreview(direction: number) {
  stopSpeaking();
  previewIndex.value = Math.max(0, Math.min(pages.value.length - 1, previewIndex.value + direction));
}

function onPreviewKeydown(event: KeyboardEvent) {
  if ((event.target as HTMLElement).matches("input, select, textarea")) return;
  if (event.key === "ArrowLeft" || event.key === "ArrowRight") {
    event.preventDefault();
    turnPreview(event.key === "ArrowLeft" ? -1 : 1);
  }
}

async function refreshSceneEstimate() {
  if (!work.value || !activePage.value || !aiPanelOpen.value || busy.value) return;
  const version = ++sceneEstimateVersion;
  sceneEstimateLoading.value = true;
  sceneEstimateError.value = "";
  sceneEstimate.value = null;
  try {
    const result = await api.post<JobEstimate>("/api/v1/jobs/estimate", {
      workId: work.value.id, capability: "page_image", prompt: aiPrompt.value,
      parameters: { pageId: activePage.value.id, style: aiStyle.value, ratio: activePage.value.ratio },
    });
    if (!disposed && version === sceneEstimateVersion) sceneEstimate.value = result;
  } catch (error) {
    if (!disposed && version === sceneEstimateVersion) sceneEstimateError.value = formatApiError(error);
  } finally {
    if (!disposed && version === sceneEstimateVersion) sceneEstimateLoading.value = false;
  }
}

function previewFontSize(object: CanvasObject) {
  const scale = previewWidth.value / previewPageSize.value.width;
  return `${Number(object.props.fontSize ?? 36) * scale}px`;
}

async function generateScene() {
  if (!work.value || !activePage.value || busy.value || sceneEstimateLoading.value || !sceneEstimate.value?.canRun) return;
  if (!aiPrompt.value.trim()) {
    toast.info("先描述你想要的画面");
    return;
  }
  if (activePage.value.background && !window.confirm(`本次生成预计 ${sceneEstimate.value.cost} 积分，将替换当前页面背景。继续生成？`)) return;
  aiGenerating.value = true;
  aiError.value = "";
  try {
    if (!await saveDocument()) { aiError.value = "请先解决保存问题，再生成画面。"; return; }
    const job = await api.post<Job>(`/api/v1/works/${work.value.id}/pages/${activePage.value.id}/generate`, {
      // 角色一致性由服务端统一注入，避免前端重复拼接造成漂移。
      prompt: aiPrompt.value,
      style: aiStyle.value,
      ratio: activePage.value.ratio,
    });
    aiJob.value = job;
    jobWatcher?.cancel();
    jobWatcher = watchJob(job.id, (progress) => {
      aiJob.value = progress;
    });
    await jobWatcher.promise;
    await reloadDocument();
    toast.success("场景画面已生成并应用");
    aiPanelOpen.value = false;
  } catch (error) {
    aiError.value = formatApiError(error);
  } finally {
    aiGenerating.value = false;
    aiJob.value = null;
    jobWatcher = null;
  }
}

async function openBatchPanel() {
  if (!work.value || busy.value) return;
  aiPanelOpen.value = true;
  batchLoading.value = true;
  batchEstimate.value = null;
  aiError.value = "";
  try {
    if (!await saveDocument()) { aiError.value = "保存完成后才能计算最新页面的积分。"; return; }
    batchEstimate.value = await api.get(`/api/v1/works/${work.value.id}/pages/generation-estimate`);
  } catch (error) {
    aiError.value = formatApiError(error);
  } finally {
    batchLoading.value = false;
  }
}

async function generateAllPages() {
  if (!work.value || busy.value || !batchEstimate.value?.canRun) return;
  if (!window.confirm(`生成全部 ${batchEstimate.value.pageCount} 页，预计 ${batchEstimate.value.totalCost} 积分。已有页面背景会被替换，是否继续？`)) return;
  batchGenerating.value = true;
  aiError.value = "";
  batchProgress.value = { done: 0, total: batchEstimate.value.pageCount, failed: 0 };
  const runID = ++batchRunID;
  try {
    if (!await saveDocument()) { aiError.value = "保存失败，尚未提交批量生成。"; return; }
    const result = await api.post<{ jobs: Job[]; totalCost: number; pageCount: number }>(
      `/api/v1/works/${work.value.id}/pages/generate-all`,
    );
    batchProgress.value.total = result.jobs.length;
    batchJobIDs.value = result.jobs.map((job) => job.id);
    for (const job of result.jobs) {
      if (runID !== batchRunID) break;
      const watcher = watchJob(job.id, () => undefined);
      batchWatchers.add(watcher);
      try {
        await watcher.promise;
        if (runID === batchRunID) batchProgress.value.done += 1;
      } catch {
        if (runID === batchRunID) batchProgress.value.failed += 1;
      } finally {
        batchWatchers.delete(watcher);
      }
    }
    if (runID !== batchRunID) return;
    await reloadDocument();
    await session.refreshProfile();
    batchEstimate.value = await api.get(`/api/v1/works/${work.value.id}/pages/generation-estimate`);
    if (batchProgress.value.failed) toast.info(`已完成 ${batchProgress.value.done} 页，${batchProgress.value.failed} 页失败，失败积分已退回`);
    else toast.success(`已生成全部 ${batchProgress.value.done} 页场景`);
  } catch (error) {
    aiError.value = formatApiError(error);
  } finally {
    if (runID === batchRunID) {
      batchGenerating.value = false;
      batchJobIDs.value = [];
    }
  }
}

async function cancelBatchGeneration() {
  if (!work.value || !batchGenerating.value || batchCanceling.value) return;
  batchCanceling.value = true;
  try {
    const result = await api.post<{ canceled: number; skipped: number; jobIds: string[] }>(
      `/api/v1/works/${work.value.id}/pages/generation-cancel`,
    );
    batchRunID += 1;
    batchWatchers.forEach((watcher) => watcher.cancel());
    batchWatchers.clear();
    batchGenerating.value = false;
    batchJobIDs.value = [];
    await reloadDocument();
    await session.refreshProfile();
    toast.info(`已取消 ${result.canceled} 个生成任务，冻结积分已退回`);
  } catch (error) {
    toast.error(formatApiError(error));
  } finally {
    batchCanceling.value = false;
  }
}

async function reloadDocument(expectedRestoreScope?: string) {
  if (!work.value) return;
  const workID = work.value.id;
  const next = await api.get<BookDocument>(`/api/v1/works/${workID}/editor`);
  if (disposed || work.value?.id !== workID || (expectedRestoreScope && expectedRestoreScope !== versionRestoreScope())) return;
  if (!next || next.workId !== workID || !Array.isArray(next.pages) || !next.pages.length) throw new Error("已保存文档无法读取，请继续查询核对。");
  suppressed = true;
  const pageID = activePage.value?.id;
  doc.value = clone(next);
  savedSnapshot = snapshot();
  currentServerRevision.value = next.revision;
  saveError.value = "";
  saveUnconfirmed.value = false;
  const index = doc.value.pages.findIndex((page) => page.id === pageID);
  selectedPageIndex.value = index >= 0 ? index : Math.min(selectedPageIndex.value, doc.value.pages.length - 1);
  selectedObjectID.value = "";
  nextTick(() => {
    suppressed = false;
    loadHistory();
    saveStatus.value = "saved";
    lastSavedAt.value = new Date(next.updatedAt);
  });
}

async function generateNarration() {
  if (!work.value || !activePage.value || busy.value) return;
  const page = activePage.value;
  const text = activePage.value.narration.trim();
  if (!text) {
    toast.info("先写下这一页的旁白");
    return;
  }
  narrating.value = true;
  actionError.value = "";
  try {
    const estimate = await api.post<JobEstimate>("/api/v1/jobs/estimate", { workId: work.value.id, capability: "tts", prompt: text, parameters: { voice: page.audioVoiceId || "star-gentle", speed: 0.92 } });
    if (!estimate.canRun) { actionError.value = estimate.blockedReason || "当前积分不足，无法生成旁白。"; return; }
    if (!window.confirm(`为当前页生成旁白，预计 ${estimate.cost} 积分，是否继续？`)) return;
    if (!await saveDocument()) { actionError.value = "保存失败，尚未提交旁白生成。"; return; }
    const job = await api.post<Job>(`/api/v1/works/${work.value.id}/pages/${activePage.value.id}/tts`, {
      text,
      voice: activePage.value.audioVoiceId || "star-gentle",
      speed: 0.92,
    });
    jobWatcher?.cancel();
    jobWatcher = watchJob(job.id);
    await jobWatcher.promise;
    if (disposed) return;
    // TTS 在服务端更新页面和文档版本，必须一起取回，避免后续保存误报版本冲突。
    await reloadDocument();
    toast.success("旁白已准备好，可在预览中朗读");
  } catch (error) {
    actionError.value = formatApiError(error);
  } finally {
    narrating.value = false;
    jobWatcher = null;
  }
}

function selectMusic(item: Music) {
  if (!activePage.value || !doc.value) return;
  activePage.value.musicId = item.id;
  if (!doc.value.musicId) {
    doc.value.musicId = item.id;
    doc.value.musicTitle = item.title;
  }
  toast.success(`已为当前页选择「${item.title}」`);
}

async function openVersions() {
  if (!work.value || busy.value) return;
  const scope = versionRestoreScope();
  versionsOpen.value = true;
  versionsLoading.value = true;
  versionsError.value = "";
  try {
    const result = await api.get<typeof versions.value>(`/api/v1/works/${work.value.id}/versions`);
    if (!disposed && scope === versionRestoreScope()) versions.value = result;
  } catch (error) {
    if (!disposed && scope === versionRestoreScope()) versionsError.value = formatApiError(error);
  } finally {
    if (!disposed && scope === versionRestoreScope()) versionsLoading.value = false;
  }
}

async function restoreVersion(versionID: string) {
  if (!work.value || busy.value) return;
  if (!window.confirm("恢复这个版本？当前内容会作为一个新版本保留。")) return;
  const scope = versionRestoreScope();
  versionRestoring.value = true;
  versionsError.value = "";
  restoreCanRefresh.value = false;
  try {
    if (!await saveDocument()) { versionsError.value = "当前修改未保存，请先处理保存问题。"; return; }
    if (!doc.value || disposed || scope !== versionRestoreScope()) return;
    const pending = { requestKey: createRequestKey(), versionId: versionID, expectedRevision: doc.value.revision };
    restoreRequest.value = pending;
    restoreNeedsCheck.value = true;
    restoreCanRetry.value = false;
    rememberVersionRestore(scope, pending);
    await submitVersionRestore(scope, pending);
  } catch (error) {
    if (!disposed && scope === versionRestoreScope()) versionsError.value = formatApiError(error);
  } finally {
    if (!disposed && scope === versionRestoreScope()) versionRestoring.value = false;
  }
}

function versionRestoreScope() { return `${session.user?.id || work.value?.ownerId || ""}:${String(route.params.id || work.value?.id || "")}:${session.generation || 0}:${restoreEpoch}`; }
function versionRestoreStorageKey(scope = versionRestoreScope()) { return `starpage.editor.restore.${scope.split(":").slice(0, -2).join(":")}`; }
function rememberVersionRestore(scope: string, value: typeof restoreRequest.value) {
  try { if (value) sessionStorage.setItem(versionRestoreStorageKey(scope), JSON.stringify(value)); else sessionStorage.removeItem(versionRestoreStorageKey(scope)); } catch {}
}
function restorePendingVersion() {
  restoreNeedsCheck.value = false;
  restoreChecking.value = false;
  restoreCanRetry.value = false;
  restoreCanRefresh.value = false;
  restoreRequest.value = null;
  try {
    const saved = JSON.parse(sessionStorage.getItem(versionRestoreStorageKey()) || "null");
    if (!saved || typeof saved.requestKey !== "string" || !/^[A-Za-z0-9_-]{8,100}$/.test(saved.requestKey) || typeof saved.versionId !== "string" || !saved.versionId || saved.versionId.length > 200 || !Number.isSafeInteger(saved.expectedRevision) || saved.expectedRevision < 1) return;
    restoreRequest.value = { requestKey: saved.requestKey, versionId: saved.versionId, expectedRevision: saved.expectedRevision };
    restoreNeedsCheck.value = true;
    versionsOpen.value = true;
    versionsError.value = "上次历史恢复结果尚未确认，请先查询原恢复操作。";
  } catch {}
}

async function completeVersionRestore(scope: string) {
  await reloadDocument(scope);
  if (disposed || scope !== versionRestoreScope()) return;
  rememberVersionRestore(scope, null);
  restoreRequest.value = null;
  restoreNeedsCheck.value = false;
  restoreCanRetry.value = false;
  versionsError.value = "";
  versionsOpen.value = false;
  clearOfflineDraft();
  toast.success("已恢复所选版本");
}

async function submitVersionRestore(scope: string, pending: NonNullable<typeof restoreRequest.value>) {
  let committed = false;
  try {
    const restored = await api.post<BookDocument>(`/api/v1/works/${work.value!.id}/versions/${pending.versionId}/restore`, { requestKey: pending.requestKey, expectedRevision: pending.expectedRevision });
    if (disposed || scope !== versionRestoreScope()) return;
    if (!restored || restored.workId !== work.value?.id || restored.revision !== pending.expectedRevision + 1) throw new ApiError("恢复结果尚未确认，请查询原恢复操作。", 0, 1504);
    committed = true;
    await completeVersionRestore(scope);
  } catch (error) {
    if (disposed || scope !== versionRestoreScope()) return;
    if (!committed && error instanceof ApiError && !error.commitUnconfirmed) {
      rememberVersionRestore(scope, null);
      restoreRequest.value = null;
      restoreNeedsCheck.value = false;
      restoreCanRetry.value = false;
      restoreCanRefresh.value = error.status === 409;
    }
    versionsError.value = formatApiError(error);
  }
}

async function refreshVersionDraft() {
  if (!restoreCanRefresh.value || busy.value || !work.value) return;
  if (snapshot() !== savedSnapshot) { versionsError.value = "当前仍有未保存内容，请先保存或处理文档冲突。"; return; }
  const scope = versionRestoreScope();
  versionRestoring.value = true;
  try {
    await reloadDocument(scope);
    if (!disposed && scope === versionRestoreScope()) { restoreCanRefresh.value = false; versionsError.value = ""; }
  } catch (error) { if (!disposed && scope === versionRestoreScope()) versionsError.value = formatApiError(error); }
  finally { if (!disposed && scope === versionRestoreScope()) versionRestoring.value = false; }
}

async function inspectVersionRestore() {
  if (!work.value || !restoreRequest.value || versionRestoring.value || restoreChecking.value) return;
  const scope = versionRestoreScope();
  const pending = restoreRequest.value;
  restoreChecking.value = true;
  restoreCanRetry.value = false;
  versionsError.value = "";
  try {
    const result = await api.get<{ requestKey: string; workId: string; operation: string; revision: number } | null>(`/api/v1/works/${work.value.id}/editor/commands/${pending.requestKey}`);
    if (disposed || scope !== versionRestoreScope()) return;
    if (!result) {
      restoreCanRetry.value = true;
      versionsError.value = "暂未找到原恢复结果。可以继续查询，或使用同一请求显式重试。";
      return;
    }
    if (result.requestKey !== pending.requestKey || result.workId !== work.value.id || result.operation !== "restore_version" || result.revision !== pending.expectedRevision + 1) throw new Error("原操作结果与这次恢复不一致，请继续核对。");
    await completeVersionRestore(scope);
  } catch (error) { if (!disposed && scope === versionRestoreScope()) versionsError.value = formatApiError(error); }
  finally { if (!disposed && scope === versionRestoreScope()) restoreChecking.value = false; }
}

async function retryVersionRestore() {
  if (!work.value || !restoreRequest.value || !restoreCanRetry.value || versionRestoring.value || restoreChecking.value) return;
  const pending = restoreRequest.value;
  const scope = versionRestoreScope();
  restoreCanRetry.value = false;
  versionRestoring.value = true;
  versionsError.value = "";
  try { await submitVersionRestore(scope, pending); }
  finally { if (!disposed && scope === versionRestoreScope()) versionRestoring.value = false; }
}

async function compareVersion(versionID: string) {
  if (!work.value || busy.value) return;
  versionDiffLoading.value = true;
  try {
    if (!await saveDocument()) { versionsError.value = "当前修改未保存，尚不能与最新草稿对比。"; return; }
    versionDiff.value = await api.get<typeof versionDiff.value>(`/api/v1/works/${work.value.id}/versions/${versionID}/diff`);
    versionDiffOpen.value = true;
  } catch (error) {
    versionsError.value = formatApiError(error);
  } finally {
    versionDiffLoading.value = false;
  }
}

async function publish() {
  if (!work.value || busy.value) return;
  publishing.value = true;
  actionError.value = "";
  try {
    if (!await saveDocument()) { actionError.value = "保存失败，尚未提交发布。"; return; }
    if (await publicationAction.start(work.value.id, 'publish', { expectedRevision: doc.value?.revision })) { publishOpen.value = false; toast.success('作品已提交审核'); }
    else { actionError.value = publicationAction.error; if (publicationAction.needsCheck) publishOpen.value = false; }
  } catch (error) {
    actionError.value = formatApiError(error);
  } finally {
    publishing.value = false;
  }
}

function exportScope() { return `${session.user?.id || work.value?.ownerId || ''}:${work.value?.id || ''}`; }
function exportStorageKey(scope = exportScope()) { return `starpage.editor.export.${scope}`; }
function rememberExport(scope:string,value:{requestKey:string;jobId?:string}|null) { try { if(value)sessionStorage.setItem(exportStorageKey(scope),JSON.stringify(value));else sessionStorage.removeItem(exportStorageKey(scope)); } catch {} }
function restoreExport() {
  exportNeedsCheck.value=false;exportRequestKey.value='';exportJob.value=null;exportArtifact.value=null;
  try { const pending=JSON.parse(sessionStorage.getItem(exportStorageKey())||'null');if(!pending||typeof pending.requestKey!=='string'||pending.requestKey.length>100||!pending.requestKey)return;if(pending.jobId!==undefined&&(typeof pending.jobId!=='string'||pending.jobId.length>200))return;exportRequestKey.value=pending.requestKey;exportNeedsCheck.value=true;exportOpen.value=true;exportError.value='上次导出结果尚未确认，请查询原任务继续核对。'; } catch {}
}

async function observeExport(job:Job,scope:string,confirmedRead=false) {
  if(!job?.id)throw new ApiError('导出响应缺少任务标识，请查询原请求',0,1504);
  exportJob.value=job;rememberExport(scope,{requestKey:exportRequestKey.value,jobId:job.id});
  let finished=job;
  if(!['succeeded','failed','canceled'].includes(job.status)) {
    jobWatcher?.cancel();jobWatcher=watchJob(job.id,progress=>{if(!disposed&&scope===exportScope())exportJob.value=progress;});
    try { finished=await jobWatcher.promise; }
    catch(error) { if(exportJob.value?.id===job.id&&['failed','canceled'].includes(exportJob.value.status))finished=exportJob.value;else throw error; }
  }
  if(disposed||scope!==exportScope())return;
  exportJob.value=finished;
  if(finished.status==='failed'||finished.status==='canceled') { exportNeedsCheck.value=false;exportRequestKey.value='';rememberExport(scope,null);throw new Error(finished.error||'导出未完成，已结束原任务。'); }
  const artifact=finished.output?.artifact as Artifact|undefined;
  if(!artifact?.url){if(confirmedRead){exportNeedsCheck.value=false;exportRequestKey.value='';rememberExport(scope,null);}throw new Error('导出任务未返回可下载文件，已保留原任务供核对后显式重新导出。');}
  exportArtifact.value=artifact;exportNeedsCheck.value=false;exportRequestKey.value='';rememberExport(scope,null);toast.success('导出完成，原版本文件已生成');
}

async function inspectExport() {
  if(!work.value||busy.value||exportChecking.value||exportGenerating.value||!exportRequestKey.value)return;
  const scope=exportScope();exportChecking.value=true;exportError.value='';
  try {
    const result=await api.get<JobList>('/api/v1/jobs',{requestKey:exportRequestKey.value,capability:'export',page:1,pageSize:20});
    if(disposed||scope!==exportScope())return;
    const original=result.items.find(job=>job.requestKey===exportRequestKey.value&&job.workId===work.value?.id);
    if(!original){exportError.value='尚未找到原任务，请继续查询核对；当前不会重复创建导出。';return;}
    exportGenerating.value=true;await observeExport(original,scope,true);
  } catch(error) { if(!disposed&&scope===exportScope())exportError.value=formatApiError(error); }
  finally { if(!disposed&&scope===exportScope()){exportChecking.value=false;exportGenerating.value=false;}jobWatcher=null; }
}

async function startExport() {
  if (!work.value || busy.value || exportNeedsCheck.value || exportChecking.value || exportEstimateLoading.value || !exportEstimate.value?.canRun) return;
  const scope=exportScope();
  exportGenerating.value = true;
  exportArtifact.value = null;
  exportJob.value = null;
  exportError.value = "";
  try {
    if (!await saveDocument()) { exportError.value = "保存失败，尚未创建导出任务。请返回编辑器处理保存问题。"; return; }
    exportRequestKey.value=createRequestKey();exportNeedsCheck.value=true;rememberExport(scope,{requestKey:exportRequestKey.value});
    const job = await api.post<Job>("/api/v1/exports", {
      workId: work.value.id,
      format: exportFormat.value,
      resolution: exportResolution.value,
      watermark: exportWatermark.value,
      bleed: exportFormat.value === "saddle",
      includeAudio: exportFormat.value === 'capcut',
      requestKey: exportRequestKey.value,
    });
    if(disposed||scope!==exportScope())return;
    await observeExport(job,scope);
  } catch (error) {
    if(!disposed&&scope===exportScope()){
      exportError.value = formatApiError(error);
      if(error instanceof ApiError && !error.commitUnconfirmed && !exportJob.value){exportNeedsCheck.value=false;exportRequestKey.value='';rememberExport(scope,null);}
    }
  } finally {
    if(!disposed&&scope===exportScope())exportGenerating.value = false;
    jobWatcher = null;
  }
}

async function downloadArtifact() {
  if (!exportArtifact.value || downloading.value) return;
  downloading.value = true;
  exportError.value = "";
  try {
    await downloadPrivateFile(exportArtifact.value.url, exportArtifact.value.name);
  } catch (error) {
    exportError.value = formatApiError(error);
  } finally {
    downloading.value = false;
  }
}

function openExport() {
  if (busy.value) return;
  if (memberLevel.value < 2 && exportFormat.value !== "pdf" && exportFormat.value !== "png") {
    exportFormat.value = "pdf";
  }
  exportWatermark.value = memberLevel.value < 2;
  if (memberLevel.value < 3 && exportResolution.value === "4k") {
    exportResolution.value = "1080p";
  }
  exportOpen.value = true;
  void refreshExportEstimate();
}

async function refreshExportEstimate() {
  if (!work.value || !exportOpen.value || exportGenerating.value || exportNeedsCheck.value) return;
  const version = ++exportEstimateVersion;
  exportEstimateLoading.value = true;
  exportEstimateError.value = "";
  exportEstimate.value = null;
  try {
    const result = await api.post<JobEstimate>("/api/v1/jobs/estimate", { workId: work.value.id, capability: "export", parameters: { format: exportFormat.value, resolution: exportResolution.value } });
    if (version === exportEstimateVersion && !disposed) exportEstimate.value = result;
  } catch (error) {
    if (version === exportEstimateVersion && !disposed) exportEstimateError.value = formatApiError(error);
  } finally {
    if (version === exportEstimateVersion && !disposed) exportEstimateLoading.value = false;
  }
}

async function loadCloudVersion() {
  if (busy.value) return;
  if (!window.confirm("载入云端内容将替换当前未保存的编辑，请先复制需要保留的内容。继续载入？")) return;
  try {
    await reloadDocument();
    clearOfflineDraft();
    conflictOpen.value = false;
  } catch (error) { saveError.value = formatApiError(error); }
}

function chooseExportFormat(format: (typeof exportFormats)[number]) {
  if(exportNeedsCheck.value||exportChecking.value||exportGenerating.value)return;
  if (memberLevel.value < format.level) {
    toast.info(format.level >= 3 ? "剪映草稿需要全能版会员权益" : "该格式需要畅享版或更高会员权益");
    return;
  }
  exportFormat.value = format.value;
  exportArtifact.value = null;
}

function onKeydown(event: KeyboardEvent) {
  if (event.defaultPrevented || busy.value || hasDialog.value) return;
  const tag = (event.target as HTMLElement)?.tagName?.toLowerCase();
  const editing = ["input", "textarea", "select"].includes(tag) || (event.target as HTMLElement)?.isContentEditable;
  const command = event.ctrlKey || event.metaKey;
  if (command && event.key.toLowerCase() === "s") {
    event.preventDefault();
    void saveDocument(true);
    return;
  }
  if (editing) return;
  if (command && event.key.toLowerCase() === "z") {
    event.preventDefault();
    if (event.shiftKey) redo();
    else undo();
    return;
  }
  if (command && (event.key === "=" || event.key === "+")) {
    event.preventDefault();
    setZoom(zoomPercent.value + 10);
    return;
  }
  if (command && event.key === "-") {
    event.preventDefault();
    setZoom(zoomPercent.value - 10);
    return;
  }
  if (command && event.key === "0") {
    event.preventDefault();
    zoomPercent.value = 100;
    return;
  }
  if (command && event.key.toLowerCase() === "d" && selectedObject.value) {
    event.preventDefault();
    duplicateSelectedObject();
    return;
  }
  if ((event.key === "Delete" || event.key === "Backspace") && selectedObjectID.value) {
    event.preventDefault();
    deleteSelectedObject();
    return;
  }
  if (event.key === "Escape") {
    selectedObjectID.value = "";
    aiPanelOpen.value = false;
  }
  if (selectedObject.value && !selectedObject.value.locked && event.key.startsWith("Arrow")) {
    const step = event.shiftKey ? 10 : 1;
    if (event.key === "ArrowLeft") selectedObject.value.x -= step;
    if (event.key === "ArrowRight") selectedObject.value.x += step;
    if (event.key === "ArrowUp") selectedObject.value.y -= step;
    if (event.key === "ArrowDown") selectedObject.value.y += step;
    event.preventDefault();
  }
}


function flushDraftBeforeExit(event?: BeforeUnloadEvent) {
  if (saveStatus.value === "saved" && snapshot() === savedSnapshot) return;
  persistOfflineDraft();
  if (event) { event.preventDefault(); event.returnValue = ""; }
}

function onVisibilityChange() { if (document.visibilityState === "hidden") flushDraftBeforeExit(); }

watch(canvasViewport, (element) => {
  resizeObserver?.disconnect();
  if (!element) return;
  updateViewport();
  resizeObserver = new ResizeObserver(updateViewport);
  resizeObserver.observe(element);
});
watch(narrowEditor, (narrow) => { pagesPanelOpen.value = !narrow; propertiesPanelOpen.value = !narrow; }, { immediate: true });
watch([exportFormat, exportResolution], () => { if (exportOpen.value && !exportNeedsCheck.value && !exportGenerating.value) { exportArtifact.value = null; exportJob.value = null; void refreshExportEstimate(); } });
watch([aiPanelOpen, aiStyle, () => activePage.value?.id, () => activePage.value?.ratio], () => void refreshSceneEstimate());

onMounted(async () => {
  void loadDocumentFonts();
  await loadEditor();
  restoreExport();
  restorePendingVersion();
  publicationAction.restore();
  await nextTick();
  updateViewport();
  window.addEventListener("keydown", onKeydown);
  window.addEventListener("resize", updateViewport);
  window.addEventListener("beforeunload", flushDraftBeforeExit);
  document.addEventListener("visibilitychange", onVisibilityChange);
});

onBeforeUnmount(() => {
  disposed = true;
  publicationAction.reset();
  loadVersion += 1;
  exportEstimateVersion += 1;
  sceneEstimateVersion += 1;
  batchRunID += 1;
  window.removeEventListener("keydown", onKeydown);
  window.removeEventListener("resize", updateViewport);
  window.removeEventListener("beforeunload", flushDraftBeforeExit);
  document.removeEventListener("visibilitychange", onVisibilityChange);
  resizeObserver?.disconnect();
  jobWatcher?.cancel();
  batchWatchers.forEach((watcher) => watcher.cancel());
  batchWatchers.clear();
  if (saveTimer) window.clearTimeout(saveTimer);
  if (saveRetryTimer) window.clearTimeout(saveRetryTimer);
  stopSpeaking();
});

async function beforeNavigate() {
  if (!doc.value || !work.value) return true;
  if (busy.value) { actionError.value = "当前操作尚未完成，请完成后再离开编辑器。"; return false; }
  return await saveDocument(false);
}
onBeforeRouteLeave(beforeNavigate);
onBeforeRouteUpdate(beforeNavigate);
watch(() => route.params.id, async () => { restoreEpoch++;jobWatcher?.cancel();restoreNeedsCheck.value=false;restoreRequest.value=null;await loadEditor();restoreExport();restorePendingVersion(); });
watch(() => session.generation, () => publicationAction.restore());
watch([() => session.user?.id, () => session.generation], ([next], [previous]) => { if(!previous&&next===work.value?.ownerId)return;restoreEpoch++;jobWatcher?.cancel();exportNeedsCheck.value=false;exportRequestKey.value='';exportJob.value=null;exportArtifact.value=null;exportChecking.value=false;restoreNeedsCheck.value=false;restoreRequest.value=null;restoreChecking.value=false;versionRestoring.value=false;restoreCanRetry.value=false;restoreCanRefresh.value=false;versionsOpen.value=false;versionsLoading.value=false;versionsError.value='';if(next&&next===work.value?.ownerId)restorePendingVersion(); });
</script>

<template>
  <div v-if="loading" class="editor-loading" role="status" aria-label="正在加载编辑器" aria-busy="true">
    <div class="skeleton editor-loading-head" />
    <div class="editor-loading-body"><div class="skeleton" /><div class="skeleton" /><div class="skeleton" /></div>
  </div>

  <div v-else-if="loadError" class="page-load-error" role="alert"><AppIcon name="book" :size="28" /><strong>编辑器暂时无法加载</strong><p>{{ loadError }}</p><button class="secondary-button" @click="loadEditor">重新加载</button><RouterLink class="ghost-button" to="/works">返回作品</RouterLink></div>

  <div v-else-if="doc && work" class="editor-shell">
    <header class="editor-topbar">
      <div class="editor-top-left">
        <button class="editor-back" :disabled="busy" aria-label="保存并返回作品" @click="router.push('/works')"><AppIcon name="chevron-left" :size="19" /></button>
        <div class="editor-title">
          <input v-model="doc.meta.title" :disabled="busy" maxlength="60" aria-label="作品标题" />
          <span class="save-state" :class="saveStatus" role="status">
            <i v-if="saveStatus === 'saving'" class="spin">◌</i>
            <i v-else-if="saveStatus === 'dirty'" />
            {{ saveLabel }}
          </span>
          <button v-if="offlineDraftReady" class="offline-draft-chip" :disabled="busy" @click="restoreOfflineDraft">
            <AppIcon name="refresh" :size="12" /> 发现本地草稿{{ offlineDraftAt ? `（${offlineDraftAt.toLocaleTimeString("zh-CN")}）` : "" }}，点击恢复
          </button>
        </div>
      </div>
      <div class="editor-top-center" role="group" aria-label="历史和画布缩放">
        <button class="top-tool" :disabled="!canUndo || busy" aria-label="撤销" title="撤销 Ctrl/⌘ Z" @click="undo"><AppIcon name="undo" :size="18" /></button>
        <button class="top-tool" :disabled="!canRedo || busy" aria-label="重做" title="重做 Ctrl/⌘ Shift Z" @click="redo"><AppIcon name="redo" :size="18" /></button>
        <span class="tool-separator" />
        <button class="zoom-button" :disabled="zoomPercent <= 25" aria-label="缩小画布" @click="setZoom(zoomPercent - 10)"><AppIcon name="minus" :size="16" /></button>
        <span class="zoom-value" :title="`实际缩放 ${Math.round(displayScale * 100)}%`">{{ zoomPercent === 100 ? "适应" : `${Math.round(displayScale * 100)}%` }}</span>
        <button class="zoom-button" :disabled="zoomPercent >= 250" aria-label="放大画布" @click="setZoom(zoomPercent + 10)"><AppIcon name="plus" :size="16" /></button>
        <button class="top-tool" title="适应画布 Ctrl/⌘ 0" aria-label="适应画布宽高" @click="setZoom(100)"><AppIcon name="maximize" :size="18" /></button>
      </div>
      <div class="editor-top-right">
        <button class="top-tool labeled" :disabled="busy || saveStatus === 'saving'" @click="saveDocument(true)"><AppIcon name="save" :size="16" /><span>保存</span></button>
        <button class="top-tool labeled" @click="openPreview()"><AppIcon name="play" :size="16" /><span>预览</span></button>
        <button class="top-tool labeled" :disabled="busy" @click="openExport"><AppIcon name="download" :size="16" /><span>导出</span></button>
        <button class="publish-button" :disabled="busy || work.status === 'pending'" @click="actionError = ''; publishOpen = true">
          <AppIcon name="upload" :size="16" /> {{ work.status === "published" ? "更新发布" : work.status === "pending" ? "审核中" : "发布" }}
        </button>
        <button class="top-tool" :disabled="busy" title="版本历史" aria-label="版本历史" @click="openVersions"><AppIcon name="clock" :size="18" /></button>
      </div>
    </header>

    <div class="editor-viewbar"><div><button class="top-tool labeled" :aria-pressed="pagesPanelOpen" @click="togglePanel('pages')"><AppIcon name="book" :size="17" /> 页面</button><button class="top-tool labeled" :aria-pressed="propertiesPanelOpen" @click="togglePanel('properties')"><AppIcon name="settings" :size="17" /> 属性与图层</button></div><span>第 {{ selectedPageIndex + 1 }} / {{ pages.length }} 页 · {{ pageSize.width }} × {{ pageSize.height }}</span><button class="top-tool labeled" :disabled="busy" @click="router.push(`/create/book/${work.id}`)">故事与分镜 <AppIcon name="chevron-right" :size="15" /></button></div>
    <div v-if="saveError" class="editor-error-banner" role="alert"><span>{{ saveError }}。当前修改仍保留在编辑器中。</span><button class="text-button" :disabled="busy" @click="saveDocument(true)">{{ saveStatus === 'conflict' ? '处理冲突' : '重试保存' }}</button></div>
    <div v-if="actionError" class="editor-error-banner" role="alert"><span>{{ actionError }}</span><button class="icon-button mini" aria-label="收起提示" @click="actionError = ''"><AppIcon name="close" :size="16" /></button></div>
    <div v-if="busy" class="editor-busy-banner" role="status"><AppIcon class="spin" name="refresh" :size="17" />{{ busyLabel }}<span>完成前暂时锁定编辑，避免覆盖修改。</span></div>

    <div class="editor-workspace" :class="{ 'hide-pages': !pagesPanelOpen, 'hide-properties': !propertiesPanelOpen }">
      <aside v-show="pagesPanelOpen" class="pages-panel" :inert="busy">
      <div class="panel-head"><span>页面</span><b>{{ pages.length }}/{{ pageLimit }}</b><button class="icon-button mini" :disabled="pageLimitReached" aria-label="添加页面" @click="addPage()"><AppIcon name="plus" :size="17" /></button><button class="icon-button mini panel-close" aria-label="关闭页面面板" @click="pagesPanelOpen = false"><AppIcon name="close" :size="16" /></button></div>
        <div class="pages-list">
          <button v-for="(page, index) in pages" :key="page.id" class="page-thumb" :aria-current="selectedPageIndex === index ? 'page' : undefined" :class="{ active: selectedPageIndex === index }" @click="selectPage(index)">
            <span class="thumb-canvas" v-media-background="page.background" :style="{ background: page.backgroundColor, aspectRatio: `${RATIO_SIZES[page.ratio].width}/${RATIO_SIZES[page.ratio].height}` }">
              <span v-for="object in page.objects.filter((item) => item.visible && item.type === 'text').slice(0, 1)" :key="object.id" class="thumb-text">{{ objectText(object) }}</span>
            </span>
            <span class="thumb-label"><strong>{{ pageLabel(page, index) }}</strong><small>{{ page.kind === "cover" ? "COVER" : String(index + 1).padStart(2, "0") }}</small></span>
          </button>
        </div>
        <div class="pages-panel-foot">
          <button :disabled="pageLimitReached" @click="addPage()"><AppIcon name="plus" :size="14" /> 添加页</button>
          <button :disabled="pageLimitReached" @click="duplicatePage"><AppIcon name="copy" :size="14" /> 复制页</button>
        </div>
      </aside>

      <section class="editor-main" :inert="busy">
        <div class="editor-tool-rail" role="group" aria-label="画布工具">
          <button :class="{ active: rightTab === 'page' }" title="页面设置" aria-label="页面设置" @click="showProperties('page')"><AppIcon name="settings" :size="19" /></button>
          <span />
          <button title="添加文字" aria-label="添加文字" @click="addTextObject(); showProperties('style')"><AppIcon name="type" :size="19" /></button>
          <button class="rail-upload" title="从素材库选择" aria-label="从素材库选择图片" @click="openAssetPicker('object')"><AppIcon name="image" :size="19" /></button><button class="rail-upload" title="上传新图片" aria-label="上传新图片" @click="uploadInput?.click()"><AppIcon name="upload" :size="19" /></button><input ref="uploadInput" type="file" hidden accept="image/*" @change="onAddImage" />
          <button title="添加色块" aria-label="添加色块" @click="addShapeObject(); showProperties('style')"><AppIcon name="square" :size="19" /></button>
          <button title="添加贴纸" aria-label="添加贴纸" @click="addStickerObject(); showProperties('style')"><AppIcon name="star" :size="19" /></button>
          <span />
          <button :class="{ active: rightTab === 'layers' }" title="图层" aria-label="管理图层" @click="showProperties('layers')"><AppIcon name="layers" :size="19" /></button>
          <button :class="{ active: aiPanelOpen }" class="ai-rail-button" title="AI 画面" aria-label="生成 AI 画面" @click="aiPanelOpen = !aiPanelOpen"><AppIcon name="sparkles" :size="19" /></button>
        </div>

        <div ref="canvasViewport" class="canvas-viewport" @pointerdown.self="clearSelection" @pointermove="moveGesture" @pointerup="endGesture" @pointercancel="endGesture">
          <span class="canvas-backdrop-grain" />
          <div class="canvas-meta-top">
            <span>{{ activePage ? pageLabel(activePage, selectedPageIndex) : "" }}</span>
            <span>{{ pageSize.width }} × {{ pageSize.height }}</span>
          </div>
          <div class="canvas-stage" :style="{ minWidth: `${canvasWidth + 80}px`, minHeight: `${canvasHeight + 96}px` }" @pointerdown.self="clearSelection"><div
            v-if="activePage"
            class="page-surface"
            v-media-background="activePage.background" :style="{
              width: `${canvasWidth}px`,
              height: `${canvasHeight}px`,
              backgroundColor: activePage.backgroundColor}"
            @pointerdown.self="clearSelection"
          >
            <div
              v-for="object in sortedObjects"
              :key="object.id"
              class="canvas-object"
              :class="{ selected: selectedObjectID === object.id, locked: object.locked, [`is-${object.type}`]: true }"
              :style="objectStyle(object)"
              @pointerdown="beginDrag($event, object)"
              @dblclick.stop="selectObject(object); rightTab = 'style'"
            >
              <div v-if="object.type === 'text'" class="text-object" :style="textObjectStyle(object)">
                {{ objectText(object) }}
              </div>
              <img v-else-if="object.type === 'image'" v-media-src="objectImageURL(object)" :alt="object.name" draggable="false" />
              <div v-else-if="object.type === 'shape'" class="shape-object" :style="objectShapeStyle(object)" />
              <div v-else-if="object.type === 'sticker'" class="sticker-object" :style="{ color: objectColor(object), fontSize: `${Number(object.props.size ?? 64) * displayScale}px` }">{{ object.props.glyph || "✦" }}</div>
              <div v-else class="sticker-object">✦</div>
              <div v-if="selectedObjectID === object.id" class="selection-label">{{ object.name || object.type }}</div>
              <button v-if="selectedObjectID === object.id && !object.locked" class="resize-handle" aria-label="调整大小" @pointerdown.stop="beginResize($event, object)" />
            </div>
            <div v-if="!activePage.objects.length" class="canvas-empty-hint">
              <span><AppIcon name="sparkles" :size="22" /></span>
              <strong>这一页还很安静</strong>
              <p>添加文字或图片，或者让 AI 为这一页画一幅场景。</p>
              <button class="secondary-button" @click="openBatchPanel">一键生成全部页面</button>
            </div>
          </div>
          </div>
          <div class="canvas-bottom-meta">
            <span>{{ activePage?.narration ? `${activePage.narration.length} 字旁白` : "还没有旁白" }}</span>
            <span v-if="activePage?.audioStatus === 'ready'"><AppIcon name="mic" :size="12" /> 配音已准备</span>
            <span v-if="activePage?.musicId"><AppIcon name="music" :size="12" /> 已选背景音乐</span>
          </div>
        </div>
      </section>

      <aside v-show="propertiesPanelOpen" class="properties-panel" :inert="busy">
        <div class="property-tabs">
          <button :class="{ active: rightTab === 'page' }" @click="rightTab = 'page'">页面</button>
          <button :class="{ active: rightTab === 'layers' }" @click="rightTab = 'layers'">图层</button>
          <button :class="{ active: rightTab === 'style' }" :disabled="!selectedObject" @click="rightTab = 'style'">样式</button>
          <button class="panel-close" aria-label="关闭属性面板" @click="propertiesPanelOpen = false"><AppIcon name="close" :size="16" /></button>
        </div>

        <div v-if="rightTab === 'page' && activePage" class="property-content">
          <section class="property-section">
            <div class="property-title"><h3>页面设置</h3><button class="icon-button mini" :disabled="pages.length <= 1" aria-label="删除当前页面" @click="deletePage"><AppIcon name="trash" :size="16" /></button></div>
            <label class="field compact"><span>页面类型</span><select v-model="activePage.kind"><option value="cover">封面</option><option value="page">内页</option><option value="back-cover">封底</option></select></label>
            <div class="field compact"><span>画面比例</span><div class="ratio-grid compact-ratios"><button v-for="ratio in editorRatios" :key="ratio" :class="{ active: activePage.ratio === ratio }" @click="changePageRatio(ratio)">{{ ratio }}</button></div></div>
            <label class="field compact"><span>背景颜色</span><div class="color-field"><input v-model="activePage.backgroundColor" type="color" /><input v-model="activePage.backgroundColor" /></div></label>
            <button class="property-upload" :disabled="filesUploading" @click="openAssetPicker('background')"><AppIcon name="image" :size="15" /> 从素材库选择背景</button><button class="property-upload" @click="backgroundInput?.click()"><AppIcon name="upload" :size="15" /> 替换页面背景</button><input ref="backgroundInput" type="file" hidden accept="image/*" @change="onBackgroundUpload" />
          </section>
          <section class="property-section">
            <div class="property-title"><h3>旁白与声音</h3><span class="badge" :class="activePage.audioStatus === 'ready' ? 'success' : 'draft'">{{ activePage.audioStatus === "ready" ? "已准备" : "待生成" }}</span></div>
            <div v-if="catalogError" class="editor-inline-error" role="alert"><p>{{ catalogError }}</p><button class="text-button" @click="loadAudioCatalog">重试声音列表</button></div>
            <label class="field compact"><span>这一页的旁白 <b>{{ activePage.narration.length }}/300</b></span><textarea v-model="activePage.narration" maxlength="300" rows="4" placeholder="这一页想读出的话……" /></label>
            <label class="field compact"><span>朗读音色</span><select v-model="activePage.audioVoiceId"><option value="">默认音色</option><option v-for="voice in voices" :key="voice.id" :value="voice.id">{{ voice.name }}</option></select></label>
            <button class="voice-preview-button" :disabled="narrating || !activePage.narration" @click="generateNarration"><AppIcon :name="narrating ? 'refresh' : 'mic'" :size="16" :class="{ spin: narrating }" />{{ narrating ? "正在生成旁白…" : activePage.audioStatus === "ready" ? "重新生成旁白" : "生成旁白" }}</button>
            <button class="voice-preview-button soft" :disabled="!activePage.narration" @click="speak(activePage.narration)"><AppIcon name="play" :size="15" /> 浏览器试听</button>
            <audio v-if="activePage.audioUrl" class="editor-tts-audio" v-media-src="activePage.audioUrl" controls preload="metadata" />
          </section>
          <section class="property-section">
            <div class="property-title"><h3>背景音乐</h3><span class="muted-label">{{ currentMusic?.title || "未选择" }}</span></div>
            <div class="music-mini-list">
              <button v-for="item in music" :key="item.id" :aria-pressed="activePage.musicId === item.id" :class="{ active: activePage.musicId === item.id }" @click="selectMusic(item)">
                <span class="music-icon"><AppIcon name="music" :size="15" /></span>
                <span><strong>{{ item.title }}</strong><small>{{ item.mood }} · {{ Math.floor(item.durationSeconds / 60) }}:{{ String(item.durationSeconds % 60).padStart(2, "0") }}</small></span>
                <AppIcon v-if="activePage.musicId === item.id" name="check" :size="16" />
              </button>
            </div>
          </section>
          <section class="property-section">
            <button class="ai-scene-button" @click="aiPanelOpen = true"><span><AppIcon name="sparkles" :size="19" /></span><div><strong>AI 生成这一页</strong><small>参考故事、角色和当前风格</small></div><AppIcon name="chevron-right" :size="16" /></button>
          </section>
        </div>

        <div v-else-if="rightTab === 'layers'" class="property-content">
          <section class="property-section">
            <div class="property-title"><h3>图层</h3><span class="muted-label">{{ layerObjects.length }} 个对象</span></div>
            <div v-if="layerObjects.length" class="layer-list">
              <div v-for="object in layerObjects" :key="object.id" class="layer-row" :class="{ active: selectedObjectID === object.id, hidden: !object.visible }">
                <button class="layer-select" :aria-pressed="selectedObjectID === object.id" @click="selectedObjectID = object.id"><AppIcon :name="object.type === 'text' ? 'type' : object.type === 'image' ? 'image' : object.type === 'shape' ? 'square' : 'star'" :size="17" /><span class="layer-name">{{ object.name || object.type }}</span></button>
                <button class="layer-control" :aria-label="`${object.visible ? '隐藏' : '显示'}图层：${object.name}`" @click="toggleVisible(object)"><AppIcon :name="object.visible ? 'eye' : 'eye-off'" :size="16" /></button>
                <button class="layer-control" :aria-label="`${object.locked ? '解锁' : '锁定'}图层：${object.name}`" @click="toggleLocked(object)"><AppIcon :name="object.locked ? 'lock' : 'unlock'" :size="16" /></button>
              </div>
            </div>
            <div v-else class="small-empty">这一页还没有图层</div>
          </section>
          <section v-if="selectedObject" class="property-section layer-order-section">
            <div class="property-title"><h3>图层顺序</h3></div>
            <label class="field compact"><span>图层名称</span><input v-model="selectedObject.name" maxlength="60" :disabled="selectedObject.locked" /></label>
            <div class="layer-actions"><button :disabled="selectedObject.locked" @click="moveLayer(selectedObject, 1)">上移一层</button><button :disabled="selectedObject.locked" @click="moveLayer(selectedObject, -1)">下移一层</button><button :disabled="selectedObject.locked" class="danger-text" @click="deleteSelectedObject">删除对象</button><button @click="showProperties('style')">编辑样式</button></div>
          </section>
        </div>

        <div v-else-if="rightTab === 'style' && selectedObject" class="property-content">
          <section class="property-section">
            <div class="property-title"><h3>{{ selectedObject.name || "对象样式" }}</h3><button class="icon-button mini" :aria-label="selectedObject.locked ? '解锁对象' : '锁定对象'" @click="toggleLocked(selectedObject)"><AppIcon :name="selectedObject.locked ? 'lock' : 'unlock'" :size="16" /></button></div>
            <p v-if="selectedObject.locked" class="editor-inline-note">图层已锁定，解锁后可修改样式或位置。</p>
            <fieldset class="object-fields" :disabled="selectedObject.locked">
            <template v-if="selectedObject.type === 'text'">
              <label class="field compact"><span>文字内容</span><textarea :value="objectText(selectedObject)" rows="4" @input="updateObjectProp('text', inputValue($event))" /></label>
              <div class="field compact"><span>字体</span><select :value="stringProp(selectedObject, 'fontFamily', 'Noto Serif SC')" @change="updateObjectProp('fontFamily', inputValue($event))"><option value="Noto Serif SC">思源宋体</option><option value="Noto Sans SC">思源黑体</option><option value="KaiTi">楷体</option><option value="SimSun">宋体</option><option value="Microsoft YaHei">微软雅黑</option></select></div>
              <div class="field-row">
                <label class="field compact"><span>字号</span><input :value="numberProp(selectedObject, 'fontSize', 42)" type="number" min="8" max="180" @input="updateObjectProp('fontSize', inputNumber($event))" /></label>
                <label class="field compact"><span>颜色</span><div class="color-field"><input :value="objectColor(selectedObject)" type="color" @input="updateObjectProp('color', inputValue($event))" /><input :value="objectColor(selectedObject)" @input="updateObjectProp('color', inputValue($event))" /></div></label>
              </div>
              <div class="field compact"><span>对齐</span><div class="segmented style-segmented"><button :class="{ active: objectAlign(selectedObject) === 'left' }" @click="updateObjectProp('align', 'left')">左</button><button :class="{ active: objectAlign(selectedObject) === 'center' }" @click="updateObjectProp('align', 'center')">中</button><button :class="{ active: objectAlign(selectedObject) === 'right' }" @click="updateObjectProp('align', 'right')">右</button></div></div>
              <label class="field compact"><span>行高</span><input :value="numberProp(selectedObject, 'lineHeight', 1.35)" type="range" min="1" max="2.4" step="0.05" @input="updateObjectProp('lineHeight', inputNumber($event))" /></label>
            </template>
            <template v-else-if="selectedObject.type === 'shape'">
              <label class="field compact"><span>填充颜色</span><div class="color-field"><input :value="stringProp(selectedObject, 'fill', '#F3C9A7')" type="color" @input="updateObjectProp('fill', inputValue($event))" /><input :value="stringProp(selectedObject, 'fill', '#F3C9A7')" @input="updateObjectProp('fill', inputValue($event))" /></div></label>
              <label class="field compact"><span>圆角</span><input :value="numberProp(selectedObject, 'borderRadius', 22)" type="range" min="0" max="120" @input="updateObjectProp('borderRadius', inputNumber($event))" /></label>
            </template>
            <template v-else-if="selectedObject.type === 'image'">
              <div class="selected-image-preview"><img v-media-src="objectImageURL(selectedObject)" :alt="selectedObject.name" /></div>
              <button class="property-upload" @click="replaceInput?.click()"><AppIcon name="upload" :size="15" /> 替换图片</button><input ref="replaceInput" type="file" hidden accept="image/*" @change="onReplaceImage" />
            </template>
            <template v-else>
              <label class="field compact"><span>贴纸字符</span><input :value="stringProp(selectedObject, 'glyph', '✦')" maxlength="4" @input="updateObjectProp('glyph', inputValue($event))" /></label>
              <label class="field compact"><span>颜色</span><div class="color-field"><input :value="objectColor(selectedObject)" type="color" @input="updateObjectProp('color', inputValue($event))" /><input :value="objectColor(selectedObject)" @input="updateObjectProp('color', inputValue($event))" /></div></label>
            </template>
            <div class="field-row">
              <label class="field compact"><span>X</span><input :value="Math.round(selectedObject.x)" type="number" @input="setSelectedNumber('x', $event)" /></label>
              <label class="field compact"><span>Y</span><input :value="Math.round(selectedObject.y)" type="number" @input="setSelectedNumber('y', $event)" /></label>
            </div>
            <div class="field-row">
              <label class="field compact"><span>宽</span><input :value="Math.round(selectedObject.width)" type="number" @input="setSelectedNumber('width', $event)" /></label>
              <label class="field compact"><span>高</span><input :value="Math.round(selectedObject.height)" type="number" @input="setSelectedNumber('height', $event)" /></label>
            </div>
            <div class="field-row">
              <label class="field compact"><span>旋转</span><input :value="Math.round(selectedObject.rotation)" type="range" min="-180" max="180" @input="setSelectedNumber('rotation', $event)" /></label>
              <label class="field compact"><span>层级</span><input :value="selectedObject.zIndex" type="number" min="0" @input="setSelectedNumber('zIndex', $event)" /></label>
            </div>
            </fieldset>
          </section>
          <section class="property-section object-actions"><button @click="duplicateSelectedObject"><AppIcon name="copy" :size="14" /> 复制</button><button @click="toggleLocked(selectedObject)"><AppIcon :name="selectedObject.locked ? 'unlock' : 'lock'" :size="14" /> {{ selectedObject.locked ? "解锁" : "锁定" }}</button><button class="danger-text" @click="deleteSelectedObject"><AppIcon name="trash" :size="14" /> 删除</button></section>
        </div>
      </aside>

      <Transition name="fade">
        <aside v-if="aiPanelOpen" class="ai-drawer">
          <header><div><p class="eyebrow">AI 画面创作</p><h3>生成这一页</h3></div><button class="icon-button" :disabled="aiGenerating || batchGenerating" aria-label="关闭画面生成" @click="aiPanelOpen = false"><AppIcon name="close" :size="17" /></button></header>
          <div class="ai-drawer-body">
            <p v-if="aiError" class="form-error" role="alert">{{ aiError }}</p>
            <label class="field"><span>画面描述</span><textarea v-model="aiPrompt" :disabled="busy" rows="5" placeholder="例如：月光下，小满和纸鹤站在云朵邮局门口，远处有一盏温暖的灯……" /></label>
            <label class="field"><span>画面风格</span><select v-model="aiStyle" :disabled="busy"><option v-if="workDetail?.work.style && !['柔光水彩','东方手绘','暖色手绘','剪影拼贴','电影感插画','蜡笔童话'].includes(workDetail.work.style)" :value="workDetail.work.style">{{ workDetail.work.style }}</option><option>柔光水彩</option><option>东方手绘</option><option>暖色手绘</option><option>剪影拼贴</option><option>电影感插画</option><option>蜡笔童话</option></select></label>
            <div class="ai-page-preview"><span>目标页面</span><strong>{{ activePage ? pageLabel(activePage, selectedPageIndex) : "" }}</strong><small>{{ activePage?.ratio }}</small></div>
            <div v-if="aiJob" class="ai-generation-progress"><div><span>{{ aiJob.stage }}</span><b>{{ aiJob.progress }}%</b></div><div class="job-progress-track"><i :style="{ width: `${aiJob.progress}%` }" /></div></div>
            <div v-if="sceneEstimateError" class="editor-inline-error" role="alert"><p>{{ sceneEstimateError }}</p><button class="text-button" @click="refreshSceneEstimate">重试预估</button></div>
            <p v-if="sceneEstimate && !sceneEstimate.canRun" class="editor-inline-error">{{ sceneEstimate.blockedReason || '当前积分不足' }}</p>
            <button class="ai-generate-submit" :disabled="busy || sceneEstimateLoading || !sceneEstimate?.canRun" @click="generateScene"><AppIcon :name="aiGenerating ? 'refresh' : 'sparkles'" :size="17" :class="{ spin: aiGenerating }" />{{ aiGenerating ? "正在生成画面…" : sceneEstimateLoading ? "计算积分中…" : sceneEstimate ? `生成场景 · ${sceneEstimate.cost} 积分` : '积分暂不可用' }}</button>
            <div class="ai-batch-block">
              <div class="ai-batch-head"><strong>一键生成全部页面</strong><button class="ghost-button small" :disabled="batchLoading" @click="openBatchPanel">{{ batchLoading ? "计算中…" : "刷新预估" }}</button></div>
              <div v-if="batchEstimate" class="ai-batch-summary"><span>{{ batchEstimate.pageCount }} 页 · 每页 {{ batchEstimate.costPerPage }} 积分</span><strong>{{ batchEstimate.totalCost }} 积分</strong></div>
              <div v-if="batchEstimate && !batchEstimate.canRun" class="ai-batch-warning">余额 {{ batchEstimate.balance }} 积分不足，请先充值或减少页面。</div>
              <div v-if="batchGenerating" class="ai-generation-progress"><div><span>批量生成中</span><b>{{ batchProgress.done }} / {{ batchProgress.total }}</b></div><div class="job-progress-track"><i :style="{ width: `${batchProgress.total ? Math.round((batchProgress.done / batchProgress.total) * 100) : 0}%` }" /></div></div>
              <button v-if="batchGenerating" class="ghost-button small batch-cancel-button" :disabled="batchCanceling" @click="cancelBatchGeneration"><AppIcon name="close" :size="13" />{{ batchCanceling ? "取消中…" : `取消整批生成（${batchJobIDs.length} 个任务）` }}</button>
              <button class="ai-generate-submit secondary" :disabled="batchGenerating || batchLoading || !batchEstimate?.canRun" @click="generateAllPages"><AppIcon :name="batchGenerating ? 'refresh' : 'layers'" :size="16" :class="{ spin: batchGenerating }" />{{ batchGenerating ? "正在批量生成…" : "一键生成全部页面" }}</button>
            </div>
            <div class="ai-drawer-tip"><AppIcon name="shield" :size="14" /><span>生成会替换页面背景，参考当前角色设定。建议先保存需要保留的版本。</span></div>
          </div>
        </aside>
      </Transition>
    </div>

    <footer class="editor-footer">
      <span><AppIcon name="cloud" :size="14" /> {{ saveLabel }}</span>
      <span>{{ pageProgress }} · {{ doc.meta.ratio }} · {{ doc.meta.style }}</span>
      <span class="editor-shortcuts">Ctrl / ⌘：S 保存 · Z 撤销 · D 复制 · +/- 缩放</span>
    </footer>

    <AppModal :open="previewOpen" :title="`预览 · ${doc.meta.title}`" fullscreen @close="closePreview">
        <div class="editor-preview" @keydown="onPreviewKeydown">
          <div class="preview-ratio-switcher" role="group" aria-label="预览画面比例"><button :class="{ active: !previewRatio }" :aria-pressed="!previewRatio" @click="previewRatio = ''">原比例</button><button v-for="ratio in editorRatios" :key="ratio" :class="{ active: previewRatio === ratio }" :aria-pressed="previewRatio === ratio" @click="previewRatio = ratio">{{ ratio }}</button></div>
          <div v-if="previewRatioChanged" class="preview-reflow-note"><AppIcon name="layers" :size="15" /> 正在以 {{ activePreviewRatio }} 临时预览。比例变化可能需要回到编辑器重新排版文字和图片。</div>
          <div class="preview-stage">
            <button class="preview-arrow" :disabled="previewIndex === 0" aria-label="上一页" @click="turnPreview(-1)"><AppIcon name="chevron-left" :size="28" /></button>
            <div v-if="previewPageData" class="preview-page" v-media-background="previewPageData.background" :style="{ width: `${previewWidth}px`, aspectRatio: `${previewPageSize.width}/${previewPageSize.height}`, backgroundColor: previewPageData.backgroundColor}">
              <div v-for="object in previewObjects" :key="object.id" class="preview-object" :style="previewObjectStyle(object)">
                <div v-if="object.type === 'text'" :style="previewTextObjectStyle(object)">{{ objectText(object) }}</div>
                <img v-else-if="object.type === 'image'" v-media-src="objectImageURL(object)" :alt="object.name" />
                <div v-else-if="object.type === 'shape'" :style="{ width: '100%', height: '100%', background: String(object.props.fill || '#F3C9A7'), borderRadius: `${Number(object.props.borderRadius ?? 22) * previewWidth / previewPageSize.width}px` }" />
                <div v-else :style="{ color: objectColor(object), fontSize: `${Number(object.props.size || 64) * previewWidth / previewPageSize.width}px` }">{{ object.props.glyph || "✦" }}</div>
              </div>
            </div>
            <button class="preview-arrow" :disabled="previewIndex >= pages.length - 1" aria-label="下一页" @click="turnPreview(1)"><AppIcon name="chevron-right" :size="28" /></button>
          </div>
          <footer class="preview-foot">
            <button class="preview-narration" :disabled="!previewPageData?.narration" @click="speaking ? stopSpeaking() : speak(previewPageData?.narration || '')"><span><AppIcon :name="speaking ? 'pause' : 'play'" :size="17" /></span><span><strong>{{ speaking ? "停止朗读" : "朗读这一页" }}</strong><small>{{ previewPageData?.narration || "这一页没有旁白" }}</small></span></button>
            <label class="preview-page-select">跳转到<select :value="previewIndex" @change="stopSpeaking(); previewIndex = inputNumber($event)"><option v-for="(page, index) in pages" :key="page.id" :value="index">第 {{ index + 1 }} 页</option></select></label>
            <span class="preview-page-count">{{ previewIndex + 1 }} / {{ pages.length }}</span>
          </footer>
        </div>
    </AppModal>

    <AppModal :open="exportOpen" title="导出作品" :closable="!exportGenerating && !exportChecking" width="760px" @close="exportOpen = false">
      <div class="export-grid" :inert="exportGenerating || exportNeedsCheck || exportChecking">
        <button v-for="format in exportFormats" :key="format.value" class="export-format" :aria-pressed="exportFormat === format.value" :class="{ active: exportFormat === format.value, locked: memberLevel < format.level }" @click="chooseExportFormat(format)">
          <span class="export-icon"><AppIcon :name="format.icon" :size="22" /></span>
          <span><strong>{{ format.label }}</strong><small>{{ memberLevel < format.level ? (format.level >= 3 ? "需要全能版" : "需要畅享版") : format.detail }}</small></span>
          <i>{{ exportFormat === format.value ? "✓" : "" }}</i>
        </button>
      </div>
      <div class="export-options" :inert="exportGenerating || exportNeedsCheck || exportChecking">
        <label class="field compact"><span>清晰度</span><select v-model="exportResolution"><option value="720p">标准 720P</option><option value="1080p">高清 1080P</option><option value="2k">超清 2K</option><option value="4k" :disabled="memberLevel < 3">专业 4K（全能版）</option></select></label>
        <label class="setting-check"><input v-model="exportWatermark" type="checkbox" :disabled="memberLevel < 2" /><span><strong>{{ memberLevel >= 2 && session.user?.exportWatermark ? "添加自定义水印" : "添加星页水印" }}</strong><small>{{ memberLevel < 2 ? "当前权益导出会强制带平台水印" : session.user?.exportWatermark ? `将使用「${session.user.exportWatermark}」` : "可在个人资料中设置自定义水印" }}</small></span></label>
      </div>
      <p v-if="exportError" class="editor-inline-error" role="alert">{{ exportError }}</p>
      <p v-if="exportNeedsCheck" class="modal-foot-note">已保留原请求标识，查询不会重复创建导出。<button class="text-button" :disabled="exportChecking || exportGenerating" @click="inspectExport">{{ exportChecking ? '查询中…' : '查询原导出任务' }}</button></p>
      <p v-if="exportJob?.output?.sourceRevision" class="modal-foot-note">导出使用已保存的版本 {{ exportJob.output.sourceRevision }}，后续编辑会保留在当前草稿。</p>
      <div v-if="exportEstimateError" class="editor-inline-error" role="alert"><p>{{ exportEstimateError }}</p><button class="text-button" @click="refreshExportEstimate">重新计算积分</button></div>
      <p v-if="exportEstimate && !exportEstimate.canRun" class="editor-inline-error">{{ exportEstimate.blockedReason || "当前余额不足" }}</p>
      <div v-if="exportJob && exportGenerating" class="export-progress" role="status">
        <div><span>{{ exportJob.stage || "正在排队" }}</span><b>{{ exportJob.progress }}%</b></div>
        <div class="job-progress-track"><i :style="{ width: `${exportJob.progress}%` }" /></div>
      </div>
      <div v-if="exportArtifact" class="export-result">
        <span class="export-result-icon"><AppIcon name="check" :size="18" /></span>
        <div><strong>文件已准备好</strong><small>{{ exportArtifact.name }} · {{ Math.round(exportArtifact.size / 1024) }} KB</small></div>
        <button class="secondary-button" :disabled="downloading" @click="downloadArtifact"><AppIcon name="download" :size="15" /> {{ downloading ? "下载中…" : "下载" }}</button>
      </div>
      <template #footer>
        <span class="modal-foot-note">{{ exportEstimateLoading ? "正在计算积分…" : exportEstimate ? `预计 ${exportEstimate.cost} 积分` : "积分暂不可用" }}</span>
        <button class="secondary-button" :disabled="exportGenerating || exportChecking" @click="exportOpen = false">关闭</button>
        <button class="primary-button" :disabled="exportGenerating || exportChecking || exportNeedsCheck || exportEstimateLoading || !exportEstimate?.canRun" @click="startExport"><AppIcon :name="exportGenerating ? 'refresh' : 'download'" :size="16" :class="{ spin: exportGenerating }" />{{ exportGenerating ? "正在导出…" : "生成文件" }}</button>
      </template>
    </AppModal>

    <AppModal :open="versionsOpen" title="版本历史" :closable="!versionRestoring && !restoreNeedsCheck" width="660px" @close="versionsOpen = false">
      <div v-if="restoreNeedsCheck" class="editor-inline-error" role="status"><p>{{ versionsError || "历史恢复结果尚未确认，请先查询原恢复操作。" }}</p><div class="editor-restore-actions"><button class="secondary-button" :disabled="versionRestoring || restoreChecking" @click="inspectVersionRestore">{{ restoreChecking ? "正在查询…" : "查询原恢复" }}</button><button v-if="restoreCanRetry" class="ghost-button" :disabled="versionRestoring || restoreChecking" @click="retryVersionRestore">使用原请求重试</button></div></div>
      <div v-if="versionsLoading" class="small-empty" role="status">正在加载版本…</div>
      <div v-else-if="versionsError && !restoreNeedsCheck" class="editor-inline-error" role="alert"><p>{{ versionsError }}</p><button v-if="restoreCanRefresh" class="secondary-button" :disabled="busy" @click="refreshVersionDraft">刷新当前草稿</button><button class="text-button" @click="openVersions">重试加载</button></div>
      <div v-else-if="versions.length" class="version-list">
        <div v-for="version in versions" :key="version.id" class="version-row">
          <span class="version-icon" :class="{ automatic: version.automatic }"><AppIcon :name="version.automatic ? 'refresh' : 'save'" :size="15" /></span>
          <div><strong>{{ version.label }}</strong><small>版本 {{ version.revision }} · {{ new Date(version.createdAt).toLocaleString("zh-CN") }}</small></div>
          <button class="ghost-button" :disabled="versionDiffLoading || busy" @click="compareVersion(version.id)">对比</button>
          <button class="ghost-button" :disabled="versionDiffLoading || busy" @click="restoreVersion(version.id)">恢复</button>
        </div>
      </div>
      <div v-else class="small-empty">还没有版本记录</div>
    </AppModal>

    <AppModal :open="versionDiffOpen" title="版本差异" subtitle="VERSION DIFF" width="680px" @close="versionDiffOpen = false">
      <template v-if="versionDiff">
        <div class="version-diff-head">
          <div><span>对比基准</span><strong>{{ versionDiff.baseLabel }}</strong><small>版本 {{ versionDiff.baseRevision }}</small></div>
          <AppIcon name="chevron-right" :size="18" />
          <div><span>当前草稿</span><strong>{{ versionDiff.targetLabel }}</strong><small>版本 {{ versionDiff.targetRevision }}</small></div>
        </div>
        <section v-if="versionDiff.metaChanges.length" class="version-diff-section">
          <h4>作品信息</h4>
          <div v-for="change in versionDiff.metaChanges" :key="change.field" class="version-diff-row">
            <strong>{{ change.field }}</strong>
            <span class="version-diff-before">{{ change.before || "（空）" }}</span>
            <AppIcon name="chevron-right" :size="13" />
            <span class="version-diff-after">{{ change.after || "（空）" }}</span>
          </div>
        </section>
        <section v-if="versionDiff.pagesAdded.length" class="version-diff-section">
          <h4>新增页面 <span>{{ versionDiff.pagesAdded.length }}</span></h4>
          <div v-for="page in versionDiff.pagesAdded" :key="page.pageId" class="version-diff-page added">
            <strong>第 {{ page.index + 1 }} 页 · {{ page.kind }}</strong><small>{{ page.pageId }}</small>
          </div>
        </section>
        <section v-if="versionDiff.pagesRemoved.length" class="version-diff-section">
          <h4>删除页面 <span>{{ versionDiff.pagesRemoved.length }}</span></h4>
          <div v-for="page in versionDiff.pagesRemoved" :key="page.pageId" class="version-diff-page removed">
            <strong>第 {{ page.index + 1 }} 页 · {{ page.kind }}</strong><small>{{ page.pageId }}</small>
          </div>
        </section>
        <section v-if="versionDiff.pagesModified.length" class="version-diff-section">
          <h4>修改页面 <span>{{ versionDiff.pagesModified.length }}</span></h4>
          <div v-for="page in versionDiff.pagesModified" :key="page.pageId" class="version-diff-page modified">
            <strong>第 {{ page.index + 1 }} 页 · {{ page.kind }}</strong>
            <span class="version-diff-tags"><i v-for="change in page.changes" :key="change">{{ change }}</i></span>
          </div>
        </section>
        <div v-if="!versionDiff.metaChanges.length && !versionDiff.pagesAdded.length && !versionDiff.pagesRemoved.length && !versionDiff.pagesModified.length" class="small-empty">这个版本与当前草稿没有差异。</div>
        <div v-if="versionDiff.truncated" class="ai-batch-warning">差异较多，仅展示前 60 项。恢复版本前请确认关键页面。</div>
      </template>
      <template #footer><button class="primary-button" @click="versionDiffOpen = false">关闭</button></template>
    </AppModal>

    <AppModal :open="publishOpen" title="发布星页作品" :closable="!publishing" width="560px" @close="publishOpen = false">
      <p v-if="actionError" class="editor-inline-error" role="alert">{{ actionError }}</p>
      <div class="publish-summary">
        <div class="publish-cover" v-media-background="work?.coverUrl" />
        <div><h3>{{ doc.meta.title }}</h3><p>{{ pages.length }} 页 · {{ doc.meta.style }} · {{ doc.meta.language }}</p><span class="badge pending">发布前需要内容审核</span></div>
      </div>
      <ul class="publish-checks"><li><AppIcon name="check" :size="14" /> 公开内容会生成不可变阅读快照</li><li><AppIcon name="check" :size="14" /> 审核通过后才会出现在广场</li><li><AppIcon name="check" :size="14" /> 之后修改草稿不会影响线上版本</li></ul>
      <template #footer><button class="secondary-button" :disabled="publishing" @click="publishOpen = false">返回编辑</button><button class="primary-button" :disabled="publishing" @click="publish"><AppIcon name="upload" :size="16" /> {{ publishing ? "提交中…" : "提交审核" }}</button></template>
    </AppModal>

    <PublicationRecovery :open="publicationAction.needsCheck && !publicationAction.submitting" :busy="publicationAction.submitting || publicationAction.checking" :can-retry="publicationAction.canRetry" :error="publicationAction.error" @inspect="publicationAction.inspect" @retry="publicationAction.retry" />

    <AppModal :open="assetPickerOpen" title="选择素材" subtitle="MEDIA LIBRARY" width="680px" @close="assetPickerOpen = false">
      <div v-if="pickerLoading" class="asset-picker-grid"><div v-for="i in 6" :key="i" class="asset-picker-card skeleton-card"><div class="skeleton" /></div></div>
      <div v-else-if="pickerError" class="editor-inline-error" role="alert"><p>{{ pickerError }}</p><button class="text-button" @click="openAssetPicker(assetPickerTarget)">重新加载素材</button></div>
      <div v-else-if="pickerAssets.length" class="asset-picker-grid">
        <button v-for="asset in pickerAssets" :key="asset.id" class="asset-picker-card" :disabled="asset.status === 'rejected'" @click="applyPickedAsset(asset)">
          <img v-media-src="asset.thumbUrl || asset.url" :alt="asset.name" loading="lazy" />
          <span>{{ asset.name }}</span>
          <small v-if="asset.status !== 'ready'">{{ asset.status === "pending" ? "审核中" : "不可用" }}</small>
        </button>
      </div>
      <div v-else class="small-empty">素材库还没有图片，先在上传入口添加。</div>
      <template #footer><button class="secondary-button" @click="assetPickerOpen = false">关闭</button></template>
    </AppModal>

    <AppModal :open="conflictOpen" :title="saveUnconfirmed ? '保存结果尚未确认' : '检测到较新的版本'" width="500px" @close="conflictOpen = false">
      <p class="conflict-copy">{{ saveUnconfirmed ? "服务器未能确认持久化结果，已停止自动重试。请先复制当前内容，再查询服务器版本核对，避免重复覆盖。" : "另一个窗口已经保存了更新的内容。为避免覆盖，当前更改没有提交。你可以载入云端最新版本，或复制本地内容后再合并。" }}</p>
      <template #footer>
        <button class="secondary-button" @click="copyLocalDocument">复制本地内容</button>
        <button class="primary-button" @click="loadCloudVersion">载入云端版本</button>
      </template>
    </AppModal>
  </div>

  <div v-else class="empty-state"><strong>作品不存在</strong><RouterLink class="primary-button" to="/works">返回作品列表</RouterLink></div>
</template>

<style scoped src="./editor/editor.css"></style>
