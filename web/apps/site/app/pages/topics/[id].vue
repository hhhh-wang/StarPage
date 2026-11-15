<script setup lang="ts">
import { computed } from 'vue';
import CollectionContent from '~/components/CollectionContent.vue';
import { useSiteApi } from '~/composables/useSiteApi';
import type { PublicationCard } from '~/types';
const route = useRoute();
const api = useSiteApi();
const id = computed(() => String(route.params.id));
const { data, pending, error, refresh } = await useAsyncData(() => `topic:${id.value}`, () => api.get<{ topic: { id: string; title: string; description: string; coverUrl: string }; items: PublicationCard[] }>(`/api/public/v1/cms/topics/${encodeURIComponent(id.value)}`));
useSeoMeta({ title: computed(() => `${data.value?.topic.title || '精选专题'} · 星页`), description: computed(() => data.value?.topic.description || '发现星页精选故事专题。'), ogImage: computed(() => data.value?.topic.coverUrl || data.value?.items[0]?.coverUrl || '') });
</script>
<template><div v-if="error" class="collection-load-error site-empty"><h1>专题暂时无法打开</h1><p>{{ error.message }}</p><div><button :disabled="pending" @click="refresh()">重试加载</button><NuxtLink to="/square">返回广场</NuxtLink></div></div><div v-else-if="pending || !data" class="site-empty" role="status">正在加载专题作品…</div><CollectionContent v-else :title="data.topic.title" :description="data.topic.description" :cover-url="data.topic.coverUrl || data.items[0]?.coverUrl" :items="data.items" kind="topic" :return-to="`/topics/${encodeURIComponent(id)}`" /></template>
