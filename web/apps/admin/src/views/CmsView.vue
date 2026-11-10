<script setup lang="ts">
import { computed, nextTick, onMounted, reactive, ref } from "vue";
import { formatApiError } from "@starpage/api-client";

import AdminIcon from "../components/AdminIcon.vue";
import AdminModal from "../components/AdminModal.vue";
import { API_BASE_URL, TOKEN_KEY, api } from "../lib/api";
import { useAdminSession } from "../stores/session";
import { useToast } from "../stores/toast";
import type { Activity, ActivitySignup, ActivitySubmission, AdminTag, Article, Banner, FAQ, Feedback, Notice, Topic, Work } from "../types";

const session = useAdminSession();
const toast = useToast();
const activeTab = ref<"articles" | "activities" | "series" | "topics" | "tags" | "banners" | "notices" | "faqs" | "feedback">("articles");
const articles = ref<Article[]>([]);
const activities = ref<Activity[]>([]);
const adminSeries = ref<Array<{ series: { id: string; title: string; description: string; status: string; featured: boolean; sort?: number; tags: string[]; updatedAt: string }; published: number; drafts: number }>>([]);
const seriesEditOpen = ref(false);
const editingSeries = ref<(typeof adminSeries.value)[number] | null>(null);
const seriesForm = reactive({ title: "", description: "", tags: "", status: "draft", featured: false, sort: 0 });
const banners = ref<Banner[]>([]);
const topics = ref<Topic[]>([]);
const tags = ref<AdminTag[]>([]);
const topicWorks = ref<Work[]>([]);
const topicOpen = ref(false);
const topicForm = reactive({ id: "", title: "", description: "", coverUrl: "", workIds: [] as string[], sort: 1, enabled: true });
const topicTagID = ref("");
const tagOpen = ref(false);
const tagForm = reactive({ id: "", name: "", category: "主题", color: "#6D4C91", enabled: true, sort: 0 });
const notices = ref<Notice[]>([]);
const faqs = ref<FAQ[]>([]);
const feedbacks = ref<Feedback[]>([]);
const loading = ref(true);
const articleOpen = ref(false);
const activityOpen = ref(false);
const bannerOpen = ref(false);
const noticeOpen = ref(false);
const faqOpen = ref(false);
const feedbackOpen = ref(false);
const saving = ref(false);
const selectedFeedback = ref<Feedback | null>(null);
const feedbackArchiveStatus = ref("all");
const archivingFeedback = ref(false);
const signupOpen = ref(false);
const signupActivity = ref<Activity | null>(null);
const signups = ref<ActivitySignup[]>([]);
const signupStatus = ref("all");
const signupLoading = ref(false);
const reviewingSignupID = ref("");
const competitionOpen = ref(false);
const competitionActivity = ref<Activity | null>(null);
const competitionSubmissions = ref<ActivitySubmission[]>([]);
const competitionStatus = ref("all");
const competitionLoading = ref(false);
const reviewingCompetitionID = ref("");
const scoringSubmission = ref<ActivitySubmission | null>(null);
const competitionScore = reactive({ score: 90, comment: "" });
const savingCompetitionScore = ref(false);
const articleForm = reactive({ id: "", type: "blog", title: "", slug: "", summary: "", content: "", coverUrl: "", tagsText: "", status: "draft", seoKeywords: "", scheduledAt: "" });
const articleEditorMode = ref<"edit" | "preview">("edit");
const articleEditorRef = ref<HTMLElement | null>(null);
const activityForm = reactive({ id: "", title: "", level: "校级", kind: "活动", summary: "", content: "", coverUrl: "", location: "", startAt: "", endAt: "", capacity: 100, status: "draft", featured: false, allowSubmissions: false, judgingCriteria: "" });
const bannerForm = reactive({ id: "", title: "", subtitle: "", imageUrl: "", link: "", placement: "home-hero", sort: 1, enabled: true });
const noticeForm = reactive({ id: "", title: "", body: "", level: "info", link: "" });
const faqForm = reactive({ id: "", category: "会员", question: "", answer: "", sort: 1 });
const replyText = ref("");

async function load() {
  loading.value = true;
  try {
    const [articleData, activityData, feedbackData, bannerData, noticeData, faqData, seriesData, topicData, tagData, workData] = await Promise.all([
      api.get<Article[]>("/api/admin/v1/cms/articles"),
      api.get<Activity[]>("/api/admin/v1/activities"),
      api.get<Feedback[]>("/api/admin/v1/feedback"),
      api.get<Banner[]>("/api/admin/v1/banners"),
      api.get<Notice[]>("/api/admin/v1/notices"),
      api.get<FAQ[]>("/api/admin/v1/faqs"),
      api.get<typeof adminSeries.value>("/api/admin/v1/series"),
      api.get<Topic[]>("/api/admin/v1/topics"),
      api.get<AdminTag[]>("/api/admin/v1/tags"),
      api.get<Work[]>("/api/admin/v1/works"),
    ]);
    adminSeries.value = seriesData;
    articles.value = articleData;
    activities.value = activityData;
    feedbacks.value = feedbackData;
    banners.value = bannerData;
    topics.value = topicData;
    tags.value = tagData;
    topicWorks.value = workData;
    notices.value = noticeData;
    faqs.value = faqData;
  } catch (error) {
    toast.error(formatApiError(error));
  } finally {
    loading.value = false;
  }
}

function openArticle(article?: Article) {
  Object.assign(articleForm, article ? {
    id: article.id,
    type: article.type,
    title: article.title,
    slug: article.slug,
    summary: article.summary,
    content: article.content,
    coverUrl: article.coverUrl,
    tagsText: article.tags.join("、"),
    status: article.status,
    seoKeywords: article.seoKeywords || "",
    scheduledAt: article.scheduledAt ? new Date(article.scheduledAt).toISOString().slice(0, 16) : "",
  } : {
    id: "", type: "blog", title: "", slug: "", summary: "", content: "", coverUrl: "", tagsText: "", status: "draft", seoKeywords: "", scheduledAt: "",
  });
  articleEditorMode.value = "edit";
  articleOpen.value = true;
  void nextTick(() => {
    if (articleEditorRef.value) articleEditorRef.value.innerHTML = articleForm.content;
  });
}

async function saveArticle() {
  if (!articleForm.title.trim()) {
    toast.error("请填写文章标题");
    return;
  }
  syncArticleEditor();
  saving.value = true;
  try {
    const body = {
      id: articleForm.id,
      type: articleForm.type,
      title: articleForm.title,
      slug: articleForm.slug,
      summary: articleForm.summary,
      content: articleForm.content,
      coverUrl: articleForm.coverUrl,
      tags: articleForm.tagsText.split(/[、,，]/).map((item) => item.trim()).filter(Boolean),
      status: articleForm.status,
      seoKeywords: articleForm.seoKeywords,
      scheduledAt: articleForm.scheduledAt ? new Date(articleForm.scheduledAt).toISOString() : undefined,
    };
    if (articleForm.id) await api.patch(`/api/admin/v1/cms/articles/${articleForm.id}`, body);
    else await api.post("/api/admin/v1/cms/articles", body);
    toast.success("内容已保存");
    articleOpen.value = false;
    await load();
  } catch (error) {
    toast.error(formatApiError(error));
  } finally {
    saving.value = false;
  }
}

function syncArticleEditor() {
  if (articleEditorMode.value === "edit" && articleEditorRef.value) {
    articleForm.content = articleEditorRef.value.innerHTML;
  }
}

function setArticleEditorMode(mode: "edit" | "preview") {
  syncArticleEditor();
  articleEditorMode.value = mode;
  if (mode === "edit") {
    void nextTick(() => {
      if (articleEditorRef.value) articleEditorRef.value.innerHTML = articleForm.content;
    });
  }
}

function escapeHTML(value: string) {
  return value.replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;").replace(/"/g, "&quot;");
}

function execEditor(command: string, value = "") {
  if (articleEditorMode.value !== "edit") {
    setArticleEditorMode("edit");
    void nextTick(() => {
      articleEditorRef.value?.focus();
      document.execCommand(command, false, value);
      syncArticleEditor();
    });
    return;
  }
  document.execCommand(command, false, value);
  syncArticleEditor();
  articleEditorRef.value?.focus();
}

