package app

import (
	"archive/zip"
	"bytes"
	"compress/zlib"
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/hhhh-wang/starpage/internal/content"
	"github.com/hhhh-wang/starpage/internal/editor"
	"github.com/hhhh-wang/starpage/internal/media"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/hhhh-wang/starpage/internal/platform/idgen"
	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/font/sfnt"
	"golang.org/x/image/math/fixed"
)

var (
	exportFontOnce sync.Once
	exportFont     *sfnt.Font
)

func (s *Service) processExportLocked(ownerID, workID string, parameters map[string]any) (map[string]any, error) {
	work := s.works[workID]
	document := s.documents[workID]
	if work == nil || document == nil {
		return nil, fmt.Errorf("作品或编辑器文档不存在")
	}
	format := strings.ToLower(stringParameter(parameters, "format", "pdf"))
	if err := s.validateExportEntitlementLocked(ownerID, parameters); err != nil {
		return nil, err
	}
	_, plan := s.activeSubscriptionLocked(ownerID)
	planLevel := 0
	if plan != nil {
		planLevel = plan.Level
	}
	watermark := boolParameter(parameters, "watermark", false) || planLevel < 2
	watermarkText := "星页 · AI 绘本"
	if planLevel >= 2 {
		if user := s.users[ownerID]; user != nil && strings.TrimSpace(user.ExportWatermark) != "" {
			watermarkText = user.ExportWatermark
		}
	}
	brand := s.exportBrandLocked(ownerID)
	pages, err := s.rasterizePagesLocked(work.Title, document, watermark, watermarkText, brand)
	if err != nil {
		return nil, err
	}
	var body []byte
	var filename string
	var mimeType string
	switch format {
	case "pdf":
		body, err = s.renderPDFBody(context.Background(), pages)
		if err != nil {
			return nil, err
		}
		filename = safeFilename(work.Title) + ".pdf"
		mimeType = "application/pdf"
	case "saddle":
		body, err = buildPDF(pages)
		if err != nil {
			return nil, err
		}
		filename = safeFilename(work.Title) + "-骑马钉.pdf"
		mimeType = "application/pdf"
	case "png":
		body, err = buildPNGArchive(work.Title, pages)
		if err != nil {
			return nil, err
		}
		filename = safeFilename(work.Title) + "-PNG.zip"
		mimeType = "application/zip"
	case "capcut":
		body, err = buildCapCutDraft(work, document)
		if err != nil {
			return nil, err
		}
		filename = safeFilename(work.Title) + "-剪映草稿.zip"
		mimeType = "application/zip"
	case "ppt":
		body, err = buildPPTX(work.Title, pages)
		if err != nil {
			return nil, err
		}
		filename = safeFilename(work.Title) + ".pptx"
		mimeType = "application/vnd.openxmlformats-officedocument.presentationml.presentation"
	default:
		return nil, fmt.Errorf("暂不支持导出格式：%s", format)
	}
	now := time.Now().UTC()
	artifactID := idgen.New("art")
	expiresAt := now.Add(7 * 24 * time.Hour)
	artifact := &artifactRecord{
		Artifact: media.Artifact{
			ID:        artifactID,
			OwnerID:   ownerID,
			Name:      filename,
			MimeType:  mimeType,
			Size:      int64(len(body)),
			URL:       s.absoluteURL("/api/v1/artifacts/" + artifactID + "/download"),
			Status:    "ready",
			ExpiresAt: expiresAt,
			CreatedAt: now,
		},
		Body: body,
	}
	s.artifacts[artifactID] = artifact
	meta := artifact.Artifact
	output := map[string]any{
		"artifact":  meta,
		"format":    format,
		"pageCount": len(pages),
	}
	return output, nil
}

