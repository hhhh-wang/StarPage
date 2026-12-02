export type OrgCommandFamily = "curriculum" | "exhibition" | "quota";

export type OrgCommandMetadata = {
  version: 1;
  family: OrgCommandFamily;
  kind: string;
  requestKey: string;
  resourceId: string;
  expectedUpdatedAt?: string;
};

export type OrgCurriculumCommandResult = {
  requestKey: string;
  kind: string;
  course?: unknown;
  template?: unknown;
  legacy?: boolean;
};

export type OrgExhibitionCommandResult = {
  kind: string;
  requestKey?: string;
  organizationId: string;
  exhibitionId: string;
  exhibition?: unknown;
  deleted: boolean;
  createdAt: string;
  updatedAt: string;
  legacy?: boolean;
};

export type OrgQuotaCommandReceipt = {
  schemaVersion: 1;
  requestKey: string;
  organizationId: string;
  actorId: string;
  kind: "quota.allocate";
  resourceId: string;
  userId: string;
  points: number;
  scope?: "organization" | "teacher";
  status: "succeeded";
  createdAt: string;
  memberBalanceAfter?: number;
  teacherBalanceAfter?: number;
  usedPointsAfter?: number;
  remainingAfter?: number;
  legacy?: boolean;
};

const requestKeyPattern = /^[A-Za-z0-9_-]{8,100}$/;

function record(value: unknown): value is Record<string, unknown> {
  return !!value && typeof value === "object" && !Array.isArray(value);
}

function requestKey(value: unknown): string {
  if (typeof value !== "string" || !requestKeyPattern.test(value)) throw new Error("原请求标识无效，请重新核对操作记录。");
  return value;
}

function identifier(value: unknown, label: string): string {
  if (typeof value !== "string" || !value) throw new Error(`${label}缺少有效身份，请继续核对。`);
  return value;
}

function timestamp(value: unknown): string {
  if (typeof value !== "string" || !Number.isFinite(Date.parse(value))) throw new Error("原操作时间无效，请继续核对。");
  return value;
}

function optionalNonnegativeInteger(value: unknown): number | undefined {
  if (value === undefined) return undefined;
  if (!Number.isSafeInteger(value) || Number(value) < 0) throw new Error("原操作余额事实无效，请继续核对。");
  return Number(value);
}

export function orgCommandEndpoint(family: OrgCommandFamily, key: string): string {
  return {
    curriculum: `/api/org/v1/curriculum-commands/${encodeURIComponent(key)}`,
    exhibition: `/api/org/v1/exhibition-commands/${encodeURIComponent(key)}`,
    quota: `/api/org/v1/quota/commands/${encodeURIComponent(key)}`,
  }[family];
}

export function orgCommandMetadataStorageKey(family: OrgCommandFamily, organizationId: string, actorId: string): string {
  return `starpage.org.commandRecovery:${family}:${encodeURIComponent(organizationId)}:${encodeURIComponent(actorId)}`;
}

export function storeOrgCommandMetadata(family: OrgCommandFamily, organizationId: string, actorId: string, metadata: Omit<OrgCommandMetadata, "version" | "family">): void {
  const expectedUpdatedAt = typeof metadata.expectedUpdatedAt === "string" && metadata.expectedUpdatedAt ? timestamp(metadata.expectedUpdatedAt) : undefined;
  const value: OrgCommandMetadata = {
    version: 1,
    family,
    kind: metadata.kind,
    requestKey: requestKey(metadata.requestKey),
    resourceId: typeof metadata.resourceId === "string" ? metadata.resourceId : "",
    ...(expectedUpdatedAt ? { expectedUpdatedAt } : {}),
  };
  sessionStorage.setItem(orgCommandMetadataStorageKey(family, organizationId, actorId), JSON.stringify(value));
}

export function readOrgCommandMetadata(family: OrgCommandFamily, organizationId: string, actorId: string): OrgCommandMetadata | null {
  const storageKey = orgCommandMetadataStorageKey(family, organizationId, actorId);
  const raw = sessionStorage.getItem(storageKey);
  if (!raw) return null;
  let value: unknown;
  try { value = JSON.parse(raw); } catch { sessionStorage.removeItem(storageKey); return null; }
  if (!record(value) || value.version !== 1 || value.family !== family || typeof value.kind !== "string" || typeof value.resourceId !== "string") {
    sessionStorage.removeItem(storageKey);
    return null;
  }
  try {
    return {
      version: 1,
      family,
      kind: value.kind,
      requestKey: requestKey(value.requestKey),
      resourceId: value.resourceId,
      ...(value.expectedUpdatedAt === undefined ? {} : { expectedUpdatedAt: timestamp(value.expectedUpdatedAt) }),
    };
  } catch {
    sessionStorage.removeItem(storageKey);
    return null;
  }
}

export function clearOrgCommandMetadata(family: OrgCommandFamily, organizationId: string, actorId: string): void {
  sessionStorage.removeItem(orgCommandMetadataStorageKey(family, organizationId, actorId));
}

