<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue';
import { formatApiError } from '@starpage/api-client';
import AdminIcon from '../components/AdminIcon.vue';
import { api } from '../lib/api';
import { useAdminSession } from '../stores/session';
import type { AnalyticsReport, Dashboard, TrendPoint } from '../types';

const session = useAdminSession();
const canBill = computed(() => session.can('billing.read'));
const canSeeJobs = computed(() => session.can('jobs.read'));
const canSeeAudits = computed(() => session.can('audit.read'));
const data = ref<Dashboard | null>(null);
const analytics = ref<AnalyticsReport | null>(null);
const loading = ref(false);
const analyticsLoading = ref(false);
const loadError = ref('');
const analyticsError = ref('');
const updatedAt = ref('');

const successRate = computed(() => {
  if (!data.value) return '—';
  const { succeededJobs, failedJobs } = data.value;
  const completed = succeededJobs + failedJobs;
  return completed ? `${(succeededJobs / completed * 100).toFixed(1)}%` : '—';
});

const metrics = computed(() => {
  const current = data.value;
  if (!current) return [];
  const items = [
    {
      key: 'users', icon: 'users', label: '平台用户', value: count(current.users),
      note: `近 7 天新增 ${count(current.newUsers)} 人`,
    },
    {
      key: 'works', icon: 'book', label: '未删除作品', value: count(current.works),
      note: `${count(current.publishedWorks)} 个已发布`,
    },
    {
      key: 'jobs', icon: 'jobs', label: '任务成功率', value: successRate.value,
      note: current.succeededJobs || current.failedJobs
        ? `仅计成功 ${count(current.succeededJobs)} 个、失败 ${count(current.failedJobs)} 个`
        : '暂无成功或失败的任务',
    },
  ];
  if (canBill.value) {
    items.push({
      key: 'revenue', icon: 'billing', label: '已支付订单收入', value: money(current.revenueCents),
      note: `${count(current.orders)} 笔，排除退款及退款审核中订单`,
    });
  }
  return items;
});

const series = [
  { key: 'users', label: '新增用户' },
  { key: 'works', label: '新增作品' },
  { key: 'jobs', label: '新增任务' },
] as const;
const metric = ref<'all' | typeof series[number]['key']>('all');
const visibleSeries = computed(() => series.filter(item => metric.value === 'all' || item.key === metric.value));
const trend = computed(() => data.value?.trend ?? []);
const dailyRows = computed(() => [...trend.value].reverse());
const dailyJobs = computed(() => {
  if (!trend.value.length) return '—';
  const total = trend.value.reduce((sum, point) => sum + point.jobs, 0);
  return (total / trend.value.length).toFixed(1);
});

// 服务端按 UTC 自然日从早到晚返回 MM-DD，跨年时也以最后一项为当日。
const today = computed(() => trend.value.at(-1)?.date);
const selectedDay = ref('');
const hoveredDay = ref('');
const highlightedDay = computed(() => hoveredDay.value || selectedDay.value || today.value);
const axisFormatter = new Intl.NumberFormat('zh-CN', { notation: 'compact' });
const axis = computed(() => {
  const values = trend.value.flatMap(point => visibleSeries.value.map(item => point[item.key]));
  const peak = Math.max(0, ...values);
  if (!peak) return null;

  // 保持整数刻度，按当前可见指标的量级选取最多五个等距区间。
  const unit = 10 ** Math.floor(Math.log10(Math.max(1, peak / 5)));
  const step = [unit, 2 * unit, 5 * unit, 10 * unit].find(value => value * 5 >= peak) ?? peak;
  const intervals = Math.ceil(peak / step);
  const ticks = Array.from({ length: intervals + 1 }, (_, i) => (intervals - i) * step);
  return { max: intervals * step, ticks };
});

function barHeight(value: number) {
  if (!axis.value || !value) return '0';
  // 跨量级时为正数保留一条像素线，零值始终留空。
  return `max(1px, ${value / axis.value.max * 100}%)`;
}

function selectDay(day: string) {
  selectedDay.value = day;
  hoveredDay.value = '';
}

function describeDay(point: TrendPoint) {
  const values = series.map(item => item.label + count(point[item.key]));
  if (canBill.value) values.push('已支付收入' + money(point.revenueCents));
  return [point.date + '（UTC）', ...values].join('，');
}

