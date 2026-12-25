package resultui

import (
	"bytes"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"image/png"
	"math"
	"os"
	"strings"
	"testing"
	"winone/modules/nativeui/bindui"
	"winone/modules/nativeui/design"
)

func TestBundledProviderArtworkRenders(t *testing.T) {
	entries, err := assets.ReadDir("assets/providers")
	if err != nil {
		t.Fatal(err)
	}
	names := []string{}
	for _, entry := range entries {
		if strings.HasSuffix(entry.Name(), ".svg") {
			names = append(names, strings.TrimSuffix(entry.Name(), ".svg"))
		}
	}
	tt := bindui.NewTester(func() {
		ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.Wrap(true), s.Gap(12), s.Padding(12), s.Background(s.Hex("#ffffff"))).Children(func() {
			for _, name := range names {
				ui.Column().Style(s.Width(120), s.Height(86), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
					ui.Image(providerSVG(name)).Style(s.Width(36), s.Height(36))
					ui.Text(name).Style(s.FontSize(12))
				})
			}
		})
	}, float32(816), float32(330))
	if path := os.Getenv("WINONE_PROVIDER_ICON_PREVIEW"); path != "" {
		file, err := os.Create(path)
		if err != nil {
			t.Fatal(err)
		}
		defer file.Close()
		if err = png.Encode(file, tt.Image()); err != nil {
			t.Fatal(err)
		}
	}
}

func TestKimiLightArtworkKeepsVisibleBodyAndBlueAccent(t *testing.T) {
	raw, err := assets.ReadFile("assets/provider-bitmaps/kimi-color.png")
	if err != nil {
		t.Fatal(err)
	}
	icon, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	dark, blue := 0, 0
	for y := 0; y < icon.Bounds().Dy(); y++ {
		for x := 0; x < icon.Bounds().Dx(); x++ {
			r, g, b, a := icon.At(x, y).RGBA()
			if a < 0xe000 {
				continue
			}
			if r < 0x6000 && g < 0x6000 && b < 0x6000 {
				dark++
			}
			if b > r+0x4000 && b > g+0x1000 {
				blue++
			}
		}
	}
	if dark < 1200 || blue < 100 {
		t.Fatalf("Kimi is not legible on white: body=%d accent=%d", dark, blue)
	}
}

func TestProviderArtworkUsesColorOnlyInLightTheme(t *testing.T) {
	for _, theme := range []string{"light", "dark"} {
		p := NewPanel("ocr", "zh-CN", theme)
		tt := bindui.NewTester(func() {
			c := ui.Current()
			palette := p.palette()
			c.SetTheme(palette)

			ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(palette.Background), s.Align(s.Center), s.Justify(s.Center)).Children(func() { providerImage(palette, "deepseek-color", 40) })
		}, float32(80), float32(80))
		colored, visible := 0, 0
		pixels := tt.Image()
		palette := design.Base(theme == "dark")
		// A single ink on a tinted neutral canvas is still monochrome.
		// Every antialiased channel must follow the same blend fraction.
		bg, ink := palette.Background, palette.TextMuted
		for y := 0; y < 80; y++ {
			for x := 0; x < 80; x++ {
				r, g, b, _ := pixels.At(x, y).RGBA()
				// Exclude the small tint of the neutral canvas from brand color.
				isColored := max(r, g, b)-min(r, g, b) > 16*257
				if math.Abs(float64(r)/257-float64(bg.R))+math.Abs(float64(g)/257-float64(bg.G))+math.Abs(float64(b)/257-float64(bg.B)) > 60 {
					visible++
				}
				if theme == "dark" {
					alpha := (float64(r)/257 - float64(bg.R)) / float64(int(ink.R)-int(bg.R))
					green := float64(bg.G) + alpha*float64(int(ink.G)-int(bg.G))
					blue := float64(bg.B) + alpha*float64(int(ink.B)-int(bg.B))
					isColored = math.Abs(float64(g)/257-green) > 2 || math.Abs(float64(b)/257-blue) > 2
				}
				if isColored {
					colored++
				}
			}
		}
		if visible < 100 {
			t.Fatalf("provider theme %s has no visible artwork", theme)
		}
		if theme == "light" && colored == 0 || theme == "dark" && colored != 0 {
			t.Fatalf("provider theme %s has %d colored pixels", theme, colored)
		}
	}
}
