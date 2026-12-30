package main

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
	"image/draw"
	"image/jpeg"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
)

var imageExts = map[string]bool{
	".jpg":  true,
	".jpeg": true,
	".png":  true,
	".bmp":  true,
	".gif":  true,
	".tiff": true,
	".webp": true,
}

// scanFolder 扫描文件夹里的图片（不递归），按路径忽略大小写排序。
func scanFolder(folder string) []string {
	entries, err := os.ReadDir(folder)
	if err != nil {
		return nil
	}
	var files []string
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		if imageExts[strings.ToLower(filepath.Ext(e.Name()))] {
			files = append(files, filepath.Join(folder, e.Name()))
		}
	}
	sort.Slice(files, func(i, j int) bool {
		return strings.ToLower(files[i]) < strings.ToLower(files[j])
	})
	return files
}

func loadImageItems(folder string, maxWidth float64) []*ImageItem {
	files := scanFolder(folder)
	items := make([]*ImageItem, 0, len(files))
	for _, path := range files {
		items = append(items, NewImageItem(path, maxWidth))
	}
	return items
}

func decodeImage(path string) (image.Image, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	img, _, err := image.Decode(f)
	return img, err
}

// toRGBA 把任意图片转成 alpha 预乘的 RGBA。
func toRGBA(img image.Image) *image.RGBA {
	b := img.Bounds()
	dst := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(dst, dst.Bounds(), img, b.Min, draw.Src)
	return dst
}

// flattenOnWhite 把图片铺到白底上并返回不透明 RGBA。
func flattenOnWhite(src *image.RGBA) *image.RGBA {
	b := src.Bounds()
	dst := image.NewRGBA(b)
	draw.Draw(dst, b, image.White, image.Point{}, draw.Src)
	draw.Draw(dst, b, src, b.Min, draw.Over)
	return dst
}

// rotateCW90 顺时针旋转 90°（等价于 PIL 的 rotate(-90, expand=True)）。
func rotateCW90(src *image.RGBA) *image.RGBA {
	sw := src.Bounds().Dx()
	sh := src.Bounds().Dy()
	dst := image.NewRGBA(image.Rect(0, 0, sh, sw))
	for y := 0; y < sh; y++ {
		srow := src.Pix[y*src.Stride:]
		for x := 0; x < sw; x++ {
			nx := sh - 1 - y
			ny := x
			si := x * 4
			di := ny*dst.Stride + nx*4
			dst.Pix[di] = srow[si]
			dst.Pix[di+1] = srow[si+1]
			dst.Pix[di+2] = srow[si+2]
			dst.Pix[di+3] = srow[si+3]
		}
	}
	return dst
}

// downscaleArea 按面积平均缩放到目标尺寸，并顺便把结果铺到白底上（不透明）。
func downscaleArea(src *image.RGBA, dstW, dstH int) *image.RGBA {
	if dstW < 1 {
		dstW = 1
	}
	if dstH < 1 {
		dstH = 1
	}
	sw := src.Bounds().Dx()
	sh := src.Bounds().Dy()
	dst := image.NewRGBA(image.Rect(0, 0, dstW, dstH))
	for dy := 0; dy < dstH; dy++ {
		y0 := dy * sh / dstH
		y1 := (dy + 1) * sh / dstH
		if y1 <= y0 {
			y1 = y0 + 1
		}
		if y1 > sh {
			y1 = sh
		}
		for dx := 0; dx < dstW; dx++ {
			x0 := dx * sw / dstW
			x1 := (dx + 1) * sw / dstW
			if x1 <= x0 {
				x1 = x0 + 1
			}
			if x1 > sw {
				x1 = sw
			}
			var r, g, b, a, n uint64
			for y := y0; y < y1; y++ {
				row := src.Pix[y*src.Stride:]
				for x := x0; x < x1; x++ {
					i := x * 4
					r += uint64(row[i])
					g += uint64(row[i+1])
					b += uint64(row[i+2])
					a += uint64(row[i+3])
					n++
				}
			}
			if n == 0 {
				continue
			}
			rv := float64(r) / float64(n)
			gv := float64(g) / float64(n)
			bv := float64(b) / float64(n)
			av := float64(a) / float64(n)
			// RGBA 是预乘 alpha：铺到白底 = 预乘色 + (255 - alpha)
			o := dy*dst.Stride + dx*4
			dst.Pix[o] = clampByte(rv + 255 - av)
			dst.Pix[o+1] = clampByte(gv + 255 - av)
			dst.Pix[o+2] = clampByte(bv + 255 - av)
			dst.Pix[o+3] = 255
		}
	}
	return dst
}

func clampByte(v float64) uint8 {
	if v < 0 {
		return 0
	}
	if v > 255 {
		return 255
	}
	return uint8(math.Round(v))
}

const (
	masterMaxSide   = 640
	previewPxPerCm  = 24.0
	maxMasterEntries = 300
	maxThumbEntries  = 900
)

// previewCache 缓存预览用的母图（最长边 640）和缩略图 data URL。
type previewCache struct {
	mu      sync.Mutex
	masters map[string]*image.RGBA
	thumbs  map[string]string
}

func newPreviewCache() *previewCache {
	return &previewCache{
		masters: make(map[string]*image.RGBA),
		thumbs:  make(map[string]string),
	}
}

func (c *previewCache) master(path string) (*image.RGBA, error) {
	c.mu.Lock()
	if m, ok := c.masters[path]; ok {
		c.mu.Unlock()
		return m, nil
	}
	c.mu.Unlock()

	img, err := decodeImage(path)
	if err != nil {
		return nil, err
	}
	rgba := toRGBA(img)
	w := rgba.Bounds().Dx()
	h := rgba.Bounds().Dy()
	maxSide := w
	if h > maxSide {
		maxSide = h
	}
	if maxSide > masterMaxSide {
		scale := float64(masterMaxSide) / float64(maxSide)
		nw := int(math.Round(float64(w) * scale))
		nh := int(math.Round(float64(h) * scale))
		rgba = downscaleArea(rgba, nw, nh)
	} else {
		rgba = flattenOnWhite(rgba)
	}

	c.mu.Lock()
	if len(c.masters) >= maxMasterEntries {
		c.masters = make(map[string]*image.RGBA)
	}
	c.masters[path] = rgba
	c.mu.Unlock()
	return rgba, nil
}

// thumb 返回指定像素尺寸的缩略图 data URL（JPEG）。
func (c *previewCache) thumb(path string, w, h int, rotated bool) string {
	if w < 1 {
		w = 1
	}
	if h < 1 {
		h = 1
	}
	if w > 1600 {
		w = 1600
	}
	if h > 1600 {
		h = 1600
	}
	key := fmt.Sprintf("%s|%d|%d|%t", path, w, h, rotated)
	c.mu.Lock()
	if s, ok := c.thumbs[key]; ok {
		c.mu.Unlock()
		return s
	}
	c.mu.Unlock()

	master, err := c.master(path)
	if err != nil {
		return ""
	}
	if rotated {
		master = rotateCW90(master)
	}
	thumb := downscaleArea(master, w, h)
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, thumb, &jpeg.Options{Quality: 82}); err != nil {
		return ""
	}
	data := "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(buf.Bytes())
	c.mu.Lock()
	if len(c.thumbs) >= maxThumbEntries {
		c.thumbs = make(map[string]string)
	}
	c.thumbs[key] = data
	c.mu.Unlock()
	return data
}
