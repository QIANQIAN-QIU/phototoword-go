package main

import (
	"bytes"
	"errors"
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"strings"
)

// ExportOptions 是导出 Word / PDF 共用的排版选项。
type ExportOptions struct {
	AllowRotation bool
	MarginCm      float64
	DuplexPrint   bool
	MirrorBack    bool
}

// prepareDocxImage 返回要嵌入 docx 的图片字节和扩展名。
// 未旋转时直接使用原文件字节（与原 python-docx 版一致）；旋转或 webp 时重新编码为 PNG。
func prepareDocxImage(path string, rotated bool) ([]byte, string, error) {
	if rotated {
		img, err := decodeImage(path)
		if err != nil {
			return nil, "", err
		}
		flat := flattenOnWhite(rotateCW90(toRGBA(img)))
		var buf bytes.Buffer
		if err := png.Encode(&buf, flat); err != nil {
			return nil, "", err
		}
		return buf.Bytes(), "png", nil
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, "", err
	}
	switch strings.ToLower(filepath.Ext(path)) {
	case ".jpg", ".jpeg":
		return raw, "jpeg", nil
	case ".png":
		return raw, "png", nil
	case ".gif":
		return raw, "gif", nil
	case ".bmp":
		return raw, "bmp", nil
	case ".tif", ".tiff":
		return raw, "tiff", nil
	}
	// webp 等格式 Word 兼容性差，转成 PNG
	img, err := decodeImage(path)
	if err != nil {
		return nil, "", err
	}
	flat := flattenOnWhite(toRGBA(img))
	var buf bytes.Buffer
	if err := png.Encode(&buf, flat); err != nil {
		return nil, "", err
	}
	return buf.Bytes(), "png", nil
}

func exportDocx(items []*ImageItem, outputPath string, opt ExportOptions, progress func(int)) (string, error) {
	pages := packImagesToPages(items, true, opt.AllowRotation, opt.MarginCm)
	if len(pages) == 0 {
		return "", errors.New("没有可导出的内容")
	}
	b := newDocxBuilder()
	total := len(items)
	if total < 1 {
		total = 1
	}
	processed := 0

	for pageIdx, pageContent := range pages {
		if pageIdx > 0 {
			b.addPageBreak()
		}
		for _, pl := range pageContent {
			useWidth, useHeight := itemPlacedSize(pl.Item, pl.Rotated)
			data, ext, err := prepareDocxImage(pl.Item.Path, pl.Rotated)
			if err != nil {
				return "", fmt.Errorf("读取图片失败 %s：%w", pl.Item.Name(), err)
			}
			b.addFloatingPicture(data, ext, useWidth, useHeight,
				pl.Top+ImageBorder, pl.Left+ImageBorder, opt.MarginCm, ImageBorder, pl.Item.Name())
			processed++
			if progress != nil {
				progress(processed * 100 / total)
			}
		}
		if opt.DuplexPrint {
			b.addPageBreak()
			for _, bb := range computeBackLayout(pageContent, opt.MarginCm, opt.MirrorBack) {
				text := backNameText(bb.Item)
				b.addFloatingTextbox(text, bb.Width, bb.Height, bb.Top, bb.Left, opt.MarginCm,
					backFontPt(bb.Width, bb.Height, text), backTextCol)
			}
		}
	}

	if err := b.save(outputPath, opt.MarginCm); err != nil {
		return "", err
	}
	message := "Word 已保存：" + outputPath
	if opt.DuplexPrint {
		message += fmt.Sprintf("（正面 %d 页 / 双面共 %d 页）", len(pages), len(pages)*2)
	}
	return message, nil
}

func exportPDF(items []*ImageItem, pdfPath string, opt ExportOptions, progress func(int)) (string, error) {
	if err := writePDF(items, pdfPath, opt, progress); err != nil {
		return "", err
	}
	pages := packImagesToPages(items, true, opt.AllowRotation, opt.MarginCm)
	message := "PDF 已保存：" + pdfPath
	if opt.DuplexPrint {
		message += fmt.Sprintf("（正面 %d 页 / 双面共 %d 页）", len(pages), len(pages)*2)
	}
	return message, nil
}
