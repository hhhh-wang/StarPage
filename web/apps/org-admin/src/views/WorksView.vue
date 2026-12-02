<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, reactive, ref, watch, type Ref } from "vue";
import { onBeforeRouteLeave } from "vue-router";
import { ApiError, formatApiError } from "@starpage/api-client";
import OrgIcon from "../components/OrgIcon.vue";
import OrgModal from "../components/OrgModal.vue";
import OrgUnknownCommandExitModal from "../components/OrgUnknownCommandExitModal.vue";
import { api, API_BASE_URL } from "../lib/api";
import { clearOrgCommandMetadata, orgCommandEndpoint, readExhibitionCommandResult, readOrgCommandMetadata, storeOrgCommandMetadata } from "../lib/org-command-recovery";
import { useOrgSession } from "../stores/session";
import { useOrgToast } from "../stores/toast";
import type { Asset, OrgExhibition, Work } from "../types";
import WorkPreview from "./works/WorkPreview.vue";
import { assetKind, createRequestKey, exhibitionInput, exhibitionStatus, featureInput, fileSize, formatDate, matchesQuery, mediaURL, readAssets, readExhibitions, readFeatured, readPreview, readWorks, runeCount, sameExhibition, sameFeature, toLocalInput, workStatus, workType } from "./works/model";
import type { ExhibitionForm, ExhibitionInput, FeaturedWork, FeatureInput, OrgPreview } from "./works/model";
import "./works/works.css";

type View = "works" | "featured" | "exhibitions" | "assets";
type Resource<T> = { rows: Ref<T[]>; loading: Ref<boolean>; loaded: Ref<boolean>; error: Ref<string>; version: number };
type PendingBase = { account: string; unknown: boolean; error: string; name: string };
type PendingMutation = PendingBase & (
  | { kind: "feature"; workId: string; input: FeatureInput }
  | { kind: "unfeature"; workId: string }
  | { kind: "exhibition.create"; requestKey: string; input?: ExhibitionInput; cover?: string }
  | { kind: "exhibition.update"; exhibitionId: string; requestKey: string; expectedUpdatedAt: string; input?: ExhibitionInput; cover?: string }
  | { kind: "exhibition.delete"; exhibitionId: string; requestKey: string; expectedUpdatedAt: string }
);
type PendingExhibitionMutation = Extract<PendingMutation, { kind: "exhibition.create" | "exhibition.update" | "exhibition.delete" }>;
type RemovalTarget = { kind: "unfeature"; item: FeaturedWork } | { kind: "exhibition.delete"; item: OrgExhibition };

const session = useOrgSession(), toast = useOrgToast();
function resource<T>(): Resource<T> { return { rows: ref<T[]>([]) as Ref<T[]>, loading: ref(false), loaded: ref(false), error: ref(""), version: 0 }; }
const workData = resource<Work>(), featuredData = resource<FeaturedWork>(), exhibitionData = resource<OrgExhibition>(), assetData = resource<Asset>();
const works = workData.rows, worksLoading = workData.loading, worksLoaded = workData.loaded, worksError = workData.error;
const featured = featuredData.rows, featuredLoading = featuredData.loading, featuredLoaded = featuredData.loaded, featuredError = featuredData.error;
const exhibitions = exhibitionData.rows, exhibitionsLoading = exhibitionData.loading, exhibitionsLoaded = exhibitionData.loaded, exhibitionsError = exhibitionData.error;
const assets = assetData.rows, assetsLoading = assetData.loading, assetsLoaded = assetData.loaded, assetsError = assetData.error;
const canRead = computed(() => session.can("works.read"));
const canWrite = computed(() => canRead.value && session.can("works.write"));
const teacher = computed(() => session.admin?.role === "teacher");
const activeView = ref<View>("works");
const query = ref(""), status = ref("all"), type = ref("all"), workPage = ref(1);
const featuredQuery = ref(""), featuredPage = ref(1);
const exhibitionQuery = ref(""), exhibitionFilter = ref("all"), exhibitionPage = ref(1);
const assetQuery = ref(""), assetFilter = ref("all"), assetPage = ref(1);
const pickerQuery = ref(""), pickerPage = ref(1);
const message = ref(""), mutationBusy = ref(false), savingKind = ref(""), checking = ref(false);
const pendingMutation = ref<PendingMutation | null>(null), checkError = ref(""), checkMessage = ref("");
const receiptLookupNotFound = ref(false), manualExitOpen = ref(false), manualExitError = ref("");
const mutationLocked = computed(() => mutationBusy.value || checking.value || !!pendingMutation.value);
const manualExitAvailable = computed(() => !!pendingMutation.value && pendingMutation.value.unknown && receiptLookupNotFound.value && !mutationBusy.value && !checking.value);
const featureOpen = ref(false), featureTarget = ref<Work | null>(null), featureError = ref(""), featureBaseline = ref("");
const featureForm = reactive<FeatureInput>({ note: "", sort: 0 });
const exhibitionOpen = ref(false), editingExhibition = ref<OrgExhibition | null>(null), exhibitionError = ref(""), exhibitionBaseline = ref("");
const exhibitionConflict = ref(false), latestExhibition = ref<OrgExhibition | null>(null), latestLoading = ref(false);
const exhibitionForm = reactive<ExhibitionForm>({ title: "", description: "", coverUrl: "", workIds: [], startAt: "", endAt: "", status: "draft", sort: 0 });
const removalOpen = ref(false), removalTarget = ref<RemovalTarget | null>(null), removalError = ref("");
const discardOpen = ref(false), discardTarget = ref<"feature" | "exhibition" | "route" | "reload-exhibition" | null>(null), blockedLeave = ref(false);
const previewOpen = ref(false), previewIDs = ref<string[]>([]), previewIndex = ref(0), previewTitle = ref("作品预览"), previewDetail = ref<OrgPreview | null>(null), previewLoading = ref(false), previewError = ref("");
const assetOpen = ref(false), assetTarget = ref<Asset | null>(null), assetMediaError = ref(""), assetMediaVersion = ref(0);
let disposed = false, mutationVersion = 0, checkVersion = 0, previewVersion = 0, latestVersion = 0;
let resolveLeave: ((leave: boolean) => void) | null = null;

const filteredWorks = computed(() => works.value.filter(work => (status.value === "all" || work.status === status.value) && (type.value === "all" || work.type === type.value) && matchesQuery(`${work.title} ${work.ownerName} ${work.style}`, query.value)));
const filteredFeatured = computed(() => featured.value.filter(item => matchesQuery(`${item.work.title} ${item.work.ownerName} ${item.featured.note}`, featuredQuery.value)));
const filteredExhibitions = computed(() => exhibitions.value.filter(item => (exhibitionFilter.value === "all" || item.status === exhibitionFilter.value) && matchesQuery(`${item.title} ${item.description}`, exhibitionQuery.value)));
const filteredAssets = computed(() => assets.value.filter(item => (assetFilter.value === "all" || item.kind === assetFilter.value) && matchesQuery(`${item.name} ${item.ownerName || ""}`, assetQuery.value)));
const pickerWorks = computed(() => works.value.filter(work => matchesQuery(`${work.title} ${work.ownerName}`, pickerQuery.value)));
const workPages = computed(() => Math.max(1, Math.ceil(filteredWorks.value.length / 12))), visibleWorks = computed(() => filteredWorks.value.slice((workPage.value - 1) * 12, workPage.value * 12));
const featuredPages = computed(() => Math.max(1, Math.ceil(filteredFeatured.value.length / 10))), visibleFeatured = computed(() => filteredFeatured.value.slice((featuredPage.value - 1) * 10, featuredPage.value * 10));
const exhibitionPages = computed(() => Math.max(1, Math.ceil(filteredExhibitions.value.length / 6))), visibleExhibitions = computed(() => filteredExhibitions.value.slice((exhibitionPage.value - 1) * 6, exhibitionPage.value * 6));
const assetPages = computed(() => Math.max(1, Math.ceil(filteredAssets.value.length / 12))), visibleAssets = computed(() => filteredAssets.value.slice((assetPage.value - 1) * 12, assetPage.value * 12));
const pickerPages = computed(() => Math.max(1, Math.ceil(pickerWorks.value.length / 10))), visiblePickerWorks = computed(() => pickerWorks.value.slice((pickerPage.value - 1) * 10, pickerPage.value * 10));
const featureDirty = computed(() => featureOpen.value && JSON.stringify(featureForm) !== featureBaseline.value);
const exhibitionDirty = computed(() => exhibitionOpen.value && JSON.stringify(exhibitionForm) !== exhibitionBaseline.value);
const published = computed(() => works.value.filter(work => work.status === "published").length);
const resourcesLoading = computed(() => ({ works: worksLoading.value, featured: featuredLoading.value, exhibitions: exhibitionsLoading.value, assets: assetsLoading.value }[activeView.value]));
const pendingLabel = computed(() => !pendingMutation.value ? "" : ({ feature: "推荐保存", unfeature: "取消推荐", "exhibition.create": "展映创建", "exhibition.update": "展映保存", "exhibition.delete": "展映删除" })[pendingMutation.value.kind]);
const pendingFeature = computed(() => pendingMutation.value?.kind === "feature");
const pendingExhibition = computed(() => ["exhibition.create", "exhibition.update"].includes(pendingMutation.value?.kind || ""));

