<script setup lang="ts">
import SiteIcon from "~/components/SiteIcon.vue";
import { studioLink } from "~/utils/public-navigation";

const studioBase = String(useRuntimeConfig().public.studioBase);

useSeoMeta({
  title: "关于星页 · 让故事被看见",
  description: "星页是一个 AI 故事创作与 AIGC 教育平台。",
});
</script>

<template>
  <div class="about-page">
    <header class="about-hero">
      <div class="about-hero-copy">
        <p class="public-eyebrow">关于星页</p>
        <h1>我们相信，<br />每个孩子都<em>有一个故事</em></h1>
        <p>星页是一个 AI 故事创作与 AIGC 教育平台。孩子可以从一句话开始，画出心里的角色，录下自己的旁白，再和家人一起翻到故事的最后一页。</p>
        <div class="about-cta information-actions">
          <a class="public-primary-cta" :href="studioLink(studioBase)">
            开始创作 <SiteIcon name="arrow-right" :size="18" />
          </a>
          <NuxtLink class="public-secondary-cta" to="/edu">了解教育方案</NuxtLink>
        </div>
      </div>
      <img class="about-hero-art" src="@starpage/ui/art/together.webp" alt="孩子和妈妈一起读她画的蓝鲸故事" width="1050" height="700" />
    </header>

    <section class="about-values" aria-label="星页的创作理念">
      <article>
        <h2><SiteIcon name="shield" :size="24" />先保护，再创造</h2>
        <p>儿童模式采用更严格的内容审核，只收集必要的信息。孩子公开作品或使用真实录音前，需要监护人同意。</p>
        <NuxtLink class="information-link" to="/privacy#children">
          未成年人保护说明 <SiteIcon name="arrow-right" :size="17" />
        </NuxtLink>
      </article>
      <article>
        <h2><SiteIcon name="edit" :size="24" />故事由你决定</h2>
        <p>AI 可以提供几种开头。主角长什么样，在岔路口往哪儿走，最后一句旁白怎么说，都由创作者决定。</p>
        <NuxtLink class="information-link" to="/terms#aigc">
          查看创作规范 <SiteIcon name="arrow-right" :size="17" />
        </NuxtLink>
      </article>
      <article>
        <h2><SiteIcon name="book" :size="24" />从分镜到发布</h2>
        <p>把故事拆成分镜，在画布上安排图文，听一听每页的旁白。你可以随时回看、修改，满意后再发布。</p>
        <a class="information-link" :href="studioLink(studioBase, '/profile?tab=feedback')">
          联系与反馈 <SiteIcon name="arrow-right" :size="17" />
        </a>
      </article>
    </section>
  </div>
</template>

<style src="../assets/css/pages.css"></style>
