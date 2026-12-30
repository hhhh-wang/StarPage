import { ref, shallowRef } from "vue";

export const MIN_RECORD_SECONDS = 5;
export const MAX_RECORD_SECONDS = 30;
const sampleRate = 16000;
const tooShort = `录音少于 ${MIN_RECORD_SECONDS} 秒，请重新朗读。`;
const noSound = "没有录到声音，请检查麦克风是否静音，再重新录音。";
const noMicrophone = "未找到可用的麦克风，请连接设备后重试。";
const interrupted = "录音中断，请检查麦克风连接后重试。";

type Phase = "idle" | "requesting" | "recording" | "paused" | "processing" | "ready";

function microphoneError(error: unknown) {
  switch (error instanceof Error ? error.name : "") {
    case "NotAllowedError":
    case "SecurityError":
      return "麦克风权限被拒绝，请在浏览器和系统设置中允许访问后重试。";
    case "NotFoundError":
    case "OverconstrainedError":
      return noMicrophone;
    case "NotReadableError":
    case "AbortError":
      return "麦克风暂不可用，请检查设备连接或关闭占用它的应用后重试。";
    default:
      return "无法启动录音，请检查麦克风或换用支持录音的浏览器。";
  }
}

function encodeWav(decoded: AudioBuffer) {
  const frames = Math.min(decoded.length, MAX_RECORD_SECONDS * sampleRate);
  const channels = Array.from({ length: decoded.numberOfChannels }, (_, index) => decoded.getChannelData(index));
  const bytes = new ArrayBuffer(44 + frames * 2);
  const view = new DataView(bytes);
  function tag(offset: number, text: string) {
    for (let i = 0; i < text.length; i++) view.setUint8(offset + i, text.charCodeAt(i));
  }

  tag(0, "RIFF");
  view.setUint32(4, bytes.byteLength - 8, true);
  tag(8, "WAVE");
  tag(12, "fmt ");
  view.setUint32(16, 16, true);
  view.setUint16(20, 1, true);
  view.setUint16(22, 1, true);
  view.setUint32(24, sampleRate, true);
  view.setUint32(28, sampleRate * 2, true);
  view.setUint16(32, 2, true);
  view.setUint16(34, 16, true);
  tag(36, "data");
  view.setUint32(40, frames * 2, true);

  let peak = 0;
  for (let i = 0; i < frames; i++) {
    let sum = 0;
    for (const channel of channels) sum += channel[i];
    const sample = Math.max(-1, Math.min(1, sum / channels.length));
    peak = Math.max(peak, Math.abs(sample));
    view.setInt16(44 + i * 2, Math.round(sample * (sample < 0 ? 32768 : 32767)), true);
  }
  if (!Number.isFinite(peak) || peak < 0.001) return;
  return new File([bytes], "voice.wav", { type: "audio/wav" });
}

