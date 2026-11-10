<script setup lang="ts">
import { computed, onMounted, reactive, ref, watch } from "vue";
import { formatApiError } from "@starpage/api-client";

import OrgIcon from "../components/OrgIcon.vue";
import OrgModal from "../components/OrgModal.vue";
import { api } from "../lib/api";
import { useOrgSession } from "../stores/session";
import { useOrgToast } from "../stores/toast";
import type { ClassGroup, MemberView } from "../types";

const session = useOrgSession();
const toast = useOrgToast();
const members = ref<MemberView[]>([]);
const classes = ref<ClassGroup[]>([]);
const loading = ref(true);
const query = ref("");
const role = ref("all");
const createOpen = ref(false);
const importOpen = ref(false);
const detail = ref<MemberView | null>(null);
const detailOpen = ref(false);
const importText = ref("姓名,手机号,角色\n李小雨,13800001112,student\n王一川,13800001113,teacher");
const importFailures = ref<string[]>([]);
const saving = ref(false);
const form = reactive({
  role: "student",
  name: "",
  phone: "",
  password: "",
  classIds: [] as string[],
  title: "",
  guardianName: "",
  guardianPhone: "",
  guardianRelation: "parent",
});
const guardianForm = reactive({ guardianName: "", guardianPhone: "", guardianRelation: "parent" });
const guardianSaving = ref(false);

const teachers = computed(() => members.value.filter((member) => member.member.role === "teacher"));
const students = computed(() => members.value.filter((member) => member.member.role === "student"));

async function load() {
  loading.value = true;
  try {
    const [memberData, classData] = await Promise.all([
      api.get<MemberView[]>("/api/org/v1/members", { q: query.value.trim(), role: role.value }),
      api.get<ClassGroup[]>("/api/org/v1/classes"),
    ]);
    members.value = memberData;
    classes.value = classData;
  } catch (error) {
    toast.error(formatApiError(error));
  } finally {
    loading.value = false;
  }
}

function openCreate(initialRole = "student") {
  Object.assign(form, { role: initialRole, name: "", phone: "", password: "", classIds: [], title: "", guardianName: "", guardianPhone: "", guardianRelation: "parent" });
  createOpen.value = true;
}

async function createMember() {
  if (!form.name.trim() || !/^1\d{10}$/.test(form.phone)) {
    toast.error("请填写姓名和有效手机号");
    return;
  }
  saving.value = true;
  try {
    await api.post("/api/org/v1/members", form);
    toast.success("成员已创建");
    createOpen.value = false;
    await load();
  } catch (error) {
    toast.error(formatApiError(error));
  } finally {
    saving.value = false;
  }
}

function parseImport() {
  const lines = importText.value.split(/\r?\n/).map((line) => line.trim()).filter(Boolean);
  return lines.slice(1).map((line) => {
    const [name, phone, roleValue, classNames] = line.split(",").map((cell) => cell.trim());
    return {
      name,
      phone,
      role: roleValue === "teacher" ? "teacher" : "student",
      password: "StarPage@2026",
      classIds: classes.value.filter((item) => classNames?.split(/[、/]/).includes(item.name)).map((item) => item.id),
    };
  });
}

async function importMembers() {
  const inputs = parseImport();
  if (!inputs.length) {
    toast.error("请粘贴至少一行成员数据");
    return;
  }
  saving.value = true;
  importFailures.value = [];
  try {
    const result = await api.post<{ created: MemberView[]; failed: string[] }>("/api/org/v1/members/import", inputs);
    importFailures.value = result.failed;
    toast.success(`成功导入 ${result.created.length} 位成员${result.failed.length ? `，${result.failed.length} 行需要检查` : ""}`);
    await load();
    if (!result.failed.length) importOpen.value = false;
  } catch (error) {
    toast.error(formatApiError(error));
  } finally {
    saving.value = false;
  }
}

async function toggleStatus(member: MemberView) {
  const next = member.member.status === "active" ? "disabled" : "active";
  if (!window.confirm(next === "disabled" ? `停用 ${member.user.nickname} 的机构账号？` : `恢复 ${member.user.nickname} 的机构账号？`)) return;
  try {
    await api.patch(`/api/org/v1/members/${member.member.id}/status`, { status: next });
    toast.success(next === "active" ? "成员已恢复" : "成员已停用");
    await load();
  } catch (error) {
    toast.error(formatApiError(error));
  }
}

function openDetail(member: MemberView) {
  detail.value = member;
  Object.assign(guardianForm, {
    guardianName: member.member.guardianName || "",
    guardianPhone: member.member.guardianPhone || "",
    guardianRelation: member.member.guardianRelation || "parent",
  });
  detailOpen.value = true;
}

