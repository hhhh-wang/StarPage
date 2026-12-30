package ai

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	_ "image/jpeg"
	"image/png"

	"golang.org/x/image/riff"
	"golang.org/x/image/vp8"
	"golang.org/x/image/vp8l"
	_ "golang.org/x/image/webp"
)

func UsesImageCanvas(tool string) bool {
	switch tool {
	case "doodle", "eraser", "inpaint", "outpaint":
		return true
	}
	return false
}

type ImageEditInput struct {
	Tool, Style, Prompt string
	Reference, Mask     []byte
	Count               int
}

// PrepareImageEdit 在调用网关前也完整解码原图和选区，避免仅凭文件头接受损坏的素材。
func PrepareImageEdit(ctx context.Context, in ImageEditInput, local bool) ([][]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	switch {
	case !UsesImageCanvas(in.Tool):
		return nil, errors.New("不支持此图像编辑工具")
	case in.Tool == "doodle" && len(in.Mask) != 0:
		return nil, errors.New("涂鸦只需要线稿，请移除区域图")
	case in.Tool != "doodle" && len(in.Mask) == 0:
		return nil, errors.New("请先选择要编辑的区域")
	}
	if in.Count != 1 && in.Count != 2 && in.Count != 4 {
		return nil, errors.New("生成数量请选择 1、2 或 4 张")
	}

	src, err := decodeEditImage(ctx, in.Reference, image.Point{})
	if err != nil {
		return nil, err
	}
	var mask image.RGBA64Image
	if len(in.Mask) != 0 {
		mask, err = decodeEditImage(ctx, in.Mask, src.Bounds().Size())
		if err != nil {
			return nil, err
		}
	}
	area, err := editArea(ctx, in.Tool, src, mask)
	if err != nil || !local {
		return nil, err
	}
	return previewImageEdit(ctx, in, src, area)
}

type editStream struct {
	ctx context.Context
	buf *bytes.Buffer
}

func (s editStream) Read(p []byte) (int, error) {
	if err := s.ctx.Err(); err != nil {
		return 0, err
	}
	return s.buf.Read(p)
}

func (s editStream) Write(p []byte) (int, error) {
	if err := s.ctx.Err(); err != nil {
		return 0, err
	}
	return s.buf.Write(p)
}

func decodeEditImage(ctx context.Context, data []byte, maskSize image.Point) (image.RGBA64Image, error) {
	// 最大 16 位 RGBA 画布占 32 MiB，另留编码和元数据空间。
	if len(data) > 40<<20 {
		return nil, errors.New("图像文件过大，请压缩至 40 MB 以内")
	}
	cfg, format, err := image.DecodeConfig(editStream{ctx, bytes.NewBuffer(data)})
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if maskSize != (image.Point{}) {
		if err != nil || format != "png" {
			return nil, errors.New("区域图必须是有效的灰阶 PNG")
		}
		if cfg.Width != maskSize.X || cfg.Height != maskSize.Y {
			return nil, errors.New("区域图的宽高必须与原图一致")
		}
	} else if err != nil || (format != "png" && format != "jpeg" && format != "webp") {
		return nil, errors.New("请上传有效的 PNG、JPEG 或 WebP 原图")
	}
	if cfg.Width < 1 || cfg.Height < 1 || cfg.Width > 4096 || cfg.Height > 4096 || cfg.Width*cfg.Height > 4194304 {
		return nil, errors.New("图片单边不能超过 4096 像素，总像素不能超过 4194304")
	}
	if format == "webp" && !editWebPFrame(ctx, data, cfg) {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		return nil, errors.New("WebP 画布与图像帧不匹配，请重新导出静态图片")
	}
	decoded, actual, err := image.Decode(editStream{ctx, bytes.NewBuffer(data)})
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	img, ok := decoded.(image.RGBA64Image)
	if err != nil || !ok || actual != format || img.Bounds() != image.Rect(0, 0, cfg.Width, cfg.Height) {
		return nil, errors.New("图像数据损坏或尺寸不符，请重新上传")
	}
	return img, nil
}