func (s *Service) validateExportEntitlementLocked(ownerID string, parameters map[string]any) error {
	format := strings.ToLower(stringParameter(parameters, "format", "pdf"))
	resolution := strings.ToLower(stringParameter(parameters, "resolution", "1080p"))
	_, plan := s.activeSubscriptionLocked(ownerID)
	level := 0
	if plan != nil {
		level = plan.Level
	}
	switch format {
	case "pdf", "png":
	case "ppt", "saddle":
		if level < 2 {
			return fmt.Errorf("PPT 与骑马钉导出需要畅享版或更高会员权益")
		}
	case "capcut":
		if level < 3 {
			return fmt.Errorf("剪映草稿导出需要全能版会员权益")
		}
	default:
		return fmt.Errorf("暂不支持导出格式：%s", format)
	}
	if resolution == "4k" && level < 3 {
		return fmt.Errorf("4K 导出需要全能版会员权益")
	}
	return nil
}

type renderedPage struct {
	Image     image.Image
	Width     int
	Height    int
	Title     string
	Narration string
}

type exportBrand struct {
	Name  string
	Color color.RGBA
}

// exportBrandLocked resolves the author's institution at export time. It is
// intentionally not copied into the publication snapshot: moving a work between
// institutions must not require republishing, and a public reader never needs
// the internal organization identifier.
func (s *Service) exportBrandLocked(ownerID string) exportBrand {
	user := s.users[ownerID]
	if user == nil || strings.TrimSpace(user.OrganizationID) == "" {
		return exportBrand{}
	}
	organization := s.organizations[user.OrganizationID]
	if organization == nil || organization.Status != "active" {
		return exportBrand{}
	}
	return exportBrand{
		Name:  truncateRunes(strings.TrimSpace(organization.Name), 40),
		Color: parseHexColor(organization.BrandColor, color.RGBA{R: 112, G: 72, B: 246, A: 255}),
	}
}

func (s *Service) rasterizePagesLocked(title string, document *editor.Document, forceWatermark bool, watermarkText string, brand exportBrand) ([]renderedPage, error) {
	if len(document.Pages) == 0 {
		return nil, fmt.Errorf("没有可导出的页面")
	}
	pages := make([]renderedPage, 0, len(document.Pages))
	for index, page := range document.Pages {
		rendered, err := renderPage(title, document.Meta.Author, index, page, forceWatermark, watermarkText, brand)
		if err != nil {
			return nil, err
		}
		pages = append(pages, rendered)
	}
	return pages, nil
}

func renderPage(title, author string, index int, page editor.Page, forceWatermark bool, watermarkText string, brand exportBrand) (renderedPage, error) {
	width, height := exportDimensions(page.Ratio)
	canvas := image.NewRGBA(image.Rect(0, 0, width, height))
	background := parseHexColor(page.BackgroundColor, color.RGBA{R: 255, G: 248, B: 238, A: 255})
	ink := color.RGBA{R: 40, G: 32, B: 55, A: 255}
	accent := color.RGBA{R: 112, G: 72, B: 246, A: 255}

	drawGradient(canvas, background, blendColor(background, color.RGBA{R: 255, G: 211, B: 160, A: 255}, 0.34))
	drawDecorations(canvas, index, accent)
	faceCache := map[float64]font.Face{}
	textFace := func(size float64) font.Face {
		if face, ok := faceCache[size]; ok {
			return face
		}
		face := newExportFace(size)
		faceCache[size] = face
		return face
	}

	margin := float64(width) * 0.08
	titleFace := textFace(math.Max(28, float64(width)/17))
	if titleFace != nil {
		drawWrappedText(canvas, titleFace, title, int(margin), int(margin*0.9), int(float64(width)-margin*2), 1.24, ink, 3)
	}

	bodyText := strings.TrimSpace(page.Narration)
	if bodyText == "" {
		for _, object := range page.Objects {
			if object.Type != "text" || !object.Visible {
				continue
			}
			text, _ := object.Props["text"].(string)
			if strings.TrimSpace(text) != "" {
				bodyText = text
				break
			}
		}
	}
	if bodyText == "" && page.Kind != "cover" {
		bodyText = pageText([]editor.Page{page})
	}
	bodyFace := textFace(math.Max(18, float64(width)/36))
	if bodyFace != nil && bodyText != "" {
		panelHeight := int(float64(height) * 0.26)
		panelTop := height - panelHeight - int(margin*0.6)
		panel := image.Rect(int(margin*0.55), panelTop, width-int(margin*0.55), height-int(margin*0.45))
		drawRoundedRect(canvas, panel, 28, color.RGBA{R: 255, G: 250, B: 243, A: 232})
		drawWrappedText(canvas, bodyFace, bodyText, int(margin), panelTop+int(margin*0.6), width-int(margin*2), 1.55, ink, 5)
	} else if bodyText != "" {
		drawPlaceholderPanel(canvas, bodyText, margin, height)
	}

	smallFace := textFace(14)
	if smallFace != nil {
		footer := fmt.Sprintf("%s · 第 %d 页", author, index+1)
		if brand.Name != "" {
			footer += " · " + brand.Name
		}
		drawText(canvas, smallFace, footer, int(margin), height-int(margin*0.3), color.RGBA{R: 84, G: 74, B: 98, A: 255})
	}
	if brand.Name != "" {
		brandFace := textFace(12)
		if brandFace != nil {
			badgeText := "机构作品 · " + brand.Name
			badgeWidth := font.MeasureString(brandFace, badgeText).Ceil()
			badgeRect := image.Rect(width-int(margin)-badgeWidth-24, int(margin*0.72), width-int(margin), int(margin*0.72)+28)
			badgeColor := brand.Color
			badgeColor.A = 42
			drawRoundedRect(canvas, badgeRect, 14, badgeColor)
			drawText(canvas, brandFace, badgeText, badgeRect.Min.X+12, badgeRect.Min.Y+19, color.RGBA{R: 58, G: 45, B: 78, A: 255})
		}
	}
	if forceWatermark {
		if strings.TrimSpace(watermarkText) == "" {
			watermarkText = "星页 · AI 绘本"
		}
		wmFace := textFace(math.Max(22, float64(width)/28))
		if wmFace != nil {
			for _, y := range []int{height / 3, height * 2 / 3} {
				drawTransformedWatermark(canvas, wmFace, watermarkText, width/12, y)
			}
		}
	}
	return renderedPage{Image: canvas, Width: width, Height: height, Title: title, Narration: bodyText}, nil
}

