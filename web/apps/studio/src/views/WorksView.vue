<script setup lang="ts">
import { computed, onMounted, reactive, ref, watch } from "vue";
import { useRouter } from "vue-router";
import { formatApiError } from "@starpage/api-client";

import AppIcon from "../components/AppIcon.vue";
import AppModal from "../components/AppModal.vue";
import { api, downloadPrivateFile } from "../lib/api";
import { useToastStore } from "../stores/toast";
import type { Artifact, Asset, NotaryRecord, PrintAddress, PrintOrder, PrintProduct, PrintQuote, Series, Work, WorkList } from "../types";
import CoverCropModal from "./works/CoverCropModal.vue";

const router = useRouter();
const toast = useToastStore();
const loading = ref(true);
const works = ref<Work[]>([]);
const series = ref<Series[]>([]);
const total = ref(0);
const activeType = ref("book");
const statusFilter = ref("all");
const search = ref("");
const activeSeries = ref("");
const sortOrder = ref("updated");
const viewMode = ref<"grid" | "list">("grid");
const recycleView = ref(false);
const trashLoading = ref(false);
const menuOpen = ref("");
const filterOpen = ref(false);
const seriesOpen = ref(false);
const seriesTitle = ref("");
const seriesDescription = ref("");
const seriesTags = ref("");
const seriesEditOpen = ref(false);
const editingSeries = ref<Series | null>(null);
const seriesOrder = ref<string[]>([]);
const seriesSaving = ref(false);
const assignOpen = ref(false);
const assignWork = ref<Work | null>(null);
const assignSeriesID = ref("");
const coverEditOpen = ref(false);
const coverWork = ref<Work | null>(null);
const coverSaving = ref(false);
const notaryOpen = ref(false);
const notaryWork = ref<Work | null>(null);
const notaryRecord = ref<NotaryRecord | null>(null);
const notaryLoading = ref(false);
const notaryCreating = ref(false);
const printOpen = ref(false);
const printWork = ref<Work | null>(null);
const printProducts = ref<PrintProduct[]>([]);
const printAddresses = ref<PrintAddress[]>([]);
const printQuote = ref<PrintQuote | null>(null);
const printOrder = ref<PrintOrder | null>(null);
const printLoading = ref(false);
const printSubmitting = ref(false);
const printPaying = ref(false);
const printProductID = ref("");
const printAddressID = ref("");
const printCopies = ref(1);
const printAddressForm = reactive({
  recipient: "",
  phone: "",
  province: "",
  city: "",
  district: "",
  detail: "",
  postalCode: "",
  isDefault: true,
});
const showPrintAddressForm = ref(false);
let searchTimer: number | undefined;

