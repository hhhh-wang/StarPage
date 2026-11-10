<script setup lang="ts">
import { onMounted, reactive, ref } from "vue";
import { formatApiError } from "@starpage/api-client";

import OrgIcon from "../components/OrgIcon.vue";
import { api } from "../lib/api";
import { useOrgSession } from "../stores/session";
import { useOrgToast } from "../stores/toast";
import type { AuditLog, Organization } from "../types";

const session = useOrgSession();
const toast = useOrgToast();
const loading = ref(true);
const saving = ref(false);
const audits = ref<AuditLog[]>([]);
const activeTab = ref<"settings" | "audit" | "access">("settings");
const form = reactive({
  name: "", contact: "", phone: "", brandColor: "#2D6A4F",
  minorPolicy: { allowSelfPublish: true, allowVoiceClone: true, allowUpload: true, dailyGenerationLimit: 20 },
});

async function load() {
  loading.value = true;
  try {
    const [profile, auditData] = await Promise.all([
      api.get<{ organization: Organization }>("/api/org/v1/auth/me"),
      api.get<AuditLog[]>("/api/org/v1/audit"),
    ]);
    session.applyProfile({ ...profile, admin: session.admin!, permissions: session.permissions });
    Object.assign(form, {
      name: profile.organization.name,
      contact: profile.organization.contact,
      phone: profile.organization.phone,
      brandColor: profile.organization.brandColor,
      minorPolicy: profile.organization.minorPolicy || { allowSelfPublish: true, allowVoiceClone: true, allowUpload: true, dailyGenerationLimit: 20 },
    });
    audits.value = auditData;
  } catch (error) {
    toast.error(formatApiError(error));
  } finally {
    loading.value = false;
  }
}

async function save() {
  saving.value = true;
  try {
    const organization = await api.patch<Organization>("/api/org/v1/settings", form);
    session.organization = organization;
    toast.success("机构设置已保存");
    await load();
  } catch (error) {
    toast.error(formatApiError(error));
  } finally {
    saving.value = false;
  }
}

function date(value: string) {
  return new Intl.DateTimeFormat("zh-CN", { month: "short", day: "numeric", hour: "2-digit", minute: "2-digit" }).format(new Date(value));
}

onMounted(load);
</script>

