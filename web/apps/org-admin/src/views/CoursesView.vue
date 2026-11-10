<script setup lang="ts">
import { computed, onMounted, reactive, ref } from "vue";
import { formatApiError } from "@starpage/api-client";

import OrgIcon from "../components/OrgIcon.vue";
import OrgModal from "../components/OrgModal.vue";
import { api } from "../lib/api";
import { useOrgSession } from "../stores/session";
import { useOrgToast } from "../stores/toast";
import type { Assignment, AssignmentSubmission, ClassGroup, Course, MemberView, OrgTemplate, Work } from "../types";

const toast = useOrgToast();
const session = useOrgSession();
const classes = ref<ClassGroup[]>([]);
const courses = ref<Course[]>([]);
const templates = ref<OrgTemplate[]>([]);
const assignments = ref<Assignment[]>([]);
const members = ref<MemberView[]>([]);
const works = ref<Work[]>([]);
const loading = ref(true);
const activeTab = ref<"classes" | "courses" | "templates" | "assignments">("classes");
const classOpen = ref(false);
const assignmentOpen = ref(false);
const saving = ref(false);
const classForm = reactive({ name: "", grade: "三年级", teacherId: "", courseIds: [] as string[] });
const assignmentForm = reactive({ classId: "", courseId: "", title: "", description: "", dueAt: "" });
const courseOpen = ref(false);
const editingCourse = ref<Course | null>(null);
const templateOpen = ref(false);
const editingTemplate = ref<OrgTemplate | null>(null);
const usingTemplate = ref("");
const submissionsOpen = ref(false);
const submissionsLoading = ref(false);
const activeAssignment = ref<Assignment | null>(null);
const submissions = ref<AssignmentSubmission[]>([]);
const selectedSubmission = ref<AssignmentSubmission | null>(null);
const reviewForm = reactive({ score: 90, feedback: "" });
const reviewing = ref(false);
const courseForm = reactive({
  title: "", summary: "", grade: "三年级", category: "校本课程", level: "基础", status: "published", coverUrl: "",
  lessons: [] as Array<{ id: string; title: string; summary: string; durationMinutes: number; content: string }>,
});
const templateForm = reactive({
  title: "", type: "lesson-plan", grade: "三年级", subject: "语文", summary: "", content: "", tags: "", status: "published",
});
const teacherOptions = computed(() => members.value.filter((member) => member.member.role === "teacher"));

async function load() {
  loading.value = true;
  try {
    const [classData, courseData, templateData, assignmentData, memberData, workData] = await Promise.all([
      api.get<ClassGroup[]>("/api/org/v1/classes"),
      api.get<Course[]>("/api/org/v1/courses"),
      api.get<OrgTemplate[]>("/api/org/v1/templates", { status: "all" }),
      api.get<Assignment[]>("/api/org/v1/assignments"),
      api.get<MemberView[]>("/api/org/v1/members", { role: "teacher" }),
      api.get<Work[]>("/api/org/v1/works"),
    ]);
    classes.value = classData;
    courses.value = courseData;
    templates.value = templateData;
    assignments.value = assignmentData;
    members.value = memberData;
    works.value = workData;
  } catch (error) {
    toast.error(formatApiError(error));
  } finally {
    loading.value = false;
  }
}

function openClass() {
  Object.assign(classForm, { name: "", grade: "三年级", teacherId: teacherOptions.value[0]?.member.userId || "", courseIds: [] });
  classOpen.value = true;
}

async function createClass() {
  if (!classForm.name.trim()) {
    toast.error("请填写班级名称");
    return;
  }
  saving.value = true;
  try {
    await api.post("/api/org/v1/classes", classForm);
    toast.success("班级已创建");
    classOpen.value = false;
    await load();
  } catch (error) {
    toast.error(formatApiError(error));
  } finally {
    saving.value = false;
  }
}

function openAssignment(classID = "") {
  Object.assign(assignmentForm, {
    classId: classID || classes.value[0]?.id || "",
    courseId: courses.value[0]?.id || "",
    title: "",
    description: "",
    dueAt: new Date(Date.now() + 7 * 86400000).toISOString().slice(0, 10),
  });
  assignmentOpen.value = true;
}

