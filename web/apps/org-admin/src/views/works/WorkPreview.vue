<script setup lang="ts">
import { computed, ref, watch } from "vue";
import { API_BASE_URL } from "../../lib/api";
import BookPreview from "./BookPreview.vue";
import { formatDate, mediaURL, workStatus, workType, type OrgPreview } from "./model";

const props = defineProps<{ detail: OrgPreview }>();
const mediaFailed = ref(false), mediaVersion = ref(0), showBack = ref(false);
const shots = computed(() => [...(props.detail.video?.shots || [])].sort((a, b) => a.index - b.index));
const cards = computed(() => [...(props.detail.cardSet?.cards || [])].sort((a, b) => a.index - b.index));
function retryMedia() { mediaFailed.value = false; mediaVersion.value++; }
watch(() => props.detail, () => { retryMedia(); showBack.value = false; });
</script>

<template>
  <article class="works-readonly-preview">
    <header class="works-preview-heading"><div><span>{{ workType(detail.work.type) }} · {{ workStatus(detail.work.status) }}</span><h3>{{ detail.work.title }}</h3><p>{{ detail.work.ownerName }} · 更新于 {{ formatDate(detail.work.updatedAt) }}</p></div><span class="works-readonly-label">只读预览</span></header>
    <p class="works-preview-notice">这里展示当前可访问的作品内容。校内推荐与展映不会修改原作品或公开审核状态。</p>
    <template v-if="detail.document">
      <p class="works-preview-version">文档版本 {{ detail.document.revision }} · {{ detail.document.pages.length }} 页</p>
      <BookPreview :pages="detail.document.pages" />
    </template>
    <template v-else-if="detail.video">
      <section v-if="detail.video.summary" class="works-preview-copy"><h4>故事简介</h4><p>{{ detail.video.summary }}</p></section>
      <p class="works-preview-version">{{ shots.length }} 个分镜 · {{ detail.video.duration }} 秒 · {{ detail.video.ratio }}</p>
      <div class="works-preview-shot-list"><section v-for="(shot, index) in shots" :key="shot.id" class="works-preview-shot"><h4>{{ index + 1 }}. {{ shot.title || '未命名分镜' }}</h4><video v-if="shot.clipUrl" :key="`${shot.id}-${mediaVersion}`" controls preload="none" v-media-poster="mediaURL(shot.imageUrl, API_BASE_URL)" v-media-src="mediaURL(shot.clipUrl, API_BASE_URL)" @error="mediaFailed = true" /><img v-else-if="shot.imageUrl" :key="`${shot.id}-${mediaVersion}`" v-media-src="mediaURL(shot.imageUrl, API_BASE_URL)" :alt="shot.title || `分镜 ${index + 1}`" @error="mediaFailed = true" /><p v-else class="works-preview-placeholder">这个分镜尚未生成画面。</p><dl><div><dt>时长</dt><dd>{{ shot.duration }} 秒</dd></div><div v-if="shot.transition"><dt>转场</dt><dd>{{ shot.transition === 'fade' ? '淡入淡出' : shot.transition }}<template v-if="shot.transitionDuration"> · {{ shot.transitionDuration }} 秒</template></dd></div></dl><p v-if="shot.narration"><strong>旁白：</strong>{{ shot.narration }}</p><p v-if="shot.subtitle"><strong>字幕：</strong>{{ shot.subtitle }}</p><p v-if="shot.visual"><strong>画面描述：</strong>{{ shot.visual }}</p></section></div>
      <p v-if="!shots.length" class="works-preview-placeholder">当前视频尚未保存分镜。</p>
      <details v-if="detail.video.script" class="works-preview-copy"><summary>查看完整脚本</summary><p>{{ detail.video.script }}</p></details>
      <section v-if="detail.video.moral" class="works-preview-copy"><h4>创作立意</h4><p>{{ detail.video.moral }}</p></section>
    </template>
    <template v-else-if="detail.cardSet">
      <section class="works-preview-copy"><h4>{{ detail.cardSet.set.name }}</h4><p>{{ detail.cardSet.set.description || '未填写套组简介。' }}</p><p v-if="detail.cardSet.theme.name">主题：{{ detail.cardSet.theme.name }}<template v-if="detail.cardSet.theme.description"> · {{ detail.cardSet.theme.description }}</template></p></section>
      <div class="works-preview-card-switch"><span>{{ cards.length }} 张卡牌</span><button type="button" class="org-secondary" :aria-pressed="showBack" @click="showBack = !showBack">{{ showBack ? '查看卡牌正面' : '查看卡牌背面' }}</button></div>
      <div class="works-preview-card-list"><section v-for="card in cards" :key="card.id" class="works-preview-card"><template v-if="!showBack"><img v-if="card.imageUrl" :key="`${card.id}-${mediaVersion}`" v-media-src="mediaURL(card.imageUrl, API_BASE_URL)" :alt="card.name" @error="mediaFailed = true" /><p v-else class="works-preview-placeholder">尚未生成卡牌图片。</p><h4>{{ card.name || '未命名卡牌' }}</h4><p v-if="card.title">{{ card.title }}</p><dl><div><dt>类型</dt><dd>{{ ({ role: '角色', item: '物品', scene: '场景' } as Record<string, string>)[card.type] || card.type }}</dd></div><div><dt>稀有度</dt><dd>{{ card.rarity || '未填写' }}</dd></div><div><dt>费用</dt><dd>{{ card.cost }}</dd></div><div><dt>攻击</dt><dd>{{ card.attack }}</dd></div><div><dt>生命</dt><dd>{{ card.health }}</dd></div><div v-if="card.element"><dt>元素</dt><dd>{{ card.element }}</dd></div><div v-if="card.role"><dt>定位</dt><dd>{{ card.role }}</dd></div></dl><p v-if="card.skillName || card.skillDescription"><strong>{{ card.skillName || '技能' }}</strong><br />{{ card.skillDescription }}</p><p v-if="card.backstory"><strong>背景故事：</strong>{{ card.backstory }}</p></template><template v-else><div class="works-preview-card-back" :style="{ backgroundColor: card.backColor || 'var(--org-green-soft)' }"><h4>{{ card.name }}</h4><p>{{ card.backText || '卡背未填写文字。' }}</p></div></template></section></div>
      <p v-if="!cards.length" class="works-preview-placeholder">当前套组尚未保存卡牌。</p>
    </template>
    <template v-else-if="detail.book">
      <p class="works-preview-notice">这部星页尚未保存画布页面，以下为当前创作内容。</p>
      <section v-if="detail.book.synopsis" class="works-preview-copy"><h4>故事梗概</h4><p>{{ detail.book.synopsis }}</p></section>
      <section v-if="detail.book.story" class="works-preview-copy"><h4>故事正文</h4><p>{{ detail.book.story }}</p></section>
      <section v-if="detail.book.moral" class="works-preview-copy"><h4>创作立意</h4><p>{{ detail.book.moral }}</p></section>
      <details v-if="detail.book.characters.length" class="works-preview-copy"><summary>查看角色（{{ detail.book.characters.length }} 位）</summary><section v-for="character in detail.book.characters" :key="character.id"><h4>{{ character.name }}</h4><img v-if="character.imageUrl" :key="`${character.id}-${mediaVersion}`" v-media-src="mediaURL(character.imageUrl, API_BASE_URL)" :alt="character.name" @error="mediaFailed = true" /><p>{{ character.role }} · {{ character.appearance }}</p></section></details>
      <details v-if="detail.book.shots.length" class="works-preview-copy"><summary>查看星页分镜（{{ detail.book.shots.length }} 个）</summary><section v-for="shot in detail.book.shots" :key="shot.id"><h4>{{ shot.title }}</h4><p>{{ shot.narration || shot.description }}</p><p v-if="shot.visual">{{ shot.visual }}</p></section></details>
      <p v-if="!detail.book.story && !detail.book.synopsis && !detail.book.shots.length" class="works-preview-placeholder">当前尚未保存可预览的创作内容。</p>
    </template>
    <template v-else-if="detail.work.type === 'image' && detail.work.coverUrl"><img class="works-preview-original-image" :key="mediaVersion" v-media-src="mediaURL(detail.work.coverUrl, API_BASE_URL)" :alt="detail.work.title" @error="mediaFailed = true" /></template>
    <p v-else class="works-preview-placeholder">此作品暂未提供可预览的结构化内容。</p>
    <div v-if="mediaFailed" class="works-inline-error" role="alert"><p>部分媒体读取失败，文字内容仍可查看。</p><button type="button" class="org-secondary" @click="retryMedia">重新读取作品媒体</button></div>
  </article>
