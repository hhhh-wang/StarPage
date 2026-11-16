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
const nameInput = ref<HTMLInputElement | null>(null);
const imagePreview = ref<LibraryCharacter | null>(null);
const imageFailed = ref(false);
const imageFilter = ref("all");
const generationTarget = ref<LibraryCharacter | null>(null);
const generationEstimate = ref<JobEstimate | null>(null);
const estimateLoading = ref(false);
const estimateError = ref("");
const activeJob = ref<Job | null>(null);
const reconnecting = ref(false);
const search = ref("");
const activeCategory = ref("全部");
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
const form = reactive({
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
});
const retryForm = reactive({ name: "", category: "原创角色", role: "", age: "", gender: "", appearance: "", style: "柔光水彩", prompt: "", refImageUrl: "", actions: [] as string[], expressions: [] as string[] });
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
const hasFilters = computed(() => Boolean(search.value.trim()) || activeCategory.value !== "全部" || imageFilter.value !== "all");

const categories = computed(() => ["全部", ...Array.from(new Set(characters.value.map((character) => character.category)))]);
const filtered = computed(() => {
  const query = search.value.trim().toLowerCase();
  return characters.value.filter((character) => {
    if (activeCategory.value !== "全部" && character.category !== activeCategory.value) return false;
    if (imageFilter.value === "ready" && !character.imageUrl) return false;
    if (imageFilter.value === "empty" && character.imageUrl) return false;
    if (query && !`${character.name} ${character.role} ${character.appearance}`.toLowerCase().includes(query)) return false;
    return true;
  });
});
const categoryCount = computed(() => new Set(characters.value.map((character) => character.category)).size);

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
    if (!categories.value.includes(activeCategory.value)) activeCategory.value = "全部";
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
  motionError.value = "";
  try {
    const result = await api.get<typeof motionCatalog.value>("/api/v1/catalog/character-motion");
    if (scopeActive(scope)) motionCatalog.value = result;
  } catch (error) { if (scopeActive(scope)) motionError.value = formatApiError(error); }
}

function upsert(character: LibraryCharacter) {
  loadVersion++; loading.value = false;
  characters.value = [character, ...characters.value.filter((item) => item.id !== character.id)];
}

function recordFailure(error: unknown) {
  const message = formatApiError(error);
  uncertain.value = !(error instanceof ApiError) || error.commitUnconfirmed;
  actionError.value = message + (uncertain.value ? " 请先刷新角色列表核对，避免重复提交。" : "");
  return actionError.value;
}

function clearFilters() { search.value = ""; activeCategory.value = "全部"; imageFilter.value = "all"; }

function toggleMotion(key: "actions" | "expressions", item: string) {
  if (form[key].includes(item)) form[key] = form[key].filter((value) => value !== item);
  else if (form[key].length < 4) form[key] = [...form[key], item];
}

function openCreate() {
  if (blocked.value) return;
  formError.value = "";
  editingID.value = "";
  editingVersion.value = undefined;
  Object.assign(form, {
    name: "",
    category: "原创角色",
    role: "",
    age: "",
    gender: "",
    appearance: "",
    style: "柔光水彩",
    prompt: "",
    refImageUrl: "",
    actions: [],
    expressions: [],
  });
  editorOpen.value = true;
}

function openEdit(character: LibraryCharacter) {
  if (blocked.value) return;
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
  } catch (error) { if (scopeActive(scope) && version === worksVersion) worksError.value = formatApiError(error); }
  finally { if (scopeActive(scope) && version === worksVersion) worksLoading.value = false; }
}

async function addToWork() {
  if (!selectedCharacter.value || !selectedWorkID.value || blocked.value) return;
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
  Object.assign(retryForm, { name: "", category: "原创角色", role: "", age: "", gender: "", appearance: "", style: "柔光水彩", prompt: "", refImageUrl: "", actions: [], expressions: [] });
  if (contentAction.hasOriginalBody && retryHasCharacterInput.value) Object.assign(retryForm, { ...form, actions: [...form.actions], expressions: [...form.expressions] });
  contentRetryError.value = "";
  contentReentry.value = true;
}

