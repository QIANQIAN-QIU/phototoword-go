package main

import (
	"context"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

type ItemState struct {
	Index    int     `json:"index"`
	Name     string  `json:"name"`
	Width    float64 `json:"width"`
	Height   float64 `json:"height"`
	OrigW    int     `json:"orig_w"`
	OrigH    int     `json:"orig_h"`
	Selected bool    `json:"selected"`
}

type State struct {
	Folder        string      `json:"folder"`
	Output        string      `json:"output"`
	Items         []ItemState `json:"items"`
	Pages         int         `json:"pages"`
	AllowRotation bool        `json:"allow_rotation"`
	Duplex        bool        `json:"duplex"`
	Mirror        bool        `json:"mirror"`
	ShowBack      bool        `json:"show_back"`
	MarginCm      float64     `json:"margin_cm"`
	WidthInput    float64     `json:"width_input"`
	HeightInput   float64     `json:"height_input"`
	MarginInput   float64     `json:"margin_input"`
	Busy          bool        `json:"busy"`
	SelectedIndex int         `json:"selected_index"`
}

type OpResult struct {
	Success        bool   `json:"success"`
	Message        string `json:"message"`
	Confirm        bool   `json:"confirm,omitempty"`
	ConfirmMessage string `json:"confirm_message,omitempty"`
	State          State  `json:"state"`
}

type PreviewItem struct {
	Index    int     `json:"index"`
	X        float64 `json:"x"`
	Y        float64 `json:"y"`
	W        float64 `json:"w"`
	H        float64 `json:"h"`
	Selected bool    `json:"selected"`
	Path     string  `json:"path,omitempty"`
	Rotated  bool    `json:"rotated,omitempty"`
	ThumbW   int     `json:"thumb_w,omitempty"`
	ThumbH   int     `json:"thumb_h,omitempty"`
	Text     string  `json:"text,omitempty"`
	FontPt   float64 `json:"font_pt,omitempty"`
}

type PreviewPage struct {
	Kind    string        `json:"kind"`
	FrontNo int           `json:"front_no"`
	Items   []PreviewItem `json:"items"`
}

type PreviewData struct {
	Pages []PreviewPage `json:"pages"`
	Info  string        `json:"info"`
}

type App struct {
	ctx context.Context
	mu  sync.Mutex

	items         []*ImageItem
	selectedIndex int
	folder        string
	output        string

	allowRotation bool
	duplex        bool
	mirror        bool
	showBack      bool
	marginCm      float64
	widthInput    float64
	heightInput   float64
	marginInputMM float64

	pages [][]Placement
	busy  bool

	thumbs *previewCache
}

var (
	recognizeRe = regexp.MustCompile(`_(\d+(\.\d+)?)\.[^.]+$`)
	writeBackRe = regexp.MustCompile(`_(\d+(\.\d+)?)(\.[^.]+)$`)
)

func NewApp() *App {
	return &App{
		selectedIndex: -1,
		output:        "output.docx",
		allowRotation: true,
		mirror:        true,
		marginCm:      DefaultMarginCm,
		widthInput:    DefaultMaxWidth,
		heightInput:   MinHeightCm,
		marginInputMM: DefaultMarginCm * 10,
		thumbs:        newPreviewCache(),
	}
}

func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
}

// ------------------------------------------------------------------ 内部工具

func (a *App) result(ok bool, message string) OpResult {
	return OpResult{Success: ok, Message: message, State: a.stateLocked()}
}

func (a *App) stateLocked() State {
	items := make([]ItemState, 0, len(a.items))
	for i, it := range a.items {
		items = append(items, ItemState{
			Index:    i,
			Name:     it.Name(),
			Width:    it.WidthCm,
			Height:   it.HeightCm,
			OrigW:    it.OrigW,
			OrigH:    it.OrigH,
			Selected: i == a.selectedIndex,
		})
	}
	return State{
		Folder:        a.folder,
		Output:        a.output,
		Items:         items,
		Pages:         len(a.pages),
		AllowRotation: a.allowRotation,
		Duplex:        a.duplex,
		Mirror:        a.mirror,
		ShowBack:      a.showBack,
		MarginCm:      a.marginCm,
		WidthInput:    a.widthInput,
		HeightInput:   a.heightInput,
		MarginInput:   a.marginInputMM,
		Busy:          a.busy,
		SelectedIndex: a.selectedIndex,
	}
}