const typeTabs = [
  { key: "book", label: "绘本", icon: "book" },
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
const emptyTitle = computed(() => {
  if (search.value) return "没有找到匹配的作品";
  if (activeSeries.value) return "这个系列还没有作品";
  if (activeType.value === "book") return "还没有绘本作品";
  if (activeType.value === "video") return "还没有视频作品";
  return "这个类型还没有作品";
});
const createLabel = computed(() => {
  if (activeType.value === "video") return "新建视频";
  if (activeType.value === "card") return "新建卡组";
  if (activeType.value === "image") return "生成图片";
  return "新建绘本";
});

function setType(type: string) {
  activeType.value = type;
  activeSeries.value = "";
  void load();
}

async function load() {
  loading.value = true;
  try {
    if (recycleView.value) {
      await loadTrash();
      return;
    }
    const response = await api.get<WorkList>("/api/v1/works", {
      type: activeType.value,
      status: statusFilter.value,
      seriesId: activeSeries.value,
      q: search.value.trim(),
      sort: sortOrder.value,
      pageSize: 60,
    });
    works.value = response.items;
    series.value = response.series;
    total.value = response.total;
  } catch (error) {
    toast.error(formatApiError(error));
  } finally {
    loading.value = false;
  }
}

async function loadTrash() {
  trashLoading.value = true;
  try {
    const response = await api.get<WorkList>("/api/v1/works", { view: "trash", q: search.value.trim(), pageSize: 60 });
    works.value = response.items;
    total.value = response.total;
  } catch (error) {
    toast.error(formatApiError(error));
  } finally {
    trashLoading.value = false;
    loading.value = false;
  }
}

function toggleRecycle() {
  recycleView.value = !recycleView.value;
  activeSeries.value = "";
  void load();
}

async function restoreWork(work: Work) {
  try {
    await api.post(`/api/v1/works/${work.id}/restore`);
    toast.success("作品已恢复到草稿");
    await loadTrash();
  } catch (error) {
    toast.error(formatApiError(error));
  }
}

async function purgeWork(work: Work) {
  if (!window.confirm(`彻底删除《${work.title}》？此操作不可撤销。`)) return;
  try {
    await api.delete(`/api/v1/works/${work.id}/purge`);
    toast.success("作品已彻底删除");
    await loadTrash();
  } catch (error) {
    toast.error(formatApiError(error));
  }
}

function onSearchInput() {
  if (searchTimer) window.clearTimeout(searchTimer);
  searchTimer = window.setTimeout(load, 350);
}

function formatDate(value: string) {
  const date = new Date(value);
  const diff = Date.now() - date.getTime();
  if (diff < 86400000) return new Intl.DateTimeFormat("zh-CN", { hour: "2-digit", minute: "2-digit" }).format(date);
  if (diff < 86400000 * 7) return `${Math.floor(diff / 86400000)} 天前`;
  return new Intl.DateTimeFormat("zh-CN", { month: "short", day: "numeric" }).format(date);
}

function statusLabel(status: string) {
  return { draft: "草稿", pending: "审核中", published: "已发布", rejected: "需修改" }[status] ?? status;
}

function openWork(work: Work) {
  if (work.type === "book") void router.push(`/editor/${work.id}`);
  else if (work.type === "video") void router.push(`/create/video/${work.id}`);
  else if (work.type === "card") void router.push(`/cards/${work.id}`);
}

function editStory(work: Work) {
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
  menuOpen.value = "";
  try {
    await api.post(`/api/v1/works/${work.id}/duplicate`);
    toast.success("副本已创建");
    await load();
  } catch (error) {
    toast.error(formatApiError(error));
  }
}

async function removeWork(work: Work) {
  menuOpen.value = "";
  if (!window.confirm(`确定要把《${work.title}》移入回收站吗？`)) return;
  try {
    await api.delete(`/api/v1/works/${work.id}`);
    toast.success("作品已移入回收站");
    await load();
  } catch (error) {
    toast.error(formatApiError(error));
  }
}

async function togglePublish(work: Work) {
  menuOpen.value = "";
  try {
    if (work.status === "published" || work.status === "pending") {
      await api.post(`/api/v1/works/${work.id}/unpublish`);
      toast.success("已取消发布");
    } else {
      const response = await api.post<{ message: string }>(`/api/v1/works/${work.id}/publish`);
      toast.success(response.message || "已提交审核");
    }
    await load();
  } catch (error) {
    toast.error(formatApiError(error));
  }
}

async function openNotary(work: Work) {
  menuOpen.value = "";
  notaryWork.value = work;
  notaryRecord.value = null;
  notaryOpen.value = true;
  notaryLoading.value = true;
  try {
    notaryRecord.value = await api.get<NotaryRecord | null>(`/api/v1/works/${work.id}/notary`);
  } catch (error) {
    toast.error(formatApiError(error));
  } finally {
    notaryLoading.value = false;
  }
}

async function createNotary() {
  if (!notaryWork.value || notaryCreating.value) return;
  notaryCreating.value = true;
  try {
    notaryRecord.value = await api.post<NotaryRecord>(`/api/v1/works/${notaryWork.value.id}/notary`);
    toast.success("数字存证证书已生成");
  } catch (error) {
    toast.error(formatApiError(error));
  } finally {
    notaryCreating.value = false;
  }
}

async function downloadNotary() {
  if (!notaryWork.value) return;
  try {
    const artifact = await api.get<Artifact>(`/api/v1/works/${notaryWork.value.id}/notary/certificate`);
    await downloadPrivateFile(artifact.url, artifact.name);
  } catch (error) {
    toast.error(formatApiError(error));
  }
}

async function copyNotaryVerification() {
  if (!notaryRecord.value) return;
  await navigator.clipboard.writeText(notaryRecord.value.verificationUrl);
  toast.success("验真链接已复制");
}

async function openPrint(work: Work) {
  menuOpen.value = "";
  printWork.value = work;
  printOpen.value = true;
  printOrder.value = null;
  printQuote.value = null;
  printLoading.value = true;
  try {
    const [products, addresses, orders] = await Promise.all([
      api.get<PrintProduct[]>("/api/v1/print/products"),
      api.get<PrintAddress[]>("/api/v1/me/addresses"),
      api.get<PrintOrder[]>("/api/v1/print/orders"),
    ]);
    printProducts.value = products;
    printAddresses.value = addresses;
    printProductID.value = printProductID.value || products[0]?.id || "";
    printAddressID.value = addresses.find((item) => item.isDefault)?.id || addresses[0]?.id || "";
    printOrder.value = orders.find((item) => item.workId === work.id && item.status !== "canceled") || null;
    showPrintAddressForm.value = addresses.length === 0;
    await refreshPrintQuote();
  } catch (error) {
    toast.error(formatApiError(error));
  } finally {
    printLoading.value = false;
  }
}

async function refreshPrintQuote() {
  if (!printWork.value || !printProductID.value) {
    printQuote.value = null;
    return;
  }
  try {
    printQuote.value = await api.post<PrintQuote>(`/api/v1/works/${printWork.value.id}/print/quote`, {
      productId: printProductID.value,
      copies: Number(printCopies.value),
    });
  } catch (error) {
    printQuote.value = null;
    toast.error(formatApiError(error));
  }
}

async function createPrintAddress() {
  if (printSubmitting.value) return;
  printSubmitting.value = true;
  try {
    const address = await api.post<PrintAddress>("/api/v1/me/addresses", printAddressForm);
    printAddresses.value.unshift(address);
    printAddressID.value = address.id;
    showPrintAddressForm.value = false;
    toast.success("收货地址已保存");
  } catch (error) {
    toast.error(formatApiError(error));
  } finally {
    printSubmitting.value = false;
  }
}

async function createAndPayPrint() {
  if (!printWork.value || !printQuote.value || !printAddressID.value || printPaying.value) return;
  printPaying.value = true;
  try {
    const order = await api.post<PrintOrder>("/api/v1/print/orders", {
      workId: printWork.value.id,
      productId: printProductID.value,
      addressId: printAddressID.value,
      copies: Number(printCopies.value),
    });
    await api.post(`/api/v1/billing/orders/${order.billingOrderId}/pay`);
    printOrder.value = { ...order, status: "paid", paidAt: new Date().toISOString() };
    toast.success("实体书订单已支付，进入生产队列");
  } catch (error) {
    toast.error(formatApiError(error));
  } finally {
    printPaying.value = false;
  }
}

function printStatusLabel(status: string) {
  return { pending_payment: "待支付", paid: "已支付", production: "生产中", shipped: "已发货", completed: "已完成", canceled: "已取消", refunded: "已退款" }[status] || status;
}

function money(cents: number) {
  return `¥${(cents / 100).toFixed(2)}`;
}

function openSeriesDialog() {
  seriesTitle.value = "";
  seriesDescription.value = "";
  seriesTags.value = "";
  seriesOpen.value = true;
}

async function createSeries() {
  if (!seriesTitle.value.trim()) {
    toast.info("请填写系列名称");
    return;
  }
  try {
    await api.post("/api/v1/series", {
      title: seriesTitle.value.trim(),
      description: seriesDescription.value.trim(),
      tags: seriesTags.value.split(/[、,，]/).map((item) => item.trim()).filter(Boolean),
    });
    seriesOpen.value = false;
    toast.success("系列已创建");
    await load();
  } catch (error) {
    toast.error(formatApiError(error));
  }
}

function openSeriesEdit(item: Series) {
  editingSeries.value = item;
  seriesTitle.value = item.title;
  seriesDescription.value = item.description;
  seriesTags.value = (item.tags || []).join("、");
  const seriesWorks = works.value.filter((work) => work.seriesId === item.id);
  const ordered = (item.workOrder || []).filter((workID) => seriesWorks.some((work) => work.id === workID));
  seriesOrder.value = [...ordered, ...seriesWorks.filter((work) => !ordered.includes(work.id)).map((work) => work.id)];
  seriesEditOpen.value = true;
}

function seriesWorkTitle(workID: string) {
  return works.value.find((work) => work.id === workID)?.title || workID;
}

function moveSeriesWork(index: number, offset: number) {
  const target = index + offset;
  if (target < 0 || target >= seriesOrder.value.length) return;
  const next = [...seriesOrder.value];
  [next[index], next[target]] = [next[target], next[index]];
  seriesOrder.value = next;
}

async function saveSeriesEdit() {
  if (!editingSeries.value) return;
  seriesSaving.value = true;
  try {
    await api.patch(`/api/v1/series/${editingSeries.value.id}`, {
      title: seriesTitle.value.trim(),
      description: seriesDescription.value.trim(),
      tags: seriesTags.value.split(/[、,，]/).map((item) => item.trim()).filter(Boolean),
    });
    if (seriesOrder.value.length) {
      await api.post(`/api/v1/series/${editingSeries.value.id}/reorder`, { workIds: seriesOrder.value });
    }
    toast.success("系列已更新");
    seriesEditOpen.value = false;
    await load();
  } catch (error) {
    toast.error(formatApiError(error));
  } finally {
    seriesSaving.value = false;
  }
}

async function toggleSeriesPublish(item: Series) {
  const next = item.status === "published" ? "draft" : "published";
  if (next === "published" && !window.confirm(`确认发布系列《${item.title}》？发布后可在公共站系列页展示。`)) return;
  try {
    await api.patch(`/api/v1/series/${item.id}`, { status: next });
    toast.success(next === "published" ? "系列已发布" : "系列已转为草稿");
    await load();
  } catch (error) {
    toast.error(formatApiError(error));
  }
}

function openAssignSeries(work: Work) {
  menuOpen.value = "";
  assignWork.value = work;
  assignSeriesID.value = work.seriesId || series.value[0]?.id || "";
  assignOpen.value = true;
}

async function assignSeries() {
  if (!assignWork.value || !assignSeriesID.value) return;
  try {
    await api.patch(`/api/v1/works/${assignWork.value.id}`, { seriesId: assignSeriesID.value });
    assignOpen.value = false;
    toast.success("作品已加入系列");
    await load();
  } catch (error) {
    toast.error(formatApiError(error));
  }
}

function openCoverEditor(work: Work) {
  menuOpen.value = "";
  coverWork.value = work;
  coverEditOpen.value = true;
}

async function saveCover(file: File) {
  if (!coverWork.value || coverSaving.value) return;
  coverSaving.value = true;
  try {
    const asset = await api.upload<Asset>("/api/v1/media/uploads", file);
    await api.patch<Work>(`/api/v1/works/${coverWork.value.id}`, { coverUrl: asset.url });
    toast.success("作品封面已更新");
    coverEditOpen.value = false;
    coverWork.value = null;
    await load();
  } catch (error) {
    toast.error(formatApiError(error));
  } finally {
    coverSaving.value = false;
  }
}

function closeCoverEditor() {
  if (coverSaving.value) return;
  coverEditOpen.value = false;
  coverWork.value = null;
}

watch(statusFilter, load);
watch(viewMode, (mode) => localStorage.setItem("starpage.studio.worksView", mode));
onMounted(() => {
  const saved = localStorage.getItem("starpage.studio.worksView");
  if (saved === "list" || saved === "grid") viewMode.value = saved;
  void load();
});
</script>

<template>
  <div class="works-view">
    <div class="page-heading works-heading">
      <div><p class="eyebrow">MY LIBRARY</p><h2>我的作品</h2><p>所有灵感、草稿和已经发光的作品，都在这里。</p></div>
      <div class="heading-actions">
        <button class="secondary-button" @click="filterOpen = !filterOpen"><AppIcon name="filter" :size="16" /> 筛选</button>
        <button class="secondary-button" :class="{ 'recycle-active': recycleView }" @click="toggleRecycle"><AppIcon name="trash" :size="16" /> {{ recycleView ? "返回作品" : "回收站" }}</button>
        <button v-if="!recycleView" class="secondary-button" @click="openSeriesDialog"><AppIcon name="layers" :size="16" /> 新建系列</button>
        <button class="primary-button" @click="createWork"><AppIcon name="plus" :size="16" /> {{ createLabel }}</button>
      </div>
    </div>

    <div v-if="recycleView" class="active-series-banner recycle-banner">
      <div><span>回收站</span><strong>已删除作品 {{ total }} 个</strong></div>
      <button class="ghost-button" @click="toggleRecycle"><AppIcon name="close" :size="14" /> 退出回收站</button>
    </div>

    <div v-if="!recycleView" class="works-toolbar">
      <div class="works-type-tabs">
        <button v-for="tab in typeTabs" :key="tab.key" :class="{ active: activeType === tab.key }" @click="setType(tab.key)"><AppIcon :name="tab.icon" :size="16" />{{ tab.label }}</button>
      </div>
      <div class="works-tools">
        <label class="search-field">
          <AppIcon name="search" :size="16" />
          <input v-model="search" placeholder="搜索作品名称" @input="onSearchInput" />
          <button v-if="search" type="button" @click="search = ''; load()"><AppIcon name="close" :size="14" /></button>
        </label>
        <button class="view-switch" :class="{ active: viewMode === 'grid' }" aria-label="网格视图" @click="viewMode = 'grid'"><AppIcon name="grid" :size="17" /></button>
        <button class="view-switch" :class="{ active: viewMode === 'list' }" aria-label="列表视图" @click="viewMode = 'list'"><AppIcon name="layers" :size="17" /></button>
      </div>
    </div>

    <Transition name="fade">
      <div v-if="filterOpen" class="works-filter-panel">
        <div class="filter-group"><span>发布状态</span><div class="filter-chips"><button v-for="option in statusOptions" :key="option.value" :class="{ active: statusFilter === option.value }" @click="statusFilter = option.value">{{ option.label }}</button></div></div>
        <div class="filter-group"><span>排序</span><div class="filter-chips"><button v-for="option in sortOptions" :key="option.value" :class="{ active: sortOrder === option.value }" @click="sortOrder = option.value; load()">{{ option.label }}</button></div></div>
        <div v-if="series.length" class="filter-group"><span>系列</span><div class="filter-chips"><button :class="{ active: !activeSeries }" @click="activeSeries = ''; load()">全部</button><button v-for="item in series" :key="item.id" :class="{ active: activeSeries === item.id }" @click="activeSeries = activeSeries === item.id ? '' : item.id; load()">{{ item.title }}</button></div></div>
      </div>
    </Transition>

    <div v-if="activeSeries" class="active-series-banner">
      <div class="series-cover-mini" :style="{ backgroundImage: `url(${series.find((item) => item.id === activeSeries)?.coverUrl})` }" />
      <div><span>正在查看系列</span><strong>{{ series.find((item) => item.id === activeSeries)?.title }}</strong></div>
      <span class="series-status-chip">{{ series.find((item) => item.id === activeSeries)?.status === "published" ? "已发布" : "草稿" }}</span>
      <button v-if="series.find((item) => item.id === activeSeries)" class="ghost-button" @click="openSeriesEdit(series.find((item) => item.id === activeSeries)!)"><AppIcon name="settings" :size="14" /> 管理系列</button>
      <button v-if="series.find((item) => item.id === activeSeries)" class="ghost-button" @click="toggleSeriesPublish(series.find((item) => item.id === activeSeries)!)">{{ series.find((item) => item.id === activeSeries)?.status === "published" ? "转为草稿" : "发布系列" }}</button>
      <button class="ghost-button" @click="activeSeries = ''; load()"><AppIcon name="close" :size="14" /> 清除筛选</button>
    </div>

    <div v-if="loading" class="works-grid" :class="viewMode">
      <div v-for="i in 6" :key="i" class="work-tile skeleton-card"><div class="skeleton work-tile-cover" /><div class="work-tile-body"><div class="skeleton line" /><div class="skeleton line short" /></div></div>
    </div>
    <div v-else-if="works.length" class="works-grid" :class="viewMode">
      <article v-for="work in works" :key="work.id" class="work-tile" :class="{ 'recycle-tile': recycleView }" @click="recycleView ? undefined : openWork(work)">
        <div class="work-tile-cover" :style="{ backgroundImage: `url(${work.coverUrl})` }">
          <span class="badge" :class="work.status">{{ statusLabel(work.status) }}</span>
          <div class="work-tile-hover">
            <button class="cover-action" @click.stop="openWork(work)"><AppIcon name="edit" :size="15" /> 打开</button>
            <button v-if="work.type === 'book' || work.type === 'video' || work.type === 'card'" class="cover-action soft" @click.stop="editStory(work)"><AppIcon name="sparkles" :size="15" /> {{ work.type === "video" ? "四步视频" : work.type === "card" ? "卡牌工坊" : "四步" }}</button>
          </div>
          <div v-if="!recycleView" class="work-metrics"><span><AppIcon name="heart" :size="12" /> {{ work.likeCount }}</span><span><AppIcon name="eye" :size="12" /> {{ work.viewCount }}</span></div>
          <div v-else class="recycle-actions"><button class="cover-action soft" @click.stop="restoreWork(work)"><AppIcon name="refresh" :size="14" /> 恢复</button><button class="cover-action danger" @click.stop="purgeWork(work)"><AppIcon name="trash" :size="14" /> 彻底删除</button></div>
        </div>
        <div class="work-tile-body">
          <div class="work-title-row">
            <div><h3>{{ work.title }}</h3><p>{{ work.pageCount }} {{ work.type === "video" ? "个镜头" : work.type === "card" ? "张卡牌" : "页" }} · {{ work.style }}</p></div>
            <div class="work-menu-wrap">
              <button class="icon-button mini" aria-label="更多操作" @click.stop="menuOpen = menuOpen === work.id ? '' : work.id"><AppIcon name="more" :size="16" /></button>
              <Transition name="fade">
                <div v-if="menuOpen === work.id" class="work-menu" @click.stop>
                  <button @click="openWork(work)"><AppIcon name="edit" :size="14" /> 编辑作品</button>
                  <button v-if="work.type !== 'audio'" @click="openCoverEditor(work)"><AppIcon name="image" :size="14" /> 裁剪封面</button>
                  <button v-if="work.type === 'book'" @click="editStory(work)"><AppIcon name="sparkles" :size="14" /> 四步创作</button>
                  <button v-if="work.type === 'book'" @click="openAssignSeries(work)"><AppIcon name="layers" :size="14" /> 加入系列</button>
                  <button @click="duplicateWork(work)"><AppIcon name="copy" :size="14" /> 创建副本</button>
                  <button @click="togglePublish(work)"><AppIcon :name="work.status === 'published' ? 'eye-off' : 'upload'" :size="14" /> {{ work.status === "published" || work.status === "pending" ? "取消发布" : "提交发布" }}</button>
                  <button v-if="work.status === 'published'" @click="openNotary(work)"><AppIcon name="shield" :size="14" /> 数字存证</button>
                  <button v-if="work.type === 'book' && work.status === 'published'" @click="openPrint(work)"><AppIcon name="book" :size="14" /> 制作实体书</button>
                  <button v-if="!recycleView" class="danger" @click="removeWork(work)"><AppIcon name="trash" :size="14" /> 移入回收站</button>
                </div>
              </Transition>
            </div>
          </div>
          <div class="work-tile-foot"><span>{{ work.ratio }} · {{ work.ageRange }}</span><time>{{ formatDate(work.updatedAt) }}更新</time></div>
        </div>
      </article>
    </div>
    <div v-else class="empty-state works-empty">
      <span class="empty-orb"><AppIcon :name="activeType === 'book' ? 'book' : activeType === 'video' ? 'video' : activeType === 'card' ? 'cards' : 'grid'" :size="23" /></span>
      <strong>{{ emptyTitle }}</strong>
      <p>{{ activeType === "video" ? "从一句旁白开始，四个步骤就能完成一支有画面、字幕和封面的短片。" : activeType === "card" ? "选一个文化主题，创建十二张套组，再逐张设计卡面和卡背。" : "先从一本短绘本开始吧，6 页也可以是一个完整的故事。" }}</p>
      <button class="primary-button" @click="createWork"><AppIcon name="plus" :size="16" /> 创建作品</button>
    </div>
    <div v-if="works.length" class="works-summary">共 {{ total }} 个作品 · 内容会自动保存到云端</div>

    <AppModal :open="seriesOpen" title="创建一个系列" subtitle="STORY SERIES" width="520px" @close="seriesOpen = false">
      <label class="field"><span>系列名称</span><input v-model="seriesTitle" maxlength="40" placeholder="例如：星星邮局" /></label>
      <label class="field"><span>系列简介</span><textarea v-model="seriesDescription" rows="3" placeholder="这个系列讲的是怎样的故事？" /></label>
      <label class="field"><span>标签 <small class="field-hint">用逗号分隔</small></span><input v-model="seriesTags" placeholder="奇幻、友谊、成长" /></label>
      <template #footer><button class="secondary-button" @click="seriesOpen = false">取消</button><button class="primary-button" @click="createSeries">创建系列</button></template>
    </AppModal>

    <AppModal :open="seriesEditOpen" title="管理系列" subtitle="SERIES SETTINGS" width="620px" @close="seriesEditOpen = false">
      <label class="field"><span>系列名称</span><input v-model="seriesTitle" maxlength="40" /></label>
      <label class="field"><span>系列简介</span><textarea v-model="seriesDescription" rows="3" /></label>
      <label class="field"><span>标签 <small class="field-hint">用逗号分隔</small></span><input v-model="seriesTags" /></label>
      <div class="field"><span>作品顺序 <small class="field-hint">公共系列页按此顺序展示</small></span>
        <div v-if="seriesOrder.length" class="series-order-list">
          <div v-for="(workID, index) in seriesOrder" :key="workID" class="series-order-row">
            <span class="series-order-index">{{ index + 1 }}</span>
            <strong>{{ seriesWorkTitle(workID) }}</strong>
            <button class="icon-button mini" :disabled="index === 0" @click="moveSeriesWork(index, -1)"><AppIcon name="chevron-up" :size="13" /></button>
            <button class="icon-button mini" :disabled="index === seriesOrder.length - 1" @click="moveSeriesWork(index, 1)"><AppIcon name="chevron-down" :size="13" /></button>
          </div>
        </div>
        <div v-else class="small-empty">这个系列还没有作品，先加入作品后再排序。</div>
      </div>
      <template #footer><button class="secondary-button" @click="seriesEditOpen = false">取消</button><button class="primary-button" :disabled="seriesSaving" @click="saveSeriesEdit">{{ seriesSaving ? "保存中…" : "保存系列" }}</button></template>
    </AppModal>

    <AppModal :open="assignOpen" title="加入系列" subtitle="SERIES COLLECTION" width="480px" @close="assignOpen = false">
      <p class="muted-label">{{ assignWork?.title }}</p>
      <label class="field"><span>选择系列</span><select v-model="assignSeriesID"><option value="" disabled>请选择一个系列</option><option v-for="item in series" :key="item.id" :value="item.id">{{ item.title }} · {{ item.workCount }} 本</option></select></label>
      <div v-if="!series.length" class="small-empty">还没有系列，请先创建一个系列。</div>
      <template #footer><button class="secondary-button" @click="assignOpen = false">取消</button><button class="primary-button" :disabled="!assignSeriesID" @click="assignSeries">加入系列</button></template>
    </AppModal>

    <CoverCropModal
      :open="coverEditOpen"
      :work-title="coverWork?.title || ''"
      :cover-url="coverWork?.coverUrl || ''"
      :ratio="coverWork?.ratio || '4:3'"
      :saving="coverSaving"
      @close="closeCoverEditor"
      @save="saveCover"
    />

    <AppModal :open="notaryOpen" title="作品数字存证" subtitle="DIGITAL CERTIFICATE" width="620px" @close="notaryOpen = false">
      <div v-if="notaryLoading" class="notary-loading"><div class="skeleton" /><div class="skeleton" /></div>
      <template v-else-if="notaryRecord">
        <div class="notary-certificate">
          <div class="notary-seal"><AppIcon name="shield" :size="28" /><span>VERIFIED</span></div>
          <div class="notary-certificate-copy"><p class="eyebrow">STARPAGE NOTARY</p><h3>{{ notaryRecord.title }}</h3><p>{{ notaryRecord.issuer }}</p><div><span>证书编号</span><strong>{{ notaryRecord.certificateNo }}</strong></div><div><span>内容哈希 · {{ notaryRecord.hashAlgorithm }}</span><code>{{ notaryRecord.contentHash }}</code></div><div><span>签名方式</span><strong>{{ notaryRecord.signatureMethod }}</strong></div><div><span>签发时间</span><strong>{{ new Date(notaryRecord.issuedAt).toLocaleString("zh-CN") }}</strong></div></div>
        </div>
        <div class="notary-actions"><button class="secondary-button" @click="copyNotaryVerification"><AppIcon name="external" :size="15" /> 复制验真链接</button><button class="primary-button" @click="downloadNotary"><AppIcon name="download" :size="15" /> 下载证书</button></div>
        <p class="notary-disclaimer">该证书对发布快照计算 SHA-256 哈希，并由星页服务端 HMAC 签名。公开验真接口会重新计算快照哈希，任何页面内容变化都会导致验真失败。</p>
      </template>
      <div v-else class="notary-empty"><span class="empty-orb"><AppIcon name="shield" :size="24" /></span><h3>为《{{ notaryWork?.title }}》生成数字存证</h3><p>存证对象是当前已发布快照。签发后可下载 JSON 证书，并通过证书编号公开验真。</p><button class="primary-button" :disabled="notaryCreating" @click="createNotary">{{ notaryCreating ? "正在计算快照哈希…" : "生成存证证书" }}</button></div>
    </AppModal>

    <AppModal :open="printOpen" title="制作实体书" subtitle="PRINT ON DEMAND" width="760px" @close="printOpen = false">
      <div v-if="printLoading" class="print-loading"><div class="skeleton" /><div class="skeleton" /></div>
      <template v-else>
        <div class="print-book-head"><div class="print-book-cover" :style="{ backgroundImage: `url(${printWork?.coverUrl})` }" /><div><p class="eyebrow">PHYSICAL EDITION</p><h3>{{ printWork?.title }}</h3><p>{{ printQuote?.pageCount || printWork?.pageCount || 0 }} 页 · 发布快照印刷 · 支持 6-10 本/单</p></div></div>
        <div v-if="printOrder" class="print-order-status">
          <div><span>订单状态</span><strong>{{ printStatusLabel(printOrder.status) }}</strong></div><div><span>规格</span><strong>{{ printOrder.productName }}</strong></div><div><span>数量</span><strong>{{ printOrder.copies }} 本</strong></div><div><span>金额</span><strong>{{ money(printOrder.amountCents) }}</strong></div>
          <div v-if="printOrder.trackingNo" class="print-tracking"><AppIcon name="external" :size="15" /><span>{{ printOrder.trackingCompany }} {{ printOrder.trackingNo }}</span></div>
          <p>实体书使用审核通过的发布快照制作。生产与物流状态会同步到订单中心。</p>
        </div>
        <template v-else>
          <div class="print-product-grid"><button v-for="product in printProducts" :key="product.id" :class="{ active: printProductID === product.id }" @click="printProductID = product.id; refreshPrintQuote()"><span class="print-product-icon"><AppIcon name="book" :size="21" /></span><strong>{{ product.name }}</strong><p>{{ product.description }}</p><div><span>{{ product.binding }}</span><span>{{ product.size }}</span><span>{{ product.paper }}</span></div><b>{{ money(product.basePriceCents) }} 起 · {{ product.productionDays }} 天</b></button></div>
          <div class="print-config-row">
            <label class="field compact"><span>印刷数量</span><select v-model.number="printCopies" @change="refreshPrintQuote"><option v-for="n in 10" :key="n" :value="n">{{ n }} 本</option></select></label>
            <label class="field compact"><span>收货地址</span><select v-model="printAddressID"><option v-for="address in printAddresses" :key="address.id" :value="address.id">{{ address.recipient }} · {{ address.province }}{{ address.city }}{{ address.district }}</option></select></label>
            <button class="ghost-button" @click="showPrintAddressForm = !showPrintAddressForm"><AppIcon name="plus" :size="14" /> 新地址</button>
          </div>
          <div v-if="showPrintAddressForm" class="print-address-form">
            <div class="print-form-grid"><label class="field"><span>收货人</span><input v-model="printAddressForm.recipient" maxlength="30" /></label><label class="field"><span>手机号</span><input v-model="printAddressForm.phone" inputmode="tel" maxlength="11" /></label></div>
            <div class="print-form-grid three"><label class="field"><span>省</span><input v-model="printAddressForm.province" /></label><label class="field"><span>市</span><input v-model="printAddressForm.city" /></label><label class="field"><span>区/县</span><input v-model="printAddressForm.district" /></label></div>
            <label class="field"><span>详细地址</span><input v-model="printAddressForm.detail" maxlength="160" /></label>
            <button class="secondary-button" :disabled="printSubmitting" @click="createPrintAddress">{{ printSubmitting ? "保存中…" : "保存收货地址" }}</button>
          </div>
          <div v-if="printQuote" class="print-quote-card">
            <div><span>规格</span><strong>{{ printQuote.product.name }}</strong></div><div><span>{{ printQuote.pageCount }} 页 × {{ printQuote.copies }} 本</span><strong>{{ money(printQuote.subtotalCents) }}</strong></div><div><span>运费</span><strong>{{ money(printQuote.shippingCents) }}</strong></div><div class="total"><span>合计</span><strong>{{ money(printQuote.totalCents) }}</strong></div><p>预计 {{ new Date(printQuote.estimatedShipAt).toLocaleDateString("zh-CN") }} 前发货</p>
          </div>
          <div class="admin-warning"><AppIcon name="shield" :size="15" /><span>当前演示环境使用模拟微信支付。下单后可在订单中心查看状态，生产与物流由后台推进。</span></div>
        </template>
      </template>
      <template #footer><button class="secondary-button" @click="printOpen = false">关闭</button><button v-if="!printOrder" class="primary-button" :disabled="printPaying || !printQuote || !printAddressID" @click="createAndPayPrint">{{ printPaying ? "正在支付…" : `确认支付 ${printQuote ? money(printQuote.totalCents) : ""}` }}</button></template>
    </AppModal>
  </div>
</template>
