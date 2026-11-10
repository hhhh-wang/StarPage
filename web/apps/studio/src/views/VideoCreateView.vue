<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, reactive, ref, watch } from "vue";
import { useRoute, useRouter } from "vue-router";
import { formatApiError } from "@starpage/api-client";

import AppIcon from "../components/AppIcon.vue";
import { api } from "../lib/api";
import { watchJob, type JobWatcher } from "../lib/jobs";
import { useSessionStore } from "../stores/session";
import { useToastStore } from "../stores/toast";
import type {
  Job,
  JobEstimate,
  Music,
  Style,
  VideoExportTicket,
  VideoProject,
  VideoShot,
  Voice,
  WorkDetail,
} from "../types";

type AgreementItem = { version: string; title: string; summary: string; effectiveAt: string };

const route = useRoute();
const router = useRouter();
const session = useSessionStore();
const toast = useToastStore();

const loading = ref(true);
const creating = ref(false);
const saving = ref(false);
const dirty = ref(false);
const autoSaveReady = ref(false);
const videoEstimate = ref<JobEstimate | null>(null);
const generating = ref(false);
const generateStage = ref("");
const activeJob = ref<Job | null>(null);
const detail = ref<WorkDetail | null>(null);
const project = ref<VideoProject | null>(null);
const step = ref(1);
const workTitle = ref("");
const shots = ref<VideoShot[]>([]);
const voices = ref<Voice[]>([]);
const music = ref<Music[]>([]);
const styles = ref<Style[]>([]);
const agreements = ref<AgreementItem[]>([]);
const uploadingCover = ref(false);
const playerIndex = ref(0);
const playing = ref(false);
const narrationEnabled = ref(true);
const playerShell = ref<HTMLElement | null>(null);
const exporting = ref(false);
const exportProgress = ref(0);
const exportStatus = ref("");
let activeWatcher: JobWatcher | null = null;
let playbackToken = 0;
let playbackTimer: number | undefined;
let autosaveTimer: number | undefined;
let estimateTimer: number | undefined;
let applyingProject = false;

const form = reactive({
  theme: "",
  genre: "成长故事",
  script: "",
  summary: "",
  moral: "",
  style: "柔光手绘",
  ratio: "16:9",
  voice: "star-gentle",
  musicId: "",
  musicTitle: "",
  subtitleStyle: "candy",
  subtitleFontSize: 42,
  subtitlePosition: "bottom",
  coverTitle: "",
  coverSubtitle: "",
  coverUrl: "",
});
const startForm = reactive({
  title: "",
  theme: "",
  genre: "成长故事",
  style: "柔光手绘",
  ratio: "16:9",
  agreementAccepted: false,
});

const workId = computed(() => String(route.params.id || ""));
const work = computed(() => detail.value?.work);
const readyShots = computed(() => shots.value.filter((shot) => shot.imageUrl));
const totalDuration = computed(() => shots.value.reduce((total, shot) => total + (Number(shot.duration) || 0), 0));
const currentShot = computed(() => shots.value[playerIndex.value] || shots.value[0] || null);
const canGenerateScript = computed(() => Boolean(form.theme.trim()) && !generating.value);
const canGenerateStoryboard = computed(() => Boolean(form.script.trim()) && !generating.value);
const agreementVersion = computed(() => agreements.value[0]?.version || "2026-01");
const stepDefs = [
  { index: 1, label: "故事", hint: "文案与旁白", icon: "type" },
  { index: 2, label: "镜头", hint: "画面与时长", icon: "video" },
  { index: 3, label: "封面字幕", hint: "风格与音乐", icon: "image" },
  { index: 4, label: "预览", hint: "播放与导出", icon: "play" },
];
const themes = [
  "一颗会发光的种子，乘着风寻找属于自己的屋顶花园",
  "小狐狸在只在雨天营业的商店里，收集人们遗落的愿望",
  "如果影子可以放假一天，它会去哪里？",
  "外婆的旧收音机里，藏着一段来自海边的夏天",
  "最后一颗星星落进学校操场，孩子们决定送它回家",
];
const ratios = [
  { value: "16:9", label: "横屏", hint: "1920 × 1080" },
  { value: "9:16", label: "竖屏", hint: "1080 × 1920" },
  { value: "1:1", label: "方形", hint: "1080 × 1080" },
];
const transitions = [
  { value: "fade", label: "淡入淡出" },
  { value: "slide", label: "横向滑动" },
  { value: "zoom", label: "轻微推镜" },
  { value: "none", label: "硬切" },
];
const subtitleStyles = [
  { value: "candy", label: "糖果描边" },
  { value: "minimal", label: "极简留白" },
  { value: "storybook", label: "手账贴纸" },
];

async function loadCatalogs() {
  const [styleData, voiceData, musicData, agreementData] = await Promise.all([
    api.get<Style[]>("/api/v1/catalog/styles"),
    api.get<Voice[]>("/api/v1/catalog/voices"),
    api.get<Music[]>("/api/v1/catalog/music"),
    api.get<AgreementItem[]>("/api/v1/me/agreements"),
  ]);
  styles.value = styleData;
  voices.value = voiceData;
  music.value = musicData;
  agreements.value = agreementData;
}

function applyProject(value: VideoProject) {
  applyingProject = true;
  project.value = value;
  step.value = Math.min(4, Math.max(1, value.step || 1));
  shots.value = (value.shots || []).map((shot) => ({ ...shot }));
  Object.assign(form, {
    theme: value.theme || "",
    genre: value.genre || "成长故事",
    script: value.script || "",
    summary: value.summary || "",
    moral: value.moral || "",
    style: value.style || "柔光手绘",
    ratio: value.ratio || "16:9",
    voice: value.voice || "star-gentle",
    musicId: value.musicId || "",
    musicTitle: value.musicTitle || "",
    subtitleStyle: value.subtitleStyle || "candy",
    subtitleFontSize: value.subtitleFontSize || 42,
    subtitlePosition: value.subtitlePosition || "bottom",
    coverTitle: value.coverTitle || workTitle.value,
    coverSubtitle: value.coverSubtitle || "",
    coverUrl: value.coverUrl || "",
  });
  window.setTimeout(() => {
    applyingProject = false;
  }, 0);
}

