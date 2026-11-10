<script setup lang="ts">
import SiteIcon from "~/components/SiteIcon.vue";
import { useSiteApi } from "~/composables/useSiteApi";
import type { Course } from "~/types";

const api = useSiteApi();
const toast = useSiteToast();
const { data: courses } = await useAsyncData("public-edu-courses", () => api.get<Course[]>("/api/public/v1/edu/courses"));
const form = reactive({ school: "", contact: "", phone: "", needs: "" });
const submitting = ref(false);
const submitted = ref(false);

async function submitConsultation() {
  if (!form.school.trim() || !form.contact.trim() || !/^1\d{10}$/.test(form.phone)) {
    toast.error("请填写学校、联系人和有效手机号");
    return;
  }
  submitting.value = true;
  try {
    await api.post("/api/public/v1/edu/consultations", form);
    submitted.value = true;
    toast.success("咨询已提交，我们会尽快与你联系");
  } catch (error) {
    toast.error(error && typeof error === "object" && "message" in error ? String(error.message) : "提交失败");
  } finally {
    submitting.value = false;
  }
}

useSeoMeta({
  title: "AIGC 教育 · 星页 StarPage",
  description: "面向中小学的 AIGC 创作教育解决方案：课程、教师赋能、班级作业、学情看板与未成年人保护。",
});
</script>

