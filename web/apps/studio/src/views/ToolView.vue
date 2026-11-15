<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from "vue";
import { useRoute, useRouter } from "vue-router";
import { ApiError, createRequestKey, formatApiError } from "@starpage/api-client";

import AppIcon from "../components/AppIcon.vue";
import AppModal from "../components/AppModal.vue";
import { api } from "../lib/api";
import { watchJob, type JobWatcher, type JobConnection } from "../lib/jobs";
import { useSessionStore } from "../stores/session";
import { useToastStore } from "../stores/toast";
import type { Job, JobEstimate, JobList, PromptPreset, Style, Tool, Voice } from "../types";

type ChatMessage = { role: "user" | "assistant"; content: string; pending?: boolean; error?: boolean };

const route = useRoute();
const router = useRouter();
const session = useSessionStore();
const toast = useToastStore();
const tool = ref<Tool | null>(null);
const styles = ref<Style[]>([]);
const voices = ref<Voice[]>([]);
const loading = ref(true);
const loadError = ref("");
const catalogError = ref("");
const estimateError = ref("");
const actionError = ref("");
const historyError = ref("");
const presetError = ref("");
const deletionID = ref("");
const submissionUnconfirmed = ref(false);
const pendingRequestKey = ref("");
const historyChecked = ref(false);
const observationInterrupted = ref(false);
const connection = ref<JobConnection>("connecting");
const referenceInput = ref<HTMLInputElement | null>(null);
const promptInput = ref<HTMLTextAreaElement | null>(null);
const chatScroll = ref<HTMLElement | null>(null);
const videoUrl = ref("");
const resultJobID = ref("");
const imagePreview = ref("");
const prompt = ref("");
const ratio = ref("4:3");
const count = ref(1);
const style = ref("柔光水彩");
const voice = ref("star-gentle");
const speed = ref(0.92);
const duration = ref(5);
const resolution = ref("1080p");
const referenceURL = ref("");
const referenceName = ref("");
const uploading = ref(false);
const generating = ref(false);
const activeJob = ref<Job | null>(null);
const estimate = ref<JobEstimate | null>(null);
const estimating = ref(false);
const results = ref<string[]>([]);
const textResult = ref("");
const audioUrl = ref("");
const chatMessages = ref<ChatMessage[]>([
  {
    role: "assistant",
    content: "你好，我是星页的创作助手。可以和我一起构思故事、拆解分镜、润色旁白，或者把一句模糊的灵感变清楚。",
  },
]);
const chatInput = ref("");
const chatSending = ref(false);
const presets = ref<PromptPreset[]>([]);
const history = ref<Job[]>([]);
const historyLoading = ref(false);
const presetOpen = ref(false);
const presetName = ref("");
const presetShared = ref(false);
const savingPreset = ref(false);
let watcher: JobWatcher | null = null;
let estimateTimer: number | undefined;
let loadVersion = 0;
let estimateVersion = 0;
let historyVersion = 0;
let runVersion = 0;
let disposed = false;

const isChat = computed(() => tool.value?.key === "chat");
const isAudio = computed(() => tool.value?.capability === "tts");
const isTextOnly = computed(() => tool.value?.capability === "text" && !isChat.value);
const isVideo = computed(() => tool.value?.capability === "video");
const isImageTool = computed(() => tool.value?.capability === "image" || tool.value?.capability === "image_edit");
const cost = computed(() => estimate.value?.cost);
const requiresReference = computed(() => tool.value?.inputs.includes("image") || false);
const isVoiceClone = computed(() => tool.value?.key === "voice-clone");
const defaultPrompt = computed(() => ({ cutout: "去除图片背景，保留主体。", outpaint: "按指定比例扩展画布，保持原图主体和风格。" } as Record<string, string>)[tool.value?.key || ""] || "");
const locked = computed(() => generating.value || uploading.value || savingPreset.value || observationInterrupted.value || submissionUnconfirmed.value);
const canGenerate = computed(() => {
  if (locked.value || estimating.value || !estimate.value?.canRun || isVoiceClone.value) return false;
  if (requiresReference.value && !referenceURL.value) return false;
  return Boolean((isChat.value ? chatInput.value : prompt.value || defaultPrompt.value).trim());
});
const connectionLabel = computed(() => ({ connecting: "连接进度中", streaming: "实时更新", polling: "定时查询中", reconnecting: "连接恢复中" })[connection.value]);
const hasResult = computed(() => results.value.length > 0 || Boolean(textResult.value || audioUrl.value || videoUrl.value));
const examples = computed(() => {
  switch (tool.value?.key) {
    case "text-to-image":
      return ["月光下的云朵邮局，纸鹤停在窗口", "会发光的森林，一个孩子提着旧提灯", "城市屋顶上的秘密花园"];
    case "ai-video":
      return ["一颗种子乘着风穿过城市，最终落在屋顶花园", "小狐狸在雨天的商店里整理发光的瓶子"];
    case "chat":
      return ["帮我构思一个关于“最后一颗星星”的星页故事", "这个结尾太平了，可以怎样改得更有余味？"];
    case "tts":
      return ["月亮升起来的时候，云朵邮局才真正开始营业。"];
    default:
      return ["一个孩子在云朵上写信，温柔治愈的儿童故事插画"];
  }
});
const ratios = ["1:1", "4:3", "3:4", "16:9", "9:16"];
const relevantPresets = computed(() => {
  const key = tool.value?.key || "";
  return presets.value.filter((preset) => !preset.toolKey || preset.toolKey === key);
});
const recentPresets = computed(() => relevantPresets.value.filter((preset) => preset.lastUsedAt).slice(0, 3));
const officialPresets = computed(() => relevantPresets.value.filter((preset) => preset.official && !preset.lastUsedAt));
const myPresets = computed(() => relevantPresets.value.filter((preset) => !preset.official));