async function load() {
  loading.value = true;
  autoSaveReady.value = false;
  dirty.value = false;
  try {
    await loadCatalogs();
    if (!workId.value) return;
    const response = await api.get<WorkDetail>(`/api/v1/works/${workId.value}`);
    if (response.work.type !== "video" || !response.video) {
      toast.info("该作品不是视频项目");
      await router.replace("/works");
      return;
    }
    detail.value = response;
    workTitle.value = response.work.title;
    applyProject(response.video);
    if (!form.musicId && music.value[0]) {
      form.musicId = music.value[0].id;
      form.musicTitle = music.value[0].title;
    }
    playerIndex.value = 0;
    await refreshVideoEstimate();
  } catch (error) {
    toast.error(formatApiError(error));
    await router.replace("/works");
  } finally {
    loading.value = false;
    window.setTimeout(() => {
      autoSaveReady.value = true;
    }, 0);
  }
}

async function startCreate() {
  if (creating.value) return;
  if (!startForm.theme.trim()) {
    toast.info("先写下视频想讲的故事");
    return;
  }
  if (!startForm.agreementAccepted) {
    toast.info("请先阅读并同意视频服务协议");
    return;
  }
  creating.value = true;
  try {
    const response = await api.post<WorkDetail>("/api/v1/videos", {
      title: startForm.title.trim() || "未命名视频",
      theme: startForm.theme.trim(),
      genre: startForm.genre,
      style: startForm.style,
      ratio: startForm.ratio,
      agreementAccepted: true,
      agreementVersion: agreementVersion.value,
    });
    await router.replace(`/create/video/${response.work.id}`);
  } catch (error) {
    toast.error(formatApiError(error));
  } finally {
    creating.value = false;
  }
}

function videoPatch() {
  return {
    step: step.value,
    theme: form.theme,
    genre: form.genre,
    script: form.script,
    summary: form.summary,
    moral: form.moral,
    style: form.style,
    ratio: form.ratio,
    voice: form.voice,
    musicId: form.musicId,
    musicTitle: form.musicTitle,
    subtitleStyle: form.subtitleStyle,
    subtitleFontSize: form.subtitleFontSize,
    subtitlePosition: form.subtitlePosition,
    coverTitle: form.coverTitle,
    coverSubtitle: form.coverSubtitle,
    coverUrl: form.coverUrl,
    shots: shots.value,
  };
}

async function saveVideo(silent = false) {
  if (!workId.value) return;
  if (saving.value) {
    if (silent) {
      if (autosaveTimer) window.clearTimeout(autosaveTimer);
      autosaveTimer = window.setTimeout(() => void autoSaveVideo(), 500);
    }
    return;
  }
  saving.value = true;
  try {
    if (workTitle.value.trim() && workTitle.value.trim() !== work.value?.title) {
      await api.patch(`/api/v1/works/${workId.value}`, { title: workTitle.value.trim() });
      if (detail.value) detail.value.work.title = workTitle.value.trim();
    }
    const updated = await api.patch<VideoProject>(`/api/v1/works/${workId.value}/video`, videoPatch());
    applyProject(updated);
    dirty.value = false;
    if (!silent) toast.success("视频进度已保存");
  } catch (error) {
    if (!silent) toast.error(formatApiError(error));
    throw error;
  } finally {
    saving.value = false;
  }
}

function scheduleVideoAutosave() {
  if (!autoSaveReady.value || loading.value || applyingProject || !workId.value) return;
  dirty.value = true;
  if (autosaveTimer) window.clearTimeout(autosaveTimer);
  autosaveTimer = window.setTimeout(() => void autoSaveVideo(), 1200);
}

async function autoSaveVideo() {
  if (!autoSaveReady.value || saving.value) {
    if (autoSaveReady.value) scheduleVideoAutosave();
    return;
  }
  try {
    await saveVideo(true);
  } catch {
    dirty.value = true;
  }
}

function scheduleVideoEstimate() {
  if (!workId.value) return;
  if (estimateTimer) window.clearTimeout(estimateTimer);
  estimateTimer = window.setTimeout(() => void refreshVideoEstimate(), 400);
}

async function refreshVideoEstimate() {
  if (!workId.value) return;
  try {
    videoEstimate.value = await api.post<JobEstimate>("/api/v1/jobs/estimate", {
      workId: workId.value,
      capability: "video",
      prompt: form.theme,
      parameters: { style: form.style, ratio: form.ratio },
    });
  } catch {
    videoEstimate.value = null;
  }
}

async function goStep(nextStep: number) {
  if (!workId.value) return;
  if (nextStep > step.value) {
    await saveVideo(true);
  }
  step.value = Math.min(4, Math.max(1, nextStep));
  if (step.value === 4) {
    playerIndex.value = 0;
    stopPlayback();
  }
  window.scrollTo({ top: 0, behavior: "smooth" });
}