func exportDimensions(ratio string) (int, int) {
	switch normalizeRatio(ratio) {
	case "1:1":
		return 1080, 1080
	case "16:9":
		return 1400, 788
	case "9:16":
		return 788, 1400
	case "3:4":
		return 960, 1280
	default:
		return 1280, 960
	}
}

func drawGradient(canvas *image.RGBA, top, bottom color.RGBA) {
	bounds := canvas.Bounds()
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		t := float64(y-bounds.Min.Y) / float64(bounds.Dy())
		lineColor := blendColor(top, bottom, t)
		draw.Draw(canvas, image.Rect(bounds.Min.X, y, bounds.Max.X, y+1), &image.Uniform{C: lineColor}, image.Point{}, draw.Src)
	}
}

func drawDecorations(canvas *image.RGBA, index int, accent color.RGBA) {
	width := canvas.Bounds().Dx()
	height := canvas.Bounds().Dy()
	drawCircle(canvas, width*82/100, height*20/100, width/7, color.RGBA{R: accent.R, G: accent.G, B: accent.B, A: 38})
	drawCircle(canvas, width*18/100, height*28/100, width/16, color.RGBA{R: 255, G: 255, B: 255, A: 84})
	drawWave(canvas, height*72/100, width, index, color.RGBA{R: 255, G: 255, B: 255, A: 20})
	for i := 0; i < 8; i++ {
		x := (i*137 + index*53) % width
		y := (i*83 + index*97) % (height / 2)
		drawCircle(canvas, x, y, 2+(i%3), color.RGBA{R: 255, G: 255, B: 255, A: 110})
	}
}

func drawCircle(canvas *image.RGBA, cx, cy, radius int, fill color.RGBA) {
	for y := cy - radius; y <= cy+radius; y++ {
		for x := cx - radius; x <= cx+radius; x++ {
			if x < 0 || y < 0 || x >= canvas.Bounds().Dx() || y >= canvas.Bounds().Dy() {
				continue
			}
			if (x-cx)*(x-cx)+(y-cy)*(y-cy) <= radius*radius {
				canvas.SetRGBA(x, y, blendRGBA(canvas.RGBAAt(x, y), fill))
			}
		}
	}
}

