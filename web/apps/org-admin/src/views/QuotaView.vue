<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from "vue";
import { onBeforeRouteLeave } from "vue-router";
import { ApiError, formatApiError } from "@starpage/api-client";
import OrgIcon from "../components/OrgIcon.vue";
import OrgModal from "../components/OrgModal.vue";
import OrgUnknownCommandExitModal from "../components/OrgUnknownCommandExitModal.vue";
import { api } from "../lib/api";
import { useOrgSession } from "../stores/session";
import { useOrgToast } from "../stores/toast";
import type { QuotaData } from "../types";
import { orgCommandEndpoint, readQuotaCommandReceipt, type OrgQuotaCommandReceipt } from "../lib/org-command-recovery";
import { allocationInput, readPendingAllocation, readQuota, readQuotaCommandResponse, removePendingAllocation, storePendingAllocation } from "./quota/model";
import type { PendingAllocation } from "./quota/model";
import "./quota/quota.css";

const session = useOrgSession(), toast = useOrgToast();
const data = ref<QuotaData | null>(null), loading = ref(false), quotaError = ref(""), message = ref("");
const query = ref(""), role = ref("all"), page = ref(1);
const memberHeading = ref<HTMLElement | null>(null);
const pointsField = ref<HTMLInputElement | null>(null), reasonField = ref<HTMLTextAreaElement | null>(null);
const allocateOpen = ref(false), allocateTarget = ref<QuotaData["allocations"][number] | null>(null);
const allocatePoints = ref<number | string>(100), allocateReason = ref(""), allocateError = ref("");
const allocating = ref(false), checking = ref(false), pendingAllocation = ref<PendingAllocation | null>(null), checkError = ref(""), storageError = ref("");
const receiptLookupNotFound = ref(false), manualEndOpen = ref(false), manualEndError = ref("");
const discardOpen = ref(false), discardKind = ref<"close" | "route">("close");
let readVersion = 0, writeVersion = 0, checkVersion = 0, disposed = false, initialPoints = 100;
let resolveLeave: ((allow: boolean) => void) | null = null;

const canRead = computed(() => session.can("quota.read"));
const canWrite = computed(() => canRead.value && session.can("quota.write"));
const isTeacherScope = computed(() => session.admin?.role === "teacher");
const mutationLocked = computed(() => allocating.value || checking.value || !!pendingAllocation.value || !!storageError.value);
const manualEndAvailable = computed(() => !!pendingAllocation.value && receiptLookupNotFound.value && !allocating.value && !checking.value && canWrite.value);
const available = computed(() => Math.max(0, data.value?.remaining ?? 0));
const usedPercent = computed(() => data.value?.quotaPoints ? Math.min(100, data.value.usedPoints / data.value.quotaPoints * 100) : 0);
const totalAllocated = computed(() => (data.value?.allocations ?? []).reduce((sum, item) => sum + item.balance, 0));
const totalSpent = computed(() => (data.value?.allocations ?? []).reduce((sum, item) => sum + item.lifetime, 0));
const hasFilters = computed(() => !!query.value.trim() || role.value !== "all");
const filtered = computed(() => {
  const keyword = query.value.trim().toLowerCase();
  return (data.value?.allocations ?? []).filter(item => {
    if (role.value !== "all" && item.role !== role.value) return false;
    return !keyword || `${item.name} ${item.userId}`.toLowerCase().includes(keyword);
  });
});
const pageCount = computed(() => Math.max(1, Math.ceil(filtered.value.length / 20)));
const visibleMembers = computed(() => filtered.value.slice((page.value - 1) * 20, page.value * 20));
const formDirty = computed(() => allocateOpen.value && !pendingAllocation.value && (allocatePoints.value !== initialPoints || !!allocateReason.value));
const pendingName = computed(() => data.value?.allocations.find(item => item.userId === pendingAllocation.value?.userId)?.name || "原分配成员");
const maxAllocation = computed(() => Math.min(available.value, 1_000_000_000));
const preview = computed(() => {
  const points = allocatePoints.value;
  if (!allocateTarget.value || typeof points !== "number" || !Number.isSafeInteger(points) || points < 1 || points > maxAllocation.value) return null;
  return { remaining: available.value - points, balance: allocateTarget.value.balance + points };
});
const percent = new Intl.NumberFormat("zh-CN", { maximumFractionDigits: 1 });

