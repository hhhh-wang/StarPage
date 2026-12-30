<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, reactive, ref, watch } from "vue";
import { ApiError, formatApiError } from "@starpage/api-client";
import OrgIcon from "../components/OrgIcon.vue";
import OrgModal from "../components/OrgModal.vue";
import { api } from "../lib/api";
import { useOrgSession } from "../stores/session";
import { useOrgToast } from "../stores/toast";
import type { ClassGroup } from "../types";
import { createRequestKey, guardianInput, importHeader, importRowsText, matchesExpectation, memberInput, parseMembersCSV, readClasses, readMembers, sameGuardian, validatePassword, withoutPassword } from "./members/model";
import type { GuardianInput, ImportRow, MemberExpectation, MemberInput, MemberRecord } from "./members/model";
import "./members/members.css";

type Operation = { requestKey: string; kind: string; resourceId: string; status: string };
type PendingMutation =
  | { kind: "create"; identity: string; requestKey: string; expected: MemberExpectation }
  | { kind: "import"; identity: string; expected: Array<{ line: number; requestKey: string; input: MemberExpectation }>; verified: string[] }
  | { kind: "status"; identity: string; requestKey: string; memberId: string; name: string; status: string }
  | { kind: "guardian"; identity: string; requestKey: string; memberId: string; name: string; input: GuardianInput };

const session = useOrgSession(), toast = useOrgToast();
const members = ref<MemberRecord[]>([]), classes = ref<ClassGroup[]>([]);
const membersLoading = ref(false), classesLoading = ref(false), membersLoaded = ref(false), classesLoaded = ref(false);
const membersError = ref(""), classesError = ref(""), message = ref("");
const query = ref(""), role = ref("all"), page = ref(1);
const appliedFilters = ref({ q: "", role: "all" });
const statusFilter = ref("all");
const classFilter = ref<string | null>("");
const classQuery = ref("");
const searchInput = ref<HTMLInputElement | null>(null);
const listRegion = ref<HTMLElement | null>(null);
const createOpen = ref(false), importOpen = ref(false), detailOpen = ref(false), statusOpen = ref(false);
const detail = ref<MemberRecord | null>(null), statusTarget = ref<{ record: MemberRecord; next: string } | null>(null);
const createError = ref(""), importError = ref(""), guardianError = ref(""), statusError = ref(""), detailError = ref("");
const guardianNotice = ref("");
const importText = ref(importHeader), importPassword = ref(""), importFailures = ref<string[]>([]), importSummary = ref("");
const saving = ref(false), activeMutation = ref(""), checking = ref(false), detailLoading = ref(false);
const pendingMutation = ref<PendingMutation | null>(null), checkError = ref(""), checkMessage = ref("");
const form = reactive<MemberInput>({ role: "student", name: "", phone: "", password: "", classIds: [], title: "", guardianName: "", guardianPhone: "", guardianRelation: "parent" });
const guardianForm = reactive<GuardianInput>({ guardianName: "", guardianPhone: "", guardianRelation: "parent" });
let membersVersion = 0, classesVersion = 0, detailVersion = 0, mutationVersion = 0, checkVersion = 0, disposed = false;
const canRead = computed(() => session.can("members.read"));
const canReadClasses = computed(() => session.can("classes.read"));
const canWrite = computed(() => canRead.value && session.can("members.write"));
const teacher = computed(() => session.admin?.role === "teacher");
const mutationLocked = computed(() => saving.value || checking.value || !!pendingMutation.value);
const matchingMembers = computed(() => members.value.filter(({ member }) => {
  if (statusFilter.value !== "all" && member.status !== statusFilter.value) return false;
  if (classFilter.value === null) return !member.classIds?.length;
  return !classFilter.value || member.classIds?.includes(classFilter.value);
}));
const teachers = computed(() => matchingMembers.value.filter(row => row.member.role === "teacher"));
const students = computed(() => matchingMembers.value.filter(row => row.member.role === "student"));
const unassigned = computed(() => matchingMembers.value.filter(row => !row.member.classIds?.length).length);
const pageSize = 20;
const pageCount = computed(() => Math.max(1, Math.ceil(matchingMembers.value.length / pageSize)));
const visibleMembers = computed(() => matchingMembers.value.slice((page.value - 1) * pageSize, page.value * pageSize));
const serverFiltered = computed(() => !!appliedFilters.value.q || (!teacher.value && appliedFilters.value.role !== "all"));
const filtered = computed(() => serverFiltered.value || statusFilter.value !== "all" || classFilter.value !== "");
const classNames = computed(() => {
  const counts = new Map<string, number>();
  for (const { name } of classes.value) counts.set(name, (counts.get(name) ?? 0) + 1);
  return new Map(classes.value.map(({ id, name }) => [id, counts.get(name) === 1 ? name : `${name}（${id}）`]));
});
const classChoices = computed(() => {
  const term = classQuery.value.trim().toLowerCase();
  return term ? classes.value.filter(item => `${item.name} ${item.id}`.toLowerCase().includes(term)) : classes.value;
});
const pendingGuardian = computed(() => pendingMutation.value?.kind === "guardian" && pendingMutation.value.memberId === detail.value?.member.id);
const importPreview = computed(() => {
  if (!importOpen.value || !importPassword.value || pendingMutation.value) return null;
  // 先校验共用密码，避免在每一行重复显示同一个密码错误。
  try { validatePassword(importPassword.value); } catch { return null; }
  const { rows, errors } = parseMembersCSV(importText.value, classes.value, importPassword.value);
  const teacherCount = rows.filter(row => row.input.role === "teacher").length;
  return { count: rows.length, teacherCount, studentCount: rows.length - teacherCount, errors };
});
const importIssues = computed(() => importFailures.value.length ? importFailures.value : importPreview.value?.errors ?? []);
const vRevealFeedback = {
  mounted(element: HTMLElement) {
    element.scrollIntoView({ block: "nearest" });
  },
};

function identity() { return `${session.admin?.id || ""}:${session.organization?.id || ""}:${session.generation}:${session.admin?.role || ""}`; }
function current(account: string) { return !disposed && account === identity() && canRead.value; }
function currentWrite(account: string, version: number) { return current(account) && canWrite.value && version === mutationVersion; }
function scopeRows(value: unknown) { return readMembers(value, session.organization?.id || "", teacher.value); }
function matchesFilter(row: MemberRecord) {
  return (appliedFilters.value.role === "all" || row.member.role === appliedFilters.value.role) &&
    `${row.user.nickname} ${row.user.phone}`.toLowerCase().includes(appliedFilters.value.q.toLowerCase());
}
function applySnapshot(rows: MemberRecord[]) {
  members.value = rows.filter(matchesFilter); membersLoaded.value = true; membersError.value = "";
  page.value = Math.min(page.value, pageCount.value);
}
function updateRecord(record: MemberRecord) {
  const present = members.value.some(row => row.member.id === record.member.id);
  const rows = matchesFilter(record)
    ? members.value.map(row => row.member.id === record.member.id ? record : row)
    : members.value.filter(row => row.member.id !== record.member.id);
  if (!present && matchesFilter(record)) rows.push(record);
  members.value = rows.sort((a, b) => Date.parse(b.member.createdAt) - Date.parse(a.member.createdAt));
  if (detail.value?.member.id === record.member.id) detail.value = record;
  page.value = Math.min(page.value, pageCount.value);
}

