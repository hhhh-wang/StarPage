import { createApiClient } from "@starpage/api-client";

type ArticleList = { items: Array<{ slug: string; publishedAt: string }> };
type Activity = { id: string; status: string };

function escapeXml(value: string) {
  return value.replace(/[<>&'"]/g, (char) => ({ "<": "&lt;", ">": "&gt;", "&": "&amp;", "'": "&apos;", '"': "&quot;" })[char] || char);
}

export default defineEventHandler(async (event) => {
  const config = useRuntimeConfig(event);
  const siteBase = String(config.public.siteBase || "").replace(/\/$/, "");
  const apiBase = String(config.public.apiBase || "").replace(/\/$/, "");
  const api = createApiClient({ baseUrl: apiBase });

  const staticPaths = ["/", "/square", "/blog", "/activities", "/membership", "/edu", "/kids", "/about", "/privacy", "/terms"];
  const urls: Array<{ loc: string; lastmod?: string }> = staticPaths.map((path) => ({ loc: `${siteBase}${path}` }));

  try {
    const articles = await api.get<ArticleList>("/api/public/v1/cms/articles", { pageSize: 50 });
    for (const article of articles.items || []) {
      urls.push({ loc: `${siteBase}/blog/${article.slug}`, lastmod: article.publishedAt });
    }
  } catch {
    // 公开内容接口不可用时仍返回静态页面，避免整份 sitemap 失败。
  }
  try {
    const activities = await api.get<Activity[]>("/api/public/v1/cms/activities");
    for (const activity of activities || []) {
      if (activity.status === "published") urls.push({ loc: `${siteBase}/activities/${activity.id}` });
    }
  } catch {
    // 同上，活动接口失败不影响静态页收录。
  }

  const body = [
    '<?xml version="1.0" encoding="UTF-8"?>',
    '<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">',
    ...urls.map((url) => `  <url><loc>${escapeXml(url.loc)}</loc>${url.lastmod ? `<lastmod>${escapeXml(url.lastmod)}</lastmod>` : ""}</url>`),
    "</urlset>",
  ].join("\n");

  setHeader(event, "Content-Type", "application/xml; charset=utf-8");
  return body;
});
