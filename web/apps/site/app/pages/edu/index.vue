<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, reactive, ref } from 'vue';
import { ApiError, createRequestKey, formatApiError } from '@starpage/api-client';
import CourseCard from '~/components/CourseCard.vue';
import SiteIcon from '~/components/SiteIcon.vue';
import { useSiteApi } from '~/composables/useSiteApi';
import { studioLink } from '~/utils/public-navigation';
import type { Course } from '~/types';

const api = useSiteApi();
const studioBase = String(useRuntimeConfig().public.studioBase);
const { data: courses, pending, error, refresh } = await useAsyncData(
  'public-edu-courses',
  () => api.get<Course[]>('/api/public/v1/edu/courses'),
);
const highlights = computed(() => {
  const list = courses.value ?? [];
  return [...list.filter(course => course.featured), ...list.filter(course => !course.featured)].slice(0, 3);
});

const form = reactive({ school: '', contact: '', phone: '', needs: '' });
const formElement = ref<HTMLFormElement>();
const receiptHeading = ref<HTMLElement>();
const agreed = ref(false);
const submitting = ref(false);
const invalidField = ref<keyof typeof form | 'agreed' | ''>('');
const submitError = ref('');
const uncertain = ref(false);
const receipt = ref<{ id: string; school: string } | null>(null);
const request = ref<(typeof form & { requestKey: string }) | null>(null);
let disposed = false;

async function fieldError(field: keyof typeof form | 'agreed', message: string) {
  invalidField.value = field;
  submitError.value = message;
  await nextTick();
  formElement.value?.querySelector<HTMLElement>('[aria-invalid="true"]')?.focus();
}

async function submitConsultation() {
  if (submitting.value || receipt.value) return;
  if (!request.value) {
    const snapshot = {
      school: form.school.trim(),
      contact: form.contact.trim(),
      phone: form.phone.trim(),
      needs: form.needs.trim(),
    };
    if (!snapshot.school || [...snapshot.school].length > 100) {
      return fieldError('school', '请填写有效学校名称或机构名称，最多 100 字。');
    }
    if (!snapshot.contact || [...snapshot.contact].length > 40) {
      return fieldError('contact', '请填写联系人姓名，最多 40 字。');
    }
    if (!/^1[0-9]{10}$/.test(snapshot.phone)) return fieldError('phone', '请填写有效的 11 位手机号。');
    if ([...snapshot.needs].length > 2000) return fieldError('needs', '课程目标与需求最多 2000 字。');
    if (!agreed.value) return fieldError('agreed', '请先确认联系方式仅用于本次教育方案沟通。');
    try {
      request.value = { ...snapshot, requestKey: createRequestKey() };
    } catch (failure) {
      submitError.value = formatApiError(failure);
      return;
    }
  }

  submitting.value = true;
  invalidField.value = '';
  submitError.value = '';
  try {
    const result = await api.post<{ id: string; school: string }>('/api/public/v1/edu/consultations', { ...request.value });
    if (disposed) return;
    receipt.value = result;
    uncertain.value = false;
    await nextTick();
    receiptHeading.value?.focus();
  } catch (failure) {
    if (disposed) return;
    uncertain.value = !(failure instanceof ApiError) || failure.commitUnconfirmed || failure.status >= 500;
    submitError.value = uncertain.value
      ? '提交结果暂未确认，输入已保留。可使用同一请求重新确认，避免重复生成咨询。'
      : formatApiError(failure);
    if (!uncertain.value) request.value = null;
  } finally {
    submitting.value = false;
  }
}

async function reset() {
  if (submitting.value || uncertain.value) return;
  receipt.value = null;
  request.value = null;
  agreed.value = false;
  Object.assign(form, { school: '', contact: '', phone: '', needs: '' });
  await nextTick();
  formElement.value?.querySelector<HTMLInputElement>('[name="school"]')?.focus();
}

onBeforeUnmount(() => { disposed = true; });
useSeoMeta({
  title: 'AIGC 教育 · 星页',
  description: '面向学校和机构的创作教育：课程、班级与作业、教师点评、学生作品和学习记录，了解适合学校的教育方案。',
});
</script>

