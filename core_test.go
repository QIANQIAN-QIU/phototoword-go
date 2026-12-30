package main

import (
	"archive/zip"
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"io"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func writeTestImage(t *testing.T, dir, name string, w, h int) string {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetRGBA(x, y, color.RGBA{uint8(x * 255 / max(w, 1)), 120, uint8(y * 255 / max(h, 1)), 255})
		}
	}
	path := filepath.Join(dir, name)
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if strings.HasSuffix(strings.ToLower(name), ".jpg") {
		if err := jpeg.Encode(f, img, &jpeg.Options{Quality: 90}); err != nil {
			t.Fatal(err)
		}
	} else if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestDefaultDimensionsUseCentimeterHeight(t *testing.T) {
	dir := t.TempDir()
	p1 := writeTestImage(t, dir, "big.png", 960, 720)
	item := NewImageItem(p1, DefaultMaxWidth)
	if item.WidthCm != 14.75 {
		t.Fatalf("width = %v, want 14.75", item.WidthCm)
	}
	if item.HeightCm != 11.06 {
		t.Fatalf("height = %v, want 11.06", item.HeightCm)
	}

	p2 := writeTestImage(t, dir, "small.png", 200, 100)
	small := NewImageItem(p2, DefaultMaxWidth)
	if small.WidthCm != 5.29 {
		t.Fatalf("small width = %v, want 5.29", small.WidthCm)
	}
	if small.HeightCm != MinHeightCm {
		t.Fatalf("small height = %v, want clamped %v", small.HeightCm, MinHeightCm)
	}

	small.SetHeight(99)
	if small.HeightCm != MaxHeightCm {
		t.Fatalf("height after clamp = %v, want %v", small.HeightCm, MaxHeightCm)
	}
}

func TestPackImagesNoOverlapAndWithinContent(t *testing.T) {
	dir := t.TempDir()
	specs := []struct {
		name string
		w, h int
	}{
		{"1-6.png", 1920, 1080},
		{"2-5.png", 1200, 900},
		{"3-4.jpg", 800, 600},
		{"4-3.png", 400, 300},
		{"5-2.png", 300, 200},
		{"6-5.png", 500, 500},
		{"7-4.png", 360, 270},
	}
	var items []*ImageItem
	for _, s := range specs {
		p := writeTestImage(t, dir, s.name, s.w, s.h)
		items = append(items, NewImageItem(p, DefaultMaxWidth))
	}
	pages := packImagesToPages(items, true, true, DefaultMarginCm)
	total := 0
	contentW := getContentWidth(DefaultMarginCm)
	contentH := getContentHeight(DefaultMarginCm)
	for _, page := range pages {
		type rect struct{ x0, y0, x1, y1 float64 }
		var rects []rect
		for _, pl := range page {
			w, h := itemPlacedSize(pl.Item, pl.Rotated)
			r := rect{pl.Left, pl.Top, pl.Left + w + ImageBorder, pl.Top + h + ImageBorder}
			if r.x0 < -1e-9 || r.y0 < -1e-9 || r.x1 > contentW+1e-6 || r.y1 > contentH+1e-6 {
				t.Fatalf("placement out of content: %+v (content %v x %v)", r, contentW, contentH)
			}
			for _, other := range rects {
				if r.x0 < other.x1-1e-9 && other.x0 < r.x1-1e-9 && r.y0 < other.y1-1e-9 && other.y0 < r.y1-1e-9 {
					t.Fatalf("overlap: %+v vs %+v", r, other)
				}
			}
			rects = append(rects, r)
			total++
		}
	}
	if total != len(items) {
		t.Fatalf("placed %d items, want %d", total, len(items))
	}
}

func TestBackLayoutMirror(t *testing.T) {
	dir := t.TempDir()
	p := writeTestImage(t, dir, "a.png", 400, 300)
	item := NewImageItem(p, DefaultMaxWidth)
	item.SetWidth(4)
	item.SetHeight(3)
	pl := []Placement{{Item: item, Left: 0.5, Top: 1.0}}
	blocks := computeBackLayout(pl, DefaultMarginCm, true)
	if len(blocks) != 1 {
		t.Fatalf("blocks = %d", len(blocks))
	}
	b := blocks[0]
	wantLeft := getContentWidth(DefaultMarginCm) - (0.5 + ImageBorder) - 4
	if math.Abs(b.Left-wantLeft) > 1e-9 {
		t.Fatalf("mirrored left = %v, want %v", b.Left, wantLeft)
	}
	if math.Abs(b.Top-1.02) > 1e-9 {
		t.Fatalf("top = %v, want 1.02", b.Top)
	}
	if backNameText(item) != "a" {
		t.Fatalf("back name = %q", backNameText(item))
	}
}

