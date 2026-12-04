package resultui

import (
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"
	"unsafe"

	"github.com/egoist/mygo/ui"
	"winone/modules/nativeui/hint"
)

var procGetDIBits = tooltipGDI32.NewProc("GetDIBits")

func readBitmapNRGBA(t *testing.T, memDC, hbmp uintptr, w, h int32) *image.NRGBA {
	t.Helper()
	var bi bitmapInfo
	bi.header = bitmapInfoHeader{
		size:     uint32(unsafe.Sizeof(bi.header)),
		width:    w,
		height:   -h,
		planes:   1,
		bitCount: 32,
	}
	raw := make([]byte, int(w)*int(h)*4)
	lines, _, _ := procGetDIBits.Call(memDC, hbmp, 0, uintptr(h), uintptr(unsafe.Pointer(&raw[0])), uintptr(unsafe.Pointer(&bi)), 0)
	if lines == 0 {
		t.Fatal("GetDIBits failed")
	}
	img := image.NewNRGBA(image.Rect(0, 0, int(w), int(h)))
	for y := 0; y < int(h); y++ {
		for x := 0; x < int(w); x++ {
			idx := (y*int(w) + x) * 4
			b, g, r, a := raw[idx+0], raw[idx+1], raw[idx+2], raw[idx+3]
			if a > 0 && a < 255 {
				// Un-premultiply for NRGBA inspection/PNG encoding.
				r = byte(min(255, int(r)*255/int(a)))
				g = byte(min(255, int(g)*255/int(a)))
				b = byte(min(255, int(b)*255/int(a)))
			}
			img.SetNRGBA(x, y, color.NRGBA{R: r, G: g, B: b, A: a})
		}
	}
	return img
}

func TestHintBorderScalesWithThePopup(t *testing.T) {
	// Read pixels from the real renderer: at 200% a one-DIP border must cover
	// two physical pixels, just like the Direct2D screenshot toolbar.
	const w, h, pad, pillW, pillH = 100, 80, 10, 80, 60
	for _, scale := range []float32{1, 1.5, 2} {
		pixels := make([]byte, w*h*4)
		width := hint.Spec().BorderWidth * scale
		paintHintSurface(pixels, w, h, pad, pillW, pillH, 8*scale, width, 1, 0,
			ui.Hex("#000000"), ui.Hex("#ffffff"), ui.RGBA(0, 0, 0, 0))
		var coverage float32
		for y := pad; y < pad+8; y++ {
			coverage += float32(pixels[(y*w+w/2)*4]) / 255
		}
		if math.Abs(float64(coverage-width)) > .02 {
			t.Fatalf("scale=%v: border coverage=%v, want %v", scale, coverage, width)
		}
	}
}

func saveShotOnBackdrop(t *testing.T, path string, fg *image.NRGBA, bg color.RGBA) {
	t.Helper()
	pad := 24
	w, h := fg.Bounds().Dx()+2*pad, fg.Bounds().Dy()+2*pad
	out := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			out.SetRGBA(x, y, bg)
		}
	}
	for y := 0; y < fg.Bounds().Dy(); y++ {
		for x := 0; x < fg.Bounds().Dx(); x++ {
			c := fg.NRGBAAt(x, y)
			if c.A == 0 {
				continue
			}
			a := float32(c.A) / 255
			inv := 1 - a
			out.SetRGBA(x+pad, y+pad, color.RGBA{
				R: byte(float32(c.R)*a + float32(bg.R)*inv),
				G: byte(float32(c.G)*a + float32(bg.G)*inv),
				B: byte(float32(c.B)*a + float32(bg.B)*inv),
				A: 255,
			})
		}
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, out); err != nil {
		t.Fatal(err)
	}
}

func TestRenderHintBitmapSurfaceAndContrast(t *testing.T) {
	shotsDir := os.Getenv("WINONE_SHOTS")
	for _, tc := range []struct {
		name  string
		text  string
		scale float32
		dark  bool
	}{
		{"single-light", "输入说明 Tooltip", 1.0, false},
		{"single-dark", "在快捷助手中打开", 1.0, true},
		{"multiline", "无法启动快捷助手\n请检查快捷助手状态后重试", 1.0, false},
		{"hidpi", "翻译并复制", 1.5, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			memDC, hbmp, winW, winH, pillW, pillH, pad, err := renderHintBitmap(tc.text, tc.scale, 1.0, tc.dark, false)
			if err != nil {
				t.Fatalf("renderHintBitmap failed: %v", err)
			}
			defer procDeleteObject.Call(hbmp)
			defer procDeleteDC.Call(memDC)

			img := readBitmapNRGBA(t, memDC, hbmp, winW, winH)
			// Outer corner must be completely transparent.
			if c := img.NRGBAAt(0, 0); c.A != 0 {
				t.Fatalf("top-left bitmap corner not transparent: %+v", c)
			}
			// Just below the pill bottom edge, soft shadow pixels must exist.
			shadowCount := 0
			for x := int(pad + 8); x < int(pad+pillW-8); x++ {
				for y := int(pad + pillH + 1); y < int(winH)-1; y++ {
					p := img.NRGBAAt(x, y)
					if p.A > 0 && p.A < 100 {
						shadowCount++
					}
				}
			}
			if shadowCount == 0 {
				t.Fatal("expected soft translucent shadow below pill")
			}
			// Inside the pill (inset past the rounded corner): dark #181818 surface and bright #fafafa text.
			cornerInset := int(math.Ceil(float64(hint.Spec().Radius*tc.scale))) + 1
			darkBody, brightText := 0, 0
			for y := int(pad) + 2; y < int(pad+pillH)-2; y++ {
				for x := int(pad) + cornerInset; x < int(pad+pillW)-cornerInset; x++ {
					p := img.NRGBAAt(x, y)
					if p.A != 255 {
						t.Fatalf("interior pixel (%d,%d) not opaque: alpha=%d", x, y, p.A)
					}
					if p.R <= 35 && p.G <= 35 && p.B <= 35 {
						darkBody++
					}
					if p.R >= 210 && p.G >= 210 && p.B >= 210 {
						brightText++
					}
				}
			}
			if darkBody < 50 || brightText < 15 {
				t.Fatalf("missing pill contrast pair: dark=%d bright=%d", darkBody, brightText)
			}

			if shotsDir != "" {
				bg := color.RGBA{R: 0xf5, G: 0xf5, B: 0xf7, A: 255}
				if tc.dark {
					bg = color.RGBA{R: 0x16, G: 0x16, B: 0x16, A: 255}
				}
				saveShotOnBackdrop(t, filepath.Join(shotsDir, "toolbar-hint-"+tc.name+".png"), img, bg)
			}
		})
	}
}

