package resultui

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const DefaultResultWidth = 620
const DefaultResultHeight = 660

// Windows owns the outer border and corner clipping for every shared window,
// including the selection toolbar. Client content must fill that surface without
// drawing a second frame. Interior controls and popovers keep their own borders.
func windowSurface(element ui.Element, theme *ui.Theme) ui.Element {

	return element.Style(s.Width(s.Fill), s.Height(s.Fill)).Style(s.BorderWidth(0), s.BorderColor(s.Transparent)).Style(s.Radius(0), s.Background(theme.Background))
}
