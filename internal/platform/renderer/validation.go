package renderer

import (
	"bytes"
	"errors"
	"image/png"

	"github.com/hhhh-wang/starpage/internal/editor"
)

func ValidateResult(request editor.RenderRequest, result *editor.RenderResult) error {
	if result == nil || len(result.Pages) != len(request.Document.Pages) {
		return errors.New("文档渲染页数与原文档不一致")
	}
	layout, err := editor.RenderHTML(request)
	if err != nil {
		return err
	}
	size := len(result.PDF)
	for i, page := range result.Pages {
		specification := layout.Pages[i]
		if page.ID != specification.ID || page.Width != specification.Width || page.Height != specification.Height {
			return errors.New("文档渲染顺序或尺寸与原文档不一致")
		}
		decoded, err := png.DecodeConfig(bytes.NewReader(page.PNG))
		if err != nil || decoded.Width != page.Width || decoded.Height != page.Height {
			return errors.New("文档渲染图片不完整或尺寸无效")
		}
		size += len(page.PNG)
	}
	if size > 128<<20 {
		return errors.New("文档渲染产物过大")
	}
	if request.Options.Format == "pdf" || request.Options.Format == "saddle" {
		if !bytes.HasPrefix(result.PDF, []byte("%PDF-")) {
			return errors.New("文档渲染 PDF 不完整")
		}
	}
	return nil
}