function percentage(value: number) {
  if (value > 0 && value < 0.1) return "<0.1%";
  if (value < 100 && value > 99.9) return ">99.9%";
  return percent.format(value) + "%";
}

async function changePage(next: number) {
  page.value = next;
  await nextTick();
  memberHeading.value?.focus({ preventScroll: true });
  memberHeading.value?.scrollIntoView({ block: "start" });
}

function identity() { return `${session.organization?.id || ""}:${session.admin?.id || ""}:${session.generation}:${session.admin?.role || ""}:${[...session.permissions].sort().join(",")}`; }
function current(account: string) { return !disposed && account === identity() && canRead.value; }
function restorePending() {
  if (!canRead.value || !session.organization?.id || !session.admin?.id) return;
  try {
    pendingAllocation.value = readPendingAllocation(session.organization.id, session.admin.id);
    receiptLookupNotFound.value = false; manualEndOpen.value = false; manualEndError.value = "";
  }
  catch (error) { storageError.value = formatApiError(error); }
}
function clearPending(pending: PendingAllocation) {
  removePendingAllocation(pending);
  pendingAllocation.value = null; receiptLookupNotFound.value = false; manualEndOpen.value = false; manualEndError.value = "";
}

function finishAllocation(pending: PendingAllocation, receipt: OrgQuotaCommandReceipt, name: string) {
  clearPending(pending);
  allocateOpen.value = false;
  allocateReason.value = "";
  allocateError.value = "";
  const amount = pending.points.toLocaleString();
  message.value = receipt.legacy
    ? `已找到向 ${name} 分配 ${amount} 积分的旧回执；旧记录不含当时余额，不按当前余额推断历史。`
    : `已确认向 ${name} 分配 ${amount} 积分成功，成员余额 ${receipt.memberBalanceAfter!.toLocaleString()}。`;
  toast.success(message.value);
}

async function loadQuota() {
  if (!canRead.value || disposed || allocating.value) return;
  const account = identity(), version = ++readVersion;
  loading.value = true; quotaError.value = "";
  try {
    const response = await api.get<unknown>("/api/org/v1/quota");
    if (!current(account) || version !== readVersion) return;
    data.value = readQuota(response, session.organization!.id, isTeacherScope.value);
    page.value = Math.min(page.value, pageCount.value);
  } catch (failure) { if (current(account) && version === readVersion) quotaError.value = formatApiError(failure); }
  finally { if (version === readVersion && current(account)) loading.value = false; }
}

function openAllocate(item: QuotaData["allocations"][number]) {
  if (!canWrite.value || mutationLocked.value || loading.value || quotaError.value || !data.value || available.value === 0) return;
  const target = data.value.allocations.find(row => row.userId === item.userId);
  if (!target || isTeacherScope.value && target.role !== "student") return;
  allocateTarget.value = { ...target }; initialPoints = Math.min(100, available.value);
  allocatePoints.value = initialPoints; allocateReason.value = ""; allocateError.value = ""; allocateOpen.value = true;
  receiptLookupNotFound.value = false; manualEndOpen.value = false; manualEndError.value = "";
}
function closeAllocate() {
  if (allocating.value || checking.value) return;
  if (formDirty.value) { discardKind.value = "close"; discardOpen.value = true; return; }
  allocateOpen.value = false;
}
function cancelDiscard() { discardOpen.value = false; resolveLeave?.(false); resolveLeave = null; }
function confirmDiscard() {
  if (allocating.value || checking.value) return;
  discardOpen.value = false;
  if (discardKind.value === "route") { resolveLeave?.(true); resolveLeave = null; }
  else { allocateOpen.value = false; allocateReason.value = ""; allocateError.value = ""; }
}

