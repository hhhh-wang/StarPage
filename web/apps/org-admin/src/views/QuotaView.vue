<script setup lang="ts">
import { computed, onMounted, ref } from "vue";
import { formatApiError } from "@starpage/api-client";

import OrgIcon from "../components/OrgIcon.vue";
import OrgModal from "../components/OrgModal.vue";
import { api } from "../lib/api";
import { useOrgSession } from "../stores/session";
import { useOrgToast } from "../stores/toast";
import type { QuotaData } from "../types";

const toast = useOrgToast();
const session = useOrgSession();
const data = ref<QuotaData | null>(null);
const loading = ref(true);
const role = ref("all");
const query = ref("");
const filtered = computed(() => (data.value?.allocations ?? []).filter((item) => (role.value === "all" || item.role === role.value) && (!query.value || item.name.toLowerCase().includes(query.value.toLowerCase()))));
const usedPercent = computed(() => data.value?.quotaPoints ? Math.round((data.value.usedPoints / data.value.quotaPoints) * 100) : 0);
const totalAllocated = computed(() => (data.value?.allocations ?? []).reduce((sum, item) => sum + item.balance, 0));
const allocateOpen = ref(false);
const allocateTarget = ref<QuotaData["allocations"][number] | null>(null);
const allocatePoints = ref(100);
const allocateReason = ref("");
const allocating = ref(false);
const isTeacherScope = computed(() => session.admin?.role === "teacher" || data.value?.scope === "teacher");

async function load() {
  loading.value = true;
  try {
    data.value = await api.get<QuotaData>("/api/org/v1/quota");
  } catch (error) {
    toast.error(formatApiError(error));
  } finally {
    loading.value = false;
  }
}

function openAllocate(item: QuotaData["allocations"][number]) {
  allocateTarget.value = item;
  allocatePoints.value = 100;
  allocateReason.value = "";
  allocateOpen.value = true;
}

async function allocate() {
  if (!allocateTarget.value) return;
  if (allocatePoints.value <= 0 || !allocateReason.value.trim()) {
    toast.error("请填写分配积分和原因");
    return;
  }
  allocating.value = true;
  try {
    data.value = await api.post<QuotaData>("/api/org/v1/quota/allocate", {
      userId: allocateTarget.value.userId,
      points: allocatePoints.value,
      reason: allocateReason.value.trim(),
    });
    toast.success(`已向 ${allocateTarget.value.name} 分配 ${allocatePoints.value} 积分`);
    allocateOpen.value = false;
  } catch (error) {
    toast.error(formatApiError(error));
  } finally {
    allocating.value = false;
  }
}

onMounted(load);
</script>

