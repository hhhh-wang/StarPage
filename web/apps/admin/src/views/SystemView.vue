<script setup lang="ts">
import { onMounted, reactive, ref } from "vue";
import { formatApiError } from "@starpage/api-client";

import AdminIcon from "../components/AdminIcon.vue";
import AdminModal from "../components/AdminModal.vue";
import { API_BASE_URL, TOKEN_KEY, api } from "../lib/api";
import { useAdminSession } from "../stores/session";
import { useToast } from "../stores/toast";
import type { AuditLog, Consultation, ExportJob, FeatureFlag, Organization, Plan } from "../types";

const session = useAdminSession();
const toast = useToast();
const activeTab = ref<"audit" | "flags" | "settings" | "notifications" | "organizations" | "consultations">("audit");
const siteSettings = reactive({ siteName: "", supportEmail: "", supportPhone: "", icpNumber: "", agreementVersion: "", uploadMaxMb: 10, pointsValidityDays: 365, allowRegistration: true, maintenanceMode: false, maintenanceNotice: "", paymentMethods: ["wechat"], paymentNotice: "", shareEnabled: true, shareChannels: ["native", "wechat", "link"], shareMessageTemplate: "" });
const savingSettings = ref(false);
const broadcasts = ref<Array<{ id: string; title: string; body: string; audience: string; recipients: number; channels?: string[]; externalQueued?: number; externalSkipped?: number; createdBy: string; createdAt: string; status: string; scheduledAt?: string }>>([]);
const broadcastOpen = ref(false);
const broadcastForm = reactive({ title: "", body: "", link: "", audience: "all", scheduledAt: "", templateId: "", channels: ["inapp"] });
const sendingBroadcast = ref(false);
const notificationTemplates = ref<Array<{ id: string; name: string; title: string; body: string; link: string; kind: string }>>([]);
const templateOpen = ref(false);
const templateForm = reactive({ name: "", title: "", body: "", link: "" });
const savingTemplate = ref(false);
const audits = ref<AuditLog[]>([]);
const flags = ref<FeatureFlag[]>([]);
const flagEnvironmentText = reactive<Record<string, string>>({});
const savingFlag = ref("");
const organizations = ref<Organization[]>([]);
const plans = ref<Plan[]>([]);
const consultations = ref<Consultation[]>([]);
const organizationOpen = ref(false);
const editingOrganization = ref<Organization | null>(null);
const organizationSaving = ref(false);
const bulkOrganizationsOpen = ref(false);
const bulkOrganizationsText = ref("");
const bulkOrganizationSaving = ref(false);
const organizationForm = reactive({
  name: "", code: "", contact: "", phone: "", quotaPoints: 30000, storageQuotaMb: 10240,
  planId: "education", status: "active", adminUsername: "", adminPassword: "",
});
const loading = ref(true);
const exporting = ref(false);
const exportJobOpen = ref(false);
const exportJobs = ref<ExportJob[]>([]);
const exportJobTable = ref("users");
const exportJobCreating = ref(false);
const exportJobLoading = ref(false);
const exportTable = ref<"users" | "orders" | "ledger" | "audits" | "works" | "feedback">("users");
const exportingCSV = ref(false);

async function load() {
  loading.value = true;
  try {
    const [auditData, flagData] = await Promise.all([
      api.get<AuditLog[]>("/api/admin/v1/audit"),
      api.get<FeatureFlag[]>("/api/admin/v1/system/flags"),
    ]);
    audits.value = auditData;
    flags.value = flagData.map((flag) => ({
      ...flag,
      tenantIds: flag.tenantIds ?? [],
      environments: flag.environments ?? [],
    }));
    for (const flag of flags.value) {
      flagEnvironmentText[flag.key] = flag.environments.join(", ");
    }
    if (session.can("users.read")) {
      const [orgData, consultData, planData] = await Promise.all([
        api.get<Organization[]>("/api/admin/v1/organizations"),
        api.get<Consultation[]>("/api/admin/v1/consultations"),
        api.get<Plan[]>("/api/public/v1/config/plans"),
      ]);
      organizations.value = orgData;
      consultations.value = consultData;
      plans.value = planData;
    }
  } catch (error) {
    toast.error(formatApiError(error));
  } finally {
    loading.value = false;
  }
}

function openOrganization(organization?: Organization) {
  editingOrganization.value = organization || null;
  Object.assign(organizationForm, organization ? {
    name: organization.name, code: organization.code, contact: organization.contact,
    phone: organization.phone, quotaPoints: organization.quotaPoints,
    storageQuotaMb: organization.storageQuotaMb, planId: organization.planId || "",
    status: organization.status, adminUsername: "", adminPassword: "",
  } : {
    name: "", code: "", contact: "", phone: "", quotaPoints: 30000, storageQuotaMb: 10240,
    planId: plans.value[0]?.id || "education", status: "active", adminUsername: "", adminPassword: "",
  });
  organizationOpen.value = true;
}

async function saveOrganization() {
  if (organizationSaving.value) return;
  organizationSaving.value = true;
  try {
    if (editingOrganization.value) {
      await api.patch(`/api/admin/v1/organizations/${editingOrganization.value.id}`, {
        quotaPoints: Number(organizationForm.quotaPoints),
        storageQuotaMb: Number(organizationForm.storageQuotaMb),
        planId: organizationForm.planId,
        status: organizationForm.status,
      });
      toast.success("机构套餐与额度已更新");
    } else {
      await api.post("/api/admin/v1/organizations", {
        ...organizationForm,
        quotaPoints: Number(organizationForm.quotaPoints),
        storageQuotaMb: Number(organizationForm.storageQuotaMb),
      });
      toast.success("机构与管理员账号已开通");
    }
    organizationOpen.value = false;
    await load();
  } catch (error) {
    toast.error(formatApiError(error));
  } finally {
    organizationSaving.value = false;
  }
}

