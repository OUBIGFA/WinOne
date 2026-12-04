package hint_test

import (
	"fmt"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"winone/modules/nativeui/design"
	"winone/modules/nativeui/hint"
)

func TestHintTextUsesSmoothGrayscaleAtDisplayScales(t *testing.T) {
	for _, scale := range []float32{1, 1.25, 1.5, 2} {
		for _, dark := range []bool{false, true} {
			t.Run(fmt.Sprintf("scale-%g-dark-%v", scale, dark), func(t *testing.T) {
				const text = "输入说明 Tooltip"
				tt := ui.NewTesterWith(func(c *ui.Context) {
					theme := design.Base(dark)
					c.SetTheme(&theme)
					ui.Column(c).Fill().Background(theme.Background).Padding(70).Children(func() {
						button := ui.ButtonBase(c).Size(40, 32).Label("action")
						hint.Attach(c, button, text)
					})
				}, 400, 220, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
				tt.SetScale(scale)
				tt.Advance(0)
				button, _ := tt.Find("action")
				tt.Move(button.X+button.W/2, button.Y+button.H/2)
				tt.Advance(time.Second)
				r, ok := tt.Find(text)
				if !ok {
					t.Fatal("tooltip text missing")
				}
				img := tt.Image()
				levels := map[uint8]bool{}
				colored := 0
				for y := int(math.Ceil(float64(r.Y * scale))); y < int((r.Y+r.H)*scale); y++ {
					for x := int(math.Ceil(float64(r.X * scale))); x < int((r.X+r.W)*scale); x++ {
						p := img.RGBAAt(x, y)
						if max(p.R, p.G, p.B)-min(p.R, p.G, p.B) > 2 {
							colored++
						}
						if p.R == p.G && p.G == p.B && p.R > 30 && p.R < 240 {
							levels[p.R] = true
						}
					}
				}
				// White-on-dark hints need neutral antialiased edges, as the
				// screenshot's transparent DirectWrite target does. Coverage
				// levels depend on the font's strokes, not a fixed color count.
				if colored != 0 || len(levels) == 0 {
					t.Fatalf("rough tooltip text: colored pixels=%d, gray levels=%d", colored, len(levels))
				}
			})
		}
	}
}

func TestHintContrastAndActualHoverText(t *testing.T) {
	luminance := func(c ui.Color) float64 {
		channel := func(v uint8) float64 {
			x := float64(v) / 255
			if x <= .04045 {
				return x / 12.92
			}
			return math.Pow((x+.055)/1.055, 2.4)
		}
		return .2126*channel(c.R) + .7152*channel(c.G) + .0722*channel(c.B)
	}
	shotsDir := os.Getenv("WINONE_SHOTS")
	for _, dark := range []bool{false, true} {
		bg, fg, border := hint.Colors(dark)
		a, b := luminance(bg), luminance(fg)
		if a > b {
			a, b = b, a
		}
		if (b+.05)/(a+.05) < 7 {
			t.Fatalf("insufficient tooltip contrast: dark=%v", dark)
		}
		if border.A == 0 {
			t.Fatalf("tooltip border should be visible: dark=%v", dark)
		}
		_, _, blur, _, shadow := hint.Shadow(dark)
		if blur <= 0 || shadow.A <= 0 {
			t.Fatalf("tooltip shadow missing: blur=%v alpha=%v", blur, shadow.A)
		}
		tt := ui.NewTester(func(c *ui.Context) {
			theme := *c.Theme()
			theme.Dark = dark
			if dark {
				theme.Background = ui.Hex("#161616")
			} else {
				theme.Background = ui.Hex("#f5f5f7")
			}
			c.SetTheme(&theme)
			ui.Column(c).Fill().Background(theme.Background).Padding(70).Children(func() {
				button := ui.ButtonBase(c).Size(40, 32).Radius(8).Background(theme.Surface).Label("action").TextColor(ui.Hex("#292927"))
				hint.Attach(c, button, "输入说明 Tooltip")
			})
		}, 400, 220)
		tt.Advance(0)
		rect, ok := tt.Find("action")
		if !ok {
			t.Fatal("button missing")
		}
		tt.Move(rect.X+rect.W/2, rect.Y+rect.H/2)
		tt.Advance(time.Second)
		if !tt.HasText("输入说明 Tooltip") {
			t.Fatal("hover text missing")
		}
		tipRect, ok := tt.Find("输入说明 Tooltip")
		if !ok {
			t.Fatal("tooltip box missing")
		}
		if tipRect.Y+tipRect.H > rect.Y {
			t.Fatalf("expected tooltip above button: tip=%+v button=%+v", tipRect, rect)
		}
		image := tt.Image()
		light, darkPixels := 0, 0
		for y := 0; y < 65; y++ {
			for x := 0; x < 400; x++ {
				p := image.RGBAAt(x, y)
				if p.R > 230 && p.G > 230 && p.B > 230 {
					light++
				}
				if p.R < 60 && p.G < 60 && p.B < 60 {
					darkPixels++
				}
			}
		}
		if darkPixels < 50 || light < 10 {
			t.Fatalf("actual popup did not contain contrast pair: dark=%d light=%d", darkPixels, light)
		}
		if shotsDir != "" {
			if err := os.MkdirAll(shotsDir, 0o755); err != nil {
				t.Fatal(err)
			}
			name := "mygo-hint-light.png"
			if dark {
				name = "mygo-hint-dark.png"
			}
			f, err := os.Create(filepath.Join(shotsDir, name))
			if err != nil {
				t.Fatal(err)
			}
			if err := png.Encode(f, image); err != nil {
				_ = f.Close()
				t.Fatal(err)
			}
			_ = f.Close()
		}
	}
}

func TestAttachSidePlacesTooltipRightAndReduceMotionShowsImmediately(t *testing.T) {
	tt := ui.NewTesterWith(func(c *ui.Context) {
		theme := design.Base(false)
		c.SetTheme(&theme)
		ui.Column(c).Fill().Background(c.Theme().Background).Padding(24).Gap(8).Children(func() {
			first := ui.ButtonBase(c).Size(40, 36).Radius(8).Background(c.Theme().Surface).Label("first")
			hint.AttachSide(c, first, "侧栏展开")
			second := ui.ButtonBase(c).Size(40, 36).Radius(8).Background(c.Theme().Surface).Label("second")
			hint.AttachSide(c, second, "通用设置")
		})
	}, 360, 180, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
	tt.Advance(0)
	firstRect, ok := tt.Find("first")
	if !ok {
		t.Fatal("first button missing")
	}
	secondRect, ok := tt.Find("second")
	if !ok {
		t.Fatal("second button missing")
	}
	tt.Move(secondRect.X+secondRect.W/2, secondRect.Y+secondRect.H/2)
	tt.Advance(hint.Spec().Delay + 10*time.Millisecond)
	tipRect, ok := tt.Find("通用设置")
	if !ok {
		t.Fatal("side tooltip missing")
	}
	if tipRect.X < secondRect.X+secondRect.W {
		t.Fatalf("expected side tooltip to the right of button: tip=%+v button=%+v", tipRect, secondRect)
	}
	if tipRect.Y < firstRect.Y+firstRect.H-4 {
		t.Fatalf("side tooltip overlapped sibling above: tip=%+v first=%+v", tipRect, firstRect)
	}
	if shotsDir := os.Getenv("WINONE_SHOTS"); shotsDir != "" {
		if err := os.MkdirAll(shotsDir, 0o755); err != nil {
			t.Fatal(err)
		}
		f, err := os.Create(filepath.Join(shotsDir, "mygo-hint-side.png"))
		if err != nil {
			t.Fatal(err)
		}
		if err := png.Encode(f, tt.Image()); err != nil {
			_ = f.Close()
			t.Fatal(err)
		}
		_ = f.Close()
	}
}

func TestLinkPreviewRespectsDestAndProducesUnifiedTip(t *testing.T) {
	if fn := hint.LinkPreview(nil, ""); fn != nil {
		t.Fatal("empty dest should return nil preview")
	}
	if fn := hint.LinkPreview(nil, "#section"); fn != nil {
		t.Fatal("fragment link should return nil preview")
	}
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Fill().Padding(60).Children(func() {
			link := ui.ButtonBase(c).Size(80, 24).Label("docs")
			if fill := hint.LinkPreview(c, "https://example.com/docs"); fill != nil {
				ui.TooltipBase(c, link, fill)
			}
		})
	}, 420, 200)
	tt.Advance(0)
	r, ok := tt.Find("docs")
	if !ok {
		t.Fatal("link missing")
	}
	tt.Move(r.X+r.W/2, r.Y+r.H/2)
	tt.Advance(time.Second)
	if !tt.HasText("https://example.com/docs") {
		t.Fatal("link preview tooltip missing")
	}
}