async function loadMembers() {
  if (!canRead.value || disposed) return;
  const version = ++membersVersion, account = identity(), filters = { q: query.value.trim(), role: teacher.value ? "student" : role.value };
  membersLoading.value = true; membersError.value = "";
  try {
    const response = await api.get<unknown>("/api/org/v1/members", filters);
    if (!current(account) || version !== membersVersion) return;
    const rows = scopeRows(response);
    appliedFilters.value = filters; members.value = rows; membersLoaded.value = true; page.value = 1;
  } catch (failure) {
    if (current(account) && version === membersVersion) membersError.value = formatApiError(failure);
  } finally { if (version === membersVersion) membersLoading.value = false; }
}
function clearFilters() {
  query.value = "";
  classFilter.value = "";
  statusFilter.value = "all";
  if (role.value !== "all") role.value = "all";
  else if (serverFiltered.value || membersError.value) void loadMembers();
  searchInput.value?.focus();
}
function changePage(next: number) {
  page.value = Math.max(1, Math.min(next, pageCount.value));
  listRegion.value?.focus({ preventScroll: true });
  listRegion.value?.scrollIntoView({ block: "start" });
}
async function loadClasses() {
  if (!canReadClasses.value || disposed) return;
  const version = ++classesVersion, account = identity();
  classesLoading.value = true; classesError.value = "";
  try {
    const response = await api.get<unknown>("/api/org/v1/classes");
    if (disposed || identity() !== account || version !== classesVersion || !canReadClasses.value) return;
    classes.value = readClasses(response, session.organization?.id || ""); classesLoaded.value = true;
  } catch (failure) {
    if (!disposed && identity() === account && version === classesVersion) classesError.value = formatApiError(failure);
  } finally { if (version === classesVersion) classesLoading.value = false; }
}
async function load() { if (canRead.value) await Promise.allSettled([loadMembers(), loadClasses()]); }
function className(id: string) {
  return classNames.value.get(id) || (!canReadClasses.value ? `班级 ID：${id}` : !classesLoaded.value ? "班级目录未读取" : `班级已不可用（${id}）`);
}
function checkClassSelection(ids: string[]) {
  if (ids.length && (!canReadClasses.value || !classesLoaded.value || classesLoading.value || classesError.value)) {
    throw new Error("班级目录尚未确认，请重新读取后再提交班级分配。");
  }
}
function closeCreate() { if (saving.value || checking.value) return; createOpen.value = false; form.password = ""; }
function closeImport() { if (saving.value || checking.value) return; importOpen.value = false; importPassword.value = ""; }
function closeDetail() { if (saving.value || checking.value || detailLoading.value) return; detailOpen.value = false; detailVersion++; }
function closeStatus() { if (saving.value || checking.value) return; statusOpen.value = false; }
function openCreate(initialRole: "student" | "teacher" = "student") {
  if (!canWrite.value || mutationLocked.value) return;
  Object.assign(form, { role: initialRole, name: "", phone: "", password: "", classIds: [], title: "", guardianName: "", guardianPhone: "", guardianRelation: "parent" });
  classQuery.value = ""; createError.value = ""; createOpen.value = true;
}
function openImport() {
  if (!canWrite.value || mutationLocked.value) return;
  if (importText.value === importHeader) importSummary.value = "";
  importError.value = ""; importOpen.value = true;
}
function clearImportFeedback() {
  importError.value = "";
  importSummary.value = "";
  importFailures.value = [];
}
function fillGuardian(record: MemberRecord) {
  Object.assign(guardianForm, { guardianName: record.member.guardianName || "", guardianPhone: record.member.guardianPhone || "", guardianRelation: record.member.guardianRelation || "parent" });
}
function openDetail(record: MemberRecord) {
  if (!canRead.value || saving.value || checking.value || detailLoading.value) return;
  guardianNotice.value = "";
  detailVersion++; detail.value = record; fillGuardian(record); guardianError.value = ""; detailError.value = ""; detailOpen.value = true;
}
async function readCurrentMember(record: MemberRecord) {
  const response = await api.get<unknown>("/api/org/v1/members", { q: record.user.phone, role: teacher.value ? "student" : "all" });
  return response;
}
async function refreshDetail() {
  if (!detail.value || !canRead.value || mutationLocked.value || detailLoading.value) return;
  const record = detail.value, account = identity(), version = ++detailVersion;
  detailLoading.value = true; detailError.value = ""; guardianNotice.value = "";
  try {
    const response = await readCurrentMember(record);
    if (!current(account) || version !== detailVersion || !detailOpen.value) return;
    const updated = scopeRows(response).find(row => row.member.id === record.member.id);
    if (!updated) throw new Error("该成员已不可访问，请重新读取成员列表。");
    updateRecord(updated); detail.value = updated; fillGuardian(updated); guardianError.value = "";
  } catch (failure) { if (current(account) && version === detailVersion) detailError.value = formatApiError(failure); }
  finally { if (version === detailVersion) detailLoading.value = false; }
}
function openStatus(record: MemberRecord) {
  if (!canWrite.value || mutationLocked.value || membersLoading.value || membersError.value) return;
  statusTarget.value = { record, next: record.member.status === "active" ? "disabled" : "active" };
  statusError.value = ""; statusOpen.value = true;
}

function unknownWrite(failure: unknown) {
  return !(failure instanceof ApiError) || failure.commitUnconfirmed || failure.status >= 500 || failure.status === 408 || failure.status < 100 || failure.status >= 200 && failure.status < 300;
}
function markUnconfirmed(value: PendingMutation, failure: unknown) {
  pendingMutation.value = value; checkError.value = formatApiError(failure); checkMessage.value = "提交结果尚未确认。请查询成员记录核对后再继续变更。";
  form.password = ""; importPassword.value = "";
}
function startMutation(kind: string) {
  saving.value = true; activeMutation.value = kind; message.value = ""; checkError.value = ""; checkMessage.value = "";
  return { version: ++mutationVersion, account: identity() };
}
function finishMutation(version: number) { if (version === mutationVersion) { saving.value = false; activeMutation.value = ""; } }

