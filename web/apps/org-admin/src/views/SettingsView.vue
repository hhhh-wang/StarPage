<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, reactive, ref, watch } from "vue";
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
const auditAction = ref(""), auditHeading = ref<HTMLElement | null>(null);
const settingsForm = ref<HTMLFormElement | null>(null);
const recoveryHeading = ref<HTMLElement | null>(null);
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
const actionNames = new Map([
  ["org.settings.update", "更新机构设置"],
  ["org.quota.allocate", "分配机构积分"],
  ["org.quota.teacher_allocate", "发放课堂积分"],
  ["org.member.create", "新增成员"],
  ["org.member.status", "调整成员状态"],
  ["org.member.guardian", "更新家长信息"],
  ["org.class.create", "创建班级"],
  ["org.assignment.create", "发布作业"],
  ["org.assignment.review", "点评作业"],
  ["org.assignment.submit", "提交作业"],
  ["org.course.create", "创建课程"],
  ["org.course.update", "更新课程"],
  ["org.template.create", "创建模板"],
  ["org.template.update", "更新模板"],
  ["org.template.use", "使用模板"],
  ["org.work.feature", "推荐作品"],
  ["org.work.unfeature", "取消推荐"],
  ["org.exhibition.create", "创建展映"],
  ["org.exhibition.update", "更新展映"],
  ["org.exhibition.delete", "删除展映"],
]);
const auditActions = computed(() => [...new Set(audits.value.map(row => row.action).filter(Boolean))]);
const filteredAudits = computed(() => {
  const keyword = query.value.trim().toLowerCase();
  return audits.value.filter(row => {
    if (auditAction.value && row.action !== auditAction.value) return false;
    if (!keyword) return true;
    const fields = [row.action, actionNames.get(row.action), row.actorName, row.actorId, row.summary, row.resourceType, row.resourceId];
    return fields.join(" ").toLowerCase().includes(keyword);
  });
});
const auditPages = computed(() => Math.max(1, Math.ceil(filteredAudits.value.length / 20)));
const visibleAudits = computed(() => filteredAudits.value.slice((page.value - 1) * 20, page.value * 20));

async function changeAuditPage(next: number) {
  page.value = next;
  await nextTick();
  auditHeading.value?.focus({ preventScroll: true });
  auditHeading.value?.scrollIntoView({ block: "start" });
}

function chooseBrand(event: Event) {
  form.brandColor = (event.target as HTMLInputElement).value;
}

function settingValues(value: SettingsDraft | Organization): Record<string, string> {
  const policy = value.minorPolicy;
  const permission = (allowed?: boolean) => allowed == null ? "未配置" : allowed ? "允许" : "不允许";
  return {
    学校名称: value.name,
    联系人: value.contact || "未填写",
    联系电话: value.phone || "未填写",
    品牌色: value.brandColor || "未配置",
    自行公开发布: permission(policy?.allowSelfPublish),
    上传素材: permission(policy?.allowUpload),
    语音克隆: permission(policy?.allowVoiceClone),
    每日次数: !policy ? "未配置" : policy.dailyGenerationLimit === 0 ? "0（机构不额外限制）" : policy.dailyGenerationLimit + " 次",
  };
}

function reviewSettings(value: SettingsDraft | Organization, original?: SettingsDraft | Organization | null) {
  const previous = original && settingValues(original);
  return Object.entries(settingValues(value)).map(([label, text]) => ({
    label, text, previous: previous?.[label] !== text ? previous?.[label] : undefined,
  }));
}

