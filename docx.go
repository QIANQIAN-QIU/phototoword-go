package main

import (
	"archive/zip"
	"bytes"
	"fmt"
	"math"
	"os"
	"sort"
	"strconv"
	"strings"
)

const (
	emuPerCm    = 360000.0
	cmToPt      = 72.0 / 2.54
	backTextCol = "7A828E"
)

var docxImageContentTypes = map[string]string{
	"png":  "image/png",
	"jpeg": "image/jpeg",
	"gif":  "image/gif",
	"bmp":  "image/bmp",
	"tiff": "image/tiff",
}

type docxMedia struct {
	rId  string
	name string
	data []byte
}

type docxBuilder struct {
	body     strings.Builder
	media    []docxMedia
	nextRel  int
	docPrSeq int
}

func newDocxBuilder() *docxBuilder {
	return &docxBuilder{nextRel: 1} // rId1 留给 styles.xml
}

func (b *docxBuilder) allocRelID() string {
	b.nextRel++
	return fmt.Sprintf("rId%d", b.nextRel)
}

func escapeXML(s string) string {
	var sb strings.Builder
	for _, r := range s {
		switch r {
		case '&':
			sb.WriteString("&amp;")
		case '<':
			sb.WriteString("&lt;")
		case '>':
			sb.WriteString("&gt;")
		case '"':
			sb.WriteString("&quot;")
		case '\'':
			sb.WriteString("&apos;")
		default:
			sb.WriteRune(r)
		}
	}
	return sb.String()
}

func (b *docxBuilder) addPageBreak() {
	b.body.WriteString(`<w:p><w:pPr><w:spacing w:before="0" w:after="0" w:line="240" w:lineRule="auto"/></w:pPr><w:r><w:br w:type="page"/></w:r></w:p>`)
}

func (b *docxBuilder) addFloatingPicture(data []byte, ext string, widthCm, heightCm, topCm, leftCm, marginCm, borderCm float64, imgName string) {
	b.docPrSeq++
	id := b.docPrSeq
	mediaName := fmt.Sprintf("image%d.%s", len(b.media)+1, ext)
	rId := b.allocRelID()
	b.media = append(b.media, docxMedia{rId: rId, name: mediaName, data: data})

	xEMU := int64((leftCm + marginCm) * emuPerCm)
	yEMU := int64((topCm + marginCm) * emuPerCm)
	cx := int64(widthCm * emuPerCm)
	cy := int64(heightCm * emuPerCm)
	lnW := int64(borderCm * emuPerCm)

	fmt.Fprintf(&b.body,
		`<w:p><w:pPr><w:spacing w:before="0" w:after="0" w:line="20" w:lineRule="exact"/></w:pPr><w:r><w:drawing>`+
			`<wp:anchor distT="0" distB="0" distL="0" distR="0" simplePos="0" relativeHeight="%d" behindDoc="0" locked="0" layoutInCell="1" allowOverlap="1">`+
			`<wp:simplePos x="0" y="0"/>`+
			`<wp:positionH relativeFrom="page"><wp:posOffset>%d</wp:posOffset></wp:positionH>`+
			`<wp:positionV relativeFrom="page"><wp:posOffset>%d</wp:posOffset></wp:positionV>`+
			`<wp:extent cx="%d" cy="%d"/>`+
			`<wp:effectExtent l="0" t="0" r="0" b="0"/>`+
			`<wp:wrapNone/>`+
			`<wp:docPr id="%d" name="Picture %d"/>`+
			`<wp:cNvGraphicFramePr><a:graphicFrameLocks noChangeAspect="1"/></wp:cNvGraphicFramePr>`+
			`<a:graphic><a:graphicData uri="http://schemas.openxmlformats.org/drawingml/2006/picture"><pic:pic>`+
			`<pic:nvPicPr><pic:cNvPr id="%d" name="%s"/><pic:cNvPicPr/></pic:nvPicPr>`+
			`<pic:blipFill><a:blip r:embed="%s"/><a:stretch><a:fillRect/></a:stretch></pic:blipFill>`+
			`<pic:spPr><a:xfrm><a:off x="0" y="0"/><a:ext cx="%d" cy="%d"/></a:xfrm>`+
			`<a:prstGeom prst="rect"><a:avLst/></a:prstGeom>`+
			`<a:ln w="%d"><a:solidFill><a:srgbClr val="000000"/></a:solidFill><a:prstDash val="solid"/></a:ln>`+
			`</pic:spPr></pic:pic></a:graphicData></a:graphic></wp:anchor></w:drawing></w:r></w:p>`,
		id, xEMU, yEMU, cx, cy, id, id, id, escapeXML(imgName), rId, cx, cy, lnW)
}

