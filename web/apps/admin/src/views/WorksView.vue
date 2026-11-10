<script setup lang="ts">
import { computed, onMounted, reactive, ref, watch } from "vue";
import { formatApiError } from "@starpage/api-client";

import AdminIcon from "../components/AdminIcon.vue";
import AdminModal from "../components/AdminModal.vue";
import { api } from "../lib/api";
import { useAdminSession } from "../stores/session";
import { useToast } from "../stores/toast";
import type { Work } from "../types";

type WorkDetailResponse = {
  work: Work;
  book?: {
    story: string;
    synopsis: string;
    characters: unknown[];
    shots: unknown[];
  };
};

const toast = useToast();
const session = useAdminSession();
const works = ref<Work[]>([]);
const loading = ref(true);
const query = ref("");
const status = ref("all");
const type = ref("all");
const selected = ref<WorkDetailResponse | null>(null);
const detailOpen = ref(false);
const submitting = ref(false);
const editOpen = ref(false);
const editingWork = ref<Work | null>(null);
const editForm = reactive({ tags: "", style: "", ageRange: "", seriesId: "" });
const seriesOptions = ref<Array<{ series: { id: string; title: string } }>>([]);
const view = ref<"active" | "trash">("active");
const trash = ref<Work[]>([]);
const trashLoading = ref(false);
const selectedWorkIDs = ref<string[]>([]);
const batchOpen = ref(false);
const batchAction = ref<"takedown" | "restore">("takedown");
const batchForm = reactive({ reason: "", note: "" });
const batchResult = ref<{ requested: number; succeeded: number; failed: number; errors: string[] } | null>(null);
let searchTimer: number | undefined;

async function load() {
  loading.value = true;
  selectedWorkIDs.value = [];
  try {
    if (view.value === "trash") {
      works.value = [];
      await loadTrash();
      return;
    }
    works.value = await api.get<Work[]>("/api/admin/v1/works", {
      q: query.value.trim(),
      status: status.value,
      type: type.value,
    });
  } catch (error) {
    toast.error(formatApiError(error));
  } finally {
    loading.value = false;
  }
}

const selectableWorks = computed(() =>
  works.value.filter((work) =>
    batchAction.value === "takedown" ? work.status === "published" : work.status === "draft",
  ),
);
const allSelectableSelected = computed(() =>
  selectableWorks.value.length > 0 &&
  selectableWorks.value.every((work) => selectedWorkIDs.value.includes(work.id)),
);

function isSelectable(work: Work) {
  return batchAction.value === "takedown" ? work.status === "published" : work.status === "draft";
}

function toggleWorkSelection(work: Work) {
  if (!isSelectable(work)) return;
  selectedWorkIDs.value = selectedWorkIDs.value.includes(work.id)
    ? selectedWorkIDs.value.filter((id) => id !== work.id)
    : [...selectedWorkIDs.value, work.id];
}

function toggleSelectAll() {
  selectedWorkIDs.value = allSelectableSelected.value ? [] : selectableWorks.value.map((work) => work.id);
}

function openBatch(action: "takedown" | "restore") {
  batchAction.value = action;
  batchResult.value = null;
  batchForm.reason = "";
  batchForm.note = "复核通过，批量恢复公开";
  selectedWorkIDs.value = [];
  batchOpen.value = true;
}

async function submitBatch() {
  if (!selectedWorkIDs.value.length) {
    toast.error("请先选择作品");
    return;
  }
  if (batchAction.value === "takedown" && !batchForm.reason.trim()) {
    toast.error("请填写批量下架原因");
    return;
  }
  const actionLabel = batchAction.value === "takedown" ? "下架" : "恢复公开";
  if (!window.confirm(`确认批量${actionLabel} ${selectedWorkIDs.value.length} 个作品？`)) return;
  submitting.value = true;
  try {
    batchResult.value = await api.post<typeof batchResult.value>(
      `/api/admin/v1/works/batch/${batchAction.value}`,
      {
        workIds: selectedWorkIDs.value,
        reason: batchForm.reason.trim(),
        note: batchForm.note.trim(),
      },
    );
    toast.success(`批量${actionLabel}完成：成功 ${batchResult.value?.succeeded ?? 0} 个`);
    selectedWorkIDs.value = [];
    await load();
  } catch (error) {
    toast.error(formatApiError(error));
  } finally {
    submitting.value = false;
  }
}