function identity() { return `${session.organization?.id || ""}:${session.admin?.id || ""}:${session.admin?.role || ""}:${session.generation}:${[...session.permissions].sort().join(",")}`; }
function current(value: string) { return !disposed && canRead.value && identity() === value; }
function adopt(value: Organization) { organization.value = copy(value); session.organization = copy(value); Object.assign(form, settingsDraft(value)); baseline.value = JSON.stringify(form); }
function restoreResolution() {
  if (!canRead.value || !canWrite.value) return;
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
    if (!dirty.value && !resolution.value?.draft) {
      adopt(profile.organization);
      saveError.value = "";
      saveMessage.value = "";
    } else {
      organization.value = copy(profile.organization);
      session.organization = copy(profile.organization);
    }
  } catch (failure) { if (current(key) && version === readVersion) profileError.value = formatApiError(failure); }
  finally { if (current(key) && version === readVersion) loading.value = false; }
}
async function loadAudits() {
  if (!canAudit.value || !canRead.value) return;
  const key = identity(), version = ++auditVersion; auditLoading.value = true; auditError.value = "";
  try {
    const raw = await api.get<unknown>("/api/org/v1/audit");
    if (!current(key) || version !== auditVersion || !canAudit.value) return;
    audits.value = readAudits(raw, session.organization!.id);
    if (!auditActions.value.includes(auditAction.value)) auditAction.value = "";
    page.value = Math.min(page.value, auditPages.value);
  } catch (failure) { if (current(key) && version === auditVersion) auditError.value = formatApiError(failure); }
  finally { if (current(key) && version === auditVersion) auditLoading.value = false; }
}
function requestSave() {
  if (!canWrite.value || locked.value || confirmOpen.value || !organization.value || loading.value || profileError.value) return;
  saveError.value = ""; saveMessage.value = "";
  try { const draft = settingsInput(form); confirmation.value = { draft: copy(draft), version: organization.value.updatedAt }; confirmOpen.value = true; }
  catch (failure) {
    saveError.value = formatApiError(failure);
    settingsForm.value?.querySelector<HTMLInputElement>("input:invalid")?.focus();
  }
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
    if (resolution.value) {
      await nextTick();
      recoveryHeading.value?.focus({ preventScroll: true });
      recoveryHeading.value?.scrollIntoView({ block: "start" });
    }
  } finally { if (current(key) && version === writeVersion) saving.value = false; }
}
async function checkSettings() {
  const pending = resolution.value;
  if (!pending || !canWrite.value || saving.value || checking.value || loading.value) return;
  const key = identity(), version = ++checkVersion; checking.value = true; checkError.value = "";
  remoteOrganization.value = null;
  try {
    const raw = await api.get<unknown>("/api/org/v1/auth/me");
    if (!current(key) || version !== checkVersion) return;
    const profile = readProfile(raw, pending.organizationId, pending.actorId);
    remoteOrganization.value = copy(profile.organization);
    if (pending.kind === "unknown" && pending.draft && profile.organization.updatedAt !== pending.oldVersion && sameSettings(profile.organization, pending.draft)) {
      finishResolution(); adopt(profile.organization); saveError.value = ""; saveMessage.value = "已确认机构设置保存成功。"; toast.success(saveMessage.value);
      void loadAudits();
    } else if (!canResolve.value) checkError.value = "当前版本尚未变化，结果仍待确认。请稍后再次查询。";
  } catch (failure) { if (current(key) && version === checkVersion) checkError.value = formatApiError(failure); }
  finally { if (current(key) && version === checkVersion) checking.value = false; }
}
function useLatest() {
  if (!canWrite.value || !canResolve.value || checking.value || saving.value) return;
  const latest = copy(remoteOrganization.value!);
  finishResolution();
  adopt(latest);
  profileError.value = ""; saveError.value = "";
  saveMessage.value = "已载入查询到的机构设置。";
}
function keepDraft() {
  if (!canWrite.value || !canResolve.value || checking.value || saving.value || resolution.value?.kind !== "conflict" || !resolution.value.draft) return;
  const latest = copy(remoteOrganization.value!);
  finishResolution();
  organization.value = latest;
  session.organization = copy(latest);
  baseline.value = JSON.stringify(settingsDraft(latest));
  saveError.value = "";
  saveMessage.value = "已保留草稿，请核对差异后重新保存。";
}
function requestReload() { if (locked.value) return; if (dirty.value) { discardKind.value = "reload"; discardOpen.value = true; } else void loadProfile(); }
function cancelDiscard() { discardOpen.value = false; resolveLeave?.(false); resolveLeave = null; }
function confirmDiscard() { discardOpen.value = false; if (discardKind.value === "reload") { if (organization.value) adopt(organization.value); void loadProfile(); } else { resolveLeave?.(true); resolveLeave = null; } }
function beforeUnload(event: BeforeUnloadEvent) { if (dirty.value || locked.value) { event.preventDefault(); event.returnValue = ""; } }
onBeforeRouteLeave(() => { if (saving.value || checking.value) return false; if (!dirty.value && !resolution.value) return true; resolveLeave?.(false); discardKind.value = "route"; discardOpen.value = true; return new Promise<boolean>(resolve => { resolveLeave = resolve; }); });
watch([query, auditAction], () => { page.value = 1; });
watch(identity, () => {
  ++readVersion; ++auditVersion; ++writeVersion; ++checkVersion; organization.value = null; audits.value = []; remoteOrganization.value = null;
  query.value = ""; auditAction.value = ""; page.value = 1;
  loading.value = false; auditLoading.value = false; saving.value = false; checking.value = false; resolution.value = null; confirmation.value = null; confirmOpen.value = false;
  Object.assign(form, blankSettings()); baseline.value = ""; profileError.value = ""; auditError.value = ""; saveError.value = ""; saveMessage.value = ""; checkError.value = ""; storageError.value = ""; cancelDiscard();
  activeTab.value = canWrite.value ? "settings" : canAudit.value ? "audit" : "access"; restoreResolution(); void loadProfile(); void loadAudits();
}, { flush: "sync" });
onMounted(() => { activeTab.value = canWrite.value ? "settings" : canAudit.value ? "audit" : "access"; restoreResolution(); void loadProfile(); void loadAudits(); window.addEventListener("beforeunload", beforeUnload); });
onBeforeUnmount(() => { disposed = true; ++readVersion; ++auditVersion; ++writeVersion; ++checkVersion; cancelDiscard(); window.removeEventListener("beforeunload", beforeUnload); });
</script>