async function load() {
  const version = ++loadVersion;
  const key = String(route.params.key || "");
  runVersion++; estimateVersion++; historyVersion++;
  watcher?.cancel(); watcher = null;
  if (estimateTimer) window.clearTimeout(estimateTimer);
  loading.value = true;
  tool.value = null;
  generating.value = false; chatSending.value = false; uploading.value = false;
  activeJob.value = null; observationInterrupted.value = false; submissionUnconfirmed.value = false;
  pendingRequestKey.value = "";
  historyChecked.value = false; presetOpen.value = false; savingPreset.value = false; imagePreview.value = "";
  loadError.value = ""; catalogError.value = ""; actionError.value = "";
  prompt.value = ""; chatInput.value = ""; referenceURL.value = ""; referenceName.value = "";
  textResult.value = ""; audioUrl.value = ""; videoUrl.value = ""; results.value = []; resultJobID.value = "";
  history.value = []; presets.value = []; styles.value = []; voices.value = [];
  estimate.value = null; count.value = 1; duration.value = 5; speed.value = .92; resolution.value = "1080p";
  chatMessages.value = [{ role: "assistant", content: "写下你的故事想法，我们从这里开始。" }];
  try {
    const toolData = await api.get<Tool>(`/api/v1/tools/${encodeURIComponent(key)}`);
    if (disposed || version !== loadVersion) return;
    tool.value = toolData;
    pendingRequestKey.value = readPendingRequest(key);
    if (pendingRequestKey.value) {
      submissionUnconfirmed.value = true;
      actionError.value = "上次生成的结果待核对，请先查询原任务。";
    }
    ratio.value = toolData.ratio || "4:3";
    await loadCatalog(version);
    if (disposed || version !== loadVersion) return;
    void loadHistory();
    void refreshEstimate();
    const jobID = readPendingJob(key);
    if (jobID) void resumeJob(jobID);
  } catch (error) {
    if (!disposed && version === loadVersion) loadError.value = formatApiError(error);
  } finally {
    if (!disposed && version === loadVersion) loading.value = false;
  }
}

async function loadCatalog(version = loadVersion) {
  catalogError.value = "";
  const [styleData, voiceData, presetData] = await Promise.allSettled([
    api.get<Style[]>("/api/v1/catalog/styles"), api.get<Voice[]>("/api/v1/catalog/voices"), api.get<PromptPreset[]>("/api/v1/presets"),
  ]);
  if (disposed || version !== loadVersion) return;
  if (styleData.status === "fulfilled") { styles.value = styleData.value; if (!styles.value.some((s) => s.name === style.value) && styles.value[0]) style.value = styles.value[0].name; }
  if (voiceData.status === "fulfilled") { voices.value = voiceData.value; if (!voices.value.some((v) => v.id === voice.value) && voices.value[0]) voice.value = voices.value[0].id; }
  if (presetData.status === "fulfilled") presets.value = presetData.value;
  if ([styleData, voiceData, presetData].some((result) => result.status === "rejected")) catalogError.value = "部分风格、音色或预设暂未加载，可重试获取。";
}

async function loadHistory() {
  if (!tool.value || disposed) return;
  const version = ++historyVersion;
  const key = tool.value.key;
  historyLoading.value = true;
  historyError.value = "";
  try {
    const requestKey = pendingRequestKey.value;
    const response = await api.get<JobList>("/api/v1/jobs", { tool: key, requestKey: requestKey || undefined, pageSize: 6 });
    if (disposed || version !== historyVersion) return;
    history.value = response.items;
    historyChecked.value = !requestKey;
    if (requestKey) {
      const original = response.items.find(job => job.requestKey === requestKey);
      if (original) {
        pendingRequestKey.value = "";
        rememberRequest(key, "");
        submissionUnconfirmed.value = false;
        actionError.value = "已找到原任务，将继续查询生成结果。";
        void resumeJob(original.id);
      } else {
        actionError.value = "暂未找到原任务，当前结果仍待核对。请稍后再次查询。";
      }
    }
  } catch (error) {
    if (!disposed && version === historyVersion) historyError.value = formatApiError(error);
  } finally {
    if (!disposed && version === historyVersion) historyLoading.value = false;
  }
}

function historyImages(job: Job): string[] {
  const images = job.output?.images;
  return Array.isArray(images) ? images.filter((item): item is string => typeof item === "string") : [];
}

function historyText(job: Job): string {
  const text = job.output?.text ?? job.output?.reply;
  return typeof text === "string" ? text : "";
}

function historyPrompt(job: Job): string {
  const value = job.input?.prompt;
  return typeof value === "string" ? value : "";
}

function reuseHistory(job: Job) {
  if (locked.value) return;
  const savedPrompt = historyPrompt(job);
  if (savedPrompt) {
    if (isChat.value) chatInput.value = savedPrompt;
    else prompt.value = savedPrompt;
  }
  const parameters = job.input.parameters as Record<string, unknown> | undefined;
  if (typeof parameters?.ratio === "string" && ratios.includes(parameters.ratio)) ratio.value = parameters.ratio;
  if (typeof parameters?.style === "string") style.value = parameters.style;
  if (typeof parameters?.referenceUrl === "string") referenceURL.value = parameters.referenceUrl;
  if (job.status === "succeeded") applyOutput(job);
  toast.success("已载入这次历史结果");
}

