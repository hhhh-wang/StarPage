import type { QuotaData } from "../../types";
import { readQuotaCommandReceipt } from "../../lib/org-command-recovery";
import type { OrgQuotaCommandReceipt } from "../../lib/org-command-recovery";

export type AllocationInput = { userId: string; points: number; reason: string; requestKey: string };
export type PendingAllocation = { organizationId: string; actorId: string; userId: string; points: number; requestKey: string };

function record(value: unknown): value is Record<string, unknown> { return !!value && typeof value === "object" && !Array.isArray(value); }
function nonnegative(value: unknown): value is number { return Number.isSafeInteger(value) && Number(value) >= 0; }

export function readQuota(value: unknown, organizationId: string, teacher: boolean): QuotaData {
  if (!record(value) || !organizationId || value.organizationId !== organizationId || value.scope !== (teacher ? "teacher" : "organization")) {
    throw new Error("积分资料与当前机构或可访问范围不一致，请重新读取。");
  }
  if (![value.quotaPoints, value.usedPoints, value.storageQuotaMb].every(nonnegative) || !Number.isSafeInteger(value.remaining) || !Array.isArray(value.allocations)) {
    throw new Error("积分资料不完整，暂时无法确认可分配余额。");
  }
  const seen = new Set<string>();
  const allocations = value.allocations.map(row => {
    if (!record(row) || typeof row.userId !== "string" || !row.userId || seen.has(row.userId) || typeof row.name !== "string" || !["student", "teacher"].includes(String(row.role)) || !nonnegative(row.balance) || !nonnegative(row.lifetime)) {
      throw new Error("成员积分资料不完整，请重新读取。");
    }
    if (teacher && row.role !== "student") throw new Error("返回的成员超出教师可访问的学生范围。");
    seen.add(row.userId);
    return { userId: row.userId, name: row.name, role: String(row.role), balance: row.balance, lifetime: row.lifetime };
  });
  return { organizationId, scope: teacher ? "teacher" : "organization", quotaPoints: Number(value.quotaPoints), usedPoints: Number(value.usedPoints), remaining: Number(value.remaining), storageQuotaMb: Number(value.storageQuotaMb), allocations };
}

export function createRequestKey() {
  if (typeof crypto.randomUUID === "function") return crypto.randomUUID();
  const bytes = crypto.getRandomValues(new Uint8Array(16));
  bytes[6] = (bytes[6]! & 15) | 64; bytes[8] = (bytes[8]! & 63) | 128;
  const hex = [...bytes].map(value => value.toString(16).padStart(2, "0")).join("");
  return `${hex.slice(0, 8)}-${hex.slice(8, 12)}-${hex.slice(12, 16)}-${hex.slice(16, 20)}-${hex.slice(20)}`;
}

export function allocationInput(userId: string, points: number | string, reason: string, remaining: number): AllocationInput {
  if (!userId) throw new Error("请选择当前机构内可分配的成员。");
  if (typeof points !== "number" || !Number.isSafeInteger(points) || points < 1 || points > 1_000_000_000) throw new Error("分配积分必须是 1–1,000,000,000 的整数。");
  if (points > remaining) throw new Error(`可分配积分不足，当前最多可分配 ${Math.max(0, remaining).toLocaleString()} 积分。`);
  const trimmed = reason.trim();
  if (!trimmed || [...trimmed].length > 200) throw new Error("请填写 1–200 字的分配原因。");
  return { userId, points, reason: trimmed, requestKey: createRequestKey() };
}

export function readQuotaCommandResponse(value: unknown, pending: PendingAllocation, teacher: boolean): { quota: QuotaData; receipt: OrgQuotaCommandReceipt } {
  if (!record(value)) throw new Error("积分分配响应不完整，请查询原请求核对。");
  const receipt = readQuotaCommandReceipt(value.receipt, pending.organizationId, pending.requestKey, pending.userId);
  if (receipt.actorId !== pending.actorId || receipt.points !== pending.points) throw new Error("积分分配回执与原请求不一致，请继续核对。");
  return { quota: readQuota(value.quota, pending.organizationId, teacher), receipt };
}

export function allocationStorageKey(organizationId: string, actorId: string) { return `starpage.orgAdmin.pendingQuota:${encodeURIComponent(organizationId)}:${encodeURIComponent(actorId)}`; }
export function readPendingAllocation(organizationId: string, actorId: string): PendingAllocation | null {
  const raw = sessionStorage.getItem(allocationStorageKey(organizationId, actorId));
  if (!raw) return null;
  const value: unknown = JSON.parse(raw);
  if (!record(value) || value.organizationId !== organizationId || value.actorId !== actorId || typeof value.userId !== "string" || !value.userId || typeof value.requestKey !== "string" || !/^[a-zA-Z0-9_-]{8,100}$/.test(value.requestKey) || !nonnegative(value.points) || value.points < 1 || value.points > 1_000_000_000) {
    throw new Error("上次分配的进度无法识别，请先联系机构管理员核对该笔操作。");
  }
  return { organizationId, actorId, userId: value.userId, points: value.points, requestKey: value.requestKey };
}
export function storePendingAllocation(pending: PendingAllocation) { sessionStorage.setItem(allocationStorageKey(pending.organizationId, pending.actorId), JSON.stringify(pending)); }
export function removePendingAllocation(pending: PendingAllocation) { sessionStorage.removeItem(allocationStorageKey(pending.organizationId, pending.actorId)); }
