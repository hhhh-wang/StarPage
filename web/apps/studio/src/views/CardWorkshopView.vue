<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, reactive, ref, watch } from "vue";
import { onBeforeRouteLeave, onBeforeRouteUpdate, useRoute, useRouter } from "vue-router";
import { ApiError, formatApiError } from "@starpage/api-client";

import AppIcon from "../components/AppIcon.vue";
import AppModal from "../components/AppModal.vue";
import ContentRecovery from "../components/ContentRecovery.vue";
import { api, downloadPrivateFile } from "../lib/api";
import { useContentOperations, type ContentOperation, type ContentReceipt } from "../lib/content-operations";
import { watchJob, type JobWatcher } from "../lib/jobs";
import { useSessionStore } from "../stores/session";
import { useToastStore } from "../stores/toast";
import type { Artifact, CardItem, CardProject, CardTheme, Job, JobEstimate, Work, WorkDetail } from "../types";

const route = useRoute();
const router = useRouter();
const session = useSessionStore();
const toast = useToastStore();
const themes = ref<CardTheme[]>([]);
const project = ref<CardProject | null>(null);
const work = ref<Work | null>(null);
const loading = ref(true);
const loadError = ref("");
const createError = ref("");
const saveError = ref("");
const actionError = ref("");
const unconfirmed = ref(false);
const mutating = ref(false);
const generationTarget = ref<CardItem | null>(null);
const estimateLoading = ref(false);
const estimateError = ref("");
const estimate = ref<JobEstimate | null>(null);
const observationInterrupted = ref(false);
const creating = ref(false);
const saving = ref(false);
const exporting = ref(false);
const publishing = ref(false);
const generatingCardID = ref("");
const activeJob = ref<Job | null>(null);
const selectedIndex = ref(0);
const step = ref(2);
const cardFace = ref<"front" | "back">("front");
const dirty = ref(false);
const startForm = reactive({
  themeId: "cth-shanhai",
  name: "",
  description: "",
  cardCount: 12,
  mode: "preset",
});
let watcher: JobWatcher | null = null;
let applyingProject = false;
let saveFlight: Promise<void> | null = null;
let savedSet = "";
const savedCards = new Map<string, string>();
let loadVersion = 0;
let estimateVersion = 0;
let disposed = false;
const contentReentry = ref(false), retryingContent = ref(false), recoveryInputError = ref("");
const savePaused = ref(false);
let inspectingContent = false, locatingContent = false;
let submittedContent: { scope: string; operation: string; cardId?: string; snapshot?: string } | null = null;
const contentAction = reactive(useContentOperations({ userID: () => session.user?.id, generation: () => session.generation, storageID: "card-workshop", confirmed: acceptContentReceipt }));
const busy = computed(() => exporting.value || publishing.value || mutating.value || Boolean(generatingCardID.value));
const locked = computed(() => busy.value || unconfirmed.value || observationInterrupted.value || contentAction.blocked);
const inputLocked = computed(() => busy.value || unconfirmed.value || observationInterrupted.value || retryingContent.value || contentAction.checking || contentAction.needsCheck && !contentAction.submitting && !contentReentry.value);

const workID = computed(() => String(route.params.id || ""));
const selectedCard = computed(() => project.value?.cards[selectedIndex.value] || null);
const theme = computed(() => project.value?.theme || null);
const set = computed(() => project.value?.set || null);
const selectedTheme = computed(() => themes.value.find((item) => item.id === startForm.themeId) || themes.value[0] || null);
const readyCards = computed(() => project.value?.cards.filter((card) => card.imageUrl).length || 0);
const stepDefs = [
  { index: 1, label: "主题", hint: "世界与阵营", icon: "sparkles" },
  { index: 2, label: "套组", hint: "卡牌与数量", icon: "cards" },
  { index: 3, label: "卡牌", hint: "双面编辑", icon: "edit" },
];
const cardTypes = [
  { value: "role", label: "角色卡" },
  { value: "item", label: "道具卡" },
  { value: "scene", label: "场景卡" },
];
const rarities = ["SSR", "SR", "R"];
const roles = ["输出", "防御", "辅助", "干扰", "探索", "驻留"];

function applyProject(value: CardProject) {
  applyingProject = true;
  project.value = value;
  step.value = Math.min(3, Math.max(1, value.set.step || 2));
  selectedIndex.value = Math.min(selectedIndex.value, Math.max(0, value.cards.length - 1));
  dirty.value = false;
  savedSet = setSnapshot();
  savedCards.clear();
  value.cards.forEach((card) => savedCards.set(card.id, cardSnapshot(card)));
  applyingProject = false;
}

function setSnapshot() { return JSON.stringify({ name: project.value?.set.name, description: project.value?.set.description, step: step.value }); }
function cardSnapshot(card: CardItem) {
  return JSON.stringify({ type: card.type, name: card.name, title: card.title, rarity: card.rarity, role: card.role, cost: card.cost, attack: card.attack, health: card.health, element: card.element, skillName: card.skillName, skillDescription: card.skillDescription, backstory: card.backstory, backColor: card.backColor, backText: card.backText });
}
function hasChanges() { return Boolean(project.value && (setSnapshot() !== savedSet || project.value.cards.some((card) => cardSnapshot(card) !== savedCards.get(card.id)))); }

function cardScope() { return `${session.user?.id || ""}:${session.generation || 0}:${loadVersion}:${workID.value}`; }
function currentCardScope(scope: string) { return !disposed && scope === cardScope(); }

