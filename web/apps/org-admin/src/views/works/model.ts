import type { Asset, OrgExhibition, Work } from "../../types";

export type FeaturedWork = {
  work: Work;
  featured: { workId: string; organizationId: string; note: string; sort: number; featuredAt: string; featuredBy?: string };
};
export type FeatureInput = { note: string; sort: number };
export type ExhibitionForm = {
  title: string; description: string; coverUrl: string; workIds: string[];
  startAt: string; endAt: string; status: string; sort: number;
};
export type ExhibitionInput = ExhibitionForm & { requestKey?: string; expectedUpdatedAt?: string };

export type PreviewObject = {
  id: string; type: string; x: number; y: number; width: number; height: number;
  rotation: number; zIndex: number; visible: boolean; name: string; props: Record<string, unknown>;
};
export type PreviewPage = {
  id: string; index: number; kind: string; ratio: string; background: string;
  backgroundColor: string; narration: string; audioUrl?: string; objects: PreviewObject[];
};
export type OrgPreview = {
  work: Work;
  document?: { schemaVersion: number; workId: string; revision: number; updatedAt: string; meta: { title: string; author: string; ratio: string }; pages: PreviewPage[] };
  book?: {
    workId: string; story: string; synopsis: string; moral: string;
    characters: Array<{ id: string; name: string; role: string; appearance: string; imageUrl: string }>;
    shots: Array<{ id: string; index: number; title: string; narration: string; description: string; visual: string }>;
  };
  video?: {
    workId: string; ratio: string; summary: string; script: string; moral: string; duration: number;
    shots: Array<{ id: string; index: number; title: string; narration: string; visual: string; imageUrl: string; clipUrl?: string; duration: number; subtitle: string; transition: string; transitionDuration: number }>;
  };
  cardSet?: {
    set: { id: string; workId: string; name: string; description: string };
    theme: { name: string; description: string };
    cards: Array<{
      id: string; setId: string; index: number; type: string; name: string; title: string;
      rarity: string; role: string; cost: number; attack: number; health: number; element: string;
      skillName: string; skillDescription: string; backstory: string; imageUrl: string;
      backColor: string; backText: string; status: string;
    }>;
  };
};

// 与编辑器文档和渲染 Worker 使用相同设计尺寸，缩放只影响预览，不改写作品。
export const previewSizes: Record<string, { width: number; height: number }> = {
  "1:1": { width: 1000, height: 1000 }, "16:9": { width: 1280, height: 720 },
  "9:16": { width: 720, height: 1280 }, "4:3": { width: 1200, height: 900 },
  "3:4": { width: 900, height: 1200 },
};

const record = (value: unknown): value is Record<string, unknown> => !!value && typeof value === "object";
const text = (value: unknown) => typeof value === "string";
const count = (value: unknown) => typeof value === "number" && Number.isFinite(value) && value >= 0;
export const runeCount = (value: string) => Array.from(value).length;
export function createRequestKey() {
  if (typeof crypto.randomUUID === "function") return crypto.randomUUID();
  const bytes = crypto.getRandomValues(new Uint8Array(16));
  bytes[6] = (bytes[6]! & 15) | 64; bytes[8] = (bytes[8]! & 63) | 128;
  const hex = Array.from(bytes, byte => byte.toString(16).padStart(2, "0")).join("");
  return `${hex.slice(0, 8)}-${hex.slice(8, 12)}-${hex.slice(12, 16)}-${hex.slice(16, 20)}-${hex.slice(20)}`;
}

