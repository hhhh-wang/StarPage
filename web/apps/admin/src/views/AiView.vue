<script setup lang="ts">
import { computed, onMounted, reactive, ref } from "vue";
import { formatApiError } from "@starpage/api-client";

import AdminIcon from "../components/AdminIcon.vue";
import AdminModal from "../components/AdminModal.vue";
import { api } from "../lib/api";
import { useAdminSession } from "../stores/session";
import { useToast } from "../stores/toast";
import type { AdminCardTheme, ModelInfo, OfficialPreset, Provider } from "../types";

const session = useAdminSession();
const toast = useToast();
const providers = ref<Provider[]>([]);
const models = ref<ModelInfo[]>([]);
const loading = ref(true);
const activeTab = ref<"providers" | "models" | "catalog" | "presets" | "cardThemes">("providers");
const editOpen = ref(false);
const editingProvider = ref<Provider | null>(null);
const form = reactive({ status: "healthy", priority: 1, capacity: 50, resetCircuit: false });
const modelOpen = ref(false);
const editingModel = ref<ModelInfo | null>(null);
const modelForm = reactive({ enabled: true, weight: 100, providerId: "", name: "", capabilities: "", upstreamCostMicros: 0 });
const saving = ref(false);
const catalogVoices = ref<Array<{ id: string; name: string; style: string; description: string; premium: boolean; enabled: boolean }>>([]);
const catalogMusic = ref<Array<{ id: string; title: string; mood: string; copyright: string; premium: boolean; enabled: boolean }>>([]);
const catalogStyles = ref<Array<{ id: string; name: string; category: string; prompt: string; version: number; enabled: boolean }>>([]);
const catalogOpen = ref(false);
const catalogKind = ref<"voice" | "music" | "style">("voice");
const catalogTarget = ref<Record<string, unknown> | null>(null);
const catalogForm = reactive({ name: "", description: "", prompt: "", copyright: "", copyrightFileUrl: "", providerId: "", enabled: true, premium: false });
const officialPresets = ref<OfficialPreset[]>([]);
const presetOpen = ref(false);
const editingPreset = ref<OfficialPreset | null>(null);
const presetForm = reactive({ name: "", prompt: "", description: "", toolKey: "" });
const cardThemes = ref<AdminCardTheme[]>([]);
const cardThemeOpen = ref(false);
const editingCardTheme = ref<AdminCardTheme | null>(null);
const cardThemeForm = reactive({ name: "", faction: "", description: "", coverUrl: "", color: "#8A5A44", tags: "", prompt: "", enabled: true });

const healthyCount = computed(() => providers.value.filter((provider) => provider.status === "healthy").length);
const enabledModels = computed(() => models.value.filter((model) => model.enabled).length);
const capabilities = computed(() => new Set(models.value.flatMap((model) => model.capabilities)));

async function load() {
  loading.value = true;
  try {
    const response = await api.get<{ providers: Provider[]; models: ModelInfo[] }>("/api/admin/v1/ai/providers");
    providers.value = response.providers;
    models.value = response.models;
    const catalog = await api.get<{
      voices: typeof catalogVoices.value;
      music: typeof catalogMusic.value;
      styles: typeof catalogStyles.value;
    }>("/api/admin/v1/ai/catalog");
    catalogVoices.value = catalog.voices;
    catalogMusic.value = catalog.music;
    catalogStyles.value = catalog.styles;
    officialPresets.value = await api.get<OfficialPreset[]>("/api/admin/v1/ai/presets");
    cardThemes.value = await api.get<AdminCardTheme[]>("/api/admin/v1/card-themes");
  } catch (error) {
    toast.error(formatApiError(error));
  } finally {
    loading.value = false;
  }
}

function edit(provider: Provider) {
  editingProvider.value = provider;
  form.status = provider.status;
  form.priority = provider.priority;
  form.capacity = provider.capacity;
  form.resetCircuit = provider.circuitState === "open" || provider.circuitState === "half_open";
  editOpen.value = true;
}

