package resultui

import (
	"bytes"
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"winone/internal/branding"
	"winone/internal/resultwindow"
	"winone/modules/nativeui/bindui"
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
	tt := bindui.NewTester(c.View, float32(width), float32(height))
	for _, scale := range []float32{1, 1.5, 2, 3} {
		tt.SetScale(scale)
		for _, theme := range []string{"light", "dark", "light"} {
			c.Panel.Theme = theme
			tt.Update()
			slot, ok := tt.Find("拖动工具栏")
			if !ok {
				t.Fatal("missing logo")
			}
			x, y := slot.X+(slot.W-22)/2, slot.Y+(slot.H-22)/2
			frame := tt.Image()
			centerY := int((y + 11) * scale)
			// Verify the opaque mark and the theme-specific space around it.
			if theme == "dark" {
				red, _, _, _ := frame.At(int((x+2)*scale), centerY).RGBA()
				corner, _, _, _ := frame.At(int((x+2)*scale), int((y+3)*scale)).RGBA()
				if red < 0xe000 || corner < 0xe000 {
					t.Fatalf("dark toolbar logo lost its rim or corner: scale=%v red=%x corner=%x", scale, red, corner)
				}
			} else {
				red, _, _, _ := frame.At(int((x+5)*scale), centerY).RGBA()
				if red > 0x2000 || frame.At(int((x+1)*scale), centerY) != frame.At(int((x-2)*scale), centerY) {
					t.Fatalf("light toolbar logo lost its silhouette or padding: scale=%v red=%x", scale, red)
				}
			}
			if directory := os.Getenv("WINONE_SHOTS"); directory != "" {
				file, err := os.Create(filepath.Join(directory, fmt.Sprintf("logo-toolbar-%s-%g.png", theme, scale)))
				if err != nil {
					t.Fatal(err)
				}
				err = png.Encode(file, frame)
				file.Close()
				if err != nil {
					t.Fatal(err)
				}
			}
		}
	}
}
