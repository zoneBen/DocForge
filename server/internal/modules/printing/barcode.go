package printing

import (
	"bytes"
	"fmt"
	"html"
	"image"
	"image/color"
	"image/png"
	"strings"

	"github.com/boombuler/barcode"
	"github.com/boombuler/barcode/code128"
	"github.com/boombuler/barcode/code39"
	"github.com/boombuler/barcode/ean"
	qrcode "github.com/skip2/go-qrcode"
	"golang.org/x/image/font"
	"golang.org/x/image/font/basicfont"
	"golang.org/x/image/math/fixed"
)

const (
	maxLinearBarcodeContent = 256
	maxQRCodeContent        = 1024
)

// encodeCode produces the boombuler barcode image for a linear type.
func encodeCode(content, typ string) (barcode.Barcode, error) {
	content = strings.TrimSpace(content)
	if content == "" {
		return nil, fmt.Errorf("条码内容不能为空")
	}
	if len(content) > maxLinearBarcodeContent {
		return nil, fmt.Errorf("条码内容不能超过 %d 个字符", maxLinearBarcodeContent)
	}
	var (
		code barcode.Barcode
		err  error
	)
	switch strings.ToUpper(typ) {
	case "", "CODE128":
		code, err = code128.Encode(content)
	case "CODE39":
		code, err = code39.Encode(content, true, true)
	case "EAN13":
		code, err = ean.Encode(content)
	default:
		return nil, fmt.Errorf("不支持的条码类型 %q", typ)
	}
	if err != nil {
		return nil, fmt.Errorf("条码内容无法编码：%v", err)
	}
	return code, nil
}

// linearModules returns the black/white module row of a linear barcode.
func linearModules(content, typ string) ([]bool, error) {
	code, err := encodeCode(content, typ)
	if err != nil {
		return nil, err
	}
	b := code.Bounds()
	cols := b.Dx()
	if cols <= 0 {
		return nil, fmt.Errorf("条码生成失败")
	}
	row := make([]bool, cols)
	for x := 0; x < cols; x++ {
		r, g, bl, _ := code.At(b.Min.X+x, b.Min.Y).RGBA()
		lum := (uint32(r) + uint32(g) + uint32(bl)) / 3
		row[x] = lum < 0x8000
	}
	return row, nil
}

// qrModules returns the QR module matrix (without quiet zone).
func qrModules(content string) ([][]bool, error) {
	content = strings.TrimSpace(content)
	if content == "" {
		return nil, fmt.Errorf("二维码内容不能为空")
	}
	if len(content) > maxQRCodeContent {
		return nil, fmt.Errorf("二维码内容不能超过 %d 个字符", maxQRCodeContent)
	}
	q, err := qrcode.New(content, qrcode.Medium)
	if err != nil {
		return nil, fmt.Errorf("二维码内容无法编码：%v", err)
	}
	q.DisableBorder = true
	return q.Bitmap(), nil
}

func linearSVG(modules []bool, showText bool) string {
	var d strings.Builder
	for i, dark := range modules {
		if dark {
			fmt.Fprintf(&d, "M%d 0h1v1h-1z", i)
		}
	}
	svg := fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %d 1" preserveAspectRatio="none" style="width:100%%;height:100%%;display:block;"><path fill="#000" d="%s"/></svg>`,
		len(modules), d.String())
	if showText {
		return svg
	}
	return svg
}

func qrSVG(modules [][]bool) string {
	n := len(modules)
	var d strings.Builder
	for y := 0; y < n; y++ {
		for x := 0; x < n; x++ {
			if modules[y][x] {
				fmt.Fprintf(&d, "M%d %dh1v1h-1z", x, y)
			}
		}
	}
	return fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %d %d" shape-rendering="crispEdges" style="width:100%%;height:100%%;display:block;"><rect width="%d" height="%d" fill="#fff"/><path fill="#000" d="%s"/></svg>`,
		n, n, n, n, d.String())
}

