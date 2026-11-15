<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, reactive, ref, watch } from "vue";
import { onBeforeRouteLeave, useRoute, useRouter } from "vue-router";
import { ApiError, formatApiError } from "@starpage/api-client";

import AppIcon from "../components/AppIcon.vue";
import { api, downloadPrivateFile, SITE_BASE_URL } from "../lib/api";
import { useSessionStore } from "../stores/session";
import { useToastStore } from "../stores/toast";
import type { Artifact, Notification, PointAccount, ProfileResponse, User } from "../types";

type Tab = "profile" | "notifications" | "agreements" | "guardian" | "privacy" | "feedback" | "sessions";
type DeletionRequest = {
  id: string;
  userId: string;
  status: "pending" | "canceled" | "completed";
  reason?: string;
  requestedAt: string;
  scheduledAt: string;
  canceledAt?: string;
  completedAt?: string;
};
type GuardianConsent = {
  id: string;
  minorUserId: string;
  guardianName: string;
  guardianPhone: string;
  relationship: string;
  scopes: string[];
  policyVersion: string;
  status: "active" | "revoked" | "expired";
  verifiedAt: string;
  expiresAt: string;
  createdAt: string;
  revokedAt?: string;
};

const route = useRoute();
const router = useRouter();
const session = useSessionStore();
const toast = useToastStore();
const profile = ref<ProfileResponse | null>(null);
const notifications = ref<Notification[]>([]);
const sessions = ref<Array<{ id: string; device: string; ip: string; location: string; current: boolean; lastActive: string; createdAt: string }>>([]);
const agreements = ref<Array<{ version: string; title: string; summary: string; effectiveAt: string }>>([]);
const guardianConsent = ref<GuardianConsent | null>(null);
const activeTab = ref<Tab>("profile");
type Resource = "profile" | "notifications" | "sessions" | "agreements" | "privacy" | "guardian";
const resourceKeys: Resource[] = ["profile", "notifications", "sessions", "agreements", "privacy", "guardian"];
const resourceBusy = reactive<Record<Resource, boolean>>({ profile: false, notifications: false, sessions: false, agreements: false, privacy: false, guardian: false });
const resourceLoaded = reactive({ ...resourceBusy });
const resourceErrors = reactive<Record<Resource, string>>({ profile: "", notifications: "", sessions: "", agreements: "", privacy: "", guardian: "" });
const actionErrors = reactive<Record<Tab, string>>({ profile: "", notifications: "", sessions: "", agreements: "", privacy: "", guardian: "", feedback: "" });
const resourceVersion: Record<Resource, number> = { profile: 0, notifications: 0, sessions: 0, agreements: 0, privacy: 0, guardian: 0 };
const currentResource = computed(() => activeTab.value === "feedback" ? null : activeTab.value);
const loading = computed(() => currentResource.value ? resourceBusy[currentResource.value] && !resourceLoaded[currentResource.value] : false);
const loadError = computed(() => currentResource.value ? resourceErrors[currentResource.value] : "");
const profileUnconfirmed = ref(false);
const reconciledProfile = ref<User | null>(null);
const feedbackUnconfirmed = ref(false);
const savedForm = ref("");
const agreeing = ref(false);
const sessionRevoking = ref("");
const reading = reactive(new Set<string>());
const deletionUnconfirmed = ref(false);
const guardianUnconfirmed = ref(false);
const saving = ref(false);
const checkingIn = ref(false);
const feedbackSending = ref(false);
const deletion = ref<DeletionRequest | null>(null);
const exportingData = ref(false);
const deletionSubmitting = ref(false);
const guardianCodeSending = ref(false);
const guardianCodeCountdown = ref(0);
const guardianSubmitting = ref(false);
const guardianDevCode = ref("");
const form = reactive({ nickname: "", bio: "", email: "", kidMode: false, preferredContentLanguage: "zh-CN", exportWatermark: "" });
const dirty = computed(() => savedForm.value !== "" && JSON.stringify(form) !== savedForm.value);
const feedback = reactive({ content: "", contact: "" });
const deletionForm = reactive({ password: "", reason: "", confirmed: false });
const guardianForm = reactive({
  guardianName: "",
  guardianPhone: "",
  relationship: "parent",
  scopes: ["data_processing", "publish", "voice_clone"] as string[],
  code: "",
  policyVersion: "",
});
const guardianScopeLabels: Record<string, string> = {
  data_processing: "素材与 AI 数据处理",
  publish: "公开作品发布",
  voice_clone: "语音克隆与真实录音",
};
const guardianRelationshipLabels: Record<string, string> = {
  parent: "父母",
  guardian: "法定监护人",
  teacher: "教师",
  school: "学校/机构",
};
let guardianCodeTimer: number | undefined;
let disposed = false;
const tabs: Array<{ key: Tab; label: string; icon: string }> = [
  { key: "profile", label: "个人资料", icon: "user" },
  { key: "notifications", label: "通知", icon: "bell" },
  { key: "agreements", label: "协议与隐私", icon: "shield" },
  { key: "guardian", label: "监护授权", icon: "users" },
  { key: "privacy", label: "账号与数据", icon: "lock" },
  { key: "feedback", label: "需求反馈", icon: "edit" },
  { key: "sessions", label: "设备与会话", icon: "maximize" },
];
const unread = computed(() => notifications.value.filter((item) => !item.read).length);
const user = computed(() => profile.value?.user ?? session.user);
const isProtectedMinor = computed(() => Boolean(user.value?.minor || user.value?.kidMode));
const visibleTabs = computed(() => tabs.filter((tab) => tab.key !== "guardian" || isProtectedMinor.value));
const account = computed(() => profile.value?.account ?? session.account);
const plan = computed(() => profile.value?.plan ?? session.plan);
const joinedAt = computed(() => user.value?.createdAt ? new Intl.DateTimeFormat("zh-CN", { year: "numeric", month: "long" }).format(new Date(user.value.createdAt)) : "");

