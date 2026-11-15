<script setup lang="ts">
import SiteIcon from "~/components/SiteIcon.vue";
import { studioLink } from "~/utils/public-navigation";
const studioBase = String(useRuntimeConfig().public.studioBase);
useSeoMeta({ title: "关于星页 · 让故事被看见", description: "星页是一个 AI 故事创作与 AIGC 教育平台。" });
</script>

<template>
  <div class="about-page information-refresh">
    <section class="about-hero"><p class="public-eyebrow">ABOUT STARPAGE</p><h1>我们相信，<br />每个孩子都<em>有一个故事</em></h1><p>星页是一个 AI 故事创作与 AIGC 教育平台。我们不替孩子创作，而是把复杂的工具变得足够温柔，让表达成为一件可以开始的事。</p></section>
    <section class="public-content about-values">
      <article><span>01</span><h2>先保护，再创造</h2><p>儿童安全、内容审核、家长授权与数据最小化不是附加功能，而是创作体验的起点。</p></article>
      <article><span>02</span><h2>让创作者拥有决定权</h2><p>AI 提供初稿、选项和灵感，但故事的方向、角色的样子与最后一句旁白，始终由创作者决定。</p></article>
      <article><span>03</span><h2>把完整流程做好</h2><p>从故事、角色、分镜、画布、声音到发布和阅读，一套连贯、可回溯的文档让每个环节都不丢失。</p></article>
    </section>
    <section class="about-cta"><div><h2>来写一个<br />只有你能讲的故事。</h2><div class="information-actions"><a class="public-primary-cta light" :href="studioLink(studioBase)">开始创作 <SiteIcon name="arrow-right" :size="18" /></a><NuxtLink to="/edu">了解教育方案 →</NuxtLink><a :href="studioLink(studioBase, '/profile?tab=feedback')">联系与反馈 →</a></div></div><span aria-hidden="true">✦</span></section>
  </div>
</template>
