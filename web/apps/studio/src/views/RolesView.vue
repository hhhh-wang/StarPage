<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, reactive, ref, watch } from "vue";
import { ApiError, formatApiError } from "@starpage/api-client";

import AppIcon from "../components/AppIcon.vue";
import AppModal from "../components/AppModal.vue";
import ContentRecovery from "../components/ContentRecovery.vue";
import { api } from "../lib/api";
import { useContentOperations, type ContentReceipt } from "../lib/content-operations";
import { watchJob, type JobWatcher } from "../lib/jobs";
import { useSessionStore } from "../stores/session";
import { useToastStore } from "../stores/toast";
import type { CharacterVersion, Job, JobEstimate, LibraryCharacter, Work, WorkList } from "../types";

const session = useSessionStore();
const toast = useToastStore();
const contentAction = reactive(useContentOperations({ userID: () => session.user?.id, generation: () => session.generation, storageID: "library" }));
const contentReentry = ref(false);
const contentRetryError = ref("");
const characters = ref<LibraryCharacter[]>([]);
const works = ref<Work[]>([]);
const motionCatalog = ref<{ actions: string[]; expressions: string[] }>({ actions: [], expressions: [] });
const motionLoading = ref(false);
const loading = ref(true);
const loadError = ref("");
const actionError = ref("");
const formError = ref("");
const motionError = ref("");
const historyError = ref("");
const worksError = ref("");
const worksLoading = ref(false);
const worksPage = ref(1);
const worksTotal = ref(0);
const worksSearch = ref("");
const useError = ref("");
const adding = ref(false);
const deletingID = ref("");
const uncertain = ref(false);
const searchInput = ref<HTMLInputElement | null>(null);
const nameInput = ref<HTMLInputElement | null>(null);
const formAlert = ref<HTMLElement | null>(null);
const imagePreview = ref<LibraryCharacter | null>(null);
const imageFailed = ref(false);
const failedPortraits = reactive(new Set<string>());
const imageFilter = ref("all");
const generationTarget = ref<LibraryCharacter | null>(null);
const generationEstimate = ref<JobEstimate | null>(null);
const estimateLoading = ref(false);
const estimateError = ref("");
const activeJob = ref<Job | null>(null);
const reconnecting = ref(false);
const search = ref("");
const activeCategory = ref<string | null>(null);
const editorOpen = ref(false);
const editingID = ref("");
const editingVersion = ref<string | undefined>();
const generatingID = ref("");
const useOpen = ref(false);
const selectedCharacter = ref<LibraryCharacter | null>(null);
const selectedWorkID = ref("");
const historyOpen = ref(false);
const historyLoading = ref(false);
const historyCharacter = ref<LibraryCharacter | null>(null);
const historyVersions = ref<CharacterVersion[]>([]);
const restoringVersionID = ref("");
const duplicatingID = ref("");
const saving = ref(false);

function newCharacterForm() {
  return {
    name: "",
    category: "原创角色",
    role: "",
    age: "",
    gender: "",
    appearance: "",
    style: "柔光水彩",
    prompt: "",
    refImageUrl: "",
    actions: [] as string[],
    expressions: [] as string[],
  };
}

const form = reactive(newCharacterForm());
const retryForm = reactive(newCharacterForm());
const motionGroups = [
  { key: "actions", label: "常用动作", retryLabel: "原常用动作" },
  { key: "expressions", label: "表情库", retryLabel: "原表情" },
] as const;
const workStatusLabels: Record<string, string> = { draft: "草稿", pending: "审核中", published: "已发布", rejected: "需修改" };
const retryFields = computed(() => contentAction.pending?.fields || []);
const retryHasCharacterInput = computed(() => ["create_library_character", "patch_library_character"].includes(contentAction.pending?.operation || ""));
const retryTextFields = [{ key: "name", label: "原角色名称" }, { key: "category", label: "原类别" }, { key: "role", label: "原故事身份" }, { key: "age", label: "原年龄" }, { key: "gender", label: "原性别" }, { key: "style", label: "原画风" }, { key: "refImageUrl", label: "原参考图地址" }] as const;
let watcher: JobWatcher | null = null;
let loadVersion = 0;
let historyVersion = 0;
let worksVersion = 0;
let estimateVersion = 0;
let disposed = false;
let accountEpoch = 0;
const currentScope = () => `${session.user?.id || ""}:${session.generation || 0}:${accountEpoch}`;
const scopeActive = (scope: string) => !disposed && scope === currentScope();
const busy = computed(() => saving.value || adding.value || Boolean(generatingID.value || duplicatingID.value || deletingID.value || restoringVersionID.value));
const blocked = computed(() => busy.value || contentAction.blocked || uncertain.value || reconnecting.value);
const editingCharacter = computed(() => characters.value.find((item) => item.id === editingID.value));
const styleOptions = ["柔光水彩", "东方手绘", "暖色手绘", "剪纸拼贴", "电影感插画"];
const categoryOptions = ["原创角色", "主角", "伙伴", "配角", "幻想生物"];
const hasFilters = computed(() => Boolean(search.value.trim()) || activeCategory.value !== null || imageFilter.value !== "all");

const categories = computed(() => Array.from(new Set(characters.value.map((character) => character.category))));
const totalUses = computed(() => characters.value.reduce((sum, character) => sum + character.useCount, 0));
watch(categories, (options) => {
  if (activeCategory.value !== null && !options.includes(activeCategory.value)) activeCategory.value = null;
});
const filtered = computed(() => {
  const query = search.value.trim().toLowerCase();
  return characters.value.filter((character) => {
    if (activeCategory.value !== null && character.category !== activeCategory.value) return false;
    if (imageFilter.value === "ready" && !character.imageUrl) return false;
    if (imageFilter.value === "empty" && character.imageUrl) return false;
    if (query && !`${character.name} ${character.role} ${character.appearance}`.toLowerCase().includes(query)) return false;
    return true;
  });
});
const characterDetails = computed(() => {
  const character = imagePreview.value;
  if (!character) return [];
  return [
    { label: "故事身份", value: character.role },
    { label: "年龄", value: character.age },
    { label: "性别", value: character.gender },
    { label: "外观描述", value: character.appearance },
    { label: "风格", value: character.style },
    { label: "常用动作", value: character.actions?.join("、") },
    { label: "表情", value: character.expressions?.join("、") },
    { label: "生成提示词", value: character.prompt },
    { label: "创建时间", value: dateLabel(character.createdAt) },
  ].filter((field) => field.value);
});