function formFromUser(value: User) {
  return { nickname: value.nickname, bio: value.bio || "", email: value.email || "", kidMode: value.kidMode, preferredContentLanguage: value.preferredContentLanguage || "zh-CN", exportWatermark: value.exportWatermark || "" };
}

function applyUser(value: User) {
  if (profile.value) profile.value = { ...profile.value, user: value };
  session.user = value;
}

async function loadResource(key: Resource): Promise<boolean> {
  if (disposed) return false;
  const version = ++resourceVersion[key];
  resourceBusy[key] = true;
  resourceErrors[key] = "";
  try {
    const paths: Record<Resource, string> = { profile: "/api/v1/me", notifications: "/api/v1/me/notifications", sessions: "/api/v1/me/sessions", agreements: "/api/v1/me/agreements", privacy: "/api/v1/me/deletion", guardian: "/api/v1/me/guardian-consent" };
    const data = await api.get<unknown>(paths[key]);
    if (disposed || resourceVersion[key] !== version) return false;
    if (key === "profile") {
      const value = data as ProfileResponse;
      if ((!savedForm.value || !dirty.value) && !saving.value && !profileUnconfirmed.value) {
        Object.assign(form, formFromUser(value.user));
        savedForm.value = JSON.stringify(form);
      }
      profile.value = value;
      session.applyProfile(value);
    } else if (key === "notifications") notifications.value = (data as { items: Notification[] }).items;
    else if (key === "sessions") sessions.value = data as typeof sessions.value;
    else if (key === "agreements") agreements.value = data as typeof agreements.value;
    else if (key === "privacy") { deletion.value = data as DeletionRequest | null; if (deletionUnconfirmed.value) actionErrors.privacy = ""; deletionUnconfirmed.value = false; }
    else if (key === "guardian") { guardianConsent.value = data as GuardianConsent | null; if (guardianUnconfirmed.value) actionErrors.guardian = ""; guardianUnconfirmed.value = false; }
    resourceLoaded[key] = true;
    return true;
  } catch (error) {
    if (!disposed && resourceVersion[key] === version) resourceErrors[key] = formatApiError(error);
    return false;
  } finally {
    if (resourceVersion[key] === version) resourceBusy[key] = false;
  }
}

async function load() { await Promise.all(resourceKeys.map(loadResource)); }

function invalidate(key: Resource) { resourceVersion[key]++; resourceBusy[key] = false; }

function actionFailed(tab: Tab, error: unknown) {
  if (disposed) return;
  actionErrors[tab] = error instanceof ApiError && error.commitUnconfirmed ? "提交结果暂未确认，请先刷新本区核对状态，避免重复操作。" : formatApiError(error);
}

async function inspectProfile() {
  if (resourceBusy.profile || saving.value) return;
  if (await loadResource("profile")) reconciledProfile.value = profile.value!.user;
}

function resolveProfile(useServer: boolean) {
  if (!reconciledProfile.value || resourceBusy.profile) return;
  const serverForm = formFromUser(reconciledProfile.value);
  savedForm.value = JSON.stringify(serverForm);
  if (useServer) Object.assign(form, serverForm);
  reconciledProfile.value = null;
  profileUnconfirmed.value = false;
  actionErrors.profile = "";
}

async function saveProfile() {
  if (saving.value || profileUnconfirmed.value || !resourceLoaded.profile) return;
  if (!form.nickname.trim() || [...form.nickname.trim()].length > 24 || [...form.bio].length > 160 || [...form.exportWatermark.trim().replace(/\s+/g, " ")].length > 30) {
    actionErrors.profile = "昵称需为 1–24 个字符，简介最多 160 个字符，水印最多 30 个字符。";
    return;
  }
  if (form.email.trim() && !/^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(form.email.trim())) {
    actionErrors.profile = "请输入有效的邮箱地址，或留空。";
    return;
  }
  const snapshot = { ...form };
  invalidate("profile");
  saving.value = true;
  actionErrors.profile = "";
  try {
    const updated = await api.patch<User>("/api/v1/me", snapshot);
    if (disposed) return;
    invalidate("profile");
    applyUser(updated);
    const normalized = formFromUser(updated);
    for (const key of Object.keys(snapshot) as (keyof typeof snapshot)[]) {
      if (form[key] === snapshot[key]) Object.assign(form, { [key]: normalized[key] });
    }
    savedForm.value = JSON.stringify(normalized);
    toast.success("个人资料已更新");
  } catch (error) {
    profileUnconfirmed.value = error instanceof ApiError && error.commitUnconfirmed;
    reconciledProfile.value = null;
    actionFailed("profile", error);
  } finally {
    saving.value = false;
  }
}

