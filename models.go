package main

import (
	"image"
	"math"
	"os"
	"path/filepath"

	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"

	_ "golang.org/x/image/bmp"
	_ "golang.org/x/image/tiff"
	_ "golang.org/x/image/webp"
)

const (
	A4Width         = 21.0
	A4Height        = 29.7
	ImageBorder     = 0.02
	DefaultMarginCm = 0.6
	DefaultMaxWidth = 14.75
	MinWidthCm      = 1.0
	// 原「倍数 4 ~ 20」对应的物理高度范围（0.686cm × 倍数）
	MinHeightCm = 2.74
	MaxHeightCm = 13.72

	imageDPI = 96.0
	pxPerCm  = imageDPI / 2.54
)

func getContentWidth(marginCm float64) float64 {
	return A4Width - 2*marginCm
}

func getContentHeight(marginCm float64) float64 {
	return A4Height - 2*marginCm
}

func truncTwo(v float64) float64 {
	return math.Trunc(v*100) / 100
}

func roundTwo(v float64) float64 {
	return math.Round(v*100) / 100
}

func clampFloat(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// ImageItem 是一张待排版图片的尺寸信息，高度直接以厘米表示。
type ImageItem struct {
	Path        string
	Top         float64
	MaxWidth    float64
	OrigW       int
	OrigH       int
	WidthCm     float64
	RawHeightCm float64
	HeightCm    float64
}

func NewImageItem(path string, maxWidth float64) *ImageItem {
	item := &ImageItem{Path: path, MaxWidth: maxWidth}
	item.loadOriginalSize()
	item.calculateDimensions()
	return item
}

func (it *ImageItem) loadOriginalSize() {
	f, err := os.Open(it.Path)
	if err != nil {
		it.OrigW, it.OrigH = 100, 100
		return
	}
	defer f.Close()
	cfg, _, err := image.DecodeConfig(f)
	if err != nil || cfg.Width <= 0 || cfg.Height <= 0 {
		it.OrigW, it.OrigH = 100, 100
		return
	}
	it.OrigW, it.OrigH = cfg.Width, cfg.Height
}

func (it *ImageItem) calculateDimensions() {
	origWcm := float64(it.OrigW) / pxPerCm
	origHcm := float64(it.OrigH) / pxPerCm
	var rawHeight float64
	if origWcm > it.MaxWidth {
		scale := it.MaxWidth / origWcm
		it.WidthCm = it.MaxWidth
		rawHeight = origHcm * scale
	} else {
		it.WidthCm = origWcm
		rawHeight = origHcm
	}
	it.WidthCm = truncTwo(it.WidthCm)
	it.RawHeightCm = truncTwo(rawHeight)
	it.HeightCm = clampFloat(it.RawHeightCm, MinHeightCm, MaxHeightCm)
}

func (it *ImageItem) SetWidth(v float64) {
	if v <= 0 {
		return
	}
	if v > it.MaxWidth {
		v = it.MaxWidth
	}
	it.WidthCm = roundTwo(v)
}

func (it *ImageItem) SetHeight(v float64) {
	it.HeightCm = roundTwo(clampFloat(v, MinHeightCm, MaxHeightCm))
}

func (it *ImageItem) Copy() *ImageItem {
	c := *it
	return &c
}

func (it *ImageItem) Name() string {
	return filepath.Base(it.Path)
}

func (it *ImageItem) ActualHeight() float64 {
	return it.HeightCm
}
