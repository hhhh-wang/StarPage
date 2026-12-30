<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, reactive, ref, watch } from "vue";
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
import type { Job, JobEstimate, WorkDetail } from "../types";
import type { Character, Shot } from "@starpage/document-schema";

const route = useRoute();
const router = useRouter();
const session = useSessionStore();
const toast = useToastStore();

const loading = ref(true);
const loadError = ref("");
const saveError = ref("");
const saveUnconfirmed = ref(false);
const checkingSave = ref(false);
const checkedServerBook = ref<WorkDetail["book"] | null>(null);
const actionError = ref("");
const navigating = ref(false);
const importing = ref(false);
const characterSaving = ref(false);
const recoveryEditing = ref(false);
const retryingContent = ref(false);
let locatingOriginalContent = false;
const characterError = ref("");
const lastSavedAt = ref("");
const bookVersion = ref("");
const stepHeading = ref<HTMLElement | null>(null);
const saveAlert = ref<HTMLElement | null>(null);
const jobBanner = ref<HTMLElement | null>(null);
const storyInput = ref<HTMLTextAreaElement | null>(null);
const storyEditor = ref<HTMLTextAreaElement | null>(null);
const storyExamples = ref<HTMLDetailsElement | null>(null);
const storyboardList = ref<HTMLElement | null>(null);
const assistantExpanded = ref(false);
const importInput = ref<HTMLInputElement | null>(null);
const writingManually = ref(false);
const saving = ref(false);
const creating = ref(false);
const createError = ref("");
const themeError = ref("");
const themeInput = ref<HTMLTextAreaElement | null>(null);
const detail = ref<WorkDetail | null>(null);
const step = ref(1);
const storyDraft = ref("");
const synopsisDraft = ref("");
const moralDraft = ref("");
const characters = ref<Character[]>([]);
const shots = ref<Shot[]>([]);
const activeJob = ref<Job | null>(null);
const generating = ref(false);
const dirty = ref(false);
const autoSaveReady = ref(false);
const storyEstimate = ref<JobEstimate | null>(null);
const estimateLoading = ref(false);
const estimateError = ref("");
type GenerationRequest = { capability: "story" | "storyboard" | "character"; character?: Character };
const generationRequest = ref<GenerationRequest | null>(null);
const generationEstimate = ref<JobEstimate | null>(null);
const generationEstimateLoading = ref(false);
const generationEstimateError = ref("");
const generateStage = ref("");
const characterModalOpen = ref(false);
const editingCharacterIndex = ref(-1);
const characterDraft = reactive({
  name: "",
  category: "主角",
  role: "",
  age: "",
  gender: "",
  appearance: "",
  style: "",
  prompt: "",
  refImageUrl: "",
});
const startForm = reactive({
  title: "",
  theme: "",
  genre: "童话",
  ageRange: "3-6岁",
  language: "zh-CN",
  ratio: "4:3",
  style: "柔光水彩",
});
const params = reactive({
  theme: "",
  genre: "童话",
  ageRange: "3-6岁",
  language: "zh-CN",
  perspective: "第三人称",
  wordTarget: 600,
  deepThink: true,
  webSearch: false,
  personification: false,
});
let activeWatcher: JobWatcher | null = null;
let autosaveTimer: number | undefined;
let estimateTimer: number | undefined;
let saveFlight: Promise<void> | null = null;
let savedBookState = "";
let loadVersion = 0;
let estimateVersion = 0;
let generationEstimateVersion = 0;
let disposed = false;
let pendingBookSnapshot: string | null = null;
let reenteredBookSnapshot = false;

const contentOperations = useContentOperations({
  userID: () => session.user?.id,
  generation: () => session.generation,
  storageID: "book-wizard",
  confirmed: confirmContentOperation,
});
const contentPending = contentOperations.pending;
const contentNeedsCheck = contentOperations.needsCheck;
const contentBusy = computed(() => contentOperations.submitting.value || contentOperations.checking.value);
const contentError = contentOperations.error;
const contentRecoveryOpen = computed(() => contentNeedsCheck.value && !recoveryEditing.value && !creating.value && !saving.value && !characterSaving.value);

const work = computed(() => detail.value?.work);
const workId = computed(() => String(route.params.id || ""));
const contentTargetMatches = computed(() => {
  const original = contentPending.value;
  if (!original) return false;
  if (original.operation === "create_work") return !workId.value && original.path === "/api/v1/works";
  return original.workId === workId.value && (original.operation === "patch_book" && original.path === `/api/v1/works/${workId.value}/book` || original.operation === "add_character" && original.path === `/api/v1/works/${workId.value}/characters`);
});
const contentCanRetry = computed(() => contentTargetMatches.value && contentOperations.canRetry.value);
const recoveringBookInput = computed(() => recoveryEditing.value && contentTargetMatches.value && contentPending.value?.operation === "patch_book");
const wordCount = computed(() => storyDraft.value.replace(/\s/g, "").length);
const hasStoryContent = computed(() => Boolean(storyDraft.value || synopsisDraft.value || moralDraft.value || characters.value.length || shots.value.length));
const editingLocked = computed(() => generating.value || importing.value || characterSaving.value || navigating.value || retryingContent.value || contentNeedsCheck.value && !contentOperations.submitting.value || Boolean(generationRequest.value));
const inputLocked = computed(() => generating.value || importing.value || characterSaving.value || navigating.value || retryingContent.value || contentOperations.checking.value || contentNeedsCheck.value && !contentOperations.submitting.value && !recoveringBookInput.value || Boolean(generationRequest.value));
const saveLabel = computed(() => saveError.value ? "保存失败，修改仍保留在本页" : saving.value ? "正在保存…" : dirty.value ? "有修改待保存" : lastSavedAt.value ? `已保存 · ${new Intl.DateTimeFormat("zh-CN", { hour: "2-digit", minute: "2-digit" }).format(new Date(lastSavedAt.value))}` : "进度已保存");
const generationTitle = computed(() => generationRequest.value?.capability === "character" ? `生成角色：${generationRequest.value.character?.name || "角色"}` : generationRequest.value?.capability === "storyboard" ? "生成分镜" : "生成故事");
const stepDefs = computed(() => [
  { index: 1, label: "故事", icon: "book", hint: "撰写正文和大纲", summary: wordCount.value ? `正文 ${wordCount.value} 字` : "" },
  { index: 2, label: "角色", icon: "users", hint: "让角色被记住", summary: characters.value.length ? `${characters.value.length} 个角色` : "" },
  { index: 3, label: "分镜", icon: "layers", hint: "安排每一次翻页", summary: shots.value.length ? `${shots.value.length} 个镜头` : "" },
  { index: 4, label: "场景", icon: "image", hint: "进入场景编辑器", summary: work.value?.pageCount ? `${work.value.pageCount} 页` : "" },
]);
const promptExamples = [
  "一个害怕黑暗的孩子，和一盏会讲故事的灯",
  "如果云朵会写信，它想对城市说什么？",
  "外婆的旧缝纫机里住着一只会做衣服的猫",
  "最后一颗星星从天空掉进了学校操场",
  "一只小鲸鱼在图书馆的鱼缸里长大",
  "夏天结束前，我们要把风装进瓶子里",
];
const exampleOffset = ref(0);
const examplesPerGroup = 3;
const visibleExamples = computed(() => promptExamples.slice(exampleOffset.value, exampleOffset.value + examplesPerGroup));
const writingGenres = ["童话", "成长故事", "科普故事", "亲情故事", "冒险", "幽默故事", "无字故事", "诗歌故事"];
const ageRanges = ["0-3岁", "3-6岁", "5-8岁", "6-10岁"];
const languages = [{ value: "zh-CN", label: "简体中文" }, { value: "en-US", label: "英语" }];
const artStyles = ["柔光水彩", "东方手绘", "暖色手绘", "剪影拼贴", "电影感插画", "蜡笔童话"];
const characterCategories = ["主角", "伙伴", "配角", "反派", "场景角色"];
const shotActs = ["起", "承", "转", "合"];
const shotStatuses: Record<string, { label: string; badge: string }> = {
  draft: { label: "草稿", badge: "draft" },
  ready: { label: "已就绪", badge: "success" },
  running: { label: "生成中", badge: "running" },
  failed: { label: "失败", badge: "failed" },
};
const ratios = [
  { value: "4:3", label: "经典横版", hint: "4:3" },
  { value: "1:1", label: "方形星页", hint: "1:1" },
  { value: "3:4", label: "竖向星页", hint: "3:4" },
  { value: "16:9", label: "宽屏跨页", hint: "16:9" },
  { value: "9:16", label: "手机竖屏", hint: "9:16" },
];

