<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue';
import { useRouter } from 'vue-router';
import { formatApiError } from '@starpage/api-client';
import OrgIcon from '../components/OrgIcon.vue';
import { api, API_BASE_URL } from '../lib/api';
import { useOrgSession } from '../stores/session';
import type { ClassActivity, OrgDashboard } from '../types';
import './dashboard/overview.css';

const session = useOrgSession();
const router = useRouter();
const data = ref<OrgDashboard | null>(null);
const loading = ref(false);
const error = ref('');
const downloading = ref(false);
const downloadError = ref('');
const imageErrors = ref<string[]>([]);
const teacher = computed(() => data.value?.scope === 'classes' || session.admin?.role === 'teacher');
let version = 0;
let downloadVersion = 0;
let disposed = false;

const remaining = computed(() => data.value ? Math.max(0, data.value.pointsQuota - data.value.pointsUsed) : 0);
const quotaPercent = computed(() => data.value && data.value.pointsQuota > 0
  ? Math.max(0, data.value.pointsUsed / data.value.pointsQuota * 100)
  : null);

const activity = computed(() => {
  const snapshot = data.value;
  if (!snapshot) return [];
  return [
    { label: '近 24 小时活跃', count: snapshot.activeToday },
    { label: '近 7 天活跃', count: snapshot.activeWeek },
    { label: '近 30 天活跃', count: snapshot.activeMonth },
  ];
});

function pendingReviews(row: ClassActivity) {
  return Math.max(0, row.submittedAssignments - row.reviewedAssignments);
}

const classGroups = computed(() => {
  const all = data.value?.classActivity ?? [];
  return {
    all,
    reviews: all.filter(row => pendingReviews(row) > 0),
    lessons: all.filter(row => row.studentCount > 0 && row.totalLessons === 0),
  };
});
const reviewCount = computed(() => classGroups.value.reviews.reduce((sum, row) => sum + pendingReviews(row), 0));

type ClassFilter = 'all' | 'reviews' | 'lessons';
const classFilter = ref<ClassFilter>('all');
const classQuery = ref('');
const classPage = ref(1);
const pageSize = 10;
const classHeading = ref<HTMLElement | null>(null);
const classes = computed(() => {
  const query = classQuery.value.trim().toLowerCase();
  const rows = classGroups.value[classFilter.value];
  return query ? rows.filter(row => (row.name + ' ' + row.classId).toLowerCase().includes(query)) : rows;
});
const classPages = computed(() => Math.max(1, Math.ceil(classes.value.length / pageSize)));
const visibleClasses = computed(() => classes.value.slice((classPage.value - 1) * pageSize, classPage.value * pageSize));

function showClasses(filter: ClassFilter) {
  classQuery.value = '';
  classFilter.value = filter;
  return goToPage(1);
}

async function goToPage(page: number) {
  classPage.value = page;
  await nextTick();
  classHeading.value?.focus({ preventScroll: true });
  classHeading.value?.scrollIntoView({ block: 'start' });
}

function account() {
  return [session.admin?.id, session.admin?.role, session.organization?.id, session.generation].join(':');
}

async function load() {
  if (!session.can('dashboard.read') || disposed) return;
  const current = ++version;
  const identity = account();
  const organizationId = session.organization?.id;
  loading.value = true;
  error.value = '';
  try {
    const response = await api.get<OrgDashboard>('/api/org/v1/dashboard');
    if (disposed || current !== version || account() !== identity || !session.can('dashboard.read')) return;
    const expectedScope = session.admin?.role === 'teacher' ? 'classes' : 'organization';
    if (response.organization?.id !== organizationId || response.scope !== expectedScope) {
      throw new Error('概览范围与当前机构身份不一致，请重新登录核对。');
    }
    if (!Array.isArray(response.classActivity) || !Array.isArray(response.recentWorks) || !Number.isFinite(response.completionRate)) {
      throw new Error('概览数据不完整，请重新读取。');
    }
    data.value = response;
    imageErrors.value = [];
    classPage.value = Math.min(classPage.value, classPages.value);
  } catch (failure) {
    if (!disposed && current === version && account() === identity) error.value = formatApiError(failure);
  } finally {
    if (current === version) loading.value = false;
  }
}

async function exportLearning() {
  if (disposed || downloading.value || !session.can('learning.export')) return;
  const current = ++downloadVersion;
  const identity = account();
  downloading.value = true;
  downloadError.value = '';
  try {
    const blob = await api.assetBlob('/api/org/v1/learning/export');
    if (disposed || current !== downloadVersion || identity !== account() || !session.can('learning.export')) return;
    const url = URL.createObjectURL(blob);
    const anchor = document.createElement('a');
    anchor.href = url;
    anchor.download = '机构学情.csv';
    document.body.appendChild(anchor);
    try {
      anchor.click();
    } finally {
      anchor.remove();
      window.setTimeout(() => URL.revokeObjectURL(url), 1000);
    }
  } catch (failure) {
    if (!disposed && current === downloadVersion && identity === account()) downloadError.value = formatApiError(failure);
  } finally {
    if (current === downloadVersion) downloading.value = false;
  }
}

