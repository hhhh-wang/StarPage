<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, reactive, ref, watch } from 'vue';
import { onBeforeRouteLeave } from 'vue-router';
import { ApiError, formatApiError } from '@starpage/api-client';
import AdminIcon from '../components/AdminIcon.vue';
import AdminModal from '../components/AdminModal.vue';
import { api } from '../lib/api';
import { useAdminSession } from '../stores/session';
import type { AdminCardTheme, ModelInfo, OfficialPreset, Provider } from '../types';
import './ai/operations.css';

type Tab = 'providers' | 'models' | 'catalog' | 'presets' | 'cardThemes';
type Kind = 'provider' | 'model' | 'voice' | 'music' | 'style' | 'preset' | 'theme';
type Mode = 'edit' | 'create' | 'delete' | 'detail';
type Data = Record<string, unknown>;
type Row = { id: string; name: string; kind: Kind; data: Data };
type Snapshot = Partial<Record<Tab, Row[]>>;
type TextKey = 'description' | 'prompt';
type FormValues = Record<string, string | number | boolean> & Partial<Record<TextKey, string>>;
type Field = {
  label: string;
  max?: number;
  min?: number;
  required?: boolean;
  wide?: boolean;
} & (
  | { key: TextKey; type: 'textarea' }
  | { key: string; type?: 'number' | 'bool' | 'provider' | 'status' }
);

const session = useAdminSession();
const tabs: { key: Tab; label: string; icon: string }[] = [
  { key: 'providers', label: '供应商与渠道', icon: 'server' },
  { key: 'models', label: '模型映射', icon: 'ai' },
  { key: 'catalog', label: '音色 · 音乐 · 风格', icon: 'audio' },
  { key: 'presets', label: '提示词模板', icon: 'file' },
  { key: 'cardThemes', label: '卡牌主题', icon: 'image' },
];
const kindLabels = {
  provider: '供应商', model: '模型', voice: '音色', music: '音乐', style: '风格', preset: '提示词模板', theme: '卡牌主题',
};
const capabilityNames: Record<string, string> = {
  story: '故事', storyboard: '分镜', image: '文生图', page_image: '场景生图', character: '角色形象',
  text: '文本', image_edit: '图像编辑', video: '视频', tts: '配音', card: '卡牌', export: '导出', moderation: '审核',
};
const routeStates: Record<string, string> = { healthy: '可用', degraded: '降级', down: '不可用', disabled: '停用' };
const circuitStates: Record<string, string> = { closed: '未熔断', open: '熔断中', half_open: '等待探测' };
const channels: Record<string, string> = { text: '文本', image: '图像', video: '视频', audio: '音频', gateway: '网关' };
const fieldSets: Record<Kind, Field[]> = {
  provider: [
    { key: 'status', label: '路由状态', type: 'status' },
    { key: 'priority', label: '优先级', type: 'number', min: 1, max: 1000 },
    { key: 'capacity', label: '并发上限（任务数）', type: 'number', min: 1, max: 100000 },
    { key: 'resetCircuit', label: '明确重置熔断状态', type: 'bool' },
  ],
  model: [
    { key: 'name', label: '模型名称', required: true, max: 40 },
    { key: 'providerId', label: '所属供应商', type: 'provider', required: true },
    { key: 'capabilities', label: '能力，用逗号分隔', required: true, max: 250, wide: true },
    { key: 'weight', label: '路由权重', type: 'number', min: 0, max: 1000 },
    { key: 'enabled', label: '启用模型', type: 'bool' },
    { key: 'upstreamCostYuan', label: '单次上游成本（元，最多 6 位小数）', required: true, wide: true },
  ],
  voice: [
    { key: 'name', label: '音色名称', required: true, max: 40 },
    { key: 'style', label: '音色风格', max: 40 },
    { key: 'description', label: '音色描述', type: 'textarea', max: 200 },
    { key: 'providerVoiceId', label: '供应商音色 ID', max: 80 },
    { key: 'copyrightFileUrl', label: '版权凭证地址', max: 300 },
    { key: 'premium', label: '会员专属', type: 'bool' },
    { key: 'enabled', label: '启用音色', type: 'bool' },
  ],
  music: [
    { key: 'title', label: '音乐名称', required: true, max: 60 },
    { key: 'mood', label: '情绪', max: 40 },
    { key: 'providerTrackId', label: '供应商曲目 ID', max: 80 },
    { key: 'copyright', label: '版权状态说明', max: 80 },
    { key: 'copyrightFileUrl', label: '版权凭证地址', max: 300, wide: true },
    { key: 'premium', label: '会员专属', type: 'bool' },
    { key: 'enabled', label: '启用音乐', type: 'bool' },
  ],
  style: [
    { key: 'name', label: '风格名称', required: true, max: 40 },
    { key: 'enabled', label: '启用风格', type: 'bool' },
    { key: 'tags', label: '标签，用逗号分隔', max: 250, wide: true },
    { key: 'prompt', label: '风格提示词', required: true, type: 'textarea', max: 500 },
  ],
  preset: [
    { key: 'name', label: '模板名称', required: true, max: 40 },
    { key: 'toolKey', label: '关联工具键，留空用于全部工具', max: 80 },
    { key: 'description', label: '模板说明', type: 'textarea', max: 120 },
    { key: 'prompt', label: '提示词', required: true, type: 'textarea', max: 2000 },
  ],
  theme: [
    { key: 'name', label: '主题名称', required: true, max: 40 },
    { key: 'faction', label: '阵营', max: 30 },
    { key: 'description', label: '主题说明', type: 'textarea', max: 300 },
    { key: 'coverUrl', label: '封面地址，留空生成预览', max: 300, wide: true },
    { key: 'color', label: '主题颜色（#RRGGBB）', required: true, max: 7 },
    { key: 'enabled', label: '启用主题', type: 'bool' },
    { key: 'tags', label: '标签，用逗号分隔', max: 250, wide: true },
    { key: 'prompt', label: '主视觉提示词', required: true, type: 'textarea', max: 500 },
  ],
};