export function readCurriculumCommandResult(value: unknown, organizationId: string, expectedKey: string, kinds: readonly string[], expectedResourceId = ""): OrgCurriculumCommandResult {
  if (!record(value) || value.requestKey !== expectedKey || typeof value.kind !== "string" || !kinds.includes(value.kind) || value.legacy !== undefined && typeof value.legacy !== "boolean") throw new Error("原课程或模板操作回执与原请求不一致，请继续核对。");
  const isCourse = ["course.create", "course.update"].includes(value.kind);
  const isTemplate = ["template.create", "template.update", "template.use"].includes(value.kind);
  if (isCourse && !record(value.course) || isTemplate && !record(value.template)) throw new Error("原课程或模板操作回执缺少目标记录，请继续核对。");
  const target = isCourse ? value.course as Record<string, unknown> : value.template as Record<string, unknown>;
  const targetOrganization = isCourse ? target.schoolId : target.organizationId;
  if (typeof target.id !== "string" || !target.id || expectedResourceId && target.id !== expectedResourceId || targetOrganization !== organizationId) {
    throw new Error("原课程或模板回执与当前机构或目标记录不一致，请继续核对。");
  }
  return { requestKey: expectedKey, kind: value.kind, course: value.course, template: value.template, legacy: value.legacy === true };
}

export function readExhibitionCommandResult(value: unknown, organizationId: string, expectedKey: string, expectedID = ""): OrgExhibitionCommandResult {
  if (!record(value) || typeof value.kind !== "string" || !["exhibition.create", "exhibition.update", "exhibition.delete"].includes(value.kind) || value.requestKey !== expectedKey || value.organizationId !== organizationId || typeof value.exhibitionId !== "string" || !value.exhibitionId || expectedID && value.exhibitionId !== expectedID || typeof value.deleted !== "boolean" || value.legacy !== undefined && typeof value.legacy !== "boolean") {
    throw new Error("原展映操作回执与原请求或机构不一致，请继续核对。");
  }
  const result: OrgExhibitionCommandResult = {
    kind: value.kind,
    requestKey: expectedKey,
    organizationId,
    exhibitionId: identifier(value.exhibitionId, "原展映"),
    deleted: value.deleted,
    createdAt: timestamp(value.createdAt),
    updatedAt: timestamp(value.updatedAt),
    legacy: value.legacy === true,
  };
  if (value.kind === "exhibition.delete") {
    if (!result.deleted || value.exhibition !== undefined || result.legacy) throw new Error("原展映删除回执不完整，请继续核对。");
    return result;
  }
  if (result.deleted || !record(value.exhibition) || value.exhibition.id !== result.exhibitionId || value.exhibition.organizationId !== organizationId) throw new Error("原展映回执缺少当前机构目标记录，请继续核对。");
  result.exhibition = value.exhibition;
  return result;
}

export function readQuotaCommandReceipt(value: unknown, organizationId: string, expectedKey: string, userId = ""): OrgQuotaCommandReceipt {
  if (!record(value) || value.schemaVersion !== 1 || value.requestKey !== expectedKey || value.organizationId !== organizationId || typeof value.actorId !== "string" || !value.actorId || value.kind !== "quota.allocate" || typeof value.userId !== "string" || !value.userId || userId && value.userId !== userId || value.resourceId !== value.userId || !Number.isSafeInteger(value.points) || Number(value.points) < 1 || Number(value.points) > 1_000_000_000 || value.status !== "succeeded" || value.legacy !== undefined && typeof value.legacy !== "boolean" || value.scope !== undefined && !["organization", "teacher"].includes(String(value.scope))) {
    throw new Error("原积分分配回执与原请求或机构不一致，请继续核对。");
  }
  const receipt: OrgQuotaCommandReceipt = {
    schemaVersion: 1,
    requestKey: expectedKey,
    organizationId,
    actorId: value.actorId,
    kind: "quota.allocate",
    resourceId: value.userId,
    userId: value.userId,
    points: Number(value.points),
    scope: value.scope === "teacher" ? "teacher" : value.scope === "organization" ? "organization" : undefined,
    status: "succeeded",
    createdAt: timestamp(value.createdAt),
    memberBalanceAfter: optionalNonnegativeInteger(value.memberBalanceAfter),
    teacherBalanceAfter: optionalNonnegativeInteger(value.teacherBalanceAfter),
    usedPointsAfter: optionalNonnegativeInteger(value.usedPointsAfter),
    remainingAfter: optionalNonnegativeInteger(value.remainingAfter),
    legacy: value.legacy === true,
  };
  if (receipt.legacy) {
    if (receipt.scope !== undefined || receipt.memberBalanceAfter !== undefined || receipt.teacherBalanceAfter !== undefined || receipt.usedPointsAfter !== undefined || receipt.remainingAfter !== undefined) throw new Error("旧积分分配回执不应包含余额事实，请继续核对。");
  } else {
    if (!receipt.scope || receipt.memberBalanceAfter === undefined || receipt.remainingAfter === undefined) throw new Error("新积分分配回执缺少本次余额事实，请继续核对。");
    if (receipt.scope === "teacher" && (receipt.teacherBalanceAfter === undefined || receipt.usedPointsAfter !== undefined) || receipt.scope === "organization" && (receipt.usedPointsAfter === undefined || receipt.teacherBalanceAfter !== undefined)) {
      throw new Error("新积分分配回执缺少来源余额或使用额度事实，请继续核对。");
    }
  }
  return receipt;
}
