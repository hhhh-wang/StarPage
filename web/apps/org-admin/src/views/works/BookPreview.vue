<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch, type CSSProperties } from "vue";
import { loadDocumentFonts } from '@starpage/ui/document-fonts';
import { API_BASE_URL } from "../../lib/api";
import { mediaURL, previewSizes, type PreviewObject, type PreviewPage } from "./model";

const props = defineProps<{ pages: PreviewPage[] }>();
const index = ref(0), root = ref<HTMLElement | null>(null), width = ref(800), mediaFailed = ref(false), mediaVersion = ref(0);
const page = computed(() => props.pages[index.value]);
const dimensions = computed(() => previewSizes[page.value?.ratio || "4:3"] || previewSizes["4:3"]!);
const scale = computed(() => width.value / dimensions.value.width);
const objects = computed(() => [...(page.value?.objects || [])].filter(item => item.visible).sort((a, b) => a.zIndex - b.zIndex));
let observer: ResizeObserver | undefined;
function objectStyle(item: PreviewObject): CSSProperties {
  return { position: "absolute", left: `${item.x * scale.value}px`, top: `${item.y * scale.value}px`, width: `${item.width * scale.value}px`, height: `${item.height * scale.value}px`, transform: `rotate(${item.rotation}deg)`, zIndex: item.zIndex + 1 };
}
function textStyle(item: PreviewObject): CSSProperties {
  return { color: String(item.props.color || "#2B1E3E"), fontSize: `${Number(item.props.fontSize || 36) * scale.value}px`, fontFamily: String(item.props.fontFamily || "Microsoft YaHei"), fontWeight: String(item.props.fontWeight || 400), lineHeight: String(item.props.lineHeight || 1.35), textAlign: (item.props.align || "left") as CSSProperties["textAlign"], whiteSpace: "pre-wrap", writingMode: item.props.vertical ? "vertical-rl" : "horizontal-tb", letterSpacing: `${Number(item.props.letterSpacing || 0) * scale.value}px` };
}
function shapeStyle(item: PreviewObject): CSSProperties {
  return { width: "100%", height: "100%", background: String(item.props.fill || "#F3C9A7"), borderRadius: item.type === "ellipse" ? "50%" : `${Number(item.props.borderRadius || 0) * scale.value}px`, ...(item.props.stroke ? { border: `${Number(item.props.strokeWidth || 1) * scale.value}px solid ${String(item.props.stroke)}` } : {}) };
}
function retryMedia() { mediaFailed.value = false; mediaVersion.value++; }
watch(() => props.pages, () => { index.value = 0; retryMedia(); });
watch(index, retryMedia);
onMounted(() => {
  // 远程字体资源失败时保留作者字体声明并由浏览器降级，不阻塞校内预览。
  void loadDocumentFonts();
  width.value = root.value?.clientWidth || 800;
  observer = new ResizeObserver(() => { width.value = root.value?.clientWidth || 800; });
  if (root.value) observer.observe(root.value);
});
onBeforeUnmount(() => observer?.disconnect());
</script>

<template>
  <section ref="root" class="works-book-preview">
    <nav class="works-preview-pages" aria-label="星页翻页">
      <button type="button" class="org-secondary" :disabled="index === 0" @click="index--">上一页</button>
      <span aria-live="polite">第 {{ pages.length ? index + 1 : 0 }} / {{ pages.length }} 页</span>
      <button type="button" class="org-secondary" :disabled="index >= pages.length - 1" @click="index++">下一页</button>
    </nav>
    <template v-if="page">
      <div class="works-book-canvas" :style="{ aspectRatio: `${dimensions.width}/${dimensions.height}`, backgroundColor: page.backgroundColor }" :aria-label="`星页第 ${index + 1} 页画布`">
        <img v-if="page.background" :key="`background-${page.id}-${mediaVersion}`" class="works-book-background" v-media-src="mediaURL(page.background, API_BASE_URL)" alt="页面背景" @error="mediaFailed = true" />
        <div v-for="item in objects" :key="`${item.id}-${mediaVersion}`" class="works-book-object" :style="objectStyle(item)">
          <div v-if="item.type === 'text'" class="works-book-text" :style="textStyle(item)">{{ item.props.text }}</div>
          <img v-else-if="item.type === 'image'" v-media-src="mediaURL(String(item.props.src || ''), API_BASE_URL)" :alt="item.name || '作品图片'" :style="{ objectFit: (item.props.objectFit || 'cover') as CSSProperties['objectFit'] }" @error="mediaFailed = true" />
          <div v-else-if="['shape', 'rect', 'ellipse'].includes(item.type)" :style="shapeStyle(item)" />
          <span v-else-if="['icon', 'sticker'].includes(item.type)" :style="{ fontSize: `${Number(item.props.size || 64) * scale}px`, color: String(item.props.color || '#F5B84B'), fontFamily: String(item.props.fontFamily || 'sans-serif') }">{{ item.props.glyph || '✦' }}</span>
        </div>
      </div>
      <div v-if="mediaFailed" class="works-inline-error" role="alert"><p>部分图片或音频读取失败。当前页面文字仍可查看。</p><button type="button" class="org-secondary" @click="retryMedia">重新读取本页媒体</button></div>
      <div class="works-preview-narration"><h4>本页旁白</h4><p>{{ page.narration || '本页未填写旁白。' }}</p><audio v-if="page.audioUrl" :key="`${page.id}-${mediaVersion}`" controls preload="none" v-media-src="mediaURL(page.audioUrl, API_BASE_URL)" @error="mediaFailed = true" /></div>
      <details class="works-preview-details"><summary>查看本页文字与图层（{{ objects.length }} 个）</summary><ul><li v-for="item in objects" :key="item.id"><strong>{{ item.name || '未命名图层' }}</strong> · {{ ({ text: '文字', image: '图片', shape: '形状', rect: '矩形', ellipse: '椭圆', icon: '图标', sticker: '贴纸' } as Record<string, string>)[item.type] || `暂不支持的图层：${item.type}` }}<p v-if="item.type === 'text'">{{ item.props.text }}</p></li></ul></details>
    </template>
    <p v-else class="works-empty">这部星页暂未保存可预览页面。</p>
  </section>
</template>

<style scoped>
.works-book-preview{min-width:0;display:grid;gap:18px;font-size:14px;line-height:1.8}.works-preview-pages{display:flex;align-items:center;justify-content:space-between;gap:12px;flex-wrap:wrap}.works-book-canvas{position:relative;overflow:hidden;width:100%;border:1px solid var(--org-line);border-radius:8px}.works-book-canvas img{width:100%;height:100%;object-fit:cover}.works-book-background{position:absolute;inset:0}.works-book-object{transform-origin:center;pointer-events:none}.works-book-text{overflow-wrap:break-word}.works-preview-narration h4{font-size:15px;margin:0 0 8px}.works-preview-narration p,.works-preview-details p{white-space:pre-wrap;margin:0;overflow-wrap:anywhere}.works-preview-narration audio{width:100%;max-width:100%;margin-top:12px}.works-preview-details{border-top:1px solid var(--org-line);padding-top:16px}.works-preview-details summary{cursor:pointer;padding:8px 0;font-size:14px}.works-preview-details ul{padding-left:22px;margin:8px 0}.works-preview-details li{padding:8px 0}.works-inline-error{background:var(--org-rose-soft);padding:14px;border-radius:8px;font-size:14px}.works-inline-error p{margin:0 0 10px}.works-empty{padding:22px;background:var(--org-paper);border-radius:10px;margin:0}.org-secondary{font-size:14px;min-height:44px}
</style>
