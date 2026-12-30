import { api } from "../../lib/api";
import type { VideoExportTicket, VideoProject } from "../../types";

const cancelled = () => new Error("本次导出已停止，编辑内容仍保留。");

async function loadImage(url: string, signal: AbortSignal, releases: Set<() => void>) {
  const media = await api.mediaSource(url, signal);
  if (signal.aborted) {
    media.release();
    throw cancelled();
  }
  releases.add(media.release);
  return new Promise<HTMLImageElement>((resolve, reject) => {
    const image = new Image();
    const timeout = window.setTimeout(() => finish(new Error("镜头图片加载超时，请检查网络后重试")), 20000);
    const stop = () => finish(cancelled());
    function finish(error?: Error) {
      window.clearTimeout(timeout);
      signal.removeEventListener("abort", stop);
      image.onload = null;
      image.onerror = null;
      if (error) reject(error);
      else resolve(image);
    }
    signal.addEventListener("abort", stop, { once: true });
    image.crossOrigin = "anonymous";
    image.onload = () => finish();
    image.onerror = () => finish(new Error("镜头图片加载失败，请检查网络后重试"));
    image.src = media.url;
  });
}

function recordingFormats() {
  if (typeof MediaRecorder === "undefined") return [];
  const formats = [
    "video/mp4;codecs=avc1.42E01E",
    "video/webm;codecs=vp8",
    "video/webm;codecs=vp9",
  ].filter(type => MediaRecorder.isTypeSupported(type));
  if (formats.length === 0 && MediaRecorder.isTypeSupported("video/webm")) return ["video/webm"];
  return formats;
}

function drawCoverFrame(
  context: CanvasRenderingContext2D,
  image: HTMLImageElement,
  project: VideoProject,
  title: string,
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
  context.fillText(project.coverTitle || title || "星页视频", width / 2, height * 0.73);
  context.fillStyle = "rgba(255,248,234,.75)";
  context.font = `400 ${Math.round(width / 48)}px "Microsoft YaHei", "PingFang SC", sans-serif`;
  context.fillText(project.coverSubtitle || project.summary.slice(0, 34), width / 2, height * 0.8);
  if (watermark) drawWatermark(context, width, height);
}

