<script setup lang="ts">
import type { NuxtError } from "#app";
import { tabIcon } from "@starpage/ui/app-head";

const props = defineProps<{ error: NuxtError }>();
const status = computed(() => props.error.statusCode || 500);
const missing = computed(() => status.value === 404 || status.value === 410);
const restricted = computed(() => status.value === 401 || status.value === 403);
const title = computed(() => {
  if (missing.value) return "这一页走丢了";
  if (restricted.value) return "暂时无法访问这一页";
  return "这一页暂时打不开";
});

useHead({ link: [tabIcon] });
useSeoMeta({ title: () => `${title.value} · 星页`, robots: "noindex,nofollow" });

function reload() {
  window.location.reload();
}
</script>

<template>
  <div class="error-page">
    <header>
      <a class="public-brand" href="/" aria-label="星页首页">
        <span class="starpage-mark" aria-hidden="true"></span>
        <span class="public-brand-copy"><strong>星页</strong><small>StarPage</small></span>
      </a>
    </header>
    <main>
      <div class="error-copy">
        <span class="error-code">{{ status }}</span>
        <h1>{{ title }}</h1>
        <p v-if="missing">链接可能已失效。去作品广场看看，找一本喜欢的故事吧。</p>
        <p v-else-if="restricted">请确认你登录的账号有权查看这页内容。</p>
        <p v-else>加载时遇到了一点问题，请稍后再试。</p>
        <nav aria-label="可用操作">
          <a v-if="missing" href="/square" class="public-primary-cta">去作品广场</a>
          <a v-else-if="restricted" href="/login" class="public-primary-cta">前往登录</a>
          <button v-else type="button" class="public-primary-cta" @click="reload">重新加载</button>
          <a class="public-secondary-cta" href="/">回到首页</a>
        </nav>
      </div>
      <img src="@starpage/ui/art/wayfinder.webp" alt="" width="960" height="640" />
    </main>
  </div>
</template>

<style scoped>
.error-page {
  display: flex;
  flex-direction: column;
  width: min(1120px, calc(100% - 2 * var(--public-gutter)));
  min-height: 100dvh;
  margin: auto;
  padding-block: 32px;
}
main {
  flex: 1;
  display: grid;
  grid-template-columns: minmax(0, 4fr) minmax(0, 5fr);
  align-items: center;
  gap: clamp(36px, 6vw, 96px);
  padding-block: clamp(44px, 9vh, 112px) clamp(80px, 16vh, 180px);
}
.error-copy { max-width: 28rem; }
.error-code {
  display: inline-flex;
  align-items: center;
  gap: 10px;
  color: var(--public-coral);
  font-weight: 700;
  letter-spacing: .1em;
}
.error-code::before { content: ""; width: 32px; height: 3px; background: currentColor; }
h1 { font-size: clamp(30px, 4.1vw, 62px); line-height: 1.25; letter-spacing: -.04em; margin: 14px 0 18px; }
p { max-width: 23em; margin: 0; font-size: 16px; line-height: 1.9; color: var(--public-ink-soft); text-wrap: balance; }
nav { display: flex; align-items: center; flex-wrap: wrap; gap: 12px; margin-top: 28px; }
img { width: 100%; height: auto; border-radius: 24px; }

@media (max-width: 740px) {
  .error-page { max-width: 500px; padding-block: 22px; }
  main { grid-template-columns: minmax(0, 1fr); align-content: center; gap: 26px; padding-block: 28px 44px; }
  img { grid-row: 1; border-radius: var(--sp-panel-radius); }
  h1 { margin: 8px 0 12px; }
  p { font-size: 15px; }
  nav { margin-top: 22px; gap: 10px; }
  nav > * { flex: 1; padding-inline: 9px; }
}
</style>