function identity() { return `${session.admin?.id || ""}:${session.organization?.id || ""}:${session.admin?.role || ""}:${session.generation}:${[...session.permissions].sort().join(",")}`; }
function current(account: string) { return !disposed && canRead.value && account === identity(); }
function currentWrite(account: string, version: number) { return current(account) && canWrite.value && version === mutationVersion; }
function organizationId() { return session.organization?.id || ""; }
function actorId() { return session.admin?.id || ""; }
function isExhibitionPending(pending: PendingMutation | null = pendingMutation.value): pending is PendingExhibitionMutation { return !!pending && ["exhibition.create", "exhibition.update", "exhibition.delete"].includes(pending.kind); }
function clearExhibitionMetadata() {
  if (!organizationId() || !actorId()) return;
  clearOrgCommandMetadata("exhibition", organizationId(), actorId());
}
function storeExhibitionMetadata(kind: "exhibition.create" | "exhibition.update" | "exhibition.delete", requestKey: string, exhibitionId: string, expectedUpdatedAt: string) {
  if (!organizationId() || !actorId()) throw new Error("当前登录范围不完整，无法保存本次展映操作进度。");
  storeOrgCommandMetadata("exhibition", organizationId(), actorId(), { kind, requestKey, resourceId: exhibitionId, ...(expectedUpdatedAt ? { expectedUpdatedAt } : {}) });
}
function exhibitionMetadataPersisted(pending: PendingMutation | null = pendingMutation.value) {
  if (!organizationId() || !actorId() || !isExhibitionPending(pending)) return false;
  try {
    const metadata = readOrgCommandMetadata("exhibition", organizationId(), actorId());
    return !!metadata && metadata.kind === pending.kind && metadata.requestKey === pending.requestKey && metadata.resourceId === (pending.kind === "exhibition.create" ? "" : pending.exhibitionId) && metadata.expectedUpdatedAt === (pending.kind === "exhibition.create" ? undefined : pending.expectedUpdatedAt);
  } catch { return false; }
}
function restorePendingExhibition() {
  if (!canRead.value || !organizationId() || !actorId()) return;
  let metadata;
  try { metadata = readOrgCommandMetadata("exhibition", organizationId(), actorId()); }
  catch { checkError.value = "无法读取上次展映操作进度，请刷新页面后重新核对。"; return; }
  if (!metadata) return;
  const kinds = ["exhibition.create", "exhibition.update", "exhibition.delete"];
  const create = metadata.kind === "exhibition.create";
  const update = metadata.kind === "exhibition.update";
  const remove = metadata.kind === "exhibition.delete";
  if (!kinds.includes(metadata.kind) || create && (metadata.resourceId || metadata.expectedUpdatedAt) || (update || remove) && (!metadata.resourceId || !metadata.expectedUpdatedAt)) {
    clearExhibitionMetadata();
    checkError.value = "上次展映操作进度不完整，已停止自动核对；请检查当前展映后再操作。";
    return;
  }
  const base = { account: identity(), name: create ? "原展映创建" : update ? "原展映保存" : "原展映删除", unknown: true, error: "" };
  pendingMutation.value = create
    ? { ...base, kind: "exhibition.create", requestKey: metadata.requestKey }
    : update
      ? { ...base, kind: "exhibition.update", requestKey: metadata.requestKey, exhibitionId: metadata.resourceId, expectedUpdatedAt: metadata.expectedUpdatedAt! }
      : { ...base, kind: "exhibition.delete", requestKey: metadata.requestKey, exhibitionId: metadata.resourceId, expectedUpdatedAt: metadata.expectedUpdatedAt! };
  activeView.value = "exhibitions";
  checkMessage.value = "已恢复上次展映操作的请求元数据。页面不会重发展映正文或作品选择。";
  checkError.value = ""; receiptLookupNotFound.value = false; manualExitOpen.value = false; manualExitError.value = "";
}
async function loadResource<T>(data: Resource<T>, path: string, decode: (value: unknown, organizationId: string) => T[]): Promise<T[] | null> {
  if (!canRead.value || disposed) return null;
  const account = identity(), version = ++data.version;
  data.loading.value = true; data.error.value = "";
  try {
    const response = await api.get<unknown>(path);
    if (!current(account) || version !== data.version) return null;
    const rows = decode(response, organizationId());
    data.rows.value = rows; data.loaded.value = true;
    return rows;
  } catch (failure) { if (current(account) && version === data.version) data.error.value = formatApiError(failure); return null; }
  finally { if (current(account) && version === data.version) data.loading.value = false; }
}
function loadWorks() { return loadResource(workData, "/api/org/v1/works", readWorks); }
function loadFeatured() { return loadResource(featuredData, "/api/org/v1/works/featured", readFeatured); }
function loadExhibitions() { return loadResource(exhibitionData, "/api/org/v1/exhibitions", readExhibitions); }
function loadAssets() { return loadResource(assetData, "/api/org/v1/assets", readAssets); }
async function load() { if (canRead.value) await Promise.allSettled([loadWorks(), loadFeatured(), loadExhibitions(), loadAssets()]); }
function refreshActive() { return ({ works: loadWorks, featured: loadFeatured, exhibitions: loadExhibitions, assets: loadAssets })[activeView.value](); }
function tabKeys(event: KeyboardEvent) {
  const views: View[] = ["works", "featured", "exhibitions", "assets"], index = views.indexOf(activeView.value);
  const next = event.key === "ArrowRight" ? (index + 1) % views.length : event.key === "ArrowLeft" ? (index + views.length - 1) % views.length : event.key === "Home" ? 0 : event.key === "End" ? views.length - 1 : -1;
  if (next < 0) return; event.preventDefault(); activeView.value = views[next]!;
  (event.currentTarget as HTMLElement).querySelectorAll<HTMLButtonElement>("[role=tab]")[next]?.focus();
}
function workSummary(work: Work) { return `${workType(work.type)}${["book", "video", "card"].includes(work.type) ? ` · ${work.pageCount} ${work.type === "book" ? "页" : work.type === "video" ? "个分镜" : "张卡牌"}` : ""}${work.style ? ` · ${work.style}` : ""}`; }
function selectedWork(id: string) { return works.value.find(work => work.id === id); }
function isFeatured(id: string) { return featured.value.some(item => item.work.id === id); }
function unknownWrite(failure: unknown) { return !(failure instanceof ApiError) || failure.commitUnconfirmed || failure.status >= 500 || failure.status === 408 || failure.status < 100 || failure.status >= 200 && failure.status < 300; }
function startMutation(kind: string) { mutationBusy.value = true; savingKind.value = kind; message.value = ""; checkError.value = ""; checkMessage.value = ""; receiptLookupNotFound.value = false; manualExitOpen.value = false; manualExitError.value = ""; return { account: identity(), version: ++mutationVersion }; }
function finishMutation(version: number) { if (version === mutationVersion) { mutationBusy.value = false; savingKind.value = ""; } }
function markPending(pending: PendingMutation) { pendingMutation.value = pending; checkError.value = pending.error; checkMessage.value = "提交结果待核对。核对期间保留本次输入，并暂停其他写入。"; }
function announce(text: string) { message.value = text; toast.success(text); }
function finishFeature(text: string) { pendingMutation.value = null; checkError.value = ""; checkMessage.value = ""; receiptLookupNotFound.value = false; manualExitOpen.value = false; manualExitError.value = ""; featureOpen.value = false; featureBaseline.value = JSON.stringify(featureForm); announce(text); }
function finishExhibition(text: string) { clearExhibitionMetadata(); pendingMutation.value = null; checkError.value = ""; checkMessage.value = ""; receiptLookupNotFound.value = false; manualExitOpen.value = false; manualExitError.value = ""; exhibitionOpen.value = false; exhibitionBaseline.value = JSON.stringify(exhibitionForm); exhibitionConflict.value = false; latestExhibition.value = null; announce(text); }
function finishRemoval(text: string) { clearExhibitionMetadata(); pendingMutation.value = null; checkError.value = ""; checkMessage.value = ""; receiptLookupNotFound.value = false; manualExitOpen.value = false; manualExitError.value = ""; removalOpen.value = false; removalTarget.value = null; announce(text); }

