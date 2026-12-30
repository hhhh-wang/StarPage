package ai

import (
	"bytes"
	"context"
	"hash/crc32"
	"image"
	"image/color"
	"image/draw"
	"strings"
)

func previewImageEdit(ctx context.Context, in ImageEditInput, src image.RGBA64Image, area []byte) ([][]byte, error) {
	w, h := src.Bounds().Dx(), src.Bounds().Dy()
	labels, err := editLabels(ctx, in.Tool, src, area)
	if err != nil {
		return nil, err
	}
	dst := editCanvas(src)
	paint := editPaintFor(in)
	results := make([][]byte, in.Count)
	for variant := range in.Count {
		for y := range h {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			for x := range w {
				i := y*w + x
				if in.Tool != "doodle" && area[i] == 0 {
					continue
				}
				var c color.RGBA64
				switch in.Tool {
				case "eraser":
					c = erasePixel(src, labels, x, y, variant)
				case "outpaint":
					c = extendPixel(src, int(labels[i])-1, x, y, variant)
				case "inpaint":
					c = paint.tint(color.RGBA64{0xffff, 0xffff, 0xffff, 0xffff}, 0, x, y, variant)
				case "doodle":
					paper := editOnPaper(src.RGBA64At(x, y))
					region := 0
					if labels != nil {
						region = int(labels[i])
					} else {
						// 深底高饱和线稿没有白纸可填，按笔迹亮度上色。
						luma := uint16((299*uint32(paper.R) + 587*uint32(paper.G) + 114*uint32(paper.B)) / 1000)
						paper.R, paper.G, paper.B = luma, luma, luma
					}
					c = paint.tint(paper, region, x, y, variant)
				}
				dst.SetRGBA64(x, y, c)
			}
		}
		results[variant], err = encodeEditImage(ctx, dst)
		if err != nil {
			return nil, err
		}
	}
	return results, nil
}

// 同位深、非预乘复制，保留选区外低透明度乃至完全透明像素的原始 RGB。
func editCanvas(src image.RGBA64Image) draw.RGBA64Image {
	var dst draw.RGBA64Image
	switch img := src.(type) {
	case *image.Gray16, *image.RGBA64, *image.NRGBA64:
		dst = image.NewNRGBA64(src.Bounds())
	case *image.Paletted:
		canvas := image.NewNRGBA(img.Rect)
		for y := range img.Rect.Dy() {
			for x := range img.Rect.Dx() {
				canvas.Set(x, y, img.At(x, y))
			}
		}
		return canvas
	default:
		dst = image.NewNRGBA(src.Bounds())
	}
	draw.Draw(dst, src.Bounds(), src, image.Point{}, draw.Src)
	return dst
}

// 四邻域广度优先传播。消除和扩图记录最近的背景像素，涂鸦按笔迹分隔的连通域配色。
// 每个像素至多入队一次，所有方案复用同一张索引图。
func editLabels(ctx context.Context, tool string, src image.RGBA64Image, area []byte) ([]int32, error) {
	if tool == "inpaint" || (tool == "doodle" && bytes.IndexByte(area, 1) < 0) {
		return nil, nil
	}
	w, h := src.Bounds().Dx(), src.Bounds().Dy()
	labels := make([]int32, len(area))
	queue := make([]int32, 0, len(area))
	for i, selected := range area {
		if i%8192 == 0 && ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if selected != 0 {
			continue
		}
		if tool == "doodle" {
			labels[i] = -1
		} else if tool == "eraser" || src.RGBA64At(i%w, i/w).A != 0 {
			labels[i] = int32(i + 1)
			queue = append(queue, int32(i))
		}
	}
	spread := func() error {
		for head := 0; head < len(queue); head++ {
			if head%8192 == 0 && ctx.Err() != nil {
				return ctx.Err()
			}
			i := int(queue[head])
			for _, j := range editNeighbors(i%w, i/w, w, h, 1) {
				if labels[j] == 0 {
					labels[j] = labels[i]
					queue = append(queue, int32(j))
				}
			}
		}
		return nil
	}
	if tool != "doodle" {
		return labels, spread()
	}
	var region int32
	for i, label := range labels {
		if label != 0 {
			continue
		}
		region++
		labels[i] = region
		queue = append(queue[:0], int32(i))
		if err := spread(); err != nil {
			return nil, err
		}
	}
	return labels, nil
}