func (a *App) recomputeLocked() {
	if len(a.items) == 0 {
		a.pages = nil
		return
	}
	a.pages = packImagesToPages(a.items, true, a.allowRotation, a.marginCm)
}

func (a *App) selectedItemLocked() *ImageItem {
	if a.selectedIndex < 0 || a.selectedIndex >= len(a.items) {
		return nil
	}
	return a.items[a.selectedIndex]
}

func (a *App) indexOfLocked(item *ImageItem) int {
	for i, it := range a.items {
		if it == item {
			return i
		}
	}
	return -1
}

func dirExists(path string) bool {
	if path == "" {
		return false
	}
	st, err := os.Stat(path)
	return err == nil && st.IsDir()
}

func (a *App) syncOutputLocked() {
	if a.folder == "" {
		return
	}
	clean := filepath.Clean(a.folder)
	name := filepath.Base(clean)
	if name == "" || name == "." || name == string(filepath.Separator) || strings.HasSuffix(name, ":") {
		name = "output"
	}
	a.output = filepath.Join(clean, name+".docx")
}

func (a *App) resolveOutputLocked() (string, error) {
	output := strings.TrimSpace(a.output)
	if output == "" {
		output = "output.docx"
	}
	if !filepath.IsAbs(output) && dirExists(a.folder) {
		output = filepath.Join(a.folder, output)
	}
	dir := filepath.Dir(output)
	if dir != "" && dir != "." && !dirExists(dir) {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return "", fmt.Errorf("无法创建输出目录：%w", err)
		}
	}
	a.output = output
	return output, nil
}

func formatNum(v float64) string {
	return strconv.FormatFloat(v, 'f', -1, 64)
}

func formatHeightName(h float64) string {
	s := strconv.FormatFloat(h, 'f', 2, 64)
	s = strings.TrimRight(s, "0")
	s = strings.TrimRight(s, ".")
	if s == "" {
		s = "0"
	}
	return s
}

func parseNumber(text string) (float64, error) {
	return strconv.ParseFloat(strings.TrimSpace(text), 64)
}

// ------------------------------------------------------------------ 状态 / 文件选择

func (a *App) GetState() State {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.stateLocked()
}

