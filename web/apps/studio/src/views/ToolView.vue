<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, shallowRef, watch } from "vue";
import { useRoute, useRouter } from "vue-router";
import { ApiError, createRequestKey, formatApiError } from "@starpage/api-client";

import AppIcon from "../components/AppIcon.vue";
import AppModal from "../components/AppModal.vue";
import ToolArtwork from "./tools/ToolArtwork.vue";
import ImageWorkbench from "./tools/ImageWorkbench.vue";
import ImageComparison from "./tools/ImageComparison.vue";
import PersonalVoices from "./tools/PersonalVoices.vue";
import VoiceRecorder from "./tools/VoiceRecorder.vue";
import { api } from "../lib/api";
import { watchJob, type JobWatcher, type JobConnection } from "../lib/jobs";
import { useSessionStore } from "../stores/session";
import { useToastStore } from "../stores/toast";
import type { Job, JobEstimate, JobList, PromptPreset, Style, Tool, Voice, VoiceLibrary } from "../types";

type ChatMessage = { role: "user" | "assistant"; content: string; pending?: boolean; error?: boolean };

const route = useRoute();
const router = useRouter();
const session = useSessionStore();
const toast = useToastStore();
const tool = ref<Tool | null>(null);
const styles = ref<Style[]>([]);
const voices = ref<Voice[]>([]);
const library = ref<VoiceLibrary>();
const recorder = ref<InstanceType<typeof VoiceRecorder>>();
const voiceSaving = ref(false);
const voiceLoading = ref(false);
const libraryError = ref("");
const recentVoice = ref("");
let voiceVersion = 0;
const loading = ref(true);
const loadError = ref("");
const catalogError = ref("");
const catalogLoading = ref(false);
const estimateError = ref("");
const actionError = ref("");
const historyError = ref("");
const presetError = ref("");
const deletionID = ref("");
const submissionUnconfirmed = ref(false);
const pendingRequestKey = ref("");
const historyChecked = ref(false);
const restoring = ref(false);
const pendingInput = shallowRef<{ prompt: string; parameters: Record<string, unknown>; cost: number }>();
const observationInterrupted = ref(false);
const reconnectID = ref("");
const connection = ref<JobConnection>("connecting");
const referenceInput = ref<HTMLInputElement | null>(null);
const workbench = ref<InstanceType<typeof ImageWorkbench>>();
const promptInput = ref<HTMLTextAreaElement | null>(null);
const resultHeading = ref<HTMLElement | null>(null);
const chatScroll = ref<HTMLElement | null>(null);
const videoUrl = ref("");
const resultJobID = ref("");
const imagePreview = ref("");
const comparisonSource = ref("");
const comparisonIndex = ref(-1);
const localResult = ref(false);
const mediaError = ref(false);
const mediaVersion = ref(0);
const downloading = ref("");
const audioExtension = ref("wav");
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
const uploadError = ref("");
const generating = ref(false);
const activeJob = ref<Job | null>(null);
const estimate = ref<JobEstimate | null>(null);
const estimating = ref(false);
const results = ref<string[]>([]);
const textResult = ref("");
const audioUrl = ref("");
const chatMessages = ref<ChatMessage[]>([]);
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
let pendingReplyIndex: number | undefined;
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
const isCanvasTool = computed(() => ["doodle", "eraser", "inpaint", "outpaint"].includes(tool.value?.key ?? ""));
const requiresReference = computed(() => !isCanvasTool.value && tool.value?.inputs.includes("image"));
const isVoiceClone = computed(() => tool.value?.key === "voice-clone");
const defaultPrompt = computed(() => ({
  cutout: "去除图片背景，保留主体。",
  eraser: "消除选中区域内的内容，用周围背景自然补齐。",
  outpaint: "按指定比例扩展画布，保持原图主体和风格。",
} as Record<string, string>)[tool.value?.key || ""] || "");
const selectedVoice = computed(() => !catalogLoading.value && voices.value.some(item => item.id === voice.value));
const locked = computed(() => restoring.value || generating.value || uploading.value || savingPreset.value ||
  voiceSaving.value || Boolean(deletionID.value) || observationInterrupted.value || submissionUnconfirmed.value);