// barcodeBlockHTML renders a flow barcode block as inline SVG + optional text.
func barcodeBlockHTML(content, typ string, widthMM, heightMM float64, showText bool) (string, error) {
	content = strings.TrimSpace(content)
	modules, err := linearModules(content, typ)
	if err != nil {
		return "", err
	}
	textH := 0.0
	if showText {
		textH = 4.0
	}
	barH := heightMM - textH
	if barH < 4 {
		barH = heightMM
		textH = 0
	}
	var b strings.Builder
	fmt.Fprintf(&b, `<div class="df-barcode" style="width:%.2fmm;height:%.2fmm;display:inline-block;vertical-align:top;">`, widthMM, heightMM)
	fmt.Fprintf(&b, `<div style="width:100%%;height:%.2fmm;">%s</div>`, barH, linearSVG(modules, showText))
	if showText && textH > 0 {
		fmt.Fprintf(&b, `<div class="df-barcode-text" style="height:%.2fmm;line-height:%.2fmm;text-align:center;font-size:8pt;overflow:hidden;white-space:nowrap;">%s</div>`,
			textH, textH, html.EscapeString(content))
	}
	b.WriteString(`</div>`)
	return b.String(), nil
}

// qrcodeBlockHTML renders a flow QR code block as inline SVG.
func qrcodeBlockHTML(content string, sizeMM float64) (string, error) {
	modules, err := qrModules(content)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf(`<div class="df-qrcode" style="width:%.2fmm;height:%.2fmm;display:inline-block;vertical-align:top;">%s</div>`,
		sizeMM, sizeMM, qrSVG(modules)), nil
}

// linearPNG renders a barcode image for PDF layer stamping.
func linearPNG(content, typ string, widthPx, heightPx int, showText bool) ([]byte, int, int, error) {
	modules, err := linearModules(content, typ)
	if err != nil {
		return nil, 0, 0, err
	}
	if widthPx < 120 {
		widthPx = 120
	}
	if heightPx < 60 {
		heightPx = 60
	}
	img := image.NewRGBA(image.Rect(0, 0, widthPx, heightPx))
	drawWhite(img)
	barH := heightPx
	if showText {
		barH = heightPx - 18
		if barH < 30 {
			barH = heightPx
		}
	}
	cols := len(modules)
	for x := 0; x < cols; x++ {
		if !modules[x] {
			continue
		}
		x0 := x * widthPx / cols
		x1 := (x + 1) * widthPx / cols
		if x1 <= x0 {
			x1 = x0 + 1
		}
		for px := x0; px < x1 && px < widthPx; px++ {
			for py := 0; py < barH; py++ {
				img.Set(px, py, color.Black)
			}
		}
	}
	if showText && barH < heightPx {
		label := content
		for _, r := range label {
			if r < 32 || r > 126 {
				label = ""
				break
			}
		}
		if label != "" {
			face := basicfont.Face7x13
			maxChars := widthPx / 7
			if maxChars > 0 && len(label) > maxChars {
				label = label[:maxChars]
			}
			if len(label) > 0 {
				w := len(label) * 7
				x := (widthPx - w) / 2
				if x < 0 {
					x = 0
				}
				y := barH + 14
				if y > heightPx {
					y = heightPx - 2
				}
				d := &font.Drawer{Dst: img, Src: image.Black, Face: face, Dot: fixed.P(x, y)}
				d.DrawString(label)
			}
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, 0, 0, err
	}
	return buf.Bytes(), widthPx, heightPx, nil
}

// qrPNG renders a QR code image (with a small quiet zone) for PDF layers.
func qrPNG(content string, sizePx int) ([]byte, int, int, error) {
	modules, err := qrModules(content)
	if err != nil {
		return nil, 0, 0, err
	}
	if sizePx < 128 {
		sizePx = 128
	}
	n := len(modules)
	const quiet = 2
	total := n + quiet*2
	img := image.NewRGBA(image.Rect(0, 0, sizePx, sizePx))
	drawWhite(img)
	for my := 0; my < n; my++ {
		for mx := 0; mx < n; mx++ {
			if !modules[my][mx] {
				continue
			}
			x0 := (mx + quiet) * sizePx / total
			x1 := (mx + quiet + 1) * sizePx / total
			y0 := (my + quiet) * sizePx / total
			y1 := (my + quiet + 1) * sizePx / total
			for px := x0; px < x1; px++ {
				for py := y0; py < y1; py++ {
					img.Set(px, py, color.Black)
				}
			}
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, 0, 0, err
	}
	return buf.Bytes(), sizePx, sizePx, nil
}

func drawWhite(img *image.RGBA) {
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			img.Set(x, y, color.White)
		}
	}
}
