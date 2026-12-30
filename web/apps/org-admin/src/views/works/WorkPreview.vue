<script setup lang="ts">
import { computed, ref, watch } from "vue";
import { API_BASE_URL } from "../../lib/api";
import BookPreview from "./BookPreview.vue";
import { formatDate, mediaURL, workStatus, workType, type OrgPreview } from "./model";

const props = defineProps<{ detail: OrgPreview }>();
const mediaFailed = ref(false);
const mediaVersion = ref(0);
const showBack = ref(false);
const showCharacters = ref(false);
const shots = computed(() => [...(props.detail.video?.shots || [])].sort((a, b) => a.index - b.index));
const cards = computed(() => [...(props.detail.cardSet?.cards || [])].sort((a, b) => a.index - b.index));
const cardTypes: Record<string, string> = { role: "角色", item: "物品", scene: "场景" };
const hasStory = computed(() => {
  const book = props.detail.book;
  return !!(book?.story || book?.synopsis || book?.moral || book?.characters.length || book?.shots.length);
});

function retryMedia() {
  mediaFailed.value = false;
  mediaVersion.value++;
}

watch(() => props.detail, () => {
  retryMedia();
  showBack.value = false;
  showCharacters.value = false;
});
</script>

<template>
  <article class="works-readonly-preview">
    <header class="works-preview-heading">
      <div class="works-preview-version">
        <span>{{ workType(detail.work.type) }} · {{ workStatus(detail.work.status) }}</span>
        <span v-if="detail.document">文档版本 {{ detail.document.revision }} · {{ detail.document.pages.length }} 页</span>
        <span v-else-if="detail.video">{{ shots.length }} 个分镜 · {{ detail.video.duration }} 秒 · {{ detail.video.ratio }}</span>
        <span class="works-readonly-label">只读预览</span>
      </div>
      <h3>{{ detail.work.title || '未命名作品' }}</h3>
      <p>
        <span>{{ detail.work.ownerName }}</span>
        <time :datetime="detail.work.updatedAt">更新于 {{ formatDate(detail.work.updatedAt) }}</time>
      </p>
    </header>

    <div v-if="mediaFailed" class="org-error works-inline-error" role="alert">
      <p>部分媒体读取失败，文字内容仍可查看。</p>
      <button type="button" class="org-secondary" @click="retryMedia">重新读取作品媒体</button>
    </div>

    <template v-if="detail.document">
      <BookPreview v-if="detail.document.pages.length || !hasStory" :pages="detail.document.pages" />
    </template>
    <template v-else-if="detail.video">
      <section v-if="detail.video.summary" class="works-preview-copy">
        <h4>故事简介</h4>
        <p>{{ detail.video.summary }}</p>
      </section>
      <div v-if="shots.length" class="works-preview-shot-list">
        <section v-for="(shot, index) in shots" :key="shot.id" class="works-preview-shot">
          <div class="works-shot-media">
            <video
              v-if="shot.clipUrl" :key="shot.id + '-clip-' + mediaVersion" controls playsinline preload="none"
              :aria-label="shot.title || '分镜 ' + (index + 1)" v-media-poster="mediaURL(shot.imageUrl, API_BASE_URL)"
              v-media-src="mediaURL(shot.clipUrl, API_BASE_URL)" @error="mediaFailed = true"
            />
            <img
              v-else-if="shot.imageUrl" :key="shot.id + '-image-' + mediaVersion" v-media-src="mediaURL(shot.imageUrl, API_BASE_URL)"
              :alt="shot.title || '分镜 ' + (index + 1)" loading="lazy" @error="mediaFailed = true"
            />
            <p v-else class="works-preview-placeholder">这个分镜尚未生成画面。</p>
          </div>
          <div class="works-preview-copy">
            <h4>{{ index + 1 }}. {{ shot.title || '未命名分镜' }}</h4>
            <dl>
              <div><dt>时长</dt><dd>{{ shot.duration }} 秒</dd></div>
              <div v-if="shot.transition">
                <dt>转场</dt>
                <dd>{{ shot.transition === 'fade' ? '淡入淡出' : shot.transition }}<template v-if="shot.transitionDuration"> · {{ shot.transitionDuration }} 秒</template></dd>
              </div>
            </dl>
            <p v-if="shot.narration"><strong>旁白：</strong>{{ shot.narration }}</p>
            <p v-if="shot.subtitle"><strong>字幕：</strong>{{ shot.subtitle }}</p>
            <p v-if="shot.visual"><strong>画面描述：</strong>{{ shot.visual }}</p>
          </div>
        </section>
      </div>
      <p v-else class="works-preview-placeholder">当前视频尚未保存分镜。</p>
      <details v-if="detail.video.script" class="works-preview-copy">
        <summary>查看完整脚本</summary>
        <p>{{ detail.video.script }}</p>
      </details>
      <section v-if="detail.video.moral" class="works-preview-copy">
        <h4>创作立意</h4>
        <p>{{ detail.video.moral }}</p>
      </section>
    </template>
    <template v-else-if="detail.cardSet">
      <section class="works-preview-copy">
        <h4>{{ detail.cardSet.set.name }}</h4>
        <p>{{ detail.cardSet.set.description || '未填写套组简介。' }}</p>
        <p v-if="detail.cardSet.theme.name">主题：{{ detail.cardSet.theme.name }}<template v-if="detail.cardSet.theme.description"> · {{ detail.cardSet.theme.description }}</template></p>
      </section>
      <div v-if="cards.length" class="works-preview-card-switch">
        <span>{{ cards.length }} 张卡牌</span>
        <button type="button" class="org-secondary" :aria-pressed="showBack" @click="showBack = !showBack">
          {{ showBack ? '查看卡牌正面' : '查看卡牌背面' }}
        </button>
      </div>
      <div v-if="cards.length" class="works-preview-card-list">
        <section v-for="card in cards" :key="card.id" class="works-preview-card">
          <template v-if="!showBack">
            <img
              v-if="card.imageUrl" :key="card.id + '-' + mediaVersion" v-media-src="mediaURL(card.imageUrl, API_BASE_URL)"
              :alt="card.name" loading="lazy" @error="mediaFailed = true"
            />
            <p v-else class="works-preview-placeholder">尚未生成卡牌图片。</p>
            <div class="works-preview-copy">
              <h4>{{ card.name || '未命名卡牌' }}</h4>
              <p v-if="card.title">{{ card.title }}</p>
              <dl>
                <div><dt>类型</dt><dd>{{ cardTypes[card.type] || card.type }}</dd></div>
                <div><dt>稀有度</dt><dd>{{ card.rarity || '未填写' }}</dd></div>
                <div><dt>费用</dt><dd>{{ card.cost }}</dd></div>
                <div><dt>攻击</dt><dd>{{ card.attack }}</dd></div>
                <div><dt>生命</dt><dd>{{ card.health }}</dd></div>
                <div v-if="card.element"><dt>元素</dt><dd>{{ card.element }}</dd></div>
                <div v-if="card.role"><dt>定位</dt><dd>{{ card.role }}</dd></div>
              </dl>
              <p v-if="card.skillName || card.skillDescription"><strong>{{ card.skillName || '技能' }}</strong><br />{{ card.skillDescription }}</p>
              <p v-if="card.backstory"><strong>背景故事：</strong>{{ card.backstory }}</p>
            </div>
          </template>
          <div v-else class="works-preview-card-back" :style="{ backgroundColor: card.backColor || 'var(--org-green-soft)' }">
            <div class="works-preview-copy">
              <h4>{{ card.name || '未命名卡牌' }}</h4>
              <p>{{ card.backText || '卡背未填写文字。' }}</p>
            </div>
          </div>
        </section>
      </div>
      <p v-else class="works-preview-placeholder">当前套组尚未保存卡牌。</p>
    </template>
    <img
      v-else-if="detail.work.type === 'image' && mediaURL(detail.work.coverUrl, API_BASE_URL)"
      :key="mediaVersion" class="works-preview-original-image" v-media-src="mediaURL(detail.work.coverUrl, API_BASE_URL)"
      :alt="detail.work.title" @error="mediaFailed = true"
    />
    <p v-else-if="!hasStory" class="works-preview-placeholder">
      {{ detail.book ? '当前尚未保存可预览的创作内容。' : '此作品暂未提供可预览的结构化内容。' }}
    </p>

    <template v-if="detail.book && hasStory">
      <p v-if="!detail.document?.pages.length" class="works-preview-notice">这部星页尚未保存画布页面，以下为当前创作内容。</p>
      <details class="works-preview-copy" :open="!detail.document?.pages.length">
        <summary>故事与创作资料</summary>
        <section v-if="detail.book.synopsis"><h4>故事梗概</h4><p>{{ detail.book.synopsis }}</p></section>
        <section v-if="detail.book.story"><h4>故事正文</h4><p>{{ detail.book.story }}</p></section>
        <section v-if="detail.book.moral"><h4>创作立意</h4><p>{{ detail.book.moral }}</p></section>
        <details v-if="detail.book.characters.length" @toggle="showCharacters = ($event.target as HTMLDetailsElement).open">
          <summary>查看角色（{{ detail.book.characters.length }} 位）</summary>
          <section v-for="character in detail.book.characters" :key="character.id" class="works-preview-character">
            <img
              v-if="showCharacters && character.imageUrl" :key="character.id + '-' + mediaVersion" v-media-src="mediaURL(character.imageUrl, API_BASE_URL)"
              :alt="character.name" loading="lazy" @error="mediaFailed = true"
            />
            <div>
              <h4>{{ character.name }}</h4>
              <p v-if="character.role">{{ character.role }}</p>
              <p v-if="character.appearance">{{ character.appearance }}</p>
            </div>
          </section>
        </details>
        <details v-if="detail.book.shots.length">
          <summary>查看星页分镜（{{ detail.book.shots.length }} 个）</summary>
          <section v-for="shot in detail.book.shots" :key="shot.id">
            <h4>{{ shot.title }}</h4>
            <p>{{ shot.narration || shot.description }}</p>
            <p v-if="shot.visual">{{ shot.visual }}</p>
          </section>
        </details>
      </details>
    </template>

    <details class="works-preview-copy">
      <summary>作品信息</summary>
      <dl class="works-preview-metadata">
        <div><dt>作品 ID</dt><dd>{{ detail.work.id }}</dd></div>
        <div v-if="detail.work.style"><dt>风格</dt><dd>{{ detail.work.style }}</dd></div>
        <div v-if="detail.work.ratio"><dt>比例</dt><dd>{{ detail.work.ratio }}</dd></div>
        <div v-if="detail.work.ageRange"><dt>适读年龄</dt><dd>{{ detail.work.ageRange }}</dd></div>
        <div v-if="detail.document?.meta.author"><dt>作品署名</dt><dd>{{ detail.document.meta.author }}</dd></div>
        <div v-if="detail.document?.updatedAt"><dt>文档保存时间</dt><dd>{{ formatDate(detail.document.updatedAt) }}</dd></div>
      </dl>
      <p class="works-preview-notice">预览来自当前原稿。校内推荐与展映不会修改原作品或公开审核状态。</p>
    </details>
  </article>