<template>
  <div class="academy-page education-home">
    <header class="academy-hero">
      <div>
        <p class="public-eyebrow"><SiteIcon name="graduation" :size="22" />AIGC 教育</p>
        <h1>让课堂中的想法，<br /><em>成为自己的作品</em></h1>
        <p>从观察身边的小事开始，写故事、配画面、为角色发声。学生跟着课程完成作品，老师在班级里布置任务、点评并指导修改。</p>
        <div class="academy-actions">
          <a href="#consult" class="academy-primary"><SiteIcon name="message" :size="18" />咨询学校方案</a>
          <NuxtLink to="/edu/courses" class="academy-secondary">
            浏览公开课程<SiteIcon name="arrow-right" :size="18" />
          </NuxtLink>
        </div>
      </div>
      <div class="classroom-art" aria-hidden="true" />
    </header>

    <section class="academy-section" aria-labelledby="open-courses">
      <div class="academy-heading">
        <h2 id="open-courses">先从一节课了解星页</h2>
        <NuxtLink to="/edu/courses">全部课程<SiteIcon name="arrow-right" :size="18" /></NuxtLink>
      </div>
      <div v-if="error" class="site-error" role="alert">
        <p>公开课程加载失败。{{ error.message }}</p>
        <button type="button" :disabled="pending" @click="refresh()">重试课程</button>
      </div>
      <div v-else-if="pending" class="academy-grid" role="status">
        <span class="site-sr-only">正在加载公开课程…</span>
        <div v-for="i in 3" :key="i" class="public-work-skeleton" aria-hidden="true" />
      </div>
      <div v-else-if="highlights.length" class="academy-grid">
        <CourseCard v-for="course in highlights" :key="course.id" :course="course" />
      </div>
      <p v-else class="site-empty">公开课程正在准备中，可以留下学校需求。</p>
    </section>

    <section id="consult" class="academy-consult" aria-labelledby="consult-title">
      <div>
        <h2 id="consult-title">咨询学校方案</h2>
        <p>告诉我们授课年级、学生人数和教学目标，我们会联系您，讨论课程安排、师生账号与资源配额。</p>
      </div>
      <div v-if="receipt" class="academy-consult-result" role="status">
        <SiteIcon name="check" :size="32" />
        <h3 ref="receiptHeading" tabindex="-1">咨询已收到</h3>
        <p>{{ receipt.school }} 的咨询已记录，请等待联系。</p>
        <small>回执编号：{{ receipt.id }}</small>
        <button type="button" @click="reset">填写新的咨询</button>
      </div>
      <form
        v-else
        ref="formElement"
        aria-labelledby="consult-title"
        :aria-busy="submitting"
        novalidate
        @submit.prevent="submitConsultation"
      >
        <fieldset :disabled="submitting || uncertain" @input="invalidField = ''; submitError = ''">
          <label class="full-field">
            学校 / 机构
            <input
              v-model="form.school"
              name="school"
              required
              maxlength="100"
              autocomplete="organization"
              placeholder="学校或机构名称"
              :aria-invalid="invalidField === 'school'"
            />
          </label>
          <label>
            联系人
            <input
              v-model="form.contact"
              name="contact"
              required
              maxlength="40"
              autocomplete="name"
              placeholder="您的姓名"
              :aria-invalid="invalidField === 'contact'"
            />
          </label>
          <label>
            联系电话
            <input
              v-model="form.phone"
              name="phone"
              type="tel"
              required
              inputmode="tel"
              maxlength="11"
              autocomplete="tel"
              placeholder="11 位手机号"
              :aria-invalid="invalidField === 'phone'"
            />
          </label>
          <label class="full-field">
            课程目标与需求（选填）
            <textarea
              v-model="form.needs"
              name="needs"
              rows="4"
              maxlength="2000"
              placeholder="年级、学生规模、课程目标或目前的问题"
              :aria-invalid="invalidField === 'needs'"
            />
          </label>
          <label class="academy-check full-field">
            <input v-model="agreed" name="agreed" type="checkbox" required :aria-invalid="invalidField === 'agreed'" />
            <span>同意星页仅将以上联系方式用于本次教育方案沟通。<NuxtLink to="/privacy" target="_blank">查看隐私政策</NuxtLink></span>
          </label>
        </fieldset>
        <div v-if="submitError" class="site-error" role="alert">{{ submitError }}</div>
        <button class="academy-primary" :disabled="submitting" type="submit">
          {{ submitting ? '提交中…' : uncertain ? '使用原请求确认结果' : '提交咨询' }}
          <SiteIcon v-if="!submitting" name="arrow-right" :size="18" />
        </button>
      </form>
      <nav class="school-links" aria-label="课堂需要的创作与管理">
        <NuxtLink to="/edu/courses">
          <SiteIcon name="book" />
          <span><strong>查看公开课程</strong>按年级和学科方向选择教学内容。</span>
          <SiteIcon name="chevron-right" :size="18" />
        </NuxtLink>
        <a :href="studioLink(studioBase, '/learning')">
          <SiteIcon name="users" />
          <span><strong>学生学习空间</strong>学习班级课程、提交作业、查看教师点评。</span>
          <SiteIcon name="external" :size="18" />
        </a>
        <NuxtLink to="/privacy#children">
          <SiteIcon name="shield" />
          <span><strong>了解未成年人保护</strong>校本课程按班级授权，作品公开前需审核。</span>
          <SiteIcon name="chevron-right" :size="18" />
        </NuxtLink>
      </nav>
    </section>
  </div>