func TestExportDocxAndPDF(t *testing.T) {
	dir := t.TempDir()
	names := []string{"8-3.png", "8-4.jpg", "8-5.png", "8-6.png"}
	var items []*ImageItem
	sizes := [][2]int{{480, 360}, {640, 480}, {300, 400}, {500, 500}}
	for i, name := range names {
		p := writeTestImage(t, dir, name, sizes[i][0], sizes[i][1])
		items = append(items, NewImageItem(p, DefaultMaxWidth))
	}

	docxPath := filepath.Join(dir, "out.docx")
	opt := ExportOptions{AllowRotation: true, MarginCm: DefaultMarginCm, DuplexPrint: true, MirrorBack: true}
	msg, err := exportDocx(items, docxPath, opt, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(msg, "双面共") {
		t.Fatalf("message = %q", msg)
	}
	checkDocx(t, docxPath, items, opt)

	pdfPath := filepath.Join(dir, "out.pdf")
	if _, err := exportPDF(items, pdfPath, opt, nil); err != nil {
		t.Fatal(err)
	}
	checkPDF(t, pdfPath, items, opt)
}

func checkDocx(t *testing.T, path string, items []*ImageItem, opt ExportOptions) {
	t.Helper()
	zr, err := zip.OpenReader(path)
	if err != nil {
		t.Fatal(err)
	}
	defer zr.Close()
	files := map[string][]byte{}
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(rc)
		rc.Close()
		if err != nil {
			t.Fatal(err)
		}
		files[f.Name] = data
	}
	for _, required := range []string{"[Content_Types].xml", "_rels/.rels", "word/document.xml", "word/_rels/document.xml.rels", "word/styles.xml"} {
		if _, ok := files[required]; !ok {
			t.Fatalf("docx missing %s", required)
		}
	}
	doc := string(files["word/document.xml"])
	pages := packImagesToPages(items, true, opt.AllowRotation, opt.MarginCm)
	wantAnchors := len(items) + len(items) // 正面图片 + 背面文本框
	if got := strings.Count(doc, "<wp:anchor "); got != wantAnchors {
		t.Fatalf("anchor count = %d, want %d", got, wantAnchors)
	}
	// AlternateContent 的 Choice + Fallback 各有一份 txbxContent
	if got := strings.Count(doc, "<w:txbxContent>"); got != len(items)*2 {
		t.Fatalf("txbxContent count = %d, want %d", got, len(items)*2)
	}
	wantBreaks := (len(pages)-1) + len(pages)
	if got := strings.Count(doc, `<w:br w:type="page"/>`); got != wantBreaks {
		t.Fatalf("page break count = %d, want %d", got, wantBreaks)
	}
	if !strings.Contains(doc, "8-3") {
		t.Fatalf("back name 8-3 not found in document.xml")
	}
	media := 0
	for name := range files {
		if strings.HasPrefix(name, "word/media/") {
			media++
		}
	}
	if media != len(items) {
		t.Fatalf("media count = %d, want %d", media, len(items))
	}
}