async function acceptContentReceipt(receipt: ContentReceipt) {
  if (receipt.operation === "create_card_set" || !receipt.workId || receipt.workId !== workID.value) return;
  const scope = cardScope();
  const [latest, detail] = await Promise.all([
    api.get<CardProject>(`/api/v1/cards/${receipt.workId}`),
    api.get<WorkDetail>(`/api/v1/works/${receipt.workId}`),
  ]);
  if (!currentCardScope(scope)) return;
  if (!project.value || latest.set.workId !== receipt.workId || detail.work.id !== receipt.workId || latest.set.ownerId !== session.user?.id) throw new Error("卡组原结果与当前资源不一致，请继续核对。");
  const original = submittedContent?.scope === scope && submittedContent.operation === receipt.operation ? submittedContent : null;
  const currentCard = receipt.cardId ? latest.cards.find(card => card.id === receipt.cardId) : undefined;
  const newer = receipt.operation === "patch_card_set" ? latest.set.updatedAt !== receipt.updatedAt : receipt.operation === "patch_card" ? currentCard?.updatedAt !== receipt.updatedAt : false;
  applyingProject = true;
  work.value = detail.work;
  project.value.set.updatedAt = latest.set.updatedAt;
  project.value.set.cardCount = latest.set.cardCount;
  const versions = new Map(latest.cards.map(card => [card.id, card.updatedAt]));
  for (const card of project.value.cards) if (versions.has(card.id)) card.updatedAt = versions.get(card.id)!;
  if (["add_card", "delete_card"].includes(receipt.operation)) {
    const drafts = new Map(project.value.cards.map(card => [card.id, card]));
    project.value.cards = latest.cards.map(card => drafts.has(card.id) ? { ...drafts.get(card.id)!, updatedAt: card.updatedAt } : card);
    for (const card of project.value.cards) if (!savedCards.has(card.id)) savedCards.set(card.id, cardSnapshot(card));
    for (const id of savedCards.keys()) if (!versions.has(id)) savedCards.delete(id);
    if (receipt.operation === "add_card" && receipt.cardId) selectedIndex.value = Math.max(0, project.value.cards.findIndex(card => card.id === receipt.cardId));
    else selectedIndex.value = Math.min(selectedIndex.value, Math.max(0, project.value.cards.length - 1));
  }
  if (original?.snapshot && receipt.operation === "patch_card_set") savedSet = original.snapshot;
  if (original?.snapshot && receipt.operation === "patch_card" && original.cardId === receipt.cardId) savedCards.set(receipt.cardId!, original.snapshot);
  applyingProject = false;
  dirty.value = hasChanges();
  if (inspectingContent || retryingContent.value || newer) {
    savePaused.value = true;
    saveError.value = newer ? "服务器已有更新，已保留本页输入。请核对后手动保存。" : "原请求已核对，本页输入已保留。需要时请手动保存下一版。";
  }
}

async function performContent(operation: ContentOperation, body: Record<string, unknown> = {}, snapshot?: string) {
  if (contentAction.blocked) throw new Error(contentAction.error || "请先核对原内容操作。");
  const scope = cardScope();
  submittedContent = { scope, operation: operation.operation, cardId: operation.cardId, snapshot };
  const receipt = await contentAction.start(operation, body);
  if (!currentCardScope(scope)) return null;
  if (!receipt) throw new Error(contentAction.error || "内容操作尚未完成，请核对原请求。");
  return receipt;
}

async function finishContentRecovery(receipt: ContentReceipt | null) {
  if (!receipt) return;
  contentReentry.value = false; recoveryInputError.value = "";
  if (receipt.workId && receipt.workId !== workID.value) {
    locatingContent = true;
    try { await router.replace(`/cards/${encodeURIComponent(receipt.workId)}`); }
    finally { locatingContent = false; }
  }
}

async function inspectContentOperation() {
  const scope = cardScope(); inspectingContent = true;
  try {
    const receipt = await contentAction.inspect();
    if (currentCardScope(scope)) await finishContentRecovery(receipt);
  } finally { if (currentCardScope(scope)) inspectingContent = false; }
}

async function retryContentOperation() {
  if (!contentAction.canRetry || retryingContent.value) return;
  const scope = cardScope(); retryingContent.value = true;
  try {
    const receipt = await contentAction.retryOriginal();
    if (currentCardScope(scope)) await finishContentRecovery(receipt);
  } finally { if (currentCardScope(scope)) retryingContent.value = false; }
}

async function editContentOperation() {
  const scope = cardScope();
  const pending = contentAction.pending;
  if (!pending || !contentAction.canRetry) return;
  if (pending.workId && pending.workId !== workID.value) {
    locatingContent = true;
    try { await router.replace(`/cards/${encodeURIComponent(pending.workId)}`); }
    finally { locatingContent = false; }
    return;
  }
  if (pending.operation === "patch_card" && pending.cardId) {
    const index = project.value?.cards.findIndex(card => card.id === pending.cardId) ?? -1;
    if (index < 0) { recoveryInputError.value = "原卡牌暂时无法读取，请继续核对原结果。"; return; }
    selectedIndex.value = index;
    step.value = 3;
  }
  if (pending.operation === "patch_card_set") step.value = 2;
  if (pending.operation === "create_card_set" && !themes.value.length) await loadThemes();
  if (!currentCardScope(scope)) return;
  contentReentry.value = true; recoveryInputError.value = "";
}