export function readWorks(value: unknown, organizationId: string): Work[] {
  if (!Array.isArray(value) || value.some(work => !record(work) || !text(work.id) || !work.id || !text(work.ownerId) || !work.ownerId || !text(work.title) || !text(work.ownerName) || !text(work.type) || !text(work.status) || !text(work.updatedAt) || !count(work.pageCount) || !count(work.likeCount) || !count(work.viewCount) || work.deletedAt || work.organizationId && work.organizationId !== organizationId)) {
    throw new Error("作品响应与当前可访问范围不一致，请重新读取。");
  }
  if (new Set(value.map(work => work.id)).size !== value.length) throw new Error("作品响应包含重复记录，请重新读取。");
  return value as Work[];
}
export function readFeatured(value: unknown, organizationId: string): FeaturedWork[] {
  if (!Array.isArray(value) || value.some(item => !record(item) || !record(item.featured) || item.featured.organizationId !== organizationId || !text(item.featured.workId) || !text(item.featured.note) || !Number.isInteger(item.featured.sort) || !text(item.featured.featuredAt))) {
    throw new Error("推荐响应与当前机构不一致，请重新读取。");
  }
  const rows = value as FeaturedWork[];
  readWorks(rows.map(item => item.work), organizationId);
  if (rows.some(item => item.featured.workId !== item.work.id)) throw new Error("推荐作品与记录不一致，请重新读取。");
  return rows;
}
export function readExhibitions(value: unknown, organizationId: string): OrgExhibition[] {
  if (!Array.isArray(value) || value.some(item => !record(item) || !text(item.id) || !item.id || item.organizationId !== organizationId || !text(item.title) || !text(item.description) || !text(item.coverUrl) || !Array.isArray(item.workIds) || item.workIds.some(id => !text(id) || !id) || !text(item.startAt) || !text(item.endAt) || !text(item.updatedAt) || !["draft", "published", "archived"].includes(String(item.status)) || !Number.isInteger(item.sort))) {
    throw new Error("展映响应与当前机构或可访问范围不一致，请重新读取。");
  }
  if (new Set(value.map(item => item.id)).size !== value.length) throw new Error("展映响应包含重复记录，请重新读取。");
  return value as OrgExhibition[];
}
export function readAssets(value: unknown, organizationId: string): Asset[] {
  if (!Array.isArray(value) || value.some(item => !record(item) || !text(item.id) || !item.id || item.organizationId !== organizationId || !text(item.name) || !text(item.url) || !text(item.kind) || !text(item.createdAt) || !count(item.size) || ["rejected", "deleted"].includes(String(item.status)))) {
    throw new Error("素材响应与当前机构或可访问范围不一致，请重新读取。");
  }
  return value as Asset[];
}
export function readPreview(value: unknown, workId: string, organizationId: string): OrgPreview {
  if (!record(value)) throw new Error("作品预览响应不完整，请重新读取。");
  const work = readWorks([value.work], organizationId)[0]!;
  if (work.id !== workId) throw new Error("预览返回了其他作品，请重新读取。");
  const result = { ...value };
  if (value.document != null) {
    const document = value.document;
    if (!record(document) || document.schemaVersion !== 1 || document.workId !== workId || !Number.isInteger(document.revision) || Number(document.revision) < 0 || !record(document.meta) || !text(document.meta.title) || !text(document.meta.author) || !text(document.meta.ratio) || document.pages !== null && !Array.isArray(document.pages)) {
      throw new Error("星页文档版本或结构无效，无法预览。请重新读取。");
    }
    const pages = (document.pages === null ? [] : document.pages as unknown[]).map(page => {
      if (!record(page) || !text(page.id) || !text(page.ratio) || !previewSizes[page.ratio] || !text(page.background) || !text(page.backgroundColor) || !text(page.narration) || page.objects !== null && !Array.isArray(page.objects)) throw new Error("星页页面结构无效，无法预览。请重新读取。");
      const objects = page.objects === null ? [] : page.objects as unknown[];
      if (objects.some(item => !record(item) || !text(item.id) || !text(item.type) || !record(item.props) || typeof item.visible !== "boolean" || [item.x, item.y, item.width, item.height, item.rotation, item.zIndex].some(number => typeof number !== "number" || !Number.isFinite(number)) || Number(item.width) < 0 || Number(item.height) < 0)) throw new Error("星页图层结构无效，无法预览。请重新读取。");
      return { ...page, objects };
    });
    result.document = { ...document, pages };
  }
  // Go 旧草稿的 nil 切片会返回 null，空列表不应阻断有效文档的预览。
  if (value.book != null) {
    const book = value.book;
    if (!record(book) || book.workId !== workId || book.shots !== null && !Array.isArray(book.shots) || book.characters !== null && !Array.isArray(book.characters)) throw new Error("星页创作内容与当前作品不一致。");
    const shots = book.shots === null ? [] : book.shots as unknown[], characters = book.characters === null ? [] : book.characters as unknown[];
    if (shots.some(shot => !record(shot) || !text(shot.id)) || characters.some(character => !record(character) || !text(character.id))) throw new Error("星页角色或分镜结构无效，请重新读取。");
    result.book = { ...book, shots, characters };
  }
  if (value.video != null) {
    const video = value.video;
    if (!record(video) || video.workId !== workId || video.shots !== null && !Array.isArray(video.shots)) throw new Error("视频分镜与当前作品不一致。");
    const shots = video.shots === null ? [] : video.shots as unknown[];
    if (shots.some(shot => !record(shot) || !text(shot.id) || !count(shot.index) || !count(shot.duration))) throw new Error("视频分镜结构无效，请重新读取。");
    result.video = { ...video, shots };
  }
  if (value.cardSet != null) {
    const project = value.cardSet;
    if (!record(project) || !record(project.set) || project.set.workId !== workId || !record(project.theme) || project.cards !== null && !Array.isArray(project.cards)) throw new Error("卡牌套组与当前作品不一致。");
    const cards = project.cards === null ? [] : project.cards as unknown[];
    if (cards.some(card => !record(card) || !text(card.id) || !count(card.index) || card.setId !== (project.set as Record<string, unknown>).id)) throw new Error("卡牌内容与当前套组不一致，请重新读取。");
    result.cardSet = { ...project, cards };
  }
  return result as OrgPreview;
}

