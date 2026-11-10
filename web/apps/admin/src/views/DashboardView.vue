<script setup lang="ts">
import { computed, onMounted, ref } from "vue";
import { useRouter } from "vue-router";
import { formatApiError } from "@starpage/api-client";

import AdminIcon from "../components/AdminIcon.vue";
import { api } from "../lib/api";
import { useAdminSession } from "../stores/session";
import { useToast } from "../stores/toast";
import type { AnalyticsReport, Dashboard } from "../types";

const router = useRouter();
const toast = useToast();
const session = useAdminSession();
const data = ref<Dashboard | null>(null);
const loading = ref(true);
const analytics = ref<AnalyticsReport | null>(null);
const analyticsLoading = ref(false);
const analyticsError = ref("");

const trendMax = computed(() => {
  if (!data.value?.trend.length) return 1;
  return Math.max(...data.value.trend.map((point) => Math.max(point.users, point.works, point.jobs)), 1);
});
const revenueMax = computed(() => {
  if (!data.value?.trend.length) return 1;
  return Math.max(...data.value.trend.map((point) => point.revenueCents), 1);
});
const dateLabel = computed(() =>
  new Intl.DateTimeFormat("zh-CN", { year: "numeric", month: "long", day: "numeric", weekday: "long" }).format(new Date()),
);
const successRate = computed(() => {
  if (!data.value?.jobs) return 100;
  return Math.round(((data.value.jobs - data.value.failedJobs) / data.value.jobs) * 100);
});

async function load() {
  loading.value = true;
  try {
    data.value = await api.get<Dashboard>("/api/admin/v1/dashboard");
    if (session.can("billing.read")) {
      analyticsLoading.value = true;
      analyticsError.value = "";
      try {
        analytics.value = await api.get<AnalyticsReport>("/api/admin/v1/analytics");
      } catch (error) {
        analytics.value = null;
        analyticsError.value = formatApiError(error);
      } finally {
        analyticsLoading.value = false;
      }
    }
  } catch (error) {
    toast.error(formatApiError(error));
  } finally {
    loading.value = false;
  }
}

function money(cents: number) {
  return `¥${(cents / 100).toLocaleString("zh-CN", { maximumFractionDigits: 0 })}`;
}

function shortDate(value: string) {
  return new Intl.DateTimeFormat("zh-CN", { month: "short", day: "numeric", hour: "2-digit", minute: "2-digit" }).format(new Date(value));
}

function jobLabel(status: string) {
  return { succeeded: "成功", failed: "失败", running: "执行中", queued: "排队", canceled: "取消" }[status] || status;
}

function duration(ms: number) {
  if (ms < 1000) return `${Math.round(ms)} ms`;
  return `${(ms / 1000).toFixed(1)} s`;
}

function moneyMicros(value: number) {
  return `¥${(value / 1_000_000).toFixed(2)}`;
}

onMounted(load);
</script>