function openBulkOrganizations() {
  bulkOrganizationsText.value = "";
  bulkOrganizationsOpen.value = true;
}

async function bulkCreateOrganizations() {
  if (bulkOrganizationSaving.value) return;
  const rows = bulkOrganizationsText.value
    .split(/\r?\n/)
    .map((line) => line.trim())
    .filter((line) => line && !line.startsWith("#"));
  if (!rows.length) {
    toast.error("请至少填写一行机构数据");
    return;
  }
  const payload = rows.map((line) => {
    const [name, code, contact = "", phone = "", quotaPoints = "0", storageQuotaMb = "10240", planId = "education", adminUsername = "", adminPassword = ""] = line.split(",").map((value) => value.trim());
    return { name, code, contact, phone, quotaPoints: Number(quotaPoints), storageQuotaMb: Number(storageQuotaMb), planId, adminUsername, adminPassword, status: "active" };
  });
  bulkOrganizationSaving.value = true;
  try {
    const result = await api.post<{ created: Organization[]; failed: string[] }>("/api/admin/v1/organizations/bulk", payload);
    if (result.failed.length) {
      toast.error(`开通 ${result.created.length} 个，失败 ${result.failed.length} 个：${result.failed.slice(0, 3).join("；")}`);
    } else {
      toast.success(`已批量开通 ${result.created.length} 个机构`);
      bulkOrganizationsOpen.value = false;
    }
    await load();
  } catch (error) {
    toast.error(formatApiError(error));
  } finally {
    bulkOrganizationSaving.value = false;
  }
}

async function toggleFlag(flag: FeatureFlag) {
  if (!session.can("system.write")) return;
  try {
    const updated = await api.patch<FeatureFlag>(`/api/admin/v1/system/flags/${flag.key}`, {
      enabled: !flag.enabled,
      scope: flag.scope,
      rollout: flag.rollout,
      tenantIds: flag.tenantIds,
      environments: flag.environments,
    });
    applyFlag(flag, updated);
    toast.success(updated.enabled ? "功能已开启" : "功能已关闭");
  } catch (error) {
    toast.error(formatApiError(error));
  }
}

async function saveFlagConfig(flag: FeatureFlag) {
  if (!session.can("system.write")) return;
  savingFlag.value = flag.key;
  try {
    const environments = (flagEnvironmentText[flag.key] || "")
      .split(/[,，\s]+/)
      .map((value) => value.trim())
      .filter(Boolean);
    const updated = await api.patch<FeatureFlag>(`/api/admin/v1/system/flags/${flag.key}`, {
      enabled: flag.enabled,
      scope: flag.scope,
      rollout: flag.rollout,
      tenantIds: flag.tenantIds,
      environments,
    });
    applyFlag(flag, updated);
    toast.success("灰度策略已保存");
  } catch (error) {
    toast.error(formatApiError(error));
  } finally {
    savingFlag.value = "";
  }
}

function applyFlag(flag: FeatureFlag, updated: FeatureFlag) {
  flag.enabled = updated.enabled;
  flag.scope = updated.scope;
  flag.rollout = updated.rollout;
  flag.tenantIds = updated.tenantIds ?? [];
  flag.environments = updated.environments ?? [];
  flagEnvironmentText[flag.key] = flag.environments.join(", ");
  flag.updatedAt = updated.updatedAt;
  flag.updatedBy = updated.updatedBy;
}

function scopeLabel(scope: string) {
  return ({ global: "全局", members: "会员", tenants: "指定租户", environment: "指定环境" } as Record<string, string>)[scope] || scope;
}

function targetLabel(flag: FeatureFlag) {
  if (flag.scope === "tenants") return `${flag.tenantIds.length} 个租户`;
  if (flag.scope === "environment") return flag.environments.join(" / ") || "未配置环境";
  return "全部目标";
}

async function exportData() {
  exporting.value = true;
  try {
    const data = await api.get<Record<string, unknown>>("/api/admin/v1/export");
    const blob = new Blob([JSON.stringify(data, null, 2)], { type: "application/json" });
    const url = URL.createObjectURL(blob);
    const anchor = document.createElement("a");
    anchor.href = url;
    anchor.download = `starpage-admin-export-${new Date().toISOString().slice(0, 10)}.json`;
    anchor.click();
    URL.revokeObjectURL(url);
    toast.success("数据导出已生成并下载");
  } catch (error) {
    toast.error(formatApiError(error));
  } finally {
    exporting.value = false;
  }
}

async function exportCSV() {
  exportingCSV.value = true;
  try {
    const token = localStorage.getItem("starpage.admin.accessToken") || "";
    const base = (import.meta.env.VITE_API_BASE_URL as string | undefined) ?? "";
    const response = await fetch(`${base}/api/admin/v1/export.csv?table=${exportTable.value}`, {
      headers: { Authorization: `Bearer ${token}` },
    });
    if (!response.ok) {
      toast.error("导出失败，请检查权限后重试");
      return;
    }
    const blob = await response.blob();
    const url = URL.createObjectURL(blob);
    const anchor = document.createElement("a");
    anchor.href = url;
    anchor.download = `starpage-${exportTable.value}-${new Date().toISOString().slice(0, 10)}.csv`;
    anchor.click();
    URL.revokeObjectURL(url);
    toast.success("CSV 已下载（手机号已脱敏）");
  } catch {
    toast.error("导出失败，请稍后重试");
  } finally {
    exportingCSV.value = false;
  }
}