</template>

<style src="../../assets/css/academy-refresh.css"></style>

<style scoped>
.academy-consult { display: grid; border-radius: 20px; }
.academy-consult p, .academy-consult li { font-size: 15px; line-height: 1.9; color: var(--public-muted); }
.academy-consult ul { padding-left: 20px; }
.academy-consult form { display: grid; gap: 18px; }
.academy-consult fieldset { display: grid; min-width: 0; padding: 0; margin: 0; border: 0; }
.academy-consult label { display: grid; font-size: 14px; }
.academy-consult label input, .academy-consult label textarea { width: 100%; }
.academy-consult label.academy-check { display: flex; align-items: flex-start; gap: 12px; }
.academy-consult label.academy-check input { flex: 0 0 18px; min-height: 18px; width: 18px; height: 18px; margin-top: 5px; accent-color: var(--public-violet); }
.academy-check span { font-size: 13px; line-height: 1.8; }
.academy-check a { color: var(--public-violet); text-decoration: underline; }
.academy-consult-result { display: grid; gap: 12px; justify-items: start; align-content: center; border-radius: 14px; }
.academy-consult-result h3 { margin: 0; font-size: 24px; }
.academy-consult-result small { font-size: 12px; color: var(--public-muted); overflow-wrap: anywhere; }

.education-home {
  container: education / inline-size;
  width: min(var(--public-max), 100% - 2 * var(--public-gutter));
  padding-block: clamp(24px, 4vw, 60px) clamp(40px, 6vw, 84px);
  overflow-wrap: anywhere;
}

.academy-hero {
  grid-template-columns: minmax(0, .9fr) minmax(0, 1.1fr);
  gap: clamp(28px, 5cqi, 72px);
  padding: 0;
}

.classroom-art {
  width: 100%;
  aspect-ratio: 3 / 2;
  border-radius: 20px;
  background: var(--public-gold-soft) url("@starpage/ui/art/class.webp") center / cover no-repeat;
}

.public-eyebrow,
.academy-heading a {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  margin: 0;
  font-size: 14px;
  font-weight: 600;
}

.academy-hero h1 {
  margin: 14px 0 18px;
  font-size: clamp(30px, 4.25cqi, 54px);
  line-height: 1.35;
}

.academy-hero > div > p:not(.public-eyebrow) {
  max-width: 30em;
  margin: 0;
  color: var(--public-ink-soft);
}

.academy-actions {
  margin-top: 26px;
}