const active = ref<Tab>('providers');
const query = ref('');
const stateFilter = ref('all');
const scope = ref('');
const providerFilter = ref<HTMLSelectElement | null>(null);
const page = ref(1);
const pageSize = 20;
const message = ref('');
const rows = reactive<Record<Tab, Row[]>>({ providers: [], models: [], catalog: [], presets: [], cardThemes: [] });
const loading = reactive<Partial<Record<Tab, boolean>>>({});
const loaded = reactive<Partial<Record<Tab, boolean>>>({});
const errors = reactive<Partial<Record<Tab, string>>>({});
const versions = { providers: 0, models: 0, catalog: 0, presets: 0, cardThemes: 0 };
const readKey = computed(() => group(active.value));
let disposed = false;

const modalOpen = ref(false);
const discardOpen = ref(false);
const mode = ref<Mode>('edit');
const target = ref<Row | null>(null);
const kind = ref<Kind>('provider');
const source = ref<Tab>('providers');
const form = reactive<FormValues>({});
const original = ref('');
const confirmed = ref(false);
const saving = ref(false);
const checking = ref(false);
const needsCheck = ref(false);
const checked = ref(false);
const actionError = ref('');
const actionAlert = ref<HTMLElement | null>(null);
const inspected = ref<Row[]>([]);

const fields = computed(() => fieldSets[kind.value]);
const detailRows = computed(() => {
  if (needsCheck.value) return inspected.value;
  return target.value && mode.value === 'detail' ? [target.value] : [];
});
const dirty = computed(() => ['edit', 'create'].includes(mode.value) && JSON.stringify(form) !== original.value);
const modalTitle = computed(() => {
  const verbs = { create: '新增', edit: '配置', detail: '查看', delete: '删除' };
  return verbs[mode.value] + kindLabels[kind.value];
});
const selectedCapabilities = computed(() => String(form.capabilities || '').split(/[,，、\s]+/).filter(Boolean));
const providerNames = computed(() => new Map(rows.providers.map(row => [row.id, row.name])));
const hasFilters = computed(() => Boolean(query.value.trim() || scope.value || stateFilter.value !== 'all'));
const filtered = computed(() => {
  const search = query.value.trim().toLowerCase();
  return rows[active.value].filter(row => {
    const { data } = row;
    if (scope.value && (row.kind === 'model' ? data.providerId : row.kind) !== scope.value) return false;
    if (stateFilter.value !== 'all') {
      const state = row.kind === 'provider' ? data.status : data.enabled === false ? 'disabled' : 'enabled';
      if (state !== stateFilter.value) return false;
    }
    if (!search) return true;
    const values = [
      row.name, row.id, data.prompt, data.description, data.toolKey, data.tags, data.category, data.faction,
      data.providerId, providerNames.value.get(String(data.providerId)), data.models, data.style, data.mood,
      data.capabilities, ...list(data.capabilities).map(key => capabilityNames[key]),
    ];
    return values.join(' ').toLowerCase().includes(search);
  });
});
const pages = computed(() => Math.max(1, Math.ceil(filtered.value.length / pageSize)));
const visible = computed(() => filtered.value.slice((page.value - 1) * pageSize, page.value * pageSize));

function clearFilters() {
  query.value = '';
  scope.value = '';
  stateFilter.value = 'all';
  page.value = 1;
}

async function showModels(providerId: string) {
  active.value = 'models';
  scope.value = providerId;
  await nextTick();
  providerFilter.value?.focus();
}

function list(value: unknown): string[] {
  return Array.isArray(value) ? value.map(String) : [];
}