async function checkin() {
  if (checkingIn.value) return;
  checkingIn.value = true;
  try {
    const result = await api.post<{ message: string; account: PointAccount }>("/api/v1/me/checkin");
    if (disposed) return;
    invalidate("profile");
    if (profile.value) profile.value = { ...profile.value, account: result.account };
    session.account = result.account;
    toast.success(result.message);
    await loadResource("profile");
  } catch (error) {
    toast.error(formatApiError(error));
  } finally {
    checkingIn.value = false;
  }
}

async function markRead(notification: Notification) {
  if (notification.read || reading.has(notification.id)) return;
  reading.add(notification.id);
  actionErrors.notifications = "";
  invalidate("notifications");
  try {
    await api.post(`/api/v1/me/notifications/${notification.id}/read`);
    if (!disposed) notifications.value = notifications.value.map((item) => item.id === notification.id ? { ...item, read: true } : item);
  } catch (error) {
    actionFailed("notifications", error);
  } finally {
    reading.delete(notification.id);
  }
}

async function submitFeedback() {
  if (feedbackSending.value || feedbackUnconfirmed.value) return;
  if (feedback.content.trim().length < 5) {
    actionErrors.feedback = "请至少描述 5 个字符。";
    return;
  }
  feedbackSending.value = true;
  actionErrors.feedback = "";
  const snapshot = { ...feedback };
  try {
    await api.post("/api/v1/me/feedback", snapshot);
    if (disposed) return;
    toast.success("反馈已提交，我们会在工作台通知处理结果");
    if (feedback.content === snapshot.content) feedback.content = "";
  } catch (error) {
    feedbackUnconfirmed.value = error instanceof ApiError && error.commitUnconfirmed;
    actionFailed("feedback", error);
    if (feedbackUnconfirmed.value) actionErrors.feedback = "反馈提交结果暂未确认，内容已保留。请稍后查看通知中的处理记录，避免重复提交。";
  } finally {
    feedbackSending.value = false;
  }
}

async function acceptAgreements() {
  if (agreeing.value || !resourceLoaded.agreements) return;
  agreeing.value = true;
  actionErrors.agreements = "";
  try {
    const updated = await api.post<User>("/api/v1/me/agreements/accept");
    if (disposed) return;
    invalidate("profile");
    applyUser(updated);
    toast.success("协议版本已确认");
  } catch (error) {
    actionFailed("agreements", error);
  } finally {
    agreeing.value = false;
  }
}

async function exportData() {
  if (exportingData.value) return;
  exportingData.value = true;
  actionErrors.privacy = "";
  try {
    const artifact = await api.post<Artifact>("/api/v1/me/data-export");
    if (disposed) return;
    if (!artifact?.url) throw new Error("数据包尚未返回可下载文件，请稍后重试。");
    await downloadPrivateFile(artifact.url, artifact.name || "starpage-personal-data.json");
    toast.success("个人数据导出已生成，下载链接 7 天内有效");
  } catch (error) {
    actionFailed("privacy", error);
  } finally {
    exportingData.value = false;
  }
}

async function requestDeletion() {
  if (deletionSubmitting.value || deletionUnconfirmed.value || !resourceLoaded.privacy) return;
  if (!deletionForm.confirmed) {
    toast.info("请确认你已了解注销影响");
    return;
  }
  if (!deletionForm.password) {
    toast.info("请输入当前密码以确认身份");
    return;
  }
  deletionSubmitting.value = true;
  invalidate("privacy");
  actionErrors.privacy = "";
  try {
    const result = await api.post<DeletionRequest>("/api/v1/me/deletion", {
      password: deletionForm.password,
      reason: deletionForm.reason,
    });
    if (disposed) return;
    deletion.value = result;
    deletionForm.password = "";
    deletionForm.reason = "";
    deletionForm.confirmed = false;
    toast.success("注销申请已提交，7 天冷静期内可随时撤销");
  } catch (error) {
    deletionUnconfirmed.value = error instanceof ApiError && error.commitUnconfirmed;
    actionFailed("privacy", error);
  } finally {
    deletionSubmitting.value = false;
  }
}

async function cancelDeletion() {
  if (!deletion.value || deletionSubmitting.value || deletionUnconfirmed.value) return;
  deletionSubmitting.value = true;
  invalidate("privacy");
  actionErrors.privacy = "";
  try {
    const result = await api.delete<DeletionRequest>("/api/v1/me/deletion");
    if (disposed) return;
    deletion.value = result;
    toast.success("注销申请已撤销");
  } catch (error) {
    deletionUnconfirmed.value = error instanceof ApiError && error.commitUnconfirmed;
    actionFailed("privacy", error);
  } finally {
    deletionSubmitting.value = false;
  }
}

