<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, reactive, ref, watch } from "vue";
import { useRoute, useRouter } from "vue-router";
import { formatApiError } from "@starpage/api-client";

import AppIcon from "../components/AppIcon.vue";
import { api, downloadPrivateFile } from "../lib/api";
import { watchJob, type JobWatcher } from "../lib/jobs";
import { useSessionStore } from "../stores/session";
import { useToastStore } from "../stores/toast";
import type { Artifact, CardItem, CardProject, CardTheme, Job, Work, WorkDetail } from "../types";

const route = useRoute();
const router = useRouter();
const session = useSessionStore();
const toast = useToastStore();
const themes = ref<CardTheme[]>([]);
const project = ref<CardProject | null>(null);
const work = ref<Work | null>(null);
const loading = ref(true);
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

const workID = computed(() => String(route.params.id || ""));
const selectedCard = computed(() => project.value?.cards[selectedIndex.value] || null);
const theme = computed(() => project.value?.theme || null);
const set = computed(() => project.value?.set || null);
const selectedTheme = computed(() => themes.value.find((item) => item.id === startForm.themeId) || themes.value[0] || null);
const cardCost = computed(() => (session.plan?.level ? 4 : 5));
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
  window.setTimeout(() => {
    applyingProject = false;
  }, 0);
}

async function loadThemes() {
  themes.value = await api.get<CardTheme[]>("/api/v1/catalog/card-themes");
  if (themes.value[0] && !themes.value.some((item) => item.id === startForm.themeId)) {
    startForm.themeId = themes.value[0].id;
  }
}

async function load() {
  loading.value = true;
  try {
    await loadThemes();
    if (!workID.value) return;
    const [cardProject, detail] = await Promise.all([
      api.get<CardProject>(`/api/v1/cards/${workID.value}`),
      api.get<WorkDetail>(`/api/v1/works/${workID.value}`),
    ]);
    if (detail.work.type !== "card") {
      await router.replace("/works");
      return;
    }
    work.value = detail.work;
    applyProject(cardProject);
  } catch (error) {
    toast.error(formatApiError(error));
    await router.replace("/works");
  } finally {
    loading.value = false;
  }
}

async function startCreate() {
  if (creating.value || !startForm.themeId) return;
  creating.value = true;
  try {
    const detail = await api.post<WorkDetail>("/api/v1/cards", {
      themeId: startForm.themeId,
      name: startForm.name.trim(),
      description: startForm.description.trim(),
      cardCount: Number(startForm.cardCount),
      mode: startForm.mode,
    });
    await router.replace(`/cards/${detail.work.id}`);
  } catch (error) {
    toast.error(formatApiError(error));
  } finally {
    creating.value = false;
  }
}

async function saveSet(silent = false) {
  if (!workID.value || !project.value || saving.value) return;
  saving.value = true;
  try {
    const updated = await api.patch<CardProject>(`/api/v1/cards/${workID.value}`, {
      name: project.value.set.name,
      description: project.value.set.description,
      step: step.value,
    });
    applyProject(updated);
    if (!silent) toast.success("卡组设置已保存");
  } catch (error) {
    if (!silent) toast.error(formatApiError(error));
    throw error;
  } finally {
    saving.value = false;
  }
}

async function saveCard(silent = false) {
  if (!workID.value || !selectedCard.value || saving.value) return;
  const card = selectedCard.value;
  saving.value = true;
  try {
    const updated = await api.patch<CardItem>(`/api/v1/cards/${workID.value}/cards/${card.id}`, card);
    project.value!.cards[selectedIndex.value] = updated;
    dirty.value = false;
    if (!silent) toast.success("卡牌已保存");
  } catch (error) {
    if (!silent) toast.error(formatApiError(error));
    throw error;
  } finally {
    saving.value = false;
  }
}

async function saveAll(silent = true) {
  if (!project.value) return;
  await saveSet(silent);
  if (selectedCard.value) await saveCard(silent);
}