async function createMember() {
  if (!canWrite.value || mutationLocked.value) return;
  createError.value = ""; let input: MemberInput;
  try { checkClassSelection(form.classIds); input = memberInput(form, classes.value); }
  catch (failure) { createError.value = formatApiError(failure); return; }
  const { account, version } = startMutation("create");
  let pending: PendingMutation | null = null;
  try {
    const response = await api.get<unknown>("/api/org/v1/members", { q: input.phone, role: "all" });
    if (!currentWrite(account, version)) return;
    const baseline = scopeRows(response);
    if (baseline.some(row => row.user.phone === input.phone)) throw new ApiError("该手机号已存在于当前机构，请查询已有成员。", 409, 1409);
    const requestKey = createRequestKey();
    pending = { kind: "create", identity: account, requestKey, expected: withoutPassword(input) };
    const result = await api.post<unknown>("/api/org/v1/members", { ...input, requestKey });
    if (!currentWrite(account, version)) return;
    const created = scopeRows([result])[0]!;
    if (!matchesExpectation(created, pending.expected)) throw new Error("返回的成员资料与本次提交不一致。");
    updateRecord(created); form.password = ""; createOpen.value = false; message.value = "成员已创建。"; toast.success("成员已创建");
    await loadMembers();
  } catch (failure) {
    if (!currentWrite(account, version)) return;
    if (pending && unknownWrite(failure)) markUnconfirmed(pending, failure);
    else createError.value = formatApiError(failure);
  } finally { finishMutation(version); input.password = ""; }
}

async function importMembers() {
  if (!canWrite.value || mutationLocked.value) return;
  clearImportFeedback();
  let rows: ImportRow[];
  try {
    validatePassword(importPassword.value);
    const parsed = parseMembersCSV(importText.value, classes.value, importPassword.value);
    if (parsed.errors.length) { importFailures.value = parsed.errors; return; }
    rows = parsed.rows; checkClassSelection(rows.flatMap(row => row.input.classIds));
  } catch (failure) { importError.value = formatApiError(failure); return; }
  const { account, version } = startMutation("import");
  let pending: PendingMutation | null = null;
  try {
    const response = await api.get<unknown>("/api/org/v1/members", { role: "all" });
    if (!currentWrite(account, version)) return;
    const baseline = scopeRows(response);
    const existing = rows.filter(row => baseline.some(record => record.user.phone === row.input.phone));
    if (existing.length) { importFailures.value = existing.map(row => `第 ${row.line} 行：手机号已存在于当前机构，请移除这一行后再导入。`); return; }
    const inputs = rows.map(row => ({ ...row.input, requestKey: createRequestKey() }));
    pending = { kind: "import", identity: account, expected: rows.map((row, index) => ({ line: row.line, input: withoutPassword(row.input), requestKey: inputs[index]!.requestKey })), verified: [] };
    const result = await api.post<{ created: unknown; failed: unknown }>("/api/org/v1/members/import", inputs);
    if (!currentWrite(account, version)) return;
    if (!result || !Array.isArray(result.failed) || result.failed.some(failure => typeof failure !== "string")) throw new Error("导入结果不完整，需要查询核对。");
    const created = scopeRows(result.created);
    if (created.length + result.failed.length !== rows.length || created.some(record => !rows.some(row => matchesExpectation(record, row.input)))) throw new Error("导入结果与本次提交的行不一致，需要查询核对。");
    created.forEach(updateRecord);
    const remaining = rows.filter(row => !created.some(record => matchesExpectation(record, row.input)));
    importFailures.value = result.failed as string[]; importText.value = importRowsText(remaining); importPassword.value = "";
    importSummary.value = `已导入 ${created.length} 位成员${remaining.length ? `；输入区仅保留 ${remaining.length} 行失败数据，修正后可重新导入。` : "。"}`;
    if (created.length) {
      message.value = importSummary.value;
      toast.success(`成功导入 ${created.length} 位成员`);
    } else {
      importSummary.value = "本次导入全部失败，已保留所有数据，请检查失败行后重试。";
      toast.error("成员导入失败");
    }
    if (!remaining.length) importOpen.value = false;
    await loadMembers();
  } catch (failure) {
    if (!currentWrite(account, version)) return;
    if (pending && unknownWrite(failure)) markUnconfirmed(pending, failure);
    else importError.value = formatApiError(failure);
  } finally { finishMutation(version); rows.forEach(row => row.input.password = ""); }
}

async function confirmStatus() {
  if (!statusTarget.value || !canWrite.value || mutationLocked.value) return;
  const target = statusTarget.value, { account, version } = startMutation("status");
  statusError.value = ""; let sent = false;
  const pending: PendingMutation = { kind: "status", identity: account, requestKey: createRequestKey(), memberId: target.record.member.id, name: target.record.user.nickname, status: target.next };
  try {
    const response = await readCurrentMember(target.record);
    if (!currentWrite(account, version)) return;
    const currentRecord = scopeRows(response).find(row => row.member.id === target.record.member.id);
    if (!currentRecord) throw new ApiError("该成员已不可访问，请重新读取成员列表。", 404, 1404);
    updateRecord(currentRecord);
    if (currentRecord.member.status !== target.record.member.status) throw new ApiError("账号状态已变化，请关闭确认窗并重新查看。", 409, 1409);
    sent = true;
    const result = await api.patch<unknown>(`/api/org/v1/members/${target.record.member.id}/status`, { status: target.next, expectedStatus: target.record.member.status, requestKey: pending.requestKey });
    if (!currentWrite(account, version)) return;
    const updated = scopeRows([result])[0]!;
    if (updated.member.id !== target.record.member.id || updated.member.status !== target.next) throw new Error("返回的账号状态与本次提交不一致。");
    updateRecord(updated); statusOpen.value = false; message.value = target.next === "active" ? "成员账号已恢复。" : "成员账号已停用。"; toast.success(message.value);
    await loadMembers();
  } catch (failure) {
    if (!currentWrite(account, version)) return;
    if (sent && unknownWrite(failure)) markUnconfirmed(pending, failure);
    else statusError.value = formatApiError(failure);
  } finally { finishMutation(version); }
}

