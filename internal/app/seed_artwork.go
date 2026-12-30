package app

import (
	"bytes"
	"embed"
	"encoding/base64"
	"fmt"

	"golang.org/x/image/webp"

	"github.com/hhhh-wang/starpage/internal/platform/idgen"
)

//go:embed seedart/*.webp
var seedArt embed.FS

// 仅初始化示例时使用内置原画。沿用画稿容器和独立媒体 ID，访问范围由作品、快照或栏目决定。
func (s *Service) seedIllustration(name string, owners ...string) string {
	image, err := seedArt.ReadFile("seedart/" + name + ".webp")
	if err != nil {
		s.logger.Warn("示例插画缺失", "name", name, "error", err)
		return ""
	}
	config, err := webp.DecodeConfig(bytes.NewReader(image))
	if err != nil {
		s.logger.Warn("示例插画无法解码", "name", name, "error", err)
		return ""
	}

	body := make([]byte, 0, base64.StdEncoding.EncodedLen(len(image))+200)
	body = fmt.Appendf(body, `<svg xmlns="http://www.w3.org/2000/svg" width="%[1]d" height="%[2]d" viewBox="0 0 %[1]d %[2]d"><image width="100%%" height="100%%" href="data:image/webp;base64,`, config.Width, config.Height)
	body = base64.StdEncoding.AppendEncode(body, image)
	body = append(body, `"/></svg>`...)
	return s.storeArtwork(idgen.New("img"), body, owners...)
}