<template>
  <div class="org-settings-view">
    <div class="org-page-head"><div><p class="org-eyebrow">SCHOOL GOVERNANCE</p><h2>设置与审计</h2><p>机构品牌、账号访问范围与关键操作记录。</p></div><button v-if="activeTab === 'settings'" class="org-primary" :disabled="saving" @click="save">{{ saving ? "保存中…" : "保存设置" }}</button></div>
    <div class="org-tabs"><button :class="{ active: activeTab === 'settings' }" @click="activeTab = 'settings'">机构设置</button><button :class="{ active: activeTab === 'audit' }" @click="activeTab = 'audit'">操作审计</button><button :class="{ active: activeTab === 'access' }" @click="activeTab = 'access'">访问与安全</button></div>
    <div v-if="loading" class="org-panel"><div class="skeleton org-skeleton-block" /></div>
    <template v-else-if="activeTab === 'settings'">
      <section class="org-settings-grid">
        <div class="org-panel"><div class="org-panel-head"><div><p class="org-eyebrow">SCHOOL PROFILE</p><h3>机构资料</h3></div></div><div class="org-form-grid"><label class="org-field full"><span>学校名称</span><input v-model="form.name" /></label><label class="org-field"><span>联系人</span><input v-model="form.contact" /></label><label class="org-field"><span>联系电话</span><input v-model="form.phone" /></label><label class="org-field"><span>品牌色</span><div class="org-color-field"><input v-model="form.brandColor" type="color" /><input v-model="form.brandColor" /></div></label><label class="org-field"><span>学校编码</span><input :value="session.organization?.code" disabled /></label></div><div class="org-info-box"><OrgIcon name="shield" :size="15" /><span>学校编码由平台开通，机构管理员不能自行修改，以避免租户串用。</span></div></div>
        <div class="org-settings-side"><div class="org-preview-card" :style="{ '--brand': form.brandColor }"><div class="org-preview-head"><span>{{ form.name.slice(0, 1) }}</span><div><strong>{{ form.name }}</strong><small>{{ session.organization?.code }} · 学校空间</small></div></div><div class="org-preview-body"><strong>把家乡写成一本书</strong><p>三年级 · 星光班 · 28 名学生</p><div><i /><i /><i /></div></div><small>品牌色会应用在学校空间和组织标识中</small></div><div class="org-info-panel"><OrgIcon name="building" :size="20" /><h3>机构信息边界</h3><p>品牌设置只影响本校空间，不改变公共站的星页品牌。学生作品公开仍使用星页审核与展示规范。</p></div></div>
      </section>
      <section class="org-panel org-minor-policy">
        <div class="org-panel-head"><div><p class="org-eyebrow">MINOR PROTECTION POLICY</p><h3>未成年人机构策略</h3><p>策略会实际拦截本校未成年成员的发布、上传、语音克隆与每日生成次数。</p></div><span class="org-status approved">服务端生效</span></div>
        <div class="org-form-grid">
          <label class="org-toggle-row"><span><strong>允许自行公开发布</strong><small>关闭后，未成年人仍需教师或监护人以其他方式提交作品</small></span><input v-model="form.minorPolicy.allowSelfPublish" type="checkbox" /></label>
          <label class="org-toggle-row"><span><strong>允许上传素材</strong><small>关闭后，未成年成员不能自行上传图片、音频或文件</small></span><input v-model="form.minorPolicy.allowUpload" type="checkbox" /></label>
          <label class="org-toggle-row"><span><strong>允许语音克隆</strong><small>关闭后，即使有监护授权也不能发起语音克隆</small></span><input v-model="form.minorPolicy.allowVoiceClone" type="checkbox" /></label>
          <label class="org-field"><span>每日生成次数上限 <small>0 表示不限</small></span><input v-model.number="form.minorPolicy.dailyGenerationLimit" type="number" min="0" max="100" /></label>
        </div>
        <div class="org-info-box"><OrgIcon name="shield" :size="15" /><span>儿童模式、监护授权和内容过滤仍会叠加执行，机构策略只能收紧、不能放宽平台安全底线。</span></div>
      </section>
    </template>
    <section v-else-if="activeTab === 'audit'" class="org-panel">
      <div class="org-panel-head"><div><p class="org-eyebrow">AUDIT LOG</p><h3>机构操作记录</h3></div><span class="org-status approved">只追加</span></div>
      <div v-if="audits.length" class="org-table-wrap"><table class="org-table"><thead><tr><th>操作</th><th>操作者</th><th>对象</th><th>说明</th><th>时间</th></tr></thead><tbody><tr v-for="audit in audits" :key="audit.id"><td><code>{{ audit.action }}</code></td><td>{{ audit.actorName }}</td><td>{{ audit.resourceType }} / {{ audit.resourceId }}</td><td>{{ audit.summary }}</td><td>{{ date(audit.createdAt) }}</td></tr></tbody></table></div>
      <div v-else class="org-empty"><OrgIcon name="shield" :size="26" /><strong>还没有机构操作记录</strong><p>导入成员、调整配额或修改设置后，记录会出现在这里。</p></div>
    </section>
    <section v-else class="org-access-grid">
      <article class="org-panel"><span class="org-access-icon"><OrgIcon name="shield" :size="22" /></span><h3>租户隔离</h3><p>所有成员、班级、课程、作品与配额查询都绑定当前 organization_id，不能通过 URL 参数切换学校。</p><span class="org-status approved">已启用</span></article>
      <article class="org-panel"><span class="org-access-icon"><OrgIcon name="users" :size="22" /></span><h3>角色边界</h3><p>机构所有者可管理成员与设置；教师负责班级与课程；学生的数据范围限定在自己的班级。</p><span class="org-status approved">已启用</span></article>
      <article class="org-panel"><span class="org-access-icon"><OrgIcon name="works" :size="22" /></span><h3>内容可见性</h3><p>校内作品默认只在校内空间展示。公开到作品广场需经过平台审核和监护人授权规则。</p><span class="org-status pending">演示策略</span></article>
      <article class="org-panel"><span class="org-access-icon"><OrgIcon name="clock" :size="22" /></span><h3>会话安全</h3><p>机构后台使用独立令牌存储与独立登录，不复用普通用户或平台管理员登录态。</p><span class="org-status approved">已启用</span></article>
    </section>
  </div>
</template>
