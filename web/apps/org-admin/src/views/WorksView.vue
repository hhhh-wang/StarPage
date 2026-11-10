<script setup lang="ts">
import { computed, onMounted, reactive, ref } from "vue";
import { formatApiError } from "@starpage/api-client";

import OrgIcon from "../components/OrgIcon.vue";
import OrgModal from "../components/OrgModal.vue";
import { api } from "../lib/api";
import { useOrgSession } from "../stores/session";
import { useOrgToast } from "../stores/toast";
import type { Asset, OrgExhibition, Work } from "../types";

const toast = useOrgToast();
const session = useOrgSession();
const works = ref<Work[]>([]);
const assets = ref<Asset[]>([]);
const exhibitions = ref<OrgExhibition[]>([]);
const loading = ref(true);
const activeView = ref<"works" | "assets" | "exhibitions">("works");
const status = ref("all");
const query = ref("");
const filtered = computed(() => works.value.filter((work) => (status.value === "all" || work.status === status.value) && (!query.value || `${work.title} ${work.ownerName}`.toLowerCase().includes(query.value.toLowerCase()))));
const published = computed(() => works.value.filter((work) => work.status === "published").length);
const featured = ref<Array<{ work: Work; featured: { workId: string; note: string; sort: number; featuredAt: string } }>>([]);
const featuredOpen = ref(false);
const featuredTarget = ref<Work | null>(null);
const featuredForm = reactive({ note: "", sort: 1 });
const featuring = ref(false);
const exhibitionOpen = ref(false);
const editingExhibition = ref<OrgExhibition | null>(null);
const exhibitionSaving = ref(false);
const exhibitionForm = reactive({
  title: "", description: "", coverUrl: "", workIds: [] as string[],
  startAt: "", endAt: "", status: "draft", sort: 0,
});

async function load() {
  loading.value = true;
  try {
    const [workData, featuredData, assetData, exhibitionData] = await Promise.all([
      api.get<Work[]>("/api/org/v1/works"),
      api.get<typeof featured.value>("/api/org/v1/works/featured"),
      api.get<Asset[]>("/api/org/v1/assets"),
      api.get<OrgExhibition[]>("/api/org/v1/exhibitions"),
    ]);
    works.value = workData;
    featured.value = featuredData;
    assets.value = assetData;
    exhibitions.value = exhibitionData;
  } catch (error) {
    toast.error(formatApiError(error));
  } finally {
    loading.value = false;
  }
}

function openFeature(work: Work) {
  featuredTarget.value = work;
  featuredForm.note = "";
  featuredForm.sort = featured.value.length + 1;
  featuredOpen.value = true;
}

async function saveFeature() {
  if (!featuredTarget.value) return;
  featuring.value = true;
  try {
    await api.post(`/api/org/v1/works/${featuredTarget.value.id}/feature`, featuredForm);
    toast.success("已加入校内推荐");
    featuredOpen.value = false;
    await load();
  } catch (error) {
    toast.error(formatApiError(error));
  } finally {
    featuring.value = false;
  }
}

async function unfeature(workID: string) {
  if (!window.confirm("确认从校内推荐中移除？")) return;
  try {
    await api.delete(`/api/org/v1/works/${workID}/feature`);
    toast.success("已取消推荐");
    await load();
  } catch (error) {
    toast.error(formatApiError(error));
  }
}

function openExhibition(exhibition?: OrgExhibition) {
  editingExhibition.value = exhibition || null;
  const now = new Date();
  Object.assign(exhibitionForm, exhibition ? {
    title: exhibition.title, description: exhibition.description, coverUrl: exhibition.coverUrl,
    workIds: [...exhibition.workIds], startAt: exhibition.startAt.slice(0, 10), endAt: exhibition.endAt.slice(0, 10),
    status: exhibition.status, sort: exhibition.sort,
  } : {
    title: "", description: "", coverUrl: "", workIds: [],
    startAt: now.toISOString().slice(0, 10), endAt: new Date(now.getTime() + 7 * 86400000).toISOString().slice(0, 10),
    status: "draft", sort: exhibitions.value.length,
  });
  exhibitionOpen.value = true;
}

function toggleExhibitionWork(workID: string) {
  exhibitionForm.workIds = exhibitionForm.workIds.includes(workID)
    ? exhibitionForm.workIds.filter((id) => id !== workID)
    : [...exhibitionForm.workIds, workID];
}

