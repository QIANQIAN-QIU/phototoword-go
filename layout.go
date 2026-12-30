package main

import (
	"math"
	"sort"
	"strings"
)

// Placement 是图片在一页内容区中的落位（坐标原点在页边距内侧，单位 cm）。
type Placement struct {
	Item    *ImageItem
	Left    float64
	Top     float64
	Rotated bool
}

// BackBlock 是双面打印时背面名称文本框的落位。
type BackBlock struct {
	Item   *ImageItem
	Left   float64
	Top    float64
	Width  float64
	Height float64
}

type freeRect struct {
	X, Y, W, H float64
}

// packImagesToPages 用 MaxRects 算法把图片排到若干页 A4 内容区里。
func packImagesToPages(items []*ImageItem, sortByHeight, allowRotation bool, marginCm float64) [][]Placement {
	if len(items) == 0 {
		return nil
	}
	contentW := getContentWidth(marginCm)
	contentH := getContentHeight(marginCm)

	remaining := make([]*ImageItem, len(items))
	copy(remaining, items)
	if sortByHeight {
		sort.SliceStable(remaining, func(i, j int) bool {
			a := math.Max(remaining[i].ActualHeight(), remaining[i].WidthCm)
			b := math.Max(remaining[j].ActualHeight(), remaining[j].WidthCm)
			return a > b
		})
	}

	var pages [][]Placement
	for len(remaining) > 0 {
		var pageContent []Placement
		freeRects := []freeRect{{0, 0, contentW, contentH}}
		var notPlaced []*ImageItem

		for _, item := range remaining {
			best, ok := findBestFit(freeRects, item, allowRotation)
			if ok {
				pageContent = append(pageContent, Placement{
					Item:    item,
					Left:    best.left,
					Top:     best.top,
					Rotated: best.rotated,
				})
				freeRects = splitFreeRects(freeRects, best.left, best.top, best.w, best.h)
				freeRects = pruneFreeRects(freeRects)
			} else {
				notPlaced = append(notPlaced, item)
			}
		}

		if len(pageContent) == 0 && len(remaining) > 0 {
			item := remaining[0]
			pageContent = append(pageContent, Placement{Item: item, Left: 0, Top: 0, Rotated: false})
			notPlaced = append([]*ImageItem(nil), remaining[1:]...)
		}

		if len(pageContent) > 0 {
			pages = append(pages, pageContent)
		}
		remaining = notPlaced
	}
	return pages
}

type fitResult struct {
	left, top float64
	rotated   bool
	w, h      float64
}

func findBestFit(freeRects []freeRect, item *ImageItem, allowRotation bool) (fitResult, bool) {
	type candidate struct {
		w, h    float64
		rotated bool
	}
	origW, origH := item.WidthCm, item.ActualHeight()
	candidates := []candidate{{origW + ImageBorder, origH + ImageBorder, false}}
	if allowRotation {
		candidates = append(candidates, candidate{origH + ImageBorder, origW + ImageBorder, true})
	}

	var best fitResult
	found := false
	bestScore1 := math.Inf(1)
	bestScore2 := math.Inf(1)

	for _, c := range candidates {
		for _, fr := range freeRects {
			if c.w <= fr.W && c.h <= fr.H {
				shortSide := math.Min(fr.W-c.w, fr.H-c.h)
				longSide := math.Max(fr.W-c.w, fr.H-c.h)
				if shortSide < bestScore1 || (shortSide == bestScore1 && longSide < bestScore2) {
					bestScore1 = shortSide
					bestScore2 = longSide
					best = fitResult{left: fr.X, top: fr.Y, rotated: c.rotated, w: c.w, h: c.h}
					found = true
				}
			}
		}
	}
	return best, found
}

func splitFreeRects(freeRects []freeRect, left, top, width, height float64) []freeRect {
	right := left + width
	bottom := top + height
	newRects := make([]freeRect, 0, len(freeRects)+2)

	for _, fr := range freeRects {
		frRight := fr.X + fr.W
		frBottom := fr.Y + fr.H
		if right <= fr.X || left >= frRight || bottom <= fr.Y || top >= frBottom {
			newRects = append(newRects, fr)
			continue
		}
		if fr.X < left {
			newRects = append(newRects, freeRect{fr.X, fr.Y, left - fr.X, fr.H})
		}
		if right < frRight {
			newRects = append(newRects, freeRect{right, fr.Y, frRight - right, fr.H})
		}
		if fr.Y < top {
			newRects = append(newRects, freeRect{fr.X, fr.Y, fr.W, top - fr.Y})
		}
		if bottom < frBottom {
			newRects = append(newRects, freeRect{fr.X, bottom, fr.W, frBottom - bottom})
		}
	}
	return newRects
}

func pruneFreeRects(freeRects []freeRect) []freeRect {
	pruned := make([]freeRect, 0, len(freeRects))
	for i, a := range freeRects {
		contained := false
		for j, b := range freeRects {
			if i == j {
				continue
			}
			if a.X >= b.X && a.Y >= b.Y && a.X+a.W <= b.X+b.W && a.Y+a.H <= b.Y+b.H {
				contained = true
				break
			}
		}
		if !contained {
			pruned = append(pruned, a)
		}
	}
	return pruned
}

// itemPlacedSize 返回图片在页面上的实际占位尺寸 (宽, 高)，单位 cm。
func itemPlacedSize(item *ImageItem, rotated bool) (float64, float64) {
	if rotated {
		return item.ActualHeight(), item.WidthCm
	}
	return item.WidthCm, item.ActualHeight()
}

// computeBackLayout 计算某一页「背面」的名称文本块（内容区坐标）。
// mirror=true 时按长边翻转做左右镜像，背面名称正好落在正面照片背后。
func computeBackLayout(pageContent []Placement, marginCm float64, mirror bool) []BackBlock {
	contentW := getContentWidth(marginCm)
	blocks := make([]BackBlock, 0, len(pageContent))
	for _, pl := range pageContent {
		widthCm, heightCm := itemPlacedSize(pl.Item, pl.Rotated)
		left := pl.Left + ImageBorder
		top := pl.Top + ImageBorder
		if mirror {
			left = contentW - left - widthCm
		}
		blocks = append(blocks, BackBlock{
			Item:   pl.Item,
			Left:   left,
			Top:    top,
			Width:  widthCm,
			Height: heightCm,
		})
	}
	return blocks
}

// backNameText 返回背面显示的名称（去掉扩展名，保留原始文件名主干）。
func backNameText(item *ImageItem) string {
	name := item.Name()
	ext := filepathExt(name)
	return strings.TrimSuffix(name, ext)
}

func filepathExt(name string) string {
	for i := len(name) - 1; i >= 0; i-- {
		if name[i] == '.' {
			return name[i:]
		}
	}
	return ""
}

// textEmWidth 估算字符串宽度（以字号 em 为单位）：中日韩字符按 1em，其余按 0.55em。
func textEmWidth(text string) float64 {
	width := 0.0
	for _, r := range text {
		if r > 0x2E80 {
			width += 1.0
		} else {
			width += 0.55
		}
	}
	if width < 1.0 {
		width = 1.0
	}
	return width
}

// backFontPt 按文本块尺寸和名称宽度估算字号（pt）。
func backFontPt(widthCm, heightCm float64, text string) float64 {
	if widthCm <= 0 || heightCm <= 0 {
		return 8.0
	}
	byWidth := (widthCm * 0.90) / (textEmWidth(text) * 0.0353)
	byHeight := math.Min(widthCm, heightCm) * 3.0
	return math.Max(5.5, math.Min(13.0, math.Min(byWidth, byHeight)))
}
