package shell

import (
	"encoding/json"
	"testing"
	"winone/modules/nativeui/bindui"

	"github.com/egoist/mygo/ui"
	"winone/desktopmygo/testhost"
)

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
