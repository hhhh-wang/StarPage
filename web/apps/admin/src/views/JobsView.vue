<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue';
import { onBeforeRouteLeave } from 'vue-router';
import { ApiError, createRequestKey, formatApiError } from '@starpage/api-client';
import AdminIcon from '../components/AdminIcon.vue';
import AdminModal from '../components/AdminModal.vue';
import { api } from '../lib/api';
import { useAdminSession } from '../stores/session';
import type { AdminJobEstimate, AdminJobList, Job } from '../types';
import './ai/operations.css';

const session = useAdminSession();
const statuses: Record<string, string> = {
  queued: '排队', running: '执行中', succeeded: '成功', failed: '失败', canceled: '已取消',
};
const capabilities: Record<string, string> = {
  story: '故事', storyboard: '分镜', image: '文生图', page_image: '场景生图', character: '角色形象',
  text: '文本', image_edit: '图像编辑', video: '视频', tts: '配音', card: '卡牌', export: '导出', moderation: '审核',
};
const costSources = {
  reported: '供应商回传', estimated: '配置估算', local: '本地处理', fallback: '本地降级', mixed: '多次尝试合计',
};
const pageSize = 20;
const rows = ref<Job[]>([]);
const total = ref(0);
const page = ref(1);
const loading = ref(false);
const loaded = ref(false);
const error = ref('');
const message = ref('');
const updatedAt = ref('');
const status = ref('all');
const capability = ref('all');
const query = ref('');
const search = ref('');
const autoRefresh = ref(true);
const pages = computed(() => Math.max(1, Math.ceil(total.value / pageSize)));
const hasFilters = computed(() => Boolean(search.value || query.value || status.value !== 'all' || capability.value !== 'all'));

const selected = ref<Job | null>(null);
const detailID = ref('');
const detailOpen = ref(false);
const detailLoading = ref(false);
const detailError = ref('');
const actionOpen = ref(false);
const action = ref<'retry' | 'cancel'>('retry');
type ActionTarget = Pick<Job, 'id' | 'ownerId'> & { retryable: boolean };
const target = ref<ActionTarget | null>(null);
const reason = ref('');
const confirmed = ref(false);
const saving = ref(false);
const actionError = ref('');
const needsCheck = ref(false);
const checking = ref(false);
const checked = ref(false);
const requestKey = ref('');
const estimate = ref<AdminJobEstimate | null>(null);
const estimating = ref(false);
const estimateError = ref('');
const found = ref<Job[]>([]);
const storageKey = computed(() => 'starpage.admin.pendingJob.' + (session.admin?.id || 'unknown'));
const canConfirm = computed(() => action.value === 'cancel' || (target.value?.retryable && estimate.value?.canRun && !estimateError.value && !estimating.value));

let disposed = false;
let listVersion = 0;
let detailVersion = 0;
let estimateVersion = 0;
let timer: ReturnType<typeof setTimeout> | undefined;

function label(value: string) {
  return statuses[value] || capabilities[value] || value;
}

function jobTool(job: Job) {
  const parameters = job.input?.parameters as Record<string, unknown> | undefined;
  return typeof parameters?.tool === 'string' ? parameters.tool : '';
}

function jobLabel(job: Job) {
  const tool = jobTool(job);
  if (tool === 'voice-clone') return '语音克隆';
  if (job.output?.mode === 'local-preview' && ['doodle', 'eraser', 'inpaint', 'outpaint'].includes(tool)) {
    return label(job.capability) + ' · 本地预览';
  }
  return label(job.capability);
}

function date(value?: string) {
  if (!value || !Number.isFinite(Date.parse(value))) return '—';
  return new Date(value).toLocaleString('zh-CN', { hour12: false });
}

function duration(job: Pick<Job, 'startedAt' | 'completedAt'>) {
  if (!job.startedAt || !job.completedAt) return '—';
  const ms = Date.parse(job.completedAt) - Date.parse(job.startedAt);
  return Number.isFinite(ms) && ms >= 0 ? (ms / 1000).toFixed(1) + ' 秒' : '—';
}

