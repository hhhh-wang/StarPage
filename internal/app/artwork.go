package app

import (
	"crypto/sha256"
	"fmt"
	"html"
	"math"
	"strings"
	"time"

	"github.com/hhhh-wang/starpage/internal/platform/idgen"
)

type artPalette struct {
	Top    string
	Bottom string
	Accent string
	Soft   string
	Ink    string
	Paper  string
}

var artPalettes = []artPalette{
	{Top: "#7147F6", Bottom: "#F4A261", Accent: "#FFDD9D", Soft: "#BFA9FF", Ink: "#231A3F", Paper: "#FFF6E8"},
	{Top: "#1F5D68", Bottom: "#E5B86C", Accent: "#F9E9C8", Soft: "#74AFB8", Ink: "#17363D", Paper: "#F8F3E5"},
	{Top: "#234E70", Bottom: "#F3A38C", Accent: "#FFE2C6", Soft: "#8BAFD2", Ink: "#1C2947", Paper: "#FFF8F1"},
	{Top: "#4B2D63", Bottom: "#D76D77", Accent: "#FFD6C9", Soft: "#B78CC8", Ink: "#2C1838", Paper: "#FFF1EC"},
	{Top: "#2D6A4F", Bottom: "#D7E3A3", Accent: "#FFF5C2", Soft: "#93C7A2", Ink: "#173F30", Paper: "#F9F7E9"},
	{Top: "#176B87", Bottom: "#F6C794", Accent: "#FCEBCB", Soft: "#7FB8CD", Ink: "#123B50", Paper: "#FFF9EF"},
}

// 调用方持有 Service.mu，或正在进行单线程初始化。
func (s *Service) createArtwork(prompt, style, ratio string, owners ...string) string {
	id, body := createArtworkSVG(prompt, style, ratio)
	return s.storeArtwork(id, body, owners...)
}

func (s *Service) storeArtwork(id string, body []byte, owners ...string) string {
	s.artworks[id] = &generatedArtwork{
		ID: id, MimeType: "image/svg+xml", CreatedAt: time.Now().UTC(),
		Body: body, Hash: fmt.Sprintf("%x", sha256.Sum256(body)), Size: int64(len(body)),
	}
	if len(owners) > 0 {
		s.artworks[id].OwnerID = owners[0]
		if user := s.users[owners[0]]; user != nil {
			s.artworks[id].OrganizationID = user.OrganizationID
		}
	}
	return s.generatedURL(id)
}