async function openExportJobs() {
  exportJobOpen.value = true;
  await loadExportJobs();
}

async function loadExportJobs() {
  exportJobLoading.value = true;
  try {
    exportJobs.value = await api.get<ExportJob[]>("/api/admin/v1/export-jobs");
  } catch (error) {
    toast.error(formatApiError(error));
  } finally {
    exportJobLoading.value = false;
  }
}

async function createExportJob() {
  exportJobCreating.value = true;
  try {
    const job = await api.post<ExportJob>("/api/admin/v1/export-jobs", { table: exportJobTable.value });
    exportJobs.value = [job, ...exportJobs.value];
    toast.success("异步导出任务已创建");
    void pollExportJob(job.id);
  } catch (error) {
    toast.error(formatApiError(error));
  } finally {
    exportJobCreating.value = false;
  }
}

async function pollExportJob(jobID: string, attempt = 0) {
  if (!exportJobOpen.value || attempt > 30) return;
  try {
    const job = await api.get<ExportJob>(`/api/admin/v1/export-jobs/${jobID}`);
    const index = exportJobs.value.findIndex((item) => item.id === jobID);
    if (index >= 0) exportJobs.value[index] = job;
    if (job.status === "queued" || job.status === "running") {
      window.setTimeout(() => void pollExportJob(jobID, attempt + 1), 600);
    }
  } catch (error) {
    toast.error(formatApiError(error));
  }
}

async function downloadExportJob(job: ExportJob) {
  if (job.status !== "succeeded") return;
  try {
    const token = localStorage.getItem(TOKEN_KEY) || "";
    const response = await fetch(`${API_BASE_URL}/api/admin/v1/export-jobs/${job.id}/download`, {
      headers: { Authorization: `Bearer ${token}` },
    });
    if (!response.ok) {
      toast.error("导出产物下载失败");
      return;
    }
    const blob = await response.blob();
    const url = URL.createObjectURL(blob);
    const anchor = document.createElement("a");
    anchor.href = url;
    anchor.download = job.fileName || `starpage-${job.table}.csv`;
    anchor.click();
    URL.revokeObjectURL(url);
  } catch {
    toast.error("导出产物下载失败");
  }
}

function exportJobStatusLabel(status: ExportJob["status"]) {
  return { queued: "排队中", running: "生成中", succeeded: "已完成", failed: "失败" }[status];
}

function bytes(value: number) {
  if (value < 1024) return `${value} B`;
  if (value < 1024 * 1024) return `${(value / 1024).toFixed(0)} KB`;
  return `${(value / (1024 * 1024)).toFixed(1)} MB`;
}

async function loadSettings() {
  try {
    Object.assign(siteSettings, await api.get<typeof siteSettings>("/api/admin/v1/system/settings"));
  } catch (error) {
    toast.error(formatApiError(error));
  }
}

async function saveSettings() {
  savingSettings.value = true;
  try {
    Object.assign(siteSettings, await api.patch<typeof siteSettings>("/api/admin/v1/system/settings", siteSettings));
    toast.success("站点配置已保存");
  } catch (error) {
    toast.error(formatApiError(error));
  } finally {
    savingSettings.value = false;
  }
}

async function loadBroadcasts() {
  try {
    const [broadcastData, templateData] = await Promise.all([
      api.get<typeof broadcasts.value>("/api/admin/v1/notifications/broadcasts"),
      api.get<typeof notificationTemplates.value>("/api/admin/v1/notifications/templates"),
    ]);
    broadcasts.value = broadcastData;
    notificationTemplates.value = templateData;
  } catch (error) {
    toast.error(formatApiError(error));
  }
}

function openBroadcast() {
  broadcastForm.title = "";
  broadcastForm.body = "";
  broadcastForm.link = "";
  broadcastForm.audience = "all";
  broadcastForm.scheduledAt = "";
  broadcastForm.templateId = "";
  broadcastForm.channels = ["inapp"];
  broadcastOpen.value = true;
}

function applyTemplate(templateID: string) {
  broadcastForm.templateId = templateID;
  const template = notificationTemplates.value.find((item) => item.id === templateID);
  if (!template) return;
  broadcastForm.title = template.title;
  broadcastForm.body = template.body;
  broadcastForm.link = template.link;
}

function openTemplate() {
  templateForm.name = "";
  templateForm.title = "";
  templateForm.body = "";
  templateForm.link = "";
  templateOpen.value = true;
}

async function saveTemplate() {
  if (!templateForm.name.trim() || !templateForm.title.trim() || !templateForm.body.trim()) {
    toast.error("请填写模板名称、标题和内容");
    return;
  }
  savingTemplate.value = true;
  try {
    await api.post("/api/admin/v1/notifications/templates", templateForm);
    toast.success("通知模板已保存");
    templateOpen.value = false;
    await loadBroadcasts();
  } catch (error) {
    toast.error(formatApiError(error));
  } finally {
    savingTemplate.value = false;
  }
}

