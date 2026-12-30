import { computed, ref, shallowRef, type Ref } from "vue";
import { context, maskColor, paintPath, selectColor, surface, type Brush, type Point, type Stroke } from "./image-canvas";

type Patch = { x: number; y: number; pixels: ImageData };
const undoLimit = 48 * 1024 * 1024;

export function useDrawing(
  paper: Ref<HTMLCanvasElement | undefined>,
  ink: Ref<HTMLCanvasElement | undefined>,
  doodle: boolean,
  disabled: Ref<boolean>,
) {
  const brush = ref<Brush>("brush");
  const color = ref("#18315b");
  const size = ref(doodle ? 12 : 48);
  const tolerance = ref(24);
  const revision = ref(0);
  const hasInk = ref(false);
  const coversAll = ref(false);
  const pointer = shallowRef<Point>();
  const strokeActive = ref(false);
  const undoSteps = ref(0);
  const redoSteps = ref(0);
  const canEdit = computed(() => !disabled.value && !strokeActive.value);
  const canUndo = computed(() => canEdit.value && undoSteps.value > 0);
  const canRedo = computed(() => canEdit.value && redoSteps.value > 0);
  const canClear = computed(() => canEdit.value && hasInk.value);
  const history: Patch[] = [];
  let active: { id: number; stroke: Stroke; before: HTMLCanvasElement } | undefined;

  const cursorStyle = computed(() => {
    const point = pointer.value;
    const canvas = ink.value;
    if (!point || !canvas || disabled.value) return undefined;
    const diameter = ["pick", "lasso"].includes(brush.value) ? 12 : size.value;
    return {
      left: 100 * point.x / canvas.width + "%",
      top: 100 * point.y / canvas.height + "%",
      width: 100 * diameter / canvas.width + "%",
    };
  });

  function changed() {
    const canvas = ink.value!;
    const pixels = context(canvas).getImageData(0, 0, canvas.width, canvas.height).data;
    let selected = false;
    let free = false;
    for (let i = 3; i < pixels.length && !(selected && free); i += 4) {
      if (pixels[i] >= 128) selected = true;
      else free = true;
    }
    hasInk.value = selected;
    coversAll.value = !free;
    revision.value++;
  }

  function reset(selected: boolean) {
    active = undefined;
    strokeActive.value = false;
    pointer.value = undefined;
    history.length = 0;
    undoSteps.value = redoSteps.value = 0;
    hasInk.value = selected;
    coversAll.value = false;
    revision.value++;
  }

  function remember(patch: Patch) {
    history.splice(undoSteps.value);
    history.push(patch);
    let memory = 0;
    for (let i = history.length - 1; i >= 0; i--) {
      memory += history[i].pixels.data.byteLength;
      if (memory > undoLimit || history.length - i > 80) {
        history.splice(0, i + 1);
        break;
      }
    }
    undoSteps.value = history.length;
    redoSteps.value = 0;
    changed();
  }

  // 每个步骤只交换笔迹所在矩形的像素，避免为小笔迹常驻保存整幅高清图。
  function travel(direction: -1 | 1) {
    if (!(direction < 0 ? canUndo.value : canRedo.value)) return;
    const patch = history[direction < 0 ? undoSteps.value - 1 : undoSteps.value];
    const ctx = context(ink.value!);
    const current = ctx.getImageData(patch.x, patch.y, patch.pixels.width, patch.pixels.height);
    ctx.putImageData(patch.pixels, patch.x, patch.y);
    patch.pixels = current;
    undoSteps.value += direction;
    redoSteps.value -= direction;
    changed();
  }

  function clear() {
    if (!canClear.value) return;
    const canvas = ink.value!;
    const ctx = context(canvas);
    const pixels = ctx.getImageData(0, 0, canvas.width, canvas.height);
    ctx.clearRect(0, 0, canvas.width, canvas.height);
    remember({ x: 0, y: 0, pixels });
  }

  function clampPoint(x: number, y: number) {
    const canvas = ink.value!;
    return { x: Math.max(0, Math.min(canvas.width - .5, x)), y: Math.max(0, Math.min(canvas.height - .5, y)) };
  }

  function position(e: PointerEvent) {
    const canvas = ink.value!;
    const rect = canvas.getBoundingClientRect();
    return clampPoint((e.clientX - rect.left) * canvas.width / rect.width, (e.clientY - rect.top) * canvas.height / rect.height);
  }

  function start(id: number, point: Point) {
    if (active || disabled.value) return;
    const canvas = ink.value!;
    const before = surface(canvas.width, canvas.height);
    context(before).drawImage(canvas, 0, 0);
    const erase = brush.value === "erase";
    const fill = erase ? "" : doodle ? color.value : maskColor;
    const stroke: Stroke = { brush: brush.value, size: size.value, color: fill, points: [point] };
    active = { id, before, stroke };
    strokeActive.value = true;
    const ctx = context(canvas);
    if (brush.value === "pick") selectColor(paper.value!, ctx, point, tolerance.value);
    else if (brush.value !== "lasso") paintPath(ctx, stroke);
  }

  function restore(before: HTMLCanvasElement) {
    const ctx = context(ink.value!);
    ctx.clearRect(0, 0, before.width, before.height);
    ctx.drawImage(before, 0, 0);
    return ctx;
  }

  function extend(point: Point) {
    if (!active || active.stroke.brush === "pick") return;
    const { stroke, before } = active;
    const last = stroke.points[stroke.points.length - 1];
    if (Math.hypot(last.x - point.x, last.y - point.y) < .5) return;
    stroke.points.push(point);
    if (stroke.brush === "lasso") paintPath(restore(before), stroke, true);
    else paintPath(context(ink.value!), { ...stroke, points: [last, point] });
  }

  function finish(id: number, cancel = false) {
    if (!active || active.id !== id) return;
    const { stroke, before } = active;
    active = undefined;
    strokeActive.value = false;
    if (cancel) {
      restore(before);
      return;
    }
    if (stroke.brush === "lasso") paintPath(restore(before), stroke);
    let left = 0, top = 0, right = before.width, bottom = before.height;
    if (stroke.brush !== "pick") {
      left = before.width;
      top = before.height;
      right = bottom = 0;
      const margin = stroke.size / 2 + 2;
      for (const point of stroke.points) {
        left = Math.min(left, point.x - margin);
        top = Math.min(top, point.y - margin);
        right = Math.max(right, point.x + margin);
        bottom = Math.max(bottom, point.y + margin);
      }
    }
    const x = Math.max(0, Math.floor(left));
    const y = Math.max(0, Math.floor(top));
    const width = Math.min(Math.ceil(right), before.width) - x;
    const height = Math.min(Math.ceil(bottom), before.height) - y;
    remember({ x, y, pixels: context(before).getImageData(x, y, width, height) });
  }

  function down(e: PointerEvent) {
    if (!e.isPrimary || e.button !== 0 || active || disabled.value) return;
    e.preventDefault();
    ink.value!.focus({ preventScroll: true });
    ink.value!.setPointerCapture(e.pointerId);
    pointer.value = position(e);
    start(e.pointerId, pointer.value);
  }

  function move(e: PointerEvent) {
    if (!e.isPrimary || disabled.value) return;
    pointer.value = position(e);
    if (active?.id === e.pointerId) extend(pointer.value);
  }

  function up(e: PointerEvent) {
    if (active?.id !== e.pointerId) return;
    if (e.type === "pointerup") extend(position(e));
    finish(e.pointerId, e.type !== "pointerup");
    if (ink.value?.hasPointerCapture(e.pointerId)) ink.value.releasePointerCapture(e.pointerId);
    if (e.pointerType !== "mouse") pointer.value = undefined;
  }

  function keydown(e: KeyboardEvent) {
    if (disabled.value || e.isComposing) return;
    const key = e.key.toLowerCase();
    if ((e.metaKey || e.ctrlKey) && (key === "z" || key === "y")) {
      e.preventDefault();
      travel(key === "y" || e.shiftKey ? 1 : -1);
      return;
    }
    if (key === "escape" && active) {
      finish(active.id, true);
      return;
    }
    const step = e.shiftKey ? 1 : Math.max(2, Math.round(size.value / 3));
    const directions: Record<string, [number, number]> = {
      arrowleft: [-step, 0], arrowright: [step, 0], arrowup: [0, -step], arrowdown: [0, step],
    };
    if (!(key in directions) && key !== " " && key !== "enter") return;
    e.preventDefault();
    const point = pointer.value ?? { x: ink.value!.width / 2, y: ink.value!.height / 2 };
    const [dx, dy] = directions[key] ?? [0, 0];
    pointer.value = clampPoint(point.x + dx, point.y + dy);
    if (dx || dy) {
      if (active?.id === -1) extend(pointer.value);
    } else if (!e.repeat) {
      if (active?.id === -1) finish(-1);
      else {
        start(-1, pointer.value);
        if (brush.value === "pick" || key === "enter") finish(-1);
      }
    }
  }

  function blur() {
    finish(-1);
    pointer.value = undefined;
  }

  return { brush, color, size, tolerance, revision, hasInk, coversAll, cursorStyle, strokeActive,
    canUndo, canRedo, canClear, reset, travel, clear, down, move, up, keydown, blur };
}
