package resultui

import (
	"bytes"
	"fmt"
	"github.com/egoist/mygo/ui"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"winone/internal/branding"
	"winone/internal/resultwindow"
)

func TestToolbarKeepsTheCompleteOriginalLogo(t *testing.T) {
	for _, dark := range []bool{false, true} {
		original, err := png.DecodeConfig(bytes.NewReader(branding.LogoForTheme(dark)))
		if err != nil {
			t.Fatal(err)
		}
		width, height := toolbarLogo(dark).Size()
		if width != original.Width || height != original.Height {
			t.Fatal("toolbar cropped the logo instead of fitting the complete image")
		}
	}
	if toolbarLogo(false) == toolbarLogo(true) {
		t.Fatal("theme switch reused the other theme's cached logo")
	}
}

func TestToolbarLogoSwitchesThemeWithoutClipping(t *testing.T) {
	c := NewController(nil, resultwindow.Initial{Source: "selection", Toolbar: true, Language: "zh-CN", Theme: "light"})
	defer c.close()
	width, height := c.ToolbarDimensions()
	tt := ui.NewTester(c.View, width, height)
	for _, scale := range []float32{1, 1.5, 2, 3} {
		tt.SetScale(scale)
		for _, theme := range []string{"light", "dark", "light"} {
			c.Panel.Theme = theme
			tt.Frame()
			slot, ok := tt.Find("拖动工具栏")
			if !ok {
				t.Fatal("missing logo")
			}
			x, y := slot.X+(slot.W-22)/2, slot.Y+(slot.H-22)/2
			r, _, _, _ := tt.Image().At(int((x+2)*scale), int((y+11)*scale)).RGBA()
			if theme == "dark" && r < 0xe000 || theme == "light" && r > 0x2000 {
				t.Fatalf("wrong toolbar logo: theme=%s scale=%v red=%x", theme, scale, r)
			}
			if theme == "dark" {
				r, _, _, _ = tt.Image().At(int((x+2)*scale), int((y+3)*scale)).RGBA()
				if r < 0xe000 {
					t.Errorf("logo corner differs: scale=%v red=%x slot=%+v", scale, r, slot)
				}
			}
			if directory := os.Getenv("WINONE_SHOTS"); directory != "" {
				file, err := os.Create(filepath.Join(directory, fmt.Sprintf("logo-toolbar-%s-%g.png", theme, scale)))
				if err != nil {
					t.Fatal(err)
				}
				err = png.Encode(file, tt.Image())
				file.Close()
				if err != nil {
					t.Fatal(err)
				}
			}
		}
	}
}
