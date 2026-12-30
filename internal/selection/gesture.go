// Package selection implements WinOne's global selection module without owning
// a second result UI or provider configuration.
package selection

type WindowRect struct {
	Left, Top, Right, Bottom int32
}

func (r WindowRect) valid() bool {
	return r.Right > r.Left && r.Bottom > r.Top
}

// MovedBeyond mirrors selection-hook / mioclip's 2px window-move tolerance so
// dragging a window titlebar or resizing a frame is not misclassified as text
// selection, while small DPI/chrome jitter does not break drag selection.
func (r WindowRect) MovedBeyond(other WindowRect, tolerance int32) bool {
	if !r.valid() || !other.valid() {
		return false
	}
	diff := func(a, b int32) int64 {
		d := int64(a) - int64(b)
		if d < 0 {
			return -d
		}
		return d
	}
	limit := int64(tolerance)
	return diff(r.Left, other.Left) > limit || diff(r.Top, other.Top) > limit || diff(r.Right, other.Right) > limit || diff(r.Bottom, other.Bottom) > limit
}

const maxDragDurationMilliseconds = 8000

type Gesture struct {
	DragX, DragY             int32
	DoubleClickMilliseconds  uint32
	down, previousClick      bool
	x, y, clickX, clickY     int32
	downTime                 uint32
	window, clickWindow      uintptr
	downRect                 WindowRect
	clickTime                uint32
	prevUpX, prevUpY         int32
	prevUpValid              bool
	lastDrag                 bool
	lastOriginX, lastOriginY int32
}

func (g *Gesture) Pointer(down bool, x, y int32, stamp uint32, window uintptr, shift bool) bool {
	return g.PointerWithRect(down, x, y, stamp, window, WindowRect{}, shift)
}

func (g *Gesture) PointerWithRect(down bool, x, y int32, stamp uint32, window uintptr, rect WindowRect, shift bool) bool {
	if down {
		g.down, g.x, g.y, g.downTime, g.window, g.downRect = true, x, y, stamp, window, rect
		return false
	}
	if !g.down || window == 0 || window != g.window {
		g.down, g.previousClick = false, false
		if window != g.clickWindow {
			g.prevUpValid = false
		}
		return false
	}
	g.down = false
	if rect.MovedBeyond(g.downRect, 2) {
		g.previousClick = false
		return false
	}
	distance := func(a, b int32) int64 {
		delta := int64(a) - int64(b)
		if delta < 0 {
			return -delta
		}
		return delta
	}
	held := stamp - g.downTime
	drag := held <= maxDragDurationMilliseconds && (distance(x, g.x) > int64(g.DragX) || distance(y, g.y) > int64(g.DragY))
	// Check gap from the previous release to this press (wrapping u32), matching
	// selection-hook / mioclip so slow first clicks never form false double-clicks,
	// while normal double/triple clicks with slight hand drift are preserved.
	double := g.previousClick && g.clickWindow == window && held <= g.DoubleClickMilliseconds && g.downTime-g.clickTime <= g.DoubleClickMilliseconds && distance(x, g.clickX) <= int64(g.DragX) && distance(y, g.clickY) <= int64(g.DragY)
	shiftSelect := shift && g.prevUpValid && g.clickWindow == window
	originX, originY := g.x, g.y
	if !drag && !double && shiftSelect {
		originX, originY = g.prevUpX, g.prevUpY
	}
	g.lastOriginX, g.lastOriginY, g.lastDrag = originX, originY, drag
	g.prevUpX, g.prevUpY, g.prevUpValid = x, y, true
	// Keep the click chain: the third click commonly expands a word to a
	// paragraph. Dropping it after a double click also dismisses its toolbar.
	g.previousClick, g.clickX, g.clickY, g.clickWindow, g.clickTime = !drag && held <= g.DoubleClickMilliseconds, x, y, window, stamp
	return drag || double || shiftSelect
}

func SelectionKey(key uint32, shift, control, alt bool) bool {
	if alt {
		return false
	}
	if control && key == 'A' {
		return true
	}
	return shift && key >= 0x21 && key <= 0x28
}

func SelectAllKey(key uint32, shift, control, alt bool) bool {
	return !alt && !shift && control && key == 'A'
}

// Both Windows copy/cut chords count as a user's clipboard change, so a
// pending compatibility transaction cannot restore over that newer content.
func clipboardShortcut(key uint32, shift, control, alt bool) bool {
	if alt {
		return false
	}
	return control && (key == 'C' || key == 'X' || key == 0x2d) || shift && !control && key == 0x2e
}

// Remember the chord at key-down. Users can release Shift/Ctrl before the
// selection key; sampling modifiers only at key-up loses that completed edit.
type KeyboardGesture struct {
	selected  [256]bool
	selectAll [256]bool
}

func (g *KeyboardGesture) Key(down bool, key uint32, shift, control, alt bool) bool {
	selected, _ := g.KeyKind(down, key, shift, control, alt)
	return selected
}

func (g *KeyboardGesture) KeyKind(down bool, key uint32, shift, control, alt bool) (selected, selectAll bool) {
	if key >= uint32(len(g.selected)) {
		return false, false
	}
	if down {
		g.selected[key] = SelectionKey(key, shift, control, alt)
		g.selectAll[key] = SelectAllKey(key, shift, control, alt)
		return false, false
	}
	selected, selectAll = g.selected[key], g.selectAll[key]
	g.selected[key], g.selectAll[key] = false, false
	return selected, selectAll
}