export function useVoiceRecording() {
  const phase = ref<Phase>("idle");
  const elapsed = ref(0);
  const volume = ref(0);
  const error = ref("");
  const clip = shallowRef<{ file: File; url: string }>();
  let version = 0;
  let input: MediaStream | undefined;
  let recorder: MediaRecorder | undefined;
  let context: AudioContext | undefined;
  let startedAt = 0;
  let meterTimer: number | undefined;
  let deadline: number | undefined;

  function releaseInput() {
    window.clearInterval(meterTimer);
    window.clearTimeout(deadline);
    volume.value = 0;
    for (const track of input?.getTracks() ?? []) {
      track.onended = null;
      track.stop();
    }
    input = undefined;
    if (context) void context.close().catch(() => {});
    context = undefined;
  }

  function clear() {
    version++;
    if (recorder) {
      recorder.ondataavailable = recorder.onerror = recorder.onstop = null;
      try {
        if (recorder.state !== "inactive") recorder.stop();
      } catch {
        // 设备断开时录制器可能已失效，仍需关闭所有输入轨道和音频上下文。
      }
      recorder = undefined;
    }
    releaseInput();
    if (clip.value) URL.revokeObjectURL(clip.value.url);
    clip.value = undefined;
    phase.value = "idle";
    elapsed.value = 0;
    error.value = "";
  }

  function fail(message: string) {
    clear();
    error.value = message;
  }

  async function finish(chunks: Blob[], take: number) {
    if (take !== version) return;
    recorder = undefined;
    if (phase.value !== "processing") return fail(interrupted);
    if (!chunks.length) return fail(noSound);
    try {
      const bytes = await new Blob(chunks).arrayBuffer();
      if (take !== version) return;
      // decodeAudioData 会重采样到上下文的采样率，再按实际帧数校验时长。
      const decoded = await new OfflineAudioContext(1, 1, sampleRate).decodeAudioData(bytes);
      if (take !== version) return;
      if (!decoded.length || !decoded.numberOfChannels) return fail(noSound);
      if (decoded.sampleRate !== sampleRate) return fail("浏览器无法转换录音采样率，请换用其他浏览器。");
      if (decoded.length < MIN_RECORD_SECONDS * sampleRate) return fail(tooShort);
      const file = encodeWav(decoded);
      if (!file) return fail(noSound);
      clip.value = { file, url: URL.createObjectURL(file) };
      elapsed.value = Math.min(decoded.duration, MAX_RECORD_SECONDS);
      phase.value = "ready";
      window.clearTimeout(deadline);
    } catch {
      if (take === version) fail("无法处理这段录音，请重新录制或换用其他浏览器。");
    }
  }

  function updateTime() {
    elapsed.value = Math.min(MAX_RECORD_SECONDS, (performance.now() - startedAt) / 1000);
  }

  function startClock() {
    startedAt = performance.now() - elapsed.value * 1000;
    phase.value = "recording";
    deadline = window.setTimeout(stop, (MAX_RECORD_SECONDS - elapsed.value) * 1000);
  }

  function stop() {
    if (!recorder || (phase.value !== "recording" && phase.value !== "paused")) return;
    if (phase.value === "recording") updateTime();
    if (elapsed.value < MIN_RECORD_SECONDS) return fail(tooShort);
    phase.value = "processing";
    try {
      recorder.stop();
    } catch {
      return fail(interrupted);
    }
    // 最后一块数据和 stop 事件异步送达，等待编码期间即可释放麦克风。
    releaseInput();
    deadline = window.setTimeout(() => fail("处理录音超时，请重新录音。"), 15000);
  }

  function togglePause() {
    if (!recorder || !input) return;
    try {
      if (phase.value === "recording") {
        updateTime();
        if (elapsed.value >= MAX_RECORD_SECONDS) return stop();
        recorder.pause();
        for (const track of input.getAudioTracks()) track.enabled = false;
        window.clearTimeout(deadline);
        volume.value = 0;
        phase.value = "paused";
      } else if (phase.value === "paused") {
        for (const track of input.getAudioTracks()) track.enabled = true;
        recorder.resume();
        startClock();
      }
    } catch {
      fail(interrupted);
    }
  }

  async function start() {
    clear();
    if (!window.isSecureContext) return fail("录音需要安全连接，请使用 HTTPS 或本机地址打开工作台。");
    if (!navigator.mediaDevices?.getUserMedia || typeof MediaRecorder === "undefined" ||
        typeof AudioContext === "undefined" || typeof OfflineAudioContext === "undefined") {
      return fail("当前浏览器不支持录音，请换用支持麦克风和音频处理的浏览器。");
    }

    const take = version;
    phase.value = "requesting";
    try {
      const stream = await navigator.mediaDevices.getUserMedia({ audio: { channelCount: 1 } });
      // 浏览器权限弹窗无法主动关闭，离开页面或撤销同意后仍可能收到设备。
      if (take !== version) {
        for (const track of stream.getTracks()) track.stop();
        return;
      }
      input = stream;
      const track = stream.getAudioTracks()[0];
      if (!track || track.readyState === "ended") return fail(noMicrophone);
      const onInterrupt = () => { if (take === version) fail(interrupted); };
      track.onended = onInterrupt;
      context = new AudioContext();
      const meter = context.createAnalyser();
      meter.fftSize = 2048;
      context.createMediaStreamSource(stream).connect(meter);
      if (context.state === "suspended") {
        deadline = window.setTimeout(() => fail("麦克风启动超时，请重试。"), 10000);
        await context.resume();
        if (take !== version) return;
        window.clearTimeout(deadline);
      }

      const chunks: Blob[] = [];
      recorder = new MediaRecorder(stream);
      recorder.ondataavailable = ({ data }) => { if (data.size) chunks.push(data); };
      recorder.onerror = onInterrupt;
      recorder.onstop = () => void finish(chunks, take);
      recorder.start();
      startClock();
      const samples = new Float32Array(meter.fftSize);
      meterTimer = window.setInterval(() => {
        if (phase.value !== "recording") return;
        updateTime();
        meter.getFloatTimeDomainData(samples);
        let energy = 0;
        for (const sample of samples) energy += sample * sample;
        volume.value = Math.min(100, Math.round(Math.sqrt(energy / samples.length) * 500));
      }, 80);
    } catch (cause) {
      if (take === version) fail(microphoneError(cause));
    }
  }

  return { phase, elapsed, volume, error, clip, start, togglePause, stop, clear };
}