async function runGeneration(kind: "script" | "storyboard" | "cover", shot?: VideoShot) {
  if (!workId.value || generating.value) return;
  if (videoEstimate.value && !videoEstimate.value.canRun) {
    toast.info(videoEstimate.value.blockedReason || "积分不足，请先补充积分后再生成");
    return;
  }
  generating.value = true;
  generateStage.value =
    kind === "script" ? "正在理解故事主题…" : kind === "storyboard" ? "正在拆分镜头与旁白…" : "正在准备封面画面…";
  try {
    await saveVideo(true);
    let job: Job;
    if (kind === "script") {
      job = await api.post<Job>(`/api/v1/works/${workId.value}/video/script/generate`);
    } else if (kind === "storyboard") {
      job = await api.post<Job>(`/api/v1/works/${workId.value}/video/storyboard/generate`);
    } else if (shot) {
      job = await api.post<Job>(`/api/v1/works/${workId.value}/video/shots/${shot.id}/generate`);
      generateStage.value = `正在为「${shot.title}」生成画面…`;
    } else {
      job = await api.post<Job>(`/api/v1/works/${workId.value}/video/cover/generate`, {
        prompt: `${form.coverTitle || workTitle.value}，${form.theme}，${form.style}，电影感封面`,
      });
    }
    activeJob.value = job;
    activeWatcher?.cancel();
    activeWatcher = watchJob(job.id, (progress) => {
      activeJob.value = progress;
      if (kind === "storyboard" && progress.progress > 45) generateStage.value = "正在为每个镜头生成画面…";
      if (shot && progress.progress > 60) generateStage.value = "正在统一角色与光线…";
    });
    await activeWatcher.promise;
    await load();
    if (kind === "storyboard") step.value = 2;
    toast.success(shot ? "镜头画面已生成" : kind === "script" ? "视频脚本已生成" : kind === "storyboard" ? "分镜与镜头画面已生成" : "封面已生成");
    await session.refreshProfile();
  } catch (error) {
    toast.error(formatApiError(error));
  } finally {
    generating.value = false;
    activeJob.value = null;
    generateStage.value = "";
    activeWatcher = null;
  }
}

function addShot() {
  const index = shots.value.length + 1;
  shots.value.push({
    id: `vsh_local_${Date.now()}`,
    index,
    title: `镜头 ${String(index).padStart(2, "0")}`,
    narration: "",
    visual: "",
    prompt: "",
    imageUrl: "",
    duration: 4,
    transition: "fade",
    transitionDuration: 0.5,
    subtitle: "",
    status: "draft",
  });
  void saveVideo(true);
}

function removeShot(index: number) {
  if (!window.confirm("删除这个镜头？")) return;
  shots.value.splice(index, 1);
  shots.value.forEach((shot, itemIndex) => {
    shot.index = itemIndex + 1;
  });
  void saveVideo(true);
}

function moveShot(index: number, direction: -1 | 1) {
  const target = index + direction;
  if (target < 0 || target >= shots.value.length) return;
  const [shot] = shots.value.splice(index, 1);
  shots.value.splice(target, 0, shot);
  shots.value.forEach((item, itemIndex) => {
    item.index = itemIndex + 1;
  });
  void saveVideo(true);
}

async function uploadCover(event: Event) {
  const file = (event.target as HTMLInputElement).files?.[0];
  if (!file) return;
  uploadingCover.value = true;
  try {
    const asset = await api.upload<{ url: string; name: string }>("/api/v1/media/uploads", file);
    form.coverUrl = asset.url;
    await saveVideo(true);
    toast.success("视频封面已更新");
  } catch (error) {
    toast.error(formatApiError(error));
  } finally {
    uploadingCover.value = false;
    (event.target as HTMLInputElement).value = "";
  }
}

function updateMusic() {
  const selected = music.value.find((item) => item.id === form.musicId);
  form.musicTitle = selected?.title || "";
}

function previewVoice() {
  const text = (form.script || form.summary || form.theme).slice(0, 120);
  if (!text) return;
  speak(text);
}

function speak(text: string) {
  if (!narrationEnabled.value || !text || typeof window.speechSynthesis === "undefined") return;
  window.speechSynthesis.cancel();
  const utterance = new SpeechSynthesisUtterance(text);
  utterance.lang = "zh-CN";
  utterance.rate = 0.94;
  window.speechSynthesis.speak(utterance);
}

function stopPlayback() {
  playbackToken++;
  playing.value = false;
  if (playbackTimer) {
    window.clearTimeout(playbackTimer);
    playbackTimer = undefined;
  }
  window.speechSynthesis?.cancel();
}

async function togglePlayback() {
  if (playing.value) {
    stopPlayback();
    return;
  }
  if (!shots.value.length) return;
  const token = ++playbackToken;
  playing.value = true;
  for (let index = playerIndex.value; index < shots.value.length; index++) {
    if (token !== playbackToken) return;
    playerIndex.value = index;
    const shot = shots.value[index];
    speak(shot.narration);
    const duration = Math.max(1, Number(shot.duration) || 4) * 1000;
    await new Promise<void>((resolve) => {
      playbackTimer = window.setTimeout(resolve, duration);
    });
  }
  if (token === playbackToken) {
    playing.value = false;
    playerIndex.value = 0;
  }
}

function selectShot(index: number) {
  stopPlayback();
  playerIndex.value = index;
}

async function toggleFullscreen() {
  if (!playerShell.value) return;
  if (document.fullscreenElement) {
    await document.exitFullscreen();
  } else {
    await playerShell.value.requestFullscreen?.();
  }
}

function formatDuration(value: number) {
  const seconds = Math.max(0, Math.round(value));
  return `${Math.floor(seconds / 60)}:${String(seconds % 60).padStart(2, "0")}`;
}

function loadImage(url: string) {
  return new Promise<HTMLImageElement>((resolve, reject) => {
    const image = new Image();
    image.crossOrigin = "anonymous";
    image.onload = () => resolve(image);
    image.onerror = () => reject(new Error("镜头图片加载失败，请检查网络后重试"));
    image.src = url;
  });
}

function mediaRecorderMime() {
  if (typeof MediaRecorder === "undefined") return "";
  const candidates = [
    "video/mp4;codecs=avc1.42E01E",
    "video/webm;codecs=vp9",
    "video/webm;codecs=vp8",
    "video/webm",
  ];
  return candidates.find((type) => MediaRecorder.isTypeSupported(type)) || "";
}