async function requestGuardianCode() {
  if (guardianCodeSending.value || guardianSubmitting.value || guardianUnconfirmed.value || guardianCodeCountdown.value > 0) return;
  if (!/^1[3-9][0-9]{9}$/.test(guardianForm.guardianPhone.trim())) {
    toast.info("请先填写有效的监护人手机号");
    return;
  }
  guardianCodeSending.value = true;
  actionErrors.guardian = "";
  const sentPhone = guardianForm.guardianPhone.trim();
  try {
    const result = await api.post<{ devCode?: string }>("/api/v1/me/guardian-consent/request-code", {
      guardianPhone: sentPhone,
    });
    if (disposed) return;
    guardianDevCode.value = guardianForm.guardianPhone.trim() === sentPhone ? result.devCode || "" : "";
    guardianCodeCountdown.value = 60;
    if (guardianCodeTimer) window.clearInterval(guardianCodeTimer);
    guardianCodeTimer = window.setInterval(() => {
      guardianCodeCountdown.value = Math.max(0, guardianCodeCountdown.value - 1);
      if (guardianCodeCountdown.value === 0 && guardianCodeTimer) {
        window.clearInterval(guardianCodeTimer);
        guardianCodeTimer = undefined;
      }
    }, 1000);
    toast.success(result.devCode ? "当前为开发环境，请使用测试验证码" : "验证码已发送给监护人");
  } catch (error) {
    actionFailed("guardian", error);
  } finally {
    guardianCodeSending.value = false;
  }
}

async function submitGuardianConsent() {
  if (guardianSubmitting.value || guardianCodeSending.value || guardianUnconfirmed.value || !resourceLoaded.guardian) return;
  if (!guardianForm.guardianName.trim() || !/^[0-9]{6}$/.test(guardianForm.code.trim()) || !/^1[0-9]{10}$/.test(guardianForm.guardianPhone.trim()) || !guardianForm.policyVersion || guardianForm.scopes.length === 0) {
    toast.info("请完整填写监护人信息和验证码，并至少选择一项授权");
    return;
  }
  guardianSubmitting.value = true;
  invalidate("guardian");
  actionErrors.guardian = "";
  try {
    const result = await api.post<GuardianConsent>("/api/v1/me/guardian-consent", { ...guardianForm, scopes: [...guardianForm.scopes] });
    if (disposed) return;
    guardianConsent.value = result;
    guardianDevCode.value = "";
    guardianForm.code = "";
    toast.success("监护授权已生效");
  } catch (error) {
    guardianUnconfirmed.value = error instanceof ApiError && error.commitUnconfirmed;
    actionFailed("guardian", error);
  } finally {
    guardianSubmitting.value = false;
  }
}

async function revokeGuardianConsent() {
  if (guardianSubmitting.value || guardianUnconfirmed.value) return;
  if (!window.confirm("撤销后，儿童账号将暂停公开发布、语音克隆和新增素材上传。确定继续吗？")) return;
  guardianSubmitting.value = true;
  invalidate("guardian");
  actionErrors.guardian = "";
  try {
    const result = await api.delete<GuardianConsent>("/api/v1/me/guardian-consent");
    if (disposed) return;
    guardianConsent.value = result;
    toast.success("监护授权已撤销");
    guardianForm.policyVersion = "";
  } catch (error) {
    guardianUnconfirmed.value = error instanceof ApiError && error.commitUnconfirmed;
    actionFailed("guardian", error);
  } finally {
    guardianSubmitting.value = false;
  }
}

function formatGuardianPhone(value: string) {
  return value.replace(/^(\d{3})\d{4}(\d{4})$/, "$1****$2");
}

async function signOut() {
  if ((dirty.value || profileUnconfirmed.value) && !window.confirm("个人资料仍有未保存或未确认的修改，确定退出登录吗？")) return;
  savedForm.value = JSON.stringify(form);
  profileUnconfirmed.value = false;
  await session.logout();
  await router.push("/login");
}

async function revokeSession(sessionID: string) {
  if (sessionRevoking.value || sessions.value.find((item) => item.id === sessionID)?.current) return;
  sessionRevoking.value = sessionID;
  invalidate("sessions");
  actionErrors.sessions = "";
  try {
    await api.delete(`/api/v1/me/sessions/${sessionID}`);
    if (disposed) return;
    toast.success("该设备已退出登录");
    await loadResource("sessions");
  } catch (error) {
    actionFailed("sessions", error);
  } finally {
    sessionRevoking.value = "";
  }
}

async function revokeOtherSessions() {
  if (sessionRevoking.value) return;
  if (!window.confirm("退出除当前设备外的所有登录会话？")) return;
  sessionRevoking.value = "all";
  invalidate("sessions");
  actionErrors.sessions = "";
  try {
    const result = await api.post<{ revoked: number }>("/api/v1/me/sessions/revoke-others");
    if (disposed) return;
    toast.success(`已退出 ${result.revoked} 个其他会话`);
    await loadResource("sessions");
  } catch (error) {
    actionFailed("sessions", error);
  } finally {
    sessionRevoking.value = "";
  }
}

function setTab(tab: Tab) {
  activeTab.value = tab;
  void router.replace({ query: { ...route.query, tab } });
}

function agreementLink(title: string) { return `${SITE_BASE_URL}/${title.includes("隐私") ? "privacy" : "terms"}`; }

watch(() => [route.query.tab, isProtectedMinor.value], () => {
  const candidate = route.query.tab;
  activeTab.value = visibleTabs.value.find((tab) => tab.key === candidate)?.key ?? "profile";
}, { immediate: true });

onBeforeRouteLeave(() => {
  if (saving.value || deletionSubmitting.value || guardianSubmitting.value) return false;
  return !dirty.value && !profileUnconfirmed.value || window.confirm("个人资料仍有未保存或未确认的修改，确定离开吗？");
});

