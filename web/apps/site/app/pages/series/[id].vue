<script setup lang="ts">
import { computed } from 'vue';
import CollectionContent from '~/components/CollectionContent.vue';
import { useSiteApi } from '~/composables/useSiteApi';
import type { PublicationCard } from '~/types';
const route = useRoute();
const api = useSiteApi();
const id = computed(() => String(route.params.id));
const { data, pending, error, refresh } = await useAsyncData(() => `series:${id.value}`, () => api.get<{ series: { id: string; title: string; description: string; coverUrl: string; tags: string[] }; items: PublicationCard[]; total: number }>(`/api/public/v1/community/series/${encodeURIComponent(id.value)}`));
useSeoMeta({ title: computed(() => `${data.value?.series.title || '系列作品'} · 星页`), description: computed(() => data.value?.series.description || '按顺序阅读星页原创系列作品。'), ogImage: computed(() => data.value?.series.coverUrl || '') });
</script>
<template><div v-if="error" class="collection-load-error site-empty"><h1>系列暂时无法打开</h1><p>{{ error.message }}</p><div><button :disabled="pending" @click="refresh()">重试加载</button><NuxtLink to="/square">返回广场</NuxtLink></div></div><div v-else-if="pending || !data" class="site-empty" role="status">正在加载系列作品…</div><CollectionContent v-else :title="data.series.title" :description="data.series.description" :cover-url="data.series.coverUrl" :tags="data.series.tags" :items="data.items" kind="series" :return-to="`/series/${encodeURIComponent(id)}`" /></template>
