import { computed, onBeforeUnmount, ref } from "vue";
import { ApiError, formatApiError } from "@starpage/api-client";
import { api, downloadPrivateFile } from "./api";
import { useToastStore } from "../stores/toast";
import type { Asset } from "../types";

export const MEDIA_UPLOAD_ACCEPT = ".jpg,.jpeg,.png,.webp,.gif,.mp3,.wav,.m4a,.pdf,.txt,.md";
export const AUDIO_UPLOAD_ACCEPT = ".mp3,.wav,.m4a,audio/mpeg,audio/wav,audio/mp4";

export function mediaSize(bytes: number): string {
  if (!Number.isFinite(bytes) || bytes < 0) return "未知大小";
  if (bytes < 1024) return `${bytes} B`;
  if (bytes < 1024 ** 2) return `${Math.round(bytes / 1024)} KB`;
  if (bytes < 1024 ** 3) return `${(bytes / 1024 ** 2).toFixed(1)} MB`;
  return `${(bytes / 1024 ** 3).toFixed(2)} GB`;
}

export function mediaStatus(status: string): string {
  return ({ pending: "审核中", ready: "可用", rejected: "未通过", deleted: "已删除" } as Record<string, string>)[status] || "状态未知";
}

export function mediaDate(value: string): string {
  const date = new Date(value);
  return Number.isFinite(date.getTime()) ? new Intl.DateTimeFormat("zh-CN", { month: "short", day: "numeric", hour: "2-digit", minute: "2-digit" }).format(date) : "时间未知";
}

export function mediaAvailable(asset: Asset): boolean { return ["pending", "ready"].includes(asset.status); }

export function uploadProblem(file: File, audioOnly = false): string {
  if (!file.size) return "不能上传空文件。";
  if (file.size > 10 * 1024 * 1024) return "单个文件不能超过 10 MB。";
  const allowed = audioOnly ? /\.(mp3|wav|m4a)$/i : /\.(jpe?g|png|webp|gif|mp3|wav|m4a|pdf|txt|md)$/i;
  if (!allowed.test(file.name)) return audioOnly ? "请选择 MP3、WAV 或 M4A 音频。" : "当前支持 JPG、PNG、WebP、GIF、MP3、WAV、M4A、PDF、TXT 和 Markdown。";
  if (audioOnly && file.type && !file.type.startsWith("audio/")) return "文件类型与音频格式不匹配。";
  return "";
}

// 素材与音频页共享请求状态；列表刷新不能覆盖更晚的上传、删除或收藏结果。
export function useMediaLibrary() {
  const toast = useToastStore();
  const assets = ref<Asset[]>([]);
  const loading = ref(true);
  const loadError = ref("");
  const actionError = ref("");
  const uncertain = ref(false);
  const uploading = ref(false);
  const mutationID = ref("");
  const downloadingID = ref("");
  const busy = computed(() => uploading.value || Boolean(mutationID.value));
  let version = 0;
  let disposed = false;

  async function load() {
    if (disposed || busy.value) return false;
    const current = ++version;
    loading.value = true;
    loadError.value = "";
    try {
      const result = await api.get<Asset[]>("/api/v1/media/assets");
      if (disposed || current !== version) return false;
      assets.value = result.filter((asset) => asset.status !== "deleted");
      if (uncertain.value) actionError.value = "已读取最新素材列表，请核对上次操作的结果后继续。";
      uncertain.value = false;
      return true;
    } catch (error) {
      if (!disposed && current === version) loadError.value = formatApiError(error);
      return false;
    } finally { if (!disposed && current === version) loading.value = false; }
  }

  function beginMutation() { version++; loading.value = false; actionError.value = ""; }
  function recordFailure(error: unknown) {
    actionError.value = formatApiError(error);
    uncertain.value = !(error instanceof ApiError) || error.commitUnconfirmed;
    if (uncertain.value) actionError.value += " 请先刷新素材列表核对结果，避免重复操作。";
  }

  async function upload(file: File, audioOnly = false) {
    if (disposed || busy.value || uncertain.value) return false;
    const problem = uploadProblem(file, audioOnly);
    if (problem) { actionError.value = problem; return false; }
    beginMutation(); uploading.value = true;
    try {
      const result = await api.upload<Asset>("/api/v1/media/uploads", file);
      if (disposed) return false;
      assets.value = [result, ...assets.value.filter((asset) => asset.id !== result.id)];
      toast.success("上传完成，审核通过后可用于公开作品");
      return true;
    } catch (error) { if (!disposed) recordFailure(error); return false; }
    finally { if (!disposed) uploading.value = false; }
  }

  async function remove(asset: Asset) {
    if (disposed || busy.value || uncertain.value) return false;
    if (!window.confirm(`删除「${asset.name}」？仍被作品、历史版本或任务引用的素材不能删除。`)) return false;
    beginMutation(); mutationID.value = asset.id;
    try {
      await api.delete(`/api/v1/media/assets/${encodeURIComponent(asset.id)}`);
      if (disposed) return false;
      assets.value = assets.value.filter((item) => item.id !== asset.id);
      toast.success("素材已删除");
      return true;
    } catch (error) { if (!disposed) recordFailure(error); return false; }
    finally { if (!disposed) mutationID.value = ""; }
  }

  async function favorite(asset: Asset) {
    if (disposed || busy.value || uncertain.value || !mediaAvailable(asset) || !["image", "video"].includes(asset.kind)) return;
    beginMutation(); mutationID.value = asset.id;
    try {
      const result = await api.post<{ active: boolean }>(`/api/v1/media/assets/${encodeURIComponent(asset.id)}/favorite`);
      if (disposed) return;
      const current = assets.value.find((item) => item.id === asset.id);
      if (current) current.favorited = result.active;
      toast.success(result.active ? "已加入收藏" : "已取消收藏");
    } catch (error) { if (!disposed) recordFailure(error); }
    finally { if (!disposed) mutationID.value = ""; }
  }

  async function download(asset: Asset) {
    if (disposed || downloadingID.value || !mediaAvailable(asset)) return;
    downloadingID.value = asset.id; actionError.value = "";
    try { await downloadPrivateFile(asset.url, asset.name); }
    catch (error) { if (!disposed) actionError.value = formatApiError(error); }
    finally { if (!disposed) downloadingID.value = ""; }
  }

  async function copyURL(asset: Asset) {
    if (!mediaAvailable(asset)) return;
    try { await navigator.clipboard.writeText(asset.url); toast.success("素材地址已复制"); }
    catch { actionError.value = "复制失败，可在预览中打开文件后复制地址。"; }
  }

  onBeforeUnmount(() => { disposed = true; version++; });
  return { assets, loading, loadError, actionError, uncertain, uploading, mutationID, downloadingID, busy, load, upload, remove, favorite, download, copyURL };
}