function date(value: unknown) {
  if (typeof value !== 'string' || value.startsWith('0001-') || !Number.isFinite(Date.parse(value))) return '未记录';
  return new Date(value).toLocaleString('zh-CN', { hour12: false });
}

function routeName(data: Data) {
  return routeStates[String(data.status)] || '未记录';
}

function circuitName(data: Data) {
  return circuitStates[String(data.circuitState || 'closed')] || '未记录';
}

function channelName(data: Data) {
  return channels[String(data.kind)] || String(data.kind || '未分类');
}

function address(value: unknown) {
  if (!value) return '未填写';
  try {
    const url = new URL(String(value));
    return url.host ? url.protocol + '//' + url.host : '已设置';
  } catch {
    return '已设置';
  }
}

function modelPrice(data: Data) {
  return (Number(data.upstreamCostMicros ?? 0) / 1_000_000).toFixed(6);
}

function normalize(values: Data[], rowKind: Kind): Row[] {
  return values.map(data => ({
    id: String(data.id), name: String(data.name || data.title || data.id), kind: rowKind, data,
  }));
}

async function fetchRows(tab: Tab): Promise<Snapshot> {
  if (tab === 'providers' || tab === 'models') {
    const data = await api.get<{ providers: Provider[]; models: ModelInfo[] }>('/api/admin/v1/ai/providers');
    return { providers: normalize(data.providers, 'provider'), models: normalize(data.models, 'model') };
  }
  if (tab === 'catalog') {
    const data = await api.get<{ voices: Data[]; music: Data[]; styles: Data[] }>('/api/admin/v1/ai/catalog');
    return { catalog: [...normalize(data.voices, 'voice'), ...normalize(data.music, 'music'), ...normalize(data.styles, 'style')] };
  }
  if (tab === 'presets') {
    return { presets: normalize(await api.get<OfficialPreset[]>('/api/admin/v1/ai/presets'), 'preset') };
  }
  return { cardThemes: normalize(await api.get<AdminCardTheme[]>('/api/admin/v1/card-themes'), 'theme') };
}

// 两个路由分区来自同一次读取，必须一起更新并丢弃过期响应。
function group(tab: Tab): Tab {
  return tab === 'models' ? 'providers' : tab;
}

function applySnapshot(data: Snapshot) {
  for (const { key } of tabs) {
    const values = data[key];
    if (values) {
      rows[key] = values;
      loaded[group(key)] = true;
      errors[group(key)] = '';
    }
  }
  page.value = Math.min(page.value, pages.value);
}

async function load(tab = active.value) {
  if (saving.value || checking.value) return;
  const key = group(tab);
  const version = ++versions[key];
  loading[key] = true;
  errors[key] = '';
  try {
    const data = await fetchRows(tab);
    if (!disposed && version === versions[key]) applySnapshot(data);
  } catch (failure) {
    if (!disposed && version === versions[key]) errors[key] = formatApiError(failure);
  } finally {
    if (!disposed && version === versions[key]) loading[key] = false;
  }
}

function fieldValue(field: Field, data: Data) {
  switch (field.key) {
    case 'resetCircuit': return false;
    case 'capabilities': return list(data.capabilities).join(', ');
    case 'tags': return list(data.tags).join('、');
    case 'upstreamCostYuan': return modelPrice(data);
    case 'copyright': return String(data.copyrightStatus || '');
    case 'color': return String(data.color || '#8A5A44');
  }
  const value = data[field.key];
  if (field.type === 'bool') return value !== false;
  if (field.type === 'number') return Number(value ?? field.min ?? 0);
  return String(value ?? '');
}

// 详情与提交结果核对共用业务字段白名单，避免直接展示供应商响应。
function detailFields(row: Row) {
  const { data } = row;
  const items = fieldSets[row.kind].filter(field => field.key !== 'resetCircuit').map(field => {
    const value = fieldValue(field, data);
    let text = String(value);
    if (field.type === 'bool') text = value ? '是' : '否';
    if (field.type === 'status') text = routeName(data);
    if (field.key === 'coverUrl' || field.key === 'copyrightFileUrl') text = address(value);
    if (field.key === 'toolKey' && !value) text = '全部工具';
    return { label: field.label, text: text || '未填写' };
  });
  if (row.kind === 'provider') {
    items.push(
      { label: '渠道类型', text: channelName(data) },
      { label: '渠道地址', text: address(data.baseUrl) },
      { label: '密钥状态', text: data.keyConfigured ? '已配置' : '未配置' },
      { label: '映射模型', text: list(data.models).join('、') || '暂无映射' },
      { label: '最近观测', text: date(data.lastCheckedAt) },
      { label: '熔断状态', text: circuitName(data) },
      { label: '连续失败', text: String(data.circuitFailures ?? 0) + ' 次' },
    );
    if (data.circuitOpenedAt) items.push({ label: '熔断时间', text: date(data.circuitOpenedAt) });
    if (data.circuitRetryAt) items.push({ label: '最早可探测时间', text: date(data.circuitRetryAt) });
  }
  if (data.version != null) items.push({ label: '版本', text: String(data.version) });
  if (data.createdAt) items.push({ label: '创建时间', text: date(data.createdAt) });
  if (data.updatedAt) items.push({ label: '更新时间', text: date(data.updatedAt) });
  return items;
}

