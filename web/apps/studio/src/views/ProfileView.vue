<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, reactive, ref, watch } from "vue";
import { onBeforeRouteLeave, useRoute, useRouter } from "vue-router";
import { ApiError, createRequestKey, formatApiError } from "@starpage/api-client";

import AppIcon from "../components/AppIcon.vue";
import { api, downloadPrivateFile, SITE_BASE_URL } from "../lib/api";
import { useSessionStore } from "../stores/session";
import { useToastStore } from "../stores/toast";
import type { Artifact, Notification, PointAccount, ProfileResponse, User } from "../types";
import { smsUnconfirmed, useSmsCode } from "./account/useSmsCode";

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
const exportError = ref("");
const deletionSubmitting = ref(false);
const showDeletionPassword = ref(false);
const guardianSubmitting = ref(false);
const guardianSendError = ref("");
const form = reactive({ nickname: "", bio: "", email: "", kidMode: false, preferredContentLanguage: "zh-CN", exportWatermark: "" });
const dirty = computed(() => savedForm.value !== "" && JSON.stringify(form) !== savedForm.value);
const feedback = reactive({ content: "", contact: "" });
const deletionForm = reactive({ password: "", reason: "", confirmed: false });
const guardianForm = reactive({
  guardianName: "",
  relationship: "parent",
  scopes: ["data_processing", "publish", "voice_clone"] as string[],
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
let disposed = false;
const tabs: Array<{ key: Tab; label: string; icon: string }> = [
  { key: "profile", label: "个人资料", icon: "user" },
  { key: "notifications", label: "通知", icon: "bell" },
  { key: "sessions", label: "设备与会话", icon: "maximize" },
  { key: "agreements", label: "协议与隐私", icon: "shield" },
  { key: "guardian", label: "监护授权", icon: "users" },
  { key: "privacy", label: "账号与数据", icon: "lock" },
  { key: "feedback", label: "需求反馈", icon: "edit" },
];
const unread = computed(() => notifications.value.filter((item) => !item.read).length);
const user = computed(() => profile.value?.user ?? session.user);
const avatarUrl = computed(() => user.value?.avatarUrl || "");
const loadedAvatar = ref("");
const initial = computed(() => Array.from(user.value?.nickname?.trim() || "星")[0]);
const guardianUserId = computed(() => session.signedIn && session.user && session.user.id === user.value?.id &&
  (session.user.minor || session.user.kidMode) ? session.user.id : "");
const isProtectedMinor = computed(() => !!guardianUserId.value);
const guardianBlocked = computed(() => !isProtectedMinor.value || activeTab.value !== "guardian" ||
  !resourceLoaded.guardian || resourceBusy.guardian || !!resourceErrors.guardian ||
  guardianSubmitting.value || guardianUnconfirmed.value);
const {
  phone: guardianPhone, validPhone: validGuardianPhone, code: guardianCode, devCode: guardianDevCode,
  sending: guardianCodeSending, restoring: guardianRestoring, countdown: guardianCodeCountdown, retryPending: guardianRetryPending,
  message: guardianCodeMessage, retryNotice: guardianRetryNotice, send: sendGuardianCode, clearCode: clearGuardianCode,
} = useSmsCode("guardian", () => guardianBlocked.value || guardianConsent.value?.status === "active", guardianSendError);
const sameGuardianPhone = computed(() => validGuardianPhone.value && guardianPhone.value.trim() === user.value?.phone);
const visibleTabs = computed(() => tabs.filter((tab) => tab.key !== "guardian" || isProtectedMinor.value));
const tabLabel = computed(() => tabs.find((tab) => tab.key === activeTab.value)?.label);
const account = computed(() => profile.value?.account ?? session.account);
const planName = computed(() => {
  if (!profile.value) return session.plan?.name;
  return profile.value.plan?.name || profile.value.subscription?.planName || "免费版";
});
const joinedAt = computed(() => {
  const createdAt = user.value?.createdAt;
  if (!createdAt || !Number.isFinite(Date.parse(createdAt))) return "";
  return new Date(createdAt).toLocaleDateString("zh-CN", { year: "numeric", month: "long" });
});
const stats = computed(() => [
  { label: "作品", value: profile.value?.stats?.works },
  { label: "已发布", value: profile.value?.stats?.published },
  { label: "收到喜欢", value: profile.value?.stats?.likes },
  { label: "积分", value: account.value?.balance },
].map(item => ({ label: item.label, text: item.value?.toLocaleString("zh-CN") ?? "—" })));
const longestStat = computed(() => Math.max(...stats.value.map(item => item.text.length)));
const actionNotice = ref<HTMLElement | null>(null);

function formatTime(value: string) {
  return Number.isFinite(Date.parse(value)) ? new Date(value).toLocaleString("zh-CN") : "未记录";
}

function formFromUser(value: User) {
  return { nickname: value.nickname, bio: value.bio || "", email: value.email || "", kidMode: value.kidMode, preferredContentLanguage: value.preferredContentLanguage || "zh-CN", exportWatermark: value.exportWatermark || "" };
}

function applyUser(value: User) {
  if (profile.value) profile.value = { ...profile.value, user: value };
  session.user = value;
}

async function loadResource(key: Resource): Promise<boolean> {
  if (disposed) return false;
  if (key === "guardian" && (!isProtectedMinor.value || resourceBusy.guardian ||
    (resourceLoaded.guardian && (guardianSubmitting.value || guardianCodeSending.value)))) return false;
  const version = ++resourceVersion[key];
  const generation = session.generation;
  resourceBusy[key] = true;
  resourceErrors[key] = "";
  try {
    const paths: Record<Resource, string> = { profile: "/api/v1/me", notifications: "/api/v1/me/notifications", sessions: "/api/v1/me/sessions", agreements: "/api/v1/me/agreements", privacy: "/api/v1/me/deletion", guardian: "/api/v1/me/guardian-consent" };
    const data = await api.get<unknown>(paths[key]);
    if (disposed || resourceVersion[key] !== version || generation !== session.generation) return false;
    if (key === "profile") {
      const value = data as ProfileResponse;
      if ((!savedForm.value || !dirty.value) && !saving.value && !profileUnconfirmed.value) {
        Object.assign(form, formFromUser(value.user));
        savedForm.value = JSON.stringify(form);
      }
      profile.value = value;
      session.applyProfile(value);
    } else if (key === "notifications") {
      notifications.value = (data as { items: Notification[] }).items ?? [];
      session.unreadNotifications = unread.value;
    } else if (key === "sessions") {
      sessions.value = (data ?? []) as typeof sessions.value;
    } else if (key === "agreements") {
      agreements.value = (data ?? []) as typeof agreements.value;
    } else if (key === "privacy") {
      deletion.value = data as DeletionRequest | null;
      deletionUnconfirmed.value = false;
    } else if (key === "guardian") {
      const consent = data as GuardianConsent | null;
      if (consent !== null && (consent?.minorUserId !== guardianUserId.value || consent.status !== "active")) {
        throw new Error("无法确认当前账号的监护授权，请重新查询。");
      }
      guardianConsent.value = consent;
      guardianUnconfirmed.value = false;
    }
    if (key !== "profile") actionErrors[key] = "";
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
  if (error instanceof ApiError && error.commitUnconfirmed) {
    actionErrors[tab] = tab === "profile"
      ? "资料保存结果暂未确认，本地修改已保留。"
      : "提交结果暂未确认，请先查询当前状态，避免重复操作。";
    return;
  }
  actionErrors[tab] = formatApiError(error);
}

async function inspectProfile() {
  if (resourceBusy.profile || saving.value) return;
  reconciledProfile.value = null;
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
  if (saving.value || profileUnconfirmed.value || !resourceLoaded.profile || !dirty.value) return;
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
  const generation = session.generation;
  actionErrors.notifications = "";
  invalidate("notifications");
  try {
    await api.post(`/api/v1/me/notifications/${notification.id}/read`);
    if (session.generation !== generation) return;
    notifications.value = notifications.value.map((item) => item.id === notification.id ? { ...item, read: true } : item);
    session.unreadNotifications = unread.value;
  } catch (error) {
    actionFailed("notifications", error);
  } finally {
    reading.delete(notification.id);
  }
}

async function submitFeedback() {
  if (feedbackSending.value || feedbackUnconfirmed.value) return;
  if (Array.from(feedback.content.trim()).length < 5) {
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
  exportError.value = "";
  try {
    const artifact = await api.post<Artifact>("/api/v1/me/data-export");
    if (disposed) return;
    if (!artifact?.url) throw new Error("数据包尚未返回可下载文件，请稍后重试。");
    await downloadPrivateFile(artifact.url, artifact.name || "starpage-personal-data.json", artifact);
    toast.success("个人数据导出已生成，下载链接 7 天内有效");
  } catch (error) {
    if (disposed) return;
    exportError.value = error instanceof ApiError && error.commitUnconfirmed
      ? "数据包生成结果暂未确认，请稍后再试。"
      : formatApiError(error);
  } finally {
    exportingData.value = false;
  }
}

async function requestDeletion() {
  if (deletionSubmitting.value || deletionUnconfirmed.value || !resourceLoaded.privacy) return;
  if (deletion.value && deletion.value.status !== "canceled") return;
  if (!deletionForm.confirmed) {
    toast.info("请确认你已了解注销影响");
    return;
  }
  if (!deletionForm.password) {
    toast.info("请输入当前密码以确认身份");
    return;
  }
  deletionSubmitting.value = true;
  showDeletionPassword.value = false;
  invalidate("privacy");
  actionErrors.privacy = "";
  try {
    const result = await api.post<DeletionRequest>("/api/v1/me/deletion", {
      password: deletionForm.password,
      reason: deletionForm.reason,
    });
    if (disposed) return;
    deletion.value = result;
    toast.success("注销申请已提交，7 天冷静期内可随时撤销");
  } catch (error) {
    deletionUnconfirmed.value = error instanceof ApiError && error.commitUnconfirmed;
    actionFailed("privacy", error);
  } finally {
    deletionSubmitting.value = false;
  }
}

async function cancelDeletion() {
  if (deletion.value?.status !== "pending" || deletionSubmitting.value || deletionUnconfirmed.value) return;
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

function requestGuardianCode() {
  if (guardianBlocked.value || guardianCodeSending.value || guardianCodeCountdown.value || guardianConsent.value?.status === "active") return;
  if (!validGuardianPhone.value || sameGuardianPhone.value) return;
  actionErrors.guardian = "";
  return sendGuardianCode();
}

async function submitGuardianConsent() {
  if (guardianBlocked.value || guardianCodeSending.value || guardianConsent.value?.status === "active") return;
  const guardianName = guardianForm.guardianName.trim();
  const code = guardianCode.value.trim();
  if (!guardianName || [...guardianName].length > 30 || !validGuardianPhone.value || sameGuardianPhone.value ||
    !/^[0-9]{6}$/.test(code) || !guardianForm.policyVersion || guardianForm.scopes.length === 0) {
    toast.info("请填写有效的监护人信息和 6 位数字验证码，并至少选择一项授权");
    return;
  }
  const generation = session.generation;
  guardianSubmitting.value = true;
  invalidate("guardian");
  guardianSendError.value = "";
  guardianCodeMessage.value = "";
  actionErrors.guardian = "";
  try {
    const result = await api.post<GuardianConsent>("/api/v1/me/guardian-consent", {
      ...guardianForm, guardianName, guardianPhone: guardianPhone.value.trim(), code, scopes: [...guardianForm.scopes],
    }, { headers: { "Idempotency-Key": createRequestKey() } });
    if (disposed || generation !== session.generation || !isProtectedMinor.value) return;
    if (result?.minorUserId !== guardianUserId.value || result.status !== "active") {
      throw new ApiError("监护授权结果暂未确认", 201, 1504);
    }
    guardianConsent.value = result;
    toast.success("监护授权已生效");
  } catch (error) {
    if (disposed || generation !== session.generation || !isProtectedMinor.value) return;
    guardianUnconfirmed.value = smsUnconfirmed(error) || (error instanceof ApiError && error.status === 409);
    if (guardianUnconfirmed.value) {
      clearGuardianCode();
      actionErrors.guardian = "监护授权结果暂未确认，请先查询授权状态，避免重复提交。";
    } else {
      if (error instanceof ApiError && error.status === 429) clearGuardianCode();
      if (error instanceof ApiError && error.status === 400) guardianCode.value = "";
      actionErrors.guardian = formatApiError(error);
    }
  } finally {
    guardianSubmitting.value = false;
  }
}

async function revokeGuardianConsent() {
  if (guardianBlocked.value || guardianCodeSending.value || guardianConsent.value?.status !== "active") return;
  if (!window.confirm("撤销后，儿童账号将暂停公开发布、语音克隆和新增素材上传。确定继续吗？")) return;
  const generation = session.generation;
  guardianSubmitting.value = true;
  invalidate("guardian");
  actionErrors.guardian = "";
  try {
    const result = await api.delete<GuardianConsent>("/api/v1/me/guardian-consent");
    if (disposed || generation !== session.generation || !isProtectedMinor.value) return;
    if (result?.minorUserId !== guardianUserId.value || result.status !== "revoked") {
      throw new ApiError("撤销结果暂未确认", 200, 1504);
    }
    guardianConsent.value = result;
    toast.success("监护授权已撤销");
  } catch (error) {
    if (disposed || generation !== session.generation || !isProtectedMinor.value) return;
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

watch(activeTab, () => { showDeletionPassword.value = false; });
watch(() => deletion.value?.status, (status) => {
  // 直接提交和未确认后查询到的申请都要清空确认凭据。
  if (status === "pending" || status === "completed") {
    deletionForm.password = "";
    deletionForm.reason = "";
    deletionForm.confirmed = false;
  }
});
watch(guardianUserId, (id) => {
  invalidate("guardian");
  resourceLoaded.guardian = false;
  resourceErrors.guardian = "";
  actionErrors.guardian = "";
  guardianConsent.value = null;
  guardianUnconfirmed.value = false;
  guardianPhone.value = "";
  guardianForm.guardianName = "";
  guardianForm.relationship = "parent";
  guardianForm.scopes = Object.keys(guardianScopeLabels);
  guardianForm.policyVersion = "";
  clearGuardianCode();
  if (id) void loadResource("guardian");
});
watch(guardianPhone, () => {
  guardianForm.policyVersion = "";
  if (!guardianUnconfirmed.value) actionErrors.guardian = "";
});
watch(() => guardianConsent.value?.status, (status, previous) => {
  if (status === "active") {
    clearGuardianCode();
    guardianSendError.value = "";
  }
  if (previous === "active" && status !== "active") guardianForm.policyVersion = "";
});
watch(() => actionErrors[activeTab.value], (message) => {
  if (message) actionNotice.value?.scrollIntoView({ block: "nearest" });
}, { flush: "post" });

onBeforeRouteLeave(() => {
  if (saving.value || deletionSubmitting.value || (guardianSubmitting.value && session.signedIn)) return false;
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
});
</script>

<template>
  <div class="profile-view">
    <section class="profile-hero" aria-label="账号概览">
      <div class="profile-identity">
        <span class="profile-avatar" aria-hidden="true">
          {{ initial }}
          <img
            v-if="avatarUrl" v-show="loadedAvatar === avatarUrl" :key="avatarUrl"
            v-media-src="avatarUrl" alt="" referrerpolicy="no-referrer"
            @load="loadedAvatar = avatarUrl" @error="loadedAvatar = ''"
          />
        </span>
        <div>
          <div class="profile-name">
            <h2>{{ user?.nickname || session.displayName }}</h2>
            <span v-if="planName" class="profile-plan">{{ planName }}</span>
          </div>
          <div v-if="joinedAt || user?.consecutiveCheckinDays" class="profile-meta">
            <time v-if="joinedAt" :datetime="user?.createdAt">{{ joinedAt }}加入</time>
            <span v-if="user?.consecutiveCheckinDays">连续签到 {{ user.consecutiveCheckinDays }} 天</span>
          </div>
        </div>
      </div>

      <dl
        class="profile-stats" :class="{ 'long-values': longestStat > 6 }"
        :style="{ '--stat-length': longestStat }" :aria-busy="resourceBusy.profile"
      >
        <div v-for="item in stats" :key="item.label">
          <dt>{{ item.label }}</dt>
          <dd>{{ item.text }}</dd>
        </div>
      </dl>

      <div class="profile-actions">
        <button class="secondary-button" :disabled="checkingIn" @click="checkin">
          <AppIcon name="calendar" :size="17" />{{ checkingIn ? "签到中…" : "签到" }}
        </button>
        <RouterLink class="primary-button" to="/billing"><AppIcon name="credit" :size="17" />管理会员</RouterLink>
      </div>
    </section>

    <div class="profile-layout">
      <nav class="profile-nav" :class="{ 'with-guardian': isProtectedMinor }" aria-label="个人中心分区">
        <button
          v-for="tab in visibleTabs" :key="tab.key" :class="{ active: activeTab === tab.key }"
          :aria-current="activeTab === tab.key ? 'page' : undefined" aria-controls="profile-panel"
          @click="setTab(tab.key)"
        >
          <AppIcon :name="tab.icon" :size="18" /><span>{{ tab.label }}</span>
          <b v-if="tab.key === 'notifications' && unread">{{ unread }}</b>
        </button>
        <div class="profile-nav-foot">
          <a :href="SITE_BASE_URL" target="_blank" rel="noreferrer"><AppIcon name="external" :size="17" />公共站</a>
          <button :disabled="saving || deletionSubmitting || guardianSubmitting" @click="signOut">
            <AppIcon name="logout" :size="17" />退出登录
          </button>
        </div>
      </nav>

      <section id="profile-panel" class="profile-content" :aria-label="tabLabel">
        <div v-if="loadError && currentResource" class="profile-error" role="alert">
          <div><strong>{{ tabLabel }}加载失败</strong><p>{{ loadError }}</p></div>
          <button
            class="secondary-button"
            :disabled="resourceBusy[currentResource] || saving || deletionSubmitting || guardianSubmitting || !!sessionRevoking"
            @click="currentResource === 'profile' && profileUnconfirmed ? inspectProfile() : loadResource(currentResource)"
          >
            <AppIcon name="refresh" :size="16" />重新加载本区
          </button>
        </div>
        <div v-if="actionErrors[activeTab]" ref="actionNotice" class="profile-error" role="alert">
          <span>{{ actionErrors[activeTab] }}</span>
          <button v-if="activeTab === 'profile' && profileUnconfirmed" class="secondary-button"
            :disabled="resourceBusy.profile" @click="inspectProfile">
            {{ resourceBusy.profile ? "查询中…" : "查询服务器资料" }}
          </button>
          <button v-else-if="activeTab === 'privacy' && deletionUnconfirmed" class="secondary-button"
            :disabled="resourceBusy.privacy" @click="loadResource('privacy')">
            {{ resourceBusy.privacy ? "查询中…" : "查询注销状态" }}
          </button>
          <button v-else-if="activeTab === 'guardian' && guardianUnconfirmed" class="secondary-button"
            :disabled="resourceBusy.guardian" @click="loadResource('guardian')">
            {{ resourceBusy.guardian ? "查询中…" : "查询授权状态" }}
          </button>
          <button v-else-if="currentResource && currentResource !== 'profile'" class="secondary-button"
            :disabled="resourceBusy[currentResource] || deletionSubmitting || guardianSubmitting || !!sessionRevoking || agreeing"
            @click="loadResource(currentResource)">
            {{ resourceBusy[currentResource] ? "刷新中…" : "刷新本区" }}
          </button>
        </div>
        <template v-if="currentResource && !resourceLoaded[currentResource]">
          <div v-if="!loadError" class="profile-loading" role="status" aria-label="正在加载本区">
            <span>正在加载{{ tabLabel }}…</span>
            <div class="skeleton" aria-hidden="true" /><div class="skeleton" aria-hidden="true" />
          </div>
        </template>

        <section v-else-if="activeTab === 'profile'" class="profile-card">
          <header class="profile-card-head">
            <h3>个人资料</h3>
            <span v-if="user?.id" class="profile-account-id">账号 ID <bdi>{{ user.id }}</bdi></span>
          </header>

          <div v-if="profileUnconfirmed && reconciledProfile" class="profile-reconcile">
            <strong role="status">已查到服务器资料，请与下方本地编辑内容核对。</strong>
            <dl>
              <dt>服务器昵称</dt><dd>{{ reconciledProfile.nickname }}</dd>
              <dt>邮箱</dt><dd>{{ reconciledProfile.email || "未填写" }}</dd>
              <dt>简介</dt><dd>{{ reconciledProfile.bio || "未填写" }}</dd>
              <dt>水印</dt><dd>{{ reconciledProfile.exportWatermark || "平台默认水印" }}</dd>
              <dt>内容语言</dt><dd>{{ reconciledProfile.preferredContentLanguage === "en-US" ? "English" : "简体中文" }}</dd>
              <dt>儿童模式</dt><dd>{{ reconciledProfile.kidMode ? "开启" : "关闭" }}</dd>
            </dl>
            <div class="profile-reconcile-actions">
              <button class="secondary-button" :disabled="resourceBusy.profile" @click="resolveProfile(true)">采用服务器资料</button>
              <button class="primary-button" :disabled="resourceBusy.profile" @click="resolveProfile(false)">已核对，保留本地编辑</button>
            </div>
          </div>

          <form class="profile-editor" aria-label="编辑个人资料" @submit.prevent="saveProfile">
            <section class="profile-group">
              <div>
                <h4>作者信息</h4>
                <p>昵称和简介可随作品公开展示。</p>
              </div>
              <div class="profile-form-grid">
                <div class="field full">
                  <div class="profile-label">
                    <label for="profile-nickname">昵称</label>
                    <small v-if="!avatarUrl" class="field-hint">头像取昵称首字</small>
                  </div>
                  <input id="profile-nickname" v-model="form.nickname" autocomplete="nickname" required maxlength="24" />
                </div>
                <div class="field full">
                  <div class="profile-label">
                    <label for="profile-bio">个人简介</label>
                    <small id="profile-bio-length" class="field-hint">{{ form.bio.length }}/160</small>
                  </div>
                  <textarea id="profile-bio" v-model="form.bio" rows="3" maxlength="160" aria-describedby="profile-bio-length"
                    placeholder="介绍一下自己，或是你想创作的故事。" />
                </div>
              </div>
            </section>

            <section class="profile-group">
              <div>
                <h4>联系方式</h4>
                <p>手机号和邮箱不会显示在公开简介中。</p>
              </div>
              <div class="profile-form-grid">
                <div class="field">
                  <label for="profile-phone">手机号</label>
                  <input id="profile-phone" type="tel" :value="user?.phone || '未绑定'" readonly aria-describedby="profile-phone-note" />
                  <small id="profile-phone-note" class="field-hint">修改手机号需要重新验证</small>
                </div>
                <div class="field">
                  <div class="profile-label">
                    <label for="profile-email">邮箱</label><small class="field-hint">选填</small>
                  </div>
                  <input id="profile-email" v-model="form.email" type="email" maxlength="254" autocomplete="email" placeholder="用于接收发票和通知" />
                </div>
              </div>
            </section>

            <section class="profile-group">
              <div>
                <h4>创作偏好</h4>
                <p>设置默认内容语言和导出水印。</p>
              </div>
              <div class="profile-form-grid">
                <label class="field">
                  <span>内容语言</span>
                  <select v-model="form.preferredContentLanguage">
                    <option value="zh-CN">简体中文</option>
                    <option value="en-US">English</option>
                  </select>
                </label>
                <div class="field">
                  <div class="profile-label">
                    <label for="profile-watermark">自定义导出水印</label><small class="field-hint">畅享版及以上</small>
                  </div>
                  <input id="profile-watermark" v-model="form.exportWatermark" maxlength="30" aria-describedby="profile-watermark-note"
                    placeholder="最多 30 个字符" />
                </div>
                <small id="profile-watermark-note" class="field-hint full">留空时使用「星页 · AI 创作」。免费版导出始终保留平台 AIGC 水印。</small>
              </div>
            </section>

            <div class="profile-toggle-row">
              <div>
                <h4>儿童模式</h4>
                <p id="profile-child-note">开启后将加强内容审核，减少数据收集。保存修改后生效。</p>
              </div>
              <label class="switch">
                <input v-model="form.kidMode" type="checkbox" aria-label="儿童模式" aria-describedby="profile-child-note" />
                <i aria-hidden="true" />
              </label>
            </div>
            <footer class="profile-save">
              <p class="profile-draft-note" :class="{ pending: dirty || profileUnconfirmed }" role="status">
                <AppIcon :name="dirty || profileUnconfirmed || saving ? 'clock' : 'check'" :size="17" />
                <span v-if="profileUnconfirmed">等待核对保存结果。</span>
                <span v-else-if="saving">正在保存，继续编辑的内容会保留。</span>
                <span v-else-if="dirty">有未保存的修改。切换分区会保留输入。</span>
                <span v-else>当前资料已同步。</span>
              </p>
              <button class="primary-button" type="submit" :disabled="saving || profileUnconfirmed || !dirty">
                {{ saving ? "保存中…" : profileUnconfirmed ? "待核对" : dirty ? "保存修改" : "已保存" }}
              </button>
            </footer>
          </form>
        </section>

        <section v-else-if="activeTab === 'notifications'" class="profile-card">
          <header class="profile-card-head">
            <h3>通知</h3>
            <span class="profile-status" :class="{ pending: unread }">{{ unread }} 条未读</span>
          </header>
          <div v-if="notifications.length" class="notification-list profile-list">
            <button
              v-for="item in notifications" :key="item.id" class="profile-entry"
              :disabled="item.read || reading.has(item.id)" :class="{ unread: !item.read }" @click="markRead(item)"
            >
              <span class="profile-icon" :class="item.kind">
                <AppIcon :name="item.kind === 'review' ? 'shield' : item.kind === 'billing' ? 'credit' : item.kind === 'job' ? 'sparkles' : 'bell'" :size="18" />
              </span>
              <span class="profile-entry-copy">
                <strong>{{ item.title }}</strong>
                <span>{{ item.body }}</span>
                <small>
                  <time :datetime="item.createdAt">{{ formatTime(item.createdAt) }}</time>
                  · {{ reading.has(item.id) ? "更新中" : item.read ? "已读" : "点击标记已读" }}
                </small>
              </span>
              <i v-if="!item.read" aria-hidden="true" />
            </button>
          </div>
          <div v-else class="small-empty"><AppIcon name="bell" :size="27" />暂时没有通知</div>
        </section>

        <section v-else-if="activeTab === 'agreements'" class="profile-card">
          <header class="profile-card-head">
            <div>
              <h3>协议与隐私</h3>
              <p v-if="user?.agreementVersion">
                当前已同意版本 {{ user.agreementVersion }}
                <time v-if="user.agreementAcceptedAt" :datetime="user.agreementAcceptedAt"> · {{ formatTime(user.agreementAcceptedAt) }}</time>
              </p>
              <p v-else-if="user">尚未确认协议，请先阅读协议全文。</p>
            </div>
            <button class="primary-button" :disabled="agreeing || !agreements.length" @click="acceptAgreements">
              {{ agreeing ? "确认中…" : "确认当前版本" }}
            </button>
          </header>
          <div v-if="agreements.length" class="agreement-list profile-list">
            <article v-for="agreement in agreements" :key="agreement.title" class="profile-entry">
              <span class="profile-icon"><AppIcon name="file" :size="19" /></span>
              <div class="profile-entry-copy">
                <strong>{{ agreement.title }}</strong>
                <p>{{ agreement.summary }}</p>
                <small>版本 {{ agreement.version }} · 生效于 {{ new Date(agreement.effectiveAt).toLocaleDateString("zh-CN") }}</small>
              </div>
              <a :href="agreementLink(agreement.title)" target="_blank" rel="noopener" :aria-label="'查看全文 ' + agreement.title">
                查看全文<AppIcon name="external" :size="15" />
              </a>
            </article>
          </div>
          <div v-else class="small-empty"><AppIcon name="file" :size="27" />暂无可确认的协议</div>
          <div class="privacy-note">
            <AppIcon name="shield" :size="19" />
            <div>
              <strong>数据最小化</strong>
              <p>我们只收集提供服务所需的信息。儿童账号默认不公开作品，使用语音克隆前需取得监护授权。</p>
            </div>
          </div>
        </section>

        <section v-else-if="activeTab === 'guardian'" class="profile-card">
          <header class="profile-card-head">
            <h3>监护授权</h3>
            <span class="profile-status" :class="{ pending: guardianUnconfirmed || !!resourceErrors.guardian || guardianConsent?.status !== 'active' }">
              {{ guardianUnconfirmed || resourceErrors.guardian ? "授权状态待确认" : guardianConsent?.status === "active" ? "授权生效中" : "尚未授权" }}
            </span>
          </header>
          <div v-if="!isProtectedMinor" class="small-empty">当前账号无需监护授权</div>
          <template v-else-if="guardianConsent?.status === 'active'">
            <div class="guardian-consent-card">
              <span class="profile-icon"><AppIcon name="shield" :size="21" /></span>
              <div class="guardian-consent-main">
                <h4>{{ guardianConsent.guardianName }} · {{ guardianRelationshipLabels[guardianConsent.relationship] || guardianConsent.relationship }}</h4>
                <p>已验证手机 {{ formatGuardianPhone(guardianConsent.guardianPhone) }} · 政策版本 {{ guardianConsent.policyVersion }}</p>
              </div>
            </div>
            <div class="guardian-scope-list">
              <strong>已授权范围</strong>
              <div>
                <span v-for="scope in guardianConsent.scopes" :key="scope" class="profile-status">
                  <AppIcon name="check" :size="15" />{{ guardianScopeLabels[scope] || scope }}
                </span>
              </div>
            </div>
            <div class="guardian-dates">
              <span>验证时间 {{ formatTime(guardianConsent.verifiedAt) }}</span>
              <span>有效期至 {{ new Date(guardianConsent.expiresAt).toLocaleDateString("zh-CN") }}</span>
            </div>
            <div class="profile-danger guardian-revoke">
              <div>
                <h4>撤销后的影响</h4>
                <p>暂停新的公开发布、语音克隆和素材上传。已公开作品会下架，草稿保留在作品管理中。</p>
              </div>
              <button class="secondary-button" :disabled="guardianBlocked || guardianCodeSending" @click="revokeGuardianConsent">
                {{ guardianSubmitting ? "撤销中…" : "撤销授权" }}
              </button>
            </div>
          </template>
          <form v-else aria-label="申请监护授权" @submit.prevent="submitGuardianConsent">
            <fieldset class="guardian-form profile-fields" :disabled="guardianBlocked || guardianCodeSending">
              <div class="guardian-gate-note">
                <span class="profile-icon"><AppIcon name="users" :size="20" /></span>
                <div>
                  <h4>由监护人完成验证</h4>
                  <p>儿童账号公开作品、使用语音克隆或上传素材前，请由父母、法定监护人、教师或学校管理员本人在场授权。</p>
                </div>
              </div>
              <div class="profile-form-grid">
                <label class="field">
                  <span>监护人姓名</span>
                  <input v-model="guardianForm.guardianName" maxlength="30" required placeholder="真实姓名" />
                </label>
                <label class="field">
                  <span>与儿童的关系</span>
                  <select v-model="guardianForm.relationship">
                    <option v-for="(label, key) in guardianRelationshipLabels" :key="key" :value="key">{{ label }}</option>
                  </select>
                </label>
                <div class="field full">
                  <label for="guardian-phone">监护人手机号</label>
                  <input id="guardian-phone" v-model="guardianPhone" type="tel" inputmode="numeric" maxlength="11" required
                    :aria-invalid="sameGuardianPhone || (!!guardianPhone && !validGuardianPhone)"
                    aria-describedby="guardian-phone-note" placeholder="11 位手机号" />
                  <small id="guardian-phone-note" class="field-hint">
                    {{ sameGuardianPhone ? "监护人手机号不能与儿童账号手机号相同。" : guardianPhone && !validGuardianPhone ? "请输入有效的 11 位手机号。" : "验证码将发至此号码，请使用与儿童账号不同的手机号。" }}
                  </small>
                </div>
              </div>
              <div class="guardian-scope-picker" role="group" aria-labelledby="guardian-scope-heading">
                <div class="profile-label">
                  <strong id="guardian-scope-heading">申请授权范围</strong>
                  <small class="field-hint">至少选择一项</small>
                </div>
                <label v-for="(label, scope) in guardianScopeLabels" :key="scope">
                  <input v-model="guardianForm.scopes" type="checkbox" :value="scope" />
                  <span>
                    <strong>{{ label }}</strong>
                    <small>{{ scope === "data_processing" ? "上传照片、录音以及提交 AI 生成提示词" : scope === "publish" ? "将作品提交审核并公开到广场" : "创建专属音色或处理真实录音" }}</small>
                  </span>
                </label>
              </div>
              <div class="guardian-code-row">
                <label class="field">
                  <span>验证码</span>
                  <input v-model="guardianCode" inputmode="numeric" autocomplete="one-time-code" maxlength="6" required
                    placeholder="6 位验证码" @input="guardianSendError = ''; actionErrors.guardian = ''" />
                </label>
                <button class="secondary-button" type="button"
                  :disabled="!validGuardianPhone || sameGuardianPhone || guardianRestoring || guardianCodeSending || guardianCodeCountdown > 0" @click="requestGuardianCode">
                  {{ guardianCodeSending ? "发送中…" : guardianCodeCountdown > 0 ? guardianCodeCountdown + " 秒后重发" : guardianRetryPending ? "重试发送" : "发送验证码" }}
                </button>
              </div>
              <div v-if="guardianSendError || (guardianRetryNotice && !actionErrors.guardian)" class="profile-error" role="alert">
                {{ guardianSendError || guardianRetryNotice }}
              </div>
              <small v-else-if="guardianCodeMessage" class="field-hint" role="status">{{ guardianCodeMessage }}</small>
              <div v-if="guardianDevCode" class="guardian-dev-code" role="status">开发环境验证码 <strong>{{ guardianDevCode }}</strong></div>
              <label class="guardian-confirm">
                <input v-model="guardianForm.policyVersion" type="checkbox" true-value="2026-01" false-value="" required />
                <span>监护人已阅读并同意《儿童与未成年人保护规则》《隐私政策》和 AIGC 内容规范，并确认上述授权范围。</span>
              </label>
              <button class="primary-button" type="submit" :disabled="guardianSubmitting || sameGuardianPhone || !guardianForm.policyVersion || !guardianForm.scopes.length">
                {{ guardianSubmitting ? "验证中…" : "提交并验证授权" }}
              </button>
            </fieldset>
          </form>
        </section>

        <section v-else-if="activeTab === 'privacy'" class="profile-card">
          <header class="profile-card-head">
            <h3>账号与数据</h3>
          </header>
          <div class="account-data-block">
            <span class="profile-icon"><AppIcon name="download" :size="20" /></span>
            <div>
              <h4>导出个人数据</h4>
              <p>数据包包含个人资料、作品与文档、视频项目、任务、积分明细、订单、发票、评论和通知。文件格式为 JSON，下载链接 7 天有效。</p>
            </div>
            <button class="secondary-button" :disabled="exportingData" @click="exportData">
              {{ exportingData ? "生成中…" : "生成数据包" }}
            </button>
          </div>
          <p v-if="exportError" class="profile-error" role="alert">{{ exportError }}</p>

          <section class="profile-danger" aria-labelledby="deletion-heading">
            <div class="deletion-form-head">
              <span class="profile-icon"><AppIcon :name="deletion?.status === 'pending' ? 'clock' : 'trash'" :size="20" /></span>
              <div>
                <h4 id="deletion-heading">{{ deletion?.status === "pending" ? "注销冷静期" : deletion?.status === "completed" ? "账号已注销" : "申请注销账号" }}</h4>
                <p v-if="deletion?.status === 'canceled'" role="status">
                  上次注销申请已撤销<time v-if="deletion.canceledAt" :datetime="deletion.canceledAt"> · {{ formatTime(deletion.canceledAt) }}</time>
                </p>
                <p v-else-if="deletion?.status === 'completed' && deletion.completedAt">生效时间 {{ formatTime(deletion.completedAt) }}</p>
              </div>
            </div>

            <div v-if="deletion?.status === 'pending'" class="deletion-pending">
              <div>
                <strong>账号将在 {{ formatTime(deletion.scheduledAt) }} 停用</strong>
                <p>申请时间 {{ formatTime(deletion.requestedAt) }}。在冷静期结束前，仍可使用账号、导出个人数据或撤销申请。</p>
              </div>
              <button class="secondary-button" :disabled="deletionSubmitting || deletionUnconfirmed" @click="cancelDeletion">
                <AppIcon name="undo" :size="16" />{{ deletionSubmitting ? "撤销中…" : "撤销注销申请" }}
              </button>
            </div>
            <div id="deletion-impact" class="deletion-impact">
              <strong>注销影响说明</strong>
              <ul>
                <li>提交后有 7 天冷静期，期间可撤销申请。请提前导出需要保留的数据。</li>
                <li>注销生效后，账号停用，手机号、邮箱和昵称等资料将被匿名化，登录凭证清除，作品从公开广场下架。</li>
                <li>依法需要保留的订单、发票和财务记录不会立即删除。</li>
              </ul>
            </div>

            <fieldset v-if="!deletion || deletion.status === 'canceled'" class="deletion-form profile-fields"
              aria-labelledby="deletion-heading" aria-describedby="deletion-impact" :disabled="deletionSubmitting || deletionUnconfirmed">
              <div class="field">
                <label for="deletion-password">当前密码</label>
                <div class="profile-password">
                  <input id="deletion-password" v-model="deletionForm.password" :type="showDeletionPassword ? 'text' : 'password'"
                    autocomplete="current-password" placeholder="输入当前登录密码以确认身份" />
                  <button type="button" :aria-label="showDeletionPassword ? '隐藏密码' : '显示密码'" :aria-pressed="showDeletionPassword"
                    @click="showDeletionPassword = !showDeletionPassword">
                    <AppIcon :name="showDeletionPassword ? 'eye-off' : 'eye'" :size="18" />
                  </button>
                </div>
              </div>
              <div class="field">
                <div class="profile-label">
                  <label for="deletion-reason">注销原因</label>
                  <small class="field-hint">选填 · {{ deletionForm.reason.length }}/200</small>
                </div>
                <textarea id="deletion-reason" v-model="deletionForm.reason" rows="3" maxlength="200" placeholder="可以告诉我们你的原因。" />
              </div>
              <label class="deletion-confirm">
                <input v-model="deletionForm.confirmed" type="checkbox" />
                <span>我已阅读注销影响说明，并确认在 7 天冷静期后停用账号、删除可删除的个人数据。</span>
              </label>
              <button class="deletion-submit" type="button" :disabled="deletionSubmitting || !deletionForm.confirmed || !deletionForm.password" @click="requestDeletion">
                {{ deletionSubmitting ? "提交中…" : "提交注销申请" }}
              </button>
            </fieldset>
          </section>
        </section>

        <section v-else-if="activeTab === 'feedback'" class="profile-card">
          <header class="profile-card-head">
            <div><h3>需求与问题</h3><p>处理结果会通过工作台通知告知。</p></div>
          </header>
          <form class="profile-feedback" @submit.prevent="submitFeedback">
            <div class="field">
              <div class="profile-label">
                <label for="feedback-content">问题或建议</label>
                <small id="feedback-min" class="field-hint">至少 5 个字符</small>
              </div>
              <textarea id="feedback-content" v-model="feedback.content" rows="7" required aria-describedby="feedback-min"
                placeholder="请描述你在什么页面、做哪一步操作时遇到了问题，或希望有哪些改进。" />
            </div>
            <div class="field">
              <div class="profile-label">
                <label for="feedback-contact">联系方式</label><small class="field-hint">选填</small>
              </div>
              <input id="feedback-contact" v-model="feedback.contact" placeholder="手机号或邮箱" />
            </div>
            <button class="primary-button" type="submit" :disabled="feedbackSending || feedbackUnconfirmed">
              {{ feedbackSending ? "提交中…" : "提交反馈" }}
            </button>
          </form>
        </section>

        <section v-else class="profile-card">
          <header class="profile-card-head">
            <div><h3>设备与会话</h3><p>当前共有 {{ sessions.length }} 个登录会话</p></div>
            <button class="secondary-button" :disabled="!sessions.some(item => !item.current) || !!sessionRevoking" @click="revokeOtherSessions">
              <AppIcon name="logout" :size="16" />{{ sessionRevoking === "all" ? "退出中…" : "退出其他设备" }}
            </button>
          </header>
          <div v-if="sessions.length" class="session-list profile-list">
            <article v-for="item in sessions" :key="item.id" class="profile-entry">
              <span class="profile-icon"><AppIcon name="maximize" :size="18" /></span>
              <div class="profile-entry-copy">
                <strong>{{ item.device || "未知设备" }} <span v-if="item.current" class="profile-status">当前</span></strong>
                <p>{{ item.ip || "未记录 IP" }}</p>
                <small>最近活跃 <time :datetime="item.lastActive">{{ formatTime(item.lastActive) }}</time></small>
              </div>
              <button class="ghost-button" :disabled="item.current || !!sessionRevoking" @click="revokeSession(item.id)">
                {{ sessionRevoking === item.id ? "退出中…" : "退出" }}
              </button>
            </article>
          </div>
          <div v-else class="small-empty"><AppIcon name="maximize" :size="27" />当前没有有效会话记录。</div>
          <div class="privacy-note">
            <AppIcon name="shield" :size="19" />
            <div>
              <strong>会话安全</strong>
              <p>每次登录都会记录设备、IP 和最近活跃时间。退出设备后，该设备的访问令牌和刷新令牌立即失效。</p>
            </div>
          </div>
        </section>
      </section>
    </div>
  </div>
</template>

<style src="./account/profile.css"></style>
