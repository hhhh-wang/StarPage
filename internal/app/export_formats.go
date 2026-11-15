package app

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"html"
	"image/png"
	"sort"
	"strings"

	"github.com/hhhh-wang/starpage/internal/editor"
)

func buildPNGArchive(title string, pages []renderedPage) ([]byte, error) {
	var buffer bytes.Buffer
	archive := zip.NewWriter(&buffer)
	manifest, err := json.MarshalIndent(map[string]any{"schemaVersion": 1, "title": title, "pageCount": len(pages), "kind": "png-pages"}, "", "  ")
	if err != nil {
		return nil, err
	}
	if err := writeExportZip(archive, "manifest.json", manifest); err != nil {
		return nil, err
	}
	for index, page := range pages {
		file, err := archive.Create(fmt.Sprintf("page-%04d.png", index+1))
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

func writeExportZip(archive *zip.Writer, name string, body []byte) error {
	file, err := archive.Create(name)
	if err != nil {
		return err
	}
	_, err = file.Write(body)
	return err
}

func buildPPTX(title string, pages []renderedPage) ([]byte, error) {
	if len(pages) == 0 {
		return nil, fmt.Errorf("没有可导出的页面")
	}
	const namespace = `xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships" xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main"`
	const prefix = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>`
	const relationships = `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">`
	const emptyGroup = `<p:nvGrpSpPr><p:cNvPr id="1" name=""/><p:cNvGrpSpPr/><p:nvPr/></p:nvGrpSpPr><p:grpSpPr><a:xfrm><a:off x="0" y="0"/><a:ext cx="0" cy="0"/><a:chOff x="0" y="0"/><a:chExt cx="0" cy="0"/></a:xfrm></p:grpSpPr>`
	width := int64(9144000)
	height := width * int64(pages[0].Height) / int64(pages[0].Width)
	files := map[string][]byte{}
	types := `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/><Default Extension="xml" ContentType="application/xml"/><Default Extension="png" ContentType="image/png"/><Override PartName="/ppt/presentation.xml" ContentType="application/vnd.openxmlformats-officedocument.presentationml.presentation.main+xml"/><Override PartName="/ppt/slideMasters/slideMaster1.xml" ContentType="application/vnd.openxmlformats-officedocument.presentationml.slideMaster+xml"/><Override PartName="/ppt/slideLayouts/slideLayout1.xml" ContentType="application/vnd.openxmlformats-officedocument.presentationml.slideLayout+xml"/>`
	var slideIDs, slidesRels strings.Builder
	for index, page := range pages {
		types += fmt.Sprintf(`<Override PartName="/ppt/slides/slide%d.xml" ContentType="application/vnd.openxmlformats-officedocument.presentationml.slide+xml"/>`, index+1)
		fmt.Fprintf(&slideIDs, `<p:sldId id="%d" r:id="rId%d"/>`, 256+index, index+2)
		fmt.Fprintf(&slidesRels, `<Relationship Id="rId%d" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/slide" Target="slides/slide%d.xml"/>`, index+2, index+1)
		imageWidth, imageHeight := width, width*int64(page.Height)/int64(page.Width)
		if imageHeight > height {
			imageHeight = height
			imageWidth = height * int64(page.Width) / int64(page.Height)
		}
		x, y := (width-imageWidth)/2, (height-imageHeight)/2
		files[fmt.Sprintf("ppt/slides/slide%d.xml", index+1)] = []byte(prefix + fmt.Sprintf(`<p:sld %s><p:cSld name="%s"><p:spTree>%s<p:pic><p:nvPicPr><p:cNvPr id="2" name="Page %d"/><p:cNvPicPr><a:picLocks noChangeAspect="1"/></p:cNvPicPr><p:nvPr/></p:nvPicPr><p:blipFill><a:blip r:embed="rId1"/><a:stretch><a:fillRect/></a:stretch></p:blipFill><p:spPr><a:xfrm><a:off x="%d" y="%d"/><a:ext cx="%d" cy="%d"/></a:xfrm><a:prstGeom prst="rect"><a:avLst/></a:prstGeom></p:spPr></p:pic></p:spTree></p:cSld><p:clrMapOvr><a:masterClrMapping/></p:clrMapOvr></p:sld>`, namespace, html.EscapeString(title), emptyGroup, index+1, x, y, imageWidth, imageHeight))
		files[fmt.Sprintf("ppt/slides/_rels/slide%d.xml.rels", index+1)] = []byte(prefix + relationships + fmt.Sprintf(`<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/image" Target="../media/image%d.png"/><Relationship Id="rId2" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/slideLayout" Target="../slideLayouts/slideLayout1.xml"/></Relationships>`, index+1))
		var encoded bytes.Buffer
		if err := png.Encode(&encoded, page.Image); err != nil {
			return nil, err
		}
		files[fmt.Sprintf("ppt/media/image%d.png", index+1)] = encoded.Bytes()
	}
	files["[Content_Types].xml"] = []byte(prefix + types + `</Types>`)
	files["_rels/.rels"] = []byte(prefix + relationships + `<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="ppt/presentation.xml"/></Relationships>`)
	files["ppt/presentation.xml"] = []byte(prefix + fmt.Sprintf(`<p:presentation %s><p:sldMasterIdLst><p:sldMasterId id="2147483648" r:id="rId1"/></p:sldMasterIdLst><p:sldIdLst>%s</p:sldIdLst><p:sldSz cx="%d" cy="%d" type="custom"/><p:notesSz cx="6858000" cy="9144000"/></p:presentation>`, namespace, slideIDs.String(), width, height))
	files["ppt/_rels/presentation.xml.rels"] = []byte(prefix + relationships + `<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/slideMaster" Target="slideMasters/slideMaster1.xml"/>` + slidesRels.String() + `</Relationships>`)
	files["ppt/slideMasters/slideMaster1.xml"] = []byte(prefix + `<p:sldMaster ` + namespace + `><p:cSld><p:spTree>` + emptyGroup + `</p:spTree></p:cSld><p:clrMap accent1="accent1" accent2="accent2" accent3="accent3" accent4="accent4" accent5="accent5" accent6="accent6" bg1="lt1" bg2="lt2" folHlink="folHlink" hlink="hlink" tx1="dk1" tx2="dk2"/><p:sldLayoutIdLst><p:sldLayoutId id="2147483649" r:id="rId1"/></p:sldLayoutIdLst></p:sldMaster>`)
	files["ppt/slideMasters/_rels/slideMaster1.xml.rels"] = []byte(prefix + relationships + `<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/slideLayout" Target="../slideLayouts/slideLayout1.xml"/></Relationships>`)
	files["ppt/slideLayouts/slideLayout1.xml"] = []byte(prefix + `<p:sldLayout ` + namespace + ` type="blank"><p:cSld name="Blank"><p:spTree>` + emptyGroup + `</p:spTree></p:cSld><p:clrMapOvr><a:masterClrMapping/></p:clrMapOvr></p:sldLayout>`)
	files["ppt/slideLayouts/_rels/slideLayout1.xml.rels"] = []byte(prefix + relationships + `<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/slideMaster" Target="../slideMasters/slideMaster1.xml"/></Relationships>`)
	var buffer bytes.Buffer
	archive := zip.NewWriter(&buffer)
	names := make([]string, 0, len(files))
	for name := range files {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		if err := writeExportZip(archive, name, files[name]); err != nil {
			return nil, err
		}
	}
	if err := archive.Close(); err != nil {
		return nil, err
	}
	return buffer.Bytes(), nil
}

type exportAudio struct {
	PageID   string
	ID       string
	Body     []byte
	MimeType string
	Duration float64
}

func buildCapCutDraft(title string, document *editor.Document, pages []renderedPage, audio []exportAudio) ([]byte, error) {
	if len(pages) != len(document.Pages) {
		return nil, fmt.Errorf("剪映页面与原文档不一致")
	}
	var buffer bytes.Buffer
	archive := zip.NewWriter(&buffer)
	videos, segments := []map[string]any{}, []map[string]any{}
	audios, audioSegments := []map[string]any{}, []map[string]any{}
	starts, durations := map[string]int64{}, map[string]int64{}
	cursor := int64(0)
	for index, page := range pages {
		duration := int64(3_000_000)
		for _, track := range audio {
			if track.PageID == document.Pages[index].ID && int64(track.Duration*1_000_000) > duration {
				duration = int64(track.Duration * 1_000_000)
			}
		}
		id := fmt.Sprintf("page_%04d", index+1)
		name := fmt.Sprintf("materials/page-%04d.png", index+1)
		var image bytes.Buffer
		if err := png.Encode(&image, page.Image); err != nil {
			return nil, err
		}
		if err := writeExportZip(archive, name, image.Bytes()); err != nil {
			return nil, err
		}
		videos = append(videos, map[string]any{"id": id, "type": "photo", "path": name, "material_name": fmt.Sprintf("第 %d 页", index+1), "duration": duration, "width": page.Width, "height": page.Height})
		segments = append(segments, map[string]any{"id": id + "_segment", "material_id": id, "source_timerange": map[string]int64{"start": 0, "duration": duration}, "target_timerange": map[string]int64{"start": cursor, "duration": duration}, "speed": 1, "volume": 1})
		starts[document.Pages[index].ID], durations[document.Pages[index].ID] = cursor, duration
		cursor += duration
	}
	for index, track := range audio {
		extension := ".mp3"
		if track.MimeType == "audio/wav" || track.MimeType == "audio/x-wav" {
			extension = ".wav"
		}
		if track.MimeType == "audio/mp4" {
			extension = ".m4a"
		}
		name := fmt.Sprintf("materials/audio-%04d%s", index+1, extension)
		if err := writeExportZip(archive, name, track.Body); err != nil {
			return nil, err
		}
		id := fmt.Sprintf("audio_%04d", index+1)
		duration := int64(track.Duration * 1_000_000)
		audios = append(audios, map[string]any{"id": id, "type": "extract_music", "path": name, "duration": duration})
		start := int64(0)
		if track.PageID != "" {
			start = starts[track.PageID]
		}
		if duration > cursor-start {
			duration = cursor - start
		}
		audioSegments = append(audioSegments, map[string]any{"id": id + "_segment", "material_id": id, "source_timerange": map[string]int64{"start": 0, "duration": duration}, "target_timerange": map[string]int64{"start": start, "duration": duration}, "speed": 1, "volume": 1})
	}
	tracks := []map[string]any{{"id": "video_track", "type": "video", "segments": segments}}
	if len(audioSegments) > 0 {
		tracks = append(tracks, map[string]any{"id": "audio_track", "type": "audio", "segments": audioSegments})
	}
	draft := map[string]any{"version": 360000, "draft_id": document.WorkID, "draft_name": title, "duration": cursor, "canvas_config": map[string]int{"width": pages[0].Width, "height": pages[0].Height}, "tracks": tracks, "materials": map[string]any{"videos": videos, "audios": audios, "texts": []any{}}, "extra_info": map[string]any{"source": "StarPage", "documentRevision": document.Revision}}
	body, err := json.MarshalIndent(draft, "", "  ")
	if err != nil {
		return nil, err
	}
	if err := writeExportZip(archive, "draft_content.json", body); err != nil {
		return nil, err
	}
	if err := writeExportZip(archive, "README.txt", []byte("星页剪映草稿。页面图片和音轨已放入 materials；导入时保持目录结构。不同剪映版本的导入兼容性需在目标版本核对。\n")); err != nil {
		return nil, err
	}
	if err := archive.Close(); err != nil {
		return nil, err
	}
	return buffer.Bytes(), nil
}