function drawCoverFrame(
  context: CanvasRenderingContext2D,
  image: HTMLImageElement,
  elapsed: number,
  width: number,
  height: number,
  watermark: boolean,
) {
  const zoom = 1.02 + Math.min(0.035, elapsed / 5000);
  drawImageCover(context, image, width, height, zoom);
  const gradient = context.createLinearGradient(0, height * 0.38, 0, height);
  gradient.addColorStop(0, "rgba(12,10,30,0)");
  gradient.addColorStop(1, "rgba(12,10,30,.86)");
  context.fillStyle = gradient;
  context.fillRect(0, 0, width, height);
  context.textAlign = "center";
  context.fillStyle = "#FFF8EA";
  context.font = `700 ${Math.round(width / 15)}px "Microsoft YaHei", "PingFang SC", sans-serif`;
  context.fillText(form.coverTitle || workTitle.value || "星页视频", width / 2, height * 0.73);
  context.fillStyle = "rgba(255,248,234,.75)";
  context.font = `400 ${Math.round(width / 48)}px "Microsoft YaHei", "PingFang SC", sans-serif`;
  context.fillText(form.coverSubtitle || form.summary.slice(0, 34), width / 2, height * 0.8);
  if (watermark) drawWatermark(context, width, height);
}

function drawShotFrame(
  context: CanvasRenderingContext2D,
  image: HTMLImageElement,
  shot: VideoExportTicket["shots"][number],
  elapsed: number,
  duration: number,
  width: number,
  height: number,
  watermark: boolean,
) {
  const durationMs = Math.max(duration * 1000, 1);
  const transitionMs = Math.max(120, (shot.transitionDuration || 0.5) * 1000);
  const edgeMs = Math.max(80, transitionMs / 2);
  const progress = Math.min(1, elapsed / durationMs);
  let zoom = 1.02 + progress * 0.055;
  if (shot.transition === "zoom") {
    zoom *= 0.94 + Math.min(1, elapsed / transitionMs) * 0.06;
  }
  const fadeIn = shot.transition === "none" ? 1 : Math.min(1, elapsed / edgeMs);
  const fadeOut = shot.transition === "fade" ? Math.min(1, (durationMs - elapsed) / edgeMs) : 1;
  context.save();
  context.globalAlpha = Math.min(fadeIn, Math.max(0, fadeOut));
  if (shot.transition === "slide") {
    const offset = (1 - Math.min(1, elapsed / transitionMs)) * width * 0.08;
    context.translate(offset, 0);
  }
  drawImageCover(context, image, width, height, zoom);
  context.restore();
  drawCaption(context, shot.subtitle || shot.narration, width, height);
  if (watermark) drawWatermark(context, width, height);
}

function drawImageCover(
  context: CanvasRenderingContext2D,
  image: HTMLImageElement,
  width: number,
  height: number,
  zoom: number,
) {
  const scale = Math.max(width / image.width, height / image.height) * zoom;
  const drawWidth = image.width * scale;
  const drawHeight = image.height * scale;
  context.drawImage(image, (width - drawWidth) / 2, (height - drawHeight) / 2, drawWidth, drawHeight);
}

function drawCaption(context: CanvasRenderingContext2D, text: string, width: number, height: number) {
  const content = text.trim();
  if (!content) return;
  const fontSize = Math.round((form.subtitleFontSize / 42) * Math.max(30, width / 34));
  context.font = `600 ${fontSize}px "Microsoft YaHei", "PingFang SC", sans-serif`;
  context.textAlign = "center";
  context.textBaseline = "middle";
  const maxWidth = width * 0.78;
  const lines: string[] = [];
  let current = "";
  for (const character of content) {
    const next = current + character;
    if (context.measureText(next).width > maxWidth && current) {
      lines.push(current);
      current = character;
      if (lines.length === 2) break;
    } else {
      current = next;
    }
  }
  if (current && lines.length < 2) lines.push(current);
  const lineHeight = fontSize * 1.42;
  const blockHeight = lines.length * lineHeight + fontSize;
  let y = height * 0.84;
  if (form.subtitlePosition === "top") y = height * 0.12 + blockHeight / 2;
  if (form.subtitlePosition === "middle") y = height * 0.5;
  if (form.subtitlePosition === "bottom") y = height * 0.86 - blockHeight / 2;
  const maxLineWidth = Math.max(...lines.map((line) => context.measureText(line).width), 0);
  context.fillStyle = "rgba(18,14,34,.66)";
  const padX = fontSize * 0.7;
  const boxX = (width - maxLineWidth) / 2 - padX;
  const boxY = y - blockHeight / 2 + fontSize * 0.2;
  context.beginPath();
  context.roundRect(boxX, boxY, maxLineWidth + padX * 2, blockHeight - fontSize * 0.2, fontSize * 0.45);
  context.fill();
  context.fillStyle = "#FFF9EE";
  lines.forEach((line, index) => {
    context.fillText(line, width / 2, y + index * lineHeight);
  });
}

function drawWatermark(context: CanvasRenderingContext2D, width: number, height: number) {
  context.textAlign = "left";
  context.textBaseline = "alphabetic";
  context.font = `500 ${Math.max(18, Math.round(width / 78))}px "Microsoft YaHei", sans-serif`;
  context.fillStyle = "rgba(255,255,255,.62)";
  context.fillText("StarPage · AIGC 视频", 28, height - 28);
}