func checkPDF(t *testing.T, path string, items []*ImageItem, opt ExportOptions) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(data, []byte("%PDF-1.4")) {
		t.Fatalf("bad pdf header")
	}
	if !bytes.Contains(data, []byte("%%EOF")) {
		t.Fatalf("missing %%EOF")
	}
	pages := packImagesToPages(items, true, opt.AllowRotation, opt.MarginCm)
	wantPages := len(pages)
	if opt.DuplexPrint {
		wantPages *= 2
	}
	if got := bytes.Count(data, []byte("/Type /Page ")); got != wantPages {
		t.Fatalf("page count = %d, want %d", got, wantPages)
	}
	if !bytes.Contains(data, []byte("/BaseFont /STSong-Light")) {
		t.Fatalf("missing STSong-Light font")
	}
	// 双面时页面必须正反面交替：奇数页为图片页，偶数页为背面名称页
	if opt.DuplexPrint {
		kidsIdx := bytes.Index(data, []byte("/Kids ["))
		if kidsIdx < 0 {
			t.Fatalf("missing /Kids")
		}
		kidsLine := data[kidsIdx : kidsIdx+bytes.IndexByte(data[kidsIdx:], ']')]
		kidsLine = kidsLine[bytes.IndexByte(kidsLine, '[')+1:]
		parts := strings.Split(string(kidsLine), " 0 R")
		for i, part := range parts[:len(parts)-1] {
			fields := strings.Fields(part)
			idStr := fields[len(fields)-1]
			objNum, err := strconv.Atoi(idStr)
			if err != nil {
				t.Fatalf("bad kid id %q", idStr)
			}
			marker := []byte("/XObject")
			if i%2 == 1 {
				marker = []byte("/Font")
			}
			needle := []byte(strconv.Itoa(objNum) + " 0 obj\n")
			pos := bytes.Index(data, needle)
			if pos < 0 {
				t.Fatalf("kid object %d not found", objNum)
			}
			chunk := data[pos:min(pos+400, len(data))]
			if !bytes.Contains(chunk, marker) {
				t.Fatalf("page %d (obj %d) should contain %s", i+1, objNum, marker)
			}
		}
	}

	// 校验 startxref 和每个对象偏移
	idx := bytes.LastIndex(data, []byte("startxref"))
	if idx < 0 {
		t.Fatalf("missing startxref")
	}
	fields := strings.Fields(string(data[idx:]))
	if len(fields) < 2 {
		t.Fatalf("bad startxref")
	}
	xrefPos, err := strconv.Atoi(fields[1])
	if err != nil || xrefPos <= 0 || xrefPos >= len(data) {
		t.Fatalf("bad xref offset %q", fields[1])
	}
	if !bytes.HasPrefix(data[xrefPos:], []byte("xref")) {
		t.Fatalf("xref offset does not point to xref table")
	}
	// 逐个对象检查 "n 0 obj" 偏移
	xrefText := string(data[xrefPos:])
	lines := strings.Split(xrefText, "\n")
	for _, line := range lines[2:] {
		if strings.HasPrefix(line, "trailer") {
			break
		}
		if len(line) < 18 || !strings.HasSuffix(strings.TrimSpace(line), " n") {
			continue
		}
		off, err := strconv.Atoi(strings.TrimSpace(line)[:10])
		if err != nil {
			t.Fatalf("bad xref entry %q", line)
		}
		if off <= 0 || off >= len(data) || !bytes.Contains(data[off:min(off+20, len(data))], []byte(" obj")) {
			t.Fatalf("object offset %d invalid", off)
		}
	}
}