func drawWave(canvas *image.RGBA, baseline, width, seed int, fill color.RGBA) {
	for x := 0; x < width; x++ {
		y := baseline + int(math.Sin(float64(x+seed*17)/90)*20)
		for offset := 0; offset < 90; offset++ {
			if y+offset < canvas.Bounds().Dy() {
				canvas.SetRGBA(x, y+offset, blendRGBA(canvas.RGBAAt(x, y+offset), fill))
			}
		}
	}
}

func drawRoundedRect(canvas *image.RGBA, rect image.Rectangle, radius int, fill color.RGBA) {
	for y := rect.Min.Y; y < rect.Max.Y; y++ {
		for x := rect.Min.X; x < rect.Max.X; x++ {
			if x < 0 || y < 0 || x >= canvas.Bounds().Dx() || y >= canvas.Bounds().Dy() {
				continue
			}
			insideX := x >= rect.Min.X+radius || x < rect.Max.X-radius || radius == 0
			insideY := y >= rect.Min.Y+radius || y < rect.Max.Y-radius || radius == 0
			if !insideX && !insideY {
				cornerX := rect.Min.X + radius
				if x >= rect.Max.X-radius {
					cornerX = rect.Max.X - radius
				}
				cornerY := rect.Min.Y + radius
				if y >= rect.Max.Y-radius {
					cornerY = rect.Max.Y - radius
				}
				if (x-cornerX)*(x-cornerX)+(y-cornerY)*(y-cornerY) > radius*radius {
					continue
				}
			}
			canvas.SetRGBA(x, y, blendRGBA(canvas.RGBAAt(x, y), fill))
		}
	}
}

func drawPlaceholderPanel(canvas *image.RGBA, text string, margin float64, height int) {
	panel := image.Rect(int(margin*0.55), height-int(margin*4), canvas.Bounds().Dx()-int(margin*0.55), height-int(margin*0.8))
	drawRoundedRect(canvas, panel, 24, color.RGBA{R: 255, G: 250, B: 243, A: 224})
	if face := newExportFace(22); face != nil {
		drawWrappedText(canvas, face, text, panel.Min.X+int(margin*0.4), panel.Min.Y+int(margin*0.5), panel.Dx()-int(margin*0.8), 1.5, color.RGBA{R: 40, G: 32, B: 55, A: 255}, 4)
	}
}

func drawText(canvas *image.RGBA, face font.Face, text string, x, y int, clr color.RGBA) {
	drawer := &font.Drawer{
		Dst:  canvas,
		Src:  image.NewUniform(clr),
		Face: face,
		Dot:  fixed.P(x, y),
	}
	drawer.DrawString(text)
}

func drawWrappedText(canvas *image.RGBA, face font.Face, text string, x, y, maxWidth int, lineHeight float64, clr color.RGBA, maxLines int) {
	lines := wrapText(face, text, maxWidth)
	if maxLines > 0 && len(lines) > maxLines {
		lines = lines[:maxLines]
		if len(lines[maxLines-1]) > 0 {
			lines[maxLines-1] = strings.TrimSuffix(lines[maxLines-1], "…") + "…"
		}
	}
	lineHeightPx := float64(face.Metrics().Height.Ceil()) * lineHeight
	for index, line := range lines {
		drawText(canvas, face, line, x, y+int(float64(index)*lineHeightPx), clr)
	}
}

func wrapText(face font.Face, text string, maxWidth int) []string {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	paragraphs := strings.Split(text, "\n")
	lines := make([]string, 0)
	for _, paragraph := range paragraphs {
		if strings.TrimSpace(paragraph) == "" {
			lines = append(lines, "")
			continue
		}
		var current strings.Builder
		for _, r := range paragraph {
			candidate := current.String() + string(r)
			if font.MeasureString(face, candidate).Ceil() > maxWidth && current.Len() > 0 {
				lines = append(lines, current.String())
				current.Reset()
			}
			current.WriteRune(r)
		}
		if current.Len() > 0 {
			lines = append(lines, current.String())
		}
	}
	return lines
}