async function changeStep(next: number) {
  if (!project.value) return;
  try {
    await saveAll(true);
  } catch {
    return;
  }
  step.value = Math.min(3, Math.max(1, next));
  await saveSet(true);
  window.scrollTo({ top: 0, behavior: "smooth" });
}

function selectCard(index: number) {
  selectedIndex.value = index;
  cardFace.value = "front";
  step.value = 3;
  void saveSet(true);
}

async function generateArt(card: CardItem) {
  if (!workID.value || generatingCardID.value) return;
  generatingCardID.value = card.id;
  try {
    await saveCard(true);
    const job = await api.post<Job>(`/api/v1/cards/${workID.value}/cards/${card.id}/generate`);
    activeJob.value = job;
    watcher?.cancel();
    watcher = watchJob(job.id, (progress) => {
      activeJob.value = progress;
    });
    await watcher.promise;
    const refreshed = await api.get<CardProject>(`/api/v1/cards/${workID.value}`);
    applyProject(refreshed);
    toast.success("卡面主图已生成");
    await session.refreshProfile();
  } catch (error) {
    toast.error(formatApiError(error));
  } finally {
    generatingCardID.value = "";
    activeJob.value = null;
    watcher = null;
  }
}

async function addCard() {
  if (!workID.value) return;
  try {
    const card = await api.post<CardItem>(`/api/v1/cards/${workID.value}/cards`);
    project.value?.cards.push(card);
    if (project.value) project.value.set.cardCount = project.value.cards.length;
    selectedIndex.value = (project.value?.cards.length || 1) - 1;
    step.value = 3;
    toast.success("已添加一张卡牌");
  } catch (error) {
    toast.error(formatApiError(error));
  }
}

async function removeCard(card: CardItem) {
  if (!workID.value || !window.confirm(`删除「${card.name}」？`)) return;
  try {
    await api.delete(`/api/v1/cards/${workID.value}/cards/${card.id}`);
    const refreshed = await api.get<CardProject>(`/api/v1/cards/${workID.value}`);
    applyProject(refreshed);
    toast.success("卡牌已删除");
  } catch (error) {
    toast.error(formatApiError(error));
  }
}

async function exportCards() {
  if (!workID.value || exporting.value) return;
  exporting.value = true;
  try {
    await saveAll(true);
    const artifact = await api.get<Artifact>(`/api/v1/cards/${workID.value}/export`);
    await downloadPrivateFile(artifact.url, artifact.name);
    toast.success("卡组已导出");
  } catch (error) {
    toast.error(formatApiError(error));
  } finally {
    exporting.value = false;
  }
}

async function publishCards() {
  if (!workID.value || publishing.value) return;
  publishing.value = true;
  try {
    await saveAll(true);
    const result = await api.post<{ message: string }>(`/api/v1/works/${workID.value}/publish`);
    toast.success(result.message || "卡组已提交审核");
    await load();
  } catch (error) {
    toast.error(formatApiError(error));
  } finally {
    publishing.value = false;
  }
}

function typeLabel(value: string) {
  return cardTypes.find((item) => item.value === value)?.label || value;
}

function statusLabel(value?: string) {
  return { draft: "草稿", pending: "审核中", published: "已发布", rejected: "需修改" }[value || "draft"] || value;
}

function markDirty() {
  if (!applyingProject) dirty.value = true;
}

watch(
  () => route.params.id,
  () => void load(),
);
watch(project, markDirty, { deep: true });
onMounted(load);
onBeforeUnmount(() => watcher?.cancel());
</script>