<template>
  <div class="org-quota-view">
    <div class="org-page-head"><div><p class="org-eyebrow">POINTS & ALLOCATION</p><h2>{{ isTeacherScope ? '班级积分' : '积分与配额' }}</h2><p>{{ isTeacherScope ? '把自己的课堂积分分配给负责班级的学生，发放会写入双方积分账本。' : '查看学校年度积分池、成员余额和实际消耗。配额只在当前机构内流转。' }}</p></div><div class="org-head-actions"><button class="org-secondary" @click="load"><OrgIcon name="refresh" :size="15" /> 刷新</button></div></div>
    <div v-if="loading" class="org-panel"><div class="skeleton org-skeleton-block" /></div>
    <template v-else-if="data">
      <section class="org-quota-summary"><div class="org-quota-main"><p class="org-eyebrow">{{ isTeacherScope ? 'TEACHER CLASSROOM POINTS' : 'ANNUAL POINT POOL' }}</p><div class="org-quota-big"><strong>{{ data.remaining.toLocaleString() }}</strong><span>可用积分</span></div><div class="org-quota-line"><i :style="{ width: `${usedPercent}%` }" /></div><div class="org-quota-legend wide"><span>{{ isTeacherScope ? '来自教师个人积分账户' : `已使用 ${data.usedPoints.toLocaleString()}（${usedPercent}%）` }}</span><span>{{ isTeacherScope ? '分配给班级学生' : `年度总额 ${data.quotaPoints.toLocaleString()}` }}</span></div></div><div class="org-quota-split"><div><span>成员账户余额合计</span><strong>{{ totalAllocated.toLocaleString() }}</strong><small>未使用部分随账户保留</small></div><div><span>负责人</span><strong>{{ isTeacherScope ? '任课教师' : '机构管理员' }}</strong><small>{{ isTeacherScope ? '不能动用学校年度池' : '大额调整需平台审核' }}</small></div></div><div class="org-quota-note"><OrgIcon name="shield" :size="18" /><div><strong>{{ isTeacherScope ? '课堂积分边界' : '配额安全' }}</strong><p>{{ isTeacherScope ? '教师只能向自己负责班级的学生发放个人积分，不能超额、跨班或动用学校配额。' : '机构无法通过 URL 切换租户。积分调整会写入机构审计，并由平台管理端保留完整记录。' }}</p></div></div></section>
      <div class="org-metric-grid compact"><article class="org-metric"><span class="org-metric-icon green"><OrgIcon name="users" :size="19" /></span><strong>{{ data.allocations.length }}</strong><span>已分配成员</span></article><article class="org-metric"><span class="org-metric-icon amber"><OrgIcon name="quota" :size="19" /></span><strong>{{ totalAllocated.toLocaleString() }}</strong><span>账户余额</span></article><article class="org-metric"><span class="org-metric-icon blue"><OrgIcon name="chart" :size="19" /></span><strong>{{ data.allocations.reduce((sum, item) => sum + item.lifetime, 0).toLocaleString() }}</strong><span>历史消耗</span></article><article class="org-metric"><span class="org-metric-icon rose"><OrgIcon name="clock" :size="19" /></span><strong>2026</strong><span>配额年度</span></article></div>
      <section class="org-panel"><div class="org-panel-head"><div><p class="org-eyebrow">MEMBER BALANCES</p><h3>成员积分余额</h3></div><div class="org-mini-filters"><label class="org-search small"><OrgIcon name="search" :size="14" /><input v-model="query" placeholder="搜索成员" /></label><select v-model="role" class="org-select-inline"><option value="all">全部角色</option><option value="teacher">教师</option><option value="student">学生</option></select></div></div><div class="org-table-wrap"><table class="org-table"><thead><tr><th>成员</th><th>角色</th><th>当前余额</th><th>历史消耗</th><th>使用占比</th><th>操作</th></tr></thead><tbody><tr v-for="item in filtered" :key="item.userId"><td><div class="org-member-cell"><span class="org-avatar small">{{ item.name.slice(0, 1) }}</span><strong>{{ item.name }}</strong></div></td><td><span class="org-role" :class="item.role">{{ item.role === "teacher" ? "教师" : "学生" }}</span></td><td>{{ item.balance.toLocaleString() }}</td><td>{{ item.lifetime.toLocaleString() }}</td><td><div class="org-submission"><span><i :style="{ width: `${Math.min(100, data.quotaPoints ? (item.lifetime / data.quotaPoints) * 100 : 0)}%` }" /></span></div></td><td><button class="org-text-btn" @click="openAllocate(item)">分配积分</button></td></tr></tbody></table></div></section>

      <OrgModal :open="allocateOpen" :title="isTeacherScope ? '发放课堂积分' : '分配机构积分'" subtitle="ALLOCATE POINTS" width="520px" @close="allocateOpen = false">
        <div v-if="allocateTarget" class="org-allocate-target"><span class="org-avatar">{{ allocateTarget.name.slice(0, 1) }}</span><div><strong>{{ allocateTarget.name }}</strong><small>当前余额 {{ allocateTarget.balance.toLocaleString() }} 积分</small></div></div>
        <div class="org-form-grid"><label class="org-field full"><span>分配积分</span><input v-model.number="allocatePoints" type="number" min="1" :max="data.remaining" /></label><label class="org-field full"><span>分配原因</span><textarea v-model="allocateReason" rows="3" maxlength="200" placeholder="例如：三年级星光班课堂创作配额" /></label></div>
        <div class="org-note">{{ isTeacherScope ? '发放会从你的个人积分余额扣除，并写入双方账本与机构审计' : '分配会从学校年度积分池扣除，并写入成员积分账本与机构审计' }}；当前可分配 {{ data.remaining.toLocaleString() }} 积分。</div>
        <template #footer><button class="org-secondary" @click="allocateOpen = false">取消</button><button class="org-primary" :disabled="allocating" @click="allocate">{{ allocating ? "分配中…" : "确认分配" }}</button></template>
      </OrgModal>
    </template>
  </div>
</template>