const funnel = computed(() => {
  const source = analytics.value?.funnel;
  if (!source?.registered) return [];
  return [
    { name: '注册', count: source.registered, rate: 100 },
    { name: '创建作品', count: source.createdWork, rate: source.workRate },
    { name: '使用生成', count: source.generated, rate: source.generateRate },
    { name: '公开发布', count: source.published, rate: source.publishRate },
    { name: '完成付费', count: source.paid, rate: source.payRate },
  ];
});

let version = 0;
let analyticsVersion = 0;

async function loadOverview() {
  const current = ++version;
  loading.value = true;
  loadError.value = '';
  try {
    const value = await api.get<Dashboard>('/api/admin/v1/dashboard');
    if (current !== version) return;
    data.value = value;
    updatedAt.value = new Date().toLocaleTimeString('zh-CN');
    selectDay('');
  } catch (failure) {
    if (current === version) loadError.value = formatApiError(failure);
  } finally {
    if (current === version) loading.value = false;
  }
}

async function loadAnalytics() {
  if (!canBill.value) return;
  const current = ++analyticsVersion;
  analyticsLoading.value = true;
  analyticsError.value = '';
  try {
    const value = await api.get<AnalyticsReport>('/api/admin/v1/analytics');
    if (current === analyticsVersion) analytics.value = value;
  } catch (failure) {
    if (current === analyticsVersion) analyticsError.value = formatApiError(failure);
  } finally {
    if (current === analyticsVersion) analyticsLoading.value = false;
  }
}

async function load() {
  await Promise.all([loadOverview(), loadAnalytics()]);
}

function count(value?: number) {
  return value?.toLocaleString('zh-CN') ?? '—';
}

function money(cents?: number) {
  if (cents == null) return '—';
  return `¥${(cents / 100).toLocaleString('zh-CN', { minimumFractionDigits: 2, maximumFractionDigits: 2 })}`;
}

function micros(value: number) {
  return `¥${(value / 1_000_000).toLocaleString('zh-CN', { minimumFractionDigits: 2, maximumFractionDigits: 6 })}`;
}

function date(value: string) {
  return Number.isFinite(Date.parse(value)) ? new Date(value).toLocaleString('zh-CN') : '—';
}

function duration(ms: number, samples?: number) {
  if (!samples) return '无完整时间样本';
  return ms < 1000 ? `${ms.toFixed(1)} ms` : `${(ms / 1000).toFixed(1)} s`;
}

function retention(value: number, ready: boolean, samples: number) {
  if (!ready) return '待观察';
  return samples ? `${value}%` : '无样本';
}

const jobLabels: Record<string, string> = {
  succeeded: '成功', failed: '失败', queued: '排队', running: '执行中', canceled: '已取消',
};

onMounted(load);
watch(() => [
  session.admin?.id, session.admin?.role, session.signedIn,
  session.can('dashboard.view'), canBill.value, canSeeJobs.value, canSeeAudits.value,
], () => {
  version++;
  analyticsVersion++;
  data.value = null;
  analytics.value = null;
  loadError.value = '';
  analyticsError.value = '';
  loading.value = false;
  analyticsLoading.value = false;
  updatedAt.value = '';
  metric.value = 'all';
  if (session.signedIn !== false && session.can('dashboard.view')) void load();
});

onBeforeUnmount(() => {
  version++;
  analyticsVersion++;
});
</script>