async function createAssignment() {
  if (!assignmentForm.classId || !assignmentForm.title.trim()) {
    toast.error("请选择班级并填写作业标题");
    return;
  }
  saving.value = true;
  try {
    await api.post("/api/org/v1/assignments", {
      ...assignmentForm,
      dueAt: new Date(assignmentForm.dueAt).toISOString(),
    });
    toast.success("作业已发布到班级");
    assignmentOpen.value = false;
    await load();
  } catch (error) {
    toast.error(formatApiError(error));
  } finally {
    saving.value = false;
  }
}

function openCourse(course?: Course) {
  editingCourse.value = course || null;
  Object.assign(courseForm, course ? {
    title: course.title, summary: course.summary, grade: course.grade, category: course.category,
    level: course.level, status: course.status || "published", coverUrl: course.coverUrl,
    lessons: (course.lessons || []).map((lesson) => ({
      id: lesson.id, title: lesson.title, summary: lesson.summary,
      durationMinutes: lesson.durationMinutes, content: lesson.content,
    })),
  } : {
    title: "", summary: "", grade: "三年级", category: "校本课程", level: "基础",
    status: "published", coverUrl: "",
    lessons: [{ id: "", title: "", summary: "", durationMinutes: 40, content: "" }],
  });
  if (!courseForm.lessons.length) courseForm.lessons = [{ id: "", title: "", summary: "", durationMinutes: 40, content: "" }];
  courseOpen.value = true;
}

function addLesson() {
  courseForm.lessons.push({ id: "", title: "", summary: "", durationMinutes: 40, content: "" });
}

function removeLesson(index: number) {
  if (courseForm.lessons.length <= 1) return;
  courseForm.lessons.splice(index, 1);
}

async function saveCourse() {
  if (!courseForm.title.trim()) {
    toast.error("请填写课程标题");
    return;
  }
  saving.value = true;
  try {
    const payload = { ...courseForm, lessons: courseForm.lessons.filter((lesson) => lesson.title.trim()) };
    if (editingCourse.value) await api.patch(`/api/org/v1/courses/${editingCourse.value.id}`, payload);
    else await api.post("/api/org/v1/courses", payload);
    toast.success("校本课程已保存");
    courseOpen.value = false;
    await load();
  } catch (error) {
    toast.error(formatApiError(error));
  } finally {
    saving.value = false;
  }
}

function openTemplate(template?: OrgTemplate) {
  editingTemplate.value = template || null;
  Object.assign(templateForm, template ? {
    title: template.title, type: template.type, grade: template.grade, subject: template.subject,
    summary: template.summary, content: template.content, tags: template.tags.join("、"), status: template.status,
  } : {
    title: "", type: "lesson-plan", grade: "三年级", subject: "语文", summary: "", content: "", tags: "", status: "published",
  });
  templateOpen.value = true;
}

async function saveTemplate() {
  if (!templateForm.title.trim()) {
    toast.error("请填写模板标题");
    return;
  }
  saving.value = true;
  try {
    const payload = {
      ...templateForm,
      tags: templateForm.tags.split(/[、,，]/).map((tag) => tag.trim()).filter(Boolean),
    };
    if (editingTemplate.value) await api.patch(`/api/org/v1/templates/${editingTemplate.value.id}`, payload);
    else await api.post("/api/org/v1/templates", payload);
    toast.success("教学内容模板已保存");
    templateOpen.value = false;
    await load();
  } catch (error) {
    toast.error(formatApiError(error));
  } finally {
    saving.value = false;
  }
}

async function useTemplate(template: OrgTemplate) {
  if (usingTemplate.value) return;
  usingTemplate.value = template.id;
  try {
    const used = await api.post<OrgTemplate>(`/api/org/v1/templates/${template.id}/use`);
    template.usageCount = used.usageCount;
    try {
      await navigator.clipboard.writeText(template.content);
      toast.success(`模板已复制到剪贴板，使用次数 ${template.usageCount}`);
    } catch {
      toast.success(`模板已标记使用 ${template.usageCount} 次，请手动复制正文`);
    }
  } catch (error) {
    toast.error(formatApiError(error));
  } finally {
    usingTemplate.value = "";
  }
}

