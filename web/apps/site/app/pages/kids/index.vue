<script setup lang="ts">
import SiteIcon from "~/components/SiteIcon.vue";
import { useSiteApi } from "~/composables/useSiteApi";
import type { Course, PublicationCard } from "~/types";

const api = useSiteApi();
const { data } = await useAsyncData("kids-home", () => api.get<{
  greeting: string;
  works: PublicationCard[];
  courses: Course[];
  policy: { mode: string; moderation: string; dataMinimize: boolean; guardianGate: boolean; publishPolicy: string };
}>("/api/public/v1/kids/home"));

useSeoMeta({
  title: "创意乐园 · 星页儿童模式",
  description: "为儿童设计的创作与阅读空间：严格内容审核、家长授权和更小的数据收集范围。",
});
</script>

<template>
  <div class="kids-page" v-if="data">
    <div class="kids-sky"><span class="kids-cloud cloud-a" /><span class="kids-cloud cloud-b" /><span class="kids-sun" /><span class="kids-star star-a">✦</span><span class="kids-star star-b">✧</span><span class="kids-star star-c">✦</span></div>
    <section class="kids-hero">
      <div class="kids-hero-copy"><span class="kids-badge">✦ 儿童创意乐园 · 安全模式</span><h1>你好呀，<br />今天想创造什么？</h1><p>在这里，故事可以飞到云上，角色可以是一只会下雨的猫。慢慢想，我们陪你一起。</p><div class="kids-actions"><a class="kids-primary" href="http://localhost:5180/create/book"><span>✏️</span> 做一本绘本</a><a class="kids-secondary" href="http://localhost:5180/tools/text-to-image"><span>🎨</span> 画一张画</a></div></div>
      <div class="kids-hero-art"><div class="kids-book"><div class="kids-book-cover"><span>{{ data.works[0]?.title || "月亮邮局" }}</span><small>我写的故事</small></div><div class="kids-mascot"><span class="mascot-ear ear-left" /><span class="mascot-ear ear-right" /><span class="mascot-face"><i /><i /><b /></span><span class="mascot-body" /></div><span class="kids-pencil">✎</span></div><div class="kids-floating-bubble">今天的故事<br />藏在一朵云里 ☁️</div></div>
    </section>

    <section class="kids-create-row">
      <a href="http://localhost:5180/create/book" class="kids-create-card create-story"><span class="kids-create-icon">📖</span><div><strong>做一个故事</strong><small>从一句话开始，遇见你的角色</small></div><SiteIcon name="arrow-right" :size="17" /></a>
      <a href="http://localhost:5180/tools/text-to-image" class="kids-create-card create-draw"><span class="kids-create-icon">🖍️</span><div><strong>画一张画</strong><small>把脑海里的颜色变出来</small></div><SiteIcon name="arrow-right" :size="17" /></a>
      <a href="http://localhost:5180/tools/tts" class="kids-create-card create-voice"><span class="kids-create-icon">🎙️</span><div><strong>让故事会说话</strong><small>给旁白选一个温柔的声音</small></div><SiteIcon name="arrow-right" :size="17" /></a>
    </section>

    <section class="kids-section kids-works-section">
      <div class="kids-section-head"><div><span>✨</span><h2>大家的故事</h2></div><NuxtLink to="/square">看更多 <SiteIcon name="arrow-right" :size="15" /></NuxtLink></div>
      <div class="kids-works-grid">
        <NuxtLink v-for="(work, index) in data.works.slice(0, 4)" :key="work.id" :to="`/read/${work.id}`" class="kids-work-card" :class="`kid-color-${index}`"><div class="kids-work-cover" :style="{ backgroundImage: `url(${work.coverUrl})` }"><span>{{ work.tags[0] }}</span></div><strong>{{ work.title }}</strong><small>{{ work.authorName }} 创作</small></NuxtLink>
      </div>
    </section>

    <section class="kids-section kids-tools-section">
      <div class="kids-section-head"><div><span>🧰</span><h2>好玩的工具</h2></div><a href="http://localhost:5180/tools">全部工具 <SiteIcon name="arrow-right" :size="15" /></a></div>
      <div class="kids-tool-grid">
        <a v-for="tool in [{ icon:'📝', name:'故事助手', desc:'一起想一个好故事', to:'chat' },{ icon:'🎨', name:'文生图', desc:'说出你想要的画面', to:'text-to-image' },{ icon:'🖼️', name:'图生图', desc:'让一张画换一种风格', to:'image-to-image' },{ icon:'🪄', name:'AI 涂鸦', desc:'画几笔，让想象长出来', to:'doodle' },{ icon:'🧽', name:'AI 消除', desc:'把不想要的东西变不见', to:'eraser' },{ icon:'🌈', name:'AI 扩图', desc:'画出画面外面的世界', to:'outpaint' }]" :key="tool.to" :href="`http://localhost:5180/tools/${tool.to}`"><span>{{ tool.icon }}</span><strong>{{ tool.name }}</strong><small>{{ tool.desc }}</small></a>
      </div>
    </section>

    <section v-if="data.courses.length" class="kids-section kids-courses-section">
      <div class="kids-section-head"><div><span>🎓</span><h2>一起学创作</h2></div><NuxtLink to="/edu">更多课程 <SiteIcon name="arrow-right" :size="15" /></NuxtLink></div>
      <div class="kids-course-grid"><NuxtLink v-for="course in data.courses.slice(0, 3)" :key="course.id" :to="`/edu/courses/${course.id}`"><div :style="{ backgroundImage: `url(${course.coverUrl})` }"><span>第 {{ course.lessonCount }} 课</span><i>▶</i></div><strong>{{ course.title }}</strong><small>{{ course.grade }} · {{ course.teacherName }}</small></NuxtLink></div>
    </section>

    <section class="kids-parent-section"><div><span class="parent-shield"><SiteIcon name="shield" :size="22" /></span><div><p class="public-eyebrow">FOR PARENTS & TEACHERS</p><h2>孩子的想象力，<br />需要被小心守护。</h2><p>{{ data.policy.moderation }}。公开作品需家长或教师授权，语音克隆与个人信息使用遵循更严格的规则。</p><div class="parent-points"><span><SiteIcon name="check" :size="13" /> 严格内容审核</span><span><SiteIcon name="check" :size="13" /> 家长授权</span><span><SiteIcon name="check" :size="13" /> 数据最小化</span></div></div></div><NuxtLink to="/privacy#children">查看未成年人保护说明 <SiteIcon name="arrow-right" :size="15" /></NuxtLink></section>
  </div>
</template>
