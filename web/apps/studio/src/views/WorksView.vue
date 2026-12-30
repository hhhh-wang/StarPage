<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, reactive, ref, watch } from "vue";
import { onBeforeRouteLeave, useRouter } from "vue-router";
import { ApiError, formatApiError } from "@starpage/api-client";

import AppIcon from "../components/AppIcon.vue";
import AppModal from "../components/AppModal.vue";
import PublicationRecovery from "../components/PublicationRecovery.vue";
import ContentRecovery from "../components/ContentRecovery.vue";
import { api, downloadPrivateFile, TOKEN_KEY } from "../lib/api";
import { useToastStore } from "../stores/toast";
import { useSessionStore } from "../stores/session";
import type { Artifact, Asset, NotaryRecord, NotaryVerification, Series, Work, WorkList } from "../types";
import CoverCropModal from "./works/CoverCropModal.vue";
import WorkBatchPanel from "./works/WorkBatchPanel.vue";
import { readBatchProfile, selectionTitle, validId, workChange } from "./works/batch-commands";
import { worksPageSize as pageSize } from "./works/useWorkBatch";
import { usePrintOrder } from "./works/print-order";
import { usePublicationActions } from "../lib/publication";
import { useContentOperations } from "../lib/content-operations";

const router = useRouter();
const toast = useToastStore();
const session = useSessionStore();
const printing = reactive(usePrintOrder({ userID: () => session.user?.id, pay: order => router.push({ path: "/billing", query: { tab: "orders", order } }) }));
const loading = ref(true);
const works = ref<Work[]>([]);
const publicationAction = reactive(usePublicationActions({ userID: () => session.user?.id, generation: () => session.generation, confirmed: next => { works.value = works.value.map(work => work.id === next.id ? next : work); } }));
const series = ref<Series[]>([]);
const contentAction = reactive(useContentOperations({ userID: () => session.user?.id, generation: () => session.generation, storageID: 'works' }));
const contentReentry = ref(false), contentRetryError = ref('');
const contentRetryFields = ref<string[]>([]);
const contentRetryForm = reactive({title:'',description:'',tags:'',seriesId:'',coverUrl:'',status:'draft',workOrder:''});
const contentRetryOptions = computed(() => contentAction.pending?.operation === 'patch_work' ? [{key:'seriesId',label:'所属系列'},{key:'coverUrl',label:'封面地址'}] : [{key:'title',label:'名称'},{key:'description',label:'简介'},{key:'tags',label:'标签'},{key:'status',label:'发布状态'},{key:'workOrder',label:'作品顺序'}]);
const total = ref(0);
const page = ref(1);
const loadError = ref("");
const pageCount = computed(() => Math.max(1, Math.ceil(total.value / pageSize)));
const activeType = ref("book");
const statusFilter = ref("all");
const search = ref("");
const activeSeries = ref("");
const sortOrder = ref("updated");
const viewMode = ref<"grid" | "list">("grid");
const recycleView = ref(false);
const menuOpen = ref("");
const menuWork = computed(() => works.value.find(work => work.id === menuOpen.value));
const menuSeries = computed(() => series.value.find(item => item.id === menuWork.value?.seriesId));
const batchPanel = ref<InstanceType<typeof WorkBatchPanel> | null>(null);
const selectTrigger = ref<HTMLButtonElement | null>(null);
const selecting = ref(false);
const selectedIds = ref(new Set<string>());
const ownerCheck = ref<"ready" | "checking" | "failed">("ready");
let ownerRequest: AbortController | undefined;
const singleBlocked = computed(() => ownerCheck.value !== "ready" || contentAction.blocked || publicationAction.blocked);
const writesBlocked = computed(() => singleBlocked.value || batchPanel.value?.busy === true);
const selectableIds = computed(() => {
  const ids = new Set<string>();
  if (loading.value || loadError.value || recycleView.value || ownerCheck.value !== "ready" ||
    !session.signedIn || session.user?.status !== "active") return ids;
  for (const work of works.value) {
    if (work.ownerId === session.user.id && work.type === activeType.value && validId(work.id) && work.status !== "archived" &&
      !("readOnly" in work && work.readOnly) && Number.isFinite(Date.parse(work.updatedAt))) ids.add(work.id);
  }
  return ids;
});
const selection = computed(() => works.value
  .filter(work => selectableIds.value.has(work.id) && selectedIds.value.has(work.id))
  .map(work => ({ ...work, title: selectionTitle(work, works.value) })));
const searchInput = ref<HTMLInputElement | null>(null);
const filterOpen = ref(false);
const seriesOpen = ref(false);
const seriesTitle = ref("");
const seriesDescription = ref("");
const seriesTags = ref("");
const seriesEditOpen = ref(false);
const editingSeries = ref<Series | null>(null);
const seriesOrder = ref<string[]>([]);
const seriesSaving = ref(false);
const seriesWorks = ref<Work[]>([]);
const seriesTitles = computed(() => new Map(seriesWorks.value.map(work => [work.id, work.title])));
const parsedSeriesTags = computed(() => seriesTags.value.split(/[、,，]/).map(tag => tag.trim()).filter(Boolean));
const seriesTagError = computed(() => {
  if (parsedSeriesTags.value.length > 8) return "最多填写 8 个标签。";
  if (parsedSeriesTags.value.some(tag => Array.from(tag).length > 20)) return "每个标签最多 20 个字。";
  return "";
});
const seriesOrderLoading = ref(false);
const seriesOrderError = ref("");
const seriesSaveError = ref("");
const seriesNeedsCheck = ref(false);
const seriesChecked = ref(false);
const seriesFieldsDisabled = computed(() =>
  writesBlocked.value || seriesSaving.value || (seriesEditOpen.value && (seriesOrderLoading.value || Boolean(seriesOrderError.value))),
);
const seriesSubmitLabel = computed(() => {
  if (seriesOpen.value) return contentAction.submitting ? "创建中…" : "创建系列";
  if (seriesSaving.value) return "保存中…";
  return seriesChecked.value ? "保存本页修改" : "保存系列";
});
let seriesDetailVersion = 0;
const assignOpen = ref(false);
const assignWork = ref<Work | null>(null);
const assignSeriesID = ref("");
const coverEditOpen = ref(false);
const coverWork = ref<Work | null>(null);
const coverSaving = ref(false);
const coverError = ref("");
const notaryOpen = ref(false);
const notaryWork = ref<Work | null>(null);
const notaryRecord = ref<NotaryRecord | null>(null);
const notaryLoading = ref(false);
const notaryCreating = ref(false);
const notaryChecking = ref(false);
const notaryDownloading = ref(false);
const notaryError = ref("");
const notaryNotice = ref("");
const notaryNeedsCheck = ref(false);
const notaryVerification = ref<NotaryVerification | null>(null);
const notaryBusy = computed(() => notaryLoading.value || notaryCreating.value || notaryChecking.value || notaryDownloading.value);
let notaryVersion = 0;
let searchTimer: number | undefined;
let loadVersion = 0;
const resultsHeading = ref<HTMLElement | null>(null);
const hasFilters = computed(() => Boolean(search.value.trim() || (!recycleView.value && (activeSeries.value || statusFilter.value !== "all"))));
const selectedSeries = computed(() => series.value.find((item) => item.id === activeSeries.value));
const selectedStatus = computed(() => statusOptions.find((option) => option.value === statusFilter.value)?.label);

const typeTabs = [
  { key: "book", label: "星页", icon: "book" },
  { key: "video", label: "视频", icon: "video" },
  { key: "image", label: "图片", icon: "image" },
  { key: "card", label: "卡牌", icon: "cards" },
];
const statusOptions = [
  { value: "all", label: "全部状态" },
  { value: "draft", label: "草稿" },
  { value: "pending", label: "审核中" },
  { value: "published", label: "已发布" },
  { value: "rejected", label: "需修改" },
];
const sortOptions = [
  { value: "updated", label: "最近编辑" },
  { value: "created", label: "最近创建" },
  { value: "title", label: "标题 A-Z" },
];
const selectedSort = computed(() => sortOptions.find(option => option.value === sortOrder.value)?.label);
const emptyTitle = computed(() => {
  if (selectedSeries.value?.workCount === 0 && !search.value.trim() && statusFilter.value === "all") return "这个系列还没有作品";
  if (hasFilters.value) return "没有找到符合条件的作品";
  if (recycleView.value) return "回收站是空的";
  if (activeType.value === "book") return "还没有星页作品";
  if (activeType.value === "video") return "还没有视频作品";
  return activeType.value === "card" ? "还没有卡牌作品" : "还没有图片作品";
});
const emptyHint = computed(() => {
  if (selectedSeries.value?.workCount === 0) return "清除筛选后，在作品的更多操作里选择「加入系列」。";
  if (hasFilters.value) return "试试更短的关键词，或清除筛选条件查看全部作品。";
  if (recycleView.value) return "移入回收站的作品会显示在这里，恢复后可继续编辑。";
  if (activeType.value === "video") return "从一句旁白开始，完成画面、字幕和封面。";
  if (activeType.value === "card") return "选择一个主题，开始设计你的第一套卡牌。";
  if (activeType.value === "image") return "描述一个画面，生成你的第一张图片。";
  return "从一个故事主题开始，创建你的第一份星页作品。";
});
const createLabel = computed(() => {
  if (activeType.value === "video") return "新建视频";
  if (activeType.value === "card") return "新建卡组";
  if (activeType.value === "image") return "生成图片";
  return "新建星页";
});