function costLabel(value: Pick<Job, 'costMicros' | 'costSource'>) {
  // 任务总额为零时服务端会省略金额，尝试记录缺少来源时的默认零值则不能当作已计费。
  if (!value.costSource && !value.costMicros) return '暂无费用记录';
  const source = value.costSource ? costSources[value.costSource] : '历史记录';
  return source + ' · ¥' + ((value.costMicros ?? 0) / 1_000_000).toFixed(6);
}

function safeMessage(value: string) {
  if (/https?:\/\/|bearer\s|authorization|cookie|token|secret|api[-_ ]?key|password|签名地址|密钥|1[3-9]\d{9}|[\w.+-]+@[\w.-]+/i.test(value)) {
    return '错误信息包含敏感字段，已隐藏。请按任务 ID 核对。';
  }
  return value;
}

// 输入输出只提取排查所需的参数、规模与资产标识，避免展开用户正文、媒体地址和上游原始载荷。
function payloadSummary(data: Record<string, unknown>) {
  const summary: Record<string, string> = {};
  const parameters = data.parameters && typeof data.parameters === 'object' ? data.parameters : {};
  const values: Record<string, unknown> = { ...parameters, ...data };
  if (data.artifact && typeof data.artifact === 'object') {
    const artifact = data.artifact as Record<string, unknown>;
    values.artifactId = artifact.id;
    values.mimeType = artifact.mimeType;
    values.artifactSize = artifact.size;
    values.status = artifact.status;
  }
  const labels: Record<string, string> = {
    toolKey: '工具', model: '模型', provider: '供应商', assetId: '资产 ID', pageId: '页面 ID', format: '格式',
    ratio: '比例', resolution: '分辨率', count: '数量', speed: '语速', duration: '时长', mimeType: '媒体类型',
    status: '结果状态', workType: '作品类型', result: '处理结果',
    artifactId: '导出文件 ID', artifactSize: '字节数', width: '宽度', height: '高度', pageCount: '页数',
    shotCount: '镜头数', sourceRevision: '来源版本', watermark: '水印', narration: '旁白', music: '配乐',
  };
  for (const [key, title] of Object.entries(labels)) {
    const value = values[key];
    if (typeof value === 'boolean') summary[title] = value ? '是' : '否';
    if (typeof value === 'number' || (typeof value === 'string' && /^[\w.:/-]{1,100}$/.test(value) && !value.includes('://'))) {
      summary[title] = String(value);
    }
  }
  const texts = { prompt: '提示词', story: '故事', synopsis: '梗概', moral: '寓意', text: '文本', reply: '回复' };
  for (const [key, title] of Object.entries(texts)) {
    const value = values[key];
    if (typeof value === 'string' && value) summary[title] = [...value].length + ' 字';
  }
  const collections = { images: '图片', referenceImages: '参考图', characters: '角色', shots: '分镜' };
  for (const [key, title] of Object.entries(collections)) {
    const value = values[key];
    if (Array.isArray(value)) summary[title] = value.length + ' 项';
  }
  if (values.imageUrl && !summary['图片']) summary['图片'] = '1 项';
  if (values.audioUrl) summary['音频'] = '1 项';
  if (values.videoUrl) summary['视频'] = '1 项';
  if (values.downloadUrl) summary['下载文件'] = '已生成';
  return summary;
}

const payloads = computed(() => {
  const job = selected.value;
  if (!job) return [];
  if (jobTool(job) === 'voice-clone') {
    const input: Record<string, string> = { 工具: '语音克隆' };
    if (typeof job.input.prompt === 'string' && job.input.prompt) input['音色名称'] = [...job.input.prompt].length + ' 字';
    const sections = [{ title: '输入参数', fields: input }];
    const output = job.output;
    if (job.status === 'succeeded' && output) {
      const hasVoiceId = typeof output.voiceId === 'string' && output.voiceId.trim() !== '';
      if (hasVoiceId && output.mode === 'voice-clone' && output.status === 'ready') {
        sections.push({ title: '输出结果', fields: { 处理结果: '已创建个人音色' } });
      } else if (!hasVoiceId && typeof output.audioUrl === 'string' && output.audioUrl.trim()) {
        sections.push({ title: '输出结果', fields: { 合成音频: '1 项' } });
      }
    }
    return sections;
  }
  const sections = [{ title: '输入参数', fields: payloadSummary(job.input || {}) }];
  if (job.output) sections.push({ title: '输出结果', fields: payloadSummary(job.output) });
  return sections;
});