async function submitReenteredContent() {
  const pending = contentAction.pending;
  if (!pending || !contentAction.canRetry || retryingContent.value) return;
  let body: Record<string, unknown> = {}, snapshot: string | undefined;
  if (pending.operation === "create_card_set") body = { themeId: startForm.themeId, name: startForm.name.trim(), description: startForm.description.trim(), cardCount: Number(startForm.cardCount), mode: startForm.mode };
  else if (pending.operation === "patch_card_set" && project.value) { snapshot = setSnapshot(); body = JSON.parse(snapshot); }
  else if (pending.operation === "patch_card") {
    const card = project.value?.cards.find(card => card.id === pending.cardId);
    if (!card) { recoveryInputError.value = "原卡牌暂时无法读取，请继续查询。"; return; }
    snapshot = cardSnapshot(card); body = JSON.parse(snapshot);
  } else if (!["add_card", "delete_card"].includes(pending.operation)) { recoveryInputError.value = "请先定位原卡组并重新填写原资料。"; return; }
  if (!window.confirm("将按当前填写的原资料重试，使用原操作标识和原版本。继续？")) return;
  const scope = cardScope();
  submittedContent = { scope, operation: pending.operation, cardId: pending.cardId, snapshot };
  retryingContent.value = true;
  try {
    const receipt = await contentAction.retryOriginal(body);
    if (currentCardScope(scope)) await finishContentRecovery(receipt);
  } finally { if (currentCardScope(scope)) retryingContent.value = false; }
}

function abandonContentOperation() {
  if (!contentAction.canAbandon || !window.confirm("只清除本页恢复标识，服务器操作不会被取消。确认放弃本地恢复？")) return;
  if (contentAction.abandon()) { contentReentry.value = false; recoveryInputError.value = ""; savePaused.value = true; saveError.value = "已放弃本地恢复，请核对当前卡组后再手动保存。"; }
}

async function loadThemes() {
  const scope = cardScope();
  const values = await api.get<CardTheme[]>("/api/v1/catalog/card-themes");
  if (!currentCardScope(scope)) return;
  themes.value = values;
  if (themes.value[0] && !themes.value.some((item) => item.id === startForm.themeId)) {
    startForm.themeId = themes.value[0].id;
  }
}

async function load() {
  const version = ++loadVersion;
  const scope = cardScope();
  watcher?.cancel();
  loading.value = true;
  loadError.value = "";
  project.value = null; work.value = null;
  try {
    if (!workID.value) { await loadThemes(); return; }
    const [cardProject, detail] = await Promise.all([
      api.get<CardProject>(`/api/v1/cards/${workID.value}`),
      api.get<WorkDetail>(`/api/v1/works/${workID.value}`),
    ]);
    if (!currentCardScope(scope) || version !== loadVersion) return;
    if (detail.work.type !== "card") {
      await router.replace("/works");
      return;
    }
    work.value = detail.work;
    applyProject(cardProject);
    saveError.value = ""; unconfirmed.value = false;
  } catch (error) {
    if (currentCardScope(scope) && version === loadVersion) loadError.value = formatApiError(error);
  } finally {
    if (currentCardScope(scope) && version === loadVersion) loading.value = false;
  }
}

async function startCreate() {
  if (creating.value || !selectedTheme.value || unconfirmed.value || contentAction.blocked) return;
  const scope = cardScope();
  createError.value = "";
  creating.value = true;
  try {
    const receipt = await performContent({ operation: "create_card_set", path: "/api/v1/cards", method: "POST" }, {
      themeId: startForm.themeId,
      name: startForm.name.trim(),
      description: startForm.description.trim(),
      cardCount: Number(startForm.cardCount),
      mode: startForm.mode,
    });
    if (currentCardScope(scope)) await finishContentRecovery(receipt);
  } catch (error) {
    if (currentCardScope(scope)) createError.value = formatApiError(error);
  } finally {
    if (currentCardScope(scope)) creating.value = false;
  }
}

async function saveAll(silent = true) {
  if (!project.value || !workID.value || disposed) return;
  if (unconfirmed.value || contentAction.needsCheck) throw new Error("上次保存结果未确认，请先查询原请求再继续。");
  if (savePaused.value) throw new Error(saveError.value || "请核对当前版本后手动保存。");
  const scope = cardScope();
  if (!saveFlight) {
    const id = workID.value;
    saving.value = true; saveError.value = "";
    saveFlight = (async () => {
      // 套组响应含旧卡面，保存时只确认提交快照，不能整体回填覆盖本地编辑。
      while (currentCardScope(scope) && workID.value === id && project.value && hasChanges()) {
        const setState = setSnapshot();
        if (setState !== savedSet) {
          await performContent({ operation: "patch_card_set", path: `/api/v1/cards/${encodeURIComponent(id)}`, method: "PATCH", workId: id, expectedUpdatedAt: project.value.set.updatedAt }, JSON.parse(setState), setState);
          if (!currentCardScope(scope)) return;
          if (savePaused.value) throw new Error(saveError.value);
        }
        for (const card of project.value.cards) {
          const state = cardSnapshot(card);
          if (state === savedCards.get(card.id)) continue;
          await performContent({ operation: "patch_card", path: `/api/v1/cards/${encodeURIComponent(id)}/cards/${encodeURIComponent(card.id)}`, method: "PATCH", workId: id, cardId: card.id, expectedUpdatedAt: card.updatedAt }, JSON.parse(state), state);
          if (!currentCardScope(scope)) return;
          if (savePaused.value) throw new Error(saveError.value);
        }
      }
      if (currentCardScope(scope)) dirty.value = hasChanges();
    })().catch((error) => {
      if (currentCardScope(scope)) { saveError.value = formatApiError(error); dirty.value = true; if (contentAction.failedStatus === 409) savePaused.value = true; }
      throw error;
    }).finally(() => { if (currentCardScope(scope)) { saving.value = false; saveFlight = null; } });
  }
  await saveFlight;
  if (currentCardScope(scope) && !silent) toast.success("卡组与卡牌已保存");
}