async function removeHistory(job: Job) {
  if (deletionID.value || locked.value || ["running", "queued"].includes(job.status)) return;
  if (!window.confirm("删除这条生成历史？已下载的文件不会受影响。")) return;
  deletionID.value = job.id;
  const version = loadVersion;
  actionError.value = "";
  try {
    await api.delete(`/api/v1/jobs/${job.id}`);
    if (disposed || version !== loadVersion) return;
    history.value = history.value.filter((item) => item.id !== job.id);
    toast.success("历史记录已删除");
  } catch (error) {
    if (!disposed && version === loadVersion) actionError.value = formatApiError(error);
  } finally { deletionID.value = ""; }
}

function historyDate(value: string) {
  if (!Number.isFinite(new Date(value).getTime())) return "时间未知";
  return new Intl.DateTimeFormat("zh-CN", { month: "short", day: "numeric", hour: "2-digit", minute: "2-digit" }).format(new Date(value));
}

async function applyPreset(preset: PromptPreset) {
  if (locked.value) return;
  const version = loadVersion;
  prompt.value = preset.prompt;
  if (isChat.value) chatInput.value = preset.prompt;
  try {
    await api.post(`/api/v1/presets/${preset.id}/use`);
    const list = await api.get<PromptPreset[]>("/api/v1/presets");
    if (!disposed && version === loadVersion) presets.value = list;
  } catch (error) {
    toast.error(formatApiError(error));
  }
}

function openPresetDialog() {
  presetName.value = prompt.value.trim().slice(0, 24) || "我的预设";
  presetShared.value = false;
  presetOpen.value = true;
}

async function savePreset() {
  if (savingPreset.value) return;
  presetError.value = "";
  if (!presetName.value.trim() || !prompt.value.trim()) {
    presetError.value = "请先填写提示词和预设名称";
    return;
  }
  savingPreset.value = true;
  const version = loadVersion;
  try {
    await api.post("/api/v1/presets", {
      name: presetName.value.trim(),
      prompt: prompt.value.trim(),
      toolKey: presetShared.value ? "" : tool.value?.key || "",
    });
    if (disposed || version !== loadVersion) return;
    presetOpen.value = false;
    toast.success("提示词预设已保存");
    await loadCatalog();
  } catch (error) {
    if (!disposed && version === loadVersion) presetError.value = formatApiError(error);
  } finally {
    if (!disposed && version === loadVersion) savingPreset.value = false;
  }
}

function toolIcon() {
  if (isChat.value) return "type";
  if (isVideo.value) return "video";
  if (isAudio.value) return "mic";
  return "image";
}

function applyExample(example: string) {
  if (locked.value) return;
  if (isChat.value) chatInput.value = example;
  else prompt.value = example;
}

function scheduleEstimate() {
  if (!tool.value || loading.value || generating.value) return;
  estimateVersion++; estimate.value = null; estimating.value = true;
  if (estimateTimer) window.clearTimeout(estimateTimer);
  estimateTimer = window.setTimeout(() => void refreshEstimate(), 350);
}

async function refreshEstimate() {
  if (!tool.value || disposed) return;
  const version = ++estimateVersion;
  if (estimateTimer) window.clearTimeout(estimateTimer);
  estimating.value = true;
  estimateError.value = "";
  try {
    const result = await api.post<JobEstimate>("/api/v1/jobs/estimate", {
      tool: tool.value.key,
      prompt: isChat.value ? chatInput.value : prompt.value || defaultPrompt.value,
      parameters: {
        ratio: ratio.value,
        count: count.value,
        style: style.value,
        voice: voice.value,
        speed: speed.value,
        duration: duration.value,
        resolution: resolution.value,
        referenceUrl: referenceURL.value,
      },
    });
    if (!disposed && version === estimateVersion) estimate.value = result;
  } catch (error) {
    if (!disposed && version === estimateVersion) { estimate.value = null; estimateError.value = formatApiError(error); }
  } finally {
    if (!disposed && version === estimateVersion) estimating.value = false;
  }
}

async function uploadReference(event: Event) {
  const file = (event.target as HTMLInputElement).files?.[0];
  if (!file || locked.value) return;
  if (!file.type.startsWith("image/")) { actionError.value = "请选择图片文件。"; return; }
  const version = loadVersion;
  uploading.value = true;
  try {
    const asset = await api.upload<{ url: string; name: string }>("/api/v1/media/uploads", file);
    if (disposed || version !== loadVersion) return;
    referenceURL.value = asset.url;
    referenceName.value = asset.name;
    toast.success("参考图已上传");
  } catch (error) {
    if (!disposed && version === loadVersion) actionError.value = formatApiError(error);
  } finally {
    if (!disposed && version === loadVersion) uploading.value = false;
    (event.target as HTMLInputElement).value = "";
  }
}

function readPendingJob(key: string): string {
  try { return sessionStorage.getItem(`starpage.tool-job.${session.user?.id || 'current'}.${key}`) || ""; } catch { return ""; }
}

function readPendingRequest(key: string): string {
  try { return sessionStorage.getItem(`starpage.tool-request.${session.user?.id || 'current'}.${key}`) || ""; }
  catch { return ""; }
}