async function saveExhibition() {
  if (!exhibitionForm.title.trim() || !exhibitionForm.workIds.length) {
    toast.error("请填写展映标题并至少选择一部作品");
    return;
  }
  exhibitionSaving.value = true;
  try {
    const payload = {
      ...exhibitionForm,
      startAt: new Date(exhibitionForm.startAt).toISOString(),
      endAt: new Date(exhibitionForm.endAt).toISOString(),
    };
    if (editingExhibition.value) await api.patch(`/api/org/v1/exhibitions/${editingExhibition.value.id}`, payload);
    else await api.post("/api/org/v1/exhibitions", payload);
    toast.success("校内展映已保存");
    exhibitionOpen.value = false;
    await load();
  } catch (error) {
    toast.error(formatApiError(error));
  } finally {
    exhibitionSaving.value = false;
  }
}

async function deleteExhibition(exhibition: OrgExhibition) {
  if (!window.confirm(`删除展映「${exhibition.title}」？作品本身不会被删除。`)) return;
  try {
    await api.delete(`/api/org/v1/exhibitions/${exhibition.id}`);
    toast.success("展映已删除");
    await load();
  } catch (error) {
    toast.error(formatApiError(error));
  }
}

function exhibitionStatusLabel(status: string) {
  return { draft: "草稿", published: "已发布", archived: "已归档" }[status] || status;
}

function date(value: string) {
  return new Intl.DateTimeFormat("zh-CN", { month: "short", day: "numeric", hour: "2-digit", minute: "2-digit" }).format(new Date(value));
}

function preview(work: Work) {
  window.open(`http://localhost:3000/square?q=${encodeURIComponent(work.title)}`, "_blank", "noopener");
}

function previewAsset(asset: Asset) {
  window.open(asset.url, "_blank", "noopener");
}

function previewExhibition(exhibition: OrgExhibition) {
  const work = works.value.find((item) => item.id === exhibition.workIds[0]);
  if (work) preview(work);
}

function assetKindLabel(asset: Asset) {
  return { image: "图片", audio: "音频", video: "视频", file: "文件" }[asset.kind] || "素材";
}

function fileSize(size: number) {
  if (size >= 1024 * 1024) return `${(size / 1024 / 1024).toFixed(1)} MB`;
  return `${Math.max(1, Math.round(size / 1024))} KB`;
}

onMounted(load);
</script>

