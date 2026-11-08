export const DOCUMENT_SCHEMA_VERSION = 1 as const;

export type PageRatio = "1:1" | "16:9" | "9:16" | "4:3" | "3:4";

export type CanvasObject = {
  id: string;
  type: "text" | "image" | "shape" | "icon";
  x: number;
  y: number;
  width: number;
  height: number;
  rotation: number;
  zIndex: number;
  visible: boolean;
  locked: boolean;
  props: Record<string, unknown>;
};

export type BookPage = {
  id: string;
  index: number;
  kind: "cover" | "page" | "back-cover";
  ratio: PageRatio;
  background: string;
  objects: CanvasObject[];
};

export type BookDocument = {
  schemaVersion: typeof DOCUMENT_SCHEMA_VERSION;
  id: string;
  title: string;
  revision: number;
  pages: BookPage[];
  updatedAt: string;
};
