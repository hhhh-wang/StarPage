type Layer = {
  type: string;
  visible: boolean;
  props: Record<string, unknown>;
};

type LayerBounds = {
  x: number;
  y: number;
  width: number;
  height: number;
  rotation: number;
  zIndex: number;
};

// 使用画布内容宽度，排除弹窗工具栏及过渡动画对坐标的影响。
export function observeCanvasWidth(element: HTMLElement, width: { value: number }) {
  width.value = element.clientWidth;
  const observer = new ResizeObserver(([entry]) => {
    if (entry) width.value = entry.contentRect.width;
  });
  observer.observe(element);
  return () => observer.disconnect();
}

// 阅读、编辑和审核使用同一套作品坐标与默认样式，和 internal/editor/render.go 对齐。
export function canvasObjectStyle(object: LayerBounds, scale: number, zOffset = 1) {
  return {
    left: `${object.x * scale}px`,
    top: `${object.y * scale}px`,
    width: `${object.width * scale}px`,
    height: `${object.height * scale}px`,
    transform: `rotate(${object.rotation}deg)`,
    zIndex: object.zIndex + zOffset,
  };
}

// 旧图层缺省为 cover，与服务端导出的历史行为一致。
export function canvasImageFit(value: unknown) {
  switch (value) {
    case "contain":
    case "fill":
    case "none":
    case "scale-down":
      return value;
    default:
      return "cover";
  }
}

export function canvasFontFamily(value: unknown) {
  return typeof value === "string" && value.trim() ? value.trim() : "Noto Serif SC";
}

export function usesDocumentFonts(objects: readonly Layer[]) {
  return objects.some(object => object.visible && object.type === "text" &&
    /\bNoto (?:Sans|Serif) SC\b/i.test(canvasFontFamily(object.props.fontFamily)));
}

export function canvasTextStyle(props: Layer["props"], scale: number) {
  const align = props.align;
  return {
    display: "block",
    width: "100%",
    height: "100%",
    overflow: "hidden",
    overflowWrap: "break-word",
    color: String(props.color || "#2B1E3E"),
    fontSize: `${Number(props.fontSize ?? 36) * scale}px`,
    fontFamily: canvasFontFamily(props.fontFamily),
    fontWeight: String(props.fontWeight ?? 400),
    letterSpacing: `${Number(props.letterSpacing ?? 0) * scale}px`,
    writingMode: props.vertical ? "vertical-rl" : "horizontal-tb",
    textAlign: align === "center" || align === "right" || align === "justify" ? align : "left",
    lineHeight: String(props.lineHeight ?? 1.35),
    whiteSpace: "pre-wrap",
  } as const;
}

export function canvasShapeStyle({ type, props }: Pick<Layer, "type" | "props">, scale: number) {
  // 旧机构作品还包含 rect / ellipse 和 stroke 字段。
  const radius = Number(props.borderRadius ?? (type === "shape" ? 22 : 0));
  const border = props.border || props.stroke;
  const thickness = Number(props.border ? props.borderWidth ?? 2 : props.strokeWidth ?? 1);
  return {
    width: "100%",
    height: "100%",
    backgroundColor: String(props.fill || "#F3C9A7"),
    borderRadius: type === "ellipse" ? "50%" : `${radius * scale}px`,
    border: border ? `${thickness * scale}px solid ${String(border)}` : undefined,
  };
}

export function canvasGlyphStyle(props: Layer["props"], scale: number) {
  return {
    display: "flex",
    alignItems: "center",
    justifyContent: "center",
    width: "100%",
    height: "100%",
    overflow: "hidden",
    fontWeight: 400,
    lineHeight: "normal",
    color: String(props.color || "#F5B84B"),
    fontSize: `${Number(props.size ?? 64) * scale}px`,
    fontFamily: typeof props.fontFamily === "string" ? props.fontFamily : undefined,
  };
}