</template>

<style scoped>
.works-readonly-preview{display:grid;gap:20px;min-width:0;font-size:14px;line-height:1.9}.works-preview-heading{display:flex;gap:16px;align-items:flex-start;justify-content:space-between}.works-preview-heading h3{font-size:24px;margin:6px 0 8px;line-height:1.6;overflow-wrap:anywhere}.works-preview-heading p,.works-preview-heading span{font-size:14px;color:var(--org-muted);margin:0}.works-readonly-label{padding:6px 12px;background:var(--org-green-soft);border-radius:8px;white-space:nowrap}.works-preview-notice{padding:12px 16px;background:var(--org-paper);border-radius:8px;margin:0;font-size:14px}.works-preview-version{margin:0;font-size:14px;font-variant-numeric:tabular-nums}.works-preview-copy h4,.works-preview-shot h4,.works-preview-card h4{font-size:17px;line-height:1.7;margin:0 0 10px}.works-preview-copy p,.works-preview-shot p,.works-preview-card p{margin:0 0 12px;white-space:pre-wrap;overflow-wrap:anywhere;font-size:14px}.works-preview-copy summary{cursor:pointer;padding:8px 0;font-size:15px}.works-preview-copy>section{margin-top:18px}.works-preview-copy img{max-width:100%;max-height:300px;object-fit:contain}.works-preview-shot-list,.works-preview-card-list{display:grid;grid-template-columns:repeat(2,minmax(0,1fr));gap:20px}.works-preview-shot,.works-preview-card{padding:18px;border:1px solid var(--org-line);border-radius:12px;min-width:0}.works-preview-shot img,.works-preview-shot video{width:100%;max-height:350px;object-fit:contain;background:var(--org-paper);border-radius:8px;margin-bottom:14px}.works-preview-card img{width:100%;max-height:330px;object-fit:contain;background:var(--org-paper);border-radius:8px;margin-bottom:14px}.works-preview-shot dl,.works-preview-card dl{display:grid;grid-template-columns:repeat(2,minmax(0,1fr));gap:8px 18px;margin:0 0 14px}.works-preview-shot dl div,.works-preview-card dl div{display:flex;gap:10px;flex-wrap:wrap}.works-preview-shot dt,.works-preview-card dt{color:var(--org-muted)}.works-preview-shot dd,.works-preview-card dd{margin:0;overflow-wrap:anywhere}.works-preview-placeholder{padding:18px;background:var(--org-paper);border-radius:8px;margin:0;white-space:pre-wrap;font-size:14px}.works-preview-card-switch{display:flex;gap:14px;align-items:center;justify-content:space-between;flex-wrap:wrap}.works-preview-card-back{min-height:300px;border-radius:8px;padding:24px;display:flex;flex-direction:column;justify-content:center;overflow-wrap:anywhere}.works-preview-original-image{max-width:100%;max-height:70vh;object-fit:contain;margin:auto}.works-inline-error{padding:14px;background:var(--org-rose-soft);border-radius:8px;font-size:14px}.works-inline-error p{margin:0 0 10px}.org-secondary{font-size:14px;min-height:44px}@media(max-width:650px){.works-preview-shot-list,.works-preview-card-list{grid-template-columns:minmax(0,1fr)}.works-preview-heading{flex-direction:column}.works-preview-heading h3{font-size:21px}}
</style>