.education-home :is(.academy-primary, .academy-secondary, button) {
  gap: 8px;
  padding: 11px clamp(12px, 1.6cqi, 22px);
  font-weight: 600;
  border-radius: var(--sp-field-radius);
}

.academy-primary:hover {
  background: var(--sp-accent-active);
}

.academy-secondary:hover,
.academy-consult-result button:hover {
  color: var(--public-violet);
  border-color: currentColor;
}

.academy-section {
  margin-top: clamp(36px, 5cqi, 72px);
  border-top: 1px solid var(--public-line);
  padding-top: clamp(24px, 3.5cqi, 44px);
}

.academy-heading {
  align-items: center;
  gap: 6px 16px;
  margin-bottom: 18px;
}

.academy-heading a {
  min-height: 44px;
}

.academy-heading h2,
.academy-consult h2 {
  margin: 0;
  font-size: clamp(21px, 2.3cqi, 30px);
  line-height: 1.45;
}

.academy-grid {
  grid-template-columns: repeat(auto-fit, minmax(min(100%, max(280px, 30%)), 1fr));
  gap: 20px;
}

.academy-consult {
  grid-template-columns: minmax(0, .85fr) minmax(0, 1.15fr);
  grid-template-rows: auto 1fr;
  gap: 24px clamp(28px, 6cqi, 84px);
  padding: clamp(18px, 4cqi, 50px);
  margin-top: clamp(36px, 5cqi, 72px);
  border: 1px solid var(--public-line);
  background: var(--public-surface);
  scroll-margin-top: 8px;
}

.academy-consult p {
  margin: 12px 0 0;
}

.academy-consult form,
.academy-consult-result {
  grid-area: 1 / 2 / 3;
  min-width: 0;
  container: consultation / inline-size;
}

.academy-consult fieldset {
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 14px;
}

.full-field {
  grid-column: 1 / -1;
}

.academy-consult label {
  min-width: 0;
  gap: 6px;
  font-weight: 600;
}

.academy-consult :is(input, textarea) {
  border-radius: var(--sp-field-radius);
  font-size: 16px;
  font-weight: 400;
  line-height: 1.6;
}

.academy-consult textarea {
  resize: vertical;
}

.academy-consult [aria-invalid="true"] {
  border-color: var(--public-rose);
}

.academy-check input {
  padding: 0;
}

.academy-check span {
  font-weight: 400;
  color: var(--public-ink-soft);
}

.academy-consult .site-error {
  margin: 0;
  padding: 12px;
}

.academy-consult-result {
  color: var(--public-forest);
  background: var(--public-forest-soft);
  padding: clamp(18px, 3cqi, 36px);
}

.school-links {
  display: grid;
  align-content: start;
}

.school-links a {
  display: grid;
  grid-template-columns: auto minmax(0, 1fr) auto;
  gap: 12px;
  align-items: center;
  padding-block: 14px;
  border-top: 1px solid var(--public-line);
  color: var(--public-muted);
  font-size: 13px;
}

.school-links strong {
  display: block;
  margin-bottom: 2px;
  font-size: 15px;
  color: var(--public-ink);
}

.school-links svg:first-child {
  color: var(--public-coral);
}

.school-links a:hover strong,
.academy-heading a:hover {
  color: var(--sp-accent-active);
  text-decoration: underline;
  text-underline-offset: 4px;
}

@container education (max-width: 760px) {
  .academy-hero,
  .academy-consult {
    grid-template-columns: minmax(0, 1fr);
  }

  .academy-consult form,
  .academy-consult-result {
    grid-area: auto;
  }

  .academy-hero h1 {
    font-size: clamp(29px, 7.8cqi, 42px);
  }

  .academy-hero > div > p:not(.public-eyebrow) {
    max-width: none;
    font-size: 15px;
  }

  .academy-actions a {
    flex: 1 1 145px;
  }
}

@container consultation (max-width: 390px) {
  .academy-consult fieldset {
    grid-template-columns: minmax(0, 1fr);
  }
}
</style>
