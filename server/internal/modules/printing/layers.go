package printing

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"math"
	"strings"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"
)

const mmToPt = 72.0 / 25.4

type layerAsset struct {
	Data []byte
	W, H int
}

// StampLayers stamps every template layer (seal/image/barcode/qrcode) onto
// the rendered PDF using pdfcpu image watermarks.
func StampLayers(m *TemplateModel, data map[string]any, pdf []byte) ([]byte, error) {
	if m == nil || len(m.Layers) == 0 {
		return pdf, nil
	}
	out := pdf
	for i := range m.Layers {
		l := &m.Layers[i]
		img, err := buildLayerImage(l, data)
		if err != nil {
			return nil, fmt.Errorf("图层 %d（%s）：%w", i+1, l.Type, err)
		}
		if img == nil {
			continue
		}
		targetW := layerTargetWidthMM(l, img)
		if targetW <= 0 {
			continue
		}
		scale := m.Page.PrintScale
		if scale == 0 {
			scale = 1
		}
		imgScale := targetW * scale * mmToPt / float64(img.W)
		x, y := m.TransformPoint(l.X, l.Y)
		opacity := l.Opacity
		if opacity <= 0 {
			opacity = 1
		}
		if opacity > 1 {
			opacity = 1
		}
		rotation := l.Rotation
		if rotation < -180 || rotation > 180 {
			rotation = 0
		}
		desc := fmt.Sprintf("pos:tl, off:%.3f %.3f, scale:%.6f abs, op:%.3f, rot:%.2f",
			x*mmToPt, -(y * mmToPt), imgScale, opacity, rotation)
		selected := layerPageSelection(l.Page)
		stamped, err := addImageWatermark(out, img.Data, desc, selected)
		if err != nil {
			return nil, fmt.Errorf("图层 %d（%s）：%w", i+1, l.Type, err)
		}
		out = stamped
	}
	return out, nil
}

func layerPageSelection(page string) []string {
	switch strings.ToUpper(strings.TrimSpace(page)) {
	case "FIRST":
		return []string{"1"}
	case "ALL":
		return nil
	default: // LAST / empty
		return []string{"l"}
	}
}

func layerTargetWidthMM(l *TemplateLayer, img *layerAsset) float64 {
	switch l.Type {
	case "seal":
		if l.Width > 0 {
			return l.Width
		}
		return 42
	case "barcode":
		if l.Width > 0 {
			return l.Width
		}
		return 50
	case "qrcode":
		if l.Width > 0 {
			return l.Width
		}
		return 25
	default: // image
		if l.Width > 0 {
			return l.Width
		}
		aspect := float64(img.W) / float64(img.H)
		if l.Height > 0 {
			return l.Height * aspect
		}
		// Natural size at 96 DPI.
		return float64(img.W) / 96.0 * 25.4
	}
}

func buildLayerImage(l *TemplateLayer, data map[string]any) (*layerAsset, error) {
	switch l.Type {
	case "seal":
		uri := resolveImageSource(data, "company.seal")
		if uri == "" {
			// No seal uploaded yet: skip the layer so documents stay printable.
			return nil, nil
		}
		return decodeLayerAsset(uri, "印章")
	case "image":
		uri := resolveImageSource(data, l.Source)
		if uri == "" {
			return nil, nil // optional image missing: skip
		}
		return decodeLayerAsset(uri, "图片")
	case "barcode":
		content := strings.TrimSpace(evalPlainText(l.Content, data))
		if content == "" {
			return nil, fmt.Errorf("条码内容为空（变量可能无值）")
		}
		widthMM := l.Width
		if widthMM <= 0 {
			widthMM = 50
		}
		heightMM := l.Height
		if heightMM <= 0 {
			heightMM = 15
		}
		widthPx := int(math.Round(widthMM * 24))
		if widthPx < 200 {
			widthPx = 200
		}
		if widthPx > 4096 {
			widthPx = 4096
		}
		heightPx := int(math.Round(float64(widthPx) * heightMM / widthMM))
		if heightPx < 80 {
			heightPx = 80
		}
		if heightPx > 2000 {
			heightPx = 2000
		}
		png, w, h, err := linearPNG(content, l.BarcodeType, widthPx, heightPx, l.ShowText)
		if err != nil {
			return nil, err
		}
		return &layerAsset{Data: png, W: w, H: h}, nil
	case "qrcode":
		content := strings.TrimSpace(evalPlainText(l.Content, data))
		if content == "" {
			return nil, fmt.Errorf("二维码内容为空（变量可能无值）")
		}
		png, w, h, err := qrPNG(content, 512)
		if err != nil {
			return nil, err
		}
		return &layerAsset{Data: png, W: w, H: h}, nil
	default:
		return nil, fmt.Errorf("不支持的图层类型 %q", l.Type)
	}
}

func decodeLayerAsset(uri, label string) (*layerAsset, error) {
	raw, err := decodeDataImage(uri)
	if err != nil {
		return nil, err
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(raw))
	if err != nil || cfg.Width <= 0 || cfg.Height <= 0 {
		return nil, fmt.Errorf("%s图层仅支持 PNG / JPG 图片，请重新上传", label)
	}
	if format != "png" && format != "jpeg" {
		return nil, fmt.Errorf("%s图层仅支持 PNG / JPG 图片（当前为 %s），请重新上传", label, format)
	}
	return &layerAsset{Data: raw, W: cfg.Width, H: cfg.Height}, nil
}

func decodeDataImage(uri string) ([]byte, error) {
	comma := strings.Index(uri, ",")
	if comma < 0 {
		return nil, fmt.Errorf("无效的图片数据")
	}
	meta := uri[:comma]
	payload := uri[comma+1:]
	if !strings.Contains(meta, ";base64") {
		return nil, fmt.Errorf("图片数据必须为 base64 编码")
	}
	raw, err := base64.StdEncoding.DecodeString(payload)
	if err != nil {
		raw, err = base64.RawStdEncoding.DecodeString(payload)
		if err != nil {
			return nil, fmt.Errorf("图片数据解码失败")
		}
	}
	if len(raw) == 0 {
		return nil, fmt.Errorf("图片数据为空")
	}
	if len(raw) > 5<<20 {
		return nil, fmt.Errorf("图片数据超过 5 MB")
	}
	return raw, nil
}

func addImageWatermark(pdf, img []byte, desc string, selected []string) ([]byte, error) {
	wm, err := api.ImageWatermarkForReader(bytes.NewReader(img), desc, true, false, types.POINTS)
	if err != nil {
		return nil, fmt.Errorf("prepare overlay: %w", err)
	}
	var out bytes.Buffer
	if err := api.AddWatermarks(bytes.NewReader(pdf), &out, selected, wm, model.NewDefaultConfiguration()); err != nil {
		return nil, fmt.Errorf("stamp overlay: %w", err)
	}
	if out.Len() == 0 {
		return nil, fmt.Errorf("stamped PDF is empty")
	}
	return out.Bytes(), nil
}