func drawTransformedWatermark(canvas *image.RGBA, face font.Face, text string, x, y int) {
	layer := image.NewRGBA(canvas.Bounds())
	drawText(layer, face, text, x, y, color.RGBA{R: 70, G: 55, B: 100, A: 26})
	draw.Draw(canvas, canvas.Bounds(), layer, image.Point{}, draw.Over)
}

func newExportFace(size float64) font.Face {
	loadExportFont()
	if exportFont == nil {
		return nil
	}
	face, err := opentype.NewFace(exportFont, &opentype.FaceOptions{
		Size:    size,
		DPI:     72,
		Hinting: font.HintingFull,
	})
	if err != nil {
		return nil
	}
	return face
}

func loadExportFont() {
	exportFontOnce.Do(func() {
		candidates := []string{}
		if value := os.Getenv("EXPORT_FONT_PATH"); value != "" {
			candidates = append(candidates, value)
		}
		if runtime.GOOS == "windows" {
			candidates = append(candidates,
				`C:\Windows\Fonts\Deng.ttf`,
				`C:\Windows\Fonts\simhei.ttf`,
				`C:\Windows\Fonts\msyh.ttc`,
			)
		}
		candidates = append(candidates,
			"/usr/share/fonts/opentype/noto/NotoSansCJK-Regular.ttc",
			"/usr/share/fonts/truetype/noto/NotoSansCJK-Regular.ttc",
			"/usr/share/fonts/truetype/dejavu/DejaVuSans.ttf",
			"/System/Library/Fonts/PingFang.ttc",
		)
		for _, candidate := range candidates {
			body, err := os.ReadFile(filepath.Clean(candidate))
			if err != nil {
				continue
			}
			var parsed *sfnt.Font
			if strings.HasSuffix(strings.ToLower(candidate), ".ttc") {
				collection, err := sfnt.ParseCollection(body)
				if err == nil && collection.NumFonts() > 0 {
					parsed, _ = collection.Font(0)
				}
			} else {
				parsed, _ = sfnt.Parse(body)
			}
			if parsed != nil {
				exportFont = parsed
				return
			}
		}
	})
}