async function load() {
  const version = ++loadVersion;
  const targetID = workId.value;
  if (autosaveTimer) window.clearTimeout(autosaveTimer);
  activeWatcher?.cancel();
  generating.value = false;
  activeJob.value = null;
  generationRequest.value = null;
  autoSaveReady.value = false;
  checkingSave.value = false;
  if (!workId.value) {
    loading.value = false;
    return;
  }
  loading.value = true;
  loadError.value = "";
  try {
    const response = await api.get<WorkDetail>(`/api/v1/works/${targetID}`);
    if (disposed || version !== loadVersion) return;
    if (!response.book) throw new Error("这份作品没有可编辑的故事设定");
    detail.value = response;
    if (response.book) {
      bookVersion.value = response.book.updatedAt || "";
      step.value = Math.min(4, Math.max(1, response.book.step || 1));
      storyDraft.value = response.book.story || "";
      synopsisDraft.value = response.book.synopsis || "";
      moralDraft.value = response.book.moral || "";
      characters.value = response.book.characters || [];
      shots.value = response.book.shots || [];
      Object.assign(params, {
        theme: response.book.theme || "",
        genre: response.book.genre || "童话",
        ageRange: response.book.ageRange || "3-6岁",
        language: response.book.language || "zh-CN",
        perspective: response.book.perspective || "第三人称",
        wordTarget: response.book.wordTarget || 600,
        deepThink: response.book.deepThink ?? true,
        webSearch: response.book.webSearch ?? false,
        personification: response.book.personification ?? false,
      });
    }
    writingManually.value = false;
    savedBookState = JSON.stringify(currentBookPatch());
    dirty.value = false;
    saveError.value = "";
    saveUnconfirmed.value = contentNeedsCheck.value;
    checkedServerBook.value = null;
    lastSavedAt.value = response.book.updatedAt || "";
    await nextTick();
    autoSaveReady.value = true;
    if (step.value === 4 && !contentNeedsCheck.value) {
      await router.replace(`/editor/${targetID}`);
      return;
    }
    void refreshStoryEstimate();
  } catch (error) {
    if (!disposed && version === loadVersion) loadError.value = formatApiError(error);
  } finally {
    if (!disposed && version === loadVersion) loading.value = false;
  }
}

async function startCreate() {
  if (creating.value || contentOperations.blocked.value) return;
  createError.value = "";
  themeError.value = "";
  if (!startForm.theme.trim()) {
    themeError.value = "写下一句话作为故事主题，或选择一颗故事种子。";
    themeInput.value?.focus();
    return;
  }
  creating.value = true;
  try {
    const response = await contentOperations.start({ operation: "create_work", method: "POST", path: "/api/v1/works" }, currentCreateInput());
    if (!response) { createError.value = contentError.value; return; }
    await router.replace(`/create/book/${response.workId}`);
  } catch (error) {
    createError.value = formatApiError(error);
  } finally {
    creating.value = false;
  }
}

function currentCreateInput() {
  return { type: "book", title: startForm.title.trim() || "未命名星页", theme: startForm.theme, genre: startForm.genre, ageRange: startForm.ageRange, language: startForm.language, ratio: startForm.ratio, style: startForm.style };
}

function currentBookPatch() {
  return {
    step: step.value,
    theme: params.theme,
    genre: params.genre,
    ageRange: params.ageRange,
    language: params.language,
    perspective: params.perspective,
    wordTarget: params.wordTarget,
    deepThink: params.deepThink,
    webSearch: params.webSearch,
    personification: params.personification,
    story: storyDraft.value,
    synopsis: synopsisDraft.value,
    moral: moralDraft.value,
    characters: characters.value,
    shots: shots.value,
  };
}

async function confirmContentOperation(receipt: ContentReceipt) {
  if (disposed) return;
  if (receipt.operation === "create_work") {
    if (!receipt.workId || !receipt.work || receipt.work.type !== "book") throw new Error("原创建结果不是当前故事作品，请继续核对。");
    return;
  }
  if (receipt.workId !== workId.value) {
    if (!receipt.workId) throw new Error("原操作结果缺少作品，请继续核对。");
    return;
  }
  if (receipt.operation === "patch_book") {
    const version = receipt.book?.updatedAt || receipt.updatedAt;
    if (!version) throw new Error("原故事保存结果缺少版本，请继续核对。");
    bookVersion.value = version;
    lastSavedAt.value = version;
    if (reenteredBookSnapshot && receipt.book?.workId) savedBookState = JSON.stringify(bookPatchFrom(receipt.book));
    else if (pendingBookSnapshot) savedBookState = pendingBookSnapshot;
    dirty.value = JSON.stringify(currentBookPatch()) !== savedBookState;
    return;
  }
  if (receipt.operation === "add_character") {
    const created = receipt.character;
    if (!created?.id || !created.bookUpdatedAt) throw new Error("原角色结果缺少版本，请继续核对。");
    const { bookUpdatedAt, ...character } = created;
    bookVersion.value = bookUpdatedAt;
    lastSavedAt.value = bookUpdatedAt;
    const found = characters.value.findIndex(value => value.id === character.id);
    if (found < 0) characters.value.push(character);
    editingCharacterIndex.value = found < 0 ? characters.value.length - 1 : found;
  }
}

async function inspectContentOperation() {
  if (contentBusy.value || !contentPending.value) return;
  const original = contentPending.value;
  const recoveredSnapshot = pendingBookSnapshot;
  const scope = recoveryScope();
  const wasAutoSaveReady = autoSaveReady.value;
  autoSaveReady.value = false;
  const receipt = await contentOperations.inspect();
  if (!receipt || disposed || scope !== recoveryScope()) { if (!disposed && scope === recoveryScope()) autoSaveReady.value = wasAutoSaveReady; return; }
  await completeRecoveredContentOperation(original, receipt, recoveredSnapshot, wasAutoSaveReady, scope);
}

function recoveryScope() {
  return `${session.user?.id || ""}:${session.generation || 0}:${loadVersion}:${workId.value}`;
}

async function completeRecoveredContentOperation(original: NonNullable<typeof contentPending.value>, receipt: ContentReceipt, recoveredSnapshot: string | null, wasAutoSaveReady: boolean, scope: string) {
  if (disposed || scope !== recoveryScope()) return;
  recoveryEditing.value = false;
  if (receipt.operation === "create_work") {
    createError.value = "";
    await router.replace(`/create/book/${receipt.workId}`);
    return;
  }
  if (original.workId !== workId.value) {
    await router.replace(`/create/book/${receipt.workId}`);
    return;
  }
  saveUnconfirmed.value = false;
  saveError.value = "";
  pendingBookSnapshot = null;
  reenteredBookSnapshot = false;
  const version = loadVersion;
  const targetID = workId.value;
  checkingSave.value = true;
  try {
    const current = await api.get<WorkDetail>(`/api/v1/works/${targetID}`);
    if (disposed || version !== loadVersion || targetID !== workId.value || scope !== recoveryScope()) return;
    if (!current.book) throw new Error("服务器未返回当前故事设定");
    checkedServerBook.value = current.book;
    bookVersion.value = current.book.updatedAt || bookVersion.value;
    if (original.operation === "patch_book" && !recoveredSnapshot) savedBookState = JSON.stringify(bookPatchFrom(current.book));
    dirty.value = JSON.stringify(currentBookPatch()) !== savedBookState;
  } catch (failure) {
    if (!disposed && targetID === workId.value && version === loadVersion && scope === recoveryScope()) { saveError.value = formatApiError(failure); saveUnconfirmed.value = true; }
  } finally { if (!disposed && targetID === workId.value && version === loadVersion && scope === recoveryScope()) { checkingSave.value = false; autoSaveReady.value = wasAutoSaveReady; if (autosaveTimer) window.clearTimeout(autosaveTimer); } }
}

async function editContentOperation() {
  if (!contentCanRetry.value || disposed) return;
  recoveryEditing.value = true;
  if (contentPending.value?.operation === "create_work") { await nextTick(); themeInput.value?.focus(); }
  else if (contentPending.value?.operation === "add_character") {
    if (!contentOperations.hasOriginalBody.value && !characterDraft.style) characterDraft.style = work.value?.style || "柔光水彩";
    editingCharacterIndex.value = -1; characterModalOpen.value = true;
  }
  else { writingManually.value = true; await nextTick(); storyInput.value?.focus(); }
}

function returnToContentRecovery() {
  recoveryEditing.value = false;
  if (contentPending.value?.operation === "add_character") characterModalOpen.value = false;
}

async function retryContentOperation() {
  if (!contentCanRetry.value || contentBusy.value || disposed || !contentPending.value) return;
  if (!recoveryEditing.value && !contentOperations.hasOriginalBody.value) { await editContentOperation(); return; }
  const original = contentPending.value;
  const scope = recoveryScope();
  let input: Record<string, unknown> | undefined;
  if (recoveryEditing.value) {
    if (original.operation === "create_work") {
      if (!startForm.theme.trim()) { themeError.value = "请重新填写原故事主题。"; themeInput.value?.focus(); return; }
      input = currentCreateInput();
    } else if (original.operation === "patch_book") {
      pendingBookSnapshot = JSON.stringify(currentBookPatch());
      reenteredBookSnapshot = true;
      input = JSON.parse(pendingBookSnapshot);
    } else if (original.operation === "add_character") {
      if (!characterDraft.name.trim()) { characterError.value = "请重新填写原角色名称。"; return; }
      input = { ...characterDraft };
    }
  }
  const recoveredSnapshot = pendingBookSnapshot;
  const wasAutoSaveReady = autoSaveReady.value;
  autoSaveReady.value = false;
  if (autosaveTimer) window.clearTimeout(autosaveTimer);
  retryingContent.value = true;
  try {
    const receipt = await contentOperations.retryOriginal(input);
    if (disposed || scope !== recoveryScope()) return;
    if (!receipt) {
      if (original.operation === "create_work") createError.value = contentError.value;
      else if (original.operation === "add_character") characterError.value = contentError.value;
      else { saveError.value = contentError.value; saveUnconfirmed.value = true; }
      autoSaveReady.value = wasAutoSaveReady;
      return;
    }
    await completeRecoveredContentOperation(original, receipt, recoveredSnapshot, wasAutoSaveReady, scope);
  } finally { if (!disposed && scope === recoveryScope()) retryingContent.value = false; }
}