async function exportVideo() {
  if (!workId.value || !readyShots.value.length || exporting.value) return;
  if (typeof MediaRecorder === "undefined") {
    toast.info("当前浏览器不支持浏览器端视频合成，请使用最新版 Chrome、Edge 或 Safari");
    return;
  }
  exporting.value = true;
  exportProgress.value = 0;
  exportStatus.value = "正在检查导出权益…";
  try {
    await saveVideo(true);
    const ticket = await api.post<VideoExportTicket>(`/api/v1/works/${workId.value}/video/export-ticket`);
    exportStatus.value = "正在准备镜头与封面…";
    const shotImages = await Promise.all(ticket.shots.map((shot) => loadImage(shot.imageUrl)));
    const coverImage = form.coverUrl ? await loadImage(form.coverUrl).catch(() => null) : null;
    const canvas = document.createElement("canvas");
    canvas.width = ticket.width;
    canvas.height = ticket.height;
    const context = canvas.getContext("2d");
    if (!context) throw new Error("浏览器无法创建视频画布");
    const mimeType = mediaRecorderMime();
    const stream = canvas.captureStream(30);
    const recorder = new MediaRecorder(stream, {
      ...(mimeType ? { mimeType } : {}),
      videoBitsPerSecond: 4_000_000,
    });
    const chunks: BlobPart[] = [];
    recorder.ondataavailable = (event) => {
      if (event.data.size > 0) chunks.push(event.data);
    };
    const stopped = new Promise<void>((resolve) => {
      recorder.onstop = () => resolve();
    });
    recorder.start(300);
    const scenes = [
      ...(coverImage ? [{ kind: "cover" as const, duration: 2.4 }] : []),
      ...ticket.shots.map((shot, index) => ({ kind: "shot" as const, shot, image: shotImages[index], duration: shot.duration })),
    ];
    const total = scenes.reduce((sum, scene) => sum + scene.duration, 0);
    let elapsedTotal = 0;
    for (const scene of scenes) {
      const duration = Math.max(1, scene.duration);
      const startedAt = performance.now();
      while (performance.now() - startedAt < duration * 1000) {
        const elapsed = performance.now() - startedAt;
        context.clearRect(0, 0, canvas.width, canvas.height);
        if (scene.kind === "cover" && coverImage) {
          drawCoverFrame(context, coverImage, elapsed, canvas.width, canvas.height, ticket.watermark);
        } else if (scene.kind === "shot") {
          drawShotFrame(
            context,
            scene.image,
            scene.shot,
            elapsed,
            duration,
            canvas.width,
            canvas.height,
            ticket.watermark,
          );
        }
        const overall = Math.min(1, (elapsedTotal + elapsed) / (total * 1000));
        exportProgress.value = Math.round(overall * 100);
        exportStatus.value = `正在合成画面 · ${exportProgress.value}%`;
        await new Promise<void>((resolve) => requestAnimationFrame(() => resolve()));
      }
      elapsedTotal += duration * 1000;
    }
    recorder.stop();
    await stopped;
    const blob = new Blob(chunks, { type: mimeType.split(";")[0] || "video/webm" });
    if (!blob.size) throw new Error("浏览器没有生成有效的视频文件");
    const extension = blob.type.includes("mp4") ? "mp4" : "webm";
    const url = URL.createObjectURL(blob);
    const anchor = document.createElement("a");
    anchor.href = url;
    anchor.download = `${safeFilename(workTitle.value || "星页视频")}.${extension}`;
    document.body.appendChild(anchor);
    anchor.click();
    anchor.remove();
    window.setTimeout(() => URL.revokeObjectURL(url), 4000);
    exportProgress.value = 100;
    exportStatus.value = "视频已生成";
    toast.success(`视频已导出为 ${extension.toUpperCase()}`);
  } catch (error) {
    exportStatus.value = "";
    toast.error(formatApiError(error));
  } finally {
    exporting.value = false;
  }
}