func buildPDF(pages []renderedPage) ([]byte, error) {
	if len(pages) == 0 {
		return nil, fmt.Errorf("没有可导出的页面")
	}
	var buffer bytes.Buffer
	buffer.WriteString("%PDF-1.4\n%\xE2\xE3\xCF\xD3\n")
	offsets := make([]int, 0, 2+len(pages)*3)
	objects := make([][]byte, 0, 2+len(pages)*3)

	addObject := func(body []byte) int {
		offsets = append(offsets, buffer.Len())
		objects = append(objects, body)
		buffer.Write(body)
		return len(objects)
	}

	catalogIndex := len(objects) + 1
	addObject([]byte("<< /Type /Catalog /Pages 2 0 R >>\n"))
	pagesIndex := len(objects) + 1
	pageObjectIndices := make([]int, len(pages))
	for i := range pages {
		pageObjectIndices[i] = 3 + i*3
	}
	var kids strings.Builder
	for _, objectIndex := range pageObjectIndices {
		kids.WriteString(fmt.Sprintf("%d 0 R ", objectIndex))
	}
	addObject([]byte(fmt.Sprintf("<< /Type /Pages /Count %d /Kids [%s] >>\n", len(pages), kids.String())))

	for index, page := range pages {
		imageObjectIndex := pageObjectIndices[index] + 1
		contentObjectIndex := pageObjectIndices[index] + 2
		pageWidth := 595.28
		pageHeight := pageWidth * float64(page.Height) / float64(page.Width)
		if pageHeight > 841.89 {
			pageHeight = 841.89
			pageWidth = pageHeight * float64(page.Width) / float64(page.Height)
		}
		pageObject := fmt.Sprintf("<< /Type /Page /Parent %d 0 R /MediaBox [0 0 %.2f %.2f] /Resources << /XObject << /Im0 %d 0 R >> >> /Contents %d 0 R >>\n",
			pagesIndex, pageWidth, pageHeight, imageObjectIndex, contentObjectIndex)
		addObject([]byte(pageObject))

		rgb, width, height := imageToRGB(page.Image)
		var compressed bytes.Buffer
		writer, _ := zlib.NewWriterLevel(&compressed, zlib.BestSpeed)
		_, _ = writer.Write(rgb)
		_ = writer.Close()
		stream := append([]byte(fmt.Sprintf("<< /Type /XObject /Subtype /Image /Width %d /Height %d /ColorSpace /DeviceRGB /BitsPerComponent 8 /Filter /FlateDecode /Length %d >>\nstream\n", width, height, compressed.Len())), compressed.Bytes()...)
		stream = append(stream, []byte("\nendstream\n")...)
		addObject(stream)

		content := fmt.Sprintf("q\n%.2f 0 0 %.2f 0 0 cm\n/Im0 Do\nQ\n", pageWidth, pageHeight)
		addObject([]byte(fmt.Sprintf("<< /Length %d >>\nstream\n%sendstream\n", len(content), content)))
	}

	xrefOffset := buffer.Len()
	buffer.WriteString(fmt.Sprintf("xref\n0 %d\n", len(objects)+1))
	buffer.WriteString("0000000000 65535 f \n")
	for _, offset := range offsets {
		buffer.WriteString(fmt.Sprintf("%010d 00000 n \n", offset))
	}
	buffer.WriteString(fmt.Sprintf("trailer\n<< /Size %d /Root %d 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(objects)+1, catalogIndex, xrefOffset))
	return buffer.Bytes(), nil
}

func buildPNGArchive(title string, pages []renderedPage) ([]byte, error) {
	var buffer bytes.Buffer
	archive := zip.NewWriter(&buffer)
	manifest := map[string]any{
		"title":     title,
		"pageCount": len(pages),
		"createdAt": time.Now().UTC().Format(time.RFC3339),
		"kind":      "png-pages",
	}
	manifestBody, _ := json.MarshalIndent(manifest, "", "  ")
	manifestFile, _ := archive.Create("manifest.json")
	_, _ = manifestFile.Write(manifestBody)
	for index, page := range pages {
		file, err := archive.Create(fmt.Sprintf("page-%02d.png", index+1))
		if err != nil {
			return nil, err
		}
		if err := png.Encode(file, page.Image); err != nil {
			return nil, err
		}
	}
	if err := archive.Close(); err != nil {
		return nil, err
	}
	return buffer.Bytes(), nil
}

func buildPPTX(title string, pages []renderedPage) ([]byte, error) {
	var buffer bytes.Buffer
	archive := zip.NewWriter(&buffer)
	files := map[string][]byte{}
	files["[Content_Types].xml"] = []byte(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?><Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/><Default Extension="xml" ContentType="application/xml"/><Default Extension="png" ContentType="image/png"/><Override PartName="/ppt/presentation.xml" ContentType="application/vnd.openxmlformats-officedocument.presentationml.presentation.main+xml"/><Override PartName="/ppt/slideMasters/slideMaster1.xml" ContentType="application/vnd.openxmlformats-officedocument.presentationml.slideMaster+xml"/><Override PartName="/ppt/slideLayouts/slideLayout1.xml" ContentType="application/vnd.openxmlformats-officedocument.presentationml.slideLayout+xml"/></Types>`)
	files["_rels/.rels"] = []byte(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="ppt/presentation.xml"/></Relationships>`)
	var slideIDs strings.Builder
	for i := 0; i < len(pages); i++ {
		slideIDs.WriteString(fmt.Sprintf(`<p:sldId id="%d" r:id="rId%d"/>`, 256+i, i+2))
	}
	files["ppt/presentation.xml"] = []byte(fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?><p:presentation xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships" xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main"><p:sldIdLst>%s</p:sldIdLst><p:sldSz cx="9144000" cy="6858000" type="screen4x3"/><p:notesSz cx="6858000" cy="9144000"/></p:presentation>`, slideIDs.String()))
	var presentationRels strings.Builder
	presentationRels.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/slideMaster" Target="slideMasters/slideMaster1.xml"/>`)
	for i := 0; i < len(pages); i++ {
		presentationRels.WriteString(fmt.Sprintf(`<Relationship Id="rId%d" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/slide" Target="slides/slide%d.xml"/>`, i+2, i+1))
	}
	presentationRels.WriteString(`</Relationships>`)
	files["ppt/_rels/presentation.xml.rels"] = []byte(presentationRels.String())
	files["ppt/slideMasters/slideMaster1.xml"] = []byte(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?><p:sldMaster xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships" xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main"><p:cSld><p:spTree><p:nvGrpSpPr><p:cNvPr id="1" name=""/><p:cNvGrpSpPr/><p:nvPr/></p:nvGrpSpPr><p:grpSpPr/></p:spTree></p:cSld><p:clrMap accent1="accent1" accent2="accent2" accent3="accent3" accent4="accent4" accent5="accent5" accent6="accent6" bg1="lt1" bg2="lt2" folHlink="folHlink" hlink="hlink" tx1="dk1" tx2="dk2"/><p:sldLayoutIdLst><p:sldLayoutId id="2147483649" r:id="rId1"/></p:sldLayoutIdLst></p:sldMaster>`)
	files["ppt/slideMasters/_rels/slideMaster1.xml.rels"] = []byte(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/slideLayout" Target="../slideLayouts/slideLayout1.xml"/></Relationships>`)
	files["ppt/slideLayouts/slideLayout1.xml"] = []byte(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?><p:sldLayout xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships" xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main" type="blank"><p:cSld name="Blank"><p:spTree><p:nvGrpSpPr><p:cNvPr id="1" name=""/><p:cNvGrpSpPr/><p:nvPr/></p:nvGrpSpPr><p:grpSpPr/></p:spTree></p:cSld><p:clrMapOvr><a:masterClrMapping/></p:clrMapOvr></p:sldLayout>`)
	files["ppt/slideLayouts/_rels/slideLayout1.xml.rels"] = []byte(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/slideMaster" Target="../slideMasters/slideMaster1.xml"/></Relationships>`)
	for index, page := range pages {
		slideName := fmt.Sprintf("ppt/slides/slide%d.xml", index+1)
		files[slideName] = []byte(fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?><p:sld xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships" xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main"><p:cSld><p:spTree><p:nvGrpSpPr><p:cNvPr id="1" name=""/><p:cNvGrpSpPr/><p:nvPr/></p:nvGrpSpPr><p:grpSpPr/><p:pic><p:nvPicPr><p:cNvPr id="2" name="Page %d"/><p:cNvPicPr/><p:nvPr/></p:nvPicPr><p:blipFill><a:blip r:embed="rId1"/><a:stretch><a:fillRect/></a:stretch></p:blipFill><p:spPr><a:xfrm><a:off x="0" y="0"/><a:ext cx="9144000" cy="6858000"/></a:xfrm><a:prstGeom prst="rect"><a:avLst/></a:prstGeom></p:spPr></p:pic></p:spTree></p:cSld><p:clrMapOvr><a:masterClrMapping/></p:clrMapOvr></p:sld>`, index+1))
		files[fmt.Sprintf("ppt/slides/_rels/slide%d.xml.rels", index+1)] = []byte(fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/image" Target="../media/image%d.png"/><Relationship Id="rId2" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/slideLayout" Target="../slideLayouts/slideLayout1.xml"/></Relationships>`, index+1))
		var imageBuffer bytes.Buffer
		if err := png.Encode(&imageBuffer, page.Image); err != nil {
			return nil, err
		}
		files[fmt.Sprintf("ppt/media/image%d.png", index+1)] = imageBuffer.Bytes()
	}
	names := make([]string, 0, len(files))
	for name := range files {
		names = append(names, name)
	}
	sortStrings(names)
	for _, name := range names {
		file, err := archive.Create(name)
		if err != nil {
			return nil, err
		}
		_, _ = file.Write(files[name])
	}
	if err := archive.Close(); err != nil {
		return nil, err
	}
	_ = title
	return buffer.Bytes(), nil
}

func buildCapCutDraft(work *content.Work, document *editor.Document) ([]byte, error) {
	var buffer bytes.Buffer
	archive := zip.NewWriter(&buffer)
	now := time.Now().Unix()
	tracks := make([]map[string]any, 0)
	segments := make([]map[string]any, 0)
	cursor := int64(0)
	for index, page := range document.Pages {
		duration := int64(3_000_000)
		segment := map[string]any{
			"id":          page.ID,
			"material_id": fmt.Sprintf("page_%d", index+1),
			"target_timerange": map[string]any{
				"start":    cursor,
				"duration": duration,
			},
			"extra_material_refs": []string{},
		}
		segments = append(segments, segment)
		cursor += duration
	}
	tracks = append(tracks, map[string]any{"id": "video-track", "type": "video", "segments": segments})
	draft := map[string]any{
		"draft_id":    idgen.New("cc"),
		"draft_name":  work.Title,
		"duration":    cursor,
		"create_time": now,
		"update_time": now,
		"canvas_config": map[string]any{
			"width":  1080,
			"height": 1440,
		},
		"tracks": tracks,
		"materials": map[string]any{
			"videos": []any{},
			"audios": []any{},
			"texts":  []any{},
		},
		"extra_info": map[string]any{
			"source": "StarPage",
		},
	}
	body, _ := json.MarshalIndent(draft, "", "  ")
	file, _ := archive.Create("draft_content.json")
	_, _ = file.Write(body)
	readme, _ := archive.Create("README.txt")
	_, _ = readme.Write([]byte("StarPage 剪映草稿。视频轨已按页面顺序建立，素材图请从页面对应导出文件导入。\n"))
	if err := archive.Close(); err != nil {
		return nil, err
	}
	return buffer.Bytes(), nil
}

func imageToRGB(source image.Image) ([]byte, int, int) {
	bounds := source.Bounds()
	width, height := bounds.Dx(), bounds.Dy()
	result := make([]byte, 0, width*height*3)
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			r, g, b, _ := source.At(x, y).RGBA()
			result = append(result, byte(r>>8), byte(g>>8), byte(b>>8))
		}
	}
	return result, width, height
}