function rememberRequest(key: string, requestKey: string, ownerID = session.user?.id || 'current') {
  try {
    const storageKey = `starpage.tool-request.${ownerID}.${key}`;
    if (requestKey) sessionStorage.setItem(storageKey, requestKey);
    else sessionStorage.removeItem(storageKey);
  } catch { /* 页面内仍保留请求标识供当前会话核对。 */ }
}

function rememberJob(key: string, id: string, ownerID = session.user?.id || 'current') {
  try {
    const storageKey = `starpage.tool-job.${ownerID}.${key}`;
    if (id) sessionStorage.setItem(storageKey, id);
    else sessionStorage.removeItem(storageKey);
  } catch { /* 无存储权限时仍可从任务中心恢复。 */ }
}

function applyOutput(job: Job) {
  results.value = historyImages(job);
  textResult.value = historyText(job);
  audioUrl.value = typeof job.output?.audioUrl === "string" ? job.output.audioUrl : "";
  const video = job.output?.videoUrl ?? job.output?.clipUrl;
  videoUrl.value = typeof video === "string" ? video : "";
  resultJobID.value = job.id;
}

async function observeJob(job: Job, version: number, key: string, chatIndex?: number) {
  activeJob.value = job;
  rememberJob(key, job.id);
  watcher?.cancel();
  watcher = watchJob(job.id, (progress) => {
    if (!disposed && version === runVersion) activeJob.value = progress;
  }, (state) => { if (!disposed && version === runVersion) connection.value = state; });
  try {
    const finished = await watcher.promise;
    if (disposed || version !== runVersion) return;
    activeJob.value = finished;
    applyOutput(finished);
    rememberJob(key, "");
    if (chatIndex !== undefined) chatMessages.value[chatIndex] = { role: "assistant", content: historyText(finished) || "任务已完成，可在任务详情中查看结果。" };
    if (!hasResult.value && !isChat.value) actionError.value = "任务已结束，但没有返回可展示的结果。请到任务详情核对。";
    try { await session.refreshProfile(); } catch { toast.info("结果已生成，积分余额暂未刷新。"); }
    if (!disposed && version === runVersion) void loadHistory();
  } catch (error) {
    if (disposed || version !== runVersion) return;
    actionError.value = formatApiError(error);
    const terminal = activeJob.value?.status === "failed" || activeJob.value?.status === "canceled";
    observationInterrupted.value = !terminal;
    if (terminal) rememberJob(key, "");
    if (chatIndex !== undefined) chatMessages.value[chatIndex] = { role: "assistant", content: terminal ? actionError.value : "进度连接已中断，请重新连接查询这次任务，不必再次发送。", error: true };
  } finally {
    if (!disposed && version === runVersion) { generating.value = false; chatSending.value = false; watcher = null; void nextTick(scrollChatToEnd); }
  }
}

async function resumeJob(id = activeJob.value?.id || "") {
  if (!tool.value || !id || generating.value) return;
  const key = tool.value.key;
  const version = ++runVersion;
  generating.value = true; actionError.value = ""; observationInterrupted.value = false;
  try {
    const job = await api.get<Job>(`/api/v1/jobs/${encodeURIComponent(id)}`);
    if (disposed || version !== runVersion) return;
    const jobTool = (job.input?.parameters as Record<string, unknown> | undefined)?.tool;
    if (jobTool !== key) { rememberJob(key, ""); throw new Error("该任务不属于当前工具，请到任务中心查看。"); }
    if (isChat.value) {
      chatMessages.value.push({ role: "user", content: historyPrompt(job) }, { role: "assistant", content: "", pending: true });
      await observeJob(job, version, key, chatMessages.value.length - 1);
    } else await observeJob(job, version, key);
  } catch (error) {
    if (!disposed && version === runVersion) {
      actionError.value = formatApiError(error);
      observationInterrupted.value = true;
      if (!activeJob.value) activeJob.value = { id, status: "queued", progress: 0, stage: "等待查询" } as Job;
    }
  } finally { if (!disposed && version === runVersion) generating.value = false; }
}

async function runJob(inputPrompt: string, chatIndex?: number) {
  if (!tool.value || locked.value || !estimate.value?.canRun || estimating.value) return;
  const key = tool.value.key;
  const ownerID = session.user?.id || 'current';
  const version = ++runVersion;
  generating.value = true; chatSending.value = isChat.value;
  actionError.value = ""; activeJob.value = null;
  try {
    pendingRequestKey.value ||= createRequestKey();
  } catch (error) {
    actionError.value = formatApiError(error);
    generating.value = false; chatSending.value = false;
    submissionUnconfirmed.value = false;
    return;
  }
  const requestKey = pendingRequestKey.value;
  try {
    rememberRequest(key, requestKey, ownerID);
    const job = await api.post<Job>(`/api/v1/tools/${key}/runs`, {
      requestKey,
      prompt: inputPrompt,
      parameters: { ratio: ratio.value, count: count.value, style: style.value, voice: voice.value, speed: speed.value, duration: duration.value, resolution: resolution.value, referenceUrl: referenceURL.value },
    });
    if (!job || typeof job.id !== "string" || !job.id.trim()) throw new ApiError("生成响应缺少任务标识，请查询原任务", 200, 1504);
    if (!disposed && version === runVersion && pendingRequestKey.value === requestKey) pendingRequestKey.value = "";
    rememberRequest(key, "", ownerID);
    if (disposed || version !== runVersion) { rememberJob(key, job.id, ownerID); return; }
    await observeJob(job, version, key, chatIndex);
  } catch (error) {
    if (!disposed && version === runVersion) {
      actionError.value = formatApiError(error);
      submissionUnconfirmed.value = !(error instanceof ApiError) || error.commitUnconfirmed;
      if (!submissionUnconfirmed.value) { pendingRequestKey.value = ""; rememberRequest(key, "", ownerID); }
      historyChecked.value = false;
      if (chatIndex !== undefined) {
        chatMessages.value[chatIndex] = { role: "assistant", content: actionError.value, error: true };
        chatInput.value = inputPrompt;
      }
    }
  } finally {
    if (!disposed && version === runVersion) { generating.value = false; chatSending.value = false; void refreshEstimate(); }
  }
}