<template>
  <div class="dashboard-view">
    <div class="admin-page-head">
      <div><p class="admin-eyebrow">OPERATIONS OVERVIEW</p><h2>今天，平台运行状态如何？</h2><p>{{ dateLabel }} · 所有数据来自实时业务库与任务队列。</p></div>
      <div class="admin-head-actions"><button class="admin-secondary" @click="load"><AdminIcon name="refresh" :size="15" /> 刷新数据</button><button class="admin-primary" @click="router.push('/system')"><AdminIcon name="download" :size="15" /> 导出报表</button></div>
    </div>

    <div v-if="loading" class="admin-metric-grid"><div v-for="i in 4" :key="i" class="admin-metric skeleton-card"><div class="skeleton" /></div></div>
    <template v-else-if="data">
      <section class="admin-metric-grid">
        <article class="admin-metric">
          <div class="metric-top"><span class="metric-icon users"><AdminIcon name="users" :size="20" /></span><span class="metric-trend up">+{{ data.newUsers }} 近 7 天</span></div>
          <strong>{{ data.users.toLocaleString() }}</strong><span>平台用户</span>
          <div class="metric-mini-chart"><i v-for="(point, index) in data.trend" :key="index" :style="{ height: `${Math.max(8, (point.users / trendMax) * 100)}%` }" /></div>
        </article>
        <article class="admin-metric">
          <div class="metric-top"><span class="metric-icon works"><AdminIcon name="book" :size="20" /></span><span class="metric-trend">{{ data.publishedWorks }} 已发布</span></div>
          <strong>{{ data.works.toLocaleString() }}</strong><span>作品总数</span>
          <div class="metric-progress"><i :style="{ width: `${data.works ? (data.publishedWorks / data.works) * 100 : 0}%` }" /></div>
        </article>
        <article class="admin-metric">
          <div class="metric-top"><span class="metric-icon revenue"><AdminIcon name="billing" :size="20" /></span><span class="metric-trend up">{{ data.orders }} 笔订单</span></div>
          <strong>{{ money(data.revenueCents) }}</strong><span>累计收入</span>
          <div class="metric-mini-chart revenue"><i v-for="(point, index) in data.trend" :key="index" :style="{ height: `${Math.max(8, (point.revenueCents / revenueMax) * 100)}%` }" /></div>
        </article>
        <article class="admin-metric">
          <div class="metric-top"><span class="metric-icon jobs"><AdminIcon name="ai" :size="20" /></span><span class="metric-trend" :class="{ down: data.failedJobs }">{{ successRate }}% 成功率</span></div>
          <strong>{{ data.jobs.toLocaleString() }}</strong><span>生成任务</span>
          <div class="metric-sub"><span>{{ data.failedJobs }} 失败</span><span>{{ data.pointsSpent }} 积分消耗</span></div>
        </article>
      </section>

      <div class="dashboard-main-grid">
        <section class="admin-panel trend-panel">
          <div class="admin-panel-head"><div><p class="admin-eyebrow">LAST 7 DAYS</p><h3>业务趋势</h3></div><div class="chart-legend"><span class="users"><i /> 用户</span><span class="works"><i /> 作品</span><span class="jobs"><i /> 任务</span></div></div>
          <div class="trend-chart">
            <div class="trend-y-axis"><span>{{ trendMax }}</span><span>{{ Math.round(trendMax / 2) }}</span><span>0</span></div>
            <div class="trend-bars">
              <div v-for="point in data.trend" :key="point.date" class="trend-column">
                <div class="trend-stacked">
                  <i class="bar-users" :style="{ height: `${(point.users / trendMax) * 100}%` }" />
                  <i class="bar-works" :style="{ height: `${(point.works / trendMax) * 100}%` }" />
                  <i class="bar-jobs" :style="{ height: `${(point.jobs / trendMax) * 100}%` }" />
                </div>
                <span>{{ point.date }}</span>
              </div>
            </div>
          </div>
          <div class="trend-summary"><span>7 日新增 {{ data.newUsers }} 位用户</span><span>日均生成 {{ Math.round(data.jobs / 7) }} 个任务</span><span>待处理审核 {{ data.pendingReviews }}</span></div>
        </section>

        <section v-if="session.can('billing.read') && (analytics || analyticsError)" class="analytics-grid">
          <article class="admin-panel analytics-panel">
            <div class="admin-panel-head"><div><p class="admin-eyebrow">CONVERSION FUNNEL</p><h3>用户转化漏斗</h3><p>从注册到付费的创作者路径，按去重账号统计。</p></div></div>
            <div v-if="analyticsError" class="admin-empty compact"><AdminIcon name="lock" :size="22" /><strong>无分析权限</strong><p>{{ analyticsError }}</p></div>
            <template v-else-if="analytics">
              <div class="funnel-row"><span>注册用户</span><div class="funnel-track"><i :style="{ width: '100%' }" /></div><strong>{{ analytics.funnel.registered }}</strong></div>
              <div class="funnel-row"><span>创建作品</span><div class="funnel-track"><i :style="{ width: `${analytics.funnel.workRate}%` }" /></div><strong>{{ analytics.funnel.createdWork }} · {{ analytics.funnel.workRate }}%</strong></div>
              <div class="funnel-row"><span>使用生成</span><div class="funnel-track"><i :style="{ width: `${analytics.funnel.generateRate}%` }" /></div><strong>{{ analytics.funnel.generated }} · {{ analytics.funnel.generateRate }}%</strong></div>
              <div class="funnel-row"><span>发布作品</span><div class="funnel-track"><i :style="{ width: `${analytics.funnel.publishRate}%` }" /></div><strong>{{ analytics.funnel.published }} · {{ analytics.funnel.publishRate }}%</strong></div>
              <div class="funnel-row"><span>完成付费</span><div class="funnel-track"><i :style="{ width: `${analytics.funnel.payRate}%` }" /></div><strong>{{ analytics.funnel.paid }} · {{ analytics.funnel.payRate }}%</strong></div>
            </template>
          </article>
          <article class="admin-panel analytics-panel">