function retryable(job: Job) {
  if (jobTool(job) === 'voice-clone' || job.input?.systemKind === 'publication_moderation') return false;
  return ['failed', 'canceled'].includes(job.status) || (job.status === 'succeeded' && job.capability === 'export');
}

function stopTimer() {
  if (timer !== undefined) window.clearTimeout(timer);
  timer = undefined;
}

function schedule() {
  stopTimer();
  if (disposed || loading.value || !autoRefresh.value || document.hidden || saving.value || needsCheck.value) return;
  timer = window.setTimeout(() => void load(), 5000);
}

async function load() {
  const version = ++listVersion;
  stopTimer();
  loading.value = true;
  try {
    const value = await api.get<AdminJobList>('/api/admin/v1/jobs', {
      page: page.value, pageSize, status: status.value, capability: capability.value, q: search.value,
    });
    if (disposed || version !== listVersion) return;
    rows.value = value.items;
    total.value = value.total;
    page.value = value.page;
    loaded.value = true;
    updatedAt.value = new Date().toLocaleTimeString('zh-CN', { hour12: false });
    error.value = '';
  } catch (failure) {
    if (!disposed && version === listVersion) error.value = safeMessage(formatApiError(failure));
  } finally {
    if (!disposed && version === listVersion) {
      loading.value = false;
      schedule();
    }
  }
}

function changePage(next: number) {
  page.value = next;
  loaded.value = false;
  error.value = '';
  void load();
}

function searchJobs() {
  search.value = query.value.trim();
  changePage(1);
}

function clearFilters() {
  query.value = '';
  if (status.value === 'all' && capability.value === 'all') searchJobs();
  else {
    status.value = 'all';
    capability.value = 'all';
  }
}

async function loadDetail() {
  const id = detailID.value;
  const version = ++detailVersion;
  detailLoading.value = true;
  detailError.value = '';
  try {
    const value = await api.get<Job>('/api/admin/v1/jobs/' + encodeURIComponent(id));
    if (!disposed && version === detailVersion) selected.value = value;
  } catch (failure) {
    if (!disposed && version === detailVersion) detailError.value = safeMessage(formatApiError(failure));
  } finally {
    if (version === detailVersion) detailLoading.value = false;
  }
}

async function openDetail(job: Job) {
  if (saving.value) return;
  detailID.value = job.id;
  selected.value = null;
  detailOpen.value = true;
  await loadDetail();
}

function closeDetail() {
  detailVersion++;
  detailOpen.value = false;
  selected.value = null;
}

async function getEstimate() {
  if (!target.value?.retryable || action.value !== 'retry' || needsCheck.value) return;
  const version = ++estimateVersion;
  estimating.value = true;
  estimateError.value = '';
  estimate.value = null;
  confirmed.value = false;
  try {
    const value = await api.get<AdminJobEstimate>('/api/admin/v1/jobs/' + encodeURIComponent(target.value.id) + '/retry-estimate');
    if (!disposed && version === estimateVersion) estimate.value = value;
  } catch (failure) {
    if (!disposed && version === estimateVersion) estimateError.value = safeMessage(formatApiError(failure));
  } finally {
    if (version === estimateVersion) estimating.value = false;
  }
}

async function openAction(kind: 'retry' | 'cancel', job: Job) {
  if (saving.value || checking.value || !session.can('jobs.write')) return;
  const canRetry = retryable(job);
  if (kind === 'retry' && !canRetry) return;
  if (needsCheck.value) {
    actionOpen.value = true;
    return;
  }
  estimateVersion++;
  estimating.value = false;
  estimateError.value = '';
  estimate.value = null;
  action.value = kind;
  target.value = { id: job.id, ownerId: job.ownerId, retryable: canRetry };
  reason.value = '';
  confirmed.value = false;
  actionError.value = '';
  checked.value = false;
  found.value = [];
  requestKey.value = createRequestKey();
  actionOpen.value = true;
  if (kind === 'retry') await getEstimate();
}

