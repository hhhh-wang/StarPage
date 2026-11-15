export type SquareQuery = { type: string; q: string; topic: string; seriesId: string; sort: string; page: number };
export function parseSquareQuery(query: Record<string, unknown>): SquareQuery {
  query = query && typeof query === "object" ? query : {};
  const text = (key: string) => typeof query[key] === "string" ? query[key] as string : "";
  const page = Number(text("page") || query.page || 1);
  return {
    type: ["book", "video", "image", "card", "audio", "all"].includes(text("type")) ? text("type") : "book",
    sort: ["latest", "hot", "views", "recommended"].includes(text("sort")) ? text("sort") : "latest",
    q: text("q").trim().slice(0, 200), topic: text("topic").trim().slice(0, 80), seriesId: text("seriesId").slice(0, 120),
    page: Number.isSafeInteger(page) && page > 0 ? Math.min(page, 1000000) : 1,
  };
}
export function squareQueryParams(value: SquareQuery): Record<string, string> {
  return { ...(value.q ? { q: value.q } : {}), ...(value.type !== "book" ? { type: value.type } : {}), ...(value.topic ? { topic: value.topic } : {}), ...(value.seriesId ? { seriesId: value.seriesId } : {}), ...(value.sort !== "latest" ? { sort: value.sort } : {}), ...(value.page > 1 ? { page: String(value.page) } : {}) };
}
export function squarePageNumbers(page: number, total: number) {
  const first = Math.max(1, Math.min(page - 2, total - 4));
  return Array.from({ length: Math.min(5, total) }, (_, i) => first + i);
}
