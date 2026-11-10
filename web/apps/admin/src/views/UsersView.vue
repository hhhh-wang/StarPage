<script setup lang="ts">
import { computed, onMounted, reactive, ref, watch } from "vue";
import { formatApiError } from "@starpage/api-client";

import AdminIcon from "../components/AdminIcon.vue";
import AdminModal from "../components/AdminModal.vue";
import { api } from "../lib/api";
import { useAdminSession } from "../stores/session";
import { useToast } from "../stores/toast";
import type { UserRow, UserSession } from "../types";

const session = useAdminSession();
const toast = useToast();
const rows = ref<UserRow[]>([]);
const loading = ref(true);
const query = ref("");
const status = ref("all");
const detailOpen = ref(false);
const selected = ref<UserRow | null>(null);
const pointsOpen = ref(false);
const pointsUser = ref<UserRow | null>(null);
const pointsForm = reactive({ amount: 100, reason: "" });
const savingPoints = ref(false);
const sessions = ref<UserSession[]>([]);
const sessionsLoading = ref(false);
const revokingSessions = ref(false);
const rateLimitOpen = ref(false);
const rateLimitUser = ref<UserRow | null>(null);
const rateLimitForm = reactive({ minutes: 60, reason: "" });
const savingRateLimit = ref(false);
const selectedUserIDs = ref<string[]>([]);
const bulkStatusOpen = ref(false);
const bulkStatusForm = reactive({ status: "disabled", reason: "" });
const savingBulkStatus = ref(false);
let searchTimer: number | undefined;

const allVisibleSelected = computed(() => rows.value.length > 0 && rows.value.every((row) => selectedUserIDs.value.includes(row.user.id)));

const statusOptions = [
  { value: "all", label: "全部状态" },
  { value: "active", label: "正常" },
  { value: "disabled", label: "已停用" },
];

async function load() {
  loading.value = true;
  try {
    rows.value = await api.get<UserRow[]>("/api/admin/v1/users", {
      q: query.value.trim(),
      status: status.value,
    });
    selectedUserIDs.value = selectedUserIDs.value.filter((id) => rows.value.some((row) => row.user.id === id));
  } catch (error) {
    toast.error(formatApiError(error));
  } finally {
    loading.value = false;
  }
}

function scheduleSearch() {
  if (searchTimer) window.clearTimeout(searchTimer);
  searchTimer = window.setTimeout(load, 300);
}

async function openDetail(row: UserRow) {
  try {
    selected.value = await api.get<UserRow>(`/api/admin/v1/users/${row.user.id}`);
    detailOpen.value = true;
    sessionsLoading.value = true;
    sessions.value = [];
    const response = await api.get<{ sessions: UserSession[] }>(`/api/admin/v1/users/${row.user.id}/sessions`);
    sessions.value = response.sessions;
  } catch (error) {
    toast.error(formatApiError(error));
  } finally {
    sessionsLoading.value = false;
  }
}

async function revokeAllSessions() {
  if (!selected.value || revokingSessions.value) return;
  if (!window.confirm(`强制退出 ${selected.value.user.nickname} 的全部登录会话？`)) return;
  revokingSessions.value = true;
  try {
    const result = await api.post<{ revoked: number }>(`/api/admin/v1/users/${selected.value.user.id}/sessions/revoke`);
    toast.success(`已强制下线 ${result.revoked} 个会话`);
    sessions.value = [];
  } catch (error) {
    toast.error(formatApiError(error));
  } finally {
    revokingSessions.value = false;
  }
}

async function toggleStatus(row: UserRow) {
  const next = row.user.status === "active" ? "disabled" : "active";
  const reason = window.prompt(next === "disabled" ? "请输入停用原因（会写入审计日志）" : "请输入恢复原因", next === "disabled" ? "违反社区规范" : "复核后恢复");
  if (reason === null) return;
  try {
    await api.patch(`/api/admin/v1/users/${row.user.id}/status`, { status: next, reason });
    toast.success(next === "active" ? "用户已恢复" : "用户已停用");
    await load();
  } catch (error) {
    toast.error(formatApiError(error));
  }
}