async function load() {
  if (disposed || busy.value || contentAction.submitting || !session.user?.id) return;
  const version = ++loadVersion;
  const scope = currentScope();
  loading.value = true;
  loadError.value = "";
  try {
    const characterList = await api.get<LibraryCharacter[]>("/api/v1/characters");
    if (!scopeActive(scope) || version !== loadVersion) return;
    characters.value = characterList;
    const previewID = imagePreview.value?.id;
    if (previewID) imagePreview.value = characterList.find((character) => character.id === previewID) ?? null;
    failedPortraits.clear();
    if (uncertain.value) actionError.value = "最新角色列表已加载，请核对上次操作的结果。";
    uncertain.value = false;
  } catch (error) {
    if (scopeActive(scope) && version === loadVersion) loadError.value = formatApiError(error);
  } finally {
    if (scopeActive(scope) && version === loadVersion) loading.value = false;
  }
}

async function loadMotion() {
  const scope = currentScope();
  motionLoading.value = true;
  motionError.value = "";
  try {
    const result = await api.get<typeof motionCatalog.value>("/api/v1/catalog/character-motion");
    if (scopeActive(scope)) motionCatalog.value = result;
  } catch (error) {
    if (scopeActive(scope)) motionError.value = formatApiError(error);
  } finally {
    if (scopeActive(scope)) motionLoading.value = false;
  }
}

function upsert(character: LibraryCharacter) {
  loadVersion++; loading.value = false;
  failedPortraits.delete(character.id);
  characters.value = [character, ...characters.value.filter((item) => item.id !== character.id)];
}

function recordFailure(error: unknown) {
  const message = formatApiError(error);
  uncertain.value = !(error instanceof ApiError) || error.commitUnconfirmed;
  actionError.value = message + (uncertain.value ? " 请先刷新角色列表核对，避免重复提交。" : "");
  return actionError.value;
}

function clearFilters(focusSearch = false) {
  search.value = "";
  activeCategory.value = null;
  imageFilter.value = "all";
  if (focusSearch) searchInput.value?.focus();
}

function motionOptions(key: "actions" | "expressions", selected: string[]) {
  return Array.from(new Set([...motionCatalog.value[key], ...selected]));
}

function toggleMotion(key: "actions" | "expressions", item: string, target = form) {
  if (target[key].includes(item)) target[key] = target[key].filter((value) => value !== item);
  else if (target[key].length < 4) target[key] = [...target[key], item];
}

function openCreate() {
  if (blocked.value) return;
  formError.value = "";
  editingID.value = "";
  editingVersion.value = undefined;
  Object.assign(form, newCharacterForm());
  editorOpen.value = true;
}

function openEdit(character: LibraryCharacter) {
  if (blocked.value) return;
  imagePreview.value = null;
  formError.value = "";
  editingID.value = character.id;
  editingVersion.value = character.updatedAt;
  Object.assign(form, {
    name: character.name,
    category: character.category,
    role: character.role,
    age: character.age,
    gender: character.gender,
    appearance: character.appearance,
    style: character.style,
    prompt: character.prompt,
    refImageUrl: character.refImageUrl || "",
    actions: [...(character.actions || [])],
    expressions: [...(character.expressions || [])],
  });
  editorOpen.value = true;
}

async function saveCharacter() {
  if (blocked.value) return;
  formError.value = "";
  if (!form.name.trim()) {
    formError.value = "请填写角色名称。";
    nameInput.value?.focus();
    return;
  }
  saving.value = true;
  const scope = currentScope(), id = editingID.value, expectedUpdatedAt = editingVersion.value;
  loadVersion++; loading.value = false;
  const payload = { ...form, actions: [...form.actions], expressions: [...form.expressions] };
  try {
    const result = await contentAction.start(id ? { operation: "patch_library_character", path: `/api/v1/characters/${encodeURIComponent(id)}`, method: "PATCH", characterId: id, expectedUpdatedAt } : { operation: "create_library_character", path: "/api/v1/characters", method: "POST" }, payload);
    if (!scopeActive(scope)) return;
    if (!result?.libraryCharacter) { formError.value = contentAction.error; return; }
    upsert(result.libraryCharacter);
    editorOpen.value = false;
    toast.success("角色设定已保存");
  } catch (error) {
    if (scopeActive(scope)) formError.value = formatApiError(error);
  } finally {
    if (scopeActive(scope)) saving.value = false;
  }
}

async function openHistory(character: LibraryCharacter) {
  const version = ++historyVersion;
  const scope = currentScope();
  historyCharacter.value = character;
  historyVersions.value = [];
  historyOpen.value = true;
  historyLoading.value = true;
  historyError.value = "";
  try {
    const result = await api.get<CharacterVersion[]>(`/api/v1/characters/${character.id}/versions`);
    if (scopeActive(scope) && version === historyVersion) historyVersions.value = result;
  } catch (error) {
    if (scopeActive(scope) && version === historyVersion) historyError.value = formatApiError(error);
  } finally {
    if (scopeActive(scope) && version === historyVersion) historyLoading.value = false;
  }
}

async function restoreVersion(version: CharacterVersion) {
  if (!historyCharacter.value || blocked.value) return;
  if (!window.confirm(`恢复「${historyCharacter.value.name}」到版本 ${version.version}？当前设定会先保留为历史版本。`)) return;
  const scope = currentScope(), character = historyCharacter.value;
  restoringVersionID.value = version.id;
  try {
    const result = await contentAction.start({ operation: "restore_library_character", path: `/api/v1/characters/${encodeURIComponent(character.id)}/versions/${encodeURIComponent(version.id)}/restore`, method: "POST", characterId: character.id, versionId: version.id, expectedUpdatedAt: character.updatedAt });
    if (!scopeActive(scope)) return;
    const restored = result?.libraryCharacter;
    if (!restored) { historyError.value = contentAction.error; return; }
    upsert(restored);
    historyCharacter.value = restored;
    toast.success(`已恢复到版本 ${version.version}`);
    await openHistory(restored);
  } catch (error) {
    if (scopeActive(scope)) historyError.value = formatApiError(error);
  } finally {
    if (scopeActive(scope)) restoringVersionID.value = "";
  }
}