</template>

<style scoped>
.works-readonly-preview, .works-preview-heading, .works-preview-copy, .works-preview-shot-list {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: 18px;
  min-width: 0;
}
.works-readonly-preview {
  font-family: var(--font-ui);
  font-size: 14px;
  font-variant-numeric: lining-nums tabular-nums;
  line-height: 1.75;
  overflow-wrap: anywhere;
}

.works-preview-heading { gap: 5px; }
.works-preview-heading h3, .works-preview-copy h4 {
  color: var(--org-forest);
  line-height: 1.45;
  margin: 0;
}
.works-preview-heading h3 { font-size: clamp(21px, 2vw, 25px); }
.works-preview-version, .works-preview-heading p, .works-preview-card-switch {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 4px 16px;
  margin: 0;
  color: var(--org-muted);
}
.works-preview-version > span:first-child { color: var(--org-green); font-weight: 600; }
.works-readonly-label {
  margin-left: auto;
  padding: 3px 9px;
  border-radius: 7px;
  background: var(--org-green-soft);
  color: var(--org-forest);
}

.works-preview-copy { align-content: start; gap: 8px; }
.works-preview-copy h4 { font-size: 17px; }
.works-preview-copy p, .works-preview-notice, .works-preview-placeholder {
  margin: 0;
  white-space: pre-wrap;
  line-height: 1.85;
}
.works-preview-placeholder, .works-preview-notice {
  padding: 14px 16px;
  border-radius: var(--org-control-radius);
  background: var(--org-paper);
  color: var(--org-muted);
}
.works-preview-copy dl {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(min(100%, 122px), 1fr));
  gap: 6px 14px;
  margin: 0;
}
.works-preview-copy dl > div { display: flex; gap: 8px; }
.works-preview-copy dt { flex: none; color: var(--org-muted); }
.works-preview-copy dd { margin: 0; }
.works-preview-copy .works-preview-metadata {
  grid-template-columns: repeat(auto-fit, minmax(min(100%, 260px), 1fr));
  margin-bottom: 14px;
}
.works-preview-copy .works-preview-metadata > div:first-child { grid-column: 1 / -1; }