// 扩展 WebP 的 DecodeConfig 只读 VP8X 画布，分配像素前还要核对内部帧尺寸。
func editWebPFrame(ctx context.Context, data []byte, cfg image.Config) bool {
	if len(data) < 20 || binary.LittleEndian.Uint32(data[4:]) != uint32(len(data)-8) {
		return false
	}
	tag := string(data[12:16])
	if tag == "VP8 " || tag == "VP8L" {
		return true
	}
	if tag != "VP8X" || len(data) < 30 || data[20]&2 != 0 {
		return false
	}
	_, chunks, err := riff.NewReader(editStream{ctx, bytes.NewBuffer(data)})
	if err != nil {
		return false
	}
	for {
		id, length, body, err := chunks.Next()
		if err != nil {
			return false
		}
		switch string(id[:]) {
		case "VP8 ":
			decoder := vp8.NewDecoder()
			decoder.Init(body, int(length))
			frame, err := decoder.DecodeFrameHeader()
			return err == nil && frame.Width == cfg.Width && frame.Height == cfg.Height
		case "VP8L":
			frame, err := vp8l.DecodeConfig(body)
			return err == nil && frame.Width == cfg.Width && frame.Height == cfg.Height
		}
	}
}

func editArea(ctx context.Context, tool string, src, mask image.RGBA64Image) ([]byte, error) {
	w, h := src.Bounds().Dx(), src.Bounds().Dy()
	area := make([]byte, w*h)
	var visible, varied bool
	var kept image.Rectangle
	first := editOnPaper(src.RGBA64At(0, 0))
	selected := 0
	for y := range h {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		for x := range w {
			pixel := src.RGBA64At(x, y)
			visible = visible || pixel.A != 0
			if tool == "doodle" {
				paper := editOnPaper(pixel)
				varied = varied || paper != first
				if min(paper.R, paper.G, paper.B) >= 0xa000 {
					area[y*w+x] = 1
				}
				continue
			}
			m := mask.RGBA64At(x, y)
			if m.A != 0xffff || m.R != m.G || m.G != m.B {
				return nil, errors.New("请使用不透明的黑底白选区灰阶 PNG")
			}
			if m.R < 0x8000 {
				if tool == "outpaint" {
					kept = kept.Union(image.Rect(x, y, x+1, y+1))
				}
				continue
			}
			if tool == "outpaint" && pixel.A != 0 {
				return nil, errors.New("扩图选区只能覆盖原图外的透明区域")
			}
			area[y*w+x] = 1
			selected++
		}
	}
	switch {
	case tool == "doodle" && !varied:
		return nil, errors.New("线稿为空，请先绘制线条或导入线稿")
	case !visible:
		return nil, errors.New("原图完全透明，请选择有可见内容的图片")
	case tool != "doodle" && (selected == 0 || selected == len(area)):
		return nil, errors.New("区域图需同时包含白色编辑区和黑色保留区")
	case tool == "outpaint" && kept.Dx()*kept.Dy() != len(area)-selected:
		return nil, errors.New("扩图需保留完整的矩形原图，只选择向外扩展的区域")
	}
	return area, ctx.Err()
}

func editOnPaper(pixel color.RGBA64) color.RGBA64 {
	white := 0xffff - pixel.A
	return color.RGBA64{pixel.R + white, pixel.G + white, pixel.B + white, 0xffff}
}

func encodeEditImage(ctx context.Context, img image.Image) ([]byte, error) {
	var buf bytes.Buffer
	encoder := png.Encoder{CompressionLevel: png.BestSpeed}
	err := encoder.Encode(editStream{ctx, &buf}, img)
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if err != nil {
		return nil, errors.New("预览图片编码失败，请重试")
	}
	return buf.Bytes(), nil
}