<template>
  <div v-if="!workID" class="card-start-page">
    <section class="card-start-head">
      <p class="eyebrow">CARD WORKSHOP</p>
      <h2>从一方世界开始，<br /><em>做一套可以讲故事的卡牌。</em></h2>
      <p>选择文化主题，生成十二张预设套组，再逐张编辑角色、道具、场景和双面卡背。</p>
    </section>
    <section class="card-theme-picker">
      <button v-for="item in themes" :key="item.id" class="card-theme-option" :class="{ active: startForm.themeId === item.id }" :style="{ '--theme-color': item.color }" @click="startForm.themeId = item.id">
        <span class="card-theme-art" :style="{ backgroundImage: `url(${item.coverUrl})` }"><i>{{ item.faction }}</i></span>
        <span class="card-theme-copy"><strong>{{ item.name }}</strong><p>{{ item.description }}</p><small>{{ item.tags.join(" · ") }}</small></span>
        <span class="card-theme-check"><AppIcon name="check" :size="15" /></span>
      </button>
    </section>
    <section class="card-start-form">
      <div><p class="eyebrow">SET UP</p><h3>{{ selectedTheme?.name }}</h3><p>{{ selectedTheme?.description }}</p></div>
      <label class="field"><span>套组名称</span><input v-model="startForm.name" maxlength="40" :placeholder="`${selectedTheme?.name || '卡牌'} · 12 张套组`" /></label>
      <label class="field"><span>套组简介</span><textarea v-model="startForm.description" rows="3" :placeholder="selectedTheme?.description" /></label>
      <div class="card-start-options">
        <label class="field"><span>卡牌数量</span><select v-model.number="startForm.cardCount"><option :value="8">8 张 · 轻量套组</option><option :value="12">12 张 · 标准套组</option><option :value="16">16 张 · 扩展套组</option></select></label>
        <label class="field"><span>创建方式</span><select v-model="startForm.mode"><option value="preset">预设套组</option><option value="custom">自定义空白套组</option></select></label>
      </div>
      <button class="start-button" :disabled="creating || !startForm.themeId" @click="startCreate"><AppIcon name="cards" :size="18" />{{ creating ? "正在铺开卡桌…" : "创建卡牌套组" }}</button>
      <p class="start-cost">创建免费 · 单张卡面主图 {{ cardCost }} 积分</p>
    </section>
  </div>

  <div v-else-if="loading" class="card-loading"><div class="skeleton card-loading-head" /><div class="card-loading-grid"><div class="skeleton" /><div class="skeleton" /></div></div>

  <div v-else-if="project && work" class="card-workshop-shell">
    <header class="card-topbar">
      <button class="wizard-back" @click="router.push('/works')"><AppIcon name="chevron-left" :size="18" /> 我的作品</button>
      <div class="card-title-block"><input v-model="project.set.name" maxlength="40" /><span>{{ saving ? "保存中…" : dirty ? "有未保存修改" : "进度已保存" }}</span></div>
      <div class="card-top-actions"><span class="balance-note"><span class="points-gem">✦</span>{{ session.balance }} 积分</span><span class="badge" :class="work.status">{{ statusLabel(work.status) }}</span><button class="secondary-button" :disabled="saving" @click="saveAll(false)"><AppIcon name="save" :size="15" /> 保存</button><button class="secondary-button" :disabled="exporting" @click="exportCards"><AppIcon name="download" :size="15" /> 导出</button><button class="primary-button" :disabled="publishing" @click="publishCards"><AppIcon name="upload" :size="15" /> {{ publishing ? "提交中…" : "发布" }}</button></div>
    </header>

    <div class="card-progress">
      <button v-for="item in stepDefs" :key="item.index" :class="{ active: step === item.index, done: step > item.index }" @click="changeStep(item.index)"><span class="step-node"><AppIcon v-if="step > item.index" name="check" :size="14" /><template v-else>{{ item.index }}</template></span><span><strong>{{ item.label }}</strong><small>{{ item.hint }}</small></span></button>
    </div>

    <div v-if="activeJob" class="wizard-job-banner card-job-banner"><span class="job-orbit"><AppIcon name="sparkles" :size="17" /></span><div><strong>{{ activeJob.stage }}</strong><span>正在绘制卡面主图</span></div><div class="job-progress-track"><i :style="{ width: `${activeJob.progress}%` }" /></div><b>{{ activeJob.progress }}%</b></div>

    <section v-if="step === 1" class="card-panel card-theme-step">
      <div class="card-theme-hero" :style="{ '--theme-color': theme?.color, backgroundImage: theme?.coverUrl ? `url(${theme.coverUrl})` : undefined }">
        <div class="card-theme-hero-shade" /><div class="card-theme-hero-copy"><p class="eyebrow">WORLD & FACTION</p><h3>{{ theme?.name }}</h3><p>{{ theme?.description }}</p><div><span v-for="tag in theme?.tags" :key="tag">{{ tag }}</span></div></div><span class="card-faction-seal">{{ theme?.faction }}</span>
      </div>
      <div class="card-theme-detail-grid"><article><span>01</span><h4>世界设定</h4><p>{{ theme?.prompt }}</p></article><article><span>02</span><h4>套组结构</h4><p>角色卡、道具卡与场景卡交替组成 {{ project.cards.length }} 张探索套组，每张都拥有独立卡背。</p></article><article><span>03</span><h4>视觉方向</h4><p>卡面主图会继承主题的文化标签、阵营色与统一提示词，单张重新生成仍保持世界观。</p></article></div>
      <div class="card-foot-actions"><span>主题已确定，下一步查看套组结构。</span><button class="primary-button" @click="changeStep(2)">进入套组 <AppIcon name="chevron-right" :size="16" /></button></div>
    </section>

    <section v-else-if="step === 2" class="card-panel card-set-step">
      <div class="card-set-head"><div><p class="eyebrow">SET OVERVIEW</p><h3>{{ project.set.name }}</h3><p>{{ project.set.description }}</p></div><div class="card-set-metrics"><span><strong>{{ project.cards.length }}</strong>卡牌</span><span><strong>{{ readyCards }}</strong>已绘卡面</span><span><strong>{{ project.cards.filter((card) => card.rarity === 'SSR').length }}</strong>SSR</span></div></div>
      <div class="card-set-grid">
        <article v-for="(card, index) in project.cards" :key="card.id" class="mini-card" :class="[`rarity-${card.rarity.toLowerCase()}`, `type-${card.type}`]" @click="selectCard(index)">
          <div class="mini-card-art" :style="{ backgroundImage: card.imageUrl ? `url(${card.imageUrl})` : undefined, backgroundColor: theme?.color }"><span v-if="!card.imageUrl" class="mini-card-glyph">{{ typeLabel(card.type).slice(0, 1) }}</span><span class="mini-rarity">{{ card.rarity }}</span><span class="mini-index">{{ String(index + 1).padStart(2, "0") }}</span></div>
          <div class="mini-card-copy"><small>{{ typeLabel(card.type) }} · {{ card.role }}</small><strong>{{ card.name }}</strong><span><b>◈ {{ card.cost }}</b><b>⚔ {{ card.attack }}</b><b>♥ {{ card.health }}</b></span></div>
        </article>
        <button class="add-card-tile" @click="addCard"><AppIcon name="plus" :size="22" /><strong>添加卡牌</strong><small>最多 24 张</small></button>
      </div>
      <div class="card-foot-actions"><button class="ghost-button" @click="changeStep(1)"><AppIcon name="chevron-left" :size="15" /> 返回主题</button><button class="primary-button" @click="selectedCard ? selectCard(selectedIndex) : changeStep(3)">开始编辑卡牌 <AppIcon name="chevron-right" :size="16" /></button></div>
    </section>

    <section v-else class="card-panel card-editor-step">
      <aside class="card-editor-list">
        <div class="card-editor-list-head"><span>卡牌列表</span><b>{{ selectedIndex + 1 }} / {{ project.cards.length }}</b></div>
        <button v-for="(card, index) in project.cards" :key="card.id" :class="{ active: index === selectedIndex }" @click="selectCard(index)"><span :style="{ backgroundImage: card.imageUrl ? `url(${card.imageUrl})` : undefined, backgroundColor: theme?.color }">{{ card.imageUrl ? "" : card.name.slice(0, 1) }}</span><div><strong>{{ card.name }}</strong><small>{{ card.rarity }} · {{ typeLabel(card.type) }}</small></div><i :class="{ ready: card.imageUrl }" /></button>
        <button class="card-editor-add" @click="addCard"><AppIcon name="plus" :size="15" /> 添加卡牌</button>
      </aside>
      <main v-if="selectedCard" class="card-editor-main">
        <div class="card-preview-column">
          <div class="card-face-toggle"><button :class="{ active: cardFace === 'front' }" @click="cardFace = 'front'">正面</button><button :class="{ active: cardFace === 'back' }" @click="cardFace = 'back'">卡背</button></div>
          <div v-if="cardFace === 'front'" class="tarot-card" :class="[`rarity-${selectedCard.rarity.toLowerCase()}`, `type-${selectedCard.type}`, { empty: !selectedCard.imageUrl }]" :style="{ '--card-color': theme?.color, backgroundImage: selectedCard.imageUrl ? `url(${selectedCard.imageUrl})` : undefined }">
            <div class="tarot-card-overlay" /><div class="tarot-card-top"><span>{{ typeLabel(selectedCard.type) }} · {{ selectedCard.element }}</span><b>{{ selectedCard.rarity }}</b></div><div v-if="!selectedCard.imageUrl" class="tarot-card-placeholder"><AppIcon name="wand" :size="28" /><span>等待生成卡面</span></div><div class="tarot-card-copy"><small>{{ selectedCard.title }}</small><h3>{{ selectedCard.name }}</h3><div class="tarot-stats"><span>◈ {{ selectedCard.cost }}</span><span>⚔ {{ selectedCard.attack }}</span><span>♥ {{ selectedCard.health }}</span></div><div class="tarot-skill"><strong>{{ selectedCard.skillName || "未命名技能" }}</strong><p>{{ selectedCard.skillDescription || "写下这张牌在故事中的能力。" }}</p></div></div>
          </div>
          <div v-else class="tarot-card card-back" :style="{ '--card-color': selectedCard.backColor }"><div class="card-back-pattern" /><div class="card-back-copy"><span>{{ theme?.faction }}</span><h3>{{ project.set.name }}</h3><p>{{ selectedCard.backText }}</p><small>STARPAGE ORIGINAL · {{ selectedCard.rarity }}</small></div></div>
          <button class="card-generate-button" :disabled="Boolean(generatingCardID)" @click="generateArt(selectedCard)"><AppIcon :name="generatingCardID ? 'refresh' : 'wand'" :size="16" :class="{ spin: Boolean(generatingCardID) }" />{{ generatingCardID ? "正在绘制…" : selectedCard.imageUrl ? "重新生成卡面" : "生成卡面主图" }}<span>{{ cardCost }} 积分</span></button>
        </div>
        <div class="card-form-column">
          <div class="card-form-head"><div><p class="eyebrow">CARD DETAILS</p><h3>{{ selectedCard.name }}</h3></div><button class="ghost-button" @click="removeCard(selectedCard)"><AppIcon name="trash" :size="15" /> 删除</button></div>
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
          <div class="card-form-actions"><span>{{ selectedCard.imageUrl ? "卡面主图已就绪" : "尚未生成卡面主图" }}</span><button class="secondary-button" :disabled="saving" @click="saveCard(false)"><AppIcon name="save" :size="15" /> 保存卡牌</button><button class="primary-button" @click="selectedIndex < project.cards.length - 1 ? selectCard(selectedIndex + 1) : changeStep(2)">{{ selectedIndex < project.cards.length - 1 ? "下一张卡牌" : "返回套组" }} <AppIcon name="chevron-right" :size="15" /></button></div>
        </div>
      </main>
    </section>
  </div>
</template>
