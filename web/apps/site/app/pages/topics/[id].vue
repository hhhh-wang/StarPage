<script setup lang="ts">
import { computed } from "vue";
import CollectionContent from "~/components/CollectionContent.vue";
import { useSiteApi } from "~/composables/useSiteApi";
import type { PublicationCard } from "~/types";

type TopicPage = {
  topic: { id: string; title: string; description: string; coverUrl: string };
  items: PublicationCard[];
};

const route = useRoute();
const api = useSiteApi();
const id = computed(() => String(route.params.id));
const { data, pending, error, refresh } = await useAsyncData(
  () => `topic:${id.value}`,
  () => api.get<TopicPage>(`/api/public/v1/cms/topics/${encodeURIComponent(id.value)}`),
);
const coverUrl = computed(() => data.value?.topic.coverUrl || data.value?.items[0]?.coverUrl);

useSeoMeta({
  title: computed(() => `${data.value?.topic.title || "精选专题"} · 星页`),
  description: computed(() => data.value?.topic.description || "发现星页精选故事专题。"),
  ogImage: computed(() => coverUrl.value || ""),
});
</script>

<template>
  <CollectionContent
    kind="topic"
    :return-to="`/topics/${encodeURIComponent(id)}`"
    :title="data?.topic.title"
    :description="data?.topic.description"
    :cover-url="coverUrl"
    :items="data?.items ?? []"
    :pending="pending || (!data && !error)"
    :error="error"
    @retry="refresh()"
  />
</template>