async function locateOriginalContentOperation() {
  const original = contentPending.value;
  if (!original || contentBusy.value || contentTargetMatches.value) return;
  const scope = recoveryScope();
  locatingOriginalContent = true;
  try { await router.replace(original.operation === "create_work" ? "/create/book" : `/create/book/${original.workId}`); }
  finally { if (!disposed && scope === recoveryScope()) locatingOriginalContent = false; }
}

function abandonContentOperation() {
  if (!contentOperations.canAbandon.value || !window.confirm("只清除本页恢复标识，不会取消服务器操作。请核对当前内容后再决定是否重新提交。确定放弃本地恢复？")) return;
  const operation = contentPending.value?.operation;
  if (!contentOperations.abandon()) return;
  recoveryEditing.value = false; pendingBookSnapshot = null; reenteredBookSnapshot = false;
  if (autosaveTimer) window.clearTimeout(autosaveTimer);
  if (operation === "create_work") createError.value = "已放弃本地恢复。请核对我的作品后再决定是否重新创建。";
  else {
    characterModalOpen.value = false; checkedServerBook.value = null; saveUnconfirmed.value = true;
    saveError.value = "已放弃本地恢复，尚未重新提交。请查询服务器当前内容，再明确决定是否保存本页修改。";
  }
}

function bookPatchFrom(value: NonNullable<WorkDetail["book"]>) {
  return { step: Math.min(4, Math.max(1, value.step || 1)), theme: value.theme || "", genre: value.genre || "童话", ageRange: value.ageRange || "3-6岁", language: value.language || "zh-CN", perspective: value.perspective || "第三人称", wordTarget: value.wordTarget || 600, deepThink: value.deepThink ?? true, webSearch: value.webSearch ?? false, personification: value.personification ?? false, story: value.story || "", synopsis: value.synopsis || "", moral: value.moral || "", characters: value.characters || [], shots: value.shots || [] };
}

async function saveBook(silent = false) {
  if (!workId.value || !autoSaveReady.value || disposed) return;
  if (!saveFlight && (saveUnconfirmed.value || contentOperations.blocked.value)) throw new Error("保存结果未确认，请先查询原请求和服务器状态后再决定是否重新保存。");
  if (autosaveTimer) window.clearTimeout(autosaveTimer);
  if (!saveFlight) {
    const targetID = workId.value;
    saving.value = true;
    saveError.value = "";
    // 串行提交快照：请求期间继续输入时，必须补存新内容后才能显示已保存或离开。
    saveFlight = (async () => {
      while (!disposed && targetID === workId.value) {
        const snapshot = JSON.stringify(currentBookPatch());
        if (snapshot === savedBookState) { dirty.value = false; break; }
        pendingBookSnapshot = snapshot;
        const result = await contentOperations.start({ operation: "patch_book", path: `/api/v1/works/${targetID}/book`, method: "PATCH", workId: targetID, expectedUpdatedAt: bookVersion.value || undefined }, { ...JSON.parse(snapshot), expectedUpdatedAt: bookVersion.value || undefined });
        if (!result) { if (contentNeedsCheck.value) saveUnconfirmed.value = true; throw new Error(contentError.value || "故事保存未确认，请查询原请求。"); }
        if (disposed || targetID !== workId.value) return;
        savedBookState = snapshot;
        pendingBookSnapshot = null;
        if (result?.updatedAt) bookVersion.value = result.updatedAt;
        lastSavedAt.value = result?.updatedAt || new Date().toISOString();
        dirty.value = JSON.stringify(currentBookPatch()) !== snapshot;
      }
    })().catch((error) => {
      if (!disposed && targetID === workId.value) {
        dirty.value = true;
        saveError.value = formatApiError(error);
        if (contentNeedsCheck.value || contentOperations.failedStatus.value === 409 || error instanceof ApiError && (error.commitUnconfirmed || error.status === 409)) {
          saveUnconfirmed.value = true;
          checkedServerBook.value = null;
          if (autosaveTimer) window.clearTimeout(autosaveTimer);
        }
      }
      throw error;
    }).finally(() => {
      saving.value = false;
      saveFlight = null;
    });
  }
  await saveFlight;
  if (!silent && !disposed) toast.success("创作进度已保存");
}

async function saveManually() {
  try {
    await saveBook();
  } catch { /* saveError 保留在页面，用户可以重试。 */ }
}

async function checkUnconfirmedSave() {
  if (checkingSave.value || !workId.value) return;
  if (contentPending.value) { await inspectContentOperation(); return; }
  const targetID = workId.value;
  const version = loadVersion;
  checkingSave.value = true;
  try {
    const result = await api.get<WorkDetail>(`/api/v1/works/${targetID}`);
    if (disposed || targetID !== workId.value || version !== loadVersion) return;
    if (!result.book) throw new Error("服务器未返回故事设定");
    checkedServerBook.value = result.book;
  } catch (error) { if (!disposed && targetID === workId.value && version === loadVersion) saveError.value = formatApiError(error); }
  finally { if (!disposed && targetID === workId.value && version === loadVersion) checkingSave.value = false; }
}

async function resubmitCheckedSave() {
  if (!checkedServerBook.value || saving.value || contentOperations.blocked.value) return;
  bookVersion.value = checkedServerBook.value.updatedAt || bookVersion.value;
  saveUnconfirmed.value = false;
  checkedServerBook.value = null;
  await saveManually();
}

function scheduleAutosave() {
  if (!autoSaveReady.value || loading.value || !workId.value) return;
  dirty.value = JSON.stringify(currentBookPatch()) !== savedBookState;
  if (autosaveTimer) window.clearTimeout(autosaveTimer);
  if (dirty.value && !generating.value && !saveUnconfirmed.value && !contentOperations.blocked.value) autosaveTimer = window.setTimeout(() => void autoSaveBook(), 1200);
}

async function autoSaveBook() {
  if (!autoSaveReady.value || disposed || saveUnconfirmed.value || contentOperations.blocked.value) return;
  try {
    await saveBook(true);
  } catch {
    dirty.value = true;
  }
}

function scheduleStoryEstimate() {
  if (!workId.value || !autoSaveReady.value) return;
  estimateVersion += 1;
  storyEstimate.value = null;
  estimateLoading.value = true;
  if (estimateTimer) window.clearTimeout(estimateTimer);
  estimateTimer = window.setTimeout(() => void refreshStoryEstimate(), 400);
}

async function refreshStoryEstimate() {
  if (!workId.value) return;
  const version = ++estimateVersion;
  estimateLoading.value = true;
  estimateError.value = "";
  try {
    const result = await api.post<JobEstimate>("/api/v1/jobs/estimate", {
      workId: workId.value,
      capability: "story",
      prompt: params.theme,
      parameters: {
        genre: params.genre,
        ageRange: params.ageRange,
        wordTarget: params.wordTarget,
        deepThink: params.deepThink,
        webSearch: params.webSearch,
        personification: params.personification,
      },
    });
    if (!disposed && version === estimateVersion) storyEstimate.value = result;
  } catch (error) {
    if (!disposed && version === estimateVersion) {
      storyEstimate.value = null;
      estimateError.value = formatApiError(error);
    }
  } finally {
    if (!disposed && version === estimateVersion) estimateLoading.value = false;
  }
}

async function changeStep(nextStep: number) {
  if (recoveringBookInput.value && !inputLocked.value) {
    if (nextStep === 4) return;
    step.value = Math.max(1, Math.min(3, nextStep));
    await nextTick(); stepHeading.value?.focus(); return;
  }
  if (editingLocked.value || !workId.value) return;
  const previousStep = step.value;
  navigating.value = true;
  try {
    if (nextStep !== 4) step.value = Math.max(1, Math.min(3, nextStep));
    await saveBook(true);
    if (nextStep === 4) {
      await router.push(`/editor/${workId.value}`);
    } else {
      await nextTick();
      stepHeading.value?.focus();
      stepHeading.value?.scrollIntoView({ block: "start" });
    }
  } catch {
    step.value = previousStep;
    await nextTick();
    if (!contentNeedsCheck.value) saveAlert.value?.focus();
  } finally {
    navigating.value = false;
  }
}

async function prepareGeneration(capability: GenerationRequest["capability"], character?: Character) {
  if (editingLocked.value || !workId.value) return;
  actionError.value = "";
  if (capability === "story" && !params.theme.trim()) {
    actionError.value = "请先填写故事主题，也可以导入或自己撰写故事。";
    storyInput.value?.focus();
    return;
  }
  if (capability === "storyboard" && !storyDraft.value.trim()) {
    actionError.value = "先完成故事正文，再生成分镜。你也可以手动添加镜头。";
    return;
  }
  generationRequest.value = { capability, character };
  await estimateGeneration();
}