function number(value: unknown) {
  return Number.isFinite(Number(value)) ? Number(value).toLocaleString('zh-CN') : '—';
}

function date(value: unknown) {
  return typeof value === 'string' && !value.startsWith('0001-') && Number.isFinite(Date.parse(value))
    ? new Date(value).toLocaleString('zh-CN')
    : '尚无记录';
}

const workLabels: Record<string, string> = {
  published: '公开发布', draft: '草稿', review: '待审核', reviewing: '待审核', rejected: '已驳回', archived: '已归档',
};

function cover(value: string) {
  if (!value || /[\\\u0000-\u0020]/.test(value) || value.startsWith('//')) return '';
  try {
    const url = new URL(value, API_BASE_URL || window.location.origin);
    return ['https:', 'http:'].includes(url.protocol) && !url.username && !url.password ? url.href : '';
  } catch {
    return '';
  }
}

function go(path: string, permission: string) {
  if (session.can(permission)) void router.push(path);
}

watch([classQuery, classFilter], () => { classPage.value = 1; });
watch([account, () => session.can('dashboard.read')], () => {
  version++;
  downloadVersion++;
  loading.value = false;
  downloading.value = false;
  data.value = null;
  error.value = '';
  downloadError.value = '';
  imageErrors.value = [];
  classQuery.value = '';
  classFilter.value = 'all';
  classPage.value = 1;
  if (session.can('dashboard.read')) void load();
});
onMounted(() => void load());
onBeforeUnmount(() => {
  disposed = true;
  version++;
  downloadVersion++;
});
</script>