async function loadTrash() {
  trashLoading.value = true;
  try {
    trash.value = await api.get<Work[]>("/api/admin/v1/works/trash", { q: query.value.trim() });
  } catch (error) {
    toast.error(formatApiError(error));
  } finally {
    trashLoading.value = false;
  }
}

async function restoreTrash(work: Work) {
  if (!window.confirm(`确认将《${work.title}》恢复到草稿？`)) return;
  try {
    await api.post(`/api/admin/v1/works/${work.id}/trash/restore`);
    toast.success("作品已恢复为草稿");
    await loadTrash();
  } catch (error) {
    toast.error(formatApiError(error));
  }
}

async function purgeTrash(work: Work) {
  if (!window.confirm(`彻底删除《${work.title}》？该操作不可撤销。`)) return;
  try {
    await api.delete(`/api/admin/v1/works/${work.id}/trash`);
    toast.success("作品已彻底删除");
    await loadTrash();
  } catch (error) {
    toast.error(formatApiError(error));
  }
}

function switchView(next: "active" | "trash") {
  view.value = next;
  void load();
}

function scheduleSearch() {
  if (searchTimer) window.clearTimeout(searchTimer);
  searchTimer = window.setTimeout(load, 300);
}

async function openDetail(work: Work) {
  try {
    selected.value = await api.get<WorkDetailResponse>(`/api/admin/v1/works/${work.id}`);
    detailOpen.value = true;
  } catch (error) {
    toast.error(formatApiError(error));
  }
}

async function takeDown() {
  if (!selected.value) return;
  const reason = window.prompt("请输入下架原因（会通知作者并写入审计日志）", "内容不符合公开规范");
  if (!reason || !reason.trim()) return;
  submitting.value = true;
  try {
    await api.post(`/api/admin/v1/works/${selected.value.work.id}/takedown`, { reason: reason.trim() });
    toast.success("作品已下架");
    detailOpen.value = false;
    await load();
  } catch (error) {
    toast.error(formatApiError(error));
  } finally {
    submitting.value = false;
  }
}

async function restore() {
  if (!selected.value) return;
  if (!window.confirm(`确认恢复《${selected.value.work.title}》公开？恢复后读者可立即访问。`)) return;
  submitting.value = true;
  try {
    await api.post(`/api/admin/v1/works/${selected.value.work.id}/restore`, { note: "复核通过，恢复公开" });
    toast.success("作品已恢复公开");
    detailOpen.value = false;
    await load();
  } catch (error) {
    toast.error(formatApiError(error));
  } finally {
    submitting.value = false;
  }
}

async function loadSeriesOptions() {
  try {
    seriesOptions.value = await api.get<typeof seriesOptions.value>("/api/admin/v1/series");
  } catch {
    seriesOptions.value = [];
  }
}

function openEdit(work: Work) {
  editingWork.value = work;
  editForm.tags = (work.tags || []).join("、");
  editForm.style = work.style || "";
  editForm.ageRange = work.ageRange || "";
  editForm.seriesId = (work as Work & { seriesId?: string }).seriesId || "";
  editOpen.value = true;
}

async function saveEdit() {
  if (!editingWork.value) return;
  submitting.value = true;
  try {
    await api.patch(`/api/admin/v1/works/${editingWork.value.id}`, {
      tags: editForm.tags.split(/[、,，]/).map((item) => item.trim()).filter(Boolean),
      style: editForm.style,
      ageRange: editForm.ageRange,
      seriesId: editForm.seriesId,
    });
    toast.success("作品标签与分类已更新");
    editOpen.value = false;
    detailOpen.value = false;
    await load();
  } catch (error) {
    toast.error(formatApiError(error));
  } finally {
    submitting.value = false;
  }
}

function date(value?: string) {
  if (!value) return "—";
  return new Intl.DateTimeFormat("zh-CN", { month: "short", day: "numeric", hour: "2-digit", minute: "2-digit" }).format(new Date(value));
}