async function duplicateCharacter(character: LibraryCharacter) {
  if (blocked.value) return;
  const scope = currentScope();
  duplicatingID.value = character.id;
  try {
    const result = await contentAction.start({ operation: "duplicate_library_character", path: `/api/v1/characters/${encodeURIComponent(character.id)}/duplicate`, method: "POST", characterId: character.id, expectedUpdatedAt: character.updatedAt });
    if (!scopeActive(scope)) return;
    const duplicate = result?.libraryCharacter;
    if (!duplicate) { historyError.value = contentAction.error; return; }
    upsert(duplicate);
    toast.success(`已复制为「${duplicate.name}」`);
  } catch (error) {
    if (scopeActive(scope)) historyError.value = formatApiError(error);
  } finally {
    if (scopeActive(scope)) duplicatingID.value = "";
  }
}

async function generatePortrait(character: LibraryCharacter) {
  if (blocked.value) return;
  generationTarget.value = character;
  await estimatePortrait();
}

function closePortraitEstimate() {
  estimateVersion++;
  generationTarget.value = null;
  generationEstimate.value = null;
  estimateLoading.value = false;
  estimateError.value = "";
}

function portraitPrompt(character: LibraryCharacter) {
  return `${character.name}。${character.appearance}。${(character.actions || []).join("、")}。${(character.expressions || []).join("、")}。${character.prompt}`;
}

async function estimatePortrait() {
  if (!generationTarget.value) return;
  const version = ++estimateVersion;
  const scope = currentScope();
  estimateLoading.value = true; estimateError.value = ""; generationEstimate.value = null;
  const character = generationTarget.value;
  try {
    const result = await api.post<JobEstimate>("/api/v1/jobs/estimate", { capability: "character", prompt: portraitPrompt(character), parameters: { characterId: character.id, style: character.style, ratio: "1:1" } });
    if (scopeActive(scope) && version === estimateVersion) generationEstimate.value = result;
  } catch (error) { if (scopeActive(scope) && version === estimateVersion) estimateError.value = formatApiError(error); }
  finally { if (scopeActive(scope) && version === estimateVersion) estimateLoading.value = false; }
}

async function confirmPortrait() {
  const character = generationTarget.value;
  if (!character || blocked.value || estimateLoading.value || !generationEstimate.value?.canRun) return;
  const scope = currentScope();
  generationTarget.value = null;
  generatingID.value = character.id;
  actionError.value = ""; activeJob.value = null;
  try {
    const job = await api.post<Job>(`/api/v1/characters/${character.id}/generate`, {
      prompt: portraitPrompt(character),
      style: character.style,
    });
    if (!scopeActive(scope)) return;
    activeJob.value = job;
    await observePortrait(job.id, character.id);
  } catch (error) {
    if (scopeActive(scope)) recordFailure(error);
  } finally { if (scopeActive(scope)) generatingID.value = ""; }
}

async function observePortrait(jobID: string, characterID: string) {
  const scope = currentScope();
  generatingID.value = characterID; reconnecting.value = false;
  actionError.value = "";
  watcher?.cancel();
  const currentWatcher = watchJob(jobID, (progress) => { if (scopeActive(scope)) activeJob.value = progress; });
  watcher = currentWatcher;
  try {
    await currentWatcher.promise;
    if (!scopeActive(scope)) return;
    generatingID.value = "";
    await load();
    if (!scopeActive(scope)) return;
    if (loadError.value) actionError.value = "形象生成已结束，但角色列表未能刷新，请重试加载。";
    else toast.success("角色形象已更新并保存版本");
    try { await session.refreshProfile(); } catch { if (scopeActive(scope)) toast.info("形象已生成，积分余额暂未刷新。"); }
  } catch (error) {
    if (!scopeActive(scope)) return;
    actionError.value = formatApiError(error);
    reconnecting.value = activeJob.value?.status !== "failed" && activeJob.value?.status !== "canceled";
  } finally { if (scopeActive(scope) && watcher === currentWatcher) { generatingID.value = ""; watcher = null; } }
}

async function reconnectPortrait() {
  if (!activeJob.value || generatingID.value) return;
  const parameters = activeJob.value.input?.parameters as Record<string, unknown> | undefined;
  const id = typeof parameters?.characterId === "string" ? parameters.characterId : "";
  if (!id) { actionError.value = "请到任务中心按任务 ID 查询此次生成。"; return; }
  await observePortrait(activeJob.value.id, id);
}

async function confirmDelete(character: LibraryCharacter) {
  if (blocked.value || !window.confirm(`删除角色「${character.name}」及其角色库历史？正在被作品使用的角色不能删除。`)) return;
  const scope = currentScope();
  deletingID.value = character.id; actionError.value = "";
  loadVersion++; loading.value = false;
  try {
    const result = await contentAction.start({ operation: "delete_library_character", path: `/api/v1/characters/${encodeURIComponent(character.id)}`, method: "DELETE", characterId: character.id, expectedUpdatedAt: character.updatedAt });
    if (!scopeActive(scope)) return;
    if (!result) { actionError.value = contentAction.error; return; }
    characters.value = characters.value.filter((item) => item.id !== character.id);
    toast.success("角色已删除");
  } catch (error) { if (scopeActive(scope)) actionError.value = formatApiError(error); }
  finally { if (scopeActive(scope)) deletingID.value = ""; }
}

async function openUse(character: LibraryCharacter) {
  if (blocked.value) return;
  imagePreview.value = null;
  selectedCharacter.value = character;
  selectedWorkID.value = ""; worksSearch.value = ""; worksPage.value = 1; useError.value = "";
  useOpen.value = true;
  await loadWorks();
}