.works-preview-shot {
  display: grid;
  grid-template-columns: minmax(0, 46%) minmax(0, 1fr);
  align-items: start;
  gap: 18px;
  padding-top: 16px;
  border-top: 1px solid var(--org-line);
}
.works-shot-media {
  display: grid;
  place-items: center;
  min-width: 0;
  min-height: 130px;
  background: var(--org-paper);
  border-radius: var(--org-control-radius);
}
.works-shot-media :is(img, video), .works-preview-card img, .works-preview-original-image {
  display: block;
  min-width: 0;
  max-width: 100%;
  width: 100%;
  max-height: min(52dvh, 420px);
  border-radius: var(--org-control-radius);
  object-fit: contain;
}
.works-preview-original-image { max-height: 64dvh; background: var(--org-paper); }
.works-preview-card-switch { justify-content: space-between; }
.works-preview-card-list {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(min(100%, 308px), 1fr));
  gap: 16px;
}
.works-preview-card {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  align-content: start;
  gap: 14px;
  min-width: 0;
}
.works-preview-card img { max-height: 340px; background: var(--org-paper); }
.works-preview-card-back {
  display: grid;
  place-items: center;
  min-height: 276px;
  padding: 24px;
  border-radius: var(--org-radius);
  text-align: center;
}
.works-preview-card-back .works-preview-copy {
  padding: 14px 18px;
  border-radius: var(--org-control-radius);
  background: rgb(255 255 255 / 92%);
}

details.works-preview-copy { display: block; border-top: 1px solid var(--org-line); }
.works-preview-copy summary {
  cursor: pointer;
  color: var(--org-green);
  font-weight: 600;
  font-size: 15px;
  padding-block: 12px;
}
.works-preview-copy section { margin-bottom: 16px; }
.works-preview-copy section p { margin-top: 6px; }
.works-preview-character { display: flex; align-items: flex-start; gap: 16px; }
.works-preview-character img { width: min(35%, 156px); flex: none; border-radius: var(--org-control-radius); }

@media (min-width: 800px) {
  .works-preview-card:only-child { grid-template-columns: minmax(0, 40%) minmax(0, 1fr); gap: 22px; }
  .works-preview-card:only-child .works-preview-card-back { grid-column: 1 / -1; width: min(100%, 340px); justify-self: center; }
}
@media (max-width: 720px) {
  .works-preview-shot { grid-template-columns: minmax(0, 1fr); gap: 12px; }
  .works-preview-version, .works-preview-heading p { gap: 4px 10px; }
  .works-readonly-preview { gap: 14px; }
}
</style>