function statusLabel(value: string) {
  return { draft: "草稿", pending: "审核中", published: "已发布", rejected: "已驳回", archived: "已归档" }[value] || value;
}

function openPublic(title: string) {
  window.open(`http://localhost:3000/square?q=${encodeURIComponent(title)}`, "_blank", "noopener");
}

watch([status, type], () => {
  if (view.value === "active") void load();
});
onMounted(() => {
  void load();
  void loadSeriesOptions();
});
</script>

<template>
  <div class="works-admin-view">
    <div class="admin-page-head"><div><p class="admin-eyebrow">CONTENT INVENTORY</p><h2>作品管理</h2><p>检查平台作品状态、内容结构与公开信息。管理操作不直接改写创作草稿。</p></div><div class="admin-head-actions"><span class="admin-result-count">{{ works.length }} 个作品</span><button class="admin-secondary" @click="load"><AdminIcon name="refresh" :size="15" /> 刷新</button></div></div>
    <div class="admin-main-tabs"><button :class="{ active: view === 'active' }" @click="switchView('active')">作品列表</button><button :class="{ active: view === 'trash' }" @click="switchView('trash')">回收站</button></div>
    <div v-if="view === 'trash'" class="admin-panel">
      <div class="admin-panel-head"><div><p class="admin-eyebrow">RECYCLE BIN</p><h3>回收站</h3><p>软删除的作品在这里保留，可恢复为草稿或彻底删除。</p></div><span class="admin-result-count">{{ trash.length }} 个作品</span></div>
      <div v-if="trashLoading" class="admin-table-loading"><div v-for="i in 4" :key="i" class="skeleton" /></div>
      <div v-else-if="trash.length" class="admin-table-wrap"><table class="admin-table"><thead><tr><th>作品</th><th>作者</th><th>类型</th><th>删除时间</th><th>操作</th></tr></thead><tbody><tr v-for="work in trash" :key="work.id"><td><div class="table-stack"><strong>{{ work.title }}</strong><small>{{ work.id }}</small></div></td><td>{{ work.ownerName }}</td><td>{{ work.type }}</td><td>{{ date(work.deletedAt || work.updatedAt) }}</td><td><div class="moderation-actions"><button v-if="session.can('works.write')" class="admin-text-btn" @click="restoreTrash(work)">恢复</button><button v-if="session.can('works.write')" class="admin-text-btn danger" @click="purgeTrash(work)">彻底删除</button></div></td></tr></tbody></table></div>
      <div v-else class="admin-empty"><AdminIcon name="book" :size="26" /><strong>回收站为空</strong><p>被作者删除的作品会出现在这里。</p></div>
    </div>
    <div v-show="view === 'active'" class="admin-filter-bar">
      <label class="admin-search"><AdminIcon name="search" :size="16" /><input v-model="query" placeholder="搜索书名、作者或作品 ID" @input="scheduleSearch" /></label>
      <label class="admin-select"><AdminIcon name="filter" :size="15" /><select v-model="status"><option value="all">全部状态</option><option value="draft">草稿</option><option value="pending">审核中</option><option value="published">已发布</option><option value="rejected">已驳回</option></select></label>
      <label class="admin-select"><AdminIcon name="book" :size="15" /><select v-model="type"><option value="all">全部类型</option><option value="book">绘本</option><option value="video">视频</option><option value="card">卡牌</option><option value="image">图片</option></select></label>
      <div class="admin-batch-tools">
        <span>{{ selectedWorkIDs.length }} 个已选</span>
        <button v-if="session.can('reviews.write')" class="admin-secondary" @click="openBatch('takedown')">批量下架</button>
        <button v-if="session.can('reviews.write')" class="admin-secondary" @click="openBatch('restore')">批量恢复</button>
      </div>
    </div>

    <div v-if="loading" class="works-admin-grid"><div v-for="i in 6" :key="i" class="admin-work-card skeleton-card"><div class="skeleton" /></div></div>
    <div v-else-if="works.length" class="works-admin-grid">
      <article v-for="work in works" :key="work.id" class="admin-work-card" :class="{ selected: selectedWorkIDs.includes(work.id) }" @click="openDetail(work)">
        <label v-if="session.can('reviews.write')" class="admin-work-select" :class="{ disabled: !isSelectable(work) }" @click.stop>
          <input
            type="checkbox"
            :checked="selectedWorkIDs.includes(work.id)"
            :disabled="!isSelectable(work)"
            :aria-label="`选择《${work.title}》`"
            @change="toggleWorkSelection(work)"
          />
        </label>
        <div class="admin-work-cover" :style="{ backgroundImage: `url(${work.coverUrl})` }"><span class="admin-status" :class="work.status">{{ statusLabel(work.status) }}</span><span class="work-type-tag">{{ work.type }}</span></div>
        <div class="admin-work-copy"><div><h3>{{ work.title }}</h3><p>{{ work.ownerName }} · {{ work.pageCount }} 页 · {{ work.style }}</p></div><button class="admin-icon-btn" @click.stop="openDetail(work)"><AdminIcon name="more" :size="16" /></button></div>
        <div class="admin-work-stats"><span><AdminIcon name="heart" :size="12" /> {{ work.likeCount }}</span><span><AdminIcon name="eye" :size="12" /> {{ work.viewCount }}</span><span>{{ date(work.updatedAt) }}</span></div>
      </article>
    </div>
    <div v-else class="admin-empty"><AdminIcon name="book" :size="26" /><strong>没有匹配的作品</strong><p>调整筛选条件后再试。</p></div>

    <AdminModal :open="detailOpen" title="作品详情" subtitle="CONTENT REVIEW" width="760px" @close="detailOpen = false">
      <template v-if="selected">
        <div class="work-detail-head"><div class="work-detail-cover" :style="{ backgroundImage: `url(${selected.work.coverUrl})` }" /><div><div class="detail-badges"><span class="admin-status" :class="selected.work.status">{{ statusLabel(selected.work.status) }}</span><span class="role-badge">{{ selected.work.type }}</span></div><h3>{{ selected.work.title }}</h3><p>{{ selected.work.ownerName }} · {{ selected.work.ageRange }} · {{ selected.work.ratio }}</p><small>{{ selected.work.id }}</small></div></div>
        <div class="detail-stat-grid"><div><span>页面</span><strong>{{ selected.work.pageCount }}</strong></div><div><span>喜欢</span><strong>{{ selected.work.likeCount }}</strong></div><div><span>收藏</span><strong>{{ selected.work.favoriteCount }}</strong></div><div><span>阅读</span><strong>{{ selected.work.viewCount }}</strong></div></div>
        <div class="detail-section"><h4>内容摘要</h4><p class="work-synopsis">{{ selected.book?.synopsis || "暂无摘要" }}</p><div class="tag-row"><span v-for="tag in selected.work.tags || []" :key="tag">{{ tag }}</span></div></div>
        <div class="detail-section"><h4>创作结构</h4><div class="structure-row"><span><strong>{{ selected.book?.characters.length || 0 }}</strong> 个角色</span><span><strong>{{ selected.book?.shots.length || 0 }}</strong> 组分镜</span><span><strong>{{ selected.work.pageCount }}</strong> 个页面</span><span><strong>{{ date(selected.work.createdAt) }}</strong> 创建</span></div></div>
      </template>
      <template #footer><button class="admin-secondary" @click="detailOpen = false">关闭</button><button v-if="selected && session.can('works.write')" class="admin-secondary" @click="openEdit(selected.work)">标签与分类</button><button v-if="selected?.work.status === 'published' && session.can('reviews.write')" class="admin-secondary danger" :disabled="submitting" @click="takeDown">下架作品</button><button v-if="selected?.work.status === 'draft' && session.can('reviews.write')" class="admin-secondary" :disabled="submitting" @click="restore">恢复公开</button><button v-if="selected?.work.status === 'published'" class="admin-primary" @click="openPublic(selected.work.title)"><AdminIcon name="external" :size="15" /> 查看公开作品</button></template>
    </AdminModal>

    <AdminModal :open="editOpen" :title="editingWork ? `编辑《${editingWork.title}》` : '标签与分类'" subtitle="WORK CURATION" width="560px" @close="editOpen = false">
      <div class="admin-form-grid"><label class="admin-field full"><span>标签（逗号分隔）</span><input v-model="editForm.tags" placeholder="平台推荐、精选、成长" /></label><label class="admin-field"><span>风格</span><input v-model="editForm.style" maxlength="40" /></label><label class="admin-field"><span>适龄</span><input v-model="editForm.ageRange" maxlength="20" /></label><label class="admin-field full"><span>所属系列</span><select v-model="editForm.seriesId"><option value="">不加入系列</option><option v-for="item in seriesOptions" :key="item.series.id" :value="item.series.id">{{ item.series.title }}</option></select></label></div>
      <div class="admin-warning"><AdminIcon name="shield" :size="15" /><span>仅调整平台策展元数据，不会修改作者的标题、页面或文档内容。</span></div>
      <template #footer><button class="admin-secondary" @click="editOpen = false">取消</button><button class="admin-primary" :disabled="submitting" @click="saveEdit">{{ submitting ? "保存中…" : "保存" }}</button></template>
    </AdminModal>

    <AdminModal :open="batchOpen" :title="batchAction === 'takedown' ? '批量下架作品' : '批量恢复作品'" subtitle="BATCH OPERATION" width="620px" @close="batchOpen = false">
      <div class="admin-batch-summary">
        <div><span>待选作品</span><strong>{{ selectableWorks.length }}</strong></div>
        <div><span>已选</span><strong>{{ selectedWorkIDs.length }}</strong></div>
        <button class="admin-secondary" :disabled="!selectableWorks.length" @click="toggleSelectAll">{{ allSelectableSelected ? "取消全选" : "全选当前结果" }}</button>
      </div>
      <div v-if="selectableWorks.length" class="admin-batch-list">
        <label v-for="work in selectableWorks" :key="work.id" class="admin-batch-item">
          <input type="checkbox" :checked="selectedWorkIDs.includes(work.id)" @change="toggleWorkSelection(work)" />
          <img :src="work.coverUrl" :alt="work.title" />
          <span><strong>{{ work.title }}</strong><small>{{ work.ownerName }} · {{ statusLabel(work.status) }} · {{ work.id }}</small></span>
        </label>
      </div>
      <div v-else class="admin-empty compact"><AdminIcon name="book" :size="23" /><strong>没有可操作的作品</strong><p>{{ batchAction === 'takedown' ? "仅已发布作品可批量下架。" : "仅带下架快照的草稿可批量恢复。" }}</p></div>
      <label v-if="batchAction === 'takedown'" class="admin-field"><span>下架原因（会通知作者并写入审计日志）</span><textarea v-model="batchForm.reason" rows="3" maxlength="200" placeholder="说明违规内容与处理依据" /></label>
      <label v-else class="admin-field"><span>恢复备注</span><input v-model="batchForm.note" maxlength="200" placeholder="复核通过，批量恢复公开" /></label>
      <div v-if="batchResult" class="admin-warning" :class="{ success: !batchResult.failed, danger: batchResult.failed }">
        <AdminIcon name="shield" :size="15" />
        <span>已处理 {{ batchResult.requested }} 个：成功 {{ batchResult.succeeded }}，失败 {{ batchResult.failed }}。<template v-if="batchResult.errors.length"><br />{{ batchResult.errors.slice(0, 5).join("；") }}</template></span>
      </div>
      <div class="admin-warning"><AdminIcon name="shield" :size="15" /><span>批量操作逐个复用单作品领域规则；失败项不会阻断其他作品，结果会完整记入审计日志。</span></div>
      <template #footer><button class="admin-secondary" @click="batchOpen = false">关闭</button><button class="admin-primary" :disabled="submitting || !selectedWorkIDs.length" @click="submitBatch">{{ submitting ? "处理中…" : `确认${batchAction === 'takedown' ? '下架' : '恢复'} ${selectedWorkIDs.length} 个` }}</button></template>
    </AdminModal>
  </div>
</template>