async function save() {
  if (!editingProvider.value) return;
  saving.value = true;
  try {
    await api.patch(`/api/admin/v1/ai/providers/${editingProvider.value.id}`, form);
    toast.success("供应商配置已更新");
    editOpen.value = false;
    await load();
  } catch (error) {
    toast.error(formatApiError(error));
  } finally {
    saving.value = false;
  }
}

function editModel(model: ModelInfo) {
  editingModel.value = model;
  modelForm.enabled = model.enabled;
  modelForm.weight = model.weight;
  modelForm.providerId = model.providerId;
  modelForm.name = model.name;
  modelForm.capabilities = model.capabilities.join(", ");
  modelForm.upstreamCostMicros = model.upstreamCostMicros;
  modelOpen.value = true;
}

function updateUpstreamCost(event: Event) {
  const value = Number((event.target as HTMLInputElement).value || 0);
  modelForm.upstreamCostMicros = Math.round(value * 1_000_000);
}

async function saveModel() {
  if (!editingModel.value) return;
  const capabilities = modelForm.capabilities.split(/[,，\s]+/).map((item) => item.trim()).filter(Boolean);
  if (!capabilities.length) {
    toast.error("请至少填写一项能力");
    return;
  }
  saving.value = true;
  try {
    await api.patch(`/api/admin/v1/ai/models/${editingModel.value.id}`, {
      enabled: modelForm.enabled,
      weight: modelForm.weight,
      providerId: modelForm.providerId,
      name: modelForm.name,
      capabilities,
      upstreamCostMicros: modelForm.upstreamCostMicros,
    });
    toast.success("模型映射已更新，新任务将按新权重路由");
    modelOpen.value = false;
    await load();
  } catch (error) {
    toast.error(formatApiError(error));
  } finally {
    saving.value = false;
  }
}

function statusLabel(value: string) {
  return { healthy: "正常", degraded: "降级", down: "不可用", disabled: "已停用" }[value] || value;
}

function circuitLabel(value?: string) {
  return { closed: "熔断已关闭", open: "熔断中", half_open: "半开探测" }[value || "closed"] || "熔断已关闭";
}

function circuitTime(value?: string) {
  if (!value) return "";
  return new Intl.DateTimeFormat("zh-CN", { hour: "2-digit", minute: "2-digit" }).format(new Date(value));
}

function openCatalog(kind: "voice" | "music" | "style", item: Record<string, unknown>) {
  catalogKind.value = kind;
  catalogTarget.value = item;
  catalogForm.name = String(item.name || item.title || "");
  catalogForm.description = String(item.description || item.mood || "");
  catalogForm.prompt = String(item.prompt || "");
  catalogForm.copyright = String(item.copyright || "");
  catalogForm.copyrightFileUrl = String(item.copyrightFileUrl || "");
  catalogForm.providerId = String(item.providerVoiceId || item.providerTrackId || "");
  catalogForm.enabled = Boolean(item.enabled);
  catalogForm.premium = Boolean(item.premium);
  catalogOpen.value = true;
}

async function saveCatalog() {
  if (!catalogTarget.value) return;
  saving.value = true;
  try {
    if (catalogKind.value === "voice") {
      await api.patch(`/api/admin/v1/ai/catalog/voices/${String(catalogTarget.value.id)}`, {
        name: catalogForm.name,
        description: catalogForm.description,
        copyrightFileUrl: catalogForm.copyrightFileUrl,
        providerVoiceId: catalogForm.providerId,
        premium: catalogForm.premium,
        enabled: catalogForm.enabled,
      });
    } else if (catalogKind.value === "music") {
      await api.patch(`/api/admin/v1/ai/catalog/music/${String(catalogTarget.value.id)}`, {
        title: catalogForm.name,
        mood: catalogForm.description,
        copyright: catalogForm.copyright,
        copyrightFileUrl: catalogForm.copyrightFileUrl,
        providerTrackId: catalogForm.providerId,
        premium: catalogForm.premium,
        enabled: catalogForm.enabled,
      });
    } else {
      await api.patch(`/api/admin/v1/ai/catalog/styles/${String(catalogTarget.value.id)}`, {
        name: catalogForm.name,
        prompt: catalogForm.prompt,
        enabled: catalogForm.enabled,
      });
    }
    toast.success("目录配置已更新");
    catalogOpen.value = false;
    await load();
  } catch (error) {
    toast.error(formatApiError(error));
  } finally {
    saving.value = false;
  }
}

