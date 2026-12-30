import { onBeforeUnmount, reactive, watch } from "vue";
import { ApiError, createRequestKey, formatApiError } from "@starpage/api-client";
import { useSiteApi, useSiteAuth } from "./useSiteApi";
import type { PublicationCard, PublicationDetail } from "~/types";

export function usePublicationActions() {
  const api = useSiteApi();
  const auth = useSiteAuth();
  const route = useRoute();
  const busy = reactive(new Set<string>());
  const needsCheck = reactive(new Set<string>());
  const errors = reactive<Record<string, string>>({});
  const pending = new Map<string, { active: boolean; key: string }>();
  let version = 0;

  watch(() => auth.user.value?.id, (_, previous) => {
    if (!previous) return;
    version++;
    pending.clear();
    busy.clear();
    needsCheck.clear();
    for (const id of Object.keys(errors)) delete errors[id];
  }, { flush: "sync" });

  async function toggle(work: PublicationCard, kind: "like" | "favorite") {
    if (busy.has(work.id) || needsCheck.has(work.id)) return;
    const current = version;
    const action = `${kind}:${work.id}`;
    busy.add(work.id);
    errors[work.id] = "";
    try {
      await auth.load();
      if (current !== version) return;
      if (auth.loadError.value) {
        errors[work.id] = "登录状态读取失败，请重试登录状态后操作。";
        return;
      }
      if (!auth.user.value) {
        await navigateTo({ path: "/login", query: { redirect: route.fullPath } });
        return;
      }
      const previous = pending.get(action);
      const active = kind === "like" ? !work.liked : !work.favorited;
      const key = previous?.active === active ? previous.key : createRequestKey();
      pending.set(action, { active, key });
      const result = await api.post<{ active: boolean; count: number }>(`/api/v1/community/publications/${encodeURIComponent(work.id)}/${kind}`, undefined, {
        headers: { "Idempotency-Key": key },
      });
      if (current !== version) return;
      if (typeof result?.active !== "boolean" || !Number.isSafeInteger(result.count) || result.count < 0) {
        throw new Error("互动结果不完整");
      }
      pending.delete(action);
      if (kind === "like") {
        work.liked = result.active;
        work.likeCount = result.count;
      } else {
        work.favorited = result.active;
        work.favoriteCount = result.count;
      }
    } catch (failure) {
      if (current !== version) return;
      const uncertain = !(failure instanceof ApiError) || failure.commitUnconfirmed || failure.status === 408 || failure.status >= 500;
      if (uncertain) needsCheck.add(work.id);
      else pending.delete(action);
      errors[work.id] = uncertain ? "操作结果暂未确认，请先查询状态，避免重复切换。" : formatApiError(failure);
    } finally {
      if (current === version) busy.delete(work.id);
    }
  }

  async function inspect(work: PublicationCard) {
    if (busy.has(work.id)) return;
    const current = version;
    busy.add(work.id);
    try {
      const detail = await api.get<PublicationDetail>(`/api/public/v1/community/publications/${encodeURIComponent(work.id)}`);
      if (current !== version) return;
      if (detail?.publication?.id !== work.id || typeof detail.liked !== "boolean" || typeof detail.favorited !== "boolean") {
        throw new Error("作品互动状态不完整，请重试");
      }
      work.liked = detail.liked;
      work.favorited = detail.favorited;
      work.likeCount = detail.publication.likeCount;
      work.favoriteCount = detail.publication.favoriteCount;
      // 只有对应操作的目标状态已经生效时，才结束该次请求。
      for (const kind of ["like", "favorite"] as const) {
        const action = `${kind}:${work.id}`;
        const active = kind === "like" ? detail.liked : detail.favorited;
        if (pending.get(action)?.active === active) pending.delete(action);
      }
      needsCheck.delete(work.id);
      errors[work.id] = "";
    } catch (failure) {
      if (current === version) errors[work.id] = `查询失败：${formatApiError(failure)}`;
    } finally {
      if (current === version) busy.delete(work.id);
    }
  }

  onBeforeUnmount(() => { version++; });
  return { busy, needsCheck, errors, toggle, inspect };
}
