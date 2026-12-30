# 照片排版神器 · PhotosToWord（Go 版）

基于 **Go 1.26 + Wails v2 + WebView2** 的 Windows 桌面应用：把文件夹里的照片自动排版到 A4 页面并导出 Word（`.docx`）/ PDF，双面打印时在照片背面标注文件名。

本项目是原 Python + Flet 版 `import_images_to_word` 的 Go 复刻版，并把原来的「倍数」改为直接以 **厘米（cm）** 计的「高度」，界面为浅色主题。

---

## 下载预编译程序

[GitHub Releases](https://github.com/QIANQIAN-QIU/phototoword-go/releases) 提供 Windows x64 单文件程序：

- **`PhotosToWord.exe`**：下载后双击直接运行（依赖系统 WebView2 Runtime，Windows 10/11 一般已内置）。

---

## 核心特性

- **自动排版**：扫描文件夹图片（`.jpg/.jpeg/.png/.bmp/.gif/.tiff/.webp`），按 96 DPI 换算物理尺寸，使用 MaxRects 算法自动分页，支持自动旋转 90°。
- **高度直接以厘米计**：界面所有位置（列表、设置、单张编辑、加减按钮、文件名格式）都直接显示和修改高度（cm），范围 `2.74 ~ 13.72 cm`（等价于原版倍数 4 ~ 20）。
- **实时预览**：右侧按 A4 比例实时渲染每页排版效果，支持正面 / 背面预览、点击图片选中、选中高亮。
- **双面打印背面文件名**：每张照片后插入一页背面，居中显示去掉扩展名的文件名（如 `8-3`），默认左右镜像（长边翻转），翻面后名称正好落在对应照片背后。
- **导出 Word / PDF**：
  - Word：手写 OOXML，浮动图片锚点（相对页面定位）+ 0.02cm 黑色边框；背面名称用 `wps` 文本框（附 VML 兜底），Word / WPS 均可打开。
  - PDF：手写 PDF，图片以 JPEG（DCTDecode）嵌入并绘制边框；背面名称使用 PDF 内置 `STSong-Light` 宋体（无需嵌入字体文件）。
- **单张调整**：工具栏「高度 ±0.5」「宽度 ±0.5」，或点击行尾铅笔弹窗编辑宽度 / 高度。
- **文件名格式识别 / 写回**：识别 `*_<高度>.ext` 形式文件名中的高度并套用（如 `8_3.5.png` → 高度 3.5 cm）；「写回文件名」会把当前高度写回文件名（会重命名磁盘原文件，带确认弹窗与重名保护）。
- **排版配置记忆**：在图片文件夹保存 `.image_to_word_config.json`（`height` / `width`，单位 cm），下次加载自动套用。

---

## 使用说明

1. **选择文件夹** → 点击 **加载图片**（自动套用上次保存的排版配置）。
2. **排版设置**：
   - 最大宽度（cm，默认 `14.75`）
   - 高度（cm，默认 `2.74`，范围 `2.74 ~ 13.72`）
   - 页边距（mm，默认 `6.0`，范围 `0 ~ 30`）
   - 允许自动旋转（默认开）
   - 双面打印（照片背面印文件名，默认关）
   - 背面左右镜像（默认开，仅双面打印时可用）
3. **图片列表**：点击行选择图片；工具栏可对选中图片做高度 / 宽度 ±0.5 cm、刷新布局、识别高度、写回文件名；行尾铅笔可编辑单张宽度和高度。
4. **实时预览**：显示总页数 / 双面页数；双面打印开启后可切换「显示背面」。
5. **导出**：导出 Word / 导出 PDF；「打开 Word / 打开 PDF」用系统默认程序打开；「另存为」「同步到文件夹」设置输出路径；「保存排版配置」写入 `.image_to_word_config.json`。

---

## 高度（厘米）口径说明

原版用「倍数 × 0.686 cm」表示高度（倍数 4 ~ 20，对应高度 2.74 ~ 13.72 cm）。本版直接以厘米表示：

- 加载图片时，默认高度 = 原图在 96 DPI 下按最大宽度缩放后的自然高度，再钳制到 `2.74 ~ 13.72 cm`（保留两位小数）。
- 全局设置、单张编辑、±0.5 按钮均直接作用于高度（cm）。
- 文件名中 `_` 后的数字同样表示高度（cm）。

---

## 排版与输出规则

- 页面：A4 `21 × 29.7 cm`，内容区 = A4 减去四周页边距（默认内容区 `19.8 × 28.5 cm`）。
- 排序：按 `max(高度, 宽度)` 降序排列后依次排入。
- 占位：每张图片占位 `(宽 + 0.02, 高 + 0.02) cm`，图片绘制在占位内偏移 `0.02 cm` 处，边框宽 `0.02 cm`。
- 背面文本框：位置与正面图片一致，镜像时 `left = 内容区宽 - left - width`；字号按文本框尺寸和名称宽度估算（`5.5 ~ 13 pt`），字体 `Microsoft YaHei`（PDF 用 `STSong-Light`），颜色 `#7A828E`。
- Word 中图片 / 文本框锚定段落使用固定行距 1pt，避免一页图片较多时被段落高度顶到下一页。
- PDF 双面导出页面严格正反面交替（正 1、背 1、正 2、背 2 …）。

---

## 从源码构建

环境要求：Go 1.26+、Wails CLI v2.17.5。

```powershell
# 安装 Wails CLI（已安装可跳过）
go install github.com/wailsapp/wails/v2/cmd/wails@latest

cd phototoword-go
wails build -s
```

产物：`build/bin/PhotosToWord.exe`。前端为纯静态 HTML / CSS / JS，无 npm 构建步骤，直接调用 Wails 注入的 `window.go.main.App`。

---

## 测试

```powershell
go test -tags desktop,production ./...
```

覆盖：默认尺寸 / 高度换算与钳制、MaxRects 无重叠且不越界、背面镜像、docx 结构（锚点 / 文本框 / 分页 / 媒体数）、PDF 结构（页数 / 正反面交替 / 字体 / xref 偏移）、完整 App 流程（识别高度、±0.5、编辑、写回文件名、配置读写、双面开关与预览、相对路径导出）。

人工核对样例：设置环境变量 `PTW_SAMPLE_DIR`（测试图片目录）与 `PTW_SAMPLE_OUT`（输出目录）后运行 `go test -run TestExportSample -v .`，会导出 `sample.docx / sample.pdf / sample-single.docx / sample-single.pdf`。

---

## 目录结构

```
phototoword-go/
├── main.go            # Wails 入口、窗口配置、嵌入前端资源
├── app.go             # 绑定方法：状态 / 文件选择 / 排版设置 / 列表操作 / 导出 / 预览
├── models.go          # A4 与高度常量、ImageItem（96 DPI 尺寸换算）
├── layout.go          # MaxRects 排版、背面布局、字号估算
├── images.go          # 扫描、解码、旋转、缩放、预览缩略图缓存
├── docx.go            # 手写 OOXML：浮动图片 + wps 文本框（含 VML 兜底）
├── pdf.go             # 手写 PDF：DCTDecode 图片 + STSong-Light CID 字体
├── export.go          # 导出 docx / pdf 流程与进度回调
├── config.go          # .image_to_word_config.json 读写
├── core_test.go       # 单元测试与样例导出
├── frontend/dist/     # index.html / style.css / main.js（浅色主题，无构建步骤）
├── build/             # Wails 生成图标与产物（build/bin 已忽略）
└── wails.json         # Wails 项目配置
```

---

## 依赖

- `github.com/wailsapp/wails/v2 v2.17.5`
- `golang.org/x/image v0.41.0`（BMP / TIFF / WebP 解码）

---

## 说明

- 所有图片、配置与预览缩略图均在本地处理，不联网。
- 「打开 Word / 打开 PDF」使用系统默认关联程序。
- 「写回文件名」会直接重命名磁盘上的原文件，操作前会弹出确认框，目标文件已存在时跳过并提示。
- 配置文件与界面提示均为中文；界面为浅色主题（白底卡片 + 蓝色强调）。
