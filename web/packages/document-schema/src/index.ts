export const DOCUMENT_SCHEMA_VERSION = 1 as const;

export type PageRatio = "1:1" | "16:9" | "9:16" | "4:3" | "3:4";

export type CanvasObjectType = "text" | "image" | "shape" | "icon" | "sticker";

export type CanvasObject = {
  id: string;
  type: CanvasObjectType;
  x: number;
  y: number;
  width: number;
  height: number;
  rotation: number;
  zIndex: number;
  visible: boolean;
  locked: boolean;
  name: string;
  props: Record<string, unknown>;
};

export type BookPage = {
  id: string;
  index: number;
  kind: "cover" | "page" | "back-cover";
  ratio: PageRatio;
  background: string;
  backgroundColor: string;
  narration: string;
  audioUrl?: string;
  audioVoiceId?: string;
  audioStatus?: string;
  musicId?: string;
  objects: CanvasObject[];
};

export type BookMeta = {
  title: string;
  author: string;
  institution?: string;
  style: string;
  ratio: PageRatio;
  language: string;
  dedication?: string;
};

export type BookDocument = {
  schemaVersion: typeof DOCUMENT_SCHEMA_VERSION;
  workId: string;
  revision: number;
  meta: BookMeta;
  pages: BookPage[];
  musicId?: string;
  musicTitle?: string;
  updatedAt: string;
};

export type Character = {
  id: string;
  sourceLibraryId?: string;
  name: string;
  category: string;
  role: string;
  age: string;
  gender: string;
  appearance: string;
  style: string;
  prompt: string;
  imageUrl: string;
  refImageUrl?: string;
  status: string;
  createdAt: string;
};

export type Shot = {
  id: string;
  index: number;
  act: string;
  title: string;
  description: string;
  narration: string;
  visual: string;
  pageId?: string;
  status: string;
};

export type Book = {
  workId: string;
  step: number;
  theme: string;
  genre: string;
  ageRange: string;
  language: string;
  perspective: string;
  wordTarget: number;
  deepThink: boolean;
  webSearch: boolean;
  personification: boolean;
  story: string;
  synopsis: string;
  moral: string;
  storyVersion: number;
  characters: Character[];
  shots: Shot[];
  updatedAt: string;
};

export const RATIO_SIZES: Record<PageRatio, { width: number; height: number; label: string }> = {
  "1:1": { width: 1000, height: 1000, label: "方形 1:1" },
  "16:9": { width: 1280, height: 720, label: "横屏 16:9" },
  "9:16": { width: 720, height: 1280, label: "竖屏 9:16" },
  "4:3": { width: 1200, height: 900, label: "星页 4:3" },
  "3:4": { width: 900, height: 1200, label: "竖版 3:4" },
};

export function createId(prefix: string): string {
  const random =
    typeof crypto !== "undefined" && "randomUUID" in crypto
      ? crypto.randomUUID().replaceAll("-", "").slice(0, 12)
      : Math.random().toString(36).slice(2, 14);
  return `${prefix}_${random}`;
}

export function createEmptyPage(
  index: number,
  ratio: PageRatio = "4:3",
  kind: BookPage["kind"] = "page",
): BookPage {
  return {
    id: createId("pg"),
    index,
    kind,
    ratio,
    background: "",
    backgroundColor: "#FFF8EE",
    narration: "",
    objects: [],
  };
}

export function createTextObject(
  text = "双击编辑文字",
  overrides: Partial<CanvasObject> = {},
): CanvasObject {
  return {
    id: createId("obj"),
    type: "text",
    x: 120,
    y: 160,
    width: 560,
    height: 160,
    rotation: 0,
    zIndex: 1,
    visible: true,
    locked: false,
    name: "文字",
    props: {
      text,
      fontSize: 42,
      color: "#2B1E3E",
      fontFamily: "Noto Serif SC",
      fontWeight: 600,
      align: "left",
      lineHeight: 1.35,
      letterSpacing: 0,
      vertical: false,
    },
    ...overrides,
  };
}

export function duplicateObject(object: CanvasObject): CanvasObject {
  return {
    ...object,
    id: createId("obj"),
    x: object.x + 24,
    y: object.y + 24,
    props: { ...object.props },
  };
}

export function isDocument(value: unknown): value is BookDocument {
  if (!value || typeof value !== "object") return false;
  const candidate = value as Partial<BookDocument>;
  return (
    candidate.schemaVersion === DOCUMENT_SCHEMA_VERSION &&
    typeof candidate.workId === "string" &&
    Array.isArray(candidate.pages)
  );
}