async function saveGuardian() {
  if (!detail.value || detail.value.member.role !== "student" || !canWrite.value || mutationLocked.value || detailLoading.value) return;
  guardianNotice.value = "";
  guardianError.value = ""; let input: GuardianInput;
  try { input = guardianInput(guardianForm); } catch (failure) { guardianError.value = formatApiError(failure); return; }
  const record = detail.value, { account, version } = startMutation("guardian");
  const expectedGuardian = { guardianName: record.member.guardianName || "", guardianPhone: record.member.guardianPhone || "", guardianRelation: record.member.guardianRelation || "" };
  let sent = false;
  const pending: PendingMutation = { kind: "guardian", identity: account, requestKey: createRequestKey(), memberId: record.member.id, name: record.user.nickname, input };
  try {
    const response = await readCurrentMember(record);
    if (!currentWrite(account, version)) return;
    const latest = scopeRows(response).find(row => row.member.id === record.member.id);
    if (!latest) throw new ApiError("该成员已不可访问，请重新读取成员列表。", 404, 1404);
    updateRecord(latest);
    if (!sameGuardian(latest, { ...expectedGuardian, guardianRelation: expectedGuardian.guardianRelation || "parent" })) {
      throw new ApiError("家长资料已更新。请核对上方当前资料，或重新读取成员详情后再保存。", 409, 1409);
    }
    sent = true;
    const result = await api.patch<unknown>(`/api/org/v1/members/${record.member.id}/guardian`, { ...input, expectedGuardian, requestKey: pending.requestKey });
    if (!currentWrite(account, version)) return;
    const updated = scopeRows([result])[0]!;
    if (updated.member.id !== record.member.id || !sameGuardian(updated, input)) throw new Error("返回的家长资料与本次提交不一致。");
    updateRecord(updated); fillGuardian(updated); message.value = "家长信息已保存。"; toast.success("家长信息已保存");
    guardianNotice.value = message.value;
    await loadMembers();
  } catch (failure) {
    if (!currentWrite(account, version)) return;
    if (sent && unknownWrite(failure)) markUnconfirmed(pending, failure);
    else guardianError.value = formatApiError(failure);
  } finally { finishMutation(version); }
}

async function lookupOperation(requestKey: string) {
  try {
    const operation = await api.get<Operation>(`/api/org/v1/operations/${encodeURIComponent(requestKey)}`);
    if (operation?.requestKey !== requestKey || operation.kind !== "member.create" || operation.status !== "succeeded" || !operation.resourceId) throw new Error("操作记录与本次成员创建不一致，请继续核对。");
    return operation;
  } catch (failure) { if (failure instanceof ApiError && failure.status === 404) return null; throw failure; }
}
async function lookupMemberResult(requestKey: string) {
  try {
    const result = await api.get<unknown>(`/api/org/v1/member-commands/${encodeURIComponent(requestKey)}`);
    return scopeRows([result])[0] || null;
  } catch (failure) {
    if (failure instanceof ApiError && failure.status === 404) return null;
    throw failure;
  }
}
async function reconcileMutation() {
  const pending = pendingMutation.value;
  if (!pending || saving.value || checking.value || !current(pending.identity)) return;
  const version = ++checkVersion, readVersion = membersVersion;
  checking.value = true; checkError.value = "";
  try {
    let operations: Array<Operation | null> = [];
    if (pending.kind === "create") operations = [await lookupOperation(pending.requestKey)];
    if (pending.kind === "import") operations = await Promise.all(pending.expected.map(row => lookupOperation(row.requestKey)));
    const original = pending.kind === "status" || pending.kind === "guardian" ? await lookupMemberResult(pending.requestKey) : null;
    if (!current(pending.identity) || version !== checkVersion || pendingMutation.value !== pending) return;
    const response = await api.get<unknown>("/api/org/v1/members", { role: "all" });
    if (!current(pending.identity) || version !== checkVersion || pendingMutation.value !== pending) return;
    const rows = scopeRows(response);
    if (readVersion === membersVersion) { membersVersion++; membersLoading.value = false; applySnapshot(rows); }
    let confirmed = false;
    if (pending.kind === "create") {
      const operation = operations[0];
      const row = operation && rows.find(record => record.member.id === operation.resourceId && matchesExpectation(record, pending.expected));
      confirmed = !!row; if (row) updateRecord(row);
      checkMessage.value = row ? "创建操作和成员资料一致，创建结果已核对。" : "尚未查到一致的创建操作和成员记录，结果仍未确认。可以继续查询核对。";
    } else if (pending.kind === "import") {
      pending.verified = pending.expected.filter((row, index) => operations[index] && rows.some(record => record.member.id === operations[index]!.resourceId && matchesExpectation(record, row.input))).map(row => row.input.phone);
      confirmed = pending.verified.length === pending.expected.length;
      checkMessage.value = `已核对 ${pending.verified.length} / ${pending.expected.length} 行创建操作和成员记录${confirmed ? "，导入结果已确认。" : "；其余行结果仍未确认，请继续查询。"}`;
      importFailures.value = pending.expected.filter(row => !pending.verified.includes(row.input.phone)).map(row => `第 ${row.line} 行：${row.input.name} 的导入结果仍未确认。`);
      if (confirmed) { importText.value = importHeader; importSummary.value = checkMessage.value; }
    } else {
      const row = rows.find(record => record.member.id === pending.memberId);
      if (row) updateRecord(row);
      confirmed = !!original && original.member.id === pending.memberId && (pending.kind === "status" ? original.member.status === pending.status : sameGuardian(original, pending.input));
      const currentMatches = !!row && (pending.kind === "status" ? row.member.status === pending.status : sameGuardian(row, pending.input));
      checkMessage.value = confirmed ? `${pending.name} 的${pending.kind === "status" ? "账号状态" : "家长信息"}原操作已核对${currentMatches ? "。" : "；当前资料已有后续变更，列表显示最新状态。"}` : "尚未查到一致的原操作结果，请继续查询核对。";
      if (confirmed && pending.kind === "guardian" && detail.value?.member.id === pending.memberId) {
        guardianNotice.value = checkMessage.value;
        if (currentMatches && row) fillGuardian(row);
      }
    }
    if (confirmed) {
      message.value = checkMessage.value; pendingMutation.value = null; checkMessage.value = "";
      if (pending.kind === "create") createOpen.value = false;
      if (pending.kind === "import") importOpen.value = false;
      if (pending.kind === "status") statusOpen.value = false;
    }
  } catch (failure) { if (current(pending.identity) && version === checkVersion) checkError.value = formatApiError(failure); }
  finally { if (version === checkVersion) checking.value = false; }
}

function reset() {
  membersVersion++; classesVersion++; detailVersion++; mutationVersion++; checkVersion++;
  membersLoading.value = false; classesLoading.value = false; saving.value = false; checking.value = false; detailLoading.value = false;
  members.value = []; classes.value = []; membersLoaded.value = false; classesLoaded.value = false;
  membersError.value = ""; classesError.value = ""; message.value = ""; checkError.value = ""; checkMessage.value = "";
  createError.value = ""; importError.value = ""; guardianError.value = ""; statusError.value = ""; detailError.value = "";
  createOpen.value = false; importOpen.value = false; detailOpen.value = false; statusOpen.value = false; detail.value = null; statusTarget.value = null;
  pendingMutation.value = null; activeMutation.value = ""; importFailures.value = []; importSummary.value = ""; importText.value = importHeader; importPassword.value = "";
  Object.assign(form, { role: "student", name: "", phone: "", password: "", classIds: [], title: "", guardianName: "", guardianPhone: "", guardianRelation: "parent" });
  Object.assign(guardianForm, { guardianName: "", guardianPhone: "", guardianRelation: "parent" });
  query.value = ""; role.value = "all"; page.value = 1; appliedFilters.value = { q: "", role: "all" };
  statusFilter.value = "all"; classFilter.value = ""; classQuery.value = ""; guardianNotice.value = "";
}
function date(value?: string) { return value && !value.startsWith("0001-") && Number.isFinite(Date.parse(value)) ? new Date(value).toLocaleDateString("zh-CN") : "—"; }
function relation(value?: string) { return ({ parent: "父母", guardian: "其他监护人", teacher: "教师" } as Record<string, string>)[value || ""] || "监护人"; }
function number(value: number) { return value.toLocaleString("zh-CN"); }
watch(role, () => { if (canRead.value) void loadMembers(); });
watch([classFilter, statusFilter], () => { page.value = 1; });
watch(() => `${identity()}:${canRead.value}:${canReadClasses.value}:${canWrite.value}`, () => { reset(); if (canRead.value) void load(); }, { flush: "sync" });
onMounted(() => void load());
onBeforeUnmount(() => { disposed = true; reset(); });
</script>