async function estimateGeneration() {
  const request = generationRequest.value;
  if (!request) return;
  const version = ++generationEstimateVersion;
  generationEstimateLoading.value = true;
  generationEstimateError.value = "";
  generationEstimate.value = null;
  try {
    const result = await api.post<JobEstimate>("/api/v1/jobs/estimate", {
      workId: workId.value,
      capability: request.capability,
      prompt: request.capability === "story" ? params.theme : request.capability === "storyboard" ? storyDraft.value.slice(0, 160) : `${request.character?.name}。${request.character?.appearance}。${request.character?.prompt}`,
      parameters: request.capability === "story" ? { deepThink: params.deepThink, webSearch: params.webSearch, personification: params.personification } : { characterId: request.character?.id, style: request.character?.style || work.value?.style },
    });
    if (!disposed && version === generationEstimateVersion) generationEstimate.value = result;
  } catch (error) {
    if (!disposed && version === generationEstimateVersion) generationEstimateError.value = formatApiError(error);
  } finally {
    if (!disposed && version === generationEstimateVersion) generationEstimateLoading.value = false;
  }
}

function closeGeneration() {
  generationEstimateVersion += 1;
  generationRequest.value = null;
}

async function confirmGeneration() {
  const request = generationRequest.value;
  if (!request || !generationEstimate.value?.canRun || generationEstimateLoading.value || generating.value || contentOperations.blocked.value || saveUnconfirmed.value) return;
  closeGeneration();
  if (request.capability === "story") await generateStory();
  else if (request.capability === "storyboard") await generateStoryboard();
  else if (request.character) await generateCharacter(request.character);
}

async function generateStory() {
  if (generating.value || !workId.value) return;
  const targetID = workId.value;
  if (!params.theme.trim()) {
    toast.info("先给故事一个主题吧");
    return;
  }
  actionError.value = "";
  generating.value = true;
  generateStage.value = "正在生成故事…";
  try {
    await saveBook(true);
    if (disposed || targetID !== workId.value) return;
    const job = await api.post<Job>(`/api/v1/works/${targetID}/story/generate`, {
      prompt: params.theme,
      deepThink: params.deepThink,
      webSearch: params.webSearch,
      personification: params.personification,
    });
    if (disposed || targetID !== workId.value) return;
    activeJob.value = job;
    activeWatcher?.cancel();
    activeWatcher = watchJob(job.id, (progress) => {
      activeJob.value = progress;
    });
    await activeWatcher.promise;
    if (disposed || targetID !== workId.value) return;
    await load();
    if (!loadError.value) toast.success("故事已经写好了，可以读一遍再调整。");
  } catch (error) {
    if (!disposed && targetID === workId.value) actionError.value = formatApiError(error);
  } finally {
    generating.value = false;
    activeJob.value = null;
    activeWatcher = null;
  }
}

async function generateStoryboard() {
  if (generating.value || !workId.value) return;
  const targetID = workId.value;
  actionError.value = "";
  generating.value = true;
  generateStage.value = "正在生成分镜…";
  try {
    await saveBook(true);
    if (disposed || targetID !== workId.value) return;
    const job = await api.post<Job>(`/api/v1/works/${targetID}/storyboard/generate`, {
      prompt: storyDraft.value.slice(0, 160),
    });
    if (disposed || targetID !== workId.value) return;
    activeJob.value = job;
    activeWatcher?.cancel();
    activeWatcher = watchJob(job.id, (progress) => {
      activeJob.value = progress;
    });
    await activeWatcher.promise;
    if (disposed || targetID !== workId.value) return;
    await load();
    if (!loadError.value) toast.success("智能分镜已生成");
  } catch (error) {
    if (!disposed && targetID === workId.value) actionError.value = formatApiError(error);
  } finally {
    generating.value = false;
    activeJob.value = null;
    activeWatcher = null;
  }
}

function openAddCharacter() {
  if (editingLocked.value) return;
  characterError.value = "";
  editingCharacterIndex.value = -1;
  Object.assign(characterDraft, {
    name: "",
    category: "主角",
    role: "",
    age: "",
    gender: "",
    appearance: "",
    style: work.value?.style || "柔光水彩",
    prompt: "",
    refImageUrl: "",
  });
  characterModalOpen.value = true;
}

function openEditCharacter(character: Character, index: number) {
  if (inputLocked.value) return;
  characterError.value = "";
  editingCharacterIndex.value = index;
  Object.assign(characterDraft, {
    name: character.name,
    category: character.category,
    role: character.role,
    age: character.age,
    gender: character.gender,
    appearance: character.appearance,
    style: character.style,
    prompt: character.prompt,
    refImageUrl: character.refImageUrl || "",
  });
  characterModalOpen.value = true;
}

async function saveCharacter() {
  if (recoveryEditing.value && contentTargetMatches.value && contentPending.value?.operation === "add_character") { await retryContentOperation(); return; }
  if (recoveringBookInput.value && !inputLocked.value && editingCharacterIndex.value >= 0) {
    if (!characterDraft.name.trim()) { characterError.value = "请填写角色名称。"; return; }
    characters.value[editingCharacterIndex.value] = { ...characters.value[editingCharacterIndex.value], ...characterDraft };
    characterModalOpen.value = false; return;
  }
  if (characterSaving.value || generating.value || contentOperations.blocked.value) return;
  characterError.value = "";
  if (!characterDraft.name.trim()) {
    characterError.value = "请填写角色名称。";
    return;
  }
  characterSaving.value = true;
  try {
    if (editingCharacterIndex.value < 0) {
      await saveBook(true);
      const targetID = workId.value;
      const result = await contentOperations.start({ operation: "add_character", method: "POST", path: `/api/v1/works/${targetID}/characters`, workId: targetID, expectedUpdatedAt: bookVersion.value || undefined }, { ...characterDraft, expectedUpdatedAt: bookVersion.value || undefined });
      if (!result) throw new Error(contentError.value || "角色创建结果未确认，请查询原请求。");
      await saveBook(true);
      toast.success("角色已加入故事");
    } else {
      const current = characters.value[editingCharacterIndex.value];
      characters.value[editingCharacterIndex.value] = { ...current, ...characterDraft };
      await saveBook(true);
      toast.success("角色设定已更新");
    }
    characterModalOpen.value = false;
  } catch (error) {
    characterError.value = formatApiError(error);
  } finally {
    characterSaving.value = false;
  }
}

async function generateCharacter(character: Character) {
  if (generating.value) return;
  const targetID = workId.value;
  actionError.value = "";
  generating.value = true;
  generateStage.value = `正在生成「${character.name}」的形象…`;
  try {
    await saveBook(true);
    if (disposed || targetID !== workId.value) return;
    const job = await api.post<Job>(`/api/v1/works/${targetID}/characters/generate`, {
      characterId: character.id,
      prompt: `${character.name}。${character.appearance}。${character.prompt}`,
      style: character.style || work.value?.style,
    });
    if (disposed || targetID !== workId.value) return;
    activeJob.value = job;
    activeWatcher = watchJob(job.id, (progress) => {
      activeJob.value = progress;
    });
    await activeWatcher.promise;
    if (disposed || targetID !== workId.value) return;
    await load();
    if (!loadError.value) toast.success("角色形象已生成");
  } catch (error) {
    if (!disposed && targetID === workId.value) actionError.value = formatApiError(error);
  } finally {
    generating.value = false;
    activeJob.value = null;
    activeWatcher = null;
  }
}

async function importStory(event: Event) {
  const input = event.target as HTMLInputElement;
  const file = input.files?.[0];
  if (!file || editingLocked.value) return;
  actionError.value = "";
  if (!/\.(txt|md)$/i.test(file.name)) {
    actionError.value = "请选择 TXT 或 Markdown 文件。Word、PDF 和图片解析尚未接入。";
    input.value = "";
    return;
  }
  if (file.size > 2 * 1024 * 1024) {
    actionError.value = "文件超过 2 MB，请缩小内容后导入。";
    input.value = "";
    return;
  }
  if (storyDraft.value.trim() && !window.confirm("导入将替换当前故事正文，确认继续？")) { input.value = ""; return; }
  importing.value = true;
  try {
    const text = await file.text();
    if (!text.trim()) throw new Error("文件没有可导入的文字，请检查内容。");
    storyDraft.value = text;
    writingManually.value = true;
    await saveBook(true);
    toast.success("故事已导入并保存，可以继续编辑");
  } catch (error) {
    actionError.value = formatApiError(error);
  } finally {
    importing.value = false;
    input.value = "";
  }
}

async function saveAndExit() {
  if (editingLocked.value) return;
  navigating.value = true;
  try {
    await saveBook(true);
    toast.success("已保存创作进度");
    await router.push("/works");
  } catch { /* saveError 在原页保留，避免未保存就跳转。 */ }
  finally { navigating.value = false; }
}

function useExample(example: string) {
  if (!workId.value) {
    startForm.theme = example;
    themeError.value = "";
    themeInput.value?.focus();
    return;
  }
  params.theme = example;
  if (storyExamples.value) storyExamples.value.open = false;
  storyInput.value?.focus();
}

