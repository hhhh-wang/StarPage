<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch, type CSSProperties } from "vue";
import { onBeforeRouteLeave, useRoute, useRouter } from "vue-router";
import { ApiError, formatApiError } from "@starpage/api-client";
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
import { api, downloadPrivateFile } from "../lib/api";
import { watchJob, type JobWatcher } from "../lib/jobs";
import { useSessionStore } from "../stores/session";
import { useToastStore } from "../stores/toast";
import type { Artifact, Job, Music, Voice, WorkDetail } from "../types";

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
const loading = ref(true);
const saveStatus = ref<SaveStatus>("saved");
const lastSavedAt = ref<Date | null>(null);
const selectedPageIndex = ref(0);
const selectedObjectID = ref("");
const rightTab = ref<"page" | "layers" | "style">("page");
const zoomPercent = ref(100);
const viewportWidth = ref(900);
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
let changeVersion = 0;
let suppressed = false;
let jobWatcher: JobWatcher | null = null;
let resizeObserver: ResizeObserver | null = null;

const work = computed(() => workDetail.value?.work);
const pages = computed(() => doc.value?.pages ?? []);
const activePage = computed<BookPage | undefined>(() => pages.value[selectedPageIndex.value]);
const pageSize = computed(() => RATIO_SIZES[activePage.value?.ratio ?? "4:3"]);
const fitScale = computed(() => Math.min(1.1, Math.max(0.3, (viewportWidth.value - 64) / pageSize.value.width)));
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
const previewWidth = computed(() => {
  if (typeof window === "undefined") return 760;
  return Math.min(window.innerWidth * 0.78, 1100);
});
const previewObjects = computed(() => previewPageData.value?.objects.filter((object) => object.visible) ?? []);
const exportFormats = [
  { value: "pdf", label: "PDF 绘本", detail: "保留排版，适合阅读与打印", icon: "book", level: 0 },
  { value: "png", label: "PNG 图片包", detail: "逐页高清图片，ZIP 下载", icon: "image", level: 0 },
  { value: "ppt", label: "PowerPoint", detail: "逐页画布，可继续演示编辑", icon: "layers", level: 2 },
  { value: "saddle", label: "骑马钉 PDF", detail: "含出血与页码的印刷版本", icon: "printer", level: 2 },
  { value: "capcut", label: "剪映草稿", detail: "页面时间线，导入剪映继续制作", icon: "video", level: 3 },
];
const memberLevel = computed(() => session.plan?.level ?? 0);
const aiPrices: Record<string, number> = { story: 2, storyboard: 1, image: 2, page_image: 5, character: 3, tts: 1, export: 2 };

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
  if (!doc.value || saveStatus.value === "conflict") return;
  changeVersion++;
  saveStatus.value = "dirty";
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
  if (draft.document.revision === doc.value.revision && draft.document.updatedAt === doc.value.updatedAt) {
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

async function saveDocument(manual = false) {
  if (!doc.value || !work.value) return;
  if (saveStatus.value === "saving") {
    if (saveTimer) window.clearTimeout(saveTimer);
    saveTimer = window.setTimeout(() => void saveDocument(false), 400);
    return;
  }
  if (saveStatus.value === "conflict") {
    conflictOpen.value = true;
    return;
  }
  if (saveTimer) window.clearTimeout(saveTimer);
  saveTimer = undefined;
  const versionAtStart = changeVersion;
  const payload = clone(doc.value);
  saveStatus.value = "saving";
  try {
    const result = await api.put<{ revision: number; updatedAt: string }>(
      `/api/v1/works/${work.value.id}/editor`,
      payload,
    );
    if (!doc.value) return;
    suppressed = true;
    doc.value.revision = result.revision;
    doc.value.updatedAt = result.updatedAt;
    currentServerRevision.value = result.revision;
    nextTick(() => {
      suppressed = false;
    });
    lastSavedAt.value = new Date();
    saveAttempts = 0;
    if (saveRetryTimer) window.clearTimeout(saveRetryTimer);
    saveRetryTimer = undefined;
    if (changeVersion === versionAtStart) {
      saveStatus.value = "saved";
      clearOfflineDraft();
      if (manual) toast.success("已保存到云端");
    } else {
      persistOfflineDraft();
      scheduleSave();
    }
  } catch (error) {
    persistOfflineDraft();
    if (error instanceof ApiError && error.status === 409) {
      saveStatus.value = "conflict";
      conflictOpen.value = true;
    } else {
      saveStatus.value = "dirty";
      if (saveAttempts === 0) toast.error(formatApiError(error) + "，已保存本地草稿并自动重试");
      scheduleSaveRetry();
    }
  }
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
  { deep: true },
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
  const workID = String(route.params.id || "");
  if (!workID) {
    await router.replace("/works");
    return;
  }
  loading.value = true;
  try {
    const [detail, voiceList, musicList] = await Promise.all([
      api.get<WorkDetail>(`/api/v1/works/${workID}`),
      api.get<Voice[]>("/api/v1/catalog/voices"),
      api.get<Music[]>("/api/v1/catalog/music"),
    ]);
    if (!detail.document) throw new Error("这本作品还没有可编辑的文档");
    workDetail.value = detail;
    voices.value = voiceList;
    music.value = musicList;
    suppressed = true;
    doc.value = clone(detail.document);
    currentServerRevision.value = doc.value.revision;
    aiStyle.value = ["柔光水彩","东方绘本","暖色手绘","剪影拼贴","电影感插画","蜡笔童话"].includes(detail.work.style) ? detail.work.style : "柔光水彩";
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
    toast.error(formatApiError(error));
    await router.replace("/works");
  } finally {
    loading.value = false;
  }
}

function updateViewport() {
  if (canvasViewport.value) viewportWidth.value = canvasViewport.value.clientWidth;
}

function selectPage(index: number) {
  selectedPageIndex.value = Math.max(0, Math.min(pages.value.length - 1, index));
  selectedObjectID.value = "";
  if (saveStatus.value !== "saved" && saveStatus.value !== "saving") persistOfflineDraft();
}

function selectObject(object: CanvasObject) {
  if (object.locked) return;
  selectedObjectID.value = object.id;
  rightTab.value = "style";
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

async function uploadImage(file: File, target: "object" | "background") {
  if (!file || !activePage.value) return;
  filesUploading.value = true;
  try {
    const asset = await api.upload<{ url: string; name: string }>("/api/v1/media/uploads", file);
    if (target === "background") {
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
    toast.success(target === "background" ? "页面背景已替换" : "图片已加入画布");
  } catch (error) {
    toast.error(formatApiError(error));
  } finally {
    filesUploading.value = false;
  }
}

async function openAssetPicker(target: "object" | "background") {
  assetPickerTarget.value = target;
  assetPickerOpen.value = true;
  pickerLoading.value = true;
  try {
    pickerAssets.value = await api.get<typeof pickerAssets.value>("/api/v1/media/assets");
  } catch (error) {
    toast.error(formatApiError(error));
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

function addPage(kind: BookPage["kind"] = "page") {
  if (!doc.value) return;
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
  if (!activePage.value || !doc.value) return;
  const copy = clone(activePage.value);
  copy.id = createId("pg");
  copy.objects = copy.objects.map((object) => ({ ...object, id: createId("obj") }));
  doc.value.pages.splice(selectedPageIndex.value + 1, 0, copy);
  selectedPageIndex.value++;
}

function deletePage() {
  if (!doc.value) return;
  if (doc.value.pages.length <= 1) {
    toast.info("绘本至少需要保留一页");
    return;
  }
  if (!window.confirm("删除当前页面？这个操作可以撤销。")) return;
  doc.value.pages.splice(selectedPageIndex.value, 1);
  selectedPageIndex.value = Math.max(0, selectedPageIndex.value - 1);
  selectedObjectID.value = "";
}

function deleteSelectedObject() {
  if (!activePage.value || !selectedObject.value) return;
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
  if (selectedObject.value) selectedObject.value.props[key] = value;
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
  if (selectedObject.value) selectedObject.value[key] = inputNumber(event);
}

function copyLocalDocument() {
  void navigator.clipboard.writeText(JSON.stringify(doc.value, null, 2));
  toast.success("本地内容已复制到剪贴板");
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

function previewFontSize(object: CanvasObject) {
  const scale = previewWidth.value / previewPageSize.value.width;
  return `${Number(object.props.fontSize ?? 36) * scale}px`;
}

async function generateScene() {
  if (!work.value || !activePage.value || aiGenerating.value) return;
  if (!aiPrompt.value.trim()) {
    toast.info("先描述你想要的画面");
    return;
  }
  await saveDocument(true);
  aiGenerating.value = true;
  try {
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
    toast.error(formatApiError(error));
  } finally {
    aiGenerating.value = false;
    aiJob.value = null;
    jobWatcher = null;
  }
}

async function openBatchPanel() {
  if (!work.value) return;
  aiPanelOpen.value = true;
  batchLoading.value = true;
  try {
    batchEstimate.value = await api.get(`/api/v1/works/${work.value.id}/pages/generation-estimate`);
  } catch (error) {
    toast.error(formatApiError(error));
  } finally {
    batchLoading.value = false;
  }
}

async function generateAllPages() {
  if (!work.value || batchGenerating.value || !batchEstimate.value?.canRun) return;
  await saveDocument(true);
  batchGenerating.value = true;
  batchProgress.value = { done: 0, total: batchEstimate.value.pageCount, failed: 0 };
  const runID = ++batchRunID;
  try {
    const result = await api.post<{ jobs: Job[]; totalCost: number; pageCount: number }>(
      `/api/v1/works/${work.value.id}/pages/generate-all`,
    );
    batchProgress.value.total = result.jobs.length;
    batchJobIDs.value = result.jobs.map((job) => job.id);
    for (const job of result.jobs) {
      if (runID !== batchRunID) break;
      const watcher = watchJob(job.id, () => undefined);
      try {
        await watcher.promise;
        if (runID === batchRunID) batchProgress.value.done += 1;
      } catch {
        if (runID === batchRunID) batchProgress.value.failed += 1;
      }
    }
    if (runID !== batchRunID) return;
    await reloadDocument();
    await session.refreshProfile();
    batchEstimate.value = await api.get(`/api/v1/works/${work.value.id}/pages/generation-estimate`);
    if (batchProgress.value.failed) toast.info(`已完成 ${batchProgress.value.done} 页，${batchProgress.value.failed} 页失败，失败积分已退回`);
    else toast.success(`已生成全部 ${batchProgress.value.done} 页场景`);
  } catch (error) {
    toast.error(formatApiError(error));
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
    batchGenerating.value = false;
    batchJobIDs.value = [];
    await session.refreshProfile();
    toast.info(`已取消 ${result.canceled} 个生成任务，冻结积分已退回`);
  } catch (error) {
    toast.error(formatApiError(error));
  } finally {
    batchCanceling.value = false;
  }
}

async function reloadDocument() {
  if (!work.value) return;
  const next = await api.get<BookDocument>(`/api/v1/works/${work.value.id}/editor`);
  suppressed = true;
  const pageID = activePage.value?.id;
  doc.value = clone(next);
  const index = doc.value.pages.findIndex((page) => page.id === pageID);
  selectedPageIndex.value = index >= 0 ? index : Math.min(selectedPageIndex.value, doc.value.pages.length - 1);
  selectedObjectID.value = "";
  nextTick(() => {
    suppressed = false;
    loadHistory();
    saveStatus.value = "saved";
    lastSavedAt.value = new Date();
  });
}

async function generateNarration() {
  if (!work.value || !activePage.value || narrating.value) return;
  const text = activePage.value.narration.trim();
  if (!text) {
    toast.info("先写下这一页的旁白");
    return;
  }
  await saveDocument(true);
  narrating.value = true;
  try {
    const job = await api.post<Job>(`/api/v1/works/${work.value.id}/pages/${activePage.value.id}/tts`, {
      text,
      voice: activePage.value.audioVoiceId || "star-gentle",
      speed: 0.92,
    });
    jobWatcher?.cancel();
    jobWatcher = watchJob(job.id);
    const finished = await jobWatcher.promise;
    if (activePage.value) {
      activePage.value.audioStatus = "ready";
      const audioUrl = finished.output?.audioUrl;
      if (typeof audioUrl === "string") activePage.value.audioUrl = audioUrl;
    }
    toast.success("旁白已准备好，可在预览中朗读");
  } catch (error) {
    toast.error(formatApiError(error));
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
  if (!work.value) return;
  try {
    versions.value = await api.get<typeof versions.value>(`/api/v1/works/${work.value.id}/versions`);
    versionsOpen.value = true;
  } catch (error) {
    toast.error(formatApiError(error));
  }
}

async function restoreVersion(versionID: string) {
  if (!work.value) return;
  if (!window.confirm("恢复这个版本？当前内容会作为一个新版本保留。")) return;
  try {
    await api.post(`/api/v1/works/${work.value.id}/versions/${versionID}/restore`);
    await reloadDocument();
    versionsOpen.value = false;
    toast.success("已恢复所选版本");
  } catch (error) {
    toast.error(formatApiError(error));
  }
}

async function compareVersion(versionID: string) {
  if (!work.value) return;
  versionDiffLoading.value = true;
  try {
    versionDiff.value = await api.get<typeof versionDiff.value>(`/api/v1/works/${work.value.id}/versions/${versionID}/diff`);
    versionDiffOpen.value = true;
  } catch (error) {
    toast.error(formatApiError(error));
  } finally {
    versionDiffLoading.value = false;
  }
}

async function publish() {
  if (!work.value) return;
  try {
    await saveDocument(true);
    const result = await api.post<{ message: string }>(`/api/v1/works/${work.value.id}/publish`);
    work.value.status = "pending";
    publishOpen.value = false;
    toast.success(result.message || "作品已提交审核");
  } catch (error) {
    toast.error(formatApiError(error));
  }
}

async function startExport() {
  if (!work.value || exportGenerating.value) return;
  await saveDocument(true);
  exportGenerating.value = true;
  exportArtifact.value = null;
  try {
    const job = await api.post<Job>("/api/v1/exports", {
      workId: work.value.id,
      format: exportFormat.value,
      resolution: exportResolution.value,
      watermark: exportWatermark.value,
      bleed: exportFormat.value === "saddle",
      includeAudio: true,
    });
    exportJob.value = job;
    jobWatcher?.cancel();
    jobWatcher = watchJob(job.id, (progress) => {
      exportJob.value = progress;
    });
    const finished = await jobWatcher.promise;
    const artifact = finished.output?.artifact as Artifact | undefined;
    if (artifact) exportArtifact.value = artifact;
    toast.success("导出完成，文件已生成");
  } catch (error) {
    toast.error(formatApiError(error));
  } finally {
    exportGenerating.value = false;
    jobWatcher = null;
  }
}

async function downloadArtifact() {
  if (!exportArtifact.value) return;
  try {
    await downloadPrivateFile(exportArtifact.value.url, exportArtifact.value.name);
  } catch (error) {
    toast.error(formatApiError(error));
  }
}

function openExport() {
  if (memberLevel.value < 2 && exportFormat.value !== "pdf" && exportFormat.value !== "png") {
    exportFormat.value = "pdf";
  }
  exportWatermark.value = memberLevel.value < 2;
  if (memberLevel.value < 3 && exportResolution.value === "4k") {
    exportResolution.value = "1080p";
  }
  exportOpen.value = true;
}

function chooseExportFormat(format: (typeof exportFormats)[number]) {
  if (memberLevel.value < format.level) {
    toast.info(format.level >= 3 ? "剪映草稿需要全能版会员权益" : "该格式需要畅享版或更高会员权益");
    return;
  }
  exportFormat.value = format.value;
  exportArtifact.value = null;
}

function onKeydown(event: KeyboardEvent) {
  const tag = (event.target as HTMLElement)?.tagName?.toLowerCase();
  const editing = ["input", "textarea", "select"].includes(tag) || (event.target as HTMLElement)?.isContentEditable;
  const command = event.ctrlKey || event.metaKey;
  if (command && event.key.toLowerCase() === "s") {
    event.preventDefault();
    void saveDocument(true);
    return;
  }
  if (previewOpen.value) {
    if (event.key === "ArrowRight") previewIndex.value = Math.min(pages.value.length - 1, previewIndex.value + 1);
    if (event.key === "ArrowLeft") previewIndex.value = Math.max(0, previewIndex.value - 1);
    if (event.key === "Escape") closePreview();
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
    zoomPercent.value = Math.min(200, zoomPercent.value + 10);
    return;
  }
  if (command && event.key === "-") {
    event.preventDefault();
    zoomPercent.value = Math.max(50, zoomPercent.value - 10);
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
  if (selectedObject.value && event.key.startsWith("Arrow")) {
    const step = event.shiftKey ? 10 : 1;
    if (event.key === "ArrowLeft") selectedObject.value.x -= step;
    if (event.key === "ArrowRight") selectedObject.value.x += step;
    if (event.key === "ArrowUp") selectedObject.value.y -= step;
    if (event.key === "ArrowDown") selectedObject.value.y += step;
    event.preventDefault();
  }
}


function flushDraftBeforeExit() {
  if (saveStatus.value === "saved" || saveStatus.value === "saving") return;
  persistOfflineDraft();
}

if (typeof window !== "undefined") {
  window.addEventListener("beforeunload", flushDraftBeforeExit);
  document.addEventListener("visibilitychange", () => {
    if (document.visibilityState === "hidden") flushDraftBeforeExit();
  });
}

onMounted(async () => {
  await loadEditor();
  await nextTick();
  updateViewport();
  if (canvasViewport.value) {
    resizeObserver = new ResizeObserver(updateViewport);
    resizeObserver.observe(canvasViewport.value);
  }
  window.addEventListener("keydown", onKeydown);
});

onBeforeUnmount(() => {
  window.removeEventListener("keydown", onKeydown);
  resizeObserver?.disconnect();
  jobWatcher?.cancel();
  if (saveTimer) window.clearTimeout(saveTimer);
  stopSpeaking();
});

onBeforeRouteLeave(async () => {
  if (saveStatus.value === "dirty" || saveStatus.value === "saving") {
    await saveDocument(false);
  }
  return saveStatus.value !== "conflict";
});
</script>

<template>
  <div v-if="loading" class="editor-loading">
    <div class="skeleton editor-loading-head" />
    <div class="editor-loading-body"><div class="skeleton" /><div class="skeleton" /><div class="skeleton" /></div>
  </div>

  <div v-else-if="doc && work" class="editor-shell">
    <header class="editor-topbar">
      <div class="editor-top-left">
        <button class="editor-back" @click="router.push('/works')"><AppIcon name="chevron-left" :size="19" /></button>
        <div class="editor-title">
          <input v-model="doc.meta.title" maxlength="60" aria-label="作品标题" />
          <span class="save-state" :class="saveStatus">
            <i v-if="saveStatus === 'saving'" class="spin">◌</i>
            <i v-else-if="saveStatus === 'dirty'" />
            {{ saveLabel }}
          </span>
          <button v-if="offlineDraftReady" class="offline-draft-chip" @click="restoreOfflineDraft">
            <AppIcon name="refresh" :size="12" /> 发现本地草稿{{ offlineDraftAt ? `（${offlineDraftAt.toLocaleTimeString("zh-CN")}）` : "" }}，点击恢复
          </button>
        </div>
      </div>
      <div class="editor-top-center">
        <button class="top-tool" :disabled="!canUndo" title="撤销 ⌘Z" @click="undo"><AppIcon name="undo" :size="17" /></button>
        <button class="top-tool" :disabled="!canRedo" title="重做 ⇧⌘Z" @click="redo"><AppIcon name="redo" :size="17" /></button>
        <span class="tool-separator" />
        <button class="zoom-button" @click="zoomPercent = Math.max(50, zoomPercent - 10)"><AppIcon name="minus" :size="15" /></button>
        <span class="zoom-value">{{ zoomPercent }}%</span>
        <button class="zoom-button" @click="zoomPercent = Math.min(180, zoomPercent + 10)"><AppIcon name="plus" :size="15" /></button>
        <button class="top-tool" title="适应画布" @click="zoomPercent = 100"><AppIcon name="maximize" :size="16" /></button>
      </div>
      <div class="editor-top-right">
        <button class="top-tool labeled" @click="saveDocument(true)"><AppIcon name="save" :size="16" /><span>保存</span></button>
        <button class="top-tool labeled" @click="openPreview()"><AppIcon name="play" :size="16" /><span>预览</span></button>
        <button class="top-tool labeled" @click="openExport"><AppIcon name="download" :size="16" /><span>导出</span></button>
        <button class="publish-button" @click="publishOpen = true">
          <AppIcon name="upload" :size="16" /> {{ work.status === "published" ? "更新发布" : work.status === "pending" ? "审核中" : "发布" }}
        </button>
        <button class="top-tool" title="更多" @click="openVersions"><AppIcon name="more" :size="17" /></button>
      </div>
    </header>

    <div class="editor-workspace">
      <aside class="pages-panel">
      <div class="panel-head"><span>页面</span><b>{{ pages.length }}/{{ pageLimit }}</b><button class="icon-button mini" :disabled="pageLimitReached" @click="addPage()"><AppIcon name="plus" :size="15" /></button></div>
        <div class="pages-list">
          <button v-for="(page, index) in pages" :key="page.id" class="page-thumb" :class="{ active: selectedPageIndex === index }" @click="selectPage(index)">
            <span class="thumb-canvas" :style="{ background: page.backgroundColor, backgroundImage: page.background ? `url(${page.background})` : undefined }">
              <span v-for="object in page.objects.filter((item) => item.visible && item.type === 'text').slice(0, 1)" :key="object.id" class="thumb-text">{{ objectText(object) }}</span>
            </span>
            <span class="thumb-label"><strong>{{ pageLabel(page, index) }}</strong><small>{{ page.kind === "cover" ? "COVER" : String(index + 1).padStart(2, "0") }}</small></span>
          </button>
        </div>
        <div class="pages-panel-foot">
          <button :disabled="pageLimitReached" @click="addPage()"><AppIcon name="plus" :size="14" /> 添加页</button>
          <button @click="duplicatePage"><AppIcon name="copy" :size="14" /> 复制页</button>
        </div>
      </aside>

      <section class="editor-main">
        <div class="editor-tool-rail">
          <button :class="{ active: rightTab === 'page' }" title="页面设置" @click="rightTab = 'page'"><AppIcon name="settings" :size="19" /></button>
          <span />
          <button title="添加文字" @click="addTextObject"><AppIcon name="type" :size="19" /></button>
          <button class="rail-upload" title="从素材库选择" @click="openAssetPicker('object')"><AppIcon name="image" :size="19" /></button><label class="rail-upload" title="上传新图片"><AppIcon name="upload" :size="19" /><input type="file" accept="image/*" @change="onAddImage" /></label>
          <button title="添加色块" @click="addShapeObject"><AppIcon name="square" :size="19" /></button>
          <button title="添加贴纸" @click="addStickerObject"><AppIcon name="star" :size="19" /></button>
          <span />
          <button :class="{ active: rightTab === 'layers' }" title="图层" @click="rightTab = 'layers'"><AppIcon name="layers" :size="19" /></button>
          <button :class="{ active: aiPanelOpen }" class="ai-rail-button" title="AI 画面" @click="aiPanelOpen = !aiPanelOpen"><AppIcon name="sparkles" :size="19" /></button>
        </div>

        <div ref="canvasViewport" class="canvas-viewport" @pointerdown.self="clearSelection" @pointermove="moveGesture" @pointerup="endGesture" @pointercancel="endGesture">
          <span class="canvas-backdrop-grain" />
          <div class="canvas-meta-top">
            <span>{{ activePage ? pageLabel(activePage, selectedPageIndex) : "" }}</span>
            <span>{{ pageSize.width }} × {{ pageSize.height }}</span>
          </div>
          <div
            v-if="activePage"
            class="page-surface"
            :style="{
              width: `${canvasWidth}px`,
              height: `${canvasHeight}px`,
              backgroundColor: activePage.backgroundColor,
              backgroundImage: activePage.background ? `url(${activePage.background})` : undefined,
            }"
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
              <img v-else-if="object.type === 'image'" :src="objectImageURL(object)" :alt="object.name" draggable="false" />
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
          <div class="canvas-bottom-meta">
            <span>{{ activePage?.narration ? `${activePage.narration.length} 字旁白` : "还没有旁白" }}</span>
            <span v-if="activePage?.audioStatus === 'ready'"><AppIcon name="mic" :size="12" /> 配音已准备</span>
            <span v-if="activePage?.musicId"><AppIcon name="music" :size="12" /> 已选背景音乐</span>
          </div>
        </div>
      </section>

      <aside class="properties-panel">
        <div class="property-tabs">
          <button :class="{ active: rightTab === 'page' }" @click="rightTab = 'page'">页面</button>
          <button :class="{ active: rightTab === 'layers' }" @click="rightTab = 'layers'">图层</button>
          <button :class="{ active: rightTab === 'style' }" :disabled="!selectedObject" @click="rightTab = 'style'">样式</button>
        </div>

        <div v-if="rightTab === 'page' && activePage" class="property-content">
          <section class="property-section">
            <div class="property-title"><h3>页面设置</h3><button class="icon-button mini" @click="deletePage"><AppIcon name="trash" :size="14" /></button></div>
            <label class="field compact"><span>页面类型</span><select v-model="activePage.kind"><option value="cover">封面</option><option value="page">内页</option><option value="back-cover">封底</option></select></label>
            <div class="field compact"><span>画面比例</span><div class="ratio-grid compact-ratios"><button v-for="ratio in editorRatios" :key="ratio" :class="{ active: activePage.ratio === ratio }" @click="changePageRatio(ratio)">{{ ratio }}</button></div></div>
            <label class="field compact"><span>背景颜色</span><div class="color-field"><input v-model="activePage.backgroundColor" type="color" /><input v-model="activePage.backgroundColor" /></div></label>
            <button class="property-upload" :disabled="filesUploading" @click="openAssetPicker('background')"><AppIcon name="image" :size="15" /> 从素材库选择背景</button><label class="property-upload"><AppIcon name="upload" :size="15" />{{ filesUploading ? "上传中…" : "替换页面背景" }}<input type="file" accept="image/*" :disabled="filesUploading" @change="onBackgroundUpload" /></label>
          </section>
          <section class="property-section">
            <div class="property-title"><h3>旁白与声音</h3><span class="badge" :class="activePage.audioStatus === 'ready' ? 'success' : 'draft'">{{ activePage.audioStatus === "ready" ? "已准备" : "待生成" }}</span></div>
            <label class="field compact"><span>这一页的旁白 <b>{{ activePage.narration.length }}/300</b></span><textarea v-model="activePage.narration" maxlength="300" rows="4" placeholder="这一页想读出的话……" /></label>
            <label class="field compact"><span>朗读音色</span><select v-model="activePage.audioVoiceId"><option value="">默认音色</option><option v-for="voice in voices" :key="voice.id" :value="voice.id">{{ voice.name }}</option></select></label>
            <button class="voice-preview-button" :disabled="narrating || !activePage.narration" @click="generateNarration"><AppIcon :name="narrating ? 'refresh' : 'mic'" :size="16" :class="{ spin: narrating }" />{{ narrating ? "正在生成旁白…" : activePage.audioStatus === "ready" ? "重新生成旁白" : "生成旁白" }}</button>
            <button class="voice-preview-button soft" :disabled="!activePage.narration" @click="speak(activePage.narration)"><AppIcon name="play" :size="15" /> 浏览器试听</button>
            <audio v-if="activePage.audioUrl" class="editor-tts-audio" :src="activePage.audioUrl" controls preload="metadata" />
          </section>
          <section class="property-section">
            <div class="property-title"><h3>背景音乐</h3><span class="muted-label">{{ currentMusic?.title || "未选择" }}</span></div>
            <div class="music-mini-list">
              <button v-for="item in music.slice(0, 4)" :key="item.id" :class="{ active: activePage.musicId === item.id }" @click="selectMusic(item)">
                <span class="music-icon"><AppIcon name="music" :size="15" /></span>
                <span><strong>{{ item.title }}</strong><small>{{ item.mood }} · {{ Math.floor(item.durationSeconds / 60) }}:{{ String(item.durationSeconds % 60).padStart(2, "0") }}</small></span>
                <AppIcon name="play" :size="13" />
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
              <button v-for="object in layerObjects" :key="object.id" :class="{ active: selectedObjectID === object.id, hidden: !object.visible }" @click="selectedObjectID = object.id; rightTab = 'style'">
                <span class="layer-icon"><AppIcon :name="object.type === 'text' ? 'type' : object.type === 'image' ? 'image' : object.type === 'shape' ? 'square' : 'star'" :size="15" /></span>
                <span class="layer-name">{{ object.name || object.type }}</span>
                <i class="layer-eye" @click.stop="toggleVisible(object)"><AppIcon :name="object.visible ? 'eye' : 'eye-off'" :size="14" /></i>
                <i class="layer-lock" @click.stop="toggleLocked(object)"><AppIcon :name="object.locked ? 'lock' : 'unlock'" :size="13" /></i>
              </button>
            </div>
            <div v-else class="small-empty">这一页还没有图层</div>
          </section>
          <section v-if="selectedObject" class="property-section layer-order-section">
            <div class="property-title"><h3>图层顺序</h3></div>
            <div class="layer-actions"><button @click="moveLayer(selectedObject, 1)">上移一层</button><button @click="moveLayer(selectedObject, -1)">下移一层</button><button class="danger-text" @click="deleteSelectedObject">删除对象</button></div>
          </section>
        </div>

        <div v-else-if="rightTab === 'style' && selectedObject" class="property-content">
          <section class="property-section">
            <div class="property-title"><h3>{{ selectedObject.name || "对象样式" }}</h3><button class="icon-button mini" @click="toggleLocked(selectedObject)"><AppIcon :name="selectedObject.locked ? 'lock' : 'unlock'" :size="14" /></button></div>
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
              <div class="selected-image-preview"><img :src="objectImageURL(selectedObject)" :alt="selectedObject.name" /></div>
              <label class="property-upload"><AppIcon name="upload" :size="15" /> 替换图片<input type="file" accept="image/*" @change="onAddImage" /></label>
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
          </section>
          <section class="property-section object-actions"><button @click="duplicateSelectedObject"><AppIcon name="copy" :size="14" /> 复制</button><button @click="toggleLocked(selectedObject)"><AppIcon :name="selectedObject.locked ? 'unlock' : 'lock'" :size="14" /> {{ selectedObject.locked ? "解锁" : "锁定" }}</button><button class="danger-text" @click="deleteSelectedObject"><AppIcon name="trash" :size="14" /> 删除</button></section>
        </div>
      </aside>

      <Transition name="fade">
        <aside v-if="aiPanelOpen" class="ai-drawer">
          <header><div><p class="eyebrow">AI SCENE</p><h3>生成这一页</h3></div><button class="icon-button" @click="aiPanelOpen = false"><AppIcon name="close" :size="17" /></button></header>
          <div class="ai-drawer-body">
            <label class="field"><span>画面描述</span><textarea v-model="aiPrompt" rows="5" placeholder="例如：月光下，小满和纸鹤站在云朵邮局门口，远处有一盏温暖的灯……" /></label>
            <label class="field"><span>画面风格</span><select v-model="aiStyle"><option v-if="workDetail?.work.style && !['柔光水彩','东方绘本','暖色手绘','剪影拼贴','电影感插画','蜡笔童话'].includes(workDetail.work.style)" :value="workDetail.work.style">{{ workDetail.work.style }}</option><option>柔光水彩</option><option>东方绘本</option><option>暖色手绘</option><option>剪影拼贴</option><option>电影感插画</option><option>蜡笔童话</option></select></label>
            <div class="ai-page-preview"><span>目标页面</span><strong>{{ activePage ? pageLabel(activePage, selectedPageIndex) : "" }}</strong><small>{{ activePage?.ratio }}</small></div>
            <div v-if="aiJob" class="ai-generation-progress"><div><span>{{ aiJob.stage }}</span><b>{{ aiJob.progress }}%</b></div><div class="job-progress-track"><i :style="{ width: `${aiJob.progress}%` }" /></div></div>
            <button class="ai-generate-submit" :disabled="aiGenerating" @click="generateScene"><AppIcon :name="aiGenerating ? 'refresh' : 'sparkles'" :size="17" :class="{ spin: aiGenerating }" />{{ aiGenerating ? "正在生成画面…" : `生成场景 · ${session.plan?.level ? 3 : 5} 积分` }}</button>
            <div class="ai-batch-block">
              <div class="ai-batch-head"><strong>一键生成全部页面</strong><button class="ghost-button small" :disabled="batchLoading" @click="openBatchPanel">{{ batchLoading ? "计算中…" : "刷新预估" }}</button></div>
              <div v-if="batchEstimate" class="ai-batch-summary"><span>{{ batchEstimate.pageCount }} 页 · 每页 {{ batchEstimate.costPerPage }} 积分</span><strong>{{ batchEstimate.totalCost }} 积分</strong></div>
              <div v-if="batchEstimate && !batchEstimate.canRun" class="ai-batch-warning">余额 {{ batchEstimate.balance }} 积分不足，请先充值或减少页面。</div>
              <div v-if="batchGenerating" class="ai-generation-progress"><div><span>批量生成中</span><b>{{ batchProgress.done }} / {{ batchProgress.total }}</b></div><div class="job-progress-track"><i :style="{ width: `${batchProgress.total ? Math.round((batchProgress.done / batchProgress.total) * 100) : 0}%` }" /></div></div>
              <button v-if="batchGenerating" class="ghost-button small batch-cancel-button" :disabled="batchCanceling" @click="cancelBatchGeneration"><AppIcon name="close" :size="13" />{{ batchCanceling ? "取消中…" : `取消整批生成（${batchJobIDs.length} 个任务）` }}</button>
              <button class="ai-generate-submit secondary" :disabled="batchGenerating || batchLoading || !batchEstimate?.canRun" @click="generateAllPages"><AppIcon :name="batchGenerating ? 'refresh' : 'layers'" :size="16" :class="{ spin: batchGenerating }" />{{ batchGenerating ? "正在批量生成…" : "一键生成全部页面" }}</button>
            </div>
            <div class="ai-drawer-tip"><AppIcon name="shield" :size="14" /><span>角色外观会自动带入。生成结果经过内容审核，可随时撤销。</span></div>
          </div>
        </aside>
      </Transition>
    </div>

    <footer class="editor-footer">
      <span><AppIcon name="cloud" :size="14" /> {{ saveLabel }}</span>
      <span>{{ pageProgress }} · {{ doc.meta.ratio }} · {{ doc.meta.style }}</span>
      <span class="editor-shortcuts"><kbd>⌘S</kbd> 保存 <kbd>⌘Z</kbd> 撤销 <kbd>⌘D</kbd> 复制 <kbd>⌘+/-</kbd> 缩放 <kbd>⌫</kbd> 删除</span>
    </footer>

    <Teleport to="body">
      <Transition name="modal">
        <div v-if="previewOpen" class="book-preview-overlay" @click.self="closePreview">
          <header class="preview-head">
            <div><span>{{ doc.meta.author }}</span><strong>{{ doc.meta.title }}</strong></div>
            <div class="preview-actions">
              <div class="preview-ratio-switcher"><button :class="{ active: !previewRatio }" @click="previewRatio = ''">原比例</button><button v-for="ratio in editorRatios.filter((item) => item !== '3:4')" :key="ratio" :class="{ active: previewRatio === ratio }" @click="previewRatio = ratio">{{ ratio }}</button></div>
              <button class="icon-button" @click="speak(previewPageData?.narration || '')"><AppIcon name="mic" :size="17" /></button><button class="icon-button" @click="closePreview"><AppIcon name="close" :size="18" /></button>
            </div>
          </header>
          <div v-if="previewRatioChanged" class="preview-reflow-note"><AppIcon name="layers" :size="15" /> 正在以 {{ activePreviewRatio }} 临时预览。比例变化可能需要回到编辑器重新排版文字和图片。</div>
          <div class="preview-stage">
            <button class="preview-arrow" :disabled="previewIndex === 0" @click="stopSpeaking(); previewIndex--"><AppIcon name="chevron-left" :size="28" /></button>
            <div v-if="previewPageData" class="preview-page" :style="{ width: `${previewWidth}px`, aspectRatio: `${previewPageSize.width}/${previewPageSize.height}`, backgroundColor: previewPageData.backgroundColor, backgroundImage: previewPageData.background ? `url(${previewPageData.background})` : undefined }">
              <div v-for="object in previewObjects" :key="object.id" class="preview-object" :style="previewObjectStyle(object)">
                <div v-if="object.type === 'text'" :style="previewTextObjectStyle(object)">{{ objectText(object) }}</div>
                <img v-else-if="object.type === 'image'" :src="objectImageURL(object)" :alt="object.name" />
                <div v-else-if="object.type === 'shape'" :style="{ width: '100%', height: '100%', background: String(object.props.fill || '#F3C9A7'), borderRadius: `${Number(object.props.borderRadius || 22)}px` }" />
                <div v-else :style="{ color: objectColor(object), fontSize: `${Number(object.props.size || 64)}px` }">{{ object.props.glyph || "✦" }}</div>
              </div>
            </div>
            <button class="preview-arrow" :disabled="previewIndex >= pages.length - 1" @click="stopSpeaking(); previewIndex++"><AppIcon name="chevron-right" :size="28" /></button>
          </div>
          <footer class="preview-foot">
            <button class="preview-narration" @click="speak(previewPageData?.narration || '')"><span><AppIcon :name="speaking ? 'pause' : 'play'" :size="17" /></span><span><strong>{{ speaking ? "正在朗读" : "朗读这一页" }}</strong><small>{{ previewPageData?.narration || "这一页没有旁白" }}</small></span></button>
            <div class="preview-dots"><button v-for="(page, index) in pages" :key="page.id" :class="{ active: index === previewIndex }" @click="stopSpeaking(); previewIndex = index" /></div>
            <span class="preview-page-count">{{ previewIndex + 1 }} / {{ pages.length }}</span>
          </footer>
        </div>
      </Transition>
    </Teleport>

    <AppModal :open="exportOpen" title="导出作品" subtitle="EXPORT & DELIVERY" width="720px" @close="exportOpen = false">
      <div class="export-grid">
        <button v-for="format in exportFormats" :key="format.value" class="export-format" :class="{ active: exportFormat === format.value, locked: memberLevel < format.level }" @click="chooseExportFormat(format)">
          <span class="export-icon"><AppIcon :name="format.icon" :size="22" /></span>
          <span><strong>{{ format.label }}</strong><small>{{ memberLevel < format.level ? (format.level >= 3 ? "需要全能版" : "需要畅享版") : format.detail }}</small></span>
          <i>{{ exportFormat === format.value ? "✓" : "" }}</i>
        </button>
      </div>
      <div class="export-options">
        <label class="field compact"><span>清晰度</span><select v-model="exportResolution"><option value="720p">标准 720P</option><option value="1080p">高清 1080P</option><option value="2k">超清 2K</option><option value="4k" :disabled="memberLevel < 3">专业 4K（全能版）</option></select></label>
        <label class="setting-check"><input v-model="exportWatermark" type="checkbox" :disabled="memberLevel < 2" /><span><strong>{{ memberLevel >= 2 && session.user?.exportWatermark ? "添加自定义水印" : "添加星页水印" }}</strong><small>{{ memberLevel < 2 ? "当前权益导出会强制带平台水印" : session.user?.exportWatermark ? `将使用「${session.user.exportWatermark}」` : "可在个人资料中设置自定义水印" }}</small></span></label>
      </div>
      <div v-if="exportJob" class="export-progress">
        <div><span>{{ exportJob.stage || "正在排队" }}</span><b>{{ exportJob.progress }}%</b></div>
        <div class="job-progress-track"><i :style="{ width: `${exportJob.progress}%` }" /></div>
      </div>
      <div v-if="exportArtifact" class="export-result">
        <span class="export-result-icon"><AppIcon name="check" :size="18" /></span>
        <div><strong>文件已准备好</strong><small>{{ exportArtifact.name }} · {{ Math.round(exportArtifact.size / 1024) }} KB</small></div>
        <button class="secondary-button" @click="downloadArtifact"><AppIcon name="download" :size="15" /> 下载</button>
      </div>
      <template #footer>
        <span class="modal-foot-note">本次导出预计消耗 {{ session.plan?.level ? 1 : 2 }} 积分</span>
        <button class="secondary-button" @click="exportOpen = false">关闭</button>
        <button class="primary-button" :disabled="exportGenerating" @click="startExport"><AppIcon :name="exportGenerating ? 'refresh' : 'download'" :size="16" :class="{ spin: exportGenerating }" />{{ exportGenerating ? "正在导出…" : "生成文件" }}</button>
      </template>
    </AppModal>

    <AppModal :open="versionsOpen" title="版本历史" subtitle="VERSION HISTORY" width="560px" @close="versionsOpen = false">
      <div v-if="versions.length" class="version-list">
        <div v-for="version in versions" :key="version.id" class="version-row">
          <span class="version-icon" :class="{ automatic: version.automatic }"><AppIcon :name="version.automatic ? 'refresh' : 'save'" :size="15" /></span>
          <div><strong>{{ version.label }}</strong><small>版本 {{ version.revision }} · {{ new Date(version.createdAt).toLocaleString("zh-CN") }}</small></div>
          <button class="ghost-button" :disabled="versionDiffLoading" @click="compareVersion(version.id)">对比</button>
          <button class="ghost-button" @click="restoreVersion(version.id)">恢复</button>
        </div>
      </div>
      <div v-else class="small-empty">还没有版本记录</div>
    </AppModal>

    <AppModal :open="versionDiffOpen" title="版本差异" subtitle="VERSION DIFF" width="680px" @close="versionDiffOpen = false">
      <template v-if="versionDiff">
        <div class="version-diff-head">
          <div><span>对比基准</span><strong>{{ versionDiff.baseLabel }}</strong><small>版本 {{ versionDiff.baseRevision }}</small></div>
          <AppIcon name="arrow-right" :size="18" />
          <div><span>当前草稿</span><strong>{{ versionDiff.targetLabel }}</strong><small>版本 {{ versionDiff.targetRevision }}</small></div>
        </div>
        <section v-if="versionDiff.metaChanges.length" class="version-diff-section">
          <h4>作品信息</h4>
          <div v-for="change in versionDiff.metaChanges" :key="change.field" class="version-diff-row">
            <strong>{{ change.field }}</strong>
            <span class="version-diff-before">{{ change.before || "（空）" }}</span>
            <AppIcon name="arrow-right" :size="13" />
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

    <AppModal :open="publishOpen" title="发布这本书" subtitle="READY TO SHARE?" width="500px" @close="publishOpen = false">
      <div class="publish-summary">
        <div class="publish-cover" :style="{ backgroundImage: `url(${work?.coverUrl})` }" />
        <div><h3>{{ doc.meta.title }}</h3><p>{{ work?.pageCount }} 页 · {{ doc.meta.style }} · {{ doc.meta.language }}</p><span class="badge pending">发布前需要内容审核</span></div>
      </div>
      <ul class="publish-checks"><li><AppIcon name="check" :size="14" /> 公开内容会生成不可变阅读快照</li><li><AppIcon name="check" :size="14" /> 审核通过后才会出现在广场</li><li><AppIcon name="check" :size="14" /> 之后修改草稿不会影响线上版本</li></ul>
      <template #footer><button class="secondary-button" @click="publishOpen = false">再想想</button><button class="primary-button" @click="publish"><AppIcon name="upload" :size="16" /> 提交审核</button></template>
    </AppModal>

    <AppModal :open="assetPickerOpen" title="选择素材" subtitle="MEDIA LIBRARY" width="680px" @close="assetPickerOpen = false">
      <div v-if="pickerLoading" class="asset-picker-grid"><div v-for="i in 6" :key="i" class="asset-picker-card skeleton-card"><div class="skeleton" /></div></div>
      <div v-else-if="pickerAssets.length" class="asset-picker-grid">
        <button v-for="asset in pickerAssets" :key="asset.id" class="asset-picker-card" :disabled="asset.status === 'rejected'" @click="applyPickedAsset(asset)">
          <img :src="asset.thumbUrl || asset.url" :alt="asset.name" loading="lazy" />
          <span>{{ asset.name }}</span>
          <small v-if="asset.status !== 'ready'">{{ asset.status === "pending" ? "审核中" : "不可用" }}</small>
        </button>
      </div>
      <div v-else class="small-empty">素材库还没有图片，先在上传入口添加。</div>
      <template #footer><button class="secondary-button" @click="assetPickerOpen = false">关闭</button></template>
    </AppModal>

    <AppModal :open="conflictOpen" title="检测到较新的版本" subtitle="VERSION CONFLICT" width="500px" @close="conflictOpen = false">
      <p class="conflict-copy">另一个窗口已经保存了更新的内容。为避免覆盖，当前更改没有提交。你可以载入云端最新版本，或复制本地内容后再合并。</p>
      <template #footer>
        <button class="secondary-button" @click="copyLocalDocument">复制本地内容</button>
        <button class="primary-button" @click="conflictOpen = false; clearOfflineDraft(); reloadDocument()">载入云端版本</button>
      </template>
    </AppModal>
  </div>

  <div v-else class="empty-state"><strong>作品不存在</strong><RouterLink class="primary-button" to="/works">返回作品列表</RouterLink></div>
</template>
