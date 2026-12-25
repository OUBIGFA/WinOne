package shell

import (
	"encoding/json"
	"testing"
	"winone/modules/nativeui/bindui"

	"github.com/egoist/mygo/ui"
	"winone/desktopmygo/i18n"
	"winone/desktopmygo/testhost"
	"winone/modules/nativeui/design"
)

func TestSidebarSelectionAndHover(t *testing.T) {
	h := testhost.New(t, func(string, json.RawMessage) (any, error) { return nil, nil })
	s := New(h.Env, &feedbackWindow{}, Options{Directory: h.Env.Directory})
	t.Cleanup(s.Discarded)
	defer i18n.SetLocale(i18n.Chinese)
	for _, locale := range []string{i18n.Chinese, i18n.English} {
		i18n.SetLocale(locale)
		for _, dark := range []bool{false, true} {
			for _, width := range []float32{64, 240} {
				s.sidebarWidth = width
				tt := bindui.NewTester(func() {
					ui.Current().SetTheme(kitTheme(dark))
					s.sidebar()
				}, width, 800)
				tt.SetScale(1.5)
				for _, item := range pages() {
					name := i18n.T(item.title)
					if err := tt.Click(name); err != nil {
						t.Fatal(err)
					}
					a, ok := tt.AccessNamed(name)
					if !ok || !a.Selected || s.page != item.id {
						t.Fatalf("%s: missing selection (%v, %v)", name, ok, a.Selected)
					}
					r := a.Bounds
					gotR, gotG, gotB, _ := tt.Image().At(int((r.X+6)*1.5), int((r.Y+r.H/2)*1.5)).RGBA()
					want := design.Colors(dark).Selected
					if uint8(gotR>>8) != want.R || uint8(gotG>>8) != want.G || uint8(gotB>>8) != want.B {
						t.Fatalf("%s at %v, dark=%v: hover changed selected fill to #%02x%02x%02x", name, r, dark, gotR>>8, gotG>>8, gotB>>8)
					}
				}
				tt.Close()
			}
		}
	}
}

// Exercise the real title bar and the same live view across theme changes.
func TestTitleLogoFollowsTheme(t *testing.T) {
	h := testhost.New(t, func(string, json.RawMessage) (any, error) { return nil, nil })
	s := New(h.Env, &feedbackWindow{}, Options{Directory: h.Env.Directory})
	t.Cleanup(s.Discarded)
	for _, width := range []int{560, 1000} {
		dark := false
		tt := bindui.NewTester(func() {
			c := ui.Current()
			c.SetTheme(kitTheme(dark))
			s.titleBar()
		}, float32(width), titleBarHeight)
		for _, scale := range []float32{1, 1.5, 2, 3} {
			tt.SetScale(scale)
			for _, value := range []bool{false, true, false} {
				dark = value
				tt.Update()
				frame := tt.Image()
				centerY := int(22 * scale)
				// The dark mark has a white rim; the light mark has transparent
				// padding before its black silhouette.
				if dark {
					red, _, _, _ := frame.At(int(18*scale), centerY).RGBA()
					if red < 0xe000 {
						t.Fatalf("dark title logo lost its white rim: scale=%v red=%x", scale, red)
					}
				} else {
					red, _, _, _ := frame.At(int(21*scale), centerY).RGBA()
					if red > 0x2000 || frame.At(int(17*scale), centerY) != frame.At(int(14*scale), centerY) {
						t.Fatalf("light title logo lost its silhouette or padding: scale=%v red=%x", scale, red)
					}
				}
			}
		}
	}
	h.Shots(t, "logo-title", s.titleBar, titleBarHeight, nil)
}