async function writeStory() {
  writingManually.value = true;
  await nextTick();
  storyEditor.value?.focus();
}

async function focusShot(index: number) {
  await nextTick();
  const title = storyboardList.value?.querySelectorAll<HTMLInputElement>(".inline-title-input")[index];
  title?.focus({ preventScroll: true });
  title?.scrollIntoView({ block: "start" });
}

function addShot() {
  if (editingLocked.value) return;
  const index = shots.value.length + 1;
  shots.value.push({
    id: `sht_local_${createRequestKey()}`,
    index,
    act: "承",
    title: `分镜 ${String(index).padStart(2, "0")}`,
    description: "",
    narration: "",
    visual: "",
    status: "draft",
  });
  void focusShot(index - 1);
}

async function removeCharacter(index: number) {
  if (inputLocked.value) return;
  if (!window.confirm("从这本书中移除这个角色？")) return;
  characters.value.splice(index, 1);
  if (recoveringBookInput.value) return;
  try { await saveBook(true); } catch { /* 页面保留保存错误和可重试的当前编辑。 */ }
}

function moveShot(index: number, direction: number) {
  if (inputLocked.value) return;
  const next = index + direction;
  if (next < 0 || next >= shots.value.length) return;
  [shots.value[index], shots.value[next]] = [shots.value[next], shots.value[index]];
  shots.value.forEach((shot, position) => { shot.index = position + 1; });
  void focusShot(next);
}

function removeShot(index: number) {
  if (inputLocked.value || !window.confirm(`移除第 ${index + 1} 个镜头？已创建的画布页面会保留。`)) return;
  shots.value.splice(index, 1);
  shots.value.forEach((shot, position) => { shot.index = position + 1; });
  if (shots.value.length) void focusShot(Math.min(index, shots.value.length - 1));
  else stepHeading.value?.focus();
}

function onBeforeUnload(event: BeforeUnloadEvent) {
  if (!dirty.value && !saving.value && !contentOperations.blocked.value) return;
  event.preventDefault();
  event.returnValue = "";
}

async function beforeNavigate() {
  if (locatingOriginalContent) return true;
  if (contentOperations.blocked.value) { actionError.value = "内容操作结果尚未确认，请先查询原请求。"; return false; }
  if (characterSaving.value || importing.value) {
    actionError.value = "正在保存角色或导入故事，请完成后再离开。";
    return false;
  }
  if (!dirty.value && !saving.value) return true;
  try { await saveBook(true); return true; }
  catch { return window.confirm("保存失败。留在本页可以重试；仍要离开并丢弃尚未保存的修改吗？"); }
}

watch([step, workId], () => { assistantExpanded.value = false; });
watch(jobBanner, (banner) => banner?.scrollIntoView({ block: "nearest" }), { flush: "post" });
watch([step, storyDraft, synopsisDraft, moralDraft, characters, shots, () => JSON.stringify(params)], scheduleAutosave, { deep: true, flush: "sync" });
watch(() => JSON.stringify(params), scheduleStoryEstimate);
watch(() => route.params.id, () => { pendingBookSnapshot = null; reenteredBookSnapshot = false; recoveryEditing.value = false; retryingContent.value = false; locatingOriginalContent = false; contentOperations.restore(); void load(); });
watch(() => [session.user?.id, session.generation], () => {
  contentOperations.restore(); pendingBookSnapshot = null; reenteredBookSnapshot = false; recoveryEditing.value = false; retryingContent.value = false; locatingOriginalContent = false; detail.value = null; storyDraft.value = ""; synopsisDraft.value = ""; moralDraft.value = ""; characters.value = []; shots.value = []; dirty.value = false; saveUnconfirmed.value = false; checkedServerBook.value = null; autoSaveReady.value = false;
  startForm.title = ""; startForm.theme = ""; characterModalOpen.value = false;
  Object.assign(characterDraft, { name: "", role: "", age: "", gender: "", appearance: "", style: "", prompt: "", refImageUrl: "" });
  if (session.user?.id) void load();
});
onBeforeRouteLeave(beforeNavigate);
onBeforeRouteUpdate(beforeNavigate);
onMounted(() => {
  window.addEventListener("beforeunload", onBeforeUnload);
  contentOperations.restore();
  void load();
});
onBeforeUnmount(() => {
  disposed = true;
  loadVersion += 1;
  estimateVersion += 1;
  generationEstimateVersion += 1;
  activeWatcher?.cancel();
  contentOperations.reset(); pendingBookSnapshot = null; reenteredBookSnapshot = false; recoveryEditing.value = false; retryingContent.value = false; locatingOriginalContent = false;
  startForm.title = ""; startForm.theme = ""; Object.assign(characterDraft, { name: "", role: "", age: "", gender: "", appearance: "", style: "", prompt: "", refImageUrl: "" });
  window.removeEventListener("beforeunload", onBeforeUnload);
  if (autosaveTimer) window.clearTimeout(autosaveTimer);
  if (estimateTimer) window.clearTimeout(estimateTimer);
});
</script>