func formatPt(v float64) string {
	return strconv.FormatFloat(math.Round(v*100)/100, 'f', -1, 64)
}

func (b *docxBuilder) addFloatingTextbox(text string, widthCm, heightCm, topCm, leftCm, marginCm, fontPt float64, fontColor string) {
	b.docPrSeq++
	id := b.docPrSeq
	xCM := leftCm + marginCm
	yCM := topCm + marginCm
	xEMU := int64(xCM * emuPerCm)
	yEMU := int64(yCM * emuPerCm)
	wEMU := int64(widthCm * emuPerCm)
	hEMU := int64(heightCm * emuPerCm)

	halfPt := int(math.Round(fontPt * 2))
	if halfPt < 8 {
		halfPt = 8
	}
	content := fmt.Sprintf(
		`<w:txbxContent><w:p><w:pPr><w:spacing w:before="0" w:after="0" w:line="240" w:lineRule="auto"/><w:jc w:val="center"/></w:pPr>`+
			`<w:r><w:rPr><w:rFonts w:ascii="Microsoft YaHei" w:hAnsi="Microsoft YaHei" w:eastAsia="Microsoft YaHei"/>`+
			`<w:color w:val="%s"/><w:sz w:val="%d"/><w:szCs w:val="%d"/></w:rPr>`+
			`<w:t xml:space="preserve">%s</w:t></w:r></w:p></w:txbxContent>`,
		fontColor, halfPt, halfPt, escapeXML(text))

	fmt.Fprintf(&b.body,
		`<w:p><w:pPr><w:spacing w:before="0" w:after="0" w:line="20" w:lineRule="exact"/></w:pPr><w:r>`+
			`<mc:AlternateContent><mc:Choice Requires="wps"><w:drawing>`+
			`<wp:anchor distT="0" distB="0" distL="0" distR="0" simplePos="0" relativeHeight="%d" behindDoc="0" locked="0" layoutInCell="1" allowOverlap="1">`+
			`<wp:simplePos x="0" y="0"/>`+
			`<wp:positionH relativeFrom="page"><wp:posOffset>%d</wp:posOffset></wp:positionH>`+
			`<wp:positionV relativeFrom="page"><wp:posOffset>%d</wp:posOffset></wp:positionV>`+
			`<wp:extent cx="%d" cy="%d"/>`+
			`<wp:effectExtent l="0" t="0" r="0" b="0"/>`+
			`<wp:wrapNone/>`+
			`<wp:docPr id="%d" name="BackName %d"/>`+
			`<wp:cNvGraphicFramePr/>`+
			`<a:graphic><a:graphicData uri="http://schemas.microsoft.com/office/word/2010/wordprocessingShape">`+
			`<wps:wsp><wps:cNvSpPr txBox="1"/><wps:spPr>`+
			`<a:xfrm><a:off x="0" y="0"/><a:ext cx="%d" cy="%d"/></a:xfrm>`+
			`<a:prstGeom prst="rect"><a:avLst/></a:prstGeom><a:noFill/><a:ln><a:noFill/></a:ln>`+
			`</wps:spPr><wps:txbx>%s</wps:txbx>`+
			`<wps:bodyPr rot="0" vert="horz" wrap="square" lIns="0" tIns="0" rIns="0" bIns="0" anchor="ctr" anchorCtr="0"><a:noAutofit/></wps:bodyPr>`+
			`</wps:wsp></a:graphicData></a:graphic></wp:anchor></w:drawing></mc:Choice>`+
			`<mc:Fallback><w:pict><v:shape id="BackName%d" o:spid="_x0000_s%d" type="#_x0000_t202" `+
			`style="position:absolute;margin-left:%spt;margin-top:%spt;width:%spt;height:%spt;z-index:%d;mso-position-horizontal-relative:page;mso-position-vertical-relative:page" filled="f" stroked="f">`+
			`<v:textbox inset="0,0,0,0">%s</v:textbox></v:shape></w:pict></mc:Fallback>`+
			`</mc:AlternateContent></w:r></w:p>`,
		id, xEMU, yEMU, wEMU, hEMU, id, id, wEMU, hEMU, content,
		id, 1024+id, formatPt(xCM*cmToPt), formatPt(yCM*cmToPt), formatPt(widthCm*cmToPt), formatPt(heightCm*cmToPt), id, content)
}