func createArtworkSVG(prompt, style, ratio string) (string, []byte) {
	sum := sha256.Sum256([]byte(prompt + "|" + style + "|" + ratio))
	index := int(sum[0]) % len(artPalettes)
	nextIndex := (index + 1 + int(sum[1])%3) % len(artPalettes)
	first := artPalettes[index]
	second := artPalettes[nextIndex]
	width, height := 960, 1280
	switch normalizeRatio(ratio) {
	case "16:9":
		width, height = 1440, 810
	case "9:16":
		width, height = 720, 1280
	case "1:1":
		width, height = 1080, 1080
	case "3:4":
		width, height = 960, 1280
	}
	title := truncateRunes(prompt, 16)
	if title == "" {
		title = "星页原创"
	}
	style = truncateRunes(style, 12)
	hashPrefix := fmt.Sprintf("%x", sum[:4])
	id := idgen.New("img")

	var stars strings.Builder
	starCount := 11 + int(sum[2])%10
	for i := 0; i < starCount; i++ {
		x := int(sum[(i+3)%len(sum)]) * width / 255
		y := int(sum[(i+9)%len(sum)]) * height / 255
		radius := 2 + float64(int(sum[(i+5)%len(sum)])%5)
		opacity := 0.26 + float64(int(sum[(i+7)%len(sum)])%50)/100
		stars.WriteString(fmt.Sprintf(`<circle cx="%d" cy="%d" r="%.1f" fill="%s" opacity="%.2f"/>`, x, y, radius, first.Accent, opacity))
	}

	moonX := width - width/4
	moonY := height / 5
	if sum[4]%2 == 0 {
		moonX = width / 4
	}
	hillBaseline := int(float64(height) * 0.67)
	titleY := int(float64(height) * 0.81)
	fontSize := width / 18
	if fontSize > 68 {
		fontSize = 68
	}
	if fontSize < 38 {
		fontSize = 38
	}
	hillOne := fmt.Sprintf("M0 %d C %d %d, %d %d, %d %d C %d %d, %d %d, %d %d L %d %d L 0 %d Z",
		hillBaseline, width/4, hillBaseline-180, width/2, hillBaseline-30, width*3/4, hillBaseline-150,
		width, hillBaseline-40, width, hillBaseline+120, width, height, width, height, height)
	hillTwo := fmt.Sprintf("M0 %d C %d %d, %d %d, %d %d C %d %d, %d %d, %d %d L %d %d L 0 %d Z",
		hillBaseline+50, width/5, hillBaseline+120, width/2, hillBaseline+10, width*4/5, hillBaseline+90,
		width, hillBaseline+40, width, height, width, height, width, height, height)

	svg := fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" width="%d" height="%d" viewBox="0 0 %d %d" role="img" aria-label="%s">
<defs>
  <linearGradient id="sky%s" x1="0" y1="0" x2="1" y2="1">
    <stop offset="0" stop-color="%s"/>
    <stop offset=".58" stop-color="%s"/>
    <stop offset="1" stop-color="%s"/>
  </linearGradient>
  <linearGradient id="hill%s" x1="0" y1="0" x2="0" y2="1">
    <stop offset="0" stop-color="%s"/>
    <stop offset="1" stop-color="%s"/>
  </linearGradient>
  <filter id="grain%s">
    <feTurbulence type="fractalNoise" baseFrequency=".8" numOctaves="2" stitchTiles="stitch"/>
    <feColorMatrix type="saturate" values="0"/>
    <feComponentTransfer><feFuncA type="table" tableValues="0 .045"/></feComponentTransfer>
  </filter>
  <filter id="glow%s"><feGaussianBlur stdDeviation="16"/></filter>
</defs>
<rect width="%d" height="%d" fill="url(#sky%s)"/>
<circle cx="%d" cy="%d" r="%d" fill="%s" opacity=".22" filter="url(#glow%s)"/>
<circle cx="%d" cy="%d" r="%d" fill="%s" opacity=".92"/>
<path d="%s" fill="url(#hill%s)" opacity=".92"/>
<path d="%s" fill="%s" opacity=".72"/>
%s
<g transform="translate(%d %d)" opacity="0">
  <rect x="0" y="0" width="%d" height="%d" rx="%d" fill="%s" opacity=".94"/>
  <rect x="16" y="16" width="%d" height="%d" rx="%d" fill="none" stroke="%s" stroke-opacity=".22" stroke-width="2"/>
  <text x="%d" y="%d" fill="%s" font-family="'Microsoft YaHei','PingFang SC',sans-serif" font-size="%d" font-weight="700">%s</text>
  <text x="%d" y="%d" fill="%s" font-family="'Microsoft YaHei','PingFang SC',sans-serif" font-size="%d" opacity=".68">%s</text>
</g>
<rect width="%d" height="%d" filter="url(#grain%s)" opacity=".7"/>
<text x="%d" y="%d" fill="%s" opacity=".5" font-family="sans-serif" font-size="16" letter-spacing="3">STARPAGE ORIGINAL · %s</text>
</svg>`,
		width, height, width, height, html.EscapeString(title),
		hashPrefix, first.Top, first.Soft, second.Bottom,
		hashPrefix, second.Soft, first.Top,
		hashPrefix, hashPrefix,
		width, height, hashPrefix,
		moonX, moonY, 110, first.Accent, hashPrefix,
		moonX, moonY, 54, first.Accent,
		hillOne, hashPrefix,
		hillTwo, first.Ink,
		stars.String(),
		width/14, titleY-150, width-width/7, height/5, 28, first.Paper,
		width-width/7-32, height/5-32, 18, first.Ink,
		32, 78, first.Ink, fontSize, html.EscapeString(title),
		32, 78+46, first.Ink, 22, html.EscapeString(style),
		width, height, hashPrefix,
		24, height-28, first.Paper, hashPrefix[:6],
	)

	return id, []byte(svg)
}

func artworkDimensions(ratio string) (int, int) {
	switch normalizeRatio(ratio) {
	case "16:9":
		return 1440, 810
	case "9:16":
		return 720, 1280
	case "1:1":
		return 1080, 1080
	case "3:4":
		return 960, 1280
	default:
		return 1280, 960
	}
}

func clamp(value, min, max float64) float64 {
	return math.Max(min, math.Min(max, value))
}
