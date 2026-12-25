package bindui

import "github.com/egoist/mygo/ui"

// Tester drives the same signal-bound view as Window.Update. Use Update
// after changing the model externally, Frame to advance layout alone.
type Tester struct {
	*ui.Tester
	context *ui.Context
}

func NewTester(build func(), w, h float32) *Tester {
	tt := new(Tester)
	tt.Tester = ui.NewTester(View(func() { tt.context = ui.Current(); build() }), w, h)
	return tt
}
func (t *Tester) PopupFocused() bool { return t.context.FocusInOverlay() }
func (t *Tester) Update() {
	t.context.Post(Refresh)
	t.Frame()
}