async function cancelBroadcast(broadcastID: string) {
  const reason = window.prompt("请输入取消原因", "活动延期");
  if (reason === null || !reason.trim()) return;
  try {
    await api.post(`/api/admin/v1/notifications/broadcasts/${broadcastID}/cancel`, { reason });
    toast.success("定时通知已取消");
    await loadBroadcasts();
  } catch (error) {
    toast.error(formatApiError(error));
  }
}

async function sendBroadcast() {
  if (!broadcastForm.title.trim() || !broadcastForm.body.trim()) {
    toast.error("请填写通知标题和内容");
    return;
  }
  sendingBroadcast.value = true;
  try {
    const result = await api.post<{ recipients: number; status: string; externalQueued?: number; externalSkipped?: number }>("/api/admin/v1/notifications/broadcast", {
      ...broadcastForm,
      scheduledAt: broadcastForm.scheduledAt ? new Date(broadcastForm.scheduledAt).toISOString() : "",
    });
    const external = result.externalQueued ? `，另已排队 ${result.externalQueued} 条外部消息` : "";
    const skipped = result.externalSkipped ? `，跳过 ${result.externalSkipped} 条缺少地址的消息` : "";
    toast.success(result.status === "scheduled" ? "定时通知已排期" : `通知已发送给 ${result.recipients} 位用户${external}${skipped}`);
    broadcastOpen.value = false;
    await loadBroadcasts();
  } catch (error) {
    toast.error(formatApiError(error));
  } finally {
    sendingBroadcast.value = false;
  }
}

function switchTab(tab: typeof activeTab.value) {
  activeTab.value = tab;
  if (tab === "notifications") void loadBroadcasts();
  if (tab === "settings") void loadSettings();
}

function date(value: string) {
  return new Intl.DateTimeFormat("zh-CN", { month: "short", day: "numeric", hour: "2-digit", minute: "2-digit" }).format(new Date(value));
}

function statusLabel(value: string) {
  return { new: "新线索", contacted: "已联系", active: "启用", disabled: "停用" }[value] || value;
}

onMounted(load);
</script>