async function saveGuardian() {
  if (!detail.value || guardianSaving.value) return;
  if (!guardianForm.guardianName.trim() || !/^1\d{10}$/.test(guardianForm.guardianPhone.trim())) {
    toast.error("请填写家长姓名和有效手机号");
    return;
  }
  guardianSaving.value = true;
  try {
    const updated = await api.patch<MemberView>(`/api/org/v1/members/${detail.value.member.id}/guardian`, guardianForm);
    detail.value = updated;
    toast.success("家长信息已保存");
    await load();
  } catch (error) {
    toast.error(formatApiError(error));
  } finally {
    guardianSaving.value = false;
  }
}

function date(value?: string) {
  if (!value) return "—";
  return new Intl.DateTimeFormat("zh-CN", { year: "numeric", month: "short", day: "numeric" }).format(new Date(value));
}

watch(role, load);
onMounted(load);
</script>

<template>
  <div class="org-members-view">
    <div class="org-page-head"><div><p class="org-eyebrow">PEOPLE & ACCESS</p><h2>{{ session.admin?.role === 'teacher' ? '我的班级学生' : '教师与学生' }}</h2><p>{{ session.admin?.role === 'teacher' ? '只显示你负责班级中的学生与家长信息。' : '账号只在当前学校租户内有效。支持单个添加与批量导入。' }}</p></div><div class="org-head-actions"><button v-if="session.can('members.write')" class="org-secondary" @click="importOpen = true"><OrgIcon name="upload" :size="15" /> 批量导入</button><button v-if="session.can('members.write')" class="org-primary" @click="openCreate()"><OrgIcon name="plus" :size="15" /> 添加成员</button></div></div>
    <div class="org-stat-strip"><div><span>教师</span><strong>{{ teachers.length }}</strong></div><div><span>学生</span><strong>{{ students.length }}</strong></div><div><span>班级</span><strong>{{ classes.length }}</strong></div><div><span>待分配</span><strong>{{ members.filter((member) => !member.member.classIds?.length).length }}</strong></div></div>
    <div class="org-filter-bar"><label class="org-search"><OrgIcon name="search" :size="16" /><input v-model="query" placeholder="搜索姓名或手机号" @keyup.enter="load" /></label><label class="org-select"><OrgIcon name="users" :size="15" /><select v-model="role"><option value="all">全部角色</option><option value="teacher">教师</option><option value="student">学生</option></select></label><button class="org-secondary small" @click="load">搜索</button></div>
    <section class="org-panel">
      <div v-if="loading" class="org-table-loading"><div v-for="i in 5" :key="i" class="skeleton" /></div>
      <div v-else-if="members.length" class="org-table-wrap"><table class="org-table"><thead><tr><th>成员</th><th>角色</th><th>班级</th><th>账号状态</th><th>创建时间</th><th>操作</th></tr></thead><tbody><tr v-for="member in members" :key="member.member.id"><td><div class="org-member-cell"><span class="org-avatar small" :class="member.member.role">{{ member.user.nickname.slice(0, 1) }}</span><div><strong>{{ member.user.nickname }}</strong><small>{{ member.user.phone }}</small></div></div></td><td><span class="org-role" :class="member.member.role">{{ member.member.role === "teacher" ? "教师" : "学生" }}</span></td><td><div class="org-class-tags"><span v-for="classID in member.member.classIds" :key="classID">{{ classes.find((item) => item.id === classID)?.name || "未命名班级" }}</span><small v-if="!member.member.classIds?.length">未分配</small></div></td><td><span class="org-status" :class="member.member.status">{{ member.member.status === "active" ? "正常" : "已停用" }}</span></td><td>{{ date(member.member.createdAt) }}</td><td><div class="org-table-actions"><button @click="openDetail(member)"><OrgIcon name="eye" :size="15" /></button><button v-if="session.can('members.write')" @click="toggleStatus(member)"><OrgIcon :name="member.member.status === 'active' ? 'x' : 'check'" :size="15" /></button></div></td></tr></tbody></table></div>
      <div v-else class="org-empty"><OrgIcon name="users" :size="26" /><strong>还没有教师或学生</strong><p>添加第一个成员，或使用 Excel/CSV 数据批量导入。</p></div>
    </section>

    <OrgModal :open="createOpen" title="添加机构成员" subtitle="NEW MEMBER" width="580px" @close="createOpen = false">
      <div class="org-form-grid"><label class="org-field"><span>成员角色</span><select v-model="form.role"><option value="student">学生</option><option value="teacher">教师</option></select></label><label class="org-field"><span>姓名</span><input v-model="form.name" placeholder="请输入真实姓名" /></label><label class="org-field"><span>手机号</span><input v-model="form.phone" inputmode="numeric" maxlength="11" placeholder="用于登录的 11 位手机号" /></label><label class="org-field"><span>初始密码</span><input v-model="form.password" placeholder="留空则使用 StarPage@2026" /></label><label v-if="form.role === 'teacher'" class="org-field full"><span>教师职务</span><input v-model="form.title" placeholder="例如：信息科技教师" /></label><template v-if="form.role === 'student'"><label class="org-field"><span>家长姓名</span><input v-model="form.guardianName" maxlength="30" placeholder="选填，可后续补充" /></label><label class="org-field"><span>家长手机号</span><input v-model="form.guardianPhone" inputmode="numeric" maxlength="11" placeholder="选填" /></label><label class="org-field full"><span>与学生的关系</span><select v-model="form.guardianRelation"><option value="parent">父母</option><option value="guardian">其他监护人</option><option value="teacher">教师</option></select></label></template><label class="org-field full"><span>加入班级 <small>可多选</small></span><div class="org-checklist"><label v-for="classItem in classes" :key="classItem.id"><input v-model="form.classIds" type="checkbox" :value="classItem.id" />{{ classItem.name }}</label><small v-if="!classes.length">还没有班级，可先在课程与班级中创建。</small></div></label></div>
      <div class="org-info-box"><OrgIcon name="shield" :size="15" /><span>新成员首次登录后应修改初始密码。账号和班级归属都会记录机构审计。</span></div>
      <template #footer><button class="org-secondary" @click="createOpen = false">取消</button><button class="org-primary" :disabled="saving" @click="createMember">{{ saving ? "创建中…" : "创建成员" }}</button></template>
    </OrgModal>

    <OrgModal :open="importOpen" title="批量导入成员" subtitle="BULK IMPORT" width="680px" @close="importOpen = false">
      <div class="org-import-guide"><strong>CSV 列顺序</strong><span>姓名, 手机号, 角色(student/teacher), 班级名称（可选）</span></div>
      <textarea v-model="importText" class="org-import-textarea" rows="10" spellcheck="false" />
      <div v-if="importFailures.length" class="org-import-errors"><strong>需要检查的行</strong><span v-for="failure in importFailures" :key="failure">{{ failure }}</span></div>
      <template #footer><button class="org-secondary" @click="importOpen = false">取消</button><button class="org-primary" :disabled="saving" @click="importMembers">{{ saving ? "正在导入…" : "开始导入" }}</button></template>
    </OrgModal>

    <OrgModal :open="detailOpen" :title="detail ? detail.user.nickname : '成员详情'" subtitle="MEMBER PROFILE" width="560px" @close="detailOpen = false">
      <template v-if="detail"><div class="org-member-profile"><span class="org-avatar large" :class="detail.member.role">{{ detail.user.nickname.slice(0, 1) }}</span><div><h3>{{ detail.user.nickname }}</h3><p>{{ detail.user.phone }}</p><div><span class="org-role" :class="detail.member.role">{{ detail.member.role === "teacher" ? "教师" : "学生" }}</span><span class="org-status" :class="detail.member.status">{{ detail.member.status === "active" ? "正常" : "已停用" }}</span></div></div></div><dl class="org-detail-list"><div><dt>所属班级</dt><dd>{{ detail.member.classIds?.map((id) => classes.find((item) => item.id === id)?.name).join("、") || "未分配" }}</dd></div><div><dt>家长 / 监护人</dt><dd>{{ detail.member.guardianName ? `${detail.member.guardianName}（${detail.member.guardianRelation || "监护人"}） · ${detail.member.guardianPhone}` : "未填写" }}</dd></div><div><dt>加入时间</dt><dd>{{ date(detail.member.createdAt) }}</dd></div><div><dt>账号 ID</dt><dd>{{ detail.user.id }}</dd></div></dl><div v-if="detail.member.role === 'student' && session.can('members.write')" class="org-guardian-editor"><p class="org-eyebrow">GUARDIAN CONTACT</p><div class="org-form-grid"><label class="org-field"><span>家长姓名</span><input v-model="guardianForm.guardianName" maxlength="30" /></label><label class="org-field"><span>家长手机号</span><input v-model="guardianForm.guardianPhone" inputmode="numeric" maxlength="11" /></label><label class="org-field full"><span>关系</span><select v-model="guardianForm.guardianRelation"><option value="parent">父母</option><option value="guardian">其他监护人</option><option value="teacher">教师</option></select></label></div><button class="org-primary small" :disabled="guardianSaving" @click="saveGuardian">{{ guardianSaving ? "保存中…" : "保存家长信息" }}</button></div></template>
      <template #footer><button class="org-secondary" @click="detailOpen = false">关闭</button></template>
    </OrgModal>
  </div>
</template>