function openPreset(preset?: OfficialPreset) {
  editingPreset.value = preset || null;
  Object.assign(presetForm, preset ? {
    name: preset.name, prompt: preset.prompt, description: preset.description, toolKey: preset.toolKey || "",
  } : { name: "", prompt: "", description: "", toolKey: "" });
  presetOpen.value = true;
}

async function savePreset() {
  if (!presetForm.name.trim() || !presetForm.prompt.trim()) {
    toast.error("请填写模板名称和提示词");
    return;
  }
  saving.value = true;
  try {
    const body = { ...presetForm, official: true };
    if (editingPreset.value) await api.patch(`/api/admin/v1/ai/presets/${editingPreset.value.id}`, body);
    else await api.post("/api/admin/v1/ai/presets", body);
    toast.success("官方提示词模板已保存");
    presetOpen.value = false;
    await load();
  } catch (error) {
    toast.error(formatApiError(error));
  } finally {
    saving.value = false;
  }
}

async function deletePreset(preset: OfficialPreset) {
  if (!window.confirm(`删除官方模板「${preset.name}」？用户已保存的个人预设不会受影响。`)) return;
  try {
    await api.delete(`/api/admin/v1/ai/presets/${preset.id}`);
    toast.success("官方模板已删除");
    await load();
  } catch (error) {
    toast.error(formatApiError(error));
  }
}

function openCardTheme(theme?: AdminCardTheme) {
  editingCardTheme.value = theme || null;
  Object.assign(cardThemeForm, theme ? {
    name: theme.name, faction: theme.faction, description: theme.description, coverUrl: theme.coverUrl,
    color: theme.color, tags: theme.tags.join("、"), prompt: theme.prompt, enabled: theme.enabled,
  } : {
    name: "", faction: "", description: "", coverUrl: "", color: "#8A5A44", tags: "", prompt: "", enabled: true,
  });
  cardThemeOpen.value = true;
}

async function saveCardTheme() {
  if (!cardThemeForm.name.trim() || !cardThemeForm.prompt.trim()) {
    toast.error("请填写主题名称和主视觉提示词");
    return;
  }
  saving.value = true;
  try {
    const body = {
      ...cardThemeForm,
      tags: cardThemeForm.tags.split(/[、,，]/).map((item) => item.trim()).filter(Boolean),
    };
    if (editingCardTheme.value) await api.patch(`/api/admin/v1/card-themes/${editingCardTheme.value.id}`, body);
    else await api.post("/api/admin/v1/card-themes", body);
    toast.success("卡牌主题已保存");
    cardThemeOpen.value = false;
    await load();
  } catch (error) {
    toast.error(formatApiError(error));
  } finally {
    saving.value = false;
  }
}

async function deleteCardTheme(theme: AdminCardTheme) {
  if (!window.confirm(`删除卡牌主题「${theme.name}」？仍被套组使用时会被拒绝。`)) return;
  try {
    await api.delete(`/api/admin/v1/card-themes/${theme.id}`);
    toast.success("卡牌主题已删除");
    await load();
  } catch (error) {
    toast.error(formatApiError(error));
  }
}

function date(value: string) {
  return new Intl.DateTimeFormat("zh-CN", { month: "short", day: "numeric", hour: "2-digit", minute: "2-digit" }).format(new Date(value));
}

onMounted(load);
</script>