async function generate() {
  if (!tool.value || !canGenerate.value) return;
  await runJob(prompt.value.trim() || defaultPrompt.value);
}

async function sendChat(message?: string) {
  const content = (message ?? chatInput.value).trim();
  if (!content || !tool.value || !canGenerate.value) return;
  chatMessages.value.push({ role: "user", content });
  chatMessages.value.push({ role: "assistant", content: "", pending: true });
  const index = chatMessages.value.length - 1;
  const running = runJob(content, index);
  chatInput.value = "";
  await nextTick(); scrollChatToEnd();
  await running;
}

function scrollChatToEnd() { chatScroll.value?.scrollTo({ top: chatScroll.value.scrollHeight }); }
function onChatKeydown(event: KeyboardEvent) {
  if (event.key !== "Enter" || event.shiftKey || event.isComposing) return;
  event.preventDefault(); void sendChat();
}
function clearChat() {
  if (locked.value) return;
  chatMessages.value = [{ role: "assistant", content: "新的创作从这里开始。" }];
  chatInput.value = "";
}
function allowAfterReview() { if (historyChecked.value) { submissionUnconfirmed.value = false; actionError.value = ""; } }

function speakText(text: string) {
  if (!text) return;
  if (typeof SpeechSynthesisUtterance === "undefined" || !window.speechSynthesis) { actionError.value = "当前浏览器不支持试听，可生成后播放音频文件。"; return; }
  window.speechSynthesis?.cancel();
  const utterance = new SpeechSynthesisUtterance(text);
  utterance.lang = "zh-CN";
  utterance.rate = speed.value;
  window.speechSynthesis?.speak(utterance);
}

function download(url: string, index: number) {
  const anchor = document.createElement("a");
  anchor.href = url;
  anchor.download = `${tool.value?.name || "starpage"}-${index + 1}.png`;
  anchor.target = "_blank";
  anchor.click();
}

async function copyText(value: string) {
  try { await navigator.clipboard.writeText(value); toast.success("已复制"); }
  catch { actionError.value = "复制失败，可选中文字后手动复制。"; }
}

function downloadAudio() {
  if (!audioUrl.value) return;
  const anchor = document.createElement("a");
  anchor.href = audioUrl.value;
  anchor.download = `${tool.value?.name || "星页旁白"}.wav`;
  anchor.target = "_blank";
  anchor.click();
}

watch([() => route.params.key, () => session.user?.id], load);
watch([prompt, chatInput, ratio, count, style, voice, speed, duration, resolution, referenceURL], scheduleEstimate, { flush: "sync" });
onMounted(load);
onBeforeUnmount(() => {
  disposed = true; loadVersion++; runVersion++; estimateVersion++; historyVersion++;
  watcher?.cancel();
  if (estimateTimer) window.clearTimeout(estimateTimer);
  window.speechSynthesis?.cancel();
});
</script>