<template>
  <div class="console-dashboard">
    <header class="admin-page-head">
      <div class="overview-heading">
        <h2>运营概览</h2>
        <span role="status">
          <template v-if="loading">正在读取概览…</template>
          <template v-else-if="updatedAt">最近刷新 {{ updatedAt }}</template>
        </span>
      </div>
      <div class="admin-head-actions">
        <button class="admin-secondary" :disabled="loading || analyticsLoading" @click="load">
          <AdminIcon name="refresh" :size="17" />刷新数据
        </button>
        <RouterLink v-if="session.can('data.export') && canSeeAudits" to="/system" class="admin-primary">
          <AdminIcon name="download" :size="17" />报表与导出
        </RouterLink>
      </div>
    </header>

    <div v-if="loadError" class="console-error" role="alert">
      <span>概览读取失败：{{ loadError }}<template v-if="data">，当前显示上次读取的数据。</template></span>
      <button :disabled="loading" @click="loadOverview">重新读取概览</button>
    </div>
    <div v-if="loading && !data" class="console-metrics" role="status" aria-label="正在读取概览">
      <div v-for="i in (canBill ? 4 : 3)" :key="i" class="console-metric skeleton" />
    </div>

    <template v-else-if="data">
      <section class="console-metrics" aria-label="平台核心指标">
        <article v-for="item in metrics" :key="item.key" :data-series="item.key">
          <span><AdminIcon :name="item.icon" />{{ item.label }}</span>
          <strong :style="{ '--digits': item.value.length }">{{ item.value }}</strong>
          <small>{{ item.note }}</small>
        </article>
      </section>

      <section class="admin-panel console-trends" aria-labelledby="trend-heading">
        <header class="admin-panel-head">
          <div>
            <h3 id="trend-heading">近 7 日趋势</h3>
            <p v-if="today">UTC 自然日 · 今日 {{ today }} · 日均新增任务 {{ dailyJobs }} 个</p>
          </div>
          <div v-if="trend.length" class="trend-legend" role="group" aria-label="选择图表指标">
            <button :aria-pressed="metric === 'all'" @click="metric = 'all'">全部</button>
            <button
              v-for="item in series" :key="item.key" :data-series="item.key"
              :aria-pressed="metric === item.key" @click="metric = item.key"
            >
              {{ item.label }}
            </button>
          </div>
        </header>

        <div v-if="trend.length" class="trend-body">
          <div v-if="axis" class="console-trend-chart" role="radiogroup" aria-label="选择 UTC 日期，在逐日明细中查看对应数据">
            <span class="trend-axis" aria-hidden="true">
              <span v-for="tick in axis.ticks" :key="tick">{{ tick >= 1e16 ? tick.toExponential() : axisFormatter.format(tick) }}</span>
            </span>
            <span class="trend-grid" aria-hidden="true">
              <i v-for="tick in axis.ticks" :key="tick" />
            </span>
            <span class="trend-days" @pointerleave="hoveredDay = ''">
              <label
                v-for="point in trend" :key="point.date" class="trend-day"
                :class="{ highlighted: point.date === highlightedDay }" :title="describeDay(point)"
                @pointerenter="hoveredDay = point.date"
              >
                <input
                  :id="'trend-day-' + point.date" type="radio" name="overview-day" :aria-label="describeDay(point)"
                  :checked="point.date === (selectedDay || today)" @change="selectDay(point.date)"
                />
                <span class="console-trend-bars" aria-hidden="true">
                  <i
                    v-for="item in visibleSeries" :key="item.key" :data-series="item.key"
                    :style="{ height: barHeight(point[item.key]) }"
                  />
                </span>
                <span class="trend-date">{{ point.date === today ? '今日' : point.date }}</span>
              </label>
            </span>
          </div>
          <p v-else class="console-empty trend-empty" role="status">
            <AdminIcon name="chart" :size="28" />
            {{ metric === 'all' ? '近 7 日暂无新增用户、作品或任务' : '近 7 日暂无' + visibleSeries[0].label }}
          </p>

          <div class="console-table-wrap">
            <table class="admin-table trend-table" aria-label="近 7 日逐日明细，日期按 UTC 统计">
              <thead>
                <tr>
                  <th scope="col">日期</th>
                  <th v-for="item in series" :key="item.key" scope="col" :class="{ emphasized: metric === item.key }">
                    {{ item.label }}
                  </th>
                  <th v-if="canBill" class="revenue-column" scope="col">已支付收入</th>
                </tr>
              </thead>
              <tbody @pointerleave="hoveredDay = ''">
                <tr
                  v-for="point in dailyRows" :key="point.date"
                  :class="{ highlighted: point.date === highlightedDay }" @pointerenter="hoveredDay = point.date"
                >
                  <th scope="row" :aria-current="point.date === today ? 'date' : undefined">
                    <label v-if="axis" :for="'trend-day-' + point.date">{{ point.date }}</label>
                    <template v-else>{{ point.date }}</template>
                  </th>
                  <td v-for="item in series" :key="item.key" :class="{ emphasized: metric === item.key }">
                    {{ count(point[item.key]) }}
                  </td>
                  <td v-if="canBill">{{ money(point.revenueCents) }}</td>
                </tr>
              </tbody>
            </table>
          </div>
        </div>
        <p v-else class="console-empty">暂无趋势数据</p>
      </section>

      <nav v-if="session.can('reviews.read') || canSeeJobs || canBill" class="console-shortcuts" aria-label="运营快捷入口">
        <RouterLink v-if="session.can('reviews.read')" to="/reviews">
          <AdminIcon name="shield" />
          <div><strong>{{ count(data.pendingReviews) }} 个发布审核</strong><span>{{ count(data.openReports) }} 个举报待处理</span></div>
          <AdminIcon name="chevron-right" />
        </RouterLink>
        <RouterLink v-if="canSeeJobs" to="/jobs">
          <AdminIcon name="jobs" />
          <div>
            <strong>{{ count(data.runningJobs) }} 执行中 · {{ count(data.queuedJobs) }} 排队</strong>
            <span>共 {{ count(data.jobs) }} 个任务，{{ count(data.canceledJobs) }} 个已取消</span>
          </div>
          <AdminIcon name="chevron-right" />
        </RouterLink>
        <RouterLink v-if="canBill" to="/billing">
          <AdminIcon name="billing" />
          <div><strong>计费、订单与发票</strong><span>已结算消耗 {{ count(data.pointsSpent) }} 积分</span></div>
          <AdminIcon name="chevron-right" />
        </RouterLink>
      </nav>

      <div v-if="canSeeJobs || canSeeAudits" class="console-dashboard-lists">
        <section v-if="canSeeJobs" class="admin-panel">
          <div class="admin-panel-head">
            <h3>最近任务</h3>
            <RouterLink to="/jobs" class="admin-text-btn">全部任务 <AdminIcon name="chevron-right" :size="16" /></RouterLink>
          </div>
          <div v-if="data.recentJobs?.length" class="console-table-wrap">
            <table class="admin-table recent-jobs" aria-label="最近任务">
              <thead><tr><th>任务</th><th>能力</th><th>状态</th><th>积分</th></tr></thead>
              <tbody>
                <tr v-for="job in data.recentJobs" :key="job.id">
                  <td><code>{{ job.id }}</code><small>{{ date(job.createdAt) }}</small></td>
                  <td>{{ job.capability }}</td>
                  <td><span class="admin-status" :class="job.status">{{ jobLabels[job.status] || job.status }}</span></td>
                  <td>{{ count(job.cost) }}</td>
                </tr>
              </tbody>
            </table>
          </div>
          <p v-else class="console-empty">暂无任务</p>
        </section>

        <section v-if="canSeeAudits" class="admin-panel">
          <div class="admin-panel-head">
            <h3>最近审计</h3>
            <RouterLink to="/system" class="admin-text-btn">查看审计 <AdminIcon name="chevron-right" :size="16" /></RouterLink>
          </div>
          <div v-if="data.recentAudits?.length" class="console-audits">
            <article v-for="audit in data.recentAudits" :key="audit.id">
              <strong>{{ audit.summary }}</strong>
              <span>{{ audit.actorName || audit.actorType }} · {{ audit.action }}</span>
              <small>{{ date(audit.createdAt) }}</small>
            </article>
          </div>
          <p v-else class="console-empty">暂无审计记录</p>
        </section>
      </div>
    </template>

    <section v-if="canBill" class="console-analytics" aria-labelledby="analytics-heading">
      <header class="admin-page-head">
        <div class="overview-heading">
          <h2 id="analytics-heading">转化、留存与成本</h2>
          <span role="status">
            <template v-if="analyticsLoading">分析数据加载中…</template>
            <template v-else-if="analytics">更新时间 {{ date(analytics.generatedAt) }}</template>
          </span>
        </div>
        <button class="admin-secondary" :disabled="analyticsLoading" @click="loadAnalytics">
          <AdminIcon name="refresh" :size="17" />刷新分析
        </button>
      </header>
      <div v-if="analyticsError" class="console-error" role="alert">
        <span>分析读取失败：{{ analyticsError }}<template v-if="analytics">，当前显示上次读取的数据。</template></span>
        <button :disabled="analyticsLoading" @click="loadAnalytics">重试分析</button>
      </div>

      <template v-if="analytics">
        <div class="console-dashboard-lists">
          <article class="admin-panel console-analytic-card">
            <h3>用户转化</h3>
            <p class="console-help">各项转化率均以全部有效注册用户为基数。</p>
            <dl class="overview-totals">
              <div><dt>近 7 日活跃用户</dt><dd>{{ count(analytics.activeUsers7d) }}</dd></div>
              <div><dt>近 7 日事件数</dt><dd>{{ count(analytics.eventCount7d) }}</dd></div>
            </dl>
            <div v-if="funnel.length" class="conversion-list">
              <div v-for="step in funnel" :key="step.name" class="console-funnel">
                <span>{{ step.name }}</span>
                <span>{{ count(step.count) }} 人</span>
                <strong>{{ step.rate }}%</strong>
                <progress :value="step.rate" max="100" :aria-label="step.name + '转化率'" />
              </div>
            </div>
            <p v-else class="console-empty">暂无注册用户，尚无转化数据</p>
          </article>

          <article class="admin-panel console-analytic-card">
            <h3>注册批次留存</h3>
            <p class="console-help">按 UTC 注册日列出近 14 个批次。观察日结束后按已记录事件统计，缺失的历史事件无法补算。</p>
            <div v-if="analytics.cohorts?.length" class="console-table-wrap">
              <table class="admin-table retention-table" aria-label="注册批次留存">
                <thead><tr><th>注册日（UTC）</th><th>新增</th><th>次日</th><th>第 7 日</th></tr></thead>
                <tbody>
                  <tr v-for="cohort in analytics.cohorts" :key="cohort.date">
                    <td>{{ cohort.date }}</td>
                    <td>{{ count(cohort.newUsers) }}</td>
                    <td :class="{ muted: !cohort.d1Ready || !cohort.newUsers }">
                      {{ retention(cohort.retentionD1, cohort.d1Ready, cohort.newUsers) }}
                    </td>
                    <td :class="{ muted: !cohort.d7Ready || !cohort.newUsers }">
                      {{ retention(cohort.retentionD7, cohort.d7Ready, cohort.newUsers) }}
                    </td>
                  </tr>
                </tbody>
              </table>
            </div>
            <p v-else class="console-empty">暂无注册批次数据</p>
          </article>
        </div>

        <article class="admin-panel console-costs">
          <div class="admin-panel-head">
            <div>
              <h3>能力成本与预计毛利</h3>
              <p>已记录成本可能包含配置估算，实际费用以供应商账单为准。</p>
            </div>
          </div>
          <dl class="overview-totals">
            <div><dt>当前已支付收入</dt><dd>{{ money(analytics.revenueCents) }}</dd></div>
            <div><dt>已记录上游成本</dt><dd>{{ micros(analytics.totalCostMicros) }}</dd></div>
            <div :class="{ negative: analytics.grossMarginCents < 0 }">
              <dt>预计毛利</dt>
              <dd>{{ money(analytics.grossMarginCents) }} <small>毛利率 {{ analytics.grossMarginRate }}%</small></dd>
            </div>
          </dl>
          <div v-if="analytics.costs?.length" class="console-table-wrap">
            <table class="admin-table cost-table" aria-label="按能力统计成本与耗时">
              <thead>
                <tr>
                  <th>能力</th><th>任务</th><th>失败</th><th>已结算积分</th>
                  <th>上游成本</th><th>完整时间样本</th><th>平均耗时</th>
                </tr>
              </thead>
              <tbody>
                <tr v-for="cost in analytics.costs" :key="cost.capability">
                  <td>{{ cost.capability }}</td>
                  <td data-label="任务">{{ count(cost.jobs) }}</td>
                  <td data-label="失败" :class="{ negative: cost.failedJobs > 0 }">{{ count(cost.failedJobs) }}</td>
                  <td data-label="已结算积分">{{ count(cost.pointsCost) }}</td>
                  <td data-label="上游成本">{{ micros(cost.costMicros) }}</td>
                  <td data-label="完整时间样本">{{ count(cost.durationSamples) }}</td>
                  <td data-label="平均耗时">{{ duration(cost.averageMillis, cost.durationSamples) }}</td>
                </tr>
              </tbody>
            </table>
          </div>
          <p v-else class="console-empty">暂无能力成本记录</p>
          <p v-if="analytics.durationSamples" class="console-help">
            共 {{ count(analytics.durationSamples) }} 个完整终态时间样本，平均耗时 {{ duration(analytics.averageJobMillis, analytics.durationSamples) }}，其中 {{ count(analytics.slowJobs) }} 个任务超过 60 秒。
          </p>
          <p v-else class="console-help">无完整时间样本，暂无法统计平均耗时和慢任务数。</p>
        </article>
      </template>
    </section>
  </div>
</template>

<style scoped src="./dashboard/overview.css"></style>
