<script setup lang="ts">
import { computed, onMounted, ref } from "vue";
import { useRouter } from "vue-router";
import { formatApiError } from "@starpage/api-client";

import OrgIcon from "../components/OrgIcon.vue";
import { api } from "../lib/api";
import { useOrgSession } from "../stores/session";
import { useOrgToast } from "../stores/toast";
import type { OrgDashboard } from "../types";

const router = useRouter();
const toast = useOrgToast();
const session = useOrgSession();
const data = ref<OrgDashboard | null>(null);
const loading = ref(true);

const quotaPercent = computed(() => {
  if (!data.value?.pointsQuota) return 0;
  return Math.round((data.value.pointsUsed / data.value.pointsQuota) * 100);
});
const dateLabel = computed(() => new Intl.DateTimeFormat("zh-CN", { year: "numeric", month: "long", day: "numeric", weekday: "long" }).format(new Date()));

async function load() {
  loading.value = true;
  try {
    data.value = await api.get<OrgDashboard>("/api/org/v1/dashboard");
  } catch (error) {
    toast.error(formatApiError(error));
  } finally {
    loading.value = false;
  }
}

function date(value: string) {
  return new Intl.DateTimeFormat("zh-CN", { month: "short", day: "numeric", hour: "2-digit", minute: "2-digit" }).format(new Date(value));
}

async function exportLearning() {
  try {
    const token = localStorage.getItem("starpage.orgAdmin.accessToken") || "";
    const base = (import.meta.env.VITE_API_BASE_URL as string | undefined) ?? "";
    const response = await fetch(`${base}/api/org/v1/learning/export`, {
      headers: { Authorization: `Bearer ${token}` },
    });
    if (!response.ok) {
      toast.error("学情导出失败，请检查权限");
      return;
    }
    const blob = await response.blob();
    const url = URL.createObjectURL(blob);
    const anchor = document.createElement("a");
    anchor.href = url;
    anchor.download = "机构学情.csv";
    anchor.click();
    URL.revokeObjectURL(url);
    toast.success("学情 CSV 已下载");
  } catch {
    toast.error("学情导出失败，请稍后重试");
  }
}

onMounted(load);
</script>

