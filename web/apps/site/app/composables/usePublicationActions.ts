import { onBeforeUnmount, reactive } from "vue";
import { ApiError, formatApiError } from "@starpage/api-client";
import { useSiteApi, useSiteAuth } from "./useSiteApi";
import type { PublicationCard, PublicationDetail } from "~/types";

export function usePublicationActions() {
  const api = useSiteApi();
  const auth = useSiteAuth();
  const route = useRoute();
  const busy = reactive(new Set<string>());
  const needsCheck = reactive(new Set<string>());
  const errors = reactive<Record<string, string>>({});
  let disposed = false;
  async function toggle(work: PublicationCard, kind: "like" | "favorite") {
    if (busy.has(work.id) || needsCheck.has(work.id)) return;
    busy.add(work.id); errors[work.id] = "";
    try {
      await auth.load();
      if (disposed) return;
      if (auth.loadError.value) { errors[work.id] = "登录状态读取失败，请重试登录状态后操作。"; return; }
      if (!auth.user.value) { await navigateTo({ path: "/login", query: { redirect: route.fullPath } }); return; }
      const userID = auth.user.value.id;
      const result = await api.post<{ active: boolean; count: number }>(`/api/v1/community/publications/${encodeURIComponent(work.id)}/${kind}`);
      if (disposed || auth.user.value?.id !== userID) return;
      if (kind === "like") { work.liked = result.active; work.likeCount = result.count; }
      else { work.favorited = result.active; work.favoriteCount = result.count; }
    } catch (failure) {
      if (disposed) return;
      const uncertain = !(failure instanceof ApiError) || failure.commitUnconfirmed || failure.status >= 500;
      if (uncertain) needsCheck.add(work.id);
      errors[work.id] = uncertain ? "操作结果暂未确认，请先查询状态，避免重复切换。" : formatApiError(failure);
    } finally { busy.delete(work.id); }
  }
  async function inspect(work: PublicationCard) {
    if (busy.has(work.id)) return;
    busy.add(work.id);
    const userID = auth.user.value?.id;
    try {
      const detail = await api.get<PublicationDetail>(`/api/public/v1/community/publications/${encodeURIComponent(work.id)}`);
      if (disposed || auth.user.value?.id !== userID) return;
      Object.assign(work, { liked: detail.liked, favorited: detail.favorited, likeCount: detail.publication.likeCount, favoriteCount: detail.publication.favoriteCount });
      needsCheck.delete(work.id); errors[work.id] = "";
    } catch (failure) { if (!disposed) errors[work.id] = `查询失败：${formatApiError(failure)}`; }
    finally { busy.delete(work.id); }
  }
  onBeforeUnmount(() => { disposed = true; });
  return { busy, needsCheck, errors, toggle, inspect };
}
