<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue';
import SiteDialog from './SiteDialog.vue';
import { useSiteApi } from '~/composables/useSiteApi';
const props = defineProps<{ open: boolean; title: string; summary?: string; path: string }>();
const emit = defineEmits<{ close: [] }>();
const api = useSiteApi();
const config = ref<{ shareEnabled?: boolean; shareChannels?: string[] } | null>(null);
const loading = ref(false), sharing = ref(false);
const error = ref(''), message = ref(''), url = ref('');
const allowed = computed(() => config.value?.shareEnabled === true && !error.value);
let disposed = false;
async function load() {
  if (loading.value) return;
  loading.value = true; error.value = '';
  try { const value = await api.get<{ site: typeof config.value }>('/api/v1/public/config'); if (!disposed) config.value = value.site; }
  catch { if (!disposed) error.value = '分享配置暂时无法读取，请重试。'; }
  finally { loading.value = false; }
}
async function share(native: boolean) {
  if (sharing.value || !allowed.value) return;
  sharing.value = true; message.value = '';
  try {
    if (native && config.value?.shareChannels?.includes('native') && navigator.share) await navigator.share({ title: props.title, text: props.summary, url: url.value });
    else if (config.value?.shareChannels?.includes('link')) { await navigator.clipboard.writeText(url.value); message.value = '链接已复制。'; }
    else message.value = '当前设备没有可用分享方式，可选中链接手动复制。';
  } catch (failure) { if (!(failure && typeof failure === 'object' && 'name' in failure && failure.name === 'AbortError')) message.value = '分享未完成，可选中链接手动复制。'; }
  finally { sharing.value = false; }
}
watch(() => [props.open, props.path], () => { if (props.open) { url.value = `${window.location.origin}${props.path}`; message.value = ''; void load(); } });
onBeforeUnmount(() => { disposed = true; });
</script>
<template><SiteDialog :open="open" title="分享内容" :busy="sharing" @close="emit('close')"><div class="editorial-dialog"><p>{{ title }}</p><p v-if="loading" role="status">正在读取分享方式…</p><div v-else-if="error" class="site-error" role="alert">{{ error }}<button @click="load">重试</button></div><p v-else-if="!allowed" class="site-help">当前站点未开放内容分享。</p><template v-else><label>内容链接<input :value="url" readonly @focus="($event.target as HTMLInputElement).select()" /></label><div class="editorial-actions"><button v-if="config?.shareChannels?.includes('native')" :disabled="sharing" @click="share(true)">设备分享</button><button v-if="config?.shareChannels?.includes('link')" :disabled="sharing" @click="share(false)">复制链接</button></div><p v-if="message" class="site-help" role="status">{{ message }}</p></template></div></SiteDialog></template>
