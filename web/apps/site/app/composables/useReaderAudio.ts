import { computed, onBeforeUnmount, ref, watch } from "vue";
import { publicLink } from "~/utils/public-navigation";
import { useSiteApi } from "./useSiteApi";
import type { BookPage } from "~/types";

export function useReaderAudio(options: { page: () => BookPage | undefined; next: () => boolean }) {
  const api = useSiteApi();
  const status = ref<"idle" | "loading" | "playing" | "paused">("idle");
  const continuous = ref(false);
  const error = ref("");
  const source = ref("");
  const canRead = computed(() => !!options.page()?.audioUrl || !!options.page()?.narration.trim());
  let audio: HTMLAudioElement | null = null;
  let utterance: SpeechSynthesisUtterance | null = null;
  let timer: number | undefined;
  let version = 0;
  let disposed = false;
  let mediaRead: AbortController | undefined;
  let releaseMedia: (() => void) | undefined;
  const stopMediaObservation = api.client.observeMedia(() => stop());
  function stop(stopContinuous = true) {
    version++;
    mediaRead?.abort(); mediaRead = undefined; releaseMedia?.(); releaseMedia = undefined;
    if (timer !== undefined) window.clearTimeout(timer);
    timer = undefined;
    if (audio) { audio.onended = null; audio.onerror = null; audio.pause(); audio.removeAttribute("src"); audio.load(); audio = null; }
    if (utterance) { utterance.onend = null; utterance.onerror = null; window.speechSynthesis?.cancel(); utterance = null; }
    status.value = "idle";
    if (stopContinuous) continuous.value = false;
  }
  function finished(current: number) {
    if (disposed || current !== version) return;
    status.value = "idle";
    if (continuous.value) timer = window.setTimeout(() => { if (disposed || current !== version) return; if (!options.next()) { continuous.value = false; stop(); } }, 500);
  }
  function failed(current: number, message: string) {
    if (disposed || current !== version) return;
    stop(); error.value = message;
  }
  async function play(device = false) {
    if (disposed || !options.page()) return;
    stop(false); error.value = "";
    const current = version;
    const page = options.page()!;
    if (page.audioUrl && !device) {
      const url = publicLink(page.audioUrl);
      if (!url) { failed(current, "这一页的音频地址无效，可尝试设备朗读。"); return; }
      source.value = "作品配音"; status.value = "loading";
      try {
        mediaRead = new AbortController();
        const media = await api.client.mediaSource(url, mediaRead.signal);
        if (current !== version || disposed) { media.release(); return; }
        releaseMedia = media.release;
        audio = new Audio(media.url);
        audio.onended = () => finished(current);
        audio.onerror = () => failed(current, "作品配音播放失败，请重试，或使用设备朗读。");
        await audio.play(); if (current === version && !disposed) status.value = "playing";
      }
      catch { failed(current, "浏览器未能播放配音，请重试播放，或使用设备朗读。"); }
      return;
    }
    if (page.narration.trim()) {
      if (!("speechSynthesis" in window) || typeof SpeechSynthesisUtterance === "undefined") { failed(current, "当前浏览器不支持设备朗读，请阅读页面文字。"); return; }
      source.value = "设备朗读";
      utterance = new SpeechSynthesisUtterance(page.narration);
      utterance.lang = /[\u3400-\u9fff]/.test(page.narration) ? "zh-CN" : "en-US";
      utterance.rate = 0.92;
      utterance.onend = () => finished(current);
      utterance.onerror = () => failed(current, "设备朗读中断，请重试播放。");
      status.value = "playing";
      try { window.speechSynthesis.speak(utterance); } catch { failed(current, "无法启动设备朗读。"); }
    } else if (continuous.value) {
      source.value = "本页无配音，停留 4 秒后翻页"; status.value = "playing";
      timer = window.setTimeout(() => finished(current), 4000);
    } else { source.value = "本页没有可朗读的内容"; }
  }
  async function toggle() {
    if (status.value === "playing") {
      if (audio) { audio.pause(); status.value = "paused"; }
      else if (utterance) { window.speechSynthesis.pause(); status.value = "paused"; }
      else stop();
    } else if (status.value === "paused") {
      const current = version;
      try { if (audio) await audio.play(); else window.speechSynthesis.resume(); if (current === version && !disposed) status.value = "playing"; }
      catch { failed(current, "继续播放失败，请重新播放。"); }
    } else if (status.value !== "loading") await play();
  }
  function setContinuous(value: boolean) { continuous.value = value; if (value) void play(); else stop(); }
  watch(() => options.page()?.id, () => { stop(false); error.value = ""; source.value = ""; if (continuous.value) timer = window.setTimeout(() => { void play(); }, 150); });
  onBeforeUnmount(() => { disposed = true; stop(); stopMediaObservation(); });
  return { status, continuous, error, source, canRead, play, toggle, setContinuous, stop };
}
