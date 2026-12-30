export function publicLink(value?: string, studioBase?: string): string {
  const link = value?.trim() || "";
  if (studioBase && (link === "/studio" || link === "/studio/")) return studioLink(studioBase);
  if (/^\/(?!\/)/.test(link) && !/[\\\u0000-\u001f]/.test(link)) return link;
  try { const url = new URL(link); return ["http:", "https:"].includes(url.protocol) && !url.username && !url.password ? url.href : ""; } catch { return ""; }
}

export function studioLink(base: string, path = "/") { return `${base.replace(/\/$/, "")}${path.startsWith("/") ? path : "/" + path}`; }

export function loginRedirect(value: unknown) {
  if (typeof value !== 'string' || !/^\/(?!\/)/.test(value) || /[\\\u0000-\u001f]/.test(value) || /^\/login(?:[/?#]|$)/.test(value)) return '/';
  return value;
}

export function notificationLink(value: string | undefined, studioBase: string) {
  const safe = publicLink(value, studioBase);
  if (!safe || !safe.startsWith("/")) return safe;
  if (/^\/(profile|billing|jobs|works|editor|create|cards|assignments|learning|tools)([/?#]|$)/.test(safe)) return studioLink(studioBase, safe);
  return safe;
}