async function saveManually() { if (contentAction.blocked) return; savePaused.value = false; try { await saveAll(false); } catch { /* 保存错误持续显示在页面。 */ } }
async function loadServerCopy() {
  if (busy.value || contentAction.blocked || !window.confirm("载入服务器版本会替换本页尚未保存的修改，请先复制需要保留的文字。继续？")) return;
  savePaused.value = false;
  await load();
}
function recordActionError(error: unknown) {
  actionError.value = formatApiError(error);
  if (error instanceof ApiError && error.commitUnconfirmed) unconfirmed.value = true;
}

async function changeStep(next: number) {
  if (!project.value || locked.value || saving.value) return;
  const previous = step.value;
  try {
    step.value = Math.min(3, Math.max(1, next));
    await saveAll(true);
  } catch {
    step.value = previous;
    return;
  }
  window.scrollTo({ top: 0, behavior: "smooth" });
}

async function selectCard(index: number) {
  if (locked.value || saving.value || !project.value?.cards[index]) return;
  try { await saveAll(); } catch { return; }
  selectedIndex.value = index;
  cardFace.value = "front";
  step.value = 3;
  markDirty();
}

async function generateArt(card: CardItem) {
  if (!workID.value || locked.value) return;
  const scope = cardScope();
  generationTarget.value = card;
  const version = ++estimateVersion;
  estimateLoading.value = true; estimateError.value = ""; estimate.value = null;
  try {
    const result = await api.post<JobEstimate>("/api/v1/jobs/estimate", { workId: workID.value, capability: "card", prompt: card.name, parameters: { cardId: card.id, style: "卡牌幻想插画", ratio: "1:1" } });
    if (currentCardScope(scope) && version === estimateVersion) estimate.value = result;
  } catch (error) { if (currentCardScope(scope) && version === estimateVersion) estimateError.value = formatApiError(error); }
  finally { if (currentCardScope(scope) && version === estimateVersion) estimateLoading.value = false; }
}

async function confirmGenerate() {
  const card = generationTarget.value;
  if (!card || locked.value || estimateLoading.value || !estimate.value?.canRun) return;
  const scope = cardScope(), id = workID.value;
  generationTarget.value = null;
  generatingCardID.value = card.id;
  actionError.value = "";
  try {
    await saveAll();
    if (!currentCardScope(scope)) return;
    const job = await api.post<Job>(`/api/v1/cards/${id}/cards/${card.id}/generate`);
    if (!currentCardScope(scope)) return;
    activeJob.value = job;
    watcher?.cancel();
    watcher = watchJob(job.id, (progress) => {
      if (currentCardScope(scope)) activeJob.value = progress;
    });
    await watcher.promise;
    if (!currentCardScope(scope)) return;
    const refreshed = await api.get<CardProject>(`/api/v1/cards/${id}`);
    if (!currentCardScope(scope)) return;
    applyProject(refreshed);
    toast.success("卡面主图已生成");
    try { await session.refreshProfile(); } catch { if (currentCardScope(scope)) toast.info("卡面已生成，积分余额稍后刷新。"); }
  } catch (error) {
    if (currentCardScope(scope)) { actionError.value = formatApiError(error); observationInterrupted.value = Boolean(activeJob.value && ["queued", "running"].includes(activeJob.value.status)); if (error instanceof ApiError && error.commitUnconfirmed) unconfirmed.value = true; }
  } finally {
    if (currentCardScope(scope)) { generatingCardID.value = ""; watcher = null; }
  }
}

async function reconnectGeneration() {
  if (!activeJob.value || generatingCardID.value) return;
  const scope = cardScope(), id = workID.value;
  const parameters = activeJob.value.input?.parameters as Record<string, unknown> | undefined;
  generatingCardID.value = String(parameters?.cardId || "reconnecting"); observationInterrupted.value = false; actionError.value = "";
  watcher?.cancel();
  watcher = watchJob(activeJob.value.id, (job) => { if (currentCardScope(scope)) activeJob.value = job; });
  try {
    await watcher.promise;
    if (!currentCardScope(scope)) return;
    const refreshed = await api.get<CardProject>(`/api/v1/cards/${id}`);
    if (currentCardScope(scope)) applyProject(refreshed);
  } catch (error) { if (currentCardScope(scope)) { actionError.value = formatApiError(error); observationInterrupted.value = Boolean(activeJob.value && ["queued","running"].includes(activeJob.value.status)); } }
  finally { if (currentCardScope(scope)) { generatingCardID.value = ""; watcher = null; } }
}

async function addCard() {
  if (!workID.value || locked.value || !project.value || project.value.cards.length >= 24) return;
  const scope = cardScope(), id = workID.value;
  mutating.value = true; actionError.value = "";
  try {
    await saveAll();
    if (!currentCardScope(scope) || !project.value) return;
    await performContent({ operation: "add_card", path: `/api/v1/cards/${encodeURIComponent(id)}/cards`, method: "POST", workId: id, expectedUpdatedAt: project.value.set.updatedAt });
    if (!currentCardScope(scope)) return;
    step.value = 3;
    toast.success("已添加一张卡牌");
  } catch (error) {
    if (currentCardScope(scope)) recordActionError(error);
  } finally { if (currentCardScope(scope)) mutating.value = false; }
}

async function removeCard(card: CardItem) {
  if (!workID.value || locked.value || !project.value || project.value.cards.length <= 1 || !window.confirm(`删除「${card.name}」？`)) return;
  const scope = cardScope(), id = workID.value;
  mutating.value = true; actionError.value = "";
  try {
    await saveAll();
    if (!currentCardScope(scope)) return;
    await performContent({ operation: "delete_card", path: `/api/v1/cards/${encodeURIComponent(id)}/cards/${encodeURIComponent(card.id)}`, method: "DELETE", workId: id, cardId: card.id, expectedUpdatedAt: card.updatedAt });
    if (!currentCardScope(scope)) return;
    toast.success("卡牌已删除");
  } catch (error) {
    if (currentCardScope(scope)) recordActionError(error);
  } finally { if (currentCardScope(scope)) mutating.value = false; }
}