func TestPlaceHintRectFlipsAndClampsToWorkArea(t *testing.T) {
	work := winRect{Left: 0, Top: 0, Right: 800, Bottom: 600}
	// Normal: centered above anchor.
	x, y := placeHintRect(winRect{Left: 380, Top: 200, Right: 420, Bottom: 230}, work, 100, 28, 8, 8)
	if x != 350 || y != 164 {
		t.Fatalf("expected above (350,164), got (%d,%d)", x, y)
	}
	// Top overflow: flips below anchor.
	x, y = placeHintRect(winRect{Left: 380, Top: 12, Right: 420, Bottom: 42}, work, 100, 28, 8, 8)
	if x != 350 || y != 50 {
		t.Fatalf("expected flipped below (350,50), got (%d,%d)", x, y)
	}
	// Right edge clamp.
	x, _ = placeHintRect(winRect{Left: 760, Top: 200, Right: 796, Bottom: 230}, work, 120, 28, 8, 8)
	if x != 800-8-120 {
		t.Fatalf("expected right-clamped x=%d, got %d", 800-8-120, x)
	}
	// Left edge clamp.
	x, _ = placeHintRect(winRect{Left: 2, Top: 200, Right: 32, Bottom: 230}, work, 120, 28, 8, 8)
	if x != 8 {
		t.Fatalf("expected left-clamped x=8, got %d", x)
	}
}

func TestHintStateMachineTimingWarmAndDismiss(t *testing.T) {
	spec := hint.Spec()
	var m hintStateMachine
	t0 := time.Unix(1000, 0)

	// Initial hover waits Delay.
	id, _, wait, _ := m.step([]toolbarItemState{{id: 1, label: "翻译", hovered: true}}, t0, spec.Delay, spec.Warm)
	if id != 0 || wait != spec.Delay {
		t.Fatalf("expected initial delay %v, got id=%d wait=%v", spec.Delay, id, wait)
	}
	// After Delay, shows.
	id, text, _, warm := m.step([]toolbarItemState{{id: 1, label: "翻译", hovered: true}}, t0.Add(spec.Delay), spec.Delay, spec.Warm)
	if id != 1 || text != "翻译" || warm {
		t.Fatalf("expected tooltip 1 after delay, got id=%d text=%q warm=%v", id, text, warm)
	}
	// Moving directly to button 2 within Warm window shows immediately.
	t1 := t0.Add(spec.Delay + 50*time.Millisecond)
	id, text, _, warm = m.step([]toolbarItemState{{id: 2, label: "复制", hovered: true}}, t1, spec.Delay, spec.Warm)
	if id != 2 || text != "复制" || !warm {
		t.Fatalf("expected warm switch to 2, got id=%d text=%q warm=%v", id, text, warm)
	}
	// Pressing dismisses until leave.
	id, _, _, _ = m.step([]toolbarItemState{{id: 2, label: "复制", hovered: true, pressed: true}}, t1.Add(10*time.Millisecond), spec.Delay, spec.Warm)
	if id != 0 {
		t.Fatalf("expected dismiss on press, got id=%d", id)
	}
	id, _, _, _ = m.step([]toolbarItemState{{id: 2, label: "复制", hovered: true}}, t1.Add(spec.Delay+time.Second), spec.Delay, spec.Warm)
	if id != 0 {
		t.Fatalf("expected dismissed tooltip to stay hidden while hovered, got id=%d", id)
	}
	// Focus shows immediately without waiting Delay.
	id, text, _, _ = m.step([]toolbarItemState{{id: 3, label: "代码", focused: true}}, t1.Add(2*time.Second), spec.Delay, spec.Warm)
	if id != 3 || text != "代码" {
		t.Fatalf("expected immediate focus tooltip 3, got id=%d text=%q", id, text)
	}
}