function insertArticleLink() {
  const url = window.prompt("链接地址（支持 https://、站内 / 路径与 mailto:）", "https://");
  if (!url) return;
  if (!/^(https?:\/\/|\/|#|mailto:)/i.test(url.trim())) {
    toast.error("链接必须以 https://、/、# 或 mailto: 开头");
    return;
  }
  execEditor("createLink", url.trim());
}

function insertArticleImage() {
  const url = window.prompt("图片地址", "https://");
  if (!url) return;
  if (!/^(https?:\/\/|\/)/i.test(url.trim())) {
    toast.error("图片地址必须是 https:// 或站内路径");
    return;
  }
  const alt = window.prompt("图片说明（用于无障碍与 SEO）", "") || "";
  execEditor("insertHTML", `<figure><img src="${escapeHTML(url.trim())}" alt="${escapeHTML(alt)}" loading="lazy" /><figcaption>${escapeHTML(alt)}</figcaption></figure>`);
}

function insertArticleVideo() {
  const url = window.prompt("视频地址（MP4 / WebM）", "https://");
  if (!url) return;
  if (!/^(https?:\/\/|\/)/i.test(url.trim())) {
    toast.error("视频地址必须是 https:// 或站内路径");
    return;
  }
  execEditor("insertHTML", `<video src="${escapeHTML(url.trim())}" controls playsinline preload="metadata"></video>`);
}

const articlePreviewSRC = computed(() => `<!doctype html><html lang="zh-CN"><head><meta charset="utf-8"><style>
body{margin:0;padding:28px;color:#342b3d;font-family:"Noto Serif SC","Songti SC",serif;line-height:1.85;background:#fffdf9}
h1,h2,h3{line-height:1.35}img,video{display:block;max-width:100%;height:auto;margin:16px auto;border-radius:8px}
figure{margin:20px 0;text-align:center}figcaption{color:#8a8192;font-size:12px}
a{color:#7656a8}blockquote{margin:18px 0;padding:8px 16px;border-left:3px solid #c9b7dd;color:#65586f;background:#faf7fd}
</style></head><body>${articleForm.content || "<p>预览会显示在这里。</p>"}</body></html>`);

async function reviewArticle(article: Article, action: "approve" | "reject") {
  if (!session.can("cms.review")) return;
  let note = article.reviewNote || "";
  if (action === "reject") {
    note = window.prompt("驳回原因（会写入审计与文章记录）", note) || "";
    if (!note.trim()) {
      toast.error("驳回时需要填写原因");
      return;
    }
  } else if (!note) {
    note = "内容审核通过";
  }
  try {
    await api.post(`/api/admin/v1/cms/articles/${article.id}/review`, { action, note });
    toast.success(action === "approve" ? "文章已审核发布" : "文章已驳回");
    await load();
  } catch (error) {
    toast.error(formatApiError(error));
  }
}

function openActivity(activity?: Activity) {
  Object.assign(activityForm, activity ? {
    id: activity.id,
    title: activity.title,
    level: activity.level,
    kind: activity.kind,
    summary: activity.summary,
    content: activity.content,
    coverUrl: activity.coverUrl,
    location: activity.location,
    startAt: activity.startAt?.slice(0, 10) || "",
    endAt: activity.endAt?.slice(0, 10) || "",
    capacity: activity.capacity,
    status: activity.status,
    featured: activity.featured,
    allowSubmissions: activity.allowSubmissions,
    judgingCriteria: activity.judgingCriteria || "",
  } : {
    id: "", title: "", level: "校级", kind: "活动", summary: "", content: "", coverUrl: "", location: "", startAt: "", endAt: "", capacity: 100, status: "draft", featured: false, allowSubmissions: false, judgingCriteria: "",
  });
  activityOpen.value = true;
}

async function saveActivity() {
  if (!activityForm.title.trim()) {
    toast.error("请填写活动标题");
    return;
  }
  saving.value = true;
  try {
    const body = {
      ...activityForm,
      startAt: activityForm.startAt ? new Date(activityForm.startAt).toISOString() : undefined,
      endAt: activityForm.endAt ? new Date(activityForm.endAt).toISOString() : undefined,
    };
    if (activityForm.id) await api.patch(`/api/admin/v1/activities/${activityForm.id}`, body);
    else await api.post("/api/admin/v1/activities", body);
    toast.success("活动已保存");
    activityOpen.value = false;
    await load();
  } catch (error) {
    toast.error(formatApiError(error));
  } finally {
    saving.value = false;
  }
}

function openFeedback(feedback: Feedback) {
  selectedFeedback.value = feedback;
  replyText.value = feedback.reply || "";
  feedbackOpen.value = true;
}

function openSeries(item: (typeof adminSeries.value)[number]) {
  editingSeries.value = item;
  seriesForm.title = item.series.title;
  seriesForm.description = item.series.description;
  seriesForm.tags = (item.series.tags || []).join("、");
  seriesForm.status = item.series.status;
  seriesForm.featured = item.series.featured;
  seriesForm.sort = item.series.sort || 0;
  seriesEditOpen.value = true;
}

async function saveSeriesEdit() {
  if (!editingSeries.value) return;
  saving.value = true;
  try {
    await api.patch(`/api/admin/v1/series/${editingSeries.value.series.id}`, {
      title: seriesForm.title,
      description: seriesForm.description,
      tags: seriesForm.tags.split(/[、,，]/).map((item) => item.trim()).filter(Boolean),
      status: seriesForm.status,
      featured: seriesForm.featured,
      sort: seriesForm.sort,
    });
    toast.success("系列已更新");
    seriesEditOpen.value = false;
    await load();
  } catch (error) {
    toast.error(formatApiError(error));
  } finally {
    saving.value = false;
  }
}

function openBanner(banner?: Banner) {
  Object.assign(bannerForm, banner ? {
    id: banner.id,
    title: banner.title,
    subtitle: banner.subtitle,
    imageUrl: banner.imageUrl,
    link: banner.link,
    placement: banner.placement || "home-hero",
    sort: banner.sort,
    enabled: banner.enabled,
  } : {
    id: "", title: "", subtitle: "", imageUrl: "", link: "", placement: "home-hero", sort: 1, enabled: true,
  });
  bannerOpen.value = true;
}

function openTopic(topic?: Topic) {
  Object.assign(topicForm, topic ? {
    id: topic.id, title: topic.title, description: topic.description, coverUrl: topic.coverUrl,
    workIds: [...topic.workIds], sort: topic.sort, enabled: topic.enabled,
  } : {
    id: "", title: "", description: "", coverUrl: "", workIds: [], sort: 1, enabled: true,
  });
  topicTagID.value = "";
  topicOpen.value = true;
}

function toggleTopicWork(workID: string) {
  topicForm.workIds = topicForm.workIds.includes(workID)
    ? topicForm.workIds.filter((id) => id !== workID)
    : [...topicForm.workIds, workID];
}

async function saveTopic() {
  if (!topicForm.title.trim() || topicForm.workIds.length === 0) {
    toast.error("请填写专题标题并至少选择一部作品");
    return;
  }
  saving.value = true;
  try {
    if (topicForm.id) await api.patch(`/api/admin/v1/topics/${topicForm.id}`, topicForm);
    else await api.post("/api/admin/v1/topics", topicForm);
    toast.success("专题已保存");
    topicOpen.value = false;
    await load();
  } catch (error) {
    toast.error(formatApiError(error));
  } finally {
    saving.value = false;
  }
}

async function suggestTopicWorks() {
  if (!topicTagID.value) {
    toast.error("请先选择一个标签");
    return;
  }
  try {
    const works = await api.get<Work[]>(`/api/admin/v1/tags/${topicTagID.value}/suggested-works`, { limit: 8 });
    if (!works.length) {
      toast.info("这个标签下暂无已发布作品");
      return;
    }
    topicForm.workIds = works.map((work) => work.id);
    const tag = tags.value.find((item) => item.id === topicTagID.value);
    toast.success(`已按「${tag?.name || "标签"}」推荐 ${works.length} 部作品`);
  } catch (error) {
    toast.error(formatApiError(error));
  }
}

function openTag(tag?: AdminTag) {
  Object.assign(tagForm, tag ? {
    id: tag.id, name: tag.name, category: tag.category, color: tag.color, enabled: tag.enabled, sort: tag.sort,
  } : {
    id: "", name: "", category: "主题", color: "#6D4C91", enabled: true, sort: 0,
  });
  tagOpen.value = true;
}

async function saveTag() {
  if (!tagForm.name.trim()) {
    toast.error("请填写标签名称");
    return;
  }
  saving.value = true;
  try {
    if (tagForm.id) await api.patch(`/api/admin/v1/tags/${tagForm.id}`, tagForm);
    else await api.post("/api/admin/v1/tags", tagForm);
    toast.success("标签已保存");
    tagOpen.value = false;
    await load();
  } catch (error) {
    toast.error(formatApiError(error));
  } finally {
    saving.value = false;
  }
}

async function toggleTag(tag: AdminTag) {
  try {
    await api.patch(`/api/admin/v1/tags/${tag.id}`, {
      name: tag.name, category: tag.category, color: tag.color, sort: tag.sort, enabled: !tag.enabled,
    });
    toast.success(tag.enabled ? "标签已停用" : "标签已启用");
    await load();
  } catch (error) {
    toast.error(formatApiError(error));
  }
}

async function deleteTag(tag: AdminTag) {
  if (!window.confirm(`删除标签「${tag.name}」？仍被作品使用的标签不能删除。`)) return;
  try {
    await api.delete(`/api/admin/v1/tags/${tag.id}`);
    toast.success("标签已删除");
    await load();
  } catch (error) {
    toast.error(formatApiError(error));
  }
}

async function deleteTopic(topic: Topic) {
  if (!window.confirm(`确认删除专题《${topic.title}》？作品本身不会被删除。`)) return;
  try {
    await api.delete(`/api/admin/v1/topics/${topic.id}`);
    toast.success("专题已删除");
    await load();
  } catch (error) {
    toast.error(formatApiError(error));
  }
}

async function saveBanner() {
  if (!bannerForm.title.trim()) {
    toast.error("请填写 Banner 标题");
    return;
  }
  saving.value = true;
  try {
    if (bannerForm.id) await api.patch(`/api/admin/v1/banners/${bannerForm.id}`, bannerForm);
    else await api.post("/api/admin/v1/banners", bannerForm);
    toast.success("Banner 已保存");
    bannerOpen.value = false;
    await load();
  } catch (error) {
    toast.error(formatApiError(error));
  } finally {
    saving.value = false;
  }
}

function openNotice(notice?: Notice) {
  Object.assign(noticeForm, notice ? {
    id: notice.id,
    title: notice.title,
    body: notice.body,
    level: notice.level,
    link: notice.link || "",
  } : { id: "", title: "", body: "", level: "info", link: "" });
  noticeOpen.value = true;
}

async function saveNotice() {
  if (!noticeForm.title.trim() || !noticeForm.body.trim()) {
    toast.error("请填写公告标题和内容");
    return;
  }
  saving.value = true;
  try {
    if (noticeForm.id) await api.patch(`/api/admin/v1/notices/${noticeForm.id}`, noticeForm);
    else await api.post("/api/admin/v1/notices", noticeForm);
    toast.success("公告已保存");
    noticeOpen.value = false;
    await load();
  } catch (error) {
    toast.error(formatApiError(error));
  } finally {
    saving.value = false;
  }
}

function openFaq(faq?: FAQ) {
  Object.assign(faqForm, faq ? {
    id: faq.id, category: faq.category, question: faq.question, answer: faq.answer, sort: faq.sort,
  } : { id: "", category: "会员", question: "", answer: "", sort: 1 });
  faqOpen.value = true;
}

async function saveFaq() {
  if (!faqForm.category.trim() || !faqForm.question.trim() || !faqForm.answer.trim()) {
    toast.error("请填写分类、问题和答案");
    return;
  }
  saving.value = true;
  try {
    if (faqForm.id) await api.patch(`/api/admin/v1/faqs/${faqForm.id}`, faqForm);
    else await api.post("/api/admin/v1/faqs", faqForm);
    toast.success("FAQ 已保存");
    faqOpen.value = false;
    await load();
  } catch (error) {
    toast.error(formatApiError(error));
  } finally {
    saving.value = false;
  }
}

function createCurrent() {
  if (activeTab.value === "articles") openArticle();
  else if (activeTab.value === "activities") openActivity();
  else if (activeTab.value === "topics") openTopic();
  else if (activeTab.value === "tags") openTag();
  else if (activeTab.value === "banners") openBanner();
  else if (activeTab.value === "notices") openNotice();
  else if (activeTab.value === "faqs") openFaq();
}

async function setFeedbackStatus(feedback: Feedback, status: string) {
  try {
    await api.patch(`/api/admin/v1/feedback/${feedback.id}/status`, { status });
    toast.success("反馈状态已更新");
    await load();
  } catch (error) {
    toast.error(formatApiError(error));
  }
}

async function replyFeedback() {
  if (!selectedFeedback.value || !replyText.value.trim()) return;
  saving.value = true;
  try {
    await api.post(`/api/admin/v1/feedback/${selectedFeedback.value.id}/reply`, { reply: replyText.value });
    toast.success("反馈已回复");
    feedbackOpen.value = false;
    await load();
  } catch (error) {
    toast.error(formatApiError(error));
  } finally {
    saving.value = false;
  }
}

async function archiveFeedback() {
  if (archivingFeedback.value) return;
  archivingFeedback.value = true;
  try {
    const token = localStorage.getItem(TOKEN_KEY) || "";
    const response = await fetch(`${API_BASE_URL}/api/admin/v1/feedback/archive.zip?status=${feedbackArchiveStatus.value}`, {
      headers: { Authorization: `Bearer ${token}` },
    });
    if (!response.ok) {
      const payload = await response.json().catch(() => null) as { message?: string } | null;
      throw new Error(payload?.message || "反馈附件归档失败");
    }
    const blob = await response.blob();
    const url = URL.createObjectURL(blob);
    const anchor = document.createElement("a");
    anchor.href = url;
    anchor.download = `starpage-feedback-${feedbackArchiveStatus.value}.zip`;
    anchor.click();
    URL.revokeObjectURL(url);
    toast.success("反馈说明与附件已打包下载");
  } catch (error) {
    toast.error(error instanceof Error ? error.message : "反馈附件归档失败");
  } finally {
    archivingFeedback.value = false;
  }
}

function signupStatusLabel(value: string) {
  return { pending: "待审核", approved: "已通过", rejected: "未通过", waitlisted: "候补" }[value] || value;
}

async function openSignups(activity: Activity) {
  signupActivity.value = activity;
  signupStatus.value = "all";
  signupOpen.value = true;
  await loadSignups();
}

async function loadSignups() {
  if (!signupActivity.value) return;
  signupLoading.value = true;
  try {
    signups.value = await api.get<ActivitySignup[]>("/api/admin/v1/activity-signups", {
      activityId: signupActivity.value.id,
      status: signupStatus.value,
    });
  } catch (error) {
    toast.error(formatApiError(error));
  } finally {
    signupLoading.value = false;
  }
}

async function reviewSignup(signup: ActivitySignup, status: ActivitySignup["status"]) {
  reviewingSignupID.value = signup.id;
  try {
    await api.post(`/api/admin/v1/activity-signups/${signup.id}/review`, { status });
    toast.success(`报名已标记为${signupStatusLabel(status)}`);
    await Promise.all([loadSignups(), load()]);
  } catch (error) {
    toast.error(formatApiError(error));
  } finally {
    reviewingSignupID.value = "";
  }
}

async function exportSignups() {
  if (!signupActivity.value) return;
  try {
    const response = await fetch(
      `${API_BASE_URL}/api/admin/v1/activities/${signupActivity.value.id}/signups/export`,
      { headers: { Authorization: `Bearer ${localStorage.getItem(TOKEN_KEY) || ""}` } },
    );
    if (!response.ok) {
      toast.error("导出失败，请检查权限后重试");
      return;
    }
    const blob = await response.blob();
    const url = URL.createObjectURL(blob);
    const link = document.createElement("a");
    link.href = url;
    link.download = `${signupActivity.value.title}-报名名单.csv`;
    link.click();
    URL.revokeObjectURL(url);
  } catch {
    toast.error("导出失败，请稍后重试");
  }
}

async function openCompetition(activity: Activity) {
  competitionActivity.value = activity;
  competitionStatus.value = "all";
  scoringSubmission.value = null;
  competitionOpen.value = true;
  await loadCompetitionSubmissions();
}

async function loadCompetitionSubmissions() {
  if (!competitionActivity.value) return;
  competitionLoading.value = true;
  try {
    competitionSubmissions.value = await api.get<ActivitySubmission[]>("/api/admin/v1/activity-submissions", {
      activityId: competitionActivity.value.id,
      status: competitionStatus.value,
    });
  } catch (error) {
    toast.error(formatApiError(error));
  } finally {
    competitionLoading.value = false;
  }
}

async function reviewCompetition(submission: ActivitySubmission, status: ActivitySubmission["status"]) {
  reviewingCompetitionID.value = submission.id;
  try {
    await api.post(`/api/admin/v1/activity-submissions/${submission.id}/review`, { status });
    toast.success(status === "approved" ? "参赛作品已通过" : status === "rejected" ? "参赛作品已驳回" : "已回到待审");
    await loadCompetitionSubmissions();
  } catch (error) {
    toast.error(formatApiError(error));
  } finally {
    reviewingCompetitionID.value = "";
  }
}

function openCompetitionScore(submission: ActivitySubmission) {
  scoringSubmission.value = submission;
  const ownScore = submission.scores?.find((score) => score.judgeId === session.admin?.id);
  competitionScore.score = ownScore?.score ?? 90;
  competitionScore.comment = ownScore?.comment || "";
}

async function saveCompetitionScore() {
  if (!scoringSubmission.value) return;
  savingCompetitionScore.value = true;
  try {
    await api.post(`/api/admin/v1/activity-submissions/${scoringSubmission.value.id}/score`, competitionScore);
    toast.success("赛事评分已保存");
    scoringSubmission.value = null;
    await loadCompetitionSubmissions();
  } catch (error) {
    toast.error(formatApiError(error));
  } finally {
    savingCompetitionScore.value = false;
  }
}

function competitionStatusLabel(status: string) {
  return { pending: "待审核", approved: "已通过", rejected: "未通过" }[status] || status;
}

function date(value?: string) {
  if (!value) return "—";
  return new Intl.DateTimeFormat("zh-CN", { month: "short", day: "numeric", hour: "2-digit", minute: "2-digit" }).format(new Date(value));
}

function typeLabel(value: string) {
  return { blog: "博客", changelog: "更新日志", tutorial: "教程" }[value] || value;
}

function statusLabel(value: string) {
  return { published: "已发布", scheduled: "定时发布", review: "待审核", rejected: "已驳回", draft: "草稿", pending: "待处理", resolved: "已处理" }[value] || value;
}

onMounted(load);
</script>

<template>
  <div class="admin-cms-view">
    <div class="admin-page-head"><div><p class="admin-eyebrow">CONTENT OPERATIONS</p><h2>内容运营</h2><p>博客、更新日志、活动、标签、Banner、公告、FAQ 与用户反馈。所有公开内容必须经过审核和版本记录。</p></div><div class="admin-head-actions"><button v-if="session.can('cms.write') && activeTab !== 'feedback'" class="admin-primary" @click="createCurrent"><AdminIcon name="plus" :size="15" /> {{ activeTab === "tags" ? "新建标签" : "新建内容" }}</button></div></div>
    <div class="admin-main-tabs"><button :class="{ active: activeTab === 'articles' }" @click="activeTab = 'articles'">文章与更新</button><button :class="{ active: activeTab === 'activities' }" @click="activeTab = 'activities'">活动</button><button :class="{ active: activeTab === 'series' }" @click="activeTab = 'series'">系列</button><button :class="{ active: activeTab === 'topics' }" @click="activeTab = 'topics'">专题</button><button :class="{ active: activeTab === 'tags' }" @click="activeTab = 'tags'">标签体系</button><button :class="{ active: activeTab === 'banners' }" @click="activeTab = 'banners'">Banner</button><button :class="{ active: activeTab === 'notices' }" @click="activeTab = 'notices'">公告</button><button :class="{ active: activeTab === 'faqs' }" @click="activeTab = 'faqs'">FAQ</button><button :class="{ active: activeTab === 'feedback' }" @click="activeTab = 'feedback'">用户反馈 <span v-if="feedbacks.filter((item) => item.status === 'pending').length">{{ feedbacks.filter((item) => item.status === "pending").length }}</span></button></div>

    <section v-if="activeTab === 'articles'" class="admin-panel">
      <div class="admin-panel-head"><div><p class="admin-eyebrow">EDITORIAL</p><h3>文章与更新日志</h3></div><span class="admin-result-count">{{ articles.length }} 条内容</span></div>
      <div v-if="loading" class="admin-table-loading"><div v-for="i in 4" :key="i" class="skeleton" /></div>
      <div v-else class="admin-table-wrap"><table class="admin-table"><thead><tr><th>内容</th><th>类型</th><th>审核状态</th><th>更新时间</th><th>操作</th></tr></thead><tbody><tr v-for="article in articles" :key="article.id"><td><div class="table-article"><img :src="article.coverUrl" :alt="article.title" /><div><strong>{{ article.title }}</strong><small>{{ article.summary }}</small></div></div></td><td><span class="role-badge">{{ typeLabel(article.type) }}</span></td><td><div class="table-stack"><span class="admin-status" :class="article.status === 'published' ? 'approved' : article.status === 'rejected' ? 'rejected' : 'pending'">{{ statusLabel(article.status) }}</span><small v-if="article.reviewedBy">{{ article.reviewedBy }} · {{ date(article.reviewedAt) }}</small><small v-else-if="article.submittedAt">提交于 {{ date(article.submittedAt) }}</small></div></td><td>{{ date(article.updatedAt) }}</td><td><div class="moderation-actions"><button v-if="session.can('cms.write')" class="admin-text-btn" @click="openArticle(article)">编辑</button><button v-if="session.can('cms.review') && article.status === 'review'" class="admin-text-btn" @click="reviewArticle(article, 'approve')">通过</button><button v-if="session.can('cms.review') && article.status === 'review'" class="admin-text-btn danger" @click="reviewArticle(article, 'reject')">驳回</button></div></td></tr></tbody></table></div>
    </section>

    <section v-else-if="activeTab === 'activities'" class="activity-admin-grid">
      <article v-for="activity in activities" :key="activity.id" class="activity-admin-card"><div class="activity-admin-cover" :style="{ backgroundImage: `url(${activity.coverUrl})` }"><span class="admin-status" :class="activity.status">{{ statusLabel(activity.status) }}</span><span v-if="activity.featured" class="featured-star">✦ 推荐</span><span v-if="activity.allowSubmissions" class="activity-competition-badge">赛事征稿</span></div><div class="activity-admin-copy"><div><h3>{{ activity.title }}</h3><p>{{ activity.summary }}</p></div><div class="activity-admin-meta"><span>{{ activity.level }} · {{ activity.kind }}</span><span>{{ activity.signupCount }} / {{ activity.capacity }}</span></div><div class="activity-admin-actions"><button v-if="session.can('cms.read')" class="admin-secondary full" @click="openSignups(activity)">报名名单</button><button v-if="activity.allowSubmissions && session.can('activities.review')" class="admin-secondary full" @click="openCompetition(activity)">赛事作品与评审</button><button v-if="session.can('cms.write')" class="admin-secondary full" @click="openActivity(activity)">编辑活动</button></div></div></article>
    </section>

    <section v-else-if="activeTab === 'series'" class="admin-panel">
      <div class="admin-panel-head"><div><p class="admin-eyebrow">SERIES CURATION</p><h3>系列管理</h3><p>审核、推荐、排序与下架系列；系列内作品数量实时统计。</p></div><span class="admin-result-count">{{ adminSeries.length }} 个系列</span></div>
      <div v-if="adminSeries.length" class="admin-table-wrap"><table class="admin-table"><thead><tr><th>系列</th><th>状态</th><th>作品</th><th>推荐</th><th>运营排序</th><th>更新时间</th><th>操作</th></tr></thead><tbody><tr v-for="item in adminSeries" :key="item.series.id"><td><div class="table-stack"><strong>{{ item.series.title }}</strong><small>{{ item.series.description || "无简介" }}</small></div></td><td><span class="admin-status" :class="item.series.status === 'published' ? 'approved' : 'pending'">{{ item.series.status }}</span></td><td>{{ item.published }} 已发布 / {{ item.drafts }} 草稿</td><td>{{ item.series.featured ? "是" : "否" }}</td><td>{{ item.series.sort || 0 }}</td><td>{{ date(item.series.updatedAt) }}</td><td><button v-if="session.can('works.write')" class="admin-text-btn" @click="openSeries(item)">编辑</button></td></tr></tbody></table></div>
      <div v-else class="admin-empty"><AdminIcon name="cms" :size="26" /><strong>还没有系列</strong><p>创作者创建的系列会出现在这里。</p></div>
    </section>

    <section v-else-if="activeTab === 'topics'" class="admin-panel">
      <div class="admin-panel-head"><div><p class="admin-eyebrow">CURATED TOPICS</p><h3>人工专题</h3><p>按运营顺序编排作品；专题详情只展示已发布快照。</p></div><span class="admin-result-count">{{ topics.filter((item) => item.enabled).length }} / {{ topics.length }} 启用</span></div>
      <div v-if="topics.length" class="admin-table-wrap"><table class="admin-table"><thead><tr><th>专题</th><th>作品</th><th>排序</th><th>状态</th><th>更新时间</th><th>操作</th></tr></thead><tbody><tr v-for="topic in topics" :key="topic.id"><td><div class="table-article"><img :src="topic.coverUrl || topicWorks.find((work) => topic.workIds.includes(work.id))?.coverUrl" :alt="topic.title" /><div><strong>{{ topic.title }}</strong><small>{{ topic.description || "无简介" }}</small></div></div></td><td>{{ topic.workIds.length }} 部</td><td>{{ topic.sort }}</td><td><span class="admin-status" :class="topic.enabled ? 'approved' : 'disabled'">{{ topic.enabled ? "启用" : "停用" }}</span></td><td>{{ date(topic.updatedAt) }}</td><td><div class="moderation-actions"><button v-if="session.can('cms.write')" class="admin-text-btn" @click="openTopic(topic)">编辑</button><button v-if="session.can('cms.write')" class="admin-text-btn danger" @click="deleteTopic(topic)">删除</button></div></td></tr></tbody></table></div>
      <div v-else class="admin-empty"><AdminIcon name="grid" :size="26" /><strong>还没有专题</strong><p>新建专题并选择作品后，会出现在广场与公开专题页。</p></div>
    </section>

    <section v-else-if="activeTab === 'tags'" class="admin-panel">
      <div class="admin-panel-head"><div><p class="admin-eyebrow">TAG TAXONOMY</p><h3>标签体系</h3><p>统一作品主题分类、颜色与启停状态；重命名会同步更新作品和系列标签。</p></div><span class="admin-result-count">{{ tags.filter((item) => item.enabled).length }} / {{ tags.length }} 启用</span></div>
      <div v-if="tags.length" class="admin-table-wrap"><table class="admin-table"><thead><tr><th>标签</th><th>分类</th><th>引用作品</th><th>排序</th><th>状态</th><th>更新时间</th><th>操作</th></tr></thead><tbody><tr v-for="tag in tags" :key="tag.id"><td><div class="tag-name-cell"><i :style="{ background: tag.color }" /><strong>{{ tag.name }}</strong></div></td><td>{{ tag.category }}</td><td>{{ tag.usageCount }} 部</td><td>{{ tag.sort }}</td><td><span class="admin-status" :class="tag.enabled ? 'approved' : 'disabled'">{{ tag.enabled ? "启用" : "停用" }}</span></td><td>{{ date(tag.updatedAt) }}</td><td><div class="moderation-actions"><button v-if="session.can('cms.write')" class="admin-text-btn" @click="openTag(tag)">编辑</button><button v-if="session.can('cms.write')" class="admin-text-btn" @click="toggleTag(tag)">{{ tag.enabled ? "停用" : "启用" }}</button><button v-if="session.can('cms.write')" class="admin-text-btn danger" @click="deleteTag(tag)">删除</button></div></td></tr></tbody></table></div>
      <div v-else class="admin-empty"><AdminIcon name="flag" :size="26" /><strong>还没有标签</strong><p>创建标签后可用于作品分类与专题自动推荐。</p></div>
    </section>

    <section v-else-if="activeTab === 'banners'" class="admin-panel">
      <div class="admin-panel-head"><div><p class="admin-eyebrow">HOMEPAGE PLACEMENTS</p><h3>Banner 运营位</h3><p>首页主视觉与次级运营位，按排序值从小到大展示，停用后立即从首页移除。</p></div><span class="admin-result-count">{{ banners.filter((item) => item.enabled).length }} / {{ banners.length }} 启用</span></div>
      <div v-if="banners.length" class="admin-table-wrap"><table class="admin-table"><thead><tr><th>主视觉</th><th>标题</th><th>位置</th><th>排序</th><th>状态</th><th>操作</th></tr></thead><tbody><tr v-for="banner in banners" :key="banner.id"><td><span class="table-thumb" :style="{ backgroundImage: `url(${banner.imageUrl})` }" /></td><td><div class="table-stack"><strong>{{ banner.title }}</strong><small>{{ banner.subtitle || "无副标题" }}</small></div></td><td><span class="role-badge">{{ banner.placement }}</span></td><td>{{ banner.sort }}</td><td><span class="admin-status" :class="banner.enabled ? 'approved' : 'disabled'">{{ banner.enabled ? "启用" : "停用" }}</span></td><td><button v-if="session.can('cms.write')" class="admin-text-btn" @click="openBanner(banner)">编辑</button></td></tr></tbody></table></div>
      <div v-else class="admin-empty"><AdminIcon name="cms" :size="26" /><strong>还没有 Banner</strong><p>新建 Banner 后会出现在首页对应运营位。</p></div>
    </section>

    <section v-else-if="activeTab === 'notices'" class="admin-panel">
      <div class="admin-panel-head"><div><p class="admin-eyebrow">SITE ANNOUNCEMENTS</p><h3>公告与站内信</h3><p>公告通过公开接口展示给访客和用户，发布前请确认内容与链接。</p></div><span class="admin-result-count">{{ notices.length }} 条公告</span></div>
      <div v-if="notices.length" class="feedback-admin-list"><article v-for="notice in notices" :key="notice.id"><span class="feedback-admin-icon"><AdminIcon name="cms" :size="18" /></span><div><div class="feedback-meta"><strong>{{ notice.title }}</strong><span class="admin-status" :class="notice.level === 'warning' ? 'rejected' : 'approved'">{{ notice.level }}</span><small>{{ date(notice.createdAt) }}</small></div><p>{{ notice.body }}</p><small v-if="notice.link">跳转：{{ notice.link }}</small></div><button v-if="session.can('cms.write')" class="admin-secondary small" @click="openNotice(notice)">编辑</button></article></div>
      <div v-else class="admin-empty"><AdminIcon name="cms" :size="26" /><strong>还没有公告</strong><p>新建公告后会展示在公开站。</p></div>
    </section>

    <section v-else-if="activeTab === 'faqs'" class="admin-panel">
      <div class="admin-panel-head"><div><p class="admin-eyebrow">HELP CENTER</p><h3>常见问题</h3><p>会员页与帮助入口共用的 FAQ，按排序值展示。</p></div><span class="admin-result-count">{{ faqs.length }} 条</span></div>
      <div v-if="faqs.length" class="feedback-admin-list"><article v-for="faq in faqs" :key="faq.id"><span class="feedback-admin-icon"><AdminIcon name="cms" :size="18" /></span><div><div class="feedback-meta"><strong>{{ faq.question }}</strong><span class="role-badge">{{ faq.category }}</span><small>排序 {{ faq.sort }}</small></div><p>{{ faq.answer }}</p></div><button v-if="session.can('cms.write')" class="admin-secondary small" @click="openFaq(faq)">编辑</button></article></div>
      <div v-else class="admin-empty"><AdminIcon name="cms" :size="26" /><strong>还没有 FAQ</strong><p>新建常见问题后会展示在会员页帮助区。</p></div>
    </section>

    <section v-else class="admin-panel">
      <div class="admin-panel-head"><div><p class="admin-eyebrow">USER VOICE</p><h3>用户反馈</h3></div><div class="admin-head-actions"><label class="admin-select compact"><select v-model="feedbackArchiveStatus"><option value="all">全部状态</option><option value="pending">待处理</option><option value="processing">处理中</option><option value="resolved">已解决</option><option value="rejected">已驳回</option></select></label><button v-if="session.can('cms.write')" class="admin-secondary small" :disabled="archivingFeedback" @click="archiveFeedback"><AdminIcon name="download" :size="14" /> {{ archivingFeedback ? "打包中…" : "附件归档 ZIP" }}</button><span class="admin-result-count">{{ feedbacks.filter((item) => item.status === "pending").length }} 条待处理</span></div></div>
      <div v-if="feedbacks.length" class="feedback-admin-list"><article v-for="feedback in feedbacks" :key="feedback.id"><span class="feedback-admin-icon"><AdminIcon name="cms" :size="18" /></span><div><div class="feedback-meta"><strong>{{ feedback.userName }}</strong><span class="admin-status" :class="feedback.status">{{ statusLabel(feedback.status) }}</span><small>{{ date(feedback.createdAt) }}</small></div><p>{{ feedback.content }}</p><small v-if="feedback.contact">联系方式：{{ feedback.contact }}</small><div v-if="feedback.images?.length" class="feedback-attachments"><a v-for="(image, index) in feedback.images" :key="image" :href="image" target="_blank" rel="noopener">{{ index + 1 }}. 查看附件</a></div><div v-for="(reply, index) in feedback.replies || []" :key="index" class="feedback-reply"><strong>{{ reply.actorName || "客服" }}</strong><span>{{ reply.body }}</span></div><div v-if="feedback.reply && !(feedback.replies || []).length" class="feedback-reply"><strong>回复</strong><span>{{ feedback.reply }}</span></div></div><div class="feedback-actions"><button v-if="session.can('cms.write') && feedback.status === 'pending'" class="admin-text-btn" @click="setFeedbackStatus(feedback, 'processing')">开始处理</button><button v-if="session.can('cms.write') && feedback.status !== 'rejected'" class="admin-text-btn danger" @click="setFeedbackStatus(feedback, 'rejected')">不予受理</button><button v-if="session.can('cms.write')" class="admin-secondary small" @click="openFeedback(feedback)">{{ feedback.status === "pending" ? "回复" : "查看" }}</button></div></article></div>
      <div v-else class="admin-empty"><AdminIcon name="cms" :size="26" /><strong>暂无用户反馈</strong><p>用户提交的问题与建议会出现在这里。</p></div>
    </section>

    <AdminModal :open="articleOpen" :title="articleForm.id ? '编辑内容' : '新建内容'" subtitle="EDITORIAL CONTENT" width="760px" @close="articleOpen = false">
      <div class="admin-form-grid"><label class="admin-field"><span>内容类型</span><select v-model="articleForm.type"><option value="blog">博客</option><option value="changelog">更新日志</option><option value="tutorial">教程</option></select></label><label class="admin-field"><span>发布状态</span><select v-model="articleForm.status"><option value="draft">草稿</option><option value="review">提交审核</option><option v-if="session.can('cms.review')" value="published">直接发布</option><option v-if="session.can('cms.review')" value="scheduled">定时发布</option></select></label><label class="admin-field full"><span>标题</span><input v-model="articleForm.title" /></label><label class="admin-field"><span>Slug</span><input v-model="articleForm.slug" placeholder="英文短链接" /></label><label class="admin-field"><span>封面地址</span><input v-model="articleForm.coverUrl" /></label><label class="admin-field full"><span>摘要</span><textarea v-model="articleForm.summary" rows="2" /></label></div>
      <div class="article-rich-editor">
        <div class="article-rich-head"><div><p class="admin-eyebrow">RICH CONTENT</p><h3>正文编辑与预览</h3></div><div class="article-editor-tabs"><button :class="{ active: articleEditorMode === 'edit' }" @click="setArticleEditorMode('edit')">编辑</button><button :class="{ active: articleEditorMode === 'preview' }" @click="setArticleEditorMode('preview')">预览</button></div></div>
        <div v-show="articleEditorMode === 'edit'" class="article-editor-shell">
          <div class="article-editor-toolbar">
            <button type="button" @mousedown.prevent="execEditor('formatBlock', '<h2>')">标题</button>
            <button type="button" @mousedown.prevent="execEditor('bold')"><strong>B</strong></button>
            <button type="button" @mousedown.prevent="execEditor('italic')"><em>I</em></button>
            <button type="button" @mousedown.prevent="execEditor('insertUnorderedList')">列表</button>
            <button type="button" @mousedown.prevent="execEditor('formatBlock', '<blockquote>')">引用</button>
            <button type="button" @mousedown.prevent="insertArticleLink">链接</button>
            <button type="button" @mousedown.prevent="insertArticleImage">图片</button>
            <button type="button" @mousedown.prevent="insertArticleVideo">视频</button>
            <button type="button" @mousedown.prevent="execEditor('removeFormat')">清除格式</button>
          </div>
          <div ref="articleEditorRef" class="article-rich-content" contenteditable="true" role="textbox" aria-multiline="true" data-placeholder="从这里开始写正文。可插入标题、链接、图片与视频。" @input="syncArticleEditor" />
          <div class="article-editor-foot"><span>HTML 会保存在服务端；提交审核后只读公开。</span><span>{{ articleForm.content.replace(/<[^>]*>/g, "").length }} 字</span></div>
        </div>
        <iframe v-if="articleEditorMode === 'preview'" class="article-preview-frame" :srcdoc="articlePreviewSRC" sandbox="" title="文章预览" />
      </div>
      <div class="article-seo-preview"><span class="article-seo-badge">SEO</span><div><strong>{{ articleForm.title || "文章标题" }}</strong><p>{{ articleForm.summary || "在这里填写摘要，搜索结果会优先展示这段文字。" }}</p><small>starpage.example / blog / {{ articleForm.slug || "article-slug" }} · {{ articleForm.seoKeywords || "关键词" }}</small></div></div>
      <div class="admin-form-grid"><label class="admin-field"><span>定时发布</span><input v-model="articleForm.scheduledAt" type="datetime-local" /></label><label class="admin-field"><span>SEO 关键词</span><input v-model="articleForm.seoKeywords" placeholder="逗号分隔" /></label><label class="admin-field full"><span>标签（逗号分隔）</span><input v-model="articleForm.tagsText" /></label></div>
      <div v-if="articleForm.status === 'review'" class="admin-warning"><AdminIcon name="shield" :size="15" /><span>提交审核后内容不可直接公开；审核通过前只会在后台可见。</span></div>
      <template #footer><button class="admin-secondary" @click="articleOpen = false">取消</button><button class="admin-primary" :disabled="saving" @click="saveArticle">{{ saving ? "保存中…" : "保存内容" }}</button></template>
    </AdminModal>

    <AdminModal :open="activityOpen" :title="activityForm.id ? '编辑活动' : '新建活动'" subtitle="ACTIVITY" width="760px" @close="activityOpen = false">
      <div class="admin-form-grid"><label class="admin-field full"><span>活动标题</span><input v-model="activityForm.title" /></label><label class="admin-field"><span>级别</span><select v-model="activityForm.level"><option>国家级</option><option>省级</option><option>市级</option><option>区级</option><option>校级</option></select></label><label class="admin-field"><span>类型</span><select v-model="activityForm.kind"><option>竞赛</option><option>展演</option><option>活动</option></select></label><label class="admin-field"><span>开始日期</span><input v-model="activityForm.startAt" type="date" /></label><label class="admin-field"><span>结束日期</span><input v-model="activityForm.endAt" type="date" /></label><label class="admin-field"><span>地点</span><input v-model="activityForm.location" /></label><label class="admin-field"><span>名额</span><input v-model.number="activityForm.capacity" type="number" /></label><label class="admin-field full"><span>摘要</span><textarea v-model="activityForm.summary" rows="2" /></label><label class="admin-field full"><span>详情</span><textarea v-model="activityForm.content" rows="5" /></label></div>
      <div class="admin-toggle-row"><span><strong>首页推荐</strong><small>在首页活动区域展示</small></span><label class="admin-switch"><input v-model="activityForm.featured" type="checkbox" /><i /></label></div>
      <div class="admin-toggle-row"><span><strong>开放赛事征稿</strong><small>允许参与者提交本人已发布作品，进入审核与专家评分</small></span><label class="admin-switch"><input v-model="activityForm.allowSubmissions" type="checkbox" /><i /></label></div>
      <label v-if="activityForm.allowSubmissions" class="admin-field full"><span>评审规则</span><textarea v-model="activityForm.judgingCriteria" rows="4" maxlength="1000" placeholder="例如：创意与原创性 30%；叙事完整度 30%；视觉一致性 25%；儿童适龄与安全 15%。" /></label>
      <template #footer><button class="admin-secondary" @click="activityOpen = false">取消</button><button class="admin-primary" :disabled="saving" @click="saveActivity">保存活动</button></template>
    </AdminModal>

    <AdminModal :open="competitionOpen" :title="competitionActivity?.title || '赛事作品'" subtitle="COMPETITION REVIEW" width="920px" @close="competitionOpen = false">
      <div class="competition-review-head"><div><p class="admin-eyebrow">JUDGING RULES</p><p>{{ competitionActivity?.judgingCriteria || "未单独填写评审规则，请结合活动详情执行。" }}</p></div><div class="admin-head-actions"><label class="admin-select compact"><select v-model="competitionStatus" @change="loadCompetitionSubmissions"><option value="all">全部状态</option><option value="pending">待审核</option><option value="approved">已通过</option><option value="rejected">未通过</option></select></label><button class="admin-secondary small" :disabled="competitionLoading" @click="loadCompetitionSubmissions">刷新</button></div></div>
      <div v-if="competitionLoading" class="admin-table-loading"><div v-for="i in 5" :key="i" class="skeleton" /></div>
      <div v-else-if="competitionSubmissions.length" class="admin-table-wrap competition-submission-table"><table class="admin-table"><thead><tr><th>作品</th><th>作者</th><th>状态</th><th>评分</th><th>说明</th><th>操作</th></tr></thead><tbody><tr v-for="submission in competitionSubmissions" :key="submission.id"><td><div class="competition-work"><span :style="{ backgroundImage: `url(${submission.coverUrl})` }" /><div><strong>{{ submission.title }}</strong><small>{{ submission.createdAt ? date(submission.createdAt) : "—" }}</small></div></div></td><td>{{ submission.userName }}</td><td><span class="admin-status" :class="submission.status === 'approved' ? 'approved' : submission.status === 'rejected' ? 'rejected' : 'pending'">{{ competitionStatusLabel(submission.status) }}</span></td><td><div class="table-stack"><strong>{{ submission.averageScore || "—" }} 分</strong><small>{{ submission.judgeCount }} 位评委<template v-if="submission.scores?.length"> · {{ submission.scores.map((score) => `${score.judgeName} ${score.score}`).join(" / ") }}</template></small></div></td><td>{{ submission.note || "—" }}</td><td><div class="moderation-actions"><button class="admin-text-btn" @click="openCompetitionScore(submission)">评分</button><button v-if="submission.status !== 'approved'" class="admin-text-btn" :disabled="reviewingCompetitionID === submission.id" @click="reviewCompetition(submission, 'approved')">通过</button><button v-if="submission.status !== 'rejected'" class="admin-text-btn danger" :disabled="reviewingCompetitionID === submission.id" @click="reviewCompetition(submission, 'rejected')">驳回</button></div></td></tr></tbody></table></div>
      <div v-else class="admin-empty"><AdminIcon name="flag" :size="26" /><strong>还没有参赛作品</strong><p>用户提交本人已发布作品后会进入这里。</p></div>
      <div v-if="scoringSubmission" class="competition-score-panel"><div class="admin-panel-head compact"><div><p class="admin-eyebrow">EXPERT SCORE</p><h3>{{ scoringSubmission.title }}</h3><p>同一管理员再次评分会覆盖自己的分数，不会重复增加评委数量。</p></div><button class="admin-text-btn" @click="scoringSubmission = null">关闭</button></div><div class="admin-form-grid"><label class="admin-field"><span>评分（0-100）</span><input v-model.number="competitionScore.score" type="number" min="0" max="100" /></label><label class="admin-field full"><span>评审意见</span><textarea v-model="competitionScore.comment" rows="3" maxlength="500" /></label></div><button class="admin-primary" :disabled="savingCompetitionScore" @click="saveCompetitionScore">{{ savingCompetitionScore ? "保存中…" : "保存评审分数" }}</button></div>
      <div class="admin-warning"><AdminIcon name="shield" :size="15" /><span>只有“已通过”且至少有一位评委评分的作品会进入公开排行榜；审核和评分均写入审计。</span></div>
    </AdminModal>

    <AdminModal :open="topicOpen" :title="topicForm.id ? '编辑专题' : '新建专题'" subtitle="CURATED TOPIC" width="720px" @close="topicOpen = false">
      <div class="admin-form-grid"><label class="admin-field full"><span>专题标题</span><input v-model="topicForm.title" maxlength="60" /></label><label class="admin-field full"><span>专题简介</span><textarea v-model="topicForm.description" rows="3" maxlength="300" /></label><label class="admin-field"><span>排序（越小越前）</span><input v-model.number="topicForm.sort" type="number" min="0" /></label><label class="admin-field"><span>封面图（可选）</span><input v-model="topicForm.coverUrl" placeholder="留空则使用首部作品封面" /></label></div>
      <div class="topic-work-picker"><div class="admin-panel-head compact"><div><p class="admin-eyebrow">WORKS</p><h3>选择作品</h3></div><div class="admin-head-actions"><label class="admin-select compact"><select v-model="topicTagID"><option value="">按标签推荐</option><option v-for="tag in tags.filter((item) => item.enabled)" :key="tag.id" :value="tag.id">{{ tag.name }}</option></select></label><button class="admin-secondary small" :disabled="!topicTagID" @click="suggestTopicWorks">自动选入热门</button><span class="admin-result-count">{{ topicForm.workIds.length }} 部已选</span></div></div><div class="topic-work-list"><label v-for="work in topicWorks" :key="work.id"><input type="checkbox" :checked="topicForm.workIds.includes(work.id)" @change="toggleTopicWork(work.id)" /><span class="table-thumb" :style="{ backgroundImage: `url(${work.coverUrl})` }" /><span><strong>{{ work.title }}</strong><small>{{ work.ownerName }} · {{ statusLabel(work.status) }}</small></span></label></div></div>
      <div class="admin-toggle-row"><span><strong>启用专题</strong><small>停用后公开页立即隐藏</small></span><label class="admin-switch"><input v-model="topicForm.enabled" type="checkbox" /><i /></label></div>
      <template #footer><button class="admin-secondary" @click="topicOpen = false">取消</button><button class="admin-primary" :disabled="saving" @click="saveTopic">{{ saving ? "保存中…" : "保存专题" }}</button></template>
    </AdminModal>

    <AdminModal :open="tagOpen" :title="tagForm.id ? '编辑标签' : '新建标签'" subtitle="TAG TAXONOMY" width="520px" @close="tagOpen = false">
      <div class="admin-form-grid"><label class="admin-field"><span>标签名称</span><input v-model="tagForm.name" maxlength="20" /></label><label class="admin-field"><span>分类</span><input v-model="tagForm.category" maxlength="20" /></label><label class="admin-field"><span>颜色</span><input v-model="tagForm.color" type="color" /></label><label class="admin-field"><span>排序</span><input v-model.number="tagForm.sort" type="number" min="0" /></label></div>
      <div class="admin-toggle-row"><span><strong>启用标签</strong><small>停用不会移除作品上已有标签，但不会出现在推荐候选中</small></span><label class="admin-switch"><input v-model="tagForm.enabled" type="checkbox" /><i /></label></div>
      <div class="admin-warning"><AdminIcon name="shield" :size="15" /><span>重命名会同步更新作品和系列标签；仍被引用时不能删除，只能停用。</span></div>
      <template #footer><button class="admin-secondary" @click="tagOpen = false">取消</button><button class="admin-primary" :disabled="saving" @click="saveTag">{{ saving ? "保存中…" : "保存标签" }}</button></template>
    </AdminModal>

    <AdminModal :open="bannerOpen" :title="bannerForm.id ? '编辑 Banner' : '新建 Banner'" subtitle="HOMEPAGE PLACEMENT" width="640px" @close="bannerOpen = false">
      <div class="admin-form-grid"><label class="admin-field full"><span>标题</span><input v-model="bannerForm.title" maxlength="60" /></label><label class="admin-field full"><span>副标题</span><input v-model="bannerForm.subtitle" maxlength="120" /></label><label class="admin-field full"><span>图片地址</span><input v-model="bannerForm.imageUrl" /></label><label class="admin-field full"><span>站内链接</span><input v-model="bannerForm.link" placeholder="/studio" /></label><label class="admin-field"><span>位置</span><select v-model="bannerForm.placement"><option value="home-hero">首页主视觉</option><option value="home-secondary">首页次级运营位</option></select></label><label class="admin-field"><span>排序</span><input v-model.number="bannerForm.sort" type="number" min="0" /></label></div>
      <div class="admin-toggle-row"><span><strong>启用</strong><small>关闭后立即从首页移除</small></span><label class="admin-switch"><input v-model="bannerForm.enabled" type="checkbox" /><i /></label></div>
      <template #footer><button class="admin-secondary" @click="bannerOpen = false">取消</button><button class="admin-primary" :disabled="saving" @click="saveBanner">{{ saving ? "保存中…" : "保存 Banner" }}</button></template>
    </AdminModal>

    <AdminModal :open="noticeOpen" :title="noticeForm.id ? '编辑公告' : '新建公告'" subtitle="SITE ANNOUNCEMENT" width="640px" @close="noticeOpen = false">
      <div class="admin-form-grid"><label class="admin-field full"><span>标题</span><input v-model="noticeForm.title" maxlength="60" /></label><label class="admin-field"><span>级别</span><select v-model="noticeForm.level"><option value="info">普通</option><option value="warning">重要</option><option value="success">喜讯</option></select></label><label class="admin-field"><span>跳转链接</span><input v-model="noticeForm.link" placeholder="/blog/..." /></label><label class="admin-field full"><span>内容</span><textarea v-model="noticeForm.body" rows="5" maxlength="600" /></label></div>
      <template #footer><button class="admin-secondary" @click="noticeOpen = false">取消</button><button class="admin-primary" :disabled="saving" @click="saveNotice">{{ saving ? "保存中…" : "保存公告" }}</button></template>
    </AdminModal>

    <AdminModal :open="faqOpen" :title="faqForm.id ? '编辑 FAQ' : '新建 FAQ'" subtitle="HELP CENTER" width="640px" @close="faqOpen = false">
      <div class="admin-form-grid"><label class="admin-field"><span>分类</span><input v-model="faqForm.category" maxlength="20" /></label><label class="admin-field"><span>排序</span><input v-model.number="faqForm.sort" type="number" min="0" /></label><label class="admin-field full"><span>问题</span><input v-model="faqForm.question" maxlength="120" /></label><label class="admin-field full"><span>答案</span><textarea v-model="faqForm.answer" rows="5" maxlength="1200" /></label></div>
      <template #footer><button class="admin-secondary" @click="faqOpen = false">取消</button><button class="admin-primary" :disabled="saving" @click="saveFaq">{{ saving ? "保存中…" : "保存 FAQ" }}</button></template>
    </AdminModal>

    <AdminModal :open="feedbackOpen" title="反馈详情" subtitle="CUSTOMER FEEDBACK" width="580px" @close="feedbackOpen = false">
      <template v-if="selectedFeedback"><div class="feedback-modal-head"><span>{{ selectedFeedback.userName.slice(0, 1) }}</span><div><strong>{{ selectedFeedback.userName }}</strong><small>{{ date(selectedFeedback.createdAt) }} · {{ selectedFeedback.contact }}</small></div></div><div class="feedback-modal-content">{{ selectedFeedback.content }}</div><div v-if="selectedFeedback.images?.length" class="feedback-attachments modal"><a v-for="(image, index) in selectedFeedback.images" :key="image" :href="image" target="_blank" rel="noopener">附件 {{ index + 1 }}</a></div><label class="admin-field"><span>回复内容</span><textarea v-model="replyText" rows="5" placeholder="回复会通过站内通知发送给用户。" /></label></template>
      <template #footer><button class="admin-secondary" @click="feedbackOpen = false">取消</button><button class="admin-primary" :disabled="saving" @click="replyFeedback">发送回复</button></template>
    </AdminModal>

    <AdminModal :open="signupOpen" title="活动报名名单" :subtitle="signupActivity?.title || ''" width="880px" @close="signupOpen = false">
      <div class="admin-panel-head compact"><div><p class="admin-eyebrow">SIGNUP ROSTER</p><h3>{{ signupActivity?.signupCount || 0 }} / {{ signupActivity?.capacity || 0 }} 个名额已占用</h3></div><label class="admin-select compact"><select v-model="signupStatus" @change="loadSignups"><option value="all">全部状态</option><option value="pending">待审核</option><option value="approved">已通过</option><option value="waitlisted">候补</option><option value="rejected">未通过</option></select></label></div>
      <div v-if="signupLoading" class="admin-table-loading"><div v-for="i in 4" :key="i" class="skeleton" /></div>
      <div v-else-if="signups.length" class="admin-table-wrap"><table class="admin-table"><thead><tr><th>报名人</th><th>联系方式</th><th>学校 / 备注</th><th>状态</th><th>提交时间</th><th>操作</th></tr></thead><tbody><tr v-for="signup in signups" :key="signup.id"><td><div class="table-stack"><strong>{{ signup.name }}</strong><small>{{ signup.id }}</small></div></td><td><div class="table-stack"><strong>{{ signup.phone }}</strong><small>{{ signup.contact }}</small></div></td><td><div class="table-stack"><strong>{{ signup.school || "—" }}</strong><small>{{ signup.note || "无备注" }}</small></div></td><td><span class="admin-status" :class="signup.status === 'approved' ? 'approved' : signup.status === 'rejected' ? 'rejected' : 'pending'">{{ signupStatusLabel(signup.status) }}</span></td><td>{{ date(signup.createdAt) }}</td><td><div class="moderation-actions"><button v-if="signup.status !== 'approved' && session.can('cms.write')" class="admin-text-btn" :disabled="reviewingSignupID === signup.id" @click="reviewSignup(signup, 'approved')">通过</button><button v-if="signup.status !== 'waitlisted' && session.can('cms.write')" class="admin-text-btn" :disabled="reviewingSignupID === signup.id" @click="reviewSignup(signup, 'waitlisted')">候补</button><button v-if="signup.status !== 'rejected' && session.can('cms.write')" class="admin-text-btn danger" :disabled="reviewingSignupID === signup.id" @click="reviewSignup(signup, 'rejected')">驳回</button></div></td></tr></tbody></table></div>
      <div v-else class="admin-empty"><AdminIcon name="users" :size="26" /><strong>暂无报名记录</strong><p>用户提交活动报名后会出现在这里。</p></div>
      <template #footer><button class="admin-secondary" :disabled="!signups.length" @click="exportSignups"><AdminIcon name="download" :size="14" /> 导出名单</button><button class="admin-primary" @click="signupOpen = false">关闭</button></template>
    </AdminModal>

    <AdminModal :open="seriesEditOpen" :title="editingSeries ? `编辑系列「${editingSeries.series.title}」` : '编辑系列'" subtitle="SERIES CURATION" width="600px" @close="seriesEditOpen = false">
      <div class="admin-form-grid"><label class="admin-field full"><span>系列名称</span><input v-model="seriesForm.title" maxlength="40" /></label><label class="admin-field full"><span>简介</span><textarea v-model="seriesForm.description" rows="3" maxlength="300" /></label><label class="admin-field full"><span>标签（逗号分隔）</span><input v-model="seriesForm.tags" /></label><label class="admin-field"><span>状态</span><select v-model="seriesForm.status"><option value="draft">草稿</option><option value="published">已发布</option><option value="archived">已下架</option></select></label><label class="admin-field"><span>运营排序（越小越前）</span><input v-model.number="seriesForm.sort" type="number" min="0" max="9999" /></label></div>
      <div class="admin-toggle-row"><span><strong>首页/广场推荐</strong><small>推荐系列会优先展示</small></span><label class="admin-switch"><input v-model="seriesForm.featured" type="checkbox" /><i /></label></div>
      <template #footer><button class="admin-secondary" @click="seriesEditOpen = false">取消</button><button class="admin-primary" :disabled="saving" @click="saveSeriesEdit">{{ saving ? "保存中…" : "保存系列" }}</button></template>
    </AdminModal>
  </div>
</template>