function openFeature(work: Work) {
  if (!canWrite.value || mutationLocked.value || !featuredLoaded.value || featuredLoading.value || featuredError.value) return;
  const item = featured.value.find(row => row.work.id === work.id);
  if (!works.value.some(row => row.id === work.id) && !item) return;
  featureTarget.value = work; Object.assign(featureForm, { note: item?.featured.note || "", sort: item?.featured.sort ?? Math.min(featured.value.length, 100000) });
  featureError.value = ""; featureBaseline.value = JSON.stringify(featureForm); featureOpen.value = true;
}
function requestDiscard(target: NonNullable<typeof discardTarget.value>) { if (mutationBusy.value || checking.value) return; discardTarget.value = target; discardOpen.value = true; }
function closeFeature() { if (mutationBusy.value || checking.value) return; if (!pendingFeature.value && featureDirty.value) requestDiscard("feature"); else featureOpen.value = false; }
function closeExhibition() { if (mutationBusy.value || checking.value || latestLoading.value) return; if (!pendingExhibition.value && exhibitionDirty.value) requestDiscard("exhibition"); else exhibitionOpen.value = false; }
function cancelDiscard() { discardOpen.value = false; discardTarget.value = null; resolveLeave?.(false); resolveLeave = null; }
function confirmDiscard() {
  if (mutationBusy.value || checking.value) return;
  const target = discardTarget.value; discardOpen.value = false; discardTarget.value = null;
  if (target === "feature") { featureOpen.value = false; featureBaseline.value = JSON.stringify(featureForm); }
  else if (target === "exhibition") { exhibitionOpen.value = false; exhibitionBaseline.value = JSON.stringify(exhibitionForm); }
  else if (target === "reload-exhibition" && latestExhibition.value) fillExhibition(latestExhibition.value);
  else if (target === "route") { featureOpen.value = false; exhibitionOpen.value = false; resolveLeave?.(true); resolveLeave = null; }
}
async function saveFeature() {
  if (!featureTarget.value || !canWrite.value || mutationLocked.value) return;
  featureError.value = "";
  if (!featuredLoaded.value || featuredLoading.value || featuredError.value) { featureError.value = "请先重新读取当前推荐列表再保存。"; return; }
  let input: FeatureInput;
  try { input = featureInput(featureForm); } catch (failure) { featureError.value = formatApiError(failure); return; }
  const target = featureTarget.value, { account, version } = startMutation("feature"); let reconcile = false;
  try {
    const response = await api.post<unknown>(`/api/org/v1/works/${encodeURIComponent(target.id)}/feature`, input);
    if (!currentWrite(account, version)) return;
    const item = readFeatured([{ work: target, featured: response }], organizationId())[0]!;
    if (!sameFeature(item, input)) throw new Error("推荐返回的内容与本次提交不一致。");
    featured.value = [...featured.value.filter(row => row.work.id !== target.id), item].sort((a, b) => a.featured.sort - b.featured.sort);
    finishFeature("校内推荐已保存。"); await loadFeatured();
  } catch (failure) {
    if (!currentWrite(account, version)) return;
    featureError.value = formatApiError(failure);
    markPending({ kind: "feature", account, workId: target.id, name: target.title, input, unknown: unknownWrite(failure), error: featureError.value }); reconcile = true;
  } finally { finishMutation(version); }
  if (reconcile && current(account)) await checkPendingMutation();
}

function fillExhibition(item?: OrgExhibition) {
  editingExhibition.value = item ? { ...item, workIds: [...item.workIds] } : null;
  const now = new Date(); now.setSeconds(0, 0);
  Object.assign(exhibitionForm, item ? { title: item.title, description: item.description, coverUrl: item.coverUrl, workIds: [...item.workIds], startAt: toLocalInput(item.startAt), endAt: toLocalInput(item.endAt), status: item.status, sort: item.sort } : { title: "", description: "", coverUrl: "", workIds: [], startAt: toLocalInput(now.toISOString()), endAt: toLocalInput(new Date(now.getTime() + 7 * 86400000).toISOString()), status: "draft", sort: Math.min(exhibitions.value.length, 100000) });
  pickerQuery.value = ""; pickerPage.value = 1; exhibitionError.value = ""; exhibitionConflict.value = false; latestExhibition.value = null; exhibitionBaseline.value = JSON.stringify(exhibitionForm);
}
function openExhibition(item?: OrgExhibition) { if (!canWrite.value || mutationLocked.value) return; fillExhibition(item); exhibitionOpen.value = true; }
function toggleExhibitionWork(id: string) {
  if (mutationLocked.value || !canWrite.value) return;
  if (exhibitionForm.workIds.includes(id)) exhibitionForm.workIds = exhibitionForm.workIds.filter(value => value !== id);
  else if (exhibitionForm.workIds.length < 50 && selectedWork(id)) exhibitionForm.workIds = [...exhibitionForm.workIds, id];
  else exhibitionError.value = "单场展映最多选择 50 部作品。";
}
async function readLatestExhibition() {
  if (!editingExhibition.value || !canRead.value || mutationBusy.value || checking.value || latestLoading.value) return;
  const id = editingExhibition.value.id, account = identity(), version = ++latestVersion;
  latestLoading.value = true;
  try {
    const rows = await loadExhibitions();
    if (!current(account) || version !== latestVersion || editingExhibition.value?.id !== id) return;
    latestExhibition.value = rows?.find(item => item.id === id) || null;
    if (!latestExhibition.value) exhibitionError.value = rows ? "当前展映已不可访问，请重新查看列表。" : "最新展映记录读取失败，请重试。";
  } finally { if (current(account) && version === latestVersion) latestLoading.value = false; }
}
function reloadLatestExhibition() { if (!latestExhibition.value || mutationLocked.value || latestLoading.value) return; if (exhibitionDirty.value) requestDiscard("reload-exhibition"); else fillExhibition(latestExhibition.value); }
async function saveExhibition() {
  if (!canWrite.value || mutationLocked.value || exhibitionConflict.value || latestLoading.value) return;
  exhibitionError.value = "";
  if (!worksLoaded.value || worksLoading.value || worksError.value) { exhibitionError.value = "请先重新读取参展作品，确认当前作品范围。"; return; }
  let input: ExhibitionInput;
  try { input = exhibitionInput(exhibitionForm, works.value, editingExhibition.value); } catch (failure) { exhibitionError.value = formatApiError(failure); return; }
  const editing = editingExhibition.value, cover = selectedWork(input.workIds[0]!)?.coverUrl || "";
  const commandKey = createRequestKey();
  input = { ...input, requestKey: commandKey };
  const kind = editing ? "exhibition.update" : "exhibition.create";
  try { storeExhibitionMetadata(kind, commandKey, editing?.id || "", editing?.updatedAt || ""); }
  catch (failure) { exhibitionError.value = formatApiError(failure); return; }
  const { account, version } = startMutation(editing ? "exhibition.update" : "exhibition.create"); let reconcile = false, conflict = false;
  try {
    const response = editing ? await api.patch<unknown>(`/api/org/v1/exhibitions/${encodeURIComponent(editing.id)}`, input) : await api.post<unknown>("/api/org/v1/exhibitions", input);
    if (!currentWrite(account, version)) return;
    const item = readExhibitions([response], organizationId())[0]!;
    if (editing && item.id !== editing.id || !sameExhibition(item, input, cover)) throw new Error("展映返回的内容与本次提交不一致。");
    exhibitions.value = [...exhibitions.value.filter(row => row.id !== item.id), item].sort((a, b) => a.sort - b.sort || Date.parse(b.startAt) - Date.parse(a.startAt));
    exhibitionData.loaded.value = true;
    finishExhibition("校内展映已保存。"); await loadExhibitions();
  } catch (failure) {
    if (!currentWrite(account, version)) return;
    exhibitionError.value = formatApiError(failure);
    if (editing && failure instanceof ApiError && failure.status === 409 && !failure.commitUnconfirmed) { clearExhibitionMetadata(); exhibitionConflict.value = true; conflict = true; }
    else if (!unknownWrite(failure)) { clearExhibitionMetadata(); /* 明确拒绝时保留表单供修正。 */ }
    else {
      const base = { account, name: input.title, input, cover, unknown: unknownWrite(failure), error: exhibitionError.value };
      markPending(editing
        ? { ...base, kind: "exhibition.update", exhibitionId: editing.id, requestKey: commandKey, expectedUpdatedAt: editing.updatedAt }
        : { ...base, kind: "exhibition.create", requestKey: commandKey });
      reconcile = true;
    }
  } finally { finishMutation(version); }
  if (conflict && current(account)) await readLatestExhibition();
  if (reconcile && current(account)) await checkPendingMutation();
}