async function exportCards() {
  if (!workID.value || locked.value) return;
  const scope = cardScope(), id = workID.value;
  exporting.value = true;
  try {
    await saveAll(true);
    if (!currentCardScope(scope)) return;
    const artifact = await api.get<Artifact>(`/api/v1/cards/${id}/export`);
    if (!currentCardScope(scope)) return;
    await downloadPrivateFile(artifact.url, artifact.name);
    if (currentCardScope(scope)) toast.success("卡组已导出");
  } catch (error) {
    if (currentCardScope(scope)) actionError.value = formatApiError(error);
  } finally {
    if (currentCardScope(scope)) exporting.value = false;
  }
}

async function publishCards() {
  if (!workID.value || locked.value || !window.confirm("提交卡组审核？审核通过后才会公开。")) return;
  const scope = cardScope(), id = workID.value;
  publishing.value = true;
  try {
    await saveAll(true);
    if (!currentCardScope(scope)) return;
    const result = await api.post<{ message: string }>(`/api/v1/works/${id}/publish`);
    if (!currentCardScope(scope)) return;
    toast.success(result.message || "卡组已提交审核");
    if (work.value) work.value.status = "pending";
  } catch (error) {
    if (currentCardScope(scope)) recordActionError(error);
  } finally {
    if (currentCardScope(scope)) publishing.value = false;
  }
}

function typeLabel(value: string) {
  return cardTypes.find((item) => item.value === value)?.label || value;
}

function statusLabel(value?: string) {
  return { draft: "草稿", pending: "审核中", published: "已发布", rejected: "需修改" }[value || "draft"] || value;
}

function markDirty() {
  if (!applyingProject && project.value) dirty.value = hasChanges();
}

function beforeUnload(event: BeforeUnloadEvent) { if (dirty.value || saving.value) { event.preventDefault(); event.returnValue = ""; } }
async function beforeNavigate() {
  if (session.signedIn === false || locatingContent) return true;
  if (contentAction.blocked) { actionError.value = "请先核对原内容操作后再离开。"; return false; }
  if (!project.value) return true;
  if (busy.value) { actionError.value = "请等待当前操作完成后再离开。"; return false; }
  try { await saveAll(); return true; } catch { return false; }
}

watch(
  [() => route.params.id, () => session.user?.id, () => session.generation],
  () => {
    loadVersion++; estimateVersion++; watcher?.cancel(); watcher = null;
    project.value = null; work.value = null; themes.value = []; activeJob.value = null; generationTarget.value = null;
    saveFlight = null; savedSet = ""; savedCards.clear(); submittedContent = null;
    contentReentry.value = false; retryingContent.value = false; recoveryInputError.value = ""; inspectingContent = false;
    creating.value = false; saving.value = false; mutating.value = false; exporting.value = false; publishing.value = false; generatingCardID.value = "";
    estimate.value = null; estimateError.value = ""; estimateLoading.value = false; observationInterrupted.value = false;
    dirty.value = false; unconfirmed.value = false; savePaused.value = false; createError.value = ""; saveError.value = ""; actionError.value = "";
    Object.assign(startForm, { themeId: "cth-shanhai", name: "", description: "", cardCount: 12, mode: "preset" });
    selectedIndex.value = 0; step.value = 2; cardFace.value = "front";
    contentAction.restore();
    void load();
  },
);
watch([project, step], markDirty, { deep: true, flush: "sync" });
onBeforeRouteLeave(beforeNavigate);
onBeforeRouteUpdate(beforeNavigate);
onMounted(() => { contentAction.restore(); window.addEventListener("beforeunload", beforeUnload); void load(); });
onBeforeUnmount(() => { disposed = true; loadVersion++; estimateVersion++; watcher?.cancel(); window.removeEventListener("beforeunload", beforeUnload); });
</script>

