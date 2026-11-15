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
const storyInput = ref<HTMLTextAreaElement | null>(null);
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
const book = computed(() => detail.value?.book);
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
const editingLocked = computed(() => generating.value || importing.value || characterSaving.value || navigating.value || retryingContent.value || contentNeedsCheck.value && !contentOperations.submitting.value || Boolean(generationRequest.value));
const inputLocked = computed(() => generating.value || importing.value || characterSaving.value || navigating.value || retryingContent.value || contentOperations.checking.value || contentNeedsCheck.value && !contentOperations.submitting.value && !recoveringBookInput.value || Boolean(generationRequest.value));
const saveLabel = computed(() => saveError.value ? "保存失败，修改仍保留在本页" : saving.value ? "正在保存…" : dirty.value ? "有修改待保存" : lastSavedAt.value ? `已保存 · ${new Intl.DateTimeFormat("zh-CN", { hour: "2-digit", minute: "2-digit" }).format(new Date(lastSavedAt.value))}` : "进度已保存");
const generationTitle = computed(() => generationRequest.value?.capability === "character" ? `生成角色：${generationRequest.value.character?.name || "角色"}` : generationRequest.value?.capability === "storyboard" ? "生成分镜" : "生成故事");
const stepDefs = [
  { index: 1, label: "故事", icon: "book", hint: "找到故事的心跳" },
  { index: 2, label: "角色", icon: "users", hint: "让角色被记住" },
  { index: 3, label: "分镜", icon: "layers", hint: "安排每一次翻页" },
  { index: 4, label: "场景", icon: "image", hint: "把故事画出来" },
];
const promptExamples = [
  "一个害怕黑暗的孩子，和一盏会讲故事的灯",
  "如果云朵会写信，它想对城市说什么？",
  "外婆的旧缝纫机里住着一只会做衣服的猫",
  "最后一颗星星从天空掉进了学校操场",
  "一只小鲸鱼在图书馆的鱼缸里长大",
  "夏天结束前，我们要把风装进瓶子里",
];
const writingGenres = ["童话", "成长故事", "科普故事", "亲情故事", "冒险", "幽默故事", "无字故事", "诗歌故事"];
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
    themeError.value = "写下一句话作为故事主题，或选择下方的灵感示例。";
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
  generateStage.value = "正在理解你的故事主题…";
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
    generateStage.value = "正在寻找故事的情绪核心…";
    activeWatcher?.cancel();
    activeWatcher = watchJob(job.id, (progress) => {
      activeJob.value = progress;
      if (progress.progress > 30) generateStage.value = "正在安排起承转合与角色关系…";
      if (progress.progress > 65) generateStage.value = "正在把文字折成适合翻页的节奏…";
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
  generateStage.value = "正在把故事拆成翻页节奏…";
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
      if (progress.progress > 40) generateStage.value = "正在分配镜头与画面锚点…";
      if (progress.progress > 75) generateStage.value = "正在检查每页的悬念和留白…";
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
  generateStage.value = `正在为「${character.name}」建立角色设定…`;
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
      if (progress.progress > 50) generateStage.value = "正在统一服装、表情和光线…";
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
  params.theme = example;
  if (!startForm.theme) startForm.theme = example;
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
}

function removeShot(index: number) {
  if (inputLocked.value || !window.confirm(`移除第 ${index + 1} 个镜头？已创建的画布页面会保留。`)) return;
  shots.value.splice(index, 1);
  shots.value.forEach((shot, position) => { shot.index = position + 1; });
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
    <div class="wizard-start-copy">
      <p class="eyebrow">新建星页</p>
      <h2>一个想法，<br /><em>就是故事的起点。</em></h2>
      <p>先写下你想讲的故事，再选择适合的读者和画面比例。进入创作后，你可以逐步完善每一页。</p>
      <div class="start-notes">
        <div v-for="item in stepDefs" :key="item.index"><span>{{ String(item.index).padStart(2, '0') }}</span><strong>{{ item.label }}</strong><small>{{ item.hint }}</small></div>
      </div>
      <div class="start-help"><AppIcon name="shield" :size="20" /><p>创建作品不扣积分。生成故事或图片前，会展示本次所需积分。</p></div>
    </div>
    <form class="start-form-card" @submit.prevent="recoveryEditing ? retryContentOperation() : startCreate()" :aria-busy="creating || retryingContent">
      <div class="start-form-head"><div><span class="start-step">开始创作</span><h3>设定你的故事</h3></div><span>第 1 步 / 共 4 步</span></div>
      <label class="field"><span>作品名称 <small class="field-hint">选填，可以之后修改</small></span><input v-model="startForm.title" :disabled="creating || contentBusy || contentNeedsCheck && !recoveryEditing" placeholder="给故事起一个名字" maxlength="40" /></label>
      <label class="field"><span>故事主题 <small class="field-hint">必填</small></span><textarea ref="themeInput" v-model="startForm.theme" :disabled="creating || contentBusy || contentNeedsCheck && !recoveryEditing" rows="4" maxlength="1500" :aria-invalid="Boolean(themeError)" :aria-describedby="themeError ? 'start-theme-error start-theme-count' : 'start-theme-count'" placeholder="例如：一个害怕黑暗的孩子，遇见了一盏会讲故事的灯……" @input="themeError = ''" /><small id="start-theme-count" class="start-character-count">{{ startForm.theme.length }} / 1500</small><small v-if="themeError" id="start-theme-error" class="start-field-error" role="alert">{{ themeError }}</small></label>
      <div class="start-example-heading">试试这些灵感</div>
      <div class="example-prompt-row"><button v-for="example in promptExamples.slice(0, 3)" :key="example" type="button" :disabled="creating || contentBusy || contentNeedsCheck && !recoveryEditing" @click="startForm.theme = example; themeError = ''"><AppIcon name="sparkles" :size="14" />{{ example }}</button></div>
      <div class="start-form-grid">
        <label class="field"><span>故事类型</span><select v-model="startForm.genre" :disabled="creating || contentBusy || contentNeedsCheck && !recoveryEditing"><option v-for="genre in writingGenres" :key="genre">{{ genre }}</option></select></label>
        <label class="field"><span>适合年龄</span><select v-model="startForm.ageRange" :disabled="creating || contentBusy || contentNeedsCheck && !recoveryEditing"><option>0-3岁</option><option>3-6岁</option><option>5-8岁</option><option>6-10岁</option></select></label>
      </div>
      <div class="ratio-picker">
        <span>画面比例</span>
        <div role="group" aria-label="画面比例">
          <button v-for="ratio in ratios" :key="ratio.value" type="button" :disabled="creating || contentBusy || contentNeedsCheck && !recoveryEditing" :aria-pressed="startForm.ratio === ratio.value" :class="{ active: startForm.ratio === ratio.value }" @click="startForm.ratio = ratio.value">
            <i :class="`ratio-${ratio.value.replace(':', '-')}`" /><strong>{{ ratio.label }}</strong><small>{{ ratio.hint }}</small>
          </button>
        </div>
      </div>
      <p v-if="createError" class="form-error" role="alert">{{ createError }}{{ contentNeedsCheck ? "，请先查询原创建结果。" : "，可保留当前输入后重试。" }}</p>
      <button class="start-button" type="submit" :disabled="creating || contentBusy || contentNeedsCheck && !recoveryEditing || recoveryEditing && !contentCanRetry"><AppIcon :name="creating || retryingContent ? 'refresh' : 'chevron-right'" :class="{ spin: creating || retryingContent }" :size="18" />{{ retryingContent ? "正在提交原请求…" : recoveryEditing ? "使用重填内容重试原请求" : creating ? "正在创建…" : "创建星页，进入故事创作" }}</button>
      <p class="start-cost">创建免费 · 生成前确认积分</p>
    </form>
  </div>

  <div v-else-if="loading" class="wizard-loading" role="status" aria-label="正在加载创作进度" aria-busy="true">
    <div class="skeleton wizard-loading-head" />
    <div class="wizard-loading-grid"><div class="skeleton" /><div class="skeleton" /></div>
  </div>

  <div v-else-if="loadError" class="page-load-error" role="alert"><AppIcon name="book" :size="28" /><strong>创作进度暂时无法加载</strong><p>{{ loadError }}</p><div class="heading-actions"><button class="secondary-button" @click="load">重新加载</button><RouterLink class="ghost-button" to="/works">返回我的作品</RouterLink></div></div>

  <div v-else-if="work" class="wizard-shell">
    <header class="wizard-topbar">
      <button class="wizard-back" :disabled="editingLocked" @click="saveAndExit"><AppIcon name="chevron-left" :size="18" /> 我的作品</button>
      <div class="wizard-title-block"><h2 :title="work.title">{{ work.title }}</h2><span role="status" :class="{ 'save-state-error': saveError }">{{ saveLabel }}</span></div>
      <div class="wizard-top-actions">
        <span class="balance-note"><span class="points-gem">✦</span>{{ session.balance }} 积分</span>
        <button class="secondary-button" :disabled="saving || editingLocked" @click="saveManually"><AppIcon name="save" :size="15" /> 保存</button>
        <button class="primary-button" :disabled="editingLocked" @click="saveAndExit">保存并退出</button>
      </div>
    </header>

    <nav class="wizard-progress" aria-label="创作步骤">
      <button v-for="item in stepDefs" :key="item.index" :class="{ active: step === item.index }" :aria-current="step === item.index ? 'step' : undefined" :disabled="recoveringBookInput ? inputLocked || item.index === 4 : editingLocked" @click="changeStep(item.index)">
        <span class="step-node">{{ item.index }}</span>
        <span><strong>{{ item.label }}</strong><small>{{ item.hint }}</small></span>
        <i v-if="item.index < 4" />
      </button>
    </nav>

    <div v-if="saveError" class="wizard-error-banner" role="alert"><div><strong>{{ saveUnconfirmed ? "保存结果待核对" : "修改尚未保存" }}</strong><p>{{ saveError }}</p><p v-if="saveUnconfirmed">已停止自动重试，本页输入仍然保留。</p></div><button v-if="saveUnconfirmed" class="secondary-button" :disabled="checkingSave" @click="checkUnconfirmedSave">{{ checkingSave ? "查询中…" : "查询服务器内容" }}</button><button v-else class="secondary-button" :disabled="saving || editingLocked" @click="saveManually">重试保存</button></div>
    <div v-if="checkedServerBook" class="wizard-save-review"><strong>服务器当前故事</strong><p>主题：{{ checkedServerBook.theme || "未填写" }}</p><pre>{{ checkedServerBook.story || "暂无正文" }}</pre><p>角色 {{ checkedServerBook.characters?.length || 0 }} 个 · 分镜 {{ checkedServerBook.shots?.length || 0 }} 个。已查询原请求及当前版本，本页修改仍保留；再次保存需要明确点击。</p><button class="secondary-button" :disabled="saving || contentNeedsCheck" @click="resubmitCheckedSave">使用本页内容再次保存</button></div>
    <div v-if="actionError" class="wizard-error-banner" role="alert"><div><strong>操作未完成</strong><p>{{ actionError }}</p></div><button class="icon-button" aria-label="收起操作提示" @click="actionError = ''"><AppIcon name="close" :size="18" /></button></div>

    <div v-if="generating" class="wizard-job-banner" role="status">
      <span class="job-orbit"><AppIcon name="sparkles" :size="17" /></span>
      <div><strong>{{ activeJob?.stage || generateStage }}</strong><span>生成期间暂时锁定编辑，避免覆盖你的修改。</span><small v-if="activeJob">任务 {{ activeJob.id }}</small></div>
      <div v-if="activeJob" class="job-progress-track" role="progressbar" :aria-valuenow="activeJob.progress" aria-valuemin="0" aria-valuemax="100" aria-label="生成进度"><i :style="{ width: `${activeJob.progress}%` }" /></div>
      <b>{{ activeJob ? `${activeJob.progress}%` : "提交中" }}</b>
      <RouterLink class="text-button" to="/jobs">任务中心</RouterLink>
    </div>

    <fieldset class="wizard-body" :disabled="inputLocked">
      <div class="wizard-canvas">
        <section v-if="step === 1" class="wizard-panel story-step">
          <div class="wizard-panel-head">
            <div><p class="eyebrow">第 1 步 · 故事</p><h3 ref="stepHeading" tabindex="-1">写下故事的开始</h3><p>用主题生成初稿，或导入、自己撰写故事。每一句都可以继续修改。</p></div>
            <div class="story-import"><button class="secondary-button" :disabled="editingLocked" @click="importInput?.click()"><AppIcon name="upload" :size="16" />{{ importing ? "正在导入…" : "导入故事" }}</button><small>TXT / Markdown · 最大 2 MB</small><input ref="importInput" type="file" hidden accept=".txt,.md,text/plain,text/markdown" @change="importStory" /></div>
          </div>
          <div class="story-prompt-card">
            <label class="story-theme-label" for="story-theme">故事主题</label>
            <textarea id="story-theme" ref="storyInput" v-model="params.theme" rows="4" maxlength="1500" aria-describedby="story-theme-length" placeholder="写下故事的主题、角色或一个你想看见的画面……" />
            <div class="story-prompt-foot"><span id="story-theme-length">{{ params.theme.length }} / 1500</span><button class="prompt-generate" :disabled="editingLocked" @click="prepareGeneration('story')"><AppIcon name="sparkles" :size="17" />{{ storyDraft ? "重新生成故事" : "AI 生成故事" }}</button></div>
          </div>
          <div class="prompt-examples"><span>没有头绪？试试：</span><button v-for="example in promptExamples.slice(0, 4)" :key="example" @click="useExample(example)">{{ example }}</button></div>

          <div v-if="storyDraft || writingManually" class="story-draft-card">
            <div class="story-draft-head">
              <div><span class="generated-dot" /><strong>故事正文</strong><span>{{ wordCount }} 字</span></div>
              <div class="story-draft-actions"><button class="ghost-button" :disabled="editingLocked" @click="prepareGeneration('story')"><AppIcon name="refresh" :size="14" /> 再写一版</button><button class="ghost-button" :disabled="saving || editingLocked" @click="saveManually"><AppIcon name="save" :size="14" /> 保存</button></div>
            </div>
            <textarea v-model="storyDraft" class="story-editor" rows="16" aria-label="故事正文" placeholder="从第一句话开始写，修改会自动保存。" />
            <div class="story-summary-grid">
              <label class="field"><span>故事梗概</span><textarea v-model="synopsisDraft" rows="4" placeholder="一句话描述这本书" /></label>
              <label class="field"><span>想留下的余味</span><textarea v-model="moralDraft" rows="4" placeholder="读完以后，希望孩子带走什么？" /></label>
            </div>
          </div>
          <div v-else class="story-empty-placeholder"><span class="empty-illustration"><AppIcon name="book" :size="28" /></span><strong>准备好开始讲故事了</strong><p>上方填写主题后可生成初稿，也可以从空白正文开始写。</p><button class="secondary-button" @click="writingManually = true">自己写故事</button></div>
          <div class="wizard-foot-actions"><span>下一步：确认角色与他们的样子</span><button class="primary-button" @click="changeStep(2)">下一步：角色 <AppIcon name="chevron-right" :size="16" /></button></div>
        </section>

        <section v-else-if="step === 2" class="wizard-panel characters-step">
          <div class="wizard-panel-head">
            <div><p class="eyebrow">第 2 步 · 角色</p><h3 ref="stepHeading" tabindex="-1">认识故事里的角色</h3><p>确认角色的外观与身份。稳定的服装、发型和标志性物件能帮助保持形象一致。</p></div>
            <button class="secondary-button" :disabled="editingLocked" @click="openAddCharacter"><AppIcon name="plus" :size="15" /> 添加角色</button>
          </div>
          <div class="character-summary"><div><strong>{{ characters.length }}</strong><span>个角色</span></div><p>建议 2-4 个主要角色。生成场景时，星页会参考这里的描述保持形象一致。</p><span class="style-tag">{{ work.style }}</span></div>
          <div v-if="characters.length" class="character-grid">
            <article v-for="(character, index) in characters" :key="character.id" class="character-card">
              <div class="character-art" v-media-background="character.imageUrl">
                <span v-if="!character.imageUrl" class="character-initial">{{ character.name.slice(0, 1) }}</span>
                <span class="badge">{{ character.category }}</span>
                <button class="character-generate" :disabled="editingLocked" @click="prepareGeneration('character', character)"><AppIcon name="wand" :size="16" /> {{ character.imageUrl ? "重新生成形象" : "生成形象" }}</button>
              </div>
              <div class="character-copy">
                <div class="character-name-row"><h4>{{ character.name }}</h4><button class="icon-button mini" :aria-label="`编辑角色：${character.name}`" @click="openEditCharacter(character, index)"><AppIcon name="edit" :size="16" /></button></div>
                <p>{{ character.role || character.appearance || "还没有写下角色描述" }}</p>
                <div class="character-traits"><span>{{ character.age || "年龄未定" }}</span><span>{{ character.gender || "性别未定" }}</span><span>{{ character.style }}</span></div>
                <button class="remove-character" @click="removeCharacter(index)">移除角色</button>
              </div>
            </article>
          </div>
          <div v-else class="empty-state character-empty"><span class="empty-orb"><AppIcon name="users" :size="23" /></span><strong>还没有角色</strong><p>重新生成故事会自动抽取角色，也可以手动添加一个你喜欢的角色。</p><button class="primary-button" :disabled="editingLocked" @click="openAddCharacter">添加第一个角色</button></div>
          <div class="wizard-foot-actions"><button class="ghost-button" @click="changeStep(1)"><AppIcon name="chevron-left" :size="15" /> 返回故事</button><button class="primary-button" @click="changeStep(3)">下一步：分镜 <AppIcon name="chevron-right" :size="16" /></button></div>
        </section>

        <section v-else-if="step === 3" class="wizard-panel storyboard-step">
          <div class="wizard-panel-head">
            <div><p class="eyebrow">第 3 步 · 分镜</p><h3 ref="stepHeading" tabindex="-1">安排每一次翻页</h3><p>每个镜头对应一个场景。修改旁白与画面描述，再进入编辑器完成排版。</p></div>
            <button class="secondary-button" :disabled="editingLocked" @click="prepareGeneration('storyboard')"><AppIcon name="sparkles" :size="15" /> {{ shots.length ? "重新智能分镜" : "智能生成分镜" }}</button>
          </div>
          <div v-if="shots.length" class="storyboard-list">
            <article v-for="(shot, index) in shots" :key="shot.id" class="storyboard-card">
              <div class="storyboard-index"><span>{{ String(index + 1).padStart(2, "0") }}</span><select v-model="shot.act" :aria-label="`第 ${index + 1} 镜的叙事阶段`"><option v-if="shot.act && !['起','承','转','合'].includes(shot.act)">{{ shot.act }}</option><option>起</option><option>承</option><option>转</option><option>合</option></select></div>
              <div class="storyboard-content">
                <div class="storyboard-title-row"><input v-model="shot.title" class="inline-title-input" :aria-label="`第 ${index + 1} 镜标题`" maxlength="80" /><span class="badge draft">{{ ({ draft: "草稿", ready: "已就绪", running: "生成中", failed: "失败" } as Record<string, string>)[shot.status] || "待编辑" }}</span></div>
                <label class="field compact"><span>画面描述</span><textarea v-model="shot.description" rows="2" placeholder="这一页发生了什么？" /></label>
                <label class="field compact"><span>旁白</span><textarea v-model="shot.narration" rows="2" placeholder="这一页要读出的话……" /></label>
                <label class="field compact"><span>视觉提示</span><input v-model="shot.visual" placeholder="镜头、构图、光线和角色动作" /></label>
                <div class="shot-actions"><button class="ghost-button" :disabled="index === 0" @click="moveShot(index, -1)">上移</button><button class="ghost-button" :disabled="index === shots.length - 1" @click="moveShot(index, 1)">下移</button><button class="ghost-button remove-shot" @click="removeShot(index)"><AppIcon name="trash" :size="15" /> 移除镜头</button></div>
              </div>
            </article>
            <button class="add-shot-button" :disabled="editingLocked" @click="addShot"><AppIcon name="plus" :size="15" /> 添加一个镜头</button>
          </div>
          <div v-else class="empty-state"><span class="empty-orb"><AppIcon name="layers" :size="23" /></span><strong>还没有分镜</strong><p>根据故事生成分镜，或手动添加第一个场景。</p><div class="heading-actions"><button class="primary-button" :disabled="editingLocked" @click="prepareGeneration('storyboard')">生成分镜</button><button class="secondary-button" :disabled="editingLocked" @click="addShot">手动添加镜头</button></div></div>
          <div class="wizard-foot-actions"><button class="ghost-button" @click="changeStep(2)"><AppIcon name="chevron-left" :size="15" /> 返回角色</button><button class="primary-button" :disabled="editingLocked" @click="changeStep(4)">进入场景编辑器 <AppIcon name="chevron-right" :size="16" /></button></div>
        </section>
      </div>

      <aside class="wizard-assistant">
        <div class="assistant-head"><span class="assistant-orb"><AppIcon name="settings" :size="18" /></span><div><strong>{{ step === 1 ? "故事设定" : "创作提示" }}</strong><small>{{ step === 1 ? "影响下一次生成结果" : "检查细节，再进入下一步" }}</small></div></div>
        <template v-if="step === 1">
          <div class="assistant-section">
            <h4>故事参数</h4>
            <label class="field compact"><span>故事类型</span><select v-model="params.genre"><option v-if="params.genre && !writingGenres.includes(params.genre)" :value="params.genre">{{ params.genre }}</option><option v-for="genre in writingGenres" :key="genre">{{ genre }}</option></select></label>
            <div class="assistant-two"><label class="field compact"><span>受众年龄</span><select v-model="params.ageRange"><option>0-3岁</option><option>3-6岁</option><option>5-8岁</option><option>6-10岁</option></select></label><label class="field compact"><span>叙事人称</span><select v-model="params.perspective"><option>第三人称</option><option>第一人称</option></select></label></div>
            <label class="field compact"><span>目标字数 <b>{{ params.wordTarget }}</b></span><input v-model.number="params.wordTarget" type="range" min="200" max="2000" step="100" /></label>
            <div class="toggle-list">
              <label><span><strong>深度思考</strong><small>让故事结构更完整</small></span><input v-model="params.deepThink" type="checkbox" /><i /></label>
              <label><span><strong>联网搜索</strong><small>补充真实背景知识</small></span><input v-model="params.webSearch" type="checkbox" /><i /></label>
              <label><span><strong>拟人化</strong><small>让万物拥有性格</small></span><input v-model="params.personification" type="checkbox" /><i /></label>
            </div>
          </div>
          <div class="assistant-tip"><AppIcon name="sparkles" :size="15" /><p>一个好故事往往只需要一个具体的小愿望，和一个意想不到的阻碍。</p></div>
          <div class="assistant-cost" role="status"><span>生成故事预计消耗</span><strong>{{ estimateLoading ? "计算中…" : storyEstimate ? `${storyEstimate.cost} 积分` : "暂不可用" }}</strong></div>
          <div v-if="estimateError" class="estimate-error"><p>{{ estimateError }}</p><button class="text-button" @click="refreshStoryEstimate">重新预估</button></div>
          <p v-if="storyEstimate && !storyEstimate.canRun" class="estimate-error">{{ storyEstimate.blockedReason || "积分不足，请前往积分页查看。" }}</p>
        </template>
        <template v-else-if="step === 2">
          <div class="assistant-section"><h4>角色一致性小贴士</h4><ul class="assistant-list"><li>固定 2-3 个外观特征，比如围巾、发型或一小块光斑。</li><li>为角色写一个会反复出现的小动作，读者会更快记住他们。</li><li>生成场景时，系统会自动读取角色的外观描述。</li></ul></div>
          <div class="assistant-tip"><AppIcon name="users" :size="15" /><p>试着问自己：如果这个角色走进现实，你最想第一眼看到他身上的什么？</p></div>
        </template>
        <template v-else>
          <div class="assistant-section"><h4>分镜检查清单</h4><ul class="assistant-list"><li>每一页是否只讲一件事？</li><li>翻页前是否留下了一个小悬念？</li><li>画面里有没有可以让孩子发现的细节？</li></ul></div>
          <div class="assistant-tip"><AppIcon name="layers" :size="15" /><p>好的分镜不是文字的插图，而是用画面继续讲故事。</p></div>
        </template>
        <div class="assistant-footer"><button class="ghost-button" :disabled="editingLocked" @click="changeStep(4)">保存并进入编辑器 <AppIcon name="external" :size="14" /></button></div>
      </aside>
    </fieldset>
  </div>

  <AppModal :open="Boolean(generationRequest)" :title="generationTitle" width="520px" @close="closeGeneration">
    <div class="generation-review">
      <p v-if="generationRequest?.capability === 'story'">{{ storyDraft ? "这次生成将替换故事正文，并重新提取角色和分镜。请确认当前内容已不需要继续保留。" : "将根据故事主题与设定生成正文、角色和分镜。" }}</p>
      <p v-else-if="generationRequest?.capability === 'storyboard'">{{ shots.length ? "这次生成会替换当前分镜列表，已创建的画布页面会保留。" : "将根据已保存的故事生成场景描述与旁白。" }}</p>
      <p v-else>{{ generationRequest?.character?.imageUrl ? "这次生成会替换角色的当前形象。" : "将根据角色外观与提示词生成形象。" }}</p>
      <div v-if="generationEstimateLoading" class="generation-estimate" role="status">正在计算积分…</div>
      <div v-else-if="generationEstimateError" class="generation-estimate-error" role="alert"><p>{{ generationEstimateError }}</p><button class="secondary-button" @click="estimateGeneration">重新预估</button></div>
      <dl v-else-if="generationEstimate" class="generation-estimate"><div><dt>预计消耗</dt><dd>{{ generationEstimate.cost }} <small>积分</small></dd></div><div><dt>可用余额</dt><dd>{{ generationEstimate.balance }} <small>积分</small></dd></div></dl>
      <p v-if="generationEstimate && !generationEstimate.canRun" class="form-error" role="alert">{{ generationEstimate.blockedReason || "当前积分不足，请补充积分后再试。" }}</p>
      <p class="generation-footnote">确认后提交生成任务，失败时释放预扣积分。生成期间暂时锁定当前编辑。</p>
    </div>
    <template #footer><button class="secondary-button" @click="closeGeneration">返回编辑</button><button class="primary-button" :disabled="generationEstimateLoading || !generationEstimate?.canRun" @click="confirmGeneration">确认生成</button></template>
  </AppModal>

  <AppModal :open="characterModalOpen" :title="editingCharacterIndex < 0 ? '添加一个角色' : '编辑角色设定'" :closable="!characterSaving && !retryingContent" width="640px" @close="characterModalOpen = false">
    <p v-if="characterError" class="form-error" role="alert">{{ characterError }}</p>
    <fieldset class="character-form-grid" :disabled="characterSaving || contentBusy || contentNeedsCheck && !recoveryEditing">
      <label class="field"><span>角色名称 <small class="field-hint">必填</small></span><input v-model="characterDraft.name" maxlength="20" placeholder="例如：小满" /></label>
      <label class="field"><span>角色类型</span><select v-model="characterDraft.category"><option>主角</option><option>伙伴</option><option>配角</option><option>反派</option><option>场景角色</option></select></label>
      <label class="field"><span>年龄</span><input v-model="characterDraft.age" placeholder="例如：8 岁" /></label>
      <label class="field"><span>性别</span><input v-model="characterDraft.gender" placeholder="不限定也可以" /></label>
      <label class="field full"><span>故事中的身份</span><input v-model="characterDraft.role" placeholder="例如：云朵邮局的小邮递员" /></label>
      <label class="field full"><span>外观描述</span><textarea v-model="characterDraft.appearance" rows="3" placeholder="脸型、发型、服装、标志性物件……" /></label>
      <label class="field"><span>画面风格</span><input v-model="characterDraft.style" placeholder="例如：柔光水彩" /></label>
      <label class="field"><span>参考图地址 <small class="field-hint">选填</small></span><input v-model="characterDraft.refImageUrl" type="url" placeholder="https://…" /></label>
      <label class="field full"><span>生成提示词</span><textarea v-model="characterDraft.prompt" rows="3" placeholder="补充风格、光线、构图和角色气质" /></label>
    </fieldset>
    <template #footer>
      <button v-if="recoveryEditing && contentPending?.operation === 'add_character'" class="secondary-button" :disabled="contentBusy" @click="inspectContentOperation">查询原内容操作</button>
      <button class="secondary-button" :disabled="characterSaving || contentBusy || contentNeedsCheck && !recoveryEditing" @click="recoveryEditing && contentPending?.operation === 'add_character' ? returnToContentRecovery() : characterModalOpen = false">{{ recoveryEditing && contentPending?.operation === 'add_character' ? "返回操作核对" : "取消" }}</button>
      <button class="primary-button" :disabled="characterSaving || contentBusy || contentNeedsCheck && !recoveryEditing || recoveryEditing && contentPending?.operation === 'add_character' && !contentCanRetry" @click="saveCharacter">{{ retryingContent ? "正在提交原请求…" : recoveryEditing && contentPending?.operation === 'add_character' ? "使用重填内容重试原请求" : characterSaving ? "正在保存…" : "保存角色" }}</button>
    </template>
  </AppModal>
  <ContentRecovery :open="contentRecoveryOpen" :busy="contentBusy" :error="contentError" :can-retry="contentCanRetry" :has-original-body="contentOperations.hasOriginalBody.value" :can-abandon="contentOperations.canAbandon.value" :retry-busy="retryingContent" @inspect="inspectContentOperation" @retry="retryContentOperation" @edit="editContentOperation" @abandon="abandonContentOperation">
    <div v-if="!contentTargetMatches" class="wizard-original-target"><p>原操作属于另一个创作页面。请先查询原结果，或前往原页面填写当初的资料。</p><button class="secondary-button" :disabled="contentBusy" @click="locateOriginalContentOperation">前往原创作页面</button></div>
  </ContentRecovery>
</template>

<style scoped>
.wizard-save-review { padding: 20px; border: 1px solid var(--line); border-radius: var(--radius-md); background: var(--surface); font-size: var(--text-sm); }
.wizard-save-review p { color: var(--muted-strong); line-height: 1.8; }
.wizard-save-review pre { max-height: 220px; overflow: auto; padding: 16px; border-radius: 8px; background: var(--surface-soft); font-size: var(--text-sm); line-height: 1.8; white-space: pre-wrap; }
.wizard-original-target { margin-top: 16px; color: var(--muted-strong); font-size: var(--text-sm); line-height: 1.8; }
.wizard-shell { display: grid; gap: 24px; }
.wizard-topbar { display: flex; align-items: center; gap: 20px; flex-wrap: wrap; margin: 0; }
.wizard-back { min-height: var(--control-height); gap: 6px; font-size: var(--text-sm); }
.wizard-title-block { min-width: 0; gap: 6px; }
.wizard-title-block h2 { max-width: 560px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; font-size: 24px; line-height: 1.5; font-weight: 700; }
.wizard-title-block span { font-size: var(--text-xs); }
.wizard-title-block .save-state-error { color: var(--rose); }
.wizard-top-actions { flex-wrap: wrap; gap: 10px; }
.balance-note { font-size: var(--text-sm); }
.wizard-progress { gap: 12px; padding: 16px 20px; border-radius: var(--radius-md); overflow-x: auto; }
.wizard-progress button { min-width: 150px; min-height: 48px; gap: 12px; padding: 4px; border-radius: 8px; }
.wizard-progress button:disabled { opacity: .65; cursor: wait; }
.wizard-progress button > i { min-width: 12px; margin-inline: 8px; }
.step-node { width: 34px; height: 34px; flex-basis: 34px; font-size: var(--text-sm); font-weight: 700; }
.wizard-progress strong { font-size: var(--text-sm); }
.wizard-progress small { display: block; color: var(--muted); font-size: var(--text-xs); }
.wizard-error-banner { display: flex; align-items: center; gap: 16px; justify-content: space-between; padding: 16px 20px; border: 1px solid #edcbd3; border-radius: var(--radius-md); color: #8a2f47; background: var(--rose-soft); }
.wizard-error-banner > div { min-width: 0; }
.wizard-error-banner strong { font-size: var(--text-sm); }
.wizard-error-banner p { margin: 4px 0 0; font-size: var(--text-sm); overflow-wrap: anywhere; }
.wizard-error-banner button { flex-shrink: 0; }
.wizard-job-banner { flex-wrap: wrap; gap: 14px; padding: 18px 20px; border-radius: var(--radius-md); }
.wizard-job-banner > div:nth-child(2) { min-width: 220px; gap: 5px; }
.wizard-job-banner strong { font-size: var(--text-sm); }
.wizard-job-banner span, .wizard-job-banner small, .wizard-job-banner b, .wizard-job-banner .text-button { font-size: var(--text-xs); }
.wizard-job-banner small { color: var(--muted); overflow-wrap: anywhere; }
.wizard-job-banner .job-progress-track { width: 130px; height: 6px; }
fieldset.wizard-body { min-width: 0; margin: 0; padding: 0; border: 0; grid-template-columns: minmax(0,1fr) 300px; gap: 24px; }
.wizard-panel { padding: 28px; border-radius: var(--radius-md); box-shadow: none; }
.wizard-panel-head { flex-wrap: wrap; gap: 16px; }
.wizard-panel-head h3 { font-size: 26px; letter-spacing: -.01em; line-height: 1.45; scroll-margin-top: 108px; }
.wizard-panel-head h3:focus-visible { outline: 2px solid var(--violet); outline-offset: 5px; }
.wizard-panel-head p:not(.eyebrow) { max-width: 650px; color: var(--muted-strong); font-size: var(--text-sm); line-height: 1.8; }
.story-import { display: grid; justify-items: start; gap: 8px; flex-shrink: 0; }
.story-import small { font-size: var(--text-xs); color: var(--muted); }
.story-prompt-card { border-radius: var(--radius-md); box-shadow: none; background: var(--surface-soft); }
.story-prompt-card:focus-within { outline: 2px solid var(--violet); outline-offset: 3px; }
.story-theme-label { display: block; padding: 16px 20px 0; font-size: var(--text-sm); font-weight: 600; }
.story-prompt-card > textarea { padding: 12px 20px; min-height: 145px; font-size: var(--text-md); line-height: 1.85; color: var(--ink); }
.story-prompt-card textarea::placeholder, .story-editor::placeholder { color: var(--muted); }
.story-prompt-foot { flex-wrap: wrap; padding: 8px 16px 16px 20px; gap: 12px; }
.story-prompt-foot > span { color: var(--muted); font-size: var(--text-xs); }
.prompt-generate { min-height: var(--control-height); padding: 0 16px; gap: 8px; border-radius: var(--radius-sm); font-size: var(--text-sm); }
.prompt-examples { gap: 8px; margin-top: 16px; }
.prompt-examples > span { font-size: var(--text-xs); }
.prompt-examples button { padding: 8px 12px; border-radius: 8px; font-size: var(--text-xs); color: var(--muted-strong); text-align: left; line-height: 1.5; }
.story-draft-card { margin-top: 28px; border-radius: var(--radius-md); }
.story-draft-head { flex-wrap: wrap; gap: 12px; padding: 16px 20px; }
.story-draft-head > div { gap: 8px; }
.story-draft-head strong { font-size: var(--text-md); }
.story-draft-head > div:first-child span { font-size: var(--text-xs); }
.story-draft-actions .ghost-button { min-height: 36px; font-size: var(--text-xs); }
.story-editor { min-height: 400px; padding: 24px; color: var(--ink-soft); font-size: var(--text-md); line-height: 2; background: var(--surface); }
.story-editor:focus-visible { outline: 2px solid var(--violet); outline-offset: -3px; }
.story-summary-grid { grid-template-columns: 1fr; gap: 20px; padding: 24px; background: var(--surface-soft); }
.story-empty-placeholder { min-height: 280px; gap: 14px; padding: 28px; }
.story-empty-placeholder strong { font-size: 20px; }
.story-empty-placeholder p { max-width: 470px; font-size: var(--text-sm); line-height: 1.8; }
.wizard-foot-actions { flex-wrap: wrap; gap: 14px; margin-top: 28px; padding-top: 24px; }
.wizard-foot-actions > span, .wizard-foot-actions .ghost-button { font-size: var(--text-sm); }
.character-summary { flex-wrap: wrap; padding: 18px; gap: 14px; }
.character-summary > div { gap: 8px; }
.character-summary strong { font-size: 28px; }
.character-summary span, .character-summary p { font-size: var(--text-sm); }
.character-summary p { min-width: 200px; color: var(--muted-strong); line-height: 1.7; }
.character-grid { grid-template-columns: repeat(auto-fit,minmax(240px,1fr)); gap: 20px; margin-top: 24px; }
.character-card { border-radius: var(--radius-md); }
.character-art { aspect-ratio: 4/3; background-size: contain; background-repeat: no-repeat; }
.character-art > .badge { top: 12px; left: 12px; font-size: var(--text-xs); }
.character-generate { right: 12px; bottom: 12px; min-height: 38px; gap: 8px; padding: 8px 12px; border-radius: 8px; color: #fff; background: #38284a; font-size: var(--text-xs); }
.character-copy { padding: 18px; }
.character-copy h4 { font-size: 18px; overflow-wrap: anywhere; }
.character-name-row .icon-button { width: 36px; height: 36px; flex-shrink: 0; }
.character-copy > p { min-height: 48px; margin: 12px 0; font-size: var(--text-sm); line-height: 1.7; }
.character-traits { gap: 6px; }
.character-traits span { padding: 4px 8px; font-size: var(--text-xs); }
.remove-character { min-height: 36px; margin-top: 12px; color: var(--rose); font-size: var(--text-xs); }
.storyboard-list { gap: 20px; }
.storyboard-card { grid-template-columns: 52px minmax(0,1fr); gap: 20px; padding: 24px 20px; border-radius: var(--radius-md); }
.storyboard-index { gap: 12px; }
.storyboard-index span { font-size: 26px; font-weight: 700; }
.storyboard-index select { width: 50px; min-height: 34px; padding: 4px; border: 1px solid var(--line-strong); border-radius: 6px; color: var(--ink-soft); background: var(--surface); font-size: var(--text-sm); }
.storyboard-title-row { gap: 12px; margin-bottom: 20px; }
.inline-title-input { padding: 8px 0; font-size: 18px; line-height: 1.5; }
.storyboard-title-row .badge { font-size: var(--text-xs); }
.wizard-shell .field.compact { margin-bottom: 18px; gap: 8px; }
.wizard-shell .field.compact > span { font-size: var(--text-sm); }
.wizard-shell .field.compact input, .wizard-shell .field.compact select { min-height: var(--control-height); font-size: var(--text-sm); }
.wizard-shell .field.compact textarea { min-height: 96px; padding: 12px 14px; font-size: var(--text-sm); line-height: 1.8; }
.shot-actions { display: flex; flex-wrap: wrap; gap: 8px; }
.shot-actions .ghost-button { min-height: 38px; font-size: var(--text-xs); border: 1px solid var(--line); }
.shot-actions .remove-shot { margin-left: auto; color: var(--rose); }
.shot-actions button:disabled { opacity: .4; cursor: not-allowed; }
.add-shot-button { min-height: 48px; border-radius: var(--radius-sm); font-size: var(--text-sm); }
.wizard-panel .empty-state strong { font-size: 20px; }
.wizard-panel .empty-state p { font-size: var(--text-sm); }
.wizard-assistant { top: 100px; border-radius: var(--radius-md); overflow: hidden; }
.assistant-head { gap: 12px; padding: 20px; }
.assistant-head strong { font-size: var(--text-md); }
.assistant-head small { margin-top: 4px; font-size: var(--text-xs); }
.assistant-section { padding: 20px 20px 0; }
.assistant-section h4 { margin-bottom: 18px; font-size: var(--text-sm); }
.assistant-two { grid-template-columns: 1fr; gap: 0; }
.wizard-shell .field.compact input[type="range"] { min-height: 32px; }
.toggle-list { gap: 16px; margin: 4px 0 20px; }
.toggle-list label { position: relative; min-height: 44px; gap: 12px; }
.toggle-list strong { font-size: var(--text-sm); }
.toggle-list small { font-size: var(--text-xs); line-height: 1.6; }
.toggle-list i { width: 36px; height: 22px; flex-basis: 36px; }
.toggle-list i::after { width: 18px; height: 18px; }
.toggle-list input:checked + i::after { transform: translateX(14px); }
.toggle-list input:focus-visible + i { outline: 3px solid var(--violet); outline-offset: 3px; }
.assistant-tip { gap: 10px; margin: 16px 20px; padding: 14px; }
.assistant-tip p { font-size: var(--text-sm); line-height: 1.8; }
.assistant-tip svg { margin-top: 3px; }
.assistant-list { gap: 16px; }
.assistant-list li { padding-left: 14px; font-size: var(--text-sm); line-height: 1.85; color: var(--muted-strong); }
.assistant-cost { gap: 10px; flex-wrap: wrap; padding: 18px 20px; margin: 0; font-size: var(--text-sm); }
.assistant-footer { padding: 16px 20px; }
.assistant-footer button { font-size: var(--text-sm); }
.estimate-error { padding: 0 20px 16px; margin: 0; color: var(--rose); font-size: var(--text-xs); overflow-wrap: anywhere; }
.estimate-error p { margin: 0 0 8px; }
.estimate-error button { font-size: var(--text-xs); }
.character-form-grid { min-width: 0; margin: 0; padding: 0; border: 0; gap: 0 20px; }
.generation-review > p { margin: 0 0 20px; font-size: var(--text-sm); line-height: 1.8; }
.generation-estimate { display: flex; justify-content: space-between; gap: 20px; margin: 20px 0; padding: 20px; border: 1px solid var(--line); border-radius: var(--radius-sm); background: var(--surface-soft); }
.generation-estimate dt { color: var(--muted); font-size: var(--text-sm); }
.generation-estimate dd { margin: 8px 0 0; font-size: 28px; font-weight: 700; }
.generation-estimate small { color: var(--muted); font-size: var(--text-xs); font-weight: 400; }
.generation-review .generation-footnote { margin-bottom: 0; color: var(--muted); font-size: var(--text-xs); }
.generation-estimate-error { margin: 18px 0; color: var(--rose); font-size: var(--text-sm); }
@media (max-width: 1180px) {
  fieldset.wizard-body { grid-template-columns: minmax(0,1fr) 260px; gap: 18px; }
  .wizard-panel { padding: 24px; }
  .wizard-top-actions { width: 100%; justify-content: flex-end; }
  .wizard-title-block h2 { max-width: calc(100vw - 450px); }
}
@media (max-width: 1040px) {
  fieldset.wizard-body { grid-template-columns: 1fr; }
  .wizard-assistant { position: static; }
  .assistant-two { grid-template-columns: 1fr 1fr; gap: 16px; }
  .wizard-progress button { min-width: 142px; }
}
@media (max-width: 600px) {
  .wizard-shell { gap: 18px; }
  .wizard-topbar { gap: 12px; }
  .wizard-title-block { flex-basis: calc(100% - 140px); }
  .wizard-title-block h2 { max-width: calc(100vw - 190px); font-size: 20px; }
  .wizard-title-block span { line-height: 1.6; }
  .wizard-top-actions { gap: 8px; justify-content: flex-start; }
  .wizard-progress { padding: 12px; gap: 4px; }
  .wizard-progress button { min-width: 122px; }
  .wizard-progress button > i { display: none; }
  .wizard-progress small { display: none; }
  .wizard-panel { padding: 20px 16px; }
  .wizard-panel-head h3 { font-size: 24px; }
  .story-draft-head, .story-summary-grid { padding: 16px; }
  .story-editor { padding: 18px 16px; }
  .character-grid { grid-template-columns: 1fr; }
  .storyboard-card { grid-template-columns: 1fr; gap: 16px; padding: 18px 14px; }
  .storyboard-index { display: flex; justify-content: space-between; align-items: center; }
  .wizard-error-banner { align-items: flex-start; padding: 16px; }
  .wizard-error-banner:has(.secondary-button) { flex-direction: column; }
  .wizard-job-banner > div:nth-child(2) { min-width: 0; flex-basis: calc(100% - 52px); }
  .assistant-two, .character-form-grid { grid-template-columns: 1fr; }
  .character-form-grid .field.full { grid-column: auto; }
}
.wizard-start { min-height: 0; align-items: start; grid-template-columns: minmax(260px,.75fr) minmax(0,1.25fr); gap: clamp(28px,4vw,64px); padding: 12px 0 32px; }
.wizard-start-copy { position: sticky; top: 110px; padding-top: 24px; }
.wizard-start-copy h2 { font-size: clamp(30px,3vw,42px); line-height: 1.45; letter-spacing: -.02em; font-weight: 700; }
.wizard-start-copy > p:not(.eyebrow) { color: var(--muted-strong); font-size: var(--text-md); line-height: 1.85; }
.start-notes { display: grid; margin-top: 32px; gap: 0; }
.start-notes > div { grid-template-columns: 36px 48px 1fr; align-items: center; gap: 12px; min-height: 64px; padding: 12px 0; }
.start-notes span { display: grid; place-items: center; width: 32px; height: 32px; border-radius: 10px; background: var(--violet-soft); font-size: var(--text-xs); font-weight: 700; }
.start-notes strong { font-size: var(--text-sm); }
.start-notes small { font-size: var(--text-xs); line-height: 1.6; }
.start-help { display: flex; align-items: flex-start; gap: 12px; margin-top: 24px; padding: 16px; border: 1px solid var(--line); border-radius: var(--radius-sm); background: var(--surface); }
.start-help svg { flex-shrink: 0; margin-top: 2px; color: var(--violet); }
.start-help p { margin: 0; color: var(--muted-strong); font-size: var(--text-sm); line-height: 1.7; }
.start-form-card { padding: 32px; border-radius: var(--radius-lg); box-shadow: var(--shadow-sm); }
.start-form-head { align-items: flex-start; gap: 16px; margin-bottom: 24px; padding-bottom: 20px; font-size: var(--text-xs); }
.start-form-head h3 { margin: 8px 0 0; color: var(--ink); font-size: 22px; }
.start-step { letter-spacing: 0; }
.start-form-card .field { margin-bottom: 22px; }
.start-form-card .field textarea { min-height: 144px; font-size: var(--text-md); }
.start-form-card .field input, .start-form-card .field select { font-size: var(--text-sm); }
.start-character-count { justify-self: end; color: var(--muted); font-size: var(--text-xs); font-weight: 400; }
.start-field-error { color: var(--rose); font-size: var(--text-xs); font-weight: 500; }
.start-form-card [aria-invalid="true"] { border-color: var(--rose); }
.start-example-heading { margin: 0 0 10px; color: var(--muted); font-size: var(--text-xs); }
.example-prompt-row { display: grid; gap: 8px; margin: 0 0 24px; }
.example-prompt-row button { display: flex; align-items: flex-start; gap: 8px; min-height: 38px; padding: 9px 12px; border-color: var(--line); border-radius: 8px; font-size: var(--text-xs); color: var(--muted-strong); text-align: left; line-height: 1.6; }
.example-prompt-row button svg { flex-shrink: 0; margin-top: 3px; color: var(--violet); }
.example-prompt-row button:hover { border-color: var(--violet); background: var(--violet-mist); }
.start-form-grid { gap: 16px; }
.ratio-picker { gap: 12px; margin-bottom: 24px; }
.ratio-picker > span { font-size: var(--text-sm); }
.ratio-picker > div { display: grid; grid-template-columns: repeat(5,minmax(0,1fr)); gap: 8px; }
.ratio-picker button { min-width: 0; min-height: 108px; gap: 8px; padding: 14px 4px 10px; border-radius: var(--radius-sm); }
.ratio-picker button.active { border-color: var(--violet); box-shadow: inset 0 0 0 1px var(--violet); color: var(--violet-strong); }
.ratio-picker strong { font-size: var(--text-xs); }
.ratio-picker small { font-size: var(--text-xs); }
.start-button { min-height: 48px; gap: 10px; padding: 12px 16px; background: var(--violet); border-radius: var(--radius-sm); font-size: var(--text-md); box-shadow: var(--shadow-sm); }
.start-button:disabled { opacity: .6; cursor: wait; }
.start-cost { margin-top: 14px; font-size: var(--text-xs); color: var(--muted); }
.form-error { padding: 12px; font-size: var(--text-sm); }
@media (max-width: 1100px) {
  .wizard-start { grid-template-columns: 1fr; gap: 28px; }
  .wizard-start-copy { position: static; padding-top: 0; }
  .wizard-start-copy h2 br { display: none; }
  .wizard-start-copy > p:not(.eyebrow) { max-width: 760px; }
  .start-notes { grid-template-columns: repeat(4,1fr); max-width: none; gap: 12px; margin-top: 24px; }
  .start-notes > div { grid-template-columns: 32px 1fr; gap: 8px; border: 0; }
  .start-notes small { grid-column: 1/-1; }
  .start-help { margin-top: 12px; }
}
@media (max-width: 600px) {
  .wizard-start { padding-top: 0; }
  .wizard-start-copy h2 { font-size: 30px; }
  .wizard-start-copy > p:not(.eyebrow) { font-size: var(--text-sm); }
  .start-form-card { padding: 22px 18px; border-radius: var(--radius-md); }
  .start-notes { grid-template-columns: repeat(2,1fr); gap: 8px 20px; }
  .start-form-grid { grid-template-columns: 1fr; gap: 0; }
  .ratio-picker > div { grid-template-columns: repeat(3,minmax(0,1fr)); }
  .start-form-head { flex-wrap: wrap; }
}
</style>