export function featureInput(form: FeatureInput): FeatureInput {
  const note = form.note.trim(), sort = Number(form.sort);
  if (!note || runeCount(note) > 200) throw new Error("推荐语需为 1–200 字。");
  if (!Number.isInteger(sort) || sort < 0 || sort > 100000 || String(form.sort).trim() === "") throw new Error("展示顺序需为 0–100000 的整数。");
  return { note, sort };
}
export function toLocalInput(value: string) {
  const date = new Date(value);
  if (!Number.isFinite(date.getTime())) return "";
  const pad = (number: number, length = 2) => String(number).padStart(length, "0");
  return `${pad(date.getFullYear(), 4)}-${pad(date.getMonth() + 1)}-${pad(date.getDate())}T${pad(date.getHours())}:${pad(date.getMinutes())}:${pad(date.getSeconds())}${date.getMilliseconds() ? `.${pad(date.getMilliseconds(), 3)}` : ""}`;
}
function inputDate(value: string, original?: string) {
  if (!/^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}(?::\d{2}(?:\.\d{1,3})?)?$/.test(value) || !Number.isFinite(Date.parse(value))) throw new Error("请填写有效的开始与结束时间。");
  return original && value === toLocalInput(original) ? original : new Date(value).toISOString();
}
export function validCoverURL(value: string) {
  if (!value) return true;
  if (/[\s\\\u0000-\u001f]/.test(value) || value.startsWith("//")) return false;
  if (value.startsWith("/")) return !value.split("/").some(part => part === ".." || part === ".");
  try { const url = new URL(value); return ["http:", "https:"].includes(url.protocol) && !url.username && !url.password; } catch { return false; }
}
export function exhibitionInput(form: ExhibitionForm, works: Work[], current?: OrgExhibition | null): ExhibitionInput {
  const title = form.title.trim(), description = form.description.trim(), coverUrl = form.coverUrl.trim(), sort = Number(form.sort);
  if (!title || runeCount(title) > 80 || runeCount(description) > 500) throw new Error("展映标题需为 1–80 字，简介不得超过 500 字。");
  if (!Number.isInteger(sort) || sort < 0 || sort > 100000 || String(form.sort).trim() === "") throw new Error("展示顺序需为 0–100000 的整数。");
  if (!["draft", "published", "archived"].includes(form.status)) throw new Error("请选择有效的展映状态。");
  if (!validCoverURL(coverUrl)) throw new Error("封面需为安全站内路径或 HTTP(S) 地址。");
  if (!form.workIds.length || form.workIds.length > 50 || new Set(form.workIds).size !== form.workIds.length) throw new Error("请选择 1–50 部不同的校内作品。");
  if (form.workIds.some(id => !works.some(work => work.id === id))) throw new Error("部分已选作品已不可访问，请重新读取作品后核对。");
  const startAt = inputDate(form.startAt, current?.startAt), endAt = inputDate(form.endAt, current?.endAt);
  if (Date.parse(endAt) <= Date.parse(startAt)) throw new Error("展映结束时间必须晚于开始时间。");
  return { title, description, coverUrl, sort, status: form.status, workIds: [...form.workIds], startAt, endAt, ...(current ? { expectedUpdatedAt: current.updatedAt } : {}) };
}
export function sameExhibition(exhibition: OrgExhibition, input: ExhibitionInput, cover: string) {
  return exhibition.title === input.title && exhibition.description === input.description && exhibition.coverUrl === (input.coverUrl || cover) && exhibition.status === input.status && exhibition.sort === input.sort && Date.parse(exhibition.startAt) === Date.parse(input.startAt) && Date.parse(exhibition.endAt) === Date.parse(input.endAt) && JSON.stringify(exhibition.workIds) === JSON.stringify(input.workIds);
}
export function sameFeature(item: FeaturedWork | undefined, input: FeatureInput) { return !!item && item.featured.note === input.note && item.featured.sort === input.sort; }
export function mediaURL(value?: string, baseUrl = "") {
  if (!value || /[\u0000-\u001f\\]/.test(value)) return "";
  if (/^data:(?:image|audio|video)\/[a-z0-9.+-]+[;,]/i.test(value)) return value;
  if (!validCoverURL(value)) return "";
  return value.startsWith("/") ? `${baseUrl.replace(/\/$/, "")}${value}` : value;
}
export function workStatus(value: string) { return ({ draft: "草稿", pending: "审核中", published: "已发布", rejected: "未通过", archived: "已归档" } as Record<string, string>)[value] || "其他状态"; }
export function exhibitionStatus(value: string) { return ({ draft: "草稿", published: "已发布", archived: "已归档" } as Record<string, string>)[value] || "其他状态"; }
export function workType(value: string) { return ({ book: "星页", video: "视频", card: "卡牌", image: "图片", audio: "音频" } as Record<string, string>)[value] || "作品"; }
export function assetKind(value: string) { return ({ image: "图片", audio: "音频", video: "视频", file: "文件" } as Record<string, string>)[value] || "素材"; }
export function formatDate(value: string) { return Number.isFinite(Date.parse(value)) ? new Intl.DateTimeFormat("zh-CN", { year: "numeric", month: "2-digit", day: "2-digit", hour: "2-digit", minute: "2-digit" }).format(new Date(value)) : "时间未提供"; }
export function fileSize(size: number) { return size >= 1024 * 1024 ? `${(size / 1024 / 1024).toFixed(1)} MB` : `${Math.max(1, Math.round(size / 1024))} KB`; }
export function matchesQuery(value: string, query: string) { return value.toLocaleLowerCase().includes(query.trim().toLocaleLowerCase()); }