<template>
  <div v-if="contentReentry" class="creation-error card-content-reentry" role="status">
    <p>请在普通表单中重新填写原资料，重试仍使用原操作标识和原版本。输入与已完成的原请求不同时会提示冲突。</p>
    <template v-if="contentAction.pending?.operation === 'patch_card_set' && project">
      <label class="field"><span>原套组简介</span><textarea v-model="project.set.description" rows="2" :disabled="retryingContent" /></label>
      <label class="field"><span>原流程步骤</span><select v-model.number="step" :disabled="retryingContent"><option :value="1">主题</option><option :value="2">套组</option><option :value="3">卡牌</option></select></label>
    </template>
    <p v-if="recoveryInputError || contentAction.error" role="alert">{{ recoveryInputError || contentAction.error }}</p>
    <div class="card-content-reentry-actions">
      <button class="secondary-button" :disabled="contentAction.checking || retryingContent" @click="inspectContentOperation">查询原内容操作</button>
      <button class="primary-button" :disabled="!contentAction.canRetry || retryingContent" @click="submitReenteredContent">{{ retryingContent ? '正在提交原请求…' : '按原资料重试' }}</button>
      <button class="secondary-button" :disabled="retryingContent" @click="contentReentry = false">返回操作核对</button>
      <button v-if="contentAction.canAbandon" class="ghost-button" @click="abandonContentOperation">放弃本地恢复</button>
    </div>
  </div>
  <div v-if="loading" class="card-loading" role="status" aria-busy="true" aria-label="正在加载卡牌工坊"><div class="skeleton card-loading-head" /><div class="card-loading-grid"><div class="skeleton" /><div class="skeleton" /></div></div>
  <div v-else-if="loadError" class="page-load-error" role="alert"><strong>卡牌工坊暂时无法加载</strong><p>{{ loadError }}</p><button class="secondary-button" @click="load">重新加载</button><RouterLink to="/works" class="ghost-button">我的作品</RouterLink></div>
  <div v-else-if="!workID || contentReentry && contentAction.pending?.operation === 'create_card_set'" class="card-start-page">
    <section class="card-start-head">
      <p class="eyebrow">卡牌工坊</p>
      <h2>从一方世界开始，<br /><em>做一套可以讲故事的卡牌。</em></h2>
      <p>选择主题和数量，创建套组，再逐张编辑角色、道具、场景与双面卡背。</p>
    </section>
    <section class="card-theme-picker">
      <button v-for="item in themes" :key="item.id" class="card-theme-option" :disabled="creating || inputLocked" :aria-pressed="startForm.themeId === item.id" :class="{ active: startForm.themeId === item.id }" :style="{ '--theme-color': item.color }" @click="startForm.themeId = item.id">
        <span class="card-theme-art" v-media-background="item.coverUrl"><i>{{ item.faction }}</i></span>
        <span class="card-theme-copy"><strong>{{ item.name }}</strong><p>{{ item.description }}</p><small>{{ item.tags.join(" · ") }}</small></span>
        <span class="card-theme-check"><AppIcon name="check" :size="15" /></span>
      </button>
    </section>
    <section class="card-start-form" :inert="creating || inputLocked">
      <p v-if="createError" class="creation-error" role="alert">{{ createError }}</p>
      <RouterLink v-if="unconfirmed" class="secondary-button" to="/works">到作品列表核对创建结果</RouterLink>
      <div><p class="eyebrow">SET UP</p><h3>{{ selectedTheme?.name }}</h3><p>{{ selectedTheme?.description }}</p></div>
      <label class="field"><span>套组名称</span><input v-model="startForm.name" maxlength="40" :placeholder="`${selectedTheme?.name || '卡牌'} · 12 张套组`" /></label>
      <label class="field"><span>套组简介</span><textarea v-model="startForm.description" rows="3" :placeholder="selectedTheme?.description" /></label>
      <div class="card-start-options">
        <label class="field"><span>卡牌数量</span><select v-model.number="startForm.cardCount"><option :value="8">8 张 · 轻量套组</option><option :value="12">12 张 · 标准套组</option><option :value="16">16 张 · 扩展套组</option></select></label>
        <label class="field"><span>创建方式</span><select v-model="startForm.mode"><option value="preset">预设套组</option><option value="custom">自定义空白套组</option></select></label>
      </div>
      <button v-if="!contentReentry" class="start-button" :disabled="creating || !selectedTheme || unconfirmed || contentAction.blocked" @click="startCreate"><AppIcon name="cards" :size="18" />{{ creating ? "正在创建…" : "创建卡牌套组" }}</button>
      <p class="start-cost">创建免费 · 每次生成前显示所需积分</p>
      <p v-if="!themes.length" class="creation-error">暂时没有可选主题，请稍后重试。</p>
    </section>
  </div>

  <div v-else-if="project && work" class="card-workshop-shell">
    <header class="card-topbar">
      <button class="wizard-back" @click="router.push('/works')"><AppIcon name="chevron-left" :size="18" /> 我的作品</button>
      <div class="card-title-block"><input v-model="project.set.name" :disabled="inputLocked" maxlength="40" aria-label="卡组名称" /><span role="status">{{ saveError ? "保存尚未完成" : saving ? "保存中…" : dirty ? "有未保存修改" : "进度已保存" }}</span></div>
      <div class="card-top-actions"><span class="balance-note"><span class="points-gem">✦</span>{{ session.balance }} 积分</span><span class="badge" :class="work.status">{{ statusLabel(work.status) }}</span><button class="secondary-button" :disabled="saving || locked" @click="saveManually"><AppIcon name="save" :size="15" /> 保存</button><button class="secondary-button" :disabled="locked" @click="exportCards"><AppIcon name="download" :size="15" /> {{ exporting ? '导出中…' : '导出' }}</button><button class="primary-button" :disabled="locked || work.status === 'pending'" @click="publishCards"><AppIcon name="upload" :size="15" /> {{ publishing ? "提交中…" : "发布" }}</button></div>
    </header>
    <div v-if="saveError || actionError" class="creation-error" role="alert"><span>{{ saveError || actionError }}</span><button v-if="unconfirmed" class="secondary-button" :disabled="busy" @click="loadServerCopy">核对服务器版本</button><button v-else-if="saveError" class="secondary-button" :disabled="saving || busy" @click="saveManually">重试保存</button><button v-if="observationInterrupted" class="secondary-button" @click="reconnectGeneration">重新连接任务</button></div>

    <div class="card-progress">
      <button v-for="item in stepDefs" :key="item.index" :disabled="locked || saving" :aria-current="step === item.index ? 'step' : undefined" :class="{ active: step === item.index }" @click="changeStep(item.index)"><span class="step-node">{{ item.index }}</span><span><strong>{{ item.label }}</strong><small>{{ item.hint }}</small></span></button>
    </div>

    <div v-if="activeJob" class="wizard-job-banner card-job-banner" role="status"><span class="job-orbit"><AppIcon name="sparkles" :size="17" /></span><div><strong>{{ activeJob.stage }}</strong><span>卡面生成任务</span></div><div class="job-progress-track"><i :style="{ width: `${activeJob.progress}%` }" /></div><b>{{ activeJob.progress }}%</b><RouterLink :to="{ path: '/jobs', query: { job: activeJob.id } }" target="_blank" rel="noopener noreferrer">查看任务</RouterLink></div>

    <div :inert="inputLocked">
    <section v-if="step === 1" class="card-panel card-theme-step">
      <div class="card-theme-hero" v-media-background="theme?.coverUrl" :style="{ '--theme-color': theme?.color}">
        <div class="card-theme-hero-shade" /><div class="card-theme-hero-copy"><p class="eyebrow">WORLD & FACTION</p><h3>{{ theme?.name }}</h3><p>{{ theme?.description }}</p><div><span v-for="tag in theme?.tags" :key="tag">{{ tag }}</span></div></div><span class="card-faction-seal">{{ theme?.faction }}</span>
      </div>
      <div class="card-theme-detail-grid"><article><span>01</span><h4>世界设定</h4><p>{{ theme?.prompt }}</p></article><article><span>02</span><h4>套组结构</h4><p>角色卡、道具卡与场景卡交替组成 {{ project.cards.length }} 张探索套组，每张都拥有独立卡背。</p></article><article><span>03</span><h4>视觉方向</h4><p>卡面主图会继承主题的文化标签、阵营色与统一提示词，单张重新生成仍保持世界观。</p></article></div>
      <div class="card-foot-actions"><span>主题已确定，下一步查看套组结构。</span><button class="primary-button" @click="changeStep(2)">进入套组 <AppIcon name="chevron-right" :size="16" /></button></div>
    </section>

    <section v-else-if="step === 2" class="card-panel card-set-step">
      <div class="card-set-head"><div><p class="eyebrow">SET OVERVIEW</p><h3>{{ project.set.name }}</h3><p>{{ project.set.description }}</p></div><div class="card-set-metrics"><span><strong>{{ project.cards.length }}</strong>卡牌</span><span><strong>{{ readyCards }}</strong>已绘卡面</span><span><strong>{{ project.cards.filter((card) => card.rarity === 'SSR').length }}</strong>SSR</span></div></div>
      <div class="card-set-grid">
        <button v-for="(card, index) in project.cards" :key="card.id" class="mini-card" :disabled="saving" :aria-label="`编辑卡牌 ${card.name}`" :class="[`rarity-${card.rarity.toLowerCase()}`, `type-${card.type}`]" @click="selectCard(index)">
          <div class="mini-card-art" v-media-background="card.imageUrl" :style="{ backgroundColor: theme?.color }"><span v-if="!card.imageUrl" class="mini-card-glyph">{{ typeLabel(card.type).slice(0, 1) }}</span><span class="mini-rarity">{{ card.rarity }}</span><span class="mini-index">{{ String(index + 1).padStart(2, "0") }}</span></div>
          <div class="mini-card-copy"><small>{{ typeLabel(card.type) }} · {{ card.role }}</small><strong>{{ card.name }}</strong><span><b>◈ {{ card.cost }}</b><b>⚔ {{ card.attack }}</b><b>♥ {{ card.health }}</b></span></div>
        </button>
        <button class="add-card-tile" :disabled="project.cards.length >= 24" @click="addCard"><AppIcon name="plus" :size="22" /><strong>添加卡牌</strong><small>最多 24 张</small></button>
      </div>
      <div class="card-foot-actions"><button class="ghost-button" @click="changeStep(1)"><AppIcon name="chevron-left" :size="15" /> 返回主题</button><button class="primary-button" @click="selectedCard ? selectCard(selectedIndex) : changeStep(3)">开始编辑卡牌 <AppIcon name="chevron-right" :size="16" /></button></div>
    </section>

    <section v-else class="card-panel card-editor-step">
      <aside class="card-editor-list">
        <div class="card-editor-list-head"><span>卡牌列表</span><b>{{ selectedIndex + 1 }} / {{ project.cards.length }}</b></div>
        <button v-for="(card, index) in project.cards" :key="card.id" :disabled="saving" :aria-pressed="index === selectedIndex" :class="{ active: index === selectedIndex }" @click="selectCard(index)"><span v-media-background="card.imageUrl" :style="{ backgroundColor: theme?.color }">{{ card.imageUrl ? "" : card.name.slice(0, 1) }}</span><div><strong>{{ card.name }}</strong><small>{{ card.rarity }} · {{ typeLabel(card.type) }}</small></div><i :class="{ ready: card.imageUrl }" /></button>
        <button class="card-editor-add" :disabled="project.cards.length >= 24" @click="addCard"><AppIcon name="plus" :size="15" /> 添加卡牌</button>
      </aside>
      <main v-if="selectedCard" class="card-editor-main">
        <div class="card-preview-column">
          <div class="card-face-toggle"><button :class="{ active: cardFace === 'front' }" @click="cardFace = 'front'">正面</button><button :class="{ active: cardFace === 'back' }" @click="cardFace = 'back'">卡背</button></div>
          <div v-if="cardFace === 'front'" class="tarot-card" :class="[`rarity-${selectedCard.rarity.toLowerCase()}`, `type-${selectedCard.type}`, { empty: !selectedCard.imageUrl }]" v-media-background="selectedCard.imageUrl" :style="{ '--card-color': theme?.color}">
            <div class="tarot-card-overlay" /><div class="tarot-card-top"><span>{{ typeLabel(selectedCard.type) }} · {{ selectedCard.element }}</span><b>{{ selectedCard.rarity }}</b></div><div v-if="!selectedCard.imageUrl" class="tarot-card-placeholder"><AppIcon name="wand" :size="28" /><span>等待生成卡面</span></div><div class="tarot-card-copy"><small>{{ selectedCard.title }}</small><h3>{{ selectedCard.name }}</h3><div class="tarot-stats"><span>◈ {{ selectedCard.cost }}</span><span>⚔ {{ selectedCard.attack }}</span><span>♥ {{ selectedCard.health }}</span></div><div class="tarot-skill"><strong>{{ selectedCard.skillName || "未命名技能" }}</strong><p>{{ selectedCard.skillDescription || "写下这张牌在故事中的能力。" }}</p></div></div>
          </div>
          <div v-else class="tarot-card card-back" :style="{ '--card-color': selectedCard.backColor }"><div class="card-back-pattern" /><div class="card-back-copy"><span>{{ theme?.faction }}</span><h3>{{ project.set.name }}</h3><p>{{ selectedCard.backText }}</p><small>STARPAGE ORIGINAL · {{ selectedCard.rarity }}</small></div></div>
          <button class="card-generate-button" @click="generateArt(selectedCard)"><AppIcon name="wand" :size="16" />{{ selectedCard.imageUrl ? "重新生成卡面" : "生成卡面主图" }}<span>先确认积分</span></button>
        </div>
        <div class="card-form-column">
          <div class="card-form-head"><div><p class="eyebrow">卡牌设定</p><h3>{{ selectedCard.name }}</h3></div><button class="ghost-button" :disabled="project.cards.length <= 1" @click="removeCard(selectedCard)"><AppIcon name="trash" :size="15" /> 删除</button></div>
          <div class="card-form-grid">
            <label class="field"><span>卡牌名称</span><input v-model="selectedCard.name" maxlength="20" /></label>
            <label class="field"><span>副标题</span><input v-model="selectedCard.title" maxlength="40" /></label>
            <label class="field"><span>卡牌类型</span><select v-model="selectedCard.type"><option v-for="type in cardTypes" :key="type.value" :value="type.value">{{ type.label }}</option></select></label>
            <label class="field"><span>稀有度</span><select v-model="selectedCard.rarity"><option v-for="rarity in rarities" :key="rarity">{{ rarity }}</option></select></label>
            <label class="field"><span>定位</span><select v-model="selectedCard.role"><option v-for="role in roles" :key="role">{{ role }}</option></select></label>
            <label class="field"><span>元素/阵营</span><input v-model="selectedCard.element" maxlength="12" /></label>
          </div>
          <div class="card-stats-editor">
            <label><span>费用</span><input v-model.number="selectedCard.cost" type="number" min="0" max="12" /></label>
            <label><span>攻击</span><input v-model.number="selectedCard.attack" type="number" min="0" max="30" /></label>
            <label><span>生命</span><input v-model.number="selectedCard.health" type="number" min="0" max="40" /></label>
          </div>
          <label class="field"><span>技能名称</span><input v-model="selectedCard.skillName" maxlength="30" placeholder="例如：星火不熄" /></label>
          <label class="field"><span>技能描述</span><textarea v-model="selectedCard.skillDescription" rows="3" maxlength="300" /></label>
          <label class="field"><span>卡牌故事</span><textarea v-model="selectedCard.backstory" rows="4" maxlength="1000" /></label>
          <div class="card-back-editor"><div><p class="eyebrow">CARD BACK</p><h4>卡背设计</h4></div><div class="card-form-grid"><label class="field"><span>卡背颜色</span><input v-model="selectedCard.backColor" type="color" /></label><label class="field"><span>卡背文字</span><input v-model="selectedCard.backText" maxlength="500" /></label></div></div>
          <div class="card-form-actions"><span>{{ selectedCard.imageUrl ? "卡面主图已就绪" : "尚未生成卡面主图" }}</span><button class="secondary-button" :disabled="saving" @click="saveManually"><AppIcon name="save" :size="15" /> 保存卡牌</button><button class="primary-button" :disabled="saving" @click="selectedIndex < project.cards.length - 1 ? selectCard(selectedIndex + 1) : changeStep(2)">{{ selectedIndex < project.cards.length - 1 ? "下一张卡牌" : "返回套组" }} <AppIcon name="chevron-right" :size="15" /></button></div>
        </div>
      </main>
    </section>
    </div>
    <AppModal :open="Boolean(generationTarget)" title="生成卡面主图" width="520px" @close="generationTarget = null; estimateVersion++">
      <p class="generation-copy">为「{{ generationTarget?.name }}」生成新的卡面主图。已有主图会被替换，其他卡牌及文字设定保持不变。</p>
      <p v-if="estimateLoading" class="small-empty" role="status">正在预估积分…</p>
      <div v-else-if="estimateError" class="creation-error" role="alert"><span>{{ estimateError }}</span><button class="secondary-button" @click="generationTarget && generateArt(generationTarget)">重新预估</button></div>
      <p v-else-if="estimate" class="generation-price">本次预计 <strong>{{ estimate.cost }}</strong> 积分 · 可用 {{ estimate.balance }} 积分</p>
      <p v-if="estimate && !estimate.canRun" class="creation-error">{{ estimate.blockedReason || '当前积分不足' }}</p>
      <template #footer><button class="secondary-button" @click="generationTarget = null">返回编辑</button><button class="primary-button" :disabled="estimateLoading || !estimate?.canRun || locked" @click="confirmGenerate">确认生成</button></template>
    </AppModal>
  </div>
  <ContentRecovery :open="(contentAction.needsCheck && !contentAction.submitting || retryingContent) && !creating && !contentReentry" :busy="contentAction.checking" :error="recoveryInputError || contentAction.error" :can-retry="contentAction.canRetry" :has-original-body="contentAction.hasOriginalBody" :can-abandon="contentAction.canAbandon" :retry-busy="retryingContent" @inspect="inspectContentOperation" @retry="retryContentOperation" @edit="editContentOperation" @abandon="abandonContentOperation" />
</template>

<style scoped src="./cards/workshop.css"></style>