function toggleUserSelection(row: UserRow) {
  selectedUserIDs.value = selectedUserIDs.value.includes(row.user.id)
    ? selectedUserIDs.value.filter((id) => id !== row.user.id)
    : [...selectedUserIDs.value, row.user.id];
}

function toggleAllUsers() {
  selectedUserIDs.value = allVisibleSelected.value ? [] : rows.value.map((row) => row.user.id);
}

function openBulkStatus(status: "active" | "disabled") {
  bulkStatusForm.status = status;
  bulkStatusForm.reason = status === "disabled" ? "批量风控复核" : "批量复核恢复";
  bulkStatusOpen.value = true;
}

async function saveBulkStatus() {
  if (!selectedUserIDs.value.length || !bulkStatusForm.reason.trim()) {
    toast.error("请选择用户并填写变更原因");
    return;
  }
  const action = bulkStatusForm.status === "disabled" ? "停用" : "恢复";
  if (!window.confirm(`确认批量${action} ${selectedUserIDs.value.length} 个用户？操作将写入审计日志。`)) return;
  savingBulkStatus.value = true;
  try {
    const result = await api.post<{ requested: number; succeeded: number; failed: number; errors: string[] }>("/api/admin/v1/users/batch/status", {
      userIds: selectedUserIDs.value,
      status: bulkStatusForm.status,
      reason: bulkStatusForm.reason,
    });
    if (result.failed) toast.error(`成功 ${result.succeeded} 个，失败 ${result.failed} 个：${result.errors.slice(0, 2).join("；")}`);
    else toast.success(`已批量${action} ${result.succeeded} 个用户`);
    bulkStatusOpen.value = false;
    selectedUserIDs.value = [];
    await load();
  } catch (error) {
    toast.error(formatApiError(error));
  } finally {
    savingBulkStatus.value = false;
  }
}

function openRateLimit(row: UserRow) {
  rateLimitUser.value = row;
  rateLimitForm.minutes = 60;
  rateLimitForm.reason = "";
  rateLimitOpen.value = true;
}

async function applyRateLimit() {
  if (!rateLimitUser.value) return;
  if (!rateLimitForm.reason.trim() || rateLimitForm.minutes < 1) {
    toast.error("请填写限流时长和原因");
    return;
  }
  savingRateLimit.value = true;
  try {
    await api.post(`/api/admin/v1/users/${rateLimitUser.value.user.id}/rate-limit`, rateLimitForm);
    toast.success(`已限流 ${rateLimitForm.minutes} 分钟`);
    rateLimitOpen.value = false;
    await load();
  } catch (error) {
    toast.error(formatApiError(error));
  } finally {
    savingRateLimit.value = false;
  }
}

async function clearRateLimit(row: UserRow) {
  const reason = window.prompt("请输入解除限流原因", "复核后解除");
  if (reason === null || !reason.trim()) return;
  try {
    await api.post(`/api/admin/v1/users/${row.user.id}/rate-limit/clear`, { reason });
    toast.success("用户限流已解除");
    await load();
  } catch (error) {
    toast.error(formatApiError(error));
  }
}

function openPoints(row: UserRow) {
  pointsUser.value = row;
  pointsForm.amount = 100;
  pointsForm.reason = "";
  pointsOpen.value = true;
}

async function adjustPoints() {
  if (!pointsUser.value || !pointsForm.reason.trim() || pointsForm.amount === 0) {
    toast.error("请填写不为 0 的调整积分和调整原因");
    return;
  }
  savingPoints.value = true;
  try {
    await api.post(`/api/admin/v1/users/${pointsUser.value.user.id}/points`, pointsForm);
    toast.success("积分调整完成，已写入账本和审计日志");
    pointsOpen.value = false;
    await load();
  } catch (error) {
    toast.error(formatApiError(error));
  } finally {
    savingPoints.value = false;
  }
}

function date(value?: string) {
  if (!value) return "—";
  return new Intl.DateTimeFormat("zh-CN", { year: "numeric", month: "2-digit", day: "2-digit" }).format(new Date(value));
}

function roleLabel(role: string) {
  return { member: "会员", user: "用户", teacher: "教师", student: "学生", org_admin: "机构管理员" }[role] || role;
}