function unfeature(item: FeaturedWork) { if (!canWrite.value || mutationLocked.value || featuredLoading.value || featuredError.value) return; removalTarget.value = { kind: "unfeature", item }; removalError.value = ""; removalOpen.value = true; }
function deleteExhibition(item: OrgExhibition) { if (!canWrite.value || mutationLocked.value || exhibitionsLoading.value || exhibitionsError.value) return; removalTarget.value = { kind: "exhibition.delete", item }; removalError.value = ""; removalOpen.value = true; }
function closeRemoval() { if (!mutationBusy.value && !checking.value) removalOpen.value = false; }
async function confirmRemoval() {
  if (!removalTarget.value || !canWrite.value || mutationLocked.value) return;
  const target = removalTarget.value, { account, version } = startMutation(target.kind); let sent = false, reconcile = false, requestKey = "";
  removalError.value = "";
  try {
    const rows = target.kind === "unfeature" ? await loadFeatured() : await loadExhibitions();
    if (!currentWrite(account, version)) return;
    if (!rows) { removalError.value = "当前记录读取失败，请重新读取后再确认。"; return; }
    if (target.kind === "unfeature") {
      const item = (rows as FeaturedWork[]).find(row => row.work.id === target.item.work.id);
      if (!item) { finishRemoval("已查询确认该作品不在校内推荐中。"); return; }
      if (item.featured.featuredAt !== target.item.featured.featuredAt || !sameFeature(item, target.item.featured)) { removalError.value = "推荐记录已更新，请关闭确认窗后重新查看。"; return; }
      sent = true; await api.delete(`/api/org/v1/works/${encodeURIComponent(item.work.id)}/feature`);
    } else {
      const item = (rows as OrgExhibition[]).find(row => row.id === target.item.id);
      if (!item) { finishRemoval("已查询确认该展映已不在当前列表中。"); return; }
      if (item.updatedAt !== target.item.updatedAt) { removalError.value = "展映已更新，请关闭确认窗后重新查看。"; return; }
      requestKey = createRequestKey();
      try { storeExhibitionMetadata("exhibition.delete", requestKey, item.id, item.updatedAt); }
      catch (failure) { removalError.value = formatApiError(failure); return; }
      sent = true;
      await api.request(`/api/org/v1/exhibitions/${encodeURIComponent(item.id)}`, { method: "DELETE", body: { requestKey, expectedUpdatedAt: item.updatedAt } });
    }
    if (!currentWrite(account, version)) return;
    if (target.kind === "unfeature") { featured.value = featured.value.filter(row => row.work.id !== target.item.work.id); finishRemoval("已取消校内推荐。"); await loadFeatured(); }
    else { exhibitions.value = exhibitions.value.filter(row => row.id !== target.item.id); finishRemoval("展映已删除，原作品保留。"); await loadExhibitions(); }
  } catch (failure) {
    if (!currentWrite(account, version)) return;
    removalError.value = formatApiError(failure);
    if (sent) {
      const base = { account, name: target.kind === "unfeature" ? target.item.work.title : target.item.title, unknown: unknownWrite(failure), error: removalError.value };
      if (target.kind === "unfeature") markPending({ ...base, kind: "unfeature", workId: target.item.work.id });
      else if (!unknownWrite(failure)) clearExhibitionMetadata();
      else markPending({ ...base, kind: "exhibition.delete", exhibitionId: target.item.id, requestKey, expectedUpdatedAt: target.item.updatedAt });
      reconcile = target.kind === "unfeature" || !!(pendingMutation.value);
    }
  } finally { finishMutation(version); }
  if (reconcile && current(account)) await checkPendingMutation();
}

async function checkPendingMutation() {
  const pending = pendingMutation.value;
  if (!pending || mutationBusy.value || checking.value || !canRead.value || pending.account !== identity()) return;
  const version = ++checkVersion;
  let receiptLookup = false;
  checking.value = true; checkError.value = ""; checkMessage.value = "正在查询本次操作对应的当前记录…"; receiptLookupNotFound.value = false; manualExitOpen.value = false; manualExitError.value = "";
  const valid = () => current(pending.account) && version === checkVersion && pendingMutation.value === pending;
  try {
    if (isExhibitionPending(pending)) {
      receiptLookup = true;
      const response = await api.get<unknown>(orgCommandEndpoint("exhibition", pending.requestKey));
      if (!valid()) return;
      const result = readExhibitionCommandResult(response, organizationId(), pending.requestKey, pending.kind === "exhibition.create" ? "" : pending.exhibitionId);
      if (result.kind !== pending.kind) throw new Error("原展映回执类型与本请求不一致，结果仍未确认。");
      if (result.kind === "exhibition.delete") {
        exhibitions.value = exhibitions.value.filter(row => row.id !== result.exhibitionId);
        finishRemoval("已查询原删除回执，校内展映已删除，原作品保留。");
      } else {
        const item = readExhibitions([result.exhibition], organizationId())[0]!;
        exhibitions.value = [...exhibitions.value.filter(row => row.id !== item.id), item].sort((a, b) => a.sort - b.sort || Date.parse(b.startAt) - Date.parse(a.startAt));
        exhibitionData.loaded.value = true;
        finishExhibition(result.legacy ? "已读取旧展映创建回执的当前权威记录，未重复提交。" : result.kind === "exhibition.create" ? "已查询确认校内展映创建成功。" : "已查询确认校内展映保存成功。");
      }
      void loadExhibitions();
    } else if (pending.kind === "feature" || pending.kind === "unfeature") {
      receiptLookup = true;
      const response = await api.get<unknown>("/api/org/v1/works/featured"); if (!valid()) return;
      const rows = readFeatured(response, organizationId());
      featuredData.rows.value = rows; featuredData.loaded.value = true;
      const item = rows.find(row => row.work.id === pending.workId);
      if (pending.kind === "feature" && sameFeature(item, pending.input)) finishFeature("已查询确认校内推荐已保存。");
      else if (pending.kind === "unfeature" && !item) finishRemoval("已查询确认校内推荐已取消。");
      else if (!pending.unknown) { pendingMutation.value = null; checkMessage.value = "当前记录已核对，本次变更未完成。原输入已保留。"; checkError.value = pending.error; }
      else { checkMessage.value = "当前推荐尚不能确认本次变更已完成，请稍后再次查询。"; checkError.value = pending.error; }
    }
  } catch (failure) {
    if (valid()) {
      checkError.value = formatApiError(failure);
      receiptLookupNotFound.value = receiptLookup && failure instanceof ApiError && failure.status === 404 && !failure.commitUnconfirmed;
      checkMessage.value = receiptLookupNotFound.value ? "当前查询返回 404。404 不能证明写入未执行；请先核对当前业务数据，再决定继续查询或人工结束本地未知状态。" : "提交结果仍未确认。可以重新查询，当前不会重复提交。";
    }
  }
  finally { if (version === checkVersion && current(pending.account)) checking.value = false; }
}
function openManualExit() {
  if (!manualExitAvailable.value) return;
  manualExitError.value = "";
  manualExitOpen.value = true;
}
function cancelManualExit() {
  if (checking.value || mutationBusy.value) return;
  manualExitOpen.value = false;
  manualExitError.value = "";
}
function confirmManualExit() {
  const pending = pendingMutation.value;
  if (!pending || !pending.unknown || !manualExitAvailable.value) return;
  manualExitError.value = "";
  try {
    if (isExhibitionPending(pending)) clearExhibitionMetadata();
  } catch {
    manualExitError.value = "无法清除本地恢复元数据，写锁尚未解除；请检查浏览器存储后重试。";
    return;
  }
  pendingMutation.value = null; receiptLookupNotFound.value = false; manualExitOpen.value = false;
  checkError.value = ""; checkMessage.value = ""; blockedLeave.value = false;
  announce("已结束本地未知状态；服务端回执和业务数据未改动。");
}

async function loadPreview() {
  const id = previewIDs.value[previewIndex.value];
  if (!id || !canRead.value || !previewOpen.value || disposed) return;
  const account = identity(), version = ++previewVersion;
  previewLoading.value = true; previewError.value = ""; previewDetail.value = null;
  try {
    const response = await api.get<unknown>(`/api/org/v1/works/${encodeURIComponent(id)}/preview`);
    if (!current(account) || version !== previewVersion || !previewOpen.value || previewIDs.value[previewIndex.value] !== id) return;
    previewDetail.value = readPreview(response, id, organizationId());
  } catch (failure) { if (current(account) && version === previewVersion && previewOpen.value) previewError.value = formatApiError(failure); }
  finally { if (current(account) && version === previewVersion) previewLoading.value = false; }
}
function preview(work: Work) { if (!canRead.value || mutationBusy.value || checking.value) return; previewIDs.value = [work.id]; previewIndex.value = 0; previewTitle.value = "作品预览"; previewOpen.value = true; void loadPreview(); }
function previewExhibition(item: OrgExhibition) { if (!canRead.value || mutationBusy.value || checking.value) return; previewIDs.value = [...item.workIds]; previewIndex.value = 0; previewTitle.value = `${item.title} · 展映预览`; previewOpen.value = true; void loadPreview(); }
function switchPreview(index: number) { if (index < 0 || index >= previewIDs.value.length) return; previewIndex.value = index; void loadPreview(); }
function closePreview() { previewVersion++; previewOpen.value = false; previewLoading.value = false; previewDetail.value = null; previewError.value = ""; }
function previewAsset(item: Asset) { if (!canRead.value || mutationBusy.value || checking.value) return; assetTarget.value = item; assetMediaError.value = ""; assetMediaVersion.value++; assetOpen.value = true; }
function retryAssetMedia() { assetMediaError.value = ""; assetMediaVersion.value++; }
function beforeUnload(event: BeforeUnloadEvent) {
  if (mutationBusy.value || checking.value || pendingMutation.value && !exhibitionMetadataPersisted() || featureDirty.value || exhibitionDirty.value) {
    event.preventDefault(); event.returnValue = "";
  }
}

