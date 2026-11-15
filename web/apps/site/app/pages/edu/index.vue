<script setup lang="ts">
import { onBeforeUnmount, reactive, ref } from 'vue';
import { ApiError, createRequestKey, formatApiError } from '@starpage/api-client';
import CourseCard from '~/components/CourseCard.vue';
import SiteIcon from '~/components/SiteIcon.vue';
import { useSiteApi } from '~/composables/useSiteApi';
import { studioLink } from '~/utils/public-navigation';
import type { Course } from '~/types';
const api = useSiteApi(), studioBase = String(useRuntimeConfig().public.studioBase);
const { data: courses, pending, error, refresh } = await useAsyncData('public-edu-courses', () => api.get<Course[]>('/api/public/v1/edu/courses'));
const form = reactive({ school: '', contact: '', phone: '', needs: '' });
const agreed = ref(false), submitting = ref(false), submitError = ref(''), uncertain = ref(false);
const receipt = ref<{ id: string; school: string } | null>(null);
const request = ref<(typeof form & { requestKey: string }) | null>(null);
let disposed = false;
async function submitConsultation() {
  if (submitting.value || receipt.value) return;
  if (!request.value) {
    const snapshot = { school: form.school.trim(), contact: form.contact.trim(), phone: form.phone.trim(), needs: form.needs.trim() };
    if (!snapshot.school || [...snapshot.school].length > 100 || !snapshot.contact || [...snapshot.contact].length > 40 || !/^1[0-9]{10}$/.test(snapshot.phone) || [...snapshot.needs].length > 2000) { submitError.value = '请填写有效学校名称（最多 100 字）、联系人（最多 40 字）、11 位手机号，需求最多 2000 字。'; return; }
    if (!agreed.value) { submitError.value = '请先确认联系方式仅用于本次教育方案沟通。'; return; }
    try { request.value = { ...snapshot, requestKey: createRequestKey() }; }
    catch (failure) { submitError.value = formatApiError(failure); return; }
  }
  submitting.value = true; submitError.value = '';
  try { const result = await api.post<{ id: string; school: string }>('/api/public/v1/edu/consultations', { ...request.value }); if (!disposed) { receipt.value = result; uncertain.value = false; } }
  catch (failure) { if (disposed) return; uncertain.value = !(failure instanceof ApiError) || failure.commitUnconfirmed || failure.status >= 500; submitError.value = uncertain.value ? '提交结果暂未确认，输入已保留。可使用同一请求重新确认，避免重复生成咨询。' : formatApiError(failure); if (!uncertain.value) request.value = null; }
  finally { submitting.value = false; }
}
function reset() { if (submitting.value || uncertain.value) return; receipt.value = null; request.value = null; agreed.value = false; Object.assign(form, { school: '', contact: '', phone: '', needs: '' }); }
onBeforeUnmount(() => { disposed = true; });
useSeoMeta({ title: 'AIGC 教育 · 星页', description: '面向学校和机构的创作教育：课程、班级与作业、教师点评、学生作品和学习记录，了解适合学校的教育方案。' });
</script>
<template><div class="academy-page"><header class="academy-hero"><div><p class="public-eyebrow">STARPAGE EDUCATION</p><h1>让课堂中的想法，<br /><em>成为自己的作品</em></h1><p>从观察、写作到画面表达，用创作任务连接教师、学生和课程。按照学校的教学目标，组织一次完整的 AIGC 学习。</p><div class="academy-actions"><a href="#consult" class="academy-primary">咨询学校方案</a><NuxtLink to="/edu/courses" class="academy-secondary">浏览公开课程</NuxtLink></div></div><div class="academy-path"><div><span>01</span><strong>学习课程</strong><p>通过图文和视频了解创作方法。</p></div><div><span>02</span><strong>完成作品</strong><p>把课堂任务转化为故事、画面和表达。</p></div><div><span>03</span><strong>收到点评</strong><p>提交作业，在教师反馈中继续修改。</p></div></div></header><section class="academy-section"><div class="academy-heading"><div><h2>课堂需要的创作与管理</h2><p>教师组织教学，学生保留创作过程，学校管理账号与资源。</p></div></div><div class="academy-grid"><article class="academy-info-card"><SiteIcon name="book" :size="28" /><h3>课程与教学内容</h3><p>使用课程课时、教学模板和素材，结合语文、美术与信息科技目标安排任务。</p><NuxtLink to="/edu/courses">查看公开课程 →</NuxtLink></article><article class="academy-info-card"><SiteIcon name="users" :size="28" /><h3>班级与作业</h3><p>分配学生账号与班级课程，学生提交作品或文字说明，老师完成评分和点评。</p><a :href="studioLink(studioBase, '/learning')">学生学习空间 →</a></article><article class="academy-info-card"><SiteIcon name="shield" :size="28" /><h3>访问与内容保护</h3><p>校本课程按机构和班级授权，公开作品需要审核，儿童相关功能按授权范围提供。</p><NuxtLink to="/privacy#children">了解未成年人保护 →</NuxtLink></article></div></section><section class="academy-section"><div class="academy-heading"><div><p class="public-eyebrow">PUBLIC COURSES</p><h2>先从一节课了解星页</h2></div><NuxtLink to="/edu/courses">全部课程 →</NuxtLink></div><div v-if="error" class="site-error" role="alert">{{ error.message }}<button :disabled="pending" @click="refresh()">重试课程</button></div><div v-else-if="pending" class="academy-grid" role="status"><div v-for="i in 3" :key="i" class="public-work-skeleton" /></div><div v-else-if="courses?.length" class="academy-grid"><CourseCard v-for="course in courses.slice(0, 3)" :key="course.id" :course="course" /></div><p v-else class="site-empty">公开课程正在准备中，可以留下学校需求。</p></section><section id="consult" class="academy-consult"><div><p class="public-eyebrow">TALK ABOUT YOUR CLASSROOM</p><h2>为学校，讨论一套合适的方案</h2><p>介绍年级、学生规模和教学目标，我们会根据提供的信息沟通课程与使用方式。</p><ul><li>课程与教学场景</li><li>师生账号、班级和作业管理</li><li>内容保护、资源与配额</li></ul></div><div v-if="receipt" class="academy-consult-result" role="status"><SiteIcon name="check" :size="32" /><h3>咨询已收到</h3><p>{{ receipt.school }} 的咨询已记录，请等待联系。</p><small>回执编号：{{ receipt.id }}</small><button @click="reset">填写新的咨询</button></div><form v-else @submit.prevent="submitConsultation"><div v-if="submitError" class="site-error" role="alert">{{ submitError }}</div><fieldset :disabled="submitting || uncertain"><label>学校 / 机构<input v-model="form.school" maxlength="100" placeholder="学校或机构名称" /></label><label>联系人<input v-model="form.contact" maxlength="40" autocomplete="name" /></label><label>联系电话<input v-model="form.phone" inputmode="tel" maxlength="11" autocomplete="tel" /></label><label>课程目标与需求（选填）<textarea v-model="form.needs" rows="5" maxlength="2000" placeholder="年级、学生规模、课程目标或目前的问题" /></label><label class="academy-check"><input v-model="agreed" type="checkbox" /><span>同意星页仅将以上联系方式用于本次教育方案沟通。<NuxtLink to="/privacy" target="_blank">查看隐私政策</NuxtLink></span></label></fieldset><button class="academy-primary" :disabled="submitting" type="submit">{{ submitting ? '提交中…' : uncertain ? '使用原请求确认结果' : '提交咨询' }}</button></form></section></div></template>