function templateTypeLabel(type: OrgTemplate["type"]) {
  return { "lesson-plan": "教学教案", activity: "课堂活动", worksheet: "学习单", rubric: "评价量表" }[type] || type;
}

function date(value?: string) {
  if (!value) return "—";
  return new Intl.DateTimeFormat("zh-CN", { month: "short", day: "numeric" }).format(new Date(value));
}

function dateTime(value?: string) {
  if (!value) return "—";
  return new Intl.DateTimeFormat("zh-CN", {
    month: "short", day: "numeric", hour: "2-digit", minute: "2-digit",
  }).format(new Date(value));
}

async function openSubmissions(assignment: Assignment) {
  activeAssignment.value = assignment;
  selectedSubmission.value = null;
  submissions.value = [];
  submissionsOpen.value = true;
  submissionsLoading.value = true;
  try {
    submissions.value = await api.get<AssignmentSubmission[]>(
      `/api/org/v1/assignments/${assignment.id}/submissions`,
    );
    if (submissions.value.length) selectSubmission(submissions.value[0]);
  } catch (error) {
    toast.error(formatApiError(error));
  } finally {
    submissionsLoading.value = false;
  }
}

function selectSubmission(submission: AssignmentSubmission) {
  selectedSubmission.value = submission;
  reviewForm.score = submission.score ?? 90;
  reviewForm.feedback = submission.feedback ?? "";
}

async function saveReview() {
  if (!selectedSubmission.value || reviewing.value) return;
  if (!reviewForm.feedback.trim()) {
    toast.error("请填写点评内容");
    return;
  }
  reviewing.value = true;
  try {
    const updated = await api.post<AssignmentSubmission>(
      `/api/org/v1/submissions/${selectedSubmission.value.id}/review`,
      { score: Number(reviewForm.score), feedback: reviewForm.feedback.trim() },
    );
    const index = submissions.value.findIndex((item) => item.id === updated.id);
    if (index >= 0) submissions.value[index] = updated;
    selectedSubmission.value = updated;
    if (activeAssignment.value) activeAssignment.value.submittedCount = submissions.value.length;
    toast.success("点评已保存并通知学生");
  } catch (error) {
    toast.error(formatApiError(error));
  } finally {
    reviewing.value = false;
  }
}

function submissionStatus(status: string) {
  return status === "reviewed" ? "已点评" : "待点评";
}

function workTitle(workID?: string) {
  if (!workID) return "未选择作品";
  return works.value.find((work) => work.id === workID)?.title || "作品已删除或不可见";
}

onMounted(load);
</script>

