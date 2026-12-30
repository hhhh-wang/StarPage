export type Point = { x: number; y: number };
export type Brush = "brush" | "erase" | "lasso" | "pick";
export type Stroke = {
  brush: Brush;
  points: Point[];
  color: string;
  size: number;
};
export type Frame = { left: number; top: number; width: number; height: number };
export const maskColor = "#3155e6";
export const maxPixels = 4_194_304;

export function surface(width: number, height: number) {
  const canvas = document.createElement("canvas");
  canvas.width = width;
  canvas.height = height;
  return canvas;
}

export function context(canvas: HTMLCanvasElement) {
  const result = canvas.getContext("2d", { willReadFrequently: true });
  if (!result) throw new Error("画布暂时不可用，请关闭其他大图后重试。");
  return result;
}

export async function readPicture(blob: Blob) {
  if (!/^image\/(png|jpeg|webp)$/i.test(blob.type)) throw new Error("请选择 PNG、JPG 或 WebP 图片。");
  if (blob.size > 20 * 1024 * 1024) throw new Error("请选择 20 MB 以内的图片。");
  try {
    return await createImageBitmap(blob, { imageOrientation: "from-image" });
  } catch {
    throw new Error("图片无法读取，请换一张完整的图片。");
  }
}

export function fitPicture(image: ImageBitmap, expand: boolean, crop?: Frame) {
  const frame = crop ?? { left: 0, top: 0, width: image.width, height: image.height };
  const { width, height, left, top } = frame;
  if (![width, height, left, top].every(Number.isInteger) || left < 0 || top < 0 ||
      width <= 0 || height <= 0 || left + width > image.width || top + height > image.height) {
    throw new Error("原图边界无效，请重新导入图片。");
  }
  const limit = expand ? 1440 : 4096;
  const maxArea = expand ? 1_440_000 : maxPixels;
  const scale = Math.min(1, limit / width, limit / height, Math.sqrt(maxArea / (width * height)));
  const result = surface(Math.max(1, Math.floor(width * scale)), Math.max(1, Math.floor(height * scale)));
  const ctx = context(result);
  ctx.imageSmoothingQuality = "high";
  ctx.drawImage(image, left, top, width, height, 0, 0, result.width, result.height);
  return result;
}

export function encodePicture(canvas: HTMLCanvasElement, label: string) {
  return new Promise<File>((resolve, reject) => {
    canvas.toBlob(blob => {
      if (!blob) return reject(new Error("导出画布失败，请重新尝试。"));
      if (blob.size > 10 * 1024 * 1024) return reject(new Error("图片超过 10 MB，请缩小原图后再生成。"));
      resolve(new File([blob], label + ".png", { type: "image/png" }));
    }, "image/png");
  });
}

export function paintPath(ctx: CanvasRenderingContext2D, stroke: Stroke, preview = false) {
  const { brush, points, size, color } = stroke;
  ctx.save();
  ctx.globalCompositeOperation = brush === "erase" && !color ? "destination-out" : "source-over";
  ctx.strokeStyle = ctx.fillStyle = color || maskColor;
  ctx.lineWidth = size;
  ctx.lineCap = ctx.lineJoin = "round";
  ctx.beginPath();
  const start = points[0];
  if (points.length === 1) {
    ctx.arc(start.x, start.y, size / 2, 0, Math.PI * 2);
    ctx.fill();
  } else {
    ctx.moveTo(start.x, start.y);
    for (let i = 1; i < points.length; i++) ctx.lineTo(points[i].x, points[i].y);
    if (brush === "lasso" && points.length > 2) {
      ctx.closePath();
      if (preview) {
        ctx.setLineDash([8, 6]);
        ctx.lineWidth = 3;
        ctx.stroke();
        ctx.globalAlpha = .48;
      }
      ctx.fill("evenodd");
    } else {
      ctx.stroke();
    }
  }
  ctx.restore();
}