func (b *docxBuilder) documentXML(marginCm float64) string {
	tw := int(math.Round(marginCm / 2.54 * 1440))
	return `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` +
		`<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main" ` +
		`xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships" ` +
		`xmlns:wp="http://schemas.openxmlformats.org/drawingml/2006/wordprocessingDrawing" ` +
		`xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" ` +
		`xmlns:pic="http://schemas.openxmlformats.org/drawingml/2006/picture" ` +
		`xmlns:mc="http://schemas.openxmlformats.org/markup-compatibility/2006" ` +
		`xmlns:wps="http://schemas.microsoft.com/office/word/2010/wordprocessingShape" ` +
		`xmlns:v="urn:schemas-microsoft-com:vml" ` +
		`xmlns:o="urn:schemas-microsoft-com:office:office"><w:body>` +
		b.body.String() +
		fmt.Sprintf(`<w:sectPr><w:pgSz w:w="11906" w:h="16838"/>`+
			`<w:pgMar w:top="%d" w:right="%d" w:bottom="%d" w:left="%d" w:header="0" w:footer="0" w:gutter="0"/>`+
			`</w:sectPr>`, tw, tw, tw, tw) +
		`</w:body></w:document>`
}

const docxStylesXML = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` +
	`<w:styles xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">` +
	`<w:docDefaults>` +
	`<w:rPrDefault><w:rPr><w:rFonts w:ascii="Calibri" w:hAnsi="Calibri" w:eastAsia="Microsoft YaHei" w:cs="Calibri"/><w:sz w:val="22"/><w:szCs w:val="22"/></w:rPr></w:rPrDefault>` +
	`<w:pPrDefault><w:pPr><w:spacing w:before="0" w:after="0" w:line="240" w:lineRule="auto"/></w:pPr></w:pPrDefault>` +
	`</w:docDefaults>` +
	`<w:style w:type="paragraph" w:default="1" w:styleId="Normal"><w:name w:val="Normal"/><w:qFormat/></w:style>` +
	`</w:styles>`

func (b *docxBuilder) save(path string, marginCm float64) error {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)

	writeFile := func(name, content string) error {
		w, err := zw.Create(name)
		if err != nil {
			return err
		}
		_, err = w.Write([]byte(content))
		return err
	}

	// [Content_Types].xml
	usedExts := make(map[string]bool)
	for _, m := range b.media {
		ext := m.name[strings.LastIndex(m.name, ".")+1:]
		usedExts[ext] = true
	}
	var exts []string
	for ext := range usedExts {
		exts = append(exts, ext)
	}
	sort.Strings(exts)
	var ct strings.Builder
	ct.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>`)
	ct.WriteString(`<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">`)
	ct.WriteString(`<Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>`)
	ct.WriteString(`<Default Extension="xml" ContentType="application/xml"/>`)
	for _, ext := range exts {
		ct.WriteString(fmt.Sprintf(`<Default Extension="%s" ContentType="%s"/>`, ext, docxImageContentTypes[ext]))
	}
	ct.WriteString(`<Override PartName="/word/document.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"/>`)
	ct.WriteString(`<Override PartName="/word/styles.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.styles+xml"/>`)
	ct.WriteString(`</Types>`)
	if err := writeFile("[Content_Types].xml", ct.String()); err != nil {
		return err
	}

	if err := writeFile("_rels/.rels",
		`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>`+
			`<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">`+
			`<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="word/document.xml"/>`+
			`</Relationships>`); err != nil {
		return err
	}

	if err := writeFile("word/document.xml", b.documentXML(marginCm)); err != nil {
		return err
	}

	var rels strings.Builder
	rels.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>`)
	rels.WriteString(`<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">`)
	rels.WriteString(`<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/styles" Target="styles.xml"/>`)
	for _, m := range b.media {
		rels.WriteString(fmt.Sprintf(`<Relationship Id="%s" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/image" Target="media/%s"/>`, m.rId, m.name))
	}
	rels.WriteString(`</Relationships>`)
	if err := writeFile("word/_rels/document.xml.rels", rels.String()); err != nil {
		return err
	}

	if err := writeFile("word/styles.xml", docxStylesXML); err != nil {
		return err
	}

	for _, m := range b.media {
		w, err := zw.Create("word/media/" + m.name)
		if err != nil {
			return err
		}
		if _, err := w.Write(m.data); err != nil {
			return err
		}
	}

	if err := zw.Close(); err != nil {
		return err
	}
	return os.WriteFile(path, buf.Bytes(), 0o644)
}