function maskPhone(phone: string) {
  if (phone.length !== 11) return phone;
  return `${phone.slice(0, 3)}****${phone.slice(-4)}`;
}

watch(status, load);
onMounted(load);
</script>

<template>
  <div class="users-view">
    <div class="admin-page-head">
      <div><p class="admin-eyebrow">IDENTITY & ACCOUNTS</p><h2>用户管理</h2><p>账号状态、会员与积分、创作概况和设备信息。</p></div>
      <div class="admin-head-actions"><span class="admin-result-count">{{ rows.length }} 位用户</span><button class="admin-secondary" @click="load"><AdminIcon name="refresh" :size="15" /> 刷新</button></div>
    </div>
    <div class="admin-filter-bar">
      <label class="admin-search"><AdminIcon name="search" :size="16" /><input v-model="query" placeholder="搜索昵称、手机号或用户 ID" @input="scheduleSearch" /></label>
      <label class="admin-select"><AdminIcon name="filter" :size="15" /><select v-model="status"><option v-for="option in statusOptions" :key="option.value" :value="option.value">{{ option.label }}</option></select></label>
      <div class="admin-filter-spacer" />
      <span class="admin-security-note"><AdminIcon name="shield" :size="14" /> 用户手机号已脱敏展示</span>
    </div>

    <div v-if="selectedUserIDs.length" class="admin-bulk-toolbar"><span>已选 <strong>{{ selectedUserIDs.length }}</strong> 位用户</span><div><button v-if="session.can('users.write')" class="admin-secondary small" @click="openBulkStatus('active')"><AdminIcon name="check" :size="14" /> 批量恢复</button><button v-if="session.can('users.write')" class="admin-secondary small danger" @click="openBulkStatus('disabled')"><AdminIcon name="x" :size="14" /> 批量停用</button><button class="admin-text-btn" @click="selectedUserIDs = []">取消选择</button></div></div>
    <section class="admin-panel admin-table-panel">
      <div v-if="loading" class="admin-table-loading"><div v-for="i in 6" :key="i" class="skeleton" /></div>
      <div v-else-if="rows.length" class="admin-table-wrap">
        <table class="admin-table admin-user-table">
          <thead><tr><th><input v-if="session.can('users.write')" class="admin-row-select" type="checkbox" :checked="allVisibleSelected" aria-label="选择当前用户列表" @change="toggleAllUsers" /></th><th>用户</th><th>角色</th><th>积分 / 会员</th><th>作品</th><th>最近登录</th><th>状态</th><th>操作</th></tr></thead>
          <tbody>
            <tr v-for="row in rows" :key="row.user.id" @click="openDetail(row)">
              <td><input v-if="session.can('users.write')" class="admin-row-select" type="checkbox" :checked="selectedUserIDs.includes(row.user.id)" aria-label="选择用户" @click.stop @change="toggleUserSelection(row)" /></td>
              <td><div class="table-user"><span class="table-avatar">{{ row.user.nickname.slice(0, 1) }}</span><div><strong>{{ row.user.nickname }}</strong><small>{{ maskPhone(row.user.phone) }} · {{ row.user.id.slice(0, 14) }}</small></div><span v-if="row.user.minor" class="admin-status pending">未成年</span></div></td>
              <td><span class="role-badge">{{ roleLabel(row.user.role) }}</span></td>
              <td><div class="table-stack"><strong>{{ row.account.balance }} 积分</strong><small>{{ row.subscription?.planName || "免费版" }}</small></div></td>
              <td><div class="table-stack"><strong>{{ row.workCount }}</strong><small>{{ row.publishedWorks }} 已发布</small></div></td>
              <td>{{ date(row.user.lastLoginAt) }}</td>
              <td><span class="admin-status" :class="row.user.status">{{ row.user.status === "active" ? "正常" : "已停用" }}</span></td>
              <td><div class="table-actions" @click.stop><button class="admin-icon-btn" title="查看" @click="openDetail(row)"><AdminIcon name="eye" :size="15" /></button><button v-if="session.can('users.write')" class="admin-icon-btn" title="调整积分" @click="openPoints(row)"><AdminIcon name="billing" :size="15" /></button><button v-if="session.can('users.write')" class="admin-icon-btn" title="临时限流" @click="openRateLimit(row)"><AdminIcon name="clock" :size="15" /></button><button v-if="session.can('users.write')" class="admin-icon-btn" :title="row.user.status === 'active' ? '停用' : '恢复'" @click="toggleStatus(row)"><AdminIcon :name="row.user.status === 'active' ? 'x' : 'check'" :size="15" /></button></div></td>
            </tr>
          </tbody>
        </table>
      </div>
      <div v-else class="admin-empty"><AdminIcon name="users" :size="26" /><strong>没有匹配的用户</strong><p>尝试调整搜索词或状态筛选。</p></div>
    </section>

    <AdminModal :open="detailOpen" title="用户详情" subtitle="USER PROFILE" width="720px" @close="detailOpen = false">
      <template v-if="selected">
        <div class="admin-user-detail-head"><span class="table-avatar large">{{ selected.user.nickname.slice(0, 1) }}</span><div><h3>{{ selected.user.nickname }}</h3><p>{{ maskPhone(selected.user.phone) }} · {{ selected.user.id }}</p><div class="detail-badges"><span class="role-badge">{{ roleLabel(selected.user.role) }}</span><span class="admin-status" :class="selected.user.status">{{ selected.user.status === "active" ? "正常" : "已停用" }}</span><span v-if="selected.user.kidMode" class="admin-status pending">儿童模式</span><span v-if="selected.user.rateLimitedUntil" class="admin-status rejected">创作限流至 {{ date(selected.user.rateLimitedUntil) }}</span></div></div></div>
        <div class="detail-stat-grid"><div><span>积分余额</span><strong>{{ selected.account.balance }}</strong></div><div><span>冻结积分</span><strong>{{ selected.account.held }}</strong></div><div><span>累计获得</span><strong>{{ selected.account.lifetimeEarned }}</strong></div><div><span>累计消耗</span><strong>{{ selected.account.lifetimeSpent }}</strong></div></div>
        <div class="detail-section"><h4>账号信息</h4><dl><div><dt>注册时间</dt><dd>{{ date(selected.user.createdAt) }}</dd></div><div><dt>最近登录</dt><dd>{{ date(selected.user.lastLoginAt) }}</dd></div><div><dt>邀请码</dt><dd>{{ selected.user.inviteCode || "—" }}</dd></div><div><dt>所属机构</dt><dd>{{ selected.user.organizationId || "个人创作者" }}</dd></div></dl></div>
        <div class="detail-section"><h4>会员与作品</h4><div class="subscription-strip"><span class="sub-mark">✦</span><div><strong>{{ selected.subscription?.planName || "免费版" }}</strong><small>{{ selected.subscription ? `${date(selected.subscription.expiresAt)} 到期` : "未订阅会员" }}</small></div><span>{{ selected.workCount }} 个作品 · {{ selected.publishedWorks }} 个已发布</span></div></div>
        <div class="detail-section"><div class="detail-section-head"><h4>登录会话</h4><button v-if="selected && session.can('users.write') && sessions.length" class="admin-text-btn danger" :disabled="revokingSessions" @click="revokeAllSessions">{{ revokingSessions ? "处理中…" : "全部强制下线" }}</button></div><div v-if="sessionsLoading" class="admin-table-loading"><div class="skeleton" /></div><div v-else-if="sessions.length" class="admin-session-list"><article v-for="item in sessions" :key="item.id"><span class="session-device-icon"><AdminIcon name="maximize" :size="16" /></span><div><strong>{{ item.device }}</strong><small>{{ item.ip || "未记录 IP" }} · 最近活跃 {{ new Date(item.lastActive).toLocaleString("zh-CN") }}</small><code>{{ item.userAgent || "未记录 User-Agent" }}</code></div></article></div><div v-else class="small-empty">没有有效登录会话。</div></div>
      </template>
      <template #footer><button class="admin-secondary" @click="detailOpen = false">关闭</button><button v-if="selected?.user.rateLimitedUntil && session.can('users.write')" class="admin-secondary" @click="selected && clearRateLimit(selected)">解除限流</button><button v-if="selected && session.can('users.write')" class="admin-secondary" @click="selected && openRateLimit(selected)">临时限流</button><button v-if="selected && session.can('users.write')" class="admin-secondary" @click="selected && openPoints(selected)">调整积分</button><button v-if="selected && session.can('users.write')" class="admin-primary" :class="{ danger: selected.user.status === 'active' }" @click="selected && toggleStatus(selected)">{{ selected?.user.status === "active" ? "停用账号" : "恢复账号" }}</button></template>
    </AdminModal>

    <AdminModal :open="rateLimitOpen" title="临时限流" subtitle="WRITE ACTION RATE LIMIT" width="520px" @close="rateLimitOpen = false">
      <div v-if="rateLimitUser" class="points-user-strip"><span class="table-avatar">{{ rateLimitUser.user.nickname.slice(0, 1) }}</span><div><strong>{{ rateLimitUser.user.nickname }}</strong><small>{{ maskPhone(rateLimitUser.user.phone) }}</small></div></div>
      <div class="admin-warning"><AdminIcon name="shield" :size="15" /><span>限流只暂停生成、上传与导出等消耗型操作，账号仍可阅读和查看历史作品。到期自动恢复。</span></div>
      <div class="admin-form-grid"><label class="admin-field full"><span>限流时长（分钟）</span><input v-model.number="rateLimitForm.minutes" type="number" min="1" max="43200" /></label><label class="admin-field full"><span>限流原因</span><textarea v-model="rateLimitForm.reason" rows="3" placeholder="例如：短时间异常高频生成" /></label></div>
      <template #footer><button class="admin-secondary" @click="rateLimitOpen = false">取消</button><button class="admin-primary danger" :disabled="savingRateLimit" @click="applyRateLimit">{{ savingRateLimit ? "处理中…" : "确认限流" }}</button></template>
    </AdminModal>

    <AdminModal :open="bulkStatusOpen" title="批量调整用户状态" subtitle="BATCH ACCOUNT STATUS" width="520px" @close="bulkStatusOpen = false">
      <div class="admin-bulk-summary"><span class="table-avatar">{{ selectedUserIDs.length }}</span><div><strong>{{ bulkStatusForm.status === "disabled" ? "停用所选账号" : "恢复所选账号" }}</strong><small>状态变更会逐账号校验并写入审计日志。</small></div></div>
      <label class="admin-field"><span>变更原因</span><textarea v-model="bulkStatusForm.reason" rows="3" maxlength="200" placeholder="说明批量操作依据" /></label>
      <div class="admin-warning"><AdminIcon name="shield" :size="15" /><span>停用后用户无法登录和继续创作；部分失败会在结果中逐条列出。</span></div>
      <template #footer><button class="admin-secondary" @click="bulkStatusOpen = false">取消</button><button class="admin-primary" :class="{ danger: bulkStatusForm.status === 'disabled' }" :disabled="savingBulkStatus" @click="saveBulkStatus">{{ savingBulkStatus ? "处理中…" : "确认执行" }}</button></template>
    </AdminModal>

    <AdminModal :open="pointsOpen" title="调整积分" subtitle="POINT LEDGER ADJUSTMENT" width="500px" @close="pointsOpen = false">
      <div v-if="pointsUser" class="points-user-strip"><span class="table-avatar">{{ pointsUser.user.nickname.slice(0, 1) }}</span><div><strong>{{ pointsUser.user.nickname }}</strong><small>当前余额 {{ pointsUser.account.balance }} 积分</small></div></div>
      <label class="admin-field"><span>调整数量 <small>正数增加，负数扣减</small></span><input v-model.number="pointsForm.amount" type="number" /></label>
      <label class="admin-field"><span>调整原因</span><textarea v-model="pointsForm.reason" rows="3" placeholder="例如：活动奖励补发 / 订单退款积分回收" /></label>
      <div class="admin-warning"><AdminIcon name="shield" :size="15" /><span>调整会追加积分账本并写入审计日志，不能直接修改余额字段。</span></div>
      <template #footer><button class="admin-secondary" @click="pointsOpen = false">取消</button><button class="admin-primary" :disabled="savingPoints" @click="adjustPoints">{{ savingPoints ? "提交中…" : "确认调整" }}</button></template>
    </AdminModal>
  </div>
</template>