function safeFilename(value: string) {
  return value.replace(/[\\/:*?"<>|]/g, "-").slice(0, 60) || "starpage-video";
}

watch(
  () => route.params.id,
  () => void load(),
);
watch([form, shots, workTitle], scheduleVideoAutosave, { deep: true });
watch(() => form.theme, scheduleVideoEstimate);
onMounted(load);
onBeforeUnmount(() => {
  activeWatcher?.cancel();
  stopPlayback();
  if (autosaveTimer) window.clearTimeout(autosaveTimer);
  if (estimateTimer) window.clearTimeout(estimateTimer);
});
</script>

<template>
  <div v-if="!workId" class="video-start-page">
    <section class="video-start-copy">
      <p class="eyebrow">NEW AI VIDEO</p>
      <h2>让一个念头<br /><em>动起来。</em></h2>
      <p>从故事文案到镜头画面，再到字幕和封面。四步完成一支属于你的原创短片。</p>
      <div class="video-start-steps">
        <span><b>01</b> 故事与旁白</span>
        <span><b>02</b> 镜头与画面</span>
        <span><b>03</b> 封面与字幕</span>
        <span><b>04</b> 预览与导出</span>
      </div>
      <div class="video-start-note"><AppIcon name="shield" :size="16" /> 所有公开视频都需要内容审核，并使用 AIGC 标识。</div>
    </section>

    <section class="video-start-form">
      <div class="video-start-form-head"><span>CREATE A VIDEO</span><AppIcon name="video" :size="21" /></div>
      <label class="field">
        <span>视频标题 <small class="field-hint">可以之后再改</small></span>
        <input v-model="startForm.title" maxlength="40" placeholder="给这支视频一个名字" />
      </label>
      <label class="field">
        <span>想讲什么？</span>
        <textarea v-model="startForm.theme" rows="5" placeholder="例如：一颗会发光的种子乘着风穿过城市，最后落在屋顶花园……" />
      </label>
      <div class="example-prompt-row">
        <button v-for="theme in themes.slice(0, 3)" :key="theme" @click="startForm.theme = theme">{{ theme }}</button>
      </div>
      <div class="video-start-grid">
        <label class="field"><span>故事类型</span><select v-model="startForm.genre"><option>成长故事</option><option>神话</option><option>成语故事</option><option>历史故事</option><option>科普故事</option></select></label>
        <label class="field"><span>画面风格</span><select v-model="startForm.style"><option v-for="style in styles.slice(0, 12)" :key="style.id" :value="style.name">{{ style.name }}</option><option v-if="!styles.length">柔光手绘</option></select></label>
      </div>
      <div class="ratio-picker video-ratio-picker">
        <span>视频尺寸</span>
        <div>
          <button v-for="ratio in ratios" :key="ratio.value" :class="{ active: startForm.ratio === ratio.value }" @click="startForm.ratio = ratio.value">
            <i :class="`ratio-${ratio.value.replace(':', '-')}`" /><strong>{{ ratio.label }}</strong><small>{{ ratio.hint }}</small>
          </button>
        </div>
      </div>
      <label class="video-agreement">
        <input v-model="startForm.agreementAccepted" type="checkbox" />
        <span>我已阅读并同意《视频服务协议》《AIGC 内容规范》，并确认不使用他人肖像、声音或受版权保护素材进行未授权创作。</span>
      </label>
      <button class="start-button" :disabled="creating || !startForm.agreementAccepted" @click="startCreate">
        <AppIcon name="sparkles" :size="18" />{{ creating ? "正在创建…" : "开始视频创作" }}
      </button>
      <p class="start-cost">创建免费 · 脚本、分镜与镜头画面按生成任务计费</p>
    </section>
  </div>

  <div v-else-if="loading" class="video-loading">
    <div class="skeleton video-loading-head" /><div class="video-loading-grid"><div class="skeleton" /><div class="skeleton" /></div>
  </div>

  <div v-else-if="work && project" class="video-shell">
    <header class="video-topbar">
      <button class="wizard-back" @click="router.push('/works')"><AppIcon name="chevron-left" :size="18" /> 我的作品</button>
      <input v-model="workTitle" class="video-title-input" maxlength="40" aria-label="视频标题" />
      <span class="video-save-state">{{ saving ? "保存中…" : dirty ? "等待自动保存…" : "进度已保存" }}</span>
      <div class="video-top-actions">
        <span v-if="videoEstimate" class="tool-cost" :class="{ 'estimate-blocked': !videoEstimate.canRun }">{{ videoEstimate.canRun ? `下一阶段约 ${videoEstimate.cost} 积分` : videoEstimate.blockedReason || "积分不足" }}</span>
        <span class="balance-note"><span class="points-gem">✦</span>{{ session.balance }} 积分</span>
        <button class="secondary-button" :disabled="saving" @click="saveVideo(false)"><AppIcon name="save" :size="15" /> 保存</button>
        <button class="primary-button" @click="goStep(4)">预览 <AppIcon name="play" :size="15" /></button>
      </div>
    </header>

    <div class="video-progress">
      <button v-for="item in stepDefs" :key="item.index" :class="{ active: step === item.index, done: step > item.index }" @click="goStep(item.index)">
        <span class="step-node"><AppIcon v-if="step > item.index" name="check" :size="14" /><template v-else>{{ item.index }}</template></span>
        <span><strong>{{ item.label }}</strong><small>{{ item.hint }}</small></span>
        <i v-if="item.index < 4" />
      </button>
    </div>

    <div v-if="activeJob" class="wizard-job-banner video-job-banner">
      <span class="job-orbit"><AppIcon name="sparkles" :size="17" /></span>
      <div><strong>{{ generateStage }}</strong><span>{{ activeJob.stage || "正在排队" }}</span></div>
      <div class="job-progress-track"><i :style="{ width: `${activeJob.progress}%` }" /></div>
      <b>{{ activeJob.progress }}%</b>
    </div>

    <div class="video-body">
      <section v-if="step === 1" class="video-panel video-story-step">
        <div class="video-panel-head">
          <div><p class="eyebrow">STEP 01 · STORY</p><h3>故事与旁白</h3><p>先确定情绪和节奏。AI 会写出一版可直接录制的旁白文案，每一句都能继续修改。</p></div>
          <button class="secondary-button" :disabled="!canGenerateScript" @click="runGeneration('script')"><AppIcon :name="generating ? 'refresh' : 'sparkles'" :size="15" :class="{ spin: generating }" />{{ form.script ? "重新生成文案" : "AI 生成文案" }}</button>
        </div>
        <div class="video-theme-card">
          <textarea v-model="form.theme" rows="3" placeholder="写下主题、角色或你脑海中的一个镜头……" />
          <div><span>{{ form.theme.length }}/1500</span><button @click="runGeneration('script')" :disabled="!canGenerateScript"><AppIcon name="sparkles" :size="15" /> 生成视频文案</button></div>
        </div>
        <div class="example-prompt-row video-example-row"><span>示例主题</span><button v-for="theme in themes.slice(0, 4)" :key="theme" @click="form.theme = theme">{{ theme }}</button></div>
        <div class="video-script-layout">
          <div class="video-script-editor">
            <div class="video-block-head"><div><span class="generated-dot" /><strong>旁白文案</strong><small>{{ form.script.replace(/\s/g, "").length }} 字</small></div><span class="badge draft">{{ form.script ? "可编辑" : "等待生成" }}</span></div>
            <textarea v-model="form.script" rows="18" placeholder="故事文案会出现在这里。换行会作为智能分镜的旁白断点。" />
          </div>
          <aside class="video-story-aside">
            <label class="field compact"><span>故事类型</span><select v-model="form.genre"><option>成长故事</option><option>神话</option><option>成语故事</option><option>历史故事</option><option>科普故事</option></select></label>
            <label class="field compact"><span>画面风格</span><select v-model="form.style"><option v-for="style in styles" :key="style.id" :value="style.name">{{ style.name }}</option><option v-if="!styles.length">柔光手绘</option></select></label>
            <label class="field compact"><span>视频尺寸</span><select v-model="form.ratio"><option v-for="ratio in ratios" :key="ratio.value" :value="ratio.value">{{ ratio.label }} · {{ ratio.hint }}</option></select></label>
            <label class="field compact"><span>故事梗概</span><textarea v-model="form.summary" rows="4" placeholder="一句话说明这支视频" /></label>
            <label class="field compact"><span>想留下的余味</span><textarea v-model="form.moral" rows="3" placeholder="看完以后，希望观众记住什么？" /></label>
            <div class="video-tip-card"><AppIcon name="sparkles" :size="16" /><p>旁白建议每 2-3 句形成一次情绪转折。分镜会自动按空行和句子节奏拆分镜头。</p></div>
          </aside>
        </div>
        <div class="video-foot-actions"><span>下一步：把文案拆成镜头</span><button class="primary-button" @click="goStep(2)">下一步：镜头 <AppIcon name="chevron-right" :size="16" /></button></div>
      </section>

      <section v-else-if="step === 2" class="video-panel video-shots-step">
        <div class="video-panel-head">
          <div><p class="eyebrow">STEP 02 · SHOTS</p><h3>镜头与画面</h3><p>调整顺序、旁白和时长。每个镜头的一张主画面会组成最终视频。</p></div>
          <div class="video-head-buttons"><button class="secondary-button" @click="addShot"><AppIcon name="plus" :size="15" /> 添加镜头</button><button class="primary-button" :disabled="!canGenerateStoryboard" @click="runGeneration('storyboard')"><AppIcon :name="generating ? 'refresh' : 'sparkles'" :size="15" :class="{ spin: generating }" />{{ shots.length ? "重新智能分镜" : "智能生成分镜" }}</button></div>
        </div>
        <div v-if="shots.length" class="video-shot-list">
          <article v-for="(shot, index) in shots" :key="shot.id" class="video-shot-card">
            <div class="video-shot-index"><span>{{ String(index + 1).padStart(2, "0") }}</span><small>{{ formatDuration(shot.duration) }}</small></div>
            <div class="video-shot-cover" :style="{ backgroundImage: shot.imageUrl ? `url(${shot.imageUrl})` : undefined }">
              <span v-if="!shot.imageUrl" class="video-shot-placeholder"><AppIcon name="image" :size="23" /><small>等待画面</small></span>
              <button class="video-shot-generate" :disabled="generating" @click="runGeneration('cover', shot)"><AppIcon name="wand" :size="14" /> {{ shot.imageUrl ? "重绘画面" : "生成画面" }}</button>
            </div>
            <div class="video-shot-content">
              <div class="video-shot-title"><input v-model="shot.title" /><span class="badge draft">{{ shot.status === "ready" ? "画面就绪" : "草稿" }}</span></div>
              <label class="field compact"><span>旁白台词</span><textarea v-model="shot.narration" rows="2" placeholder="这一刻要读出的旁白……" /></label>
              <label class="field compact"><span>画面提示</span><input v-model="shot.visual" placeholder="镜头、构图、光线和角色动作" /></label>
              <div class="video-shot-settings">
                <label class="field compact"><span>时长 <b>{{ shot.duration.toFixed(1) }}s</b></span><input v-model.number="shot.duration" type="range" min="1" max="15" step="0.5" /></label>
                <label class="field compact"><span>转场</span><select v-model="shot.transition"><option v-for="transition in transitions" :key="transition.value" :value="transition.value">{{ transition.label }}</option></select></label>
                <label class="field compact"><span>转场时长 <b>{{ (shot.transitionDuration || 0.5).toFixed(1) }}s</b></span><input v-model.number="shot.transitionDuration" type="range" min="0.2" max="1.5" step="0.1" :disabled="shot.transition === 'none'" /></label>
                <label class="field compact"><span>字幕</span><input v-model="shot.subtitle" placeholder="默认使用旁白" /></label>
              </div>
            </div>
            <div class="video-shot-actions"><button :disabled="index === 0" @click="moveShot(index, -1)"><AppIcon name="chevron-left" :size="15" /></button><button :disabled="index === shots.length - 1" @click="moveShot(index, 1)"><AppIcon name="chevron-right" :size="15" /></button><button class="danger" @click="removeShot(index)"><AppIcon name="trash" :size="15" /></button></div>
          </article>
        </div>
        <div v-else class="empty-state video-empty">
          <span class="empty-orb"><AppIcon name="video" :size="24" /></span>
          <strong>文案还在等待变成镜头</strong>
          <p>回到故事步骤生成文案后，智能分镜会拆分旁白、时长和画面提示。</p>
          <button class="primary-button" @click="goStep(1)">返回故事</button>
        </div>
        <div class="video-foot-actions"><button class="ghost-button" @click="goStep(1)"><AppIcon name="chevron-left" :size="15" /> 返回故事</button><button class="primary-button" @click="goStep(3)">下一步：封面字幕 <AppIcon name="chevron-right" :size="16" /></button></div>
      </section>

      <section v-else-if="step === 3" class="video-panel video-cover-step">
        <div class="video-panel-head">
          <div><p class="eyebrow">STEP 03 · COVER & CAPTIONS</p><h3>封面与字幕</h3><p>统一第一眼的气质，也决定观众如何听见和读懂这支视频。</p></div>
          <button class="secondary-button" :disabled="generating" @click="runGeneration('cover')"><AppIcon name="sparkles" :size="15" /> AI 生成封面</button>
        </div>
        <div class="video-cover-layout">
          <div class="video-cover-preview" :class="`ratio-${form.ratio.replace(':', '-')}`" :style="{ backgroundImage: form.coverUrl ? `url(${form.coverUrl})` : undefined }">
            <div class="video-cover-shade" />
            <div class="video-cover-copy"><span>StarPage Original</span><h4>{{ form.coverTitle || workTitle }}</h4><p>{{ form.coverSubtitle || form.summary || "一支等待被看见的原创短片" }}</p></div>
            <label class="video-cover-upload">{{ uploadingCover ? "上传中…" : "更换封面" }}<input type="file" accept="image/*" :disabled="uploadingCover" @change="uploadCover" /></label>
          </div>
          <div class="video-cover-settings">
            <label class="field"><span>封面主标题</span><input v-model="form.coverTitle" maxlength="24" /></label>
            <label class="field"><span>封面副标题</span><input v-model="form.coverSubtitle" maxlength="44" placeholder="一句话让观众想点开" /></label>
            <div class="video-setting-group">
              <span>字幕样式</span>
              <div class="video-choice-row"><button v-for="style in subtitleStyles" :key="style.value" :class="{ active: form.subtitleStyle === style.value }" @click="form.subtitleStyle = style.value">{{ style.label }}</button></div>
            </div>
            <div class="video-setting-group">
              <span>字幕位置</span>
              <div class="video-choice-row"><button :class="{ active: form.subtitlePosition === 'top' }" @click="form.subtitlePosition = 'top'">上方</button><button :class="{ active: form.subtitlePosition === 'middle' }" @click="form.subtitlePosition = 'middle'">居中</button><button :class="{ active: form.subtitlePosition === 'bottom' }" @click="form.subtitlePosition = 'bottom'">下方</button></div>
            </div>
            <label class="field compact"><span>字幕字号 <b>{{ form.subtitleFontSize }}px</b></span><input v-model.number="form.subtitleFontSize" type="range" min="28" max="64" step="2" /></label>
            <div class="video-setting-grid">
              <label class="field"><span>旁白音色</span><select v-model="form.voice"><option v-for="voice in voices" :key="voice.id" :value="voice.id">{{ voice.name }} · {{ voice.style }}</option></select></label>
              <label class="field"><span>背景音乐</span><select v-model="form.musicId" @change="updateMusic"><option value="">无背景音乐</option><option v-for="track in music" :key="track.id" :value="track.id">{{ track.title }} · {{ track.mood }}</option></select></label>
            </div>
            <div class="video-cover-actions"><button class="secondary-button" @click="previewVoice"><AppIcon name="play" :size="14" /> 试听旁白</button><span>{{ form.musicTitle ? `BGM · ${form.musicTitle}` : "未选择 BGM" }}</span></div>
          </div>
        </div>
        <div class="video-foot-actions"><button class="ghost-button" @click="goStep(2)"><AppIcon name="chevron-left" :size="15" /> 返回镜头</button><button class="primary-button" @click="goStep(4)">下一步：预览 <AppIcon name="chevron-right" :size="16" /></button></div>
      </section>

      <section v-else class="video-panel video-preview-step">
        <div class="video-panel-head">
          <div><p class="eyebrow">STEP 04 · PREVIEW</p><h3>预览与导出</h3><p>按时间轴检查画面、字幕和旁白节奏。浏览器将录制画面为 MP4 或 WebM。</p></div>
          <div class="video-preview-head-actions"><button class="secondary-button" @click="toggleFullscreen"><AppIcon name="maximize" :size="15" /> 全屏</button><button class="primary-button" :disabled="!readyShots.length || exporting" @click="exportVideo"><AppIcon :name="exporting ? 'refresh' : 'download'" :size="15" :class="{ spin: exporting }" />{{ exporting ? `导出中 ${exportProgress}%` : "导出视频" }}</button></div>
        </div>
        <div class="video-preview-layout">
          <div ref="playerShell" class="video-player-shell" :class="`ratio-${form.ratio.replace(':', '-')}`">
            <div class="video-player-stage" :style="{ backgroundImage: currentShot?.imageUrl ? `url(${currentShot.imageUrl})` : undefined }">
              <div class="video-player-vignette" />
              <div v-if="!currentShot" class="video-player-empty"><AppIcon name="video" :size="34" /><span>还没有可播放的镜头</span></div>
              <div v-else class="video-player-caption" :class="[`style-${form.subtitleStyle}`, `pos-${form.subtitlePosition}`]" :style="{ fontSize: `${form.subtitleFontSize}px` }">{{ currentShot.subtitle || currentShot.narration || currentShot.title }}</div>
              <span class="video-player-watermark">StarPage · AIGC</span>
              <button class="video-player-play" :disabled="!shots.length" @click="togglePlayback"><AppIcon :name="playing ? 'pause' : 'play'" :size="24" /></button>
            </div>
            <div class="video-player-controls">
              <button @click="togglePlayback"><AppIcon :name="playing ? 'pause' : 'play'" :size="17" /></button>
              <span>{{ formatDuration(shots.slice(0, playerIndex).reduce((sum, shot) => sum + shot.duration, 0)) }} / {{ formatDuration(totalDuration) }}</span>
              <div class="video-player-timeline">
                <button v-for="(shot, index) in shots" :key="shot.id" :class="{ active: index === playerIndex }" :style="{ flexGrow: Math.max(1, shot.duration) }" :title="shot.title" @click="selectShot(index)"><i /></button>
              </div>
              <label class="video-narration-toggle"><input v-model="narrationEnabled" type="checkbox" /><span>旁白</span></label>
            </div>
          </div>
          <aside class="video-preview-aside">
            <div class="video-preview-summary"><span class="styled-label">PROJECT</span><h4>{{ workTitle }}</h4><p>{{ form.summary || "一支正在生成的原创短片" }}</p><div><span>{{ shots.length }} 个镜头</span><span>{{ formatDuration(totalDuration) }}</span><span>{{ form.ratio }}</span></div></div>
            <div class="video-export-card">
              <div class="video-export-head"><AppIcon name="download" :size="18" /><div><strong>{{ session.plan?.level ? "会员无限导出" : "免费账户每日 1 次" }}</strong><small>MP4 / WebM · 浏览器合成</small></div></div>
              <div v-if="exporting" class="video-export-progress"><div><i :style="{ width: `${exportProgress}%` }" /></div><span>{{ exportStatus }}</span></div>
              <p>免费账户导出会带 StarPage 与 AIGC 标识。旁白可在预览中朗读；正式配音音轨将由渲染 Worker 合成。</p>
              <button class="primary-button" :disabled="exporting || !readyShots.length" @click="exportVideo"><AppIcon name="download" :size="15" /> {{ exporting ? "正在合成…" : "导出视频文件" }}</button>
            </div>
            <div class="video-checklist"><span class="styled-label">发布前检查</span><div><AppIcon :name="form.script ? 'check' : 'minus'" :size="15" /><span>文案与旁白</span></div><div><AppIcon :name="readyShots.length ? 'check' : 'minus'" :size="15" /><span>全部镜头画面</span></div><div><AppIcon :name="form.coverUrl ? 'check' : 'minus'" :size="15" /><span>视频封面</span></div><div><AppIcon :name="form.subtitleStyle ? 'check' : 'minus'" :size="15" /><span>字幕与 BGM 设置</span></div></div>
            <button class="secondary-button video-publish-button" :disabled="!readyShots.length" @click="saveVideo(true).then(() => router.push('/works'))"><AppIcon name="upload" :size="15" /> 保存并前往作品发布</button>
          </aside>
        </div>
      </section>
    </div>
  </div>
</template>
