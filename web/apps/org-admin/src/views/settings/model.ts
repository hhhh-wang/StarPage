import type { AuditLog, Organization, OrgProfile } from "../../types";

export type SettingsDraft = {
  name: string; contact: string; phone: string; brandColor: string;
  minorPolicy: { allowSelfPublish: boolean; allowVoiceClone: boolean; allowUpload: boolean; dailyGenerationLimit: number | string };
};
export type SettingsRecovery = { organizationId: string; actorId: string; oldVersion: string; kind: "unknown" | "conflict" };
const record = (value: unknown): value is Record<string, unknown> => !!value && typeof value === "object" && !Array.isArray(value);
export const copy = <T,>(value: T): T => JSON.parse(JSON.stringify(value)) as T;

export function blankSettings(): SettingsDraft {
  return { name: "", contact: "", phone: "", brandColor: "#2e6b56", minorPolicy: { allowSelfPublish: true, allowVoiceClone: false, allowUpload: true, dailyGenerationLimit: 20 } };
}
export function settingsDraft(value: Organization): SettingsDraft {
  return { name: value.name, contact: value.contact, phone: value.phone, brandColor: value.brandColor || "#2e6b56", minorPolicy: value.minorPolicy ? copy(value.minorPolicy) : blankSettings().minorPolicy };
}
export function readOrganization(value: unknown, organizationId: string): Organization {
  if (!record(value) || value.id !== organizationId || value.status !== "active" || !["name", "code", "contact", "phone", "brandColor", "updatedAt", "createdAt"].every(key => typeof value[key] === "string")) throw new Error("机构资料与当前账号不一致，请重新读取。");
  if (![value.quotaPoints, value.usedPoints, value.storageQuotaMb].every(number => Number.isSafeInteger(number) && Number(number) >= 0)) throw new Error("机构额度资料不完整，请重新读取。");
  if (value.minorPolicy != null) {
    const policy = value.minorPolicy;
    if (!record(policy) || !["allowSelfPublish", "allowVoiceClone", "allowUpload"].every(key => typeof policy[key] === "boolean") || !Number.isInteger(policy.dailyGenerationLimit) || Number(policy.dailyGenerationLimit) < 0 || Number(policy.dailyGenerationLimit) > 100) throw new Error("未成年人策略资料不完整，请重新读取。");
  }
  return copy(value) as Organization;
}
export function readProfile(value: unknown, organizationId: string, actorId: string): OrgProfile {
  if (!record(value) || !record(value.admin) || value.admin.id !== actorId || value.admin.organizationId !== organizationId || value.admin.status !== "active" || !Array.isArray(value.permissions) || !value.permissions.every(permission => typeof permission === "string")) throw new Error("机构资料超出当前账号范围，请重新登录核对。");
  const organization = readOrganization(value.organization, organizationId);
  return { ...copy(value), organization } as OrgProfile;
}
export function settingsInput(draft: SettingsDraft) {
  const name = draft.name.trim(), contact = draft.contact.trim(), phone = draft.phone.trim(), brandColor = draft.brandColor.trim();
  if (!name || [...name].length > 80) throw new Error("学校名称需为 1–80 个字符。");
  if ([...contact].length > 30 || [...phone].length > 30) throw new Error("联系人和联系电话各最多 30 个字符。");
  if (!/^#[0-9a-fA-F]{6}$/.test(brandColor)) throw new Error("品牌色需使用完整的 #RRGGBB 格式。");
  const limit = draft.minorPolicy.dailyGenerationLimit;
  if (typeof limit !== "number" || !Number.isInteger(limit) || limit < 0 || limit > 100) throw new Error("每日生成次数需为 0–100 的整数。");
  return { name, contact, phone, brandColor, minorPolicy: { allowSelfPublish: draft.minorPolicy.allowSelfPublish, allowVoiceClone: draft.minorPolicy.allowVoiceClone, allowUpload: draft.minorPolicy.allowUpload, dailyGenerationLimit: limit } };
}
export function sameSettings(value: Organization, draft: SettingsDraft) {
  try { return JSON.stringify(settingsInput(settingsDraft(value))) === JSON.stringify(settingsInput(draft)); } catch { return false; }
}
export function readAudits(value: unknown, organizationId: string): AuditLog[] {
  if (!Array.isArray(value)) throw new Error("机构审计列表不完整，请重新读取。");
  const seen = new Set<string>();
  return value.map(row => {
    if (!record(row) || typeof row.id !== "string" || !row.id || seen.has(row.id) || row.organizationId && row.organizationId !== organizationId || !["actorId", "actorName", "actorType", "action", "resourceType", "resourceId", "summary", "createdAt"].every(key => typeof row[key] === "string")) throw new Error("审计记录超出当前机构范围或格式不完整。");
    seen.add(row.id); return copy(row) as AuditLog;
  });
}
export function displayDate(value?: string) {
  if (!value || value.startsWith("0001-")) return "未提供";
  const date = new Date(value);
  return Number.isFinite(date.getTime()) ? new Intl.DateTimeFormat("zh-CN", { year: "numeric", month: "2-digit", day: "2-digit", hour: "2-digit", minute: "2-digit", hour12: false }).format(date) : "时间不可读";
}
const storageKey = (organizationId: string, actorId: string) => `starpage.orgAdmin.pendingSettings:${encodeURIComponent(organizationId)}:${encodeURIComponent(actorId)}`;
export function storeRecovery(value: SettingsRecovery) { sessionStorage.setItem(storageKey(value.organizationId, value.actorId), JSON.stringify(value)); }
export function clearRecovery(organizationId: string, actorId: string) { sessionStorage.removeItem(storageKey(organizationId, actorId)); }
export function readRecovery(organizationId: string, actorId: string): SettingsRecovery | null {
  const raw = sessionStorage.getItem(storageKey(organizationId, actorId));
  if (!raw) return null;
  const value: unknown = JSON.parse(raw);
  if (!record(value) || value.organizationId !== organizationId || value.actorId !== actorId || typeof value.oldVersion !== "string" || !["unknown", "conflict"].includes(String(value.kind))) throw new Error("上次设置操作的进度不可读，请先核对当前设置。");
  return value as SettingsRecovery;
}
