package main

import (
	"bytes"
	"errors"
	"fmt"
	"image/jpeg"
	"os"
	"strconv"
	"strings"
)

const (
	a4WidthPt  = A4Width * cmToPt
	a4HeightPt = A4Height * cmToPt
)

// pdfBuilder 手写 PDF：图片用 JPEG(DCTDecode) 直接嵌入，背面名称用内置 STSong-Light 字体。
type pdfBuilder struct {
	objects   [][]byte
	catalogID int
}

func (p *pdfBuilder) add(body []byte) int {
	p.objects = append(p.objects, body)
	return len(p.objects)
}

func (p *pdfBuilder) reserve() int {
	p.objects = append(p.objects, nil)
	return len(p.objects)
}

func (p *pdfBuilder) set(id int, body []byte) {
	p.objects[id-1] = body
}

func (p *pdfBuilder) addStreamObj(dict string, data []byte) int {
	var b bytes.Buffer
	b.WriteString(dict)
	b.WriteString("\nstream\n")
	b.Write(data)
	b.WriteString("\nendstream")
	return p.add(b.Bytes())
}

func (p *pdfBuilder) writeTo(path string) error {
	var buf bytes.Buffer
	buf.WriteString("%PDF-1.4\n%\xE2\xE3\xCF\xD3\n")
	offsets := make([]int, len(p.objects))
	for i, body := range p.objects {
		offsets[i] = buf.Len()
		fmt.Fprintf(&buf, "%d 0 obj\n", i+1)
		buf.Write(body)
		buf.WriteString("\nendobj\n")
	}
	xrefPos := buf.Len()
	fmt.Fprintf(&buf, "xref\n0 %d\n", len(p.objects)+1)
	buf.WriteString("0000000000 65535 f \n")
	for _, off := range offsets {
		fmt.Fprintf(&buf, "%010d 00000 n \n", off)
	}
	fmt.Fprintf(&buf, "trailer\n<< /Size %d /Root %d 0 R >>\nstartxref\n%d\n%%%%EOF\n",
		len(p.objects)+1, p.catalogID, xrefPos)
	return os.WriteFile(path, buf.Bytes(), 0o644)
}

func fmtF(v float64) string {
	return strconv.FormatFloat(v, 'f', 2, 64)
}

func pdfHexString(text string) string {
	var sb strings.Builder
	for _, r := range text {
		if r > 0xFFFF {
			r = '?'
		}
		fmt.Fprintf(&sb, "%04X", uint16(r))
	}
	return "<" + sb.String() + ">"
}

// pdfTextWidth 与 PDF 里 /W [1 95 500] 的设置保持一致：ASCII 半角 0.5em，其余 1em。
func pdfTextWidth(text string, size float64) float64 {
	w := 0.0
	for _, r := range text {
		if r > 0x2E80 {
			w += size
		} else {
			w += size * 0.5
		}
	}
	return w
}

func wrapPDFText(text string, size, maxWidth float64) []string {
	if text == "" {
		return []string{""}
	}
	var lines []string
	line := ""
	lineW := 0.0
	for _, r := range text {
		cw := size * 0.5
		if r > 0x2E80 {
			cw = size
		}
		if line == "" || lineW+cw <= maxWidth {
			line += string(r)
			lineW += cw
		} else {
			lines = append(lines, line)
			line = string(r)
			lineW = cw
		}
	}
	if line != "" {
		lines = append(lines, line)
	}
	return lines
}

func buildBackPageContent(pageContent []Placement, marginCm float64, mirror bool) string {
	var sb strings.Builder
	sb.WriteString("0.45 0.48 0.52 rg\n")
	for _, bb := range computeBackLayout(pageContent, marginCm, mirror) {
		text := backNameText(bb.Item)
		if text == "" {
			continue
		}
		size := backFontPt(bb.Width, bb.Height, text)
		x := (bb.Left + marginCm) * cmToPt
		yTop := (bb.Top + marginCm) * cmToPt
		boxW := bb.Width * cmToPt
		boxH := bb.Height * cmToPt

		lines := wrapPDFText(text, size, boxW*0.92)
		lineH := size * 1.25
		totalH := lineH * float64(len(lines))
		baseline := a4HeightPt - yTop - (boxH-totalH)/2 - size*0.9

		fmt.Fprintf(&sb, "BT\n/F1 %s Tf\n", fmtF(size))
		for _, line := range lines {
			lineW := pdfTextWidth(line, size)
			tx := x + (boxW-lineW)/2
			fmt.Fprintf(&sb, "1 0 0 1 %s %s Tm\n%s Tj\n", fmtF(tx), fmtF(baseline), pdfHexString(line))
			baseline -= lineH
		}
		sb.WriteString("ET\n")
	}
	return sb.String()
}

func preparePDFImage(path string, rotated bool) ([]byte, int, int, error) {
	img, err := decodeImage(path)
	if err != nil {
		return nil, 0, 0, err
	}
	rgba := toRGBA(img)
	if rotated {
		rgba = rotateCW90(rgba)
	}
	flat := flattenOnWhite(rgba)
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, flat, &jpeg.Options{Quality: 92}); err != nil {
		return nil, 0, 0, err
	}
	return buf.Bytes(), flat.Bounds().Dx(), flat.Bounds().Dy(), nil
}

