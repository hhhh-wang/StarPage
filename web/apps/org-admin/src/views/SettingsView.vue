<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, reactive, ref, watch } from "vue";
import { onBeforeRouteLeave } from "vue-router";
import { ApiError, formatApiError } from "@starpage/api-client";
import OrgIcon from "../components/OrgIcon.vue";
import OrgModal from "../components/OrgModal.vue";
import { api } from "../lib/api";
import { useOrgSession } from "../stores/session";
import { useOrgToast } from "../stores/toast";
import type { AuditLog, Organization } from "../types";
import { blankSettings, clearRecovery, copy, displayDate, readAudits, readOrganization, readProfile, readRecovery, sameSettings, settingsDraft, settingsInput, storeRecovery } from "./settings/model";
import type { SettingsDraft, SettingsRecovery } from "./settings/model";
import "./settings/settings.css";

const session = useOrgSession(), toast = useOrgToast();
const organization = ref<Organization | null>(null), audits = ref<AuditLog[]>([]), remoteOrganization = ref<Organization | null>(null);
const loading = ref(false), auditLoading = ref(false), saving = ref(false), checking = ref(false);
const profileError = ref(""), auditError = ref(""), saveError = ref(""), saveMessage = ref(""), checkError = ref(""), storageError = ref("");
const activeTab = ref<"settings" | "audit" | "access">("settings"), query = ref(""), page = ref(1);
const form = reactive(blankSettings()), baseline = ref("");
const confirmOpen = ref(false), confirmation = ref<{ draft: SettingsDraft; version: string } | null>(null);
const resolution = ref<(SettingsRecovery & { draft?: SettingsDraft }) | null>(null);
const discardOpen = ref(false), discardKind = ref<"route" | "reload">("route");
let readVersion = 0, auditVersion = 0, writeVersion = 0, checkVersion = 0, disposed = false;
let resolveLeave: ((value: boolean) => void) | null = null;
const canWrite = computed(() => session.can("settings.write"));
const canAudit = computed(() => session.can("audit.read"));
const canRead = computed(() => session.signedIn && !!session.organization?.id && !!session.admin?.id && (canWrite.value || canAudit.value));
const dirty = computed(() => !!organization.value && baseline.value !== JSON.stringify(form));
const locked = computed(() => saving.value || checking.value || !!resolution.value || !!storageError.value);
const canResolve = computed(() => !!remoteOrganization.value && !!resolution.value && (resolution.value.kind === "conflict" || remoteOrganization.value.updatedAt !== resolution.value.oldVersion));
const brand = computed(() => /^#[0-9a-fA-F]{6}$/.test(form.brandColor) ? form.brandColor : "#2e6b56");
const filteredAudits = computed(() => audits.value.filter(row => `${row.action} ${row.actorName} ${row.summary} ${row.resourceId}`.toLowerCase().includes(query.value.trim().toLowerCase())));
const auditPages = computed(() => Math.max(1, Math.ceil(filteredAudits.value.length / 20)));
const visibleAudits = computed(() => filteredAudits.value.slice((page.value - 1) * 20, page.value * 20));
function identity() { return `${session.organization?.id || ""}:${session.admin?.id || ""}:${session.admin?.role || ""}:${session.generation}:${[...session.permissions].sort().join(",")}`; }
function current(value: string) { return !disposed && canRead.value && identity() === value; }
function adopt(value: Organization) { organization.value = copy(value); session.organization = copy(value); Object.assign(form, settingsDraft(value)); baseline.value = JSON.stringify(form); }
function restoreResolution() {
  if (!canRead.value) return;
  try { resolution.value = readRecovery(session.organization!.id, session.admin!.id); }
  catch (error) { storageError.value = formatApiError(error); }
}
function finishResolution() { clearRecovery(session.organization!.id, session.admin!.id); resolution.value = null; remoteOrganization.value = null; checkError.value = ""; }
async function loadProfile() {
  if (!canRead.value || saving.value || checking.value) return;
  const key = identity(), version = ++readVersion; loading.value = true; profileError.value = "";
  try {
    const raw = await api.get<unknown>("/api/org/v1/auth/me");
    if (!current(key) || version !== readVersion) return;
    const profile = readProfile(raw, session.organization!.id, session.admin!.id);
    if (!dirty.value && !resolution.value) adopt(profile.organization);
    else { organization.value = copy(profile.organization); session.organization = copy(profile.organization); }
  } catch (failure) { if (current(key) && version === readVersion) profileError.value = formatApiError(failure); }
  finally { if (current(key) && version === readVersion) loading.value = false; }
}
async function loadAudits() {
  if (!canAudit.value || !canRead.value) return;
  const key = identity(), version = ++auditVersion; auditLoading.value = true; auditError.value = "";
  try {
    const raw = await api.get<unknown>("/api/org/v1/audit");
    if (!current(key) || version !== auditVersion || !canAudit.value) return;
    audits.value = readAudits(raw, session.organization!.id); page.value = Math.min(page.value, auditPages.value);
  } catch (failure) { if (current(key) && version === auditVersion) auditError.value = formatApiError(failure); }
  finally { if (current(key) && version === auditVersion) auditLoading.value = false; }
}
function requestSave() {
  if (!canWrite.value || locked.value || confirmOpen.value || !organization.value || loading.value || profileError.value) return;
  saveError.value = ""; saveMessage.value = "";
  try { const draft = settingsInput(form); confirmation.value = { draft: copy(draft), version: organization.value.updatedAt }; confirmOpen.value = true; }
  catch (failure) { saveError.value = formatApiError(failure); }
}
function closeConfirmation() { if (!saving.value) { confirmOpen.value = false; confirmation.value = null; } }
async function confirmSave() {
  const plan = confirmation.value;
  if (!plan || !confirmOpen.value || !canWrite.value || locked.value) return;
  const key = identity(), version = ++writeVersion;
  const pending: SettingsRecovery = { organizationId: session.organization!.id, actorId: session.admin!.id, oldVersion: plan.version, kind: "unknown" };
  try { storeRecovery(pending); } catch { saveError.value = "无法保存本次设置进度，请先刷新核对。"; return; }
  saving.value = true; ++readVersion; loading.value = false; saveError.value = "";
  try {
    const raw = await api.patch<unknown>("/api/org/v1/settings", { ...copy(plan.draft), expectedUpdatedAt: plan.version });
    if (!current(key) || version !== writeVersion || !canWrite.value) return;
    const updated = readOrganization(raw, pending.organizationId);
    finishResolution(); adopt(updated); confirmOpen.value = false; confirmation.value = null; saveMessage.value = "机构设置已保存。"; toast.success(saveMessage.value);
    void loadAudits();
  } catch (failure) {
    if (!current(key) || version !== writeVersion) return;
    confirmOpen.value = false; confirmation.value = null; saveError.value = formatApiError(failure);
    if (failure instanceof ApiError && failure.status === 409) { pending.kind = "conflict"; resolution.value = { ...pending, draft: copy(plan.draft) }; storeRecovery(pending); }
    else if (failure instanceof ApiError && !failure.commitUnconfirmed && failure.status >= 400 && failure.status < 500 && failure.status !== 408) { clearRecovery(pending.organizationId, pending.actorId); }
    else { resolution.value = { ...pending, draft: copy(plan.draft) }; checkError.value = "设置结果尚未确认，请先查询当前资料，确认前不能再次保存。"; }
  } finally { if (current(key) && version === writeVersion) saving.value = false; }
}
async function checkSettings() {
  const pending = resolution.value;
  if (!pending || !canWrite.value || saving.value || checking.value) return;
  const key = identity(), version = ++checkVersion; checking.value = true; checkError.value = "";
  try {
    const raw = await api.get<unknown>("/api/org/v1/auth/me");
    if (!current(key) || version !== checkVersion) return;
    const profile = readProfile(raw, pending.organizationId, pending.actorId);
    remoteOrganization.value = copy(profile.organization);
    if (pending.kind === "unknown" && pending.draft && profile.organization.updatedAt !== pending.oldVersion && sameSettings(profile.organization, pending.draft)) {
      finishResolution(); adopt(profile.organization); saveError.value = ""; saveMessage.value = "已确认机构设置保存成功。"; toast.success(saveMessage.value);
    } else if (!canResolve.value) checkError.value = "当前版本尚未变化，结果仍待确认。请稍后再次查询。";
  } catch (failure) { if (current(key) && version === checkVersion) checkError.value = formatApiError(failure); }
  finally { if (current(key) && version === checkVersion) checking.value = false; }
}
function useLatest() { if (!canResolve.value || checking.value || saving.value) return; const latest = copy(remoteOrganization.value!); finishResolution(); adopt(latest); saveError.value = ""; saveMessage.value = "已载入查询到的机构设置。"; }
function keepDraft() {
  if (!canResolve.value || checking.value || saving.value || resolution.value?.kind !== "conflict") return;
  const latest = copy(remoteOrganization.value!); finishResolution(); organization.value = latest; session.organization = copy(latest); baseline.value = JSON.stringify(settingsDraft(latest)); saveError.value = ""; saveMessage.value = "已保留草稿，请核对差异后重新保存。";
}
function requestReload() { if (locked.value) return; if (dirty.value) { discardKind.value = "reload"; discardOpen.value = true; } else void loadProfile(); }
function cancelDiscard() { discardOpen.value = false; resolveLeave?.(false); resolveLeave = null; }
function confirmDiscard() { discardOpen.value = false; if (discardKind.value === "reload") { if (organization.value) adopt(organization.value); void loadProfile(); } else { resolveLeave?.(true); resolveLeave = null; } }
function beforeUnload(event: BeforeUnloadEvent) { if (dirty.value || locked.value) { event.preventDefault(); event.returnValue = ""; } }
onBeforeRouteLeave(() => { if (saving.value || checking.value) return false; if (!dirty.value && !resolution.value) return true; resolveLeave?.(false); discardKind.value = "route"; discardOpen.value = true; return new Promise<boolean>(resolve => { resolveLeave = resolve; }); });
watch(query, () => { page.value = 1; });
watch(identity, () => {
  ++readVersion; ++auditVersion; ++writeVersion; ++checkVersion; organization.value = null; audits.value = []; remoteOrganization.value = null;
  loading.value = false; auditLoading.value = false; saving.value = false; checking.value = false; resolution.value = null; confirmation.value = null; confirmOpen.value = false;
  Object.assign(form, blankSettings()); baseline.value = ""; profileError.value = ""; auditError.value = ""; saveError.value = ""; saveMessage.value = ""; checkError.value = ""; storageError.value = ""; cancelDiscard();
  activeTab.value = canWrite.value ? "settings" : canAudit.value ? "audit" : "access"; restoreResolution(); void loadProfile(); void loadAudits();
}, { flush: "sync" });
onMounted(() => { activeTab.value = canWrite.value ? "settings" : canAudit.value ? "audit" : "access"; restoreResolution(); void loadProfile(); void loadAudits(); window.addEventListener("beforeunload", beforeUnload); });
onBeforeUnmount(() => { disposed = true; ++readVersion; ++auditVersion; ++writeVersion; ++checkVersion; cancelDiscard(); window.removeEventListener("beforeunload", beforeUnload); });
</script>

<template><div class="org-settings-console">
  <header class="settings-head"><div><p class="org-eyebrow">SCHOOL GOVERNANCE</p><h2>设置与审计</h2><p>核对本机构资料、未成年人策略与已记录的操作。</p></div><div class="settings-actions"><button v-if="activeTab === 'settings'" class="org-secondary" :disabled="loading || locked" @click="requestReload">重新读取设置</button><button v-if="canWrite && activeTab === 'settings'" class="org-primary" :disabled="!organization || loading || !!profileError || locked || confirmOpen" @click="requestSave">{{ saving ? '保存中…' : '保存设置' }}</button></div></header>
  <nav class="settings-tabs" aria-label="设置分区"><button v-if="canWrite" :aria-pressed="activeTab === 'settings'" :disabled="saving || checking" @click="activeTab = 'settings'">机构设置</button><button v-if="canAudit" :aria-pressed="activeTab === 'audit'" :disabled="saving || checking" @click="activeTab = 'audit'">操作审计</button><button :aria-pressed="activeTab === 'access'" :disabled="saving || checking" @click="activeTab = 'access'">访问范围</button></nav>
  <p v-if="saveMessage" class="org-message" role="status">{{ saveMessage }}</p><p v-if="storageError" class="org-error" role="alert">{{ storageError }}</p>
  <section v-if="resolution" class="settings-recovery" aria-label="设置结果核对"><h3>{{ resolution.kind === 'conflict' ? '设置已被其他操作修改' : '上次保存结果待确认' }}</h3><p>编辑内容已保留。先查询当前资料，再核对保存结果。</p><button class="org-secondary" :disabled="saving || checking || !canWrite" @click="checkSettings">{{ checking ? '正在查询…' : '查询当前设置' }}</button><p v-if="checkError" role="alert">{{ checkError }}</p><div v-if="remoteOrganization" class="settings-remote"><p>查询版本：{{ displayDate(remoteOrganization.updatedAt) }}</p><dl><dt>学校名称</dt><dd>{{ remoteOrganization.name }}</dd><dt>联系人</dt><dd>{{ remoteOrganization.contact || '未填写' }}</dd><dt>联系电话</dt><dd>{{ remoteOrganization.phone || '未填写' }}</dd><dt>品牌色</dt><dd>{{ remoteOrganization.brandColor }}</dd></dl><div class="settings-actions"><button :disabled="!canResolve || checking" class="org-secondary" @click="useLatest">载入查询资料</button><button v-if="resolution.kind === 'conflict'" :disabled="!canResolve || checking" class="org-primary" @click="keepDraft">保留草稿并使用新版本</button></div></div></section>
  <template v-if="activeTab === 'settings' && canWrite"><p v-if="profileError" class="org-error" role="alert">{{ profileError }}<button :disabled="loading" @click="loadProfile">重试机构资料</button></p><p v-if="saveError" class="org-error" role="alert">{{ saveError }}</p><p v-if="loading && !organization" role="status">正在读取机构设置…</p><template v-if="organization">
    <div class="settings-grid"><section class="settings-panel"><h3>机构资料</h3><p class="settings-help">已保存版本：{{ displayDate(organization.updatedAt) }} <span v-if="dirty">· 有未保存修改</span></p><fieldset class="settings-fields" :disabled="locked || confirmOpen"><label class="org-field full"><span>学校名称</span><input v-model="form.name" maxlength="80" /></label><label class="org-field"><span>联系人</span><input v-model="form.contact" maxlength="30" /></label><label class="org-field"><span>联系电话</span><input v-model="form.phone" maxlength="30" inputmode="tel" /></label><label class="org-field full"><span>品牌色</span><span class="settings-color"><input v-model="form.brandColor" type="color" aria-label="选择品牌颜色" /><input v-model="form.brandColor" maxlength="7" aria-label="品牌色代码" /></span></label><label class="org-field"><span>学校编码</span><input :value="organization.code" readonly /></label></fieldset><p class="settings-help">学校编码由平台设置，品牌设置只作用于本机构空间。</p></section><aside class="settings-panel settings-preview" :style="{ '--settings-brand': brand }"><p class="org-eyebrow">BRAND PREVIEW</p><div class="settings-brand"><span>{{ [...form.name][0] || '星' }}</span><strong>{{ form.name || '学校名称' }}</strong></div><p>当前编辑中的机构标识预览</p><dl><dt>年度额度</dt><dd>{{ organization.quotaPoints.toLocaleString('zh-CN') }} 积分</dd><dt>已用积分</dt><dd>{{ organization.usedPoints.toLocaleString('zh-CN') }}</dd><dt>存储额度</dt><dd>{{ organization.storageQuotaMb.toLocaleString('zh-CN') }} MB</dd></dl><p class="settings-help">额度由平台配置，当前页面显示已保存数据。</p></aside></div>
    <section class="settings-panel"><h3>未成年人机构策略</h3><p class="settings-help">保存后供本机构未成年成员使用。平台内容审核、儿童模式和监护授权仍分别适用。</p><p v-if="!organization.minorPolicy" class="org-message">当前机构尚未单独配置策略；下方是本次编辑的初始值，保存前请核对。</p><fieldset class="settings-policies" :disabled="locked || confirmOpen"><label class="org-check"><input v-model="form.minorPolicy.allowSelfPublish" type="checkbox" /><span>允许成员自行公开发布</span></label><label class="org-check"><input v-model="form.minorPolicy.allowUpload" type="checkbox" /><span>允许成员上传素材</span></label><label class="org-check"><input v-model="form.minorPolicy.allowVoiceClone" type="checkbox" /><span>允许成员使用语音克隆</span></label><label class="org-field"><span>每日生成次数上限</span><input v-model.number="form.minorPolicy.dailyGenerationLimit" type="number" min="0" max="100" step="1" /><small>0 表示机构不额外限制次数；仍受账号权益与平台规则约束。</small></label></fieldset></section>
  </template></template>
  <section v-else-if="activeTab === 'audit' && canAudit" class="settings-panel"><header class="settings-actions"><div><h3>机构操作记录</h3><p class="settings-help">显示当前已读取的记录，搜索和分页作用于这些记录。</p></div><button class="org-secondary" :disabled="auditLoading" @click="loadAudits">刷新审计</button></header><p v-if="auditError" class="org-error" role="alert">{{ auditError }}<button :disabled="auditLoading" @click="loadAudits">重试审计读取</button></p><label class="settings-search"><span>搜索操作、操作者或说明</span><input v-model="query" type="search" aria-label="搜索审计记录" /></label><p v-if="auditLoading && !audits.length" role="status">正在读取操作记录…</p><div v-if="visibleAudits.length" class="settings-table-wrap" tabindex="0" aria-label="机构审计表，可横向滚动"><table><thead><tr><th>操作与对象</th><th>操作者</th><th>说明</th><th>时间</th></tr></thead><tbody><tr v-for="item in visibleAudits" :key="item.id"><td><strong>{{ item.action }}</strong><small>{{ item.resourceType }} · {{ item.resourceId }}</small></td><td>{{ item.actorName || '未提供' }}</td><td>{{ item.summary }}</td><td>{{ displayDate(item.createdAt) }}</td></tr></tbody></table></div><p v-else-if="!auditLoading && !auditError" class="settings-empty">{{ query ? '没有符合搜索的操作记录。' : '还没有已记录的机构操作。' }}</p><nav v-if="auditPages > 1" class="settings-actions" aria-label="审计分页"><button class="org-secondary" :disabled="page <= 1" @click="page--">上一页</button><span>{{ page }} / {{ auditPages }}</span><button class="org-secondary" :disabled="page >= auditPages" @click="page++">下一页</button></nav></section>
  <section v-else class="settings-access"><article class="settings-panel"><OrgIcon name="building" :size="24" /><h3>当前机构</h3><strong>{{ session.organization?.name || '未读取' }}</strong><p>{{ session.organization?.code || '未提供学校编码' }}</p></article><article class="settings-panel"><OrgIcon name="users" :size="24" /><h3>当前账号</h3><strong>{{ session.admin?.displayName || '机构账号' }}</strong><p>{{ session.roleName }}</p></article><article class="settings-panel"><OrgIcon name="shield" :size="24" /><h3>当前页面权限</h3><p>机构设置：{{ canWrite ? '可修改' : '无修改权限' }}</p><p>操作审计：{{ canAudit ? '可读取' : '无读取权限' }}</p></article></section>
  <OrgModal :open="confirmOpen" title="确认保存机构设置" :busy="saving" @close="closeConfirmation"><div v-if="confirmation" class="settings-confirm"><p>将保存以下机构资料及未成年人策略。</p><dl><dt>学校名称</dt><dd>{{ confirmation.draft.name }}</dd><dt>品牌色</dt><dd>{{ confirmation.draft.brandColor }}</dd><dt>每日次数</dt><dd>{{ confirmation.draft.minorPolicy.dailyGenerationLimit }}</dd></dl><p v-if="saveError" role="alert">{{ saveError }}</p></div><template #footer><button class="org-secondary" :disabled="saving" @click="closeConfirmation">返回编辑</button><button class="org-primary" :disabled="saving" @click="confirmSave">{{ saving ? '正在保存…' : '确认保存' }}</button></template></OrgModal>
  <OrgModal :open="discardOpen" title="离开当前设置编辑" :busy="saving || checking" @close="cancelDiscard"><p>{{ resolution ? '上次保存结果仍待核对，离开后会保留查询标识。' : '有尚未保存的设置，离开或重新读取会放弃本地编辑。' }}</p><template #footer><button class="org-secondary" @click="cancelDiscard">继续编辑</button><button class="org-primary" @click="confirmDiscard">{{ discardKind === 'reload' ? '放弃编辑并重读' : '确认离开' }}</button></template></OrgModal>
</div></template>