function setType(type: string) {
  activeType.value = type;
  activeSeries.value = "";
}

function resetSelection() {
  selecting.value = false;
  selectedIds.value.clear();
}

function onStorage(event: StorageEvent) {
  if (event.storageArea === localStorage && (event.key === TOKEN_KEY || event.key === null)) void checkOwner();
}

async function checkOwner() {
  // 另一标签页更换登录态时先卸载批次，核实作者后再按其 ID 恢复。
  ownerRequest?.abort();
  ownerRequest = new AbortController();
  const { signal } = ownerRequest;
  ownerCheck.value = "checking";
  try {
    const profile = await readBatchProfile(signal);
    if (signal.aborted) return;
    session.applyProfile(profile);
    ownerCheck.value = "ready";
  } catch {
    if (!signal.aborted) ownerCheck.value = "failed";
  }
}

async function focusSelectionTrigger() {
  await nextTick();
  const trigger = selectTrigger.value ?? resultsHeading.value;
  trigger?.focus({ preventScroll: true });
  trigger?.scrollIntoView({ block: "nearest" });
}

function cancelSelection() {
  resetSelection();
  void focusSelectionTrigger();
}

function toggleWork(id: string) {
  if (!selecting.value || !selectableIds.value.has(id)) return;
  if (selectedIds.value.has(id)) selectedIds.value.delete(id);
  else selectedIds.value.add(id);
}

function togglePage() {
  if (!selecting.value) return;
  selectedIds.value = selection.value.length === selectableIds.value.size ? new Set() : new Set(selectableIds.value);
}

function onSelectionKey(event: KeyboardEvent) {
  if (!selecting.value || event.defaultPrevented || event.isComposing || batchPanel.value?.dialogOpen) return;
  if (!(event.target instanceof HTMLElement) || event.target.closest("input:not([type=checkbox]), textarea, select, [contenteditable]")) return;
  if (event.key === "Escape") {
    event.preventDefault();
    cancelSelection();
  } else if ((event.ctrlKey || event.metaKey) && event.key.toLowerCase() === "a" && event.target.closest(".works-grid, .batch-bar")) {
    event.preventDefault();
    selectedIds.value = new Set(selectableIds.value);
  }
}

async function load() {
  resetSelection();
  if (searchTimer) window.clearTimeout(searchTimer);
  const version = ++loadVersion;
  const owner = session.user?.id, generation = session.generation;
  loading.value = true;
  loadError.value = "";
  menuOpen.value = "";
  try {
    const response = await api.get<WorkList>("/api/v1/works", {
      view: recycleView.value ? "trash" : undefined,
      type: recycleView.value ? undefined : activeType.value,
      status: recycleView.value ? undefined : statusFilter.value,
      seriesId: recycleView.value ? undefined : activeSeries.value,
      q: search.value.trim(),
      sort: sortOrder.value,
      page: page.value,
      pageSize,
    });
    if (version !== loadVersion || owner !== session.user?.id || generation !== session.generation) return;
    const lastPage = Math.max(1, Math.ceil(response.total / pageSize));
    if (page.value > lastPage) {
      page.value = lastPage;
      await load();
      return;
    }
    works.value = response.items ?? [];
    series.value = response.series ?? [];
    total.value = response.total;
  } catch (error) {
    if (version === loadVersion && owner === session.user?.id && generation === session.generation) loadError.value = formatApiError(error);
  } finally {
    if (version === loadVersion) loading.value = false;
  }
}

async function changePage(nextPage: number) {
  if (loading.value || nextPage < 1 || nextPage > pageCount.value) return;
  page.value = nextPage;
  await load();
  await nextTick();
  resultsHeading.value?.focus();
  resultsHeading.value?.scrollIntoView({ block: "start" });
}

function clearSearch() {
  search.value = "";
  searchInput.value?.focus();
}

function clearFilters() {
  search.value = "";
  statusFilter.value = "all";
  activeSeries.value = "";
}

function toggleRecycle() {
  recycleView.value = !recycleView.value;
  activeSeries.value = "";
}

async function restoreWork(work: Work) {
  if (contentAction.blocked || publicationAction.blocked) return;
  if (await contentAction.start({ operation: 'restore_work', path: `/api/v1/works/${work.id}/restore`, method: 'POST', workId: work.id, expectedUpdatedAt: work.updatedAt }, {expectedUpdatedAt: work.updatedAt})) {
    toast.success("作品已恢复到草稿");
    await load();
  } else if (!contentAction.needsCheck) toast.error(contentAction.error);
}

async function purgeWork(work: Work) {
  if (contentAction.blocked || publicationAction.blocked) return;
  if (!window.confirm(`彻底删除《${work.title}》？此操作不可撤销。`)) return;
  if (await contentAction.start({ operation: 'purge_work', path: `/api/v1/works/${work.id}/purge`, method: 'DELETE', workId: work.id, expectedUpdatedAt: work.updatedAt }, {expectedUpdatedAt: work.updatedAt})) {
    toast.success("作品已彻底删除");
    await load();
  } else if (!contentAction.needsCheck) toast.error(contentAction.error);
}

function onSearchInput() {
  if (searchTimer) window.clearTimeout(searchTimer);
  loadVersion += 1;
  loading.value = true;
  page.value = 1;
  searchTimer = window.setTimeout(() => void load(), 300);
}

function canEdit(work: Work) {
  return work.type === "book" || work.type === "video" || work.type === "card";
}

function workIcon(work: Work) {
  return typeTabs.find(tab => tab.key === work.type)?.icon ?? "music";
}

function workDetails(work: Work) {
  const unit = { book: "页", video: "个镜头", card: "张卡牌", image: "", audio: "" }[work.type];
  const count = unit && Number.isFinite(work.pageCount) ? `${work.pageCount} ${unit}` : "";
  return [count, work.style, work.ratio, work.ageRange].filter(Boolean).join(" · ");
}

function formatDate(value: string) {
  const date = new Date(value);
  if (!Number.isFinite(date.getTime())) return "";
  const diff = Date.now() - date.getTime();
  if (diff < 86400000) return new Intl.DateTimeFormat("zh-CN", { hour: "2-digit", minute: "2-digit" }).format(date);
  if (diff < 86400000 * 7) return `${Math.floor(diff / 86400000)} 天前`;
  return new Intl.DateTimeFormat("zh-CN", { month: "short", day: "numeric" }).format(date);
}

function statusLabel(status: string) {
  return status === "archived" ? "已归档" : statusOptions.find(option => option.value === status)?.label ?? status;
}

function openWork(work: Work) {
  menuOpen.value = "";
  if (work.type === "book") void router.push(`/editor/${work.id}`);
  else if (work.type === "video") void router.push(`/create/video/${work.id}`);
  else if (work.type === "card") void router.push(`/cards/${work.id}`);
}

function editStory(work: Work) {
  menuOpen.value = "";
  void router.push(work.type === "video" ? `/create/video/${work.id}` : work.type === "card" ? `/cards/${work.id}` : `/create/book/${work.id}`);
}

async function createWork() {
  switch (activeType.value) {
    case "book":
      await router.push("/create/book");
      return;
    case "video":
      await router.push("/create/video");
      return;
    case "card":
      await router.push("/cards");
      return;
    case "image":
      await router.push("/tools/text-to-image");
      return;
    case "audio":
      await router.push("/tools/tts");
      return;
    default:
      toast.info("该作品类型暂未开放创作入口");
  }
}

async function duplicateWork(work: Work) {
	if (publicationAction.blocked || contentAction.blocked) return;
  menuOpen.value = "";
  if (await contentAction.start({ operation: 'duplicate_work', path: `/api/v1/works/${work.id}/duplicate`, method: 'POST', workId: work.id, expectedUpdatedAt: work.updatedAt }, {expectedUpdatedAt: work.updatedAt})) {
    toast.success("副本已创建");
    await load();
  } else if (!contentAction.needsCheck) toast.error(contentAction.error);
}

async function removeWork(work: Work) {
	if (publicationAction.blocked || contentAction.blocked) return;
  menuOpen.value = "";
  if (!window.confirm(`确定要把《${work.title}》移入回收站吗？`)) return;
  if (await contentAction.start(...workChange(work.id, work.updatedAt))) {
    toast.success("作品已移入回收站");
    await load();
  } else if (!contentAction.needsCheck) toast.error(contentAction.error);
}

async function togglePublish(work: Work) {
  if (contentAction.blocked) return;
  menuOpen.value = "";
  const operation = work.status === 'published' || work.status === 'pending' ? 'unpublish' : 'publish';
  if (await publicationAction.start(work.id, operation, { expectedUpdatedAt: work.updatedAt })) { toast.success(operation === 'publish' ? '已提交审核' : '已取消发布'); await load(); }
  else if (!publicationAction.needsCheck && publicationAction.error) toast.error(publicationAction.error);
}

