import type { StudentAssignmentView, Work } from "../../types";

export function assignmentStatus(item: StudentAssignmentView, now = Date.now()) {
  if (item.assignment.status !== "active") return "closed";
  if (item.submission?.status === "reviewed") return "reviewed";
  if (item.submission) return "submitted";
  if (Date.parse(item.assignment.dueAt) < now) return "overdue";
  return "pending";
}
export function assignmentLabel(item: StudentAssignmentView, now = Date.now()) {
  return { pending: "待提交", overdue: "已逾期 · 可补交", submitted: "待点评", reviewed: "已点评", closed: "已关闭" }[assignmentStatus(item, now)];
}
export function educationDate(value?: string) {
  if (!value || !Number.isFinite(Date.parse(value))) return "未设置";
  return new Intl.DateTimeFormat("zh-CN", { year: "numeric", month: "2-digit", day: "2-digit", hour: "2-digit", minute: "2-digit" }).format(new Date(value));
}
export function learningWorkPath(work: Pick<Work, "type" | "id">) {
  const id = encodeURIComponent(work.id);
  if (work.type === "book") return `/editor/${id}`;
  if (work.type === "video") return `/create/video/${id}`;
  if (work.type === "card") return `/cards/${id}`;
  return "/works";
}
export function learningWorkType(type: string) {
  return ({ book: "星页", video: "视频", card: "卡牌", image: "图片", audio: "音频" } as Record<string, string>)[type] || "作品";
}