function drawShotFrame(
  context: CanvasRenderingContext2D,
  image: HTMLImageElement,
  project: VideoProject,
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
  drawCaption(context, project, shot.subtitle || shot.narration, width, height);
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

function drawCaption(context: CanvasRenderingContext2D, project: VideoProject, text: string, width: number, height: number) {
  if (!text.trim()) return;
  let fontSize = Math.max(18, Math.round(((project.subtitleFontSize || 42) / 42) * Math.max(30, width / 34)));
  const maxWidth = width * 0.78;
  const lines: string[] = [];
  for (; fontSize >= 18; fontSize -= 2) {
    context.font = `600 ${fontSize}px "Microsoft YaHei", "PingFang SC", sans-serif`;
    lines.length = 0;
    for (const paragraph of text.trim().split("\n")) {
      let line = "";
      for (const character of paragraph) {
        if (line && context.measureText(line + character).width > maxWidth) {
          lines.push(line);
          line = "";
        }
        line += character;
      }
      lines.push(line);
    }
    if (lines.length * fontSize * 1.42 < height * 0.4) break;
  }
  if (fontSize < 18) throw new Error("字幕过长，请拆分文字后再导出。");
  context.textAlign = "center";
  context.textBaseline = "middle";
  const lineHeight = fontSize * 1.42;
  const blockHeight = lines.length * lineHeight + fontSize;
  let y = height * 0.86 - blockHeight / 2;
  if (project.subtitlePosition === "top") y = height * 0.12 + blockHeight / 2;
  if (project.subtitlePosition === "middle") y = height * 0.5;
  const maxLineWidth = Math.max(...lines.map((line) => context.measureText(line).width), 0);
  const storybook = project.subtitleStyle === "storybook";
  context.fillStyle = storybook ? "rgba(255,249,231,.92)" : "rgba(18,14,34,.72)";
  const padX = fontSize * 0.7;
  const boxX = (width - maxLineWidth) / 2 - padX;
  const boxY = y - blockHeight / 2 + fontSize * 0.2;
  context.beginPath();
  context.roundRect(boxX, boxY, maxLineWidth + padX * 2, blockHeight - fontSize * 0.2, fontSize * 0.45);
  context.fill();
  context.fillStyle = storybook ? "#382544" : project.subtitleStyle === "minimal" ? "#FFFFFF" : "#FFF9EE";
  const firstY = y - (lines.length - 1) * lineHeight / 2;
  lines.forEach((line, index) => context.fillText(line, width / 2, firstY + index * lineHeight));
}

function drawWatermark(context: CanvasRenderingContext2D, width: number, height: number) {
  context.textAlign = "left";
  context.textBaseline = "alphabetic";
  context.font = `500 ${Math.max(18, Math.round(width / 78))}px "Microsoft YaHei", sans-serif`;
  context.fillStyle = "rgba(255,255,255,.62)";
  context.fillText("星页 · AIGC 视频", 28, height - 28);
}

function nextRecordingFrame(signal: AbortSignal) {
  return new Promise<void>((resolve, reject) => {
    const frame = requestAnimationFrame(() => {
      signal.removeEventListener("abort", stop);
      resolve();
    });
    function stop() {
      cancelAnimationFrame(frame);
      reject(cancelled());
    }
    signal.addEventListener("abort", stop, { once: true });
  });
}

const recordingFailed = () => new Error("浏览器录制失败，请检查内存与编码支持后重试。");

function finishRecording(recorder: MediaRecorder, signal: AbortSignal) {
  return new Promise<void>((resolve, reject) => {
    // stop() 返回后还要等待最后一个数据块。中途停止或编码器失去响应时也要释放轨道。
    const timeout = window.setTimeout(() => finish(new Error("浏览器生成文件超时，请重新录制。")), 20000);
    const stop = () => finish(cancelled());
    function finish(error?: Error) {
      window.clearTimeout(timeout);
      signal.removeEventListener("abort", stop);
      recorder.onstop = null;
      recorder.onerror = null;
      if (error) reject(error);
      else resolve();
    }
    signal.addEventListener("abort", stop, { once: true });
    recorder.onstop = () => finish();
    recorder.onerror = () => finish(recordingFailed());
    try {
      recorder.stop();
    } catch {
      finish(recordingFailed());
    }
  });
}

type Timeline = {
  ticket: VideoExportTicket;
  title: string;
  scenes: {
    image: HTMLImageElement;
    duration: number;
    shot: VideoExportTicket["shots"][number] | null;
  }[];
  total: number;
};

async function encodeTimeline(
  timeline: Timeline,
  mimeType: string,
  signal: AbortSignal,
  onProgress: (value: number) => void,
) {
  const { title, scenes, total } = timeline;
  const { project, width, height, watermark } = timeline.ticket;
  let stream: MediaStream | undefined;
  let recorder: MediaRecorder | undefined;
  try {
    const canvas = document.createElement("canvas");
    canvas.width = width;
    canvas.height = height;
    const context = canvas.getContext("2d");
    if (!context) throw new Error("浏览器无法创建视频画布");
    stream = canvas.captureStream(30);
    const videoTrack = stream.getTracks()[0] as CanvasCaptureMediaStreamTrack;
    recorder = new MediaRecorder(stream, { mimeType, videoBitsPerSecond: 4_000_000 });
    const chunks: BlobPart[] = [];
    recorder.ondataavailable = event => {
      if (event.data.size > 0) chunks.push(event.data);
    };
    let failure: Error | undefined;
    recorder.onerror = () => { failure = recordingFailed(); };
    recorder.start(300);
    let elapsedTotal = 0;
    for (const scene of scenes) {
      const startedAt = performance.now();
      let elapsed = 0;
      while (elapsed < scene.duration * 1000) {
        if (signal.aborted) throw cancelled();
        if (failure) throw failure;
        context.clearRect(0, 0, width, height);
        if (scene.shot) {
          drawShotFrame(context, scene.image, project, scene.shot, elapsed, scene.duration, width, height, watermark);
        } else {
          drawCoverFrame(context, scene.image, project, title, elapsed, width, height, watermark);
        }
        if (elapsed === 0) videoTrack?.requestFrame?.();
        onProgress(Math.floor((elapsedTotal + elapsed) / (total * 10)));
        await nextRecordingFrame(signal);
        elapsed = performance.now() - startedAt;
      }
      elapsedTotal += scene.duration * 1000;
    }
    if (signal.aborted) throw cancelled();
    if (failure) throw failure;
    onProgress(100);
    await finishRecording(recorder, signal);
    if (signal.aborted) throw cancelled();
    return new Blob(chunks, { type: mimeType.split(";")[0] });
  } finally {
    if (recorder && recorder.state !== "inactive") {
      try {
        recorder.stop();
      } catch {
        // 编码器异常时保留原错误，继续释放媒体轨道和临时地址。
      }
    }
    stream?.getTracks().forEach(track => track.stop());
  }
}

export async function recordVideo(
  ticket: VideoExportTicket,
  title: string,
  controller: AbortController,
  onProgress: (value: number, retrying: boolean) => void,
) {
  const { signal } = controller;
  const { project, shots } = ticket;
  const releases = new Set<() => void>();
  try {
    const [primary, fallback] = recordingFormats();
    if (!primary) throw new Error("浏览器不支持所需的视频编码，请换用最新 Chrome 或 Edge。");
    const images = await Promise.all(shots.map(shot => loadImage(shot.imageUrl, signal, releases)));
    const cover = project.coverUrl ? await loadImage(project.coverUrl, signal, releases) : null;
    if (signal.aborted) throw cancelled();
    const scenes = [
      ...(cover ? [{ image: cover, duration: 2.4, shot: null }] : []),
      ...shots.map((shot, index) => ({ shot, image: images[index], duration: Math.max(1, shot.duration) })),
    ];
    const total = scenes.reduce((sum, scene) => sum + scene.duration, 0);
    const timeline = { ticket, title, scenes, total };
    let blob = await encodeTimeline(timeline, primary, signal, value => onProgress(value, false));
    if (!blob.size && fallback && !signal.aborted) {
      // 部分浏览器声称支持编码却返回空文件。复用原画面和票据，只重试一次。
      if (Date.parse(ticket.expiresAt) <= Date.now() + (total + 60) * 1000) {
        throw new Error("浏览器未生成文件，票据剩余时间不足以重录，请重新导出。");
      }
      blob = await encodeTimeline(timeline, fallback, signal, value => onProgress(value, true));
    }
    if (signal.aborted) throw cancelled();
    if (!blob.size) throw new Error("浏览器没有生成有效的视频文件，请重新导出。");
    return blob;
  } finally {
    controller.abort();
    for (const release of releases) release();
  }
}

export function downloadRecording(blob: Blob, title: string) {
  const extension = blob.type.includes("mp4") ? "mp4" : "webm";
  const url = URL.createObjectURL(blob);
  const anchor = document.createElement("a");
  try {
    anchor.href = url;
    anchor.download = `${safeFilename(title || "星页视频")}.${extension}`;
    document.body.appendChild(anchor);
    anchor.click();
  } finally {
    anchor.remove();
    window.setTimeout(() => URL.revokeObjectURL(url), 4000);
  }
  return extension.toUpperCase();
}

function safeFilename(value: string) {
  return value.replace(/[\\/:*?"<>|]/g, "-").slice(0, 60) || "starpage-video";
}
