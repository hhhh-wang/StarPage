<script setup lang="ts">
import SiteIcon from "~/components/SiteIcon.vue";
import { studioLink } from "~/utils/public-navigation";

const studioBase = String(useRuntimeConfig().public.studioBase);

useSeoMeta({
  title: "隐私政策与未成年人保护 · 星页",
  description: "星页隐私政策、儿童数据最小化和家长授权说明。",
});
</script>

<template>
  <div class="legal-page">
    <header id="legal-top" class="legal-hero" tabindex="-1">
      <div>
        <h1>隐私政策与<em>未成年人保护</em></h1>
        <p>版本 2026-01 · 数据最小化 · 可追溯的同意记录</p>
      </div>
      <NuxtLink to="/terms" class="information-link">
        同时查看用户协议 <SiteIcon name="arrow-right" :size="17" />
      </NuxtLink>
    </header>

    <div class="legal-layout">
      <aside aria-label="隐私政策目录">
        <strong><SiteIcon name="bookmark" :size="18" />本页目录</strong>
        <a href="#collect">我们收集哪些信息</a>
        <a href="#use">信息如何被使用</a>
        <a href="#children">儿童与家长授权</a>
        <a href="#rights">你的权利</a>
        <a href="#security">存储与安全</a>
      </aside>
      <article class="legal-body">
        <section id="collect" tabindex="-1">
          <h2>1. 我们收集哪些信息</h2>
          <p>完成账号注册、登录和创作所必要的信息，例如手机号、昵称、作品内容和生成任务记录。支付、发票与退款信息由支付服务商和平台财务流程处理。</p>
          <p>我们不会收集与提供服务无关的敏感个人信息。上传真实人物照片或语音前，请确认你拥有合法授权。</p>
        </section>
        <section id="use" tabindex="-1">
          <h2>2. 信息如何被使用</h2>
          <p>用于提供创作与阅读服务、保持会话安全、处理任务与积分、进行内容审核、提供客服与教育支持、履行法律义务及改善产品体验。</p>
          <p>生成任务会记录必要的请求摘要与结果状态，以支持重试、退款和审计。供应商密钥、服务端配置和内部日志不对用户可见。</p>
        </section>
        <section id="children" tabindex="-1">
          <h2>3. 儿童与家长授权</h2>
          <p>儿童模式默认使用更严格的内容策略和更小的数据收集范围。公开作品、语音克隆、真实录音与其他可能扩大传播范围的能力，需要监护人明确同意。</p>
          <p>教师和学校使用教育版时，应当在取得监护人授权的范围内管理学生账号。学生作品默认不向公共广场公开，学校可以设置校内展示范围。</p>
        </section>
        <section id="rights" tabindex="-1">
          <h2>4. 你的权利</h2>
          <p>你可以访问、更新个人资料，导出作品与账号数据，或<a :href="studioLink(studioBase, '/profile?tab=privacy')">申请注销账号</a>。注销会进入冷静期，之后按法律要求删除或匿名化相关信息。</p>
          <p>如对隐私处理有疑问，可通过星页小助手或<a :href="studioLink(studioBase, '/profile?tab=feedback')">反馈入口</a>联系我们。我们会在合理期限内回复。</p>
        </section>
        <section id="security" tabindex="-1">
          <h2>5. 存储与安全</h2>
          <p>数据库使用租户和资源归属约束，管理端与服务端接口有独立鉴权、权限和审计日志。文件进入对象存储，数据库只保存资产标识、存储键、类型和状态。</p>
          <p>我们会按业务需要保存必要日志，并限制内部访问。任何删除操作都会先检查作品、页面、任务和导出的引用关系。</p>
        </section>
        <a class="information-link legal-back" href="#legal-top">
          返回顶部 <SiteIcon name="arrow-right" :size="17" />
        </a>
      </article>
    </div>
  </div>
</template>

<style src="../assets/css/pages.css"></style>