// 仅扩展和点选处相近的连通像素，边缘相邻的两行不能通过数组下标首尾相连。
export function selectColor(source: HTMLCanvasElement, ctx: CanvasRenderingContext2D, point: Point, tolerance: number) {
  const { width, height } = source;
  const pixels = context(source).getImageData(0, 0, width, height).data;
  const overlay = ctx.getImageData(0, 0, width, height);
  const visited = new Uint8Array(width * height);
  const queue = new Uint32Array(width * height);
  const first = Math.floor(point.y) * width + Math.floor(point.x);
  const start = first * 4;
  let length = 0;
  function enqueue(index: number) {
    if (visited[index]) return;
    visited[index] = 1;
    const offset = index * 4;
    for (let k = 0; k < 4; k++) {
      if (Math.abs(pixels[offset + k] - pixels[start + k]) > tolerance) return;
    }
    queue[length++] = index;
  }
  enqueue(first);
  for (let pos = 0; pos < length; pos++) {
    const index = queue[pos];
    const offset = index * 4;
    overlay.data[offset] = 49;
    overlay.data[offset + 1] = 85;
    overlay.data[offset + 2] = 230;
    overlay.data[offset + 3] = 255;
    if (index % width > 0) enqueue(index - 1);
    if (index % width < width - 1) enqueue(index + 1);
    if (index >= width) enqueue(index - width);
    if (index < width * (height - 1)) enqueue(index + width);
  }
  ctx.putImageData(overlay, 0, 0);
}

export function loadMask(image: ImageBitmap, expand: boolean, saved?: Frame) {
  const { width, height } = image;
  const ctx = context(surface(width, height));
  ctx.drawImage(image, 0, 0);
  const mask = ctx.getImageData(0, 0, width, height);
  const { data } = mask;
  let kept = 0;
  let left = width, top = height, right = 0, bottom = 0;
  for (let i = 0; i < data.length; i += 4) {
    const gray = data[i];
    if (data[i + 3] !== 255 || gray !== data[i + 1] || gray !== data[i + 2]) {
      throw new Error("历史选区不是不透明的灰阶图，请重新选择。");
    }
    if (gray < 128) {
      kept++;
      if (expand) {
        const pixel = i / 4;
        const x = pixel % width, y = Math.floor(pixel / width);
        left = Math.min(left, x);
        top = Math.min(top, y);
        right = Math.max(right, x + 1);
        bottom = Math.max(bottom, y + 1);
      }
    }
    if (!expand) {
      data[i] = 49;
      data[i + 1] = 85;
      data[i + 2] = 230;
      data[i + 3] = gray;
    }
  }
  if (!kept || kept === width * height) throw new Error("历史选区缺少编辑区或保留区，请重新选择。");
  if (!expand) return { mask };
  // 扩图的黑色保留区就是原图边界，旧记录也可直接从选区恢复。
  const crop = { left, top, width: right - left, height: bottom - top };
  if (crop.width * crop.height !== kept) throw new Error("历史扩图选区未保留完整的矩形原图。");
  if (saved && (saved.left !== left || saved.top !== top || saved.width !== crop.width || saved.height !== crop.height)) {
    throw new Error("历史扩图边界与选区不一致，请重新选择。");
  }
  return { crop };
}

export function exportMask(layer: HTMLCanvasElement, frame?: Frame) {
  const { width, height } = layer;
  const result = surface(width, height);
  const ctx = context(result);
  if (frame) {
    ctx.fillStyle = "white";
    ctx.fillRect(0, 0, width, height);
    ctx.fillStyle = "black";
    ctx.fillRect(frame.left, frame.top, frame.width, frame.height);
  } else {
    ctx.drawImage(layer, 0, 0);
    ctx.globalCompositeOperation = "source-in";
    ctx.fillStyle = "white";
    ctx.fillRect(0, 0, width, height);
    ctx.globalCompositeOperation = "destination-over";
    ctx.fillStyle = "black";
    ctx.fillRect(0, 0, width, height);
  }
  return result;
}