<template>
  <div class="org-courses-view">
    <div class="org-page-head"><div><p class="org-eyebrow">TEACHING & LEARNING</p><h2>课程与班级</h2><p>把课程分配到班级，发布作业，并复用学校自己的教学内容模板。</p></div><div class="org-head-actions"><button v-if="session.can('courses.write')" class="org-secondary" @click="openCourse()"><OrgIcon name="courses" :size="15" /> 新建校本课程</button><button v-if="session.can('courses.write')" class="org-secondary" @click="openTemplate()"><OrgIcon name="book" :size="15" /> 新建教学模板</button><button v-if="session.can('assignments.write')" class="org-secondary" @click="openAssignment()"><OrgIcon name="calendar" :size="15" /> 发布作业</button><button v-if="session.can('classes.write')" class="org-primary" @click="openClass"><OrgIcon name="plus" :size="15" /> 创建班级</button></div></div>
    <div class="org-tabs"><button :class="{ active: activeTab === 'classes' }" @click="activeTab = 'classes'">班级 <span>{{ classes.length }}</span></button><button :class="{ active: activeTab === 'courses' }" @click="activeTab = 'courses'">课程 <span>{{ courses.length }}</span></button><button :class="{ active: activeTab === 'templates' }" @click="activeTab = 'templates'">教学模板 <span>{{ templates.length }}</span></button><button :class="{ active: activeTab === 'assignments' }" @click="activeTab = 'assignments'">作业 <span>{{ assignments.length }}</span></button></div>
    <div v-if="loading" class="org-panel"><div class="org-table-loading"><div v-for="i in 5" :key="i" class="skeleton" /></div></div>
    <div v-else-if="activeTab === 'classes'" class="org-class-grid">
      <article v-for="classItem in classes" :key="classItem.id" class="org-class-card"><div class="org-class-card-head"><span class="org-class-seal">{{ classItem.grade.slice(0, 1) }}</span><div><span>{{ classItem.grade }}</span><h3>{{ classItem.name }}</h3></div><span class="org-status approved">{{ classItem.studentCount }} 人</span></div><div class="org-class-teacher"><span class="org-avatar small">{{ classItem.teacherName.slice(0, 1) }}</span><div><strong>{{ classItem.teacherName || "未分配教师" }}</strong><small>班级教师</small></div></div><div class="org-class-course-tags"><span v-for="courseID in classItem.courseIds" :key="courseID">{{ courses.find((course) => course.id === courseID)?.title || "课程" }}</span><small v-if="!classItem.courseIds.length">暂未分配课程</small></div><div class="org-class-card-foot"><span>创建于 {{ date(classItem.createdAt) }}</span><button @click="openAssignment(classItem.id)">发布作业 <OrgIcon name="chevron-right" :size="13" /></button></div></article>
      <button v-if="!classes.length && session.can('classes.write')" class="org-add-class-card" @click="openClass"><OrgIcon name="plus" :size="22" /><strong>创建第一个班级</strong><small>添加班级后即可分配教师与课程</small></button>
    </div>
    <div v-else-if="activeTab === 'courses'" class="org-course-grid">
      <article v-for="course in courses" :key="course.id" class="org-course-card"><div class="org-course-cover" :style="{ backgroundImage: `url(${course.coverUrl})` }"><span>{{ course.category }}</span></div><div><div class="org-course-meta"><span>{{ course.grade }}</span><span>{{ course.lessonCount }} 课时</span><span>{{ course.status === 'published' ? '已发布' : course.status === 'draft' ? '草稿' : '已归档' }}</span></div><h3>{{ course.title }}</h3><p>{{ course.summary }}</p><div class="org-course-teacher"><strong>{{ course.teacherName }}</strong><button class="org-text-btn" @click="openCourse(course)">编辑</button></div></div></article>
      <div v-if="!courses.length" class="org-empty"><OrgIcon name="courses" :size="26" /><strong>还没有校本课程</strong><p>从“新建校本课程”开始搭建学校自己的课程库。</p></div>
    </div>
    <div v-else-if="activeTab === 'templates'" class="org-template-grid">
      <article v-for="template in templates" :key="template.id" class="org-template-card">
        <header><span class="org-template-type">{{ templateTypeLabel(template.type) }}</span><span class="org-status" :class="template.status === 'published' ? 'approved' : 'draft'">{{ template.status === "published" ? "已发布" : template.status === "draft" ? "草稿" : "已归档" }}</span></header>
        <h3>{{ template.title }}</h3>
        <p>{{ template.summary || "暂无模板说明" }}</p>
        <div class="org-template-meta"><span>{{ template.grade }}</span><span>{{ template.subject }}</span><span>已使用 {{ template.usageCount }} 次</span></div>
        <div class="org-template-tags"><span v-for="tag in template.tags" :key="tag">{{ tag }}</span></div>
        <footer><small>{{ template.createdBy }} · {{ date(template.updatedAt) }}</small><div><button v-if="template.status === 'published'" class="org-text-btn" :disabled="usingTemplate === template.id" @click="useTemplate(template)">{{ usingTemplate === template.id ? "处理中…" : "使用并复制" }}</button><button v-if="session.can('courses.write')" class="org-text-btn" @click="openTemplate(template)">编辑</button></div></footer>
      </article>
      <div v-if="!templates.length" class="org-empty org-template-empty"><OrgIcon name="book" :size="26" /><strong>还没有教学内容模板</strong><p>把常用教案、学习单和评价量表沉淀下来，供全校教师复用。</p><button v-if="session.can('courses.write')" class="org-primary" @click="openTemplate()">创建第一个模板</button></div>
    </div>
    <section v-else class="org-panel">
      <div v-if="assignments.length" class="org-table-wrap"><table class="org-table"><thead><tr><th>作业</th><th>班级</th><th>课程</th><th>截止时间</th><th>提交进度</th><th>状态</th><th>操作</th></tr></thead><tbody><tr v-for="assignment in assignments" :key="assignment.id"><td><strong>{{ assignment.title }}</strong><small class="org-table-sub">{{ assignment.description }}</small></td><td>{{ classes.find((item) => item.id === assignment.classId)?.name }}</td><td>{{ courses.find((item) => item.id === assignment.courseId)?.title || "自主创作" }}</td><td>{{ date(assignment.dueAt) }}</td><td><div class="org-submission"><span><i :style="{ width: `${assignment.totalCount ? (assignment.submittedCount / assignment.totalCount) * 100 : 0}%` }" /></span><small>{{ assignment.submittedCount }} / {{ assignment.totalCount }}</small></div></td><td><span class="org-status" :class="assignment.status">{{ assignment.status === "active" ? "进行中" : assignment.status }}</span></td><td><button class="org-text-btn" @click="openSubmissions(assignment)">查看提交</button></td></tr></tbody></table></div>
      <div v-else class="org-empty"><OrgIcon name="calendar" :size="26" /><strong>还没有作业</strong><p>创建班级后，可以把课程变成一份具体的创作任务。</p><button class="org-primary" @click="openAssignment()">发布第一份作业</button></div>
    </section>

    <OrgModal :open="classOpen" title="创建班级" subtitle="NEW CLASS" width="560px" @close="classOpen = false">
      <div class="org-form-grid"><label class="org-field"><span>班级名称</span><input v-model="classForm.name" placeholder="例如：三年级 · 星光班" /></label><label class="org-field"><span>年级</span><select v-model="classForm.grade"><option>一年级</option><option>二年级</option><option>三年级</option><option>四年级</option><option>五年级</option><option>六年级</option><option>初中</option></select></label><label class="org-field full"><span>班级教师</span><select v-model="classForm.teacherId"><option value="">暂不分配</option><option v-for="teacher in teacherOptions" :key="teacher.member.userId" :value="teacher.member.userId">{{ teacher.user.nickname }}</option></select></label><label class="org-field full"><span>分配课程</span><div class="org-checklist"><label v-for="course in courses" :key="course.id"><input v-model="classForm.courseIds" type="checkbox" :value="course.id" />{{ course.title }}</label><small v-if="!courses.length">暂无可分配课程</small></div></label></div>
      <template #footer><button class="org-secondary" @click="classOpen = false">取消</button><button class="org-primary" :disabled="saving" @click="createClass">{{ saving ? "创建中…" : "创建班级" }}</button></template>
    </OrgModal>

    <OrgModal :open="assignmentOpen" title="发布作业" subtitle="NEW ASSIGNMENT" width="600px" @close="assignmentOpen = false">
      <div class="org-form-grid"><label class="org-field"><span>目标班级</span><select v-model="assignmentForm.classId"><option value="">请选择班级</option><option v-for="classItem in classes" :key="classItem.id" :value="classItem.id">{{ classItem.name }}</option></select></label><label class="org-field"><span>关联课程</span><select v-model="assignmentForm.courseId"><option value="">自主创作</option><option v-for="course in courses" :key="course.id" :value="course.id">{{ course.title }}</option></select></label><label class="org-field full"><span>作业标题</span><input v-model="assignmentForm.title" placeholder="例如：我的家乡故事 · 6 页绘本" /></label><label class="org-field full"><span>作业说明</span><textarea v-model="assignmentForm.description" rows="4" placeholder="告诉学生需要完成什么、提交哪些内容。" /></label><label class="org-field"><span>截止日期</span><input v-model="assignmentForm.dueAt" type="date" /></label></div>
      <template #footer><button class="org-secondary" @click="assignmentOpen = false">取消</button><button class="org-primary" :disabled="saving" @click="createAssignment">发布作业</button></template>
    </OrgModal>
    <OrgModal :open="courseOpen" :title="editingCourse ? '编辑校本课程' : '新建校本课程'" subtitle="SCHOOL COURSE LIBRARY" width="720px" @close="courseOpen = false">
      <div class="org-form-grid"><label class="org-field full"><span>课程标题</span><input v-model="courseForm.title" maxlength="80" /></label><label class="org-field full"><span>课程简介</span><textarea v-model="courseForm.summary" rows="3" maxlength="400" /></label><label class="org-field"><span>年级</span><input v-model="courseForm.grade" maxlength="40" /></label><label class="org-field"><span>分类</span><input v-model="courseForm.category" maxlength="40" /></label><label class="org-field"><span>难度</span><input v-model="courseForm.level" maxlength="40" /></label><label class="org-field"><span>状态</span><select v-model="courseForm.status"><option value="draft">草稿</option><option value="published">已发布</option><option value="archived">已归档</option></select></label></div>
      <div class="org-lesson-editor"><div class="org-panel-head compact"><div><p class="org-eyebrow">LESSONS</p><h3>课时大纲</h3></div><button class="org-text-btn" @click="addLesson">添加课时</button></div><div v-for="(lesson, index) in courseForm.lessons" :key="index" class="org-lesson-row"><span>{{ index + 1 }}</span><div><input v-model="lesson.title" placeholder="课时标题" /><input v-model="lesson.summary" placeholder="课时简介" /></div><label><input v-model.number="lesson.durationMinutes" type="number" min="0" /> 分钟</label><button class="org-text-btn danger" :disabled="courseForm.lessons.length <= 1" @click="removeLesson(index)">删除</button></div></div>
      <div class="org-note">保存后课程会出现在本机构的课程库，并可分配给班级。课程不会自动发布到公共站。</div>
      <template #footer><button class="org-secondary" @click="courseOpen = false">取消</button><button class="org-primary" :disabled="saving" @click="saveCourse">{{ saving ? "保存中…" : "保存课程" }}</button></template>
    </OrgModal>

    <OrgModal :open="templateOpen" :title="editingTemplate ? '编辑教学内容模板' : '新建教学内容模板'" subtitle="TEACHING TEMPLATE LIBRARY" width="680px" @close="templateOpen = false">
      <div class="org-form-grid"><label class="org-field full"><span>模板标题</span><input v-model="templateForm.title" maxlength="80" /></label><label class="org-field"><span>模板类型</span><select v-model="templateForm.type"><option value="lesson-plan">教学教案</option><option value="activity">课堂活动</option><option value="worksheet">学习单</option><option value="rubric">评价量表</option></select></label><label class="org-field"><span>状态</span><select v-model="templateForm.status"><option value="draft">草稿</option><option value="published">发布给教师</option><option value="archived">已归档</option></select></label><label class="org-field"><span>适用年级</span><input v-model="templateForm.grade" maxlength="40" /></label><label class="org-field"><span>学科</span><input v-model="templateForm.subject" maxlength="40" /></label><label class="org-field full"><span>模板说明</span><textarea v-model="templateForm.summary" rows="2" maxlength="400" /></label><label class="org-field full"><span>模板正文</span><textarea v-model="templateForm.content" rows="9" maxlength="8000" placeholder="填写可直接复用的教学步骤、学习任务或评价维度。" /></label><label class="org-field full"><span>标签 <small>用逗号分隔</small></span><input v-model="templateForm.tags" maxlength="200" /></label></div>
      <div class="org-note">模板严格归属于当前学校租户；发布后教师可复制正文并记录使用次数，不会自动发布到公共站。</div>
      <template #footer><button class="org-secondary" @click="templateOpen = false">取消</button><button class="org-primary" :disabled="saving" @click="saveTemplate">{{ saving ? "保存中…" : "保存模板" }}</button></template>
    </OrgModal>

    <OrgModal :open="submissionsOpen" :title="activeAssignment?.title || '作业提交'" subtitle="SUBMISSIONS & FEEDBACK" width="920px" @close="submissionsOpen = false">
      <div v-if="submissionsLoading" class="org-table-loading"><div v-for="i in 4" :key="i" class="skeleton" /></div>
      <div v-else-if="!submissions.length" class="org-empty org-submissions-empty"><OrgIcon name="courses" :size="26" /><strong>还没有学生提交</strong><p>学生提交作品或说明后，会在这里进入点评队列。</p></div>
      <div v-else class="org-review-layout">
        <aside class="org-submission-list">
          <div class="org-submission-list-head"><strong>提交名单</strong><span>{{ submissions.length }} 人</span></div>
          <button v-for="submission in submissions" :key="submission.id" :class="{ active: selectedSubmission?.id === submission.id }" @click="selectSubmission(submission)">
            <span class="org-avatar small">{{ submission.studentName.slice(0, 1) }}</span>
            <span><strong>{{ submission.studentName }}</strong><small>{{ dateTime(submission.submittedAt) }} · {{ submissionStatus(submission.status) }}</small></span>
            <span v-if="submission.status === 'reviewed'" class="org-review-score">{{ submission.score }}</span>
            <span v-else class="org-review-dot" />
          </button>
        </aside>
        <section v-if="selectedSubmission" class="org-review-panel">
          <header>
            <div><p class="org-eyebrow">SUBMISSION DETAIL</p><h3>{{ selectedSubmission.studentName }} 的提交</h3></div>
            <span class="org-status" :class="selectedSubmission.status === 'reviewed' ? 'approved' : 'pending'">{{ submissionStatus(selectedSubmission.status) }}</span>
          </header>
          <div class="org-review-content">
            <div class="org-review-work"><OrgIcon name="courses" :size="15" /><span>{{ workTitle(selectedSubmission.workId) }}</span><small>提交于 {{ dateTime(selectedSubmission.submittedAt) }}</small></div>
            <p>{{ selectedSubmission.content || "学生没有填写补充说明。" }}</p>
          </div>
          <form class="org-review-form" @submit.prevent="saveReview">
            <label class="org-field"><span>评分</span><input v-model.number="reviewForm.score" type="number" min="0" max="100" required /></label>
            <label class="org-field full"><span>教师点评</span><textarea v-model="reviewForm.feedback" rows="5" maxlength="1000" required placeholder="指出故事、画面或表达上的具体亮点，并给出可执行的修改建议。" /></label>
            <div v-if="selectedSubmission.reviewedAt" class="org-note">上次点评：{{ selectedSubmission.reviewedBy }} · {{ dateTime(selectedSubmission.reviewedAt) }}</div>
            <div class="org-review-actions"><button type="button" class="org-secondary" @click="submissionsOpen = false">关闭</button><button class="org-primary" :disabled="reviewing">{{ reviewing ? "保存中…" : selectedSubmission.status === "reviewed" ? "更新点评" : "提交点评" }}</button></div>
          </form>
        </section>
      </div>
    </OrgModal>
  </div>