function open(rowKind: Kind, row?: Row, nextMode: Mode = 'edit') {
  if (saving.value || checking.value) return;
  if (needsCheck.value) {
    modalOpen.value = true;
    return;
  }
  if (nextMode !== 'detail' && !session.can('ai.write')) return;
  kind.value = rowKind;
  target.value = row ? { ...row, data: { ...row.data } } : null;
  mode.value = nextMode;
  source.value = active.value;
  for (const key of Object.keys(form)) delete form[key];
  for (const field of fields.value) form[field.key] = fieldValue(field, row?.data || {});
  original.value = JSON.stringify(form);
  confirmed.value = false;
  checked.value = false;
  inspected.value = [];
  actionError.value = '';
  modalOpen.value = true;
}

function close() {
  if (saving.value || checking.value) return;
  if (dirty.value && !needsCheck.value) {
    discardOpen.value = true;
    return;
  }
  modalOpen.value = false;
}

function discard() {
  discardOpen.value = false;
  modalOpen.value = false;
  original.value = JSON.stringify(form);
}

function toggleCapability(key: string) {
  const values = new Set(selectedCapabilities.value);
  if (values.has(key)) values.delete(key);
  else values.add(key);
  form.capabilities = [...values].join(', ');
}

function payload(): Data {
  const body: Data = { ...form };
  for (const [key, value] of Object.entries(body)) {
    if (typeof value === 'string') body[key] = value.trim();
  }
  if (kind.value === 'model') {
    body.capabilities = [...new Set(selectedCapabilities.value)];
    body.upstreamCostMicros = Math.round(Number(body.upstreamCostYuan) * 1_000_000);
    delete body.upstreamCostYuan;
  }
  if (kind.value === 'style' || kind.value === 'theme') {
    body.tags = String(body.tags || '').split(/[、,，]/).map(value => value.trim()).filter(Boolean);
  }
  return body;
}

function pathFor() {
  const id = encodeURIComponent(target.value?.id || '');
  const paths = {
    provider: '/ai/providers', model: '/ai/models', preset: '/ai/presets', theme: '/card-themes',
    voice: '/ai/catalog/voices', music: '/ai/catalog/music', style: '/ai/catalog/styles',
  };
  return '/api/admin/v1' + paths[kind.value] + (id ? '/' + id : '');
}