<template>
  <div class="org-works-view">
    <div class="org-page-head"><div><p class="org-eyebrow">STUDENT GALLERY</p><h2>校内作品</h2><p>只展示当前学校成员创作的作品。公开到广场仍需要平台审核。</p></div><div class="org-head-actions"><button v-if="session.can('works.write')" class="org-secondary" @click="openExhibition()"><OrgIcon name="works" :size="15" /> 新建展映</button><button class="org-secondary" @click="load"><OrgIcon name="refresh" :size="15" /> 刷新</button></div></div>
    <div class="org-tabs"><button :class="{ active: activeView === 'works' }" @click="activeView = 'works'">作品 <span>{{ works.length }}</span></button><button :class="{ active: activeView === 'exhibitions' }" @click="activeView = 'exhibitions'">展映编排 <span>{{ exhibitions.length }}</span></button><button :class="{ active: activeView === 'assets' }" @click="activeView = 'assets'">教学素材 <span>{{ assets.length }}</span></button></div>
    <div class="org-gallery-banner"><div><span>✦</span><div><strong>{{ works.length }}</strong><small>学生作品</small></div></div><div><strong>{{ published }}</strong><small>已在校内展示</small></div><p>优秀作品可以在班级展映、校园活动或教育公开页中被更多人看到。</p></div>
    <section v-if="featured.length" class="org-panel org-featured-panel"><div class="org-panel-head"><div><p class="org-eyebrow">SCHOOL PICKS</p><h3>校内推荐</h3></div><span class="org-result-count">{{ featured.length }} 部</span></div><div class="org-featured-list"><div v-for="item in featured" :key="item.work.id"><span class="org-featured-index">{{ item.featured.sort }}</span><span class="org-featured-cover" :style="{ backgroundImage: `url(${item.work.coverUrl})` }" /><div><strong>{{ item.work.title }}</strong><small>{{ item.work.ownerName }} · {{ item.featured.note || "校内展映" }}</small></div><button class="org-text-btn danger" @click="unfeature(item.work.id)">取消推荐</button></div></div></section>
    <div v-if="activeView === 'works' && !loading" class="org-filter-bar"><label class="org-search"><OrgIcon name="search" :size="16" /><input v-model="query" placeholder="搜索作品或学生姓名" /></label><label class="org-select"><OrgIcon name="works" :size="15" /><select v-model="status"><option value="all">全部状态</option><option value="draft">草稿</option><option value="pending">审核中</option><option value="published">已发布</option></select></label></div>
    <div v-if="loading" class="org-work-grid"><div v-for="i in 6" :key="i" class="org-work-card"><div class="skeleton org-work-cover" /></div></div>
    <div v-else-if="activeView === 'works' && filtered.length" class="org-work-grid"><article v-for="work in filtered" :key="work.id" class="org-work-card"><div class="org-work-cover" :style="{ backgroundImage: `url(${work.coverUrl})` }"><span class="org-status" :class="work.status">{{ work.status === "published" ? "已发布" : work.status === "draft" ? "草稿" : "审核中" }}</span><button @click="preview(work)"><OrgIcon name="eye" :size="16" /></button></div><div class="org-work-copy"><h3>{{ work.title }}</h3><p>{{ work.ownerName }} · {{ work.pageCount }} 页 · {{ work.style }}</p><div><span>{{ work.likeCount }} 喜欢</span><span>{{ work.viewCount }} 阅读</span><time>{{ date(work.updatedAt) }}</time></div><button v-if="session.can('works.write')" class="org-text-btn" @click="openFeature(work)">推荐</button></div></article></div>
    <div v-else-if="activeView === 'exhibitions' && exhibitions.length" class="org-exhibition-grid"><article v-for="exhibition in exhibitions" :key="exhibition.id" class="org-exhibition-card"><div class="org-exhibition-cover" :style="{ backgroundImage: `url(${exhibition.coverUrl})` }"><span class="org-status" :class="exhibition.status">{{ exhibitionStatusLabel(exhibition.status) }}</span><span class="org-exhibition-count">{{ exhibition.workIds.length }} 部作品</span></div><div class="org-exhibition-copy"><p class="org-eyebrow">CROSS-CLASS SCREENING</p><h3>{{ exhibition.title }}</h3><p>{{ exhibition.description || "跨班优秀作品联展" }}</p><div class="org-exhibition-meta"><span><OrgIcon name="calendar" :size="13" />{{ new Date(exhibition.startAt).toLocaleDateString("zh-CN") }} - {{ new Date(exhibition.endAt).toLocaleDateString("zh-CN") }}</span><span>排序 {{ exhibition.sort }}</span></div><footer><button class="org-text-btn" @click="previewExhibition(exhibition)"><OrgIcon name="eye" :size="13" /> 预览作品</button><span v-if="session.can('works.write')"><button class="org-text-btn" @click="openExhibition(exhibition)">编辑</button><button class="org-text-btn danger" @click="deleteExhibition(exhibition)">删除</button></span></footer></div></article></div>
    <div v-else-if="activeView === 'exhibitions'" class="org-empty"><OrgIcon name="calendar" :size="26" /><strong>还没有校内展映</strong><p>从不同班级挑选作品，编排一场校园展映活动。</p><button v-if="session.can('works.write')" class="org-primary" @click="openExhibition()">创建第一场展映</button></div>
    <div v-else-if="activeView === 'assets' && assets.length" class="org-work-grid"><article v-for="asset in assets" :key="asset.id" class="org-work-card"><div class="org-work-cover" :style="{ backgroundImage: asset.kind === 'image' ? `url(${asset.thumbUrl || asset.url})` : undefined }"><span class="org-status approved">{{ assetKindLabel(asset) }}</span><button @click="previewAsset(asset)"><OrgIcon name="eye" :size="16" /></button></div><div class="org-work-copy"><h3>{{ asset.name }}</h3><p>{{ asset.ownerName || "机构成员" }} · {{ fileSize(asset.size) }}<template v-if="asset.width"> · {{ asset.width }}×{{ asset.height }}</template></p><div><span>{{ asset.status === "ready" ? "审核通过" : asset.status === "pending" ? "审核中" : asset.status }}</span><time>{{ date(asset.createdAt) }}</time></div><button class="org-text-btn" @click="previewAsset(asset)">打开素材</button></div></article></div>
    <div v-else class="org-empty"><OrgIcon :name="activeView === 'assets' ? 'upload' : 'works'" :size="26" /><strong>{{ activeView === "assets" ? "还没有教学素材" : "还没有匹配的学生作品" }}</strong><p>{{ activeView === "assets" ? "成员上传的图片、音频与文件会按机构隔离展示在这里。" : "学生开始创作后，作品会出现在这里。" }}</p></div>

    <OrgModal :open="featuredOpen" title="推荐校内作品" subtitle="FEATURE WORK" width="520px" @close="featuredOpen = false">
      <div v-if="featuredTarget" class="org-featured-target"><span class="org-featured-cover" :style="{ backgroundImage: `url(${featuredTarget.coverUrl})` }" /><div><strong>{{ featuredTarget.title }}</strong><small>{{ featuredTarget.ownerName }} · {{ featuredTarget.pageCount }} 页</small></div></div>
      <div class="org-form-grid"><label class="org-field full"><span>推荐语</span><textarea v-model="featuredForm.note" rows="3" maxlength="200" placeholder="例如：三年级自然观察课程优秀作品" /></label><label class="org-field full"><span>展示顺序</span><input v-model.number="featuredForm.sort" type="number" min="1" /></label></div>
      <div class="org-note">推荐只在校内展示，不会改变作品的公开审核状态。</div>
      <template #footer><button class="org-secondary" @click="featuredOpen = false">取消</button><button class="org-primary" :disabled="featuring" @click="saveFeature">{{ featuring ? "保存中…" : "加入推荐" }}</button></template>
    </OrgModal>

    <OrgModal :open="exhibitionOpen" :title="editingExhibition ? '编辑校内展映' : '新建校内展映'" subtitle="CROSS-CLASS SCREENING" width="720px" @close="exhibitionOpen = false">
      <div class="org-form-grid">
        <label class="org-field full"><span>展映标题</span><input v-model="exhibitionForm.title" maxlength="80" placeholder="例如：三年级星光成长展" /></label>
        <label class="org-field full"><span>展映简介</span><textarea v-model="exhibitionForm.description" rows="3" maxlength="500" placeholder="说明本次展映的主题、班级或课程背景。" /></label>
        <label class="org-field"><span>开始日期</span><input v-model="exhibitionForm.startAt" type="date" /></label>
        <label class="org-field"><span>结束日期</span><input v-model="exhibitionForm.endAt" type="date" /></label>
        <label class="org-field"><span>展映状态</span><select v-model="exhibitionForm.status"><option value="draft">草稿</option><option value="published">已发布</option><option value="archived">已归档</option></select></label>
        <label class="org-field"><span>展示顺序</span><input v-model.number="exhibitionForm.sort" type="number" min="0" /></label>
        <label class="org-field full"><span>封面地址 <small>留空时使用首部作品封面</small></span><input v-model="exhibitionForm.coverUrl" placeholder="https://... 或 /uploads/..." /></label>
      </div>
      <div class="org-exhibition-picker"><div class="org-panel-head compact"><div><p class="org-eyebrow">WORKS</p><h3>选择参展作品</h3></div><span class="org-result-count">已选 {{ exhibitionForm.workIds.length }} / 50</span></div><div class="org-exhibition-work-list"><label v-for="work in works" :key="work.id" :class="{ selected: exhibitionForm.workIds.includes(work.id) }"><input v-model="exhibitionForm.workIds" type="checkbox" :value="work.id" /><span class="org-featured-cover" :style="{ backgroundImage: `url(${work.coverUrl})` }" /><span><strong>{{ work.title }}</strong><small>{{ work.ownerName }} · {{ work.pageCount }} 页 · {{ work.status === "published" ? "已发布" : "未公开" }}</small></span></label><p v-if="!works.length" class="org-empty-small">当前机构还没有学生作品。</p></div></div>
      <div class="org-note">展映只引用作品，不会复制或修改原作品。删除展映也不会删除学生作品。</div>
      <template #footer><button class="org-secondary" @click="exhibitionOpen = false">取消</button><button class="org-primary" :disabled="exhibitionSaving" @click="saveExhibition">{{ exhibitionSaving ? "保存中…" : "保存展映" }}</button></template>
    </OrgModal>
  </div>
</template>