<template>
  <section v-if="recoveryEditing && contentNeedsCheck" class="wizard-save-review" role="status">
    <strong>重新填写原输入</strong>
    <p>请填写当初提交的资料，再主动重试原请求。仍使用原操作标识和原版本；输入不同可能提示冲突，本页不会自动重新提交。</p>
    <p v-if="contentError">{{ contentError }}</p>
    <div class="heading-actions">
      <button class="secondary-button" :disabled="contentBusy" @click="inspectContentOperation">查询原内容操作</button>
      <button v-if="contentPending?.operation !== 'add_character'" class="primary-button" :disabled="contentBusy || !contentCanRetry" @click="retryContentOperation">{{ retryingContent ? "正在提交原请求…" : "使用重填内容重试原请求" }}</button>
      <button class="ghost-button" :disabled="contentBusy" @click="returnToContentRecovery">返回操作核对</button>
      <button v-if="contentOperations.canAbandon.value" class="ghost-button" :disabled="contentBusy" @click="abandonContentOperation">放弃本地恢复</button>
    </div>
  </section>
  <div v-if="!workId" class="wizard-start">
    <header class="wizard-start-copy">
      <h2>新建星页</h2>
      <ol class="start-steps" aria-label="创作流程">
        <li v-for="item in stepDefs" :key="item.index" :aria-current="item.index === 1 ? 'step' : undefined">
          <AppIcon v-if="item.index > 1" name="chevron-right" :size="14" />
          <AppIcon :name="item.icon" :size="18" />{{ item.label }}
        </li>
      </ol>
    </header>

    <form class="start-form-card" :aria-busy="creating || retryingContent" @submit.prevent="recoveryEditing ? retryContentOperation() : startCreate()">
      <fieldset class="start-layout" :disabled="creating || contentBusy || contentNeedsCheck && !recoveryEditing">
        <section class="start-inspiration" aria-labelledby="seed-heading">
          <div class="start-art" aria-hidden="true" />
          <div class="seed-intro">
            <div class="seed-heading">
              <h3 id="seed-heading">故事种子</h3>
              <button class="text-button" type="button" @click="exampleOffset = (exampleOffset + examplesPerGroup) % promptExamples.length">
                <AppIcon name="refresh" :size="16" />换一组
              </button>
            </div>
            <p>选一句填入故事主题，再加上自己的想法。</p>
          </div>
          <div class="example-prompt-row" aria-live="polite">
            <button
              v-for="example in visibleExamples"
              :key="example"
              type="button"
              :aria-pressed="startForm.theme === example"
              @click="useExample(example)"
            >
              <span>{{ example }}</span>
              <AppIcon :name="startForm.theme === example ? 'check' : 'chevron-right'" :size="17" />
            </button>
          </div>
        </section>

        <div class="start-settings">
          <label class="field start-theme">
            <span>
              故事主题 <small class="field-hint">必填</small>
              <small id="start-theme-count" class="field-hint start-character-count">{{ startForm.theme.length }} / 1500</small>
            </span>
            <textarea
              ref="themeInput"
              aria-label="故事主题"
              v-model="startForm.theme"
              rows="3"
              maxlength="1500"
              aria-required="true"
              :aria-invalid="Boolean(themeError)"
              :aria-describedby="themeError ? 'start-theme-error start-theme-count' : 'start-theme-count'"
              placeholder="谁是主角？想完成什么心愿？途中遇到了什么困难？"
              @input="themeError = ''"
            />
            <small v-if="themeError" id="start-theme-error" class="start-field-error" role="alert">{{ themeError }}</small>
          </label>
          <label class="field">
            <span>作品名称 <small class="field-hint">选填，可以之后修改</small></span>
            <input v-model="startForm.title" placeholder="给故事起一个名字" maxlength="40" />
          </label>
          <div class="start-form-grid">
            <label class="field">
              <span>故事类型</span>
              <select v-model="startForm.genre"><option v-for="genre in writingGenres" :key="genre">{{ genre }}</option></select>
            </label>
            <label class="field">
              <span>适合年龄</span>
              <select v-model="startForm.ageRange"><option v-for="age in ageRanges" :key="age">{{ age }}</option></select>
            </label>
            <label class="field">
              <span>故事语言</span>
              <select v-model="startForm.language"><option v-for="language in languages" :key="language.value" :value="language.value">{{ language.label }}</option></select>
            </label>
            <label class="field">
              <span>画面风格</span>
              <select v-model="startForm.style"><option v-for="style in artStyles" :key="style">{{ style }}</option></select>
            </label>
          </div>
          <div class="ratio-picker">
            <span>画面比例</span>
            <div role="group" aria-label="画面比例">
              <button
                v-for="ratio in ratios"
                :key="ratio.value"
                type="button"
                :aria-pressed="startForm.ratio === ratio.value"
                :class="{ active: startForm.ratio === ratio.value }"
                @click="startForm.ratio = ratio.value"
              >
                <i :class="`ratio-${ratio.value.replace(':', '-')}`" aria-hidden="true" />
                <strong>{{ ratio.label }}</strong>
                <small>{{ ratio.hint }}</small>
              </button>
            </div>
          </div>
          <p v-if="createError" class="form-error" role="alert">{{ createError }}{{ contentNeedsCheck ? "，请先查询原创建结果。" : "，可保留当前输入后重试。" }}</p>
          <div class="start-submit">
            <p class="start-cost"><AppIcon name="shield" :size="16" />创建免费，生成前确认积分</p>
            <button class="start-button primary-button" type="submit" :disabled="recoveryEditing && !contentCanRetry">
              {{ retryingContent ? "正在提交原请求…" : recoveryEditing ? "使用重填内容重试原请求" : creating ? "正在创建…" : "创建星页，进入故事创作" }}
              <AppIcon :name="creating || retryingContent ? 'refresh' : 'chevron-right'" :class="{ spin: creating || retryingContent }" :size="18" />
            </button>
          </div>
        </div>
      </fieldset>
    </form>
  </div>

  <div v-else-if="loading" class="wizard-loading" role="status" aria-label="正在加载创作进度" aria-busy="true">
    <div class="skeleton wizard-loading-head" />
    <div class="wizard-loading-grid"><div class="skeleton" /><div class="skeleton" /></div>
    <span>正在加载创作进度…</span>
  </div>

  <div v-else-if="loadError" class="page-load-error" role="alert">
    <AppIcon name="book" :size="28" />
    <strong>创作进度暂时无法加载</strong>
    <p>{{ loadError }}</p>
    <div class="heading-actions">
      <button class="secondary-button" @click="load">重新加载</button>
      <RouterLink class="ghost-button" to="/works">返回我的作品</RouterLink>
    </div>
  </div>

  <div v-else-if="work" class="wizard-shell">
    <header class="wizard-topbar">
      <button class="wizard-back ghost-button" :disabled="editingLocked" @click="saveAndExit"><AppIcon name="chevron-left" :size="18" />我的作品</button>
      <div class="wizard-title-block">
        <h2 :title="work.title">{{ work.title }}</h2>
        <span role="status" :class="{ 'save-state-error': saveError }">{{ saveLabel }}</span>
      </div>
      <div class="wizard-top-actions">
        <span class="balance-note"><span class="points-gem" aria-hidden="true">✦</span>{{ session.formattedBalance }} 积分</span>
        <button class="secondary-button" :disabled="saving || editingLocked" @click="saveManually"><AppIcon name="save" :size="16" />保存</button>
        <button class="primary-button" :disabled="editingLocked" @click="saveAndExit">保存并退出</button>
      </div>
    </header>

    <nav class="wizard-progress" aria-label="创作步骤">
      <button
        v-for="item in stepDefs"
        :key="item.index"
        :class="{ active: step === item.index }"
        :aria-current="step === item.index ? 'step' : undefined"
        :aria-label="`第 ${item.index} 步，${item.label}，${item.hint} ${item.summary}`"
        :disabled="recoveringBookInput ? inputLocked || item.index === 4 : editingLocked"
        @click="changeStep(item.index)"
      >
        <span class="step-node">{{ item.index }}</span>
        <span><strong>{{ item.label }}</strong><small>{{ item.summary || item.hint }}</small></span>
      </button>
    </nav>

    <div v-if="saveError" ref="saveAlert" class="wizard-error-banner" role="alert" tabindex="-1">
      <div>
        <strong>{{ saveUnconfirmed ? "保存结果待核对" : "修改尚未保存" }}</strong>
        <p>{{ saveError }}</p>
        <p v-if="saveUnconfirmed">已停止自动重试，本页输入仍然保留。</p>
      </div>
      <button v-if="saveUnconfirmed" class="secondary-button" :disabled="checkingSave" @click="checkUnconfirmedSave">{{ checkingSave ? "查询中…" : "查询服务器内容" }}</button>
      <button v-else class="secondary-button" :disabled="saving || editingLocked" @click="saveManually">重试保存</button>
    </div>
    <div v-if="checkedServerBook" class="wizard-save-review">
      <strong>服务器当前故事</strong>
      <p>主题：{{ checkedServerBook.theme || "未填写" }}</p>
      <pre tabindex="0">{{ checkedServerBook.story || "暂无正文" }}</pre>
      <p>角色 {{ checkedServerBook.characters?.length || 0 }} 个 · 分镜 {{ checkedServerBook.shots?.length || 0 }} 个。已查询原请求及当前版本，本页修改仍保留。再次保存需要明确点击。</p>
      <button class="secondary-button" :disabled="saving || contentNeedsCheck" @click="resubmitCheckedSave">使用本页内容再次保存</button>
    </div>
    <div v-if="actionError" class="wizard-error-banner" role="alert">
      <div><strong>操作未完成</strong><p>{{ actionError }}</p></div>
      <button class="icon-button" aria-label="收起操作提示" @click="actionError = ''"><AppIcon name="close" :size="18" /></button>
    </div>

    <div v-if="generating" ref="jobBanner" class="wizard-job-banner" role="status">
      <span class="job-orbit"><AppIcon name="sparkles" :size="18" /></span>
      <div>
        <strong>{{ activeJob?.stage || generateStage }}</strong>
        <span>生成期间暂时锁定编辑，避免覆盖你的修改。</span>
        <small v-if="activeJob">任务 {{ activeJob.id }}</small>
      </div>
      <div v-if="activeJob" class="job-progress-track" role="progressbar" :aria-valuenow="activeJob.progress" aria-valuemin="0" aria-valuemax="100" aria-label="生成进度">
        <i :style="{ width: `${activeJob.progress}%` }" />
      </div>
      <b>{{ activeJob ? `${activeJob.progress}%` : "提交中" }}</b>
      <RouterLink class="text-button" to="/jobs">任务中心</RouterLink>
    </div>

    <fieldset class="wizard-body" :disabled="inputLocked" aria-labelledby="wizard-heading">
      <div class="wizard-panel-head">
        <div>
          <h3 id="wizard-heading" ref="stepHeading" tabindex="-1">
            {{ step === 1 ? "故事创作" : step === 2 ? "认识故事里的角色" : "安排每一次翻页" }}
          </h3>
          <p v-if="step === 1">用主题生成初稿，或导入、自己撰写故事。</p>
          <p v-else-if="step === 2 && characters.length" class="character-summary">{{ characters.length }} 个角色 · 服装、发型和随身物件可以帮助保持形象一致。</p>
          <p v-else-if="step === 3 && shots.length">{{ shots.length }} 个镜头 · 调整顺序、旁白和画面描述，再进入编辑器排版。</p>
        </div>
        <div v-if="step === 1" class="story-import">
          <button class="secondary-button" :disabled="editingLocked" @click="importInput?.click()">
            <AppIcon name="upload" :size="16" />{{ importing ? "正在导入…" : "导入故事" }}
          </button>
          <small>TXT / Markdown · 最大 2 MB</small>
          <input ref="importInput" type="file" hidden accept=".txt,.md,text/plain,text/markdown" @change="importStory" />
        </div>
        <button v-else-if="step === 2 && characters.length" class="secondary-button" :disabled="editingLocked" @click="openAddCharacter">
          <AppIcon name="plus" :size="17" />添加角色
        </button>
        <button v-else-if="step === 3 && shots.length" class="secondary-button" :disabled="editingLocked" @click="prepareGeneration('storyboard')">
          <AppIcon name="sparkles" :size="17" />重新智能分镜
        </button>
      </div>

      <aside class="wizard-assistant">
        <div class="assistant-head">
          <AppIcon :name="step === 1 ? 'settings' : step === 2 ? 'book' : 'layers'" :size="18" />
          <h4>{{ step === 1 ? "故事设定" : step === 3 && shots.length ? "分镜目录" : "故事大纲" }}</h4>
          <span v-if="!assistantExpanded" class="assistant-summary">
            {{ step === 1 ? `${params.genre} · ${params.wordTarget} 字` : work.style }}
          </span>
          <button class="text-button assistant-toggle" :aria-expanded="assistantExpanded" aria-controls="wizard-settings" @click="assistantExpanded = !assistantExpanded">
            {{ assistantExpanded ? "收起" : "展开" }}
            <AppIcon :name="assistantExpanded ? 'chevron-up' : 'chevron-down'" :size="16" />
          </button>
        </div>
        <div id="wizard-settings" class="assistant-content" :class="{ expanded: assistantExpanded }">
          <div v-if="step === 1" class="assistant-section">
            <div class="assistant-two">
              <label class="field">
                <span>故事类型</span>
                <select v-model="params.genre">
                  <option v-if="params.genre && !writingGenres.includes(params.genre)">{{ params.genre }}</option>
                  <option v-for="genre in writingGenres" :key="genre">{{ genre }}</option>
                </select>
              </label>
              <label class="field">
                <span>受众年龄</span>
                <select v-model="params.ageRange">
                  <option v-if="params.ageRange && !ageRanges.includes(params.ageRange)">{{ params.ageRange }}</option>
                  <option v-for="age in ageRanges" :key="age">{{ age }}</option>
                </select>
              </label>
              <label class="field">
                <span>故事语言</span>
                <select v-model="params.language">
                  <option v-if="params.language && !languages.some(language => language.value === params.language)">{{ params.language }}</option>
                  <option v-for="language in languages" :key="language.value" :value="language.value">{{ language.label }}</option>
                </select>
              </label>
              <label class="field">
                <span>叙事人称</span>
                <select v-model="params.perspective">
                  <option v-if="params.perspective && !['第三人称','第一人称'].includes(params.perspective)">{{ params.perspective }}</option>
                  <option>第三人称</option>
                  <option>第一人称</option>
                </select>
              </label>
            </div>
            <label class="field word-target">
              <span>目标字数 <b>{{ params.wordTarget }} 字</b></span>
              <input v-model.number="params.wordTarget" type="range" min="200" max="2000" step="100" />
            </label>
            <div class="toggle-list">
              <label><span><strong>深度思考</strong><small>让故事结构更完整</small></span><input v-model="params.deepThink" type="checkbox" /><i aria-hidden="true" /></label>
              <label><span><strong>联网搜索</strong><small>补充真实背景知识</small></span><input v-model="params.webSearch" type="checkbox" /><i aria-hidden="true" /></label>
              <label><span><strong>拟人化</strong><small>让万物拥有性格</small></span><input v-model="params.personification" type="checkbox" /><i aria-hidden="true" /></label>
            </div>
          </div>
          <ol v-if="step === 3 && shots.length" class="shot-directory" aria-label="跳转到镜头">
            <li v-for="(shot, index) in shots" :key="shot.id">
              <button :title="shot.title" @click="focusShot(index)">
                <span>{{ index + 1 }}</span><span>{{ shot.title || "未命名镜头" }}</span>
              </button>
            </li>
          </ol>
          <div v-if="step !== 1" class="outline-reference">
            <h5 v-if="step === 3 && shots.length">故事大纲</h5>
            <p tabindex="0">{{ synopsisDraft || params.theme || "回到故事步骤，写下故事梗概。" }}</p>
            <template v-if="moralDraft">
              <h5>想留下的余味</h5>
              <p tabindex="0">{{ moralDraft }}</p>
            </template>
          </div>
          <dl class="art-reference">
            <div><dt>画面风格</dt><dd>{{ work.style || "未设定" }}</dd></div>
            <div><dt>画面比例</dt><dd>{{ work.ratio || "未设定" }}</dd></div>
          </dl>
          <button v-if="step < 3" class="ghost-button editor-shortcut" :disabled="editingLocked" @click="changeStep(4)">
            保存并进入编辑器 <AppIcon name="external" :size="16" />
          </button>
        </div>
      </aside>

      <div class="wizard-canvas">
        <section v-if="step === 1" class="wizard-panel story-step">
          <div class="story-prompt-card">
            <div class="story-theme-head">
              <label class="story-theme-label" for="story-theme">故事主题</label>
              <span id="story-theme-length">{{ params.theme.length }} / 1500</span>
            </div>
            <textarea id="story-theme" ref="storyInput" v-model="params.theme" rows="3" maxlength="1500" aria-describedby="story-theme-length" placeholder="写下故事的主题、角色或一个你想看见的画面……" />
            <details ref="storyExamples" class="story-seeds">
              <summary>故事种子 <AppIcon name="chevron-down" :size="16" /></summary>
              <div class="prompt-examples">
                <button v-for="example in promptExamples" :key="example" @click="useExample(example)">{{ example }}</button>
              </div>
            </details>
            <div class="story-prompt-foot">
              <div class="assistant-cost" role="status">
                <span>生成故事预计消耗</span>
                <strong>{{ estimateLoading ? "计算中…" : storyEstimate ? `${storyEstimate.cost} 积分` : "暂不可用" }}</strong>
              </div>
              <button class="prompt-generate primary-button" :disabled="editingLocked" @click="prepareGeneration('story')">
                <AppIcon name="sparkles" :size="17" />{{ storyDraft ? "重新生成故事" : "AI 生成故事" }}
              </button>
            </div>
            <div v-if="estimateError" class="estimate-error" role="alert">
              <span>{{ estimateError }}</span>
              <button class="text-button" @click="refreshStoryEstimate">重新预估</button>
            </div>
            <p v-if="storyEstimate && !storyEstimate.canRun" class="estimate-error" role="alert">{{ storyEstimate.blockedReason || "积分不足，请前往积分页查看。" }}</p>
          </div>

          <div v-if="storyDraft || writingManually" class="story-draft-card">
            <div class="story-draft-head">
              <div><strong>故事正文</strong><span>{{ wordCount }} 字</span></div>
              <div class="story-draft-actions">
                <button class="ghost-button" :disabled="editingLocked" @click="prepareGeneration('story')"><AppIcon name="refresh" :size="15" />再写一版</button>
                <button class="ghost-button" :disabled="saving || editingLocked" @click="saveManually"><AppIcon name="save" :size="15" />保存</button>
              </div>
            </div>
            <textarea ref="storyEditor" v-model="storyDraft" class="story-editor" rows="10" aria-label="故事正文" placeholder="从第一句话开始写，修改会自动保存。" @input="writingManually = true" />
          </div>
          <div v-else class="story-empty-placeholder">
            <div><strong>故事正文</strong><p>可以从空白正文开始，也可以先写大纲。</p></div>
            <button class="secondary-button" @click="writeStory"><AppIcon name="edit" :size="16" />自己写故事</button>
          </div>

          <section class="story-outline">
            <h4>故事大纲</h4>
            <div class="story-summary-grid">
              <label class="field"><span>故事梗概</span><textarea v-model="synopsisDraft" rows="4" maxlength="3000" placeholder="主角遇到了什么？故事如何转折，又怎样结束？" /></label>
              <label class="field"><span>想留下的余味</span><textarea v-model="moralDraft" rows="4" maxlength="1000" placeholder="读完以后，希望孩子带走什么？" /></label>
            </div>
          </section>
        </section>

        <section v-else-if="step === 2" class="wizard-panel characters-step">
          <div v-if="characters.length" class="character-grid">
            <article v-for="(character, index) in characters" :key="character.id" class="character-card">
              <div v-media-background="character.imageUrl" class="character-art" role="img" :aria-label="`${character.name}的角色形象`">
                <span v-if="!character.imageUrl" class="character-initial">{{ character.name.slice(0, 1) }}</span>
                <span v-else class="character-media-error">形象暂时无法加载</span>
              </div>
              <div class="character-copy">
                <div class="character-name-row">
                  <h4>{{ character.name }}</h4>
                  <span v-if="character.category" class="badge">{{ character.category }}</span>
                  <button class="icon-button mini" :aria-label="`编辑角色：${character.name}`" @click="openEditCharacter(character, index)"><AppIcon name="edit" :size="16" /></button>
                </div>
                <p>{{ character.role || character.appearance || "还没有写下角色描述" }}</p>
                <div class="character-traits">
                  <span>{{ character.age || "年龄未定" }}</span>
                  <span>{{ character.gender || "性别未定" }}</span>
                  <span v-if="character.style || work.style">{{ character.style || work.style }}</span>
                </div>
                <div class="character-actions">
                  <button class="character-generate secondary-button" :disabled="editingLocked" @click="prepareGeneration('character', character)">
                    <AppIcon name="wand" :size="16" />{{ character.imageUrl ? "重新生成形象" : "生成形象" }}
                  </button>
                  <button class="remove-character ghost-button" @click="removeCharacter(index)">移除角色</button>
                </div>
              </div>
            </article>
          </div>
          <div v-else class="empty-state">
            <strong>从主角开始</strong>
            <p>写下名字、外貌和随身物件。AI 生成故事时也会自动提取角色。</p>
            <button class="primary-button" :disabled="editingLocked" @click="openAddCharacter">添加第一个角色</button>
          </div>
        </section>

        <section v-else-if="step === 3" class="wizard-panel storyboard-step">
          <div v-if="shots.length" ref="storyboardList" class="storyboard-list">
            <article v-for="(shot, index) in shots" :key="shot.id" class="storyboard-card">
              <div class="storyboard-title-row">
                <div class="storyboard-index">
                  <span>第 {{ index + 1 }} 镜</span>
                  <select v-model="shot.act" :aria-label="`第 ${index + 1} 镜的叙事阶段`">
                    <option v-if="!shot.act" value="" disabled>阶段</option>
                    <option v-if="shot.act && !shotActs.includes(shot.act)">{{ shot.act }}</option>
                    <option v-for="act in shotActs" :key="act">{{ act }}</option>
                  </select>
                </div>
                <input v-model="shot.title" class="inline-title-input" :aria-label="`第 ${index + 1} 镜标题`" maxlength="80" placeholder="镜头标题" />
                <span class="badge" :class="shotStatuses[shot.status]?.badge || 'draft'">{{ shotStatuses[shot.status]?.label || "待编辑" }}</span>
              </div>
              <div class="storyboard-content">
                <label class="field"><span>画面描述</span><textarea v-model="shot.description" rows="3" placeholder="这一页发生了什么？" /></label>
                <label class="field"><span>旁白</span><textarea v-model="shot.narration" rows="3" placeholder="这一页要读出的话……" /></label>
                <label class="field shot-visual"><span>视觉提示</span><input v-model="shot.visual" placeholder="镜头、构图、光线和角色动作" /></label>
              </div>
              <div class="shot-actions">
                <button class="ghost-button" :disabled="index === 0" @click="moveShot(index, -1)"><AppIcon name="chevron-up" :size="16" />上移</button>
                <button class="ghost-button" :disabled="index === shots.length - 1" @click="moveShot(index, 1)"><AppIcon name="chevron-down" :size="16" />下移</button>
                <button class="ghost-button remove-shot" @click="removeShot(index)"><AppIcon name="trash" :size="15" />移除镜头</button>
              </div>
            </article>
            <button class="add-shot-button" :disabled="editingLocked" @click="addShot"><AppIcon name="plus" :size="17" />添加一个镜头</button>
          </div>
          <div v-else class="empty-state">
            <strong>从第一个镜头开始</strong>
            <p>{{ storyDraft.trim() ? "根据故事生成分镜，或手动添加场景。" : "先写下故事正文再生成分镜，或直接手动添加镜头。" }}</p>
            <div class="heading-actions">
              <button v-if="storyDraft.trim()" class="primary-button" :disabled="editingLocked" @click="prepareGeneration('storyboard')">生成分镜</button>
              <button v-else class="primary-button" @click="changeStep(1)">返回故事</button>
              <button class="secondary-button" :disabled="editingLocked" @click="addShot">手动添加镜头</button>
            </div>
          </div>
        </section>
      </div>

      <footer class="wizard-foot-actions">
        <button v-if="step > 1" class="ghost-button" @click="changeStep(step - 1)">
          <AppIcon name="chevron-left" :size="16" />{{ step === 2 ? "返回故事" : "返回角色" }}
        </button>
        <span v-else-if="!saveError">第 1 步 / 共 4 步</span>
        <button v-if="saveError" class="text-button save-issue" @click="saveAlert?.focus()">{{ saveUnconfirmed ? "核对保存结果" : "查看保存错误" }}</button>
        <button class="primary-button" :disabled="step >= 3 && editingLocked" @click="changeStep(Math.min(4, step + 1))">
          {{ step === 1 ? "下一步：角色" : step === 2 ? "下一步：分镜" : "进入场景编辑器" }}
          <AppIcon name="chevron-right" :size="16" />
        </button>
      </footer>
    </fieldset>
  </div>

  <AppModal :open="Boolean(generationRequest)" :title="generationTitle" width="520px" @close="closeGeneration">
    <div class="generation-review">
      <p v-if="generationRequest?.capability === 'story'">{{ hasStoryContent ? "这次生成将替换故事正文、梗概和寓意，并重新提取角色和分镜。请确认是否覆盖当前内容。" : "将根据故事主题与设定生成正文、大纲、角色和分镜。" }}</p>
      <p v-else-if="generationRequest?.capability === 'storyboard'">{{ shots.length ? "这次生成会替换当前分镜列表，已创建的画布页面会保留。" : "将根据已保存的故事生成场景描述与旁白。" }}</p>
      <p v-else>{{ generationRequest?.character?.imageUrl ? "这次生成会替换角色的当前形象。" : "将根据角色外观与提示词生成形象。" }}</p>
      <div v-if="generationEstimateLoading" class="generation-estimate" role="status">正在计算积分…</div>
      <div v-else-if="generationEstimateError" class="generation-estimate-error" role="alert"><p>{{ generationEstimateError }}</p><button class="secondary-button" @click="estimateGeneration">重新预估</button></div>
      <dl v-else-if="generationEstimate" class="generation-estimate"><div><dt>预计消耗</dt><dd>{{ generationEstimate.cost }} <small>积分</small></dd></div><div><dt>可用余额</dt><dd>{{ generationEstimate.balance }} <small>积分</small></dd></div></dl>
      <p v-if="generationEstimate && !generationEstimate.canRun" class="form-error" role="alert">{{ generationEstimate.blockedReason || "当前积分不足，请补充积分后再试。" }}</p>
      <p class="generation-footnote">确认后提交生成任务，失败时释放预扣积分。生成期间暂时锁定当前编辑。</p>
    </div>
    <template #footer>
      <button class="secondary-button" @click="closeGeneration">返回编辑</button>
      <button class="primary-button" :disabled="generationEstimateLoading || !generationEstimate?.canRun || saveUnconfirmed || contentBusy" @click="confirmGeneration">确认生成</button>
    </template>
  </AppModal>

  <AppModal :open="characterModalOpen" :title="editingCharacterIndex < 0 ? '添加一个角色' : '编辑角色设定'" :closable="!characterSaving && !retryingContent" width="640px" @close="characterModalOpen = false">
    <p v-if="characterError" class="form-error" role="alert">{{ characterError }}</p>
    <fieldset class="character-form-grid" :disabled="characterSaving || contentBusy || contentNeedsCheck && !recoveryEditing">
      <label class="field"><span>角色名称 <small class="field-hint">必填</small></span><input v-model="characterDraft.name" maxlength="20" placeholder="例如：小满" /></label>
      <label class="field">
        <span>角色类型</span>
        <select v-model="characterDraft.category">
          <option v-if="characterDraft.category && !characterCategories.includes(characterDraft.category)">{{ characterDraft.category }}</option>
          <option v-for="category in characterCategories" :key="category">{{ category }}</option>
        </select>
      </label>
      <label class="field"><span>年龄</span><input v-model="characterDraft.age" placeholder="例如：8 岁" /></label>
      <label class="field"><span>性别</span><input v-model="characterDraft.gender" placeholder="不限定也可以" /></label>
      <label class="field full"><span>故事中的身份</span><input v-model="characterDraft.role" placeholder="例如：云朵邮局的小邮递员" /></label>
      <label class="field full"><span>外观描述</span><textarea v-model="characterDraft.appearance" rows="3" placeholder="脸型、发型、服装、标志性物件……" /></label>
      <label class="field">
        <span>画面风格</span>
        <input v-model="characterDraft.style" list="character-art-styles" placeholder="例如：柔光水彩" />
        <datalist id="character-art-styles"><option v-for="style in artStyles" :key="style" :value="style" /></datalist>
      </label>
      <label class="field"><span>参考图地址 <small class="field-hint">选填</small></span><input v-model="characterDraft.refImageUrl" type="url" placeholder="https://…" /></label>
      <label class="field full"><span>生成提示词</span><textarea v-model="characterDraft.prompt" rows="3" placeholder="补充风格、光线、构图和角色气质" /></label>
    </fieldset>
    <template #footer>
      <div class="character-modal-actions">
        <button v-if="recoveryEditing && contentPending?.operation === 'add_character'" class="secondary-button" :disabled="contentBusy" @click="inspectContentOperation">查询原内容操作</button>
        <button
          class="secondary-button"
          :disabled="characterSaving || contentBusy || contentNeedsCheck && !recoveryEditing"
          @click="recoveryEditing && contentPending?.operation === 'add_character' ? returnToContentRecovery() : characterModalOpen = false"
        >
          {{ recoveryEditing && contentPending?.operation === 'add_character' ? "返回操作核对" : "取消" }}
        </button>
        <button
          class="primary-button"
          :disabled="characterSaving || contentBusy || contentNeedsCheck && !recoveryEditing || recoveryEditing && contentPending?.operation === 'add_character' && !contentCanRetry"
          @click="saveCharacter"
        >
          {{ retryingContent ? "正在提交原请求…" : recoveryEditing && contentPending?.operation === 'add_character' ? "使用重填内容重试原请求" : characterSaving ? "正在保存…" : "保存角色" }}
        </button>
      </div>
    </template>
  </AppModal>
  <ContentRecovery :open="contentRecoveryOpen" :busy="contentBusy" :error="contentError" :can-retry="contentCanRetry" :has-original-body="contentOperations.hasOriginalBody.value" :can-abandon="contentOperations.canAbandon.value" :retry-busy="retryingContent" @inspect="inspectContentOperation" @retry="retryContentOperation" @edit="editContentOperation" @abandon="abandonContentOperation">
    <div v-if="!contentTargetMatches" class="wizard-original-target"><p>原操作属于另一个创作页面。请先查询原结果，或前往原页面填写当初的资料。</p><button class="secondary-button" :disabled="contentBusy" @click="locateOriginalContentOperation">前往原创作页面</button></div>
  </ContentRecovery>
</template>

<style scoped src="./book/wizard.css"></style>