<template>
  <div class="admin-system-view">
    <div class="admin-page-head"><div><p class="admin-eyebrow">GOVERNANCE & AUDIT</p><h2>系统与审计</h2><p>审计日志、功能开关、机构租户与教育咨询线索。危险操作始终保留操作者、对象和原因。</p></div><div class="admin-head-actions"><label v-if="session.can('data.export')" class="admin-select compact"><select v-model="exportTable"><option value="users">用户</option><option value="orders">订单</option><option value="ledger">积分流水</option><option value="audits">审计日志</option><option value="works">作品明细</option><option value="feedback">客服反馈</option></select></label><button v-if="session.can('data.export')" class="admin-secondary" :disabled="exportingCSV" @click="exportCSV"><AdminIcon name="download" :size="15" /> {{ exportingCSV ? "导出中…" : "导出 CSV" }}</button><button v-if="session.can('data.export')" class="admin-secondary" @click="openExportJobs"><AdminIcon name="clock" :size="15" /> 异步导出</button><button v-if="session.can('data.export')" class="admin-primary" :disabled="exporting" @click="exportData"><AdminIcon name="download" :size="15" /> {{ exporting ? "导出中…" : "导出数据" }}</button></div></div>
    <div class="system-health-strip"><div><span class="health-ring"><i /></span><strong>平台服务正常</strong><small>API、任务队列与渲染 Worker 健康</small></div><div><span>环境</span><strong>Demo</strong></div><div><span>管理员</span><strong>{{ session.displayName }} · {{ session.roleName }}</strong></div><div><span>权限范围</span><strong>{{ session.permissions.includes("*") ? "全部" : session.permissions.length + " 项" }}</strong></div></div>
    <div class="admin-main-tabs"><button :class="{ active: activeTab === 'audit' }" @click="switchTab('audit')">审计日志</button><button :class="{ active: activeTab === 'flags' }" @click="switchTab('flags')">功能开关</button><button :class="{ active: activeTab === 'settings' }" @click="switchTab('settings')">站点配置</button><button :class="{ active: activeTab === 'notifications' }" @click="switchTab('notifications')">消息通知</button><button :class="{ active: activeTab === 'organizations' }" @click="switchTab('organizations')">学校与机构</button><button :class="{ active: activeTab === 'consultations' }" @click="switchTab('consultations')">教育咨询</button></div>

    <section v-if="activeTab === 'audit'" class="admin-panel">
      <div class="admin-panel-head"><div><p class="admin-eyebrow">AUDIT LOG</p><h3>最近操作</h3></div><span class="admin-security-note"><AdminIcon name="shield" :size="14" /> 审计日志只追加</span></div>
      <div v-if="loading" class="admin-table-loading"><div v-for="i in 6" :key="i" class="skeleton" /></div>
      <div v-else class="admin-table-wrap"><table class="admin-table"><thead><tr><th>操作</th><th>操作者</th><th>对象</th><th>摘要</th><th>变更</th><th>IP / 请求</th><th>时间</th></tr></thead><tbody><tr v-for="audit in audits" :key="audit.id"><td><code>{{ audit.action }}</code></td><td><div class="table-stack"><strong>{{ audit.actorName }}</strong><small>{{ audit.actorType }}</small></div></td><td>{{ audit.resourceType }} / {{ audit.resourceId }}</td><td>{{ audit.summary }}</td><td><details v-if="audit.before || audit.after" class="audit-diff"><summary>查看前后值</summary><div><span>变更前</span><code>{{ JSON.stringify(audit.before || {}) }}</code></div><div><span>变更后</span><code>{{ JSON.stringify(audit.after || {}) }}</code></div></details><span v-else>—</span></td><td><div class="table-stack"><strong>{{ audit.ip || "—" }}</strong><small>{{ audit.requestId || "无请求 ID" }}</small></div></td><td>{{ date(audit.createdAt) }}</td></tr></tbody></table></div>
    </section>

    <section v-else-if="activeTab === 'flags'" class="flag-grid">
      <article v-for="flag in flags" :key="flag.key" class="flag-card">
        <div class="flag-card-head"><span class="flag-icon"><AdminIcon name="flag" :size="18" /></span><label class="admin-switch"><input :checked="flag.enabled" type="checkbox" :disabled="!session.can('system.write')" @change="toggleFlag(flag)" /><i /></label></div>
        <h3>{{ flag.name }}</h3><p>{{ flag.description }}</p><div class="flag-meta"><code>{{ flag.key }}</code><span>{{ scopeLabel(flag.scope) }} · {{ flag.rollout }}%</span></div><div class="flag-target">{{ targetLabel(flag) }}</div>
        <details class="flag-config">
          <summary>灰度策略</summary>
          <div class="flag-config-grid">
            <label class="admin-field"><span>作用域</span><select v-model="flag.scope" :disabled="!session.can('system.write')"><option value="global">全局</option><option value="members">会员</option><option value="tenants">指定租户</option><option value="environment">指定环境</option></select></label>
            <label class="admin-field"><span>灰度比例</span><input v-model.number="flag.rollout" type="number" min="0" max="100" :disabled="!session.can('system.write')" /></label>
          </div>
          <div v-if="flag.scope === 'tenants'" class="flag-target-list">
            <p>选择可访问该功能的机构；用户必须属于至少一个所选租户。</p>
            <label v-for="org in organizations" :key="org.id" class="flag-target-option"><input v-model="flag.tenantIds" type="checkbox" :value="org.id" :disabled="!session.can('system.write')" /><span>{{ org.name }}<small>{{ org.code }}</small></span></label>
            <span v-if="!organizations.length" class="flag-target-empty">当前账号无法加载机构列表</span>
          </div>
          <label v-if="flag.scope === 'environment'" class="admin-field"><span>环境代码</span><input v-model="flagEnvironmentText[flag.key]" :disabled="!session.can('system.write')" placeholder="test, staging, production" /><small>多个环境用逗号分隔，当前部署环境由 APP_ENV 决定。</small></label>
          <button v-if="session.can('system.write')" class="admin-secondary flag-save" :disabled="savingFlag === flag.key" @click="saveFlagConfig(flag)">{{ savingFlag === flag.key ? "保存中…" : "保存策略" }}</button>
        </details>
        <div class="flag-updated">更新于 {{ date(flag.updatedAt) }} · {{ flag.updatedBy }}</div>
      </article>
    </section>

    <section v-else-if="activeTab === 'settings'" class="admin-panel">
      <div class="admin-panel-head"><div><p class="admin-eyebrow">SITE CONFIGURATION</p><h3>站点配置</h3><p>站点名称、客服信息、上传上限、注册开关与维护模式；密钥与数据库地址仍只从环境变量注入。</p></div><button v-if="session.can('system.write')" class="admin-primary" :disabled="savingSettings" @click="saveSettings">{{ savingSettings ? "保存中…" : "保存配置" }}</button></div>
      <div class="admin-form-grid"><label class="admin-field"><span>站点名称</span><input v-model="siteSettings.siteName" maxlength="40" /></label><label class="admin-field"><span>协议版本</span><input v-model="siteSettings.agreementVersion" maxlength="20" /></label><label class="admin-field"><span>客服邮箱</span><input v-model="siteSettings.supportEmail" type="email" /></label><label class="admin-field"><span>客服电话</span><input v-model="siteSettings.supportPhone" maxlength="30" /></label><label class="admin-field"><span>ICP 备案号</span><input v-model="siteSettings.icpNumber" maxlength="60" /></label><label class="admin-field"><span>上传上限（MB）</span><input v-model.number="siteSettings.uploadMaxMb" type="number" min="1" max="100" /></label><label class="admin-field"><span>积分有效期（天）</span><input v-model.number="siteSettings.pointsValidityDays" type="number" min="0" max="3650" /><small>0 表示不过期；新发放积分按此期限创建批次。</small></label><label class="admin-field full"><span>开放支付方式</span><div class="settings-option-row"><label v-for="method in ['wechat', 'alipay']" :key="method"><input v-model="siteSettings.paymentMethods" type="checkbox" :value="method" />{{ method === "wechat" ? "微信支付" : "支付宝" }}</label></div><small>关闭的方式会立即拒绝新订单；已完成订单不受影响。商户密钥仍只从环境变量注入。</small></label><label class="admin-field full"><span>支付提示文案</span><input v-model="siteSettings.paymentNotice" maxlength="200" /></label></div>
      <div class="admin-toggle-row"><span><strong>开放注册</strong><small>关闭后新用户无法注册，登录不受影响</small></span><label class="admin-switch"><input v-model="siteSettings.allowRegistration" type="checkbox" /><i /></label></div>
      <div class="admin-toggle-row"><span><strong>维护模式</strong><small>阻断用户写请求，后台、健康检查与公开只读保持可用</small></span><label class="admin-switch"><input v-model="siteSettings.maintenanceMode" type="checkbox" /><i /></label></div>
      <label class="admin-field full"><span>维护提示文案</span><input v-model="siteSettings.maintenanceNotice" maxlength="200" /></label>
      <div class="admin-toggle-row"><span><strong>公开分享</strong><small>控制阅读页是否展示分享入口；不改变作品公开权限</small></span><label class="admin-switch"><input v-model="siteSettings.shareEnabled" type="checkbox" /><i /></label></div>
      <div class="admin-form-grid"><label class="admin-field full"><span>分享渠道</span><div class="settings-option-row"><label v-for="channel in ['native', 'wechat', 'weibo', 'link']" :key="channel"><input v-model="siteSettings.shareChannels" type="checkbox" :value="channel" />{{ channel === "native" ? "系统分享" : channel === "wechat" ? "微信" : channel === "weibo" ? "微博" : "复制链接" }}</label></div></label><label class="admin-field full"><span>分享文案模板</span><input v-model="siteSettings.shareMessageTemplate" maxlength="200" /><small>可使用 <code>&#123;&#123;title&#125;&#125;</code> 与 <code>&#123;&#123;author&#125;&#125;</code> 变量。</small></label></div>
      <div class="admin-warning"><AdminIcon name="shield" :size="15" /><span>保存会写入审计日志（含变更前后值）。</span></div>
    </section>

    <section v-else-if="activeTab === 'notifications'" class="admin-panel">
      <div class="admin-panel-head"><div><p class="admin-eyebrow">MESSAGING</p><h3>消息通知</h3><p>站内信必达，并可按已配置的短信、邮件与微信模板消息队列投递；支持模板与定时发送。</p></div><div class="admin-head-actions"><button v-if="session.can('notifications.write')" class="admin-secondary" @click="openTemplate"><AdminIcon name="plus" :size="15" /> 新建模板</button><button v-if="session.can('notifications.write')" class="admin-primary" @click="openBroadcast"><AdminIcon name="plus" :size="15" /> 新建通知</button></div></div>
      <div v-if="notificationTemplates.length" class="notification-template-strip"><span>模板</span><button v-for="template in notificationTemplates" :key="template.id" class="admin-secondary small" @click="openBroadcast(); applyTemplate(template.id)">{{ template.name }}</button></div>
      <div v-if="broadcasts.length" class="feedback-admin-list broadcast-list"><article v-for="item in broadcasts" :key="item.id"><span class="feedback-admin-icon"><AdminIcon name="cms" :size="18" /></span><div><div class="feedback-meta"><strong>{{ item.title }}</strong><span class="role-badge">{{ item.audience }}</span><span class="admin-status" :class="item.status === 'sent' ? 'approved' : item.status === 'scheduled' ? 'pending' : item.status === 'canceled' ? 'rejected' : 'disabled'">{{ item.status === "sent" ? "已发送" : item.status === "scheduled" ? "定时中" : item.status === "canceled" ? "已取消" : item.status }}</span><small>{{ item.recipients }} 人 · {{ date(item.createdAt) }}</small></div><p>{{ item.body }}</p><small>渠道：{{ (item.channels || ["inapp"]).map((channel) => channel === "inapp" ? "站内信" : channel === "sms" ? "短信" : channel === "email" ? "邮件" : "微信").join(" / ") }}<template v-if="item.externalQueued"> · 外部排队 {{ item.externalQueued }}</template><template v-if="item.externalSkipped"> · 跳过 {{ item.externalSkipped }}</template> · 发送人：{{ item.createdBy }}<template v-if="item.scheduledAt"> · 计划 {{ date(item.scheduledAt) }}</template></small></div><button v-if="item.status === 'scheduled' && session.can('notifications.write')" class="admin-text-btn danger" @click="cancelBroadcast(item.id)">取消</button></article></div>
      <div v-else class="admin-empty"><AdminIcon name="cms" :size="26" /><strong>还没有发送记录</strong><p>新建通知后会在这里保留发送范围与人数。</p></div>
    </section>

    <section v-else-if="activeTab === 'organizations'" class="admin-panel">
      <div class="admin-panel-head"><div><p class="admin-eyebrow">TENANTS</p><h3>学校与机构</h3></div><div class="admin-head-actions"><button v-if="session.can('users.write')" class="admin-secondary small" @click="openBulkOrganizations">批量开通</button><button v-if="session.can('users.write')" class="admin-primary small" @click="openOrganization()">新增机构</button><span class="admin-result-count">{{ organizations.length }} 个租户</span></div></div>
      <div class="admin-table-wrap"><table class="admin-table"><thead><tr><th>机构</th><th>编码</th><th>联系人</th><th>套餐</th><th>积分额度</th><th>存储</th><th>状态</th><th>开通时间</th><th>操作</th></tr></thead><tbody><tr v-for="org in organizations" :key="org.id"><td><div class="table-org"><span :style="{ background: org.brandColor }">{{ org.name.slice(0, 1) }}</span><strong>{{ org.name }}</strong></div></td><td><code>{{ org.code }}</code></td><td>{{ org.contact }} · {{ org.phone }}</td><td><div class="table-stack"><strong>{{ org.planName || "未绑定" }}</strong><small v-if="org.planExpiresAt">至 {{ date(org.planExpiresAt) }}</small></div></td><td>{{ org.quotaPoints.toLocaleString() }}<small class="table-inline-muted"> / 已用 {{ org.usedPoints.toLocaleString() }}</small></td><td>{{ org.storageQuotaMb.toLocaleString() }} MB</td><td><span class="admin-status" :class="org.status">{{ statusLabel(org.status) }}</span></td><td>{{ date(org.createdAt) }}</td><td><button v-if="session.can('users.write')" class="admin-secondary small" @click="openOrganization(org)">配置</button></td></tr></tbody></table></div>
    </section>

    <section v-else class="consultation-grid">
      <article v-for="item in consultations" :key="item.id" class="consultation-card"><div class="consultation-head"><span class="consultation-icon"><AdminIcon name="building" :size="19" /></span><span class="admin-status" :class="item.status">{{ statusLabel(item.status) }}</span></div><h3>{{ item.school }}</h3><p>{{ item.needs }}</p><div class="consultation-foot"><span>{{ item.contact }}</span><span>{{ item.phone }}</span><small>{{ date(item.createdAt) }}</small></div></article>
      <div v-if="!consultations.length" class="admin-empty"><AdminIcon name="building" :size="26" /><strong>暂无教育咨询线索</strong><p>来自教育公开页的学校咨询会出现在这里。</p></div>
    </section>

    <AdminModal :open="exportJobOpen" title="异步数据导出" subtitle="BACKGROUND EXPORT JOBS" width="720px" @close="exportJobOpen = false">
      <div class="admin-head-actions export-job-actions"><label class="admin-select compact"><select v-model="exportJobTable"><option value="users">用户</option><option value="orders">订单</option><option value="ledger">积分流水</option><option value="audits">审计</option><option value="works">作品</option><option value="feedback">反馈</option></select></label><button class="admin-primary" :disabled="exportJobCreating" @click="createExportJob">{{ exportJobCreating ? "创建中…" : "创建导出任务" }}</button><button class="admin-secondary" :disabled="exportJobLoading" @click="loadExportJobs">刷新</button></div>
      <div v-if="exportJobs.length" class="admin-table-wrap export-job-table"><table class="admin-table"><thead><tr><th>任务</th><th>类型</th><th>状态</th><th>产物</th><th>创建</th><th>操作</th></tr></thead><tbody><tr v-for="job in exportJobs" :key="job.id"><td><code>{{ job.id }}</code></td><td>{{ job.table }}</td><td><span class="admin-status" :class="job.status === 'succeeded' ? 'approved' : job.status === 'failed' ? 'rejected' : 'pending'">{{ exportJobStatusLabel(job.status) }}</span><small v-if="job.error" class="export-job-error">{{ job.error }}</small></td><td><div v-if="job.status === 'succeeded'" class="table-stack"><strong>{{ job.fileName }}</strong><small>{{ bytes(job.size) }}</small><small v-if="job.archiveUrl" class="table-inline-muted">已归档到对象存储</small></div><span v-else>—</span></td><td>{{ date(job.createdAt) }}<small class="table-inline-muted"> · {{ job.createdBy }}</small></td><td><div class="moderation-actions"><button v-if="job.status === 'succeeded'" class="admin-secondary small" @click="downloadExportJob(job)">下载</button><a v-if="job.archiveUrl" class="admin-text-btn" :href="job.archiveUrl" target="_blank" rel="noopener">归档地址</a><span v-if="job.status !== 'succeeded' && !job.archiveUrl">—</span></div></td></tr></tbody></table></div>
      <div v-else class="admin-empty"><AdminIcon name="file" :size="26" /><strong>暂无异步导出任务</strong><p>选择数据类型后创建任务，导出完成后可下载 CSV 产物。</p></div>
      <div class="admin-warning"><AdminIcon name="shield" :size="15" /><span>异步任务由后台生成，产物 24 小时有效；创建、完成和下载操作均保留审计依据。</span></div>
    </AdminModal>

    <AdminModal :open="organizationOpen" :title="editingOrganization ? '配置机构' : '开通新机构'" subtitle="TENANT PROVISIONING" width="620px" @close="organizationOpen = false">
      <div class="admin-form-grid">
        <label class="admin-field"><span>机构名称</span><input v-model="organizationForm.name" maxlength="80" :disabled="Boolean(editingOrganization)" /></label>
        <label class="admin-field"><span>机构编码</span><input v-model="organizationForm.code" maxlength="20" :disabled="Boolean(editingOrganization)" placeholder="例如 XHXX" /></label>
        <label class="admin-field"><span>联系人</span><input v-model="organizationForm.contact" maxlength="30" /></label>
        <label class="admin-field"><span>联系电话</span><input v-model="organizationForm.phone" maxlength="20" /></label>
        <label class="admin-field"><span>套餐</span><select v-model="organizationForm.planId"><option value="">不绑定套餐</option><option v-for="plan in plans" :key="plan.id" :value="plan.id">{{ plan.name }} · {{ plan.period }}</option></select></label>
        <label class="admin-field"><span>状态</span><select v-model="organizationForm.status"><option value="active">启用</option><option value="disabled">停用</option></select></label>
        <label class="admin-field"><span>年度积分额度</span><input v-model.number="organizationForm.quotaPoints" type="number" min="0" /></label>
        <label class="admin-field"><span>存储额度（MB）</span><input v-model.number="organizationForm.storageQuotaMb" type="number" min="1" max="1048576" /></label>
        <template v-if="!editingOrganization">
          <label class="admin-field"><span>机构管理员账号</span><input v-model="organizationForm.adminUsername" maxlength="32" placeholder="小写字母、数字、_、" /></label>
          <label class="admin-field"><span>初始密码</span><input v-model="organizationForm.adminPassword" type="password" minlength="8" placeholder="至少 8 个字符" /></label>
        </template>
      </div>
      <div class="admin-warning"><AdminIcon name="shield" :size="15" /><span>{{ editingOrganization ? "额度不得低于已使用积分；套餐变更会重新计算有效期并写入审计。" : "开通后机构管理员使用机构编码 + 账号 + 密码登录独立机构端，新建机构不能查看其他租户数据。" }}</span></div>
      <template #footer><button class="admin-secondary" @click="organizationOpen = false">取消</button><button class="admin-primary" :disabled="organizationSaving" @click="saveOrganization">{{ organizationSaving ? "保存中…" : editingOrganization ? "保存配置" : "开通机构" }}</button></template>
    </AdminModal>

    <AdminModal :open="bulkOrganizationsOpen" title="批量开通机构" subtitle="BULK TENANT ONBOARDING" width="760px" @close="bulkOrganizationsOpen = false">
      <div class="admin-form-grid"><label class="admin-field full"><span>每行一个机构（逗号分隔）</span><textarea v-model="bulkOrganizationsText" rows="8" placeholder="机构名称,编码,联系人,手机号,积分额度,存储MB,套餐ID,管理员账号,初始密码&#10;临海实验小学,LHSY,林老师,13700009999,30000,10240,education,lhsyadmin,Lhsy@2026" /></label></div>
      <div class="admin-warning"><AdminIcon name="shield" :size="15" /><span>逐行创建并返回失败明细；编码或管理员账号冲突不会覆盖现有租户。套餐 ID 可参考：{{ plans.map((plan) => plan.id).join(" / ") }}。</span></div>
      <template #footer><button class="admin-secondary" @click="bulkOrganizationsOpen = false">取消</button><button class="admin-primary" :disabled="bulkOrganizationSaving" @click="bulkCreateOrganizations">{{ bulkOrganizationSaving ? "开通中…" : "批量开通" }}</button></template>
    </AdminModal>

    <AdminModal :open="broadcastOpen" title="发送通知" subtitle="MESSAGE BROADCAST" width="600px" @close="broadcastOpen = false">
      <div class="admin-form-grid"><label v-if="notificationTemplates.length" class="admin-field full"><span>使用模板</span><select v-model="broadcastForm.templateId" @change="applyTemplate(broadcastForm.templateId)"><option value="">不使用模板</option><option v-for="template in notificationTemplates" :key="template.id" :value="template.id">{{ template.name }}</option></select></label><label class="admin-field full"><span>通知标题</span><input v-model="broadcastForm.title" maxlength="60" /></label><label class="admin-field full"><span>通知内容</span><textarea v-model="broadcastForm.body" rows="4" maxlength="500" /></label><label class="admin-field"><span>发送范围</span><select v-model="broadcastForm.audience"><option value="all">全部用户</option><option value="active">活跃用户</option><option value="members">会员</option><option value="selected">指定用户（API）</option></select></label><label class="admin-field"><span>站内链接</span><input v-model="broadcastForm.link" placeholder="/blog" /></label><label class="admin-field full"><span>定时发送（可选）</span><input v-model="broadcastForm.scheduledAt" type="datetime-local" /></label><label class="admin-field full"><span>投递渠道</span><div class="settings-option-row"><label v-for="channel in ['inapp', 'sms', 'email', 'wechat']" :key="channel"><input v-model="broadcastForm.channels" type="checkbox" :value="channel" :disabled="channel === 'inapp'" />{{ channel === "inapp" ? "站内信（必选）" : channel === "sms" ? "短信" : channel === "email" ? "邮件" : "微信模板" }}</label></div><small>短信、邮件与微信必须先在服务端配置对应通道；缺少手机号或邮箱的接收人会跳过并计数。</small></label></div>
      <div class="admin-warning"><AdminIcon name="shield" :size="15" /><span>发送会写入每位用户的站内信并记录审计日志；外部消息进入有界后台队列，不阻塞请求。</span></div>
      <template #footer><button class="admin-secondary" @click="broadcastOpen = false">取消</button><button class="admin-primary" :disabled="sendingBroadcast" @click="sendBroadcast">{{ sendingBroadcast ? "发送中…" : "发送通知" }}</button></template>
    </AdminModal>

    <AdminModal :open="templateOpen" title="新建通知模板" subtitle="MESSAGE TEMPLATE" width="540px" @close="templateOpen = false">
      <div class="admin-form-grid"><label class="admin-field full"><span>模板名称</span><input v-model="templateForm.name" maxlength="40" /></label><label class="admin-field full"><span>通知标题</span><input v-model="templateForm.title" maxlength="60" /></label><label class="admin-field full"><span>通知内容</span><textarea v-model="templateForm.body" rows="4" maxlength="500" /></label><label class="admin-field full"><span>站内链接</span><input v-model="templateForm.link" placeholder="/activities" /></label></div>
      <div class="admin-warning"><AdminIcon name="shield" :size="15" /><span>模板只保存文案与站内链接，不会自动发送；使用模板时仍会重新校验内容和范围。</span></div>
      <template #footer><button class="admin-secondary" @click="templateOpen = false">取消</button><button class="admin-primary" :disabled="savingTemplate" @click="saveTemplate">{{ savingTemplate ? "保存中…" : "保存模板" }}</button></template>
    </AdminModal>
  </div>
</template>