func TestAppFlowHeightRenameConfigAndExport(t *testing.T) {
	dir := t.TempDir()
	writeTestImage(t, dir, "10_20.png", 300, 200)
	writeTestImage(t, dir, "11.png", 240, 180)
	writeTestImage(t, dir, "8_3.5.png", 320, 240)
	writeTestImage(t, dir, "9_4.jpg", 360, 270)

	a := NewApp()
	a.folder = dir
	res := a.LoadImages()
	if !res.Success || len(res.State.Items) != 4 {
		t.Fatalf("load failed: %+v", res)
	}
	if res.State.Output != filepath.Join(dir, filepath.Base(dir)+".docx") {
		t.Fatalf("output = %q", res.State.Output)
	}

	res = a.RecognizeHeights()
	if !res.Success || !strings.Contains(res.Message, "2 张") {
		t.Fatalf("recognize = %+v", res)
	}
	heights := map[string]float64{}
	for _, it := range res.State.Items {
		heights[it.Name] = it.Height
	}
	if heights["8_3.5.png"] != 3.5 || heights["9_4.jpg"] != 4 {
		t.Fatalf("recognized heights = %v", heights)
	}

	res = a.ApplyHeight("7.55")
	if !res.Success || res.State.HeightInput != 7.55 {
		t.Fatalf("apply height = %+v", res)
	}
	for _, it := range res.State.Items {
		if it.Height != 7.55 {
			t.Fatalf("item %s height = %v", it.Name, it.Height)
		}
	}

	res = a.BumpHeight(0.5)
	if !res.Success || res.State.Items[res.State.SelectedIndex].Height != 8.05 {
		t.Fatalf("bump height = %+v", res)
	}

	res = a.EditItem(0, "6.5", "9.2")
	if !res.Success || res.State.Items[0].Width != 6.5 || res.State.Items[0].Height != 9.2 {
		t.Fatalf("edit item = %+v", res)
	}

	res = a.WriteBackNames(false)
	if !res.Confirm || res.ConfirmMessage == "" {
		t.Fatalf("expected confirm, got %+v", res)
	}
	res = a.WriteBackNames(true)
	if !res.Success {
		t.Fatalf("write back failed: %+v", res)
	}
	wantNames := []string{"10_9.2.png", "11_7.55.png", "8_7.55.png", "9_7.55.jpg"}
	for _, name := range wantNames {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			t.Fatalf("renamed file %s missing: %v", name, err)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "11.png")); err == nil {
		t.Fatalf("old file 11.png still exists")
	}

	res = a.SaveConfig()
	if !res.Success {
		t.Fatalf("save config failed: %+v", res)
	}
	b := NewApp()
	b.folder = dir
	res = b.LoadImages()
	if !res.Success || !strings.Contains(res.Message, "已套用上次保存的排版配置") {
		t.Fatalf("reload = %+v", res)
	}
	if res.State.Items[0].Height != 9.2 {
		t.Fatalf("config height not applied: %+v", res.State.Items[0])
	}

	// 双面开关与预览
	res = b.SetOption("duplex", true)
	if !res.Success || !res.State.Duplex || !res.State.ShowBack {
		t.Fatalf("duplex on = %+v", res)
	}
	preview := b.GetPreview()
	front, back := 0, 0
	for _, p := range preview.Pages {
		if p.Kind == "front" {
			front++
		} else if p.Kind == "back" {
			back++
		}
	}
	if front != res.State.Pages || back != res.State.Pages || front == 0 {
		t.Fatalf("preview pages front=%d back=%d state.pages=%d", front, back, res.State.Pages)
	}
	res = b.SetOption("duplex", false)
	if res.State.Duplex || res.State.ShowBack {
		t.Fatalf("duplex off = %+v", res)
	}

	// 相对路径导出：输出应落在图片文件夹内
	b.output = "result.docx"
	res = b.Export("docx")
	if !res.Success || !strings.Contains(res.Message, "Word 已保存") {
		t.Fatalf("export docx = %+v", res)
	}
	if _, err := os.Stat(filepath.Join(dir, "result.docx")); err != nil {
		t.Fatalf("docx not written: %v", err)
	}
	res = b.Export("pdf")
	if !res.Success {
		t.Fatalf("export pdf = %+v", res)
	}
	if _, err := os.Stat(filepath.Join(dir, "result.pdf")); err != nil {
		t.Fatalf("pdf not written: %v", err)
	}
}

// TestExportSample 用于人工核对：设置 PTW_SAMPLE_DIR / PTW_SAMPLE_OUT 后运行。
func TestExportSample(t *testing.T) {
	srcDir := os.Getenv("PTW_SAMPLE_DIR")
	outDir := os.Getenv("PTW_SAMPLE_OUT")
	if srcDir == "" || outDir == "" {
		t.Skip("set PTW_SAMPLE_DIR and PTW_SAMPLE_OUT to export samples")
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		t.Fatal(err)
	}
	items := loadImageItems(srcDir, DefaultMaxWidth)
	if len(items) == 0 {
		t.Fatalf("no images in %s", srcDir)
	}
	opt := ExportOptions{AllowRotation: true, MarginCm: DefaultMarginCm, DuplexPrint: true, MirrorBack: true}
	if _, err := exportDocx(items, filepath.Join(outDir, "sample.docx"), opt, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := exportPDF(items, filepath.Join(outDir, "sample.pdf"), opt, nil); err != nil {
		t.Fatal(err)
	}
	optSingle := opt
	optSingle.DuplexPrint = false
	if _, err := exportDocx(items, filepath.Join(outDir, "sample-single.docx"), optSingle, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := exportPDF(items, filepath.Join(outDir, "sample-single.pdf"), optSingle, nil); err != nil {
		t.Fatal(err)
	}
	for _, it := range items {
		t.Logf("%s width=%.2f height=%.2f orig=%dx%d", it.Name(), it.WidthCm, it.HeightCm, it.OrigW, it.OrigH)
	}
	t.Logf("pages=%d", len(packImagesToPages(items, true, opt.AllowRotation, opt.MarginCm)))
}
