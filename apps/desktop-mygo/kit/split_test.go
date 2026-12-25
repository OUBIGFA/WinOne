package kit

import (
	"testing"
	"winone/modules/nativeui/bindui"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestSplitDividerMovesByDragAndKeysWithinItsLimits(t *testing.T) {
	state := SplitState{Percent: 40}
	view := func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			Split(&state, SplitOptions{Label: "resize", MinFirst: 28, MinSecond: 30},
				func() { ui.Text("list") }, func() { ui.Text("details") }).Style(s.Height(400))
		})
	}
	tt := bindui.NewTester(view, float32(1000), float32(500))
	tt.Update()
	tt.Update()
	divider, ok := tt.Find("resize")
	if !ok {
		t.Fatalf("no divider: %q", tt.Texts())
	}
	// Dragged 100 DIPs right across a 1000-DIP split: 10 points more.
	x, y := divider.X+divider.W/2, divider.Y+divider.H/2
	tt.PressButton(ui.Point{X: x, Y: y}, 0, 1)
	for step := float32(1); step <= 4; step++ {
		tt.MoveTo(ui.Point{X: x + 25*step, Y: y})
	}
	tt.ReleaseButton(ui.Point{X: x + 100, Y: y}, 0)
	tt.Update()
	if state.Percent < 49 || state.Percent > 51 {
		t.Fatalf("after dragging %v", state.Percent)
	}
	// The keys move it 16 DIPs, and never past the second pane's limit.
	tt.Key(0, ui.KeyLeft)
	tt.Update()
	if state.Percent < 47.9 || state.Percent > 48.9 {
		t.Fatalf("after Left %v", state.Percent)
	}
	for range 30 {
		tt.Key(0, ui.KeyRight)
	}
	tt.Update()
	if state.Percent != 70 {
		t.Fatalf("past the limit %v", state.Percent)
	}
	// A share saved outside the limits is brought back within them.
	state.Percent = 5
	tt.Update()
	if state.Percent != 28 {
		t.Fatalf("below the limit %v", state.Percent)
	}
}