async function openNotary(work: Work) {
  if (notaryCreating.value || notaryChecking.value || notaryDownloading.value) return;
  menuOpen.value = "";
  notaryWork.value = { ...work };
  notaryRecord.value = null;
  notaryVerification.value = null;
  notaryError.value = "";
  notaryNotice.value = "";
  notaryOpen.value = true;
  await inspectNotary();
}

async function inspectNotary() {
  if (!notaryWork.value || notaryCreating.value || notaryDownloading.value) return;
  const version = ++notaryVersion, target = notaryWork.value.id, userID = session.user?.id;
  notaryLoading.value = true;
  notaryError.value = "";
  try {
    const value = await api.get<NotaryRecord | null>(`/api/v1/works/${encodeURIComponent(target)}/notary`);
    if (version !== notaryVersion || session.user?.id !== userID) return;
    notaryRecord.value = value; notaryNeedsCheck.value = false;
    if (value) await verifyNotary();
    else notaryNotice.value = "当前发布版本还没有可查询的有效证书。";
  } catch (error) {
    if (version === notaryVersion) { notaryNeedsCheck.value = true; notaryError.value = `证书读取失败：${formatApiError(error)}`; }
  } finally {
    if (version === notaryVersion) notaryLoading.value = false;
  }
}

async function verifyNotary() {
  if (!notaryRecord.value || notaryChecking.value) return;
  const version = notaryVersion, userID = session.user?.id, number = notaryRecord.value.certificateNo;
  notaryChecking.value = true; notaryVerification.value = null; notaryError.value = "";
  try {
    const value = await api.get<NotaryVerification>(`/api/public/v1/notary/${encodeURIComponent(number)}`);
    if (value.certificate?.certificateNo !== number) throw new Error("验真返回的证书编号不一致");
    if (version === notaryVersion && session.user?.id === userID && notaryRecord.value?.certificateNo === number) notaryVerification.value = value;
  } catch (failure) { if (version === notaryVersion) notaryError.value = `证书已签发，验真结果暂不可读取：${formatApiError(failure)}`; }
  finally { if (version === notaryVersion) notaryChecking.value = false; }
}

async function createNotary() {
  if (!notaryWork.value || notaryBusy.value || notaryNeedsCheck.value || notaryRecord.value) return;
  const version = notaryVersion, userID = session.user?.id, target = notaryWork.value.id;
  notaryCreating.value = true;
  notaryError.value = "";
  try {
    const value = await api.post<NotaryRecord>(`/api/v1/works/${encodeURIComponent(target)}/notary`);
    if (version !== notaryVersion || session.user?.id !== userID) return;
    if (!value.certificateNo || value.workId !== target) throw new Error("证书返回不完整");
    notaryRecord.value = value; notaryNotice.value = "数字存证证书已生成。";
    await verifyNotary();
  } catch (error) {
    if (version === notaryVersion) {
      notaryNeedsCheck.value = !(error instanceof ApiError) || error.commitUnconfirmed || error.status >= 500 || error.status === 409;
      notaryError.value = notaryNeedsCheck.value ? "签发结果未确认，请先查询证书记录，当前操作不会自动重复签发。" : formatApiError(error);
    }
  } finally {
    if (version === notaryVersion) notaryCreating.value = false;
  }
}

async function downloadNotary() {
  if (!notaryWork.value || notaryBusy.value || !notaryRecord.value) return;
  const version = notaryVersion, userID = session.user?.id, target = notaryWork.value.id;
  notaryDownloading.value = true; notaryError.value = "";
  try {
    const artifact = await api.post<Artifact>(`/api/v1/works/${encodeURIComponent(target)}/notary/certificate`);
    if (version !== notaryVersion || session.user?.id !== userID) return;
    await downloadPrivateFile(artifact.url, artifact.name, artifact);
  } catch (error) {
    if (version === notaryVersion) notaryError.value = `证书下载失败：${formatApiError(error)}`;
  } finally { if (version === notaryVersion) notaryDownloading.value = false; }
}

async function copyNotaryVerification() {
  if (!notaryRecord.value) return;
  try { await navigator.clipboard.writeText(notaryRecord.value.verificationUrl); notaryNotice.value = "验真链接已复制。"; }
  catch { notaryError.value = "复制未完成，可从下方验真地址手动复制。"; }
}

async function openPrint(work: Work) {
  menuOpen.value = "";
  await printing.begin(work);
}

function printStatusLabel(status: string) {
  return { pending_payment: "待支付", paid: "已支付", production: "生产中", shipped: "已发货", completed: "已完成", canceled: "已取消", refunded: "已退款" }[status] || status;
}

function money(cents: number) {
  return Number.isSafeInteger(cents) && cents >= 0 ? `¥${Math.floor(cents / 100)}.${String(cents % 100).padStart(2, "0")}` : "金额待核对";
}

function openSeriesDialog() {
  if (contentAction.blocked || publicationAction.blocked) return;
  seriesTitle.value = "";
  seriesDescription.value = "";
  seriesTags.value = "";
  seriesSaveError.value = "";
  seriesOpen.value = true;
}

function closeSeriesDialog() {
  if (contentAction.submitting) return;
  if (seriesEditOpen.value) closeSeriesEdit();
  else seriesOpen.value = false;
}

async function createSeries() {
  if (writesBlocked.value || seriesTagError.value) return;
  if (!seriesTitle.value.trim()) {
    toast.info("请填写系列名称");
    return;
  }
  seriesSaveError.value = "";
  const receipt = await contentAction.start({ operation: "create_series", path: "/api/v1/series", method: "POST" }, {
    title: seriesTitle.value.trim(),
    description: seriesDescription.value.trim(),
    tags: parsedSeriesTags.value,
  });
  if (!receipt) {
    if (!contentAction.needsCheck) seriesSaveError.value = contentAction.error;
    return;
  }
  if (assignOpen.value && receipt.series) {
    series.value = [receipt.series, ...series.value.filter(item => item.id !== receipt.seriesId)];
    assignSeriesID.value = receipt.series.id;
  }
  seriesOpen.value = false;
  toast.success("系列已创建");
  await load();
}

async function openSeriesEdit(item: Series) {
  if (seriesSaving.value || contentAction.blocked || publicationAction.blocked) return;
  seriesDetailVersion += 1;
  seriesOrderLoading.value = false;
  seriesOrderError.value = "";
  editingSeries.value = item;
  seriesTitle.value = item.title;
  seriesDescription.value = item.description;
  seriesTags.value = (item.tags || []).join("、");
  seriesWorks.value = [];
  seriesOrder.value = [];
  seriesSaveError.value = "";
  seriesNeedsCheck.value = false;
  seriesChecked.value = false;
  seriesEditOpen.value = true;
  await loadSeriesDetails();
}

async function loadSeriesDetails(checkOnly = false) {
  const target = editingSeries.value;
  if (!target || seriesOrderLoading.value) return;
  const version = ++seriesDetailVersion;
  const owner=session.user?.id,generation=session.generation;
  seriesOrderLoading.value = true;
  seriesOrderError.value = "";
  try {
    const result = await api.get<{ series: Series; works: Work[] }>(`/api/v1/series/${target.id}`);
    if (version !== seriesDetailVersion || editingSeries.value?.id !== target.id || owner!==session.user?.id || generation!==session.generation) return;
    if (result.series.id !== target.id) throw new Error("未能读取当前系列，请重新查询。");
    editingSeries.value = result.series;
    seriesWorks.value = result.works;
    if (!checkOnly) {
      seriesTitle.value = result.series.title;
      seriesDescription.value = result.series.description;
      seriesTags.value = (result.series.tags || []).join("、");
      seriesOrder.value = result.works.map(work => work.id);
    }
    seriesChecked.value = checkOnly;
    seriesNeedsCheck.value = false;
    seriesSaveError.value = "";
  } catch (error) {
    if (version === seriesDetailVersion) seriesOrderError.value = formatApiError(error);
  } finally {
    if (version === seriesDetailVersion) seriesOrderLoading.value = false;
  }
}

function closeSeriesEdit() {
  if (seriesSaving.value) return;
  seriesDetailVersion += 1;
  seriesOrderLoading.value = false;
  seriesEditOpen.value = false;
}

function useSavedSeries() {
  if (!editingSeries.value || seriesSaving.value) return;
  seriesTitle.value = editingSeries.value.title;
  seriesDescription.value = editingSeries.value.description;
  seriesTags.value = (editingSeries.value.tags || []).join("、");
  seriesOrder.value = seriesWorks.value.map(work => work.id);
  seriesChecked.value = false;
  seriesSaveError.value = "";
}

function seriesWorkTitle(workID: string) {
  return seriesTitles.value.get(workID) || workID;
}

function moveSeriesWork(index: number, offset: number) {
  const target = index + offset;
  if (target < 0 || target >= seriesOrder.value.length) return;
  const next = [...seriesOrder.value];
  [next[index], next[target]] = [next[target], next[index]];
  seriesOrder.value = next;
}