<template>
  <div class="admin-ai-view">
    <div class="admin-page-head"><div><p class="admin-eyebrow">MODEL OPERATIONS</p><h2>AI 与模型</h2><p>统一查看供应商健康度、模型能力、渠道优先级和密钥配置状态。密钥只保存在服务端。</p></div><div class="admin-head-actions"><span class="admin-env"><i /> {{ healthyCount }} / {{ providers.length }} 供应商正常</span><button class="admin-secondary" @click="load"><AdminIcon name="refresh" :size="15" /> 健康检查</button></div></div>
    <div class="ai-stat-grid"><article><span class="ai-stat-icon"><AdminIcon name="ai" :size="20" /></span><div><strong>{{ providers.length }}</strong><small>AI 供应商</small></div></article><article><span class="ai-stat-icon"><AdminIcon name="chart" :size="20" /></span><div><strong>{{ enabledModels }}</strong><small>启用模型</small></div></article><article><span class="ai-stat-icon"><AdminIcon name="shield" :size="20" /></span><div><strong>{{ capabilities.size }}</strong><small>能力类型</small></div></article><article><span class="ai-stat-icon"><AdminIcon name="jobs" :size="20" /></span><div><strong>{{ providers.reduce((sum, provider) => sum + provider.capacity, 0) }}</strong><small>总并发容量</small></div></article></div>
    <div class="admin-main-tabs"><button :class="{ active: activeTab === 'providers' }" @click="activeTab = 'providers'">供应商与渠道</button><button :class="{ active: activeTab === 'models' }" @click="activeTab = 'models'">模型映射</button><button :class="{ active: activeTab === 'catalog' }" @click="activeTab = 'catalog'">音色 · 音乐 · 风格</button><button :class="{ active: activeTab === 'presets' }" @click="activeTab = 'presets'">提示词模板</button><button :class="{ active: activeTab === 'cardThemes' }" @click="activeTab = 'cardThemes'">卡牌主题</button></div>

    <div v-if="loading" class="ai-provider-grid"><div v-for="i in 4" :key="i" class="admin-panel skeleton-card"><div class="skeleton" /></div></div>
    <div v-else-if="activeTab === 'providers'" class="ai-provider-grid">
      <article v-for="provider in providers" :key="provider.id" class="ai-provider-card">
        <div class="ai-provider-head"><span class="provider-glyph">{{ provider.kind.slice(0, 1).toUpperCase() }}</span><div><h3>{{ provider.name }}</h3><p>{{ provider.id }}</p></div><span class="admin-status" :class="provider.status">{{ statusLabel(provider.status) }}</span></div>
        <div class="provider-health"><span><i :class="provider.status" /> 最近检查 {{ date(provider.lastCheckedAt) }}</span><span>{{ provider.keyConfigured ? "密钥已配置" : "未配置密钥" }}</span></div>
        <div v-if="provider.circuitState || provider.circuitFailures" class="provider-circuit" :class="{ open: provider.circuitState === 'open', half: provider.circuitState === 'half_open' }"><AdminIcon name="shield" :size="13" /><span>{{ circuitLabel(provider.circuitState) }}</span><small v-if="provider.circuitFailures">{{ provider.circuitFailures }} 次连续失败</small><small v-if="provider.circuitState === 'open' && provider.circuitRetryAt">将于 {{ circuitTime(provider.circuitRetryAt) }} 恢复探测</small><small v-else-if="provider.circuitState === 'closed' && provider.circuitFailures === 0">连续失败已清零</small></div>
        <div class="provider-metrics"><div><span>优先级</span><strong>P{{ provider.priority }}</strong></div><div><span>容量</span><strong>{{ provider.capacity }}</strong></div><div><span>模型</span><strong>{{ provider.models.length }}</strong></div></div>
        <div class="provider-models"><span v-for="model in provider.models" :key="model">{{ model }}</span></div>
        <div class="provider-foot"><code>{{ provider.baseUrl }}</code><button v-if="session.can('ai.write')" class="admin-secondary small" @click="edit(provider)">配置</button></div>
      </article>
    </div>
    <section v-else-if="activeTab === 'models'" class="admin-panel"><div class="admin-panel-head"><div><p class="admin-eyebrow">MODEL REGISTRY</p><h3>模型映射</h3></div><span class="admin-security-note">密钥不会在此展示</span></div><div class="admin-table-wrap"><table class="admin-table"><thead><tr><th>模型</th><th>供应商</th><th>能力</th><th>权重</th><th>状态</th><th>操作</th></tr></thead><tbody><tr v-for="model in models" :key="model.id"><td><div class="table-stack"><strong>{{ model.name }}</strong><small>{{ model.id }}</small></div></td><td>{{ model.providerId }}</td><td><div class="tag-row"><span v-for="capability in model.capabilities" :key="capability">{{ capability }}</span></div></td><td>{{ model.weight }}</td><td><span class="admin-status" :class="model.enabled ? 'approved' : 'disabled'">{{ model.enabled ? "启用" : "停用" }}</span></td><td><button v-if="session.can('ai.write')" class="admin-text-btn" @click="editModel(model)">配置</button></td></tr></tbody></table></div></section>

    <section v-else-if="activeTab === 'catalog'" class="catalog-admin-grid">
      <article class="admin-panel"><div class="admin-panel-head"><div><p class="admin-eyebrow">VOICE CATALOG</p><h3>音色</h3></div><span class="admin-result-count">{{ catalogVoices.filter((item) => item.enabled).length }} / {{ catalogVoices.length }} 启用</span></div><div class="catalog-admin-list"><div v-for="voice in catalogVoices" :key="voice.id"><span><strong>{{ voice.name }}</strong><small>{{ voice.style }} · {{ voice.premium ? "会员" : "通用" }}</small></span><span class="admin-status" :class="voice.enabled ? 'approved' : 'disabled'">{{ voice.enabled ? "启用" : "停用" }}</span><button v-if="session.can('ai.write')" class="admin-text-btn" @click="openCatalog('voice', voice)">编辑</button></div></div></article>
      <article class="admin-panel"><div class="admin-panel-head"><div><p class="admin-eyebrow">MUSIC LIBRARY</p><h3>背景音乐</h3></div><span class="admin-result-count">{{ catalogMusic.filter((item) => item.enabled).length }} / {{ catalogMusic.length }} 启用</span></div><div class="catalog-admin-list"><div v-for="track in catalogMusic" :key="track.id"><span><strong>{{ track.title }}</strong><small>{{ track.mood }} · {{ track.copyright }}</small></span><span class="admin-status" :class="track.enabled ? 'approved' : 'disabled'">{{ track.enabled ? "启用" : "停用" }}</span><button v-if="session.can('ai.write')" class="admin-text-btn" @click="openCatalog('music', track)">编辑</button></div></div></article>
      <article class="admin-panel catalog-styles-panel"><div class="admin-panel-head"><div><p class="admin-eyebrow">STYLE PROMPTS</p><h3>风格与提示词</h3></div><span class="admin-result-count">{{ catalogStyles.filter((item) => item.enabled).length }} / {{ catalogStyles.length }} 启用</span></div><div class="catalog-admin-list"><div v-for="style in catalogStyles" :key="style.id"><span><strong>{{ style.name }} <i class="catalog-version">v{{ style.version }}</i></strong><small>{{ style.category }} · {{ style.prompt.slice(0, 40) }}</small></span><span class="admin-status" :class="style.enabled ? 'approved' : 'disabled'">{{ style.enabled ? "启用" : "停用" }}</span><button v-if="session.can('ai.write')" class="admin-text-btn" @click="openCatalog('style', style)">编辑</button></div></div></article>
    </section>

    <section v-else-if="activeTab === 'presets'" class="admin-panel">
      <div class="admin-panel-head"><div><p class="admin-eyebrow">OFFICIAL PROMPT LIBRARY</p><h3>官方提示词模板</h3><p>模板会出现在所有用户对应的 AI 工具预设条中；留空工具键时对所有工具可见。</p></div><button v-if="session.can('ai.write')" class="admin-primary" @click="openPreset()"><AdminIcon name="plus" :size="14" /> 新建模板</button></div>
      <div v-if="loading" class="admin-table-loading"><div v-for="i in 4" :key="i" class="skeleton" /></div>
      <div v-else-if="officialPresets.length" class="admin-table-wrap"><table class="admin-table"><thead><tr><th>模板</th><th>适用工具</th><th>提示词</th><th>创建时间</th><th>操作</th></tr></thead><tbody><tr v-for="preset in officialPresets" :key="preset.id"><td><div class="table-stack"><strong>{{ preset.name }}</strong><small>{{ preset.description }}</small></div></td><td><span class="role-badge">{{ preset.toolKey || "全部工具" }}</span></td><td><div class="prompt-table-cell">{{ preset.prompt }}</div></td><td>{{ date(preset.createdAt) }}</td><td><div class="moderation-actions"><button v-if="session.can('ai.write')" class="admin-text-btn" @click="openPreset(preset)">编辑</button><button v-if="session.can('ai.write')" class="admin-text-btn danger" @click="deletePreset(preset)">删除</button></div></td></tr></tbody></table></div>
      <div v-else class="admin-empty"><AdminIcon name="ai" :size="26" /><strong>还没有官方模板</strong><p>新建模板后，创作者可以在 AI 工具中一键套用。</p></div>
    </section>

    <section v-else class="admin-panel">
      <div class="admin-panel-head"><div><p class="admin-eyebrow">CARD THEME LIBRARY</p><h3>卡牌主题模板</h3><p>管理卡组主题、阵营、标签与主视觉提示词；停用主题会从创作者卡牌工坊隐藏。</p></div><button v-if="session.can('ai.write')" class="admin-primary" @click="openCardTheme()"><AdminIcon name="plus" :size="14" /> 新建主题</button></div>
      <div v-if="loading" class="admin-table-loading"><div v-for="i in 4" :key="i" class="skeleton" /></div>
      <div v-else-if="cardThemes.length" class="admin-table-wrap"><table class="admin-table"><thead><tr><th>主题</th><th>阵营</th><th>标签</th><th>版本</th><th>状态</th><th>更新时间</th><th>操作</th></tr></thead><tbody><tr v-for="theme in cardThemes" :key="theme.id"><td><div class="table-article"><img :src="theme.coverUrl" :alt="theme.name" /><div><strong>{{ theme.name }}</strong><small>{{ theme.description }}</small></div></div></td><td>{{ theme.faction }}</td><td><div class="tag-row"><span v-for="tag in theme.tags" :key="tag">{{ tag }}</span></div></td><td>v{{ theme.version }}</td><td><span class="admin-status" :class="theme.enabled ? 'approved' : 'disabled'">{{ theme.enabled ? "启用" : "停用" }}</span></td><td>{{ date(theme.updatedAt) }}</td><td><div class="moderation-actions"><button v-if="session.can('ai.write')" class="admin-text-btn" @click="openCardTheme(theme)">编辑</button><button v-if="session.can('ai.write')" class="admin-text-btn danger" @click="deleteCardTheme(theme)">删除</button></div></td></tr></tbody></table></div>
      <div v-else class="admin-empty"><AdminIcon name="ai" :size="26" /><strong>还没有卡牌主题</strong><p>新建主题后即可在卡牌工坊创建套组。</p></div>
    </section>

    <AdminModal :open="editOpen" :title="editingProvider ? `配置 ${editingProvider.name}` : '供应商配置'" subtitle="PROVIDER SETTINGS" width="540px" @close="editOpen = false">
      <div class="admin-form-grid"><label class="admin-field"><span>健康状态</span><select v-model="form.status"><option value="healthy">正常</option><option value="degraded">降级</option><option value="down">不可用</option><option value="disabled">停用</option></select></label><label class="admin-field"><span>优先级</span><input v-model.number="form.priority" type="number" min="1" /></label><label class="admin-field"><span>容量</span><input v-model.number="form.capacity" type="number" min="1" /></label><div v-if="editingProvider?.circuitState === 'open' || editingProvider?.circuitState === 'half_open'" class="admin-field full"><span>自动熔断恢复</span><div class="admin-toggle-row compact"><span><strong>立即关闭熔断并清零失败次数</strong><small>仅在后端确认供应商已恢复时使用</small></span><label class="admin-switch"><input v-model="form.resetCircuit" type="checkbox" /><i /></label></div></div></div>
      <div class="admin-warning"><AdminIcon name="shield" :size="15" /><span>密钥仅能通过服务端环境或密钥管理服务注入，后台不会读取或显示明文。</span></div>
      <template #footer><button class="admin-secondary" @click="editOpen = false">取消</button><button class="admin-primary" :disabled="saving" @click="save">{{ saving ? "保存中…" : "保存配置" }}</button></template>
    </AdminModal>

    <AdminModal :open="modelOpen" :title="editingModel ? `配置 ${editingModel.name}` : '模型映射'" subtitle="MODEL ROUTING" width="560px" @close="modelOpen = false">
      <div class="admin-form-grid"><label class="admin-field full"><span>模型名称</span><input v-model="modelForm.name" maxlength="40" /></label><label class="admin-field"><span>供应商</span><select v-model="modelForm.providerId"><option v-for="provider in providers" :key="provider.id" :value="provider.id">{{ provider.name }}</option></select></label><label class="admin-field"><span>路由权重</span><input v-model.number="modelForm.weight" type="number" min="0" max="1000" /></label><label class="admin-field"><span>单次上游成本（元）</span><input :value="modelForm.upstreamCostMicros / 1000000" type="number" min="0" max="100" step="0.01" @input="updateUpstreamCost" /><small class="admin-field-hint">用于任务上游成本与毛利报表，不包含零售积分收入。</small></label><label class="admin-field full"><span>能力（逗号分隔）</span><input v-model="modelForm.capabilities" placeholder="story, storyboard" /></label></div>
      <div class="admin-toggle-row"><span><strong>启用模型</strong><small>停用前必须已有其他模型覆盖相同能力</small></span><label class="admin-switch"><input v-model="modelForm.enabled" type="checkbox" /><i /></label></div>
      <div class="admin-warning"><AdminIcon name="shield" :size="15" /><span>只有健康且容量大于 0 的供应商会参与路由；权重越高越优先。</span></div>
      <template #footer><button class="admin-secondary" @click="modelOpen = false">取消</button><button class="admin-primary" :disabled="saving" @click="saveModel">{{ saving ? "保存中…" : "保存模型" }}</button></template>
    </AdminModal>

    <AdminModal :open="catalogOpen" :title="catalogKind === 'voice' ? '音色配置' : catalogKind === 'music' ? '音乐版权配置' : '风格提示词'" subtitle="CREATIVE CATALOG" width="560px" @close="catalogOpen = false">
      <div class="admin-form-grid">
        <label class="admin-field full"><span>{{ catalogKind === "music" ? "曲目标题" : "名称" }}</span><input v-model="catalogForm.name" maxlength="60" /></label>
        <label v-if="catalogKind === 'voice'" class="admin-field full"><span>描述</span><textarea v-model="catalogForm.description" rows="3" /></label>
        <label v-if="catalogKind === 'music'" class="admin-field full"><span>情绪 / 场景</span><input v-model="catalogForm.description" maxlength="40" /></label>
        <label v-if="catalogKind === 'music'" class="admin-field full"><span>版权状态</span><input v-model="catalogForm.copyright" maxlength="80" placeholder="例如：星页原创授权" /></label>
        <label v-if="catalogKind !== 'style'" class="admin-field"><span>版权文件地址</span><input v-model="catalogForm.copyrightFileUrl" maxlength="300" placeholder="授权书、合同或版权凭证地址" /></label>
        <label v-if="catalogKind !== 'style'" class="admin-field"><span>供应商映射 ID</span><input v-model="catalogForm.providerId" maxlength="80" :placeholder="catalogKind === 'voice' ? '例如 aliyun_voice_xxx' : '例如 music_track_xxx'" /></label>
        <label v-if="catalogKind === 'style'" class="admin-field full"><span>提示词</span><textarea v-model="catalogForm.prompt" rows="5" maxlength="500" /></label>
      </div>
      <div v-if="catalogKind !== 'style'" class="admin-toggle-row"><span><strong>会员专属</strong><small>仅会员可选择</small></span><label class="admin-switch"><input v-model="catalogForm.premium" type="checkbox" /><i /></label></div>
      <div class="admin-toggle-row"><span><strong>启用</strong><small>停用后不再出现在编辑器与公开目录</small></span><label class="admin-switch"><input v-model="catalogForm.enabled" type="checkbox" /><i /></label></div>
      <div class="admin-warning"><AdminIcon name="shield" :size="15" /><span>风格提示词变更会自动递增版本并生成新预览；配置会持久化并在服务重启后保留。</span></div>
      <template #footer><button class="admin-secondary" @click="catalogOpen = false">取消</button><button class="admin-primary" :disabled="saving" @click="saveCatalog">{{ saving ? "保存中…" : "保存配置" }}</button></template>
    </AdminModal>

    <AdminModal :open="presetOpen" :title="editingPreset ? '编辑官方模板' : '新建官方模板'" subtitle="OFFICIAL PROMPT PRESET" width="640px" @close="presetOpen = false">
      <div class="admin-form-grid"><label class="admin-field full"><span>模板名称</span><input v-model="presetForm.name" maxlength="40" /></label><label class="admin-field full"><span>关联工具 Key</span><input v-model="presetForm.toolKey" placeholder="留空表示全部工具，例如 text-to-image" /><small class="admin-field-hint">关联工具必须存在且已启用。</small></label><label class="admin-field full"><span>提示词</span><textarea v-model="presetForm.prompt" rows="7" maxlength="2000" /></label><label class="admin-field full"><span>模板说明</span><input v-model="presetForm.description" maxlength="120" /></label></div>
      <div class="admin-warning"><AdminIcon name="shield" :size="15" /><span>官方模板对所有用户可见；修改不会覆盖用户已经保存的个人预设。</span></div>
      <template #footer><button class="admin-secondary" @click="presetOpen = false">取消</button><button class="admin-primary" :disabled="saving" @click="savePreset">{{ saving ? "保存中…" : "保存模板" }}</button></template>
    </AdminModal>

    <AdminModal :open="cardThemeOpen" :title="editingCardTheme ? '编辑卡牌主题' : '新建卡牌主题'" subtitle="CARD THEME TEMPLATE" width="660px" @close="cardThemeOpen = false">
      <div class="admin-form-grid"><label class="admin-field"><span>主题名称</span><input v-model="cardThemeForm.name" maxlength="40" /></label><label class="admin-field"><span>阵营</span><input v-model="cardThemeForm.faction" maxlength="30" /></label><label class="admin-field full"><span>主题简介</span><textarea v-model="cardThemeForm.description" rows="3" maxlength="300" /></label><label class="admin-field"><span>主题色</span><input v-model="cardThemeForm.color" maxlength="7" placeholder="#8A5A44" /></label><label class="admin-field"><span>标签（逗号分隔）</span><input v-model="cardThemeForm.tags" /></label><label class="admin-field full"><span>主视觉提示词</span><textarea v-model="cardThemeForm.prompt" rows="5" maxlength="500" /></label><label class="admin-field full"><span>封面地址（留空自动生成）</span><input v-model="cardThemeForm.coverUrl" /></label></div>
      <div class="admin-toggle-row"><span><strong>启用主题</strong><small>停用后不再出现在创作者卡牌工坊</small></span><label class="admin-switch"><input v-model="cardThemeForm.enabled" type="checkbox" /><i /></label></div>
      <div class="admin-warning"><AdminIcon name="shield" :size="15" /><span>主题编辑会追加版本；已被套组使用的主题不能删除。</span></div>
      <template #footer><button class="admin-secondary" @click="cardThemeOpen = false">取消</button><button class="admin-primary" :disabled="saving" @click="saveCardTheme">{{ saving ? "保存中…" : "保存主题" }}</button></template>
    </AdminModal>
  </div>
</template>
