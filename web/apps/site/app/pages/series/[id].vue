<script setup lang="ts">
import { computed } from "vue";
import CollectionContent from "~/components/CollectionContent.vue";
import { useSiteApi } from "~/composables/useSiteApi";
import type { PublicationCard } from "~/types";

type SeriesPage = {
  series: { id: string; title: string; description: string; coverUrl: string; tags: string[] };
  items: PublicationCard[];
  total: number;
};

const route = useRoute();
const api = useSiteApi();
const id = computed(() => String(route.params.id));
const { data, pending, error, refresh } = await useAsyncData(
  () => `series:${id.value}`,
  () => api.get<SeriesPage>(`/api/public/v1/community/series/${encodeURIComponent(id.value)}`),
);

useSeoMeta({
  title: computed(() => `${data.value?.series.title || "系列作品"} · 星页`),
  description: computed(() => data.value?.series.description || "按顺序阅读星页原创系列作品。"),
  ogImage: computed(() => data.value?.series.coverUrl || ""),
});
</script>

<template>
  <CollectionContent
    kind="series"
    :return-to="`/series/${encodeURIComponent(id)}`"
    :title="data?.series.title"
    :description="data?.series.description"
    :cover-url="data?.series.coverUrl"
    :tags="data?.series.tags"
    :items="data?.items ?? []"
    :pending="pending || (!data && !error)"
    :error="error"
    @retry="refresh()"
  />
</template>