async function loadWorks() {
  if (disposed || adding.value || !session.user?.id) return;
  const version = ++worksVersion;
  const scope = currentScope();
  worksLoading.value = true; worksError.value = "";
  try {
    const result = await api.get<WorkList>("/api/v1/works", { type: "book", q: worksSearch.value.trim(), page: worksPage.value, pageSize: 12 });
    if (!scopeActive(scope) || version !== worksVersion) return;
    works.value = result.items.filter((work) => work.type === "book");
    worksTotal.value = result.total;
    if (!works.value.some((work) => work.id === selectedWorkID.value)) selectedWorkID.value = "";
  } catch (error) {
    if (scopeActive(scope) && version === worksVersion) {
      selectedWorkID.value = "";
      worksError.value = formatApiError(error);
    }
  } finally {
    if (scopeActive(scope) && version === worksVersion) worksLoading.value = false;
  }
}

async function addToWork() {
  if (!selectedCharacter.value || !selectedWorkID.value || blocked.value || worksLoading.value || worksError.value) return;
  const scope = currentScope(), character = selectedCharacter.value, workID = selectedWorkID.value;
  const expectedUpdatedAt = works.value.find((work) => work.id === workID)?.updatedAt;
  adding.value = true; useError.value = "";
  try {
    const result = await contentAction.start({ operation: "use_library_character", path: `/api/v1/characters/${encodeURIComponent(character.id)}/use`, method: "POST", characterId: character.id, workId: workID, expectedUpdatedAt }, { workId: workID });
    if (!scopeActive(scope)) return;
    if (!result?.character) { useError.value = contentAction.error; return; }
    useOpen.value = false;
    toast.success("角色已加入作品");
    adding.value = false;
    await load();
  } catch (error) {
    if (scopeActive(scope)) useError.value = formatApiError(error);
  } finally { if (scopeActive(scope)) adding.value = false; }
}

function applyContentReceipt(receipt: ContentReceipt) {
  if (receipt.libraryCharacter) upsert(receipt.libraryCharacter);
  if (receipt.operation === "delete_library_character") characters.value = characters.value.filter((character) => character.id !== receipt.characterId);
  editorOpen.value = false; useOpen.value = false; contentReentry.value = false;
  formError.value = ""; useError.value = ""; actionError.value = ""; historyError.value = ""; contentRetryError.value = "";
  if (historyCharacter.value?.id === receipt.characterId && receipt.libraryCharacter) historyCharacter.value = receipt.libraryCharacter;
  if (receipt.operation === "delete_library_character" && historyCharacter.value?.id === receipt.characterId) { historyOpen.value = false; historyCharacter.value = null; historyVersions.value = []; }
}

async function inspectContentOperation() {
  const scope = currentScope();
  const receipt = await contentAction.inspect();
  if (!scopeActive(scope) || !receipt) return;
  applyContentReceipt(receipt);
  toast.success("原角色操作已确认");
  await load();
}

function editOriginalOperation() {
  if (!contentAction.canRetry || !contentAction.pending) return;
  Object.assign(retryForm, newCharacterForm());
  if (contentAction.hasOriginalBody && retryHasCharacterInput.value) Object.assign(retryForm, { ...form, actions: [...form.actions], expressions: [...form.expressions] });
  contentRetryError.value = "";
  contentReentry.value = true;
}

async function retryContentOperation(reentered = false) {
  if (!contentAction.canRetry) return;
  if (reentered && retryHasCharacterInput.value && retryFields.value.includes("name") && !retryForm.name.trim()) { contentRetryError.value = "请重新填写原角色名称。"; return; }
  const scope = currentScope();
  const body = reentered ? retryHasCharacterInput.value ? { ...retryForm, actions: [...retryForm.actions], expressions: [...retryForm.expressions] } : {} : undefined;
  const receipt = await contentAction.retryOriginal(body);
  if (!scopeActive(scope)) return;
  if (!receipt) { contentRetryError.value = contentAction.error; return; }
  applyContentReceipt(receipt);
  toast.success("原角色操作已确认");
  await load();
}

function abandonContentOperation() {
  if (!contentAction.canAbandon || !window.confirm("只清除本页的恢复标识，服务器上的原操作仍可能完成。确认已核对当前角色后放弃本地恢复？")) return;
  if (contentAction.abandon()) { contentReentry.value = false; contentRetryError.value = ""; editorOpen.value = false; void load(); }
}

const roleDate = new Intl.DateTimeFormat("zh-CN", {
  year: "numeric", month: "short", day: "numeric", hour: "2-digit", minute: "2-digit",
});

function dateLabel(value: string) {
  const date = new Date(value);
  return Number.isFinite(date.getTime()) ? roleDate.format(date) : "时间未知";
}

watch(imagePreview, () => { imageFailed.value = false; });
watch(formError, (message) => {
  if (message) formAlert.value?.scrollIntoView({ block: "nearest" });
}, { flush: "post" });
watch(() => [session.user?.id, session.generation], () => {
  accountEpoch++; loadVersion++; historyVersion++; worksVersion++; estimateVersion++;
  watcher?.cancel(); watcher = null;
  characters.value = []; works.value = []; historyVersions.value = [];
  failedPortraits.clear();
  motionCatalog.value = { actions: [], expressions: [] };
  loading.value = false; historyLoading.value = false; worksLoading.value = false; estimateLoading.value = false;
  saving.value = false; adding.value = false; deletingID.value = ""; duplicatingID.value = ""; restoringVersionID.value = ""; generatingID.value = "";
  editorOpen.value = false; useOpen.value = false; historyOpen.value = false; contentReentry.value = false;
  editingID.value = ""; editingVersion.value = undefined; selectedCharacter.value = null; selectedWorkID.value = ""; historyCharacter.value = null;
  imagePreview.value = null; generationTarget.value = null; generationEstimate.value = null; activeJob.value = null; reconnecting.value = false; uncertain.value = false;
  worksPage.value = 1; worksTotal.value = 0; worksSearch.value = ""; clearFilters();
  loadError.value = ""; actionError.value = ""; formError.value = ""; historyError.value = ""; worksError.value = ""; useError.value = ""; estimateError.value = ""; contentRetryError.value = "";
  Object.assign(form, newCharacterForm());
  Object.assign(retryForm, newCharacterForm());
  contentAction.restore();
  void load(); void loadMotion();
}, { flush: "sync" });
onMounted(() => { contentAction.restore(); void load(); void loadMotion(); });
onBeforeUnmount(() => { disposed = true; accountEpoch++; loadVersion++; historyVersion++; worksVersion++; estimateVersion++; watcher?.cancel(); contentAction.reset(); });
</script>