async function saveSeriesEdit() {
  if (!editingSeries.value || seriesSaving.value || seriesOrderLoading.value || seriesOrderError.value || seriesNeedsCheck.value || writesBlocked.value) return;
  if (!seriesTitle.value.trim() || seriesTagError.value) return;
  const target = editingSeries.value;
  const input = {
    title: seriesTitle.value.trim(),
    description: seriesDescription.value.trim(),
    tags: parsedSeriesTags.value,
    workOrder: [...seriesOrder.value],
    expectedUpdatedAt: target.updatedAt,
  };
  seriesSaving.value = true;
  seriesSaveError.value = "";
  try {
    const result = await contentAction.start({operation:'patch_series',path:`/api/v1/series/${target.id}`,method:'PATCH',seriesId:target.id,expectedUpdatedAt:target.updatedAt},input);
    if (!result) {
      seriesSaveError.value = contentAction.error;
      if (!contentAction.needsCheck && contentAction.failedStatus === 409) seriesNeedsCheck.value = true;
      return;
    }
    toast.success("系列已更新");
    seriesEditOpen.value = false;
    await load();
  } catch (error) {
    seriesSaveError.value = formatApiError(error);
    if (error instanceof ApiError && (error.commitUnconfirmed || error.status === 409)) seriesNeedsCheck.value = true;
  } finally {
    seriesSaving.value = false;
  }
}

async function toggleSeriesPublish(item: Series) {
  if (contentAction.blocked || publicationAction.blocked) return;
  const next = item.status === "published" ? "draft" : "published";
  if (next === "published" && !window.confirm(`确认发布系列《${item.title}》？发布后可在公共站系列页展示。`)) return;
  if (await contentAction.start({operation:'patch_series',path:`/api/v1/series/${item.id}`,method:'PATCH',seriesId:item.id,expectedUpdatedAt:item.updatedAt}, { status: next, expectedUpdatedAt: item.updatedAt })) {
    toast.success(next === "published" ? "系列已发布" : "系列已转为草稿");
    await load();
  } else if (!contentAction.needsCheck) toast.error(contentAction.error);
}

function openAssignSeries(work: Work) {
  if (contentAction.blocked || publicationAction.blocked) return;
  menuOpen.value = "";
  assignWork.value = work;
  assignSeriesID.value = work.seriesId || series.value[0]?.id || "";
  assignOpen.value = true;
}

async function assignSeries() {
  if (!assignWork.value || !assignSeriesID.value || contentAction.blocked) return;
  const work=assignWork.value;
  if (await contentAction.start(...workChange(work.id, work.updatedAt, assignSeriesID.value))) {
    assignOpen.value = false;
    toast.success("作品已加入系列");
    await load();
  } else if (!contentAction.needsCheck) toast.error(contentAction.error);
}

function openCoverEditor(work: Work) {
  if (contentAction.blocked || publicationAction.blocked) return;
  menuOpen.value = "";
  coverError.value = "";
  coverWork.value = work;
  coverEditOpen.value = true;
}

async function saveCover(file: File) {
  if (!coverWork.value || coverSaving.value || contentAction.blocked) return;
  coverSaving.value = true;
  coverError.value = "";
  const work = coverWork.value, owner=session.user?.id,generation=session.generation;
  try {
    const asset = await api.upload<Asset>("/api/v1/media/uploads", file);
    if (owner!==session.user?.id || generation!==session.generation || coverWork.value?.id!==work.id) return;
    if (!await contentAction.start({operation:'patch_work',path:`/api/v1/works/${work.id}`,method:'PATCH',workId:work.id,expectedUpdatedAt:work.updatedAt}, { coverUrl: asset.url, expectedUpdatedAt: work.updatedAt })) {
      if (owner === session.user?.id && generation === session.generation && !contentAction.needsCheck) coverError.value = contentAction.error;
      return;
    }
    if (owner!==session.user?.id || generation!==session.generation || coverWork.value?.id!==work.id) return;
    toast.success("作品封面已更新");
    coverEditOpen.value = false;
    coverWork.value = null;
    await load();
  } catch (error) {
    if (owner === session.user?.id && generation === session.generation) coverError.value = formatApiError(error);
  } finally {
    if (owner===session.user?.id && generation===session.generation) coverSaving.value = false;
  }
}

function closeCoverEditor() {
  if (coverSaving.value) return;
  coverEditOpen.value = false;
  coverWork.value = null;
}

async function inspectContentOperation() {
  const original=contentAction.pending;
  if (!original || !await contentAction.inspect()) return;
  seriesOpen.value=false; assignOpen.value=false; coverEditOpen.value=false;
  if (seriesEditOpen.value && original.seriesId===editingSeries.value?.id) await loadSeriesDetails(true);
  toast.success('原内容操作已核对，正在读取当前资料');
  await load();
}

async function finishRetriedContent(receipt: unknown) {
  if (!receipt) return;
  contentReentry.value=false;contentRetryFields.value=[];contentRetryError.value='';
  seriesOpen.value=false;assignOpen.value=false;coverEditOpen.value=false;
  await load();toast.success('原内容操作已确认，当前资料已重新读取');
}

async function retryContentOperation() {
  if (!contentAction.canRetry || !contentAction.hasOriginalBody) return;
  await finishRetriedContent(await contentAction.retryOriginal());
}

function reenterContentInput() {
  if (!contentAction.canRetry) return;
  contentReentry.value=true;contentRetryError.value='';
  const original=contentAction.pending;
  contentRetryFields.value=original?.operation==='create_series' ? ['title','description','tags'] : original?.operation==='patch_work' ? ['seriesId'] : original?.operation==='patch_series' ? ['title','description','tags','workOrder'] : [];
  if (original?.fields) contentRetryFields.value=[...original.fields];
  Object.assign(contentRetryForm,{title:seriesTitle.value,description:seriesDescription.value,tags:seriesTags.value,seriesId:'',coverUrl:'',status:'draft',workOrder:seriesOrder.value.join('\n')});
}

async function retryEnteredContent() {
  if (!contentAction.canRetry || contentAction.submitting || contentAction.checking) return;
  const input: Record<string,unknown>={};
  for (const field of contentRetryFields.value) {
    if (field==='tags') input.tags=contentRetryForm.tags.split(/[、,，]/).map(value=>value.trim()).filter(Boolean);
    else if (field==='workOrder') input.workOrder=contentRetryForm.workOrder.split(/\r?\n|[、,，]/).map(value=>value.trim()).filter(Boolean);
    else if (Object.prototype.hasOwnProperty.call(contentRetryForm,field)) input[field]=contentRetryForm[field as keyof typeof contentRetryForm].trim();
  }
  if (contentAction.pending?.operation==='create_series' && !String(input.title||'').trim()) {contentRetryError.value='请填写原系列名称。';return;}
  contentReentry.value=false;
  await finishRetriedContent(await contentAction.retryOriginal(input));
}

function abandonContentRecovery() {
  if (!contentAction.canAbandon || !window.confirm('只清除本页的恢复标识，服务器已提交的操作不会被取消。确认放弃本地恢复吗？')) return;
  if (contentAction.abandon()) {contentReentry.value=false;contentRetryFields.value=[];contentRetryError.value='';void load();}
}

watch([activeType, statusFilter, activeSeries, sortOrder, recycleView], () => {
  page.value = 1;
  void load();
});
watch(search, () => { resetSelection(); onSearchInput(); });
watch([() => session.user?.id, () => session.user?.status, () => session.generation, singleBlocked], resetSelection, { flush: "sync" });
watch(() => session.generation, () => {
  ownerRequest?.abort();
  ownerCheck.value = "ready";
});
watch(viewMode, (mode) => localStorage.setItem("starpage.studio.worksView", mode));
onBeforeRouteLeave(() => session.signedIn === false || !printing.busy && !notaryCreating.value && !publicationAction.blocked && !contentAction.blocked);
watch([() => session.user?.id, () => session.generation], () => publicationAction.restore());
watch([() => session.user?.id, () => session.generation], () => {
  contentAction.restore(); loadVersion++; seriesDetailVersion++;
  contentReentry.value=false;contentRetryFields.value=[];contentRetryError.value='';
  Object.assign(contentRetryForm,{title:'',description:'',tags:'',seriesId:'',coverUrl:'',status:'draft',workOrder:''});
  works.value=[];series.value=[];total.value=0;loadError.value='';menuOpen.value='';page.value=1;
  coverWork.value=null;coverEditOpen.value=false;coverSaving.value=false;coverError.value='';
  assignWork.value=null;assignOpen.value=false;assignSeriesID.value='';
  editingSeries.value=null;seriesEditOpen.value=false;seriesOpen.value=false;seriesSaving.value=false;seriesWorks.value=[];seriesOrder.value=[];seriesTitle.value='';seriesDescription.value='';seriesTags.value='';seriesOrderLoading.value=false;seriesSaveError.value='';
  if (session.signedIn !== false) void load();
});
watch(() => session.user?.id, () => { notaryVersion++; notaryOpen.value=false; notaryWork.value=null; notaryRecord.value=null; notaryVerification.value=null; notaryLoading.value=false; notaryChecking.value=false; notaryCreating.value=false; notaryDownloading.value=false; });
onMounted(() => {
  window.addEventListener("storage", onStorage);
	publicationAction.restore();
	contentAction.restore();
  const saved = localStorage.getItem("starpage.studio.worksView");
  if (saved === "list" || saved === "grid") viewMode.value = saved;
  void load();
});
onBeforeUnmount(() => {
  window.removeEventListener("storage", onStorage);
  ownerRequest?.abort();
	publicationAction.reset();
	contentAction.reset();
  notaryVersion++;
  seriesDetailVersion += 1;
  loadVersion += 1;
  if (searchTimer) window.clearTimeout(searchTimer);
});
</script>