<template>
  <div class="org-members-view">
    <header class="org-page-head">
      <div>
        <h2>{{ teacher ? "我的班级学生" : "教师与学生" }}</h2>
        <p v-if="teacher">仅可查看负责班级的学生与家长资料，账号由机构管理员维护。</p>
        <p v-else-if="canWrite">管理师生账号与班级归属，在学生详情中维护家长信息。</p>
        <p v-else-if="canRead">当前账号可查看成员资料，新增、导入和变更需要成员管理权限。</p>
      </div>
      <div v-if="canWrite" class="org-head-actions">
        <button class="org-secondary" :disabled="mutationLocked" aria-haspopup="dialog" @click="openImport">
          <OrgIcon name="upload" />批量导入
        </button>
        <button class="org-primary" :disabled="mutationLocked" aria-haspopup="dialog" @click="openCreate()">
          <OrgIcon name="plus" />添加成员
        </button>
      </div>
    </header>

    <p v-if="!canRead" class="org-message" role="status">当前账号没有成员读取权限，请联系机构管理员。</p>
    <template v-else>
      <p v-if="message" class="org-message" role="status">{{ message }}</p>
      <section v-if="pendingMutation" class="org-members-unconfirmed" role="alert" aria-label="待核对的成员变更">
        <div>
          <strong>成员变更待核对</strong>
          <p>{{ checkMessage }}</p>
          <p v-if="checkError">{{ checkError }}</p>
        </div>
        <button class="org-secondary" :disabled="saving || checking" @click="reconcileMutation">
          <OrgIcon name="refresh" :size="17" />{{ checking ? "正在查询核对…" : "查询成员记录核对" }}
        </button>
      </section>

      <div class="org-stat-strip" :class="{ 'org-members-teaching': teacher }" role="group" aria-label="当前查询统计">
        <div v-if="!teacher">
          <span><OrgIcon name="book" :size="17" />匹配教师</span>
          <strong>{{ membersLoaded ? number(teachers.length) : "—" }}</strong>
        </div>
        <div>
          <span><OrgIcon name="courses" :size="19" />匹配学生</span>
          <strong>{{ membersLoaded ? number(students.length) : "—" }}</strong>
        </div>
        <div>
          <span><OrgIcon name="building" :size="17" />可访问班级</span>
          <strong>{{ classesLoaded ? number(classes.length) : "—" }}</strong>
        </div>
        <div v-if="!teacher">
          <span><OrgIcon name="users" :size="17" />未分配班级</span>
          <strong :class="{ 'org-members-unassigned': unassigned }">{{ membersLoaded ? number(unassigned) : "—" }}</strong>
        </div>
      </div>

      <section class="org-panel org-members-panel" aria-labelledby="org-members-title" :aria-busy="membersLoading">
        <header class="org-members-panel-head">
          <h3 id="org-members-title">成员列表</h3>
          <span v-if="membersLoaded" role="status">{{ filtered ? "匹配" : "共" }} {{ number(matchingMembers.length) }} 位</span>
          <div class="org-members-tools">
            <button v-if="filtered || query || role !== 'all'" class="org-text-btn" :disabled="membersLoading" @click="clearFilters">
              重置筛选
            </button>
            <button class="org-text-btn" :disabled="membersLoading" @click="loadMembers">
              <OrgIcon name="refresh" :size="17" />刷新成员
            </button>
          </div>
        </header>

        <form class="org-filter-bar" role="search" aria-label="筛选成员" @submit.prevent="loadMembers">
          <div class="org-members-query">
            <label class="org-search">
              <OrgIcon name="search" :size="18" />
              <input ref="searchInput" v-model="query" type="search" aria-label="搜索姓名或手机号" placeholder="搜索姓名或手机号" />
            </label>
            <button class="org-secondary" :disabled="membersLoading" type="submit">
              {{ membersLoading ? "读取成员中…" : "搜索成员" }}
            </button>
          </div>
          <div class="org-members-filters">
            <label v-if="!teacher" class="org-select">
              <select v-model="role" aria-label="筛选成员角色">
                <option value="all">全部角色</option>
                <option value="teacher">教师</option>
                <option value="student">学生</option>
              </select>
            </label>
            <label v-if="canReadClasses" class="org-select">
              <select v-model="classFilter" aria-label="筛选所属班级" :disabled="classesLoading && !classesLoaded">
                <option value="">全部班级</option>
                <option :value="null">未分配</option>
                <option v-for="item in classes" :key="item.id" :value="item.id">{{ className(item.id) }}</option>
              </select>
            </label>
            <label class="org-select">
              <select v-model="statusFilter" aria-label="筛选账号状态">
                <option value="all">全部状态</option>
                <option value="active">正常</option>
                <option value="disabled">已停用</option>
              </select>
            </label>
          </div>
        </form>

        <div v-if="membersError" class="org-error" role="alert">
          <span>{{ membersError }}{{ membersLoaded ? " 当前仍显示上一次成功查询的数据。" : "" }}</span>
          <button :disabled="membersLoading" @click="loadMembers">重新读取成员</button>
        </div>
        <div v-if="classesError" class="org-error" role="alert">
          <span>班级目录读取失败：{{ classesError }}{{ classesLoaded ? " 班级名称沿用上次读取结果。" : "" }}</span>
          <button :disabled="classesLoading" @click="loadClasses">重新读取班级目录</button>
        </div>
        <p v-else-if="classesLoading" class="org-members-scope" role="status">正在读取班级目录…</p>
        <p v-else-if="!canReadClasses" class="org-members-scope">当前账号没有班级目录读取权限，成员归属按班级 ID 展示。</p>
        <div v-if="membersLoading" class="org-members-loading" role="status">
          <span v-if="!membersLoaded" class="org-skeleton-block" aria-hidden="true"></span>
          {{ membersLoaded ? "正在刷新成员，上次查询结果保留。" : "正在读取成员…" }}
        </div>

        <div
          v-if="membersLoaded && matchingMembers.length"
          ref="listRegion"
          class="org-table-wrap"
          role="region"
          :aria-label="'教师与学生列表，第 ' + page + ' 页'"
          tabindex="0"
        >
          <table class="org-table" aria-labelledby="org-members-title">
            <thead>
              <tr>
                <th scope="col" class="org-members-identity">成员</th>
                <th scope="col" class="org-members-role">角色</th>
                <th scope="col">班级</th>
                <th scope="col" class="org-members-status">账号状态</th>
                <th scope="col" class="org-members-joined">加入时间</th>
                <th scope="col" class="org-members-actions">操作</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="record in visibleMembers" :key="record.member.id">
                <td class="org-members-identity">
                  <div class="org-member-cell">
                    <span class="org-avatar small" :class="record.member.role" aria-hidden="true">
                      {{ Array.from(record.user.nickname)[0] || "人" }}
                    </span>
                    <div>
                      <strong>{{ record.user.nickname }}</strong>
                      <small>{{ record.user.phone }}</small>
                      <small v-if="record.member.role === 'teacher' && record.member.title">{{ record.member.title }}</small>
                    </div>
                  </div>
                </td>
                <td class="org-members-role">
                  <span class="org-role" :class="record.member.role">{{ record.member.role === "teacher" ? "教师" : "学生" }}</span>
                </td>
                <td class="org-members-classes">
                  <div class="org-class-tags">
                    <span v-for="classId in record.member.classIds?.slice(0, 2)" :key="classId">{{ className(classId) }}</span>
                    <small v-if="!record.member.classIds?.length">未分配</small>
                    <button
                      v-if="record.member.classIds && record.member.classIds.length > 2"
                      class="org-text-btn"
                      :aria-label="'查看 ' + record.user.nickname + ' 的全部班级'"
                      :disabled="saving || checking || detailLoading"
                      aria-haspopup="dialog"
                      @click="openDetail(record)"
                    >另 {{ record.member.classIds.length - 2 }} 个班级</button>
                  </div>
                </td>
                <td class="org-members-status">
                  <span class="org-status" :class="record.member.status">{{ record.member.status === "active" ? "正常" : "已停用" }}</span>
                </td>
                <td class="org-members-joined">
                  <span aria-hidden="true">加入</span>{{ date(record.member.createdAt) }}
                </td>
                <td class="org-members-actions">
                  <div class="org-table-actions">
                    <button
                      :aria-label="'查看 ' + record.user.nickname + ' 的成员详情'"
                      :disabled="saving || checking || detailLoading"
                      aria-haspopup="dialog"
                      @click="openDetail(record)"
                    >
                      <OrgIcon name="eye" :size="17" />详情
                    </button>
                    <button
                      v-if="canWrite"
                      :class="{ 'org-members-disable': record.member.status === 'active' }"
                      :aria-label="(record.member.status === 'active' ? '停用' : '恢复') + ' ' + record.user.nickname + ' 的机构账号'"
                      :disabled="mutationLocked || membersLoading || !!membersError"
                      aria-haspopup="dialog"
                      @click="openStatus(record)"
                    >{{ record.member.status === "active" ? "停用" : "恢复" }}</button>
                  </div>
                </td>
              </tr>
            </tbody>
          </table>
        </div>
        <div v-else-if="membersLoaded && !membersLoading && !membersError" class="org-empty">
          <OrgIcon :name="filtered ? 'search' : 'users'" :size="30" />
          <strong>{{ filtered ? "没有符合筛选的成员" : teacher ? "负责班级中暂无学生" : "当前机构暂无教师或学生" }}</strong>
          <p v-if="filtered">请调整关键词或筛选条件后再试。</p>
          <p v-else>{{ canWrite ? "可以添加成员，或粘贴 CSV 数据批量导入。" : "成员名单由机构管理员维护。" }}</p>
        </div>
        <nav v-if="pageCount > 1" class="org-members-pagination" aria-label="成员列表分页">
          <span>第 {{ page }} / {{ pageCount }} 页 · {{ number(matchingMembers.length) }} 位成员</span>
          <div>
            <button class="org-secondary" :disabled="page <= 1" @click="changePage(page - 1)">
              <OrgIcon name="chevron-left" :size="16" />上一页
            </button>
            <button class="org-secondary" :disabled="page >= pageCount" @click="changePage(page + 1)">
              下一页<OrgIcon name="chevron-right" :size="16" />
            </button>
          </div>
        </nav>
      </section>
    </template>

    <OrgModal :open="createOpen" title="添加机构成员" width="680px" :busy="saving || checking" @close="closeCreate">
      <form id="org-member-create" class="org-members-dialog" @submit.prevent="createMember">
        <p v-if="createError" v-reveal-feedback class="org-form-error" role="alert">{{ createError }}</p>
        <div v-if="pendingMutation?.kind === 'create'" v-reveal-feedback class="org-members-notice" role="status">
          <strong>创建结果待核对，关闭窗口后仍可在成员页查询核对。</strong>
          <p>{{ checkMessage }}</p>
          <p v-if="checkError">{{ checkError }}</p>
        </div>
        <fieldset :disabled="mutationLocked || !canWrite" class="org-members-fields">
          <div class="org-form-grid">
            <label class="org-field">
              <span>成员角色</span>
              <select v-model="form.role" aria-label="成员角色">
                <option value="student">学生</option>
                <option value="teacher">教师</option>
              </select>
            </label>
            <label class="org-field">
              <span>姓名</span>
              <input v-model="form.name" maxlength="30" autocomplete="off" placeholder="请输入成员姓名" />
            </label>
            <label class="org-field">
              <span>手机号</span>
              <input v-model="form.phone" inputmode="numeric" maxlength="11" autocomplete="off" placeholder="用于登录的 11 位手机号" />
            </label>
            <label class="org-field">
              <span>初始密码</span>
              <input
                v-model="form.password"
                type="password"
                autocomplete="new-password"
                aria-label="初始密码"
                aria-describedby="org-member-password-help"
                placeholder="由管理员填写"
              />
              <small id="org-member-password-help">至少 8 个字符，最多 72 字节。首次登录后需要修改密码。</small>
            </label>
            <label v-if="form.role === 'teacher'" class="org-field full">
              <span>教师职务</span>
              <input v-model="form.title" maxlength="40" placeholder="例如：信息科技教师" />
            </label>
          </div>
          <section v-if="form.role === 'student'" class="org-members-form-section">
            <h3>家长联系信息 <small>选填，姓名与手机号需同时填写</small></h3>
            <div class="org-form-grid">
              <label class="org-field">
                <span>家长姓名</span>
                <input v-model="form.guardianName" maxlength="30" autocomplete="off" placeholder="可后续补充" />
              </label>
              <label class="org-field">
                <span>家长手机号</span>
                <input v-model="form.guardianPhone" inputmode="numeric" maxlength="11" autocomplete="off" placeholder="11 位手机号" />
              </label>
              <label class="org-field full">
                <span>与学生的关系</span>
                <select v-model="form.guardianRelation" aria-label="与学生的关系">
                  <option value="parent">父母</option>
                  <option value="guardian">其他监护人</option>
                  <option value="teacher">教师</option>
                </select>
              </label>
            </div>
          </section>

          <section class="org-members-form-section" aria-labelledby="org-members-class-title">
            <h3 id="org-members-class-title">加入班级 <small>可多选，已选 {{ form.classIds.length }} 个</small></h3>
            <template v-if="classesLoaded && !classesError && canReadClasses">
              <label v-if="classes.length > 6" class="org-search">
                <OrgIcon name="search" :size="17" />
                <input v-model="classQuery" type="search" aria-label="查找班级名称或 ID" placeholder="查找班级名称或 ID" @keydown.enter.prevent />
              </label>
              <div v-if="classChoices.length" class="org-checklist">
                <label v-for="item in classChoices" :key="item.id">
                  <input v-model="form.classIds" type="checkbox" :value="item.id" :disabled="classesLoading" />
                  <span>{{ item.name }}<small>{{ item.id }}</small></span>
                </label>
              </div>
              <p v-else class="org-members-scope" role="status">
                {{ classes.length ? "没有匹配的班级，请调整关键词。" : "当前机构还没有班级，可先创建未分配成员。" }}
              </p>
            </template>
            <p v-else-if="classesLoading" class="org-members-scope" role="status">正在读取班级目录…</p>
            <p v-else class="org-members-scope">
              {{ canReadClasses ? "班级目录未确认，请先重新读取。可以不选择班级。" : "当前账号没有班级目录读取权限，可创建未分配成员。" }}
            </p>
            <button v-if="canReadClasses && classesError" type="button" class="org-secondary" :disabled="classesLoading" @click="loadClasses">
              重新读取班级目录
            </button>
          </section>
        </fieldset>
        <div class="org-info-box">
          <OrgIcon name="shield" :size="18" /><span>账号仅加入当前机构。创建和班级分配会记入机构审计。</span>
        </div>
      </form>
      <template #footer>
        <button class="org-secondary" :disabled="saving || checking" @click="closeCreate">
          {{ pendingMutation?.kind === "create" ? "关闭" : "取消" }}
        </button>
        <button v-if="pendingMutation?.kind === 'create'" class="org-primary" :disabled="checking" @click="reconcileMutation">
          {{ checking ? "正在查询核对…" : "查询成员记录核对" }}
        </button>
        <button v-else class="org-primary" form="org-member-create" type="submit" :disabled="mutationLocked || !canWrite">
          {{ saving && activeMutation === "create" ? "创建中…" : "创建成员" }}
        </button>
      </template>
    </OrgModal>

    <OrgModal :open="importOpen" title="批量导入成员" width="760px" :busy="saving || checking" @close="closeImport">
      <form id="org-member-import" class="org-members-dialog" @submit.prevent="importMembers">
        <div class="org-import-guide" id="org-members-import-help">
          <strong>粘贴 CSV 或 Excel 数据，每次最多 100 行</strong>
          <span>表头：{{ importHeader }}</span>
          <span>学生填 <code>student</code>，教师填 <code>teacher</code>。班级可留空，多个班级用 / 或 、分隔，重名班级请填 ID。</span>
        </div>
        <p v-if="classesError" class="org-members-scope">班级目录未确认。包含班级分配的导入需要先重新读取目录。</p>
        <p v-else-if="!canReadClasses" class="org-members-scope">当前账号没有班级目录读取权限，请将班级列留空。</p>
        <button
          v-if="canReadClasses && (!classesLoaded || classesError)"
          type="button"
          class="org-secondary"
          :disabled="classesLoading || saving || checking"
          @click="loadClasses"
        >{{ classesLoading ? "正在读取班级目录…" : "重新读取班级目录" }}</button>
        <p v-if="importSummary" :class="importFailures.length ? 'org-members-notice' : 'org-message'" role="status">{{ importSummary }}</p>
        <div v-if="pendingMutation?.kind === 'import'" v-reveal-feedback class="org-members-notice" role="status">
          <strong>导入结果待核对，已保留原始数据。</strong>
          <p>{{ checkMessage }}</p>
          <p v-if="checkError">{{ checkError }}</p>
        </div>
        <fieldset :disabled="mutationLocked || !canWrite" class="org-members-fields">
          <label class="org-field">
            <span>CSV 成员数据</span>
            <textarea
              v-model="importText"
              class="org-import-textarea"
              rows="6"
              spellcheck="false"
              aria-describedby="org-members-import-help"
              @input="clearImportFeedback"
            />
          </label>
          <label class="org-field">
            <span>导入初始密码</span>
            <input
              v-model="importPassword"
              type="password"
              autocomplete="new-password"
              aria-label="导入初始密码"
              aria-describedby="org-import-password-help"
              placeholder="为本次导入填写初始密码"
              @input="importError = ''"
            />
            <small id="org-import-password-help">至少 8 个字符，最多 72 字节。新成员首次登录后需要修改密码。</small>
          </label>
        </fieldset>
        <p v-if="importError" v-reveal-feedback class="org-form-error" role="alert">{{ importError }}</p>
        <p v-else-if="importPreview" class="org-members-preview" role="status">
          <strong>格式校验通过 {{ importPreview.count }} 行</strong>
          <span>教师 {{ importPreview.teacherCount }} 位 · 学生 {{ importPreview.studentCount }} 位</span>
        </p>
        <p v-else-if="!pendingMutation" class="org-members-scope">填写符合要求的初始密码后可校验待导入数据。</p>
        <div v-if="importIssues.length" class="org-import-errors" role="alert" tabindex="0">
          <strong>需要检查的行（{{ importIssues.length }}）</strong>
          <span v-for="(failure, index) in importIssues" :key="index">{{ failure }}</span>
        </div>
      </form>
      <template #footer>
        <button class="org-secondary" :disabled="saving || checking" @click="closeImport">
          {{ pendingMutation?.kind === "import" ? "关闭" : "取消" }}
        </button>
        <button v-if="pendingMutation?.kind === 'import'" class="org-primary" :disabled="checking" @click="reconcileMutation">
          {{ checking ? "正在查询核对…" : "查询成员记录核对" }}
        </button>
        <button v-else class="org-primary" form="org-member-import" type="submit" :disabled="mutationLocked || !canWrite">
          {{ saving && activeMutation === "import" ? "正在导入…" : "开始导入" }}
        </button>
      </template>
    </OrgModal>

    <OrgModal
      :open="detailOpen"
      :title="detail?.user.nickname || '成员详情'"
      width="680px"
      :busy="saving || checking || detailLoading"
      @close="closeDetail"
    >
      <div v-if="detail" class="org-members-dialog">
        <div class="org-member-profile">
          <span class="org-avatar large" :class="detail.member.role" aria-hidden="true">{{ Array.from(detail.user.nickname)[0] || "人" }}</span>
          <div>
            <div>
              <h3>{{ detail.member.role === "teacher" ? "教师账号" : "学生账号" }}</h3>
              <span class="org-status" :class="detail.member.status">{{ detail.member.status === "active" ? "正常" : "已停用" }}</span>
            </div>
            <p>{{ detail.user.phone }}</p>
          </div>
        </div>
        <p v-if="detailError" v-reveal-feedback class="org-form-error" role="alert">{{ detailError }}</p>
        <dl class="org-detail-list">
          <div v-if="detail.member.role === 'teacher'">
            <dt>教师职务</dt>
            <dd>{{ detail.member.title || "未填写" }}</dd>
          </div>
          <div>
            <dt>所属班级</dt>
            <dd v-if="detail.member.classIds?.length" class="org-class-tags">
              <span v-for="classId in detail.member.classIds" :key="classId">{{ className(classId) }}</span>
            </dd>
            <dd v-else>未分配</dd>
          </div>
          <div v-if="detail.member.role === 'student'">
            <dt>家长 / 监护人</dt>
            <dd v-if="detail.member.guardianName">
              {{ detail.member.guardianName }}（{{ relation(detail.member.guardianRelation) }}） {{ detail.member.guardianPhone }}
            </dd>
            <dd v-else>未填写</dd>
          </div>
          <div><dt>加入时间</dt><dd>{{ date(detail.member.createdAt) }}</dd></div>
          <div><dt>账号 ID</dt><dd>{{ detail.user.id }}</dd></div>
        </dl>

        <form
          v-if="detail.member.role === 'student' && canWrite"
          id="org-member-guardian"
          class="org-guardian-editor org-members-form-section"
          @input="guardianNotice = ''"
          @submit.prevent="saveGuardian"
        >
          <h3>维护家长联系信息</h3>
          <p v-if="guardianError" v-reveal-feedback class="org-form-error" role="alert">{{ guardianError }}</p>
          <div v-if="pendingGuardian" v-reveal-feedback class="org-members-notice" role="status">
            <strong>保存结果待核对，请查询当前家长信息。</strong>
            <p>{{ checkMessage }}</p>
            <p v-if="checkError">{{ checkError }}</p>
          </div>
          <p v-else-if="pendingMutation" class="org-members-scope">请先在成员列表核对待确认的变更。</p>
          <fieldset :disabled="mutationLocked || detailLoading" class="org-members-fields">
            <div class="org-form-grid">
              <label class="org-field">
                <span>家长姓名</span>
                <input v-model="guardianForm.guardianName" maxlength="30" autocomplete="off" placeholder="请输入家长姓名" />
              </label>
              <label class="org-field">
                <span>家长手机号</span>
                <input v-model="guardianForm.guardianPhone" inputmode="numeric" maxlength="11" autocomplete="off" placeholder="11 位手机号" />
              </label>
              <label class="org-field full">
                <span>关系</span>
                <select v-model="guardianForm.guardianRelation" aria-label="关系">
                  <option value="parent">父母</option>
                  <option value="guardian">其他监护人</option>
                  <option value="teacher">教师</option>
                </select>
              </label>
            </div>
          </fieldset>
          <p v-if="guardianNotice" class="org-message" role="status">{{ guardianNotice }}</p>
          <button v-if="pendingGuardian" type="button" class="org-primary" :disabled="checking" @click="reconcileMutation">
            {{ checking ? "正在查询核对…" : "查询成员记录核对" }}
          </button>
          <button v-else class="org-primary" type="submit" :disabled="mutationLocked || detailLoading">
            {{ saving && activeMutation === "guardian" ? "保存中…" : "保存家长信息" }}
          </button>
        </form>
      </div>
      <template #footer>
        <button class="org-secondary" :disabled="mutationLocked || detailLoading" @click="refreshDetail">
          <OrgIcon name="refresh" :size="16" />{{ detailLoading ? "正在读取详情…" : "重新读取成员详情" }}
        </button>
        <button class="org-secondary" :disabled="saving || checking || detailLoading" @click="closeDetail">关闭</button>
      </template>
    </OrgModal>

    <OrgModal
      :open="statusOpen"
      :title="statusTarget?.next === 'disabled' ? '确认停用成员账号' : '确认恢复成员账号'"
      :subtitle="[session.organization?.name, session.organization?.code].filter(Boolean).join(' · ')"
      width="520px"
      :busy="saving || checking"
      @close="closeStatus"
    >
      <div v-if="statusTarget" class="org-members-dialog">
        <div class="org-member-profile">
          <span class="org-avatar" :class="statusTarget.record.member.role" aria-hidden="true">
            {{ Array.from(statusTarget.record.user.nickname)[0] || "人" }}
          </span>
          <div>
            <div>
              <h3>{{ statusTarget.record.user.nickname }}</h3>
              <span class="org-role" :class="statusTarget.record.member.role">
                {{ statusTarget.record.member.role === "teacher" ? "教师" : "学生" }}
              </span>
            </div>
            <p>{{ statusTarget.record.user.phone }}</p>
          </div>
        </div>
        <p>所属班级：{{ statusTarget.record.member.classIds?.length ? statusTarget.record.member.classIds.map(className).join("、") : "未分配" }}</p>
        <div v-if="pendingMutation?.kind === 'status'" class="org-members-notice" role="status">
          <strong>账号状态变更待核对，请查询当前成员记录。</strong>
          <p>{{ checkMessage }}</p>
          <p v-if="checkError">{{ checkError }}</p>
        </div>
        <p v-else-if="statusTarget.next === 'disabled'" class="org-members-notice">停用后，该成员无法使用机构账号登录。请确认成员身份和班级归属。</p>
        <p v-else class="org-info-box">恢复后，该成员可继续使用机构账号登录。请确认成员身份和班级归属。</p>
        <p v-if="statusError" class="org-form-error" role="alert">{{ statusError }}</p>
      </div>
      <template #footer>
        <button class="org-secondary" :disabled="saving || checking" @click="closeStatus">
          {{ pendingMutation?.kind === "status" ? "关闭" : "取消" }}
        </button>
        <button v-if="pendingMutation?.kind === 'status'" class="org-primary" :disabled="checking" @click="reconcileMutation">
          {{ checking ? "正在查询核对…" : "查询成员记录核对" }}
        </button>
        <button
          v-else
          class="org-primary"
          :class="{ 'org-members-disable': statusTarget?.next === 'disabled' }"
          :disabled="mutationLocked || !canWrite"
          @click="confirmStatus"
        >{{ saving && activeMutation === "status" ? "正在更新…" : statusTarget?.next === "disabled" ? "确认停用" : "确认恢复" }}</button>
      </template>
    </OrgModal>
  </div>
</template>