function remember() {
  try {
    window.sessionStorage.setItem(storageKey.value, JSON.stringify({
      action: action.value, jobId: target.value?.id, requestKey: requestKey.value,
    }));
  } catch { /* 存储不可用时仍可在当前页面核对。 */ }
}

function forget() {
  try {
    window.sessionStorage.removeItem(storageKey.value);
  } catch { /* 读取恢复记录时只会查询原请求。 */ }
}

async function submit() {
  if (saving.value || needsCheck.value || checking.value || !target.value || !session.can('jobs.write')) return;
  const note = reason.value.trim();
  if (!confirmed.value || !note || [...note].length > 200) {
    actionError.value = '请填写 1–200 字原因，并核对本次操作。';
    return;
  }
  if (!canConfirm.value) {
    actionError.value = '请先成功预估并确认可执行。';
    return;
  }
  const job = target.value;
  const kind = action.value;
  const body = kind === 'retry' ? { requestKey: requestKey.value, expectedCost: estimate.value!.cost, reason: note } : { reason: note };
  saving.value = true;
  stopTimer();
  actionError.value = '';
  message.value = '';
  remember();
  try {
    const value = await api.post<Job>('/api/admin/v1/jobs/' + encodeURIComponent(job.id) + '/' + kind, body);
    if (disposed) return;
    forget();
    actionOpen.value = false;
    message.value = kind === 'retry'
      ? '已创建重试任务 ' + value.id + '，预扣 ' + value.cost + ' 积分。'
      : '取消请求已确认，请以任务状态和积分账本为准。';
    if (detailOpen.value && detailID.value === job.id && kind === 'cancel') selected.value = value;
  } catch (failure) {
    if (disposed) return;
    needsCheck.value = !(failure instanceof ApiError) || failure.commitUnconfirmed || failure.status >= 500;
    actionError.value = needsCheck.value
      ? '操作结果未确认，请查询任务及账本，当前请求不会自动重放。'
      : safeMessage(formatApiError(failure));
    if (!needsCheck.value) {
      forget();
      if (kind === 'retry' && failure instanceof ApiError && failure.status === 409) await getEstimate();
    }
  } finally {
    saving.value = false;
  }
  if (!disposed && !needsCheck.value) await load();
}

async function inspect() {
  if (saving.value || checking.value || !target.value || !needsCheck.value) return;
  checking.value = true;
  checked.value = false;
  found.value = [];
  actionError.value = '';
  try {
    const values = action.value === 'retry'
      ? (await api.get<AdminJobList>('/api/admin/v1/jobs', { page: 1, pageSize, requestKey: requestKey.value })).items
      : [await api.get<Job>('/api/admin/v1/jobs/' + encodeURIComponent(target.value.id))];
    if (disposed) return;
    found.value = values;
    checked.value = true;
  } catch (failure) {
    if (!disposed) actionError.value = '查询失败：' + safeMessage(formatApiError(failure));
  } finally {
    checking.value = false;
  }
}

function accept() {
  if (!checked.value || checking.value) return;
  needsCheck.value = false;
  actionOpen.value = false;
  forget();
  message.value = found.value.length ? '已读取服务器结果。' : '未查到对应重试任务，请核对审计和积分账本后决定后续操作。';
  void load();
}

function visibility() {
  stopTimer();
  if (!document.hidden && !loading.value && autoRefresh.value && !needsCheck.value && !saving.value) void load();
}