<template>
  <div class="org-dashboard">
    <div class="org-page-head"><div><p class="org-eyebrow">SCHOOL OVERVIEW</p><h2>{{ data?.organization.name || "机构概览" }}</h2><p>{{ dateLabel }} · {{ session.admin?.role === 'teacher' ? '数据限定为你负责班级的学生与作品。' : '所有数据限定在当前学校租户内。' }}</p></div><div class="org-head-actions"><button v-if="session.can('audit.read')" class="org-secondary" @click="exportLearning"><OrgIcon name="download" :size="15" /> 导出学情</button><button class="org-secondary" @click="load"><OrgIcon name="refresh" :size="15" /> 刷新</button><button v-if="session.can('members.write')" class="org-primary" @click="router.push('/members')"><OrgIcon name="plus" :size="15" /> 添加成员</button></div></div>
    <div v-if="loading" class="org-metric-grid"><div v-for="i in 4" :key="i" class="org-panel"><div class="skeleton org-skeleton-block" /></div></div>
    <template v-else-if="data">
      <section class="org-metric-grid">
        <article class="org-metric"><span class="org-metric-icon green"><OrgIcon name="users" :size="20" /></span><strong>{{ data.studentCount }}</strong><span>学生</span><small>{{ data.teacherCount }} 位教师 · {{ data.classCount }} 个班级 · 今日活跃 {{ data.activeToday }}</small></article>
        <article class="org-metric"><span class="org-metric-icon amber"><OrgIcon name="courses" :size="20" /></span><strong>{{ data.courseCount }}</strong><span>校本课程</span><small>{{ data.classCount }} 个班级正在使用</small></article>
        <article class="org-metric"><span class="org-metric-icon blue"><OrgIcon name="works" :size="20" /></span><strong>{{ data.workCount }}</strong><span>学生作品</span><small>{{ data.published }} 个已在校内展示</small></article>
        <article class="org-metric"><span class="org-metric-icon rose"><OrgIcon name="quota" :size="20" /></span><strong>{{ data.pointsUsed.toLocaleString() }}</strong><span>已用积分</span><small>7 日活跃 {{ data.activeWeek }} · 30 日活跃 {{ data.activeMonth }}</small></article>
      </section>
      <div class="org-dashboard-grid">
        <section class="org-panel org-quota-panel"><div class="org-panel-head"><div><p class="org-eyebrow">ANNUAL QUOTA</p><h3>年度创作配额</h3></div><button class="org-text-btn" @click="router.push('/quota')">分配管理 <OrgIcon name="chevron-right" :size="13" /></button></div><div class="org-quota-hero"><div class="org-quota-ring" :style="{ '--percent': `${quotaPercent * 3.6}deg` }"><div><strong>{{ quotaPercent }}%</strong><span>已使用</span></div></div><div><p><strong>{{ (data.pointsQuota - data.pointsUsed).toLocaleString() }}</strong> 积分可用</p><span>优先保障课程与作业任务，教师可按班级申请追加。</span><div class="org-quota-legend"><span><i /> 已使用 {{ data.pointsUsed.toLocaleString() }}</span><span><i /> 剩余 {{ (data.pointsQuota - data.pointsUsed).toLocaleString() }}</span></div></div></div><div class="org-quota-tip"><OrgIcon name="shield" :size="16" /><span>配额只在本机构内流转，不与其他租户共享。</span></div></section>
        <section class="org-panel"><div class="org-panel-head"><div><p class="org-eyebrow">RECENT WORKS</p><h3>最近的学生作品</h3></div><button class="org-text-btn" @click="router.push('/works')">全部作品 <OrgIcon name="chevron-right" :size="13" /></button></div><div class="org-recent-works"><article v-for="work in data.recentWorks.slice(0, 4)" :key="work.id"><div :style="{ backgroundImage: `url(${work.coverUrl})` }" /><div><strong>{{ work.title }}</strong><small>{{ work.ownerName }} · {{ work.pageCount }} 页</small></div><span class="org-status" :class="work.status">{{ work.status === "published" ? "已展示" : work.status === "draft" ? "草稿" : "审核中" }}</span></article><div v-if="!data.recentWorks.length" class="org-empty-small">学生开始创作后，作品会出现在这里。</div></div></section>
      </div>
      <div class="org-dashboard-lower">
        <section class="org-panel"><div class="org-panel-head"><div><p class="org-eyebrow">CLASS ACTIVITY</p><h3>班级创作动态</h3></div><button class="org-text-btn" @click="router.push('/courses')">班级管理 <OrgIcon name="chevron-right" :size="13" /></button></div><div class="org-class-list"><div v-for="item in data.classActivity" :key="item.classId"><span class="org-class-icon"><OrgIcon name="users" :size="17" /></span><div><strong>{{ item.name }}</strong><small>7 日活跃 {{ item.activeDays }} 人 · {{ item.workCount }} 个作品 · 作业提交 {{ item.submittedAssignments }} · 已点评 {{ item.reviewedAssignments }} · 课程完成 {{ item.completedLessons }}/{{ item.totalLessons }} · 最后活动 {{ date(item.lastActive) }}</small><span class="org-class-bar"><i :style="{ width: `${Math.min(100, item.workCount * 12)}%` }" /></span></div><span>{{ item.totalLessons ? Math.round((item.completedLessons / item.totalLessons) * 100) : 0 }}%</span><button @click="router.push('/courses')"><OrgIcon name="chevron-right" :size="14" /></button></div><div v-if="!data.classActivity.length" class="org-empty-small">还没有班级，去课程与班级中创建第一个班级。</div></div></section>
        <section class="org-panel org-todo-panel"><div class="org-panel-head"><div><p class="org-eyebrow">QUICK START</p><h3>接下来可以做什么</h3></div></div><button @click="router.push('/members')"><span><OrgIcon name="upload" :size="17" /></span><div><strong>批量导入学生</strong><small>用账号导入开始新的学期</small></div><OrgIcon name="chevron-right" :size="14" /></button><button @click="router.push('/courses')"><span><OrgIcon name="calendar" :size="17" /></span><div><strong>创建班级与作业</strong><small>把课程分配给学生</small></div><OrgIcon name="chevron-right" :size="14" /></button><button @click="router.push('/works')"><span><OrgIcon name="works" :size="17" /></span><div><strong>查看校内作品</strong><small>发现值得展示的学生创作</small></div><OrgIcon name="chevron-right" :size="14" /></button></section>
      </div>
    </template>
  </div>
</template>