<template>
  <div class="org-settings-console">
    <header class="org-page-head settings-head">
      <h2>设置与审计</h2>
      <nav class="settings-tabs" aria-label="设置分区">
        <button v-if="canWrite" :aria-pressed="activeTab === 'settings'" :disabled="saving || checking" @click="activeTab = 'settings'">
          <OrgIcon name="settings" :size="17" />机构设置
        </button>
        <button v-if="canAudit" :aria-pressed="activeTab === 'audit'" :disabled="saving || checking" @click="activeTab = 'audit'">
          <OrgIcon name="clock" :size="17" />操作审计
        </button>
        <button :aria-pressed="activeTab === 'access'" :disabled="saving || checking" @click="activeTab = 'access'">
          <OrgIcon name="shield" :size="17" />访问范围
        </button>
      </nav>
    </header>

    <template v-if="activeTab === 'settings' && canWrite">
      <p v-if="saveMessage" class="org-message" role="status">{{ saveMessage }}</p>
      <p v-if="storageError" class="org-error" role="alert">{{ storageError }}</p>
      <section v-if="resolution" class="settings-recovery" aria-label="设置结果核对">
        <header class="settings-actions">
          <div>
            <h3 ref="recoveryHeading" tabindex="-1">{{ resolution.kind === 'conflict' ? '设置已被其他操作修改' : '上次保存结果待确认' }}</h3>
            <p v-if="resolution.draft">已保留本页草稿，请查询当前资料并核对差异。</p>
            <p v-else>已恢复上次保存的核对标识。请查询当前设置，再核对机构资料与策略。</p>
          </div>
          <button class="org-secondary" :disabled="loading || saving || checking" @click="checkSettings">
            <OrgIcon name="refresh" :size="17" />{{ checking ? '正在查询…' : '查询当前设置' }}
          </button>
        </header>
        <p v-if="checkError" role="alert">{{ checkError }}</p>
        <p v-else-if="saveError && !remoteOrganization && !checking" role="alert">{{ saveError }}</p>
        <div v-if="remoteOrganization" class="settings-remote">
          <p>查询版本 <time :datetime="remoteOrganization.updatedAt" :title="remoteOrganization.updatedAt">{{ displayDate(remoteOrganization.updatedAt) }}</time></p>
          <dl class="settings-review">
            <div v-for="row in reviewSettings(remoteOrganization, resolution.draft)" :key="row.label" :class="{ changed: row.previous }">
              <dt>{{ row.label }}</dt>
              <dd><span>{{ row.text }}</span><small v-if="row.previous">草稿为 {{ row.previous }}</small></dd>
            </div>
          </dl>
          <div class="settings-actions">
            <button :disabled="!canResolve || checking" class="org-secondary" @click="useLatest">载入查询资料</button>
            <button
              v-if="resolution.kind === 'conflict' && resolution.draft"
              :disabled="!canResolve || checking" class="org-primary" @click="keepDraft"
            >保留草稿并使用新版本</button>
          </div>
        </div>
      </section>

      <div v-if="profileError" class="org-error" role="alert">
        <span>{{ profileError }}</span>
        <button :disabled="loading || saving || checking" @click="loadProfile">重试机构资料</button>
      </div>
      <p v-if="loading && !organization" class="org-panel org-entry-loading" role="status">正在读取机构设置…</p>
      <form
        v-if="organization" ref="settingsForm" class="settings-editor" novalidate
        :aria-busy="loading || saving" :data-invalid="!!saveError"
        @submit.prevent="requestSave" @input="saveError = ''; saveMessage = ''"
      >
        <div class="settings-grid">
          <section class="org-panel settings-panel" aria-labelledby="settings-profile-title">
            <h3 id="settings-profile-title">机构资料</h3>
            <fieldset class="settings-fields org-form-grid" :disabled="loading || locked || confirmOpen" aria-label="机构资料">
              <label class="org-field full">
                <span>学校名称</span>
                <input v-model="form.name" required maxlength="80" pattern=".*\S.*" autocomplete="organization" placeholder="填写学校或机构全称" />
              </label>
              <label class="org-field">
                <span>联系人</span>
                <input v-model="form.contact" maxlength="30" autocomplete="name" placeholder="填写联系人姓名" />
              </label>
              <label class="org-field">
                <span>联系电话</span>
                <input v-model="form.phone" type="tel" maxlength="30" inputmode="tel" autocomplete="tel" placeholder="填写联系电话" />
              </label>
              <div class="org-field">
                <label for="settings-brand-code">品牌色</label>
                <div class="settings-color">
                  <input :value="brand" type="color" aria-label="选择品牌颜色" @input="chooseBrand" />
                  <input
                    id="settings-brand-code" v-model="form.brandColor" required maxlength="7" pattern="#[0-9a-fA-F]{6}"
                    aria-label="品牌色代码" placeholder="#RRGGBB" spellcheck="false" autocomplete="off"
                  />
                </div>
              </div>
              <div class="org-field">
                <span><label for="settings-school-code">学校编码</label><small>平台设置</small></span>
                <input id="settings-school-code" :value="organization.code" readonly />
              </div>
            </fieldset>
          </section>

          <aside class="org-panel settings-panel settings-preview" :style="{ '--settings-brand': brand }" aria-labelledby="settings-preview-title">
            <h3 id="settings-preview-title">机构标识预览</h3>
            <div class="settings-brand">
              <span aria-hidden="true">{{ [...form.name.trim()][0] || '星' }}</span>
              <strong>{{ form.name.trim() || '学校名称' }}</strong>
            </div>
            <p class="settings-help">品牌色仅用于本机构空间。</p>
            <dl>
              <div><dt>年度额度</dt><dd>{{ organization.quotaPoints.toLocaleString('zh-CN') }} 积分</dd></div>
              <div><dt>已用积分</dt><dd>{{ organization.usedPoints.toLocaleString('zh-CN') }} 积分</dd></div>
              <div><dt>存储额度</dt><dd>{{ organization.storageQuotaMb.toLocaleString('zh-CN') }} MB</dd></div>
            </dl>
            <p class="settings-help">额度由平台配置，当前显示已保存数据。</p>
          </aside>
        </div>

        <section class="org-panel settings-panel" aria-labelledby="settings-policy-title">
          <h3 id="settings-policy-title">未成年人机构策略</h3>
          <p class="settings-help">适用于本机构未成年成员。平台内容审核、儿童模式和监护授权仍分别适用。</p>
          <p v-if="!organization.minorPolicy" class="org-message" role="status">当前机构尚未单独配置策略。下方是本次编辑的初始值，保存前请核对。</p>
          <fieldset class="settings-policies" :disabled="loading || locked || confirmOpen" aria-label="未成年人机构策略">
            <div class="settings-permissions">
              <label class="org-check"><input v-model="form.minorPolicy.allowSelfPublish" type="checkbox" />允许成员自行公开发布</label>
              <label class="org-check"><input v-model="form.minorPolicy.allowUpload" type="checkbox" />允许成员上传素材</label>
              <label class="org-check"><input v-model="form.minorPolicy.allowVoiceClone" type="checkbox" />允许成员使用语音克隆</label>
            </div>
            <div class="org-field">
              <span><label for="settings-limit">每日生成次数上限</label><small>0–100 次</small></span>
              <input
                id="settings-limit" v-model.number="form.minorPolicy.dailyGenerationLimit" type="number"
                min="0" max="100" step="1" required inputmode="numeric" aria-describedby="settings-limit-hint"
              />
              <small id="settings-limit-hint">0 表示机构不额外限制次数，仍受账号权益与平台规则约束。</small>
            </div>
          </fieldset>
        </section>

        <footer class="settings-save">
          <p v-if="saveError && !confirmOpen && !resolution" class="org-error" role="alert">{{ saveError }}</p>
          <div class="settings-version" role="status">
            <span v-if="dirty" class="org-status pending">有未保存修改</span>
            <span v-if="loading">正在读取机构设置…</span>
            <span v-else>已保存版本 <time :datetime="organization.updatedAt" :title="organization.updatedAt">{{ displayDate(organization.updatedAt) }}</time></span>
          </div>
          <div class="settings-actions">
            <button type="button" class="org-secondary" :disabled="loading || locked || confirmOpen" @click="requestReload">
              <OrgIcon name="refresh" :size="17" />重新读取设置
            </button>
            <button type="submit" class="org-primary" :disabled="loading || !!profileError || locked || confirmOpen">
              <OrgIcon name="check" :size="18" />{{ saving ? '保存中…' : '保存设置' }}
            </button>
          </div>
        </footer>
      </form>
    </template>

    <section v-else-if="activeTab === 'audit' && canAudit" class="org-panel settings-panel settings-audit" aria-labelledby="settings-audit-title">
      <header class="settings-actions">
        <div>
          <h3 id="settings-audit-title" ref="auditHeading" tabindex="-1">机构操作记录</h3>
          <p class="settings-help">在当前已读取的记录中搜索和筛选。</p>
        </div>
        <button class="org-secondary" :disabled="auditLoading" :aria-busy="auditLoading" @click="loadAudits">
          <OrgIcon name="refresh" :size="17" />{{ auditLoading ? '读取中…' : '刷新审计' }}
        </button>
      </header>
      <div v-if="auditError" class="org-error" role="alert">
        <span>{{ auditError }}<template v-if="audits.length"> 下方保留上次读取的操作记录。</template></span>
        <button :disabled="auditLoading" @click="loadAudits">重试审计读取</button>
      </div>
      <div v-if="audits.length || query || auditAction" class="settings-filters">
        <label class="org-search settings-search">
          <OrgIcon name="search" :size="18" />
          <input v-model="query" type="search" aria-label="搜索审计记录" placeholder="搜索操作、操作者、说明或编号" />
        </label>
        <select v-if="auditActions.length > 1" v-model="auditAction" class="org-select-inline" aria-label="筛选审计操作类型">
          <option value="">全部操作</option>
          <option v-for="action in auditActions" :key="action" :value="action">{{ actionNames.get(action) || action }}</option>
        </select>
        <span role="status">共 {{ filteredAudits.length }} 条记录</span>
      </div>
      <p v-if="auditLoading && !audits.length" class="org-entry-loading" role="status">正在读取操作记录…</p>
      <div v-if="visibleAudits.length" class="org-table-wrap settings-table-wrap" role="region" aria-label="机构审计表" :aria-busy="auditLoading" tabindex="0">
        <table class="org-table">
          <thead>
            <tr>
              <th scope="col">操作与对象</th>
              <th scope="col">操作者</th>
              <th scope="col">说明</th>
              <th scope="col">时间</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="item in visibleAudits" :key="item.id">
              <td>
                <strong>{{ actionNames.get(item.action) || item.action || '未提供操作' }}</strong>
                <small v-if="actionNames.has(item.action)">{{ item.action }}</small>
                <small>{{ item.resourceType }} · {{ item.resourceId }}</small>
              </td>
              <td>
                <span class="settings-mobile-label" aria-hidden="true">操作者</span>
                {{ item.actorName || '未提供' }}
                <small v-if="item.actorId">{{ item.actorId }}</small>
              </td>
              <td>{{ item.summary || '未填写说明' }}</td>
              <td><time :datetime="item.createdAt" :title="item.createdAt">{{ displayDate(item.createdAt) }}</time></td>
            </tr>
          </tbody>
        </table>
      </div>
      <div v-else-if="!auditLoading && !auditError" class="org-empty settings-empty" role="status">
        <OrgIcon :name="query.trim() || auditAction ? 'search' : 'clock'" :size="26" />
        <p>{{ query.trim() || auditAction ? '没有符合搜索的操作记录。' : '还没有已记录的机构操作。' }}</p>
        <button v-if="query.trim() || auditAction" class="org-secondary" @click="query = ''; auditAction = ''">清除筛选</button>
      </div>
      <nav v-if="auditPages > 1" class="settings-actions settings-pagination" aria-label="审计分页">
        <button class="org-secondary" :disabled="page <= 1" @click="changeAuditPage(page - 1)">上一页</button>
        <span role="status">{{ page }} / {{ auditPages }}</span>
        <button class="org-secondary" :disabled="page >= auditPages" @click="changeAuditPage(page + 1)">下一页</button>
      </nav>
    </section>

    <section v-else class="org-panel settings-access" aria-label="访问范围">
      <article class="settings-panel">
        <h3><OrgIcon name="building" />当前机构</h3>
        <strong>{{ session.organization?.name || '未读取' }}</strong>
        <p>{{ session.organization?.code || '未提供学校编码' }}</p>
      </article>
      <article class="settings-panel">
        <h3><OrgIcon name="users" />当前账号</h3>
        <strong>{{ session.admin?.displayName || '机构账号' }}</strong>
        <p>{{ session.roleName }}</p>
      </article>
      <article class="settings-panel">
        <h3><OrgIcon name="shield" />当前页面权限</h3>
        <dl>
          <div><dt>机构设置</dt><dd :class="{ granted: canWrite }">{{ canWrite ? '可修改' : '无修改权限' }}</dd></div>
          <div><dt>操作审计</dt><dd :class="{ granted: canAudit }">{{ canAudit ? '可读取' : '无读取权限' }}</dd></div>
        </dl>
      </article>
    </section>

    <OrgModal :open="confirmOpen" title="确认保存机构设置" :busy="saving" @close="closeConfirmation">
      <div v-if="confirmation" class="settings-confirm">
        <p>将保存以下机构资料及未成年人策略。</p>
        <dl class="settings-review">
          <div v-for="row in reviewSettings(confirmation.draft, organization)" :key="row.label" :class="{ changed: row.previous }">
            <dt>{{ row.label }}</dt>
            <dd><span>{{ row.text }}</span><small v-if="row.previous">原值为 {{ row.previous }}</small></dd>
          </div>
        </dl>
        <p v-if="saveError" class="org-error" role="alert">{{ saveError }}</p>
      </div>
      <template #footer>
        <button class="org-secondary" :disabled="saving" @click="closeConfirmation">返回编辑</button>
        <button class="org-primary" :disabled="saving" @click="confirmSave">{{ saving ? '正在保存…' : '确认保存' }}</button>
      </template>
    </OrgModal>
    <OrgModal :open="discardOpen" title="离开当前设置编辑" :busy="saving || checking" @close="cancelDiscard">
      <p>{{ resolution ? '上次保存结果仍待核对，离开后会保留查询标识。' : '有尚未保存的设置，离开或重新读取会放弃本地编辑。' }}</p>
      <template #footer>
        <button class="org-secondary" @click="cancelDiscard">继续编辑</button>
        <button class="org-primary" @click="confirmDiscard">{{ discardKind === 'reload' ? '放弃编辑并重读' : '确认离开' }}</button>
      </template>
    </OrgModal>
  </div>
</template>
