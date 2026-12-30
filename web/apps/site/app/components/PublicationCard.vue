<script setup lang="ts">
import { computed, nextTick, ref, watch } from "vue";
import SiteIcon from "./SiteIcon.vue";
import type { PublicationCard } from "~/types";

const props = defineProps<{
  work: PublicationCard;
  interactive?: boolean;
  busy?: boolean;
  needsCheck?: boolean;
  error?: string;
}>();
const emit = defineEmits<{ like: []; favorite: []; inspect: []; open: [] }>();

const kinds: Record<string, { label: string; icon: string; unit?: string }> = {
  book: { label: "故事", icon: "book", unit: "页" },
  card: { label: "卡牌", icon: "grid", unit: "张" },
  video: { label: "视频", icon: "video" },
  image: { label: "图片", icon: "image" },
  audio: { label: "音频", icon: "music" },
};
const kind = computed(() => kinds[props.work.type]);
const title = computed(() => props.work.title?.trim() || "未命名作品");
const tags = computed(() => {
  const names = (props.work.tags ?? []).map(tag => tag.trim()).filter(Boolean);
  return [...new Set(names)].slice(0, 3);
});

const coverFailed = ref(false);
watch(() => props.work.coverUrl, () => {
  coverFailed.value = false;
});

const actions = ref<HTMLElement>();
const inspectButton = ref<HTMLButtonElement>();
const interactionLocked = computed(() => props.busy || props.needsCheck);
let returnFocus: HTMLButtonElement | null = null;

// 仅在焦点仍停留于本卡操作区时接续查询，避免异步回执打断其他作品的浏览。
watch(() => props.needsCheck, async needsCheck => {
  if (needsCheck) {
    returnFocus = actions.value?.querySelector<HTMLButtonElement>("button:focus") ?? null;
    if (!returnFocus) return;
    await nextTick();
    inspectButton.value?.focus();
  } else if (inspectButton.value?.matches(":focus")) {
    await nextTick();
    (returnFocus ?? actions.value?.querySelector("button"))?.focus();
  }
});
</script>

<template>
  <article class="public-work-card">
    <NuxtLink
      class="public-work-link"
      :to="`/read/${encodeURIComponent(work.id)}`"
      :aria-label="`阅读《${title}》`"
      @click="emit('open')"
    >
      <div class="public-work-cover" aria-hidden="true">
        <img
          v-if="work.coverUrl"
          :key="work.coverUrl"
          v-media-src="work.coverUrl"
          alt=""
          loading="lazy"
          decoding="async"
          @load="coverFailed = false"
          @error="coverFailed = true"
        />
        <div v-if="!work.coverUrl || coverFailed" class="public-work-placeholder">
          <SiteIcon name="sparkles" :size="26" />
          <strong>{{ title }}</strong>
        </div>
      </div>

      <div class="public-work-copy">
        <div class="public-work-edition">
          <span class="public-work-kind">
            <SiteIcon :name="kind?.icon ?? 'book'" :size="16" />
            {{ kind?.label ?? '作品' }}
            <span v-if="kind?.unit && Number.isInteger(work.pageCount)">{{ work.pageCount }} {{ kind.unit }}</span>
            <span v-if="work.ratio">{{ work.ratio }}</span>
          </span>
          <span v-if="work.aigcLabel" class="public-work-aigc" :title="work.aigcLabel">AI 创作</span>
        </div>
        <div class="public-work-heading">
          <h3 :title="title">{{ title }}</h3>
          <SiteIcon name="arrow-right" :size="20" />
        </div>
        <p v-if="work.summary?.trim()">{{ work.summary }}</p>
        <div v-if="tags.length" class="public-work-tags">
          <span v-for="tag in tags" :key="tag" :title="tag">{{ tag }}</span>
        </div>
        <div class="public-work-author">
          <SiteIcon name="user" :size="28" />
          <span :title="work.authorName">{{ work.authorName?.trim() || '未署名' }}</span>
          <small v-if="work.style" :title="work.style">{{ work.style }}</small>
        </div>
      </div>
    </NuxtLink>

    <div ref="actions" class="public-work-actions">
      <template v-if="interactive">
        <button
          type="button"
          class="public-work-like"
          :disabled="needsCheck"
          :aria-disabled="interactionLocked"
          :aria-pressed="!!work.liked"
          :aria-label="`${work.liked ? '取消喜欢' : '喜欢'}《${title}》`"
          :aria-description="`${work.likeCount} 次喜欢`"
          @click="!interactionLocked && emit('like')"
        >
          <SiteIcon name="heart" :size="18" />{{ work.likeCount }}
        </button>
        <button
          type="button"
          :disabled="needsCheck"
          :aria-disabled="interactionLocked"
          :aria-pressed="!!work.favorited"
          :aria-label="`${work.favorited ? '取消收藏' : '收藏'}《${title}》`"
          :aria-description="`${work.favoriteCount} 次收藏`"
          @click="!interactionLocked && emit('favorite')"
        >
          <SiteIcon name="bookmark" :size="18" />{{ work.favorited ? '已收藏' : '收藏' }}
        </button>
      </template>
      <span v-else><SiteIcon name="heart" :size="16" />{{ work.likeCount }} 喜欢</span>
      <span v-if="busy && !needsCheck" role="status">处理中…</span>
      <span v-else><SiteIcon name="eye" :size="16" />{{ work.viewCount }} 阅读</span>
    </div>
    <div v-if="error || needsCheck" class="public-work-error">
      <span role="alert">{{ error || '请先查询作品的互动状态。' }}</span>
      <button
        v-if="needsCheck"
        ref="inspectButton"
        type="button"
        :aria-disabled="busy"
        @click="!busy && emit('inspect')"
      >
        {{ busy ? '查询中…' : '查询互动状态' }}
      </button>
    </div>
  </article>