function beforeUnload(event: BeforeUnloadEvent) {
  if (!dirty.value && !profileUnconfirmed.value && !saving.value) return;
  event.preventDefault();
  event.returnValue = "";
}
onMounted(() => window.addEventListener("beforeunload", beforeUnload));
onMounted(load);
onBeforeUnmount(() => {
  disposed = true;
  resourceKeys.forEach(invalidate);
  window.removeEventListener("beforeunload", beforeUnload);
  if (guardianCodeTimer) window.clearInterval(guardianCodeTimer);
});
</script>

<template>
  <div class="profile-view">
    <section class="profile-hero">
      <div class="profile-identity">
        <span class="profile-avatar">{{ session.initial }}</span>
        <div><p class="eyebrow">YOUR SPACE</p><h2>{{ user?.nickname }}</h2><span>{{ plan?.name || "免费版" }} · {{ joinedAt }}加入</span></div>
      </div>
      <div class="profile-stats">
        <div><strong>{{ profile?.stats.works ?? '—' }}</strong><span>作品</span></div>
        <div><strong>{{ profile?.stats.published ?? '—' }}</strong><span>已发布</span></div>
        <div><strong>{{ profile?.stats.likes ?? '—' }}</strong><span>获喜欢</span></div>
        <div><strong>{{ account?.balance ?? '—' }}</strong><span>积分</span></div>
      </div>
      <div class="profile-actions"><button class="secondary-button" :disabled="checkingIn" @click="checkin"><AppIcon name="calendar" :size="15" /> {{ checkingIn ? "签到中…" : "签到" }}</button><RouterLink class="primary-button" to="/billing">管理会员</RouterLink></div>
    </section>

    <div class="profile-layout">
      <aside class="profile-nav">
        <button v-for="tab in visibleTabs" :key="tab.key" :class="{ active: activeTab === tab.key }" :aria-current="activeTab === tab.key ? 'page' : undefined" @click="setTab(tab.key)"><AppIcon :name="tab.icon" :size="17" /><span>{{ tab.label }}</span><b v-if="tab.key === 'notifications' && unread">{{ unread }}</b></button>
        <div class="profile-nav-foot"><button :disabled="saving || deletionSubmitting || guardianSubmitting" @click="signOut"><AppIcon name="logout" :size="16" /> 退出登录</button><a :href="SITE_BASE_URL" target="_blank" rel="noreferrer"><AppIcon name="external" :size="15" /> 公共站</a></div>
      </aside>

      <main class="profile-content">
        <div v-if="loadError && currentResource" class="profile-error" role="alert"><span>{{ loadError }}</span><button class="secondary-button" :disabled="resourceBusy[currentResource] || saving || deletionSubmitting || guardianSubmitting || !!sessionRevoking" @click="loadResource(currentResource)">{{ resourceBusy[currentResource] ? '加载中…' : '重新加载本区' }}</button></div>
        <div v-if="actionErrors[activeTab]" class="profile-error" role="alert"><span>{{ actionErrors[activeTab] }}</span><button v-if="deletionUnconfirmed && activeTab === 'privacy'" class="secondary-button" :disabled="resourceBusy.privacy" @click="loadResource('privacy')">查询注销状态</button><button v-else-if="guardianUnconfirmed && activeTab === 'guardian'" class="secondary-button" :disabled="resourceBusy.guardian" @click="loadResource('guardian')">查询授权状态</button><button v-else-if="currentResource && currentResource !== 'profile'" class="secondary-button" :disabled="resourceBusy[currentResource] || deletionSubmitting || guardianSubmitting || !!sessionRevoking || agreeing" @click="loadResource(currentResource)">刷新本区</button></div>
        <div v-if="loading" class="profile-loading" role="status" aria-label="正在加载本区"><div class="skeleton" /><div class="skeleton" /></div>

        <div v-else-if="currentResource && !resourceLoaded[currentResource]" class="profile-card small-empty">本区数据尚未加载成功，请重试。其他分区仍可使用。</div>

        <section v-else-if="activeTab === 'profile'" class="profile-card">
          <div class="profile-card-head"><div><p class="eyebrow">PROFILE</p><h3>个人资料</h3><p>昵称与简介可用于作品作者展示；手机号、邮箱不会作为公开简介。</p></div><button class="primary-button" :disabled="saving || profileUnconfirmed || !dirty" @click="saveProfile">{{ saving ? "保存中…" : dirty ? "保存修改" : "已保存" }}</button></div>
          <div v-if="profileUnconfirmed" class="profile-reconcile">
            <p>本地修改已保留，请查询服务器上的资料后再决定如何保存。</p>
            <button class="secondary-button" :disabled="resourceBusy.profile" @click="inspectProfile">{{ resourceBusy.profile ? '查询中…' : '查询服务器资料' }}</button>
            <template v-if="reconciledProfile">
              <dl><dt>服务器昵称</dt><dd>{{ reconciledProfile.nickname }}</dd><dt>邮箱</dt><dd>{{ reconciledProfile.email || '未填写' }}</dd><dt>简介</dt><dd>{{ reconciledProfile.bio || '未填写' }}</dd><dt>水印</dt><dd>{{ reconciledProfile.exportWatermark || '平台默认水印' }}</dd><dt>内容语言</dt><dd>{{ reconciledProfile.preferredContentLanguage }}</dd><dt>儿童模式</dt><dd>{{ reconciledProfile.kidMode ? '开启' : '关闭' }}</dd></dl>
              <div class="profile-reconcile-actions"><button class="secondary-button" :disabled="resourceBusy.profile" @click="resolveProfile(true)">采用服务器资料</button><button class="primary-button" :disabled="resourceBusy.profile" @click="resolveProfile(false)">已核对，保留本地编辑</button></div>
            </template>
          </div>
          <div class="profile-avatar-row"><span class="profile-avatar large">{{ form.nickname.slice(0, 1) || "星" }}</span><div><strong>头像</strong><p>头像会根据昵称与品牌色自动生成，作品页会同步展示。</p><span class="badge draft">自动生成</span></div></div>
          <div class="profile-form-grid">
            <label class="field"><span>昵称</span><input v-model="form.nickname" maxlength="24" /></label>
            <label class="field"><span>手机号</span><input :value="user?.phone" disabled /><small class="field-hint">修改手机号需要重新验证</small></label>
            <label class="field"><span>邮箱</span><input v-model="form.email" type="email" placeholder="用于接收发票和通知" /></label>
            <label class="field"><span>内容语言</span><select v-model="form.preferredContentLanguage"><option value="zh-CN">简体中文</option><option value="en-US">English</option></select></label>
            <label class="field full"><span>个人简介</span><textarea v-model="form.bio" rows="4" maxlength="160" placeholder="介绍一下你自己，或者你希望创作什么故事。" /><small class="field-hint">{{ form.bio.length }}/160</small></label>
            <label class="field full"><span>自定义导出水印 <small>畅享版及以上</small></span><input v-model="form.exportWatermark" maxlength="30" placeholder="例如：林小满原创故事 · 请勿转载" /><small class="field-hint">留空时使用「星页 · AI 创作」；免费版导出始终保留平台 AIGC 水印。</small></label>
          </div>
          <div class="profile-toggle-row"><div><strong>儿童模式</strong><p>开启后使用更严格的审核与更小的数据收集范围。修改后需保存。</p></div><label class="switch"><input v-model="form.kidMode" type="checkbox" aria-label="儿童模式" /><i /></label></div>
          <p class="profile-draft-note" role="status">{{ saving ? '正在保存；继续编辑的内容会保留，保存完成后可再次提交。' : dirty ? '有未保存的修改。切换分区会保留输入。' : '当前资料已同步。' }}</p>
        </section>

        <section v-else-if="activeTab === 'notifications'" class="profile-card">
          <div class="profile-card-head"><div><p class="eyebrow">NOTIFICATIONS</p><h3>通知</h3><p>系统、审核、积分和任务完成提醒。</p></div><span class="badge pending">{{ unread }} 条未读</span></div>
          <div v-if="notifications.length" class="notification-list">
            <button v-for="item in notifications" :key="item.id" :disabled="reading.has(item.id)" :class="{ unread: !item.read }" @click="markRead(item)"><span class="notification-icon" :class="item.kind"><AppIcon :name="item.kind === 'review' ? 'shield' : item.kind === 'billing' ? 'credit' : item.kind === 'job' ? 'sparkles' : 'bell'" :size="17" /></span><span><strong>{{ item.title }}</strong><p>{{ item.body }}</p><small>{{ new Date(item.createdAt).toLocaleString("zh-CN") }} · {{ reading.has(item.id) ? '更新中' : item.read ? '已读' : '点击标记已读' }}</small></span><i v-if="!item.read" /></button>
          </div>
          <div v-else class="small-empty">暂时没有通知</div>
        </section>

        <section v-else-if="activeTab === 'agreements'" class="profile-card">
          <div class="profile-card-head"><div><p class="eyebrow">CONSENT & PRIVACY</p><h3>协议与隐私</h3><p>当前已同意版本：{{ user?.agreementVersion || '尚未确认' }}。请阅读全文后确认。</p></div><button class="primary-button" :disabled="agreeing" @click="acceptAgreements">{{ agreeing ? '确认中…' : '确认当前版本' }}</button></div>
          <div class="agreement-list">
            <article v-for="agreement in agreements" :key="agreement.title"><span class="agreement-icon"><AppIcon name="file" :size="19" /></span><div><strong>{{ agreement.title }}</strong><p>{{ agreement.summary }}</p><small>版本 {{ agreement.version }} · 生效于 {{ new Date(agreement.effectiveAt).toLocaleDateString("zh-CN") }}</small></div><a :href="agreementLink(agreement.title)" target="_blank" rel="noopener">查看全文</a></article>
          </div>
          <div class="privacy-note"><AppIcon name="shield" :size="18" /><div><strong>数据最小化</strong><p>我们只收集完成服务所必要的信息。儿童账号不会默认公开作品，也不会在未经监护人授权时使用语音克隆。</p></div></div>
        </section>

        <section v-else-if="activeTab === 'guardian'" class="profile-card">
          <div class="profile-card-head"><div><p class="eyebrow">GUARDIAN CONSENT</p><h3>监护授权</h3><p>儿童账号的公开作品、语音克隆和素材上传需要可验证的监护人、教师或学校授权。</p></div><span class="badge" :class="guardianConsent?.status === 'active' ? 'success' : 'pending'">{{ guardianConsent?.status === "active" ? "授权生效中" : "尚未授权" }}</span></div>
          <div v-if="!isProtectedMinor" class="privacy-note"><AppIcon name="user" :size="18" /><div><strong>当前账号无需监护授权</strong><p>该页面用于儿童模式或未成年人账号。普通成年创作者可直接使用作品发布与语音能力。</p></div></div>
          <template v-else-if="guardianConsent?.status === 'active'">
            <div class="guardian-consent-card">
              <span class="guardian-seal"><AppIcon name="shield" :size="24" /></span>
              <div class="guardian-consent-main"><span>授权已通过手机验证码验证</span><h4>{{ guardianConsent.guardianName }} · {{ guardianRelationshipLabels[guardianConsent.relationship] || guardianConsent.relationship }}</h4><p>{{ formatGuardianPhone(guardianConsent.guardianPhone) }} · 政策版本 {{ guardianConsent.policyVersion }}</p></div>
              <button class="secondary-button" :disabled="guardianSubmitting || guardianUnconfirmed" @click="revokeGuardianConsent">{{ guardianSubmitting ? '撤销中…' : '撤销授权' }}</button>
            </div>
            <div class="guardian-scope-list"><span>已授权范围</span><div><b v-for="scope in guardianConsent.scopes" :key="scope"><AppIcon name="check" :size="13" />{{ guardianScopeLabels[scope] || scope }}</b></div></div>
            <div class="guardian-dates"><span>验证时间 {{ new Date(guardianConsent.verifiedAt).toLocaleString("zh-CN") }}</span><span>有效期至 {{ new Date(guardianConsent.expiresAt).toLocaleDateString("zh-CN") }}</span></div>
            <div class="privacy-note"><AppIcon name="lock" :size="18" /><div><strong>撤销后的影响</strong><p>将停止新的公开发布、语音克隆和素材上传；已公开作品会下架，草稿保留在作品管理中。</p></div></div>
          </template>
          <fieldset v-else class="guardian-form profile-fields" :disabled="guardianSubmitting || guardianCodeSending || guardianUnconfirmed">
            <div class="guardian-gate-note"><span class="account-data-icon"><AppIcon name="users" :size="20" /></span><div><strong>由监护人完成验证</strong><p>验证码会发送到监护人手机号。请由父母、法定监护人、教师或学校管理员本人在场完成。</p></div></div>
            <div class="profile-form-grid">
              <label class="field"><span>监护人姓名</span><input v-model="guardianForm.guardianName" maxlength="30" placeholder="真实姓名" /></label>
              <label class="field"><span>与儿童的关系</span><select v-model="guardianForm.relationship"><option value="parent">父母</option><option value="guardian">法定监护人</option><option value="teacher">教师</option><option value="school">学校/机构</option></select></label>
              <label class="field full"><span>监护人手机号</span><input v-model="guardianForm.guardianPhone" inputmode="tel" maxlength="11" placeholder="用于接收验证码，不能与儿童账号相同" /></label>
            </div>
            <div class="guardian-scope-picker">
              <span>申请授权范围</span>
              <label v-for="(label, scope) in guardianScopeLabels" :key="scope"><input v-model="guardianForm.scopes" type="checkbox" :value="scope" /><span><strong>{{ label }}</strong><small>{{ scope === "data_processing" ? "上传照片、录音以及提交 AI 生成提示词" : scope === "publish" ? "将作品提交审核并公开到广场" : "创建专属音色或处理真实录音" }}</small></span></label>
            </div>
            <div class="guardian-code-row">
              <label class="field"><span>验证码</span><input v-model="guardianForm.code" inputmode="numeric" maxlength="6" placeholder="6 位验证码" /></label>
              <button class="secondary-button" :disabled="guardianCodeSending || guardianCodeCountdown > 0" @click="requestGuardianCode">{{ guardianCodeSending ? "发送中…" : guardianCodeCountdown > 0 ? `${guardianCodeCountdown}s 后重发` : "发送验证码" }}</button>
            </div>
            <div v-if="guardianDevCode" class="guardian-dev-code">开发环境验证码：<strong>{{ guardianDevCode }}</strong></div>
            <label class="guardian-confirm"><input v-model="guardianForm.policyVersion" type="checkbox" true-value="2026-01" false-value="" /><span>监护人已阅读并同意《儿童与未成年人保护规则》《隐私政策》和 AIGC 内容规范，并确认上述授权范围。</span></label>
            <button class="primary-button" :disabled="guardianSubmitting || !guardianForm.policyVersion || guardianForm.scopes.length === 0" @click="submitGuardianConsent">{{ guardianSubmitting ? "验证中…" : "提交并验证授权" }}</button>
          </fieldset>
        </section>

        <section v-else-if="activeTab === 'privacy'" class="profile-card">
          <div class="profile-card-head"><div><p class="eyebrow">ACCOUNT & DATA</p><h3>账号与数据</h3><p>随时导出你的个人数据，或申请注销账号。</p></div><span class="badge success">数据可携带</span></div>
          <div class="account-data-block">
            <span class="account-data-icon"><AppIcon name="download" :size="20" /></span>
            <div><strong>导出个人数据</strong><p>包含个人资料、作品与文档、视频项目、任务、积分明细、订单、发票、评论与通知。文件以 JSON 下载，链接 7 天有效。</p></div>
            <button class="secondary-button" :disabled="exportingData" @click="exportData"><AppIcon name="download" :size="15" /> {{ exportingData ? "生成中…" : "生成数据包" }}</button>
          </div>
          <div class="account-data-block">
            <span class="account-data-icon"><AppIcon name="shield" :size="20" /></span>
            <div><strong>注销影响说明</strong><p>提交后进入 7 天冷静期，期间可撤销。生效后账号停用、手机号/邮箱/昵称等资料匿名化，登录凭证清除，作品下架并从公开广场移除。依法需要保留的订单、发票和财务记录不会立即删除。</p></div>
          </div>

          <div v-if="deletion?.status === 'pending'" class="deletion-pending">
            <div class="deletion-pending-head"><span class="account-data-icon danger"><AppIcon name="clock" :size="20" /></span><div><strong>账号将在 {{ new Date(deletion.scheduledAt).toLocaleString("zh-CN") }} 停用</strong><p>申请时间 {{ new Date(deletion.requestedAt).toLocaleString("zh-CN") }}。在冷静期结束前，你仍可以使用并导出全部个人数据。</p></div></div>
            <button class="secondary-button" :disabled="deletionSubmitting || deletionUnconfirmed" @click="cancelDeletion"><AppIcon name="undo" :size="15" /> {{ deletionSubmitting ? '撤销中…' : '撤销注销申请' }}</button>
          </div>
          <fieldset v-else class="deletion-form profile-fields" :disabled="deletionSubmitting || deletionUnconfirmed">
            <div class="deletion-form-head"><span class="account-data-icon danger"><AppIcon name="trash" :size="20" /></span><div><strong>申请注销账号</strong><p>建议先导出个人数据。注销申请需要密码确认。</p></div></div>
            <label class="field"><span>当前密码</span><input v-model="deletionForm.password" type="password" autocomplete="current-password" placeholder="输入当前登录密码" /></label>
            <label class="field"><span>注销原因 <small class="field-hint">选填</small></span><textarea v-model="deletionForm.reason" rows="3" maxlength="200" placeholder="帮助我们理解你的决定，也可以留空。" /></label>
            <label class="deletion-confirm"><input v-model="deletionForm.confirmed" type="checkbox" /><span>我已阅读注销影响说明，并确认在 7 天冷静期后停用账号、删除可删除的个人数据。</span></label>
            <button class="deletion-submit" :disabled="deletionSubmitting || !deletionForm.confirmed || !deletionForm.password" @click="requestDeletion">{{ deletionSubmitting ? "提交中…" : "提交注销申请" }}</button>
          </fieldset>
        </section>

        <section v-else-if="activeTab === 'feedback'" class="profile-card">
          <div class="profile-card-head"><div><p class="eyebrow">FEEDBACK</p><h3>需求与问题</h3><p>描述你遇到的问题或建议，处理结果会通过通知告知。</p></div></div>
          <label class="field"><span>问题或建议</span><textarea v-model="feedback.content" rows="7" placeholder="尽量描述你当时想完成什么、在哪里遇到了问题。" /></label>
          <label class="field"><span>联系方式 <small class="field-hint">选填</small></span><input v-model="feedback.contact" placeholder="手机号或邮箱" /></label>
          <button class="primary-button" :disabled="feedbackSending || feedbackUnconfirmed" @click="submitFeedback">{{ feedbackSending ? "提交中…" : "提交反馈" }}</button>
        </section>

        <section v-else class="profile-card">
          <div class="profile-card-head"><div><p class="eyebrow">SESSIONS</p><h3>设备与会话</h3><p>检查当前登录设备，发现异常时立即退出。</p></div><div class="session-head-actions"><span class="badge success">{{ sessions.length }} 个会话</span><button class="secondary-button" :disabled="!sessions.some(item => !item.current) || !!sessionRevoking" @click="revokeOtherSessions">{{ sessionRevoking === 'all' ? '退出中…' : '退出其他设备' }}</button></div></div>
          <div class="session-list"><article v-for="item in sessions" :key="item.id"><span class="session-icon"><AppIcon name="maximize" :size="19" /></span><div><strong>{{ item.device }} <span v-if="item.current" class="badge success">当前</span></strong><p>{{ item.ip || "未记录 IP" }}</p><small>最近活跃 {{ new Date(item.lastActive).toLocaleString("zh-CN") }}</small></div><button class="ghost-button" :disabled="item.current || !!sessionRevoking" @click="revokeSession(item.id)">{{ sessionRevoking === item.id ? '退出中…' : '退出' }}</button></article></div>
          <div v-if="!sessions.length" class="small-empty">当前没有有效会话记录。</div>
          <div class="privacy-note"><AppIcon name="shield" :size="18" /><div><strong>会话安全</strong><p>每次登录都会登记设备、IP 和最近活跃时间。退出单个设备或全部其他设备后，对应访问令牌和刷新令牌立即失效。</p></div></div>
        </section>
      </main>
    </div>
  </div>
</template>

<style src="./account/profile.css"></style>