watch([status, capability], searchJobs);
watch(autoRefresh, schedule);
watch(reason, () => { confirmed.value = false; }, { flush: 'sync' });
onMounted(() => {
  document.addEventListener('visibilitychange', visibility);
  try {
    const raw = window.sessionStorage.getItem(storageKey.value);
    if (raw) {
      const pending = JSON.parse(raw);
      if (typeof pending.jobId === 'string' && ['retry', 'cancel'].includes(pending.action) && typeof pending.requestKey === 'string') {
        action.value = pending.action;
        target.value = { id: pending.jobId, ownerId: '', retryable: false };
        requestKey.value = pending.requestKey;
        needsCheck.value = true;
        actionOpen.value = true;
      }
    }
  } catch { /* 无有效恢复标识时正常读取列表。 */ }
  void load();
});
onBeforeRouteLeave(() => session.signedIn === false || (!saving.value && !checking.value));
onBeforeUnmount(() => {
  disposed = true;
  listVersion++;
  detailVersion++;
  estimateVersion++;
  stopTimer();
  document.removeEventListener('visibilitychange', visibility);
});
</script>

<template>
  <div class="ai-console">
    <header class="admin-page-head">
      <div class="ai-heading">
        <h2>生成任务</h2>
        <span v-if="!session.can('jobs.write')" class="admin-status"><AdminIcon name="lock" :size="14" />只读</span>
      </div>
      <div class="admin-head-actions">
        <label class="console-check"><input v-model="autoRefresh" type="checkbox" />每 5 秒刷新</label>
        <button class="admin-secondary" :disabled="loading || saving" @click="load">
          <AdminIcon name="refresh" :size="17" />刷新任务
        </button>
      </div>
    </header>

    <form class="admin-panel console-filters ai-tools ai-job-filters" role="search" @submit.prevent="searchJobs">
      <label>
        搜索任务
        <input v-model="query" type="search" placeholder="任务、用户、作品 ID 或模型" :disabled="saving" />
      </label>
      <label>
        任务状态
        <select v-model="status" :disabled="saving">
          <option value="all">全部状态</option>
          <option v-for="(name, value) in statuses" :key="value" :value="value">{{ name }}</option>
        </select>
      </label>
      <label>
        生成能力
        <select v-model="capability" :disabled="saving">
          <option value="all">全部能力</option>
          <option v-for="(name, value) in capabilities" :key="value" :value="value">{{ value === 'tts' ? '配音与语音克隆' : name }}</option>
        </select>
      </label>
      <button type="submit" class="admin-primary" :disabled="saving"><AdminIcon name="search" :size="17" />搜索</button>
      <button v-if="hasFilters" type="button" class="admin-secondary" :disabled="saving" @click="clearFilters">重置筛选</button>
    </form>

    <div v-if="error" class="console-error" role="alert">
      <span>{{ error }}<template v-if="loaded">，当前显示上次读取的任务。</template></span>
      <button :disabled="loading" @click="load">重试任务列表</button>
    </div>
    <div v-if="message" class="console-message" role="status">{{ message }}</div>
    <div v-if="needsCheck" class="console-error" role="alert">
      <span>{{ target?.id }} 的操作结果待确认。</span>
      <button @click="actionOpen = true">查询操作结果</button>
    </div>
    <div v-if="loaded" class="ai-result-line">
      <strong role="status">共 {{ total }} 条匹配任务</strong>
      <span>每页 {{ pageSize }} 条</span>
      <span class="ai-freshness">
        <AdminIcon name="clock" :size="15" />
        {{ loading ? '正在刷新…' : '最近刷新 ' + updatedAt }}
        <template v-if="autoRefresh && needsCheck"> · 核对期间暂停刷新</template>
      </span>
    </div>

    <section v-if="loaded || loading" class="admin-panel">
      <p v-if="!loaded" class="console-loading" role="status">读取任务…</p>
      <div v-else-if="rows.length" class="console-table-wrap" tabindex="0" role="region" aria-label="生成任务列表">
        <table class="admin-table ai-console-table ai-jobs-table">
          <thead>
            <tr>
              <th scope="col">任务 / 用户</th>
              <th scope="col">能力 / 模型</th>
              <th scope="col">状态与进度</th>
              <th scope="col">积分 / 上游费用</th>
              <th scope="col">操作</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="job in rows" :key="job.id" :data-status="job.status">
              <td class="ai-identity">
                <code>{{ job.id }}</code>
                <small>用户 {{ job.ownerId }}</small>
                <small v-if="job.retryOf">重试自 {{ job.retryOf }}</small>
                <small>创建于 {{ date(job.createdAt) }}</small>
              </td>
              <td class="ai-scope">
                <strong>{{ jobLabel(job) }}</strong>
                <small>{{ job.model || '—' }}</small>
                <small v-if="job.provider">{{ job.provider }}</small>
              </td>
              <td class="ai-job-state">
                <div class="ai-console-progress">
                  <span class="admin-status" :class="job.status">{{ label(job.status) }}</span>
                  <strong>{{ job.progress }}%</strong>
                  <progress :value="job.progress" max="100" :aria-label="'任务 ' + job.id + ' 进度'" />
                </div>
                <small>
                  {{ job.attempts }} 次尝试
                  <template v-if="job.stage && ['running', 'queued'].includes(job.status)"> · {{ job.stage }}</template>
                  <span v-if="job.deadLetter" class="ai-alert-text"> · 已进入死信队列</span>
                </small>
              </td>
              <td class="ai-job-cost">
                <strong>{{ job.cost }} 积分</strong>
                <small>{{ costLabel(job) }}</small>
              </td>
              <td class="ai-row-actions">
                <div class="ai-console-actions">
                  <button class="admin-text-btn" @click="openDetail(job)">查看任务</button>
                  <template v-if="session.can('jobs.write')">
                    <button v-if="retryable(job)" class="admin-text-btn" :disabled="saving || needsCheck" @click="openAction('retry', job)">重试</button>
                    <button
                      v-if="['running', 'queued'].includes(job.status)" class="admin-text-btn danger"
                      :disabled="saving || needsCheck" @click="openAction('cancel', job)"
                    >取消任务</button>
                  </template>
                </div>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
      <div v-else-if="!error" class="console-empty ai-empty" role="status">
        <AdminIcon :name="hasFilters ? 'search' : 'jobs'" :size="24" />
        <span>{{ hasFilters ? '没有匹配任务，请调整筛选条件。' : '暂无生成任务。' }}</span>
        <button v-if="hasFilters" class="admin-secondary small" @click="clearFilters">清除条件</button>
      </div>
    </section>
    <nav v-if="loaded && pages > 1" class="console-pagination" aria-label="任务分页">
      <button class="admin-secondary" :disabled="page <= 1 || loading" @click="changePage(page - 1)">
        <AdminIcon name="chevron-left" :size="16" />上一页
      </button>
      <span>{{ page }} / {{ pages }}</span>
      <button class="admin-secondary" :disabled="page >= pages || loading" @click="changePage(page + 1)">
        下一页<AdminIcon name="chevron-right" :size="16" />
      </button>
    </nav>

    <AdminModal :open="detailOpen" title="生成任务详情" width="880px" :busy="saving" @close="closeDetail">
      <div class="ai-console-detail">
        <p v-if="detailLoading && !selected" class="console-loading" role="status">读取任务详情…</p>
        <div v-if="detailError" class="console-error" role="alert">
          <span>{{ detailError }}<template v-if="selected">，当前显示上次读取的详情。</template></span>
          <button :disabled="detailLoading" @click="loadDetail">重试详情</button>
        </div>
        <template v-if="selected">
          <header class="ai-job-heading" :data-status="selected.status">
            <div class="ai-target">
              <h3>{{ jobLabel(selected) }}<template v-if="selected.stage"> · {{ selected.stage }}</template></h3>
              <code>任务 ID {{ selected.id }}</code>
            </div>
            <div class="ai-console-progress">
              <span class="admin-status" :class="selected.status">{{ label(selected.status) }}</span>
              <strong>{{ selected.progress }}%</strong>
              <progress :value="selected.progress" max="100" aria-label="当前任务进度" />
            </div>
          </header>
          <dl class="ai-console-metrics ai-job-metrics">
            <div><dt>尝试次数</dt><dd>{{ selected.attempts }} 次</dd></div>
            <div><dt>最近一次耗时</dt><dd>{{ duration(selected.attemptHistory?.at(-1) ?? selected) }}</dd></div>
            <div><dt>积分 / 原价</dt><dd>{{ selected.cost }} / {{ selected.originalCost }}</dd></div>
            <div><dt>累计上游费用</dt><dd>{{ costLabel(selected) }}</dd></div>
          </dl>
          <div v-if="selected.error || selected.deadLetter" class="console-error" role="alert">
            <span v-if="selected.error">{{ safeMessage(selected.error) }}</span>
            <span v-if="selected.deadLetter">已停止自动重试。<template v-if="retryable(selected)">请核对失败原因和上游状态再决定是否重新生成。</template></span>
          </div>
          <p v-if="jobTool(selected) === 'voice-clone' && ['failed', 'canceled'].includes(selected.status)" class="ai-console-note">
            再次创建个人音色需要用户本人重新授权并录制。
          </p>
          <dl class="ai-facts ai-job-facts">
            <div><dt>用户 ID</dt><dd>{{ selected.ownerId }}</dd></div>
            <div><dt>作品 ID</dt><dd>{{ selected.workId || '无关联作品' }}</dd></div>
            <div><dt>模型</dt><dd>{{ selected.model || '—' }}</dd></div>
            <div><dt>供应商</dt><dd>{{ selected.provider || '—' }}</dd></div>
            <div><dt>队列</dt><dd>{{ selected.queueName || '—' }}</dd></div>
            <div><dt>创建时间</dt><dd>{{ date(selected.createdAt) }}</dd></div>
            <div><dt>最近开始</dt><dd>{{ date(selected.startedAt) }}</dd></div>
            <div><dt>结束时间</dt><dd>{{ date(selected.completedAt) }}</dd></div>
            <div v-if="selected.retryOf"><dt>原任务 ID</dt><dd>{{ selected.retryOf }}</dd></div>
          </dl>

          <section class="ai-history" aria-label="执行记录">
            <h3>执行记录</h3>
            <ol v-if="selected.attemptHistory?.length">
              <li v-for="attempt in selected.attemptHistory" :key="attempt.attempt" :data-status="attempt.status">
                <header>
                  <strong>第 {{ attempt.attempt }} 次</strong>
                  <span class="admin-status" :class="attempt.status">{{ label(attempt.status) }}</span>
                  <span v-if="attempt.timedOut" class="ai-alert-text">请求超时</span>
                  <strong class="ai-attempt-cost">{{ costLabel(attempt) }}</strong>
                </header>
                <dl class="ai-facts ai-job-facts">
                  <div><dt>模型</dt><dd>{{ attempt.model || '—' }}</dd></div>
                  <div><dt>供应商</dt><dd>{{ attempt.provider || '—' }}</dd></div>
                  <div><dt>开始时间</dt><dd>{{ date(attempt.startedAt) }}</dd></div>
                  <div><dt>结束时间</dt><dd>{{ date(attempt.completedAt) }}</dd></div>
                  <div><dt>执行耗时</dt><dd>{{ duration(attempt) }}</dd></div>
                  <div v-if="attempt.timeoutSeconds"><dt>超时设置</dt><dd>{{ attempt.timeoutSeconds }} 秒</dd></div>
                </dl>
                <p v-if="attempt.error" class="ai-alert-text">原因：{{ safeMessage(attempt.error) }}</p>
              </li>
            </ol>
            <p v-else class="console-help">{{ selected.attempts ? '该任务暂无逐次执行明细。' : '该任务尚无执行记录。' }}</p>
          </section>

          <div class="ai-payloads">
            <details v-for="item in payloads" :key="item.title" class="ai-console-json">
              <summary>{{ item.title }}</summary>
              <dl v-if="Object.keys(item.fields).length" class="ai-facts ai-job-facts">
                <div v-for="(value, key) in item.fields" :key="key"><dt>{{ key }}</dt><dd>{{ value }}</dd></div>
              </dl>
              <p v-else class="console-help">暂无可显示的摘要。</p>
            </details>
          </div>
        </template>
      </div>
      <template #footer>
        <button class="admin-secondary" @click="closeDetail">关闭</button>
        <button class="admin-primary" :disabled="detailLoading" @click="loadDetail">
          <AdminIcon name="refresh" :size="16" />{{ detailLoading ? '读取中…' : '刷新详情' }}
        </button>
      </template>
    </AdminModal>

    <AdminModal
      :open="actionOpen" :title="action === 'retry' ? '重试生成任务' : '取消生成任务'"
      width="680px" :busy="saving || checking" @close="actionOpen = false"
    >
      <div class="ai-console-detail">
        <dl class="ai-facts ai-operation-target">
          <div><dt>任务 ID</dt><dd>{{ target?.id }}</dd></div>
          <div><dt>用户 ID</dt><dd>{{ target?.ownerId || found[0]?.ownerId || '查询后核对' }}</dd></div>
        </dl>
        <div v-if="actionError" class="console-error" role="alert">{{ actionError }}</div>
        <template v-if="needsCheck">
          <div class="ai-console-actions">
            <button class="admin-secondary" :disabled="checking" @click="inspect">
              <AdminIcon name="refresh" :size="16" />{{ checking ? '查询中…' : '查询服务器结果' }}
            </button>
          </div>
          <p v-for="job in found" :key="job.id" class="console-message" role="status">
            {{ job.id }} · {{ label(job.status) }} · {{ job.cost }} 积分
          </p>
          <p v-if="checked && !found.length" class="ai-console-note warning" role="status">暂未找到重试任务，请同时核对积分账本和审计记录。</p>
        </template>
        <template v-else>
          <template v-if="action === 'retry'">
            <p v-if="estimating" class="console-loading" role="status">正在预估当前积分…</p>
            <div v-if="estimateError" class="console-error" role="alert">
              {{ estimateError }}<button @click="getEstimate">重试积分预估</button>
            </div>
            <template v-if="estimate">
              <dl class="ai-console-metrics ai-estimate">
                <div><dt>本次预扣积分</dt><dd>{{ estimate.cost }}</dd></div>
                <div><dt>用户可用积分</dt><dd>{{ estimate.balance }}</dd></div>
                <div><dt>冻结积分</dt><dd>{{ estimate.held }}</dd></div>
              </dl>
              <dl class="ai-facts ai-operation-target">
                <div><dt>模型</dt><dd>{{ estimate.model }}</dd></div>
                <div><dt>供应商</dt><dd>{{ estimate.provider }}</dd></div>
                <div v-if="estimate.originalCost != null"><dt>原价</dt><dd>{{ estimate.originalCost }} 积分</dd></div>
              </dl>
              <div v-if="!estimate.canRun" class="console-error" role="alert">
                {{ safeMessage(estimate.blockedReason || '可用积分不足') }}<button @click="getEstimate">重试积分预估</button>
              </div>
            </template>
          </template>
          <p v-else class="ai-console-note warning">仅取消尚未结束的任务，服务端确认取消后释放本次预扣。已完成任务不能取消。</p>
          <fieldset class="console-fields ai-console-fields" :disabled="saving">
            <label class="admin-field">
              <span>操作原因<small aria-hidden="true">{{ reason.length }} / 200</small></span>
              <textarea v-model="reason" maxlength="200" rows="3" required aria-label="操作原因" />
            </label>
            <label class="console-check ai-confirm">
              <input v-model="confirmed" type="checkbox" :disabled="!canConfirm" />
              <span>已核对任务、用户和{{ action === 'retry' ? '预扣积分' : '取消影响' }}，确认执行。</span>
            </label>
          </fieldset>
        </template>
      </div>
      <template #footer>
        <button class="admin-secondary" :disabled="saving || checking" @click="actionOpen = false">关闭</button>
        <button v-if="needsCheck" class="admin-primary" :disabled="!checked || checking" @click="accept">已核对，关闭本次操作</button>
        <button
          v-else class="admin-primary" :class="{ danger: action === 'cancel' }"
          :disabled="saving || !confirmed || !canConfirm || !reason.trim()" @click="submit"
        >{{ saving ? '处理中…' : '确认执行' }}</button>
      </template>
    </AdminModal>
  </div>
</template>