<div class="admin-panel-head"><div><p class="admin-eyebrow">RETENTION</p><h3>7 日留存</h3><p>基于登录、创作、生成、发布、付费与互动事件，按注册日聚合。</p></div><span v-if="analytics" class="admin-security-note">{{ analytics.activeUsers7d }} 位活跃用户 · {{ analytics.eventCount7d }} 个事件</span></div>
            <div v-if="analytics" class="retention-table">
              <div class="retention-head"><span>注册日</span><span>新增</span><span>次日</span><span>7 日</span></div>
              <div v-for="cohort in analytics.cohorts" :key="cohort.date" class="retention-row"><span>{{ cohort.date }}</span><strong>{{ cohort.newUsers }}</strong><strong>{{ cohort.retentionD1 }}%</strong><strong>{{ cohort.retentionD7 }}%</strong></div>
            </div>
          </article>
          <article class="admin-panel analytics-panel analytics-cost-panel">
            <div class="admin-panel-head"><div><p class="admin-eyebrow">MODEL COST</p><h3>能力成本与毛利</h3><p>上游成本按模型配置计算；毛利以已支付订单收入扣除任务上游成本。</p></div><span v-if="analytics" class="admin-security-note">平均 {{ duration(analytics.averageJobMillis) }}</span></div>
            <div v-if="analytics" class="cost-summary-grid"><div><span>已支付收入</span><strong>{{ money(analytics.revenueCents) }}</strong></div><div><span>任务上游成本</span><strong>{{ moneyMicros(analytics.totalCostMicros) }}</strong></div><div :class="{ positive: analytics.grossMarginCents >= 0, negative: analytics.grossMarginCents < 0 }"><span>预计毛利 · {{ analytics.grossMarginRate }}%</span><strong>{{ money(analytics.grossMarginCents) }}</strong></div></div>
            <div v-if="analytics" class="admin-table-wrap"><table class="admin-table"><thead><tr><th>能力</th><th>任务</th><th>失败</th><th>积分成本</th><th>上游成本</th><th>平均耗时</th></tr></thead><tbody><tr v-for="cost in analytics.costs" :key="cost.capability"><td><code>{{ cost.capability }}</code></td><td>{{ cost.jobs }}</td><td>{{ cost.failedJobs }}</td><td>{{ cost.pointsCost }}</td><td>{{ moneyMicros(cost.costMicros) }}</td><td>{{ duration(cost.averageMillis) }}</td></tr></tbody></table></div>
          </article>
        </section>

        <section class="admin-panel attention-panel">
          <div class="admin-panel-head"><div><p class="admin-eyebrow">NEEDS ATTENTION</p><h3>待处理事项</h3></div><span class="attention-count">{{ data.pendingReviews + data.openReports }}</span></div>
          <div class="attention-list">
            <button @click="router.push('/reviews')"><span class="attention-icon rose"><AdminIcon name="shield" :size="17" /></span><div><strong>{{ data.pendingReviews }} 个发布审核</strong><small>作品已提交，等待人工复核</small></div><AdminIcon name="chevron-right" :size="15" /></button>
            <button @click="router.push('/reviews')"><span class="attention-icon amber"><AdminIcon name="flag" :size="17" /></span><div><strong>{{ data.openReports }} 个举报待处理</strong><small>社区内容与用户反馈</small></div><AdminIcon name="chevron-right" :size="15" /></button>
            <button @click="router.push('/jobs')"><span class="attention-icon blue"><AdminIcon name="jobs" :size="17" /></span><div><strong>{{ data.failedJobs }} 个生成任务失败</strong><small>任务会自动退回积分，可选择重试</small></div><AdminIcon name="chevron-right" :size="15" /></button>
            <button @click="router.push('/billing')"><span class="attention-icon green"><AdminIcon name="billing" :size="17" /></span><div><strong>订单与发票对账</strong><small>检查支付、退款与开票状态</small></div><AdminIcon name="chevron-right" :size="15" /></button>
          </div>
          <div class="attestation-note"><AdminIcon name="shield" :size="16" /><span>所有危险操作需要二次确认，并写入审计日志。</span></div>
        </section>
      </div>

      <div class="dashboard-lower-grid">
        <section class="admin-panel">
          <div class="admin-panel-head"><div><p class="admin-eyebrow">GENERATION JOBS</p><h3>最近任务</h3></div><button class="admin-text-btn" @click="router.push('/jobs')">全部任务 <AdminIcon name="chevron-right" :size="13" /></button></div>
          <div class="admin-table-wrap"><table class="admin-table"><thead><tr><th>任务</th><th>能力</th><th>状态</th><th>积分</th><th>时间</th></tr></thead><tbody><tr v-for="job in data.recentJobs" :key="job.id"><td><code>{{ job.id.slice(0, 12) }}</code></td><td>{{ job.capability }}</td><td><span class="admin-status" :class="job.status">{{ jobLabel(job.status) }}</span></td><td>{{ job.cost }}</td><td>{{ shortDate(job.createdAt) }}</td></tr></tbody></table></div>
        </section>
        <section class="admin-panel">
          <div class="admin-panel-head"><div><p class="admin-eyebrow">AUDIT TRAIL</p><h3>审计动态</h3></div><button class="admin-text-btn" @click="router.push('/system')">完整日志 <AdminIcon name="chevron-right" :size="13" /></button></div>
          <div class="audit-timeline"><div v-for="audit in data.recentAudits.slice(0, 5)" :key="audit.id"><span class="audit-dot" /><div><strong>{{ audit.summary }}</strong><small>{{ audit.actorName }} · {{ shortDate(audit.createdAt) }} · {{ audit.ip }}</small></div></div></div>
        </section>
      </div>
    </template>
  </div>
</template>