async function allocate() {
  if (!canWrite.value || mutationLocked.value || !allocateOpen.value || !allocateTarget.value || !data.value) return;
  if (loading.value || quotaError.value) { allocateError.value = "请先重新读取配额，确认当前可分配余额。"; return; }
  const target = data.value.allocations.find(item => item.userId === allocateTarget.value?.userId);
  if (!target || isTeacherScope.value && target.role !== "student") { allocateError.value = "该成员已不在当前可分配范围，请重新读取配额。"; return; }
  let input;
  try { input = allocationInput(target.userId, allocatePoints.value, allocateReason.value, available.value); }
  catch (failure) {
    allocateError.value = formatApiError(failure);
    const invalid = preview.value ? reasonField : pointsField;
    invalid.value?.focus();
    return;
  }
  const pending: PendingAllocation = { organizationId: session.organization!.id, actorId: session.admin!.id, userId: input.userId, points: input.points, requestKey: input.requestKey };
  try { storePendingAllocation(pending); }
  catch { allocateError.value = "无法保存本次分配进度，请刷新页面后再试。"; return; }
  const account = identity(), version = ++writeVersion, targetName = target.name || target.userId;
  ++readVersion; loading.value = false; allocating.value = true; pendingAllocation.value = pending;
  allocateError.value = ""; checkError.value = ""; message.value = ""; receiptLookupNotFound.value = false; manualEndOpen.value = false; manualEndError.value = "";
  try {
    const response = await api.post<unknown>("/api/org/v1/quota/allocate", input);
    if (!current(account) || !canWrite.value || version !== writeVersion) return;
    const command = readQuotaCommandResponse(response, pending, isTeacherScope.value);
    finishAllocation(pending, command.receipt, targetName);
    data.value = command.quota;
    page.value = Math.min(page.value, pageCount.value);
  } catch (failure) {
    if (!current(account) || version !== writeVersion) return;
    if (failure instanceof ApiError && !failure.commitUnconfirmed && failure.status >= 400 && failure.status < 500 && failure.status !== 408) {
      try { clearPending(pending); } catch { storageError.value = "无法更新已拒绝的分配进度，请先核对原操作。"; }
      allocateError.value = formatApiError(failure);
    } else {
      allocateError.value = "分配结果尚未确认。请查询原操作结果，确认前本页会保留分配锁定。";
      checkError.value = formatApiError(failure);
    }
  } finally { if (version === writeVersion && current(account)) allocating.value = false; }
}

async function checkAllocation() {
  const pending = pendingAllocation.value;
  if (!pending || !canWrite.value || allocating.value || checking.value) return;
  const account = identity(), version = ++checkVersion, targetName = pendingName.value;
  checking.value = true; checkError.value = ""; receiptLookupNotFound.value = false; manualEndOpen.value = false; manualEndError.value = "";
  try {
    const response = await api.get<unknown>(orgCommandEndpoint("quota", pending.requestKey));
    if (!current(account) || !canWrite.value || version !== checkVersion || pendingAllocation.value?.requestKey !== pending.requestKey) return;
    const receipt = readQuotaCommandReceipt(response, pending.organizationId, pending.requestKey, pending.userId);
    if (receipt.actorId !== pending.actorId || receipt.points !== pending.points) throw new Error("返回的原分配回执与本次请求不一致，暂时不能确认结果。");
    finishAllocation(pending, receipt, targetName);
    await loadQuota();
  } catch (failure) {
    if (current(account) && version === checkVersion) {
      receiptLookupNotFound.value = failure instanceof ApiError && failure.status === 404 && !failure.commitUnconfirmed;
      checkError.value = receiptLookupNotFound.value
        ? "原积分分配回执当前返回 404。404 不能证明分配未执行，请先核对余额与积分流水，再决定继续查询或人工结束本地未知状态。"
        : formatApiError(failure);
    }
  } finally { if (version === checkVersion && current(account)) checking.value = false; }
}
function openManualEnd() {
  if (!manualEndAvailable.value) return;
  manualEndError.value = "";
  manualEndOpen.value = true;
}
function cancelManualEnd() {
  if (checking.value || allocating.value) return;
  manualEndOpen.value = false;
  manualEndError.value = "";
}
function confirmManualEnd() {
  const pending = pendingAllocation.value;
  if (!pending || !manualEndAvailable.value) return;
  manualEndError.value = "";
  try { removePendingAllocation(pending); }
  catch {
    manualEndError.value = "无法清除本地分配恢复元数据，写锁尚未解除；请检查浏览器存储后重试。";
    return;
  }
  pendingAllocation.value = null; receiptLookupNotFound.value = false; manualEndOpen.value = false; checkError.value = "";
  allocateError.value = "";
  message.value = "已结束本地未知积分分配状态；服务端回执、余额和积分流水未改动。";
  toast.success(message.value);
}