<template>
  <div class="works-view" @keydown="onSelectionKey">
    <ContentRecovery :open="contentAction.needsCheck && !contentAction.submitting && !contentReentry" :busy="contentAction.checking" :error="contentAction.error" :can-retry="contentAction.canRetry" :has-original-body="contentAction.hasOriginalBody" :can-abandon="contentAction.canAbandon" :retry-busy="contentAction.submitting" @inspect="inspectContentOperation" @retry="retryContentOperation" @edit="reenterContentInput" @abandon="abandonContentRecovery" />
    <AppModal :open="contentReentry" title="重新填写原内容操作" width="600px" @close="contentReentry = false">
      <p class="muted-label">请按首次提交时的内容重新填写，系统将沿用原操作目标和版本。</p>
      <p v-if="contentRetryError" class="series-edit-error" role="alert">{{ contentRetryError }}</p>
      <div v-if="contentAction.pending && ['create_series','patch_series','patch_work'].includes(contentAction.pending.operation)" class="works-reentry">
        <fieldset class="reentry-choices">
          <legend>选择原来修改的资料</legend>
          <label v-for="option in contentRetryOptions" :key="option.key">
            <input v-model="contentRetryFields" type="checkbox" :value="option.key" />{{ option.label }}
          </label>
        </fieldset>
        <label v-if="contentRetryFields.includes('title')" class="field"><span>原名称</span><input v-model="contentRetryForm.title" maxlength="40" /></label>
        <label v-if="contentRetryFields.includes('description')" class="field"><span>原简介</span><textarea v-model="contentRetryForm.description" rows="3" maxlength="300" /></label>
        <label v-if="contentRetryFields.includes('tags')" class="field"><span>原标签</span><input v-model="contentRetryForm.tags" placeholder="用逗号分隔" /></label>
        <label v-if="contentRetryFields.includes('seriesId')" class="field"><span>原所属系列</span><select v-model="contentRetryForm.seriesId"><option value="">不加入系列</option><option v-for="item in series" :key="item.id" :value="item.id">{{ item.title }}</option></select></label>
        <label v-if="contentRetryFields.includes('coverUrl')" class="field"><span>原封面地址</span><input v-model="contentRetryForm.coverUrl" placeholder="填写原来选用的素材地址" /></label>
        <label v-if="contentRetryFields.includes('status')" class="field"><span>原发布状态</span><select v-model="contentRetryForm.status"><option value="draft">草稿</option><option value="published">已发布</option></select></label>
        <label v-if="contentRetryFields.includes('workOrder')" class="field"><span>原作品顺序</span><textarea v-model="contentRetryForm.workOrder" rows="4" placeholder="每行填写一部原作品的编号，按当时的顺序排列" /></label>
      </div>
      <p v-else class="muted-label">恢复、复制和删除使用原操作目标，无需补充创作资料。再次提交前请确认这仍是你希望完成的操作。</p>
      <template #footer><button class="secondary-button" @click="contentReentry = false">返回查询</button><button class="primary-button" :disabled="!contentAction.canRetry || contentAction.submitting || contentAction.checking" @click="retryEnteredContent">使用原请求重试</button></template>
    </AppModal>
    <header class="page-heading works-heading">
      <div>
        <h2>{{ recycleView ? "回收站" : "我的作品" }}</h2>
        <p v-if="recycleView">作品可恢复为草稿，彻底删除后无法找回。</p>
      </div>
      <div class="heading-actions">
        <button class="secondary-button" :class="{ 'recycle-active': recycleView }" @click="toggleRecycle">
          <AppIcon :name="recycleView ? 'chevron-left' : 'trash'" :size="17" /> {{ recycleView ? "返回作品" : "回收站" }}
        </button>
        <button v-if="!recycleView" class="secondary-button" :disabled="writesBlocked" @click="openSeriesDialog">
          <AppIcon name="layers" :size="17" /> 新建系列
        </button>
        <button v-if="!recycleView" class="primary-button" @click="createWork">
          <AppIcon name="plus" :size="18" /> {{ createLabel }}
        </button>
      </div>
    </header>

    <section class="works-controls" aria-label="查找作品">
      <div class="works-toolbar">
        <div v-if="!recycleView" class="works-type-tabs" role="group" aria-label="作品类型">
          <button
            v-for="tab in typeTabs" :key="tab.key"
            :class="{ active: activeType === tab.key }" :aria-pressed="activeType === tab.key" @click="setType(tab.key)"
          >
            <AppIcon :name="tab.icon" :size="18" />{{ tab.label }}
          </button>
        </div>
        <div class="works-tools">
          <div class="search-field">
            <AppIcon name="search" :size="18" />
            <input id="studio-work-search" ref="searchInput" v-model="search" type="search" aria-label="搜索作品名称" placeholder="搜索作品名称" />
            <button v-if="search" type="button" aria-label="清除搜索" @click="clearSearch"><AppIcon name="close" :size="16" /></button>
          </div>
          <button
            v-if="!recycleView" class="secondary-button works-filter-toggle"
            :aria-expanded="filterOpen" aria-controls="works-filters" @click="filterOpen = !filterOpen"
          >
            <AppIcon name="filter" :size="17" /> 筛选 <AppIcon :name="filterOpen ? 'chevron-up' : 'chevron-down'" :size="15" />
          </button>
        </div>
      </div>
      <div v-if="filterOpen && !recycleView" id="works-filters" class="works-filter-panel">
        <div class="filter-group" role="group" aria-label="发布状态">
          <span>发布状态</span>
          <div class="filter-chips">
            <button
              v-for="option in statusOptions" :key="option.value" :class="{ active: statusFilter === option.value }"
              :aria-pressed="statusFilter === option.value" @click="statusFilter = option.value"
            >{{ option.label }}</button>
          </div>
        </div>
        <div class="filter-group" role="group" aria-label="排序">
          <span>排序</span>
          <div class="filter-chips">
            <button
              v-for="option in sortOptions" :key="option.value" :class="{ active: sortOrder === option.value }"
              :aria-pressed="sortOrder === option.value" @click="sortOrder = option.value"
            >{{ option.label }}</button>
          </div>
        </div>
        <div v-if="series.length" class="filter-group" role="group" aria-label="系列">
          <span>系列</span>
          <div class="filter-chips works-series-options">
            <button :class="{ active: !activeSeries }" :aria-pressed="!activeSeries" @click="activeSeries = ''">全部</button>
            <button
              v-for="item in series" :key="item.id" :class="{ active: activeSeries === item.id }"
              :aria-pressed="activeSeries === item.id" @click="activeSeries = activeSeries === item.id ? '' : item.id"
            >{{ item.title }}</button>
          </div>
        </div>
      </div>
      <div v-if="selectedSeries && !recycleView" class="active-series-banner">
        <div class="series-cover-mini" v-media-background="selectedSeries.coverUrl">
          <AppIcon v-if="!selectedSeries.coverUrl" name="layers" :size="20" />
        </div>
        <div class="works-series-copy">
          <strong>{{ selectedSeries.title }}</strong>
          <span>系列共 {{ selectedSeries.workCount }} 部作品 · {{ statusLabel(selectedSeries.status) }}</span>
        </div>
        <div class="works-series-actions">
          <button class="secondary-button" :disabled="writesBlocked" @click="openSeriesEdit(selectedSeries)">
            <AppIcon name="settings" :size="16" /> 管理系列
          </button>
          <button class="ghost-button" :disabled="writesBlocked" @click="toggleSeriesPublish(selectedSeries)">
            {{ selectedSeries.status === "published" ? "转为草稿" : "发布系列" }}
          </button>
          <button class="ghost-button" @click="activeSeries = ''"><AppIcon name="close" :size="16" /> 清除筛选</button>
        </div>
      </div>
    </section>

    <div ref="resultsHeading" class="works-results-heading" tabindex="-1">
      <span role="status">{{ loading ? "正在加载作品…" : loadError ? "加载失败" : `共 ${total} 个作品` }}</span>
      <span v-if="!loading && !loadError && total" class="works-sort-label">{{ selectedSort }}</span>
      <div v-if="hasFilters" class="works-applied-filters">
        <button v-if="search.trim()" class="works-filter-tag" :aria-label="`清除搜索条件：${search.trim()}`" @click="clearSearch">
          <span>{{ search.trim() }}</span><AppIcon name="close" :size="14" />
        </button>
        <button v-if="statusFilter !== 'all' && !recycleView" class="works-filter-tag" :aria-label="`清除状态：${selectedStatus}`" @click="statusFilter = 'all'">
          {{ selectedStatus }} <AppIcon name="close" :size="14" />
        </button>
        <button class="text-button" @click="clearFilters">清除条件</button>
      </div>
      <button
        v-if="!selecting && !batchPanel?.active && selectableIds.size" ref="selectTrigger"
        class="ghost-button works-select-trigger" :disabled="writesBlocked" @click="selecting = true"
      >
        <span class="works-select-icon"><AppIcon name="check" :size="13" :stroke-width="2.5" /></span>批量选择
      </button>
      <div class="works-view-toggle" role="group" aria-label="显示方式">
        <button class="view-switch" :class="{ active: viewMode === 'grid' }" :aria-pressed="viewMode === 'grid'" aria-label="网格视图" title="网格视图" @click="viewMode = 'grid'">
          <AppIcon name="grid" :size="18" />
        </button>
        <button class="view-switch" :class="{ active: viewMode === 'list' }" :aria-pressed="viewMode === 'list'" aria-label="列表视图" title="列表视图" @click="viewMode = 'list'">
          <AppIcon name="menu" :size="19" />
        </button>
      </div>
    </div>

    <div v-if="ownerCheck === 'failed'" class="page-load-error" role="alert">
      <span>登录状态有变化，请核对当前账号后再操作。</span>
      <button class="secondary-button" @click="checkOwner">重新核对账号</button>
    </div>
    <span v-else-if="ownerCheck === 'checking'" role="status">正在核对当前账号…</span>
    <WorkBatchPanel v-else
      ref="batchPanel" :selecting="selecting" :selected="selection" :selectable-count="selectableIds.size"
      :works="works" :series="series" :blocked="singleBlocked" :work-type="activeType"
      @toggle-all="togglePage" @cancel="cancelSelection" @started="resetSelection" @refresh="load" @finished="focusSelectionTrigger"
    />

    <div v-if="loading" class="works-grid" :class="viewMode" aria-busy="true" aria-label="正在加载作品">
      <div v-for="i in 6" :key="i" class="skeleton-card" aria-hidden="true">
        <div class="skeleton work-tile-cover" />
        <div class="work-tile-body"><div class="skeleton line" /><div class="skeleton line short" /></div>
        <div class="work-tile-foot"><div class="skeleton works-action-skeleton" /></div>
      </div>
    </div>
    <div v-else-if="loadError" class="page-load-error" role="alert">
      <AppIcon name="refresh" :size="26" />
      <strong>作品暂时无法加载</strong>
      <p>{{ loadError }}</p>
      <button class="secondary-button" @click="load">重新加载</button>
    </div>
    <div v-else-if="works.length" class="works-grid" :class="[viewMode, { selecting }]">
      <article
        v-for="work in works" :key="work.id" class="work-tile"
        :class="{ 'recycle-tile': recycleView, 'menu-open': menuOpen === work.id, 'is-selected': selecting && selectedIds.has(work.id) }"
      >
        <div
          class="work-tile-cover"
          :class="{ wide: work.ratio === '16:9', fitted: !['4:3', '16:9'].includes(work.ratio) }"
        >
          <img
            v-if="work.coverUrl" :key="work.coverUrl" v-media-src="work.coverUrl" alt="" loading="lazy"
            @error="($event.target as HTMLImageElement).hidden = true"
            @load="($event.target as HTMLImageElement).hidden = false"
          />
          <span class="work-cover-placeholder">
            <AppIcon :name="workIcon(work)" :size="30" />
            {{ work.coverUrl ? "封面暂不可用" : "暂无封面" }}
          </span>
        </div>
        <div class="work-tile-body">
          <div class="work-title-row">
            <h3 :title="selecting ? selectionTitle(work, works) : work.title">
              <button v-if="!selecting && !recycleView && canEdit(work)" class="work-title-link" @click="openWork(work)">{{ work.title }}</button>
              <a v-else-if="!selecting && !recycleView && work.coverUrl" class="work-title-link" v-media-href="work.coverUrl" target="_blank" rel="noreferrer">{{ work.title }}</a>
              <template v-else>{{ selecting ? selectionTitle(work, works) : work.title }}</template>
            </h3>
            <span class="badge" :class="work.status">{{ statusLabel(work.status) }}</span>
          </div>
          <p :title="workDetails(work)">{{ workDetails(work) }}</p>
          <div class="work-info">
            <div v-if="!recycleView" class="work-metrics">
              <span :aria-label="`${work.likeCount} 次点赞`" title="点赞"><AppIcon name="heart" :size="15" /> {{ work.likeCount }}</span>
              <span :aria-label="`${work.viewCount} 次阅读`" title="阅读"><AppIcon name="eye" :size="16" /> {{ work.viewCount }}</span>
            </div>
            <time v-if="work.updatedAt" :datetime="work.updatedAt">{{ formatDate(work.updatedAt) }} 更新</time>
          </div>
        </div>
        <label v-if="selecting" class="work-selection">
          <input
            type="checkbox" :checked="selectedIds.has(work.id)" :disabled="!selectableIds.has(work.id)"
            :aria-label="`选择作品：${selectionTitle(work, works)}`" @change="toggleWork(work.id)" @keydown.enter.prevent="toggleWork(work.id)"
          />
          <span v-if="selectableIds.has(work.id)" class="work-checkmark">
            <AppIcon v-if="selectedIds.has(work.id)" name="check" :size="17" :stroke-width="2.5" />
          </span>
          <span v-else class="work-readonly">只读</span>
        </label>
        <div v-else class="work-tile-foot">
          <template v-if="!recycleView">
            <div class="work-tile-hover">
              <button v-if="canEdit(work)" class="cover-action" :aria-label="`编辑作品：${work.title}`" @click="openWork(work)">
                <AppIcon name="edit" :size="16" /> 继续编辑
              </button>
              <a v-else-if="work.coverUrl" class="cover-action" v-media-href="work.coverUrl" target="_blank" rel="noreferrer">
                <AppIcon name="eye" :size="16" /> 查看图片
              </a>
              <button v-if="canEdit(work)" class="cover-action soft" @click="editStory(work)">
                <AppIcon v-if="work.type === 'book'" name="sparkles" :size="16" />
                {{ work.type === "video" ? "四步视频" : work.type === "card" ? "卡牌工坊" : "四步" }}
              </button>
            </div>
            <div class="work-menu-wrap">
              <button
                class="icon-button mini" :aria-label="`${work.title}的更多操作`" title="更多操作"
                aria-haspopup="dialog" :aria-expanded="menuOpen === work.id" :aria-controls="menuOpen === work.id ? `work-menu-${work.id}` : undefined"
                @click="menuOpen = work.id"
              ><AppIcon name="more" :size="20" /></button>
            </div>
          </template>
          <div v-else class="recycle-actions">
            <button class="cover-action" :disabled="writesBlocked" @click="restoreWork(work)"><AppIcon name="undo" :size="16" /> 恢复</button>
            <button class="cover-action danger" :disabled="writesBlocked" @click="purgeWork(work)"><AppIcon name="trash" :size="16" /> 彻底删除</button>
          </div>
        </div>
      </article>
    </div>
    <div v-else class="empty-state works-empty" :class="{ 'empty-library': !hasFilters && !recycleView }">
      <div v-if="!hasFilters && !recycleView" class="works-shelf" aria-hidden="true" />
      <span v-else class="empty-orb"><AppIcon :name="hasFilters ? 'search' : 'trash'" :size="24" /></span>
      <div class="works-empty-copy">
        <strong>{{ emptyTitle }}</strong>
        <p>{{ emptyHint }}</p>
        <button v-if="hasFilters" class="secondary-button" @click="clearFilters">清除搜索与筛选</button>
        <button v-else-if="recycleView" class="secondary-button" @click="toggleRecycle">返回我的作品</button>
        <button v-else class="primary-button" @click="createWork"><AppIcon name="plus" :size="17" /> {{ createLabel }}</button>
      </div>
    </div>
    <nav v-if="!loadError && total > pageSize" class="works-pagination" aria-label="作品分页">
      <span>第 {{ page }} / {{ pageCount }} 页 · 每页 {{ pageSize }} 个</span>
      <div>
        <button class="secondary-button" :disabled="loading || page === 1" @click="changePage(page - 1)"><AppIcon name="chevron-left" :size="16" /> 上一页</button>
        <button class="secondary-button" :disabled="loading || page >= pageCount" @click="changePage(page + 1)">下一页 <AppIcon name="chevron-right" :size="16" /></button>
      </div>
    </nav>

    <AppModal :open="Boolean(menuWork)" title="作品操作" width="412px" @close="menuOpen = ''">
      <div v-if="menuWork" :id="`work-menu-${menuWork.id}`" class="works-action-drawer">
        <div class="drawer-work">
          <div class="drawer-work-cover" v-media-background="menuWork.coverUrl">
            <AppIcon v-if="!menuWork.coverUrl" :name="workIcon(menuWork)" :size="24" />
          </div>
          <div>
            <h3>{{ menuWork.title }}</h3>
            <p>{{ [statusLabel(menuWork.status), workDetails(menuWork)].filter(Boolean).join(" · ") }}</p>
            <p v-if="menuSeries">所属系列 · {{ menuSeries.title }}</p>
          </div>
        </div>
        <div class="work-menu">
          <button v-if="canEdit(menuWork)" @click="openWork(menuWork)"><AppIcon name="edit" :size="18" /> 编辑作品</button>
          <button v-if="menuWork.type !== 'audio'" :disabled="writesBlocked" @click="openCoverEditor(menuWork)"><AppIcon name="image" :size="18" /> 裁剪封面</button>
          <button v-if="menuWork.type === 'book'" @click="editStory(menuWork)"><AppIcon name="sparkles" :size="18" /> 四步创作</button>
          <button v-if="menuWork.type === 'book'" :disabled="writesBlocked" @click="openAssignSeries(menuWork)"><AppIcon name="layers" :size="18" /> 加入系列</button>
          <button :disabled="writesBlocked" @click="duplicateWork(menuWork)"><AppIcon name="copy" :size="18" /> 创建副本</button>
          <button class="drawer-publish" :disabled="writesBlocked" @click="togglePublish(menuWork)">
            <AppIcon :name="['published', 'pending'].includes(menuWork.status) ? 'eye-off' : 'upload'" :size="18" />
            {{ ["published", "pending"].includes(menuWork.status) ? "取消发布" : "提交发布" }}
          </button>
          <button v-if="menuWork.status === 'published'" @click="openNotary(menuWork)"><AppIcon name="shield" :size="18" /> 数字存证</button>
          <button v-if="menuWork.type === 'book' && menuWork.status === 'published'" @click="openPrint(menuWork)"><AppIcon name="book" :size="18" /> 制作实体书</button>
        </div>
      </div>
      <template #footer>
        <button v-if="menuWork" class="ghost-button works-drawer-remove danger" :disabled="writesBlocked" @click="removeWork(menuWork)">
          <AppIcon name="trash" :size="17" /> 移入回收站
        </button>
        <button class="secondary-button" @click="menuOpen = ''">关闭</button>
      </template>
    </AppModal>

    <PublicationRecovery :open="publicationAction.needsCheck && !publicationAction.submitting" :busy="publicationAction.submitting || publicationAction.checking" :can-retry="publicationAction.canRetry" :error="publicationAction.error" @inspect="publicationAction.inspect" @retry="publicationAction.retry" />

    <AppModal :open="assignOpen" title="加入系列" width="480px" :closable="!contentAction.submitting" @close="assignOpen = false">
      <div class="series-assignment">
        <strong>{{ assignWork?.title }}</strong>
        <label v-if="series.length" class="field">
          <span>选择系列</span>
          <select v-model="assignSeriesID" :disabled="writesBlocked || loading">
            <option value="" disabled>请选择一个系列</option>
            <option v-for="item in series" :key="item.id" :value="item.id">{{ item.title }} · {{ item.workCount }} 本</option>
          </select>
        </label>
        <p v-else class="small-empty">还没有系列，请先创建一个系列。</p>
        <button class="text-button" :disabled="writesBlocked || loading" @click="openSeriesDialog">
          <AppIcon name="plus" :size="16" /> 新建系列
        </button>
      </div>
      <template #footer>
        <button class="secondary-button" :disabled="contentAction.submitting" @click="assignOpen = false">取消</button>
        <button class="primary-button" :disabled="!assignSeriesID || writesBlocked || loading" @click="assignSeries">
          {{ contentAction.submitting && !seriesOpen ? "加入中…" : "加入系列" }}
        </button>
      </template>
    </AppModal>

    <AppModal
      :open="seriesOpen || seriesEditOpen" :title="seriesEditOpen ? '管理系列' : '创建一个系列'"
      :width="seriesEditOpen ? '620px' : '520px'" :closable="!seriesSaving && !contentAction.submitting"
      @close="closeSeriesDialog"
    >
      <div class="works-series-form">
        <p v-if="seriesEditOpen && seriesOrderLoading" class="muted-label" role="status">正在读取完整系列与作品顺序…</p>
        <div v-if="seriesEditOpen && seriesOrderError" class="series-edit-error" role="alert">
          <p>{{ seriesOrderError }}</p>
          <button class="secondary-button" :disabled="seriesOrderLoading" @click="loadSeriesDetails(seriesNeedsCheck)">重新查询系列</button>
        </div>
        <div v-if="seriesSaveError && !contentAction.needsCheck" class="series-edit-error" role="alert">
          <p>{{ seriesSaveError }}</p>
          <button v-if="seriesEditOpen && seriesNeedsCheck && !seriesOrderError" class="secondary-button" :disabled="seriesOrderLoading" @click="loadSeriesDetails(true)">
            查询已保存资料
          </button>
        </div>
        <div v-if="seriesEditOpen && seriesChecked" class="series-edit-review" role="status">
          <strong>已保存系列：{{ editingSeries?.title }}</strong>
          <p>{{ editingSeries?.description || "暂无简介" }}</p>
          <p>已读取 {{ seriesWorks.length }} 部作品。本页输入保留，继续保存会使用刚查询到的版本。</p>
          <button class="secondary-button" :disabled="seriesSaving || writesBlocked" @click="useSavedSeries">使用已保存资料</button>
        </div>
        <fieldset class="series-edit-fields" :disabled="seriesFieldsDisabled">
          <label class="field">
            <span>系列名称</span>
            <input v-model="seriesTitle" maxlength="40" required placeholder="填写系列名称" />
          </label>
          <label class="field">
            <span>系列简介</span>
            <textarea v-model="seriesDescription" rows="3" maxlength="300" placeholder="这个系列讲的是怎样的故事？" />
          </label>
          <label class="field">
            <span>标签 <small class="field-hint">用逗号分隔，最多 8 个</small></span>
            <input v-model="seriesTags" :aria-invalid="Boolean(seriesTagError)" placeholder="每个标签最多 20 个字" />
            <small v-if="seriesTagError" class="series-tag-error" role="alert">{{ seriesTagError }}</small>
          </label>
          <div v-if="seriesEditOpen && !seriesOrderLoading && !seriesOrderError" class="field">
            <span>作品顺序 <small class="field-hint">公共系列页按此顺序展示</small></span>
            <ol v-if="seriesOrder.length" class="series-order-list">
              <li v-for="(workID, index) in seriesOrder" :key="workID" class="series-order-row">
                <span class="series-order-index">{{ index + 1 }}</span>
                <strong>{{ seriesWorkTitle(workID) }}</strong>
                <button class="icon-button mini" :disabled="index === 0" :aria-label="`上移《${seriesWorkTitle(workID)}》`" @click="moveSeriesWork(index, -1)">
                  <AppIcon name="chevron-up" :size="16" />
                </button>
                <button class="icon-button mini" :disabled="index === seriesOrder.length - 1" :aria-label="`下移《${seriesWorkTitle(workID)}》`" @click="moveSeriesWork(index, 1)">
                  <AppIcon name="chevron-down" :size="16" />
                </button>
              </li>
            </ol>
            <div v-else class="small-empty">这个系列还没有作品，先加入作品后再排序。</div>
          </div>
        </fieldset>
      </div>
      <template #footer>
        <button class="secondary-button" :disabled="seriesSaving || contentAction.submitting" @click="closeSeriesDialog">取消</button>
        <button
          class="primary-button" :disabled="seriesFieldsDisabled || !seriesTitle.trim() || Boolean(seriesTagError) || (seriesEditOpen && seriesNeedsCheck)"
          @click="seriesEditOpen ? saveSeriesEdit() : createSeries()"
        >{{ seriesSubmitLabel }}</button>
      </template>
    </AppModal>

    <CoverCropModal
      :open="coverEditOpen"
      :work-title="coverWork?.title || ''"
      :cover-url="coverWork?.coverUrl || ''"
      :ratio="coverWork?.ratio || '4:3'"
      :saving="coverSaving"
      :save-error="coverError"
      @close="closeCoverEditor"
      @change="coverError = ''"
      @save="saveCover"
    />

    <AppModal :open="notaryOpen" :closable="!notaryBusy" title="作品数字存证" width="620px" @close="notaryOpen = false">
      <div v-if="notaryError" class="series-edit-error" role="alert">{{ notaryError }}</div><p v-if="notaryNotice" class="print-notice" role="status">{{ notaryNotice }}</p>
      <div v-if="notaryLoading" class="notary-loading" role="status">
        {{ notaryChecking ? "正在核对证书…" : "正在读取证书记录…" }}<div class="skeleton" />
      </div>
      <template v-else-if="notaryRecord">
        <div class="notary-certificate">
          <div class="notary-seal" :class="{ invalid: notaryVerification?.valid === false }">
            <AppIcon name="shield" :size="28" />
            <span>{{ notaryChecking ? "正在验真" : !notaryVerification ? "签发记录" : notaryVerification.valid ? "验真通过" : "验真未通过" }}</span>
          </div>
          <div class="notary-certificate-copy">
            <h3>{{ notaryRecord.title }}</h3>
            <p>{{ notaryRecord.issuer }}</p>
            <div><span>证书编号</span><strong>{{ notaryRecord.certificateNo }}</strong></div>
            <div><span>内容哈希 · {{ notaryRecord.hashAlgorithm }}</span><code>{{ notaryRecord.contentHash }}</code></div>
            <div><span>签名方式</span><strong>{{ notaryRecord.signatureMethod }}</strong></div>
            <div><span>签发时间</span><strong>{{ new Date(notaryRecord.issuedAt).toLocaleString("zh-CN") }}</strong></div>
          </div>
        </div>
        <p v-if="notaryVerification" class="print-notice" role="status">{{ notaryVerification.message }}</p><div class="notary-actions"><button class="secondary-button" :disabled="notaryBusy" @click="verifyNotary">重新验真</button><button class="secondary-button" :disabled="notaryBusy" @click="copyNotaryVerification"><AppIcon name="external" :size="15" /> 复制验真链接</button><button class="primary-button" :disabled="notaryBusy" @click="downloadNotary"><AppIcon name="download" :size="15" /> {{ notaryDownloading ? '下载中…' : '下载证书' }}</button></div>
        <label class="field"><span>验真地址</span><input :value="notaryRecord.verificationUrl" readonly @focus="($event.target as HTMLInputElement).select()" /></label>
        <p class="notary-disclaimer">证书保留签发时的发布内容和签名，后续编辑不改变这份记录。是否通过验真以查询结果为准。</p>
      </template>
      <div v-else class="notary-empty"><span class="empty-orb"><AppIcon name="shield" :size="24" /></span><h3>为《{{ notaryWork?.title }}》生成数字存证</h3><p>存证对象是当前已发布版本。签发后可下载证书，并通过证书编号公开验真。</p><button v-if="notaryNeedsCheck" class="primary-button" :disabled="notaryBusy" @click="inspectNotary">查询原证书记录</button><button v-else class="primary-button" :disabled="notaryBusy" @click="createNotary">{{ notaryCreating ? "正在生成证书…" : "生成存证证书" }}</button></div>
    </AppModal>

    <AppModal :open="printing.open" :closable="!printing.busy" title="制作实体书" width="760px" @close="printing.close()">
      <div class="print-book-head">
        <div class="print-book-cover" v-media-background="printing.order?.coverUrl || printing.work?.coverUrl" />
        <div>
          <h3>{{ printing.order?.title || printing.work?.title }}</h3>
          <p>{{ printing.order?.pageCount || printing.quote?.pageCount || printing.work?.pageCount || 0 }} 页 · 发布版本印刷 · 每单 1–10 本</p>
        </div>
      </div>
      <div v-if="printing.loading" class="print-loading" role="status"><p>正在读取印刷规格、地址与原订单…</p></div>
      <div v-if="printing.loadError" class="series-edit-error" role="alert">{{ printing.loadError }}<button class="secondary-button" :disabled="printing.busy" @click="printing.load()">重新读取</button></div>
      <div v-if="printing.error" class="series-edit-error" role="alert">{{ printing.error }}</div>
      <p v-if="printing.notice" class="print-notice" role="status">{{ printing.notice }}</p>
      <div v-if="printing.order" class="print-order-status">
        <div><span>订单状态</span><strong>{{ printStatusLabel(printing.order.status) }}</strong></div><div><span>规格</span><strong>{{ printing.order.productName }}</strong></div><div><span>数量</span><strong>{{ printing.order.copies }} 本</strong></div><div><span>实际金额</span><strong>{{ money(printing.order.amountCents) }}</strong></div>
        <p class="print-order-id">订单 {{ printing.order.id }}</p><p class="print-order-address">{{ printing.order.recipient }} · {{ printing.order.phone }}<br />{{ printing.order.addressText }}</p>
        <div v-if="printing.order.trackingNo" class="print-tracking"><AppIcon name="external" :size="15" /><span>{{ printing.order.trackingCompany }} {{ printing.order.trackingNo }}</span></div>
        <p>本订单保留下单时的发布内容和收货信息，后续编辑作品或地址不会改变它。生产与物流由后台登记。</p>
        <div class="notary-actions"><button class="secondary-button" :disabled="printing.busy" @click="printing.inspect()">查询订单状态</button><button v-if="printing.order.status==='pending_payment'" class="secondary-button" :disabled="printing.busy||printing.needsCheck" @click="printing.cancelOrder()">取消待支付订单</button><button v-else class="secondary-button" :disabled="printing.busy||printing.needsCheck" @click="printing.chooseAnother()">制作另一份</button></div>
      </div>
      <fieldset v-else-if="!printing.loading && !printing.loadError" class="print-fields" :disabled="printing.locked">
        <div class="print-product-grid"><button v-for="product in printing.products" :key="product.id" :class="{ active: printing.productID === product.id }" :aria-pressed="printing.productID===product.id" @click="printing.productID = product.id; printing.refreshQuote()"><span class="print-product-icon"><AppIcon name="book" :size="21" /></span><strong>{{ product.name }}</strong><p>{{ product.description }}</p><div><span>{{ product.binding }}</span><span>{{ product.size }}</span><span>{{ product.paper }}</span></div><b>{{ money(product.basePriceCents) }} 起 · 预计生产 {{ product.productionDays }} 天</b></button></div>
        <p v-if="!printing.products.length" class="print-notice">当前没有可用的印刷规格。</p>
        <div class="print-config-row">
          <label class="field compact"><span>印刷数量</span><select v-model.number="printing.copies" @change="printing.refreshQuote"><option v-for="n in 10" :key="n" :value="n">{{ n }} 本</option></select></label>
          <label class="field compact"><span>收货地址</span><select v-model="printing.addressID"><option value="" disabled>请选择收货地址</option><option v-for="address in printing.addresses" :key="address.id" :value="address.id">{{ address.recipient }} · {{ address.province }}{{ address.city }}{{ address.district }}</option></select></label>
          <button class="ghost-button" @click="printing.showAddressForm = !printing.showAddressForm"><AppIcon name="plus" :size="14" /> 新地址</button>
        </div>
        <div v-if="printing.showAddressForm" class="print-address-form">
          <div class="print-form-grid"><label class="field"><span>收货人</span><input v-model="printing.addressForm.recipient" maxlength="30" /></label><label class="field"><span>手机号</span><input v-model="printing.addressForm.phone" inputmode="tel" maxlength="11" /></label></div>
          <div class="print-form-grid three"><label class="field"><span>省</span><input v-model="printing.addressForm.province" maxlength="40" /></label><label class="field"><span>市</span><input v-model="printing.addressForm.city" maxlength="40" /></label><label class="field"><span>区/县</span><input v-model="printing.addressForm.district" maxlength="40" /></label></div>
          <label class="field"><span>详细地址</span><input v-model="printing.addressForm.detail" maxlength="160" /></label>
          <button class="secondary-button" :disabled="printing.submitting" @click="printing.createAddress()">{{ printing.submitting ? "保存中…" : "保存收货地址" }}</button>
        </div>
        <p v-if="printing.quoting" class="print-notice" role="status">正在查询当前报价…</p>
        <div v-if="printing.quote" class="print-quote-card">
          <div><span>规格</span><strong>{{ printing.quote.product.name }}</strong></div><div><span>{{ printing.quote.pageCount }} 页 × {{ printing.quote.copies }} 本</span><strong>{{ money(printing.quote.subtotalCents) }}</strong></div><div><span>运费</span><strong>{{ money(printing.quote.shippingCents) }}</strong></div><div class="total"><span>当前报价</span><strong>{{ money(printing.quote.totalCents) }}</strong></div><p>预计 {{ new Date(printing.quote.estimatedShipAt).toLocaleDateString("zh-CN") }} 前发货；下单后请核对订单实际金额。</p>
        </div>
        <button v-if="!printing.quote&&!printing.quoting&&printing.productID" class="secondary-button" @click="printing.refreshQuote()">重新查询报价</button>
        <p class="print-notice">先生成订单，再前往订单中心核对金额和可用支付方式。付款状态以服务器查询结果为准。</p>
      </fieldset>
      <template #footer><button class="secondary-button" :disabled="printing.busy" @click="printing.close()">关闭</button><button v-if="printing.needsCheck" class="primary-button" :disabled="printing.busy" @click="printing.check()">{{ printing.addressNeedsCheck ? '重新查询地址' : '查询原订单' }}</button><button v-else-if="printing.order?.status==='pending_payment'" class="primary-button" :disabled="printing.busy" @click="printing.pay()">核对金额并前往付款</button><button v-else-if="!printing.order" class="primary-button" :disabled="printing.busy||printing.quoting||!!printing.loadError||!printing.quote||!printing.addressID" @click="printing.prepare()">{{ printing.creating ? "正在生成订单…" : "生成订单并核对金额" }}</button></template>
    </AppModal>
  </div>
</template>

<style scoped src="./works/library.css"></style>