<template>
  <div class="roles-view">
    <header class="roles-heading">
      <div>
        <h2>我的角色库</h2>
        <div v-if="characters.length" class="roles-summary">
          <span><b>{{ characters.length }}</b> 位角色</span>
          <span><b>{{ categories.length }}</b> 个类别</span>
          <span><b>{{ totalUses }}</b> 处作品引用</span>
        </div>
      </div>
      <div class="roles-heading-actions">
        <RouterLink class="secondary-button" to="/create/book"><AppIcon name="book" :size="17" />新建星页</RouterLink>
        <button class="primary-button" :disabled="blocked" @click="openCreate">
          <AppIcon name="plus" :size="18" />创建角色
        </button>
      </div>
    </header>

    <div class="roles-toolbar">
      <div class="category-tabs" role="group" aria-label="角色类别">
        <button :aria-pressed="activeCategory === null" :class="{ active: activeCategory === null }" @click="activeCategory = null">全部</button>
        <button
          v-for="category in categories" :key="category"
          :aria-pressed="activeCategory === category" :class="{ active: activeCategory === category }"
          @click="activeCategory = category"
        >{{ category || "未分类" }}</button>
      </div>
      <div class="roles-filters">
        <label class="search-field">
          <AppIcon name="search" :size="17" />
          <input ref="searchInput" v-model="search" type="search" aria-label="搜索角色名称、身份或外观" placeholder="搜索名称、身份或外观" />
        </label>
        <select v-model="imageFilter" aria-label="角色形象筛选">
          <option value="all">全部形象</option>
          <option value="ready">已有形象</option>
          <option value="empty">尚无形象</option>
        </select>
        <button class="icon-button" aria-label="刷新列表" title="刷新列表" :disabled="loading || busy" @click="load">
          <AppIcon name="refresh" :size="17" :class="{ spin: loading }" />
        </button>
      </div>
    </div>
    <div v-if="loading || hasFilters" class="roles-list-meta">
      <span role="status">{{ loading ? "正在读取角色…" : `找到 ${filtered.length} 位角色` }}</span>
      <button v-if="hasFilters && (filtered.length || loadError)" class="text-button" @click="clearFilters(true)">清除筛选</button>
    </div>

    <div v-if="loadError" class="role-feedback" role="alert">
      <span>{{ loadError }}{{ characters.length ? "，下方保留上次加载的内容。" : "" }}</span>
      <button class="secondary-button" :disabled="loading || busy" @click="load">重新加载</button>
    </div>
    <div v-if="actionError" class="role-feedback" role="alert">
      <span>{{ actionError }}</span>
      <button v-if="uncertain" class="secondary-button" :disabled="loading || busy" @click="load">核对最新列表</button>
      <button v-else-if="reconnecting" class="secondary-button" :disabled="busy" @click="reconnectPortrait">重新连接任务</button>
      <button v-else class="icon-button" aria-label="关闭提示" @click="actionError = ''"><AppIcon name="close" :size="16" /></button>
    </div>
    <div v-if="activeJob" class="role-task-banner" role="status">
      <span>{{ activeJob.stage || "形象生成任务" }}</span>
      <progress aria-label="形象生成进度" :value="activeJob.progress" max="100" />
      <b>{{ activeJob.progress }}%</b>
      <RouterLink :to="{ path: '/jobs', query: { job: activeJob.id } }">任务详情 <AppIcon name="chevron-right" :size="16" /></RouterLink>
    </div>

    <div v-if="loading" class="character-library-grid" aria-busy="true" aria-label="正在读取角色">
      <div v-for="i in 4" :key="i" class="skeleton-card" aria-hidden="true">
        <div class="skeleton library-character-art" />
        <div class="library-character-copy">
          <div class="skeleton line short" /><div class="skeleton line" /><div class="skeleton line" />
        </div>
      </div>
    </div>
    <div v-else-if="filtered.length" class="character-library-grid">
      <article v-for="character in filtered" :key="character.id" class="library-character-card">
        <div class="library-character-art">
          <button
            class="portrait-preview"
            :aria-label="character.imageUrl ? `预览 ${character.name} 的形象` : `查看 ${character.name} 的角色设定`"
            @click="imagePreview = character"
          >
            <img
              v-if="character.imageUrl && !failedPortraits.has(character.id)"
              v-media-src="character.imageUrl" :alt="character.name" loading="lazy"
              @error="failedPortraits.add(character.id)"
            />
            <span v-else class="role-placeholder">
              <AppIcon :name="character.imageUrl ? 'image' : 'user'" :size="34" />
              {{ character.imageUrl ? "图片暂时无法读取" : "尚无形象" }}
            </span>
            <span class="portrait-hint"><AppIcon name="eye" :size="16" />查看设定</span>
          </button>
          <span v-if="generatingID === character.id" class="role-generating" role="status">
            <AppIcon name="refresh" class="spin" :size="16" />正在生成
          </span>
        </div>
        <div class="library-character-copy">
          <div class="library-character-name">
            <h3 :title="character.name">{{ character.name }}</h3>
            <button class="icon-button" :disabled="blocked" :aria-label="`编辑 ${character.name}`" title="编辑角色设定" @click="openEdit(character)">
              <AppIcon name="edit" :size="16" />
            </button>
            <button class="icon-button danger" :disabled="blocked" :aria-label="`删除 ${character.name}`" title="删除角色" @click="confirmDelete(character)">
              <AppIcon :name="deletingID === character.id ? 'refresh' : 'trash'" :class="{ spin: deletingID === character.id }" :size="16" />
            </button>
          </div>
          <p class="role-description">
            <template v-if="character.age">{{ character.age }} · </template>{{ character.role || character.appearance || "还没有填写角色描述" }}
          </p>
          <div class="library-character-meta">
            <span class="role-category">{{ character.category || "未分类" }}</span>
            <span v-if="character.style">{{ character.style }}</span>
            <button class="text-button" title="角色版本历史" @click="openHistory(character)">
              <AppIcon name="clock" :size="15" />版本 {{ character.version || 1 }}
            </button>
          </div>
          <div class="library-character-actions">
            <button :disabled="blocked" @click="generatePortrait(character)"><AppIcon name="wand" :size="16" />生成形象</button>
            <button :disabled="blocked" @click="openUse(character)"><AppIcon name="book" :size="16" />加入作品</button>
          </div>
        </div>
      </article>
    </div>
    <div v-else-if="!loadError && hasFilters" class="empty-state roles-empty">
      <AppIcon name="search" :size="28" />
      <strong>没有找到匹配的角色</strong>
      <p>试试其他关键词、类别或形象状态。</p>
      <button class="secondary-button" @click="clearFilters(true)">清除筛选</button>
    </div>
    <div v-else-if="!loadError" class="roles-empty roles-first">
      <div class="roles-illustration" aria-hidden="true" />
      <div>
        <strong>角色库还没有角色</strong>
        <p>先写下名字和外观特征，保存后就能生成形象，加入不同的星页作品。</p>
        <button class="primary-button" :disabled="blocked" @click="openCreate">
          <AppIcon name="plus" :size="17" />创建第一个角色
        </button>
      </div>
    </div>

    <AppModal :open="Boolean(imagePreview)" :title="imagePreview?.name || '角色形象'" width="960px" @close="imagePreview = null">
      <template #header><h2 class="role-dialog-heading">{{ imagePreview?.name || "角色形象" }}</h2></template>
      <div v-if="imagePreview" class="role-detail">
        <div class="role-detail-art">
          <div v-if="imageFailed" class="role-placeholder" role="alert">
            <span>图片暂时无法读取，请稍后重试。</span>
            <button class="secondary-button" @click="imageFailed = false">重新加载</button>
          </div>
          <img
            v-else-if="imagePreview.imageUrl" class="role-image-preview"
            v-media-src="imagePreview.imageUrl" :alt="imagePreview.name"
            @error="imageFailed = true" @load="imagePreview && failedPortraits.delete(imagePreview.id)"
          />
          <span v-else class="role-placeholder"><AppIcon name="user" :size="36" />尚无形象</span>
        </div>
        <div>
          <div class="role-detail-meta">
            <strong>{{ imagePreview.category || "未分类" }}</strong>
            <span>版本 {{ imagePreview.version || 1 }}</span>
            <span>{{ imagePreview.useCount }} 处作品引用</span>
          </div>
          <dl class="role-detail-fields">
            <div v-for="field in characterDetails" :key="field.label">
              <dt>{{ field.label }}</dt>
              <dd>{{ field.value }}</dd>
            </div>
          </dl>
        </div>
      </div>
      <template #footer>
        <button class="secondary-button" :disabled="blocked" @click="imagePreview && openEdit(imagePreview)">编辑角色设定</button>
        <button class="primary-button" :disabled="blocked" @click="imagePreview && openUse(imagePreview)">加入作品</button>
      </template>
    </AppModal>

    <AppModal
      :open="editorOpen" :title="editingID ? '编辑角色设定' : '创建一个新角色'"
      :closable="!saving" width="920px" @close="editorOpen = false"
    >
      <div v-if="formError" ref="formAlert" class="role-feedback role-form-error" role="alert">
        <span>{{ formError }}</span>
        <button v-if="uncertain" class="secondary-button" :disabled="loading" @click="load">核对角色列表</button>
      </div>
      <form id="role-editor" class="character-editor-layout" novalidate @submit.prevent="saveCharacter">
        <aside class="role-editor-guide">
          <div v-if="!editingID" class="roles-illustration" aria-hidden="true" />
          <img
            v-else-if="editingCharacter?.imageUrl && !failedPortraits.has(editingID)"
            v-media-src="editingCharacter.imageUrl" :alt="editingCharacter.name"
            @error="failedPortraits.add(editingID)"
          />
          <span v-else class="role-placeholder">
            <AppIcon name="user" :size="30" />{{ editingCharacter?.imageUrl ? "图片暂时无法读取" : "尚无形象" }}
          </span>
          <div>
            <strong>{{ editingID ? "当前形象" : "设计角色" }}</strong>
            <p>写清发型、服装和随身物件。参考图尽量选背景简洁、主体清晰的单人画面。</p>
            <p>保存设定后可单独生成形象，生成前会显示所需积分。</p>
          </div>
        </aside>
        <fieldset class="character-editor-form" :disabled="saving || uncertain || contentAction.blocked">
          <div class="field-row">
            <label class="field">
              <span>角色名称 <small>必填 · {{ form.name.length }} / 30</small></span>
              <input
                ref="nameInput" v-model="form.name" required maxlength="30" aria-label="角色名称"
                :aria-invalid="Boolean(formError && !form.name.trim())" placeholder="例如：小满"
              />
            </label>
            <label class="field">
              <span>类别</span>
              <select v-model="form.category">
                <option v-if="!categoryOptions.includes(form.category)">{{ form.category }}</option>
                <option v-for="category in categoryOptions" :key="category">{{ category }}</option>
              </select>
            </label>
          </div>
          <div class="field-row role-identity">
            <label class="field"><span>故事中的身份</span><input v-model="form.role" placeholder="例如：云朵邮局的小邮递员" /></label>
            <label class="field"><span>年龄</span><input v-model="form.age" placeholder="8 岁" /></label>
            <label class="field"><span>性别</span><input v-model="form.gender" placeholder="不限定" /></label>
          </div>
          <label class="field">
            <span>外观描述</span>
            <textarea v-model="form.appearance" rows="3" placeholder="脸型、发型、发色、服装、标志性小物件……" />
          </label>
          <div class="field-row role-reference">
            <label class="field">
              <span>风格</span>
              <select v-model="form.style">
                <option v-if="!styleOptions.includes(form.style)">{{ form.style }}</option>
                <option v-for="style in styleOptions" :key="style">{{ style }}</option>
              </select>
            </label>
            <label class="field">
              <span>参考图地址 <small>选填</small></span>
              <input v-model="form.refImageUrl" placeholder="粘贴素材库中的参考图地址" />
              <small class="field-hint">可在素材库预览图片并复制地址。</small>
            </label>
          </div>
          <label class="field">
            <span>生成提示词</span>
            <textarea v-model="form.prompt" rows="3" placeholder="补充气质、光线、构图、画面细节" />
          </label>
          <p v-if="motionLoading" class="field-hint" role="status">正在读取动作和表情…</p>
          <div v-else-if="motionError" class="role-feedback" role="alert">
            <span>动作目录未加载：{{ motionError }}</span>
            <button class="text-button" type="button" @click="loadMotion">重试</button>
          </div>
          <div v-for="group in motionGroups" :key="group.key" class="character-motion-picker" role="group" :aria-label="group.label">
            <span>{{ group.label }} <small>{{ form[group.key].length }} / 4</small></span>
            <div v-if="motionCatalog[group.key].length || form[group.key].length">
              <button
                v-for="item in motionOptions(group.key, form[group.key])" :key="item" type="button"
                :aria-pressed="form[group.key].includes(item)" :class="{ active: form[group.key].includes(item) }"
                :disabled="!form[group.key].includes(item) && form[group.key].length >= 4"
                @click="toggleMotion(group.key, item)"
              >
                <AppIcon v-if="form[group.key].includes(item)" name="check" :size="14" />{{ item }}
              </button>
            </div>
            <small v-else-if="!motionLoading && !motionError">暂无可选项</small>
          </div>
        </fieldset>
      </form>
      <template #footer>
        <button class="secondary-button" :disabled="saving" @click="editorOpen = false">取消</button>
        <button class="primary-button" type="submit" form="role-editor" :disabled="blocked">{{ saving ? "保存中…" : "保存角色" }}</button>
      </template>
    </AppModal>

    <AppModal :open="useOpen" title="把角色加入作品" :closable="!adding" width="640px" @close="useOpen = false">
      <div v-if="selectedCharacter" class="use-character-summary">
        <img
          v-if="selectedCharacter.imageUrl && !failedPortraits.has(selectedCharacter.id)"
          v-media-src="selectedCharacter.imageUrl" :alt="selectedCharacter.name"
        />
        <div>
          <strong>{{ selectedCharacter.name }}</strong>
          <p>保留当前形象与设定，同一角色重复加入不会创建副本。</p>
        </div>
      </div>
      <div v-if="useError" class="role-feedback" role="alert">
        <span>{{ useError }}</span>
        <button v-if="uncertain" class="text-button" :disabled="loading" @click="load">核对角色列表</button>
      </div>
      <form class="role-work-search" @submit.prevent="worksPage = 1; loadWorks()">
        <input v-model="worksSearch" aria-label="搜索目标作品" placeholder="搜索星页名称" :disabled="adding" />
        <button class="secondary-button" :disabled="worksLoading || adding">搜索</button>
      </form>
      <p v-if="worksLoading" class="small-empty" role="status">正在加载作品…</p>
      <div v-else-if="worksError" class="role-feedback" role="alert">
        <span>{{ worksError }}</span><button class="secondary-button" @click="loadWorks">重试</button>
      </div>
      <div v-else-if="works.length" class="role-work-list" role="radiogroup" aria-label="目标作品">
        <label v-for="work in works" :key="work.id" :class="{ selected: selectedWorkID === work.id }">
          <input v-model="selectedWorkID" type="radio" name="role-work" :value="work.id" :disabled="adding" />
          <span>
            <strong>{{ work.title }}</strong>
            <small>{{ work.pageCount }} 页 · {{ workStatusLabels[work.status] || work.status }}</small>
          </span>
        </label>
      </div>
      <p v-else class="small-empty" role="status">
        {{ worksSearch ? "没有匹配的星页作品，请换个关键词。" : "还没有可加入的星页，请先创建作品。" }}
      </p>
      <div v-if="worksTotal > 12 && !worksError && !worksLoading" class="role-pagination">
        <span>第 {{ worksPage }} / {{ Math.ceil(worksTotal / 12) }} 页</span>
        <button class="ghost-button" :disabled="worksPage === 1 || adding" @click="worksPage--; loadWorks()">上一页</button>
        <button class="ghost-button" :disabled="worksPage >= Math.ceil(worksTotal / 12) || adding" @click="worksPage++; loadWorks()">下一页</button>
      </div>
      <template #footer>
        <button class="secondary-button" :disabled="adding" @click="useOpen = false">取消</button>
        <button class="primary-button" :disabled="!selectedWorkID || blocked || worksLoading || Boolean(worksError)" @click="addToWork">
          {{ adding ? "加入中…" : "加入作品" }}
        </button>
      </template>
    </AppModal>

    <AppModal
      :open="historyOpen" title="角色版本历史" :closable="!restoringVersionID && !duplicatingID"
      width="800px" @close="historyOpen = false"
    >
      <template #header>
        <div class="role-dialog-heading">
          <h2>角色版本历史</h2>
          <p>{{ historyCharacter?.name }}</p>
        </div>
      </template>
      <div v-if="historyLoading" class="character-version-list" aria-busy="true" aria-label="正在读取角色历史">
        <div v-for="index in 3" :key="index" class="character-version-skeleton skeleton" />
      </div>
      <div v-else-if="historyError" class="role-feedback" role="alert">
        <span>{{ historyError }}</span>
        <button class="secondary-button" :disabled="busy" @click="historyCharacter && openHistory(historyCharacter)">重试</button>
        <button v-if="uncertain" class="secondary-button" :disabled="busy || loading" @click="load">核对当前角色</button>
      </div>
      <div v-else-if="historyVersions.length" class="character-version-list">
        <article v-for="version in historyVersions" :key="version.id" class="character-version-row">
          <img
            v-if="version.snapshot.imageUrl" class="role-version-image"
            v-media-src="version.snapshot.imageUrl" :alt="version.snapshot.name" loading="lazy"
          />
          <span v-else class="role-version-image"><AppIcon name="user" :size="24" /></span>
          <div class="role-version-details">
            <strong>版本 {{ version.version }}<template v-if="version.label"> · {{ version.label }}</template></strong>
            <p>{{ version.snapshot.name }} · {{ version.snapshot.role || "未填写身份" }}</p>
            <small>{{ version.snapshot.appearance || "未填写外观描述" }}</small>
            <time :datetime="version.createdAt">{{ dateLabel(version.createdAt) }}</time>
          </div>
          <button class="secondary-button" :disabled="blocked" @click="restoreVersion(version)">
            <AppIcon name="refresh" :size="15" :class="{ spin: restoringVersionID === version.id }" />
            {{ restoringVersionID === version.id ? "恢复中" : "恢复" }}
          </button>
        </article>
      </div>
      <div v-else class="small-empty">该角色还没有历史版本。</div>
      <div class="character-version-note">
        <AppIcon name="shield" :size="17" />
        <p>恢复会追加一个新版本，原设定和形象继续保留。已加入作品的角色不会自动替换。</p>
      </div>
      <template #footer>
        <button class="secondary-button" :disabled="blocked" @click="historyCharacter && duplicateCharacter(historyCharacter)">
          <AppIcon name="copy" :size="16" />{{ duplicatingID ? "复制中…" : "复制当前角色" }}
        </button>
        <button class="primary-button" :disabled="Boolean(restoringVersionID || duplicatingID)" @click="historyOpen = false">完成</button>
      </template>
    </AppModal>

    <AppModal :open="Boolean(generationTarget)" title="生成角色形象" width="520px" @close="closePortraitEstimate">
      <div v-if="generationTarget" class="portrait-review">
        <div class="use-character-summary">
          <img
            v-if="generationTarget.imageUrl && !failedPortraits.has(generationTarget.id)"
            v-media-src="generationTarget.imageUrl" :alt="generationTarget.name"
          />
          <div>
            <strong>{{ generationTarget.name }}</strong>
            <p>{{ generationTarget.style }} · 1:1</p>
          </div>
        </div>
        <p>新形象会保存到版本历史。已加入作品的角色不会自动替换。</p>
        <p v-if="estimateLoading" role="status">正在计算积分…</p>
        <div v-else-if="estimateError" class="role-feedback" role="alert">
          <span>{{ estimateError }}</span><button class="secondary-button" @click="estimatePortrait">重新预估</button>
        </div>
        <dl v-else-if="generationEstimate">
          <div><dt>本次预扣</dt><dd>{{ generationEstimate.cost }} 积分</dd></div>
          <div><dt>可用余额</dt><dd>{{ generationEstimate.balance }} 积分</dd></div>
        </dl>
        <p v-if="generationEstimate && !generationEstimate.canRun" class="role-feedback" role="alert">
          {{ generationEstimate.blockedReason || "当前余额不足" }}
        </p>
      </div>
      <template #footer>
        <button class="secondary-button" @click="closePortraitEstimate">取消</button>
        <button class="primary-button" :disabled="estimateLoading || !generationEstimate?.canRun || blocked" @click="confirmPortrait">确认生成</button>
      </template>
    </AppModal>

    <ContentRecovery
      :open="contentAction.needsCheck && !contentReentry"
      :busy="contentAction.checking" :retry-busy="contentAction.submitting" :error="contentAction.error"
      :can-retry="contentAction.canRetry" :has-original-body="contentAction.hasOriginalBody" :can-abandon="contentAction.canAbandon"
      @inspect="inspectContentOperation" @retry="retryContentOperation()" @edit="editOriginalOperation" @abandon="abandonContentOperation"
    />
    <AppModal
      :open="contentReentry && Boolean(contentAction.pending)" title="重新填写原角色操作"
      :closable="!contentAction.submitting" width="720px" @close="contentReentry = false"
    >
      <p class="role-retry-note">沿用上次选择的角色、历史版本和目标作品。原操作标识与原版本保持一致。重新填写的内容不同会提示冲突，请继续查询原结果。</p>
      <div v-if="contentRetryError" class="role-feedback" role="alert">{{ contentRetryError }}</div>
      <fieldset v-if="retryHasCharacterInput" class="character-editor-form" :disabled="contentAction.submitting">
        <template v-for="field in retryTextFields" :key="field.key">
          <label v-if="retryFields.includes(field.key)" class="field">
            <span>{{ field.label }}</span>
            <input v-model="retryForm[field.key]" :aria-label="field.label" :maxlength="field.key === 'name' ? 30 : undefined" />
          </label>
        </template>
        <label v-if="retryFields.includes('appearance')" class="field">
          <span>原外观描述</span><textarea v-model="retryForm.appearance" rows="3" aria-label="原外观描述" />
        </label>
        <label v-if="retryFields.includes('prompt')" class="field">
          <span>原生成提示词</span><textarea v-model="retryForm.prompt" rows="3" aria-label="原生成提示词" />
        </label>
        <div v-if="motionError && (retryFields.includes('actions') || retryFields.includes('expressions'))" class="role-feedback" role="alert">
          <span>动作目录未加载：{{ motionError }}</span>
          <button class="text-button" type="button" @click="loadMotion">重试</button>
        </div>
        <template v-for="group in motionGroups" :key="group.key">
          <div v-if="retryFields.includes(group.key)" class="character-motion-picker" role="group" :aria-label="group.retryLabel">
            <span>{{ group.retryLabel }} <small>{{ retryForm[group.key].length }} / 4</small></span>
            <div>
              <button
                v-for="item in motionOptions(group.key, retryForm[group.key])" :key="item" type="button"
                :aria-pressed="retryForm[group.key].includes(item)" :class="{ active: retryForm[group.key].includes(item) }"
                :disabled="!retryForm[group.key].includes(item) && retryForm[group.key].length >= 4"
                @click="toggleMotion(group.key, item, retryForm)"
              >
                <AppIcon v-if="retryForm[group.key].includes(item)" name="check" :size="14" />{{ item }}
              </button>
            </div>
          </div>
        </template>
      </fieldset>
      <p v-else class="role-retry-note">本次操作无需重填角色设定。确认继续后会显式重试原操作，不会新建其他请求。</p>
      <template #footer>
        <button class="secondary-button" :disabled="contentAction.submitting" @click="contentReentry = false">返回核对</button>
        <button class="primary-button" :disabled="!contentAction.canRetry || contentAction.submitting" @click="retryContentOperation(true)">
          {{ contentAction.submitting ? "正在提交原请求…" : "使用原请求重试" }}
        </button>
      </template>
    </AppModal>
  </div>
</template>

<style scoped src="./roles/library.css"></style>