func editNeighbors(x, y, w, h, radius int) [4]int {
	return [4]int{
		y*w + max(0, x-radius), y*w + min(w-1, x+radius),
		max(0, y-radius)*w + x, min(h-1, y+radius)*w + x,
	}
}

func erasePixel(src image.RGBA64Image, labels []int32, x, y, variant int) color.RGBA64 {
	w, h := src.Bounds().Dx(), src.Bounds().Dy()
	var r, g, b, a uint32
	for _, i := range editNeighbors(x, y, w, h, variant+1) {
		anchor := int(labels[i]) - 1
		c := src.RGBA64At(anchor%w, anchor/w)
		r += uint32(c.R)
		g += uint32(c.G)
		b += uint32(c.B)
		a += uint32(c.A)
	}
	return color.RGBA64{uint16(r / 4), uint16(g / 4), uint16(b / 4), uint16(a / 4)}
}

func extendPixel(src image.RGBA64Image, anchor, x, y, variant int) color.RGBA64 {
	w := src.Bounds().Dx()
	ax, ay := anchor%w, anchor/w
	if variant > 0 {
		// 沿边缘向内取镜像纹理，落在透明空洞或画布外时沿用最近的可见边缘。
		c := src.RGBA64At(ax+(ax-x)/variant, ay+(ay-y)/variant)
		if c.A != 0 {
			return c
		}
	}
	return src.RGBA64At(ax, ay)
}

var editColors = [...]struct {
	name, english string
	rgb           color.RGBA
}{
	{"蓝", "blue", color.RGBA{52, 137, 220, 255}},
	{"黄", "yellow", color.RGBA{255, 202, 55, 255}},
	{"绿", "green", color.RGBA{48, 172, 123, 255}},
	{"红", "red", color.RGBA{230, 58, 64, 255}},
	{"紫", "purple", color.RGBA{148, 91, 203, 255}},
	{"橙", "orange", color.RGBA{245, 132, 42, 255}},
	{"粉", "pink", color.RGBA{246, 135, 180, 255}},
	{"青", "cyan", color.RGBA{30, 183, 190, 255}},
}

type editPaint struct {
	style string
	seed  int
	hint  int
}

func editPaintFor(in ImageEditInput) editPaint {
	seed := crc32.ChecksumIEEE([]byte(in.Style + "\n" + in.Prompt))
	paint := editPaint{style: in.Style, seed: int(seed & 0xffff), hint: -1}
	prompt := strings.ToLower(in.Prompt)
	first := len(prompt)
	for i, pigment := range editColors {
		for _, name := range [...]string{pigment.name, pigment.english} {
			if at := strings.Index(prompt, name); at >= 0 && at < first {
				paint.hint, first = i, at
			}
		}
	}
	return paint
}

func (p editPaint) tint(paper color.RGBA64, region, x, y, variant int) color.RGBA64 {
	index := (p.seed + max(0, region-1) + variant) % len(editColors)
	if p.hint >= 0 {
		index = (p.hint + max(0, region-1)) % len(editColors)
	}
	pigment := editColors[index].rgb
	phase := (x + y + p.seed + variant*17) % 96
	texture := min(phase, 96-phase) / 5
	switch p.style {
	case "蜡笔童话":
		texture = (x*37 + y*71 + x*y + p.seed) % 10
	case "东方剪纸":
		texture = (x/32 + y/48 + variant) % 3 * 4
	case "数字拼贴":
		texture = ((x+2*y)/40 + x/56 + p.seed) % 2 * 9
	case "电影感插画":
		texture = (2*x + y + p.seed) % 256 / 26
	}
	// 只替换纸面的白色成分，黑线与彩笔的饱和部分保留。
	strength := uint32(min(paper.R, paper.G, paper.B)) * uint32(55+variant*10+texture) / 100
	paper.R -= uint16(strength * uint32(255-pigment.R) / 255)
	paper.G -= uint16(strength * uint32(255-pigment.G) / 255)
	paper.B -= uint16(strength * uint32(255-pigment.B) / 255)
	return paper
}