func writePDF(items []*ImageItem, pdfPath string, opt ExportOptions, progress func(int)) error {
	pages := packImagesToPages(items, true, opt.AllowRotation, opt.MarginCm)
	if len(pages) == 0 {
		return errors.New("没有可导出的内容")
	}
	p := &pdfBuilder{}

	// 与原 reportlab 版一致的 CID 字体：不嵌入字体文件，PDF 阅读器用内置宋体替代。
	descID := p.add([]byte(`<< /Type /FontDescriptor /FontName /STSong-Light /Flags 4 /FontBBox [-25 -254 1000 880] /ItalicAngle 0 /Ascent 880 /Descent -120 /CapHeight 880 /StemV 58 >>`))
	cidID := p.add([]byte(fmt.Sprintf(
		`<< /Type /Font /Subtype /CIDFontType0 /BaseFont /STSong-Light /CIDSystemInfo << /Registry (Adobe) /Ordering (GB1) /Supplement 2 >> /FontDescriptor %d 0 R /DW 1000 /W [1 95 500] >>`, descID)))
	fontID := p.add([]byte(fmt.Sprintf(
		`<< /Type /Font /Subtype /Type0 /BaseFont /STSong-Light /Encoding /UniGB-UCS2-H /DescendantFonts [%d 0 R] >>`, cidID)))
	pagesID := p.reserve()

	var pageIDs []int
	total := len(items)
	if total < 1 {
		total = 1
	}
	done := 0
	borderPt := ImageBorder * cmToPt
	if borderPt < 0.5 {
		borderPt = 0.5
	}

	for _, pageContent := range pages {
		var content strings.Builder
		var xobjNames []string
		var xobjIDs []int

		for _, pl := range pageContent {
			wCm, hCm := itemPlacedSize(pl.Item, pl.Rotated)
			x := (pl.Left + ImageBorder + opt.MarginCm) * cmToPt
			yTop := (pl.Top + ImageBorder + opt.MarginCm) * cmToPt
			wPt := wCm * cmToPt
			hPt := hCm * cmToPt
			y := a4HeightPt - yTop - hPt

			jpegBytes, pxW, pxH, err := preparePDFImage(pl.Item.Path, pl.Rotated)
			if err == nil && len(jpegBytes) > 0 {
				imgID := p.addStreamObj(fmt.Sprintf(
					`<< /Type /XObject /Subtype /Image /Width %d /Height %d /ColorSpace /DeviceRGB /BitsPerComponent 8 /Filter /DCTDecode /Length %d >>`,
					pxW, pxH, len(jpegBytes)), jpegBytes)
				name := fmt.Sprintf("Im%d", len(xobjNames)+1)
				xobjNames = append(xobjNames, name)
				xobjIDs = append(xobjIDs, imgID)
				fmt.Fprintf(&content, "q\n%s 0 0 %s %s %s cm\n/%s Do\nQ\n",
					fmtF(wPt), fmtF(hPt), fmtF(x), fmtF(y), name)
			} else {
				// 解码失败时画蓝块（与原 PDF 导出兜底一致）
				fmt.Fprintf(&content, "0.29 0.56 0.85 rg\n%s %s %s %s re f\n0 0 0 rg\n",
					fmtF(x), fmtF(y), fmtF(wPt), fmtF(hPt))
			}
			fmt.Fprintf(&content, "0 0 0 RG\n%s w\n%s %s %s %s re S\n",
				fmtF(borderPt), fmtF(x-borderPt), fmtF(y-borderPt), fmtF(wPt+2*borderPt), fmtF(hPt+2*borderPt))

			done++
			if progress != nil {
				progress(done * 100 / total)
			}
		}

		contentID := p.addStreamObj(fmt.Sprintf(`<< /Length %d >>`, content.Len()), []byte(content.String()))
		var resources string
		if len(xobjNames) > 0 {
			var xo strings.Builder
			for i, name := range xobjNames {
				fmt.Fprintf(&xo, "/%s %d 0 R ", name, xobjIDs[i])
			}
			resources = fmt.Sprintf(`/Resources << /XObject << %s>> >>`, xo.String())
		} else {
			resources = `/Resources << >>`
		}
		pageBody := fmt.Sprintf(`<< /Type /Page /Parent %d 0 R /MediaBox [0 0 %s %s] %s /Contents %d 0 R >>`,
			pagesID, fmtF(a4WidthPt), fmtF(a4HeightPt), resources, contentID)
		pageIDs = append(pageIDs, p.add([]byte(pageBody)))

		if opt.DuplexPrint {
			backContent := buildBackPageContent(pageContent, opt.MarginCm, opt.MirrorBack)
			backContentID := p.addStreamObj(fmt.Sprintf(`<< /Length %d >>`, len(backContent)), []byte(backContent))
			backBody := fmt.Sprintf(`<< /Type /Page /Parent %d 0 R /MediaBox [0 0 %s %s] /Resources << /Font << /F1 %d 0 R >> >> /Contents %d 0 R >>`,
				pagesID, fmtF(a4WidthPt), fmtF(a4HeightPt), fontID, backContentID)
			pageIDs = append(pageIDs, p.add([]byte(backBody)))
		}
	}

	var kids strings.Builder
	for _, id := range pageIDs {
		fmt.Fprintf(&kids, "%d 0 R ", id)
	}
	p.set(pagesID, []byte(fmt.Sprintf(`<< /Type /Pages /Kids [%s] /Count %d >>`, kids.String(), len(pageIDs))))
	p.catalogID = p.add([]byte(fmt.Sprintf(`<< /Type /Catalog /Pages %d 0 R >>`, pagesID)))
	return p.writeTo(pdfPath)
}
