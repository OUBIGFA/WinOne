package shell

import (
	"encoding/json"
	"testing"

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
		tt := ui.NewTester(func(c *ui.Context) {
			c.SetTheme(kitTheme(c, dark))
			s.titleBar(c)
		}, width, titleBarHeight)
		for _, scale := range []float32{1, 1.5, 2, 3} {
			tt.SetScale(scale)
			for _, value := range []bool{false, true, false} {
				dark = value
				tt.Frame()
				// At 10% from the left, the supplied light mark is black and
				// the dark mark's opaque white surround must remain visible.
				r, _, _, _ := tt.Image().At(int(18*scale), int(22*scale)).RGBA()
				if dark && r < 0xe000 || !dark && r > 0x2000 {
					t.Fatalf("wrong title logo: dark=%v scale=%v red=%x", dark, scale, r)
				}
			}
		}
	}
	h.Shots(t, "logo-title", s.titleBar, titleBarHeight, nil)
}