</template>

<style scoped>
.public-work-card {
  --work-gutter: clamp(16px, 5cqi, 22px);
  container-type: inline-size;
  display: flex;
  flex-direction: column;
  min-width: 0;
  overflow: hidden;
  overflow-wrap: anywhere;
  border: 1px solid var(--public-line);
  border-radius: var(--sp-panel-radius);
  background: var(--public-surface);
}

.public-work-card:focus-within {
  border-color: var(--public-violet);
}

.public-work-link {
  display: flex;
  flex: 1;
  flex-direction: column;
}

.public-work-link:focus-visible {
  outline-offset: -3px;
  border-radius: var(--sp-panel-radius) var(--sp-panel-radius) 0 0;
}

.public-work-cover {
  position: relative;
  flex: none;
  aspect-ratio: 4 / 3;
  overflow: hidden;
  background: var(--public-violet-soft);
}

.public-work-cover img {
  position: absolute;
  inset: 0;
  width: 100%;
  height: 100%;
  object-fit: contain;
}

.public-work-placeholder {
  position: absolute;
  inset: 0;
  display: grid;
  place-items: center;
  align-content: center;
  gap: 12px;
  padding-inline: 12%;
  border-left: 14px solid var(--public-violet);
  background: var(--public-ink);
  color: var(--sp-sun);
  text-align: center;
}

.public-work-placeholder::before {
  content: "";
  position: absolute;
  inset: 0 auto 0 5px;
  border-left: 1px solid currentColor;
}

.public-work-placeholder strong {
  color: var(--public-cream);
  font-size: clamp(20px, 7cqi, 32px);
  line-height: 1.4;
  letter-spacing: .05em;
  text-wrap: balance;
}

.public-work-placeholder strong,
.public-work-heading h3 {
  display: -webkit-box;
  -webkit-box-orient: vertical;
  -webkit-line-clamp: 2;
  overflow: hidden;
}

.public-work-copy {
  display: flex;
  flex: 1;
  flex-direction: column;
  min-width: 0;
  gap: 10px;
  padding: var(--work-gutter);
}

.public-work-edition,
.public-work-kind,
.public-work-heading {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
}

.public-work-edition,
.public-work-kind {
  flex-wrap: wrap;
}

.public-work-aigc {
  font-size: 12px;
  color: var(--public-muted);
}

.public-work-kind {
  justify-content: start;
  color: var(--public-violet);
  font-size: 13px;
  font-weight: 600;
}

.public-work-kind span {
  padding-left: 8px;
  border-left: 1px solid var(--public-line-strong);
  color: var(--public-muted);
  font-weight: 400;
  line-height: 1.1;
}

.public-work-heading h3 {
  margin: 0;
  font-size: 20px;
  font-weight: 700;
  line-height: 1.45;
}

.public-work-heading svg {
  flex: none;
  color: var(--public-violet);
}

.public-work-copy > p {
  display: -webkit-box;
  -webkit-box-orient: vertical;
  -webkit-line-clamp: 2;
  overflow: hidden;
  margin: 0;
  color: var(--public-muted);
  font-size: 14px;
  line-height: 1.8;
}

.public-work-tags {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
}

.public-work-tags span {
  padding: 3px 7px;
  border-radius: 5px;
  background: var(--public-paper);
  color: var(--public-muted);
  font-size: 12px;
}

.public-work-tags span,
.public-work-author :is(span, small) {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.public-work-author {
  display: grid;
  margin-top: auto;
  font-size: 14px;
  grid-template-columns: auto minmax(0, 1fr) fit-content(45%);
  align-items: center;
  gap: 8px;
  padding-top: 4px;
  color: var(--public-ink-soft);
}

.public-work-author small {
  color: var(--public-muted);
  font-size: 12px;
}

.public-work-author svg {
  padding: 5px;
  border-radius: 50%;
  background: var(--public-violet-soft);
  color: var(--public-violet);
}

.public-work-actions {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
  padding: 12px var(--work-gutter);
  border-top: 1px solid var(--public-line);
}

.public-work-actions > :is(button, span) {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  font-size: 13px;
  color: var(--public-muted);
}

.public-work-actions > span:last-child {
  margin-left: auto;
}

.public-work-actions button,
.public-work-error button {
  min-height: 42px;
  padding: 8px 12px;
  border: 1px solid var(--public-line-strong);
  border-radius: var(--sp-field-radius);
  text-decoration: none;
}

.public-work-actions button[aria-pressed="false"],
.public-work-error button {
  color: var(--public-ink-soft);
  background: var(--public-surface);
}

.public-work-actions button[aria-pressed="true"] {
  color: var(--public-violet);
  background: var(--public-violet-soft);
}

.public-work-actions button[aria-pressed="true"] svg {
  fill: currentColor;
}

.public-work-actions .public-work-like[aria-pressed="true"] {
  border-color: var(--public-coral-soft);
  background: var(--public-coral-soft);
  color: var(--public-coral);
}

.public-work-card button[aria-disabled="true"]:not(:disabled) {
  cursor: progress;
  opacity: .7;
}

.public-work-error {
  display: grid;
  justify-items: start;
  gap: 8px;
  padding: 12px var(--work-gutter);
  font-size: 13px;
  line-height: 1.8;
  background: var(--public-coral-soft);
  color: var(--public-ink);
}

@media (hover: hover) {
  .public-work-link:hover h3 {
    color: var(--public-violet);
  }

  .public-work-card:has(.public-work-link:hover) {
    border-color: var(--public-line-strong);
    box-shadow: var(--sp-shadow);
  }

  .public-work-card button:not([aria-disabled="true"]):hover {
    border-color: currentColor;
  }
}
</style>