func parseHexColor(value string, fallback color.RGBA) color.RGBA {
	value = strings.TrimPrefix(strings.TrimSpace(value), "#")
	if len(value) != 6 {
		return fallback
	}
	var raw uint32
	if _, err := fmt.Sscanf(value, "%06x", &raw); err != nil {
		return fallback
	}
	return color.RGBA{R: byte(raw >> 16), G: byte(raw >> 8), B: byte(raw), A: 255}
}

func blendColor(first, second color.RGBA, ratio float64) color.RGBA {
	ratio = math.Max(0, math.Min(1, ratio))
	return color.RGBA{
		R: byte(float64(first.R)*(1-ratio) + float64(second.R)*ratio),
		G: byte(float64(first.G)*(1-ratio) + float64(second.G)*ratio),
		B: byte(float64(first.B)*(1-ratio) + float64(second.B)*ratio),
		A: 255,
	}
}

func blendRGBA(base, overlay color.RGBA) color.RGBA {
	alpha := float64(overlay.A) / 255
	return color.RGBA{
		R: byte(float64(overlay.R)*alpha + float64(base.R)*(1-alpha)),
		G: byte(float64(overlay.G)*alpha + float64(base.G)*(1-alpha)),
		B: byte(float64(overlay.B)*alpha + float64(base.B)*(1-alpha)),
		A: 255,
	}
}

func boolParameter(values map[string]any, key string, fallback bool) bool {
	if values == nil {
		return fallback
	}
	if value, ok := values[key].(bool); ok {
		return value
	}
	return fallback
}

func safeFilename(title string) string {
	replacer := strings.NewReplacer("/", "-", "\\", "-", ":", "-", "*", "-", "?", "-", "\"", "-", "<", "-", ">", "-", "|", "-")
	title = strings.TrimSpace(replacer.Replace(title))
	if title == "" {
		title = "starpage-export"
	}
	if len([]rune(title)) > 60 {
		title = string([]rune(title)[:60])
	}
	return title
}

func sortStrings(values []string) {
	for i := 1; i < len(values); i++ {
		for j := i; j > 0 && values[j] < values[j-1]; j-- {
			values[j], values[j-1] = values[j-1], values[j]
		}
	}
}

func artifactError(message string) error {
	return apperr.Internal(message)
}