function toggleRetryMotion(key: "actions" | "expressions", item: string) {
  if (retryForm[key].includes(item)) retryForm[key] = retryForm[key].filter((value) => value !== item);
  else if (retryForm[key].length < 4) retryForm[key] = [...retryForm[key], item];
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

function dateLabel(value: string) {
  if (!Number.isFinite(new Date(value).getTime())) return "时间未知";
  return new Intl.DateTimeFormat("zh-CN", { month: "short", day: "numeric" }).format(new Date(value));
}

watch(imagePreview, () => { imageFailed.value = false; });
watch(() => [session.user?.id, session.generation], () => {
  accountEpoch++; loadVersion++; historyVersion++; worksVersion++; estimateVersion++;
  watcher?.cancel(); watcher = null;
  characters.value = []; works.value = []; historyVersions.value = [];
  loading.value = false; historyLoading.value = false; worksLoading.value = false; estimateLoading.value = false;
  saving.value = false; adding.value = false; deletingID.value = ""; duplicatingID.value = ""; restoringVersionID.value = ""; generatingID.value = "";
  editorOpen.value = false; useOpen.value = false; historyOpen.value = false; contentReentry.value = false;
  editingID.value = ""; editingVersion.value = undefined; selectedCharacter.value = null; selectedWorkID.value = ""; historyCharacter.value = null;
  imagePreview.value = null; generationTarget.value = null; generationEstimate.value = null; activeJob.value = null; reconnecting.value = false; uncertain.value = false;
  worksPage.value = 1; worksTotal.value = 0; worksSearch.value = ""; search.value = ""; activeCategory.value = "全部"; imageFilter.value = "all";
  loadError.value = ""; actionError.value = ""; formError.value = ""; historyError.value = ""; worksError.value = ""; useError.value = ""; estimateError.value = ""; contentRetryError.value = "";
  Object.assign(form, { name: "", category: "原创角色", role: "", age: "", gender: "", appearance: "", style: "柔光水彩", prompt: "", refImageUrl: "", actions: [], expressions: [] });
  Object.assign(retryForm, { name: "", category: "原创角色", role: "", age: "", gender: "", appearance: "", style: "柔光水彩", prompt: "", refImageUrl: "", actions: [], expressions: [] });
  contentAction.restore();
  void load(); void loadMotion();
}, { flush: "sync" });
onMounted(() => { contentAction.restore(); void load(); void loadMotion(); });
onBeforeUnmount(() => { disposed = true; accountEpoch++; loadVersion++; historyVersion++; worksVersion++; estimateVersion++; watcher?.cancel(); contentAction.reset(); });
</script>

<template>
  <div class="roles-view">
    <section class="roles-hero">
      <div class="roles-hero-copy">
        <p class="eyebrow">角色与形象</p>
        <h2>保存角色设定，<em>让故事延续。</em></h2>
        <p>整理外观、动作和参考形象，将角色加入不同作品。每次编辑和生成都能在版本历史中回看。</p>
        <div class="roles-hero-actions"><button class="primary-button" :disabled="blocked" @click="openCreate"><AppIcon name="plus" :size="16" /> 创建角色</button><button class="secondary-button" :disabled="loading || busy" @click="load"><AppIcon name="refresh" :size="16" />刷新列表</button><RouterLink class="secondary-button" to="/create/book">新建星页</RouterLink></div>
      </div>
      <div class="roles-hero-card">
        <AppIcon name="users" :size="36" /><strong>我的角色库</strong>
        <div class="roles-hero-stats"><div><strong>{{ loading || loadError ? '—' : characters.length }}</strong><span>位角色</span></div><div><strong>{{ loading || loadError ? '—' : categoryCount }}</strong><span>个类别</span></div><div><strong>{{ loading || loadError ? '—' : characters.reduce((sum, item) => sum + item.useCount, 0) }}</strong><span>处作品引用</span></div></div>
      </div>
    </section>

    <div class="roles-toolbar">
      <div class="category-tabs" role="group" aria-label="角色类别"><button v-for="category in categories" :key="category" :aria-pressed="activeCategory === category" :class="{ active: activeCategory === category }" @click="activeCategory = category">{{ category }}</button></div>
      <div class="roles-filters"><label class="search-field"><AppIcon name="search" :size="18" /><input v-model="search" type="search" aria-label="搜索角色名称、身份或外观" placeholder="搜索名称、身份或外观" /></label><select v-model="imageFilter" aria-label="角色形象筛选"><option value="all">全部形象</option><option value="ready">已有形象</option><option value="empty">尚无形象</option></select></div>
    </div>
    <div class="roles-list-meta"><span>{{ loading ? '正在读取角色…' : `${filtered.length} 位角色` }}</span><button v-if="hasFilters" class="text-button" @click="clearFilters">清除筛选</button></div>
    <div v-if="loadError" class="role-feedback" role="alert"><span>{{ loadError }}{{ characters.length ? '，下方保留上次加载的内容。' : '' }}</span><button class="secondary-button" :disabled="loading || busy" @click="load">重新加载</button></div>
    <div v-if="actionError" class="role-feedback" role="alert"><span>{{ actionError }}</span><button v-if="uncertain" class="secondary-button" :disabled="loading || busy" @click="load">核对最新列表</button><button v-if="reconnecting" class="secondary-button" :disabled="busy" @click="reconnectPortrait">重新连接任务</button></div>
    <div v-if="activeJob" class="role-task-banner" role="status"><span>{{ activeJob.stage || '形象生成任务' }}</span><b>{{ activeJob.progress }}%</b><RouterLink :to="{ path: '/jobs', query: { job: activeJob.id } }">任务详情 <AppIcon name="chevron-right" :size="16" /></RouterLink></div>

    <div v-if="loading" class="character-library-grid" aria-busy="true">
      <div v-for="i in 6" :key="i" class="library-character-card skeleton-card"><div class="skeleton library-character-art" /><div class="skeleton line" /></div>
    </div>
    <div v-else-if="filtered.length" class="character-library-grid">
      <article v-for="character in filtered" :key="character.id" class="library-character-card">
        <div class="library-character-art">
          <button class="portrait-preview" :aria-label="`预览 ${character.name} 的形象`" :disabled="!character.imageUrl" @click="imagePreview = character"><img v-if="character.imageUrl" v-media-src="character.imageUrl" :alt="character.name" loading="lazy" /><span v-else>{{ character.name.slice(0,1) }}</span></button>
          <span class="character-category-pill">{{ character.category }}</span>
          <span v-if="generatingID === character.id" class="character-generating"><AppIcon name="refresh" class="spin" :size="18" /> 正在生成</span>
        </div>
        <div class="library-character-copy">
          <div class="library-character-name"><div><h3 :title="character.name">{{ character.name }}</h3><p>{{ character.role || character.appearance || "还没有填写角色描述" }}</p></div><button class="icon-button" :disabled="blocked" :aria-label="`编辑 ${character.name}`" @click="openEdit(character)"><AppIcon name="edit" :size="17" /></button></div>
          <div class="library-character-meta"><span>{{ character.age || "年龄未定" }}</span><span>{{ character.style }}</span><span v-if="character.expressions?.length">{{ character.expressions.slice(0, 2).join(" / ") }}</span><time>{{ dateLabel(character.createdAt) }}</time></div>
          <div class="library-character-actions"><button @click="generatePortrait(character)" :disabled="blocked"><AppIcon :name="generatingID === character.id ? 'refresh' : 'wand'" :size="16" :class="{ spin: generatingID === character.id }" /> 生成形象</button><button :disabled="blocked" @click="openUse(character)">加入作品</button><button @click="openHistory(character)"><AppIcon name="clock" :size="16" /> 版本 {{ character.version || 1 }}</button><button class="danger" :disabled="blocked" :aria-label="`删除 ${character.name}`" @click="confirmDelete(character)"><AppIcon name="trash" :size="16" /></button></div>
        </div>
      </article>
    </div>
    <div v-else-if="!loadError" class="empty-state roles-empty"><span class="empty-orb"><AppIcon name="users" :size="23" /></span><strong>{{ hasFilters ? "没有找到匹配的角色" : "角色库还没有角色" }}</strong><p>{{ hasFilters ? '试试其他关键词、类别或形象状态。' : '从外观、身份和一个标志性细节开始建立角色。' }}</p><button v-if="hasFilters" class="secondary-button" @click="clearFilters">清除筛选</button><button v-else class="primary-button" :disabled="blocked" @click="openCreate">创建第一个角色</button></div>

    <AppModal :open="editorOpen" :title="editingID ? '编辑角色设定' : '创建一个新角色'" :closable="!saving" width="880px" @close="editorOpen = false">
      <div v-if="formError" class="role-feedback" role="alert"><span>{{ formError }}</span><button v-if="uncertain" class="secondary-button" :disabled="loading" @click="load">核对角色列表</button></div>
      <div class="character-editor-layout">
        <div class="character-editor-preview">
          <div><img v-if="editingCharacter?.imageUrl" v-media-src="editingCharacter.imageUrl" :alt="form.name" /><span v-else>{{ form.name.slice(0, 1) || "?" }}</span><small>保存设定后可单独生成形象</small></div>
          <p>建议固定发型、服装与标志性物件。参考图应主体清晰、避免多人混杂。</p>
        </div>
        <fieldset class="character-editor-form" :disabled="saving || uncertain || contentAction.blocked">
          <div class="field-row"><label class="field"><span>角色名称 <small>必填</small></span><input ref="nameInput" v-model="form.name" maxlength="30" placeholder="例如：小满" /></label><label class="field"><span>类别</span><select v-model="form.category"><option v-if="!categoryOptions.includes(form.category)">{{ form.category }}</option><option v-for="category in categoryOptions" :key="category">{{ category }}</option></select></label></div>
          <label class="field"><span>故事中的身份</span><input v-model="form.role" placeholder="例如：云朵邮局的小邮递员" /></label>
          <div class="field-row"><label class="field"><span>年龄</span><input v-model="form.age" placeholder="8 岁" /></label><label class="field"><span>性别</span><input v-model="form.gender" placeholder="不限定" /></label></div>
          <label class="field"><span>外观描述</span><textarea v-model="form.appearance" rows="3" placeholder="脸型、发型、服装、标志性小物件……" /></label>
          <label class="field"><span>风格</span><select v-model="form.style"><option v-if="!styleOptions.includes(form.style)">{{ form.style }}</option><option v-for="style in styleOptions" :key="style">{{ style }}</option></select></label>
          <label class="field"><span>参考图地址 <small>选填</small></span><input v-model="form.refImageUrl" placeholder="粘贴素材库中的参考图地址" /><small class="field-hint">可在素材库预览图片并复制地址。</small></label>
          <label class="field"><span>生成提示词</span><textarea v-model="form.prompt" rows="3" placeholder="补充气质、光线、构图、画面细节" /></label>
          <div v-if="motionError" class="role-feedback" role="alert"><span>动作目录未加载：{{ motionError }}</span><button class="text-button" type="button" @click="loadMotion">重试</button></div>
          <div class="character-motion-picker"><span>常用动作 <small>{{ form.actions.length }} / 4</small></span><div><button v-for="action in Array.from(new Set([...motionCatalog.actions, ...form.actions]))" :key="action" type="button" :aria-pressed="form.actions.includes(action)" :disabled="!form.actions.includes(action) && form.actions.length >= 4" :class="{ active: form.actions.includes(action) }" @click="toggleMotion('actions', action)">{{ action }}</button></div></div>
          <div class="character-motion-picker"><span>表情库 <small>{{ form.expressions.length }} / 4</small></span><div><button v-for="expression in Array.from(new Set([...motionCatalog.expressions, ...form.expressions]))" :key="expression" type="button" :aria-pressed="form.expressions.includes(expression)" :disabled="!form.expressions.includes(expression) && form.expressions.length >= 4" :class="{ active: form.expressions.includes(expression) }" @click="toggleMotion('expressions', expression)">{{ expression }}</button></div></div>
        </fieldset>
      </div>
      <template #footer><button class="secondary-button" :disabled="saving" @click="editorOpen = false">取消</button><button class="primary-button" :disabled="blocked" @click="saveCharacter">{{ saving ? "保存中…" : "保存角色" }}</button></template>
    </AppModal>

    <AppModal :open="useOpen" title="把角色加入作品" :closable="!adding" width="640px" @close="useOpen = false">
      <div v-if="selectedCharacter" class="use-character-summary"><img v-if="selectedCharacter.imageUrl" v-media-src="selectedCharacter.imageUrl" :alt="selectedCharacter.name" /><div><strong>{{ selectedCharacter.name }}</strong><p>保留当前形象与设定，同一角色重复加入不会创建副本。</p></div></div>
      <div v-if="useError" class="role-feedback" role="alert"><span>{{ useError }}</span><button v-if="uncertain" class="text-button" :disabled="loading" @click="load">核对角色列表</button></div>
      <form class="role-work-search" @submit.prevent="worksPage = 1; loadWorks()"><input v-model="worksSearch" aria-label="搜索目标作品" placeholder="搜索星页名称" :disabled="adding" /><button class="secondary-button" :disabled="worksLoading || adding">搜索</button></form>
      <p v-if="worksLoading" class="small-empty" role="status">正在加载作品…</p>
      <div v-else-if="worksError" class="role-feedback" role="alert"><span>{{ worksError }}</span><button class="secondary-button" @click="loadWorks">重试</button></div>
      <div v-else-if="works.length" class="role-work-list"><label v-for="work in works" :key="work.id" :class="{ selected: selectedWorkID === work.id }"><input v-model="selectedWorkID" type="radio" name="role-work" :value="work.id" :disabled="adding" /><span><strong>{{ work.title }}</strong><small>{{ work.pageCount }} 页 · {{ work.status === 'published' ? '已发布' : '草稿' }}</small></span></label></div>
      <p v-else class="small-empty">{{ worksSearch ? '没有匹配的星页作品，请换个关键词。' : '还没有可加入的星页，请先创建作品。' }}</p>
      <div v-if="worksTotal > 12" class="role-pagination"><span>第 {{ worksPage }} / {{ Math.ceil(worksTotal / 12) }} 页</span><button class="ghost-button" :disabled="worksLoading || worksPage === 1 || adding" @click="worksPage--; loadWorks()">上一页</button><button class="ghost-button" :disabled="worksLoading || worksPage >= Math.ceil(worksTotal / 12) || adding" @click="worksPage++; loadWorks()">下一页</button></div>
      <template #footer><button class="secondary-button" :disabled="adding" @click="useOpen = false">取消</button><button class="primary-button" :disabled="!selectedWorkID || blocked || worksLoading" @click="addToWork">{{ adding ? '加入中…' : '加入作品' }}</button></template>
    </AppModal>

    <AppModal :open="historyOpen" title="角色版本历史" :subtitle="historyCharacter?.name" :closable="!restoringVersionID && !duplicatingID" width="800px" @close="historyOpen = false">
      <div v-if="historyLoading" class="character-version-list"><div v-for="index in 3" :key="index" class="character-version-skeleton skeleton" /></div>
      <div v-else-if="historyError" class="role-feedback" role="alert"><span>{{ historyError }}</span><button class="secondary-button" :disabled="busy" @click="historyCharacter && openHistory(historyCharacter)">重试</button><button v-if="uncertain" class="secondary-button" :disabled="busy || loading" @click="load">核对当前角色</button></div>
      <div v-else-if="historyVersions.length" class="character-version-list">
        <article v-for="version in historyVersions" :key="version.id" class="character-version-row">
          <span class="character-version-badge">v{{ version.version }}</span>
          <img v-if="version.snapshot.imageUrl" class="role-version-image" v-media-src="version.snapshot.imageUrl" :alt="version.snapshot.name" loading="lazy" />
          <div>
            <strong>{{ version.label }}</strong>
            <p>{{ version.snapshot.name }} · {{ version.snapshot.role || version.snapshot.appearance || "未填写身份" }}</p>
            <small>{{ version.snapshot.appearance || "未填写外观描述" }}</small>
          </div>
          <time>{{ dateLabel(version.createdAt) }}</time>
          <button class="secondary-button small" :disabled="blocked" @click="restoreVersion(version)">
            <AppIcon name="refresh" :size="13" /> {{ restoringVersionID === version.id ? "恢复中" : "恢复" }}
          </button>
        </article>
      </div>
      <div v-else class="small-empty">该角色还没有历史版本。</div>
      <div class="character-version-note"><AppIcon name="shield" :size="15" /><p>恢复会追加一个新版本，原设定和形象继续保留；已加入作品的角色不会自动替换。</p></div>
      <template #footer>
        <button class="secondary-button" :disabled="blocked" @click="historyCharacter && duplicateCharacter(historyCharacter)">
          <AppIcon name="copy" :size="14" /> {{ duplicatingID ? "复制中…" : "复制当前角色" }}
        </button>
        <button class="primary-button" :disabled="Boolean(restoringVersionID || duplicatingID)" @click="historyOpen = false">完成</button>
      </template>
    </AppModal>
    <AppModal :open="Boolean(generationTarget)" title="生成角色形象" width="520px" @close="generationTarget = null; estimateVersion++">
      <div class="portrait-review"><p>为「{{ generationTarget?.name }}」生成新形象。当前形象会保留在角色历史中，已加入作品的角色不自动替换。</p><p v-if="estimateLoading" role="status">正在计算积分…</p><div v-else-if="estimateError" class="role-feedback" role="alert"><span>{{ estimateError }}</span><button class="secondary-button" @click="estimatePortrait">重新预估</button></div><dl v-else-if="generationEstimate"><div><dt>本次预扣</dt><dd>{{ generationEstimate.cost }} 积分</dd></div><div><dt>可用余额</dt><dd>{{ generationEstimate.balance }} 积分</dd></div></dl><p v-if="generationEstimate && !generationEstimate.canRun" class="role-feedback">{{ generationEstimate.blockedReason || '当前余额不足' }}</p></div>
      <template #footer><button class="secondary-button" @click="generationTarget = null">取消</button><button class="primary-button" :disabled="estimateLoading || !generationEstimate?.canRun || blocked" @click="confirmPortrait">确认生成</button></template>
    </AppModal>
    <AppModal :open="Boolean(imagePreview)" :title="imagePreview?.name || '角色形象'" width="800px" @close="imagePreview = null"><p v-if="imageFailed" class="role-feedback" role="alert">图片暂时无法读取，请稍后重试。</p><img v-else class="role-image-preview" v-media-src="imagePreview?.imageUrl" :alt="imagePreview?.name" @error="imageFailed = true" /></AppModal>
    <ContentRecovery :open="contentAction.needsCheck && !contentReentry" :busy="contentAction.checking" :retry-busy="contentAction.submitting" :error="contentAction.error" :can-retry="contentAction.canRetry" :has-original-body="contentAction.hasOriginalBody" :can-abandon="contentAction.canAbandon" @inspect="inspectContentOperation" @retry="retryContentOperation()" @edit="editOriginalOperation" @abandon="abandonContentOperation" />
    <AppModal :open="contentReentry && Boolean(contentAction.pending)" title="重新填写原角色操作" :closable="!contentAction.submitting" width="720px" @close="contentReentry = false">
      <p class="field-hint">沿用上次选择的角色、历史版本和目标作品。原操作标识与原版本保持一致；重新填写的内容不同会提示冲突，请继续查询原结果。</p>
      <div v-if="contentRetryError" class="role-feedback" role="alert">{{ contentRetryError }}</div>
      <fieldset v-if="retryHasCharacterInput" class="character-editor-form" :disabled="contentAction.submitting">
        <template v-for="field in retryTextFields" :key="field.key"><label v-if="retryFields.includes(field.key)" class="field"><span>{{ field.label }}</span><input v-model="retryForm[field.key]" :aria-label="field.label" :maxlength="field.key === 'name' ? 30 : undefined" /></label></template>
        <label v-if="retryFields.includes('appearance')" class="field"><span>原外观描述</span><textarea v-model="retryForm.appearance" rows="3" aria-label="原外观描述" /></label>
        <label v-if="retryFields.includes('prompt')" class="field"><span>原生成提示词</span><textarea v-model="retryForm.prompt" rows="3" aria-label="原生成提示词" /></label>
        <div v-if="retryFields.includes('actions')" class="character-motion-picker"><span>原常用动作 <small>{{ retryForm.actions.length }} / 4</small></span><div><button v-for="action in Array.from(new Set([...motionCatalog.actions, ...retryForm.actions]))" :key="action" type="button" :aria-pressed="retryForm.actions.includes(action)" :class="{ active: retryForm.actions.includes(action) }" :disabled="!retryForm.actions.includes(action) && retryForm.actions.length >= 4" @click="toggleRetryMotion('actions', action)">{{ action }}</button></div></div>
        <div v-if="retryFields.includes('expressions')" class="character-motion-picker"><span>原表情 <small>{{ retryForm.expressions.length }} / 4</small></span><div><button v-for="expression in Array.from(new Set([...motionCatalog.expressions, ...retryForm.expressions]))" :key="expression" type="button" :aria-pressed="retryForm.expressions.includes(expression)" :class="{ active: retryForm.expressions.includes(expression) }" :disabled="!retryForm.expressions.includes(expression) && retryForm.expressions.length >= 4" @click="toggleRetryMotion('expressions', expression)">{{ expression }}</button></div></div>
      </fieldset>
      <p v-else class="field-hint">本次操作无需重填角色设定。确认继续后会显式重试原操作，不会新建其他请求。</p>
      <template #footer><button class="secondary-button" :disabled="contentAction.submitting" @click="contentReentry = false">返回核对</button><button class="primary-button" :disabled="!contentAction.canRetry || contentAction.submitting" @click="retryContentOperation(true)">{{ contentAction.submitting ? '正在提交原请求…' : '使用原请求重试' }}</button></template>
    </AppModal>
  </div>
</template>

<style scoped src="./roles/library.css"></style>