function beforeUnload(event: BeforeUnloadEvent) {
  if (formDirty.value || allocating.value || checking.value || pendingAllocation.value) { event.preventDefault(); event.returnValue = ""; }
}
onBeforeRouteLeave(() => {
  if (allocating.value || checking.value) return false;
  if (!formDirty.value && !pendingAllocation.value) return true;
  resolveLeave?.(false); discardKind.value = "route"; discardOpen.value = true;
  return new Promise<boolean>(resolve => { resolveLeave = resolve; });
});
watch([query, role], () => { page.value = 1; });
watch(identity, () => {
  ++readVersion; ++writeVersion; ++checkVersion;
  data.value = null; loading.value = false; allocating.value = false; checking.value = false;
  quotaError.value = ""; allocateError.value = ""; checkError.value = ""; storageError.value = ""; message.value = "";
  pendingAllocation.value = null; receiptLookupNotFound.value = false; manualEndOpen.value = false; manualEndError.value = ""; allocateOpen.value = false; allocateTarget.value = null; allocateReason.value = "";
  query.value = ""; role.value = "all"; page.value = 1; cancelDiscard(); restorePending(); void loadQuota();
}, { flush: "sync" });
onMounted(() => { restorePending(); void loadQuota(); window.addEventListener("beforeunload", beforeUnload); });
onBeforeUnmount(() => { disposed = true; ++readVersion; ++writeVersion; ++checkVersion; resolveLeave?.(false); window.removeEventListener("beforeunload", beforeUnload); });
</script>