func (a *App) PickFolder() OpResult {
	if a.ctx == nil {
		return OpResult{Success: false, Message: "应用尚未初始化"}
	}
	a.mu.Lock()
	defaultDir := ""
	if dirExists(a.folder) {
		defaultDir = a.folder
	}
	a.mu.Unlock()

	path, err := runtime.OpenDirectoryDialog(a.ctx, runtime.OpenDialogOptions{
		Title:            "选择图片文件夹",
		DefaultDirectory: defaultDir,
	})
	if err != nil {
		a.mu.Lock()
		defer a.mu.Unlock()
		return a.result(false, "打开文件夹选择器失败："+err.Error())
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if path != "" {
		a.folder = filepath.Clean(path)
		a.syncOutputLocked()
	}
	return a.result(true, "")
}

func (a *App) PickOutput() OpResult {
	if a.ctx == nil {
		return OpResult{Success: false, Message: "应用尚未初始化"}
	}
	a.mu.Lock()
	current := a.output
	if !filepath.IsAbs(current) && a.folder != "" {
		current = filepath.Join(a.folder, current)
	}
	defaultDir := filepath.Dir(current)
	defaultName := filepath.Base(current)
	if defaultName == "" || defaultName == "." {
		defaultName = "output.docx"
	}
	a.mu.Unlock()

	path, err := runtime.SaveFileDialog(a.ctx, runtime.SaveDialogOptions{
		Title:            "保存 Word 文档",
		DefaultDirectory: defaultDir,
		DefaultFilename:  defaultName,
		Filters: []runtime.FileFilter{
			{DisplayName: "Word 文档 (*.docx)", Pattern: "*.docx"},
		},
	})
	if err != nil {
		a.mu.Lock()
		defer a.mu.Unlock()
		return a.result(false, "打开保存对话框失败："+err.Error())
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if path != "" {
		if !strings.HasSuffix(strings.ToLower(path), ".docx") {
			path += ".docx"
		}
		a.output = path
	}
	return a.result(true, "")
}

func (a *App) SetOutput(text string) OpResult {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.output = strings.TrimSpace(text)
	return a.result(true, "")
}

func (a *App) SyncOutput() OpResult {
	a.mu.Lock()
	defer a.mu.Unlock()
	if !dirExists(a.folder) {
		return a.result(false, "请先选择有效的图片文件夹")
	}
	a.syncOutputLocked()
	return a.result(true, "输出路径已同步："+a.output)
}

func (a *App) LoadImages() OpResult {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.busy {
		return a.result(true, "")
	}
	if !dirExists(a.folder) {
		return a.result(false, "请先选择有效的图片文件夹")
	}

	items := loadImageItems(a.folder, DefaultMaxWidth)
	if len(items) == 0 {
		a.items = nil
		a.selectedIndex = -1
		a.pages = nil
		return a.result(false, "这个文件夹里没有找到图片")
	}
	a.items = items
	a.selectedIndex = 0
	applied := loadConfig(a.folder, items)
	a.syncOutputLocked()
	a.recomputeLocked()

	message := fmt.Sprintf("已加载 %d 张图片", len(items))
	if applied {
		message += "，已套用上次保存的排版配置"
	}
	return a.result(true, message)
}

// ------------------------------------------------------------------ 排版设置

func (a *App) ApplyWidth(text string) OpResult {
	a.mu.Lock()
	defer a.mu.Unlock()
	if len(a.items) == 0 {
		return a.result(false, "请先加载图片")
	}
	value, err := parseNumber(text)
	if err != nil {
		return a.result(false, "最大宽度需要是数字")
	}
	value = roundTwo(clampFloat(value, MinWidthCm, DefaultMaxWidth))
	a.widthInput = value
	for _, it := range a.items {
		it.SetWidth(value)
	}
	a.recomputeLocked()
	return a.result(true, fmt.Sprintf("所有图片宽度已设为 %s cm", formatNum(value)))
}

func (a *App) ApplyHeight(text string) OpResult {
	a.mu.Lock()
	defer a.mu.Unlock()
	if len(a.items) == 0 {
		return a.result(false, "请先加载图片")
	}
	value, err := parseNumber(text)
	if err != nil {
		return a.result(false, "高度需要是数字")
	}
	value = roundTwo(clampFloat(value, MinHeightCm, MaxHeightCm))
	a.heightInput = value
	for _, it := range a.items {
		it.SetHeight(value)
	}
	a.recomputeLocked()
	return a.result(true, fmt.Sprintf("所有图片高度已设为 %s cm", formatNum(value)))
}

func (a *App) ApplyMargin(text string) OpResult {
	a.mu.Lock()
	defer a.mu.Unlock()
	if len(a.items) == 0 {
		return a.result(true, "")
	}
	value, err := parseNumber(text)
	if err != nil {
		return a.result(false, "页边距需要是数字")
	}
	value = clampFloat(value, 0, 30)
	a.marginInputMM = math.Round(value*10) / 10
	a.marginCm = a.marginInputMM / 10
	a.recomputeLocked()
	return a.result(true, fmt.Sprintf("页边距已设为 %.1f mm", a.marginInputMM))
}

func (a *App) SetOption(key string, value bool) OpResult {
	a.mu.Lock()
	defer a.mu.Unlock()
	switch key {
	case "allow_rotation":
		a.allowRotation = value
		a.recomputeLocked()
		return a.result(true, "")
	case "duplex":
		a.duplex = value
		if a.duplex {
			a.showBack = true
		} else {
			a.showBack = false
		}
		if len(a.items) > 0 {
			if a.duplex {
				return a.result(true, fmt.Sprintf("已开启双面打印 · 正面 %d 页 + 背面 %d 页", len(a.pages), len(a.pages)))
			}
			return a.result(true, "已关闭双面打印")
		}
		return a.result(true, "")
	case "mirror":
		a.mirror = value
		return a.result(true, "")
	case "show_back":
		a.showBack = value
		return a.result(true, "")
	}
	return a.result(true, "")
}

// ------------------------------------------------------------------ 列表操作

func (a *App) SelectItem(index int) OpResult {
	a.mu.Lock()
	defer a.mu.Unlock()
	if index >= 0 && index < len(a.items) {
		a.selectedIndex = index
	}
	return a.result(true, "")
}

func (a *App) RefreshLayout() OpResult {
	a.mu.Lock()
	defer a.mu.Unlock()
	if len(a.items) == 0 {
		return a.result(false, "请先加载图片")
	}
	a.recomputeLocked()
	return a.result(true, fmt.Sprintf("布局已刷新 · %d 张图片 · %d 页", len(a.items), len(a.pages)))
}

func (a *App) BumpHeight(delta float64) OpResult {
	a.mu.Lock()
	defer a.mu.Unlock()
	item := a.selectedItemLocked()
	if item == nil {
		return a.result(false, "请先在列表里选择一张图片")
	}
	newValue := roundTwo(clampFloat(item.HeightCm+delta, MinHeightCm, MaxHeightCm))
	if newValue == item.HeightCm {
		limit := "最大"
		if delta < 0 {
			limit = "最小"
		}
		return a.result(false, fmt.Sprintf("高度已经是%s值 %.2f cm", limit, item.HeightCm))
	}
	item.SetHeight(newValue)
	a.recomputeLocked()
	return a.result(true, fmt.Sprintf("%s 高度 → %.2f cm", item.Name(), item.HeightCm))
}

func (a *App) BumpWidth(delta float64) OpResult {
	a.mu.Lock()
	defer a.mu.Unlock()
	item := a.selectedItemLocked()
	if item == nil {
		return a.result(false, "请先在列表里选择一张图片")
	}
	newValue := roundTwo(clampFloat(item.WidthCm+delta, MinWidthCm, item.MaxWidth))
	item.SetWidth(newValue)
	a.recomputeLocked()
	return a.result(true, fmt.Sprintf("%s 宽度 → %.2f cm", item.Name(), item.WidthCm))
}

func (a *App) EditItem(index int, widthText string, heightText string) OpResult {
	a.mu.Lock()
	defer a.mu.Unlock()
	if index < 0 || index >= len(a.items) {
		return a.result(false, "图片不存在")
	}
	item := a.items[index]
	if v, err := parseNumber(widthText); err == nil {
		item.SetWidth(v)
	}
	if v, err := parseNumber(heightText); err == nil {
		item.SetHeight(v)
	}
	a.recomputeLocked()
	return a.result(true, item.Name()+" 已更新")
}

// ------------------------------------------------------------------ 文件名高度格式

func (a *App) RecognizeHeights() OpResult {
	a.mu.Lock()
	defer a.mu.Unlock()
	if len(a.items) == 0 {
		return a.result(false, "请先加载图片")
	}
	matched := 0
	for _, item := range a.items {
		m := recognizeRe.FindStringSubmatch(item.Name())
		if m == nil {
			continue
		}
		value, err := strconv.ParseFloat(m[1], 64)
		if err != nil {
			continue
		}
		if value >= MinHeightCm && value <= MaxHeightCm {
			item.SetHeight(value)
			matched++
		}
	}
	if matched == 0 {
		return a.result(false, "没有匹配到 *_高度.jpg 格式的文件名（2.74 ~ 13.72 cm）")
	}
	a.recomputeLocked()
	return a.result(true, fmt.Sprintf("按文件名识别出 %d 张图片的高度", matched))
}

type renameEntry struct {
	item    *ImageItem
	oldPath string
	newPath string
}

func (a *App) WriteBackNames(confirm bool) OpResult {
	a.mu.Lock()
	defer a.mu.Unlock()
	if len(a.items) == 0 {
		return a.result(false, "请先加载图片")
	}

	var plan []renameEntry
	for _, item := range a.items {
		dir := filepath.Dir(item.Path)
		fileName := filepath.Base(item.Path)
		var newName string
		if loc := writeBackRe.FindStringSubmatchIndex(fileName); loc != nil {
			prefix := fileName[:loc[0]]
			ext := fileName[loc[6]:loc[7]]
			newName = prefix + "_" + formatHeightName(item.HeightCm) + ext
		} else {
			ext := filepath.Ext(fileName)
			stem := strings.TrimSuffix(fileName, ext)
			newName = stem + "_" + formatHeightName(item.HeightCm) + ext
		}
		newPath := filepath.Join(dir, newName)
		if newPath != item.Path {
			plan = append(plan, renameEntry{item: item, oldPath: item.Path, newPath: newPath})
		}
	}

	if len(plan) == 0 {
		return a.result(true, "所有文件名已经符合当前高度格式")
	}
	if !confirm {
		state := a.stateLocked()
		return OpResult{
			Success:        true,
			Confirm:        true,
			ConfirmMessage: fmt.Sprintf("将重命名 %d 个图片文件（会修改磁盘上的原文件名），继续？", len(plan)),
			State:          state,
		}
	}

	renamed := 0
	var errs []string
	for _, p := range plan {
		if _, err := os.Stat(p.newPath); err == nil {
			errs = append(errs, filepath.Base(p.oldPath)+": 目标已存在")
			continue
		}
		if err := os.Rename(p.oldPath, p.newPath); err != nil {
			errs = append(errs, filepath.Base(p.oldPath)+": "+err.Error())
			continue
		}
		p.item.Path = p.newPath
		renamed++
	}
	a.recomputeLocked()

	if renamed > 0 {
		message := fmt.Sprintf("已重命名 %d 个文件", renamed)
		if len(errs) > 0 {
			message += fmt.Sprintf("，%d 个失败", len(errs))
		}
		return a.result(len(errs) == 0, message)
	}
	reason := "未知错误"
	if len(errs) > 0 {
		reason = errs[0]
	}
	return a.result(false, "重命名失败："+reason)
}

// ------------------------------------------------------------------ 配置 / 预览

func (a *App) SaveConfig() OpResult {
	a.mu.Lock()
	defer a.mu.Unlock()
	if len(a.items) == 0 || a.folder == "" {
		return a.result(false, "请先加载图片")
	}
	path, err := saveConfig(a.folder, a.items)
	if err != nil {
		return a.result(false, "保存配置失败："+err.Error())
	}
	return a.result(true, "配置已保存："+path)
}

func (a *App) GetPreview() PreviewData {
	a.mu.Lock()
	defer a.mu.Unlock()
	data := PreviewData{Pages: make([]PreviewPage, 0)}
	if len(a.items) == 0 {
		data.Info = "未加载图片"
		return data
	}
	if len(a.pages) == 0 {
		a.recomputeLocked()
	}
	selected := a.selectedItemLocked()
	frontNo := 0
	for _, pageContent := range a.pages {
		frontNo++
		front := PreviewPage{Kind: "front", FrontNo: frontNo, Items: make([]PreviewItem, 0, len(pageContent))}
		for _, pl := range pageContent {
			w, h := itemPlacedSize(pl.Item, pl.Rotated)
			thumbW := int(math.Round(w * previewPxPerCm))
			thumbH := int(math.Round(h * previewPxPerCm))
			if thumbW < 1 {
				thumbW = 1
			}
			if thumbH < 1 {
				thumbH = 1
			}
			front.Items = append(front.Items, PreviewItem{
				Index:    a.indexOfLocked(pl.Item),
				X:        pl.Left + ImageBorder + a.marginCm,
				Y:        pl.Top + ImageBorder + a.marginCm,
				W:        w,
				H:        h,
				Selected: pl.Item == selected,
				Path:     pl.Item.Path,
				Rotated:  pl.Rotated,
				ThumbW:   thumbW,
				ThumbH:   thumbH,
			})
		}
		data.Pages = append(data.Pages, front)
		if a.duplex && a.showBack {
			back := PreviewPage{Kind: "back", FrontNo: frontNo, Items: make([]PreviewItem, 0, len(pageContent))}
			for _, bb := range computeBackLayout(pageContent, a.marginCm, a.mirror) {
				text := backNameText(bb.Item)
				back.Items = append(back.Items, PreviewItem{
					Index:    a.indexOfLocked(bb.Item),
					X:        bb.Left + a.marginCm,
					Y:        bb.Top + a.marginCm,
					W:        bb.Width,
					H:        bb.Height,
					Selected: bb.Item == selected,
					Text:     text,
					FontPt:   backFontPt(bb.Width, bb.Height, text),
				})
			}
			data.Pages = append(data.Pages, back)
		}
	}
	pageCount := len(a.pages)
	if a.duplex {
		data.Info = fmt.Sprintf("共 %d 张图片 · 正面 %d 页 · 双面共 %d 页", len(a.items), pageCount, pageCount*2)
	} else {
		data.Info = fmt.Sprintf("共 %d 张图片 · %d 页", len(a.items), pageCount)
	}
	return data
}

func (a *App) GetThumb(path string, w int, h int, rotated bool) string {
	return a.thumbs.thumb(path, w, h, rotated)
}

// ------------------------------------------------------------------ 导出 / 打开 / 退出

func (a *App) Export(kind string) OpResult {
	a.mu.Lock()
	if a.busy {
		defer a.mu.Unlock()
		return a.result(false, "正在导出，请稍候")
	}
	if len(a.items) == 0 {
		defer a.mu.Unlock()
		return a.result(false, "请先加载图片")
	}
	output, err := a.resolveOutputLocked()
	if err != nil {
		defer a.mu.Unlock()
		return a.result(false, err.Error())
	}
	target := output
	if kind == "pdf" {
		target = strings.TrimSuffix(output, filepath.Ext(output)) + ".pdf"
	}

	a.busy = true
	itemsCopy := make([]*ImageItem, len(a.items))
	for i, it := range a.items {
		itemsCopy[i] = it.Copy()
	}
	opt := ExportOptions{
		AllowRotation: a.allowRotation,
		MarginCm:      a.marginCm,
		DuplexPrint:   a.duplex,
		MirrorBack:    a.mirror,
	}
	a.mu.Unlock()

	progress := func(percent int) {
		if a.ctx != nil {
			runtime.EventsEmit(a.ctx, "export:progress", percent)
		}
	}
	var message string
	if kind == "pdf" {
		message, err = exportPDF(itemsCopy, target, opt, progress)
	} else {
		message, err = exportDocx(itemsCopy, target, opt, progress)
	}

	a.mu.Lock()
	a.busy = false
	if err != nil {
		res := a.result(false, "导出失败："+err.Error())
		a.mu.Unlock()
		return res
	}
	if a.ctx != nil {
		runtime.EventsEmit(a.ctx, "export:progress", 100)
	}
	res := a.result(true, message)
	a.mu.Unlock()
	return res
}

func (a *App) OpenOutput(kind string) OpResult {
	a.mu.Lock()
	defer a.mu.Unlock()
	output, err := a.resolveOutputLocked()
	if err != nil {
		return a.result(false, err.Error())
	}
	path := output
	if kind == "pdf" {
		path = strings.TrimSuffix(output, filepath.Ext(output)) + ".pdf"
	}
	if st, err := os.Stat(path); err != nil || st.IsDir() {
		return a.result(false, "文件还不存在："+path)
	}
	if err := exec.Command("rundll32", "url.dll,FileProtocolHandler", path).Start(); err != nil {
		return a.result(false, "打开失败："+err.Error())
	}
	return a.result(true, "已打开："+path)
}

func (a *App) CloseWindow() {
	if a.ctx != nil {
		runtime.Quit(a.ctx)
	}
}
