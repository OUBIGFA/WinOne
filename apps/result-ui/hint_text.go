package resultui

import (
	"errors"
	"image"
	"math"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"winone/modules/nativeui/hint"
)

// Rasterize glyphs through the shared MyGo text pipeline. The software
// renderer returns a white-backed test image, so recover its grayscale
// coverage from black text and tint it into premultiplied popup pixels.
func renderHintText(text string, scale, fontScale float32, color s.Color) (*image.RGBA, image.Rectangle, float32, float32, error) {
	if scale <= 0 || fontScale <= 0 || math.IsNaN(float64(scale)) || math.IsInf(float64(scale), 0) || math.IsNaN(float64(fontScale)) || math.IsInf(float64(fontScale), 0) {
		return nil, image.Rectangle{}, 0, 0, errors.New("提示文字缩放比例无效")
	}
	spec := hint.Spec()
	fontSize := spec.FontSize * fontScale
	maxWidth := spec.MaxWidth - 2*spec.PaddingX

	span := ui.Span{Text: text, Style: s.Of(s.Font(spec.FontFamily), s.FontSize(fontSize), s.FontWeight(s.Weight(spec.FontWeight)), s.LineHeight(spec.LineHeight))}
	var textWidth, textHeight float32
	measure := ui.NewTester(func() {
		c := ui.Current()

		layout := c.ShapeText(span.Text, span.Style, maxWidth)
		textWidth, textHeight = layout.Width, layout.Height
	}, maxWidth, 1)
	defer measure.Close()
	measure.SetScale(scale)
	if textWidth <= 0 || textHeight <= 0 {
		return nil, image.Rectangle{}, 0, 0, errors.New("无法测量工具提示文字")
	}
	canvasHeight := int(math.Ceil(float64(textHeight + 4)))
	canvas := ui.Render(func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(s.RGBA(0, 0, 0, 0))).Children(func() {

			ui.Text(text).Style(s.MaxWidth(maxWidth), s.Padding(2, 0), s.Font(spec.FontFamily), s.FontSize(fontSize), s.FontWeight(s.Weight(
				spec.FontWeight)), s.LineHeight(spec.LineHeight), s.TextColor(s.Hex("#000000"))).Cache()
		})
	}, int(math.Ceil(float64(maxWidth))), canvasHeight, scale)
	ink := image.Rectangle{}
	for y := 0; y < canvas.Bounds().Dy(); y++ {
		for x := 0; x < canvas.Bounds().Dx(); x++ {
			pixel := canvas.RGBAAt(x, y)
			// Fractional DPI can leave transparent pixels on the last raster row.
			// In premultiplied RGBA only the opaque black component is ink.
			coverage := pixel.A - pixel.R
			index := canvas.PixOffset(x, y)
			canvas.Pix[index] = uint8((uint32(color.R)*uint32(coverage) + 127) / 255)
			canvas.Pix[index+1] = uint8((uint32(color.G)*uint32(coverage) + 127) / 255)
			canvas.Pix[index+2] = uint8((uint32(color.B)*uint32(coverage) + 127) / 255)
			canvas.Pix[index+3] = coverage
			if coverage != 0 {
				ink = ink.Union(image.Rect(x, y, x+1, y+1))
			}
		}
	}
	if ink.Empty() {
		return nil, ink, 0, 0, errors.New("无法绘制工具提示文字")
	}
	return canvas, ink, textWidth, textHeight, nil
}

func drawHintPixels(dst []byte, width, height int, source *image.RGBA, ink image.Rectangle, x, y int) {
	for sy := ink.Min.Y; sy < ink.Max.Y; sy++ {
		dy := y + sy
		if dy < 0 || dy >= height {
			continue
		}
		for sx := ink.Min.X; sx < ink.Max.X; sx++ {
			dx := x + sx
			if dx < 0 || dx >= width {
				continue
			}
			sourceIndex := source.PixOffset(sx, sy)
			destIndex := (dy*width + dx) * 4
			a := uint32(source.Pix[sourceIndex+3])
			if a == 0 {
				continue
			}
			inverse := uint32(255) - a
			dst[destIndex] = uint8(uint32(source.Pix[sourceIndex+2]) + (uint32(dst[destIndex])*inverse+127)/255)
			dst[destIndex+1] = uint8(uint32(source.Pix[sourceIndex+1]) + (uint32(dst[destIndex+1])*inverse+127)/255)
			dst[destIndex+2] = uint8(uint32(source.Pix[sourceIndex]) + (uint32(dst[destIndex+2])*inverse+127)/255)
			dst[destIndex+3] = uint8(a + (uint32(dst[destIndex+3])*inverse+127)/255)
		}
	}
}