function clearState() {
  for (const data of [workData, featuredData, exhibitionData, assetData]) { data.version++; data.rows.value = []; data.loading.value = false; data.loaded.value = false; data.error.value = ""; }
  mutationVersion++; checkVersion++; previewVersion++; latestVersion++; mutationBusy.value = false; checking.value = false; savingKind.value = ""; pendingMutation.value = null;
  featureOpen.value = false; exhibitionOpen.value = false; removalOpen.value = false; discardOpen.value = false; blockedLeave.value = false; previewOpen.value = false; assetOpen.value = false;
  featureTarget.value = null; editingExhibition.value = null; removalTarget.value = null; latestExhibition.value = null; previewDetail.value = null; previewIDs.value = []; assetTarget.value = null;
  featureError.value = ""; exhibitionError.value = ""; removalError.value = ""; message.value = ""; checkError.value = ""; checkMessage.value = ""; receiptLookupNotFound.value = false; manualExitOpen.value = false; manualExitError.value = ""; previewError.value = ""; previewLoading.value = false; latestLoading.value = false; exhibitionConflict.value = false;
  Object.assign(featureForm, { note: "", sort: 0 }); Object.assign(exhibitionForm, { title: "", description: "", coverUrl: "", workIds: [], startAt: "", endAt: "", status: "draft", sort: 0 });
  featureBaseline.value = JSON.stringify(featureForm); exhibitionBaseline.value = JSON.stringify(exhibitionForm);
  query.value = ""; status.value = "all"; type.value = "all"; featuredQuery.value = ""; exhibitionQuery.value = ""; exhibitionFilter.value = "all"; assetQuery.value = ""; assetFilter.value = "all"; pickerQuery.value = "";
  workPage.value = 1; featuredPage.value = 1; exhibitionPage.value = 1; assetPage.value = 1; pickerPage.value = 1; resolveLeave?.(false); resolveLeave = null;
}
watch([query, status, type], () => { workPage.value = 1; }); watch(featuredQuery, () => { featuredPage.value = 1; }); watch([exhibitionQuery, exhibitionFilter], () => { exhibitionPage.value = 1; }); watch([assetQuery, assetFilter], () => { assetPage.value = 1; }); watch(pickerQuery, () => { pickerPage.value = 1; });
watch(workPages, value => { workPage.value = Math.min(workPage.value, value); }); watch(featuredPages, value => { featuredPage.value = Math.min(featuredPage.value, value); }); watch(exhibitionPages, value => { exhibitionPage.value = Math.min(exhibitionPage.value, value); }); watch(assetPages, value => { assetPage.value = Math.min(assetPage.value, value); }); watch(pickerPages, value => { pickerPage.value = Math.min(pickerPage.value, value); });
watch(identity, () => {
  clearState();
  if (canRead.value) {
    void load();
    restorePendingExhibition();
    if (pendingMutation.value) void checkPendingMutation();
  }
}, { immediate: true, flush: "sync" });
onBeforeRouteLeave(() => {
  if (mutationBusy.value || checking.value) { blockedLeave.value = true; return false; }
  if (pendingMutation.value && !exhibitionMetadataPersisted()) { blockedLeave.value = true; return false; }
  if (!featureDirty.value && !exhibitionDirty.value) return true;
  if (resolveLeave) return false;
  return new Promise<boolean>(resolve => { resolveLeave = resolve; requestDiscard("route"); });
});
onMounted(() => window.addEventListener("beforeunload", beforeUnload));
onBeforeUnmount(() => { disposed = true; clearState(); window.removeEventListener("beforeunload", beforeUnload); });
</script>