const statusLabels: Record<Job["status"], string> = {
  queued: "排队中", running: "进行中", succeeded: "已完成", failed: "失败", canceled: "已取消",
};
const retryableJob = computed(() => {
  const job = activeJob.value;
  return job && canRetry(job) ? job : null;
});
const jobParameters = computed<Record<string, unknown>>(() => {
  if (isAudio.value) return { voice: voice.value, speed: speed.value };
  if (isCanvasTool.value) return { style: style.value, count: count.value };
  if (!isImageTool.value && !isVideo.value) return {};
  const visual = { ratio: ratio.value, style: style.value, referenceUrl: referenceURL.value };
  if (isVideo.value) return { ...visual, duration: duration.value, resolution: resolution.value };
  return { ...visual, count: count.value };
});
const inputHint = computed(() => {
  if (locked.value || isVoiceClone.value) return "";
  if (isCanvasTool.value && workbench.value?.hint) return workbench.value.hint;
  if (isAudio.value && !selectedVoice.value) return "所选音色不可用，请重新选择";
  if (requiresReference.value && !referenceURL.value) return "请先上传参考图";
  if (!prompt.value.trim() && !defaultPrompt.value) return isAudio.value ? "请先填写旁白" : "请先填写创作内容";
  return "";
});
const canGenerate = computed(() => {
  if (locked.value || estimating.value || !estimate.value?.canRun || isVoiceClone.value) return false;
  if (isAudio.value && !selectedVoice.value) return false;
  if (isCanvasTool.value && (!workbench.value || workbench.value.hint)) return false;
  if (requiresReference.value && !referenceURL.value) return false;
  return isChat.value ? Boolean(chatInput.value.trim()) : Boolean(prompt.value.trim() || defaultPrompt.value);
});
const connectionLabel = computed(() => ({ connecting: "连接进度中", streaming: "实时更新", polling: "定时查询中", reconnecting: "连接恢复中" })[connection.value]);
const hasResult = computed(() => Boolean(recentVoice.value) || results.value.length > 0 || Boolean(textResult.value || audioUrl.value || videoUrl.value));
const previousOutput = computed(() => Boolean(
  resultJobID.value && resultJobID.value !== activeJob.value?.id && (generating.value || actionError.value),
));
const resultLabel = computed(() => {
  if (submissionUnconfirmed.value) return "待核对";
  if (observationInterrupted.value) return "连接中断";
  if (retryableJob.value) return statusLabels[retryableJob.value.status];
  if (generating.value) return activeJob.value ? statusLabels[activeJob.value.status] : "处理中";
  if (activeJob.value?.status === "succeeded" && !hasResult.value) return "已完成";
  if (actionError.value) return "未生成";
  if (hasResult.value) return "已有结果";
  return isVoiceClone.value && !library.value?.enabled ? "暂未开放" : "等待创作";
});
const imageHeadings: Record<string, string> = {
  "image-to-image": "想怎样改画这张图？",
  background: "描述新的背景",
  doodle: "描述线稿的配色与风格",
  eraser: "想去掉哪些内容？",
  inpaint: "描述要重绘的部分",
  cutout: "想保留哪个主体？",
  outpaint: "描述画面外的场景",
};
const formCopy = computed(() => {
  if (isVideo.value) return {
    heading: "描述你的视频镜头", placeholder: "描述场景、人物动作与镜头运动……",
    submit: "生成视频", result: "视频与镜头结果", hint: "描述场景和动作，生成后可在这里查看镜头方案。",
  };
  if (isAudio.value) return {
    heading: "写下要朗读的文字", placeholder: "输入要朗读的旁白……",
    submit: "生成旁白", result: isVoiceClone.value ? "音色创建进度" : "旁白结果",
    hint: "填写旁白、选择音色和语速，生成后可在这里试听和下载。",
  };
  if (tool.value?.key === "prompt-translate") return {
    heading: "写下中文画面描述", placeholder: "输入场景、光线和画面风格……",
    submit: "翻译提示词", result: "翻译结果", hint: "翻译完成后，可以复制提示词用于创作。",
  };
  if (isTextOnly.value) return {
    heading: "输入需要处理的文字", placeholder: "输入需要翻译或处理的文字……",
    submit: "开始生成", result: "生成结果", hint: "输入要处理的文字，确认积分后生成并复制结果。",
  };
  return {
    heading: imageHeadings[tool.value?.key || ""] || "描述你想要的画面",
    placeholder: defaultPrompt.value || `例如，${examples.value[0]}`,
    submit: isCanvasTool.value ? ({ doodle: "为线稿上色", eraser: "开始消除", inpaint: "重绘选区", outpaint: "扩展画面" } as Record<string, string>)[tool.value!.key] : "开始绘图",
    result: "生成结果",
    hint: isCanvasTool.value ? "生成后可在这里对照画面、放大和下载。" : `${requiresReference.value ? "上传参考图" : "写下画面描述"}，确认积分后生成。点击图片可放大查看。`,
  };
});
const examples = computed(() => {
  switch (tool.value?.key) {
    case "text-to-image":
      return ["月光下的云朵邮局，纸鹤停在窗口", "会发光的森林，一个孩子提着旧提灯", "城市屋顶上的秘密花园"];
    case "image-to-image":
      return ["保留角色的外形和服装，换成铅笔淡彩画风", "让主角走进春天的花园"];
    case "background":
      return ["把背景换成傍晚的海边，保留原来的光线方向"];
    case "doodle":
      return ["沿着线稿填上明亮的水彩，保留铅笔笔触"];
    case "eraser":
      return ["去掉远处的路牌，补上周围的草地"];
    case "inpaint":
      return ["把主角手里的花换成一把黄色小伞"];
    case "cutout":
      return ["只保留人物，注意发梢和衣物边缘"];
    case "outpaint":
      return ["向两侧延伸天空和水面，保持原来的光线方向"];
    case "ai-video":
      return ["一颗种子乘着风穿过城市，最终落在屋顶花园", "小狐狸在雨天的商店里整理发光的瓶子"];
    case "chat":
      return ["给《最后一颗星星》想个开头", "怎样让故事结尾更有余味？"];
    case "tts":
      return ["收音机里传来一声早安。小蓝鸟歪了歪头，跟着唱了起来。", "月亮升起来的时候，云朵邮局才真正开始营业。"];
    case "prompt-translate":
      return ["晨光落在摊开的笔记本上，蓝色铅笔，红茶杯，窗外的树影"];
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
const otherPresets = computed(() => relevantPresets.value.filter((preset) => !recentPresets.value.includes(preset)));
const officialPresets = computed(() => otherPresets.value.filter((preset) => preset.official));
const myPresets = computed(() => otherPresets.value.filter((preset) => !preset.official));

function canRetry(job: Job) {
  return job.status === "failed" || job.status === "canceled";
}

async function load() {
  const version = ++loadVersion;
  const key = String(route.params.key || "");
  runVersion++; estimateVersion++; historyVersion++;
  watcher?.cancel();
  watcher = null;
  if (estimateTimer) window.clearTimeout(estimateTimer);
  window.speechSynthesis?.cancel();
  loading.value = true;
  tool.value = null;
  generating.value = false; chatSending.value = false; uploading.value = false;
  voiceVersion++;
  library.value = undefined; libraryError.value = ""; voiceSaving.value = false; voiceLoading.value = false;
  activeJob.value = null; observationInterrupted.value = false; submissionUnconfirmed.value = false;
  reconnectID.value = ""; pendingRequestKey.value = ""; pendingReplyIndex = undefined;
  historyChecked.value = false; historyLoading.value = false; deletionID.value = "";
  restoring.value = false; pendingInput.value = undefined;
  presetOpen.value = false; savingPreset.value = false; presetError.value = "";
  loadError.value = ""; catalogError.value = ""; actionError.value = ""; historyError.value = "";
  prompt.value = ""; chatInput.value = ""; referenceURL.value = ""; referenceName.value = ""; uploadError.value = "";
  chatMessages.value = []; downloading.value = "";
  clearOutput();
  history.value = []; presets.value = []; styles.value = []; voices.value = [];
  style.value = "柔光水彩"; voice.value = "star-gentle";
  estimate.value = null; estimateError.value = ""; estimating.value = false;
  count.value = 1; duration.value = 5; speed.value = .92; resolution.value = "1080p";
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
    if (isVoiceClone.value) await loadVoiceLibrary(version);
    else await loadCatalog(version);
    if (disposed || version !== loadVersion) return;
    void loadHistory();
    void refreshEstimate();
    const jobID = readPendingJob(key);
    if (jobID && !submissionUnconfirmed.value) void resumeJob(jobID);
  } catch (error) {
    if (!disposed && version === loadVersion) loadError.value = formatApiError(error);
  } finally {
    if (!disposed && version === loadVersion) loading.value = false;
  }
}

async function loadVoiceLibrary(version = loadVersion) {
  const request = ++voiceVersion;
  voiceLoading.value = true;
  libraryError.value = "";
  try {
    const data = await api.get<VoiceLibrary>("/api/v1/voice-clones");
    if (!Array.isArray(data?.items)) throw new Error("个人音色暂时无法读取，请重试。");
    if (disposed || version !== loadVersion || request !== voiceVersion) return;
    library.value = data;
    if (!loading.value) void refreshEstimate();
  } catch (error) {
    if (disposed || version !== loadVersion || request !== voiceVersion) return;
    if (!library.value) throw error;
    libraryError.value = formatApiError(error);
    library.value = {
      ...library.value, enabled: false, reason: "请先刷新音色，确认当前录音权限。",
      items: library.value.items.map(item => ({ ...item, available: false })),
    };
    estimateVersion++;
    estimate.value = null;
    estimating.value = false;
  } finally {
    if (!disposed && version === loadVersion && request === voiceVersion) voiceLoading.value = false;
  }
}

function voiceRevoked(id: string) {
  if (!library.value) return;
  library.value.items = library.value.items.filter(item => item.id !== id);
  if (recentVoice.value === id) recentVoice.value = "";
  void loadVoiceLibrary();
}

function onVoiceRecordingStarted() {
  if (locked.value || !retryableJob.value) return;
  activeJob.value = null;
  actionError.value = "";
}

function useRequestedVoice() {
  const requested = route.query.voice;
  if (tool.value?.key !== "tts" || typeof requested !== "string" || !requested) return;
  voice.value = voices.value.some(item => item.id === requested) ? requested : "";
}

async function createVoice({ file, voiceName }: { file: File; voiceName: string }) {
  if (voiceLoading.value || !library.value?.enabled || cost.value === undefined || locked.value) return;
  const body = new FormData();
  body.append("file", file);
  body.append("voiceName", voiceName);
  body.append("agreementVersion", library.value.agreementVersion);
  body.append("consent", "true");
  body.append("expectedCost", String(cost.value));
  await runJob(voiceName, undefined, body);
}

async function loadCatalog(version = loadVersion) {
  catalogLoading.value = true;
  const [styleData, voiceData, presetData] = await Promise.allSettled([
    isImageTool.value || isVideo.value ? api.get<Style[]>("/api/v1/catalog/styles") : [],
    isAudio.value ? api.get<Voice[]>("/api/v1/catalog/voices") : [],
    api.get<PromptPreset[]>("/api/v1/presets"),
  ]);
  if (disposed || version !== loadVersion) return;
  const missing: string[] = [];
  if (styleData.status === "fulfilled") {
    styles.value = styleData.value;
    if (!styles.value.some((item) => item.name === style.value) && styles.value[0]) style.value = styles.value[0].name;
  } else if (isImageTool.value || isVideo.value) missing.push("风格");
  if (voiceData.status === "fulfilled" && Array.isArray(voiceData.value)) {
    voices.value = voiceData.value;
    if (!voices.value.some(item => item.id === voice.value)) {
      voice.value = loading.value ? voices.value.find(item => !item.personal)?.id ?? "" : "";
    }
    useRequestedVoice();
  } else if (isAudio.value) {
    voices.value = [];
    voice.value = "";
    missing.push("音色");
  }
  if (presetData.status === "fulfilled") presets.value = presetData.value;
  else missing.push("提示词预设");
  catalogError.value = missing.length ? `${missing.join("、")}暂未加载，可重试获取。` : "";
  catalogLoading.value = false;
  if (!loading.value) scheduleEstimate();
}

async function loadHistory() {
  if (!tool.value || disposed) return;
  const version = ++historyVersion;
  const key = tool.value.key;
  const requestKey = pendingRequestKey.value;
  historyLoading.value = true;
  if (requestKey) historyChecked.value = false;
  historyError.value = "";
  try {
    const response = await api.get<JobList>("/api/v1/jobs", { tool: key, requestKey: requestKey || undefined, pageSize: 6 });
    if (disposed || version !== historyVersion) return;
    // 普通历史列表的迟到响应不能解除原请求的核对锁。
    if (!requestKey) {
      history.value = response.items ?? [];
      historyChecked.value = !submissionUnconfirmed.value;
      return;
    }
    if (requestKey !== pendingRequestKey.value) return;
    const original = response.items?.find(job => job.requestKey === requestKey && job.id);
    if (!original) {
      if (!submissionUnconfirmed.value) { toast.info("暂未找到原任务，仍将沿用原请求标识。"); return; }
      historyChecked.value = true;
      actionError.value = "暂未找到原任务，当前结果仍待核对。请稍后再次查询。";
      return true;
    }
    pendingInput.value = undefined;
    rememberJob(key, original.id);
    rememberRequest(key, "");
    pendingRequestKey.value = "";
    submissionUnconfirmed.value = false;
    historyChecked.value = false;
    void resumeJob(original.id);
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

async function reuseHistory(job: Job) {
  if (locked.value || isVoiceClone.value) return;
  const parameters = job.input?.parameters as Record<string, unknown> | undefined;
  if (isCanvasTool.value) {
    const version = loadVersion;
    restoring.value = true;
    try {
      const restored = await workbench.value?.restore(parameters ?? {});
      if (!restored || disposed || version !== loadVersion) return;
    } catch (error) {
      if (!disposed && version === loadVersion) uploadError.value = formatApiError(error);
      return;
    } finally {
      if (!disposed && version === loadVersion) restoring.value = false;
    }
  }
  const savedPrompt = historyPrompt(job);
  if (isChat.value) chatInput.value = savedPrompt;
  else prompt.value = savedPrompt;
  if (typeof parameters?.ratio === "string" && ratios.includes(parameters.ratio)) ratio.value = parameters.ratio;
  if (typeof parameters?.style === "string" && styles.value.some(item => item.name === parameters.style)) style.value = parameters.style;
  if (typeof parameters?.count === "number" && [1, 2, 4].includes(parameters.count)) count.value = parameters.count;
  if (typeof parameters?.duration === "number" && [3, 5, 10].includes(parameters.duration)) duration.value = parameters.duration;
  if (typeof parameters?.resolution === "string" && ["720p", "1080p", "4k"].includes(parameters.resolution)) resolution.value = parameters.resolution;
  if (isAudio.value && typeof parameters?.voice === "string") {
    voice.value = voices.value.some(item => item.id === parameters.voice) ? parameters.voice : "";
  }
  if (typeof parameters?.speed === "number" && parameters.speed >= .6 && parameters.speed <= 1.5) speed.value = parameters.speed;
  if (!isCanvasTool.value) {
    referenceURL.value = typeof parameters?.referenceUrl === "string" ? parameters.referenceUrl : "";
    referenceName.value = referenceURL.value ? "历史参考图" : "";
  }
  uploadError.value = "";
  activeJob.value = null;
  actionError.value = "";
  if (job.status === "succeeded") applyOutput(job);
  toast.success(job.status === "succeeded" && !isChat.value ? "已载入这次历史结果" : "已载入原任务输入，请确认后再生成");
  void nextTick(() => promptInput.value?.focus());
}

async function removeHistory(job: Job) {
  if (deletionID.value || locked.value || ["running", "queued"].includes(job.status)) return;
  if (!window.confirm("删除这条生成历史？已下载的文件不会受影响。")) return;
  deletionID.value = job.id;
  const version = loadVersion;
  try {
    await api.delete(`/api/v1/jobs/${encodeURIComponent(job.id)}`);
    if (disposed || version !== loadVersion) return;
    historyVersion++;
    historyLoading.value = false;
    history.value = history.value.filter((item) => item.id !== job.id);
    if (activeJob.value?.id === job.id) {
      activeJob.value = null;
      actionError.value = "";
    }
    if (resultJobID.value === job.id) clearOutput();
    toast.success("历史记录已删除");
  } catch (error) {
    if (!disposed && version === loadVersion) toast.error(formatApiError(error));
  } finally {
    if (!disposed && version === loadVersion) deletionID.value = "";
  }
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
  promptInput.value?.focus();
  try {
    await api.post(`/api/v1/presets/${preset.id}/use`);
    const list = await api.get<PromptPreset[]>("/api/v1/presets");
    if (!disposed && version === loadVersion) presets.value = list;
  } catch (error) {
    if (!disposed && version === loadVersion) toast.error(formatApiError(error));
  }
}

function openPresetDialog() {
  presetError.value = "";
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
  if (isChat.value || isTextOnly.value) return "type";
  if (isVideo.value) return "video";
  if (isAudio.value) return "mic";
  return "image";
}

function applyExample(example: string) {
  if (locked.value) return;
  if (isChat.value) chatInput.value = example;
  else prompt.value = example;
  promptInput.value?.focus();
}

function scheduleEstimate() {
  if (!tool.value || loading.value || generating.value || isVoiceClone.value) return;
  estimateVersion++; estimate.value = null; estimating.value = true;
  if (estimateTimer) window.clearTimeout(estimateTimer);
  estimateTimer = window.setTimeout(() => void refreshEstimate(), 350);
}

async function refreshEstimate() {
  if (!tool.value || disposed) return;
  if (isVoiceClone.value && !library.value?.enabled || isAudio.value && !isVoiceClone.value && !selectedVoice.value) {
    estimateVersion++;
    estimate.value = null;
    estimating.value = false;
    estimateError.value = "";
    return;
  }
  const version = ++estimateVersion;
  if (estimateTimer) window.clearTimeout(estimateTimer);
  estimating.value = true;
  estimateError.value = "";
  try {
    const result = await api.post<JobEstimate>("/api/v1/jobs/estimate", {
      tool: tool.value.key,
      prompt: isChat.value ? chatInput.value.trim() : prompt.value.trim() || defaultPrompt.value,
      parameters: isVoiceClone.value ? {} : jobParameters.value,
    });
    if (!disposed && version === estimateVersion) estimate.value = result;
  } catch (error) {
    if (!disposed && version === estimateVersion) { estimate.value = null; estimateError.value = formatApiError(error); }
  } finally {
    if (!disposed && version === estimateVersion) estimating.value = false;
  }
}

async function uploadReference(event: Event) {
  const input = event.target as HTMLInputElement;
  const file = input.files?.[0];
  input.value = "";
  if (!file || locked.value) return;
  uploadError.value = "";
  if (!file.type.startsWith("image/")) { uploadError.value = "请选择图片文件。"; return; }
  const version = loadVersion;
  uploading.value = true;
  try {
    const asset = await api.upload<{ url: string; name: string }>("/api/v1/media/uploads", file);
    if (disposed || version !== loadVersion) return;
    referenceURL.value = asset.url;
    referenceName.value = asset.name;
    toast.success("参考图已上传");
  } catch (error) {
    if (!disposed && version === loadVersion) uploadError.value = formatApiError(error);
  } finally {
    if (!disposed && version === loadVersion) uploading.value = false;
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

function reloadMedia() {
  mediaError.value = false;
  mediaVersion.value++;
}

function clearOutput() {
  results.value = [];
  recentVoice.value = "";
  textResult.value = "";
  audioUrl.value = "";
  videoUrl.value = "";
  resultJobID.value = "";
  imagePreview.value = "";
  comparisonSource.value = "";
  comparisonIndex.value = -1;
  localResult.value = false;
  reloadMedia();
}

function applyOutput(job: Job) {
  results.value = historyImages(job);
  recentVoice.value = typeof job.output?.voiceId === "string" ? job.output.voiceId : "";
  textResult.value = historyText(job);
  audioUrl.value = typeof job.output?.audioUrl === "string" ? job.output.audioUrl : "";
  const mimeType = job.output?.mimeType;
  audioExtension.value = mimeType === "audio/mpeg" ? "mp3" : mimeType === "audio/mp4" ? "m4a" : "wav";
  const video = job.output?.videoUrl ?? job.output?.clipUrl;
  videoUrl.value = typeof video === "string" ? video : "";
  resultJobID.value = job.id;
  const parameters = job.input?.parameters as Record<string, unknown> | undefined;
  comparisonSource.value = isCanvasTool.value && typeof parameters?.referenceUrl === "string" ? parameters.referenceUrl : "";
  comparisonIndex.value = -1;
  localResult.value = job.output?.mode === "local-preview";
  reloadMedia();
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
    if (key === "voice-clone") {
      recorder.value?.reset();
      void loadVoiceLibrary();
    }
    if (chatIndex !== undefined) {
      chatMessages.value[chatIndex] = { role: "assistant", content: historyText(finished) || "任务已完成，可在任务详情中查看结果。" };
    }
    if (!hasResult.value && !isChat.value) actionError.value = "任务已结束，但没有返回可展示的结果。请到任务详情核对。";
    try { await session.refreshProfile(); } catch { toast.info("结果已生成，积分余额暂未刷新。"); }
    if (!disposed && version === runVersion) void loadHistory();
  } catch (error) {
    if (disposed || version !== runVersion) return;
    actionError.value = formatApiError(error);
    const terminal = activeJob.value !== null && canRetry(activeJob.value);
    observationInterrupted.value = !terminal;
    if (terminal) {
      rememberJob(key, "");
      if (key === "voice-clone") {
        recorder.value?.reset();
        void loadVoiceLibrary();
      }
      void loadHistory();
    } else {
      reconnectID.value = job.id;
      pendingReplyIndex = chatIndex;
    }
    if (chatIndex !== undefined) {
      chatMessages.value[chatIndex] = {
        role: "assistant",
        content: terminal ? actionError.value : "进度连接已中断，请重新连接查询这次任务，不必再次发送。",
        error: true,
      };
    }
  } finally {
    if (!disposed && version === runVersion) {
      generating.value = false;
      chatSending.value = false;
      watcher = null;
      void nextTick(scrollChatToEnd);
    }
  }
}

async function resumeJob(id = reconnectID.value || activeJob.value?.id || "") {
  if (!tool.value || !id || generating.value || submissionUnconfirmed.value) return;
  const key = tool.value.key;
  const version = ++runVersion;
  generating.value = true;
  actionError.value = "";
  observationInterrupted.value = false;
  reconnectID.value = id;
  try {
    const job = await api.get<Job>(`/api/v1/jobs/${encodeURIComponent(id)}`);
    if (disposed || version !== runVersion) return;
    const jobTool = (job.input?.parameters as Record<string, unknown> | undefined)?.tool;
    if (jobTool !== key) {
      rememberJob(key, "");
      reconnectID.value = "";
      actionError.value = "该任务不属于当前工具，请到任务中心查看。";
      return;
    }
    if (isChat.value) {
      if (pendingReplyIndex === undefined) {
        chatMessages.value.push({ role: "user", content: historyPrompt(job) });
        pendingReplyIndex = chatMessages.value.length;
      }
      chatMessages.value[pendingReplyIndex] = { role: "assistant", content: "", pending: true };
      if (chatInput.value.trim() === historyPrompt(job)) chatInput.value = "";
      void nextTick(scrollChatToEnd);
    }
    const chatIndex = pendingReplyIndex;
    pendingReplyIndex = undefined;
    reconnectID.value = "";
    await observeJob(job, version, key, chatIndex);
  } catch (error) {
    if (disposed || version !== runVersion) return;
    if (error instanceof ApiError && error.status === 404) {
      rememberJob(key, "");
      reconnectID.value = "";
      activeJob.value = null;
      pendingReplyIndex = undefined;
      if (key === "voice-clone") recorder.value?.reset();
      actionError.value = "原任务已删除或不可用，可在任务中心核对其他记录。";
      return;
    }
    actionError.value = formatApiError(error);
    observationInterrupted.value = true;
  } finally {
    if (!disposed && version === runVersion) {
      generating.value = false;
      void refreshEstimate();
    }
  }
}

async function runJob(inputPrompt: string, chatIndex?: number, prepared?: Record<string, unknown> | FormData) {
  if (!tool.value || locked.value || !estimate.value?.canRun || estimating.value) return;
  const key = tool.value.key;
  const ownerID = session.user?.id || 'current';
  const version = ++runVersion;
  const usingOriginalKey = Boolean(pendingRequestKey.value);
  generating.value = true; chatSending.value = isChat.value;
  actionError.value = ""; activeJob.value = null;
  pendingReplyIndex = undefined;
  reconnectID.value = "";
  try {
    pendingRequestKey.value ||= createRequestKey();
  } catch (error) {
    actionError.value = formatApiError(error);
    generating.value = false; chatSending.value = false;
    submissionUnconfirmed.value = false;
    if (chatIndex !== undefined) chatMessages.value[chatIndex] = { role: "assistant", content: actionError.value, error: true };
    return;
  }
  const requestKey = pendingRequestKey.value;
  const expectedCost = estimate.value.cost;
  const submittedParameters = prepared instanceof FormData ? undefined : { ...(prepared ?? jobParameters.value) };
  try {
    rememberRequest(key, requestKey, ownerID);
    const body = prepared instanceof FormData ? prepared : {
      requestKey,
      prompt: inputPrompt,
      expectedCost,
      parameters: submittedParameters,
    };
    if (body instanceof FormData) body.set("requestKey", requestKey);
    const job = await api.post<Job>(`/api/v1/tools/${encodeURIComponent(key)}/runs`, body);
    if (!job || typeof job.id !== "string" || !job.id.trim()) throw new ApiError("生成响应缺少任务标识，请查询原任务", 200, 1504);
    if (!disposed && version === runVersion && pendingRequestKey.value === requestKey) {
      pendingRequestKey.value = "";
      pendingInput.value = undefined;
    }
    rememberRequest(key, "", ownerID);
    if (disposed || version !== runVersion) { rememberJob(key, job.id, ownerID); return; }
    await observeJob(job, version, key, chatIndex);
  } catch (error) {
    if (!disposed && version === runVersion) {
      actionError.value = formatApiError(error);
      submissionUnconfirmed.value = usingOriginalKey || !(error instanceof ApiError) || error.commitUnconfirmed;
      if (!submissionUnconfirmed.value) { pendingRequestKey.value = ""; rememberRequest(key, "", ownerID); }
      // 只在当前页面保留可复用的普通表单，录音和原图字节不进入恢复存储。
      pendingInput.value = submissionUnconfirmed.value && submittedParameters
        ? { prompt: inputPrompt, parameters: submittedParameters, cost: expectedCost }
        : undefined;
      historyChecked.value = false;
      if (chatIndex !== undefined) {
        if (submissionUnconfirmed.value) pendingReplyIndex = chatIndex;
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
  let parameters: Record<string, unknown> | undefined;
  if (isCanvasTool.value) {
    const board = workbench.value;
    if (!board) return;
    const version = loadVersion;
    uploadError.value = "";
    uploading.value = true;
    try {
      parameters = { style: style.value, count: count.value, ...await board.prepare() };
    } catch (error) {
      if (!disposed && version === loadVersion) uploadError.value = formatApiError(error);
      return;
    } finally {
      if (!disposed && version === loadVersion) uploading.value = false;
    }
    if (disposed || version !== loadVersion) return;
  }
  void nextTick(() => resultHeading.value?.focus());
  await runJob(prompt.value.trim() || defaultPrompt.value, undefined, parameters);
}

async function sendChat(message?: string) {
  const content = (message ?? chatInput.value).trim();
  if (!content || !tool.value || !canGenerate.value) return;
  chatMessages.value.push({ role: "user", content });
  chatMessages.value.push({ role: "assistant", content: "", pending: true });
  const index = chatMessages.value.length - 1;
  const running = runJob(content, index);
  if (generating.value) chatInput.value = "";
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
  chatMessages.value = [];
  chatInput.value = "";
  activeJob.value = null;
  actionError.value = "";
  clearOutput();
  void nextTick(() => promptInput.value?.focus());
}
async function replaySubmission() {
  const original = pendingInput.value;
  if (!original || !historyChecked.value || historyLoading.value || !pendingRequestKey.value ||
      !estimate.value?.canRun || estimating.value || estimate.value.cost !== original.cost) return;
  const chatIndex = pendingReplyIndex;
  submissionUnconfirmed.value = false;
  historyChecked.value = false;
  await runJob(original.prompt, chatIndex, original.parameters);
}

async function allowAfterReview() {
  if (!tool.value || !historyChecked.value || historyLoading.value || !pendingRequestKey.value) return;
  const key = pendingRequestKey.value;
  // 结束核对前再查一次。即便此前请求仍在提交，下次操作也只能占用同一幂等键。
  if (!await loadHistory() || disposed || key !== pendingRequestKey.value) return;
  pendingReplyIndex = undefined;
  pendingInput.value = undefined;
  submissionUnconfirmed.value = false;
  historyChecked.value = false;
  actionError.value = "";
  if (isVoiceClone.value) recorder.value?.reset();
}

function speakText(text: string) {
  if (!text) return;
  if (typeof SpeechSynthesisUtterance === "undefined" || !window.speechSynthesis) {
    toast.info("当前浏览器不支持试听，可生成后播放音频文件。");
    return;
  }
  window.speechSynthesis?.cancel();
  const utterance = new SpeechSynthesisUtterance(text);
  utterance.lang = "zh-CN";
  utterance.rate = speed.value;
  window.speechSynthesis?.speak(utterance);
}

async function download(url: string, index?: number) {
  if (!url || downloading.value) return;
  const version = loadVersion;
  downloading.value = url;
  try {
    const source = await api.mediaSource(url);
    if (disposed || version !== loadVersion) {
      source.release();
      return;
    }
    const anchor = document.createElement("a");
    anchor.href = source.url;
    const name = tool.value?.name || "星页";
    const imageType = url.match(/\.(png|jpe?g|webp|svg)(?:[?#]|$)/i)?.[1] || "png";
    anchor.download = index === undefined ? `${name}.${audioExtension.value}` : `${name}-${index + 1}.${imageType}`;
    anchor.target = "_blank";
    anchor.rel = "noopener noreferrer";
    anchor.click();
    window.setTimeout(source.release, 4000);
  } catch (error) {
    if (!disposed && version === loadVersion) toast.error(formatApiError(error));
  } finally {
    if (!disposed && version === loadVersion) downloading.value = "";
  }
}

async function copyText(value: string) {
  try { await navigator.clipboard.writeText(value); toast.success("已复制"); }
  catch { toast.error("复制失败，可选中文字后手动复制。"); }
}

watch([() => route.params.key, () => session.user?.id], load);
watch(() => route.query.voice, useRequestedVoice);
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
  <div v-if="loading" class="tool-workspace-loading" role="status" aria-busy="true" aria-label="正在加载工具">
    <div class="skeleton tool-workspace-loading-head" />
    <div class="tool-workspace-loading-grid"><div class="skeleton" /><div class="skeleton" /></div>
  </div>
  <div v-else-if="loadError" class="page-load-error" role="alert">
    <AppIcon name="wand" :size="28" />
    <strong>工具暂时无法加载</strong>
    <p>{{ loadError }}</p>
    <button class="secondary-button" @click="load">重新加载</button>
    <RouterLink class="ghost-button" to="/tools">返回全部工具</RouterLink>
  </div>

  <div v-else-if="tool" class="tool-workspace" :class="{ 'chat-mode': isChat }">
    <header class="tool-workspace-head">
      <button class="wizard-back" @click="router.push('/tools')"><AppIcon name="chevron-left" :size="17" /> 全部工具</button>
      <div class="tool-title">
        <span class="tool-title-icon"><AppIcon :name="toolIcon()" :size="23" /></span>
        <div><h2>{{ tool.name }}</h2><p>{{ tool.description }}</p></div>
      </div>
      <div class="tool-head-actions">
        <RouterLink class="balance-note" to="/billing"><AppIcon name="credit" :size="17" /> {{ session.formattedBalance }} 可用积分</RouterLink>
        <span v-if="!isVoiceClone || library?.enabled" class="tool-cost" :class="{ 'estimate-blocked': estimateError || (estimate && !estimate.canRun) }" role="status">
          {{ estimating ? "正在预估…" : cost !== undefined ? `本次预计 ${cost} 积分` : "积分暂不可用" }}
        </span>
      </div>
    </header>

    <div v-if="pendingRequestKey && !submissionUnconfirmed && !generating" class="tool-feedback" role="status">
      <span>本次编辑沿用原请求标识。若原任务已受理，可直接查看原记录。</span>
      <button class="text-button" :disabled="historyLoading" @click="loadHistory">查询原任务</button>
    </div>
    <div v-if="catalogError" class="tool-feedback" role="alert">
      <span>{{ catalogError }}</span>
      <button class="text-button" :disabled="catalogLoading" @click="loadCatalog()">{{ catalogLoading ? "加载中…" : "重新加载" }}</button>
    </div>
    <div v-if="estimateError" class="tool-feedback error" role="alert">
      <span>{{ estimateError }}。请获取本次积分后再生成。</span>
      <button class="text-button" :disabled="estimating" @click="refreshEstimate">重新预估</button>
    </div>
    <div v-if="estimate && !estimate.canRun" class="tool-feedback" role="alert">
      <span>{{ estimate.blockedReason || `当前余额不足，本次预计需要 ${estimate.cost} 积分。` }}</span>
      <RouterLink to="/billing" class="text-button">查看积分</RouterLink>
      <button class="text-button" :disabled="estimating" @click="refreshEstimate">重新预估</button>
    </div>

    <section :class="[{ 'with-board': isCanvasTool }, isChat ? 'chat-workspace' : 'generator-workspace']">
      <ImageWorkbench
        v-if="isCanvasTool" :key="tool.key" ref="workbench" :tool="tool.key" :disabled="locked"
        @source-changed="uploadError = ''"
      />
      <div v-if="isChat" class="chat-main">
        <div class="chat-toolbar">
          <h3>创作对话</h3>
          <button class="ghost-button" :disabled="locked" @click="clearChat"><AppIcon name="plus" :size="16" /> 新对话</button>
        </div>
        <div ref="chatScroll" class="chat-scroll" role="log" aria-live="polite" aria-label="创作对话记录" tabindex="0">
          <div v-if="!chatMessages.length && !generating" class="chat-prompt-card">
            <ToolArtwork class="chat-art" tool-key="chat">
              <AppIcon name="book" :size="28" />
            </ToolArtwork>
            <strong>试试这样问</strong>
            <button v-for="example in examples" :key="example" :disabled="locked" @click="applyExample(example)">
              {{ example }}<AppIcon name="chevron-right" :size="16" />
            </button>
          </div>
          <div v-for="(message, index) in chatMessages" :key="index" class="chat-message" :class="message.role">
            <span class="chat-avatar" aria-hidden="true">
              <AppIcon v-if="message.role === 'assistant'" name="sparkles" :size="18" />
              <template v-else>{{ session.initial }}</template>
            </span>
            <div class="chat-bubble" :class="{ 'message-error': message.error }">
              <div v-if="message.pending" class="chat-typing"><i /><i /><i /><span>{{ activeJob?.stage || "正在思考" }}</span></div>
              <template v-else>
                <p>{{ message.content }}</p>
                <button v-if="message.role === 'assistant' && !message.error" class="text-button" @click="copyText(message.content)">
                  <AppIcon name="copy" :size="14" /> 复制
                </button>
              </template>
            </div>
          </div>
        </div>
        <div class="chat-composer">
          <textarea
            ref="promptInput" v-model="chatInput" :disabled="locked" rows="3" maxlength="2000"
            aria-label="发送给创作助手的内容" placeholder="写下你的问题或故事想法……" @keydown="onChatKeydown"
          />
          <div class="chat-composer-foot">
            <span>Enter 发送 · Shift+Enter 换行 · {{ chatInput.length }}/2000</span>
            <button class="chat-send" :disabled="!canGenerate" aria-label="发送消息" @click="sendChat()">
              <AppIcon :name="chatSending ? 'refresh' : 'chevron-right'" :size="20" :class="{ spin: chatSending }" />
            </button>
          </div>
        </div>
      </div>

      <VoiceRecorder
        v-else-if="isVoiceClone && library" ref="recorder"
        :policy="library" :disabled="locked || voiceLoading" :estimating="estimating"
        :cost="cost" :can-submit="!!estimate?.canRun" @recording-started="onVoiceRecordingStarted" @submit="createVoice"
      />

      <div v-else class="generator-panel">
        <fieldset class="tool-input-fields" :disabled="locked" aria-labelledby="input-title">
          <div class="generator-panel-head">
            <h3 id="input-title">{{ formCopy.heading }}</h3>
            <button class="ghost-button small" :disabled="!prompt.trim()" @click="openPresetDialog">
              <AppIcon name="save" :size="15" /> 保存当前提示词
            </button>
          </div>
          <label class="generator-prompt">
            <textarea
              ref="promptInput" v-model="prompt" maxlength="2000" rows="4" aria-label="创作提示词或正文"
              :placeholder="formCopy.placeholder"
            />
            <span><span v-if="defaultPrompt">留空时使用默认描述</span>{{ prompt.length }}/2000</span>
          </label>
          <details v-if="examples.length" class="generator-inspiration">
            <summary><AppIcon name="sparkles" :size="16" /> 灵感示例 <AppIcon name="chevron-down" :size="15" /></summary>
            <div class="generator-example-row">
              <button v-for="example in examples" :key="example" @click="applyExample(example)">{{ example }}</button>
            </div>
          </details>
          <div v-if="relevantPresets.length" class="preset-strip" role="group" aria-label="提示词预设">
            <div v-if="recentPresets.length" class="preset-row">
              <small>最近使用</small>
              <button v-for="preset in recentPresets" :key="preset.id" :title="preset.prompt" @click="applyPreset(preset)">{{ preset.name }}</button>
            </div>
            <div v-if="officialPresets.length" class="preset-row">
              <small>官方模板</small>
              <button v-for="preset in officialPresets.slice(0, 4)" :key="preset.id" :title="preset.prompt" @click="applyPreset(preset)">{{ preset.name }}</button>
            </div>
            <div v-if="myPresets.length" class="preset-row">
              <small>我的预设</small>
              <button v-for="preset in myPresets.slice(0, 4)" :key="preset.id" :title="preset.prompt" @click="applyPreset(preset)">{{ preset.name }}</button>
            </div>
          </div>

          <div v-if="isImageTool || isVideo" class="generator-section">
            <div class="generator-section-head"><h3>{{ isCanvasTool ? "生成设置" : "画面设置" }}</h3></div>
            <div v-if="!isCanvasTool" class="reference-controls">
              <button class="reference-upload" type="button" :aria-busy="uploading" @click="referenceInput?.click()">
                <img v-if="referenceURL" v-media-src="referenceURL" alt="参考图" />
                <AppIcon v-else name="upload" :size="21" />
                <span v-if="uploading">正在上传…</span>
                <span v-else-if="referenceURL">{{ referenceName || "参考图已上传" }}<small>点击更换图片</small></span>
                <span v-else>
                  {{ requiresReference ? "上传参考图（必填）" : "添加参考图（可选）" }}
                  <small>上传照片或线稿，帮助 AI 理解角色与构图</small>
                </span>
              </button>
              <input ref="referenceInput" type="file" hidden accept="image/*" @change="uploadReference" />
              <button v-if="referenceURL" class="ghost-button" @click="referenceURL = ''; referenceName = ''; uploadError = ''">移除参考图</button>
            </div>
            <div v-if="uploadError" class="tool-feedback error" role="alert">
              <span>{{ uploadError }}</span>
              <button v-if="!isCanvasTool" class="text-button" @click="referenceInput?.click()">重新选择图片</button>
            </div>
            <div v-if="!isCanvasTool" class="field compact">
              <span>画面比例</span>
              <div class="ratio-grid compact-ratios" role="group" aria-label="画面比例">
                <button v-for="item in ratios" :key="item" :aria-pressed="ratio === item" :class="{ active: ratio === item }" @click="ratio = item">
                  <i aria-hidden="true" :style="{ aspectRatio: item.replace(':', '/') }" />{{ item }}
                </button>
              </div>
            </div>
            <div class="field-row">
              <label class="field compact">
                <span>风格</span>
                <select v-model="style" :disabled="!styles.length">
                  <option v-if="!styles.length" :value="style">暂无可选风格</option>
                  <option v-for="item in styles" :key="item.id">{{ item.name }}</option>
                </select>
              </label>
              <label v-if="!isVideo" class="field compact">
                <span>生成数量</span>
                <select v-model.number="count"><option :value="1">1 张</option><option :value="2">2 张</option><option :value="4">4 张</option></select>
              </label>
            </div>
            <div v-if="styles.length" class="style-thumb-row" role="group" aria-label="风格预览">
              <button
                v-for="item in styles.slice(0, 4)" :key="item.id" :class="{ active: style === item.name }"
                :aria-pressed="style === item.name" :title="item.name" @click="style = item.name"
              >
                <img v-if="item.previewUrl" v-media-src="item.previewUrl" alt="" />
                <span>{{ item.name }}</span>
              </button>
            </div>
            <div v-if="isVideo" class="field-row">
              <label class="field compact">
                <span>时长</span>
                <select v-model.number="duration"><option :value="3">3 秒</option><option :value="5">5 秒</option><option :value="10">10 秒</option></select>
              </label>
              <label class="field compact">
                <span>分辨率</span>
                <select v-model="resolution"><option>720p</option><option>1080p</option><option>4k</option></select>
              </label>
            </div>
          </div>
          <div v-if="isAudio" class="generator-section">
            <div class="generator-section-head"><h3>声音设置</h3></div>
            <label class="field compact">
              <span>音色</span>
              <select v-model="voice" :disabled="!voices.length">
                <option v-if="!voice || !voices.length" value="" disabled>{{ voices.length ? "请重新选择音色" : "暂无可选音色" }}</option>
                <option v-for="item in voices" :key="item.id" :value="item.id">{{ item.name }} · {{ item.style }}</option>
              </select>
            </label>
            <label class="field compact">
              <span>语速 <b>{{ speed.toFixed(2) }}×</b></span>
              <input v-model.number="speed" type="range" min="0.6" max="1.5" step="0.02" />
            </label>
            <button class="voice-preview-button soft" :disabled="!prompt.trim()" @click="speakText(prompt)">
              <AppIcon name="play" :size="16" /> 使用浏览器音色试听
            </button>
            <RouterLink class="text-button" to="/tools/voice-clone">管理个人音色 <AppIcon name="chevron-right" :size="15" /></RouterLink>
          </div>
        </fieldset>
        <p v-if="isCanvasTool && estimate?.localPreview" class="preview-note">
          本地预览免费，按线条、颜色与周围像素处理画面。
        </p>
        <button class="generator-submit" :disabled="!canGenerate" aria-describedby="generation-hint" @click="generate">
          <AppIcon :name="generating ? 'refresh' : 'sparkles'" :size="18" :class="{ spin: generating }" />
          {{ uploading && isCanvasTool ? "正在上传画布…" : generating ? "正在生成…" : formCopy.submit }}
          <span>{{ estimating ? "计算中…" : cost !== undefined ? `${cost} 积分` : '暂不可用' }}</span>
        </button>
        <p id="generation-hint" class="generation-hint">{{ inputHint }}</p>
      </div>

      <aside :class="isChat ? 'chat-side' : 'result-panel'" :aria-label="isChat ? '对话任务与历史' : '创作结果'">
        <div v-if="!isChat && (!isVoiceClone || activeJob || actionError)" class="result-panel-head">
          <h3 ref="resultHeading" tabindex="-1">{{ formCopy.result }}</h3>
          <span class="badge" :class="{ failed: retryableJob, success: hasResult && !locked && !actionError }" role="status">{{ resultLabel }}</span>
        </div>
        <div v-if="generating && !retryableJob && activeJob?.status !== 'succeeded'" class="result-loading tool-task-bar" role="status">
          <div class="tool-generation-head">
            <strong>{{ activeJob?.stage || (reconnectID ? "正在查询原任务…" : "正在提交任务…") }}</strong>
            <b v-if="activeJob">{{ activeJob.progress }}%</b>
          </div>
          <progress v-if="activeJob" :value="activeJob.progress" max="100" aria-label="生成进度" />
          <div v-if="activeJob" class="tool-generation-links">
            <span>{{ connectionLabel }}</span>
            <RouterLink :to="{ path: '/jobs', query: { job: activeJob.id } }">查看任务详情 <AppIcon name="chevron-right" :size="15" /></RouterLink>
          </div>
        </div>
        <div v-if="retryableJob" class="tool-feedback error task-recovery" role="alert">
          <strong>{{ retryableJob.status === "canceled" ? "任务已取消" : "生成失败" }}</strong>
          <span v-if="retryableJob.error">{{ retryableJob.error }}</span>
          <span v-if="isVoiceClone">本次录音授权已结束。请重新确认授权并录制声音。</span>
          <div class="recovery-links">
            <RouterLink class="secondary-button" :to="{ path: '/jobs', query: { job: retryableJob.id } }">
              {{ isVoiceClone ? "查看任务详情" : "去任务中心重试" }} <AppIcon name="chevron-right" :size="15" />
            </RouterLink>
            <button v-if="!isVoiceClone" class="text-button" :disabled="locked" @click="retryableJob && reuseHistory(retryableJob)">载入原输入</button>
          </div>
        </div>
        <div v-else-if="actionError" class="tool-feedback error task-recovery" role="alert">
          <strong v-if="observationInterrupted">进度连接已中断</strong>
          <strong v-else-if="submissionUnconfirmed">提交结果待核对</strong>
          <span>{{ actionError }}</span>
          <div v-if="observationInterrupted" class="recovery-links">
            <button class="secondary-button" @click="resumeJob()">重新连接任务</button>
            <RouterLink class="text-button" :to="{ path: '/jobs', query: { job: reconnectID } }">查看任务详情</RouterLink>
          </div>
          <div v-if="submissionUnconfirmed" class="recovery-links">
            <button class="secondary-button" :disabled="historyLoading" @click="loadHistory">查询最新记录</button>
            <button
              v-if="historyChecked && pendingInput && estimate?.canRun && estimate.cost === pendingInput.cost"
              class="secondary-button" :disabled="historyLoading || estimating" @click="replaySubmission"
            >用原请求重试</button>
            <RouterLink class="text-button" to="/jobs">查看任务中心</RouterLink>
            <button v-if="historyChecked && (!pendingInput || estimate?.cost !== pendingInput.cost || !estimate?.canRun)" class="text-button" :disabled="historyLoading || estimating" @click="allowAfterReview">核对后沿用原请求编辑</button>
          </div>
        </div>

        <template v-if="!isChat">
          <p v-if="hasResult && previousOutput" class="previous-output">上次生成结果</p>
          <p v-if="hasResult && localResult" class="preview-note">本地预览</p>
          <PersonalVoices
            v-if="isVoiceClone && library" v-model:saving="voiceSaving"
            :library="library" :recent-id="recentVoice" :disabled="locked && !voiceSaving"
            :refreshing="voiceLoading" :error="libraryError" @refresh="loadVoiceLibrary()" @revoked="voiceRevoked"
          />
          <div v-if="hasResult && !recentVoice" :key="mediaVersion" class="result-media" @error.capture="mediaError = true">
            <div v-if="mediaError" class="tool-feedback error" role="alert">
              <span>部分文件预览失败。</span>
              <button class="text-button" @click="reloadMedia">重新加载预览</button>
            </div>
            <div v-if="videoUrl" class="tool-video-result">
              <video v-media-src="videoUrl" controls preload="metadata" playsinline aria-label="生成视频" />
            </div>
            <div v-if="results.length" class="result-image-grid" :class="{ single: results.length === 1 }">
              <figure v-for="(image, index) in results" :key="index">
                <ImageComparison v-if="comparisonIndex === index" :before="comparisonSource" :after="image" :index="index" />
                <button v-else class="result-image-open" :aria-label="`放大查看方案 ${index + 1}`" @click="imagePreview = image">
                  <img v-media-src="image" :alt="`生成结果 ${index + 1}`" />
                </button>
                <figcaption>
                  <span>方案 {{ index + 1 }}</span>
                  <button v-if="comparisonSource" :aria-pressed="comparisonIndex === index" @click="comparisonIndex = comparisonIndex === index ? -1 : index">
                    {{ comparisonIndex === index ? "结束对比" : "对比原图" }}
                  </button>
                  <button :disabled="Boolean(downloading)" @click="download(image, index)">
                    <AppIcon name="download" :size="15" /> {{ downloading === image ? "下载中…" : "下载" }}
                  </button>
                </figcaption>
              </figure>
            </div>
            <div v-if="textResult || audioUrl" class="text-result">
              <audio v-if="audioUrl" class="tts-result-audio" v-media-src="audioUrl" controls preload="metadata" aria-label="合成旁白" />
              <p v-if="textResult" tabindex="0">{{ textResult }}</p>
              <div class="text-result-actions">
                <button v-if="textResult" class="secondary-button" @click="copyText(textResult)"><AppIcon name="copy" :size="15" /> 复制</button>
                <button v-if="isAudio && textResult" class="secondary-button" @click="speakText(textResult)"><AppIcon name="play" :size="15" /> 浏览器试听</button>
                <button v-if="isAudio && audioUrl" class="primary-button" :disabled="Boolean(downloading)" @click="download(audioUrl)">
                  <AppIcon name="download" :size="15" /> {{ downloading === audioUrl ? "下载中…" : "下载音频" }}
                </button>
              </div>
            </div>
          </div>
          <div v-else-if="!generating && !actionError && !retryableJob && !isVoiceClone" class="result-empty">
            <template v-if="activeJob?.status === 'succeeded'">
              <strong>任务已完成</strong>
              <p>暂时没有可预览的文件，请在任务中心查看详情。</p>
              <RouterLink v-if="!resultJobID" class="text-button" :to="{ path: '/jobs', query: { job: activeJob.id } }">
                查看任务详情
              </RouterLink>
            </template>
            <template v-else-if="!prompt.trim() && examples.length">
              <ToolArtwork v-if="!isCanvasTool" class="example-art" :tool-key="tool.key">
                <AppIcon :name="toolIcon()" :size="26" />
              </ToolArtwork>
              <div class="example-copy">
                <span>{{ isAudio ? "旁白示例" : "灵感示例" }}</span>
                <strong>{{ examples[0] }}</strong>
                <button type="button" class="text-button" :disabled="locked" @click="applyExample(examples[0])">
                  填入示例 <AppIcon name="chevron-right" :size="16" />
                </button>
              </div>
            </template>
            <p v-else>{{ formCopy.hint }}</p>
          </div>
        </template>
        <RouterLink v-if="resultJobID" class="result-job-link" :to="{ path: '/jobs', query: { job: resultJobID } }">
          {{ previousOutput ? "查看上次任务与文件" : "查看本次任务与文件" }} <AppIcon name="chevron-right" :size="15" />
        </RouterLink>

        <section class="tool-history-panel" aria-labelledby="history-title">
          <div class="tool-history-head">
            <h4 id="history-title">本工具历史结果</h4>
            <button v-if="!submissionUnconfirmed" class="ghost-button small" :disabled="historyLoading || Boolean(deletionID)" @click="loadHistory">
              <AppIcon name="refresh" :size="15" :class="{ spin: historyLoading }" /> 刷新
            </button>
          </div>
          <div v-if="historyLoading && !history.length" class="tool-history-loading" aria-busy="true" role="status" aria-label="正在加载历史结果">
            <div v-for="index in 3" :key="index" class="skeleton" />
          </div>
          <div v-if="historyError" class="tool-feedback error" role="alert">
            <span>{{ historyError }}</span><button class="text-button" @click="loadHistory">重试历史</button>
          </div>
          <div v-if="history.length" class="tool-history-list" :aria-busy="historyLoading" tabindex="0">
            <article v-for="job in history" :key="job.id" class="tool-history-item" :class="{ current: job.id === resultJobID }">
              <div class="tool-history-preview">
                <img v-if="historyImages(job)[0]" v-media-src="historyImages(job)[0]" alt="历史生成结果" />
                <span v-else><AppIcon :name="canRetry(job) ? 'refresh' : toolIcon()" :size="21" /></span>
              </div>
              <div class="tool-history-copy">
                <strong :title="historyPrompt(job)">{{ historyPrompt(job) || tool.name }}</strong>
                <small><span :class="{ 'history-failed': canRetry(job) }">{{ statusLabels[job.status] }}</span> · {{ historyDate(job.createdAt) }} · {{ job.cost }} 积分</small>
                <p v-if="historyText(job)">{{ historyText(job).slice(0, 90) }}</p>
                <p v-else-if="job.status === 'failed'" class="history-failed">{{ job.error || "生成失败" }}</p>
              </div>
              <div class="tool-history-actions">
                <button v-if="job.status === 'succeeded' && !isVoiceClone" class="ghost-button small" :disabled="locked" @click="reuseHistory(job)">
                  <AppIcon name="refresh" :size="14" /> 复用
                </button>
                <RouterLink class="ghost-button small" :to="{ path: '/jobs', query: { job: job.id } }">
                  {{ canRetry(job) && !isVoiceClone ? "详情与重试" : "详情" }}
                </RouterLink>
                <button v-if="historyImages(job)[0]" class="ghost-button small" :disabled="Boolean(downloading)" @click="download(historyImages(job)[0], 0)">
                  <AppIcon name="download" :size="14" /> 下载
                </button>
                <button
                  v-if="job.status === 'succeeded' || canRetry(job)" class="ghost-button small danger"
                  :disabled="locked" aria-label="删除历史记录" title="删除历史记录" @click="removeHistory(job)"
                >
                  <AppIcon :name="deletionID === job.id ? 'refresh' : 'trash'" :class="{ spin: deletionID === job.id }" :size="16" />
                </button>
              </div>
            </article>
          </div>
          <div v-else-if="!historyLoading && !historyError && !submissionUnconfirmed" class="tool-history-empty">
            {{ isVoiceClone ? "暂无语音克隆记录。" : "暂无历史记录。生成后可在这里复用输入或查看任务。" }}
          </div>
        </section>
        <div class="result-panel-foot">
          <span v-if="!isVoiceClone">{{ isChat ? "对话会经过内容安全审核" : "生成内容会自动记录到任务中心" }}</span>
          <RouterLink to="/jobs">查看历史 <AppIcon name="chevron-right" :size="15" /></RouterLink>
        </div>
      </aside>
    </section>

    <AppModal :open="Boolean(imagePreview)" title="查看生成图片" width="1000px" @close="imagePreview = ''">
      <img class="tool-image-preview" v-media-src="imagePreview" alt="生成图片放大预览" />
    </AppModal>
    <AppModal :open="presetOpen" title="保存提示词预设" :closable="!savingPreset" width="520px" @close="presetOpen = false">
      <p v-if="presetError" class="tool-feedback error" role="alert">{{ presetError }}</p>
      <label class="field"><span>预设名称</span><input v-model="presetName" maxlength="24" /></label>
      <label class="setting-check preset-shared-toggle">
        <input v-model="presetShared" type="checkbox" />
        <span><strong>适用于所有工具</strong><small>开启后，这条预设会出现在所有 AI 工具的预设条中。</small></span>
      </label>
      <div class="preset-preview">{{ prompt.slice(0, 160) || "请先在工具表单中填写提示词。" }}</div>
      <template #footer>
        <button class="secondary-button" :disabled="savingPreset" @click="presetOpen = false">取消</button>
        <button class="primary-button" :disabled="savingPreset || !prompt.trim()" @click="savePreset">{{ savingPreset ? "保存中…" : "保存预设" }}</button>
      </template>
    </AppModal>
  </div>
</template>

<style scoped src="./tools/workspace.css"></style>