</template>

<style scoped>
.org-submissions-empty { min-height: 220px; border: 0; }
.org-review-layout { display: grid; grid-template-columns: 250px minmax(0, 1fr); min-height: 380px; margin: -19px -22px; }
.org-submission-list { display: flex; flex-direction: column; overflow-y: auto; border-right: 1px solid var(--org-line); background: #fbfcfa; }
.org-submission-list-head { display: flex; align-items: center; justify-content: space-between; padding: 15px 15px 10px; border-bottom: 1px solid var(--org-line); }
.org-submission-list-head strong { font-size: 9px; }
.org-submission-list-head span { color: var(--org-muted); font-size: 7px; }
.org-submission-list > button { display: flex; align-items: center; gap: 8px; padding: 11px 13px; border: 0; border-bottom: 1px solid #eff2ee; color: var(--org-ink); background: transparent; text-align: left; cursor: pointer; }
.org-submission-list > button:hover { background: #f2f6f1; }
.org-submission-list > button.active { background: #eaf2ec; box-shadow: inset 3px 0 var(--org-green); }
.org-submission-list > button > span:nth-child(2) { flex: 1; display: grid; gap: 3px; min-width: 0; }
.org-submission-list > button strong { overflow: hidden; font-size: 8px; text-overflow: ellipsis; white-space: nowrap; }
.org-submission-list > button small { color: var(--org-muted); font-size: 7px; }
.org-review-score { width: 25px; height: 25px; display: grid; place-items: center; border-radius: 50%; color: #34734f; background: #e1f1e7; font-family: "Noto Serif SC",serif; font-size: 9px; font-weight: 600; }
.org-review-dot { width: 7px; height: 7px; border-radius: 50%; background: #b79a67; }
.org-review-panel { padding: 19px 22px; }
.org-review-panel > header { display: flex; align-items: flex-start; justify-content: space-between; gap: 15px; margin-bottom: 14px; }
.org-review-panel > header p { margin: 0 0 4px; }
.org-review-panel > header h3 { margin: 0; font-family: "Noto Serif SC",serif; font-size: 18px; font-weight: 600; }
.org-review-content { display: grid; gap: 9px; margin-bottom: 15px; padding: 12px 13px; border-radius: 9px; background: #f8faf7; }
.org-review-work { display: flex; align-items: center; gap: 6px; color: var(--org-green); font-size: 8px; font-weight: 600; }
.org-review-work small { margin-left: auto; color: var(--org-muted); font-size: 7px; font-weight: 400; }
.org-review-content > p { margin: 0; color: #526059; font-size: 9px; line-height: 1.7; white-space: pre-wrap; }
.org-review-form .org-field { margin-bottom: 11px; }
.org-review-form .org-field:first-child { max-width: 130px; }
.org-review-actions { display: flex; justify-content: flex-end; gap: 7px; margin-top: 12px; }
.org-template-grid { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: 13px; }
.org-template-card { display: flex; flex-direction: column; min-height: 230px; padding: 16px; border: 1px solid var(--org-line); border-radius: 12px; background: #fff; box-shadow: 0 4px 15px rgba(34,50,39,.035); }
.org-template-card header { display: flex; align-items: center; justify-content: space-between; gap: 8px; }
.org-template-type { padding: 4px 8px; border-radius: 999px; color: #4d6d59; background: #edf4ef; font-size: 7px; font-weight: 600; letter-spacing: .04em; }
.org-template-card h3 { margin: 12px 0 6px; font-family: "Noto Serif SC",serif; font-size: 16px; font-weight: 600; }
.org-template-card > p { flex: 1; margin: 0 0 10px; color: var(--org-muted); font-size: 8px; line-height: 1.7; }
.org-template-meta { display: flex; flex-wrap: wrap; gap: 5px 10px; color: #6b756e; font-size: 7px; }
.org-template-tags { display: flex; flex-wrap: wrap; gap: 4px; margin-top: 9px; }
.org-template-tags span { padding: 3px 6px; border: 1px solid #e3ebe4; border-radius: 5px; color: #66756b; background: #f8fbf8; font-size: 7px; }
.org-template-card footer { display: flex; align-items: center; justify-content: space-between; gap: 8px; margin-top: 13px; padding-top: 10px; border-top: 1px solid #edf1ed; }
.org-template-card footer small { color: var(--org-muted); font-size: 7px; }
.org-template-card footer > div { display: flex; gap: 7px; }
.org-template-empty { grid-column: 1 / -1; }
@media (max-width: 980px) {
  .org-template-grid { grid-template-columns: 1fr 1fr; }
}
@media (max-width: 760px) {
  .org-template-grid { grid-template-columns: 1fr; }
  .org-review-layout { grid-template-columns: 1fr; margin: -19px -22px; }
  .org-submission-list { max-height: 200px; border-right: 0; border-bottom: 1px solid var(--org-line); }
  .org-review-panel { padding: 17px; }
}
</style>