<template>
  <div class="org-entry-dashboard">
    <header class="org-page-head">
      <div>
        <h2>{{ session.orgName }}</h2>
        <p>{{ teacher ? '统计范围：负责班级的有效师生及作品。' : '统计范围：当前机构的有效师生及作品。' }}</p>
        <small v-if="data" role="status">
          <OrgIcon name="clock" :size="15" />
          {{ loading ? '正在刷新概览…' : '生成于 ' + date(data.generatedAt) }}
        </small>
      </div>
      <div class="org-head-actions">
        <button v-if="session.can('learning.export')" class="org-secondary" :disabled="downloading" @click="exportLearning">
          <OrgIcon name="download" :size="18" />{{ downloading ? '导出中…' : '导出学情' }}
        </button>
        <button class="org-secondary" :disabled="loading" :aria-busy="loading" @click="load">
          <OrgIcon name="refresh" :size="18" />刷新概览
        </button>
        <button v-if="session.can('members.write')" class="org-primary" @click="go('/members', 'members.write')">
          <OrgIcon name="users" :size="18" />管理成员
        </button>
      </div>
    </header>

    <div v-if="error" class="org-error" role="alert">
      <span>{{ error }}<template v-if="data"> 当前仍显示上次读取的数据。</template></span>
      <button :disabled="loading" @click="load">重新读取概览</button>
    </div>
    <div v-if="downloadError && session.can('learning.export')" class="org-error" role="alert">
      <span>{{ downloadError }}</span>
      <button :disabled="downloading" @click="exportLearning">重试学情导出</button>
    </div>
    <p v-if="loading && !data" class="org-panel org-entry-loading" role="status">读取机构概览…</p>

    <template v-else-if="data">
      <section class="org-panel org-overview-metrics" aria-label="机构统计">
        <article>
          <span><OrgIcon name="users" />有效学生</span>
          <strong>{{ number(data.studentCount) }}</strong>
          <p>{{ number(data.teacherCount) }} 位教师 · {{ number(data.classCount) }} 个班级</p>
        </article>
        <article>
          <span><OrgIcon name="book" />{{ teacher ? '班级可学课程' : '机构课程库' }}</span>
          <strong>{{ number(data.courseCount) }}</strong>
          <p>{{ teacher ? '负责班级可学的公开课与校本课' : '包含各状态的校本课程' }}</p>
        </article>
        <article>
          <span><OrgIcon name="works" />成员作品</span>
          <strong>{{ number(data.workCount) }}</strong>
          <p>{{ number(data.published) }} 部公开发布，校内推荐另计</p>
        </article>
        <article>
          <span><OrgIcon name="chart" />学生平均课程完成率</span>
          <strong>{{ data.learningStudents ? data.completionRate.toFixed(1) + '%' : '—' }}</strong>
          <p>{{ data.learningStudents ? number(data.learningStudents) + ' 位学生有可学课时' : '暂无学生分配到可学课时' }}</p>
        </article>
      </section>

      <div class="org-overview-grid">
        <section class="org-panel org-overview-panel org-overview-activity" aria-label="成员活跃">
          <header>
            <h3>成员活跃</h3>
            <small>各时段内按人去重</small>
          </header>
          <div class="org-overview-bars">
            <template v-for="period in activity" :key="period.label">
              <span>{{ period.label }}</span>
              <progress :value="period.count" :max="data.activeMonth || 1" aria-hidden="true" />
              <strong>{{ number(period.count) }} 人</strong>
            </template>
          </div>
          <p class="org-help">按有效成员的登录、作品更新、课时完成和作业提交记录统计。</p>
        </section>

        <section class="org-panel org-overview-panel org-overview-tasks" aria-label="教学待办">
          <header>
            <h3>教学待办</h3>
            <button v-if="session.can('classes.read')" class="org-text-btn" @click="go('/courses?tab=assignments', 'classes.read')">
              查看作业<OrgIcon name="chevron-right" :size="16" />
            </button>
          </header>
          <template v-if="data.classActivity.length">
            <button :disabled="!reviewCount" aria-controls="org-learning-classes" @click="showClasses('reviews')">
              <span>待点评作业<small>涉及 {{ number(classGroups.reviews.length) }} 个班级</small></span>
              <strong>{{ number(reviewCount) }} 份</strong>
              <OrgIcon v-if="reviewCount" name="chevron-right" :size="17" />
            </button>
            <button :disabled="!classGroups.lessons.length" aria-controls="org-learning-classes" @click="showClasses('lessons')">
              <span>暂无可学课时<small>仅统计有学生的班级</small></span>
              <strong>{{ number(classGroups.lessons.length) }} 个班</strong>
              <OrgIcon v-if="classGroups.lessons.length" name="chevron-right" :size="17" />
            </button>
          </template>
          <p v-else class="org-overview-empty">当前范围内暂无班级。</p>
        </section>

        <section class="org-panel org-overview-panel org-overview-quota" aria-label="机构年度配额">
          <header>
            <h3>机构年度配额</h3>
            <button v-if="session.can('quota.read')" class="org-text-btn" @click="go('/quota', 'quota.read')">
              {{ teacher ? '查看可分配积分' : '查看配额管理' }}<OrgIcon name="chevron-right" :size="16" />
            </button>
          </header>
          <div class="org-overview-usage">
            <strong>{{ quotaPercent === null ? '未设置' : quotaPercent.toFixed(1) + '%' }}</strong>
            <span v-if="quotaPercent !== null">年度配额已使用</span>
            <progress
              v-if="quotaPercent !== null" :value="Math.min(100, quotaPercent)" max="100"
              :aria-valuetext="quotaPercent.toFixed(1) + '%'" aria-label="机构年度配额使用比例"
            />
          </div>
          <dl>
            <div><dt>年度额度</dt><dd>{{ number(data.pointsQuota) }}</dd></div>
            <div><dt>已使用</dt><dd>{{ number(data.pointsUsed) }}</dd></div>
            <div><dt>当前可用</dt><dd>{{ number(remaining) }}</dd></div>
          </dl>
          <p v-if="data.pointsUsed > data.pointsQuota" class="org-error">已使用积分超过当前年度额度，请联系机构管理员核对。</p>
          <p class="org-help">{{ teacher ? '机构整体额度。课堂发放使用教师个人可分配积分。' : '积分仅在本机构内分配，成员余额单独记录。' }}</p>
        </section>
      </div>

      <section id="org-learning-classes" class="org-panel org-overview-panel" aria-labelledby="org-learning-heading">
        <header>
          <h3 id="org-learning-heading" ref="classHeading" tabindex="-1">班级学习记录</h3>
          <button v-if="session.can('classes.read')" class="org-text-btn" @click="go('/courses', 'classes.read')">
            课程与班级<OrgIcon name="chevron-right" :size="16" />
          </button>
        </header>
        <div v-if="data.classActivity.length" class="org-overview-filters">
          <label class="org-search org-overview-search">
            <OrgIcon name="search" :size="18" />
            <input v-model="classQuery" type="search" aria-label="搜索班级" placeholder="班级名称或 ID" />
          </label>
          <select v-model="classFilter" class="org-select-inline" aria-label="按教学待办筛选班级">
            <option value="all">全部班级</option>
            <option value="reviews">有待点评作业</option>
            <option value="lessons">有学生且无可学课时</option>
          </select>
          <span role="status">共 {{ number(classes.length) }} 个班级</span>
        </div>
        <p v-if="data.classActivity.length" class="org-help">完成课时按各班级实际分配统计，跨班学生在平均课程完成率中只计一次。</p>
        <div v-if="visibleClasses.length" class="org-overview-table-wrap" role="region" aria-label="班级学习统计" tabindex="0">
          <table class="org-overview-table">
            <thead>
              <tr>
                <th scope="col">班级</th>
                <th scope="col">学生与作品</th>
                <th scope="col">学生活跃</th>
                <th scope="col">完成课时</th>
                <th scope="col">作业点评</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="row in visibleClasses" :key="row.classId">
                <th scope="row"><strong>{{ row.name }}</strong><small>{{ row.classId }}</small></th>
                <td>{{ number(row.studentCount) }} 位学生<small>{{ number(row.workCount) }} 部作品</small></td>
                <td>
                  近 7 天 {{ number(row.activeWeek) }} 人活跃
                  <small>最近活动 {{ date(row.lastActive) }}</small>
                </td>
                <td>
                  <template v-if="row.totalLessons">
                    <small class="org-overview-lesson-label" aria-hidden="true">完成课时</small>
                    <div class="org-overview-lessons">
                      <span>{{ number(row.completedLessons) }} / {{ number(row.totalLessons) }}</span>
                      <strong>{{ (row.completedLessons / row.totalLessons * 100).toFixed(1) }}%</strong>
                    </div>
                    <progress :value="row.completedLessons" :max="row.totalLessons" :aria-label="row.name + '完成课时'" />
                  </template>
                  <span v-else>{{ row.studentCount ? '未分配可学课时' : '暂无有效学生' }}</span>
                </td>
                <td>
                  <strong v-if="pendingReviews(row)" class="org-overview-pending">{{ number(pendingReviews(row)) }} 份待点评</strong>
                  <span v-else>{{ row.submittedAssignments ? '已全部点评' : '暂无作业提交' }}</span>
                  <small>作业提交 {{ number(row.submittedAssignments) }} · 已点评 {{ number(row.reviewedAssignments) }}</small>
                </td>
              </tr>
            </tbody>
          </table>
        </div>
        <div v-else class="org-overview-empty">
          <p v-if="!data.classActivity.length">当前范围内暂无班级学习记录。</p>
          <p v-else-if="classQuery.trim()">没有符合搜索的班级。</p>
          <p v-else>暂无符合此待办条件的班级。</p>
          <button v-if="classQuery || classFilter !== 'all'" class="org-text-btn" @click="showClasses('all')">清除筛选</button>
        </div>
        <nav v-if="classPages > 1" class="org-overview-pagination" aria-label="班级学习记录分页">
          <button class="org-secondary" :disabled="classPage <= 1" @click="goToPage(classPage - 1)">上一页</button>
          <span role="status">{{ classPage }} / {{ classPages }}</span>
          <button class="org-secondary" :disabled="classPage >= classPages" @click="goToPage(classPage + 1)">下一页</button>
        </nav>
      </section>

      <section class="org-panel org-overview-panel" aria-label="最近成员作品">
        <header>
          <h3>最近成员作品</h3>
          <button v-if="session.can('works.read')" class="org-text-btn" @click="go('/works', 'works.read')">
            查看校内作品<OrgIcon name="chevron-right" :size="16" />
          </button>
        </header>
        <div v-if="data.recentWorks.length" class="org-overview-works">
          <article v-for="work in data.recentWorks" :key="work.id">
            <img
              v-if="cover(work.coverUrl) && !imageErrors.includes(work.id)" v-media-src="cover(work.coverUrl)"
              :alt="work.title + '封面'" loading="lazy" @error="imageErrors.push(work.id)"
            />
            <span v-else class="org-cover-empty">{{ imageErrors.includes(work.id) ? '封面读取失败' : '暂无封面' }}</span>
            <div>
              <strong>{{ work.title }}</strong>
              <p>{{ work.ownerName || '未提供作者' }}<template v-if="work.pageCount != null"> · {{ number(work.pageCount) }} 页</template></p>
              <small>{{ date(work.updatedAt) }}</small>
              <button v-if="imageErrors.includes(work.id)" class="org-text-btn" @click="imageErrors = imageErrors.filter(id => id !== work.id)">
                重试封面
              </button>
            </div>
            <span class="org-overview-status" :data-status="work.status">{{ workLabels[work.status] || work.status }}</span>
          </article>
        </div>
        <p v-else class="org-overview-empty">当前范围内暂无成员作品。</p>
      </section>

      <nav v-if="session.can('members.write') || session.can('courses.read') || session.can('works.read')" class="org-overview-links" aria-label="机构常用操作">
        <RouterLink v-if="session.can('members.write')" to="/members"><OrgIcon name="users" />管理教师与学生</RouterLink>
        <RouterLink v-if="session.can('courses.read')" to="/courses"><OrgIcon name="courses" />查看课程与作业</RouterLink>
        <RouterLink v-if="session.can('works.read')" to="/works"><OrgIcon name="works" />查看校内作品</RouterLink>
      </nav>
    </template>
  </div>
</template>
