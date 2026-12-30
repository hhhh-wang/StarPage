<script setup lang="ts">
import SiteIcon from "~/components/SiteIcon.vue";
import { studioLink } from "~/utils/public-navigation";

const studioBase = String(useRuntimeConfig().public.studioBase);

useSeoMeta({
  title: "用户协议与 AIGC 规范 · 星页",
  description: "星页用户协议、AIGC 内容标识与社区发布规范。",
});
</script>

<template>
  <div class="legal-page">
    <header id="legal-top" class="legal-hero" tabindex="-1">
      <div>
        <h1>用户协议与<em>创作规范</em></h1>
        <p>协议版本 2026-01</p>
      </div>
      <NuxtLink to="/privacy" class="information-link">
        同时查看隐私政策 <SiteIcon name="arrow-right" :size="17" />
      </NuxtLink>
    </header>

    <div class="legal-layout">
      <aside aria-label="协议目录">
        <strong><SiteIcon name="bookmark" :size="18" />本页目录</strong>
        <a href="#account">账号与服务</a>
        <a href="#content">创作内容</a>
        <a href="#aigc">AIGC 内容标识</a>
        <a href="#community">社区发布</a>
        <a href="#copyright">知识产权与授权</a>
      </aside>
      <article class="legal-body">
        <section id="account" tabindex="-1">
          <h2>1. 账号与服务</h2>
          <p>你应当使用真实、有效的信息注册星页账号，并妥善保管登录凭证。账号仅限本人使用，机构账号应当在授权范围内分配给教师与学生。</p>
          <p>我们提供 AI 辅助创作、作品编辑、阅读社区、会员与教育服务。生成能力可能因模型、会员等级、内容安全策略或服务维护而调整。</p>
        </section>
        <section id="content" tabindex="-1">
          <h2>2. 创作内容</h2>
          <p>你对自己上传或创作的文字、图片、音频拥有相应权利，并对其合法性负责。不得上传侵犯他人著作权、肖像权、隐私权，或包含违法、有害、恶意内容的信息。</p>
          <p>当你选择公开发布，星页会保存一份不可变发布快照，并进入内容审核队列。审核通过后，作品会在作品广场公开展示。</p>
        </section>
        <section id="aigc" tabindex="-1">
          <h2>3. AIGC 内容标识</h2>
          <p>使用生成式 AI 产生的内容需要在合法、合理的范围内标识其 AI 参与属性。不得利用 AI 伪造事实、冒充他人、制作误导性内容，或将生成内容用于规避平台审核。</p>
          <p>星页在任务记录中保留模型、供应商、输入摘要和生成时间，用于内容追溯、安全审查和成本对账，不将这些信息作为公开内容展示。</p>
        </section>
        <section id="community" tabindex="-1">
          <h2>4. 社区发布</h2>
          <p>公开作品必须遵守儿童友好、尊重他人和真实表达的原则。平台可以对违规内容进行下架、限制传播、限制账号功能或停用账号等处理，并保留审计记录。</p>
          <p>如你发现不当内容，可以在阅读页提交举报。举报处理会保留证据、处置结果和通知记录。</p>
        </section>
        <section id="copyright" tabindex="-1">
          <h2>5. 知识产权与授权</h2>
          <p>星页的品牌、界面、产品设计和自有示例素材归平台所有。你上传的原始素材和作品的原创表达权归你所有；公开作品仅授权星页为展示、阅读与推广目的进行必要的信息网络传播。</p>
          <p>如需删除账号或导出数据，请通过<a :href="studioLink(studioBase, '/profile?tab=privacy')">个人中心</a>提交需求。法律法规要求保留的信息将在必要期限内保存。</p>
        </section>
        <a class="information-link legal-back" href="#legal-top">
          返回顶部 <SiteIcon name="arrow-right" :size="17" />
        </a>
      </article>
    </div>
  </div>
</template>

<style src="../assets/css/pages.css"></style>