<template>
  <div class="edu-page">
    <section class="edu-hero">
      <div class="edu-hero-copy"><p class="public-eyebrow">STARPAGE EDUCATION</p><h1>让每个孩子，<br />都拥有<em>讲述自己的能力</em></h1><p>从一节跨学科创作课，到学校级 AIGC 教育空间。星页帮助教师安全、清晰地使用生成式 AI。</p><div class="edu-hero-actions"><a class="edu-primary" href="#consult">获取学校方案 <SiteIcon name="arrow-right" :size="16" /></a><NuxtLink class="edu-secondary" to="/square">看看学生作品</NuxtLink></div><div class="edu-hero-trust"><span><SiteIcon name="shield" :size="14" /> 未成年人保护</span><span><SiteIcon name="users" :size="14" /> 租户数据隔离</span><span><SiteIcon name="graduation" :size="14" /> 教师赋能</span></div></div>
      <div class="edu-hero-visual"><div class="edu-hero-grid-lines" /><div class="edu-class-photo"><div v-for="(course, index) in (courses || []).slice(0, 3)" :key="course.id" :class="`edu-class-card card-${index}`" :style="{ backgroundImage: `url(${course.coverUrl})` }" /><div class="edu-classnote"><span>今天的课堂</span><strong>把家乡写成一本书</strong><small>三年级 · 星光班 · 28 人</small></div></div><div class="edu-metric-card"><span><SiteIcon name="book" :size="18" /></span><div><strong>1,286</strong><small>本学期学生作品</small></div></div><span class="edu-hero-star">✦</span></div>
    </section>

    <section class="edu-solutions">
      <div class="public-section-head"><div><p class="public-eyebrow">WHAT WE OFFER</p><h2>不是把工具交给孩子，<br />而是交给他们一种表达方式。</h2></div></div>
      <div class="edu-solution-grid">
        <article><span class="edu-solution-icon green"><SiteIcon name="book" :size="22" /></span><span class="edu-solution-num">01</span><h3>课程与教学资源</h3><p>项目式创作课程，覆盖语文、美术、信息科技与综合实践，配套教案、示例和评价量规。</p><NuxtLink to="/blog?type=tutorial">查看课程案例 <SiteIcon name="arrow-right" :size="14" /></NuxtLink></article>
        <article><span class="edu-solution-icon amber"><SiteIcon name="users" :size="22" /></span><span class="edu-solution-num">02</span><h3>班级与作业管理</h3><p>学校、教师、班级、学生分层管理，支持批量创建账号、课程分配、作业提交和点评。</p><a href="#consult">申请学校试用 <SiteIcon name="arrow-right" :size="14" /></a></article>
        <article><span class="edu-solution-icon violet"><SiteIcon name="shield" :size="22" /></span><span class="edu-solution-num">03</span><h3>安全与合规</h3><p>租户隔离、严格内容审核、儿童模式、家长授权、AIGC 标识与操作审计，让学校放心使用。</p><a href="#consult">了解安全策略 <SiteIcon name="arrow-right" :size="14" /></a></article>
      </div>
    </section>

    <section class="edu-course-section">
      <div class="public-content">
        <div class="public-section-head"><div><p class="public-eyebrow">COURSE COLLECTION</p><h2>从一节好课开始</h2></div><NuxtLink class="outline-link" to="/edu/courses">全部课程 <SiteIcon name="arrow-right" :size="15" /></NuxtLink></div>
        <div class="edu-course-grid"><NuxtLink v-for="course in (courses || []).slice(0, 4)" :key="course.id" :to="`/edu/courses/${course.id}`" class="edu-course-card"><div class="edu-course-cover" :style="{ backgroundImage: `url(${course.coverUrl})` }"><span>{{ course.category }}</span><div class="edu-course-play"><SiteIcon name="play" :size="18" /></div></div><div class="edu-course-copy"><div class="edu-course-meta"><span>{{ course.grade }}</span><span>{{ course.lessonCount }} 课时</span><span>{{ course.durationMinutes }} 分钟</span></div><h3>{{ course.title }}</h3><p>{{ course.summary }}</p><div class="edu-course-foot"><span class="edu-course-teacher">{{ course.teacherName.slice(0, 1) }}</span><div><strong>{{ course.teacherName }}</strong><small>{{ course.teacherTitle }}</small></div><span class="edu-course-rating">★ {{ course.rating }}</span></div></div></NuxtLink></div>
      </div>
    </section>

    <section class="edu-case-section">
      <div class="edu-case-copy"><p class="public-eyebrow">A SCHOOL STORY</p><h2>“孩子们第一次意识到，<br />自己的观察也值得被写下来。”</h2><p>星河实验小学把家乡文化、观察写作与 AI 绘本创作放进同一个项目。一个学期后，每个孩子都有了自己的第一本书。</p><div class="edu-case-stats"><div><strong>28</strong><span>名学生</span></div><div><strong>56</strong><span>本作品</span></div><div><strong>6</strong><span>周项目</span></div></div><NuxtLink to="/edu/courses" class="outline-link light">查看校本课程 <SiteIcon name="arrow-right" :size="15" /></NuxtLink></div>
      <div class="edu-case-art"><div class="edu-case-book book-a" /><div class="edu-case-book book-b" /><div class="edu-case-book book-c" /><blockquote>“我的故事里有奶奶的缝纫机，还有放学路上的第一盏灯。”</blockquote></div>
    </section>

    <section id="consult" class="edu-consult-section">
      <div class="edu-consult-copy"><p class="public-eyebrow">TALK TO US</p><h2>为你的学校，<br />设计一套合适的方案</h2><p>留下学校与联系方式，我们会根据年级、课程目标和现有条件提供试用建议。</p><ul><li><SiteIcon name="check" :size="14" /> 30 分钟方案沟通</li><li><SiteIcon name="check" :size="14" /> 教师账号与示例课程试用</li><li><SiteIcon name="check" :size="14" /> 数据与安全说明</li></ul></div>
      <form v-if="!submitted" class="edu-consult-form" @submit.prevent="submitConsultation"><div class="edu-form-row"><label><span>学校 / 机构</span><input v-model="form.school" placeholder="请输入学校名称" /></label><label><span>联系人</span><input v-model="form.contact" placeholder="您的姓名" /></label></div><label><span>手机号</span><input v-model="form.phone" inputmode="numeric" placeholder="用于方案沟通" /></label><label><span>想了解什么？</span><textarea v-model="form.needs" rows="4" placeholder="年级、学生规模、课程目标或目前遇到的问题……" /></label><button class="edu-primary" :disabled="submitting">{{ submitting ? "提交中…" : "提交咨询" }} <SiteIcon v-if="!submitting" name="arrow-right" :size="16" /></button><small>提交即表示同意星页仅将信息用于本次教育方案沟通。</small></form>
      <div v-else class="edu-consult-success"><span><SiteIcon name="check" :size="25" /></span><h3>我们收到你的咨询了</h3><p>星页教育顾问会通过 {{ form.phone }} 与你联系。<br />同时，我们会准备一份适合 {{ form.school }} 的示例方案。</p><button class="outline-link" @click="submitted = false">再提交一份</button></div>
    </section>
  </div>
</template>