<template>
  <div class="org-works-view">
    <header class="works-page-head"><div><p class="works-eyebrow">校园创作空间</p><h2>校内作品</h2><p>{{ teacher ? '浏览你负责班级的作品、推荐、展映与教学素材。' : '汇集当前学校成员的创作，编排推荐与跨班展映。' }}</p></div><div class="works-head-actions"><button v-if="canWrite" type="button" class="org-primary" :disabled="mutationLocked" @click="openExhibition()"><OrgIcon name="works" :size="18" /> 新建展映</button><button v-if="canRead" type="button" class="org-secondary" :disabled="resourcesLoading" @click="refreshActive"><OrgIcon name="refresh" :size="18" /> {{ resourcesLoading ? '读取中…' : '刷新当前分区' }}</button></div></header>
    <p v-if="!canRead" class="works-permission" role="status">当前账号没有校内作品读取权限，请联系机构管理员。</p>
    <template v-else>
      <div class="works-scope-note"><OrgIcon name="shield" :size="18" /><p>{{ teacher ? '当前范围：你负责班级的有效成员。展映仅列出你可以访问的参展作品。' : '当前范围：本机构的有效成员。作品公开到广场仍需平台审核。' }}<span v-if="!canWrite"> 当前账号可只读浏览。</span></p></div>
      <div class="works-overview"><div><span>可访问作品</span><strong>{{ worksLoaded ? works.length : '—' }}</strong><small>{{ worksLoaded ? `${published} 部已发布` : '作品正在读取' }}</small></div><div><span>校内推荐</span><strong>{{ featuredLoaded ? featured.length : '—' }}</strong><small>按推荐语与顺序展示</small></div><div><span>{{ teacher ? '可访问展映' : '跨班展映' }}</span><strong>{{ exhibitionsLoaded ? exhibitions.length : '—' }}</strong><small>编排作品与展映时间</small></div></div>
      <div v-if="pendingMutation" class="works-pending" role="status" aria-live="polite"><div><strong>{{ pendingLabel }}结果待核对 · {{ pendingMutation.name }}</strong><p>{{ checkMessage }}</p><p v-if="checkError">{{ checkError }}</p></div><button type="button" class="org-secondary" :disabled="mutationBusy || checking" @click="checkPendingMutation">{{ checking ? '正在核对…' : '查询本次操作结果' }}</button></div>
      <p v-else-if="message" class="works-success" role="status">{{ message }}</p>
      <div class="works-tabs" role="tablist" aria-label="校内作品分区" @keydown="tabKeys"><button id="works-tab-works" type="button" role="tab" :tabindex="activeView === 'works' ? 0 : -1" :aria-selected="activeView === 'works'" aria-controls="works-content" @click="activeView = 'works'">作品 <span>{{ worksLoaded ? works.length : '—' }}</span></button><button id="works-tab-featured" type="button" role="tab" :tabindex="activeView === 'featured' ? 0 : -1" :aria-selected="activeView === 'featured'" aria-controls="works-content" @click="activeView = 'featured'">校内推荐 <span>{{ featuredLoaded ? featured.length : '—' }}</span></button><button id="works-tab-exhibitions" type="button" role="tab" :tabindex="activeView === 'exhibitions' ? 0 : -1" :aria-selected="activeView === 'exhibitions'" aria-controls="works-content" @click="activeView = 'exhibitions'">跨班展映 <span>{{ exhibitionsLoaded ? exhibitions.length : '—' }}</span></button><button id="works-tab-assets" type="button" role="tab" :tabindex="activeView === 'assets' ? 0 : -1" :aria-selected="activeView === 'assets'" aria-controls="works-content" @click="activeView = 'assets'">教学素材 <span>{{ assetsLoaded ? assets.length : '—' }}</span></button></div>
      <section id="works-content" class="works-section" role="tabpanel" :aria-labelledby="`works-tab-${activeView}`" :aria-busy="resourcesLoading">
        <template v-if="activeView === 'works'">
          <div class="works-section-head"><div><h3>成员作品</h3><p>按作品、创作者、类型和状态查找；打开预览查看当前内容。</p></div><span v-if="worksLoaded" class="works-result-count">筛选 {{ filteredWorks.length }} / {{ works.length }} 部</span></div>
          <div class="works-filters"><label class="works-search"><OrgIcon name="search" :size="18" /><input v-model="query" type="search" aria-label="搜索作品或创作者" placeholder="搜索作品、创作者或风格" /></label><label class="works-select"><span>状态</span><select v-model="status" aria-label="作品状态"><option value="all">全部状态</option><option value="draft">草稿</option><option value="pending">审核中</option><option value="published">已发布</option><option value="rejected">未通过</option><option value="archived">已归档</option></select></label><label class="works-select"><span>类型</span><select v-model="type" aria-label="作品类型"><option value="all">全部类型</option><option value="book">星页</option><option value="video">视频</option><option value="card">卡牌</option><option value="image">图片</option><option value="audio">音频</option></select></label></div>
          <div v-if="worksError" class="works-inline-error" role="alert"><p>{{ worksError }}<span v-if="worksLoaded"> 下方保留上次读取的作品。</span></p><button type="button" class="org-secondary" :disabled="worksLoading" @click="loadWorks">重新读取作品</button></div>
          <p v-if="worksLoading" class="works-loading" role="status">正在读取成员作品…</p>
          <div v-if="visibleWorks.length" class="works-grid"><article v-for="work in visibleWorks" :key="work.id" class="works-card"><div class="works-card-cover"><img v-if="mediaURL(work.coverUrl, API_BASE_URL)" v-media-src="mediaURL(work.coverUrl, API_BASE_URL)" alt="" loading="lazy" /><OrgIcon v-else name="works" :size="42" /><span class="works-badge" :class="work.status">{{ workStatus(work.status) }}</span><button type="button" class="works-preview-button" :aria-label="`预览《${work.title}》`" :disabled="mutationBusy || checking" @click="preview(work)"><OrgIcon name="eye" :size="18" /> 预览</button></div><div class="works-card-copy"><h4>{{ work.title }}</h4><p>{{ work.ownerName }}</p><p class="works-card-meta">{{ workSummary(work) }}</p><div class="works-card-stats"><span>{{ work.likeCount }} 喜欢</span><span>{{ work.viewCount }} 阅读</span></div><time>{{ formatDate(work.updatedAt) }}</time><footer><span v-if="isFeatured(work.id)" class="works-featured-mark">已推荐</span><button v-if="canWrite" type="button" class="org-text-btn" :disabled="mutationLocked || !featuredLoaded || featuredLoading || !!featuredError" @click="openFeature(work)">{{ isFeatured(work.id) ? '编辑推荐' : '推荐作品' }}</button></footer></div></article></div>
          <div v-else-if="worksLoaded && !worksLoading" class="works-empty"><OrgIcon name="works" :size="36" /><h4>{{ works.length ? '没有符合筛选的作品' : '暂时没有可访问作品' }}</h4><p>{{ works.length ? '调整搜索词、状态或类型后再查看。' : '成员开始创作后，作品会出现在这里。' }}</p><button v-if="query || status !== 'all' || type !== 'all'" type="button" class="org-secondary" @click="query = ''; status = 'all'; type = 'all'">清除作品筛选</button></div>
          <nav v-if="workPages > 1" class="works-pagination" aria-label="作品分页"><span>第 {{ workPage }} / {{ workPages }} 页</span><div><button type="button" class="org-secondary" :disabled="workPage <= 1" @click="workPage--">上一页</button><button type="button" class="org-secondary" :disabled="workPage >= workPages" @click="workPage++">下一页</button></div></nav>
        </template>
        <template v-else-if="activeView === 'featured'">
          <div class="works-section-head"><div><h3>校内推荐</h3><p>展示顺序越小越靠前。推荐保留原作品状态。</p></div><span v-if="featuredLoaded" class="works-result-count">筛选 {{ filteredFeatured.length }} / {{ featured.length }} 部</span></div>
          <div class="works-filters"><label class="works-search"><OrgIcon name="search" :size="18" /><input v-model="featuredQuery" type="search" aria-label="搜索校内推荐" placeholder="搜索作品、创作者或推荐语" /></label></div>
          <div v-if="featuredError" class="works-inline-error" role="alert"><p>{{ featuredError }}<span v-if="featuredLoaded"> 下方保留上次读取的推荐。</span></p><button type="button" class="org-secondary" :disabled="featuredLoading" @click="loadFeatured">重新读取校内推荐</button></div>
          <p v-if="featuredLoading" class="works-loading" role="status">正在读取校内推荐…</p>
          <div v-if="visibleFeatured.length" class="works-featured-list"><article v-for="item in visibleFeatured" :key="item.work.id" class="works-featured-row"><span class="works-featured-order" :aria-label="`展示顺序 ${item.featured.sort}`">{{ item.featured.sort }}</span><img v-if="mediaURL(item.work.coverUrl, API_BASE_URL)" class="works-featured-cover" v-media-src="mediaURL(item.work.coverUrl, API_BASE_URL)" alt="" /><div class="works-featured-copy"><h4>{{ item.work.title }}</h4><p>{{ item.work.ownerName }} · {{ workStatus(item.work.status) }}</p><p>{{ item.featured.note }}</p><time>{{ formatDate(item.featured.featuredAt) }}</time></div><div class="works-row-actions"><button type="button" class="org-text-btn" :disabled="mutationBusy || checking" @click="preview(item.work)">预览作品</button><template v-if="canWrite"><button type="button" class="org-text-btn" :disabled="mutationLocked || featuredLoading || !!featuredError" @click="openFeature(item.work)">编辑推荐</button><button type="button" class="org-text-btn danger" :disabled="mutationLocked || featuredLoading || !!featuredError" @click="unfeature(item)">取消推荐</button></template></div></article></div>
          <div v-else-if="featuredLoaded && !featuredLoading" class="works-empty"><OrgIcon name="works" :size="36" /><h4>{{ featuredQuery ? '没有符合搜索的推荐' : '暂无校内推荐' }}</h4><p>{{ featuredQuery ? '调整作品名、创作者或推荐语后再查看。' : '从作品分区选取作品，填写推荐语与展示顺序。' }}</p><button v-if="featuredQuery" type="button" class="org-secondary" @click="featuredQuery = ''">清除推荐搜索</button></div>
          <nav v-if="featuredPages > 1" class="works-pagination" aria-label="推荐分页"><span>第 {{ featuredPage }} / {{ featuredPages }} 页</span><div><button type="button" class="org-secondary" :disabled="featuredPage <= 1" @click="featuredPage--">上一页</button><button type="button" class="org-secondary" :disabled="featuredPage >= featuredPages" @click="featuredPage++">下一页</button></div></nav>
        </template>
        <template v-else-if="activeView === 'exhibitions'">
          <div class="works-section-head"><div><h3>{{ teacher ? '可访问的校内展映' : '跨班展映编排' }}</h3><p>{{ teacher ? '每场仅展示你有权访问的参展作品。' : '组织主题、展映时间和作品顺序，支持草稿、发布与归档。' }}</p></div><span v-if="exhibitionsLoaded" class="works-result-count">筛选 {{ filteredExhibitions.length }} / {{ exhibitions.length }} 场</span></div>
          <div class="works-filters"><label class="works-search"><OrgIcon name="search" :size="18" /><input v-model="exhibitionQuery" type="search" aria-label="搜索跨班展映" placeholder="搜索展映标题或简介" /></label><label class="works-select"><span>状态</span><select v-model="exhibitionFilter" aria-label="展映筛选状态"><option value="all">全部状态</option><option value="draft">草稿</option><option value="published">已发布</option><option value="archived">已归档</option></select></label></div>
          <div v-if="exhibitionsError" class="works-inline-error" role="alert"><p>{{ exhibitionsError }}<span v-if="exhibitionsLoaded"> 下方保留上次读取的展映。</span></p><button type="button" class="org-secondary" :disabled="exhibitionsLoading" @click="loadExhibitions">重新读取跨班展映</button></div>
          <p v-if="exhibitionsLoading" class="works-loading" role="status">正在读取跨班展映…</p>
          <div v-if="visibleExhibitions.length" class="works-exhibition-grid"><article v-for="item in visibleExhibitions" :key="item.id" class="works-exhibition-card"><div class="works-exhibition-cover"><img v-if="mediaURL(item.coverUrl, API_BASE_URL)" v-media-src="mediaURL(item.coverUrl, API_BASE_URL)" alt="" loading="lazy" /><OrgIcon v-else name="calendar" :size="42" /><span class="works-badge" :class="item.status">{{ exhibitionStatus(item.status) }}</span><span class="works-exhibition-count">{{ item.workIds.length }} 部{{ teacher ? '可访问' : '参展' }}作品</span></div><div class="works-exhibition-copy"><h4>{{ item.title }}</h4><p>{{ item.description || '未填写展映简介。' }}</p><dl><div><dt>开始</dt><dd>{{ formatDate(item.startAt) }}</dd></div><div><dt>结束</dt><dd>{{ formatDate(item.endAt) }}</dd></div><div><dt>顺序</dt><dd>{{ item.sort }}</dd></div></dl><footer><button type="button" class="org-text-btn" :disabled="!item.workIds.length || mutationBusy || checking" @click="previewExhibition(item)">预览整场作品</button><span v-if="canWrite"><button type="button" class="org-text-btn" :disabled="mutationLocked || exhibitionsLoading || !!exhibitionsError" @click="openExhibition(item)">编辑</button><button type="button" class="org-text-btn danger" :disabled="mutationLocked || exhibitionsLoading || !!exhibitionsError" @click="deleteExhibition(item)">删除</button></span></footer></div></article></div>
          <div v-else-if="exhibitionsLoaded && !exhibitionsLoading" class="works-empty"><OrgIcon name="calendar" :size="36" /><h4>{{ exhibitionQuery || exhibitionFilter !== 'all' ? '没有符合筛选的展映' : '暂无可访问的校内展映' }}</h4><p>挑选作品，编排校园创作主题活动。</p><button v-if="exhibitionQuery || exhibitionFilter !== 'all'" type="button" class="org-secondary" @click="exhibitionQuery = ''; exhibitionFilter = 'all'">清除展映筛选</button><button v-else-if="canWrite" type="button" class="org-primary" :disabled="mutationLocked" @click="openExhibition()">创建第一场展映</button></div>
          <nav v-if="exhibitionPages > 1" class="works-pagination" aria-label="展映分页"><span>第 {{ exhibitionPage }} / {{ exhibitionPages }} 页</span><div><button type="button" class="org-secondary" :disabled="exhibitionPage <= 1" @click="exhibitionPage--">上一页</button><button type="button" class="org-secondary" :disabled="exhibitionPage >= exhibitionPages" @click="exhibitionPage++">下一页</button></div></nav>
        </template>
        <template v-else>
          <div class="works-section-head"><div><h3>教学素材</h3><p>{{ teacher ? '展示你负责班级有效成员的可访问素材。' : '图片、音频、视频和文件按当前机构范围展示。' }}</p></div><span v-if="assetsLoaded" class="works-result-count">筛选 {{ filteredAssets.length }} / {{ assets.length }} 项</span></div>
          <div class="works-filters"><label class="works-search"><OrgIcon name="search" :size="18" /><input v-model="assetQuery" type="search" aria-label="搜索教学素材" placeholder="搜索素材名或上传成员" /></label><label class="works-select"><span>类型</span><select v-model="assetFilter" aria-label="素材类型"><option value="all">全部类型</option><option value="image">图片</option><option value="audio">音频</option><option value="video">视频</option><option value="file">文件</option></select></label></div>
          <div v-if="assetsError" class="works-inline-error" role="alert"><p>{{ assetsError }}<span v-if="assetsLoaded"> 下方保留上次读取的素材。</span></p><button type="button" class="org-secondary" :disabled="assetsLoading" @click="loadAssets">重新读取教学素材</button></div>
          <p v-if="assetsLoading" class="works-loading" role="status">正在读取教学素材…</p>
          <div v-if="visibleAssets.length" class="works-grid"><article v-for="item in visibleAssets" :key="item.id" class="works-card"><div class="works-card-cover"><img v-if="item.kind === 'image' && mediaURL(item.thumbUrl || item.url, API_BASE_URL)" v-media-src="mediaURL(item.thumbUrl || item.url, API_BASE_URL)" alt="" loading="lazy" /><OrgIcon v-else :name="item.kind === 'audio' ? 'audio' : item.kind === 'video' ? 'works' : 'upload'" :size="42" /><span class="works-badge">{{ assetKind(item.kind) }}</span></div><div class="works-card-copy"><h4>{{ item.name }}</h4><p>{{ item.ownerName || '机构成员' }} · {{ fileSize(item.size) }}</p><p class="works-card-meta">{{ item.width && item.height ? `${item.width} × ${item.height} · ` : '' }}{{ item.status === 'ready' ? '审核通过' : item.status === 'pending' ? '审核中' : '待处理' }}</p><time>{{ formatDate(item.createdAt) }}</time><footer><button type="button" class="org-text-btn" :disabled="mutationBusy || checking" @click="previewAsset(item)">打开素材</button></footer></div></article></div>
          <div v-else-if="assetsLoaded && !assetsLoading" class="works-empty"><OrgIcon name="upload" :size="36" /><h4>{{ assetQuery || assetFilter !== 'all' ? '没有符合筛选的素材' : '暂无可访问的教学素材' }}</h4><p>成员上传的素材会按当前账号范围展示在这里。</p><button v-if="assetQuery || assetFilter !== 'all'" type="button" class="org-secondary" @click="assetQuery = ''; assetFilter = 'all'">清除素材筛选</button></div>
          <nav v-if="assetPages > 1" class="works-pagination" aria-label="素材分页"><span>第 {{ assetPage }} / {{ assetPages }} 页</span><div><button type="button" class="org-secondary" :disabled="assetPage <= 1" @click="assetPage--">上一页</button><button type="button" class="org-secondary" :disabled="assetPage >= assetPages" @click="assetPage++">下一页</button></div></nav>
        </template>
      </section>
    </template>

    <OrgModal :open="featureOpen" :title="featureTarget && isFeatured(featureTarget.id) ? '编辑校内推荐' : '推荐校内作品'" subtitle="推荐语与展示顺序" width="580px" :busy="mutationBusy || checking" @close="closeFeature">
      <div class="org-works-dialog"><div v-if="featureTarget" class="works-form-target"><img v-if="mediaURL(featureTarget.coverUrl, API_BASE_URL)" v-media-src="mediaURL(featureTarget.coverUrl, API_BASE_URL)" alt="" /><div><h3>{{ featureTarget.title }}</h3><p>{{ featureTarget.ownerName }} · {{ workSummary(featureTarget) }}</p></div></div><form id="org-feature-form" @submit.prevent="saveFeature"><fieldset :disabled="mutationLocked || !canWrite" class="works-form-fields"><label class="org-field"><span>推荐语 <small>{{ runeCount(featureForm.note.trim()) }} / 200 字</small></span><textarea v-model="featureForm.note" rows="4" required placeholder="说明推荐理由或课程背景" /></label><label class="org-field"><span>推荐展示顺序</span><input v-model.number="featureForm.sort" type="number" min="0" max="100000" step="1" required /><small>填写 0–100000 的整数，越小越靠前。</small></label></fieldset></form><p class="works-form-note">推荐只在校内展示，原作品和公开审核状态保持各自流程。</p><p v-if="featureError" class="works-form-error" role="alert">{{ featureError }}</p><div v-if="pendingFeature" class="works-form-pending"><p>{{ checkMessage }}</p><p v-if="checkError">{{ checkError }}</p><button type="button" class="org-secondary" :disabled="checking || mutationBusy" @click="checkPendingMutation">{{ checking ? '正在核对…' : '查询当前推荐' }}</button><button v-if="manualExitAvailable" type="button" class="org-text-btn danger" @click="openManualExit">人工结束未知状态</button></div></div>
      <template #footer><div class="org-works-footer"><button type="button" class="org-secondary" :disabled="mutationBusy || checking" @click="closeFeature">{{ pendingFeature ? '关闭' : '取消' }}</button><button v-if="!pendingFeature" type="submit" form="org-feature-form" class="org-primary" :disabled="mutationLocked || !canWrite">{{ savingKind === 'feature' ? '保存中…' : '保存推荐' }}</button></div></template>
    </OrgModal>
    <OrgModal :open="exhibitionOpen" :title="editingExhibition ? '编辑校内展映' : '新建校内展映'" subtitle="主题、作品与时间安排" width="860px" :busy="mutationBusy || checking || latestLoading" @close="closeExhibition">
      <div class="org-works-dialog"><form id="org-exhibition-form" @submit.prevent="saveExhibition"><fieldset :disabled="mutationLocked || !canWrite || latestLoading" class="works-form-fields"><div class="works-form-grid"><label class="org-field full"><span>展映标题 <small>{{ runeCount(exhibitionForm.title.trim()) }} / 80 字</small></span><input v-model="exhibitionForm.title" required placeholder="例如：星光自然观察展" /></label><label class="org-field full"><span>展映简介 <small>{{ runeCount(exhibitionForm.description.trim()) }} / 500 字</small></span><textarea v-model="exhibitionForm.description" rows="3" placeholder="说明本次展映的主题、班级或课程背景" /></label><label class="org-field"><span>开始时间</span><input v-model="exhibitionForm.startAt" type="datetime-local" step="any" required /></label><label class="org-field"><span>结束时间</span><input v-model="exhibitionForm.endAt" type="datetime-local" step="any" required /></label><label class="org-field"><span>展映状态</span><select v-model="exhibitionForm.status"><option value="draft">草稿</option><option value="published">已发布</option><option value="archived">已归档</option></select></label><label class="org-field"><span>展映展示顺序</span><input v-model.number="exhibitionForm.sort" type="number" min="0" max="100000" step="1" required /></label><label class="org-field full"><span>封面地址</span><input v-model="exhibitionForm.coverUrl" placeholder="https://… 或 /uploads/…" /><small>留空时使用首部参展作品封面。</small></label></div><section class="works-picker"><div class="works-picker-head"><h3>选择参展作品</h3><span>已选 {{ exhibitionForm.workIds.length }} / 50 部</span></div><label class="works-search"><OrgIcon name="search" :size="18" /><input v-model="pickerQuery" type="search" aria-label="搜索参展作品" placeholder="搜索作品或创作者，多页选择会保留" /></label><ul v-if="exhibitionForm.workIds.length" class="works-selected-list" aria-label="已选参展作品"><li v-for="(id, index) in exhibitionForm.workIds" :key="id"><span>{{ index + 1 }}. {{ selectedWork(id)?.title || '作品当前不可访问' }}</span><button type="button" :aria-label="`移除参展作品 ${selectedWork(id)?.title || index + 1}`" @click="toggleExhibitionWork(id)"><OrgIcon name="close" :size="17" /></button></li></ul><p v-if="worksLoading" class="works-loading">正在读取参展作品…</p><div class="works-picker-list"><label v-for="work in visiblePickerWorks" :key="work.id" :class="{ selected: exhibitionForm.workIds.includes(work.id) }"><input type="checkbox" :checked="exhibitionForm.workIds.includes(work.id)" :disabled="!exhibitionForm.workIds.includes(work.id) && exhibitionForm.workIds.length >= 50" @change="toggleExhibitionWork(work.id)" /><img v-if="mediaURL(work.coverUrl, API_BASE_URL)" v-media-src="mediaURL(work.coverUrl, API_BASE_URL)" alt="" /><span><strong>{{ work.title }}</strong><small>{{ work.ownerName }} · {{ workSummary(work) }} · {{ workStatus(work.status) }}</small></span></label><p v-if="worksLoaded && !worksLoading && !visiblePickerWorks.length" class="works-picker-empty">没有符合搜索的参展作品。</p></div><nav v-if="pickerPages > 1" class="works-pagination" aria-label="参展作品分页"><span>第 {{ pickerPage }} / {{ pickerPages }} 页</span><div><button type="button" class="org-secondary" :disabled="pickerPage <= 1" @click="pickerPage--">上一页</button><button type="button" class="org-secondary" :disabled="pickerPage >= pickerPages" @click="pickerPage++">下一页</button></div></nav></section></fieldset></form><div v-if="worksError || !worksLoaded && !worksLoading" class="works-inline-error" role="alert"><p>{{ worksError || '参展作品尚未读取，请先确认可访问的作品范围。' }}</p><button type="button" class="org-secondary" :disabled="worksLoading || mutationBusy || checking" @click="loadWorks">重新读取参展作品</button></div><p v-if="editingExhibition" class="works-form-note">当前读取版本：{{ formatDate(editingExhibition.updatedAt) }}。保存会校验此版本。</p><p class="works-form-note">展映引用所选作品。删除展映保留成员的原作品。</p><p v-if="exhibitionError" class="works-form-error" role="alert">{{ exhibitionError }}</p><section v-if="exhibitionConflict" class="works-conflict"><h3>展映版本已变化</h3><p>当前输入已保留。请核对最新记录，再选择重新载入。</p><dl v-if="latestExhibition"><div><dt>最新标题</dt><dd>{{ latestExhibition.title }}</dd></div><div><dt>最新状态</dt><dd>{{ exhibitionStatus(latestExhibition.status) }} · {{ latestExhibition.workIds.length }} 部作品</dd></div><div><dt>最新时间</dt><dd>{{ formatDate(latestExhibition.startAt) }} 至 {{ formatDate(latestExhibition.endAt) }}</dd></div></dl><div class="works-conflict-actions"><button type="button" class="org-secondary" :disabled="latestLoading || mutationLocked" @click="readLatestExhibition">{{ latestLoading ? '读取中…' : '查询最新展映记录' }}</button><button v-if="latestExhibition" type="button" class="org-secondary" :disabled="latestLoading || mutationLocked" @click="reloadLatestExhibition">重新载入最新版本</button></div></section><div v-if="pendingExhibition" class="works-form-pending"><p>{{ checkMessage }}</p><p v-if="checkError">{{ checkError }}</p><button type="button" class="org-secondary" :disabled="checking || mutationBusy" @click="checkPendingMutation">{{ checking ? '正在核对…' : '查询展映保存结果' }}</button><button v-if="manualExitAvailable" type="button" class="org-text-btn danger" @click="openManualExit">人工结束未知状态</button></div></div>
      <template #footer><div class="org-works-footer"><button type="button" class="org-secondary" :disabled="mutationBusy || checking || latestLoading" @click="closeExhibition">{{ pendingExhibition ? '关闭' : '取消' }}</button><button v-if="!pendingExhibition" type="submit" form="org-exhibition-form" class="org-primary" :disabled="mutationLocked || !canWrite || exhibitionConflict || latestLoading">{{ savingKind.startsWith('exhibition.') ? '保存中…' : '保存展映' }}</button></div></template>
    </OrgModal>
    <OrgModal :open="removalOpen" :title="removalTarget?.kind === 'unfeature' ? '取消校内推荐？' : '删除校内展映？'" subtitle="请核对当前记录" width="560px" :busy="mutationBusy || checking" @close="closeRemoval"><div class="org-works-dialog"><h3 class="works-removal-name">{{ removalTarget?.kind === 'unfeature' ? removalTarget.item.work.title : removalTarget?.item.title }}</h3><p>{{ removalTarget?.kind === 'unfeature' ? '该作品将从校内推荐中移除，原作品保留。' : '将删除这场展映的编排记录，所有参展作品保留。' }}</p><p v-if="removalTarget?.kind === 'exhibition.delete'" class="works-form-note">{{ removalTarget.item.workIds.length }} 部参展作品 · {{ exhibitionStatus(removalTarget.item.status) }}</p><p v-if="removalError" class="works-form-error" role="alert">{{ removalError }}</p><p v-if="pendingMutation" class="works-form-pending">{{ checkMessage }}</p></div><template #footer><div class="org-works-footer"><button type="button" class="org-secondary" :disabled="mutationBusy || checking" @click="closeRemoval">{{ pendingMutation ? '关闭' : '取消' }}</button><button v-if="pendingMutation" type="button" class="org-secondary" :disabled="mutationBusy || checking" @click="checkPendingMutation">{{ checking ? '正在核对…' : '查询当前状态' }}</button><button v-if="manualExitAvailable" type="button" class="org-text-btn danger" @click="openManualExit">人工结束未知状态</button><button v-if="!pendingMutation" type="button" class="org-primary works-danger-button" :disabled="mutationLocked || !canWrite" @click="confirmRemoval">{{ mutationBusy ? '正在处理…' : removalTarget?.kind === 'unfeature' ? '确认取消推荐' : '确认删除展映' }}</button></div></template></OrgModal>
    <OrgModal :open="discardOpen" title="放弃未保存的修改？" subtitle="当前输入尚未保存" width="520px" :busy="mutationBusy || checking" @close="cancelDiscard"><div class="org-works-dialog"><p>{{ discardTarget === 'reload-exhibition' ? '重新载入会使用最新展映记录替换当前输入。' : '离开当前编辑会放弃未保存的输入。' }}</p></div><template #footer><div class="org-works-footer"><button type="button" class="org-secondary" @click="cancelDiscard">继续编辑</button><button type="button" class="org-primary" @click="confirmDiscard">{{ discardTarget === 'reload-exhibition' ? '使用最新记录' : '放弃修改' }}</button></div></template></OrgModal>
    <OrgModal :open="blockedLeave" title="请先完成操作核对" subtitle="当前操作仍在处理中" width="540px" :busy="mutationBusy || checking" @close="blockedLeave = false"><div class="org-works-dialog"><p>{{ pendingMutation ? '本次提交结果仍未确认，请先查询对应操作记录后再离开，避免重复变更。' : '当前保存或查询尚未结束，请稍候。' }}</p></div><template #footer><div class="org-works-footer"><button type="button" class="org-secondary" :disabled="mutationBusy || checking" @click="blockedLeave = false">留在作品页</button><button v-if="pendingMutation" type="button" class="org-primary" :disabled="mutationBusy || checking" @click="checkPendingMutation">查询本次操作结果</button><button v-if="manualExitAvailable" type="button" class="org-text-btn danger" @click="openManualExit">人工结束未知状态</button></div></template></OrgModal>
    <OrgModal :open="previewOpen" :title="previewTitle" subtitle="当前作品内容 · 只读" width="1000px" @close="closePreview"><div class="org-works-dialog"><nav v-if="previewIDs.length > 1" class="works-exhibition-preview-nav" aria-label="展映作品切换"><button type="button" class="org-secondary" :disabled="previewIndex === 0" @click="switchPreview(previewIndex - 1)">上一部作品</button><span aria-live="polite">第 {{ previewIndex + 1 }} / {{ previewIDs.length }} 部</span><button type="button" class="org-secondary" :disabled="previewIndex >= previewIDs.length - 1" @click="switchPreview(previewIndex + 1)">下一部作品</button></nav><p v-if="previewLoading" class="works-loading" role="status">正在读取作品内容…</p><div v-else-if="previewError" class="works-inline-error" role="alert"><p>{{ previewError }}</p><button type="button" class="org-secondary" @click="loadPreview">重新读取作品预览</button></div><WorkPreview v-else-if="previewDetail" :key="previewDetail.work.id" :detail="previewDetail" /><p v-else class="works-empty">当前没有可访问的参展作品。</p></div><template #footer><div class="org-works-footer"><button type="button" class="org-secondary" @click="closePreview">关闭预览</button></div></template></OrgModal>
    <OrgModal :open="assetOpen" :title="assetTarget?.name || '素材预览'" subtitle="教学素材 · 只读" width="820px" @close="assetOpen = false"><div v-if="assetTarget" class="org-works-dialog"><p class="works-form-note">{{ assetTarget.ownerName || '机构成员' }} · {{ assetKind(assetTarget.kind) }} · {{ fileSize(assetTarget.size) }}</p><img v-if="assetTarget.kind === 'image' && mediaURL(assetTarget.url, API_BASE_URL)" :key="assetMediaVersion" class="works-asset-image" v-media-src="mediaURL(assetTarget.url, API_BASE_URL)" :alt="assetTarget.name" @error="assetMediaError = '素材图片读取失败，请重试。'" /><audio v-else-if="assetTarget.kind === 'audio' && mediaURL(assetTarget.url, API_BASE_URL)" :key="assetMediaVersion" class="works-asset-media" controls preload="none" v-media-src="mediaURL(assetTarget.url, API_BASE_URL)" @error="assetMediaError = '素材音频读取失败，请重试。'" /><video v-else-if="assetTarget.kind === 'video' && mediaURL(assetTarget.url, API_BASE_URL)" :key="assetMediaVersion" class="works-asset-media" controls preload="none" v-media-src="mediaURL(assetTarget.url, API_BASE_URL)" @error="assetMediaError = '素材视频读取失败，请重试。'" /><p v-else class="works-form-note">{{ mediaURL(assetTarget.url, API_BASE_URL) ? '文件可通过下方链接打开。' : '素材地址无效，请重新读取素材列表。' }}</p><div v-if="assetMediaError" class="works-inline-error" role="alert"><p>{{ assetMediaError }}</p><button type="button" class="org-secondary" @click="retryAssetMedia">重新读取素材媒体</button></div></div><template #footer><div class="org-works-footer"><button type="button" class="org-secondary" @click="assetOpen = false">关闭</button><a v-if="assetTarget && mediaURL(assetTarget.url, API_BASE_URL)" class="org-primary" v-media-href="mediaURL(assetTarget.url, API_BASE_URL)" target="_blank" rel="noopener noreferrer">打开原素材</a></div></template></OrgModal>
    <OrgUnknownCommandExitModal :open="manualExitOpen && !!pendingMutation" :busy="checking || mutationBusy" :error="manualExitError" @close="cancelManualExit" @confirm="confirmManualExit" />
  </div>
</template>