function validate() {
  if (!confirmed.value) return '请核对配置内容并勾选确认。';
  if (mode.value === 'delete') return '';
  if (kind.value === 'model' && form.enabled && form.providerId !== 'starpage-audio' && selectedCapabilities.value.includes('tts')) {
    return '语音能力只能绑定星页音频网关。';
  }
  for (const field of fields.value) {
    const value = form[field.key];
    if (field.type === 'number') {
      if (!Number.isInteger(value) || Number(value) < (field.min ?? 0) || Number(value) > (field.max ?? Infinity)) {
        return field.label + '必须是允许范围内的整数。';
      }
      continue;
    }
    const text = String(value ?? '').trim();
    if (field.required && !text) return '请填写' + field.label + '。';
    if (field.max && [...text].length > field.max) return field.label + '超过允许长度。';
    if (['copyrightFileUrl', 'coverUrl'].includes(field.key) && text) {
      try {
        const parsed = new URL(text);
        if (!['http:', 'https:'].includes(parsed.protocol) || parsed.username || parsed.password) {
          return '资源地址需为无嵌入凭据的 HTTP(S) 地址。';
        }
      } catch {
        return '资源地址格式无效。';
      }
    }
  }
  if (kind.value === 'model') {
    if (!selectedCapabilities.value.length) return '模型至少需要一项能力。';
    if (!/^\d+(\.\d{1,6})?$/.test(String(form.upstreamCostYuan)) || Number(form.upstreamCostYuan) > 100) {
      return '上游成本需为 0–100 元，最多 6 位小数。';
    }
  }
  if (kind.value === 'theme' && !/^#[0-9a-fA-F]{6}$/.test(String(form.color))) return '颜色需为 #RRGGBB 格式。';
  return '';
}

async function save() {
  if (saving.value || checking.value || needsCheck.value || !session.can('ai.write') || mode.value === 'detail') return;
  actionError.value = validate();
  if (actionError.value) return;
  const body = payload();
  const path = pathFor();
  const operation = mode.value;
  const tab = source.value;
  saving.value = true;
  versions[group(tab)]++;
  loading[group(tab)] = false;
  try {
    if (operation === 'delete') await api.delete(path);
    else if (operation === 'create') await api.post(path, body);
    else await api.patch(path, body);
    if (disposed) return;
    modalOpen.value = false;
    original.value = JSON.stringify(form);
    message.value = kindLabels[kind.value] + (operation === 'delete' ? '已删除。' : '配置已保存。');
  } catch (failure) {
    if (disposed) return;
    needsCheck.value = !(failure instanceof ApiError) || failure.commitUnconfirmed || failure.status >= 500;
    actionError.value = needsCheck.value ? '结果尚未确认，请重新读取配置核对，禁止直接重复提交。' : formatApiError(failure);
  } finally {
    saving.value = false;
  }
  if (!disposed && !needsCheck.value && !actionError.value) await load(tab);
}

async function inspect() {
  if (saving.value || checking.value || !needsCheck.value) return;
  checking.value = true;
  checked.value = false;
  inspected.value = [];
  const tab = source.value;
  versions[group(tab)]++;
  loading[group(tab)] = false;
  try {
    const data = await fetchRows(tab);
    if (disposed) return;
    inspected.value = (data[tab] || []).filter(row => row.kind === kind.value &&
      (target.value ? row.id === target.value.id : row.name === String(form.name || form.title).trim()));
    applySnapshot(data);
    checked.value = true;
    actionError.value = '';
  } catch (failure) {
    if (!disposed) actionError.value = '查询失败：' + formatApiError(failure);
  } finally {
    checking.value = false;
  }
}

function accept() {
  if (!checked.value || checking.value) return;
  needsCheck.value = false;
  modalOpen.value = false;
  original.value = JSON.stringify(form);
  message.value = '已读取最新配置，请核对后重新打开需要的操作。';
}

watch(active, () => {
  clearFilters();
  message.value = '';
  void load();
}, { flush: 'sync' });
watch([query, stateFilter, scope], () => { page.value = 1; });
watch(actionError, value => {
  if (value) actionAlert.value?.focus();
}, { flush: 'post' });
watch(form, () => {
  confirmed.value = false;
  actionError.value = '';
}, { flush: 'sync' });
onMounted(() => void load());
onBeforeRouteLeave(() => session.signedIn === false || (!saving.value && !checking.value && !needsCheck.value && !(modalOpen.value && dirty.value)));
onBeforeUnmount(() => { disposed = true; });
</script>

<template>
  <div class="ai-console">
    <header class="admin-page-head">
      <div class="ai-heading">
        <h2>AI 与模型</h2>
        <span v-if="!session.can('ai.write')" class="admin-status"><AdminIcon name="lock" :size="14" />只读</span>
      </div>
      <button class="admin-secondary" :disabled="loading[readKey] || saving || checking" @click="load()">
        <AdminIcon name="refresh" :size="17" />刷新当前配置
      </button>
    </header>

    <div class="admin-panel ai-tools">
      <div class="ai-tabs" role="group" aria-label="AI 配置分区">
        <button
          v-for="tab in tabs" :key="tab.key" :aria-pressed="active === tab.key"
          :disabled="saving || checking" @click="active = tab.key"
        >
          <AdminIcon :name="tab.icon" :size="17" />{{ tab.label }}
        </button>
      </div>
      <form class="console-filters" role="search" @submit.prevent>
        <label>
          搜索当前配置
          <input v-model="query" type="search" :placeholder="active === 'providers' ? '供应商名称、ID 或模型 ID' : '名称、ID、能力或提示词'" />
        </label>
        <label v-if="active === 'models'">
          所属供应商
          <select ref="providerFilter" v-model="scope">
            <option value="">全部供应商</option>
            <option v-for="row in rows.providers" :key="row.id" :value="row.id">{{ row.name }}</option>
          </select>
        </label>
        <label v-if="active === 'catalog'">
          目录类型
          <select v-model="scope">
            <option value="">全部类型</option>
            <option value="voice">音色</option>
            <option value="music">音乐</option>
            <option value="style">风格</option>
          </select>
        </label>
        <label v-if="active === 'providers'">
          路由状态
          <select v-model="stateFilter">
            <option value="all">全部状态</option>
            <option v-for="(name, value) in routeStates" :key="value" :value="value">{{ name }}</option>
          </select>
        </label>
        <label v-else-if="active !== 'presets'">
          启用状态
          <select v-model="stateFilter">
            <option value="all">全部</option>
            <option value="enabled">启用</option>
            <option value="disabled">停用</option>
          </select>
        </label>
        <button v-if="hasFilters" type="button" class="admin-secondary" @click="clearFilters">重置筛选</button>
        <button
          v-if="session.can('ai.write') && ['presets', 'cardThemes'].includes(active)" type="button"
          class="admin-primary" :disabled="needsCheck" @click="open(active === 'presets' ? 'preset' : 'theme', undefined, 'create')"
        >
          <AdminIcon name="plus" :size="17" />{{ active === 'presets' ? '新建模板' : '新建主题' }}
        </button>
      </form>
    </div>

    <div v-if="errors[readKey]" class="console-error" role="alert">
      <span>{{ errors[readKey] }}<template v-if="loaded[readKey]">，当前显示上次读取的配置。</template></span>
      <button @click="load()">重新读取配置</button>
    </div>
    <div v-if="message" class="console-message" role="status">{{ message }}</div>
    <div v-if="needsCheck" class="console-error" role="alert">
      有配置变更待核对。<button @click="modalOpen = true">核对变更结果</button>
    </div>

    <div v-if="loaded[readKey]" class="ai-result-line">
      <strong role="status">{{ loading[readKey] ? '正在刷新…' : filtered.length + ' 个结果' }}</strong>
      <span v-if="active === 'providers'">同一供应商的模型共用并发上限。刷新仅读取最近观测，健康探测由后续请求触发。</span>
      <span v-if="active === 'models'">同一能力先选高权重模型，权重相同时，供应商优先级数字越小越优先。</span>
    </div>
    <p v-if="loading[readKey] && !loaded[readKey]" class="admin-panel console-loading" role="status">读取配置…</p>
    <div v-else-if="visible.length && active === 'providers'" class="ai-console-cards">
      <article v-for="row in visible" :key="row.id" class="admin-panel ai-console-card">
        <header class="ai-provider-head">
          <span class="ai-channel-icon"><AdminIcon name="server" :size="21" /></span>
          <div>
            <h3>{{ row.name }}</h3>
            <small>{{ channelName(row.data) }} · <code>{{ row.id }}</code></small>
          </div>
          <span class="admin-status" :class="String(row.data.status)">路由{{ routeName(row.data) }}</span>
        </header>
        <dl class="ai-console-metrics">
          <div><dt>优先级</dt><dd>{{ row.data.priority }}</dd></div>
          <div><dt>并发上限</dt><dd>{{ row.data.capacity }}</dd></div>
          <div>
            <dt>映射模型</dt>
            <dd>
              <button class="ai-model-link" :aria-label="'查看 ' + row.name + ' 的模型映射'" @click="showModels(row.id)">
                {{ list(row.data.models).length }}<AdminIcon name="chevron-right" :size="16" />
              </button>
            </dd>
          </div>
        </dl>
        <dl class="ai-observations">
          <div>
            <dt>熔断状态</dt>
            <dd>
              <strong :data-circuit="String(row.data.circuitState || 'closed')">{{ circuitName(row.data) }}</strong>
              <span>连续失败 {{ row.data.circuitFailures ?? 0 }} 次</span>
            </dd>
          </div>
          <div><dt>最近观测</dt><dd>{{ date(row.data.lastCheckedAt) }}</dd></div>
          <div v-if="row.data.circuitRetryAt"><dt>最早可探测时间</dt><dd>{{ date(row.data.circuitRetryAt) }}</dd></div>
          <div v-if="row.data.baseUrl"><dt>渠道地址</dt><dd>{{ address(row.data.baseUrl) }}</dd></div>
        </dl>
        <footer>
          <span class="ai-key-state" :class="{ missing: !row.data.keyConfigured }">
            <AdminIcon name="lock" :size="15" />{{ row.data.keyConfigured ? '密钥已配置' : '密钥未配置' }}
          </span>
          <div class="ai-console-actions">
            <button class="admin-secondary small" @click="open(row.kind, row, 'detail')">查看配置</button>
            <button v-if="session.can('ai.write')" class="admin-primary small" :disabled="needsCheck" @click="open(row.kind, row)">配置供应商</button>
          </div>
        </footer>
      </article>
    </div>

    <section v-else-if="visible.length" class="admin-panel">
      <div class="console-table-wrap" tabindex="0" role="region" aria-label="AI 配置列表">
        <table class="admin-table ai-console-table ai-config-table">
          <thead>
            <tr>
              <th scope="col">名称 / 标识</th>
              <th scope="col">{{ active === 'models' ? '供应商' : '类型 / 范围' }}</th>
              <th scope="col">{{ active === 'models' ? '能力与计价' : '配置摘要' }}</th>
              <th scope="col">{{ active === 'presets' ? '创建时间' : '状态' }}</th>
              <th scope="col">操作</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="row in visible" :key="row.kind + row.id">
              <td class="ai-identity">
                <strong>{{ row.name }}</strong>
                <code>{{ row.id }}</code>
                <small v-if="row.data.version != null">版本 {{ row.data.version }}</small>
              </td>
              <td class="ai-scope">
                <template v-if="row.kind === 'model'">
                  {{ providerNames.get(String(row.data.providerId)) || '供应商' }}
                  <small>{{ row.data.providerId }}</small>
                </template>
                <template v-else>
                  {{ kindLabels[row.kind] }}
                  <small v-if="row.kind === 'preset'">{{ row.data.toolKey || '全部工具' }}</small>
                  <small v-else-if="row.kind === 'music' || row.kind === 'voice'">{{ row.data.premium ? '会员专属' : '全部用户' }}</small>
                  <small v-else>{{ row.data.category || row.data.faction || '通用' }}</small>
                </template>
              </td>
              <td class="ai-summary">
                <template v-if="row.kind === 'model'">
                  <div class="ai-capabilities">
                    <span v-for="key in list(row.data.capabilities)" :key="key" :title="key">{{ capabilityNames[key] || key }}</span>
                  </div>
                  <small>权重 {{ row.data.weight }} · ¥{{ modelPrice(row.data) }}/次</small>
                </template>
                <template v-else-if="row.kind === 'music'">
                  {{ row.data.mood || '未填写情绪' }}
                  <small>版权：{{ row.data.copyrightStatus || '未填写' }}</small>
                </template>
                <template v-else-if="row.kind === 'voice'">
                  {{ row.data.style || '未填写风格' }}
                  <small class="ai-console-prompt">{{ row.data.description }}</small>
                </template>
                <template v-else>
                  <div class="ai-console-prompt">{{ row.data.description || row.data.prompt }}</div>
                  <small v-if="list(row.data.tags).length">{{ list(row.data.tags).join('、') }}</small>
                </template>
              </td>
              <td class="ai-state">
                <small v-if="row.kind === 'preset'">{{ date(row.data.createdAt) }}</small>
                <span v-else class="admin-status" :class="row.data.enabled === false ? 'disabled' : 'active'">
                  {{ row.data.enabled === false ? '停用' : '启用' }}
                </span>
              </td>
              <td class="ai-row-actions">
                <div class="ai-console-actions">
                  <button class="admin-text-btn" @click="open(row.kind, row, 'detail')">查看详情</button>
                  <template v-if="session.can('ai.write')">
                    <button class="admin-text-btn" :disabled="needsCheck" @click="open(row.kind, row)">编辑配置</button>
                    <button v-if="['preset', 'theme'].includes(row.kind)" class="admin-text-btn danger" :disabled="needsCheck" @click="open(row.kind, row, 'delete')">删除</button>
                  </template>
                </div>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
    </section>
    <div v-else-if="!errors[readKey]" class="admin-panel console-empty ai-empty" role="status">
      <AdminIcon name="search" :size="24" />
      <span>{{ hasFilters ? '暂无匹配配置，请调整筛选条件。' : '当前分区暂无配置。' }}</span>
      <button v-if="hasFilters" class="admin-secondary small" @click="clearFilters">清除条件</button>
    </div>
    <nav v-if="pages > 1" class="console-pagination" aria-label="AI 配置分页">
      <button class="admin-secondary" :disabled="page <= 1" @click="page--">上一页</button>
      <span>{{ page }} / {{ pages }}</span>
      <button class="admin-secondary" :disabled="page >= pages" @click="page++">下一页</button>
    </nav>

    <AdminModal :open="modalOpen" :title="modalTitle" width="760px" :busy="saving || checking" @close="close">
      <div v-if="modalOpen" class="ai-console-detail">
        <div v-if="target" class="ai-target">
          <h3>{{ target.name }}</h3>
          <code>{{ target.id }}</code>
        </div>
        <div v-if="actionError" ref="actionAlert" class="console-error" role="alert" tabindex="-1">{{ actionError }}</div>
        <template v-if="needsCheck">
          <div class="ai-console-actions">
            <button class="admin-secondary" :disabled="checking" @click="inspect">
              <AdminIcon name="refresh" :size="16" />{{ checking ? '读取中…' : '读取服务器配置' }}
            </button>
          </div>
          <p v-if="checked && !inspected.length" class="ai-console-note" role="status">未找到匹配项目。创建操作请同时核对审计，避免重复创建。</p>
        </template>
        <template v-if="needsCheck || mode === 'detail'">
          <template v-if="!needsCheck && target">
            <img
              v-if="target.data.coverUrl || (target.data.previewUrl && kind === 'style')" class="ai-console-media"
              v-media-src="String(target.data.coverUrl || target.data.previewUrl)" :alt="target.name"
            />
            <audio v-if="kind === 'music' && target.data.previewUrl" controls preload="none" v-media-src="String(target.data.previewUrl)" />
          </template>
          <section v-for="row in detailRows" :key="row.id">
            <h3 v-if="needsCheck">{{ row.name }} · {{ row.id }}</h3>
            <dl class="ai-facts">
              <div v-for="field in detailFields(row)" :key="field.label">
                <dt>{{ field.label }}</dt>
                <dd>{{ field.text }}</dd>
              </div>
            </dl>
          </section>
        </template>
        <template v-else>
          <p v-if="mode === 'delete'" class="ai-console-note warning">
            确认删除此{{ kindLabels[kind] }}。{{ kind === 'theme' ? '被套组引用的主题不能删除，可先停用。' : '用户已保存的个人预设不受影响。' }}
          </p>
          <fieldset v-else class="console-fields ai-console-fields ai-field-grid" :disabled="saving">
            <div v-for="field in fields" :key="field.key" class="admin-field" :class="{ 'ai-wide': field.wide || field.type === 'textarea' }">
              <label :for="'ai-field-' + field.key">
                {{ field.label }}
                <small v-if="field.type === 'number'" aria-hidden="true">{{ field.min }}–{{ field.max }}</small>
                <small v-else-if="field.type === 'textarea'" aria-hidden="true">{{ String(form[field.key]).length }} / {{ field.max }}</small>
              </label>
              <select v-if="field.type === 'bool'" :id="'ai-field-' + field.key" v-model="form[field.key]">
                <option :value="true">是</option>
                <option :value="false">否</option>
              </select>
              <select v-else-if="field.type === 'status'" :id="'ai-field-' + field.key" v-model="form[field.key]">
                <option v-for="(name, value) in routeStates" :key="value" :value="value">{{ name }}</option>
              </select>
              <select v-else-if="field.type === 'provider'" :id="'ai-field-' + field.key" v-model="form[field.key]" required>
                <option v-for="row in rows.providers" :key="row.id" :value="row.id">{{ row.name }} · {{ routeName(row.data) }}</option>
              </select>
              <textarea
                v-else-if="field.type === 'textarea'" :id="'ai-field-' + field.key" v-model="form[field.key]"
                :aria-label="field.label" :required="field.required" :maxlength="field.max" :rows="field.key === 'prompt' ? 4 : 2"
              />
              <input
                v-else-if="field.type === 'number'" :id="'ai-field-' + field.key" v-model.number="form[field.key]"
                type="number" step="1" :aria-label="field.label" :min="field.min" :max="field.max" required
              />
              <input
                v-else :id="'ai-field-' + field.key" v-model="form[field.key]" :required="field.required"
                :maxlength="field.max" :inputmode="field.key === 'upstreamCostYuan' ? 'decimal' : 'text'"
              />
              <div v-if="field.key === 'capabilities'" class="ai-capabilities" role="group" aria-label="选择模型能力">
                <button
                  v-for="(name, key) in capabilityNames" :key="key" type="button" :title="key"
                  :aria-pressed="selectedCapabilities.includes(key)" @click="toggleCapability(key)"
                >{{ name }}</button>
              </div>
            </div>
          </fieldset>
          <p v-if="kind === 'provider'" class="ai-console-note">
            达到上限后，后续任务保留排队顺序和预扣积分。调低上限后，已认领的任务继续执行，待有空位再接新任务。
          </p>
          <p v-if="kind === 'provider'" class="ai-console-note" :class="{ warning: form.resetCircuit }">
            当前{{ target && circuitName(target.data) }}，连续失败 {{ target?.data.circuitFailures ?? 0 }} 次。选择重置熔断后将清除失败和冷却记录。
          </p>
          <p v-if="kind === 'model'" class="ai-console-note">权重为 0 仍可参与路由。停用模型或移除能力前，请确认已有其他启用模型支持该能力。</p>
          <label class="console-check ai-confirm">
            <input v-model="confirmed" type="checkbox" :disabled="saving" />
            <span>已核对本次配置与影响，确认{{ mode === 'delete' ? '删除' : '保存' }}。</span>
          </label>
        </template>
      </div>
      <template #footer>
        <button class="admin-secondary" :disabled="saving || checking" @click="close">关闭</button>
        <button v-if="needsCheck" class="admin-primary" :disabled="!checked || checking" @click="accept">已核对，关闭操作</button>
        <button v-else-if="mode !== 'detail'" class="admin-primary" :class="{ danger: mode === 'delete' }" :disabled="saving || !confirmed" @click="save">
          {{ saving ? '提交中…' : mode === 'delete' ? '确认删除' : '保存配置' }}
        </button>
      </template>
    </AdminModal>

    <AdminModal :open="discardOpen" title="放弃未保存配置？" width="440px" @close="discardOpen = false">
      <p class="ai-console-note">放弃后将丢弃本次输入。</p>
      <template #footer>
        <button class="admin-secondary" @click="discardOpen = false">继续编辑</button>
        <button class="admin-primary danger" @click="discard">放弃修改</button>
      </template>
    </AdminModal>
  </div>
</template>
