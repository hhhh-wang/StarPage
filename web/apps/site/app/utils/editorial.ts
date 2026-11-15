export function queryText(query: Record<string, unknown>, key: string, limit = 200) { return typeof query[key] === 'string' ? (query[key] as string).trim().slice(0, limit) : ''; }
export function queryPage(query: Record<string, unknown>) { const page = Number(queryText(query, 'page')); return Number.isSafeInteger(page) && page > 0 ? Math.min(1000000, page) : 1; }
export function blogQuery(query: Record<string, unknown>) { const type = queryText(query, 'type'); return { type: ['blog','tutorial','changelog'].includes(type) ? type : 'all', q: queryText(query, 'q'), page: queryPage(query) }; }
export function blogParams(filter: ReturnType<typeof blogQuery>): Record<string, string> { return { ...(filter.type !== 'all' ? { type: filter.type } : {}), ...(filter.q ? { q: filter.q } : {}), ...(filter.page > 1 ? { page: String(filter.page) } : {}) }; }
export function editorialDate(value?: string, time = false) {
  if (!value || !Number.isFinite(Date.parse(value))) return '时间待公布';
  return new Intl.DateTimeFormat('zh-CN', { year: 'numeric', month: '2-digit', day: '2-digit', ...(time ? { hour: '2-digit', minute: '2-digit' } as const : {}) }).format(new Date(value));
}
export function articleType(type: string) { return ({ blog: '创作博客', tutorial: '使用教程', changelog: '更新日志' } as Record<string,string>)[type] || '文章'; }
export function activityPhase(activity: { startAt: string; endAt: string }, now: number) {
  const start = Date.parse(activity.startAt), end = Date.parse(activity.endAt);
  if (!Number.isFinite(start) || !Number.isFinite(end) || end <= start) return 'unknown';
  return now >= end ? 'ended' : now < start ? 'upcoming' : 'ongoing';
}
export function phaseLabel(phase: string) { return ({ upcoming: '即将开始', ongoing: '进行中', ended: '已结束', unknown: '时间待公布' } as Record<string,string>)[phase] || '时间待公布'; }