<template>
  <div v-if="loading" class="tool-workspace-loading" role="status" aria-busy="true" aria-label="正在加载工具"><div class="skeleton tool-workspace-loading-head" /><div class="tool-workspace-loading-grid"><div class="skeleton" /><div class="skeleton" /></div></div>

  <div v-else-if="loadError" class="page-load-error" role="alert"><AppIcon name="wand" :size="28" /><strong>工具暂时无法加载</strong><p>{{ loadError }}</p><button class="secondary-button" @click="load">重新加载</button><RouterLink class="ghost-button" to="/tools">返回全部工具</RouterLink></div>

  <div v-else-if="tool" class="tool-workspace" :class="{ 'chat-mode': isChat }">
    <header class="tool-workspace-head">
      <button class="wizard-back" @click="router.push('/tools')"><AppIcon name="chevron-left" :size="18" /> 全部工具</button>
      <div class="tool-title">
        <span class="tool-title-icon"><AppIcon :name="toolIcon()" :size="20" /></span>
        <div><h2>{{ tool.name }}</h2><p>{{ tool.description }}</p></div>
      </div>
      <div class="tool-head-actions"><RouterLink class="balance-note" to="/billing"><span class="points-gem">✦</span>{{ session.balance }} 可用积分</RouterLink><span class="tool-cost" role="status">{{ estimating ? "正在预估…" : cost !== undefined ? `本次预计 ${cost} 积分` : "积分暂不可用" }}</span></div>
    </header>

    <div v-if="catalogError" class="tool-feedback" role="alert"><span>{{ catalogError }}</span><button class="text-button" @click="loadCatalog()">重新加载</button></div>
    <div v-if="estimateError" class="tool-feedback" role="alert"><span>{{ estimateError }}。请获取本次积分后再生成。</span><button class="text-button" :disabled="estimating" @click="refreshEstimate">重新预估</button></div>
    <div v-if="estimate && !estimate.canRun" class="tool-feedback" role="alert"><span>{{ estimate.blockedReason || `当前余额不足，本次预计需要 ${estimate.cost} 积分。` }}</span><RouterLink to="/billing" class="text-button">查看积分</RouterLink></div>
    <div v-if="actionError" class="tool-feedback error" role="alert"><span>{{ actionError }}</span><button v-if="observationInterrupted" class="secondary-button" @click="resumeJob()">重新连接任务</button><button v-if="submissionUnconfirmed" class="secondary-button" :disabled="historyLoading" @click="loadHistory">查询最新记录</button><button v-if="submissionUnconfirmed && historyChecked" class="secondary-button" @click="allowAfterReview">已核对，返回编辑</button></div>
    <div v-if="activeJob" class="tool-task-bar" role="status"><span>{{ activeJob.stage || '任务状态' }} · {{ connectionLabel }}</span><b>{{ activeJob.progress }}%</b><RouterLink :to="{ path: '/jobs', query: { job: activeJob.id } }">查看任务详情 <AppIcon name="chevron-right" :size="15" /></RouterLink></div>
    <div v-if="isVoiceClone" class="tool-feedback error"><span>专属音色录音、授权与克隆流程尚未接入此页面，当前不能提交语音克隆。可使用已有音色进行语音合成。</span><RouterLink to="/tools/tts" class="secondary-button">语音合成</RouterLink></div>

    <section v-if="isChat" class="chat-workspace">
      <div class="chat-main">
        <div class="chat-toolbar"><span>创作对话</span><button class="ghost-button" :disabled="locked" @click="clearChat">新对话</button></div>
        <div ref="chatScroll" class="chat-scroll" role="log" aria-live="polite">
          <div v-for="(message, index) in chatMessages" :key="index" class="chat-message" :class="message.role">
            <span class="chat-avatar"><template v-if="message.role === 'assistant'">✦</template><template v-else>{{ session.initial }}</template></span>
            <div class="chat-bubble" :class="{ 'message-error': message.error }">
              <p v-if="!message.pending">{{ message.content }}</p>
              <div v-else class="chat-typing"><i /><i /><i /><span>{{ activeJob?.stage || "正在思考" }}</span></div>
            </div>
          </div>
        </div>
        <div class="chat-composer">
          <textarea v-model="chatInput" :disabled="locked" rows="3" maxlength="2000" aria-label="发送给创作助手的内容" placeholder="写下你的问题或故事想法……" @keydown="onChatKeydown" />
          <div class="chat-composer-foot">
            <span>Enter 发送 · Shift+Enter 换行 · {{ chatInput.length }}/2000</span>
            <button class="chat-send" :disabled="!canGenerate" aria-label="发送消息" @click="sendChat()"><AppIcon :name="chatSending ? 'refresh' : 'chevron-right'" :size="18" :class="{ spin: chatSending }" /></button>
          </div>
        </div>
      </div>
      <aside class="chat-side">
        <div class="chat-prompt-card"><span>试试这样问</span><button v-for="example in examples" :key="example" :disabled="locked" @click="applyExample(example)">{{ example }}</button></div>
        <div class="chat-tip-card"><AppIcon name="sparkles" :size="17" /><strong>创作助手擅长</strong><ul><li>把一句话扩成故事骨架</li><li>检查分镜的节奏与留白</li><li>为角色写更具体的外观</li><li>把长段文字改得更适合朗读</li></ul></div>
        <div class="chat-history-note"><AppIcon name="shield" :size="14" /><span>对话会经过内容安全审核；生成结果可继续编辑与用于作品。</span></div>
      </aside>
    </section>

    <section v-else class="generator-workspace">
      <div class="generator-panel">
        <fieldset class="tool-input-fields" :disabled="locked || isVoiceClone">
        <div class="generator-panel-head"><span>01</span><div><p class="eyebrow">创作输入</p><h3>{{ isVideo ? "描述你的视频镜头" : isAudio ? "写下要朗读的文字" : isTextOnly ? "输入需要处理的文字" : "描述你想要的画面" }}</h3></div></div>
        <label class="generator-prompt">
          <textarea ref="promptInput" v-model="prompt" maxlength="2000" rows="6" aria-label="创作提示词或正文" :placeholder="isVideo ? '描述场景、人物动作与镜头运动……' : isAudio ? '输入旁白文本，或者从星页页面复制一段文字。' : isTextOnly ? '输入需要翻译或处理的文字……' : '例如：月光下，纸鹤停在云朵邮局的窗口……'" />
          <span>{{ prompt.length }}/2000</span>
        </label>
        <div class="generator-example-row"><span>灵感</span><button v-for="example in examples.slice(0, 3)" :key="example" @click="applyExample(example)">{{ example }}</button></div>
        <div class="preset-strip">
          <div class="preset-strip-head"><span>提示词预设</span><button class="ghost-button small" @click="openPresetDialog"><AppIcon name="save" :size="13" /> 保存当前提示词</button></div>
          <div v-if="recentPresets.length" class="preset-row"><small>最近使用</small><button v-for="preset in recentPresets" :key="preset.id" @click="applyPreset(preset)">{{ preset.name }}</button></div>
          <div v-if="officialPresets.length" class="preset-row"><small>官方模板</small><button v-for="preset in officialPresets.slice(0, 4)" :key="preset.id" @click="applyPreset(preset)">{{ preset.name }}</button></div>
          <div v-if="myPresets.length" class="preset-row"><small>我的预设</small><button v-for="preset in myPresets.slice(0, 4)" :key="preset.id" @click="applyPreset(preset)">{{ preset.name }}</button></div>
        </div>

        <div v-if="isImageTool || isVideo" class="generator-section">
          <div class="generator-section-head"><span>02</span><h3>画面设置</h3></div>
          <div class="field compact"><span>画面比例</span><div class="ratio-grid compact-ratios"><button v-for="item in ratios" :key="item" :class="{ active: ratio === item }" @click="ratio = item">{{ item }}</button></div></div>
          <div class="field-row">
            <label class="field compact"><span>风格</span><select v-model="style"><option v-for="item in styles" :key="item.id">{{ item.name }}</option></select></label>
            <label v-if="!isVideo" class="field compact"><span>生成数量</span><select v-model.number="count"><option :value="1">1 张</option><option :value="2">2 张</option><option :value="4">4 张</option></select></label>
          </div>
          <div v-if="isVideo" class="field-row"><label class="field compact"><span>时长</span><select v-model.number="duration"><option :value="3">3 秒</option><option :value="5">5 秒</option><option :value="10">10 秒</option></select></label><label class="field compact"><span>分辨率</span><select v-model="resolution"><option>720p</option><option>1080p</option><option>4k</option></select></label></div>
          <button class="reference-upload" type="button" @click="referenceInput?.click()">
            <template v-if="referenceURL"><img v-media-src="referenceURL" alt="参考图" /><span>{{ referenceName || "参考图已上传" }}</span></template>
            <template v-else><AppIcon name="upload" :size="17" /><span>{{ uploading ? "正在上传…" : requiresReference ? "上传参考图（必填）" : "添加参考图（可选）" }}</span><small>上传照片或线稿，帮助 AI 理解角色与构图</small></template>
          </button><input ref="referenceInput" type="file" hidden accept="image/*" @change="uploadReference" />
          <button v-if="referenceURL" class="ghost-button" @click="referenceURL = ''; referenceName = ''">移除参考图</button>
          <div v-if="styles.length" class="style-thumb-row">
            <button v-for="item in styles.slice(0, 4)" :key="item.id" :class="{ active: style === item.name }" @click="style = item.name"><img v-media-src="item.previewUrl" :alt="item.name" /><span>{{ item.name }}</span></button>
          </div>
        </div>

        <div v-if="isAudio" class="generator-section">
          <div class="generator-section-head"><span>02</span><h3>声音设置</h3></div>
          <label class="field compact"><span>音色</span><select v-model="voice"><option v-for="item in voices" :key="item.id" :value="item.id">{{ item.name }} · {{ item.style }}</option></select></label>
          <label class="field compact"><span>语速 <b>{{ speed.toFixed(2) }}×</b></span><input v-model.number="speed" type="range" min="0.6" max="1.5" step="0.02" /></label>
          <button class="voice-preview-button soft" :disabled="!prompt" @click="speakText(prompt)"><AppIcon name="play" :size="15" /> 使用浏览器音色试听</button>
        </div>
        </fieldset>

        <div v-if="activeJob" class="tool-generation-status">
          <div class="tool-generation-head"><span class="job-orbit"><AppIcon name="sparkles" :size="17" /></span><div><strong>{{ activeJob.stage || "任务状态" }}</strong><small>{{ activeJob.progress }}% · {{ connectionLabel }}</small></div></div>
          <div class="job-progress-track"><i :style="{ width: `${activeJob.progress}%` }" /></div>
        </div>
        <button class="generator-submit" :disabled="!canGenerate" @click="generate">
          <AppIcon :name="generating ? 'refresh' : 'sparkles'" :size="18" :class="{ spin: generating }" />
          {{ generating ? "正在生成…" : isVideo ? "生成视频" : isAudio ? "生成旁白" : isTextOnly ? "开始生成" : "开始绘图" }}
          <span>{{ estimating ? "计算中…" : cost !== undefined ? `${cost} 积分` : '暂不可用' }}</span>
        </button>
      </div>

      <div class="result-panel">
        <div class="result-panel-head"><div><p class="eyebrow">创作结果</p><h3>{{ isVideo ? "视频与镜头结果" : isAudio ? "旁白结果" : "生成结果" }}</h3></div><span class="badge draft">{{ generating ? "生成中" : hasResult ? "已有结果" : "等待创作" }}</span></div>
        <div v-if="generating" class="result-loading">
          <span class="result-orb"><AppIcon name="sparkles" :size="25" /></span>
          <strong>{{ activeJob?.stage || "正在准备画面" }}</strong>
          <p>进度会自动更新。你可以打开任务详情查询；上次结果会保留到新结果完成。</p>
          <div class="result-skeleton-page"><span /><span /><span /></div>
        </div>
        <div v-if="videoUrl" class="tool-video-result"><video v-media-src="videoUrl" controls preload="metadata" playsinline /></div>
        <template v-if="results.length">
          <div class="result-image-grid" :class="{ single: results.length === 1 }">
            <figure v-for="(image, index) in results" :key="image">
              <button class="result-image-open" :aria-label="`放大查看方案 ${index + 1}`" @click="imagePreview = image"><img v-media-src="image" :alt="`生成结果 ${index + 1}`" /></button>
              <figcaption><span>方案 {{ index + 1 }}</span><button @click="download(image, index)"><AppIcon name="download" :size="14" /> 下载</button></figcaption>
            </figure>
          </div>
        </template>
        <div v-if="textResult || audioUrl" class="text-result">
          <AppIcon name="sparkles" :size="20" />
          <p>{{ textResult }}</p>
          <audio v-if="audioUrl" class="tts-result-audio" v-media-src="audioUrl" controls preload="metadata" />
          <div class="text-result-actions"><button class="secondary-button" @click="copyText(textResult)"><AppIcon name="copy" :size="14" /> 复制</button><button v-if="isAudio" class="secondary-button" @click="speakText(prompt)"><AppIcon name="play" :size="14" /> 浏览器试听</button><button v-if="isAudio && audioUrl" class="primary-button" @click="downloadAudio"><AppIcon name="download" :size="14" /> 下载音频</button></div>
        </div>
        <div v-if="!generating && !hasResult" class="result-empty">
          <div class="result-empty-art">
            <span class="result-grid-line line-a" /><span class="result-grid-line line-b" /><span class="result-sun" />
            <span class="result-hill" /><span class="result-note">✦</span>
          </div>
          <strong>这里会出现你的创作</strong>
          <p>填写输入、确认积分后生成。结果会保留在任务中心。</p>
          <div class="result-tips"><span><AppIcon name="shield" :size="13" /> 内容审核</span><span><AppIcon name="clock" :size="13" /> 历史可追溯</span><span><AppIcon name="download" :size="13" /> 高清下载</span></div>
        </div>
        <RouterLink v-if="resultJobID" class="result-job-link" :to="{ path: '/jobs', query: { job: resultJobID } }">查看本次任务与文件 <AppIcon name="chevron-right" :size="15" /></RouterLink>
        <section class="tool-history-panel">
          <div class="tool-history-head"><div><p class="eyebrow">RECENT OUTPUTS</p><h4>本工具历史结果</h4></div><button class="ghost-button small" :disabled="historyLoading" @click="loadHistory"><AppIcon name="refresh" :size="13" /> 刷新</button></div>
          <div v-if="historyLoading" class="tool-history-loading"><div v-for="index in 3" :key="index" class="skeleton" /></div>
          <div v-else-if="historyError" class="tool-feedback error" role="alert"><span>{{ historyError }}</span><button class="text-button" @click="loadHistory">重试历史</button></div>
          <div v-else-if="history.length" class="tool-history-list">
            <article v-for="job in history" :key="job.id" class="tool-history-item">
              <div class="tool-history-preview">
                <img v-if="historyImages(job)[0]" v-media-src="historyImages(job)[0]" alt="历史生成结果" />
                <span v-else><AppIcon :name="job.status === 'failed' ? 'close' : 'type'" :size="16" /></span>
              </div>
              <div class="tool-history-copy">
                <strong>{{ historyPrompt(job).slice(0, 50) || tool.name }}</strong>
                <small>{{ historyDate(job.createdAt) }} · {{ job.cost }} 积分 · {{ ({ succeeded: '已完成', failed: '失败', canceled: '已取消', running: '进行中', queued: '排队中' } as Record<string, string>)[job.status] }}</small>
                <p v-if="historyText(job)">{{ historyText(job).slice(0, 90) }}</p>
                <p v-else-if="job.status === 'failed'">{{ job.error || "生成失败" }}</p>
              </div>
              <div class="tool-history-actions">
                <button v-if="job.status === 'succeeded'" class="ghost-button small" :disabled="locked" @click="reuseHistory(job)"><AppIcon name="refresh" :size="12" /> 复用</button>
                <RouterLink class="ghost-button small" :to="{ path: '/jobs', query: { job: job.id } }">详情</RouterLink>
                <button v-if="historyImages(job)[0]" class="ghost-button small" @click="download(historyImages(job)[0], 0)"><AppIcon name="download" :size="12" /> 下载</button>
                <button v-if="!['queued','running'].includes(job.status)" class="ghost-button small danger" :disabled="Boolean(deletionID) || locked" aria-label="删除历史记录" @click="removeHistory(job)"><AppIcon name="trash" :size="15" /></button>
              </div>
            </article>
          </div>
          <div v-else class="tool-history-empty">生成结果会保留在这里，方便复用提示词、下载或删除。</div>
        </section>
        <div class="result-panel-foot"><span>生成内容会自动记录到任务中心</span><RouterLink to="/jobs">查看历史</RouterLink></div>
      </div>
    </section>

    <AppModal :open="Boolean(imagePreview)" title="查看生成图片" width="1000px" @close="imagePreview = ''"><img class="tool-image-preview" v-media-src="imagePreview" alt="生成图片放大预览" /></AppModal>
    <AppModal :open="presetOpen" title="保存提示词预设" :closable="!savingPreset" width="520px" @close="presetOpen = false">
      <p v-if="presetError" class="tool-feedback error" role="alert">{{ presetError }}</p>
      <label class="field"><span>预设名称</span><input v-model="presetName" maxlength="24" /></label>
      <label class="setting-check preset-shared-toggle"><input v-model="presetShared" type="checkbox" /><span><strong>适用于所有工具</strong><small>开启后，这条预设会出现在所有 AI 工具的预设条中。</small></span></label>
      <div class="preset-preview">{{ prompt.slice(0, 160) || "请先在工具表单中填写提示词。" }}</div>
      <template #footer><button class="secondary-button" :disabled="savingPreset" @click="presetOpen = false">取消</button><button class="primary-button" :disabled="savingPreset || !prompt.trim()" @click="savePreset">{{ savingPreset ? "保存中…" : "保存预设" }}</button></template>
    </AppModal>
  </div>
</template>

<style scoped src="./tools/workspace.css"></style>