<template>
  <div class="org-quota-view org-quota-page">
    <header class="org-page-head">
      <div>
        <h2>{{ isTeacherScope ? '班级积分' : '积分与配额' }}</h2>
        <p>{{ isTeacherScope ? '从个人账户发放积分，仅限负责班级的学生。' : '机构年度积分可分配给本机构的有效教师和学生。' }}</p>
      </div>
      <button v-if="canRead" class="org-secondary" :disabled="loading || allocating || checking" :aria-busy="loading" @click="loadQuota">
        <OrgIcon name="refresh" :size="18" />{{ loading ? '读取中…' : '刷新配额' }}
      </button>
    </header>

    <section v-if="!canRead" class="org-panel org-empty org-quota-empty">
      <OrgIcon name="shield" :size="28" />
      <h3>当前账号没有配额查看权限</h3>
      <p>请联系机构管理员确认你的分工与权限。</p>
    </section>
    <template v-else>
      <div v-if="quotaError" class="org-quota-feedback org-error error" role="alert">
        <div>
          <strong>配额读取失败</strong>
          <p>{{ quotaError }}</p>
          <p v-if="data">下方保留上次读取的结果。重新读取成功后可继续分配。</p>
        </div>
        <button :disabled="loading || allocating || checking" @click="loadQuota">重新读取配额</button>
      </div>
      <div v-if="message" class="org-quota-feedback org-message success" role="status">
        <OrgIcon name="check" /><span>{{ message }}</span>
      </div>
      <div v-if="storageError" class="org-quota-feedback org-error error" role="alert">{{ storageError }}</div>
      <section v-if="pendingAllocation && !allocating" class="org-quota-pending" aria-label="待确认的积分分配">
        <div>
          <span class="org-status pending">结果待确认</span>
          <h3>{{ pendingName }} · {{ pendingAllocation.points.toLocaleString() }} 积分</h3>
          <p>成员编号 {{ pendingAllocation.userId }}</p>
          <p>{{ canWrite ? '请先查询原操作结果，确认前无法再次分配。' : '当前账号没有分配权限，请由同一操作者恢复权限后继续核对。' }}</p>
          <p v-if="checkError" role="alert">{{ checkError }}</p>
        </div>
        <div class="org-head-actions">
          <button class="org-secondary" :disabled="checking || !canWrite" @click="checkAllocation">{{ checking ? '查询中…' : '查询原分配结果' }}</button>
          <button v-if="manualEndAvailable" class="org-text-btn danger" @click="openManualEnd">人工结束未知状态</button>
        </div>
      </section>
      <div v-if="loading && !data" class="org-panel org-empty org-quota-empty" role="status">
        <div class="org-skeleton-block" aria-hidden="true" />
        <p>正在读取当前机构的积分与成员余额…</p>
      </div>

      <template v-if="data">
        <section class="org-panel org-quota-overview" aria-label="积分与存储概览" :aria-busy="loading">
          <div class="org-quota-summary">
            <div class="org-quota-source">
              <span><OrgIcon name="quota" />{{ isTeacherScope ? '个人课堂积分' : '机构年度积分池' }}</span>
              <span v-if="!isTeacherScope && data.quotaPoints">已用 {{ percentage(usedPercent) }}</span>
            </div>
            <div class="org-quota-big">
              <strong>{{ available.toLocaleString() }}</strong>
              <span>可分配积分</span>
            </div>
            <template v-if="!isTeacherScope">
              <div
                v-if="data.quotaPoints" class="org-quota-line" role="progressbar"
                aria-label="机构年度积分已用比例" :aria-valuenow="usedPercent" :aria-valuetext="percentage(usedPercent)"
                aria-valuemin="0" aria-valuemax="100"
              >
                <i :style="{ width: usedPercent + '%' }" />
              </div>
              <div class="org-quota-legend">
                <span>年度已用 {{ data.usedPoints.toLocaleString() }}</span>
                <span>年度总额 {{ data.quotaPoints.toLocaleString() }}</span>
              </div>
            </template>
            <p v-else class="org-quota-teacher">发放后，双方的积分账本和机构审计都会记录本次操作。</p>
            <p v-if="available === 0" class="org-quota-zero">
              {{ isTeacherScope ? '个人账户暂无可分配积分。' : data.quotaPoints === 0 ? '机构尚未配置年度积分额度。' : '本期可分配积分已用完。' }}
            </p>
          </div>
          <dl class="org-quota-stats">
            <div>
              <dt><OrgIcon name="users" :size="17" />{{ isTeacherScope ? '可查看的学生' : '成员账户数' }}</dt>
              <dd>{{ data.allocations.length.toLocaleString() }}</dd>
            </div>
            <div>
              <dt><OrgIcon name="quota" :size="17" />账户余额合计</dt>
              <dd>{{ totalAllocated.toLocaleString() }}</dd>
            </div>
            <div>
              <dt><OrgIcon name="chart" :size="17" />成员历史消耗</dt>
              <dd>{{ totalSpent.toLocaleString() }}</dd>
            </div>
            <div>
              <dt><OrgIcon name="building" :size="17" />机构存储配额</dt>
              <dd>{{ data.storageQuotaMb.toLocaleString() }} <small>MB</small></dd>
            </div>
          </dl>
        </section>

        <section class="org-panel org-quota-members" :aria-busy="loading" aria-labelledby="org-quota-members-title">
          <header class="org-panel-head">
            <div>
              <h3 id="org-quota-members-title" ref="memberHeading" tabindex="-1">{{ isTeacherScope ? '学生积分余额' : '成员积分余额' }}</h3>
              <p v-if="!canWrite">当前账号可查看余额，暂无分配权限。</p>
              <p v-else-if="!isTeacherScope">积分分配会记入成员账本和机构审计。</p>
            </div>
            <div class="org-mini-filters">
              <label class="org-search small">
                <OrgIcon name="search" :size="18" />
                <input v-model="query" type="search" aria-label="搜索成员姓名或编号" placeholder="搜索成员姓名或编号" />
              </label>
              <select v-if="!isTeacherScope" v-model="role" class="org-select-inline" aria-label="筛选积分成员角色">
                <option value="all">全部角色</option>
                <option value="teacher">教师</option>
                <option value="student">学生</option>
              </select>
            </div>
          </header>
          <div v-if="visibleMembers.length" class="org-table-wrap" role="region" aria-label="成员积分余额表" tabindex="0">
            <table class="org-table">
              <thead>
                <tr>
                  <th scope="col">成员与角色</th>
                  <th scope="col">当前余额</th>
                  <th scope="col">历史消耗</th>
                  <th scope="col">消耗占比</th>
                  <th scope="col">操作</th>
                </tr>
              </thead>
              <tbody>
                <tr v-for="item in visibleMembers" :key="item.userId">
                  <td class="org-quota-member">
                    <div class="org-member-cell">
                      <span class="org-avatar small" :class="item.role" aria-hidden="true">{{ [...item.name][0] || '人' }}</span>
                      <div>
                        <div class="org-quota-name">
                          <strong>{{ item.name || '未命名成员' }}</strong>
                          <span class="org-role" :class="item.role">{{ item.role === 'teacher' ? '教师' : '学生' }}</span>
                        </div>
                        <small>{{ item.userId }}</small>
                      </div>
                    </div>
                  </td>
                  <td class="org-quota-number">
                    <small aria-hidden="true">当前余额</small>
                    <strong>{{ item.balance.toLocaleString() }}</strong>
                  </td>
                  <td class="org-quota-number">
                    <small aria-hidden="true">历史消耗</small>
                    {{ item.lifetime.toLocaleString() }}
                  </td>
                  <td>
                    <small aria-hidden="true">消耗占比</small>
                    <div class="org-quota-usage">
                      <span>{{ percentage(totalSpent ? item.lifetime / totalSpent * 100 : 0) }}</span>
                      <progress :value="item.lifetime" :max="totalSpent || 1" aria-hidden="true" />
                    </div>
                  </td>
                  <td class="org-quota-action">
                    <button
                      v-if="canWrite" class="org-text-btn"
                      :disabled="mutationLocked || loading || !!quotaError || available === 0"
                      :aria-label="'向 ' + (item.name || item.userId) + ' 分配积分'" @click="openAllocate(item)"
                    >分配积分</button>
                    <span v-else>只读</span>
                  </td>
                </tr>
              </tbody>
            </table>
          </div>
          <div v-else class="org-empty org-quota-empty" role="status">
            <OrgIcon :name="hasFilters ? 'search' : 'users'" :size="28" />
            <h3>{{ hasFilters ? '没有符合筛选的成员' : isTeacherScope ? '负责班级暂无可分配的学生' : '当前机构暂无可分配成员' }}</h3>
            <p>{{ hasFilters ? '请调整成员姓名、编号或角色筛选。' : '成员加入并启用后，账户余额会显示在这里。' }}</p>
            <button v-if="hasFilters" class="org-secondary" @click="query = ''; role = 'all'">清除筛选</button>
          </div>
          <footer v-if="filtered.length" class="org-quota-table-footer">
            <p role="status">共 {{ filtered.length }} 个账户<span>消耗占比按全部可查看成员的历史消耗计算</span></p>
            <nav v-if="pageCount > 1" aria-label="积分成员分页">
              <button class="org-secondary" :disabled="page === 1" @click="changePage(page - 1)">上一页</button>
              <span role="status">{{ page }} / {{ pageCount }}</span>
              <button class="org-secondary" :disabled="page === pageCount" @click="changePage(page + 1)">下一页</button>
            </nav>
          </footer>
        </section>
      </template>
    </template>

    <OrgModal
      :open="allocateOpen"
      :title="isTeacherScope ? '发放课堂积分' : '分配机构积分'"
      :subtitle="[session.organization?.name, session.organization?.code].filter(Boolean).join(' · ')"
      width="560px" :busy="allocating || checking" @close="closeAllocate"
    >
      <div class="org-quota-dialog">
        <div v-if="allocateTarget" class="org-allocate-target">
          <span class="org-avatar" :class="allocateTarget.role" aria-hidden="true">{{ [...allocateTarget.name][0] || '人' }}</span>
          <div>
            <div class="org-quota-name">
              <strong>{{ allocateTarget.name || '未命名成员' }}</strong>
              <span class="org-role" :class="allocateTarget.role">{{ allocateTarget.role === 'teacher' ? '教师' : '学生' }}</span>
            </div>
            <small>{{ allocateTarget.userId }}</small>
          </div>
        </div>
        <form id="org-allocate-form" novalidate @submit.prevent="allocate" @input="allocateError = ''">
          <fieldset :disabled="mutationLocked || !canWrite">
            <div class="org-field">
              <span>
                <label for="org-allocate-points">分配积分</label>
                <small id="org-allocate-limit">单次最多 {{ maxAllocation.toLocaleString() }} 积分</small>
              </span>
              <input
                id="org-allocate-points" ref="pointsField" v-model.number="allocatePoints" type="number" required
                min="1" :max="maxAllocation" step="1" inputmode="numeric" aria-describedby="org-allocate-limit"
                :aria-invalid="!!allocateError && !preview"
              />
            </div>
            <div class="org-field">
              <span>
                <label for="org-allocate-reason">分配原因</label>
                <small id="org-allocate-count">{{ [...allocateReason].length }} / 200 字</small>
              </span>
              <textarea
                id="org-allocate-reason" ref="reasonField" v-model="allocateReason" rows="3" required maxlength="200"
                placeholder="例如：本周课堂创作配额" aria-describedby="org-allocate-count"
                :aria-invalid="!!allocateError && !allocateReason.trim()"
              />
            </div>
          </fieldset>
        </form>
        <div v-if="allocateTarget" class="org-quota-debit">
          <p>{{ isTeacherScope ? '从你的个人积分账户扣除' : '从机构年度积分池扣除' }}，成功后记入成员账户与机构审计。</p>
          <dl aria-live="polite">
            <div>
              <dt>成员余额</dt>
              <dd>{{ allocateTarget.balance.toLocaleString() }}</dd>
              <dd v-if="preview">预计到账后 <strong>{{ preview.balance.toLocaleString() }}</strong></dd>
            </div>
            <div>
              <dt>当前可分配</dt>
              <dd>{{ available.toLocaleString() }}</dd>
              <dd v-if="preview">预计剩余 <strong>{{ preview.remaining.toLocaleString() }}</strong></dd>
            </div>
          </dl>
        </div>
        <div v-if="allocateError" class="org-quota-feedback org-error error" role="alert">{{ allocateError }}</div>
        <p v-if="pendingAllocation && !allocating" role="status">{{ checkError || '请查询原分配结果后继续。' }}</p>
      </div>
      <template #footer>
        <button class="org-secondary" :disabled="allocating || checking" @click="closeAllocate">{{ pendingAllocation && !allocating ? '收起' : '取消' }}</button>
        <template v-if="pendingAllocation && !allocating">
          <button class="org-primary" :disabled="checking || !canWrite" @click="checkAllocation">{{ checking ? '查询中…' : '查询原分配结果' }}</button>
          <button v-if="manualEndAvailable" class="org-text-btn danger" @click="openManualEnd">人工结束未知状态</button>
        </template>
        <button v-else class="org-primary" type="submit" form="org-allocate-form" :disabled="mutationLocked || !canWrite">
          {{ allocating ? '分配中…' : '确认分配' }}
        </button>
      </template>
    </OrgModal>

    <OrgModal :open="discardOpen" :title="discardKind === 'route' ? '离开积分页面？' : '放弃本次编辑？'" width="480px" @close="cancelDiscard">
      <div class="org-quota-dialog">
        <p>{{ pendingAllocation ? '原分配仍在等待核对。离开后会保留进度，回到本页可继续查询原操作。' : '积分分配尚未提交，离开会丢失本次输入。' }}</p>
      </div>
      <template #footer>
        <button class="org-secondary" @click="cancelDiscard">继续核对</button>
        <button class="org-primary" @click="confirmDiscard">{{ discardKind === 'route' ? '确认离开' : '放弃编辑' }}</button>
      </template>
    </OrgModal>
    <OrgUnknownCommandExitModal
      :open="manualEndOpen && !!pendingAllocation" :busy="allocating || checking" :error="manualEndError"
      @close="cancelManualEnd" @confirm="confirmManualEnd"
    />
  </div>
</template>
